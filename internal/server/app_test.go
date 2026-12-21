package server_test

import (
	"bytes"
	"compress/gzip"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"testing/fstest"

	"tradecraft/internal/server"
	"tradecraft/internal/store"
	"tradecraft/internal/webapp"
)

// gzipped is b packed as app.wasm.gz is.
func gzipped(b string) []byte {
	var buf bytes.Buffer
	z := gzip.NewWriter(&buf)
	z.Write([]byte(b))
	z.Close()
	return buf.Bytes()
}

// builtPage is a page with its program, as go generate leaves dist.
func builtPage() fstest.MapFS {
	return fstest.MapFS{"index.html": {Data: []byte("the new page")}, "boot.js": {Data: []byte("// boot")},
		"app.wasm.gz": {Data: gzipped("\x00asm")}}
}

// The new version's page is at /app when the server has one. / goes there when the page has its program; without
// it (go generate failed or wasn't run) / stays the classic page, which works, and /app says how to build the
// program. /classic is the classic page in every case.
func TestAppRoute(t *testing.T) {
	page := fstest.MapFS{"index.html": {Data: []byte("the new page")}, "boot.js": {Data: []byte("// boot")}}
	for _, tc := range []struct {
		name  string
		app   fstest.MapFS
		want  map[string]int
		slash string // what / shows, after a redirect
	}{
		{"with the page and its program", builtPage(), map[string]int{"/": 200, "/classic": 200, "/app": 200, "/app/": 200,
			"/app?symbol=X": 200, "/app/boot.js": 200, "/app/app.wasm": 200, "/app/x.y": 404}, "the new page"},
		{"with the page but no program", page, map[string]int{"/": 200, "/classic": 200, "/app": 200, "/app/": 200, "/app?symbol=X": 200, "/app/boot.js": 200,
			"/app/app.wasm": 404, "/app/x.y": 404}, "ok"},
		{"without", nil, map[string]int{"/": 200, "/classic": 200, "/app": 404, "/app/": 404, "/app/boot.js": 404, "/app/app.wasm": 404}, "ok"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			oldDir := store.DataDir
			store.DataDir = t.TempDir()
			t.Cleanup(func() { store.DataDir = oldDir })
			cfg := server.Config{CustomDir: t.TempDir()}
			if tc.app != nil {
				cfg.App = tc.app
			}
			s := newServer(t, cfg)
			srv := httptest.NewServer(s)
			t.Cleanup(func() {
				srv.Close()
				if err := s.State().Close(); err != nil {
					t.Error(err)
				}
			})
			bodies := map[string]string{}
			for path, status := range tc.want {
				res, err := http.Get(srv.URL + path)
				if err != nil {
					t.Fatal(err)
				}
				b, _ := io.ReadAll(res.Body)
				res.Body.Close()
				if res.StatusCode != status {
					t.Errorf("%s: %d %s, want %d", path, res.StatusCode, b, status)
				}
				bodies[path] = string(b)
				if strings.HasPrefix(path, "/app") && status == 200 && path != "/app/boot.js" && path != "/app/app.wasm" {
					if got := res.Header.Get("Content-Security-Policy"); got != webapp.Policy {
						t.Errorf("%s: the policy is %q", path, got)
					}
				}
				// In a frame of another website the page would save the chart that its address asks for, and
				// could be clicked by somebody who sees something else.
				if got := res.Header.Get("Content-Security-Policy"); status == 200 && path != "/app/boot.js" && path != "/app/app.wasm" && !strings.HasSuffix(got, "; frame-ancestors 'none'") {
					t.Errorf("%s can be in another website's frame: the policy is %q", path, got)
				}
			}
			if bodies["/"] != tc.slash {
				t.Errorf("/ is %q, want %q", bodies["/"], tc.slash)
			}
			if bodies["/classic"] != "ok" {
				t.Errorf("/classic is %q, want the classic page", bodies["/classic"])
			}
			if tc.app != nil {
				if bodies["/app"] != "the new page" || bodies["/app?symbol=X"] != "the new page" {
					t.Errorf("/app is %q", bodies["/app"])
				}
				if built := webapp.Built(tc.app); built == strings.Contains(bodies["/app/app.wasm"], webapp.NotBuilt) {
					t.Errorf("/app/app.wasm says %q", bodies["/app/app.wasm"])
				}
			}
			// A write under /app is no route of the page's.
			req, _ := http.NewRequest("POST", srv.URL+"/app/boot.js", nil)
			req.Header.Set("x-qt", "1")
			res, err := http.DefaultClient.Do(req)
			if err != nil {
				t.Fatal(err)
			}
			res.Body.Close()
			if res.StatusCode != 404 {
				t.Errorf("POST /app/boot.js: %d", res.StatusCode)
			}
		})
	}
}

