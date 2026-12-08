package webclient

import "testing"

func TestForward(t *testing.T) {
	for _, c := range []struct {
		name            string
		in              Key
		key             string
		forward, cancel bool
	}{
		{"a letter", Key{Key: "e", Code: "KeyE"}, "e", true, false},
		{"a capital", Key{Key: "E", Code: "KeyE", Shift: true}, "E", true, false},
		{"a digit", Key{Key: "4", Code: "Digit4"}, "4", true, false},
		{"a digit of the number pad", Key{Key: "4", Code: "Numpad4"}, "4", true, false},
		{"a held letter", Key{Key: "e", Code: "KeyE", Repeat: true}, "e", true, false},
		{"option L on a Mac", Key{Key: "¬", Code: "KeyL", Alt: true}, "l", true, true},
		{"alt L on Windows", Key{Key: "l", Code: "KeyL", Alt: true}, "l", true, true},
		{"option I, a dead key", Key{Key: "Dead", Code: "KeyI", Alt: true}, "i", true, true},
		{"option G", Key{Key: "©", Code: "KeyG", Alt: true}, "g", true, true},
		{"alt 1", Key{Key: "¡", Code: "Digit1", Alt: true}, "1", true, true},
		{"alt alone, for its release", Key{Key: "Alt", Code: "AltLeft", Alt: true}, "Alt", true, false},
		{"alt's release", Key{Key: "Alt", Code: "AltLeft"}, "Alt", true, false},
		// Alt with the left arrow is the Back button on Windows and Linux.
		{"alt left", Key{Key: "ArrowLeft", Code: "ArrowLeft", Alt: true}, "", false, false},
		{"alt and a sign", Key{Key: "÷", Code: "Slash", Alt: true}, "", false, false},
		{"alt gr on Windows", Key{Key: "@", Code: "KeyQ", Alt: true, Ctrl: true}, "", false, false},
		// TradingView cancels neither Esc nor Enter (tradingview-ui-measurements.md, 26).
		{"escape", Key{Key: "Escape", Code: "Escape"}, "Escape", true, false},
		{"enter", Key{Key: "Enter", Code: "Enter"}, "Enter", true, false},
		{"tab", Key{Key: "Tab", Code: "Tab"}, "Tab", true, true},
		{"shift tab", Key{Key: "Tab", Code: "Tab", Shift: true}, "Tab", true, true},
		{"an arrow", Key{Key: "ArrowDown", Code: "ArrowDown"}, "ArrowDown", true, true},
		{"backspace", Key{Key: "Backspace", Code: "Backspace"}, "Backspace", true, true},
		{"delete", Key{Key: "Delete", Code: "Delete"}, "Delete", true, true},
		{"home", Key{Key: "Home", Code: "Home"}, "Home", true, false},
		{"page down", Key{Key: "PageDown", Code: "PageDown"}, "PageDown", true, false},
		{"space", Key{Key: " ", Code: "Space"}, " ", true, true},
		{"F2", Key{Key: "F2", Code: "F2"}, "F2", true, false},
		{"F5", Key{Key: "F5", Code: "F5"}, "", false, false},
		{"F11", Key{Key: "F11", Code: "F11"}, "", false, false},
		{"F12", Key{Key: "F12", Code: "F12"}, "", false, false},
		{"command T", Key{Key: "t", Code: "KeyT", Meta: true}, "", false, false},
		{"control F", Key{Key: "f", Code: "KeyF", Ctrl: true}, "", false, false},
		{"command option I", Key{Key: "ˆ", Code: "KeyI", Alt: true, Meta: true}, "", false, false},
		{"command plus", Key{Key: "+", Code: "Equal", Meta: true}, "", false, false},
		// The Indicators dialog, on any layout: on a German one it is Shift+7.
		{"slash", Key{Key: "/", Code: "Slash"}, "/", true, true},
		{"slash with shift", Key{Key: "/", Code: "Digit7", Shift: true}, "/", true, true},
		{"comma, for the interval", Key{Key: ",", Code: "Comma"}, ",", true, true},
		{"caret, for an index", Key{Key: "^", Code: "Digit6", Shift: true}, "^", true, false},
		{"quick find of links", Key{Key: "'", Code: "Quote"}, "", false, true},
		{"another sign", Key{Key: ";", Code: "Semicolon"}, "", false, false},
		{"shift alone", Key{Key: "Shift", Code: "ShiftLeft", Shift: true}, "", false, false},
		{"in a field", Key{Key: "e", Code: "KeyE", OnTextArea: true}, "", false, false},
		{"escape in a field", Key{Key: "Escape", Code: "Escape", OnTextArea: true}, "", false, false},
		{"option L in a field", Key{Key: "¬", Code: "KeyL", Alt: true, OnTextArea: true}, "", false, false},
		{"an input method", Key{Key: "Process", Code: "KeyK"}, "", false, false},
		{"a dead key", Key{Key: "Dead", Code: "Equal"}, "", false, false},
		{"composing", Key{Key: "k", Code: "KeyK", Composing: true}, "", false, false},
		{"a key without a name", Key{Key: "Unidentified"}, "", false, false},
		{"no key", Key{}, "", false, false},
	} {
		key, forward, cancel := Forward(c.in)
		if key != c.key || forward != c.forward || cancel != c.cancel {
			t.Errorf("%s: %q %v %v, want %q %v %v", c.name, key, forward, cancel, c.key, c.forward, c.cancel)
		}
	}
}

func TestForwardShift(t *testing.T) {
	for _, c := range []struct {
		key         string
		shift, want bool
	}{
		{"E", true, true}, {"e", false, false}, {"Tab", true, true}, {"ArrowLeft", true, true}, {"1", true, true},
		{"/", true, false}, {",", true, false}, {"^", true, false}, {"/", false, false},
	} {
		if got := ForwardShift(c.key, c.shift); got != c.want {
			t.Errorf("ForwardShift(%q, %v) = %v", c.key, c.shift, got)
		}
	}
}
