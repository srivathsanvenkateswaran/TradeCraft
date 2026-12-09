// Package drawings is the model of the chart's drawing tools, without anything that draws: the catalogue of
// tools, a saved drawing as the app reads it, the mapping between saved points and the price pane, the
// scenes a tool builds, hit testing, placing and moving. The chart draws what it builds.
//
// Lengths are dp in the price pane's plot, from its top left corner; times are UTC seconds; every number
// is a float64. It imports the standard library, internal/state and internal/series only, and so runs in
// the page as it does in the desktop app.
package drawings

// Pt is a place in the price pane, in dp from its top left corner.
type Pt struct{ X, Y float64 }

// Point is a place on the chart: UTC seconds and a price.
type Point struct{ Time, Price float64 }

// Group is the toolbar's group button a tool is under.
type Group uint8

// The groups that have tools, in the toolbar's order (measurements 24.1), and GroupNone for the buttons
// outside the groups (Measure, Zoom in, Zoom out).
const (
	GroupTrend Group = iota
	GroupFib
	GroupForecast
	GroupShapes
	GroupAnnotation
	GroupNone
)

// Info is what the toolbar knows of a tool.
type Info struct {
	ID      string // the saved type: "trend". Measure, Zoom in and Zoom out have "tool:measure", "tool:zoomin", "tool:zoomout"
	Name    string // TradingView's: "Trendline"
	Group   Group
	Section string // the flyout's section: "Lines", "Channels", "Fibonacci", "Forecasting", "Measurers", "Shapes", "Text and notes"
	Order   int    // its place in the section, counting TradingView's rows that aren't built
	Clicks  int    // the clicks that place it
	// The shortcut: Alt and Shift are its modifiers and Key its letter, "" for none. Measure has Shift alone,
	// which with a click starts it.
	Alt, Shift bool
	Key        string
	Instant    bool   // the shortcut places it at the pointer (⌥H, ⌥V, ⌥C, ⌥J)
	Hint       string // printed after the keys in the tooltip: Measure's "+ Click on the chart"
	Saved      bool   // false for the three tools that leave nothing in state.json
	Desc       string // the plain-words description, the tooltip's second line
}

// Catalogue is every tool the app has, in TradingView's order: group, section, row (measurements 24.4). It
// is a copy; a change to it changes no tool.
func Catalogue() []Info { return append([]Info(nil), catalogue...) }

