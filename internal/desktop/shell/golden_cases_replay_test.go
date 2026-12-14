package shell

// The golden images of bar replay (golden_replay_test.go has their poses).
func init() {
	addGoldenScenes(
		"replay-picking", // the Replay button pressed, the pointer on the chart: the start line and what is right of it dimmed
		"replay-paused",  // a replay sixty bars back, paused: the toolbar under the chart, the header's button marked
		"replay-playing", // the same, playing: the toolbar's Pause
		"replay-grid",    // two by two in all-charts mode with a 1h update interval: the 4h charts' last bar forming
	)
}
