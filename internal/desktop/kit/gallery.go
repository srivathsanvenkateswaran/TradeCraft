package kit

import (
	"cmp"
	"image"
	"image/color"
	"slices"
	"strconv"
	"strings"
	"time"

	"gioui.org/io/key"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/paint"
	"gioui.org/unit"

	"tradecraft/internal/desktop/icons"
)

// GalleryPage shows the kit's widgets in their states, a page for each kind, to look at them and to draw
// the golden images from. A row of buttons at the top picks the page.
//
// What opens something (a menu, a flyout, a dialog, a toast) does so through the theme's Host, which the
// window lays out after the gallery. Without a host those buttons do nothing.
type GalleryPage struct {
	th    *Theme
	focus FocusSet
	pages []galleryPage
	shown int
	nav   []*Button // one for each page
	table *Table    // the one of the lists' page

	calls []op.CallOp // a row's widgets, for rows
	dims  []layout.Dimensions
}

type galleryPage struct {
	name   string // what Show takes, and the golden image's name after "kit-"
	title  string // on its button
	layout layout.Widget
}

// Lengths of the page, in dp.
const (
	galleryPad     = 16  // around the page
	galleryGap     = 8   // between the widgets of a row, and between rows
	galleryCaption = 76  // the column with the rows' names
	gallerySpace   = 20  // between the row of pages and the page
	galleryColumn  = 340 // where a page's second column starts
	galleryForm    = 352 // a form: as wide as a dialog's body
)

// Gallery is the kit's widgets in pages, drawn with th. It shows the first page.
func Gallery(th *Theme) *GalleryPage {
	g := &GalleryPage{th: th}
	g.pages = []galleryPage{
		{"buttons", "Buttons", g.buttons()}, {"fields", "Text fields", g.textFields()},
		{"menu", "Menus", g.menus()}, {"flyout", "Flyout", g.flyout()},
		{"dialog", "Dialogs", g.dialogs()}, {"list", "Lists", g.lists()},
		{"tips", "Tooltips and toasts", g.tips()}, {"icons", "Icons", g.icons()},
		{"calendar", "Calendar", g.calendars()},
		{"styles", "Drawing styles", g.styles()},
		{"tree", "Tree and code", g.trees()},
	}
	for _, p := range g.pages {
		g.nav = append(g.nav, &Button{Kind: Segment, Label: p.title})
	}
	return g
}

// calendars is the page of the calendar: a month with a picked day and today's mark, where the days after
// today can't be picked; a range of days; and the year's months. Today is 8 December 2026.
func (g *GalleryPage) calendars() layout.Widget {
	day := func(m time.Month, d int) time.Time { return time.Date(2026, m, d, 0, 0, 0, 0, time.UTC) }
	today := day(12, 8)
	cals := []*Calendar{
		{Month: today, Day: day(12, 3), Max: today},
		{Month: day(11, 1), Day: day(11, 10), To: day(11, 20), Max: today},
		{Month: today, Day: day(12, 3), Max: today, view: calMonths},
	}
	return func(gtx layout.Context) layout.Dimensions {
		x, height := 0, 0
		for _, c := range cals {
			c.Picked(gtx)
			at := op.Offset(image.Pt(x, 0)).Push(gtx.Ops)
			size := c.Layout(gtx, g.th, today).Size
			at.Pop()
			x, height = x+size.X+gtx.Dp(3*galleryGap), size.Y
		}
		return layout.Dimensions{Size: image.Pt(x, height)}
	}
}

// Pages is the names of the pages, in the order of their buttons.
func (g *GalleryPage) Pages() []string {
	names := make([]string, len(g.pages))
	for i, p := range g.pages {
		names[i] = p.name
	}
	return names
}

// Show shows the page with that name and closes what another page has opened. It is false if there is no
// such page.
func (g *GalleryPage) Show(name string) bool {
	i := slices.IndexFunc(g.pages, func(p galleryPage) bool { return p.name == name })
	if i < 0 {
		return false
	}
	g.show(i)
	return true
}

func (g *GalleryPage) show(i int) {
	if i == g.shown {
		return
	}
	g.shown = i
	if h := g.th.Host; h != nil {
		h.CloseAll()
	}
}

// Layout draws the row of pages and the page that is shown on the window's background, from the top left
// corner. Under a dialog nothing of it gets events.
func (g *GalleryPage) Layout(gtx layout.Context) layout.Dimensions {
	th := g.th
	paint.Fill(gtx.Ops, th.Bg)
	if th.Host != nil && th.Host.Modal() {
		gtx = gtx.Disabled()
	}
	for i, b := range g.nav {
		for b.Clicked(gtx) {
			g.show(i)
		}
	}
	pad := gtx.Dp(galleryPad)
	inner := gtx
	inner.Constraints = layout.Constraints{Max: image.Pt(max(0, gtx.Constraints.Max.X-2*pad), 1<<20)}
	x, y, height := pad, pad, 0
	for i, b := range g.nav {
		b.On = i == g.shown
		at := op.Offset(image.Pt(x, y)).Push(gtx.Ops)
		size := b.Layout(inner, th).Size
		at.Pop()
		x, height = x+size.X+gtx.Dp(1), max(height, size.Y)
	}
	y += height + gtx.Dp(gallerySpace)
	at := op.Offset(image.Pt(pad, y)).Push(gtx.Ops)
	y += g.pages[g.shown].layout(inner).Size.Y
	at.Pop()
	return layout.Dimensions{Size: gtx.Constraints.Constrain(image.Pt(gtx.Constraints.Max.X, y+pad))}
}

