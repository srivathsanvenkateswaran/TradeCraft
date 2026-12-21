package shell

import (
	"context"
	"image"
	"math"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"gioui.org/io/pointer"

	"tradecraft/internal/desktop/kit/kittest"
	"tradecraft/internal/market"
	"tradecraft/internal/series"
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

// The price is 28 on a line of 36 with its currency after it, and the change 16 on a line of 24: the amount
// and the percent, 8 apart, as TradingView Desktop has them (measurements 47.3).
func TestThePriceAndChange(t *testing.T) {
	ts, _ := detailsShell(t, detailsAAPLChart, newDetailsMarket(), nil)
	price := ts.detailsText(t, "189.25")
	cur := ts.detailsText(t, "USD")
	chg, pct := ts.detailsText(t, "+1.25"), ts.detailsText(t, "+0.66%")
	if price.Dy() != 36 || chg.Dy() != 24 || pct.Dy() != 24 || cur.Dy() != 16 {
		t.Errorf("the price's line is %d, the currency's %d, the change's %d and %d", price.Dy(), cur.Dy(), chg.Dy(), pct.Dy())
	}
	if cur.Min.X != price.Max.X+4 || chg.Min.Y < price.Max.Y {
		t.Errorf("the price %v, the currency %v, the change %v", price, cur, chg)
	}
	if pct.Min.X != chg.Max.X+8 || pct.Min.Y != chg.Min.Y || chg.Min.X != ts.detailsRect().Min.X+detailsPad {
		t.Errorf("the change is at %v and its percent at %v: want them 8 apart on one line", chg, pct)
	}
}

// The data's letter is over the currency, after the price (47.3): "D" on the price's first 16, the currency on
// the 16 under it. Without a letter the currency is where it is with one.
func TestTheDataLetterIsOverTheCurrency(t *testing.T) {
	m := newDetailsMarket()
	d := m.details["US:AAPL"]
	d.Fresh = series.Freshness{Kind: series.Delayed, DelayMin: 15}
	m.details["US:AAPL"] = d
	ts, _ := detailsShell(t, detailsAAPLChart, m, nil)
	price, cur := ts.detailsText(t, "189.25"), ts.detailsText(t, "USD")
	var letter image.Rectangle
	found := false
	for _, x := range ts.w.Texts() {
		if x.Text == "D" && x.Bounds.In(ts.detailsRect()) {
			letter, found = x.Bounds, true
		}
	}
	if !found || letter.Min.X != price.Max.X+4 || letter.Min.Y != price.Min.Y || cur.Min.X != letter.Min.X || cur.Min.Y != letter.Max.Y {
		t.Errorf("the letter is at %v (%v), the currency at %v, the price at %v", letter, found, cur, price)
	}
	plain, _ := detailsShell(t, detailsAAPLChart, newDetailsMarket(), nil)
	if got := plain.detailsText(t, "USD"); got.Min.Y != cur.Min.Y || got.Min.X != cur.Min.X {
		t.Errorf("without a letter the currency is at %v, with one at %v", got, cur)
	}
}

// The session's line says what the market does now, as the legend's market item has it, on a line of 18: the
// item's icon in a box of 18, then the words (47.3).
func TestTheSessionLine(t *testing.T) {
	ts, _ := detailsShell(t, detailsAAPLChart, newDetailsMarket(), nil)
	st, _ := ts.statusFor("US:AAPL", testStart)
	word := detailsSessionWords[st].word
	if word == "" {
		t.Fatalf("the test's moment has no state for US:AAPL: %s", st)
	}
	r := ts.detailsText(t, word)
	if r.Dy() != 18 || r.Min.Y != ts.detailsText(t, "+1.25").Max.Y {
		t.Errorf("the session's line %q is at %v", word, r)
	}
	if want := ts.detailsRect().Min.X + detailsPad + 18; r.Min.X != want {
		t.Errorf("the words start at %d, want %d: after the icon's 18", r.Min.X, want)
	}
}

// Volume and Avg. volume (30D) come first, then the key stats the source has. Volume is at the left and the
// average at the right edge, with its value under it, and under both a bar of 6 says how the day's volume
// compares (47.3).
func TestKeyStats(t *testing.T) {
	ts, _ := detailsShell(t, detailsAAPLChart, newDetailsMarket(), nil)
	vol := ts.detailsText(t, "Volume")
	avg := ts.detailsText(t, "Avg. volume (30D)")
	v, a := ts.detailsText(t, "51.23\u202fM"), ts.detailsText(t, "48.90\u202fM")
	right := ts.detailsRect().Max.X - detailsPad
	if vol.Min.X != ts.detailsRect().Min.X+detailsPad || avg.Max.X != right || a.Max.X != right || v.Min.X != vol.Min.X || a.Min.Y != v.Min.Y || v.Min.Y != vol.Max.Y {
		t.Errorf("Volume is at %v over %v, Avg. volume at %v over %v: want the average at the right edge %d", vol, v, avg, a, right)
	}
	bar := ts.watchlist.details.volumeBar
	if bar.Dy() != 6 || bar.Min.Y != v.Max.Y+4 || bar.Min.X != vol.Min.X || bar.Max.X != right {
		t.Errorf("the bar is at %v, the values end at %d", bar, v.Max.Y)
	}
	if got := detailsVolumeShare(117.29e6, 354.46e6); math.Abs(got-0.2486) > 0.0001 {
		t.Errorf("the bar's share for 117.29 M of an average 354.46 M is %.4f, TradingView's is 0.2486", got)
	}
	if got := detailsVolumeShare(5, 0); got != 1 {
		t.Errorf("without an average the share is %v", got)
	}
	ts.scrollDetailsTo(t, "Market cap")
	ts.detailsText(t, "Market cap")
	ts.detailsText(t, "2.94T")
	ts.detailsText(t, "29.41")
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
	ts.detailsText(t, "1,250.4") // NSE's one decimal from 1,000 on, as the watchlist and the chart write it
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

// The details' price and change follow the chart's live price, as tradingview.com's do, and say what the
// watchlist's row says: they stayed at the source's figures of when they were asked for (45,921.34, −521.63,
// −1.12%) while the chart and the row moved on (45,870.41, −671.13, −1.44%). The change is from the close
// before today's bar: 98,461.00 here, whether a quote or the source's figures say it.
func TestALiveTickMovesTheDetails(t *testing.T) {
	for _, listed := range []bool{true, false} {
		state := `{"panes":[{"symbol":"BINANCE:BTCUSDT","tf":"1D"}],"watchlists":{"Main":["US:AAPL"]},"activeWatchlist":"Main"}`
		if listed {
			state = `{"panes":[{"symbol":"BINANCE:BTCUSDT","tf":"1D"}],"watchlists":{"Main":["BINANCE:BTCUSDT"]},"activeWatchlist":"Main"}`
		}
		ts, _ := detailsShell(t, state, newDetailsMarket(), nil)
		if listed {
			ts.setQuotes(map[string]Quote{"BINANCE:BTCUSDT": quote(97250.5, (97250.5-98461)/98461*100)})
			ts.w.Frame()
		}
		ts.feedTick(t, 97000)
		ts.w.Frame()
		for _, text := range []string{"97,000.00", "−1,461.00", "−1.48%"} {
			if _, ok := findIn(ts.w, ts.detailsRect(), text); !ok {
				var all []string
				for _, x := range ts.w.Texts() {
					if x.Bounds.In(ts.detailsRect()) {
						all = append(all, x.Text)
					}
				}
				t.Errorf("listed %v: after a tick to 97,000.00 the details have no %q: %q", listed, text, all[:min(len(all), 8)])
			}
		}
		if listed {
			// A change of eight characters leaves Chg no room beside "BTCUSDT" in a panel of 300 (watchlist.go's fit).
			want := []string{"BTCUSDT", "97,000.00", "−1,461.00", "−1.48%"}
			if ts.watchlist.noChg {
				want = slices.Delete(want, 2, 3)
			}
			if got := ts.rowTexts(t, "BTCUSDT"); !slices.Equal(got, want) {
				t.Errorf("the row says %q", got)
			}
		}
	}
}

// Details that CoinGecko filled, when the daily bars failed, have a percent of the rolling 24 hours and no
// close: the details show the price and no day's change, rather than live − snapshot or 0.00.
func TestCoinGeckosFiguresHaveNoDaysChange(t *testing.T) {
	m := newDetailsMarket()
	m.details["BINANCE:BTCUSDT"] = market.Details{Symbol: "BINANCE:BTCUSDT", Name: "Bitcoin / TetherUS", Currency: "USDT", Price: 97250.5, ChangePct: -1.23}
	ts, _ := detailsShell(t, `{"panes":[{"symbol":"BINANCE:BTCUSDT","tf":"1D"}],"watchlists":{"Main":["US:AAPL"]},"activeWatchlist":"Main"}`, m, nil)
	ts.feedTick(t, 97000)
	ts.w.Frame()
	ts.detailsText(t, "97,000.00")
	for _, wrong := range []string{"−250.50", "0.00", "−1.23%", "−0.26%"} {
		if _, ok := findIn(ts.w, ts.detailsRect(), wrong); ok {
			t.Errorf("the details show %q", wrong)
		}
	}
}
