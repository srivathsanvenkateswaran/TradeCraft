package webclient

import (
	"strings"
	"unicode"
	"unicode/utf8"

	"tradecraft/internal/desktop/shell"
)

// Key is a key event of the browser's, as the page's window got it.
type Key struct {
	Key, Code              string // the DOM event's
	Alt, Ctrl, Shift, Meta bool
	Repeat, Composing      bool
	OnTextArea             bool // the event's target is Gio's text area
	Mac                    bool // the visitor's system is a Mac, whose shortcuts take ⌘ where others' take Ctrl
}

// Forward says what the page does with a key event that the window got: send a copy to Gio's text area
// under the name key, and whether to cancel the browser's own action.
//
// Gio listens for keys on its hidden text area, which has the browser's focus only while a text field of
// the app has the keyboard. Every other key goes to the window, and the app hears of it only through the
// copy. What is cancelled is what tradingview.com cancels (tradingview-ui-measurements.md, 26), and
// nothing with ⌘ or Ctrl, which are the browser's and the system's, but a text field's editing keys and the
// shortcuts that the app has of them: undo, redo, Hide all drawings and ⌘S, which saves the layout.
//
// The app knows its keys by the letters A to Z, and a keyboard for another alphabet has none: there the key
// with у is E, by its place (latin). In a text field that goes only for the editing keys, and what is typed
// is what the keyboard says.
func Forward(k Key) (key string, forward, cancel bool) {
	switch {
	case k.OnTextArea:
		return editingKey(k)
	case k.Key == "Alt": // its release ends a shortcut that is held, whatever else is down by then
		return k.Key, true, false
	case k.Composing || k.Key == "Process":
		return "", false, false // an input method is at work: nothing it takes is a shortcut
	case k.Alt && !k.Shift && k.Code == "KeyH" && (k.Mac && k.Meta && !k.Ctrl || !k.Mac && k.Ctrl && !k.Meta):
		// ⌘⌥H on a Mac, Ctrl+Alt+H elsewhere: Hide all drawings (the shell's bindings). The other system's
		// form isn't the app's and stays the browser's. Whether a Mac's browser gets ⌘⌥H at all, where the
		// system has it for Hide Others, is Task D69's to find out.
		return "h", true, true
	case k.Key == "Meta" && k.Mac:
		// A Mac's browser sends no release of a key while ⌘ is down, so ⌘'s own release ends ⌘S (the shell's
		// keys.held). Gio has no name for ⌘ in a page, and "OS", which it has, is no key of a Mac's.
		return "OS", true, false
	case k.Meta || k.Ctrl: // ⌘T, ⌘L, ⌘R, zoom, Ctrl+Tab; Ctrl with Alt is AltGr on Windows
		return commandKey(k)
	}
	if k.Alt {
		// ⌥L on a Mac has the key "¬", and ⌥I is a dead key, so the shortcut is named by where the key
		// is, with ⇧ too: ⌥⇧R is "‰". Alt with anything that the app hasn't bound stays the browser's: with the left arrow it is
		// the Back button, with D the address bar, with a digit a tab on Linux.
		if c, ok := letterOrDigit(k.Code); ok && (!k.Shift && shell.PageHasAlt(strings.ToUpper(c)) ||
			k.Shift && shell.PageHasAltShift(strings.ToUpper(c))) {
			return c, true, true
		}
		if k.Key == "Enter" && !k.Shift { // maximizes the active chart
			return k.Key, true, true
		}
		return "", false, false
	}
	if k.Key == "Dead" {
		return "", false, false
	}
	switch k.Key {
	case "Tab", "ArrowLeft", "ArrowRight", "ArrowUp", "ArrowDown", "Backspace", "Delete":
		return k.Key, true, true
	case " ": // the page must not scroll
		return k.Key, true, true
	case "Escape", "Enter", "Home", "End", "PageUp", "PageDown",
		"F1", "F2", "F3", "F4", "F6", "F7", "F8", "F9", "F10": // F5, F11 and F12 stay the browser's
		return k.Key, true, false
	case "/", ",", ".":
		// The Indicators dialog, the change-interval box and the Load layout dialog, by the character, so on any
		// layout.
		// Cancelled, as on tradingview.com: Firefox would open its quick find over the chart.
		key, forward, cancel = k.Key, true, true
	case "'":
		return "", false, true // Firefox's quick find of links; the app has no use for the key
	case "^": // symbol search, for an index
		key, forward = k.Key, true
	default:
		key, forward = latin(k)
	}
	if k.Repeat {
		// A key that types something opens a box when it is pressed, and what it repeats after that is
		// typed into the box. One that repeats with no box open was pressed for something else: of ⌥L
		// held, with ⌥ let go first, a plain l is left, and it would open symbol search.
		return "", false, cancel
	}
	return key, forward, cancel
}

