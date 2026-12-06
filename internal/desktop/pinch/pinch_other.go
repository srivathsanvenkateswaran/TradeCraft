//go:build !darwin

// Package pinch delivers trackpad pinch gestures, which Gio does not report. Only macOS is
// implemented; elsewhere it reports nothing.
package pinch

// Event is one step of a pinch: zoom by Factor around (X, Y), in device pixels from the
// top left of the window's content view.
type Event struct {
	Factor float64
	X, Y   float32
}

// Watch does nothing on this platform.
func Watch(view uintptr, h func(Event)) {}
