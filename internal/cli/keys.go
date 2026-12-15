package cli

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net"
	"net/http"
	"net/url"
	"os"
	"os/signal"
	"path/filepath"
	"strings"
	"time"

	"tradecraft/internal/instance"
	"tradecraft/internal/keys"
	"tradecraft/internal/providers"
	"tradecraft/internal/server"
)

// keysHelp is what `keys` can do. A key is never taken from the command line, where the shell's history and
// every list of processes would have it.
const keysHelp = `  keys list                every source that takes a key, whether it works and where the key is from
  keys set <source>        ask for the source's key, without showing it, store it and try it
  keys remove <source>     delete the key and what it fetched
  keys test <source>       try the key
  keys login <source>      log in for the day (Upstox, Angel One)

set reads the key from the terminal without showing it, or from standard input when that isn't a terminal:
one line per field, in the order keys list has them, an empty line for one to leave as it is. A key can't be
given as an argument. Keys are kept in the system's credential store, or in the data folder's secrets.json
(readable by you only) where there is none; TC_KEY_STORE=file always uses the file.
TC_KEY_<SOURCE>_<FIELD> sets one for a server and wins over a stored key.`

// noKeyArgs answers a flag that keys doesn't have. It may be a key that was meant for set: it isn't repeated.
const noKeyArgs = "unknown flag. Keys are never given on the command line: keys set <source> asks for them"

// keysEnv is where the variables of a key are read; nil is the environment's, except in tests.
var keysEnv func(string) string

// openKeys has the providers read the data folder's keys, as the app does (called from setup).
func (l *Local) openKeys() {
	id := ""
	if l.Paths.DataDir != "" {
		id = instance.DirID(l.Paths.DataDir)
	}
	if l.Paths.DataDir != "" {
		providers.SetRefCache(filepath.Join(l.Paths.DataDir, "cache", "ref"), false) // read: only the app writes it
	}
	k, err := keys.Open(keys.Options{DataDir: l.Paths.DataDir, ID: id, Env: keysEnv, Patient: true})
	if err != nil {
		log.Printf("%v", err)
	}
	providers.SetKeys(k)
	l.sources = server.NewSources(k)
}

