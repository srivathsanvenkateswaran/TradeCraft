package kit

import (
	"fmt"
	"image"
	"math"
	"slices"
	"strconv"
	"strings"
	"testing"

	"gioui.org/f32"
	"gioui.org/io/event"
	"gioui.org/io/input"
	"gioui.org/io/key"
	"gioui.org/io/pointer"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/paint"

	"tradecraft/internal/desktop/icons"
	"tradecraft/internal/desktop/kit/kittest"
	"tradecraft/internal/desktop/theme"
)

// listWindow is a window with a list of n rows that has the window's whole width and height.
type listWindow struct {
	*kittest.Window
	l      *List
	n      int
	drawn  []int // the rows of the last frame
	states map[int]RowState
	clicks []int
	row    func(gtx layout.Context, i int, st RowState) layout.Dimensions // what else a row has
}

func newListWindow(t *testing.T, l *List, n int, size image.Point, scale float32) *listWindow {
	lw := &listWindow{l: l, n: n}
	th := NewTheme(theme.Dark, shaper)
	lw.Window = kittest.New(t, size, scale, func(gtx layout.Context) {
		for {
			i, ok := l.Clicked(gtx)
			if !ok {
				break
			}
			lw.clicks = append(lw.clicks, i)
		}
		lw.drawn, lw.states = lw.drawn[:0], map[int]RowState{}
		l.Layout(gtx, th, lw.n, func(gtx layout.Context, i int, st RowState) layout.Dimensions {
			lw.drawn = append(lw.drawn, i)
			lw.states[i] = st
			if lw.row != nil {
				return lw.row(gtx, i, st)
			}
			return ListItem(gtx, th, fmt.Sprint("row ", i), "meta")
		})
	})
	return lw
}

// hovered is the rows of the last frame that were drawn as hovered.
func (lw *listWindow) hovered() []int {
	var rows []int
	for _, i := range lw.drawn {
		if lw.states[i].Hovered {
			rows = append(rows, i)
		}
	}
	return rows
}

// wheel turns the wheel by what moves a list px device pixels, whatever the platform's wheel says for that.
func (lw *listWindow) wheel(x, y, px, scale float32) {
	lw.Scroll(x, y, 0, px/wheelPx(1, scale))
}

func TestListDrawsOnlyRowsInView(t *testing.T) {
	l := &List{RowHeight: 32, Selected: -1}
	for _, scale := range []float32{1, 1.5, 2} {
		lw := newListWindow(t, l, 10_000, image.Pt(int(300*scale), int(320*scale)), scale)
		for _, to := range []int{0, 5, 4321, 9_999} {
			l.ScrollTo(to)
			lw.Frame()
			if len(lw.drawn) > 12 || !slices.Contains(lw.drawn, to) {
				t.Errorf("at %gx, with row %d in view: rows %v are laid out", scale, to, lw.drawn)
			}
			first, end := l.InView()
			if first != lw.drawn[0] || end != lw.drawn[len(lw.drawn)-1]+1 {
				t.Errorf("at %gx: rows %d to %d are in view, and %v are laid out", scale, first, end, lw.drawn)
			}
		}
		lw.n = 3 // the list is shorter now: it starts at its first row again
		if lw.Frame(); !slices.Equal(lw.drawn, []int{0, 1, 2}) {
			t.Errorf("at %gx, of 3 rows %v are laid out", scale, lw.drawn)
		}
		lw.n = 0
		if lw.Frame(); len(lw.drawn) != 0 {
			t.Errorf("at %gx, of no rows %v are laid out", scale, lw.drawn)
		}
	}
}

// A list is as high as its rows, up to what there is, and the width is what it is given.
func TestListSize(t *testing.T) {
	th := NewTheme(theme.Dark, shaper)
	for _, tc := range []struct {
		n, min, max, want int
		rowH              int
	}{{0, 0, 300, 0, 32}, {3, 0, 300, 96, 32}, {30, 0, 300, 300, 32}, {3, 200, 300, 200, 32}, {2, 0, 300, 64, 0}} {
		gtx := testContext(image.Pt(200, tc.max), 1)
		gtx.Constraints.Min.Y = tc.min
		l := List{RowHeight: 32, Selected: -1}
		if tc.rowH == 0 {
			l.RowHeight = 0
		}
		var inner image.Point
		got := l.Layout(gtx, th, tc.n, func(gtx layout.Context, i int, st RowState) layout.Dimensions {
			inner = gtx.Constraints.Max
			return layout.Dimensions{Size: gtx.Constraints.Min}
		}).Size
		if got != image.Pt(200, tc.want) {
			t.Errorf("%d rows in %d to %d px are %v, want %d high", tc.n, tc.min, tc.max, got, tc.want)
		}
		if tc.n > 0 && inner.X != 180 {
			t.Errorf("a row has %d px for its content, want 200 less 10 at each side", inner.X)
		}
	}
}

func TestListClickAndHover(t *testing.T) {
	l := &List{RowHeight: 32, Selected: 2}
	lw := newListWindow(t, l, 5, image.Pt(300, 320), 1)
	if l.Hovered() != -1 || len(lw.hovered()) != 0 {
		t.Errorf("row %d is hovered before the pointer came", l.Hovered())
	}
	for i, want := range []RowState{{}, {}, {Selected: true}, {}, {}} {
		if lw.states[i] != want {
			t.Errorf("row %d is %+v, want %+v", i, lw.states[i], want)
		}
	}
	lw.Move(50, 40)
	if l.Hovered() != 1 || !slices.Equal(lw.hovered(), []int{1}) || lw.Cursor() != pointer.CursorDefault {
		t.Errorf("over row 1: row %d is hovered, %v are drawn so, and the cursor is %v", l.Hovered(), lw.hovered(), lw.Cursor())
	}
	lw.Move(50, 70)
	if l.Hovered() != 2 || lw.states[2] != (RowState{true, true}) || lw.states[1].Hovered {
		t.Errorf("over row 2: row %d is hovered, the states are %v", l.Hovered(), lw.states)
	}
	lw.Move(50, 300) // under the rows
	if l.Hovered() != -1 || len(lw.hovered()) != 0 || lw.Cursor() != pointer.CursorDefault {
		t.Errorf("under the rows: row %d is hovered, and the cursor is %v", l.Hovered(), lw.Cursor())
	}
	lw.Click(50, 100)
	lw.Click(50, 10)
	lw.Click(50, 10)
	lw.Click(50, 300)
	lw.Drag(50, 10, 50, 100, 3) // let go on another row
	if !slices.Equal(lw.clicks, []int{3, 0, 0}) {
		t.Errorf("rows %v were clicked, want 3, 0 and 0", lw.clicks)
	}
	if l.Selected != 2 {
		t.Errorf("a click selects row %d: that is for the caller", l.Selected)
	}
	right := pointer.Event{Source: pointer.Mouse, Buttons: pointer.ButtonSecondary, Position: f32.Pt(50, 10)}
	press, release := right, right
	press.Kind, release.Kind, release.Buttons = pointer.Press, pointer.Release, 0
	if lw.Send(press, release); len(lw.clicks) != 3 {
		t.Errorf("a right click is a click")
	}
}

// Nothing is drawn when nothing changes: not while the pointer moves within a row, or over a list without
// hovered rows, and not for a wheel that has nothing to scroll.
func TestListDrawsNoFrameWithoutAChange(t *testing.T) {
	l := &List{RowHeight: 32, Selected: -1}
	lw := newListWindow(t, l, 5, image.Pt(300, 320), 1)
	count := func(what string, want int, do func()) {
		t.Helper()
		before := lw.Frames()
		if do(); lw.Frames()-before != want {
			t.Errorf("%s: %d frames, want %d", what, lw.Frames()-before, want)
		}
	}
	count("a move under the rows", 0, func() { lw.Move(50, 300) })
	count("a move onto a row", 1, func() { lw.Move(50, 40) })
	count("a move on it", 0, func() { lw.Move(200, 45) })
	count("a move to the next", 1, func() { lw.Move(200, 70) })
	count("the wheel", 0, func() { lw.Scroll(200, 70, 0, 50) })
	lw.n = 500
	lw.Frame()
	lw.Frame()
	// The row under the pointer is another one, and is drawn as hovered in the frame that scrolls.
	count("the wheel with rows to scroll", 1, func() { lw.wheel(200, 70, 40, 1) })
	if got := lw.hovered(); !slices.Equal(got, []int{3}) || l.Hovered() != 3 {
		t.Errorf("70 px into a list that scrolled 40 px, rows %v are hovered", got)
	}
	if at, ok := lw.Wakeup(); ok {
		t.Errorf("another frame at %v", at)
	}
}

