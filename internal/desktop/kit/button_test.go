package kit

import (
	"image"
	"image/color"
	"testing"

	"gioui.org/f32"
	"gioui.org/io/pointer"
	"gioui.org/layout"
	"gioui.org/op"

	"tradecraft/internal/desktop/icons"
	"tradecraft/internal/desktop/kit/kittest"
	"tradecraft/internal/desktop/theme"
)

// free is a context with room for any button.
func free(scale float32) layout.Context { return testContext(image.Pt(2000, 2000), scale) }

func TestButtonSizes(t *testing.T) {
	th := NewTheme(theme.Dark, shaper)
	gtx := free(1)
	text := func(s string, st TextStyle) int { return th.Measure(gtx, s, st).X }
	for _, tc := range []struct {
		name string
		b    Button
		want image.Point
	}{
		{"Plain", Button{Label: "Apply"}, image.Pt(text("Apply", Body)+24, 28)},
		{"Primary", Button{Kind: Primary, Label: "Ok"}, image.Pt(text("Ok", Body)+24, 28)},
		{"Danger", Button{Kind: Danger, Label: "Delete"}, image.Pt(text("Delete", Body)+24, 28)},
		{"Small", Button{Label: "Apply", Small: true}, image.Pt(text("Apply", Small)+16, 24)},
		{"Bar with an icon", Button{Kind: Bar, Icon: icons.Indicators, Label: "Indicators"}, image.Pt(9+18+6+text("Indicators", Body)+9, 32)},
		{"Bar with text", Button{Kind: Bar, Label: "BTCUSDT"}, image.Pt(text("BTCUSDT", Body)+18, 32)},
		{"Bar with only an icon", Button{Kind: Bar, Icon: icons.Search}, image.Pt(32, 32)},
		{"Segment", Button{Kind: Segment, Label: "1m"}, image.Pt(34, 32)},
		{"a long Segment", Button{Kind: Segment, Label: "12 hours"}, image.Pt(text("12 hours", Body)+12, 32)},
		{"Tab", Button{Kind: Tab, Label: "Inputs"}, image.Pt(text("Inputs", Body)+20, 30)},
		{"Toggle", Button{Kind: Toggle, Label: "log"}, image.Pt(text("log", Body)+18, 32)},
		{"Toggle with only an icon", Button{Kind: Toggle, Icon: icons.Eye}, image.Pt(32, 32)},
		{"Ghost", Button{Kind: Ghost, Icon: icons.Settings}, image.Pt(24, 24)},
		{"a small Ghost", Button{Kind: Ghost, Icon: icons.Close, Small: true}, image.Pt(18, 18)},
	} {
		if got := tc.b.Layout(gtx, th).Size; got != tc.want {
			t.Errorf("%s is %v, want %v", tc.name, got, tc.want)
		}
	}
	if !(text("1m", Body)+12 < 34) {
		t.Error("\"1m\" is too wide to show a segment's least width")
	}
}

// Lengths are dp: at 2× a button is twice as large, within the rounding of its text.
func TestButtonSizesScale(t *testing.T) {
	th := NewTheme(theme.Dark, shaper)
	for _, b := range []Button{{Label: "Apply"}, {Kind: Bar, Icon: icons.Indicators, Label: "Indicators"}, {Kind: Ghost, Icon: icons.Close}} {
		one, two := b.Layout(free(1), th).Size, b.Layout(free(2), th).Size
		if two.Y != 2*one.Y || two.X < 2*one.X-2 || two.X > 2*one.X+2 {
			t.Errorf("%q is %v at 1× and %v at 2×", b.Label, one, two)
		}
	}
}

// A button takes the width it is given: it grows to the least width and is cut at the most.
func TestButtonFollowsItsConstraints(t *testing.T) {
	th := NewTheme(theme.Dark, shaper)
	b := Button{Label: "Reset to defaults"}
	gtx := free(1)
	natural := b.Layout(gtx, th).Size.X
	gtx.Constraints.Min.X = natural + 50
	if got := b.Layout(gtx, th).Size.X; got != natural+50 {
		t.Errorf("with a least width of %d it is %d wide", natural+50, got)
	}
	gtx.Constraints = layout.Constraints{Max: image.Pt(60, 2000)}
	if got := b.Layout(gtx, th).Size; got.X > 60 || got.X < 50 || got.Y != 28 {
		t.Errorf("in 60 px it is %v", got)
	}
}

