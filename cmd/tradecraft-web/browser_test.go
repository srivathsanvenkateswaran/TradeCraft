//go:build js && wasm

// Gio's own window and the page's input over a small fake browser (testdata/dom.js), in Node as the other
// tests here: what is typed, as the text field has it in the end.

package main

import (
	_ "embed"
	"image"
	"slices"
	"syscall/js"
	"testing"
	"time"

	"gioui.org/app"
	gioevent "gioui.org/io/event"
	"gioui.org/io/key"
	"gioui.org/io/pointer"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	giotext "gioui.org/text"

	"tradecraft/internal/desktop/fonts"
	"tradecraft/internal/desktop/kit"
	"tradecraft/internal/desktop/theme"
)

//go:embed testdata/dom.js
var fakeBrowser string

// fakePage is a page with a text field at its top, 200 by 34, and under it a place that takes the keyboard
// from the field when it is pressed, as the chart does.
type fakePage struct {
	t       *testing.T
	browser js.Value
	window  *app.Window
	field   kit.TextField
	focus   kit.FocusSet
	frames  int
	before  func(gtx layout.Context) // run at the start of the next frame
	chart   []pointer.Kind           // what the place under the field heard of the mouse
	shorts  []string                 // the shortcuts ⌥L and ⌥D that reached the app
	blurs   int                      // calls of Blur
	touch   []bool                   // calls of SetTouch
}

func (p *fakePage) Selected() string { return p.focus.Selected() }
func (p *fakePage) Replace(text string) {
	p.focus.Replace(text)
	p.window.Invalidate()
}
func (p *fakePage) InField() bool                   { return p.focus.HasField() }
func (p *fakePage) Blur()                           { p.blurs++ }
func (p *fakePage) Pinch(float64, float32, float32) {}
func (p *fakePage) SetTouch(on bool)                { p.touch = append(p.touch, on) }

// newPage opens a page whose field has text and the keyboard, for a visitor on goos.
func newPage(t *testing.T, goos, content string) *fakePage {
	t.Helper()
	kit.SetPlatform(goos)
	p := &fakePage{t: t, browser: js.Global().Call("eval", fakeBrowser), window: new(app.Window)}
	t.Cleanup(func() { p.browser.Call("close") })
	p.window.Option(app.CustomRenderer(true), app.Size(400, 300)) // no WebGL
	watchInput(js.Global(), js.Global().Get("document").Call("getElementById", "giowindow"), p)
	p.before = func(gtx layout.Context) {
		p.field.Focus(gtx)
		p.field.SetText(content)
	}
	th := kit.NewTheme(theme.Dark, giotext.NewShaper(giotext.NoSystemFonts(), giotext.WithCollection(fonts.Collection())))
	go func() {
		var ops op.Ops
		for {
			e, ok := p.window.Event().(app.FrameEvent)
			if !ok {
				continue
			}
			p.layout(app.NewContext(&ops, e), th)
			e.Frame(&ops)
			p.frames++
		}
	}()
	p.settle()
	if got := p.browser.Call("focused").String(); got != "textarea" {
		t.Fatalf("the browser's focus is on the %s at the start", got)
	}
	return p
}

func (p *fakePage) layout(gtx layout.Context, th *kit.Theme) {
	typing := p.focus.Typing(gtx)
	for !typing {
		ev, ok := gtx.Event(key.Filter{Name: "L", Required: key.ModAlt}, key.Filter{Name: "D", Required: key.ModAlt})
		if !ok {
			break
		}
		if e, ok := ev.(key.Event); ok && e.State == key.Press {
			p.shorts = append(p.shorts, string(e.Name))
		}
	}
	if fn := p.before; fn != nil {
		p.before = nil
		fn(gtx)
	}
	fgtx := gtx
	fgtx.Constraints = layout.Constraints{Max: image.Pt(200, 300)}
	p.field.Layout(fgtx, th, &p.focus)

	for {
		ev, ok := gtx.Event(pointer.Filter{Target: &p.chart, Kinds: pointer.Press | pointer.Drag | pointer.Release | pointer.Cancel})
		if !ok {
			break
		}
		if e, ok := ev.(pointer.Event); ok {
			p.chart = append(p.chart, e.Kind)
			if e.Kind == pointer.Press {
				gtx.Execute(key.FocusCmd{})
			}
		}
	}
	defer clip.Rect(image.Rect(0, 100, 400, 300)).Push(gtx.Ops).Pop()
	gioevent.Op(gtx.Ops, &p.chart)
}

