package chart

import (
	"strings"

	"tradecraft/internal/desktop/theme"
)

// Stage 4's golden images of the chart's layers (PR 7), on candles in both themes at 1× and 2×:
//
//   - price-lines: an alert's dashed line with its label and × and an order's solid line, each with its tag;
//   - trade-marks: a strategy's long and short trades with their dotted lines, and an execution.
//
// Each scene has its pose here, so a later pull request adds a scene with a file like this one and nothing else.
func init() {
	poses := map[string]func(c *Chart){
		"price-lines": func(c *Chart) {
			f := &c.last
			at := func(share float64) float64 { return snapPrice(f.ps.Price(share*f.plotH), f.minMove) }
			c.SetPriceLines("alerts", []PriceLine{{ID: "a1", Price: at(0.3), Color: theme.Hex("#ff9800"), Dash: []float32{4, 4},
				Label: "Alert", Close: true, Draggable: true}})
			c.SetPriceLines("orders", []PriceLine{{ID: "o1", Price: at(0.62), Color: theme.Hex("#2962ff"),
				Label: "Buy 1 @ limit", Tag: "", Close: true, Draggable: true}})
		},
		"trade-marks": func(c *Chart) {
			c.SetTradeMarks("strategy:Cross", tradeMarks(c))
			i := visibleBar(c, 0.85)
			c.SetTradeMarks("executions", []TradeMark{{Time: c.data.Bars[i].Time, Price: c.data.Bars[i].Close, Up: true, Color: theme.Hex("#089981")}})
		},
	}
	for _, scene := range []string{"price-lines", "trade-marks"} {
		for _, gc := range goldenCases(Candles) {
			gc.Name, gc.Layers, gc.Pose = strings.Replace(gc.Name, Candles.ID(), scene, 1), scene, poses[scene]
			addGoldenCases(gc)
		}
	}
}
