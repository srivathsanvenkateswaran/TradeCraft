package kit

import (
	"fmt"
	"image"
	"math"
	"testing"
	"time"

	"gioui.org/io/key"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/unit"

	"tradecraft/internal/desktop/kit/kittest"
	"tradecraft/internal/desktop/theme"
)

// dialogWindow is a window with a host. Its content is laid out before the host, without events while a
// dialog is open, as a window of the app does.
func dialogWindow(t *testing.T, size image.Point, scale float32, content func(gtx layout.Context, th *Theme)) (*kittest.Window, *Host, *Theme) {
	h := &Host{}
	th := NewTheme(theme.Dark, shaper)
	th.Host = h
	w := kittest.New(t, size, scale, func(gtx layout.Context) {
		if content != nil {
			cgtx := gtx
			cgtx.Constraints.Min = image.Point{}
			if h.Modal() {
				cgtx = cgtx.Disabled()
			}
			content(cgtx, th)
		}
		h.Layout(gtx, th)
	})
	return w, h, th
}

// rows is a dialog's body of n lines of text, "Row 0" and so on, each high device pixels below the last.
func rows(th *Theme, n, high int) layout.Widget {
	names := make([]string, n)
	for i := range names {
		names[i] = fmt.Sprintf("Row %d", i)
	}
	return func(gtx layout.Context) layout.Dimensions {
		for i, name := range names {
			at := op.Offset(image.Pt(0, i*high)).Push(gtx.Ops)
			th.Label(gtx, name, Body, th.Text)
			at.Pop()
		}
		return layout.Dimensions{Size: image.Pt(gtx.Constraints.Max.X, n*high)}
	}
}

func TestDialogLayout(t *testing.T) {
	for _, scale := range []int{1, 2} {
		w, h, th := dialogWindow(t, image.Pt(1280, 800).Mul(scale), float32(scale), nil)
		var got layout.Constraints
		cancel, ok := &Button{Label: "Cancel"}, &Button{Kind: Primary, Label: "Ok"}
		d := &Dialog{
			Title: "Symbol search",
			Body: func(gtx layout.Context) layout.Dimensions {
				got = gtx.Constraints
				th.Label(gtx, "Body", Body, th.Text)
				return layout.Dimensions{Size: image.Pt(gtx.Constraints.Max.X, 100*scale)}
			},
			Foot: []*Button{cancel, ok},
			Left: func(gtx layout.Context) layout.Dimensions { return th.Label(gtx, "A hint", Small, th.Muted) },
		}
		d.Open(h, nil)
		w.Frame()
		if !d.IsOpen(h) || !h.Modal() {
			t.Fatalf("at %d×: open %v, modal %v", scale, d.IsOpen(h), h.Modal())
		}
		px := func(x, y int) image.Point { return image.Pt(x, y).Mul(scale) }
		card := d.popup.Rect()
		// 20 above the title's line of 28 and 20 under it, the body of 100, 20 over the foot's row of 34 and
		// 16 under it.
		// It is in the middle of the window.
		if want := (image.Rectangle{Min: px(450, 281), Max: px(830, 281+238)}); card != want {
			t.Errorf("at %d×: the card is at %v, want %v", scale, card, want)
		}
		find := func(text string) image.Rectangle {
			r, found := w.Find(text)
			if !found {
				t.Fatalf("at %d×: no text %q", scale, text)
			}
			return r
		}
		button := func(name string) image.Rectangle {
			r, found := w.FindButton(name)
			if !found {
				t.Fatalf("at %d×: no button %q", scale, name)
			}
			return r
		}
		gtx := testContext(image.Pt(1<<20, 1<<20), float32(scale))
		title := find("Symbol search")
		// 20 sp semi-bold on a line of 28, 20 dp from the card's top, as TradingView's.
		if title.Min != card.Min.Add(px(20, 20)) || title.Size() != th.Measure(gtx, "Symbol search", heading) || title.Dy() != 28*scale {
			t.Errorf("at %d×: the title is at %v in a card at %v", scale, title, card.Min)
		}
		// The close button is 34 dp square and 17 dp from the card's top and right, as TradingView's.
		cross := button("Close")
		if cross.Size() != px(34, 34) || cross.Max.X != card.Max.X-17*scale || cross.Min.Y != card.Min.Y+17*scale {
			t.Errorf("at %d×: the close button is at %v in a card at %v", scale, cross, card)
		}
		if want := 340 * scale; got.Min.X != want || got.Max.X != want || got.Min.Y != 0 || got.Max.Y < 1<<20 {
			t.Errorf("at %d×: the body gets %v, want %d wide and any height", scale, got, want)
		}
		if at := find("Body").Min; at != card.Min.Add(px(20, 68)) {
			t.Errorf("at %d×: the body is at %v in a card at %v", scale, at, card.Min)
		}
		okAt, cancelAt, hint := button("Ok"), button("Cancel"), find("A hint")
		if okAt.Max != card.Max.Sub(px(20, 16)) || okAt.Dy() != 34*scale {
			t.Errorf("at %d×: Ok is at %v in a card that ends at %v", scale, okAt, card.Max)
		}
		if cancelAt.Max.X != okAt.Min.X-12*scale || cancelAt.Min.Y != okAt.Min.Y {
			t.Errorf("at %d×: Cancel is at %v, Ok at %v", scale, cancelAt, okAt)
		}
		if off := hint.Min.Y + hint.Max.Y - (okAt.Min.Y + okAt.Max.Y); hint.Min.X != card.Min.X+20*scale || off < -1 || off > 1 {
			t.Errorf("at %d×: the hint is at %v, Ok at %v", scale, hint, okAt)
		}

		d.Wide = true
		w.Frame()
		if card := d.popup.Rect(); card.Dx() != 840*scale || card.Min.X != 220*scale {
			t.Errorf("at %d×: the wide card is at %v", scale, card)
		}
		d.Width = 302 // Width counts before Wide
		w.Frame()
		if card := d.popup.Rect(); card.Dx() != 302*scale {
			t.Errorf("at %d×: a card of 302 is at %v", scale, card)
		}
		d.Wide, d.Width, d.Foot, d.Left = false, 0, nil, nil
		w.Frame()
		if card := d.popup.Rect(); card.Size() != px(380, 238-50) {
			t.Errorf("at %d×: without a foot the card is %v", scale, card.Size())
		}
		if _, found := w.FindButton("Ok"); found {
			t.Errorf("at %d×: a foot's button is there without a foot", scale)
		}

		// A title that has no room is cut off before the close button.
		d.Title = "A very long title that says in many words what this dialog is for, and then says it once more for good measure"
		w.Frame()
		if title := find(d.Title); title.Max.X > button("Close").Min.X-12*scale || title.Dx() < 250*scale {
			t.Errorf("at %d×: a long title is at %v, the close button at %v", scale, title, button("Close"))
		}
	}
}

