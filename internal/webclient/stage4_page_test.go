package webclient

import (
	"bytes"
	"context"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"testing/fstest"
	"time"

	"tradecraft/internal/alerts"
	"tradecraft/internal/httpx"
	"tradecraft/internal/providers"
	"tradecraft/internal/server"
	"tradecraft/internal/store"
)

// A browser that blocks the page's notifications: alerts still toast (the shell's), the page says once how to
// allow them, in our words, and asks the browser once at most, never in a loop. A sound that has to wait for
// the first click says so once too.
func TestABlockedNotificationSaysSoOnce(t *testing.T) {
	var g NotifyGate
	said := 0
	for range 5 {
		show, ask, say := g.Want("denied")
		if show || ask {
			t.Errorf("denied: show %v, ask %v", show, ask)
		}
		if say != "" {
			said++
			if say != NotifyBlocked {
				t.Errorf("says %q", say)
			}
		}
	}
	if said != 1 {
		t.Errorf("said %d times that notifications are blocked", said)
	}

	// Not asked yet: the first event asks, the next ones wait for the answer and ask nothing; a refusal is said
	// once, and then nothing more is asked or said.
	g = NotifyGate{}
	if show, ask, say := g.Want("default"); show || !ask || say != "" {
		t.Errorf("the first event: show %v, ask %v, %q", show, ask, say)
	}
	if show, ask, say := g.Want("default"); show || ask || say != "" {
		t.Errorf("an event while the browser asks: show %v, ask %v, %q", show, ask, say)
	}
	if show, say := g.Answered("denied"); show || say != NotifyBlocked {
		t.Errorf("a refusal: show %v, %q", show, say)
	}
	for _, p := range []string{"denied", "default", "denied"} {
		if show, ask, say := g.Want(p); show || ask || say != "" {
			t.Errorf("after a refusal (%s): show %v, ask %v, %q", p, show, ask, say)
		}
	}
	// A dismissed question (Chrome's "default" answer) is no refusal to say, and isn't asked again either.
	g = NotifyGate{}
	g.Want("default")
	if show, say := g.Answered("default"); show || say != "" {
		t.Errorf("a dismissed question: show %v, %q", show, say)
	}
	if _, ask, _ := g.Want("default"); ask {
		t.Error("a dismissed question is asked again")
	}
	// Allowed: the one that asked is shown, and every one after.
	g = NotifyGate{}
	g.Want("default")
	if show, say := g.Answered("granted"); !show || say != "" {
		t.Errorf("allowed: show %v, %q", show, say)
	}
	if show, ask, say := g.Want("granted"); !show || ask || say != "" {
		t.Errorf("granted: show %v, ask %v, %q", show, ask, say)
	}
	// A browser without notifications says nothing: the toast is there.
	g = NotifyGate{}
	if show, ask, say := g.Want(""); show || ask || say != "" {
		t.Errorf("no API: show %v, ask %v, %q", show, ask, say)
	}

	// The sound before the first click.
	var s SoundGate
	n := 0
	for range 3 {
		if now, say := s.Play("Chime"); now {
			t.Error("a sound played before a gesture")
		} else if say != "" {
			n++
		}
	}
	if n != 1 {
		t.Errorf("said %d times that sound waits", n)
	}
}

// The shelf keeps the pages left for the chart or for another page, so that Back finds each as it was left:
// screener, then heatmap, then Back is the screener with its filters and scroll. It closes the oldest past
// fuShelfDepth, and a page that is opened afresh at an address drops what was shelved there.
type shelved struct{ closed int }

func (s *shelved) Close() { s.closed++ }

func TestThePageShelf(t *testing.T) {
	var sh PageShelf
	a, b := &shelved{}, &shelved{}
	if sh.Take("/screener/") != nil {
		t.Error("an empty shelf has a page")
	}
	sh.Leave("/screener/", a)
	if got := sh.Take("/screener/"); got != a || a.closed != 0 {
		t.Errorf("took %v, closed %d", got, a.closed)
	}
	if sh.Take("/screener/") != nil {
		t.Error("a page was taken twice")
	}
	// Screener, then heatmap, then Back to the screener, then Back to nothing before it.
	sh.Leave("/screener/", a)
	sh.Leave("/heatmap/stock/", b)
	if a.closed != 0 || b.closed != 0 {
		t.Errorf("a page left for another was closed: %d, %d", a.closed, b.closed)
	}
	if got := sh.Take("/screener/"); got != a || a.closed != 0 {
		t.Errorf("Back from the heatmap took %v, closed %d", got, a.closed)
	}
	if got := sh.Take("/news-flow/"); got != nil || b.closed != 0 {
		t.Errorf("an address that wasn't shelved took %v; the heatmap closed %d times", got, b.closed)
	}
	// An address opened afresh drops the page shelved there.
	sh.Drop("/heatmap/stock/")
	if b.closed != 1 || sh.Take("/heatmap/stock/") != nil {
		t.Errorf("a dropped page is closed once and gone: closed %d", b.closed)
	}
	// The shelf is bounded: the oldest page is closed to make room.
	var all []*shelved
	for i := 0; i <= fuShelfDepth; i++ {
		p := &shelved{}
		all = append(all, p)
		sh.Leave("/p"+string(rune('a'+i))+"/", p)
	}
	if all[0].closed != 1 || all[1].closed != 0 {
		t.Errorf("past the depth the oldest closes once: %d, %d", all[0].closed, all[1].closed)
	}
	// The same address left again replaces its page.
	c := &shelved{}
	sh.Leave("/pb/", c)
	if all[1].closed != 1 || sh.Take("/pb/") != c {
		t.Errorf("the page left before at the address is closed (%d) and the new one taken", all[1].closed)
	}
}

