package kit

import (
	"fmt"
	"image"
	"io"
	"slices"
	"strings"
	"testing"
	"time"

	"gioui.org/io/key"
	"gioui.org/io/transfer"
	"gioui.org/layout"

	"tradecraft/internal/desktop/kit/kittest"
	"tradecraft/internal/desktop/theme"
)

// editorWindow is a window with a code editor in all of it, which has the keyboard after a click.
type editorWindow struct {
	*kittest.Window
	e  *CodeEditor
	fs *FocusSet
	// typing is what the window's FocusSet said at the start of the last frame.
	typing bool
}

func newEditorWindow(t *testing.T, text string) *editorWindow {
	ew := &editorWindow{e: &CodeEditor{}, fs: &FocusSet{}}
	ew.e.Focus = ew.fs
	ew.e.SetText(text)
	th := NewTheme(theme.Dark, shaper)
	th.Host = &Host{}
	ew.Window = kittest.New(t, image.Pt(640, 400), 1, func(gtx layout.Context) {
		ew.typing = ew.fs.Typing(gtx)
		ew.e.Layout(gtx, th)
		th.Host.Layout(gtx, th)
	})
	return ew
}

// focus clicks in the text, at the end of the first line.
func (ew *editorWindow) focus(t *testing.T) {
	t.Helper()
	ew.Click(600, 5)
	ew.Frame()
	if !ew.e.Focused() {
		t.Fatal("a click in the editor doesn't give it the keyboard")
	}
}

// Typing goes where the caret is; Enter keeps the line's indent; undo takes back what was typed, a burst at
// a time, and redo brings it again. Changed is whether the text isn't what SetText gave or Saved marked.
func TestCodeEditorTypesAndUndoes(t *testing.T) {
	ew := newEditorWindow(t, "  const a = 1")
	if ew.e.Changed() {
		t.Fatal("a new text is changed")
	}
	ew.focus(t)
	if line, col := ew.e.Caret(); line != 1 || col != 14 {
		t.Fatalf("after a click at the first line's end the caret is at line %d, column %d", line, col)
	}
	ew.Type(";")
	ew.Frame()
	if !ew.typing {
		t.Error("the window's FocusSet doesn't say that the editor types")
	}
	ew.Press(key.NameReturn, 0)
	ew.Type("let b")
	ew.Frame()
	if got, want := ew.e.Text(), "  const a = 1;\n  let b"; got != want {
		t.Fatalf("the text is %q, want %q", got, want)
	}
	if !ew.e.Changed() {
		t.Error("an edited text isn't changed")
	}
	ew.e.Saved()
	if ew.e.Changed() {
		t.Error("a saved text is changed")
	}
	ew.Press("Z", key.ModShortcut)
	ew.Frame()
	if got, want := ew.e.Text(), "  const a = 1;\n  "; got != want {
		t.Fatalf("after one undo the text is %q, want %q", got, want)
	}
	if !ew.e.Changed() {
		t.Error("a text undone to before its save isn't changed")
	}
	ew.Press("Z", key.ModShortcut)
	ew.Press("Z", key.ModShortcut)
	ew.Frame()
	if got, want := ew.e.Text(), "  const a = 1"; got != want {
		t.Fatalf("after three undos the text is %q, want %q", got, want)
	}
	ew.Press("Z", key.ModShortcut|key.ModShift)
	ew.Press("Z", key.ModShortcut|key.ModShift)
	ew.Press("Z", key.ModShortcut|key.ModShift)
	ew.Frame()
	if got, want := ew.e.Text(), "  const a = 1;\n  let b"; got != want {
		t.Fatalf("after three redos the text is %q, want %q", got, want)
	}
	if ew.e.Changed() {
		t.Error("a text redone to its save is changed")
	}
	// Backspace takes a letter, and ⌘S asks for a save once.
	ew.Press(key.NameDeleteBackward, 0)
	ew.Press("S", key.ModShortcut)
	ew.Frame()
	if got := ew.e.Text(); !strings.HasSuffix(got, "let ") {
		t.Errorf("after Backspace the text is %q", got)
	}
	if !ew.e.SaveAsked() || ew.e.SaveAsked() {
		t.Error("⌘S in the editor asks for a save once")
	}
}

