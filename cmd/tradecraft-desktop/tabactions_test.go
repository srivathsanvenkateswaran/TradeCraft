package main

import (
	"image"
	"slices"
	"sync/atomic"
	"testing"

	"gioui.org/io/key"

	"tradecraft/internal/desktop/kit/kittest"
	"tradecraft/internal/desktop/macmenu"
	"tradecraft/internal/desktop/nativewin"
	"tradecraft/internal/desktop/shell"
	"tradecraft/internal/state"
)

// twoDesk is the desktop of twoWindows on two displays, with a screen for each window and a count of the
// state's changes.
func twoDesk(t *testing.T) (*desktop, *fakeMaker, []*kittest.Window, *atomic.Int32) {
	t.Helper()
	d, m, _ := deskOn(t, deskLayouts, twoWindows, offlineData{}, mainScreen, sideScreen)
	screens := []*kittest.Window{screenOf(t, d.wins[0]), screenOf(t, d.wins[1])}
	for _, s := range screens {
		s.Frame()
	}
	var changes atomic.Int32
	stop := d.state.Subscribe(func(state.Change) { changes.Add(1) })
	t.Cleanup(stop)
	return d, m, screens, &changes
}

func paneOf(d *desktop, id string) (sym, tf string, n int) {
	d.state.View(func(st *state.State) {
		l, _ := st.Layouts.Get(id)
		n = len(l.Panes)
		if n > 0 && l.Panes[0].Symbol != nil && l.Panes[0].TF != nil {
			sym, tf = *l.Panes[0].Symbol, *l.Panes[0].TF
		}
	})
	return
}

// ⌘T: a tab on a new Unnamed layout of one chart with the shown tab's symbol and interval, in one update.
func TestCmdTOpensANewLayoutsTab(t *testing.T) {
	d, _, screens, changes := twoDesk(t)
	w := d.wins[0] // tabs A and B, B shown
	d.menuDo(macmenu.NewTab)
	screens[0].Frame() // the focused window is the first: it runs what the menu posted
	if n := changes.Load(); n != 1 {
		t.Errorf("a new tab changed the state %d times, want once", n)
	}
	if len(w.tabs) != 3 || w.active != 2 {
		t.Fatalf("the window has %d tabs, tab %d shown", len(w.tabs), w.active)
	}
	id := w.tabs[2].layout
	if id == "" || id == "A" || id == "B" || w.shown().sh.LayoutID() != id {
		t.Fatalf("the new tab is on %q, its shell on %q", id, w.shown().sh.LayoutID())
	}
	if sym, tf, n := paneOf(d, id); n != 1 || sym != "B:ONE" || tf != "1h" {
		t.Errorf("the new layout has %d charts, the first %s on %s", n, sym, tf)
	}
	if !w.tabs[1].sh.Hidden() {
		t.Error("the tab shown before isn't hidden")
	}
	if p := savedPrefs(t, d); len(p.Windows[0].Tabs) != 3 || p.Windows[0].Tabs[2].Layout != id || p.Windows[0].Active != 2 {
		t.Errorf("desktop.json has %+v", p.Windows[0])
	}
	// The + button does the same.
	x, y := mid(w.strip.PlusRect())
	screens[0].Click(x, y)
	screens[0].Frame()
	if len(w.tabs) != 4 || w.active != 3 {
		t.Errorf("after + the window has %d tabs, tab %d shown", len(w.tabs), w.active)
	}
}

func mid(r image.Rectangle) (float32, float32) {
	return float32(r.Min.X+r.Max.X) / 2, float32(r.Min.Y+r.Max.Y) / 2
}

// ⌘W closes the shown tab, and the window with its last one; the last window closing quits off the Mac.
func TestTheLastTabClosesTheWindow(t *testing.T) {
	d, m, screens, _ := twoDesk(t)
	d.goos = "linux"
	first, second := d.wins[0], d.wins[1]
	screens[0].Press("W", key.ModShortcut)
	if len(first.tabs) != 1 || first.tabs[0].layout != "A" || first.shown().sh == nil || first.shown().sh.Hidden() {
		t.Fatalf("after ⌘W the first window has %d tabs", len(first.tabs))
	}
	screens[1].Press("W", key.ModShortcut)
	if !m.made()[1].closed || len(d.wins) != 1 || second.tabs[0].sh != nil {
		t.Fatalf("⌘W on the second window's only tab: closed %v, %d windows left", m.made()[1].closed, len(d.wins))
	}
	if d.quitting() {
		t.Fatal("the app quits with a window open")
	}
	screens[0].Press("W", key.ModShortcut)
	if !d.quitting() {
		t.Error("closing the last window's last tab didn't quit")
	}
	if p := savedPrefs(t, d); len(p.Windows) != 1 || len(p.Windows[0].Tabs) != 1 {
		t.Errorf("the last window isn't remembered: %+v", p.Windows)
	}
}

