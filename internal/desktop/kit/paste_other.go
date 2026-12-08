//go:build !js

package kit

import (
	"gioui.org/io/event"
	"gioui.org/layout"
	"gioui.org/widget"
)

// clipboardKeys is nothing on the desktop: Gio's editor takes ⌘C, ⌘X and ⌘V and uses the system's
// clipboard. See paste_js.go for a page.
func clipboardKeys(*widget.Editor) (none [3]event.Filter) { return none }

// showKeyboard is nothing on the desktop, where a window that has the keyboard gets all its keys.
func showKeyboard(layout.Context) {}
