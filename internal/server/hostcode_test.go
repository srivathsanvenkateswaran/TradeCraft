package server

import (
	"bytes"
	"encoding/json"
	"log"
	"net/http/httptest"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"testing"
	"testing/fstest"
	"time"

	"tradecraft/internal/alerts"
	"tradecraft/internal/store"
)

// hostPairingServer is pairServer with -host-pairing: it keeps the host codes it shows in shown.
func hostPairingServer(t *testing.T) (s *Server, shown *[]string) {
	t.Helper()
	old := store.DataDir
	store.DataDir = t.TempDir()
	t.Cleanup(func() { store.DataDir = old })
	return reopenHostPairing(t, true)
}

// reopenHostPairing starts another server on the same data folder, with or without -host-pairing.
func reopenHostPairing(t *testing.T, on bool) (*Server, *[]string) {
	t.Helper()
	var mu sync.Mutex
	var shown []string
	s := New(Config{Host: "0.0.0.0", Web: fstest.MapFS{"index.html": {Data: []byte("ok")}}, CustomDir: t.TempDir(),
		HostNames: []string{"pi.local"}, ShowCode: func(string, time.Time) {}, HostPairing: on,
		ShowHostCode: func(code string, _ time.Time) { mu.Lock(); shown = append(shown, code); mu.Unlock() }})
	alerts.Default().Stop()
	t.Cleanup(func() {
		if s.State() != nil {
			s.State().Close()
		}
	})
	return s, &shown
}

// The host's own browser behind Docker's bridge: it connects from the bridge's gateway and types localhost.
var (
	bridge  = caller{addr: "172.17.0.1:40000", host: "localhost:3777"}
	desktop = caller{addr: "192.168.65.1:40000", host: "localhost:3777"} // Docker Desktop's gateway
)

func hostCode(t *testing.T, s *Server) string {
	t.Helper()
	c, until := s.Pairing().HostCode()
	if len(c) != 19 || c[4] != '-' || c[9] != '-' || c[14] != '-' || !until.After(time.Now()) || until.After(time.Now().Add(pairCodeLife+time.Minute)) {
		t.Fatalf("the host code is %q until %v", c, until)
	}
	return c
}

// isHost reports whether c may do what only the host may: the pairing API answers it.
func isHost(s *Server, c caller) bool { return c.do(s, "GET", "/api/pairing", "").Code == 200 }

// Without -host-pairing nothing changes: there is no host code, the API to make one says so, and a browser
// that pairing.json marks as the host is an ordinary paired one.
func TestNoHostCodeWithoutTheFlag(t *testing.T) {
	s := pairServer(t)
	if c, _ := s.Pairing().HostCode(); c != "" {
		t.Errorf("a host code %q without the flag", c)
	}
	if w := host.do(s, "POST", "/api/pairing/host-code", "", "x-qt", "1"); w.Code != 409 || !strings.Contains(w.Body.String(), "-host-pairing") {
		t.Errorf("POST /api/pairing/host-code: %d %s", w.Code, w.Body)
	}
	if page := host.do(s, "GET", "/pair", "").Body.String(); strings.Contains(page, "host code") || strings.Contains(page, "/pair/host-code") {
		t.Errorf("the host's page offers a host code: %s", page)
	}
	if s.Pairing().NeedsHostCode() {
		t.Error("NeedsHostCode without the flag")
	}
	// A pairing.json edited to make a browser the host.
	b := bridge
	b.pair(s, code(t, s), "/")
	file := filepath.Join(store.DataDir, pairFile)
	raw, _ := os.ReadFile(file)
	if err := os.WriteFile(file, bytes.Replace(raw, []byte(`"id":`), []byte(`"host": true, "id":`), 1), 0o600); err != nil {
		t.Fatal(err)
	}
	s2 := reopen(t)
	if w := b.do(s2, "GET", "/api/health", ""); w.Code != 200 {
		t.Fatalf("the paired browser after a restart: %d", w.Code)
	}
	if isHost(s2, b) {
		t.Error("a browser marked host in pairing.json is the host without -host-pairing")
	}
}

