package shell

import (
	"encoding/json"
	"testing"
	"time"

	"tradecraft/internal/backtest"
	"tradecraft/internal/desktop/chart"
	"tradecraft/internal/desktop/theme"
	"tradecraft/internal/state"
)

// A long trade is an arrow up under its entry's bar labelled with the entry's name and an arrow down over its
// exit's bar with the exit's reason, joined as a pair; a short trade is the other way round. A position open
// at the end has its entry's arrow alone.
func TestEntriesAndExitsAsMarks(t *testing.T) {
	r := &backtest.Result{Trades: []backtest.Trade{
		{Side: "long", EntryTime: 100, ExitTime: 500, EntryPrice: 10, ExitPrice: 12, PnL: 20, PnLPct: 20, EntryReason: "Long", ExitReason: "Exit long"},
		{Side: "short", EntryTime: 700, ExitTime: 900, EntryPrice: 12, ExitPrice: 13, PnL: -8, PnLPct: -8.3, EntryReason: "RsiSE", ExitReason: "Stop loss"},
	}, Open: &backtest.Trade{Side: "long", EntryTime: 1000, ExitTime: 1200, EntryPrice: 11, ExitPrice: 12, PnL: 9, EntryReason: "RsiLE"}}
	got := tradeMarks(r, "Golden cross")
	blue, orange, up, down := theme.Hex("#2962ff"), theme.Hex("#ff6d00"), theme.Hex("#089981"), theme.Hex("#f23645")
	want := []chart.TradeMark{
		{Time: 100, Price: 10, Up: true, Label: "Long", Color: blue, Pair: 1},
		{Time: 500, Price: 12, Up: false, Label: "Exit long", Color: up, Pair: 1},
		{Time: 700, Price: 12, Up: false, Label: "RsiSE", Color: orange, Pair: 2},
		{Time: 900, Price: 13, Up: true, Label: "Stop loss", Color: down, Pair: 2},
		{Time: 1000, Price: 11, Up: true, Label: "RsiLE", Color: blue}, // open at the end: its entry alone
	}
	if len(got) != len(want) {
		t.Fatalf("%d marks, want %d: %+v", len(got), len(want), got)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Errorf("mark %d is %+v, want %+v", i, got[i], want[i])
		}
	}
	if tradeMarks(nil, "x") != nil || len(tradeMarks(&backtest.Result{}, "x")) != 0 {
		t.Error("a report without trades has marks")
	}
}

// The chart has the marks of its strategy's report under the study's id; a hidden strategy, and one whose
// Style turns them off, draws none, and the report stays.
func TestAHiddenStrategyDrawsNoMarks(t *testing.T) {
	ts := strategyShell(t, strategyPane("EMA cross (9/21)", exampleJSON(t, "EMA cross (9/21)")), withBars(wavyBars(400, testStart.Add(-30*time.Minute))))
	owner := "strategy:EMA cross (9/21)"
	run := ts.slot.strat.run
	if n := len(ts.chart.TradeMarks(owner)); n == 0 || n != marksOf(run.Result) {
		t.Fatalf("the chart has %d marks for %d trades", n, len(run.Result.Trades))
	}
	ts.toggleIndicator("s1")
	waitForStudies(t, ts)
	waitForStrategy(t, ts)
	if n := len(ts.chart.TradeMarks(owner)); n != 0 {
		t.Errorf("hidden, the strategy has %d marks on the chart", n)
	}
	if ts.slot.strat.run == nil || len(ts.slot.strat.run.Result.Trades) != len(run.Result.Trades) {
		t.Error("hiding the strategy took its report away")
	}
	ts.toggleIndicator("s1")
	waitForStudies(t, ts)
	waitForStrategy(t, ts)
	if n := len(ts.chart.TradeMarks(owner)); n != marksOf(run.Result) {
		t.Errorf("shown again, the strategy has %d marks", n)
	}
	// Its Style's switch: the same rules with marks off.
	ts.changeIndicators(func(inds []state.Indicator) []state.Indicator {
		p := exampleJSON(t, "EMA cross (9/21)")
		inds[0].Params = json.RawMessage(p[:len(p)-1] + `,"marks":false}`)
		return inds
	})
	waitForStudies(t, ts)
	waitForStrategy(t, ts)
	if n := len(ts.chart.TradeMarks(owner)); n != 0 {
		t.Errorf("with its marks turned off the strategy has %d on the chart", n)
	}
	if got := ts.slot.strat.run; got == nil || got.Err != nil || asJSON(t, got.Result.Stats) != asJSON(t, run.Result.Stats) {
		t.Error("turning the marks off changed the report's numbers")
	}
}

