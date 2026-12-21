package kit

import (
	"image"

	"gioui.org/gesture"
	"gioui.org/io/key"
	"gioui.org/io/semantic"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
	"gioui.org/unit"
)

// Col is a column of a table.
type Col struct {
	Title string
	Width unit.Dp // with the 8 dp of padding at each side; 0: shares what is left
	Right bool    // right-aligned (numbers)
}

// Table is a List whose rows have cells in columns, with a line above each row and under the last one. Its
// RowHeight is 30 dp if it is 0, as in TradingView's watchlist: a line of 1 and 29 for the cells. It
// ignores List's Inset and Pad: a hovered or selected row is filled from side to side, and the columns
// say where the cells are.
//
// The titles can be clicked when the caller asks for it with SortClicked, and then show the pointer. The
// caller sorts the rows and sets SortBy and Desc, which put an arrow after the column's title.
type Table struct {
	Cols   []Col
	Header bool // a row with the titles, which stays at the top
	SortBy int  // column, -1: none
	Desc   bool
	List

	edges      []int // where the columns start, in device pixels, and where the last one ends
	titles     []*gesture.Click
	sortable   bool  // SortClicked was called
	sortClicks []int // not yet returned by SortClicked
}

// Lengths of a table, in dp. The heights are those of TradingView's watchlist
// (tradingview-ui-measurements.md, 6.1), whose titles are 14 px in the muted colour; (P) marks the
// browser UI's, which weren't measured.
const (
	tableRowHeight    = 30 // the line above a row and 29 for its cells
	tableHeaderHeight = 28 // with the line below the titles
	cellPad           = 8  // (P)
	sortGap           = 3  // (P) between a title and its arrow
)

// Layout draws the header and the rows in view of n. The table has all of the width and is as high as its
// rows with the header, or as gtx.Constraints.Max.Y if that is less.
//
// cell draws the content of a cell. It has at most the column's width less the padding and the row's height,
// and is put at the column's left or right, in the middle of the row.
func (t *Table) Layout(gtx layout.Context, th *Theme, n int, cell func(gtx layout.Context, row, col int, st RowState) layout.Dimensions) layout.Dimensions {
	t.sect = nil
	head := t.start(gtx)
	return t.layout(gtx, th, n, rowLook{height: tableRowHeight, line: true}, head,
		func(gtx layout.Context) {
			if t.Header {
				t.layoutHeader(gtx, th, head)
			}
		},
		func(gtx layout.Context, i int, st RowState) layout.Dimensions {
			for c := range t.Cols {
				m := op.Record(gtx.Ops)
				d := cell(t.cellContext(gtx, c), i, c, st)
				t.put(gtx, c, d, m.Stop())
			}
			return layout.Dimensions{Size: gtx.Constraints.Max}
		})
}

// LayoutSections is Layout for rows in sections under headings that stay, as List.LayoutSections: cell
// draws a cell of row i of a section.
func (t *Table) LayoutSections(gtx layout.Context, th *Theme, sections []Section, cell func(gtx layout.Context, section, row, col int, st RowState) layout.Dimensions) layout.Dimensions {
	n := t.setSections(sections)
	head := t.start(gtx)
	dims := t.layout(gtx, th, n, rowLook{height: tableRowHeight, line: true}, head,
		func(gtx layout.Context) {
			if t.Header {
				t.layoutHeader(gtx, th, head)
			}
		},
		func(gtx layout.Context, flat int, st RowState) layout.Dimensions {
			sec, i := t.SectionOf(flat)
			for c := range t.Cols {
				m := op.Record(gtx.Ops)
				d := cell(t.cellContext(gtx, c), sec, i, c, st)
				t.put(gtx, c, d, m.Stop())
			}
			return layout.Dimensions{Size: gtx.Constraints.Max}
		})
	t.heads = nil
	return dims
}

// start reads the titles' clicks and sets the columns, and returns the header's height in device pixels.
func (t *Table) start(gtx layout.Context) (head int) {
	// As in List's layout: a click found here is heard of in the next frame.
	if was := len(t.sortClicks); gtx.Enabled() {
		if t.updateTitles(gtx); len(t.sortClicks) > was {
			gtx.Execute(op.InvalidateCmd{})
		}
	} else {
		t.updateTitles(gtx)
	}
	t.columns(gtx, gtx.Constraints.Max.X)
	if t.Header {
		head = gtx.Dp(tableHeaderHeight)
	}
	return head
}

// cellContext is the context of a cell of column c in a row that has gtx: the column's width less the
// padding, and the row's height.
func (t *Table) cellContext(gtx layout.Context, c int) layout.Context {
	gtx.Constraints = layout.Constraints{Max: image.Pt(t.room(gtx, c), gtx.Constraints.Max.Y)}
	return gtx
}

// put draws a cell's content, d large, at its column's left or right in the middle of the row's height.
func (t *Table) put(gtx layout.Context, c int, d layout.Dimensions, content op.CallOp) {
	at := op.Offset(image.Pt(t.cellX(gtx, c, d.Size.X), (gtx.Constraints.Max.Y-d.Size.Y)/2)).Push(gtx.Ops)
	content.Add(gtx.Ops)
	at.Pop()
}

