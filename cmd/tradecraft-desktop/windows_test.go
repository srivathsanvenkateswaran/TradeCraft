package main

import (
	"context"
	"encoding/json"
	"image"
	"os"
	"path/filepath"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"gioui.org/io/system"
	"gioui.org/layout"

	"tradecraft/internal/desktop/kit/kittest"
	"tradecraft/internal/desktop/macmenu"
	"tradecraft/internal/desktop/nativewin"
	"tradecraft/internal/desktop/shell"
	"tradecraft/internal/paths"
	"tradecraft/internal/series"
	"tradecraft/internal/state"
)

// fakeMaker records the windows that were asked for.
type fakeMaker struct {
	mu   sync.Mutex
	wins []*fakeWindow
}

// fakeWindow is a window without a screen: tests set its frame and read what it was asked.
type fakeWindow struct {
	mu          sync.Mutex
	opts        windowOpts
	frame       nativewin.Rect
	hasFrame    bool
	invalidates int
	performed   []system.Action
	closed      bool
	title       string
	fronted     int
	minimized   bool
	// next is called on the next Invalidate, once: a test's hook, set with onInvalidate.
	next func()
}

func (m *fakeMaker) New(o windowOpts) windowHandle {
	w := &fakeWindow{opts: o, frame: o.Frame, hasFrame: o.Placed}
	m.mu.Lock()
	m.wins = append(m.wins, w)
	m.mu.Unlock()
	return w
}

func (m *fakeMaker) made() []*fakeWindow {
	m.mu.Lock()
	defer m.mu.Unlock()
	return append([]*fakeWindow(nil), m.wins...)
}

func (w *fakeWindow) Invalidate() {
	w.mu.Lock()
	w.invalidates++
	fn := w.next
	w.next = nil
	w.mu.Unlock()
	if fn != nil {
		fn()
	}
}

// onInvalidate has fn called the next time the window is asked for a frame, once, on that goroutine.
func (w *fakeWindow) onInvalidate(fn func()) { w.mu.Lock(); w.next = fn; w.mu.Unlock() }
func (w *fakeWindow) Perform(a system.Action) {
	w.mu.Lock()
	w.performed = append(w.performed, a)
	w.mu.Unlock()
}
func (w *fakeWindow) Frame() (nativewin.Rect, bool) {
	w.mu.Lock()
	defer w.mu.Unlock()
	return w.frame, w.hasFrame
}
func (w *fakeWindow) SetFrame(r nativewin.Rect) bool {
	w.mu.Lock()
	defer w.mu.Unlock()
	w.frame, w.hasFrame = r, true
	return true
}
func (w *fakeWindow) Close() { w.mu.Lock(); w.closed = true; w.mu.Unlock() }
func (w *fakeWindow) Front() { w.mu.Lock(); w.fronted++; w.mu.Unlock() }
func (w *fakeWindow) Minimized() bool {
	w.mu.Lock()
	defer w.mu.Unlock()
	return w.minimized
}
func (w *fakeWindow) SetTitle(s string) { w.mu.Lock(); w.title = s; w.mu.Unlock() }
func (w *fakeWindow) titled() string {
	w.mu.Lock()
	defer w.mu.Unlock()
	return w.title
}
func (w *fakeWindow) did(a system.Action) bool {
	w.mu.Lock()
	defer w.mu.Unlock()
	for _, p := range w.performed {
		if p == a {
			return true
		}
	}
	return false
}

// Two layouts: Alpha, the open one, and Beta.
const deskLayouts = `{"layoutId":"A","layouts":{` +
	`"A":{"name":"Alpha","layout":"s","panes":[{"symbol":"A:ONE","tf":"1h"}],"active":0,"opened":9},` +
	`"B":{"name":"Beta","layout":"s","panes":[{"symbol":"B:ONE","tf":"1h"}],"active":0,"opened":5}}}`

var (
	mainScreen = nativewin.Rect{X: 0, Y: 0, W: 1440, H: 900}
	sideScreen = nativewin.Rect{X: 1440, Y: 0, W: 1920, H: 1080}
)

// twoWindows is a desktop.json with a window of tabs A and B on the main display, B shown, and a window of
// tab B on the second display.
const twoWindows = `{"windows":[` +
	`{"frame":[100,80,1000,700],"mode":"windowed","tabs":[{"layout":"A","color":"Red"},{"layout":"B"}],"active":1},` +
	`{"frame":[1600,100,1200,800],"mode":"maximized","tabs":[{"layout":"B","color":"Red"}],"active":0}]}`

