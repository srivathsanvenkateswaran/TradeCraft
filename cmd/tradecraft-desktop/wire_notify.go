package main

import (
	"tradecraft/internal/desktop/kit"
	"tradecraft/internal/desktop/notify"
	"tradecraft/internal/desktop/shell"
)

// notifierSink is what the process notifies through: the system's notifications and our sounds
// (internal/desktop/notify). The process has one, whatever windows are open.
type notifierSink interface {
	Notify(title, body string) error
	PlaySound(name string, volume, secs float64) error
	StopSound()
	Sounds() []string
}

// silentSink names the sounds and plays and shows nothing: what a desktop without real windows has, so
// that no test and no measurement run makes a sound or a notification on the machine it runs on.
type silentSink struct{}

func (silentSink) Notify(string, string) error              { return nil }
func (silentSink) PlaySound(string, float64, float64) error { return nil }
func (silentSink) StopSound()                               {}
func (silentSink) Sounds() []string                         { return notifySounds() }

// notifySounds is the sounds' names.
func notifySounds() []string { return (&notify.Desktop{}).Sounds() }

// sinkFor is the sink of a desktop whose windows maker makes: the system's for real windows.
func sinkFor(maker windowMaker) notifierSink {
	if _, real := maker.(gioMaker); real {
		return notify.New()
	}
	return silentSink{}
}

// deskNotifier is the shells' Notifier: the dialogs' sound list and preview, through the process's sink.
type deskNotifier struct{ sink notifierSink }

func (n deskNotifier) Preview(p shell.Notification) {
	if p.Sound != "" {
		n.sink.PlaySound(p.Sound, p.Volume, p.SoundSecs)
	}
	if p.OS {
		n.sink.Notify(p.Title, p.Body)
	}
}
func (n deskNotifier) StopSound()       { n.sink.StopSound() }
func (n deskNotifier) Sounds() []string { return n.sink.Sounds() }

func init() {
	addWiring(func(c *shell.Config, d *desktop, _ *deskTab) {
		if d.sink != nil {
			c.Notifier = deskNotifier{d.sink}
		}
	})
}

// toastFocused shows a toast in the shown tab of the window that had the keyboard last, and in no other:
// a hidden tab's shell would show it when its tab comes into sight, long after (P). With a page shown, or
// no window, there is none. It may be called on any goroutine.
func (d *desktop) toastFocused(text string, kind kit.ToastKind) {
	w := d.focused()
	if w == nil {
		return
	}
	if sh := w.shownSh.Load(); sh != nil && !sh.Hidden() {
		sh.Toast(text, kind, 0)
	}
}