// Tab with lines selected indents them all by two spaces, and ⇧Tab takes two away; Tab alone types spaces to
// the next stop.
func TestCodeEditorTabIndentsTheSelection(t *testing.T) {
	ew := newEditorWindow(t, "a\nb\n  c\nd")
	ew.focus(t)
	ew.Press(key.NameDownArrow, key.ModShift)
	ew.Press(key.NameDownArrow, key.ModShift)
	ew.Frame()
	if got := ew.e.SelectedText(); got != "\nb\n " { // the caret keeps its column
		t.Fatalf("two lines down with Shift select %q", got)
	}
	ew.Send(key.Event{Name: key.NameTab, State: key.Press})
	ew.Frame()
	if got, want := ew.e.Text(), "  a\n  b\n    c\nd"; got != want {
		t.Fatalf("Tab gave %q, want %q", got, want)
	}
	ew.Send(key.Event{Name: key.NameTab, Modifiers: key.ModShift, State: key.Press})
	ew.Send(key.Event{Name: key.NameTab, Modifiers: key.ModShift, State: key.Press})
	ew.Frame()
	if got, want := ew.e.Text(), "a\nb\nc\nd"; got != want {
		t.Fatalf("⇧Tab twice gave %q, want %q", got, want)
	}
	// One undo takes one of them back.
	ew.Press("Z", key.ModShortcut)
	ew.Frame()
	if got, want := ew.e.Text(), "a\nb\n  c\nd"; got != want {
		t.Fatalf("undo gave %q, want %q", got, want)
	}
	// Without a selection Tab types to the next stop.
	ew.Press(key.NameDownArrow, 0) // the caret, at the selection's end in line 3, goes to line 4
	ew.Press(key.NameEnd, 0)
	ew.Send(key.Event{Name: key.NameTab, State: key.Press})
	ew.Frame()
	if got, want := ew.e.Text(), "a\nb\n  c\nd "; got != want {
		t.Fatalf("Tab after one letter gave %q, want %q", got, want)
	}
}

// ⌘F opens the find field with the keyboard; what is typed there is found without regard to case, counted,
// and the first match from the caret on is selected; Enter goes to the next one, round and round; Esc closes
// the field and the editor has the keyboard again.
func TestCodeEditorFind(t *testing.T) {
	ew := newEditorWindow(t, "const sma = ta.sma(close, 14)\nplot(SMA)\n// no more")
	ew.focus(t)
	ew.Press(key.NameHome, key.ModShortcut)
	ew.Press("F", key.ModShortcut)
	ew.Frame()
	ew.Frame()
	if !ew.e.Finding() {
		t.Fatal("⌘F doesn't open the find field")
	}
	ew.Type("sma")
	ew.Frame()
	ew.Frame()
	if n := ew.e.Matches(); n != 3 {
		t.Fatalf("%d matches of sma, want 3", n)
	}
	if _, ok := ew.Find("1 of 3"); !ok {
		t.Errorf("the count isn't shown: %v", ew.Texts())
	}
	if got := ew.e.SelectedText(); got != "sma" {
		t.Fatalf("the first match isn't selected: %q", got)
	}
	ew.Press(key.NameReturn, 0)
	ew.Frame()
	ew.Press(key.NameReturn, 0)
	ew.Frame()
	if line, _ := ew.e.Caret(); line != 2 || ew.e.SelectedText() != "SMA" {
		t.Fatalf("after Enter twice the caret is in line %d with %q selected", line, ew.e.SelectedText())
	}
	ew.Press(key.NameReturn, 0)
	ew.Frame()
	if line, col := ew.e.Caret(); line != 1 || col != 10 {
		t.Errorf("after the last match Enter goes to line %d, column %d, want the first one's end", line, col)
	}
	ew.Press(key.NameEscape, 0)
	ew.Frame()
	ew.Frame()
	if ew.e.Finding() || !ew.e.Focused() {
		t.Errorf("after Esc the field is open %v and the editor has the keyboard %v", ew.e.Finding(), ew.e.Focused())
	}
}

