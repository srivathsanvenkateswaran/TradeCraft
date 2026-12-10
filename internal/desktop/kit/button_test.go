package kit

import (
	"image"
	"image/color"
	"testing"

	"gioui.org/f32"
	"gioui.org/io/input"
	"gioui.org/io/key"
	"gioui.org/io/pointer"
	"gioui.org/io/semantic"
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
		// The zero value is TradingView's dialog button: 34 dp high, text of 16 sp, 12 dp at each side with the line.
		{"Plain", Button{Label: "Cancel"}, image.Pt(text("Cancel", wide)+24, 34)},
		{"Primary", Button{Kind: Primary, Label: "Ok"}, image.Pt(text("Ok", wide)+24, 34)},
		{"Danger", Button{Kind: Danger, Label: "Delete"}, image.Pt(text("Delete", wide)+24, 34)},
		{"a button of a field's size is Regular", Button{Label: "Cancel", Size: Tall}, image.Pt(text("Cancel", wide)+24, 34)},
		// The browser UI's sizes.
		{"Compact", Button{Label: "Apply", Size: Compact}, image.Pt(text("Apply", Body)+24, 28)},
		{"a compact Primary", Button{Kind: Primary, Label: "Ok", Size: Compact}, image.Pt(text("Ok", Body)+24, 28)},
		{"Mini", Button{Label: "Apply", Size: Mini}, image.Pt(text("Apply", Small)+16, 24)},
		// TradingView's top bar: a box of 34 dp in a bar of 38, an icon in a box of 28, text of 14 sp.
		{"Bar with an icon", Button{Kind: Bar, Icon: icons.Indicators, Label: "Indicators"}, image.Pt(3+28+4+text("Indicators", Roomy)+8, 34)},
		{"Bar with text", Button{Kind: Bar, Label: "BTCUSDT"}, image.Pt(text("BTCUSDT", Roomy)+16, 34)},
		{"Bar with only an icon", Button{Kind: Bar, Icon: icons.Search}, image.Pt(34, 34)},
		{"a Bar has one size", Button{Kind: Bar, Label: "BTCUSDT", Size: Mini}, image.Pt(text("BTCUSDT", Roomy)+16, 34)},
		{"a dialog's close button", Button{Kind: Bar, Icon: icons.Close, inDialog: true}, image.Pt(34, 34)},
		{"Segment", Button{Kind: Segment, Label: "1m"}, image.Pt(34, 32)},
		{"a long Segment", Button{Kind: Segment, Label: "12 hours"}, image.Pt(text("12 hours", Body)+12, 32)},
		{"Tab", Button{Kind: Tab, Label: "Inputs"}, image.Pt(text("Inputs", Body)+20, 30)},
		{"Toggle", Button{Kind: Toggle, Label: "log"}, image.Pt(text("log", Body)+18, 32)},
		{"Toggle with only an icon", Button{Kind: Toggle, Icon: icons.Eye}, image.Pt(32, 32)},
		{"Ghost", Button{Kind: Ghost, Icon: icons.Settings}, image.Pt(24, 24)},
		{"a mini Ghost", Button{Kind: Ghost, Icon: icons.Close, Size: Mini}, image.Pt(18, 18)},
		{"a compact Ghost", Button{Kind: Ghost, Icon: icons.Settings, Size: Compact}, image.Pt(24, 24)},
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
	if got := b.Layout(gtx, th).Size; got.X > 60 || got.X < 50 || got.Y != 34 {
		t.Errorf("in 60 px it is %v", got)
	}
}

