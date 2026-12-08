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

// GoToTime puts the bar at or after t in the middle of the plot and keeps the bar spacing, as
// tradingview.com's Go to does. t is a time of Data.Bars, in seconds. It reports false, and changes
// nothing, when t is before the first bar or after the last. It applies at the next layout, when the
// plot's width is known, in place of a range that waited for it. The price scale stays as it is.
func (c *Chart) GoToTime(t int64) bool {
	times := c.disp.times
	if c.data == nil || len(times) == 0 {
		return false
	}
	if at := t + c.data.Shift; at < times[0] || at > times[len(times)-1] {
		return false
	}
	c.ranged = timeRange{on: true, from: t, middle: true}
	return true
}

// FitTimeRange is ShowTimeRange without the space after the range's last bar: the bars from the first
// at or after from to the last at or before to fill the plot, as the range of tradingview.com's Go to
// does.
func (c *Chart) FitTimeRange(from, to int64) {
	c.ranged = timeRange{on: true, from: from, to: to, tight: true}
}

// VisibleTimes is the times of the first and the last bar in view as of the last layout, in the time of
// Data.Bars, and false while no bar is in view.
func (c *Chart) VisibleTimes() (from, to int64, ok bool) {
	if !c.ready() || c.data == nil {
		return 0, 0, false
	}
	lo, hi := c.view.Visible()
	if lo > hi {
		return 0, 0, false
	}
	return c.disp.times[lo] - c.data.Shift, c.disp.times[hi] - c.data.Shift, true
}
