package chart

import (
	"strconv"
	"testing"
	"time"

	"gioui.org/io/pointer"

	"tradecraft/internal/desktop/drawings"
)

// Fingers with a tool armed or a drawing under them (stage 2, Task D70). Positions are in dp of the chart.

// drawScreen is a touch screen on a chart that makes ids for new drawings.
func drawScreen(t *testing.T) *touchScreen {
	t.Helper()
	s := newTouchScreen()
	n := 0
	s.c.NewID = func() string { n++; return "new" + strconv.Itoa(n) }
	return s
}

// dpAt is where bar i's middle and price p are, in dp.
func (s *touchScreen) dpAt(i int, p float64) (float32, float32) {
	f := &s.c.last
	return float32(f.view.X(float64(i))), float32(f.ps.Y(p))
}

// A tap with a tool armed sets a point where the finger lifted, as a press does with a mouse, and sets
// nothing before that. A mouse press and release at the same place makes the same drawing.
func TestATapPlacesAPoint(t *testing.T) {
	s := drawScreen(t)
	c := s.c
	c.ArmTool("trend")
	x, y := s.dpAt(1950, 100)
	s.down(1, x, y)
	if c.drawIn.placing != nil && c.drawIn.placing.Set() != 0 {
		t.Fatal("a point was set while the finger was down")
	}
	s.up(1, x+9, y+6) // 9 dp across and 6 down: a tap, which isn't where it began
	if c.drawIn.placing == nil || c.drawIn.placing.Set() != 1 || c.Tool() != "trend" {
		t.Fatalf("after the first tap: %d points set, tool %q", c.drawIn.placing.Set(), c.Tool())
	}
	x2, y2 := s.dpAt(1980, 104)
	s.down(1, x2, y2)
	s.up(1, x2, y2)
	evs := c.DrawingEvents()
	if !sameActs(acts(evs), []DrawAct{DrawCreated, DrawSelected, ToolDone}) {
		t.Fatalf("the events are %v", acts(evs))
	}
	got := decoded(t, evs[0]).Points

	m := drawMouse(t)
	m.c.ArmTool("trend")
	m.click(2*(x+9), 2*(y+6))
	m.click(2*x2, 2*y2)
	want := decoded(t, m.c.DrawingEvents()[0]).Points
	if len(got) != 2 || got[0] != want[0] || got[1] != want[1] {
		t.Errorf("a finger's taps made %+v, a mouse's clicks at the lifting points %+v", got, want)
	}
}

// One finger dragged with a tool armed sets the first point at the touch and shows the preview to the finger;
// lifting leaves the tool waiting for the next tap.
func TestAFingerDragPreviews(t *testing.T) {
	s := drawScreen(t)
	c := s.c
	c.ArmTool("trend")
	x, y := s.dpAt(1950, 100)
	view := c.view
	s.down(1, x, y)
	s.move(1, x+40, y+15)
	s.move(1, x+80, y+30)
	if c.drawIn.placing == nil || c.drawIn.placing.Set() != 1 {
		t.Fatal("the drag didn't set the first point")
	}
	d, ok := c.preview()
	if !ok {
		t.Fatal("no preview")
	}
	if first := d.Points[0]; first.Time != barTime(c, 1950) {
		t.Errorf("the first point is on %v, want the bar of the touch %v", first.Time, barTime(c, 1950))
	}
	s.up(1, x+80, y+30)
	if evs := c.DrawingEvents(); len(evs) != 0 {
		t.Fatalf("lifting made %+v", evs)
	}
	if c.Tool() != "trend" || c.drawIn.placing == nil || c.drawIn.placing.Set() != 1 {
		t.Error("the tool isn't waiting for its second point")
	}
	if c.view != view {
		t.Error("the chart panned")
	}
	s.down(1, x+80, y+30)
	s.up(1, x+80, y+30)
	if a := acts(c.DrawingEvents()); !sameActs(a, []DrawAct{DrawCreated, DrawSelected, ToolDone}) {
		t.Errorf("the second tap made %v", a)
	}
}

