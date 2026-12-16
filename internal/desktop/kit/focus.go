package kit

import (
	"slices"
	"sync"
	"time"

	"gioui.org/layout"
	"gioui.org/op"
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

	// For a page's copy, cut and paste events, which come between the frames and on another goroutine.
	mu     sync.Mutex
	frame  time.Time  // of the last frame that began (begin)
	typing *TextField // the field that had the focus when it was laid out in that frame
	// code is the code editor that was laid out last, and typingCode the one that had the focus when it was
	// laid out in that frame (codeedit.go): it types as a field does.
	code, typingCode *CodeEditor
	texts            []replaced // from Replace, for the field with the focus
}

// replaced is a text that Replace was given, and how many frames have begun since.
type replaced struct {
	text   string
	frames int
}

// replaceFrames is for how many frames a text from Replace waits for a field with the focus. A field that
// is asked to take the focus has it in the frame of that call or, if it was laid out before the call, in
// the next.
const replaceFrames = 2

// add is called by a field in its Layout. A frame is known by its time, as a field may be laid out twice in one,
// first to measure it. A field that isn't laid out any more is dropped in the second frame after that which
// has a field. Typing doesn't count it before that either: Gio takes the focus from what isn't laid out.
func (fs *FocusSet) add(gtx layout.Context, f *TextField) {
	fs.begin(gtx, false)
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
//
// It is asked once in a frame, so each call is a new frame for Selected and Replace.
func (fs *FocusSet) Typing(gtx layout.Context) bool {
	fs.begin(gtx, true)
	f := fs.focused(gtx)
	if f == nil {
		return fs.codeTyping(gtx)
	}
	// Before anybody asks the field what changed: symbol search looks for a paste in this frame then.
	fs.hand(gtx, f)
	return true
}

// begin notices a new frame: no field has been laid out with the focus in it yet, and what Replace was
// given is a frame older. A call of Typing is one, and so is a field laid out at another time than the last
// frame's, in a window that doesn't ask Typing.
func (fs *FocusSet) begin(gtx layout.Context, typing bool) {
	fs.mu.Lock()
	defer fs.mu.Unlock()
	if !typing && gtx.Now.Equal(fs.frame) {
		return
	}
	fs.frame, fs.typing, fs.typingCode = gtx.Now, nil, nil
	kept := fs.texts[:0]
	for _, r := range fs.texts {
		if r.frames++; r.frames <= replaceFrames {
			kept = append(kept, r)
		}
	}
	clear(fs.texts[len(kept):])
	fs.texts = kept
	if len(kept) > 0 {
		// The frames that it waits for come now. Otherwise a paste on the chart would be there still for
		// the box that a letter opens a second later.
		gtx.Execute(op.InvalidateCmd{})
	}
}

// hand gives a field that has the focus what Replace was given, for the update that follows: at the frame's
// start, or in its Layout to one that got the focus since. Who asked that one what changed before its Layout
// hears of the text in another frame.
func (fs *FocusSet) hand(gtx layout.Context, f *TextField) {
	if !f.Focused(gtx) {
		return
	}
	fs.mu.Lock()
	defer fs.mu.Unlock()
	if len(fs.texts) == 0 {
		return
	}
	gtx.Execute(op.InvalidateCmd{})
	for _, r := range fs.texts {
		f.replaces = append(f.replaces, r.text)
	}
	fs.texts = nil
}

// laidOut is called by a field at the end of its Layout. One that has the focus then is the field that
// Selected is about.
func (fs *FocusSet) laidOut(gtx layout.Context, f *TextField) {
	if !f.Focused(gtx) {
		return
	}
	fs.mu.Lock()
	fs.typing = f
	fs.mu.Unlock()
}

// HasField is whether a text field had the focus when the last frame ended. It is for a page whose window
// gets the browser's focus back, and is called between frames; in a frame it is Typing that is asked.
func (fs *FocusSet) HasField() bool {
	fs.mu.Lock()
	defer fs.mu.Unlock()
	return fs.typing != nil || fs.typingCode != nil
}

// Selected is the selected text of the field that has the focus, and "" when none has it or nothing is
// selected. It is for a page's copy and cut events and is called between frames, not in one.
func (fs *FocusSet) Selected() string {
	fs.mu.Lock()
	f, code := fs.typing, fs.typingCode
	fs.mu.Unlock()
	if f == nil {
		if code != nil {
			return code.SelectedText()
		}
		return ""
	}
	return f.editor.SelectedText()
}

// Replace types text in the place of the selection of the field that has the focus, or at its caret, as a
// paste does, and takes the selection out when text is "", as a cut does. Undo takes either back. The
// field does it in the next frame, which the caller asks for, after the letters typed before it. It may
// be called on any goroutine.
//
// A page calls it from its paste and cut events, since a browser gives a page the clipboard's text only
// there without asking the user (Gio's own clipboard is navigator.clipboard, which asks in Firefox and
// Safari and doesn't exist on a page from a LAN address).
//
// Without a field that has the focus the text waits for one for two frames, and is dropped after: ⌘V right
// after the letter that opens symbol search comes before the frame that gives the field the focus.
func (fs *FocusSet) Replace(text string) {
	fs.mu.Lock()
	defer fs.mu.Unlock()
	fs.texts = append(fs.texts, replaced{text: text})
}
