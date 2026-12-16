package main

import (
	"errors"
	"os"
	"path/filepath"
	"runtime"

	"tradecraft/internal/desktop/autostart"
	"tradecraft/internal/desktop/shell"
	"tradecraft/internal/update"
	"tradecraft/internal/version"
)

// What the Launch at login row reads and writes. Tests replace them: none may touch the real user's login
// items.
var (
	autostartEnabled = autostart.Enabled
	autostartSet     = autostart.Set
	autostartOpen    = autostart.OpenLoginItems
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

// updatesChecked is whether this build checks for updates at all: not a dev build, nor with TC_NO_UPDATE_CHECK=1.
// The main menu's switch is shown only then. Tests replace it.
var updatesChecked = func() bool { return !update.New(update.Options{Current: version.Version}).Off() }

// hooks is what the desktop gives the shell beyond the data (shell.Config.Desktop): the system's
// appearance, launch at login for this executable, the proxy, and the update check's switch.
func (d *desktop) hooks() *shell.DesktopHooks {
	h := &shell.DesktopHooks{
		FollowSystem: func(on bool) { d.follow.set(on) },
		LoginItem: func() (bool, error) {
			exe, err := executablePath()
			if err != nil {
				return false, err
			}
			on, err := autostartEnabled(exe)
			return on, loginErr(err)
		},
		SetLoginItem: func(on bool) error {
			exe, err := executablePath()
			if err != nil {
				return err
			}
			return loginErr(autostartSet(on, exe))
		},
		SetProxy:   d.proxy.set,
		ProxySaved: d.proxy.saved,
	}
	if runtime.GOOS == "darwin" {
		h.OpenLoginItems = func() error { return autostartOpen() }
	}
	if updatesChecked() {
		h.CheckUpdates = d.checkUpdatesNow
	}
	return h
}

// loginErr is autostart's error as the shell knows it: a login item waiting for approval is
// shell.ErrLoginNeedsApproval.
func loginErr(err error) error {
	if errors.Is(err, autostart.ErrNeedsApproval) {
		return shell.ErrLoginNeedsApproval
	}
	return err
}
