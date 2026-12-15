package main

import (
	"image"
	"slices"
	"strings"
	"testing"
	"time"

	"gioui.org/io/key"
	"gioui.org/layout"

	"tradecraft/internal/desktop/kit/kittest"
	"tradecraft/internal/desktop/layouts"
	"tradecraft/internal/desktop/nativewin"
	"tradecraft/internal/state"
)

const oneWindowAB = `{"windows":[{"frame":[100,80,1000,700],"mode":"windowed","tabs":[{"layout":"A"},{"layout":"B"}],"active":1}]}`

// relaunch stops d and launches again on its home with fake windows.
func relaunch(t *testing.T, d *desktop, home interface{}) (*desktop, *fakeMaker) {
	t.Helper()
	if err := d.close(); err != nil {
		t.Fatal(err)
	}
	m := &fakeMaker{}
	d2, err := launchWith(d.home, 0, offlineData{}, m)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { d2.close() })
	return d2, m
}

// A closed tab stays closed at the next launch, also when its layout is the state's open one: closing a tab
// doesn't move layoutId. A layout opened elsewhere while the desktop wasn't running still gets its tab.
func TestAClosedTabStaysClosedAtTheNextLaunch(t *testing.T) {
	d, _, home := deskOn(t, deskLayouts, oneWindowAB, offlineData{}, mainScreen)
	w := d.wins[0]
	s := screenOf(t, w)
	s.Frame()
	w.closeTab(0) // A, the state's open layout
	s.Frame()
	if l, _ := tabsOf(w); !slices.Equal(l, []string{"B"}) {
		t.Fatalf("after the close the tabs are %v", l)
	}
	d2, _ := relaunch(t, d, home)
	if l, _ := tabsOf(d2.wins[0]); !slices.Equal(l, []string{"B"}) {
		t.Fatalf("the closed tab came back: %v", l)
	}
	if got := savedPrefs(t, d2).SeenLayout; got != "A" {
		t.Errorf("desktop.json saw layout %q last", got)
	}
	// While the desktop is stopped, something else opens A again (a new layoutId): not the case here, so make
	// a third layout the open one, as the browser would.
	if err := d2.close(); err != nil {
		t.Fatal(err)
	}
	st, err := state.Open(d2.home.DataDir)
	if err != nil {
		t.Fatal(err)
	}
	st.Update("browser", func(s *state.State) {
		l, _ := s.Layouts.Get("A")
		s.Layouts.Set("C", l)
		id := "C"
		s.LayoutID = &id
	})
	if err := st.Close(); err != nil {
		t.Fatal(err)
	}
	m3 := &fakeMaker{}
	d3, err := launchWith(d2.home, 0, offlineData{}, m3)
	if err != nil {
		t.Fatal(err)
	}
	defer d3.close()
	if l, _ := tabsOf(d3.wins[0]); !slices.Equal(l, []string{"B", "C"}) || d3.wins[0].active != 1 {
		t.Errorf("after C was opened elsewhere the tabs are %v, shown %d", l, d3.wins[0].active)
	}
}

// Beta has changes that aren't saved: autosave is off and it has a draft.
const draftLayouts = `{"settings":{"autosave":false},"layoutId":"A","layouts":{` +
	`"A":{"name":"Alpha","layout":"s","panes":[{"symbol":"A:ONE","tf":"1h"}],"active":0,"opened":9},` +
	`"B":{"name":"Beta","layout":"s","panes":[{"symbol":"B:ONE","tf":"1h"}],"active":0,"opened":5,` +
	`"draft":{"layout":"s","panes":[{"symbol":"B:NEW","tf":"1h"}],"active":0}}}}`

func layoutB(d *desktop) (sym string, draft bool) {
	d.state.View(func(st *state.State) {
		l, _ := st.Layouts.Get("B")
		sym, draft = *l.Panes[0].Symbol, l.Draft != nil
	})
	return
}

