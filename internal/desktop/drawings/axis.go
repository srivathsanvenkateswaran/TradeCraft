package drawings

import (
	"math"
	"sort"
)

// Axis maps a time to a place among the bars, a float index, and back, as web/js/chart.js logicalOf and
// timeOfLogical do: between two bars by its share of the time from one to the other, and past either end by
// Step a bar. Bar i is index i.
//
// The chart gives the bars to come times of their own (stage 1c, chart/future.go: the market's hours of the
// last week), which its time axis and crosshair print. Future holds them, and right of the last bar the axis
// goes through them as through bars. Without Future it is the browser's mapping. The browser adds the local
// offset to both sides, which cancels: here times are UTC and no time zone enters.
//
// A time past Future's end is mapped by Frame, the timeframe's seconds, a bar from the last bar, so that its
// index doesn't depend on how many bars to come the chart happened to make. Bars to come are never closer
// together than a timeframe, so that index is right of Future's end, and further right than the bars to come
// would put it when the market closes. Step, the last two bars' distance, can span a weekend or a holiday and
// would put it left of bars it comes after. Months, 28 to 31 days against a timeframe's 30, are the
// exception: a time that Frame from the last bar would put left of Future's end is at its end. So Index never
// goes backwards. Without Future, a time past the last bar is mapped by Step, as the browser does.
type Axis struct {
	Times  []int64 // the chart's bars, UTC seconds, ascending
	Future []int64 // the times the chart gives the bars after the last of Times, ascending; may be empty
	Step   float64 // seconds a bar before the first bar, and past the last without Future: the last two bars' distance, or the timeframe's with fewer than two
	Frame  float64 // the timeframe's seconds, a bar past Future's end; Step when it is 0
}

func (a Axis) len() int { return len(a.Times) + len(a.Future) }

// at is the time of bar i, a bar to come for i past Times.
func (a Axis) at(i int) float64 {
	if n := len(a.Times); i >= n {
		return float64(a.Future[i-n])
	}
	return float64(a.Times[i])
}

// step is Step when it is a number of seconds, else 0.
func (a Axis) step() float64 { return seconds(a.Step) }

// after is the step a bar past the last bar: Frame with Future, when it is a number of seconds, else step.
func (a Axis) after() float64 {
	if s := seconds(a.Frame); s > 0 && len(a.Future) > 0 {
		return s
	}
	return a.step()
}

// seconds is s when it is a positive number of seconds, else 0.
func seconds(s float64) float64 {
	if s > 0 && !math.IsInf(s, 0) {
		return s
	}
	return 0
}

// Index is the place of time t among the bars. It is false without bars, for a t that isn't a number, and
// past the ends without a Step. Of bars with the same time it gives the last, but at the first bar the first,
// as logicalOf does.
//
// (P) decision 1: a time between two bars sits between them, as in the browser. If TradingView puts a point
// saved on another timeframe on the bar that holds its time (Task M1), this becomes that bar's whole index.
func (a Axis) Index(t float64) (float64, bool) {
	n := a.len()
	if len(a.Times) == 0 || math.IsNaN(t) || math.IsInf(t, 0) {
		return 0, false
	}
	first, last := a.at(0), a.at(n-1)
	if t <= first || t >= last {
		s := a.step()
		if t > last {
			s = a.after()
		}
		switch {
		case t == first:
			return 0, true
		case t == last:
			return float64(n - 1), true
		case s == 0:
			return 0, false
		case t < first:
			return (t - first) / s, true
		}
		// Past the last bar, or past the bars to come: a step a bar from the last bar, and not left of the
		// bars to come.
		bar := len(a.Times) - 1
		return math.Max(float64(n-1), float64(bar)+(t-float64(a.Times[bar]))/s), true
	}
	// The last bar at or before t; t is before the last bar, so there is one after it, later than t.
	i := sort.Search(n, func(k int) bool { return a.at(k) > t }) - 1
	lo, hi := a.at(i), a.at(i+1)
	return float64(i) + (t-lo)/(hi-lo), true
}

// Time is the time at index i, Index's inverse. Past the bars to come, Index leaves out the indices from
// their end to where Frame from the last bar reaches their last time; Time of one of those is that last time.
func (a Axis) Time(i float64) (float64, bool) {
	n := a.len()
	if len(a.Times) == 0 || math.IsNaN(i) || math.IsInf(i, 0) {
		return 0, false
	}
	last := float64(n - 1)
	switch {
	case i <= 0 || i >= last:
		s := a.step()
		if i > last {
			s = a.after()
		}
		switch {
		case i == 0:
			return a.at(0), true
		case i == last:
			return a.at(n - 1), true
		case s == 0:
			return 0, false
		case i < 0:
			return a.at(0) + i*s, true
		}
		bar := len(a.Times) - 1
		return math.Max(a.at(n-1), float64(a.Times[bar])+(i-float64(bar))*s), true
	}
	k := int(math.Floor(i))
	lo, hi := a.at(k), a.at(k+1)
	return lo + (i-float64(k))*(hi-lo), true
}

// Snap is the time of the whole index nearest to Index(t): a bar's, or a whole step past the ends. Without
// bars it is t.
func (a Axis) Snap(t float64) float64 {
	i, ok := a.Index(t)
	if !ok {
		return t
	}
	at, ok := a.Time(math.Round(i))
	if !ok {
		return t
	}
	return at
}
