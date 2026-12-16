package webclient

import (
	"testing"
	"unicode"

	"tradecraft/internal/desktop/drawings"
)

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
		// ⌥L held, and ⌥ let go first, goes on as a plain l.
		{"a letter that repeats", Key{Key: "l", Code: "KeyL", Repeat: true}, "", false, false},
		{"a digit that repeats", Key{Key: "4", Code: "Digit4", Repeat: true}, "", false, false},
		{"a caret that repeats", Key{Key: "^", Code: "Digit6", Shift: true, Repeat: true}, "", false, false},
		{"a comma that repeats", Key{Key: ",", Code: "Comma", Repeat: true}, "", false, true},
		{"an arrow that repeats", Key{Key: "ArrowDown", Code: "ArrowDown", Repeat: true}, "ArrowDown", true, true},
		{"backspace that repeats", Key{Key: "Backspace", Code: "Backspace", Repeat: true}, "Backspace", true, true},
		{"option L held", Key{Key: "¬", Code: "KeyL", Alt: true, Repeat: true}, "l", true, true},
		// Letters of other alphabets are known by where their key is. An accented letter at a digit's
		// place, as on a French keyboard, has no letter there.
		{"a Cyrillic letter", Key{Key: "у", Code: "KeyE"}, "e", true, false},
		{"a Cyrillic capital", Key{Key: "У", Code: "KeyE", Shift: true}, "e", true, false},
		{"a Greek letter", Key{Key: "β", Code: "KeyB"}, "b", true, false},
		{"a Hebrew letter", Key{Key: "ש", Code: "KeyA"}, "a", true, false},
		{"two Arabic letters on one key", Key{Key: "لا", Code: "KeyB"}, "b", true, false},
		{"a Thai vowel, which is a mark", Key{Key: "ั", Code: "KeyY"}, "y", true, false},
		{"a Cyrillic letter at a sign's place", Key{Key: "ж", Code: "Semicolon"}, "ж", true, false},
		{"a French digit's letter", Key{Key: "é", Code: "Digit2"}, "é", true, false},
		{"a Persian digit", Key{Key: "۴", Code: "Digit4"}, "4", true, false},
		// A digit is what it says, wherever its key is.
		{"a Thai 1 at the place of Q", Key{Key: "๑", Code: "KeyQ", Shift: true}, "1", true, false},
		{"an Arabic 4 of the number pad", Key{Key: "٤", Code: "Numpad4"}, "4", true, false},
		{"a Devanagari 9 at another digit's place", Key{Key: "९", Code: "Digit2"}, "9", true, false},
		{"a wide 0", Key{Key: "０", Code: "Digit0"}, "0", true, false},
		{"Z on a German keyboard", Key{Key: "z", Code: "KeyY"}, "z", true, false},
		{"A on a French keyboard", Key{Key: "a", Code: "KeyQ"}, "a", true, false},
		{"a Cyrillic letter in a field", Key{Key: "у", Code: "KeyE", OnTextArea: true}, "", false, false},
		{"select all with a Cyrillic letter", Key{Key: "ф", Code: "KeyA", Ctrl: true, OnTextArea: true}, "a", true, true},
		{"undo with a Cyrillic letter", Key{Key: "я", Code: "KeyZ", Ctrl: true, OnTextArea: true}, "z", true, true},
		{"redo with a Cyrillic letter", Key{Key: "Я", Code: "KeyZ", Ctrl: true, Shift: true, OnTextArea: true}, "z", true, true},
		{"select all with a Greek letter on a Mac", Key{Key: "α", Code: "KeyA", Meta: true, OnTextArea: true}, "a", true, true},
		{"copy with a Cyrillic letter", Key{Key: "с", Code: "KeyC", Ctrl: true, OnTextArea: true}, "", false, false},
		{"Chrome's search of tabs with a Cyrillic letter", Key{Key: "Ф", Code: "KeyA", Ctrl: true, Shift: true, OnTextArea: true}, "", false, false},
		{"a new tab with a Cyrillic letter", Key{Key: "е", Code: "KeyT", Ctrl: true, OnTextArea: true}, "", false, false},
		{"control A with a Cyrillic letter and no field", Key{Key: "ф", Code: "KeyA", Ctrl: true}, "", false, false},
		{"alt gr and a letter in a field", Key{Key: "ą", Code: "KeyA", Ctrl: true, Alt: true, OnTextArea: true}, "", false, false},
		{"composing with control in a field", Key{Key: "я", Code: "KeyZ", Ctrl: true, Composing: true, OnTextArea: true}, "", false, false},
		{"option L on a Mac", Key{Key: "¬", Code: "KeyL", Alt: true}, "l", true, true},
		{"alt L on Windows", Key{Key: "l", Code: "KeyL", Alt: true}, "l", true, true},
		{"option I, a dead key", Key{Key: "Dead", Code: "KeyI", Alt: true}, "i", true, true},
		{"option G", Key{Key: "©", Code: "KeyG", Alt: true}, "g", true, true},
		{"option T, which arms Trendline", Key{Key: "†", Code: "KeyT", Alt: true}, "t", true, true},
		// Hide all drawings: ⌘⌥H on a Mac, Ctrl+Alt+H elsewhere (the shell's drawkeys.go).
		{"command option H, hide all drawings", Key{Key: "˙", Code: "KeyH", Meta: true, Alt: true, Mac: true}, "h", true, true},
		{"control alt H, hide all drawings", Key{Key: "h", Code: "KeyH", Ctrl: true, Alt: true}, "h", true, true},
		// The other system's form isn't the app's, and stays the browser's.
		{"control option H on a Mac", Key{Key: "˙", Code: "KeyH", Ctrl: true, Alt: true, Mac: true}, "", false, false},
		{"windows key alt H", Key{Key: "h", Code: "KeyH", Meta: true, Alt: true}, "", false, false},
		{"command option shift H", Key{Key: "Ó", Code: "KeyH", Meta: true, Alt: true, Shift: true}, "", false, false},
		{"command H", Key{Key: "h", Code: "KeyH", Meta: true}, "", false, false},
		{"option shift T, not bound", Key{Key: "ˇ", Code: "KeyT", Alt: true, Shift: true}, "", false, false},
		{"option H, a Horizontal line at the pointer", Key{Key: "˙", Code: "KeyH", Alt: true}, "h", true, true},
		{"option J, a Horizontal ray", Key{Key: "∆", Code: "KeyJ", Alt: true}, "j", true, true},
		{"option V, a Vertical line", Key{Key: "√", Code: "KeyV", Alt: true}, "v", true, true},
		{"option C, a Crossline", Key{Key: "ç", Code: "KeyC", Alt: true}, "c", true, true},
		{"alt H on Windows", Key{Key: "h", Code: "KeyH", Alt: true}, "h", true, true},
		{"shift option H, which isn't the app's", Key{Key: "Ó", Code: "KeyH", Alt: true, Shift: true}, "", false, false},
		{"shift option R, which arms Rectangle", Key{Key: "‰", Code: "KeyR", Alt: true, Shift: true}, "r", true, true},
		{"shift alt R on Windows", Key{Key: "R", Code: "KeyR", Alt: true, Shift: true}, "r", true, true},
		{"shift option T, which isn't the app's", Key{Key: "ˇ", Code: "KeyT", Alt: true, Shift: true}, "", false, false},
		{"backspace, which removes the selected drawing", Key{Key: "Backspace", Code: "Backspace"}, "Backspace", true, true},
		// The app's are L, P, I, R, G, the tools' T, F, H, J, V and C, and the others are the browser's.
		{"alt 1, a tab in Chrome on Linux", Key{Key: "1", Code: "Digit1", Alt: true}, "", false, false},
		// ⌥D opens the data window, as on tradingview.com (measurements 32.15), also where Alt+D is the
		// browser's address bar; Alt+E, its menu on Windows, is nobody's shortcut and stays the browser's.
		{"alt D, the data window", Key{Key: "d", Code: "KeyD", Alt: true}, "d", true, true},
		{"alt E, the browser's menu on Windows", Key{Key: "e", Code: "KeyE", Alt: true}, "", false, false},
		// Alt+F is Chrome's menu on Windows, and arms Fib retracement on TradingView's page (25.1), as here.
		{"alt F, which arms Fib retracement", Key{Key: "f", Code: "KeyF", Alt: true}, "f", true, true},
		{"option F on a Mac", Key{Key: "ƒ", Code: "KeyF", Alt: true}, "f", true, true},
		{"option W", Key{Key: "∑", Code: "KeyW", Alt: true}, "", false, false},
		{"alt shift I, Chrome's feedback", Key{Key: "I", Code: "KeyI", Alt: true, Shift: true}, "", false, false},
		{"alt L with a Cyrillic letter", Key{Key: "д", Code: "KeyL", Alt: true}, "l", true, true},
		{"alt alone, for its release", Key{Key: "Alt", Code: "AltLeft", Alt: true}, "Alt", true, false},
		{"alt's release", Key{Key: "Alt", Code: "AltLeft"}, "Alt", true, false},
		// ⌥L, then ⌘ pressed before both are let go: the shortcut has to end all the same.
		{"alt's release with command down", Key{Key: "Alt", Code: "AltLeft", Meta: true}, "Alt", true, false},
		{"alt's release with control down", Key{Key: "Alt", Code: "AltLeft", Ctrl: true}, "Alt", true, false},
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
		{"command Z off a field, the drawings' undo", Key{Key: "z", Code: "KeyZ", Meta: true}, "z", true, true},
		{"ctrl Z off a field", Key{Key: "z", Code: "KeyZ", Ctrl: true}, "z", true, true},
		{"command Y off a field, the drawings' redo, and Chrome's history stays shut", Key{Key: "y", Code: "KeyY", Meta: true}, "y", true, true},
		{"command shift Z off a field", Key{Key: "Z", Code: "KeyZ", Meta: true, Shift: true}, "", false, false},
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
		// The field's undo is the app's; the browser's own would undo in Gio's text area.
		{"undo in a field", Key{Key: "z", Code: "KeyZ", Meta: true, OnTextArea: true}, "", false, true},
		{"redo in a field", Key{Key: "Z", Code: "KeyZ", Meta: true, Shift: true, OnTextArea: true}, "", false, true},
		{"undo in a field on Windows", Key{Key: "z", Code: "KeyZ", Ctrl: true, OnTextArea: true}, "", false, true},
		{"redo in a field on Windows", Key{Key: "y", Code: "KeyY", Ctrl: true, OnTextArea: true}, "", false, true},
		{"command Y in a field, Chrome's history", Key{Key: "y", Code: "KeyY", Meta: true, OnTextArea: true}, "", false, false},
		{"control shift Y in a field", Key{Key: "Y", Code: "KeyY", Ctrl: true, Shift: true, OnTextArea: true}, "", false, false},
		{"redo in a field on Windows with a Cyrillic letter", Key{Key: "н", Code: "KeyY", Ctrl: true, OnTextArea: true}, "y", true, true},
		{"undo in a field on a German keyboard", Key{Key: "z", Code: "KeyY", Meta: true, OnTextArea: true}, "", false, true},
		{"command option Z in a field", Key{Key: "Ω", Code: "KeyZ", Meta: true, Alt: true, OnTextArea: true}, "", false, false},
		{"select all in a field", Key{Key: "a", Code: "KeyA", Meta: true, OnTextArea: true}, "", false, false},
		{"paste in a field", Key{Key: "v", Code: "KeyV", Meta: true, OnTextArea: true}, "", false, false},
		{"a new tab from a field", Key{Key: "t", Code: "KeyT", Meta: true, OnTextArea: true}, "", false, false},
		{"z in a field", Key{Key: "z", Code: "KeyZ", OnTextArea: true}, "", false, false},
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

