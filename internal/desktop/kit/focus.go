package kit

import (
	"slices"
	"time"

	"gioui.org/layout"
)

// FocusSet knows whether a text field of the window has the keyboard. Its zero value is ready. Every text
// field of the window is laid out with the same one, also those in popups.
//
// A shortcut's key.Filter without a Focus gets its key whatever has the focus. So a window asks Typing
// before it reads any, at the start of the frame, and reads none while it is true.
type FocusSet struct {
	now, last []*TextField // those laid out in the frame of at so far, and in the one before
	at        time.Time
	granted   uint64 // the last request for the focus that a field got, see TextField.asked
}

// add is called by a field in its Layout. A frame is known by its time, as a field may be laid out twice in one,
// first to measure it. A field that isn't laid out any more is dropped in the second frame after that which
// has a field. Typing doesn't count it before that either: Gio takes the focus from what isn't laid out.
func (fs *FocusSet) add(gtx layout.Context, f *TextField) {
	if !gtx.Now.Equal(fs.at) {
		clear(fs.last)
		fs.now, fs.last, fs.at = fs.last[:0], fs.now, gtx.Now
	}
	if !slices.Contains(fs.now, f) {
		fs.now = append(fs.now, f)
	}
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
// A field that Focus was called for has the focus from its Layout on, and text goes to it from the next frame on.
// The keys that the window reads in the frame before that are still its own, and reach the field through Insert.
// So what reads keys asks Typing once, before the first of them.
//
// A field that loses the focus asks for another frame, in which Typing is false and the shortcuts are read
// again. One that isn't laid out any more can't, so what takes it away does (the Host does for its popups).
func (fs *FocusSet) Typing(gtx layout.Context) bool { return fs.focused(gtx) != nil }
