package kit

import (
	"image"
	"strings"
	"testing"
	"time"

	"gioui.org/io/key"
	"gioui.org/layout"
	"gioui.org/op"

	"tradecraft/internal/desktop/icons"
	"tradecraft/internal/desktop/kit/kittest"
	"tradecraft/internal/desktop/theme"
)

var altT = Shortcut{Mods: key.ModAlt, Key: "T"}

// tipRect is where the tooltip with that name is, from where its texts are. keys is what is after the name:
// a hint in words, or a shortcut's keys with a space between them, each of which is in a box of its own, as
// TradingView's are: after the name come 8 dp, a line of 1 dp, 8 dp and the boxes, whose text is 6 dp inside
// them, with a plus sign in 13 dp between two.
func tipRect(t *testing.T, w *kittest.Window, scale int, name, keys string) image.Rectangle {
	t.Helper()
	r, ok := w.Find(name)
	if !ok {
		t.Fatalf("no tooltip %q", name)
	}
	line := r
	switch parts := strings.Fields(keys); {
	case keys == "":
	case strings.Contains(keys, "start"): // a hint
		k, ok := w.Find(keys)
		if !ok {
			t.Fatalf("the tooltip %q has no %q", name, keys)
		}
		if k.Min.Y != r.Min.Y || k.Min.X != r.Max.X+8*scale {
			t.Errorf("%q is at %v and %q at %v, want them 8 dp apart on a line", name, r, keys, k)
		}
		r.Max.X = k.Max.X
	default:
		x := r.Max.X + (8+1+8)*scale
		for i, part := range parts {
			var k image.Rectangle
			found := false
			for _, text := range w.Texts() {
				if text.Text == part && text.Bounds.Min.X >= r.Max.X && text.Bounds.Min.Y >= line.Min.Y && text.Bounds.Max.Y <= line.Max.Y {
					k, found = text.Bounds, true
					break
				}
			}
			if !found {
				t.Fatalf("the tooltip %q has no key %q on its line", name, part)
			}
			if i > 0 {
				x += 13 * scale
			}
			if k.Min.X != x+6*scale {
				t.Errorf("the key %q of %q is at %v, want its box to begin at %d", part, name, k, x)
			}
			x = k.Max.X + 6*scale
		}
		r.Max.X = x
	}
	return image.Rect(r.Min.X-8*scale, r.Min.Y-3*scale, r.Max.X+8*scale, r.Max.Y+3*scale)
}

func after(t *testing.T, w *kittest.Window, want time.Duration, when string) {
	t.Helper()
	at, ok := w.Wakeup()
	if !ok || at.Sub(w.Now()) != want {
		t.Errorf("%s the next frame is in %v (%v), want in %v", when, at.Sub(w.Now()), ok, want)
	}
}

func asleep(t *testing.T, w *kittest.Window, when string) {
	t.Helper()
	if at, ok := w.Wakeup(); ok {
		t.Errorf("%s a frame is asked for in %v", when, at.Sub(w.Now()))
	}
}

// tipWindow is a window of 600 × 300 dp with a host and b at at, in dp.
func tipWindow(t *testing.T, scale int, h *Host, at image.Point, b *Button) (*kittest.Window, *Theme) {
	th := NewTheme(theme.Dark, shaper)
	th.Host = h
	return kittest.New(t, image.Pt(600, 300).Mul(scale), float32(scale), func(gtx layout.Context) {
		bgtx := gtx
		bgtx.Constraints.Min = image.Point{}
		off := op.Offset(at.Mul(scale)).Push(gtx.Ops)
		b.Layout(bgtx, th)
		off.Pop()
		h.Layout(gtx, th)
	}), th
}

