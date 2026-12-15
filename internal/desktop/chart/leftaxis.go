package chart

import (
	"image"
	"math"

	"gioui.org/f32"
	"gioui.org/font"
	"gioui.org/layout"
	"gioui.org/op/clip"
	"gioui.org/op/paint"

	"tradecraft/internal/desktop/chart/scale"
	"tradecraft/internal/desktop/kept"
)

// The left axis is the price scale of the compares on New price scale (compare.go). With it the rest of the
// chart, the plot, the price axis on the right and the time axis under them, is laid out right of it, as
// TradingView shrinks the plot for a scale on the left, and the corner under the left axis stays empty. All
// the chart keeps is in that inner area's coordinates; what the chart is told or tells in its local device
// pixels (SetHover, IndexAt, PlotRect, the drawings' and the legend's rectangles, DrawingEvent) is moved by
// the left axis' width at the methods that take or give it. Without the left axis nothing moves.

// innerContext sets gtx to the area right of the left axis, as wide as the last layout found it, and
// returns it.
func (c *Chart) innerContext(gtx *layout.Context) layout.Context {
	c.leftPx = 0
	if c.leftW > 0 && c.hasLeftScale() {
		c.leftPx = scale.Round(float64(c.leftW) * float64(gtx.Metric.PxPerDp))
		if c.leftPx >= gtx.Constraints.Max.X {
			c.leftPx = 0
		}
	}
	if c.leftPx > 0 {
		sz := gtx.Constraints.Max
		sz.X -= c.leftPx
		gtx.Constraints = layout.Exact(sz)
	}
	return *gtx
}

// settleLeft sets the left axis' width for the frame just computed, and says whether it changed: then the
// frame is computed again in the new inner area. As the price axis, it widens at once and narrows only by more
// than axisShrink, so that it doesn't jitter. It stays while a compare is on the left scale, also when the view has
// none of its values, so that the plot doesn't jump in the middle of a pan.
func (c *Chart) settleLeft(gtx layout.Context, ok bool) bool {
	need := 0
	switch {
	case !c.hasLeftScale():
	case ok && c.last.left != (scale.PriceScale{}):
		need = c.leftAxisWidth(gtx, &c.last)
	case c.leftW > 0:
		return false // no value in view: the axis is empty
	case ok:
		need = c.axisW // and was from the start: as wide as the price axis
	}
	if need == c.leftW || need > 0 && need < c.leftW && need >= c.leftW-axisShrink {
		return false
	}
	c.leftW = need
	return true
}

// leftAxisWidth is the left axis' width in dp for f: its widest first or last tick label or tag, with the room
// the price axis has beside them, made even.
func (c *Chart) leftAxisWidth(gtx layout.Context, f *frame) int {
	labels := c.leftTags(f, nil)
	if n := len(f.leftTicks); n > 0 {
		labels = append(labels, axisTag{label: f.leftTicks[0].Label}, axisTag{label: f.leftTicks[n-1].Label})
	}
	w := 0.0
	for _, t := range labels {
		w = math.Max(w, c.tagTextWidth(gtx, f, t.label))
	}
	if w == 0 {
		return 0
	}
	res := int(textInset + math.Ceil(w) + tagPadRight + labelOffset)
	return res + res%2
}

// leftTags is a tag for the last value in view of each compare on the left scale, in its colour.
func (c *Chart) leftTags(f *frame, dst []axisTag) []axisTag {
	dst = dst[:0]
	for k := range c.compares {
		if c.drawnCompare(k) && c.compares[k].Scale == ComparePrice {
			dst = c.compareTag(f, k, f.plotH, &f.left, nil, dst)
		}
	}
	return dst
}

// drawLeftAxis draws the left axis left of the inner area at gtx's origin: the left scale's tick labels and the
// compares' tags, right-aligned at the plot's left edge as the price axis' are left-aligned at its right edge.
func (c *Chart) drawLeftAxis(gtx layout.Context, f *frame, ok bool) {
	b := &c.batch
	b.leftLabels = b.leftLabels[:0]
	if !ok || f.left == (scale.PriceScale{}) {
		return
	}
	ops := gtx.Ops
	edge := c.leftPx
	defer clip.Rect(image.Rect(0, 0, edge, f.plot.Max.Y)).Push(ops).Pop()
	right := edge - f.px(textInset)
	for _, t := range f.leftTicks {
		if !f.left.LabelShows(t.Y) {
			continue
		}
		w := c.Theme.SmallWeight
		if t.Bold {
			w = font.Bold
		}
		y := float64(t.Y*f.ratio) + c.inkMiddle(gtx, t.Label, w)
		c.axisText(gtx, t.Label, c.Theme.Text, w, right-c.measure(gtx, t.Label, w).X, scale.Round(y))
		b.leftLabels = append(b.leftLabels, t.Label)
	}
	tags := c.leftTags(f, nil)
	for _, t := range tags {
		tw := math.Ceil(c.tagTextWidth(gtx, f, t.label))
		h := f.tagRows(0)
		top := f.px(t.y) - h/2
		box := image.Rect(edge-f.px(textInset+tw+tagPadRight), top, edge-f.px(axisBorder), top+h)
		rad := f.px(2)
		bg := c.Theme.onBg(t.col)
		paint.FillShape(ops, bg, kept.RRect(clip.RRect{Rect: box, NW: rad, SW: rad}))
		base := float64(box.Min.Y+box.Max.Y)/2 + c.inkMiddle(gtx, t.label, c.Theme.SmallWeight)
		c.axisValue(gtx, t.label, contrast(bg), c.Theme.SmallWeight, right-scale.Round(tw*f.ratio), scale.Round(base))
		b.leftLabels = append(b.leftLabels, t.label)
	}
}

// outPt and outRect move a point or a rectangle of the inner area into the chart's local device pixels, and
// inPt the other way.
func (c *Chart) outPt(p f32.Point) f32.Point { return p.Add(f32.Pt(float32(c.leftPx), 0)) }

func (c *Chart) inPt(p f32.Point) f32.Point { return p.Sub(f32.Pt(float32(c.leftPx), 0)) }

func (c *Chart) outRect(r image.Rectangle) image.Rectangle {
	if c.leftPx == 0 || r == (image.Rectangle{}) {
		return r
	}
	return r.Add(image.Pt(c.leftPx, 0))
}
