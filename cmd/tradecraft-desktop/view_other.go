//go:build !darwin && !windows

package main

import "gioui.org/app"

// viewHandle is zero: pinch gestures are only reported on macOS, and visible needs a window only on macOS
// and Windows.
func viewHandle(app.ViewEvent) uintptr { return 0 }
