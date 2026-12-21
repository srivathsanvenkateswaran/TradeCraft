// Package server is TradeCraft's local HTTP server: the web UI, the JSON API and the
// server-sent event stream. Each feature area registers its routes from its own
// routes_<area>.go file through register(), so areas can be built independently.
package server

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"log"
	"net"
	"net/http"
	"net/url"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"sync"
	"time"

	"tradecraft/internal/alerts"
	"tradecraft/internal/barstore"
	"tradecraft/internal/httpx"
	"tradecraft/internal/hub"
	"tradecraft/internal/instance"
	"tradecraft/internal/jsonx"
	"tradecraft/internal/keys"
	"tradecraft/internal/market"
	"tradecraft/internal/marketinfo"
	"tradecraft/internal/paper"
	"tradecraft/internal/paper/engine"
	"tradecraft/internal/providers"
	"tradecraft/internal/series"
	"tradecraft/internal/state"
	"tradecraft/internal/store"
	"tradecraft/internal/version"
	"tradecraft/internal/webapp"
)

// Config is how the server is set up.
type Config struct {
	Host      string       // interface to listen on (127.0.0.1 by default)
	Web       fs.FS        // the UI files (index.html, css, js, lib, vendor)
	App       fs.FS        // the new version's page, served at /app (webapp.Files()); nil: /app answers 404
	CustomDir string       // folder of custom indicator .js files
	Root      string       // project folder, reported by /api/health
	State     *state.Store // the process's state; nil makes New open one on store.DataDir
	// Usage is data/usage.json (OpenUsage), for a process that holds the data folder's lock; Stop closes it. nil
	// counts the sources' requests in memory only, and the server never writes the file.
	Usage *providers.Usage
	Raise func() bool // brings the app's window forward; nil when there is none
	// CustomChanged is called after a custom indicator was saved or deleted, on the request's goroutine:
	// the desktop app's window then lists it without a restart. nil does nothing.
	CustomChanged func()
	// PaperNow is the paper engine's clock, which says whether a US stock's market is open for a market
	// order: nil is the wall's. Tests set it to a regular session.
	PaperNow func() time.Time
	// HostNames are more names the server answers to besides its own addresses: pi.local, or the name a
	// reverse proxy forwards. Any other Host is refused, which stops DNS rebinding.
	HostNames []string
	// ShowCode tells the owner of a new pairing code, which a browser on another machine types to be
	// let in. nil logs it.
	ShowCode func(code string, until time.Time)
	// HostPairing (-host-pairing) adds the host code: the browser that types it on /pair is paired as the
	// host, wherever it connects from. It is for a server whose owner's browser can't reach it over loopback,
	// as in Docker. Off, nothing but loopback is the host.
	HostPairing bool
	// ShowHostCode tells the host's owner of a new host code: the server's terminal or log, never a page.
	// nil logs it.
	ShowHostCode func(code string, until time.Time)
	// Keys is the process's key store (OpenKeys), for a process that holds the data folder's lock; Stop closes
	// it. nil leaves the environment's keys, and the server writes none.
	Keys *keys.Keys
	// Bars is the bar store (OpenBars), for a process that holds the data folder's lock; Stop closes it. nil
	// leaves the charts to ask their sources for all their bars.
	Bars *barstore.Store
	// Market is every panel's data (routes_panels.go); nil is a marketinfo.Local of the server's own, which
	// Server.Market gives the desktop's shells too.
	Market market.Source
	// Live is what the hub of the live streams asks the world outside with; nil dials real sockets and asks
	// the providers. Tests give fakes.
	Live *hub.Options
}

