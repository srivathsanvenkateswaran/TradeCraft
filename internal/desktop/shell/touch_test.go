package shell

import (
	"math"
	"testing"

	"gioui.org/f32"
	"gioui.org/io/pointer"
)

// besideA is two points 9 dp from drawing A's line, one on each side of it near its first end, in the
// window's px: out of a mouse's reach, which is 4 dp from a line of width 2, and within a finger's, 12.
func (ts *testShell) besideA(t *testing.T) [2][2]float32 {
	t.Helper()
	r, ok := ts.chart.DrawingBox("A")
	if !ok {
		t.Fatal("drawing A isn't on screen")
	}
	r = r.Add(ts.regions.chart.Min)
	// A rises to the right: its line runs from the box's lower left to its upper right.
	x0, y0 := float64(r.Min.X), float64(r.Max.Y)
	x1, y1 := float64(r.Max.X), float64(r.Min.Y)
	dx, dy := x1-x0, y1-y0
	l := math.Hypot(dx, dy)
	nx, ny := -dy/l, dx/l
	mx, my := x0+0.25*dx, y0+0.25*dy
	const d = 9
	return [2][2]float32{{float32(mx + d*nx), float32(my + d*ny)}, {float32(mx - d*nx), float32(my - d*ny)}}
}

func (ts *testShell) selectedAfterClickAt(p [2]float32) string {
	ts.w.Click(p[0], p[1])
	ts.w.Frame()
	id, _ := ts.chart.Selected()
	return id
}

func (ts *testShell) deselect() {
	ts.w.Press("Escape", 0)
	ts.w.Frame()
}

// A page that says the last pointer was a finger widens what a click takes.
func TestSetTouchWidensTheTolerance(t *testing.T) {
	ts, _ := drawShell(t)
	pts := ts.besideA(t)
	for _, p := range pts {
		if id := ts.selectedAfterClickAt(p); id == "A" {
			t.Fatalf("a mouse 9 dp from A's line selected it")
		}
		ts.deselect()
	}
	ts.SetTouch(true)
	ts.w.Frame()
	hit := false
	for _, p := range pts {
		hit = hit || ts.selectedAfterClickAt(p) == "A"
		ts.deselect()
	}
	if !hit {
		t.Error("with the touch mode on, a click 9 dp from the line took neither side of it")
	}
}

// A mouse after a finger is a mouse again: the page says so by SetTouch(false), and in a window the chart
// notices its own fingers and mice.
func TestAMouseAfterAFingerIsAMouseAgain(t *testing.T) {
	ts, _ := drawShell(t)
	pts := ts.besideA(t)
	ts.SetTouch(true)
	ts.SetTouch(false)
	ts.w.Frame()
	for _, p := range pts {
		if id := ts.selectedAfterClickAt(p); id == "A" {
			t.Fatal("after SetTouch(false) a click 9 dp from the line selects it")
		}
		ts.deselect()
	}

	// A finger of the window itself widens the reach, and the next mouse event narrows it.
	finger := func(kind pointer.Kind, p [2]float32) {
		ts.w.Send(pointer.Event{Kind: kind, Source: pointer.Touch, PointerID: 3, Position: f32.Pt(p[0], p[1])})
	}
	hit := false
	for _, p := range pts {
		finger(pointer.Press, p)
		finger(pointer.Release, p)
		ts.w.Frame()
		if id, _ := ts.chart.Selected(); id == "A" {
			hit = true
		}
		ts.deselect()
	}
	if !hit {
		t.Fatal("a tap 9 dp from the line took neither side of it")
	}
	ts.w.Move(pts[0][0], pts[0][1]-100) // the mouse moves, away from the drawing
	ts.w.Frame()
	for _, p := range pts {
		if id := ts.selectedAfterClickAt(p); id == "A" {
			t.Error("a mouse click after a finger's has a finger's reach")
		}
		ts.deselect()
	}
}
