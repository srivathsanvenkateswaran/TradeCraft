//go:build js && wasm

package main

import (
	"encoding/json"
	"sync"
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
	sources    func()             // a "sources" event: a key, or a daily login, changed on the server
	alert      func(data []byte)  // an "alert" event: a fired alert's log entry; nil drops them
	alertLog   func(data []byte)  // an "alert-log" event: the alerts' log was emptied; nil drops them
	paper      func(data []byte)  // a "paper" event: a fill of the paper account; nil drops them
	opened     func()             // the stream is open: at the start, and after every time it broke

	// client is the page's id, which the stream is opened with so that the server can send it the live
	// prices its charts subscribed to. live takes what happens to them, one at a time and in order.
	client string
	live   liveSink
}

// liveSink is the page's client of the hub's live prices (webclient.Client).
type liveSink interface {
	LiveOpened()
	LiveClosed()
	LiveEvent(data []byte)
}

// liveQueue hands the stream's "open", "error" and "live" events to a liveSink in the order they came, on
// a goroutine of its own: a callback of the browser's may not wait, and a goroutine for each event would
// lose their order.
type liveQueue struct {
	mu    sync.Mutex
	items []liveItem
	wake  chan struct{}
}

type liveItem struct {
	kind byte // 'o' open, 'c' closed, 'e' an event
	data []byte
}

func newLiveQueue(sink liveSink) *liveQueue {
	q := &liveQueue{wake: make(chan struct{}, 1)}
	go func() {
		for range q.wake {
			q.mu.Lock()
			items := q.items
			q.items = nil
			q.mu.Unlock()
			for _, it := range items {
				switch it.kind {
				case 'o':
					sink.LiveOpened()
				case 'c':
					sink.LiveClosed()
				default:
					sink.LiveEvent(it.data)
				}
			}
		}
	}()
	return q
}

// put never waits for the sink: the lock is held only to add to or take the list.
func (q *liveQueue) put(kind byte, data []byte) {
	q.mu.Lock()
	q.items = append(q.items, liveItem{kind, data})
	q.mu.Unlock()
	select {
	case q.wake <- struct{}{}:
	default:
	}
}

// listen opens the stream and keeps it open for as long as the page lives. Its callbacks only start
// goroutines: nothing here may wait in a callback of the browser's.
//
// The browser opens a broken stream again by itself, after the 3 s the server asks for, when the server is
// started again or the machine wakes. It gives up for good when the server answers with something that
// isn't a stream; then the page opens a new one.
func (e events) listen() {
	var q *liveQueue
	if e.live != nil {
		q = newLiveQueue(e.live)
	}
	e.listenWith(q)
}

func (e events) listenWith(q *liveQueue) {
	path := "/api/events"
	if e.client != "" {
		path += "?client=" + e.client
	}
	src := js.Global().Get("EventSource").New(path)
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
	on("open", func(js.Value) {
		if q != nil {
			q.put('o', nil)
		}
		go e.opened()
	})
	on("live", func(ev js.Value) {
		if q != nil {
			q.put('e', []byte(ev.Get("data").String()))
		}
	})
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
	on("sources", func(js.Value) {
		if e.sources != nil {
			go e.sources()
		}
	})
	on("alert", func(ev js.Value) {
		if e.alert != nil {
			go e.alert([]byte(ev.Get("data").String()))
		}
	})
	on("alert-log", func(ev js.Value) {
		if e.alertLog != nil {
			go e.alertLog([]byte(ev.Get("data").String()))
		}
	})
	on("paper", func(ev js.Value) {
		if e.paper != nil {
			go e.paper([]byte(ev.Get("data").String()))
		}
	})
	on("error", func(js.Value) {
		// The stream broke, whether the browser tries again or not: the server has ended the page's
		// subscriptions with it, and the charts say so until the next stream is open.
		if q != nil {
			q.put('c', nil)
		}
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
			e.listenWith(q)
		}()
	})
}
