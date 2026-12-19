// Package chart is a native candlestick chart drawn with Gio that looks and behaves like the
// browser UI's Lightweight Charts setup (web/js/chart.js): candles, volume, overlay lines,
// both axes, grid, crosshair and legend, with pan and cursor-anchored zoom.
//
// The geometry lives in the scale subpackage, which has no Gio imports. This package turns it
// into ops: frame.go computes one frame's scales, body.go draws the part of the chart that is
// kept from frame to frame, overlay.go what goes on top of it in each frame, and input.go handles
// the pointer and the keys. All coordinates the chart receives or keeps are local to the chart's own
// area.
package chart

import (
	"cmp"
	"image"
	"image/color"
	"math"
	"runtime"
	"slices"
	"time"

	"gioui.org/f32"
	"gioui.org/io/key"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
	"gioui.org/text"

	"tradecraft/internal/desktop/chart/scale"
	"tradecraft/internal/desktop/drawings"
	"tradecraft/internal/series"
	"tradecraft/internal/state"
)

// Overlay is a line (an indicator output) on the main pane, with one value per display bar
// (see DisplayBars), NaN where empty. One with another number of values isn't shown. Like the
// browser's overlays (lastValueVisible: pane > 0) it gets no axis tag. The chart draws it as a Study
// with one LineSeries.
type Overlay struct {
	Label  string
	Color  color.NRGBA
	Width  float32 // in dp
	Values []float64
}

// Data is what the chart shows. Once the chart has it, it and its slices are the chart's, and only the
// chart's methods may change them: the chart draws from what it has recorded and doesn't notice other
// changes.
type Data struct {
	Symbol, Tf, Provider string
	Bars                 []series.Candle // in the order of their times, which are all different
	// Lines are drawn as studies, one for each. SetStudies replaces them, and leaves none.
	Lines []Overlay
	// Late is how many seconds past the end of Tf the bars may have prices from (series.Chart.Late).
	Late int64
	// Shift is added to bar times for the time axis (scale.Shift): the local UTC offset for
	// intraday charts, as web/js/chart.js does, zero for D and up.
	Shift int64
	// Time is the time axis' timeVisible and secondsVisible.
	Time scale.TimeFormat
}