// row lays buttons out in a row from (20, 10), 10 px apart, in a window of 400 × 100. With a host, the
// frame is attached to it and it is laid out after them.
func row(t *testing.T, scale float32, h *Host, each func(gtx layout.Context, b *Button), buttons ...*Button) *kittest.Window {
	th := NewTheme(theme.Dark, shaper)
	return kittest.New(t, image.Pt(400, 100), scale, func(gtx layout.Context) {
		if h != nil {
			gtx = h.Attach(gtx)
		}
		bgtx := gtx
		bgtx.Constraints.Min = image.Point{}
		x := 20
		for _, b := range buttons {
			if each != nil {
				each(gtx, b)
			}
			at := op.Offset(image.Pt(x, 10)).Push(gtx.Ops)
			x += b.Layout(bgtx, th).Size.X + 10
			at.Pop()
		}
		if h != nil {
			h.Layout(gtx, th)
		}
	})
}

func TestClickAndHover(t *testing.T) {
	a, b := &Button{Label: "Apply"}, &Button{Label: "Cancel"}
	clicks := map[*Button]int{}
	w := row(t, 1, nil, func(gtx layout.Context, b *Button) {
		for b.Clicked(gtx) {
			clicks[b]++
		}
	}, a, b)
	bx := float32(20 + a.Rect().Dx() + 10 + 5) // inside the second
	if a.Hovered() || b.Hovered() || w.Cursor() != pointer.CursorDefault {
		t.Error("a button is hovered before the pointer came")
	}
	w.Move(30, 20)
	if !a.Hovered() || b.Hovered() {
		t.Errorf("with the pointer on the first: hovered %v and %v", a.Hovered(), b.Hovered())
	}
	if w.Cursor() != pointer.CursorPointer {
		t.Errorf("the cursor over a button is %v", w.Cursor())
	}
	frames := w.Frames()
	w.Move(32, 22)
	if w.Frames() != frames {
		t.Errorf("%d frames for a move inside a button", w.Frames()-frames)
	}
	w.Click(30, 20)
	w.Click(30, 20)
	w.Click(bx, 20)
	if clicks[a] != 2 || clicks[b] != 1 {
		t.Errorf("2 clicks on the first and 1 on the second were %d and %d", clicks[a], clicks[b])
	}
	if a.Hovered() || !b.Hovered() {
		t.Errorf("with the pointer on the second: hovered %v and %v", a.Hovered(), b.Hovered())
	}
	w.Move(300, 80)
	if a.Hovered() || b.Hovered() || w.Cursor() != pointer.CursorDefault {
		t.Error("a button is hovered after the pointer left")
	}

	// A press that is let go somewhere else isn't a click, and neither is one that began somewhere else.
	w.Drag(30, 20, 300, 80, 2)
	w.Drag(300, 80, 30, 20, 2)
	w.Drag(30, 20, bx, 20, 2)
	// The other buttons of the mouse don't click.
	w.Move(30, 20)
	other := pointer.Event{Kind: pointer.Press, Source: pointer.Mouse, Buttons: pointer.ButtonSecondary, Position: f32.Pt(30, 20)}
	w.Send(other)
	other.Kind, other.Buttons = pointer.Release, 0
	w.Send(other)
	if clicks[a] != 2 || clicks[b] != 1 {
		t.Errorf("after presses that aren't clicks: %d and %d clicks", clicks[a], clicks[b])
	}
	// A press that leaves and comes back is one.
	w.Move(30, 20)
	w.Send(pointer.Event{Kind: pointer.Press, Source: pointer.Mouse, Buttons: pointer.ButtonPrimary, Position: f32.Pt(30, 20)})
	w.Send(pointer.Event{Kind: pointer.Move, Source: pointer.Mouse, Buttons: pointer.ButtonPrimary, Position: f32.Pt(300, 80)})
	w.Send(pointer.Event{Kind: pointer.Move, Source: pointer.Mouse, Buttons: pointer.ButtonPrimary, Position: f32.Pt(31, 21)})
	w.Send(pointer.Event{Kind: pointer.Release, Source: pointer.Mouse, Position: f32.Pt(31, 21)})
	if clicks[a] != 3 {
		t.Errorf("a press that left and came back: %d clicks, want 3", clicks[a])
	}
}

