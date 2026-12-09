package shell

import (
	"image"
	"testing"

	"gioui.org/io/key"

	"tradecraft/internal/state"
)

// stateTf is the interval the state has.
func (ts *testShell) savedTf() string {
	var tf string
	ts.store.View(func(st *state.State) {
		if len(st.Panes) > 0 && st.Panes[0].TF != nil {
			tf = *st.Panes[0].TF
		}
	})
	return tf
}

// A change of interval from the header's menu is an undo step, "change resolution" (measurements 30.6):
// ⌘Z goes back to the interval before, ⌘Y forth, and neither pushes.
func TestAnIntervalChangeIsAnUndoEntry(t *testing.T) {
	ts := openTestShell(t, `{"panes":[{"symbol":"BINANCE:BTCUSDT","tf":"1D"}],"active":0}`, &memPrefs{}, image.Pt(1280, 800), 1)
	waitForLoad(t, ts.Shell, ts.w, ts.data)
	press(t, ts.w, "Chart interval")
	ts.w.Click(centre(button(t, ts.w, "1 hour")))
	ts.w.Frame()
	if ts.savedTf() != "1h" {
		t.Fatalf("the interval is %q", ts.savedTf())
	}
	if e, ok := ts.undos.CanUndo(); !ok || e.Label != "change resolution" || e.Interval == nil {
		t.Fatalf("the entry is %+v, %v", e, ok)
	}
	ts.w.Frame()
	if tip := ts.header.undo.Tip.Name; tip != "Undo change resolution" {
		t.Errorf("the tooltip is %q", tip)
	}
	ts.undoKey()
	if ts.savedTf() != "1D" {
		t.Errorf("after ⌘Z the interval is %q", ts.savedTf())
	}
	if _, ok := ts.undos.CanUndo(); ok {
		t.Error("⌘Z pushed an entry")
	}
	ts.redoKey()
	if ts.savedTf() != "1h" {
		t.Errorf("after ⌘Y the interval is %q", ts.savedTf())
	}
}

func TestTheIntervalBoxIsAnEntry(t *testing.T) {
	ts := openTestShell(t, `{"panes":[{"symbol":"BINANCE:BTCUSDT","tf":"1D"}],"active":0}`, &memPrefs{}, image.Pt(1280, 800), 1)
	waitForLoad(t, ts.Shell, ts.w, ts.data)
	ts.w.Press("4", 0)
	ts.w.Frame()
	ts.w.Type("h")
	ts.w.Press(key.NameReturn, 0)
	ts.w.Frame()
	if ts.savedTf() != "4h" {
		t.Fatalf("the interval is %q", ts.savedTf())
	}
	if e, _ := ts.undos.CanUndo(); e.Interval == nil || e.Interval.Before != "1D" || e.Interval.After != "4h" {
		t.Errorf("the entry is %+v", e)
	}
}

// A range tab sets the interval as part of its range and pushes nothing (P).
func TestARangeTabIsNot(t *testing.T) {
	ts := openTestShell(t, `{"panes":[{"symbol":"BINANCE:BTCUSDT","tf":"1h"}],"active":0}`, &memPrefs{}, image.Pt(1280, 800), 1)
	waitForLoad(t, ts.Shell, ts.w, ts.data)
	press(t, ts.w, "5D")
	ts.w.Frame()
	if _, ok := ts.undos.CanUndo(); ok {
		t.Error("a range tab pushed an entry")
	}
}

// A Trendline drawn on 1h, then 1D: two ⌘Z take back the interval and then the drawing.
func TestUndoAcrossAnIntervalChange(t *testing.T) {
	ts, _ := drawShell(t)
	ts.place()
	press(t, ts.w, "Chart interval")
	ts.w.Click(centre(button(t, ts.w, "1 day")))
	ts.w.Frame()
	waitForLoad(t, ts.Shell, ts.w, ts.data)
	ts.undoKey()
	if ts.savedTf() != "1h" || len(ts.savedDrawings("BINANCE:BTCUSDT")) != 3 {
		t.Errorf("after one ⌘Z: %q, %d drawings", ts.savedTf(), len(ts.savedDrawings("BINANCE:BTCUSDT")))
	}
	ts.undoKey()
	if len(ts.savedDrawings("BINANCE:BTCUSDT")) != 2 {
		t.Errorf("after two ⌘Z: %d drawings", len(ts.savedDrawings("BINANCE:BTCUSDT")))
	}
}

// An interval entry whose interval is on screen already, as after another window picked it, is dropped and
// the entry before it taken back, as a drawing entry that applies nothing is.
func TestAnIntervalEntryAlreadyUndoneIsDropped(t *testing.T) {
	ts, _ := drawShell(t)
	ts.removeDrawing("A")
	ts.pickTf("1D")
	waitForLoad(t, ts.Shell, ts.w, ts.data)
	patch(t, ts, "panes", `[{"symbol":"BINANCE:BTCUSDT","tf":"1h"}]`)
	ts.w.Frame()
	waitForLoad(t, ts.Shell, ts.w, ts.data)
	ts.undoKey()
	if got := drawingIDs(ts.savedDrawings("BINANCE:BTCUSDT")); len(got) != 2 {
		t.Errorf("one ⌘Z: the drawings are %v, want A back", got)
	}
	if ts.savedTf() != "1h" {
		t.Errorf("the interval is %q", ts.savedTf())
	}
}
