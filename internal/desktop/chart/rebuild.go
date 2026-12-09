package chart

import (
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
	// bars is the copy of the raw bars the last rebuild was made from. The next one copies into it again:
	// a new 2.4 MB slice for each rebuild of 50,000 bars costs the UI thread more in allocation than in
	// copying. The display doesn't keep it, and only one rebuild runs at a time.
	bars []series.Candle
	// spare is the display, weights and marks that the last result shown replaced. The next rebuild makes
	// its own in their slices: Heikin Ashi's display of 50,000 bars allocated 4.4 MB per update. Only the
	// UI thread uses it, and the goroutine it hands it to.
	spare *rebuilt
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
	// The goroutine gets its own copy of the bars: the chart goes on writing to its own. No goroutine
	// has r.bars now: the last one ended before running was cleared.
	r.bars = append(r.bars[:0], c.data.Bars...)
	typ, raw, shift, wake, spare := c.disp.typ, r.bars, c.data.Shift, c.Wake, r.spare
	r.spare = nil
	go func() {
		defer r.wg.Done()
		if rebuildStarted != nil {
			rebuildStarted()
		}
		res := makeRebuilt(typ, raw, shift, spare)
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

// makeRebuilt is what rebuild makes on the UI thread: the display of raw as typ, its weights and marks,
// in into's slices when into isn't nil (see rebuilds.spare).
func makeRebuilt(typ Type, raw []series.Candle, shift int64, into *rebuilt) *rebuilt {
	res := into
	if res == nil {
		res = &rebuilt{}
	}
	res.disp = buildDisplayInto(typ, raw, shift, &res.disp)
	res.weights = resize(res.weights, len(res.disp.times))
	scale.FillWeights(res.disp.times, res.weights, 0)
	res.marks.Uneven = !typ.perRawBar()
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
		old := *res
		old.disp, old.weights, old.marks = c.disp, c.weights, c.marks
		c.disp, c.weights, c.marks = res.disp, res.weights, res.marks
		c.future = c.future[:0]
		c.dataVer++
		c.studiesMoved(old.disp.times, old.disp.box)
		c.keepView(old.disp.times)
		// What it replaced is the next rebuild's to make its display in, unless the display shared the raw
		// bars or its type changed meanwhile.
		r.spare = nil
		if old.disp.typ == c.disp.typ && old.disp.typ.rebuilt() {
			r.spare = &old
		}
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
