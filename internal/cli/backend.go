// Package cli is tradecraft-cli: TradeCraft's command line and its MCP server for AI agents.
//
// Every operation goes through a Backend. Local runs the Go packages in this process and uses the
// app's data folder; Remote talks to a running TradeCraft over its HTTP API (docs/api.md). Both
// answer with the JSON the HTTP API sends, so the commands and MCP tools format one shape whichever
// backend serves them.
package cli

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math/rand/v2"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"

	"tradecraft/internal/alerts"
	"tradecraft/internal/backtest"
	"tradecraft/internal/customjs"
	"tradecraft/internal/filelock"
	"tradecraft/internal/instance"
	"tradecraft/internal/jsonx"
	"tradecraft/internal/marketinfo"
	"tradecraft/internal/paths"
	"tradecraft/internal/providers"
	"tradecraft/internal/server"
	"tradecraft/internal/store"
	"tradecraft/internal/ta"
)

// Backend runs TradeCraft operations. Each method returns the JSON body the matching HTTP API
// route answers with.
type Backend interface {
	// Mode is "headless" or the URL of the running app.
	Mode() string
	Health(ctx context.Context) (json.RawMessage, error)
	Search(ctx context.Context, query string) (json.RawMessage, error)
	Resolve(ctx context.Context, symbol string) (json.RawMessage, error)
	Quotes(ctx context.Context, symbols []string) (json.RawMessage, error)
	Candles(ctx context.Context, symbol, tf string, limit int) (json.RawMessage, error)
	Indicators(ctx context.Context) (json.RawMessage, error)
	// Backtest and Scan take the request body as JSON, so the strategy keeps its key order (it
	// decides which settings the quant checks vary).
	Backtest(ctx context.Context, body []byte) (json.RawMessage, error)
	Scan(ctx context.Context, body []byte) (json.RawMessage, error)
	Screener(ctx context.Context, universe string) (json.RawMessage, error)
	News(ctx context.Context, symbol string) (json.RawMessage, error)
	Financials(ctx context.Context, symbol, frequency string) (json.RawMessage, error)
	Calendar(ctx context.Context) (json.RawMessage, error)
	Earnings(ctx context.Context, days int) (json.RawMessage, error)
	Dividends(ctx context.Context, days int) (json.RawMessage, error)
	Alerts(ctx context.Context) (json.RawMessage, error)
	AlertLog(ctx context.Context) (json.RawMessage, error)
	AddAlert(ctx context.Context, body []byte) (json.RawMessage, error)
	RemoveAlert(ctx context.Context, id string) (json.RawMessage, error)
}

// ---------- where the app's files are ----------

// Paths are the TradeCraft home this process uses: the folder with data/ and custom/, found as every binary
// finds it (internal/paths).
type Paths struct {
	// Root holds data/ and custom/, and in a checkout quant-terminal/test/fixtures. It is "" when no home
	// could be found; then nothing is saved and custom indicators aren't loaded.
	Root string
	// DataDir holds watchlists, alerts, feeds.json and imports: QT_DATA_DIR, else <Root>/data. It
	// is "" when neither is known; then nothing is saved.
	DataDir string
	// CacheDir holds the bar store: the OS's cache folder for an installed home, else <DataDir>/cache.
	CacheDir string
	// Kind is the rule that found Root.
	Kind paths.Kind
	// Problem says why Root is "".
	Problem string
}

// CustomDir is the custom indicator folder, or "" without a home.
func (p Paths) CustomDir() string {
	if p.Root == "" {
		return ""
	}
	return filepath.Join(p.Root, "custom")
}

// cacheDir is where the bar store is: CacheDir, or the data folder's cache for Paths made by hand.
func (p Paths) cacheDir() string {
	if p.CacheDir != "" {
		return p.CacheDir
	}
	return filepath.Join(p.DataDir, "cache")
}

// errNoData is why a headless write (or an alert read) can't go ahead.
func (p Paths) errNoData() error {
	return fmt.Errorf("there's no TradeCraft data folder to use: %s. Set --root DIR, TRADECRAFT_ROOT or QT_DATA_DIR", p.Problem)
}

// errNoCustom is why custom indicators aren't available.
func (p Paths) errNoCustom() error {
	return fmt.Errorf("custom indicators load from the TradeCraft folder's custom/, and %s. Set --root DIR or TRADECRAFT_ROOT", p.Problem)
}

