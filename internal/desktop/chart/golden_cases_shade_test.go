package chart

import "strings"

// Stage 4's golden image of the out-of-session shade (PR 12), on candles in both themes at 1× and 2×:
//
//   - session-shade: a stretch of pre-market bars and one of post-market bars with their shades behind them, from the
//     plot's top to its bottom under the grid, and the bars between them without.
func init() {
	pose := func(c *Chart) {
		out := make([]SessionPart, len(c.data.Bars))
		for k, span := range [][2]float64{{0.2, 0.35}, {0.6, 0.7}} {
			for i := visibleBar(c, span[0]); i <= visibleBar(c, span[1]); i++ {
				out[i] = []SessionPart{PreMarket, PostMarket}[k]
			}
		}
		c.SetSessionShade(out)
	}
	for _, gc := range goldenCases(Candles) {
		gc.Name, gc.Layers, gc.Pose = strings.Replace(gc.Name, Candles.ID(), "session-shade", 1), "session-shade", pose
		addGoldenCases(gc)
	}
}
