package server

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"
	"testing/fstest"
	"time"

	"tradecraft/internal/alerts"
	"tradecraft/internal/keys"
	"tradecraft/internal/store"
)

// pairServer is a server on a fresh data folder that answers to pi.local as well, with a clock the test moves.
func pairServer(t *testing.T) *Server {
	t.Helper()
	old := store.DataDir
	store.DataDir = t.TempDir()
	t.Cleanup(func() { store.DataDir = old })
	return reopen(t)
}

// reopen starts another server on the same data folder, as a restart does.
func reopen(t *testing.T, ks ...*keys.Keys) *Server {
	t.Helper()
	s := New(Config{Keys: append(ks, nil)[0], Host: "0.0.0.0", Web: fstest.MapFS{"index.html": {Data: []byte("ok")}}, CustomDir: t.TempDir(),
		HostNames: []string{"pi.local"}, ShowCode: func(string, time.Time) {}})
	alerts.Default().Stop()
	t.Cleanup(func() {
		if s.State() != nil {
			s.State().Close()
		}
	})
	return s
}

// caller is a browser: where it connects from, the address it typed and its cookies.
type caller struct {
	addr, host string
	cookies    []*http.Cookie
}

var (
	host   = caller{addr: "127.0.0.1:51000", host: "localhost:3777"}
	host6  = caller{addr: "[::1]:51000", host: "[::1]:3777"}
	laptop = caller{addr: "192.168.1.20:51000", host: "pi.local:3777"}
	phone  = caller{addr: "192.168.1.21:52000", host: "pi.local:3777"}
)

func (c *caller) do(s *Server, method, target, body string, header ...string) *httptest.ResponseRecorder {
	r := httptest.NewRequest(method, "http://"+c.host+target, strings.NewReader(body))
	r.RemoteAddr = c.addr
	r.Host = c.host
	for i := 0; i+1 < len(header); i += 2 {
		r.Header.Set(header[i], header[i+1])
	}
	for _, k := range c.cookies {
		r.AddCookie(k)
	}
	w := httptest.NewRecorder()
	s.ServeHTTP(w, r)
	for _, k := range w.Result().Cookies() {
		c.keep(k)
	}
	return w
}

func (c *caller) keep(k *http.Cookie) {
	for i, o := range c.cookies {
		if o.Name == k.Name {
			if k.MaxAge < 0 {
				c.cookies = append(c.cookies[:i], c.cookies[i+1:]...)
			} else {
				c.cookies[i] = k
			}
			return
		}
	}
	if k.MaxAge >= 0 {
		c.cookies = append(c.cookies, k)
	}
}

// pair posts code from the pairing page, as its form does.
func (c *caller) pair(s *Server, code, next string) *httptest.ResponseRecorder {
	form := url.Values{"code": {code}, "next": {next}}
	return c.do(s, "POST", "/pair", form.Encode(), "Content-Type", "application/x-www-form-urlencoded",
		"Origin", "http://"+c.host)
}

func code(t *testing.T, s *Server) string {
	t.Helper()
	c, until := s.Pairing().Code()
	if len(c) != 9 || c[4] != '-' || !until.After(time.Now()) {
		t.Fatalf("the code is %q until %v", c, until)
	}
	return c
}

// The host itself is never asked to pair, on either loopback address.
func TestTheHostNeedsNoPairing(t *testing.T) {
	s := pairServer(t)
	for _, c := range []caller{host, host6, {addr: "127.0.0.1:1", host: "127.0.0.1:3777"}} {
		for _, path := range []string{"/", "/api/health", "/api/state", "/api/alerts"} {
			if w := c.do(s, "GET", path, ""); w.Code != 200 {
				t.Errorf("%s %s: %d %s", c.addr, path, w.Code, w.Body)
			}
		}
	}
}

