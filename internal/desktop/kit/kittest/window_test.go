package kittest

import (
	"image"
	"slices"
	"testing"
	"time"

	"gioui.org/f32"
	"gioui.org/font"
	"gioui.org/io/event"
	"gioui.org/io/key"
	"gioui.org/io/pointer"
	"gioui.org/io/semantic"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/text"
	"gioui.org/unit"
	"gioui.org/widget"

	"tradecraft/internal/desktop/fonts"
)

var shaper = text.NewShaper(text.NoSystemFonts(), text.WithCollection(fonts.Collection()))

// at lays w out with exactly r's size at its place.
func at(gtx layout.Context, r image.Rectangle, w layout.Widget) {
	defer op.Offset(r.Min).Push(gtx.Ops).Pop()
	gtx.Constraints = layout.Exact(r.Size())
	w(gtx)
}

func layoutEditor(gtx layout.Context, e *widget.Editor, r image.Rectangle) {
	at(gtx, r, func(gtx layout.Context) layout.Dimensions {
		return e.Layout(gtx, shaper, font.Font{Typeface: fonts.Typeface}, 13, op.CallOp{}, op.CallOp{})
	})
}

func TestNewLaysOutOneFrame(t *testing.T) {
	var got []layout.Context
	w := New(t, image.Pt(400, 300), 2, func(gtx layout.Context) { got = append(got, gtx) })
	if len(got) != 1 {
		t.Fatalf("%d frames, want 1", len(got))
	}
	gtx := got[0]
	if gtx.Constraints != layout.Exact(image.Pt(400, 300)) || gtx.Metric != (unit.Metric{PxPerDp: 2, PxPerSp: 2}) || !gtx.Enabled() {
		t.Errorf("constraints %v, metric %v, enabled %v", gtx.Constraints, gtx.Metric, gtx.Enabled())
	}
	if gtx.Ops != w.Ops() || !gtx.Now.Equal(w.Now()) {
		t.Error("the frame had other ops or another time than the window")
	}
	w.Resize(image.Pt(200, 100))
	if len(got) != 2 || got[1].Constraints != layout.Exact(image.Pt(200, 100)) {
		t.Errorf("after Resize: %d frames, constraints %v", len(got), got[len(got)-1].Constraints)
	}
}

func TestClickReachesAClickable(t *testing.T) {
	var btn widget.Clickable
	clicks := 0
	w := New(t, image.Pt(200, 100), 1, func(gtx layout.Context) {
		for btn.Clicked(gtx) {
			clicks++
		}
		at(gtx, image.Rect(10, 10, 110, 50), func(gtx layout.Context) layout.Dimensions {
			return btn.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				pointer.CursorPointer.Add(gtx.Ops)
				return layout.Dimensions{Size: gtx.Constraints.Min}
			})
		})
	})
	w.Click(50, 30)
	if clicks != 1 {
		t.Fatalf("%d clicks, want 1", clicks)
	}
	w.Click(150, 30) // beside it
	if clicks != 1 || btn.Hovered() || w.Cursor() != pointer.CursorDefault {
		t.Fatalf("beside the button: %d clicks, hovered %v, cursor %v", clicks, btn.Hovered(), w.Cursor())
	}
	w.Move(50, 30)
	if !btn.Hovered() || w.Cursor() != pointer.CursorPointer {
		t.Fatalf("over the button: hovered %v, cursor %v", btn.Hovered(), w.Cursor())
	}
}

// Two clicks are a double click unless time passes between them.
func TestClicksHaveTheWindowsTime(t *testing.T) {
	var btn widget.Clickable
	var last int
	w := New(t, image.Pt(100, 100), 1, func(gtx layout.Context) {
		for {
			c, ok := btn.Update(gtx)
			if !ok {
				break
			}
			last = c.NumClicks
		}
		btn.Layout(gtx, func(gtx layout.Context) layout.Dimensions { return layout.Dimensions{Size: gtx.Constraints.Min} })
	})
	w.Click(5, 5)
	w.Click(5, 5)
	if last != 2 {
		t.Errorf("at once: click %d, want 2", last)
	}
	w.Advance(time.Second)
	w.Click(5, 5)
	if last != 1 {
		t.Errorf("a second later: click %d, want 1", last)
	}
}

