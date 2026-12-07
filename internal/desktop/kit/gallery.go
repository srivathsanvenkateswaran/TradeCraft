package kit

import (
	"cmp"
	"image"
	"slices"
	"strings"

	"gioui.org/io/key"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/paint"
	"gioui.org/unit"

	"tradecraft/internal/desktop/icons"
)

// GalleryPage shows the kit's widgets in their states, one section for each, to look at them and to draw
// the golden images from.
type GalleryPage struct {
	th       *Theme
	focus    FocusSet
	sections []gallerySection
	table    *Table // the one of the lists' section

	calls []op.CallOp // a row's widgets, for rows
	dims  []layout.Dimensions
}

type gallerySection struct {
	name   string
	layout layout.Widget
}

// Lengths of the page, in dp.
const (
	galleryPad     = 16 // around the page
	galleryGap     = 8  // between the widgets of a row, and between rows
	galleryCaption = 76 // the column with the rows' names
	gallerySpace   = 20 // above a section's name
)

// Gallery is a page with every widget of the kit, drawn with th.
func Gallery(th *Theme) *GalleryPage {
	g := &GalleryPage{th: th}
	g.sections = append(g.sections, gallerySection{"Buttons", g.buttons()}, gallerySection{"Text fields", g.textFields()},
		gallerySection{"Tooltips", g.tooltips()}, gallerySection{"Toasts", g.toasts()},
		gallerySection{"Menus and selects", g.menus()})
	g.sections = append(g.sections, gallerySection{"Lists", g.lists()})
	g.sections = append(g.sections, gallerySection{"Dialogs, tabs and forms", g.dialogs()})
	return g
}

// Layout draws the page on the window's background, from the top left corner.
func (g *GalleryPage) Layout(gtx layout.Context) layout.Dimensions {
	th := g.th
	paint.Fill(gtx.Ops, th.Bg)
	pad := gtx.Dp(galleryPad)
	inner := gtx
	inner.Constraints = layout.Constraints{Max: image.Pt(max(0, gtx.Constraints.Max.X-2*pad), 1<<20)}
	y := pad
	for i, s := range g.sections {
		if i > 0 {
			y += gtx.Dp(gallerySpace)
		}
		at := op.Offset(image.Pt(pad, y)).Push(gtx.Ops)
		y += th.Label(inner, s.name, Strong, th.Text).Size.Y + gtx.Dp(galleryGap)
		at.Pop()
		at = op.Offset(image.Pt(pad, y)).Push(gtx.Ops)
		y += s.layout(inner).Size.Y
		at.Pop()
	}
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

// buttons is the section with every kind of button: as it is, hovered, on and disabled.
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
		&Button{Label: "Add", Icon: icons.Plus}, &Button{Label: "Rename", Small: true},
		&Button{Label: "Add", Icon: icons.Plus, Small: true, Open: true}, &Button{Label: "Rename", Small: true, Disabled: true})
	add("Primary", galleryGap,
		&Button{Kind: Primary, Label: "Ok"}, &Button{Kind: Primary, Label: "Ok", Open: true},
		&Button{Kind: Primary, Label: "Ok", Disabled: true}, &Button{Kind: Primary, Label: "Create", Small: true})
	add("Danger", galleryGap,
		&Button{Kind: Danger, Label: "Delete"}, &Button{Kind: Danger, Label: "Delete", Open: true},
		&Button{Kind: Danger, Label: "Delete", Disabled: true}, &Button{Kind: Danger, Label: "Remove", Small: true})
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
	add("Large", galleryGap,
		&Button{Label: "Cancel", Large: true}, &Button{Kind: Primary, Label: "Ok", Large: true},
		&Button{Label: "Defaults", Large: true, Open: true}, &Button{Kind: Danger, Label: "Delete", Large: true},
		&Button{Kind: Primary, Label: "Ok", Large: true, Disabled: true}, &Button{Kind: Bar, Icon: icons.Close, Large: true},
		&Button{Kind: Bar, Icon: icons.Close, Large: true, Open: true})
	add("Underlined", 24,
		&Button{Kind: Underlined, Label: "Inputs", On: true}, &Button{Kind: Underlined, Label: "Style"},
		&Button{Kind: Underlined, Label: "Visibility", Open: true}, &Button{Kind: Underlined, Label: "Alerts", Disabled: true})
	add("Ghost", 4,
		&Button{Kind: Ghost, Icon: icons.Eye}, &Button{Kind: Ghost, Icon: icons.Settings, Open: true},
		&Button{Kind: Ghost, Icon: icons.EyeOff, On: true}, &Button{Kind: Ghost, Icon: icons.Trash, Disabled: true},
		&Button{Kind: Ghost, Icon: icons.Close, Small: true}, &Button{Kind: Ghost, Icon: icons.Close, Small: true, Open: true},
		&Button{Kind: Ghost, Icon: icons.ChevronDown, Small: true, Disabled: true})
	return func(gtx layout.Context) layout.Dimensions { return g.rows(gtx, rows) }
}

