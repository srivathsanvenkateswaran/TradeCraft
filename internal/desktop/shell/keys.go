package shell

import (
	"slices"

	"gioui.org/io/event"
	"gioui.org/io/key"
	"gioui.org/layout"

	"tradecraft/internal/desktop/chart/scale"
	"tradecraft/internal/desktop/kit"
)

// command is what a shortcut does.
type command uint8

const (
	cmdLog        command = iota // log scale on or off, saved in the pane's log
	cmdPercent                   // percent scale on or off, saved in the pane's scale
	cmdInvert                    // the scale upside down or back, saved in the pane's inverted
	cmdResetView                 // back to the latest bars with auto scale
	cmdIndicators                // the Indicators dialog
	cmdGoTo                      // the Go to dialog
	cmdUndo                      // the drawings' undo stack: back (undo.go)
	cmdRedo                      // and forth
	cmdHideAll                   // the drawing column's Hide: all drawings hidden, or shown again (drawmodes.go)
)

// bindings is every shortcut of the app: the one table tooltips and menus print from. Web is false for a
// shortcut that a browser keeps for itself (⌘T, ⌘W, ⌘L, ⌘N and their Ctrl forms); none of 1b's is one.
var bindings = []struct {
	Keys kit.Shortcut
	Cmd  command
	Web  bool
}{
	{kit.Shortcut{Mods: key.ModAlt, Key: "L"}, cmdLog, true},
	{kit.Shortcut{Mods: key.ModAlt, Key: "P"}, cmdPercent, true},
	{kit.Shortcut{Mods: key.ModAlt, Key: "I"}, cmdInvert, true},
	{kit.Shortcut{Mods: key.ModAlt, Key: "R"}, cmdResetView, true},
	{indicatorsKeys, cmdIndicators, true},
	{goToKeys, cmdGoTo, true},
	// key.ModShortcut is the system's: ⌘ on a Mac and Ctrl elsewhere, by Config.GOOS (keysOf).
	{kit.Shortcut{Mods: key.ModShortcut, Key: "Z"}, cmdUndo, true},
	{kit.Shortcut{Mods: key.ModShortcut, Key: "Y"}, cmdRedo, true},
	// ⌘⌥H, Ctrl+Alt+H elsewhere (measurements 12 and 24.3). In a page a Mac may keep it for Hide Others
	// (Task D69).
	{hideAllKeys, cmdHideAll, true},
}

// keysOf is a binding's shortcut on the system the shell is for: key.ModShortcut, which Gio fixes when the
// program is built, becomes ⌘ on a Mac and Ctrl elsewhere by Config.GOOS, which in a page is the visitor's.
func (s *Shell) keysOf(k kit.Shortcut) kit.Shortcut {
	if k.Mods.Contain(key.ModShortcut) {
		k.Mods &^= key.ModShortcut
		k.Mods |= shortcutMod(s.cfg.GOOS)
	}
	return k
}

// shortcutMod is the modifier of the system goos's shortcuts.
func shortcutMod(goos string) key.Modifiers {
	if goos == "darwin" || goos == "ios" {
		return key.ModCommand
	}
	return key.ModCtrl
}

// PageHasAlt is whether ⌥ with letter, one of A to Z, is a shortcut of the app's in a page, which takes it
// from the browser then. ⌥ with any other is the browser's: on Windows Alt+D is its address bar.
func PageHasAlt(letter string) bool {
	for _, b := range bindings {
		if b.Web && b.Keys.Mods == key.ModAlt && b.Keys.Key == letter {
			return true
		}
	}
	for _, k := range append(armKeys(), instantKeys()...) { // ⌥T arms Trendline, ⌥H puts a Horizontal line
		if k.Keys.Mods == key.ModAlt && k.Keys.Key == letter {
			return true
		}
	}
	return pageAlts[letter]
}

// pageAlts is the letters that a file's added binding has ⌥ with in a page (addPageAlt).
var pageAlts = map[string]bool{}

// addPageAlt has a page take ⌥ with letter from the browser, for a key that a file adds with addBinding and
// Web: an added binding is a shell's, and PageHasAlt is asked without one. It is called from an init function.
func addPageAlt(letter string) { pageAlts[letter] = true }

// PageHasAltShift is PageHasAlt for ⌥⇧ with letter: ⌥⇧R arms Rectangle (measurements 25.1).
func PageHasAltShift(letter string) bool {
	for _, k := range armKeys() {
		if k.Keys.Mods == key.ModAlt|key.ModShift && k.Keys.Key == letter {
			return true
		}
	}
	return pageAltShifts[letter]
}

// pageAltShifts is the letters that a file's added binding has ⌥⇧ with in a page (addPageAltShift).
var pageAltShifts = map[string]bool{}

// addPageAltShift is addPageAlt for ⌥⇧ with letter: ⌥⇧B and ⌥⇧S place limit orders (measurements 32.15). It
// is called from an init function.
func addPageAltShift(letter string) { pageAltShifts[letter] = true }

