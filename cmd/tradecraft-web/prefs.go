//go:build js && wasm

package main

import "syscall/js"

// The keys of the page's own storage in the browser. The loader page reads the theme's (boot.js).
const (
	prefsKey = "tradecraft.prefs"
	themeKey = "tradecraft.theme"
)

// stored is the text under key in the browser's localStorage, and whether there is one. A browser that
// refuses storage (private windows of some, a setting of others) throws for every use of it, which is the
// same as having nothing.
func stored(key string) (text string, ok bool) {
	defer func() {
		if recover() != nil {
			text, ok = "", false
		}
	}()
	v := js.Global().Get("localStorage").Call("getItem", key)
	if v.Type() != js.TypeString {
		return "", false
	}
	return v.String(), true
}

// keep puts text under key in localStorage, if the browser lets it.
func keep(key, text string) {
	defer func() { recover() }() // refused, or full: nothing is kept
	js.Global().Get("localStorage").Call("setItem", key, text)
}

// localPrefs is the shell's PrefsStore in a page: what the desktop app keeps in desktop.json is in the
// browser's localStorage, for this browser alone. A browser that refuses storage keeps nothing, which is
// no error: the page works without.
type localPrefs struct{}

func (localPrefs) Load() ([]byte, error) {
	text, ok := stored(prefsKey)
	if !ok {
		return nil, nil
	}
	return []byte(text), nil
}

func (localPrefs) Save(b []byte) error {
	keep(prefsKey, string(b))
	return nil
}