// settle waits for a few frames: what one puts off to the next has happened then.
func (p *fakePage) settle() {
	p.t.Helper()
	deadline := time.Now().Add(20 * time.Second)
	for until := p.frames + 4; p.frames < until; {
		p.window.Invalidate()
		time.Sleep(2 * time.Millisecond) // the browser's turn
		if time.Now().After(deadline) {
			p.t.Fatal("the page draws nothing")
		}
	}
}

// do is one thing that the user does (testdata/dom.js), and the frames after it. It says what the browser
// answered.
func (p *fakePage) do(what string, args ...any) js.Value {
	p.t.Helper()
	v := p.browser.Call(what, args...)
	p.settle()
	return v
}

// typed types each letter of s, with frames between them.
func (p *fakePage) typed(s string) {
	p.t.Helper()
	for _, r := range s {
		p.do("key", string(r), "")
	}
}

func (p *fakePage) want(when, text string) {
	p.t.Helper()
	if got := p.field.Text(); got != text {
		p.t.Errorf("%s: the field has %q, want %q", when, got, text)
	}
}

// shortcut is the key that select all has in Gio's editor: Command or Ctrl, by navigator.platform, which is
// the system's that the test runs on.
func shortcut() string {
	if key.ModShortcut == key.ModCommand {
		return "meta"
	}
	return "ctrl"
}

func TestTypingInThePage(t *testing.T) {
	p := newPage(t, "darwin", "")
	p.typed("abc")
	p.want("typed slowly", "abc")
	for _, r := range "defg" { // with no frame between them
		p.browser.Call("key", string(r), "")
	}
	p.settle()
	p.want("typed fast", "abcdefg")
	p.do("key", "ArrowLeft", "ArrowLeft")
	p.do("key", "Backspace", "Backspace")
	p.want("the left arrow and Backspace", "abcdeg")
}

// The browser's own undo changes Gio's text area, and Gio would take all of that for typed. It is
// cancelled for the key and for the Edit menu.
func TestTheBrowsersUndoIsCancelled(t *testing.T) {
	p := newPage(t, "darwin", "")
	p.typed("abc")
	if !p.do("key", "z", "KeyZ", "meta").Bool() {
		t.Error("the browser has its own undo for the key")
	}
	p.want("Command Z", "ab")
	p.do("undo")
	p.want("Undo of the browser's menu", "ab")
	p.typed("d")
	p.want("typing after it", "abd")
}

// What an input method composes and commits, in Chrome's order of the events and in Safari's. Safari sends
// the committed text only with the events that end the composition, and it may be shorter than what was
// composed. An accent on a Mac is a composition too.
func TestAnInputMethodInThePage(t *testing.T) {
	for _, safari := range []bool{false, true} {
		name := "Chrome"
		if safari {
			name = "Safari"
		}
		t.Run(name, func(t *testing.T) {
			p := newPage(t, "darwin", "")
			p.typed("x")
			p.do("compose", "に")
			p.do("compose", "にほん")
			p.want("composing", "xにほん")
			p.do("commit", "日本", safari)
			p.want("committed", "x日本")
			p.typed("y")
			p.want("typed after it", "x日本y")

			p.do("compose", "ab")
			p.do("commit", "", safari)
			p.want("given up", "x日本y")
			p.typed("z")
			p.want("typed after that", "x日本yz")

			p.do("compose", "´")
			p.do("commit", "é", safari)
			p.typed("t")
			p.want("an accent", "x日本yzét")

			// In the middle of the text, and with no frame between the events.
			p.do("key", "ArrowLeft", "ArrowLeft")
			p.browser.Call("compose", "k")
			p.browser.Call("compose", "か")
			p.browser.Call("commit", "蚊", safari)
			p.settle()
			p.want("in the text", "x日本yzé蚊t")
			p.browser.Call("compose", "ab")
			p.browser.Call("commit", "", safari)
			p.settle()
			p.want("given up in the text", "x日本yzé蚊t")

			// Over a selection.
			p.do("key", "a", "KeyA", shortcut())
			p.do("compose", "ab")
			p.do("commit", "c", safari)
			p.typed("d")
			p.want("over everything", "cd")

			// The window goes in the middle of it, and the browser ends the composition as it was.
			p.do("compose", "ef")
			p.browser.Call("leave")
			p.do("commit", "ef", safari)
			p.do("comeBack")
			p.typed("g")
			p.want("the window left", "cdefg")
		})
	}
}

