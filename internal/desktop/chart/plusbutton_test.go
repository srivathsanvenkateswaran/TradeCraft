package chart

import (
	"image"
	"testing"

	"gioui.org/io/pointer"

	"tradecraft/internal/desktop/theme"
)

// plusMouse is a mouse on a chart with Trendline a and the plus button on.
func plusMouse(t *testing.T) *mouse {
	t.Helper()
	m := selectMouse(t)
	m.c.PlusButton = true
	m.frame()
	return m
}

// The box is level with the pointer, its middle at the pointer's height and its right edge on the pane's; it
// is 21 × 21 dp with a ring of radius 7 and a plus of 8 × 8 in it (24.8).
func TestThePlusButtonFollowsThePointer(t *testing.T) {
	m := plusMouse(t)
	c := m.c
	for _, y := range []float32{200, 300, 451} {
		m.hover(400, y)
		b, size := c.plus.box, c.last.px(21)
		if b.Dx() != size || b.Dy() != size || b.Max.X != c.last.plot.Max.X {
			t.Errorf("with the pointer at %v the box is %v, the plot ends at %d", y, b, c.last.plot.Max.X)
		}
		if mid := float32(b.Min.Y+b.Max.Y) / 2; mid < y-0.5 || mid > y+0.5 {
			t.Errorf("the box's middle is at %v, the pointer at %v", mid, y)
		}
	}
}

// Its parts: the box's left corners have a radius of 2, the ring a radius of 7 and the plus is 8 × 8 with lines
// of 1 dp, at 1× and 2×; in the crosshair's label colour, #303030 dark and #000 light (24.8, 30.8). The pixels
// are TestThePlusButtonPixels'.
func TestThePlusButtonMeasures(t *testing.T) {
	for _, ratio := range []float32{1, 2} {
		c := testChart()
		c.PlusButton = true
		var r = newMouseAt(c, ratio)
		r.hover(400*ratio, 300*ratio)
		p := c.plus
		px := func(dp float64) int { return int(dp * float64(ratio)) }
		if p.box.Dx() != px(21) || p.ring != px(7) || p.cross != px(8) || p.line != px(1) || p.radius != px(2) {
			t.Errorf("at %v×: the box %v, the ring %d, the plus %d, its line %d, the corners %d", ratio, p.box, p.ring, p.cross, p.line, p.radius)
		}
		if p.fill != c.Theme.CrosshairLabel {
			t.Errorf("at %v×: the box is %v", ratio, p.fill)
		}
	}
	if Dark.CrosshairLabel != theme.Hex("#303030") || Light.CrosshairLabel != theme.Hex("#000000") {
		t.Errorf("the crosshair's label is %v dark and %v light", Dark.CrosshairLabel, Light.CrosshairLabel)
	}
}

// newMouseAt is a mouse on c laid out at ratio device pixels per dp.
func newMouseAt(c *Chart, ratio float32) *mouse {
	m := &mouse{c: c, gtx: testContext(), now: 3600e9}
	m.gtx.Metric.PxPerDp, m.gtx.Metric.PxPerSp = ratio, ratio
	m.frame()
	return m
}

// It isn't there with the tick off, in an indicator's pane, or with the arrow cursor, which has no horizontal
// line.
func TestNoPlusButtonWhenOff(t *testing.T) {
	m := selectMouse(t)
	m.hover(400, 300)
	if m.c.plus.on {
		t.Errorf("off, the button is at %v", m.c.plus.box)
	}
}

func TestNoPlusButtonInAnIndicatorPane(t *testing.T) {
	m := plusMouse(t)
	c := m.c
	c.SetStudies([]Study{rsiStudy(2000, 1)})
	m.frame()
	p := c.last.panes[0].rect
	m.hover(400, float32(p.Min.Y+p.Dy()/2))
	if c.plus.on {
		t.Errorf("in RSI's pane the button is at %v", c.plus.box)
	}
}

func TestNoPlusButtonWithTheArrowCursor(t *testing.T) {
	m := plusMouse(t)
	m.c.SetCursor(CursorArrow)
	m.hover(400, 300)
	if m.c.plus.on {
		t.Errorf("with the arrow the button is at %v", m.c.plus.box)
	}
	m.c.SetCursor(CursorVLine)
	m.hover(400, 310)
	if m.c.plus.on {
		t.Errorf("with the vertical line alone the button is at %v", m.c.plus.box)
	}
}

