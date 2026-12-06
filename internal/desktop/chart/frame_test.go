package chart

import (
	"image"
	"math"
	"testing"

	"gioui.org/font"
	"gioui.org/io/input"
	"gioui.org/layout"
	"gioui.org/op"

	"tradecraft/internal/desktop/chart/scale"
)

func xrpChart() *Chart {
	c := New(shaper, Dark)
	bars := testBars(1000)
	for i := range bars {
		b := &bars[i]
		b.Open, b.High, b.Low, b.Close = 0.91337+b.Open/1e4, 0.91337+b.High/1e4, 0.91337+b.Low/1e4, 0.91337+b.Close/1e4
	}
	c.SetSeries(&Data{Symbol: "BINANCE:XRPUSDT", Tf: "1h", Provider: "Binance", Bars: bars})
	return c
}

// The price axis is as wide as the labels it draws, so the last price tag ("0.92337", wider
// than the old estimate from the last high) is not clipped.
func TestPriceAxisFitsItsLabels(t *testing.T) {
	c := xrpChart()
	var r input.Router
	var ops op.Ops
	layoutFrame(c, &r, &ops)
	f, ok := c.compute(c.gtx())
	if !ok {
		t.Fatal("no frame")
	}
	widest := 0.0
	texts := []string{scale.FormatPrice(c.data.Bars[f.tagIdx].Close)}
	for _, tk := range f.ticks {
		texts = append(texts, scale.FormatPrice(tk.Price))
	}
	for _, s := range texts {
		widest = math.Max(widest, float64(c.measure(c.gtx(), s, font.Normal).X)/f.ratio)
	}
	if need := textInset + widest + axisPadInner; f.axisW < need {
		t.Fatalf("axis %v dp wide, its widest label needs %v", f.axisW, need)
	}
	// It doesn't shrink for a slightly narrower label: no jitter.
	w := c.axisW
	c.axisW = w + axisShrink - 1
	f, _ = c.compute(c.gtx())
	if c.axisW != w+axisShrink-1 {
		t.Fatalf("axis shrank from %d to %d", w+axisShrink-1, c.axisW)
	}
}

// The paddings for the 11 px font, as PriceAxisRendererOptionsProvider works them out.
func TestPriceAxisPaddings(t *testing.T) {
	if got, want := float64(axisPadInner), 55.0/12; math.Abs(got-want) > 1e-9 {
		t.Errorf("paddingInner %v, want %v", got, want)
	}
	if got, want := float64(tagPadY), 27.5/12; math.Abs(got-want) > 1e-9 {
		t.Errorf("paddingTop %v, want %v", got, want)
	}
}

// The time axis is 28 dp high, as in the browser: TimeAxisWidget.optimalHeight is 27 and
// suggestTimeScaleHeight makes it even. The plot has the rest, rounded up to a device pixel.
func TestTimeAxisHeight(t *testing.T) {
	for _, tc := range []struct {
		ratio float32
		want  int // device px
	}{{1, 28}, {1.1, 30}, {1.25, 35}, {1.5, 42}, {1.75, 49}, {2, 56}, {3, 84}} {
		c := testChart()
		gtx := testContext()
		gtx.Metric.PxPerDp, gtx.Metric.PxPerSp = tc.ratio, tc.ratio
		gtx.Constraints = layout.Exact(image.Pt(int(1000*tc.ratio), int(600*tc.ratio)))
		var r input.Router
		var ops op.Ops
		layoutIn(c, &r, &ops, gtx)
		if got := c.last.timeAxis().Dy(); got != tc.want || c.last.plot.Dy() != c.last.size.Y-tc.want {
			t.Errorf("%v×: the time axis is %d px high and the plot %d of %d, want %d", tc.ratio, got, c.last.plot.Dy(), c.last.size.Y, tc.want)
		}
	}
}

// What Chrome's measureText gives for Inter at 11 px. It is the canvas' middle and ink that the axis
// labels are placed by.
func TestTextMetricsMatchTheBrowser(t *testing.T) {
	c := testChart()
	for _, tc := range []struct {
		s                              string
		w                              font.Weight
		width, ascent, descent, middle float64 // dp
	}{
		{"54,000.00", font.Normal, 53.458, 8.110, 1.928, 3.3125},
		{"15:00", font.Normal, 28.048, 8.110, 0.107, 3.3125},
		{"Dec", font.Bold, 20.969, 8.003, 0.118, 3.3125},
	} {
		m := c.metrics(c.gtx(), tc.s, tc.w)
		for _, v := range []struct {
			name      string
			got, want float64
		}{{"width", m.width, tc.width}, {"ascent", m.ascent, tc.ascent}, {"descent", m.descent, tc.descent}, {"middle", m.middle, tc.middle}} {
			if got := v.got * fontSize; math.Abs(got-v.want) > 0.05 {
				t.Errorf("%q: %s %.3f, Chrome's is %.3f", tc.s, v.name, got, v.want)
			}
		}
	}
}

