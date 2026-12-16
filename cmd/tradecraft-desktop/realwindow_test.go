package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"sync/atomic"
	"testing"
	"time"

	"gioui.org/app"
	"gioui.org/io/system"

	"tradecraft/internal/desktop/nativewin"
	"tradecraft/internal/desktop/shell"
	"tradecraft/internal/state"
)

// realWindows is whether the tests that open real windows run: TRADECRAFT_WINDOW_TESTS=1, under
// caffeinate -di, with the display awake. TestMain then gives the main thread to Gio and runs the tests
// beside it.
var realWindows bool

func TestMain(m *testing.M) {
	guardNetwork()
	run := func() int { return checkOutbound(m.Run()) }
	if os.Getenv("TRADECRAFT_WINDOW_TESTS") == "" {
		os.Exit(run())
	}
	if nativewin.DisplayAsleep() {
		println("the display sleeps: the window tests are skipped")
		os.Exit(run())
	}
	realWindows = true
	nativewin.Displays() // the first read, on the main thread
	go func() { os.Exit(run()) }()
	app.Main()
}

// realDesk launches the desktop with n real windows of one tab each on a temp home.
func realDesk(t *testing.T, n int) *desktop {
	t.Helper()
	return realDeskOn(t, n, deskLayouts, "A")
}

