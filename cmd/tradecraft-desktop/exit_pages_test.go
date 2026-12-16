package main

import (
	"context"
	"image"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"gioui.org/io/key"

	"tradecraft/internal/desktop/kit/kittest"
	"tradecraft/internal/desktop/layouts"
	"tradecraft/internal/market"
	"tradecraft/internal/series"
	"tradecraft/internal/state"
)

// offlineMarket is a market without a network: every answer is empty and says that the tests' desktop has
// no market data. Every test's desktop has it, through offlineData, so that no panel and no page of a test
// asks Nasdaq, Yahoo, Binance or CoinGecko.
type offlineMarket struct{}

var offlineMissing = &market.Missing{What: "Market data", Why: "This desktop is a test's, without a network."}

func (offlineData) market() market.Source { return offlineMarket{} }

func (offlineMarket) Details(context.Context, string) (market.Details, error) {
	return market.Details{Missing: offlineMissing}, nil
}
func (offlineMarket) News(context.Context, market.NewsQuery) (market.NewsPage, error) {
	return market.NewsPage{Items: []market.NewsItem{}, Missing: offlineMissing}, nil
}
func (offlineMarket) Calendar(context.Context, market.CalendarQuery) (market.CalendarPage, error) {
	return market.CalendarPage{Missing: offlineMissing}, nil
}
func (offlineMarket) Screen(context.Context, market.ScreenQuery) (market.ScreenPage, error) {
	return market.ScreenPage{Columns: []market.Column{}, Rows: []market.ScreenRow{}, Missing: offlineMissing}, nil
}
func (offlineMarket) Heatmap(context.Context, market.HeatmapQuery) (market.HeatmapPage, error) {
	return market.HeatmapPage{Tiles: []market.HeatTile{}, Missing: offlineMissing}, nil
}
func (offlineMarket) Metrics(context.Context, string) ([]market.Metric, error) { return nil, nil }
func (offlineMarket) MetricSeries(context.Context, string, string, string) (market.MetricSeries, error) {
	return market.MetricSeries{}, nil
}
func (offlineMarket) Financials(context.Context, string, string) (market.Financials, error) {
	return market.Financials{Missing: offlineMissing}, nil
}
func (offlineMarket) Events(context.Context, string, int64, int64, []market.EventKind) ([]market.ChartEvent, error) {
	return nil, nil
}
func (offlineMarket) Dividends(context.Context, string) ([]market.ChartEvent, error) {
	return nil, nil
}

// pagesMarket is offlineMarket with a screener and heatmaps in memory.
type pagesMarket struct {
	offlineMarket
	mu      sync.Mutex
	screens []market.ScreenQuery
}

func (m *pagesMarket) Screen(_ context.Context, q market.ScreenQuery) (market.ScreenPage, error) {
	m.mu.Lock()
	m.screens = append(m.screens, q)
	m.mu.Unlock()
	row := func(symbol, name string, close, change, cap float64) market.ScreenRow {
		return market.ScreenRow{Symbol: symbol, Name: name, Values: map[string]float64{"close": close, "change": change, "volume": 1e6, "market_cap": cap}, Texts: map[string]string{"sector": "Technology"}}
	}
	rows := []market.ScreenRow{row("US:NVDA", "NVIDIA Corporation", 131.2, 0, 3.2e12), row("US:AAPL", "Apple Inc.", 349.46, 1.04, 3.1e12), row("US:TINY", "Tiny Co.", 3.2, -4, 5e8)}
	for _, f := range q.Filters {
		if f.Column == "market_cap" && f.Op == ">=" {
			rows = slices.DeleteFunc(rows, func(r market.ScreenRow) bool { return r.Values["market_cap"] < f.Value })
		}
	}
	p := market.ScreenPage{Rows: rows, Total: len(rows), Fresh: series.Freshness{Kind: series.Delayed, DelayMin: 15, Source: "Nasdaq"}}
	for _, c := range q.Columns {
		kind := map[string]string{"close": "price", "change": "percent", "market_cap": "money", "sector": "text"}[c]
		if kind == "" {
			kind = "number"
		}
		p.Columns = append(p.Columns, market.Column{ID: c, Title: c, Kind: kind})
	}
	return p, nil
}

