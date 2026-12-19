// The labels are ported from TradingView Lightweight Charts, Apache-2.0,
// src/renderers/price-axis-view-renderer.ts, src/renderers/time-axis-view-renderer.ts and
// src/views/price-axis/crosshair-price-axis-view.ts, and the crosshair's marker from
// src/renderers/marks-renderer.ts.

package chart

import (
	"image"
	"image/color"
	"math"

	"gioui.org/f32"
	"gioui.org/layout"
	"gioui.org/op/clip"
	"gioui.org/op/paint"

	"tradecraft/internal/desktop/chart/scale"
	"tradecraft/internal/desktop/kept"
)

// The crosshair's marker in dp, Lightweight Charts' defaults.
const (
	crossMarkerRadius = 4.0
	crossMarkerBorder = 2.0
)

// drawOverlay draws what goes on top of the body in every frame: the app's price lines, the crosshair with its
// labels, the labels with the last price and the volume, the price axis' buttons and the legend.
func (c *Chart) drawOverlay(gtx layout.Context, f *frame) {
	ops := gtx.Ops

	// The crosshair's vertical line is on the bar under it in every pane, the horizontal one at the pointer.
	// The pointer's mode says which of them are drawn, and their labels go with them (cursor.go).
	horizontal, vertical := c.pointerMode.cursor.crosshairParts()
	// The app's price lines are over the series and under the crosshair (pricelines.go).
	c.drawPriceLines(gtx, f)
	c.drawTimeEvents(gtx, f) // the events' marks over the time scale (timeevents.go)
	c.drawPickLine(gtx, f)
	picking := c.pick.line
	if picking { // the start line is the pointer's mark then (replaycut.go)
		horizontal, vertical = false, false
	}
	if f.hover >= 0 {
		b := &c.batch
		// On an alert's line the pointer shows that line's label, and the crosshair's own line across would
		// run through it: tradingview.com shows the alert's dashes alone there (measurements 50.9).
		b.dash = c.crosshairLines(b.dash[:0], f, horizontal && !c.alertLineHovered(), vertical)
		c.fillDashes(ops, b.dash, c.Theme.Crosshair)
		pc := clip.Rect(f.plot).Push(ops)
		if pt, r, ok := c.crosshairMarker(f); ok && vertical {
			dot := func(r float32, col color.NRGBA) {
				var p clip.Path
				p.Begin(ops)
				circle(&p, pt, r)
				paint.FillShape(ops, col, clip.Outline{Path: p.End()}.Op())
			}
			dot(r+float32(crossMarkerBorder*f.ratio), c.Theme.Bg)
			dot(r, c.barColor(f, f.hover))
		}
		pc.Pop()
	}
	c.drawSynced(gtx, f)

	if horizontal {
		c.paneCrosshairTag(gtx, f)
	}
	c.prepareMarkLabels(gtx, f)
	// The drawings' marks are on the part of the axis of the pane each drawing is in (drawpanes.go).
	mc := clip.Rect(image.Rect(f.plot.Max.X, 0, f.size.X, f.bottom())).Push(ops)
	c.addPriceMarks(gtx)
	mc.Pop()
	ac := clip.Rect(f.priceAxis()).Push(ops)
	c.lastPrice(gtx, f)
	c.priceLineTags(gtx, f, 0)
	if f.hover >= 0 && f.hoverPane == 0 && horizontal {
		c.priceTag(gtx, f, f.hoverY, crossPadY, f.ps.Conv.PriceLabel(f.ps.Price(f.hoverY)), "", c.Theme.CrosshairLabel)
	}
	ac.Pop()
	c.drawPriceLineTags(gtx, f)

	c.batch.pickTag = ""
	showPick := picking && f.hover >= 0 && c.hovering && c.inPlot(c.hover)
	if marks := c.hasMarks(true); f.hover >= 0 && vertical || marks || showPick {
		tc := clip.Rect(f.timeAxis()).Push(ops)
		if marks {
			c.addTimeMarks(gtx)
		}
		if f.hover >= 0 && vertical {
			c.timeTag(gtx, f)
		}
		if showPick {
			c.pickTimeTag(gtx, f)
		}
		tc.Pop()
	}

	c.placeSeparators(gtx, f)
	c.placePlus(f)
	c.drawPlus(gtx, f)
	c.placeNav(gtx, f)
	c.drawNav(gtx, f)
	c.drawScaleButtons(gtx, f)
	c.legend(gtx, f)
	c.drawPointer(gtx, f)
	c.placeHold(gtx)
	c.drawHold(gtx, f)
}

