package kit

import (
	"fmt"
	"image"
	"strings"
	"testing"
	"time"

	"gioui.org/io/key"
	"gioui.org/io/pointer"
	"gioui.org/layout"
	"gioui.org/op"

	"tradecraft/internal/desktop/icons"
	"tradecraft/internal/desktop/kit/kittest"
	"tradecraft/internal/desktop/theme"
)

// menuWindow is a window of 600 × 400 dp with a button at (100, 20) dp that opens and closes m, and
// another one right of it. picks gets what was picked.
type menuWindow struct {
	*kittest.Window
	h      *Host
	th     *Theme
	m      *Menu
	button *Button
	other  *Button
	picks  []int
	scale  int
	each   func(gtx layout.Context) // before the buttons
}

func newMenuWindow(t *testing.T, scale int, m *Menu) *menuWindow {
	w := &menuWindow{h: &Host{GOOS: "darwin"}, m: m, scale: scale, button: &Button{Kind: Bar, Label: "Menu"}, other: &Button{Kind: Bar, Label: "Other"}}
	w.th = NewTheme(theme.Dark, shaper)
	w.th.Host = w.h
	w.Window = kittest.New(t, image.Pt(600, 400).Mul(scale), float32(scale), func(gtx layout.Context) {
		if w.each != nil {
			w.each(gtx)
		}
		for w.button.Clicked(gtx) {
			if m.IsOpen(w.h) {
				m.Close(w.h)
			} else {
				m.Open(w.h, w.button)
			}
		}
		if i, ok := m.Picked(gtx); ok {
			w.picks = append(w.picks, i)
		}
		w.button.Open = m.IsOpen(w.h)
		bgtx := gtx
		bgtx.Constraints.Min = image.Point{}
		if w.h.Modal() {
			bgtx = bgtx.Disabled()
		}
		at := op.Offset(image.Pt(100, 20).Mul(scale)).Push(gtx.Ops)
		d := w.button.Layout(bgtx, w.th)
		at.Pop()
		at = op.Offset(image.Pt(100*scale+d.Size.X+10, 20*scale)).Push(gtx.Ops)
		w.other.Layout(bgtx, w.th)
		at.Pop()
		w.h.Layout(gtx, w.th)
	})
	return w
}

// open clicks the button.
func (w *menuWindow) open() { w.Click(float32(105*w.scale), float32(25*w.scale)) }

// rowAt is where the row with that label is.
func (w *menuWindow) rowAt(t *testing.T, label string) image.Rectangle {
	t.Helper()
	r, ok := w.FindButton(label)
	if !ok {
		t.Fatalf("no row %q", label)
	}
	return r
}

// click clicks the row with that label.
func (w *menuWindow) click(t *testing.T, label string) {
	t.Helper()
	r := w.rowAt(t, label)
	w.Click(float32(r.Min.X+r.Dx()/2), float32(r.Min.Y+r.Dy()/2))
}

