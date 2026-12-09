package shell

import (
	"image"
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

// An entry whose drawing the other window removed is dropped, and the one before it is undone.
func TestUndoOfAVanishedDrawingIsDropped(t *testing.T) {
	ts, writes := drawShell(t)
	ts.removeDrawing("B")
	ts.w.Frame()
	x, y := ts.onDrawing(t, "A")
	ts.w.Drag(x, y, x+60, y+30, 5)
	ts.w.Frame()
	ts.remote(t) // A goes too
	w := *writes
	ts.undoKey()
	if got := drawingIDs(ts.savedDrawings("BINANCE:BTCUSDT")); len(got) != 1 || got[0] != "B" || *writes != w+1 {
		t.Errorf("after ⌘Z, %d writes and %v", *writes-w, got)
	}
	if _, ok := ts.undos.CanUndo(); ok {
		t.Error("something is left to undo")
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

// Undo after the other window moved the same drawing puts it back where this window had it before its own
// edit: the last change wins (decision 3), here the undo.
func TestUndoAfterARemoteMoveOfTheSameDrawing(t *testing.T) {
	ts, _ := drawShell(t)
	before := oneJSON(t, ts.savedDrawings("BINANCE:BTCUSDT")[0])
	x, y := ts.onDrawing(t, "A")
	ts.w.Drag(x, y, x+60, y+30, 5)
	ts.w.Frame()
	ts.remote(t, trendJSON("A", 400, 104, 420, 116), trendJSON("B", 430, 118, 470, 103))
	ts.undoKey()
	if got := oneJSON(t, ts.savedDrawings("BINANCE:BTCUSDT")[0]); got != before {
		t.Errorf("after ⌘Z A is %s, want this window's before, %s", got, before)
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
