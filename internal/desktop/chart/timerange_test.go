package chart

import (
	"testing"

	"gioui.org/io/input"
	"gioui.org/op"
)

// Another time zone moves the bars' times and nothing else: the view, the price scale kept by hand and
// the data stay, as on tradingview.com when a zone is picked in the clock's menu.
func TestSetShift(t *testing.T) {
	c := testChart()
	var r input.Router
	var ops op.Ops
	layoutFrame(c, &r, &ops)
	c.Pan(300)
	c.ZoomAt(200, 3)
	c.SetAutoScale(false)
	layoutFrame(c, &r, &ops)
	view, manual, first := c.view, *c.manual, c.disp.times[0]
	builds := c.BodyBuilds()

	c.SetShift(19800)
	layoutFrame(c, &r, &ops)
	if c.view != view {
		t.Errorf("the view is %+v, was %+v", c.view, view)
	}
	if c.AutoScale() || c.manual == nil || *c.manual != manual {
		t.Errorf("auto scale %v, range %v; want the range kept by hand, %v", c.AutoScale(), c.manual, manual)
	}
	if got := c.disp.times[0]; got != first+19800 || c.Data().Shift != 19800 {
		t.Errorf("the first bar's shown time moved by %d s with a shift of %d, want 19800", got-first, c.Data().Shift)
	}
	if c.Data().Bars[0].Time != testBars(1)[0].Time {
		t.Error("the data's own times changed")
	}
	if c.BodyBuilds() == builds {
		t.Error("the bars weren't drawn again with the new times")
	}
	// The same shift again draws nothing new, and a chart without data takes it without harm.
	builds = c.BodyBuilds()
	c.SetShift(19800)
	layoutFrame(c, &r, &ops)
	if c.BodyBuilds() != builds {
		t.Error("the same shift drew the bars again")
	}
	New(shaper, Dark).SetShift(3600)

	// A view scrolled back and held through a rebuilt type's updates stays on its bars.
	c = testChart()
	c.SetType(Renko)
	layoutFrame(c, &r, &ops)
	c.Pan(200)
	layoutFrame(c, &r, &ops)
	lo, _ := c.view.Visible()
	c.SetShift(-3600)
	layoutFrame(c, &r, &ops)
	if got, _ := c.view.Visible(); got != lo {
		t.Errorf("on Renko the first bar in view is %d, was %d", got, lo)
	}
}

// RangePending says that a range waits for a layout that can show it.
func TestRangePending(t *testing.T) {
	c := testChart()
	last := c.Data().Bars[1999].Time
	if c.RangePending() {
		t.Error("a range is waiting on a new chart")
	}
	c.ShowTimeRange(last-99*3600, last)
	if !c.RangePending() {
		t.Error("no range is waiting after ShowTimeRange")
	}
	var r input.Router
	var ops op.Ops
	// A plot too small to draw keeps it waiting.
	small := testContext()
	small.Constraints.Max.Y, small.Constraints.Min.Y = 8, 8
	layoutIn(c, &r, &ops, small)
	if !c.RangePending() {
		t.Error("a layout that drew nothing took the range")
	}
	layoutFrame(c, &r, &ops)
	if c.RangePending() {
		t.Error("the range is still waiting after a layout")
	}
	if lo, _ := c.view.Visible(); lo != 1900 {
		t.Errorf("the first bar in view is %d, want 1900", lo)
	}
}
