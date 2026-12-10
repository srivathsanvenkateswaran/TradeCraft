// Package kittest is a window without a screen: it lays a UI out through Gio's input router and gives it
// the events that a window would. It sends nothing to the operating system.
package kittest

import (
	"image"
	"sync"
	"testing"
	"time"
	"unicode/utf8"

	"gioui.org/f32"
	"gioui.org/io/event"
	"gioui.org/io/input"
	"gioui.org/io/key"
	"gioui.org/io/pointer"
	"gioui.org/io/semantic"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/unit"
)

// start is the time of a window's first frame.
var start = time.Date(2026, time.January, 5, 12, 0, 0, 0, time.UTC)

// maxInARow is how many frames may each ask for the next one at once.
const maxInARow = 20

// Window lays out frames when a window of Gio v0.10.3 would (processEvent and updateState in its
// app/window.go): after an event that something gets, at the time a frame asked for, and when the window has
// another size. So a widget that changes something and doesn't ask for a frame isn't drawn, and nothing is
// when nothing changed. Frames counts them.
//
// A method returns when no more frames are due. It is as if the user were slow: what a frame puts off to the
// next one, such as the event of a new focus, has arrived before the next event. Send is for events that
// come faster than that.
//
// Its time stands still except for Advance. So two clicks are a double click if there is no Advance
// between them, and something that asks for frames at once until time has passed fails the test.
type Window struct {
	t      *testing.T
	layout func(gtx layout.Context)
	router input.Router
	ops    op.Ops
	size   image.Point
	metric unit.Metric
	// now is written only by the test's goroutine, under nowMu, so that Now may be read from any goroutine:
	// a shell's load asks its clock on a goroutine of its own.
	nowMu  sync.Mutex
	now    time.Time
	frames int

	hasNextFrame bool
	nextFrame    time.Time
}

// New opens a window of size device pixels, with scale of them per dp and sp, and lays out its first frame.
func New(t *testing.T, size image.Point, scale float32, frame func(gtx layout.Context)) *Window {
	t.Helper()
	w := &Window{t: t, layout: frame, metric: unit.Metric{PxPerDp: scale, PxPerSp: scale}, now: start}
	w.Resize(size)
	return w
}

// Frame lays out a frame that nothing in the window asked for, as app.Window.Invalidate does.
func (w *Window) Frame() {
	w.t.Helper()
	w.setNextFrame(time.Time{})
	w.drawDue()
}

// Frames is how many frames there were so far.
func (w *Window) Frames() int { return w.frames }

// Resize gives the window another size, in device pixels, and lays out a frame. If it gets smaller, the
// focus is scrolled into what is left.
func (w *Window) Resize(size image.Point) {
	w.t.Helper()
	if size.X <= 0 || size.Y <= 0 {
		w.t.Fatalf("a window of %v", size)
	}
	if size.X < w.size.X || size.Y < w.size.Y {
		w.router.RevealFocus(image.Rectangle{Max: size})
	}
	w.size = size
	w.Frame()
}

// Send gives the window events that all come before it can draw, and lays out a frame if one of them asks
// for it.
func (w *Window) Send(events ...event.Event) {
	w.t.Helper()
	for _, e := range events {
		w.process(e)
	}
	w.drawDue()
}

// process is app.Window.processEvent for an input event.
func (w *Window) process(e event.Event) {
	dir := key.FocusDirection(-1)
	if k, ok := e.(key.Event); ok && k.State == key.Press && k.Name == key.NameTab {
		switch k.Modifiers {
		case 0:
			dir = key.FocusForward
		case key.ModShift:
			dir = key.FocusBackward
		}
	}
	if dir != -1 {
		e = input.SystemEvent{Event: e}
	}
	w.router.Queue(e)
	at, handled := w.router.WakeupTime()
	if dir != -1 && !handled {
		w.router.MoveFocus(dir)
		if _, moved := w.router.WakeupTime(); moved {
			w.router.RevealFocus(image.Rectangle{Max: w.size})
		}
		at, handled = w.router.WakeupTime()
	}
	if handled {
		w.setNextFrame(at)
	}
}

func (w *Window) setNextFrame(at time.Time) {
	if !w.hasNextFrame || at.Before(w.nextFrame) {
		w.hasNextFrame, w.nextFrame = true, at
	}
}

// Step lays out one frame and no more, also when that frame asks for another one at once. It is for what
// comes between two frames that follow each other, as keys typed faster than the window draws. The frame
// that was asked for is laid out with the next event or Frame.
func (w *Window) Step() {
	w.t.Helper()
	w.draw()
}

// draw lays out one frame.
func (w *Window) draw() {
	w.hasNextFrame = false
	w.ops.Reset()
	w.layout(layout.Context{
		Constraints: layout.Exact(w.size),
		Metric:      w.metric,
		Now:         w.now,
		Source:      w.router.Source(),
		Ops:         &w.ops,
	})
	w.router.Frame(&w.ops)
	w.frames++
	if at, ok := w.router.WakeupTime(); ok {
		w.setNextFrame(at)
	}
}

