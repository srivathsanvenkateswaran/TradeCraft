package main

import (
	"sync"

	"tradecraft/internal/desktop/appearance"
	"tradecraft/internal/desktop/shell"
)

// What the desktop reads of the system's appearance. Tests replace them, so that none reads or watches the
// real system.
var (
	systemDark  = appearance.Dark
	systemWatch = appearance.Watch
)

// themeSystem is DesktopPrefs.Theme while the window follows the system.
const themeSystem = "system"

// follower shows the system's light or dark appearance in the window while the "System" choice is on, and
// the state's own theme when it isn't. It never writes the state (shell.ShowTheme).
type follower struct {
	sh *shell.Shell

	mu   sync.Mutex
	stop func() // the watch, nil while not following
}

// set starts following the system or stops. Starting shows the appearance as it is now, and then each
// change; where the system's can't be read it shows the state's theme and watches all the same. Stopping
// goes back to the state's theme. Setting what is already set does nothing.
func (f *follower) set(on bool) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if on == (f.stop != nil) {
		return
	}
	if !on {
		stop := f.stop
		f.stop = nil
		f.mu.Unlock()
		stop() // waits for a call that is under way, which doesn't take f.mu
		f.mu.Lock()
		f.sh.ShowTheme("")
		return
	}
	f.stop = systemWatch(f.show)
	if dark, ok := systemDark(); ok {
		f.show(dark)
	}
}

// show shows the dark or the light theme.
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
