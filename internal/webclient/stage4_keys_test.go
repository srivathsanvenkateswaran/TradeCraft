package webclient

import "testing"

// Stage 4's keys in the page (PR 16's T69). Each is forwarded by its key's place on the keyboard, with the
// browser's own action cancelled, on a Mac and elsewhere; what they do is the shell's (its bindings' tests).

// fwd is what Forward says of k.
type fwd struct {
	key             string
	forward, cancel bool
}

func checkForward(t *testing.T, name string, k Key, want fwd) {
	t.Helper()
	if key, forward, cancel := Forward(k); key != want.key || forward != want.forward || cancel != want.cancel {
		t.Errorf("%s: %q %v %v, want %q %v %v", name, key, forward, cancel, want.key, want.forward, want.cancel)
	}
}

// ⌥A is Add alert (measurements 12). On a Mac ⌥A types "å", so it is known by its code; on Windows Alt+A would
// open nothing of the browser's, but the browser's menu bar in Firefox takes Alt's letters.
func TestOptionAInThePage(t *testing.T) {
	checkForward(t, "⌥A on a Mac", Key{Key: "å", Code: "KeyA", Alt: true, Mac: true}, fwd{"a", true, true})
	checkForward(t, "Alt+A on Windows", Key{Key: "a", Code: "KeyA", Alt: true}, fwd{"a", true, true})
	checkForward(t, "⌥A held", Key{Key: "å", Code: "KeyA", Alt: true, Mac: true, Repeat: true}, fwd{"a", true, true})
	checkForward(t, "⌥A on a French keyboard, A at Q's place", Key{Key: "æ", Code: "KeyQ", Alt: true, Mac: true}, fwd{"", false, false})
	checkForward(t, "⌥A in a field", Key{Key: "å", Code: "KeyA", Alt: true, Mac: true, OnTextArea: true}, fwd{"", false, false})
	// ⌥⇧A isn't the app's: it stays the browser's.
	checkForward(t, "⌥⇧A", Key{Key: "Å", Code: "KeyA", Alt: true, Shift: true, Mac: true}, fwd{"", false, false})
}

// ⌥D opens the object tree's Data window (measurements 32.13). On Windows Alt+D is the browser's address bar,
// which tradingview.com takes as well while its chart has the keyboard.
func TestOptionDInThePage(t *testing.T) {
	checkForward(t, "⌥D on a Mac", Key{Key: "∂", Code: "KeyD", Alt: true, Mac: true}, fwd{"d", true, true})
	checkForward(t, "Alt+D on Windows", Key{Key: "d", Code: "KeyD", Alt: true}, fwd{"d", true, true})
	checkForward(t, "Alt+D in a field", Key{Key: "d", Code: "KeyD", Alt: true, OnTextArea: true}, fwd{"", false, false})
	// The trading keys beside it: ⌥⇧B and ⌥⇧S place limit orders (measurements 32.15), ⇧T opens the order ticket.
	checkForward(t, "⌥⇧B", Key{Key: "ı", Code: "KeyB", Alt: true, Shift: true, Mac: true}, fwd{"b", true, true})
	checkForward(t, "Alt+Shift+S on Windows", Key{Key: "S", Code: "KeyS", Alt: true, Shift: true}, fwd{"s", true, true})
	checkForward(t, "⇧T", Key{Key: "T", Code: "KeyT", Shift: true}, fwd{"T", true, false})
	// ⌥↵ flags the watchlist's rows, and maximizes a chart of a grid: one key, the shell's to share.
	checkForward(t, "⌥↵", Key{Key: "Enter", Code: "Enter", Alt: true, Mac: true}, fwd{"Enter", true, true})
	// Delete removes the object tree's selected row; the browser's Delete does nothing on a canvas, and is cancelled
	// so that nothing scrolls or goes back.
	checkForward(t, "Delete", Key{Key: "Delete", Code: "Delete"}, fwd{"Delete", true, true})
	checkForward(t, "Backspace", Key{Key: "Backspace", Code: "Backspace", Mac: true}, fwd{"Backspace", true, true})
}