// AppBuilt says whether / goes to /app, which is what the server prints and opens.
func TestAppBuiltIsDecidedByTheProgram(t *testing.T) {
	for name, tc := range map[string]struct {
		app  fstest.MapFS
		want bool
	}{"built": {builtPage(), true}, "no program": {fstest.MapFS{"index.html": {Data: []byte("x")}}, false}, "no page": {nil, false}} {
		cfg := server.Config{CustomDir: t.TempDir()}
		if tc.app != nil {
			cfg.App = tc.app
		}
		if got := newServer(t, cfg).AppBuilt(); got != tc.want {
			t.Errorf("%s: AppBuilt is %v", name, got)
		}
	}
}

// / sends a browser to /app with its query, and TradingView's own paths on this host to theirs under /app, so a
// layout's address and an address with ?symbol= keep working. The classic page's files stay where it asks for them.
func TestRootGoesToTheApp(t *testing.T) {
	oldDir := store.DataDir
	store.DataDir = t.TempDir()
	t.Cleanup(func() { store.DataDir = oldDir })
	cfg := server.Config{CustomDir: t.TempDir(), App: builtPage()}
	s := newServer(t, cfg)
	srv := httptest.NewServer(s)
	t.Cleanup(func() {
		srv.Close()
		if err := s.State().Close(); err != nil {
			t.Error(err)
		}
	})
	client := &http.Client{CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	for path, want := range map[string]string{
		"/":                                    "/app",
		"/?symbol=BINANCE:BTCUSDT&interval=4h": "/app?symbol=BINANCE:BTCUSDT&interval=4h",
		"/chart/abc123/":                       "/app/chart/abc123/",
		"/chart/abc123/?symbol=AAPL":           "/app/chart/abc123/?symbol=AAPL",
		"/chart/abc123":                        "/app/chart/abc123",
		"/screener/":                           "/app/screener/",
		"/heatmap/stock/":                      "/app/heatmap/stock/",
		"/symbols/NASDAQ-AAPL/financials-overview/": "/app/symbols/NASDAQ-AAPL/financials-overview/",
		"/classic/":     "/classic",
		"/classic/?x=1": "/classic?x=1",
	} {
		for _, method := range []string{"GET", "HEAD"} {
			req, _ := http.NewRequest(method, srv.URL+path, nil)
			res, err := client.Do(req)
			if err != nil {
				t.Fatal(err)
			}
			res.Body.Close()
			if res.StatusCode != http.StatusFound || res.Header.Get("Location") != want {
				t.Errorf("%s %s: %d to %q, want 302 to %q", method, path, res.StatusCode, res.Header.Get("Location"), want)
			}
		}
	}
	for path, status := range map[string]int{
		"/classic": 200, "/classic?symbol=AAPL": 200, "/index.html": 200,
		"/chart/not%20an%20id/": 404, "/classic/x": 404, "/nothing.js": 404,
	} {
		res, err := client.Get(srv.URL + path)
		if err != nil {
			t.Fatal(err)
		}
		b, _ := io.ReadAll(res.Body)
		res.Body.Close()
		if res.StatusCode != status {
			t.Errorf("%s: %d %s, want %d", path, res.StatusCode, b, status)
		}
		if status == 200 && string(b) != "ok" {
			t.Errorf("%s is %q, want the classic page", path, b)
		}
	}
	// A write to / is no page's.
	req, _ := http.NewRequest("POST", srv.URL+"/", nil)
	req.Header.Set("x-qt", "1")
	res, err := client.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	res.Body.Close()
	if res.StatusCode == http.StatusFound {
		t.Errorf("POST / was sent on")
	}
}