func TestHide(t *testing.T) {
	for _, c := range []struct {
		name string
		in   Key
		want bool
	}{
		{"control tab in a field", Key{Key: "Tab", Code: "Tab", Ctrl: true, OnTextArea: true}, true},
		{"control shift tab in a field", Key{Key: "Tab", Code: "Tab", Ctrl: true, Shift: true, OnTextArea: true}, true},
		{"control page down in a field", Key{Key: "PageDown", Code: "PageDown", Ctrl: true, OnTextArea: true}, true},
		{"command page up in a field", Key{Key: "PageUp", Code: "PageUp", Meta: true, OnTextArea: true}, true},
		{"tab in a field", Key{Key: "Tab", Code: "Tab", OnTextArea: true}, false},
		{"shift tab in a field", Key{Key: "Tab", Code: "Tab", Shift: true, OnTextArea: true}, false},
		{"command left in a field, the line's start", Key{Key: "ArrowLeft", Code: "ArrowLeft", Meta: true, OnTextArea: true}, false},
		{"control backspace in a field", Key{Key: "Backspace", Code: "Backspace", Ctrl: true, OnTextArea: true}, false},
		{"control tab on the window, which Gio doesn't hear", Key{Key: "Tab", Code: "Tab", Ctrl: true}, false},
		// An input method's keys.
		{"the Enter that commits a composition", Key{Key: "Enter", Code: "Enter", Composing: true, OnTextArea: true}, true},
		{"backspace in a composition", Key{Key: "Backspace", Code: "Backspace", Composing: true, OnTextArea: true}, true},
		{"a key the input method took, in Chrome on Windows", Key{Key: "Process", Code: "KeyK", OnTextArea: true}, true},
		{"enter in a field", Key{Key: "Enter", Code: "Enter", OnTextArea: true}, false},
		{"a letter in a field", Key{Key: "k", Code: "KeyK", OnTextArea: true}, false},
		// Sent again as Ctrl+A.
		{"select all with a Cyrillic letter", Key{Key: "ф", Code: "KeyA", Ctrl: true, OnTextArea: true}, true},
		{"select all with a Latin one", Key{Key: "a", Code: "KeyA", Ctrl: true, OnTextArea: true}, false},
		{"a Cyrillic letter in a field", Key{Key: "ф", Code: "KeyA", OnTextArea: true}, false},
		{"composing on the window", Key{Key: "k", Code: "KeyK", Composing: true}, false},
	} {
		if got := Hide(c.in); got != c.want {
			t.Errorf("%s: %v", c.name, got)
		}
	}
}

