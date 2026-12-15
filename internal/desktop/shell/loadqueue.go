package shell

import (
	"slices"
	"sync"
)

// maxLoads is how many chart loads run at once in a window (decision 19, P): sixteen charts asking at once
// would trip a source's rate limit.
const maxLoads = 4

// maxReloads is how many of them may be reloads of charts that have bars. One place is left, so that a chart that
// gets another symbol or interval while a shown tab catches up loads at once, also when a source hangs.
const maxReloads = maxLoads - 1

// loadQueue runs at most maxLoads loads at once for the window, the active slot's first, then in grid order.
// A load counts from when it starts until its goroutine has returned, also when a newer load of its chart
// cancelled it, so that a source never has more than maxLoads requests of the window's.
//
// want, drop, hold and release are called on the window's goroutine; a load's goroutine calls done, or
// doneReload for a reload.
type loadQueue struct {
	mu      sync.Mutex
	running int
	reloads int // how many of the running are reloads: maxReloads at most
	waiting []queuedLoad
	held    bool // a sync is making its loads: they start together when it releases them, the active one first
	wake    func()
}

// queuedLoad is a load waiting its turn: the slot's id and what starts it. A compare's load has the symbol
// it is for in compare, and waits behind every chart's. A reload brings a chart that has bars its newest ones
// (live.go), and waits behind the charts' loads and before the compares'.
type queuedLoad struct {
	slot    uint64
	compare string
	isCmp   bool
	reload  bool
	start   func()
}

// want queues start, a chart load of slot sl, in the place of one it had waiting, and starts what may start.
func (q *loadQueue) want(s *Shell, sl *slot, start func()) {
	q.add(s, queuedLoad{slot: sl.id, start: start})
}

// wantCompare queues start, the load of compare symbol sym of slot sl, in the place of one for the same
// symbol, behind the charts' loads.
func (q *loadQueue) wantCompare(s *Shell, sl *slot, sym string, start func()) {
	q.add(s, queuedLoad{slot: sl.id, compare: sym, isCmp: true, start: start})
}

// wantReload queues start, a reload of slot sl's chart under the bars it shows, behind the charts' loads.
func (q *loadQueue) wantReload(s *Shell, sl *slot, start func()) {
	q.add(s, queuedLoad{slot: sl.id, reload: true, start: start})
}

func (q *loadQueue) add(s *Shell, l queuedLoad) {
	q.mu.Lock()
	q.waiting = slices.DeleteFunc(q.waiting, func(w queuedLoad) bool {
		return w.slot == l.slot && w.isCmp == l.isCmp && w.reload == l.reload && w.compare == l.compare
	})
	q.waiting = append(q.waiting, l)
	held := q.held
	q.mu.Unlock()
	if !held {
		q.pump(s)
	}
}

// drop forgets sl's waiting loads: its chart is gone, or loads something else.
func (q *loadQueue) drop(sl *slot) {
	q.mu.Lock()
	q.waiting = slices.DeleteFunc(q.waiting, func(w queuedLoad) bool { return w.slot == sl.id })
	q.mu.Unlock()
}

// dropCompare forgets the waiting load of compare symbol sym of sl.
func (q *loadQueue) dropCompare(sl *slot, sym string) {
	q.mu.Lock()
	q.waiting = slices.DeleteFunc(q.waiting, func(w queuedLoad) bool { return w.slot == sl.id && w.isCmp && w.compare == sym })
	q.mu.Unlock()
}

// dropReload forgets the waiting reload of sl: its feed stops, and what starts the next one asks again.
func (q *loadQueue) dropReload(sl *slot) {
	q.mu.Lock()
	q.waiting = slices.DeleteFunc(q.waiting, func(w queuedLoad) bool { return w.slot == sl.id && w.reload })
	q.mu.Unlock()
}

// waitsReload is whether sl has a reload waiting its turn.
func (q *loadQueue) waitsReload(sl *slot) bool {
	q.mu.Lock()
	defer q.mu.Unlock()
	return slices.ContainsFunc(q.waiting, func(w queuedLoad) bool { return w.slot == sl.id && w.reload })
}

// waits is whether sl has a chart load waiting its turn.
func (q *loadQueue) waits(sl *slot) bool {
	q.mu.Lock()
	defer q.mu.Unlock()
	return slices.ContainsFunc(q.waiting, func(w queuedLoad) bool { return w.slot == sl.id && !w.isCmp && !w.reload })
}

// waitsCompare is whether sl has a compare load waiting its turn.
func (q *loadQueue) waitsCompare(sl *slot) bool {
	q.mu.Lock()
	defer q.mu.Unlock()
	return slices.ContainsFunc(q.waiting, func(w queuedLoad) bool { return w.slot == sl.id && w.isCmp })
}

// waitsAny is whether any load waits its turn.
func (q *loadQueue) waitsAny() bool {
	q.mu.Lock()
	defer q.mu.Unlock()
	return len(q.waiting) > 0
}

// inFlight is how many loads are running.
func (q *loadQueue) inFlight() int {
	q.mu.Lock()
	defer q.mu.Unlock()
	return q.running
}

// hold keeps what is wanted from starting until release.
func (q *loadQueue) hold() {
	q.mu.Lock()
	q.held = true
	q.mu.Unlock()
}

// release lets what was wanted since hold start.
func (q *loadQueue) release(s *Shell) {
	q.mu.Lock()
	q.held = false
	q.mu.Unlock()
	q.pump(s)
}

// done is called by a load's goroutine when it returns. A load that is waiting may start then, in the next
// frame, which it asks for.
func (q *loadQueue) done() { q.end(false) }

// doneReload is done for a reload's goroutine.
func (q *loadQueue) doneReload() { q.end(true) }

func (q *loadQueue) end(reload bool) {
	q.mu.Lock()
	q.running--
	if reload {
		q.reloads--
	}
	waiting := len(q.waiting) > 0
	wake := q.wake
	q.mu.Unlock()
	if waiting && wake != nil {
		wake()
	}
}

// pump starts waiting loads while fewer than maxLoads run, and reloads while fewer than maxReloads do: the active slot's first, then in grid order. A
// load whose slot is gone is dropped.
func (q *loadQueue) pump(s *Shell) {
	for {
		q.mu.Lock()
		if q.running >= maxLoads || len(q.waiting) == 0 || q.held {
			q.mu.Unlock()
			return
		}
		// The charts' loads first, then their reloads, then the compares': by the slot's place, the active slot's first.
		best, bestRank := -1, 0
		for i, w := range q.waiting {
			if w.reload && q.reloads >= maxReloads {
				continue
			}
			rank := slices.IndexFunc(s.slots, func(sl *slot) bool { return sl.id == w.slot })
			switch {
			case rank < 0:
				rank = 1 << 30 // gone: dropped below
			case rank == s.active:
				rank = -1
			}
			switch {
			case rank == 1<<30:
			case w.isCmp:
				rank += 1 << 20 // behind every chart's
			case w.reload:
				rank += 1 << 19
			}
			if best < 0 || rank < bestRank {
				best, bestRank = i, rank
			}
		}
		if best < 0 { // only reloads wait, and as many as may run do
			q.mu.Unlock()
			return
		}
		w := q.waiting[best]
		q.waiting = slices.Delete(q.waiting, best, best+1)
		if bestRank == 1<<30 {
			q.mu.Unlock()
			continue
		}
		q.running++
		if w.reload {
			q.reloads++
		}
		q.mu.Unlock()
		w.start()
	}
}
