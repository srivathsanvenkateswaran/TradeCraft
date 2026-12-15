//go:build js && wasm

// In Node, as main_test.go's. Node has EventTarget and Event but no document and no KeyboardEvent, so the
// window and Gio's text area are two bare event targets here and a key's event is a plain one with a
// key's fields. Which key goes where is webclient.Forward's, with its own tests; these are about what
// the page does with the answer. What comes of keys on the text area itself is in browser_test.go, over a
// fake browser that has more.

package main

import (
	"slices"
	"syscall/js"
	"testing"
)

// event is a cancelable event of kind with fields.
func event(kind string, fields map[string]any) js.Value {
	init := js.Global().Get("Object").New()
	init.Set("cancelable", true)
	e := js.Global().Get("Event").New(kind, init)
	for k, v := range fields {
		e.Set(k, v)
	}
	return e
}

func TestKeysAreForwardedToGiosTextArea(t *testing.T) {
	if !js.Global().Get("KeyboardEvent").Truthy() {
		js.Global().Call("eval", `globalThis.KeyboardEvent = class extends Event {
			constructor(kind, init) { super(kind, init); for (const k of ["key", "code", "altKey", "shiftKey", "ctrlKey", "metaKey", "repeat"]) this[k] = init[k] ?? (k === "key" || k === "code" ? "" : false); }
		}`)
	}
	// Node says the platform it runs on, and the visitor's is a Mac here.
	restore := js.Global().Call("eval", `(() => {
		const was = Object.getOwnPropertyDescriptor(globalThis, "navigator");
		Object.defineProperty(globalThis, "navigator", { value: { platform: "MacIntel", userAgent: "" }, configurable: true });
		return () => was ? Object.defineProperty(globalThis, "navigator", was) : delete globalThis.navigator;
	})()`)
	defer restore.Invoke()
	target := js.Global().Get("EventTarget")
	window, area := target.New(), target.New()
	var got []string
	for _, kind := range []string{"keydown", "keyup"} {
		area.Call("addEventListener", kind, js.FuncOf(func(_ js.Value, args []js.Value) any {
			e := args[0]
			s := e.Get("type").String() + " " + e.Get("key").String() + " " + e.Get("code").String()
			for _, m := range []string{"altKey", "shiftKey", "ctrlKey", "metaKey", "repeat"} {
				if e.Get(m).Bool() {
					s += " " + m
				}
			}
			got = append(got, s)
			return nil
		}))
	}
	there := false
	forwardKeys(window, func() js.Value {
		if !there {
			return js.Null()
		}
		return area
	})

	for _, c := range []struct {
		name      string
		kind      string
		fields    map[string]any
		want      []string // what the text area hears
		cancelled bool
	}{
		{"a letter", "keydown", map[string]any{"key": "e", "code": "KeyE"}, []string{"keydown e KeyE"}, false},
		{"its release", "keyup", map[string]any{"key": "e", "code": "KeyE"}, []string{"keyup e KeyE"}, false},
		{"option L on a Mac", "keydown", map[string]any{"key": "¬", "code": "KeyL", "altKey": true}, []string{"keydown l KeyL altKey"}, true},
		{"its release isn't cancelled", "keyup", map[string]any{"key": "¬", "code": "KeyL", "altKey": true}, []string{"keyup l KeyL altKey"}, false},
		{"held", "keydown", map[string]any{"key": "¬", "code": "KeyL", "altKey": true, "repeat": true}, []string{"keydown l KeyL altKey repeat"}, true},
		{"option's release with command down", "keyup", map[string]any{"key": "Alt", "code": "AltLeft", "metaKey": true}, []string{"keyup Alt AltLeft metaKey"}, false},
		{"shift tab", "keydown", map[string]any{"key": "Tab", "code": "Tab", "shiftKey": true}, []string{"keydown Tab Tab shiftKey"}, true},
		{"a slash typed with shift", "keydown", map[string]any{"key": "/", "code": "Digit7", "shiftKey": true}, []string{"keydown / Digit7"}, true},
		{"command T", "keydown", map[string]any{"key": "t", "code": "KeyT", "metaKey": true}, nil, false},
		{"command S", "keydown", map[string]any{"key": "s", "code": "KeyS", "metaKey": true}, []string{"keydown s KeyS metaKey"}, true},
		{"command's release", "keyup", map[string]any{"key": "Meta", "code": "MetaLeft"}, []string{"keyup OS MetaLeft"}, false},
		{"a dot", "keydown", map[string]any{"key": ".", "code": "Period"}, []string{"keydown . Period"}, true},
		{"option enter", "keydown", map[string]any{"key": "Enter", "code": "Enter", "altKey": true}, []string{"keydown Enter Enter altKey"}, true},
		{"shift down, the replay's", "keydown", map[string]any{"key": "ArrowDown", "code": "ArrowDown", "shiftKey": true}, []string{"keydown ArrowDown ArrowDown shiftKey"}, true},
		{"command W", "keydown", map[string]any{"key": "w", "code": "KeyW", "metaKey": true}, nil, false},
		{"command N", "keydown", map[string]any{"key": "n", "code": "KeyN", "metaKey": true}, nil, false},
		{"control F", "keydown", map[string]any{"key": "f", "code": "KeyF", "ctrlKey": true}, nil, false},
		{"F5", "keydown", map[string]any{"key": "F5", "code": "F5"}, nil, false},
		{"a quote", "keydown", map[string]any{"key": "'", "code": "Quote"}, nil, true},
		{"an input method's key", "keydown", map[string]any{"key": "k", "code": "KeyK", "keyCode": 229}, nil, false},
		{"composing", "keydown", map[string]any{"key": "k", "code": "KeyK", "isComposing": true}, nil, false},
	} {
		there, got = true, nil
		e := event(c.kind, c.fields)
		window.Call("dispatchEvent", e)
		if !slices.Equal(got, c.want) || e.Get("defaultPrevented").Bool() != c.cancelled {
			t.Errorf("%s: the text area heard %q, want %q; cancelled %v, want %v", c.name, got, c.want, e.Get("defaultPrevented").Bool(), c.cancelled)
		}
	}

	// Before Gio has made its text area a key goes nowhere, and nothing is cancelled.
	there, got = false, nil
	e := event("keydown", map[string]any{"key": " ", "code": "Space"})
	window.Call("dispatchEvent", e)
	if got != nil || e.Get("defaultPrevented").Bool() {
		t.Errorf("without a text area: heard %q, cancelled %v", got, e.Get("defaultPrevented").Bool())
	}
}

