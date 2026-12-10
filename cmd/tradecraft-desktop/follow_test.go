package main

import (
	"bytes"
	"image"
	"os"
	"path/filepath"
	"sync"
	"testing"

	"gioui.org/layout"

	"tradecraft/internal/desktop/kit/kittest"
	"tradecraft/internal/desktop/shell"
	"tradecraft/internal/state"
)

// fakeAppearance stands in for the system in the desktop's two hooks: nothing here reads the real one.
type fakeAppearance struct {
	mu      sync.Mutex
	dark    bool
	ok      bool
	fn      func(bool)
	watches int
	stops   int
}

func useFakeAppearance(t *testing.T, dark bool) *fakeAppearance {
	t.Helper()
	f := &fakeAppearance{dark: dark, ok: true}
	oldDark, oldWatch := systemDark, systemWatch
	systemDark = func() (bool, bool) {
		f.mu.Lock()
		defer f.mu.Unlock()
		return f.dark, f.ok
	}
	systemWatch = func(fn func(bool)) func() {
		f.mu.Lock()
		defer f.mu.Unlock()
		f.fn = fn
		f.watches++
		return func() {
			f.mu.Lock()
			defer f.mu.Unlock()
			f.stops++
			f.fn = nil
		}
	}
	t.Cleanup(func() { systemDark, systemWatch = oldDark, oldWatch })
	return f
}

func (f *fakeAppearance) change(dark bool) {
	f.mu.Lock()
	f.dark = dark
	fn := f.fn
	f.mu.Unlock()
	if fn != nil {
		fn(dark)
	}
}

func (f *fakeAppearance) counts() (watches, stops int) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.watches, f.stops
}

// themeNow lays out two frames and says whether the window is in its dark theme.
func themeNow(w *kittest.Window, sh *shell.Shell) bool {
	w.Frame()
	w.Frame()
	return sh.Checked(shell.CmdThemeDark)
}

func writePrefs(t *testing.T, dir, json string) {
	t.Helper()
	if err := os.WriteFile(filepath.Join(dir, prefsName), []byte(json), 0o644); err != nil {
		t.Fatal(err)
	}
}

// With "theme":"system" in the desktop's preferences the window starts in the system's appearance, follows
// it, and never writes settings.theme. Turning it off goes back to the state's theme.
func TestTheWindowFollowsTheSystem(t *testing.T) {
	sys := useFakeAppearance(t, false)
	home := tempHome(t)
	writePrefs(t, home.DataDir, `{"desktop":{"theme":"system"}}`)
	d, err := launch(home, 0, slowData{}, func() {})
	if err != nil {
		t.Fatal(err)
	}
	defer d.close()
	w := kittest.New(t, image.Pt(1280, 800), 1, func(gtx layout.Context) { d.shell.Layout(gtx) })
	if themeNow(w, d.shell) {
		t.Error("the system is light and the window is dark")
	}
	sys.change(true)
	if !themeNow(w, d.shell) {
		t.Error("the system went dark and the window didn't")
	}
	sys.change(false)
	if themeNow(w, d.shell) {
		t.Error("the system went light and the window didn't")
	}
	// Turned off: the state's theme, which was never written (a new state is dark).
	d.follow.set(false)
	if !themeNow(w, d.shell) {
		t.Error("with System off the window isn't in the state's dark theme")
	}
	sys.change(false) // no watch is left to hear it
	if !themeNow(w, d.shell) {
		t.Error("a change of the system showed after following stopped")
	}
	if w, s := sys.counts(); w != 1 || s != 1 {
		t.Errorf("the system was watched %d times and the watch stopped %d times", w, s)
	}
	if err := d.close(); err != nil {
		t.Fatal(err)
	}
	b, _ := os.ReadFile(filepath.Join(home.DataDir, state.File))
	if bytes.Contains(b, []byte(`"theme"`)) {
		t.Errorf("following wrote a theme into the state: %s", b)
	}
}

// Without the pref nothing watches the system, and its appearance is never read.
func TestWithoutThePrefNothingWatchesTheSystem(t *testing.T) {
	sys := useFakeAppearance(t, true)
	home := tempHome(t)
	d, err := launch(home, 0, slowData{}, func() {})
	if err != nil {
		t.Fatal(err)
	}
	defer d.close()
	w := kittest.New(t, image.Pt(1280, 800), 1, func(gtx layout.Context) { d.shell.Layout(gtx) })
	if !themeNow(w, d.shell) {
		t.Error("the state's dark theme isn't shown")
	}
	if watches, _ := sys.counts(); watches != 0 {
		t.Errorf("the system was watched %d times", watches)
	}
}

// A system whose appearance can't be read leaves the state's theme, and the watch still runs.
func TestASystemThatCantBeReadKeepsTheStatesTheme(t *testing.T) {
	sys := useFakeAppearance(t, true)
	sys.ok = false
	home := tempHome(t)
	writePrefs(t, home.DataDir, `{"desktop":{"theme":"system"}}`)
	d, err := launch(home, 0, slowData{}, func() {})
	if err != nil {
		t.Fatal(err)
	}
	defer d.close()
	w := kittest.New(t, image.Pt(1280, 800), 1, func(gtx layout.Context) { d.shell.Layout(gtx) })
	if !themeNow(w, d.shell) {
		t.Error("the state's dark theme isn't shown")
	}
	sys.change(false)
	if themeNow(w, d.shell) {
		t.Error("a change that the portal sent wasn't shown")
	}
}