// The browser that types the host code is paired as the host, from whatever address: here the bridge's
// gateway with Host: localhost, as Docker brings the host's own browser.
func TestHostCodePairsAsTheHost(t *testing.T) {
	s, _ := hostPairingServer(t)
	for _, c := range []caller{bridge, desktop} {
		if isHost(s, c) {
			t.Fatalf("%s is the host before it paired", c.addr)
		}
		w := c.pair(s, hostCode(t, s), "/app")
		if w.Code != 303 || w.Header().Get("Location") != "/app" || len(c.cookies) != 1 {
			t.Fatalf("%s pairing with the host code: %d %s, cookies %v", c.addr, w.Code, w.Body, c.cookies)
		}
		if !isHost(s, c) {
			t.Errorf("%s isn't the host after the host code", c.addr)
		}
		// What only the host may do: custom indicators, keys, a fresh host code, stopping the server.
		if w := c.do(s, "POST", "/api/custom", `{"name":"x.js","code":"bad"}`, "x-qt", "1", "Origin", "http://"+c.host); refused(w.Code) {
			t.Errorf("%s writing a custom indicator: %d %s", c.addr, w.Code, w.Body)
		}
		if w := c.do(s, "DELETE", "/api/sources/finnhub", "", "x-qt", "1"); refused(w.Code) {
			t.Errorf("%s removing a key: %d %s", c.addr, w.Code, w.Body)
		}
		if w := c.do(s, "POST", "/api/pairing/host-code", "", "x-qt", "1"); w.Code != 200 {
			t.Errorf("%s asking for a host code: %d %s", c.addr, w.Code, w.Body)
		}
		// Its /pair page is the host's.
		if page := c.do(s, "GET", "/pair", "").Body.String(); !strings.Contains(page, "Paired browsers") {
			t.Errorf("%s's pairing page isn't the host's: %s", c.addr, page)
		}
	}
	list := s.Pairing().Browsers()
	if len(list) != 2 || !list[0].Host || !list[1].Host {
		t.Errorf("browsers %+v", list)
	}
	if page := host.do(s, "GET", "/pair", "").Body.String(); strings.Count(page, `class="tag">Host<`) != 2 {
		t.Errorf("the host's list doesn't mark host browsers: %s", page)
	}
}

// The ordinary code pairs an ordinary browser, from the bridge as from anywhere.
func TestTheOrdinaryCodeIsNotTheHost(t *testing.T) {
	s, _ := hostPairingServer(t)
	hc := hostCode(t, s)
	b := bridge
	if w := b.pair(s, code(t, s), "/"); w.Code != 303 {
		t.Fatalf("the ordinary code: %d", w.Code)
	}
	if isHost(s, b) {
		t.Error("the ordinary code made the host")
	}
	if w := b.do(s, "GET", "/api/health", ""); w.Code != 200 {
		t.Errorf("paired: %d", w.Code)
	}
	if list := s.Pairing().Browsers(); len(list) != 1 || list[0].Host {
		t.Errorf("browsers %+v", list)
	}
	// The host code is still good: the ordinary one didn't use it up.
	l := laptop
	if w := l.pair(s, hc, "/"); w.Code != 303 || !isHost(s, l) {
		t.Errorf("the host code after an ordinary pairing: %d", w.Code)
	}
}

// A host code pairs one browser: a second browser, or the same one again, gets nothing with it.
func TestTheHostCodeIsOneTime(t *testing.T) {
	s, _ := hostPairingServer(t)
	hc := hostCode(t, s)
	b := bridge
	b.pair(s, hc, "/")
	for name, c := range map[string]caller{"a second browser": phone, "the same address again": {addr: bridge.addr, host: bridge.host},
		"another container": {addr: "172.18.0.3:41000", host: "localhost:3777"}} {
		if w := c.pair(s, hc, "/"); w.Code != 403 || len(c.cookies) != 0 {
			t.Errorf("%s with the used host code: %d, cookies %v", name, w.Code, c.cookies)
		}
	}
	if n := len(s.Pairing().Browsers()); n != 1 {
		t.Errorf("%d browsers", n)
	}
	// The next one is new.
	if next := hostCode(t, s); next == hc {
		t.Error("the same host code again")
	}
}

// A host code lasts pairCodeLife.
func TestTheHostCodeExpires(t *testing.T) {
	s, _ := hostPairingServer(t)
	hc := hostCode(t, s)
	s.Pairing().now = func() time.Time { return time.Now().Add(pairCodeLife + time.Second) }
	b := bridge
	if w := b.pair(s, hc, "/"); w.Code != 403 || len(b.cookies) != 0 {
		t.Fatalf("an expired host code: %d", w.Code)
	}
	if next, _ := s.Pairing().HostCode(); next == hc || next == "" {
		t.Errorf("after it expired the host code is %q", next)
	}
}

