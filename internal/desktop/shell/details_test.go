package shell

import (
	"context"
	"image"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"gioui.org/io/pointer"

	"tradecraft/internal/desktop/kit/kittest"
	"tradecraft/internal/market"
	"tradecraft/internal/state"
)

// detailsMarket is a market.Source that answers the details' questions from its maps and counts them. A
// symbol in hold waits for its context to end, which cancelled records.
type detailsMarket struct {
	market.Source // nil: the details ask only for Details and News

	mu        sync.Mutex
	details   map[string]market.Details
	news      map[string]market.NewsPage
	asked     []string // the symbols Details was asked for, in order
	newsAsked []string
	hold      map[string]bool
	cancelled []string
}

func newDetailsMarket() *detailsMarket {
	return &detailsMarket{
		details: map[string]market.Details{
			"US:AAPL": {Symbol: "US:AAPL", Name: "Apple Inc.", Exchange: "NASDAQ", Type: "stock", Currency: "USD",
				Sector: "Electronic Technology", Industry: "Telecommunications Equipment",
				Price: 189.25, Change: 1.25, ChangePct: 0.66, Volume: 51_234_000, AvgVolume30: 48_900_000,
				Stats: []market.Stat{{Name: "Market cap", Value: "2.94T"}, {Name: "P/E", Value: "29.41"}}},
			"BINANCE:BTCUSDT": {Symbol: "BINANCE:BTCUSDT", Name: "Bitcoin / TetherUS", Exchange: "Binance", Type: "crypto", Currency: "USDT",
				Price: 97250.5, Change: -1210.5, ChangePct: -1.23, Volume: 18_250, AvgVolume30: 21_400},
			"NSE:RELIANCE": {Symbol: "NSE:RELIANCE", Name: "Reliance Industries", Exchange: "NSE", Type: "stock", Currency: "INR",
				Price: 1250.4, Change: 3.1, ChangePct: 0.25},
		},
		news: map[string]market.NewsPage{
			"US:AAPL": {Items: []market.NewsItem{
				{Title: "Apple's shares rise ahead of its results", Source: "Reuters", URL: "https://example.com/apple-1", Time: testStart.Add(-2 * time.Hour)},
				{Title: "What to watch in Apple's quarter", Source: "MarketWatch", URL: "https://example.com/apple-2", Time: testStart.Add(-26 * time.Hour)},
			}},
			"BINANCE:BTCUSDT": {Items: []market.NewsItem{
				{Title: "Bitcoin holds above 97,000", Source: "CoinDesk", URL: "https://example.com/btc", Time: testStart.Add(-13 * time.Minute)},
			}},
			"NSE:RELIANCE": {Missing: &market.Missing{What: "News for NSE stocks", Why: "No free source has news for Indian stocks yet."}},
		},
		hold: map[string]bool{},
	}
}

func (m *detailsMarket) Details(ctx context.Context, symbol string) (market.Details, error) {
	m.mu.Lock()
	m.asked = append(m.asked, symbol)
	hold := m.hold[symbol]
	d, ok := m.details[symbol]
	m.mu.Unlock()
	if hold {
		<-ctx.Done()
		m.mu.Lock()
		m.cancelled = append(m.cancelled, symbol)
		m.mu.Unlock()
		return market.Details{}, ctx.Err()
	}
	if !ok {
		return market.Details{Symbol: symbol, Missing: &market.Missing{What: "Details of " + symbol, Why: "No source has them."}}, nil
	}
	return d, nil
}

func (m *detailsMarket) News(ctx context.Context, q market.NewsQuery) (market.NewsPage, error) {
	m.mu.Lock()
	m.newsAsked = append(m.newsAsked, q.Symbol)
	hold := m.hold[q.Symbol]
	p := m.news[q.Symbol]
	m.mu.Unlock()
	if hold {
		<-ctx.Done()
		return market.NewsPage{}, ctx.Err()
	}
	return p, nil
}

// askedFor is the symbols Details was asked for so far.
func (m *detailsMarket) askedFor() []string {
	m.mu.Lock()
	defer m.mu.Unlock()
	return slices.Clone(m.asked)
}

// detailsShell is a shell on stateJSON with m as its market, its first chart loaded and the details' answers
// taken. opened collects the addresses OpenURL was given.
func detailsShell(t *testing.T, stateJSON string, m *detailsMarket, prefs *memPrefs) (ts *testShell, opened *[]string) {
	t.Helper()
	var urls []string
	if prefs == nil {
		prefs = &memPrefs{}
	}
	ts = openTestShellWith(t, stateJSON, prefs, image.Pt(1280, 800), 1, func(_ *fakeData, cfg *Config) {
		cfg.Market = m
		cfg.OpenURL = func(u string) { urls = append(urls, u) }
	})
	waitForLoad(t, ts.Shell, ts.w, ts.data)
	if len(m.hold) == 0 {
		ts.settleDetails(t)
	}
	return ts, &urls
}

