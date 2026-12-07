package kit

import (
	"image"
	"slices"
	"strings"
	"testing"
	"time"

	"gioui.org/f32"
	"gioui.org/io/event"
	"gioui.org/io/input"
	"gioui.org/io/key"
	"gioui.org/io/pointer"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/unit"

	"tradecraft/internal/desktop/kit/kittest"
	"tradecraft/internal/desktop/theme"
)

// form is a window of 400 × 300 with fields, each 200 dp wide and 40 dp below the one before, the first at
// (20, 10). As the shell does, it reads a shortcut and the letters first, and only while nobody is typing.
type form struct {
	*kittest.Window
	fs     FocusSet
	fields []*TextField
	before func(gtx layout.Context) // once, at the start of the next frame
	after  func(gtx layout.Context) // once, after the fields of the next frame
	keys   string                   // what the window's own filters got
	typing bool                     // at the start of the last frame
}

func newForm(t *testing.T, scale float32, fields ...*TextField) *form {
	w := &form{fields: fields}
	th := NewTheme(theme.Dark, shaper)
	once := func(gtx layout.Context, fn *func(gtx layout.Context)) {
		if f := *fn; f != nil {
			*fn = nil
			f(gtx)
		}
	}
	w.Window = kittest.New(t, image.Pt(400, 300), scale, func(gtx layout.Context) {
		once(gtx, &w.before)
		w.typing = w.fs.Typing(gtx)
		for !w.typing {
			ev, ok := gtx.Event(key.Filter{Name: "L", Required: key.ModAlt}, key.Filter{Optional: key.ModShift})
			if !ok {
				break
			}
			if e, ok := ev.(key.Event); ok && e.State == key.Press {
				w.keys += e.Modifiers.String() + string(e.Name) + " "
			}
		}
		for i, f := range w.fields {
			at := op.Offset(image.Pt(gtx.Dp(20), gtx.Dp(unit.Dp(10+40*i)))).Push(gtx.Ops)
			fgtx := gtx
			fgtx.Constraints = layout.Constraints{Max: image.Pt(gtx.Dp(200), gtx.Constraints.Max.Y)}
			f.Layout(fgtx, th, &w.fs)
			at.Pop()
		}
		once(gtx, &w.after)
	})
	return w
}

// do runs fn at the start of a frame.
func (w *form) do(fn func(gtx layout.Context)) {
	w.before = fn
	w.Frame()
}

// ask is what a method that takes a context says, asked at the start of a frame.
func (w *form) ask(fn func(gtx layout.Context) bool) (got bool) {
	w.do(func(gtx layout.Context) { got = fn(gtx) })
	return got
}

func TestTypingGoesToTheField(t *testing.T) {
	var f TextField
	w := newForm(t, 1, &f)
	w.Type("no")
	if f.Text() != "" {
		t.Fatalf("a field without the focus got %q", f.Text())
	}
	w.do(f.Focus)
	if !w.ask(f.Focused) || w.ask(f.Changed) {
		t.Fatal("the field isn't focused, or says it has changed")
	}
	w.Type("eth")
	if f.Text() != "eth" {
		t.Errorf("the text is %q", f.Text())
	}
	if !w.ask(f.Changed) || w.ask(f.Changed) {
		t.Error("Changed isn't true once")
	}
	w.Press(key.NameDeleteBackward, 0)
	if f.Text() != "et" || !w.ask(f.Changed) {
		t.Errorf("after Backspace the text is %q", f.Text())
	}
	w.Press(key.NameLeftArrow, 0)
	if w.ask(f.Changed) {
		t.Error("moving the caret changed the text")
	}
	w.do(func(layout.Context) { f.SetText("btc") })
	if f.Text() != "btc" || w.ask(f.Changed) {
		t.Errorf("after SetText the text is %q, or Changed is true", f.Text())
	}
	w.Type("usdt")
	if f.Text() != "btcusdt" {
		t.Errorf("SetText didn't leave the caret at the end: %q", f.Text())
	}
}

