//go:build golden

package chart

import (
	"image"
	"testing"
	"time"

	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/unit"

	"tradecraft/internal/desktop/goldentest"
	"tradecraft/internal/desktop/theme"
)

// renderLayers draws c posed for gc.Layers.
func renderLayers(gc goldenCase) func(t *testing.T, c *Chart, size image.Point, scale float32) *image.RGBA {
	return func(t *testing.T, c *Chart, size image.Point, s float32) *image.RGBA {
		t.Helper()
		var ops op.Ops
		px := image.Pt(int(float32(size.X)*s), int(float32(size.Y)*s))
		lay := func() {
			ops.Reset()
			c.Layout(layout.Context{Ops: &ops, Constraints: layout.Exact(px), Metric: unit.Metric{PxPerDp: s, PxPerSp: s}, Now: time.Unix(0, 0)})
		}
		lay()
		if !c.lastOK {
			t.Fatal("the chart has nothing to draw")
		}
		f := &c.last
		switch gc.Layers {
		case "price-lines":
			at := func(share float64) float64 { return snapPrice(f.ps.Price(share*f.plotH), f.minMove) }
			c.SetPriceLines("alerts", []PriceLine{{ID: "a1", Price: at(0.3), Color: theme.Hex("#ff9800"), Dash: []float32{4, 4},
				Label: "Alert", Close: true, Draggable: true}})
			c.SetPriceLines("orders", []PriceLine{{ID: "o1", Price: at(0.62), Color: theme.Hex("#2962ff"),
				Label: "Buy 1 @ limit", Tag: "", Close: true, Draggable: true}})
		case "trade-marks":
			c.SetTradeMarks("strategy:Cross", tradeMarks(c))
			i := visibleBar(c, 0.85)
			c.SetTradeMarks("executions", []TradeMark{{Time: c.data.Bars[i].Time, Price: c.data.Bars[i].Close, Up: true, Color: theme.Hex("#089981")}})
		case "session-shade":
			out := make([]bool, len(c.data.Bars))
			for _, span := range [][2]float64{{0.2, 0.35}, {0.6, 0.7}} {
				for i := visibleBar(c, span[0]); i <= visibleBar(c, span[1]); i++ {
					out[i] = true
				}
			}
			c.SetSessionShade(out)
		}
		lay()
		return goldentest.Render(t, &ops, px)
	}
}
