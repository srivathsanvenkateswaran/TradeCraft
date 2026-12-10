package shell

import (
	"image"
	"strings"
	"testing"

	"tradecraft/internal/desktop/chart/scale"
	"tradecraft/internal/desktop/drawings"
)

// A click on the crosshair's plus button opens TradingView's menu of five rows under the box, its right edge on
// the pane's (30.12): the alert and the three orders, disabled (P), and "Draw horizontal line at …" with ⌥ H,
// which places a Horizontal line at that price on the bar at the pane's right edge, selected, as ⌥H would: one
// update and one undo entry. With the menu's tick off the chart has no button.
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
	box, _ = ts.plusBox() // level with the pointer again
	ts.w.Click(x, my)
	ts.w.Frame()
	got := ts.chartMenuLabels()
	if len(got) != 7 || !strings.HasPrefix(got[0], "Add alert on BTCUSDT at ") || got[1] != "" || !strings.HasPrefix(got[6], "Draw horizontal line at ") {
		t.Fatalf("the menu's rows are %q", got)
	}
	for i, it := range ts.cmenu.menu.Items {
		if it.Disabled != (i < 5 && it.Label != "") {
			t.Errorf("%q is disabled %v", it.Label, it.Disabled)
		}
	}
	if k := ts.cmenu.menu.Items[6].Keys; k.Key != "H" || *writes != 0 {
		t.Errorf("Draw horizontal line's keys are %+v; %d writes before it", k, *writes)
	}
	m := ts.cmenu.menu.Rect()
	if m.Max.X != box.Max.X || m.Min.Y != box.Max.Y || m.Dx() != 355 {
		t.Errorf("the menu is at %v, the box at %v", m, box)
	}
	ts.clickButton(t, got[6])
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

// The menu's "Draw horizontal line at …" puts the line at that price, also when the scale has moved since the menu
// opened (re-review, Minor 4).
func TestThePlusMenusLineIsAtItsPrice(t *testing.T) {
	ts, _ := drawShell(t)
	r := ts.regions.chart
	ts.w.Move(float32(r.Min.X+400), float32(r.Min.Y+150))
	ts.w.Frame()
	box, _ := ts.plusBox()
	x, y := float32(box.Min.X+box.Max.X)/2, float32(box.Min.Y+box.Max.Y)/2
	ts.w.Move(x, y)
	ts.w.Click(x, y)
	ts.w.Frame()
	row := ts.chartMenuLabels()[6]
	price, ok := strings.CutPrefix(row, "Draw horizontal line at ")
	if !ok {
		t.Fatalf("the row is %q", row)
	}
	ts.chart.SetInverted(true) // the scale moves under the open menu
	ts.w.Frame()
	ts.clickButton(t, row)
	ts.w.Frame()
	list := ts.savedDrawings(btc)
	d := list[len(list)-1]
	if got := (scale.Conv{Fixed: true, Decimals: ts.chart.Decimals()}).PriceLabel(*d.Points[0].Price); got != price {
		t.Errorf("the line is at %s, the row said %s", got, price)
	}
}
