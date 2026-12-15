package shell

import (
	"context"
	"errors"
	"image"
	"slices"
	"strings"
	"testing"
	"time"

	"tradecraft/internal/desktop/chart"
	"tradecraft/internal/series"
)

// bySymbol is fakeData.answer for a test whose symbols have their own bars: any symbol that m hasn't has
// openBars, and one in failing fails. The source never says that it has no older bars: CandlesBefore does.
func bySymbol(m map[string][]series.Candle, failing ...string) func(context.Context, string, string, int) ([]series.Candle, bool, error) {
	return func(_ context.Context, sym, _ string, limit int) ([]series.Candle, bool, error) {
		if slices.Contains(failing, sym) {
			return nil, false, errors.New("no such symbol " + sym)
		}
		bars, ok := m[sym]
		if !ok {
			bars = openBars
		}
		return slices.Clone(bars[len(bars)-min(limit, len(bars)):]), false, nil
	}
}

// compareShell is a shell on stateJSON whose symbols have the bars of m, with its compares loaded. setup, when
// it isn't nil, changes the data before the first load; the older bars it serves are m's unless it sets them.
func compareShell(t *testing.T, stateJSON string, m map[string][]series.Candle, setup func(f *fakeData), failing ...string) *testShell {
	t.Helper()
	quiet(t)
	ts := openTestShellWith(t, stateJSON, &memPrefs{}, image.Pt(1280, 800), 1, func(f *fakeData, _ *Config) {
		f.answer = bySymbol(m, failing...)
		f.history = map[string][]series.Candle{}
		for sym, bars := range m {
			f.history[sym] = bars
		}
		if setup != nil {
			setup(f)
		}
	})
	waitCompares(t, ts)
	return ts
}

// waitCompares lays out frames until no chart or compare load is waiting, running or untaken, and no page of
// older bars is on its way.
func waitCompares(t *testing.T, ts *testShell) {
	t.Helper()
	deadline := time.After(5 * time.Second)
	for {
		ts.w.Frame()
		busy := false
		for _, sl := range ts.slots {
			busy = busy || sl.loads.Busy() || ts.queue.waits(sl) || ts.queue.waitsCompare(sl) || sl.chart.Data() == nil || sl.compare.busy()
		}
		if !busy {
			ts.w.Frame()
			return
		}
		select {
		case <-ts.data.woke:
		case <-time.After(10 * time.Millisecond):
		case <-deadline:
			t.Fatal("the compares didn't load")
		}
	}
}

const oneCompare = `{"panes":[{"symbol":"X:A","tf":"1h","compare":["X:B"]}]}`

func compareOf(t *testing.T, ts *testShell, sym string) chart.CompareSeries {
	t.Helper()
	for _, c := range ts.chart.Compares() {
		if c.Symbol == sym {
			return c
		}
	}
	t.Fatalf("the chart has no compare %s", sym)
	return chart.CompareSeries{}
}

func TestACompareLoadsOnTheChartsInterval(t *testing.T) {
	ts := compareShell(t, `{"panes":[{"symbol":"X:A","tf":"4h","compare":["X:B"]}]}`, nil, nil)
	var got *candleCall
	for _, c := range ts.data.calls() {
		if c.Symbol == "X:B" {
			got = &c
		}
	}
	if got == nil || got.Tf != "4h" || got.Limit != ts.askedBars {
		t.Errorf("the compare asked for %+v, the chart for %d bars", got, ts.askedBars)
	}
	if c := compareOf(t, ts, "X:B"); len(c.Bars) != len(openBars) || c.Err != "" {
		t.Errorf("%d bars, error %q", len(c.Bars), c.Err)
	}
}

// A compare with fewer bars than the chart is paged back until it reaches the chart's first bar, and then
// asks for no more.
func TestFewerBarsArePagedBack(t *testing.T) {
	ts := compareShell(t, oneCompare, map[string][]series.Candle{"X:B": openBars[300:]}, func(f *fakeData) {
		f.history["X:B"] = openBars
	})
	c := compareOf(t, ts, "X:B")
	if len(c.Bars) != len(openBars) || c.Bars[0].Time != openBars[0].Time {
		t.Fatalf("the compare has %d bars from %d, the chart's first is %d", len(c.Bars), c.Bars[0].Time, openBars[0].Time)
	}
	n := len(ts.data.beforeCalls())
	if n == 0 {
		t.Error("it wasn't paged")
	}
	for range 10 {
		ts.w.Frame()
		time.Sleep(2 * time.Millisecond)
	}
	if got := len(ts.data.beforeCalls()); got != n {
		t.Errorf("%d more requests for older bars after it had reached the first", got-n)
	}
}

// A source that has nothing older stops the paging: the compare stays short and isn't asked again.
func TestAComparePagingStopsWhenTheSourceHasNoMore(t *testing.T) {
	ts := compareShell(t, oneCompare, map[string][]series.Candle{"X:B": openBars[300:]}, func(f *fakeData) {
		f.history = map[string][]series.Candle{} // ErrNoHistory
	})
	for range 20 {
		ts.w.Frame()
		time.Sleep(2 * time.Millisecond)
	}
	if n := len(ts.data.beforeCalls()); n != 1 {
		t.Errorf("%d requests for older bars of a source that has none", n)
	}
	if c := compareOf(t, ts, "X:B"); len(c.Bars) != len(openBars)-300 {
		t.Errorf("%d bars", len(c.Bars))
	}
}

