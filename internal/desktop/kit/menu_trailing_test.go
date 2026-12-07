package kit

import (
	"image"
	"slices"
	"testing"
	"time"

	"gioui.org/io/key"
	"gioui.org/layout"
	"gioui.org/unit"

	"tradecraft/internal/desktop/icons"
)

// toggles collects what the menu's Toggled says and flips the item's On, as a caller does.
func toggles(w *menuWindow) *[]int {
	got := new([]int)
	w.each = func(gtx layout.Context) {
		for {
			i, ok := w.m.Toggled(gtx)
			if !ok {
				break
			}
			*got = append(*got, i)
			w.m.Items[i].On = !w.m.Items[i].On
		}
	}
	return got
}

// A menu is 4 dp from what it hangs from, or Gap, and Rect is where it is.
func TestMenuGapAndRect(t *testing.T) {
	for _, tc := range []struct{ gap, want int }{{0, 4}, {2, 2}, {1, 1}} {
		m := &Menu{Items: []MenuItem{{Label: "Bars"}, {Label: "Candles"}}, Gap: unit.Dp(tc.gap)}
		w := newMenuWindow(t, 1, m)
		w.open()
		if got := m.Rect(); got.Min != image.Pt(100, 20+34+tc.want) || got != m.popup.Rect() || got.Empty() {
			t.Errorf("with Gap %d the menu is at %v, want %d dp under the button", tc.gap, got, tc.want)
		}
	}
}

// With no row highlighted, the first Down or Up goes to the picked row, as in tradingview.com's
// chart-type menu, and from there on. Home and End go to the ends whatever is picked.
func TestFirstArrowGoesToThePickedRow(t *testing.T) {
	for _, tc := range []struct {
		name string
		keys []key.Name
		want int
	}{
		{"Down", []key.Name{key.NameDownArrow}, 2},
		{"Up", []key.Name{key.NameUpArrow}, 2},
		{"Down, Down", []key.Name{key.NameDownArrow, key.NameDownArrow}, 3},
		{"Up, Up", []key.Name{key.NameUpArrow, key.NameUpArrow}, 1},
		{"Home", []key.Name{key.NameHome}, 0},
		{"End", []key.Name{key.NameEnd}, 3},
		{"Tab", []key.Name{key.NameTab}, 2},
	} {
		m := &Menu{Items: []MenuItem{{Label: "Bars"}, {Label: "Candles"}, {Label: "Line", Picked: true}, {Label: "Area"}}}
		w := newMenuWindow(t, 1, m)
		w.open()
		if m.hot != -1 {
			t.Fatalf("%s: opened with the pointer, row %d is highlighted", tc.name, m.hot)
		}
		for _, k := range tc.keys {
			w.Press(k, 0)
		}
		if m.hot != tc.want {
			t.Errorf("%s highlights row %d, want %d", tc.name, m.hot, tc.want)
		}
	}
	// A picked row that can't be chosen is no place to start from.
	m := &Menu{Items: []MenuItem{{Label: "Bars"}, {Label: "Line", Picked: true, Disabled: true}, {Label: "Area"}}}
	w := newMenuWindow(t, 1, m)
	w.open()
	w.Press(key.NameDownArrow, 0)
	if m.hot != 0 {
		t.Errorf("with a disabled picked row, Down highlights row %d, want 0", m.hot)
	}
}

