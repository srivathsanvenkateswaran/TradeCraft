package shell

import (
	"image"

	"gioui.org/f32"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/op/paint"

	"tradecraft/internal/desktop/icons"
	"tradecraft/internal/desktop/kit"
)

// How the watchlist panel is drawn. watchlist.go has what it shows and what its controls do.

// layoutWatchlist draws the page at r, in px of the window: the list, and under it the chart's symbol's details
// (details.go).
func (s *Shell) layoutWatchlist(gtx layout.Context, r image.Rectangle) {
	list, details := s.splitWatchPage(gtx, r)
	s.layoutWatchList(gtx, list)
	s.layoutDetails(gtx, details)
}

// layoutWatchList draws the list at r, in px of the window: the head, the titles and the rows.
func (s *Shell) layoutWatchList(gtx layout.Context, r image.Rectangle) {
	wl, th := &s.watchlist, s.th
	if wl.stale { // a change since the events were read, such as a theme's
		s.rebuildWatchlist()
	}
	wl.feed.setMetric(gtx.Metric)
	wl.feed.show(wl.syms, wl.all, wl.quotes)
	s.flashFrame(gtx)
	defer clip.Rect(r).Push(gtx.Ops).Pop()
	defer op.Offset(r.Min).Push(gtx.Ops).Pop()
	size := r.Size()
	gtx.Constraints = layout.Constraints{Max: size}
	cols := watchColoursOf(th)
	s.markDots()
	wl.measure(gtx, th)
	wl.fit(gtx, size.X)

	s.layoutWatchHeadRow(gtx, size.X)
	top := gtx.Dp(wlHeadHeight)
	t := op.Offset(image.Pt(0, top)).Push(gtx.Ops)
	s.layoutWatchTitles(gtx, size.X, cols)
	t.Pop()
	top += gtx.Dp(wlTitlesHeight)

	wl.table.MarkColour = cols.mark
	wl.table.Selected, wl.table.SelectedFill = -1, th.RowSelected
	if d := &wl.drag; d.dragging {
		if wl.table.Selected = wl.draggedRow(); wl.table.Selected < 0 {
			// Gone from the lists meanwhile (another tab), or from the screen. The drag ends as with Esc:
			// the button is still down, and its release is no click.
			d.dragging, d.drop = false, wlDrop{}
		}
	}
	// What is under the pointer has its own cursor during a drag, as on tradingview.com, whose rows'
	// is the arrow.
	tgtx := gtx
	tgtx.Constraints = layout.Exact(image.Pt(size.X, max(0, size.Y-top)))
	tgtx.Constraints.Min.Y = 0
	s.autoScroll(tgtx, size.Y-top)
	t = op.Offset(image.Pt(0, top)).Push(gtx.Ops)
	wl.table.LayoutSections(tgtx, th, wl.kit, func(gtx layout.Context, sec, i, col int, st kit.RowState) layout.Dimensions {
		return s.layoutWatchCell(gtx, sec, i, col, st, cols)
	})
	s.layoutDrag(tgtx, tgtx.Constraints.Max, r.Min.Add(image.Pt(0, top)))
	t.Pop()
}

