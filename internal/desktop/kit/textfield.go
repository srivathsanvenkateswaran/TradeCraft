package kit

import (
	"image"
	"image/color"
	"io"
	"math"
	"slices"
	"strings"
	"sync/atomic"
	"time"
	"unicode"
	"unicode/utf8"

	"gioui.org/font"
	"gioui.org/io/event"
	"gioui.org/io/key"
	"gioui.org/io/pointer"
	"gioui.org/io/semantic"
	"gioui.org/io/transfer"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
	"gioui.org/text"
	"gioui.org/unit"
	"gioui.org/widget"
	"golang.org/x/image/math/fixed"

	"tradecraft/internal/desktop/icons"
)

// TextField is a line of text to type in, or several with Lines. The caller keeps it between frames and sets
// the exported fields before Layout.
//
// While it has the focus it takes the keys that edit text, the arrows up and down too. A list that moves
// with those reads them in the frame before it calls any method of the field that has a context.
type TextField struct {
	Placeholder string // shown while there is no text
	// Size is Regular, TradingView's field in dialogs, 34 dp high with 14 sp text; Search, its search
	// field; Tall, the field of its change-interval box; or Compact, the browser UI's of 28 dp.
	Size     Size
	Centered bool // the text is in the middle
	End      bool // the text is at the right, as the colour popup's percent
	// Suffix is drawn at the field's right end after the text, which keeps clear of it: the "%" of the colour
	// popup's opacity, in a padding of 14 dp (measurements 30.3).
	Suffix  string
	Numeric bool // takes digits, one sign before them and one decimal point
	// Secret shows a dot for each letter, as a browser's password field, and gives the clipboard nothing: Copy
	// and Cut do nothing in it. Text is still what was typed.
	Secret bool
	Whole  bool    // a Numeric field that takes no decimal point
	// Places, above 0, is how many digits a Numeric field takes after its point: an edit that would put more
	// there is refused, as a price field at its symbol's tick (the order ticket's). SetText isn't held to it.
	Places int
	Caps   bool    // letters are typed as capitals, as in tradingview.com's change-interval box
	Width  unit.Dp // 0: as wide as the constraints
	// Invalid draws the ring in the Down colour, with or without the focus, for a text that is no good.
	Invalid bool
	// Bare is a field that is part of a row that shows it, as tradingview.com's symbol search field is: no
	// line and no ring with the focus, and its text from its left edge, where the caller puts it (after
	// an icon). It keeps its Size's height and text.
	Bare bool
	// Stepper gives a Numeric field TradingView's two small buttons at its right end while the pointer is
	// on it, and makes them and the arrows up and down ask for a step, which Stepped reports. The caller
	// does the sum and sets the text.
	Stepper bool
	// Lines is a field of several lines, as a browser's text area: Enter starts a new line and Submitted
	// never fires, a paste keeps its line breaks, and the arrows up and down move between the lines. It is
	// as high as its text, and as wide as its widest line or its placeholder, up to the constraints; Size,
	// Centered and Width don't apply. It has no line and no ring, as Bare, and a caret 2 dp wide: TradingView's
	// text box on the chart (measurements 25.4).
	Lines bool
	// Color is the text's colour when it isn't zero, and the placeholder's at half its opacity.
	Color color.NRGBA
	// TextSize is the text's size when it isn't zero.
	TextSize unit.Sp

	editor widget.Editor
	host   *Host  // the window's, as of the last Layout: it says which system's keys the field has
	text   string // the editor's, as of the last change

	changed, escaped, submitted bool
	blurred                     bool // the field lost the focus and Blurred hasn't said so yet
	submittedText               string
	keyed                       bool // a key reached the field since Layout last looked: it hides the tooltip

	edits    []EditCommand // from FocusSet.Do, for the next update
	replaces []string      // from FocusSet.Replace, for the next update

	past          []version // the texts since the last SetText, for undo and redo
	at            int       // the one in past that the field has
	selectedStart int       // the editor's selection at the end of the last update
	selectedEnd   int

	focused   bool      // when the field last looked
	wanted    bool      // Focus was called and the field not laid out since
	selectAll bool      // when it gets the focus it wants
	asked     uint64    // the number of the last request for the focus
	askedAt   time.Time // the frame of that call to Focus
	coming    bool      // the command for the focus was sent in the frame comingAt: Tab's focus comes without
	comingAt  time.Time
	grabbed   bool // grab was called, and Layout hasn't told the window since where the caret is (tellSelection)

	inner     image.Rectangle // where the editor is in the field
	size      image.Point     // the field's, as of the last Layout
	pressedAt time.Duration
	clicks    int  // 2 for a double click
	dragging  bool // from the press until its release
	dragFrom  int  // the end of the selection that stays

	linesMin int             // a field of Lines: its editor's least width, its text's and half a caret, as of the last edit
	regions  []widget.Region // and the regions its width is found from
	layouts  int             // how often its editor was laid out, for tests

	hovered bool        // the pointer is on the field
	pointer image.Point // where, in the field
	steps   int         // asked for and not yet returned by Stepped: up less down
}

// fieldLook is a size of field, in dp. pad is from the field's edge to its text, with the line of 1 dp.
type fieldLook struct {
	height, pad, radius unit.Dp
	text                TextStyle
}