// machine is a browser's fetcher that reaches the server in process, from the address it connects from and
// the name it typed, with the cookies the server gave it.
type machine struct {
	s          *server.Server
	addr, host string
	cookies    []*http.Cookie
}

func (m *machine) Do(_ context.Context, r Request) (int, []byte, error) {
	req := httptest.NewRequest(r.Method, "http://"+m.host+r.Path, bytes.NewReader(r.Body))
	req.RemoteAddr, req.Host = m.addr, m.host
	req.Header.Set("x-qt", "1")
	req.Header.Set("Origin", "http://"+m.host)
	for _, c := range m.cookies {
		req.AddCookie(c)
	}
	w := httptest.NewRecorder()
	m.s.ServeHTTP(w, req)
	m.cookies = append(m.cookies, w.Result().Cookies()...)
	return w.Code, w.Body.Bytes(), nil
}

// A key is typed on the host's own page only. A page on a paired machine is told that it isn't the host, so
// that Settings › Data draws it no field (the shell's TestAPairedPageCantTypeKeys), and a key it sends anyway
// is refused and nothing is stored.
func TestKeysOnlyFromTheHostsPage(t *testing.T) {
	useNet.Do(func() { httpx.Client.Transport, httpx.Offline = binance{}, false })
	oldDir := store.DataDir
	store.DataDir = t.TempDir()
	s := server.New(server.Config{Keys: server.OpenKeys(), Host: "0.0.0.0", Web: fstest.MapFS{"index.html": {Data: []byte("ok")}},
		CustomDir: t.TempDir(), HostNames: []string{"pi.local"}, ShowCode: func(string, time.Time) {}})
	alerts.Default().Stop()
	t.Cleanup(func() {
		s.State().Close()
		store.DataDir = oldDir
		for _, p := range providers.All() {
			providers.KeyChanged(p.ID())
		}
		providers.SetKeys(nil)
	})
	hostPage := &Client{Fetch: &machine{s: s, addr: "127.0.0.1:51000", host: "localhost:3777"}}
	laptop := &machine{s: s, addr: "192.168.1.20:51000", host: "pi.local:3777"}
	code, _ := s.Pairing().Code()
	form := url.Values{"code": {code}, "next": {"/app"}}.Encode()
	// The laptop pairs with the code the host shows, through the form of /pair.
	req := httptest.NewRequest("POST", "http://pi.local:3777/pair", strings.NewReader(form))
	req.RemoteAddr, req.Host = laptop.addr, laptop.host
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.Header.Set("Origin", "http://pi.local:3777")
	w := httptest.NewRecorder()
	s.ServeHTTP(w, req)
	if w.Code != 303 {
		t.Fatalf("pairing: %d %s", w.Code, w.Body)
	}
	laptop.cookies = w.Result().Cookies()
	paired := &Client{Fetch: laptop}
	ctx := context.Background()

	if _, host, err := hostPage.SourceKeys().Rows(ctx); err != nil || !host {
		t.Fatalf("the host's page: host %v, %v", host, err)
	}
	rows, host, err := paired.SourceKeys().Rows(ctx)
	if err != nil || host || len(rows) == 0 {
		t.Fatalf("the paired page: %d rows, host %v, %v", len(rows), host, err)
	}
	const key = "Jw58rTbNq03ZyXcK7vLmP92HsDfG61aEuQ4oRiMt"
	if _, err := paired.SourceKeys().Set(ctx, "finnhub", map[string]string{"key": key}); err == nil || !strings.Contains(err.Error(), "Only the computer TradeCraft runs on") {
		t.Errorf("a key from the paired page: %v", err)
	}
	if _, _, _, err := paired.SourceKeys().Pairing(ctx); err == nil {
		t.Error("the paired page read the pairing")
	}
	rows, _, _ = hostPage.SourceKeys().Rows(ctx)
	for _, r := range rows {
		if r.ID == "finnhub" && r.State != "not-set" {
			t.Errorf("the paired page's key was stored: %+v", r)
		}
	}
	// The host's page may.
	if _, err := hostPage.SourceKeys().Set(ctx, "finnhub", map[string]string{"key": key}); err != nil {
		t.Errorf("a key from the host's page: %v", err)
	}
}
