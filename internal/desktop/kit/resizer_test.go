package kit

import (
	"image"
	"testing"

	"gioui.org/io/key"
	"gioui.org/io/pointer"
	"gioui.org/layout"
	"gioui.org/op"

	"tradecraft/internal/desktop/kit/kittest"
	"tradecraft/internal/desktop/theme"
)

// The cases of quant-terminal/test/resize.test.js with its bottom panel's limits, and the same four with
// the side panel's as measured on tradingview.com. The JavaScript rounds a size with a fraction (260.6 is
// 261); sizes here are whole dp.
func TestClampSize(t *testing.T) {
	bottom := Limits{Min: 120, KeepRest: 160, Fallback: 320}
	side := Limits{Min: 200, KeepRest: 346, Fallback: 300}
	for _, tc := range []struct {
		name            string
		size, available int
		l               Limits
		want            int
	}{
		{"inside the range", 400, 900, bottom, 400},
		{"under the least", 50, 900, bottom, 120},
		{"a wide window caps at the greatest", 880, 900, bottom, 740},
		{"a window too small for both", 500, 200, bottom, 120},
		{"side: inside the range", 400, 1280, side, 400},
		{"side: under the least", 50, 1280, side, 200},
		{"side: the greatest leaves the rest its share", 1200, 1280, side, 934},
		{"side: a window too narrow for both", 500, 400, side, 200},
		{"side: exactly the greatest", 934, 1280, side, 934},
		{"side: nothing asked for", 0, 1280, side, 200},
	} {
		if got := ClampSize(tc.size, tc.available, tc.l); got != tc.want {
			t.Errorf("%s: ClampSize(%d, %d) = %d, want %d", tc.name, tc.size, tc.available, got, tc.want)
		}
	}
}

// resizerWindow is a window with a panel at its right edge (or, for a vertical strip, its bottom edge)
// and the strip on the panel's inner edge: 5 dp, of which 3 are outside the panel.
type resizerWindow struct {
	w        *kittest.Window
	r        *Resizer
	scale    float32
	size     int // the panel's, in dp
	changes  int
	releases int
}

func newResizerWindow(t *testing.T, scale float32, vertical bool, size int) *resizerWindow {
	rw := &resizerWindow{scale: scale, size: size}
	rw.r = &Resizer{Vertical: vertical, Limits: Limits{Min: 200, KeepRest: 346, Fallback: 300}}
	rw.w = kittest.New(t, image.Pt(int(1280*scale), int(800*scale)), scale, func(gtx layout.Context) {
		window := gtx.Constraints.Max
		room := window.X
		if vertical {
			room = window.Y
		}
		newSize, changed, released := rw.r.Update(gtx, rw.size, int(float32(room)/scale))
		rw.size = newSize
		if changed {
			rw.changes++
		}
		if released {
			rw.releases++
		}
		edge := room - gtx.Dp(3) - int(float32(rw.size)*scale)
		at, strip := image.Pt(edge, 0), image.Pt(gtx.Dp(5), window.Y)
		if vertical {
			at, strip = image.Pt(0, edge), image.Pt(window.X, gtx.Dp(5))
		}
		defer op.Offset(at).Push(gtx.Ops).Pop()
		gtx.Constraints = layout.Exact(strip)
		rw.r.Add(gtx)
	})
	return rw
}

// strip is the middle of the strip along the drag, in device pixels.
func (rw *resizerWindow) strip() float32 {
	room := float32(1280)
	if rw.r.Vertical {
		room = 800
	}
	return (room - float32(rw.size) - 1) * rw.scale
}

// drag drags the strip by dp along its axis, in steps, and reports how many releases there were before
// the button came up.
func (rw *resizerWindow) drag(dp float32, steps int) (releasesBefore int) {
	from := rw.strip()
	to := from + dp*rw.scale
	if rw.r.Vertical {
		rw.w.Move(300*rw.scale, from)
		rw.w.Send(mouseDown(300*rw.scale, from))
		for i := 1; i <= steps; i++ {
			rw.w.Send(mouseDrag(300*rw.scale, from+(to-from)*float32(i)/float32(steps)))
		}
		releasesBefore = rw.releases
		rw.w.Send(mouseUp(300*rw.scale, to))
		return releasesBefore
	}
	rw.w.Move(from, 300*rw.scale)
	rw.w.Send(mouseDown(from, 300*rw.scale))
	for i := 1; i <= steps; i++ {
		rw.w.Send(mouseDrag(from+(to-from)*float32(i)/float32(steps), 300*rw.scale))
	}
	releasesBefore = rw.releases
	rw.w.Send(mouseUp(to, 300*rw.scale))
	return releasesBefore
}