func TestSubmit(t *testing.T) {
	for _, tc := range []struct {
		name string
		key  key.Name
		mods key.Modifiers
	}{{"Return", key.NameReturn, 0}, {"Enter", key.NameEnter, 0}, {"Shift and Return", key.NameReturn, key.ModShift}} {
		f, other := TextField{}, TextField{}
		w := newForm(t, 1, &f, &other)
		submitted := func(f *TextField) (text string, ok bool) {
			w.do(func(gtx layout.Context) { text, ok = f.Submitted(gtx) })
			return text, ok
		}
		w.do(f.Focus)
		w.Type("2h")
		if _, ok := submitted(&f); ok {
			t.Errorf("%s: submitted before it", tc.name)
		}
		w.Press(tc.key, tc.mods)
		if _, ok := submitted(&other); ok {
			t.Errorf("%s: the other field was submitted", tc.name)
		}
		if text, ok := submitted(&f); !ok || text != "2h" {
			t.Errorf("%s: %q, %v", tc.name, text, ok)
		}
		if _, ok := submitted(&f); ok {
			t.Errorf("%s: submitted twice", tc.name)
		}
		if !w.ask(f.Focused) || f.Text() != "2h" {
			t.Errorf("%s: the field lost its focus or its text, which is %q", tc.name, f.Text())
		}
	}
}

// Enter that comes with the last letters before a frame submits them too.
func TestSubmitHasTheLettersBeforeIt(t *testing.T) {
	for _, mods := range []key.Modifiers{0, key.ModShift} {
		var f TextField
		w := newForm(t, 1, &f)
		w.do(f.Focus)
		w.Send(
			key.EditEvent{Text: "4"}, key.SelectionEvent{Start: 1, End: 1},
			key.EditEvent{Range: key.Range{Start: 1, End: 1}, Text: "h"}, key.SelectionEvent{Start: 2, End: 2},
			key.Event{Name: key.NameReturn, Modifiers: mods, State: key.Press},
		)
		w.do(func(gtx layout.Context) {
			if text, ok := f.Submitted(gtx); !ok || text != "4h" {
				t.Errorf("with %v: %q, %v", mods, text, ok)
			}
		})
	}
}

func TestPlaceholder(t *testing.T) {
	f := TextField{Placeholder: "BTC, AAPL"}
	w := newForm(t, 1, &f)
	at, ok := w.Find("BTC, AAPL")
	if !ok || at.Min.X != 28 || !at.In(image.Rect(20, 10, 220, 38)) {
		t.Errorf("the placeholder is at %v, %v", at, ok)
	}
	w.do(f.Focus)
	if _, ok := w.Find("BTC, AAPL"); !ok {
		t.Error("the placeholder goes when the empty field gets the focus")
	}
	w.Type("e")
	if _, ok := w.Find("BTC, AAPL"); ok {
		t.Error("the placeholder is under the text")
	}
	w.Press(key.NameDeleteBackward, 0)
	if _, ok := w.Find("BTC, AAPL"); !ok {
		t.Error("the placeholder doesn't come back")
	}
	f.Centered = true
	w.Frame()
	if at, _ := w.Find("BTC, AAPL"); at.Min.X-20 < 220-at.Max.X-1 || at.Min.X-20 > 220-at.Max.X+1 {
		t.Errorf("centred, the placeholder is at %v in a field from 20 to 220", at)
	}
}

func TestFieldSizes(t *testing.T) {
	th := NewTheme(theme.Dark, shaper)
	for _, tc := range []struct {
		name string
		f    TextField
		cons layout.Constraints
		want image.Point
	}{
		{"as wide as there is room", TextField{}, layout.Constraints{Max: image.Pt(300, 500)}, image.Pt(300, 28)},
		{"big", TextField{Big: true}, layout.Constraints{Max: image.Pt(300, 500)}, image.Pt(300, 38)},
		{"with a width", TextField{Width: 46}, layout.Constraints{Max: image.Pt(300, 500)}, image.Pt(46, 28)},
		{"with more than there is", TextField{Width: 400}, layout.Constraints{Max: image.Pt(300, 500)}, image.Pt(300, 28)},
		{"with less than it must have", TextField{Width: 46}, layout.Constraints{Min: image.Pt(80, 0), Max: image.Pt(300, 500)}, image.Pt(80, 28)},
		{"without room", TextField{Placeholder: "7m"}, layout.Constraints{Max: image.Pt(5, 500)}, image.Pt(5, 28)},
	} {
		for _, scale := range []int{1, 2} {
			var fs FocusSet
			gtx := testContext(image.Point{}, float32(scale))
			gtx.Constraints = layout.Constraints{Min: tc.cons.Min.Mul(scale), Max: tc.cons.Max.Mul(scale)}
			f := TextField{Placeholder: tc.f.Placeholder, Big: tc.f.Big, Width: tc.f.Width}
			if got := f.Layout(gtx, th, &fs).Size; got != tc.want.Mul(scale) {
				t.Errorf("%s at %dx: %v, want %v", tc.name, scale, got, tc.want.Mul(scale))
			}
		}
	}
}