// Unicode's digits come in tens, each from its 0 on, which is what digit counts from.
func TestDigitsOfAllScripts(t *testing.T) {
	n := 0
	for r := rune(0); r <= unicode.MaxRune; r++ {
		if !unicode.IsDigit(r) {
			continue
		}
		if got, want := digit(r), string(rune('0'+n%10)); got != want {
			t.Errorf("%q (%U) is %s, want %s", r, r, got, want)
		}
		n++
	}
	if n%10 != 0 {
		t.Errorf("there are %d digits", n)
	}
}

// ⌥⇧R reaches the app once Rectangle is built, with its Shift: it arms the tool.
func TestOptionShiftRArmsRectangle(t *testing.T) {
	if !drawings.Built("rect") {
		t.Cleanup(drawings.Override("rect", drawings.Behaviour{}))
	}
	key, forward, cancel := Forward(Key{Key: "‰", Code: "KeyR", Alt: true, Shift: true})
	if key != "r" || !forward || !cancel || !ForwardShift(key, true) {
		t.Errorf("option shift R: %q %v %v", key, forward, cancel)
	}
}

// Each of the seven option letters is forwarded by its place on the keyboard, with Alt, on a Mac, where the
// key says another character, and on Windows, and the browser's action is cancelled.
func TestOptionLettersGoByCode(t *testing.T) {
	for _, c := range []struct{ mac, win, code, want string }{
		{"†", "t", "KeyT", "t"}, {"ƒ", "f", "KeyF", "f"}, {"˙", "h", "KeyH", "h"}, {"∆", "j", "KeyJ", "j"},
		{"√", "v", "KeyV", "v"}, {"ç", "c", "KeyC", "c"},
	} {
		for _, in := range []Key{
			{Key: c.mac, Code: c.code, Alt: true, Mac: true},
			{Key: c.win, Code: c.code, Alt: true},
		} {
			key, forward, cancel := Forward(in)
			if key != c.want || !forward || !cancel {
				t.Errorf("%+v: %q %v %v, want %q forwarded and cancelled", in, key, forward, cancel, c.want)
			}
			if !ForwardShift(key, in.Shift) == in.Shift && in.Shift {
				t.Errorf("%+v: Shift lost", in)
			}
		}
	}
	// ⌥⇧R, which has its Shift.
	for _, in := range []Key{
		{Key: "‰", Code: "KeyR", Alt: true, Shift: true, Mac: true},
		{Key: "R", Code: "KeyR", Alt: true, Shift: true},
	} {
		key, forward, cancel := Forward(in)
		if key != "r" || !forward || !cancel || !ForwardShift(key, in.Shift) {
			t.Errorf("%+v: %q %v %v", in, key, forward, cancel)
		}
	}
}