func TestListMoveScrolls(t *testing.T) {
	l := &List{RowHeight: 32}
	lw := newListWindow(t, l, 100, image.Pt(300, 320), 1)
	inView := func(row int) {
		t.Helper()
		r, ok := lw.Find(fmt.Sprint("row ", row))
		if !ok || r.Min.Y < 0 || r.Max.Y > 320 {
			t.Errorf("row %d is at %v, in a list of 320 px", row, r)
		}
	}
	for range 30 {
		l.Move(1, 100)
		lw.Frame()
		inView(l.Selected)
	}
	if l.Selected != 30 || !lw.states[30].Selected {
		t.Errorf("after 30 moves row %d is selected", l.Selected)
	}
	if lw.drawn[0] != 21 {
		t.Errorf("row %d is at the top, want 21: no further than needed", lw.drawn[0])
	}
	l.Move(-5, 100)
	if lw.Frame(); l.Selected != 25 || lw.drawn[0] != 21 {
		t.Errorf("5 back: row %d is selected and %d at the top", l.Selected, lw.drawn[0])
	}
	l.Move(-1000, 100)
	if lw.Frame(); l.Selected != 0 {
		t.Errorf("a move past the start selects row %d", l.Selected)
	}
	inView(0)
	l.Move(1000, 100)
	if lw.Frame(); l.Selected != 99 {
		t.Errorf("a move past the end selects row %d", l.Selected)
	}
	inView(99)
	for _, tc := range []struct{ from, delta, n, want int }{
		{-1, 1, 5, 0}, {-1, -1, 5, 0}, {8, 1, 5, 4}, {8, -1, 5, 3}, {-1, 1, 0, -1}, {2, 0, 5, 2},
	} {
		l := List{Selected: tc.from}
		if l.Move(tc.delta, tc.n); l.Selected != tc.want {
			t.Errorf("from %d of %d rows by %d: row %d, want %d", tc.from, tc.n, tc.delta, l.Selected, tc.want)
		}
	}
}

// Headings aren't hovered, clicked or selected, and the one above a row that Move goes to is shown with it.
func TestListHeadings(t *testing.T) {
	heading := func(i int) bool { return i%10 == 0 }
	l := &List{RowHeight: 32, Selected: 0, Heading: heading}
	lw := newListWindow(t, l, 30, image.Pt(300, 160), 1)
	if lw.states[0].Selected {
		t.Error("a heading is drawn as selected")
	}
	lw.Move(50, 10)
	if l.Hovered() != -1 || len(lw.hovered()) != 0 || lw.Cursor() != pointer.CursorDefault {
		t.Errorf("over a heading: row %d is hovered, and the cursor is %v", l.Hovered(), lw.Cursor())
	}
	lw.Click(50, 10)
	lw.Click(50, 40)
	if !slices.Equal(lw.clicks, []int{1}) {
		t.Errorf("rows %v were clicked, want 1", lw.clicks)
	}
	var got []int
	for _, delta := range []int{1, 8, 1, 1, -1, -1, -20, 100} {
		l.Move(delta, 30)
		got = append(got, l.Selected)
	}
	if want := []int{1, 9, 11, 12, 11, 9, 1, 29}; !slices.Equal(got, want) {
		t.Errorf("the moves went to %v, want %v", got, want)
	}
	lw.Frame()
	l.Move(-17, 30)
	if lw.Frame(); l.Selected != 11 || lw.drawn[0] != 10 {
		t.Errorf("row %d is selected with row %d at the top, want 11 and its heading", l.Selected, lw.drawn[0])
	}
}

func TestWheelScrollsTheList(t *testing.T) {
	for _, scale := range []float32{1, 2} {
		l := &List{RowHeight: 32, Selected: -1}
		lw := newListWindow(t, l, 100, image.Pt(int(300*scale), int(320*scale)), scale)
		lw.Move(50, 40*scale)
		lw.wheel(50, 40*scale, 80*scale, scale)
		if lw.drawn[0] != 2 || len(lw.drawn) != 11 {
			t.Errorf("at %gx, 80 dp down: rows %v", scale, lw.drawn)
		}
		if r, _ := lw.Find("row 3"); r.Min.Y < int(16*scale) || r.Max.Y > int(48*scale) {
			t.Errorf("at %gx, 80 dp down, row 3 is at %v", scale, r)
		}
		if !slices.Equal(lw.hovered(), []int{3}) {
			t.Errorf("at %gx: rows %v are hovered, want the one that is under the pointer now", scale, lw.hovered())
		}
		lw.wheel(50, 40*scale, 1e6, scale)
		if last := lw.drawn[len(lw.drawn)-1]; last != 99 || len(lw.drawn) != 10 {
			t.Errorf("at %gx, at the end: rows %v", scale, lw.drawn)
		}
		lw.Click(50, 310*scale)
		lw.wheel(50, 40*scale, -1e6, scale)
		if lw.drawn[0] != 0 || len(lw.drawn) != 10 {
			t.Errorf("at %gx, back at the start: rows %v", scale, lw.drawn)
		}
		lw.Click(50, 40*scale)
		if !slices.Equal(lw.clicks, []int{99, 1}) {
			t.Errorf("at %gx: rows %v were clicked, want 99 and 1", scale, lw.clicks)
		}
	}
}

// A press whose row the wheel moves away before the release isn't a click on the row that came there.
func TestWheelDuringAPress(t *testing.T) {
	l := &List{RowHeight: 32, Selected: -1}
	lw := newListWindow(t, l, 100, image.Pt(300, 320), 1)
	lw.Move(50, 40)
	e := pointer.Event{Source: pointer.Mouse, Position: f32.Pt(50, 40)}
	press, release := e, e
	press.Kind, press.Buttons, release.Kind = pointer.Press, pointer.ButtonPrimary, pointer.Release
	lw.Send(press)
	lw.wheel(50, 40, 64, 1)
	if lw.Send(release); len(lw.clicks) != 0 {
		t.Errorf("rows %v were clicked", lw.clicks)
	}
}

// What a wheel scrolls is what a browser scrolls.
func TestWheelDistance(t *testing.T) {
	for _, tc := range []struct {
		goos           string
		d, scale, want float32
	}{
		{"darwin", 24, 2, 24}, // points already times the scale
		{"windows", 120, 1, 100}, {"windows", 120, 1.5, 150}, {"windows", -30, 1, -25},
		{"linux", 10, 1, 100}, {"linux", -10, 2, -200}, // a notch on X11
		{"linux", 100, 2, 200}, {"linux", 3.5, 2, 7}, // Wayland
		// In a browser Gio passes the wheel event's CSS pixels times the scale: 10 is 10, not X11's notch.
		{"js", 10, 1, 10}, {"js", -10, 2, -10}, {"js", 100, 2, 100}, {"js", 3.5, 1, 3.5},
	} {
		if got := wheelPxOn(tc.goos, tc.d, tc.scale); math.Abs(float64(got-tc.want)) > 1e-3 {
			t.Errorf("%s: %g at %gx is %g px, want %g", tc.goos, tc.d, tc.scale, got, tc.want)
		}
	}
}