func TestMenuPick(t *testing.T) {
	m := &Menu{Items: []MenuItem{{Label: "Rename"}, {Label: "Duplicate"}, {Label: "Delete"}}}
	w := newMenuWindow(t, 1, m)
	if m.IsOpen(w.h) {
		t.Fatal("the menu is open before it was opened")
	}
	w.open()
	card := m.popup.Rect()
	if !m.IsOpen(w.h) || card.Min != image.Pt(100, 20+34+4) {
		t.Fatalf("after a click on the button the menu is open %v at %v, want 4 dp below the button", m.IsOpen(w.h), card)
	}
	asleep(t, w.Window, "with a menu open")
	w.click(t, "Duplicate")
	if len(w.picks) != 1 || w.picks[0] != 1 || m.IsOpen(w.h) {
		t.Errorf("after a click on the second row: picked %v, open %v", w.picks, m.IsOpen(w.h))
	}
	w.Frame()
	if len(w.picks) != 1 {
		t.Errorf("the pick was reported again: %v", w.picks)
	}
	asleep(t, w.Window, "after a pick")

	// The button closes its menu, and so do Esc and a press beside it: nothing is picked.
	w.open()
	w.open()
	open := m.IsOpen(w.h)
	w.open()
	w.Press(key.NameEscape, 0)
	esc := m.IsOpen(w.h)
	w.open()
	w.Click(500, 300)
	if open || esc || m.IsOpen(w.h) || len(w.picks) != 1 {
		t.Errorf("open after the button %v, after Esc %v, after a press beside it %v; picks %v", open, esc, m.IsOpen(w.h), w.picks)
	}

	// A press that began on another row picks nothing, and one that leaves its row and comes back does.
	w.open()
	a, b := w.rowAt(t, "Rename"), w.rowAt(t, "Delete")
	w.Move(float32(a.Min.X+5), float32(a.Min.Y+5))
	w.Send(mouseDown(float32(a.Min.X+5), float32(a.Min.Y+5)))
	w.Send(mouseDrag(float32(b.Min.X+5), float32(b.Min.Y+5)))
	w.Send(mouseUp(float32(b.Min.X+5), float32(b.Min.Y+5)))
	if len(w.picks) != 1 || !m.IsOpen(w.h) {
		t.Errorf("a press on one row let go on another: picks %v, open %v", w.picks, m.IsOpen(w.h))
	}
}

// What is opened for a pick stays open: the menu has closed before it says what was picked.
func TestMenuClosesBeforeItReportsThePick(t *testing.T) {
	m := &Menu{Items: []MenuItem{{Label: "Rename…"}, {Label: "Delete"}}}
	w := newMenuWindow(t, 1, m)
	dialog := &Popup{Place: Centered, Modal: true, Content: (&box{size: image.Pt(200, 100)}).layout}
	w.each = func(gtx layout.Context) {
		if len(w.picks) > 0 && w.picks[len(w.picks)-1] == 0 {
			w.picks = nil
			w.h.Open(dialog)
		}
	}
	w.open()
	w.click(t, "Rename…")
	w.Frame()
	if !w.h.IsOpen(dialog) || m.IsOpen(w.h) {
		t.Errorf("after a pick that opens a dialog: the dialog is open %v, the menu %v", w.h.IsOpen(dialog), m.IsOpen(w.h))
	}
}

func TestMenuKeys(t *testing.T) {
	m := &Menu{Items: []MenuItem{{Header: "Section"}, {Label: "A"}, {Label: "Off", Disabled: true}, {}, {Label: "B"}}}
	w := newMenuWindow(t, 1, m)
	press := func(names ...key.Name) {
		for _, n := range names {
			w.Press(n, 0)
		}
	}
	w.open()
	press(key.NameReturn)
	if len(w.picks) != 0 || !m.IsOpen(w.h) {
		t.Fatalf("Enter with no row highlighted: picks %v, open %v", w.picks, m.IsOpen(w.h))
	}
	press(key.NameDownArrow)
	if m.hot != 1 {
		t.Errorf("Down highlights item %d, want 1: the header can't be chosen", m.hot)
	}
	press(key.NameDownArrow)
	if m.hot != 4 {
		t.Errorf("Down from A highlights item %d, want 4: the disabled row and the line are passed", m.hot)
	}
	press(key.NameReturn)
	if len(w.picks) != 1 || w.picks[0] != 4 || m.IsOpen(w.h) {
		t.Errorf("Down, Down, Enter: picks %v, open %v", w.picks, m.IsOpen(w.h))
	}

	for _, tc := range []struct {
		name string
		keys []key.Name
		want int
	}{
		{"Up", []key.Name{key.NameUpArrow}, 4},
		{"Down, Up", []key.Name{key.NameDownArrow, key.NameUpArrow}, 4},
		{"Down, Down, Down", []key.Name{key.NameDownArrow, key.NameDownArrow, key.NameDownArrow}, 1},
		{"End", []key.Name{key.NameEnd}, 4},
		{"End, Home", []key.Name{key.NameEnd, key.NameHome}, 1},
		{"Tab", []key.Name{key.NameTab}, 1},
		{"Tab, Tab, Tab", []key.Name{key.NameTab, key.NameTab, key.NameTab}, 1},
	} {
		w.open()
		press(tc.keys...)
		if m.hot != tc.want {
			t.Errorf("%s highlights item %d, want %d", tc.name, m.hot, tc.want)
		}
		press(key.NameEscape)
	}

	// Tab doesn't take the focus to the window's buttons, so Enter picks and presses none of them.
	clicked := false
	w.each = func(gtx layout.Context) { clicked = clicked || w.other.Clicked(gtx) }
	w.picks = nil
	w.open()
	press(key.NameTab, key.NameTab)
	w.Press(key.NameTab, key.ModShift)
	if w.button.focused || w.other.focused || !m.IsOpen(w.h) {
		t.Fatalf("after Tab in a menu: a button has the focus (%v, %v), the menu is open %v", w.button.focused, w.other.focused, m.IsOpen(w.h))
	}
	press(key.NameEnter) // the keypad's
	if len(w.picks) != 1 || w.picks[0] != 1 || clicked {
		t.Errorf("Tab, Tab, Shift+Tab, Enter: picks %v, a button was clicked %v", w.picks, clicked)
	}
}

