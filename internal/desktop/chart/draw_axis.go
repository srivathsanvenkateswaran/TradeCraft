package chart

import (
	"image"
	"image/color"
	"math"

	"gioui.org/layout"
	"gioui.org/op/clip"
	"gioui.org/op/paint"

	"tradecraft/internal/desktop/chart/scale"
	"tradecraft/internal/desktop/theme"
)

// A drawing's marks on the axes (measurements 25.3): the selected drawing's and the one in progress's
// prices and bars, as labels in the marks' colour with a band between the lowest and the highest, and the
// marks of other drawings that stay. The labels are drawn in every frame, in the axes, under the last price's
// and the crosshair's labels; the bands are drawn with the body, under the axes' own labels (P: TradingView's
// order wasn't measured, and its band looks to be under them).

// A selected drawing's price label runs from 1 dp inside the price axis to markRightGap before its right edge,
// and beside it, in the axis' last pillWidth dp, is a second piece as high, fully rounded, in the same colour
// (the widget's 1 to 74 and 75 to 78 of its 78 dp axis, measured 2026-12-09; section 30.10). A label that
// stays on a drawing that isn't selected has no pill.
const (
	markRightGap = 4
	pillWidth    = 3
)

// markBandColor is the band between a drawing's marks on an axis: rgba(41, 98, 255, 0.25), which is drawn
// through theme.ForLinearBlend to look as a browser blends it.
var markBandColor = theme.RGBA(41, 98, 255, 0.25)

// axisMarkKind is what a shape of the axis marks is.
type axisMarkKind uint8

const (
	markPriceLabel axisMarkKind = iota
	markTimeLabel
	markPriceBand
	markTimeBand
	markPricePill
)

// axisMarkRec is a shape of the axis marks the last frame drew, kept while drawLayer.recording is on, for
// tests.
type axisMarkRec struct {
	kind         axisMarkKind
	col, textCol color.NRGBA
	box          image.Rectangle // device px at the chart's origin
	text         string
}

// markAll is whether every mark of drawing i in the layer's list shows: the selected drawing's and the one
// in progress's. Of the others only those that stay show.
func (c *Chart) markAll(i int) bool {
	d := &c.draw
	dr := d.shown[i]
	return dr == &d.preview || dr.ID() != "" && dr.ID() == c.drawIn.selected
}

// hasMarks is whether the last build left a mark to draw.
func (c *Chart) hasMarks(onTime bool) bool {
	d := &c.draw
	if !d.ok {
		return false
	}
	for i := range min(len(d.shown), len(d.scenes)) {
		all := c.markAll(i)
		for _, m := range d.scenes[i].Marks {
			if m.OnTime == onTime && (all || m.Stay) {
				return true
			}
		}
	}
	return false
}

// drawPriceMarks draws the labels of the marks on the price axis, inside its clip. Their bands are under the
// axis' own labels (drawMarkBands).
func (c *Chart) drawPriceMarks(gtx layout.Context, f *frame) {
	if !c.hasMarks(false) {
		return
	}
	d := &c.draw
	n := min(len(d.shown), len(d.scenes))
	for i := range n {
		all := c.markAll(i)
		for _, m := range d.scenes[i].Marks {
			if m.OnTime || !(all || m.Stay) {
				continue
			}
			y := f.ps.Y(m.Price)
			if !(y >= 0 && y <= f.plotH) {
				continue
			}
			h := f.tagRows(0)
			top := f.px(y) - h/2
			box := image.Rect(f.plot.Max.X+f.px(axisBorder), top, f.size.X-f.px(markRightGap), top+h)
			rad := f.px(2)
			s := f.ps.Conv.PriceLabel(m.Price)
			c.paintMark(gtx, markPriceLabel, box, m.Color, clip.RRect{Rect: box, NE: rad, SE: rad}, s, contrast(m.Color))
			if all {
				pill := image.Rect(f.size.X-f.px(pillWidth), box.Min.Y, f.size.X, box.Max.Y)
				r := pill.Dx() / 2
				c.paintMark(gtx, markPricePill, pill, m.Color, clip.RRect{Rect: pill, NW: r, NE: r, SE: r, SW: r}, "", color.NRGBA{})
			}
			base := float64(box.Min.Y+box.Max.Y)/2 + c.inkMiddle(gtx, s, c.Theme.SmallWeight)
			c.axisValue(gtx, s, contrast(m.Color), c.Theme.SmallWeight, f.plot.Max.X+f.px(textInset), scale.Round(base))
		}
	}
}