// Closing a tab whose layout has unsaved changes asks TradingView Desktop's "Close tab?". "Close without
// saving" drops the changes and "Save and close" keeps them; Esc closes nothing; a tab without unsaved
// changes, and one whose layout another tab shows, closes at once.
func TestCloseTabAsksAboutUnsavedChanges(t *testing.T) {
	for _, answer := range []string{"Close without saving", "Save and close"} {
		d, _, _ := deskOn(t, draftLayouts, oneWindowAB, offlineData{}, mainScreen)
		w := d.wins[0]
		s := screenOf(t, w)
		s.Frame()
		w.closeTab(1)
		s.Frame()
		if len(w.tabs) != 2 {
			t.Fatalf("%s: the tab closed without the question", answer)
		}
		for _, label := range []string{"Close tab?", "Close without saving", "Save and close"} {
			if _, ok := s.Find(label); !ok {
				t.Errorf("the question has no %q", label)
			}
		}
		click(t, s, answer)
		s.Frame()
		s.Frame()
		sym, draft := layoutB(d)
		want := map[string]string{"Close without saving": "B:ONE", "Save and close": "B:NEW"}[answer]
		if l, _ := tabsOf(w); !slices.Equal(l, []string{"A"}) || draft || sym != want {
			t.Errorf("%s: tabs %v, layout B on %s, draft %v; want it closed with %s and no draft", answer, l, sym, draft, want)
		}
	}

	d, _, _ := deskOn(t, draftLayouts, oneWindowAB, offlineData{}, mainScreen)
	w := d.wins[0]
	s := screenOf(t, w)
	s.Frame()
	w.closeTab(1)
	s.Frame()
	s.Press("⎋", 0)
	s.Frame()
	if _, draft := layoutB(d); len(w.tabs) != 2 || !draft || w.ask.dialog.IsOpen(&w.host) {
		t.Errorf("Esc left %d tabs, the draft %v", len(w.tabs), draft)
	}
	w.duplicateTab(1) // a second tab on Beta: closing one loses nothing
	s.Frame()
	w.closeTab(1)
	s.Frame()
	if _, draft := layoutB(d); len(w.tabs) != 2 || !draft {
		t.Errorf("with a second tab on the layout: %d tabs, draft %v", len(w.tabs), draft)
	}
	w.closeTab(0) // Alpha has nothing unsaved
	if l, _ := tabsOf(w); !slices.Equal(l, []string{"B"}) {
		t.Errorf("the tabs are %v", l)
	}
}

// ⌘U on a state without layouts makes its charts a layout first: both tabs are on it, in one update.
func TestDuplicateOnAStateWithoutLayouts(t *testing.T) {
	d, _, _ := deskOn(t, `{"panes":[{"symbol":"X:OLD","tf":"1D"}]}`, "", offlineData{}, mainScreen)
	w := d.wins[0]
	s := screenOf(t, w)
	s.Frame()
	if w.tabs[0].layout != "" {
		t.Fatalf("the first tab is on %q", w.tabs[0].layout)
	}
	changes := 0
	defer d.state.Subscribe(func(state.Change) { changes++ })()
	w.duplicateTab(0)
	s.Frame()
	a, b := w.tabs[0], w.tabs[1]
	if a.layout == "" || a.layout != b.layout || a.sh.LayoutID() != a.layout || b.sh.LayoutID() != a.layout || changes != 1 {
		t.Errorf("the tabs are on %q and %q after %d updates", a.layout, b.layout, changes)
	}
	// A new tab then leaves both where they are.
	w.newTab()
	s.Frame()
	if w.tabs[0].layout != a.layout || w.tabs[2].layout == a.layout {
		t.Errorf("after a new tab the tabs are on %q, %q and %q", w.tabs[0].layout, w.tabs[1].layout, w.tabs[2].layout)
	}
	if p := savedPrefs(t, d); p.Windows[0].Tabs[0].Layout != a.layout {
		t.Errorf("desktop.json has %+v", p.Windows[0].Tabs)
	}
}

