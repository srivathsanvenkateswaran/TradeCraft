package chart

import "strconv"

// Status is why the chart has nothing to draw, or Ready when it has something. The app says why in
// the chart's place, as TradingView does with a message over an empty chart.
type Status uint8

const (
	Ready  Status = iota
	NoData        // SetSeries hasn't been called, or was called with nil
	NoBars        // the series has no bars
	// NothingToShow is a series with bars from which the chart type makes none: a single bar on Renko,
	// Kagi or point & figure; closes that never move a whole box on Renko or point & figure, as flat
	// ones; prices that are all 0 or aren't numbers on any of the four types that step by a size; or a
	// box or range too small for the data (1a Rulings H and I).
	NothingToShow
	NoPrices // no bar in view has a price
	TooSmall // the plot is under 10 device px
)

var statusNames = [...]string{"Ready", "NoData", "NoBars", "NothingToShow", "NoPrices", "TooSmall"}

// String is the constant's name, for messages and tests.
func (s Status) String() string {
	if int(s) < len(statusNames) {
		return statusNames[s]
	}
	return "Status(" + strconv.Itoa(int(s)) + ")"
}

// Status is the chart's status as of the last Layout. Before the first one it is NoData.
func (c *Chart) Status() Status { return c.status }

// dataStatus is what the data leaves the chart to show: NoData, NoBars or NothingToShow, or Ready
// when there are display bars. Layout looks at the data before the size, so that a chart too small to
// draw still says why it has nothing.
func (c *Chart) dataStatus() Status {
	switch {
	case c.data == nil:
		return NoData
	case len(c.data.Bars) == 0:
		return NoBars
	case len(c.disp.bars) == 0:
		return NothingToShow
	}
	return Ready
}