// What a list doesn't need of a wheel's turn is for what it is in, as in a browser.
func TestWheelGoesOnOutsideTheList(t *testing.T) {
	l := &List{RowHeight: 32, Selected: -1}
	th := NewTheme(theme.Dark, shaper)
	tag := new(int)
	outer := float32(0)
	w := kittest.New(t, image.Pt(300, 320), 1, func(gtx layout.Context) {
		for {
			e, ok := gtx.Event(pointer.Filter{Target: tag, Kinds: pointer.Scroll, ScrollY: pointer.ScrollRange{Min: -1000, Max: 1000}})
			if !ok {
				break
			}
			if e, ok := e.(pointer.Event); ok {
				outer += e.Scroll.Y
			}
		}
		event.Op(gtx.Ops, tag)
		l.Layout(gtx, th, 12, func(gtx layout.Context, i int, _ RowState) layout.Dimensions { return layout.Dimensions{} })
	})
	w.Move(50, 40)
	if w.Scroll(50, 40, 0, 10); outer != 0 {
		t.Errorf("the list has 64 px to scroll, and %g of 10 went past it", outer)
	}
	w.Scroll(50, 40, 0, 500)
	w.Scroll(50, 40, 0, 500)
	if outer < 500 {
		t.Errorf("at its end the list kept all but %g px", outer)
	}
}

// When the focus goes to a button in a row that is partly out of view, that comes into view.
func TestFocusScrollsTheList(t *testing.T) {
	var buttons [20]Button
	l := &List{RowHeight: 40, Selected: -1}
	lw := newListWindow(t, l, 20, image.Pt(300, 170), 1)
	th := NewTheme(theme.Dark, shaper)
	lw.row = func(gtx layout.Context, i int, st RowState) layout.Dimensions {
		buttons[i].Label = "Add"
		gtx.Constraints.Min = image.Point{}
		return buttons[i].Layout(gtx, th)
	}
	lw.Frame()
	for i := range 5 {
		lw.Press(key.NameTab, 0)
		if !buttons[i].focused {
			t.Fatalf("button %d doesn't have the focus", i)
		}
	}
	if l.off != 30 {
		t.Errorf("the list scrolled %d px, want 30 for all of row 4, with rows %v", l.off, lw.drawn)
	}
}

// A press on a button in a row isn't a click on the row. The row stays hovered.
func TestButtonInARow(t *testing.T) {
	del := &Button{Kind: Ghost, Icon: icons.Close, Size: Mini}
	deleted := 0
	th := NewTheme(theme.Dark, shaper)
	l := &List{RowHeight: 32, Selected: -1}
	lw := newListWindow(t, l, 5, image.Pt(300, 320), 1)
	lw.row = func(gtx layout.Context, i int, st RowState) layout.Dimensions {
		d := ListItem(gtx, th, "BTCUSDT", "")
		if st.Hovered {
			for del.Clicked(gtx) {
				deleted++
			}
			at := op.Offset(image.Pt(gtx.Constraints.Max.X-18, 0)).Push(gtx.Ops)
			gtx.Constraints.Min = image.Point{}
			del.Layout(gtx, th)
			at.Pop()
		}
		return d
	}
	lw.Move(50, 48)
	lw.Move(280, 48)
	if !del.Hovered() || !slices.Equal(lw.hovered(), []int{1}) {
		t.Errorf("over the button: it is hovered: %v, and so are the rows %v", del.Hovered(), lw.hovered())
	}
	if lw.Click(280, 48); deleted != 1 || len(lw.clicks) != 0 {
		t.Errorf("a click on the button: it got %d, and the rows %v", deleted, lw.clicks)
	}
	if lw.Click(50, 48); deleted != 1 || !slices.Equal(lw.clicks, []int{1}) { // the text doesn't hide the row
		t.Errorf("a click beside it: it got %d, and the rows %v", deleted, lw.clicks)
	}
}

// A press on a row takes the focus from a text field, as one on a button does.
func TestPressOnARowTakesTheFocus(t *testing.T) {
	th := NewTheme(theme.Dark, shaper)
	var f TextField
	var fs FocusSet
	l := &List{RowHeight: 32, Selected: -1}
	first := true
	w := kittest.New(t, image.Pt(300, 320), 1, func(gtx layout.Context) {
		if first {
			first = false
			f.Focus(gtx)
		}
		fgtx := gtx
		fgtx.Constraints.Min = image.Point{}
		f.Layout(fgtx, th, &fs)
		defer op.Offset(image.Pt(0, 100)).Push(gtx.Ops).Pop()
		gtx.Constraints = layout.Constraints{Max: image.Pt(300, 200)}
		l.Layout(gtx, th, 3, func(gtx layout.Context, i int, _ RowState) layout.Dimensions { return layout.Dimensions{} })
	})
	w.Type("ab")
	w.Click(50, 110)
	if w.Type("cd"); f.Text() != "ab" {
		t.Errorf("after a press on a row the field has %q", f.Text())
	}
}

// Without events, as under a dialog, nothing is hovered, and afterwards the list works again.
func TestListUnderADialog(t *testing.T) {
	l := &List{RowHeight: 32, Selected: -1}
	th := NewTheme(theme.Dark, shaper)
	disabled, clicks := false, 0
	w := kittest.New(t, image.Pt(300, 320), 1, func(gtx layout.Context) {
		if disabled {
			gtx = gtx.Disabled()
		}
		for {
			if _, ok := l.Clicked(gtx); !ok {
				break
			}
			clicks++
		}
		l.Layout(gtx, th, 100, func(gtx layout.Context, i int, _ RowState) layout.Dimensions { return layout.Dimensions{} })
	})
	w.Move(50, 40)
	disabled = true
	w.Frame()
	if l.Hovered() != -1 || l.over {
		t.Errorf("without events: row %d is hovered, the list: %v", l.Hovered(), l.over)
	}
	w.Click(50, 40)
	w.Scroll(50, 40, 0, 100)
	if clicks != 0 || l.off != 0 {
		t.Errorf("without events: %d clicks, scrolled %d", clicks, l.off)
	}
	disabled = false
	w.Frame()
	if w.Move(51, 40); l.Hovered() != 1 || !l.over {
		t.Errorf("with events again: row %d is hovered, the list: %v", l.Hovered(), l.over)
	}
	if w.Click(50, 40); clicks != 1 {
		t.Errorf("with events again: %d clicks", clicks)
	}
}

// The thumb follows the pointer, and gets to both ends, also when it is larger than its part of a long list.
func TestScrollbarDrag(t *testing.T) {
	for _, n := range []int{20, 100, 5000} {
		for _, scale := range []float32{1, 2} {
			l := &List{RowHeight: 32, Selected: -1}
			lw := newListWindow(t, l, n, image.Pt(int(300*scale), int(320*scale)), scale)
			x := 296 * scale
			// Screen readers and tests find the bar by its name.
			if r, ok := lw.FindDescribed("Scroll bar"); !ok || r != image.Rect(int(292*scale), 0, int(300*scale), int(320*scale)) {
				t.Errorf("%d rows at %gx: the scrollbar is found at %v: %v", n, scale, r, ok)
			}
			lw.Drag(x, 5*scale, x, 160*scale, 1)
			if at := float64(l.off) / float64(n*int(32*scale)-int(320*scale)); at < 0.45 || at > 1 {
				t.Errorf("%d rows at %gx: a drag to the middle scrolled %.2f of the way", n, scale, at)
			}
			lw.Drag(x, 160*scale, x, 500*scale, 7)
			if _, end := l.InView(); end != n {
				t.Errorf("%d rows at %gx: at the end of the bar row %d is the last", n, scale, end-1)
			}
			if lw.Drag(x, 310*scale, x, -100*scale, 7); l.off != 0 {
				t.Errorf("%d rows at %gx: at the start of the bar the list is %d px down", n, scale, l.off)
			}
			if len(lw.clicks) != 0 {
				t.Errorf("rows %v under the bar were clicked", lw.clicks)
			}
			if lw.Move(x, 5*scale); lw.Cursor() != pointer.CursorDefault {
				t.Errorf("the cursor over the bar is %v", lw.Cursor())
			}
		}
	}
}

