//go:build js && wasm

package main

import (
	"syscall/js"

	"tradecraft/internal/webclient"
)

// addressBar is the page's address and title in the browser: the address opens the chart on screen, also
// after a reload, and the title has its price. A change of the address adds nothing to the browser's
// history, so Back leaves the page, as on tradingview.com (measurements file, section 28).
type addressBar struct {
	window js.Value
	addr   string // of the chart on screen; "" before there is one
}

// query is what the page was opened with, "?symbol=…&interval=…" or "".
func (b *addressBar) query() string { return text(b.window.Get("location").Get("search")) }

// show is the shell's OnChart. Both are set as text: nothing of them becomes markup.
func (b *addressBar) show(symbol, tf, title string) {
	b.window.Get("document").Set("title", title)
	if addr := webclient.FormatAddress(symbol, tf); addr != b.addr {
		b.addr = addr
		b.put()
	}
}

// put writes the address over the one there is.
func (b *addressBar) put() {
	if b.addr == "" {
		return
	}
	defer func() { recover() }() // Safari refuses more than 100 changes in a short time
	b.window.Get("history").Call("replaceState", nil, "", b.addr)
}

// keepHistory leaves the browser's history to the browser. Gio adds an entry to it when its window opens, and
// goes back once more when Back has reached the entry before. With that entry there would be a Back in a tab
// that has nowhere to go back to, and the entry left behind has the address that the page was opened with: a
// Forward to it would open that chart again. So Gio's entry isn't made, and Gio doesn't hear of Back. Call it
// before the window opens, and started once it has.
func (b *addressBar) keepHistory() (started func()) {
	history := b.window.Get("history")
	none := js.FuncOf(func(js.Value, []js.Value) any { return nil })
	history.Set("pushState", none) // on the object, in front of the browser's own
	// Within the page the browser goes back only after somebody has added a # to its address. The entry
	// there may have an older chart's address.
	listenTo(b.window, "popstate", func(e js.Value) {
		e.Call("stopImmediatePropagation")
		b.put()
	})
	return func() {
		history.Delete("pushState")
		none.Release()
	}
}