func TestDialogCloses(t *testing.T) {
	w, h, th := dialogWindow(t, image.Pt(1280, 800), 1, nil)
	inside := &Button{Label: "Inside"}
	d := &Dialog{Title: "New list", Body: func(gtx layout.Context) layout.Dimensions { return inside.Layout(gtx, th) }, Foot: []*Button{{Label: "Ok"}}}
	var gtx layout.Context // Closed reads no events
	open := func() {
		t.Helper()
		d.Open(h, nil)
		w.Frame()
		if !d.IsOpen(h) || d.Closed(gtx) {
			t.Fatalf("after Open: open %v", d.IsOpen(h))
		}
	}
	closedOnce := func(by string) {
		t.Helper()
		if d.IsOpen(h) {
			t.Fatalf("%s leaves the dialog open", by)
		}
		if !d.Closed(gtx) {
			t.Errorf("%s: Closed is false", by)
		}
		if d.Closed(gtx) {
			t.Errorf("%s: Closed is true twice", by)
		}
		asleep(t, w, "after "+by)
		if _, found := w.Find("New list"); found {
			t.Errorf("after %s the dialog is still drawn", by)
		}
	}

	open()
	w.Press(key.NameEscape, 0)
	closedOnce("Esc")

	open()
	cross, _ := w.FindButton("Close")
	w.Click(float32(cross.Min.X+17), float32(cross.Min.Y+17))
	closedOnce("the close button")

	open()
	w.Click(40, 400)
	closedOnce("a press on the scrim")

	// Presses in the card leave it open: on the head, on the body beside its button, on the button, on the
	// foot.
	open()
	card := d.popup.Rect()
	for _, at := range []image.Point{{200, 30}, {300, 80}, {30, 75}, {100, card.Dy() - 30}} {
		w.Click(float32(card.Min.X+at.X), float32(card.Min.Y+at.Y))
		if !d.IsOpen(h) || d.Closed(gtx) {
			t.Fatalf("a press at %v in the card: open %v", at, d.IsOpen(h))
		}
	}
	if !inside.Clicked(gtx) {
		t.Error("the button in the body wasn't clicked")
	}

	// What the caller closes isn't reported back to it.
	d.Close(h)
	w.Frame()
	if d.IsOpen(h) || d.Closed(gtx) {
		t.Errorf("after Close: open %v, or Closed is true", d.IsOpen(h))
	}

	// Closed is about the dialog that is open now, not about the last time.
	open()
	w.Press(key.NameEscape, 0)
	d.Open(h, nil)
	w.Frame()
	if d.Closed(gtx) {
		t.Error("a dialog that was opened again says it was closed")
	}
	d.Close(h)

	// Esc in a text field of the dialog is the field's.
	var fs FocusSet
	field := &TextField{}
	escaped := 0
	d.Body = func(gtx layout.Context) layout.Dimensions {
		if field.Escaped(gtx) {
			escaped++
		}
		return field.Layout(gtx, th, &fs)
	}
	open()
	w.Click(float32(card.Min.X+100), float32(card.Min.Y+75))
	w.Type("btc")
	w.Press(key.NameEscape, 0)
	if !d.IsOpen(h) || escaped != 1 || field.Text() != "btc" {
		t.Errorf("Esc in a field: open %v, the field got %d, text %q", d.IsOpen(h), escaped, field.Text())
	}
}

