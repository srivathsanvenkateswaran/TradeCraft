package main

import "sync/atomic"

// raiser is server.Config.Raise for a window. Raise is called on the server's goroutine when a second launch
// on the same data folder asks for the window: it leaves the request for the window loop and wakes it. The
// loop brings the window forward when Pending says so.
type raiser struct {
	pending atomic.Bool
	wake    func() // the window's Invalidate
}

// Raise asks the window loop to bring the window forward. It is true: the loop does it at its next event.
func (r *raiser) Raise() bool {
	r.pending.Store(true)
	r.wake()
	return true
}

// Pending is true once for each Raise, or for several that came between two looks.
func (r *raiser) Pending() bool { return r.pending.Swap(false) }