func TestFocusSelectsAll(t *testing.T) {
	var f TextField
	f.SetText("BTC")
	w := newForm(t, 1, &f)
	w.do(f.Focus)
	w.Type("E")
	if f.Text() != "E" {
		t.Errorf("the text is %q", f.Text())
	}
	// A field that has the focus already keeps its caret, so Focus may be called in every frame.
	w.do(f.Focus)
	w.Type("TH")
	if f.Text() != "ETH" {
		t.Errorf("after a second Focus the text is %q", f.Text())
	}
}

// The focus comes after the frame when the field has read its events before Focus, or was laid out before
// it. It also comes if the field is only laid out in the next frame.
func TestFocusComesWheneverItIsAskedFor(t *testing.T) {
	for _, tc := range []struct {
		name string
		ask  func(w *form, f *TextField)
	}{
		{"after Changed", func(w *form, f *TextField) {
			w.do(func(gtx layout.Context) { f.Changed(gtx); f.Focus(gtx) })
		}},
		{"after Layout", func(w *form, f *TextField) { w.after = f.Focus; w.Frame() }},
		{"a frame before Layout", func(w *form, f *TextField) {
			fields := w.fields
			w.fields = nil
			w.do(f.Focus)
			w.fields = fields
			w.Frame()
		}},
		{"from another field", func(w *form, f *TextField) {
			w.do(w.fields[0].Focus)
			w.after = f.Focus
			w.Frame()
		}},
	} {
		var other, f TextField
		f.SetText("BTC")
		w := newForm(t, 1, &other, &f)
		tc.ask(w, &f)
		if !w.ask(f.Focused) || !w.ask(w.fs.Typing) {
			t.Errorf("%s: the field isn't focused", tc.name)
		}
		w.Type("E")
		if f.Text() != "E" {
			t.Errorf("%s: the text is %q", tc.name, f.Text())
		}
	}
}

func TestInsertBeforeFocusKeepsTheText(t *testing.T) {
	var f TextField
	w := newForm(t, 1, &f)
	w.do(func(gtx layout.Context) {
		f.SetText("E")
		f.Focus(gtx)
		f.Insert("T")
		if !f.Changed(gtx) {
			t.Error("what is inserted is typed, but Changed is false")
		}
	})
	w.Type("H")
	if f.Text() != "ETH" {
		t.Errorf("the text is %q", f.Text())
	}
	// At the caret once the field has the focus, and at the end again after that.
	w.Press(key.NameHome, 0)
	w.do(func(layout.Context) { f.Insert("1") })
	w.Press(key.NameEscape, 0)
	w.do(func(layout.Context) { f.Insert("2") })
	if f.Text() != "1ETH2" {
		t.Errorf("the text is %q", f.Text())
	}
}