func TestTooltipShowsAfterTheDelay(t *testing.T) {
	for _, scale := range []int{1, 2} {
		h := &Host{GOOS: "darwin"}
		b := &Button{Kind: Bar, Icon: icons.Indicators, Tip: Tip{Name: "Indicators", Keys: altT}}
		w, _ := tipWindow(t, scale, h, image.Pt(100, 10), b)
		button := image.Rectangle{Min: image.Pt(100, 10).Mul(scale), Max: image.Pt(100, 10).Mul(scale).Add(b.size)}
		asleep(t, w, "before the pointer comes")

		w.Move(float32(110*scale), float32(20*scale))
		if _, ok := w.Find("Indicators"); ok {
			t.Fatal("the tooltip is there as soon as the pointer comes")
		}
		after(t, w, 500*time.Millisecond, "while the pointer rests")
		frames := w.Frames()
		w.Advance(499 * time.Millisecond)
		if w.Frames() != frames {
			t.Errorf("%d frames while waiting", w.Frames()-frames)
		}
		w.Advance(time.Millisecond)
		r := tipRect(t, w, scale, "Indicators", "⌥ T")
		if r.Dy() != 24*scale || r.Min.Y != button.Max.Y+4*scale {
			t.Errorf("at %d× the tooltip is at %v, want 24 dp high and 4 dp below the button at %v", scale, r, button)
		}
		if d := r.Min.X + r.Max.X - button.Min.X - button.Max.X; d < -1 || d > 1 {
			t.Errorf("at %d× the tooltip at %v isn't below the middle of the button at %v", scale, r, button)
		}

		// It fades in over 150 ms and then nothing is drawn.
		if got := h.tips.opacity(w.Now()); got <= 0 || got >= 0.2 {
			t.Errorf("in its first frame %v of it shows", got)
		}
		after(t, w, time.Second/60, "while it fades in")
		w.Advance(150 * time.Millisecond)
		if got := h.tips.opacity(w.Now()); got != 1 {
			t.Errorf("after 150 ms %v of it shows", got)
		}
		if got := w.Frames() - frames; got != 9 {
			t.Errorf("%d frames to fade in, want 9", got)
		}
		asleep(t, w, "with the tooltip there")
		frames = w.Frames()
		w.Advance(time.Minute)
		w.Move(float32(110*scale+1), float32(20*scale+1))
		if w.Frames() != frames {
			t.Errorf("%d frames with the tooltip there", w.Frames()-frames)
		}
		if got := tipRect(t, w, scale, "Indicators", "⌥ T"); got != r {
			t.Errorf("the tooltip moved from %v to %v", r, got)
		}
	}
}

// show moves the pointer to (x, y) and waits until the tooltip there has faded in.
func show(w *kittest.Window, x, y float32) {
	w.Move(x, y)
	w.Advance(time.Second)
}

func TestTooltipHidesOnLeaveAndPress(t *testing.T) {
	h := &Host{GOOS: "darwin"}
	b := &Button{Kind: Bar, Label: "Indicators", Tip: Tip{Name: "Indicators, metrics"}}
	field := &Button{Label: "Apply"}
	w := row(t, 1, h, nil, b, field)
	shown := func() bool { _, ok := w.Find("Indicators, metrics"); return ok }

	// The pointer leaves: it fades out over 150 ms.
	show(w, 30, 20)
	if !shown() {
		t.Fatal("no tooltip after a second")
	}
	frames := w.Frames()
	w.Move(300, 80)
	if !shown() {
		t.Error("the tooltip is gone at once when the pointer leaves, want it to fade")
	}
	after(t, w, time.Second/60, "while it fades out")
	w.Advance(150 * time.Millisecond)
	if shown() {
		t.Error("the tooltip is there 150 ms after the pointer left")
	}
	if got := w.Frames() - frames; got > 9 {
		t.Errorf("%d frames to fade out, want 9 at most", got)
	}
	asleep(t, w, "after the tooltip has gone")

	// A press hides it at once, and it stays away while the pointer stays.
	w.Advance(time.Second)
	show(w, 30, 20)
	w.Click(30, 20)
	if shown() {
		t.Error("the tooltip is there after a press")
	}
	w.Advance(5 * time.Second)
	if shown() {
		t.Error("the tooltip came back while the pointer stayed on the button it was pressed on")
	}
	asleep(t, w, "after a press")

	// A press before it is due: it doesn't come.
	w.Move(300, 80)
	w.Advance(time.Second)
	w.Move(30, 20)
	w.Advance(200 * time.Millisecond)
	w.Click(30, 20)
	asleep(t, w, "after a press while the tooltip waits")
	w.Advance(time.Second)
	if shown() {
		t.Error("the tooltip came after a press")
	}

	// The wheel hides it, and whatever is under the pointer still gets all of the wheel.
	w.Move(300, 80)
	w.Advance(time.Second)
	show(w, 30, 20)
	w.Scroll(30, 20, 0, 40)
	if shown() {
		t.Error("the tooltip is there after the wheel was turned")
	}
	w.Scroll(30, 20, 0, 40) // the frame that hid it had still asked for the wheel
	frames = w.Frames()
	w.Scroll(30, 20, 0, 40)
	if w.Frames() != frames {
		t.Error("the wheel is a frame when there is no tooltip to hide")
	}

	// A key that a button reads hides it.
	w.Move(300, 80)
	w.Advance(time.Second)
	w.Press(key.NameTab, 0)
	w.Press(key.NameTab, 0)
	if !field.focused {
		t.Fatal("the second button doesn't have the focus")
	}
	show(w, 30, 20)
	if !shown() {
		t.Fatal("no tooltip with the focus on another button")
	}
	w.Press(key.NameSpace, 0)
	if shown() {
		t.Error("the tooltip is there after a key")
	}
}