func TestDialogBlocksTheWindow(t *testing.T) {
	// One button is under the scrim and one under the card.
	scrim, covered := &Button{Label: "Scrim"}, &Button{Label: "Covered"}
	clicks := 0
	w, h, _ := dialogWindow(t, image.Pt(1280, 800), 1, func(gtx layout.Context, th *Theme) {
		for scrim.Clicked(gtx) || covered.Clicked(gtx) {
			clicks++
		}
		at := op.Offset(image.Pt(20, 10)).Push(gtx.Ops)
		scrim.Layout(gtx, th)
		at.Pop()
		at = op.Offset(image.Pt(600, 300)).Push(gtx.Ops)
		covered.Layout(gtx, th)
		at.Pop()
	})
	d := &Dialog{Title: "Delete list", Body: (&box{size: image.Pt(1<<20, 200)}).layout}
	w.Move(30, 20)
	if !scrim.Hovered() || h.Modal() {
		t.Fatalf("without a dialog: hovered %v, modal %v", scrim.Hovered(), h.Modal())
	}
	d.Open(h, nil)
	w.Frame()
	if !h.Modal() {
		t.Error("with a dialog open the host isn't modal")
	}
	if scrim.Hovered() {
		t.Error("a button behind the scrim is hovered")
	}
	w.Move(610, 310)
	w.Click(610, 310)
	if covered.Hovered() || clicks != 0 || !d.IsOpen(h) {
		t.Errorf("a click on the card over a button: hovered %v, %d clicks, open %v", covered.Hovered(), clicks, d.IsOpen(h))
	}
	// A press on the scrim closes the dialog and is nothing else.
	w.Click(30, 20)
	if clicks != 0 || d.IsOpen(h) {
		t.Errorf("a click on the scrim over a button: %d clicks, open %v", clicks, d.IsOpen(h))
	}
	if !scrim.Hovered() {
		t.Error("after the dialog the button under the pointer isn't hovered")
	}
	w.Click(30, 20)
	if clicks != 1 || h.Modal() {
		t.Errorf("a click after the dialog: %d clicks, modal %v", clicks, h.Modal())
	}
}

// Tab goes through the close button, the body's fields and the foot's buttons, and round again.
func TestTabStaysInADialog(t *testing.T) {
	var fs FocusSet
	under := &Button{Label: "Under"}
	w, h, th := dialogWindow(t, image.Pt(1280, 800), 1, func(gtx layout.Context, th *Theme) { under.Layout(gtx, th) })
	field := &TextField{}
	cancel, ok := &Button{Label: "Cancel"}, &Button{Kind: Primary, Label: "Ok"}
	d := &Dialog{
		Title: "New list", Foot: []*Button{cancel, ok},
		Body: func(gtx layout.Context) layout.Dimensions { return field.Layout(gtx, th, &fs) },
	}
	d.Open(h, nil)
	w.Frame()
	var got string
	for range 9 {
		w.Press(key.NameTab, 0)
		switch {
		case under.focused:
			got += "u"
		case d.close.focused:
			got += "x"
		case field.focused:
			got += "f"
		case cancel.focused:
			got += "c"
		case ok.focused:
			got += "o"
		default:
			got += "?"
		}
	}
	if want := "xfcoxfcox"; got != want {
		t.Errorf("Tab in a dialog goes to %s, want %s", got, want)
	}
}

func TestDialogFitsASmallWindow(t *testing.T) {
	w, h, th := dialogWindow(t, image.Pt(1280, 800), 1, nil)
	ok := &Button{Kind: Primary, Label: "Ok"}
	d := &Dialog{Title: "Settings", Body: rows(th, 20, 20), Foot: []*Button{ok}}
	d.Open(h, nil)
	w.Frame()
	// 78% of 800 is 624: all of the body's 400 is in view.
	card := d.popup.Rect()
	if card.Dy() != 68+400+70 || d.most != 0 {
		t.Fatalf("in 1280 × 800 the card is %v and scrolls by %d", card, d.most)
	}
	// The window shrinks while the dialog is open.
	w.Resize(image.Pt(400, 300))
	card = d.popup.Rect()
	if want := image.Rect(12, 33, 388, 267); card != want {
		t.Fatalf("in 400 × 300 the card is at %v, want %v: 94%% wide and 78%% high", card, want)
	}
	view := image.Rect(card.Min.X, card.Min.Y+68, card.Max.X, card.Max.Y-70)
	row := func(i int) image.Rectangle {
		r, _ := w.Find(fmt.Sprintf("Row %d", i))
		return r
	}
	foot := func(when string) {
		t.Helper()
		r, found := w.FindButton("Ok")
		if !found || r.Max != card.Max.Sub(image.Pt(20, 16)) {
			t.Errorf("%s the foot's button is at %v in a card at %v", when, r, card)
		}
	}
	foot("in a small window")
	if got := row(0).Min; got != view.Min.Add(image.Pt(20, 0)) {
		t.Errorf("the first row is at %v in a body at %v", got, view.Min)
	}
	x, y := float32(view.Min.X+60), float32(view.Min.Y+40)
	w.Move(x, y)
	w.Scroll(x, y, 0, 45)
	if got := row(0).Min.Y; got != view.Min.Y-45 || d.off != 45 {
		t.Errorf("after the wheel by 45: the first row is at %d in a body from %d, scrolled by %d", got, view.Min.Y, d.off)
	}
	most := 400 - view.Dy()
	w.Scroll(x, y, 0, 5000)
	if got := row(19).Max.Y; d.off != most || got > view.Max.Y || got < view.Max.Y-20 {
		t.Errorf("after the wheel to the end: scrolled by %d of %d, the last row ends at %d in a body to %d", d.off, most, got, view.Max.Y)
	}
	foot("scrolled to the end")
	// The thumb is dragged back to the top.
	bar := float32(view.Max.X - 4)
	w.Drag(bar, float32(view.Max.Y-6), bar, float32(view.Min.Y-50), 4)
	if d.off != 0 {
		t.Errorf("after dragging the thumb to the top: scrolled by %d", d.off)
	}
	// With room for everything again nothing is scrolled.
	w.Scroll(x, y, 0, 60)
	w.Resize(image.Pt(1280, 800))
	if got := row(0).Min; d.off != 0 || got != d.popup.Rect().Min.Add(image.Pt(20, 68)) {
		t.Errorf("back in a large window: scrolled by %d, the first row at %v", d.off, got)
	}

	// A window that hasn't room for the head and the foot: the card stays inside it.
	for _, size := range []image.Point{{400, 300}, {300, 140}, {200, 100}, {60, 40}} {
		w.Resize(size)
		card := d.popup.Rect()
		// The card is never higher than 78% of the window. What of it has no room is cut off there: the
		// pixels are checked in TestDialogIsCutToItsCard.
		if most := int(math.Round(0.78 * float64(size.Y))); !card.In(image.Rectangle{Max: size}) || card.Empty() || card.Dy() > most {
			t.Errorf("in a window of %v the card is at %v, want at most %d high", size, card, most)
		}
	}
	asleep(t, w, "with a dialog open")

	// A dialog is at the top again when it is opened again.
	w.Resize(image.Pt(400, 300))
	w.Scroll(x, y, 0, 60)
	d.Close(h)
	d.Open(h, nil)
	w.Frame()
	if d.off != 0 {
		t.Errorf("opened again, the body is scrolled by %d", d.off)
	}
}

