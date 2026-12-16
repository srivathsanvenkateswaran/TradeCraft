package shell

import (
	"image"
	"math"
	"slices"
	"time"

	"gioui.org/f32"
	"gioui.org/io/event"
	"gioui.org/io/key"
	"gioui.org/io/pointer"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/op/paint"

	"tradecraft/internal/desktop/kept"
	"tradecraft/internal/desktop/kit"
	"tradecraft/internal/desktop/watch"
	"tradecraft/internal/state"
)

// Dragging a row of the watchlist to another place, as on tradingview.com (measurements file, section
// 6.5). A press on a row becomes a drag once the pointer has gone more than wlDragStart from it; until then
// the release is a click. While it is dragged the row has the fill of a selected row, a picture of it with
// its ticker follows the pointer, and a line with a ring at its left end marks where it would go: above the
// row under the pointer when the pointer is over its upper half, below it over the lower half. A release
// puts it there with watch.Move. Esc ends the drag, and a release outside the rows, or under the last one,
// drops nothing; the mark stays where it was while the pointer is there. Near the rows' top or bottom edge
// they scroll. A drop on sorted rows gives the lists on screen the order they are shown in and ends the
// sorting. All of it is as on tradingview.com.
//
// In All lists a list's heading is a heading of tradingview.com's sections (dropAt).

// The drag's lengths in dp, measured (section 6.5).
const (
	// wlDragStart is how far the pointer goes from the press, in any direction, before the press is a drag.
	wlDragStart = 1
	// The picture under the pointer is as wide as the panel and wlGhostHeight high, its top left corner at
	// the pointer, with the ticker wlGhostPad from its left.
	wlGhostHeight = 28
	wlGhostPad    = 16
	// The mark is a line of wlMarkLine across the panel, on the line between two rows, and at its left a
	// ring of wlMarkRing across with a line of wlMarkLine.
	wlMarkLine = 2
	wlMarkRing = 10
)

// wlGhostOpacity is the picture's: it and its text are half seen.
const wlGhostOpacity = 0.5

// The scroll of the rows while a dragged row is near their top or bottom edge, measured (section 6.5):
// within wlScrollZone of the edge, from wlScrollDelay after the pointer got there, at wlScrollRate dp a
// second for each dp it is into that band (tradingview.com moves 1 px a frame for each px, at 60 frames a
// second). wlScrollFrame is how often a frame is asked for meanwhile.
const (
	wlScrollZone  = 10
	wlScrollDelay = 200 * time.Millisecond
	wlScrollRate  = 60
	wlScrollFrame = time.Second / 60
)

// wlDrag is a press on a row that may become a drag.
type wlDrag struct {
	// pressed is whether the primary button went down on a row and is still down; list and sym are the
	// row's, press and at where the pointer was and is, in px from the rows' top left.
	pressed   bool
	list, sym string
	ticker    string
	press, at f32.Point
	// dragging is whether the press is a drag now, and dragged whether it was one: the release that ends
	// it isn't a click then, also after Esc. swallow is set in the frame of that release.
	dragging, dragged, swallow bool
	// drop is where a release would put the symbol, and over whether the pointer is over the rows, which
	// it must be for a release to drop.
	drop wlDrop
	over bool
	// origin is where the rows' top left was in the window in the last frame, and width the panel's width,
	// for the picture.
	origin image.Point
	width  int
	// zoneAt is when the pointer came near the rows' top or bottom edge, and scrolled when the rows were
	// last scrolled for it; zero while it isn't there.
	zoneAt, scrolled time.Time
}

// wlDrop is a place to drop a symbol: before the symbol before in the list called list, or at its end
// when before is "". mark is the row, counted with the headings, on whose top line the mark is. ok is false
// for none.
type wlDrop struct {
	ok           bool
	list, before string
	mark         int
	// pinned is for a drop on the heading that stays at the top: the mark is at pinY, in px from the rows'
	// top, instead of on mark's row.
	pinned bool
	pinY   int
}