// ⌘Z and ⌘Y on a Mac, Ctrl+Z and Ctrl+Y elsewhere reach the app and are cancelled: the browser's undo of
// nothing, and Chrome's and Safari's history.
func TestUndoAndRedoAreCancelled(t *testing.T) {
	for _, c := range []struct {
		name string
		in   Key
		key  string
	}{
		{"⌘Z", Key{Key: "z", Code: "KeyZ", Meta: true, Mac: true}, "z"},
		{"⌘Y", Key{Key: "y", Code: "KeyY", Meta: true, Mac: true}, "y"},
		{"Ctrl+Z", Key{Key: "z", Code: "KeyZ", Ctrl: true}, "z"},
		{"Ctrl+Y", Key{Key: "y", Code: "KeyY", Ctrl: true}, "y"},
		{"⌘Z on a German keyboard, where Z is at Y", Key{Key: "z", Code: "KeyY", Meta: true, Mac: true}, "z"},
	} {
		key, forward, cancel := Forward(c.in)
		if key != c.key || !forward || !cancel {
			t.Errorf("%s: %q %v %v, want %q forwarded and cancelled", c.name, key, forward, cancel, c.key)
		}
	}
}

// With a text field of the app focused (the event is on Gio's text area), ⌘Y is the browser's or the field's,
// and the app's redo isn't sent: its field has its own.
func TestRedoIsCancelledOnlyOverTheChart(t *testing.T) {
	key, forward, cancel := Forward(Key{Key: "y", Code: "KeyY", Meta: true, Mac: true, OnTextArea: true})
	if key != "" || forward || cancel {
		t.Errorf("⌘Y in a field: %q %v %v", key, forward, cancel)
	}
	if _, forward, cancel := Forward(Key{Key: "y", Code: "KeyY", Meta: true, Mac: true}); !forward || !cancel {
		t.Errorf("⌘Y over the chart: %v %v", forward, cancel)
	}
}