// A card of a set height, by Height or by Fit, keeps its foot at its bottom when the body is shorter than
// the room: the body's part is as high as the rest of the card.
func TestDialogOfASetHeightKeepsItsFootDown(t *testing.T) {
	for _, c := range []struct {
		name   string
		height unit.Dp
		fit    func(layout.Context, image.Point) image.Point
	}{
		{"Height", 500, nil},
		{"Fit", 0, func(gtx layout.Context, window image.Point) image.Point { return image.Pt(gtx.Dp(380), gtx.Dp(500)) }},
	} {
		w, h, th := dialogWindow(t, image.Pt(1280, 800), 1, nil)
		ok := &Button{Kind: Primary, Label: "Ok"}
		d := &Dialog{Title: "Settings", Body: rows(th, 2, 20), Foot: []*Button{ok}, Height: c.height, Fit: c.fit}
		d.Open(h, nil)
		w.Frame()
		card := d.popup.Rect()
		if card.Dy() != 500 {
			t.Fatalf("%s: the card is %v, want 500 high", c.name, card)
		}
		if r, found := w.FindButton("Ok"); !found || r.Max != card.Max.Sub(image.Pt(20, 16)) {
			t.Errorf("%s: the foot's button is at %v in a card at %v, want it 16 above the bottom", c.name, r, card)
		}
		if r, _ := w.Find("Row 0"); r.Min != card.Min.Add(image.Pt(20, 68)) {
			t.Errorf("%s: the body's first row is at %v in a card at %v", c.name, r, card)
		}
	}
}

// Tab to a field that is out of view scrolls the body to it.
func TestDialogScrollsToTheFocus(t *testing.T) {
	var fs FocusSet
	w, h, th := dialogWindow(t, image.Pt(400, 300), 1, nil)
	first, last := &TextField{}, &TextField{}
	d := &Dialog{Title: "Settings", Foot: []*Button{{Label: "Ok"}}, Body: func(gtx layout.Context) layout.Dimensions {
		first.Layout(gtx, th, &fs)
		at := op.Offset(image.Pt(0, 500)).Push(gtx.Ops)
		last.Layout(gtx, th, &fs)
		at.Pop()
		return layout.Dimensions{Size: image.Pt(gtx.Constraints.Max.X, 528)}
	}}
	d.Open(h, nil)
	w.Frame()
	w.Press(key.NameTab, 0) // the close button
	w.Press(key.NameTab, 0)
	w.Press(key.NameTab, 0)
	card := d.popup.Rect()
	view := card.Dy() - 68 - 70
	if !last.focused {
		t.Fatal("the third Tab isn't at the second field")
	}
	// The field is from 500 to 528 in the body.
	if d.off < 528-view || d.off > 500 {
		t.Errorf("with the focus in the last field the body is scrolled by %d, its view is %d high", d.off, view)
	}
}

// A body that scrolls itself gets the room there is, and the dialog doesn't scroll it.
func TestDialogBodyThatFitsItself(t *testing.T) {
	w, h, _ := dialogWindow(t, image.Pt(400, 300), 1, nil)
	body := &box{size: image.Pt(1<<20, 1<<20)}
	d := &Dialog{Title: "Symbol search", Body: body.layout, Fitted: true}
	d.Open(h, nil)
	w.Frame()
	// All of the card's width, and 234 less the head and the 20 under the body.
	if want := (layout.Constraints{Min: image.Pt(376, 0), Max: image.Pt(376, 234-68-20)}); body.got != want {
		t.Errorf("the body gets %v, want %v", body.got, want)
	}
	if card := d.popup.Rect(); card.Dy() != 234 || d.most != 0 {
		t.Errorf("the card is %d high and scrolls by %d", card.Dy(), d.most)
	}
	body.size.Y = 50
	w.Frame()
	if card := d.popup.Rect(); card.Dy() != 68+50+20 {
		t.Errorf("with a body of 50 the card is %d high", card.Dy())
	}
}