// A letter that comes right after the frame that asked for the focus, before the next one, is where it
// belongs: the window takes its place from what the frame before told it.
func TestALetterBeforeTheNextFrame(t *testing.T) {
	th := NewTheme(theme.Dark, shaper)
	for _, tc := range []struct {
		name        string
		read, drawn bool // when Focus is called, the field has read its events, or has been laid out
		insert      string
		want        string
	}{
		{name: "at once", want: "H"},
		{name: "at once, with letters", insert: "T", want: "ETH"},
		{name: "put off", read: true, want: "H"},
		{name: "put off, with letters", read: true, insert: "T", want: "ETH"},
		{name: "after Layout", drawn: true, want: "H"},
	} {
		var router input.Router
		var ops op.Ops
		var fs FocusSet
		var f TextField
		f.SetText("E")
		frame := func(start, end func(gtx layout.Context)) {
			ops.Reset()
			gtx := layout.Context{
				Ops: &ops, Constraints: layout.Constraints{Max: image.Pt(200, 200)}, Source: router.Source(),
				Metric: unit.Metric{PxPerDp: 1, PxPerSp: 1},
			}
			if start != nil {
				start(gtx)
			}
			f.Layout(gtx, th, &fs)
			if end != nil {
				end(gtx)
			}
			router.Frame(&ops)
		}
		frame(nil, nil)
		focus := func(gtx layout.Context) {
			if tc.read {
				f.Changed(gtx)
			}
			f.Focus(gtx)
			if tc.insert != "" {
				f.Insert(tc.insert)
			}
		}
		if tc.drawn {
			frame(nil, focus)
		} else {
			frame(focus, nil)
		}
		sel := router.EditorState().Selection.Range
		at := min(sel.Start, sel.End) + 1
		router.Queue(key.EditEvent{Range: sel, Text: "H"}, key.SelectionEvent{Start: at, End: at})
		frame(nil, nil)
		if f.Text() != tc.want {
			t.Errorf("%s: the text is %q, want %q", tc.name, f.Text(), tc.want)
		}
	}
}

// Tab selects the text of the field it goes to, as in a browser.
func TestTabSelectsAll(t *testing.T) {
	var a, b TextField
	a.SetText("14")
	b.SetText("200")
	w := newForm(t, 1, &a, &b)
	w.do(a.Focus)
	w.Press(key.NameTab, 0)
	if !w.typing || !w.ask(b.Focused) {
		t.Fatal("Tab didn't move the focus")
	}
	w.Type("50")
	w.Press(key.NameTab, key.ModShift)
	w.Type("9")
	if a.Text() != "9" || b.Text() != "50" {
		t.Errorf("the texts are %q and %q", a.Text(), b.Text())
	}
}

func TestFocusSetKnowsWhoTypes(t *testing.T) {
	var a, b TextField
	w := newForm(t, 1, &a, &b)
	if w.typing {
		t.Error("somebody types before a field has the focus")
	}
	w.do(a.Focus)
	if !w.ask(w.fs.Typing) {
		t.Error("nobody types in the focused field")
	}
	w.Press(key.NameTab, 0)
	if !w.typing || w.ask(a.Focused) {
		t.Error("nobody types in the second field")
	}
	w.Press(key.NameEscape, 0)
	if !w.ask(b.Escaped) || w.ask(b.Escaped) || w.ask(a.Escaped) {
		t.Error("the field that had the focus doesn't say once that Esc was pressed")
	}
	if w.ask(w.fs.Typing) || w.ask(b.Focused) {
		t.Error("somebody types after Esc")
	}

	// A field that is gone has no focus, and isn't kept for long.
	w.do(b.Focus)
	w.fields = []*TextField{&a}
	w.Frame()
	if w.ask(w.fs.Typing) {
		t.Error("somebody types in a field that is gone")
	}
	for _, f := range append(w.fs.now, w.fs.last...) {
		if f == &b {
			t.Error("the set still has the field that is gone")
		}
	}
}

// Typing is the same at the start of a frame, between the fields and after them.
func TestTypingInTheMiddleOfAFrame(t *testing.T) {
	th := NewTheme(theme.Dark, shaper)
	var fs FocusSet
	fields := make([]TextField, 3)
	focus := -1
	var got []bool
	w := kittest.New(t, image.Pt(300, 100), 1, func(gtx layout.Context) {
		if focus >= 0 {
			fields[focus].Focus(gtx)
		}
		focus = -1
		got = append(got[:0], fs.Typing(gtx))
		for i := range fields {
			fields[i].Layout(gtx, th, &fs)
			got = append(got, fs.Typing(gtx))
		}
	})
	if slices.Contains(got, true) {
		t.Errorf("without the focus: %v", got)
	}
	for i := range fields {
		focus = i
		w.Frame()
		w.Frame()
		if slices.Contains(got, false) {
			t.Errorf("with the focus on field %d: %v", i, got)
		}
	}
}