// Chart is the chart widget. The zero value is not usable; call New.
type Chart struct {
	Theme Theme
	// BatchPaths draws each colour's candles and volume bars as one path, and each line. Gio then rasterises
	// the path into a stencil texture as big as its bounds (the whole plot), which costs GPU
	// memory while the chart moves. When false, each rectangle is its own pixel-aligned
	// clip.Rect, which Gio draws without a stencil pass. That is the default on the desktop, as it takes
	// less memory and less time to lay out (docs/desktop-perf.md), though more to submit. In a page paths
	// are: every rectangle there is nine calls from Go to WebGL, 2 µs (docs/web-perf.md).
	BatchPaths bool
	// ShowVolume shows the volume histogram, for the types that have volume.
	ShowVolume bool
	// Margins is how much of the plot stays free above and under the prices. New sets DefaultMargins.
	Margins Margins
	// NoVertGrid and NoHorzGrid leave out the grid's vertical lines, at the time axis' labels, and its
	// horizontal ones, at the prices'.
	NoVertGrid, NoHorzGrid bool
	// LegendNoChange leaves the change from the bar before out of the legend's line of prices, for a series
	// whose bars aren't prices, such as a strategy's equity: the value alone, as TradingView's report has it.
	LegendNoChange bool
	// LegendVolume ends the legend's line of prices with the bar's volume, "Vol 6.97 K", as
	// tradingview.com's Settings › Status line › Volume does. The volume's bars and its own legend row
	// don't depend on it.
	LegendVolume bool
	// VolumeHidden keeps the volume's legend row while ShowVolume is off, greyed and with Show, as
	// TradingView keeps a hidden volume's. Without it a volume that isn't shown has no row: it was removed.
	VolumeHidden bool
	// Shortcuts is whether the chart reads ⌥L, ⌥P, ⌥I and ⌥R itself, and does itself what a click on the
	// price pane's A or L asks for. New sets it; the shell clears it, calls the methods below for the
	// chart that is active and takes the clicks from ScaleEvents.
	Shortcuts bool
	// PlusButton shows the crosshair's plus button at the price pane's right edge (plusbutton.go). The app sets
	// it from the price scale's menu's tick.
	PlusButton bool
	// NavButtons shows the navigation buttons at the foot of the panes while the pointer is near them
	// (navbuttons.go). The app sets it.
	NavButtons bool
	// HoldTip shows the bar's values in a box while a press is held still on a pane (holdtip.go). The app sets it
	// from the Cursors flyout's switch.
	HoldTip bool
	// Loading draws TradingView's three loading dots after the legend while the app loads new bars, and
	// asks for the frames that make them pulse. The app sets it; the chart draws what it has meanwhile.
	Loading bool
	// Wake, when set, has Heikin Ashi, Renko, line break, range bars, Kagi and point & figure rebuilt on
	// a goroutine after AppendBar, UpdateLastBar and ReplaceSeries, which on those types make every
	// display bar again from all raw bars (decision 17, Ruling 1b-V). The raw bars change at once; the
	// next Layout starts one rebuild from them, however many updates came before it, and the goroutine
	// calls Wake when it is done, from its own goroutine; the Layout after that shows the result, and
	// the old display stays on screen meanwhile. Nil rebuilds them at once. Set it before the first
	// update and leave it; Close ends what is under way.
	Wake func()

	// SymbolLabels puts a compare's symbol name before its value on its price scale's label, as the Settings
	// dialog's "Symbol labels" does (state's Look.SymbolLabels).
	SymbolLabels bool

	// Notes are the data provider's notes, drawn under the legend's rows.
	Notes []string
	// LegendCollapsed hides the legend's rows on the price pane below the prices: the volume and the
	// indicators there. The app sets it when LegendEvents reports ActCollapse. Without an indicator on
	// the price pane there is no button to show them again, and nothing is hidden.
	LegendCollapsed bool
	// StudyMore gives an indicator's legend row the More button, as a compare's has, which reports ActMore
	// with the study's ID. The app sets it where it has a menu for it.
	StudyMore bool
	// SyncIcon shows the sync icon after the status line's prices (ActSync), and SyncTag says whether the chart
	// has a sync tag, which the icon then shows as a disc of SyncTagColor in its place. The app sets them while
	// the window has several charts (H5).
	SyncIcon, SyncTag bool
	SyncTagColor      color.NRGBA

	leg        legendState               // see legend.go, legend_rows.go and legend_input.go
	modes      scaleState                // the A and L buttons on the price axis (scalebuttons.go)
	plus       plusState                 // the crosshair's plus button (plusbutton.go)
	nav        navState                  // the navigation buttons (navbuttons.go)
	holdTip    holdTipState              // the values tooltip on a long press (holdtip.go)
	holdSeen   bool                      // the box has shown once: later holds take holdDelay, the first holdFirstDelay
	inputNow   time.Time                 // the time of the frame whose events handleInput reads
	spaces     map[spaceKey]text.GlyphID // see spaceGlyph
	glyphPaths map[glyphAt]clip.PathSpec // see glyphPath

	status       Status    // see Status
	loadingSince time.Time // the frame's time when loading dots were first drawn, zero while there are none
	dots         bool      // whether the frame being laid out has loading dots
	wantFrame    time.Time // the earliest frame the Layout under way asked for, zero for none (NextFrame)

	shaper *text.Shaper
	now    func() time.Time // see SetClock

	data    *Data
	tf      series.TF // data.Tf, zero if that isn't a timeframe
	disp    display   // data.Bars as the chart type shows them
	dataVer uint64    // goes up with every change of data or type; the cached body depends on it
	dec     int       // how many decimals the prices have, if decOK, as of the dataVer decVer (see priceDecimals)
	decOK   bool
	decVer  uint64
	weights []scale.Weight
	marks   scale.TickMarks
	future  []int64 // the times of the bars to come, none until axisTimes wants them
	view    scale.View
	fresh   bool      // the next layout is the first of a new series or type, or after ResetView
	home    bool      // and shows the latest bars at the default spacing, as the first series is shown
	ranged  timeRange // the times to show from the next layout on (see ShowTimeRange)
	hold    hold

	studies   []Study      // see SetStudies
	markState markState    // the studies' markers and bar colours (see markers.go)
	profiles  profileState // their volume profiles (see profile.go)
	fromLines bool         // the studies are data.Lines' (see linesToStudies)
	gen       uint64       // see Generation

	mode     scale.Mode
	inverted bool
	auto     bool // fit the price scale to the bars in view
	// manual is what the price scale shows while auto is off, in the units of mode. It is nil with
	// auto on, and until a frame has a range to keep (see freeze). manualLog is the log formula the
	// range was made with, without which it means nothing in Log.
	manual    *scale.Range
	manualLog scale.LogFormula

	pointerMode pointerMode   // the pointer's mode (cursor.go)
	hidden      hiddenStudies // the studies while Hide indicators is on (study.go)

	// Pointer state, in the chart's local device pixels.
	hover    f32.Point
	hovering bool
	// pressTaken is whether a press since ClearPressTaken was one of the chart's own controls: the plus button,
	// a navigation button, a line between panes, a legend button or a scale button, a drawing's menu, or a
	// drawing's point or handle. The app's time sync doesn't take such a press for a click on the chart.
	pressTaken bool
	// moves counts the pans and zooms that came from input, for the app's date range sync (ViewMoves).
	moves int
	// buttonDown is whether a mouse button is down, from the events themselves: Esc, a modal dialog or a
	// drag that began on an axis leaves the drawings' and the pan's state without a press while the button is
	// still held (noteButtons).
	buttonDown bool
	enabled    bool // the last layout had the window's events, which one under a modal dialog hasn't
	dragging   bool // a pane
	dragPane   int  // which one, numbered as frame.hoverPane
	dragPos    f32.Point
	fingers    []finger // on a touch screen (touch.go)
	pair       pair     // what the first two of them do

	priceAxis, timeAxis byte // their addresses are the input tags of the axes; the chart's is its own
	drag                axisDrag
	lastPress           axisPress
	heldKey             key.Name        // the shortcut that is down (see handleKeys)
	pick                barPick         // see PickBar
	sync                syncCross       // see ShowCrosshairAt
	replay              *Replay         // see SetReplay
	compares            []CompareSeries // see SetCompares
	cmpVer              uint64
	cmp                 []cmpState
	cmpAt               compareAt
	cmpPercent          bool            // a compare put the scale in percent
	cmpMode             scale.Mode      // the mode before it did
	leftW               int             // the left axis' width in dp, 0 without one (leftaxis.go)
	leftPx              int             // and in device pixels in the last layout
	cutBuf              []series.Candle // the cut bars with a forming one (rawBars)

	counting    bool    // see Counting
	axisW       int     // price axis width in dp, kept across frames (see priceAxisWidth)
	ratio       float64 // device pixels per dp, from the last layout
	lastVisible int

	last    frame  // the last frame Layout computed, kept while only the pointer moves
	lastPre preKey // what it was computed from
	lastOK  bool   // whether there was something to draw

	body     op.Ops // the body's recording (see addBody)
	bodyCall op.CallOp
	gridCall op.CallOp // the part of bodyCall before the visible range's profiles
	restCall op.CallOp // and the part after them
	visOps   op.Ops    // the visible range's profiles (see addVisibleProfiles)
	bodyKey  bodyKey   // what it was drawn from
	bodyOK   bool      // whether there is one

	bodyBuilds, scaleBuilds int // how often Layout made them, for tests

	rebuilds rebuilds // rebuild.go

	scratch op.Ops // for measuring text
	batch   batch
	grid    gridImages

	dashImages map[dashKey]paint.ImageOp // see fillDashes

	draw   drawLayer // the drawings (drawlayer.go)
	drawIn drawInput // what the pointer does to them (draw_input.go)
	// NewID makes the id of a new drawing. The shell sets it; without it the chart places nothing.
	NewID func() string
	// ToolStyle, when set, gives a drawing being placed its tool's remembered style: the shell's, which it
	// keeps per tool (measurements 30.3). The preview and the drawing made at the last click have it.
	ToolStyle func(raw state.Drawing) state.Drawing
	// CtrlClickMenu has a Ctrl-click ask for a drawing's menu as a right click does: a Mac's, in the window
	// and in a page, where the browser and TradingView open the menu so too.
	CtrlClickMenu bool

	menuHold menuHold // a finger held on a drawing, for its menu (draw_selected.go)
	// styledFor is the placement whose tool was last asked for its style, and styled whether it has one:
	// a tool without one isn't asked again, nor its preview decoded again, at each move (draw_selected.go).
	styledFor *drawings.Placing
	styled    bool

	// The indicator panes' buffers, which frames share (see compute).
	paneBuf  []paneFrame
	paneNums []int
	paneHs   []int
	// paneW is the panes' shares of the height after a drag of the line between two of them, the price pane's
	// first, and paneWOwn the owner of each (paneFrame.owner, "" for the price pane); nil for the default ones
	// (panedrag.go). The shares go by owner, so a pane added or removed leaves the others theirs.
	paneW    []float64
	paneWOwn []string
	// paneWGone is the share of each pane that went, by its owner, as a part of the price pane's, which it gets
	// back when it comes back: the indicators hidden and shown, a removal undone.
	paneWGone map[string]float64
	sep       sepState       // the lines between the panes (panedrag.go)
	pAxis     paneAxisState  // the indicator panes' axes (panedrag.go)
	plines    priceLineState // the app's price lines (pricelines.go)

	extras     legendExtras   // what the owners put in the legend's first row (legend_extras.go)
	trades     tradeState     // the trade marks (trademarks.go)
	shade      sessionShade   // the bars outside the regular session (sessionshade.go)
	timeEvents timeEventState // the events on the time scale (timeevents.go)
}