// drawTimeMarks draws the labels of the marks on the time axis, inside its clip.
func (c *Chart) drawTimeMarks(gtx layout.Context, f *frame) {
	if !c.hasMarks(true) {
		return
	}
	sp, ok := c.space(f)
	if !ok {
		return
	}
	d := &c.draw
	n := min(len(d.shown), len(d.scenes))
	var shift int64
	if c.data != nil {
		shift = c.data.Shift
	}
	for i := range n {
		all := c.markAll(i)
		for _, m := range d.scenes[i].Marks {
			if !m.OnTime || !(all || m.Stay) {
				continue
			}
			x := sp.X(m.Time)
			if !(x >= 0 && x <= f.plotW) {
				continue
			}
			s := scale.CrosshairTime(int64(math.Round(m.Time))+shift, c.data.Time)
			w := c.axisTextWidth(gtx, f, zeros(s, '1'))
			x1, box := f.timeTagBox(x, float64(scale.Round(w)))
			rad := f.px(2)
			c.paintMark(gtx, markTimeLabel, box, m.Color, clip.RRect{Rect: box, SE: rad, SW: rad}, s, contrast(m.Color))
			base := float64(timeTextY*f.ratio) + c.inkMiddle(gtx, "Apr0", c.Theme.SmallWeight)
			c.axisText(gtx, s, contrast(m.Color), c.Theme.SmallWeight, f.px(x1+timePadX), f.bottom()+scale.Round(base))
		}
	}
}

// paintMark fills a label's rounded box, or a band's box when rr is zero.
func (c *Chart) paintMark(gtx layout.Context, kind axisMarkKind, box image.Rectangle, col color.NRGBA, rr clip.RRect, text string, textCol color.NRGBA) {
	if rr.Rect.Empty() {
		paint.FillShape(gtx.Ops, col, clip.Rect(box).Op())
	} else {
		paint.FillShape(gtx.Ops, col, rr.Op(gtx.Ops))
	}
	if c.draw.recording {
		c.draw.axisMarks = append(c.draw.axisMarks, axisMarkRec{kind, col, textCol, box, text})
	}
}

// drawMarkBands draws the bands between the selected drawing's (or the one in progress's) marks on each axis,
// before the axes' own labels: addBody calls it.
func (c *Chart) drawMarkBands(gtx layout.Context, f *frame) {
	band := theme.ForLinearBlend(markBandColor, c.Theme.Bg)
	if c.hasMarks(false) {
		d := &c.draw
		n := min(len(d.shown), len(d.scenes))
		for i := range n {
			if !c.markAll(i) {
				continue
			}
			lo, hi := math.Inf(1), math.Inf(-1)
			for _, m := range d.scenes[i].Marks {
				if !m.OnTime {
					y := f.ps.Y(m.Price)
					lo, hi = math.Min(lo, y), math.Max(hi, y)
				}
			}
			if !(lo < hi) {
				continue
			}
			top, bottom := max(0, f.px(lo)), min(f.plot.Max.Y, f.px(hi))
			if top < bottom {
				c.paintMark(gtx, markPriceBand, image.Rect(f.plot.Max.X, top, f.size.X, bottom), band, clip.RRect{}, "", color.NRGBA{})
			}
		}
	}
	if !c.hasMarks(true) {
		return
	}
	sp, ok := c.space(f)
	if !ok {
		return
	}
	d := &c.draw
	n := min(len(d.shown), len(d.scenes))
	for i := range n {
		if !c.markAll(i) {
			continue
		}
		lo, hi := math.Inf(1), math.Inf(-1)
		for _, m := range d.scenes[i].Marks {
			if m.OnTime {
				x := sp.X(m.Time)
				lo, hi = math.Min(lo, x), math.Max(hi, x)
			}
		}
		if !(lo < hi) {
			continue
		}
		left, right := max(0, f.px(lo)), min(f.plot.Max.X, f.px(hi))
		if left < right {
			c.paintMark(gtx, markTimeBand, image.Rect(left, f.bottom(), right, f.size.Y), band, clip.RRect{}, "", color.NRGBA{})
		}
	}
}