// fakeField is the shell's field with the keyboard, for the clipboard's events.
type fakeField struct {
	selected string
	replaced []string
}

func (f *fakeField) Selected() string    { return f.selected }
func (f *fakeField) Replace(text string) { f.replaced = append(f.replaced, text) }

func TestTheClipboardsEvents(t *testing.T) {
	window := js.Global().Get("EventTarget").New()
	field := &fakeField{}
	watchClipboard(window, field)
	// clipboard is an event's clipboardData that has text and notes what is written to it.
	clipboard := func(text string) js.Value {
		return js.Global().Call("eval", `(text => ({written: null, setData(kind, s) { this.written = kind + ":" + s }, getData(kind) { return kind === "text/plain" ? text : "" }}))`).Invoke(text)
	}
	send := func(kind string, data js.Value) (cancelled bool) {
		e := event(kind, map[string]any{"clipboardData": data})
		window.Call("dispatchEvent", e)
		return e.Get("defaultPrevented").Bool()
	}

	field.selected = "ETH"
	data := clipboard("")
	if !send("copy", data) || data.Get("written").String() != "text/plain:ETH" || field.replaced != nil {
		t.Errorf("a copy: wrote %v, replaced %q", data.Get("written"), field.replaced)
	}
	data = clipboard("")
	if !send("cut", data) || data.Get("written").String() != "text/plain:ETH" || !slices.Equal(field.replaced, []string{""}) {
		t.Errorf("a cut: wrote %v, replaced %q", data.Get("written"), field.replaced)
	}

	// Nothing selected: the clipboard keeps what it has, and the event is the browser's.
	field.selected, field.replaced = "", nil
	for _, kind := range []string{"copy", "cut"} {
		data = clipboard("")
		if send(kind, data) || !data.Get("written").IsNull() || field.replaced != nil {
			t.Errorf("a %s of nothing: wrote %v, replaced %q", kind, data.Get("written"), field.replaced)
		}
	}

	if !send("paste", clipboard("btcusdt")) || !slices.Equal(field.replaced, []string{"btcusdt"}) {
		t.Errorf("a paste: replaced %q", field.replaced)
	}
	// A paste of something that isn't text, and one without a clipboard, are cancelled and paste nothing.
	field.replaced = nil
	if !send("paste", clipboard("")) || !send("paste", js.Null()) || field.replaced != nil {
		t.Errorf("a paste of no text: replaced %q", field.replaced)
	}
}
