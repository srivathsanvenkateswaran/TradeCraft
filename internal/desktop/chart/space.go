package chart

import (
	"math"

	"tradecraft/internal/desktop/chart/scale"
	"tradecraft/internal/desktop/drawings"
	"tradecraft/internal/series"
)

// The price pane as drawings see it (drawings.Space): a drawing's times go to the display bars' places on the
// time scale, its prices to the price scale in whatever mode it is, in dp from the plot's top left corner.

// drawLayer is the drawings on the chart: the space they are drawn in, and the times it maps them by.
type drawLayer struct {
	sp chartSpace

	times    []int64 // the display bars' times, UTC, without Data.Shift
	timesVer uint64  // the dataVer they are of
	timesOK  bool

	future    []int64 // the times of the bars to come, UTC, reaching the view and reach; nil for none
	futureKey futureKey

	// reach is the latest time of a drawing's point, which the bars to come reach; 0 without one.
	reach float64
}

// futureKey is what drawLayer.future was made from.
type futureKey struct {
	ver   uint64  // Chart.dataVer
	shown int     // how many bars to come the time axis has (Chart.future)
	reach float64 // drawLayer.reach
	ok    bool
}

// maxFuture is how many bars to come the space makes at most to reach a drawing's point. A point further
// right has the bars to come left out altogether: the space then maps every time right of the last bar by the
// last two bars' distance, as the browser does, rather than map a time past their end, whose place would
// depend on how many there are (drawings.Axis).
const maxFuture = 1 << 17

// chartSpace is a frame's price pane as a drawings.Space. Its values are copies, so that it stays as it was
// when the chart computes the next frame.
type chartSpace struct {
	c         *Chart
	axis      drawings.Axis
	view      scale.View
	ps        scale.PriceScale
	w, h      float64
	lo, hi    int
	minMove   float64
	decimals  int
	closeOnly bool
}

// space is f's price pane as drawings see it. It is false while there is nothing to point at, no bars or no
// view for them, and when f has no price scale.
func (c *Chart) space(f *frame) (drawings.Space, bool) {
	if !c.ready() || f.ps.H <= 0 || f.plotW <= 0 {
		return nil, false
	}
	d := &c.draw
	d.sp = chartSpace{
		c:         c,
		axis:      c.spaceAxis(),
		view:      f.view,
		ps:        f.ps,
		w:         f.plotW,
		h:         f.plotH,
		lo:        f.lo,
		hi:        f.hi,
		minMove:   f.minMove,
		decimals:  f.decimals,
		closeOnly: c.disp.typ.closeOnly(),
	}
	return &d.sp, true
}

// closeOnly is whether a type draws one price a bar, its close, which the magnet then takes. Kagi draws a
// close too, but its bars aren't the raw bars' times.
func (t Type) closeOnly() bool {
	switch t {
	case Line, LineMarkers, StepLine, Area, Baseline, Columns:
		return true
	}
	return false
}

// spaceAxis is the display bars' times and the bars to come, in UTC, with the browser's step and the
// timeframe's.
func (c *Chart) spaceAxis() drawings.Axis {
	d := &c.draw
	var shift int64
	if c.data != nil {
		shift = c.data.Shift
	}
	if !d.timesOK || d.timesVer != c.dataVer || len(d.times) != len(c.disp.times) {
		d.times = resize(d.times, len(c.disp.times))
		for i, t := range c.disp.times {
			d.times[i] = t - shift
		}
		d.timesVer, d.timesOK = c.dataVer, true
	}
	frame := float64(c.tf.Seconds)
	step := frame
	if n := len(d.times); n > 1 {
		step = float64(d.times[n-1] - d.times[n-2])
	}
	return drawings.Axis{Times: d.times, Future: c.spaceFuture(shift), Step: step, Frame: frame}
}

// spaceFuture is the times of the bars to come in UTC: as many as the time axis has, which reach past the
// view, and more if a drawing's point is further right; none for a type without them, or when the point is
// further than maxFuture bars.
func (c *Chart) spaceFuture(shift int64) []int64 {
	d := &c.draw
	if !c.hasFuture() {
		return nil
	}
	k := futureKey{ver: c.dataVer, shown: len(c.future), reach: d.reach, ok: true}
	if k == d.futureKey {
		return d.future
	}
	d.futureKey = k
	times := c.disp.times
	end := func(future []int64) float64 {
		if len(future) == 0 {
			return float64(times[len(times)-1] - shift)
		}
		return float64(future[len(future)-1] - shift)
	}
	d.future = append(d.future[:0], c.future...)
	if !(d.reach > end(d.future)) {
		return d.unshift(shift)
	}
	// The bars to come are at least a timeframe apart but for months, so this is nearly always enough at once.
	for need := len(c.future); d.reach > end(d.future); {
		need = max(2*need, need+int(math.Ceil((d.reach-end(d.future))/float64(c.tf.Seconds)))+1, 64)
		if need > maxFuture {
			d.future = d.future[:0]
			return nil
		}
		d.future = scale.Future(d.future[:0], times, c.every(), need)
	}
	return d.unshift(shift)
}

// unshift takes shift off the times of drawLayer.future, and is them.
func (d *drawLayer) unshift(shift int64) []int64 {
	for i := range d.future {
		d.future[i] -= shift
	}
	return d.future
}

func (s *chartSpace) X(t float64) float64 {
	i, ok := s.axis.Index(t)
	if !ok {
		return math.NaN()
	}
	return s.view.X(i)
}

// Time is the time at x. FloatIndex is i − 0.5 at bar i's middle (coordinateToFloatIndex).
func (s *chartSpace) Time(x float64) float64 {
	t, ok := s.axis.Time(s.view.FloatIndex(x) + 0.5)
	if !ok {
		return math.NaN()
	}
	return t
}

func (s *chartSpace) Y(price float64) float64 { return s.ps.Y(price) }
func (s *chartSpace) Price(y float64) float64 { return s.ps.Price(y) }
func (s *chartSpace) Size() drawings.Pt       { return drawings.Pt{X: s.w, Y: s.h} }
func (s *chartSpace) BarSpacing() float64     { return s.view.Spacing }
func (s *chartSpace) Axis() drawings.Axis     { return s.axis }
func (s *chartSpace) CloseOnly() bool         { return s.closeOnly }
func (s *chartSpace) Visible() (int, int)     { return s.lo, s.hi }
func (s *chartSpace) MinMove() float64        { return s.minMove }

// Bar is display bar i, whatever the type made of the raw bars.
func (s *chartSpace) Bar(i int) (series.Candle, bool) {
	bars := s.c.disp.bars
	if i < 0 || i >= len(bars) {
		return series.Candle{}, false
	}
	return bars[i], true
}

// PriceText is v as the price axis writes a price in its regular mode, in whatever mode it is.
func (s *chartSpace) PriceText(v float64) string {
	return scale.Conv{Fixed: true, Decimals: s.decimals}.PriceLabel(v)
}

// VolumeText is v as the legend writes a volume.
func (s *chartSpace) VolumeText(v float64) string { return studyLabel(true, 0, s.decimals, v) }
