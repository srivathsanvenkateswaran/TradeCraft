package main

import (
	"os"
	"path/filepath"

	"tradecraft/internal/desktop/autostart"
	"tradecraft/internal/desktop/shell"
)

// What the Launch at login row reads and writes. Tests replace them: none may touch the real user's login
// items.
var (
	autostartEnabled = autostart.Enabled
	autostartSet     = autostart.Set
	executablePath   = executable
)

// executable is the path of this program as a login item should name it: absolute, with symbolic links
// resolved, so that a Homebrew-style link that moves doesn't leave the entry pointing at nothing, and so that
// Enabled finds it again. Under `go run` it is the temporary build, which a login item can't rely on.
func executable() (string, error) {
	exe, err := os.Executable()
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
		SetProxy:   func(raw string) (string, error) { return setProxy(d.keys, raw) },
		ProxySaved: func(url string) bool { return proxySaved(d.keys, url) },
	}
}