// Two fingers zoom and pan whether a tool is armed or not, and never set a point, also when the second one
// comes a little after the first.
func TestTwoFingersNeverPlaceAPoint(t *testing.T) {
	for _, drag := range []bool{false, true} {
		s := drawScreen(t)
		c := s.c
		c.ArmTool("trend")
		spacing := c.view.Spacing
		s.down(1, 300, 200)
		s.now += 100 * time.Millisecond
		if drag {
			s.move(1, 300, 205) // under the slop: still a press that sets nothing yet
		}
		s.down(2, 400, 200)
		s.move(2, 440, 200)
		s.move(2, 480, 200)
		s.up(2, 480, 200)
		s.up(1, 300, 200)
		if c.drawIn.placing != nil && c.drawIn.placing.Set() != 0 || len(c.DrawingEvents()) != 0 {
			t.Errorf("drag %v: two fingers set a point", drag)
		}
		if c.view.Spacing <= spacing {
			t.Errorf("drag %v: the two fingers didn't zoom: %v to %v", drag, spacing, c.view.Spacing)
		}
		if c.Tool() != "trend" {
			t.Errorf("drag %v: the tool is %q", drag, c.Tool())
		}
	}
	// A point that the first finger's drag had set goes when a second finger comes, if it was the first.
	s := drawScreen(t)
	c := s.c
	c.ArmTool("trend")
	s.down(1, 300, 200)
	s.move(1, 340, 200)
	s.down(2, 400, 200)
	s.up(2, 400, 200)
	s.up(1, 340, 200)
	if c.drawIn.placing != nil && c.drawIn.placing.Set() != 0 {
		t.Error("a drag's first point stays after a second finger")
	}
}

// A second finger that lands on an axis is a second finger too: the first one's tap sets no point.
func TestAFingerOnAnAxisCancelsTheTap(t *testing.T) {
	s := drawScreen(t)
	c := s.c
	c.ArmTool("trend")
	axisX := float32(c.last.plot.Max.X)/2 + 20 // a little right of the plot, in dp
	s.down(1, 300, 200)
	s.down(2, axisX, 200)
	s.up(2, axisX, 200)
	s.up(1, 300, 200)
	if c.drawIn.placing != nil && c.drawIn.placing.Set() != 0 || len(c.DrawingEvents()) != 0 {
		t.Error("a finger on the price axis let the first finger's tap set a point")
	}
	if c.Tool() != "trend" {
		t.Errorf("the tool is %q", c.Tool())
	}
}

// horizontalLine is a drawing a whose line runs across at price 100.
func horizontalScreen(t *testing.T) (*touchScreen, float32, float32) {
	t.Helper()
	s := drawScreen(t)
	c := s.c
	c.SetDrawings([]drawings.Drawing{trend(t, "a", barTime(c, 1940), 100, barTime(c, 1980), 100, blue())}, 1)
	s.frame()
	x, y := s.dpAt(1960, 100)
	return s, x, y
}

// A tap selects a drawing within 12 dp of its line's middle, where a mouse needs 4.
func TestATapSelectsWithinTwelveDp(t *testing.T) {
	for _, c := range []struct {
		off  float32
		want bool
	}{{0, true}, {11, true}, {-11, true}, {13, false}, {-13, false}} {
		s, x, y := horizontalScreen(t)
		s.down(1, x, y+c.off)
		s.up(1, x, y+c.off)
		_, ok := s.c.Selected()
		if ok != c.want {
			t.Errorf("a tap %v dp from the line: selected %v", c.off, ok)
		}
	}
	// A mouse at 11 dp doesn't.
	s, x, y := horizontalScreen(t)
	s.r.Queue(pointer.Event{Kind: pointer.Press, Source: pointer.Mouse, Buttons: pointer.ButtonPrimary, Position: win(2*x, 2*(y+11))})
	s.frame()
	if _, ok := s.c.Selected(); ok {
		t.Error("a mouse 11 dp from the line selected it")
	}
}

// With the touch mode on, the drawing under the finger, not selected, shows no handles; a selected one does.
func TestNoHoverHandlesOnTouch(t *testing.T) {
	s, x, y := horizontalScreen(t)
	c := s.c
	c.SetDrawMode(DrawMode{Touch: true})
	s.frame()
	c.setDrawHover("a", -1) // what a hover would do
	s.frame()
	if hs := handles(c); len(hs) != 0 {
		t.Fatalf("%d handles on a drawing that isn't selected", len(hs))
	}
	s.down(1, x, y)
	s.up(1, x, y)
	if hs := handles(c); len(hs) != 2 {
		t.Errorf("%d handles on the selected drawing", len(hs))
	}
}

