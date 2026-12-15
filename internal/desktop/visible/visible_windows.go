// Package visible tells whether a window can be seen: not minimised. Gio v0.10.3 doesn't report it. The
// watchlist asks for no quotes while its window can't be seen.
//
// On Windows it asks IsIconic, on macOS it follows the window's occlusion state, and elsewhere a window is
// always seen.
package visible

import "golang.org/x/sys/windows"

var isIconic = windows.NewLazySystemDLL("user32.dll").NewProc("IsIconic")

// Watch does nothing here: Visible asks each time.
func Watch(hwnd uintptr) {}

// Visible is whether the window hwnd (Gio's app.Win32ViewEvent.HWND) isn't minimised; true for 0. It may be
// called on any goroutine.
func Visible(hwnd uintptr) bool {
	if hwnd == 0 {
		return true
	}
	r, _, _ := isIconic.Call(hwnd)
	return r == 0
}

// Forget does nothing here: nothing is kept of a window.
func Forget(view uintptr) {}