// Every way to lose the focus draws the frame in which the window reads its shortcuts again: the filters
// that a frame doesn't ask for get nothing after it.
func TestShortcutsWorkAfterTheFocusIsGone(t *testing.T) {
	for _, tc := range []struct {
		name  string
		leave func(w *form)
	}{
		{"Esc", func(w *form) { w.Press(key.NameEscape, 0) }},
		{"Esc without a release", func(w *form) { w.Send(key.Event{Name: key.NameEscape, State: key.Press}) }},
		{"FocusCmd before the field", func(w *form) { w.do(func(gtx layout.Context) { gtx.Execute(key.FocusCmd{}) }) }},
		{"FocusCmd after the field", func(w *form) {
			w.after = func(gtx layout.Context) { gtx.Execute(key.FocusCmd{}) }
			w.Frame()
		}},
	} {
		var f TextField
		w := newForm(t, 1, &f)
		w.do(f.Focus)
		tc.leave(w)
		w.Press("L", key.ModAlt)
		w.Press("E", 0)
		if w.keys != "AltL E " {
			t.Errorf("%s: the window got %q", tc.name, w.keys)
		}
	}
}

func TestEscLeavesTheFieldFirst(t *testing.T) {
	var h Host
	var fs FocusSet
	var f TextField
	th := NewTheme(theme.Dark, shaper)
	escaped, opened := 0, true
	p := &Popup{Place: Centered, Content: func(gtx layout.Context) layout.Dimensions {
		if opened {
			opened = false
			f.Focus(gtx)
		}
		if f.Escaped(gtx) {
			escaped++
		}
		return f.Layout(gtx, th, &fs)
	}}
	w := hostWindow(t, 1, &h, nil)
	h.Open(p)
	w.Frame()
	w.Type("eth")
	if f.Text() != "eth" {
		t.Fatalf("the field in the popup has %q", f.Text())
	}
	w.Press(key.NameEscape, 0)
	if escaped != 1 || !h.IsOpen(p) {
		t.Fatalf("after the first Esc: Escaped %d times, open %v", escaped, h.IsOpen(p))
	}
	w.Press(key.NameEscape, 0)
	if escaped != 1 || h.IsOpen(p) {
		t.Errorf("after the second Esc: Escaped %d times, open %v", escaped, h.IsOpen(p))
	}
}

// What was typed before Esc stays, also when both come before a frame. An old Esc isn't reported when
// the field has the focus again.
func TestEscKeepsTheText(t *testing.T) {
	var f TextField
	w := newForm(t, 1, &f)
	w.do(f.Focus)
	w.Send(key.EditEvent{Text: "4"}, key.SelectionEvent{Start: 1, End: 1}, key.Event{Name: key.NameEscape, State: key.Press})
	if f.Text() != "4" || w.ask(f.Focused) {
		t.Errorf("the text is %q, or the field has the focus", f.Text())
	}
	w.do(f.Focus)
	if w.ask(f.Escaped) {
		t.Error("the Esc from before the focus is reported")
	}
}

func TestNumericRefusesLetters(t *testing.T) {
	for _, tc := range []struct {
		was   string
		caret int // from the end
		typed []string
		want  string
	}{
		{"", 0, []string{"1", "x", "4", "e", " "}, "14"},
		{"", 0, []string{"-", "0", ".", "0", "5"}, "-0.05"},
		{"", 0, []string{"1", ".", "5", ".", "2"}, "1.52"},
		{"", 0, []string{".", "5"}, ".5"},
		{"", 0, []string{"5", "-", "+"}, "5"},
		{"", 0, []string{"-", "-", "5"}, "-5"},
		{"-5", 2, []string{"1"}, "-5"},
		{"5", 1, []string{"-", "1"}, "-15"},
		{"1.23", 3, []string{".", "4"}, "1.423"},
		{"", 0, []string{"1,234.50"}, "1234.50"}, // pasted
		{"", 0, []string{"$ -12.5 %"}, "-12.5"},
		{"", 0, []string{"¬"}, ""}, // ⌥L on a Mac
	} {
		f := TextField{Numeric: true}
		f.SetText(tc.was)
		w := newForm(t, 1, &f)
		w.do(func(gtx layout.Context) { f.Focus(gtx); f.SetText(tc.was) })
		for range tc.caret {
			w.Press(key.NameLeftArrow, 0)
		}
		for _, s := range tc.typed {
			was := f.Text()
			w.Type(s)
			if changed := w.ask(f.Changed); changed != (f.Text() != was) {
				t.Errorf("%q: after %q the text went from %q to %q, but Changed is %v", tc.typed, s, was, f.Text(), changed)
			}
		}
		if f.Text() != tc.want {
			t.Errorf("%q typed into %q, %d from its end: %q, want %q", tc.typed, tc.was, tc.caret, f.Text(), tc.want)
		}
		f.SetText("")
		f.Insert("a7")
		if f.Text() != "7" {
			t.Errorf("after Insert the text is %q", f.Text())
		}
	}
	// A number that the program writes is left as it is.
	f := TextField{Numeric: true}
	f.SetText("1e-7")
	w := newForm(t, 1, &f)
	w.do(f.Focus)
	if f.Text() != "1e-7" {
		t.Errorf("SetText(1e-7) became %q", f.Text())
	}
}

