package kit

import (
	"image"
	"image/color"
	"math"
	"unicode/utf8"

	"gioui.org/gesture"
	"gioui.org/io/event"
	"gioui.org/io/key"
	"gioui.org/io/pointer"
	"gioui.org/io/semantic"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
	"gioui.org/text"
	"gioui.org/unit"
	"golang.org/x/image/math/fixed"
)

// RowState is how a row is shown. The list draws the row's fill; the content may depend on it too, such as
// a button that is there while the row is hovered.
type RowState struct{ Hovered, Selected bool }

// List is rows of one height, one below the other. It lays out only those in view, so what a frame costs
// depends on the list's height and not on the number of rows. The caller keeps it between frames.
//
// It scrolls by the wheel, by its scrollbar, and to what ScrollTo and Move say. What it draws changes only
// with the hovered row, the scroll position and what the caller gives it: a pointer that moves within a row
// causes no frame.
//
// A press on a button that a row has is the button's alone, and the row stays hovered under it. A press on a
// row takes the keyboard's focus from a text field, as one on a button does.
type List struct {
	// RowHeight is every row's height. 0 is TradingView's: 32 dp, a row of the list of its Indicators
	// dialog, and 30 dp in a Table, a row of its watchlist with its line.
	RowHeight unit.Dp
	// HeadHeight is the height of a section's heading in LayoutSections, when it isn't a row's: TradingView's
	// watchlist has headings of 36 over rows of 30, and its calendar's days 40 over rows of 62. 0 is a row's
	// height.
	HeadHeight unit.Dp
	Selected   int // -1: none; drawn with SelectedFill
	// Chosen is whether a row is selected besides Selected, drawn as it is: the watchlist's rows picked with ⌘ or
	// ⇧ and a click. nil: none is.
	Chosen func(i int) bool
	// SelectedFill is the selected row's fill, the theme's Hover when it isn't set. TradingView's watchlist
	// fills the row being dragged with its colour of a selected row.
	SelectedFill color.NRGBA
	// Inset is how far inside the row's sides the fill of a hovered or selected row is, and Pad how far
	// its content is. 0 and 0 are TradingView's Indicators dialog's: the fill from side to side, the
	// content 10 dp in. Its symbol search's rows have 12 and 20. A Table ignores both.
	Inset, Pad unit.Dp

	// Heading is whether a row is the heading of a group, for ListGroup: it isn't hovered, selected or
	// clicked, and Move goes past it. nil: there are none.
	Heading func(i int) bool
	// Marked is whether a row has a line around it, as the row of the chart's symbol has in TradingView's
	// watchlist. nil: none has. MarkColour is the line's colour, the theme's Muted when it isn't set.
	Marked     func(i int) bool
	MarkColour color.NRGBA

	top      float64 // how many rows are above what is in view
	goal     int     // the row that ScrollTo asked for, plus 1
	scroller scroller
	bar      Scrollbar
	over     bool // the pointer is over the list; its address is the tag of that handler

	// Each row in view has one of the slots, whose addresses are the tags of the rows' handlers. Row i has
	// slot i-base, counted round and round. When the wheel moves another row under the pointer, base changes
	// so that this row gets the hovered slot. Otherwise Gio would only tell in the next frame which row is
	// hovered now, and until then the fill would move away with the old one.
	slots   []*rowSlot
	base    int
	pressed int   // the row the last press was on
	clicks  []int // not yet returned by Clicked
	doubles []int // the rows whose second click came in time for a double click, not yet returned by DoubleClicked

	wheelY  float32 // where the pointer was when the wheel turned, from the top of the first row in view
	wheeled bool    // it has turned since the last Layout

	// sect is the sections of the last LayoutSections, nil after a Layout. heads are theirs, kept only
	// while the list is laid out. stuck is the tag of the handler under the heading that stays at the top,
	// which keeps the pointer from the rows under it.
	sect  []section
	heads []Section
	stuck bool

	// Of the last Layout:
	first, end int // the rows in view
	off        int // how far it is scrolled, in device pixels
	most       int // how far it can be scrolled
	// stuckSec is the section whose heading stays at the top, -1 for none, and stuckAt where it is drawn.
	stuckSec int
	stuckAt  image.Rectangle
	rowPx    int  // a row's height
	headPx   int  // a section's heading's height: rowPx without HeadHeight
	scrolls  bool // not all rows are in view
}

