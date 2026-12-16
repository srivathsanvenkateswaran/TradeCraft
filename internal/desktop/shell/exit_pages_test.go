package shell

import (
	"image"
	"slices"
	"strings"
	"testing"
	"time"

	"gioui.org/io/key"
	"gioui.org/layout"
	"gioui.org/text"

	"tradecraft/internal/desktop/fonts"
	"tradecraft/internal/desktop/kit"
	"tradecraft/internal/desktop/kit/kittest"
	"tradecraft/internal/desktop/pages"
	"tradecraft/internal/state"
)

// The exit check of the screener and the heatmaps (stage 4, PR 14): the stock screener opened from the
// rail, two filters set from their pills, the table sorted, the screen saved, and a row's chart opened;
// both heatmaps opened from the main menu and a tile clicked; then a shell opened on the same store has
// the screen in the screener's menu, with its filters and its sort. The desktop's half, where the page tabs
// are, is cmd/tradecraft-desktop's TestExitPages.
func TestExitPages(t *testing.T) {
	// What this pull request registers is there, and nothing was registered twice.
	if p, ok := railPages.find(screenersID); !ok || !p.Overlay || p.Order != 50 {
		t.Errorf("Screeners isn't an overlay page of the rail at 50: %+v", p)
	}
	for _, id := range []string{"screeners", "heatmaps"} {
		if _, ok := menuRowsOf(MenuMain).find(id); !ok {
			t.Errorf("the main menu has no row %s", id)
		}
	}
	for _, addr := range []string{"/screener/", "/screener/etf/", "/screener/crypto-pairs/", "/heatmap/stock/", "/heatmap/crypto/"} {
		if !pages.Known(addr) {
			t.Errorf("%s is no page", addr)
		}
	}
	for _, c := range registryConflicts {
		for _, mine := range []string{"screeners", "heatmaps"} {
			if strings.Contains(c, `"`+mine+`"`) || strings.Contains(c, "init "+mine) {
				t.Errorf("registered twice: %s", c)
			}
		}
	}
	if len(pages.Conflicts) != 0 {
		t.Errorf("page kinds registered twice for %v", pages.Conflicts)
	}

	store, err := state.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { store.Close() })
	mk := &scrXMarket{}
	var opened []string
	setup := func(_ *fakeData, c *Config) {
		c.Market = mk
		c.OpenPage = func(addr string) { opened = append(opened, addr) }
	}
	ts := openShellOn(t, store, &memPrefs{}, image.Pt(1280, 800), 1, setup)
	waitForLoad(t, ts.Shell, ts.w, ts.data)

	// The stock screener, two filters, a sort.
	press(t, ts.w, screenersName)
	ts.scrXWait(t, "Apple Inc.")
	pick := func(pill, preset string) {
		t.Helper()
		press(t, ts.w, pill)
		ts.w.Frame()
		ts.w.Frame()
		r, ok := ts.w.Find(preset)
		if !ok {
			t.Fatalf("the %s pill's menu has no %q", pill, preset)
		}
		ts.w.Click(centre(r))
		ts.scrXWait(t, "Apple Inc.")
	}
	press(t, ts.w, "Filters") // the overlay's pills are behind it
	ts.w.Frame()
	ts.w.Frame()
	pick("Mkt cap", "Mega")
	pick("Price", "Above 100")
	if q := mk.asked(); len(q[len(q)-1].Filters) != 2 {
		t.Fatalf("after two pills the screener asked %+v", q[len(q)-1])
	}
	// The table's own "Chg %" is the title under the pills: the last button of that name in the panel.
	var col image.Rectangle
	ok := false
	for y := ts.over.rect.Min.Y; y < ts.over.rect.Max.Y; y += 10 {
		if r, found := ts.w.FindButtonIn("Chg %", image.Rect(ts.over.rect.Min.X, y, ts.over.rect.Max.X, ts.over.rect.Max.Y)); found {
			col, ok = r, true
		}
	}
	if !ok {
		t.Fatal("the table has no Chg % column")
	}
	ts.w.Click(centre(col))
	ts.scrXWait(t, "↓")

	// Saved under a name: one screen in the state, with the filters and the sort.
	press(t, ts.w, "Save")
	ts.w.Frame()
	ts.w.Frame()
	ts.w.Type("Large and dear")
	ts.w.Frame()
	ts.w.Press(key.NameReturn, 0)
	ts.scrXWait(t, "Large and dear")
	screens := func() []string {
		var out []string
		store.View(func(st *state.State) {
			for _, raw := range st.Screens {
				out = append(out, string(raw))
			}
		})
		return out
	}
	got := screens()
	if len(got) != 1 {
		t.Fatalf("the state has the screens %v", got)
	}
	for _, want := range []string{`"name":"Large and dear"`, `"market":"us"`, `"column":"market_cap"`, `"column":"close"`, `"sort":"change"`, `"desc":true`} {
		if !strings.Contains(got[0], want) {
			t.Errorf("the saved screen lacks %s: %s", want, got[0])
		}
	}

	// A row's chart: the active chart's symbol, and the panel stays.
	r := ts.scrXWait(t, "Microsoft Corporation")
	ts.w.Click(float32(r.Max.X+120), float32(r.Min.Y+4))
	ts.w.Frame()
	ts.w.Frame()
	if ts.shown.Symbol != "US:MSFT" || ts.over.page != screenersID {
		t.Fatalf("after the row's click the chart shows %q and the panel %q", ts.shown.Symbol, ts.over.page)
	}

	// Both heatmaps, from the main menu's row; each is a page, which a tab or the browser's address shows,
	// and a tile's click shows its symbol on the chart.
	row, _ := menuRowsOf(MenuMain).find("heatmaps")
	for i, tile := range []struct{ text, symbol string }{{"AAA", "US:AAA"}, {"ETH", "BINANCE:ETHUSDT"}} {
		opened = opened[:0]
		row.SubAct(ts.Shell, ts.chartCtx(), i)
		if len(opened) != 1 {
			t.Fatalf("the heatmaps' row %d opened %v", i, opened)
		}
		th := kit.NewTheme(ts.th.Tokens, text.NewShaper(text.NoSystemFonts(), text.WithCollection(fonts.Collection())))
		host := &kit.Host{}
		th.Host = host
		pg := pages.Open(pages.Env{Theme: th, Market: mk, Now: time.Now, Wake: func() {}, Open: ts.ShowSymbol}, opened[0])
		w := kittest.New(t, image.Pt(1280, 800), 1, func(gtx layout.Context) {
			pg.Layout(gtx)
			host.Layout(gtx, th)
		})
		var at image.Rectangle
		for deadline := time.Now().Add(5 * time.Second); ; time.Sleep(2 * time.Millisecond) {
			w.Frame()
			if at, ok = w.Find(tile.text); ok {
				break
			}
			if time.Now().After(deadline) {
				t.Fatalf("%s never showed the tile %s", opened[0], tile.text)
			}
		}
		w.Click(centre(at))
		w.Frame()
		pg.Close()
		ts.w.Frame()
		ts.w.Frame()
		if ts.shown.Symbol != tile.symbol {
			t.Errorf("a click on %s of %s left the chart on %q", tile.text, opened[0], ts.shown.Symbol)
		}
	}
	ts.Close()

	// Another shell on the same store: the screen is in the screener's menu, and opens as it was saved.
	mk2 := &scrXMarket{}
	ts2 := openShellOn(t, store, &memPrefs{}, image.Pt(1280, 800), 1, func(_ *fakeData, c *Config) { c.Market = mk2 })
	waitForLoad(t, ts2.Shell, ts2.w, ts2.data)
	if !slices.Equal(screens(), got) {
		t.Fatalf("the screens changed with the shell: %v", screens())
	}
	press(t, ts2.w, screenersName)
	ts2.scrXWait(t, "Apple Inc.")
	press(t, ts2.w, "All stocks")
	ts2.w.Frame()
	ts2.w.Frame()
	r, ok = ts2.w.Find("Large and dear")
	if !ok {
		t.Fatal("the saved screen isn't in the screen's menu of a new shell")
	}
	ts2.w.Click(centre(r))
	ts2.scrXWait(t, "Large and dear")
	ts2.scrXWait(t, "Apple Inc.")
	if q := mk2.asked(); len(q[len(q)-1].Filters) != 2 || q[len(q)-1].Sort != "change" || !q[len(q)-1].Desc {
		t.Errorf("the saved screen asked %+v", q[len(q)-1])
	}
}