// layoutWatchHeadRow draws the panel's head, width px wide: the name's button and +.
func (s *Shell) layoutWatchHeadRow(gtx layout.Context, width int) {
	wl, th, v := &s.watchlist, s.th, &s.shown
	dp := gtx.Dp
	name := v.ActiveList
	switch {
	case wl.flagShown != "":
		name = flagListName(wl.flagShown)
	case v.ShowAll:
		name = wlAllLists
	}

	// +, at the right. The kit's bar button is the 34 that TradingView fills of its 38.
	m := op.Record(gtx.Ops)
	ad := wl.add.Layout(gtx, th)
	addCall := m.Stop()
	addX := width - dp(wlAddRight) - ad.Size.X
	// The + is added after the name's button, so that Tab reaches them in reading order.
	defer func() {
		t := op.Offset(image.Pt(addX, dp(wlNameTop))).Push(gtx.Ops)
		addCall.Add(gtx.Ops)
		t.Pop()
	}()

	// The name, cut off where + starts.
	open := wl.menu.IsOpen(&s.host)
	b := &wl.name
	b.Label, b.Open = name, open
	fixed := dp(wlNamePad) + dp(wlNameArrow) + dp(wlNameEnd)
	room := max(0, addX-dp(wlNameLeft)-dp(wlNameLeft)-fixed)
	lgtx := gtx
	lgtx.Constraints = layout.Constraints{Max: image.Pt(room, dp(wlNameHeight))}
	m = op.Record(gtx.Ops)
	ld := th.Label(lgtx, name, kit.Heavy, th.Text)
	label := m.Stop()
	box := image.Pt(ld.Size.X+fixed, dp(wlNameHeight))

	defer op.Offset(image.Pt(dp(wlNameLeft), dp(wlNameTop))).Push(gtx.Ops).Pop()
	hot := b.Hovered()
	if hot || open {
		kit.Fill(gtx, image.Rectangle{Max: box}, dp(wlNameRadius), th.Hover)
	}
	t := op.Offset(image.Pt(dp(wlNamePad), (box.Y-ld.Size.Y)/2)).Push(gtx.Ops)
	label.Add(gtx.Ops)
	t.Pop()
	// The chevron: 8 × 4 in the middle of the button's height, lower under the pointer, and pointing up
	// while the menu is open.
	chevron, drop := icons.ChevronDown, 0
	switch {
	case open:
		chevron = icons.ChevronUp
	case hot:
		drop = dp(wlChevronDrop)
	}
	cx := dp(wlNamePad) + ld.Size.X + dp(wlChevronGap) - dp(wlChevronLeft)
	cy := (box.Y-dp(wlChevron))/2 + drop
	t = op.Offset(image.Pt(cx, cy)).Push(gtx.Ops)
	chevron.Draw(gtx, wlChevron, th.Text)
	t.Pop()
	b.Layout(gtx, th, box, wlNameRadius)
}

// layoutWatchTitles draws the titles' row, width px wide: Symbol over the rows' symbols, each number's
// title wlTitleShift left of where its numbers end, the sorted one in the accent colour with its arrow,
// and at the right, while the rows are sorted, the button that goes back to the list's own order.
func (s *Shell) layoutWatchTitles(gtx layout.Context, width int, cols watchColours) {
	wl, th := &s.watchlist, s.th
	dp := gtx.Dp
	height := dp(wlTitlesHeight)
	line := max(1, dp(1))
	defer clip.Rect{Max: image.Pt(width, height)}.Push(gtx.Ops).Pop()
	paint.FillShape(gtx.Ops, th.Border, clip.Rect{Min: image.Pt(0, height-line), Max: image.Pt(width, height)}.Op())

	textH := th.Measure(gtx, "", kit.Roomy).Y
	y := (height - line - textH) / 2
	box := dp(wlSortBox)
	// Where each column ends, from the right; the titles are then laid out from the left, so that Tab
	// reaches them in reading order.
	var rights [wlCols]int
	right := width
	for k := len(wl.shown) - 1; k >= 0; k-- {
		c := wl.shown[k]
		rights[c] = right
		if c != wlSymbol {
			right -= wl.widths[c]
		}
	}
	for _, c := range wl.shown {
		right := rights[c]
		b := &wl.titles[c]
		b.Label = wlTitles[c]
		sorted := wl.sortBy == c
		col := th.Muted
		switch hot := b.Hovered(); {
		case sorted && hot:
			col = cols.sortedHover
		case sorted:
			col = th.Accent
		case hot:
			col = th.Text
		}
		// Where the title is, and its arrow's box.
		x := dp(wlSymbolLeft)
		arrow := x + wl.titleW[c] - dp(wlSortOverlap)
		if c != wlSymbol {
			x = right - dp(wlCellPad) - dp(wlTitleShift) - wl.titleW[c]
			arrow = x + dp(wlSortOverlap) - box
		}
		t := op.Offset(image.Pt(x, y)).Push(gtx.Ops)
		lgtx := gtx
		lgtx.Constraints = layout.Constraints{Max: image.Pt(max(0, width-x), height)}
		th.Label(lgtx, wlTitles[c], kit.Roomy, col)
		b.Layout(gtx, th, image.Pt(wl.titleW[c], textH), 0)
		t.Pop()
		if sorted {
			s.drawSortArrow(gtx, image.Pt(arrow, (height-line-box)/2), wl.desc)
		}
	}

	if wl.sortBy < 0 {
		return
	}
	b := &wl.reset
	size := image.Pt(dp(wlResetWidth), dp(wlResetHeight))
	defer op.Offset(image.Pt(width-size.X, dp(wlResetTop))).Push(gtx.Ops).Pop()
	col := th.Muted
	if b.Hovered() {
		col = th.Text
		kit.Fill(gtx, image.Rectangle{Max: size}.Inset(dp(wlResetInset)), dp(wlResetRadius), th.Hover)
	}
	t := op.Offset(image.Pt((size.X-box)/2, (size.Y-box)/2)).Push(gtx.Ops)
	icons.Reset.Draw(gtx, wlSortBox, col)
	t.Pop()
	b.Layout(gtx, th, size, wlResetRadius)
}

