package cli

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/signal"
	"strings"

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
	l.sources = server.NewSources(server.OpenKeys(keys.Options{DataDir: l.Paths.DataDir, ID: id, Env: keysEnv}))
}

// KeysMain is `tradecraft keys …`: argv is what follows keys, and p the folders that the server found.
func KeysMain(p Paths, argv []string, stdin io.Reader, stdout, stderr io.Writer) int {
	a, err := parseArgs(argv, flagSpec{"json": false, "help": false, "h": false})
	if err != nil {
		fmt.Fprintln(stderr, "tradecraft keys: "+noKeyArgs)
		return 2
	}
	if a.on("help") || a.on("h") {
		fmt.Fprintf(stdout, "tradecraft keys list|set|remove|test [source]\n\n%s\n", keysHelp)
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
	case "set", "remove", "rm", "test":
		if len(a.pos) < 2 {
			return usageError{"keys " + sub + " needs a source: keys list has them"}
		}
		if len(a.pos) > 2 {
			return usageError{"keys " + sub + " takes a source and nothing else. Keys are never given on the command line: set asks for them"}
		}
		id = strings.ToLower(a.pos[1])
	default:
		return usageError{"keys has list, set, remove and test"}
	}
	row, err := keysRow(e, id)
	if err != nil {
		return err
	}
	switch sub {
	case "set":
		fields, err := askFields(e, row)
		if err != nil {
			return err
		}
		if row, err = keysSet(e, id, fields); err != nil {
			return err
		}
	case "remove", "rm":
		if row, err = keysRemove(e, id); err != nil {
			return err
		}
		if e.json {
			return e.printValue(row)
		}
		fmt.Fprintf(e.out, "Removed %s's key and what it fetched.\n", row.Name)
		return nil
	case "test":
		if row.State == providers.StateNotSet {
			return fmt.Errorf("%s has no key yet: keys set %s adds one", row.Name, id)
		}
		if row, err = keysTest(e, id); err != nil {
			return err
		}
	}
	if e.json {
		if err := e.printValue(row); err != nil {
			return err
		}
	} else {
		fmt.Fprintf(e.out, "%s: %s.\n", row.Name, stateWords(row))
	}
	if row.State != providers.StateWorks {
		return fmt.Errorf("the key was kept, and %s didn't say that it works", row.Name)
	}
	return nil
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
	r, err := keysRows(e)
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

// ---------- in this process ----------

// keysLocal is the local backend, set up, with a data folder.
func keysLocal(e *env) (*Local, error) {
	l, ok := e.b.(*Local)
	if !ok {
		return nil, errors.New("keys works headless or with --connect")
	}
	l.setup()
	if l.Paths.DataDir == "" {
		return nil, l.Paths.errNoData()
	}
	return l, nil
}

func keysRows(e *env) (sourcesReply, error) {
	l, err := keysLocal(e)
	if err != nil {
		return sourcesReply{}, err
	}
	return sourcesReply{Backend: l.sources.Backend(), Rows: l.sources.Rows()}, nil
}

func keysRow(e *env, id string) (server.SourceRow, error) {
	l, err := keysLocal(e)
	if err != nil {
		return server.SourceRow{}, err
	}
	return l.sources.Row(id)
}

func keysSet(e *env, id string, fields map[string]string) (server.SourceRow, error) {
	return keysWrite(e, func(l *Local) (server.SourceRow, error) { return l.sources.Set(e.ctx, id, fields) })
}

func keysRemove(e *env, id string) (server.SourceRow, error) {
	return keysWrite(e, func(l *Local) (server.SourceRow, error) { return l.sources.Remove(id) })
}

func keysTest(e *env, id string) (server.SourceRow, error) {
	l, err := keysLocal(e)
	if err != nil {
		return server.SourceRow{}, err
	}
	defer l.ask()()
	return l.sources.Test(e.ctx, id)
}

// keysWrite runs fn under the data folder's lock.
func keysWrite(e *env, fn func(*Local) (server.SourceRow, error)) (row server.SourceRow, err error) {
	l, err := keysLocal(e)
	if err != nil {
		return row, err
	}
	skipped, err := l.withLock(func() error {
		row, err = fn(l)
		if l.usage != nil && l.usage.Unsaved() {
			l.usage.Flush()
		}
		return err
	})
	if skipped {
		err = errors.New("another TradeCraft process holds the data folder, so nothing was changed")
	}
	return row, err
}