// galleryRow is a caption and the widgets after it, in a row.
type galleryRow struct {
	caption string
	gap     unit.Dp // between the widgets
	widgets []layout.Widget
}

// rows lays rows out below each other. In each, the widgets' middles are on one line.
func (g *GalleryPage) rows(gtx layout.Context, rows []galleryRow) layout.Dimensions {
	th := g.th
	size := image.Point{}
	for i, row := range rows {
		if i > 0 {
			size.Y += gtx.Dp(galleryGap)
		}
		// The widgets are drawn into macros, to know how high the row is.
		widgets := row.widgets
		if len(g.calls) < len(widgets) {
			g.calls, g.dims = make([]op.CallOp, len(widgets)), make([]layout.Dimensions, len(widgets))
		}
		calls, dims := g.calls, g.dims
		height := th.Measure(gtx, row.caption, Small).Y
		for j, w := range widgets {
			wgtx := gtx
			wgtx.Constraints.Min = image.Point{}
			m := op.Record(gtx.Ops)
			dims[j] = w(wgtx)
			calls[j] = m.Stop()
			height = max(height, dims[j].Size.Y)
		}
		at := op.Offset(image.Pt(0, size.Y+(height-th.Measure(gtx, row.caption, Small).Y)/2)).Push(gtx.Ops)
		th.Label(gtx, row.caption, Small, th.Muted)
		at.Pop()
		x := gtx.Dp(galleryCaption)
		for j := range widgets {
			at := op.Offset(image.Pt(x, size.Y+(height-dims[j].Size.Y)/2)).Push(gtx.Ops)
			calls[j].Add(gtx.Ops)
			at.Pop()
			x += dims[j].Size.X + gtx.Dp(row.gap)
		}
		size.X = max(size.X, x)
		size.Y += height
	}
	return layout.Dimensions{Size: size}
}

// buttons is the page with every kind of button: as it is, hovered, on and disabled.
func (g *GalleryPage) buttons() layout.Widget {
	var rows []galleryRow
	add := func(caption string, gap unit.Dp, buttons ...*Button) {
		row := galleryRow{caption: caption, gap: gap}
		for _, b := range buttons {
			row.widgets = append(row.widgets, func(gtx layout.Context) layout.Dimensions { return b.Layout(gtx, g.th) })
		}
		rows = append(rows, row)
	}
	// Open draws a button as hovered.
	add("Plain", galleryGap,
		&Button{Label: "Defaults"}, &Button{Label: "Cancel", Open: true}, &Button{Label: "Apply", Disabled: true},
		&Button{Label: "Add", Icon: icons.Plus})
	add("Primary", galleryGap,
		&Button{Kind: Primary, Label: "Ok"}, &Button{Kind: Primary, Label: "Ok", Open: true},
		&Button{Kind: Primary, Label: "Ok", Disabled: true})
	add("Danger", galleryGap,
		&Button{Kind: Danger, Label: "Delete"}, &Button{Kind: Danger, Label: "Delete", Open: true},
		&Button{Kind: Danger, Label: "Delete", Disabled: true})
	add("Compact", galleryGap,
		&Button{Label: "Cancel", Size: Compact}, &Button{Kind: Primary, Label: "Ok", Size: Compact},
		&Button{Kind: Danger, Label: "Delete", Size: Compact}, &Button{Label: "Add", Icon: icons.Plus, Size: Compact, Open: true},
		&Button{Label: "Apply", Size: Compact, Disabled: true})
	add("Mini", galleryGap,
		&Button{Label: "Rename", Size: Mini}, &Button{Label: "Add", Icon: icons.Plus, Size: Mini, Open: true},
		&Button{Label: "Rename", Size: Mini, Disabled: true}, &Button{Kind: Primary, Label: "Create", Size: Mini},
		&Button{Kind: Danger, Label: "Remove", Size: Mini})
	add("Bar", 2,
		&Button{Kind: Bar, Label: "BTCUSDT"}, &Button{Kind: Bar, Icon: icons.Indicators, Label: "Indicators"},
		&Button{Kind: Bar, Icon: icons.Indicators, Label: "Indicators", Open: true},
		&Button{Kind: Bar, Icon: icons.Calendar, Label: "Go to", On: true},
		&Button{Kind: Bar, Icon: icons.Indicators, Label: "Indicators", Disabled: true},
		&Button{Kind: Bar, Icon: icons.Search}, &Button{Kind: Bar, Icon: icons.Moon, Open: true},
		&Button{Kind: Bar, Icon: icons.Settings, On: true}, &Button{Kind: Bar, Icon: icons.Help, Disabled: true})
	add("Segment", 1,
		&Button{Kind: Segment, Label: "1m"}, &Button{Kind: Segment, Label: "5m", Open: true},
		&Button{Kind: Segment, Label: "15m", On: true}, &Button{Kind: Segment, Label: "1h"},
		&Button{Kind: Segment, Label: "4h", Disabled: true}, &Button{Kind: Segment, Label: "1D"})
	add("Tab", 2,
		&Button{Kind: Tab, Label: "Inputs", On: true}, &Button{Kind: Tab, Label: "Style"},
		&Button{Kind: Tab, Label: "Visibility", Open: true}, &Button{Kind: Tab, Label: "Alerts", Disabled: true})
	add("Toggle", 2,
		&Button{Kind: Toggle, Label: "%"}, &Button{Kind: Toggle, Label: "log", On: true},
		&Button{Kind: Toggle, Label: "auto", Open: true}, &Button{Kind: Toggle, Label: "inv", Disabled: true},
		&Button{Kind: Toggle, Icon: icons.Eye}, &Button{Kind: Toggle, Icon: icons.EyeOff, On: true},
		&Button{Kind: Toggle, Icon: icons.Trash, Open: true}, &Button{Kind: Toggle, Icon: icons.More, Disabled: true})
	add("Underlined", 24,
		&Button{Kind: Underlined, Label: "Inputs", On: true}, &Button{Kind: Underlined, Label: "Style"},
		&Button{Kind: Underlined, Label: "Visibility", Open: true}, &Button{Kind: Underlined, Label: "Alerts", Disabled: true})
	add("Ghost", 4,
		&Button{Kind: Ghost, Icon: icons.Eye}, &Button{Kind: Ghost, Icon: icons.Settings, Open: true},
		&Button{Kind: Ghost, Icon: icons.EyeOff, On: true}, &Button{Kind: Ghost, Icon: icons.Trash, Disabled: true},
		&Button{Kind: Ghost, Icon: icons.Close, Size: Mini}, &Button{Kind: Ghost, Icon: icons.Close, Size: Mini, Open: true},
		&Button{Kind: Ghost, Icon: icons.ChevronDown, Size: Mini, Disabled: true})
	// The drawing column's button: at rest, the armed tool, a group whose flyout is open, a toggle that is
	// on, and one without a strip.
	tool := galleryRow{caption: "Tool button", gap: 0}
	for _, b := range []*ToolButton{
		{Icon: icons.Plus, Tip: Tip{Name: "Cross"}, ArrowTip: Tip{Name: "Cursors"}},
		{Icon: icons.Plus, Tip: Tip{Name: "Cross"}, ArrowTip: Tip{Name: "Cursors"}, Active: true},
		{Icon: icons.Indicators, Tip: Tip{Name: "Trendline"}, ArrowTip: Tip{Name: "Trend tools"}, Open: true},
		{Icon: icons.EyeOff, Tip: Tip{Name: "Show all drawings"}, ArrowTip: Tip{Name: "Hide options"}, On: true},
		{Icon: icons.Trash, Tip: Tip{Name: "Remove objects"}},
	} {
		tool.widgets = append(tool.widgets, func(gtx layout.Context) layout.Dimensions { return b.Layout(gtx, g.th) })
	}
	rows = append(rows, tool)
	return func(gtx layout.Context) layout.Dimensions { return g.rows(gtx, rows) }
}

