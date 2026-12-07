package kittest

import (
	"image"
	"testing"
	"time"

	"gioui.org/f32"
	"gioui.org/font"
	"gioui.org/io/event"
	"gioui.org/io/key"
	"gioui.org/io/pointer"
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
	w.Frame()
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
			gtx.Execute(key.FocusCmd{Tag: &fields[0]}) // its event is still to come when Tab is pressed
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