func TestDragAndScroll(t *testing.T) {
	tag := new(int)
	var got []pointer.Event
	w := New(t, image.Pt(200, 200), 1, func(gtx layout.Context) {
		for {
			e, ok := gtx.Event(pointer.Filter{
				Target: tag, Kinds: pointer.Press | pointer.Drag | pointer.Release | pointer.Scroll,
				ScrollX: pointer.ScrollRange{Min: -100, Max: 100}, ScrollY: pointer.ScrollRange{Min: -100, Max: 100},
			})
			if !ok {
				break
			}
			got = append(got, e.(pointer.Event))
		}
		defer clip.Rect{Max: gtx.Constraints.Max}.Push(gtx.Ops).Pop()
		event.Op(gtx.Ops, tag)
	})
	w.Drag(10, 20, 110, 60, 2)
	w.Scroll(30, 40, -5, 25)
	want := []struct {
		kind     pointer.Kind
		pos, scr f32.Point
	}{
		{pointer.Press, f32.Pt(10, 20), f32.Point{}},
		{pointer.Drag, f32.Pt(60, 40), f32.Point{}},
		{pointer.Drag, f32.Pt(110, 60), f32.Point{}},
		{pointer.Release, f32.Pt(110, 60), f32.Point{}},
		{pointer.Scroll, f32.Pt(30, 40), f32.Pt(-5, 25)},
	}
	if w.Frames() != 1+len(want) {
		t.Errorf("%d frames for %d events and the first one", w.Frames(), len(want))
	}
	if len(got) != len(want) {
		t.Fatalf("%d events, want %d: %v", len(got), len(want), got)
	}
	for i, w := range want {
		if e := got[i]; e.Kind != w.kind || e.Position != w.pos || e.Scroll != w.scr {
			t.Errorf("event %d: %v at %v by %v, want %v at %v by %v", i, e.Kind, e.Position, e.Scroll, w.kind, w.pos, w.scr)
		}
	}
}

func TestTypeReachesTheFocusedEditor(t *testing.T) {
	e := widget.Editor{SingleLine: true}
	focus := true
	w := New(t, image.Pt(200, 100), 1, func(gtx layout.Context) {
		if focus {
			gtx.Execute(key.FocusCmd{Tag: &e})
			focus = false
		}
		layoutEditor(gtx, &e, image.Rect(0, 0, 200, 30))
	})
	w.Type("ab")
	if e.Text() != "ab" {
		t.Fatalf("the text is %q, want ab", e.Text())
	}
	w.Type("ü")
	w.Type("d") // after what was typed before
	if e.Text() != "abüd" {
		t.Fatalf("the text is %q, want abüd", e.Text())
	}
	w.Press(key.NameDeleteBackward, 0)
	w.Press(key.NameLeftArrow, key.ModShift)
	w.Type("c") // over the selection
	if e.Text() != "abc" {
		t.Fatalf("the text is %q, want abc", e.Text())
	}
}

func TestTabMovesTheFocus(t *testing.T) {
	var fields [2]widget.Editor
	var focused [2]bool
	first := true
	w := New(t, image.Pt(200, 100), 1, func(gtx layout.Context) {
		for i := range fields {
			focused[i] = gtx.Focused(&fields[i])
			layoutEditor(gtx, &fields[i], image.Rect(0, 40*i, 200, 40*i+30))
		}
		if first {
			gtx.Execute(key.FocusCmd{Tag: &fields[0]}) // its event comes with a second frame
			first = false
		}
	})
	for i, tc := range []struct {
		mods key.Modifiers
		want [2]bool
	}{{0, [2]bool{false, true}}, {key.ModShift, [2]bool{true, false}}, {0, [2]bool{false, true}}} {
		if w.Press(key.NameTab, tc.mods); focused != tc.want {
			t.Errorf("Tab %d: focused %v, want %v", i+1, focused, tc.want)
		}
	}
}