// Server holds the routes and shared state.
type Server struct {
	cfg    Config
	app    bool // / goes to /app: the server has the page with its program, decided at New
	mux    *routeMux
	events *Events
	hub    *hub.Hub       // the live streams, once for the desktop's charts, every page, alerts and fills
	paper  *engine.Engine // the live paper account, filled as prices arrive; nil without a state
	live   liveClients    // the pages' subscriptions (routes_live.go)

	state     *state.Store // nil when it couldn't be opened
	stateErr  error        // why
	unwatch   func()       // ends the state events; nil without a state
	dataDirID string

	healthMu     sync.Mutex
	healthExtras []func(map[string]any)

	pairing *Pairing // the browsers on other machines that may use the server

	sources *Sources      // the keys and the providers that take them (sources.go)
	bars    barsRun       // the bar store's work in the background (bars.go)
	market  market.Source // every panel's data (routes_panels.go)
	oauth   oauthListener // open while an Upstox login waits (oauth.go)

	// Shutdown is called by POST /api/shutdown (the installer uses it to stop a running copy).
	Shutdown func()
}

// routeMux is a ServeMux that lists its patterns: access_test.go says for each who may use it.
type routeMux struct {
	*http.ServeMux
	patterns []string
}

func (m *routeMux) Handle(pattern string, h http.Handler) {
	m.patterns = append(m.patterns, pattern)
	m.ServeMux.Handle(pattern, h)
}

func (m *routeMux) HandleFunc(pattern string, h func(http.ResponseWriter, *http.Request)) {
	m.Handle(pattern, http.HandlerFunc(h))
}

var (
	areaMu sync.Mutex
	areas  []func(*Server)
)

// register adds a feature area's routes. Call it from an init() in routes_<area>.go.
func register(f func(*Server)) {
	areaMu.Lock()
	areas = append(areas, f)
	areaMu.Unlock()
}

// OpenUsage opens the sources' daily and monthly counts in store.DataDir for Config.Usage, nil when they
// can't be read. The caller holds the folder's lock: it is the only one writing the file, and what a crash
// left of a write goes.
func OpenUsage() *providers.Usage {
	u, err := providers.OpenUsage(filepath.Join(store.DataDir, "usage.json"))
	if err != nil {
		log.Printf("couldn't read usage.json, so the sources' daily and monthly counts start from zero: %v", err)
		return nil
	}
	u.Sweep()
	return u
}

// New builds a server with every registered area wired in. It starts the alert checker, which writes
// the data folder, so the caller holds the folder's lock (instance.Acquire) by then.
func New(cfg Config) *Server {
	if cfg.Host == "" {
		cfg.Host = "127.0.0.1"
	}
	s := &Server{cfg: cfg, mux: &routeMux{ServeMux: http.NewServeMux()}, events: NewEvents(), state: cfg.State, dataDirID: instance.DirID(store.DataDir),
		app: webapp.Built(cfg.App)}
	// Before the areas: their routes, and later the alert checker and the paper engine, have the hub.
	live := hub.Options{Dial: hub.Dial, Candles: providers.LoadCandles, Quotes: providers.GetQuotes, Closes: providers.SharedDayCloses()}
	if cfg.Live != nil {
		live = *cfg.Live
	}
	s.hub = hub.New(live)
	if s.state == nil {
		if s.state, s.stateErr = state.Open(store.DataDir); s.stateErr != nil {
			log.Printf("couldn't read your charts, lists and drawings: %v. The file stays as it is, and nothing is saved until TradeCraft is started again and can read it", s.stateErr)
		}
	}
	if s.state != nil {
		s.capBars() // the bar store's size is the user's (settings.barStoreGB)
		s.unwatch = s.state.Subscribe(s.stateChanged)
		s.paper = engine.New(s.state, s.hub, cfg.PaperNow)
		s.paper.OnExecution(func(x paper.Execution) { s.events.Broadcast("paper", x) })
	}
	if s.market = cfg.Market; s.market == nil {
		s.market = marketinfo.NewLocal()
	}
	s.useKeys() // before the areas: the alert checker they start asks the sources
	s.startBars()
	s.routesCore()
	areaMu.Lock()
	for _, f := range areas {
		f(s)
	}
	areaMu.Unlock()

	show := cfg.ShowCode
	if show == nil {
		show = func(code string, until time.Time) {
			log.Printf("pairing code for a browser on another machine: %s (until %s)", code, until.Format("15:04"))
		}
	}
	s.pairing = newPairing(store.DataDir, s.dataDirID, show)
	s.pairing.hostOn, s.pairing.showHost = cfg.HostPairing, cfg.ShowHostCode
	if s.pairing.showHost == nil {
		s.pairing.showHost = func(code string, until time.Time) {
			log.Printf("host pairing code, for this computer's own browser at /pair: %s (until %s)", code, until.Format("15:04"))
		}
	}
	s.routesPairing()
	return s
}