// settleDetails lays out frames until the details have every answer they asked for.
func (ts *testShell) settleDetails(t *testing.T) {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for {
		ts.w.Frame()
		if !ts.watchlist.details.busy() {
			ts.w.Frame()
			return
		}
		if time.Now().After(deadline) {
			t.Fatal("the details didn't get their answers")
		}
		select {
		case <-ts.data.woke:
		case <-time.After(5 * time.Millisecond):
		}
	}
}

// detailsRect is where the details are: under the split handle.
func (ts *testShell) detailsRect() image.Rectangle { return ts.watchlist.details.rect }

// detailsText is where text is in the details, which the test fails without.
func (ts *testShell) detailsText(t *testing.T, text string) image.Rectangle {
	t.Helper()
	r, ok := findIn(ts.w, ts.detailsRect(), text)
	if !ok {
		var all []string
		for _, x := range ts.w.Texts() {
			if x.Bounds.In(ts.detailsRect()) {
				all = append(all, x.Text)
			}
		}
		t.Fatalf("the details have no %q: %q", text, all)
	}
	return r
}

const detailsAAPLChart = `{"panes":[{"symbol":"US:AAPL","tf":"1D"}],"watchlists":{"Main":["US:AAPL","BINANCE:BTCUSDT"]},"activeWatchlist":"Main"}`

// The split handle is 5 high with ns-resize at 378 of a 758 high panel; dragging it makes the details higher,
// and the height is remembered.
func TestTheSplitHandle(t *testing.T) {
	prefs := &memPrefs{}
	ts, _ := detailsShell(t, detailsAAPLChart, newDetailsMarket(), prefs)
	side := ts.regions.side
	h := ts.watchlist.details.handle
	if h.Dy() != detailsHandle || h.Min.Y-side.Min.Y != side.Dy()*detailsListShare/detailsShareOf {
		t.Fatalf("the handle is %v in the panel %v", h, side)
	}
	if side.Dy() == 758 && h.Min.Y-side.Min.Y != 378 {
		t.Errorf("the handle is at %d of the panel, measured 378", h.Min.Y-side.Min.Y)
	}
	mid := float32(h.Min.Y) + float32(h.Dy())/2
	ts.w.Move(float32(side.Min.X+100), mid)
	ts.w.Frame()
	if c := ts.w.Cursor(); c != pointer.CursorNorthSouthResize {
		t.Errorf("the cursor over the handle is %v", c)
	}
	before := ts.detailsRect().Dy()
	ts.w.Drag(float32(side.Min.X+100), mid, float32(side.Min.X+100), mid-50, 5)
	ts.w.Frame()
	if got := ts.detailsRect().Dy(); got != before+50 {
		t.Errorf("the details are %d high after a drag of 50 up, were %d", got, before)
	}
	ts.Close()
	if b := string(prefs.b); !strings.Contains(b, `"detailsH":`) {
		t.Errorf("the height isn't remembered: %s", b)
	}
}

// The head has the ticker; under it the name and the exchange in a line of 22, the type in one of 17, and the
// sector and the industry in one of 17 (6.4, 32.8).
func TestTheHead(t *testing.T) {
	ts, _ := detailsShell(t, detailsAAPLChart, newDetailsMarket(), nil)
	d := ts.detailsRect()
	tk := ts.detailsText(t, "AAPL")
	if tk.Min.Y-d.Min.Y > detailsHead {
		t.Errorf("the ticker is at %v, under the head", tk)
	}
	name := ts.detailsText(t, "Apple Inc. · NASDAQ")
	kind := ts.detailsText(t, "Stock")
	sector := ts.detailsText(t, "Electronic Technology · Telecommunications Equipment")
	if name.Min.Y < d.Min.Y+detailsHead || kind.Min.Y != name.Max.Y || sector.Min.Y != kind.Max.Y {
		t.Errorf("the name is at %v, the type at %v, the sector at %v", name, kind, sector)
	}
	if name.Dy() != 22 || kind.Dy() != 17 {
		t.Errorf("the lines are %d and %d high, measured 22 and 17", name.Dy(), kind.Dy())
	}
	if name.Min.X != d.Min.X+detailsPad {
		t.Errorf("the name starts at %d, want %d in", name.Min.X-d.Min.X, detailsPad)
	}
}

