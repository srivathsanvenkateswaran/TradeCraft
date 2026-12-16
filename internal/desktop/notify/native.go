//go:build !js

package notify

import (
	"errors"
	"os"
	"path/filepath"
	"sync"
)

// The OS's own notification centres (stage 5 overview, decision 15). Each is used only where it can work, and
// otherwise the notification goes the way stage 4 sent it:
//
//   - macOS: UNUserNotificationCenter, when the app runs from a bundle (a .app with a bundle identifier).
//     Authorisation is asked at the first notification, not at launch, off the caller's goroutine; refused, or
//     a post that fails, and the rest of the run uses osascript.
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

// nativeMac is macOS's centre, with osascript behind it. Its notifications are shown in order by a goroutine of
// its own, so that a caller (a dialog's preview, on a window's frame goroutine) never waits for the user's answer
// to the authorisation's question, nor for the centre.
type nativeMac struct {
	inBundle  func() bool
	authorize func() bool // asks, and waits for the answer
	post      func(title, body string) error
	fallback  notifier

	mu      sync.Mutex
	decided bool      // authorisation was asked and answered
	ok      bool      // and given, and no post has failed since
	queue   chan note // the notifications to show; made at the first one in a bundle
	pending sync.WaitGroup
}

// note is a notification waiting to be shown.
type note struct{ title, body string }

// macQueue is how many notifications may wait, as for the question's answer: more are dropped.
const macQueue = 32

func (n *nativeMac) notify(title, body string) error {
	if !n.inBundle() {
		return n.fallback.notify(title, body)
	}
	n.mu.Lock()
	defer n.mu.Unlock()
	if n.queue == nil {
		n.queue = make(chan note, macQueue)
		go n.run()
	}
	n.pending.Add(1)
	select {
	case n.queue <- note{title, body}:
		return nil
	default:
		n.pending.Done()
		return errors.New("notify: too many notifications are waiting for the notification centre")
	}
}

// run shows the queue's notifications, asking for authorisation before the first. The question is asked without
// mu held, so that native and notify don't wait for the user meanwhile.
func (n *nativeMac) run() {
	for m := range n.queue {
		n.mu.Lock()
		decided := n.decided
		n.mu.Unlock()
		if !decided {
			ok := n.authorize()
			n.mu.Lock()
			n.decided, n.ok = true, ok
			n.mu.Unlock()
		}
		n.show(m)
		n.pending.Done()
	}
}

func (n *nativeMac) show(m note) {
	n.mu.Lock()
	ok := n.ok
	n.mu.Unlock()
	if ok {
		if err := n.post(m.title, m.body); err == nil {
			return
		}
		n.mu.Lock()
		n.ok = false // decided once per run
		n.mu.Unlock()
	}
	n.fallback.notify(m.title, m.body)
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