// The boxes behind the last price, the crosshair's price and its time, in device pixels. The rows are
// from screenshots of the browser UI, with a plot of 920 × 572 dp.
func TestTagBoxesMatchTheBrowser(t *testing.T) {
	// The pointer was at 229 dp. The browser turns that into a price and back, and ends up just below
	// it, which matters at 1.5×: there it is half a pixel.
	const lastY, hoverY = 405.888, 229 - 1e-9
	for _, tc := range []struct {
		ratio             float64
		last, cross, time [2]int // rows
	}{
		{1, [2]int{398, 415}, [2]int{220, 239}, [2]int{572, 595}},
		{1.25, [2]int{498, 517}, [2]int{274, 299}, [2]int{715, 744}},
		{1.5, [2]int{598, 621}, [2]int{329, 358}, [2]int{858, 893}},
		{2, [2]int{796, 828}, [2]int{438, 478}, [2]int{1144, 1190}},
	} {
		f := &frame{ratio: tc.ratio, plotW: 920, plotH: 572}
		f.plot = image.Rect(0, 0, f.px(920), f.px(572))
		last, cross := f.priceTagBox(lastY, 0, 54), f.priceTagBox(hoverY, crossPadY, 54)
		if got := [2]int{last.Min.Y, last.Max.Y}; got != tc.last {
			t.Errorf("%v×: the last price is in rows %v, want %v", tc.ratio, got, tc.last)
		}
		if got := [2]int{cross.Min.Y, cross.Max.Y}; got != tc.cross {
			t.Errorf("%v×: the crosshair's price is in rows %v, want %v", tc.ratio, got, tc.cross)
		}
		if want := f.px(1 + 5 + 2*55.0/12 + 54); last.Min.X != f.plot.Max.X || last.Dx() != want {
			t.Errorf("%v×: the last price is in columns %d to %d, want %d from %d on", tc.ratio, last.Min.X, last.Max.X, want, f.plot.Max.X)
		}
		x1, box := f.timeTagBox(551.5, 98)
		if got := [2]int{box.Min.Y, box.Max.Y}; got != tc.time {
			t.Errorf("%v×: the time is in rows %v, want %v", tc.ratio, got, tc.time)
		}
		if want := 494.5; x1 != want || box.Min.X != f.px(want) || box.Max.X != f.px(want+98+16.5) {
			t.Errorf("%v×: the time is in columns %d to %d, from %v dp", tc.ratio, box.Min.X, box.Max.X, x1)
		}
		// At the edges it stays within the plot, give or take the half dp it is drawn on.
		if x1, _ := f.timeTagBox(3, 98); x1 != 0.5 {
			t.Errorf("%v×: at the left edge the time starts at %v dp", tc.ratio, x1)
		}
		if x1, _ := f.timeTagBox(918, 98); x1 != 805.5 {
			t.Errorf("%v×: at the right edge the time starts at %v dp", tc.ratio, x1)
		}
	}
}

// The price tag shows the last visible bar; the price line stays on the last bar.
func TestTagFollowsTheLastVisibleBar(t *testing.T) {
	c := testChart()
	var r input.Router
	var ops op.Ops
	layoutFrame(c, &r, &ops)
	c.view.Pan(300) // older bars
	f, _ := c.compute(c.gtx())
	if f.tagIdx != f.hi || f.hi >= f.last {
		t.Fatalf("tag on bar %d, visible up to %d, last %d", f.tagIdx, f.hi, f.last)
	}
}

// Bars at the end without a price are passed over: the price line is on the last bar that has one,
// and the price tag on the last such bar that isn't right of the plot.
func TestLastPriceSkipsBarsWithoutOne(t *testing.T) {
	for _, typ := range []Type{Candles, Line, Baseline, Columns} {
		c, frame := typeChart(typ, fixtureBars(t, 400))
		for i := 395; i < 400; i++ {
			c.data.Bars[i].Close = nan
		}
		c.dataVer++
		frame()
		f := &c.last
		if f.hi != 399 || f.tagIdx != 394 || f.lineIdx != 394 {
			t.Fatalf("%s: tag on bar %d and price line on %d, visible up to %d", typ.ID(), f.tagIdx, f.lineIdx, f.hi)
		}
		y := priceY(f, c.data.Bars[394].Close) - f.lineWidth()/2
		if len(c.batch.dash) == 0 || c.batch.dash[0].y0 != y {
			t.Errorf("%s: dashes %v, want them in row %d", typ.ID(), c.batch.dash, y)
		}
		if want := scale.MinMove(scale.Precision(c.data.Bars[394].Close)); f.minMove != want {
			t.Errorf("%s: prices move by %v, want %v", typ.ID(), f.minMove, want)
		}

		c.Pan(300) // the last price is right of the plot
		frame()
		if f.hi >= 394 || f.tagIdx != f.hi || f.lineIdx != 394 {
			t.Errorf("%s: scrolled back, tag on bar %d and price line on %d, visible up to %d", typ.ID(), f.tagIdx, f.lineIdx, f.hi)
		}
	}
}