// deskOn launches the desktop on a temp home holding the state and desktop.json given ("" for none), with
// fake windows on displays.
func deskOn(t *testing.T, stateJSON, prefsJSON string, data shell.Data, displays ...nativewin.Rect) (*desktop, *fakeMaker, paths.Home) {
	t.Helper()
	home := tempHome(t)
	write := func(name, js string) {
		if js != "" {
			if err := os.WriteFile(filepath.Join(home.DataDir, name), []byte(js), 0o600); err != nil {
				t.Fatal(err)
			}
		}
	}
	write(state.File, stateJSON)
	write(prefsName, prefsJSON)
	old := displaysOf
	displaysOf = func() []nativewin.Rect { return displays }
	t.Cleanup(func() { displaysOf = old })
	m := &fakeMaker{}
	d, err := launchWith(home, 0, data, m)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { d.close() })
	return d, m, home
}

// screenOf is a kittest window that lays w out, as its loop's frames do.
func screenOf(t *testing.T, w *deskWindow) *kittest.Window {
	return kittest.New(t, image.Pt(1280, 800), 1, func(gtx layout.Context) { w.layout(gtx) })
}

func tabsOf(w *deskWindow) (layouts, colors []string) {
	for _, t := range w.tabs {
		layouts, colors = append(layouts, t.layout), append(colors, t.color)
	}
	return
}

func savedPrefs(t *testing.T, d *desktop) (p shell.Prefs) {
	t.Helper()
	d.prefs.View(func(q *shell.Prefs) {
		b, err := json.Marshal(*q)
		if err != nil {
			t.Fatal(err)
		}
		if err := json.Unmarshal(b, &p); err != nil {
			t.Fatal(err)
		}
	})
	return p
}

func TestLaunchOpensTheSavedWindows(t *testing.T) {
	d, m, _ := deskOn(t, deskLayouts, twoWindows, offlineData{}, mainScreen, sideScreen)
	made := m.made()
	if len(made) != 2 || len(d.wins) != 2 {
		t.Fatalf("%d windows were made, %d are kept; want 2", len(made), len(d.wins))
	}
	if o := made[0].opts; !o.Placed || o.Frame != (nativewin.Rect{X: 100, Y: 80, W: 1000, H: 700}) || o.Mode != modeWindowed {
		t.Errorf("the first window opens with %+v", o)
	}
	if o := made[1].opts; !o.Placed || o.Frame != (nativewin.Rect{X: 1600, Y: 100, W: 1200, H: 800}) || o.Mode != modeMaximized {
		t.Errorf("the second window opens with %+v", o)
	}
	l, c := tabsOf(d.wins[0])
	if len(l) != 2 || l[0] != "A" || l[1] != "B" || c[0] != "Red" || c[1] != "" || d.wins[0].active != 1 {
		t.Errorf("the first window has tabs %v, colours %v, active %d", l, c, d.wins[0].active)
	}
	if l, c := tabsOf(d.wins[1]); len(l) != 1 || l[0] != "B" || c[0] != "Red" {
		t.Errorf("the second window has tabs %v, colours %v", l, c)
	}
	// A tab's shell is made when the tab is first shown.
	if d.wins[0].tabs[0].sh != nil {
		t.Error("the tab that isn't shown has a shell")
	}
	for i, w := range d.wins {
		sh := w.shown().sh
		if sh == nil || sh.LayoutID() != "B" {
			t.Errorf("window %d's shown tab has no shell on B", i)
		}
	}
	// Showing the other tab makes its shell and hides the one shown before.
	w := d.wins[0]
	was := w.shown().sh
	w.show(0)
	if sh := w.tabs[0].sh; sh == nil || sh.LayoutID() != "A" || sh.Hidden() || !was.Hidden() {
		t.Errorf("after showing tab 0: shell %v, the old one hidden %v", sh != nil, was.Hidden())
	}
	if p := savedPrefs(t, d); len(p.Windows) != 2 || p.Windows[0].Active != 0 {
		t.Errorf("desktop.json has %+v", p.Windows)
	}
}

func TestAWindowOnAGoneDisplayComesBackOnTheMain(t *testing.T) {
	_, m, _ := deskOn(t, deskLayouts, twoWindows, offlineData{}, mainScreen)
	o := m.made()[1].opts
	if want := (nativewin.Rect{X: 120, Y: 50, W: 1200, H: 800}); !o.Placed || o.Frame != want {
		t.Errorf("the window of the display that is gone opens at %+v, want %v on the main one", o, want)
	}
	if o := m.made()[0].opts; o.Frame.X != 100 || o.Frame.Y != 80 {
		t.Errorf("the window on the main display moved to %v", o.Frame)
	}
}