func TestPressReachesAKeyFilter(t *testing.T) {
	var got []key.Event
	w := New(t, image.Pt(100, 100), 1, func(gtx layout.Context) {
		for {
			e, ok := gtx.Event(key.Filter{Name: "T", Required: key.ModAlt})
			if !ok {
				break
			}
			got = append(got, e.(key.Event))
		}
	})
	w.Press("T", 0)
	w.Press("T", key.ModAlt)
	if len(got) != 2 || got[0].State != key.Press || got[1].State != key.Release || got[0].Modifiers != key.ModAlt {
		t.Fatalf("got %v, want a press and a release with Alt", got)
	}
	if w.Frames() != 3 {
		t.Errorf("%d frames, want one for each event that the filter lets through and the first", w.Frames())
	}
}

// With Cmd there is no release.
func TestShortcutIsOneFrame(t *testing.T) {
	var got []key.Event
	w := New(t, image.Pt(100, 100), 1, func(gtx layout.Context) {
		for {
			e, ok := gtx.Event(key.Filter{Name: "K", Required: key.ModShortcut, Optional: key.ModShift})
			if !ok {
				break
			}
			got = append(got, e.(key.Event))
		}
	})
	for i, mods := range []key.Modifiers{key.ModShortcut, key.ModShortcut | key.ModShift} {
		if w.Press("K", mods); len(got) != i+1 || got[i].State != key.Press || w.Frames() != i+2 {
			t.Errorf("after %d shortcuts: %v in %d frames", i+1, got, w.Frames()-1)
		}
	}
}

// What nothing asked for leads to no frame: a widget that forgets to ask for one isn't drawn.
func TestNoFrameWithoutAReason(t *testing.T) {
	var btn widget.Clickable
	w := New(t, image.Pt(200, 100), 1, func(gtx layout.Context) {
		at(gtx, image.Rect(10, 10, 110, 50), func(gtx layout.Context) layout.Dimensions {
			return btn.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				return layout.Dimensions{Size: gtx.Constraints.Min}
			})
		})
	})
	for _, tc := range []struct {
		name   string
		do     func()
		frames int
	}{
		{"a key", func() { w.Press("A", 0) }, 0},
		{"text without a field", func() { w.Type("a") }, 0},
		{"time", func() { w.Advance(time.Hour) }, 0},
		{"a move beside the button", func() { w.Move(150, 80) }, 0},
		{"a click there", func() { w.Click(160, 80) }, 0},
		{"a move onto the button", func() { w.Move(50, 30) }, 1},
		{"a move on it", func() { w.Move(60, 30) }, 0},
		{"the wheel on it", func() { w.Scroll(60, 30, 0, 10) }, 0},
		{"a move away", func() { w.Move(150, 80) }, 1},
		{"a frame", w.Frame, 1},
		{"another size", func() { w.Resize(image.Pt(300, 100)) }, 1},
	} {
		before := w.Frames()
		if tc.do(); w.Frames()-before != tc.frames {
			t.Errorf("%s: %d frames, want %d", tc.name, w.Frames()-before, tc.frames)
		}
	}
}

