//go:build !js

package notify

import (
	"os"
	"path/filepath"
	"sync"
)

// The OS's own notification centres (stage 5 overview, decision 15). Each is used only where it can work, and
// otherwise the notification goes the way stage 4 sent it:
//
//   - macOS: UNUserNotificationCenter, when the app runs from a bundle (a .app with a bundle identifier).
//     Authorisation is asked at the first notification, not at launch; refused, or a post that fails, and the
//     rest of the run uses osascript.
//   - Windows: a WinRT toast under the app's AppUserModelID, when the Start menu has the MSI's shortcut with
//     it (the user's or all users'), else the sound and the in-app toast alone. No process is started for it:
//     never PowerShell, never a script host.
//
// The decisions are here, with the system's calls given as functions, so that their tests run on every system.

// native is a notifier that says whether it uses the OS's own centre.
type native interface {
	notifier
	native() bool
}

// Native is whether notifications go to the OS's own centre: for the Settings row that says how alerts are
// shown.
func (d *Desktop) Native() bool {
	n, ok := d.os.(native)
	return ok && n.native()
}

// nativeMac is macOS's centre, with osascript behind it.
type nativeMac struct {
	inBundle  func() bool
	authorize func() bool // asks, and waits for the answer
	post      func(title, body string) error
	fallback  notifier

	mu      sync.Mutex
	decided bool // authorisation was asked
	ok      bool // and given, and no post has failed since
}

func (n *nativeMac) notify(title, body string) error {
	if !n.inBundle() {
		return n.fallback.notify(title, body)
	}
	n.mu.Lock()
	if !n.decided {
		n.decided, n.ok = true, n.authorize()
	}
	ok := n.ok
	n.mu.Unlock()
	if ok {
		if err := n.post(title, body); err == nil {
			return nil
		}
		n.mu.Lock()
		n.ok = false // decided once per run
		n.mu.Unlock()
	}
	return n.fallback.notify(title, body)
}

func (n *nativeMac) native() bool {
	if !n.inBundle() {
		return false
	}
	n.mu.Lock()
	defer n.mu.Unlock()
	return !n.decided || n.ok
}

// nativeWin is Windows' toasts under id, the AppUserModelID.
type nativeWin struct {
	id       string
	shortcut func() bool
	toast    func(title, body string) error
	fallback notifier
}

func (n *nativeWin) notify(title, body string) error {
	if !n.native() {
		return n.fallback.notify(title, body)
	}
	return n.toast(title, body)
}

func (n *nativeWin) native() bool { return n.id != "" && n.shortcut() }

// shortcutPaths is where the MSI's Start-menu shortcut is: the user's Start menu, then all users'.
func shortcutPaths(getenv func(string) string) []string {
	var out []string
	for _, base := range []string{getenv("APPDATA"), getenv("ProgramData")} {
		if base != "" {
			out = append(out, filepath.Join(base, "Microsoft", "Windows", "Start Menu", "Programs", "TradeCraft.lnk"))
		}
	}
	return out
}

// hasShortcut is whether one of shortcutPaths is there.
func hasShortcut() bool {
	for _, p := range shortcutPaths(os.Getenv) {
		if _, err := os.Stat(p); err == nil {
			return true
		}
	}
	return false
}
