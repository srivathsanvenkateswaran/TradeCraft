package chart

// RangePending is whether a range that ShowTimeRange was given still waits for a layout that can show
// it: one with a plot, which a chart that is too small has none of.
func (c *Chart) RangePending() bool { return c.ranged.on }

// SetShift shows the bars' times shift seconds later than they are (Data.Shift): the local time zone's
// offset, or 0 for UTC. Only the times change: the view stays on the bars it shows, and the price scale,
// the type and the data stay as they are. It does nothing without data or when the shift is the same.
//
// The display is made again from the raw bars at once, also for the types that Wake rebuilds on a
// goroutine after live bars: a change of the zone is rare, and its frame shows the new times.
func (c *Chart) SetShift(shift int64) {
	if c.data == nil || c.data.Shift == shift {
		return
	}
	by := shift - c.data.Shift
	c.data.Shift = shift
	c.dropRebuilds()
	c.dataVer++
	c.disp = buildDisplay(c.disp.typ, c.data.Bars, shift)
	c.setWeights(0)
	c.view.N = len(c.disp.bars)
	if c.hold.on {
		c.hold.time += by
	}
}