func TestDialogAtRest(t *testing.T) {
	var fs FocusSet
	w, h, th := dialogWindow(t, image.Pt(400, 300), 2, nil)
	tabs := &Tabs{Labels: []string{"Inputs", "Style"}}
	fields := []*TextField{{}, {}, {}}
	cells := make([]layout.Widget, len(fields))
	for i, f := range fields {
		control := func(gtx layout.Context) layout.Dimensions { return f.Layout(gtx, th, &fs) }
		cells[i] = func(gtx layout.Context) layout.Dimensions { return Field(gtx, th, "Length", control) }
	}
	d := &Dialog{
		Title: "Relative Strength Index", Foot: []*Button{{Label: "Cancel"}, {Kind: Primary, Label: "Ok"}},
		Left: func(gtx layout.Context) layout.Dimensions { return th.Label(gtx, "Defaults", Small, th.Muted) },
		Body: func(gtx layout.Context) layout.Dimensions {
			size := tabs.Layout(gtx, th).Size
			defer op.Offset(image.Pt(0, size.Y+400)).Push(gtx.Ops).Pop()
			size.Y += 400 + Grid(gtx, cells...).Size.Y
			return layout.Dimensions{Size: size}
		},
	}
	d.Open(h, nil)
	w.Frame()
	asleep(t, w, "with a dialog open")
	frames := w.Frames()
	w.Advance(time.Minute)
	if w.Frames() != frames {
		t.Errorf("%d frames in a minute with a dialog open", w.Frames()-frames)
	}
	for range 3 {
		w.Frame()
	}
	// Measured: 14. 2 more are the margin.
	if n := testing.AllocsPerRun(20, w.Frame); n > 16 {
		t.Errorf("%v allocations for a frame with a dialog open", n)
	}
}

func TestTabs(t *testing.T) {
	for _, scale := range []int{1, 2} {
		tabs := &Tabs{Labels: []string{"Inputs", "Style", "Visibility"}}
		changes := 0
		var th *Theme
		w := kittest.New(t, image.Pt(400, 100).Mul(scale), float32(scale), func(gtx layout.Context) {
			if th == nil {
				th = NewTheme(theme.Dark, shaper)
			}
			for tabs.Changed(gtx) {
				changes++
			}
			gtx.Constraints.Min = image.Point{}
			if got, want := tabs.Layout(gtx, th).Size, image.Pt(400, 36).Mul(scale); got != want {
				t.Errorf("at %d×: the bar is %v, want %v", scale, got, want)
			}
		})
		at := func(name string) image.Rectangle {
			r, found := w.FindButton(name)
			if !found {
				t.Fatalf("at %d×: no tab %q", scale, name)
			}
			return r
		}
		first, second := at("Inputs"), at("Style")
		// Each is as wide as its label, 24 dp apart.
		gtx := testContext(image.Pt(1<<20, 1<<20), float32(scale))
		if first.Min != (image.Point{}) || first.Size() != image.Pt(th.Measure(gtx, "Inputs", lead).X, 36*scale) || second.Min.X != first.Max.X+24*scale {
			t.Errorf("at %d×: the tabs are at %v and %v", scale, first, second)
		}
		look := func(i int) colours { return tabs.buttons[i].colours(th) }
		if c := look(0); c.fill.A != 0 || c.content != th.Text || !tabs.buttons[0].On {
			t.Errorf("at %d×: the selected tab is drawn with %v", scale, c)
		}
		if c := look(1); c.fill.A != 0 || c.content != th.Text { // TradingView's tabs differ by the line only
			t.Errorf("at %d×: another tab is drawn with %v", scale, c)
		}
		w.Click(float32(second.Min.X+5), float32(second.Min.Y+5))
		if changes != 1 || tabs.Selected != 1 {
			t.Fatalf("at %d×: after a click on the second tab: %d changes, tab %d", scale, changes, tabs.Selected)
		}
		w.Move(float32(second.Min.X+5), float32(100*scale-2))
		if c := look(1); c.content != th.Text || !tabs.buttons[1].On {
			t.Errorf("at %d×: the clicked tab is drawn with %v", scale, c)
		}
		if c := look(0); c.content != th.Text || tabs.buttons[0].On {
			t.Errorf("at %d×: the tab that was selected before is drawn with %v", scale, c)
		}
		// A click on the selected tab changes nothing.
		w.Click(float32(second.Min.X+5), float32(second.Min.Y+5))
		if changes != 1 {
			t.Errorf("at %d×: a click on the selected tab is a change", scale)
		}
		// The keys: Tab to the third and Enter.
		w.Press(key.NameTab, 0)
		w.Press(key.NameTab, 0)
		w.Press(key.NameTab, 0)
		w.Press(key.NameReturn, 0)
		if changes != 2 || tabs.Selected != 2 {
			t.Errorf("at %d×: after Tab three times and Enter: %d changes, tab %d", scale, changes, tabs.Selected)
		}
		asleep(t, w, "with tabs")

		// Other labels: the buttons follow.
		tabs.Labels, tabs.Selected = []string{"Alerts", "Log"}, 0
		w.Frame()
		if _, found := w.FindButton("Visibility"); found {
			t.Errorf("at %d×: a tab that is gone is drawn", scale)
		}
		log := at("Log")
		w.Click(float32(log.Min.X+5), float32(log.Min.Y+5))
		if changes != 3 || tabs.Selected != 1 {
			t.Errorf("at %d×: with other labels: %d changes, tab %d", scale, changes, tabs.Selected)
		}
	}
}

