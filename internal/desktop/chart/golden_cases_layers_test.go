package chart

import "strings"

// Stage 4's golden images of the chart's layers (PR 7), on candles in both themes at 1× and 2×
// (golden_layers_test.go has their poses):
//
//   - price-lines: an alert's dashed line with its label and × and an order's solid line, each with its tag;
//   - trade-marks: a strategy's long and short trades with their dotted lines, and an execution.
func init() {
	for _, scene := range []string{"price-lines", "trade-marks"} {
		for _, gc := range goldenCases(Candles) {
			gc.Name, gc.Layers = strings.Replace(gc.Name, Candles.ID(), scene, 1), scene
			addGoldenCases(gc)
		}
	}
}
