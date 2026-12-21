package server

import (
	"context"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"testing/fstest"
	"time"

	"tradecraft/internal/alerts"
	"tradecraft/internal/httpx"
	"tradecraft/internal/ptq"
	"tradecraft/internal/store"
)

// access is who may use a route, with a request to ask it with.
type access struct {
	pattern      string // as it is registered; "" for what ServeHTTP answers itself
	method, path string
	body         string
	paired       bool // a paired browser may use it, not the host only
	open         bool // a browser that isn't paired may too
}

const (
	get, put, post, patch, del = "GET", "PUT", "POST", "PATCH", "DELETE"
	shared, hostsOnly          = true, false
)

// accessTable has every route. A new route gets a row here, and README.md and docs/api.md say it when it
// is the host's only.
var accessTable = []access{
	// Pages and files
	{pattern: "GET /{$}", method: get, path: "/", paired: shared},
	{pattern: "/", method: get, path: "/js/app.js", paired: shared},
	{pattern: "GET /app", method: get, path: "/app", paired: shared},
	{pattern: "GET /classic", method: get, path: "/classic", paired: shared},
	{pattern: "GET /classic/", method: get, path: "/classic/", paired: shared},
	{pattern: "GET /app/", method: get, path: "/app/boot.js", paired: shared},
	{pattern: "GET /custom/", method: get, path: "/custom/none.js", paired: shared},
	{method: get, path: "/licenses", paired: shared, open: true},
	{method: get, path: "/pair", paired: shared, open: true},

	// The server
	{pattern: "/api/", method: get, path: "/api/none", paired: shared},
	{pattern: "GET /api/health", method: get, path: "/api/health", paired: shared},
	{pattern: "GET /api/events", method: get, path: "/api/events", paired: shared},
	{pattern: "POST /api/raise", method: post, path: "/api/raise", paired: shared},
	{pattern: "POST /api/shutdown", method: post, path: "/api/shutdown", paired: hostsOnly},
	{pattern: "GET /api/pairing", method: get, path: "/api/pairing", paired: hostsOnly},
	{pattern: "POST /api/pairing/resume", method: post, path: "/api/pairing/resume", paired: hostsOnly},
	{pattern: "POST /api/pairing/host-code", method: post, path: "/api/pairing/host-code", paired: hostsOnly},
	{pattern: "DELETE /api/pairing/browsers/{id}", method: del, path: "/api/pairing/browsers/none", paired: hostsOnly},

	// Charts, lists and drawings
	{pattern: "GET /api/state", method: get, path: "/api/state", paired: shared},
	{pattern: "GET /api/state/drawings", method: get, path: "/api/state/drawings", paired: shared},
	{pattern: "PUT /api/state", method: put, path: "/api/state", body: `{}`, paired: shared},
	{pattern: "PATCH /api/state", method: patch, path: "/api/state", body: `{}`, paired: shared},

	// Alerts
	{pattern: "/api/alerts", method: get, path: "/api/alerts", paired: shared},
	{pattern: "/api/alerts", method: post, path: "/api/alerts", body: `{}`, paired: shared},
	{pattern: "/api/alerts", method: post, path: "/api/alerts", body: `{"webhook":"http://127.0.0.1:1/"}`, paired: hostsOnly},
	{pattern: "/api/alerts/", method: get, path: "/api/alerts/log", paired: shared},
	{pattern: "/api/alerts/", method: patch, path: "/api/alerts/none", body: `{}`, paired: shared},
	{pattern: "/api/alerts/", method: patch, path: "/api/alerts/none", body: `{"webhook":"http://127.0.0.1:1/"}`, paired: hostsOnly},
	{pattern: "/api/alerts/", method: del, path: "/api/alerts/none", paired: shared},
	{pattern: "POST /api/webhook-test", method: post, path: "/api/webhook-test", body: `{}`, paired: hostsOnly},

	// Live prices
	{pattern: "POST /api/live/subscribe", method: post, path: "/api/live/subscribe", body: "{}", paired: shared},

	// Indicators, tests and files
	{pattern: "GET /api/indicators", method: get, path: "/api/indicators", paired: shared},
	{pattern: "GET /api/indicators/custom", method: get, path: "/api/indicators/custom", paired: shared},
	{pattern: "POST /api/indicators/compute", method: post, path: "/api/indicators/compute", body: `{}`, paired: shared},
	{pattern: "GET /api/custom", method: get, path: "/api/custom", paired: shared},
	{pattern: "POST /api/custom", method: post, path: "/api/custom", body: `{}`, paired: hostsOnly},
	{pattern: "DELETE /api/custom/{file...}", method: del, path: "/api/custom/none.js", paired: hostsOnly},
	{pattern: "POST /api/scan", method: post, path: "/api/scan", body: `{}`, paired: shared},
	{pattern: "POST /api/backtest", method: post, path: "/api/backtest", body: `{}`, paired: shared},
	{pattern: "/api/imports", method: get, path: "/api/imports", paired: shared},
	{pattern: "POST /api/import/bars", method: post, path: "/api/import/bars?name=X", body: "x", paired: shared},
	{pattern: "POST /api/import/signal", method: post, path: "/api/import/signal?name=X", body: "x", paired: hostsOnly},

	// Sources
	{pattern: "GET /api/sources", method: get, path: "/api/sources", paired: shared},
	{pattern: "POST /api/sources/{id}/test", method: post, path: "/api/sources/none/test", paired: shared},
	{pattern: "PUT /api/sources/{id}", method: put, path: "/api/sources/none", body: `{}`, paired: hostsOnly},
	{pattern: "DELETE /api/sources/{id}", method: del, path: "/api/sources/none", paired: hostsOnly},
	{pattern: "POST /api/sources/{id}/login", method: post, path: "/api/sources/none/login", body: `{}`, paired: hostsOnly},
	{pattern: "PUT /api/sources/sec/contact", method: put, path: "/api/sources/sec/contact", body: `{}`, paired: hostsOnly},

	// Market data
	{pattern: "GET /api/probe", method: get, path: "/api/probe", paired: shared},
	{pattern: "GET /api/resolve", method: get, path: "/api/resolve?symbol=BTCUSDT", paired: shared},
	{pattern: "GET /api/search", method: get, path: "/api/search?q=btc", paired: shared},
	{pattern: "GET /api/spread", method: get, path: "/api/spread?symbol=BTCUSDT", paired: shared},
	{pattern: "GET /api/candles", method: get, path: "/api/candles?symbol=BTCUSDT&tf=1D", paired: shared},
	{pattern: "GET /api/quotes", method: get, path: "/api/quotes?symbols=BTCUSDT", paired: shared},
	{pattern: "GET /api/calendar", method: get, path: "/api/calendar", paired: shared},
	{pattern: "GET /api/screener", method: get, path: "/api/screener", paired: shared},
	{pattern: "/api/earnings", method: get, path: "/api/earnings", paired: shared},
	{pattern: "/api/dividends", method: get, path: "/api/dividends", paired: shared},
	{pattern: "/api/news", method: get, path: "/api/news", paired: shared},
	{pattern: "/api/financials", method: get, path: "/api/financials?symbol=AAPL", paired: shared},

	// Paper trading
	{pattern: "GET /api/paper", method: get, path: "/api/paper", paired: shared},
	{pattern: "POST /api/paper/orders", method: post, path: "/api/paper/orders", body: `{}`, paired: shared},
	{pattern: "PATCH /api/paper/orders/{id}", method: patch, path: "/api/paper/orders/none", body: `{}`, paired: shared},
	{pattern: "DELETE /api/paper/orders/{id}", method: del, path: "/api/paper/orders/none", paired: shared},
	{pattern: "POST /api/paper/orders/{id}/group", method: post, path: "/api/paper/orders/none/group", body: `{"price":1}`, paired: shared},
	{pattern: "POST /api/paper/positions/{symbol}/close", method: post, path: "/api/paper/positions/US:AAPL/close", body: `{}`, paired: shared},
	{pattern: "POST /api/paper/positions/{symbol}/reverse", method: post, path: "/api/paper/positions/US:AAPL/reverse", paired: shared},
	{pattern: "POST /api/paper/positions/{symbol}/exits", method: post, path: "/api/paper/positions/US:AAPL/exits", body: `{}`, paired: shared},
	{pattern: "POST /api/paper/commission", method: post, path: "/api/paper/commission", body: `{"kind":"none"}`, paired: hostsOnly},
	{pattern: "POST /api/paper/reset", method: post, path: "/api/paper/reset", body: `{}`, paired: hostsOnly},
	// Every panel's data (routes_panels.go)
	{pattern: "GET /api/details", method: get, path: "/api/details?symbol=AAPL", paired: shared},
	{pattern: "GET /api/news/list", method: get, path: "/api/news/list?symbol=AAPL", paired: shared},
	{pattern: "GET /api/calendars/{kind}", method: get, path: "/api/calendars/economic", paired: shared},
	{pattern: "POST /api/screen", method: post, path: "/api/screen", body: `{"market":"us"}`, paired: shared},
	{pattern: "GET /api/heatmap", method: get, path: "/api/heatmap?market=us", paired: shared},
	{pattern: "GET /api/metrics", method: get, path: "/api/metrics?symbol=AAPL", paired: shared},
	{pattern: "GET /api/metrics/series", method: get, path: "/api/metrics/series?symbol=AAPL&metric=total_revenue", paired: shared},
	{pattern: "GET /api/financials/v2", method: get, path: "/api/financials/v2?symbol=AAPL", paired: shared},
	{pattern: "GET /api/chart-events", method: get, path: "/api/chart-events?symbol=AAPL&kinds=split", paired: shared},
	{pattern: "GET /api/chart-dividends", method: get, path: "/api/chart-dividends?symbol=AAPL", paired: shared},

	// PTQ
	{pattern: "/api/ptq/status", method: get, path: "/api/ptq/status", paired: shared},
	{pattern: "/api/ptq/overview", method: get, path: "/api/ptq/overview", paired: shared},
	{pattern: "POST /api/ptq/check", method: post, path: "/api/ptq/check", body: `{}`, paired: hostsOnly},
	{pattern: "POST /api/ptq/kill-switch", method: post, path: "/api/ptq/kill-switch", paired: hostsOnly},
	{pattern: "POST /api/ptq/arms/{id}/disarm", method: post, path: "/api/ptq/arms/none/disarm", paired: hostsOnly},
}