// Several keys between two frames are all judged.
func TestNumericWithFastTyping(t *testing.T) {
	f := TextField{Numeric: true}
	w := newForm(t, 1, &f)
	w.do(f.Focus)
	var events []event.Event
	for i, r := range "1..5" {
		events = append(events, key.EditEvent{Range: key.Range{Start: i, End: i}, Text: string(r)}, key.SelectionEvent{Start: i + 1, End: i + 1})
	}
	w.Send(events...)
	w.Type("7")
	if f.Text() != "1.57" {
		t.Errorf("the text is %q", f.Text())
	}
}

func TestAltLetterTypesNothingUseful(t *testing.T) {
	var f TextField
	w := newForm(t, 1, &f)
	w.Press("L", key.ModAlt)
	if w.keys != "AltL " {
		t.Fatalf("without a focused field the window got %q", w.keys)
	}
	w.keys = ""
	w.do(f.Focus)
	w.Press("L", key.ModAlt)
	// Gio's window sends a letter as text and as a key.
	w.Type("e")
	w.Press("E", 0)
	w.Press("4", 0)
	if w.keys != "" || f.Text() != "e" {
		t.Errorf("while typing the window got %q and the field has %q", w.keys, f.Text())
	}
}

// The keys that come before the first frame with the focus are in the window's hands. Those after it are
// the field's. None is lost and none is read twice.
func TestTheWindowsLettersAndTheFieldsAreInOrder(t *testing.T) {
	var h Host
	var fs FocusSet
	var f TextField
	th := NewTheme(theme.Dark, shaper)
	opened := false
	p := &Popup{Place: Centered, Content: func(gtx layout.Context) layout.Dimensions {
		if opened {
			opened = false
			text := f.Text()
			f.Focus(gtx)
			f.SetText(text)
		}
		return f.Layout(gtx, th, &fs)
	}}
	w := hostWindow(t, 1, &h, func(gtx layout.Context) {
		for typing := fs.Typing(gtx); !typing; {
			ev, ok := gtx.Event(key.Filter{Optional: key.ModShift})
			if !ok {
				break
			}
			if e, ok := ev.(key.Event); ok && e.State == key.Press {
				if !h.IsOpen(p) {
					h.Open(p)
					f.SetText("")
					opened = true
				}
				f.Insert(string(e.Name))
			}
		}
	})
	w.Send(
		key.Event{Name: "E", State: key.Press}, key.Event{Name: "T", State: key.Press}, key.Event{Name: "H", State: key.Press},
	)
	for _, r := range "USDT" {
		w.Type(string(r))
		w.Press(key.Name(r), 0)
	}
	if f.Text() != "ETHUSDT" {
		t.Errorf("the field has %q", f.Text())
	}
	// The popup closes with the field focused, and the next letter opens it again.
	w.Press(key.NameHome, 0)
	w.Click(1, 1)
	if h.Any() {
		t.Fatal("the popup is open")
	}
	if at, ok := w.Wakeup(); ok {
		t.Errorf("without the popup the window wants a frame at %v", at)
	}
	w.Press("B", 0)
	w.Type("TC")
	if f.Text() != "BTC" {
		t.Errorf("the second time the field has %q", f.Text())
	}
}

