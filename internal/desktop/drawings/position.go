package drawings

import (
	"math"
	"strconv"
	"strings"
)

// A Long or Short position is saved as two points and a target: the first point is the entry's price on the
// box's left edge, the second the stop's price on its right edge, and `target` the target's price (schema
// v2). The browser draws the stop as far from the entry as the second point is, on its side, and a target it
// doesn't find as `rr` times that risk from the entry, or twice it (web/js/drawings.js positionLevels).

// Levels is a position's prices and edges.
type Levels struct {
	Dir                 float64 // 1 long, -1 short
	Entry, Stop, Target float64
	Left, Right         float64 // times
	RR                  float64 // |Target − Entry| / |Entry − Stop|, 0 without a risk
}

// LevelsOf is d's levels, as the browser reads them: the stop on its side of the entry whichever side the
// second point is on, with a risk of 1% of the entry when the second point is on it; the target saved, or
// else `rr` times the risk from the entry, or twice it without a saved rr other than 0. The box reaches from
// the earlier of the two points' times to the later. RR is the ratio of the levels, not the saved rr.
func LevelsOf(d *Drawing) Levels {
	lv := Levels{Dir: 1}
	if d.Info != nil && d.Info.ID == "short" {
		lv.Dir = -1
	}
	if len(d.Points) < 2 {
		return lv
	}
	a, b := d.Points[0], d.Points[1]
	risk := math.Abs(a.Price - b.Price)
	if risk == 0 {
		risk = math.Abs(a.Price) * 0.01
	}
	lv.Entry, lv.Stop = a.Price, a.Price-lv.Dir*risk
	if t := d.Raw.Target; t != nil && finite(*t) {
		lv.Target = *t
	} else {
		rr := 2.0
		if r := d.Raw.RR; r != nil && finite(*r) && *r != 0 {
			rr = *r
		}
		lv.Target = lv.Entry + lv.Dir*risk*rr
	}
	lv.Left, lv.Right = math.Min(a.Time, b.Time), math.Max(a.Time, b.Time)
	lv.RR = ratioOf(lv)
	return lv
}

// ratioOf is the reward to risk of lv's prices, 0 without a risk, to ten decimals: target and stop the same
// distance from an entry that isn't a round number are a ratio of 1, not 0.9999999999999998.
func ratioOf(lv Levels) float64 {
	risk := math.Abs(lv.Entry - lv.Stop)
	if !(risk > 0) {
		return 0
	}
	r := math.Round(math.Abs(lv.Target-lv.Entry)/risk*1e10) / 1e10
	if !finite(r) {
		return 0
	}
	return r
}

// The default box (measurements 25.6): target and stop each 20% of the price range of the bars in view from
// the entry, and 15% of the pane's width on whole bars.
const (
	defaultRangeShare = 0.2
	defaultWidthShare = 0.15
	minStepsAway      = 10 // (P): the least distance of the default box, in price steps
)

// DefaultPosition is the box one click at `at` gives: the entry at the click's price on its bar, which is
// the left edge; target and stop the same price distance from it, 20% of the range from the lowest low to
// the highest high of the bars wholly in view, rounded to the price step and at least ten steps; and the
// right edge 15% of the pane's width further, rounded to whole bars and at least one. The distance doesn't
// depend on how the price scale is stretched (25.6).
func DefaultPosition(sp Space, at Point, dir float64) Levels {
	step := priceStep(sp)
	lo, hi := math.Inf(1), math.Inf(-1)
	first, last := sp.Visible()
	for i := first; i <= last; i++ {
		b, ok := sp.Bar(i)
		if !ok {
			continue
		}
		if finite(b.High) {
			hi = math.Max(hi, b.High)
		}
		if finite(b.Low) {
			lo = math.Min(lo, b.Low)
		}
	}
	dist := 0.0
	if hi >= lo {
		dist = roundTo(defaultRangeShare*(hi-lo), step)
	}
	dist = math.Max(dist, minStepsAway*step)

	bars := 1.0
	if s := sp.BarSpacing(); s > 0 {
		bars = math.Max(1, math.Round(defaultWidthShare*sp.Size().X/s))
	}
	right := at.Time
	axis := sp.Axis()
	if i, ok := axis.Index(at.Time); ok {
		if t, ok := axis.Time(math.Round(i) + bars); ok {
			right = t
		}
	}
	lv := Levels{Dir: dir, Entry: at.Price, Stop: at.Price - dir*dist, Target: at.Price + dir*dist, Left: at.Time, Right: right}
	lv.RR = ratioOf(lv)
	return lv
}

