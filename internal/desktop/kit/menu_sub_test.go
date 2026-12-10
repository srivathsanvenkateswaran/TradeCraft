package kit

import (
	"image"
	"testing"

	"gioui.org/io/key"
	"gioui.org/layout"
)

// zonesMenu is the time scale's menu of measurements 10 and 30.9: Time zone with its submenu of n zones, a line,
// More settings….
func zonesMenu(n int) *Menu {
	zones := []MenuItem{{Label: "UTC", Checked: true, Radio: true}, {Label: "Exchange", Radio: true}}
	for i := 2; i < n; i++ {
		zones = append(zones, MenuItem{Label: "(UTC+" + string(rune('A'+i%26)) + ") City " + string(rune('a'+i%26)) + string(rune('a'+i/26)), Radio: true})
	}
	return &Menu{Context: true, MinWidth: 162, Items: []MenuItem{
		{Label: "Time zone", Sub: zones, SubWidth: 264}, {}, {Label: "More settings…"},
	}}
}

// subPicks has w record what SubPicked reports.
func subPicks(w *menuWindow) *[][2]int {
	var got [][2]int
	prev := w.each
	w.each = func(gtx layout.Context) {
		if prev != nil {
			prev(gtx)
		}
		if i, j, ok := w.m.SubPicked(gtx); ok {
			got = append(got, [2]int{i, j})
		}
	}
	return &got
}

// The pointer resting on a row with a submenu opens the submenu at once, its left edge 6 dp inside the menu's
// right edge, on its row's (30.12), and its top level with the row (the delay and the top are P).
func TestASubmenuOpensBesideItsRow(t *testing.T) {
	for _, scale := range []int{1, 2} {
		m := zonesMenu(3)
		w := newMenuWindow(t, scale, m)
		m.OpenAt(w.h, image.Rectangle{Min: image.Pt(100, 100).Mul(scale), Max: image.Pt(100, 100).Mul(scale)})
		w.Frame()
		if m.sub != nil && m.sub.IsOpen(w.h) {
			t.Fatalf("at %d×: the submenu is open before the pointer is on its row", scale)
		}
		row := w.rowAt(t, "Time zone")
		w.Move(float32(row.Min.X+20*scale), float32(row.Min.Y+10*scale))
		w.Frame()
		if m.sub == nil || !m.sub.IsOpen(w.h) {
			t.Fatalf("at %d×: the pointer on Time zone didn't open its submenu", scale)
		}
		card, sub := m.Rect(), m.sub.Rect()
		if sub.Min.X != card.Max.X-6*scale || sub.Min.Y != row.Min.Y || sub.Dx() != 264*scale {
			t.Errorf("at %d×: the submenu is at %v, the menu at %v and the row at %v", scale, sub, card, row)
		}
		if _, ok := w.FindButton("Exchange"); !ok {
			t.Errorf("at %d×: the submenu's rows aren't there", scale)
		}
		// The row stays highlighted while the pointer is in its submenu.
		ex := w.rowAt(t, "Exchange")
		w.Move(float32(ex.Min.X+10*scale), float32(ex.Min.Y+10*scale))
		w.Frame()
		if !m.sub.IsOpen(w.h) || m.subOf != 0 {
			t.Errorf("at %d×: with the pointer in the submenu it is open %v", scale, m.sub.IsOpen(w.h))
		}
		// The pointer on another row of the menu closes it.
		more := w.rowAt(t, "More settings…")
		w.Move(float32(more.Min.X+10*scale), float32(more.Min.Y+10*scale))
		w.Frame()
		if m.sub.IsOpen(w.h) || !m.IsOpen(w.h) {
			t.Errorf("at %d×: the pointer on More settings… left the submenu open %v, the menu %v", scale, m.sub.IsOpen(w.h), m.IsOpen(w.h))
		}
	}
}

