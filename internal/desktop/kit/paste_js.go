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

// redoKey is Ctrl+Y in a page for somebody whose system isn't a Mac, where every field of the browser's has
// it for redo, beside Ctrl+Shift+Z. On a Mac ⌘Y is the browser's.
func redoKey(e *widget.Editor, mac bool) event.Filter {
	if mac {
		return nil
	}
	return key.Filter{Focus: e, Name: "Y", Required: key.ModCtrl}
}

// showKeyboard gives Gio's text area the browser's focus at the end of this frame, with the command that
// gives a field the keyboard. The browser sends what is typed to the element with its focus, and nothing
// the browser does comes between a frame's start and its end.
//
// Gio's editor asks for the same when it hears that it has the keyboard, which is a frame later. The
// letters typed in that frame went to the window, where nothing read them: after the E that opened
// symbol search, the "TH" of "ETHUSDT" typed fast was lost.
func showKeyboard(gtx layout.Context) { gtx.Execute(key.SoftKeyboardCmd{Show: true}) }

// tellSelection tells the window what is selected in a field, or where its caret is, at the end of the
// field's Layout. grabbed is whether the field gets the keyboard when this frame ends, and ascent and
// descent are how far the caret goes above and below the text's baseline.
//
// Gio's page puts what is typed next at the place the window last heard of, and the field's editor tells it
// that. Two cases need more than the editor says.
//
// The first is a field that gets the keyboard at the end of this frame, with the letters that came before
// the focus already in it. An editor says where its caret is when that changes, and the window listens only
// to the one with the keyboard. A field whose editor has read this frame's events already (the shell asks
// a field what was typed before it lays it out) gets the keyboard only when the frame ends, and its editor
// says where its caret is a frame later, when it hears of the focus. What was typed between those two
// frames went to the text's start: "BTCUSDT" typed on a slow machine became "TCUSDTB". This command is
// carried out after the one for the focus, so the window knows the place from the start.
//
// The second is a selection that was made to the right, or of everything. The editor says first the end
// that moves and then the one that stays, and Gio's page puts the caret for the next letter after the first
// of the two, and an input method's text there: "xy" typed over the "bcd" of "abcde" became "axey", and an
// accent composed over a selection left the selection in the text. So the window is told the same range
// with its ends in order, after the editor's own word.
func tellSelection(gtx layout.Context, e *widget.Editor, grabbed bool, ascent, descent int) {
	start, end := e.Selection()
	focused := gtx.Focused(e)
	if focused && start <= end || !focused && !grabbed {
		return // the editor has said it
	}
	gtx.Execute(key.SelectionCmd{
		Tag:   e,
		Range: key.Range{Start: min(start, end), End: max(start, end)},
		Caret: key.Caret{Pos: layout.FPt(e.CaretCoords().Round()), Ascent: float32(ascent), Descent: float32(descent)},
	})
}

// arrowsCollapse has an arrow key without a modifier put the caret at that end of the selection, as a
// browser's own field does and as somebody in a browser expects: after ⌘A the right arrow goes to the
// text's end. Gio's editor moves one letter on from the end of the selection that moved last, which after
// ⌘A is the text's start. The desktop's fields have the editor's keys still.
var arrowsCollapse = true
