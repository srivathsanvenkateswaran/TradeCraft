// Package loader runs one background load at a time for a window: the newest load wins.
package loader

import (
	"context"
	"sync"
	"time"
)

// Loader runs one load at a time. Starting a load cancels the one before it, and a result only counts if
// it belongs to the latest load: each load gets a generation number, and results from older generations
// are dropped. So asking for 50k × 1m and then 1W shows 1W even when the 50k load finishes later, and
// Pending stays set until 1W arrives. Its zero value is ready; set the fields before the first Start.
type Loader[T any] struct {
	Timeout time.Duration // how long a load may take; 0 is no limit
	Wake    func()        // called after a result is ready, typically the window's Invalidate

	mu      sync.Mutex
	gen     uint64
	cancel  context.CancelFunc
	pending string // label of the load in flight, "" when none
	done    *Result[T]
}

// Result is how a load ended.
type Result[T any] struct {
	Label string
	Val   T
	Err   error
	Took  time.Duration
}

// Start cancels the load in flight, if any, and runs fetch on a goroutine with a context that ends when
// the next load starts, Stop is called or the timeout passes.
func (l *Loader[T]) Start(label string, fetch func(context.Context) (T, error)) {
	var ctx context.Context
	var cancel context.CancelFunc
	if l.Timeout > 0 {
		ctx, cancel = context.WithTimeout(context.Background(), l.Timeout)
	} else {
		ctx, cancel = context.WithCancel(context.Background())
	}
	l.mu.Lock()
	gen := l.next(cancel, label)
	wake := l.Wake
	l.mu.Unlock()
	go func() {
		t0 := time.Now()
		v, err := fetch(ctx)
		took := time.Since(t0)
		cancel()
		l.mu.Lock()
		current := gen == l.gen
		if current {
			l.done = &Result[T]{label, v, err, took}
			l.pending, l.cancel = "", nil
		}
		l.mu.Unlock()
		if current && wake != nil {
			wake()
		}
	}()
}

// next cancels the load in flight and starts a new generation. The caller holds mu.
func (l *Loader[T]) next(cancel context.CancelFunc, label string) uint64 {
	if l.cancel != nil {
		l.cancel()
	}
	l.gen++
	l.cancel, l.pending, l.done = cancel, label, nil
	return l.gen
}

// Stop cancels the load in flight and drops its result and any that wasn't taken.
func (l *Loader[T]) Stop() {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.next(nil, "")
}

// Take returns the latest load's result once, when it has finished.
func (l *Loader[T]) Take() (Result[T], bool) {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.done == nil {
		return Result[T]{}, false
	}
	r := *l.done
	l.done = nil
	return r, true
}

// Pending is the label of the load in flight, or "".
func (l *Loader[T]) Pending() string {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.pending
}

// Busy is whether a load is in flight or has a result that Take hasn't returned yet.
func (l *Loader[T]) Busy() bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.pending != "" || l.done != nil
}