// No address and no header makes a request the host: not Docker's gateways, not another container, not a
// forged Host: localhost or a proxy's header that says 127.0.0.1. There is no flag that trusts one.
func TestNoAddressIsTheHost(t *testing.T) {
	s, _ := hostPairingServer(t)
	hostCode(t, s) // one is live
	for _, addr := range []string{"172.17.0.1:1", "172.18.0.1:1", "192.168.65.1:1", "10.0.2.2:1", "192.168.1.5:1",
		"[::ffff:172.17.0.1]:1", "[fd00::1]:1", "[fe80::1]:1", "0.0.0.0:1"} {
		for _, name := range []string{"localhost:3777", "127.0.0.1:3777", "[::1]:3777", "localhost"} {
			for _, h := range [][]string{nil, {"X-Forwarded-For", "127.0.0.1"}, {"X-Real-Ip", "127.0.0.1"}, {"Forwarded", "for=127.0.0.1"}} {
				c := caller{addr: addr, host: name}
				if w := c.do(s, "GET", "/api/pairing", "", h...); w.Code != 401 {
					t.Errorf("%s as %s %v: %d", addr, name, h, w.Code)
				}
				w := c.do(s, "GET", "/pair", "", h...)
				if page := w.Body.String(); w.Code != 200 || !strings.Contains(page, `name="code"`) || strings.Contains(page, "Paired browsers") {
					t.Errorf("%s as %s %v: the pairing page is %d %s", addr, name, h, w.Code, page)
				}
			}
		}
	}
}

// The host code is long enough that guessing it needs no limit, so wrong codes, which pause the ordinary
// code, can't keep the host's owner out: a right host code gets through a pause of its address and a pause
// of everyone, and isn't replaced by one. Wrong guesses at it still count against the ordinary code.
func TestWrongCodesDontLockTheHostCodeOut(t *testing.T) {
	s, shown := hostPairingServer(t)
	hc := hostCode(t, s)
	// Docker Desktop: everyone arrives from the gateway, the owner too.
	guesser := desktop
	for i := range pairTries {
		if w := guesser.pair(s, "AAAA-AAAA-AAAA-AAAA", "/"); w.Code != 403 {
			t.Fatalf("wrong code %d: %d", i+1, w.Code)
		}
	}
	if w := guesser.pair(s, code(t, s), "/"); w.Code != 429 || len(guesser.cookies) != 0 {
		t.Fatalf("the ordinary code during the address's pause: %d", w.Code)
	}
	owner := desktop
	if w := owner.pair(s, hc, "/"); w.Code != 303 || !isHost(s, owner) {
		t.Fatalf("the host code during the address's pause: %d", w.Code)
	}
	// From everywhere.
	s, shown = hostPairingServer(t)
	hc = hostCode(t, s)
	pauseAll(s)
	p := phone
	if w := p.pair(s, code(t, s), "/"); w.Code != 429 {
		t.Errorf("the ordinary code while pairing is paused: %d", w.Code)
	}
	if len(*shown) != 1 {
		t.Errorf("the pause replaced the host code: shown %v", *shown)
	}
	b := bridge
	if w := b.pair(s, hc, "/"); w.Code != 303 || !isHost(s, b) {
		t.Errorf("the host code while pairing is paused: %d", w.Code)
	}
}

// A host code is 16 symbols, about 79 bits.
func TestTheHostCodeIsLong(t *testing.T) {
	s, _ := hostPairingServer(t)
	c := hostCode(t, s)
	if len(normalizeCode(c)) != 16 || strings.Count(c, "-") != 3 {
		t.Errorf("the host code is %q", c)
	}
	// The pairing form takes it whole.
	page := bridge.do(s, "GET", "/pair", "").Body.String()
	m := regexp.MustCompile(`maxlength="(\d+)"`).FindStringSubmatch(page)
	if m == nil || len(m[1]) == 0 || atoi(m[1]) < len(c) {
		t.Errorf("the form's field takes %v characters, the host code has %d", m, len(c))
	}
}