// The price is 28 on a line of 36 with its currency after it, and the change 16 on a line of 24.
func TestThePriceAndChange(t *testing.T) {
	ts, _ := detailsShell(t, detailsAAPLChart, newDetailsMarket(), nil)
	price := ts.detailsText(t, "189.25")
	cur := ts.detailsText(t, "USD")
	chg := ts.detailsText(t, "+1.25  +0.66%")
	if price.Dy() != 36 || chg.Dy() != 24 || cur.Dy() != 16 {
		t.Errorf("the price's line is %d, the currency's %d, the change's %d", price.Dy(), cur.Dy(), chg.Dy())
	}
	if cur.Min.X <= price.Max.X || chg.Min.Y < price.Max.Y {
		t.Errorf("the price %v, the currency %v, the change %v", price, cur, chg)
	}
}

// The session's line says what the market does now, as the legend's market item has it, on a line of 18.
func TestTheSessionLine(t *testing.T) {
	ts, _ := detailsShell(t, detailsAAPLChart, newDetailsMarket(), nil)
	st, _ := ts.statusFor("US:AAPL", testStart)
	word := detailsSessionWords[st].word
	if word == "" {
		t.Fatalf("the test's moment has no state for US:AAPL: %s", st)
	}
	r := ts.detailsText(t, word)
	if r.Dy() != 18 || r.Min.Y < ts.detailsText(t, "+1.25  +0.66%").Max.Y {
		t.Errorf("the session's line %q is at %v", word, r)
	}
}

// Volume and Avg. volume (30D) come first, then the key stats the source has.
func TestKeyStats(t *testing.T) {
	ts, _ := detailsShell(t, detailsAAPLChart, newDetailsMarket(), nil)
	vol := ts.detailsText(t, "Volume")
	avg := ts.detailsText(t, "Avg. volume (30D)")
	ts.detailsText(t, "51.23M")
	ts.detailsText(t, "48.90M")
	ts.scrollDetailsTo(t, "Market cap")
	cap := ts.detailsText(t, "Market cap")
	ts.detailsText(t, "2.94T")
	ts.detailsText(t, "29.41")
	if avg.Min.X <= vol.Min.X {
		t.Errorf("Volume is at %v and Avg. volume at %v", vol, avg)
	}
	_ = cap
}

// scrollDetailsTo scrolls the details until text is in view.
func (ts *testShell) scrollDetailsTo(t *testing.T, text string) {
	t.Helper()
	d := ts.detailsRect()
	for range 40 {
		if r, ok := findIn(ts.w, d, text); ok && r.Max.Y <= d.Max.Y {
			return
		}
		ts.w.Scroll(float32(d.Min.X+50), float32(d.Min.Y+100), 0, 60)
		ts.w.Frame()
	}
	t.Fatalf("%q never came into view", text)
}

// The headlines are under the stats: a row's title, then its source and age; a click opens the publisher's
// page.
func TestHeadlinesUnderTheStats(t *testing.T) {
	ts, opened := detailsShell(t, detailsAAPLChart, newDetailsMarket(), nil)
	ts.scrollDetailsTo(t, "Reuters · 2 hours ago")
	title := ts.detailsText(t, "Apple's shares rise ahead of its results")
	meta := ts.detailsText(t, "Reuters · 2 hours ago")
	if meta.Min.Y < title.Max.Y {
		t.Errorf("the title %v and its source %v", title, meta)
	}
	ts.scrollDetailsTo(t, "Market cap")
	if r, ok := findIn(ts.w, ts.detailsRect(), "Market cap"); ok && r.Min.Y > title.Min.Y {
		t.Errorf("the headlines %v are over the stats %v", title, r)
	}
	ts.scrollDetailsTo(t, "Reuters · 2 hours ago")
	title = ts.detailsText(t, "Apple's shares rise ahead of its results")
	ts.w.Click(float32(title.Min.X+10), float32(title.Min.Y+5))
	ts.w.Frame()
	if !slices.Equal(*opened, []string{"https://example.com/apple-1"}) {
		t.Errorf("the click opened %q", *opened)
	}
}

// India's news has no source: the news section says so, and the price still shows.
func TestAMissingSectionSaysWhy(t *testing.T) {
	ts, _ := detailsShell(t, `{"panes":[{"symbol":"NSE:RELIANCE","tf":"1D"}]}`, newDetailsMarket(), nil)
	ts.detailsText(t, "1,250.40")
	ts.scrollDetailsTo(t, "News for NSE stocks")
	ts.detailsText(t, "No free source has news for Indian stocks yet.")
	// A symbol without any details: the price comes from the quotes, and the details say why they are missing.
	m := newDetailsMarket()
	ts2, _ := detailsShell(t, `{"panes":[{"symbol":"X:NONE","tf":"1D"}]}`, m, nil)
	ts2.detailsText(t, "Details of X:NONE")
	ts2.detailsText(t, "NONE")
}

