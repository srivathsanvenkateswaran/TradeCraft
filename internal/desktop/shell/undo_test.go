package shell

import (
	"image"
	"slices"
	"strings"
	"testing"

	"gioui.org/io/key"

	"tradecraft/internal/state"
)

// undoKey and redoKey press ⌘Z and ⌘Y, the test shells' darwin keys, and lay out a frame.
func (ts *testShell) undoKey() { ts.w.Press("Z", key.ModCommand); ts.w.Frame() }
func (ts *testShell) redoKey() { ts.w.Press("Y", key.ModCommand); ts.w.Frame() }

// place arms Trendline with ⌥T and places one with two presses.
func (ts *testShell) place() {
	ts.w.Press("T", key.ModAlt)
	ts.w.Click(ts.inChart(0.3, 0.6))
	ts.w.Click(ts.inChart(0.6, 0.3))
	ts.w.Frame()
}

func TestUndoTakesBackAPlacement(t *testing.T) {
	ts, writes := drawShell(t)
	before := ts.savedJSON("BINANCE:BTCUSDT")
	ts.place()
	placed := ts.savedDrawings("BINANCE:BTCUSDT")
	if len(placed) != 3 {
		t.Fatalf("%d drawings", len(placed))
	}
	ts.undoKey()
	if got := ts.savedJSON("BINANCE:BTCUSDT"); got != before || *writes != 2 {
		t.Errorf("after ⌘Z, %d writes and the list %s, want %s", *writes, got, before)
	}
	ts.redoKey()
	again := ts.savedDrawings("BINANCE:BTCUSDT")
	if len(again) != 3 || *again[2].ID != *placed[2].ID || *writes != 3 {
		t.Errorf("after ⌘Y, %d writes and %v", *writes, drawingIDs(again))
	}
}

func TestUndoAMoveAndARemoval(t *testing.T) {
	ts, _ := drawShell(t)
	before := ts.savedJSON("BINANCE:BTCUSDT")
	x, y := ts.onDrawing(t, "A")
	ts.w.Drag(x, y, x+60, y+30, 5)
	ts.w.Frame()
	ts.w.Click(ts.onDrawing(t, "B"))
	ts.w.Press(key.NameDeleteBackward, 0)
	ts.w.Frame()
	if got := drawingIDs(ts.savedDrawings("BINANCE:BTCUSDT")); len(got) != 1 {
		t.Fatalf("%v", got)
	}
	ts.undoKey()
	if got := drawingIDs(ts.savedDrawings("BINANCE:BTCUSDT")); len(got) != 2 || got[1] != "B" {
		t.Errorf("after one ⌘Z: %v", got)
	}
	ts.undoKey()
	if got := ts.savedJSON("BINANCE:BTCUSDT"); got != before {
		t.Errorf("after two ⌘Z: %s, want %s", got, before)
	}
}

// A removed drawing comes back with the keys this build doesn't know.
func TestUndoRestoresAUnknownKey(t *testing.T) {
	odd := `{"id":"U","type":"trend","points":[{"time":1,"price":2,"x-k":1},{"time":3,"price":4}],"color":"#2962ff","x-unknown":{"z":3},"style":{"width":1,"x-s":[1]}}`
	ts, _ := drawShell(t, odd)
	before := ts.savedJSON("BINANCE:BTCUSDT")
	ts.removeDrawing("U")
	ts.w.Frame()
	ts.undoKey()
	if got := ts.savedJSON("BINANCE:BTCUSDT"); got != before {
		t.Errorf("after ⌘Z: %s, want %s", got, before)
	}
}

func TestRedoIsDroppedByANewEdit(t *testing.T) {
	ts, _ := drawShell(t)
	ts.removeDrawing("A")
	ts.undoKey()
	ts.removeDrawing("B")
	ts.w.Frame()
	if _, ok := ts.undos.CanRedo(); ok {
		t.Error("a redo is left after a new edit")
	}
	ts.redoKey()
	if got := drawingIDs(ts.savedDrawings("BINANCE:BTCUSDT")); len(got) != 1 || got[0] != "A" {
		t.Errorf("%v", got)
	}
}

// With symbol search open and text typed, ⌘Z is the field's.
func TestUndoInATextFieldIsTheFields(t *testing.T) {
	ts, _ := drawShell(t)
	ts.removeDrawing("A")
	ts.w.Frame()
	ts.w.Press("E", 0)
	ts.w.Frame()
	ts.w.Type("TH")
	ts.w.Frame()
	ts.undoKey()
	if got := drawingIDs(ts.savedDrawings("BINANCE:BTCUSDT")); len(got) != 1 {
		t.Errorf("⌘Z in a field undid a drawing edit: %v", got)
	}
}

