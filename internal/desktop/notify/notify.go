//go:build !js

// Package notify is the desktop process's notifications: the system's own notification for an alert or a
// paper execution, and its sound. The process notifies once per event, whether or not a window is open;
// the shells show only toasts, and never import this package.
//
// macOS is notified through its notification centre from the app's bundle, else osascript; Linux through
// the desktop's org.freedesktop.Notifications service; Windows by a WinRT toast under the installer's
// AppUserModelID, else the sound alone (native.go). The command, the D-Bus call and the decisions are built in
// this file, notify_os.go and native.go, so that their tests run on every system; notify_<system>.go only picks one.
package notify

import (
	"fmt"
	"sync"

	"tradecraft/internal/desktop/sounds"
)

// Desktop sends the system's notifications and plays TradeCraft's sounds. Its methods can be called from
// any goroutine.
type Desktop struct {
	os   notifier
	play func(wav []byte) (stop func(), err error) // sounds.Play, or a test's fake

	mu   sync.Mutex
	stop func() // the sound playing's, or nil
}

// A notifier shows a notification of the system's.
type notifier interface {
	notify(title, body string) error
}

// New is the notifications of the system this runs on.
func New() *Desktop { return &Desktop{os: osNotifier(), play: sounds.Play} }

// Notify shows the system's notification, with nothing where there is none (a portable Windows copy). The
// error is the system's: no notification service, say.
func (d *Desktop) Notify(title, body string) error { return d.os.notify(title, body) }

// PlaySound plays the sound called name, one of Sounds, at volume from 0 to 1, repeated for secs seconds
// (once for 0). It replaces a sound that is playing.
func (d *Desktop) PlaySound(name string, volume, secs float64) error {
	wav := sounds.WAV(name, volume, secs)
	if wav == nil {
		return fmt.Errorf("notify: there is no sound called %q", name)
	}
	d.mu.Lock()
	defer d.mu.Unlock()
	if d.stop != nil {
		d.stop()
		d.stop = nil
	}
	stop, err := d.play(wav)
	if err != nil {
		return err
	}
	d.stop = stop
	return nil
}

// StopSound stops the sound playing, if there is one.
func (d *Desktop) StopSound() {
	d.mu.Lock()
	defer d.mu.Unlock()
	if d.stop != nil {
		d.stop()
		d.stop = nil
	}
}

// Sounds is the names of the sounds, in the order a list shows them.
func (d *Desktop) Sounds() []string { return append([]string(nil), sounds.Names...) }
