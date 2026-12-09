package shell

import "testing"

// A drag of the line between the price pane and RSI's is one undo entry without a name: the Undo button reads
// "Undo", ⌘Z puts the heights back and ⌘Y the dragged ones.
func TestAPaneDragIsUndone(t *testing.T) {
	ts, _ := rsiShell(t, &memPrefs{})
	waitForStudies(t, ts)
	before := ts.chart.PaneWeights()
	r := ts.regions.chart
	x := float32(r.Min.X + 300)
	var line float32
	for y := r.Min.Y + 100; y < r.Max.Y; y++ {
		ts.w.Move(x, float32(y))
		if ts.w.Cursor().String() == "RowResize" {
			line = float32(y)
			break
		}
	}
	if line == 0 {
		t.Fatal("no line between the panes")
	}
	n := ts.undos.Len()
	ts.w.Drag(x, line, x, line-80, 4)
	after := ts.chart.PaneWeights()
	if after[0] == before[0] || ts.undos.Len() != n+1 {
		t.Fatalf("after a drag the weights are %v (%v before), %d entries", after, before, ts.undos.Len()-n)
	}
	if tip := ts.undoTip(true); tip.Name != "Undo" {
		t.Errorf("the Undo button reads %q", tip.Name)
	}
	ts.undo()
	ts.w.Frame()
	if got := ts.chart.PaneWeights(); got[0] != before[0] {
		t.Errorf("after ⌘Z the weights are %v, before %v", got, before)
	}
	ts.redo()
	ts.w.Frame()
	if got := ts.chart.PaneWeights(); got[0] != after[0] {
		t.Errorf("after ⌘Y the weights are %v, want %v", got, after)
	}
}

// A Trendline placed in RSI's pane is saved with "pane", RSI's uid, in one write (Task D68b).
func TestAPaneDrawingIsSavedWithItsPane(t *testing.T) {
	ts, _ := rsiShell(t, &memPrefs{})
	waitForStudies(t, ts)
	before := len(ts.savedDrawings(btc))
	ts.armTool("trend")
	r := ts.regions.chart
	x := float32(r.Min.X + 300)
	var line float32
	for y := r.Min.Y + 100; y < r.Max.Y; y++ {
		ts.w.Move(x, float32(y))
		if ts.w.Cursor().String() == "RowResize" {
			line = float32(y)
			break
		}
	}
	if line == 0 {
		t.Fatal("no line between the panes")
	}
	ts.w.Click(x, line+40)
	ts.w.Click(x+200, line+70)
	ts.w.Frame()
	list := ts.savedDrawings(btc)
	if len(list) != before+1 {
		t.Fatalf("%d drawings, %d before", len(list), before)
	}
	d := list[len(list)-1]
	if d.Pane == nil || *d.Pane != "r1" || d.Points[0].Price == nil || *d.Points[0].Price < 0 || *d.Points[0].Price > 100 {
		t.Errorf("the new drawing is %+v", d)
	}
}

// The heights you dragged are the layout's, as TradingView keeps them (decision 26): another symbol has the same
// panes at the same heights.
func TestPaneHeightsStayOnAnotherSymbol(t *testing.T) {
	ts, _ := rsiShell(t, &memPrefs{})
	waitForStudies(t, ts)
	r := ts.regions.chart
	x := float32(r.Min.X + 300)
	var line float32
	for y := r.Min.Y + 100; y < r.Max.Y; y++ {
		ts.w.Move(x, float32(y))
		if ts.w.Cursor().String() == "RowResize" {
			line = float32(y)
			break
		}
	}
	ts.w.Drag(x, line, x, line-80, 4)
	dragged := ts.chart.PaneWeights()
	ts.setSymbol("BINANCE:ETHUSDT")
	waitForLoad(t, ts.Shell, ts.w, ts.data)
	waitForStudies(t, ts)
	ts.w.Frame()
	if got := ts.chart.PaneWeights(); len(got) != len(dragged) || got[0] != dragged[0] || got[1] != dragged[1] {
		t.Errorf("on ETHUSDT the weights are %v, on BTCUSDT %v", got, dragged)
	}
}