// The sizes of a field. The heights, the corners and the text are TradingView's
// (tradingview-ui-measurements.md, 1.5) except Compact's, which is app.css's. Of the paddings Tall's and
// Regular's were measured (4.1 and 8.3): a line of 1, a margin of 2 and a padding of 5. The others are
// proposed (P).
var fieldLooks = [...]fieldLook{
	Regular: {height: 34, pad: 8, radius: 8, text: Roomy},
	Compact: {height: 28, pad: 8, radius: 4, text: Body},
	Search:  {height: 40, pad: 13, radius: 8, text: wide},
	Tall:    {height: 48, pad: 8, radius: 8, text: wide},
	Inline:  {height: 26, pad: 5, radius: 4, text: Roomy},
}

// look is the field's lengths.
func (f *TextField) look() fieldLook {
	if f.Size == Mini || int(f.Size) >= len(fieldLooks) {
		return fieldLooks[Compact]
	}
	return fieldLooks[f.Size]
}

const focusRing = 2 // dp: TradingView's, measured on the change-interval box

// ink is the colour of the field's text: the theme's, and #dbdbdb / #000 in the colour popup's Inline field
// (30.3), which are SwatchRing's values.
func (f *TextField) ink(th *Theme) color.NRGBA {
	if f.Size == Inline {
		return th.SwatchRing
	}
	return th.Text
}

// suffixPad is the room at a field's right end for its Suffix (measurements 30.3).
const suffixPad unit.Dp = 14

// A number field's step buttons, in dp: TradingView's (tradingview-ui-measurements.md, 8.3). They are one
// over the other in a slot at the field's right end, each with a chevron in its middle.
const (
	stepWidth   unit.Dp = 22
	stepInset   unit.Dp = 3 // from the field's edge to the slot, at the right, the top and the bottom
	stepRadius  unit.Dp = 4
	stepChevron unit.Dp = 18 // the chevron's icon
	stepTextGap unit.Dp = 2  // between the text's room and the slot
)

// The names of the step buttons for screen readers: TradingView's.
const (
	stepUpName   = "Increase"
	stepDownName = "Decrease"
)

const (
	maxRunes  = 4000        // that can be typed or pasted in a field of one line
	maxLines  = 20000       // and in one of several lines (Lines)
	maxUndo   = 100         // texts
	focusWait = time.Second // how long Focus waits for the field to be laid out
)

// requests counts the requests for the focus in all windows, to know which came last.
var requests atomic.Uint64

// version is a text that the field had, with what was selected in it.
type version struct {
	text       string
	start, end int
}

// oneLine takes the line breaks out, as a browser does.
var oneLine = strings.NewReplacer("\r", "", "\n", "")

// breaks makes every line break one "\n", as a browser's text area does.
var breaks = strings.NewReplacer("\r\n", "\n", "\r", "\n")

// clean is s as the field takes it: on one line, or with its line breaks as "\n" in a field of Lines.
func (f *TextField) clean(s string) string {
	if f.Lines {
		return breaks.Replace(s)
	}
	return oneLine.Replace(s)
}

// most is how many runes can be typed or pasted.
func (f *TextField) most() int {
	if f.Lines {
		return maxLines
	}
	return maxRunes
}

// doubleClick is how soon a second press counts as a double click, as in Gio's editor.
const doubleClick = 200 * time.Millisecond

// Text is what the field has.
func (f *TextField) Text() string { return f.text }

// SetText puts s in the place of the text, with the caret at its end. It isn't a change that Changed
// reports, undo doesn't go back to before it, and a Numeric or Caps field takes it as it is. With the
// text that the field has it only moves the caret.
func (f *TextField) SetText(s string) {
	if s = f.clean(s); s != f.text {
		f.put(s)
		f.text, f.changed = s, false
		f.past, f.at = nil, 0
	}
	f.selectAll = false
	f.caretToEnd()
	f.selectedStart, f.selectedEnd = f.editor.Selection()
}

// Caret is where the caret is, in runes from the text's start: the end of the selection that moves.
func (f *TextField) Caret() int {
	_, end := f.editor.Selection()
	return end
}

// CaretY is how far under the field's top the baseline of the caret's line is, in px, as of the last Layout:
// what a caller that shows a part of a field of Lines scrolls by to keep the caret in view.
func (f *TextField) CaretY() int { return int(f.editor.CaretCoords().Y) }

// SetTextCaret is SetText with the caret after the first caret runes of s, for a field that writes what
// is typed in its own form, as a date with its dashes, and keeps the caret where the typing was.
func (f *TextField) SetTextCaret(s string, caret int) {
	f.SetText(s)
	caret = max(0, min(caret, f.editor.Len()))
	f.editor.SetCaret(caret, caret)
	f.selectedStart, f.selectedEnd = f.editor.Selection()
}

// put gives the editor a text that isn't typed.
func (f *TextField) put(s string) {
	f.configure()
	f.editor.Filter, f.editor.MaxLen = "", 0
	f.editor.SetText(s)
	f.configure()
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
	f.insert(s)
	f.selectedStart, f.selectedEnd = f.editor.Selection()
}

func (f *TextField) insert(s string) {
	f.editor.Insert(f.clean(s))
	f.edited()
}

// Focus gives the field the keyboard when it is laid out next, which has to be soon. Its text is selected then, so
// that typing replaces it, unless SetText or Insert is called after Focus. If several fields are asked to take
// the focus, the last one does. One that has it already keeps its selection.
//
// So a field that opens with a letter in it, for more to come, gets Focus first and SetText after it.
//
// Focused is false until the field is laid out. Gio replays the events that a frame hasn't read when the
// focus changes, and the window's own keys would be lost if it did before the window has read them all.
func (f *TextField) Focus(gtx layout.Context) {
	f.wanted, f.asked, f.askedAt = true, requests.Add(1), gtx.Now
	if f.Focused(gtx) {
		return
	}
	f.focused, f.escaped, f.submitted = false, false, false
	f.selectAll = true
	gtx.Execute(op.InvalidateCmd{}) // the field may have been laid out already
}

