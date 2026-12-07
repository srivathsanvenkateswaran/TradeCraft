package shell

import (
	"image"

	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/unit"

	"tradecraft/internal/desktop/chart"
	"tradecraft/internal/desktop/icons"
	"tradecraft/internal/desktop/kit"
)

// The chart-type button's and its menu's lengths in dp, measured on tradingview.com (measurements file,
// section 5.1). The menu's rows are the kit's.
const (
	typeButtonWidth = 38  // as high as the header
	typeIconSize    = 28  // the icon's box, in the button's middle
	typeMenuGap     = 2   // between the header and the menu
	typeMenuRoom    = 124 // the menu is this much wider than its longest name
)

// typeGroups is the chart-type menu: tradingview.com's order and groups, with the types TradeCraft has.
// TradingView's Volume candles, HLC area, High-low and its three volume types aren't TradeCraft's, so
// its fifth group isn't there.
var typeGroups = [...][]chart.Type{
	{chart.Bars, chart.Candles, chart.HollowCandles},
	{chart.Line, chart.LineMarkers, chart.StepLine},
	{chart.Area, chart.Baseline},
	{chart.Columns},
	{chart.HeikinAshi, chart.Renko, chart.LineBreak, chart.Kagi, chart.PointFigure, chart.RangeBars},
}

// noType stands for a line of the menu in the list of its rows' types.
const noType = chart.Type(255)

// typeIcons has a drawing of our own for every chart type.
var typeIcons = [len(chart.Types)]*icons.Icon{
	chart.Candles:       icons.TypeCandles,
	chart.HollowCandles: icons.TypeHollow,
	chart.Bars:          icons.TypeBars,
	chart.HeikinAshi:    icons.TypeHeikin,
	chart.Line:          icons.TypeLine,
	chart.LineMarkers:   icons.TypeLinemarkers,
	chart.StepLine:      icons.TypeStep,
	chart.Area:          icons.TypeArea,
	chart.Baseline:      icons.TypeBaseline,
	chart.Columns:       icons.TypeColumns,
	chart.Renko:         icons.TypeRenko,
	chart.LineBreak:     icons.TypeLinebreak,
	chart.RangeBars:     icons.TypeRange,
	chart.Kagi:          icons.TypeKagi,
	chart.PointFigure:   icons.TypePnf,
}

// typeIcon is the icon of chart type t, in the 28 box. It is drawn at 28 dp only (typeIconSize in the
// button, the kit's rows with icons in the menu): a candle's solid body and Kagi's thick line are lines a
// unit apart, which would run together at a smaller size.
func typeIcon(t chart.Type) *icons.Icon {
	if int(t) >= len(typeIcons) {
		return icons.TypeCandles
	}
	return typeIcons[t]
}

// typeName is what the button's tooltip and the menu call chart type t: its name, except that range bars
// are "Range" as on tradingview.com. The chart package keeps today's browser version's "Range bars".
func typeName(t chart.Type) string {
	if t == chart.RangeBars {
		return "Range"
	}
	return t.Name()
}

// typeMenu is the menu of the chart-type button: a row with icon and name for every type, the one on
// screen as the picked row.
type typeMenu struct {
	menu      kit.Menu
	types     []chart.Type // of the menu's items; noType for a line
	shownIcon *icons.Icon  // what the button drew last
}

// build makes the menu's items, once.
func (m *typeMenu) build() {
	if m.types != nil {
		return
	}
	for i, group := range typeGroups {
		if i > 0 {
			m.menu.Items, m.types = append(m.menu.Items, kit.MenuItem{}), append(m.types, noType)
		}
		for _, t := range group {
			m.menu.Items = append(m.menu.Items, kit.MenuItem{Label: typeName(t), Icon: typeIcon(t)})
			m.types = append(m.types, t)
		}
	}
	// Flush: in a window too low for it, it has the window's whole height, as tradingview.com's.
	m.menu.Gap, m.menu.Flush = typeMenuGap, true
}

// mark makes the row of the type on screen the picked one.
func (m *typeMenu) mark(shown chart.Type) {
	for i := range m.menu.Items {
		m.menu.Items[i].Picked = m.types[i] == shown
	}
}

// toggleTypeMenu opens the chart-type menu under its button, or closes it.
func (s *Shell) toggleTypeMenu(gtx layout.Context) {
	m := &s.typeMenu
	if m.menu.IsOpen(&s.host) {
		m.menu.Close(&s.host)
		return
	}
	m.build()
	m.mark(s.shown.Type)
	// TradingView's rows keep room for two buttons at their right; the menu is as wide as that makes it.
	widest := 0
	for _, it := range m.menu.Items {
		widest = max(widest, s.th.Measure(gtx, it.Label, kit.Roomy).X)
	}
	m.menu.MinWidth = unit.Dp(float32(widest)/gtx.Metric.PxPerDp) + typeMenuRoom
	m.menu.Open(&s.host, &s.header.kind.Button)
}

// typeMenuEvents shows the chart as the type that was picked in the menu. It runs before the header is
// drawn, so that the frame shows the new type's icon. The type the state has picked again writes nothing;
// Candles picked over a type the desktop doesn't know, which shows as candles, writes them.
func (s *Shell) typeMenuEvents(gtx layout.Context) {
	m := &s.typeMenu
	had := s.shown.TypeID
	if had == "" {
		had = chart.Candles.ID() // the default, which a pane without a type shows
	}
	if i, ok := m.menu.Picked(gtx); ok && i < len(m.types) && m.types[i] != noType && m.types[i].ID() != had {
		s.setType(m.types[i])
	}
	// Another window or the browser may change the type while the menu is open.
	m.mark(s.shown.Type)
}

// layoutTypeButton draws the chart-type button in a box of size at the origin: the icon of the type on
// screen, whose name is the tooltip.
func (s *Shell) layoutTypeButton(gtx layout.Context, size image.Point, cols headerColours) {
	a, m, th := &s.header.kind, &s.typeMenu, s.th
	a.Open = m.menu.IsOpen(&s.host)
	if name := typeName(s.shown.Type); a.Tip.Name != name {
		a.Tip = kit.Tip{Name: name}
	}
	m.shownIcon = typeIcon(s.shown.Type)
	box := image.Rectangle{Max: size}
	barFill(gtx, th, box, a, false, cols)
	px := gtx.Dp(typeIconSize)
	t := op.Offset(image.Pt((size.X-px)/2, (size.Y-px)/2)).Push(gtx.Ops)
	m.shownIcon.Draw(gtx, typeIconSize, th.Text)
	t.Pop()
	a.Layout(gtx, th, size, barRadius)
}
