package chart

import (
	"image"

	"gioui.org/f32"
	"gioui.org/io/pointer"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/op/paint"

	"tradecraft/internal/desktop/drawings"
	"tradecraft/internal/desktop/icons"
)

// The pointer's modes, the drawing column's Cursors (measurements 24.8). TradingView draws the Dot, the two
// line cursors and the Eraser with images of its own; here the Dot and the Eraser hide the system's pointer
// and are drawn at it, and the line cursors keep the system's crosshair.

// Cursor is a mode of the pointer.
type Cursor uint8

const (
	CursorCross  Cursor = iota // the system's crosshair, both lines
	CursorDot                  // a dot at the pointer, both lines
	CursorArrow                // the system's arrow, no lines
	CursorHLine                // the horizontal line only
	CursorVLine                // the vertical line only
	CursorEraser               // a press on a drawing removes it (Task D23); both lines
)

// The drawn pointers, in dp (P): TradingView's are images.
const (
	cursorDotRadius = 3
	cursorEraser    = 28
	// The Eraser's tip, in its icon's box: the pointer is there.
	cursorEraserTipX, cursorEraserTipY = 9.5, 20.5
)

// The Eraser's reach (measurements 30.2, a pointer over a Trendline): a body within half its line's width
// and 3 dp, a handle within 8 dp of its middle.
const (
	eraseBodyReach   = 3.0
	eraseHandleReach = 8.0
)

// pointerMode is the chart's state of the pointer's mode.
type pointerMode struct {
	cursor Cursor
	drawn  image.Rectangle // where the last frame drew the Dot or the Eraser, empty for neither
}

// SetCursor sets the pointer's mode.
func (c *Chart) SetCursor(k Cursor) { c.pointerMode.cursor = k }

// Cursor is the pointer's mode.
func (c *Chart) Cursor() Cursor { return c.pointerMode.cursor }

// crosshairParts is which of the crosshair's lines the mode draws, and so which of its labels: the time's
// with the vertical line and the price's with the horizontal one (P).
func (k Cursor) crosshairParts() (horizontal, vertical bool) {
	switch k {
	case CursorArrow:
		return false, false
	case CursorHLine:
		return true, false
	case CursorVLine:
		return false, true
	}
	return true, true
}

// modeCursor is the pointer's shape over a pane: a drawing's under the pointer and the crosshair while a tool
// is armed, as drawCursor has them, and else the mode's.
func (c *Chart) modeCursor(pricePane bool) pointer.Cursor {
	in := &c.drawIn
	if c.pointerMode.cursor == CursorEraser && in.tool == "" {
		return pointer.CursorNone
	}
	if pricePane && (in.tool != "" || in.hoverID != "") {
		return c.drawCursor()
	}
	switch c.pointerMode.cursor {
	case CursorDot:
		return pointer.CursorNone
	case CursorArrow:
		return pointer.CursorDefault
	}
	return pointer.CursorCrosshair
}

// drawPointer draws the Dot or the Eraser at the pointer while it is over a pane and no tool is armed.
func (c *Chart) drawPointer(gtx layout.Context, f *frame) {
	c.pointerMode.drawn = image.Rectangle{}
	if f.hover < 0 || !c.hovering || c.drawIn.tool != "" {
		return
	}
	switch c.pointerMode.cursor {
	case CursorDot:
		r := float32(cursorDotRadius * f.ratio)
		var p clip.Path
		p.Begin(gtx.Ops)
		circle(&p, c.hover, r)
		paint.FillShape(gtx.Ops, c.Theme.Crosshair, clip.Outline{Path: p.End()}.Op())
		c.pointerMode.drawn = image.Rectangle{Min: c.hover.Sub(f32.Pt(r, r)).Round(), Max: c.hover.Add(f32.Pt(r, r)).Round()}
	case CursorEraser:
		at := c.hover.Sub(f32.Pt(cursorEraserTipX, cursorEraserTipY).Mul(float32(f.ratio))).Round()
		t := op.Offset(at).Push(gtx.Ops)
		size := icons.Eraser.Draw(gtx, cursorEraser, c.Theme.Text).Size
		t.Pop()
		c.pointerMode.drawn = image.Rectangle{Min: at, Max: at.Add(size)}
	}
}

// erasePress is a press of the Eraser at pos: on a drawing that isn't locked it reports DrawErased and the
// chart doesn't pan; elsewhere, and on a locked drawing, it pans (spec 1.2; (P) until measured on drawings).
func (c *Chart) erasePress(pos f32.Point) bool {
	i, ok := c.eraserHit(pos)
	if !ok {
		return false
	}
	dr := c.draw.shown[i]
	if c.locked(dr) {
		return false
	}
	c.emit(DrawingEvent{Act: DrawErased, ID: dr.ID()})
	return true
}

// eraserHit is the drawing the Eraser is on at pos, top first: one of its handles within 8 dp, or a body line
// within half its width and 3 dp, or inside a body fill or label (30.2).
func (c *Chart) eraserHit(pos f32.Point) (int, bool) {
	d := &c.draw
	if !c.inPricePlot(pos) || !d.ok || c.drawIn.mode.HideAll {
		return 0, false
	}
	at := c.dp(pos)
	n := min(len(d.shown), len(d.scenes), len(d.handles))
	for k := n - 1; k >= 0; k-- {
		if d.shown[k] == &d.preview || d.shown[k].ID() == "" {
			continue
		}
		width := 0.0
		for _, l := range d.scenes[k].Lines {
			if l.Body {
				width = max(width, l.Width)
			}
		}
		if drawings.HitHandle(d.handles[k], at, eraseHandleReach) >= 0 || drawings.Hit(&d.scenes[k], at, width/2+eraseBodyReach) {
			return k, true
		}
	}
	return 0, false
}

// Toggles is what SetDrawMode set last.
func (c *Chart) Toggles() DrawMode { return c.drawIn.mode }