// rowSlot is what the list knows of one of the rows in view.
type rowSlot struct {
	row     int // -1: none
	heading bool
	over    bool
	click   gesture.Click
}

// Lengths of a list, in dp. The row's height and corners are those of the list in TradingView's Indicators
// dialog (tradingview-ui-measurements.md, 8.1); (P) marks the browser UI's, which weren't measured.
const (
	listRowHeight = 32
	listRadius    = 8
	listPad       = 10 // (P) at a row's sides
	listGap       = 10 // (P) between a row's name and its meta text
	groupBottom   = 4  // (P) under a group's heading
)

// capsSpacing is between the letters of a heading in capitals, in a list and in a menu: TradingView's
// letter-spacing of 0.4 px at 11 px.
const capsSpacing unit.Sp = 0.4

// The line around a marked row, in dp: TradingView's watchlist draws 2 px with corners of 6 just inside
// the row (tradingview-ui-measurements.md, 6.4).
const (
	markWidth  = 2
	markRadius = 6
)

// rowLook is what rows look like.
type rowLook struct {
	height, pad, radius unit.Dp
	inset               unit.Dp // of the fill, at the sides
	// line is a line of 1 dp at the top of each row and under the last one, which is how TradingView's
	// watchlist has them: each row's content is under its line.
	line bool
}

// Section is a part of a list that LayoutSections lays out: rows under a heading.
type Section struct {
	Rows int
	// Head draws the heading, in a box as large as a row, or HeadHeight high. It is drawn at the section's top, and at the
	// list's top while the section's rows are under it, so it fills its box with the colour behind the
	// list. nil: the section has no heading.
	Head layout.Widget
	// Plain is for rows that aren't hovered, selected or clicked, such as a line that says the section is
	// empty.
	Plain bool
}

// section is what the list keeps of a Section: where it starts among all rows, counting headings.
type section struct {
	start, rows int
	head, plain bool
}

func (s section) len() int {
	if s.head {
		return s.rows + 1
	}
	return s.rows
}

// Layout draws the rows in view of n. The list has all of the width and is as high as its rows, or as
// gtx.Constraints.Max.Y if that is less.
//
// row draws the content of row i. It has the row's width less Pad (10 dp) at each side, at most the row's height,
// and is put in the middle of that.
func (l *List) Layout(gtx layout.Context, th *Theme, n int, row func(gtx layout.Context, i int, st RowState) layout.Dimensions) layout.Dimensions {
	l.sect = nil
	return l.layout(gtx, th, n, l.look(), 0, nil, row)
}

// look is what a List's rows look like; a Table has its own.
func (l *List) look() rowLook {
	pad := unit.Dp(listPad)
	if l.Pad > 0 {
		pad = l.Pad
	}
	return rowLook{height: listRowHeight, pad: pad, radius: listRadius, inset: l.Inset}
}

// LayoutSections is Layout for rows in sections, each under a heading that stays at the list's top while
// its rows scroll under it, until the next section's heading pushes it out. A heading is as high as a row, or
// HeadHeight.
//
// row draws row i of a section, as Layout's does. Clicked, Hovered, Selected, Marked, ScrollTo, Move and
// InView count every heading and row from the list's top: SectionOf and FlatOf go between the two. The
// list's own Heading isn't asked.
func (l *List) LayoutSections(gtx layout.Context, th *Theme, sections []Section, row func(gtx layout.Context, section, i int, st RowState) layout.Dimensions) layout.Dimensions {
	n := l.setSections(sections)
	d := l.layout(gtx, th, n, l.look(), 0, nil, func(gtx layout.Context, flat int, st RowState) layout.Dimensions {
		sec, i := l.SectionOf(flat)
		return row(gtx, sec, i, st)
	})
	l.heads = nil
	return d
}