// On a Mac the app stays without a window, and New window opens one.
func TestAMacStaysWithoutAWindow(t *testing.T) {
	d, m, screens, _ := twoDesk(t)
	d.goos = "darwin"
	d.wins[1].closeWindow()
	d.wins[0].closeWindow()
	if d.quitting() || len(d.wins) != 0 {
		t.Fatalf("quitting %v with %d windows", d.quitting(), len(d.wins))
	}
	// A frame that was on its way to a closed window makes no shell again.
	for _, s := range screens {
		s.Frame()
	}
	d.mu.Lock()
	left := len(d.shellsLocked())
	d.mu.Unlock()
	if left != 0 || d.shell != nil {
		t.Fatalf("%d shells are left after every window closed", left)
	}
	if !d.menuEnabled(macmenu.NewWindow) || !d.menuEnabled(macmenu.ReopenTab) || d.menuEnabled(macmenu.Settings) {
		t.Error("without a window New window and Reopen closed tab are the menu's only commands")
	}
	d.menuDo(macmenu.NewWindow)
	if len(d.wins) != 1 || len(m.made()) != 3 || len(d.wins[0].tabs) != 1 {
		t.Fatalf("New window made %d windows", len(d.wins))
	}
	if id := d.wins[0].tabs[0].layout; id == "" || id == "A" || id == "B" {
		t.Errorf("the new window's tab is on %q", id)
	}
}

func TestReopenTheClosedTab(t *testing.T) {
	d, _, screens, _ := twoDesk(t)
	w := d.wins[0]
	if d.canReopen() {
		t.Fatal("a tab can be reopened before one was closed")
	}
	w.closeTab(0) // A, tagged Red
	if l, _ := tabsOf(w); !slices.Equal(l, []string{"B"}) || !d.canReopen() {
		t.Fatalf("after closing the tabs are %v", l)
	}
	d.menuDo(macmenu.ReopenTab)
	screens[0].Frame()
	l, c := tabsOf(w)
	if !slices.Equal(l, []string{"A", "B"}) || c[0] != "Red" || w.active != 0 || w.shown().sh.LayoutID() != "A" {
		t.Errorf("after reopening the tabs are %v, colours %v, shown %d", l, c, w.active)
	}
	if d.canReopen() {
		t.Error("the tab can be reopened twice")
	}
	// A closed window's tabs come back in the window that has the keyboard.
	d.wins[1].closeWindow()
	d.reopenTab()
	screens[0].Frame()
	if l, c := tabsOf(w); !slices.Equal(l, []string{"A", "B", "B"}) || c[2] != "Red" {
		t.Errorf("after reopening the window's tab the tabs are %v, colours %v", l, c)
	}
}

func TestCmdNOpensAWindow(t *testing.T) {
	d, m, _, changes := twoDesk(t)
	d.newWindow(d.wins[0])
	if len(d.wins) != 3 || changes.Load() != 1 {
		t.Fatalf("%d windows after %d changes of the state", len(d.wins), changes.Load())
	}
	o := m.made()[2].opts
	if want := (nativewin.Rect{X: 134, Y: 114, W: 1000, H: 700}); !o.Placed || o.Frame != want {
		t.Errorf("the new window opens with %+v, want %v", o, want)
	}
	nw := d.wins[2]
	if id := nw.tabs[0].layout; len(nw.tabs) != 1 || id == "A" || id == "B" || id == "" {
		t.Errorf("the new window has tabs %+v", nw.tabs)
	}
	if p := savedPrefs(t, d); len(p.Windows) != 3 {
		t.Errorf("desktop.json has %d windows", len(p.Windows))
	}
}