// IsCheckout reports whether dir is a TradeCraft checkout (see paths.IsCheckout).
func IsCheckout(dir string) bool { return paths.IsCheckout(dir) }

// pathsEnv is the process's environment for FindPaths. Tests replace it, so that none finds the user's own
// installed home.
var pathsEnv = paths.OS

// FindPaths works out the folders as the app does (paths.Resolve): root (the --root flag), TRADECRAFT_ROOT,
// a portable copy beside the binary, the checkout that holds the binary, the checkout that holds the working
// directory, and else the installed home in the user's config folder, which the desktop app and a
// tradecraft-server archive use too. An AI agent may start the MCP server from any project folder: a folder
// only counts as a checkout when IsCheckout says so, so a foreign project is never adopted. The data folder
// is QT_DATA_DIR, else <root>/data.
func FindPaths(root string) Paths {
	e := pathsEnv()
	e.RootFlag = "--root"
	h, err := paths.Resolve(root, e)
	if err != nil {
		p := Paths{Problem: err.Error()}
		if data := os.Getenv("QT_DATA_DIR"); data != "" {
			p.DataDir = absPath(data)
			p.CacheDir = filepath.Join(p.DataDir, "cache")
		}
		return p
	}
	return Paths{Root: h.Root, DataDir: h.DataDir, CacheDir: h.CacheDir, Kind: h.Kind}
}

func absPath(p string) string {
	if abs, err := filepath.Abs(p); err == nil {
		return abs
	}
	return p
}

var (
	customMu     sync.Mutex
	customLoaded = map[string]*customjs.Folder{} // by folder; nil when there is none
)

// loadCustom registers the custom/*.js indicators of dir once per process, as the app does at
// startup, and returns the folder (nil when it doesn't exist; customjs.Folder.List would create it).
// dir "" (no checkout) loads nothing.
func loadCustom(dir string) *customjs.Folder {
	if dir == "" {
		return nil
	}
	customMu.Lock()
	defer customMu.Unlock()
	if f, done := customLoaded[dir]; done {
		return f
	}
	var f *customjs.Folder
	if st, err := os.Stat(dir); err == nil && st.IsDir() {
		f = customjs.NewFolder(dir)
		f.LoadAll()
	}
	customLoaded[dir] = f
	return f
}

// ---------- in-process ----------

// Local runs everything in this process against the app's data folder. It never starts the
// app's 15-second alert checker: alerts are only listed, added and removed. When a TradeCraft app
// is running on the same data folder, alert changes go to it over HTTP, since it keeps the alerts
// in memory and would overwrite a file written under it. Without one, a change is made under the data
// folder's lock (instance.TryAcquire), so that no app starts in the middle of it.
type Local struct {
	Paths   Paths
	Version string
	// FindApp returns the URL of a TradeCraft app serving dataDir, or "". RunningApp when nil.
	FindApp func(ctx context.Context, dataDir string) string

	// LockWait is how long an alert change waits for the data folder's lock; 3 s when zero.
	LockWait time.Duration

	setupOnce sync.Once
	limiter   *providers.Limiter // this process's, shared by every command (local.go)
	usage     *providers.Usage   // data/usage.json, read-only; nil without a data folder
	sources   *server.Sources    // the keys of the data folder (keys.go)
	custom    *customjs.Folder
	alertMu   sync.Mutex // one change of data/alerts.json at a time in this process
}

// NewLocal points the providers and the store at paths.
func NewLocal(paths Paths, version string) *Local { return &Local{Paths: paths, Version: version} }

// noDataDir is a folder that can't exist, for the store when there is no data folder: reads find
// nothing, and nothing lands in the working directory.
var noDataDir = filepath.Join(os.DevNull, "tradecraft-no-data-folder")

func (l *Local) setup() {
	l.setupOnce.Do(func() {
		store.DataDir = l.Paths.DataDir
		if store.DataDir == "" {
			store.DataDir = noDataDir
		}
		if paths.IsCheckout(l.Paths.Root) {
			providers.FixtureDir = filepath.Join(l.Paths.Root, "quant-terminal", "test", "fixtures")
		}
		l.custom = loadCustom(l.Paths.CustomDir())
		l.openKeys()
		l.setupLimiter()
	})
}

// Mode is "headless".
func (l *Local) Mode() string { return "headless" }