// ⌥⌘S saves the chart's image and ⇧⌘S copies it (measurements 32.15), Ctrl+Alt+S and Ctrl+Shift+S elsewhere: the
// browser would save the page or open its own dialog.
func TestSnapshotKeysInThePage(t *testing.T) {
	checkForward(t, "⌥⌘S", Key{Key: "ß", Code: "KeyS", Meta: true, Alt: true, Mac: true}, fwd{"s", true, true})
	checkForward(t, "⇧⌘S", Key{Key: "S", Code: "KeyS", Meta: true, Shift: true, Mac: true}, fwd{"s", true, true})
	checkForward(t, "Ctrl+Alt+S", Key{Key: "s", Code: "KeyS", Ctrl: true, Alt: true}, fwd{"s", true, true})
	checkForward(t, "Ctrl+Shift+S", Key{Key: "S", Code: "KeyS", Ctrl: true, Shift: true}, fwd{"s", true, true})
	// The other system's forms aren't the app's.
	checkForward(t, "Ctrl+Alt+S on a Mac", Key{Key: "ß", Code: "KeyS", Ctrl: true, Alt: true, Mac: true}, fwd{"", false, false})
	checkForward(t, "the Windows key with Alt and S", Key{Key: "s", Code: "KeyS", Meta: true, Alt: true}, fwd{"", false, false})
	// The forwarded copy keeps its modifiers, so the shell tells the two apart.
	if !ForwardShift("s", true) {
		t.Error("⇧⌘S loses its Shift on the way")
	}
}

// The indicator editor's keys are a text field's: Gio hears them on its text area. ⌘S saves the file and not
// the page, ⌘F finds in the editor and not in the browser, and ⌘Z undoes the editor's typing, not the
// browser's.
func TestTheEditorsKeysInThePage(t *testing.T) {
	for _, mac := range []bool{true, false} {
		k := func(key, code string, shift bool) Key {
			return Key{Key: key, Code: code, Shift: shift, Meta: mac, Ctrl: !mac, Mac: mac, OnTextArea: true}
		}
		checkForward(t, "save", k("s", "KeyS", false), fwd{"", false, true})
		checkForward(t, "find", k("f", "KeyF", false), fwd{"", false, true})
		checkForward(t, "undo", k("z", "KeyZ", false), fwd{"", false, true})
		checkForward(t, "redo", k("Z", "KeyZ", true), fwd{"", false, true})
		// Not sent again: Gio has them already, and a copy would make two.
		for _, key := range []Key{k("s", "KeyS", false), k("f", "KeyF", false)} {
			if Hide(key) {
				t.Errorf("%+v is kept from Gio", key)
			}
		}
		// Copy, cut and paste are the browser's events (the page's clipboard), and its find of the next match
		// with ⌘G stays the browser's.
		for _, c := range []string{"c", "x", "v", "g"} {
			checkForward(t, "⌘"+c, k(c, "Key"+string(c[0]-'a'+'A'), false), fwd{"", false, false})
		}
	}
}

// What the browser keeps for itself stays the browser's on every surface stage 4 added: ⌘T, ⌘W, ⌘N, ⌘L and ⌘F
// outside a field, Alt with the arrows (Back and Forward) and F5, also with a page of stage 4 open.
func TestBrowserKeysStayTheBrowsers(t *testing.T) {
	for _, mac := range []bool{true, false} {
		for _, c := range []string{"t", "w", "n", "l", "f", "r", "d", "a", "b", "p"} {
			k := Key{Key: c, Code: "Key" + string(c[0]-'a'+'A'), Meta: mac, Ctrl: !mac, Mac: mac}
			checkForward(t, "the shortcut with "+c, k, fwd{"", false, false})
		}
		// Ctrl and ⌘ with Shift: reopen a closed tab, Chrome's tab search; and ⌘⇧D, bookmark all tabs.
		for _, c := range []string{"t", "a", "d", "n", "b"} {
			k := Key{Key: c, Code: "Key" + string(c[0]-'a'+'A'), Shift: true, Meta: mac, Ctrl: !mac, Mac: mac}
			checkForward(t, "the shortcut with Shift and "+c, k, fwd{"", false, false})
		}
	}
	for _, k := range []Key{
		{Key: "ArrowLeft", Code: "ArrowLeft", Alt: true}, {Key: "ArrowRight", Code: "ArrowRight", Alt: true},
		{Key: "F5", Code: "F5"}, {Key: "F11", Code: "F11"}, {Key: "F12", Code: "F12"},
		// Alt with a letter that the app hasn't bound: Firefox's menus on Windows (Alt+E, Alt+B; Alt+F arms a drawing tool).
		{Key: "e", Code: "KeyE", Alt: true}, {Key: "b", Code: "KeyB", Alt: true},
	} {
		checkForward(t, k.Code, k, fwd{"", false, false})
	}
}