// setSections makes sections those of the list and returns how many rows they have with their headings.
// Whoever calls it sets heads to nil after the layout.
func (l *List) setSections(sections []Section) (n int) {
	if l.sect == nil {
		l.sect = []section{}
	}
	l.sect = l.sect[:0]
	for _, s := range sections {
		sec := section{start: n, rows: max(s.Rows, 0), head: s.Head != nil, plain: s.Plain}
		l.sect = append(l.sect, sec)
		n += sec.len()
	}
	l.heads = sections
	return n
}

// SectionOf is the section and the row in it that is at flat, counted from the list's top with the
// headings, as of the last LayoutSections. A heading is row -1 of its section. Past the end both are -1.
func (l *List) SectionOf(flat int) (section, i int) {
	for k, s := range l.sect {
		if flat >= s.start && flat < s.start+s.len() {
			i = flat - s.start
			if s.head {
				i--
			}
			return k, i
		}
	}
	return -1, -1
}

// FlatOf is where row i of a section is, counted from the list's top with the headings, as of the last
// LayoutSections; -1 for the section's heading. It is -1 for a row that isn't there.
func (l *List) FlatOf(section, i int) int {
	if section < 0 || section >= len(l.sect) {
		return -1
	}
	s := l.sect[section]
	if i < -1 || i >= s.rows || i == -1 && !s.head {
		return -1
	}
	if s.head {
		i++
	}
	return s.start + i
}

// Clicked is the row that was clicked, once for each click. It is a row of the last frame, so ask for it
// before changing what the rows are.
//
// It may be asked with a context without events, such as the window's content's while a dialog is open,
// for a list that is laid out with events, as one in a dialog is: the clicks that Layout found are
// returned, and the list keeps what it knows of the pointer. A list that is laid out without events
// forgets its clicks.
func (l *List) Clicked(gtx layout.Context) (int, bool) {
	if gtx.Enabled() {
		l.update(gtx)
	}
	if len(l.clicks) == 0 {
		return -1, false
	}
	i := l.clicks[0]
	l.clicks = append(l.clicks[:0], l.clicks[1:]...)
	return i, true
}

// DoubleClicked is the row that was double clicked, once for each double click. The two clicks of it were
// also reported by Clicked.
func (l *List) DoubleClicked(gtx layout.Context) (int, bool) {
	if gtx.Enabled() {
		l.update(gtx)
	}
	if len(l.doubles) == 0 {
		return -1, false
	}
	i := l.doubles[0]
	l.doubles = append(l.doubles[:0], l.doubles[1:]...)
	return i, true
}

// Hovered is the row the pointer is over, or -1.
func (l *List) Hovered() int {
	for _, s := range l.slots {
		if s.over && !s.heading {
			return s.row
		}
	}
	return -1
}

// Offset is how far the list is scrolled, in device pixels, as of the last Layout: row i's top is RowTop(i)
// down from the list's top, less that.
func (l *List) Offset() int { return l.off }

// RowTop is how far row flat's top is under the top of the list's first row, in device pixels, as of the
// last Layout, counting the headings of LayoutSections at their own height. RowTop of the number of rows is
// where the last one ends.
func (l *List) RowTop(flat int) int {
	if l.headPx == l.rowPx || len(l.sect) == 0 {
		return flat * l.rowPx
	}
	heads := 0
	for _, s := range l.sect {
		if s.head && s.start < flat {
			heads++
		}
	}
	return (flat-heads)*l.rowPx + heads*l.headPx
}

