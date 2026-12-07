package main

import (
	"sync/atomic"
	"time"
)

// raiser is server.Config.Raise for a window. Raise is called on the server's goroutine when a second launch
// on the same data folder asks for the window: it leaves the request for the window loop and wakes it. The
// loop brings the window forward when Pending says so.
type raiser struct {
	pending atomic.Bool
	wake    func()        // the window's Invalidate
	every   time.Duration // how often an unread request wakes the window again; rewake when 0
}

// Raise asks the window loop to bring the window forward. It is true: the loop does it at its next event. Until
// the loop has read the request it wakes the window again every rewake, 20 times at most (see runWindow).
func (r *raiser) Raise() bool {
	r.pending.Store(true)
	r.wake()
	every := r.every
	if every == 0 {
		every = rewake
	}
	go func() {
		for range 20 {
			time.Sleep(every)
			if !r.pending.Load() {
				return
			}
			r.wake()
		}
	}()
	return true
}

// Pending is true once for each Raise, or for several that came between two looks.
func (r *raiser) Pending() bool { return r.pending.Swap(false) }