// Nothing answers a browser on another machine until it is paired: reads, writes, the event stream, the
// pages and their files.
func TestEveryRouteNeedsPairing(t *testing.T) {
	s := pairServer(t)
	var stopped atomic.Bool
	s.Shutdown = func() { stopped.Store(true) }
	api := []struct{ method, path, body string }{
		{"GET", "/api/health", ""}, {"GET", "/api/state", ""}, {"GET", "/api/alerts", ""}, {"GET", "/api/events", ""},
		{"GET", "/api/custom", ""}, {"GET", "/api/ptq/status", ""}, {"GET", "/api/pairing", ""},
		{"PUT", "/api/state", `{"layout":"4"}`}, {"PATCH", "/api/state", `{"layout":"4"}`},
		{"POST", "/api/alerts", `{}`}, {"POST", "/api/custom", `{}`}, {"POST", "/api/shutdown", ""},
		{"POST", "/api/ptq/kill-switch", `{}`}, {"POST", "/api/webhook-test", `{"url":"http://127.0.0.1:9/x"}`},
		{"DELETE", "/api/pairing/browsers/all", ""}, {"GET", "/api/nothing", ""},
	}
	for _, a := range api {
		w := laptop.do(s, a.method, a.path, a.body, "x-qt", "1", "Origin", "http://pi.local:3777")
		if w.Code != 401 || !strings.Contains(w.Body.String(), "/pair") {
			t.Errorf("%s %s: %d %s", a.method, a.path, w.Code, w.Body)
		}
	}
	for path, next := range map[string]string{"/": "/", "/app": "/app", "/app/boot.js": "/app/boot.js",
		"/js/app.js": "/js/app.js", "/custom/x.js": "/custom/x.js", "/?symbol=AAPL": "/?symbol=AAPL"} {
		w := laptop.do(s, "GET", path, "")
		if w.Code != 303 || w.Header().Get("Location") != "/pair?next="+url.QueryEscape(next) {
			t.Errorf("GET %s: %d to %q", path, w.Code, w.Header().Get("Location"))
		}
	}
	if stopped.Load() {
		t.Error("a browser that isn't paired stopped the server")
	}
}

// "From the host" is a loopback connection to a loopback name, without a proxy in between. A proxy's
// headers are never believed, but a request that carries them came through one.
func TestWhatCountsAsTheHost(t *testing.T) {
	s := pairServer(t)
	for name, c := range map[string]caller{
		"a loopback connection to another name": {addr: "127.0.0.1:51000", host: "pi.local:3777"},
		"a loopback name from another machine":  {addr: "192.168.1.20:51000", host: "localhost:3777"},
		"an IPv4-mapped address":                {addr: "[::ffff:192.168.1.20]:51000", host: "localhost:3777"},
	} {
		if w := c.do(s, "GET", "/api/health", ""); w.Code != 401 {
			t.Errorf("%s: %d", name, w.Code)
		}
	}
	for _, h := range []string{"X-Forwarded-For", "X-Real-Ip", "Forwarded", "X-Forwarded-Host"} {
		if w := host.do(s, "GET", "/api/health", "", h, "127.0.0.1"); w.Code != 401 {
			t.Errorf("a request with %s: %d", h, w.Code)
		}
		if w := laptop.do(s, "GET", "/api/health", "", h, "127.0.0.1"); w.Code != 401 {
			t.Errorf("a request from another machine with %s: %d", h, w.Code)
		}
	}
	// The host check comes first: a name that isn't the machine's or listed is refused outright.
	if w := (&caller{addr: "192.168.1.20:51000", host: "evil.example:3777"}).do(s, "GET", "/pair", ""); w.Code != 403 {
		t.Errorf("an unknown name: %d", w.Code)
	}
}

// The pairing page has a form and no script, and can't be framed.
func TestPairingPage(t *testing.T) {
	s := pairServer(t)
	w := laptop.do(s, "GET", "/pair?next=%2Fapp", "")
	body := w.Body.String()
	if w.Code != 200 || !strings.Contains(body, "<form") || !strings.Contains(body, `name="code"`) ||
		!strings.Contains(body, `value="/app"`) || strings.Contains(body, "<script") {
		t.Fatalf("%d %s", w.Code, body)
	}
	if code := s.Pairing().codeNow(); strings.Contains(body, code) {
		t.Error("the page from another machine shows the code")
	}
	csp := w.Header().Get("Content-Security-Policy")
	if !strings.Contains(csp, "default-src 'none'") || !strings.Contains(csp, "frame-ancestors 'none'") || strings.Contains(csp, "script-src") {
		t.Errorf("the policy is %q", csp)
	}
	if w.Header().Get("X-Frame-Options") != "DENY" || w.Header().Get("Cache-Control") != "no-store" {
		t.Errorf("headers %v", w.Header())
	}
}