// The pointer highlights the row it is on, and the keys go on from there.
func TestMenuHover(t *testing.T) {
	m := &Menu{Items: []MenuItem{{Label: "A"}, {Label: "B"}, {Label: "C", Disabled: true}, {Label: "D"}}}
	w := newMenuWindow(t, 1, m)
	w.open()
	b, c := w.rowAt(t, "B"), image.Rectangle{}
	w.Move(float32(b.Min.X+5), float32(b.Min.Y+5))
	if m.hot != 1 || w.Cursor() != pointer.CursorDefault {
		t.Errorf("with the pointer on B item %d is highlighted and the cursor is %v", m.hot, w.Cursor())
	}
	frames := w.Frames()
	w.Move(float32(b.Min.X+15), float32(b.Min.Y+8))
	if w.Frames() != frames {
		t.Errorf("%d frames for a move inside a row", w.Frames()-frames)
	}
	c = image.Rect(b.Min.X, b.Max.Y, b.Max.X, b.Max.Y+b.Dy())
	w.Move(float32(c.Min.X+5), float32(c.Min.Y+5))
	if m.hot != -1 || w.Cursor() != pointer.CursorDefault {
		t.Errorf("with the pointer on a disabled row item %d is highlighted and the cursor is %v", m.hot, w.Cursor())
	}
	w.Click(float32(c.Min.X+5), float32(c.Min.Y+5))
	if !m.IsOpen(w.h) || len(w.picks) != 0 {
		t.Errorf("a click on a disabled row: open %v, picks %v", m.IsOpen(w.h), w.picks)
	}
	w.Move(float32(b.Min.X+5), float32(b.Min.Y+5))
	w.Press(key.NameDownArrow, 0)
	if m.hot != 3 {
		t.Errorf("Down with the pointer on B highlights item %d, want 3", m.hot)
	}
	asleep(t, w.Window, "with a row highlighted")
}