// On a Mac whose last window was closed, the window comes back once however many ask at a time, and its
// tabs are no longer closed tabs to reopen.
func TestAMacReopensItsLastWindow(t *testing.T) {
	d, m, _, _ := twoDesk(t)
	d.goos = "darwin"
	d.wins[1].closeWindow()
	d.wins[0].closeWindow()
	d.mu.Lock()
	d.started = true
	closed := len(d.closed)
	d.mu.Unlock()
	if closed != 3 {
		t.Fatalf("%d closed tabs", closed)
	}
	done := make(chan struct{})
	for range 4 {
		go func() { d.reopenWindow(); done <- struct{}{} }()
	}
	for range 4 {
		<-done
	}
	if len(d.wins) != 1 || len(m.made()) != 3 {
		t.Fatalf("%d windows are open, %d were made", len(d.wins), len(m.made()))
	}
	if l, _ := tabsOf(d.wins[0]); !slices.Equal(l, []string{"A", "B"}) || d.wins[0].tabs[0].sh != nil {
		t.Errorf("the window came back with %v (a shell made off its goroutine: %v)", l, d.wins[0].tabs[0].sh != nil)
	}
	d.mu.Lock()
	left := len(d.closed)
	d.mu.Unlock()
	if left != 1 {
		t.Errorf("%d closed tabs are left to reopen, want the other window's one", left)
	}
}

// A tab sent to a window that closes before it arrives goes to another window; with none it is closed, and
// one on its way when the app quits has its shell closed with the others.
func TestATabOnItsWayIsNotLost(t *testing.T) {
	d, _, screens, _ := twoDesk(t)
	d.goos = "darwin"
	first, second := d.wins[0], d.wins[1]
	first.config(modeWindowed, true)
	tab := first.tabs[1]
	first.dragOut(1, image.Pt(1600-100+300, 100-80+10), 1) // onto the second window's strip
	second.closeWindow()                                   // before its goroutine took the tab
	screens[0].Frame()
	if !slices.Contains(first.tabs, tab) || tab.sh == nil || tab.win.Load() != first {
		t.Fatalf("the tab is in neither window: %d tabs in the first", len(first.tabs))
	}
	// Sent again, and the app quits before it arrives.
	d.wins = append(d.wins, second)
	second.gone = false
	second.dead.Store(false)
	first.dragOut(slices.Index(first.tabs, tab), image.Pt(1600-100+300, 100-80+10), 1)
	d.mu.Lock()
	shells := len(d.shellsLocked())
	_, moving := d.moving[tab]
	d.mu.Unlock()
	if !moving || shells < 2 {
		t.Errorf("the tab on its way isn't among the shells to close (moving %v, %d shells)", moving, shells)
	}
}

// Only the window that has the keyboard writes the single-window size, and a window's title is its shown
// tab's layout's name.
func TestTheFocusedWindowWritesItsSizeAndTitles(t *testing.T) {
	d, m, _ := deskOn(t, deskLayouts, twoWindows, offlineData{}, mainScreen, sideScreen)
	a := kittest.New(t, image.Pt(1000, 700), 1, func(gtx layout.Context) { d.wins[0].layout(gtx) })
	b := kittest.New(t, image.Pt(1200, 800), 1, func(gtx layout.Context) { d.wins[1].layout(gtx) })
	d.wins[1].config(modeWindowed, true)
	for range 3 {
		a.Frame()
		b.Frame()
	}
	if p := savedPrefs(t, d); p.Window.W != 1200 || p.Window.H != 800 {
		t.Errorf("the single-window size is %d × %d, want the focused window's", p.Window.W, p.Window.H)
	}
	if m.made()[0].titled() != "Beta" || m.made()[1].titled() != "Beta" {
		t.Errorf("the windows are titled %q and %q", m.made()[0].titled(), m.made()[1].titled())
	}
	d.wins[0].show(0)
	a.Frame()
	a.Frame()
	if got := m.made()[0].titled(); got != "Alpha" {
		t.Errorf("after showing Alpha the window is titled %q", got)
	}
	_ = nativewin.Rect{}
}

// Three layouts, for the probe of a layout opened elsewhere while the desktop runs.
const threeDeskLayouts = `{"layoutId":"A","layouts":{` +
	`"A":{"name":"Alpha","layout":"s","panes":[{"symbol":"A:ONE","tf":"1h"}],"active":0,"opened":9},` +
	`"B":{"name":"Beta","layout":"s","panes":[{"symbol":"B:ONE","tf":"1h"}],"active":0,"opened":5},` +
	`"C":{"name":"Gamma","layout":"s","panes":[{"symbol":"C:ONE","tf":"1h"}],"active":0,"opened":3}}}`