// A row with a star, as in tradingview.com's interval menu (measurements file, 2.3): a box of 24 dp, 6 dp
// from the row's right edge, shown while the row is under the pointer, highlighted or starred. A click on
// it is reported by Toggled and leaves the menu open; a click on the rest of the row picks it.
func TestMenuStar(t *testing.T) {
	const add, remove = "Add to favorites", "Remove from favorites"
	for _, scale := range []int{1, 2} {
		dp := func(v int) int { return v * scale }
		m := &Menu{MinWidth: 196, Items: []MenuItem{
			{Header: "Minutes"},
			{Label: "1 minute", Trailing: TrailingStar},
			{Label: "5 minutes", Trailing: TrailingStar, On: true},
			{Label: "15 minutes", Trailing: TrailingStar, Picked: true},
			{Label: "Custom…"},
		}}
		w := newMenuWindow(t, scale, m)
		toggled := toggles(w)
		w.open()
		if got := m.Rect().Dx(); got != dp(196) {
			t.Fatalf("at %d× the menu is %d px wide, want 196 dp", scale, got)
		}
		// At rest only the starred row shows its star.
		if _, ok := w.FindButton(add); ok {
			t.Errorf("at %d× a star that isn't on shows at rest", scale)
		}
		row := w.rowAt(t, "5 minutes")
		star, ok := w.FindButton(remove)
		want := image.Rect(row.Max.X-dp(6+24), row.Min.Y+dp(4), row.Max.X-dp(6), row.Max.Y-dp(4))
		if !ok || star != want || row.Dy() != dp(32) {
			t.Errorf("at %d× the starred row's star is at %v (found %v), want %v in the row at %v", scale, star, ok, want, row)
		}

		// Under the pointer a row shows its star, and stays highlighted while the pointer is on the star.
		row = w.rowAt(t, "1 minute")
		w.Move(float32(row.Min.X+dp(10)), float32(row.Min.Y+dp(10)))
		star, ok = w.FindButton(add)
		if !ok || star.Min != image.Pt(row.Max.X-dp(6+24), row.Min.Y+dp(4)) || m.hot != 1 {
			t.Fatalf("at %d×, with the pointer on a row, its star is at %v (found %v); row %d is highlighted", scale, star, ok, m.hot)
		}
		at := image.Pt(star.Min.X+dp(12), star.Min.Y+dp(12))
		w.Move(float32(at.X), float32(at.Y))
		if _, ok := w.FindButton(add); !ok || m.hot != 1 {
			t.Errorf("at %d×, with the pointer on the star, it shows %v and row %d is highlighted", scale, ok, m.hot)
		}
		// Its tooltip is above it, 4 dp away.
		w.Advance(time.Second)
		var tip image.Rectangle
		for _, text := range w.Texts() {
			if text.Text == add {
				tip = text.Bounds
			}
		}
		if tip.Empty() || tip.Max.Y+dp(3) != star.Min.Y-dp(4) {
			t.Errorf("at %d× the star's tooltip has its text at %v, want its card 4 dp above the star at %v", scale, tip, star)
		}

		// A click on the star toggles and leaves the menu open.
		w.Click(float32(at.X), float32(at.Y))
		if !slices.Equal(*toggled, []int{1}) || len(w.picks) != 0 || !m.IsOpen(w.h) {
			t.Fatalf("at %d×, after a click on the star: toggled %v, picked %v, open %v", scale, *toggled, w.picks, m.IsOpen(w.h))
		}
		w.Frame()
		if _, ok := w.FindButton(remove); !ok || !m.Items[1].On {
			t.Errorf("at %d× the star that was clicked isn't on", scale)
		}
		asleep(t, w.Window, "after a star was clicked")
		// A click on the row beside the star picks it.
		w.Click(float32(row.Min.X+dp(10)), float32(row.Min.Y+dp(10)))
		if !slices.Equal(w.picks, []int{1}) || len(*toggled) != 1 || m.IsOpen(w.h) {
			t.Errorf("at %d×, after a click on the row: picked %v, toggled %v, open %v", scale, w.picks, *toggled, m.IsOpen(w.h))
		}
	}
}

// With the keyboard: the arrows, Home and End go from row to row. Tab goes to a row's star before the next
// row, and Shift+Tab back, without leaving the menu. Enter toggles the star it is on, and picks the row
// otherwise.
func TestMenuStarKeys(t *testing.T) {
	m := &Menu{Items: []MenuItem{
		{Label: "1 minute", Trailing: TrailingStar},
		{Label: "5 minutes", Trailing: TrailingStar},
		{Label: "Custom…"},
	}}
	w := newMenuWindow(t, 1, m)
	toggled := toggles(w)
	w.open()
	at := func(when string, row int, onStar bool) {
		t.Helper()
		if m.hot != row || m.onTrailing != onStar {
			t.Errorf("%s: row %d, on its star %v; want row %d, %v", when, m.hot, m.onTrailing, row, onStar)
		}
	}
	w.Press(key.NameTab, 0)
	at("Tab", 0, false)
	w.Press(key.NameTab, 0)
	at("Tab, Tab", 0, true)
	if _, ok := w.FindButton("Add to favorites"); !ok {
		t.Error("the star that Tab went to doesn't show")
	}
	w.Press(key.NameReturn, 0)
	if !slices.Equal(*toggled, []int{0}) || len(w.picks) != 0 || !m.IsOpen(w.h) {
		t.Fatalf("Enter on a star: toggled %v, picked %v, open %v", *toggled, w.picks, m.IsOpen(w.h))
	}
	at("after Enter on the star", 0, true)
	w.Press(key.NameTab, 0)
	at("Tab from a star", 1, false)
	w.Press(key.NameTab, key.ModShift)
	at("Shift+Tab from a row", 0, true)
	w.Press(key.NameTab, key.ModShift)
	at("Shift+Tab from a star", 0, false)
	w.Press(key.NameTab, key.ModShift)
	at("Shift+Tab from the first row", 2, false)
	w.Press(key.NameTab, key.ModShift)
	at("Shift+Tab onto a row with a star", 1, true)
	w.Press(key.NameDownArrow, 0)
	at("Down from a star", 2, false)
	w.Press(key.NameUpArrow, 0)
	at("Up", 1, false)
	w.Press(key.NameTab, 0)
	w.Press(key.NameHome, 0)
	at("Home from a star", 0, false)
	w.Press(key.NameEnd, 0)
	at("End", 2, false)
	if w.button.focused || w.other.focused {
		t.Error("Tab took the focus out of the menu")
	}
	w.Press(key.NameUpArrow, 0)
	w.Press(key.NameEnter, 0)
	if !slices.Equal(w.picks, []int{1}) || len(*toggled) != 1 || m.IsOpen(w.h) {
		t.Errorf("Enter on a row with a star: picked %v, toggled %v, open %v", w.picks, *toggled, m.IsOpen(w.h))
	}
}