// drawSortArrow draws the sorted title's arrow in its box at at: pointing up for the smallest first, down
// for the largest first.
func (s *Shell) drawSortArrow(gtx layout.Context, at image.Point, desc bool) {
	box := gtx.Dp(wlSortBox)
	defer op.Offset(at).Push(gtx.Ops).Pop()
	if desc { // upside down, about the box's middle
		defer op.Affine(flipped(float32(box))).Push(gtx.Ops).Pop()
	}
	icons.ArrowUp.Draw(gtx, wlSortBox, s.th.Accent)
}

// layoutWatchCell draws a cell of row i of the section sec. The table puts it in its column: the symbol
// at the left, the numbers at the right.
func (s *Shell) layoutWatchCell(gtx layout.Context, sec, i, col int, st kit.RowState, cols watchColours) layout.Dimensions {
	wl, th := &s.watchlist, s.th
	dp := gtx.Dp
	if sec < 0 || sec >= len(wl.secs) {
		return layout.Dimensions{}
	}
	sc := wl.secs[sec]
	edges := wl.table.Edges()
	if col < 0 || col >= len(wl.shown) || len(edges) == 0 {
		return layout.Dimensions{}
	}
	col = wl.shown[col] // which of the columns it is
	// The symbol's column starts 8 inside the table's padding, at 16 from the panel's left.
	indent := dp(wlSymbolLeft) - dp(wlCellPad)
	if sc.n == 0 { // the line that says the list is empty, over all columns
		if col != wlSymbol {
			return layout.Dimensions{}
		}
		text := wlEmptyList
		if s.shown.ShowAll {
			text = wlEmptySection
		}
		lgtx := gtx
		lgtx.Constraints = layout.Constraints{Max: image.Pt(max(0, edges[len(edges)-1]-2*dp(wlSymbolLeft)), gtx.Constraints.Max.Y)}
		defer op.Offset(image.Pt(indent, 0)).Push(gtx.Ops).Pop()
		d := th.Label(lgtx, text, kit.Roomy, th.Muted)
		return layout.Dimensions{Size: image.Pt(indent+d.Size.X, d.Size.Y)}
	}
	if i < 0 || i >= sc.n {
		return layout.Dimensions{}
	}
	row := &wl.rows[sc.from+i]
	if col == wlSymbol {
		// A ticker that has no room is cut off wlNameGap before its row's price, without a "…", as
		// tradingview.com's: the three dots would take the place of two letters. A price narrower than the
		// column's widest leaves the ticker its room (nameSlack).
		room := max(0, gtx.Constraints.Max.X-indent+dp(wlCellPad)-dp(wlNameGap)+wl.nameSlack(gtx, row))
		lgtx := gtx
		lgtx.Constraints.Max.X = 1 << 20
		if f := wl.flagIdx[row.sym]; f != "" {
			// The flag, at the row's left before the symbol: out of the table's pad, which the row has under it.
			t := op.Offset(image.Pt(-dp(wlCellPad), 0)).Push(gtx.Ops)
			s.layoutFlagMark(gtx, f, th.Measure(gtx, "", kit.Roomy).Y)
			t.Pop()
		}
		defer op.Offset(image.Pt(indent, 0)).Push(gtx.Ops).Pop()
		defer clip.Rect{Max: image.Pt(room, gtx.Constraints.Max.Y)}.Push(gtx.Ops).Pop()
		d := th.Label(lgtx, row.ticker, kit.Roomy, th.Text)
		s.layoutWatchLetter(lgtx, row, d.Size)
		s.layoutWatchDot(lgtx, row, d.Size)
		return layout.Dimensions{Size: image.Pt(indent+min(room, d.Size.X), d.Size.Y)}
	}
	text, colour, from, mark := wlNoQuote, th.Text, -1, th.Text
	if q := row.q; q != nil {
		text = q.text[col]
		if col != wlLast {
			switch q.dir {
			case 1:
				colour = cols.up
			case -1:
				colour = cols.down
			}
		} else if from = q.marked(gtx.Now); q.rose {
			mark = cols.up
		} else {
			mark = cols.down
		}
	}
	d := th.Figures(gtx, text, kit.Quote, colour, from, mark)
	if col == wlPct && st.Hovered {
		// The remove button, over the number's end: its right edge is wlRemoveRight from the row's, and
		// the number's is wlCellPad from it.
		size := dp(wlRemove)
		b := &wl.remove
		b.Label = "Remove " + row.ticker
		wl.removeOf.list, wl.removeOf.sym = "", row.sym
		if row.list >= 0 && row.list < len(s.shown.Lists) {
			wl.removeOf.list = s.shown.Lists[row.list].Name
		}
		fill, icon := th.Hover, cols.removeIcon
		if b.Hovered() {
			fill, icon = th.StarHover, th.Text
		}
		t := op.Offset(image.Pt(d.Size.X+dp(wlCellPad)-dp(wlRemoveRight)-size, (d.Size.Y-size)/2)).Push(gtx.Ops)
		kit.Fill(gtx, image.Rectangle{Max: image.Pt(size, size)}, dp(wlRemoveRadius), fill)
		in := (size - dp(wlRemoveIcon)) / 2
		it := op.Offset(image.Pt(in, in)).Push(gtx.Ops)
		icons.Close.Draw(gtx, wlRemoveIcon, icon)
		it.Pop()
		b.Layout(gtx, th, image.Pt(size, size), wlRemoveRadius)
		t.Pop()
	}
	return d
}