func TestNextTooltipIsImmediate(t *testing.T) {
	h := &Host{GOOS: "darwin"}
	a := &Button{Kind: Bar, Label: "One", Tip: Tip{Name: "The first"}}
	b := &Button{Kind: Bar, Label: "Two", Tip: Tip{Name: "The second"}}
	w := row(t, 1, h, nil, a, b)
	bx := float32(20 + a.size.X + 10 + 5)
	has := func(name string) bool { _, ok := w.Find(name); return ok }

	show(w, 30, 20)
	w.Move(bx, 20)
	if has("The first") || !has("The second") || h.tips.opacity(w.Now()) != 1 {
		t.Errorf("on the next button: the first %v, the second %v, %v of it", has("The first"), has("The second"), h.tips.opacity(w.Now()))
	}
	asleep(t, w, "with the second tooltip there")

	// Through the gap between two buttons, and back within 300 ms.
	w.Move(300, 80)
	w.Advance(250 * time.Millisecond)
	if has("The second") {
		t.Fatal("the tooltip hasn't faded out")
	}
	w.Move(30, 20)
	if !has("The first") || h.tips.opacity(w.Now()) != 1 {
		t.Error("250 ms after a tooltip, the next one isn't there at once")
	}

	// While one fades out.
	w.Move(300, 80)
	w.Advance(50 * time.Millisecond)
	w.Move(bx, 20)
	if has("The first") || !has("The second") || h.tips.opacity(w.Now()) != 1 {
		t.Error("while a tooltip fades out, the next one isn't there at once")
	}

	// Later it waits again.
	w.Move(300, 80)
	w.Advance(500 * time.Millisecond)
	w.Move(30, 20)
	if has("The first") {
		t.Error("half a second after a tooltip, the next one is there at once")
	}
	after(t, w, 500*time.Millisecond, "when the pointer comes back later")
}

func TestTooltipTextPerPlatform(t *testing.T) {
	for goos, want := range map[string]string{"darwin": "⌥ T", "windows": "Alt T", "linux": "Alt T"} {
		h := &Host{GOOS: goos}
		w := row(t, 1, h, nil, &Button{Kind: Bar, Label: "Indicators", Tip: Tip{Name: "Indicators and more", Keys: altT}})
		show(w, 30, 20)
		tipRect(t, w, 1, "Indicators and more", want)
	}
	// A hint that isn't a shortcut is printed like one.
	h := &Host{GOOS: "darwin"}
	w := row(t, 1, h, nil, &Button{Kind: Bar, Label: "BTCUSDT", Tip: Tip{Name: "Symbol search", Hint: "or just start typing"}})
	show(w, 30, 20)
	tipRect(t, w, 1, "Symbol search", "or just start typing")
}