// A file of 5,000 lines: a letter typed in its middle is laid out in under 4 ms, since only the lines in view
// are shaped, coloured and drawn.
func TestALongFileTypesFast(t *testing.T) {
	var b strings.Builder
	for i := 0; i < 5000; i++ {
		fmt.Fprintf(&b, "  const value%d = ta.sma(close, %d) /* line */ + `t${%d}` // comment\n", i, i%200+1, i)
	}
	ew := newEditorWindow(t, b.String())
	ew.focus(t)
	for i := 0; i < 60; i++ {
		ew.Press(key.NamePageDown, 0)
	}
	ew.Frame()
	if line, _ := ew.e.Caret(); line < 1000 {
		t.Fatalf("after 60 pages down the caret is in line %d", line)
	}
	if n := ew.e.drawn; n > 40 {
		t.Fatalf("a frame drew %d lines of a window 400 high", n)
	}
	var times []time.Duration
	for i := 0; i < 30; i++ {
		start := time.Now()
		ew.Type("x")
		ew.Frame()
		times = append(times, time.Since(start))
	}
	slices.Sort(times)
	median := times[len(times)/2]
	t.Logf("a keystroke's frame: median %v, slowest %v", median, times[len(times)-1])
	if limit := 4 * time.Millisecond; median > limit && !raceEnabled {
		t.Errorf("a keystroke's frame takes %v, want under %v", median, limit)
	}
	if got := ew.e.Text(); !strings.Contains(got, strings.Repeat("x", 30)) {
		t.Error("the letters aren't in the text")
	}
}

// Copy, cut and paste by the window's own clipboard on the desktop, and by the page's copy, cut and paste
// events in a browser, which go through the FocusSet (stage 1c).
func TestCopyAndPasteInTheEditor(t *testing.T) {
	ew := newEditorWindow(t, "one\ntwo")
	ew.focus(t)
	ew.Press("A", key.ModShortcut)
	ew.Press("C", key.ModShortcut)
	ew.Frame()
	if _, data, ok := ew.WriteClipboard(); !ok || string(data) != "one\ntwo" {
		t.Fatalf("⌘C wrote %q to the clipboard (%v)", data, ok)
	}
	// A page asks the FocusSet for the selection at its copy event, and gives it the text of a paste.
	if got := ew.fs.Selected(); got != "one\ntwo" {
		t.Errorf("the FocusSet's selection is %q", got)
	}
	if !ew.fs.HasField() {
		t.Error("the FocusSet doesn't know of the editor's focus")
	}
	ew.Press(key.NameEnd, key.ModShortcut)
	ew.Frame()
	ew.fs.Replace(" three\nfour")
	ew.Frame()
	ew.Frame()
	if got, want := ew.e.Text(), "one\ntwo three\nfour"; got != want {
		t.Fatalf("after the page's paste the text is %q, want %q", got, want)
	}
	// The desktop's ⌘V asks for the clipboard, whose text comes as a transfer.
	ew.Press("V", key.ModShortcut)
	ew.Frame()
	ew.Send(transfer.DataEvent{Type: "application/text", Open: func() io.ReadCloser { return io.NopCloser(strings.NewReader("\r\nfive")) }})
	ew.Frame()
	if got, want := ew.e.Text(), "one\ntwo three\nfour\nfive"; got != want {
		t.Fatalf("after ⌘V the text is %q, want %q", got, want)
	}
	// ⌘X cuts the selection.
	ew.Press(key.NameLeftArrow, key.ModShift)
	ew.Press(key.NameLeftArrow, key.ModShift)
	ew.Press("X", key.ModShortcut)
	ew.Frame()
	if _, data, ok := ew.WriteClipboard(); !ok || string(data) != "ve" || !strings.HasSuffix(ew.e.Text(), "\nfi") {
		t.Errorf("⌘X wrote %q and left %q", data, ew.e.Text())
	}
}

// An input method's composition is one step of undo: "n" typed and then replaced by "に" goes back in one
// undo to the text before it, not to the "n" it passed through.
func TestCodeEditorCompositionIsOneUndo(t *testing.T) {
	ew := newEditorWindow(t, "x = ")
	ew.focus(t)
	ew.Send(key.EditEvent{Range: key.Range{Start: 4, End: 4}, Text: "n"}, key.SelectionEvent{Start: 5, End: 5})
	ew.Frame()
	ew.Send(key.EditEvent{Range: key.Range{Start: 4, End: 5}, Text: "に"}, key.SelectionEvent{Start: 5, End: 5})
	ew.Frame()
	if got := ew.e.Text(); got != "x = に" {
		t.Fatalf("after the composition the text is %q", got)
	}
	ew.Press("Z", key.ModShortcut)
	ew.Frame()
	if got := ew.e.Text(); got != "x = " {
		t.Errorf("one undo after the composition gives %q, want %q", got, "x = ")
	}
	ew.Press("Z", key.ModShortcut|key.ModShift)
	ew.Frame()
	if got := ew.e.Text(); got != "x = に" {
		t.Errorf("redo gives %q", got)
	}
}