// Clicked says so once, also when nothing asks in the frame of the click.
func TestClickedOncePerClick(t *testing.T) {
	b := &Button{Label: "Apply"}
	w := row(t, 1, nil, nil, b)
	w.Click(30, 20)
	w.Click(30, 20)
	var gtx layout.Context // without events
	if !b.Clicked(gtx) || !b.Clicked(gtx) || b.Clicked(gtx) {
		t.Error("two clicks weren't two times Clicked")
	}
}

func TestDisabledButton(t *testing.T) {
	b := &Button{Label: "Apply", Disabled: true}
	clicks := 0
	w := row(t, 1, nil, func(gtx layout.Context, b *Button) {
		for b.Clicked(gtx) {
			clicks++
		}
	}, b)
	frames := w.Frames()
	w.Click(30, 20)
	if clicks != 0 || b.Hovered() || w.Cursor() != pointer.CursorDefault {
		t.Errorf("disabled: %d clicks, hovered %v, cursor %v", clicks, b.Hovered(), w.Cursor())
	}
	if w.Frames() != frames {
		t.Errorf("%d frames for a click on a disabled button", w.Frames()-frames)
	}
	// A button that is disabled under the pointer isn't hovered when it comes back.
	var h Host
	w = row(t, 1, &h, func(gtx layout.Context, b *Button) {
		for b.Clicked(gtx) {
			clicks++
		}
	}, b)
	w.Move(30, 20)
	b.Disabled = false
	w.Frame()
	if !b.Hovered() {
		t.Fatal("enabled under the pointer, it isn't hovered")
	}
	w.Send(pointer.Event{Kind: pointer.Press, Source: pointer.Mouse, Buttons: pointer.ButtonPrimary, Position: f32.Pt(30, 20)})
	b.Disabled = true
	w.Frame()
	w.Send(pointer.Event{Kind: pointer.Release, Source: pointer.Mouse, Position: f32.Pt(30, 20)})
	w.Move(300, 80)
	b.Disabled = false
	w.Frame()
	if clicks != 0 || b.Hovered() {
		t.Errorf("disabled while pressed: %d clicks, hovered %v", clicks, b.Hovered())
	}
}

// A window's content that a dialog covers is laid out without events. Its buttons aren't hovered then.
func TestButtonWithoutEvents(t *testing.T) {
	b := &Button{Label: "Apply"}
	th := NewTheme(theme.Dark, shaper)
	off := false
	w := kittest.New(t, image.Pt(400, 100), 1, func(gtx layout.Context) {
		if off {
			gtx = gtx.Disabled()
		}
		b.Layout(gtx, th)
	})
	w.Move(10, 10)
	if !b.Hovered() {
		t.Fatal("it isn't hovered")
	}
	off = true
	w.Frame()
	if b.Hovered() {
		t.Error("it is hovered in a frame without events")
	}
}