func TestMenuRowsAndHeaders(t *testing.T) {
	cmdR := Shortcut{Mods: key.ModShortcut, Key: "R"}
	for _, scale := range []int{1, 2} {
		m := &Menu{Items: []MenuItem{
			{Label: "Reset the chart", Keys: cmdR}, {Label: "Lock", Checked: true}, {Label: "Candles", Picked: true},
			{Header: "Scale"}, {Label: "Logarithmic"}, {}, {Label: "Settings…"},
		}}
		w := newMenuWindow(t, scale, m)
		w.open()
		card := m.popup.Rect()
		dp := func(v int) int { return v * scale }
		var rows []image.Rectangle
		for _, l := range []string{"Reset the chart", "Lock", "Candles", "Logarithmic", "Settings…"} {
			rows = append(rows, w.rowAt(t, l))
		}
		for i, r := range rows {
			if r.Dy() != dp(32) || r.Min.X != card.Min.X+dp(6) || r.Max.X != card.Max.X-dp(6) {
				t.Errorf("at %d× row %d is at %v in the card at %v, want 32 dp high and 6 dp from its sides", scale, i, r, card)
			}
		}
		if rows[0].Min.Y != card.Min.Y+dp(6) || rows[1].Min.Y != rows[0].Max.Y || rows[2].Min.Y != rows[1].Max.Y || rows[4].Max.Y != card.Max.Y-dp(6) {
			t.Errorf("at %d× the rows are at %v in the card at %v", scale, rows, card)
		}
		// The header has a line above it, and the empty item is a line.
		head, ok := w.Find("SCALE")
		if !ok {
			t.Fatalf("at %d×: no header in capitals", scale)
		}
		if got := rows[3].Min.Y - rows[2].Max.Y; got != dp(13+24) || head.Min.Y < rows[2].Max.Y+dp(13) || head.Max.Y > rows[3].Min.Y {
			t.Errorf("at %d× the header is at %v between rows at %v and %v, want a line's 13 dp and its own 24", scale, head, rows[2], rows[3])
		}
		if got := rows[4].Min.Y - rows[3].Max.Y; got != dp(13) {
			t.Errorf("at %d× the line between the last rows takes %d px, want 13 dp", scale, got)
		}
		// The texts: 42 dp from the card's left edge, which is 14, the tick's 18 and 10 after it, and the
		// keys 14 dp from its right.
		label, _ := w.Find("Reset the chart")
		keys, ok := w.Find("⌘R")
		if !ok {
			t.Fatalf("at %d×: no shortcut", scale)
		}
		// The label is 14 sp and the keys 12 sp, as TradingView's.
		gtx := free(float32(scale))
		if label.Size() != w.th.Measure(gtx, "Reset the chart", Roomy) || keys.Size() != w.th.Measure(gtx, "⌘R", Small) {
			t.Errorf("at %d× the label is %v and the keys %v, want 14 sp and 12 sp", scale, label.Size(), keys.Size())
		}
		if label.Min.X != card.Min.X+dp(42) || keys.Max.X != card.Max.X-dp(14) {
			t.Errorf("at %d× the label is at %v and the keys at %v in the card at %v", scale, label, keys, card)
		}
		if mid := label.Min.Y + label.Max.Y - rows[0].Min.Y - rows[0].Max.Y; mid < -1 || mid > 1 {
			t.Errorf("at %d× the label at %v isn't in the middle of its row at %v", scale, label, rows[0])
		}
	}

	// Without a tick anywhere the labels begin 14 dp from the edge, as TradingView's, unless Ticks keeps the room.
	m := &Menu{Items: []MenuItem{{Label: "Lock"}}}
	w := newMenuWindow(t, 1, m)
	w.open()
	label, _ := w.Find("Lock")
	if got := label.Min.X - m.popup.Rect().Min.X; got != 14 {
		t.Errorf("without ticks the label begins %d px from the edge, want 14", got)
	}
	w.Press(key.NameEscape, 0)
	m.Ticks = true
	w.open()
	label, _ = w.Find("Lock")
	// tradingview.com's time zone menu, the one with ticks: the label begins 42 from the card's edge
	// (measurements file, section 9.1).
	if got := label.Min.X - m.popup.Rect().Min.X; got != 42 {
		t.Errorf("with Ticks the label begins %d px from the edge, want 42", got)
	}
	// MinWidth.
	w.Press(key.NameEscape, 0)
	m.MinWidth = 240
	w.open()
	if got := m.popup.Rect().Dx(); got != 240 {
		t.Errorf("with MinWidth 240 the menu is %d px wide", got)
	}
}