// A description is below the name, on as many lines as it needs.
func TestTooltipDescription(t *testing.T) {
	const desc = "Draws a straight line between two points that you click. Use it to mark the direction prices have been moving in."
	for _, scale := range []int{1, 2} {
		h := &Host{GOOS: "darwin"}
		b := &Button{Kind: Bar, Icon: icons.Indicators, Tip: Tip{Name: "Trendline", Keys: altT, Desc: desc, Side: RightOf}}
		w, th := tipWindow(t, scale, h, image.Pt(10, 100), b)
		button := image.Rectangle{Min: image.Pt(10, 100).Mul(scale), Max: image.Pt(10, 100).Mul(scale).Add(b.size)}
		show(w, float32(20*scale), float32(110*scale))
		name := tipRect(t, w, scale, "Trendline", "⌥ T")
		d, ok := w.Find(desc)
		if !ok {
			t.Fatal("no description")
		}
		line := th.Measure(free(float32(scale)), "x", Small).Y
		if d.Min != image.Pt(name.Min.X+8*scale, name.Max.Y-3*scale) || d.Dy() < 2*line || d.Dy()%line != 0 || d.Dx() > 240*scale || d.Dx() < 180*scale {
			t.Errorf("at %d× the description is at %v, want lines of %d px and at most 240 dp below the name at %v", scale, d, line, name)
		}
		pill := image.Rect(name.Min.X, name.Min.Y, d.Max.X+8*scale, d.Max.Y+3*scale)
		if pill.Min.X != button.Max.X+4*scale {
			t.Errorf("at %d× the tooltip at %v isn't 4 dp right of the button at %v", scale, pill, button)
		}
		if got := pill.Min.Y + pill.Max.Y - button.Min.Y - button.Max.Y; got < -1 || got > 1 {
			t.Errorf("at %d× the tooltip at %v isn't level with the middle of the button at %v", scale, pill, button)
		}
	}
}

// A tooltip that has no room on its side goes to the other one, and never leaves the window.
func TestTooltipStaysInTheWindow(t *testing.T) {
	h := &Host{GOOS: "darwin"}
	above := &Button{Kind: Bar, Label: "A", Tip: Tip{Name: "Above if there is room", Side: Above}}
	var at image.Point
	th := NewTheme(theme.Dark, shaper)
	th.Host = h
	b := &Button{Kind: Bar, Label: "B", Tip: Tip{Name: "A tooltip that is wider than its button"}}
	w := kittest.New(t, image.Pt(400, 100), 1, func(gtx layout.Context) {
		bgtx := gtx
		bgtx.Constraints.Min = image.Point{}
		off := op.Offset(image.Pt(20, 10)).Push(gtx.Ops)
		above.Layout(bgtx, th)
		off.Pop()
		off = op.Offset(at).Push(gtx.Ops)
		b.Layout(bgtx, th)
		off.Pop()
		h.Layout(gtx, th)
	})
	show(w, 30, 20)
	if r := tipRect(t, w, 1, "Above if there is room", ""); r.Min.Y != 10+34+4 {
		t.Errorf("a tooltip with no room above is at %v, want below", r)
	}
	for _, tc := range []struct {
		name string
		at   image.Point
		want func(r image.Rectangle) bool
	}{
		{"at the bottom", image.Pt(200, 66), func(r image.Rectangle) bool { return r.Max.Y == 66-4 }},
		{"at the left", image.Pt(0, 10), func(r image.Rectangle) bool { return r.Min.X == 4 && r.Min.Y == 48 }},
		{"at the right", image.Pt(370, 10), func(r image.Rectangle) bool { return r.Max.X == 396 && r.Min.Y == 48 }},
	} {
		w.Move(399, 99)
		w.Advance(time.Second)
		at = tc.at
		w.Frame()
		show(w, float32(tc.at.X+5), float32(tc.at.Y+5))
		if r := tipRect(t, w, 1, "A tooltip that is wider than its button", ""); !tc.want(r) || !r.In(image.Rect(0, 0, 400, 100)) {
			t.Errorf("a button %s at %v has its tooltip at %v", tc.name, tc.at, r)
		}
	}
}

// A button that moves takes its tooltip along, and one that is disabled or has its menu open has none.
func TestTooltipFollowsTheButtonsState(t *testing.T) {
	h := &Host{GOOS: "darwin"}
	b := &Button{Kind: Bar, Label: "Lock", Tip: Tip{Name: "Lock all drawings"}}
	w := row(t, 1, h, nil, b)
	show(w, 30, 20)
	b.Tip.Name = "Unlock all drawings"
	w.Frame()
	if _, ok := w.Find("Unlock all drawings"); !ok {
		t.Error("the tooltip doesn't show the button's new tip")
	}
	b.Open = true
	w.Frame()
	w.Advance(time.Second)
	if _, ok := w.Find("Unlock all drawings"); ok {
		t.Error("a button whose menu is open has a tooltip")
	}
	b.Open, b.Disabled = false, true
	w.Frame()
	w.Advance(time.Second)
	if _, ok := w.Find("Unlock all drawings"); ok {
		t.Error("a disabled button has a tooltip")
	}
	asleep(t, w, "with a disabled button under the pointer")
}