func reply(v any, err error) (json.RawMessage, error) {
	if err != nil {
		if msg := providers.RedactText(err.Error()); msg != err.Error() {
			return nil, &redactedError{msg, err}
		}
		return nil, err
	}
	return jsonx.Marshal(v)
}

// Health reports the folders, the providers' last outcomes, your feeds and the alert count.
func (l *Local) Health(ctx context.Context) (json.RawMessage, error) {
	l.setup()
	m := alerts.New()
	if l.Paths.DataDir != "" {
		m.Load()
	}
	custom := []customjs.Entry{}
	if l.custom != nil {
		if list, err := l.custom.List(); err == nil {
			custom = list
		}
	}
	yahoo := "rate limited"
	if providers.YahooAvailable() {
		yahoo = "available"
	}
	return reply(map[string]any{
		"ok":        true,
		"app":       "tradecraft",
		"mode":      "headless",
		"version":   l.Version,
		"root":      l.Paths.Root,
		"dataDir":   l.Paths.DataDir,
		"offline":   os.Getenv("QT_OFFLINE") == "1",
		"providers": providers.Health(),
		"feeds":     providers.FeedsConfigured(),
		"yahoo":     yahoo,
		"alerts":    m.ActiveCount(),
		"custom":    custom,
		"problem":   l.Paths.Problem,
	}, nil)
}

func (l *Local) Search(ctx context.Context, q string) (json.RawMessage, error) {
	defer l.ask()()
	return reply(providers.Search(ctx, q), nil)
}

func (l *Local) Resolve(ctx context.Context, symbol string) (json.RawMessage, error) {
	defer l.ask()()
	return reply(providers.Resolve(ctx, symbol))
}

func (l *Local) Quotes(ctx context.Context, symbols []string) (json.RawMessage, error) {
	defer l.ask()()
	// One request and gone: the changes that the background closes give are waited for (GetQuotesOnce).
	return reply(providers.GetQuotesOnce(ctx, symbols[:min(200, len(symbols))]), nil)
}

func (l *Local) Candles(ctx context.Context, symbol, tf string, limit int) (json.RawMessage, error) {
	defer l.ask()()
	return reply(providers.GetCandles(ctx, symbol, tf, limit))
}

func (l *Local) Indicators(ctx context.Context) (json.RawMessage, error) {
	l.setup()
	return reply(ta.Summaries(), nil)
}

// decodeBody reads a request body as the server's readObject does.
func decodeBody(body []byte) (*backtest.Object, error) {
	if len(bytes.TrimSpace(body)) == 0 {
		return backtest.NewObject(), nil
	}
	v, err := backtest.Decode(body)
	if err != nil {
		return nil, errors.New("The request body isn't valid JSON")
	}
	o, ok := v.(*backtest.Object)
	if !ok {
		return nil, errors.New("The request body must be a JSON object")
	}
	return o, nil
}

func (l *Local) Backtest(ctx context.Context, body []byte) (json.RawMessage, error) {
	defer l.ask()()
	o, err := decodeBody(body)
	if err != nil {
		return nil, err
	}
	return reply(server.Backtest(ctx, o))
}

func (l *Local) Scan(ctx context.Context, body []byte) (json.RawMessage, error) {
	defer l.ask()()
	o, err := decodeBody(body)
	if err != nil {
		return nil, err
	}
	return reply(server.Scan(ctx, o))
}

func (l *Local) Screener(ctx context.Context, universe string) (json.RawMessage, error) {
	defer l.ask()()
	switch universe {
	case "", "crypto":
		return reply(providers.CryptoScreener(ctx))
	case "india":
		return reply(providers.IndiaScreener(ctx))
	case "etf":
		return reply(providers.StockScreener(ctx, "etf"))
	default:
		return reply(providers.StockScreener(ctx, "stocks"))
	}
}

func (l *Local) News(ctx context.Context, symbol string) (json.RawMessage, error) {
	defer l.ask()()
	return reply(marketinfo.GetNews(ctx, symbol))
}

func (l *Local) Financials(ctx context.Context, symbol, frequency string) (json.RawMessage, error) {
	defer l.ask()()
	if frequency == "" {
		frequency = "annual"
	}
	return reply(marketinfo.GetFinancials(ctx, symbol, frequency))
}

func (l *Local) Calendar(ctx context.Context) (json.RawMessage, error) {
	defer l.ask()()
	return reply(providers.EconomicCalendar(ctx))
}