// A drag keeps the thumb where it was taken: there and back is where it started. A press beside the thumb
// brings its middle there.
func TestScrollbarPress(t *testing.T) {
	l := &List{RowHeight: 32, Selected: -1}
	lw := newListWindow(t, l, 100, image.Pt(300, 320), 1) // a thumb of 32 px, with 288 to go for 2880
	send := func(kind pointer.Kind, y float32) {
		e := pointer.Event{Kind: kind, Source: pointer.Mouse, Position: f32.Pt(296, y)}
		if kind != pointer.Release {
			e.Buttons = pointer.ButtonPrimary
		}
		lw.Send(e)
	}
	lw.Move(296, 30)
	for _, tc := range []struct {
		kind pointer.Kind
		y    float32
		want int
	}{
		{pointer.Press, 30, 0}, {pointer.Move, 31, 10}, {pointer.Move, 130, 1000}, {pointer.Move, 30, 0}, {pointer.Move, 80, 500}, {pointer.Release, 80, 500},
		{pointer.Press, 216, 2000}, {pointer.Move, 217, 2010}, {pointer.Release, 217, 2010},
	} {
		if send(tc.kind, tc.y); max(l.off-tc.want, tc.want-l.off) > 1 {
			t.Errorf("after %v at %g the list is %d px down, want %d", tc.kind, tc.y, l.off, tc.want)
		}
	}
	lw.Move(296, 300)
	if max(l.off-2010, 2010-l.off) > 1 {
		t.Errorf("after the release the list still follows the pointer, to %d", l.off)
	}
}

// Another scale, as on another screen, leaves the same rows in view.
func TestListKeepsItsPlaceAtAnotherScale(t *testing.T) {
	l := &List{RowHeight: 32, Selected: -1}
	lw := newListWindow(t, l, 100, image.Pt(300, 320), 1)
	l.ScrollTo(50)
	lw.Frame()
	lw = newListWindow(t, l, 100, image.Pt(600, 640), 2)
	if lw.drawn[0] != 41 || len(lw.drawn) != 10 {
		t.Errorf("rows %v are in view, want 41 to 50", lw.drawn)
	}
}

func TestTableColumns(t *testing.T) {
	for _, scale := range []int{1, 2} {
		th := NewTheme(theme.Dark, shaper)
		tab := &Table{Cols: []Col{{Title: "Symbol"}, {Title: "Last", Width: 80, Right: true}, {Title: "Chg%", Width: 64, Right: true}, {Width: 18}}, Header: true, SortBy: -1, List: List{Selected: -1}}
		var room [4]int
		w := kittest.New(t, image.Pt(300, 320).Mul(scale), float32(scale), func(gtx layout.Context) {
			tab.Layout(gtx, th, 3, func(gtx layout.Context, row, col int, _ RowState) layout.Dimensions {
				room[col] = gtx.Constraints.Max.X
				if col == 3 {
					return layout.Dimensions{}
				}
				return th.Label(gtx, []string{"BTCUSDT", "67,000.50", "+1.23%"}[col], Small, th.Text)
			})
		})
		if want := []int{0, 138 * scale, 218 * scale, 282 * scale, 300 * scale}; !slices.Equal(tab.edges, want) {
			t.Errorf("at %d×: the columns' edges are %v, want %v", scale, tab.edges, want)
		}
		if want := [4]int{122 * scale, 64 * scale, 48 * scale, 2 * scale}; room != want {
			t.Errorf("at %d×: the cells have %v px, want %v", scale, room, want)
		}
		for text, want := range map[string]struct{ left, right int }{
			"Symbol": {8, 0}, "BTCUSDT": {8, 0}, "Last": {0, 210}, "67,000.50": {0, 210}, "Chg%": {0, 274}, "+1.23%": {0, 274},
		} {
			r, ok := w.Find(text)
			if !ok || want.left != 0 && r.Min.X != want.left*scale || want.right != 0 && r.Max.X != want.right*scale {
				t.Errorf("at %d×: %q is at %v, want from %d or to %d dp", scale, text, r, want.left, want.right)
			}
		}
	}
	// The columns without a width share the rest, with nothing lost to rounding, and have none if there is none.
	for _, tc := range []struct {
		width int
		want  []int
	}{{300, []int{0, 66, 133, 233, 300}}, {301, []int{0, 67, 134, 234, 301}}, {60, []int{0, 0, 0, 100, 100}}} {
		tab := &Table{Cols: []Col{{}, {}, {Width: 100}, {}}}
		if tab.columns(free(1), tc.width); !slices.Equal(tab.edges, tc.want) {
			t.Errorf("in %d px the edges are %v, want %v", tc.width, tab.edges, tc.want)
		}
	}
}

// tableWindow is a window with a table of 100 rows of one text and one number. With sort, it asks for the
// clicks on the titles.
func tableWindow(t *testing.T, tab *Table, sort bool) (w *kittest.Window, sorted, clicked *[]int) {
	th := NewTheme(theme.Dark, shaper)
	tab.Cols = []Col{{Title: "Symbol"}, {Title: "Last", Width: 80, Right: true}, {Width: 34}}
	tab.Header = true
	sorted, clicked = new([]int), new([]int)
	w = kittest.New(t, image.Pt(300, 310), 1, func(gtx layout.Context) {
		for sort {
			c, ok := tab.SortClicked(gtx)
			if !ok {
				break
			}
			*sorted = append(*sorted, c)
		}
		for {
			i, ok := tab.Clicked(gtx)
			if !ok {
				break
			}
			*clicked = append(*clicked, i)
		}
		tab.Layout(gtx, th, 100, func(gtx layout.Context, row, col int, _ RowState) layout.Dimensions {
			return th.Label(gtx, fmt.Sprintf("%c%d", 'a'+col, row), Small, th.Text)
		})
	})
	return w, sorted, clicked
}

func TestTableSortClick(t *testing.T) {
	tab := &Table{SortBy: -1, List: List{Selected: -1}}
	w, sorted, clicked := tableWindow(t, tab, true)
	frames := w.Frames()
	w.Move(200, 15)
	if w.Cursor() != pointer.CursorDefault {
		t.Errorf("the cursor over a title is %v", w.Cursor())
	}
	w.Click(200, 15)
	w.Click(20, 15)
	w.Click(290, 15) // a column without a title
	w.Click(20, 45)
	if !slices.Equal(*sorted, []int{1, 0}) || !slices.Equal(*clicked, []int{0}) {
		t.Errorf("the titles %v and the rows %v were clicked, want 1 and 0, and 0", *sorted, *clicked)
	}
	// A title that sorts is a button with its text as its name.
	if r, ok := w.FindButton("Last"); !ok || !image.Pt(200, 15).In(r) {
		t.Errorf("the title \"Last\" is a button at %v: %v", r, ok)
	}
	if tab.SortBy != -1 || w.Frames() == frames {
		t.Errorf("the table sorts by %d itself", tab.SortBy)
	}
	for _, text := range []string{"↓", "↑"} {
		if _, ok := w.Find(text); ok {
			t.Errorf("an unsorted table has a %s", text)
		}
	}
	tab.SortBy, tab.Desc = 1, true
	w.Frame()
	title, _ := w.Find("Last")
	if arrow, ok := w.Find("↓"); !ok || arrow.Min.X < title.Max.X || arrow.Max.X != 300-34-8 {
		t.Errorf("the arrow is at %v, with the title at %v", arrow, title)
	}
	tab.SortBy, tab.Desc = 0, false
	w.Frame()
	title, _ = w.Find("Symbol")
	if arrow, ok := w.Find("↑"); !ok || arrow.Min.X < title.Max.X || title.Min.X != 8 {
		t.Errorf("the arrow is at %v, with the title at %v", arrow, title)
	}

	// The titles of a table that doesn't ask for their clicks are only text.
	w, _, _ = tableWindow(t, &Table{SortBy: -1, List: List{Selected: -1}}, false)
	if _, ok := w.FindButton("Last"); ok {
		t.Error("a title that does nothing is a button")
	}
	w.Move(200, 100)
	w.Move(200, 15)
	frames = w.Frames()
	if w.Move(20, 15); w.Cursor() != pointer.CursorDefault || w.Frames() != frames {
		t.Errorf("a title that does nothing has the cursor %v and needs %d frames", w.Cursor(), w.Frames()-frames)
	}
}

