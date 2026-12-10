package kit

import (
	"strings"

	"gioui.org/io/key"
)

// Shortcut is a key with the modifiers that are held with it, for printing in tooltips and menus.
type Shortcut struct {
	Mods key.Modifiers
	Key  string // "T", "R", "⌫", "Enter"
}

// IsZero is whether there is no shortcut.
func (s Shortcut) IsZero() bool { return s == Shortcut{} }

// Label is how the shortcut is printed on goos, a runtime.GOOS. On a Mac ("darwin") it is the glyphs of
// the modifiers in the order ⌃ ⌘ ⌥ ⇧ and the key, with nothing between them: "⌥T", "⌘⌥H". That is
// tradingview.com's order ("⌘ + ⌥ + H", 24.3), with ⌘ where Ctrl is elsewhere, not the macOS menus' ⌥⌘H: the
// Mac's menu bar prints its own (macmenu). Elsewhere it is words joined with " + ": "Alt + T".
//
// key.ModShortcut is ⌘ on a Mac and Ctrl elsewhere, whatever it is on the machine that prints. So a
// shortcut that is written with it reads right for both. ⌘ on its own is printed as Ctrl elsewhere. Only a
// program built for a Mac can print ⌃, as elsewhere Ctrl is key.ModShortcut.
func (s Shortcut) Label(goos string) string {
	if goos == "darwin" {
		return strings.Join(s.Parts(goos), "")
	}
	return strings.Join(s.Parts(goos), " + ")
}

// Parts is the shortcut's keys one by one in the order Label prints them, for a tooltip, which draws each
// in a box: "⌥" and "T" on a Mac, "Alt" and "T" elsewhere.
func (s Shortcut) Parts(goos string) []string {
	if s.IsZero() {
		return nil
	}
	mods := s.Mods
	command := mods.Contain(key.ModShortcut) || mods.Contain(key.ModCommand)
	ctrl := mods&^key.ModShortcut&key.ModCtrl != 0
	var parts []string
	add := func(on bool, mac, others string) {
		switch {
		case !on:
		case goos == "darwin":
			parts = append(parts, mac)
		default:
			parts = append(parts, others)
		}
	}
	if goos == "darwin" {
		add(ctrl, "⌃", "")
		add(command, "⌘", "")
	} else {
		add(ctrl || command, "", "Ctrl")
	}
	add(mods.Contain(key.ModAlt), "⌥", "Alt")
	add(mods.Contain(key.ModShift), "⇧", "Shift")
	return append(parts, s.Key)
}