// Backspace and Delete remove the selected drawing and must never take the page back; in a text field they
// are the field's.
func TestBackspaceIsCancelled(t *testing.T) {
	for _, name := range []string{"Backspace", "Delete"} {
		key, forward, cancel := Forward(Key{Key: name, Code: name})
		if key != name || !forward || !cancel {
			t.Errorf("%s: %q %v %v", name, key, forward, cancel)
		}
		if _, forward, cancel := Forward(Key{Key: name, Code: name, OnTextArea: true}); forward || cancel {
			t.Errorf("%s in a field: %v %v", name, forward, cancel)
		}
	}
}

// The browser's own zoom, reload, find, new tab, close tab, address bar, history and the developer tools.
func TestTheBrowsersOwnKeysAreLeftAlone(t *testing.T) {
	for _, mac := range []bool{true, false} {
		for _, c := range []struct {
			name, key, code string
			shift           bool
		}{
			{"new tab", "t", "KeyT", false}, {"close tab", "w", "KeyW", false}, {"address bar", "l", "KeyL", false},
			{"new window", "n", "KeyN", false}, {"reload", "r", "KeyR", false}, {"find", "f", "KeyF", false},
			{"zoom in", "+", "Equal", true}, {"zoom in without shift", "=", "Equal", false},
			{"zoom out", "-", "Minus", false}, {"actual size", "0", "Digit0", false},
			{"history", "h", "KeyH", false}, {"reopen a tab", "T", "KeyT", true}, {"print", "p", "KeyP", false},
		} {
			k := Key{Key: c.key, Code: c.code, Shift: c.shift, Mac: mac}
			if mac {
				k.Meta = true
			} else {
				k.Ctrl = true
			}
			if key, forward, cancel := Forward(k); forward || cancel {
				t.Errorf("%s (mac %v): %q %v %v", c.name, mac, key, forward, cancel)
			}
		}
	}
	for _, name := range []string{"F5", "F11", "F12"} {
		if key, forward, cancel := Forward(Key{Key: name, Code: name}); forward || cancel {
			t.Errorf("%s: %q %v %v", name, key, forward, cancel)
		}
	}
	// Alt with the arrows is Back and Forward; with a digit, a tab.
	for _, k := range []Key{
		{Key: "ArrowLeft", Code: "ArrowLeft", Alt: true}, {Key: "ArrowRight", Code: "ArrowRight", Alt: true},
		{Key: "1", Code: "Digit1", Alt: true}, {Key: "e", Code: "KeyE", Alt: true},
	} {
		if key, forward, cancel := Forward(k); forward || cancel {
			t.Errorf("%+v: %q %v %v", k, key, forward, cancel)
		}
	}
}