// Dragging the strip 40 dp away from the panel makes the panel 40 dp larger, at 1× and at 2×, on a side
// panel and on a bottom one. The release is reported once, when the button comes up.
func TestDragResizes(t *testing.T) {
	for _, vertical := range []bool{false, true} {
		for _, scale := range []float32{1, 2} {
			rw := newResizerWindow(t, scale, vertical, 300)
			if before := rw.drag(-40, 4); before != 0 {
				t.Errorf("vertical %v, %v×: %d releases before the button came up", vertical, scale, before)
			}
			if rw.size != 340 || rw.releases != 1 || rw.changes != 4 {
				t.Errorf("vertical %v, %v×: after 40 dp the panel is %d with %d changes and %d releases, want 340, 4 and 1",
					vertical, scale, rw.size, rw.changes, rw.releases)
			}
			rw.w.Frame()
			if rw.releases != 1 {
				t.Errorf("vertical %v, %v×: the release was reported again", vertical, scale)
			}
			// Back towards the panel: smaller.
			rw.drag(25, 1)
			if rw.size != 315 || rw.releases != 2 {
				t.Errorf("vertical %v, %v×: after 25 dp back the panel is %d with %d releases", vertical, scale, rw.size, rw.releases)
			}
		}
	}
}

// Several moves that arrive before a frame are all measured from where the strip was drawn, so the last
// one counts and they don't add up.
func TestDragStepsBetweenFramesDoNotAddUp(t *testing.T) {
	rw := newResizerWindow(t, 1, false, 300)
	x := rw.strip()
	rw.w.Move(x, 300)
	rw.w.Send(mouseDown(x, 300), mouseDrag(x-10, 300), mouseDrag(x-20, 300), mouseDrag(x-30, 300))
	if rw.size != 330 {
		t.Errorf("after three moves to 30 dp in one frame the panel is %d, want 330", rw.size)
	}
	rw.w.Send(mouseUp(x-30, 300))
}

// The drag stops at the limits, and Wanted says how far the pointer went past them.
func TestDragStopsAtTheLimits(t *testing.T) {
	rw := newResizerWindow(t, 1, false, 300)
	rw.drag(-900, 3)
	if rw.size != 934 || rw.r.Wanted() != 1200 {
		t.Errorf("dragged 900 dp out, the panel is %d and %d was asked for, want 934 and 1200", rw.size, rw.r.Wanted())
	}
	rw.drag(900, 3)
	if rw.size != 200 || rw.r.Wanted() != 34 {
		t.Errorf("dragged 900 dp in, the panel is %d and %d was asked for, want 200 and 34", rw.size, rw.r.Wanted())
	}
	// The pointer is 166 dp inside the panel now. The strip is under it again only at the panel's edge.
	if rw.r.Dragging() {
		t.Error("the strip is still held after the release")
	}
}

// A double click leaves the size alone, as on tradingview.com, where it does nothing. (Today's browser
// version resets the panel to its first size.)
func TestDoubleClickKeepsTheSize(t *testing.T) {
	rw := newResizerWindow(t, 1, false, 420)
	x := rw.strip()
	rw.w.Click(x, 300)
	rw.w.Click(x, 300)
	if rw.size != 420 || rw.changes != 0 || rw.releases != 2 {
		t.Errorf("after a double click the panel is %d with %d changes and %d releases, want 420, 0 and 2", rw.size, rw.changes, rw.releases)
	}
}

// Another button than the primary one doesn't drag.
func TestSecondaryButtonDoesNotDrag(t *testing.T) {
	rw := newResizerWindow(t, 1, false, 300)
	x := rw.strip()
	rw.w.Move(x, 300)
	e := mouse(pointer.Press, x, 300, pointer.ButtonSecondary)
	rw.w.Send(e)
	m := mouse(pointer.Move, x-50, 300, pointer.ButtonSecondary)
	rw.w.Send(m)
	rw.w.Send(mouseUp(x-50, 300))
	if rw.size != 300 || rw.releases != 0 {
		t.Errorf("after a drag with the secondary button the panel is %d with %d releases", rw.size, rw.releases)
	}
}