func TestTheMenusUndoReachesTheStack(t *testing.T) {
	ts, _ := drawShell(t)
	ts.removeDrawing("A")
	ts.Do(CmdUndo)
	ts.w.Frame()
	if got := drawingIDs(ts.savedDrawings("BINANCE:BTCUSDT")); len(got) != 2 {
		t.Errorf("the menu's Undo: %v", got)
	}
	ts.Do(CmdRedo)
	ts.w.Frame()
	if got := drawingIDs(ts.savedDrawings("BINANCE:BTCUSDT")); len(got) != 1 {
		t.Errorf("the menu's Redo: %v", got)
	}
}

// An edit of another symbol than the one on screen is undone there, and a toast says so.
func TestUndoForAnotherSymbol(t *testing.T) {
	ts, _ := drawShell(t)
	ts.removeDrawing("A")
	ts.setSymbol("BINANCE:ETHUSDT")
	waitForLoad(t, ts.Shell, ts.w, ts.data)
	ts.undoKey()
	if got := drawingIDs(ts.savedDrawings("BINANCE:BTCUSDT")); len(got) != 2 {
		t.Errorf("BTCUSDT's list is %v", got)
	}
	if _, ok := ts.w.Find("Undid remove trendline on BTCUSDT"); !ok {
		t.Errorf("no toast: %v", ts.w.Texts())
	}
}

func TestTheButtonsFollowTheStack(t *testing.T) {
	ts, _ := drawShell(t)
	if !ts.header.undo.Disabled || !ts.header.redo.Disabled {
		t.Error("a button is enabled with nothing to undo")
	}
	if ts.header.undo.Tip.Name != "Undo" || ts.header.redo.Tip.Name != "Redo" {
		t.Errorf("the tips are %q and %q", ts.header.undo.Tip.Name, ts.header.redo.Tip.Name)
	}
	ts.place()
	ts.w.Frame()
	if ts.header.undo.Disabled || ts.header.undo.Tip.Name != "Undo create trendline" || ts.header.undo.Tip.Keys.Key != "Z" {
		t.Errorf("after a placement Undo is %+v", ts.header.undo.Button.Tip)
	}
	ts.undoKey()
	ts.w.Frame()
	if ts.header.redo.Disabled || ts.header.redo.Tip.Name != "Redo create trendline" {
		t.Errorf("after ⌘Z Redo is %+v", ts.header.redo.Button.Tip)
	}
}

func TestAClickOnUndo(t *testing.T) {
	ts, _ := drawShell(t)
	ts.removeDrawing("A")
	ts.w.Frame()
	r, ok := ts.w.FindButton("Undo remove trendline")
	if !ok {
		t.Fatal("no Undo button")
	}
	ts.w.Click(float32(r.Min.X+r.Max.X)/2, float32(r.Min.Y+r.Max.Y)/2)
	ts.w.Frame()
	if got := drawingIDs(ts.savedDrawings("BINANCE:BTCUSDT")); len(got) != 2 {
		t.Errorf("%v", got)
	}
}

// Off the Mac, Ctrl+Z and Ctrl+Y.
func TestCtrlZOffTheMac(t *testing.T) {
	ts := openTestShellWith(t, drawingsState(), &memPrefs{}, image.Pt(1280, 800), 1, func(_ *fakeData, c *Config) { c.GOOS = "windows" })
	waitForLoad(t, ts.Shell, ts.w, ts.data)
	ts.removeDrawing("A")
	ts.w.Press("Z", key.ModCommand)
	ts.w.Frame()
	if got := drawingIDs(ts.savedDrawings("BINANCE:BTCUSDT")); len(got) != 1 {
		t.Errorf("⌘Z undid on Windows: %v", got)
	}
	ts.w.Press("Z", key.ModCtrl)
	ts.w.Frame()
	if got := drawingIDs(ts.savedDrawings("BINANCE:BTCUSDT")); len(got) != 2 {
		t.Errorf("Ctrl+Z didn't undo: %v", got)
	}
	ts.w.Press("Y", key.ModCtrl)
	ts.w.Frame()
	if got := drawingIDs(ts.savedDrawings("BINANCE:BTCUSDT")); len(got) != 1 {
		t.Errorf("Ctrl+Y didn't redo: %v", got)
	}
}

