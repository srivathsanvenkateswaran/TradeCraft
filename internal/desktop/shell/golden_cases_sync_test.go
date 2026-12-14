package shell

// The golden images of sync in a layout (golden_sync_test.go has their poses).
func init() {
	addGoldenScenes(
		"sync-crosshair", // two by two, the pointer on the second chart: the others show its time, the same symbol also its price
		"sync-tag-menu",  // the list of tags under the status line's button, the first chart tagged
	)
}
