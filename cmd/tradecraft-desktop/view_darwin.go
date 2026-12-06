package main

import "gioui.org/app"

// viewHandle is the window's NSView, which the pinch monitor reports events against.
func viewHandle(e app.ViewEvent) uintptr {
	if v, ok := e.(app.AppKitViewEvent); ok {
		return v.View
	}
	return 0
}