// Under an open menu or dialog the menu bar's Undo doesn't reach the drawings, as ⌘Z doesn't off the Mac.
func TestTheMenusUndoWaitsForAnOpenPopup(t *testing.T) {
	ts, _ := drawShell(t)
	ts.removeDrawing("A")
	ts.w.Frame()
	press(t, ts.w, "Main menu")
	ts.Do(CmdUndo)
	ts.w.Frame()
	if got := drawingIDs(ts.savedDrawings("BINANCE:BTCUSDT")); len(got) != 1 {
		t.Errorf("Undo under the main menu changed the drawings: %v", got)
	}
}

// Undo and Redo are in the table of shortcuts that tooltips and menus print from.
func TestUndoAndRedoAreBindings(t *testing.T) {
	got := map[command]string{}
	for _, b := range bindings {
		got[b.Cmd] = b.Keys.Key
		if (b.Cmd == cmdUndo || b.Cmd == cmdRedo) && (b.Keys.Mods != key.ModShortcut || !b.Web) {
			t.Errorf("%v: %+v", b.Cmd, b)
		}
	}
	if got[cmdUndo] != "Z" || got[cmdRedo] != "Y" {
		t.Errorf("Undo is %q and Redo %q", got[cmdUndo], got[cmdRedo])
	}
	u, r := undoKeys("darwin")
	if u.Mods != key.ModCommand || r.Key != "Y" {
		t.Errorf("on a Mac %+v and %+v", u, r)
	}
	if u, _ = undoKeys("windows"); u.Mods != key.ModCtrl {
		t.Errorf("on Windows %+v", u)
	}
}

// Undo after the other window moved the same drawing leaves it where that window put it: this window's move
// isn't there to take back any more. Its entry is dropped, a toast says why, and the step before it waits
// for the next ⌘Z: one ⌘Z never takes back an older step than the one it says.
func TestUndoAfterARemoteMoveOfTheSameDrawing(t *testing.T) {
	ts, writes := drawShell(t)
	ts.removeDrawing("B")
	ts.w.Frame()
	x, y := ts.onDrawing(t, "A")
	ts.w.Drag(x, y, x+60, y+30, 5)
	ts.w.Frame()
	theirs := trendJSON("A", 400, 104, 420, 116)
	ts.remote(t, theirs)
	*writes = 0
	ts.undoKey()
	if got := ts.savedJSON("BINANCE:BTCUSDT"); got != "["+theirs+"]" || *writes != 0 {
		t.Errorf("after ⌘Z, %d writes and the list is %s, want the other window's, %s", *writes, got, theirs)
	}
	if _, ok := ts.w.Find("Can't undo move drawing(s): it was changed in another window"); !ok {
		t.Errorf("no toast: %v", ts.w.Texts())
	}
	if _, ok := ts.undos.CanRedo(); ok {
		t.Error("the move that couldn't be taken back can be redone")
	}
	ts.undoKey()
	if got := drawingIDs(ts.savedDrawings("BINANCE:BTCUSDT")); len(got) != 2 || got[1] != "B" {
		t.Errorf("after a second ⌘Z: %v", got)
	}
}

// Undo of a move of a drawing that another window has removed since does nothing and says so: it doesn't take
// back the step before it (removing B), which the user didn't ask for.
func TestUndoOfAMoveOfADrawingRemovedElsewhere(t *testing.T) {
	ts, writes := drawShell(t)
	ts.removeDrawing("B")
	ts.w.Frame()
	x, y := ts.onDrawing(t, "A")
	ts.w.Drag(x, y, x+60, y+30, 5)
	ts.w.Frame()
	ts.remote(t)
	*writes = 0
	ts.undoKey()
	if got := ts.savedJSON("BINANCE:BTCUSDT"); got != "[]" || *writes != 0 {
		t.Errorf("after ⌘Z, %d writes and the list is %s, want it empty", *writes, got)
	}
	if _, ok := ts.w.Find("Can't undo move drawing(s): it was removed in another window"); !ok {
		t.Errorf("no toast: %v", ts.w.Texts())
	}
	ts.undoKey()
	if got := drawingIDs(ts.savedDrawings("BINANCE:BTCUSDT")); len(got) != 1 || got[0] != "B" {
		t.Errorf("after a second ⌘Z: %v, want B back", got)
	}
}

