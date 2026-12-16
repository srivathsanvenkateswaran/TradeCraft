package update

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

// latest is testdata/latest.json with the tag and pre-release given.
func latest(t *testing.T, tag string, pre bool) []byte {
	t.Helper()
	b, err := os.ReadFile("testdata/latest.json")
	if err != nil {
		t.Fatal(err)
	}
	var m map[string]any
	if err := json.Unmarshal(b, &m); err != nil {
		t.Fatal(err)
	}
	m["tag_name"], m["prerelease"] = tag, pre
	out, _ := json.Marshal(m)
	return out
}

// github is a fake of the latest-release API that answers with what answer gives, and counts and keeps the
// requests.
type github struct {
	*httptest.Server
	n    atomic.Int32
	mu   sync.Mutex
	reqs []*http.Request
}

func fakeGitHub(t *testing.T, answer func(w http.ResponseWriter)) *github {
	t.Helper()
	g := &github{}
	g.Server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		g.n.Add(1)
		g.mu.Lock()
		g.reqs = append(g.reqs, r.Clone(context.Background()))
		g.mu.Unlock()
		answer(w)
	}))
	t.Cleanup(g.Close)
	return g
}

func answering(body []byte) func(http.ResponseWriter) {
	return func(w http.ResponseWriter) { w.Header().Set("Content-Type", "application/json"); w.Write(body) }
}

// memory is a Memory in memory.
type memory struct {
	mu sync.Mutex
	m  Memo
}

func (m *memory) Load() Memo  { m.mu.Lock(); defer m.mu.Unlock(); return m.m }
func (m *memory) Save(x Memo) { m.mu.Lock(); m.m = x; m.mu.Unlock() }

// clock is a time that the test moves.
type clock struct{ t time.Time }

func (c *clock) now() time.Time { return c.t }

func checker(g *github, current string, mem *memory, c *clock) *Checker {
	return New(Options{Repo: "srivathsanvenkateswaran/TradeCraft", Current: current, Client: g.Client(), API: g.URL,
		Now: c.now, State: mem, Getenv: func(string) string { return "" }})
}

func TestOnlyANewerStableVersion(t *testing.T) {
	for _, c := range []struct {
		current, latest string
		pre, newer      bool
	}{
		{"0.1.0", "v0.2.0", false, true},
		{"0.1.0", "v0.1.0", false, false},
		{"0.2.0", "v0.1.0", false, false},
		{"0.1.0-rc.2", "v0.1.0", false, true},
		{"0.1.0", "v0.2.0-rc.1", false, false}, // a pre-release tag is never announced
		{"0.1.0", "v0.2.0", true, false},       // nor a release marked as one
		{"0.9.0", "v0.10.0", false, true},      // numbers, not strings
		{"0.1.0", "nonsense", false, false},
	} {
		g := fakeGitHub(t, answering(latest(t, c.latest, c.pre)))
		rel, newer, err := checker(g, c.current, &memory{}, &clock{time.Unix(1e9, 0)}).Check(context.Background())
		if err != nil && c.newer {
			t.Errorf("%s → %s: %v", c.current, c.latest, err)
		}
		if newer != c.newer {
			t.Errorf("%s → %s (pre-release %v): newer %v, want %v", c.current, c.latest, c.pre, newer, c.newer)
		}
		if newer && rel.Version != strings.TrimPrefix(c.latest, "v") {
			t.Errorf("%s → %s: the release is %+v", c.current, c.latest, rel)
		}
	}
}

func TestOncePerDay(t *testing.T) {
	g := fakeGitHub(t, answering(latest(t, "v0.1.0", false)))
	mem, c := &memory{}, &clock{time.Unix(1e9, 0)}
	checker(g, "0.1.0", mem, c).Check(context.Background())
	c.t = c.t.Add(23 * time.Hour)
	checker(g, "0.1.0", mem, c).Check(context.Background()) // a restart: a new checker on the same memory
	if n := g.n.Load(); n != 1 {
		t.Errorf("two checks within a day asked %d times", n)
	}
	c.t = c.t.Add(time.Hour)
	checker(g, "0.1.0", mem, c).Check(context.Background())
	if n := g.n.Load(); n != 2 {
		t.Errorf("a check a day later asked %d times in all, want 2", n)
	}
}

func TestRateLimitIsSilent(t *testing.T) {
	for _, status := range []int{http.StatusForbidden, http.StatusTooManyRequests, http.StatusBadGateway} {
		g := fakeGitHub(t, func(w http.ResponseWriter) {
			w.Header().Set("x-ratelimit-remaining", "0")
			w.WriteHeader(status)
		})
		mem, c := &memory{}, &clock{time.Unix(1e9, 0)}
		_, newer, err := checker(g, "0.1.0", mem, c).Check(context.Background())
		if newer || err == nil {
			t.Errorf("%d: newer %v, err %v; want nothing newer and an error for the log", status, newer, err)
		}
		c.t = c.t.Add(time.Hour)
		checker(g, "0.1.0", mem, c).Check(context.Background())
		if n := g.n.Load(); n != 1 {
			t.Errorf("%d: asked again within the day (%d requests)", status, n)
		}
		c.t = c.t.Add(24 * time.Hour)
		checker(g, "0.1.0", mem, c).Check(context.Background())
		if n := g.n.Load(); n != 2 {
			t.Errorf("%d: not asked again the next day (%d requests)", status, n)
		}
	}
}

