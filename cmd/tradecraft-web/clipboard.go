//go:build js && wasm

package main

import "syscall/js"

// clipboardUser is what the clipboard's events work on: the shell's text field with the keyboard.
type clipboardUser interface {
	Selected() string
	Replace(text string)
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
		if text == "" || !data.Truthy() {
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