// nothingThere is a network on which no source has anything, and this machine's own servers answer.
type nothingThere struct{}

func (nothingThere) RoundTrip(r *http.Request) (*http.Response, error) {
	if r.URL.Hostname() == "127.0.0.1" {
		return http.DefaultTransport.RoundTrip(r)
	}
	return &http.Response{StatusCode: 404, Header: http.Header{}, Body: http.NoBody, Request: r}, nil
}

// accessServer is a server with every route, whose providers and PTQ answer without the network.
func accessServer(t *testing.T, set ...func(*Config)) *Server {
	t.Helper()
	dir, offline, ptqURL := store.DataDir, httpx.Offline, ptq.URL
	t.Cleanup(func() { store.DataDir, httpx.Offline, ptq.URL = dir, offline, ptqURL })
	Online(t, nothingThere{}) // for what asks the network with QT_OFFLINE as well
	store.DataDir, httpx.Offline, ptq.URL = t.TempDir(), true, "http://127.0.0.1:1"
	page := fstest.MapFS{"index.html": {Data: []byte("ok")}, "boot.js": {Data: []byte("ok")}, "js/app.js": {Data: []byte("ok")}}
	root, err := filepath.Abs(filepath.Join("..", "..")) // it has the fixtures
	if err != nil {
		t.Fatal(err)
	}
	cfg := Config{Root: root, Host: "0.0.0.0", Web: page, App: page, CustomDir: t.TempDir(), HostNames: []string{"pi.local"},
		ShowCode: func(string, time.Time) {}, ShowHostCode: func(string, time.Time) {}}
	for _, f := range set {
		f(&cfg)
	}
	s := New(cfg)
	alerts.Default().Stop()
	t.Cleanup(func() { s.State().Close() })
	return s
}