func TestDragOutMakesAWindow(t *testing.T) {
	d, m, _, changes := twoDesk(t)
	w := d.wins[0]
	sh := w.tabs[1].sh
	w.dragOut(1, image.Pt(500, 300), 1)
	if len(d.wins) != 3 || len(w.tabs) != 1 || changes.Load() != 0 {
		t.Fatalf("%d windows, %d tabs left, %d changes of the state", len(d.wins), len(w.tabs), changes.Load())
	}
	o := m.made()[2].opts
	// The window is at (100, 80): the pointer is at (600, 380) on the screen, and the new window's strip under it.
	if want := (nativewin.Rect{X: 600 - 76 - 60, Y: 380 - 17, W: 1000, H: 700}); !o.Placed || o.Frame != want {
		t.Errorf("the new window opens with %+v, want %v", o, want)
	}
	nw := d.wins[2]
	if nw.tabs[0].sh != sh || nw.tabs[0].win.Load() != nw {
		t.Error("the tab didn't move with its shell")
	}
	if w.shown().layout != "A" || w.shown().sh == nil || w.shown().sh.Hidden() {
		t.Error("the tab left behind isn't shown")
	}
	// A window's only tab moves the window.
	nw.dragOut(0, image.Pt(40, 200), 1)
	if f, _ := m.made()[2].Frame(); len(d.wins) != 3 || f.X != o.Frame.X+40-136 || f.Y != o.Frame.Y+200-17 {
		t.Errorf("dragging a window's only tab out left %d windows and the window at %v", len(d.wins), f)
	}
}

func TestDragOntoAnotherWindowMovesTheTab(t *testing.T) {
	d, m, screens, _ := twoDesk(t)
	first, second := d.wins[0], d.wins[1]
	sh := first.tabs[1].sh
	// The second window is at (1600, 100); the first at (100, 80).
	first.dragOut(1, image.Pt(1600-100+300, 100-80+10), 1)
	screens[1].Frame()
	if len(first.tabs) != 1 || len(second.tabs) != 2 || second.active != 1 || second.tabs[1].sh != sh || len(d.wins) != 2 {
		t.Fatalf("the windows have %d and %d tabs", len(first.tabs), len(second.tabs))
	}
	if sh.Hidden() || !second.tabs[0].sh.Hidden() {
		t.Error("the moved tab isn't the shown one of its new window")
	}
	// The last tab of a window takes the window with it.
	first.dragOut(0, image.Pt(1600-100+300, 100-80+10), 1)
	screens[1].Frame()
	if len(d.wins) != 1 || len(second.tabs) != 3 || !m.made()[0].closed {
		t.Errorf("%d windows, the second with %d tabs", len(d.wins), len(second.tabs))
	}
	if second.tabs[2].sh == nil {
		t.Error("the tab's shell was closed with its window")
	}
	if p := savedPrefs(t, d); len(p.Windows) != 1 || len(p.Windows[0].Tabs) != 3 {
		t.Errorf("desktop.json has %+v", p.Windows)
	}
}

func TestTheTabMenu(t *testing.T) {
	d, _, screens, _ := twoDesk(t)
	w, s := d.wins[0], screens[0]
	x, y := mid(w.strip.TabRect(0))
	s.RightClick(x, y)
	s.Frame()
	for _, label := range []string{"Duplicate tab", "Detach tab", "Close", "Close other tabs", "Close tabs to the right", "TAB LINKING",
		"Red", "Green", "Blue", "Yellow", "Orange", "Sky Blue", "Grapes Purple", "Rose", "Purple"} {
		if _, ok := s.Find(label); !ok {
			t.Errorf("the tab menu has no %q", label)
		}
	}
	click(t, s, "Duplicate tab")
	s.Frame()
	if l, c := tabsOf(w); !slices.Equal(l, []string{"A", "A", "B"}) || c[1] != "Red" || w.active != 1 {
		t.Fatalf("after Duplicate tab the tabs are %v, colours %v, shown %d", l, c, w.active)
	}
	x, y = mid(w.strip.TabRect(2))
	s.RightClick(x, y)
	s.Frame()
	click(t, s, "Close other tabs")
	s.Frame()
	if l, _ := tabsOf(w); !slices.Equal(l, []string{"B"}) {
		t.Errorf("after Close other tabs the tabs are %v", l)
	}
}

func TestATabsColourIsSetFromItsMenu(t *testing.T) {
	d, _, screens, _ := twoDesk(t)
	w, s := d.wins[0], screens[0]
	pick := func(tab int, label string) {
		x, y := mid(w.strip.TabRect(tab))
		s.RightClick(x, y)
		s.Frame()
		click(t, s, label)
		s.Frame()
	}
	pick(1, "Green")
	if w.tabs[1].color != "Green" {
		t.Fatalf("the tab's colour is %q", w.tabs[1].color)
	}
	p := savedPrefs(t, d)
	if p.Windows[0].Tabs[1].Color != "Green" || !p.Links["Green"].Symbol || p.Links["Green"].Interval {
		t.Errorf("desktop.json has tab %+v and links %+v", p.Windows[0].Tabs[1], p.Links)
	}
	pick(1, "Green") // its own colour again: unlinked
	if w.tabs[1].color != "" || savedPrefs(t, d).Windows[0].Tabs[1].Color != "" {
		t.Errorf("after its own colour again the tab's colour is %q", w.tabs[1].color)
	}
}