// The caret blinks while the field has the focus and somebody has typed in the last 10 s. After that, and
// without the focus, the window draws nothing.
func TestCaretAsksForFramesOnlyWhileFocused(t *testing.T) {
	var f TextField
	w := newForm(t, 1, &f)
	frames := func(d time.Duration) int {
		n := w.Frames()
		w.Advance(d)
		return w.Frames() - n
	}
	if n := frames(time.Minute); n != 0 {
		t.Errorf("%d frames in a minute without the focus", n)
	}
	w.do(f.Focus)
	if n := frames(5 * time.Second); n != 10 {
		t.Errorf("%d frames in 5 s of blinking", n)
	}
	if n := frames(time.Minute); n != 10 {
		t.Errorf("%d frames in the minute after that", n)
	}
	w.Type("e")
	if _, ok := w.Wakeup(); !ok {
		t.Error("the caret doesn't blink again after a letter")
	}
	w.Press(key.NameEscape, 0)
	if at, ok := w.Wakeup(); ok {
		t.Errorf("after Esc the window wants a frame at %v", at)
	}
	if n := frames(time.Minute); n != 0 {
		t.Errorf("%d frames in a minute after Esc", n)
	}
	w.do(f.Focus)
	w.fields = nil
	w.Frame()
	if n := frames(time.Minute); n != 0 {
		t.Errorf("%d frames in a minute after the field is gone", n)
	}
}

// A press anywhere in the field focuses it, with the caret at the nearest letter. Gio's editor covers
// only the text.
func TestPressFocusesTheField(t *testing.T) {
	for _, scale := range []float32{1, 2} {
		for _, tc := range []struct {
			name string
			x, y float32 // dp from the field's corner
			want string
		}{
			{"right of the text", 150, 14, "ETH/BTC|"},
			{"in the right padding", 197, 14, "ETH/BTC|"},
			{"in the left padding", 3, 14, "|ETH/BTC"},
			{"at the start", 8, 14, "|ETH/BTC"},
			{"above the text", 9, 1, "|ETH/BTC"},
			{"below the text", 9, 27, "|ETH/BTC"},
			{"above, after the text", 120, 1, "ETH/BTC|"},
		} {
			var other, f TextField
			f.SetText("ETH/BTC")
			w := newForm(t, scale, &other, &f)
			w.do(other.Focus)
			w.Click((20+tc.x)*scale, (50+tc.y)*scale)
			if w.Cursor() != pointer.CursorText {
				t.Errorf("%s at %gx: the cursor is %v", tc.name, scale, w.Cursor())
			}
			if !w.typing || !w.ask(f.Focused) {
				t.Errorf("%s at %gx: no focus", tc.name, scale)
			}
			w.Type("|")
			if f.Text() != tc.want {
				t.Errorf("%s at %gx: %q, want %q", tc.name, scale, f.Text(), tc.want)
			}
		}
	}
}

// The caret is at the same letter whether the press is on the text or above it.
func TestPressAboveTheTextIsLikeOnIt(t *testing.T) {
	at := func(x, y float32) string {
		var f TextField
		f.SetText("BINANCE:BTCUSDT")
		w := newForm(t, 1, &f)
		w.Click(20+x, 10+y)
		w.Type("|")
		return f.Text()
	}
	seen := map[string]bool{}
	for x := float32(8); x < 140; x += 5 {
		on := at(x, 14)
		seen[on] = true
		if above := at(x, 2); above != on {
			t.Errorf("at %g: %q on the text and %q above it", x, on, above)
		}
	}
	if len(seen) < 12 {
		t.Errorf("the presses had only %d places", len(seen))
	}
}

func mouse(kind pointer.Kind, x, y float32, buttons pointer.Buttons) pointer.Event {
	return pointer.Event{Kind: kind, Source: pointer.Mouse, Buttons: buttons, Position: f32.Pt(x, y)}
}

func mouseDown(x, y float32) pointer.Event { return mouse(pointer.Press, x, y, pointer.ButtonPrimary) }
func mouseDrag(x, y float32) pointer.Event { return mouse(pointer.Move, x, y, pointer.ButtonPrimary) }
func mouseUp(x, y float32) pointer.Event   { return mouse(pointer.Release, x, y, 0) }

