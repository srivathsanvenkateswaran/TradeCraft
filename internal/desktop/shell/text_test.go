package shell

import (
	"encoding/json"
	"testing"

	"gioui.org/io/key"
)

// The Text tool in the window (Task D55).

// A new Text: one press, "hi" typed, a click elsewhere. One write of the fixture's shape, and two undo
// entries, "create text" and "change text text": the first ⌘Z leaves the Text without its text, the second
// removes it (measurements 30.6).
func TestTypingANewText(t *testing.T) {
	ts, writes := drawShell(t)
	ts.armTool("text")
	ts.w.Click(ts.inChart(0.4, 0.5))
	ts.w.Frame()
	if !ts.text.open || !ts.inField() {
		t.Fatal("the box didn't open with the keyboard")
	}
	ts.w.Type("hi")
	ts.w.Click(ts.inChart(0.1, 0.9))
	ts.w.Frame()
	ds := ts.savedDrawings("BINANCE:BTCUSDT")
	if *writes != 1 || len(ds) != 3 {
		t.Fatalf("%d writes, %v", *writes, drawingIDs(ds))
	}
	got := ds[2]
	if got.Text == nil || *got.Text != "hi" {
		t.Fatalf("the Text has %v", got.Text)
	}
	// The fixture's Text, apart from its id, place and text.
	want := fixtureEntry(t, "text")
	got.Text, want.Text = nil, nil
	if a, b := withoutPlace(t, got), withoutPlace(t, want); a != b {
		t.Errorf("wrote %s, the fixture has %s", a, b)
	}
	if e, ok := ts.undos.CanUndo(); !ok || e.Label != "change text text" {
		t.Fatalf("the last undo entry is %q", e.Label)
	}
	ts.w.Press("Z", key.ModShortcut)
	ds = ts.savedDrawings("BINANCE:BTCUSDT")
	if len(ds) != 3 || ds[2].Text != nil {
		t.Fatalf("after one undo: %d drawings, the text %v", len(ds), ds[len(ds)-1].Text)
	}
	if e, ok := ts.undos.CanUndo(); !ok || e.Label != "create text" {
		t.Errorf("the next undo entry is %q", e.Label)
	}
	ts.w.Press("Z", key.ModShortcut)
	if ds := ts.savedDrawings("BINANCE:BTCUSDT"); len(ds) != 2 {
		t.Errorf("after two: %v", drawingIDs(ds))
	}
}

// A new Text whose box is left empty isn't created: no write, no undo entry (30.5).
func TestAnEmptyNewTextIsNothing(t *testing.T) {
	ts, writes := drawShell(t)
	ts.armTool("text")
	ts.w.Click(ts.inChart(0.4, 0.5))
	ts.w.Frame()
	id := ts.text.id
	ts.w.Click(ts.inChart(0.1, 0.9))
	ts.w.Frame()
	if *writes != 0 || len(ts.savedDrawings("BINANCE:BTCUSDT")) != 2 {
		t.Errorf("%d writes", *writes)
	}
	if _, ok := ts.undos.CanUndo(); ok {
		t.Error("an undo entry")
	}
	if _, ok := ts.chart.TextRect(id); ok || ts.chart.Select(id) {
		t.Error("the empty Text is on the chart")
	}
}

// Clearing a Text's text takes the text key out and keeps the drawing, which shows its placeholder while
// it is selected.
func TestClearingATextKeepsTheDrawing(t *testing.T) {
	ts, writes := drawShell(t, textJSON("hi"))
	ts.openX(t)
	ts.w.Press(key.NameDeleteBackward, 0)
	ts.w.Press(key.NameDeleteBackward, 0)
	ts.w.Press(key.NameEscape, 0)
	ts.w.Frame()
	var list []map[string]json.RawMessage
	if err := json.Unmarshal([]byte(ts.savedJSON("BINANCE:BTCUSDT")), &list); err != nil {
		t.Fatal(err)
	}
	x := list[2]
	if _, has := x["text"]; has || *writes != 1 || string(x["type"]) != `"text"` {
		t.Errorf("after %d writes X is %v", *writes, x)
	}
	if sel, _ := ts.chart.Selected(); sel != "X" {
		t.Errorf("selected %q", sel)
	}
	if _, ok := ts.chart.TextRect("X"); !ok {
		t.Error("the selected Text without a text shows no placeholder")
	}
	ts.w.Press(key.NameEscape, 0)
	ts.w.Frame()
	if _, ok := ts.chart.TextRect("X"); ok {
		t.Error("the Text without a text shows something while it isn't selected")
	}
	if len(ts.savedDrawings("BINANCE:BTCUSDT")) != 3 {
		t.Error("the Text went")
	}
}

// A new Note whose box is left empty isn't created; one with a text is, as "create note" and "change note
// text", in the dark theme's colours.
func TestAnEmptyNewNoteIsNothing(t *testing.T) {
	ts, writes := drawShell(t)
	ts.armTool("note")
	ts.w.Click(ts.inChart(0.3, 0.6))
	ts.w.Click(ts.inChart(0.4, 0.5))
	ts.w.Frame()
	if !ts.text.open || !ts.text.pending {
		t.Fatal("the box didn't open after the second click")
	}
	ts.w.Click(ts.inChart(0.1, 0.9))
	ts.w.Frame()
	if *writes != 0 || len(ts.savedDrawings("BINANCE:BTCUSDT")) != 2 {
		t.Fatalf("an empty Note: %d writes", *writes)
	}

	ts.armTool("note")
	ts.w.Click(ts.inChart(0.3, 0.6))
	ts.w.Click(ts.inChart(0.4, 0.5))
	ts.w.Frame()
	ts.w.Type("Earnings next week")
	ts.w.Click(ts.inChart(0.1, 0.9))
	ts.w.Frame()
	ds := ts.savedDrawings("BINANCE:BTCUSDT")
	if *writes != 1 || len(ds) != 3 || ds[2].Text == nil || *ds[2].Text != "Earnings next week" {
		t.Fatalf("%d writes, %v", *writes, drawingIDs(ds))
	}
	got, want := ds[2], fixtureEntry(t, "note")
	if a, b := withoutPlace(t, got), withoutPlace(t, want); a != b {
		t.Errorf("wrote %s, the fixture has %s", a, b)
	}
	if e, _ := ts.undos.CanUndo(); e.Label != "change note text" {
		t.Errorf("the undo entry is %q", e.Label)
	}
}