// crosshairMarker is the dot that the crosshair puts on the hovered bar's close, for the types that are
// a line: its middle and its radius without the border, in device pixels. There is none on a bar
// without a price. As the markers of the line it is centred on a whole pixel column but not on a row.
func (c *Chart) crosshairMarker(f *frame) (pt f32.Point, r float32, ok bool) {
	switch c.disp.typ {
	case Line, LineMarkers, StepLine, Area, Baseline, Kagi:
	default:
		return pt, 0, false
	}
	if f.hover < 0 || f.cross > f.hover || f.hoverPane != 0 || !finite(c.disp.bars[f.hover].Close) {
		return pt, 0, false
	}
	odd := float64(f.lineWidth()%2) / 2
	x, y := float64(f.px(f.view.X(float64(f.hover))))+odd, f.ps.Y(c.disp.bars[f.hover].Close)*f.ratio
	return f32.Pt(float32(x), float32(y)), float32(crossMarkerRadius*f.ratio + odd), true
}

// priceTag is a filled label on the price axis centred on y (dp), as PriceAxisViewRenderer draws
// the last-value and crosshair labels, with pad dp more above and below the text than the former.
// With a countdown it has a second row, countdownRow lower, and it is the first that is centred on y.
func (c *Chart) priceTag(gtx layout.Context, f *frame, y, pad float64, s, countdown string, bg color.NRGBA) {
	w := c.tagTextWidth(gtx, f, s)
	size := countdownSize(countdown)
	if countdown != "" {
		w = max(w, c.axisTextWidth(gtx, f, size))
	}
	row := f.priceTagBox(y, pad, math.Ceil(w))
	box := row
	if countdown != "" {
		box.Max.Y += f.px(countdownRow)
	}
	rad := f.px(2)
	paint.FillShape(gtx.Ops, bg, kept.RRect(clip.RRect{Rect: box, NE: rad, SE: rad}))
	// The text is placed by the middle of size's ink.
	put := func(s, size string, col color.NRGBA, row image.Rectangle) {
		base := float64(row.Min.Y+row.Max.Y)/2 + c.inkMiddle(gtx, size, c.Theme.SmallWeight)
		c.axisValue(gtx, s, col, c.Theme.SmallWeight, f.plot.Max.X+f.px(textInset), scale.Round(base))
	}
	put(s, s, contrast(bg), row)
	if countdown != "" {
		put(countdown, size, countdownColor(bg), row.Add(image.Pt(0, f.px(countdownRow))))
	}
}

// priceTagBox is the box of a priceTag with a text w dp wide, with the paddings around it.
func (f *frame) priceTagBox(y, pad, w float64) image.Rectangle {
	h := f.tagRows(pad)
	top := f.px(y) - h/2
	return image.Rect(f.plot.Max.X+f.px(axisBorder), top, f.plot.Max.X+f.px(textInset+w+tagPadRight), top+h)
}

// tagRows is how many device pixel rows a row of a priceTag has.
func (f *frame) tagRows(pad float64) int {
	h := f.px(fontSize + 2*(tagPadY+pad))
	if h%2 != f.lineWidth()%2 {
		h++
	}
	return h
}

// timeTag is the time of the bar under the crosshair on the time axis, as TimeAxisViewRenderer draws it.
func (c *Chart) timeTag(gtx layout.Context, f *frame) {
	s := scale.CrosshairTime(c.timeAt(f.cross), c.data.Time)
	w := c.axisTextWidth(gtx, f, zeros(s, '1'))
	x1, box := f.timeTagBox(f.view.X(float64(f.cross)), float64(scale.Round(w)))
	rad := f.px(2)
	paint.FillShape(gtx.Ops, c.Theme.CrosshairLabel, kept.RRect(clip.RRect{Rect: box, SE: rad, SW: rad}))
	// Centred by "Apr0" whatever the time is, so that the text doesn't move up and down.
	base := float64(timeTextY*f.ratio) + c.inkMiddle(gtx, "Apr0", c.Theme.SmallWeight)
	c.axisText(gtx, s, contrast(c.Theme.CrosshairLabel), c.Theme.SmallWeight, f.px(x1+timePadX), f.bottom()+scale.Round(base))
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
	ay := f.bottom()
	h := f.px(math.Ceil(axisBorder + timeTick + fontSize + 2*timePadY))
	return x1, image.Rect(f.px(x1), ay, f.px(x1+w), ay+h)
}
