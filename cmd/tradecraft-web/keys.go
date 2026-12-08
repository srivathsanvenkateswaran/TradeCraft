//go:build js && wasm

package main

import (
	"syscall/js"

	"tradecraft/internal/webclient"
)

// imeKeyCode is the keyCode of a key that an input method is working on, in every browser, also where
// the event's key is the letter and isComposing is still false (Safari, at a composition's first key).
const imeKeyCode = 229

// forwardKeys gives the app the keys that the window gets.
//
// Gio listens for keys on its hidden text area (area), and that has the browser's focus only while a text
// field of the app has the keyboard. So a letter typed on the chart, ⌥L or Esc in a menu reach the window
// and nothing else. Each one that the app has a use for is sent again as a copy on the text area, where
// Gio's listener makes a key.Event of it, and the browser's own action is cancelled where it would get in
// the way (webclient.Forward has the rules). The copy isn't a key the user pressed, so the browser types
// nothing for it.
//
// The listener is on the capture phase, so it hears the copy too, on its way to the text area, and leaves
// it alone as it does every key that is the text area's, but for two kinds: the browser's own undo is
// cancelled, and an input method's keys and those that switch tabs are kept from Gio (webclient.Hide).
func forwardKeys(window js.Value, area func() js.Value) {
	forward := func(e js.Value) {
		to := area()
		if !to.Truthy() {
			return // before Gio's window is there
		}
		k := webclient.Key{
			Key: text(e.Get("key")), Code: text(e.Get("code")),
			Alt: e.Get("altKey").Truthy(), Ctrl: e.Get("ctrlKey").Truthy(),
			Shift: e.Get("shiftKey").Truthy(), Meta: e.Get("metaKey").Truthy(),
			Repeat:     e.Get("repeat").Truthy(),
			Composing:  e.Get("isComposing").Truthy() || number(e.Get("keyCode")) == imeKeyCode,
			OnTextArea: e.Get("target").Equal(to),
		}
		if webclient.Hide(k) {
			e.Call("stopPropagation") // on its way to the text area, where Gio would take it
			return
		}
		name, send, cancel := webclient.Forward(k)
		kind := text(e.Get("type"))
		if cancel && kind == "keydown" {
			e.Call("preventDefault")
		}
		if !send {
			return
		}
		init := js.Global().Get("Object").New()
		init.Set("key", name)
		init.Set("code", k.Code)
		init.Set("altKey", k.Alt)
		init.Set("shiftKey", webclient.ForwardShift(name, k.Shift))
		init.Set("repeat", k.Repeat)
		init.Set("cancelable", true)
		// Gio's listener runs inside this call, on this goroutine.
		to.Call("dispatchEvent", js.Global().Get("KeyboardEvent").New(kind, init))
	}
	for _, kind := range []string{"keydown", "keyup"} {
		window.Call("addEventListener", kind, js.FuncOf(func(_ js.Value, args []js.Value) any {
			forward(args[0])
			return nil
		}), true)
	}
}

// cancelBrowserUndo stops the browser's own undo and redo of what was typed into Gio's text area, however
// they are asked for: the Edit menu has them too. The app's fields have their own undo, and the browser's
// changes the text area under Gio, which takes all of it for typed text. The keys are cancelled before
// this (webclient.Forward), for a browser that doesn't let a page cancel the edit itself.
func cancelBrowserUndo(window js.Value) {
	window.Call("addEventListener", "beforeinput", js.FuncOf(func(_ js.Value, args []js.Value) any {
		switch text(args[0].Get("inputType")) {
		case "historyUndo", "historyRedo":
			args[0].Call("preventDefault")
		}
		return nil
	}), true)
}

// commitCompositions gives Gio the text that an input method commits. At the end of a composition Gio
// takes all that its text area has for the committed text, and the area also has what was typed before
// without the input method: "x" and then a composed "AB" made "XXAB" of the field. The event says what
// was committed, so the area is given exactly that before Gio's listener looks, which empties it after.
func commitCompositions(window js.Value, area func() js.Value) {
	window.Call("addEventListener", "compositionend", js.FuncOf(func(_ js.Value, args []js.Value) any {
		if to := area(); to.Truthy() && args[0].Get("target").Equal(to) {
			to.Set("value", text(args[0].Get("data")))
		}
		return nil
	}), true)
}

// gioTextArea finds Gio's hidden text area, once there is one, and keeps it.
func gioTextArea() func() js.Value {
	var area js.Value
	return func() js.Value {
		if !area.Truthy() {
			area = js.Global().Get("document").Call("querySelector", "#giowindow textarea")
		}
		return area
	}
}

// number is a JavaScript value that is a number, or 0.
func number(v js.Value) int {
	if v.Type() != js.TypeNumber {
		return 0
	}
	return v.Int()
}
