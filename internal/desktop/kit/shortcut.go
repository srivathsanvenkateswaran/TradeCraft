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
// the modifiers in the order ⌃ ⌥ ⇧ ⌘ and the key, with nothing between them: "⌥T". Elsewhere it is words
// joined with " + ": "Alt + T".
//
// key.ModShortcut is ⌘ on a Mac and Ctrl elsewhere, whatever it is on the machine that prints. So a
// shortcut that is written with it reads right for both. ⌘ on its own is printed as Ctrl elsewhere. Only a
// program built for a Mac can print ⌃, as elsewhere Ctrl is key.ModShortcut.
func (s Shortcut) Label(goos string) string {
	if s.IsZero() {
		return ""
	}
	mods := s.Mods
	command := mods.Contain(key.ModShortcut) || mods.Contain(key.ModCommand)
	ctrl := mods&^key.ModShortcut&key.ModCtrl != 0
	var b strings.Builder
	if goos == "darwin" {
		if ctrl {
			b.WriteString("⌃")
		}
		if mods.Contain(key.ModAlt) {
			b.WriteString("⌥")
		}
		if mods.Contain(key.ModShift) {
			b.WriteString("⇧")
		}
		if command {
			b.WriteString("⌘")
		}
		b.WriteString(s.Key)
		return b.String()
	}
	if ctrl || command {
		b.WriteString("Ctrl + ")
	}
	if mods.Contain(key.ModAlt) {
		b.WriteString("Alt + ")
	}
	if mods.Contain(key.ModShift) {
		b.WriteString("Shift + ")
	}
	b.WriteString(s.Key)
	return b.String()
}
