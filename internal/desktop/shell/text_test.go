package shell

import (
	"encoding/json"
	"image"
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
	ts.undoKey()
	ds = ts.savedDrawings("BINANCE:BTCUSDT")
	if len(ds) != 3 || ds[2].Text != nil {
		t.Fatalf("after one undo: %d drawings, the text %v", len(ds), ds[len(ds)-1].Text)
	}
	if e, ok := ts.undos.CanUndo(); !ok || e.Label != "create text" {
		t.Errorf("the next undo entry is %q", e.Label)
	}
	ts.undoKey()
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

// labelA selects Trendline A, points at it, and clicks its "Add text".
func (ts *testShell) labelA(t *testing.T) {
	t.Helper()
	x, y := ts.onDrawing(t, "A")
	ts.w.Click(x, y)
	ts.w.Move(x, y)
	ts.w.Frame()
	hx, hy := ts.onText(t, "A") // the hint's
	ts.w.Move(hx, hy)
	ts.w.Click(hx, hy)
	ts.w.Frame()
	if !ts.text.open || ts.text.id != "A" || ts.text.pending || !ts.inField() {
		t.Fatal("a click on the hint didn't open A's box")
	}
}

// Select a line, point at it, click "Add text", type, click elsewhere: one write of the line with its text, as
// the undo entry "change trendline text" (30.6).
func TestLabelALine(t *testing.T) {
	ts, writes := drawShell(t)
	ts.labelA(t)
	ts.w.Type("breakout")
	ts.w.Click(ts.inChart(0.1, 0.9))
	ts.w.Frame()
	if text, _ := ts.savedText("BINANCE:BTCUSDT", "A"); text != "breakout" || *writes != 1 {
		t.Errorf("A has %q after %d writes", text, *writes)
	}
	if e, _ := ts.undos.CanUndo(); e.Label != "change trendline text" {
		t.Errorf("the undo entry is %q", e.Label)
	}
	if _, ok := ts.chart.TextRect("A"); !ok {
		t.Error("A's text isn't drawn")
	}
}

// A line's text is saved as the browser's file has it: `text`, with every key the line had before as it was.
func TestALinesTextIsInTheBrowsersFile(t *testing.T) {
	ts, _ := drawShell(t)
	var before []map[string]json.RawMessage
	if err := json.Unmarshal([]byte(ts.savedJSON("BINANCE:BTCUSDT")), &before); err != nil {
		t.Fatal(err)
	}
	ts.labelA(t)
	ts.w.Type("support")
	ts.w.Press(key.NameEscape, 0)
	ts.w.Frame()
	var after []map[string]json.RawMessage
	if err := json.Unmarshal([]byte(ts.savedJSON("BINANCE:BTCUSDT")), &after); err != nil {
		t.Fatal(err)
	}
	if string(after[0]["text"]) != `"support"` || len(after[0]) != len(before[0])+1 {
		t.Fatalf("A is %v", after[0])
	}
	for k, v := range before[0] {
		if string(after[0][k]) != string(v) {
			t.Errorf("%s was %s and is %s", k, v, after[0][k])
		}
	}
}

// Undo after Esc in the empty box of a new Text takes the Text away and nothing else: TradingView's stack has
// "create text" on top then. With the empty box still open, the header's Undo does the same.
func TestUndoAfterAnEmptyNewTextTakesOnlyIt(t *testing.T) {
	for _, esc := range []bool{true, false} {
		ts, _ := drawShell(t)
		ts.w.Press("T", key.ModAlt)
		ts.w.Click(ts.inChart(0.3, 0.6))
		ts.w.Click(ts.inChart(0.6, 0.3))
		ts.w.Frame()
		if n := len(ts.savedDrawings("BINANCE:BTCUSDT")); n != 3 {
			t.Fatalf("the Trendline wasn't drawn: %d drawings", n)
		}
		ts.armTool("text")
		ts.w.Click(ts.inChart(0.4, 0.8))
		ts.w.Frame()
		id := ts.text.id
		if esc {
			ts.w.Press(key.NameEscape, 0)
			ts.undoKey()
		} else {
			ts.undo() // the header's Undo, with the box open
			ts.w.Frame()
		}
		if n := len(ts.savedDrawings("BINANCE:BTCUSDT")); n != 3 {
			t.Errorf("Esc %v: undo took the Trendline too: %d drawings", esc, n)
		}
		if _, ok := ts.chart.TextRect(id); ok || ts.text.open || ts.text.left != nil {
			t.Errorf("Esc %v: the empty Text is still there", esc)
		}
		if e, ok := ts.undos.CanUndo(); !ok || e.Label != "create trendline" {
			t.Errorf("Esc %v: the next undo is %q", esc, e.Label)
		}
	}
}

// A click on the header's Undo with the empty box of a new Text open is ⌘Z: its press takes the keyboard from
// the box, and the release takes the Text away and nothing else.
func TestTheHeadersUndoTakesOnlyAnEmptyNewText(t *testing.T) {
	ts, _ := drawShell(t)
	ts.w.Press("T", key.ModAlt)
	ts.w.Click(ts.inChart(0.3, 0.6))
	ts.w.Click(ts.inChart(0.6, 0.3))
	ts.w.Frame()
	ts.armTool("text")
	ts.w.Click(ts.inChart(0.4, 0.8))
	ts.w.Frame()
	id := ts.text.id
	ts.w.Click(centre(button(t, ts.w, "Undo create text")))
	ts.w.Frame()
	if n := len(ts.savedDrawings("BINANCE:BTCUSDT")); n != 3 {
		t.Errorf("a click on Undo took the Trendline too: %d drawings", n)
	}
	if _, ok := ts.chart.TextRect(id); ok || ts.text.open || ts.text.left != nil {
		t.Error("the empty Text is still there")
	}
}

// Placing a Text is a new edit, as TradingView's "create text": what could be redone before it can't be after,
// even when the Text goes again unwritten.
func TestANewTextEndsWhatCouldBeRedone(t *testing.T) {
	ts, _ := drawShell(t)
	ts.w.Press("T", key.ModAlt)
	ts.w.Click(ts.inChart(0.3, 0.6))
	ts.w.Click(ts.inChart(0.6, 0.3))
	ts.w.Frame()
	ts.undoKey()
	if n := len(ts.savedDrawings("BINANCE:BTCUSDT")); n != 2 {
		t.Fatalf("the Trendline wasn't undone: %d drawings", n)
	}
	ts.armTool("text")
	ts.w.Click(ts.inChart(0.4, 0.8))
	ts.w.Frame()
	ts.w.Press(key.NameEscape, 0)
	ts.undoKey()
	ts.w.Press("Y", key.ModCommand)
	ts.w.Frame()
	if n := len(ts.savedDrawings("BINANCE:BTCUSDT")); n != 2 {
		t.Errorf("redo brought the Trendline back: %d drawings", n)
	}
	if _, ok := ts.undos.CanRedo(); ok {
		t.Error("something can still be redone")
	}
}

// With nothing else to undo, the header's Undo is enabled while a new Text's box is open, reads "Undo create
// text", and a click on it takes the Text away, as ⌘Z does; nothing was written, and then it is disabled.
func TestTheHeadersUndoIsEnabledForANewText(t *testing.T) {
	ts := openTestShell(t, exitState, &memPrefs{}, image.Pt(1280, 800), 1)
	waitForLoad(t, ts.Shell, ts.w, ts.data)
	ts.w.Frame()
	before := string(ts.store.Raw())
	if tip := ts.undoTip(true); tip.Name != "Undo" {
		t.Fatalf("at the start the Undo button reads %q", tip.Name)
	}
	ts.armTool("text")
	ts.w.Click(ts.inChart(0.4, 0.5))
	ts.w.Frame()
	if !ts.text.open {
		t.Fatal("no text box")
	}
	id := ts.text.id
	if ts.header.undo.Disabled || ts.header.undo.Tip.Name != "Undo create text" {
		t.Fatalf("with the box open the Undo button is disabled (%v) and reads %q", ts.header.undo.Disabled, ts.header.undo.Tip.Name)
	}
	ts.w.Click(centre(button(t, ts.w, "Undo create text")))
	ts.w.Frame()
	ts.w.Frame()
	if _, ok := ts.chart.TextRect(id); ok || ts.text.open || ts.text.left != nil {
		t.Error("the click on Undo left the Text")
	}
	if after := string(ts.store.Raw()); after != before {
		t.Errorf("the state changed: %s", after)
	}
	if !ts.header.undo.Disabled || ts.header.undo.Tip.Name != "Undo" {
		t.Errorf("afterwards the Undo button is enabled, reading %q", ts.header.undo.Tip.Name)
	}
	// With words typed, undo writes the Text and takes its words back first.
	ts.armTool("text")
	ts.w.Click(ts.inChart(0.4, 0.5))
	ts.w.Frame()
	ts.w.Type("hi")
	ts.w.Frame()
	if ts.header.undo.Disabled || ts.header.undo.Tip.Name != "Undo change text text" {
		t.Errorf("with words in the box the Undo button reads %q", ts.header.undo.Tip.Name)
	}
}
