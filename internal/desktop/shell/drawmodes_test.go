package shell

import (
	"image"
	"slices"
	"strings"
	"testing"
	"time"

	"gioui.org/io/key"

	"tradecraft/internal/desktop/chart"
	"tradecraft/internal/desktop/drawings"
	"tradecraft/internal/desktop/icons"
	"tradecraft/internal/state"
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

// magnetPrefs is Prefs.Draw's magnet and its mode.
func (ts *testShell) magnetPrefs() (bool, string) {
	var on bool
	var mode string
	ts.prefs.view(func(p *Prefs) { on, mode = p.Draw.Magnet, p.Draw.MagnetMode })
	return on, mode
}

func TestMagnetToggles(t *testing.T) {
	ts := barShell(t, nil)
	ts.clickBar(t, "magnet")
	if on, _ := ts.magnetPrefs(); !on || !ts.barItem(t, "magnet").b.On || !ts.chart.Toggles().Magnet.On {
		t.Errorf("after a click the magnet is on in the prefs %v, the button %v, the chart %v", on, ts.barItem(t, "magnet").b.On, ts.chart.Toggles().Magnet)
	}
	ts.clickBar(t, "magnet")
	if on, _ := ts.magnetPrefs(); on || ts.barItem(t, "magnet").b.On || ts.chart.Toggles().Magnet.On {
		t.Error("a second click left the magnet on")
	}
	// The mode is kept while it is off.
	if ts.chart.Toggles().Magnet.Mode != drawings.MagnetStrong {
		t.Errorf("the mode is %v", ts.chart.Toggles().Magnet.Mode)
	}
}

// A first start has the magnet off with Strong as the mode (24.9), and its button the strong icon.
func TestMagnetStartsOffAndStrong(t *testing.T) {
	ts := barShell(t, nil)
	m := ts.chart.Toggles().Magnet
	if m.On || m.Mode != drawings.MagnetStrong || ts.barItem(t, "magnet").b.Icon != icons.MagnetStrong {
		t.Errorf("at the start the magnet is %+v", m)
	}
}

// The Magnets menu: two rows, none picked while the magnet is off; a row turns it on in its mode and closes
// the menu, and is the picked row then.
func TestMagnetsMenu(t *testing.T) {
	ts := barShell(t, nil)
	ts.openStrip(t, "magnet")
	if got, want := ts.menuRows(), []string{"Weak magnet", "Strong magnet"}; !slices.Equal(got, want) {
		t.Errorf("the Magnets menu is %q, want %q", got, want)
	}
	ts.pickRow(t, "magnet", "Weak magnet")
	if on, mode := ts.magnetPrefs(); !on || mode != "weak" || ts.barMenuOpen("magnet") {
		t.Errorf("after Weak magnet: on %v, mode %q, the menu open %v", on, mode, ts.barMenuOpen("magnet"))
	}
	if m := ts.chart.Toggles().Magnet; !m.On || m.Mode != drawings.MagnetWeak || ts.barItem(t, "magnet").b.Icon != icons.Magnet {
		t.Errorf("the chart's magnet is %+v", m)
	}
	ts.openStrip(t, "magnet")
	if got, want := ts.menuRows(), []string{"Weak magnet (picked)", "Strong magnet"}; !slices.Equal(got, want) {
		t.Errorf("reopened, the Magnets menu is %q, want %q", got, want)
	}
	if _, ok := ts.w.Find("Snap to indicators"); ok {
		t.Error("the menu has Snap to indicators")
	}
}

// The magnet's tooltip is ours, on two lines, with ⌘ on a Mac and Ctrl elsewhere, and none of TradingView's
// sentence ("Magnet mode snaps drawings placed near price bars…") in order.
func TestMagnetTooltipIsOurs(t *testing.T) {
	for goos, k := range map[string]string{"darwin": "⌘", "windows": "Ctrl"} {
		ts := openTestShellWith(t, drawingsState(), &memPrefs{}, image.Pt(1280, 800), 1, func(_ *fakeData, c *Config) { c.GOOS = goos })
		ts.w.Frame()
		tip := ts.barItem(t, "magnet").b.Tip
		if tip.Keys.Label(goos) != k || tip.Name == "" || tip.Desc == "" || !strings.Contains(tip.Desc, k) {
			t.Errorf("%s: the magnet's tip is %+v", goos, tip)
		}
		words := strings.Fields(strings.ToLower(tip.Name + " " + tip.Desc))
		if i := slices.Index(words, "magnet"); i >= 0 && i+4 < len(words) && strings.Join(words[i:i+5], " ") == "magnet mode snaps drawings placed" {
			t.Errorf("%s: the tip has TradingView's sentence", goos)
		}
		r := ts.barItem(t, "magnet").rect
		ts.w.Move(20, float32(r.Min.Y+19))
		ts.w.Advance(time.Second)
		name, ok1 := ts.w.Find(tip.Name)
		desc, ok2 := ts.w.Find(tip.Desc)
		if !ok1 || !ok2 || desc.Min.Y < name.Max.Y || desc.Dy() > name.Dy() {
			t.Errorf("%s: the tooltip's lines are at %v and %v", goos, name, desc)
		}
	}
}

// Keep drawing writes settings.stayInDrawMode in one update, which isn't an undo entry.
func TestKeepDrawingWritesTheSetting(t *testing.T) {
	ts := barShell(t, nil)
	updates := 0
	cancel := ts.store.Subscribe(func(c state.Change) {
		if c.Origin == Origin {
			updates++
		}
	})
	defer cancel()
	ts.clickBar(t, "keep")
	var keep *bool
	ts.store.View(func(st *state.State) {
		if st.Settings != nil {
			keep = st.Settings.StayInDrawMode
		}
	})
	if updates != 1 || keep == nil || !*keep {
		t.Errorf("after a click: %d updates, stayInDrawMode %v", updates, keep)
	}
	if _, ok := ts.undos.CanUndo(); ok {
		t.Error("Keep drawing is an undo entry")
	}
	if !ts.barItem(t, "keep").b.On || !ts.chart.Toggles().Keep {
		t.Error("the button or the chart doesn't have Keep drawing on")
	}
}

// The button follows the state: a change made in the browser shows.
func TestKeepDrawingFollowsTheState(t *testing.T) {
	ts := barShell(t, nil)
	patch(t, ts, "settings", `{"stayInDrawMode":true}`)
	ts.w.Frame()
	ts.w.Frame()
	if !ts.barItem(t, "keep").b.On || !ts.chart.Toggles().Keep {
		t.Error("the browser's stayInDrawMode didn't turn the button on")
	}
}

// With Keep drawing on, the tool stays armed: four presses make two Trendlines.
func TestKeepDrawingKeepsTheToolArmed(t *testing.T) {
	ts, _ := drawShell(t)
	ts.clickBar(t, "keep")
	ts.clickBar(t, "group:trend")
	for _, p := range [][2]float32{{0.2, 0.2}, {0.3, 0.4}, {0.5, 0.2}, {0.6, 0.4}} {
		ts.w.Click(ts.inChart(p[0], p[1]))
		ts.w.Frame()
	}
	if got := ts.savedDrawings("BINANCE:BTCUSDT"); len(got) != 4 || ts.chart.Tool() != "trend" {
		t.Errorf("after four presses the symbol has %d drawings and the tool is %q", len(got), ts.chart.Tool())
	}
}