// A button with only an icon is found by its tooltip's name.
func TestIconButtonIsNamedByItsTip(t *testing.T) {
	b := &Button{Kind: Bar, Icon: icons.Indicators, Tip: Tip{Name: "Indicators"}}
	labelled := &Button{Kind: Bar, Label: "Go to", Tip: Tip{Name: "Go to a date"}}
	w := row(t, 1, &Host{}, nil, b, labelled)
	if r, ok := w.FindButton("Indicators"); !ok || r != (image.Rectangle{Min: image.Pt(20, 10), Max: image.Pt(20, 10).Add(b.size)}) {
		t.Errorf("the icon's button is at %v (%v)", r, ok)
	}
	if _, ok := w.FindButton("Go to"); !ok {
		t.Error("a button with a label isn't found by it")
	}
	if _, ok := w.FindButton("Go to a date"); ok {
		t.Error("a button with a label is found by its tip")
	}
}

func TestTipIsZero(t *testing.T) {
	if !(Tip{}).IsZero() || (Tip{Name: "x"}).IsZero() || (Tip{Desc: "x"}).IsZero() || (Tip{Keys: altT}).IsZero() {
		t.Error("IsZero")
	}
}

// A window with tooltips on its buttons allocates nothing for them in a frame without the pointer on one: no
// more than the same window whose button has no tooltip, which is what kittest's window and Gio's router
// allocate for a button. With a tooltip showing, a frame shapes no text anew and doesn't read the frame a
// second time to find the button: it allocates 3 more, measured, for the card that is drawn above the rest.
func TestTooltipsCostNothingAtRest(t *testing.T) {
	plain := row(t, 1, &Host{}, nil, &Button{Kind: Bar, Icon: icons.Indicators})
	for range 3 {
		plain.Frame()
	}
	base := testing.AllocsPerRun(20, plain.Frame)

	h := &Host{}
	a := &Button{Kind: Bar, Icon: icons.Indicators, Tip: Tip{Name: "Indicators", Keys: altT, Desc: "Lines worked out from the prices."}}
	w := row(t, 1, h, nil, a)
	for range 3 {
		w.Frame()
	}
	if n := testing.AllocsPerRun(20, w.Frame); n > base {
		t.Errorf("%v allocations for a frame at rest, %v without the tooltip", n, base)
	}
	show(w, 30, 20)
	w.Advance(time.Second)
	for range 3 {
		w.Frame()
	}
	if _, ok := w.Find("Indicators"); !ok {
		t.Fatal("no tooltip")
	}
	if n := testing.AllocsPerRun(20, w.Frame); n > base+3 {
		t.Errorf("%v allocations for a frame with a tooltip, %v without", n, base)
	}
}

// Typing in a field hides the tooltip of the button the pointer rests on, as every key does, and so does a
// key that only moves the caret.
func TestTypingHidesTheTooltip(t *testing.T) {
	h := &Host{GOOS: "darwin"}
	var fs FocusSet
	th := NewTheme(theme.Dark, shaper)
	th.Host = h
	b := &Button{Kind: Bar, Label: "Indicators", Tip: Tip{Name: "Indicators, metrics"}}
	f := &TextField{Width: 160}
	w := kittest.New(t, image.Pt(400, 300), 1, func(gtx layout.Context) {
		bgtx := gtx
		bgtx.Constraints.Min = image.Point{}
		off := op.Offset(image.Pt(20, 10)).Push(gtx.Ops)
		b.Layout(bgtx, th)
		off.Pop()
		off = op.Offset(image.Pt(20, 100)).Push(gtx.Ops)
		f.Layout(bgtx, th, &fs)
		off.Pop()
		h.Layout(gtx, th)
	})
	shown := func() bool { _, ok := w.Find("Indicators, metrics"); return ok }
	w.Click(40, 110)
	for _, tc := range []struct {
		name string
		key  func()
	}{
		{"a letter", func() { w.Type("a") }},
		{"Left", func() { w.Press(key.NameLeftArrow, 0) }},
		{"Enter", func() { w.Press(key.NameReturn, 0) }},
	} {
		w.Move(200, 250)
		w.Advance(time.Second)
		show(w, 30, 20)
		if !shown() {
			t.Fatalf("no tooltip before %s", tc.name)
		}
		tc.key()
		if shown() {
			t.Errorf("the tooltip is there after %s in the field", tc.name)
		}
	}
	if f.Text() != "a" {
		t.Errorf("the field has %q", f.Text())
	}
}

