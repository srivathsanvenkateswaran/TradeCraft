package shell

import (
	"cmp"
	"image"
	"slices"
	"strings"
	"time"

	"gioui.org/layout"
	"gioui.org/op"

	"tradecraft/internal/desktop/icons"
	"tradecraft/internal/desktop/kit"
	"tradecraft/internal/desktop/layouts"
	"tradecraft/internal/state"
)

// The Load layout dialog ("Open layout…" and "."): every layout, with its charts and the time it was last
// saved, a search field over them, the sort by a column's title, a row's click to open it and its × to
// delete it. TradingView's wasn't measured ([A]); its size, columns and wording here are (P).
const (
	loadDialogWidth = 640 // (P)
	loadListHigh    = 360 // the most the list is high, in dp (P)
	loadFieldGap    = 12  // between the field and the list (P)
	loadDeleteCol   = 40  // the column of a row's ×
	loadDeleteSize  = 24
	loadDeleteIcon  = 18
	loadDeleteR     = 4
)

// The columns, and the sorts that Prefs.Charts.LoadSort keeps: by name, or by the time saved, newest first
// by default (P).
const (
	loadColName = iota
	loadColCharts
	loadColModified
	loadColDelete

	loadSortName     = "name"
	loadSortNameDesc = "-name"
	loadSortTime     = "modified"
	loadSortTimeDesc = "-modified"
)

// loadRow is a layout as a row of the dialog.
type loadRow struct {
	id, name, charts string
	updated          float64 // ms since 1970, 0 for never
	open             bool    // the shell's own
}

// loadDialog is the Load layout dialog.
type loadDialog struct {
	dialog kit.Dialog
	field  kit.TextField
	table  kit.Table
	del    kit.Area // the hovered row's ×
	delOf  string   // the layout the × deletes
	rows   []loadRow
	focus  bool
	// confirm asks before a layout is deleted.
	confirm         kit.Dialog
	keep, deleteBtn kit.Button
	deleting        string
}

func (d *loadDialog) init(s *Shell) {
	d.dialog = kit.Dialog{Title: "Open layout", Width: loadDialogWidth, Fitted: true, Body: s.layoutLoadDialog}
	d.field.Placeholder = "Search"
	d.table = kit.Table{Header: true, SortBy: -1, Cols: []kit.Col{
		{Title: "Layout name"}, {Title: "Charts"}, {Title: "Modified", Width: 160}, {Width: loadDeleteCol},
	}}
	d.keep = kit.Button{Label: "Cancel"}
	d.deleteBtn = kit.Button{Label: "Delete", Kind: kit.Danger}
	// Enter is Cancel: a key held a moment too long loses no layout.
	d.confirm = kit.Dialog{Body: s.layoutLoadConfirm, Foot: []*kit.Button{&d.keep, &d.deleteBtn}, Default: &d.keep}
}

// openLoadDialog opens the Load layout dialog with its field empty and the keyboard in it.
func (s *Shell) openLoadDialog() {
	d := &s.book.load
	if d.dialog.Body == nil {
		d.init(s)
	}
	d.field.SetText("")
	d.focus = true
	d.loadRows(s)
	d.dialog.Open(&s.host, &s.book.button.more.Button)
}

// loadSort is the sort the dialog shows by.
func (s *Shell) loadSort() string {
	sort := loadSortTimeDesc
	s.prefs.view(func(p *Prefs) {
		switch p.Charts.LoadSort {
		case loadSortName, loadSortNameDesc, loadSortTime, loadSortTimeDesc:
			sort = p.Charts.LoadSort
		}
	})
	return sort
}

