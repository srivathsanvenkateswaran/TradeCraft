package chart

import (
	"image"
	"math"
	"testing"
	"time"

	"gioui.org/f32"
	"gioui.org/io/input"
	"gioui.org/io/pointer"
	"gioui.org/op"

	"tradecraft/internal/desktop/chart/scale"
)

// touchScreen is a chart with fingers on it, at 2× as layoutFrame has it. Positions are in dp of the chart.
type touchScreen struct {
	c   *Chart
	r   input.Router
	ops op.Ops
	now time.Duration
}

func newTouchScreen() *touchScreen {
	s := &touchScreen{c: testChart()}
	s.frame()
	return s
}

func (s *touchScreen) frame() { layoutFrame(s.c, &s.r, &s.ops) }

// touch queues an event of the finger id and lays out a frame.
func (s *touchScreen) touch(kind pointer.Kind, id pointer.ID, x, y float32) {
	s.now += 16 * time.Millisecond
	s.r.Queue(pointer.Event{Kind: kind, Source: pointer.Touch, PointerID: id, Position: win(2*x, 2*y), Time: s.now})
	s.frame()
}

func (s *touchScreen) down(id pointer.ID, x, y float32) { s.touch(pointer.Press, id, x, y) }
func (s *touchScreen) move(id pointer.ID, x, y float32) { s.touch(pointer.Move, id, x, y) }
func (s *touchScreen) up(id pointer.ID, x, y float32)   { s.touch(pointer.Release, id, x, y) }

// bar is the bar at x, with its fraction.
func (s *touchScreen) bar(x float64) float64 { return s.c.view.FloatIndex(x) }

func nearly(a, b float64) bool { return math.Abs(a-b) < 1e-4 }

// One finger drags as the mouse does: the bars follow it, and the prices too with auto scale off. There is
// no crosshair under a finger.
func TestOneFingerDrags(t *testing.T) {
	s := newTouchScreen()
	c := s.c
	c.SetAutoScale(false)
	prices, at := *c.manual, s.bar(300)
	s.down(1, 300, 200)
	s.move(1, 350, 230)
	s.move(1, 400, 260)
	if got := s.bar(400); !nearly(got, at) {
		t.Errorf("the bar under the finger was %v and is %v", at, got)
	}
	if *c.manual == prices {
		t.Error("the prices didn't follow the finger")
	}
	if c.hovering || c.last.hover >= 0 {
		t.Error("a crosshair under the finger")
	}
	s.up(1, 400, 260)
	view := c.view
	s.move(1, 450, 260) // a screen that says where a finger is above it
	if c.view != view {
		t.Error("the chart follows a finger that isn't down")
	}

	// The same way as with the mouse.
	m := newTouchScreen()
	m.c.SetAutoScale(false)
	for _, e := range []pointer.Event{
		{Kind: pointer.Press, Position: win(600, 400), Buttons: pointer.ButtonPrimary},
		{Kind: pointer.Move, Position: win(700, 460), Buttons: pointer.ButtonPrimary},
		{Kind: pointer.Move, Position: win(800, 520), Buttons: pointer.ButtonPrimary},
	} {
		m.r.Queue(e)
		m.frame()
	}
	if m.c.view != c.view || *m.c.manual != *c.manual {
		t.Errorf("the finger made %+v and %v, the mouse %+v and %v", c.view, *c.manual, m.c.view, *m.c.manual)
	}
}

// A finger that comes down where the mouse has its crosshair takes that away.
func TestAFingerHidesTheMousesCrosshair(t *testing.T) {
	s := newTouchScreen()
	s.r.Queue(pointer.Event{Kind: pointer.Move, Position: win(600, 400)})
	s.frame()
	if s.c.last.hover < 0 {
		t.Fatal("no crosshair at the mouse")
	}
	s.down(0, 350, 200) // Gio's number for the first finger is the mouse's
	s.move(0, 400, 200)
	if s.c.last.hover >= 0 {
		t.Error("the crosshair is still there")
	}
}