// Tabs in a dialog work when the caller asks Changed with the window's context, which has no events
// while a dialog is open.
func TestTabsInADialog(t *testing.T) {
	tabs := &Tabs{Labels: []string{"Inputs", "Style"}}
	changes := 0
	w, h, th := dialogWindow(t, image.Pt(1280, 800), 1, func(gtx layout.Context, th *Theme) {
		for tabs.Changed(gtx) {
			changes++
		}
	})
	d := &Dialog{Title: "Settings", Body: func(gtx layout.Context) layout.Dimensions { return tabs.Layout(gtx, th) }}
	d.Open(h, nil)
	w.Frame()
	style, _ := w.FindButton("Style")
	w.Click(float32(style.Min.X+5), float32(style.Min.Y+5))
	if changes != 1 || tabs.Selected != 1 {
		t.Errorf("after a click on the second tab: %d changes, tab %d", changes, tabs.Selected)
	}
	if !tabs.buttons[1].Hovered() {
		t.Error("the tab under the pointer isn't hovered")
	}
}

func TestField(t *testing.T) {
	th := NewTheme(theme.Dark, shaper)
	for _, scale := range []int{1, 2} {
		control := &box{size: image.Pt(1<<20, 28*scale)}
		line := []int{15, 31}[scale-1]
		w := kittest.New(t, image.Pt(300, 100).Mul(scale), float32(scale), func(gtx layout.Context) {
			gtx.Constraints = layout.Exact(image.Pt(200*scale, 0))
			gtx.Constraints.Max.Y = 100 * scale
			// The label is 11 sp on a line of 15.4 dp, 3 dp over the control.
			if got, want := Field(gtx, th, "Length", control.layout).Size, image.Pt(200*scale, line+3*scale+28*scale); got != want {
				t.Errorf("at %d×: the field is %v, want %v", scale, got, want)
			}
		})
		gtx := testContext(image.Pt(1<<20, 1<<20), float32(scale))
		if r, _ := w.Find("Length"); r.Min != (image.Point{}) || r.Size() != th.Measure(gtx, "Length", Tiny) {
			t.Errorf("at %d×: the label is at %v", scale, r)
		}
		if want := (layout.Constraints{Min: image.Pt(200*scale, 0), Max: image.Pt(200*scale, 100*scale-line-3*scale)}); control.got != want {
			t.Errorf("at %d×: the control gets %v, want %v", scale, control.got, want)
		}
	}
}

func TestGridIsTwoColumns(t *testing.T) {
	th := NewTheme(theme.Dark, shaper)
	for _, scale := range []int{1, 2} {
		heights := []int{46, 46, 60, 46, 46}
		var got [5]layout.Constraints
		cells := make([]layout.Widget, len(heights))
		for i, height := range heights {
			cells[i] = func(gtx layout.Context) layout.Dimensions {
				got[i] = gtx.Constraints
				th.Label(gtx, fmt.Sprintf("Cell %d", i), Body, th.Text)
				return layout.Dimensions{Size: image.Pt(gtx.Constraints.Max.X, height*scale)}
			}
		}
		var size image.Point
		w := kittest.New(t, image.Pt(600, 400).Mul(scale), float32(scale), func(gtx layout.Context) {
			gtx.Constraints = layout.Constraints{Max: image.Pt(530*scale, 400*scale)}
			size = Grid(gtx, cells...).Size
		})
		// Two columns of 260 with 10 between them. A row is as high as the higher of its two, and the
		// rows are 10 apart.
		if want := image.Pt(530, 46+10+60+10+46).Mul(scale); size != want {
			t.Errorf("at %d×: the grid is %v, want %v", scale, size, want)
		}
		for i, want := range []image.Point{{0, 0}, {270, 0}, {0, 56}, {270, 56}, {0, 126}} {
			r, _ := w.Find(fmt.Sprintf("Cell %d", i))
			if r.Min != want.Mul(scale) {
				t.Errorf("at %d×: cell %d is at %v, want %v", scale, i, r.Min, want.Mul(scale))
			}
			if got[i].Min.X != 260*scale || got[i].Max.X != 260*scale || got[i].Min.Y != 0 {
				t.Errorf("at %d×: cell %d gets %v, want 260 dp wide", scale, i, got[i])
			}
		}
		if d := Grid(testContext(image.Pt(500, 500), 1)); d.Size != (image.Point{}) {
			t.Errorf("a grid of nothing is %v", d.Size)
		}
	}
}