// form is the fields of an indicator's settings, for two columns.
func (g *GalleryPage) form() []layout.Widget {
	th := g.th
	length, upper, lower := &TextField{Numeric: true}, &TextField{Numeric: true}, &TextField{Numeric: true}
	source := &Select{Options: []string{"Close", "Open", "High", "Low"}, Kind: Plain}
	length.SetText("14")
	upper.SetText("70")
	lower.SetText("30")
	field := func(label string, f *TextField) layout.Widget {
		control := func(gtx layout.Context) layout.Dimensions { return f.Layout(gtx, th, &g.focus) }
		return func(gtx layout.Context) layout.Dimensions { return Field(gtx, th, label, control) }
	}
	pick := func(gtx layout.Context) layout.Dimensions { return source.Layout(gtx, th) }
	return []layout.Widget{
		field("Length", length),
		func(gtx layout.Context) layout.Dimensions { return Field(gtx, th, "Source", pick) },
		field("Upper band", upper), field("Lower band", lower),
	}
}

// textFields is the page with the text fields, and a form in two columns. One that is clicked has the
// focus.
func (g *GalleryPage) textFields() layout.Widget {
	field := func(f *TextField, text string) layout.Widget {
		f.SetText(text)
		return func(gtx layout.Context) layout.Dimensions { return f.Layout(gtx, g.th, &g.focus) }
	}
	form := g.form()
	rows := []galleryRow{
		{"Field", galleryGap, []layout.Widget{
			field(&TextField{Width: 100, Numeric: true}, "14"), field(&TextField{Width: 180, Placeholder: "Name"}, ""),
			field(&TextField{Width: 180}, "My watchlist"),
		}},
		{"Search", galleryGap, []layout.Widget{
			field(&TextField{Width: 280, Size: Search, Placeholder: "BTC, AAPL, EURUSD"}, ""), field(&TextField{Width: 180, Size: Search}, "ETH"),
		}},
		{"Tall", galleryGap, []layout.Widget{
			field(&TextField{Width: 193, Size: Tall, Centered: true, Caps: true}, "4H"),
			field(&TextField{Width: 193, Size: Tall, Centered: true, Caps: true, Invalid: true}, "4X"),
		}},
		{"Compact", galleryGap, []layout.Widget{
			field(&TextField{Width: 180, Size: Compact, Placeholder: "Add symbol"}, ""), field(&TextField{Width: 180, Size: Compact}, "BINANCE:BTCUSDT"),
			field(&TextField{Width: 46, Size: Compact, Centered: true, Placeholder: "7m"}, ""), field(&TextField{Width: 46, Size: Compact, Centered: true}, "2h"),
		}},
		{"Form", galleryGap, []layout.Widget{func(gtx layout.Context) layout.Dimensions {
			gtx.Constraints.Max.X = min(gtx.Constraints.Max.X, gtx.Dp(galleryForm))
			return Grid(gtx, form...)
		}}},
	}
	return func(gtx layout.Context) layout.Dimensions { return g.rows(gtx, rows) }
}

