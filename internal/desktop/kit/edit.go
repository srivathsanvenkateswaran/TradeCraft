package kit

import (
	"io"
	"strings"

	"gioui.org/io/clipboard"
	"gioui.org/layout"
	"gioui.org/op"
)

// EditCommand is an item of the Edit menu that works on the text field with the keyboard.
type EditCommand uint8

const (
	EditCut EditCommand = iota
	EditCopy
	EditPaste
	EditSelectAll
	EditUndo
	EditRedo
)

// Do does c to the text field that has the focus, as its keys would: Copy and Cut write the selection to the
// clipboard, and Cut takes it out as an edit that undo takes back; Paste asks for the clipboard, which the
// field puts in the place of the selection when it comes; Select All selects the whole text; Undo and Redo
// are the field's own, as ⌘Z and ⇧⌘Z in it. Copy and Cut with nothing selected do nothing, as in a browser.
// It is false when no field has the focus.
//
// The field does c when it is laid out next, after the letters typed before it, as it does its own ⌘ keys:
// on a Mac the menu bar takes those keys, and its command comes before the frame reads the letters. Do asks
// for another frame, for a field that was laid out already.
func (fs *FocusSet) Do(gtx layout.Context, c EditCommand) bool {
	f := fs.focused(gtx)
	if f == nil {
		if e := fs.code; e != nil && gtx.Focused(e) {
			e.edits = append(e.edits, c)
			gtx.Execute(op.InvalidateCmd{})
			return true
		}
		return false
	}
	f.edits = append(f.edits, c)
	gtx.Execute(op.InvalidateCmd{})
	return true
}

// edit does what Do asked of the field. gtx is the field's, after its editor has read the frame's events.
func (f *TextField) edit(gtx layout.Context, c EditCommand) {
	e := &f.editor
	switch c {
	case EditCut, EditCopy:
		text := e.SelectedText()
		if text == "" || f.Secret {
			break
		}
		gtx.Execute(clipboard.WriteCmd{Type: "application/text", Data: io.NopCloser(strings.NewReader(text))})
		if c == EditCut {
			e.Delete(1) // the selection
			f.edited()
		}
	case EditPaste:
		// The text comes as a transfer.DataEvent for the editor, which readKeys takes.
		gtx.Execute(clipboard.ReadCmd{Tag: e})
	case EditSelectAll:
		f.SelectAll()
	case EditUndo, EditRedo:
		f.undo(c == EditRedo)
	}
}
