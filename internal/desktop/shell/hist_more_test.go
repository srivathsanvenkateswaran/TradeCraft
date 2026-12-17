package shell

import (
	"context"
	"encoding/json"
	"image"
	"sync/atomic"
	"testing"
	"time"

	"tradecraft/internal/market"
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

// ADJ works its ratios out from as many days as a chart can have: a daily chart of a stock with more than
// 15,000 days (KO's and IBM's go back to 1962) has its oldest bars adjusted for a dividend paid before the
// last 15,000 days, as on tradingview.com.
func TestADJCoversADailyChartsWholeHistory(t *testing.T) {
	bars := dayBars(20000, 100)
	d := &stockData{
		bars: map[string][]series.Candle{"* 1D": bars},
		divs: map[string][]market.ChartEvent{"US:OLD": {{Kind: market.DividendEvent, Time: bars[1000].Time + 14*3600 + 1800, Value: 2}}},
	}
	ts := stockShell(t, `{"settings":{"adjust":true,"bars":20000},"panes":[{"symbol":"US:OLD","tf":"1D"}]}`, d, false)
	got := ts.chart.Data().Bars
	if len(got) != 20000 {
		t.Fatalf("the chart has %d bars, want 20,000", len(got))
	}
	for _, i := range []int{0, 999} {
		if !samePrice(got[i].Close, 98) {
			t.Errorf("bar %d, before the ex-date, closes at %v; want 98, adjusted", i, got[i].Close)
		}
	}
	if !samePrice(got[1000].Close, 100) || !samePrice(got[19999].Close, 100) {
		t.Errorf("bars from the ex-date on close at %v and %v, want 100 as they traded", got[1000].Close, got[19999].Close)
	}
}

// Bars within the day keep to what a load brings: a scroll back to the first bar loads nothing more.
func TestScrollingBackWithinTheDayLoadsNothing(t *testing.T) {
	all := stepBars(5000, time.Hour, day0)
	quiet(t)
	ts := openTestShellWith(t, `{"panes":[{"tf":"1h"}],"settings":{"bars":500,"utc":true}}`, &memPrefs{}, image.Pt(1280, 800), 1, histData(all))
	waitForLoad(t, ts.Shell, ts.w, ts.data)
	for range 40 {
		ts.w.Drag(150, 300, 1050, 300, 6)
		ts.w.Frame()
		if ts.chart.SeesFirstBar() {
			break
		}
	}
	if !ts.chart.SeesFirstBar() {
		t.Fatal("dragging didn't bring the first bar into view")
	}
	ts.w.Frame()
	if calls := ts.data.calls(); len(calls) != 1 {
		t.Fatalf("the loads were %+v, want the first only", calls)
	}
}

// A load whose source had older bars it couldn't give then (Yahoo's days before Nasdaq's ten years while
// Yahoo failed) isn't all the history: the strategy runs on what came and its report says so, and a minute on
// the whole history is asked for again.
func TestAShortHistoryIsAskedAgain(t *testing.T) {
	quiet(t)
	all := wavyBars(6000, testStart.Add(-30*time.Minute))
	for i := range all {
		all[i].Time = day0.AddDate(0, 0, i-len(all)+1).Unix()
	}
	var now atomic.Int64 // the window's clock, in nanoseconds
	now.Store(testStart.UnixNano())
	id, _ := json.Marshal(strategyPrefix + "EMA cross (9/21)")
	pane := `{"panes":[{"symbol":"US:AAPL","tf":"1D","indicators":[{"uid":"s1","id":` + string(id) + `,"params":` +
		exampleJSON(t, "EMA cross (9/21)") + `}]}],"settings":{"volume":false,"bars":3000,"utc":true}}`
	ts := strategyShell(t, pane, func(f *fakeData, cfg *Config) {
		cfg.Now = func() time.Time { return time.Unix(0, now.Load()) }
		f.short = true
		f.answer = func(_ context.Context, _, _ string, limit int) ([]series.Candle, bool, error) {
			f.mu.Lock()
			short := f.short
			f.mu.Unlock()
			if short {
				return all[len(all)-2512:], false, nil // Nasdaq's ten years alone
			}
			return all[len(all)-min(limit, len(all)):], limit >= len(all), nil
		}
	})
	run := ts.slot.strat.run
	if run == nil || len(run.Bars) != 2512 || run.Note != histShortNote {
		t.Fatalf("the run is %+v, want one on the 2,512 bars that came, with the note", run)
	}
	if calls := ts.data.calls(); len(calls) != 1 || ts.loadedAll {
		t.Fatalf("the loads were %+v and loadedAll %v, want one load that isn't all", calls, ts.loadedAll)
	}
	// A range tab marked meanwhile stays marked through the retry, whose load only adds older bars.
	tab := &rangeTab{Label: "1Y", From: func(now time.Time) time.Time { return now.AddDate(-1, 0, 0) }}
	ts.ranges.active, ts.ranges.settle = tab, true // marked as a click marks it: the view it shows is noted at the next layout
	// Yahoo is back; within the minute nothing is asked, after it the whole history.
	ts.data.mu.Lock()
	ts.data.short = false
	ts.data.mu.Unlock()
	now.Add(int64(30 * time.Second))
	waitForStrategy(t, ts)
	if calls := ts.data.calls(); len(calls) != 1 {
		t.Fatalf("within the minute the loads were %+v", calls)
	}
	now.Add(int64(31 * time.Second))
	waitForStrategy(t, ts)
	calls := ts.data.calls()
	if len(calls) != 2 || calls[1].Limit != series.MaxBars {
		t.Fatalf("after the minute the loads were %+v, want the whole history", calls)
	}
	if run := ts.slot.strat.run; run == nil || len(run.Bars) != 6000 || run.Note != "" {
		t.Fatalf("the run is on %d bars with note %q, want all 6,000 and none", len(run.Bars), run.Note)
	}
	if ts.ranges.active != tab {
		t.Error("the retry's load unmarked the range tab")
	}
}

// ADJ's ratios worked out from days short of older ones that didn't load (series.Chart.Short) make the chart
// short too, are kept a minute at most, and the chart's retry works them out again: a 3,000-bar daily chart
// whose 50,000 days for the ratios came short (Nasdaq's ten years) has its bars before them adjusted once the
// older days come. The pages and loads within the minute don't ask for the days again.
func TestADJFromShortDaysIsAskedAgain(t *testing.T) {
	bars := dayBars(20000, 100)
	ex := len(bars) - 2800 // inside the chart's 3,000 bars, before Nasdaq's 2,512
	d := &stockData{
		bars: map[string][]series.Candle{"* 1D": bars},
		divs: map[string][]market.ChartEvent{"US:OLD": {{Kind: market.DividendEvent, Time: bars[ex].Time + 14*3600 + 1800, Value: 2}}},
	}
	var short atomic.Bool
	short.Store(true)
	var now atomic.Int64
	now.Store(testStart.UnixNano())
	quiet(t)
	ts := openTestShellWith(t, `{"settings":{"adjust":true,"bars":3000},"panes":[{"symbol":"US:OLD","tf":"1D"}]}`, &memPrefs{}, image.Pt(1280, 800), 1,
		func(f *fakeData, cfg *Config) {
			cfg.Now = func() time.Time { return time.Unix(0, now.Load()) }
			f.answer = func(ctx context.Context, symbol, tf string, limit int) ([]series.Candle, bool, error) {
				if short.Load() && limit > 3000 {
					limit = 2512 // the days for the ratios: Nasdaq's ten years alone
				}
				return d.candles(ctx, symbol, tf, limit)
			}
			f.shortIf = func(limit int) bool { return short.Load() && limit > 3000 }
			f.older = d.before
			cfg.Market = d
		})
	waitCompares(t, ts)
	daysAsked := func() (n int) {
		d.mu.Lock()
		defer d.mu.Unlock()
		for _, a := range d.asks {
			if a.Limit == adjDailyBars {
				n++
			}
		}
		return n
	}
	got := ts.chart.Data().Bars
	if len(got) != 3000 || !ts.histShort {
		t.Fatalf("the chart has %d bars, short %v; want 3,000, short: its ratios came from short days", len(got), ts.histShort)
	}
	first := len(bars) - 3000
	if !samePrice(got[0].Close, 100) {
		t.Fatalf("with short ratios the first bar closes at %v, as traded", got[0].Close)
	}
	// A page within the minute takes the ratios worked out, without asking for the days again.
	asked := daysAsked()
	if _, err := ts.bars().CandlesBefore(context.Background(), "US:OLD", "1D", bars[first].Time, 50); err != nil {
		t.Fatal(err)
	}
	if daysAsked() != asked {
		t.Fatalf("a page within the minute asked for the days %d times more", daysAsked()-asked)
	}
	// The older days come; after the minute the chart is loaded again, and its bars before the ex-date are
	// adjusted.
	short.Store(false)
	now.Add(int64(61 * time.Second))
	for range 3 {
		ts.w.Frame()
		if ts.loadComing() {
			waitForLoad(t, ts.Shell, ts.w, ts.data)
		}
	}
	ts.w.Frame()
	got = ts.chart.Data().Bars
	if ts.histShort || len(got) != 3000 {
		t.Fatalf("after the retry: short %v, %d bars", ts.histShort, len(got))
	}
	if !samePrice(got[0].Close, 98) || !samePrice(got[ex-first].Close, 100) {
		t.Errorf("after the retry the first bar closes at %v and the ex-date's at %v, want 98 and 100", got[0].Close, got[ex-first].Close)
	}
}

// A new symbol or interval starts the short loads' waits anew, and All isn't left marked by a load that adds
// older bars, whose view no longer has all of them.
func TestHistWaitsAreTheChartsOwn(t *testing.T) {
	quiet(t)
	ts := openTestShellWith(t, `{"panes":[{"tf":"1D"}],"settings":{"bars":500,"utc":true}}`, &memPrefs{}, image.Pt(1280, 800), 1, histData(stepBars(5000, 24*time.Hour, day0)))
	waitForLoad(t, ts.Shell, ts.w, ts.data)
	ts.histLoaded(true, false)
	ts.histLoaded(true, false)
	if ts.histTries != 2 {
		t.Fatalf("%d tries, want 2", ts.histTries)
	}
	ts.Shell.asked.symbol = "US:OTHER"
	ts.histLoaded(true, false)
	if ts.histTries != 1 || ts.histRetry != ts.cfg.Now().Add(histRetryAfter) {
		t.Errorf("another symbol's first short load: %d tries, retry at %v", ts.histTries, ts.histRetry)
	}
	ts.Shell.asked.symbol = ts.shown.Symbol
	for _, tab := range rangeTabs {
		ts.ranges.active, ts.ranges.settle = &tab, true
		ts.histDeeper(1000)
		waitForLoad(t, ts.Shell, ts.w, ts.data)
		ts.w.Frame()
		marked := ts.ranges.active != nil
		if all := tab.Label == "All"; marked == all {
			t.Errorf("%s: marked %v after a load of older bars", tab.Label, marked)
		}
	}
}

// A source that stays short is asked again after a minute, then two, four and so on up to an hour, not every
// minute; a load that isn't short starts the waits again.
func TestAShortHistoryBacksOff(t *testing.T) {
	want := []time.Duration{time.Minute, 2 * time.Minute, 4 * time.Minute, 8 * time.Minute, 16 * time.Minute, 32 * time.Minute, time.Hour, time.Hour}
	for i, w := range want {
		if got := histRetryWait(i); got != w {
			t.Errorf("wait after short load %d: %v, want %v", i+1, got, w)
		}
	}
	quiet(t)
	all := wavyBars(6000, testStart.Add(-30*time.Minute))
	for i := range all {
		all[i].Time = day0.AddDate(0, 0, i-len(all)+1).Unix()
	}
	var now atomic.Int64
	now.Store(testStart.UnixNano())
	id, _ := json.Marshal(strategyPrefix + "EMA cross (9/21)")
	pane := `{"panes":[{"symbol":"US:AAPL","tf":"1D","indicators":[{"uid":"s1","id":` + string(id) + `,"params":` +
		exampleJSON(t, "EMA cross (9/21)") + `}]}],"settings":{"volume":false,"bars":3000,"utc":true}}`
	ts := strategyShell(t, pane, func(f *fakeData, cfg *Config) {
		cfg.Now = func() time.Time { return time.Unix(0, now.Load()) }
		f.short = true
		f.answer = func(_ context.Context, _, _ string, limit int) ([]series.Candle, bool, error) {
			return all[len(all)-2512:], false, nil
		}
	})
	loadsAt := func(after time.Duration) int {
		now.Add(int64(after))
		waitForStrategy(t, ts)
		return len(ts.data.calls())
	}
	// Loads at 1, then 1+2, then 1+2+4 minutes; none between.
	if n := loadsAt(61 * time.Second); n != 2 {
		t.Fatalf("after a minute %d loads, want 2", n)
	}
	if n := loadsAt(61 * time.Second); n != 2 {
		t.Fatalf("a minute after the second short load %d loads, want still 2", n)
	}
	if n := loadsAt(60 * time.Second); n != 3 {
		t.Fatalf("two minutes after the second short load %d loads, want 3", n)
	}
	if n := loadsAt(3 * time.Minute); n != 3 {
		t.Fatalf("three minutes after the third %d loads, want still 3", n)
	}
	if run := ts.slot.strat.run; run == nil || run.Note != histShortNote {
		t.Fatalf("the run's note is %q, want the short history's", run.Note)
	}
}

// Older bars the source doesn't join (series.Chart.Limited) aren't asked for again, and the report says the
// run had less history.
func TestALimitedHistoryIsNotAskedAgain(t *testing.T) {
	quiet(t)
	all := wavyBars(2512, testStart.Add(-30*time.Minute))
	for i := range all {
		all[i].Time = day0.AddDate(0, 0, i-len(all)+1).Unix()
	}
	id, _ := json.Marshal(strategyPrefix + "EMA cross (9/21)")
	pane := `{"panes":[{"symbol":"US:AAPL","tf":"1D","indicators":[{"uid":"s1","id":` + string(id) + `,"params":` +
		exampleJSON(t, "EMA cross (9/21)") + `}]}],"settings":{"volume":false,"bars":3000,"utc":true}}`
	ts := strategyShell(t, pane, func(f *fakeData, cfg *Config) {
		f.answer = func(_ context.Context, _, _ string, limit int) ([]series.Candle, bool, error) { return all, false, nil }
		f.limited = true
	})
	if calls := ts.data.calls(); len(calls) != 1 || !ts.loadedAll {
		t.Fatalf("the loads were %+v, loadedAll %v; want one load that is all there is", calls, ts.loadedAll)
	}
	if run := ts.slot.strat.run; run == nil || len(run.Bars) != 2512 || run.Note != histShortNote {
		t.Fatalf("the run is %+v, want one on the 2,512 bars with the note", run)
	}
}
