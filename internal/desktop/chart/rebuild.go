package chart

import (
	"slices"
	"sync"

	"tradecraft/internal/desktop/chart/scale"
	"tradecraft/internal/series"
)

// rebuilds is the display of Heikin Ashi, Renko, line break, range bars, Kagi and point & figure being
// made again on a goroutine after a change to the raw bars (see Chart.Wake). A change marks it wanted;
// Layout starts it, so that every change before a frame goes into one rebuild from the latest bars. At
// most one runs at a time: a change while it runs waits for the Layout that shows its result. A result is
// shown only if no SetSeries, SetType, ReplaceSeries or Close came after it started.
type rebuilds struct {
	mu      sync.Mutex
	gen     uint64   // goes up with each SetSeries, SetType, ReplaceSeries and Close; an older result is dropped
	running bool     // a goroutine is making a display, of this generation or an older one
	wanted  bool     // the raw bars changed since the last rebuild started
	done    *rebuilt // a result for Layout to show
	closed  bool
	wg      sync.WaitGroup
}

// rebuildStarted, when set, is called by each rebuild's goroutine first. Tests use it to count and hold them.
var rebuildStarted func()

// rebuilt is a display made on a goroutine, with the time weights and marks that go with it.
type rebuilt struct {
	disp    display
	weights []scale.Weight
	marks   scale.TickMarks
}

// rebuildsAway is whether a change to the raw bars is rebuilt on a goroutine: a type that makes its
// display from all raw bars, with a Wake to call.
func (c *Chart) rebuildsAway() bool { return c.Wake != nil && c.disp.typ.rebuilt() }

// markRebuild asks the next Layout for a rebuild from the raw bars as they are then.
func (c *Chart) markRebuild() {
	r := &c.rebuilds
	r.mu.Lock()
	r.wanted = !r.closed
	r.mu.Unlock()
}

// startRebuild starts a rebuild from the raw bars as they are now. The caller has set running and added
// to wg for it; gen is its generation.
func (c *Chart) startRebuild(gen uint64) {
	r := &c.rebuilds
	// The goroutine gets its own copy of the bars: the chart goes on writing to its own.
	typ, raw, shift, wake := c.disp.typ, slices.Clone(c.data.Bars), c.data.Shift, c.Wake
	go func() {
		defer r.wg.Done()
		if rebuildStarted != nil {
			rebuildStarted()
		}
		res := makeRebuilt(typ, raw, shift)
		r.mu.Lock()
		r.running = false
		if r.closed {
			r.mu.Unlock()
			return
		}
		if gen == r.gen {
			r.done = res
		}
		// A change that came meanwhile needs a frame to start from too, even when this result is dropped.
		call := r.done != nil || r.wanted
		r.mu.Unlock()
		if call {
			wake()
		}
	}()
}

// makeRebuilt is what rebuild makes on the UI thread: the display of raw as typ, its weights and marks.
func makeRebuilt(typ Type, raw []series.Candle, shift int64) *rebuilt {
	res := &rebuilt{disp: buildDisplay(typ, raw, shift)}
	res.weights = make([]scale.Weight, len(res.disp.times))
	scale.FillWeights(res.disp.times, res.weights, 0)
	res.marks.SetPoints(res.weights, 0)
	return res
}

// takeRebuild shows a rebuild that has ended, and starts the one that is wanted. Layout calls it first.
func (c *Chart) takeRebuild() {
	r := &c.rebuilds
	r.mu.Lock()
	res := r.done
	r.done = nil
	start := r.wanted && !r.running && !r.closed && c.data != nil
	if start {
		r.wanted, r.running = false, true
		r.wg.Add(1)
	}
	gen := r.gen
	r.mu.Unlock()
	if res != nil { // dropRebuilds and Close clear done, so it is of the current generation
		old := c.disp.times
		c.disp, c.weights, c.marks = res.disp, res.weights, res.marks
		c.dataVer++
		c.keepView(old)
	}
	if start {
		c.startRebuild(gen)
	}
}

// dropRebuilds makes what is under way or waiting stale: SetSeries and SetType build the display anew
// from the current bars, and ReplaceSeries wants one from its own. A rebuild still running finishes on
// its own and is dropped.
func (c *Chart) dropRebuilds() {
	r := &c.rebuilds
	r.mu.Lock()
	r.gen++
	r.done, r.wanted = nil, false
	r.mu.Unlock()
}

// Close drops a rebuild under way and waits for its goroutine, so that Wake isn't called and nothing of
// the chart is written once it has returned. Later updates are applied but no longer rebuild the five
// types' display. Calling it again does nothing.
func (c *Chart) Close() {
	r := &c.rebuilds
	r.mu.Lock()
	r.closed = true
	r.gen++
	r.done, r.wanted = nil, false
	r.mu.Unlock()
	r.wg.Wait()
}
