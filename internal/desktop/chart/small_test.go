package chart

import (
	"image"
	"math"
	"testing"

	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/unit"
)

// smallMouse is the test chart in w × h dp at 2×, with an EMA on the price pane and an RSI pane, laid out.
func smallMouse(t *testing.T, w, h int) *mouse {
	t.Helper()
	c := testChart()
	c.SetStudies([]Study{emaStudy(2000), rsiStudy(2000, 1)})
	m := &mouse{c: c, gtx: layout.Context{Constraints: layout.Exact(image.Pt(2*w, 2*h)), Metric: unit.Metric{PxPerDp: 2, PxPerSp: 2}}}
	m.frame()
	m.frame()
	return m
}

// legendRects is where the legend's title and rows were drawn in the last frame.
func legendRects(c *Chart) []image.Rectangle {
	var rs []image.Rectangle
	for _, h := range c.leg.hits {
		if h.act == actRow || h.act == ActTitle || h.act == ActCollapse {
			rs = append(rs, h.r)
		}
	}
	return rs
}

// lastPriceBox is the last price's label in f, as lastPrice puts it.
func lastPriceBox(c *Chart, f *frame) image.Rectangle {
	close := c.disp.bars[f.tagIdx].Close
	w := math.Ceil(c.tagTextWidth(c.gtx(), f, f.ps.Conv.PriceLabel(close)))
	return f.priceTagBox(f.intoPlot(f.ps.Y(close), 0), 0, w)
}

// In a sixteenth of the window at 1280 × 800, and smaller, nothing the chart must show overlaps.
func TestASixteenthHasNoOverlap(t *testing.T) {
	for _, size := range [][2]int{{290, 170}, {200, 120}} {
		m := smallMouse(t, size[0], size[1])
		c := m.c
		f := &c.last
		if !c.lastOK {
			t.Fatalf("%v: nothing drawn, status %v", size, c.Status())
		}
		price, timeAxis := f.priceAxis(), f.timeAxis()
		last := lastPriceBox(c, f)
		check := func(what string, a, b image.Rectangle) {
			t.Helper()
			if a.Overlaps(b) {
				t.Errorf("%v: %s overlap: %v and %v", size, what, a, b)
			}
		}
		for _, r := range legendRects(c) {
			check("the legend and the price axis", r, price)
			check("the legend and the time axis", r, timeAxis)
			check("the legend and the last price", r, last)
			in := r.In(f.plot)
			for _, p := range f.panes {
				in = in || r.In(p.rect)
			}
			if !in {
				t.Errorf("%v: a legend row %v is outside the panes", size, r)
			}
		}
		check("the last price and the time axis", last, timeAxis)
		// A label moved into the pane can reach a pixel under it, as at any size (intoPlot goes by tagHalf).
		if !last.In(image.Rect(price.Min.X, 0, f.size.X, f.plot.Max.Y+1)) {
			t.Errorf("%v: the last price %v is outside the price axis %v", size, last, price)
		}
		// The scale buttons, with the pointer on the price axis.
		m.hover(float32(price.Min.X+price.Dx()/2), float32(price.Max.Y-10))
		for _, h := range c.modes.hits {
			check("a scale button and the time axis", h.r, timeAxis)
			for _, r := range legendRects(c) {
				check("a scale button and the legend", h.r, r)
			}
		}
	}
}

// When the legend's rows don't fit in the price pane they fold behind the collapse button, and the first
// line stays.
func TestTheLegendFoldsInASmallChart(t *testing.T) {
	m := smallMouse(t, 290, 120)
	c := m.c
	folded := false
	for _, h := range c.leg.hits {
		if h.act == ActCollapse {
			folded = true
		}
		if h.act == actRow && h.study == "e1" {
			t.Error("the EMA's row is drawn in a chart too low for it")
		}
	}
	if !folded || c.leg.folded != 2 {
		t.Errorf("no collapse button over %d folded rows", c.leg.folded)
	}
	if c.LegendCollapsed {
		t.Error("the fold set LegendCollapsed, which is the user's")
	}
	// In a large chart they show.
	m = smallMouse(t, 800, 500)
	shown := false
	for _, h := range m.c.leg.hits {
		shown = shown || h.act == actRow && h.study == "e1"
	}
	if !shown {
		t.Error("the EMA's row is folded in a large chart")
	}
}

func TestAChartOfZeroSizeDrawsNothing(t *testing.T) {
	for _, sz := range []image.Point{{}, {1, 1}, {0, 400}, {400, 0}} {
		c := testChart()
		c.SetStudies([]Study{rsiStudy(2000, 1)})
		c.SetCompares([]CompareSeries{{Symbol: "NASDAQ:MSFT", Bars: cmpBars(2000), Scale: ComparePrice}}, 1)
		var ops op.Ops
		gtx := layout.Context{Ops: &ops, Constraints: layout.Exact(sz), Metric: unit.Metric{PxPerDp: 2, PxPerSp: 2}}
		c.Layout(gtx)
		c.Layout(gtx)
		if c.lastOK || c.Status() != TooSmall {
			t.Errorf("%v: drawn %v, status %v", sz, c.lastOK, c.Status())
		}
		if len(c.leg.hits) > 0 || c.leftPx != 0 {
			t.Errorf("%v: %d legend targets, left axis %d px", sz, len(c.leg.hits), c.leftPx)
		}
	}
}