// indicatorsKeys opens the Indicators dialog, as on tradingview.com.
var indicatorsKeys = kit.Shortcut{Key: "/"}

// keys is what the shell keeps for reading keys.
type keys struct {
	// held is the key of the shortcut that is down. AppKit and browsers repeat a held key's press, and only
	// the first one counts.
	held key.Name
	// letter and digit get the letters A to Z and the digits 0 to 9 typed on the window, with or without
	// Shift: symbol search (Task 26) and the change-interval box (Task 27). digit gets "," too, without Shift,
	// which opens the box on tradingview.com as a digit does. Without one, those keys aren't read.
	letter, digit func(string)
	// typedTo is the handler that got a letter or digit in this frame. The frame's other letters and digits
	// go to it too: "1D", "ES1!" or "1INCH" typed faster than a frame stays in one box.
	typedTo func(string)
	filters []event.Filter // what readKeys reads; nil when it has to be made again
	added   []binding      // the keys files added (bindings.go), read after the table
}

// heldWith is the modifiers whose release ends a shortcut that is held: ⌥, and ⌘ under both of its names. From a
// page it comes as NameSuper, the one that Gio has for it there (webclient.Forward).
var heldWith = []key.Name{key.NameAlt, key.NameCommand, key.NameSuper}

// readKeys reads the keys the window has for the shell: the shortcuts, letters and digits. It is the first
// thing in Layout.
//
// It asks the FocusSet once, before the first key, and doesn't again in the frame. A field that gets the
// focus in the middle of the frame, as symbol search's does at the first letter, gets text from the next
// frame on; the keys of this one are still the shell's, and its handlers put them in with TextField.Insert.
// While a field has the focus, or a popup is open, it reads nothing: the field types the letters, the popup
// takes Esc, and no shortcut fires under a dialog or a menu.
//
// It reads one filter per key and none with an empty name, which would take every key. In a browser Gio
// reports the Back button as a key, and when a filter takes it, sends the browser forward again.
func (s *Shell) readKeys(gtx layout.Context) {
	if s.focus.Typing(gtx) || s.host.Any() {
		s.keys.held = ""
		return
	}
	s.readEsc(gtx)
	if s.keys.filters == nil {
		s.keys.filters = s.keyFilters()
	}
	s.keys.typedTo = nil
	for {
		ev, ok := gtx.Event(s.keys.filters...)
		if !ok {
			return
		}
		if e, ok := ev.(key.Event); ok {
			s.key(e)
		}
	}
}

// keyFilters is what readKeys reads.
func (s *Shell) keyFilters() []event.Filter {
	var fs []event.Filter
	for _, b := range bindings {
		if b.Web || !s.cfg.Web {
			k := s.keysOf(b.Keys)
			fs = append(fs, key.Filter{Name: key.Name(k.Key), Required: k.Mods})
		}
	}
	fs = append(fs, s.addedFilters()...)
	fs = append(fs, key.Filter{Name: key.NameLeftArrow}, key.Filter{Name: key.NameRightArrow})
	fs = append(fs, drawKeyFilters()...)
	// When ⌥ goes up before the letter, macOS sends the letter's release without ⌥, which the shortcut's
	// filter doesn't match. The release of ⌥ ends the press then. And ⌘'s ends that of ⌘S, as nothing sends the
	// release of S while ⌘ is down.
	for _, n := range heldWith {
		fs = append(fs, key.Filter{Name: n, Optional: key.ModAlt | key.ModCtrl | key.ModShift | key.ModCommand | key.ModSuper})
	}
	add := func(from, to rune) {
		for r := from; r <= to; r++ {
			fs = append(fs, key.Filter{Name: key.Name(r), Optional: key.ModShift})
		}
	}
	// The digit handler gets the letters that follow a digit in the same frame ("1D"), also without a
	// letter handler.
	if s.keys.letter != nil || s.keys.digit != nil {
		add('A', 'Z')
	}
	if s.keys.digit != nil {
		add('0', '9')
		fs = append(fs, key.Filter{Name: ","})
	}
	// "^" opens symbol search as a letter does, for Yahoo's indices (^FTSE). AppKit and browsers name the
	// key "^", with Shift on a U.S. layout; Windows names it "6" with Shift, which the digits' filter reads.
	// key() takes Windows' Shift+6 for "^" on every layout: Gio doesn't say which one is in use, so on a
	// layout where Shift+6 is another character it opens symbol search with "^" too.
	if s.keys.letter != nil {
		fs = append(fs, key.Filter{Name: "^", Optional: key.ModShift})
	}
	return fs
}

