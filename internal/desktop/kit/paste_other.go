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

// redoKey is none on the desktop, whose fields have redo with Shift and Z. See paste_js.go.
func redoKey(*widget.Editor, bool) event.Filter { return nil }

// showKeyboard is nothing on the desktop, where a window that has the keyboard gets all its keys.
func showKeyboard(layout.Context) {}

// tellSelection is nothing on the desktop: see paste_js.go.
func tellSelection(layout.Context, *widget.Editor, bool, int, int) {}

// arrowsCollapse is false on the desktop: the arrow keys are the editor's. See paste_js.go. A test sets it.
var arrowsCollapse = false
