package shell

// The golden images of the grids of charts and the Layout setup menu (golden_grid_test.go has their poses).
func init() {
	addGoldenScenes(
		"grid-menu",      // the Layout setup menu on a layout of two columns, the pointer on the 2-2 grid
		"grid-2h",        // two columns, the second active
		"grid-4",         // two by two, the first active
		"grid-16c4",      // four by four, the sixth active
		"grid-maximized", // two by two with the second chart maximized by ⌥↵
	)
}
