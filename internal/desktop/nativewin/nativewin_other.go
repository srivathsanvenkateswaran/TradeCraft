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
