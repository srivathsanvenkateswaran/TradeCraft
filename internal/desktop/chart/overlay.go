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
		c.priceTag(gtx, f, f.ps.Y(last), scale.FormatPrice(last), tagCol, contrast(tagCol))
	}
	if f.hover >= 0 {
		c.priceTag(gtx, f, f.hoverY, scale.FormatPrice(f.ps.Price(f.hoverY)), c.Theme.CrosshairLabel, contrast(c.Theme.CrosshairLabel))
	}
	ac.Pop()

	if f.hover >= 0 {
		tc := clip.Rect(f.timeAxis()).Push(ops)
		c.timeTag(gtx, f)
		tc.Pop()
	}

	c.legend(gtx, f)
}

// priceTag is a filled label on the price axis centred on y (dp), as PriceAxisViewRenderer
// draws the last-value and crosshair labels: border, tick and paddings around the text, the
// outer corners rounded.
func (c *Chart) priceTag(gtx layout.Context, f *frame, y float64, s string, bg, fg color.NRGBA) {
	r := f.ratio
	call, sz := c.text(gtx, s, fontSize, fg, font.Normal)
	h := int(math.Round((fontSize + 2*tagPadY) * r))
	if h%2 != f.lineWidth()%2 {
		h++
	}
	top := int(math.Round(y*r)) - h/2
	ax := f.plot.Max.X
	w := int(math.Round((axisBorder+axisTick+2*axisPadInner)*r)) + sz.X
	rad := int(math.Round(2 * r))
	paint.FillShape(gtx.Ops, bg, clip.RRect{Rect: image.Rect(ax, top, ax+w, top+h), NE: rad, SE: rad}.Op(gtx.Ops))
	drawAt(gtx.Ops, call, image.Pt(ax+int(math.Round(textInset*r)), top+(h-sz.Y)/2))
}

// timeTag is the hovered bar's time on the time axis, kept within the plot's width.
func (c *Chart) timeTag(gtx layout.Context, f *frame) {
	call, sz := c.text(gtx, scale.CrosshairTime(c.disp.times[f.hover], c.data.Time), fontSize, contrast(c.Theme.CrosshairLabel), font.Normal)
	w := sz.X + 2*f.px(timePadX)
	x := f.px(f.view.X(float64(f.hover))) - w/2
	x = max(0, min(x, f.plot.Dx()-w))
	ay := f.plot.Max.Y
	top, bot := ay+f.lineWidth(), ay+f.px(axisBorder+axisTick+fontSize+2*timePadY)
	paint.FillShape(gtx.Ops, c.Theme.CrosshairLabel, clip.Rect{Min: image.Pt(x, top), Max: image.Pt(x+w, bot)}.Op())
	drawAt(gtx.Ops, call, image.Pt(x+f.px(timePadX), (top+bot)/2-sz.Y/2))
}
