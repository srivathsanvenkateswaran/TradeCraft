package server

import (
	"strings"
	"testing"

	"tradecraft/internal/notices"
)

// /licenses is the third-party notices as plain text. It is public: a browser that isn't paired may read
// what the software it is about to pair with is made of. The host-name check still applies.
func TestLicensesRoute(t *testing.T) {
	s := pairServer(t)
	for _, c := range []caller{host, laptop} {
		for _, method := range []string{"GET", "HEAD"} {
			w := c.do(s, method, "/licenses", "")
			if w.Code != 200 {
				t.Fatalf("%s %s from %s: %d %s", method, "/licenses", c.addr, w.Code, w.Body)
			}
			if ct := w.Header().Get("Content-Type"); ct != "text/plain; charset=utf-8" {
				t.Errorf("Content-Type %q", ct)
			}
			if w.Header().Get("X-Content-Type-Options") != "nosniff" {
				t.Error("no nosniff: a browser could read the text as something else")
			}
			if method == "GET" && (w.Body.String() != notices.Text() || !strings.HasPrefix(w.Body.String(), "Third-party licences in TradeCraft")) {
				t.Errorf("GET from %s: the body starts %.80q", c.addr, w.Body.String())
			}
		}
	}
	// Answering /licenses lets nothing else through.
	if w := laptop.do(s, "GET", "/licenses/../api/state", ""); w.Code == 200 {
		t.Errorf("a path past /licenses answered: %d", w.Code)
	}
	if w := laptop.do(s, "GET", "/api/health", ""); w.Code != 401 {
		t.Errorf("after /licenses the API answered an unpaired browser: %d", w.Code)
	}
	if w := laptop.do(s, "POST", "/licenses", "", "x-qt", "1", "Origin", "http://pi.local:3777"); w.Code == 200 {
		t.Errorf("POST /licenses: %d", w.Code)
	}
	// A name the server doesn't answer to (DNS rebinding) is refused, paired or not.
	evil := caller{addr: "192.168.1.20:51000", host: "evil.example:3777"}
	if w := evil.do(s, "GET", "/licenses", ""); w.Code != 403 {
		t.Errorf("GET /licenses on evil.example: %d", w.Code)
	}
}