// drawDue lays out frames until none is due.
func (w *Window) drawDue() {
	w.t.Helper()
	for range maxInARow {
		if !w.hasNextFrame || w.nextFrame.After(w.now) {
			return
		}
		w.draw()
	}
	if w.hasNextFrame && !w.nextFrame.After(w.now) {
		w.t.Fatalf("%d frames in a row each asked for another one at once", maxInARow)
	}
}

func (w *Window) pointer(kind pointer.Kind, x, y float32, buttons pointer.Buttons) pointer.Event {
	return pointer.Event{
		Kind: kind, Source: pointer.Mouse, Buttons: buttons, Position: f32.Pt(x, y), Time: w.now.Sub(start),
	}
}

// Pointer sends one event of the mouse at (x, y) with buttons down: a press, a move with the button held or
// a release, for a test that does something between them.
func (w *Window) Pointer(kind pointer.Kind, x, y float32, buttons pointer.Buttons) {
	w.t.Helper()
	w.Send(w.PointerEvent(kind, x, y, buttons))
}

// PointerEvent is the event Pointer sends, for a test that sends it in one frame with others.
func (w *Window) PointerEvent(kind pointer.Kind, x, y float32, buttons pointer.Buttons) pointer.Event {
	return w.pointer(kind, x, y, buttons)
}

// Move moves the pointer to (x, y). Pointer positions are device pixels of the window.
func (w *Window) Move(x, y float32) {
	w.t.Helper()
	w.Send(w.pointer(pointer.Move, x, y, 0))
}

// Click moves the pointer to (x, y) and presses and releases the primary button.
func (w *Window) Click(x, y float32) {
	w.t.Helper()
	w.Move(x, y)
	w.Send(w.pointer(pointer.Press, x, y, pointer.ButtonPrimary))
	w.Send(w.pointer(pointer.Release, x, y, 0))
}

// RightClick moves the pointer to (x, y) and presses and releases the secondary button.
func (w *Window) RightClick(x, y float32) {
	w.t.Helper()
	w.Move(x, y)
	w.Send(w.pointer(pointer.Press, x, y, pointer.ButtonSecondary))
	w.Send(w.pointer(pointer.Release, x, y, 0))
}

// ClickWith is Click with the keys mods held.
func (w *Window) ClickWith(x, y float32, mods key.Modifiers) {
	w.t.Helper()
	w.Move(x, y)
	press, release := w.pointer(pointer.Press, x, y, pointer.ButtonPrimary), w.pointer(pointer.Release, x, y, 0)
	press.Modifiers, release.Modifiers = mods, mods
	w.Send(press)
	w.Send(release)
}

// LongPress puts a finger down at (x, y), lets d pass, with the frames asked for meanwhile, and lifts it.
func (w *Window) LongPress(x, y float32, d time.Duration) {
	w.t.Helper()
	down := w.pointer(pointer.Press, x, y, 0)
	down.Source = pointer.Touch
	w.Send(down)
	w.Advance(d)
	up := w.pointer(pointer.Release, x, y, 0)
	up.Source = pointer.Touch
	w.Send(up)
}

// Drag moves the pointer to (x0, y0), presses the primary button, moves to (x1, y1) in steps equal moves
// and releases.
func (w *Window) Drag(x0, y0, x1, y1 float32, steps int) {
	w.t.Helper()
	if steps < 1 {
		w.t.Fatalf("a drag in %d steps", steps)
	}
	w.Move(x0, y0)
	w.Send(w.pointer(pointer.Press, x0, y0, pointer.ButtonPrimary))
	for i := 1; i <= steps; i++ {
		part := float32(i) / float32(steps)
		w.Send(w.pointer(pointer.Move, x0+(x1-x0)*part, y0+(y1-y0)*part, pointer.ButtonPrimary))
	}
	w.Send(w.pointer(pointer.Release, x1, y1, 0))
}

// Scroll turns the wheel with the pointer at (x, y). Positive distances show what is further right and
// further down. The pointer has to be there already for what is under it to be hovered.
func (w *Window) Scroll(x, y, dx, dy float32) {
	w.t.Helper()
	e := w.pointer(pointer.Scroll, x, y, 0)
	e.Scroll = f32.Pt(dx, dy)
	w.Send(e)
}

// Press presses and releases a key. A letter doesn't reach a text field that way: that is Type. Tab and
// Shift+Tab move the focus if nothing asks for them.
//
// With key.ModShortcut there is no release: AppKit sends none while Cmd is held. So a shortcut that needs a
// second frame has to ask for it.
func (w *Window) Press(name key.Name, mods key.Modifiers) {
	w.t.Helper()
	w.Send(key.Event{Name: name, Modifiers: mods, State: key.Press})
	if !mods.Contain(key.ModShortcut) {
		w.Send(key.Event{Name: name, Modifiers: mods, State: key.Release})
	}
}

