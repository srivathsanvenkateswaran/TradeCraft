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
