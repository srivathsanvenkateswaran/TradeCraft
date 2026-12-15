package hub

import (
	"slices"
	"sync"
	"testing"
	"time"
)

// got collects a subscriber's updates.
type got struct {
	mu sync.Mutex
	us []Update
}

func (g *got) add(u Update) {
	g.mu.Lock()
	defer g.mu.Unlock()
	g.us = append(g.us, u)
}

func (g *got) all() []Update {
	g.mu.Lock()
	defer g.mu.Unlock()
	return slices.Clone(g.us)
}

// states is the states in the order they changed.
func (g *got) states() []string {
	var out []string
	for _, u := range g.all() {
		if s := u.State.String(); len(out) == 0 || out[len(out)-1] != s {
			out = append(out, s)
		}
	}
	return out
}

// closes is the closes of the stream's bars it got, polls left out.
func (g *got) closes() []float64 {
	var out []float64
	for _, u := range g.all() {
		if !u.Poll {
			for _, b := range u.Bars {
				out = append(out, b.Close)
			}
		}
	}
	return out
}

// shut closes the hub and waits for its goroutines, which a test's bubble must not leave behind.
func shut(t *testing.T, h *Hub) {
	t.Helper()
	h.Close()
	select {
	case <-h.Done():
	case <-time.After(time.Minute):
		t.Fatalf("the hub's goroutines didn't end: %d are left", h.Tasks())
	}
}