func TestStickyHeader(t *testing.T) {
	tab := &Table{SortBy: -1, List: List{Selected: -1}}
	w, _, clicked := tableWindow(t, tab, false)
	before, _ := w.Find("Last")
	w.Move(20, 100)
	w.Scroll(20, 100, 0, 100/wheelPx(1, 1))
	after, ok := w.Find("Last")
	if !ok || after != before || before.Min.Y < 0 || before.Max.Y > 30 {
		t.Errorf("the title is at %v, and after scrolling at %v", before, after)
	}
	if tab.first != 3 { // 100 px of rows of 28
		t.Errorf("row %d is at the top", tab.first)
	}
	// What is under the header isn't clicked through it, and the row below it is the right one.
	w.Click(20, 20)
	w.Click(20, 31)
	if !slices.Equal(*clicked, []int{3}) {
		t.Errorf("rows %v were clicked, want 3", *clicked)
	}
	if w.Scroll(20, 10, 0, 100/wheelPx(1, 1)); tab.off != 200 {
		t.Errorf("the wheel over the header: the table is %d px down, want 200", tab.off)
	}
	if tab.Move(1000, 100); tab.Selected != 99 {
		t.Errorf("row %d is selected", tab.Selected)
	}
	w.Frame()
	if r, ok := w.Find("a99"); !ok || r.Max.Y > 310 {
		t.Errorf("the last row is at %v", r)
	}
}

// A frame of a list or a table allocates nothing itself, whatever number of rows there are.
func TestListLayoutDoesNotAllocate(t *testing.T) {
	th := NewTheme(theme.Dark, shaper)
	l := &List{Selected: 3, Heading: func(i int) bool { return i%10 == 0 }}
	tab := &Table{
		Cols: []Col{{Title: "Symbol"}, {Title: "Last", Width: 80, Right: true}}, Header: true, SortBy: 1, Desc: true, List: List{Selected: -1},
	}
	for name, draw := range map[string]func(gtx layout.Context){
		"list": func(gtx layout.Context) {
			l.Clicked(gtx)
			l.Layout(gtx, th, 5000, func(gtx layout.Context, i int, st RowState) layout.Dimensions {
				if i%10 == 0 {
					return ListGroup(gtx, th, "MOVING AVERAGES", th.Muted)
				}
				return ListItem(gtx, th, "Exponential Moving Average (EMA)", "on price")
			})
		},
		"table": func(gtx layout.Context) {
			tab.SortClicked(gtx)
			tab.Clicked(gtx)
			tab.Layout(gtx, th, 5000, func(gtx layout.Context, row, col int, st RowState) layout.Dimensions {
				return th.Label(gtx, "67,000.50", Small, th.Text)
			})
		},
	} {
		gtx := testContext(image.Pt(600, 800), 2)
		var r input.Router
		gtx.Source = r.Source()
		frame := func() {
			gtx.Ops.Reset()
			draw(gtx)
		}
		for range 3 {
			frame()
			r.Frame(gtx.Ops)
		}
		if n := testing.AllocsPerRun(50, frame); n != 0 {
			t.Errorf("%v allocations for a frame of a %s", n, name)
		}
	}
}

func TestListItemCutsTheName(t *testing.T) {
	th := NewTheme(theme.Dark, shaper)
	w := kittest.New(t, image.Pt(200, 40), 1, func(gtx layout.Context) {
		ListItem(gtx, th, "Volume Weighted Average Price with bands", "on price")
	})
	name, _ := w.Find("Volume Weighted Average Price with bands")
	meta, ok := w.Find("on price")
	if !ok || meta.Max.X != 200 || name.Min.X != 0 || meta.Min.X-name.Max.X < 10 || name.Max.X < 120 {
		t.Errorf("the name is at %v and the meta text at %v", name, meta)
	}
}

// A click whose row is gone by the time of the frame that reads it isn't reported after that frame's Layout.
func TestClickOnARowThatIsGone(t *testing.T) {
	th := NewTheme(theme.Dark, shaper)
	l := &List{RowHeight: 32, Selected: -1}
	n := 5
	var clicks []int
	w := kittest.New(t, image.Pt(300, 320), 1, func(gtx layout.Context) {
		l.Layout(gtx, th, n, func(gtx layout.Context, i int, _ RowState) layout.Dimensions { return layout.Dimensions{} })
		for {
			i, ok := l.Clicked(gtx)
			if !ok {
				break
			}
			clicks = append(clicks, i)
		}
	})
	w.Click(50, 140)
	n = 3
	e := pointer.Event{Source: pointer.Mouse, Position: f32.Pt(50, 140)}
	press, release := e, e
	press.Kind, press.Buttons, release.Kind = pointer.Press, pointer.ButtonPrimary, pointer.Release
	if w.Send(press, release); !slices.Equal(clicks, []int{4}) {
		t.Errorf("rows %v were clicked, the second time with 3 rows left", clicks)
	}
}

// Move and ScrollTo scroll the rows under a pointer that rests. The row that is under it then is the hovered
// one in that very frame, and not the row that was there before.
func TestScrollToKeepsTheHoverUnderThePointer(t *testing.T) {
	l := &List{RowHeight: 20, Selected: -1}
	lw := newListWindow(t, l, 100, image.Pt(200, 100), 1)
	lw.Move(50, 50) // in row 2
	if got := lw.hovered(); !slices.Equal(got, []int{2}) {
		t.Fatalf("before: rows %v are hovered", got)
	}
	// Every frame's hovered rows: Gio says in the frame after the scroll which row the pointer is over.
	var hovered [][]int
	th := NewTheme(theme.Dark, shaper)
	lw.row = func(gtx layout.Context, i int, st RowState) layout.Dimensions {
		for len(hovered) <= lw.Frames() {
			hovered = append(hovered, nil)
		}
		if st.Hovered {
			hovered[lw.Frames()] = append(hovered[lw.Frames()], i)
		}
		return ListItem(gtx, th, fmt.Sprint("row ", i), "")
	}
	check := func(what string, want int) {
		t.Helper()
		if len(hovered) == 0 {
			t.Fatalf("%s: no frame", what)
		}
		if hovered[len(hovered)-1] == nil {
			t.Errorf("%s: no row is hovered", what)
		}
		for _, rows := range hovered {
			if rows == nil { // a frame before this step
				continue
			}
			if !slices.Equal(rows, []int{want}) {
				t.Errorf("%s: the frames' hovered rows are %v, want %d in each", what, hovered, want)
				break
			}
		}
		hovered = nil
	}
	l.ScrollTo(30) // rows 26 to 30 are in view, 28 under the pointer
	lw.Frame()
	check("ScrollTo", 28)
	l.Selected = 28
	l.Move(-10, 100) // to 18, which comes to the top
	lw.Frame()
	check("Move by 10 rows up", 20)
	if l.Hovered() != 20 {
		t.Errorf("after Move, row %d is hovered", l.Hovered())
	}
}

// The list stays where it is scrolled to when the number of rows changes, as far as there are rows, also
// when they are loaded again and there are none for a frame.
func TestScrollPositionHoldsWhenTheRowsChange(t *testing.T) {
	l := &List{RowHeight: 20, Selected: -1}
	lw := newListWindow(t, l, 100, image.Pt(200, 100), 1)
	lw.Move(50, 50)
	lw.wheel(50, 50, 410, 1) // row 20, 10 px in
	first := func() int { f, _ := l.InView(); return f }
	if first() != 20 || l.off != 410 {
		t.Fatalf("after the wheel: row %d is first, at %d px", first(), l.off)
	}
	for _, n := range []int{120, 60, 26} {
		lw.n = n
		lw.Frame()
		if first() != 20 || l.off != 410 {
			t.Errorf("with %d rows: row %d is first, at %d px", n, first(), l.off)
		}
	}
	// Fewer rows than it is scrolled to: the end is in view.
	lw.n = 22
	lw.Frame()
	if _, end := l.InView(); end != 22 || l.off != 22*20-100 {
		t.Errorf("with 22 rows: the last in view is %d, at %d px", end-1, l.off)
	}
	// Loaded again: no rows for a frame, then all of them. The place is the one from before.
	lw.n = 100
	lw.Frame()
	lw.wheel(50, 50, 70, 1)
	at := l.off
	lw.n = 0
	lw.Frame()
	lw.n = 100
	lw.Frame()
	if l.off != at || first() != at/20 {
		t.Errorf("after loading again through no rows: at %d px, was at %d", l.off, at)
	}
}