// realDeskOn is realDesk on a state, each window's tab on layout.
func realDeskOn(t *testing.T, n int, stateJSON string, layouts ...string) *desktop {
	t.Helper()
	if !realWindows {
		t.Skip("opens windows: set TRADECRAFT_WINDOW_TESTS=1 with the display awake")
	}
	home := tempHome(t)
	var p shell.Prefs
	for i := range n {
		p.Windows = append(p.Windows, shell.WindowPrefs{
			Frame: [4]int{80 + 60*i, 80 + 60*i, 700, 480}, Mode: modeWindowed, Tabs: []shell.TabPrefs{{Layout: layouts[i%len(layouts)]}},
		})
	}
	b, _ := json.Marshal(p)
	for name, js := range map[string][]byte{state.File: []byte(stateJSON), prefsName: b} {
		if err := os.WriteFile(filepath.Join(home.DataDir, name), js, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	d, err := launchWith(home, 0, offlineData{}, gioMaker{})
	if err != nil {
		t.Fatal(err)
	}
	d.exit = func(int) {} // the watchdog must not end the test process
	t.Cleanup(func() { d.close() })
	d.startLoops()
	waitFor(t, "every window's first frame", 15*time.Second, func() bool {
		for _, w := range d.windows() {
			if w.stripPx.Load() == 0 {
				return false
			}
		}
		return true
	})
	return d
}

func waitFor(t *testing.T, what string, limit time.Duration, ok func() bool) {
	t.Helper()
	for end := time.Now().Add(limit); time.Now().Before(end); time.Sleep(20 * time.Millisecond) {
		if ok() {
			return
		}
	}
	t.Fatalf("timed out waiting for %s", what)
}

// A quit with two and with three windows ends every window's loop at once and stops the app in order:
// Gio's windows share the main thread, which a window that stopped reading its events would block.
func TestQuitWithSeveralRealWindows(t *testing.T) {
	for _, n := range []int{2, 3} {
		d := realDesk(t, n)
		start := time.Now()
		d.askToQuit()
		ended := make(chan struct{})
		go func() { d.loops.Wait(); close(ended) }()
		select {
		case <-ended:
		case <-time.After(5 * time.Second):
			t.Fatalf("%d windows: the loops didn't end within 5 s of the quit", n)
		}
		if err := d.close(); err != nil {
			t.Fatal(err)
		}
		t.Logf("%d windows stopped %v after the quit", n, time.Since(start).Round(time.Millisecond))
		b, err := os.ReadFile(filepath.Join(d.home.DataDir, prefsName))
		var p shell.Prefs
		if err != nil || json.Unmarshal(b, &p) != nil || len(p.Windows) != n {
			t.Errorf("%d windows: desktop.json after the quit is %s (%v)", n, b, err)
		}
		for _, w := range d.windows() {
			w.h.Close() // the test process lives on: the windows go now
		}
	}
}

// Windows open and close beside one that stays, each with its title bar installed: a closed window's view is
// never used after Gio let it go.
func TestRealWindowsOpenAndClose(t *testing.T) {
	d := realDesk(t, 1)
	first := d.windows()[0]
	for i := range 10 {
		d.newWindow(nil)
		var w *deskWindow
		waitFor(t, "the new window's first frame", 10*time.Second, func() bool {
			ws := d.windows()
			w = ws[len(ws)-1]
			return len(ws) == 2 && w.stripPx.Load() > 0
		})
		if g := w.h.(*gioWindow); g.native() == nil {
			t.Fatalf("window %d has no view", i)
		}
		w.post(func() {
			w.h.SetTitle("closing") // a title on the way out
			w.closeWindow()
		})
		waitFor(t, "the window to close", 10*time.Second, func() bool { return len(d.windows()) == 1 })
	}
	time.Sleep(300 * time.Millisecond) // what was dispatched to the main thread for the closed windows runs
	if first.stripPx.Load() == 0 || first.gone {
		t.Error("the window that stayed is gone")
	}
	if r, ok := first.h.Frame(); !ok || r.W != 700 || r.H != 480 {
		t.Errorf("the first window's frame is %v (%v), want the saved 700 × 480", r, ok)
	}
	d.askToQuit()
	d.loops.Wait()
	first.h.Close()
}

// Two windows with different titles keep the sizes they were given: a title is set natively, and Gio doesn't
// configure the window for it.
func TestRealWindowsKeepTheirSizesWhenTitled(t *testing.T) {
	d := realDesk(t, 2)
	ws := d.windows()
	frames := func() (out [2]nativewin.Rect) {
		for i, w := range ws {
			out[i], _ = w.h.Frame()
		}
		return
	}
	waitFor(t, "the windows' frames", 5*time.Second, func() bool { f := frames(); return f[0].W == 700 && f[1].W == 700 })
	before := frames()
	for i := range 6 {
		for k, w := range ws {
			title := "Layout " + string(rune('A'+k)) + string(rune('0'+i))
			w.post(func() { w.h.SetTitle(title) })
		}
		time.Sleep(60 * time.Millisecond)
	}
	time.Sleep(300 * time.Millisecond)
	if after := frames(); after != before {
		t.Errorf("the windows' frames went from %v to %v on a title change", before, after)
	}
	d.askToQuit()
	d.loops.Wait()
	for _, w := range ws {
		w.h.Close()
	}
}

// A quit while the window that asks is minimised brings it out of the Dock with the question open: the
// system holds the quit until it is answered, so it must be where the user sees it.
func TestRealQuitQuestionComesToTheFront(t *testing.T) {
	d := realDeskOn(t, 1, draftLayouts, "B")
	w := d.windows()[0]
	g := w.h.(*gioWindow)
	w.h.Perform(system.ActionMinimize)
	waitFor(t, "the window in the Dock", 10*time.Second, func() bool { return nativewin.Minimized(g.native()) })
	d.quitByUser()
	var open atomic.Bool
	waitFor(t, "the question in a window that isn't minimised", 10*time.Second, func() bool {
		w.post(func() { open.Store(w.ask.kind == closeApp && w.ask.dialog.Body != nil && w.ask.dialog.IsOpen(&w.host)) })
		return open.Load() && !nativewin.Minimized(g.native())
	})
	if d.quitting() {
		t.Error("the app quit without the answer")
	}
	// A second Quit keeps the question.
	d.quitByUser()
	time.Sleep(300 * time.Millisecond)
	w.post(func() { open.Store(w.ask.dialog.IsOpen(&w.host)) })
	time.Sleep(200 * time.Millisecond)
	if !open.Load() || !d.quitAsking.Load() || d.quitting() {
		t.Errorf("after a second Quit: question open %v, asking %v, quitting %v", open.Load(), d.quitAsking.Load(), d.quitting())
	}
	// No quit is held in this test, so nothing is answered to AppKit.
	d.quitAsking.Store(false)
	w.post(func() { w.endQuestion(closeCancelled) })
	time.Sleep(200 * time.Millisecond)
	d.askToQuit()
	d.loops.Wait()
	w.h.Close()
}

// The window that holds the quit's question doesn't close under it: asked to close (the red light), it stays
// with the question, and the quit is still waiting for its answer.
func TestRealQuitQuestionWindowStays(t *testing.T) {
	d := realDeskOn(t, 2, draftLayouts, "A", "B") // the second window's layout has unsaved changes
	ws := d.windows()
	w1 := ws[0]
	d.setFocus(w1)
	d.quitByUser()
	var open atomic.Bool
	asked := func() bool {
		w1.post(func() { open.Store(w1.quitQuestionOpen()) })
		return open.Load()
	}
	waitFor(t, "the quit's question in the focused window", 10*time.Second, asked)
	w1.h.Perform(system.ActionClose) // as the red light does: Gio sends its ClosingEvent
	time.Sleep(700 * time.Millisecond)
	open.Store(false)
	w1.post(func() { open.Store(w1.quitQuestionOpen()) })
	time.Sleep(200 * time.Millisecond)
	if len(d.windows()) != 2 || !open.Load() || !d.quitAsking.Load() || d.quitting() {
		t.Errorf("after the close: %d windows, question open %v, asking %v, quitting %v", len(d.windows()), open.Load(), d.quitAsking.Load(), d.quitting())
	}
	d.quitAsking.Store(false) // no quit is held in this test, so nothing is answered to AppKit
	w1.post(func() { w1.endQuestion(closeCancelled) })
	time.Sleep(200 * time.Millisecond)
	d.askToQuit()
	d.loops.Wait()
	for _, w := range ws {
		w.h.Close()
	}
}