// textFields is the section with the text fields. One that is clicked has the focus.
func (g *GalleryPage) textFields() layout.Widget {
	field := func(f *TextField, text string) layout.Widget {
		f.SetText(text)
		return func(gtx layout.Context) layout.Dimensions { return f.Layout(gtx, g.th, &g.focus) }
	}
	rows := []galleryRow{
		{"Field", galleryGap, []layout.Widget{
			field(&TextField{Width: 180, Placeholder: "Add symbol"}, ""), field(&TextField{Width: 180}, "BINANCE:BTCUSDT"),
		}},
		{"Big", galleryGap, []layout.Widget{
			field(&TextField{Width: 280, Big: true, Placeholder: "BTC, AAPL, EURUSD"}, ""), field(&TextField{Width: 180, Big: true}, "ETH"),
		}},
		{"Centred", galleryGap, []layout.Widget{
			field(&TextField{Width: 46, Centered: true, Placeholder: "7m"}, ""), field(&TextField{Width: 46, Centered: true}, "2h"),
		}},
		{"Numeric", galleryGap, []layout.Widget{field(&TextField{Width: 100, Numeric: true}, "14")}},
		{"Large", galleryGap, []layout.Widget{
			field(&TextField{Width: 100, Large: true, Numeric: true}, "14"), field(&TextField{Width: 180, Large: true, Placeholder: "Name"}, ""),
		}},
	}
	return func(gtx layout.Context) layout.Dimensions { return g.rows(gtx, rows) }
}

// tooltips is the section with the tooltips as the host draws them, for a Mac's keys and for the others'.
func (g *GalleryPage) tooltips() layout.Widget {
	tip := func(t Tip, goos string, opacity float32) layout.Widget {
		keys := t.Keys.Label(goos)
		if t.Hint != "" {
			keys = t.Hint
		}
		return func(gtx layout.Context) layout.Dimensions { return g.th.tipCard(gtx, t, keys, opacity) }
	}
	alt := func(k string) Shortcut { return Shortcut{Mods: key.ModAlt, Key: k} }
	trend := Tip{Name: "Trendline", Keys: alt("T"), Desc: "A straight line between two points you click. Use it to mark the direction prices have been moving in."}
	rows := []galleryRow{
		{"Name", galleryGap, []layout.Widget{
			tip(Tip{Name: "Indicators"}, "darwin", 1), tip(Tip{Name: "Go to", Keys: alt("G")}, "darwin", 1),
			tip(Tip{Name: "Go to", Keys: alt("G")}, "windows", 1),
			tip(Tip{Name: "Symbol search", Hint: "or just start typing"}, "darwin", 1),
		}},
		{"Described", galleryGap, []layout.Widget{
			tip(trend, "darwin", 1),
			tip(Tip{Name: "Magnet", Desc: "Snaps what you draw to the nearest price of a bar."}, "darwin", 1),
		}},
		{"Fading", galleryGap, []layout.Widget{tip(Tip{Name: "Go to", Keys: alt("G")}, "darwin", 0.5)}},
	}
	return func(gtx layout.Context) layout.Dimensions { return g.rows(gtx, rows) }
}

// toasts is the section with a toast of each kind.
func (g *GalleryPage) toasts() layout.Widget {
	toast := func(s string, kind ToastKind) layout.Widget {
		return func(gtx layout.Context) layout.Dimensions {
			gtx.Constraints.Max.X = min(gtx.Constraints.Max.X, gtx.Dp(toastMaxWidth))
			return g.th.toastCard(gtx, s, kind)
		}
	}
	rows := []galleryRow{
		{"Info", galleryGap, []layout.Widget{toast("Added Relative Strength Index", Info)}},
		{"Error", galleryGap, []layout.Widget{toast("Couldn't save: the folder is read-only, so nothing was written and the list is as it was before.", Error)}},
		{"Alert", galleryGap, []layout.Widget{toast("BTCUSDT crossed above 100,000", Alert)}},
	}
	return func(gtx layout.Context) layout.Dimensions { return g.rows(gtx, rows) }
}

// lists is the section with a list in groups and a table. They work: the wheel scrolls them, a click on a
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
				return g.th.Label(gtx, q.symbol, Small, g.th.Text)
			case 1:
				return g.th.Label(gtx, q.last, Small, g.th.Text)
			}
			colour := g.th.Up
			if q.percent < 0 {
				colour = g.th.Down
			}
			return g.th.Label(gtx, q.change, Small, colour)
		})
	}
	rows := []galleryRow{{"List, table", 24, []layout.Widget{groups, prices}}}
	return func(gtx layout.Context) layout.Dimensions { return g.rows(gtx, rows) }
}

