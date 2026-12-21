package kit

import (
	"image"
	"image/color"
	"io"
	"slices"
	"strings"
	"testing"
	"time"
	"unicode"

	"gioui.org/f32"
	"gioui.org/io/event"
	"gioui.org/io/input"
	"gioui.org/io/key"
	"gioui.org/io/pointer"
	"gioui.org/io/transfer"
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
	if !ok || at.Min.X != 28 || !at.In(image.Rect(20, 10, 220, 44)) {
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
		// The zero value is tradingview.com's field in dialogs, and Search and Tall its two larger ones
		// (measurements file, 1.5). Compact is the browser UI's.
		{"as wide as there is room", TextField{}, layout.Constraints{Max: image.Pt(300, 500)}, image.Pt(300, 34)},
		{"search", TextField{Size: Search}, layout.Constraints{Max: image.Pt(300, 500)}, image.Pt(300, 40)},
		{"tall", TextField{Size: Tall}, layout.Constraints{Max: image.Pt(193, 500)}, image.Pt(193, 48)},
		{"compact", TextField{Size: Compact}, layout.Constraints{Max: image.Pt(300, 500)}, image.Pt(300, 28)},
		{"a button's size is Compact", TextField{Size: Mini}, layout.Constraints{Max: image.Pt(300, 500)}, image.Pt(300, 28)},
		{"with a width", TextField{Width: 46}, layout.Constraints{Max: image.Pt(300, 500)}, image.Pt(46, 34)},
		{"with more than there is", TextField{Width: 400}, layout.Constraints{Max: image.Pt(300, 500)}, image.Pt(300, 34)},
		{"with less than it must have", TextField{Width: 46}, layout.Constraints{Min: image.Pt(80, 0), Max: image.Pt(300, 500)}, image.Pt(80, 34)},
		{"without room", TextField{Placeholder: "7m"}, layout.Constraints{Max: image.Pt(5, 500)}, image.Pt(5, 34)},
	} {
		for _, scale := range []int{1, 2} {
			var fs FocusSet
			gtx := testContext(image.Point{}, float32(scale))
			gtx.Constraints = layout.Constraints{Min: tc.cons.Min.Mul(scale), Max: tc.cons.Max.Mul(scale)}
			f := TextField{Placeholder: tc.f.Placeholder, Size: tc.f.Size, Width: tc.f.Width}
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

// windowOf is Gio's window without a screen, for events that come between two frames that kittest would draw at
// once. It knows the selection as of the last frame, and moves it itself with the letters after that.
type windowOf struct {
	router input.Router
	ops    op.Ops
	now    time.Time
	sel    key.Range
	layout func(gtx layout.Context)
}

func (w *windowOf) frame() {
	w.ops.Reset()
	w.now = w.now.Add(16 * time.Millisecond)
	w.layout(layout.Context{
		Ops: &w.ops, Constraints: layout.Constraints{Max: image.Pt(200, 200)}, Source: w.router.Source(), Now: w.now,
		Metric: unit.Metric{PxPerDp: 1, PxPerSp: 1},
	})
	w.router.Frame(&w.ops)
	w.sel = w.router.EditorState().Selection.Range
}

// letter is what a Mac sends for one: the text, and the key after it.
func (w *windowOf) letter(r rune) {
	at := min(w.sel.Start, w.sel.End) + 1
	w.router.Queue(key.EditEvent{Range: w.sel, Text: string(r)}, key.SelectionEvent{Start: at, End: at})
	w.sel = key.Range{Start: at, End: at}
	w.router.Queue(key.Event{Name: key.Name(unicode.ToUpper(r)), State: key.Press})
}

// Typing opens a field, with every way to put frames between the letters. All of them end up in the field, in
// their order: with a field that is always there, one that comes with the first letter and one in a popup, and
// whether its events had been read before the keys or not.
func TestNoLetterIsLostWhenAFieldOpens(t *testing.T) {
	const word = "ethusd"
	th := NewTheme(theme.Dark, shaper)
	for _, where := range []string{"always there", "there when open", "in a popup"} {
		for _, read := range []bool{false, true} {
			for frames := range 1 << len(word) {
				var fs FocusSet
				var f TextField
				var h Host
				open := false
				p := &Popup{Place: Centered, Modal: true, Content: func(gtx layout.Context) layout.Dimensions {
					return f.Layout(gtx, th, &fs)
				}}
				w := &windowOf{layout: func(gtx layout.Context) {
					if read {
						f.Changed(gtx)
					}
					for typing := fs.Typing(gtx); !typing; {
						ev, ok := gtx.Event(key.Filter{Optional: key.ModShift})
						if !ok {
							break
						}
						if e, ok := ev.(key.Event); ok && e.State == key.Press {
							if !open {
								open = true
								f.Focus(gtx)
								if where == "in a popup" {
									h.Open(p)
								}
							}
							f.Insert(strings.ToLower(string(e.Name)))
						}
					}
					if where == "always there" || open && where == "there when open" {
						f.Layout(gtx, th, &fs)
					}
					h.Layout(gtx, th)
				}}
				w.frame()
				for i, r := range word {
					w.letter(r)
					if frames>>i&1 == 1 {
						w.frame()
					}
				}
				w.frame()
				w.frame()
				if f.Text() != word {
					t.Errorf("%s, events read first %v, frames %06b: %q", where, read, frames, f.Text())
				}
			}
		}
	}
}

// A letter that comes right after the frame that gave a field the focus replaces what is selected, also when
// Gio has put the focus off to the end of that frame. Before a field that was laid out already gets the focus,
// the letter is the window's.
func TestALetterBeforeTheNextFrame(t *testing.T) {
	th := NewTheme(theme.Dark, shaper)
	for _, tc := range []struct {
		name        string
		read, drawn bool // when Focus is called, the field has read its events, or has been laid out
		insert      string
		want, keys  string
	}{
		{name: "at once", want: "h"},
		{name: "at once, with letters", insert: "t", want: "eth"},
		{name: "put off", read: true, want: "h"},
		{name: "put off, with letters", read: true, insert: "t", want: "eth"},
		{name: "after Layout", drawn: true, want: "e", keys: "H"},
	} {
		var fs FocusSet
		var f TextField
		f.SetText("e")
		var before, after func(gtx layout.Context)
		keys := ""
		w := &windowOf{layout: func(gtx layout.Context) {
			for typing := fs.Typing(gtx); !typing; {
				ev, ok := gtx.Event(key.Filter{Optional: key.ModShift})
				if !ok {
					break
				}
				if e, ok := ev.(key.Event); ok {
					keys += string(e.Name)
				}
			}
			if before != nil {
				before(gtx)
			}
			f.Layout(gtx, th, &fs)
			if after != nil {
				after(gtx)
			}
		}}
		w.frame()
		focus := func(gtx layout.Context) {
			if tc.read {
				f.Changed(gtx)
			}
			f.Focus(gtx)
			if tc.insert != "" {
				f.Insert(tc.insert)
			}
		}
		if before = focus; tc.drawn {
			before, after = nil, focus
		}
		w.frame()
		before, after = nil, nil
		w.letter('h')
		w.frame()
		if f.Text() != tc.want || keys != tc.keys {
			t.Errorf("%s: the text is %q and the window got %q, want %q and %q", tc.name, f.Text(), keys, tc.want, tc.keys)
		}
	}
}

// The same when a popup is opened again that was closed with its field's text selected.
func TestALetterAfterOpeningAgain(t *testing.T) {
	th := NewTheme(theme.Dark, shaper)
	var fs FocusSet
	var f TextField
	var h Host
	f.SetText("btc")
	open := false
	p := &Popup{Place: Centered, Content: func(gtx layout.Context) layout.Dimensions { return f.Layout(gtx, th, &fs) }}
	w := &windowOf{layout: func(gtx layout.Context) {
		if open && !h.IsOpen(p) {
			h.Open(p)
			f.Focus(gtx)
		} else if !open {
			h.Close(p)
		}
		h.Layout(gtx, th)
	}}
	open = true
	w.frame()
	w.frame()
	open = false
	w.frame()
	w.frame()
	open = true
	w.frame()
	w.letter('e')
	w.frame()
	if f.Text() != "e" {
		t.Errorf("the text is %q", f.Text())
	}
}

// The last of several requests for the focus counts, in whatever order the fields are laid out.
func TestTheLastRequestForTheFocusCounts(t *testing.T) {
	for _, tc := range []struct {
		name string
		do   func(w *form, a, b *TextField)
		want int // 0: a, 1: b
	}{
		{"a, b", func(w *form, a, b *TextField) { w.do(func(gtx layout.Context) { a.Focus(gtx); b.Focus(gtx) }) }, 1},
		{"b, a", func(w *form, a, b *TextField) { w.do(func(gtx layout.Context) { b.Focus(gtx); a.Focus(gtx) }) }, 0},
		{"a, b, after their events", func(w *form, a, b *TextField) {
			w.do(func(gtx layout.Context) { a.Changed(gtx); b.Changed(gtx); a.Focus(gtx); b.Focus(gtx) })
		}, 1},
		{"b, a, after their events", func(w *form, a, b *TextField) {
			w.do(func(gtx layout.Context) { a.Changed(gtx); b.Changed(gtx); b.Focus(gtx); a.Focus(gtx) })
		}, 0},
		{"b, a, which has it", func(w *form, a, b *TextField) {
			w.do(a.Focus)
			w.do(func(gtx layout.Context) { b.Focus(gtx); a.Focus(gtx) })
		}, 0},
		{"a, b, which has it", func(w *form, a, b *TextField) {
			w.do(b.Focus)
			w.do(func(gtx layout.Context) { a.Focus(gtx); b.Focus(gtx) })
		}, 1},
		{"b, which comes later, after a click on a", func(w *form, a, b *TextField) {
			w.fields = []*TextField{a}
			w.do(b.Focus)
			w.Click(50, 24)
			w.fields = []*TextField{a, b}
			w.Frame()
		}, 0},
		{"b, which comes later, after Tab to a", func(w *form, a, b *TextField) {
			w.fields = []*TextField{a}
			w.do(b.Focus)
			w.Press(key.NameTab, 0)
			w.fields = []*TextField{a, b}
			w.Frame()
		}, 0},
	} {
		for _, swapped := range []bool{false, true} {
			var fields [2]TextField
			order := []*TextField{&fields[0], &fields[1]}
			if swapped && strings.Contains(tc.name, "later") {
				continue
			} else if swapped {
				slices.Reverse(order)
			}
			w := newForm(t, 1, order...)
			tc.do(w, &fields[0], &fields[1])
			w.Advance(20 * time.Millisecond)
			if !w.ask(fields[tc.want].Focused) {
				t.Errorf("%s, swapped %v: the other field has the focus, or none", tc.name, swapped)
			}
			// The one that didn't get it is like any other: Tab selects its text.
			other := &fields[1-tc.want]
			w.do(func(layout.Context) { other.SetText("old") })
			w.Press(key.NameTab, 0)
			w.Type("new")
			if other.Text() != "new" {
				t.Errorf("%s, swapped %v: after Tab the other field has %q", tc.name, swapped, other.Text())
			}
		}
	}
}

// A field that is laid out long after it was asked to take the focus doesn't.
func TestFocusExpires(t *testing.T) {
	for _, tc := range []struct {
		wait time.Duration
		want bool
	}{{200 * time.Millisecond, true}, {2 * time.Second, false}} {
		var f TextField
		f.SetText("BTC")
		w := newForm(t, 1)
		w.do(f.Focus)
		w.Advance(tc.wait)
		w.fields = []*TextField{&f}
		w.Frame()
		if got := w.ask(f.Focused); got != tc.want {
			t.Errorf("%v later the field has the focus: %v", tc.wait, got)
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
	for range 2 {
		w.Advance(20 * time.Millisecond)
		w.Frame()
	}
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

// A dialog may lay its fields out twice in a frame, first to measure them. The field with the focus is still
// known, wherever it is among them.
func TestTypingWithFieldsLaidOutTwice(t *testing.T) {
	th := NewTheme(theme.Dark, shaper)
	for focused := range 3 {
		for twice := range 3 {
			var fs FocusSet
			fields := make([]TextField, 3)
			n := 0
			w := kittest.New(t, image.Pt(300, 100), 1, func(gtx layout.Context) {
				if n++; n == 1 {
					fields[focused].Focus(gtx)
				} else if !fs.Typing(gtx) {
					t.Errorf("field %d has the focus and %d is laid out twice: nobody types in frame %d", focused, twice, n)
				}
				for i := range fields {
					if i == twice {
						m := op.Record(gtx.Ops)
						fields[i].Layout(gtx, th, &fs)
						fields[i].Layout(gtx, th, &fs)
						m.Stop()
					}
					fields[i].Layout(gtx, th, &fs)
				}
			})
			for range 4 {
				w.Advance(20 * time.Millisecond)
				w.Frame()
			}
			w.Type("x")
			if fields[focused].Text() != "x" {
				t.Errorf("field %d, laid out twice with %d, has %q", focused, twice, fields[focused].Text())
			}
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

// on runs the test as on another system.
func on(t *testing.T, os string) {
	was := goos
	goos = os
	t.Cleanup(func() { goos = was })
}

// The keys of Macs, and of Windows and Linux, that Gio's editor doesn't know. | is the caret, and [ and ] are
// the ends of what is selected.
func TestEditingKeys(t *testing.T) {
	const cmd, ctrl, shift = key.ModCommand, key.ModCtrl, key.ModShift
	for _, tc := range []struct {
		os   string
		text string
		name key.Name
		mods key.Modifiers
		want string // with x typed over the selection or at the caret
	}{
		{"darwin", "BTC US|DT", key.NameLeftArrow, cmd, "xBTC USDT"},
		{"darwin", "BTC US|DT", key.NameRightArrow, cmd, "BTC USDTx"},
		{"darwin", "BTC US|DT", key.NameLeftArrow, cmd | shift, "xDT"},
		{"darwin", "BTC US|DT", key.NameRightArrow, cmd | shift, "BTC USx"},
		{"darwin", "BTC [US]DT", key.NameLeftArrow, cmd, "xBTC USDT"},
		{"darwin", "BTC [US]DT", key.NameRightArrow, cmd | shift, "BTC x"},
		{"darwin", "BTC US|DT", key.NameDeleteBackward, cmd, "xDT"},
		{"darwin", "BTC [US]DT", key.NameDeleteBackward, cmd, "BTC xDT"},
		{"darwin", "|BTC", key.NameDeleteBackward, cmd, "xBTC"},
		{"windows", "BTC USDT|", key.NameDeleteBackward, ctrl, "BTC x"},
		{"windows", "BTC USDT  |", key.NameDeleteBackward, ctrl, "BTC x"},
		{"windows", "BTC [US]DT", key.NameDeleteBackward, ctrl, "BTC xDT"},
		{"windows", "|BTC", key.NameDeleteBackward, ctrl, "xBTC"},
		{"linux", "B|TC USDT", key.NameDeleteForward, ctrl, "Bx USDT"},
		{"linux", "BTC| USDT", key.NameDeleteForward, ctrl, "BTCx"},
		{"linux", "B[T]C USDT", key.NameDeleteForward, ctrl, "BxC USDT"},
		{"linux", "BTC|", key.NameDeleteForward, ctrl, "BTCx"},
	} {
		on(t, tc.os)
		plain := strings.NewReplacer("|", "", "[", "", "]", "").Replace(tc.text)
		end := strings.Index(tc.text, "|")
		start := end
		if end < 0 {
			end = strings.Index(tc.text, "[")
			start = strings.Index(tc.text, "]") - 1
		}
		var f TextField
		w := newForm(t, 1, &f)
		w.do(func(gtx layout.Context) { f.Focus(gtx); f.SetText(plain) })
		w.do(func(layout.Context) { f.editor.SetCaret(start, end) })
		w.Press(tc.name, tc.mods)
		deleted := f.Text() != plain
		if w.ask(f.Changed) != deleted {
			t.Errorf("%s, %v%v on %s: Changed isn't %v", tc.text, tc.mods, tc.name, tc.os, deleted)
		}
		w.Type("x")
		if f.Text() != tc.want {
			t.Errorf("%s, %v%v on %s: %q, want %q", tc.text, tc.mods, tc.name, tc.os, f.Text(), tc.want)
		}
	}
}

// In a field of Lines, ⌘⌫, ⌘← and ⌘→ act on the caret's line, as in a browser's text area; at a line's start
// ⌘⌫ takes the line break. Home and End are the line's on every system, and Ctrl+Home and Ctrl+End the text's.
func TestEditingKeysOfSeveralLines(t *testing.T) {
	const cmd, ctrl, shift = key.ModCommand, key.ModCtrl, key.ModShift
	for _, tc := range []struct {
		os   string
		text string
		name key.Name
		mods key.Modifiers
		want string // with x typed over the selection or at the caret
	}{
		{"darwin", "first\nsecond |line\nthird", key.NameDeleteBackward, cmd, "first\nxline\nthird"},
		{"darwin", "first\n|second", key.NameDeleteBackward, cmd, "firstxsecond"},
		{"darwin", "first\nsecond |line\nthird", key.NameLeftArrow, cmd, "first\nxsecond line\nthird"},
		{"darwin", "first\nsecond |line\nthird", key.NameRightArrow, cmd, "first\nsecond linex\nthird"},
		{"darwin", "first\nsecond |line\nthird", key.NameLeftArrow, cmd | shift, "first\nxline\nthird"},
		{"darwin", "first\nsecond |line\nthird", key.NameRightArrow, cmd | shift, "first\nsecond x\nthird"},
		{"darwin", "first\nsecond |line\nthird", key.NameUpArrow, cmd, "xfirst\nsecond line\nthird"},
		{"darwin", "first\nsecond |line\nthird", key.NameDownArrow, cmd, "first\nsecond line\nthirdx"},
		{"darwin", "first\nsecond |line\nthird", key.NameUpArrow, cmd | shift, "xline\nthird"},
		{"darwin", "first\nsecond |line\nthird", key.NameDownArrow, cmd | shift, "first\nsecond x"},
		{"darwin", "first\nsecond |line\nthird", key.NameDeleteForward, cmd, "first\nsecond x\nthird"},
		{"darwin", "first\nsecond line|\nthird", key.NameDeleteForward, cmd, "first\nsecond linexthird"},
		{"windows", "first\nsecond |line\nthird", key.NameHome, 0, "first\nxsecond line\nthird"},
		{"windows", "first\nsecond |line\nthird", key.NameEnd, 0, "first\nsecond linex\nthird"},
		{"windows", "first\nsecond |line\nthird", key.NameHome, ctrl, "xfirst\nsecond line\nthird"},
		{"windows", "first\nsecond |line\nthird", key.NameEnd, ctrl, "first\nsecond line\nthirdx"},
	} {
		on(t, tc.os)
		plain := strings.ReplaceAll(tc.text, "|", "")
		at := strings.Index(tc.text, "|")
		at = len([]rune(tc.text[:at]))
		f := TextField{Lines: true}
		w := newForm(t, 1, &f)
		w.do(func(gtx layout.Context) { f.Focus(gtx); f.SetText(plain) })
		w.do(func(layout.Context) { f.editor.SetCaret(at, at) })
		w.Press(tc.name, tc.mods)
		w.Type("x")
		if f.Text() != tc.want {
			t.Errorf("%q, %v%v on %s: %q, want %q", tc.text, tc.mods, tc.name, tc.os, f.Text(), tc.want)
		}
	}
}

// A letter that comes before such a key, with no frame between them, is there when the key does its work.
func TestEditingKeysComeAfterTheLetters(t *testing.T) {
	on(t, "darwin")
	for _, tc := range []struct {
		name key.Name
		want string
	}{{key.NameDeleteBackward, "x"}, {key.NameLeftArrow, "xab"}, {key.NameRightArrow, "abx"}} {
		var f TextField
		w := newForm(t, 1, &f)
		w.do(f.Focus)
		w.Send(
			key.EditEvent{Text: "a"}, key.SelectionEvent{Start: 1, End: 1},
			key.EditEvent{Range: key.Range{Start: 1, End: 1}, Text: "b"}, key.SelectionEvent{Start: 2, End: 2},
			key.Event{Name: tc.name, Modifiers: key.ModCommand, State: key.Press},
		)
		w.Type("x")
		if f.Text() != tc.want {
			t.Errorf("ab and Command %v: %q, want %q", tc.name, f.Text(), tc.want)
		}
	}
}

func TestUndo(t *testing.T) {
	for _, os := range []string{"darwin", "windows"} {
		on(t, os)
		mod := key.ModCtrl
		if os == "darwin" {
			mod = key.ModCommand
		}
		f := TextField{}
		w := newForm(t, 1, &f)
		undo := func(want string) {
			t.Helper()
			was := f.Text()
			w.Press("Z", mod)
			if f.Text() != want || w.ask(f.Changed) != (was != want) {
				t.Errorf("%s: undo made %q of %q, want %q, or Changed is wrong", os, f.Text(), was, want)
			}
		}
		redo := func(want string) {
			t.Helper()
			if w.Press("Z", mod|key.ModShift); f.Text() != want {
				t.Errorf("%s: redo made %q, want %q", os, f.Text(), want)
			}
			w.ask(f.Changed)
		}
		w.do(f.Focus)
		undo("")
		w.Type("a")
		w.Type("b")
		w.ask(f.Changed)
		undo("a")
		undo("")
		undo("")
		redo("a")
		redo("ab")
		redo("ab")
		// The same text again is no step, and another one is where undo ends.
		w.do(func(layout.Context) { f.SetText("ab") })
		undo("a")
		w.Type("c")
		redo("ac")
		w.do(func(layout.Context) { f.SetText("BTC") })
		undo("BTC")
		// What was selected is selected again.
		w.do(func(layout.Context) { f.editor.SetCaret(3, 1) })
		w.Type("x")
		w.ask(f.Changed)
		undo("BTC")
		w.Type("y")
		if f.Text() != "By" {
			t.Errorf("%s: after undo and a letter: %q", os, f.Text())
		}
		// A long time of typing is forgotten from its start.
		w.do(func(layout.Context) { f.SetText("") })
		for range 3 * maxUndo {
			w.Type("z")
		}
		for range 3 * maxUndo {
			w.Press("Z", mod)
		}
		if n := len(f.Text()); n != 2*maxUndo+1 || len(f.past) != maxUndo {
			t.Errorf("%s: %d letters are left after all undos, of %d texts", os, n, len(f.past))
		}
	}
}

// What a Numeric field refuses is no step for undo.
func TestUndoInANumericField(t *testing.T) {
	on(t, "darwin")
	f := TextField{Numeric: true}
	w := newForm(t, 1, &f)
	w.do(f.Focus)
	for _, s := range []string{"1", ".", "5", ".", "-"} {
		w.Type(s)
	}
	for _, want := range []string{"1.", "1", ""} {
		if w.Press("Z", key.ModCommand); f.Text() != want {
			t.Errorf("undo made %q, want %q", f.Text(), want)
		}
	}
}

func TestPaste(t *testing.T) {
	for _, tc := range []struct {
		pasted, want string
	}{
		{"ETH", "bETHc"},
		{"BTC\nETH\r\n", "bBTCETHc"},
		{"", "bc"},
		{strings.Repeat("z", 10*maxRunes), "b" + strings.Repeat("z", maxRunes-2) + "c"},
		{"z" + strings.Repeat("€", 10*maxRunes), "bz" + strings.Repeat("€", maxRunes-3) + "c"},
	} {
		var f TextField
		w := newForm(t, 1, &f)
		w.do(func(gtx layout.Context) { f.Focus(gtx); f.SetText("bac") })
		w.do(func(layout.Context) { f.editor.SetCaret(1, 2) })
		w.Press("V", key.ModShortcut)
		w.Send(transfer.DataEvent{Type: "application/text", Open: func() io.ReadCloser { return io.NopCloser(strings.NewReader(tc.pasted)) }})
		if f.Text() != tc.want {
			t.Errorf("after pasting %.20q: %.40q, %d long, want %.40q", tc.pasted, f.Text(), len(f.Text()), tc.want)
		}
		if tc.pasted != "" && !w.ask(f.Changed) {
			t.Errorf("pasting %.20q isn't a change", tc.pasted)
		}
	}
	var f TextField
	f.SetText("BTC\r\nETH")
	f.Insert("\nX")
	if f.Text() != "BTCETHX" {
		t.Errorf("SetText and Insert keep line breaks: %q", f.Text())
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

// A press above or below the text does what it does on the text, also with Shift and when it is the second or
// the third.
func TestPressAroundTheTextIsLikeOnIt(t *testing.T) {
	const s = "BTC USDT on Binance"
	for _, tc := range []struct {
		name string
		do   func(w *form, x, y float32)
	}{
		{"a press", func(w *form, x, y float32) { w.Click(x, y) }},
		{"a press with Shift", func(w *form, x, y float32) {
			w.Click(80, 24)
			w.Advance(time.Second)
			e := mouseDown(x, y)
			e.Modifiers, e.Time = key.ModShift, 2*time.Second
			w.Send(e)
			w.Send(mouseUp(x, y))
		}},
		{"a press with Shift and a selection", func(w *form, x, y float32) {
			w.Drag(60, 24, 100, 24, 2)
			w.Advance(time.Second)
			e := mouseDown(x, y)
			e.Modifiers, e.Time = key.ModShift, 2*time.Second
			w.Send(e)
			w.Send(mouseUp(x, y))
		}},
		{"two presses", func(w *form, x, y float32) { w.Click(x, y); w.Click(x, y) }},
		{"three presses", func(w *form, x, y float32) { w.Click(x, y); w.Click(x, y); w.Click(x, y) }},
	} {
		seen := map[[2]int]bool{}
		for x := float32(28); x < 170; x += 4 {
			at := func(y float32) [2]int {
				var f TextField
				f.SetText(s)
				w := newForm(t, 1, &f)
				w.Advance(time.Second) // a press at time 0 isn't a second one
				tc.do(w, x, y)
				start, end := f.editor.Selection()
				return [2]int{start, end}
			}
			on := at(24)
			seen[on] = true
			if above, below := at(12), at(37); above != on || below != on {
				t.Errorf("%s at %g: the selection is %v on the text, %v above and %v below it", tc.name, x, on, above, below)
			}
		}
		want := 15
		switch tc.name {
		case "two presses":
			want = 4 // the words
		case "three presses":
			want = 1
		}
		if len(seen) < want || want < 15 && len(seen) != want {
			t.Errorf("%s: %d selections, want %d: %v", tc.name, len(seen), want, seen)
		}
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

// The change-interval box's field: 48 dp high with corners of 8 dp and 16 sp text, as tradingview.com's
// (measurements file, section 4.1).
func TestTallField(t *testing.T) {
	th := NewTheme(theme.Dark, shaper)
	for _, scale := range []int{1, 2} {
		var fs FocusSet
		gtx := testContext(image.Point{}, float32(scale))
		gtx.Constraints = layout.Exact(image.Pt(193*scale, 300))
		f := TextField{Size: Tall, Centered: true}
		f.SetText("4H")
		if got := f.Layout(gtx, th, &fs).Size; got != image.Pt(193, 48).Mul(scale) {
			t.Errorf("at %dx: %v", scale, got)
		}
		// The text is in the middle of the field: its box is 8 dp from the sides.
		if f.inner.Min.X != 8*scale || f.inner.Max.X != (193-8)*scale {
			t.Errorf("at %dx: the text is in %v", scale, f.inner)
		}
		if _, size := th.face(wide); size != 16 {
			t.Errorf("the text is %v sp", size)
		}
	}
	if got := fieldLooks[Tall].radius; got != 8 {
		t.Errorf("the corners are %v dp", got)
	}
}

// A Caps field types letters as capitals, wherever the caret is, and undo goes back to the capitals before.
func TestCapsField(t *testing.T) {
	f := TextField{Caps: true}
	w := newForm(t, 1, &f)
	w.do(f.Focus)
	w.Type("4h")
	if f.Text() != "4H" {
		t.Fatalf("the text is %q", f.Text())
	}
	w.Press(key.NameLeftArrow, 0)
	w.Type("d")
	if f.Text() != "4DH" {
		t.Errorf("typed before the H: %q", f.Text())
	}
	w.Type("x")
	if f.Text() != "4DXH" {
		t.Errorf("the caret didn't stay after the D: %q", f.Text())
	}
	w.Press("Z", key.ModShortcut)
	w.Frame()
	if f.Text() != "4DH" {
		t.Errorf("undo: %q", f.Text())
	}
	// SetText takes the text as it is.
	f.SetText("ab")
	if f.Text() != "ab" {
		t.Errorf("SetText: %q", f.Text())
	}
}

// A field has the keys of its window's system, which the host says, and not of the one the program was
// built for: in a browser on a Mac that is "js", and the field still has a Mac's keys.
func TestFieldHasItsWindowsKeys(t *testing.T) {
	on(t, "js")
	for _, tc := range []struct {
		goos string
		mods key.Modifiers
		want string
	}{
		{"darwin", key.ModCommand, "xBTC USDT"}, // Cmd+Left goes to the start, which only a Mac has
		{"windows", key.ModCommand, "BTC USxDT"},
		{"", key.ModCommand, "BTC USxDT"}, // the program's system
	} {
		h := &Host{GOOS: tc.goos}
		th := NewTheme(theme.Dark, shaper)
		th.Host = h
		var f TextField
		var fs FocusSet
		var once func(gtx layout.Context)
		w := kittest.New(t, image.Pt(400, 300), 1, func(gtx layout.Context) {
			if once != nil {
				once(gtx)
				once = nil
			}
			f.Layout(gtx, th, &fs)
			h.Layout(gtx, th)
		})
		once = func(gtx layout.Context) { f.Focus(gtx); f.SetText("BTC USDT") }
		w.Frame()
		once = func(layout.Context) { f.editor.SetCaret(6, 6) }
		w.Frame()
		w.Press(key.NameLeftArrow, tc.mods)
		w.Type("x")
		if f.Text() != tc.want {
			t.Errorf("on %q, %v+Left and x: %q, want %q", tc.goos, tc.mods, f.Text(), tc.want)
		}
	}
}

// Blurred says once that the field lost the keyboard, which is when a form takes its text.
func TestTextFieldBlurred(t *testing.T) {
	th := NewTheme(theme.Dark, shaper)
	var fs FocusSet
	f := &TextField{Numeric: true, Width: 100}
	other := &Button{Label: "Other"}
	blurs := 0
	w := kittest.New(t, image.Pt(300, 100), 1, func(gtx layout.Context) {
		if f.Blurred(gtx) {
			blurs++
		}
		gtx.Constraints.Min = image.Point{}
		f.Layout(gtx, th, &fs)
		defer op.Offset(image.Pt(150, 0)).Push(gtx.Ops).Pop()
		other.Layout(gtx, th)
	})
	w.Click(20, 15)
	w.Type("12")
	w.Frame()
	if blurs != 0 {
		t.Fatalf("%d blurs while the field has the keyboard", blurs)
	}
	w.Click(170, 15)
	w.Frame()
	w.Frame()
	if blurs != 1 {
		t.Errorf("%d blurs after a press on a button, want 1", blurs)
	}
}

// A page says whose editing keys its fields take: the program's own system is "js" there.
//
// Only the keys that the field itself reads are tried, and only that they work. Gio's editor takes its own
// with the modifier of the system the test runs on (in a page, of the visitor's: io/key/mod_js.go), so
// Ctrl+Z after SetPlatform("darwin") still undoes on Linux, and ⌘Z after "windows" on a Mac.
func TestSetPlatform(t *testing.T) {
	was := goos
	t.Cleanup(func() { goos = was })
	typed := func() (*TextField, *form) {
		f := &TextField{}
		w := newForm(t, 1, f)
		w.do(f.Focus)
		w.Type("btc")
		w.Type(" usdt")
		return f, w
	}

	SetPlatform("darwin")
	f, w := typed()
	w.Press(key.NameLeftArrow, key.ModCommand)
	w.Type("x")
	if f.Text() != "xbtc usdt" {
		t.Errorf("Command and the left arrow on a Mac: %q, want %q", f.Text(), "xbtc usdt")
	}
	w.Press("Z", key.ModCommand)
	w.Press("Z", key.ModCommand)
	if f.Text() != "btc" {
		t.Errorf("Command Z twice on a Mac: %q, want %q", f.Text(), "btc")
	}
	w.Press(key.NameRightArrow, key.ModCommand)
	w.Press(key.NameDeleteBackward, key.ModCommand)
	if f.Text() != "" {
		t.Errorf("Command with the right arrow and with Backspace on a Mac: %q, want none", f.Text())
	}

	for _, os := range []string{"windows", "linux"} {
		SetPlatform(os)
		f, w = typed()
		w.Press(key.NameDeleteBackward, key.ModCtrl)
		if f.Text() != "btc " {
			t.Errorf("Ctrl+Backspace on %s: %q, want %q", os, f.Text(), "btc ")
		}
		w.Press("Z", key.ModCtrl)
		w.Press("Z", key.ModCtrl)
		if f.Text() != "btc" {
			t.Errorf("Ctrl+Z twice on %s: %q, want %q", os, f.Text(), "btc")
		}
		w.Press("Z", key.ModCtrl|key.ModShift)
		if f.Text() != "btc usdt" {
			t.Errorf("redo on %s: %q, want %q", os, f.Text(), "btc usdt")
		}
	}

	// A host that says its system still wins.
	SetPlatform("windows")
	if got := (&Host{GOOS: "darwin"}).goos(); got != "darwin" {
		t.Errorf("a host on a Mac after SetPlatform(windows) is on %q", got)
	}
}

// What a page's copy, cut and paste events ask of the field with the keyboard.
func TestSelectedAndReplace(t *testing.T) {
	on(t, "darwin") // before the first frame: a key is matched with the filters of the frame before it
	var f, other TextField
	w := newForm(t, 1, &f, &other)
	if got := w.fs.Selected(); got != "" {
		t.Errorf("with no field focused %q is selected", got)
	}
	w.do(func(gtx layout.Context) { f.Focus(gtx); f.SetText("hello") })
	w.do(func(layout.Context) { f.editor.SetCaret(4, 1) })
	if got := w.fs.Selected(); got != "ell" {
		t.Errorf("Selected is %q, want %q", got, "ell")
	}
	w.ask(f.Changed)

	w.fs.Replace("EY")
	if f.Text() != "hello" {
		t.Errorf("Replace changed the text before the frame: %q", f.Text())
	}
	w.Frame()
	if f.Text() != "hEYo" || !w.ask(f.Changed) {
		t.Errorf("after Replace: %q, want %q, and a change", f.Text(), "hEYo")
	}
	if got := w.fs.Selected(); got != "" {
		t.Errorf("after Replace %q is selected", got)
	}
	w.Type("!")
	if f.Text() != "hEY!o" {
		t.Errorf("the caret isn't after what was put in: %q", f.Text())
	}
	w.Press("Z", key.ModCommand)
	w.Press("Z", key.ModCommand)
	if f.Text() != "hello" {
		t.Errorf("undo after Replace: %q, want %q", f.Text(), "hello")
	}

	// A cut: the selection goes, and with nothing selected nothing does.
	w.do(func(layout.Context) { f.editor.SetCaret(5, 3) })
	w.fs.Replace("")
	w.Frame()
	if f.Text() != "hel" {
		t.Errorf("after a cut: %q, want %q", f.Text(), "hel")
	}
	w.fs.Replace("")
	w.Frame()
	if f.Text() != "hel" || w.fs.Selected() != "" {
		t.Errorf("a cut of nothing: %q", f.Text())
	}

	// What is pasted is one line and no longer than a field takes, as with Gio's clipboard.
	w.fs.Replace("a\r\nb" + strings.Repeat("z", 10*maxRunes))
	w.Frame()
	if want := "helab" + strings.Repeat("z", maxRunes-5); f.Text() != want {
		t.Errorf("a long paste of two lines: %.20q, %d long", f.Text(), len(f.Text()))
	}

	// Two in one frame come in their order, after the letters typed before them.
	w.do(func(layout.Context) { f.SetText("") })
	w.Send(key.EditEvent{Text: "a"}, key.SelectionEvent{Start: 1, End: 1})
	w.fs.Replace("b")
	w.fs.Replace("c")
	w.Frame()
	if f.Text() != "abc" {
		t.Errorf("a letter and two pastes: %q, want %q", f.Text(), "abc")
	}

	// The field that has the keyboard gets it, and the other one nothing.
	w.do(other.Focus)
	if got := w.fs.Selected(); got != "" {
		t.Errorf("an empty field has %q selected", got)
	}
	w.fs.Replace("sol")
	w.Frame()
	if other.Text() != "sol" || f.Text() != "abc" {
		t.Errorf("after a paste into the second field: %q and %q", f.Text(), other.Text())
	}
}

// A paste that comes while a field is getting the keyboard isn't lost: the letter that opens symbol search
// and ⌘V right after it, before a frame. Without a field it goes nowhere, also not into one that is
// opened later.
func TestReplaceWaitsForTheFocus(t *testing.T) {
	var f TextField
	w := newForm(t, 1, &f)
	w.fs.Replace("THUSDT")
	w.do(func(gtx layout.Context) { f.Focus(gtx); f.SetText(""); f.Insert("E") })
	if f.Text() != "ETHUSDT" {
		t.Errorf("a paste in the frame that gives the focus: %q, want %q", f.Text(), "ETHUSDT")
	}
	w.Type("!")
	if f.Text() != "ETHUSDT!" {
		t.Errorf("typing after it: %q", f.Text())
	}

	// The field is asked to take the focus in the frame after the paste.
	g := TextField{}
	w = newForm(t, 1, &g)
	w.fs.Replace("ETH")
	w.Step() // one frame, and no second one before the focus
	w.do(g.Focus)
	if g.Text() != "ETH" {
		t.Errorf("a paste a frame before the focus: %q, want %q", g.Text(), "ETH")
	}

	// Nothing had the focus for longer: the paste is forgotten. It asks for the frames that it waits for, or
	// it would wait for the next thing that the window draws, however late.
	h := TextField{}
	w = newForm(t, 1, &h)
	w.fs.Replace("ETH")
	frames := w.Frames()
	w.Frame()
	if n := w.Frames() - frames; n != replaceFrames+1 {
		t.Errorf("a paste with no field took %d frames, want %d", n, replaceFrames+1)
	}
	w.do(h.Focus)
	w.Frame()
	if h.Text() != "" {
		t.Errorf("a paste from three frames before the focus arrived: %q", h.Text())
	}
	if got := w.fs.Selected(); got != "" {
		t.Errorf("%q is selected in an empty field", got)
	}

	// A field that isn't laid out any more has nothing selected.
	w.do(func(layout.Context) { h.SetText("btc"); h.SelectAll() })
	if got := w.fs.Selected(); got != "btc" {
		t.Fatalf("Selected is %q, want %q", got, "btc")
	}
	w.fields = nil
	w.Frame()
	if got := w.fs.Selected(); got != "" {
		t.Errorf("a field that is gone has %q selected", got)
	}
}

// In a page an arrow with nothing else held puts the caret at that end of the selection, as a browser's
// own field does: after ⌘A the right arrow goes to the text's end. Gio's editor moves one letter on from
// the end that moved last, which after ⌘A is the first.
func TestAnArrowLeavesTheSelectionAtItsEnd(t *testing.T) {
	was := arrowsCollapse
	arrowsCollapse = true
	t.Cleanup(func() { arrowsCollapse = was })
	for _, tc := range []struct {
		text string // [ and ] are the ends of the selection, | the caret without one
		name key.Name
		mods key.Modifiers
		want string // with x typed after the key
	}{
		{"[abc]", key.NameRightArrow, 0, "abcx"},
		{"[abc]", key.NameLeftArrow, 0, "xabc"},
		{"a[b]c", key.NameRightArrow, 0, "abxc"},
		{"a[b]c", key.NameLeftArrow, 0, "axbc"},
		// Without a selection, and with Shift, the editor's own.
		{"ab|c", key.NameRightArrow, 0, "abcx"},
		{"ab|c", key.NameLeftArrow, 0, "axbc"},
		{"a[b]c", key.NameRightArrow, key.ModShift, "abxc"},
	} {
		for _, backwards := range []bool{false, true} { // which end of the selection moved last
			plain := strings.NewReplacer("|", "", "[", "", "]", "").Replace(tc.text)
			start, end := strings.Index(tc.text, "["), strings.Index(tc.text, "]")-1
			if start < 0 {
				start = strings.Index(tc.text, "|")
				end = start
			}
			if backwards {
				start, end = end, start
			}
			var f TextField
			w := newForm(t, 1, &f)
			w.do(func(gtx layout.Context) { f.Focus(gtx); f.SetText(plain) })
			w.do(func(layout.Context) { f.editor.SetCaret(start, end) })
			w.Press(tc.name, tc.mods)
			if w.ask(f.Changed) {
				t.Errorf("%s, %v%v: the arrow changed the text", tc.text, tc.mods, tc.name)
			}
			w.Type("x")
			want := tc.want
			if tc.mods == key.ModShift && backwards {
				want = "ax" // the end that moves is the b's right one, and the c is selected too
			}
			if f.Text() != want {
				t.Errorf("%s (backwards %v), %v%v and x: %q, want %q", tc.text, backwards, tc.mods, tc.name, f.Text(), want)
			}
		}
	}

	// Select all and the arrow before a frame, as keys pressed one right after the other come.
	var g TextField
	gw := newForm(t, 1, &g)
	gw.do(func(gtx layout.Context) { g.Focus(gtx); g.SetText("abc") })
	gw.Send(key.Event{Name: "A", Modifiers: key.ModShortcut, State: key.Press}, key.Event{Name: key.NameRightArrow, State: key.Press})
	gw.Type("x")
	if g.Text() != "abcx" {
		t.Errorf("select all and the right arrow in one frame, then x: %q, want %q", g.Text(), "abcx")
	}
	// Emoji and letters with marks are moved over whole.
	gw.do(func(layout.Context) { g.SetText("e\u0301👍🏽") })
	gw.Press(key.NameLeftArrow, 0)
	gw.Type("x")
	gw.Press(key.NameLeftArrow, 0)
	gw.Press(key.NameLeftArrow, 0)
	gw.Type("y")
	if g.Text() != "ye\u0301x👍🏽" {
		t.Errorf("the left arrow over an emoji and an accented letter: %q", g.Text())
	}

	// On the desktop the keys are the editor's.
	arrowsCollapse = false
	var f TextField
	w := newForm(t, 1, &f)
	w.do(func(gtx layout.Context) { f.Focus(gtx); f.SetText("abc") })
	w.do(func(layout.Context) { f.editor.SetCaret(0, 3) })
	w.Press(key.NameRightArrow, 0)
	w.Type("x")
	if f.Text() != "axbc" {
		t.Errorf("on the desktop, select all, the right arrow and x: %q, want Gio's %q", f.Text(), "axbc")
	}
}

// A field of Lines: Enter starts a new line, which makes it a line higher, and submits nothing; a paste keeps
// its line breaks, each one "\n".
func TestLinesFieldGrows(t *testing.T) {
	f := TextField{Lines: true}
	w := newForm(t, 1, &f)
	w.do(f.Focus)
	w.Type("ab")
	one := f.size
	if one.Y <= 0 || one.X <= 0 {
		t.Fatalf("one line is %v", one)
	}
	w.Press(key.NameReturn, 0)
	w.Type("cd")
	if f.Text() != "ab\ncd" {
		t.Errorf("the text is %q", f.Text())
	}
	w.Frame()
	if two := f.size.Y; two < 2*one.Y-1 || two > 2*one.Y+1 {
		t.Errorf("two lines are %d high, one %d", two, one.Y)
	}
	if _, ok := w.askText(f.Submitted); ok {
		t.Error("Enter submitted the field")
	}
	w.Press(key.NameReturn, key.ModShift)
	if f.Text() != "ab\ncd\n" {
		t.Errorf("after Shift and Return the text is %q", f.Text())
	}
	w.fs.Replace("x\r\ny\rz")
	w.Frame()
	w.Frame()
	if f.Text() != "ab\ncd\nx\ny\nz" {
		t.Errorf("after a paste the text is %q", f.Text())
	}
	if !w.typing {
		t.Error("the field lost the keyboard")
	}
}

// askText is what a method that takes a context and says a text says, asked at the start of a frame.
func (w *form) askText(fn func(gtx layout.Context) (string, bool)) (s string, ok bool) {
	w.do(func(gtx layout.Context) { s, ok = fn(gtx) })
	return s, ok
}

// The arrows up and down move the caret between the lines of a field of Lines.
func TestLinesFieldArrows(t *testing.T) {
	f := TextField{Lines: true}
	w := newForm(t, 1, &f)
	w.do(f.Focus)
	w.do(func(layout.Context) { f.SetText("abc\ndef") })
	if f.Caret() != 7 {
		t.Fatalf("the caret is at %d", f.Caret())
	}
	w.Press(key.NameUpArrow, 0)
	if f.Caret() != 3 {
		t.Errorf("after the up arrow the caret is at %d, want 3", f.Caret())
	}
	w.Press(key.NameDownArrow, 0)
	if f.Caret() != 7 {
		t.Errorf("after the down arrow the caret is at %d, want 7", f.Caret())
	}
	w.Type("g")
	if f.Text() != "abc\ndefg" {
		t.Errorf("the text is %q", f.Text())
	}
}

// A field of one line is as it was: Enter submits it, line breaks are taken out of what is set and pasted,
// and it is the height of its Size.
func TestOneLineFieldIsAsBefore(t *testing.T) {
	var f TextField
	w := newForm(t, 1, &f)
	w.do(f.Focus)
	w.do(func(layout.Context) { f.SetText("a\nb") })
	if f.Text() != "ab" {
		t.Errorf("SetText kept a line break: %q", f.Text())
	}
	w.fs.Replace("x\ny")
	w.Frame()
	w.Frame()
	if f.Text() != "abxy" {
		t.Errorf("a paste kept a line break: %q", f.Text())
	}
	w.Press(key.NameReturn, key.ModShift)
	if f.Text() != "abxy" {
		t.Errorf("Shift and Return typed in it: %q", f.Text())
	}
	w.Press(key.NameReturn, 0)
	if text, ok := w.askText(f.Submitted); !ok || text != "abxy" {
		t.Errorf("Return submitted %q, %v", text, ok)
	}
	if f.size.Y != int(fieldLooks[Regular].height) {
		t.Errorf("the field is %d high", f.size.Y)
	}
}

// Color is the text's colour and the placeholder's at half its opacity; TextSize is the text's size, which a
// field of Lines takes its height and width from.
func TestFieldColourAndSize(t *testing.T) {
	th := NewTheme(theme.Dark, shaper)
	plain := TextField{}
	if text, ph := plain.colours(th); text != th.Text || ph != th.Muted {
		t.Errorf("without a colour: %v and %v", text, ph)
	}
	blue := TextField{Color: color.NRGBA{0x29, 0x62, 0xff, 0xff}}
	if text, ph := blue.colours(th); text != blue.Color || ph != (color.NRGBA{0x29, 0x62, 0xff, 0x7f}) {
		t.Errorf("with a colour: %v and %v", text, ph)
	}

	small, large := TextField{Lines: true, TextSize: 14}, TextField{Lines: true, TextSize: 28}
	small.SetText("Retest")
	large.SetText("Retest")
	newForm(t, 1, &small, &large).Frame()
	if r := float64(large.size.Y) / float64(small.size.Y); r < 1.9 || r > 2.1 {
		t.Errorf("28 sp is %d high, 14 sp %d", large.size.Y, small.size.Y)
	}
	if r := float64(large.size.X) / float64(small.size.X); r < 1.8 || r > 2.1 {
		t.Errorf("28 sp is %d wide, 14 sp %d", large.size.X, small.size.X)
	}
	empty := TextField{Lines: true, Placeholder: "Add text"}
	newForm(t, 1, &empty).Frame()
	if empty.size.X < 40 || empty.size.X > 80 {
		t.Errorf("an empty field is as wide as its placeholder: %v", empty.size)
	}
}

// A field of Lines lays its editor out once in a frame where nothing changed: shaping a long text twice in
// every frame the box is open was the cost of the box.
func TestALinesFieldLaysItsEditorOutOnce(t *testing.T) {
	f := TextField{Lines: true}
	f.SetText(strings.Repeat("a long line of text\n", 200))
	w := newForm(t, 1, &f)
	w.do(f.Focus)
	w.Type("x")
	w.Frame()
	before := f.layouts
	w.Frame()
	if n := f.layouts - before; n != 1 {
		t.Errorf("%d layouts of the editor in a frame", n)
	}
	// After an edit that widens the text, the editor is half a caret wider than it.
	w.Press(key.NameEnd, 0)
	w.Type(strings.Repeat("w", 30))
	w.Frame()
	if widest := f.textWidth(); f.size.X != widest+1 {
		t.Errorf("the field is %d wide, its text %d", f.size.X, widest)
	}
}

// As in TradingView's alert value box (measured 2026-12-21): a click only places the caret, so what is typed
// is added to the number, and a double click selects the whole number, comma and point included.
func TestDoubleClickSelectsAWholeNumber(t *testing.T) {
	for _, tc := range []struct {
		name string
		do   func(w *form)
		want int // the text's length after typing "x"
	}{
		{"a click", func(w *form) { w.Click(40, 24) }, len("45,421.52") + 1},
		{"a double click", func(w *form) { w.Click(40, 24); w.Click(40, 24) }, 1},
	} {
		var f TextField
		f.SetText("45,421.52")
		w := newForm(t, 1, &f)
		tc.do(w)
		w.Type("x")
		if len(f.Text()) != tc.want {
			t.Errorf("%s: %q after typing x", tc.name, f.Text())
		}
	}
}
