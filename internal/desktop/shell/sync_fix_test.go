package shell

import (
	"errors"
	"image"
	"slices"
	"testing"

	"tradecraft/internal/desktop/chart"
)

// gate30m holds every load of 30-minute bars until the returned function is called.
func gate30m(ts *testShell) (release func()) {
	gate := make(chan struct{})
	ts.data.mu.Lock()
	if ts.data.gates == nil {
		ts.data.gates = map[string]chan struct{}{}
	}
	ts.data.gates["30m"] = gate
	ts.data.mu.Unlock()
	return func() { close(gate) }
}

// A range tab under date range sync, and another chart made active before the loads land: every chart still
// shows the range, and no chart keeps a wait for it.
func TestARangeTabSurvivesAnActivationBeforeTheLoads(t *testing.T) {
	ts, _ := rangeGrid(t)
	ts.setSyncFlag("dateRange", true)
	release := gate30m(ts)
	press(t, ts.w, "1M")
	ts.w.Frame()
	ts.w.Click(ts.inSlot(2, 0.5, 0.5))
	ts.w.Frame()
	if ts.active != 2 {
		t.Fatalf("chart %d is active", ts.active)
	}
	release()
	waitForAll(t, ts)
	for range 5 {
		ts.w.Frame()
	}
	want := ts.slots[1].chart.VisibleBars()
	for i, sl := range ts.slots {
		if got := sl.chart.VisibleBars(); got != want || want < 500 {
			t.Errorf("chart %d shows %d bars, chart 1 shows %d", i, got, want)
		}
		if sl.follow.tab != nil || sl.follow.to.on {
			t.Errorf("chart %d still waits for a range", i)
		}
	}
	if ts.ranges.pending != nil {
		t.Error("the active chart still waits for a range")
	}
}

// A follower whose load brought no bars gives up its wait.
func TestAZeroBarLoadClearsTheFollowersWait(t *testing.T) {
	ts, _ := rangeGrid(t)
	sl := ts.slots[3]
	sl.follow = follow{tab: tabOf(t, "1M"), key: loadKey{symbol: sl.shown.Symbol, tf: "30m"}}
	ts.data.mu.Lock()
	ts.data.bars = nil
	ts.data.mu.Unlock()
	ts.within(sl, func() { ts.load(sl.shown.Symbol, "30m", 100) })
	waitFor(t, ts, "the load to end", func() bool { return !sl.loads.Busy() && !ts.queue.waits(sl) && sl.loads.Pending() == "" })
	ts.w.Frame()
	if sl.follow.tab != nil {
		t.Error("the follower keeps its wait after a load with no bars")
	}
}

// A moment that waits for a chart's bars is dropped when time sync goes off, and when the chart asks for
// something else.
func TestAWaitingMomentIsDroppedWhenTimeSyncGoesOff(t *testing.T) {
	ts := gridShell(t, fourCharts)
	ts.setSyncFlag("time", true)
	ts.scatter(1)
	slow := ts.slots[3]
	slow.loadErr = errors.New("no bars yet")
	ts.clickAt(1, 0.5)
	if slow.timeAt == nil {
		t.Fatal("no moment waits")
	}
	was := slow.chart.RightOffset()
	ts.setSyncFlag("time", false)
	ts.w.Frame()
	slow.loadErr = nil
	ts.w.Frame()
	ts.w.Frame()
	if slow.timeAt != nil || slow.chart.RightOffset() != was {
		t.Errorf("the moment landed after the switch went off: pending %v, offset %v, was %v", slow.timeAt != nil, slow.chart.RightOffset(), was)
	}
}

func TestAWaitingMomentIsDroppedByAnotherLoad(t *testing.T) {
	ts := gridShell(t, fourCharts)
	ts.setSyncFlag("time", true)
	ts.scatter(1)
	slow := ts.slots[3]
	slow.loadErr = errors.New("no bars yet")
	ts.clickAt(1, 0.5)
	if slow.timeAt == nil {
		t.Fatal("no moment waits")
	}
	ts.within(slow, func() { ts.setSymbol("X:ELSE") })
	if slow.timeAt != nil {
		t.Error("the moment waits for bars that aren't the ones the click was on")
	}
}

// movedBy is how far each chart is scrolled.
func (ts *testShell) offsets() []float64 {
	var out []float64
	for _, sl := range ts.slots {
		out = append(out, sl.chart.RightOffset())
	}
	return out
}

// The crosshair's plus button is the chart's own: a click on it moves nobody under time sync.
func TestAClickOnThePlusButtonIsNoTimeSyncClick(t *testing.T) {
	ts := gridShell(t, fourCharts)
	ts.setSyncFlag("time", true)
	ts.scatter(1)
	ts.movePointer(1, 0.5, 0.5)
	box, ok := ts.slots[1].chart.PlusBox()
	if !ok {
		t.Fatal("no plus button")
	}
	r := ts.slots[1].rect
	x, y := float32(r.Min.X+box.Min.X+box.Dx()/2), float32(r.Min.Y+box.Min.Y+box.Dy()/2)
	was := ts.offsets()
	ts.w.Move(x, y)
	ts.w.Frame()
	ts.w.Click(x, y)
	ts.w.Frame()
	ts.w.Frame()
	if got := ts.offsets(); !slices.Equal(got, was) {
		t.Errorf("a click on the plus button moved the charts: %v, was %v", got, was)
	}
}