// The gallery's table keeps its selection on the same symbol when a click on a title sorts the rows.
func TestGalleryTableKeepsItsSelection(t *testing.T) {
	th := NewTheme(theme.Dark, shaper)
	th.Host = &Host{}
	page := Gallery(th)
	if !page.Show("list") {
		t.Fatal("the gallery has no page \"list\"")
	}
	w := kittest.New(t, image.Pt(900, 700), 1, func(gtx layout.Context) {
		page.Layout(gtx)
		th.Host.Layout(gtx, th)
	})
	selected := func() string {
		t.Helper()
		// The selected row is the one whose symbol's text is inside a selected area: found by its place,
		// level with the row at the table's Selected.
		title, ok := w.FindButton("Symbol")
		if !ok {
			t.Fatal("the gallery's table has no title \"Symbol\"")
		}
		for _, text := range w.Texts() {
			if text.Bounds.Min.X == title.Min.X+8 && text.Bounds.Min.Y > title.Max.Y {
				row := (text.Bounds.Min.Y - title.Max.Y) / 28
				if row == page.table.Selected {
					return text.Text
				}
			}
		}
		return ""
	}
	before := selected()
	if before != "SOLUSDT" {
		t.Fatalf("the selected row is %q", before)
	}
	for _, title := range []string{"Last", "Last", "Chg%", "Symbol"} {
		r, _ := w.FindButton(title)
		w.Click(float32(r.Min.X+r.Dx()/2), float32(r.Min.Y+r.Dy()/2))
		if got := selected(); got != before {
			t.Errorf("after a click on %q the selected row is %q, was %q", title, got, before)
		}
	}
}

// A list in a dialog is laid out with events while the window's content has none. What asks Clicked and
// SortClicked there, as symbol search does for its results, hears of the clicks that Layout found, in
// the frame after them.
func TestListInADialogIsAskedWithoutEvents(t *testing.T) {
	tab := &Table{SortBy: -1, Header: true, Cols: []Col{{Title: "Symbol"}, {Title: "Last", Width: 80, Right: true}}, List: List{Selected: -1}}
	var clicked, sorted []int
	open := false
	w, h, th := dialogWindow(t, image.Pt(800, 600), 1, func(gtx layout.Context, th *Theme) {
		if open && gtx.Enabled() {
			t.Fatal("the window's content has events under the dialog")
		}
		for {
			i, ok := tab.Clicked(gtx)
			if !ok {
				break
			}
			clicked = append(clicked, i)
		}
		for {
			c, ok := tab.SortClicked(gtx)
			if !ok {
				break
			}
			sorted = append(sorted, c)
		}
	})
	d := &Dialog{Title: "Symbols", Fitted: true, Body: func(gtx layout.Context) layout.Dimensions {
		return tab.Layout(gtx, th, 5, func(gtx layout.Context, row, col int, _ RowState) layout.Dimensions {
			return th.Label(gtx, fmt.Sprintf("%c%d", 'a'+col, row), Small, th.Text)
		})
	}}
	d.Open(h, nil)
	open = true
	w.Frame()
	w.Frame()
	row, ok := w.Find("a2")
	if !ok {
		t.Fatal("the dialog has no row a2")
	}
	w.Move(float32(row.Min.X+2), float32(row.Min.Y+2))
	w.Frame()
	if tab.Hovered() != 2 {
		t.Errorf("row %d is hovered after a frame without events for Clicked, want 2", tab.Hovered())
	}
	w.Click(float32(row.Min.X+2), float32(row.Min.Y+2))
	if !slices.Equal(clicked, []int{2}) {
		t.Errorf("a click on row 2 was heard as %v", clicked)
	}
	title, _ := w.FindButton("Last")
	w.Click(float32(title.Min.X+title.Dx()/2), float32(title.Min.Y+title.Dy()/2))
	if !slices.Equal(sorted, []int{1}) || !slices.Equal(clicked, []int{2}) {
		t.Errorf("a click on a title was heard as %v, with the rows %v", sorted, clicked)
	}
	asleep(t, w, "after the clicks")
}

// sectionsOf is three sections of rows called "<section>.<row>" under headings called "head <section>",
// each heading filled so that rows don't show through it.
func sectionsOf(th *Theme, rows ...int) []Section {
	secs := make([]Section, len(rows))
	for k, n := range rows {
		name := "head " + strconv.Itoa(k)
		secs[k] = Section{Rows: n, Head: func(gtx layout.Context) layout.Dimensions {
			paint.Fill(gtx.Ops, th.Bg)
			th.Label(gtx, name, Small, th.Muted)
			return layout.Dimensions{Size: gtx.Constraints.Max}
		}}
	}
	return secs
}

// A section's heading is at its top, and at the list's top while its rows scroll under it. The next
// section's heading pushes it out.
func TestSectionHeadsStay(t *testing.T) {
	for _, scale := range []int{1, 2} {
		th := NewTheme(theme.Dark, shaper)
		s := float32(scale)
		l := &List{RowHeight: 30, Selected: -1}
		secs := sectionsOf(th, 10, 10, 10)
		w := kittest.New(t, image.Pt(300, 150).Mul(scale), s, func(gtx layout.Context) {
			l.LayoutSections(gtx, th, secs, func(gtx layout.Context, sec, i int, _ RowState) layout.Dimensions {
				return th.Label(gtx, strconv.Itoa(sec)+"."+strconv.Itoa(i), Small, th.Text)
			})
		})
		top := func(name string) int {
			t.Helper()
			r, ok := w.Find(name)
			if !ok {
				return -1
			}
			return r.Min.Y / scale
		}
		heads := func() (n int) {
			for _, x := range w.Texts() {
				if strings.HasPrefix(x.Text, "head ") {
					n++
				}
			}
			return n
		}
		if y := top("head 0"); y != 0 {
			t.Errorf("at %d×: the first heading is at %d, want 0", scale, y)
		}
		if y := top("0.0"); y < 30 || y >= 60 {
			t.Errorf("at %d×: the first row is at %d, want it under its heading", scale, y)
		}
		scroll := func(dp float32) { w.Scroll(50*s, 100*s, 0, dp*s/wheelPx(1, s)) }

		// Into the first section: its heading stays while its rows go under it.
		scroll(75)
		if y := top("head 0"); y != 0 {
			t.Errorf("at %d×: scrolled into the first section, its heading is at %d, want 0", scale, y)
		}
		if n := heads(); n != 1 {
			t.Errorf("at %d×: %d headings are drawn, want the one", scale, n)
		}

		// The second heading is 11 rows down, at 330. Scrolled to 310 it is at 20 and has pushed the first
		// one up by 10.
		scroll(235)
		if y0, y1 := top("head 0"), top("head 1"); y0 != -10 || y1 != 20 {
			r, _ := w.Find("head 0")
			t.Errorf("at %d×: the headings are at %d (%v) and %d, want -10 and 20", scale, y0, r, y1)
		}

		// Into the second section: its heading is at the top and the first one's is gone.
		scroll(140)
		if y := top("head 1"); y != 0 {
			t.Errorf("at %d×: scrolled into the second section, its heading is at %d, want 0", scale, y)
		}
		if _, ok := w.Find("head 0"); ok {
			t.Errorf("at %d×: the first section's heading is still drawn", scale)
		}
		if n := heads(); n != 1 {
			t.Errorf("at %d×: %d headings are drawn, want one", scale, n)
		}
	}
}

