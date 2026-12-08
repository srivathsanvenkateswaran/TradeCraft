package webclient

import (
	"strings"
	"unicode"
	"unicode/utf8"
)

// Key is a key event of the browser's, as the page's window got it.
type Key struct {
	Key, Code              string // the DOM event's
	Alt, Ctrl, Shift, Meta bool
	Repeat, Composing      bool
	OnTextArea             bool // the event's target is Gio's text area
}

// Forward says what the page does with a key event that the window got: send a copy to Gio's text area
// under the name key, and whether to cancel the browser's own action.
//
// Gio listens for keys on its hidden text area, which has the browser's focus only while a text field of
// the app has the keyboard. Every other key goes to the window, and the app hears of it only through the
// copy. What is cancelled is what tradingview.com cancels (tradingview-ui-measurements.md, 26), and
// nothing with ⌘ or Ctrl, which are the browser's and the system's, but undo and redo in a text field.
func Forward(k Key) (key string, forward, cancel bool) {
	switch {
	case k.OnTextArea:
		// Gio has it already. The browser's own undo and redo are cancelled: the app's field has its
		// own, and the browser's would change Gio's text area under it, which Gio takes for typing.
		// They are known by the key's character: on a German keyboard Z is where Y is on others.
		undo := (k.Meta || k.Ctrl) && !k.Alt && (strings.EqualFold(k.Key, "z") || strings.EqualFold(k.Key, "y"))
		return "", false, undo
	case k.Meta || k.Ctrl: // ⌘T, ⌘L, ⌘R, zoom, Ctrl+Tab; Ctrl with Alt is AltGr on Windows
		return "", false, false
	}
	if k.Alt {
		// ⌥L on a Mac has the key "¬", and ⌥I is a dead key, so the shortcut is named by where the key
		// is. Alt with anything else stays the browser's: with the left arrow it is the Back button.
		if c, ok := letterOrDigit(k.Code); ok {
			return c, true, true
		}
		if k.Key == "Alt" {
			return k.Key, true, false
		}
		return "", false, false
	}
	if k.Composing || k.Key == "Process" || k.Key == "Dead" {
		return "", false, false // an input method is at work
	}
	switch k.Key {
	case "Alt": // its release ends a shortcut that is held
		return k.Key, true, false
	case "Tab", "ArrowLeft", "ArrowRight", "ArrowUp", "ArrowDown", "Backspace", "Delete":
		return k.Key, true, true
	case " ": // the page must not scroll
		return k.Key, true, true
	case "Escape", "Enter", "Home", "End", "PageUp", "PageDown",
		"F1", "F2", "F3", "F4", "F6", "F7", "F8", "F9", "F10": // F5, F11 and F12 stay the browser's
		return k.Key, true, false
	case "/", ",":
		// The Indicators dialog and the change-interval box, by the character, so on any layout.
		// Cancelled, as on tradingview.com: Firefox would open its quick find over the chart.
		return k.Key, true, true
	case "'":
		return "", false, true // Firefox's quick find of links; the app has no use for the key
	case "^": // symbol search, for an index
		return k.Key, true, false
	}
	if r, size := utf8.DecodeRuneInString(k.Key); size > 0 && size == len(k.Key) && (unicode.IsLetter(r) || unicode.IsDigit(r)) {
		return k.Key, true, false
	}
	return "", false, false
}

// letterOrDigit is the letter or digit of a key's place on the keyboard, from the DOM event's code:
// "KeyL" is "l" and "Digit4" is "4".
func letterOrDigit(code string) (string, bool) {
	switch {
	case len(code) == 4 && code[:3] == "Key" && 'A' <= code[3] && code[3] <= 'Z':
		return string(code[3] - 'A' + 'a'), true
	case len(code) == 6 && code[:5] == "Digit" && '0' <= code[5] && code[5] <= '9':
		return code[5:], true
	}
	return "", false
}

// ForwardShift is whether the copy of a key that Forward sends under the name key keeps the event's Shift.
// A sign's doesn't: the app knows "/" by its character, with no Shift, and on a German keyboard it is
// typed with Shift and 7.
func ForwardShift(key string, shift bool) bool {
	switch key {
	case "/", ",", "^":
		return false
	}
	return shift
}

// Hide is whether Gio must not hear of a key that is on its way to its text area. Gio makes a key press
// of everything the text area gets, and cancels the browser's action for Tab, Enter, Esc, Backspace, the
// arrows and the Page keys whatever is held with them.
//
// So a key that an input method is working on is hidden: the Enter that commits a composition would
// pick a symbol, and Backspace would delete in the field as well as in the composition. And so is Ctrl
// or ⌘ with Tab, Page Up or Page Down, which go from tab to tab and are the browser's.
func Hide(k Key) bool {
	if !k.OnTextArea {
		return false
	}
	if k.Composing || k.Key == "Process" {
		return true
	}
	if k.Ctrl || k.Meta {
		switch k.Key {
		case "Tab", "PageUp", "PageDown":
			return true
		}
	}
	return false
}
