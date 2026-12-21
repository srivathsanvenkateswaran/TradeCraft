package shell

import (
	"image"
	"slices"
	"testing"
	"time"

	"tradecraft/internal/market"
)

// aaplPreMarket is AAPL's quote at 07:04 New York on Monday 21 Dec 2026 as /api/quotes now has it: Friday's
// regular close and change, and the pre-market trade apart (tradingview.com, same moment: 337.76 +9.03 +2.75%,
// and 337.67 −0.09 −0.03% Pre-market in the details).
var aaplPreMarket = Quote{Price: 337.76, PrevClose: 328.73, ChangePct: 9.03 / 328.73 * 100,
	ExtPrice: 337.67, ExtChangePct: (337.67 - 337.76) / 337.76 * 100, Session: "pre"}

// Outside regular hours the row and the details are the regular session's close and change, also beside a chart
// with extended hours whose last bar is a pre-market trade, as tradingview.com's are: AAPL read 336.85 −0.27%
// (its post-market trade) while the 1D legend said +2.75%. The details have the trade on a line of its own, and
// paper trading's price is it.
func TestAPreMarketRowIsTheRegularSessions(t *testing.T) {
	state := `{"panes":[{"symbol":"US:AAPL","tf":"1h"}],"watchlists":{"Main":["US:AAPL"]},"activeWatchlist":"Main"}`
	ts, _ := detailsShell(t, state, newDetailsMarket(), nil)
	ts.setQuotes(map[string]Quote{"US:AAPL": aaplPreMarket})
	ts.w.Frame()
	if p, ok := ts.tradingPrice("US:AAPL"); !ok || p != 337.67 {
		t.Errorf("paper trading's price is %v (%v), want the pre-market trade 337.67", p, ok)
	}
	// The chart (with extended hours) brings a pre-market bar.
	ts.feedTick(t, 337.70)
	ts.w.Frame()
	want := []string{"AAPL", "337.76", "9.03", "2.75%"}
	if ts.watchlist.noChg {
		want = slices.Delete(want, 2, 3)
	}
	if got := ts.rowTexts(t, "AAPL"); !slices.Equal(got[:min(len(got), len(want))], want) {
		t.Errorf("the row says %q, want %q", got, want)
	}
	for _, text := range []string{"337.76", "337.67", "−0.09", "−0.03%"} {
		ts.detailsText(t, text)
	}
	if _, ok := findIn(ts.w, ts.detailsRect(), "337.70"); ok {
		t.Error("the details show the chart's pre-market bar as the price")
	}
	if p, ok := ts.tradingPrice("US:AAPL"); !ok || p != 337.70 {
		t.Errorf("paper trading's price is %v (%v), want the chart's newer pre-market trade", p, ok)
	}
}

// A quote whose pre-market trade moved is a new one for the rows: the details show it.
func TestANewPreMarketTradeIsANewQuote(t *testing.T) {
	first, _ := makeQuotes([]string{"US:AAPL"}, []string{"US:AAPL"}, map[string]Quote{"US:AAPL": aaplPreMarket}, nil, nil)
	moved := aaplPreMarket
	moved.ExtPrice, moved.ExtChangePct = 337.80, (337.80-337.76)/337.76*100
	if _, changed := makeQuotes([]string{"US:AAPL"}, []string{"US:AAPL"}, map[string]Quote{"US:AAPL": moved}, first, nil); !changed {
		t.Error("a new pre-market trade is the same quote")
	}
	if _, changed := makeQuotes([]string{"US:AAPL"}, []string{"US:AAPL"}, map[string]Quote{"US:AAPL": aaplPreMarket}, first, nil); changed {
		t.Error("the same quote is a new one")
	}
}

// A row whose market is in its pre- or post-market hours has tradingview.com's dot after the symbol: orange
// before the open, blue after the close, none while it is open or closed and for crypto.
func TestTheMarketDot(t *testing.T) {
	ny, _ := time.LoadLocation("America/New_York")
	for _, c := range []struct {
		at   time.Time
		want market.MarketStatus
	}{
		{time.Date(2026, 12, 21, 7, 4, 0, 0, ny), market.PreMarket},
		{time.Date(2026, 12, 21, 11, 0, 0, 0, ny), ""},
		{time.Date(2026, 12, 21, 17, 0, 0, 0, ny), market.PostMarket},
		{time.Date(2026, 12, 20, 12, 0, 0, 0, ny), ""}, // a Sunday
	} {
		at := c.at
		ts := openTestShellWith(t, twoLists, &memPrefs{}, image.Pt(1280, 800), 1, func(_ *fakeData, cfg *Config) {
			cfg.Now = func() time.Time { return at }
		})
		waitForLoad(t, ts.Shell, ts.w, ts.data)
		ts.w.Frame()
		if got := ts.watchlist.dotted["US:AAPL"]; got != c.want {
			t.Errorf("at %v AAPL's dot is %q, want %q", at, got, c.want)
		}
		if got := ts.watchlist.dotted["BINANCE:BTCUSDT"]; got != "" {
			t.Errorf("at %v BTCUSDT has the dot %q", at, got)
		}
	}
}

// The title is the regular session's close and change outside regular hours, as tradingview.com's ("AAPL
// 337.76 ▲ +2.75%" in pre-market), also when the chart's last bar is a pre-market trade.
func TestAPreMarketTitleIsTheRegularSessions(t *testing.T) {
	ts, o, _ := titleShell(t, "US:KO", true, fixedQuotes(map[string]Quote{
		"US:KO":  {Price: 50, PrevClose: 49, ChangePct: 1 / 49.0 * 100, ExtPrice: 51, ExtChangePct: 2, Session: "pre"},
		"US:PEP": quote(60, 1),
	}))
	awaitTitle(t, ts, o, " ▲ +2.04% TradeCraft")
	ts.feedTick(t, 51)
	for range 3 {
		ts.w.Advance(titleEvery)
		ts.w.Frame()
	}
	if got := o.take(); len(got) > 0 && got[len(got)-1] != "KO 50.00 ▲ +2.04% TradeCraft" {
		t.Errorf("after a pre-market bar the title is %q, want the regular close's", got[len(got)-1])
	}
}
