package shell

import (
	"context"
	"encoding/json"
	"image"
	"os"
	"slices"
	"strings"
	"testing"
	"time"

	"tradecraft/internal/paper"
	"tradecraft/internal/series"
	"tradecraft/internal/state"
)

// replayTradeShell is replayShell with a live paper account wired, which replay trading must leave alone.
func replayTradeShell(t *testing.T, stateJSON string, setup func(f *fakeData)) (*testShell, *tradingFake) {
	t.Helper()
	ft := newTradingFake()
	ts := openTestShellWith(t, stateJSON, &memPrefs{}, image.Pt(1280, 800), 1, func(f *fakeData, c *Config) {
		f.tfBars = replayBars()
		if setup != nil {
			setup(f)
		}
		c.Trading = ft
	})
	waitForAll(t, ts)
	ts.settleTrading(t)
	return ts, ft
}

// storedReplayPaper is the replay account as the store has it.
func storedReplayPaper(t *testing.T, ts *testShell) paper.Account {
	t.Helper()
	var raw json.RawMessage
	ts.store.View(func(st *state.State) { raw = slices.Clone(st.ReplayPaper) })
	var a paper.Account
	if len(raw) > 0 {
		if err := json.Unmarshal(raw, &a); err != nil {
			t.Fatalf("the stored replayPaper is %s: %v", raw, err)
		}
	}
	return a
}

// paperWrites counts the store's changes of replayPaper from now on.
func paperWrites(t *testing.T, ts *testShell) *int {
	n := new(int)
	cancel := ts.store.Subscribe(func(c state.Change) {
		if slices.Contains(c.Keys, "replayPaper") {
			*n++
		}
	})
	t.Cleanup(cancel)
	return n
}

// Replay Trading is a tab of the bottom panel while a replay runs, and not before.
func TestTheReplayTradingTabShowsDuringReplay(t *testing.T) {
	ts, _ := replayTradeShell(t, oneHourly, nil)
	ts.openBottom(replayTab)
	if ts.bottomOpen() == replayTab {
		t.Fatal("without a replay the Replay Trading tab opens")
	}
	ts.startAt(0, 300)
	waitReplay(t, ts)
	ts.openBottom(replayTab)
	ts.w.Frame()
	if ts.bottomOpen() != replayTab {
		t.Fatalf("in a replay the panel shows %q", ts.bottomOpen())
	}
	for _, want := range []string{"Replay Trading", "Positions", "Orders", "Order history", "Balance history", "Trade history", "Account balance", "100,000.00"} {
		if got, ok := ts.w.Find(want); !ok || !got.In(ts.regions.panel) {
			t.Errorf("the tab doesn't show %q", want)
		}
	}
}

// A market order fills at the last close the replay shows.
func TestAMarketOrderFillsAtTheReplayedClose(t *testing.T) {
	ts, ft := replayTradeShell(t, oneHourly, nil)
	ts.startAt(0, 300)
	waitReplay(t, ts)
	bars := ts.slots[0].chart.Data().Bars
	ts.openTicket(btc, paper.Buy, paper.Market, 0, "")
	tk := &ts.tradingOf().ticket
	if !tk.replay {
		t.Fatal("a ticket opened on a chart that replays isn't the replay account's")
	}
	tk.qty.SetText("2")
	ts.submitTicket()
	ts.settleTrading(t)
	a := ts.replayAccount()
	if len(a.History) != 1 || a.History[0].Price != bars[300].Close || a.Positions[btc].Qty != 2 || a.History[0].Time != ts.rp.sess.At*1000 {
		t.Fatalf("the replay account's fills are %+v, want 2 at %v at the replay's moment", a.History, bars[300].Close)
	}
	if got := storedReplayPaper(t, ts); got.Positions[btc].Qty != 2 {
		t.Errorf("the store's replayPaper has %+v", got.Positions)
	}
	if calls := ft.said(); len(calls) != 0 {
		t.Errorf("the live account was asked %q", calls)
	}
	if l := lineByID(t, ts.orderLines(ts.cur()), positionLineID); l.Price != bars[300].Close {
		t.Errorf("the chart's position line is %+v", l)
	}
}

