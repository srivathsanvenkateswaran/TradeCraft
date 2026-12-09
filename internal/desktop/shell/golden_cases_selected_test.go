package shell

// The golden images of the selected drawing's toolbar, its popups, its dialog and its menu
// (golden_selected_test.go has their poses). Each has one Trendline over the last bars, selected.
func init() {
	addGoldenScenes(
		"draw-toolbar",              // the toolbar, the pointer on Line tool width with its tooltip
		"draw-toolbar-colour",       // the colour popup, opacity at 50%, one own colour
		"draw-toolbar-width",        // the width menu
		"draw-toolbar-style",        // the style menu
		"draw-toolbar-locked",       // the drawing locked: Unlock pressed, no handles
		"draw-settings-style",       // the dialog's Style tab
		"draw-settings-text",        // its Text tab
		"draw-settings-coordinates", // its Coordinates tab
		"draw-menu",                 // the right-click menu, the pointer on Remove
	)
}