// A right code pairs the browser for every route, with a cookie scripts can't read that isn't sent from
// other websites. A code pairs once.
func TestPairWithTheCode(t *testing.T) {
	s := pairServer(t)
	c := code(t, s)
	l := laptop
	w := l.pair(s, strings.ToLower(strings.ReplaceAll(c, "-", " ")), "/app")
	if w.Code != 303 || w.Header().Get("Location") != "/app" {
		t.Fatalf("%d %s to %q", w.Code, w.Body, w.Header().Get("Location"))
	}
	if len(l.cookies) != 1 {
		t.Fatalf("cookies %v", l.cookies)
	}
	k := l.cookies[0]
	if !k.HttpOnly || k.SameSite != http.SameSiteStrictMode || k.Path != "/" || k.MaxAge <= 0 {
		t.Errorf("the cookie is %+v", k)
	}
	for _, path := range []string{"/", "/api/health", "/api/state"} {
		if w := l.do(s, "GET", path, ""); w.Code != 200 {
			t.Errorf("paired, GET %s: %d %s", path, w.Code, w.Body)
		}
	}
	if w := l.do(s, "PATCH", "/api/state", `{"layout":"2"}`, "x-qt", "1"); w.Code != 200 {
		t.Errorf("paired, PATCH: %d %s", w.Code, w.Body)
	}
	// The paired page says so, and doesn't show the code.
	if w := l.do(s, "GET", "/pair", ""); w.Code != 200 || !strings.Contains(w.Body.String(), "paired") {
		t.Errorf("paired, the pairing page: %d %s", w.Code, w.Body)
	}

	p := phone
	if w := p.pair(s, c, "/"); w.Code != 403 || len(p.cookies) != 0 {
		t.Errorf("the same code twice: %d, cookies %v", w.Code, p.cookies)
	}
	if next := code(t, s); next == c {
		t.Error("the code didn't change after it paired a browser")
	}
	// A made-up cookie is no pairing.
	// The first character is swapped for another, so the forgery never equals the real value.
	first := "x"
	if strings.HasPrefix(k.Value, first) {
		first = "y"
	}
	fake := caller{addr: phone.addr, host: phone.host, cookies: []*http.Cookie{{Name: k.Name, Value: first + k.Value[1:]}}}
	if w := fake.do(s, "GET", "/api/health", ""); w.Code != 401 {
		t.Errorf("a forged cookie: %d", w.Code)
	}
}

// The form is posted from the pairing page only: not from another website, nor without an Origin. It is
// short.
func TestPairingFormFromAnotherSite(t *testing.T) {
	s := pairServer(t)
	form := url.Values{"code": {code(t, s)}}.Encode()
	big := laptop
	if w := big.do(s, "POST", "/pair", form+"&x="+strings.Repeat("a", 5000), "Content-Type", "application/x-www-form-urlencoded",
		"Origin", "http://pi.local:3777"); w.Code != 403 || len(big.cookies) != 0 {
		t.Errorf("a long form: %d", w.Code)
	}
	for _, origin := range []string{"", "null", "http://evil.example", "http://pi.local:9999"} {
		l := laptop
		h := []string{"Content-Type", "application/x-www-form-urlencoded"}
		if origin != "" {
			h = append(h, "Origin", origin)
		}
		if w := l.do(s, "POST", "/pair", form, h...); w.Code != 403 || len(l.cookies) != 0 {
			t.Errorf("Origin %q: %d, cookies %v", origin, w.Code, l.cookies)
		}
	}
}

// After pairing the browser goes back to the page it asked for, on this server only.
func TestPairingGoesBackOnlyToThisServer(t *testing.T) {
	for next, want := range map[string]string{"/app?symbol=X": "/app?symbol=X", "//evil.example/": "/",
		"/\\evil.example": "/", "https://evil.example/": "/", "": "/", "/pair": "/", "app": "/"} {
		s := pairServer(t)
		l := laptop
		if w := l.pair(s, code(t, s), next); w.Header().Get("Location") != want {
			t.Errorf("next %q: to %q, want %q", next, w.Header().Get("Location"), want)
		}
	}
}

// Wrong codes from one address pause that address; the right code doesn't get through the pause, and
// other addresses can still pair.
func TestWrongCodesPauseTheAddress(t *testing.T) {
	s := pairServer(t)
	c := code(t, s)
	l := laptop
	for i := range pairTries {
		if w := l.pair(s, "AAAA-AAAA", "/"); w.Code != 403 {
			t.Fatalf("wrong code %d: %d", i+1, w.Code)
		}
	}
	w := l.pair(s, c, "/")
	if w.Code != 429 || w.Header().Get("Retry-After") == "" || len(l.cookies) != 0 {
		t.Fatalf("the right code during the pause: %d, cookies %v", w.Code, l.cookies)
	}
	p := phone
	if w := p.pair(s, c, "/"); w.Code != 303 {
		t.Fatalf("another address: %d %s", w.Code, w.Body)
	}
	// The pause ends.
	s.Pairing().now = func() time.Time { return time.Now().Add(pairPause + time.Minute) }
	if w := l.pair(s, code(t, s), "/"); w.Code != 303 {
		t.Errorf("after the pause: %d %s", w.Code, w.Body)
	}
}

// Addresses in one IPv6 /64 count as one.
func TestWrongCodesFromOneIPv6Network(t *testing.T) {
	s := pairServer(t)
	for i := range pairTries {
		c := caller{addr: "[2001:db8:1:2::" + string(rune('a'+i)) + "]:5000", host: "pi.local:3777"}
		c.pair(s, "AAAA-AAAA", "/")
	}
	c := caller{addr: "[2001:db8:1:2::ff]:5000", host: "pi.local:3777"}
	if w := c.pair(s, code(t, s), "/"); w.Code != 429 {
		t.Errorf("another address in the /64: %d", w.Code)
	}
}