func TestAnnouncedOnce(t *testing.T) {
	g := fakeGitHub(t, answering(latest(t, "v0.2.0", false)))
	mem, c := &memory{}, &clock{time.Unix(1e9, 0)}
	rel, newer, _ := checker(g, "0.1.0", mem, c).Check(context.Background())
	if !newer {
		t.Fatal("0.2.0 wasn't announced")
	}
	// Only a notice that was shown is noted: one that no window showed is given again the next day.
	if got := mem.Load().Announced; got != "" {
		t.Errorf("the memory has announced %q before the notice showed", got)
	}
	c.t = c.t.Add(48 * time.Hour)
	if _, newer, _ := checker(g, "0.1.0", mem, c).Check(context.Background()); !newer {
		t.Error("a notice that wasn't shown isn't given again")
	}
	checker(g, "0.1.0", mem, c).Announce(rel.Version)
	if got := mem.Load().Announced; got != "0.2.0" {
		t.Errorf("the memory has announced %q", got)
	}
	c.t = c.t.Add(48 * time.Hour)
	if _, newer, _ := checker(g, "0.1.0", mem, c).Check(context.Background()); newer {
		t.Error("0.2.0 was announced twice")
	}
	if n := g.n.Load(); n != 3 {
		t.Errorf("%d requests, want 3: the day's check still asks", n)
	}
}

// A tag with a build part is announced as its version: the notice says 0.2.0, and a second build of it isn't a
// second notice.
func TestTheBuildPartIsLeftOut(t *testing.T) {
	g := fakeGitHub(t, answering(latest(t, "v0.2.0+build.7", false)))
	mem, c := &memory{}, &clock{time.Unix(1e9, 0)}
	rel, newer, _ := checker(g, "0.1.0", mem, c).Check(context.Background())
	if !newer || rel.Version != "0.2.0" {
		t.Fatalf("Check = %q, %v; want 0.2.0", rel.Version, newer)
	}
	checker(g, "0.1.0", mem, c).Announce(rel.Version)
	g2 := fakeGitHub(t, answering(latest(t, "v0.2.0+build.8", false)))
	c.t = c.t.Add(48 * time.Hour)
	if _, newer, _ := checker(g2, "0.1.0", mem, c).Check(context.Background()); newer {
		t.Error("another build of 0.2.0 was announced again")
	}
}

func TestOffMeansNoRequest(t *testing.T) {
	g := fakeGitHub(t, answering(latest(t, "v0.2.0", false)))
	c := &clock{time.Unix(1e9, 0)}
	// The main menu's switch.
	if _, newer, _ := checker(g, "0.1.0", &memory{m: Memo{Off: true}}, c).Check(context.Background()); newer {
		t.Error("the switch off: announced")
	}
	// TC_NO_UPDATE_CHECK=1, for packagers.
	ch := New(Options{Repo: "r/r", Current: "0.1.0", Client: g.Client(), API: g.URL, Now: c.now, State: &memory{},
		Getenv: func(k string) string { return map[string]string{"TC_NO_UPDATE_CHECK": "1"}[k] }})
	if _, newer, _ := ch.Check(context.Background()); newer {
		t.Error("TC_NO_UPDATE_CHECK=1: announced")
	}
	// A dev build.
	if _, newer, _ := checker(g, "0.1.0-dev", &memory{}, c).Check(context.Background()); newer {
		t.Error("a dev build: announced")
	}
	if n := g.n.Load(); n != 0 {
		t.Errorf("%d requests while off", n)
	}
}

func TestTheRequestCarriesNothingElse(t *testing.T) {
	g := fakeGitHub(t, answering(latest(t, "v0.2.0", false)))
	checker(g, "0.1.0", &memory{}, &clock{time.Unix(1e9, 0)}).Check(context.Background())
	if len(g.reqs) != 1 {
		t.Fatalf("%d requests", len(g.reqs))
	}
	r := g.reqs[0]
	if r.Method != http.MethodGet || r.URL.Path != "/repos/srivathsanvenkateswaran/TradeCraft/releases/latest" || r.URL.RawQuery != "" {
		t.Errorf("the request is %s %s", r.Method, r.URL)
	}
	want := map[string]string{"User-Agent": "TradeCraft/0.1.0", "Accept": "application/vnd.github+json", "Accept-Encoding": "gzip"}
	for k := range r.Header {
		if _, ok := want[k]; !ok {
			t.Errorf("the request has a %s header: %q", k, r.Header.Get(k))
		}
	}
	for k, v := range want {
		if k != "Accept-Encoding" && r.Header.Get(k) != v {
			t.Errorf("%s is %q, want %q", k, r.Header.Get(k), v)
		}
	}
	if r.Body != nil && r.ContentLength > 0 {
		t.Error("the request has a body")
	}
}

func TestTheDefaultIsGitHub(t *testing.T) {
	ch := New(Options{Repo: "srivathsanvenkateswaran/TradeCraft", Current: "0.1.0"})
	if got := ch.url(); got != "https://api.github.com/repos/srivathsanvenkateswaran/TradeCraft/releases/latest" {
		t.Errorf("the request goes to %s", got)
	}
	if ch.opt.Every != 24*time.Hour {
		t.Errorf("Every is %v", ch.opt.Every)
	}
}
