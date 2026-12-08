package chart

import (
	"math"
	"testing"

	"gioui.org/io/input"
	"gioui.org/op"

	"tradecraft/internal/desktop/chart/scale"
)

// middleBar is how far the centre of display bar i is from the plot's middle, in bars.
func middleBar(c *Chart, i int) float64 {
	return (c.view.X(float64(i)) - c.view.Width/2) / c.view.Spacing
}

// GoToTime puts a bar in the plot's middle and keeps the spacing, as tradingview.com's Go to: the bar at
// t, or the next one when no bar is at t. A time outside the data reports false and moves nothing.
func TestGoToTime(t *testing.T) {
	var r input.Router
	var ops op.Ops
	c := testChart()
	bars := c.Data().Bars
	layoutFrame(c, &r, &ops)
	spacing := c.view.Spacing

	if !c.GoToTime(bars[700].Time) {
		t.Fatal("GoToTime reports false for a bar's time")
	}
	layoutFrame(c, &r, &ops)
	if d := middleBar(c, 700); math.Abs(d) > 0.5 {
		t.Errorf("bar 700 is %.2f bars from the plot's middle, want within half a bar", d)
	}
	if c.view.Spacing != spacing {
		t.Errorf("the spacing is %v, was %v", c.view.Spacing, spacing)
	}
	// A time between two bars goes to the later one.
	if !c.GoToTime(bars[300].Time + 1) {
		t.Fatal("GoToTime reports false for a time between two bars")
	}
	layoutFrame(c, &r, &ops)
	if d := middleBar(c, 301); math.Abs(d) > 0.5 {
		t.Errorf("after a time between bars 300 and 301, bar 301 is %.2f bars from the middle", d)
	}
	// The first and the last bar can be in the middle, with nothing beside them.
	for _, i := range []int{0, len(bars) - 1} {
		if !c.GoToTime(bars[i].Time) {
			t.Fatalf("GoToTime reports false for bar %d", i)
		}
		layoutFrame(c, &r, &ops)
		if d := middleBar(c, i); math.Abs(d) > 0.5 {
			t.Errorf("bar %d is %.2f bars from the plot's middle", i, d)
		}
	}
	// Outside the data: false, and the view stays.
	c.GoToTime(bars[700].Time)
	layoutFrame(c, &r, &ops)
	view := c.view
	if c.GoToTime(bars[0].Time - 1) {
		t.Error("GoToTime reports true before the first bar")
	}
	if c.GoToTime(bars[len(bars)-1].Time + 1) {
		t.Error("GoToTime reports true after the last bar")
	}
	layoutFrame(c, &r, &ops)
	if c.view != view {
		t.Errorf("a time outside the data moved the view to %+v, was %+v", c.view, view)
	}

	// Before the first layout it is shown instead of the default view, and once only.
	c = testChart()
	if !c.GoToTime(bars[1000].Time) {
		t.Fatal("GoToTime reports false before the first layout")
	}
	layoutFrame(c, &r, &ops)
	if d := middleBar(c, 1000); math.Abs(d) > 0.5 {
		t.Errorf("before the first layout: bar 1000 is %.2f bars from the middle", d)
	}
	if c.view.Spacing != spacing {
		t.Errorf("the spacing is %v, want a new chart's %v", c.view.Spacing, spacing)
	}
	c.Pan(60)
	layoutFrame(c, &r, &ops)
	if d := middleBar(c, 1000); math.Abs(d) < 5 {
		t.Error("the bar came back to the middle after a pan")
	}
	// The data's own times count, also when they are shown shifted to another zone.
	c = New(shaper, Dark)
	c.SetSeries(&Data{Symbol: "TEST:X", Tf: "1h", Bars: testBars(2000), Shift: 19800, Time: scale.TimeFormat{TimeVisible: true}})
	c.GoToTime(bars[500].Time)
	layoutFrame(c, &r, &ops)
	if d := middleBar(c, 500); math.Abs(d) > 0.5 {
		t.Errorf("with shifted times bar 500 is %.2f bars from the middle", d)
	}
	// New data forgets a time that waited for a layout; a chart without data reports false.
	c = testChart()
	c.GoToTime(bars[500].Time)
	c.SetSeries(&Data{Symbol: "TEST:Y", Tf: "1h", Bars: testBars(2000), Time: scale.TimeFormat{TimeVisible: true}})
	layoutFrame(c, &r, &ops)
	if lo, hi := c.view.Visible(); lo != 2000-160 || hi != 1999 {
		t.Errorf("after new data the chart shows bars %d..%d, want the default 1840..1999", lo, hi)
	}
	if New(shaper, Dark).GoToTime(bars[0].Time) {
		t.Error("a chart without data reports true")
	}
}

// FitTimeRange fills the plot with the bars between two times and nothing after them.
func TestFitTimeRange(t *testing.T) {
	var r input.Router
	var ops op.Ops
	c := testChart()
	bars := c.Data().Bars
	layoutFrame(c, &r, &ops)
	c.FitTimeRange(bars[500].Time, bars[699].Time)
	if !c.RangePending() {
		t.Error("no range is waiting after FitTimeRange")
	}
	layoutFrame(c, &r, &ops)
	if lo, hi := c.view.Visible(); lo != 500 || hi != 699 {
		t.Errorf("the range shows bars %d..%d, want 500..699", lo, hi)
	}
	if n := c.VisibleBars(); n != 200 {
		t.Errorf("%d bars in view, want 200", n)
	}
	from, to, ok := c.VisibleTimes()
	if !ok || from != bars[500].Time || to != bars[699].Time {
		t.Errorf("VisibleTimes is %d..%d, %v; want %d..%d", from, to, ok, bars[500].Time, bars[699].Time)
	}
	// A range with no bar in it leaves the view.
	view := c.view
	c.FitTimeRange(bars[1999].Time+3600, bars[1999].Time+7200)
	layoutFrame(c, &r, &ops)
	if c.view != view {
		t.Error("a range after the data moved the view")
	}
	// The times are the data's, whatever the shift.
	c = New(shaper, Dark)
	c.SetSeries(&Data{Symbol: "TEST:X", Tf: "1h", Bars: testBars(2000), Shift: -18000, Time: scale.TimeFormat{TimeVisible: true}})
	if _, _, ok := c.VisibleTimes(); ok {
		t.Error("VisibleTimes says ok before a layout")
	}
	layoutFrame(c, &r, &ops)
	if from, to, ok := c.VisibleTimes(); !ok || from != bars[1840].Time || to != bars[1999].Time {
		t.Errorf("with a shift VisibleTimes is %d..%d, %v; want the data's %d..%d", from, to, ok, bars[1840].Time, bars[1999].Time)
	}
}