// The page's window or tab loses the focus and gets it back: the field that had the keyboard has it still.
func TestTypingAfterTheWindowComesBack(t *testing.T) {
	p := newPage(t, "darwin", "")
	focused := func(when, want string) {
		t.Helper()
		if got := p.browser.Call("focused").String(); got != want {
			t.Errorf("%s: the browser's focus is on the %s, want the %s", when, got, want)
		}
	}
	p.typed("ab")
	p.do("leave")
	if p.blurs != 1 {
		t.Errorf("the app heard %d times that the page lost the keyboard, want once", p.blurs)
	}
	p.do("comeBack")
	focused("back", "textarea")
	p.typed("c")
	p.want("with the keyboard", "abc")

	// No frame between coming back and the letter.
	p.do("leave")
	p.browser.Call("comeBack")
	p.do("key", "d", "KeyD")
	p.want("and a letter at once", "abcd")

	// A click on the field brings the window back.
	p.do("leave")
	p.browser.Call("comeBack")
	p.do("press", 190, 17)
	p.do("release", 190, 17)
	focused("back with a click on the field", "textarea")
	p.typed("e")
	p.want("with a click on the field", "abcde")

	// A click on the chart does, which takes the keyboard from the field. It is a whole click, and what is
	// typed after it is the app's.
	p.do("leave")
	p.chart = nil
	p.browser.Call("comeBack")
	p.do("press", 200, 200)
	p.do("release", 200, 200)
	focused("back with a click on the chart", "body")
	if len(p.chart) < 2 || p.chart[0] != pointer.Press || p.chart[1] != pointer.Release {
		t.Errorf("the chart heard %v, want a press and its release first", p.chart)
	}
	p.do("key", "¬", "KeyL", "alt")
	p.want("with a click on the chart", "abcde")
	if !slices.Equal(p.shorts, []string{"L"}) {
		t.Errorf("the app heard the shortcuts %q, want L", p.shorts)
	}

	// The app's field lost the keyboard before, so the page's has nothing to get back.
	p.do("leave")
	p.do("comeBack")
	focused("back with no field", "body")
}

// The window loses the focus while the mouse's button is down in the field. That press is over, whether or
// not its release ever comes, and the field has the keyboard when the window is back.
func TestTheWindowLeavesUnderAPress(t *testing.T) {
	p := newPage(t, "darwin", "")
	p.typed("ab")
	p.do("press", 190, 17)
	p.do("leave")
	p.do("comeBack")
	p.typed("c")
	p.want("back", "abc")

	// The press took the keyboard from the field, and Gio hears of that when the window goes.
	p.chart = nil
	p.do("press", 200, 200)
	p.do("leave")
	if want := []pointer.Kind{pointer.Press, pointer.Cancel}; !slices.Equal(p.chart, want) {
		t.Errorf("the chart heard %v, want %v", p.chart, want)
	}
}

// heard is what the place under the field heard of the mouse and the fingers since the last call, with a
// drag once however many moves it had.
func (p *fakePage) heard() []pointer.Kind {
	k := slices.Compact(p.chart)
	p.chart = nil
	return k
}

