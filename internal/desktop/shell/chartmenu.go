package shell

import (
	"image"
	"io"
	"strings"

	"gioui.org/io/clipboard"
	"gioui.org/layout"
	"gioui.org/unit"

	"tradecraft/internal/desktop/chart"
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
)

// chartMenu is the open menu, what it is and what its rows act on.
type chartMenu struct {
	menu  kit.Menu
	kind  chartMenuKind
	price string           // the chart pane's: the price under the pointer as the axis writes it
	acts  []func()         // what each row does, by its index; nil for a line
	subs  map[int][]func() // what each row of a submenu does, by the menu's row and the submenu's
	// copyPrice is a pick of "Copy price", which the next chartMenuEvents puts on the clipboard: a row's act
	// has no gtx.
	copyPrice bool
}

// chartMenuWidth is the chart pane's menu's width (measurements 10).
const chartMenuWidth unit.Dp = 296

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
	p := s.regions.chart.Min.Add(at)
	m.menu.OpenAt(&s.host, image.Rectangle{Min: p, Max: p})
}

// openChartMenu is a right click on the price pane at e.At, beside any drawing.
func (s *Shell) openChartMenu(e chart.DrawingEvent) {
	m := &s.cmenu
	m.price = e.Label
	items := []kit.MenuItem{{Label: menuCopyPrice + e.Label}}
	acts := []func(){func() { m.copyPrice = true }}
	if n := s.indicatorCount(); n > 0 {
		items = append(items, kit.MenuItem{}, kit.MenuItem{Label: "Remove " + counted(n, "indicator")})
		acts = append(acts, nil, func() { s.removeAll(false, true) })
	}
	items = append(items, kit.MenuItem{}, kit.MenuItem{Label: menuChartSettings})
	acts = append(acts, nil, s.openChartSettings)
	s.openChartMenuAt(chartPaneMenu, chartMenuWidth, items, acts, e.At)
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
		gtx.Execute(clipboard.WriteCmd{Type: "application/text", Data: io.NopCloser(strings.NewReader(m.price))})
	}
}
