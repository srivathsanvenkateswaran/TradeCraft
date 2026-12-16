package main

import (
	"os"
	"path/filepath"
	"runtime"

	"tradecraft/internal/desktop/autostart"
	"tradecraft/internal/desktop/shell"
)

// What the Launch at login row reads and writes. Tests replace them: none may touch the real user's login
// items.
var (
	autostartEnabled = autostart.Enabled
	autostartSet     = autostart.Set
	executablePath   = executable
	osExecutable     = os.Executable
	appImageOS       = runtime.GOOS == "linux"
)

// executable is the path of this program as a login item should name it: absolute, with symbolic links
// resolved, so that a Homebrew-style link that moves doesn't leave the entry pointing at nothing, and so that
// Enabled finds it again. Under `go run` it is the temporary build, which a login item can't rely on.
//
// An AppImage runs from a mount under /tmp that is gone when it quits, with a new name at each start; its
// runtime names the image file in $APPIMAGE, so on Linux an absolute $APPIMAGE is the program.
func executable() (string, error) {
	if img := os.Getenv("APPIMAGE"); appImageOS && filepath.IsAbs(img) {
		return filepath.Clean(img), nil
	}
	exe, err := osExecutable()
	if err != nil {
		return "", err
	}
	if resolved, err := filepath.EvalSymlinks(exe); err == nil {
		exe = resolved
	}
	return filepath.Abs(exe)
}

// hooks is what the desktop gives the shell beyond the data (shell.Config.Desktop): the system's
// appearance, launch at login for this executable, and the proxy.
func (d *desktop) hooks() *shell.DesktopHooks {
	return &shell.DesktopHooks{
		FollowSystem: func(on bool) { d.follow.set(on) },
		LoginItem: func() (bool, error) {
			exe, err := executablePath()
			if err != nil {
				return false, err
			}
			return autostartEnabled(exe)
		},
		SetLoginItem: func(on bool) error {
			exe, err := executablePath()
			if err != nil {
				return err
			}
			return autostartSet(on, exe)
		},
		SetProxy:     d.proxy.set,
		ProxySaved:   d.proxy.saved,
		CheckUpdates: d.checkUpdatesNow,
	}
}
