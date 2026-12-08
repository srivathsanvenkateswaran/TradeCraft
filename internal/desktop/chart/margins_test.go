package chart

import (
	"math"
	"testing"

	"gioui.org/io/input"
	"gioui.org/op"
)

// The prices in view leave tradingview.com's margins free: a tenth of the plot's height above the highest
// and 8% under the lowest, as its Settings › Canvas › Margins has them at the start.
func TestDefaultMargins(t *testing.T) {
	c := testChart()
	c.ShowVolume = false
	f := computed(t, c)
	lo, hi := math.Inf(1), math.Inf(-1)
	for i := f.lo; i <= f.hi; i++ {
		l, h := c.disp.span(i)
		lo, hi = math.Min(lo, l), math.Max(hi, h)
	}
	// The scale maps its range onto the pane less the margins, less one pixel, as the library does.
	if got, want := f.ps.Y(hi), 0.10*f.plotH; math.Abs(got-want) > 1e-6 {
		t.Errorf("the highest price is at y %.3f, want %.3f: 10%% of %v", got, want, f.plotH)
	}
	if got, want := f.ps.Y(lo), f.plotH-0.08*f.plotH-1; math.Abs(got-want) > 1e-6 {
		t.Errorf("the lowest price is at y %.3f, want %.3f: 8%% over the bottom of %v", got, want, f.plotH)
	}
	if c.Margins != DefaultMargins || DefaultMargins != (Margins{Top: 0.10, Bottom: 0.08}) {
		t.Errorf("a new chart has the margins %+v, the default is %+v; want 10%% and 8%%", c.Margins, DefaultMargins)
	}
}

// Other margins move the prices at the next layout, with the pointer still or not, and a range dragged by
// hand keeps them too.
func TestSetMargins(t *testing.T) {
	c := testChart()
	c.ShowVolume = false
	var r input.Router
	var ops op.Ops
	layoutFrame(c, &r, &ops)
	first := computed(t, c)
	builds := c.BodyBuilds()
	c.Margins = Margins{Top: 0.30, Bottom: 0}
	layoutFrame(c, &r, &ops)
	f := computed(t, c)
	if c.BodyBuilds() == builds {
		t.Error("the chart wasn't drawn again for other margins")
	}
	lo, hi := math.Inf(1), math.Inf(-1)
	for i := f.lo; i <= f.hi; i++ {
		l, h := c.disp.span(i)
		lo, hi = math.Min(lo, l), math.Max(hi, h)
	}
	if got, want := f.ps.Y(hi), 0.30*f.plotH; math.Abs(got-want) > 1e-6 {
		t.Errorf("with 30%% above, the highest price is at y %.3f, want %.3f", got, want)
	}
	if got, want := f.ps.Y(lo), f.plotH-1; math.Abs(got-want) > 1e-6 {
		t.Errorf("with nothing under, the lowest price is at y %.3f, want %.3f", got, want)
	}
	if f.ps.Range() != first.ps.Range() {
		t.Errorf("the range of prices changed with the margins: %v, was %v", f.ps.Range(), first.ps.Range())
	}

	// With auto off the range that is kept is shown in the same margins.
	c.SetAutoScale(false)
	f = computed(t, c)
	if f.ps.MarginTop != 0.30 || f.ps.MarginBot != 0 {
		t.Errorf("the manual scale has the margins %v and %v, want 0.3 and 0", f.ps.MarginTop, f.ps.MarginBot)
	}
}

// Each kind of grid line can be left out.
func TestGridLinesCanBeHidden(t *testing.T) {
	lines := func(c *Chart) (horizontal, vertical int) {
		t.Helper()
		var r input.Router
		var ops op.Ops
		layoutFrame(c, &r, &ops)
		w, h := c.last.plot.Dx(), c.last.plot.Dy()
		for _, g := range c.batch.grid {
			switch {
			case g.x1-g.x0 == w:
				horizontal++
			case g.y1-g.y0 == h:
				vertical++
			}
		}
		return horizontal, vertical
	}
	c := testChart()
	h, v := lines(c)
	if h == 0 || v == 0 {
		t.Fatalf("a chart has %d horizontal and %d vertical grid lines", h, v)
	}
	c.NoVertGrid = true
	if h2, v2 := lines(c); h2 != h || v2 != 0 {
		t.Errorf("without vertical lines: %d horizontal and %d vertical, want %d and 0", h2, v2, h)
	}
	c.NoVertGrid, c.NoHorzGrid = false, true
	if h2, v2 := lines(c); h2 != 0 || v2 != v {
		t.Errorf("without horizontal lines: %d horizontal and %d vertical, want 0 and %d", h2, v2, v)
	}
	c.NoVertGrid = true
	if h2, v2 := lines(c); h2 != 0 || v2 != 0 {
		t.Errorf("without either: %d horizontal and %d vertical", h2, v2)
	}
}

// Both margins at their most, 50% each, are taken as tradingview.com takes them: the prices are one line
// in the plot's middle, and the chart still draws.
func TestBothMarginsAtTheirMost(t *testing.T) {
	c := testChart()
	c.ShowVolume = false
	c.Margins = Margins{Top: 0.5, Bottom: 0.5}
	if got := c.margins(); got != (Margins{Top: 0.5, Bottom: 0.5}) {
		t.Fatalf("the margins in use are %+v, want 50%% and 50%%", got)
	}
	var r input.Router
	var ops op.Ops
	layoutFrame(c, &r, &ops)
	f := computed(t, c)
	lo, hi := math.Inf(1), math.Inf(-1)
	for i := f.lo; i <= f.hi; i++ {
		l, h := c.disp.span(i)
		lo, hi = math.Min(lo, l), math.Max(hi, h)
	}
	yl, yh := f.ps.Y(lo), f.ps.Y(hi)
	if math.IsNaN(yl) || math.IsNaN(yh) || math.Abs(yl-yh) > 1 || math.Abs(yl-f.plotH/2) > 2 {
		t.Errorf("the lowest price is at y %v and the highest at %v, want both in the middle of %v", yl, yh, f.plotH)
	}
	if len(f.ticks) > 50 {
		t.Errorf("%d price labels", len(f.ticks))
	}
	// The scale can still be dragged without the range becoming something that is no number.
	c.SetAutoScale(false)
	layoutFrame(c, &r, &ops)
	if s := c.stretched(f.ps.Range(), 2); math.IsNaN(s.Min) || math.IsNaN(s.Max) {
		t.Errorf("a stretched range is %+v", s)
	}
}
