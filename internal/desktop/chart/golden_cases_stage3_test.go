package chart

import "strings"

// Stage 3's golden images of one chart (PR 4), on candles in both themes at 1× and 2× (golden_stage3_test.go
// has their poses):
//
//   - synced-crosshair: a crosshair that another chart's pointer stands for, with its horizontal line;
//   - replay-pick: the bars cut for replay, and the picking line with the bars right of it dimmed;
//   - compare-percent: a compare on Same % scale, the pointer on its legend row;
//   - compare-price: a compare on a price scale of its own, on the left;
//   - compare-pane: a compare in a pane of its own;
//   - small: a chart of 290 × 170 dp, a sixteenth of a 1280 × 800 window, with an EMA and an RSI.
func init() {
	for _, scene := range []string{"synced-crosshair", "replay-pick", "compare-percent", "compare-price", "compare-pane", "small"} {
		for _, gc := range goldenCases(Candles) {
			gc.Name, gc.Stage3 = strings.Replace(gc.Name, Candles.ID(), scene, 1), scene
			if scene == "small" {
				gc.Engine = "ema-rsi"
			}
			addGoldenCases(gc)
		}
	}
}
