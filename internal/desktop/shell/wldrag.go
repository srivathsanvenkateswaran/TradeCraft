package shell

import (
	"image"
	"image/color"
	"math"
	"slices"

	"gioui.org/f32"
	"gioui.org/io/event"
	"gioui.org/io/key"
	"gioui.org/io/pointer"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/op/paint"

	"tradecraft/internal/desktop/kit"
	"tradecraft/internal/desktop/theme"
	"tradecraft/internal/desktop/watch"
	"tradecraft/internal/state"
)

// Dragging a row of the watchlist to another place, as on tradingview.com (measurements file, section
// 6.5). A press on a row becomes a drag once the pointer has gone more than wlDragStart from it; until then
// the release is a click. While it is dragged the row has the fill of a selected row, a picture of it with
// its ticker follows the pointer, and a line with a ring at its left end marks where it would go: above the
// row under the pointer when the pointer is over its upper half, below it over the lower half. A release
// puts it there with watch.Move. Esc ends the drag, and a release outside the rows drops nothing; the mark
// stays where it was while the pointer is outside them, as on tradingview.com.
//
// In All lists, a release over a list's heading, or over the line that says a list is empty, puts the
// symbol at that list's end, as today's browser version does.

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
}

// wlDrop is a place to drop a symbol: before the symbol before in the list called list, or at its end
// when before is "". mark is the row, counted with the headings, on whose top line the mark is. ok is false
// for none.
type wlDrop struct {
	ok           bool
	list, before string
	mark         int
}

// dragColours are the drag's colours, as measured.
type dragColours struct {
	row      color.NRGBA // the fill of the row being dragged and of its picture
	ringFill color.NRGBA // inside the mark's ring
}

func dragColoursOf(th *kit.Theme) dragColours {
	if th.Name == theme.Light.Name {
		return dragColours{row: theme.Hex("#bbd9fb"), ringFill: theme.Hex("#ffffff")}
	}
	return dragColours{row: theme.Hex("#142e61"), ringFill: theme.Hex("#222222")}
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
				break
			}
			*d = wlDrag{origin: d.origin, width: d.width, press: e.Position, at: e.Position}
			if sec, i, ok := wl.rowAt(gtx, e.Position.Y); ok && i >= 0 && i < wl.secs[sec].n {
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
					s.moveSymbol(d.list, d.sym, d.drop.list, d.drop.before)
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

// rowAt is the section and the row in it at y px from the rows' top in the last frame, -1 for a heading.
// ok is false under the last row.
func (wl *watchlist) rowAt(gtx layout.Context, y float32) (sec, i int, ok bool) {
	rowPx := max(1, gtx.Dp(wlRowHeight))
	if y < 0 {
		return -1, -1, false
	}
	flat := (int(y) + wl.table.Offset()) / rowPx
	for k, ks := range wl.kit {
		if k >= len(wl.secs) {
			break
		}
		if ks.Head != nil {
			if flat == 0 {
				return k, -1, true
			}
			flat--
		}
		if flat < ks.Rows {
			return k, flat, true
		}
		flat -= ks.Rows
	}
	return -1, -1, false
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
// p is over the rows. Outside them it is the drop there was before, which stays marked.
func (wl *watchlist) dropAt(gtx layout.Context, p f32.Point) (drop wlDrop, over bool) {
	d := &wl.drag
	if p.X < 0 || p.X >= float32(d.width) {
		return d.drop, false
	}
	sec, i, ok := wl.rowAt(gtx, p.Y)
	if !ok || wl.secs[sec].list < 0 {
		return d.drop, false
	}
	sc := wl.secs[sec]
	if i < 0 || sc.n == 0 { // a heading, or the line of an empty list: its end
		return wlDrop{ok: true, list: sc.name, mark: wl.flatOf(sec, sc.n)}, true
	}
	if i >= sc.n {
		return d.drop, false
	}
	row := wl.rows[sc.from+i]
	if sc.name == d.list && row.sym == d.sym { // over itself: nowhere
		return wlDrop{}, true
	}
	rowPx := max(1, gtx.Dp(wlRowHeight))
	if (int(p.Y)+wl.table.Offset())%rowPx < rowPx/2 {
		return wlDrop{ok: true, list: sc.name, before: row.sym, mark: wl.flatOf(sec, i)}, true
	}
	drop = wlDrop{ok: true, list: sc.name, mark: wl.flatOf(sec, i+1)}
	if i+1 < sc.n {
		drop.before = wl.rows[sc.from+i+1].sym
	}
	return drop, true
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
		pass := pointer.PassOp{}.Push(gtx.Ops)
		event.Op(gtx.Ops, d)
		pass.Pop()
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
	top := d.drop.mark*rowPx - wl.table.Offset() + (max(1, gtx.Dp(1))-line)/2
	paint.FillShape(gtx.Ops, th.Accent, clip.Rect{Min: image.Pt(0, top), Max: image.Pt(size.X, top+line)}.Op())
	ring := gtx.Dp(wlMarkRing)
	box := image.Rectangle{Max: image.Pt(ring, ring)}.Add(image.Pt(0, top+line/2-ring/2))
	paint.FillShape(gtx.Ops, th.Accent, clip.Ellipse(box).Op(gtx.Ops))
	paint.FillShape(gtx.Ops, dragColoursOf(th).ringFill, clip.Ellipse(box.Inset(line)).Op(gtx.Ops))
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
	paint.Fill(gtx.Ops, dragColoursOf(th).row)
	lgtx := gtx
	lgtx.Constraints = layout.Constraints{Max: image.Pt(max(0, size.X-2*gtx.Dp(wlGhostPad)), size.Y)}
	textH := th.Measure(gtx, "", kit.Roomy).Y
	defer op.Offset(image.Pt(gtx.Dp(wlGhostPad), (size.Y-textH)/2)).Push(gtx.Ops).Pop()
	th.Label(lgtx, d.ticker, kit.Roomy, th.Text)
}

// moveSymbol takes sym out of the list called from and puts it into the list called to, before the symbol
// before, or at its end when before is "" (watch.Move). It does nothing when from no longer has sym, which
// a browser tab may have changed, or when nothing would move.
func (s *Shell) moveSymbol(from, sym, to, before string) {
	s.update(func(st *state.State) {
		lists := watch.Lists(st)
		src, ok := lists.Get(from)
		if !ok || !slices.Contains(src, sym) {
			return
		}
		if !watch.Move(lists, from, sym, to, before) {
			return
		}
		if now, _ := lists.Get(to); from == to && slices.Equal(now, src) {
			return
		}
		st.Watchlists = lists
	})
}