// SelectAll selects the field's text, so that what is typed next replaces it. Focus does so for a field
// that gets the keyboard; this is for one that has it already.
func (f *TextField) SelectAll() { f.editor.SetCaret(f.editor.Len(), 0) }

// takeFocus is what Layout does for Focus.
func (f *TextField) takeFocus(gtx layout.Context, fs *FocusSet) {
	if !f.wanted || !gtx.Enabled() {
		return
	}
	selectAll := f.selectAll
	f.wanted, f.selectAll = false, false
	if f.asked < fs.granted || gtx.Now.Sub(f.askedAt) > focusWait {
		return
	}
	fs.granted = f.asked
	if f.Focused(gtx) {
		return
	}
	if selectAll {
		f.editor.SetCaret(f.editor.Len(), 0)
	}
	f.comes(gtx)
	f.grab(gtx)
}

// grab asks for the keyboard. In a page the browser's focus comes with it (showKeyboard).
func (f *TextField) grab(gtx layout.Context) {
	gtx.Execute(key.FocusCmd{Tag: &f.editor})
	showKeyboard(gtx)
	f.grabbed = true
}

// comes remembers that the field asks for the focus in this frame, and gets it with the next one at the latest.
func (f *TextField) comes(gtx layout.Context) { f.coming, f.comingAt = true, gtx.Now }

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

// Stepped is how many steps were asked for since it was asked last, by the step buttons and the arrows up
// and down of a field with Stepper: those up less those down.
func (f *TextField) Stepped(gtx layout.Context) int {
	f.update(gtx)
	n := f.steps
	f.steps = 0
	return n
}

// Hovered is whether the pointer is on the field.
func (f *TextField) Hovered() bool { return f.hovered }

// stepRects is where the two step buttons are in a field of size.
func (f *TextField) stepRects(gtx layout.Context, size image.Point) (up, down image.Rectangle) {
	inset, w := gtx.Dp(stepInset), gtx.Dp(stepWidth)
	slot := image.Rect(size.X-inset-w, inset, size.X-inset, size.Y-inset)
	mid := (slot.Min.Y + slot.Max.Y) / 2
	return image.Rect(slot.Min.X, slot.Min.Y, slot.Max.X, mid), image.Rect(slot.Min.X, mid, slot.Max.X, slot.Max.Y)
}

// stepping is whether the field shows its step buttons now.
func (f *TextField) stepping() bool { return f.Stepper && f.Numeric && f.hovered }

// Blurred is whether the field lost the keyboard's focus since it was asked last: to a press elsewhere, to
// Tab, or to Esc. A form that takes a field's text when the user leaves it asks this.
func (f *TextField) Blurred(gtx layout.Context) bool {
	f.update(gtx)
	blurred := f.blurred
	f.blurred = false
	return blurred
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
	e.SingleLine, e.Submit, e.MaxLen = !f.Lines, !f.Lines, f.most()
	e.Alignment = text.Start
	if f.Centered {
		e.Alignment = text.Middle
	}
	if f.End {
		e.Alignment = text.End
	}
	e.Filter, e.InputHint = "", key.HintAny
	e.Mask = 0
	if f.Secret {
		e.Mask, e.InputHint = '•', key.HintPassword
	}
	if f.Numeric {
		e.Filter, e.InputHint = "0123456789+-.", key.HintNumeric
		if f.Whole {
			e.Filter = "0123456789+-"
		}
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
		if !focused && f.coming && !gtx.Now.Equal(f.comingAt) {
			f.coming = false // something else got it
		}
		return
	}
	f.focused = focused
	switch {
	case !focused:
		f.blurred = true
		gtx.Execute(op.InvalidateCmd{}) // see FocusSet.Typing
	case !f.coming: // with Tab: as in a browser
		f.keyed = true // the field saw no key, and the tooltip goes as for one
		f.asked = requests.Add(1)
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
	mouse := f.readPointer(gtx)
	actions := f.readKeys(gtx)
	f.keyed = f.keyed || len(actions) > 0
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
			f.submit()
		}
		f.keyed = true // a change, Enter, or the caret or the selection moved
	}
	for _, do := range actions {
		do()
	}
	// The menu's commands, also after the letters. A field that lost the focus since doesn't do them.
	edits := f.edits
	f.edits = nil
	replaces := f.replaces
	f.replaces = nil
	if f.Focused(gtx) {
		for _, c := range edits {
			f.edit(gtx, c)
		}
		for _, text := range replaces {
			f.replace(text)
		}
	}
	f.point(mouse)
	f.track(gtx)
	f.selectedStart, f.selectedEnd = f.editor.Selection()
}

