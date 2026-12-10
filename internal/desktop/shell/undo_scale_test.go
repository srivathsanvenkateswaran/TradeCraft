package shell

import (
	"testing"

	"gioui.org/io/key"

	"tradecraft/internal/desktop/chart"
	"tradecraft/internal/desktop/chart/scale"
)

// dragPriceAxis drags the price pane's axis down by dy px.
func (ts *testShell) dragPriceAxis(dy float32) {
	r := ts.regions.chart
	x, y := float32(r.Max.X-20), float32(r.Min.Y+200)
	ts.w.Drag(x, y, x, y+dy, 5)
	ts.w.Frame()
}

// ⌥I is an undo entry "invert scale": ⌘Z turns the scale back and takes the pane's key out again, ⌘Y turns it
// over again (measurements 12).
func TestInvertIsAnUndoEntry(t *testing.T) {
	ts, _ := drawShell(t)
	n := ts.undos.Len()
	ts.w.Press("I", key.ModAlt)
	if ts.undos.Len() != n+1 || ts.undoTip(true).Name != "Undo invert scale" {
		t.Fatalf("after ⌥I: %d entries, the Undo button %q", ts.undos.Len()-n, ts.undoTip(true).Name)
	}
	ts.undo()
	ts.w.Frame()
	if _, has := ts.pane(t)["inverted"]; ts.chart.Inverted() || has {
		t.Errorf("after ⌘Z: inverted %v, the pane %v", ts.chart.Inverted(), ts.pane(t))
	}
	ts.redo()
	ts.w.Frame()
	if !ts.chart.Inverted() || ts.pane(t)["inverted"] != true {
		t.Errorf("after ⌘Y: inverted %v, the pane %v", ts.chart.Inverted(), ts.pane(t))
	}
}

// A drag of the price axis is "scale price"; undo puts the range and auto scale back (24.10).
func TestScalePriceIsAnUndoEntry(t *testing.T) {
	ts, _ := drawShell(t)
	n := ts.undos.Len()
	ts.dragPriceAxis(60)
	if ts.chart.AutoScale() || ts.undos.Len() != n+1 || ts.undoLabel() != "scale price" {
		t.Fatalf("after a drag: auto %v, %d entries, the label %q", ts.chart.AutoScale(), ts.undos.Len()-n, ts.undoLabel())
	}
	dragged := ts.chart.Scales()
	ts.undo()
	ts.w.Frame()
	if !ts.chart.AutoScale() {
		t.Error("after ⌘Z auto scale is off")
	}
	ts.redo()
	ts.w.Frame()
	if !ts.chart.Scales().Same(dragged) {
		t.Error("after ⌘Y the range isn't the dragged one")
	}
	// A double click on the axis is one too.
	r := ts.regions.chart
	ts.w.Click(float32(r.Max.X-20), float32(r.Min.Y+200))
	ts.w.Click(float32(r.Max.X-20), float32(r.Min.Y+200))
	if !ts.chart.AutoScale() || ts.undoLabel() != "scale price" || ts.undos.Len() != n+2 {
		t.Errorf("after a double click: auto %v, the label %q, %d entries", ts.chart.AutoScale(), ts.undoLabel(), ts.undos.Len()-n)
	}
}

// ⌥L, ⌥P and the axis's A are "toggle log scale", "toggle percentage scale" and "toggle auto scale" (30.6).
func TestLogAndPercentAreEntries(t *testing.T) {
	ts, _ := drawShell(t)
	ts.w.Press("L", key.ModAlt)
	if got := ts.undoLabel(); got != "toggle log scale" {
		t.Errorf("after ⌥L: %q", got)
	}
	ts.w.Press("P", key.ModAlt)
	if got := ts.undoLabel(); got != "toggle percentage scale" {
		t.Errorf("after ⌥P: %q", got)
	}
	ts.w.Press("P", key.ModAlt)
	x, y := ts.scaleButton(t, 0, chart.ScaleAuto)
	ts.w.Click(x, y)
	if got := ts.undoLabel(); got != "toggle auto scale" {
		t.Errorf("after A: %q", got)
	}
	ts.undo()
	ts.w.Frame()
	if !ts.chart.AutoScale() {
		t.Error("⌘Z after A left auto scale off")
	}
	ts.undo() // the second ⌥P
	ts.undo() // the first
	ts.w.Frame()
	if ts.chart.Mode() != scale.Log || ts.pane(t)["log"] != true {
		t.Errorf("three ⌘Z: mode %v, the pane %v", ts.chart.Mode(), ts.pane(t))
	}
	ts.undo() // ⌥L
	ts.w.Frame()
	if ts.chart.Mode() != scale.Normal || ts.pane(t)["log"] == true {
		t.Errorf("four ⌘Z: mode %v, the pane %v", ts.chart.Mode(), ts.pane(t))
	}
}