// Another strategy in the first one's place takes its marks with it; removing the strategy leaves none.
func TestReplacingAStrategyReplacesItsMarks(t *testing.T) {
	ts := strategyShell(t, strategyPane("EMA cross (9/21)", exampleJSON(t, "EMA cross (9/21)")), withBars(wavyBars(400, testStart.Add(-30*time.Minute))))
	if len(ts.chart.TradeMarks("strategy:EMA cross (9/21)")) == 0 {
		t.Fatal("the first strategy has no marks")
	}
	ts.addStrategy("RSI mean reversion (30/55)", backtest.Example("RSI mean reversion (30/55)"))
	waitForStudies(t, ts)
	waitForStrategy(t, ts)
	if n := len(ts.chart.TradeMarks("strategy:EMA cross (9/21)")); n != 0 {
		t.Errorf("the replaced strategy still has %d marks", n)
	}
	run := ts.slot.strat.run
	if run == nil || run.Name != "RSI mean reversion (30/55)" || len(ts.chart.TradeMarks("strategy:RSI mean reversion (30/55)")) != marksOf(run.Result) || len(run.Result.Trades) == 0 {
		t.Fatalf("the new strategy's report is %+v", run)
	}
	ts.removeIndicator(*strategyStudies(ts)[0].UID)
	waitForStudies(t, ts)
	ts.w.Frame()
	if n := len(ts.chart.TradeMarks("strategy:RSI mean reversion (30/55)")); n != 0 || ts.slot.strat.run != nil {
		t.Errorf("removed, the strategy has %d marks and its report is %v", n, ts.slot.strat.run)
	}
}

// Another symbol on the chart: the first symbol's report and its marks go at once, before the new bars'
// run has ended, so no trade of one symbol is drawn on another's bars.
func TestAnotherSymbolDropsTheReportAtOnce(t *testing.T) {
	quiet(t)
	one, two := wavyBars(400, testStart.Add(-30*time.Minute)), wavyBars(350, testStart.Add(-30*time.Minute))
	ts := strategyShell(t, strategyPane("EMA cross (9/21)", exampleJSON(t, "EMA cross (9/21)")), withBars(one))
	owner := "strategy:EMA cross (9/21)"
	if len(ts.chart.TradeMarks(owner)) == 0 {
		t.Fatal("the strategy has no marks")
	}
	gate := make(chan struct{})
	strategyGate = gate
	t.Cleanup(func() { strategyGate = nil })
	ts.data.setBars(two)
	ts.setSymbol("B:TWO")
	waitForAll(t, ts)
	ts.w.Frame()
	ts.w.Frame()
	if d := ts.chart.Data(); d.Symbol != "B:TWO" || len(d.Bars) != 350 {
		t.Fatalf("the chart shows %s with %d bars", d.Symbol, len(d.Bars))
	}
	if ts.slot.strat.run != nil || len(ts.chart.TradeMarks(owner)) != 0 {
		t.Errorf("on the new symbol, before its run ended, the report is %v and the chart has %d marks", ts.slot.strat.run, len(ts.chart.TradeMarks(owner)))
	}
	close(gate)
	strategyGate = nil
	waitForStrategy(t, ts)
	if run := ts.slot.strat.run; run == nil || run.Symbol != "B:TWO" || len(run.Bars) != 350 || len(ts.chart.TradeMarks(owner)) != marksOf(run.Result) {
		t.Errorf("the new symbol's report is %+v", run)
	}
}

// marksOf is how many marks a report has on the chart: two for each trade and one for an open one.
func marksOf(r *backtest.Result) int {
	n := 2 * len(r.Trades)
	if r.Open != nil {
		n++
	}
	return n
}
