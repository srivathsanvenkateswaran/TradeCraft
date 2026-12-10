package chart

import (
	"math"

	"tradecraft/internal/desktop/chart/scale"
	"tradecraft/internal/desktop/drawings"
	"tradecraft/internal/series"
)

// The price pane as drawings see it (drawings.Space): a drawing's times go to the display bars' places on the
// time scale, its prices to the price scale in whatever mode it is, in dp from the plot's top left corner.

// futureKey is what drawLayer.future was made from: the bars to come depend on the bars' times alone, so a
// live bar's new price keeps them.
type futureKey struct {
	n           int   // how many display bars
	first, last int64 // their first and last times, with Data.Shift
	shift       int64
	every       scale.Bars
}

// maxFuture is how many bars to come the space makes at most to reach a drawing's point: on a stock's 1m
// chart, about 336 trading days. A point further right keeps that many, which put every nearer point on the
// bar of its time in the market's hours, and is itself placed past their end by the timeframe from the last
// bar (drawings.Axis), at a place that doesn't change with the view, since the count is fixed.
const maxFuture = 1 << 17

// chartSpace is a frame's price pane as a drawings.Space. Each space is a copy of what it was made from, and
// a later frame doesn't change it: its view and price scale are copied; its bars and times are slices that
// the chart only appends to past their length (a live bar's new price aside, which changes the last bar in
// place), or replaces with new ones.
type chartSpace struct {
	axis      drawings.Axis
	bars      []series.Candle
	view      scale.View
	ps        scale.PriceScale
	w, h      float64
	lo, hi    int
	minMove   float64
	decimals  int
	closeOnly bool
}

// space is f's price pane as drawings see it, a new one each call. It is false while there is nothing to
// point at, no bars or no view for them, and when f has no price scale.
func (c *Chart) space(f *frame) (drawings.Space, bool) {
	if !c.ready() || f.ps.H <= 0 || f.plotW <= 0 {
		return nil, false
	}
	return &chartSpace{
		axis:      c.spaceAxis(),
		bars:      c.disp.bars,
		view:      f.view,
		ps:        f.ps,
		w:         f.plotW,
		h:         f.plotH,
		lo:        f.lo,
		hi:        f.hi,
		minMove:   f.minMove,
		decimals:  f.decimals,
		closeOnly: c.disp.typ.closeOnly(),
	}, true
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
		// The times that are as they were stay, and new bars' are appended past them. A time that changed, or
		// one fewer, makes a new slice: a space handed out keeps the one it has.
		src := c.disp.times
		k := 0
		for k < min(len(d.times), len(src)) && d.times[k] == src[k]-shift {
			k++
		}
		if k < len(d.times) {
			d.times, k = make([]int64, 0, len(src)), 0
		}
		for _, t := range src[k:] {
			d.times = append(d.times, t-shift)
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
// view, and more if a drawing's point is further right, up to maxFuture; none for a type without them. They
// are made again only when the bars' times change, and are kept while the point comes back, so that a drag
// doesn't make them again at each step. Each new list is a new slice: a list handed out stays as it was.
func (c *Chart) spaceFuture(shift int64) []int64 {
	d := &c.draw
	if !c.hasFuture() {
		d.future, d.futureKey = nil, futureKey{}
		return nil
	}
	times := c.disp.times
	n := len(times)
	if k := (futureKey{n, times[0], times[n-1], shift, c.every()}); k != d.futureKey {
		d.futureKey, d.future = k, nil
	}
	if len(d.future) < len(c.future) {
		d.future = make([]int64, len(c.future))
		for i, t := range c.future {
			d.future[i] = t - shift
		}
	}
	end := func() float64 {
		if len(d.future) == 0 {
			return float64(times[n-1] - shift)
		}
		return float64(d.future[len(d.future)-1])
	}
	for d.reach > end() && len(d.future) < maxFuture {
		need := min(maxFuture, max(2*len(d.future), 64))
		f := scale.Future(make([]int64, 0, need), times, c.every(), need)
		for i := range f {
			f[i] -= shift
		}
		d.future = f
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
func (s *chartSpace) LogScale() bool          { return s.ps.Conv.Mode == scale.Log }

// Bar is display bar i, whatever the type made of the raw bars.
func (s *chartSpace) Bar(i int) (series.Candle, bool) {
	if i < 0 || i >= len(s.bars) {
		return series.Candle{}, false
	}
	return s.bars[i], true
}

// PriceText is v as the price axis writes a price in its regular mode, in whatever mode it is.
func (s *chartSpace) PriceText(v float64) string {
	return scale.Conv{Fixed: true, Decimals: s.decimals}.PriceLabel(v)
}

// VolumeText is v as the legend writes a volume.
func (s *chartSpace) VolumeText(v float64) string { return studyLabel(true, 0, s.decimals, v) }