// Events is the server-sent event fan-out. Alerts pop up in the browser through it, and the pages hear of
// changes to the state and the custom indicators.
func (s *Server) Events() *Events { return s.events }

// Hub is the process's live streams: the desktop's charts subscribe in process, the pages over
// POST /api/live/subscribe. Stop closes it.
func (s *Server) Hub() *hub.Hub { return s.hub }

// Pairing is the pairing code and the paired browsers.
func (s *Server) Pairing() *Pairing { return s.pairing }

// State is the saved layout, watchlists and drawings, or nil when they couldn't be read. Stop closes it.
func (s *Server) State() *state.Store { return s.state }

// Stop ends everything in this process that writes the data folder, saves the state and then frees the
// folder for the next process. hs is the HTTP server that s answers for, and w the right to write that
// the process has had since before New. Whatever else changes the state (the desktop's window) has to be
// closed before.
//
// The event streams end first, since hs would wait for them. Then the requests and the alert checker get
// two seconds together. A request or a webhook that takes longer is left behind, so the process should
// exit soon after. The error is that the last changes couldn't be saved; the folder is free then too.
func (s *Server) Stop(hs *http.Server, w *instance.Writer) error {
	defer w.Release()
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	checker := make(chan struct{})
	go func() {
		defer close(checker)
		alerts.Default().Stop()
	}()
	if s.unwatch != nil {
		s.unwatch()
	}
	s.events.Close()
	// The engines stop before the hub that feeds them, in this order: the alert manager, then the paper
	// engine. The alert manager's webhooks under way are cancelled, and their log entries say so at the next
	// start.
	select {
	case <-checker:
	case <-ctx.Done():
	}
	if s.paper != nil {
		s.paper.Stop()
	}
	// The live streams end without a wait: their sockets are closed, not said goodbye to.
	s.hub.Close()
	s.oauth.stop()
	hs.Shutdown(ctx)
	s.stopBars()
	if s.cfg.Keys != nil {
		s.cfg.Keys.Close()
		providers.SetRefCache("", false)
	}
	if s.cfg.Usage != nil {
		if err := s.cfg.Usage.Close(); err != nil {
			log.Printf("couldn't save the sources' counts in usage.json: %v", err)
		}
	}
	if s.state == nil {
		return nil
	}
	if err := s.state.Close(); err != nil {
		return fmt.Errorf("couldn't save the last changes: %w", err)
	}
	return nil
}

// OnHealth adds fields to /api/health.
func (s *Server) OnHealth(f func(map[string]any)) {
	s.healthMu.Lock()
	s.healthExtras = append(s.healthExtras, f)
	s.healthMu.Unlock()
}

// ---------- errors and replies ----------

// HTTPError is a request error with its status.
type HTTPError struct {
	Status int
	Msg    string
}

func (e *HTTPError) Error() string { return e.Msg }

// Errorf makes an HTTPError.
func Errorf(status int, format string, a ...any) error {
	return &HTTPError{Status: status, Msg: fmt.Sprintf(format, a...)}
}

// Raw is a reply written as-is (status and content type set by the handler).
type Raw struct {
	Status      int
	ContentType string
	Body        []byte
}

// APIFunc answers one API request with a JSON-encodable value or an error.
type APIFunc func(r *http.Request) (any, error)

// api registers fn under a ServeMux pattern such as "GET /api/candles".
func (s *Server) api(pattern string, fn APIFunc) {
	s.mux.HandleFunc(pattern, func(w http.ResponseWriter, r *http.Request) {
		if fromHost(r) {
			r = r.WithContext(providers.ForHost(r.Context())) // what the background fill may work for
		}
		v, err := fn(r)
		if err != nil {
			s.writeErr(w, r, err)
			return
		}
		switch x := v.(type) {
		case Raw:
			ct := x.ContentType
			if ct == "" {
				ct = "application/json"
			}
			w.Header().Set("Content-Type", ct)
			w.Header().Set("Cache-Control", "no-store")
			st := x.Status
			if st == 0 {
				st = 200
			}
			w.WriteHeader(st)
			w.Write(x.Body)
		default:
			sendJSON(w, 200, v)
		}
	})
}

