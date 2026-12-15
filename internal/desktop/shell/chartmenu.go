package shell

import (
	"image"
	"io"
	"math"
	"strings"

	"gioui.org/io/clipboard"
	"gioui.org/io/key"
	"gioui.org/layout"
	"gioui.org/unit"

	"tradecraft/internal/desktop/chart"
	"tradecraft/internal/desktop/icons"
	"tradecraft/internal/desktop/kit"
)

// The right-click menus of the chart itself (Tasks D60 to D62): on the price pane, on the price axis and on the
// time axis, in TradingView's context look (measurements 10 and 30.9). The three share one kit.Menu, so one of
// them is open at a time; a right click elsewhere opens it there anew. A drawing's menu is drawmenu.go's; the
// host closes either at the press that opens the other.
//
// The chart pane's menu has the rows of measurements 10 that are built: "Copy price" with the price under the
// pointer, "Remove N indicators" while the chart has one, and "Settings…". Paste, the alert and order rows,
// "Lock vertical cursor line by time", Table view and Object tree aren't built and aren't shown, with no line
// left for them. Section 27 of the measurements has no "Reset chart view" row, so the menu has none.

// chartMenuKind is which of the three menus is open.
type chartMenuKind uint8

const (
	chartPaneMenu chartMenuKind = iota
	priceScaleMenu
	timeScaleMenu
	chartSyncMenu
	legendMoreMenu // an indicator's More button (indtemplates.go)
)

// chartMenu is the open menu, what it is and what its rows act on.
type chartMenu struct {
	menu  kit.Menu
	kind  chartMenuKind
	price string           // the chart pane's: the price under the pointer as the axis writes it
	value float64          // and that price
	acts  []func()         // what each row does, by its index; nil for a line
	subs  map[int][]func() // what each row of a submenu does, by the menu's row and the submenu's
	// copyPrice is a pick of "Copy price", which the next chartMenuEvents puts on the clipboard: a row's act
	// has no gtx.
	copyPrice bool
}

// chartMenuWidth is the chart pane's menu's width (30.12: 355; measurements 10's 296 was out of date).
const chartMenuWidth unit.Dp = 355

// The chart pane's rows.
const (
	menuCopyPrice     = "Copy price "
	menuChartSettings = "Settings…"
)

// openChartMenuAt opens the shared menu with items, whose rows do acts, at at, a place in the chart in px.
func (s *Shell) openChartMenuAt(kind chartMenuKind, width unit.Dp, items []kit.MenuItem, acts []func(), at image.Point) {
	s.closeToolbarPopups()
	m := &s.cmenu
	m.kind, m.acts, m.subs, m.copyPrice = kind, acts, nil, false
	m.menu.Context, m.menu.MinWidth, m.menu.Items = true, width, items
	p := s.rect.Min.Add(at)
	m.menu.OpenAt(&s.host, image.Rectangle{Min: p, Max: p})
}

// openChartMenu is a right click on the price pane at e.At, beside any drawing: TradingView's 16 rows (30.12).
// Those of what isn't built (Paste, the alert, the orders, the cursor line's lock, Table view, Object tree) are
// there, disabled, as a visitor sees them on TradingView where they ask to sign in (P). The order rows go by the
// price against the last close: above it, Sell is the limit order and Buy the stop; below it, the other way
// round. Of their icons only Settings… has one: the app has no drawings for the others (P).
func (s *Shell) openChartMenu(e chart.DrawingEvent) {
	m := &s.cmenu
	m.price, m.value = e.Label, e.Price
	sym, at := ticker(s.shown.Symbol), " @ "+e.Label
	limit, stop, limitKey := "Sell 1 "+sym+at+" limit", "Buy 1 "+sym+at+" stop", "S"
	if e.Price < s.lastClose() {
		limit, stop, limitKey = "Buy 1 "+sym+at+" limit", "Sell 1 "+sym+at+" stop", "B"
	}
	off := func(label string, keys kit.Shortcut) kit.MenuItem {
		return kit.MenuItem{Label: label, Keys: s.keysOf(keys), Disabled: true}
	}
	items := []kit.MenuItem{
		{Label: menuCopyPrice + e.Label},
		off("Paste", kit.Shortcut{Mods: key.ModShortcut, Key: "V"}),
		{},
		off("Add alert on "+sym+" at "+e.Label+"…", kit.Shortcut{Mods: key.ModAlt, Key: "A"}),
		off(limit, kit.Shortcut{Mods: key.ModAlt | key.ModShift, Key: limitKey}),
		off(stop, kit.Shortcut{}),
		off("Add order on "+sym+" at "+e.Label+"…", kit.Shortcut{Mods: key.ModShift, Key: "T"}),
		{},
		off("Lock vertical cursor line by time", kit.Shortcut{}),
		{},
		off("Table view", kit.Shortcut{}),
		off("Object tree", kit.Shortcut{}),
	}
	if e.Pane > 0 { // an indicator's value: the alert and the orders are about the symbol's price (P)
		items = append(items[:2], items[7:]...)
	}
	acts := make([]func(), len(items))
	acts[0] = func() { m.copyPrice = true }
	if n := s.indicatorCount(); n > 0 {
		items = append(items, kit.MenuItem{}, kit.MenuItem{Label: "Remove " + counted(n, "indicator")})
		acts = append(acts, nil, func() { s.removeAll(false, true) })
		if len(s.slots) > 1 && len(s.shown.Indicators) > 0 {
			items = append(items, kit.MenuItem{Label: applyToLayout})
			acts = append(acts, s.applyIndicatorsToLayout)
		}
	}
	items = append(items, kit.MenuItem{}, kit.MenuItem{Label: menuChartSettings, Icon: icons.Settings})
	acts = append(acts, nil, s.openChartSettings)
	s.openChartMenuAt(chartPaneMenu, chartMenuWidth, items, acts, e.At)
}