// Each of the price scale's menu's rows is an entry (Regular and Indexed to 100 have labels of ours, P).
func TestTheMenusRowsAreEntries(t *testing.T) {
	ts, _ := drawShell(t)
	for _, tc := range []struct{ row, label string }{
		{menuIndexed, "indexed scale"}, {menuRegular, "regular scale"}, {menuPercent, "toggle percentage scale"},
		{menuLog, "toggle log scale"}, {menuInvert, "invert scale"}, {menuAuto, "toggle auto scale"},
	} {
		n := ts.undos.Len()
		ts.rightClickPriceAxis()
		ts.clickButton(t, tc.row)
		if ts.undos.Len() != n+1 || ts.undoLabel() != tc.label {
			t.Errorf("%s: %d entries, the label %q", tc.row, ts.undos.Len()-n, ts.undoLabel())
		}
	}
	// Plus button and More settings… aren't the scale's.
	n := ts.undos.Len()
	ts.rightClickPriceAxis()
	ts.clickButton(t, menuPlus)
	if ts.undos.Len() != n {
		t.Error("Plus button is an undo entry")
	}
}

// A drag of the time axis isn't an entry: the Undo button's label doesn't change (24.10).
func TestATimeAxisDragIsNot(t *testing.T) {
	ts, _ := drawShell(t)
	n := ts.undos.Len()
	r := ts.regions.chart
	ts.w.Drag(float32(r.Min.X+400), float32(r.Max.Y-8), float32(r.Min.X+300), float32(r.Max.Y-8), 5)
	if ts.undos.Len() != n {
		t.Errorf("a time-axis drag made %d entries", ts.undos.Len()-n)
	}
}

// Nor a pan or the wheel (30.6).
func TestPanAndWheelAreNot(t *testing.T) {
	ts, _ := drawShell(t)
	n := ts.undos.Len()
	x, y := ts.inChart(0.3, 0.8)
	ts.w.Drag(x, y, x-100, y-50, 5)
	ts.w.Scroll(x, y, 0, 120)
	if ts.undos.Len() != n {
		t.Errorf("a pan and the wheel made %d entries", ts.undos.Len()-n)
	}
}

// Nor the navigation buttons (30.8).
func TestTheNavButtonsAreNot(t *testing.T) {
	ts, _ := drawShell(t)
	r := ts.regions.chart
	n := ts.undos.Len()
	for x := r.Min.X + r.Dx()/2 - 150; x < r.Min.X+r.Dx()/2+150; x += 4 {
		ts.w.Move(float32(x), float32(r.Max.Y-80))
		if name, b, ok := ts.chart.NavTip(); ok && name == "Zoom in" {
			b = b.Add(ts.regions.chart.Min)
			spacing := ts.chart.Spacing()
			ts.w.Click(float32(b.Min.X+b.Dx()/2), float32(b.Min.Y+b.Dy()/2))
			if ts.chart.Spacing() == spacing {
				t.Fatal("the click didn't zoom")
			}
			break
		}
	}
	if ts.undos.Len() != n {
		t.Errorf("Zoom in made %d entries", ts.undos.Len()-n)
	}
}

// A drawing, then ⌥I, then a move: three undos go back in that order, on one stack (12, 24.7).
func TestScaleAndDrawingEntriesShareTheStack(t *testing.T) {
	ts, _ := drawShell(t)
	before := len(ts.savedDrawings(btc))
	ts.instant("H", ts.chartPt(0.5, 0.3))
	if len(ts.savedDrawings(btc)) != before+1 {
		t.Fatal("⌥H placed nothing")
	}
	ts.w.Press("I", key.ModAlt)
	a := ts.saved(t, "A")
	x, y := ts.onDrawing(t, "A")
	ts.w.Drag(x, y, x+40, y+30, 4)
	if ts.undoLabel() != "move drawing(s)" {
		t.Fatalf("the last entry is %q", ts.undoLabel())
	}
	ts.undo()
	ts.w.Frame()
	if got := ts.saved(t, "A"); *got.Points[0].Time != *a.Points[0].Time || !ts.chart.Inverted() {
		t.Errorf("the first ⌘Z: A at %v (%v before), inverted %v", *got.Points[0].Time, *a.Points[0].Time, ts.chart.Inverted())
	}
	ts.undo()
	ts.w.Frame()
	if ts.chart.Inverted() || len(ts.savedDrawings(btc)) != before+1 {
		t.Errorf("the second ⌘Z: inverted %v, %d drawings", ts.chart.Inverted(), len(ts.savedDrawings(btc)))
	}
	ts.undo()
	ts.w.Frame()
	if len(ts.savedDrawings(btc)) != before {
		t.Errorf("the third ⌘Z: %d drawings, %d before", len(ts.savedDrawings(btc)), before)
	}
}

// A scale entry belongs to its bars: after a change of symbol an undo drops it and leaves the scale as it is.
func TestAScaleUndoAfterASymbolChangeIsDropped(t *testing.T) {
	ts, _ := drawShell(t)
	ts.w.Press("L", key.ModAlt)
	ts.w.Press("I", key.ModAlt)
	ts.setSymbol("BINANCE:ETHUSDT")
	waitForLoad(t, ts.Shell, ts.w, ts.data)
	ts.w.Frame()
	inverted, mode := ts.chart.Inverted(), ts.chart.Mode()
	ts.undo()
	ts.w.Frame()
	if ts.chart.Inverted() != inverted || ts.chart.Mode() != mode {
		t.Errorf("an undo on another symbol changed the scale: inverted %v, mode %v", ts.chart.Inverted(), ts.chart.Mode())
	}
}
