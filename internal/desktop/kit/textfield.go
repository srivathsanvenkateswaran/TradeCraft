package kit

import (
	"image"
	"math"
	"strings"
	"time"

	"gioui.org/io/event"
	"gioui.org/io/key"
	"gioui.org/io/pointer"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
	"gioui.org/text"
	"gioui.org/unit"
	"gioui.org/widget"

	"tradecraft/internal/desktop/theme"
)

// TextField is a line of text to type in. The caller keeps it between frames and sets the exported fields
// before Layout.
//
// While it has the focus it takes the keys that edit text, the arrows up and down too. A list that moves
// with those reads them in the frame before it calls any method of the field that has a context.
type TextField struct {
	Placeholder string  // shown while there is no text
	Big         bool    // the search field's size
	Centered    bool    // the text is in the middle
	Numeric     bool    // takes digits, one sign before them and one decimal point
	Width       unit.Dp // 0: as wide as the constraints

	editor widget.Editor
	text   string // the editor's, as of the last change

	changed, escaped, submitted bool
	submittedText               string

	focused   bool // when the field last looked
	wanted    bool // Focus was called and the field not laid out since
	coming    bool // the focus was asked for here and comes with this frame: Tab's comes without
	selectAll bool // with the next Layout

	inner     image.Rectangle // where the editor is in the field
	pressedAt time.Duration
	clicks    int  // 2 for a double click
	dragging  bool // from the press until its release
	dragFrom  int  // the end of the selection that stays
}

// Lengths in dp. pad is app.css's padding and the line of 1 dp.
const (
	fieldHeight, bigFieldHeight = 28, 38
	fieldPad, bigFieldPad       = 8, 13
	fieldRadius, bigFieldRadius = 4, 6
	focusRing                   = 2 // TradingView's, measured on the change-interval box
)

// selectionAlpha is how much of the accent colour is behind selected text.
const selectionAlpha = 0.35

// doubleClick is how soon a second press counts as a double click, as in Gio's editor.
const doubleClick = 200 * time.Millisecond

// Text is what the field has.
func (f *TextField) Text() string { return f.text }

// SetText puts s in the place of the text, with the caret at its end. It isn't a change that Changed
// reports, and a Numeric field takes it as it is.
func (f *TextField) SetText(s string) {
	f.configure()
	f.editor.Filter = ""
	f.editor.SetText(s)
	f.caretToEnd()
	f.text = f.editor.Text()
	f.changed, f.selectAll = false, false
}

// Insert types s at the caret, which is at the text's end while the field is laid out without the focus. It is
// for the keys that came before the focus, and Changed reports it like any typing. What opens a field again
// that was closed with the focus calls SetText first.
func (f *TextField) Insert(s string) {
	f.configure()
	f.selectAll = false
	if !f.focused {
		f.caretToEnd()
	}
	f.editor.Insert(s)
	f.edited()
}

// Focus gives the field the keyboard, also when it is laid out only in the next frame. Its text is selected,
// so that typing replaces it, unless SetText or Insert is called after Focus. It does nothing if the
// field has the focus already.
//
// So a field that opens with a letter in it, for more to come, gets Focus first and SetText after it.
func (f *TextField) Focus(gtx layout.Context) {
	if f.Focused(gtx) {
		return
	}
	f.focused, f.escaped, f.submitted = false, false, false
	f.wanted, f.coming, f.selectAll = true, true, true
	f.askFocus(gtx, f.editor.Len(), 0)
}

// askFocus asks for the focus, with what a letter replaces that comes before the next frame. The editor says
// that when it has been told of the focus. When Gio puts that off to the next frame, the letter would go to the
// start of the text.
func (f *TextField) askFocus(gtx layout.Context, start, end int) {
	gtx.Execute(key.FocusCmd{Tag: &f.editor})
	gtx.Execute(key.SelectionCmd{Tag: &f.editor, Range: key.Range{Start: start, End: end}})
}

