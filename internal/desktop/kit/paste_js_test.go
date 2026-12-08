//go:build js

// What the text field does differently in a page. These run in Node:
// GOOS=js GOARCH=wasm go test ./internal/desktop/kit -run InAPage, with Go's lib/wasm on the PATH.

package kit

import (
	"io"
	"strings"
	"testing"

	"gioui.org/io/key"
	"gioui.org/io/transfer"
	"gioui.org/layout"
)

// ⌘C, ⌘X and ⌘V do nothing by themselves in a page: Gio's editor would cut the selection and ask
// navigator.clipboard. The browser's events that follow them do the work, through Selected and Replace.
func TestInAPageTheClipboardKeysAreTheBrowsers(t *testing.T) {
	var f TextField
	w := newForm(t, 1, &f)
	w.do(func(gtx layout.Context) { f.Focus(gtx); f.SetText("hello") })
	w.do(func(layout.Context) { f.editor.SetCaret(4, 1) })
	w.ask(f.Changed)
	for _, name := range []key.Name{"C", "X", "V"} {
		w.Press(name, key.ModShortcut)
		w.Send(transfer.DataEvent{Type: "application/text", Open: func() io.ReadCloser { return io.NopCloser(strings.NewReader("ZZ")) }})
		if f.Text() != "hello" || w.ask(f.Changed) {
			t.Errorf("after the shortcut with %s the field has %q", name, f.Text())
		}
		if got := w.fs.Selected(); got != "ell" {
			t.Errorf("after the shortcut with %s, %q is selected", name, got)
		}
	}
	// The cut event.
	w.fs.Replace("")
	w.Frame()
	if f.Text() != "ho" {
		t.Errorf("after a cut: %q, want %q", f.Text(), "ho")
	}
	// A plain letter is still typed.
	w.Type("x")
	if f.Text() != "hxo" {
		t.Errorf("after x: %q, want %q", f.Text(), "hxo")
	}
}

// What is typed between the frame that asks for the focus and the next one goes after the letters that
// were there, as the letter that opened symbol search. The field is asked what was typed before it is
// laid out, as the shell asks, so its editor has read the frame's events when the focus is asked for and
// gets it only at the frame's end.
func TestInAPageTypingRightAfterTheFocus(t *testing.T) {
	var f TextField
	w := newForm(t, 1, &f)
	w.before = func(gtx layout.Context) {
		f.Focus(gtx)
		f.SetText("")
		f.Insert("B")
		f.Changed(gtx)
	}
	w.Step() // one frame, and no second one before the letters
	w.Type("T")
	w.Type("C")
	if f.Text() != "BTC" {
		t.Errorf("B before the focus and TC right after: %q, want %q", f.Text(), "BTC")
	}
}