// A click on a row of the submenu closes both menus and is reported by SubPicked, not by Picked.
func TestSubPicked(t *testing.T) {
	m := zonesMenu(3)
	w := newMenuWindow(t, 1, m)
	got := subPicks(w)
	m.OpenAt(w.h, image.Rectangle{Min: image.Pt(100, 100), Max: image.Pt(100, 100)})
	w.Frame()
	// A click on the row with the submenu opens it and picks nothing.
	w.click(t, "Time zone")
	if !m.IsOpen(w.h) || m.sub == nil || !m.sub.IsOpen(w.h) || len(w.picks) != 0 {
		t.Fatalf("a click on Time zone: the menu is open %v, picks %v", m.IsOpen(w.h), w.picks)
	}
	w.click(t, "Exchange")
	w.Frame()
	if len(*got) != 1 || (*got)[0] != [2]int{0, 1} || len(w.picks) != 0 {
		t.Errorf("a click on the submenu's second row: SubPicked %v, Picked %v", *got, w.picks)
	}
	if m.IsOpen(w.h) || m.sub.IsOpen(w.h) {
		t.Errorf("after the pick the menu is open %v, the submenu %v", m.IsOpen(w.h), m.sub.IsOpen(w.h))
	}
	w.Frame()
	if len(*got) != 1 {
		t.Errorf("the pick was reported again: %v", *got)
	}
}

// Right opens the submenu of the highlighted row, Left closes it, and Esc closes the submenu first and the
// menu at the second press (30.9).
func TestSubmenuKeys(t *testing.T) {
	m := zonesMenu(3)
	w := newMenuWindow(t, 1, m)
	got := subPicks(w)
	m.OpenAt(w.h, image.Rectangle{Min: image.Pt(100, 100), Max: image.Pt(100, 100)})
	w.Frame()
	subOpen := func() bool { return m.sub != nil && m.sub.IsOpen(w.h) }
	w.Press(key.NameDownArrow, 0)
	if m.hot != 0 || subOpen() {
		t.Fatalf("Down highlighted %d and opened the submenu %v", m.hot, subOpen())
	}
	w.Press(key.NameRightArrow, 0)
	if !subOpen() || m.sub.hot != 0 {
		t.Fatalf("Right: the submenu is open %v with row %d highlighted", subOpen(), m.sub.hot)
	}
	w.Press(key.NameDownArrow, 0)
	if m.sub.hot != 1 || m.hot != 0 {
		t.Errorf("Down in the submenu highlighted %d there and %d in the menu", m.sub.hot, m.hot)
	}
	w.Press(key.NameLeftArrow, 0)
	if subOpen() || !m.IsOpen(w.h) {
		t.Fatalf("Left: the submenu is open %v, the menu %v", subOpen(), m.IsOpen(w.h))
	}
	// The menu has the keys again.
	w.Press(key.NameDownArrow, 0)
	if m.hot != 2 {
		t.Errorf("Down after Left highlighted %d", m.hot)
	}
	w.Press(key.NameUpArrow, 0)
	w.Press(key.NameRightArrow, 0)
	w.Press(key.NameEscape, 0)
	if subOpen() || !m.IsOpen(w.h) {
		t.Fatalf("the first Esc: the submenu is open %v, the menu %v", subOpen(), m.IsOpen(w.h))
	}
	w.Press(key.NameEscape, 0)
	if m.IsOpen(w.h) {
		t.Errorf("the second Esc left the menu open")
	}
	// Enter in the submenu picks its row.
	m.OpenAt(w.h, image.Rectangle{Min: image.Pt(100, 100), Max: image.Pt(100, 100)})
	w.Frame()
	w.Press(key.NameDownArrow, 0)
	w.Press(key.NameRightArrow, 0)
	w.Press(key.NameDownArrow, 0)
	w.Press(key.NameReturn, 0)
	w.Frame()
	if len(*got) != 1 || (*got)[0] != [2]int{0, 1} || m.IsOpen(w.h) {
		t.Errorf("Enter on the submenu's second row: SubPicked %v, the menu open %v", *got, m.IsOpen(w.h))
	}
}