func TestLinuxRestoresSizeOnly(t *testing.T) {
	d, m, _ := deskOn(t, deskLayouts, twoWindows, offlineData{})
	for i, w := range m.made() {
		if w.opts.Placed {
			t.Errorf("window %d is placed without displays", i)
		}
	}
	if o := m.made()[1].opts; o.Frame.W != 1200 || o.Frame.H != 800 || o.Mode != modeMaximized {
		t.Errorf("the second window opens with %+v, want its size and mode", o)
	}
	// Its size is remembered from its frames, in dp, and its place stays as it was saved.
	w := d.wins[0]
	screen := screenOf(t, w)
	screen.Resize(image.Pt(900, 600))
	screen.Frame()
	if p := savedPrefs(t, d); p.Windows[0].Frame != [4]int{100, 80, 900, 600} {
		t.Errorf("the window's frame is saved as %v", p.Windows[0].Frame)
	}
}

func TestTheOpenLayoutGetsATab(t *testing.T) {
	onlyB := `{"windows":[{"frame":[100,80,1000,700],"tabs":[{"layout":"B"}],"active":0}]}`
	d, _, _ := deskOn(t, deskLayouts, onlyB, offlineData{}, mainScreen)
	w := d.wins[0]
	if l, _ := tabsOf(w); len(l) != 2 || l[1] != "A" || w.active != 1 || w.shown().sh.LayoutID() != "A" {
		t.Errorf("the first window has tabs %v, active %d", l, w.active)
	}
	// Without a desktop.json there is one window with the open layout.
	d2, m2, _ := deskOn(t, deskLayouts, "", offlineData{}, mainScreen)
	if l, _ := tabsOf(d2.wins[0]); len(d2.wins) != 1 || len(l) != 1 || l[0] != "A" {
		t.Errorf("a first launch has %d windows with tabs %v", len(d2.wins), l)
	}
	if o := m2.made()[0].opts; o.Placed || o.Frame.W != 1280 || o.Frame.H != 800 {
		t.Errorf("the first launch's window opens with %+v", o)
	}
}

// Focus moves no layout: no update of the state, and layoutId stays the layout last opened.
func TestFocusMovesNothing(t *testing.T) {
	d, _, _ := deskOn(t, deskLayouts, twoWindows, offlineData{}, mainScreen, sideScreen)
	a, b := screenOf(t, d.wins[0]), screenOf(t, d.wins[1])
	a.Frame()
	b.Frame()
	var changes atomic.Int32
	stop := d.state.Subscribe(func(state.Change) { changes.Add(1) })
	defer stop()
	for i := 0; i < 3; i++ {
		d.wins[0].config(modeWindowed, true)
		d.wins[1].config(modeMaximized, false)
		a.Frame()
		if d.focused() != d.wins[0] {
			t.Fatal("the first window isn't the focused one")
		}
		d.wins[1].config(modeMaximized, true)
		d.wins[0].config(modeWindowed, false)
		b.Frame()
		if d.focused() != d.wins[1] {
			t.Fatal("the second window isn't the focused one")
		}
	}
	if n := changes.Load(); n != 0 {
		t.Errorf("focus changed the state %d times", n)
	}
	d.state.View(func(st *state.State) {
		if st.LayoutID == nil || *st.LayoutID != "A" {
			t.Errorf("layoutId is %v, want A", st.LayoutID)
		}
	})
}

// A window that moved is remembered where it is; a maximised one keeps the frame it had.
func TestAMovedWindowIsRemembered(t *testing.T) {
	d, m, _ := deskOn(t, deskLayouts, twoWindows, offlineData{}, mainScreen, sideScreen)
	m.made()[0].SetFrame(nativewin.Rect{X: 300, Y: 200, W: 800, H: 600})
	m.made()[1].SetFrame(nativewin.Rect{X: 1440, Y: 0, W: 1920, H: 1080})
	d.wins[0].afterEvent()
	d.wins[1].afterEvent()
	p := savedPrefs(t, d)
	if p.Windows[0].Frame != [4]int{300, 200, 800, 600} {
		t.Errorf("the moved window is saved at %v", p.Windows[0].Frame)
	}
	if p.Windows[1].Frame != [4]int{1600, 100, 1200, 800} || p.Windows[1].Mode != modeMaximized {
		t.Errorf("the maximised window is saved as %v %s", p.Windows[1].Frame, p.Windows[1].Mode)
	}
}