// The pointer over the strip is the east-west arrow, or the north-south one over a bottom panel's, as on
// tradingview.com. Beside the strip it isn't.
func TestResizerCursor(t *testing.T) {
	rw := newResizerWindow(t, 1, false, 300)
	rw.w.Move(rw.strip(), 300)
	if c := rw.w.Cursor(); c != pointer.CursorEastWestResize {
		t.Errorf("over a side panel's strip the cursor is %v", c)
	}
	rw.w.Move(rw.strip()-10, 300)
	if c := rw.w.Cursor(); c != pointer.CursorDefault {
		t.Errorf("10 dp beside the strip the cursor is %v", c)
	}
	rw = newResizerWindow(t, 1, true, 300)
	rw.w.Move(300, rw.strip())
	if c := rw.w.Cursor(); c != pointer.CursorNorthSouthResize {
		t.Errorf("over a bottom panel's strip the cursor is %v", c)
	}
}

// Layout is Update and Add in one call: the strip is where the caller's offset puts it, and a drag moves
// the size.
func TestResizerLayout(t *testing.T) {
	th := NewTheme(theme.Dark, shaper)
	r := &Resizer{Limits: Limits{Min: 200, KeepRest: 346, Fallback: 300}}
	size := 300
	w := kittest.New(t, image.Pt(1280, 800), 1, func(gtx layout.Context) {
		defer op.Offset(image.Pt(1280-3-size, 0)).Push(gtx.Ops).Pop()
		gtx.Constraints = layout.Exact(image.Pt(5, 800))
		size, _, _ = r.Layout(gtx, th, size, 1280)
	})
	w.Drag(978, 300, 938, 300, 4)
	if size != 340 {
		t.Errorf("after 40 dp the panel is %d, want 340", size)
	}
}

// A strip that is laid out without events, as under a dialog, drops its drag and says that it ended.
func TestResizerUnderADialog(t *testing.T) {
	rw := newResizerWindow(t, 1, false, 300)
	x := rw.strip()
	rw.w.Move(x, 300)
	rw.w.Send(mouseDown(x, 300), mouseDrag(x-10, 300))
	if !rw.r.Dragging() {
		t.Fatal("the strip isn't held")
	}
	gtx := testContext(image.Pt(1280, 800), 1).Disabled()
	if _, changed, released := rw.r.Update(gtx, rw.size, 1280); changed || !released || rw.r.Dragging() {
		t.Errorf("without events: changed %v, released %v, held %v", changed, released, rw.r.Dragging())
	}
}

// Moved says whether a drag asked for another size: a press and a release don't, a drag does, also one
// that ends where it began, and it holds after the release until the next press.
func TestResizerMoved(t *testing.T) {
	rw := newResizerWindow(t, 1, false, 300)
	x := rw.strip()
	rw.w.Click(x, 300)
	if rw.r.Moved() {
		t.Error("a click on the strip counts as a move")
	}
	rw.w.Move(x, 300)
	rw.w.Send(mouseDown(x, 300))
	if rw.r.Moved() {
		t.Error("the press counts as a move")
	}
	rw.w.Send(mouseDrag(x-30, 300))
	rw.w.Send(mouseDrag(x, 300))
	if !rw.r.Moved() || rw.size != 300 {
		t.Errorf("dragged out and back: moved %v, the panel is %d", rw.r.Moved(), rw.size)
	}
	rw.w.Send(mouseUp(x, 300))
	if !rw.r.Moved() {
		t.Error("the move is forgotten at the release")
	}
	rw.w.Click(rw.strip(), 300)
	if rw.r.Moved() {
		t.Error("the next press didn't forget the last drag's move")
	}
}

// The press that starts a drag takes the keyboard's focus, as a press on a button does. A press with
// another button starts nothing and leaves the focus where it is.
func TestOnlyThePrimaryPressTakesTheFocus(t *testing.T) {
	th := NewTheme(theme.Dark, shaper)
	var area Area
	r := &Resizer{Limits: Limits{Min: 200, KeepRest: 346, Fallback: 300}}
	w := kittest.New(t, image.Pt(400, 300), 1, func(gtx layout.Context) {
		area.Layout(gtx, th, image.Pt(60, 38), 6)
		r.Update(gtx, 100, 400)
		defer op.Offset(image.Pt(297, 0)).Push(gtx.Ops).Pop()
		gtx.Constraints = layout.Exact(image.Pt(5, 300))
		r.Add(gtx)
	})
	w.Press(key.NameTab, 0)
	if !area.Focused() {
		t.Fatal("Tab didn't reach the area")
	}
	w.Move(299, 150)
	w.Send(mouse(pointer.Press, 299, 150, pointer.ButtonSecondary))
	w.Send(mouse(pointer.Release, 299, 150, 0))
	if !area.Focused() {
		t.Error("a press with the secondary button took the focus")
	}
	w.Click(299, 150)
	if area.Focused() {
		t.Error("a press with the primary button left the focus")
	}
}
