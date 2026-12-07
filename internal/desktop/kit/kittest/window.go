// Package kittest is a window without a screen: it lays a UI out through Gio's input router and gives it
// the events that a window would. It sends nothing to the operating system.
package kittest

import (
	"image"
	"testing"
	"time"
	"unicode/utf8"

	"gioui.org/f32"
	"gioui.org/io/event"
	"gioui.org/io/input"
	"gioui.org/io/key"
	"gioui.org/io/pointer"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/unit"
)

// start is the time of a window's first frame.
var start = time.Date(2026, time.January, 5, 12, 0, 0, 0, time.UTC)

// Window lays out one frame after each event and when Frame is called, and never on its own. What Gio
// puts off to the frame after an event, such as the event of a new focus, arrives with the next one.
// Wakeup says when there is something like that.
//
// Its time stands still except for Advance. So two clicks are a double click if there is no Advance
// between them.
type Window struct {
	t      *testing.T
	frame  func(gtx layout.Context)
	router input.Router
	ops    op.Ops
	size   image.Point
	metric unit.Metric
	now    time.Time

	wakeup time.Time
	wakes  bool
}

// New opens a window of size device pixels, with scale of them per dp and sp, and lays out one frame.
func New(t *testing.T, size image.Point, scale float32, frame func(gtx layout.Context)) *Window {
	t.Helper()
	w := &Window{t: t, frame: frame, metric: unit.Metric{PxPerDp: scale, PxPerSp: scale}, now: start}
	w.Resize(size)
	return w
}

// Frame lays out one more frame.
func (w *Window) Frame() {
	w.ops.Reset()
	w.frame(layout.Context{
		Constraints: layout.Exact(w.size),
		Metric:      w.metric,
		Now:         w.now,
		Source:      w.router.Source(),
		Ops:         &w.ops,
	})
	w.router.Frame(&w.ops)
	w.wakeup, w.wakes = w.router.WakeupTime()
}

// Resize gives the window another size, in device pixels, and lays out a frame.
func (w *Window) Resize(size image.Point) {
	w.t.Helper()
	if size.X <= 0 || size.Y <= 0 {
		w.t.Fatalf("a window of %v", size)
	}
	w.size = size
	w.Frame()
}

// send queues events and lays out a frame for them.
func (w *Window) send(events ...event.Event) {
	w.router.Queue(events...)
	w.Frame()
}

func (w *Window) pointer(kind pointer.Kind, x, y float32, buttons pointer.Buttons) pointer.Event {
	return pointer.Event{
		Kind: kind, Source: pointer.Mouse, Buttons: buttons, Position: f32.Pt(x, y), Time: w.now.Sub(start),
	}
}

// Move moves the pointer to (x, y). Pointer positions are device pixels of the window.
func (w *Window) Move(x, y float32) { w.send(w.pointer(pointer.Move, x, y, 0)) }

// Click moves the pointer to (x, y) and presses and releases the primary button, with a frame after each.
func (w *Window) Click(x, y float32) {
	w.Move(x, y)
	w.send(w.pointer(pointer.Press, x, y, pointer.ButtonPrimary))
	w.send(w.pointer(pointer.Release, x, y, 0))
}

// Drag moves the pointer to (x0, y0), presses the primary button, moves to (x1, y1) in steps equal moves
// and releases, with a frame after each.
func (w *Window) Drag(x0, y0, x1, y1 float32, steps int) {
	w.t.Helper()
	if steps < 1 {
		w.t.Fatalf("a drag in %d steps", steps)
	}
	w.Move(x0, y0)
	w.send(w.pointer(pointer.Press, x0, y0, pointer.ButtonPrimary))
	for i := 1; i <= steps; i++ {
		part := float32(i) / float32(steps)
		w.send(w.pointer(pointer.Move, x0+(x1-x0)*part, y0+(y1-y0)*part, pointer.ButtonPrimary))
	}
	w.send(w.pointer(pointer.Release, x1, y1, 0))
}

// Scroll turns the wheel with the pointer at (x, y). Positive distances show what is further right and
// further down. The pointer has to be there already for what is under it to be hovered.
func (w *Window) Scroll(x, y, dx, dy float32) {
	e := w.pointer(pointer.Scroll, x, y, 0)
	e.Scroll = f32.Pt(dx, dy)
	w.send(e)
}

// Press presses and releases a key, with a frame after each. A letter doesn't reach a text field that way:
// that is Type. Tab and Shift+Tab move the focus if nothing asks for them, as in a window.
func (w *Window) Press(name key.Name, mods key.Modifiers) {
	press := key.Event{Name: name, Modifiers: mods, State: key.Press}
	if name == key.NameTab && mods&^key.ModShift == 0 {
		if _, pending := w.router.WakeupTime(); pending {
			w.Frame() // or an event that waits for a frame looks as if something had asked for the key
		}
		w.router.Queue(input.SystemEvent{Event: press})
		if _, handled := w.router.WakeupTime(); !handled {
			dir := key.FocusForward
			if mods == key.ModShift {
				dir = key.FocusBackward
			}
			w.router.MoveFocus(dir)
			w.router.RevealFocus(image.Rectangle{Max: w.size})
		}
		w.Frame()
	} else {
		w.send(press)
	}
	w.send(key.Event{Name: name, Modifiers: mods, State: key.Release})
}

// Type gives the focused field text in one edit, in the place of its selection or at its caret. Without
// a focused field nothing gets it.
func (w *Window) Type(text string) {
	sel := w.router.EditorState().Selection.Range
	caret := min(sel.Start, sel.End) + utf8.RuneCountInString(text)
	w.send(key.EditEvent{Range: sel, Text: text}, key.SelectionEvent{Start: caret, End: caret})
}

// Advance moves the time on by d and lays out a frame.
func (w *Window) Advance(d time.Duration) {
	w.now = w.now.Add(d)
	w.Frame()
}

// Now is the time the last frame had.
func (w *Window) Now() time.Time { return w.now }

// Wakeup is when the last frame asked for another one, if it did. The zero time is at once.
func (w *Window) Wakeup() (time.Time, bool) { return w.wakeup, w.wakes }

// Cursor is what the pointer looks like where it is.
func (w *Window) Cursor() pointer.Cursor { return w.router.Cursor() }

// Ops is the last frame, for goldentest.Render. The next frame overwrites it.
func (w *Window) Ops() *op.Ops { return &w.ops }
