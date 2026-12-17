package kit

import (
	"image"
	"math"

	"gioui.org/io/event"
	"gioui.org/io/pointer"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
)

// ScrollArea scrolls content of a height the caller knows, drawn in one piece: rows of more than one
// height, such as a statement's in the financials page, that a List can't have. The wheel, a finger and the
// kit's scrollbar at the right edge move it. Its zero value is ready; the caller keeps it between frames.
type ScrollArea struct {
	off      int
	scroller scroller
	bar      Scrollbar
	over     bool
}

// Offset is how far the content is scrolled, in device pixels.
func (a *ScrollArea) Offset() int { return a.off }

// ScrollTo scrolls to px from the content's top, as far as the content goes.
func (a *ScrollArea) ScrollTo(px int) { a.off = max(px, 0) }

// Layout draws content, height device pixels high, in gtx.Constraints.Max with the part from Offset in view.
// content draws at the content's origin, and is given what is in view: from top to top plus the area's height.
func (a *ScrollArea) Layout(gtx layout.Context, th *Theme, height int, content func(gtx layout.Context, top int)) layout.Dimensions {
	size := gtx.Constraints.Max
	most := max(0, height-size.Y)
	a.off = min(max(a.off, 0), most)
	a.off = min(max(a.off+a.scroller.update(gtx, a.off, most-a.off), 0), most)
	for {
		ev, ok := gtx.Event(pointer.Filter{Target: a, Kinds: pointer.Enter | pointer.Leave | pointer.Move | pointer.Cancel})
		if !ok {
			break
		}
		if e, ok := ev.(pointer.Event); ok {
			a.over = e.Kind == pointer.Enter || e.Kind == pointer.Move
		}
	}
	defer clip.Rect{Max: size}.Push(gtx.Ops).Pop()
	a.scroller.add(gtx.Ops)
	event.Op(gtx.Ops, a)

	// The bar first, so that a drag in this frame moves the content of this frame too.
	var bar op.CallOp
	if height > 0 {
		m := op.Record(gtx.Ops)
		bg := gtx
		bg.Constraints = layout.Exact(image.Pt(gtx.Dp(scrollbarWidth), size.Y))
		Scroll(bg, th, &a.bar, a.over, float32(a.off)/float32(height), float32(a.off+size.Y)/float32(height))
		bar = m.Stop()
		if d := a.bar.ScrollDistance(); d != 0 {
			a.off = min(max(a.off+int(math.Round(float64(d)*float64(height))), 0), most)
		}
	}
	cg := gtx
	cg.Constraints = layout.Constraints{Max: image.Pt(size.X, max(height, size.Y))}
	t := op.Offset(image.Pt(0, -a.off)).Push(gtx.Ops)
	content(cg, a.off)
	t.Pop()
	t = op.Offset(image.Pt(size.X-gtx.Dp(scrollbarWidth), 0)).Push(gtx.Ops)
	bar.Add(gtx.Ops)
	t.Pop()
	return layout.Dimensions{Size: size}
}
