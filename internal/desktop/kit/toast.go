package kit

import (
	"image"
	"image/color"
	"time"

	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/unit"
)

// ToastKind is what a toast is about, which its left edge shows.
type ToastKind uint8

const (
	Info  ToastKind = iota // the accent colour
	Error                  // the down colour
	Alert                  // amber: an alert has fired
)

// app.css's .toasts and .toast, in dp.
const (
	toastTime             = 3500 * time.Millisecond
	toastCorner   unit.Dp = 14 // from the window's bottom right corner
	toastGap      unit.Dp = 8  // between two
	toastMaxWidth unit.Dp = 360
	toastPadX     unit.Dp = 12
	toastPadY     unit.Dp = 10
	toastEdge     unit.Dp = 3 // the coloured left edge
	toastRadius   unit.Dp = 6
)

// alertColour is .toast.alert's, in both themes.
var alertColour = color.NRGBA{R: 0xf7, G: 0xa6, B: 0x00, A: 0xff}

type toast struct {
	text  string
	kind  ToastKind
	d     time.Duration
	until time.Time       // set in the first frame that shows it
	rect  image.Rectangle // where it was drawn last
}

// Toast shows text at the bottom right of the window for 3.5 s.
//
// It is called while the window's frame is laid out, before the host, as the handler of an event is. What
// calls it at another time asks the window for a frame.
func (h *Host) Toast(text string, kind ToastKind) { h.ToastFor(text, kind, toastTime) }

// ToastFor is Toast for another length of time.
func (h *Host) ToastFor(text string, kind ToastKind, d time.Duration) {
	if d <= 0 {
		d = toastTime
	}
	h.toasts = append(h.toasts, toast{text: text, kind: kind, d: d})
}

// layoutToasts draws the toasts above each other, the newest lowest, drops those whose time is over and
// asks for the frame in which the next one goes.
func (h *Host) layoutToasts(gtx layout.Context, th *Theme) {
	if len(h.toasts) == 0 {
		return
	}
	now := gtx.Now
	kept := h.toasts[:0]
	var next time.Time
	for _, t := range h.toasts {
		if t.until.IsZero() {
			t.until = now.Add(t.d)
		}
		if !now.Before(t.until) {
			continue
		}
		if next.IsZero() || t.until.Before(next) {
			next = t.until
		}
		kept = append(kept, t)
	}
	clear(h.toasts[len(kept):]) // not to keep their texts
	h.toasts = kept
	if len(kept) == 0 {
		return
	}
	gtx.Execute(op.InvalidateCmd{At: next})

	window := gtx.Constraints.Max
	corner := gtx.Dp(toastCorner)
	cgtx := gtx
	cgtx.Constraints = layout.Constraints{Max: image.Pt(max(0, min(gtx.Dp(toastMaxWidth), window.X-2*corner)), 1<<20)}
	bottom := window.Y - corner
	for i := len(kept) - 1; i >= 0; i-- {
		t := &kept[i]
		m := op.Record(gtx.Ops)
		size := th.toastCard(cgtx, t.text, t.kind).Size
		card := m.Stop()
		at := image.Pt(window.X-corner-size.X, bottom-size.Y)
		t.rect = image.Rectangle{Min: at, Max: at.Add(size)}
		if at.Y < 0 && i < len(kept)-1 {
			// It and the older ones wait until the newer ones have gone. A short older one that would
			// fit isn't shown before it: they come in the order they were sent.
			for j := range kept[:i+1] {
				kept[j].rect = image.Rectangle{}
			}
			break
		}
		m = op.Record(gtx.Ops)
		off := op.Offset(at).Push(gtx.Ops)
		card.Add(gtx.Ops)
		off.Pop()
		op.Defer(gtx.Ops, m.Stop())
		bottom = at.Y - gtx.Dp(toastGap)
	}
}

// toastCard draws a toast at the origin, at most gtx.Constraints.Max.X wide.
func (th *Theme) toastCard(gtx layout.Context, s string, kind ToastKind) layout.Dimensions {
	line := max(1, gtx.Dp(1))
	edge, padX, padY := gtx.Dp(toastEdge), gtx.Dp(toastPadX), gtx.Dp(toastPadY)
	lgtx := gtx
	lgtx.Constraints = layout.Constraints{Max: image.Pt(max(0, gtx.Constraints.Max.X-edge-line-2*padX), 1<<20)}
	m := op.Record(gtx.Ops)
	text := th.Wrapped(lgtx, s, Body, th.Text).Size
	content := m.Stop()

	size := image.Pt(edge+padX+text.X+padX+line, line+padY+text.Y+padY+line)
	r := image.Rectangle{Max: size}
	radius := gtx.Dp(toastRadius)
	Shadow(gtx, th, r, radius)
	Fill(gtx, r, radius, th.Panel)
	Border(gtx, r, radius, th.Border)
	col := th.Accent
	switch kind {
	case Error:
		col = th.Down
	case Alert:
		col = alertColour
	}
	// The left edge is the card's left end, with its corners. Fill makes only the corners paths: clipped by
	// a path of the whole card, Mesa left the straight part a little short of full, which shows as a tint of
	// the background on a light one.
	left := clip.Rect{Max: image.Pt(edge, size.Y)}.Push(gtx.Ops)
	Fill(gtx, r, radius, col)
	left.Pop()
	at := op.Offset(image.Pt(edge+padX, line+padY)).Push(gtx.Ops)
	content.Add(gtx.Ops)
	at.Pop()
	return layout.Dimensions{Size: size}
}
