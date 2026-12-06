//go:build !darwin

// Package pinch delivers trackpad pinch gestures, which Gio does not report. Only macOS is
// implemented; elsewhere it reports nothing.
package pinch

// Event is one step of a pinch: zoom by Factor around window pixel (X, Y).
type Event struct {
	Factor float64
	X, Y   float32
}

// Start does nothing on this platform.
func Start(wake func()) {}

// Drain returns no events on this platform.
func Drain() []Event { return nil }