// Rows and headings count from the list's top, a heading is no row to click, and neither is a row of a
// plain section. The rows under the heading that stays get no click through it.
func TestSectionRows(t *testing.T) {
	th := NewTheme(theme.Dark, shaper)
	l := &List{RowHeight: 30, Selected: -1}
	secs := sectionsOf(th, 2, 1, 3)
	secs[1].Plain = true
	var clicked [][2]int
	w := kittest.New(t, image.Pt(300, 150), 1, func(gtx layout.Context) {
		for {
			flat, ok := l.Clicked(gtx)
			if !ok {
				break
			}
			sec, i := l.SectionOf(flat)
			clicked = append(clicked, [2]int{sec, i})
		}
		l.LayoutSections(gtx, th, secs, func(gtx layout.Context, sec, i int, _ RowState) layout.Dimensions {
			return th.Label(gtx, strconv.Itoa(sec)+"."+strconv.Itoa(i), Small, th.Text)
		})
	})
	for flat, want := range [][2]int{{0, -1}, {0, 0}, {0, 1}, {1, -1}, {1, 0}, {2, -1}, {2, 0}, {2, 1}, {2, 2}, {-1, -1}} {
		if sec, i := l.SectionOf(flat); [2]int{sec, i} != want {
			t.Errorf("SectionOf(%d) = %d, %d, want %v", flat, sec, i, want)
		}
		if want[0] >= 0 {
			if got := l.FlatOf(want[0], want[1]); got != flat {
				t.Errorf("FlatOf(%d, %d) = %d, want %d", want[0], want[1], got, flat)
			}
		}
	}
	if got := l.FlatOf(1, 1); got != -1 {
		t.Errorf("FlatOf of a row that isn't there is %d", got)
	}
	w.Click(50, 15)  // the first heading
	w.Click(50, 45)  // 0.0
	w.Click(50, 135) // the plain section's row
	w.Frame()
	if want := [][2]int{{0, 0}}; !slices.Equal(clicked, want) {
		t.Errorf("clicked %v, want %v", clicked, want)
	}
	w.Move(50, 135)
	if h := l.Hovered(); h != -1 {
		t.Errorf("the plain section's row is hovered (%d)", h)
	}
	// Scrolled by 45: the first heading stays at the top, over row 0.0 (15 of it in view under it) and 0.1.
	clicked = nil
	w.Scroll(50, 100, 0, 45/wheelPx(1, 1))
	w.Click(50, 10)
	w.Frame()
	if len(clicked) != 0 {
		t.Errorf("a click on the heading that stays clicked %v", clicked)
	}
	w.Click(50, 40) // 0.1 is from 15 to 45
	w.Frame()
	if want := [][2]int{{0, 1}}; !slices.Equal(clicked, want) {
		t.Errorf("clicked %v, want %v", clicked, want)
	}

	// Move goes past headings and plain rows: from 0.1 to 2.0.
	l.Selected = 2
	l.Move(1, 9)
	if l.Selected != 6 {
		t.Errorf("Move went to %d, want 6", l.Selected)
	}
}

// A section without a heading is rows only, and a list of such sections is as a plain list.
func TestSectionsWithoutHeadings(t *testing.T) {
	th := NewTheme(theme.Dark, shaper)
	l := &List{RowHeight: 30, Selected: -1}
	w := kittest.New(t, image.Pt(300, 150), 1, func(gtx layout.Context) {
		l.LayoutSections(gtx, th, []Section{{Rows: 3}}, func(gtx layout.Context, sec, i int, _ RowState) layout.Dimensions {
			return th.Label(gtx, strconv.Itoa(sec)+"."+strconv.Itoa(i), Small, th.Text)
		})
	})
	if r, ok := w.Find("0.0"); !ok || r.Min.Y >= 30 {
		t.Errorf("the first row is at %v, want it at the top", r)
	}
	if sec, i := l.SectionOf(2); sec != 0 || i != 2 {
		t.Errorf("SectionOf(2) = %d, %d", sec, i)
	}
	// After a Layout the list has no sections.
	w2 := kittest.New(t, image.Pt(300, 150), 1, func(gtx layout.Context) {
		l.Layout(gtx, th, 3, func(gtx layout.Context, i int, _ RowState) layout.Dimensions { return layout.Dimensions{} })
	})
	w2.Frame()
	if sec, _ := l.SectionOf(0); sec != -1 {
		t.Errorf("a list laid out without sections has section %d", sec)
	}
}

// A table's sections have its cells, under headings as wide as the table.
func TestTableSections(t *testing.T) {
	th := NewTheme(theme.Dark, shaper)
	tab := &Table{Cols: []Col{{Title: "Symbol"}, {Title: "Last", Width: 80, Right: true}}, SortBy: -1, List: List{Selected: -1}}
	secs := sectionsOf(th, 2, 2)
	w := kittest.New(t, image.Pt(300, 200), 1, func(gtx layout.Context) {
		tab.LayoutSections(gtx, th, secs, func(gtx layout.Context, sec, i, col int, _ RowState) layout.Dimensions {
			return th.Label(gtx, strconv.Itoa(sec)+"."+strconv.Itoa(i)+"/"+strconv.Itoa(col), Small, th.Text)
		})
	})
	for name, want := range map[string]image.Point{"head 0": {0, 0}, "0.0/0": {8, 30}, "1.1/0": {8, 150}} {
		r, ok := w.Find(name)
		if !ok || r.Min.X != want.X || r.Min.Y < want.Y || r.Min.Y >= want.Y+30 {
			t.Errorf("%s is at %v (%v), want x %d in the row from %d", name, r, ok, want.X, want.Y)
		}
	}
	if r, ok := w.Find("1.0/1"); !ok || r.Max.X != 292 {
		t.Errorf("a right-aligned cell ends at %v, want 292", r)
	}
	if e := tab.Edges(); !slices.Equal(e, []int{0, 220, 300}) {
		t.Errorf("the columns' edges are %v", e)
	}
}

// A frame of a list in sections allocates nothing, whatever number of rows it has.
func TestSectionsDoNotAllocate(t *testing.T) {
	th := NewTheme(theme.Dark, shaper)
	tab := &Table{Cols: []Col{{}, {Width: 80, Right: true}}, SortBy: -1, List: List{Selected: -1, Marked: func(i int) bool { return i == 3 }}}
	head := func(gtx layout.Context) layout.Dimensions { return layout.Dimensions{Size: gtx.Constraints.Max} }
	secs := []Section{{Rows: 2000, Head: head}, {Rows: 3000, Head: head}}
	cell := func(gtx layout.Context, sec, row, col int, st RowState) layout.Dimensions {
		return th.Figures(gtx, "67,000.50", Roomy, th.Text, -1, th.Text)
	}
	gtx := testContext(image.Pt(600, 800), 2)
	var r input.Router
	gtx.Source = r.Source()
	frame := func() {
		gtx.Ops.Reset()
		tab.Clicked(gtx)
		tab.LayoutSections(gtx, th, secs, cell)
	}
	for range 3 {
		frame()
		r.Frame(gtx.Ops)
	}
	if n := testing.AllocsPerRun(50, frame); n != 0 {
		t.Errorf("%v allocations for a frame of a table in sections", n)
	}
}

// Offset is how far the list is scrolled, and Arrow takes the hand off the rows.
func TestListOffsetAndArrow(t *testing.T) {
	l := &List{Selected: -1}
	lw := newListWindow(t, l, 100, image.Pt(300, 320), 1)
	if l.Offset() != 0 {
		t.Errorf("a new list is scrolled by %d", l.Offset())
	}
	l.ScrollTo(20)
	lw.Frame()
	if got, want := l.Offset(), (21*listRowHeight)-320; got != want {
		t.Errorf("after ScrollTo(20) the list is scrolled by %d, want %d", got, want)
	}
	lw.Move(150, 100)
	if c := lw.Cursor(); c != pointer.CursorDefault {
		t.Errorf("the cursor over a row is %v, want the arrow", c)
	}
}