// dragEvents reads the press, the moves and the release of a drag, and Esc while one is under way. It runs
// in watchlistEvents before the rows' clicks are read, since the release that ends a drag is no click,
// and before the rows are made again: positions are of the last frame's rows.
func (s *Shell) dragEvents(gtx layout.Context) {
	wl := &s.watchlist
	d := &wl.drag
	d.swallow = false
	if !gtx.Enabled() {
		*d = wlDrag{origin: d.origin, width: d.width}
		return
	}
	for {
		ev, ok := gtx.Event(pointer.Filter{Target: d, Kinds: pointer.Press | pointer.Drag | pointer.Release | pointer.Cancel})
		if !ok {
			break
		}
		e, ok := ev.(pointer.Event)
		if !ok {
			continue
		}
		switch e.Kind {
		case pointer.Press:
			if e.Source == pointer.Mouse && e.Buttons != pointer.ButtonPrimary {
				if e.Buttons == pointer.ButtonSecondary {
					s.openWatchRowMenu(gtx, e.Position)
				}
				break
			}
			*d = wlDrag{origin: d.origin, width: d.width, press: e.Position, at: e.Position}
			if sec, i, _, ok := wl.rowAt(gtx, e.Position); ok && i >= 0 && i < wl.secs[sec].n {
				row := wl.rows[wl.secs[sec].from+i]
				d.pressed, d.list, d.sym, d.ticker = true, wl.secs[sec].name, row.sym, row.ticker
			}
		case pointer.Drag:
			if !d.pressed {
				break
			}
			d.at = e.Position
			if v := e.Position.Sub(d.press); !d.dragged && math.Hypot(float64(v.X), float64(v.Y)) > float64(gtx.Dp(wlDragStart)) {
				d.dragging, d.dragged = true, true
			}
		case pointer.Release, pointer.Cancel:
			if d.dragging && e.Kind == pointer.Release {
				d.at = e.Position
				d.drop, d.over = wl.dropAt(gtx, d.at)
				if d.over && d.drop.ok {
					s.dropSymbol(d.list, d.sym, d.drop)
				}
			}
			d.swallow = d.dragged
			*d = wlDrag{origin: d.origin, width: d.width, swallow: d.swallow}
		}
	}
	for d.dragging {
		ev, ok := gtx.Event(key.Filter{Name: key.NameEscape})
		if !ok {
			break
		}
		if e, ok := ev.(key.Event); ok && e.State == key.Press {
			// The button is still down: the moves after it start no other drag, and its release is no click.
			d.dragging, d.drop = false, wlDrop{}
		}
	}
}

// rowAt is the section and the row in it at p, in px from the rows' top left in the last frame, -1 for a
// heading, and whether p is in the upper half of that row. In All lists the heading that stays at the top
// over the rows under it is that heading there. ok is false under the last row.
func (wl *watchlist) rowAt(gtx layout.Context, p f32.Point) (sec, i int, upper, ok bool) {
	rowPx := max(1, gtx.Dp(wlRowHeight))
	at := image.Pt(int(p.X), int(p.Y))
	if at.Y < 0 {
		return -1, -1, false, false
	}
	if k, r := wl.table.Stuck(); k >= 0 && k < len(wl.secs) && at.In(r) {
		return k, -1, at.Y-(r.Max.Y-rowPx) < rowPx/2, true
	}
	flat := (at.Y + wl.table.Offset()) / rowPx
	upper = (at.Y+wl.table.Offset())%rowPx < rowPx/2
	for k, ks := range wl.kit {
		if k >= len(wl.secs) {
			break
		}
		if ks.Head != nil {
			if flat == 0 {
				return k, -1, upper, true
			}
			flat--
		}
		if flat < ks.Rows {
			return k, flat, upper, true
		}
		flat -= ks.Rows
	}
	return -1, -1, false, false
}

