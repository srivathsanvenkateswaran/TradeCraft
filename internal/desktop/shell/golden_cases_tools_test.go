package shell

// The golden images of the chart tools (golden_tools_test.go has their poses).
func init() {
	addGoldenScenes(
		"objecttree", // the object tree: a series, two studies, the volume and three drawings; one hidden, one locked, one selected with the pointer on it
		"datawindow", // the data window at the crosshair's bar: the date, the series' prices, the volume and the studies' values
		"editor",     // the indicator editor in the overlay panel, a file open with a line marked by a save's error
	)
}