// Redo of a move that the other window has moved again since the undo does nothing, and says so.
func TestRedoAfterARemoteMoveOfTheSameDrawing(t *testing.T) {
	ts, writes := drawShell(t)
	x, y := ts.onDrawing(t, "A")
	ts.w.Drag(x, y, x+60, y+30, 5)
	ts.w.Frame()
	ts.undoKey()
	theirs := trendJSON("A", 400, 104, 420, 116)
	ts.remote(t, theirs, trendJSON("B", 430, 118, 470, 103))
	*writes = 0
	ts.redoKey()
	if got := oneJSON(t, ts.savedDrawings("BINANCE:BTCUSDT")[0]); got != "["+theirs+"]" || *writes != 0 {
		t.Errorf("after ⌘Y, %d writes and A is %s", *writes, got)
	}
	if _, ok := ts.w.Find("Can't redo move drawing(s): it was changed in another window"); !ok {
		t.Errorf("no toast: %v", ts.w.Texts())
	}
	if _, ok := ts.undos.CanRedo(); ok {
		t.Error("the move can still be redone")
	}
}

// Steps written together are one write and an undo entry each, in order (Text's "create text" and "change
// text text", measurements 30.6).
func TestEditStepsWritesOnceAndPushesEach(t *testing.T) {
	ts, writes := drawShell(t)
	c := trendJSON("C", 450, 105, 470, 107)
	var cd state.Drawing
	st, _ := state.Parse([]byte(`{"drawings":{"S":[` + c + `]}}`))
	ds, _ := st.Drawings.Get("S")
	cd = ds[0]
	ts.editSteps(
		step{"create trendline", func(list []state.Drawing) []state.Drawing { return append(list, cd) }},
		step{"change trendline", func(list []state.Drawing) []state.Drawing {
			col := "#ff0000"
			list[len(list)-1].Color = &col
			return list
		}},
	)
	ts.w.Frame()
	if *writes != 1 {
		t.Errorf("%d writes", *writes)
	}
	if e, _ := ts.undos.CanUndo(); e.Label != "change trendline" {
		t.Errorf("the last entry is %q", e.Label)
	}
	ts.undoKey()
	ds = ts.savedDrawings("BINANCE:BTCUSDT")
	if len(ds) != 3 || *ds[2].Color != "#2962ff" {
		t.Errorf("after one ⌘Z: %v, C's colour %v", drawingIDs(ds), ds[len(ds)-1].Color)
	}
}

// with is a saved drawing's JSON with more members.
func with(drawing, more string) string { return drawing[:len(drawing)-1] + "," + more + "}" }

// ⌘Z after the other window gave the moved drawing a colour and a text takes back the move alone, and ⌘Y
// moves it again: the other window's edits stay through both.
func TestUndoOfAMoveKeepsWhatAnotherWindowChanged(t *testing.T) {
	ts, _ := drawShell(t)
	x, y := ts.onDrawing(t, "A")
	ts.w.Drag(x, y, x+60, y+30, 5)
	ts.w.Frame()
	moved := ts.savedDrawings("BINANCE:BTCUSDT")[0]
	theirs := func(d state.Drawing) string {
		js := oneJSON(t, d)
		js = strings.Replace(js[1:len(js)-1], `"#2962ff"`, `"#00f"`, 1)
		return with(js, `"text":"theirs","zz":1`)
	}
	b := trendJSON("B", 430, 118, 470, 103)
	ts.remote(t, theirs(moved), b)
	ts.undoKey()
	a := trendJSON("A", 440, 104, 480, 116)
	want := "[" + with(strings.Replace(a, `"#2962ff"`, `"#00f"`, 1), `"text":"theirs","zz":1`) + "," + b + "]"
	if same, _ := state.SameJSON([]byte(ts.savedJSON("BINANCE:BTCUSDT")), []byte(want)); !same {
		t.Errorf("after ⌘Z the list is %s, want %s", ts.savedJSON("BINANCE:BTCUSDT"), want)
	}
	ts.redoKey()
	want = "[" + theirs(moved) + "," + b + "]"
	if same, _ := state.SameJSON([]byte(ts.savedJSON("BINANCE:BTCUSDT")), []byte(want)); !same {
		t.Errorf("after ⌘Y the list is %s, want %s", ts.savedJSON("BINANCE:BTCUSDT"), want)
	}
}

