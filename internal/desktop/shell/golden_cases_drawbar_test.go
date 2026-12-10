package shell

// The golden images of the drawing column (golden_drawbar_test.go has their poses), with all seventeen tools,
// Measure and Zoom in.
func init() {
	addGoldenScenes(
		"drawbar",          // the window as it starts, the pointer rested on Trendline's button: its two-line tooltip
		"drawbar-armed",    // Trendline armed, the pointer on the Trend group's strip and its tooltip
		"drawbar-trend",    // the Trend tools flyout, the pointer on Horizontal line, its tooltip right of the flyout
		"drawbar-forecast", // the Forecasting and measurement tools flyout
		"drawbar-cursors",  // Dot picked, the Cursors flyout open again
		"drawbar-toggles",  // Magnet on in the strong mode, Keep drawing, Lock and Hide on
		"drawbar-remove",   // the Remove menu with its counts, the switch on
		"drawbar-zoomed",   // after a zoom from Zoom in's button: Zoom out under it, the pointer rested on it
	)
}