// Without any price there is neither a price line nor a tag. The chart is still drawn when an
// overlay has values.
func TestNoLastPriceWithoutAPrice(t *testing.T) {
	c, frame := typeChart(Line, fixtureBars(t, 400))
	for i := range c.data.Bars {
		c.data.Bars[i].Close = nan
	}
	c.SetLines([]Overlay{{Label: "EMA", Width: 1, Values: constant(400, 40000)}})
	frame()
	if f := &c.last; !c.lastOK || f.tagIdx != -1 || f.lineIdx != -1 || len(c.batch.dash) != 0 {
		t.Errorf("drawn %v, tag on bar %d, price line on %d with %d dashes", c.lastOK, f.tagIdx, f.lineIdx, len(c.batch.dash))
	}
	if f := &c.last; f.minMove != scale.MinMove(scale.Precision(1)) {
		t.Errorf("prices move by %v", f.minMove)
	}
}

// The price scale fits the strict visible range; the extra bar drawn past each edge doesn't
// stretch it.
func TestAutoscaleUsesTheStrictRange(t *testing.T) {
	c := testChart()
	var r input.Router
	var ops op.Ops
	layoutFrame(c, &r, &ops)
	c.view.Pan(300)
	f, _ := c.compute(c.gtx())
	if f.dlo != f.lo-1 || f.dhi != f.hi+1 {
		t.Fatalf("drawn %d..%d, visible %d..%d", f.dlo, f.dhi, f.lo, f.hi)
	}
	c.data.Bars[f.hi+1].High = 1e6
	c.data.Bars[f.lo-1].Low = -1e6
	g, _ := c.compute(c.gtx())
	if g.ps.Max != f.ps.Max || g.ps.Min != f.ps.Min {
		t.Fatalf("bars outside the visible range changed the scale: %v..%v -> %v..%v", f.ps.Min, f.ps.Max, g.ps.Min, g.ps.Max)
	}
}

func TestFlatAndSingleBarDataDraw(t *testing.T) {
	for _, n := range []int{1, 2, 300} {
		c := New(shaper, Dark)
		bars := testBars(n)
		for i := range bars {
			bars[i].Open, bars[i].High, bars[i].Low, bars[i].Close = 0.91337, 0.91337, 0.91337, 0.91337
		}
		ema := make([]float64, n)
		for i := range ema {
			ema[i] = math.Nextafter(0.91337, 1) // an EMA a few ulps off the flat price
		}
		c.SetSeries(&Data{Symbol: "X:Y", Tf: "1h", Bars: bars, Lines: []Overlay{{Label: "EMA", Values: ema, Width: 1}}})
		var r input.Router
		var ops op.Ops
		done := make(chan struct{})
		go func() { layoutFrame(c, &r, &ops); close(done) }()
		<-done
		f, ok := c.compute(c.gtx())
		if !ok || len(f.ticks) == 0 {
			t.Fatalf("%d flat bars: frame %v, ticks %v", n, ok, f.ticks)
		}
	}
}

// The time axis' border ends at the price axis' border and doesn't go on below the price axis:
// TimeAxisWidget draws it across its own width, and the stub beside it only a square in its corner.
func TestAxisBordersMeetInACorner(t *testing.T) {
	for _, ratio := range []float64{1, 1.5, 2, 3} {
		f := frame{ratio: ratio, size: image.Pt(int(1000*ratio), int(600*ratio))}
		f.plot = image.Rect(0, 0, int(924*ratio), int(572*ratio))
		lw := f.lineWidth()
		price, time := f.axisBorders()
		if want := image.Rect(f.plot.Max.X, 0, f.plot.Max.X+lw, f.plot.Max.Y); price != want {
			t.Errorf("%g×: the price axis' border is %v, want %v", ratio, price, want)
		}
		if want := image.Rect(0, f.plot.Max.Y, f.plot.Max.X+lw, f.plot.Max.Y+lw); time != want {
			t.Errorf("%g×: the time axis' border is %v, want %v", ratio, time, want)
		}
	}
}