// flatOf is where row i of section sec is among the rows with the headings, as wl.kit has them now: -1
// for the heading, and the section's row count for the place after its last row.
func (wl *watchlist) flatOf(sec, i int) int {
	flat := 0
	for k := range sec {
		if wl.kit[k].Head != nil {
			flat++
		}
		flat += wl.kit[k].Rows
	}
	if wl.kit[sec].Head != nil {
		flat++
	}
	return flat + i
}

// dropAt is where a release at p, in px from the rows' top left, would put the dragged symbol, and whether
// p is over the rows. Outside them, and under the last row, it is the drop there was before, which stays
// marked, as on tradingview.com.
//
// Over a row, it is above the row for the row's upper half and below it for the lower half. Over the row
// being dragged there is none, nor over the same symbol's row in another list of All lists: the symbol
// would join it there. Over a list's heading in All lists it is as over a heading of tradingview.com's
// sections: the upper half is the end of the list above, the lower half the top of the heading's own
// list. The first heading has no list above, and both its halves are the top of its list. Over the line
// that says a list is empty, it is that list.
func (wl *watchlist) dropAt(gtx layout.Context, p f32.Point) (drop wlDrop, over bool) {
	d := &wl.drag
	if p.X < 0 || p.X >= float32(d.width) {
		return d.drop, false
	}
	sec, i, upper, ok := wl.rowAt(gtx, p)
	if !ok || wl.secs[sec].list < 0 {
		return d.drop, false
	}
	sc := wl.secs[sec]
	// The heading that stays at the top: the mark is on its top or bottom edge, where the places it
	// stands for are, out of view.
	k, stuck := wl.table.Stuck()
	pinned := i < 0 && k == sec
	switch {
	case i < 0 && upper && sec > 0 && wl.secs[sec-1].list >= 0: // the end of the list above
		drop = wlDrop{ok: true, list: wl.secs[sec-1].name, mark: wl.flatOf(sec, -1)}
		if pinned {
			drop.pinned, drop.pinY = true, max(stuck.Min.Y, stuck.Max.Y-max(1, gtx.Dp(wlRowHeight)))
		}
		return drop, true
	case i < 0 || sc.n == 0: // the top of its own list
		drop = wl.dropBefore(sec, 0)
		if pinned {
			drop.pinned, drop.pinY = true, stuck.Max.Y
		}
		return drop, true
	case i >= sc.n:
		return d.drop, false
	}
	if wl.rows[sc.from+i].sym == d.sym {
		return wlDrop{}, true
	}
	if upper {
		return wl.dropBefore(sec, i), true
	}
	return wl.dropBefore(sec, i+1), true
}

// dropBefore is the place before row i of section sec, or after its last row when i is its row count.
// In another list than the dragged row's, a row of the dragged symbol doesn't count: the symbol takes
// its place there.
func (wl *watchlist) dropBefore(sec, i int) wlDrop {
	d, sc := &wl.drag, wl.secs[sec]
	drop := wlDrop{ok: true, list: sc.name, mark: wl.flatOf(sec, i)}
	for k := i; k < sc.n; k++ {
		if sym := wl.rows[sc.from+k].sym; sym != d.sym || sc.name == d.list {
			drop.before = sym
			break
		}
	}
	return drop
}

// draggedRow is where the dragged row is among the rows with the headings, -1 when it isn't on screen.
func (wl *watchlist) draggedRow() int {
	d := &wl.drag
	for k, sc := range wl.secs {
		if sc.name != d.list || sc.list < 0 {
			continue
		}
		for i := range sc.n {
			if wl.rows[sc.from+i].sym == d.sym {
				return wl.flatOf(k, i)
			}
		}
	}
	return -1
}