// tips is the page with the tooltips and the toasts as the host draws them, the tooltips for a Mac's keys
// and for the others'. Its last row has a button with a tooltip, and three that each show a toast.
func (g *GalleryPage) tips() layout.Widget {
	tip := func(t Tip, goos string, opacity float32) layout.Widget {
		keys := t.Keys.Parts(goos)
		return func(gtx layout.Context) layout.Dimensions { return g.th.tipCard(gtx, t, keys, opacity) }
	}
	toast := func(s string, kind ToastKind) layout.Widget {
		return func(gtx layout.Context) layout.Dimensions {
			gtx.Constraints.Max.X = min(gtx.Constraints.Max.X, gtx.Dp(toastMaxWidth))
			return g.th.toastCard(gtx, s, kind)
		}
	}
	alt := func(k string) Shortcut { return Shortcut{Mods: key.ModAlt, Key: k} }
	trend := Tip{Name: "Trendline", Keys: alt("T"), Desc: "A straight line between two points you click. Use it to mark the direction prices have been moving in."}
	const added, failed, crossed = "Added Relative Strength Index",
		"Couldn't save: the folder is read-only, so nothing was written and the list is as it was before.",
		"BTCUSDT crossed above 100,000"
	hover := &Button{Kind: Bar, Icon: icons.Calendar, Label: "Go to", Tip: Tip{Name: "Go to", Keys: alt("G")}}
	try := []layout.Widget{func(gtx layout.Context) layout.Dimensions { return hover.Layout(gtx, g.th) }}
	for _, t := range []struct {
		label, text string
		kind        ToastKind
	}{{"Info toast", added, Info}, {"Error toast", failed, Failure}, {"Alert toast", crossed, Alert}} {
		b := &Button{Label: t.label}
		try = append(try, func(gtx layout.Context) layout.Dimensions {
			for b.Clicked(gtx) {
				if h := g.th.Host; h != nil {
					h.Toast(t.text, t.kind)
				}
			}
			return b.Layout(gtx, g.th)
		})
	}
	rows := []galleryRow{
		{"Tooltip", galleryGap, []layout.Widget{
			tip(Tip{Name: "Indicators"}, "darwin", 1), tip(Tip{Name: "Go to", Keys: alt("G")}, "darwin", 1),
			tip(Tip{Name: "Go to", Keys: alt("G")}, "windows", 1),
			tip(Tip{Name: "Symbol search", Hint: "or just start typing"}, "darwin", 1),
		}},
		{"Described", galleryGap, []layout.Widget{
			tip(trend, "darwin", 1),
			tip(Tip{Name: "Magnet", Desc: "Snaps what you draw to the nearest price of a bar."}, "darwin", 1),
		}},
		{"Fading", galleryGap, []layout.Widget{tip(Tip{Name: "Go to", Keys: alt("G")}, "darwin", 0.5)}},
		{"Info", galleryGap, []layout.Widget{toast(added, Info)}},
		{"Error", galleryGap, []layout.Widget{toast(failed, Failure)}},
		{"Alert", galleryGap, []layout.Widget{toast(crossed, Alert)}},
		{"Try them", galleryGap, try},
	}
	return func(gtx layout.Context) layout.Dimensions { return g.rows(gtx, rows) }
}

// icons is the page with every icon, each in a cell of 40 dp: those drawn in a box of 24 in the sizes the
// kit draws them in, and those drawn in a box of 28 (the chart types and the rail's) at 28 dp, the one size
// they are for.
func (g *GalleryPage) icons() layout.Widget {
	cell := func(ic *icons.Icon, size unit.Dp) layout.Widget {
		return func(gtx layout.Context) layout.Dimensions {
			cell := image.Pt(gtx.Dp(40), gtx.Dp(size))
			defer op.Offset(image.Pt((cell.X-gtx.Dp(size))/2, 0)).Push(gtx.Ops).Pop()
			ic.Draw(gtx, size, g.th.Text)
			return layout.Dimensions{Size: cell}
		}
	}
	// A row longer than the page's 900 dp goes on in the row under it, without a caption.
	const perRow = (900 - 2*galleryPad - galleryCaption) / 40
	var rows []galleryRow
	add := func(caption string, widgets []layout.Widget) {
		for len(widgets) > 0 {
			n := min(perRow, len(widgets))
			rows = append(rows, galleryRow{caption: caption, widgets: widgets[:n]})
			caption, widgets = "", widgets[n:]
		}
	}
	for _, size := range []unit.Dp{14, 18, 28} {
		var cells []layout.Widget
		for _, ic := range icons.All() {
			if ic.Box() != 28 {
				cells = append(cells, cell(ic, size))
			}
		}
		add(strconv.Itoa(int(size))+" dp", cells)
	}
	var types []layout.Widget
	for _, ic := range icons.All() {
		if ic.Box() == 28 {
			types = append(types, cell(ic, 28))
		}
	}
	add("28 dp box", types)
	return func(gtx layout.Context) layout.Dimensions { return g.rows(gtx, rows) }
}

