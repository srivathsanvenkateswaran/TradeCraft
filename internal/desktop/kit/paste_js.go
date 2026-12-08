//go:build js

package kit

import (
	"gioui.org/io/event"
	"gioui.org/io/key"
	"gioui.org/layout"
	"gioui.org/widget"
)

// clipboardKeys is ⌘C, ⌘X and ⌘V in a page, or Ctrl with them where the visitor's system has it. The
// field takes them before Gio's editor does and does nothing with them: the editor would ask
// navigator.clipboard, which brings up a question in Firefox and Safari at every paste and doesn't exist
// on a page that isn't from localhost or https. The browser's copy, cut and paste events follow the keys,
// and the page does those with FocusSet.Selected and Replace.
func clipboardKeys(e *widget.Editor) [3]event.Filter {
	return [3]event.Filter{
		key.Filter{Focus: e, Name: "C", Required: key.ModShortcut},
		key.Filter{Focus: e, Name: "X", Required: key.ModShortcut},
		key.Filter{Focus: e, Name: "V", Required: key.ModShortcut},
	}
}

// showKeyboard gives Gio's text area the browser's focus at the end of this frame, with the command that
// gives a field the keyboard. The browser sends what is typed to the element with its focus, and nothing
// the browser does comes between a frame's start and its end.
//
// Gio's editor asks for the same when it hears that it has the keyboard, which is a frame later. The
// letters typed in that frame went to the window: after the one that opened symbol search, "TH" of
// "ETHUSDT" typed fast was lost.
func showKeyboard(gtx layout.Context) { gtx.Execute(key.SoftKeyboardCmd{Show: true}) }