// layoutDrag puts the drag's handler over the rows, size px at the origin, which is origin in the window,
// and draws the mark. It runs after the rows are drawn. The handler lets every event through to the rows.
func (s *Shell) layoutDrag(gtx layout.Context, size, origin image.Point) {
	wl, th := &s.watchlist, s.th
	d := &wl.drag
	d.origin, d.width = origin, size.X
	defer clip.Rect{Max: size}.Push(gtx.Ops).Pop()
	if gtx.Enabled() {
		// Not over the scrollbar's strip: a press there drags the thumb, not a row.
		area := clip.Rect{Max: image.Pt(size.X-wl.table.ScrollbarWidth(gtx), size.Y)}.Push(gtx.Ops)
		pass := pointer.PassOp{}.Push(gtx.Ops)
		event.Op(gtx.Ops, d)
		pass.Pop()
		area.Pop()
	}
	if !d.dragging {
		return
	}
	d.drop, d.over = wl.dropAt(gtx, d.at)
	if !d.drop.ok {
		return
	}
	rowPx := max(1, gtx.Dp(wlRowHeight))
	line := gtx.Dp(wlMarkLine)
	// The mark is in the middle of the line of 1 dp at the top of the row.
	y := d.drop.mark*rowPx - wl.table.Offset()
	if d.drop.pinned {
		y = d.drop.pinY
	}
	top := y + (max(1, gtx.Dp(1))-line)/2
	paint.FillShape(gtx.Ops, th.Accent, clip.Rect{Min: image.Pt(0, top), Max: image.Pt(size.X, top+line)}.Op())
	ring := gtx.Dp(wlMarkRing)
	box := image.Rectangle{Max: image.Pt(ring, ring)}.Add(image.Pt(0, top+line/2-ring/2))
	paint.FillShape(gtx.Ops, th.Accent, kept.Ellipse(box))
	paint.FillShape(gtx.Ops, th.DropRing, kept.Ellipse(box.Inset(line)))
}

// layoutDragGhost draws the picture of the dragged row under the pointer, over the window's content.
func (s *Shell) layoutDragGhost(gtx layout.Context) {
	wl, th := &s.watchlist, s.th
	d := &wl.drag
	if !d.dragging {
		return
	}
	at := d.origin.Add(image.Pt(int(d.at.X), int(d.at.Y)))
	size := image.Pt(d.width, gtx.Dp(wlGhostHeight))
	defer op.Offset(at).Push(gtx.Ops).Pop()
	defer clip.Rect{Max: size}.Push(gtx.Ops).Pop()
	defer paint.PushOpacity(gtx.Ops, wlGhostOpacity).Pop()
	paint.Fill(gtx.Ops, th.RowSelected)
	lgtx := gtx
	lgtx.Constraints = layout.Constraints{Max: image.Pt(max(0, size.X-2*gtx.Dp(wlGhostPad)), size.Y)}
	textH := th.Measure(gtx, "", kit.Roomy).Y
	defer op.Offset(image.Pt(gtx.Dp(wlGhostPad), (size.Y-textH)/2)).Push(gtx.Ops).Pop()
	th.Label(lgtx, d.ticker, kit.Roomy, th.Text)
}

// autoScroll scrolls the rows while the pointer of a drag is near their top or bottom edge, as on
// tradingview.com: within wlScrollZone of the edge, inside the rows, from wlScrollDelay after it got there,
// wlScrollRate dp a second for each dp it is into that band. view is the rows' height in px. It runs
// before the rows are laid out, and asks for the frames of the scroll, and for none once the rows can't
// go further, or the pointer leaves the band.
func (s *Shell) autoScroll(gtx layout.Context, view int) {
	wl := &s.watchlist
	d := &wl.drag
	zone, y := float32(gtx.Dp(wlScrollZone)), d.at.Y
	var depth float32 // into the band, in px; towards the start when below zero
	switch {
	case !d.dragging || d.at.X < 0 || d.at.X >= float32(d.width):
	case y >= 0 && y < zone:
		depth = -(zone - y)
	case y < float32(view) && y > float32(view)-zone:
		depth = y - (float32(view) - zone)
	}
	back, on := wl.table.CanScroll()
	if depth == 0 || depth < 0 && !back || depth > 0 && !on {
		d.zoneAt, d.scrolled = time.Time{}, time.Time{}
		return
	}
	if d.zoneAt.IsZero() {
		d.zoneAt = gtx.Now
	}
	start := d.zoneAt.Add(wlScrollDelay)
	if gtx.Now.Before(start) {
		gtx.Execute(op.InvalidateCmd{At: start})
		return
	}
	from := d.scrolled
	if from.Before(start) {
		from = start
	}
	wl.table.ScrollBy(depth * wlScrollRate * float32(gtx.Now.Sub(from).Seconds()))
	d.scrolled = gtx.Now
	gtx.Execute(op.InvalidateCmd{At: gtx.Now.Add(wlScrollFrame)})
}