// RowAt is the row that is y device pixels under the top of the list's first row, counted from the list's
// top with the headings, and how far into it y is, as of the last Layout. It doesn't stop at the last row:
// under it the rows go on at a row's height.
func (l *List) RowAt(y int) (flat, into int) {
	rowPx := max(l.rowPx, 1)
	if l.headPx == l.rowPx || len(l.sect) == 0 {
		flat = y / rowPx
		if y < 0 {
			flat = -((-y + rowPx - 1) / rowPx)
		}
		return flat, y - flat*rowPx
	}
	top := 0
	for _, s := range l.sect {
		if s.head {
			if y < top+l.headPx {
				return s.start, y - top
			}
			top += l.headPx
		}
		if y < top+s.rows*rowPx {
			i := max(0, (y-top)/rowPx)
			return s.start + s.len() - s.rows + i, y - top - i*rowPx
		}
		top += s.rows * rowPx
	}
	n := 0
	if k := len(l.sect); k > 0 {
		n = l.sect[k-1].start + l.sect[k-1].len()
	}
	i := (y - top) / rowPx
	return n + i, y - top - i*rowPx
}

// ScrollBy scrolls the list by px device pixels in the next Layout, towards its end for a positive px, no
// further than its ends. It is for before the frame's Layout.
func (l *List) ScrollBy(px float32) {
	if l.rowPx > 0 {
		l.top = max(0, l.top+float64(px)/float64(l.rowPx))
	}
}

// Stuck is the section whose heading stays at the list's top over the rows under it, -1 for none, and where
// that heading is, in device pixels from the list's top left, as of the last LayoutSections. A point in it
// is on the heading, not on the row under it.
func (l *List) Stuck() (section int, at image.Rectangle) {
	if l.sect == nil {
		return -1, image.Rectangle{}
	}
	return l.stuckSec, l.stuckAt
}

// ScrollbarWidth is how wide the scrollbar's strip at the list's right edge is, in device pixels, as of
// the last Layout: 0 when everything is in view and there is no scrollbar. A press there is the
// scrollbar's.
func (l *List) ScrollbarWidth(gtx layout.Context) int {
	if !l.scrolls {
		return 0
	}
	return gtx.Dp(scrollbarWidth)
}

// CanScroll is whether the list can scroll towards its start and towards its end from where the last
// Layout put it.
func (l *List) CanScroll() (back, on bool) { return l.off > 0, l.off < l.most }

// InView is the rows that the last frame had, from first to before end. What changes only other rows
// needs no frame.
func (l *List) InView() (first, end int) { return l.first, l.end }

// Move moves Selected by delta of n rows, as the arrow keys do, up to the first and the last, and scrolls it
// into view. From none it goes to the first. It is for before the frame's Layout.
func (l *List) Move(delta, n int) {
	i := max(min(l.Selected, n-1), -1)
	step := 1
	if delta < 0 {
		step, delta = -1, -delta
	}
	for ; delta > 0; delta-- {
		next := i + step
		for next >= 0 && next < n && l.heading(next) {
			next += step
		}
		if next < 0 || next >= n {
			break
		}
		i = next
	}
	for i < 0 || i < n && l.heading(i) {
		i++
	}
	if i >= n { // there is nothing to select
		return
	}
	l.Selected = i
	l.ScrollTo(i)
}

// ScrollTo scrolls row i into view in the next Layout, no further than needed for that. If the rows above it
// are headings, they come into view with it.
func (l *List) ScrollTo(i int) { l.goal = max(i, 0) + 1 }

// heading is whether row i isn't one to hover, select or click: a heading, or a row of a plain section.
func (l *List) heading(i int) bool {
	if l.sect != nil {
		sec, k := l.SectionOf(i)
		return sec < 0 || k < 0 || l.sect[sec].plain
	}
	return l.Heading != nil && l.Heading(i)
}

// headOf is the section whose heading is at flat, or -1.
func (l *List) headOf(flat int) int {
	if l.sect == nil {
		return -1
	}
	if sec, k := l.SectionOf(flat); sec >= 0 && k < 0 {
		return sec
	}
	return -1
}