// loadRows is the state's layouts that match the field, sorted.
func (d *loadDialog) loadRows(s *Shell) {
	q := strings.ToLower(strings.TrimSpace(d.field.Text()))
	d.rows = d.rows[:0]
	s.cfg.State.View(func(st *state.State) {
		if !st.HasLayouts() {
			o := layouts.OpenOf(st, "")
			d.rows = append(d.rows, loadRow{name: o.Name, charts: chartsOf(o), open: true})
			return
		}
		for _, id := range st.Layouts.Keys() {
			o := layouts.OpenOf(st, id)
			l, _ := st.Layouts.Get(id)
			r := loadRow{id: id, name: o.Name, charts: chartsOf(o), open: id == s.layoutID}
			if l.Updated != nil {
				r.updated = *l.Updated
			}
			d.rows = append(d.rows, r)
		}
	})
	if q != "" {
		d.rows = slices.DeleteFunc(d.rows, func(r loadRow) bool {
			return !strings.Contains(strings.ToLower(r.name), q) && !strings.Contains(strings.ToLower(r.charts), q)
		})
	}
	sort := s.loadSort()
	slices.SortStableFunc(d.rows, func(a, b loadRow) int {
		switch sort {
		case loadSortName:
			return cmp.Or(cmp.Compare(strings.ToLower(a.name), strings.ToLower(b.name)), cmp.Compare(a.id, b.id))
		case loadSortNameDesc:
			return cmp.Or(cmp.Compare(strings.ToLower(b.name), strings.ToLower(a.name)), cmp.Compare(a.id, b.id))
		case loadSortTime:
			return cmp.Or(cmp.Compare(a.updated, b.updated), cmp.Compare(a.id, b.id))
		}
		return cmp.Or(cmp.Compare(b.updated, a.updated), cmp.Compare(a.id, b.id))
	})
	// The shell's own layout is the selected row.
	d.table.Selected = slices.IndexFunc(d.rows, func(r loadRow) bool { return r.open })
	d.table.SortBy, d.table.Desc = loadColModified, sort == loadSortTimeDesc
	if sort == loadSortName || sort == loadSortNameDesc {
		d.table.SortBy, d.table.Desc = loadColName, sort == loadSortNameDesc
	}
}

// chartsOf is the charts column of a layout: its charts' symbols without their exchange, each once, in grid
// order.
func chartsOf(o layouts.Open) string {
	g, _ := layouts.Of(o.Grid)
	var syms []string
	for i := range g.Count {
		v := slotViewOf(o.Panes, i)
		sym := v.Symbol
		if k := strings.LastIndexByte(sym, ':'); k >= 0 {
			sym = sym[k+1:]
		}
		if !slices.Contains(syms, sym) {
			syms = append(syms, sym)
		}
	}
	return strings.Join(syms, ", ")
}

// modifiedText is a row's time saved, in the chart's time zone: UTC when the chart shows UTC.
func (s *Shell) modifiedText(ms float64) string {
	if ms <= 0 {
		return ""
	}
	t := time.UnixMilli(int64(ms))
	if s.shown.UTC {
		t = t.UTC()
	} else {
		t = t.Local()
	}
	return t.Format("2 Jan 2006 15:04")
}

// layoutLoadDialog is the dialog's body: the field, and the table under it.
func (s *Shell) layoutLoadDialog(gtx layout.Context) layout.Dimensions {
	d := &s.book.load
	if d.focus {
		d.focus = false
		d.field.Focus(gtx)
	}
	if d.field.Escaped(gtx) {
		d.dialog.Close(&s.host)
		return layout.Dimensions{}
	}
	if d.field.Changed(gtx) {
		d.loadRows(s)
	}
	if col, ok := d.table.SortClicked(gtx); ok {
		s.sortLoad(col)
	}
	if d.del.Clicked(gtx) && d.delOf != "" {
		d.askDelete(s, d.delOf)
	}
	if i, ok := d.table.Clicked(gtx); ok && i < len(d.rows) {
		id := d.rows[i].id
		d.dialog.Close(&s.host)
		if id != "" {
			s.beforeLeaving(func() { s.openLayout(id) })
		}
		return layout.Dimensions{}
	}
	if _, ok := d.field.Submitted(gtx); ok && len(d.rows) > 0 && d.rows[0].id != "" {
		id := d.rows[0].id
		d.dialog.Close(&s.host)
		s.beforeLeaving(func() { s.openLayout(id) })
		return layout.Dimensions{}
	}
	pad := gtx.Dp(dialogPadding)
	fg := gtx
	fg.Constraints.Min.X, fg.Constraints.Max.X = 0, gtx.Constraints.Max.X-2*pad
	t := op.Offset(image.Pt(pad, 0)).Push(gtx.Ops)
	fd := d.field.Layout(fg, s.th, &s.focus)
	t.Pop()
	y := fd.Size.Y + gtx.Dp(loadFieldGap)
	tg := gtx
	tg.Constraints.Min = image.Point{}
	tg.Constraints.Max.Y = max(0, min(gtx.Constraints.Max.Y-y, gtx.Dp(loadListHigh)))
	t = op.Offset(image.Pt(0, y)).Push(gtx.Ops)
	d.delOf = ""
	td := d.table.Layout(tg, s.th, len(d.rows), func(gtx layout.Context, row, col int, st kit.RowState) layout.Dimensions {
		return s.loadCell(gtx, row, col, st)
	})
	t.Pop()
	return layout.Dimensions{Size: image.Pt(gtx.Constraints.Max.X, y+td.Size.Y)}
}

