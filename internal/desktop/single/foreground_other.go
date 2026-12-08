//go:build !windows

package single

// allowForeground does nothing here: macOS lets the raised app activate itself, and X11 doesn't ask.
func allowForeground(pid int) {}
