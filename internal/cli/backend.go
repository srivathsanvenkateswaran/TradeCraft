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
	"tradecraft/internal/jsonx"
	"tradecraft/internal/marketinfo"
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

// Paths are the project folder and the data folder TradeCraft uses.
type Paths struct {
	Root    string // holds web/, custom/ and quant-terminal/test/fixtures
	DataDir string // watchlists, alerts, feeds.json, imports
}

// CustomDir is the custom indicator folder.
func (p Paths) CustomDir() string { return filepath.Join(p.Root, "custom") }

// FindPaths works out the folders the way cmd/tradecraft does: the project root is the first
// folder from the working directory up that holds web/index.html, and the data folder is
// QT_DATA_DIR or <root>/data. root (the --root flag or TRADECRAFT_ROOT) wins when set. When the
// working directory isn't inside a checkout (an AI agent starts the MCP server from anywhere), the
// folder above the binary is tried next, so bin/tradecraft-cli finds its own checkout.
func FindPaths(root string) Paths {
	if root == "" {
		root = os.Getenv("TRADECRAFT_ROOT")
	}
	if root == "" {
		cwd, _ := os.Getwd()
		root = findRoot(cwd)
		if root == "" {
			if exe, err := os.Executable(); err == nil {
				if real, err := filepath.EvalSymlinks(exe); err == nil {
					exe = real
				}
				root = findRoot(filepath.Dir(exe))
			}
		}
		if root == "" {
			root = cwd
		}
	}
	if abs, err := filepath.Abs(root); err == nil {
		root = abs
	}
	data := os.Getenv("QT_DATA_DIR")
	if data == "" {
		data = filepath.Join(root, "data")
	}
	if abs, err := filepath.Abs(data); err == nil {
		data = abs
	}
	return Paths{Root: root, DataDir: data}
}

// findRoot is server.ProjectRoot, or "" when no folder from dir up is a TradeCraft checkout.
func findRoot(dir string) string {
	r := server.ProjectRoot(dir)
	if _, err := os.Stat(filepath.Join(r, "web", "index.html")); err != nil {
		return ""
	}
	return r
}

var (
	customOnce   sync.Once
	customFolder *customjs.Folder // nil when there is no custom folder
)

// loadCustom registers the custom/*.js indicators once per process, as the app does at startup.
// A missing folder is left alone (customjs.Folder.List would create it).
func loadCustom(dir string) {
	customOnce.Do(func() {
		if st, err := os.Stat(dir); err == nil && st.IsDir() {
			customFolder = customjs.NewFolder(dir)
			customFolder.LoadAll()
		}
	})
}

// ---------- in-process ----------

// Local runs everything in this process against the app's data folder. It never starts the
// app's 15-second alert checker: alerts are only listed, added and removed, and a running app
// keeps checking them.
type Local struct {
	Paths   Paths
	Version string

	setupOnce sync.Once
	alertMu   sync.Mutex // one read-change-write of data/alerts.json at a time (MCP calls can overlap)
}

// NewLocal points the providers and the store at paths.
func NewLocal(paths Paths, version string) *Local { return &Local{Paths: paths, Version: version} }

func (l *Local) setup() {
	l.setupOnce.Do(func() {
		store.DataDir = l.Paths.DataDir
		providers.FixtureDir = filepath.Join(l.Paths.Root, "quant-terminal", "test", "fixtures")
	})
}

func (l *Local) custom() {
	l.setup()
	loadCustom(l.Paths.CustomDir())
}

// Mode is "headless".
func (l *Local) Mode() string { return "headless" }

func reply(v any, err error) (json.RawMessage, error) {
	if err != nil {
		return nil, err
	}
	return jsonx.Marshal(v)
}

// Health reports the folders, the providers' last outcomes, your feeds and the alert count.
func (l *Local) Health(ctx context.Context) (json.RawMessage, error) {
	l.custom()
	m := alerts.New()
	m.Load()
	custom := []customjs.Entry{}
	if customFolder != nil {
		if list, err := customFolder.List(); err == nil {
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
	}, nil)
}