// openPlusMenu is a click on the crosshair's plus button: TradingView's menu, 355 wide, under the box with their
// right edges in line (30.12): the alert and the three orders, disabled (P), and "Draw horizontal line at …" with
// ⌥ H, which places a Horizontal line at that price on the bar at the pane's right edge, as ⌥H does at the pointer
// (overview, decision 16, overturned: the line is the menu's last row).
func (s *Shell) openPlusMenu(e chart.DrawingEvent) {
	s.closeToolbarPopups()
	sym, at := ticker(s.shown.Symbol), " @ "+e.Label
	limit, stop, limitKey := "Sell 1 "+sym+at+" limit", "Buy 1 "+sym+at+" stop", "S"
	if e.Price < s.lastClose() {
		limit, stop, limitKey = "Buy 1 "+sym+at+" limit", "Sell 1 "+sym+at+" stop", "B"
	}
	off := func(label string, keys kit.Shortcut) kit.MenuItem {
		return kit.MenuItem{Label: label, Keys: s.keysOf(keys), Disabled: true}
	}
	items := []kit.MenuItem{
		off("Add alert on "+sym+" at "+e.Label+"…", kit.Shortcut{Mods: key.ModAlt, Key: "A"}),
		{},
		off(limit, kit.Shortcut{Mods: key.ModAlt | key.ModShift, Key: limitKey}),
		off(stop, kit.Shortcut{}),
		off("Add order on "+sym+" at "+e.Label+"…", kit.Shortcut{Mods: key.ModShift, Key: "T"}),
		{},
		{Label: "Draw horizontal line at " + e.Label, Keys: kit.Shortcut{Mods: key.ModAlt, Key: "H"}},
	}
	acts := make([]func(), len(items))
	// At the row's price, whatever the scale shows by the pick (the chart reports the line in this frame's
	// drawEvents).
	acts[6] = func() { s.chart.PlaceAtPrice("hline", float32(e.At.X), e.Price) }
	m := &s.cmenu
	m.kind, m.acts, m.subs, m.copyPrice = chartPaneMenu, acts, nil, false
	m.menu.Context, m.menu.MinWidth, m.menu.Items = true, chartMenuWidth, items
	m.menu.OpenUnder(&s.host, e.Rect.Add(s.rect.Min))
}

// lastClose is the close of the last bar the chart shows, the cut's while it replays; NaN without one.
func (s *Shell) lastClose() float64 {
	d := s.chart.Data()
	if d == nil {
		return math.NaN()
	}
	bars := d.Bars
	if r, ok := s.chart.Replay(); ok {
		if r.Forming != nil {
			return r.Forming.Close
		}
		bars = bars[:afterTime(bars, r.End)]
	}
	if len(bars) == 0 {
		return math.NaN()
	}
	return bars[len(bars)-1].Close
}

// indicatorCount is how many indicators the chart has as Remove counts them: the pane's, and the volume while
// it shows or keeps its row (drawmodes.go's removeRows).
func (s *Shell) indicatorCount() int {
	n := len(s.shown.Indicators)
	if s.shown.Volume || s.studies.volumeRow {
		n++
	}
	return n
}

// chartMenuEvents does what a row of the menu was picked for.
func (s *Shell) chartMenuEvents(gtx layout.Context) {
	m := &s.cmenu
	for {
		i, ok := m.menu.Picked(gtx)
		if !ok {
			break
		}
		if i >= 0 && i < len(m.acts) && m.acts[i] != nil {
			m.acts[i]()
		}
	}
	for {
		i, j, ok := m.menu.SubPicked(gtx)
		if !ok {
			break
		}
		if fs := m.subs[i]; j >= 0 && j < len(fs) && fs[j] != nil {
			fs[j]()
		}
	}
	if m.copyPrice {
		m.copyPrice = false
		if s.cfg.CopyText == nil || !s.cfg.CopyText(m.price) {
			gtx.Execute(clipboard.WriteCmd{Type: "application/text", Data: io.NopCloser(strings.NewReader(m.price))})
		}
	}
}