func TestFlyoutRows(t *testing.T) {
	for _, scale := range []int{1, 2} {
		dp := func(v int) int { return v * scale }
		desc := "A straight line between two points that you click."
		m := &Menu{Flyout: true, Items: []MenuItem{
			{Label: "Trendline", Icon: icons.Indicators, Keys: Shortcut{Mods: key.ModAlt, Key: "T"}, Tip: Tip{Name: "Trendline", Desc: desc}},
			{Label: "Ray", Icon: icons.Indicators},
			{Label: "Info line"},
		}}
		w := newMenuWindow(t, scale, m)
		w.open()
		card := m.popup.Rect()
		button := image.Rectangle{Min: image.Pt(dp(100), dp(20)), Max: image.Pt(dp(100), dp(20)).Add(w.button.size)}
		if card.Min != image.Pt(button.Max.X+dp(4), button.Min.Y-dp(6)) {
			t.Errorf("at %d× the flyout is at %v, want 4 dp right of the button at %v and its first row level with it", scale, card, button)
		}
		// The shortcut's keys have a space between them on a Mac (24.4).
		if _, ok := w.Find("⌥ T"); !ok {
			t.Errorf("at %d× the row's keys aren't \"⌥ T\"", scale)
		}
		row, plain := w.rowAt(t, "Trendline"), w.rowAt(t, "Info line")
		if row.Dy() != dp(40) || plain.Dy() != dp(40) {
			t.Errorf("at %d× the rows are %d and %d px high, want 40 dp", scale, row.Dy(), plain.Dy())
		}
		// The label is after the icon's 28 dp, also in a row without one.
		label, _ := w.Find("Trendline")
		other, _ := w.Find("Info line")
		if label.Min.X != row.Min.X+dp(4+28+4) || other.Min.X != label.Min.X {
			t.Errorf("at %d× the labels begin at %d and %d in rows from %d", scale, label.Min.X, other.Min.X, row.Min.X)
		}

		// The row's tip: to the right of the flyout, level with the row, after the delay.
		w.Move(float32(row.Min.X+dp(20)), float32(row.Min.Y+dp(20)))
		after(t, w.Window, 500*time.Millisecond, "with the pointer on a row with a tip")
		w.Advance(time.Second)
		d, ok := w.Find(desc)
		if !ok {
			t.Fatalf("at %d×: no tooltip for the row", scale)
		}
		// The name is in the row and in the tip.
		var name image.Rectangle
		for _, text := range w.Texts() {
			if text.Text == "Trendline" && text.Bounds.Min.X >= card.Max.X {
				name = text.Bounds
			}
		}
		tip := image.Rect(name.Min.X-dp(8), name.Min.Y-dp(3), max(name.Max.X, d.Max.X)+dp(8), d.Max.Y+dp(3))
		if tip.Min.X != card.Max.X+dp(4) {
			t.Errorf("at %d× the tip at %v isn't 4 dp right of the flyout at %v", scale, tip, card)
		}
		if mid := tip.Min.Y + tip.Max.Y - row.Min.Y - row.Max.Y; mid < -1 || mid > 1 {
			t.Errorf("at %d× the tip at %v isn't level with the row at %v", scale, tip, row)
		}
		// A row without a tip has none, and a key hides it.
		ray := w.rowAt(t, "Ray")
		w.Move(float32(ray.Min.X+dp(20)), float32(ray.Min.Y+dp(20)))
		w.Advance(time.Second)
		if _, ok := w.Find(desc); ok {
			t.Errorf("at %d× the tip is there with the pointer on another row", scale)
		}
		w.Move(float32(row.Min.X+dp(20)), float32(row.Min.Y+dp(20)))
		w.Advance(time.Second)
		w.Press(key.NameDownArrow, 0)
		if _, ok := w.Find(desc); ok {
			t.Errorf("at %d× the tip is there after a key", scale)
		}
	}
}