// priceStep is the space's price step, or 0.01 when it has none (P).
func priceStep(sp Space) float64 {
	if s := sp.MinMove(); s > 0 && finite(s) {
		return s
	}
	return 0.01
}

// roundTo is v to the nearest multiple of step, as the nearest float to its decimal: 9,312.56, not
// 9,312.560000000001.
func roundTo(v, step float64) float64 {
	if !(step > 0) || !finite(v) {
		return v
	}
	r := math.Round(v/step) * step
	s := strconv.FormatFloat(step, 'f', -1, 64)
	decimals := 0
	if dot := strings.IndexByte(s, '.'); dot >= 0 {
		decimals = len(s) - dot - 1
	}
	if f, err := strconv.ParseFloat(strconv.FormatFloat(r, 'f', decimals, 64), 64); err == nil {
		return f
	}
	return r
}

// writeLevels writes lv to d: the entry on the left edge, the stop on the right edge, the target, and rr as
// the ratio of the three. It is false, leaving d as it was, for a level or an edge that isn't finite.
func writeLevels(d *Drawing, lv Levels) bool {
	for _, v := range []float64{lv.Entry, lv.Stop, lv.Target, lv.Left, lv.Right} {
		if !finite(v) {
			return false
		}
	}
	if !d.SetPoints([]Point{{lv.Left, lv.Entry}, {lv.Right, lv.Stop}}) {
		return false
	}
	d.Raw.Target, d.Raw.RR = new(lv.Target), new(ratioOf(lv))
	return true
}

// SetLevels writes lv to d as writeLevels does, after keeping the stop and the target each at least a price
// step from the entry on its side (measurements 30.4: dragged past the entry, each stopped one tick from
// it) and the right edge at least a bar right of the left edge (P). The direction is d's tool's. rr is the
// ratio of the levels written. It is false, leaving d as it was, for a level or an edge that isn't finite.
func SetLevels(d *Drawing, sp Space, lv Levels) bool {
	lv.Dir = LevelsOf(d).Dir
	step := priceStep(sp)
	if lv.Dir*(lv.Entry-lv.Stop) < step {
		lv.Stop = lv.Entry - lv.Dir*step
	}
	if lv.Dir*(lv.Target-lv.Entry) < step {
		lv.Target = lv.Entry + lv.Dir*step
	}
	lv.Right = atLeastABarRight(sp.Axis(), lv.Left, lv.Right)
	return writeLevels(d, lv)
}

// atLeastABarRight is right, or the time of the bar after left's when right is on left's bar or before it.
func atLeastABarRight(axis Axis, left, right float64) float64 {
	l, okL := axis.Index(left)
	r, okR := axis.Index(right)
	if okL && okR && r < l+1 {
		if t, ok := axis.Time(l + 1); ok {
			return t
		}
	}
	return right
}

// atLeastABarLeft is left, or the time of the bar before right's when left is on right's bar or after it.
func atLeastABarLeft(axis Axis, left, right float64) float64 {
	l, okL := axis.Index(left)
	r, okR := axis.Index(right)
	if okL && okR && l > r-1 {
		if t, ok := axis.Time(r - 1); ok {
			return t
		}
	}
	return left
}