// Margins is the part of the plot's height that stays free above the highest price in view and under the
// lowest, each from 0 to 1: Lightweight Charts' scaleMargins. A price scale that is dragged keeps them
// around its range.
type Margins struct{ Top, Bottom float64 }

// DefaultMargins is tradingview.com's: Settings › Canvas › Margins starts at 10% and 8%
// (tradingview-ui-measurements.md, 19). Lightweight Charts' own are 20% and 10%.
var DefaultMargins = Margins{Top: 0.10, Bottom: 0.08}

// MaxMargin is the most that Settings takes for either margin on tradingview.com.
const MaxMargin = 0.5

// margins is Margins with each from 0 to MaxMargin. Both at 50% leave the prices no height: they are one
// line in the plot's middle, as on tradingview.com and in Lightweight Charts with the same margins.
func (c *Chart) margins() Margins {
	in := func(v float64) float64 {
		if !(v > 0) { // also NaN
			return 0
		}
		return min(v, MaxMargin)
	}
	return Margins{Top: in(c.Margins.Top), Bottom: in(c.Margins.Bottom)}
}

// inAPage is whether this is the page's program, and not the desktop's.
const inAPage = runtime.GOOS == "js"

// New makes a chart that draws text with shaper.
func New(shaper *text.Shaper, th Theme) *Chart {
	return &Chart{Theme: th, shaper: shaper, now: time.Now, ShowVolume: true, Margins: DefaultMargins, Shortcuts: true, auto: true, home: true, status: NoData, BatchPaths: inAPage}
}