// row lays buttons out in a row from (20, 10), 10 px apart, in a window of 400 × 100. With a host, it is
// laid out after them.
func row(t *testing.T, scale float32, h *Host, each func(gtx layout.Context, b *Button), buttons ...*Button) *kittest.Window {
	th := NewTheme(theme.Dark, shaper)
	th.Host = h
	return kittest.New(t, image.Pt(400, 100), scale, func(gtx layout.Context) {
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
	bx := float32(20 + a.size.X + 10 + 5) // inside the second
	if a.Hovered() || b.Hovered() || w.Cursor() != pointer.CursorDefault {
		t.Error("a button is hovered before the pointer came")
	}
	w.Move(30, 20)
	if !a.Hovered() || b.Hovered() {
		t.Errorf("with the pointer on the first: hovered %v and %v", a.Hovered(), b.Hovered())
	}
	if w.Cursor() != pointer.CursorDefault { // as on tradingview.com, which has the hand nowhere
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

// A window's content is laid out without events while a dialog is open. A button that the pointer is over
// then works when the dialog has closed.
func TestButtonWorksAfterAModal(t *testing.T) {
	var h Host
	b := &Button{Label: "Apply"}
	clicks := 0
	th := NewTheme(theme.Dark, shaper)
	w := kittest.New(t, image.Pt(400, 300), 1, func(gtx layout.Context) {
		cgtx := gtx
		if h.Modal() {
			cgtx = gtx.Disabled()
		}
		for b.Clicked(cgtx) {
			clicks++
		}
		at := op.Offset(image.Pt(20, 10)).Push(gtx.Ops)
		b.Layout(cgtx, th)
		at.Pop()
		h.Layout(gtx, th)
	})
	w.Move(30, 20)
	h.Open(&Popup{Place: Centered, Modal: true, Content: (&box{size: image.Pt(100, 100)}).layout})
	w.Frame()
	if b.Hovered() {
		t.Error("under a dialog the button is hovered")
	}
	w.Press(key.NameEscape, 0)
	if h.Any() {
		t.Fatal("the dialog is open")
	}
	if !b.Hovered() || w.Cursor() != pointer.CursorDefault {
		t.Errorf("after the dialog, with the pointer where it was: hovered %v, cursor %v", b.Hovered(), w.Cursor())
	}
	w.Click(30, 20)
	if clicks != 1 {
		t.Errorf("a click after the dialog: %d clicks", clicks)
	}

	// A dialog that its own content closes, as at a click on Ok, isn't drawn in that frame: the button is
	// laid out without events and with nothing over it.
	closeIt := false
	var p *Popup
	p = &Popup{Place: Centered, Modal: true, Content: func(gtx layout.Context) layout.Dimensions {
		if closeIt {
			h.Close(p)
		}
		return layout.Dimensions{Size: image.Pt(100, 100)}
	}}
	h.Open(p)
	w.Frame()
	closeIt = true
	w.Frame()
	if h.Any() || !b.Hovered() {
		t.Fatalf("after the dialog closed itself: open %v, the button hovered %v", h.Any(), b.Hovered())
	}
	w.Click(30, 20)
	if clicks != 2 {
		t.Errorf("a click after the dialog closed itself: %d clicks, want 2", clicks)
	}
}

// A disabled button takes the presses, as a browser's does: what is under it gets none.
func TestDisabledButtonTakesPresses(t *testing.T) {
	below, above := &Button{Label: "A wide button below"}, &Button{Label: "Above", Disabled: true}
	clicks := 0
	th := NewTheme(theme.Dark, shaper)
	w := kittest.New(t, image.Pt(400, 100), 1, func(gtx layout.Context) {
		gtx.Constraints.Min = image.Point{}
		for below.Clicked(gtx) {
			clicks++
		}
		defer op.Offset(image.Pt(20, 10)).Push(gtx.Ops).Pop()
		below.Layout(gtx, th)
		above.Layout(gtx, th)
	})
	w.Click(30, 20)
	if clicks != 0 || below.Hovered() {
		t.Errorf("under a disabled button: %d clicks, hovered %v", clicks, below.Hovered())
	}
	w.Click(float32(20+below.size.X-5), 20)
	if clicks != 1 {
		t.Errorf("beside the disabled button: %d clicks", clicks)
	}
}

// A press on a button takes the focus from a text field, as in a browser, and doesn't give it to the button.
func TestPressTakesTheFocusFromAField(t *testing.T) {
	var fs FocusSet
	f := &TextField{Width: 100}
	b := &Button{Label: "Apply"}
	th := NewTheme(theme.Dark, shaper)
	var focused, typing bool
	w := kittest.New(t, image.Pt(400, 100), 1, func(gtx layout.Context) {
		gtx.Constraints.Min = image.Point{}
		typing, focused = fs.Typing(gtx), gtx.Focused(b)
		f.Layout(gtx, th, &fs)
		defer op.Offset(image.Pt(200, 10)).Push(gtx.Ops).Pop()
		b.Layout(gtx, th)
	})
	w.Click(10, 10)
	w.Type("btc")
	if !typing || f.Text() != "btc" {
		t.Fatalf("the field has %q, typing %v", f.Text(), typing)
	}
	w.Send(pointer.Event{Kind: pointer.Press, Source: pointer.Mouse, Buttons: pointer.ButtonPrimary, Position: f32.Pt(210, 20)})
	w.Frame()
	if typing || focused {
		t.Errorf("after a press on the button: the field types %v, the button has the focus %v", typing, focused)
	}
	w.Type("x")
	if f.Text() != "btc" {
		t.Errorf("the field has %q", f.Text())
	}
}

// Tab reaches the buttons in their order. Enter and Space click the one with the focus.
func TestTabReachesButtons(t *testing.T) {
	a, b, off := &Button{Label: "Cancel"}, &Button{Kind: Primary, Label: "Ok"}, &Button{Label: "Off", Disabled: true}
	clicks := map[*Button]int{}
	var focused *Button
	w := row(t, 1, nil, func(gtx layout.Context, b *Button) {
		for b.Clicked(gtx) {
			clicks[b]++
		}
		if b == a {
			focused = nil
		}
		if gtx.Focused(b) {
			focused = b
		}
	}, a, off, b)
	w.Press(key.NameReturn, 0)
	if len(clicks) != 0 {
		t.Errorf("Enter without the focus clicked: %v", clicks)
	}
	w.Press(key.NameTab, 0)
	w.Frame()
	if focused != a || !a.focused {
		t.Fatalf("after Tab the first button doesn't have the focus")
	}
	w.Press(key.NameReturn, 0)
	w.Press(key.NameSpace, 0)
	w.Press(key.NameTab, 0) // past the disabled one
	w.Frame()
	if focused != b || a.focused || !b.focused {
		t.Fatalf("after two Tabs the last button doesn't have the focus")
	}
	w.Press(key.NameSpace, 0)
	if clicks[a] != 2 || clicks[b] != 1 || clicks[off] != 0 {
		t.Errorf("Enter and Space on the first and Space on the last: %d, %d, and %d for the disabled one", clicks[a], clicks[b], clicks[off])
	}
	// A key that went down on another button doesn't click this one.
	w.Send(key.Event{Name: key.NameSpace, State: key.Press})
	w.Press(key.NameTab, key.ModShift)
	w.Send(key.Event{Name: key.NameSpace, State: key.Release})
	if clicks[a] != 2 || clicks[b] != 1 {
		t.Errorf("a key let go on another button clicked: %d, %d", clicks[a], clicks[b])
	}
	// A click takes the focus away again.
	w.Click(30, 20)
	w.Frame()
	if focused != nil || a.focused || b.focused {
		t.Error("after a click a button has the focus")
	}
}

// What a screen reader, and a test, is told about a button.
func TestButtonSemantics(t *testing.T) {
	th := NewTheme(theme.Dark, shaper)
	gtx := free(1)
	var r input.Router
	gtx.Source = r.Source()
	on, off := &Button{Kind: Toggle, Label: "log", On: true}, &Button{Label: "Apply", Disabled: true}
	on.Layout(gtx, th)
	at := op.Offset(image.Pt(100, 0)).Push(gtx.Ops)
	off.Layout(gtx, th)
	at.Pop()
	r.Frame(gtx.Ops)
	var got []input.SemanticDesc
	var walk func(n input.SemanticNode)
	walk = func(n input.SemanticNode) {
		if n.Desc.Class == semantic.Button {
			got = append(got, n.Desc)
		}
		for _, c := range n.Children {
			walk(c)
		}
	}
	walk(r.AppendSemantics(nil)[0])
	if len(got) != 2 {
		t.Fatalf("%d buttons, want 2: %+v", len(got), got)
	}
	if d := got[0]; d.Description != "log" || !d.Selected || d.Disabled || d.Bounds != (image.Rectangle{Max: on.size}) {
		t.Errorf("the toggle that is on: %+v", d)
	}
	if d := got[1]; d.Description != "Apply" || d.Selected || !d.Disabled || d.Bounds.Min != image.Pt(100, 0) {
		t.Errorf("the disabled button: %+v", d)
	}
}

// What a button is drawn with, by its state.
func TestButtonColours(t *testing.T) {
	for _, tokens := range []theme.Tokens{theme.Dark, theme.Light} {
		th := NewTheme(tokens, shaper)
		none := color.NRGBA{}
		for _, tc := range []struct {
			name string
			b    Button
			want colours
		}{
			// As measured on a dialog of tradingview.com: the outlined button takes the main one's fill under
			// the pointer, and each has the other's hovered fill while it is pressed.
			{"Plain", Button{}, colours{none, th.Strong, th.Strong}},
			{"Plain hovered", Button{hovered: true}, colours{th.ToggleOnBg, th.ToggleOnBg, th.ToggleOnText}},
			{"Plain open", Button{Open: true}, colours{th.ToggleOnBg, th.ToggleOnBg, th.ToggleOnText}},
			{"Plain pressed", Button{hovered: true, pressed: true}, colours{th.PrimaryHover, th.PrimaryHover, th.ToggleOnText}},
			{"Plain pressed, the pointer gone", Button{pressed: true}, colours{none, th.Strong, th.Strong}},
			{"a select", Button{chevron: true}, colours{none, th.Border, th.Text}},
			{"a select hovered", Button{chevron: true, hovered: true}, colours{th.Hover, th.Border, th.Text}},
			{"Danger", Button{Kind: Danger}, colours{none, th.Down, th.Down}},
			{"Danger hovered", Button{Kind: Danger, hovered: true}, colours{th.Down, th.Down, th.OnDanger}},
			{"Primary", Button{Kind: Primary}, colours{th.ToggleOnBg, th.ToggleOnBg, th.ToggleOnText}},
			{"Primary hovered", Button{Kind: Primary, hovered: true}, colours{th.PrimaryHover, th.PrimaryHover, th.ToggleOnText}},
			{"Primary pressed", Button{Kind: Primary, hovered: true, pressed: true}, colours{th.ToggleOnBg, th.ToggleOnBg, th.ToggleOnText}},
			{"Bar", Button{Kind: Bar}, colours{none, none, th.Text}},
			{"Bar hovered", Button{Kind: Bar, hovered: true}, colours{th.Hover, none, th.Text}},
			{"Bar open", Button{Kind: Bar, Open: true}, colours{th.Hover, none, th.Text}},
			// A top-bar button that is on has TradingView's toolbar-button-background-active under its label.
			{"Bar on", Button{Kind: Bar, On: true}, colours{th.AccentSoft, none, th.Accent}},
			{"Bar on and hovered", Button{Kind: Bar, On: true, hovered: true}, colours{th.AccentSoft, none, th.Accent}},
			{"Segment", Button{Kind: Segment}, colours{none, none, th.Text}},
			{"Segment hovered", Button{Kind: Segment, hovered: true}, colours{th.Hover, none, th.Text}},
			{"Segment on", Button{Kind: Segment, On: true}, colours{th.AccentSoft, none, th.Accent}},
			{"Segment on and hovered", Button{Kind: Segment, On: true, hovered: true}, colours{th.AccentSoft, none, th.Accent}},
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
			{"Underlined", Button{Kind: Underlined}, colours{none, none, th.Text}},
			{"Underlined on", Button{Kind: Underlined, On: true}, colours{none, none, th.Text}},
			// A disabled button isn't hovered, and its content is pale.
			{"Plain disabled", Button{Disabled: true, hovered: true, Open: true}, colours{
				none, theme.ForLinearBlend(theme.RGBA(th.Strong.R, th.Strong.G, th.Strong.B, 0.5), th.Bg),
				theme.ForLinearBlend(theme.RGBA(th.Strong.R, th.Strong.G, th.Strong.B, 0.5), th.Bg),
			}},
			{"Primary disabled", Button{Kind: Primary, Disabled: true, hovered: true}, colours{th.DisabledBg, th.DisabledBg, th.DisabledText}},
			{"Bar disabled", Button{Kind: Bar, Disabled: true, hovered: true}, colours{
				none, none, theme.ForLinearBlend(theme.RGBA(th.Text.R, th.Text.G, th.Text.B, 0.5), th.Bg),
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
	var r input.Router
	gtx.Source = r.Source()
	buttons := []*Button{
		{Label: "Apply"}, {Kind: Primary, Label: "Ok", Disabled: true}, {Kind: Bar, Icon: icons.Indicators, Label: "Indicators"},
		{Kind: Segment, Label: "1m", On: true}, {Kind: Ghost, Icon: icons.Close},
	}
	draw := func() {
		gtx.Ops.Reset()
		x := 0
		for _, b := range buttons {
			at := op.Offset(image.Pt(x, 0)).Push(gtx.Ops)
			x += b.Layout(gtx, th).Size.X
			at.Pop()
		}
	}
	for range 3 {
		draw()
		r.Frame(gtx.Ops)
	}
	if n := testing.AllocsPerRun(50, draw); n != 0 {
		t.Errorf("%v allocations for a frame of buttons that get no event", n)
	}
}

// The keypad's Enter clicks the focused button as Enter does.
func TestKeypadEnterClicks(t *testing.T) {
	b := &Button{Label: "Ok"}
	clicks := 0
	w := row(t, 1, nil, func(gtx layout.Context, b *Button) {
		for b.Clicked(gtx) {
			clicks++
		}
	}, b)
	w.Press(key.NameEnter, 0)
	w.Press(key.NameTab, 0)
	w.Press(key.NameEnter, 0)
	if clicks != 1 {
		t.Errorf("the keypad's Enter before and with the focus clicked %d times, want 1", clicks)
	}
}
