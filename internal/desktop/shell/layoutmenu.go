package shell

import (
	"image"
	"image/color"
	"strconv"

	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
	"gioui.org/unit"

	"tradecraft/internal/desktop/icons"
	"tradecraft/internal/desktop/kit"
	"tradecraft/internal/desktop/layouts"
	"tradecraft/internal/desktop/theme"
	"tradecraft/internal/state"
)

// The Layout setup button and its menu, measured on tradingview.com (measurements 31.1 to 31.3), in dp.
const (
	layoutButtonWidth = 38
	// A grid's picture is drawn in an icon box of gridIcon; the picture is 21 × 19, or 19 × 17 for a small
	// grid, and its outline one inside that.
	gridIcon = 21

	gridMenuWidth    = 428
	gridMenuRadius   = 10
	gridMenuPad      = 12 // at the card's sides
	gridMenuTop      = 13 // from the card's top to the first row's
	gridRowHeight    = 28 // a row of grids, with a pixel of padding on top
	gridRowStep      = 41 // from a row's top to the next: the row, 6, the line, 6
	gridCountWidth   = 18 // the column with the chart count
	gridButtonW      = 29
	gridButtonH      = 27
	gridButtonGap    = 10
	gridButtonRadius = 4
	gridButtonPad    = 4
	gridSyncGap      = 8  // between the last row of grids and the sync header
	gridSyncHeader   = 36 // "Sync in layout", padding 10 12
	gridSyncRow      = 32 // a sync row, padding 5 12
	gridSyncBottom   = 10 // under the last sync row
	gridInfoSize     = 18 // the hint's icon
	gridInfoGap      = 7  // between a sync row's name and its hint
	gridSwitchWidth  = 38
)

// gridLabelGrey is the chart counts' and the sync header's colour in both themes (31.2, 31.3).
var gridLabelGrey = theme.Hex("#808080")

// smallGrids are the eight grids whose button is 27 × 25 with a picture of 19 × 17, a pixel lower (31.2).
var smallGrids = map[string]bool{"2-2-l": true, "2-2-r": true, "2-3-l": true, "2-3-r": true, "4-2": true, "4-3": true, "7s": true, "5-4": true}

// gridMenuRows is the menu's rows of grids by chart count: 1 to 10, 12, 14 and 16.
var gridMenuRows = []int{1, 2, 3, 4, 5, 6, 7, 8, 9, 10, 12, 14, 16}

// The sync rows' flags, as setSyncFlag takes them, with TradingView's names and our own sentences for the
// hints.
var syncRows = []struct{ flag, name, hint string }{
	{"symbol", "Symbol", "A symbol picked on one chart goes to every chart of the layout."},
	{"interval", "Interval", "An interval picked on one chart goes to every chart of the layout."},
	{"crosshair", "Crosshair", "The crosshair moves on every chart of the layout at once."},
	{"time", "Time", "A click on a chart moves every chart of the layout to that moment."},
	{"dateRange", "Date range", "A date range picked on one chart goes to every chart of the layout."},
}

// gridMenu is the Layout setup button in the header's right group and the menu it opens.
type gridMenu struct {
	button kit.Area
	popup  kit.Popup
	grids  []kit.Area // one per layouts.Grids, in its order
	sync   [5]struct {
		sw   kit.Switch
		info kit.Hint
		row  kit.Hint // the row under the pointer, whose name is lighter
	}
}

// initLayoutMenu adds the Layout setup button to the header. New calls it.
func (s *Shell) initLayoutMenu() {
	m := &s.gridMenu
	m.grids = make([]kit.Area, len(layouts.Grids))
	for i, g := range layouts.Grids {
		m.grids[i].Label = g.ID // TradingView's aria-label; no tooltip
	}
	m.button.Label, m.button.Tip = "Layout setup", kit.Tip{Name: "Layout setup"}
	m.popup = kit.Popup{From: &m.button.Button, Place: kit.Below, Gap: 2, Flush: true, Content: s.layoutGridMenu}
	s.addHeaderItem(headerItem{
		ID: "layout", Group: rightGroup, Order: 0,
		Width:  func(gtx layout.Context, _ bool) int { return gtx.Dp(layoutButtonWidth) },
		Layout: s.layoutGridButton,
	})
}

// layoutGridButton draws the Layout setup button: the open grid's picture, centred.
func (s *Shell) layoutGridButton(gtx layout.Context, r image.Rectangle, _ bool) {
	m, th := &s.gridMenu, s.th
	for m.button.Clicked(gtx) {
		s.toggleGridMenu()
	}
	box := image.Rectangle{Max: r.Size()}
	m.button.Open = s.host.IsOpen(&m.popup)
	barFill(gtx, th, box, &m.button, false, headerColoursOf(th.Name))
	// The outline, 19 × 17 at 1, 1 of the box, in the middle of the button.
	at := image.Pt((box.Dx()-gtx.Dp(19))/2-gtx.Dp(1), (box.Dy()-gtx.Dp(17))/2-gtx.Dp(1))
	t := op.Offset(at).Push(gtx.Ops)
	if ic := icons.Grid(s.grid.Grid.Picture); ic != nil {
		ic.Draw(gtx, gridIcon, th.Text)
	}
	t.Pop()
	m.button.Layout(gtx, th, box.Size(), barRadius)
}

