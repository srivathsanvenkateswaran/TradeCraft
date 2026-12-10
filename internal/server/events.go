package server

import (
	"encoding/json"
	"fmt"
	"net/http"
	"runtime"
	"sync"
	"time"
)

const (
	// streamQueue is how many events wait for a client that doesn't read. State changes can come faster
	// than a stream's goroutine gets to run, so it has room for a burst of them.
	streamQueue = 256
	// closeWait is how long a write to a client may still take once the hub is closed.
	closeWait = 250 * time.Millisecond
)

// Hub fans server-sent events out to every open browser tab. Each stream has the events in the order of
// the Broadcast calls and without a gap.
type Hub struct {
	mu      sync.Mutex
	clients map[chan []byte]struct{} // a channel that isn't in here any more is closed

	closing sync.Once
	closed  chan struct{}
}

// NewHub makes an empty hub.
func NewHub() *Hub { return &Hub{clients: map[chan []byte]struct{}{}, closed: make(chan struct{})} }

// Close ends every stream, and any that is opened later at once. http.Server.Shutdown waits for open
// requests, and a stream is one that doesn't end by itself.
func (h *Hub) Close() { h.closing.Do(func() { close(h.closed) }) }

// Broadcast sends one event to every client, and doesn't wait for any. The stream of a client that is too
// far behind to get the event ends after those that are in line for it. A browser then opens a new one by
// itself, and the page can ask for what it may have missed.
func (h *Hub) Broadcast(typ string, payload any) {
	data, err := json.Marshal(payload)
	if err != nil {
		return
	}
	msg := []byte(fmt.Sprintf("event: %s\ndata: %s\n\n", typ, data))
	h.mu.Lock()
	defer h.mu.Unlock()
	for c := range h.clients {
		select {
		case c <- msg:
		default:
			delete(h.clients, c)
			close(c)
		}
	}
}

// ServeHTTP holds one /api/events stream open.
func (h *Hub) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	fl, ok := w.(http.Flusher)
	if !ok {
		http.Error(w, "streaming unsupported", 500)
		return
	}
	// Join before the headers go out: a client that has them may act at once, and an event sent after
	// that must reach it.
	c := make(chan []byte, streamQueue)
	h.mu.Lock()
	h.clients[c] = struct{}{}
	h.mu.Unlock()
	defer func() {
		h.mu.Lock()
		delete(h.clients, c)
		h.mu.Unlock()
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
	w.WriteHeader(200)
	w.Write([]byte("retry: 3000\n\n"))
	fl.Flush()

	tick := time.NewTicker(25 * time.Second)
	defer tick.Stop()
	for {
		select {
		case <-r.Context().Done():
			return
		case <-h.closed:
			return
		case msg, ok := <-c:
			if !ok {
				return
			}
			if _, err := w.Write(msg); err != nil {
				return
			}
			fl.Flush()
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