func (m *pagesMarket) Heatmap(_ context.Context, q market.HeatmapQuery) (market.HeatmapPage, error) {
	if q.Market == "crypto" {
		return market.HeatmapPage{Attribution: "Data from CoinGecko", Tiles: []market.HeatTile{
			{Symbol: "BINANCE:BTCUSDT", Name: "Bitcoin", Size: 2e12, Change: -2.5, Price: 97000},
			{Symbol: "BINANCE:ETHUSDT", Name: "Ethereum", Size: 9e11, Change: 4.1, Price: 3400}}}, nil
	}
	return market.HeatmapPage{Tiles: []market.HeatTile{
		{Symbol: "US:MSFT", Name: "Microsoft", Group: "Technology", Size: 3e12, Change: 1.2, Price: 420},
		{Symbol: "US:XOM", Name: "Exxon", Group: "Energy", Size: 2e12, Change: -0.4, Price: 104}}}, nil
}

// pagesData is offlineData with pagesMarket for the server.
type pagesData struct {
	offlineData
	m *pagesMarket
}

func (d pagesData) market() market.Source { return d.m }

// waitOn lays frames out until the screen shows text.
func waitOn(t *testing.T, s *kittest.Window, text string) image.Rectangle {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for {
		s.Frame()
		if r, ok := s.Find(text); ok {
			return r
		}
		if time.Now().After(deadline) {
			t.Fatalf("the window never showed %q", text)
		}
		time.Sleep(2 * time.Millisecond)
	}
}

// symbolOf is the symbol of the layout's first chart in the state.
func symbolOf(t *testing.T, d *desktop, layout string) string {
	t.Helper()
	sym := ""
	d.state.View(func(st *state.State) {
		// The working copy: a tab's change of symbol is its layout's draft until the layout is saved.
		if l, ok := layouts.WorkingCopy(st, layout); ok && len(l.Panes) > 0 && l.Panes[0].Symbol != nil {
			sym = *l.Panes[0].Symbol
		}
	})
	return sym
}

// The desktop's market is the tests' own while a test's data brings one: the server and every tab read it.
func TestATestsDesktopHasNoRealMarket(t *testing.T) {
	d, _, _ := deskOn(t, deskLayouts, oneWindowAB, offlineData{}, mainScreen)
	if _, ok := d.srv.Market().(offlineMarket); !ok {
		t.Fatalf("the test's desktop reads %T", d.srv.Market())
	}
	if m := marketOf(struct{}{}); m != nil {
		t.Errorf("data without a market brought %T", m)
	}
}