// dropSymbol puts the dragged symbol sym of the list called from where drop says. When the rows are sorted,
// the lists on screen take the order they are shown in first, and the sorting ends, as on
// tradingview.com: the mark was between rows of that order.
func (s *Shell) dropSymbol(from, sym string, drop wlDrop) {
	wl := &s.watchlist
	var shown map[string][]string
	if wl.sortBy >= 0 {
		shown = map[string][]string{}
		for _, sc := range wl.secs {
			if sc.list < 0 {
				continue
			}
			order := make([]string, sc.n)
			for i := range sc.n {
				order[i] = wl.rows[sc.from+i].sym
			}
			shown[sc.name] = order
		}
		wl.sortBy, wl.desc, wl.stale = -1, false, true
	}
	s.moveSymbol(from, sym, drop.list, drop.before, shown)
}

// moveSymbol takes sym out of the list called from and puts it into the list called to, before the symbol
// before, or at its end when before is "" (watch.Move). Each list of orders, when there are some, first
// takes the order it has there, if it still has those symbols. It does nothing when from no longer has
// sym, which a browser tab may have changed, or when nothing would change.
func (s *Shell) moveSymbol(from, sym, to, before string, orders map[string][]string) {
	s.update(func(st *state.State) {
		lists := watch.Lists(st)
		if src, ok := lists.Get(from); !ok || !slices.Contains(src, sym) {
			return
		}
		changed := false
		for name, order := range orders {
			if syms, ok := lists.Get(name); ok && !slices.Equal(syms, order) && sameSymbols(syms, order) {
				lists.Set(name, slices.Clone(order))
				changed = true
			}
		}
		src, _ := lists.Get(from)
		if watch.Move(lists, from, sym, to, before) {
			now, _ := lists.Get(to)
			changed = changed || from != to || !slices.Equal(now, src)
		}
		if changed {
			st.Watchlists = lists
		}
	})
}

// sameSymbols is whether a and b have the same symbols, each as often.
func sameSymbols(a, b []string) bool {
	return len(a) == len(b) && slices.Equal(slices.Sorted(slices.Values(a)), slices.Sorted(slices.Values(b)))
}

// wlRowMenuWidth is the width of a row's right-click menu (measurements 6.2: 252, rows of 32).
const wlRowMenuWidth = 252

// openWatchRowMenu opens the right-click menu of the row at p, in px from the rows' top left: the rows that
// files registered for MenuWatchlistRow, for the row's symbol in its list. With none it opens nothing, and
// so it does on a heading.
func (s *Shell) openWatchRowMenu(gtx layout.Context, p f32.Point) {
	wl := &s.watchlist
	sec, i, _, ok := wl.rowAt(gtx, p)
	if !ok || i < 0 || sec >= len(wl.secs) || i >= wl.secs[sec].n {
		return
	}
	row := wl.rows[wl.secs[sec].from+i]
	var b menuBuild
	m := &wl.rowMenu
	m.woven = s.weave(MenuWatchlistRow, menuCtx{Slot: s.cur(), Symbol: row.sym, List: wl.secs[sec].name, Rows: []string{row.sym}}, &b, false)
	if len(m.woven.items) == 0 {
		return
	}
	m.menu.Context, m.menu.MinWidth, m.menu.Items = true, wlRowMenuWidth, m.woven.items
	at := wl.drag.origin.Add(image.Pt(int(p.X), int(p.Y)))
	m.menu.OpenAt(&s.host, image.Rectangle{Min: at, Max: at})
}