// A menu at a place of the window, as for a right click.
func TestMenuOpensAtAPoint(t *testing.T) {
	m := &Menu{Items: []MenuItem{{Label: "Copy price"}, {Label: "Paste"}}}
	w := newMenuWindow(t, 1, m)
	m.OpenAt(w.h, image.Rectangle{Min: image.Pt(300, 200), Max: image.Pt(300, 200)})
	w.Frame()
	if got := m.popup.Rect().Min; got != image.Pt(300, 204) {
		t.Errorf("the menu is at %v", got)
	}
	w.click(t, "Paste")
	if len(w.picks) != 1 || w.picks[0] != 1 {
		t.Errorf("picks %v", w.picks)
	}
	// Near the corner it stays in the window.
	m.OpenAt(w.h, image.Rectangle{Min: image.Pt(590, 390), Max: image.Pt(590, 390)})
	w.Frame()
	if r := m.popup.Rect(); !r.In(image.Rect(8, 8, 592, 392)) {
		t.Errorf("a menu opened at the corner is at %v", r)
	}
}

func TestTallMenuScrolls(t *testing.T) {
	m := &Menu{}
	for i := range 40 {
		m.Items = append(m.Items, MenuItem{Label: fmt.Sprintf("Item %d", i), Picked: i == 30})
	}
	w := newMenuWindow(t, 1, m)
	w.open()
	card := m.popup.Rect()
	if !card.In(image.Rect(8, 8, 592, 392)) || card.Dy() < 300 {
		t.Fatalf("a menu of 40 rows is at %v in a window of 600 × 400", card)
	}
	shown := func(label string) bool {
		r, ok := w.FindButton(label)
		return ok && r.Min.Y >= card.Min.Y && r.Max.Y <= card.Max.Y
	}
	// It opens with the picked row in view.
	if !shown("Item 30") || shown("Item 0") {
		t.Errorf("when it opens: the picked row shows %v, the first %v", shown("Item 30"), shown("Item 0"))
	}
	x, y := float32(card.Min.X+40), float32(card.Min.Y+40)
	w.Move(x, y)
	w.Scroll(x, y, 0, -5000)
	if !shown("Item 0") || m.scroll != 0 {
		t.Errorf("after the wheel to the top: the first row shows %v, scrolled by %d", shown("Item 0"), m.scroll)
	}
	w.Scroll(x, y, 0, 64)
	if shown("Item 0") || shown("Item 1") || !shown("Item 2") || m.scroll != 64 {
		t.Errorf("after the wheel by two rows: scrolled by %d", m.scroll)
	}
	w.Scroll(x, y, 0, 5000)
	if !shown("Item 39") || m.scroll != m.most || m.most != 40*32+12-card.Dy() {
		t.Errorf("after the wheel to the end: the last row shows %v, scrolled by %d of %d", shown("Item 39"), m.scroll, m.most)
	}
	// The keys scroll to the highlighted row.
	w.Press(key.NameHome, 0)
	if !shown("Item 0") || m.hot != 0 {
		t.Errorf("after Home: the first row shows %v, item %d is highlighted", shown("Item 0"), m.hot)
	}
	w.Press(key.NameUpArrow, 0)
	if !shown("Item 39") || m.hot != 39 {
		t.Errorf("after Up from the first: the last row shows %v, item %d is highlighted", shown("Item 39"), m.hot)
	}
	// A click on a row that was scrolled to picks that row.
	w.Scroll(x, y, 0, -5000)
	w.Scroll(x, y, 0, 320)
	w.Click(x, float32(card.Min.Y+6+16))
	if len(w.picks) != 1 || w.picks[0] != 10 {
		t.Errorf("a click on the first row in view after scrolling by 10 rows: picks %v", w.picks)
	}
	// The wheel goes as far as in a browser on this system, as a List's does.
	w.Scroll(x, y, 0, -5000)
	w2 := newMenuWindow(t, 2, m)
	w2.open()
	at := m.popup.Rect().Min.Add(image.Pt(80, 80))
	w2.Move(float32(at.X), float32(at.Y))
	w2.Scroll(float32(at.X), float32(at.Y), 0, -5000)
	w2.Scroll(float32(at.X), float32(at.Y), 0, 64)
	if want := int(wheelPx(64, 2)); m.scroll != want {
		t.Errorf("at 2×, after the wheel by 64: scrolled by %d px, want %d", m.scroll, want)
	}
	m.Close(w2.h)
	w.open()
	// A short menu takes nothing of the wheel.
	m.Items = m.Items[:3]
	w.open()
	if m.most != 0 || m.popup.Rect().Dy() != 3*32+12 {
		t.Errorf("a menu of 3 rows is %d px high and scrolls by %d", m.popup.Rect().Dy(), m.most)
	}
}

