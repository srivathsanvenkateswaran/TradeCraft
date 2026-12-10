//go:build js && wasm

package main

import (
	"syscall/js"
	"testing"
)

type selecting struct{ text string }

func (s selecting) Selected() string { return s.text }
func (selecting) Replace(string)     {}

// The copy event that the app's own copy command fires is not a copy of the text field's selection.
func TestOwnCopyIsNotAFieldsCopy(t *testing.T) {
	target := js.Global().Get("EventTarget").New()
	watchClipboard(target, selecting{"in the field"})
	set := ""
	send := func() {
		data := js.Global().Get("Object").New()
		data.Set("setData", js.FuncOf(func(_ js.Value, a []js.Value) any { set = a[1].String(); return nil }))
		target.Call("dispatchEvent", event("copy", map[string]any{"clipboardData": data}))
	}
	send()
	if set != "in the field" {
		t.Fatalf("a copy with a selection put %q on the clipboard", set)
	}
	set = ""
	copying.Store(true)
	send()
	copying.Store(false)
	if set != "" {
		t.Errorf("the app's own copy was taken as a field's: %q", set)
	}
}

// A page with no navigator.clipboard copies by the browser's copy command, from a field that holds the text,
// and puts the focus back where it was; a page that has the clipboard leaves the copy to Gio.
func TestCopyTextWithoutAClipboard(t *testing.T) {
	g := js.Global()
	var copied, focused []string
	var removed bool
	field := g.Get("Object").New()
	field.Set("style", g.Get("Object").New())
	field.Set("focus", js.FuncOf(func(js.Value, []js.Value) any { focused = append(focused, "field"); return nil }))
	field.Set("select", js.FuncOf(func(js.Value, []js.Value) any { return nil }))
	var sel []int
	field.Set("setAttribute", js.FuncOf(func(js.Value, []js.Value) any { return nil }))
	field.Set("setSelectionRange", js.FuncOf(func(_ js.Value, a []js.Value) any { sel = []int{a[0].Int(), a[1].Int()}; return nil }))
	area := g.Get("Object").New()
	area.Set("focus", js.FuncOf(func(js.Value, []js.Value) any { focused = append(focused, "area"); return nil }))
	body := g.Get("Object").New()
	body.Set("appendChild", js.FuncOf(func(js.Value, []js.Value) any { return nil }))
	body.Set("removeChild", js.FuncOf(func(js.Value, []js.Value) any { removed = true; return nil }))
	doc := g.Get("Object").New()
	doc.Set("body", body)
	doc.Set("activeElement", area)
	doc.Set("createElement", js.FuncOf(func(js.Value, []js.Value) any { return field }))
	doc.Set("execCommand", js.FuncOf(func(_ js.Value, args []js.Value) any {
		copied = append(copied, args[0].String()+" "+field.Get("value").String())
		return true
	}))
	was := g.Get("document")
	g.Set("document", doc)
	nav := g.Get("navigator")
	hadNav := nav.Truthy()
	if !hadNav {
		g.Set("navigator", g.Get("Object").New())
		nav = g.Get("navigator")
	}
	hadClip := nav.Get("clipboard")
	t.Cleanup(func() {
		g.Set("document", was)
		nav.Set("clipboard", hadClip)
	})

	nav.Set("clipboard", js.Undefined())
	if !copyText("5,149.94") {
		t.Fatal("no copy without a clipboard")
	}
	if len(copied) != 1 || copied[0] != "copy 5,149.94" || !removed {
		t.Errorf("copied %q, field removed %v", copied, removed)
	}
	if !field.Get("readOnly").Bool() || field.Get("style").Get("top").String() != "-1000px" || len(sel) != 2 || sel[1] != len("5,149.94") {
		t.Errorf("the field isn't read-only, off-screen and selected: %v %v", field.Get("readOnly"), sel)
	}
	if len(focused) != 2 || focused[0] != "field" || focused[1] != "area" {
		t.Errorf("the focus went %q", focused)
	}

	nav.Set("clipboard", g.Get("Object").New())
	if copyText("x") || len(copied) != 1 {
		t.Error("a page that has navigator.clipboard copied by itself")
	}
}