// menus is the section with the menus as they are drawn when open, and the selects that open one.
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
		{Header: "Scale"}, {Label: "Logarithmic", Checked: true}, {Label: "Settings…"},
	}}
	pick := &Menu{Items: []MenuItem{{Label: "1 minute"}, {Label: "5 minutes"}, {Label: "1 hour", Picked: true}, {Label: "1 day"}}, MinW: 140}
	types := &Menu{Items: []MenuItem{
		{Label: "Bars", Icon: icons.Indicators}, {Label: "Candles", Icon: icons.Indicators, Picked: true},
		{Label: "Hollow candles", Icon: icons.Indicators}, {}, {Label: "Line", Icon: icons.Indicators},
		{Label: "Renko", Icon: icons.Indicators, Disabled: true},
	}}
	flyout := &Menu{Flyout: true, Items: []MenuItem{
		{Header: "Lines"}, {Label: "Trendline", Icon: icons.Indicators, Keys: Shortcut{Mods: key.ModAlt, Key: "T"}},
		{Label: "Ray", Icon: icons.Indicators}, {Label: "Horizontal line", Icon: icons.Indicators, Keys: Shortcut{Mods: key.ModAlt, Key: "H"}},
		{Header: "Channels"}, {Label: "Parallel channel", Icon: icons.Indicators},
	}}
	sel := func(s *Select) layout.Widget {
		return func(gtx layout.Context) layout.Dimensions { return s.Layout(gtx, g.th) }
	}
	options := []string{"Candles", "Bars", "Line"}
	rows := []galleryRow{
		{"Menu", 24, []layout.Widget{menu(plain, 1), menu(pick, 1)}},
		{"With icons", 24, []layout.Widget{menu(types, 2), menu(flyout, 2)}},
		{"Select", galleryGap, []layout.Widget{
			sel(&Select{Options: options, Kind: Bar}), sel(&Select{Options: options, Value: 1}),
			sel(&Select{Options: options, Width: 140}), sel(&Select{Options: options, Disabled: true}),
		}},
	}
	return func(gtx layout.Context) layout.Dimensions { return g.rows(gtx, rows) }
}

// dialogs is the section with dialogs as they are drawn when open, on the window's background instead of a
// scrim: one with tabs over a form, and a short one that asks a question. Their tabs, fields and buttons
// work; nothing closes them.
func (g *GalleryPage) dialogs() layout.Widget {
	th := g.th
	tabs := &Tabs{Labels: []string{"Inputs", "Style", "Visibility"}}
	length, source := &TextField{Numeric: true, Large: true}, &Select{Options: []string{"Close", "Open", "High", "Low"}, Kind: Plain, Large: true}
	upper, lower := &TextField{Numeric: true, Large: true}, &TextField{Numeric: true, Large: true}
	length.SetText("14")
	upper.SetText("70")
	lower.SetText("30")
	field := func(label string, f *TextField) layout.Widget {
		control := func(gtx layout.Context) layout.Dimensions { return f.Layout(gtx, th, &g.focus) }
		return func(gtx layout.Context) layout.Dimensions { return Field(gtx, th, label, control) }
	}
	pick := func(gtx layout.Context) layout.Dimensions { return source.Layout(gtx, th) }
	fields := []layout.Widget{
		field("Length", length),
		func(gtx layout.Context) layout.Dimensions { return Field(gtx, th, "Source", pick) },
		field("Upper band", upper), field("Lower band", lower),
	}
	defaults := &Select{Options: []string{"Defaults", "Reset settings", "Save as default"}, Kind: Plain, Large: true, Width: 100}
	settings := &Dialog{
		Title: "Relative Strength Index",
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
		Foot: []*Button{{Label: "Cancel"}, {Kind: Primary, Label: "Ok"}},
		Left: func(gtx layout.Context) layout.Dimensions { return defaults.Layout(gtx, th) },
	}
	ask := &Dialog{
		Title: "Delete list",
		Body: func(gtx layout.Context) layout.Dimensions {
			return th.Wrapped(gtx, "Delete the list Crypto and its 12 symbols? This can't be undone.", Body, th.Text)
		},
		Foot: []*Button{{Label: "Cancel"}, {Kind: Danger, Label: "Delete"}},
	}
	card := func(d *Dialog, width unit.Dp) layout.Widget {
		return func(gtx layout.Context) layout.Dimensions {
			return d.card(gtx, th, min(gtx.Dp(width), gtx.Constraints.Max.X), 1<<20, th.Bg)
		}
	}
	rows := []galleryRow{{"Dialog", 24, []layout.Widget{card(settings, dialogWidth), card(ask, 248)}}}
	return func(gtx layout.Context) layout.Dimensions { return g.rows(gtx, rows) }
}