// Tab hides the tooltip, as a key does: the focus goes to a button or a field without either of them
// seeing a key.
func TestTabHidesTheTooltip(t *testing.T) {
	h := &Host{GOOS: "darwin"}
	var fs FocusSet
	th := NewTheme(theme.Dark, shaper)
	th.Host = h
	a := &Button{Kind: Bar, Label: "Indicators", Tip: Tip{Name: "Indicators and more"}}
	b := &Button{Kind: Bar, Label: "Other"}
	field := &TextField{Width: 100}
	w := kittest.New(t, image.Pt(600, 300), 1, func(gtx layout.Context) {
		bgtx := gtx
		bgtx.Constraints.Min = image.Point{}
		x := 10
		for _, widget := range []layout.Widget{
			func(gtx layout.Context) layout.Dimensions { return a.Layout(gtx, th) },
			func(gtx layout.Context) layout.Dimensions { return field.Layout(gtx, th, &fs) },
			func(gtx layout.Context) layout.Dimensions { return b.Layout(gtx, th) },
		} {
			off := op.Offset(image.Pt(x, 10)).Push(gtx.Ops)
			x += widget(bgtx).Size.X + 10
			off.Pop()
		}
		h.Layout(gtx, th)
	})
	shown := func() bool {
		_, ok := w.Find("Indicators and more")
		return ok
	}
	for _, to := range []string{"its own button", "a field", "another button"} {
		w.Move(300, 200)
		w.Advance(time.Second)
		show(w, 30, 20)
		if !shown() {
			t.Fatalf("before Tab to %s: no tooltip", to)
		}
		w.Press(key.NameTab, 0)
		w.Advance(time.Second)
		if shown() {
			t.Errorf("the tooltip is there after Tab to %s", to)
		}
	}
	if !b.focused {
		t.Error("the third Tab isn't at the last button")
	}
}

// While a tooltip shows, the frame isn't read again to find its button: it is found when the tooltip comes,
// and again when the window has another size.
func TestTooltipLooksForItsButtonOnce(t *testing.T) {
	h := &Host{GOOS: "darwin"}
	b := &Button{Kind: Bar, Icon: icons.Indicators, Tip: Tip{Name: "Indicators"}}
	w, _ := tipWindow(t, 1, h, image.Pt(100, 10), b)
	show(w, 110, 20)
	w.Advance(time.Second)
	at := tipRect(t, w, 1, "Indicators", "")
	lookups := h.lookups
	if lookups == 0 {
		t.Fatal("the button was never looked for")
	}
	for range 10 {
		w.Frame() // as for live prices
	}
	if h.lookups != lookups || tipRect(t, w, 1, "Indicators", "") != at {
		t.Errorf("%d lookups in 10 frames with a tooltip", h.lookups-lookups)
	}
	w.Resize(image.Pt(500, 300))
	if h.lookups != lookups+1 {
		t.Errorf("%d lookups after the window got another size", h.lookups-lookups)
	}
}

// A tip's Gap puts it that far from what it is for, in place of the usual 4 dp: the selected drawing's
// toolbar has its tooltips 2 dp over the card (measured on 2026-12-09).
func TestATipsGap(t *testing.T) {
	h := &Host{}
	th := NewTheme(theme.Dark, shaper)
	th.Host = h
	b := &Button{Kind: Bar, Label: "B", Tip: Tip{Name: "Two over it", Side: Above, Gap: 2}}
	w := kittest.New(t, image.Pt(400, 200), 1, func(gtx layout.Context) {
		bgtx := gtx
		bgtx.Constraints.Min = image.Point{}
		off := op.Offset(image.Pt(100, 100)).Push(gtx.Ops)
		b.Layout(bgtx, th)
		off.Pop()
		h.Layout(gtx, th)
	})
	show(w, 110, 110)
	if r := tipRect(t, w, 1, "Two over it", ""); r.Max.Y != 100-2 {
		t.Errorf("the tooltip ends at %d, want 98", r.Max.Y)
	}
}