// Two fingers that go apart zoom in by as much, around their middle. Gio reports one finger after the
// other, and the first one's step alone moves the middle too.
func TestTwoFingersZoom(t *testing.T) {
	s := newTouchScreen()
	spacing, at := s.c.view.Spacing, s.bar(300)
	s.down(1, 200, 200)
	s.down(2, 400, 200)
	if s.c.view.Spacing != spacing || !nearly(s.bar(300), at) {
		t.Fatal("two fingers that came down changed the view")
	}
	s.move(1, 100, 200)
	s.move(2, 500, 200)
	if got := s.c.view.Spacing; !nearly(got, 2*spacing) {
		t.Errorf("the spacing is %v, want twice %v", got, spacing)
	}
	if got := s.bar(300); !nearly(got, at) {
		t.Errorf("the bar in the fingers' middle was %v and is %v", at, got)
	}
	// And back, with the fingers above each other: the distance counts, not its direction.
	s.move(1, 300, 100)
	s.move(2, 300, 300)
	if got := s.c.view.Spacing; !nearly(got, spacing) {
		t.Errorf("fingers as far apart as at the start: the spacing is %v, want %v", got, spacing)
	}
	if s.c.last.hover >= 0 {
		t.Error("a crosshair under two fingers")
	}
}

// Fingers that meet in one point and part again leave the chart with a view.
func TestTwoFingersInOnePoint(t *testing.T) {
	s := newTouchScreen()
	spacing := s.c.view.Spacing
	s.down(1, 250, 200)
	s.down(2, 350, 200)
	s.move(1, 300, 200)
	s.move(2, 300, 200)
	if v := s.c.view; !(v.Spacing >= scale.MinSpacing && v.Spacing < spacing) {
		t.Fatalf("the spacing is %v", v.Spacing)
	}
	s.move(1, 300, 200)
	s.move(2, 310, 200)
	if v := s.c.view; math.IsNaN(v.RightOffset) || !(v.Spacing < spacing) {
		t.Fatalf("the view is %+v", v)
	}
}

// Two fingers that move together do nothing, as on tradingview.com: they zoom around the middle they came
// down with, and don't pan. Gio reports one after the other, so the first one's step changes the distance
// and the second one's changes it back, also where the spacing is at its end.
func TestTwoFingersDontPan(t *testing.T) {
	for _, spacing := range []float64{0, scale.MinSpacing, 1e6} {
		s := newTouchScreen()
		c := s.c
		if spacing != 0 {
			c.view.Spacing = spacing
			c.view.SetWidth(c.view.Width) // within its limits
			s.frame()
		}
		c.SetAutoScale(false)
		view, prices := c.view, *c.manual
		s.down(1, 200, 200)
		s.down(2, 400, 200)
		for i := range 8 {
			d := float32(i+1) * 10
			s.move(1, 200+d, 200+d)
			s.move(2, 400+d, 200+d)
		}
		if !nearly(c.view.Spacing, view.Spacing) || !nearly(c.view.RightOffset, view.RightOffset) {
			t.Errorf("the view was %+v and is %+v", view, c.view)
		}
		if *c.manual != prices {
			t.Error("the prices followed the fingers")
		}
	}
}