// Focused is whether the field has the keyboard.
func (f *TextField) Focused(gtx layout.Context) bool { return gtx.Focused(&f.editor) }

// Submitted is the text at the last Enter, once. The field keeps its text and the focus.
func (f *TextField) Submitted(gtx layout.Context) (string, bool) {
	f.update(gtx)
	if !f.submitted {
		return "", false
	}
	f.submitted = false
	return f.submittedText, true
}

// Changed is whether the text was edited since the last call.
func (f *TextField) Changed(gtx layout.Context) bool {
	f.update(gtx)
	changed := f.changed
	f.changed = false
	return changed
}

// Escaped is whether Esc was pressed in the field, once. It has given up the focus then, and nothing else
// gets that Esc. The text stays.
func (f *TextField) Escaped(gtx layout.Context) bool {
	f.update(gtx)
	escaped := f.escaped
	f.escaped = false
	return escaped
}

// configure gives the editor what the exported fields say.
func (f *TextField) configure() {
	e := &f.editor
	e.SingleLine, e.Submit = true, true
	e.Alignment = text.Start
	if f.Centered {
		e.Alignment = text.Middle
	}
	e.Filter, e.InputHint = "", key.HintAny
	if f.Numeric {
		e.Filter, e.InputHint = "0123456789+-.", key.HintNumeric
	}
}

func (f *TextField) caretToEnd() {
	n := f.editor.Len()
	f.editor.SetCaret(n, n)
}

// track notices that the focus has come or gone.
func (f *TextField) track(gtx layout.Context) {
	focused := f.Focused(gtx)
	if focused == f.focused {
		return
	}
	f.focused = focused
	switch {
	case !focused:
		gtx.Execute(op.InvalidateCmd{}) // see FocusSet.Typing
	case !f.coming: // with Tab: as in a browser
		f.escaped, f.submitted = false, false
		f.editor.SetCaret(f.editor.Len(), 0)
	}
	f.coming = false
}

// update reads the field's events.
func (f *TextField) update(gtx layout.Context) {
	f.configure()
	if !gtx.Enabled() {
		f.dragging = false
		return
	}
	f.track(gtx)
	onText, dragTo, dragged := f.readPointer(gtx)
	submit := false
	for {
		ev, ok := gtx.Event(
			key.Filter{Focus: &f.editor, Name: key.NameEscape},
			// The editor would type a space for these.
			key.Filter{Focus: &f.editor, Name: key.NameReturn, Required: key.ModShift},
			key.Filter{Focus: &f.editor, Name: key.NameEnter, Required: key.ModShift},
		)
		if !ok {
			break
		}
		if e, ok := ev.(key.Event); ok && e.State == key.Press {
			if e.Name == key.NameEscape {
				f.escaped = true
				gtx.Execute(key.FocusCmd{})
			} else {
				submit = true
			}
		}
	}
	for {
		ev, ok := f.editor.Update(gtx)
		if !ok {
			break
		}
		switch ev.(type) {
		case widget.ChangeEvent:
			f.edited()
		case widget.SubmitEvent:
			f.edited()
			f.submitted, f.submittedText = true, f.text
		}
	}
	if submit {
		f.submitted, f.submittedText = true, f.text
	}
	if onText {
		_, f.dragFrom = f.editor.Selection()
	}
	if dragged {
		f.editor.SetCaret(f.runeAt(dragTo), f.dragFrom)
	}
	f.track(gtx)
}

// edited takes the editor's text over after an edit.
func (f *TextField) edited() {
	s := f.editor.Text()
	if s == f.text {
		return
	}
	if f.Numeric {
		caret, _ := f.editor.Selection()
		if n, at := number(s, f.text, caret); n != s {
			f.editor.SetText(n)
			f.editor.SetCaret(at, at)
			if s = n; s == f.text {
				return
			}
		}
	}
	f.text, f.changed = s, true
}