func TestButtonReportsItsRect(t *testing.T) {
	for _, scale := range []float32{1, 2} {
		var h Host
		a, b := &Button{Label: "Apply"}, &Button{Kind: Bar, Icon: icons.Indicators, Label: "Indicators"}
		w := row(t, scale, &h, nil, a, b)
		gtx := free(scale)
		th := NewTheme(theme.Dark, shaper)
		sa, sb := (&Button{Label: "Apply"}).Layout(gtx, th).Size, (&Button{Kind: Bar, Icon: icons.Indicators, Label: "Indicators"}).Layout(gtx, th).Size
		ra := image.Rectangle{Min: image.Pt(20, 10), Max: image.Pt(20, 10).Add(sa)}
		rb := image.Rectangle{Min: image.Pt(20+sa.X+10, 10), Max: image.Pt(20+sa.X+10, 10).Add(sb)}

		// Before the pointer comes, only the size is known.
		if a.Rect() != (image.Rectangle{Max: sa}) || b.Rect() != (image.Rectangle{Max: sb}) {
			t.Errorf("%gx, before the pointer came: %v and %v", scale, a.Rect(), b.Rect())
		}
		w.Move(float32(ra.Min.X)+3, 14)
		if a.Rect() != ra {
			t.Errorf("%gx: the first is at %v, want %v", scale, a.Rect(), ra)
		}
		frames := w.Frames()
		w.Move(float32(ra.Min.X)+7, 19)
		if w.Frames() != frames {
			t.Errorf("%gx: %d frames for a move inside a button", scale, w.Frames()-frames)
		}
		// Straight on to its neighbour, and back.
		w.Move(float32(rb.Max.X)-2, float32(rb.Max.Y)-2)
		if b.Rect() != rb || a.Rect() != ra {
			t.Errorf("%gx: the second is at %v, want %v; the first at %v", scale, b.Rect(), rb, a.Rect())
		}
		w.Move(float32(ra.Min.X)+1, 12)
		w.Move(300, 90)
		if a.Rect() != ra || b.Rect() != rb {
			t.Errorf("%gx, after the pointer left: %v and %v", scale, a.Rect(), b.Rect())
		}
		if _, ok := w.Wakeup(); ok {
			t.Errorf("%gx: a frame is asked for with the pointer at rest", scale)
		}
		frames = w.Frames()
		w.Move(310, 95)
		if w.Frames() != frames {
			t.Errorf("%gx: %d frames for a move over nothing", scale, w.Frames()-frames)
		}
	}
}

// A finger presses without having been there before, and a button may have moved under a pointer at rest:
// the press says where the button is too.
func TestPressSaysWhereTheButtonIs(t *testing.T) {
	var h Host
	b := &Button{Label: "Apply"}
	th := NewTheme(theme.Dark, shaper)
	at := image.Pt(40, 30)
	clicked := image.Rectangle{}
	w := kittest.New(t, image.Pt(400, 100), 1, func(gtx layout.Context) {
		gtx = h.Attach(gtx)
		bgtx := gtx
		bgtx.Constraints.Min = image.Point{}
		if b.Clicked(gtx) {
			clicked = b.Rect()
		}
		off := op.Offset(at).Push(gtx.Ops)
		b.Layout(bgtx, th)
		off.Pop()
		h.Layout(gtx, th)
	})
	size := b.Rect().Size()
	// The press and the release come before a frame.
	touch := pointer.Event{Kind: pointer.Press, Source: pointer.Touch, Position: f32.Pt(45, 35)}
	release := touch
	release.Kind = pointer.Release
	w.Send(touch, release)
	if want := (image.Rectangle{Min: at, Max: at.Add(size)}); clicked != want {
		t.Errorf("at the click of a finger the button is at %v, want %v", clicked, want)
	}

	w.Move(45, 35)
	at = image.Pt(30, 25)
	w.Frame()
	w.Click(45, 35)
	if want := (image.Rectangle{Min: at, Max: at.Add(size)}); clicked != want {
		t.Errorf("after it moved under the pointer the button is at %v, want %v", clicked, want)
	}
}

