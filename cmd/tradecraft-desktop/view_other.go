//go:build !darwin

package main

import "gioui.org/app"

// viewHandle is zero: pinch gestures are only reported on macOS.
func viewHandle(app.ViewEvent) uintptr { return 0 }