// toggleGridMenu opens the Layout setup menu, or closes it.
func (s *Shell) toggleGridMenu() {
	m := &s.gridMenu
	if s.host.IsOpen(&m.popup) {
		s.host.Close(&m.popup)
		return
	}
	s.host.Open(&m.popup)
}

// gridMenuSize is the menu's card in px: 428 × 747 dp.
func gridMenuSize(gtx layout.Context) image.Point {
	rows := len(gridMenuRows)
	h := gridMenuTop + (rows-1)*gridRowStep + gridRowHeight + gridSyncGap + gridSyncHeader + len(syncRows)*gridSyncRow + gridSyncBottom
	return image.Pt(gtx.Dp(gridMenuWidth), gtx.Dp(unit.Dp(h)))
}

// gridButtonRect is grid i's button in the card, in px, and whether it is a small one.
func gridButtonRect(gtx layout.Context, i int) (image.Rectangle, bool) {
	g := layouts.Grids[i]
	row, col := 0, 0
	for k, n := range gridMenuRows {
		if n == g.Count {
			row = k
		}
	}
	for _, o := range layouts.Grids[:i] {
		if o.Count == g.Count {
			col++
		}
	}
	x := gridMenuPad + gridCountWidth
	for _, o := range layouts.Grids[i-col : i] {
		w := gridButtonW
		if smallGrids[o.ID] {
			w -= 2
		}
		x += w + gridButtonGap
	}
	y := gridMenuTop + row*gridRowStep + 1
	w, h, small := gridButtonW, gridButtonH, smallGrids[g.ID]
	if small {
		w, h, y = w-2, h-2, y+1
	}
	dp := func(v int) int { return gtx.Dp(unit.Dp(v)) }
	return image.Rect(dp(x), dp(y), dp(x+w), dp(y+h)), small
}

// layoutGridMenu draws the menu's card at the origin: the grids by chart count, then the sync switches.
func (s *Shell) layoutGridMenu(gtx layout.Context) layout.Dimensions {
	m, th := &s.gridMenu, s.th
	size := gridMenuSize(gtx)
	dp := func(v int) int { return gtx.Dp(unit.Dp(v)) }
	kit.MenuCardRounded(gtx, th, image.Rectangle{Max: size}, gridMenuRadius)

	// The grids.
	for k, n := range gridMenuRows {
		top := dp(gridMenuTop + k*gridRowStep)
		if k > 0 {
			line := image.Rect(dp(gridMenuPad), top-dp(7), size.X-dp(gridMenuPad), top-dp(7)+max(1, dp(1)))
			paint.FillShape(gtx.Ops, th.Border, clip.Rect(line).Op())
		}
		label := strconv.Itoa(n)
		lw := th.Measure(gtx, label, kit.Body)
		t := op.Offset(image.Pt(dp(gridMenuPad), top+dp(1)+(dp(gridButtonH)-lw.Y)/2)).Push(gtx.Ops)
		th.Label(gtx, label, kit.Body, gridLabelGrey)
		t.Pop()
	}
	picked := ""
	for i, g := range layouts.Grids {
		a := &m.grids[i]
		for a.Clicked(gtx) {
			picked = g.ID
		}
		r, _ := gridButtonRect(gtx, i)
		on := g.ID == s.grid.GridID
		fill, col := color.NRGBA{}, th.Text
		switch {
		case on:
			fill, col = th.ToggleOnBg, th.ToggleOnText
		case a.Hovered():
			fill = th.Hover
			if th.Name == theme.Dark.Name {
				col = theme.Hex("#c9c9c9")
			}
		}
		t := op.Offset(r.Min).Push(gtx.Ops)
		if fill.A > 0 {
			kit.Fill(gtx, image.Rectangle{Max: r.Size()}, dp(gridButtonRadius), fill)
		}
		pad := dp(gridButtonPad)
		it := op.Offset(image.Pt(pad, pad)).Push(gtx.Ops)
		if ic := icons.Grid(g.Picture); ic != nil {
			ic.Draw(gtx, gridIcon, col)
		}
		it.Pop()
		a.On = on
		a.Layout(gtx, th, r.Size(), gridButtonRadius)
		t.Pop()
	}

	// The sync rows.
	y := dp(gridMenuTop+(len(gridMenuRows)-1)*gridRowStep+gridRowHeight) + dp(gridSyncGap)
	t := op.Offset(image.Pt(dp(gridMenuPad), y+dp(10))).Push(gtx.Ops)
	th.Caps(gtx, "SYNC IN LAYOUT", kit.Tiny, gridLabelGrey)
	t.Pop()
	y += dp(gridSyncHeader)
	one := s.grid.Grid.Count <= 1
	flags := s.grid.Sync
	ons := [5]bool{flags.Symbol, flags.Interval, flags.Crosshair, flags.Time, flags.DateRange}
	for i, row := range syncRows {
		r := &m.sync[i]
		if r.sw.Changed(gtx) {
			if !one {
				s.setSyncFlag(row.flag, r.sw.On)
				flags = s.grid.Sync
				ons = [5]bool{flags.Symbol, flags.Interval, flags.Crosshair, flags.Time, flags.DateRange}
			}
		}
		r.sw.On = ons[i]
		r.sw.Label = row.name
		rowTop := y + i*dp(gridSyncRow)
		rt := op.Offset(image.Pt(0, rowTop)).Push(gtx.Ops)
		r.row.Layout(gtx, th, image.Pt(size.X, dp(gridSyncRow))) // under the hint and the switch, which take their own presses
		col := th.Text
		if r.row.Hovered() && th.Name == theme.Dark.Name {
			col = theme.Hex("#c9c9c9")
		}
		nameSize := th.Measure(gtx, row.name, kit.Roomy)
		nt := op.Offset(image.Pt(dp(gridMenuPad), (dp(gridSyncRow)-nameSize.Y)/2)).Push(gtx.Ops)
		th.Label(gtx, row.name, kit.Roomy, col)
		nt.Pop()
		infoCol := theme.Hex("#555555")
		if th.Name != theme.Dark.Name {
			infoCol = theme.Hex("#b8b8b8")
		}
		ix := dp(gridMenuPad) + nameSize.X + dp(gridInfoGap)
		it := op.Offset(image.Pt(ix, (dp(gridSyncRow)-dp(gridInfoSize))/2)).Push(gtx.Ops)
		icons.Info.Draw(gtx, gridInfoSize, infoCol)
		r.info.Tip = kit.Tip{Name: row.hint, Side: kit.Above, Gap: 8}
		r.info.Layout(gtx, th, image.Pt(dp(gridInfoSize), dp(gridInfoSize)))
		it.Pop()
		st := op.Offset(image.Pt(size.X-dp(gridMenuPad)-dp(gridSwitchWidth), (dp(gridSyncRow)-dp(20))/2)).Push(gtx.Ops)
		r.sw.Layout(gtx, th)
		st.Pop()
		rt.Pop()
	}
	if picked != "" {
		s.host.Close(&m.popup)
		s.setGrid(picked)
	}
	return layout.Dimensions{Size: size}
}