func TestMouseSelects(t *testing.T) {
	for _, tc := range []struct {
		name string
		do   func(w *form)
		want string
	}{
		{"drag over the text", func(w *form) { w.Drag(150, 24, 28, 24, 5) }, "x"},
		{"drag from the left padding", func(w *form) { w.Drag(22, 24, 210, 24, 5) }, "x"},
		{"drag from above, outside the field", func(w *form) { w.Drag(150, 11, 2, 5, 5) }, "x"},
		{"drag that goes below the text", func(w *form) { w.Drag(29, 24, 38, 60, 5) }, "xTC"},
		{"drag back to where it began", func(w *form) {
			w.Send(mouseDown(60, 24), mouseDrag(29, 24), mouseDrag(60, 24), mouseUp(60, 24))
		}, "BTCx"},
		{"drag in one frame", func(w *form) { w.Send(mouseDown(60, 24), mouseDrag(40, 24), mouseDrag(29, 24), mouseUp(29, 24)) }, "x"},
		{"drag and then a click", func(w *form) { w.Drag(60, 24, 29, 24, 3); w.Advance(time.Second); w.Click(60, 24) }, "BTCx"},
		{"click with Shift", func(w *form) {
			w.Click(60, 24)
			w.Advance(time.Second)
			e := mouseDown(29, 24)
			e.Modifiers, e.Time = key.ModShift, time.Second
			w.Send(e, mouseUp(29, 24))
		}, "x"},
		{"move without a button", func(w *form) { w.Click(60, 24); w.Move(29, 24) }, "BTCx"},
		{"double click", func(w *form) { w.Click(40, 24); w.Click(40, 24) }, "x"},
		{"double click above the text", func(w *form) { w.Click(40, 12); w.Click(40, 12) }, "x"},
		{"two clicks", func(w *form) { w.Click(22, 12); w.Advance(time.Second); w.Click(22, 12) }, "xBTC"},
		{"the secondary button", func(w *form) {
			w.Send(mouse(pointer.Press, 22, 12, pointer.ButtonSecondary))
			w.Send(mouseUp(22, 12))
		}, "BTC"},
	} {
		var f TextField
		f.SetText("BTC")
		w := newForm(t, 1, &f)
		tc.do(w)
		w.Type("x")
		if f.Text() != tc.want {
			t.Errorf("%s: %q, want %q", tc.name, f.Text(), tc.want)
		}
	}
}

// Under a dialog the content is laid out without input. A field there draws its text, and has no focus.
func TestFieldWithoutInput(t *testing.T) {
	th := NewTheme(theme.Dark, shaper)
	var fs FocusSet
	var f TextField
	f.SetText("BTC")
	disabled, focus := false, true
	w := kittest.New(t, image.Pt(300, 100), 1, func(gtx layout.Context) {
		if focus {
			focus = false
			f.Focus(gtx)
		}
		if disabled {
			gtx = gtx.Disabled()
		}
		f.Layout(gtx, th, &fs)
	})
	if _, ok := w.Wakeup(); !ok {
		t.Fatal("the field doesn't blink")
	}
	disabled = true
	w.Frame()
	w.Type("x")
	w.Click(50, 14)
	if f.Text() != "BTC" {
		t.Errorf("the field got %q", f.Text())
	}
	if _, ok := w.Wakeup(); ok {
		t.Error("the field blinks without input")
	}
}

// A long text scrolls with the caret. Without the focus its start is shown.
func TestLongText(t *testing.T) {
	var f TextField
	w := newForm(t, 1, &f)
	w.do(f.Focus)
	long := strings.Repeat("BTCUSDT ", 10)
	w.Type(long)
	w.Type("x")
	w.Click(22, 12) // the first letter in view, which isn't the first of the text
	w.Type("|")
	if i := strings.Index(f.Text(), "|"); i < 10 || i > len(long)-10 || !strings.HasSuffix(f.Text(), " x") {
		t.Errorf("the text is %q", f.Text())
	}
	w.Press(key.NameEscape, 0)
	w.Advance(time.Second)
	w.Click(22, 12)
	w.Type("!")
	if !strings.HasPrefix(f.Text(), "!BTC") {
		t.Errorf("without the focus the field didn't show the start: %q", f.Text())
	}
}
