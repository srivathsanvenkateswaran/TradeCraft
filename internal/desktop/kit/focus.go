package kit

import (
	"slices"

	"gioui.org/layout"
)

// FocusSet knows whether a text field of the window has the keyboard. Its zero value is ready. Every text
// field of the window is laid out with the same one, also those in popups.
//
// A shortcut's key.Filter without a Focus gets its key whatever has the focus. So a window asks Typing
// before it reads any, at the start of the frame, and reads none while it is true.
type FocusSet struct {
	now, last []*TextField // those laid out in this frame so far and in the one before
}

// add is called by a field in its Layout. When a field comes that is in the list already, a new frame has
// begun. So a field that is gone is dropped two frames after that, and the focus of such a field is nobody's.
func (fs *FocusSet) add(f *TextField) {
	if slices.Contains(fs.now, f) {
		fs.now, fs.last = fs.last[:0], fs.now
	}
	fs.now = append(fs.now, f)
}

// focused is the field that has the focus, or nil.
func (fs *FocusSet) focused(gtx layout.Context) *TextField {
	for _, fields := range [...][]*TextField{fs.last, fs.now} {
		for _, f := range fields {
			if f.Focused(gtx) {
				return f
			}
		}
	}
	return nil
}

// Typing is whether a text field has the focus. gtx is the window's, with input.
//
// Text goes to a field from the frame after the one in which it got the focus. The keys read in that frame
// came before it and reach the field only through Insert. So what reads keys asks Typing once, before the
// first of them, and not again when one has opened a field.
//
// A field that loses the focus asks for another frame, in which Typing is false and the shortcuts are read
// again. One that isn't laid out any more can't, so what takes it away does (the Host does for its popups).
func (fs *FocusSet) Typing(gtx layout.Context) bool { return fs.focused(gtx) != nil }
