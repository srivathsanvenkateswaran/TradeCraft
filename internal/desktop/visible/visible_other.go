//go:build !darwin && !windows

// Package visible tells whether a window can be seen. Only macOS and Windows are implemented; elsewhere a
// window is always seen.
package visible

// Watch does nothing on this platform.
func Watch(view uintptr) {}

// Visible is always true on this platform.
func Visible(view uintptr) bool { return true }

// Forget does nothing here: nothing is kept of a window.
func Forget(view uintptr) {}
