//go:build !darwin && !windows

package nativewin

import "gioui.org/app"

func options() []app.Option { return nil }

// Install does nothing: the system's title bar stays, and the strip is a row under it.
func Install(app.ViewEvent) Insets { return Insets{SystemBar: true} }

// Frame answers false: a window's place isn't known here.
func Frame(app.ViewEvent) (Rect, bool) { return Rect{}, false }

// SetFrame answers false: a window can't be placed here.
func SetFrame(app.ViewEvent, Rect) bool { return false }

// Displays is empty: the windows keep their size and mode only.
func Displays() []Rect { return nil }

// Forget does nothing.
func Forget(app.ViewEvent) {}

// OnReopen does nothing: there is no Dock.
func OnReopen(func()) bool { return false }

// PxPerDp is 1: no frame is read here.
func PxPerDp() float32 { return 1 }

// DisplayAsleep is false: only a Mac's sleeping display is known to keep Gio from making a window.
func DisplayAsleep() bool { return false }

// SetTitle answers false: the caller sets the title through Gio.
func SetTitle(app.ViewEvent, string) bool { return false }

// Front answers false: the caller raises the window through Gio.
func Front(app.ViewEvent) bool { return false }

// Minimized is false: it isn't known here.
func Minimized(app.ViewEvent) bool { return false }
