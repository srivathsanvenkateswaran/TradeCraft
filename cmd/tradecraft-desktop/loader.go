package main

import (
	"context"
	"sync"
	"time"
)

// loader runs one chart load at a time. Starting a load cancels the one before it, and a
// result only counts if it belongs to the latest load: each load gets a generation number,
// and results from older generations are dropped. So pressing 50k × 1m and then 1W shows 1W
// even when the 50k load finishes later, and "Loading" stays up until 1W arrives.
type loader[T any] struct {
	timeout time.Duration
	wake    func() // called after a result is ready, typically the window's Invalidate

	mu      sync.Mutex
	gen     uint64
	cancel  context.CancelFunc
	pending string // label of the load in flight, "" when none
	done    *result[T]
}

type result[T any] struct {
	label string
	val   T
	err   error
	took  time.Duration
}

// Start cancels the load in flight, if any, and runs fetch in the background with a context
// that ends when the next load starts or the timeout passes.
func (l *loader[T]) Start(label string, fetch func(context.Context) (T, error)) {
	ctx, cancel := context.WithTimeout(context.Background(), l.timeout)
	l.mu.Lock()
	if l.cancel != nil {
		l.cancel()
	}
	l.gen++
	gen := l.gen
	l.cancel, l.pending, l.done = cancel, label, nil
	l.mu.Unlock()
	go func() {
		t0 := time.Now()
		v, err := fetch(ctx)
		took := time.Since(t0)
		cancel()
		l.mu.Lock()
		current := gen == l.gen
		if current {
			l.done = &result[T]{label, v, err, took}
			l.pending, l.cancel = "", nil
		}
		l.mu.Unlock()
		if current && l.wake != nil {
			l.wake()
		}
	}()
}

// Take returns the latest load's result once, when it has finished.
func (l *loader[T]) Take() (result[T], bool) {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.done == nil {
		return result[T]{}, false
	}
	r := *l.done
	l.done = nil
	return r, true
}

// Pending is the label of the load in flight, or "".
func (l *loader[T]) Pending() string {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.pending
}