// lists is the page with a list in groups and a table. They work: the wheel scrolls them, a click on a
// row selects it, and one on a title sorts by that column.
func (g *GalleryPage) lists() layout.Widget {
	names := []string{
		"QUANT", "Quant Composite", "Regime Filter",
		"MOVING AVERAGES", "Exponential Moving Average (EMA)", "Hull Moving Average (HMA)", "Simple Moving Average (SMA)",
		"MOMENTUM", "Moving Average Convergence Divergence (MACD)", "Relative Strength Index (RSI)", "Stochastic",
	}
	heading := func(i int) bool { return strings.ToUpper(names[i]) == names[i] }
	list := &List{Selected: 4, Heading: heading}
	groups := func(gtx layout.Context) layout.Dimensions {
		for {
			i, ok := list.Clicked(gtx)
			if !ok {
				break
			}
			list.Selected = i
		}
		gtx.Constraints = layout.Constraints{Max: image.Pt(gtx.Dp(300), gtx.Dp(252))}
		return list.Layout(gtx, g.th, len(names), func(gtx layout.Context, i int, _ RowState) layout.Dimensions {
			if heading(i) {
				return ListGroup(gtx, g.th, names[i], g.th.Muted)
			}
			meta := "own pane"
			if i > 3 && i < 7 {
				meta = "on price"
			}
			return ListItem(gtx, g.th, names[i], meta)
		})
	}

	type quote struct {
		symbol, last, change string
		price, percent       float64
	}
	quotes := []quote{
		{"BTCUSDT", "67,000.50", "+1.23%", 67000.5, 1.23}, {"ETHUSDT", "3,512.08", "-0.50%", 3512.08, -0.5},
		{"SOLUSDT", "171.45", "+4.87%", 171.45, 4.87}, {"AAPL", "228.12", "+0.31%", 228.12, 0.31},
		{"NVDA", "124.96", "-2.08%", 124.96, -2.08}, {"SPY", "571.30", "+0.12%", 571.3, 0.12},
		{"QQQ", "489.77", "-0.04%", 489.77, -0.04}, {"EURUSD", "1.0842", "-0.11%", 1.0842, -0.11},
		{"GBPUSD", "1.2967", "+0.06%", 1.2967, 0.06}, {"XRPUSDT", "0.5312", "+0.94%", 0.5312, 0.94},
	}
	table := &Table{
		Cols:   []Col{{Title: "Symbol"}, {Title: "Last", Width: 88, Right: true}, {Title: "Chg%", Width: 72, Right: true}},
		Header: true, SortBy: -1, List: List{Selected: 2},
	}
	g.table = table
	prices := func(gtx layout.Context) layout.Dimensions {
		for {
			c, ok := table.SortClicked(gtx)
			if !ok {
				break
			}
			table.SortBy, table.Desc = c, table.SortBy != c || !table.Desc
			// The selection stays with its symbol.
			selected := ""
			if table.Selected >= 0 && table.Selected < len(quotes) {
				selected = quotes[table.Selected].symbol
			}
			slices.SortStableFunc(quotes, func(a, b quote) int {
				if table.Desc {
					a, b = b, a
				}
				switch c {
				case 0:
					return cmp.Compare(a.symbol, b.symbol)
				case 1:
					return cmp.Compare(a.price, b.price)
				}
				return cmp.Compare(a.percent, b.percent)
			})
			table.Selected = slices.IndexFunc(quotes, func(q quote) bool { return q.symbol == selected })
		}
		for {
			i, ok := table.Clicked(gtx)
			if !ok {
				break
			}
			table.Selected = i
		}
		gtx.Constraints = layout.Constraints{Max: image.Pt(gtx.Dp(300), gtx.Dp(252))}
		return table.Layout(gtx, g.th, len(quotes), func(gtx layout.Context, row, col int, _ RowState) layout.Dimensions {
			q := &quotes[row]
			switch col {
			case 0:
				return g.th.Label(gtx, q.symbol, Roomy, g.th.Text)
			case 1:
				return g.th.Label(gtx, q.last, Roomy, g.th.Text)
			}
			colour := g.th.Up
			if q.percent < 0 {
				colour = g.th.Down
			}
			return g.th.Label(gtx, q.change, Roomy, colour)
		})
	}
	rows := []galleryRow{{"List, table", 24, []layout.Widget{groups, prices}}}
	return func(gtx layout.Context) layout.Dimensions { return g.rows(gtx, rows) }
}