// ScrollBy scrolls by device pixels, no further than the ends, which CanScroll tells.
func TestListScrollBy(t *testing.T) {
	l := &List{Selected: -1}
	lw := newListWindow(t, l, 100, image.Pt(300, 320), 1)
	if back, on := l.CanScroll(); back || !on {
		t.Errorf("at the top CanScroll is %v, %v", back, on)
	}
	l.ScrollBy(45.5)
	lw.Frame()
	if got := l.Offset(); got != 46 && got != 45 {
		t.Errorf("after ScrollBy(45.5) the list is scrolled by %d", got)
	}
	l.ScrollBy(1e6)
	lw.Frame()
	most := 100*listRowHeight - 320
	if back, on := l.CanScroll(); l.Offset() != most || !back || on {
		t.Errorf("past the end the list is scrolled by %d (CanScroll %v, %v), want %d", l.Offset(), back, on, most)
	}
	l.ScrollBy(-1e6)
	lw.Frame()
	if l.Offset() != 0 {
		t.Errorf("past the start the list is scrolled by %d", l.Offset())
	}
}

// Stuck says which heading stays at the top and where it is drawn, cut to the list; ScrollbarWidth is the
// scrollbar's strip, none without a scrollbar.
func TestStuckAndScrollbarWidth(t *testing.T) {
	th := NewTheme(theme.Dark, shaper)
	l := &List{RowHeight: 30, Selected: -1}
	secs := sectionsOf(th, 10, 10)
	var gtxOf layout.Context
	w := kittest.New(t, image.Pt(300, 150), 1, func(gtx layout.Context) {
		gtxOf = gtx
		l.LayoutSections(gtx, th, secs, func(gtx layout.Context, _, _ int, _ RowState) layout.Dimensions {
			return layout.Dimensions{}
		})
	})
	if k, _ := l.Stuck(); k != -1 {
		t.Errorf("at the top the heading that stays is %d, want none: the first is in its place", k)
	}
	if got := l.ScrollbarWidth(gtxOf); got != scrollbarWidth {
		t.Errorf("the scrollbar's strip is %d, want %d", got, scrollbarWidth)
	}
	l.ScrollBy(75)
	w.Frame()
	if k, r := l.Stuck(); k != 0 || r != image.Rect(0, 0, 300, 30) {
		t.Errorf("scrolled into the first section the heading that stays is %d at %v", k, r)
	}
	// The second heading is at 330; at 310 it pushes the first one up by 10, which is cut to the list.
	l.ScrollBy(235)
	w.Frame()
	if k, r := l.Stuck(); k != 0 || r != image.Rect(0, 0, 300, 20) {
		t.Errorf("pushed up by the next heading the one that stays is %d at %v, want 0 at (0,0)-(300,20)", k, r)
	}
	// A list that has all of its rows in view has no scrollbar.
	short := &List{RowHeight: 30, Selected: -1}
	kittest.New(t, image.Pt(300, 150), 1, func(gtx layout.Context) {
		gtxOf = gtx
		short.LayoutSections(gtx, th, sectionsOf(th, 1, 1), func(gtx layout.Context, _, _ int, _ RowState) layout.Dimensions {
			return layout.Dimensions{}
		})
	})
	if got := short.ScrollbarWidth(gtxOf); got != 0 {
		t.Errorf("a list without a scrollbar has a strip of %d", got)
	}
}

// With HeadHeight a section's heading has a height of its own, as TradingView's watchlist sections (36 over
// rows of 30) and its calendar's days (40 over rows of 62) have: the rows are placed after it, RowTop and
// RowAt go between a row and its place, the heading that stays is that high, a click finds the row under
// the pointer, and ScrollTo brings a row into view. Without it a heading is a row high, as it always was.
func TestSectionHeadsOfTheirOwnHeight(t *testing.T) {
	for _, scale := range []int{1, 2} {
		th := NewTheme(theme.Dark, shaper)
		s := float32(scale)
		l := &List{RowHeight: 30, HeadHeight: 36, Selected: -1}
		secs := sectionsOf(th, 3, 10, 10)
		var clicked []int
		w := kittest.New(t, image.Pt(300, 150).Mul(scale), s, func(gtx layout.Context) {
			for {
				flat, ok := l.Clicked(gtx)
				if !ok {
					break
				}
				clicked = append(clicked, flat)
			}
			l.LayoutSections(gtx, th, secs, func(gtx layout.Context, sec, i int, _ RowState) layout.Dimensions {
				return th.Label(gtx, strconv.Itoa(sec)+"."+strconv.Itoa(i), Small, th.Text)
			})
		})
		box := func(name string) image.Rectangle {
			t.Helper()
			r, ok := w.Find(name)
			if !ok {
				t.Fatalf("at %d×: nothing says %q", scale, name)
			}
			return image.Rect(r.Min.X/scale, r.Min.Y/scale, r.Max.X/scale, r.Max.Y/scale)
		}
		// head 0 from 0 to 36, 0.0 from 36 to 66, 0.1 to 96, 0.2 to 126, head 1 from 126 to 162.
		if y := box("head 0").Min.Y; y != 0 {
			t.Errorf("at %d×: the first heading is at %d", scale, y)
		}
		if y := box("0.0").Min.Y; y < 36 || y >= 66 {
			t.Errorf("at %d×: the first row is at %d, want it from 36 to 66", scale, y)
		}
		if y := box("head 1").Min.Y; y != 126 {
			t.Errorf("at %d×: the second heading is at %d, want 126", scale, y)
		}
		for flat, want := range []int{0, 36, 66, 96, 126, 162, 192} {
			if got := l.RowTop(flat); got != want*scale {
				t.Errorf("at %d×: RowTop(%d) = %d, want %d", scale, flat, got, want*scale)
			}
		}
		for _, c := range [][3]int{{0, 0, 0}, {35, 0, 35}, {36, 1, 0}, {125, 3, 29}, {126, 4, 0}, {161, 4, 35}, {162, 5, 0}} {
			if flat, into := l.RowAt(c[0] * scale); flat != c[1] || into != c[2]*scale {
				t.Errorf("at %d×: RowAt(%d) = %d, %d, want %d, %d", scale, c[0]*scale, flat, into, c[1], c[2]*scale)
			}
		}
		if first, end := l.InView(); first != 0 || end != 5 {
			t.Errorf("at %d×: rows %d to %d are in view, want 0 to 5", scale, first, end)
		}
		// A click at 100 is on 0.2 (96 to 126), flat 3.
		w.Click(50*s, 100*s)
		w.Frame()
		if !slices.Equal(clicked, []int{3}) {
			t.Errorf("at %d×: a click at 100 clicked %v, want row 3", scale, clicked)
		}
		// Scrolled by 100: the second heading is at 26 and pushes the first, 36 high, up by 10.
		w.Scroll(50*s, 100*s, 0, 100*s/wheelPx(1, s))
		if y0, y1 := box("head 0").Min.Y, box("head 1").Min.Y; y1 != 26 || y0 > 0 {
			t.Errorf("at %d×: scrolled by 100 the headings are at %d and %d, want the second at 26", scale, y0, y1)
		}
		if sec, at := l.Stuck(); sec != 0 || at.Dy() != 26*scale {
			t.Errorf("at %d×: the heading that stays is %d in %v, want the first with 26 of it in view", scale, sec, at)
		}
		// The whole list: three headings and 23 rows.
		if _, on := l.CanScroll(); !on {
			t.Errorf("at %d×: the list can't scroll on", scale)
		}
		l.ScrollTo(25) // the last row
		w.Frame()
		w.Frame()
		if r := box("2.9"); r.Max.Y > 150 || r.Min.Y < 150-30-2 {
			t.Errorf("at %d×: the last row is at %v after ScrollTo, want it at the list's end", scale, r)
		}
		if got, want := l.Offset(), (3*36+23*30-150)*scale; got != want {
			t.Errorf("at %d×: scrolled to the end the offset is %d, want %d", scale, got, want)
		}
	}
}