// SetSeries shows a new symbol or timeframe. The first one is shown from its latest bars on, at the default
// spacing. After that the bars' spacing and how far the last one is from the plot's right edge stay as they
// are, as on tradingview.com. It turns auto scale on, as a range kept
// for other prices can leave the plot empty. The chart type, the mode and whether the scale is
// inverted stay. The studies are d.Lines' if it has any or the old ones were lines; otherwise those of
// SetStudies stay, as Pending, until they are set again for the new bars.
//
// The chart takes ownership of d and its slices. AppendBar and UpdateLastBar write to Bars and to the
// lines' values in place and append to them, so pass a copy of what anything else still uses.
func (c *Chart) SetSeries(d *Data) {
	// The drawings' input belongs to a symbol and interval: a reload of the same ones keeps it.
	same := c.data != nil && d != nil && c.data.Symbol == d.Symbol && c.data.Tf == d.Tf
	c.data, c.tf = d, series.TF{}
	if d != nil {
		c.tf, _ = series.ParseTf(d.Tf)
	}
	c.reset(c.disp.typ)
	c.gen++
	c.newBars()
	if !same {
		c.resetDrawings()
	}
}

// ReplaceSeries swaps in a reloaded series without moving the view: the first bar in view is found
// again by its time, and a view that had the last bar on screen follows the new last bar. The type,
// the mode and the manual price range stay. It is for the same symbol and timeframe loaded again, such
// as after live data found bars missing; a new symbol or timeframe is SetSeries.
//
// The chart takes ownership of d and its slices, as with SetSeries. With Wake set, Heikin Ashi, Renko,
// line break, range bars, Kagi and point & figure show the new bars once a goroutine has rebuilt them
// (see Wake).
func (c *Chart) ReplaceSeries(d *Data) {
	if d == nil || c.data == nil || len(c.data.Bars) == 0 {
		c.SetSeries(d) // there is no view to keep
		return
	}
	c.data = d
	c.tf, _ = series.ParseTf(d.Tf)
	if c.rebuildsAway() {
		c.dropRebuilds() // one under way has the bars this replaces
		c.markRebuild()
		return
	}
	c.dataVer++
	c.rebuild()
}

// SetLines replaces the overlay lines (Data.Lines), and the studies with one for each of them. The view
// stays where it is. The chart takes ownership of lines and their values, as SetSeries does of its data.
func (c *Chart) SetLines(lines []Overlay) {
	if c.data == nil {
		return
	}
	c.dataVer++
	c.data.Lines = lines
	c.linesToStudies()
}

// SetType shows the data as another chart type and turns auto scale on. The view stays as it is, as on
// tradingview.com, unless the number of bars changes with the type: then it goes to the latest bars. An overlay needs a value for each bar the new type shows
// (see DisplayBars). Studies of SetStudies stay, as Pending if one of the types doesn't show the raw bars
// as they are, until they are set again for the new type's bars.
func (c *Chart) SetType(t Type) {
	if old := c.disp.typ; old != t && (old.rebuilt() || t.rebuilt()) {
		c.barsReplaced()
	}
	home := c.home || c.disp.typ != t && !(c.disp.typ.perRawBar() && t.perRawBar())
	c.reset(t)
	c.home = home
}

// Type is the chart type.
func (c *Chart) Type() Type { return c.disp.typ }

// reset builds the display of the data as type t, with a newView.
func (c *Chart) reset(t Type) {
	c.dropRebuilds()
	c.dataVer++
	c.marksChanged()
	c.newView()
	var raw []series.Candle
	var shift int64
	if c.data != nil {
		raw, shift = c.rawBars(), c.data.Shift
	}
	c.disp = buildDisplay(t, raw, shift)
	c.setWeights(0)
	c.view.N = len(c.disp.bars)
}

