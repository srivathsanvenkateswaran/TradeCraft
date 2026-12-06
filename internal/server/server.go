// Package server is TradeCraft's local HTTP server: the web UI, the JSON API and the
// server-sent event stream. Each feature area registers its routes from its own
// routes_<area>.go file through register(), so areas can be built independently.
package server

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"log"
	"net"
	"net/http"
	"net/http/httputil"
	"net/url"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"time"

	"tradecraft/internal/httpx"
	"tradecraft/internal/jsonx"
)

// Version of the TradeCraft server.
const Version = "0.1.0"

// Config is how the server is set up.
type Config struct {
	Host      string // interface to listen on (127.0.0.1 by default)
	Web       fs.FS  // the UI files (index.html, css, js, lib, vendor)
	CustomDir string // folder of custom indicator .js files
	Root      string // project folder, reported by /api/health
	// Legacy, when set, is the URL of the Node reference server. API routes TradeCraft
	// hasn't ported yet are forwarded there, so the app works while the port is in progress.
	Legacy string
}

// Server holds the routes and shared state.
type Server struct {
	cfg    Config
	mux    *http.ServeMux
	events *Hub
	legacy *httputil.ReverseProxy

	healthMu     sync.Mutex
	healthExtras []func(map[string]any)

	// Shutdown is called by POST /api/shutdown (the installer uses it to stop a running copy).
	Shutdown func()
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

// New builds a server with every registered area wired in.
func New(cfg Config) *Server {
	if cfg.Host == "" {
		cfg.Host = "127.0.0.1"
	}
	s := &Server{cfg: cfg, mux: http.NewServeMux(), events: NewHub()}
	if cfg.Legacy != "" {
		if u, err := url.Parse(cfg.Legacy); err == nil {
			s.legacy = legacyProxy(u)
		}
	}
	s.routesCore()
	areaMu.Lock()
	for _, f := range areas {
		f(s)
	}
	areaMu.Unlock()
	return s
}

// Events is the server-sent event hub (alerts pop up in the browser through it).
func (s *Server) Events() *Hub { return s.events }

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
		v, err := fn(r)
		if err != nil {
			writeErr(w, err)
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

func writeErr(w http.ResponseWriter, err error) {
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
	sendJSON(w, code, map[string]string{"error": err.Error()})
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

// ServeHTTP checks the caller is this machine's browser, then routes.
func (s *Server) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if !s.allowed(r) {
		sendText(w, 403, "Forbidden: TradeCraft only answers to this computer.")
		return
	}
	s.mux.ServeHTTP(w, r)
}

// The server only answers to this machine's browser. Writes need a custom header, which a
// random website can't add to a cross-site request, so other pages can't drive the terminal.
func (s *Server) allowed(r *http.Request) bool {
	host := r.Host
	if h, _, err := net.SplitHostPort(host); err == nil {
		host = h
	}
	host = strings.Trim(host, "[]")
	ok := host == "localhost" || host == "127.0.0.1" || host == "::1"
	if !ok {
		for _, a := range s.lanAddresses() {
			if a == host {
				ok = true
				break
			}
		}
	}
	if !ok {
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

const csp = "script-src 'self'; object-src 'none'; base-uri 'self'"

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
	s.mux.HandleFunc("GET /{$}", func(w http.ResponseWriter, r *http.Request) { serveFile(w, s.cfg.Web, "index.html") })
	s.mux.HandleFunc("GET /custom/", func(w http.ResponseWriter, r *http.Request) {
		serveFile(w, os.DirFS(s.cfg.CustomDir), strings.TrimPrefix(r.URL.Path, "/custom/"))
	})
	s.mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet && r.Method != http.MethodHead {
			sendJSON(w, 404, map[string]string{"error": "Unknown endpoint"})
			return
		}
		serveFile(w, s.cfg.Web, strings.TrimPrefix(r.URL.Path, "/"))
	})

	// Anything under /api/ that no area claims: the Node reference server during the port, else 404.
	s.mux.HandleFunc("/api/", func(w http.ResponseWriter, r *http.Request) {
		if s.legacy != nil {
			s.legacy.ServeHTTP(w, r)
			return
		}
		sendJSON(w, 404, map[string]string{"error": "Unknown endpoint"})
	})

	s.api("GET /api/health", func(r *http.Request) (any, error) {
		h := map[string]any{
			"ok":       true,
			"app":      "tradecraft",
			"root":     s.cfg.Root,
			"version":  Version,
			"runtime":  "go",
			"platform": platform(),
		}
		s.healthMu.Lock()
		extras := append([]func(map[string]any){}, s.healthExtras...)
		s.healthMu.Unlock()
		for _, f := range extras {
			f(h)
		}
		return h, nil
	})

	s.mux.HandleFunc("GET /api/events", s.events.ServeHTTP)

	s.api("POST /api/webhook-test", func(r *http.Request) (any, error) {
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
		res, err := c.Do(req)
		if err != nil {
			return nil, err
		}
		res.Body.Close()
		return map[string]any{"ok": res.StatusCode >= 200 && res.StatusCode < 300, "status": res.StatusCode}, nil
	})

	s.api("POST /api/shutdown", func(r *http.Request) (any, error) {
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

// legacyProxy forwards to the Node reference server, rewriting Host and Origin so its
// same-machine checks pass.
func legacyProxy(target *url.URL) *httputil.ReverseProxy {
	return &httputil.ReverseProxy{
		Rewrite: func(pr *httputil.ProxyRequest) {
			pr.SetURL(target)
			pr.Out.Host = target.Host
			if pr.Out.Header.Get("Origin") != "" {
				pr.Out.Header.Set("Origin", target.Scheme+"://"+target.Host)
			}
		},
		FlushInterval: -1,
		ErrorHandler: func(w http.ResponseWriter, r *http.Request, err error) {
			log.Printf("legacy proxy: %v", err)
			sendJSON(w, 502, map[string]string{"error": "This feature isn't ported to Go yet and the legacy server isn't reachable"})
		},
	}
}

// ProjectRoot finds the folder holding go.mod and web/, starting from dir and walking up.
func ProjectRoot(dir string) string {
	for d := dir; ; d = filepath.Dir(d) {
		if _, err := os.Stat(filepath.Join(d, "web", "index.html")); err == nil {
			return d
		}
		if filepath.Dir(d) == d {
			return dir
		}
	}
}