// writeErr sends err with its status. Another machine's browser isn't told the folders on this one.
func (s *Server) writeErr(w http.ResponseWriter, r *http.Request, err error) {
	var he *HTTPError
	var ue *httpx.Error
	code := 500
	switch {
	case errors.As(err, &ue) && ue.Upstream:
		code = 502 // upstream failures are a bad gateway, whatever status the provider used
	case errors.As(err, &he):
		code = he.Status
	case errors.As(err, &ue) && ue.Status >= 400 && ue.Status < 600:
		code = ue.Status
	}
	msg := providers.RedactText(err.Error())
	if !fromHost(r) {
		for _, f := range []struct{ dir, name string }{{store.DataDir, "the data folder"}, {s.cfg.CustomDir, "custom"}, {s.cfg.Root, "TradeCraft's folder"}} {
			if len(f.dir) > 1 {
				msg = strings.ReplaceAll(msg, f.dir, f.name)
			}
		}
	}
	if tried := series.TriedOf(err); len(tried) > 0 {
		// The sources a chart's load tried, for its message: names and plain words, no text of an upstream's.
		// A browser elsewhere is told that a missing key is added on the host: it can't type one.
		if !fromHost(r) {
			tried = slices.Clone(tried)
			for i := range tried {
				tried[i].KeyOnHost = tried[i].NoKey
			}
		}
		sendJSON(w, code, map[string]any{"error": msg, "tried": tried})
		return
	}
	sendJSON(w, code, map[string]string{"error": msg})
}

func sendJSON(w http.ResponseWriter, status int, v any) {
	b, err := jsonx.Marshal(v)
	if err != nil {
		status = 500
		b, _ = json.Marshal(map[string]string{"error": err.Error()})
	}
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	w.Write(b)
}

func sendText(w http.ResponseWriter, status int, text string) {
	w.Header().Set("Content-Type", "text/plain; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	io.WriteString(w, text)
}

// ReadBody decodes a JSON object body (up to limit bytes) into out.
func ReadBody(r *http.Request, limit int64, out any) error {
	b, err := io.ReadAll(io.LimitReader(r.Body, limit+1))
	if err != nil {
		return Errorf(400, "Couldn't read the request")
	}
	if int64(len(b)) > limit {
		return Errorf(413, "Request too large")
	}
	if len(strings.TrimSpace(string(b))) == 0 {
		b = []byte("{}")
	}
	var probe any
	if json.Unmarshal(b, &probe) != nil {
		return Errorf(400, "The request body isn't valid JSON")
	}
	if _, ok := probe.(map[string]any); !ok {
		return Errorf(400, "The request body must be a JSON object")
	}
	if out == nil {
		return nil
	}
	if err := json.Unmarshal(b, out); err != nil {
		return Errorf(400, "%s", err.Error())
	}
	return nil
}

// ReadText returns a raw text body (CSV imports), up to limit bytes.
func ReadText(r *http.Request, limit int64) (string, error) {
	b, err := io.ReadAll(io.LimitReader(r.Body, limit+1))
	if err != nil {
		return "", Errorf(400, "Couldn't read the request")
	}
	if int64(len(b)) > limit {
		return "", Errorf(413, "The file is over %d MB", limit/1_000_000)
	}
	return string(b), nil
}

// ---------- the front door ----------

// ServeHTTP checks the address the caller typed, lets a browser on another machine in only once it is
// paired (pairing.go), checks writes, then routes. /pair and /licenses answer before the pairing gate. Until
// a browser is let in its requests get little time (limits.go).
func (s *Server) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if !fromHost(r) {
		atTheDoor(w)
	}
	if !s.hostAllowed(r) {
		sendText(w, 403, "Forbidden: TradeCraft only answers to this computer.")
		return
	}
	if strings.HasPrefix(r.URL.Path, "/api/") && r.Header.Get("Sec-Fetch-Site") == "cross-site" {
		// Another website's page couldn't read the answer, but its requests would count at the providers.
		sendJSON(w, 403, map[string]string{"error": "TradeCraft's API doesn't answer other websites' pages"})
		return
	}
	if s.pairing.hostOn && !fromHost(r) {
		// A browser paired with the host code is the host from here on (fromHost); gate reads the mark too.
		if b := s.pairing.paired(r); b != nil {
			r = r.WithContext(withBrowser(r.Context(), b))
		}
	}
	if r.URL.Path == "/pair" || strings.HasPrefix(r.URL.Path, "/pair/") {
		s.servePair(w, r)
		return
	}
	if r.URL.Path == "/licenses" { // public: the third-party licences (routes_licenses.go)
		serveLicenses(w, r)
		return
	}
	r, stop, ok := s.gate(w, r)
	if !ok {
		return
	}
	defer stop()
	if !s.allowed(r) {
		sendText(w, 403, "Forbidden: TradeCraft only answers to this computer.")
		return
	}
	letIn(w, r)
	s.mux.ServeHTTP(w, r)
}

