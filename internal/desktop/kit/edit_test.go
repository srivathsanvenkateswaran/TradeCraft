package kit

import (
	"image"
	"io"
	"strings"
	"testing"
	"time"

	"gioui.org/io/input"
	"gioui.org/io/key"
	"gioui.org/io/transfer"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/unit"

	"tradecraft/internal/desktop/theme"
)

// editWindow is a window with one field, on Gio's router itself, which says what was written to the clipboard
// and whether it was asked for.
type editWindow struct {
	router input.Router
	ops    op.Ops
	now    time.Time
	fs     FocusSet
	field  TextField
	th     *Theme
}

// frame lays out a frame, with before run at its start, as the shell runs the menu's commands.
func (w *editWindow) frame(before func(gtx layout.Context)) {
	w.ops.Reset()
	w.now = w.now.Add(16 * time.Millisecond)
	gtx := layout.Context{
		Ops: &w.ops, Constraints: layout.Constraints{Max: image.Pt(300, 100)}, Source: w.router.Source(), Now: w.now,
		Metric: unit.Metric{PxPerDp: 1, PxPerSp: 1},
	}
	if before != nil {
		before(gtx)
	}
	w.field.Layout(gtx, w.th, &w.fs)
	w.router.Frame(&w.ops)
}

// do runs c at the start of a frame and says what Do returned.
func (w *editWindow) do(c EditCommand) (ok bool) {
	w.frame(func(gtx layout.Context) { ok = w.fs.Do(gtx, c) })
	return ok
}

// newEditWindow has a field with "hello" in it and the keyboard, and "ell" selected.
func newEditWindow(t *testing.T, focused bool) *editWindow {
	t.Helper()
	w := &editWindow{th: NewTheme(theme.Dark, shaper)}
	w.frame(func(gtx layout.Context) {
		if focused {
			w.field.Focus(gtx)
		}
		w.field.SetText("hello")
	})
	w.frame(nil)
	w.frame(func(layout.Context) { w.field.editor.SetCaret(1, 4) })
	w.frame(nil)
	if got := w.field.editor.SelectedText(); focused && got != "ell" {
		t.Fatalf("the field has %q selected", got)
	}
	return w
}

func (w *editWindow) clipboard(t *testing.T) (string, bool) {
	t.Helper()
	mime, data, ok := w.router.WriteClipboard()
	if !ok {
		return "", false
	}
	if mime != "application/text" {
		t.Errorf("the clipboard got %q", mime)
	}
	return string(data), true
}

func TestEditCommands(t *testing.T) {
	// Copy writes the selection and leaves the text.
	w := newEditWindow(t, true)
	if !w.do(EditCopy) {
		t.Fatal("Copy found no focused field")
	}
	if got, ok := w.clipboard(t); !ok || got != "ell" || w.field.Text() != "hello" {
		t.Errorf("Copy wrote %q (%v) and left %q", got, ok, w.field.Text())
	}

	// Cut writes it too and takes it out, as an edit that undo takes back.
	w = newEditWindow(t, true)
	if !w.do(EditCut) {
		t.Fatal("Cut found no focused field")
	}
	if got, ok := w.clipboard(t); !ok || got != "ell" || w.field.Text() != "ho" {
		t.Errorf("Cut wrote %q (%v) and left %q", got, ok, w.field.Text())
	}
	if !w.field.changed {
		t.Error("Cut isn't a change")
	}
	if !w.do(EditUndo) {
		t.Fatal("Undo found no focused field")
	}
	if w.field.Text() != "hello" || w.field.editor.SelectedText() != "ell" {
		t.Errorf("Undo after Cut: %q with %q selected", w.field.Text(), w.field.editor.SelectedText())
	}
	if !w.do(EditRedo) || w.field.Text() != "ho" {
		t.Errorf("Redo after Undo: %q", w.field.Text())
	}

	// Select All selects every rune.
	w = newEditWindow(t, true)
	if !w.do(EditSelectAll) {
		t.Fatal("Select All found no focused field")
	}
	if start, end := w.field.editor.Selection(); min(start, end) != 0 || max(start, end) != 5 {
		t.Errorf("Select All selected %d to %d", start, end)
	}

	// Paste asks for the clipboard for the field, which puts what comes in the place of the selection.
	w = newEditWindow(t, true)
	if !w.do(EditPaste) {
		t.Fatal("Paste found no focused field")
	}
	if !w.router.ClipboardRequested() {
		t.Fatal("Paste didn't ask for the clipboard")
	}
	w.router.Queue(transfer.DataEvent{Type: "application/text", Open: func() io.ReadCloser { return io.NopCloser(strings.NewReader("ipp")) }})
	w.frame(nil)
	if w.field.Text() != "hippo" {
		t.Errorf("after Paste the field has %q", w.field.Text())
	}

	// Nothing selected: Copy and Cut write nothing and change nothing, but there was a field to do them.
	w = newEditWindow(t, true)
	w.frame(func(layout.Context) { w.field.editor.SetCaret(2, 2) })
	for _, c := range []EditCommand{EditCopy, EditCut} {
		if !w.do(c) {
			t.Errorf("%v found no focused field", c)
		}
		if got, ok := w.clipboard(t); ok || w.field.Text() != "hello" {
			t.Errorf("%v with nothing selected wrote %q (%v) and left %q", c, got, ok, w.field.Text())
		}
	}

	// With no field focused each returns false and does nothing.
	w = newEditWindow(t, false)
	for _, c := range []EditCommand{EditCut, EditCopy, EditPaste, EditSelectAll, EditUndo, EditRedo} {
		if w.do(c) {
			t.Errorf("%v found a focused field", c)
		}
		if _, ok := w.clipboard(t); ok || w.router.ClipboardRequested() || w.field.Text() != "hello" {
			t.Errorf("%v without a focused field did something: %q", c, w.field.Text())
		}
	}
}

