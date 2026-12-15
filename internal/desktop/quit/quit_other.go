//go:build !darwin

// Package quit lets the app stop in order when the user quits it as a whole. Only macOS needs it: there
// Gio's Quit menu item ends the process without a DestroyEvent. Elsewhere quitting is closing the window,
// which Gio reports, and Hook does nothing.
package quit

// Hook does nothing on this platform.
func Hook(f func()) {}

// Cancel does nothing on this platform.
func Cancel() {}