// ResetView goes back to the latest bars as the first SetSeries shows them, with auto scale on in every pane,
// when the chart is next laid out. The type, the mode and whether the scale is inverted stay. A range that
// ShowTimeRange left for that layout is forgotten.
func (c *Chart) ResetView() {
	c.newView()
	c.home = true
	c.moves++
}

// newView is what a new series or type does to the view: the spacing of the bars and how far the last one is
// from the plot's right edge stay, as on tradingview.com, and auto scale is on in every pane.
func (c *Chart) newView() {
	c.fresh, c.ranged, c.hold, c.drag = true, timeRange{}, hold{}, axisDrag{}
	c.SetAutoScale(true)
	c.autoPaneScales()
}

// timeRange is what ShowTimeRange, FitTimeRange or GoToTime was asked for and the next layout shows.
type timeRange struct {
	on       bool
	from, to int64
	// tight leaves out the space after the range's last bar (FitTimeRange); middle puts the bar at or
	// after from in the plot's middle instead of fitting a range (GoToTime), and nearest makes that the
	// last bar for a time after it (GoToNearest).
	tight, middle, nearest bool
	// right puts the bar that holds from at the plot's right edge, keeping the spacing (ScrollTo).
	right bool
}

// ShowTimeRange fits the bars from the first at or after from to the last at or before to into the
// plot, with the space after them that the first series has after its last bar. The times are those of
// Data.Bars, in seconds. It applies at the next layout, when the plot's width is known: called for
// data that hasn't been laid out yet, the range is shown instead of the default view. A range with
// no bar in it changes nothing. The price scale stays as it is.
//
// The time scale's limits hold: bars are at least scale.MinSpacing wide, so of a range with more
// bars than fit the plot the latest are shown.
func (c *Chart) ShowTimeRange(from, to int64) {
	c.ranged = timeRange{on: true, from: from, to: to}
}

// showRange puts the view on c.ranged, once the view has the plot's width.
func (c *Chart) showRange() {
	var shift int64
	if c.data != nil {
		shift = c.data.Shift
	}
	if c.ranged.right {
		c.scrollTo()
		return
	}
	times := c.disp.times
	first, _ := slices.BinarySearch(times, c.ranged.from+shift)
	if c.ranged.middle {
		if c.ranged.nearest {
			first = min(first, len(times)-1)
		}
		if first >= 0 && first < len(times) {
			c.hold, c.drag = hold{}, axisDrag{}
			v := &c.view
			// The bar's centre at half the plot's width (scale.View.X).
			v.RightOffset = float64(first-(v.N-1)) - 0.5 + (v.Width/2-1)/v.Spacing
			v.SetWidth(v.Width) // keeps the offset within its limits
		}
		return
	}
	after, _ := slices.BinarySearch(times, c.ranged.to+shift+1)
	last := after - 1
	if c.ranged.tight && first < len(times) && last >= len(times)-1 && c.hasFuture() {
		// A range that ends in the space after the last bar (a pan into it, followed by another chart).
		last = max(last, c.barAt(c.ranged.to))
	}
	if first <= last {
		c.hold, c.drag = hold{}, axisDrag{}
		if c.ranged.tight {
			c.view.SetLogicalRange(float64(first), float64(last))
			return
		}
		c.view.SetLogicalRange(float64(first), float64(last)+scale.DefaultRightOffset)
	}
}

// SetMode sets what the price axis measures. Percent and Indexed measure from the open of the first
// bar in view; a frame in which that is 0, or no bar in view has one, shows prices. Both always fit, so
// they turn auto scale on.
//
// Prices and the log scale leave auto scale as it is, and a range set by hand stays where it is on
// screen, as in Lightweight Charts (PriceScale.setMode) and on tradingview.com. The mode the chart has
// already changes nothing.
func (c *Chart) SetMode(m scale.Mode) {
	old := c.mode
	if m == old {
		return
	}
	c.mode = m
	if m == scale.Percent || m == scale.Indexed {
		c.SetAutoScale(true)
		return
	}
	if c.drag.axis == &c.priceAxis {
		c.drag = axisDrag{} // it has the old range, in the other mode's units
	}
	c.manual, c.manualLog = convertRange(c.manual, c.manualLog, old, m)
}

// ToggleMode is what ⌥L and ⌥P do: it sets m, or Normal when m is on already.
func (c *Chart) ToggleMode(m scale.Mode) {
	if c.mode == m {
		m = scale.Normal
	}
	c.SetMode(m)
}

// Mode is what the price axis measures.
func (c *Chart) Mode() scale.Mode { return c.mode }

// SetInverted puts low prices at the top. Volume stays the right way up.
func (c *Chart) SetInverted(on bool) { c.inverted = on }

// Inverted is whether low prices are at the top.
func (c *Chart) Inverted() bool { return c.inverted }