// A drag goes on outside the page, and its release there ends it. The mouse that comes back with no button
// down drags nothing.
func TestAPressThatIsReleasedOutsideThePage(t *testing.T) {
	p := newPage(t, "darwin", "abcdef")
	hears := func(when string, want ...pointer.Kind) {
		t.Helper()
		if got := p.heard(); !slices.Equal(got, want) {
			t.Errorf("%s: the chart heard %v, want %v", when, got, want)
		}
	}
	p.do("press", 200, 200) // takes the keyboard from the field
	p.do("release", 200, 200)
	p.heard()

	p.do("press", 200, 200)
	hears("pressed", pointer.Press)
	p.do("move", 200, -80, true)
	hears("moved over the tab bar", pointer.Drag)
	p.do("move", 450, 200, true)
	hears("moved beside the page", pointer.Drag)
	p.do("release", 450, -80)
	hears("released there", pointer.Drag, pointer.Release)
	p.do("move", 200, 200, false)
	p.do("move", 300, 200, false)
	hears("back with no button down")

	// A release that no move comes before, as Chrome's developer tools send it.
	p.do("press", 200, 200)
	p.browser.Call("release", 200, -80)
	p.settle()
	hears("released outside at once", pointer.Press, pointer.Drag, pointer.Release)

	// A press outside is none of the app's, nor is its release.
	p.do("move", 450, 200, true)
	p.do("release", 450, 200)
	hears("pressed and released outside")
}

func TestASelectionThatIsReleasedOutsideThePage(t *testing.T) {
	p := newPage(t, "darwin", "abcdef")
	p.do("press", 190, 17)
	p.do("move", 190, -80, true)
	p.do("release", 190, -80)
	p.do("move", 5, 17, false)
	if got := p.Selected(); got != "" {
		t.Errorf("moving over the field with no button down selects %q", got)
	}
	p.typed("g")
	p.want("typed after it", "abcdefg")

	p.do("press", 190, 17)
	p.do("move", -40, 17, true)
	if got := p.Selected(); got != "abcdefg" {
		t.Errorf("a selection that goes on outside the page has %q", got)
	}
	p.do("release", -40, 17)
}

// A finger comes down while the mouse's button is. The mouse's press is over, and its release, which Gio
// isn't told of, leaves nothing behind for the next click.
func TestAFingerUnderAPressOfTheMouse(t *testing.T) {
	p := newPage(t, "darwin", "")
	hears := func(when string, want ...pointer.Kind) {
		t.Helper()
		if got := p.heard(); !slices.Equal(got, want) {
			t.Errorf("%s: the chart heard %v, want %v", when, got, want)
		}
	}
	p.heard()               // Gio's cancel at the start
	p.do("press", 200, 200) // takes the keyboard from the field
	hears("the mouse", pointer.Press)
	p.do("fingerDown", 300, 200, 5)
	hears("a finger", pointer.Cancel, pointer.Press)
	p.do("release", 200, 200)
	hears("the mouse let go")
	p.do("fingerUp", 300, 200, 5)
	hears("the finger lifted", pointer.Release, pointer.Cancel) // and the field's late blur
	p.do("move", 210, 200, false)
	p.do("press", 210, 200)
	p.do("release", 210, 200)
	hears("a click", pointer.Press, pointer.Release)
}

// The window loses the focus under a press that took the keyboard from nothing. The press is over, and is
// no click.
func TestTheWindowLeavesUnderADrag(t *testing.T) {
	p := newPage(t, "darwin", "")
	p.do("press", 200, 200)
	p.do("release", 200, 200)
	p.heard()
	p.do("press", 200, 200)
	p.do("leave")
	if got, want := p.heard(), []pointer.Kind{pointer.Press, pointer.Cancel}; !slices.Equal(got, want) {
		t.Errorf("the chart heard %v, want %v", got, want)
	}
	p.do("comeBack")
	p.do("move", 210, 200, false)
	p.do("move", 300, 200, false)
	if got := p.heard(); len(got) > 0 {
		t.Errorf("back with no button down the chart hears %v", got)
	}
}

// What is typed, or composed, over a selection takes its place and is in its order, from whichever end the
// selection was made.
func TestTypingOverASelection(t *testing.T) {
	for _, c := range []struct {
		name  string
		to    int // the arrows to the place where the selection starts, from the text's start
		arrow string
	}{
		{"made to the right", 1, "ArrowRight"},
		{"made to the left", 4, "ArrowLeft"},
	} {
		p := newPage(t, "darwin", "abcde")
		selected := func() {
			t.Helper()
			p.do("key", "ArrowLeft", "ArrowLeft", "meta")
			for range c.to {
				p.do("key", "ArrowRight", "ArrowRight")
			}
			for range 3 {
				p.do("key", c.arrow, c.arrow, "shift")
			}
			if got := p.Selected(); got != "bcd" {
				t.Fatalf("%s: %q is selected, want bcd", c.name, got)
			}
		}
		selected()
		p.typed("xyz")
		p.want("typed over a selection "+c.name, "axyze")
		for range 3 {
			p.do("key", "z", "KeyZ", "meta")
		}
		p.want("undone", "abcde")
		selected()
		p.do("compose", "n")
		p.do("compose", "に")
		p.do("commit", "に", false)
		p.want("composed over a selection "+c.name, "aにe")
	}

	// All of the text, as a field has it selected that gets the keyboard with it.
	p := newPage(t, "darwin", "abc")
	p.before = func(layout.Context) { p.field.SelectAll() }
	p.settle()
	p.do("compose", "´")
	p.do("commit", "é", false)
	p.typed("t")
	p.want("an accent over everything", "ét")
}