// A stock has no bars at night and at the weekend: what the chart gets is its own bars, with gaps, and
// nothing made up between them.
func TestAStockOnACryptoChartHasGaps(t *testing.T) {
	var stock []series.Candle
	for _, b := range openBars {
		if h := time.Unix(b.Time, 0).UTC().Hour(); h >= 14 && h < 21 {
			stock = append(stock, b)
		}
	}
	ts := compareShell(t, oneCompare, map[string][]series.Candle{"X:B": stock}, nil)
	c := compareOf(t, ts, "X:B")
	if len(c.Bars) != len(stock) {
		t.Errorf("the chart has %d bars of the stock's %d", len(c.Bars), len(stock))
	}
	for _, b := range c.Bars {
		if h := time.Unix(b.Time, 0).UTC().Hour(); h < 14 || h >= 21 {
			t.Fatalf("a bar at %v that the stock never had", time.Unix(b.Time, 0).UTC())
		}
	}
}

func (ts *testShell) feedOf(sym string) *fakeFeed {
	feeds := ts.data.liveFeeds()
	for i := len(feeds) - 1; i >= 0; i-- {
		if feeds[i].symbol == sym {
			return feeds[i]
		}
	}
	return nil
}

func TestACompareFollowsLivePrices(t *testing.T) {
	ts := compareShell(t, oneCompare, nil, nil)
	f := ts.feedOf("X:B")
	if f == nil || f.tf != "1h" || f.provider != "Test" {
		t.Fatalf("the compare's feed is %+v", f)
	}
	last := compareOf(t, ts, "X:B").Bars
	b := moved(last[len(last)-1], 150)
	f.tick(b)
	ts.w.Frame()
	got := compareOf(t, ts, "X:B").Bars
	if len(got) != len(last) || got[len(got)-1].Close != 150 {
		t.Errorf("the last bar closes at %v with %d bars", got[len(got)-1].Close, len(got))
	}
	// A bar of the next hour is a new bar.
	next := b
	next.Time += 3600
	next.Close = 151
	f.tick(next)
	ts.w.Frame()
	got = compareOf(t, ts, "X:B").Bars
	if len(got) != len(last)+1 || got[len(got)-1].Close != 151 {
		t.Errorf("%d bars after a new hour's, the last closing at %v", len(got), got[len(got)-1].Close)
	}
}

func TestRemovingACompareStopsItsFeed(t *testing.T) {
	ts := compareShell(t, oneCompare, nil, nil)
	f := ts.feedOf("X:B")
	if f == nil || f.stopped() {
		t.Fatal("no live feed for the compare")
	}
	ts.removeCompare(ts.cur(), "X:B")
	ts.w.Frame()
	if !f.stopped() {
		t.Error("the compare's feed runs on after it was removed")
	}
	if len(ts.chart.Compares()) != 0 {
		t.Errorf("the chart still has %d compares", len(ts.chart.Compares()))
	}
}

func TestAnIntervalChangeReloadsTheCompares(t *testing.T) {
	ts := compareShell(t, oneCompare, nil, nil)
	old := ts.feedOf("X:B")
	ts.setTf("4h")
	waitCompares(t, ts)
	var tfs []string
	for _, c := range ts.data.calls() {
		if c.Symbol == "X:B" {
			tfs = append(tfs, c.Tf)
		}
	}
	if !slices.Equal(tfs, []string{"1h", "4h"}) {
		t.Errorf("the compare loaded on %v", tfs)
	}
	if !old.stopped() {
		t.Error("the feed of the old interval runs on")
	}
	if f := ts.feedOf("X:B"); f == old || f == nil || f.tf != "4h" {
		t.Errorf("the new feed is %+v", f)
	}
}

// A compare that fails has no bars and carries the reason for its legend row.
func TestACompareThatFailsSaysSoInTheLegend(t *testing.T) {
	ts := compareShell(t, oneCompare, nil, nil, "X:B")
	c := compareOf(t, ts, "X:B")
	if !strings.Contains(c.Err, "no such symbol") {
		t.Fatalf("the compare's error is %q", c.Err)
	}
	// The chart draws the message in the legend row in the place of the value (chart's
	// TestACompareErrorInTheLegend) and no line.
	if len(c.Bars) != 0 {
		t.Errorf("a failed compare has %d bars", len(c.Bars))
	}
}

// A failed compare is loaded again with the chart's own retry.
func TestAFailedCompareIsRetriedWithTheChart(t *testing.T) {
	ts := compareShell(t, oneCompare, nil, nil, "X:B")
	ts.data.mu.Lock()
	ts.data.answer = bySymbol(nil)
	ts.data.mu.Unlock()
	ts.load(ts.shown.Symbol, ts.shown.TF, ts.askedBars)
	waitCompares(t, ts)
	if c := compareOf(t, ts, "X:B"); c.Err != "" || len(c.Bars) == 0 {
		t.Errorf("after the retry: %d bars, error %q", len(c.Bars), c.Err)
	}
}