// Type gives the focused field text in one edit, in the place of its selection or at its caret. Without
// a focused field nothing gets it.
func (w *Window) Type(text string) {
	w.t.Helper()
	sel := w.router.EditorState().Selection.Range
	caret := min(sel.Start, sel.End) + utf8.RuneCountInString(text)
	w.Send(key.EditEvent{Range: sel, Text: text}, key.SelectionEvent{Start: caret, End: caret})
}

// Advance lets d pass. It lays out the frames that were asked for in that time, each at its own time, and
// none if there are none.
func (w *Window) Advance(d time.Duration) {
	w.t.Helper()
	end := w.now.Add(d)
	for w.hasNextFrame && !w.nextFrame.After(end) {
		w.setNow(w.nextFrame)
		w.drawDue()
	}
	w.setNow(end)
}

// setNow sets the window's time.
func (w *Window) setNow(t time.Time) {
	w.nowMu.Lock()
	w.now = t
	w.nowMu.Unlock()
}

// Now is the window's time. It may be called from any goroutine.
func (w *Window) Now() time.Time {
	w.nowMu.Lock()
	defer w.nowMu.Unlock()
	return w.now
}

// Wakeup is when the window lays out another frame if nothing happens, if it does.
func (w *Window) Wakeup() (time.Time, bool) { return w.nextFrame, w.hasNextFrame }

// WriteClipboard is what the frames since the last call wrote to the clipboard, with its type: the last
// clipboard.WriteCmd they executed.
func (w *Window) WriteClipboard() (mime string, data []byte, ok bool) {
	return w.router.WriteClipboard()
}

// Cursor is what the pointer looks like where it is.
func (w *Window) Cursor() pointer.Cursor { return w.router.Cursor() }

// Ops is the last frame, for goldentest.Render. The next frame overwrites it.
func (w *Window) Ops() *op.Ops { return &w.ops }

// Text is a label of the last frame.
type Text struct {
	Text   string // all of it, also if it is cut off with "…"
	Bounds image.Rectangle
}

// Texts is the labels of the last frame that are at least partly in the window, in the order they are
// drawn. It has what kit's Label and widget.Label draw, but not the text of a widget.Editor.
//
// The bounds of kit's labels are those of the text. Those of a widget.Label are all the room it had. Gio
// doesn't say what of them a clip around the label hides.
func (w *Window) Texts() []Text {
	var texts []Text
	var add func(n input.SemanticNode)
	add = func(n input.SemanticNode) {
		if n.Desc.Label != "" && n.Desc.Bounds.Overlaps(image.Rectangle{Max: w.size}) {
			texts = append(texts, Text{n.Desc.Label, n.Desc.Bounds})
		}
		for _, c := range n.Children {
			add(c)
		}
	}
	add(w.router.AppendSemantics(nil)[0])
	return texts
}

// Find is where the first of Texts that is exactly text is, if there is one.
func (w *Window) Find(text string) (image.Rectangle, bool) {
	for _, t := range w.Texts() {
		if t.Text == text {
			return t.Bounds, true
		}
	}
	return image.Rectangle{}, false
}

// FindDescribed is where the first thing of the last frame with that description is, whatever it is, if there
// is one: a scrollbar is "Scroll bar".
func (w *Window) FindDescribed(name string) (image.Rectangle, bool) {
	var at image.Rectangle
	found := false
	var find func(n input.SemanticNode)
	find = func(n input.SemanticNode) {
		if !found && n.Desc.Description == name {
			at, found = n.Desc.Bounds, true
		}
		for _, c := range n.Children {
			find(c)
		}
	}
	find(w.router.AppendSemantics(nil)[0])
	return at, found
}

// FindButton is where the first button of the last frame with that name is, if there is one. A button's
// name is its label, or its tooltip's name if it has only an icon.
func (w *Window) FindButton(name string) (image.Rectangle, bool) {
	var at image.Rectangle
	found := false
	var find func(n input.SemanticNode)
	find = func(n input.SemanticNode) {
		if !found && n.Desc.Class == semantic.Button && n.Desc.Description == name {
			at, found = n.Desc.Bounds, true
		}
		for _, c := range n.Children {
			find(c)
		}
	}
	find(w.router.AppendSemantics(nil)[0])
	return at, found
}

// FindButtonIn is FindButton among the buttons that are inside r: for a name that something outside a
// dialog has too.
func (w *Window) FindButtonIn(name string, r image.Rectangle) (image.Rectangle, bool) {
	var at image.Rectangle
	found := false
	var find func(n input.SemanticNode)
	find = func(n input.SemanticNode) {
		if !found && n.Desc.Class == semantic.Button && n.Desc.Description == name && n.Desc.Bounds.In(r) {
			at, found = n.Desc.Bounds, true
		}
		for _, c := range n.Children {
			find(c)
		}
	}
	find(w.router.AppendSemantics(nil)[0])
	return at, found
}