func (l *Local) Search(ctx context.Context, q string) (json.RawMessage, error) {
	l.setup()
	return reply(providers.Search(ctx, q), nil)
}

func (l *Local) Resolve(ctx context.Context, symbol string) (json.RawMessage, error) {
	l.setup()
	return reply(providers.Resolve(ctx, symbol))
}

func (l *Local) Quotes(ctx context.Context, symbols []string) (json.RawMessage, error) {
	l.setup()
	return reply(providers.GetQuotes(ctx, symbols[:min(200, len(symbols))]), nil)
}

func (l *Local) Candles(ctx context.Context, symbol, tf string, limit int) (json.RawMessage, error) {
	l.setup()
	return reply(providers.GetCandles(ctx, symbol, tf, limit))
}

func (l *Local) Indicators(ctx context.Context) (json.RawMessage, error) {
	l.custom()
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
	l.custom()
	o, err := decodeBody(body)
	if err != nil {
		return nil, err
	}
	return reply(server.Backtest(ctx, o))
}

func (l *Local) Scan(ctx context.Context, body []byte) (json.RawMessage, error) {
	l.custom()
	o, err := decodeBody(body)
	if err != nil {
		return nil, err
	}
	return reply(server.Scan(ctx, o))
}

func (l *Local) Screener(ctx context.Context, universe string) (json.RawMessage, error) {
	l.setup()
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
	l.setup()
	return reply(marketinfo.GetNews(ctx, symbol))
}

func (l *Local) Financials(ctx context.Context, symbol, frequency string) (json.RawMessage, error) {
	l.setup()
	if frequency == "" {
		frequency = "annual"
	}
	return reply(marketinfo.GetFinancials(ctx, symbol, frequency))
}

func (l *Local) Calendar(ctx context.Context) (json.RawMessage, error) {
	l.setup()
	return reply(providers.EconomicCalendar(ctx))
}

func (l *Local) Earnings(ctx context.Context, days int) (json.RawMessage, error) {
	l.setup()
	return reply(marketinfo.Earnings(ctx, float64(orInt(days, 5))), nil)
}

func (l *Local) Dividends(ctx context.Context, days int) (json.RawMessage, error) {
	l.setup()
	return reply(marketinfo.Dividends(ctx, float64(orInt(days, 5))), nil)
}

// alertManager reads data/alerts.json fresh for every call, so a long-running MCP server sees
// what the app (or another process) wrote since.
func (l *Local) alertManager() *alerts.Manager {
	l.custom()
	m := alerts.New()
	m.Load()
	return m
}

func (l *Local) Alerts(ctx context.Context) (json.RawMessage, error) {
	return reply(l.alertManager().List(), nil)
}

func (l *Local) AlertLog(ctx context.Context) (json.RawMessage, error) {
	return reply(l.alertManager().History(), nil)
}

func (l *Local) AddAlert(ctx context.Context, body []byte) (json.RawMessage, error) {
	o, err := decodeBody(body)
	if err != nil {
		return nil, err
	}
	l.alertMu.Lock()
	defer l.alertMu.Unlock()
	m := l.alertManager()
	if err := store.Init(); err != nil {
		return nil, err
	}
	return reply(m.Add(o))
}

func (l *Local) RemoveAlert(ctx context.Context, id string) (json.RawMessage, error) {
	l.alertMu.Lock()
	defer l.alertMu.Unlock()
	m := l.alertManager()
	found := false
	for _, a := range m.List() {
		if backtest.String(backtest.Prop(a, "id")) == id {
			found = true
			break
		}
	}
	if !found {
		return nil, fmt.Errorf("No alert with id %s", id)
	}
	if err := m.Remove(id); err != nil {
		return nil, err
	}
	return json.RawMessage(`{"ok":true}`), nil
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