// When one of two fingers lifts, the other goes on dragging from where it is, whichever it was. A third
// one waits until it is one of two.
func TestLiftingOneFingerGoesOnDragging(t *testing.T) {
	for _, lift := range []pointer.ID{1, 2} {
		s := newTouchScreen()
		pos := map[pointer.ID]float32{1: 200, 2: 400}
		s.down(1, 200, 200)
		s.down(2, 400, 200)
		s.move(1, 150, 200)
		pos[1] = 150
		view := s.c.view
		s.up(lift, pos[lift], 200)
		if s.c.view != view {
			t.Fatalf("lifting finger %d moved the chart", lift)
		}
		stay := 3 - lift
		x, at := pos[stay], s.bar(float64(pos[stay]))
		s.move(stay, x+40, 200)
		if s.c.view.Spacing != view.Spacing || !nearly(s.bar(float64(x+40)), at) {
			t.Errorf("after finger %d lifted, the bar under the other was %v and is %v", lift, at, s.bar(float64(x+40)))
		}
		s.up(stay, x+40, 200)
		if len(s.c.fingers) != 0 {
			t.Errorf("%d fingers left", len(s.c.fingers))
		}
	}

	s := newTouchScreen()
	s.down(1, 200, 200)
	s.down(2, 400, 200)
	s.down(3, 300, 300)
	view := s.c.view
	s.move(3, 350, 300)
	if s.c.view != view {
		t.Error("a third finger moved the chart")
	}
	s.up(1, 200, 200)
	s.move(3, 375, 300)
	if s.c.view.Spacing == view.Spacing {
		t.Error("with the first finger gone the other two don't zoom")
	}
}

// A finger whose release never comes doesn't count for ever: after a touchcancel, which Gio passes on
// without saying whose, and when a modal dialog opened while it was down. Nor does it keep an axis.
func TestFingersThatAreTakenAway(t *testing.T) {
	s := newTouchScreen()
	s.down(1, 200, 200)
	s.down(2, 400, 200)
	s.r.Queue(pointer.Event{Kind: pointer.Cancel, Source: pointer.Touch})
	s.frame()
	one := func(when string, id pointer.ID) {
		t.Helper()
		spacing, at := s.c.view.Spacing, s.bar(300)
		s.down(id, 300, 200)
		s.move(id, 340, 200)
		if s.c.view.Spacing != spacing || !nearly(s.bar(340), at) {
			t.Errorf("%s, one finger zooms or doesn't drag", when)
		}
	}
	one("after a cancel", 3)

	s.ops.Reset() // a frame with the chart disabled, as the shell lays it out under a modal dialog
	gtx := testContext()
	gtx.Ops, gtx.Source = &s.ops, s.r.Source()
	s.c.Layout(gtx.Disabled())
	s.r.Frame(&s.ops)
	s.touch(pointer.Release, 3, 340, 200)
	one("after a modal dialog", 4)
	s.up(4, 340, 200)

	s.c.view.Spacing = 20
	s.frame()
	y := float32(s.c.last.timeAxis().Min.Y+s.c.last.timeAxis().Max.Y) / 4
	s.down(5, 500, y)
	s.ops.Reset()
	s.c.Layout(gtx.Disabled())
	s.r.Frame(&s.ops)
	s.up(5, 500, y)
	s.down(6, 500, y)
	s.move(6, 400, y)
	if s.c.view.Spacing <= 20 {
		t.Error("a finger that was lifted under a dialog still has the axis")
	}
}

// A tap is a click: on the plot while the chart waits for a pick, and on the legend's title.
func TestATapIsAClick(t *testing.T) {
	s := newTouchScreen()
	c := s.c
	c.PickBar(true)
	s.down(1, 300, 200)
	s.up(1, 302, 201)
	if at, ok := c.PickedBar(); !ok || at != c.disp.bars[c.view.IndexAt(302)].Time {
		t.Errorf("a tap picked %v %v", at, ok)
	}

	// A drag and a pinch pick nothing, and the chart goes on waiting.
	c.PickBar(true)
	s.down(1, 300, 200)
	s.move(1, 340, 200)
	s.up(1, 340, 200)
	s.down(1, 300, 200)
	s.down(2, 400, 200)
	s.up(2, 400, 200)
	s.up(1, 300, 200)
	if _, ok := c.PickedBar(); ok || !c.PickingBar() {
		t.Error("a drag or two fingers picked a bar")
	}
	c.PickBar(false)

	title := image.Rectangle{}
	for _, h := range c.leg.hits {
		if h.act == ActTitle {
			title = h.r
		}
	}
	if title.Empty() {
		t.Fatal("no title in the legend")
	}
	p := f32.Pt(float32(title.Min.X+title.Max.X)/4, float32(title.Min.Y+title.Max.Y)/4)
	s.down(1, p.X, p.Y)
	s.up(1, p.X, p.Y)
	if ev := c.LegendEvents(); len(ev) != 1 || ev[0].Act != ActTitle {
		t.Errorf("a tap on the title reported %v", ev)
	}
}

