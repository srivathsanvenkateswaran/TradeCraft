package server

import (
	"encoding/json"
	"fmt"
	"net/http"
	"runtime"
	"sync"
	"time"
)

// Hub fans server-sent events out to every open browser tab.
type Hub struct {
	mu      sync.Mutex
	clients map[chan []byte]struct{}

	closing sync.Once
	closed  chan struct{}
}

// NewHub makes an empty hub.
func NewHub() *Hub { return &Hub{clients: map[chan []byte]struct{}{}, closed: make(chan struct{})} }

// Close ends every stream, and any that is opened later at once. http.Server.Shutdown waits for open
// requests, and a stream is one that doesn't end by itself.
func (h *Hub) Close() { h.closing.Do(func() { close(h.closed) }) }

// Broadcast sends one event to every client. Slow clients drop the event rather than block.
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
	c := make(chan []byte, 32)
	h.mu.Lock()
	h.clients[c] = struct{}{}
	h.mu.Unlock()
	defer func() {
		h.mu.Lock()
		delete(h.clients, c)
		h.mu.Unlock()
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
		case msg := <-c:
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
