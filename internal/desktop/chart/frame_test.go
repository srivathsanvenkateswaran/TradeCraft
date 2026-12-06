package chart

import (
	"math"
	"testing"

	"gioui.org/font"
	"gioui.org/io/input"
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
