package shell

import (
	"image"
	"slices"
	"testing"
	"time"

	"gioui.org/io/key"
)

// rightClickDrawing right-clicks drawing id and returns where.
func (ts *testShell) rightClickDrawing(t *testing.T, id string) image.Point {
	t.Helper()
	x, y := ts.onDrawing(t, id)
	ts.w.RightClick(x, y)
	ts.w.Frame()
	return image.Pt(int(x), int(y))
}

// drawMenuLabels is the drawing menu's rows, "" for a line.
func (ts *testShell) drawMenuLabels() []string {
	var out []string
	for _, it := range ts.dmenu.menu.Items {
		out = append(out, it.Label)
	}
	return out
}

// The menu's rows: Lock, Remove with ⌫, a line, Sync and its submenu, a line, Settings…; Unlock for a locked
// drawing.
func TestDrawingMenuRows(t *testing.T) {
	ts, _ := drawShell(t)
	ts.rightClickDrawing(t, "A")
	if !ts.dmenu.menu.IsOpen(&ts.host) {
		t.Fatal("no menu")
	}
	if got := ts.drawMenuLabels(); !slices.Equal(got, []string{"Lock", "Remove", "", "Sync", "", "Settings…"}) {
		t.Errorf("the rows are %q", got)
	}
	if !ts.dmenu.menu.Context || ts.dmenu.menu.Items[1].Keys.Key == "" {
		t.Error("not a context menu, or Remove has no keys")
	}
	ts.clickButton(t, "Lock")
	ts.rightClickDrawing(t, "A")
	if got := ts.drawMenuLabels(); got[0] != "Unlock" {
		t.Errorf("a locked drawing's rows are %q", got)
	}
}

// The menu opens at the pointer, and selects the drawing.
func TestTheMenuOpensAtThePointer(t *testing.T) {
	ts, _ := drawShell(t)
	at := ts.rightClickDrawing(t, "A")
	r := ts.dmenu.menu.Rect()
	if d := r.Min.Sub(at); d.X < 0 || d.X > 1 || d.Y < 0 || d.Y > 6 {
		t.Errorf("the menu is at %v, the click at %v", r, at)
	}
	if sel, _ := ts.chart.Selected(); sel != "A" {
		t.Errorf("selected %q", sel)
	}
}

// Remove in the menu: one write, one undo entry.
func TestMenuRemove(t *testing.T) {
	ts, writes := drawShell(t)
	n := ts.undos.Len()
	ts.rightClickDrawing(t, "A")
	ts.clickButton(t, "Remove")
	if ids := drawingIDs(ts.savedDrawings(btc)); slices.Contains(ids, "A") || *writes != 1 || ts.undos.Len() != n+1 {
		t.Errorf("%v, %d writes, %d entries", ids, *writes, ts.undos.Len()-n)
	}
}

// Settings… opens the dialog.
func TestMenuSettingsOpensTheDialog(t *testing.T) {
	ts, _ := drawShell(t)
	ts.rightClickDrawing(t, "A")
	ts.clickButton(t, "Settings…")
	ts.w.Frame()
	if !ts.dset.dialog.IsOpen(&ts.host) || ts.dset.id != "A" {
		t.Error("Settings… didn't open A's dialog")
	}
}

// The drawing removed elsewhere while its menu is open: the menu closes.
func TestTheMenuClosesWhenItsDrawingGoes(t *testing.T) {
	ts, writes := drawShell(t)
	ts.rightClickDrawing(t, "A")
	ts.remote(t, trendJSON("B", 430, 118, 470, 103))
	if ts.dmenu.menu.IsOpen(&ts.host) || *writes != 0 {
		t.Errorf("the menu open %v, %d writes", ts.dmenu.menu.IsOpen(&ts.host), *writes)
	}
}

// On a Mac a Ctrl-click on a drawing opens its menu, in the window and in a page; elsewhere it doesn't.
func TestACtrlClickOpensTheMenuOnAMac(t *testing.T) {
	for _, goos := range []string{"darwin", "windows"} {
		ts := openTestShellWith(t, drawingsState(), &memPrefs{}, image.Pt(1280, 800), 1, func(_ *fakeData, c *Config) { c.GOOS = goos })
		waitForLoad(t, ts.Shell, ts.w, ts.data)
		ts.w.Frame()
		x, y := ts.onDrawing(t, "A")
		ts.w.ClickWith(x, y, key.ModCtrl)
		ts.w.Frame()
		if open := ts.dmenu.menu.IsOpen(&ts.host); open != (goos == "darwin") {
			t.Errorf("%s: a Ctrl-click opened the menu %v", goos, open)
		}
	}
}

// A finger held still on a drawing opens its menu; a tap doesn't.
func TestALongPressOpensTheMenu(t *testing.T) {
	ts, writes := drawShell(t)
	x, y := ts.onDrawing(t, "A")
	ts.w.LongPress(x, y, 100*time.Millisecond)
	ts.w.Frame()
	if ts.dmenu.menu.IsOpen(&ts.host) {
		t.Fatal("a tap opened the menu")
	}
	ts.w.Press(key.NameEscape, 0)
	ts.w.Frame()
	ts.w.LongPress(x, y, time.Second)
	ts.w.Frame()
	if !ts.dmenu.menu.IsOpen(&ts.host) || ts.dmenu.id != "A" {
		t.Errorf("a long press: the menu open %v for %q", ts.dmenu.menu.IsOpen(&ts.host), ts.dmenu.id)
	}
	if *writes != 0 {
		t.Errorf("%d writes", *writes)
	}
}