// update reads the events of the rows.
func (l *List) update(gtx layout.Context) {
	if !gtx.Enabled() {
		l.over, l.wheeled, l.pressed, l.clicks = false, false, -1, l.clicks[:0]
		for _, s := range l.slots {
			s.over, s.click = false, gesture.Click{}
		}
		return
	}
	const enterLeave = pointer.Enter | pointer.Leave | pointer.Cancel
	for {
		ev, ok := gtx.Event(pointer.Filter{Target: &l.over, Kinds: enterLeave})
		if !ok {
			break
		}
		if e, ok := ev.(pointer.Event); ok {
			l.over = e.Kind == pointer.Enter
		}
	}
	// The handler under the heading that stays is only in the rows' way.
	for {
		if _, ok := gtx.Event(pointer.Filter{Target: &l.stuck, Kinds: pointer.Press | pointer.Release}); !ok {
			break
		}
	}
	// A row has no use for the wheel, only for where the pointer is then. It doesn't ask when there is
	// nothing to scroll, as each event it gets is a frame.
	kinds := enterLeave
	if l.scrolls {
		kinds |= pointer.Scroll
	}
	for _, s := range l.slots {
		for {
			ev, ok := gtx.Event(pointer.Filter{Target: s, Kinds: kinds})
			if !ok {
				break
			}
			e, ok := ev.(pointer.Event)
			switch {
			case !ok:
			case e.Kind != pointer.Scroll:
				s.over = e.Kind == pointer.Enter
			case s.row < 0:
			case e.Source == pointer.Mouse:
				l.wheelY, l.wheeled = float32(l.RowTop(s.row)-l.off)+e.Position.Y, true
			default:
				// The focus went to something in a row that is partly out of view. Gio scrolls until that
				// row's part in view is full of it, which isn't all of it.
				l.ScrollTo(s.row)
			}
		}
		for {
			e, ok := s.click.Update(gtx.Source)
			if !ok {
				break
			}
			switch e.Kind {
			case gesture.KindPress:
				gtx.Execute(key.FocusCmd{})
				l.pressed = s.row
			case gesture.KindClick:
				// The wheel may have brought another row under the pointer.
				if s.row >= 0 && s.row == l.pressed && !s.heading {
					l.clicks = append(l.clicks, s.row)
					if e.NumClicks == 2 {
						l.doubles = append(l.doubles, s.row)
					}
				}
			}
		}
	}
}