// A held ⌥H arrives as repeats of the same event, with its repeat flag, for the shell's held-key rule to
// place one line; the browser's action stays cancelled for every one of them.
func TestARepeatedKeyIsForwardedAsARepeat(t *testing.T) {
	first := Key{Key: "˙", Code: "KeyH", Alt: true, Mac: true}
	again := first
	again.Repeat = true
	for _, k := range []Key{first, again} {
		if key, forward, cancel := Forward(k); key != "h" || !forward || !cancel {
			t.Errorf("%+v: %q %v %v", k, key, forward, cancel)
		}
	}
	// A plain letter that repeats is for nothing the app has open: it isn't sent, as before.
	if _, forward, _ := Forward(Key{Key: "h", Code: "KeyH", Repeat: true}); forward {
		t.Error("a plain h that repeats is forwarded")
	}
}

// A key that an input method is working on is nobody's shortcut: not ⌥T, not ⌘Z, not a letter.
func TestComposingKeysAreNotShortcuts(t *testing.T) {
	for _, k := range []Key{
		{Key: "Process", Code: "KeyT", Alt: true, Composing: true},
		{Key: "z", Code: "KeyZ", Meta: true, Mac: true, Composing: true},
		{Key: "t", Code: "KeyT", Composing: true},
		{Key: "Backspace", Code: "Backspace", Composing: true},
		{Key: "Dead", Code: "KeyH", Alt: true, Composing: true},
	} {
		if key, forward, cancel := Forward(k); forward || cancel {
			t.Errorf("%+v: %q %v %v", k, key, forward, cancel)
		}
	}
}

// ⌘S saves the layout (measurements 31.7), so the browser doesn't save the page: Ctrl+S where the system isn't a
// Mac. With a field of the app focused the app does nothing with it, and the browser's dialog stays shut too.
func TestCmdSIsTheLayoutsInThePage(t *testing.T) {
	for _, c := range []struct {
		name            string
		in              Key
		key             string
		forward, cancel bool
	}{
		{"⌘S", Key{Key: "s", Code: "KeyS", Meta: true, Mac: true}, "s", true, true},
		{"Ctrl+S", Key{Key: "s", Code: "KeyS", Ctrl: true}, "s", true, true},
		{"Ctrl+S held", Key{Key: "s", Code: "KeyS", Ctrl: true, Repeat: true}, "s", true, true},
		{"⌘S with a Cyrillic letter", Key{Key: "ы", Code: "KeyS", Meta: true, Mac: true}, "s", true, true},
		{"⌘S in a field", Key{Key: "s", Code: "KeyS", Meta: true, Mac: true, OnTextArea: true}, "", false, true},
		{"Ctrl+S in a field", Key{Key: "s", Code: "KeyS", Ctrl: true, OnTextArea: true}, "", false, true},
		// The other system's form isn't the app's.
		{"Ctrl+S on a Mac", Key{Key: "s", Code: "KeyS", Ctrl: true, Mac: true}, "", false, false},
		{"the Windows key with S", Key{Key: "s", Code: "KeyS", Meta: true}, "", false, false},
		// ⌥⌘S saves the chart's image and ⇧⌘S copies it (measurements 32.15), by the key's place: ⌥ changes
		// what it types. With both, or in a field, they are nobody's.
		{"⇧⌘S", Key{Key: "S", Code: "KeyS", Meta: true, Shift: true, Mac: true}, "s", true, true},
		{"⌥⌘S", Key{Key: "ß", Code: "KeyS", Meta: true, Alt: true, Mac: true}, "s", true, true},
		{"Ctrl+Alt+S", Key{Key: "s", Code: "KeyS", Ctrl: true, Alt: true}, "s", true, true},
		{"Ctrl+Shift+S", Key{Key: "S", Code: "KeyS", Ctrl: true, Shift: true}, "s", true, true},
		{"⌥⇧⌘S", Key{Key: "Í", Code: "KeyS", Meta: true, Alt: true, Shift: true, Mac: true}, "", false, false},
		{"⌥⌘S in a field", Key{Key: "ß", Code: "KeyS", Meta: true, Alt: true, Mac: true, OnTextArea: true}, "", false, false},
		// ⌘F in a field is the indicator editor's find: the browser's own, which finds nothing in a canvas, stays shut.
		{"⌘F in a field", Key{Key: "f", Code: "KeyF", Meta: true, Mac: true, OnTextArea: true}, "", false, true},
		{"⌘F on the chart", Key{Key: "f", Code: "KeyF", Meta: true, Mac: true}, "", false, false},
		{"⌘S while an input method works", Key{Key: "s", Code: "KeyS", Meta: true, Mac: true, Composing: true}, "", false, false},
	} {
		if key, forward, cancel := Forward(c.in); key != c.key || forward != c.forward || cancel != c.cancel {
			t.Errorf("%s: %q %v %v, want %q %v %v", c.name, key, forward, cancel, c.key, c.forward, c.cancel)
		}
	}
	// A Mac's browser sends no release of S while ⌘ is down, so ⌘'s is what ends the press, under the name that
	// Gio has for it in a page.
	if key, forward, cancel := Forward(Key{Key: "Meta", Code: "MetaLeft", Mac: true}); key != "OS" || !forward || cancel {
		t.Errorf("⌘'s release: %q %v %v", key, forward, cancel)
	}
}