// catalogue is Catalogue's rows.
// Order counts the rows of TradingView's flyout that the app doesn't build, so that Extended line is row 3
// of Lines after Info line. Measure, Zoom in and Zoom out are in the column's second group, after AI range.
// The descriptions are the drawing-tools spec's, sections 1.3 to 1.10.
var catalogue = []Info{
	{ID: "trend", Name: "Trendline", Group: GroupTrend, Section: "Lines", Order: 0, Clicks: 2, Alt: true, Key: "T", Saved: true,
		Desc: "A straight line between two points. Connect lows in an uptrend or highs in a downtrend to see the trend's slope."},
	{ID: "ray", Name: "Ray", Group: GroupTrend, Section: "Lines", Order: 1, Clicks: 2, Saved: true,
		Desc: "A trend line that keeps going to the right, so you can see where the trend would be later."},
	{ID: "extended", Name: "Extended line", Group: GroupTrend, Section: "Lines", Order: 3, Clicks: 2, Saved: true,
		Desc: "A trend line stretched in both directions."},
	{ID: "hline", Name: "Horizontal line", Group: GroupTrend, Section: "Lines", Order: 5, Clicks: 1, Alt: true, Key: "H", Instant: true, Saved: true,
		Desc: "Marks one price across the whole chart: support, resistance, a target."},
	{ID: "hray", Name: "Horizontal ray", Group: GroupTrend, Section: "Lines", Order: 6, Clicks: 1, Alt: true, Key: "J", Instant: true, Saved: true,
		Desc: "A level that only starts from the bar where it matters."},
	{ID: "vline", Name: "Vertical line", Group: GroupTrend, Section: "Lines", Order: 7, Clicks: 1, Alt: true, Key: "V", Instant: true, Saved: true,
		Desc: "Marks a date: an event, a session start."},
	{ID: "crossline", Name: "Crossline", Group: GroupTrend, Section: "Lines", Order: 8, Clicks: 1, Alt: true, Key: "C", Instant: true, Saved: true,
		Desc: "Pins one exact price and time."},
	{ID: "channel", Name: "Parallel channel", Group: GroupTrend, Section: "Channels", Order: 0, Clicks: 3, Saved: true,
		Desc: "Two parallel trend lines. Price often bounces between them."},
	{ID: "fib", Name: "Fib retracement", Group: GroupFib, Section: "Fibonacci", Order: 0, Clicks: 2, Alt: true, Key: "F", Saved: true,
		Desc: "Draw from the start of a move to its end. The lines mark where a pullback commonly pauses."},
	{ID: "long", Name: "Long position", Group: GroupForecast, Section: "Forecasting", Order: 0, Clicks: 1, Saved: true,
		Desc: "Plan a buy: where you get in, where you take profit, where you give up. Shows how much you risk for how much you could gain."},
	{ID: "short", Name: "Short position", Group: GroupForecast, Section: "Forecasting", Order: 1, Clicks: 1, Saved: true,
		Desc: "Plan a sell-short: profit if price falls."},
	{ID: "pricerange", Name: "Price range", Group: GroupForecast, Section: "Measurers", Order: 0, Clicks: 2, Saved: true,
		Desc: "How far price moved between two levels."},
	{ID: "daterange", Name: "Date range", Group: GroupForecast, Section: "Measurers", Order: 1, Clicks: 2, Saved: true,
		Desc: "How long a move took and how much traded."},
	{ID: "measure", Name: "Date and price range", Group: GroupForecast, Section: "Measurers", Order: 2, Clicks: 2, Saved: true,
		Desc: "How far and how long a move was, in one box."},
	{ID: "rect", Name: "Rectangle", Group: GroupShapes, Section: "Shapes", Order: 0, Clicks: 2, Alt: true, Shift: true, Key: "R", Saved: true,
		Desc: "Box a zone: a range price is stuck in, or an area where buyers or sellers stepped in."},
	{ID: "text", Name: "Text", Group: GroupAnnotation, Section: "Text and notes", Order: 0, Clicks: 1, Saved: true,
		Desc: "Type a note straight onto the chart."},
	{ID: "note", Name: "Note", Group: GroupAnnotation, Section: "Text and notes", Order: 1, Clicks: 2, Saved: true,
		Desc: "A note with a thin line pointing at the exact spot it is about."},
	{ID: "tool:measure", Name: "Measure", Group: GroupNone, Order: 1, Clicks: 2, Shift: true, Hint: "+ Click on the chart",
		Desc: "A quick ruler: shows the price change, percent, bars and time between two clicks, and disappears on your next click."},
	{ID: "tool:zoomin", Name: "Zoom in", Group: GroupNone, Order: 2, Clicks: 2,
		Desc: "Click two corners of a box and the chart zooms to just that area."},
	{ID: "tool:zoomout", Name: "Zoom out", Group: GroupNone, Order: 3, Clicks: 0,
		Desc: "Goes back to the view before your last zoom."},
}

// infoByID indexes catalogue.
var infoByID = func() map[string]*Info {
	m := make(map[string]*Info, len(catalogue))
	for i := range catalogue {
		m[catalogue[i].ID] = &catalogue[i]
	}
	return m
}()

// InfoOf is the catalogue's row for a tool. Every drawing of the tool shares it: it is read only.
func InfoOf(id string) (*Info, bool) {
	info, ok := infoByID[id]
	return info, ok
}

// pointsKept is how many points a saved drawing of each tool has, where that isn't its clicks: one click
// places a position, which keeps its stop's corner as a second point.
var pointsKept = map[string]int{"long": 2, "short": 2}

// pointsOf is how many points a saved drawing of info's tool needs.
func pointsOf(info *Info) int {
	if n, ok := pointsKept[info.ID]; ok {
		return n
	}
	return info.Clicks
}
