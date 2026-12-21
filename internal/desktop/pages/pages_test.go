package pages

import (
	"image"
	"strings"
	"testing"
	"time"

	"gioui.org/layout"
	"gioui.org/text"

	"tradecraft/internal/desktop/fonts"
	"tradecraft/internal/desktop/kit"
	"tradecraft/internal/desktop/kit/kittest"
	"tradecraft/internal/desktop/theme"
	"tradecraft/internal/market"
)

type testPage struct {
	addr   string
	env    Env
	closed bool
}

func (p *testPage) Title() string { return "Test " + p.addr }
func (p *testPage) Addr() string  { return p.addr }
func (p *testPage) Layout(gtx layout.Context) layout.Dimensions {
	return layout.Dimensions{Size: gtx.Constraints.Max}
}
func (p *testPage) Close() { p.closed = true }

// try registers a kind for the test.
func try(t *testing.T, prefix string, mk func(Env, string) Page) {
	t.Helper()
	was, conflicts := append([]kind(nil), kinds...), Conflicts
	Register(prefix, mk)
	t.Cleanup(func() { kinds, Conflicts = was, conflicts })
}

func testEnv() (Env, *kit.Host) {
	th := kit.NewTheme(theme.Dark, text.NewShaper(text.NoSystemFonts(), text.WithCollection(fonts.Collection())))
	h := &kit.Host{}
	th.Host = h
	return Env{Theme: th, Now: time.Now}, h
}

// A kind takes the addresses that start with its prefix, the longest prefix first, however the address is
// written; its page gets the environment and the address as the tab and the browser write it.
func TestRegisterAndOpen(t *testing.T) {
	mk := func(name string) func(Env, string) Page {
		return func(env Env, addr string) Page { return &testPage{addr: name + " " + addr, env: env} }
	}
	try(t, "/screener/", mk("screener"))
	try(t, "/screener/etf/", mk("etf"))
	env, _ := testEnv()
	for addr, want := range map[string]string{
		"/screener/": "screener /screener/", "screener": "screener /screener/", "/screener/crypto-pairs/": "screener /screener/crypto-pairs/",
		"/screener/etf/": "etf /screener/etf/", "/screener/etf": "etf /screener/etf/",
	} {
		p := Open(env, addr)
		if got := p.Addr(); got != want {
			t.Errorf("%q opens %q, want %q", addr, got, want)
		}
		if tp, ok := p.(*testPage); !ok || tp.env.Theme != env.Theme {
			t.Errorf("%q: the page didn't get the environment", addr)
		}
	}
	if !Known("/screener/etf/") || Known("/screenerx/") || Known("/heatmap/stock/") || Known("/") {
		t.Error("Known is wrong about a registered or an unregistered address")
	}
	// A prefix registered twice is a conflict, and the first stays.
	Register("/screener/", mk("again"))
	if len(Conflicts) != 1 || Open(env, "/screener/").Addr() != "screener /screener/" {
		t.Errorf("a second kind for one prefix: conflicts %q", Conflicts)
	}
}

// An address no kind takes shows the not-found page: it says so in our words and has a button back to
// the chart.
func TestAnUnknownPageAddress(t *testing.T) {
	env, host := testEnv()
	var went []string
	env.Go = func(addr string) { went = append(went, addr) }
	for _, addr := range []string{"/screener/", "/symbols/NOPE/"} {
		p := Open(env, addr)
		if _, ok := p.(*NotFound); !ok || p.Addr() != addr || p.Title() == "" {
			t.Fatalf("%q opens %T at %q", addr, p, p.Addr())
		}
		w := kittest.New(t, image.Pt(800, 600), 1, func(gtx layout.Context) {
			p.Layout(gtx)
			host.Layout(gtx, env.Theme)
		})
		w.Frame()
		if _, ok := w.Find(notFoundTitle); !ok {
			t.Errorf("%q: the page doesn't say that it isn't there", addr)
		}
		b, ok := w.FindButton(toChartLabel)
		if !ok {
			t.Fatalf("%q: no button back to the chart", addr)
		}
		w.Click(float32(b.Min.X+b.Dx()/2), float32(b.Min.Y+b.Dy()/2))
		w.Frame()
		p.Close()
	}
	if len(went) != 2 || went[0] != ChartAddr {
		t.Errorf("the button went to %q, want the chart twice", went)
	}
}

// The missing-data view says what is missing and why, when it comes back, and names the key that would
// fill it with a link that is told the provider.
func TestTheMissingViewNamesTheKey(t *testing.T) {
	env, host := testEnv()
	var v MissingView
	var asked []string
	m := market.Missing{What: "News for US stocks", Why: "No source without a key has them.", Provider: "finnhub"}
	w := kittest.New(t, image.Pt(400, 300), 1, func(gtx layout.Context) {
		v.Layout(gtx, env.Theme, m, func(provider string) { asked = append(asked, provider) })
		host.Layout(gtx, env.Theme)
	})
	w.Frame()
	for _, text := range []string{m.What, m.Why} {
		if _, ok := w.Find(text); !ok {
			t.Errorf("the view doesn't say %q", text)
		}
	}
	b, ok := w.FindButton(KeyLink("finnhub"))
	if !ok {
		t.Fatal("no link names the key")
	}
	w.Click(float32(b.Min.X+b.Dx()/2), float32(b.Min.Y+b.Dy()/2))
	w.Frame()
	if len(asked) != 1 || asked[0] != "finnhub" {
		t.Errorf("the link told %q", asked)
	}
	// Without a provider no key would help: no link. A resting source says when it is back.
	m = market.Missing{What: "Earnings", Why: "The source rests.", Until: time.Date(2026, 12, 16, 14, 5, 0, 0, time.UTC)}
	w.Frame()
	if _, ok := w.FindButton(KeyLink("finnhub")); ok {
		t.Error("a link shows without a provider")
	}
	if _, ok := w.Find(backAt(m.Until)); !ok {
		t.Errorf("the view doesn't say %q", backAt(m.Until))
	}
}

// The link's words show whole where the panel has room for them: the dogfood run of 2026-12-21 read "Add a key
// for Finnhub in Sett…", cut at the sentences' 260.
func TestTheKeyLinkIsNotCut(t *testing.T) {
	env, host := testEnv()
	var v MissingView
	m := market.Missing{What: "News for US stocks", Why: "No source without a key has them.", Provider: "finnhub"}
	for _, width := range []int{400, 280, 200} { // a panel, the details column under the watchlist, a narrow one
		w := kittest.New(t, image.Pt(width, 300), 1, func(gtx layout.Context) {
			v.Layout(gtx, env.Theme, m, nil)
			host.Layout(gtx, env.Theme)
		})
		w.Frame()
		label := v.link.Label
		b, ok := w.FindButton(label)
		if !ok || !strings.Contains(label, "Finnhub") {
			t.Errorf("at %d wide no link names Finnhub: %q", width, label)
			continue
		}
		// The button is as wide as its words need: a cut label would leave it at the room's edge, narrower.
		var g layout.Context
		w2 := kittest.New(t, image.Pt(10, 10), 1, func(gtx layout.Context) { g = gtx })
		w2.Frame()
		if !v.link.Fits(g, env.Theme, b.Dx()) || b.Max.X > width {
			t.Errorf("at %d wide the link %q is %v, too narrow for its words", width, label, b)
		}
	}
}
