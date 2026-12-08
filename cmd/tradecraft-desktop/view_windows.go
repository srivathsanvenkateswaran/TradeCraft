package main

import "gioui.org/app"

// viewHandle is the window's HWND, which visible.Visible asks Windows about. pinch ignores it.
func viewHandle(e app.ViewEvent) uintptr {
	if v, ok := e.(app.Win32ViewEvent); ok {
		return v.HWND
	}
	return 0
}
