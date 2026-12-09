package kit

import (
	"image"

	"gioui.org/f32"
	"gioui.org/io/event"
	"gioui.org/io/pointer"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/unit"
)

// The floating card of TradingView's selected drawing (tradingview-ui-measurements.md, 25.2): 38 dp high,
// corners of 6, with the grip, 24 × 38, at its left. The grip's dots are 2 × 3 in a box of 8 × 12 at 8, 13.
const (
	floatingHeight unit.Dp = 38
	floatingRadius unit.Dp = 6
	gripWidth      unit.Dp = 24
	gripDotsX      unit.Dp = 8
	gripDotsY      unit.Dp = 13
	gripDot        unit.Dp = 2 // a dot's side
	gripDotsW      unit.Dp = 8 // from the left of the first column of dots to the right of the second
	gripDotsH      unit.Dp = 12
)

// Floating is a card that floats over the window's content and is moved by the grip at its left: the
// selected drawing's toolbar. It is laid out by its owner, not by the Host, so the window's keys go on
// working while it shows. Content is drawn right of the grip, in a context 38 dp high; the card is as wide
// as the grip and the content.
//
// A press on the card reaches nothing under it. A drag of the grip moves the card: Moved says where to, and
// the owner lays it out there from then on. The card stays inside the rectangle Layout is given.
type Floating struct {
	Content layout.Widget

	rect    image.Rectangle // where it was laid out last, in px of the window
	within  image.Rectangle // and what it was kept in
	grip    bool            // the grip's handler
	card    bool            // the handler that takes the presses on the card
	drag    bool            // the grip is pressed
	from    f32.Point       // the press, in the grip's own px as it was then
	moveTo  image.Point     // where the drag has put the card's corner, unread by Moved
	hasMove bool
}

// Layout draws the card with its top left corner at `at`, kept inside `within`, both in px of the window.
// gtx is the window's: its origin is the window's.
func (f *Floating) Layout(gtx layout.Context, th *Theme, at image.Point, within image.Rectangle) layout.Dimensions {
	f.update(gtx)
	h := gtx.Dp(floatingHeight)

	// The content first, to know how wide the card is; it is drawn over the card's fill.
	cgtx := gtx
	cgtx.Constraints = layout.Constraints{Min: image.Pt(0, h), Max: image.Pt(max(0, within.Dx()-gtx.Dp(gripWidth)), h)}
	macro := op.Record(gtx.Ops)
	var dims layout.Dimensions
	if f.Content != nil {
		dims = f.Content(cgtx)
	}
	content := macro.Stop()

	size := image.Pt(gtx.Dp(gripWidth)+dims.Size.X, h)
	f.within = within
	at = keepIn(at, size, within)
	f.rect = image.Rectangle{Min: at, Max: at.Add(size)}

	defer op.Offset(at).Push(gtx.Ops).Pop()
	r := image.Rectangle{Max: size}
	radius := gtx.Dp(floatingRadius)
	Shadow(gtx, th, r, radius, th.Bg)
	Fill(gtx, r, radius, th.FloatingBg)

	// The card takes the presses that its buttons don't, so that they don't reach the chart under it.
	area := clip.Rect(r).Push(gtx.Ops)
	if gtx.Enabled() {
		event.Op(gtx.Ops, &f.card)
	}
	area.Pop()

	grip := image.Rect(0, 0, gtx.Dp(gripWidth), h)
	ga := clip.Rect(grip).Push(gtx.Ops)
	if gtx.Enabled() {
		event.Op(gtx.Ops, &f.grip)
	}
	pointer.CursorGrab.Add(gtx.Ops)
	if f.drag {
		pointer.CursorGrabbing.Add(gtx.Ops)
	}
	ga.Pop()
	dot, x0, y0 := gtx.Dp(gripDot), gtx.Dp(gripDotsX), gtx.Dp(gripDotsY)
	dx, dy := gtx.Dp(gripDotsW)-dot, (gtx.Dp(gripDotsH)-dot)/2
	round := 0 // a dot of 2 px is a square; with more pixels it is round
	if dot >= 4 {
		round = dot / 2
	}
	for col := range 2 {
		for row := range 3 {
			p := image.Pt(x0+col*dx, y0+row*dy)
			Fill(gtx, image.Rectangle{Min: p, Max: p.Add(image.Pt(dot, dot))}, round, th.Grip)
		}
	}

	t := op.Offset(image.Pt(grip.Max.X, 0)).Push(gtx.Ops)
	content.Add(gtx.Ops)
	t.Pop()
	return layout.Dimensions{Size: size}
}

// keepIn moves a box of size at `at` into within, as far as it fits.
func keepIn(at, size image.Point, within image.Rectangle) image.Point {
	at.X = max(within.Min.X, min(at.X, within.Max.X-size.X))
	at.Y = max(within.Min.Y, min(at.Y, within.Max.Y-size.Y))
	return at
}

// update reads the grip's drag and lets the card's own presses go.
func (f *Floating) update(gtx layout.Context) {
	for {
		ev, ok := gtx.Event(pointer.Filter{Target: &f.card, Kinds: pointer.Press})
		if !ok {
			break
		}
		_ = ev
	}
	for {
		ev, ok := gtx.Event(pointer.Filter{Target: &f.grip, Kinds: pointer.Press | pointer.Drag | pointer.Release | pointer.Cancel})
		if !ok {
			break
		}
		e, ok := ev.(pointer.Event)
		if !ok {
			continue
		}
		switch e.Kind {
		case pointer.Press:
			if e.Buttons.Contain(pointer.ButtonPrimary) || e.Source == pointer.Touch {
				f.drag, f.from = true, e.Position
			}
		case pointer.Drag:
			if !f.drag {
				continue
			}
			// The grip's px are those of the card as it was laid out: the corner moves by as much as the
			// pointer moved from where it pressed the grip.
			d := e.Position.Sub(f.from)
			to := f.rect.Min.Add(image.Pt(int(d.X+0.5*sign(d.X)), int(d.Y+0.5*sign(d.Y))))
			to = keepIn(to, f.rect.Size(), f.within)
			if to != f.rect.Min {
				f.moveTo, f.hasMove = to, true
			}
		case pointer.Release, pointer.Cancel:
			f.drag = false
		}
	}
}

func sign(x float32) float32 {
	if x < 0 {
		return -1
	}
	return 1
}

// Moved is where a drag of the grip has put the card, once per frame while it moves. It may be asked before
// Layout, with the window's context.
func (f *Floating) Moved(gtx layout.Context) (at image.Point, ok bool) {
	f.update(gtx)
	if !f.hasMove {
		return image.Point{}, false
	}
	f.hasMove = false
	return f.moveTo, true
}

// Dragging is whether the grip is held down.
func (f *Floating) Dragging() bool { return f.drag }

// Rect is where the card was laid out last, in px of the window.
func (f *Floating) Rect() image.Rectangle { return f.rect }