// The foot's buttons are read with the window's context, before the content is laid out without events.
func TestDialogFootButtons(t *testing.T) {
	h := &Host{}
	th := NewTheme(theme.Dark, shaper)
	th.Host = h
	cancel, ok := &Button{Label: "Cancel"}, &Button{Kind: Primary, Label: "Ok"}
	d := &Dialog{Title: "New list", Body: (&box{size: image.Pt(1<<20, 40)}).layout, Foot: []*Button{cancel, ok}}
	oks, closed := 0, 0
	w := kittest.New(t, image.Pt(800, 600), 1, func(gtx layout.Context) {
		for ok.Clicked(gtx) {
			oks++
			d.Close(h)
		}
		for cancel.Clicked(gtx) {
			d.Close(h)
		}
		if d.Closed(gtx) {
			closed++
		}
		h.Layout(gtx, th)
	})
	d.Open(h, nil)
	w.Frame()
	at, _ := w.FindButton("Ok")
	w.Move(float32(at.Min.X+5), float32(at.Min.Y+5))
	if !ok.Hovered() {
		t.Error("the foot's button under the pointer isn't hovered")
	}
	w.Click(float32(at.Min.X+5), float32(at.Min.Y+5))
	if oks != 1 || d.IsOpen(h) || closed != 0 {
		t.Errorf("after a click on Ok: %d clicks, open %v, Closed %d times", oks, d.IsOpen(h), closed)
	}
	if _, found := w.FindButton("Ok"); found {
		t.Error("the dialog is drawn after Ok closed it")
	}
	asleep(t, w, "after Ok")
}

// A dialog that is opened for a menu's pick keeps the focus that its field asks for, also when the menu
// was opened with the keyboard and its button is due to get the focus back. The button gets it when the
// dialog closes.
func TestDialogFromAMenuKeepsItsFocus(t *testing.T) {
	var fs FocusSet
	m := &Menu{Items: []MenuItem{{Label: "Rename…"}, {Label: "Delete"}}}
	field := &TextField{}
	var d *Dialog
	mw := newMenuWindow(t, 1, m)
	th := mw.th
	d = &Dialog{Title: "Rename list", Body: func(gtx layout.Context) layout.Dimensions { return field.Layout(gtx, th, &fs) }}
	mw.each = func(gtx layout.Context) {
		if _, ok := m.Picked(gtx); ok {
			d.Open(mw.h, nil)
			field.Focus(gtx)
		}
	}
	typed := func(how string) {
		t.Helper()
		if !d.IsOpen(mw.h) {
			t.Fatalf("%s: the dialog isn't open", how)
		}
		field.SetText("")
		mw.Type("abc")
		if field.Text() != "abc" || mw.button.focused {
			t.Errorf("%s: the field has %q, the button has the focus %v", how, field.Text(), mw.button.focused)
		}
	}

	mw.Press(key.NameTab, 0)
	mw.Press(key.NameReturn, 0)
	mw.Press(key.NameDownArrow, 0)
	mw.Press(key.NameReturn, 0)
	typed("a pick with the keyboard")
	d.Close(mw.h)
	mw.Frame()
	if !mw.button.focused {
		t.Error("after the dialog, the button that opened the menu with the keyboard hasn't the focus")
	}
	asleep(t, mw.Window, "after the dialog")

	// A pick with the pointer in a menu that the keyboard opened.
	mw.Press(key.NameReturn, 0)
	if !m.IsOpen(mw.h) {
		t.Fatal("Enter on the button doesn't open the menu")
	}
	mw.click(t, "Rename…")
	typed("a pick with the pointer")
	d.Close(mw.h)
	mw.Frame()
	if mw.button.focused {
		t.Error("after a pick with the pointer the button has the focus")
	}

	// A click on its own button closes a menu that the keyboard opened, and is no focus for the button.
	mw.Press(key.NameTab, 0)
	if !mw.button.focused {
		t.Fatal("Tab doesn't reach the button")
	}
	mw.Press(key.NameReturn, 0)
	mw.open()
	mw.Frame()
	if m.IsOpen(mw.h) || mw.button.focused {
		t.Errorf("after a click on the button of an open menu: open %v, the button has the focus %v", m.IsOpen(mw.h), mw.button.focused)
	}
}

// A caller may read a dialog's buttons with the content's context, which has no events while the dialog is
// open: the buttons keep their hover, and clicks with the pointer and with the keys reach the caller.
func TestDialogButtonsReadWithoutEvents(t *testing.T) {
	cancel, ok := &Button{Label: "Cancel"}, &Button{Kind: Primary, Label: "Ok"}
	oks, cancels := 0, 0
	w, h, _ := dialogWindow(t, image.Pt(800, 600), 1, func(gtx layout.Context, th *Theme) {
		for ok.Clicked(gtx) {
			oks++
		}
		for cancel.Clicked(gtx) {
			cancels++
		}
	})
	d := &Dialog{Title: "New list", Body: (&box{size: image.Pt(1<<20, 40)}).layout, Foot: []*Button{cancel, ok}}
	d.Open(h, nil)
	w.Frame()
	at, _ := w.FindButton("Ok")
	w.Move(float32(at.Min.X+5), float32(at.Min.Y+5))
	w.Frame()
	if !ok.Hovered() {
		t.Error("the button under the pointer isn't hovered after another frame")
	}
	w.Click(float32(at.Min.X+5), float32(at.Min.Y+5))
	if oks != 1 {
		t.Errorf("after a click on Ok: %d clicks", oks)
	}
	// Tab to the close button, Cancel, Ok; Enter.
	for range 3 {
		w.Press(key.NameTab, 0)
	}
	if !ok.focused {
		t.Fatal("the third Tab isn't at Ok")
	}
	w.Press(key.NameReturn, 0)
	if oks != 2 || cancels != 0 {
		t.Errorf("after Enter on Ok: %d clicks on it, %d on Cancel", oks, cancels)
	}
	asleep(t, w, "after the clicks")
}

