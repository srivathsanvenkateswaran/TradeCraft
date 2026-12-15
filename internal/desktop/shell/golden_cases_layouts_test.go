package shell

// The golden images of the named layouts: the Save button, the Manage layouts menu and its dialogs
// (golden_layouts_test.go has their poses).
func init() {
	addGoldenScenes(
		"layouts-unsaved",     // the header's right end: a layout called Daily with changes not saved
		"layouts-menu",        // the Manage layouts menu, with two layouts recently used
		"layouts-save-dialog", // the first save of an Unnamed layout, a name typed
		"layouts-rename",      // the rename dialog of Daily
		"layouts-load",        // the Load layout dialog with three layouts, the pointer on the second
		"layouts-globe-menu",  // the drawing column's globe and its menu, new drawings synced in layout
	)
}
