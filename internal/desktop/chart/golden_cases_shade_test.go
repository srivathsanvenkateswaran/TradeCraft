package chart

import "strings"

// Stage 4's golden image of the out-of-session shade (PR 12), on candles in both themes at 1× and 2×
// (golden_layers_test.go has its pose):
//
//   - session-shade: two stretches of bars outside the regular session with the shade behind them, from the
//     plot's top to its bottom under the grid, and the bars between them without.
func init() {
	for _, gc := range goldenCases(Candles) {
		gc.Name, gc.Layers = strings.Replace(gc.Name, Candles.ID(), "session-shade", 1), "session-shade"
		addGoldenCases(gc)
	}
}