// Many wrong codes from many addresses pause pairing for everyone and replace the code.
func TestWrongCodesFromEverywherePausePairing(t *testing.T) {
	s := pairServer(t)
	c := code(t, s)
	for i := range pairTriesAll {
		a := caller{addr: "10.0." + string(rune('0'+i/10)) + "." + string(rune('0'+i%10)) + ":5000", host: "pi.local:3777"}
		a.pair(s, "AAAA-AAAA", "/")
	}
	p := phone
	if w := p.pair(s, c, "/"); w.Code != 429 {
		t.Errorf("after wrong codes from everywhere: %d", w.Code)
	}
	if s.Pairing().codeNow() == c {
		t.Error("the code stayed the same")
	}
	// The host still answers.
	if w := host.do(s, "GET", "/api/health", ""); w.Code != 200 {
		t.Errorf("the host: %d", w.Code)
	}
}

// A code lasts pairCodeLife, and the next one is shown on the host when it is made.
func TestTheCodeExpires(t *testing.T) {
	s := pairServer(t)
	var shown []string
	s.Pairing().show = func(code string, until time.Time) { shown = append(shown, code) }
	c := code(t, s)
	s.Pairing().now = func() time.Time { return time.Now().Add(pairCodeLife + time.Second) }
	l := laptop
	if w := l.pair(s, c, "/"); w.Code != 403 {
		t.Fatalf("an old code: %d", w.Code)
	}
	// Opening the pairing page makes the next code, and the host shows it.
	laptop.do(s, "GET", "/pair", "")
	if len(shown) != 2 || shown[0] != c || shown[1] == c {
		t.Fatalf("shown %v", shown)
	}
	if w := l.pair(s, shown[1], "/"); w.Code != 303 {
		t.Errorf("the new code: %d", w.Code)
	}
}

// The host's pairing page shows the code and the paired browsers, and revokes them.
func TestTheHostRevokesABrowser(t *testing.T) {
	s := pairServer(t)
	l, p := laptop, phone
	l.pair(s, code(t, s), "/")
	p.pair(s, code(t, s), "/")

	w := host.do(s, "GET", "/pair", "")
	page := w.Body.String()
	if w.Code != 200 || !strings.Contains(page, s.Pairing().codeNow()) || strings.Contains(page, "<script") {
		t.Fatalf("the host's page: %d %s", w.Code, page)
	}
	list := s.Pairing().Browsers()
	if len(list) != 2 || list[0].Address == "" || list[0].ID == "" {
		t.Fatalf("browsers %+v", list)
	}
	if !strings.Contains(page, list[0].ID) || !strings.Contains(page, list[1].ID) {
		t.Errorf("the page doesn't list both: %s", page)
	}
	id := list[0].ID
	if list[0].Address != "192.168.1.20" {
		id = list[1].ID
	}
	// From another website, the revoke form does nothing.
	if w := host.do(s, "POST", "/pair/revoke", "id="+id, "Content-Type", "application/x-www-form-urlencoded",
		"Origin", "http://evil.example"); w.Code != 403 {
		t.Errorf("revoke from another website: %d", w.Code)
	}
	// A paired browser can't revoke others.
	if w := p.do(s, "POST", "/pair/revoke", "id="+id, "Content-Type", "application/x-www-form-urlencoded",
		"Origin", "http://pi.local:3777"); w.Code != 403 {
		t.Errorf("revoke from a paired browser: %d", w.Code)
	}
	if w := host.do(s, "POST", "/pair/revoke", "id="+id, "Content-Type", "application/x-www-form-urlencoded",
		"Origin", "http://localhost:3777"); w.Code != 303 {
		t.Fatalf("revoke: %d %s", w.Code, w.Body)
	}
	if w := l.do(s, "GET", "/api/health", ""); w.Code != 401 {
		t.Errorf("the revoked browser: %d", w.Code)
	}
	if w := p.do(s, "GET", "/api/health", ""); w.Code != 200 {
		t.Errorf("the other browser: %d", w.Code)
	}
}

