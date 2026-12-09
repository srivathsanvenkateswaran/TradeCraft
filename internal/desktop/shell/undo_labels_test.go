package shell

import "testing"

// The labels TradingView's stack has (30.6): create <name>, move drawing(s) for a body drag, remove <name>.
func TestTheMeasuredLabels(t *testing.T) {
	ts, _ := drawShell(t)
	ts.place()
	if e, _ := ts.undos.CanUndo(); e.Label != "create trendline" {
		t.Errorf("a new drawing: %q", e.Label)
	}
	x, y := ts.onDrawing(t, "A")
	ts.w.Drag(x, y, x+60, y+30, 5)
	ts.w.Frame()
	if e, _ := ts.undos.CanUndo(); e.Label != "move drawing(s)" {
		t.Errorf("a body drag: %q", e.Label)
	}
	ts.removeDrawing("B")
	if e, _ := ts.undos.CanUndo(); e.Label != "remove trendline" {
		t.Errorf("a removal: %q", e.Label)
	}
}

// A handle's drag is "change point" in TradingView's stack (Trendline, Ray, a Vertical line's square,
// measurements 30.6).
func TestAHandleDragIsChangePoint(t *testing.T) {
	ts, _ := drawShell(t)
	ts.w.Click(ts.onDrawing(t, "A"))
	ts.w.Frame()
	r, _ := ts.chart.DrawingBox("A")
	o := ts.regions.chart.Min
	// A's second point is the box's top right: from bar 440 at 104 up to bar 480 at 116.
	x, y := float32(o.X+r.Max.X), float32(o.Y+r.Min.Y)
	ts.w.Drag(x, y, x+30, y+20, 5)
	ts.w.Frame()
	if e, _ := ts.undos.CanUndo(); e.Label != "change point" {
		t.Errorf("a handle's drag: %q", e.Label)
	}
}