// A frame that asks for another one at once gets it before the next event. Events that are sent together
// have one frame.
func TestFramesFollowEachOther(t *testing.T) {
	tag := new(int)
	again, events := 0, 0
	w := New(t, image.Pt(100, 100), 1, func(gtx layout.Context) {
		for {
			e, ok := gtx.Event(key.Filter{Name: "A"})
			if !ok {
				break
			}
			if events++; e.(key.Event).State == key.Press {
				again = 2
			}
		}
		if again > 0 {
			again--
			gtx.Execute(op.InvalidateCmd{})
		}
		event.Op(gtx.Ops, tag)
	})
	w.Press("A", 0)
	if w.Frames() != 1+3+1 || events != 2 {
		t.Errorf("%d events in %d frames, want the first, 3 for the press and 1 for the release", events, w.Frames())
	}
	if at, ok := w.Wakeup(); ok {
		t.Errorf("another frame at %v", at)
	}
	w.Send(key.Event{Name: "A", State: key.Release}, key.Event{Name: "A", State: key.Release})
	if w.Frames() != 6 || events != 4 {
		t.Errorf("%d events in %d frames, want 4 in 6", events, w.Frames())
	}
}

// When the window gets smaller, the focused field is scrolled into what is left, as in Gio's window. One
// that isn't laid out any more would lose the focus.
func TestShrinkingKeepsTheFocusInView(t *testing.T) {
	const rowH, focused = 40, 6
	var fields [20]widget.Editor
	list := layout.List{Axis: layout.Vertical}
	has := false
	w := New(t, image.Pt(200, 400), 1, func(gtx layout.Context) {
		has = gtx.Focused(&fields[focused])
		list.Layout(gtx, len(fields), func(gtx layout.Context, i int) layout.Dimensions {
			gtx.Constraints = layout.Exact(image.Pt(200, rowH))
			return fields[i].Layout(gtx, shaper, font.Font{Typeface: fonts.Typeface}, 13, op.CallOp{}, op.CallOp{})
		})
	})
	w.Click(20, focused*rowH+10)
	if !has {
		t.Fatal("the click didn't focus the field")
	}
	w.Resize(image.Pt(200, 160))
	w.Frame()
	top := list.Position.First*rowH + list.Position.Offset
	if !has || focused*rowH < top || (focused+1)*rowH > top+160 {
		t.Errorf("focused: %v. The list shows %d to %d, and the field is at %d", has, top, top+160, focused*rowH)
	}
}

func TestTexts(t *testing.T) {
	label := func(gtx layout.Context, s string, r image.Rectangle) {
		at(gtx, r, func(gtx layout.Context) layout.Dimensions {
			return widget.Label{}.Layout(gtx, shaper, font.Font{Typeface: fonts.Typeface}, 13, s, op.CallOp{})
		})
	}
	second := true
	w := New(t, image.Pt(200, 100), 1, func(gtx layout.Context) {
		m := op.Record(gtx.Ops)
		label(gtx, "on top", image.Rect(5, 5, 60, 25))
		op.Defer(gtx.Ops, m.Stop())
		label(gtx, "outside", image.Rect(10, 120, 100, 140))
		defer clip.Rect{Max: gtx.Constraints.Max}.Push(gtx.Ops).Pop()
		semantic.LabelOp("a group").Add(gtx.Ops)
		label(gtx, "first", image.Rect(10, 20, 100, 40))
		if second {
			label(gtx, "second", image.Rect(10, 50, 100, 70))
		}
	})
	texts := func() (s []string) {
		for _, t := range w.Texts() {
			s = append(s, t.Text)
		}
		return s
	}
	if got, want := texts(), []string{"a group", "first", "second", "on top"}; !slices.Equal(got, want) {
		t.Errorf("the texts are %q, want %q", got, want)
	}
	if r, ok := w.Find("second"); !ok || r != image.Rect(10, 50, 100, 70) {
		t.Errorf("second is at %v, %v", r, ok)
	}
	if r, ok := w.Find("outside"); ok {
		t.Errorf("found what is outside the window at %v", r)
	}
	second = false
	w.Frame()
	if r, ok := w.Find("second"); ok {
		t.Errorf("found what isn't drawn any more at %v", r)
	}
}