// The CLI lists and revokes over the API, from the host only.
func TestPairingAPI(t *testing.T) {
	s := pairServer(t)
	l, p := laptop, phone
	l.pair(s, code(t, s), "/")
	p.pair(s, code(t, s), "/")
	if w := l.do(s, "GET", "/api/pairing", ""); w.Code != 403 {
		t.Errorf("a paired browser reads the pairing: %d", w.Code)
	}
	w := host.do(s, "GET", "/api/pairing", "")
	var got struct {
		Code     string    `json:"code"`
		Until    time.Time `json:"until"`
		Browsers []Browser `json:"browsers"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &got); err != nil || w.Code != 200 || got.Code == "" || len(got.Browsers) != 2 {
		t.Fatalf("%d %s", w.Code, w.Body)
	}
	if w := l.do(s, "DELETE", "/api/pairing/browsers/all", "", "x-qt", "1"); w.Code != 403 {
		t.Errorf("a paired browser revokes: %d", w.Code)
	}
	if w := host.do(s, "DELETE", "/api/pairing/browsers/"+got.Browsers[0].ID, "", "x-qt", "1"); w.Code != 200 {
		t.Errorf("revoke one: %d %s", w.Code, w.Body)
	}
	if w := host.do(s, "DELETE", "/api/pairing/browsers/nobody", "", "x-qt", "1"); w.Code != 404 {
		t.Errorf("revoke an unknown one: %d %s", w.Code, w.Body)
	}
	if n := len(s.Pairing().Browsers()); n != 1 {
		t.Errorf("%d left", n)
	}
	if w := host.do(s, "DELETE", "/api/pairing/browsers/all", "", "x-qt", "1"); w.Code != 200 || len(s.Pairing().Browsers()) != 0 {
		t.Errorf("revoke all: %d %s", w.Code, w.Body)
	}
	for _, c := range []*caller{&l, &p} {
		if w := c.do(s, "GET", "/api/health", ""); w.Code != 401 {
			t.Errorf("after revoking all: %d", w.Code)
		}
	}
}

// A paired browser can unpair itself.
func TestUnpairThisBrowser(t *testing.T) {
	s := pairServer(t)
	l := laptop
	l.pair(s, code(t, s), "/")
	k := l.cookies[0]
	if w := l.do(s, "POST", "/pair/unpair", "", "Content-Type", "application/x-www-form-urlencoded",
		"Origin", "http://pi.local:3777"); w.Code != 303 || len(l.cookies) != 0 {
		t.Fatalf("unpair: %d, cookies %v", w.Code, l.cookies)
	}
	old := caller{addr: laptop.addr, host: laptop.host, cookies: []*http.Cookie{k}}
	if w := old.do(s, "GET", "/api/health", ""); w.Code != 401 {
		t.Errorf("the old cookie: %d", w.Code)
	}
}

// Revoking a browser ends its open event stream, which would go on telling it of alerts.
func TestRevokingEndsTheEventStream(t *testing.T) {
	s := pairServer(t)
	l := laptop
	l.pair(s, code(t, s), "/")
	r := httptest.NewRequest("GET", "http://pi.local:3777/api/events", nil)
	r.RemoteAddr, r.Host = l.addr, l.host
	r.AddCookie(l.cookies[0])
	done := make(chan struct{})
	go func() {
		defer close(done)
		s.ServeHTTP(httptest.NewRecorder(), r)
	}()
	deadline := time.Now().Add(5 * time.Second)
	for s.events.count() == 0 && time.Now().Before(deadline) {
		time.Sleep(5 * time.Millisecond)
	}
	if s.events.count() == 0 {
		t.Fatal("the stream didn't open")
	}
	s.Pairing().RevokeAll()
	select {
	case <-done:
	case <-time.After(5 * time.Second):
		t.Fatal("the stream is still open")
	}
}

// Pairings survive a restart; the file has no cookie in it and only its owner reads it. The code doesn't
// survive.
func TestPairingsSurviveARestart(t *testing.T) {
	s := pairServer(t)
	l := laptop
	c := code(t, s)
	l.pair(s, c, "/")
	file := filepath.Join(store.DataDir, "pairing.json")
	b, err := os.ReadFile(file)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(b), l.cookies[0].Value) {
		t.Error("the file holds the cookie")
	}
	if st, _ := os.Stat(file); runtime.GOOS != "windows" && st.Mode().Perm() != 0o600 {
		t.Errorf("the file is %v", st.Mode())
	}
	s2 := reopen(t)
	if w := l.do(s2, "GET", "/api/health", ""); w.Code != 200 {
		t.Errorf("after a restart: %d", w.Code)
	}
	if s2.Pairing().codeNow() == c {
		t.Error("the code survived")
	}
	// Revoked while the server was stopped (the CLI edits the file then).
	if n, err := RevokeFile(store.DataDir, "all"); err != nil || n != 1 {
		t.Fatalf("RevokeFile: %d %v", n, err)
	}
	if w := l.do(reopen(t), "GET", "/api/health", ""); w.Code != 401 {
		t.Errorf("revoked in the file: %d", w.Code)
	}
}

// The host has nothing to pair: a code posted from it goes straight on.
func TestTheHostPostingACodeGoesStraightOn(t *testing.T) {
	s := pairServer(t)
	h := host
	if w := h.pair(s, "whatever", "/app"); w.Code != 303 || w.Header().Get("Location") != "/app" || len(h.cookies) != 0 {
		t.Errorf("%d to %q, cookies %v", w.Code, w.Header().Get("Location"), h.cookies)
	}
}

// Shutting down is for the host: a paired browser can't stop the server.
func TestShutdownIsForTheHost(t *testing.T) {
	s := pairServer(t)
	var stopped atomic.Bool
	s.Shutdown = func() { stopped.Store(true) }
	l := laptop
	l.pair(s, code(t, s), "/")
	if w := l.do(s, "POST", "/api/shutdown", "", "x-qt", "1"); w.Code != 403 {
		t.Errorf("a paired browser: %d", w.Code)
	}
	if w := host.do(s, "POST", "/api/shutdown", "", "x-qt", "1"); w.Code != 200 {
		t.Errorf("the host: %d", w.Code)
	}
	time.Sleep(200 * time.Millisecond)
	if !stopped.Load() {
		t.Error("the host didn't stop it")
	}
}

// count is the number of open streams.
func (h *Events) count() int {
	h.mu.Lock()
	defer h.mu.Unlock()
	return len(h.clients)
}

// browserOrigin is the Origin a browser sends with a form POST from a page at pageOrigin under policy, as
// the Fetch standard's "append a request Origin header" says for a request that isn't CORS.
func browserOrigin(policy, pageOrigin, target string) string {
	same := strings.HasPrefix(target, pageOrigin+"/")
	switch policy {
	case "no-referrer":
		return "null"
	case "same-origin":
		if !same {
			return "null"
		}
	}
	return pageOrigin
}

var metaReferrer = regexp.MustCompile(`<meta name="referrer" content="([^"]+)">`)

