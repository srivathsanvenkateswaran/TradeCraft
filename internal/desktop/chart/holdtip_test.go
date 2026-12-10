package chart

import (
	"math"
	"testing"
	"time"

	"gioui.org/io/pointer"

	"tradecraft/internal/desktop/chart/scale"
	"tradecraft/internal/desktop/drawings"
)

// holdMouse is a mouse on a chart with the values tooltip on, whose frames are at a time the test moves.
func holdMouse(t *testing.T) *mouse {
	t.Helper()
	m := navMouse(t)
	m.c.NavButtons = false
	m.c.HoldTip = true
	m.frame()
	return m
}

// hold presses the primary button at (x, y) and keeps it there for d.
func (m *mouse) hold(x, y float32, d time.Duration) {
	m.hover(x, y)
	m.press(x, y)
	m.wait(d)
}

// A press held still for 700 ms shows the box: 233 dp wide, its left 12 dp right of the pointer and its middle
// level with it, with the bar's open, high, low, close, change and volume as the legend writes them (30.8).
func TestAHoldShowsTheValues(t *testing.T) {
	m := holdMouse(t)
	c := m.c
	x, y := float32(600), float32(300)
	m.hold(x, y, 696*time.Millisecond) // the window's first hold: 697 ms (30.8)
	if c.holdTip.on {
		t.Fatal("the box shows before 700 ms")
	}
	m.wait(2 * time.Millisecond)
	if !c.holdTip.on {
		t.Fatal("no box after 700 ms")
	}
	f := &c.last
	b := c.holdTip.box
	if b.Dx() != f.px(233) || b.Dy() != f.px(164) || b.Min.X != int(x)+f.px(12) || math.Abs(float64(b.Min.Y+b.Max.Y)/2-float64(y)) > 1 {
		t.Errorf("the box is %v for the pointer at %v, %v", b, x, y)
	}
	i := f.view.IndexAt(float64(x) / f.ratio)
	bar := c.disp.bars[i]
	conv := scale.Conv{Fixed: true, Decimals: f.decimals}
	want := [holdRows][2]string{
		{"Open", conv.PriceLabel(bar.Open)}, {"High", conv.PriceLabel(bar.High)}, {"Low", conv.PriceLabel(bar.Low)},
		{"Close", conv.PriceLabel(bar.Close)}, {"Change", conv.FormatChange(c.disp.bars[i-1].Close, bar.Close)},
		{"Vol", scale.FormatVolume(bar.Volume)},
	}
	if c.holdTip.rows != want {
		t.Errorf("the rows are %q, want %q", c.holdTip.rows, want)
	}
	if c.holdTip.valueColor != c.barColor(f, i) {
		t.Errorf("the values are %v, the bar %v", c.holdTip.valueColor, c.barColor(f, i))
	}
}

// A short press shows nothing.
func TestAShortPressShowsNothing(t *testing.T) {
	m := holdMouse(t)
	m.hold(600, 300, 300*time.Millisecond)
	m.release(600, 300)
	m.wait(time.Second)
	if m.c.holdTip.on {
		t.Error("a short press showed the box")
	}
}

// A move further than a click's slop before the delay is a pan, and shows nothing.
func TestAMoveBeforeTheDelayIsAPan(t *testing.T) {
	m := holdMouse(t)
	c := m.c
	off := c.RightOffset()
	m.hold(600, 300, 200*time.Millisecond)
	m.drag(660, 300)
	m.wait(time.Second)
	if c.holdTip.on || c.RightOffset() == off {
		t.Errorf("a move before the delay: the box %v, the offset %v (%v before)", c.holdTip.on, c.RightOffset(), off)
	}
}

// While held the box follows the pointer and shows the bar under it, and the chart doesn't pan.
func TestTheBoxFollowsWhileHeld(t *testing.T) {
	m := holdMouse(t)
	c := m.c
	m.hold(600, 300, time.Second)
	off := c.RightOffset()
	first := c.holdTip.rows
	m.drag(300, 200)
	b := c.holdTip.box
	if !c.holdTip.on || b.Min.X != 300+c.last.px(12) || c.RightOffset() != off {
		t.Errorf("after a move the box is %v (%v), the offset %v (%v before)", b, c.holdTip.on, c.RightOffset(), off)
	}
	if c.holdTip.rows == first {
		t.Error("the box shows the first bar still")
	}
}

// It goes at the release.
func TestTheBoxGoesAtTheRelease(t *testing.T) {
	m := holdMouse(t)
	m.hold(600, 300, time.Second)
	m.release(600, 300)
	if m.c.holdTip.on {
		t.Error("the box stayed after the release")
	}
}

// The switch off: nothing shows.
func TestNoHoldTipWhenSwitchedOff(t *testing.T) {
	m := holdMouse(t)
	m.c.HoldTip = false
	m.hold(600, 300, time.Second)
	if m.c.holdTip.on {
		t.Error("the box shows with the switch off")
	}
}

// A press with a tool armed sets a point and shows nothing.
func TestNoHoldTipWhileAToolIsArmed(t *testing.T) {
	m := holdMouse(t)
	m.c.ArmTool("trend")
	m.hold(600, 300, time.Second)
	if m.c.holdTip.on {
		t.Error("the box shows with a tool armed")
	}
}

