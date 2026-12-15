package shell

import (
	"encoding/json"
	"gioui.org/io/pointer"
	"image"
	"slices"
	"strings"
	"testing"
	"time"

	"gioui.org/io/key"

	"tradecraft/internal/desktop/chart"
	"tradecraft/internal/desktop/drawings"
	"tradecraft/internal/desktop/icons"
	"tradecraft/internal/desktop/kit"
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
	want := []string{"Cross (picked)", "Horizontal cursor", "Vertical cursor", "Dot", "Arrow", "—", "Eraser", "—", "Values tooltip on long press"}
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
	ts.undoKey()
	ts.w.Frame()
	if got := drawingIDs(ts.savedDrawings("BINANCE:BTCUSDT")); !slices.Equal(got, []string{"A"}) && !slices.Equal(got, []string{"B"}) {
		t.Errorf("one ⌘Z brought back %v", got)
	}
	ts.undoKey()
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

// withRSI is drawingsState's 1h chart of BTCUSDT with an RSI in its pane, Trendlines A and B and more, and
// the volume off, so that the RSI is the one indicator Remove counts.
func withRSI(more ...string) string {
	st := strings.Replace(drawingsState(more...), `"tf":"1h"}`, `"tf":"1h","indicators":[{"uid":"r1","id":"rsi","params":{}}]}`, 1)
	return strings.Replace(st, `"active":0,`, `"active":0,"settings":{"volume":false},`, 1)
}

// rsiShell is a shell on withRSI(more...) with its bars loaded, and a count of the window's own updates.
func rsiShell(t *testing.T, prefs *memPrefs, more ...string) (*testShell, *int) {
	t.Helper()
	ts := openTestShell(t, withRSI(more...), prefs, image.Pt(1280, 800), 1)
	waitForLoad(t, ts.Shell, ts.w, ts.data)
	ts.w.Frame()
	updates := new(int)
	cancel := ts.store.Subscribe(func(c state.Change) {
		if c.Origin == Origin {
			*updates++
		}
	})
	t.Cleanup(cancel)
	return ts, updates
}

// paneIndicators is the JSON of the state's first pane's indicators.
func (ts *testShell) paneIndicators(t *testing.T) string {
	t.Helper()
	var inds []state.Indicator
	ts.store.View(func(st *state.State) {
		if len(st.Panes) > 0 {
			inds = st.Panes[0].Indicators
		}
	})
	b, err := json.Marshal(inds)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

// lockedC is a locked Trendline C.
var lockedC = strings.Replace(trendJSON("C", 450, 108, 490, 112), `"type"`, `"locked":true,"type"`, 1)

// Lock: the button is on with the closed padlock and "Unlock…", a drag on a drawing pans and moves nothing,
// and the preference is kept over a restart.
func TestLockAll(t *testing.T) {
	prefs := &memPrefs{}
	ts := openTestShell(t, drawingsState(), prefs, image.Pt(1280, 800), 1)
	waitForLoad(t, ts.Shell, ts.w, ts.data)
	ts.w.Frame()
	ts.clickBar(t, "lock")
	b := ts.barItem(t, "lock").b
	if !b.On || b.Icon != icons.Lock || b.Tip.Name != "Unlock drawings and indicators" || !ts.chart.Toggles().LockAll {
		t.Errorf("Lock on: the button is on %v with %q, the chart's LockAll %v", b.On, b.Tip.Name, ts.chart.Toggles().LockAll)
	}
	// TradingView's name, and a description of what it locks: the drawings.
	if d := b.Tip.Desc; !strings.Contains(d, "drawings") || strings.Contains(d, "indicators") {
		t.Errorf("Lock's description is %q", d)
	}
	before := ts.savedJSON("BINANCE:BTCUSDT")
	x, y := ts.onDrawing(t, "A")
	from := ts.chart.RightOffset()
	ts.w.Drag(x, y, x+80, y+30, 4)
	ts.w.Frame()
	if ts.savedJSON("BINANCE:BTCUSDT") != before || ts.chart.RightOffset() == from {
		t.Errorf("a drag on a drawing with Lock on moved it, or didn't pan (offset %v, was %v)", ts.chart.RightOffset(), from)
	}
	ts.Close()
	ts = openTestShell(t, drawingsState(), prefs, image.Pt(1280, 800), 1)
	ts.w.Frame()
	if b := ts.barItem(t, "lock").b; !b.On || !ts.chart.Toggles().LockAll {
		t.Error("Lock isn't on after a restart")
	}
}

// Lock has no menu and no strip: a click at x 46 toggles it (overview, decision 8).
func TestLockHasNoMenu(t *testing.T) {
	ts := barShell(t, nil)
	it := ts.barItem(t, "lock")
	if !it.b.ArrowTip.IsZero() {
		t.Error("Lock has a strip")
	}
	ts.w.Click(46, float32(it.rect.Min.Y+19))
	ts.w.Frame()
	if !ts.barItem(t, "lock").b.On || ts.bar.menu.owner != "" {
		t.Error("a click at x 46 didn't toggle Lock, or opened a menu")
	}
}

// Hide all: no drawing is drawn or hit, the tooltip is "Show all drawings", and a restart keeps it, the
// button shown on with the struck-through eye.
func TestHideAll(t *testing.T) {
	prefs := &memPrefs{}
	ts := openTestShell(t, drawingsState(), prefs, image.Pt(1280, 800), 1)
	waitForLoad(t, ts.Shell, ts.w, ts.data)
	ts.w.Frame()
	x, y := ts.onDrawing(t, "A")
	ts.clickBar(t, "hide")
	ts.w.Frame()
	if _, ok := ts.chart.DrawingBox("A"); ok || !ts.chart.Toggles().HideAll {
		t.Error("with Hide all on, A is still drawn")
	}
	ts.w.Click(x, y)
	ts.w.Frame()
	if id, ok := ts.chart.Selected(); ok {
		t.Errorf("a press where A was selected %s", id)
	}
	if b := ts.barItem(t, "hide").b; !b.On || b.Tip.Name != "Show all drawings" || b.Icon != icons.EyeOff {
		t.Errorf("the Hide button is on %v with %q", b.On, b.Tip.Name)
	}
	ts.Close()
	ts = openTestShell(t, drawingsState(), prefs, image.Pt(1280, 800), 1)
	waitForLoad(t, ts.Shell, ts.w, ts.data)
	ts.w.Frame()
	if b := ts.barItem(t, "hide").b; !b.On || b.Icon != icons.EyeOff || b.Tip.Name != "Show all drawings" {
		t.Error("after a restart the Hide button isn't shown on")
	}
	if _, ok := ts.chart.DrawingBox("A"); ok {
		t.Error("after a restart A is drawn")
	}
	ts.clickBar(t, "hide")
	ts.w.Frame()
	if _, ok := ts.chart.DrawingBox("A"); !ok {
		t.Error("Show all drawings didn't bring A back")
	}
}

// Hide's menu: three rows. Hide indicators hides the studies and leaves the drawings, and writes nothing.
func TestHideOptions(t *testing.T) {
	ts, updates := rsiShell(t, &memPrefs{})
	before := ts.paneIndicators(t)
	ts.openStrip(t, "hide")
	if got, want := ts.menuRows(), []string{"Hide drawings", "Hide indicators", "Hide all"}; !slices.Equal(got, want) {
		t.Errorf("the Hide options are %q, want %q", got, want)
	}
	if r, _ := ts.w.FindButtonIn("Hide drawings", ts.bar.menu.menu.Rect()); r.Dy() != 32 {
		t.Errorf("a row is %d high, want 32", r.Dy())
	}
	ts.pickRow(t, "hide", "Hide indicators")
	ts.w.Frame()
	if !ts.chart.HidesStudies() || ts.chart.Toggles().HideAll || !ts.barItem(t, "hide").b.On {
		t.Errorf("Hide indicators: the studies hidden %v, the drawings hidden %v", ts.chart.HidesStudies(), ts.chart.Toggles().HideAll)
	}
	if _, ok := ts.chart.DrawingBox("A"); !ok {
		t.Error("Hide indicators hid the drawings")
	}
	if ts.paneIndicators(t) != before || *updates != 0 {
		t.Errorf("Hide indicators wrote %d updates; the indicators are %s, were %s", *updates, ts.paneIndicators(t), before)
	}
	ts.pickRow(t, "hide", "Hide all")
	ts.w.Frame()
	if !ts.chart.HidesStudies() || !ts.chart.Toggles().HideAll {
		t.Error("Hide all doesn't hide both")
	}
	ts.clickBar(t, "hide")
	if ts.chart.HidesStudies() || ts.chart.Toggles().HideAll {
		t.Error("the button didn't show both again")
	}
}

// A drawing placed while the drawings are hidden turns Hide off, and shows (P).
func TestDrawingWhileHiddenShowsAllAgain(t *testing.T) {
	ts, _ := drawShell(t)
	ts.clickBar(t, "hide")
	ts.clickBar(t, "group:trend")
	ts.w.Click(ts.inChart(0.3, 0.3))
	ts.w.Click(ts.inChart(0.5, 0.5))
	ts.w.Frame()
	if ts.barItem(t, "hide").b.On || ts.chart.Toggles().HideAll {
		t.Error("Hide is still on after a drawing was placed")
	}
	if _, ok := ts.chart.DrawingBox("A"); !ok {
		t.Error("the drawings aren't shown again")
	}
}

// Remove takes every drawing of the symbol on screen in one update; the other symbol's stay.
func TestRemoveAll(t *testing.T) {
	ts, writes := drawShell(t, trendJSON("C", 450, 108, 490, 112))
	eth := ts.savedJSON("BINANCE:ETHUSDT")
	ts.clickBar(t, "remove")
	if got := ts.savedDrawings("BINANCE:BTCUSDT"); len(got) != 0 || *writes != 1 {
		t.Errorf("after Remove BTCUSDT has %v, in %d writes", drawingIDs(got), *writes)
	}
	if ts.savedJSON("BINANCE:ETHUSDT") != eth {
		t.Error("Remove changed ETHUSDT's drawings")
	}
	if e, ok := ts.undos.CanUndo(); !ok || e.Label != "remove all drawings" {
		t.Errorf("the undo entry is %q", e.Label)
	}
}

// A locked drawing stays, unless "Always remove locked drawings" is on. One the app can't draw stays too, as
// in today's browser version.
func TestRemoveAllSparesLocked(t *testing.T) {
	odd := `{"id":"Z","type":"pitchfork","points":[]}`
	ts, _ := drawShell(t, lockedC, odd)
	ts.clickBar(t, "remove")
	if got := drawingIDs(ts.savedDrawings("BINANCE:BTCUSDT")); !slices.Equal(got, []string{"C", "Z"}) {
		t.Errorf("after Remove BTCUSDT has %v, want the locked C and the unknown Z", got)
	}
	ts.pickRow(t, "remove", "Always remove locked drawings")
	ts.closeBarMenu()
	ts.w.Frame()
	ts.clickBar(t, "remove")
	if got := drawingIDs(ts.savedDrawings("BINANCE:BTCUSDT")); !slices.Equal(got, []string{"Z"}) {
		t.Errorf("with the switch on Remove left %v, want Z", got)
	}
}

// The Remove menu's rows count what each would remove, live, with the singular for 1.
func TestRemoveOptionsCount(t *testing.T) {
	ts, _ := rsiShell(t, &memPrefs{}, trendJSON("C", 450, 108, 490, 112))
	ts.openStrip(t, "remove")
	want := []string{"Remove 3 drawings", "Remove 1 indicator", "Remove 3 drawings & 1 indicator", "—", "Always remove locked drawings"}
	if got := ts.menuRows(); !slices.Equal(got, want) {
		t.Errorf("the Remove options are %q, want %q", got, want)
	}
	ts.removeDrawing("A")
	ts.w.Frame()
	if got := ts.menuRows(); got[0] != "Remove 2 drawings" || got[2] != "Remove 2 drawings & 1 indicator" {
		t.Errorf("after a removal the open menu says %q", got)
	}
	if !ts.barMenuOpen("remove") {
		t.Error("the menu closed")
	}
}

// The third row takes the drawings and the indicator in one update and one undo entry; ⌘Z brings both back
// in one update.
func TestRemoveAllIsOneUndo(t *testing.T) {
	ts, updates := rsiShell(t, &memPrefs{}, lockedC)
	before, inds := ts.savedJSON("BINANCE:BTCUSDT"), ts.paneIndicators(t)
	ts.pickRow(t, "remove", "Remove 2 drawings & 1 indicator")
	if got := drawingIDs(ts.savedDrawings("BINANCE:BTCUSDT")); !slices.Equal(got, []string{"C"}) || ts.paneIndicators(t) != "[]" || *updates != 1 {
		t.Errorf("after the third row: drawings %v, indicators %s, %d updates", got, ts.paneIndicators(t), *updates)
	}
	ts.undoKey()
	ts.w.Frame()
	if ts.savedJSON("BINANCE:BTCUSDT") != before || ts.paneIndicators(t) != inds || *updates != 2 {
		t.Errorf("after ⌘Z: drawings %s, indicators %s, %d updates", ts.savedJSON("BINANCE:BTCUSDT"), ts.paneIndicators(t), *updates)
	}
	ts.redoKey()
	ts.w.Frame()
	if got := drawingIDs(ts.savedDrawings("BINANCE:BTCUSDT")); !slices.Equal(got, []string{"C"}) || ts.paneIndicators(t) != "[]" {
		t.Errorf("after ⌘Y: drawings %v, indicators %s", got, ts.paneIndicators(t))
	}
}

// The switch is kept in the preferences.
func TestTheSwitchIsKept(t *testing.T) {
	prefs := &memPrefs{}
	ts := openTestShell(t, drawingsState(), prefs, image.Pt(1280, 800), 1)
	ts.w.Frame()
	ts.pickRow(t, "remove", "Always remove locked drawings")
	if !ts.removeLocked() {
		t.Fatal("the switch didn't turn on")
	}
	ts.Close()
	b, _ := prefs.saved()
	if !strings.Contains(string(b), `"removeLocked":true`) {
		t.Errorf("saved %s", b)
	}
	ts = openTestShell(t, drawingsState(), prefs, image.Pt(1280, 800), 1)
	ts.w.Frame()
	ts.openStrip(t, "remove")
	if items := ts.bar.menu.menu.Items; !items[len(items)-1].On {
		t.Error("after a restart the switch is off")
	}
}

// paneUIDs is the uids of the state's first pane's indicators, in order.
func (ts *testShell) paneUIDs() []string {
	var uids []string
	ts.store.View(func(st *state.State) {
		if len(st.Panes) > 0 {
			for _, in := range st.Panes[0].Indicators {
				if in.UID != nil {
					uids = append(uids, *in.UID)
				}
			}
		}
	})
	return uids
}

// Undo after Remove brings back the indicators it took, and keeps one added since; redo takes only those
// again. An undo after another symbol is on screen says nothing of a symbol, as the indicators are the pane's.
func TestUndoingRemoveKeepsLaterIndicators(t *testing.T) {
	ts, _ := rsiShell(t, &memPrefs{})
	ts.pickRow(t, "remove", "Remove 1 indicator")
	if got := ts.paneUIDs(); len(got) != 0 {
		t.Fatalf("after Remove the pane has %v", got)
	}
	ema := ts.addIndicator("ema")
	ts.w.Frame()
	ts.undoKey()
	if got := ts.paneUIDs(); !slices.Equal(got, []string{"r1", ema}) {
		t.Errorf("after ⌘Z the pane has %v, want r1 and the EMA added since", got)
	}
	ts.redoKey()
	if got := ts.paneUIDs(); !slices.Equal(got, []string{ema}) {
		t.Errorf("after ⌘Y the pane has %v, want the EMA alone", got)
	}
	ts.setSymbol("BINANCE:ETHUSDT")
	ts.w.Frame()
	ts.undoKey()
	if got := ts.paneUIDs(); !slices.Equal(got, []string{"r1", ema}) {
		t.Errorf("after ⌘Z on ETHUSDT the pane has %v", got)
	}
	for _, x := range ts.w.Texts() {
		if strings.HasPrefix(x.Text, "Undid") {
			t.Errorf("an undo of the pane's indicators says %q", x.Text)
		}
	}
}

// An entry whose indicators are all back already, as the other window put them back, changes nothing and is
// dropped: the undo goes to the entry before it.
func TestAStaleIndicatorsEntryIsDropped(t *testing.T) {
	ts, _ := rsiShell(t, &memPrefs{})
	ts.removeDrawing("A")
	ts.pickRow(t, "remove", "Remove 1 indicator")
	patch(t, ts, "panes", `[{"symbol":"BINANCE:BTCUSDT","tf":"1h","indicators":[{"uid":"r1","id":"rsi","params":{}}]}]`)
	ts.w.Frame()
	ts.undoKey()
	if got := drawingIDs(ts.savedDrawings("BINANCE:BTCUSDT")); !slices.Contains(got, "A") {
		t.Errorf("⌘Z didn't go on to the removal of A: %v", got)
	}
	if got := ts.paneUIDs(); !slices.Equal(got, []string{"r1"}) {
		t.Errorf("the pane has %v", got)
	}
}

// With Lock on, every drawing counts as locked, as for the Eraser: Remove takes none unless "Always remove
// locked drawings" is on, and its menu counts none (P).
func TestRemoveSparesEverythingWhileLocked(t *testing.T) {
	ts, writes := drawShell(t)
	ts.clickBar(t, "lock")
	ts.clickBar(t, "remove")
	if got := drawingIDs(ts.savedDrawings("BINANCE:BTCUSDT")); len(got) != 2 || *writes != 0 {
		t.Errorf("with Lock on Remove left %v in %d writes, want A and B and no write", got, *writes)
	}
	ts.openStrip(t, "remove")
	if got := ts.menuRows(); got[0] != "Remove 0 drawings" {
		t.Errorf("with Lock on the menu says %q", got[0])
	}
	ts.pickRow(t, "remove", "Always remove locked drawings")
	ts.closeBarMenu()
	ts.w.Frame()
	ts.clickBar(t, "remove")
	if got := ts.savedDrawings("BINANCE:BTCUSDT"); len(got) != 0 {
		t.Errorf("with the switch on Remove left %v", drawingIDs(got))
	}
}

// shownVolume is the state's settings.volume, nil when it has none.
func (ts *testShell) shownVolume() *bool {
	var v *bool
	ts.store.View(func(st *state.State) {
		if st.Settings != nil {
			v = st.Settings.Volume
		}
	})
	return v
}

// Remove counts the volume as an indicator, as tradingview.com's "Remove 1 indicator" with its default
// Volume does (the comparison of 2026-12-09); taking it turns the volume off, and undo turns it on again.
func TestRemoveCountsTheVolume(t *testing.T) {
	ts, _ := drawShell(t)
	ts.openStrip(t, "remove")
	if got := ts.menuRows(); got[1] != "Remove 1 indicator" || got[2] != "Remove 2 drawings & 1 indicator" {
		t.Fatalf("with the volume shown the menu is %q", got)
	}
	ts.pickRow(t, "remove", "Remove 1 indicator")
	if v := ts.shownVolume(); v == nil || *v || ts.shown.Volume {
		t.Errorf("after Remove the volume is %v", v)
	}
	ts.undoKey()
	if v := ts.shownVolume(); v != nil && !*v || !ts.shown.Volume {
		t.Errorf("after ⌘Z the volume is %v", v)
	}
	ts.redoKey()
	if ts.shown.Volume {
		t.Error("after ⌘Y the volume shows")
	}
}

// A volume hidden with the legend's eye, whose row stays with Show, is an indicator too: Remove counts it and
// takes its row, and undo brings the hidden row back (P).
func TestRemoveTakesAHiddenVolume(t *testing.T) {
	ts, _ := drawShell(t)
	ts.toggleVolume()
	ts.w.Frame()
	if !ts.chart.VolumeHidden {
		t.Fatal("the hidden volume has no row")
	}
	ts.openStrip(t, "remove")
	if got := ts.menuRows(); got[1] != "Remove 1 indicator" {
		t.Fatalf("with the volume hidden the menu is %q", got)
	}
	ts.pickRow(t, "remove", "Remove 1 indicator")
	if ts.chart.VolumeHidden || ts.studies.volumeRow {
		t.Error("after Remove the hidden volume's row is still there")
	}
	ts.undoKey()
	if !ts.chart.VolumeHidden || ts.shown.Volume {
		t.Errorf("after ⌘Z the volume is shown %v with a hidden row %v, want hidden with its row", ts.shown.Volume, ts.chart.VolumeHidden)
	}
	ts.redoKey()
	if ts.chart.VolumeHidden {
		t.Error("after ⌘Y the hidden row is back")
	}
}

// The Cursors flyout ends with the switch "Values tooltip on long press", on at first (24.4). Off writes holdTip
// false and the chart's flag follows; the menu stays open, as a switch's does.
func TestTheSwitchInTheCursorsFlyout(t *testing.T) {
	prefs := &memPrefs{}
	ts := openTestShell(t, drawingsState(), prefs, image.Pt(1280, 800), 1)
	waitForLoad(t, ts.Shell, ts.w, ts.data)
	ts.w.Frame()
	if !ts.chart.HoldTip {
		t.Fatal("the values tooltip is off at first")
	}
	ts.openStrip(t, "cursor")
	items := ts.bar.menu.menu.Items
	last := items[len(items)-1]
	if last.Label != holdTipName || last.Trailing != kit.TrailingSwitch || !last.On {
		t.Fatalf("the flyout's last row is %+v", last)
	}
	ts.pickRow(t, "cursor", holdTipName)
	if ts.chart.HoldTip || !ts.barMenuOpen("cursor") {
		t.Errorf("after the switch: the chart's flag %v, the menu open %v", ts.chart.HoldTip, ts.barMenuOpen("cursor"))
	}
	ts.Close()
	if b, _ := prefs.saved(); !strings.Contains(string(b), `"holdTip":false`) {
		t.Errorf("the preferences are %s", b)
	}
}

// A shell told it is about to close draws a frame that shows the normal pointer over the chart where the Dot
// hid it: a window that goes with the pointer hidden may leave it so.
func TestTheClosingFrameShowsTheNormalPointer(t *testing.T) {
	ts := barShell(t, nil)
	ts.pickRow(t, "cursor", "Dot")
	ts.w.Move(500, 400)
	ts.w.Frame()
	ts.w.Frame()
	if c := ts.w.Cursor(); c != pointer.CursorNone {
		t.Fatalf("with the Dot over the chart the pointer is %v, want none", c)
	}
	if !ts.PrepareClose() {
		t.Fatal("PrepareClose says nothing is hidden")
	}
	ts.w.Frame()
	ts.w.Frame()
	if c := ts.w.Cursor(); c != pointer.CursorDefault {
		t.Errorf("after the closing frame the pointer is %v, want the normal one", c)
	}
}
