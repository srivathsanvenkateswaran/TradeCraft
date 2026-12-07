package kit

import (
	"testing"

	"gioui.org/io/key"
)

func TestShortcutLabels(t *testing.T) {
	for _, tc := range []struct {
		s           Shortcut
		mac, others string
	}{
		{Shortcut{key.ModAlt, "T"}, "⌥T", "Alt + T"},
		{Shortcut{key.ModShortcut | key.ModAlt, "H"}, "⌥⌘H", "Ctrl + Alt + H"},
		{Shortcut{key.ModAlt | key.ModShift, "R"}, "⌥⇧R", "Alt + Shift + R"},
		{Shortcut{0, "Enter"}, "Enter", "Enter"},
		{Shortcut{key.ModCommand, "C"}, "⌘C", "Ctrl + C"},
		{Shortcut{key.ModShortcut | key.ModShift, "⌫"}, "⇧⌘⌫", "Ctrl + Shift + ⌫"},
		{Shortcut{}, "", ""},
	} {
		if got := tc.s.Label("darwin"); got != tc.mac {
			t.Errorf("%+v on darwin is %q, want %q", tc.s, got, tc.mac)
		}
		for _, goos := range []string{"windows", "linux"} {
			if got := tc.s.Label(goos); got != tc.others {
				t.Errorf("%+v on %s is %q, want %q", tc.s, goos, got, tc.others)
			}
		}
	}
}

func TestShortcutIsZero(t *testing.T) {
	if !(Shortcut{}).IsZero() {
		t.Error("the zero value isn't zero")
	}
	for _, s := range []Shortcut{{Key: "T"}, {Mods: key.ModAlt}} {
		if s.IsZero() {
			t.Errorf("%+v is zero", s)
		}
	}
}