// readKeys reads the keys that the editor doesn't know or does something else with, and what is pasted. It
// returns what they do, for after the editor has read the letters, which may have come before them.
func (f *TextField) readKeys(gtx layout.Context) (actions []func()) {
	// The window's system, not the program's: in a browser on a Mac the program runs on "js".
	mac, mod := f.host.goos() == "darwin", key.ModCtrl
	if mac {
		mod = key.ModCommand
	}
	e := &f.editor
	clipboard := clipboardKeys(e)
	filters := [...]event.Filter{
		// Before the editor reads them, which would ask Gio for the clipboard.
		clipboard[0], clipboard[1], clipboard[2],
		redoKey(e, mac),
		key.Filter{Focus: e, Name: key.NameEscape},
		nil, // Shift+Return and Shift+Enter, of a field of one line, where the editor types a space
		nil,
		key.Filter{Focus: e, Name: "Z", Required: mod, Optional: key.ModShift}, // it knows of no SetText
		transfer.TargetFilter{Target: e, Type: "application/text"},             // it makes line breaks spaces
		key.Filter{Focus: e, Name: key.NameDeleteBackward, Required: mod},
		key.Filter{Focus: e, Name: key.NameDeleteForward, Required: key.ModCtrl},
		nil,
		nil,
		nil,
		nil,
		nil,
	}
	const spare = len(filters) - 6
	if !f.Lines {
		filters[5] = key.Filter{Focus: e, Name: key.NameReturn, Required: key.ModShift}
		filters[6] = key.Filter{Focus: e, Name: key.NameEnter, Required: key.ModShift}
	}
	if mac {
		filters[spare] = key.Filter{Focus: e, Name: key.NameLeftArrow, Required: mod, Optional: key.ModShift}
		filters[spare+1] = key.Filter{Focus: e, Name: key.NameRightArrow, Required: mod, Optional: key.ModShift}
	}
	if f.Stepper && f.Numeric {
		filters[spare+2] = key.Filter{Focus: e, Name: key.NameUpArrow}
		filters[spare+3] = key.Filter{Focus: e, Name: key.NameDownArrow}
	}
	if f.Lines && !mac { // Ctrl+Home and Ctrl+End: the text's ends, whatever Gio takes for the shortcut key
		filters[spare+2] = key.Filter{Focus: e, Name: key.NameHome, Required: key.ModCtrl, Optional: key.ModShift}
		filters[spare+3] = key.Filter{Focus: e, Name: key.NameEnd, Required: key.ModCtrl, Optional: key.ModShift}
	}
	if f.Lines && mac { // ⌘↑ and ⌘↓ go to the text's ends, ⌘⌦ deletes to the line's end: a browser's text area
		filters[spare+2] = key.Filter{Focus: e, Name: key.NameUpArrow, Required: key.ModCommand, Optional: key.ModShift}
		filters[spare+3] = key.Filter{Focus: e, Name: key.NameDownArrow, Required: key.ModCommand, Optional: key.ModShift}
		filters[5] = key.Filter{Focus: e, Name: key.NameDeleteForward, Required: key.ModCommand} // Shift+Return's place
	}
	if arrowsCollapse {
		filters[spare+4] = key.Filter{Focus: e, Name: key.NameLeftArrow}
		filters[spare+5] = key.Filter{Focus: e, Name: key.NameRightArrow}
	}
	for {
		ev, ok := gtx.Event(filters[:]...)
		if !ok {
			return actions
		}
		switch ev := ev.(type) {
		case transfer.DataEvent:
			data := ev.Open()
			pasted, err := io.ReadAll(io.LimitReader(data, int64(f.most()*utf8.UTFMax))) // the editor is slow with more
			data.Close()
			if err == nil {
				actions = append(actions, func() { f.insert(strings.ToValidUTF8(string(pasted), "")) })
			}
		case key.Event:
			if ev.State != key.Press {
				break
			}
			shift := ev.Modifiers.Contain(key.ModShift)
			var do func()
			switch ev.Name {
			case key.NameEscape:
				f.escaped, f.keyed = true, true
				gtx.Execute(key.FocusCmd{})
				continue
			case key.NameUpArrow:
				if f.Lines {
					do = func() { f.moveTo(0, shift) }
					break
				}
				f.steps, f.keyed = f.steps+1, true
				continue
			case key.NameDownArrow:
				if f.Lines {
					do = func() { f.moveTo(f.editor.Len(), shift) }
					break
				}
				f.steps, f.keyed = f.steps-1, true
				continue
			case key.NameReturn, key.NameEnter:
				do = f.submit
			case "Z":
				do = func() { f.undo(shift) }
			case "Y": // a page's redoKey
				do = func() { f.undo(true) }
			case key.NameHome:
				do = func() { f.moveTo(0, shift) }
			case key.NameEnd:
				do = func() { f.moveTo(f.editor.Len(), shift) }
			case key.NameLeftArrow:
				do = func() { f.moveTo(f.lineEdge(-1), shift) }
				if ev.Modifiers == 0 {
					do = func() { f.collapse(-1) }
				}
			case key.NameRightArrow:
				do = func() { f.moveTo(f.lineEdge(1), shift) }
				if ev.Modifiers == 0 {
					do = func() { f.collapse(1) }
				}
			case key.NameDeleteBackward:
				do = func() { f.remove(wordStart) }
				if mac {
					do = func() { f.remove(f.toLineStart) }
				}
			case key.NameDeleteForward:
				do = func() { f.remove(wordEnd) }
				if ev.Modifiers.Contain(key.ModCommand) {
					do = func() { f.remove(f.toLineEnd) }
				}
			default:
				// A page's ⌘C, ⌘X and ⌘V: the browser's copy, cut and paste events do the work
				// (FocusSet.Selected and Replace).
				f.keyed = true
				continue
			}
			actions = append(actions, do)
		}
	}
}

func (f *TextField) submit() { f.submitted, f.submittedText = true, f.text }