// cancelData counts the loads that were cancelled: a shell's Close cancels its load.
type cancelData struct {
	offlineData
	cancelled atomic.Int32
}

func (c *cancelData) Candles(ctx context.Context, _, _ string, _ int) (series.Chart, error) {
	<-ctx.Done()
	c.cancelled.Add(1)
	return series.Chart{}, ctx.Err()
}

func TestQuitClosesEveryShellOnce(t *testing.T) {
	data := &cancelData{}
	d, _, home := deskOn(t, deskLayouts, twoWindows, data, mainScreen, sideScreen)
	d.wins[0].show(0) // a third shell, and a hidden one
	if err := d.close(); err != nil {
		t.Fatal(err)
	}
	if err := d.close(); err != nil {
		t.Errorf("a second close: %v", err)
	}
	for end := time.Now().Add(5 * time.Second); data.cancelled.Load() < 3 && time.Now().Before(end); {
		time.Sleep(10 * time.Millisecond)
	}
	if n := data.cancelled.Load(); n != 3 {
		t.Errorf("%d loads were cancelled, want one for each of the three shells", n)
	}
	// The preferences and the state are saved, and the folder is free.
	b, err := os.ReadFile(filepath.Join(home.DataDir, prefsName))
	var p shell.Prefs
	if err != nil || json.Unmarshal(b, &p) != nil || len(p.Windows) != 2 || p.Windows[0].Active != 0 {
		t.Errorf("desktop.json after the quit: %s (%v)", b, err)
	}
	w, err := lockFolder(home.DataDir)
	if err != nil {
		t.Fatalf("the folder isn't free: %v", err)
	}
	w.Release()
}

func TestASecondLaunchRaisesTheLastFocused(t *testing.T) {
	d, m, _ := deskOn(t, deskLayouts, twoWindows, offlineData{}, mainScreen, sideScreen)
	d.wins[1].config(modeMaximized, true)
	if code, body := post(t, d.info.URL+"/api/raise"); code != 200 {
		t.Fatalf("POST /api/raise: %d %s", code, body)
	}
	d.wins[0].afterEvent()
	d.wins[1].afterEvent()
	if m.made()[0].did(system.ActionRaise) || !m.made()[1].did(system.ActionRaise) {
		t.Error("the raise didn't go to the window that last had the keyboard, and to it alone")
	}
}

func TestTheMenuGoesToTheFocusedTab(t *testing.T) {
	d, _, _ := deskOn(t, deskLayouts, twoWindows, offlineData{}, mainScreen, sideScreen)
	a, b := screenOf(t, d.wins[0]), screenOf(t, d.wins[1])
	d.wins[1].config(modeMaximized, true)
	d.menuDo(macmenu.Settings)
	for i := 0; i < 2; i++ {
		a.Frame()
		b.Frame()
	}
	if _, ok := a.Find("Canvas"); ok {
		t.Error("Settings… opened in the window without the keyboard")
	}
	if _, ok := b.Find("Canvas"); !ok {
		t.Error("Settings… didn't open in the focused window's tab")
	}
	if !d.menuEnabled(macmenu.Settings) {
		t.Error("Settings… is disabled")
	}
}

// Closing a window that isn't the last closes its tabs' shells and forgets it; the last one quits the app
// off the Mac and stays remembered.
func TestClosingAWindow(t *testing.T) {
	data := &cancelData{}
	d, _, _ := deskOn(t, deskLayouts, twoWindows, data, mainScreen, sideScreen)
	d.goos = "linux"
	second := d.wins[1]
	d.windowClosed(second)
	if len(d.wins) != 1 || second.tabs[0].sh != nil {
		t.Fatalf("%d windows after closing one", len(d.wins))
	}
	if p := savedPrefs(t, d); len(p.Windows) != 1 || len(p.Windows[0].Tabs) != 2 {
		t.Errorf("desktop.json has %+v", p.Windows)
	}
	d.windowClosed(d.wins[0])
	if !d.quitting() {
		t.Error("closing the last window didn't quit")
	}
	if p := savedPrefs(t, d); len(p.Windows) != 1 {
		t.Errorf("the last window was forgotten: %+v", p.Windows)
	}
}

// pointAt is the screen point (x, y) as px of w's content, for a window at 1×.
func pointAt(w *deskWindow, x, y int) image.Point { return image.Pt(x-w.frame.X, y-w.frame.Y) }
