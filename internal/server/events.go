package server

import (
	"encoding/json"
	"fmt"
	"net/http"
	"runtime"
	"sync"
	"time"

	"tradecraft/internal/hub"
)

const (
	// streamQueue is how many events wait for a client that doesn't read. State changes can come faster
	// than a stream's goroutine gets to run, so it has room for a burst of them.
	streamQueue = 256
	// closeWait is how long a write to a client may still take once the hub is closed.
	closeWait = 250 * time.Millisecond
	// marketWaiting is how many updates of one live stream wait for a client that reads slowly, after the
	// newest price of each bar has taken the place of the one before. More than that are dropped, and the
	// client gets the last bars again when it reads.
	marketWaiting = 4
)

// Events fans server-sent events out to every open browser tab. Each stream has the state's events in the
// order of the Broadcast calls and without a gap. A stream that was opened with a client's id also has
// that client's market data (send), which is dropped when the client falls behind, and never ends the
// stream.
type Events struct {
	mu      sync.Mutex
	clients map[*eventStream]struct{} // a stream that isn't in here any more has its queue closed
	byID    map[string]*eventStream   // the streams that named their client
	gen     uint64                    // counts the streams, for the ids' owners
	// gone is told, without the lock, that the stream of a client's id has ended: what was subscribed for
	// it goes with it.
	gone func(id string, gen uint64)

	closing sync.Once
	closed  chan struct{}
}

// eventStream is one open /api/events. Its market queue is guarded by Events.mu.
type eventStream struct {
	id    string
	gen   uint64
	queue chan []byte // the state's events and alerts, closed when the client is too far behind

	order   []string                // the live streams that have updates waiting, in the order they came
	pending map[string]*marketQueue // by the live stream's key
	more    chan struct{}           // has a token when order isn't empty
}

// marketQueue is what waits of one live stream for one client.
type marketQueue struct {
	ups    []hub.Update
	lost   bool   // updates were dropped
	resync func() // asks the hub for the last bars again
}

// NewEvents makes an empty fan-out.
func NewEvents() *Events {
	return &Events{clients: map[*eventStream]struct{}{}, byID: map[string]*eventStream{}, closed: make(chan struct{})}
}

// Close ends every stream, and any that is opened later at once. http.Server.Shutdown waits for open
// requests, and a stream is one that doesn't end by itself.
func (h *Events) Close() { h.closing.Do(func() { close(h.closed) }) }

// Broadcast sends one event to every client, and doesn't wait for any. The stream of a client that is too
// far behind to get the event ends after those that are in line for it. A browser then opens a new one by
// itself, and the page can ask for what it may have missed.
func (h *Events) Broadcast(typ string, payload any) {
	data, err := json.Marshal(payload)
	if err != nil {
		return
	}
	msg := []byte(fmt.Sprintf("event: %s\ndata: %s\n\n", typ, data))
	h.mu.Lock()
	defer h.mu.Unlock()
	for c := range h.clients {
		select {
		case c.queue <- msg:
		default:
			delete(h.clients, c)
			close(c.queue)
		}
	}
}

// current is the stream that client's id has open now, 0 for none.
func (h *Events) current(client string) uint64 {
	h.mu.Lock()
	defer h.mu.Unlock()
	if c := h.byID[client]; c != nil {
		return c.gen
	}
	return 0
}

// send puts one update of a live stream in line for the client whose stream is gen, and never waits. key
// names the live stream. What waits of it is kept as the hub keeps it: the newest price of each bar. A client
// that reads so slowly that more than marketWaiting wait loses them, and resync is called when it reads
// again, so that it gets the last bars with their gap said.
func (h *Events) send(client string, gen uint64, key string, u hub.Update, resync func()) {
	h.mu.Lock()
	defer h.mu.Unlock()
	c := h.byID[client]
	if c == nil || c.gen != gen {
		return
	}
	q := c.pending[key]
	if q == nil {
		q = &marketQueue{resync: resync}
		c.pending[key] = q
		c.order = append(c.order, key)
	}
	if q.ups = hub.Coalesce(q.ups, u); len(q.ups) > marketWaiting {
		q.lost = true
	}
	if q.lost {
		// Only the state waits from here on: the bars come again, in order, once the client reads.
		q.ups = []hub.Update{{Sub: u.Sub, State: u.State}}
	}
	select {
	case c.more <- struct{}{}:
	default:
	}
}

