package shell

import (
	"context"
	"encoding/json"
	"image"
	"testing"
	"time"

	"tradecraft/internal/series"
)

// Older bars when the chart is scrolled back to its first one, and the whole history for a strategy on a
// daily chart (hist_more.go).

// histData has the data serve the last limit bars of all, saying so when that is all of them.
func histData(all []series.Candle) func(*fakeData, *Config) {
	return func(f *fakeData, _ *Config) {
		f.answer = func(_ context.Context, _, _ string, limit int) ([]series.Candle, bool, error) {
			return all[len(all)-min(limit, len(all)):], limit >= len(all), nil
		}
	}
}

// scrollToFirst drags the chart right, a drag at a time, until its first bar is in view or a drag made it
// load.
func (ts *testShell) scrollToFirst(t *testing.T) {
	t.Helper()
	asked := len(ts.data.calls())
	for range 40 {
		ts.w.Drag(150, 300, 1050, 300, 6)
		ts.w.Frame()
		if len(ts.data.calls()) > asked || ts.loadComing() || ts.chart.SeesFirstBar() {
			ts.w.Frame()
			return
		}
	}
	t.Fatal("dragging didn't bring the first bar into view")
}

func TestScrollingBackLoadsOlderBars(t *testing.T) {
	all := stepBars(5000, 24*time.Hour, day0)
	quiet(t)
	ts := openTestShellWith(t, `{"panes":[{"tf":"1D"}],"settings":{"bars":500,"utc":true}}`, &memPrefs{}, image.Pt(1280, 800), 1, histData(all))
	waitForLoad(t, ts.Shell, ts.w, ts.data)
	if n := len(ts.chart.Data().Bars); n != 500 {
		t.Fatalf("the chart has %d bars, want the 500 of the settings", n)
	}
	// A frame without a move of the user's asks for nothing.
	ts.w.Frame()
	if calls := ts.data.calls(); len(calls) != 1 {
		t.Fatalf("the loads were %+v before any scroll", calls)
	}
	ts.scrollToFirst(t)
	if ts.loadComing() {
		waitForLoad(t, ts.Shell, ts.w, ts.data)
	}
	ts.w.Frame()
	calls := ts.data.calls()
	if len(calls) != 2 || calls[1].Tf != "1D" || calls[1].Limit != 2500 {
		t.Fatalf("the loads were %+v, want a second one of 2,500 bars", calls)
	}
	if n := len(ts.chart.Data().Bars); n != 2500 {
		t.Fatalf("after the scroll the chart has %d bars", n)
	}
	// The older bars came in on the left of the view, which stayed where it was: at the bar that was the
	// first, now 2,000 bars in, or a drag's 150 bars before it.
	if got, _, _ := ts.chart.VisibleTimes(); got < all[4500-200].Time || got > all[4500].Time || ts.chart.SeesFirstBar() {
		t.Errorf("the view's first bar is %s, want at most a drag before %s", time.Unix(got, 0).UTC(), time.Unix(all[4500].Time, 0).UTC())
	}
	// Again to the first bar: 5,000, which is all there is. Then nothing more is asked.
	ts.scrollToFirst(t)
	if ts.loadComing() {
		waitForLoad(t, ts.Shell, ts.w, ts.data)
	}
	ts.w.Frame()
	if calls := ts.data.calls(); len(calls) != 3 || calls[2].Limit != 5000 {
		t.Fatalf("the loads were %+v, want a third one of 5,000 bars", calls)
	}
	ts.scrollToFirst(t)
	ts.w.Frame()
	if calls := ts.data.calls(); len(calls) != 3 {
		t.Fatalf("with all of the bars a scroll asked again: %+v", calls)
	}
}

// tradingview.com's Strategy Tester runs on the whole chart (measurements 49.3, AAPL 1D from 12 Dec 1980):
// a strategy on a daily chart loads all of its history first, once.
func TestAStrategyOnADailyChartRunsOnTheWholeHistory(t *testing.T) {
	quiet(t)
	all := wavyBars(6000, testStart.Add(-30*time.Minute))
	for i := range all {
		all[i].Time = day0.AddDate(0, 0, i-len(all)+1).Unix()
	}
	id, _ := json.Marshal(strategyPrefix + "EMA cross (9/21)")
	pane := `{"panes":[{"symbol":"US:AAPL","tf":"1D","indicators":[{"uid":"s1","id":` + string(id) + `,"params":` +
		exampleJSON(t, "EMA cross (9/21)") + `}]}],"settings":{"volume":false,"bars":3000,"utc":true}}`
	ts := strategyShell(t, pane, histData(all))
	run := ts.slot.strat.run
	if run == nil || len(run.Bars) != 6000 {
		t.Fatalf("the run is on %v bars, want all 6,000", run)
	}
	calls := ts.data.calls()
	if len(calls) != 2 || calls[0].Limit != 3000 || calls[1].Limit != series.MaxBars {
		t.Fatalf("the loads were %+v, want 3,000 bars, then the whole history", calls)
	}
	if ts.slot.strat.starts != 1 {
		t.Errorf("%d runs, want one on the whole history", ts.slot.strat.starts)
	}
}
