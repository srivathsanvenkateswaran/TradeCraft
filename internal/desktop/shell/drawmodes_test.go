package shell

import (
	"image"
	"slices"
	"testing"

	"gioui.org/io/key"

	"tradecraft/internal/desktop/chart"
	"tradecraft/internal/desktop/icons"
)

// pickRow opens the menu of the column's button key and clicks its row label.
func (ts *testShell) pickRow(t *testing.T, key, label string) {
	t.Helper()
	if !ts.barMenuOpen(key) {
		ts.openStrip(t, key)
	}
	r, ok := ts.w.FindButtonIn(label, ts.bar.menu.menu.Rect())
	if !ok {
		t.Fatalf("%s's menu has no row %q: %q", key, label, ts.menuRows())
	}
	ts.w.Click(float32(r.Min.X+r.Max.X)/2, float32(r.Min.Y+r.Max.Y)/2)
	ts.w.Frame()
}

// keptCursor is Prefs.Draw.Cursor.
func (ts *testShell) keptCursor() string {
	var id string
	ts.prefs.view(func(p *Prefs) { id = p.Draw.Cursor })
	return id
}

func TestCursorsFlyout(t *testing.T) {
	ts := barShell(t, nil)
	ts.openStrip(t, "cursor")
	want := []string{"Cross (picked)", "Horizontal cursor", "Vertical cursor", "Dot", "Arrow", "—", "Eraser"}
	if got := ts.menuRows(); !slices.Equal(got, want) {
		t.Errorf("the Cursors flyout is %q, want %q", got, want)
	}
	if b := ts.barItem(t, "cursor").b; b.ArrowTip.Name != "Cursors" || b.Tip.Name != "Cross" || !b.Open {
		t.Errorf("the Cursors button is %q with the strip %q, open %v", b.Tip.Name, b.ArrowTip.Name, b.Open)
	}
}

// A cursor picked from the flyout is the chart's mode and the button's, is kept, and a new window starts on it.
func TestPickingACursorIsKept(t *testing.T) {
	ts := barShell(t, nil)
	ts.pickRow(t, "cursor", "Dot")
	if ts.keptCursor() != "dot" || ts.chart.Cursor() != chart.CursorDot {
		t.Errorf("after Dot the kept cursor is %q and the chart's %v", ts.keptCursor(), ts.chart.Cursor())
	}
	if b := ts.barItem(t, "cursor").b; b.Icon != icons.CursorDot || b.Tip.Name != "Dot" || !b.Active {
		t.Errorf("the Cursors button shows %q, active %v", b.Tip.Name, b.Active)
	}
	ts.openStrip(t, "cursor")
	if got := ts.menuRows(); !slices.Contains(got, "Dot (picked)") {
		t.Errorf("reopened, the flyout is %q", got)
	}
	ts.Close()
	ts = openTestShell(t, drawingsState(), ts.mem, image.Pt(1280, 800), 1)
	ts.w.Frame()
	if ts.chart.Cursor() != chart.CursorDot || ts.barItem(t, "cursor").b.Icon != icons.CursorDot {
		t.Errorf("a new window starts on %v", ts.chart.Cursor())
	}
}

// The Eraser isn't kept: it is on until something ends it, and a new window starts on the kept mode.
func TestTheEraserIsNotKept(t *testing.T) {
	ts := barShell(t, nil)
	ts.pickRow(t, "cursor", "Arrow")
	ts.pickRow(t, "cursor", "Eraser")
	if ts.chart.Cursor() != chart.CursorEraser || ts.keptCursor() != "arrow" {
		t.Errorf("with the Eraser the chart's mode is %v and the kept one %q", ts.chart.Cursor(), ts.keptCursor())
	}
	if b := ts.barItem(t, "cursor").b; b.Icon != icons.Eraser || !b.Active {
		t.Errorf("the Cursors button shows %q, active %v", b.Tip.Name, b.Active)
	}
	ts.Close()
	ts = openTestShell(t, drawingsState(), ts.mem, image.Pt(1280, 800), 1)
	ts.w.Frame()
	if ts.chart.Cursor() != chart.CursorArrow {
		t.Errorf("a new window starts on %v", ts.chart.Cursor())
	}
}

// Each drawing the Eraser takes is a removal with its own undo entry; ⌘Z brings each back.
func TestErasingIsOneUndo(t *testing.T) {
	ts, writes := drawShell(t)
	ts.pickRow(t, "cursor", "Eraser")
	for _, id := range []string{"A", "B"} {
		x, y := ts.onDrawing(t, id)
		ts.w.Click(x, y)
		ts.w.Frame()
	}
	if got := drawingIDs(ts.savedDrawings("BINANCE:BTCUSDT")); len(got) != 0 || *writes != 2 {
		t.Fatalf("after erasing two the symbol has %v, in %d writes", got, *writes)
	}
	if ts.chart.Cursor() != chart.CursorEraser {
		t.Error("the Eraser went off after erasing")
	}
	ts.w.Press("Z", key.ModShortcut)
	ts.w.Frame()
	if got := drawingIDs(ts.savedDrawings("BINANCE:BTCUSDT")); !slices.Equal(got, []string{"A"}) && !slices.Equal(got, []string{"B"}) {
		t.Errorf("one ⌘Z brought back %v", got)
	}
	ts.w.Press("Z", key.ModShortcut)
	ts.w.Frame()
	if got := drawingIDs(ts.savedDrawings("BINANCE:BTCUSDT")); len(got) != 2 {
		t.Errorf("two ⌘Z brought back %v", got)
	}
}

// Esc ends the Eraser, and the kept mode is the chart's again.
func TestEscEndsTheEraser(t *testing.T) {
	ts := barShell(t, nil)
	ts.pickRow(t, "cursor", "Eraser")
	ts.w.Press(key.NameEscape, 0)
	ts.w.Frame()
	if ts.chart.Cursor() != chart.CursorCross || ts.barItem(t, "cursor").b.Icon != icons.CursorCross {
		t.Errorf("after Esc the mode is %v", ts.chart.Cursor())
	}
	// A tool armed ends it too.
	ts.pickRow(t, "cursor", "Eraser")
	ts.w.Press("T", key.ModAlt)
	ts.w.Frame()
	if ts.chart.Tool() != "trend" || ts.chart.Cursor() != chart.CursorCross {
		t.Errorf("after ⌥T the tool is %q and the mode %v", ts.chart.Tool(), ts.chart.Cursor())
	}
}

// Picking a cursor disarms the armed tool, and the cursor's button is the active one.
func TestPickingACursorDisarms(t *testing.T) {
	ts := barShell(t, nil)
	ts.clickBar(t, "group:trend")
	ts.pickRow(t, "cursor", "Vertical cursor")
	if ts.chart.Tool() != "" || !ts.barItem(t, "cursor").b.Active || ts.chart.Cursor() != chart.CursorVLine {
		t.Errorf("after Vertical cursor the tool is %q and the mode %v", ts.chart.Tool(), ts.chart.Cursor())
	}
	ts.clickBar(t, "group:trend")
	ts.clickBar(t, "cursor")
	if ts.chart.Tool() != "" || ts.chart.Cursor() != chart.CursorVLine {
		t.Errorf("a click on the Cursors button left %q armed and the mode %v", ts.chart.Tool(), ts.chart.Cursor())
	}
}