// ⌘Z of a placement leaves a drawing that the other window has edited since, drops that entry and says so.
// The removal before it is taken back by the next ⌘Z, not by this one.
func TestUndoOfACreateLeavesADrawingEditedElsewhere(t *testing.T) {
	ts, writes := drawShell(t)
	ts.removeDrawing("B")
	ts.place()
	made := ts.savedDrawings("BINANCE:BTCUSDT")[1]
	js := oneJSON(t, made)
	edited := with(js[1:len(js)-1], `"text":"theirs"`)
	a := trendJSON("A", 440, 104, 480, 116)
	ts.remote(t, a, edited)
	label, _ := ts.undos.CanUndo()
	*writes = 0
	ts.undoKey()
	if got := ts.savedDrawings("BINANCE:BTCUSDT"); len(got) != 2 || got[1].Text == nil || *writes != 0 {
		t.Errorf("after ⌘Z, %d writes and the list %s", *writes, ts.savedJSON("BINANCE:BTCUSDT"))
	}
	if _, ok := ts.w.Find("Can't undo " + label.Label + ": it was changed in another window"); !ok {
		t.Errorf("no toast: %v", ts.w.Texts())
	}
	if _, ok := ts.undos.CanRedo(); ok {
		t.Error("the placement can be redone")
	}
	ts.undoKey()
	got := ts.savedDrawings("BINANCE:BTCUSDT")
	if len(got) != 3 || *got[1].ID != "B" || got[2].Text == nil || *got[2].Text != "theirs" || *writes != 1 {
		t.Errorf("after a second ⌘Z, %d writes and the list %s", *writes, ts.savedJSON("BINANCE:BTCUSDT"))
	}
}

// A file from an earlier version has drawings without an id. ⌘Z of a removal in front of them puts back the
// removed drawing and touches none that another window has put there since.
func TestUndoBesideDrawingsWithoutAnId(t *testing.T) {
	hline := `{"type":"hline","points":[{"time":1,"price":7}]}`
	rect := `{"type":"rect","points":[{"time":1,"price":99},{"time":2,"price":98}]}`
	ts, _ := drawShell(t, hline)
	ts.removeDrawing("A")
	ts.removeDrawing("B")
	ts.w.Frame()
	ts.remote(t, rect)
	ts.undoKey()
	ts.undoKey()
	want := "[" + trendJSON("A", 440, 104, 480, 116) + "," + trendJSON("B", 430, 118, 470, 103) + "," + rect + "]"
	if same, _ := state.SameJSON([]byte(ts.savedJSON("BINANCE:BTCUSDT")), []byte(want)); !same {
		t.Errorf("after ⌘Z the list is %s, want %s", ts.savedJSON("BINANCE:BTCUSDT"), want)
	}
}

// Undo of a change to a chart's own drawing, whose chart has gone from the grid, puts it on no other chart: the
// step is dropped, as a step of the view is, and the one before it is taken back.
func TestUndoPutsAGoneChartsOwnDrawingOnNoOther(t *testing.T) {
	own := strings.Replace(threeScopes, `{"symbol":"BINANCE:BTCUSDT","tf":"1h"}],`,
		`{"symbol":"BINANCE:BTCUSDT","tf":"1h","drawings":[{"id":"c2","type":"hline","symbol":"BINANCE:BTCUSDT","points":[{"time":1,"price":4}]}]}],`, 1)
	for name, change := range map[string]func(*testShell){
		"removed": func(ts *testShell) { ts.removeDrawing("c2") },
		"moved":   func(ts *testShell) { ts.setDrawingScope(ts.slots[1], "c2", scopeLayout) },
	} {
		t.Run(name, func(t *testing.T) {
			ts, _ := bookShell(t, own)
			ts.drawOn(t, 0, "n1") // global
			ts.within(ts.slots[1], func() { change(ts) })
			ts.setGrid("s")
			ts.w.Frame()
			before := ts.shownIDs(0)
			if len(ts.slots) != 1 || !slices.Contains(before, "n1") {
				t.Fatalf("%d charts, the first shows %v", len(ts.slots), before)
			}
			ts.undoKey()
			if sc, ok := ts.scopeOfIn(0, "c2"); ok && sc == scopeChart {
				t.Errorf("the first chart has the other's own drawing: %v", ts.shownIDs(0))
			}
			if slices.Contains(ts.shownIDs(0), "n1") {
				t.Errorf("the step before wasn't taken back: the chart shows %v", ts.shownIDs(0))
			}
		})
	}
}

// Of a step that changed a gone chart's own drawing and a global one, the global one comes back.
func TestUndoOfAMixedStepOfAGoneChart(t *testing.T) {
	ts, _ := bookShell(t, strings.Replace(threeScopes, `"drawings":[{"id":"c1"`, `"drawings":[{"id":"c0"`, 1))
	ts.within(ts.slots[0], func() {
		ts.editDrawings("remove drawings", func([]state.Drawing) []state.Drawing { return nil })
	})
	e, ok := ts.undos.CanUndo()
	if !ok || len(e.Changes) != 3 {
		t.Fatalf("the step has %d changes", len(e.Changes))
	}
	ts.slots[0].id = 1 << 40 // the chart it was made on is another now
	ts.undoKey()
	if got := ts.shownIDs(0); !slices.Equal(got, []string{"l1", "g1"}) {
		t.Errorf("the chart shows %v", got)
	}
}