// commandKey is Forward for ⌘ or Ctrl with a key off the text area: Z and Y are the drawings' undo and redo
// (the shell's undo.go) and S saves the layout. The app gets them, and they are cancelled: with ⌘, Y is
// Chrome's and Safari's history, and S would save the page. That holds only while no text field has the
// keyboard (editingKey is the other case). Every other key with ⌘ or Ctrl stays the browser's.
func commandKey(k Key) (key string, forward, cancel bool) {
	// ⌥⌘S saves the chart's image and ⇧⌘S copies it (measurements 32.15), Ctrl with Alt or Shift elsewhere.
	// The key is known by its place: ⌥ changes what it types.
	if c, ok := letterOrDigit(k.Code); ok && c == "s" && k.commands() && k.Alt != k.Shift && !k.Composing {
		return "s", true, true
	}
	if k.Alt || k.Shift || k.Composing {
		return "", false, false
	}
	switch name, _ := latin(k); strings.ToLower(name) {
	case "z":
		return "z", true, true
	case "y":
		return "y", true, true
	case "s":
		if k.commands() {
			return "s", true, true
		}
	}
	return "", false, false
}

// commands is whether k has the one modifier that shortcuts take on the visitor's system: ⌘ on a Mac and Ctrl
// elsewhere.
func (k Key) commands() bool { return k.Meta == k.Mac && k.Ctrl == !k.Mac }

// editingKey is Forward for a key on the text area, which Gio hears without the page: select all, undo, redo
// and ⌘S are the ones to do something about. ⌘S saves no layout while a field has the keyboard, as on the
// desktop, and is cancelled so that the browser doesn't save the page.
//
// The browser's own undo and redo are cancelled: the app's field has its own, and the browser's would change
// Gio's text area under it, which Gio takes for typing. They are known by the key's character: on a German
// keyboard Z is where Y is on others. And a key with a letter of another alphabet is sent again as the
// Latin one, which is the only one that Gio and the field know. The browser's own select all would be one of
// the text area and not of the field.
func editingKey(k Key) (key string, forward, cancel bool) {
	if k.Composing || !(k.Meta || k.Ctrl) || k.Alt { // Ctrl with Alt is AltGr on Windows
		return "", false, false
	}
	name, _ := latin(k)
	name = strings.ToLower(name)
	again := !strings.EqualFold(name, k.Key)
	switch {
	case name == "s" && !k.Shift && k.commands():
		return "", false, true
	case name == "f" && !k.Shift && k.commands():
		// The indicator editor's find. The browser's own finds nothing in a canvas and would take the keyboard.
		return "", false, true
	case name == "z":
	case name == "y" && k.Ctrl && !k.Shift: // ⌘Y is the browser's, its history in Chrome
	case name == "a" && again && !k.Shift: // a Latin A selects all in Gio; with Shift it is Chrome's
	default:
		return "", false, false
	}
	if !again {
		return "", false, true
	}
	return name, true, true
}

// latin is the letter or digit that a key types, as it is if it is a Latin one. A digit of another script is
// the one of the same value, wherever its key is: a Thai keyboard has its 1 at Q. A letter of another alphabet
// is the Latin one at the key's place, or itself where that has none.
func latin(k Key) (string, bool) {
	if k.Key == "" {
		return "", false
	}
	for _, r := range k.Key { // two on one key of an Arabic keyboard
		if r < utf8.RuneSelf && len(k.Key) > 1 || !unicode.IsLetter(r) && !unicode.IsDigit(r) && !unicode.IsMark(r) {
			return "", false // "Shift", or a sign
		}
	}
	if k.Key[0] < utf8.RuneSelf {
		return k.Key, true
	}
	if r, n := utf8.DecodeRuneInString(k.Key); n == len(k.Key) && unicode.IsDigit(r) {
		return digit(r), true
	}
	if c, ok := letterOrDigit(k.Code); ok && c[0] >= 'a' {
		return c, true // é on a French keyboard is at the place of 2, and isn't a 2
	}
	return k.Key, true
}

// digit is the digit 0 to 9 with the value of r, a digit of any script. Unicode has each script's ten in a row
// from its 0, and zero is the first of some rows that follow each other.
func digit(r rune) string {
	zero := r
	for unicode.IsDigit(zero - 1) {
		zero--
	}
	return string('0' + (r-zero)%10)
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
	case "/", ",", ".", "^":
		return false
	}
	return shift
}

// Hide is whether Gio must not hear of a key that is on its way to its text area. Gio makes a key press
// of everything the text area gets, and cancels the browser's action for Tab, Enter, Esc, Backspace, the
// arrows and the Page keys whatever is held with them.
//
// So a key that an input method is working on is hidden: the Enter that commits a composition would
// pick a symbol, and Backspace would delete in the field as well as in the composition. So is Ctrl or ⌘
// with Tab, Page Up or Page Down, which go from tab to tab and are the browser's, and a key that Forward
// sends again under another name.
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
	_, again, _ := Forward(k)
	return again
}
