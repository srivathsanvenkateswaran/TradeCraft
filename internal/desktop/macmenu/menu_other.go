//go:build !darwin

package macmenu

// Install does nothing: only macOS has a menu bar of the app's own.
func Install(handle func(Command), enabled, checked func(Command) bool) {}
