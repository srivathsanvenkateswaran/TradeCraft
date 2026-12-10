package shell

import (
	"image"
	"slices"
	"strings"
	"testing"
)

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

// paneTrendJSON is trendJSON in the pane of the indicator uid.
func paneTrendJSON(id, uid string, i0 int, p0 float64, i1 int, p1 float64) string {
	return strings.Replace(trendJSON(id, i0, p0, i1, p1), `"color"`, `"pane":"`+uid+`","color"`, 1)
}

// rsiPaneState is withRSI with a Trendline P in RSI's pane on BTCUSDT and Q on ETHUSDT, and more on BTCUSDT.
func rsiPaneState(more ...string) string {
	st := withRSI(append([]string{paneTrendJSON("P", "r1", 440, 40, 480, 60)}, more...)...)
	return strings.Replace(st, `"BINANCE:ETHUSDT":[`, `"BINANCE:ETHUSDT":[`+paneTrendJSON("Q", "r1", 450, 45, 490, 55)+`,`, 1)
}

// idsOf is the ids of sym's drawings in the state.
func (ts *testShell) idsOf(sym string) []string { return drawingIDs(ts.savedDrawings(sym)) }

// Removing an indicator removes the drawings in its pane with it, on every symbol, in one write and one undo
// entry; undo brings both back (as TradingView, P). By the legend's Remove and by Remove's indicators row.
func TestRemovingAnIndicatorRemovesItsPaneDrawings(t *testing.T) {
	for _, way := range []string{"legend", "remove"} {
		prefs := &memPrefs{}
		ts := openTestShell(t, rsiPaneState(), prefs, image.Pt(1280, 800), 1)
		waitForLoad(t, ts.Shell, ts.w, ts.data)
		ts.w.Frame()
		n, changes := ts.undos.Len(), ts.changes(t)
		if way == "legend" {
			ts.removeIndicator("r1")
		} else {
			ts.removeAll(false, true)
		}
		ts.w.Frame()
		if got := ts.paneIndicators(t); got != "[]" || slices.Contains(ts.idsOf(btc), "P") || slices.Contains(ts.idsOf("BINANCE:ETHUSDT"), "Q") {
			t.Errorf("%s: the pane %s, BTCUSDT %v, ETHUSDT %v", way, got, ts.idsOf(btc), ts.idsOf("BINANCE:ETHUSDT"))
		}
		if !slices.Contains(ts.idsOf(btc), "A") || *changes != 1 || ts.undos.Len() != n+1 {
			t.Errorf("%s: BTCUSDT %v, %d writes, %d entries", way, ts.idsOf(btc), *changes, ts.undos.Len()-n)
		}
		ts.undo()
		ts.w.Frame()
		if ts.paneIndicators(t) == "[]" || !slices.Contains(ts.idsOf(btc), "P") || !slices.Contains(ts.idsOf("BINANCE:ETHUSDT"), "Q") {
			t.Errorf("%s: after ⌘Z the pane %s, BTCUSDT %v, ETHUSDT %v", way, ts.paneIndicators(t), ts.idsOf(btc), ts.idsOf("BINANCE:ETHUSDT"))
		}
	}
}

// A drawing whose pane is gone, as a hand-edited file can have, is neither counted nor removed by Remove.
func TestRemoveLeavesDrawingsWhosePaneIsGone(t *testing.T) {
	ts, _ := rsiShell(t, &memPrefs{}, paneTrendJSON("O", "gone", 440, 40, 480, 60))
	items, _ := ts.removeRows()
	if items[0].Label != "Remove 2 drawings" {
		t.Errorf("Remove's row is %q", items[0].Label)
	}
	ts.removeAll(true, false)
	if got := ts.idsOf(btc); !slices.Equal(got, []string{"O"}) {
		t.Errorf("after Remove the drawings are %v", got)
	}
}

// A pane's height dragged is the layout's, so its undo step is kept across a change of symbol, where a step of the
// price scale's belongs to its bars (re-review, Minor 2).
func TestAPaneHeightUndoSurvivesASymbolChange(t *testing.T) {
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
	ts.w.Drag(x, line, x, line-80, 4)
	ts.setSymbol("BINANCE:ETHUSDT")
	waitForLoad(t, ts.Shell, ts.w, ts.data)
	waitForStudies(t, ts)
	ts.undo()
	ts.w.Frame()
	if got := ts.chart.PaneWeights(); got[0] != before[0] || got[1] != before[1] {
		t.Errorf("⌘Z on ETHUSDT left the weights at %v, before the drag %v", got, before)
	}
}

// An indicator's removal that took no drawing of the symbol belongs to no symbol: its undo on another symbol says
// nothing about the first (re-review, Minor 3).
func TestUndoingAnIndicatorsRemovalNamesNoSymbol(t *testing.T) {
	ts, _ := rsiShell(t, &memPrefs{})
	ts.removeIndicator("r1")
	ts.setSymbol("BINANCE:ETHUSDT")
	waitForLoad(t, ts.Shell, ts.w, ts.data)
	ts.undo()
	ts.w.Frame()
	for _, x := range ts.w.Texts() {
		if strings.HasPrefix(x.Text, "Undid") {
			t.Errorf("the undo says %q", x.Text)
		}
	}
	if ts.paneIndicators(t) == "[]" {
		t.Error("the undo didn't bring RSI back")
	}
}

// A Text placed in RSI's pane is typed there: its box opens in that pane and is cut off at it, and what is typed
// is saved with the pane (PR 9's text box in PR 10's panes).
func TestATextIsTypedInAnIndicatorPane(t *testing.T) {
	ts, _ := rsiShell(t, &memPrefs{})
	waitForStudies(t, ts)
	before := len(ts.savedDrawings(btc))
	ts.armTool("text")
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
	ts.w.Click(x, line+60)
	ts.w.Frame()
	ts.w.Frame()
	if !ts.text.open || !ts.inField() {
		t.Fatal("the click in RSI's pane opened no text box")
	}
	box := image.Rectangle{Min: ts.text.rect.Min.Add(r.Min), Max: ts.text.rect.Max.Add(r.Min)}
	if box.Min.Y < int(line) || !box.Min.In(ts.text.clip) || ts.text.clip.Min.Y < int(line)-1 {
		t.Errorf("the box is at %v, shown inside %v; the pane starts at %v", box, ts.text.clip, line)
	}
	ts.w.Type("hi")
	ts.w.Click(x, float32(r.Min.Y)+150) // elsewhere: the box closes and keeps the text
	ts.w.Frame()
	list := ts.savedDrawings(btc)
	if len(list) != before+1 {
		t.Fatalf("%d drawings, %d before", len(list), before)
	}
	d := list[len(list)-1]
	if d.Pane == nil || *d.Pane != "r1" || d.Text == nil || *d.Text != "hi" {
		t.Errorf("the new drawing is %+v", d)
	}
}