// menus is the page with the menus. A right-click menu drawn open is first; under it a button opens one below
// itself, with a header, a ticked row, a picked row and shortcuts, and the select beside it a list. The second column has menus as they are drawn
// when open, with the pointer on a row: one with stars, one with icons and one with switches. Under them are
// the selects of a form and switches on their own.
func (g *GalleryPage) menus() layout.Widget {
	menu := func(m *Menu, hot int) layout.Widget {
		m.sync()
		m.hot = hot // as with the pointer on that row
		return func(gtx layout.Context) layout.Dimensions { return m.card(gtx, g.th, "darwin", nil) }
	}
	cmd := func(k string) Shortcut { return Shortcut{Mods: key.ModShortcut, Key: k} }
	plain := &Menu{Items: []MenuItem{
		{Label: "Reset chart view", Keys: Shortcut{Mods: key.ModAlt, Key: "R"}}, {Label: "Copy price", Keys: cmd("C")},
		{Label: "Paste", Keys: cmd("V"), Disabled: true}, {},
		{Label: "Lock vertical cursor line", Checked: true}, {Label: "Show countdown"},
		{Header: "Scale"}, {Label: "Regular"}, {Label: "Logarithmic", Picked: true}, {Label: "Settings…"},
	}}
	view := &Button{Kind: Bar, Label: "View", Tip: Tip{Name: "What the chart shows"}}
	opener := func(gtx layout.Context) layout.Dimensions {
		h := g.th.Host
		if h != nil {
			for view.Clicked(gtx) {
				if plain.IsOpen(h) {
					plain.Close(h)
					continue
				}
				plain.Open(h, view)
			}
			for {
				if _, ok := plain.Picked(gtx); !ok {
					break
				}
			}
		}
		view.Open = plain.IsOpen(h)
		return view.Layout(gtx, g.th)
	}
	pick := &Menu{MinWidth: 196, Items: []MenuItem{
		{Header: "Minutes"}, {Label: "1 minute", Trailing: TrailingStar}, {Label: "5 minutes", Trailing: TrailingStar, On: true},
		{Header: "Hours"}, {Label: "1 hour", Trailing: TrailingStar, On: true, Picked: true}, {Label: "4 hours", Trailing: TrailingStar},
	}}
	main := &Menu{Flyout: true, MinWidth: 260, Items: []MenuItem{
		{Label: "Help", Icon: icons.Help}, {},
		{Label: "Dark theme", Icon: icons.Moon, Trailing: TrailingSwitch, On: true},
		{Label: "Drawings panel", Icon: icons.Indicators, Trailing: TrailingSwitch},
	}}
	types := &Menu{Items: []MenuItem{
		{Label: "Bars", Icon: icons.Indicators}, {Label: "Candles", Icon: icons.Indicators, Picked: true},
		{Label: "Hollow candles", Icon: icons.Indicators}, {}, {Label: "Line", Icon: icons.Indicators},
		{Label: "Renko", Icon: icons.Indicators, Disabled: true},
	}}
	// A right-click menu as the price scale's (measurements 10 and 30.9): ticks, a pick-one group with the same
	// mark, and a row with a submenu.
	alt := func(k string) Shortcut { return Shortcut{Mods: key.ModAlt, Key: k} }
	context := &Menu{Context: true, MinWidth: 255, Items: []MenuItem{
		{Label: "Auto (fits data to screen)", Checked: true}, {Label: "Invert scale", Keys: alt("I")}, {},
		{Label: "Regular", Radio: true}, {Label: "Logarithmic", Keys: alt("L"), Radio: true, Checked: true}, {},
		{Label: "Time zone", Sub: []MenuItem{{Label: "UTC", Radio: true, Checked: true}}},
	}}
	sel := func(s *Select) layout.Widget {
		return func(gtx layout.Context) layout.Dimensions { return s.Layout(gtx, g.th) }
	}
	options := []string{"Candles", "Bars", "Line"}
	// The right-click menu is above the button, whose menu opens down over what is under it.
	left := []galleryRow{
		{"Right click", 24, []layout.Widget{menu(context, 6)}},
		{"Opens one", 2, []layout.Widget{opener, sel(&Select{Options: options, Kind: Bar})}},
	}
	toggle := func(s *Switch) layout.Widget {
		return func(gtx layout.Context) layout.Dimensions {
			s.Changed(gtx)
			return s.Layout(gtx, g.th)
		}
	}
	right := []galleryRow{
		{"Drawn open", 24, []layout.Widget{menu(pick, 1), menu(types, 2)}},
		{"Main menu", 24, []layout.Widget{menu(main, 2)}},
		{"Select", galleryGap, []layout.Widget{
			sel(&Select{Options: options, Value: 1}), sel(&Select{Options: options, Width: 140}),
			sel(&Select{Options: options, Disabled: true}),
		}},
		{"Switch", galleryGap, []layout.Widget{
			toggle(&Switch{Label: "Off"}), toggle(&Switch{Label: "On", On: true}),
			toggle(&Switch{Label: "Off, disabled", Disabled: true}), toggle(&Switch{Label: "On, disabled", On: true, Disabled: true}),
		}},
	}
	return func(gtx layout.Context) layout.Dimensions { return g.columns(gtx, left, right) }
}

// columns lays two lists of rows out beside each other.
func (g *GalleryPage) columns(gtx layout.Context, left, right []galleryRow) layout.Dimensions {
	l := g.rows(gtx, left).Size
	x := gtx.Dp(galleryColumn)
	rgtx := gtx
	rgtx.Constraints.Max.X = max(0, gtx.Constraints.Max.X-x)
	at := op.Offset(image.Pt(x, 0)).Push(gtx.Ops)
	r := g.rows(rgtx, right).Size
	at.Pop()
	return layout.Dimensions{Size: image.Pt(max(l.X, x+r.X), max(l.Y, r.Y))}
}

// flyout is the page with a toolbar's buttons below each other. The second opens a flyout to its right:
// six rows in two sections, with icons and shortcuts. Each button and some rows have a tooltip.
func (g *GalleryPage) flyout() layout.Widget {
	alt := func(k string) Shortcut { return Shortcut{Mods: key.ModAlt, Key: k} }
	menu := &Menu{Flyout: true, Items: []MenuItem{
		{Header: "Lines"},
		{Label: "Trendline", Icon: icons.Indicators, Keys: alt("T"), Tip: Tip{Name: "Trendline", Keys: alt("T"), Desc: "A straight line between two points you click."}},
		{Label: "Ray", Icon: icons.Indicators, Tip: Tip{Name: "Ray", Desc: "A line that starts at one point and goes on through a second one to the edge of the chart."}},
		{Label: "Horizontal line", Icon: icons.Indicators, Keys: alt("H")},
		{Label: "Vertical line", Icon: icons.Indicators, Keys: alt("V")},
		{Header: "Channels"},
		{Label: "Parallel channel", Icon: icons.Indicators},
		{Label: "Regression trend", Icon: icons.Indicators, Disabled: true},
	}}
	tools := []*Button{
		{Kind: Bar, Icon: icons.Plus, Tip: Tip{Name: "Cross", Side: RightOf}},
		{Kind: Bar, Icon: icons.Indicators, Tip: Tip{Name: "Trendline", Keys: alt("T"), Side: RightOf, Desc: "A straight line between two points you click."}},
		{Kind: Bar, Icon: icons.Search, Tip: Tip{Name: "Zoom in", Side: RightOf}},
		{Kind: Bar, Icon: icons.Trash, Tip: Tip{Name: "Remove objects", Side: RightOf}},
	}
	lines := tools[1]
	return func(gtx layout.Context) layout.Dimensions {
		h := g.th.Host
		if h != nil {
			for lines.Clicked(gtx) {
				if menu.IsOpen(h) {
					menu.Close(h)
					continue
				}
				menu.Open(h, lines)
			}
			for {
				if _, ok := menu.Picked(gtx); !ok {
					break
				}
			}
		}
		lines.Open = menu.IsOpen(h)
		bgtx := gtx
		bgtx.Constraints.Min = image.Point{}
		size := image.Point{}
		for i, b := range tools {
			if i > 0 {
				size.Y += gtx.Dp(2)
			}
			at := op.Offset(image.Pt(0, size.Y)).Push(gtx.Ops)
			d := b.Layout(bgtx, g.th).Size
			at.Pop()
			size = image.Pt(max(size.X, d.X), size.Y+d.Y)
		}
		return layout.Dimensions{Size: size}
	}
}