// The exit check of the screener and the heatmaps on the desktop, where the tabs are: the stock screener
// opens in a tab with its title, a filter is set and the screen saved in the process's state, a row's
// click shows its symbol on the last chart tab used; both heatmaps open in tabs and a tile's click does
// the same; after a quit and a launch the page tabs are back beside the chart tabs, which are bound to
// their layouts, and the screen is saved.
func TestExitPages(t *testing.T) {
	mk := &pagesMarket{}
	d, _, home := deskOn(t, deskLayouts, oneWindowAB, pagesData{m: mk}, mainScreen)
	w := d.wins[0]
	s := screenOf(t, w)
	s.Frame() // the chart tab B is shown
	if len(mk.screens) != 0 {
		t.Fatal("the screener was asked for before its page was shown")
	}

	// The stock screener, as the main menu's row opens it.
	d.openPage(w.tabs[1], "/screener/")
	waitOn(t, s, "AAPL")
	if got := pagesOf(w); !slices.Equal(got, []string{"A", "B", "/screener/"}) || w.active != 2 {
		t.Fatalf("the tabs are %v, shown %d", got, w.active)
	}
	if look := d.tabLook(w.tabs[2]); look.Title != "Stock Screener" {
		t.Errorf("the page's tab is titled %q", look.Title)
	}
	// A filter from its pill, then Save with a name: one screen in the process's state.
	click(t, s, "Mkt cap")
	s.Frame()
	s.Frame()
	r, ok := s.Find("Mega")
	if !ok {
		t.Fatal("the pill's menu has no Mega")
	}
	s.Click(mid(r))
	waitOn(t, s, "Save")
	if _, ok := s.Find("TINY"); ok {
		t.Error("the filter kept a small company")
	}
	click(t, s, "Save")
	s.Frame()
	s.Frame()
	s.Type("Giants")
	s.Frame()
	s.Press(key.NameReturn, 0)
	waitOn(t, s, "Giants")
	saved := 0
	d.state.View(func(st *state.State) {
		for _, raw := range st.Screens {
			if strings.Contains(string(raw), `"name":"Giants"`) && strings.Contains(string(raw), `"market_cap"`) {
				saved++
			}
		}
	})
	if saved != 1 {
		t.Fatalf("the state has %d screens called Giants", saved)
	}
	// A row's click: the last chart tab used, B, shows the symbol.
	r = waitOn(t, s, "AAPL")
	s.Click(float32(r.Max.X+300), float32(r.Min.Y+4))
	for range 6 {
		s.Frame()
	}
	if w.active != 1 || symbolOf(t, d, "B") != "US:AAPL" {
		t.Fatalf("after the row's click tab %d is shown and B has %q", w.active, symbolOf(t, d, "B"))
	}

	// Both heatmaps, and a tile's click.
	d.openPage(w.tabs[1], "/heatmap/stock/")
	r = waitOn(t, s, "MSFT")
	if look := d.tabLook(w.shown()); look.Title != "Stock Heatmap" {
		t.Errorf("the heatmap's tab is titled %q", look.Title)
	}
	s.Click(mid(r))
	for range 6 {
		s.Frame()
	}
	if w.active != 1 || symbolOf(t, d, "B") != "US:MSFT" {
		t.Fatalf("after the tile's click tab %d is shown and B has %q", w.active, symbolOf(t, d, "B"))
	}
	d.openPage(w.tabs[1], "/heatmap/crypto/")
	r = waitOn(t, s, "ETH")
	s.Click(mid(r))
	for range 6 {
		s.Frame()
	}
	if symbolOf(t, d, "B") != "BINANCE:ETHUSDT" {
		t.Fatalf("after the coin's click B has %q", symbolOf(t, d, "B"))
	}
	want := pagesOf(w)
	if !slices.Equal(want, []string{"A", "B", "/heatmap/crypto/", "/heatmap/stock/", "/screener/"}) {
		t.Fatalf("the tabs are %v", want)
	}
	if err := d.close(); err != nil {
		t.Fatal(err)
	}

	// A quit and a launch: the page tabs are back beside the chart tabs, and the screen is in the menu.
	asked := len(mk.screens)
	m2 := &fakeMaker{}
	d2, err := launchWith(home, 0, pagesData{m: mk}, m2)
	if err != nil {
		t.Fatal(err)
	}
	defer d2.close()
	w2 := d2.wins[0]
	if got := pagesOf(w2); !slices.Equal(got, want) || w2.active != 1 {
		t.Fatalf("the tabs came back as %v, shown %d", got, w2.active)
	}
	s2 := screenOf(t, w2)
	s2.Frame()
	if sh := w2.tabs[1].sh; sh == nil || w2.tabs[0].layout != "A" || w2.tabs[1].layout != "B" || symbolOf(t, d2, "B") != "BINANCE:ETHUSDT" {
		t.Errorf("the chart tabs aren't bound to their layouts")
	}
	if len(mk.screens) != asked {
		t.Error("a page tab that isn't shown asked for its rows at launch")
	}
	w2.show(4)
	waitOn(t, s2, "AAPL")
	if look := d2.tabLook(w2.tabs[4]); look.Title != "Stock Screener" {
		t.Errorf("the page's tab came back titled %q", look.Title)
	}
	click(t, s2, "All stocks")
	s2.Frame()
	s2.Frame()
	if _, ok := s2.Find("Giants"); !ok {
		t.Error("the saved screen isn't in the screen's menu after the launch")
	}
}
