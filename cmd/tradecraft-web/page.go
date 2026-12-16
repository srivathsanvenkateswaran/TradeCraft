//go:build js && wasm

package main

import (
	"strings"
	"syscall/js"
	"time"

	"tradecraft/internal/desktop/shell"
	"tradecraft/internal/state"
	"tradecraft/internal/state/remote"
	"tradecraft/internal/webclient"
)

// awayTick is how often the page looks at the clock for a sleep of the machine (webclient.Presence.Tick).
const awayTick = 5 * time.Second

// listenTo has fn called for an event of target's, for as long as the page lives. fn runs in the
// browser's callback, where nothing may wait for the browser: it starts a goroutine for what does.
func listenTo(target js.Value, event string, fn func(e js.Value)) {
	target.Call("addEventListener", event, js.FuncOf(func(_ js.Value, args []js.Value) any {
		fn(args[0])
		return nil
	}))
}

// keepUploadBuffer gives window's ArrayBuffers a length, the same as their byteLength. Gio copies what it
// gives to WebGL into an ArrayBuffer, which it means to keep and use again: it looks at the length to see
// whether the buffer is large enough (v0.10.3, internal/gl/gl_js.go, resizeByteBuffer). An ArrayBuffer has
// none, so Gio made a new one for each path, which the browser clears first and has to collect later: 5 MB a
// frame while a chart with three indicators pans.
func keepUploadBuffer(window js.Value) {
	object, proto := window.Get("Object"), window.Get("ArrayBuffer").Get("prototype")
	if object.Call("getOwnPropertyDescriptor", proto, "length").Truthy() {
		return
	}
	// Reflect's says no where Object's throws, as in a browser that froze the prototype. The page is only slower then.
	window.Get("Reflect").Call("defineProperty", proto, "length", object.Call("getOwnPropertyDescriptor", proto, "byteLength"))
}

// pageVisible is the shell's Visible: a tab that isn't shown asks for no quotes. Without a document, as in
// the tests, the page counts as shown.
func pageVisible() bool {
	doc := js.Global().Get("document")
	return doc.Type() != js.TypeObject || !doc.Get("hidden").Truthy()
}

// watchPresence tells present when the page is hidden and shown, and the store what follows from it: a
// hidden page saves at once, since it may never be shown again, and a page that comes back after long
// asks for the whole state, since its stream may have ended without the browser noticing.
func watchPresence(present *webclient.Presence, st *remote.Store) {
	doc := js.Global().Get("document")
	if doc.Get("hidden").Bool() { // opened in a tab that isn't the front one
		present.Hidden()
	}
	listenTo(doc, "visibilitychange", func(js.Value) {
		if doc.Get("hidden").Bool() {
			st.Returned(present.Hidden())
			st.Save()
			return
		}
		st.Returned(present.Shown())
	})
	// A machine that slept with the page in front: no event says so, but the clock does.
	go func() {
		for {
			time.Sleep(awayTick)
			st.Returned(present.Tick())
		}
	}()
}

// watchLeaving sends what isn't saved when the page goes, and has the browser ask before it goes with
// something that could get lost.
func watchLeaving(st *remote.Store) {
	window := js.Global()
	// The page is going: closed, reloaded, or put away by a phone. The store starts its PATCH on a
	// goroutine, which runs before this callback returns to the browser, with keepalive, so the browser
	// finishes the request after the page is gone.
	listenTo(window, "pagehide", func(js.Value) { st.Leave() })
	listenTo(window, "beforeunload", func(e js.Value) {
		if !st.Leave() {
			e.Call("preventDefault") // the browser asks whether to leave
			e.Set("returnValue", true)
		}
	})
}

// watchFocus tells the shell when the page loses the keyboard, and gives it back to the text field that had
// it when the page does.
//
// Gio's own Focused is about its hidden text area, not the page. And when the page's window loses the
// browser's focus, Gio takes it from the text area as well, so the browser has nothing to give it back to:
// the app's field still had its caret, and the letters went to the window and were typed nowhere.
func watchFocus(window js.Value, area func() js.Value, sh inputUser) {
	listenTo(window, "blur", func(js.Value) { sh.Blur() })
	listenTo(window, "focus", func(js.Value) {
		if to := area(); to.Truthy() && sh.InField() {
			to.Call("focus")
		}
	})
}

// keepTheme writes the state's theme where the loader page reads it (boot.js), now and whenever it
// changes, so that the next load starts in the right colours. The page's own background follows too:
// it shows at the edges while the window is resized.
func keepTheme(st *remote.Store) {
	last := ""
	write := func() {
		name := "dark"
		st.View(func(s *state.State) {
			if s.Settings != nil && s.Settings.Theme != nil && *s.Settings.Theme == "light" {
				name = "light"
			}
		})
		if name == last {
			return
		}
		last = name
		keep(themeKey, name)
		js.Global().Get("document").Get("documentElement").Get("dataset").Set("theme", name)
	}
	write()
	st.Subscribe(func(c state.Change) {
		for _, k := range c.Keys {
			if k == "settings" {
				write()
			}
		}
	})
}

// openURL is the shell's OpenURL: the server's own page in this tab, for a path, and a web page in a new one,
// which gets no handle on this one. Anything else is left: a headline's link comes from a feed.
func openURL(url string) {
	defer func() { recover() }() // a browser that refuses
	path, web := openTarget(url)
	switch {
	case path != "":
		js.Global().Get("location").Call("assign", path)
	case web != "":
		js.Global().Call("open", web, "_blank", "noopener,noreferrer")
	}
}

// openTarget is where openURL goes with url: path, a page of this server ("/news-flow/"), or web, an absolute
// http or https URL with a host and no user (shell.WebURL); both "" for anything else, "//host" among them.
func openTarget(url string) (path, web string) {
	if strings.HasPrefix(url, "/") {
		if strings.HasPrefix(url, "//") || strings.HasPrefix(url, "/\\") {
			return "", ""
		}
		return url, ""
	}
	return "", shell.WebURL(url)
}