// KeysMain is `tradecraft keys …`: argv is what follows keys, and p the folders that the server found.
func KeysMain(p Paths, argv []string, stdin io.Reader, stdout, stderr io.Writer) int {
	a, err := parseArgs(argv, flagSpec{"json": false, "help": false, "h": false})
	if err != nil {
		fmt.Fprintln(stderr, "tradecraft keys: "+noKeyArgs)
		return 2
	}
	if a.on("help") || a.on("h") {
		fmt.Fprintf(stdout, "tradecraft keys list|set|remove|test|login [source]\n\n%s\n", keysHelp)
		return 0
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()
	e := &env{ctx: ctx, b: NewLocal(p, ""), paths: p, json: a.on("json"), in: stdin, out: stdout, errOut: stderr}
	if err := runKeys(e, a); err != nil {
		fmt.Fprintf(stderr, "tradecraft keys: %v\n", err)
		var ue usageError
		if errors.As(err, &ue) {
			return 2
		}
		return 1
	}
	return 0
}

// sourcesReply is GET /api/sources' answer.
type sourcesReply struct {
	Backend string             `json:"backend"`
	Rows    []server.SourceRow `json:"rows"`
}

func runKeys(e *env, a args) error {
	sub := "list"
	if len(a.pos) > 0 {
		sub = a.pos[0]
	}
	id := ""
	switch sub {
	case "list", "ls":
		if len(a.pos) > 1 {
			return usageError{"keys list takes nothing after it"}
		}
		return keysList(e)
	case "set", "remove", "rm", "test", "login":
		if len(a.pos) < 2 {
			return usageError{"keys " + sub + " needs a source: keys list has them"}
		}
		if len(a.pos) > 2 {
			return usageError{"keys " + sub + " takes a source and nothing else. Keys are never given on the command line: set asks for them"}
		}
		id = strings.ToLower(a.pos[1])
	default:
		return usageError{"keys has list, set, remove, test and login"}
	}
	place, err := keysAt(e, sub)
	if err != nil {
		return err
	}
	row, err := findRow(place, id)
	if err != nil {
		return err
	}
	switch sub {
	case "set":
		fields, err := askFields(e, row)
		if err != nil {
			return err
		}
		if row, err = place.set(id, fields); err != nil {
			return err
		}
	case "remove", "rm":
		if row, err = place.remove(id); err != nil {
			return err
		}
		if e.json {
			return e.printValue(row)
		}
		fmt.Fprintf(e.out, "Removed %s's key and what it fetched.\n", row.Name)
		return nil
	case "login":
		if row, err = keysLogin(e, place, row); err != nil {
			return err
		}
		if e.json {
			return e.printValue(row)
		}
		fmt.Fprintf(e.out, "Logged in to %s until %s.\n", row.Name, row.Login.Expires.Local().Format("15:04 on 2 January"))
		return nil
	case "test":
		if row.State == providers.StateNotSet {
			return fmt.Errorf("%s has no key yet: keys set %s adds one", row.Name, id)
		}
		if row, err = place.test(id); err != nil {
			return err
		}
	}
	if e.json {
		if err := e.printValue(row); err != nil {
			return err
		}
	} else {
		if sub == "set" {
			if r, err := place.rows(); err == nil {
				fmt.Fprintf(e.out, "Stored in %s.\n", keptIn(row, r.Backend))
			}
		}
		fmt.Fprintf(e.out, "%s: %s.\n", row.Name, stateWords(row))
	}
	if row.State == providers.StateExpired && sub == "set" {
		if !e.json {
			fmt.Fprintf(e.out, "`keys login %s` logs in for today.\n", id)
		}
		return nil
	}
	if row.State != providers.StateWorks {
		return fmt.Errorf("the key was kept, and %s didn't say that it works", row.Name)
	}
	return nil
}

// keptIn is where a row's key is, for a sentence: a key may be in the file though there is a credential store now.
func keptIn(r server.SourceRow, backend string) string {
	for _, f := range r.Fields {
		if f.From == keys.FromFile {
			backend = keys.BackendFile
		}
	}
	return server.BackendName(backend)
}

// stateWords is a row's state in words.
func stateWords(r server.SourceRow) string {
	var s string
	switch r.State {
	case providers.StateWorks:
		return "works"
	case providers.StateNotSet:
		return "not set"
	case providers.StateRefused:
		s = "refused"
	case providers.StateExpired:
		s = "today's login is over"
	case providers.StateResting:
		s = "resting"
		if r.Until != nil {
			s += " until " + r.Until.Local().Format("15:04")
		}
	default:
		s = "not tested"
	}
	if r.Message != "" {
		s += " (" + r.Message + ")"
	}
	return s
}

func keysList(e *env) error {
	place, err := keysAt(e, "list")
	if err != nil {
		return err
	}
	r, err := place.rows()
	if err != nil {
		return err
	}
	if e.json {
		return e.printValue(r)
	}
	t := newTable(e.out)
	t.row("SOURCE", "STATE", "KEY", "FROM")
	for _, row := range r.Rows {
		var shown, from []string
		for _, f := range row.Fields {
			if f.Masked != "" {
				shown = append(shown, f.Name+" "+f.Masked)
				if len(from) == 0 || from[len(from)-1] != f.From {
					from = append(from, f.From)
				}
			}
		}
		t.row(row.ID, stateWords(row), strings.Join(shown, ", "), strings.Join(from, ", "))
	}
	t.flush()
	fmt.Fprintf(e.out, "\nKeys are kept in: %s\n", r.Backend)
	return nil
}

// askFields reads a key's fields: from the terminal, without echo for all but the settings, or one line each
// from a pipe. An empty answer leaves a field as it is.
func askFields(e *env, row server.SourceRow) (map[string]string, error) {
	fields := map[string]string{}
	tty := terminal(e.in)
	var lines *bufio.Reader
	if tty == nil {
		lines = bufio.NewReader(io.LimitReader(e.in, 64<<10))
	} else if row.SignUp != "" {
		fmt.Fprintf(e.errOut, "%s: %s.\nGet a key at %s\n", row.Name, row.Adds, row.SignUp)
	}
	for _, f := range row.Fields {
		if f.From == keys.FromEnv {
			return nil, fmt.Errorf("the variable %s sets %s's key, and wins over a stored one", f.Env, row.Name)
		}
		var line string
		var err error
		if tty != nil {
			prompt := f.Label
			if len(f.Options) > 0 {
				prompt += " [" + strings.Trim(strings.Join(f.Options, ", "), ", ") + "]"
			}
			if f.Masked != "" {
				prompt += " (now " + f.Masked + ", Enter keeps it)"
			}
			line, err = tty.ask(e.ctx, e.errOut, prompt+": ", len(f.Options) == 0)
		} else {
			line, err = lines.ReadString('\n')
			if errors.Is(err, io.EOF) {
				err = nil
			}
		}
		if err != nil {
			return nil, err
		}
		if line = strings.TrimSpace(line); line != "" {
			fields[f.Name] = line
		} else if f.Masked == "" && len(f.Options) == 0 {
			return nil, fmt.Errorf("%s needs its %s", row.Name, f.Label)
		}
	}
	if len(fields) == 0 {
		return nil, errors.New("nothing was typed, so nothing changed")
	}
	return fields, nil
}

// ---------- where the keys are ----------

// keyPlace is what keys' commands ask: the app on the data folder, which holds its lock and has the keys in
// memory, or this process when there is none.
type keyPlace interface {
	rows() (sourcesReply, error)
	set(id string, fields map[string]string) (server.SourceRow, error)
	test(id string) (server.SourceRow, error)
	remove(id string) (server.SourceRow, error)
	// login starts a login that a browser finishes: where, and whether the app waits for it there.
	login(id string) (address string, listening bool, err error)
	finish(id, kind, answer string) (server.SourceRow, error)
}

// keysAt is the place the keys are for the command sub.
func keysAt(e *env, sub string) (keyPlace, error) {
	secret := sub == "set" || sub == "login" // a key, or what stands for one, goes there
	changes := secret || sub == "remove" || sub == "rm"
	switch b := e.b.(type) {
	case *Remote:
		if !secret {
			return keysRemote{e.ctx, b}, nil
		}
		if !loopbackBase(b.Base) {
			// It would refuse the key, after the key had crossed the network.
			return nil, errors.New("keys are entered on the machine TradeCraft runs on: run this there, without --connect")
		}
		// Any program on this machine can answer at an address. The one that gets a key is the one that holds
		// the data folder.
		l := NewLocal(e.paths, "")
		if l.Paths.DataDir == "" {
			return nil, l.Paths.errNoData()
		}
		app, release, err := l.keysHolder(e.ctx)
		if err != nil {
			return nil, err
		}
		if app == nil {
			release()
		}
		if app == nil || portOfBase(app.Base) != portOfBase(b.Base) {
			return nil, fmt.Errorf("%s isn't the TradeCraft that uses %s, so it gets no key. Run this without --connect, with QT_DATA_DIR set to that TradeCraft's data folder if it has another", b.Base, l.Paths.DataDir)
		}
		return keysFolder{e.ctx, l, changes}, nil
	case *Local:
		if b.Paths.DataDir == "" {
			return nil, b.Paths.errNoData()
		}
		return keysFolder{e.ctx, b, changes}, nil
	}
	return nil, errors.New("keys works headless or with --connect")
}

// keysHolder is the app that holds the data folder's lock, at the address it recorded in the folder, or the lock
// when nobody holds it. An app is never looked for on a port, where another user's program may say it is one.
func (l *Local) keysHolder(ctx context.Context) (app *Remote, release func(), err error) {
	app, release, err = l.holderOrLock(ctx, "nothing was changed")
	if err != nil || app == nil {
		return nil, release, err
	}
	// An app from before the lock has only the record, which a crash may have left, and no keys to change.
	w, err := instance.TryAcquire(l.Paths.DataDir)
	if err == nil {
		return nil, w.Release, nil // it has just stopped
	}
	var held *instance.Held
	if errors.As(err, &held) && held.Locked && held.Known {
		return NewRemote(held.Info.URL), nil, nil
	}
	return nil, nil, err
}

// keysFolder is the keys of a data folder. Who has them is found out for each question: a key may take minutes to
// type, and an app may start or stop meanwhile.
type keysFolder struct {
	ctx     context.Context
	l       *Local
	changes bool // the command changes a key, so an app is asked only at an address of this machine
}

// at runs fn where the keys are. write is whether it changes them, for which this process keeps the folder's lock.
func (k keysFolder) at(write bool, fn func(p keyPlace) error) error {
	app, release, err := k.l.keysHolder(k.ctx)
	switch {
	case app != nil && k.changes && !loopbackBase(app.Base):
		return fmt.Errorf("the TradeCraft that uses %s says it is at %s, which isn't on this machine, so it gets no key and nothing was changed. Start it without -host, or with -host 0.0.0.0", k.l.Paths.DataDir, app.Base)
	case app != nil:
		return fn(keysRemote{k.ctx, app})
	case err != nil:
		var held *instance.Held
		if write || errors.As(err, &held) || k.ctx.Err() != nil {
			return err
		}
		// A folder that can't be written is read all the same.
	case write:
		defer release()
	default:
		release()
	}
	k.l.setup() // opens the keys, which an app has open itself
	if write {
		// Under the lock, the list of the old key's account can go.
		ref, _ := providers.RefCache()
		providers.SetRefCache(ref, true)
		defer providers.SetRefCache(ref, false)
	}
	err = fn(keysHere{k.ctx, k.l})
	if write && k.l.usage != nil && k.l.usage.Unsaved() {
		if err := k.l.usage.Flush(); err != nil {
			log.Printf("couldn't save the sources' counts in usage.json: %v", err)
		}
	}
	return err
}

func (k keysFolder) rows() (r sourcesReply, err error) {
	err = k.at(false, func(p keyPlace) error { r, err = p.rows(); return err })
	return r, err
}

func (k keysFolder) test(id string) (row server.SourceRow, err error) {
	err = k.at(false, func(p keyPlace) error { row, err = p.test(id); return err })
	return row, err
}

func (k keysFolder) set(id string, fields map[string]string) (row server.SourceRow, err error) {
	err = k.at(true, func(p keyPlace) error { row, err = p.set(id, fields); return err })
	return row, err
}

func (k keysFolder) remove(id string) (row server.SourceRow, err error) {
	err = k.at(true, func(p keyPlace) error { row, err = p.remove(id); return err })
	return row, err
}

func (k keysFolder) login(id string) (address string, listening bool, err error) {
	err = k.at(false, func(p keyPlace) error { address, listening, err = p.login(id); return err })
	return address, listening, err
}

func (k keysFolder) finish(id, kind, answer string) (row server.SourceRow, err error) {
	err = k.at(true, func(p keyPlace) error { row, err = p.finish(id, kind, answer); return err })
	return row, err
}

func portOfBase(base string) string {
	u, err := url.Parse(base)
	if err != nil {
		return ""
	}
	return u.Port()
}

func loopbackBase(base string) bool {
	u, err := url.Parse(base)
	if err != nil {
		return false
	}
	ip := net.ParseIP(u.Hostname())
	return u.Hostname() == "localhost" || ip != nil && ip.IsLoopback()
}

func findRow(p keyPlace, id string) (server.SourceRow, error) {
	r, err := p.rows()
	if err != nil {
		return server.SourceRow{}, err
	}
	var ids []string
	for _, row := range r.Rows {
		if row.ID == id {
			return row, nil
		}
		ids = append(ids, row.ID)
	}
	return server.SourceRow{}, fmt.Errorf("there is no such source. These take a key: %s", strings.Join(ids, ", "))
}

// keysHere is the keys of this process, without an app. What changes them runs under the folder's lock (keysFolder).
type keysHere struct {
	ctx context.Context
	l   *Local
}

func (k keysHere) rows() (sourcesReply, error) {
	return sourcesReply{Backend: k.l.sources.Backend(), Rows: k.l.sources.Rows()}, nil
}

func (k keysHere) test(id string) (server.SourceRow, error) {
	defer k.l.ask()()
	return k.l.sources.Test(k.ctx, id, true)
}

func (k keysHere) set(id string, fields map[string]string) (server.SourceRow, error) {
	return k.l.sources.Set(k.ctx, id, fields)
}

func (k keysHere) remove(id string) (server.SourceRow, error) { return k.l.sources.Remove(id) }

func (k keysHere) login(id string) (string, bool, error) {
	u, err := providers.UpstoxLoginURL() // the one provider whose login is a page
	return u, false, err
}

func (k keysHere) finish(id, _, answer string) (server.SourceRow, error) {
	return k.l.sources.Login(k.ctx, id, answer)
}

// keysRemote is the keys of an app, over its API.
type keysRemote struct {
	ctx context.Context
	r   *Remote
}

func (k keysRemote) ask(method, path string, body, out any) error {
	var b []byte
	if method != http.MethodGet {
		b, _ = json.Marshal(body)
	}
	raw, err := k.r.do(k.ctx, method, path, nil, b)
	if err != nil {
		return err
	}
	return json.Unmarshal(raw, out)
}

func (k keysRemote) rows() (r sourcesReply, err error) {
	return r, k.ask(http.MethodGet, "/api/sources", nil, &r)
}

func (k keysRemote) set(id string, fields map[string]string) (row server.SourceRow, err error) {
	return row, k.ask(http.MethodPut, "/api/sources/"+url.PathEscape(id), map[string]any{"fields": fields}, &row)
}

func (k keysRemote) test(id string) (row server.SourceRow, err error) {
	return row, k.ask(http.MethodPost, "/api/sources/"+url.PathEscape(id)+"/test", struct{}{}, &row)
}

func (k keysRemote) remove(id string) (row server.SourceRow, err error) {
	return row, k.ask(http.MethodDelete, "/api/sources/"+url.PathEscape(id), struct{}{}, &row)
}

func (k keysRemote) login(id string) (string, bool, error) {
	var r struct {
		URL       string
		Listening bool
	}
	err := k.ask(http.MethodPost, "/api/sources/"+url.PathEscape(id)+"/login", struct{}{}, &r)
	return r.URL, r.Listening, err
}

func (k keysRemote) finish(id, kind, answer string) (server.SourceRow, error) {
	var r struct{ Row server.SourceRow }
	field := "paste"
	if kind == "code" {
		field = "totp"
	}
	err := k.ask(http.MethodPost, "/api/sources/"+url.PathEscape(id)+"/login", map[string]string{field: answer}, &r)
	return r.Row, err
}

// ---------- the daily login ----------

// keysLogin asks for a provider's daily login and finishes it.
func keysLogin(e *env, p keyPlace, row server.SourceRow) (server.SourceRow, error) {
	if row.Login == nil {
		return row, fmt.Errorf("%s has no daily login", row.Name)
	}
	if row.State == providers.StateNotSet {
		return row, fmt.Errorf("%s needs its key first: keys set %s", row.Name, row.ID)
	}
	tty := terminal(e.in)
	prompt := "Today's code from your authenticator app: "
	if row.Login.Kind == "browser" {
		address, listening, err := p.login(row.ID)
		if err != nil {
			return row, err
		}
		fmt.Fprintf(e.errOut, "Log in to %s in a browser on this machine:\n\n  %s\n\n", row.Name, address)
		if listening && tty != nil {
			fmt.Fprintln(e.errOut, "Waiting for it (Ctrl+C stops waiting) ...")
			return waitLogin(e.ctx, p, row)
		}
		fmt.Fprintln(e.errOut, "The browser then shows an address that doesn't load, starting with "+row.Login.Redirect+".")
		prompt = "Paste that address: "
	}
	var line string
	var err error
	if tty != nil {
		line, err = tty.ask(e.ctx, e.errOut, prompt, true)
	} else {
		line, err = readLine(e.in)
	}
	if err != nil {
		return row, err
	}
	if line = strings.TrimSpace(line); line == "" {
		return row, errors.New("nothing was typed, so there is no login")
	}
	return p.finish(row.ID, row.Login.Kind, line)
}

// waitLogin waits for the app to have the login that a browser finishes.
func waitLogin(ctx context.Context, p keyPlace, was server.SourceRow) (server.SourceRow, error) {
	for end := time.Now().Add(10 * time.Minute); time.Now().Before(end); {
		select {
		case <-ctx.Done():
			return was, ctx.Err()
		case <-time.After(time.Second):
		}
		row, err := findRow(p, was.ID)
		if err != nil {
			return was, err
		}
		if l := row.Login; l != nil && l.Expires != nil && time.Now().Before(*l.Expires) &&
			(was.Login.Expires == nil || !l.Expires.Equal(*was.Login.Expires) || was.State != providers.StateExpired) {
			return row, nil
		}
	}
	return was, errors.New("no login came in ten minutes")
}