// SetAutoScale turns fitting the price scale to the bars in view on or off. Off keeps the range that
// is on screen. If that one is for another mode, type or series than the chart has now, it keeps
// what the next frame fits.
func (c *Chart) SetAutoScale(on bool) {
	if on {
		c.auto, c.manual, c.manualLog = true, nil, scale.LogFormula{}
		if c.drag.axis == &c.priceAxis {
			c.drag = axisDrag{} // it has the old range, maybe in another mode's units
		}
		return
	}
	c.auto = false
	if c.manual == nil && c.lastOK && !c.fresh {
		c.freeze(&c.last)
	}
}

// AutoScale is whether the price scale fits the bars in view.
func (c *Chart) AutoScale() bool { return c.auto }

// ViewState is what the chart shows: the bars across and the prices up, and how the price scale is set. Zoom
// in keeps the one before each zoom, so that Zoom out and undo can put it back.
type ViewState struct {
	From, To float64     // logical bars at the plot's left and right edges
	Auto     bool        // the price scale fits the bars in view
	Prices   scale.Range // in the units of Mode: what is on screen, which SetView shows while Auto is off
	Mode     scale.Mode
	Inverted bool
	// log is the formula Prices is in on a log scale. spacing and offset are the time scale itself, which
	// SetView puts back exactly: the plot's width changes with the price axis' labels, and a zoom's undo
	// must come back to the same bars. Without them (0) SetView goes by From and To.
	log             scale.LogFormula
	spacing, offset float64
}

// View is what the chart shows now. Before the chart has laid out its bars it has no bars or prices.
func (c *Chart) View() ViewState {
	v := ViewState{Auto: c.auto, Mode: c.mode, Inverted: c.inverted}
	if !c.ready() || c.view.Width <= 0 {
		return v
	}
	v.From, v.To = c.view.Logical()
	v.spacing, v.offset = c.view.Spacing, c.view.RightOffset
	switch {
	case c.manual != nil:
		v.Prices, v.log = *c.manual, c.manualLog
	case c.lastOK:
		v.Prices, v.log = c.last.ps.Range(), c.last.ps.Conv.Log
	}
	return v
}

// SetView shows v: its mode and way up, its bars, and its prices with auto-scale off, or auto-scale on.
// A view that View gave keeps its bar spacing and the room right of the last bar, as a resize of the window
// does; one made from From and To alone fits those bars into the plot. Either is kept within the chart's
// limits (at least two bars across, the bars in reach).
func (c *Chart) SetView(v ViewState) {
	c.SetMode(v.Mode)
	c.SetInverted(v.Inverted)
	if c.ready() && c.view.Width > 0 {
		if v.spacing > 0 {
			c.view.Spacing, c.view.RightOffset = v.spacing, v.offset
			c.view.SetWidth(c.view.Width) // the limits, for bars that came since
		} else if v.To >= v.From {
			c.view.SetLogicalRange(v.From, v.To)
		}
	}
	if v.Auto {
		c.SetAutoScale(true)
		return
	}
	if c.drag.axis == &c.priceAxis {
		c.drag = axisDrag{} // it has the old range
	}
	r := v.Prices
	c.auto, c.manual, c.manualLog = false, &r, v.log
}

// freeze keeps f's price range as the manual one, if it is in the units of the mode.
func (c *Chart) freeze(f *frame) {
	if f.ps.Conv.Mode == c.mode {
		r := f.ps.Range()
		c.manual, c.manualLog = &r, f.ps.Conv.Log
	}
}

// setWeights works out the time weights and marks again from display bar first on.
func (c *Chart) setWeights(first int) {
	c.weights = resize(c.weights[:first], len(c.disp.times)) // FillWeights sets every weight from first on
	scale.FillWeights(c.disp.times, c.weights, first)
	c.marks.Uneven = !c.disp.typ.perRawBar()
	c.marks.SetPoints(c.weights, first)
	c.future = c.future[:0]
}

// AppendBar adds a raw bar after the last one (a new bar from a live stream), with each overlay
// line's value for it. The view follows it if the last bar was on screen and otherwise stays
// where it is.
//
// The bars stay in the order of their times. A bar that isn't newer than the last one replaces the
// bar with its time, with the line values given for it, as in UpdateLastBar. If there is none it is
// ignored, so live data can't fill a gap: call SetSeries for that.
//
// On Renko, line break, range bars, Kagi and point & figure, one raw bar can change any number
// of display bars, so lineValues is ignored there. Call SetLines with values computed on the new
// DisplayBars instead. With Wake set, those types and Heikin Ashi are rebuilt on a goroutine (see
// Wake), and the display bars change in a later frame.
//
// Studies of SetStudies keep their values, so they have none for a new bar until they are set again.
func (c *Chart) AppendBar(b series.Candle, lineValues []float64) {
	d := c.data
	if d == nil {
		return
	}
	n := len(d.Bars)
	if n > 0 && b.Time <= d.Bars[n-1].Time {
		c.replaceBar(b, lineValues)
		return
	}
	d.Bars = append(d.Bars, b)
	if c.disp.typ.perRawBar() {
		for i := range d.Lines {
			v := nan
			if i < len(lineValues) {
				v = lineValues[i]
			}
			d.Lines[i].Values = append(d.Lines[i].Values, v)
		}
		c.syncLines()
	}
	if c.afterCut(b.Time) {
		return // in replay, kept for when it ends
	}
	if c.rebuildsAway() {
		c.markRebuild()
		return
	}
	c.dataVer++
	if c.disp.typ.rebuilt() || c.replay != nil {
		c.rebuild()
		return
	}
	c.disp.setRaw(d.Bars, d.Shift)
	c.setWeights(n)
	c.view.SetBars(n + 1)
}