// dialogs is the page with dialogs as they are drawn when open, on the window's background instead of a
// scrim: one with tabs over a form, and a short one that asks a question. Their tabs, fields and buttons
// work; nothing closes them. The buttons under them open the same two over the window, where Cancel, the
// main button, Esc and a press beside them close them.
func (g *GalleryPage) dialogs() layout.Widget {
	th := g.th
	settings := func() *Dialog {
		tabs := &Tabs{Labels: []string{"Inputs", "Style", "Visibility"}}
		fields := g.form()
		defaults := &Select{Options: []string{"Defaults", "Reset settings", "Save as default"}, Kind: Plain, Width: 100}
		ok := &Button{Kind: Primary, Label: "Ok"}
		return &Dialog{
			Title:   "Relative Strength Index",
			NoScrim: true, // as tradingview.com's indicator settings
			Body: func(gtx layout.Context) layout.Dimensions {
				tabs.Changed(gtx)
				bar := tabs.Layout(gtx, th).Size
				gap := gtx.Dp(16)
				defer op.Offset(image.Pt(0, bar.Y+gap)).Push(gtx.Ops).Pop()
				if tabs.Selected != 0 {
					return layout.Dimensions{Size: image.Pt(bar.X, bar.Y+gap+th.Label(gtx, "Nothing to set here.", Small, th.Muted).Size.Y)}
				}
				return layout.Dimensions{Size: image.Pt(bar.X, bar.Y+gap+Grid(gtx, fields...).Size.Y)}
			},
			Foot:    []*Button{{Label: "Cancel"}, ok},
			Default: ok,
			Left:    func(gtx layout.Context) layout.Dimensions { return defaults.Layout(gtx, th) },
		}
	}
	ask := func() *Dialog {
		return &Dialog{
			Title: "Delete list",
			Width: 248,
			Body: func(gtx layout.Context) layout.Dimensions {
				return th.Wrapped(gtx, "Delete the list Crypto and its 12 symbols? This can't be undone.", Body, th.Text)
			},
			Foot: []*Button{{Label: "Cancel"}, {Kind: Danger, Label: "Delete"}},
		}
	}
	card := func(d *Dialog) layout.Widget {
		d.NoScrim = true // drawn on the window's background
		return func(gtx layout.Context) layout.Dimensions {
			return d.card(gtx, th, min(gtx.Dp(d.width()), gtx.Constraints.Max.X), 1<<20)
		}
	}
	opens := func(label string, d *Dialog) layout.Widget {
		b := &Button{Label: label}
		return func(gtx layout.Context) layout.Dimensions {
			if h := th.Host; h != nil {
				for b.Clicked(gtx) {
					d.Open(h, b)
				}
				for _, f := range d.Foot {
					for f.Clicked(gtx) {
						d.Close(h)
					}
				}
			}
			return b.Layout(gtx, th)
		}
	}
	rows := []galleryRow{
		{"Dialog", 24, []layout.Widget{card(settings()), card(ask())}},
		{"Opens one", galleryGap, []layout.Widget{opens("Indicator settings…", settings()), opens("Delete list…", ask())}},
	}
	return func(gtx layout.Context) layout.Dimensions { return g.rows(gtx, rows) }
}

