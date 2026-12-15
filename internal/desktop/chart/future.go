package chart

import (
	"math"
	"slices"

	"tradecraft/internal/desktop/chart/scale"
)

// The time axis goes on right of the last bar, with labels, grid lines and the crosshair, as on tradingview.com.
// The bars to come have places and times but no prices. They are for the types that have a bar for each
// interval. Where a bar ends when the price has moved far enough, nobody knows the next one's time.

// hasFuture is whether the bars to come have times.
func (c *Chart) hasFuture() bool {
	return c.data != nil && len(c.disp.times) > 0 && c.tf.Seconds > 0 && c.disp.typ.perRawBar()
}

// axisTimes is the display bars' times and after them those of the bars to come, at least as many as the view
// shows, with their weights in c.marks.
func (c *Chart) axisTimes() []int64 {
	times := c.disp.times
	n := len(times)
	if !c.hasFuture() {
		if len(c.future) > 0 { // the same bars as before, of no interval
			c.future, c.weights = c.future[:0], c.weights[:n]
			c.marks.SetPoints(c.weights, n)
		}
		return times
	}
	// Twice what is on screen, so that a label's place doesn't depend on where the bars to come end.
	if _, hi := c.view.Strict(); hi-(n-1) > len(c.future) || len(c.future) == 0 {
		need := max(64, 2*(hi-(n-1)+int(math.Ceil(fullLabel/c.view.Spacing))))
		c.future = scale.Future(c.future[:0], times, c.every(), need)
		// The bars' times with those to come after them, in the times' own array, grown once for them.
		c.disp.times = slices.Grow(c.disp.times, len(c.future))
		all := append(c.disp.times, c.future...)
		c.weights = resize(c.weights[:n], n+len(c.future))
		scale.FillWeights(all, c.weights, n)
		c.marks.SetPoints(c.weights, n)
	}
	c.disp.times = slices.Grow(c.disp.times, len(c.future)) // a display made again has no room for them
	return append(c.disp.times, c.future...)
}

// every is when the timeframe's bars start, for scale.Future.
func (c *Chart) every() scale.Bars {
	every := scale.Bars{Sec: c.tf.Seconds}
	if c.tf.Unit == "M" {
		every.Months = int(c.tf.N)
	}
	return every
}

// fullLabel is more than two labels of the time axis take, in dp.
const fullLabel = 200

// timeAt is the time of display bar i, which can be one to come.
func (c *Chart) timeAt(i int) int64 {
	if n := len(c.disp.times); i >= n {
		return c.future[i-n]
	}
	return c.disp.times[i]
}
