package shell

import (
	"cmp"
	"image"
	"image/color"
	"slices"
	"strings"
	"time"

	"gioui.org/f32"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/unit"

	"tradecraft/internal/desktop/icons"
	"tradecraft/internal/desktop/kit"
	"tradecraft/internal/desktop/layouts"
	"tradecraft/internal/state"
)

// The Layouts dialog ("Open layout…" and "."), as TradingView Desktop's (35.3): 480 wide and 540 high, a
// search field, one column "Layout name" with a sort button, and rows of 48 with the layout's name over its
// symbol, interval and the time it was saved. The row that is open is filled in the inverted colours. A row's
// trash shows under the pointer. TradingView's star, which favourites a layout, has nothing to keep it in
// the state, so it isn't drawn.
const (
	loadDialogWidth = 480
	loadDialogHigh  = 540
	loadFieldGap    = 12 // between the field and the header row (P)
	loadHeaderHigh  = 38 // the column title's row
	loadRowHigh     = 48
	loadRowPad      = dialogPadding + 34 // from the dialog's side to a row's text and to its trash: 34 inside the fill (P)
	loadTrashGap    = 12                 // between a row's text and its trash
	loadSortBox     = 28                 // the sort button
	loadDeleteSize  = 24
	loadDeleteIcon  = 18
	loadDeleteR     = 4
	loadSortTip     = "Sort by layout name, date changed"
)

// The sorts that Prefs.Charts.LoadSort keeps: by name, or by the time saved, newest first by default.
const (
	loadColName = iota
	loadColModified

	loadSortName     = "name"
	loadSortNameDesc = "-name"
	loadSortTime     = "modified"
	loadSortTimeDesc = "-modified"
)

// loadRow is a layout as a row of the dialog.
type loadRow struct {
	id, name, charts string
	detail           string  // symbols and interval: "NIFTY, 1D"
	updated          float64 // ms since 1970, 0 for never
	open             bool    // the shell's own
}

// loadDialog is the Load layout dialog.
type loadDialog struct {
	dialog kit.Dialog
	field  kit.TextField
	list   kit.List
	sort   kit.Area // the header's sort button, which opens sortMenu
	sortMn kit.Menu
	del    kit.Area // the hovered row's trash
	delOf  string   // the layout the × deletes
	rows   []loadRow
	focus  bool
	// confirm asks before a layout is deleted.
	confirm         kit.Dialog
	keep, deleteBtn kit.Button
	deleting        string
}