// What a button is drawn with, by its state.
func TestButtonColours(t *testing.T) {
	white := color.NRGBA{R: 255, G: 255, B: 255, A: 255}
	for _, tokens := range []theme.Tokens{theme.Dark, theme.Light} {
		th := NewTheme(tokens, shaper)
		none := color.NRGBA{}
		for _, tc := range []struct {
			name string
			b    Button
			want colours
		}{
			{"Plain", Button{}, colours{th.Panel, th.Border, th.Text}},
			{"Plain hovered", Button{hovered: true}, colours{th.Hover, th.Border, th.Text}},
			{"Plain open", Button{Open: true}, colours{th.Hover, th.Border, th.Text}},
			{"Danger", Button{Kind: Danger}, colours{th.Panel, th.Border, th.Down}},
			{"Primary", Button{Kind: Primary}, colours{th.Accent, th.Accent, white}},
			{"Primary hovered", Button{Kind: Primary, hovered: true}, colours{theme.Hex("#2d6cff"), theme.Hex("#2d6cff"), white}},
			{"Bar", Button{Kind: Bar}, colours{none, none, th.Text}},
			{"Bar hovered", Button{Kind: Bar, hovered: true}, colours{th.Hover, none, th.Text}},
			{"Bar open", Button{Kind: Bar, Open: true}, colours{th.Hover, none, th.Text}},
			{"Bar on", Button{Kind: Bar, On: true}, colours{none, none, th.Accent}},
			{"Segment", Button{Kind: Segment}, colours{none, none, th.Text}},
			{"Segment hovered", Button{Kind: Segment, hovered: true}, colours{th.Hover, none, th.Text}},
			{"Segment on", Button{Kind: Segment, On: true}, colours{theme.ForLinearBlend(th.AccentSoft, th.Bg), none, th.Accent}},
			{"Segment on and hovered", Button{Kind: Segment, On: true, hovered: true}, colours{theme.ForLinearBlend(th.AccentSoft, th.Bg), none, th.Accent}},
			{"Tab", Button{Kind: Tab}, colours{none, none, th.Muted}},
			{"Tab hovered", Button{Kind: Tab, hovered: true}, colours{th.Hover, none, th.Text}},
			{"Tab on", Button{Kind: Tab, On: true}, colours{th.Hover, none, th.Text}},
			{"Toggle", Button{Kind: Toggle}, colours{none, none, th.Text}},
			{"Toggle armed", Button{Kind: Toggle, Open: true}, colours{th.Hover, none, th.Text}},
			{"Toggle on", Button{Kind: Toggle, On: true}, colours{th.ToggleOnBg, none, th.ToggleOnText}},
			{"Toggle on and hovered", Button{Kind: Toggle, On: true, hovered: true}, colours{th.ToggleOnBg, none, th.ToggleOnText}},
			{"Ghost", Button{Kind: Ghost}, colours{none, none, th.Muted}},
			{"Ghost hovered", Button{Kind: Ghost, hovered: true}, colours{none, none, th.Text}},
			{"Ghost on", Button{Kind: Ghost, On: true}, colours{none, none, th.Text}},
			// A disabled button isn't hovered, and its content is pale.
			{"Plain disabled", Button{Disabled: true, hovered: true, Open: true}, colours{
				th.Panel, th.Border, theme.ForLinearBlend(theme.RGBA(th.Text.R, th.Text.G, th.Text.B, 0.4), th.Panel),
			}},
			{"Bar disabled", Button{Kind: Bar, Disabled: true, hovered: true}, colours{
				none, none, theme.ForLinearBlend(theme.RGBA(th.Text.R, th.Text.G, th.Text.B, 0.4), th.Bg),
			}},
		} {
			if got := tc.b.colours(th); got != tc.want {
				t.Errorf("%s, %s: %v, want %v", th.Name, tc.name, got, tc.want)
			}
		}
	}
}

func TestButtonLayoutDoesNotAllocate(t *testing.T) {
	th := NewTheme(theme.Dark, shaper)
	gtx := free(2)
	buttons := []*Button{
		{Label: "Apply"}, {Kind: Primary, Label: "Ok", Disabled: true}, {Kind: Bar, Icon: icons.Indicators, Label: "Indicators"},
		{Kind: Segment, Label: "1m", On: true}, {Kind: Ghost, Icon: icons.Close},
	}
	draw := func() {
		gtx.Ops.Reset()
		for _, b := range buttons {
			b.Layout(gtx, th)
		}
	}
	draw()
	if n := testing.AllocsPerRun(50, draw); n != 0 {
		t.Errorf("%v allocations for a frame of buttons without events", n)
	}
}