func TestAdvanceAndWakeup(t *testing.T) {
	var now time.Time
	ask := true
	w := New(t, image.Pt(100, 100), 1, func(gtx layout.Context) {
		now = gtx.Now
		if ask {
			gtx.Execute(op.InvalidateCmd{At: gtx.Now.Add(time.Second)})
		}
	})
	first := now
	for range 2 { // asking doesn't use it up
		if at, ok := w.Wakeup(); !ok || !at.Equal(first.Add(time.Second)) {
			t.Fatalf("wakeup at %v, %v, want a second after %v", at, ok, first)
		}
	}
	ask = false
	w.Advance(time.Second)
	if !now.Equal(first.Add(time.Second)) {
		t.Fatalf("the frame's time is %v, want a second after %v", now, first)
	}
	if at, ok := w.Wakeup(); ok {
		t.Fatalf("wakeup at %v after a frame that didn't ask for one", at)
	}
}

// Each frame that was asked for in the time that passes is laid out at its own time.
func TestAdvanceStopsAtEachWakeup(t *testing.T) {
	var at []time.Duration
	left := 4
	w := New(t, image.Pt(100, 100), 1, func(gtx layout.Context) {
		at = append(at, gtx.Now.Sub(start))
		if left--; left > 0 {
			gtx.Execute(op.InvalidateCmd{At: gtx.Now.Add(300 * time.Millisecond)})
		}
	})
	w.Advance(299 * time.Millisecond)
	if len(at) != 1 {
		t.Fatalf("frames at %v before one is due", at)
	}
	w.Advance(701 * time.Millisecond)
	if want := []time.Duration{0, 300 * time.Millisecond, 600 * time.Millisecond, 900 * time.Millisecond}; !slices.Equal(at, want) {
		t.Errorf("frames at %v, want %v", at, want)
	}
	if got := w.Now().Sub(start); got != time.Second {
		t.Errorf("it is %v, want 1s", got)
	}
}

// pressesOn lays out a window whose whole area records its presses and releases.
func pressesOn(t *testing.T) (*Window, *[]pointer.Event) {
	tag := new(int)
	got := new([]pointer.Event)
	w := New(t, image.Pt(200, 200), 1, func(gtx layout.Context) {
		for {
			e, ok := gtx.Event(pointer.Filter{Target: tag, Kinds: pointer.Press | pointer.Release})
			if !ok {
				break
			}
			*got = append(*got, e.(pointer.Event))
		}
		defer clip.Rect{Max: gtx.Constraints.Max}.Push(gtx.Ops).Pop()
		event.Op(gtx.Ops, tag)
	})
	return w, got
}

func TestRightClickSendsTheSecondaryButton(t *testing.T) {
	w, got := pressesOn(t)
	w.RightClick(30, 40)
	if len(*got) != 2 || (*got)[0].Buttons != pointer.ButtonSecondary || (*got)[0].Position != f32.Pt(30, 40) || (*got)[1].Kind != pointer.Release {
		t.Errorf("the events are %v", *got)
	}
	*got = nil
	w.ClickWith(50, 60, key.ModShift|key.ModShortcut)
	if len(*got) != 2 || (*got)[0].Buttons != pointer.ButtonPrimary || (*got)[0].Modifiers != key.ModShift|key.ModShortcut {
		t.Errorf("ClickWith's events are %v", *got)
	}
}

func TestLongPressHoldsForItsTime(t *testing.T) {
	w, got := pressesOn(t)
	before := w.Now()
	w.LongPress(10, 10, 600*time.Millisecond)
	if len(*got) != 2 || (*got)[0].Source != pointer.Touch || (*got)[1].Time-(*got)[0].Time != 600*time.Millisecond {
		t.Errorf("the events are %v", *got)
	}
	if w.Now().Sub(before) != 600*time.Millisecond {
		t.Errorf("the window's clock went on by %v", w.Now().Sub(before))
	}
}