// A layout opened in the browser while the desktop runs has no tab, so it isn't the layout the desktop saw:
// it gets its tab at the next launch.
func TestALayoutOpenedElsewhereWhileRunningGetsItsTab(t *testing.T) {
	d, _, home := deskOn(t, threeDeskLayouts, oneWindowAB, offlineData{}, mainScreen)
	w := d.wins[0]
	s := screenOf(t, w)
	s.Frame()
	d.state.Update("browser", func(st *state.State) { layouts.SetOpen(st, "C", time.Now()) })
	s.Frame()
	w.moveTab(0, 1) // any tab action that saves the windows
	if got := savedPrefs(t, d).SeenLayout; got != "A" {
		t.Errorf("desktop.json saw %q, want A: no tab shows C", got)
	}
	d2, _ := relaunch(t, d, home)
	if l, _ := tabsOf(d2.wins[0]); !slices.Contains(l, "C") {
		t.Errorf("C, opened elsewhere since, has no tab: %v", l)
	}
}

// Enter on "Close tab?" saves: the default is never the button that drops the changes. A layout without a
// name has only that button, and then Enter does nothing.
func TestCloseTabsDefaultIsNotDestructive(t *testing.T) {
	d, _, _ := deskOn(t, draftLayouts, oneWindowAB, offlineData{}, mainScreen)
	w := d.wins[0]
	s := screenOf(t, w)
	s.Frame()
	w.closeTab(1)
	s.Frame()
	s.Press(key.NameReturn, 0)
	s.Frame()
	s.Frame()
	if sym, draft := layoutB(d); len(w.tabs) != 1 || draft || sym != "B:NEW" {
		t.Errorf("Enter left %d tabs, layout B on %s, draft %v; want it saved and closed", len(w.tabs), sym, draft)
	}

	unnamed := strings.Replace(draftLayouts, `"name":"Beta",`, "", 1)
	d, _, _ = deskOn(t, unnamed, oneWindowAB, offlineData{}, mainScreen)
	w = d.wins[0]
	s = screenOf(t, w)
	s.Frame()
	w.closeTab(1)
	s.Frame()
	if _, ok := s.Find("Save and close"); ok {
		t.Error("a layout without a name can be saved from the question")
	}
	s.Press(key.NameReturn, 0)
	s.Frame()
	s.Frame()
	if _, draft := layoutB(d); len(w.tabs) != 2 || !draft {
		t.Errorf("Enter on the unnamed layout's question left %d tabs, draft %v", len(w.tabs), draft)
	}
	// The strip takes no click under the question: a click there is a click beside the question, which
	// dismisses it and does nothing else.
	x, y := mid(w.strip.TabRect(0))
	s.Click(x-30, y)
	s.Frame()
	if _, draft := layoutB(d); w.active != 1 || len(w.tabs) != 2 || !draft {
		t.Errorf("a click on the strip under the question showed tab %d of %d (draft %v)", w.active, len(w.tabs), draft)
	}
}