// The forms on /pair work in a browser: the page's referrer policy leaves the Origin of its own posts as
// it is (no-referrer would make it "null", which the server refuses), and sends no referrer elsewhere.
func TestPairingFormsWorkInABrowser(t *testing.T) {
	s := pairServer(t)
	l := laptop
	page := l.do(s, "GET", "/pair", "")
	policy := page.Header().Get("Referrer-Policy")
	m := metaReferrer.FindStringSubmatch(page.Body.String())
	if policy != "same-origin" || m == nil || m[1] != policy {
		t.Fatalf("the policy is %q, and the page's %v", policy, m)
	}
	origin := browserOrigin(policy, "http://pi.local:3777", "http://pi.local:3777/pair")
	form := url.Values{"code": {code(t, s)}, "next": {"/"}}.Encode()
	if w := l.do(s, "POST", "/pair", form, "Content-Type", "application/x-www-form-urlencoded", "Origin", origin); w.Code != 303 {
		t.Fatalf("the form as a browser posts it (Origin %q): %d %s", origin, w.Code, w.Body)
	}
	// The host's revoke form too.
	h := host
	hostPolicy := h.do(s, "GET", "/pair", "").Header().Get("Referrer-Policy")
	id := s.Pairing().Browsers()[0].ID
	if w := h.do(s, "POST", "/pair/revoke", "id="+id, "Content-Type", "application/x-www-form-urlencoded",
		"Origin", browserOrigin(hostPolicy, "http://localhost:3777", "http://localhost:3777/pair/revoke")); w.Code != 303 {
		t.Errorf("revoke as a browser posts it: %d %s", w.Code, w.Body)
	}
	// "null" is still refused: an opaque origin can be any page.
	p := phone
	if w := p.do(s, "POST", "/pair", url.Values{"code": {code(t, s)}}.Encode(), "Content-Type", "application/x-www-form-urlencoded",
		"Origin", "null"); w.Code != 403 {
		t.Errorf("Origin null: %d", w.Code)
	}
}

// Custom indicators are code that the host's own page imports and runs as the host, so only the host
// writes them: a paired browser could otherwise plant one that reads the pairing code, and it would stay
// after the browser was revoked. Reading the list stays open, as the charts need it.
func TestCustomIndicatorsAreWrittenOnTheHost(t *testing.T) {
	s := pairServer(t)
	dir := s.cfg.CustomDir
	if err := os.WriteFile(filepath.Join(dir, "kept.js"), []byte("export default {}"), 0o644); err != nil {
		t.Fatal(err)
	}
	l := laptop
	l.pair(s, code(t, s), "/")
	body := `{"name":"planted","code":"export default { name: 'x', calc(bars) { return { value: [] } } }"}`
	if w := l.do(s, "POST", "/api/custom", body, "x-qt", "1"); w.Code != 403 {
		t.Errorf("a paired browser writes one: %d %s", w.Code, w.Body)
	}
	if w := l.do(s, "DELETE", "/api/custom/kept.js", "", "x-qt", "1"); w.Code != 403 {
		t.Errorf("a paired browser deletes one: %d %s", w.Code, w.Body)
	}
	if _, err := os.Stat(filepath.Join(dir, "planted.js")); err == nil {
		t.Error("planted.js was written")
	}
	if _, err := os.Stat(filepath.Join(dir, "kept.js")); err != nil {
		t.Error("kept.js was deleted")
	}
	if w := l.do(s, "GET", "/api/custom", ""); w.Code != 200 {
		t.Errorf("a paired browser lists them: %d", w.Code)
	}
	if w := host.do(s, "DELETE", "/api/custom/kept.js", "", "x-qt", "1"); w.Code != 200 {
		t.Errorf("the host deletes one: %d %s", w.Code, w.Body)
	}
}