// replace is what FocusSet.Replace asked for: text over the selection or at the caret, cut like what Gio's
// clipboard brings, or with no text the selection taken out.
func (f *TextField) replace(text string) {
	if text == "" {
		if start, end := f.editor.Selection(); start != end {
			f.editor.Delete(1)
			f.edited()
		}
		return
	}
	if most := f.most() * utf8.UTFMax; len(text) > most {
		text = text[:most] // the editor is slow with more
	}
	f.insert(strings.ToValidUTF8(text, ""))
}

// lineEdge is where ⌘← (to -1) or ⌘→ (to 1) takes the caret: the text's start or end, or in a field of
// Lines the start or end of the line the caret is on, as in a browser's text area.
func (f *TextField) lineEdge(to int) int {
	if !f.Lines {
		if to < 0 {
			return 0
		}
		return f.editor.Len()
	}
	text := []rune(f.text)
	_, i := f.editor.Selection()
	if to < 0 {
		return lineStart(text, i)
	}
	for i < len(text) && text[i] != '\n' {
		i++
	}
	return i
}

// toLineStart is where ⌘⌫ deletes back to from caret: the text's start, or in a field of Lines the start of
// the caret's line, and at a line's start the line break before it.
func (f *TextField) toLineStart(text []rune, caret int) int {
	if !f.Lines {
		return 0
	}
	if s := lineStart(text, caret); s < caret {
		return s
	}
	return max(0, caret-1)
}

// toLineEnd is where ⌘⌦ in a field of Lines deletes to from caret: the end of the caret's line, and at a
// line's end the line break after it.
func (f *TextField) toLineEnd(text []rune, caret int) int {
	i := caret
	for i < len(text) && text[i] != '\n' {
		i++
	}
	if i == caret && i < len(text) {
		i++
	}
	return i
}

// lineStart is where the line that i is on starts.
func lineStart(text []rune, i int) int {
	for i > 0 && text[i-1] != '\n' {
		i--
	}
	return i
}

// moveTo moves the caret to a place in the text. With extend the other end of the selection stays.
func (f *TextField) moveTo(to int, extend bool) {
	_, end := f.editor.Selection()
	if !extend {
		end = to
	}
	f.editor.SetCaret(to, end)
}

// collapse is an arrow key without a modifier in a page: with a selection the caret goes to its left end
// (-1) or its right one (1), as in a browser's field, and without one it moves by a letter, as the editor
// moves it. The field reads the key itself in either case, since what is selected is only known after the
// editor has read the keys before it: ⌘A and the arrow may come in one frame.
func (f *TextField) collapse(to int) {
	start, end := f.editor.Selection()
	if start == end {
		f.editor.MoveCaret(to, to)
		f.editor.SetCaret(f.editor.Selection()) // the editor scrolls to the caret
		return
	}
	at := min(start, end)
	if to > 0 {
		at = max(start, end)
	}
	f.editor.SetCaret(at, at)
}

// remove deletes what is selected, or what is between the caret and the place that to says.
func (f *TextField) remove(to func(text []rune, caret int) int) {
	start, end := f.editor.Selection()
	if start == end {
		if end = to([]rune(f.text), start); start == end {
			return
		}
		f.editor.SetCaret(start, end)
	}
	f.editor.Delete(1)
	f.edited()
}

// wordStart is where the word before i starts, and wordEnd where the one after it ends. A word is what has
// no spaces, as in Gio's editor.
func wordStart(text []rune, i int) int {
	for i > 0 && unicode.IsSpace(text[i-1]) {
		i--
	}
	for i > 0 && !unicode.IsSpace(text[i-1]) {
		i--
	}
	return i
}

func wordEnd(text []rune, i int) int {
	for i < len(text) && unicode.IsSpace(text[i]) {
		i++
	}
	for i < len(text) && !unicode.IsSpace(text[i]) {
		i++
	}
	return i
}

// edited takes the editor's text over after an edit.
func (f *TextField) edited() {
	s := f.editor.Text()
	if s == f.text {
		return
	}
	start, end := f.editor.Selection()
	if f.Caps {
		if c := strings.Map(unicode.ToUpper, s); c != s && utf8.RuneCountInString(c) == utf8.RuneCountInString(s) {
			s = c
			f.put(s)
			f.editor.SetCaret(start, end)
			if s == f.text {
				return
			}
		}
	}
	if f.Numeric {
		if n, at := number(s, f.text, start, f.Whole); n != s {
			s, start, end = n, at, at
			f.put(s)
			f.editor.SetCaret(at, at)
			if s == f.text {
				return
			}
		}
	}
	if f.Numeric && f.Places > 0 && places(s) > max(f.Places, places(f.text)) {
		f.put(f.text) // past the places: the edit is refused, the text and its caret are as they were
		f.editor.SetCaret(f.selectedStart, f.selectedEnd)
		return
	}
	f.past = append(f.past[:min(f.at, len(f.past))], version{f.text, f.selectedStart, f.selectedEnd}, version{s, start, end})
	if len(f.past) > maxUndo {
		f.past = slices.Delete(f.past, 0, 1)
	}
	f.at = len(f.past) - 1
	f.text, f.changed = s, true
}

// undo goes back to the text before the last edit, or with redo forward again.
func (f *TextField) undo(redo bool) {
	to := f.at - 1
	if redo {
		to = f.at + 1
	}
	if to < 0 || to >= len(f.past) {
		return
	}
	v := f.past[to]
	f.put(v.text)
	f.editor.SetCaret(v.start, v.end)
	f.at, f.text, f.changed = to, v.text, true
}