// setGrid shows the open layout in the grid id, TradingView's, in one update of the layout. Each chart the
// grid has beyond the layout's panes gets a new pane: the active chart's symbol and interval and a copy of
// the first chart's indicators and strategies, without its chart settings (decision 4; TradingView's help,
// measurements 33.2). Panes beyond the new grid stay in the file. An active chart that the grid no longer
// has gives way to the last one it has, as the browser's Math.min(active, count-1). The splits of the old
// grid go.
func (s *Shell) setGrid(id string) {
	g, _ := layouts.Of(id)
	cur := s.cur()
	sym, tf := cur.shown.Symbol, cur.shown.TF
	now := s.cfg.Now()
	s.update(func(st *state.State) {
		s.boundOrDropped(layouts.Edit(st, s.layoutID, now, func(l *state.Layout) {
			grid := id
			l.Grid, l.Splits = &grid, nil
			switch {
			case l.Panes == nil:
				l.Panes = []state.Pane{defaultPane()}
			case len(l.Panes) == 0:
				l.Panes = []state.Pane{{}}
			}
			from := state.Pane{Symbol: &sym, TF: &tf}
			for len(l.Panes) < g.Count {
				l.Panes = append(l.Panes, layouts.NewPane(l.Panes[0], from))
			}
			if l.Active != nil && *l.Active >= g.Count {
				last := g.Count - 1
				l.Active = &last
			}
		}))
	})
}

// setSyncFlag switches one of the open layout's sync switches, "symbol", "interval", "crosshair", "time" or
// "dateRange", in one update of the layout. The store writes the browser's syncSymbol and syncCrosshair from
// it (decision 5). What each does is PR 6's.
func (s *Shell) setSyncFlag(flag string, on bool) {
	now := s.cfg.Now()
	s.update(func(st *state.State) {
		s.boundOrDropped(layouts.Edit(st, s.layoutID, now, func(l *state.Layout) {
			if l.Sync == nil {
				l.Sync = &state.Sync{}
			}
			v := on
			if on {
				s.applySyncOn(l, flag)
			}
			switch flag {
			case "symbol":
				l.Sync.Symbol = &v
			case "interval":
				l.Sync.Interval = &v
			case "crosshair":
				l.Sync.Crosshair = &v
			case "time":
				l.Sync.Time = &v
			case "dateRange":
				l.Sync.DateRange = &v
			}
		}))
	})
}
