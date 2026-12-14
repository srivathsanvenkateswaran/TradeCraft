package shell

import (
	"image"
	"slices"
	"testing"
	"time"

	"tradecraft/internal/series"
)

const rangeCharts = `{"layout":"4","settings":{"bars":300},"panes":[{"symbol":"X:A","tf":"1D"},{"symbol":"X:B","tf":"1h"},` +
	`{"symbol":"X:C","tf":"4h"},{"symbol":"X:D","tf":"1W"}]}`

// rangeGrid is four charts on different intervals, whose data has 30-minute bars for any of them.
func rangeGrid(t *testing.T) (*testShell, []series.Candle) {
	t.Helper()
	quiet(t)
	bars := stepBars(5000, 30*time.Minute, testStart)
	ts := openTestShellWith(t, rangeCharts, &memPrefs{}, image.Pt(1280, 800), 1, func(f *fakeData, _ *Config) {
		f.bars, f.noLive = bars, true
	})
	waitForAll(t, ts)
	return ts, bars
}

func TestARangeTabWithDateRangeSync(t *testing.T) {
	ts, _ := rangeGrid(t)
	ts.setSyncFlag("dateRange", true)
	n := ts.changes(t)
	press(t, ts.w, "1M")
	waitForAll(t, ts)
	if got := ts.layoutIntervals(); !slices.Equal(got, slices.Repeat([]string{"30m"}, 4)) {
		t.Errorf("the panes' intervals are %v", got)
	}
	if *n != 1 {
		t.Errorf("%d updates", *n)
	}
	// Every chart shows the same month, and none shows more.
	want := ts.slots[0].chart.VisibleBars()
	if want < 500 || want > 1700 {
		t.Fatalf("%d bars of a month in view", want)
	}
	for i, sl := range ts.slots {
		if got := sl.chart.VisibleBars(); got != want {
			t.Errorf("chart %d shows %d bars, chart 0 shows %d", i, got, want)
		}
	}
	if ts.activeRange() != "1M" {
		t.Errorf("the marked tab is %q", ts.activeRange())
	}
}

// A chart that already is on the tab's interval, with enough bars, takes the range without a load.
func TestARangeTabOnTheIntervalNeedsNoLoad(t *testing.T) {
	ts, _ := rangeGrid(t)
	ts.setSyncFlag("dateRange", true)
	press(t, ts.w, "1M")
	waitForAll(t, ts)
	for i, sl := range ts.slots {
		sl.chart.Pan(float64(100 * (i + 1)))
	}
	ts.w.Frame()
	calls := len(ts.data.calls())
	press(t, ts.w, "1M")
	ts.w.Frame()
	if got := len(ts.data.calls()) - calls; got != 0 {
		t.Errorf("%d loads for a range that the bars cover", got)
	}
	want := ts.slots[0].chart.VisibleBars()
	for i, sl := range ts.slots {
		if got := sl.chart.VisibleBars(); got != want {
			t.Errorf("chart %d shows %d bars, chart 0 shows %d", i, got, want)
		}
	}
}

func TestGoToWithDateRangeSync(t *testing.T) {
	ts, bars := rangeGrid(t)
	ts.setSyncFlag("dateRange", true)
	at := bars[len(bars)-1500].Time
	ts.goToCharts(goToWait{from: at})
	ts.w.Frame()
	ts.w.Frame()
	for i, sl := range ts.slots {
		v := sl.chart.View()
		// The bar that holds the moment on the chart's own interval: the last one that opened at or before it.
		idx := -1
		for k, b := range sl.chart.Data().Bars {
			if b.Time <= at {
				idx = k
			}
		}
		if idx < 0 {
			t.Errorf("chart %d has no bar at or before the moment", i)
			continue
		}
		if float64(idx) < v.From || float64(idx) > v.To {
			t.Errorf("chart %d shows bars %.0f to %.0f, not bar %d that holds the moment", i, v.From, v.To, idx)
		}
	}
	// Without the switch only the active chart goes there.
	ts.setSyncFlag("dateRange", false)
	ts.slots[2].chart.Pan(500)
	ts.w.Frame()
	was := ts.slots[2].chart.RightOffset()
	ts.goToCharts(goToWait{from: at})
	ts.w.Frame()
	if ts.slots[2].chart.RightOffset() != was {
		t.Error("Go to moved a chart that isn't the active one without date range sync")
	}
}

func TestRangeOffActsOnTheActiveChart(t *testing.T) {
	ts, _ := rangeGrid(t)
	press(t, ts.w, "1M")
	waitForAll(t, ts)
	want := []string{"30m", "1h", "4h", "1W"}
	if got := ts.layoutIntervals(); !slices.Equal(got, want) {
		t.Errorf("the panes' intervals are %v, want %v", got, want)
	}
}

// eachRangeTarget is the active slot, or all with the switch.
func TestEachRangeTarget(t *testing.T) {
	ts, _ := rangeGrid(t)
	count := func() int {
		n := 0
		ts.eachRangeTarget(func(*slot) { n++ })
		return n
	}
	if got := count(); got != 1 {
		t.Errorf("%d targets with the switch off", got)
	}
	ts.setSyncFlag("dateRange", true)
	if got := count(); got != 4 {
		t.Errorf("%d targets with the switch on", got)
	}
}
