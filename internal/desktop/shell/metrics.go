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

	// rightGap, sidePanelWidth, railLine and railWidth are "Gap left of the right area", "Side panel"
	// (300 and the 1 the next row is part of), "Line between panel and rail" and "Widget rail".
	rightGap       = 4
	sidePanelWidth = 300
	railLine       = 1
	railWidth      = 45

	// The rest of the right-hand side is section 6.3, "Right panel".

	// sidePanelMin is the least the panel is dragged to, and sideChartMin what it leaves the chart.
	sidePanelMin = 200
	sideChartMin = 296
	// sideHideAt: dragged to this width or less, the panel hides.
	sideHideAt = 50
	// railMinWindow is the narrowest window that shows the rail and the panel: one of 600 has neither.
	railMinWindow = 601
	// The strip that resizes the panel is sideStrip wide, of which sideStripOut are left of the panel, in
	// the gap.
	sideStrip    = 5
	sideStripOut = 3
	// The rail's button is railButton square, railPad under the rail's top. What is filled while the
	// panel is open or the pointer is over it is railFill square with corners of railFillRadius. The
	// icon is drawn at railIcon.
	railButton     = 44
	railPad        = 2
	railFill       = 38
	railFillRadius = 8
	railIcon       = 28
	// The tab that hides the panel is hiderWidth × hiderHeight with corners of hiderRadius. It starts
	// hiderOut left of the panel and ends hiderBottom over the panel's bottom.
	hiderWidth  = 9
	hiderHeight = 27
	hiderRadius = 3
	hiderOut    = 3
	hiderBottom = 58

	// bottomBarHeight is "Bottom bar": 38 and a 1 line of the page colour above them. bottombar.go has
	// what is in the bar.
	bottomBarHeight = 39

	// leftToolbarWidth and leftGap are "Left drawing toolbar" and "Gap right of the toolbar": the drawing
	// column and the page colour between it and the chart. Its top right corner is rounded toolbarRadius.
	leftToolbarWidth = 52
	leftGap          = 4
	toolbarRadius    = 4

	// The column's groups are section 24.1's. A button is 38 high (kit.ToolButton). The first group has
	// barPad above and below its buttons; each later one starts with a line barLine high and barLineWidth
	// wide at barLineX, barPad above its first button, and ends barPad under its last.
	barButton    = 38
	barPad       = 6
	barLine      = 1
	barLineX     = 8
	barLineWidth = 36
)