// take is the updates of the live stream that has waited longest for c, nil when none waits.
func (h *Events) take(c *eventStream) *marketQueue {
	h.mu.Lock()
	defer h.mu.Unlock()
	if len(c.order) == 0 {
		return nil
	}
	key := c.order[0]
	c.order = c.order[1:]
	q := c.pending[key]
	delete(c.pending, key)
	if len(c.order) > 0 {
		select {
		case c.more <- struct{}{}:
		default:
		}
	}
	return q
}

// ServeHTTP holds one /api/events stream open. With ?client=<id>, the id the page sends as x-tc-client
// elsewhere (an EventSource sends no headers of its own), the stream also carries the live streams that
// client subscribes to (POST /api/live/subscribe). A second stream with the same id ends the first.
func (h *Events) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	fl, ok := w.(http.Flusher)
	if !ok {
		http.Error(w, "streaming unsupported", 500)
		return
	}
	id := r.URL.Query().Get("client")
	if !clientIDRe.MatchString(id) {
		id = ""
	}
	// Join before the headers go out: a client that has them may act at once, and an event sent after
	// that must reach it.
	c := &eventStream{id: id, queue: make(chan []byte, streamQueue), pending: map[string]*marketQueue{}, more: make(chan struct{}, 1)}
	h.mu.Lock()
	h.gen++
	c.gen = h.gen
	var old *eventStream
	if id != "" {
		if old = h.byID[id]; old != nil {
			if _, open := h.clients[old]; open {
				delete(h.clients, old)
				close(old.queue)
			}
		}
		h.byID[id] = c
	}
	h.clients[c] = struct{}{}
	gone := h.gone
	h.mu.Unlock()
	if old != nil && gone != nil {
		gone(id, old.gen) // before this stream's client can subscribe
	}
	defer func() {
		h.mu.Lock()
		delete(h.clients, c)
		mine := id != "" && h.byID[id] == c
		if mine {
			delete(h.byID, id)
		}
		h.mu.Unlock()
		if mine && gone != nil {
			gone(id, c.gen)
		}
	}()

	// A write to a client that has stopped reading doesn't return by itself, so it wouldn't see closed.
	done := make(chan struct{})
	defer close(done)
	go func() {
		select {
		case <-h.closed:
			http.NewResponseController(w).SetWriteDeadline(time.Now().Add(closeWait))
		case <-done:
		}
	}()

	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-cache")
	w.Header().Set("Connection", "keep-alive")
	// A reverse proxy that buffers would hold the events back: nginx reads this.
	w.Header().Set("X-Accel-Buffering", "no")
	w.WriteHeader(200)
	w.Write([]byte("retry: 3000\n\n"))
	fl.Flush()

	tick := time.NewTicker(25 * time.Second)
	defer tick.Stop()
	for {
		// The state's events first: they are few, and the stream ends when they don't fit.
		select {
		case msg, ok := <-c.queue:
			if !ok {
				return
			}
			if _, err := w.Write(msg); err != nil {
				return
			}
			fl.Flush()
			continue
		default:
		}
		select {
		case <-r.Context().Done():
			return
		case <-h.closed:
			return
		case msg, ok := <-c.queue:
			if !ok {
				return
			}
			if _, err := w.Write(msg); err != nil {
				return
			}
			fl.Flush()
		case <-c.more:
			q := h.take(c)
			if q == nil {
				continue
			}
			for _, u := range q.ups {
				if _, err := w.Write(liveEvent(u)); err != nil {
					return
				}
			}
			fl.Flush()
			if q.lost && q.resync != nil {
				q.resync()
			}
		case <-tick.C:
			if _, err := w.Write([]byte(": keep-alive\n\n")); err != nil {
				return
			}
			fl.Flush()
		}
	}
}

func platform() string {
	if runtime.GOOS == "windows" {
		return "win32"
	}
	return runtime.GOOS
}