// Nor does a click on a legend button, or on the chart's own title.
func TestAClickOnTheLegendIsNoTimeSyncClick(t *testing.T) {
	ts := gridShell(t, fourCharts)
	ts.setSyncFlag("time", true)
	ts.scatter(1)
	was := ts.offsets()
	x, y := ts.syncButton(t, 1)
	ts.w.Click(x, y)
	ts.w.Frame()
	ts.w.Frame()
	if got := ts.offsets(); !slices.Equal(got, was) {
		t.Errorf("a click on the sync button moved the charts: %v, was %v", got, was)
	}
}

// Date range sync follows a chart that is panned: the others show the same span.
func TestDateRangeSyncFollowsPanning(t *testing.T) {
	ts := gridShell(t, `{"layout":"4","panes":[{"symbol":"X:A","tf":"1h"},{"symbol":"X:B","tf":"1h","type":"renko"},`+
		`{"symbol":"X:C","tf":"1h"},{"symbol":"X:D","tf":"1h"}]}`)
	ts.setSyncFlag("dateRange", true)
	ts.w.Frame()
	renko := ts.slots[1].chart.RightOffset()
	x0, y := ts.inSlot(0, 0.7, 0.5)
	x1, _ := ts.inSlot(0, 0.3, 0.5)
	ts.w.Drag(x0, y, x1, y, 6)
	for range 3 {
		ts.w.Frame()
	}
	from, to, ok := ts.slots[0].chart.VisibleTimes()
	if !ok {
		t.Fatal("no span")
	}
	for _, i := range []int{2, 3} {
		f, e, ok := ts.slots[i].chart.VisibleTimes()
		if !ok || f < from-3600 || f > from+3600 || e < to-3600 || e > to+3600 {
			t.Errorf("chart %d shows %d to %d, the panned chart %d to %d", i, f, e, from, to)
		}
	}
	if ts.slots[1].chart.RightOffset() != renko {
		t.Error("a Renko chart followed the pan")
	}
	// Without the switch nothing follows.
	ts.setSyncFlag("dateRange", false)
	before := ts.offsets()
	ts.slots[0].chart.Pan(60)
	ts.w.Frame()
	ts.w.Frame()
	if got := ts.offsets(); got[2] != before[2] || got[3] != before[3] {
		t.Error("a chart followed a pan with the switch off")
	}
}

// Of 16 charts one is panned under date range sync: each builds its body at most once in a frame.
func TestPanningOneOfSixteenUnderDateRangeSyncBuildsEachBodyOncePerFrame(t *testing.T) {
	ts := sixteenShell(t, image.Pt(1280, 800), 1)
	ts.setSyncFlag("dateRange", true)
	ts.w.Frame()
	// The first pan and the frames after it bring the followers to the span; then each pan is measured.
	ts.slots[5].chart.Pan(3)
	for range 3 {
		ts.w.Frame()
	}
	was := make([]int, len(ts.slots))
	for i, sl := range ts.slots {
		was[i] = sl.chart.BodyBuilds()
	}
	for f := range 6 {
		ts.slots[5].chart.Pan(3)
		ts.w.Frame()
		followers := 0
		for i, sl := range ts.slots {
			d := sl.chart.BodyBuilds() - was[i]
			if d > 1 {
				t.Errorf("frame %d: chart %d built its body %d times", f, i, d)
			}
			if i != 5 && d == 1 {
				followers++
			}
			was[i] = sl.chart.BodyBuilds()
		}
		if followers == 0 {
			t.Errorf("frame %d: no chart followed the pan", f)
		}
	}
}

// A range tab and Go to skip the charts of types without a date range.
func TestDateRangeSyncSkipsChartsWithoutADateRange(t *testing.T) {
	quiet(t)
	ts, _ := rangeGrid(t)
	// Chart 2 becomes a Renko chart.
	ts.within(ts.slots[2], func() { ts.setType(chart.Renko) })
	waitForAll(t, ts)
	ts.setSyncFlag("dateRange", true)
	press(t, ts.w, "1M")
	waitForAll(t, ts)
	if got := ts.layoutIntervals(); got[0] != "30m" || got[1] != "30m" || got[2] != "4h" || got[3] != "30m" {
		t.Errorf("the panes' intervals are %v, want the Renko chart's left alone", got)
	}
}

// A double click on a watchlist row sets every chart's symbol in one update, with sync off.
func TestADoubleClickOnTheWatchlistSetsEveryChart(t *testing.T) {
	ts := gridShell(t, fourCharts)
	if ts.grid.Sync.Symbol {
		t.Fatal("symbol sync is on")
	}
	n := ts.changes(t)
	ts.setSymbolEverywhere("US:NVDA")
	if got := ts.layoutSymbols(); !slices.Equal(got, slices.Repeat([]string{"US:NVDA"}, 4)) || *n != 1 {
		t.Errorf("%v after %d updates", got, *n)
	}
	// And through the row.
	ts2 := gridShell(t, fourCharts)
	r := ts2.rowOf(t, "SPY")
	ts2.w.Click(centre(r))
	ts2.w.Click(centre(r))
	ts2.w.Frame()
	waitForAll(t, ts2)
	for i, p := range ts2.openLayoutNow().Panes {
		if p.Symbol == nil || ticker(*p.Symbol) != "SPY" {
			t.Errorf("pane %d has %v after a double click on SPY", i, p.Symbol)
		}
	}
}