// styles is the page of what changes a drawing's look: the selected drawing's floating card with three
// buttons, the opacity slider at half and a plain slider, and a line's colour button that opens the colour
// popup with its lower half, Line's thickness and style and one own colour.
func (g *GalleryPage) styles() layout.Widget {
	th := g.th
	card := &Floating{}
	buttons := []*Area{{Button: Button{Label: "Settings"}}, {Button: Button{Label: "Lock"}}, {Button: Button{Label: "Remove"}}}
	icons3 := []*icons.Icon{icons.Gear, icons.Lock, icons.Bin}
	card.Content = func(gtx layout.Context) layout.Dimensions {
		for i, a := range buttons {
			at := op.Offset(image.Pt(i*gtx.Dp(38), 0)).Push(gtx.Ops)
			if a.Hovered() {
				Fill(gtx, image.Rect(gtx.Dp(2), gtx.Dp(2), gtx.Dp(36), gtx.Dp(36)), gtx.Dp(6), th.Hover)
			}
			ic := op.Offset(image.Pt(gtx.Dp(5), gtx.Dp(5))).Push(gtx.Ops)
			icons3[i].Draw(gtx, 28, th.Text)
			ic.Pop()
			a.Tip = Tip{Name: a.Label, Side: Above}
			a.Layout(gtx, th, image.Pt(gtx.Dp(38), gtx.Dp(38)), 6)
			at.Pop()
		}
		return layout.Dimensions{Size: image.Pt(len(buttons)*gtx.Dp(38), gtx.Dp(38))}
	}
	red := color.NRGBA{0xf2, 0x36, 0x45, 0xff}
	opacity := &Slider{Value: 0.5, Color: &red, Label: "Opacity"}
	plain := &Slider{Value: 0.3, Label: "Plain"}
	palette := &Palette{Value: color.NRGBA{0x29, 0x62, 0xff, 0xff}, Opacity: true, Alpha: 128, Line: true, Width: 2,
		Custom: []color.NRGBA{{0xff, 0x88, 0x00, 0xff}}}
	swatch := &Button{Label: "Line color"}
	return func(gtx layout.Context) layout.Dimensions {
		if h := th.Host; h != nil {
			for swatch.Clicked(gtx) {
				palette.Open(h, swatch)
			}
			for {
				if _, ok := palette.Picked(gtx); !ok {
					break
				}
			}
			swatch.Open = palette.IsOpen(h)
		}
		// The card's place and the rectangle it is kept in are its owner's: here the page's top left corner.
		card.Layout(gtx, th, image.Point{}, image.Rectangle{Max: image.Pt(gtx.Dp(400), gtx.Dp(38))})
		y := gtx.Dp(38) + gtx.Dp(3*galleryGap)
		at := op.Offset(image.Pt(0, y)).Push(gtx.Ops)
		opacity.Layout(gtx, th, 169)
		at.Pop()
		at = op.Offset(image.Pt(gtx.Dp(169)+gtx.Dp(3*galleryGap), y)).Push(gtx.Ops)
		plain.Layout(gtx, th, 169)
		at.Pop()
		y += gtx.Dp(12) + gtx.Dp(3*galleryGap)
		at = op.Offset(image.Pt(0, y)).Push(gtx.Ops)
		bgtx := gtx
		bgtx.Constraints.Min = image.Point{}
		SwatchLine(bgtx, th, swatch, palette.Value, 2)
		at.Pop()
		y += gtx.Dp(34)
		return layout.Dimensions{Size: image.Pt(gtx.Dp(400), y)}
	}
}

// trees is the page of the tree and the code editor. The tree has a pane with the chart's series, selected,
// a study that is hidden, with its eye crossed and its name muted, and a drawing that is locked; a click
// selects a row. The editor has a small indicator's file with a line marked as an error's.
func (g *GalleryPage) trees() layout.Widget {
	icon := func(ic *icons.Icon, size unit.Dp) func(layout.Context, color.NRGBA) {
		return func(gtx layout.Context, c color.NRGBA) {
			in := gtx.Dp((TreeIconBox - size) / 2)
			if size == TreeButtonIcon {
				in = 0
			}
			defer op.Offset(image.Pt(in, in)).Push(gtx.Ops).Pop()
			ic.Draw(gtx, size, c)
		}
	}
	eye := TreeButton{ID: "hide", Icon: icon(icons.Eye, TreeButtonIcon), Tip: "Hide"}
	shown := TreeButton{ID: "hide", Icon: icon(icons.EyeOff, TreeButtonIcon), Tip: "Show", On: true}
	lock := TreeButton{ID: "lock", Icon: icon(icons.Lock, TreeButtonIcon), Tip: "Unlock", On: true}
	bin := TreeButton{ID: TreeRemove, Icon: icon(icons.Trash, TreeButtonIcon), Tip: "Remove"}
	rows := []TreeRow{
		{ID: "pane", Text: "Main pane"},
		{ID: "series", Depth: 1, Icon: icon(icons.TypeCandles, 24), Text: "AAPL, 1D", Bold: true, Selected: true, Buttons: []TreeButton{eye}},
		{ID: "vol", Depth: 1, Icon: icon(icons.Indicators, 24), Text: "Vol", Dim: true, Buttons: []TreeButton{shown, bin}},
		{ID: "line", Depth: 1, Icon: icon(icons.ToolTrend, 24), Text: "Trend line", Buttons: []TreeButton{eye, lock, bin}},
		{ID: "pane2", Text: "Pane 2"},
		{ID: "rsi", Depth: 1, Icon: icon(icons.Indicators, 24), Text: "RSI", Hint: "14", Buttons: []TreeButton{eye, bin}},
	}
	tree := &Tree{}
	treeW := func(gtx layout.Context) layout.Dimensions {
		for _, e := range tree.Events() {
			if e.Kind == TreeSelect {
				for i := range rows {
					rows[i].Selected = rows[i].ID == e.Row
				}
			}
		}
		gtx.Constraints = layout.Exact(image.Pt(gtx.Dp(300), gtx.Dp(unit.Dp(len(rows)*TreeRowHeight))))
		return tree.Layout(gtx, g.th, rows)
	}
	code := &CodeEditor{Focus: &g.focus}
	code.SetText("// A moving average of the close.\nexport default {\n  id: 'my-sma', name: `My ${'SMA'}`,\n  inputs: [{ id: 'length', default: 14 }],\n  compute(bars, { length }) {\n    const out = bars.map((b) => b.close / 2 ** 0)\n    return /sma/i.test(this.id) ? out : nul\n  },\n}")
	code.Mark(7)
	codeW := func(gtx layout.Context) layout.Dimensions {
		gtx.Constraints = layout.Exact(image.Pt(gtx.Dp(460), gtx.Dp(unit.Dp(len(rows)*TreeRowHeight))))
		return code.Layout(gtx, g.th)
	}
	list := []galleryRow{{"Tree, code", 24, []layout.Widget{treeW, codeW}}}
	return func(gtx layout.Context) layout.Dimensions { return g.rows(gtx, list) }
}