// A limit fills on the path of the bar a step shows: at its price when the bar reaches it.
func TestALimitFillsOnTheBarsPath(t *testing.T) {
	ts, _ := replayTradeShell(t, oneHourly, nil)
	ts.startAt(0, 300)
	waitReplay(t, ts)
	bars := ts.slots[0].chart.Data().Bars
	next := bars[301]
	in := (next.Low + next.Open) / 2 // under the open, over the low: the path reaches it
	out := next.Low - 5
	ts.replayPlace(paper.Order{Symbol: btc, Side: paper.Buy, Type: paper.Limit, Price: &in, Qty: 1}, nil)
	ts.replayPlace(paper.Order{Symbol: btc, Side: paper.Buy, Type: paper.Limit, Price: &out, Qty: 1}, nil)
	ts.w.Frame()
	if a := ts.replayAccount(); len(a.Orders) != 2 || len(a.History) != 0 {
		t.Fatalf("before the step the account has %d orders and %d fills (the bar at the cut closed at %v, the limits are at %v and %v)", len(a.Orders), len(a.History), bars[300].Close, in, out)
	}
	ts.forward(t)
	ts.w.Frame()
	a := ts.replayAccount()
	if len(a.History) != 1 || a.History[0].Price != in || len(a.Orders) != 1 || *a.Orders[0].Price != out {
		t.Fatalf("after the step the fills are %+v and the orders %+v: want the limit at %v filled at its price", a.History, a.Orders, in)
	}
}

// With an update interval of 1h on a daily chart the bar at the cut is one bar over 24 steps: a limit that
// it crosses fills once, at its price.
func TestAFormingBarFillsOnce(t *testing.T) {
	day := testStart.Truncate(24 * time.Hour)
	daily := barsOf("1D", 300, day.Add(-24*time.Hour))
	hourly := barsOf("1h", 24*300, testStart.Truncate(time.Hour).Add(-time.Hour))
	ts, _ := replayTradeShell(t, `{"panes":[{"symbol":"BINANCE:BTCUSDT","tf":"1D"}]}`, func(f *fakeData) {
		f.tfBars["1D"] = daily
		f.older = olderFrom(map[string][]series.Candle{"1D": daily, "1h": hourly})
	})
	ts.startAt(0, 250)
	ts.setReplayStep("1h")
	waitReplay(t, ts)
	ts.forward(t)
	r, ok := ts.slots[0].chart.Replay()
	if !ok || r.Forming == nil {
		t.Fatalf("no bar is forming: %+v", r)
	}
	// Over everything the day has shown so far: the hours to come reach it or don't; the test finds out.
	price := r.Forming.High + 3
	ts.replayPlace(paper.Order{Symbol: btc, Side: paper.Sell, Type: paper.Limit, Price: &price, Qty: 1}, nil)
	high := r.Forming.High
	for range 24 {
		ts.forward(t)
		if r, ok := ts.slots[0].chart.Replay(); ok && r.Forming != nil && r.Forming.Time == daily[251].Time {
			high = max(high, r.Forming.High)
		}
	}
	a := ts.replayAccount()
	if high < price {
		t.Fatalf("the day's high %v never reached %v: the fixture proves nothing", high, price)
	}
	if len(a.History) != 1 || a.History[0].Price != price || len(a.Orders) != 0 {
		t.Fatalf("over the day the fills are %+v and the orders %+v: want one fill at %v", a.History, a.Orders, price)
	}
}