// Holding asks for one frame at the end of the delay; the box asks for none after it.
func TestTheHoldAsksForOneTimedFrame(t *testing.T) {
	m := holdMouse(t)
	c := m.c
	start := m.gtx.Now
	m.hover(600, 300)
	m.press(600, 300)
	if at, ok := c.NextFrame(); !ok || at != start.Add(holdFirstDelay) {
		t.Errorf("after the press the next frame is at %v (%v), want %v", at, ok, start.Add(holdFirstDelay))
	}
	m.wait(time.Second)
	m.frame()
	if _, ok := c.NextFrame(); ok || !c.holdTip.on {
		t.Errorf("with the box shown the chart asks for a frame %v, the box %v", ok, c.holdTip.on)
	}
}

// A finger held still does the same.
func TestAFingersHoldShowsTheValues(t *testing.T) {
	m := holdMouse(t)
	c := m.c
	finger := func(k pointer.Kind, x, y float32) {
		m.r.Queue(pointer.Event{Kind: k, Source: pointer.Touch, PointerID: 1, Position: win(x, y), Time: m.now})
		m.frame()
	}
	off := c.RightOffset()
	finger(pointer.Press, 600, 300)
	m.wait(time.Second)
	if !c.holdTip.on {
		t.Fatal("a finger's hold shows no box")
	}
	finger(pointer.Move, 400, 300)
	if c.RightOffset() != off || c.holdTip.box.Min.X != 400+c.last.px(12) {
		t.Errorf("the finger moved: offset %v, the box %v", c.RightOffset(), c.holdTip.box)
	}
	finger(pointer.Release, 400, 300)
	if c.holdTip.on {
		t.Error("the box stayed after the finger lifted")
	}
}

// A finger held on a drawing opens the drawing's menu (PR 5), and a locked drawing, which the finger doesn't drag,
// shows no values tooltip besides: one thing answers the hold, the drawing on top (P). A mouse press held on a
// drawing shows none either.
func TestAHoldOnADrawingShowsNoValues(t *testing.T) {
	m := holdMouse(t)
	c := m.c
	d := trend(t, "a", barTime(c, 1940), 100, barTime(c, 1980), 104, blue())
	d.Raw.Locked = new(true)
	c.SetDrawings([]drawings.Drawing{d}, 1)
	m.frame()
	x0, y0 := m.at(1940, 100)
	x1, y1 := m.at(1980, 104)
	x, y := (x0+x1)/2, (y0+y1)/2
	c.DrawingEvents()
	m.r.Queue(pointer.Event{Kind: pointer.Press, Source: pointer.Touch, PointerID: 1, Position: win(x, y), Time: m.now})
	m.frame()
	m.wait(time.Second)
	menu := false
	for _, e := range c.DrawingEvents() {
		menu = menu || e.Act == DrawMenu
	}
	if !menu || c.holdTip.on {
		t.Errorf("a finger held on a locked drawing: its menu %v, the values tooltip %v", menu, c.holdTip.on)
	}
	m.r.Queue(pointer.Event{Kind: pointer.Release, Source: pointer.Touch, PointerID: 1, Position: win(x, y), Time: m.now})
	m.frame()
	m.hold(x, y, time.Second)
	if c.holdTip.on {
		t.Error("a mouse press held on a locked drawing shows the values tooltip")
	}
}

// After the window's first hold the box shows 404 ms after the press (30.12: 403 to 409 ms; 30.8's 697 ms was a
// first press).
func TestALaterHoldShowsAfter404ms(t *testing.T) {
	m := holdMouse(t)
	c := m.c
	m.hold(600, 300, time.Second)
	m.release(600, 300)
	m.hold(500, 300, 403*time.Millisecond)
	if c.holdTip.on {
		t.Fatal("a second hold shows the box before 404 ms")
	}
	m.wait(2 * time.Millisecond)
	if !c.holdTip.on {
		t.Error("a second hold shows no box after 404 ms")
	}
}

// Any move of the mouse during the delay ends the wait, even one to the same place (30.12: 0 px).
func TestAnyMoveCancelsTheHold(t *testing.T) {
	for _, d := range []float32{0, 1} {
		m := holdMouse(t)
		c := m.c
		m.hold(600, 300, 150*time.Millisecond)
		m.drag(600+d, 300)
		m.wait(time.Second)
		if c.holdTip.on {
			t.Errorf("a move of %v px during the delay shows the box", d)
		}
	}
}

// A finger may move a tap's slop during the delay (P: TradingView's wasn't measured), and the chart doesn't pan
// meanwhile.
func TestAFingersHoldDoesntPanDuringTheDelay(t *testing.T) {
	m := holdMouse(t)
	c := m.c
	finger := func(k pointer.Kind, x, y float32) {
		m.r.Queue(pointer.Event{Kind: k, Source: pointer.Touch, PointerID: 1, Position: win(x, y), Time: m.now})
		m.frame()
	}
	off := c.RightOffset()
	finger(pointer.Press, 600, 300)
	finger(pointer.Move, 610, 300)
	if c.RightOffset() != off {
		t.Errorf("the finger moved 10 px during the delay and the chart panned: %v to %v", off, c.RightOffset())
	}
	m.wait(time.Second)
	if !c.holdTip.on {
		t.Error("a finger moved within the slop shows no box")
	}
}

// Near the window's right edge the box stays inside it (P: TradingView's at its edge wasn't measured; at 800 of
// 1280 it opened to the right, over the price axis).
func TestTheBoxStaysInTheWindow(t *testing.T) {
	m := holdMouse(t)
	c := m.c
	m.hold(float32(c.last.plot.Max.X-20), 300, time.Second)
	if b := c.holdTip.box; !c.holdTip.on || b.Max.X > c.last.size.X {
		t.Errorf("the box is at %v in a chart %d wide", b, c.last.size.X)
	}
}
