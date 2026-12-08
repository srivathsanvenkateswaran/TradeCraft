package shell

// The shell's lengths in dp, measured on tradingview.com at 1280 × 800. Each names its row of
// docs/superpowers/specs/tradingview-ui-measurements.md, section 13 "Layout", where the selector and the
// date are. TradingView's px are the shell's dp.
const (
	// headerHeight is "Header": .layout__area--top is 38 high, with no line under it.
	headerHeight = 38
	// headerGap is "Gap under the header": 4 of the page colour between the header and the chart.
	headerGap = 4
	// chartRadius is "Chart": the chart's top corners are rounded 4 against the page colour.
	chartRadius = 4

	// The rest is measured for the parts that later pull requests add, and not used yet.

	// leftToolbarWidth and leftGap are "Left drawing toolbar" and "Gap right of the toolbar" (stage 2).
	leftToolbarWidth = 52
	leftGap          = 4
	// rightGap, sidePanelWidth, railLine and railWidth are "Gap left of the right area", "Side panel"
	// (300 and the 1 the next row is part of), "Line between panel and rail" and "Widget rail" (PR 5).
	rightGap       = 4
	sidePanelWidth = 300
	railLine       = 1
	railWidth      = 45
	// bottomBarHeight is "Bottom bar": 38 and a 1 line of the page colour above them (PR 7).
	bottomBarHeight = 39
)
