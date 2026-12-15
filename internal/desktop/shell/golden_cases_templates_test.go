package shell

// The golden images of the templates (PR 9; golden_templates_test.go has their poses): the chevron's menu and
// its dialog, the rows that put indicators on the entire layout, the drawing dialog's and the chart Settings'
// Template selects, and an indicator's Style tab with a line's width and style.
func init() {
	addGoldenScenes(
		"templates-menu",         // the Indicators chevron's menu with two templates, the pointer on the first
		"templates-save-dialog",  // Save indicator template…: a name typed and the interval remembered
		"templates-save-taken",   // the same with a name that a template has: the note and Replace
		"templates-more-menu",    // an indicator row's More menu with Add this indicator to the entire layout
		"templates-chart-menu",   // the chart's menu with Apply these indicators to the entire layout
		"templates-draw-select",  // a Trendline's dialog with its Template select open
		"templates-set-select",   // the Settings dialog's Template select open, with Apply to all
		"templates-style-width",  // an RSI's Style tab with a line of 3 dp, dashed
		"templates-style-dotted", // its colour popup with the width and the style
	)
}
