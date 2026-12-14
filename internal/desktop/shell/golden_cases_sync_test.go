package shell

// The golden images of sync in a layout (golden_sync_test.go has their poses).
func init() {
	addGoldenScenes(
		"sync-crosshair", // two by two, the pointer on the first chart: the others show its time, the third (same symbol) also its price
		"sync-tag-menu",  // the list of tags with a disc of each colour, under the status line's button, the first chart tagged
	)
}