// A proxy on the host connects over loopback. Whatever header it adds shows it is there, and so does
// HTTP/1.0, which nginx sends by default and browsers never do. Either makes the request one from another
// machine, even with a loopback Host (nginx's default Host is the address it proxies to).
func TestProxiesOnTheHostAreNotTheHost(t *testing.T) {
	s := pairServer(t)
	nginx := caller{addr: "127.0.0.1:40000", host: "127.0.0.1:3777"}
	for _, h := range []string{"Via", "X-Forwarded-Port", "X-Forwarded-Server", "X-Forwarded-Ssl", "X-Client-Ip", "True-Client-Ip",
		"Cf-Connecting-Ip", "Fastly-Client-Ip", "X-Cluster-Client-Ip", "Client-Ip", "X-Original-Forwarded-For",
		"X-Envoy-External-Address", "X-Forwarded-Anything"} {
		if w := nginx.do(s, "GET", "/api/pairing", "", h, "203.0.113.9"); w.Code != 401 {
			t.Errorf("with %s: %d", h, w.Code)
		}
	}
	r := httptest.NewRequest("POST", "http://127.0.0.1:3777/api/shutdown", nil)
	r.Proto, r.ProtoMajor, r.ProtoMinor = "HTTP/1.0", 1, 0
	r.RemoteAddr, r.Host = nginx.addr, nginx.host
	r.Header.Set("x-qt", "1")
	w := httptest.NewRecorder()
	s.ServeHTTP(w, r)
	if w.Code != 401 {
		t.Errorf("HTTP/1.0 over loopback: %d %s", w.Code, w.Body)
	}
	// The host's own browser and HTTP/2 are still the host.
	if w := nginx.do(s, "GET", "/api/pairing", ""); w.Code != 200 {
		t.Errorf("HTTP/1.1: %d", w.Code)
	}
	r = httptest.NewRequest("GET", "http://127.0.0.1:3777/api/health", nil)
	r.Proto, r.ProtoMajor, r.ProtoMinor = "HTTP/2.0", 2, 0
	r.RemoteAddr, r.Host = nginx.addr, nginx.host
	w = httptest.NewRecorder()
	s.ServeHTTP(w, r)
	if w.Code != 200 {
		t.Errorf("HTTP/2: %d", w.Code)
	}
}

// A null in pairing.json (an edit by hand) is skipped, by the server and by the CLI's file functions.
func TestNullInThePairingFile(t *testing.T) {
	s := pairServer(t)
	l := laptop
	l.pair(s, code(t, s), "/")
	file := filepath.Join(store.DataDir, "pairing.json")
	b, _ := os.ReadFile(file)
	if err := os.WriteFile(file, []byte(strings.Replace(string(b), `"browsers": [`, `"browsers": [null,`, 1)), 0o600); err != nil {
		t.Fatal(err)
	}
	if w := l.do(reopen(t), "GET", "/api/health", ""); w.Code != 200 {
		t.Errorf("after a restart: %d", w.Code)
	}
	if list, err := ListFile(store.DataDir); err != nil || len(list) != 1 {
		t.Errorf("ListFile: %v %v", list, err)
	}
	if n, err := RevokeFile(store.DataDir, "all"); err != nil || n != 1 {
		t.Errorf("RevokeFile: %d %v", n, err)
	}
}

// pauseAll makes wrong codes from many addresses until pairing is paused for everyone.
func pauseAll(s *Server) {
	for i := range pairTriesAll {
		a := caller{addr: "10.1." + strconv.Itoa(i) + ".1:5000", host: "pi.local:3777"}
		a.pair(s, "AAAA-AAAA", "/")
	}
}