// "." opens the Load layout dialog, and tradingview.com cancels it (measurements 26). A layout that has the dot
// with Shift, as the French one, types it all the same, so the app gets it without Shift.
func TestDotOpensLoadInThePage(t *testing.T) {
	for _, in := range []Key{{Key: ".", Code: "Period"}, {Key: ".", Code: "Comma", Shift: true}} {
		if key, forward, cancel := Forward(in); key != "." || !forward || !cancel || ForwardShift(key, in.Shift) {
			t.Errorf("%+v: %q %v %v, with Shift %v", in, key, forward, cancel, ForwardShift(key, in.Shift))
		}
	}
	if _, forward, cancel := Forward(Key{Key: ".", Code: "Period", Repeat: true}); forward || !cancel {
		t.Errorf("a dot that repeats: %v %v", forward, cancel)
	}
	if _, forward, cancel := Forward(Key{Key: ".", Code: "Period", OnTextArea: true}); forward || cancel {
		t.Errorf("a dot in a field: %v %v", forward, cancel)
	}
}

// ⌥↵ maximizes the active chart.
func TestOptionEnterMaximizesInThePage(t *testing.T) {
	for _, in := range []Key{
		{Key: "Enter", Code: "Enter", Alt: true, Mac: true},
		{Key: "Enter", Code: "Enter", Alt: true},
		{Key: "Enter", Code: "NumpadEnter", Alt: true},
	} {
		if key, forward, cancel := Forward(in); key != "Enter" || !forward || !cancel {
			t.Errorf("%+v: %q %v %v", in, key, forward, cancel)
		}
	}
	for _, in := range []Key{
		{Key: "Enter", Code: "Enter", Alt: true, Shift: true},
		{Key: "Enter", Code: "Enter", Alt: true, OnTextArea: true},
	} {
		if key, forward, cancel := Forward(in); forward || cancel {
			t.Errorf("%+v: %q %v %v", in, key, forward, cancel)
		}
	}
}

// ⇧↓ plays and pauses the replay, ⇧→ steps it.
func TestTheReplayKeysInThePage(t *testing.T) {
	for _, name := range []string{"ArrowDown", "ArrowRight"} {
		key, forward, cancel := Forward(Key{Key: name, Code: name, Shift: true})
		if key != name || !forward || !cancel || !ForwardShift(key, true) {
			t.Errorf("⇧%s: %q %v %v, with Shift %v", name, key, forward, cancel, ForwardShift(key, true))
		}
	}
}
