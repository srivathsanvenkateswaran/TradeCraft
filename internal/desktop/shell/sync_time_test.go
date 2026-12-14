package shell

import (
	"errors"
	"image"
	"math"
	"testing"

	"tradecraft/internal/desktop/chart"
)

// barOf is the index among the chart's bars of the one that opened at t, and -1 when none did.
func barOf(c *chart.Chart, t int64) int {
	for i, b := range c.Data().Bars {
		if b.Time == t {
			return i
		}
	}
	return -1
}

// rightBar is the bar at the chart's right edge.
func rightBar(c *chart.Chart) float64 {
	return float64(len(c.Data().Bars)-1) + c.RightOffset()
}

// clickedTime is the moment of the bar that a click at x of slot i's width is on, after the frames that
// show it.
func (ts *testShell) clickAt(i int, x float32) {
	ts.w.Click(ts.inSlot(i, x, 0.5))
	ts.w.Frame()
	ts.w.Frame()
}

// panAll puts every chart but i on its own view, so that a click's effect shows.
func (ts *testShell) scatter(skip int) {
	for i, sl := range ts.slots {
		if i != skip {
			sl.chart.Pan(float64(40 * (i + 1)))
		}
	}
	ts.w.Frame()
	ts.w.Frame()
}

func TestTimeSyncShowsTheClickedMomentOnTheOthers(t *testing.T) {
	ts := gridShell(t, fourCharts)
	ts.setSyncFlag("time", true)
	ts.scatter(1)
	src := ts.slots[1].chart
	before := src.View()
	ts.w.Frame()
	ts.clickAt(1, 0.5)
	at, _, ok := src.CrosshairAt()
	if !ok {
		t.Fatal("the click left no crosshair")
	}
	want := barOf(src, at)
	for i, sl := range ts.slots {
		if i == 1 {
			continue
		}
		if got := rightBar(sl.chart); math.Abs(got-float64(want)) > 1 {
			t.Errorf("chart %d has bar %.1f at its right edge, want %d", i, got, want)
		}
	}
	if after := src.View(); after.From != before.From || after.To != before.To {
		t.Errorf("the clicked chart moved: %v to %v", before, after)
	}
}

func TestTimeSyncKeepsEachSpacing(t *testing.T) {
	ts := gridShell(t, fourCharts)
	ts.setSyncFlag("time", true)
	ts.slots[2].chart.ZoomAt(300, 1.5)
	ts.scatter(1)
	spacing := make([]float64, len(ts.slots))
	for i, sl := range ts.slots {
		spacing[i] = sl.chart.Spacing()
	}
	ts.clickAt(1, 0.4)
	for i, sl := range ts.slots {
		if sl.chart.Spacing() != spacing[i] {
			t.Errorf("chart %d's spacing went from %v to %v", i, spacing[i], sl.chart.Spacing())
		}
	}
}

func TestTimeSyncOffMovesNothing(t *testing.T) {
	ts := gridShell(t, fourCharts)
	ts.scatter(1)
	offsets := make([]float64, len(ts.slots))
	for i, sl := range ts.slots {
		offsets[i] = sl.chart.RightOffset()
	}
	ts.clickAt(1, 0.5)
	for i, sl := range ts.slots {
		if sl.chart.RightOffset() != offsets[i] {
			t.Errorf("chart %d moved", i)
		}
	}
}

// A drag that pans the chart is no click.
func TestAPanIsNoTimeSyncClick(t *testing.T) {
	ts := gridShell(t, fourCharts)
	ts.setSyncFlag("time", true)
	ts.scatter(1)
	offsets := make([]float64, len(ts.slots))
	for i, sl := range ts.slots {
		offsets[i] = sl.chart.RightOffset()
	}
	x0, y := ts.inSlot(1, 0.6, 0.5)
	x1, _ := ts.inSlot(1, 0.3, 0.5)
	ts.w.Drag(x0, y, x1, y, 6)
	ts.w.Frame()
	ts.w.Frame()
	for i, sl := range ts.slots {
		if i != 1 && sl.chart.RightOffset() != offsets[i] {
			t.Errorf("chart %d moved by another's pan", i)
		}
	}
}

// Every chart builds its body once at most in the frame that follows a click, of sixteen.
func TestTimeSyncBuildsEachBodyOncePerFrame(t *testing.T) {
	ts := sixteenShell(t, image.Pt(1280, 800), 1)
	ts.setSyncFlag("time", true)
	ts.scatter(5)
	builds := func() []int {
		out := make([]int, len(ts.slots))
		for i, sl := range ts.slots {
			out[i] = sl.chart.BodyBuilds()
		}
		return out
	}
	was := builds()
	ts.w.Click(ts.inSlot(5, 0.5, 0.5))
	for f := range 3 {
		ts.w.Frame()
		now := builds()
		for i := range now {
			if d := now[i] - was[i]; d > 1 {
				t.Errorf("frame %d: chart %d built its body %d times", f, i, d)
			}
		}
		was = now
	}
}

func TestALoadingChartTakesTheClickedMomentWhenLoaded(t *testing.T) {
	ts := gridShell(t, fourCharts)
	ts.setSyncFlag("time", true)
	ts.scatter(1)
	slow := ts.slots[3]
	slow.loadErr = errors.New("no bars yet")
	was := slow.chart.RightOffset()
	ts.clickAt(1, 0.5)
	if slow.chart.RightOffset() != was {
		t.Fatal("a chart that failed took the moment")
	}
	at, _, _ := ts.slots[1].chart.CrosshairAt()
	slow.loadErr = nil
	ts.w.Frame()
	ts.w.Frame()
	if got, want := rightBar(slow.chart), float64(barOf(ts.slots[1].chart, at)); math.Abs(got-want) > 1 {
		t.Errorf("the chart has bar %.1f at its right edge once loaded, want %v", got, want)
	}
}

func TestTimeSyncStopsAtAReplayCut(t *testing.T) {
	ts := gridShell(t, fourCharts)
	ts.setSyncFlag("time", true)
	bars := ts.slots[2].chart.Data().Bars
	cut := len(bars) / 4
	ts.slots[2].chart.SetReplay(&chart.Replay{End: bars[cut].Time})
	ts.scatter(1)
	if ts.slots[2].chart.RightOffset() == 0 {
		t.Fatal("the chart in replay wasn't moved off its cut")
	}
	ts.clickAt(1, 0.5)
	// The chart's bars end at the cut: its right edge is at the cut, not at the clicked moment after it.
	if got := ts.slots[2].chart.RightOffset(); math.Abs(got) > 1 {
		t.Errorf("the chart in replay is %.1f bars from its cut (at %d)", got, cut)
	}
	at, _, _ := ts.slots[1].chart.CrosshairAt()
	if want := float64(barOf(ts.slots[1].chart, at)); math.Abs(rightBar(ts.slots[0].chart)-want) > 1 {
		t.Errorf("another chart didn't move to the moment: %.1f, want %v", rightBar(ts.slots[0].chart), want)
	}
}