// UpdateLastBar replaces the last raw bar (the forming bar's new price) and the overlays' last
// values, which are ignored for the same types as in AppendBar. The view does not move, unless
// the last display bar is on screen and the update adds or removes bars: then it follows.
//
// What it does goes by the bar's time, so the last few bars can be given again each time new ones are
// polled, from the oldest on. A newer bar than the last one is added, as by AppendBar. An older one
// replaces the bar with its time, or is ignored if there is none. Without any bars it does nothing.
func (c *Chart) UpdateLastBar(b series.Candle, lineValues []float64) {
	if c.data != nil && len(c.data.Bars) > 0 {
		c.AppendBar(b, lineValues)
	}
}

// replaceBar replaces the raw bar that has b's time, and the overlays' values for it that lineValues
// has. If there is no such bar it does nothing.
func (c *Chart) replaceBar(b series.Candle, lineValues []float64) {
	d := c.data
	k, ok := slices.BinarySearchFunc(d.Bars, b.Time, func(b series.Candle, t int64) int { return cmp.Compare(b.Time, t) })
	if !ok {
		return
	}
	d.Bars[k] = b
	if c.disp.typ.perRawBar() {
		for i := range d.Lines {
			if i < len(lineValues) && k < len(d.Lines[i].Values) {
				d.Lines[i].Values[k] = lineValues[i]
			}
		}
	}
	if c.afterCut(b.Time) {
		return
	}
	if c.rebuildsAway() {
		c.markRebuild()
		return
	}
	c.dataVer++
	if c.disp.typ.rebuilt() || c.replay != nil {
		c.rebuild()
		return
	}
	c.disp.setRaw(d.Bars, d.Shift)
}

// hold is where a view scrolled back from the last bar stays while rebuild replaces the bars
// under it. It is kept from one update to the next: taking the nearest bar's time anew each
// time would let the view wander.
type hold struct {
	on    bool
	view  scale.View // the view as rebuild or a resize left it; another one means the user moved it
	time  int64      // the first visible bar's time
	right float64    // how many bars the plot's right edge is after that bar
}

// rebuild makes the display again after a change to the raw bars. The default box, range and
// reversal come from the last raw bars, so a live update can change every display bar and how
// many there are before the visible ones. A count of new bars then can't keep the view in
// place, as View.SetBars does it; instead the first visible bar is found again by its time, or
// the nearest one if that bar is gone. If the user left the last bar on screen, the view
// follows it.
func (c *Chart) rebuild() {
	old, oldBox := c.disp.times, c.disp.box
	c.disp = buildDisplay(c.disp.typ, c.rawBars(), c.data.Shift)
	n := len(c.disp.times)
	same := c.studiesMoved(old, oldBox) // bars at the start whose times, and so weights, are as they were
	if same < 2 {
		same = 0 // the first bar's weight comes from the bar interval
	}
	if same < n || n < len(old) {
		c.setWeights(same)
	}
	c.keepView(old)
}

// studiesMoved tells the studies what a new display did to the bars at the times old: a change before
// the last bar moves bars under their values, and any change means the markers are placed again (new
// bars after the old ones are all placeMarks needs to know of). A new last bar, or a new one after it,
// keeps the studies' values where they were. A new box moves the bars too, though every time may be as it
// was: the values were computed on the old box's prices. It returns how many bars at the start kept their
// times.
func (c *Chart) studiesMoved(old []int64, oldBox float64) int {
	times := c.disp.times
	same := 0
	for same < min(len(old), len(times)) && old[same] == times[same] {
		same++
	}
	if same < len(old)-1 || c.disp.box != oldBox {
		c.barsReplaced()
	}
	if same < len(old) || c.disp.box != oldBox {
		c.marksChanged()
	}
	return same
}

