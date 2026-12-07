package kit

import (
	"image"
	"runtime"

	"gioui.org/gesture"
	"gioui.org/io/event"
	"gioui.org/io/pointer"
	"gioui.org/io/semantic"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
)

// Lengths of the scrollbar, in dp.
const (
	scrollbarWidth  = 8
	scrollbarRadius = 4
	leastThumb      = 24 // proposed (P): a long list's thumb would be too small to take hold of
)

// scrollbarName is what a scrollbar is called for screen readers, and for kittest's FindDescribed.
const scrollbarName = "Scroll bar"

// Scrollbar is the state of a scrollbar, which the caller keeps between frames. Its zero value is ready.
//
// It isn't Gio's because that one's thumb is as small as the viewport's part of the content, and with a
// larger one drawn the pointer can't drag it to the end.
type Scrollbar struct {
	dragging bool
	hold     float32 // where the thumb was taken, from its top
	distance float32
}

// ScrollDistance is how far the last Scroll moved the viewport, as a part of the content's height. It is
// negative towards the start.
func (sb *Scrollbar) ScrollDistance() float32 { return sb.distance }

// Dragging is whether the thumb is held.
func (sb *Scrollbar) Dragging() bool { return sb.dragging }

// Scroll draws the kit's scrollbar for a viewport over content of a known height. start and end are where
// the viewport starts and ends in the content, from 0 to 1. The bar is as high as gtx.Constraints.Max.Y, and
// the caller puts it over the content at the viewport's right edge. The thumb shows while hovered is true,
// which is for the pointer anywhere over the viewport, and while it is dragged. There is no bar when all of
// the content is in view.
//
// The thumb is drawn where the pointer has it in this frame. So that the content is too, the caller records
// the bar, moves the viewport by ScrollDistance, draws the content and then adds the bar.
//
// A press beside the thumb brings the thumb's middle there, and it can be dragged on from there.
func Scroll(gtx layout.Context, th *Theme, sb *Scrollbar, hovered bool, start, end float32) layout.Dimensions {
	sb.distance = 0
	track := float32(gtx.Constraints.Max.Y)
	hidden := 1 - (end - start) // the part of the content that isn't in view
	if !gtx.Enabled() || hidden <= 0 || track <= 0 {
		sb.dragging = false
	}
	if hidden <= 0 || track <= 0 {
		return layout.Dimensions{}
	}
	thumb := max((1-hidden)*track, min(float32(gtx.Dp(leastThumb)), track))
	way := track - thumb // how far the thumb can go
	top := min(max(start/hidden, 0), 1) * way
	moved := false
	for {
		ev, ok := gtx.Event(pointer.Filter{Target: sb, Kinds: pointer.Press | pointer.Drag | pointer.Release | pointer.Cancel})
		if !ok {
			break
		}
		e, ok := ev.(pointer.Event)
		if !ok {
			continue
		}
		y := e.Position.Y
		switch e.Kind {
		case pointer.Press:
			// A finger on the bar scrolls the content, as anywhere else.
			if e.Source != pointer.Mouse || e.Buttons != pointer.ButtonPrimary {
				continue
			}
			sb.dragging, sb.hold = true, y-top
			if y < top || y >= top+thumb {
				sb.hold = thumb / 2
			}
		case pointer.Drag:
			if !sb.dragging {
				continue
			}
		default:
			sb.dragging = false
			continue
		}
		if t := min(max(y-sb.hold, 0), way); t != top {
			top, moved = t, true
		}
	}
	if moved {
		sb.distance = top/way*hidden - start
	}

	size := image.Pt(gtx.Dp(scrollbarWidth), gtx.Constraints.Max.Y)
	area := clip.Rect{Max: size}.Push(gtx.Ops)
	semantic.DescriptionOp(scrollbarName).Add(gtx.Ops)
	semantic.EnabledOp(gtx.Enabled()).Add(gtx.Ops)
	if gtx.Enabled() {
		event.Op(gtx.Ops, sb)
	}
	if hovered || sb.dragging {
		y := int(top + 0.5)
		Fill(gtx, image.Rect(0, y, size.X, min(y+int(thumb+0.5), size.Y)), gtx.Dp(scrollbarRadius), th.Scroll)
	}
	area.Pop()
	return layout.Dimensions{Size: size}
}

// scroller reads what scrolls an area up and down: the wheel, a finger, and the focus going to something
// that isn't in view.
type scroller struct {
	touch gesture.Scroll
	rest  float32 // of the wheel's way, less than a pixel
}

// update is how far the area is to be scrolled, in device pixels, when there are back of them above what is
// in view and ahead below it. It can be further than that. What the wheel has left is for the areas around
// this one.
func (s *scroller) update(gtx layout.Context, back, ahead int) int {
	// Where a step of the wheel is less than a pixel, it takes more steps to get to the end.
	unit := min(wheelPx(1, gtx.Metric.PxPerDp), 1)
	steps := func(px int) int {
		if unit <= 0 {
			return px
		}
		return int(float32(px)/unit) + 1
	}
	var room pointer.ScrollRange
	if back > 0 {
		room.Min = -steps(back)
	}
	if ahead > 0 {
		room.Max = steps(ahead)
	}
	dist := 0
	for {
		ev, ok := gtx.Event(pointer.Filter{Target: s, Kinds: pointer.Scroll, ScrollY: room})
		if !ok {
			break
		}
		e, ok := ev.(pointer.Event)
		if !ok || e.Kind != pointer.Scroll {
			continue
		}
		d := e.Scroll.Y
		if e.Source == pointer.Mouse { // else it is Gio's, for the focus, in pixels
			d = wheelPx(d, gtx.Metric.PxPerDp)
		}
		s.rest += d
		whole := int(s.rest)
		s.rest -= float32(whole)
		dist += whole
	}
	// Without a range the gesture doesn't read the wheel, only fingers.
	dist += s.touch.Update(gtx.Metric, gtx.Source, gtx.Now, gesture.Vertical, pointer.ScrollRange{}, pointer.ScrollRange{})
	if dist < -back || dist > ahead {
		s.rest = 0
		s.touch.Stop()
	}
	return dist
}

// add makes the current clip area the one that scrolls.
func (s *scroller) add(ops *op.Ops) {
	s.touch.Add(ops)
	event.Op(ops, s)
}

// wheelPx is how many device pixels a browser scrolls when Gio's scroll event says d.
func wheelPx(d, pxPerDp float32) float32 { return wheelPxOn(runtime.GOOS, d, pxPerDp) }

// wheelPxOn is wheelPx on one platform. package chart has the same numbers in scroll_*.go, for its zoom.
func wheelPxOn(goos string, d, pxPerDp float32) float32 {
	switch goos {
	case "darwin": // AppKit's points, which Chrome scrolls by, times the scale
		return d
	case "windows": // 120 for a notch at any scale, where Chrome scrolls 100 px
		return d * 100 / 120 * pxPerDp
	case "js": // the browser's own distance in CSS pixels, which Gio has multiplied by the scale
		return d
	}
	// Wayland's distance, with 100 for a notch, isn't scaled. A notch on X11 is 10.
	if d == 10 || d == -10 {
		d *= 10
	}
	return d * pxPerDp
}
