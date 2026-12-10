package chart

import "strings"

// The golden images of the chart's own controls (PR 10), on candles in both themes at 1× and 2×
// (golden_controls_test.go has their poses):
//
//   - plus-button: the crosshair on the price pane, with the plus button at its right edge;
//   - nav-buttons: the navigation buttons shown, the pointer on Zoom in, after a zoom so that Reset shows;
//   - hold-tip: the values tooltip of a bar held;
//   - panes-resized: an RSI pane dragged to the price pane's height, the pointer on the line between them.
func init() {
	for _, scene := range []string{"plus-button", "nav-buttons", "hold-tip", "panes-resized"} {
		for _, gc := range goldenCases(Candles) {
			gc.Name, gc.Controls = strings.Replace(gc.Name, Candles.ID(), scene, 1), scene
			if scene == "panes-resized" {
				gc.Engine = "ema-rsi" // an RSI pane under the price pane
			}
			addGoldenCases(gc)
		}
	}
}