// keepView puts the view where rebuild says, after the display bars at the times old changed.
func (c *Chart) keepView(old []int64) {
	times := c.disp.times
	n := len(times)
	v := &c.view
	// While the display is empty, hold keeps what it had before.
	if !c.fresh && len(old) > 0 {
		// A held view stays held even when the last bar is on screen: a larger box brings it
		// there by leaving fewer bars. Only the user moving the view ends the hold.
		if !c.hold.on || c.hold.view != *v {
			c.hold = hold{}
			if lo, hi := v.Visible(); hi < len(old)-1 {
				_, right := v.Logical()
				c.hold = hold{on: true, time: old[lo], right: right - float64(lo)}
			}
		}
	}
	v.SetBars(n)
	if c.hold.on && n > 0 {
		v.RightOffset = float64(nearest(times, c.hold.time)-(n-1)) + c.hold.right
		v.SetWidth(v.Width) // keeps the offset within its limits
		c.hold.view = *v
	}
}

// nearest is the index of the time closest to t in times, which is sorted and not empty.
func nearest(times []int64, t int64) int {
	i, _ := slices.BinarySearch(times, t)
	if i == len(times) || i > 0 && t-times[i-1] < times[i]-t {
		i--
	}
	return i
}

// ready is whether there is something to pan, zoom and point at: bars, and a view that a layout
// has set up for them.
func (c *Chart) ready() bool { return !c.fresh && len(c.disp.bars) > 0 }

// Data is the chart's data, nil before SetSeries. It is for reading only.
func (c *Chart) Data() *Data { return c.data }

// BodyBuilds is how many frames have drawn the bars again, for tests: a frame that only moves the
// crosshair or the countdown reuses them.
func (c *Chart) BodyBuilds() int { return c.bodyBuilds }

// SetHover puts the crosshair at pt, in the chart's local device pixels, as if the pointer
// were there (for screenshots).
func (c *Chart) SetHover(pt f32.Point) { c.hover, c.hovering = c.inPt(pt), true }

// Pan scrolls by dx dp (used by the benchmark).
func (c *Chart) Pan(dx float64) {
	if c.ready() {
		c.view.Pan(dx)
		c.moves++
	}
}

// ZoomAt zooms by scale tenths of the bar spacing at plot x in dp (used by the benchmark).
func (c *Chart) ZoomAt(x, s float64) {
	if c.ready() {
		c.view.Zoom(x, s)
		c.moves++
	}
}

// SetLogicalRange fits the display bars with the indices from and to, and those between them, into
// the plot (used by the benchmark). It does nothing until the chart has drawn its data, as the plot's
// width isn't known before.
func (c *Chart) SetLogicalRange(from, to float64) {
	if c.ready() {
		c.view.SetLogicalRange(from, to)
	}
}

// Pinch zooms for one step of a trackpad pinch that scales by factor, around the plot's right edge as the
// wheel does. It does nothing until the chart has drawn its data.
func (c *Chart) Pinch(factor float64) {
	if !c.ready() || !(factor > 0) {
		return
	}
	c.view.ZoomRight(scale.WheelScale(scale.PinchDeltaY(factor)))
	c.moves++
}

// VisibleBars is how many bars the last frame showed.
func (c *Chart) VisibleBars() int { return c.lastVisible }

// Spacing is the bar spacing in dp.
func (c *Chart) Spacing() float64 { return c.view.Spacing }

// RightOffset is how many bars lie between the last bar and the plot's right edge. With Spacing it
// says where the time scale is: both stay as they are while new bars arrive with the last bar on
// screen, and one of them changes when the user pans or zooms, with ResetView and with
// ShowTimeRange.
func (c *Chart) RightOffset() float64 { return c.view.RightOffset }

// Counting is whether the last layout drew the countdown under the last price, which has the chart
// ask for a frame every second.
func (c *Chart) Counting() bool { return c.counting }

// IndexAt is the fractional display bar index at x, in the chart's local device pixels, as of
// the last layout, or NaN when there are no bars or they haven't been laid out yet.
func (c *Chart) IndexAt(x float32) float64 {
	if !c.ready() || c.ratio == 0 {
		return math.NaN()
	}
	return c.view.FloatIndex(float64(x-float32(c.leftPx)) / c.ratio)
}

// PlotWidth is the plot width of the last frame, in dp.
func (c *Chart) PlotWidth() float64 { return c.view.Width }

// PlotRect is where the price pane's plot was in the last frame, without the axes, in device pixels at the
// chart's origin.
func (c *Chart) PlotRect() image.Rectangle { return c.outRect(c.last.plot) }

// ClearPressTaken forgets whether a press was the chart's own: the app calls it as a press arrives, before the
// chart's layout reads it.
func (c *Chart) ClearPressTaken() { c.pressTaken = false }

// PressTaken is whether a press since ClearPressTaken was one of the chart's own controls (see pressTaken).
func (c *Chart) PressTaken() bool { return c.pressTaken }

// ViewMoves counts the pans and zooms the user made on the chart, by pointer, wheel, trackpad or finger. A
// change of the view that the app asked for (ShowTimeRange, ScrollTo, a load) isn't counted, so that the
// app can tell a chart that is being moved from one that was told to move.
func (c *Chart) ViewMoves() int { return c.moves }
