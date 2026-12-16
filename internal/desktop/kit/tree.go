package kit

import (
	"image"
	"image/color"

	"gioui.org/io/event"
	"gioui.org/io/key"
	"gioui.org/io/pointer"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/unit"
)

// Tree is a list of rows with a depth: each has an icon, a name and, under the pointer, buttons at its
// right end. It is tradingview.com's object tree (measurements 32.3): rows 38 dp high and as wide as the
// tree, the icon in a box of 28 at 22, the name at 58, buttons of 22 with 30 from one to the next and the
// last 8 from the right.
//
// The tree keeps no selection and no order: the caller gives the rows in every frame, with the selected one
// marked, and reads Events for what was done to them. With the keyboard, which a click on a row gives it,
// the arrows up and down select the row before and after the selected one, and Delete is the selected row's
// button with the id TreeRemove.
type Tree struct {
	list    List
	rows    []TreeRow
	areas   map[string]*Area
	events  []TreeEvent
	focused bool
	menu    byte // the tag of the handler that sees a right click on a row
}

// TreeRow is a row of a Tree.
type TreeRow struct {
	ID    string
	Depth int // each level moves the icon and the name treeIndent to the right
	// Icon draws the row's icon at the origin in a box of TreeIconBox dp, in c.
	Icon       func(gtx layout.Context, c color.NRGBA)
	Text, Hint string // the name, and after it a word in the muted colour
	Buttons    []TreeButton
	Selected   bool
	Dim        bool // the name in the muted colour: something that is hidden
	Bold       bool // the name semi-bold: the chart's own series (32.3)
}

// TreeButton is a button at a row's right end. It is there while the pointer is on the row, and always
// while it is On: the eye of something hidden, the lock of something locked.
type TreeButton struct {
	ID string
	// Icon draws the button's icon at the origin in a box of TreeButtonIcon dp, in c.
	Icon func(gtx layout.Context, c color.NRGBA)
	Tip  string
	On   bool
}

// TreeEvent is something done to a row: Kind is TreeSelect for a click on it or an arrow that reached it,
// TreeButtonClick for a click on its button Button, TreeMenu for a right click.
type TreeEvent struct {
	Row, Button string
	Kind        string
}

// The kinds of a TreeEvent, and the id of the button that Delete stands for.
const (
	TreeSelect      = "select"
	TreeButtonClick = "button"
	TreeMenu        = "menu"
	TreeRemove      = "remove"
)

// The tree's lengths in dp (32.3). The indent of a level wasn't measured (P).
const (
	TreeRowHeight  = 38
	TreeIconBox    = 28
	TreeButtonIcon = 18
	treeIconX      = 22
	treeTextX      = 58
	treeIndent     = 16
	treeButton     = 22
	treeButtonStep = 30
	treeRight      = 8
	treeHintGap    = 8
)

// Events is what was done to the rows since the last call, in order. The call takes them.
func (t *Tree) Events() []TreeEvent {
	ev := t.events
	t.events = nil
	return ev
}

// Focused is whether the tree has the keyboard.
func (t *Tree) Focused() bool { return t.focused }

// ScrollTo brings the row with the id into view at the next Layout.
func (t *Tree) ScrollTo(id string) {
	for i := range t.rows {
		if t.rows[i].ID == id {
			t.list.ScrollTo(i)
		}
	}
}

// area is the button of a row, made when it is first asked for.
func (t *Tree) area(row, button string) *Area {
	if t.areas == nil {
		t.areas = map[string]*Area{}
	}
	k := row + "\x00" + button
	a := t.areas[k]
	if a == nil {
		a = &Area{}
		t.areas[k] = a
	}
	return a
}

// selected is the index of the selected row among rows, or -1.
func selectedRow(rows []TreeRow) int {
	for i := range rows {
		if rows[i].Selected {
			return i
		}
	}
	return -1
}

// update reads what the pointer and the keyboard did to the rows of the last frame.
func (t *Tree) update(gtx layout.Context) {
	rows := t.rows
	for {
		i, ok := t.list.Clicked(gtx)
		if !ok {
			break
		}
		if i >= 0 && i < len(rows) {
			t.events = append(t.events, TreeEvent{Row: rows[i].ID, Kind: TreeSelect})
			gtx.Execute(key.FocusCmd{Tag: t})
		}
	}
	for i := range rows {
		for _, b := range rows[i].Buttons {
			if t.area(rows[i].ID, b.ID).Clicked(gtx) {
				t.events = append(t.events, TreeEvent{Row: rows[i].ID, Button: b.ID, Kind: TreeButtonClick})
			}
		}
	}
	rowPx := gtx.Dp(TreeRowHeight)
	for {
		ev, ok := gtx.Event(pointer.Filter{Target: &t.menu, Kinds: pointer.Press})
		if !ok {
			break
		}
		e, ok := ev.(pointer.Event)
		if !ok || e.Buttons != pointer.ButtonSecondary || rowPx <= 0 {
			continue
		}
		if i := (int(e.Position.Y) + t.list.Offset()) / rowPx; i >= 0 && i < len(rows) {
			t.events = append(t.events, TreeEvent{Row: rows[i].ID, Kind: TreeMenu})
		}
	}
	sel := selectedRow(rows)
	for {
		ev, ok := gtx.Event(
			key.FocusFilter{Target: t},
			key.Filter{Focus: t, Name: key.NameUpArrow}, key.Filter{Focus: t, Name: key.NameDownArrow},
			key.Filter{Focus: t, Name: key.NameDeleteBackward}, key.Filter{Focus: t, Name: key.NameDeleteForward},
		)
		if !ok {
			break
		}
		switch e := ev.(type) {
		case key.FocusEvent:
			t.focused = e.Focus
		case key.Event:
			if e.State != key.Press {
				break
			}
			switch e.Name {
			case key.NameUpArrow, key.NameDownArrow:
				to := sel + 1
				if e.Name == key.NameUpArrow {
					to = sel - 1
				}
				if sel < 0 {
					to = 0
				}
				if to >= 0 && to < len(rows) && to != sel {
					sel = to
					t.events = append(t.events, TreeEvent{Row: rows[to].ID, Kind: TreeSelect})
					t.list.ScrollTo(to)
				}
			default:
				if sel < 0 || sel >= len(rows) {
					break
				}
				for _, b := range rows[sel].Buttons {
					if b.ID == TreeRemove {
						t.events = append(t.events, TreeEvent{Row: rows[sel].ID, Button: TreeRemove, Kind: TreeButtonClick})
					}
				}
			}
		}
	}
}