// Revoking a host browser ends its rights at once, open event stream included.
func TestRevokingAHostBrowserEndsItsRights(t *testing.T) {
	s, _ := hostPairingServer(t)
	b := bridge
	b.pair(s, hostCode(t, s), "/")
	r := httptest.NewRequest("GET", "http://localhost:3777/api/events", nil)
	r.RemoteAddr, r.Host = b.addr, b.host
	r.AddCookie(b.cookies[0])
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
	id := s.Pairing().Browsers()[0].ID
	if w := host.do(s, "DELETE", "/api/pairing/browsers/"+id, "", "x-qt", "1"); w.Code != 200 {
		t.Fatalf("revoke: %d %s", w.Code, w.Body)
	}
	select {
	case <-done:
	case <-time.After(5 * time.Second):
		t.Fatal("the host browser's stream is still open")
	}
	if w := b.do(s, "GET", "/api/pairing", ""); w.Code != 401 {
		t.Errorf("the revoked host browser: %d", w.Code)
	}
	// A request that was let in before the revoke no longer counts as the host's.
	req := httptest.NewRequest("GET", "http://localhost:3777/api/pairing", nil)
	req.RemoteAddr, req.Host = b.addr, b.host
	ctx := withBrowser(req.Context(), &pairedBrowser{Browser: Browser{Host: true}, gone: closed()})
	if fromHost(req.WithContext(ctx)) {
		t.Error("a revoked host browser's request is still the host's")
	}
}

func closed() chan struct{} { c := make(chan struct{}); close(c); return c }

// A host browser stays the host after a restart with -host-pairing, and is an ordinary paired browser after
// one without.
func TestAHostBrowserSurvivesARestart(t *testing.T) {
	s, _ := hostPairingServer(t)
	b := bridge
	b.pair(s, hostCode(t, s), "/")
	raw, _ := os.ReadFile(filepath.Join(store.DataDir, pairFile))
	if !strings.Contains(string(raw), `"host": true`) {
		t.Errorf("pairing.json doesn't say it is the host: %s", raw)
	}
	s2, _ := reopenHostPairing(t, true)
	if !isHost(s2, b) {
		t.Error("not the host after a restart")
	}
	s3, _ := reopenHostPairing(t, false)
	if isHost(s3, b) {
		t.Error("the host after a restart without -host-pairing")
	}
	if w := b.do(s3, "GET", "/api/health", ""); w.Code != 200 {
		t.Errorf("not even paired after a restart without -host-pairing: %d", w.Code)
	}
}

// A host code is needed while no host browser is paired: at the first start, and again once the last host
// browser was revoked or went 90 days unseen.
func TestTheHostCodeIsPrintedWhenNeeded(t *testing.T) {
	s, _ := hostPairingServer(t)
	if !s.Pairing().NeedsHostCode() {
		t.Fatal("a fresh server needs no host code")
	}
	l := laptop
	l.pair(s, code(t, s), "/")
	if !s.Pairing().NeedsHostCode() {
		t.Error("an ordinary browser stands for the host")
	}
	b := bridge
	b.pair(s, hostCode(t, s), "/")
	if s.Pairing().NeedsHostCode() {
		t.Error("a host browser is paired, and a host code is still needed")
	}
	s2, _ := reopenHostPairing(t, true)
	if s2.Pairing().NeedsHostCode() {
		t.Error("after a restart, with a host browser")
	}
	s2.Pairing().now = func() time.Time { return time.Now().Add(pairIdle + time.Hour) }
	if !s2.Pairing().NeedsHostCode() {
		t.Error("the host browser went 90 days unseen, and no host code is needed")
	}
	s3, _ := reopenHostPairing(t, true)
	s3.Pairing().RevokeAll()
	if !s3.Pairing().NeedsHostCode() {
		t.Error("after revoking every browser")
	}
}