// On a keyboard for another alphabet the editing keys have its letters, and are known by their place. What
// is typed is what the keyboard says.
func TestAnotherAlphabetInThePage(t *testing.T) {
	mod, goos := shortcut(), "windows"
	if mod == "meta" {
		goos = "darwin"
	}
	p := newPage(t, goos, "")
	p.do("key", "ф", "KeyA")
	p.do("key", "я", "KeyZ")
	p.want("typed", "фя")
	if !p.do("key", "я", "KeyZ", mod).Bool() {
		t.Error("the browser has its own undo")
	}
	p.want("undo", "ф")
	p.do("key", "Я", "KeyZ", mod+" shift")
	p.want("redo", "фя")
	p.do("key", "ф", "KeyA", mod)
	if got := p.Selected(); got != "фя" {
		t.Errorf("after select all %q is selected", got)
	}
	p.do("key", "у", "KeyE")
	p.want("typed over it", "у")
}

// ⌥ with a letter is the app's where it is one of its shortcuts, and the browser's otherwise.
func TestAltInThePage(t *testing.T) {
	p := newPage(t, "windows", "")
	p.do("press", 200, 200)
	p.do("release", 200, 200)
	if !p.do("key", "l", "KeyL", "alt").Bool() {
		t.Error("Alt+L isn't cancelled")
	}
	if !p.do("key", "d", "KeyD", "alt").Bool() {
		t.Error("Alt+D (the data window) isn't cancelled: the browser's address bar takes it")
	}
	if p.do("key", "x", "KeyX", "alt").Bool() {
		t.Error("Alt+X, which the app has no use for, is cancelled")
	}
	if !slices.Equal(p.shorts, []string{"L", "D"}) {
		t.Errorf("the app heard %q with Alt, want L and D", p.shorts)
	}
}

// A paste goes over the selection, with what was typed right before and right after it in its place, and one
// with no field isn't there any more for the next one.
func TestAPasteInThePage(t *testing.T) {
	p := newPage(t, "darwin", "")
	p.browser.Call("key", "a", "KeyA")
	p.browser.Call("paste", "bc\n")
	p.settle()
	p.typed("d")
	p.want("typed, pasted and typed", "abcd")
	p.do("key", "ArrowLeft", "ArrowLeft", "shift")
	if got := p.do("copy").String(); got != "d" {
		t.Errorf("a copy has %q, want d", got)
	}
	if got := p.do("cut").String(); got != "d" {
		t.Errorf("a cut has %q, want d", got)
	}
	p.want("cut", "abc")

	p.do("press", 200, 200)
	p.do("release", 200, 200)
	p.do("paste", "x")
	p.do("press", 190, 17)
	p.do("release", 190, 17)
	p.want("pasted on the chart", "abc")
}

// Ctrl+Y is redo in a field on Windows and Linux, as in every field there. ⌘Y on a Mac is the browser's.
func TestRedoWithY(t *testing.T) {
	p := newPage(t, "windows", "")
	p.typed("ab")
	p.do("key", "z", "KeyZ", "ctrl")
	p.want("undo", "a")
	if !p.do("key", "y", "KeyY", "ctrl").Bool() {
		t.Error("the browser has its own redo")
	}
	p.want("Ctrl+Y on Windows", "ab")

	p = newPage(t, "darwin", "")
	p.typed("ab")
	p.do("key", "z", "KeyZ", "meta")
	if p.do("key", "y", "KeyY", "meta").Bool() {
		t.Error("Command Y is cancelled")
	}
	p.want("Command Y on a Mac", "a")
}