// number is what of s can be a number while it is typed, and where the caret is in it: digits, a sign before
// them and one decimal point. What was typed before the sign that the text had is left out.
func number(s, was string, caret int) (string, int) {
	const signs = "+-"
	runes := []rune(s)
	from := 0
	if was != "" && strings.ContainsRune(signs, rune(was[0])) {
		for i, r := range runes {
			if strings.ContainsRune(signs, r) {
				from = i
				break
			}
		}
	}
	var n []byte
	at, point := 0, false
	for i, r := range runes {
		switch {
		case i < from:
			continue
		case r >= '0' && r <= '9':
		case r == '.' && !point:
			point = true
		case strings.ContainsRune(signs, r) && len(n) == 0:
		default:
			continue
		}
		n = append(n, byte(r))
		if i < caret {
			at++
		}
	}
	return string(n), at
}

// readPointer reads the mouse. Gio's editor covers only the text, which is a good half of the field's height,
// and its selection jumps to the text's end when a drag goes below that. So the editor gets the presses on the
// text, which it counts and extends with Shift, and the field does those around it and all drags.
//
// onText is whether the editor has a press to read, after which it knows where a drag starts. dragTo is
// where the pointer was dragged to.
func (f *TextField) readPointer(gtx layout.Context) (onText bool, dragTo int, dragged bool) {
	for {
		ev, ok := gtx.Event(pointer.Filter{Target: f, Kinds: pointer.Press | pointer.Drag | pointer.Release | pointer.Cancel})
		if !ok {
			return onText, dragTo, dragged
		}
		e, ok := ev.(pointer.Event)
		if !ok {
			continue
		}
		at := e.Position.Round()
		switch e.Kind {
		case pointer.Press:
			if e.Source == pointer.Mouse && e.Buttons != pointer.ButtonPrimary {
				break
			}
			if !f.focused {
				f.coming = true
			}
			if f.clicks > 0 && e.Time-f.pressedAt < doubleClick {
				f.clicks++
			} else {
				f.clicks = 1
			}
			f.pressedAt = e.Time
			if e.Source == pointer.Mouse {
				f.dragging = f.clicks == 1
				gtx.Execute(pointer.GrabCmd{Tag: f, ID: e.PointerID}) // or the editor would, at the first drag
			}
			if onText = at.In(f.inner); onText {
				break
			}
			gtx.Execute(key.FocusCmd{Tag: &f.editor})
			if f.clicks > 1 {
				f.editor.SetCaret(f.editor.Len(), 0)
				break
			}
			f.dragFrom = f.runeAt(at.X)
			f.editor.SetCaret(f.dragFrom, f.dragFrom)
		case pointer.Drag:
			if f.dragging {
				dragTo, dragged = at.X, true
			}
		case pointer.Release, pointer.Cancel:
			f.dragging = false
		}
	}
}

// runeAt is the place in the text that is nearest to x, in pixels of the field. It moves the caret.
func (f *TextField) runeAt(x int) int {
	best, least := 0, math.Inf(1)
	for i := range f.editor.Len() + 1 {
		f.editor.SetCaret(i, i)
		if d := math.Abs(float64(f.editor.CaretCoords().X) - float64(x-f.inner.Min.X)); d < least {
			best, least = i, d
		}
	}
	return best
}