func (l *Local) Earnings(ctx context.Context, days int) (json.RawMessage, error) {
	defer l.ask()()
	return reply(marketinfo.Earnings(ctx, float64(orInt(days, 5))), nil)
}

func (l *Local) Dividends(ctx context.Context, days int) (json.RawMessage, error) {
	defer l.ask()()
	return reply(marketinfo.Dividends(ctx, float64(orInt(days, 5))), nil)
}

// alertManager reads data/alerts.json fresh for every call, so a long-running MCP server sees
// what the app (or another process) wrote since.
func (l *Local) alertManager() (*alerts.Manager, error) {
	l.setup()
	if l.Paths.DataDir == "" {
		return nil, l.Paths.errNoData()
	}
	m := alerts.New()
	m.Load()
	return m, nil
}

func (l *Local) Alerts(ctx context.Context) (json.RawMessage, error) {
	m, err := l.alertManager()
	if err != nil {
		return nil, err
	}
	return reply(m.List(), nil)
}

func (l *Local) AlertLog(ctx context.Context) (json.RawMessage, error) {
	m, err := l.alertManager()
	if err != nil {
		return nil, err
	}
	return reply(m.History(), nil)
}

// runningApp is the app serving this data folder, or nil.
func (l *Local) runningApp(ctx context.Context) *Remote {
	find := l.FindApp
	if find == nil {
		find = RunningApp
	}
	if u := find(ctx, l.Paths.DataDir); u != "" {
		return NewRemote(u)
	}
	return nil
}

const lockPoll = 50 * time.Millisecond // how often a held lock is tried again, on average

// alertWriter finds who makes one alert change: the app on this data folder, or this process, which
// then holds the folder's lock until it calls unlock. not is a sentence's end that says what didn't happen if neither can.
func (l *Local) alertWriter(ctx context.Context, not string) (app *Remote, unlock func(), err error) {
	l.setup()
	if l.Paths.DataDir == "" {
		return nil, nil, l.Paths.errNoData()
	}
	if app := l.runningApp(ctx); app != nil {
		return app, nil, nil
	}
	// This process's own changes queue here, and only the first in the queue waits for the lock.
	l.alertMu.Lock()
	app, release, err := l.holderOrLock(ctx, not)
	if release == nil {
		l.alertMu.Unlock()
		return app, nil, err
	}
	return nil, func() { release(); l.alertMu.Unlock() }, nil
}

// holderOrLock takes the data folder's lock or finds the app that holds it. The holder may also be
// another tradecraft-cli in the middle of its own change, or an app that is starting or stopping, so
// holderOrLock waits up to LockWait for it to finish or to answer.
func (l *Local) holderOrLock(ctx context.Context, not string) (app *Remote, release func(), err error) {
	dir, wait := l.Paths.DataDir, l.LockWait
	if wait == 0 {
		wait = 3 * time.Second
	}
	waiting, cancel := context.WithTimeout(ctx, wait)
	defer cancel()
	for {
		if err := ctx.Err(); err != nil {
			return nil, nil, err
		}
		w, err := instance.TryAcquire(dir)
		if err == nil {
			// For a tradecraft-cli from before the data folder's lock, which only takes this one.
			unlock, err := filelock.Lock(filepath.Join(dir, "alerts.json.lock"))
			if err != nil {
				w.Release()
				return nil, nil, fmt.Errorf("locking alerts.json: %w", err)
			}
			return nil, func() { unlock(); w.Release() }, nil
		}
		var held *instance.Held
		if !errors.As(err, &held) {
			return nil, nil, err
		}
		if held.Known {
			if ok, _ := instance.Serves(waiting, held.Info.URL, dir, 2*time.Second); ok {
				return NewRemote(held.Info.URL), nil, nil
			}
		}
		select {
		case <-time.After(lockPoll/2 + rand.N(lockPoll)): // at random, so that processes don't keep meeting
		case <-waiting.Done():
			if err := ctx.Err(); err != nil {
				return nil, nil, err
			}
			who := "another TradeCraft process holds " + filepath.Join(dir, instance.LockFile)
			if !held.Locked {
				who = fmt.Sprintf("a TradeCraft app is using %s at %s", dir, held.Info.URL)
			}
			return nil, nil, fmt.Errorf("%s and doesn't answer, so %s", who, not)
		}
	}
}

// WriteResult says where an alert change went: to a running app (URL) or into alerts.json (File).
type WriteResult struct {
	URL  string
	File string
}

