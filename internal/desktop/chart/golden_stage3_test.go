//go:build golden

package chart

import (
	"image"
	"math"
	"testing"
	"time"

	"gioui.org/f32"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/unit"

	"tradecraft/internal/desktop/goldentest"
	"tradecraft/internal/desktop/theme"
	"tradecraft/internal/series"
)

// goldenCompare is a compare series made from the fixture's bars: a twentieth of their price with a slow wave
// of its own, at the same times, in the first colour of TradingView's loop (measurements 31.5).
func goldenCompare(bars []series.Candle, sc CompareScale) []CompareSeries {
	cb := make([]series.Candle, len(bars))
	for i, b := range bars {
		p := 0.05*b.Close + 120*math.Sin(float64(i)/60)
		cb[i] = series.Candle{Time: b.Time, Open: p - 2, High: p + 6, Low: p - 6, Close: p}
	}
	return []CompareSeries{{Symbol: "BINANCE:ETHUSDT", Bars: cb, Color: theme.Hex("#3179f5"), Scale: sc}}
}

// renderStage3 draws c posed for gc.Stage3.
func renderStage3(gc goldenCase) func(t *testing.T, c *Chart, size image.Point, scale float32) *image.RGBA {
	return func(t *testing.T, c *Chart, size image.Point, s float32) *image.RGBA {
		t.Helper()
		if gc.Stage3 == "small" {
			size = image.Pt(290, 170)
		}
		var ops op.Ops
		px := image.Pt(int(float32(size.X)*s), int(float32(size.Y)*s))
		lay := func() {
			ops.Reset()
			c.Layout(layout.Context{Ops: &ops, Constraints: layout.Exact(px), Metric: unit.Metric{PxPerDp: s, PxPerSp: s}, Now: time.Unix(0, 0)})
		}
		bars := c.Data().Bars
		switch gc.Stage3 {
		case "compare-percent":
			c.SetCompares(goldenCompare(bars, ComparePercent), 1)
		case "compare-price":
			c.SetCompares(goldenCompare(bars, ComparePrice), 1)
		case "compare-pane":
			c.SetCompares(goldenCompare(bars, ComparePane), 1)
		}
		lay()
		lay() // a left axis takes its width
		if !c.lastOK {
			t.Fatal("the chart has nothing to draw")
		}
		f := &c.last
		at := func(x float64) int { return f.view.IndexAt(x * f.plotW) }
		switch gc.Stage3 {
		case "synced-crosshair":
			i := at(0.6)
			c.ShowCrosshairAt(c.disp.bars[i].Time, c.disp.bars[i].Close, true)
		case "replay-pick":
			c.SetReplay(&Replay{End: c.disp.bars[at(0.75)].Time})
			lay()
			c.PickBarWith(BarPick{On: true, Line: true, DimRight: true})
			c.SetHover(f32.Pt(0.45*float32(f.plot.Dx()), 0.5*float32(f.plot.Dy())))
		case "compare-percent":
			for _, h := range c.leg.hits {
				if h.act == actRow && h.study == comparePrefix+"BINANCE:ETHUSDT" {
					c.leg.pos, c.leg.inside = f32.Pt(float32(h.r.Min.X+4), float32(h.r.Min.Y+h.r.Dy()/2)), true
				}
			}
			lay()
		}
		lay()
		return goldentest.Render(t, &ops, px)
	}
}
