package main

import (
	"sync"

	"tradecraft/internal/desktop/appearance"
)

// What the desktop reads of the system's appearance. Tests replace them, so that none reads or watches the
// real system.
var (
	systemDark  = appearance.Dark
	systemWatch = appearance.Watch
)

// themeShower shows a theme without writing it, as shell.Shell.ShowTheme does.
type themeShower interface{ ShowTheme(name string) }

// themeSystem is DesktopPrefs.Theme while the window follows the system.
const themeSystem = "system"

// follower shows the system's light or dark appearance in the window while the "System" choice is on, and
// the state's own theme when it isn't. It never writes the state (shell.ShowTheme).
type follower struct {
	sh themeShower // every tab's shell: the desktop

	// showing is held while a theme is shown, with the check that it is still the one to show: so the first
	// read can't show its answer after the watch's newer one, or after the stop. It is taken before mu.
	showing sync.Mutex

	mu     sync.Mutex
	stop   func() // the watch, nil while not following
	gen    int    // counts the starts and stops, so that a read that was overtaken drops its answer
	pushed bool   // the watch has told an appearance since the start, which is newer than the first read
}

// set starts following the system or stops. It is for the frame's goroutine (a menu pick), and never waits for
// the system: reading the appearance can take a D-Bus call of up to two seconds, or a turn of the main thread,
// which is blocked in the frame that is waiting. So the first appearance is read on a goroutine of its own and
// shown when it comes, unless the watch has told a newer one. Stopping goes back to the state's theme. Setting
// what is already set does nothing.
func (f *follower) set(on bool) { f.change(on, false) }

// startNow is set(true) for the launch, before the window has a frame: it waits for the first appearance, so
// that the first frame is in it.
func (f *follower) startNow() { f.change(true, true) }

func (f *follower) change(on, wait bool) {
	f.mu.Lock()
	if on == (f.stop != nil) {
		f.mu.Unlock()
		return
	}
	f.gen++
	gen := f.gen
	if !on {
		stop := f.stop
		f.stop = nil
		f.mu.Unlock()
		// It waits for a call of the watch that is under way. That call takes showing and f.mu, neither of
		// which is held here.
		stop()
		f.showing.Lock()
		defer f.showing.Unlock()
		f.mu.Lock()
		current := f.gen == gen
		f.mu.Unlock()
		if current {
			f.sh.ShowTheme("")
		}
		return
	}
	f.pushed = false
	f.stop = systemWatch(func(dark bool) {
		f.showing.Lock()
		defer f.showing.Unlock()
		f.mu.Lock()
		f.pushed = true
		f.mu.Unlock()
		f.show(dark)
	})
	f.mu.Unlock()
	first := func() {
		dark, ok := systemDark()
		f.showing.Lock()
		defer f.showing.Unlock()
		f.mu.Lock()
		current := ok && f.gen == gen && f.stop != nil && !f.pushed
		f.mu.Unlock()
		if current {
			f.show(dark)
		}
	}
	if wait {
		first()
	} else {
		go first()
	}
}

// show shows the dark or the light theme. The caller holds showing.
func (f *follower) show(dark bool) {
	if dark {
		f.sh.ShowTheme("dark")
	} else {
		f.sh.ShowTheme("light")
	}
}

// close stops following without touching the shell's theme, for the app's stop.
func (f *follower) close() {
	f.mu.Lock()
	stop := f.stop
	f.stop = nil
	f.mu.Unlock()
	if stop != nil {
		stop()
	}
}