// dialogPadding is the kit dialog's padding at the sides, which a Fitted body keeps for its field itself.
const dialogPadding = 20

// loadCell draws a cell of the table.
func (s *Shell) loadCell(gtx layout.Context, row, col int, st kit.RowState) layout.Dimensions {
	d, th := &s.book.load, s.th
	r := d.rows[row]
	switch col {
	case loadColName:
		return th.Label(gtx, r.name, kit.Roomy, th.Text)
	case loadColCharts:
		return th.Label(gtx, r.charts, kit.Roomy, th.Muted)
	case loadColModified:
		return th.Label(gtx, s.modifiedText(r.updated), kit.Roomy, th.Muted)
	}
	size := gtx.Dp(loadDeleteSize)
	if !st.Hovered || r.id == "" {
		return layout.Dimensions{Size: image.Pt(size, size)}
	}
	b := &d.del
	b.Label = "Delete " + r.name
	d.delOf = r.id
	if b.Hovered() {
		kit.Fill(gtx, image.Rectangle{Max: image.Pt(size, size)}, gtx.Dp(loadDeleteR), th.Hover)
	}
	in := (size - gtx.Dp(loadDeleteIcon)) / 2
	t := op.Offset(image.Pt(in, in)).Push(gtx.Ops)
	icons.Close.Draw(gtx, loadDeleteIcon, th.Text)
	t.Pop()
	b.Layout(gtx, th, image.Pt(size, size), loadDeleteR)
	return layout.Dimensions{Size: image.Pt(size, size)}
}

// sortLoad sorts the dialog by the column whose title was clicked: a second click on the same one turns the
// order round. The sort is remembered for the surface (Prefs.Charts.LoadSort).
func (s *Shell) sortLoad(col int) {
	sort := s.loadSort()
	switch col {
	case loadColName:
		sort = map[bool]string{true: loadSortNameDesc, false: loadSortName}[sort == loadSortName]
	case loadColModified:
		sort = map[bool]string{true: loadSortTime, false: loadSortTimeDesc}[sort == loadSortTimeDesc]
	default:
		return
	}
	s.prefs.change(func(p *Prefs) bool {
		if p.Charts.LoadSort == sort {
			return false
		}
		p.Charts.LoadSort = sort
		return true
	})
	s.book.load.loadRows(s)
}

// askDelete asks before layout id is deleted, over the dialog.
func (d *loadDialog) askDelete(s *Shell, id string) {
	name := layouts.Unnamed
	for _, r := range d.rows {
		if r.id == id {
			name = r.name
		}
	}
	d.deleting = id
	d.confirm.Title = `Delete the layout "` + name + `"?`
	d.confirm.Open(&s.host, nil)
}

// layoutLoadConfirm is the question's body, which is empty: the title asks, and the foot's buttons answer.
func (s *Shell) layoutLoadConfirm(gtx layout.Context) layout.Dimensions {
	d := &s.book.load
	switch {
	case d.keep.Clicked(gtx):
		d.confirm.Close(&s.host)
	case d.deleteBtn.Clicked(gtx):
		d.confirm.Close(&s.host)
		// The layout shown may be the one that goes: its unsaved changes go with it, after this question.
		s.deleteLayout(d.deleting)
		d.loadRows(s)
	}
	return layout.Dimensions{}
}
