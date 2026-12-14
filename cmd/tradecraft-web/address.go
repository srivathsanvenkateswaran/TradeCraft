//go:build js && wasm

package main

import "syscall/js"

// The page's address opens its symbol and interval when the page loads (webclient.ParseAddress), and stays as
// it is after that, whatever the chart shows, as on tradingview.com (measurements file, section 28). Its path
// names the layout, /app/chart/<id>/, which changes when the page opens another (showAddress).

// pageQuery is what the page was opened with, "?symbol=…&interval=…" or "".
func pageQuery(window js.Value) string { return text(window.Get("location").Get("search")) }

// pagePath is the path the page was opened at, "/app" or "/app/chart/<id>/".
func pagePath(window js.Value) string { return text(window.Get("location").Get("pathname")) }

// showAddress shows path, the address of the layout the page shows now, in the place of the page's own, with the
// query the page was opened with, as TradingView keeps it on /chart/<id>/; without an entry in the history:
// Back still leaves the page.
func showAddress(window js.Value, path string) {
	if h := window.Get("history"); h.Type() == js.TypeObject {
		h.Call("replaceState", nil, "", path+pageQuery(window))
	}
}

// setTitle sets the tab's title, as text: nothing of it becomes markup.
func setTitle(window js.Value, title string) { window.Get("document").Set("title", title) }

// keepHistory leaves the browser's history to the browser, so that Back leaves the page at once. Gio adds an
// entry to it when its window opens, and goes back once more when Back has reached the entry before. With that
// entry a tab that has nowhere to go back to would have a Back, and the page would be in the history twice. So
// Gio's entry isn't made, and Gio doesn't hear of a Back within the page, which there is only after somebody
// has added a # to the address. Call it before the window opens, and started once it has.
func keepHistory(window js.Value) (started func()) {
	history := window.Get("history")
	none := js.FuncOf(func(js.Value, []js.Value) any { return nil })
	history.Set("pushState", none) // on the object, in front of the browser's own
	listenTo(window, "popstate", func(e js.Value) { e.Call("stopImmediatePropagation") })
	return func() {
		history.Delete("pushState")
		none.Release()
	}
}