// A context menu's tick is a 28 dp check mark 10 dp from the card's edge, in the row's text colour, with the name
// at 42 dp; a picked row of a pick-one group has the same mark, not a dot (30.9, 30.12). A row with a submenu has
// an 18 dp chevron 28 dp from the card's right edge: at 250 in a 278 dp menu (30.12).
func TestRadioAndTickMarks(t *testing.T) {
	for _, scale := range []int{1, 2} {
		m := &Menu{Context: true, MinWidth: 270, Items: []MenuItem{
			{Label: "Auto (fits data to screen)", Checked: true}, {Label: "Invert scale"}, {},
			{Label: "Regular", Checked: true, Radio: true}, {Label: "Logarithmic", Radio: true}, {},
			{Label: "Labels", Sub: []MenuItem{{Label: "Symbol name"}}},
		}}
		w := newMenuWindow(t, scale, m)
		m.OpenAt(w.h, image.Rectangle{Min: image.Pt(100, 40).Mul(scale), Max: image.Pt(100, 40).Mul(scale)})
		w.Frame()
		card := m.Rect()
		for _, i := range []int{0, 3} {
			r := &m.rows[i]
			want := image.Rect(4*scale, 2*scale, 32*scale, 30*scale) // 10 from the card, 6 of them to the row
			if r.mark != want {
				t.Errorf("at %d×: %q has its mark at %v in its row, want %v", scale, m.Items[i].Label, r.mark, want)
			}
			if r.markColor != w.th.Text {
				t.Errorf("at %d×: %q's mark is %v, the row's text %v", scale, m.Items[i].Label, r.markColor, w.th.Text)
			}
		}
		for _, i := range []int{1, 4} {
			if m.rows[i].mark != (image.Rectangle{}) {
				t.Errorf("at %d×: %q has a mark", scale, m.Items[i].Label)
			}
		}
		for _, label := range []string{"Regular", "Invert scale"} {
			r, ok := w.Find(label)
			if !ok || r.Min.X-card.Min.X != 42*scale {
				t.Errorf("at %d×: %q is at %v in a card at %v", scale, label, r, card)
			}
		}
		if got := m.rows[6].chevron.Add(image.Pt(6*scale, 0)); got.Min.X != 242*scale || got.Dx() != 18*scale {
			t.Errorf("at %d×: the chevron is at %v in a card %d wide", scale, got, card.Dx())
		}
		m.Close(w.h)
		small := zonesMenu(3)
		w2 := newMenuWindow(t, scale, small)
		small.OpenAt(w2.h, image.Rectangle{Min: image.Pt(100, 40).Mul(scale), Max: image.Pt(100, 40).Mul(scale)})
		w2.Frame()
		if got := small.rows[0].chevron.Add(image.Pt(6*scale, 0)); small.Rect().Dx() != 162*scale || got.Min.X != 134*scale || got.Dx() != 18*scale {
			t.Errorf("at %d×: in a menu %d wide the chevron is at %v", scale, small.Rect().Dx(), got)
		}
	}
}

// A submenu's left edge is on the menu's right edge, with no gap. One taller than the window is as high as the
// window and scrolls (the time zones: 99 rows in a window of 800, 30.9).
func TestASubmenuSitsOnTheMenusEdge(t *testing.T) {
	m := zonesMenu(99)
	w := newMenuWindow(t, 1, m)
	m.OpenAt(w.h, image.Rectangle{Min: image.Pt(100, 300), Max: image.Pt(100, 300)})
	w.Frame()
	w.Press(key.NameDownArrow, 0)
	w.Press(key.NameRightArrow, 0)
	if m.sub == nil || !m.sub.IsOpen(w.h) {
		t.Fatal("Right didn't open the submenu")
	}
	sub := m.sub.Rect()
	if sub.Min.X != m.Rect().Max.X-6 || sub.Min.Y != 0 || sub.Max.Y != 400 {
		t.Errorf("a submenu of 99 rows is at %v, the menu at %v, in a window of 600 × 400", sub, m.Rect())
	}
	if m.sub.most <= 0 {
		t.Errorf("it doesn't scroll")
	}
	w.Press(key.NameEnd, 0)
	if r, ok := w.FindButton(m.sub.Items[98].Label); !ok || r.Max.Y > 400 {
		t.Errorf("End: the last zone is at %v", r)
	}
}

// A menu without submenus does as before: Right and Left change nothing, and a click on a row picks it.
func TestAMenuWithoutSubsIsAsBefore(t *testing.T) {
	m := contextMenu()
	w := newMenuWindow(t, 1, m)
	m.OpenAt(w.h, image.Rectangle{Min: image.Pt(300, 100), Max: image.Pt(300, 100)})
	w.Frame()
	w.Press(key.NameDownArrow, 0)
	w.Press(key.NameRightArrow, 0)
	w.Press(key.NameLeftArrow, 0)
	if !m.IsOpen(w.h) || m.hot != 0 || m.sub != nil {
		t.Errorf("Right and Left: open %v, row %d highlighted", m.IsOpen(w.h), m.hot)
	}
	w.click(t, "Settings…")
	if len(w.picks) != 1 || w.picks[0] != 3 {
		t.Errorf("picks %v", w.picks)
	}
	for i := range m.rows {
		if m.rows[i].chevron != (image.Rectangle{}) || m.rows[i].mark != (image.Rectangle{}) {
			t.Errorf("row %d has a chevron or a mark", i)
		}
	}
}