// ask sends a's request as c, with the header a page of this server adds. An event stream ends by itself.
func (a access) ask(s *Server, c caller, header ...string) int {
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	if a.path == "/api/events" {
		ctx, cancel = context.WithTimeout(ctx, 20*time.Millisecond)
		defer cancel()
	}
	r := httptest.NewRequestWithContext(ctx, a.method, "http://"+c.host+a.path, strings.NewReader(a.body))
	r.RemoteAddr, r.Host = c.addr, c.host
	r.Header.Set("x-qt", "1")
	for i := 0; i+1 < len(header); i += 2 {
		r.Header.Set(header[i], header[i+1])
	}
	for _, k := range c.cookies {
		r.AddCookie(k)
	}
	w := httptest.NewRecorder()
	s.ServeHTTP(w, r)
	return w.Code
}

func refused(status int) bool { return status == 401 || status == 403 }

// Every route answers who it is for: the host, a paired browser, one that isn't paired, another website's
// page in the host's browser, and a page whose own name was pointed at this machine.
func TestWhoMayUseEachRoute(t *testing.T) {
	s := accessServer(t)
	s.Shutdown = nil
	tablet := pairedLaptop(t, s)
	rebound := caller{addr: host.addr, host: "other.example:3777"}
	for _, a := range accessTable {
		t.Run(a.method+" "+a.path+" "+a.body, func(t *testing.T) {
			if a.pattern != "" {
				r := httptest.NewRequest(a.method, "http://localhost"+a.path, nil)
				if _, got := s.mux.Handler(r); got != a.pattern {
					t.Errorf("the request is for %q, not %q", got, a.pattern)
				}
			}
			if got := a.ask(s, host); refused(got) {
				t.Errorf("the host: %d", got)
			}
			if got := a.ask(s, *tablet); refused(got) == a.paired || (!a.paired && got != 403) {
				t.Errorf("a paired browser: %d", got)
			}
			api := strings.HasPrefix(a.path, "/api/")
			switch got := a.ask(s, phone); {
			case a.open && got != 200, !a.open && api && got != 401, !a.open && !api && got != http.StatusSeeOther:
				t.Errorf("a browser that isn't paired: %d", got)
			}
			if got := a.ask(s, rebound); got != 403 {
				t.Errorf("another name for this machine: %d", got)
			}
			if !api {
				return // another website may link to the pages
			}
			if got := a.ask(s, host, "Sec-Fetch-Site", "cross-site"); got != 403 {
				t.Errorf("another website's page: %d", got)
			}
			// Its writes are refused in a browser that doesn't send Sec-Fetch-Site as well.
			if a.method != get {
				if got := a.ask(s, host, "Origin", "https://other.example"); got != 403 {
					t.Errorf("another website's write: %d", got)
				}
				if got := a.ask(s, host, "x-qt", ""); got != 403 {
					t.Errorf("a write without the page's header: %d", got)
				}
			}
		})
	}
	for _, p := range s.mux.patterns {
		if !slices.ContainsFunc(accessTable, func(a access) bool { return a.pattern == p }) {
			t.Errorf("%q isn't in accessTable: say there who may use it", p)
		}
	}
}