// Layout draws the field and adds it to fs, the window's.
func (f *TextField) Layout(gtx layout.Context, th *Theme, fs *FocusSet) layout.Dimensions {
	fs.add(f)
	if f.selectAll {
		f.selectAll = false
		f.editor.SetCaret(f.editor.Len(), 0)
	}
	if f.wanted && gtx.Enabled() {
		f.wanted = false
		if !f.Focused(gtx) {
			f.coming = true
			start, end := f.editor.Selection()
			f.askFocus(gtx, start, end)
		}
	}
	f.update(gtx)
	if start, end := f.editor.Selection(); !f.Focused(gtx) && !f.coming && (start != 0 || end != 0) {
		f.editor.SetCaret(0, 0) // a long text is shown from its start, as in a browser
	}

	style, height, pad, radius := Body, unit.Dp(fieldHeight), gtx.Dp(fieldPad), gtx.Dp(fieldRadius)
	if f.Big {
		style, height, pad, radius = Large, bigFieldHeight, gtx.Dp(bigFieldPad), gtx.Dp(bigFieldRadius)
	}
	size := image.Pt(gtx.Constraints.Max.X, gtx.Dp(height))
	if f.Width > 0 {
		size.X = max(gtx.Constraints.Min.X, min(gtx.Dp(f.Width), gtx.Constraints.Max.X))
	}
	r := image.Rectangle{Max: size}
	defer clip.Rect(r).Push(gtx.Ops).Pop()
	event.Op(gtx.Ops, f)
	pointer.CursorText.Add(gtx.Ops)
	Fill(gtx, r, radius, th.Input)
	if f.Focused(gtx) {
		ring(gtx.Ops, r, radius, r.Inset(gtx.Dp(focusRing)), radius-gtx.Dp(focusRing), th.Accent)
	} else {
		Border(gtx, r, radius, th.Border)
	}

	// The text is where a Label in the middle of the field has it.
	face, textSize := th.face(style)
	line := lineBox(gtx, textSize)
	width := max(0, size.X-2*pad)
	if f.text == "" && f.Placeholder != "" {
		lgtx := gtx
		lgtx.Constraints = layout.Constraints{Max: image.Pt(width, line)}
		m := op.Record(gtx.Ops)
		d := th.Label(lgtx, f.Placeholder, style, th.Muted)
		label := m.Stop()
		x := pad
		if f.Centered {
			x += (width - d.Size.X) / 2
		}
		at := op.Offset(image.Pt(x, (size.Y-line)/2)).Push(gtx.Ops)
		label.Add(gtx.Ops)
		at.Pop()
	}
	ascent, descent := th.extent(gtx, style)
	top := (size.Y-line)/2 + int(math.Round(float64(line-ascent-descent)/2))
	f.inner = image.Rect(pad, top, pad+width, top+ascent+descent)

	m := op.Record(gtx.Ops)
	paint.ColorOp{Color: th.Text}.Add(gtx.Ops)
	ink := m.Stop()
	m = op.Record(gtx.Ops)
	paint.ColorOp{Color: theme.ForLinearBlend(theme.RGBA(th.Accent.R, th.Accent.G, th.Accent.B, selectionAlpha), th.Input)}.Add(gtx.Ops)
	marked := m.Stop()
	egtx := gtx
	egtx.Constraints = layout.Exact(f.inner.Size())
	draw := func() op.CallOp {
		m := op.Record(gtx.Ops)
		f.editor.Layout(egtx, th.Shaper, face, textSize, ink, marked)
		return m.Stop()
	}
	drawn := draw()
	// The editor draws half of the caret on each side of its place and cuts off what is outside. At either
	// end of the field a caret of twice the width is cut to the right one.
	if x := f.editor.CaretCoords().X; f.Focused(gtx) && (x < 1 || x > float32(width-1)) {
		egtx.Metric.PxPerDp *= 2
		drawn = draw()
	}
	at := op.Offset(f.inner.Min).Push(gtx.Ops)
	drawn.Add(gtx.Ops)
	at.Pop()

	return layout.Dimensions{Size: size, Baseline: size.Y - top - ascent}
}

// extent is how far the text of a style goes above and below its baseline, in device pixels.
func (th *Theme) extent(gtx layout.Context, st TextStyle) (ascent, descent int) {
	th.shape(gtx, "0", st, 1<<20)
	g, _ := th.Shaper.NextGlyph()
	return g.Ascent.Ceil(), g.Descent.Ceil()
}
