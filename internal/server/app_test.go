package server_test

import (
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

// The new version's page is at /app when the server has one, and / is today's either way.
func TestAppRoute(t *testing.T) {
	page := fstest.MapFS{"index.html": {Data: []byte("the new page")}, "boot.js": {Data: []byte("// boot")}}
	for _, tc := range []struct {
		name string
		app  fstest.MapFS
		want map[string]int
	}{
		{"with the page", page, map[string]int{"/": 200, "/app": 200, "/app/": 200, "/app?symbol=X": 200, "/app/boot.js": 200,
			"/app/app.wasm": 404, "/app/x.y": 404}},
		{"without", nil, map[string]int{"/": 200, "/app": 404, "/app/": 404, "/app/boot.js": 404, "/app/app.wasm": 404}},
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
				if strings.HasPrefix(path, "/app") && status == 200 && path != "/app/boot.js" {
					if got := res.Header.Get("Content-Security-Policy"); got != webapp.Policy {
						t.Errorf("%s: the policy is %q", path, got)
					}
				}
				// In a frame of another website the page would save the chart that its address asks for, and
				// could be clicked by somebody who sees something else.
				if got := res.Header.Get("Content-Security-Policy"); status == 200 && path != "/app/boot.js" && !strings.HasSuffix(got, "; frame-ancestors 'none'") {
					t.Errorf("%s can be in another website's frame: the policy is %q", path, got)
				}
			}
			if bodies["/"] != "ok" {
				t.Errorf("/ is %q, want today's page", bodies["/"])
			}
			if tc.app != nil {
				if bodies["/app"] != "the new page" || bodies["/app?symbol=X"] != "the new page" {
					t.Errorf("/app is %q", bodies["/app"])
				}
				if !strings.Contains(bodies["/app/app.wasm"], webapp.NotBuilt) {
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