// A dialog that a button opened with the keyboard gives the focus back to it when it closes.
func TestDialogGivesTheFocusBack(t *testing.T) {
	opener := &Button{Label: "Open"}
	var d *Dialog
	var h *Host
	w, h, _ := dialogWindow(t, image.Pt(800, 600), 1, func(gtx layout.Context, th *Theme) {
		for opener.Clicked(gtx) {
			d.Open(h, opener)
		}
		opener.Layout(gtx, th)
	})
	d = &Dialog{Title: "Settings", Body: (&box{size: image.Pt(1<<20, 40)}).layout}
	w.Press(key.NameTab, 0)
	w.Press(key.NameReturn, 0)
	if !d.IsOpen(h) || opener.focused {
		t.Fatalf("after Enter on the button: open %v, the button has the focus %v", d.IsOpen(h), opener.focused)
	}
	w.Press(key.NameEscape, 0)
	if d.IsOpen(h) || !opener.focused {
		t.Errorf("after Esc: open %v, the button has the focus %v", d.IsOpen(h), opener.focused)
	}
	// Opened with the pointer, the button doesn't get it.
	w.Click(10, 10)
	w.Press(key.NameEscape, 0)
	if d.IsOpen(h) || opener.focused {
		t.Errorf("after a click and Esc: open %v, the button has the focus %v", d.IsOpen(h), opener.focused)
	}
}

// Enter presses the dialog's default button, unless something in the dialog takes Enter itself.
func TestDialogDefaultButton(t *testing.T) {
	var fs FocusSet
	cancel, del := &Button{Label: "Cancel"}, &Button{Kind: Danger, Label: "Delete"}
	dels, cancels, submitted := 0, 0, 0
	w, h, th := dialogWindow(t, image.Pt(800, 600), 1, func(gtx layout.Context, th *Theme) {
		for del.Clicked(gtx) {
			dels++
		}
		for cancel.Clicked(gtx) {
			cancels++
		}
	})
	d := &Dialog{Title: "Delete list", Body: (&box{size: image.Pt(1<<20, 40)}).layout, Foot: []*Button{cancel, del}, Default: del}
	d.Open(h, nil)
	w.Frame()
	w.Press(key.NameReturn, 0)
	if dels != 1 || cancels != 0 {
		t.Errorf("after Enter in a dialog without a focus: %d clicks on the default button, %d on Cancel", dels, cancels)
	}
	w.Press(key.NameEnter, 0)
	if dels != 2 {
		t.Errorf("after the keypad's Enter: %d clicks", dels)
	}
	asleep(t, w, "after Enter")
	// Another button with the focus takes Enter.
	w.Press(key.NameTab, 0)
	w.Press(key.NameTab, 0)
	if !cancel.focused {
		t.Fatal("the second Tab isn't at Cancel")
	}
	w.Press(key.NameReturn, 0)
	if dels != 2 || cancels != 1 {
		t.Errorf("after Enter on Cancel: %d clicks on the default button, %d on Cancel", dels, cancels)
	}
	// A disabled default button isn't pressed.
	d.Close(h)
	del.Disabled = true
	d.Open(h, nil)
	w.Frame()
	w.Press(key.NameReturn, 0)
	if dels != 2 {
		t.Errorf("Enter clicked a disabled default button")
	}
	del.Disabled = false
	// A text field takes Enter.
	field := &TextField{}
	d.Body = func(gtx layout.Context) layout.Dimensions {
		if _, ok := field.Submitted(gtx); ok {
			submitted++
		}
		return field.Layout(gtx, th, &fs)
	}
	w.Frame()
	card := d.popup.Rect()
	w.Click(float32(card.Min.X+100), float32(card.Min.Y+75))
	w.Press(key.NameReturn, 0)
	if submitted != 1 || dels != 2 {
		t.Errorf("after Enter in a field: submitted %d times, %d clicks on the default button", submitted, dels)
	}
	// Under another dialog it isn't pressed.
	over := &Dialog{Title: "Sure?", Body: (&box{size: image.Pt(1<<20, 20)}).layout}
	over.Open(h, nil)
	w.Frame()
	w.Press(key.NameReturn, 0)
	if dels != 2 {
		t.Errorf("Enter reached the default button of a dialog under another one")
	}
}

// A body may close its own dialog while it is laid out, also when that is the only popup.
func TestDialogClosedFromItsBody(t *testing.T) {
	w, h, _ := dialogWindow(t, image.Pt(800, 600), 1, nil)
	closeIt := false
	var d *Dialog
	d = &Dialog{Title: "New list", Default: &Button{Label: "Ok"}, Body: func(gtx layout.Context) layout.Dimensions {
		if closeIt {
			d.Close(h)
		}
		return layout.Dimensions{Size: image.Pt(gtx.Constraints.Max.X, 40)}
	}}
	d.Open(h, nil)
	w.Frame()
	closeIt = true
	w.Frame()
	if d.IsOpen(h) || h.Any() {
		t.Errorf("after the body closed it: open %v", d.IsOpen(h))
	}
	if _, found := w.Find("New list"); found {
		t.Error("the dialog is drawn after its body closed it")
	}
}