func (d *loadDialog) init(s *Shell) {
	d.dialog = kit.Dialog{Title: "Layouts", Width: loadDialogWidth, Height: loadDialogHigh, Fitted: true, Body: s.layoutLoadDialog}
	d.field.Placeholder = "Search"
	d.list = kit.List{RowHeight: loadRowHigh, Pad: loadRowPad, Inset: dialogPadding, Selected: -1}
	d.sort.Label, d.sort.Tip = "Sort", kit.Tip{Name: loadSortTip}
	d.sortMn.Items = []kit.MenuItem{{Label: "Layout name"}, {Label: "Date changed"}}
	d.sortMn.Gap = 2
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
			d.rows = append(d.rows, loadRow{name: o.Name, charts: chartsOf(o), detail: layoutDetail(o, true), open: true})
			return
		}
		for _, id := range st.Layouts.Keys() {
			o := layouts.OpenOf(st, id)
			l, _ := st.Layouts.Get(id)
			r := loadRow{id: id, name: o.Name, charts: chartsOf(o), detail: layoutDetail(o, true), open: id == s.layoutID}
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
	d.list.Selected = slices.IndexFunc(d.rows, func(r loadRow) bool { return r.open })
	d.sortMn.Items[0].Picked = sort == loadSortName || sort == loadSortNameDesc
	d.sortMn.Items[1].Picked = !d.sortMn.Items[0].Picked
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

// modifiedText is a row's time saved, in the chart's time zone (UTC when the chart shows UTC), written as the
// dialog's second line has it: "Dec 7, 2026, 21:44" (35.3).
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
	return t.Format("Jan 2, 2006, 15:04")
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
	for d.sort.Clicked(gtx) {
		if d.sortMn.IsOpen(&s.host) {
			d.sortMn.Close(&s.host)
		} else {
			d.sortMn.Open(&s.host, &d.sort.Button)
		}
	}
	if i, ok := d.sortMn.Picked(gtx); ok {
		s.sortLoad(i)
	}
	if d.del.Clicked(gtx) && d.delOf != "" {
		d.askDelete(s, d.delOf)
	}
	if i, ok := d.list.Clicked(gtx); ok && i < len(d.rows) {
		id := d.rows[i].id
		d.dialog.Close(&s.host)
		if id != "" && id != s.layoutID {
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
	// The column's title and the sort button.
	hh := gtx.Dp(loadHeaderHigh)
	sort := gtx.Dp(loadSortBox)
	title := strings.ToUpper("Layout name")
	ts := s.th.Measure(gtx, title, kit.Tiny)
	t = op.Offset(image.Pt(gtx.Dp(loadRowPad), y+(hh-ts.Y)/2)).Push(gtx.Ops)
	tg := gtx
	tg.Constraints = layout.Constraints{Max: ts}
	s.th.Label(tg, title, kit.Tiny, s.th.Muted)
	t.Pop()
	box := image.Rect(gtx.Constraints.Max.X-pad-sort, y+(hh-sort)/2, gtx.Constraints.Max.X-pad, y+(hh+sort)/2)
	t = op.Offset(box.Min).Push(gtx.Ops)
	if d.sort.Hovered() || d.sortMn.IsOpen(&s.host) {
		kit.Fill(gtx, image.Rectangle{Max: box.Size()}, gtx.Dp(loadDeleteR), s.th.Hover)
	}
	in := (sort - gtx.Dp(loadDeleteIcon)) / 2
	ic := op.Offset(image.Pt(in, in)).Push(gtx.Ops)
	sortIcon(gtx, loadDeleteIcon, s.th.Text)
	ic.Pop()
	d.sort.Layout(gtx, s.th, box.Size(), loadDeleteR)
	t.Pop()
	y += hh
	lg := gtx
	lg.Constraints.Min = image.Point{}
	lg.Constraints.Max.Y = max(0, gtx.Constraints.Max.Y-y)
	t = op.Offset(image.Pt(0, y)).Push(gtx.Ops)
	d.delOf = ""
	d.list.SelectedFill = s.th.ToggleOnBg
	ld := d.list.Layout(lg, s.th, len(d.rows), func(gtx layout.Context, row int, st kit.RowState) layout.Dimensions {
		return s.loadRow(gtx, row, st)
	})
	t.Pop()
	return layout.Dimensions{Size: image.Pt(gtx.Constraints.Max.X, y+ld.Size.Y)}
}

// dialogPadding is the kit dialog's padding at the sides, which a Fitted body keeps for its field itself.
const dialogPadding = 20 // dp

// loadRow draws a row of the list: the name over the symbols, the interval and the time saved, and, under the
// pointer, the trash at the right. The open layout's row has the inverted colours (35.3).
func (s *Shell) loadRow(gtx layout.Context, row int, st kit.RowState) layout.Dimensions {
	d, th := &s.book.load, s.th
	r := d.rows[row]
	name, sub := th.Text, th.Muted
	if st.Selected {
		name = th.ToggleOnText
		sub = name
	}
	second := r.detail
	if t := s.modifiedText(r.updated); t != "" {
		second += " (" + t + ")"
	}
	size := gtx.Dp(loadDeleteSize)
	room := gtx.Constraints.Max.X - size - gtx.Dp(loadTrashGap) // the text stops short of where the trash would be
	tg := gtx
	tg.Constraints = layout.Constraints{Max: image.Pt(max(0, room), gtx.Constraints.Max.Y)}
	h1, h2 := th.Measure(gtx, "", kit.Roomy).Y, th.Measure(gtx, "", kit.Small).Y
	top := (gtx.Constraints.Max.Y - h1 - h2) / 2
	m := op.Offset(image.Pt(0, top)).Push(gtx.Ops)
	th.Label(tg, r.name, kit.Roomy, name)
	m.Pop()
	m = op.Offset(image.Pt(0, top+h1)).Push(gtx.Ops)
	th.Label(tg, second, kit.Small, sub)
	m.Pop()
	if st.Hovered && r.id != "" {
		b := &d.del
		b.Label = "Delete " + r.name
		d.delOf = r.id
		// In the column of the header's sort button: the row's own width is Pad short of the dialog's at each side.
		x, y := gtx.Constraints.Max.X+gtx.Dp(loadRowPad)-gtx.Dp(dialogPadding)-gtx.Dp(loadSortBox)/2-size/2, (gtx.Constraints.Max.Y-size)/2
		m = op.Offset(image.Pt(x, y)).Push(gtx.Ops)
		if b.Hovered() && !st.Selected { // on the open row the inverted icon is on the fill, which a hover would hide it in
			kit.Fill(gtx, image.Rectangle{Max: image.Pt(size, size)}, gtx.Dp(loadDeleteR), th.Hover)
		}
		in := (size - gtx.Dp(loadDeleteIcon)) / 2
		ic := op.Offset(image.Pt(in, in)).Push(gtx.Ops)
		icons.Trash.Draw(gtx, loadDeleteIcon, name)
		ic.Pop()
		b.Tip = kit.Tip{Name: "Remove"}
		b.Layout(gtx, th, image.Pt(size, size), loadDeleteR)
		m.Pop()
	}
	return layout.Dimensions{Size: gtx.Constraints.Max}
}

// sortLoad sorts the dialog by the row of the sort button's menu that was picked, 0 for the name and 1 for the
// time changed: picking the one in use turns the order round (the default is not measured: P). The sort is remembered for the surface (Prefs.Charts.LoadSort).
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

// sortIcon draws the sort button's mark in a box of size dp: an arrow up at the left and three lines, each
// shorter than the one above, at the right.
func sortIcon(gtx layout.Context, size int, col color.NRGBA) {
	k := float32(gtx.Dp(unit.Dp(size))) / 18
	p := func(x, y float32) f32.Point { return f32.Pt(x*k, y*k) }
	w := unit.Dp(1.5)
	stroke(gtx, col, w, p(5, 15), p(5, 3))
	stroke(gtx, col, w, p(2, 6), p(5, 3), p(8, 6))
	for i, x := range [...]float32{16, 14, 12} {
		y := 5 + 4*float32(i)
		stroke(gtx, col, w, p(10.5, y), p(x, y))
	}
}