// A finger stretches an axis as the mouse does, and a double tap resets it. Fingers are less exact than a
// mouse: the second tap can be further from the first. A second finger on an axis does nothing.
func TestAFingerOnAnAxis(t *testing.T) {
	s := newTouchScreen()
	c := s.c
	c.view.Spacing = 20
	s.frame()
	y := float32(c.last.timeAxis().Min.Y+c.last.timeAxis().Max.Y) / 4
	s.down(1, 500, y)
	s.move(1, 400, y)
	wide := c.view.Spacing
	if wide <= 20 {
		t.Fatalf("a drag along the time axis left the spacing at %v", wide)
	}
	s.down(2, 200, y)
	s.move(2, 100, y)
	s.up(2, 100, y)
	if c.view.Spacing != wide {
		t.Errorf("a second finger changed the spacing from %v to %v", wide, c.view.Spacing)
	}
	s.move(1, 300, y)
	if c.view.Spacing <= wide {
		t.Error("the first finger doesn't go on")
	}
	s.up(1, 300, y)

	s.down(1, 300, y)
	s.up(1, 300, y)
	s.down(1, 318, y)
	s.up(1, 318, y)
	if c.view.Spacing != scale.DefaultSpacing {
		t.Errorf("after a double tap the spacing is %v, want %v", c.view.Spacing, float64(scale.DefaultSpacing))
	}
}

// A finger ends a drag of the mouse's, whose release Gio gives to the finger: they have the same number. A
// later drag of an axis pans nothing.
func TestAFingerEndsTheMousesDrag(t *testing.T) {
	s := newTouchScreen()
	s.r.Queue(pointer.Event{Kind: pointer.Press, Buttons: pointer.ButtonPrimary, Position: win(600, 400)})
	s.frame()
	s.down(0, 350, 200)
	s.up(0, 350, 200)
	s.axisOnly(t)
}

// A modal dialog that opens while the mouse drags ends that, too: the chart never hears of the release. Nor
// is the press still a pick.
func TestAModalDialogEndsTheMousesDrag(t *testing.T) {
	s := newTouchScreen()
	s.c.PickBar(true)
	s.r.Queue(pointer.Event{Kind: pointer.Press, Buttons: pointer.ButtonPrimary, Position: win(600, 400)})
	s.frame()
	s.ops.Reset()
	gtx := testContext()
	gtx.Ops, gtx.Source = &s.ops, s.r.Source()
	s.c.Layout(gtx.Disabled())
	s.r.Queue(pointer.Event{Kind: pointer.Release, Position: win(600, 400)})
	s.r.Frame(&s.ops)
	if s.c.pick.pressed {
		t.Error("the press can still be a pick")
	}
	s.c.PickBar(false)
	s.axisOnly(t)
}

// axisOnly drags the time axis with the mouse and checks that this pans nothing.
func (s *touchScreen) axisOnly(t *testing.T) {
	t.Helper()
	c := s.c
	c.Pan(400)
	s.frame()
	y := float32(c.last.timeAxis().Min.Y+c.last.timeAxis().Max.Y) / 2
	view := c.view
	for _, e := range []pointer.Event{
		{Kind: pointer.Press, Buttons: pointer.ButtonPrimary, Position: win(800, y)},
		{Kind: pointer.Move, Buttons: pointer.ButtonPrimary, Position: win(700, y)},
		{Kind: pointer.Release, Position: win(700, y)},
	} {
		s.r.Queue(e)
		s.frame()
	}
	if c.view.Spacing <= view.Spacing || c.view.RightOffset != view.RightOffset {
		t.Errorf("a drag of the time axis: the view was %+v and is %+v", view, c.view)
	}
}