// The server only answers to this machine's browser. Writes need a custom header, which a
// random website can't add to a cross-site request, and the pages can't be in another website's frame
// (frame-ancestors), so other pages can't drive the terminal.
func (s *Server) allowed(r *http.Request) bool {
	if !s.hostAllowed(r) {
		return false
	}
	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		if r.Header.Get("x-qt") != "1" {
			return false
		}
		if origin := r.Header.Get("Origin"); origin != "" {
			u, err := url.Parse(origin)
			if err != nil || u.Host == "" || u.Host != r.Host {
				return false // "null" and other opaque origins
			}
		}
	}
	return true
}

// hostAllowed reports whether r's Host is a name of this server: loopback, one of the machine's addresses
// when it listens on the network, or one of Config.HostNames. A website that points its own name at this
// machine (DNS rebinding) is refused.
func (s *Server) hostAllowed(r *http.Request) bool {
	if loopbackName(r.Host) {
		return true
	}
	host := r.Host
	if h, _, err := net.SplitHostPort(host); err == nil {
		host = h
	}
	host = strings.Trim(host, "[]")
	for _, n := range s.cfg.HostNames {
		if strings.EqualFold(n, host) {
			return true
		}
	}
	for _, a := range s.lanAddresses() {
		if a == host {
			return true
		}
	}
	return false
}

func (s *Server) lanAddresses() []string {
	if s.cfg.Host == "127.0.0.1" || s.cfg.Host == "localhost" {
		return nil
	}
	return LANAddresses()
}

// LANAddresses lists this machine's interface addresses.
func LANAddresses() []string {
	var out []string
	addrs, _ := net.InterfaceAddrs()
	for _, a := range addrs {
		if ipn, ok := a.(*net.IPNet); ok {
			out = append(out, ipn.IP.String())
		}
	}
	return out
}

// ---------- static files ----------

// csp lets a page run only the app's own script files, send its forms only here, reach only this server and
// the exchange's live prices, show pictures only from here or made in the page, have no frames, and be in
// no other website's frame. Its styles are its own, inline ones included, and Google's for the fonts
// (index.html), which come from there too.
const csp = "script-src 'self'; object-src 'none'; base-uri 'self'; " +
	"style-src 'self' 'unsafe-inline' https://fonts.googleapis.com; font-src 'self' https://fonts.gstatic.com; " + webapp.Reach + "; frame-ancestors 'none'"

var mime = map[string]string{
	".html":  "text/html; charset=utf-8",
	".js":    "text/javascript; charset=utf-8",
	".mjs":   "text/javascript; charset=utf-8",
	".css":   "text/css; charset=utf-8",
	".json":  "application/json",
	".svg":   "image/svg+xml",
	".png":   "image/png",
	".ico":   "image/x-icon",
	".txt":   "text/plain; charset=utf-8",
	".woff2": "font/woff2",
}