// Closing a whole window with unsaved tabs asks with Cancel and "Close all"; quitting asks with Cancel and
// "Quit anyway". Cancel, the default, keeps everything; neither drops a draft.
func TestClosingAWindowAndQuittingAsk(t *testing.T) {
	d, m, _ := deskOn(t, draftLayouts, oneWindowAB, offlineData{}, mainScreen)
	d.goos = "darwin"
	w := d.wins[0]
	s := screenOf(t, w)
	s.Frame()
	if !w.asksBeforeClosing() {
		t.Fatal("a window with an unsaved tab closes without asking")
	}
	w.requestClose()
	s.Frame()
	for _, label := range []string{"Close tab?", "Cancel", "Close all"} {
		if _, ok := s.Find(label); !ok {
			t.Errorf("the window's question has no %q", label)
		}
	}
	s.Press(key.NameReturn, 0) // Cancel is the default
	s.Frame()
	s.Frame()
	if w.gone || m.made()[0].closed || w.ask.dialog.IsOpen(&w.host) {
		t.Fatalf("Enter closed the window (gone %v)", w.gone)
	}

	d.quitByUser()
	s.Frame()
	s.Frame()
	if _, ok := s.Find("Quit anyway"); !ok || d.quitting() {
		t.Fatalf("the quit didn't ask (quitting %v)", d.quitting())
	}
	click(t, s, "Cancel")
	s.Frame()
	s.Frame()
	if d.quitting() {
		t.Fatal("Cancel quit the app")
	}
	d.quitByUser()
	s.Frame()
	s.Frame()
	click(t, s, "Quit anyway")
	s.Frame()
	s.Frame()
	if _, draft := layoutB(d); !d.quitting() || !draft {
		t.Errorf("Quit anyway: quitting %v, the draft kept %v", d.quitting(), draft)
	}

	// Close all closes the window and keeps the draft.
	d, m, _ = deskOn(t, draftLayouts, oneWindowAB, offlineData{}, mainScreen)
	d.goos = "darwin"
	w = d.wins[0]
	s = screenOf(t, w)
	s.Frame()
	w.requestClose()
	s.Frame()
	click(t, s, "Close all")
	s.Frame()
	s.Frame()
	if _, draft := layoutB(d); !w.gone || !m.made()[0].closed || !draft {
		t.Errorf("Close all: gone %v, the draft kept %v", w.gone, draft)
	}
	// Without unsaved changes nothing is asked.
	d, _, _ = deskOn(t, deskLayouts, oneWindowAB, offlineData{}, mainScreen)
	if d.wins[0].asksBeforeClosing() {
		t.Error("a window without unsaved changes asks")
	}
	d.quitByUser()
	screenOf(t, d.wins[0]).Frame()
	if !d.quitting() {
		t.Error("a quit without unsaved changes waits")
	}
}

// The quit's question comes to the front; a second Quit keeps it; and a window that never takes the question
// doesn't hold the quit past its limit.
func TestTheQuitQuestionIsSeenAndBounded(t *testing.T) {
	d, m, _ := deskOn(t, draftLayouts, oneWindowAB, offlineData{}, mainScreen)
	w := d.wins[0]
	s := screenOf(t, w)
	s.Frame()
	d.quitByUser()
	s.Frame()
	s.Frame()
	fake := m.made()[0]
	fronted := func() int { fake.mu.Lock(); defer fake.mu.Unlock(); return fake.fronted }
	if fronted() == 0 || !w.ask.dialog.IsOpen(&w.host) || !d.quitAsking.Load() {
		t.Fatalf("the quit's question: fronted %d times, open %v", fronted(), w.ask.dialog.IsOpen(&w.host))
	}
	n := fronted()
	d.quitByUser() // a second Quit
	s.Frame()
	s.Frame()
	if !w.ask.dialog.IsOpen(&w.host) || !d.quitAsking.Load() || d.quitting() || fronted() <= n {
		t.Errorf("after a second Quit: open %v, asking %v, quitting %v, fronted %d", w.ask.dialog.IsOpen(&w.host), d.quitAsking.Load(), d.quitting(), fronted())
	}
	// The window's own question comes to the front too.
	click(t, s, "Cancel")
	s.Frame()
	s.Frame()
	n = fronted()
	w.askCloseWindow()
	if fronted() <= n {
		t.Error("the window's question didn't bring the window forward")
	}

	// A window whose loop never runs: the quit goes on after the limit.
	old := quitAskLimit
	quitAskLimit = 30 * time.Millisecond
	defer func() { quitAskLimit = old }()
	d2, _, _ := deskOn(t, draftLayouts, oneWindowAB, offlineData{}, mainScreen)
	d2.quitByUser()
	for end := time.Now().Add(5 * time.Second); !d2.quitting() && time.Now().Before(end); {
		time.Sleep(5 * time.Millisecond)
	}
	if !d2.quitting() {
		t.Error("a window that never took the question held the quit")
	}
}