// Two charts of one symbol feed the account its price once a step: a limit fills once.
func TestTwoChartsOfOneSymbolFillOnce(t *testing.T) {
	ts, _ := replayTradeShell(t, `{"layout":"2v","panes":[{"symbol":"BINANCE:BTCUSDT","tf":"1h"},{"symbol":"BINANCE:BTCUSDT","tf":"4h"}],"settings":{"syncReplay":true}}`, nil)
	ts.startAtMoment(t, replayBars()["1h"][300].Time+3600, 0)
	waitReplay(t, ts)
	fed := &ts.tradingOf().replay.fed
	*fed = 0
	for range 4 {
		ts.forward(t)
		ts.w.Frame()
	}
	if *fed == 0 || *fed > 4 {
		t.Fatalf("four steps of two charts of one symbol fed the account %d times, want once a step at most", *fed)
	}
	// The price is the chart's with the shorter interval.
	if got, want := ts.tradingOf().replay.seen[btc].Time, ts.slots[0].chart.Data().Bars[0].Time; got == 0 || (got-want)%3600 != 0 {
		t.Errorf("the account's last bar is at %d", got)
	}
	hourly := ts.slots[0]
	var cut series.Candle
	ts.within(hourly, func() {
		d := ts.chart.Data()
		r, _ := ts.chart.Replay()
		cut = d.Bars[afterTime(d.Bars, r.End)-1]
	})
	if got := ts.tradingOf().replay.seen[btc]; got.Time != cut.Time {
		t.Errorf("the account saw the bar at %d, the hourly chart's last is at %d", got.Time, cut.Time)
	}
}

// A jump to another moment is no step: an order that the bars between would have filled stays.
func TestAJumpFillsNothing(t *testing.T) {
	ts, _ := replayTradeShell(t, oneHourly, nil)
	ts.startAt(0, 300)
	waitReplay(t, ts)
	bars := ts.slots[0].chart.Data().Bars
	price := bars[301].Low + 0.5 // the next bar's path crosses it
	ts.replayPlace(paper.Order{Symbol: btc, Side: paper.Buy, Type: paper.Limit, Price: &price, Qty: 1}, nil)
	ts.startAt(0, 340)
	waitReplay(t, ts)
	ts.w.Frame()
	if a := ts.replayAccount(); len(a.History) != 0 || len(a.Orders) != 1 {
		t.Fatalf("after the jump the fills are %+v and the orders %+v", a.History, a.Orders)
	}
	if got := ts.tradingOf().replay.seen[btc]; got.Time != bars[340].Time {
		t.Errorf("after the jump the last bar seen is at %d, want the cut's at %d", got.Time, bars[340].Time)
	}
}

// A fill is one update of the state, and a step without one writes nothing.
func TestOneUpdatePerReplayFill(t *testing.T) {
	ts, _ := replayTradeShell(t, oneHourly, nil)
	ts.startAt(0, 300)
	waitReplay(t, ts)
	bars := ts.slots[0].chart.Data().Bars
	n := paperWrites(t, ts)
	price := (bars[302].Low + bars[302].Open) / 2
	if bars[301].Low <= price {
		price = min(bars[301].Low, bars[302].Low) - 0.25
	}
	ts.replayPlace(paper.Order{Symbol: btc, Side: paper.Buy, Type: paper.Limit, Price: &price, Qty: 1}, nil)
	if *n != 1 {
		t.Fatalf("placing the order wrote replayPaper %d times", *n)
	}
	steps := 0
	for len(ts.replayAccount().History) == 0 && steps < 40 {
		before := *n
		ts.forward(t)
		ts.w.Frame()
		steps++
		if len(ts.replayAccount().History) == 0 && *n != before {
			t.Fatalf("step %d filled nothing and wrote replayPaper", steps)
		}
	}
	if len(ts.replayAccount().History) != 1 {
		t.Fatalf("the limit at %v didn't fill in %d steps", price, steps)
	}
	if *n != 2 {
		t.Errorf("the order and its fill wrote replayPaper %d times, want 2", *n)
	}
}