// newLinesPage is newPage with a field of several lines: the text box on the chart (kit.TextField.Lines).
func newLinesPage(t *testing.T, goos string) *fakePage {
	t.Helper()
	p := newPage(t, goos, "")
	p.before = func(layout.Context) { p.field.Lines = true }
	p.settle()
	return p
}

// A field of several lines in the page, as the text box on the chart is: typed slowly and fast, Enter for a new
// line, Backspace, a paste of several lines, an input method and other alphabets.
func TestTypingSeveralLinesInThePage(t *testing.T) {
	p := newLinesPage(t, "darwin")
	p.typed("ab")
	p.do("key", "Enter", "Enter")
	for _, r := range "cd" { // with no frame between them
		p.browser.Call("key", string(r), "")
	}
	p.settle()
	p.want("Enter and typed fast", "ab\ncd")
	p.do("key", "Enter", "Enter", "shift")
	p.want("Shift and Enter", "ab\ncd\n")
	p.do("key", "Backspace", "Backspace")
	p.want("Backspace", "ab\ncd")
	p.do("paste", "x\r\ny\rz")
	p.want("a paste of several lines", "ab\ncdx\ny\nz")
	p.do("key", "Enter", "Enter")
	p.typed("Привет مرحبا")
	p.want("other alphabets", "ab\ncdx\ny\nz\nПривет مرحبا")
	p.do("compose", "に")
	p.do("compose", "にほん")
	p.do("commit", "日本", false)
	p.typed("!")
	p.want("an input method", "ab\ncdx\ny\nz\nПривет مرحبا日本!")
	// The last line is wider than the one above it: the up arrow goes to that line's end.
	p.do("key", "ArrowUp", "ArrowUp")
	p.typed("^")
	p.want("the up arrow", "ab\ncdx\ny\nz^\nПривет مرحبا日本!")
}

// Esc in a field of several lines gives up the keyboard and keeps the text.
func TestEscInAFieldOfSeveralLinesInThePage(t *testing.T) {
	p := newLinesPage(t, "windows")
	p.typed("a")
	p.do("key", "Enter", "Enter")
	p.typed("b")
	p.do("key", "Escape", "Escape")
	p.want("Esc", "a\nb")
	// Esc gives the keyboard back to the page: Gio's text area loses the browser's focus, as with a click on the
	// chart, and the keys are the window's again.
	if got := p.browser.Call("focused").String(); got != "body" {
		t.Errorf("the browser's focus is on the %s", got)
	}
	if p.InField() {
		t.Error("the field has the keyboard after Esc")
	}
}

// ⌘⌫, ⌘← and ⌘→ in a field of several lines act on the caret's line in the page, as in a browser's text area.
func TestLineKeysInAFieldOfSeveralLinesInThePage(t *testing.T) {
	p := newLinesPage(t, "darwin")
	p.typed("ab")
	p.do("key", "Enter", "Enter")
	p.typed("cd")
	p.do("key", "Backspace", "Backspace", "meta")
	p.want("⌘⌫", "ab\n")
	p.typed("cd")
	p.do("key", "ArrowLeft", "ArrowLeft", "meta")
	p.typed("x")
	p.want("⌘←", "ab\nxcd")
	p.do("key", "ArrowRight", "ArrowRight", "meta")
	p.typed("y")
	p.want("⌘→", "ab\nxcdy")
	p.do("key", "ArrowUp", "ArrowUp", "meta")
	p.typed("<")
	p.want("⌘↑", "<ab\nxcdy")
	p.do("key", "ArrowDown", "ArrowDown", "meta")
	p.typed(">")
	p.want("⌘↓", "<ab\nxcdy>")
	p.do("key", "ArrowUp", "ArrowUp") // to the end of the shorter line above
	p.do("key", "ArrowLeft", "ArrowLeft")
	p.do("key", "ArrowLeft", "ArrowLeft")
	p.do("key", "Delete", "Delete", "meta")
	p.want("⌘⌦", "<\nxcdy>")
	p.do("key", "Delete", "Delete", "meta")
	p.want("⌘⌦ at a line's end", "<xcdy>")
}