// Edges is where the columns start and where the last one ends, in device pixels from the table's left,
// as of the last Layout.
func (t *Table) Edges() []int { return t.edges }

// SortClicked is the column whose title was clicked, once for each click. A column without a title has none.
// As Clicked, it may be asked with a context without events for a table that is laid out with them.
func (t *Table) SortClicked(gtx layout.Context) (col int, ok bool) {
	t.sortable = true
	if gtx.Enabled() {
		t.updateTitles(gtx)
	}
	if len(t.sortClicks) == 0 {
		return -1, false
	}
	col = t.sortClicks[0]
	t.sortClicks = append(t.sortClicks[:0], t.sortClicks[1:]...)
	return col, true
}

// updateTitles reads the events of the header.
func (t *Table) updateTitles(gtx layout.Context) {
	if !t.sortable {
		return
	}
	for len(t.titles) < len(t.Cols) {
		t.titles = append(t.titles, new(gesture.Click))
	}
	if !gtx.Enabled() {
		t.sortClicks = t.sortClicks[:0]
		for _, c := range t.titles {
			*c = gesture.Click{}
		}
		return
	}
	for i, c := range t.titles[:len(t.Cols)] {
		for {
			e, ok := c.Update(gtx.Source)
			if !ok {
				break
			}
			switch e.Kind {
			case gesture.KindPress:
				gtx.Execute(key.FocusCmd{})
			case gesture.KindClick:
				t.sortClicks = append(t.sortClicks, i)
			}
		}
	}
}

// columns sets the columns' edges in a table of width device pixels.
func (t *Table) columns(gtx layout.Context, width int) {
	rest, sharing := width, 0
	for _, c := range t.Cols {
		if c.Width > 0 {
			rest -= gtx.Dp(c.Width)
		} else {
			sharing++
		}
	}
	rest = max(0, rest)
	t.edges = append(t.edges[:0], 0)
	x, shared := 0, 0
	for _, c := range t.Cols {
		if c.Width > 0 {
			x += gtx.Dp(c.Width)
		} else {
			// What rounding leaves goes to the columns in turn.
			x += rest*(shared+1)/sharing - rest*shared/sharing
			shared++
		}
		t.edges = append(t.edges, x)
	}
}

// room is how wide column c is inside its padding.
func (t *Table) room(gtx layout.Context, c int) int {
	return max(0, t.edges[c+1]-t.edges[c]-2*gtx.Dp(cellPad))
}

// CellX is where content of that width starts in column c, in device pixels from the table's left, as of the
// last Layout: a cell's own origin, for a cell that draws outside itself.
func (t *Table) CellX(gtx layout.Context, c, width int) int { return t.cellX(gtx, c, width) }

// cellX is where content of that width starts in column c.
func (t *Table) cellX(gtx layout.Context, c, width int) int {
	if t.Cols[c].Right {
		return t.edges[c+1] - gtx.Dp(cellPad) - width
	}
	return t.edges[c] + gtx.Dp(cellPad)
}

// layoutHeader draws the titles and the line below them.
func (t *Table) layoutHeader(gtx layout.Context, th *Theme, height int) {
	line := max(1, gtx.Dp(1))
	width := gtx.Constraints.Max.X
	paint.FillShape(gtx.Ops, th.Border, clip.Rect{Min: image.Pt(0, height-line), Max: image.Pt(width, height)}.Op())
	for c, col := range t.Cols {
		if col.Title == "" {
			continue
		}
		area := clip.Rect{Min: image.Pt(t.edges[c], 0), Max: image.Pt(t.edges[c+1], height)}.Push(gtx.Ops)
		colour := th.Muted
		if t.sortable && gtx.Enabled() {
			semantic.Button.Add(gtx.Ops)
			semantic.DescriptionOp(col.Title).Add(gtx.Ops)
			t.titles[c].Add(gtx.Ops)
			if t.titles[c].Hovered() {
				colour = th.Text
			}
		}
		lgtx := gtx
		lgtx.Constraints = layout.Constraints{Max: image.Pt(t.room(gtx, c), height)}
		var arrow string
		arrowWidth := 0 // with the gap
		if c == t.SortBy {
			arrow = "↑"
			if t.Desc {
				arrow = "↓"
			}
			arrowWidth = gtx.Dp(sortGap) + th.Measure(gtx, arrow, Roomy).X
			lgtx.Constraints.Max.X = max(0, lgtx.Constraints.Max.X-arrowWidth)
		}
		m := op.Record(gtx.Ops)
		d := th.Label(lgtx, col.Title, Roomy, colour)
		title := m.Stop()
		x := t.cellX(gtx, c, d.Size.X+arrowWidth)
		at := op.Offset(image.Pt(x, (height-line-d.Size.Y)/2)).Push(gtx.Ops)
		title.Add(gtx.Ops)
		if arrow != "" {
			after := op.Offset(image.Pt(d.Size.X+gtx.Dp(sortGap), 0)).Push(gtx.Ops)
			lgtx.Constraints.Max.X = arrowWidth
			th.Label(lgtx, arrow, Roomy, colour)
			after.Pop()
		}
		at.Pop()
		area.Pop()
	}
}
