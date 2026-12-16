// Package autostart turns "launch at login" on and off for the desktop app: a LaunchAgent on macOS, the
// current user's Run key on Windows, an autostart file on Linux. Only the desktop app imports it; the shell is
// given two functions (Config.Desktop) and the page has none.
//
// Switching it on is the one thing the app writes outside its data folder, and switching it off removes
// exactly that. The tests point every path and key at a temp folder or a fake registry (the hooks in each
// system's file): none touches the real user's login items.
package autostart

import (
	"errors"
	"fmt"
	"path/filepath"
)

// ID names the entry on macOS (the LaunchAgent's label, and its file's name) and, in lower case without the
// prefix, on Linux. It stays until the design's decision 4 (packaging ids) is taken.
const ID = "io.github.srivathsanvenkateswaran.tradecraft"

// Name is the Run key's value on Windows and the autostart file's base name on Linux.
const Name = "TradeCraft"

// ErrUnsupported is what a system without launch at login gives.
var ErrUnsupported = errors.New("launch at login isn't available on this system")

// ErrNeedsApproval is Enabled's and Set's answer on a Mac whose login item waits for the user to allow it in
// System Settings › General › Login Items: nothing launches at login until then. OpenLoginItems opens that pane.
var ErrNeedsApproval = errors.New("TradeCraft is waiting for you to allow it in System Settings › General › Login Items")

// OpenLoginItems opens System Settings at Login Items, where the user allows a login item that ErrNeedsApproval
// waits for. ErrUnsupported on other systems.
func OpenLoginItems() error { return openLoginItems() }

// Enabled is whether this executable, exe, starts at login: what is registered names exe, and no other. An
// entry made from another copy of the app, or by hand for another program, reads as off, and so does a login
// item that waits for the user's approval, with ErrNeedsApproval.
func Enabled(exe string) (bool, error) {
	exe, err := clean(exe)
	if err != nil {
		return false, err
	}
	return enabled(exe)
}

// Set registers exe to start at login, or removes what Set registered. Registering again rewrites the entry,
// so that it names exe. Removing what isn't there is no error; it leaves the entries of other programs alone.
func Set(on bool, exe string) error {
	if !on {
		return remove()
	}
	exe, err := clean(exe)
	if err != nil {
		return err
	}
	return add(exe)
}

// clean is exe as a cleaned, absolute path.
func clean(exe string) (string, error) {
	if exe == "" || !filepath.IsAbs(exe) {
		return "", fmt.Errorf("autostart: %q isn't an absolute path", exe)
	}
	return filepath.Clean(exe), nil
}