// places is how many digits s has after its point.
func places(s string) int {
	if _, frac, ok := strings.Cut(s, "."); ok {
		return len(frac)
	}
	return 0
}

// number is what of s can be a number while it is typed, and where the caret is in it: digits, a sign before
// them and one decimal point. What was typed before the sign that the text had is left out.
func number(s, was string, caret int, whole bool) (string, int) {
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
	at, point := 0, whole // a whole number has had its point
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

// fieldMouse is what the mouse did in the field since the last frame.
type fieldMouse struct {
	pressed, onText, shift bool
	pressX                 int
	dragged                bool
	dragX                  int
}

// readPointer reads the mouse. Gio's editor covers only the text, which is a good half of the field's height,
// and its selection jumps to the text's end when a drag goes below that. So the editor gets the single presses
// on the text, and the field does those around it, double clicks and drags.
func (f *TextField) readPointer(gtx layout.Context) (m fieldMouse) {
	for {
		// Only a field with step buttons asks where the pointer is: each move is a frame.
		kinds := pointer.Press | pointer.Drag | pointer.Release | pointer.Cancel | pointer.Enter | pointer.Leave
		if f.Stepper && f.Numeric {
			kinds |= pointer.Move
		}
		ev, ok := gtx.Event(pointer.Filter{Target: f, Kinds: kinds})
		if !ok {
			return m
		}
		e, ok := ev.(pointer.Event)
		if !ok {
			continue
		}
		at := e.Position.Round()
		switch e.Kind {
		case pointer.Enter, pointer.Move:
			f.hovered, f.pointer = true, at
		case pointer.Leave:
			f.hovered = false
		case pointer.Press:
			if e.Source == pointer.Mouse && e.Buttons != pointer.ButtonPrimary {
				break
			}
			if !f.focused {
				f.comes(gtx)
				f.asked = requests.Add(1)
			}
			f.pointer = at
			if f.Lines {
				break // the editor covers all of the text's room, and does its own clicks and drags
			}
			if up, down := f.stepRects(gtx, f.size); f.stepping() && (at.In(up) || at.In(down)) {
				// A step, and the field has the keyboard after it, as TradingView's. The caret stays.
				if at.In(up) {
					f.steps++
				} else {
					f.steps--
				}
				f.clicks, f.keyed = 0, true
				f.grab(gtx)
				break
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
			m = fieldMouse{pressed: true, onText: at.In(f.inner), shift: e.Modifiers == key.ModShift, pressX: at.X}
			if !m.onText {
				f.grab(gtx)
			}
		case pointer.Drag:
			if f.dragging {
				m.dragged, m.dragX = true, at.X
			}
		case pointer.Release:
			f.dragging = false
			if e.Source == pointer.Touch && !f.focused {
				f.comes(gtx) // the editor takes the focus when a finger is lifted
			}
		case pointer.Cancel:
			f.dragging, f.hovered = false, false
		}
	}
}

// point moves the caret and the selection to what the mouse did, after the editor has read its press.
func (f *TextField) point(m fieldMouse) {
	if m.pressed {
		start, end := f.editor.Selection()
		switch {
		case f.clicks > 2:
			start, end = f.editor.Len(), 0
		case f.clicks == 2:
			text := []rune(f.text)
			_, letter := f.runeAt(m.pressX)
			for start = letter; start < len(text) && !unicode.IsSpace(text[start]); start++ {
			}
			for end = letter; end > 0 && !unicode.IsSpace(text[end-1]); end-- {
			}
		case m.onText: // the editor did it
		default:
			at, _ := f.runeAt(m.pressX)
			if !m.shift {
				end = at
			} else if abs(end-at) < abs(start-at) { // the end that is further away stays
				end = start
			}
			start = at
		}
		f.editor.SetCaret(start, end)
		f.dragFrom = end
	}
	if m.dragged {
		at, _ := f.runeAt(m.dragX)
		f.editor.SetCaret(at, f.dragFrom)
	}
}

func abs(n int) int { return max(n, -n) }

// runeAt is the place between two letters that is nearest to x, in pixels of the field, and the letter that is
// there. It moves the caret.
func (f *TextField) runeAt(x int) (place, letter int) {
	least := math.Inf(1)
	for i := range f.editor.Len() + 1 {
		f.editor.SetCaret(i, i)
		d := float64(f.editor.CaretCoords().X) - float64(x-f.inner.Min.X)
		if d <= 0 {
			letter = i
		}
		if math.Abs(d) < least {
			place, least = i, math.Abs(d)
		}
	}
	return place, letter
}

// Layout draws the field and adds it to fs, the window's.
func (f *TextField) Layout(gtx layout.Context, th *Theme, fs *FocusSet) layout.Dimensions {
	f.host = th.Host
	fs.add(gtx, f)
	f.takeFocus(gtx, fs)
	fs.hand(gtx, f)
	f.update(gtx)
	if f.keyed {
		f.keyed = false
		if th.Host != nil {
			th.Host.HideTip()
		}
	}
	if f.focused || f.coming {
		fs.granted = max(fs.granted, f.asked) // also for a press and Tab
	}
	if start, end := f.editor.Selection(); !f.Focused(gtx) && !f.coming && (start != 0 || end != 0) {
		f.editor.SetCaret(0, 0) // a long text is shown from its start, as in a browser
	}
	if f.Lines {
		return f.layoutLines(gtx, th, fs)
	}

	look := f.look()
	style, pad, radius := look.text, gtx.Dp(look.pad), gtx.Dp(look.radius)
	if f.Bare {
		pad = 0
	}
	size := image.Pt(gtx.Constraints.Max.X, gtx.Dp(look.height))
	if f.Width > 0 {
		size.X = max(gtx.Constraints.Min.X, min(gtx.Dp(f.Width), gtx.Constraints.Max.X))
	}
	f.size = size
	if !gtx.Enabled() {
		f.hovered = false // its handler hears of no Leave
	}
	r := image.Rectangle{Max: size}
	defer clip.Rect(r).Push(gtx.Ops).Pop()
	event.Op(gtx.Ops, f)
	text := r
	if f.stepping() { // whose buttons have the arrow
		up, _ := f.stepRects(gtx, size)
		text.Max.X = up.Min.X
	}
	area := clip.Rect(text).Push(gtx.Ops)
	pointer.CursorText.Add(gtx.Ops)
	area.Pop()
	// The field has no fill, as TradingView's: what it is on shows through.
	switch {
	case f.Invalid:
		ring(gtx.Ops, r, radius, r.Inset(gtx.Dp(focusRing)), radius-gtx.Dp(focusRing), th.Down)
	case f.Bare:
	case f.Focused(gtx):
		ring(gtx.Ops, r, radius, r.Inset(gtx.Dp(focusRing)), radius-gtx.Dp(focusRing), th.Accent)
	case f.hovered:
		Border(gtx, r, radius, th.FieldHover)
	case f.Size == Inline:
		Border(gtx, r, radius, th.SwatchEdge) // the colour popup's field: #555555 / #dbdbdb (30.3)
	default:
		Border(gtx, r, radius, th.Border)
	}

	// The text is where a Label in the middle of the field has it.
	face, textSize := th.face(style)
	if f.TextSize > 0 {
		textSize = f.TextSize
	}
	line := lineBox(gtx, textSize)
	width := max(0, size.X-2*pad)
	if f.Stepper && f.Numeric {
		// The text keeps clear of the step buttons, also while they aren't shown.
		width = max(0, size.X-pad-gtx.Dp(stepInset)-gtx.Dp(stepWidth)-gtx.Dp(stepTextGap))
	}
	if f.Suffix != "" {
		width = max(0, size.X-pad-gtx.Dp(suffixPad))
		sgtx := gtx
		sgtx.Constraints = layout.Constraints{Max: image.Pt(gtx.Dp(suffixPad), size.Y)}
		m := op.Record(gtx.Ops)
		d := th.Label(sgtx, f.Suffix, style, th.Text)
		suffix := m.Stop()
		at := op.Offset(image.Pt(size.X-gtx.Dp(suffixPad)+(gtx.Dp(suffixPad)-d.Size.X)/2, (size.Y-d.Size.Y)/2)).Push(gtx.Ops)
		suffix.Add(gtx.Ops)
		at.Pop()
	}
	if f.text == "" && f.Placeholder != "" {
		lgtx := gtx
		lgtx.Constraints = layout.Constraints{Max: image.Pt(width, line)}
		m := op.Record(gtx.Ops)
		var d layout.Dimensions
		if f.Color.A > 0 || f.TextSize > 0 {
			d = f.placeholder(lgtx, th, face, textSize)
		} else {
			d = th.Label(lgtx, f.Placeholder, style, th.Muted)
		}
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

	ink, marked := f.materials(gtx, th)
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
	if f.stepping() {
		f.layoutSteps(gtx, th, size)
	}
	fs.laidOut(gtx, f)
	tellSelection(gtx, &f.editor, f.grabbed, ascent, descent)
	f.grabbed = false

	return layout.Dimensions{Size: size, Baseline: size.Y - top - ascent}
}

// colours is the text's colour and the placeholder's: Color, and it at half its opacity, or the theme's
// (ink).
func (f *TextField) colours(th *Theme) (text, placeholder color.NRGBA) {
	if f.Color.A == 0 {
		return f.ink(th), th.Muted
	}
	placeholder = f.Color
	placeholder.A /= 2
	return f.Color, placeholder
}

// materials is the paint of the text and of the selection behind it.
func (f *TextField) materials(gtx layout.Context, th *Theme) (ink, marked op.CallOp) {
	col, _ := f.colours(th)
	m := op.Record(gtx.Ops)
	paint.ColorOp{Color: col}.Add(gtx.Ops)
	ink = m.Stop()
	m = op.Record(gtx.Ops)
	paint.ColorOp{Color: th.Selection}.Add(gtx.Ops)
	return ink, m.Stop()
}

// placeholder draws the placeholder in its colour (colours) and face, on the first line where the editor
// puts the text.
func (f *TextField) placeholder(gtx layout.Context, th *Theme, face font.Font, size unit.Sp) layout.Dimensions {
	_, col := f.colours(th)
	m := op.Record(gtx.Ops)
	paint.ColorOp{Color: col}.Add(gtx.Ops)
	l := widget.Label{MaxLines: 1}
	if f.Lines {
		l.LineHeight, l.LineHeightScale = size, linesHeight
	}
	return l.Layout(gtx, th.Shaper, face, size, f.Placeholder, m.Stop())
}

// linesHeight is how far apart the lines of a field of Lines are, in ems: Gio's default, which the chart's
// labels of a drawing's text have too.
const linesHeight = 1.2

// layoutLines is Layout for a field of Lines: the editor is laid out first, as high as its lines, and the
// field takes its size.
func (f *TextField) layoutLines(gtx layout.Context, th *Theme, fs *FocusSet) layout.Dimensions {
	face, size := th.face(Roomy)
	if f.TextSize > 0 {
		size = f.TextSize
	}
	f.editor.LineHeight, f.editor.LineHeightScale = size, linesHeight
	ink, marked := f.materials(gtx, th)
	// A caret 2 dp wide (measurements 25.4): Gio's editor draws one of 1 dp, half on each side of its place.
	// The half left of the first letter is cut off by the editor itself; there the caret is drawn twice as
	// wide again. The editor is half a caret wider than its text, so that the caret after the last letter
	// is whole. It is laid out once in a frame, at the width of the last: a change of its least width makes
	// Gio shape the text again, which it does only after an edit that changes the text's width.
	half := gtx.Dp(1)
	maxW := max(0, gtx.Constraints.Max.X)
	lay := func(scale float32, minW int) (op.CallOp, layout.Dimensions) {
		egtx := gtx
		egtx.Metric.PxPerDp *= scale
		egtx.Constraints = layout.Constraints{Min: image.Pt(min(minW, maxW), 0), Max: image.Pt(maxW, max(gtx.Constraints.Max.Y, 1<<20))}
		m := op.Record(gtx.Ops)
		d := f.editor.Layout(egtx, th.Shaper, face, size, ink, marked)
		f.layouts++
		return m.Stop(), d
	}
	scale := float32(2)
	if f.Focused(gtx) && f.editor.CaretCoords().X < 1 {
		scale = 4
	}
	drawn, d := lay(scale, f.linesMin)
	if w := f.textWidth() + half; w != f.linesMin {
		f.linesMin = w
		drawn, d = lay(scale, w)
	}
	w, h := d.Size.X, d.Size.Y
	var hint op.CallOp
	if f.text == "" && f.Placeholder != "" {
		pgtx := gtx
		pgtx.Constraints = layout.Constraints{Max: image.Pt(maxW, gtx.Constraints.Max.Y)}
		m := op.Record(gtx.Ops)
		pd := f.placeholder(pgtx, th, face, size)
		hint = m.Stop()
		w, h = max(w, pd.Size.X), max(h, pd.Size.Y)
	}
	size2 := image.Pt(min(w, maxW), h)
	f.size = size2
	f.inner = image.Rectangle{Max: size2}
	if !gtx.Enabled() {
		f.hovered = false
	}
	defer clip.Rect(image.Rectangle{Max: size2}).Push(gtx.Ops).Pop()
	event.Op(gtx.Ops, f)
	pointer.CursorText.Add(gtx.Ops)
	if f.text == "" && f.Placeholder != "" {
		hint.Add(gtx.Ops)
	}
	drawn.Add(gtx.Ops)
	fs.laidOut(gtx, f)
	ascent, descent := th.extentAt(gtx, face, size)
	tellSelection(gtx, &f.editor, f.grabbed, ascent, descent)
	f.grabbed = false
	return layout.Dimensions{Size: size2}
}

// textWidth is how wide the editor's text is, in device pixels, as last laid out.
func (f *TextField) textWidth() int {
	f.regions = f.editor.Regions(0, f.editor.Len(), f.regions[:0])
	w := 0
	for _, r := range f.regions {
		w = max(w, r.Bounds.Max.X)
	}
	return w
}

// layoutSteps draws the two step buttons of a field of size. They are the field's own: it reads their
// presses with its others, since it takes the pointer at each press.
func (f *TextField) layoutSteps(gtx layout.Context, th *Theme, size image.Point) {
	up, down := f.stepRects(gtx, size)
	for i, r := range [...]image.Rectangle{up, down} {
		icon, name, col := icons.ChevronUp, stepUpName, th.Muted
		if i == 1 {
			icon, name = icons.ChevronDown, stepDownName
		}
		if f.pointer.In(r) {
			Fill(gtx, r, gtx.Dp(stepRadius), th.StepHover)
			col = th.Text
		}
		area := clip.Rect(r).Push(gtx.Ops)
		semantic.Button.Add(gtx.Ops)
		semantic.DescriptionOp(name).Add(gtx.Ops)
		side := gtx.Dp(stepChevron)
		at := op.Offset(image.Pt(r.Min.X+(r.Dx()-side)/2, r.Min.Y+(r.Dy()-side)/2)).Push(gtx.Ops)
		icon.Draw(gtx, stepChevron, col)
		at.Pop()
		area.Pop()
	}
}

// extent is how far the text of a style goes above and below its baseline, in device pixels.
func (th *Theme) extent(gtx layout.Context, st TextStyle) (ascent, descent int) {
	th.shape(gtx, "0", st, 1<<20)
	g, _ := th.Shaper.NextGlyph()
	return g.Ascent.Ceil(), g.Descent.Ceil()
}

// extentAt is extent for a face and a size of the caller's.
func (th *Theme) extentAt(gtx layout.Context, face font.Font, size unit.Sp) (ascent, descent int) {
	th.Shaper.LayoutString(text.Parameters{Font: face, PxPerEm: fixed.I(gtx.Sp(size)), MaxLines: 1, MaxWidth: 1 << 20, Locale: gtx.Locale}, "0")
	g, _ := th.Shaper.NextGlyph()
	for _, ok := th.Shaper.NextGlyph(); ok; _, ok = th.Shaper.NextGlyph() {
	}
	return g.Ascent.Ceil(), g.Descent.Ceil()
}