// Replay trading never touches the live account: not its orders, not its panel.
func TestTheLiveAccountIsUntouchedDuringReplay(t *testing.T) {
	ts, ft := replayTradeShell(t, oneHourly, nil)
	ctx := context.Background()
	ft.price(btc, 100)
	must(t)(ft.Place(ctx, paper.Order{Symbol: btc, Side: paper.Buy, Type: paper.Limit, Price: fp(50), Qty: 1}))
	ts.settleTrading(t)
	ft.said()
	live := ts.account()
	ts.startAt(0, 300)
	waitReplay(t, ts)
	ts.replayPlace(paper.Order{Symbol: btc, Side: paper.Buy, Type: paper.Market, Qty: 1}, nil)
	for range 3 {
		ts.forward(t)
	}
	ts.replayClose(btc, 0)
	ts.w.Frame()
	if calls := ft.said(); len(calls) != 0 {
		t.Errorf("the live account was asked %q", calls)
	}
	if now := ts.account(); len(now.Orders) != len(live.Orders) || now.Balance != live.Balance || len(now.History) != len(live.History) {
		t.Errorf("the live account went from %+v to %+v", live, now)
	}
	var stored paper.Account
	ts.store.View(func(st *state.State) { json.Unmarshal(st.Paper, &stored) })
	if len(stored.History) != 0 {
		t.Errorf("the state's paper has the fills %+v", stored.History)
	}
	if a := ts.replayAccount(); len(a.History) != 2 {
		t.Errorf("the replay account's fills are %+v", a.History)
	}
}

// The replay account keeps its positions when the replay ends (P); the tab then says that it ended.
func TestReplayAccountOutlivesTheReplay(t *testing.T) {
	ts, _ := replayTradeShell(t, oneHourly, nil)
	ts.startAt(0, 300)
	waitReplay(t, ts)
	ts.openBottom(replayTab)
	ts.replayPlace(paper.Order{Symbol: btc, Side: paper.Buy, Type: paper.Market, Qty: 2}, nil)
	ts.openTicket(btc, paper.Buy, paper.Limit, 0, "")
	ts.w.Frame()
	ts.stopReplay()
	waitForAll(t, ts)
	ts.w.Frame()
	// The replay's ticket goes with it: a ticket left open would trade nothing.
	if tk := &ts.tradingOf().ticket; tk.open {
		t.Errorf("after the replay its ticket is still open, the replay account's %v", tk.replay)
	}
	if a := ts.replayAccount(); a.Positions[btc].Qty != 2 {
		t.Fatalf("after the replay the account's positions are %+v", a.Positions)
	}
	if got := storedReplayPaper(t, ts); got.Positions[btc].Qty != 2 {
		t.Errorf("the store's replayPaper has %+v", got.Positions)
	}
	if ts.bottomOpen() != replayTab || !ts.saw(replayEnded) {
		t.Errorf("the panel shows %q and says the replay ended: %v", ts.bottomOpen(), ts.saw(replayEnded))
	}
	// The live chart has no line of the replay account.
	if lines := ts.orderLines(ts.cur()); len(lines) != 0 {
		t.Errorf("the live chart has %+v", lines)
	}
	// The next replay trades on with it.
	ts.startAt(0, 320)
	waitReplay(t, ts)
	if l := lineByID(t, ts.orderLines(ts.cur()), positionLineID); !strings.HasPrefix(l.Label, "Long 2") {
		t.Errorf("in the next replay the position's line is %+v", l)
	}
}

// A replayPaper that today's browser version wrote reads as it is, and keeps what the app doesn't know.
func TestTodaysReplayPaperReads(t *testing.T) {
	raw, err := os.ReadFile("../../state/testdata/browser-full.json")
	if err != nil {
		t.Fatal(err)
	}
	ft := newTradingFake()
	ts := openTestShellWith(t, string(raw), &memPrefs{}, image.Pt(1280, 800), 1, func(f *fakeData, c *Config) {
		f.tfBars = replayBars()
		c.Trading = ft
	})
	waitForAll(t, ts)
	ts.settleTrading(t)
	a := ts.replayAccount()
	if p := a.Positions[btc]; a.Balance != 98999.5+p.Qty*p.Avg || a.FeePct != 0.05 || len(a.History) != 1 || a.Positions[btc].Avg != 46416.87 {
		t.Fatalf("the browser's replayPaper reads as %+v", a)
	}
	before := storedReplayPaper(t, ts)
	if before.Balance != a.Balance {
		t.Errorf("reading it changed the store: %+v", before)
	}
}