func (l *Local) AddAlert(ctx context.Context, body []byte) (json.RawMessage, error) {
	raw, _, err := l.AddAlertTo(ctx, body)
	return raw, err
}

// AddAlertTo adds an alert through the running app on this data folder when there is one, else
// into alerts.json under the data folder's lock, and says which.
func (l *Local) AddAlertTo(ctx context.Context, body []byte) (json.RawMessage, WriteResult, error) {
	o, err := decodeBody(body)
	if err != nil {
		return nil, WriteResult{}, err
	}
	app, unlock, err := l.alertWriter(ctx, "the alert was not saved")
	if err != nil {
		return nil, WriteResult{}, err
	}
	if app != nil {
		raw, err := app.AddAlert(ctx, body)
		return raw, WriteResult{URL: app.Base}, err
	}
	defer unlock()
	m, err := l.alertManager()
	if err != nil {
		return nil, WriteResult{}, err
	}
	raw, err := reply(m.Add(o))
	return raw, WriteResult{File: store.Path("alerts")}, err
}

func (l *Local) RemoveAlert(ctx context.Context, id string) (json.RawMessage, error) {
	raw, _, err := l.RemoveAlertFrom(ctx, id)
	return raw, err
}

// RemoveAlertFrom is AddAlertTo for deleting an alert.
func (l *Local) RemoveAlertFrom(ctx context.Context, id string) (json.RawMessage, WriteResult, error) {
	app, unlock, err := l.alertWriter(ctx, "the alert was not removed")
	if err != nil {
		return nil, WriteResult{}, err
	}
	if app != nil {
		raw, err := app.RemoveAlert(ctx, id)
		return raw, WriteResult{URL: app.Base}, err
	}
	defer unlock()
	m, err := l.alertManager()
	if err != nil {
		return nil, WriteResult{}, err
	}
	found := false
	for _, a := range m.List() {
		if backtest.String(backtest.Prop(a, "id")) == id {
			found = true
			break
		}
	}
	if !found {
		return nil, WriteResult{}, fmt.Errorf("No alert with id %s", id)
	}
	if err := m.Remove(id); err != nil {
		return nil, WriteResult{}, err
	}
	return json.RawMessage(`{"ok":true}`), WriteResult{File: store.Path("alerts")}, nil
}

func orInt(v, def int) int {
	if v <= 0 {
		return def
	}
	return v
}

// ---------- over HTTP ----------

// Remote talks to a running TradeCraft (or the original Node app) over its local HTTP API.
type Remote struct {
	Base   string // http://127.0.0.1:3777
	Client *http.Client
}

// NewRemote returns a backend for the app at base.
func NewRemote(base string) *Remote {
	base = strings.TrimRight(base, "/")
	if !strings.Contains(base, "://") {
		base = "http://" + base
	}
	return &Remote{Base: base, Client: &http.Client{Timeout: 5 * time.Minute}}
}

// Mode is the app's URL.
func (r *Remote) Mode() string { return r.Base }

// APIError is an error reply from the running app.
type APIError struct {
	Status int
	Msg    string
}

func (e *APIError) Error() string { return e.Msg }

func (r *Remote) do(ctx context.Context, method, path string, q url.Values, body []byte) (json.RawMessage, error) {
	u := r.Base + path
	if len(q) > 0 {
		u += "?" + q.Encode()
	}
	var rd io.Reader
	if body != nil {
		rd = bytes.NewReader(body)
	}
	req, err := http.NewRequestWithContext(ctx, method, u, rd)
	if err != nil {
		return nil, err
	}
	if method != http.MethodGet {
		req.Header.Set("x-qt", "1") // the app refuses writes without it
		req.Header.Set("Content-Type", "application/json")
	}
	res, err := r.Client.Do(req)
	if err != nil {
		return nil, fmt.Errorf("can't reach TradeCraft at %s (is it running?): %w", r.Base, err)
	}
	defer res.Body.Close()
	b, err := io.ReadAll(res.Body)
	if err != nil {
		return nil, err
	}
	if res.StatusCode >= 400 {
		var e struct {
			Error string `json:"error"`
		}
		msg := strings.TrimSpace(string(b))
		if json.Unmarshal(b, &e) == nil && e.Error != "" {
			msg = e.Error
		}
		if res.StatusCode == http.StatusUnauthorized {
			msg = fmt.Sprintf("TradeCraft at %s answers this computer only as a browser that isn't paired: run tradecraft-cli on that machine (%s)", r.Base, msg)
		}
		return nil, &APIError{Status: res.StatusCode, Msg: msg}
	}
	if !json.Valid(b) {
		return nil, fmt.Errorf("%s %s didn't answer with JSON", method, path)
	}
	return b, nil
}