// Only the host gets a fresh host code: the loopback host and a host browser, through the API and the host's
// page. A paired browser that isn't the host, and one that isn't paired, get none.
func TestAFreshHostCodeOnlyFromTheHost(t *testing.T) {
	s, shown := hostPairingServer(t)
	l := laptop
	l.pair(s, code(t, s), "/")
	form := func(c caller) []string {
		return []string{"Content-Type", "application/x-www-form-urlencoded", "Origin", "http://" + c.host}
	}
	for name, c := range map[string]caller{"a paired browser": l, "the bridge, not paired": bridge, "a phone": phone} {
		w := c.do(s, "POST", "/api/pairing/host-code", "", "x-qt", "1")
		if !refused(w.Code) {
			t.Errorf("%s asks the API: %d %s", name, w.Code, w.Body)
		}
		if w := c.do(s, "POST", "/pair/host-code", "", form(c)...); w.Code != 403 {
			t.Errorf("%s posts the form: %d %s", name, w.Code, w.Body)
		}
	}
	if len(*shown) != 0 {
		t.Fatalf("host codes were made for others: %v", *shown)
	}
	w := host.do(s, "POST", "/api/pairing/host-code", "", "x-qt", "1")
	var got struct {
		Code  string    `json:"code"`
		Until time.Time `json:"until"`
	}
	if json.Unmarshal(w.Body.Bytes(), &got) != nil || w.Code != 200 || len(got.Code) != 19 || got.Until.IsZero() {
		t.Fatalf("the host asks: %d %s", w.Code, w.Body)
	}
	if len(*shown) != 1 || (*shown)[0] != got.Code {
		t.Errorf("the new host code wasn't shown on the host: %v", *shown)
	}
	// Asked again while it is good, it is the same one: a code being typed isn't replaced.
	if w := host.do(s, "POST", "/api/pairing/host-code", "", "x-qt", "1"); !strings.Contains(w.Body.String(), got.Code) {
		t.Errorf("asked again: %s", w.Body)
	}
	// The host's page shows it, with what it does.
	page := host.do(s, "GET", "/pair", "").Body.String()
	if !strings.Contains(page, got.Code) || !strings.Contains(page, "host code") {
		t.Errorf("the host's page: %s", page)
	}
	// Once used, the page offers to make one.
	b := bridge
	b.pair(s, got.Code, "/")
	page = host.do(s, "GET", "/pair", "").Body.String()
	if strings.Contains(page, got.Code) || !strings.Contains(page, `action="/pair/host-code"`) {
		t.Errorf("the host's page after the host code was used: %s", page)
	}
	if w := host.do(s, "POST", "/pair/host-code", "", form(host)...); w.Code != 303 {
		t.Errorf("the host's form: %d %s", w.Code, w.Body)
	}
	if len(*shown) != 2 {
		t.Errorf("host codes shown %v", *shown)
	}
}

// The host code never reaches what someone other than the host sees: the pages and answers of browsers on
// other machines, paired or not, the server's own log lines about them, and pairing.json.
func TestTheHostCodeIsShownOnlyToTheHost(t *testing.T) {
	var logged bytes.Buffer
	log.SetOutput(&logged)
	t.Cleanup(func() { log.SetOutput(os.Stderr) })
	s, _ := hostPairingServer(t)
	hc := hostCode(t, s)
	l, p := laptop, phone
	var seen []string
	look := func(w *httptest.ResponseRecorder) {
		seen = append(seen, w.Body.String())
		for k, v := range w.Header() {
			seen = append(seen, k+": "+strings.Join(v, ","))
		}
	}
	look(l.do(s, "GET", "/pair", ""))
	look(l.pair(s, code(t, s), "/"))
	for _, path := range []string{"/pair", "/api/health", "/api/pairing", "/api/sources", "/"} {
		look(l.do(s, "GET", path, ""))
		look(p.do(s, "GET", path, ""))
		look(bridge.do(s, "GET", path, ""))
	}
	look(l.do(s, "POST", "/api/pairing/host-code", "", "x-qt", "1"))
	for i := range pairTries + 1 {
		look(p.pair(s, "AAAA-AAA"+strconv.Itoa(i%8+2), "/"))
	}
	raw, _ := os.ReadFile(filepath.Join(store.DataDir, pairFile))
	seen = append(seen, string(raw), logged.String())
	for _, text := range seen {
		if strings.Contains(text, hc) || strings.Contains(text, strings.ReplaceAll(hc, "-", "")) {
			t.Errorf("the host code is in %q", text)
		}
	}
	// It still works: nothing above used it up.
	b := bridge
	if w := b.pair(s, hc, "/"); w.Code != 303 {
		t.Errorf("the host code: %d", w.Code)
	}
}

// The default ShowHostCode logs the code: the server's own log is the host's.
func TestTheHostCodeIsLoggedByDefault(t *testing.T) {
	var logged bytes.Buffer
	log.SetOutput(&logged)
	t.Cleanup(func() { log.SetOutput(os.Stderr) })
	old := store.DataDir
	store.DataDir = t.TempDir()
	t.Cleanup(func() { store.DataDir = old })
	s := New(Config{Host: "0.0.0.0", Web: fstest.MapFS{}, CustomDir: t.TempDir(), HostPairing: true, ShowCode: func(string, time.Time) {}})
	alerts.Default().Stop()
	t.Cleanup(func() { s.State().Close() })
	hc, _ := s.Pairing().HostCode()
	if !strings.Contains(logged.String(), hc) {
		t.Errorf("logged %q", logged.String())
	}
}

func atoi(s string) int { n, _ := strconv.Atoi(s); return n }