// layout draws the list below a header of head device pixels, which stays while the rows scroll.
func (l *List) layout(
	gtx layout.Context, th *Theme, n int, look rowLook, head int, header func(gtx layout.Context),
	row func(gtx layout.Context, i int, st RowState) layout.Dimensions,
) layout.Dimensions {
	height := look.height
	if l.RowHeight > 0 {
		height = l.RowHeight
	}
	rowPx := max(1, gtx.Dp(height))
	headPx := rowPx
	if l.HeadHeight > 0 && l.heads != nil {
		headPx = max(1, gtx.Dp(l.HeadHeight))
	}
	// Where the rows are goes by the heights of this frame, also for the pointer's row of the last one.
	wasRowPx := l.rowPx
	l.rowPx, l.headPx = rowPx, headPx
	total := l.RowTop(n)
	if look.line && n > 0 {
		total += max(1, gtx.Dp(1)) // the line under the last row
	}
	width := gtx.Constraints.Max.X
	view := max(0, min(max(total, gtx.Constraints.Min.Y-head), gtx.Constraints.Max.Y-head))
	most := max(0, total-view) // how far it can scroll
	l.scrolls = most > 0 && view > 0

	for len(l.slots) < view/min(rowPx, headPx)+2 {
		l.slots = append(l.slots, &rowSlot{row: -1})
	}
	// A click that is found here wasn't there for a Clicked before this Layout: that of a caller who asks
	// with a context without events. It hears of it in the next frame.
	if was := len(l.clicks); gtx.Enabled() {
		if l.update(gtx); len(l.clicks) > was {
			gtx.Execute(op.InvalidateCmd{})
		}
	} else {
		l.update(gtx)
	}
	kept := l.clicks[:0]
	for _, i := range l.clicks {
		if i < n {
			kept = append(kept, i)
		}
	}
	l.clicks = kept

	was := min(int(math.Round(l.top*float64(rowPx))), most)
	off := was + l.scroller.update(gtx, was, most-was)
	if l.goal > 0 && n > 0 {
		i := min(l.goal, n) - 1
		above := i
		for above > 0 && l.heading(above-1) {
			above--
		}
		off = max(min(off, l.RowTop(above)), l.RowTop(i+1)-view)
		off = min(off, l.RowTop(i)) // a view that isn't as high as a row
	}
	l.goal = 0
	off = max(0, min(off, most))

	var bar op.CallOp
	if l.scrolls {
		bgtx := gtx
		bgtx.Constraints = layout.Constraints{Max: image.Pt(width, view)}
		m := op.Record(gtx.Ops)
		Scroll(bgtx, th, &l.bar, l.over, float32(off)/float32(total), float32(off+view)/float32(total))
		bar = m.Stop()
		off = max(0, min(off+int(math.Round(float64(l.bar.ScrollDistance())*float64(total))), most))
	}

	// The hovered slot goes to the row that is under the pointer now.
	for k, s := range l.slots {
		if s.over && s.row >= 0 {
			under := s.row
			switch y := int(l.wheelY); {
			case l.wheeled && y >= 0 && y < view:
				under, _ = l.RowAt(off + y)
			case off != l.off && rowPx == wasRowPx:
				// Move or ScrollTo, or the thumb: the rows went by under a pointer that rests, which is
				// now over the row that many rows on. Where in its row it is isn't known, so by a part of
				// a row this is the nearer one, until Gio says which it is, in the next frame.
				under, _ = l.RowAt(l.RowTop(s.row) + off - l.off + rowPx/2)
			}
			l.base = under - k
		}
		s.row = -1
	}
	l.wheeled = false
	// Without rows the place is kept for when they are back, as after loading them again.
	if n > 0 {
		l.top = float64(off) / float64(rowPx)
	}
	l.off, l.most = off, most
	l.first, _ = l.RowAt(off)
	l.end, _ = l.RowAt(off + view - 1)
	l.first, l.end = min(l.first, n), min(l.end+1, n)
	if view <= 0 {
		l.end = l.first
	}

	size := image.Pt(width, head+view)
	area := clip.Rect{Max: size}.Push(gtx.Ops)
	if l.scrolls && gtx.Enabled() {
		event.Op(gtx.Ops, &l.over)
		l.scroller.add(gtx.Ops)
	}
	if header != nil {
		header(gtx)
	}
	// The heading that stays: that of the section the first row in view is of, once its own place is
	// above the list's top. The next section's heading pushes it up and out.
	stuck, stuckY := -1, 0
	if l.heads != nil && l.first < l.end {
		if sec, _ := l.SectionOf(l.first); sec >= 0 && l.sect[sec].head && l.RowTop(l.sect[sec].start) < off {
			stuck = sec
			if sec+1 < len(l.sect) && l.sect[sec+1].head {
				stuckY = min(0, l.RowTop(l.sect[sec+1].start)-off-headPx)
			}
		}
	}
	rows := clip.Rect{Min: image.Pt(0, head), Max: size}.Push(gtx.Ops)
	for i := l.first; i < l.end; i++ {
		k := (i - l.base) % len(l.slots)
		if k < 0 {
			k += len(l.slots)
		}
		s := l.slots[k]
		s.row, s.heading = i, l.heading(i)
		if sec := l.headOf(i); sec >= 0 && l.heads != nil {
			s.over = false    // a heading has no handler of the row's: the pointer isn't heard of here
			if sec != stuck { // the one that stays is drawn once, below
				at := op.Offset(image.Pt(0, head+l.RowTop(i)-off)).Push(gtx.Ops)
				l.layoutHead(gtx, image.Pt(width, headPx), l.heads[sec].Head)
				at.Pop()
			}
			continue
		}
		at := op.Offset(image.Pt(0, head+l.RowTop(i)-off)).Push(gtx.Ops)
		l.layoutRow(gtx, th, look, image.Pt(width, rowPx), s, row)
		at.Pop()
	}
	if look.line && n > 0 {
		y := head + l.RowTop(n) - off
		paint.FillShape(gtx.Ops, th.Hover, clip.Rect{Min: image.Pt(0, y), Max: image.Pt(width, y+max(1, gtx.Dp(1)))}.Op())
	}
	l.stuckSec, l.stuckAt = stuck, image.Rectangle{}
	if stuck >= 0 {
		l.stuckAt = image.Rect(0, head+stuckY, width, head+stuckY+headPx).Intersect(image.Rect(0, head, width, head+view))
		at := op.Offset(image.Pt(0, head+stuckY)).Push(gtx.Ops)
		under := clip.Rect{Max: image.Pt(width, headPx)}.Push(gtx.Ops)
		if gtx.Enabled() {
			event.Op(gtx.Ops, &l.stuck)
		}
		under.Pop()
		l.layoutHead(gtx, image.Pt(width, headPx), l.heads[stuck].Head)
		at.Pop()
	}
	rows.Pop()
	if l.scrolls {
		at := op.Offset(image.Pt(width-gtx.Dp(scrollbarWidth), head)).Push(gtx.Ops)
		bar.Add(gtx.Ops)
		at.Pop()
	}
	area.Pop()
	return layout.Dimensions{Size: size}
}