func qv(kv ...string) url.Values {
	q := url.Values{}
	for i := 0; i+1 < len(kv); i += 2 {
		q.Set(kv[i], kv[i+1])
	}
	return q
}

func (r *Remote) Health(ctx context.Context) (json.RawMessage, error) {
	return r.do(ctx, "GET", "/api/health", nil, nil)
}
func (r *Remote) Search(ctx context.Context, q string) (json.RawMessage, error) {
	return r.do(ctx, "GET", "/api/search", qv("q", q), nil)
}
func (r *Remote) Resolve(ctx context.Context, s string) (json.RawMessage, error) {
	return r.do(ctx, "GET", "/api/resolve", qv("symbol", s), nil)
}
func (r *Remote) Quotes(ctx context.Context, s []string) (json.RawMessage, error) {
	return r.do(ctx, "GET", "/api/quotes", qv("symbols", strings.Join(s, ",")), nil)
}
func (r *Remote) Candles(ctx context.Context, s, tf string, limit int) (json.RawMessage, error) {
	return r.do(ctx, "GET", "/api/candles", qv("symbol", s, "tf", tf, "limit", strconv.Itoa(limit)), nil)
}
func (r *Remote) Indicators(ctx context.Context) (json.RawMessage, error) {
	return r.do(ctx, "GET", "/api/indicators", nil, nil)
}
func (r *Remote) Backtest(ctx context.Context, body []byte) (json.RawMessage, error) {
	return r.do(ctx, "POST", "/api/backtest", nil, body)
}
func (r *Remote) Scan(ctx context.Context, body []byte) (json.RawMessage, error) {
	return r.do(ctx, "POST", "/api/scan", nil, body)
}
func (r *Remote) Screener(ctx context.Context, u string) (json.RawMessage, error) {
	return r.do(ctx, "GET", "/api/screener", qv("universe", u), nil)
}
func (r *Remote) News(ctx context.Context, s string) (json.RawMessage, error) {
	return r.do(ctx, "GET", "/api/news", qv("symbol", s), nil)
}
func (r *Remote) Financials(ctx context.Context, s, f string) (json.RawMessage, error) {
	if f == "" {
		f = "annual"
	}
	return r.do(ctx, "GET", "/api/financials", qv("symbol", s, "frequency", f), nil)
}
func (r *Remote) Calendar(ctx context.Context) (json.RawMessage, error) {
	return r.do(ctx, "GET", "/api/calendar", nil, nil)
}
func (r *Remote) Earnings(ctx context.Context, days int) (json.RawMessage, error) {
	return r.do(ctx, "GET", "/api/earnings", qv("days", strconv.Itoa(orInt(days, 5))), nil)
}
func (r *Remote) Dividends(ctx context.Context, days int) (json.RawMessage, error) {
	return r.do(ctx, "GET", "/api/dividends", qv("days", strconv.Itoa(orInt(days, 5))), nil)
}
func (r *Remote) Alerts(ctx context.Context) (json.RawMessage, error) {
	return r.do(ctx, "GET", "/api/alerts", nil, nil)
}
func (r *Remote) AlertLog(ctx context.Context) (json.RawMessage, error) {
	return r.do(ctx, "GET", "/api/alerts/log", nil, nil)
}
func (r *Remote) AddAlert(ctx context.Context, body []byte) (json.RawMessage, error) {
	return r.do(ctx, "POST", "/api/alerts", nil, body)
}
func (r *Remote) RemoveAlert(ctx context.Context, id string) (json.RawMessage, error) {
	if id == "" || strings.ContainsAny(id, "/?#") {
		return nil, fmt.Errorf("No alert with id %s", id)
	}
	list, err := r.Alerts(ctx)
	if err != nil {
		return nil, err
	}
	var as []struct {
		ID string `json:"id"`
	}
	json.Unmarshal(list, &as)
	found := false
	for _, a := range as {
		found = found || a.ID == id
	}
	if !found {
		return nil, fmt.Errorf("No alert with id %s", id)
	}
	return r.do(ctx, "DELETE", "/api/alerts/"+url.PathEscape(id), nil, nil)
}
