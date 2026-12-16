package shell

import (
	"image"
	"testing"

	"gioui.org/io/key"

	"tradecraft/internal/desktop/kit"
)

// PageShortcuts is every shortcut that the shell reads in a page whose visitor is on goos, for the tests of
// package shell_test: the table's, those that files add (addBinding) and the drawing tools'.
func PageShortcuts(t *testing.T, goos string) (out []kit.Shortcut) {
	ts := openTestShellWith(t, "{}", &memPrefs{}, image.Pt(1280, 800), 1, func(_ *fakeData, c *Config) { c.GOOS, c.Web = goos, true })
	for _, b := range bindings {
		if b.Web {
			out = append(out, ts.keysOf(b.Keys))
		}
	}
	for _, b := range ts.keys.added {
		// ⌫ and Delete are keys Gio hears in a page itself, as the drawings' ⌫: the page sends nothing on for them.
		if b.Web && b.Name != key.NameDeleteBackward && b.Name != key.NameDeleteForward {
			out = append(out, kit.Shortcut{Mods: ts.bindingMods(b), Key: string(b.Name)})
		}
	}
	for _, k := range append(armKeys(), instantKeys()...) {
		out = append(out, k.Keys)
	}
	return out
}