// layoutRow draws the row that s has.
func (l *List) layoutRow(
	gtx layout.Context, th *Theme, look rowLook, size image.Point, s *rowSlot,
	row func(gtx layout.Context, i int, st RowState) layout.Dimensions,
) {
	st := RowState{Hovered: s.over && !s.heading, Selected: (s.row == l.Selected || l.Chosen != nil && l.Chosen(s.row)) && !s.heading}
	whole := size
	defer clip.Rect{Max: size}.Push(gtx.Ops).Pop()
	if !s.heading {
		semantic.SelectedOp(st.Selected).Add(gtx.Ops)
	}
	if gtx.Enabled() {
		event.Op(gtx.Ops, s)
		// The handler for clicks is under the content and not around it, so a button in the row hides it.
		// Text doesn't: only handlers hide others.
		under := clip.Rect{Max: size}.Push(gtx.Ops)
		s.click.Add(gtx.Ops)
		under.Pop()
	}
	if st.Hovered || st.Selected {
		fill := th.Hover
		if st.Selected && l.SelectedFill != (color.NRGBA{}) {
			fill = l.SelectedFill
		}
		in := gtx.Dp(look.inset)
		Fill(gtx, image.Rect(in, 0, size.X-in, size.Y), gtx.Dp(look.radius), fill)
	}
	top := 0
	if look.line {
		// TradingView's border-table has the values of the fill under the pointer in both themes.
		top = max(1, gtx.Dp(1))
		paint.FillShape(gtx.Ops, th.Hover, clip.Rect{Max: image.Pt(size.X, top)}.Op())
		size.Y -= top
	}
	pad := gtx.Dp(look.pad)
	cgtx := gtx
	cgtx.Constraints = layout.Constraints{Max: image.Pt(max(0, size.X-2*pad), size.Y)}
	cgtx.Constraints.Min.X = cgtx.Constraints.Max.X
	m := op.Record(gtx.Ops)
	d := row(cgtx, s.row, st)
	content := m.Stop()
	at := op.Offset(image.Pt(pad, top+(size.Y-d.Size.Y)/2)).Push(gtx.Ops)
	content.Add(gtx.Ops)
	at.Pop()
	if l.Marked != nil && !s.heading && l.Marked(s.row) {
		col := l.MarkColour
		if col == (color.NRGBA{}) {
			col = th.Muted
		}
		outer := image.Rectangle{Min: image.Pt(0, top), Max: whole}
		w, r := gtx.Dp(markWidth), gtx.Dp(markRadius)
		ring(gtx.Ops, outer, r, outer.Inset(w), max(0, r-w), col)
	}
}