// A change of the chart's symbol cancels what was asked for the old one and asks for the new one; an answer
// for the old one is dropped.
func TestTheChartsSymbolDrivesIt(t *testing.T) {
	m := newDetailsMarket()
	m.hold["US:AAPL"] = true
	ts, _ := detailsShell(t, detailsAAPLChart, m, nil)
	for range 3 {
		ts.w.Frame()
	}
	ts.setSymbol("BINANCE:BTCUSDT")
	waitForLoad(t, ts.Shell, ts.w, ts.data)
	ts.settleDetails(t)
	if got := m.askedFor(); !slices.Equal(got, []string{"US:AAPL", "BINANCE:BTCUSDT"}) {
		t.Errorf("asked for %q", got)
	}
	m.mu.Lock()
	cancelled := slices.Clone(m.cancelled)
	m.mu.Unlock()
	if !slices.Equal(cancelled, []string{"US:AAPL"}) {
		t.Errorf("cancelled %q", cancelled)
	}
	ts.detailsText(t, "BTCUSDT")
	ts.detailsText(t, "Bitcoin / TetherUS · Binance")
}

// Making another chart of the grid active shows its symbol's details.
func TestAnotherActiveChartDrivesIt(t *testing.T) {
	m := newDetailsMarket()
	ts, _ := detailsShell(t, `{"layout":"2v","panes":[{"symbol":"US:AAPL"},{"symbol":"BINANCE:BTCUSDT"}]}`, m, nil)
	waitForAll(t, ts)
	ts.setActive(t, 1)
	ts.settleDetails(t)
	if got := m.askedFor(); got[len(got)-1] != "BINANCE:BTCUSDT" {
		t.Errorf("asked for %q", got)
	}
	ts.detailsText(t, "BTCUSDT")
}

// While the details are collapsed nothing is asked; opened again, they ask for the chart's symbol.
func TestNothingAskedWhileCollapsed(t *testing.T) {
	m := newDetailsMarket()
	prefs := &memPrefs{}
	ts, _ := detailsShell(t, detailsAAPLChart, m, prefs)
	press(t, ts.w, detailsCollapseName)
	ts.w.Frame()
	if ts.detailsRect().Dy() != detailsHead {
		t.Fatalf("collapsed, the details are %d high", ts.detailsRect().Dy())
	}
	ts.setSymbol("BINANCE:BTCUSDT")
	waitForLoad(t, ts.Shell, ts.w, ts.data)
	ts.settleDetails(t)
	if got := m.askedFor(); !slices.Equal(got, []string{"US:AAPL"}) {
		t.Errorf("collapsed, the details asked for %q", got)
	}
	press(t, ts.w, detailsExpandName)
	ts.settleDetails(t)
	if got := m.askedFor(); !slices.Equal(got, []string{"US:AAPL", "BINANCE:BTCUSDT"}) {
		t.Errorf("opened, the details asked for %q", got)
	}
	ts.Close()
	if b := string(prefs.b); strings.Contains(b, `"detailsOpen":false`) {
		t.Errorf("open again, the prefs say %s", b)
	}
}

// A hidden tab's details ask nothing; shown again, they ask for what the chart shows then.
func TestNothingAskedWhileTheTabIsHidden(t *testing.T) {
	m := newDetailsMarket()
	ts, _ := detailsShell(t, detailsAAPLChart, m, nil)
	ts.SetHidden(true)
	sym := "BINANCE:BTCUSDT"
	ts.store.Update("other", func(st *state.State) { st.Panes[0].Symbol = &sym })
	for range 5 {
		ts.w.Frame()
	}
	if got := m.askedFor(); !slices.Equal(got, []string{"US:AAPL"}) {
		t.Errorf("hidden, the details asked for %q", got)
	}
	ts.SetHidden(false)
	waitForLoad(t, ts.Shell, ts.w, ts.data)
	ts.settleDetails(t)
	if got := m.askedFor(); !slices.Equal(got, []string{"US:AAPL", "BINANCE:BTCUSDT"}) {
		t.Errorf("shown again, the details asked for %q", got)
	}
}

// Without a market source the panel has no details: the list has the whole page.
func TestNoDetailsWithoutAMarket(t *testing.T) {
	ts := watchShell(t, twoLists, 1)
	if !ts.watchlist.details.rect.Empty() {
		t.Errorf("the details are at %v without a market", ts.watchlist.details.rect)
	}
}

var _ = kittest.Text{}