// Off the Mac the window reads the keys the Mac's menu bar has.
func TestTheKeysOffTheMac(t *testing.T) {
	d, _, screens, _ := twoDesk(t)
	d.goos = "linux"
	w, s := d.wins[0], screens[0]
	s.Frame() // the keys a window reads are those of its last frame
	s.Press("T", key.ModShortcut)
	if len(w.tabs) != 3 || w.active != 2 {
		t.Fatalf("Ctrl+T: %d tabs, tab %d shown", len(w.tabs), w.active)
	}
	s.Press("W", key.ModShortcut)
	if len(w.tabs) != 2 {
		t.Fatalf("Ctrl+W: %d tabs", len(w.tabs))
	}
	s.Press("T", key.ModShortcut|key.ModShift)
	s.Frame()
	if len(w.tabs) != 3 {
		t.Errorf("Ctrl+Shift+T: %d tabs", len(w.tabs))
	}
	s.Press("U", key.ModShortcut)
	if len(w.tabs) != 4 || w.tabs[w.active].layout != w.tabs[w.active-1].layout {
		t.Errorf("Ctrl+U: %d tabs", len(w.tabs))
	}
	s.Press("N", key.ModShortcut)
	if len(d.wins) != 3 {
		t.Errorf("Ctrl+N: %d windows", len(d.wins))
	}
	// On a Mac the menu bar has ⌘T, ⌘N and ⇧⌘T: the window doesn't read them a second time.
	d.goos = "darwin"
	s.Frame()
	s.Press("T", key.ModShortcut)
	if len(w.tabs) != 4 {
		t.Errorf("⌘T was read by the window on a Mac: %d tabs", len(w.tabs))
	}
}

// A click on a tab shows it, and a drag along the strip reorders the tabs in desktop.json.
func TestTheStripShowsAndMovesTabs(t *testing.T) {
	d, _, screens, changes := twoDesk(t)
	w, s := d.wins[0], screens[0]
	x, y := mid(w.strip.TabRect(0))
	s.Click(x-30, y)
	s.Frame()
	if w.active != 0 || w.shown().sh == nil || w.shown().sh.LayoutID() != "A" || !w.tabs[1].sh.Hidden() {
		t.Fatalf("after a click on the first tab, tab %d is shown", w.active)
	}
	w.moveTab(0, 1)
	if l, _ := tabsOf(w); !slices.Equal(l, []string{"B", "A"}) || w.active != 1 {
		t.Errorf("after the move the tabs are %v, shown %d", l, w.active)
	}
	if p := savedPrefs(t, d); p.Windows[0].Tabs[0].Layout != "B" || p.Windows[0].Active != 1 {
		t.Errorf("desktop.json has %+v", p.Windows[0])
	}
	if n := changes.Load(); n != 0 {
		t.Errorf("showing and moving tabs changed the state %d times", n)
	}
}

// A tab's title is the symbol, then the price and change its shell told, then "/ " and the layout's name; the
// strip gets them as parts (35.5).
func TestATabsTitleHasTheSymbolThePriceAndTheName(t *testing.T) {
	d, _, _, _ := twoDesk(t)
	w := d.wins[0]
	tab := w.tabs[0]
	got := d.tabLook(tab)
	if got.Symbol != "ONE" || got.Name == "" || got.Price != "" || got.Title != "ONE / "+got.Name {
		t.Fatalf("before a price the tab is %+v", got)
	}
	setQuotes := func(m map[string]shell.TabTitle) { d.tabQuote.Store(&m) }
	setQuotes(map[string]shell.TabTitle{tab.symFull: {Symbol: "ONE", Price: "24,538.20", Change: "1.06%", Dir: -1}})
	got = d.tabLook(tab)
	if got.Price != "24,538.20" || got.Change != "1.06%" || got.Dir != -1 {
		t.Errorf("with a quote the tab is %+v", got)
	}
	// A quote of another symbol isn't shown.
	setQuotes(map[string]shell.TabTitle{"OTHER": {Symbol: "OTHER", Price: "1", Change: "1%", Dir: 1}})
	if got = d.tabLook(tab); got.Price != "" {
		t.Errorf("another symbol's quote shows: %+v", got)
	}
}
