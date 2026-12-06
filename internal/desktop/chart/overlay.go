// The tags are ported from TradingView Lightweight Charts, Apache-2.0,
// src/renderers/price-axis-view-renderer.ts, src/renderers/time-axis-view-renderer.ts and
// src/views/price-axis/crosshair-price-axis-view.ts.

package chart

import (
	"image"
	"image/color"
	"math"

	"gioui.org/font"
	"gioui.org/layout"
	"gioui.org/op/clip"
	"gioui.org/op/paint"

	"tradecraft/internal/desktop/chart/dash"
	"tradecraft/internal/desktop/chart/scale"
)

// drawOverlay draws what goes on top of the body in every frame: the crosshair with its labels,
// the last price's label and the legend.
func (c *Chart) drawOverlay(gtx layout.Context, f *frame) {
	ops := gtx.Ops
	lw := f.lineWidth()

	// The crosshair's vertical line is on the hovered bar, the horizontal one at the pointer.
	if f.hover >= 0 {
		pc := clip.Rect(f.plot).Push(ops)
		x := f.px(f.view.X(float64(f.hover))) - lw/2
		y := f.px(f.hoverY) - lw/2
		p := dash.LargeDashed(float64(lw))
		b := &c.batch
		b.dash = c.dashedH(b.dash[:0], 0, f.plot.Dx(), y, lw, p)
		b.dash = c.dashedV(b.dash, x, 0, f.plot.Dy(), lw, p)
		c.fillRects(ops, b.dash, c.Theme.Crosshair)
		pc.Pop()
	}

	// The tag shows the last visible bar's close in that bar's colour; overlays on the main
	// pane get no tag, as in the browser.
	ac := clip.Rect(f.priceAxis()).Push(ops)
	if f.tagIdx >= 0 {
		tagCol := c.barColor(f.tagIdx)
		last := c.disp.bars[f.tagIdx].Close
		c.priceTag(gtx, f, f.ps.Y(last), 0, f.ps.Conv.PriceLabel(last), tagCol, contrast(tagCol))
	}
	if f.hover >= 0 {
		c.priceTag(gtx, f, f.hoverY, crossPadY, f.ps.Conv.PriceLabel(f.ps.Price(f.hoverY)), c.Theme.CrosshairLabel, contrast(c.Theme.CrosshairLabel))
	}
	ac.Pop()

	if f.hover >= 0 {
		tc := clip.Rect(f.timeAxis()).Push(ops)
		c.timeTag(gtx, f)
		tc.Pop()
	}

	c.legend(gtx, f)
}

// priceTag is a filled label on the price axis centred on y (dp), as PriceAxisViewRenderer draws
// the last-value and crosshair labels, with pad dp more above and below the text than the former.
func (c *Chart) priceTag(gtx layout.Context, f *frame, y, pad float64, s string, bg, fg color.NRGBA) {
	w := c.metrics(gtx, zeros(s, '2'), font.Normal).width * axisFontPx(gtx) / f.ratio
	box := f.priceTagBox(y, pad, math.Ceil(w))
	rad := f.px(2)
	paint.FillShape(gtx.Ops, bg, clip.RRect{Rect: box, NE: rad, SE: rad}.Op(gtx.Ops))
	base := float64(box.Min.Y+box.Max.Y)/2 + c.inkMiddle(gtx, s, font.Normal)
	c.axisText(gtx, s, fg, font.Normal, box.Min.X+f.px(textInset), scale.Round(base))
}

// priceTagBox is the box of a priceTag with a text w dp wide: border, tick and paddings around it.
func (f *frame) priceTagBox(y, pad, w float64) image.Rectangle {
	h := f.px(fontSize + 2*(tagPadY+pad))
	if h%2 != f.lineWidth()%2 {
		h++
	}
	top := f.px(y) - h/2
	return image.Rect(f.plot.Max.X, top, f.plot.Max.X+f.px(axisBorder+axisTick+2*axisPadInner+w), top+h)
}

// timeTag is the hovered bar's time on the time axis, as TimeAxisViewRenderer draws it.
func (c *Chart) timeTag(gtx layout.Context, f *frame) {
	s := scale.CrosshairTime(c.disp.times[f.hover], c.data.Time)
	w := c.metrics(gtx, zeros(s, '1'), font.Normal).width * axisFontPx(gtx) / f.ratio
	x1, box := f.timeTagBox(f.view.X(float64(f.hover)), float64(scale.Round(w)))
	rad := f.px(2)
	paint.FillShape(gtx.Ops, c.Theme.CrosshairLabel, clip.RRect{Rect: box, SE: rad, SW: rad}.Op(gtx.Ops))
	// Centred by "Apr0" whatever the time is, so that the text doesn't move up and down.
	base := float64(timeTextY*f.ratio) + c.inkMiddle(gtx, "Apr0", font.Normal)
	c.axisText(gtx, s, contrast(c.Theme.CrosshairLabel), font.Normal, f.px(x1+timePadX), f.plot.Max.Y+scale.Round(base))
}

// timeTagBox is the box of the time tag at x dp with a text w dp wide, and its left edge in dp. The
// box is kept within the plot's width and covers the axis' border.
func (f *frame) timeTagBox(x, w float64) (x1 float64, box image.Rectangle) {
	w += 2 * timePadX
	left := func() float64 { return math.Floor(x-w/2) + 0.5 }
	x1 = left()
	if x1 < 0 {
		x -= x1
		x1 = left()
	} else if over := x1 + w - f.plotW; over > 0 {
		x -= over
		x1 = left()
	}
	ay := f.plot.Max.Y
	h := f.px(math.Ceil(axisBorder + axisTick + fontSize + 2*timePadY))
	return x1, image.Rect(f.px(x1), ay, f.px(x1+w), ay+h)
}
