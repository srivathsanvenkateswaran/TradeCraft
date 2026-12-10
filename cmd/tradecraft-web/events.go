//go:build js && wasm

package main

import (
	"encoding/json"
	"syscall/js"
	"time"

	"tradecraft/internal/state"
)

// eventsRetry is how long the page waits before it opens a new stream when the browser has given one up.
// It is what the server's "retry:" line asks of the browser for its own new tries. Tests make it short.
var eventsRetry = 3 * time.Second

// events is the page's end of the server's event stream, /api/events.
type events struct {
	origin     string             // this page's own changes in the stream: "http:" and its id
	state      func(state.Change) // a "state" event of somebody else's: who changed which keys, and which layouts
	indicators func()             // an "indicators" event
	opened     func()             // the stream is open: at the start, and after every time it broke
}

// listen opens the stream and keeps it open for as long as the page lives. Its callbacks only start
// goroutines: nothing here may wait in a callback of the browser's.
//
// The browser opens a broken stream again by itself, after the 3 s the server asks for, when the server is
// started again or the machine wakes. It gives up for good when the server answers with something that
// isn't a stream; then the page opens a new one.
func (e events) listen() {
	src := js.Global().Get("EventSource").New("/api/events")
	// The stream's callbacks, which live as long as it does: until the page goes, or until the browser
	// gives the stream up and the page opens the next one.
	var funcs []js.Func
	on := func(name string, fn func(js.Value)) {
		f := js.FuncOf(func(_ js.Value, args []js.Value) any {
			fn(args[0])
			return nil
		})
		funcs = append(funcs, f)
		src.Call("addEventListener", name, f)
	}
	on("open", func(js.Value) { go e.opened() })
	on("state", func(ev js.Value) {
		var c struct {
			Origin string              `json:"origin"`
			Keys   []string            `json:"keys"`
			IDs    map[string][]string `json:"ids"`
		}
		if json.Unmarshal([]byte(ev.Get("data").String()), &c) != nil || c.Origin == e.origin {
			return // the page's own change: asking for it would cost a request and change nothing
		}
		go e.state(state.Change{Origin: c.Origin, Keys: c.Keys, IDs: c.IDs})
	})
	on("indicators", func(js.Value) { go e.indicators() })
	on("error", func(js.Value) {
		const closed = 2 // EventSource.CLOSED: the browser won't try again
		if src.Get("readyState").Int() != closed {
			return
		}
		src.Call("close") // it tells nothing more
		go func() {
			// Not in the callback: this is one of them.
			for _, f := range funcs {
				f.Release()
			}
			time.Sleep(eventsRetry)
			e.listen()
		}()
	})
}
