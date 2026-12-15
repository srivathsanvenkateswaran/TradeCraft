package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
	"time"

	"gioui.org/app"

	"tradecraft/internal/desktop/nativewin"
	"tradecraft/internal/desktop/shell"
	"tradecraft/internal/state"
)

// realWindows is whether the tests that open real windows run: TRADECRAFT_WINDOW_TESTS=1, under
// caffeinate -di, with the display awake. TestMain then gives the main thread to Gio and runs the tests
// beside it.
var realWindows bool

func TestMain(m *testing.M) {
	if os.Getenv("TRADECRAFT_WINDOW_TESTS") == "" {
		os.Exit(m.Run())
	}
	if nativewin.DisplayAsleep() {
		println("the display sleeps: the window tests are skipped")
		os.Exit(m.Run())
	}
	realWindows = true
	nativewin.Displays() // the first read, on the main thread
	go func() { os.Exit(m.Run()) }()
	app.Main()
}

// realDesk launches the desktop with n real windows of one tab each on a temp home.
func realDesk(t *testing.T, n int) *desktop {
	t.Helper()
	if !realWindows {
		t.Skip("opens windows: set TRADECRAFT_WINDOW_TESTS=1 with the display awake")
	}
	home := tempHome(t)
	var p shell.Prefs
	for i := range n {
		p.Windows = append(p.Windows, shell.WindowPrefs{
			Frame: [4]int{80 + 60*i, 80 + 60*i, 700, 480}, Mode: modeWindowed, Tabs: []shell.TabPrefs{{Layout: "A"}},
		})
	}
	b, _ := json.Marshal(p)
	for name, js := range map[string][]byte{state.File: []byte(deskLayouts), prefsName: b} {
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
		w.h.SetTitle("closing") // a configure on the way out, which installs the title bar again
		w.post(w.closeWindow)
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
