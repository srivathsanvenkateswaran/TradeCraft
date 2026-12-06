package chart

import "tradecraft/internal/series"

// The sizes web/lib/series.js defaults to. Box, range and Kagi reversal default to the recent
// average true range.
const (
	lineBreakLines = 3
	pfReversal     = 3
)

// baselineBars is how many bars back from the end Baseline takes its base price.
const baselineBars = 150

// display is what the chart shows for one type: the raw bars, or the ones a transform makes
// from them. The view, the scales, the crosshair and the overlays all count display bars.
//
// It can be empty when the raw bars aren't: the transforms return nothing when the prices
// can't be cut into steps of the box size.
type display struct {
	typ   Type
	bars  []series.Candle   // one per display bar; line types read Close
	times []int64           // bar times plus Data.Shift
	yang  []bool            // Kagi: the state of the line that ends at the point
	cols  []series.PFColumn // PointFigure
	box   float64           // Renko brick, range, Kagi reversal or P&F box; 0 otherwise
	base  float64           // Baseline's base price
}

// buildDisplay makes the display of the raw bars. Types that show the raw bars share raw.
func buildDisplay(t Type, raw []series.Candle, shift int64) display {
	d := display{typ: t}
	switch t {
	case HeikinAshi:
		d.bars = series.HeikinAshi(raw)
	case Renko:
		d.bars, d.box = series.Renko(raw, 0)
	case LineBreak:
		d.bars = series.LineBreak(raw, lineBreakLines)
	case RangeBars:
		d.bars, d.box = series.RangeBars(raw, 0)
	case Kagi:
		var pts []series.KagiPoint
		pts, d.box = series.Kagi(raw, 0)
		d.bars = make([]series.Candle, len(pts))
		d.yang = make([]bool, len(pts))
		for i, p := range pts {
			d.bars[i] = series.Candle{Time: p.Time, Open: p.Value, High: p.Value, Low: p.Value, Close: p.Value}
			d.yang[i] = p.Yang
		}
	case PointFigure:
		d.cols, d.box = series.PointFigure(raw, 0, pfReversal)
		d.bars = series.PFCandles(d.cols)
	default:
		d.bars = raw
	}
	d.times = make([]int64, len(d.bars))
	for i, b := range d.bars {
		d.times[i] = b.Time + shift
	}
	d.setBase()
	return d
}

// setRaw updates the display of a type that shows the raw bars, after one of raw's bars changed or
// one was added.
func (d *display) setRaw(raw []series.Candle, shift int64) {
	d.bars = raw
	for i := len(d.times); i < len(raw); i++ {
		d.times = append(d.times, raw[i].Time+shift)
	}
	d.setBase()
}

func (d *display) setBase() {
	if d.typ == Baseline && len(d.bars) > 0 {
		d.base = d.bars[max(0, len(d.bars)-baselineBars)].Close
	}
}

// hasPrices is whether all four prices of bar i are numbers. The types that draw a bar from them leave
// it out otherwise.
func (d *display) hasPrices(i int) bool {
	b := &d.bars[i]
	return finite(b.Open) && finite(b.High) && finite(b.Low) && finite(b.Close)
}

// span is the price range that autoscale takes from bar i. It isn't all numbers for a bar that the type
// doesn't draw.
func (d *display) span(i int) (lo, hi float64) {
	b := d.bars[i]
	switch d.typ {
	case Line, LineMarkers, StepLine, Area, Baseline, Kagi:
		return b.Close, b.Close
	case Columns: // drawn from 0
		return min(0, b.Close), max(0, b.Close)
	case PointFigure: // Lo and Hi are the centres of the end boxes
		return d.cols[i].Lo - d.box/2, d.cols[i].Hi + d.box/2
	}
	if !d.hasPrices(i) {
		return nan, nan
	}
	return b.Low, b.High
}

// lastPriced is the last bar up to i that has a price, or -1.
func (d *display) lastPriced(i int) int {
	for i >= 0 && !finite(d.bars[i].Close) {
		i--
	}
	return i
}

// up is whether bar i has the up colour. Hollow candles compare with the previous close, as
// TradingView does; whether the body is filled is a separate matter of close against open.
// Baseline compares with its base. Bars without a close are passed over.
func (d *display) up(i int) bool {
	switch {
	case d.typ == Kagi:
		return d.yang[i]
	case d.typ == Baseline:
		return d.bars[i].Close >= d.base
	}
	return d.bars[i].Close >= d.from(i)
}

// from is the price that bar i went up or down from, for its colour: the open, or the previous close for
// hollow candles.
func (d *display) from(i int) float64 {
	if d.typ == HollowCandles {
		if p := d.lastPriced(i - 1); p >= 0 {
			return d.bars[p].Close
		}
	}
	return d.bars[i].Open
}

// DisplayBars is the bars that a chart of type t shows for raw, for computing overlays on them.
// For the types that show the raw bars it is raw itself.
func DisplayBars(t Type, raw []series.Candle) []series.Candle {
	return buildDisplay(t, raw, 0).bars
}
