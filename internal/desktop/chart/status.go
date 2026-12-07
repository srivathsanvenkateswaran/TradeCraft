package chart

// Status is why the chart has nothing to draw, or Ready when it has something. The app says why in
// the chart's place, as TradingView does with a message over an empty chart.
type Status uint8

const (
	Ready         Status = iota
	NoData               // SetSeries hasn't been called, or was called with nil
	NoBars               // the series has no bars
	NothingToShow        // there are bars, but the chart type makes none of them (a box or range too small for the data, 1a Rulings H and I)
	NoPrices             // no bar in view has a price
	TooSmall             // the plot is under 10 device px
)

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