// A drag that starts within 16 dp of a selected drawing's handle moves the handle, and one at 17 pans.
func TestAHandleDragStartsWithinSixteenDp(t *testing.T) {
	for _, c := range []struct {
		off  float32
		want bool
	}{{15, true}, {17, false}} {
		s := drawScreen(t)
		cc := s.c
		cc.SetDrawings([]drawings.Drawing{trend(t, "a", barTime(cc, 1940), 100, barTime(cc, 1980), 104, blue())}, 1)
		cc.Select("a")
		s.frame()
		x, y := s.dpAt(1940, 100)
		view := cc.view
		s.down(1, x-c.off, y) // to the left of the first point, away from the line
		s.move(1, x-c.off-30, y+30)
		s.move(1, x-c.off-60, y+60)
		s.up(1, x-c.off-60, y+60)
		var changed bool
		for _, e := range cc.DrawingEvents() {
			changed = changed || e.Act == DrawChanged
		}
		if changed != c.want || (cc.view != view) == c.want {
			t.Errorf("a finger %v dp from the handle: handle moved %v, view changed %v", c.off, changed, cc.view != view)
		}
		if changed {
			if got := cc.draw.own.Points[0].Time; got == barTime(cc, 1940) {
				t.Errorf("the handle didn't move")
			}
		}
	}
}

// fingerOn is a finger of holdMouse's chart: an event at (x, y), in device pixels.
func fingerOn(m *mouse, k pointer.Kind, x, y float32) {
	m.r.Queue(pointer.Event{Kind: k, Source: pointer.Touch, PointerID: 1, Position: win(x, y), Time: m.now})
	m.frame()
}

// A finger held on a drawing asks for its menu, and within a finger's reach of the line, not a mouse's.
func TestALongPressOnADrawingAsksForItsMenu(t *testing.T) {
	m := holdMouse(t)
	c := m.c
	c.NewID = func() string { return "n" }
	c.SetDrawings([]drawings.Drawing{trend(t, "a", barTime(c, 1940), 100, barTime(c, 1980), 100, blue())}, 1)
	m.frame()
	x, y := m.at(1960, 100)
	y += 2 * 10 // 10 dp below the line
	c.DrawingEvents()
	fingerOn(m, pointer.Press, x, y)
	m.wait(time.Second)
	var menu bool
	for _, e := range c.DrawingEvents() {
		menu = menu || e.Act == DrawMenu && e.ID == "a"
	}
	if !menu {
		t.Error("a long press on a drawing didn't ask for its menu")
	}
	fingerOn(m, pointer.Release, x, y)
}

// A finger held on empty chart shows the values of the bar, as TradingView's touch gesture does, and no menu.
func TestALongPressOnEmptyChartIsTheHoldTip(t *testing.T) {
	m := holdMouse(t)
	c := m.c
	c.SetDrawings([]drawings.Drawing{trend(t, "a", barTime(c, 1940), 100, barTime(c, 1980), 100, blue())}, 1)
	m.frame()
	c.DrawingEvents()
	x, y := m.at(1960, 100)
	y += 2 * 60 // far from the line
	fingerOn(m, pointer.Press, x, y)
	m.wait(time.Second)
	if !c.holdTip.on {
		t.Error("no values tooltip after a long press")
	}
	for _, e := range c.DrawingEvents() {
		if e.Act == DrawMenu {
			t.Error("a menu on empty chart")
		}
	}
	fingerOn(m, pointer.Release, x, y)
}

// A tap leaves the crosshair where it was made, until the next tap elsewhere; a drag leaves none.
func TestTheCrosshairStaysAfterATap(t *testing.T) {
	s := drawScreen(t)
	c := s.c
	s.down(1, 300, 200)
	s.up(1, 300, 200)
	if !c.hovering || c.last.hover < 0 {
		t.Fatal("no crosshair after a tap")
	}
	at := c.hover
	s.frame()
	s.frame()
	if !c.hovering || c.hover != at {
		t.Error("the crosshair moved or went by itself")
	}
	s.down(1, 400, 150)
	if c.hovering {
		t.Error("the crosshair stays under a new press")
	}
	s.up(1, 400, 150)
	if !c.hovering || c.hover == at {
		t.Errorf("the crosshair is %v after a tap at 400,150", c.hover)
	}
	s.down(1, 400, 150)
	s.move(1, 450, 150)
	s.up(1, 450, 150)
	if c.hovering {
		t.Error("a drag left a crosshair")
	}
}