// layoutWatchHead draws the heading of a list in All lists: its name in capitals, in the accent colour for
// the active list, and the number of its symbols at the right. A click makes the list the active one.
func (s *Shell) layoutWatchHead(gtx layout.Context, h *wlHead) layout.Dimensions {
	wl, th := &s.watchlist, s.th
	dp := gtx.Dp
	size := gtx.Constraints.Max
	if h.sec >= len(wl.secs) || wl.secs[h.sec].list < 0 || wl.secs[h.sec].list >= len(s.shown.Lists) {
		return layout.Dimensions{Size: size}
	}
	sc := wl.secs[h.sec]
	if sc.section != "" {
		return s.layoutSectionHead(gtx, h)
	}
	name := s.shown.Lists[sc.list].Name
	line := max(1, dp(1))
	fill := th.Bg
	if h.area.Hovered() {
		fill = th.Hover
	}
	paint.FillShape(gtx.Ops, fill, clip.Rect{Max: size}.Op())
	paint.FillShape(gtx.Ops, th.Hover, clip.Rect{Max: image.Pt(size.X, line)}.Op())
	col := th.Muted
	if name == s.shown.ActiveList {
		col = th.Accent
	}
	textH := th.Measure(gtx, "", kit.Tiny).Y
	y := line + (size.Y-line-textH)/2
	count := th.Measure(gtx, sc.count, kit.Tiny).X
	t := op.Offset(image.Pt(size.X-dp(wlCellPad)-count, y)).Push(gtx.Ops)
	th.Label(gtx, sc.count, kit.Tiny, th.Muted)
	t.Pop()
	lgtx := gtx
	lgtx.Constraints = layout.Constraints{Max: image.Pt(max(0, size.X-dp(wlSymbolLeft)-2*dp(wlCellPad)-count), size.Y)}
	t = op.Offset(image.Pt(dp(wlSymbolLeft), y)).Push(gtx.Ops)
	th.Label(lgtx, sc.title, kit.Tiny, col)
	t.Pop()
	h.area.Label = name
	h.area.Layout(gtx, th, size, 0)
	return layout.Dimensions{Size: size}
}

// flipped turns what is drawn in a box of side px upside down, about the box's middle.
func flipped(side float32) f32.Affine2D {
	return f32.AffineId().Scale(f32.Pt(0, side/2), f32.Pt(1, -1))
}