// Layout draws the rows in all of gtx.Constraints.Max, those in view only, and scrolls when there are more.
func (t *Tree) Layout(gtx layout.Context, th *Theme, rows []TreeRow) layout.Dimensions {
	if gtx.Enabled() {
		t.update(gtx)
	}
	t.rows = append(t.rows[:0], rows...)
	// The buttons of rows that are gone go with them.
	if len(t.areas) > 4*len(rows)+16 {
		keep := map[string]bool{}
		for i := range rows {
			for _, b := range rows[i].Buttons {
				keep[rows[i].ID+"\x00"+b.ID] = true
			}
		}
		for k := range t.areas {
			if !keep[k] {
				delete(t.areas, k)
			}
		}
	}
	l := &t.list
	l.RowHeight, l.Pad, l.SelectedFill = TreeRowHeight, treeRight, th.RowSelected
	l.Selected = selectedRow(rows)
	size := gtx.Constraints.Max
	area := clip.Rect{Max: size}.Push(gtx.Ops)
	if gtx.Enabled() {
		event.Op(gtx.Ops, &t.menu)
		event.Op(gtx.Ops, t)
	}
	hovered := l.Hovered()
	gtx.Constraints = layout.Exact(size)
	l.Layout(gtx, th, len(rows), func(gtx layout.Context, i int, st RowState) layout.Dimensions {
		return t.layoutRow(gtx, th, &rows[i], st.Hovered || i == hovered)
	})
	area.Pop()
	return layout.Dimensions{Size: size}
}

// layoutRow draws one row in the list's content box, which starts treeRight inside the row's left edge and
// ends as far before its right one.
func (t *Tree) layoutRow(gtx layout.Context, th *Theme, r *TreeRow, hovered bool) layout.Dimensions {
	dp := gtx.Dp
	size := image.Pt(gtx.Constraints.Max.X, dp(TreeRowHeight))
	in := dp(unit.Dp(r.Depth*treeIndent)) - dp(treeRight)
	// The buttons, from the right: those that show.
	right := size.X
	for k := len(r.Buttons) - 1; k >= 0; k-- {
		b := &r.Buttons[k]
		if !hovered && !b.On {
			continue
		}
		a := t.area(r.ID, b.ID)
		a.Label, a.Tip = b.Tip, Tip{Name: b.Tip}
		side := dp(treeButton)
		x := right - side
		at := op.Offset(image.Pt(x, (size.Y-side)/2)).Push(gtx.Ops)
		if a.Hovered() {
			Fill(gtx, image.Rectangle{Max: image.Pt(side, side)}, dp(4), th.StepHover)
		}
		if b.Icon != nil {
			ic := op.Offset(image.Pt((side-dp(TreeButtonIcon))/2, (side-dp(TreeButtonIcon))/2)).Push(gtx.Ops)
			b.Icon(gtx, th.Muted)
			ic.Pop()
		}
		a.Layout(gtx, th, image.Pt(side, side), 4)
		at.Pop()
		right = x - (dp(treeButtonStep) - side)
	}
	if r.Icon != nil {
		box := dp(TreeIconBox)
		at := op.Offset(image.Pt(in+dp(treeIconX), (size.Y-box)/2)).Push(gtx.Ops)
		col := th.Text
		if r.Dim {
			col = th.Muted
		}
		r.Icon(gtx, col)
		at.Pop()
	}
	x := in + dp(treeTextX)
	if room := right - x; room > 0 {
		style, col := Roomy, th.Text
		if r.Bold {
			style = Heavy
		}
		if r.Dim {
			col = th.Muted
		}
		lineH := th.Measure(gtx, "", style).Y
		at := op.Offset(image.Pt(x, (size.Y-lineH)/2)).Push(gtx.Ops)
		tgtx := gtx
		tgtx.Constraints = layout.Constraints{Max: image.Pt(room, lineH)}
		d := th.Label(tgtx, r.Text, style, col)
		at.Pop()
		if rest := room - d.Size.X - dp(treeHintGap); r.Hint != "" && rest > 0 {
			hintH := th.Measure(gtx, "", Small).Y
			at := op.Offset(image.Pt(x+d.Size.X+dp(treeHintGap), (size.Y-hintH)/2)).Push(gtx.Ops)
			hgtx := gtx
			hgtx.Constraints = layout.Constraints{Max: image.Pt(rest, hintH)}
			th.Label(hgtx, r.Hint, Small, th.Muted)
			at.Pop()
		}
	}
	return layout.Dimensions{Size: size}
}