// redirect sends the browser to to with r's query, by a 302: a later version may put something else at the old
// address, so the browser mustn't keep the answer.
func redirect(w http.ResponseWriter, r *http.Request, to string) {
	if r.URL.RawQuery != "" {
		to += "?" + r.URL.RawQuery
	}
	w.Header().Set("Cache-Control", "no-cache")
	http.Redirect(w, r, to, http.StatusFound)
}

func serveFile(w http.ResponseWriter, fsys fs.FS, rel string) {
	rel = path.Clean("/" + rel)[1:]
	if rel == "" || !fs.ValidPath(rel) {
		sendText(w, 403, "Forbidden")
		return
	}
	b, err := fs.ReadFile(fsys, rel)
	if err != nil {
		sendText(w, 404, "Not found")
		return
	}
	ext := path.Ext(rel)
	ct := mime[ext]
	if ct == "" {
		ct = "application/octet-stream"
	}
	w.Header().Set("Content-Type", ct)
	if ext == ".html" {
		// Only the app's own script files run: text that slips into the page as HTML can't execute.
		w.Header().Set("Content-Security-Policy", csp)
	}
	if strings.HasPrefix(rel, "vendor/") {
		w.Header().Set("Cache-Control", "public, max-age=86400")
	} else {
		w.Header().Set("Cache-Control", "no-cache")
	}
	w.WriteHeader(200)
	w.Write(b)
}

// ---------- core routes ----------

