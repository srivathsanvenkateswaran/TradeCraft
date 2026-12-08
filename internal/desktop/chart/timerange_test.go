package chart

import (
	"runtime"
	"testing"
	"time"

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

// Studies, markers and profiles key on the bars' own times, which a shift leaves as they are: SetShift
// moves no Generation, leaves no study pending, and places no marker and splits no session again. A
// rebuild that was under way is dropped, and the display is made from the raw bars with the new times.
func TestSetShiftKeepsStudiesMarkersAndProfiles(t *testing.T) {
	c := testChart()
	bars := c.Data().Bars
	n := len(bars)
	c.SetStudies([]Study{
		line(constant(n, 45000)),
		markerStudy(Marker{Time: bars[n-10].Time, Position: "aboveBar", Shape: "circle"}),
		{ID: "svp", Name: "SVP", Profile: &Profile{Kind: Sessions, Period: "Day", Rows: 24, Width: 70, ValueArea: 70}},
	})
	var r input.Router
	var ops op.Ops
	layoutFrame(c, &r, &ops)
	gen, marks, splits, builds := c.Generation(), c.markState.builds, c.profiles.splits, c.profiles.builds
	placed := c.markState.marks[0].bar

	c.SetShift(19800)
	layoutFrame(c, &r, &ops)
	if c.Generation() != gen {
		t.Errorf("the shift moved the Generation from %d to %d", gen, c.Generation())
	}
	for _, s := range c.Studies() {
		if s.Pending {
			t.Errorf("%s is pending after the shift", s.ID)
		}
	}
	if c.markState.builds != marks || c.markState.marks[0].bar != placed {
		t.Errorf("the markers were placed %d more times, the marker on bar %d (was %d)", c.markState.builds-marks, c.markState.marks[0].bar, placed)
	}
	if c.profiles.splits != splits || c.profiles.builds != builds {
		t.Errorf("the shift split the sessions %d more times and set the profiles up %d more", c.profiles.splits-splits, c.profiles.builds-builds)
	}
	if c.disp.times[n-1] != bars[n-1].Time+19800 {
		t.Error("the bars' shown times didn't move")
	}

	// A Renko rebuild under way when the zone changes is dropped; the shift's own display has the new bar.
	held := holdRebuilds(t)
	c, frame, woke := asyncChart(t, Renko)
	frame()
	b := c.data.Bars[len(c.data.Bars)-1]
	b.Time += 3600
	b.High, b.Low = b.Close*1.3, b.Close*0.7
	c.AppendBar(b, nil)
	frame() // starts the rebuild, which waits
	for held.started.Load() == 0 {
		runtime.Gosched()
	}
	c.SetShift(3600)
	held.release()
	select { // a dropped rebuild may still wake the window
	case <-woke:
	case <-time.After(time.Second):
	}
	frame()
	want := buildDisplay(Renko, c.data.Bars, 3600)
	if len(c.disp.bars) != len(want.bars) || c.disp.times[len(c.disp.times)-1] != want.times[len(want.times)-1] {
		t.Errorf("after the shift Renko has %d bricks ending at %d, want %d ending at %d",
			len(c.disp.bars), c.disp.times[len(c.disp.times)-1], len(want.bars), want.times[len(want.times)-1])
	}
}