// layoutHead draws a section's heading in a box of size.
func (l *List) layoutHead(gtx layout.Context, size image.Point, head layout.Widget) {
	defer clip.Rect{Max: size}.Push(gtx.Ops).Pop()
	gtx.Constraints = layout.Exact(size)
	head(gtx)
}

// ListItem is the content of a row with a name in 14 sp, as TradingView's rows have it, and at its right a
// text about it in Small and Muted, or "". A name that has no room is cut off.
func ListItem(gtx layout.Context, th *Theme, name, meta string) layout.Dimensions {
	width := gtx.Constraints.Max.X
	gtx.Constraints.Min = image.Point{}
	var right layout.Dimensions
	var text op.CallOp
	if meta != "" {
		m := op.Record(gtx.Ops)
		right = th.Label(gtx, meta, Small, th.Muted)
		text = m.Stop()
		gtx.Constraints.Max.X = max(0, width-right.Size.X-gtx.Dp(listGap))
	}
	left := th.Label(gtx, name, Roomy, th.Text)
	if meta != "" { // on the name's baseline
		y := left.Size.Y - left.Baseline - (right.Size.Y - right.Baseline)
		at := op.Offset(image.Pt(width-right.Size.X, y)).Push(gtx.Ops)
		text.Add(gtx.Ops)
		at.Pop()
	}
	return layout.Dimensions{Size: image.Pt(width, left.Size.Y), Baseline: left.Baseline}
}

// ListGroup is the content of a row that is a group's heading: Tiny with its letters apart, at the bottom of
// the row. title is in capitals, and col is Muted except for a group that stands out.
func ListGroup(gtx layout.Context, th *Theme, title string, col color.NRGBA) layout.Dimensions {
	size := gtx.Constraints.Max
	_, sp := th.face(Tiny)
	y := size.Y - gtx.Dp(groupBottom) - lineBox(gtx, sp)
	defer op.Offset(image.Pt(0, y)).Push(gtx.Ops).Pop()
	th.spaced(gtx, title, Tiny, col)
	return layout.Dimensions{Size: size}
}

// Caps draws s, a heading in capitals, in style st with TradingView's letter-spacing of 0.4 px at 11 px, at
// the origin in a line's height.
func (th *Theme) Caps(gtx layout.Context, s string, st TextStyle, col color.NRGBA) layout.Dimensions {
	return th.spaced(gtx, s, st, col)
}

// spaced is Label with capsSpacing after each letter, as CSS's letter-spacing.
func (th *Theme) spaced(gtx layout.Context, s string, st TextStyle, col color.NRGBA) layout.Dimensions {
	_, size := th.face(st)
	space := fixed.Int26_6(math.Round(float64(capsSpacing) * float64(gtx.Metric.PxPerSp) * 64))
	height := lineBox(gtx, size)
	th.shape(gtx, s, st, max(0, gtx.Constraints.Max.X-(space*fixed.Int26_6(utf8.RuneCountInString(s))).Ceil()))

	width, base := 0, 0
	var moved fixed.Int26_6
	var buf [32]text.Glyph
	path := buf[:0]
	for g, ok := th.Shaper.NextGlyph(); ok; g, ok = th.Shaper.NextGlyph() {
		if base == 0 {
			ascent, descent := g.Ascent.Ceil(), g.Descent.Ceil()
			base = int(math.Round(float64(height-ascent-descent)/2)) + ascent
		}
		g.X += moved
		if g.Flags&text.FlagClusterBreak != 0 {
			moved += space
		}
		width = max(width, (g.X + g.Advance + space).Ceil())
		if path = append(path, g); len(path) == cap(path) {
			th.fillGlyphsAt(gtx.Ops, path, base, col)
			path = path[:0]
		}
	}
	th.fillGlyphsAt(gtx.Ops, path, base, col)

	box := clip.Rect{Max: image.Pt(width, height)}.Push(gtx.Ops)
	semantic.LabelOp(s).Add(gtx.Ops)
	box.Pop()
	outer := gtx.Constraints.Constrain(image.Pt(width, height))
	return layout.Dimensions{Size: outer, Baseline: outer.Y - base}
}