func (s *Server) routesCore() {
	// The classic page, deprecated: what /app doesn't do yet stays in reach here for this release. Its
	// scripts and styles stay at /css/, /js/, /lib/ and /vendor/, which its relative addresses name, so
	// /classic/ goes to /classic.
	classic := func(w http.ResponseWriter, r *http.Request) { serveFile(w, s.cfg.Web, "index.html") }
	s.mux.HandleFunc("GET /classic", classic)
	s.mux.HandleFunc("GET /classic/", func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/classic/" {
			sendText(w, 404, "Not found")
			return
		}
		redirect(w, r, "/classic")
	})
	if s.app {
		// The page at /app is what a browser gets: / goes there with its query, so /?symbol=AAPL still opens AAPL.
		s.mux.HandleFunc("GET /{$}", func(w http.ResponseWriter, r *http.Request) { redirect(w, r, "/app") })
	} else {
		// A server built without the program (go generate failed or wasn't run) keeps the classic page at /,
		// which works, rather than send the browser to a page that only says how to build it.
		s.mux.HandleFunc("GET /{$}", classic)
	}
	if s.cfg.App != nil {
		app := webapp.Handler(s.cfg.App)
		s.mux.Handle("GET /app", app)
		s.mux.Handle("GET /app/", app)
	}
	s.mux.HandleFunc("GET /custom/", func(w http.ResponseWriter, r *http.Request) {
		serveFile(w, os.DirFS(s.cfg.CustomDir), strings.TrimPrefix(r.URL.Path, "/custom/"))
	})
	s.mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet && r.Method != http.MethodHead {
			sendJSON(w, 404, map[string]string{"error": "Unknown endpoint"})
			return
		}
		rel := strings.TrimPrefix(r.URL.Path, "/")
		// TradingView's addresses with this server's host, /chart/<id>/ or /screener/, are the page's under
		// /app. A file of the classic page's comes first.
		if s.app && webapp.IsPage("/app"+r.URL.Path) {
			if _, err := fs.Stat(s.cfg.Web, path.Clean("/" + rel)[1:]); err != nil {
				redirect(w, r, "/app"+r.URL.Path)
				return
			}
		}
		serveFile(w, s.cfg.Web, rel)
	})

	s.mux.HandleFunc("/api/", func(w http.ResponseWriter, r *http.Request) {
		sendJSON(w, 404, map[string]string{"error": "Unknown endpoint"})
	})

	s.api("GET /api/health", func(r *http.Request) (any, error) {
		h := map[string]any{
			"ok":      true,
			"app":     "tradecraft",
			"root":    s.cfg.Root,
			"dataDir": store.DataDir,
			// A page compares this with the one it was loaded with, to see whether its changes belong here.
			"dataDirId": s.dataDirID,
			"version":   version.Short(),
			"runtime":   "go",
			"platform":  platform(),
			// PATCH /api/state leaves the drawings of symbols that it doesn't have.
			"drawingsBySymbol": true,
			// PATCH /api/state?drawingsRev= is refused when the drawings aren't those of that revision.
			"drawingsRev": true,
			// PATCH /api/state leaves the layouts whose ids it doesn't have.
			"layoutsById": true,
			// PATCH /api/state takes settingsChanged, panesChanged and layoutsFrom, which a server from
			// before them would store as keys of the state.
			"stateChanges": true,
			// PATCH /api/state?n= takes a page's changes in the order of their numbers and answers which
			// of them it took, and reads "after", "settingsKeysChanged" and "listsChanged".
			"patchNumbers": true,
		}
		s.healthMu.Lock()
		extras := append([]func(map[string]any){}, s.healthExtras...)
		s.healthMu.Unlock()
		for _, f := range extras {
			f(h)
		}
		if !fromHost(r) {
			// The host's own programs find their server by its folders (instance.Serves). A browser on another
			// machine has dataDirId, and no use for where they are.
			delete(h, "root")
			delete(h, "dataDir")
			if b, ok := h["bars"].(map[string]any); ok {
				delete(b, "fill") // it names the symbols the host charts
			}
			if ks, ok := h["keyStore"].(map[string]any); ok && ks["error"] != nil {
				ks["error"] = "it can't be used: the host's TradeCraft says why"
			}
		}
		return h, nil
	})

	s.mux.HandleFunc("GET /api/events", s.events.ServeHTTP)

	// The host's only: it sends a request from this computer, which reaches what other machines don't.
	s.api("POST /api/webhook-test", func(r *http.Request) (any, error) {
		if err := hostOnly(r, "test a webhook"); err != nil {
			return nil, err
		}
		var body struct {
			URL string `json:"url"`
		}
		if err := ReadBody(r, 2e6, &body); err != nil {
			return nil, err
		}
		if !webhookRe.MatchString(body.URL) {
			return nil, Errorf(400, "Webhook must be an http(s) URL")
		}
		payload := `{"text":"TradeCraft test alert","content":"TradeCraft test alert"}`
		req, err := http.NewRequestWithContext(r.Context(), http.MethodPost, body.URL, strings.NewReader(payload))
		if err != nil {
			return nil, Errorf(400, "Webhook must be an http(s) URL")
		}
		req.Header.Set("Content-Type", "application/json")
		c := &http.Client{Timeout: 10 * time.Second, Transport: httpx.Client.Transport}
		res, err := alerts.Send(c, req)
		if err != nil {
			return nil, err
		}
		res.Body.Close()
		reply := map[string]any{"ok": res.StatusCode >= 200 && res.StatusCode < 300, "status": res.StatusCode}
		if to, err := res.Location(); err == nil && res.StatusCode >= 300 && res.StatusCode < 400 {
			reply["redirectsTo"] = to.String() // it isn't followed: this is the address to set
		}
		return reply, nil
	})

	s.api("POST /api/shutdown", func(r *http.Request) (any, error) {
		if !fromHost(r) {
			return nil, Errorf(403, "Only the computer TradeCraft runs on can stop it")
		}
		if s.Shutdown != nil {
			go func() {
				time.Sleep(100 * time.Millisecond)
				s.Shutdown()
			}()
		}
		return map[string]bool{"ok": true}, nil
	})
}

var webhookRe = regexp.MustCompile(`(?i)^https?://[^\s]+$`)

// AppBuilt is whether / goes to /app: whether the server was built with the page's program. Without it the
// address to open is the server's base, where the classic page is.
func (s *Server) AppBuilt() bool { return s.app }

// Paper is the paper engine, nil without a state: the desktop process notifies about its executions.
func (s *Server) Paper() *engine.Engine { return s.paper }