// With -host-pairing, a browser paired with the host code may use every route the host may, from Docker's
// bridge; one paired with the ordinary code from the same address is still refused what is the host's, and
// one that isn't paired gets the way to pairing, whatever name it typed.
func TestWhoMayUseEachRouteWithHostPairing(t *testing.T) {
	s := accessServer(t, func(c *Config) { c.HostPairing = true })
	s.Shutdown = nil
	ours := bridge
	hc, _ := s.Pairing().HostCode()
	if w := ours.pair(s, hc, "/"); w.Code != 303 {
		t.Fatalf("the host code: %d", w.Code)
	}
	other := caller{addr: "172.17.0.1:40001", host: "localhost:3777"}
	if w := other.pair(s, code(t, s), "/"); w.Code != 303 {
		t.Fatalf("the code: %d", w.Code)
	}
	stranger := caller{addr: "172.17.0.1:40002", host: "localhost:3777"}
	for _, a := range accessTable {
		t.Run(a.method+" "+a.path+" "+a.body, func(t *testing.T) {
			if got := a.ask(s, ours, "Origin", "http://localhost:3777"); refused(got) {
				t.Errorf("the host's browser: %d", got)
			}
			if got := a.ask(s, other); refused(got) == a.paired || (!a.paired && got != 403) {
				t.Errorf("a browser paired with the ordinary code: %d", got)
			}
			api := strings.HasPrefix(a.path, "/api/")
			switch got := a.ask(s, stranger); {
			case a.open && got != 200, !a.open && api && got != 401, !a.open && !api && got != http.StatusSeeOther:
				t.Errorf("a browser that isn't paired: %d", got)
			}
		})
	}
}

// The forms on /pair that manage other browsers are the host's, and all of them come from this server's
// own pages.
func TestWhoMayPostThePairingForms(t *testing.T) {
	s := accessServer(t)
	tablet := pairedLaptop(t, s)
	for _, path := range []string{"/pair/resume", "/pair/revoke"} {
		for _, c := range []caller{host, *tablet, phone} {
			want := 403
			if c.addr == host.addr {
				want = 303
			}
			form := []string{"Content-Type", "application/x-www-form-urlencoded", "Origin", "http://" + c.host}
			if w := c.do(s, post, path, "id=none", form...); w.Code != want {
				t.Errorf("%s from %s: %d, want %d", path, c.addr, w.Code, want)
			}
			form[3] = "http://other.example"
			if w := c.do(s, post, path, "id=none", form...); w.Code != 403 {
				t.Errorf("%s from another website: %d", path, w.Code)
			}
		}
	}
}
