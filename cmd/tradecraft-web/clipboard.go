//go:build js && wasm

package main

import (
	"sync/atomic"
	"syscall/js"
)

// copying is whether copyText is running its copy command: the copy event that fires is the app's own, not
// a text field's, and watchClipboard leaves it alone.
var copying atomic.Bool

// clipboardUser is what the clipboard's events work on: the shell's text field with the keyboard.
type clipboardUser interface {
	Selected() string
	Replace(text string)
}

// copyText writes text to the clipboard for the app's own copies (Copy price in the chart's menu) where Gio
// can't: a page from a LAN address, which isn't a secure context, has no navigator.clipboard for Gio to write
// to. It selects the text in a throw-away field and runs the browser's copy command, which works within a few
// seconds of the click that asked for it. It says false where the clipboard is there, which Gio then uses.
func copyText(text string) bool {
	if js.Global().Get("navigator").Get("clipboard").Truthy() {
		return false
	}
	doc := js.Global().Get("document")
	field := doc.Call("createElement", "textarea")
	field.Set("value", text)
	// Read-only and out of the window, so that a tablet at a LAN address raises no keyboard and zooms nothing.
	field.Set("readOnly", true)
	field.Call("setAttribute", "readonly", "")
	for k, v := range map[string]string{"position": "fixed", "top": "-1000px", "left": "-1000px", "opacity": "0", "fontSize": "16px"} {
		field.Get("style").Set(k, v)
	}
	doc.Get("body").Call("appendChild", field)
	// Gio's text area may have the focus and keeps it for its own: the field takes it for the copy and gives
	// it back.
	active := doc.Get("activeElement")
	field.Call("focus")
	field.Call("select")
	field.Call("setSelectionRange", 0, len(text))
	copying.Store(true)
	ok := doc.Call("execCommand", "copy").Truthy()
	copying.Store(false)
	doc.Get("body").Call("removeChild", field)
	if active.Truthy() {
		active.Call("focus")
	}
	return ok
}

// watchClipboard does copy, cut and paste with the browser's own events, which target hears: the window,
// for every element of the page.
//
// An event has the clipboard in it, to read at a paste and to write at a copy or a cut, without a
// question to the user and on a page from any address. Gio's clipboard is navigator.clipboard, which
// Firefox and Safari ask about at every paste and which a page from a LAN address doesn't have. So the
// app's text fields leave ⌘C, ⌘X and ⌘V alone in a page (kit, paste_js.go) and these do the work.
//
// The window hears them rather than Gio's text area: a ⌘V right after the letter that opens symbol search
// comes while the text area doesn't have the browser's focus yet, and the shell keeps it for the field.
func watchClipboard(target js.Value, sh clipboardUser) {
	write := func(e js.Value) bool {
		data, text := e.Get("clipboardData"), sh.Selected()
		if copying.Load() || text == "" || !data.Truthy() {
			return false // nothing selected: the clipboard keeps what it has
		}
		data.Call("setData", "text/plain", text)
		e.Call("preventDefault") // or the browser writes its own selection, which is none
		return true
	}
	listenTo(target, "copy", func(e js.Value) { write(e) })
	listenTo(target, "cut", func(e js.Value) {
		if write(e) {
			sh.Replace("")
		}
	})
	listenTo(target, "paste", func(e js.Value) {
		// Gio cancels the event too, but only where there is a navigator.clipboard. The browser would
		// type the text into Gio's text area, and Gio would take all of that area for typed.
		e.Call("preventDefault")
		data := e.Get("clipboardData")
		if !data.Truthy() {
			return
		}
		if text := text(data.Call("getData", "text/plain")); text != "" {
			sh.Replace(text)
		}
	})
}