// The host sees that pairing is paused and lifts the pause, on its page or through the API; a paired
// browser can't.
func TestTheHostResumesPairing(t *testing.T) {
	s := pairServer(t)
	l := laptop
	l.pair(s, code(t, s), "/")
	pauseAll(s)
	page := host.do(s, "GET", "/pair", "").Body.String()
	if !strings.Contains(page, "Pairing is paused for everyone") || !strings.Contains(page, `action="/pair/resume"`) {
		t.Fatalf("the host's page doesn't say pairing is paused: %s", page)
	}
	var got struct {
		PausedUntil *time.Time `json:"pausedUntil"`
	}
	json.Unmarshal(host.do(s, "GET", "/api/pairing", "").Body.Bytes(), &got)
	if got.PausedUntil == nil || !got.PausedUntil.After(time.Now()) {
		t.Errorf("the API doesn't say pairing is paused: %v", got.PausedUntil)
	}
	if w := l.do(s, "POST", "/pair/resume", "", "Content-Type", "application/x-www-form-urlencoded", "Origin", "http://pi.local:3777"); w.Code != 403 {
		t.Errorf("a paired browser resumes: %d", w.Code)
	}
	if w := l.do(s, "POST", "/api/pairing/resume", "", "x-qt", "1"); w.Code != 403 {
		t.Errorf("a paired browser resumes through the API: %d", w.Code)
	}
	if w := host.do(s, "POST", "/pair/resume", "", "Content-Type", "application/x-www-form-urlencoded", "Origin", "http://localhost:3777"); w.Code != 303 {
		t.Fatalf("resume: %d %s", w.Code, w.Body)
	}
	p := phone
	if w := p.pair(s, code(t, s), "/"); w.Code != 303 {
		t.Errorf("after resuming: %d", w.Code)
	}
	if strings.Contains(host.do(s, "GET", "/pair", "").Body.String(), `action="/pair/resume"`) {
		t.Error("the page still says paused")
	}
	// An address paused on its own is lifted as well, through the API this time.
	x := caller{addr: "10.9.9.9:5000", host: "pi.local:3777"}
	for range pairTries {
		x.pair(s, "AAAA-AAAA", "/")
	}
	if w := host.do(s, "POST", "/api/pairing/resume", "", "x-qt", "1"); w.Code != 200 {
		t.Fatalf("resume through the API: %d %s", w.Code, w.Body)
	}
	if w := x.pair(s, code(t, s), "/"); w.Code != 303 {
		t.Errorf("the paused address after resuming: %d", w.Code)
	}
}

// A pairing ends 400 days after it was made, when the cookie does, even in a browser that keeps coming
// back, and after pairIdle without a visit. Both while the server runs.
func TestPairingsExpire(t *testing.T) {
	s := pairServer(t)
	start := time.Now()
	at := func(d time.Duration) { s.Pairing().now = func() time.Time { return start.Add(d) } }
	l := laptop
	l.pair(s, code(t, s), "/")
	for d := 30 * 24 * time.Hour; d < pairCookieAge; d += 30 * 24 * time.Hour {
		at(d)
		if w := l.do(s, "GET", "/api/health", ""); w.Code != 200 {
			t.Fatalf("day %d: %d", d/(24*time.Hour), w.Code)
		}
	}
	at(pairCookieAge + time.Hour)
	if w := l.do(s, "GET", "/api/health", ""); w.Code != 401 || len(s.Pairing().Browsers()) != 0 {
		t.Errorf("after 400 days: %d, %d browsers", w.Code, len(s.Pairing().Browsers()))
	}

	at(0)
	p := phone
	p.pair(s, code(t, s), "/")
	at(pairIdle + time.Hour)
	if w := p.do(s, "GET", "/api/health", ""); w.Code != 401 {
		t.Errorf("idle for %v: %d", pairIdle, w.Code)
	}
}

// A revoke that can't be saved says so on the host's page: the browser would come back after a restart.
func TestARevokeThatIsntSaved(t *testing.T) {
	if runtime.GOOS == "windows" || os.Geteuid() == 0 {
		t.Skip("needs a folder this user can't write")
	}
	s := pairServer(t)
	l := laptop
	l.pair(s, code(t, s), "/")
	id := s.Pairing().Browsers()[0].ID
	if err := os.Chmod(store.DataDir, 0o500); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.Chmod(store.DataDir, 0o700) })
	w := host.do(s, "POST", "/pair/revoke", "id="+id, "Content-Type", "application/x-www-form-urlencoded", "Origin", "http://localhost:3777")
	if w.Code != 500 || !strings.Contains(w.Body.String(), "save it: ") {
		t.Errorf("%d %s", w.Code, w.Body)
	}
	if w := l.do(s, "GET", "/api/health", ""); w.Code != 401 {
		t.Errorf("the browser isn't revoked for now: %d", w.Code)
	}
}

// The app's pages can't be in another website's frame: the SameSite cookie is still sent to a frame on
// another port of the same host, and the host needs no cookie at all.
func TestPagesCantBeFramed(t *testing.T) {
	s := pairServer(t)
	l := laptop
	l.pair(s, code(t, s), "/")
	for _, c := range []*caller{&host, &l} {
		w := c.do(s, "GET", "/", "")
		if got := w.Header().Get("Content-Security-Policy"); w.Code != 200 || !strings.HasSuffix(got, "; frame-ancestors 'none'") {
			t.Errorf("%s: %d, the policy is %q", c.addr, w.Code, got)
		}
	}
}