// key does what e asks for.
func (s *Shell) key(e key.Event) {
	if e.State == key.Release {
		if e.Name == s.keys.held || slices.Contains(heldWith, e.Name) {
			s.keys.held = ""
		}
		return
	}
	// ⌥ and ⌘ alone are read only for their release, and leave a tooltip where it is.
	if slices.Contains(heldWith, e.Name) {
		return
	}
	// As every other key does on TradingView. The kit's widgets hide the tooltip for the keys they read;
	// the host can't see those that the shell reads.
	s.host.HideTip()
	// A frame whose letters or digits have gone to a handler is typing: a shortcut in it is a key pressed
	// with the burst, not a command. ⌥L in the burst that opens symbol search doesn't switch the scale.
	for _, b := range bindings {
		if s.keys.typedTo != nil {
			break
		}
		if k := s.keysOf(b.Keys); key.Name(k.Key) == e.Name && k.Mods == e.Modifiers && (b.Web || !s.cfg.Web) {
			if b.Cmd == cmdUndo || b.Cmd == cmdRedo { // a held key goes on undoing, as in a field
				s.run(b.Cmd)
				return
			}
			if e.Name != s.keys.held {
				s.keys.held = e.Name
				s.run(b.Cmd)
			}
			return
		}
	}
	if s.keys.typedTo == nil && s.addedKey(e) {
		return
	}
	if s.keys.typedTo == nil && s.drawKey(e) {
		return
	}
	// The arrows move the chart by a bar, to older ones with the left one, as on tradingview.com. A key that is
	// held goes on.
	switch e.Name {
	case key.NameLeftArrow:
		s.chart.Pan(s.chart.Spacing())
		return
	case key.NameRightArrow:
		s.chart.Pan(-s.chart.Spacing())
		return
	}
	if e.Modifiers&^key.ModShift != 0 || len(e.Name) != 1 {
		return
	}
	name := string(e.Name)
	if name == "6" && e.Modifiers == key.ModShift && s.cfg.GOOS == "windows" && !s.cfg.Web {
		name = "^"
	}
	to := s.keys.typedTo
	if to == nil {
		switch c := name[0]; {
		case 'A' <= c && c <= 'Z' || c == '^':
			to = s.keys.letter
		case '0' <= c && c <= '9' || c == ',':
			to = s.keys.digit
		}
	}
	if to != nil {
		s.keys.typedTo = to
		to(name)
	}
}

// run does c to the chart on screen. What it changes of the price scale is written to the pane (saveScale), and
// is an undo entry (viewEdit).
func (s *Shell) run(c command) {
	switch c {
	case cmdLog:
		s.viewEdit(undoLog, func() { s.chart.ToggleMode(scale.Log); s.saveScale() })
	case cmdPercent:
		s.viewEdit(undoPercent, func() { s.chart.ToggleMode(scale.Percent); s.saveScale() })
	case cmdInvert:
		s.viewEdit(undoInvert, func() { s.chart.SetInverted(!s.chart.Inverted()); s.saveScale() })
	case cmdResetView:
		s.chart.ResetView()
	case cmdIndicators:
		s.openPicker()
	case cmdGoTo:
		s.openGoTo()
	case cmdUndo:
		s.undo()
	case cmdRedo:
		s.redo()
	case cmdHideAll:
		s.toggleHideAll()
	}
}

// Blur tells the shell that the window, or the page, lost the keyboard. The release of a key that is down
// then goes elsewhere, so the shell forgets the held key. On the desktop the window loop calls it when
// app.ConfigEvent has Focused false. In a browser Gio's Focused is about its hidden text area, not the
// page, so the page's own blur event calls it (stage 1c).
//
// The text box on the chart ends then, with its text kept (drawtext.go).
func (s *Shell) Blur() {
	s.keys.held = ""
	s.text.blurred.Store(true)
	s.cfg.Wake()
}

// InField is whether a text field has the keyboard, as of the last frame. A page that gets the browser's
// focus back asks it, between frames.
func (s *Shell) InField() bool { return s.focus.HasField() }

// Selected is the selected text of the text field that has the keyboard, "" without one: what a page's
// copy and cut events put on the clipboard. A page calls it from the browser's event, between frames.
func (s *Shell) Selected() string { return s.focus.Selected() }

// Replace types text over the selection of the text field that has the keyboard, or takes the selection
// out when text is "": a page's paste and cut events. The field does it in the next frame, which Replace
// asks for; one that is just getting the keyboard does too (kit.FocusSet.Replace). It may be called on any
// goroutine.
func (s *Shell) Replace(text string) {
	s.focus.Replace(text)
	s.cfg.Wake()
}

// onLetter has fn called with each letter A to Z, and "^", typed on the window, without a field or popup that
// takes it. Shift+E is "E" too.
func (s *Shell) onLetter(fn func(letter string)) { s.keys.letter, s.keys.filters = fn, nil }

// onDigit has fn called with each digit 0 to 9 and each "," typed on the window, as onLetter does for letters.
func (s *Shell) onDigit(fn func(digit string)) { s.keys.digit, s.keys.filters = fn, nil }
