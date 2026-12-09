package shell

import (
	"image"
	"testing"

	"tradecraft/internal/desktop/drawings"
)

// A click on the crosshair's plus button places a Horizontal line at its price on the bar at the pane's right
// edge, selected, as ⌥H would: one update and one undo entry. With the menu's tick off the chart has no button.
func TestThePlusButtonDrawsAHorizontalLine(t *testing.T) {
	ts, writes := drawShell(t)
	if !ts.chart.PlusButton {
		t.Fatal("the chart has no plus button with the tick on")
	}
	r := ts.regions.chart
	y := float32(r.Min.Y + 150)
	ts.w.Move(float32(r.Min.X+400), y)
	ts.w.Frame()
	box, ok := ts.plusBox()
	if !ok {
		t.Fatal("the button isn't drawn")
	}
	n, before := ts.undos.Len(), len(ts.savedDrawings(btc))
	x, my := float32(box.Min.X+box.Max.X)/2, float32(box.Min.Y+box.Max.Y)/2
	ts.w.Move(x, my)
	ts.w.Click(x, my)
	ts.w.Frame()
	list := ts.savedDrawings(btc)
	if len(list) != before+1 || *writes != 1 || ts.undos.Len() != n+1 {
		t.Fatalf("after a click: %d drawings (%d before), %d writes, %d undo entries", len(list), before, *writes, ts.undos.Len()-n)
	}
	d := list[len(list)-1]
	if d.Type == nil || *d.Type != "hline" || len(d.Points) != 1 || d.Points[0].Price == nil {
		t.Fatalf("the new drawing is %+v", d)
	}
	f, _ := drawings.Decode(d)
	if sel, _ := ts.chart.Selected(); sel != f.ID() {
		t.Errorf("selected %q, the new line is %q", sel, f.ID())
	}
	if got := ts.undoLabel(); got != "create horizontal line" {
		t.Errorf("the undo entry is %q", got)
	}

	ts.rightClickPriceAxis()
	ts.clickButton(t, "Plus button")
	ts.w.Frame()
	if ts.chart.PlusButton {
		t.Error("the tick is off and the chart has its button")
	}
}

// plusBox is where the chart drew its plus button, in the window.
func (ts *testShell) plusBox() (image.Rectangle, bool) {
	r, ok := ts.chart.PlusBox()
	return r.Add(ts.regions.chart.Min), ok
}