func TestSelect(t *testing.T) {
	types := []string{"Bars", "Candles", "Hollow candles", "Columns", "Line", "Line with markers", "Step line", "Area", "HLC area", "Baseline", "Renko", "Line break", "Kagi"}
	for _, scale := range []int{1, 2} {
		dp := func(v int) int { return v * scale }
		h := &Host{GOOS: "darwin"}
		th := NewTheme(theme.Dark, shaper)
		th.Host = h
		s := &Select{Options: types, Value: 1, Kind: Bar}
		changes := 0
		var size image.Point
		w := kittest.New(t, image.Pt(600, 500).Mul(scale), float32(scale), func(gtx layout.Context) {
			if s.Changed(gtx) {
				changes++
			}
			sgtx := gtx
			sgtx.Constraints.Min = image.Point{}
			at := op.Offset(image.Pt(dp(50), dp(10))).Push(gtx.Ops)
			size = s.Layout(sgtx, th).Size
			at.Pop()
			h.Layout(gtx, th)
		})
		label, ok := w.Find("Candles")
		text := th.Measure(free(float32(scale)), "Candles", Roomy)
		if !ok || label.Min.X != dp(50+8) || size != image.Pt(dp(8)+text.X+dp(22), dp(34)) {
			t.Fatalf("at %d× the select shows \"Candles\" %v at %v and is %v", scale, ok, label, size)
		}
		// It is a button with the current option as its name.
		if r, ok := w.FindButton("Candles"); !ok || r.Min != image.Pt(dp(50), dp(10)) || r.Size() != size {
			t.Errorf("at %d× the select is found as a button at %v: %v", scale, r, ok)
		}
		w.Click(float32(dp(60)), float32(dp(20)))
		if !s.menu.IsOpen(h) || !s.button.Open {
			t.Fatalf("at %d× a click doesn't open the list", scale)
		}
		card := s.menu.popup.Rect()
		if card.Min != image.Pt(dp(50), dp(10+34+4)) || card.Dx() < size.X || !s.menu.Items[1].Picked || s.menu.Items[0].Picked {
			t.Errorf("at %d× the list is at %v under a select of %v", scale, card, size)
		}
		r, ok := w.FindButton("Renko")
		if !ok {
			t.Fatalf("at %d×: no row \"Renko\"", scale)
		}
		w.Click(float32(r.Min.X+dp(10)), float32(r.Min.Y+dp(10)))
		w.Frame()
		if changes != 1 || s.Value != 10 || s.menu.IsOpen(h) {
			t.Errorf("at %d×, after a pick of \"Renko\": changed %d times, the value is %d, the list is open %v", scale, changes, s.Value, s.menu.IsOpen(h))
		}
		if _, ok := w.Find("Renko"); !ok {
			t.Errorf("at %d× the select doesn't show \"Renko\"", scale)
		}
		// The same one again isn't a change, and the button closes the list.
		w.Click(float32(dp(60)), float32(dp(20)))
		if !s.menu.IsOpen(h) || !s.menu.Items[10].Picked {
			t.Fatalf("at %d× the list doesn't open again with \"Renko\" as the picked row", scale)
		}
		if s.menu.hot == 10 {
			t.Errorf("at %d×, opened with the pointer, the picked row is highlighted", scale)
		}
		w.Click(float32(r.Min.X+dp(10)), float32(r.Min.Y+dp(10))) // the row is where it was
		if s.menu.IsOpen(h) {
			t.Fatalf("at %d× a click on the picked row leaves the list open", scale)
		}
		w.Click(float32(dp(60)), float32(dp(20)))
		w.Click(float32(dp(60)), float32(dp(20)))
		w.Frame()
		if changes != 1 || s.menu.IsOpen(h) {
			t.Errorf("at %d×, after picking the same and opening and closing: changed %d times, open %v", scale, changes, s.menu.IsOpen(h))
		}
		// With the keyboard: Tab to it, Space, and the picked row is the highlighted one; Up goes on from
		// there, Enter picks, and the focus is back on it.
		w.Press(key.NameTab, 0)
		w.Press(key.NameSpace, 0)
		if s.menu.hot != 10 {
			t.Errorf("at %d×, opened with the keyboard, row %d is highlighted, want the picked one", scale, s.menu.hot)
		}
		w.Press(key.NameUpArrow, 0)
		w.Press(key.NameReturn, 0)
		w.Frame()
		if changes != 2 || s.Value != 9 || !s.button.focused {
			t.Errorf("at %d×, with the keyboard: changed %d times, the value is %d, the select has the focus %v", scale, changes, s.Value, s.button.focused)
		}
		// A width of its own.
		s.Width = 160
		w.Frame()
		if size.X != dp(160) {
			t.Errorf("at %d× a select of 160 dp is %d px wide", scale, size.X)
		}
	}
}