// letter queues a letter typed at the field's selection, as a Mac sends it, to be read in the next frame.
func (w *editWindow) letter(r rune) {
	sel := w.router.EditorState().Selection.Range
	at := min(sel.Start, sel.End) + 1
	w.router.Queue(key.EditEvent{Range: sel, Text: string(r)}, key.SelectionEvent{Start: at, End: at})
}

// A letter typed before a menu command in the same frame comes first, as the field's own ⌘ keys do: the
// menu takes those keys on a Mac, and the command reaches the field before its letters are read.
func TestEditCommandsComeAfterTheLetters(t *testing.T) {
	// Select All selects the letter too.
	w := newEditWindow(t, true)
	w.frame(func(layout.Context) { w.field.editor.SetCaret(5, 5) })
	w.frame(nil)
	w.letter('x')
	w.do(EditSelectAll)
	w.frame(nil)
	if start, end := w.field.editor.Selection(); w.field.Text() != "hellox" || min(start, end) != 0 || max(start, end) != 6 {
		t.Errorf("x then Select All: %q with %d to %d selected", w.field.Text(), start, end)
	}

	// The letter replaces the selection, so Copy has nothing to copy.
	w = newEditWindow(t, true)
	w.letter('x')
	w.do(EditCopy)
	w.frame(nil)
	if got, ok := w.clipboard(t); ok || w.field.Text() != "hxo" {
		t.Errorf("x then Copy wrote %q (%v), and the field has %q", got, ok, w.field.Text())
	}

	// Undo takes back the letter, not the edit before it.
	w = newEditWindow(t, true)
	w.frame(func(layout.Context) { w.field.editor.SetCaret(5, 5) })
	w.frame(nil)
	w.letter('a')
	w.frame(nil)
	w.letter('b')
	w.do(EditUndo)
	w.frame(nil)
	if w.field.Text() != "helloa" {
		t.Errorf("a, b then Undo left %q", w.field.Text())
	}
}

// A Secret field shows a dot for each letter, as a browser's password field, keeps the text it was given,
// and gives nothing to the clipboard: Copy and Cut leave it and the text as they are.
func TestASecretFieldIsMaskedAndNotCopied(t *testing.T) {
	w := newEditWindow(t, true)
	w.field.Secret = true
	w.frame(nil)
	if w.field.editor.Mask != '•' {
		t.Errorf("the editor's mask is %q, want a dot", w.field.editor.Mask)
	}
	if got := w.field.Text(); got != "hello" {
		t.Errorf("the field's text is %q", got)
	}
	for _, c := range []EditCommand{EditCopy, EditCut} {
		w.do(c)
		w.frame(nil)
		if text, ok := w.clipboard(t); ok {
			t.Errorf("command %d wrote %q to the clipboard", c, text)
		}
	}
	if got := w.field.Text(); got != "hello" {
		t.Errorf("Cut changed the text to %q", got)
	}
}
