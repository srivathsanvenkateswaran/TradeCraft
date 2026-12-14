package shell

import (
	"testing"
	"time"
)

// movesShell is four candle charts on one interval with date range sync on, laid out.
func movesShell(t *testing.T) *testShell {
	t.Helper()
	ts := gridShell(t, `{"layout":"4","panes":[{"symbol":"X:A","tf":"1h"},{"symbol":"X:B","tf":"1h"},`+
		`{"symbol":"X:C","tf":"1h"},{"symbol":"X:D","tf":"1h"}]}`)
	ts.setSyncFlag("dateRange", true)
	ts.w.Frame()
	ts.w.Frame()
	return ts
}

// sameSpans fails unless the charts after the first show the span of the first, within a bar.
func sameSpans(t *testing.T, ts *testShell, what string) {
	t.Helper()
	from, to, ok := ts.slots[0].chart.VisibleTimes()
	if !ok {
		t.Fatalf("%s: no span", what)
	}
	for i := 1; i < len(ts.slots); i++ {
		f, e, ok := ts.slots[i].chart.VisibleTimes()
		if !ok || f < from-3600 || f > from+3600 || e < to-3600 || e > to+3600 {
			t.Errorf("%s: chart %d shows %d to %d, chart 0 shows %d to %d", what, i, f, e, from, to)
		}
	}
}

// A drag on the time axis stretches the bars; the other charts follow.
func TestDateRangeSyncFollowsATimeAxisDrag(t *testing.T) {
	ts := movesShell(t)
	before := ts.slots[0].chart.VisibleBars()
	r := ts.slots[0].rect
	y := float32(r.Max.Y - 10)
	x0, x1 := float32(r.Min.X+r.Dx()/2), float32(r.Min.X+r.Dx()/2-90)
	ts.w.Drag(x0, y, x1, y, 8)
	for range 3 {
		ts.w.Frame()
	}
	if after := ts.slots[0].chart.VisibleBars(); after == before {
		t.Fatalf("the drag didn't change the chart: %d bars", after)
	}
	sameSpans(t, ts, "after a time axis drag")
}

// navButton finds the navigation button called name of chart i by moving the pointer along its row.
func (ts *testShell) navButton(t *testing.T, i int, name string) (float32, float32) {
	t.Helper()
	r := ts.slots[i].rect
	ts.w.Move(float32(r.Min.X+r.Dx()/2-30), float32(r.Max.Y-120))
	ts.w.Advance(time.Second)
	for y := r.Max.Y - 130; y < r.Max.Y-20; y += 6 {
		for x := r.Min.X + r.Dx()/2 - 200; x < r.Min.X+r.Dx()/2+200; x += 4 {
			ts.w.Move(float32(x), float32(y))
			if tip, _, ok := ts.slots[i].chart.NavTip(); ok && tip == name {
				return float32(x), float32(y)
			}
		}
	}
	t.Fatalf("no %q button in chart %d", name, i)
	return 0, 0
}

// The navigation buttons are the chart's own controls: Zoom in changes the span, and the others follow.
func TestDateRangeSyncFollowsANavigationButton(t *testing.T) {
	ts := movesShell(t)
	before := ts.slots[0].chart.VisibleBars()
	x, y := ts.navButton(t, 0, "Zoom in")
	ts.w.Click(x, y)
	for range 3 {
		ts.w.Frame()
	}
	if after := ts.slots[0].chart.VisibleBars(); after >= before {
		t.Fatalf("Zoom in left %d bars in view, were %d", after, before)
	}
	sameSpans(t, ts, "after Zoom in")
}

// ⌥R puts the active chart back to its latest bars, and the others follow it there.
func TestDateRangeSyncFollowsResetChartView(t *testing.T) {
	ts := movesShell(t)
	for i := 1; i < len(ts.slots); i++ {
		ts.slots[i].chart.SetLogicalRange(10, 60) // not counted: set by the app
	}
	ts.slots[0].chart.Pan(80)
	ts.w.Frame()
	ts.w.Frame()
	sameSpans(t, ts, "after a pan")
	ts.run(cmdResetView)
	for range 3 {
		ts.w.Frame()
	}
	sameSpans(t, ts, "after Reset chart view")
}

// A source scrolled into the space after its last bar passes that space on: the others end at the same edge.
func TestDateRangeSyncPassesOnTheSpaceAfterTheLastBar(t *testing.T) {
	ts := movesShell(t)
	c := ts.slots[0].chart
	c.Pan(-120) // towards the future
	for range 3 {
		ts.w.Frame()
	}
	if c.RightOffset() <= 10 {
		t.Skipf("the source isn't in the space after its bars: offset %v", c.RightOffset())
	}
	for i := 1; i < len(ts.slots); i++ {
		if got, want := ts.slots[i].chart.RightOffset(), c.RightOffset(); got < want-1 || got > want+1 {
			t.Errorf("chart %d has its right edge %.1f bars past the last bar, chart 0 has %.1f", i, got, want)
		}
	}
}

// A pan on a maximized chart moves the charts hidden under it too: they show the span when they are back.
func TestDateRangeSyncReachesHiddenCharts(t *testing.T) {
	ts := movesShell(t)
	from, _, _ := ts.slots[1].chart.VisibleTimes()
	ts.toggleMaximize(ts.slots[0])
	ts.w.Frame()
	ts.w.Frame()
	ts.slots[0].chart.Pan(60)
	ts.w.Frame()
	ts.w.Frame()
	ts.toggleMaximize(ts.slots[0])
	for range 3 {
		ts.w.Frame()
	}
	f1, e1, _ := ts.slots[1].chart.VisibleTimes()
	if f1 == from {
		t.Errorf("a hidden chart kept its span, from %d", f1)
	}
	for i := 2; i < len(ts.slots); i++ {
		if f, e, _ := ts.slots[i].chart.VisibleTimes(); f != f1 || e != e1 {
			t.Errorf("hidden charts differ: chart %d shows %d to %d, chart 1 %d to %d", i, f, e, f1, e1)
		}
	}
}
