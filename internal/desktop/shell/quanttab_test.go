package shell

import (
	"context"
	"encoding/json"
	"strings"
	"testing"
	"time"

	"tradecraft/internal/backtest"
	"tradecraft/internal/quant"
	"tradecraft/internal/state"
)

// waitForQuant lays out frames until the quant checks of the active chart have ended.
func waitForQuant(t *testing.T, ts *testShell) {
	t.Helper()
	deadline := time.Now().Add(60 * time.Second)
	for ts.slot.strat.quant.runs.Busy() {
		ts.w.Frame()
		if time.Now().After(deadline) {
			t.Fatal("the quant checks didn't end")
		}
		time.Sleep(2 * time.Millisecond)
	}
	ts.w.Frame()
}

// The Quant checks tab is ours, after TradingView's: its button runs the checks on the report's bars and
// rules, and shows the gates, the walk-forward and the Monte Carlo as today's browser version does. The
// numbers are quant.QuantChecks', which POST /api/backtest answers with quantChecks.
func TestTheQuantChecksTab(t *testing.T) {
	ts := testerShell(t, nil)
	press(t, ts.w, "Quant checks")
	ts.w.Frame()
	if _, ok := ts.w.FindButton("Run quant checks"); !ok {
		t.Fatal("the tab has no button to run the checks")
	}
	if ts.slot.strat.quant.runs.Busy() || ts.slot.strat.quant.res != nil {
		t.Fatal("the checks ran before they were asked for")
	}
	press(t, ts.w, "Run quant checks")
	waitForQuant(t, ts)
	run := ts.testerRun()
	got := ts.slot.strat.quant.res
	if got == nil || ts.slot.strat.quant.err != nil {
		t.Fatalf("the checks ended with %v", ts.slot.strat.quant.err)
	}
	want, err := quant.QuantChecks(run.Bars, backtest.Example("EMA cross (9/21)"), quant.Options{Symbol: "BINANCE:BTCUSDT", Tf: "1h"})
	if err != nil {
		t.Fatal(err)
	}
	a, _ := json.Marshal(got)
	b, _ := json.Marshal(want)
	if string(a) != string(b) || len(want.Gates) == 0 || want.WalkForward == nil || want.MonteCarlo == nil {
		t.Errorf("the tab's checks are\n%s\nwant\n%s", a, b)
	}
	lines := quantLines(got)
	var all strings.Builder
	for _, l := range lines {
		all.WriteString(strings.Join(l.cells, "|") + "\n")
	}
	text := all.String()
	for _, wantText := range []string{"Passed " + itoaQ(want.Passed) + " of " + itoaQ(len(want.Gates)) + " checks", "Walk-forward", "Monte Carlo", "Nearby settings",
		want.Gates[0].Label + "|" + want.Gates[0].Value + "|", "Reshuffling these " + itoaQ(want.Base.Trades) + " trades 2,000 times", "Probabilistic Sharpe"} {
		if !strings.Contains(text, wantText) {
			t.Errorf("the tab doesn't say %q in\n%s", wantText, text)
		}
	}
	if _, ok := ts.w.Find("Passed " + itoaQ(want.Passed) + " of " + itoaQ(len(want.Gates)) + " checks"); !ok {
		t.Error("the verdict isn't on screen")
	}
	if _, ok := ts.w.FindButton("Run again"); !ok {
		t.Error("after a run the button doesn't offer another")
	}
}

func itoaQ(n int) string { return backtest.NumString(float64(n)) }

// The checks run on a goroutine: frames go on while they are held, the tab says that it is checking, and
// a new run of the strategy drops them.
func TestQuantChecksNeverBlockAFrame(t *testing.T) {
	gate := make(chan struct{})
	quantGate = gate
	t.Cleanup(func() { quantGate = nil })
	ts := testerShell(t, nil)
	press(t, ts.w, "Quant checks")
	ts.w.Frame()
	press(t, ts.w, "Run quant checks")
	for range 5 {
		ts.w.Frame()
	}
	q := &ts.slot.strat.quant
	if !q.runs.Busy() || q.res != nil {
		t.Fatal("the checks aren't under way")
	}
	if _, ok := ts.w.FindButton("Checking…"); !ok {
		t.Error("the tab doesn't say that it is checking")
	}
	// Other rules: the report is run again, and the checks of the old one are dropped.
	ts.changeIndicators(func(inds []state.Indicator) []state.Indicator {
		inds[0].Params = json.RawMessage(exampleJSON(t, "RSI mean reversion (30/55)"))
		return inds
	})
	waitForStudies(t, ts)
	waitForStrategy(t, ts)
	ts.w.Frame()
	if q.runs.Busy() || q.res != nil {
		t.Error("the old report's checks are still under way, or landed")
	}
	close(gate)
	for range 5 {
		ts.w.Frame()
		time.Sleep(time.Millisecond)
	}
	if q.res != nil {
		t.Error("checks of a report that is gone landed")
	}
	if _, ok := ts.w.FindButton("Run quant checks"); !ok {
		t.Error("the new report doesn't offer its checks")
	}
	_ = context.Background
}