// A click on it asks for a line at its price: PlusClicked with that price and the button's middle. The view
// doesn't pan, the drawing under it isn't hit, and the selection stays.
func TestAClickOnThePlusButton(t *testing.T) {
	m := plusMouse(t)
	c := m.c
	m.hover(400, 300)
	b := c.plus.box
	c.DrawingEvents()
	off := c.RightOffset()
	x, y := float32(b.Min.X+b.Max.X)/2, float32(b.Min.Y+b.Max.Y)/2
	m.hover(x, y)
	m.send(pointer.Press, pointer.ButtonPrimary, x, y)
	m.send(pointer.Move, pointer.ButtonPrimary, x-40, y+30)
	if c.RightOffset() != off {
		t.Error("a drag from the button panned the chart")
	}
	m.send(pointer.Move, pointer.ButtonPrimary, x, y)
	m.send(pointer.Release, 0, x, y)
	evs := c.DrawingEvents()
	if len(evs) != 1 || evs[0].Act != PlusClicked {
		t.Fatalf("the events are %+v", evs)
	}
	f := &c.last
	if want := f.ps.Price(float64(b.Min.Y+b.Max.Y) / 2 / f.ratio); evs[0].Price != want || evs[0].At != image.Pt(b.Max.X-1, (b.Min.Y+b.Max.Y)/2) {
		t.Errorf("the event is at %v for %v, want %v", evs[0].At, evs[0].Price, want)
	}
	if c.RightOffset() != off {
		t.Error("the press panned the chart")
	}
	// A press let go beside it asks for nothing.
	m.send(pointer.Press, pointer.ButtonPrimary, x, y)
	m.send(pointer.Release, 0, x-200, y)
	if evs := c.DrawingEvents(); len(evs) != 0 {
		t.Errorf("a press let go beside it: %+v", evs)
	}
}

// A drawing under the button isn't hit by a press on it: a Horizontal line runs across the pane, under it.
func TestThePlusButtonCoversADrawing(t *testing.T) {
	m := plusMouse(t)
	c := m.c
	c.SetDrawings(append(c.draw.saved, level(t, "h", "hline", barTime(c, 1950), 101)), 2)
	m.frame()
	_, y := m.at(1950, 101)
	m.hover(400, y)
	if c.drawIn.hoverID != "h" {
		t.Fatalf("the pointer on the line beside the button is on %q", c.drawIn.hoverID)
	}
	x := float32(c.last.plot.Max.X - 10)
	m.hover(x, y)
	if !c.plus.on || c.drawIn.hoverID != "" {
		t.Fatalf("on the button: it is on %v, the pointer on drawing %q", c.plus.on, c.drawIn.hoverID)
	}
	c.DrawingEvents()
	m.click(x, y)
	evs := c.DrawingEvents()
	if len(evs) != 1 || evs[0].Act != PlusClicked {
		t.Errorf("a click on the button over the line: %+v", evs)
	}
	if sel, ok := c.Selected(); ok {
		t.Errorf("the click selected %q", sel)
	}
}

// Under the pointer the box lightens, #636363 dark and #555555 light, with the hand for the pointer (30.12).
func TestThePlusButtonUnderThePointer(t *testing.T) {
	for _, th := range []Theme{Dark, Light} {
		m := plusMouse(t)
		c := m.c
		c.Theme = th
		m.hover(400, 300)
		if c.plus.fill != th.CrosshairLabel {
			t.Errorf("%s: away from it the box is %v", th.Tokens.Name, c.plus.fill)
		}
		b := c.plus.box
		m.hover(float32(b.Min.X+b.Max.X)/2, 300)
		m.frame()
		want := map[bool]string{true: "#636363", false: "#555555"}[th.Tokens.Name == Dark.Tokens.Name]
		if c.plus.fill != theme.Hex(want) || m.r.Cursor() != pointer.CursorPointer {
			t.Errorf("%s: under the pointer the box is %v, the pointer %v; want %s and the hand", th.Tokens.Name, c.plus.fill, m.r.Cursor(), want)
		}
	}
}