// A menu that is open and not touched asks for no frames and allocates next to nothing in one.
func TestMenuAtRest(t *testing.T) {
	m := &Menu{Items: []MenuItem{
		{Label: "Reset the chart", Keys: Shortcut{Mods: key.ModShortcut, Key: "R"}}, {Header: "Scale"},
		{Label: "Logarithmic", Checked: true}, {Label: "Candles", Icon: icons.Indicators, Picked: true},
	}}
	w := newMenuWindow(t, 1, m)
	w.open()
	asleep(t, w.Window, "with a menu open")
	frames := w.Frames()
	w.Advance(time.Minute)
	if w.Frames() != frames {
		t.Errorf("%d frames in a minute with a menu open", w.Frames()-frames)
	}
	for range 3 {
		w.Frame()
	}
	if n := testing.AllocsPerRun(20, w.Frame); n > 16 {
		t.Errorf("%v allocations for a frame with a menu open", n)
	}
}

// A row's second line is cut to the menu's width: it doesn't make the menu wider.
func TestMenuDetailDoesNotWidenTheMenu(t *testing.T) {
	plain := &Menu{Items: []MenuItem{{Label: "Alpha"}, {Label: "Beta"}}}
	w := newMenuWindow(t, 1, plain)
	w.open()
	w.Frame()
	want := plain.Rect().Dx()
	detail := &Menu{Items: []MenuItem{{Label: "Alpha", Detail: strings.Repeat("RELIANCE, HDFCBANK, ", 8) + "1h"}, {Label: "Beta"}}}
	w = newMenuWindow(t, 1, detail)
	w.open()
	w.Frame()
	if got := detail.Rect().Dx(); got != want {
		t.Errorf("the menu is %d wide with a long second line, %d without", got, want)
	}
}
