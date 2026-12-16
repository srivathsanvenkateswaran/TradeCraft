package shell

import (
	"gioui.org/io/event"
	"gioui.org/io/key"
)

// binding is a key of the window that a file adds for itself (addBinding); keys.go reads them after its own
// table, so that the pull requests after the grid add keys without editing the same lines.
type binding struct {
	Name key.Name
	Mods key.Modifiers // key.ModShortcut is ⌘ on a Mac and Ctrl elsewhere, as in the table
	Web  bool          // also in the page
	// When, if set, is whether the key is the window's now: while it is false the key isn't read at all, and
	// goes where it would without the binding (Tab to the next button, say). A change of what it says
	// takes effect once keyFiltersChanged is called.
	When func() bool
	Do   func()
}

// addBinding adds a key to the window.
func (s *Shell) addBinding(b binding) {
	s.keys.added = append(s.keys.added, b)
	s.keys.filters = nil
}

// keyFiltersChanged has the keys' filters made again in the next frame: a binding's When may say otherwise.
func (s *Shell) keyFiltersChanged() { s.keys.filters = nil }

// bindingOn is whether b is read now.
func (s *Shell) bindingOn(b binding) bool {
	return (b.Web || !s.cfg.Web) && (b.When == nil || b.When())
}

// bindingMods is b's modifiers on the system the shell is for.
func (s *Shell) bindingMods(b binding) key.Modifiers {
	m := b.Mods
	if m.Contain(key.ModShortcut) {
		m = m&^key.ModShortcut | shortcutMod(s.cfg.GOOS)
	}
	return m
}

// addedFilters is the filters of the added keys that are read now.
func (s *Shell) addedFilters() []event.Filter {
	var fs []event.Filter
	for _, b := range s.keys.added {
		if s.bindingOn(b) {
			fs = append(fs, key.Filter{Name: b.Name, Required: s.bindingMods(b)})
		}
	}
	return fs
}

// addedKey does what an added key asks for, and reports whether e was one. A held key's repeats count once.
func (s *Shell) addedKey(e key.Event) bool {
	for _, b := range s.keys.added {
		if b.Name != e.Name || s.bindingMods(b) != e.Modifiers || !s.bindingOn(b) {
			continue
		}
		if e.Name != s.keys.held {
			s.keys.held = e.Name
			b.Do()
		}
		return true
	}
	return false
}

// PageKey is a key that a file added for the page too (Web), as the shell's system has it: key.ModShortcut is
// ⌘ or Ctrl by then.
type PageKey struct {
	Name key.Name
	Mods key.Modifiers
}

// PageKeys is every key that a file added for the page too, whether or not it is read now: what a page's key
// forwarding must give the app (cmd/tradecraft-web's tests ask it of webclient.Forward).
func (s *Shell) PageKeys() []PageKey {
	var out []PageKey
	for _, b := range s.keys.added {
		if b.Web {
			out = append(out, PageKey{Name: b.Name, Mods: s.bindingMods(b)})
		}
	}
	return out
}