// A row with a switch, as "Dark theme" in tradingview.com's main menu (measurements file, 2.4): a click on
// the row and Enter on it flip the switch and leave the menu open.
func TestMenuSwitch(t *testing.T) {
	for _, scale := range []int{1, 2} {
		dp := func(v int) int { return v * scale }
		m := &Menu{Flyout: true, MinWidth: 260, Items: []MenuItem{
			{Label: "Help", Icon: icons.Help},
			{},
			{Label: "Dark theme", Icon: icons.Moon, Trailing: TrailingSwitch, On: true},
		}}
		w := newMenuWindow(t, scale, m)
		toggled := toggles(w)
		w.open()
		row := w.rowAt(t, "Dark theme")
		if m.Rect().Dx() != dp(260) || row.Dx() != dp(248) || row.Dy() != dp(40) {
			t.Errorf("at %d× the menu is %v and the row %v, want 260 dp and 248 × 40", scale, m.Rect(), row)
		}
		label, _ := w.Find("Dark theme")
		if label.Min.X != row.Min.X+dp(36) {
			t.Errorf("at %d× the label begins %d px into the row, want 36 dp", scale, label.Min.X-row.Min.X)
		}
		gtx := testContext(image.Point{}, float32(scale))
		if got, want := trailingRect(gtx, TrailingSwitch, row.Size()), image.Rect(dp(248-8-38), dp(10), dp(248-8), dp(30)); got != want {
			t.Errorf("at %d× the switch is at %v in its row, want %v", scale, got, want)
		}
		if got, want := trailingRect(gtx, TrailingStar, image.Pt(dp(184), dp(32))), image.Rect(dp(184-6-24), dp(4), dp(184-6), dp(28)); got != want {
			t.Errorf("at %d× a star is at %v in its row, want %v", scale, got, want)
		}
		w.click(t, "Dark theme")
		if !slices.Equal(*toggled, []int{2}) || len(w.picks) != 0 || !m.IsOpen(w.h) || m.Items[2].On {
			t.Fatalf("at %d×, after a click on the row: toggled %v, picked %v, open %v, on %v", scale, *toggled, w.picks, m.IsOpen(w.h), m.Items[2].On)
		}
		w.Press(key.NameReturn, 0) // the pointer is on the row, which is highlighted
		w.Press(key.NameUpArrow, 0)
		w.Press(key.NameDownArrow, 0)
		w.Press(key.NameEnter, 0)
		if !slices.Equal(*toggled, []int{2, 2, 2}) || len(w.picks) != 0 || !m.IsOpen(w.h) {
			t.Errorf("at %d×, after Enter on the row twice: toggled %v, picked %v, open %v", scale, *toggled, w.picks, m.IsOpen(w.h))
		}
		// Tab goes past the row: the switch isn't a stop of its own.
		w.Press(key.NameTab, 0)
		if m.hot != 0 || m.onTrailing {
			t.Errorf("at %d× Tab from the switch's row is at row %d, on a trailing control %v", scale, m.hot, m.onTrailing)
		}
		w.click(t, "Help")
		if !slices.Equal(w.picks, []int{0}) || m.IsOpen(w.h) {
			t.Errorf("at %d×, after a click on a plain row: picked %v, open %v", scale, w.picks, m.IsOpen(w.h))
		}
	}
}

// A menu with stars and a switch that is open and not touched asks for no frames.
func TestMenuWithTrailingControlsAtRest(t *testing.T) {
	m := &Menu{Items: []MenuItem{
		{Label: "1 minute", Trailing: TrailingStar, On: true}, {Label: "Dark theme", Trailing: TrailingSwitch, On: true},
	}}
	w := newMenuWindow(t, 1, m)
	w.open()
	asleep(t, w.Window, "with the menu open")
	frames := w.Frames()
	w.Advance(time.Minute)
	if w.Frames() != frames {
		t.Errorf("%d frames in a minute with the menu open", w.Frames()-frames)
	}
}

// A caller that asks Toggled with a context without events, such as the window's content under a dialog,
// hears of a toggle in the frame after the menu found it, as Button's and List's callers do.
func TestMenuToggledWithoutEvents(t *testing.T) {
	m := &Menu{Items: []MenuItem{{Label: "Help"}, {Label: "Dark theme", Trailing: TrailingSwitch}}}
	w := newMenuWindow(t, 1, m)
	var got []int
	w.each = func(gtx layout.Context) {
		for {
			i, ok := m.Toggled(gtx.Disabled())
			if !ok {
				break
			}
			got = append(got, i)
		}
	}
	w.open()
	w.click(t, "Dark theme")
	if !slices.Equal(got, []int{1}) {
		t.Errorf("a click on the switch's row was heard as %v", got)
	}
}
