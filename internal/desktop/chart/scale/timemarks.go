// Ported from TradingView Lightweight Charts, Apache-2.0, src/model/tick-marks.ts,
// src/model/horz-scale-behavior-time/time-scale-point-weight-generator.ts,
// src/model/horz-scale-behavior-time/horz-scale-behavior-time.ts and the marks() method of
// src/model/time-scale.ts, with the steps between labels and the bold ones as measured on tradingview.com
// (measurements file, section 29.2), which differ from the library's.

package scale

import (
	"math"
	"slices"
	"strconv"
	"time"
)

// Weight is how big a calendar boundary a bar starts: TickMarkWeight, with Minute15, Month2 and HalfYear, at
// which tradingview.com has labels that the library doesn't prefer to others. Its seconds charts are for
// subscribers and weren't seen: Second5, Second15 and Second30 are the minutes' steps.
type Weight uint8

// The weights. Month2 is the start of March, May, September or November, HalfYear that of July.
const (
	LessThanSecond Weight = 0
	Second         Weight = 10
	Second5        Weight = 11
	Second15       Weight = 12
	Second30       Weight = 13
	Minute1        Weight = 20
	Minute5        Weight = 21
	Minute15       Weight = 22
	Minute30       Weight = 23
	Hour1          Weight = 30
	Hour3          Weight = 31
	Hour6          Weight = 32
	Hour12         Weight = 33
	Day            Weight = 50
	Month          Weight = 60
	Month2         Weight = 61
	HalfYear       Weight = 62
	Year           Weight = 70
)

var intraday = []struct {
	div int64
	w   Weight
}{{1, Second}, {5, Second5}, {15, Second15}, {30, Second30}, {60, Minute1}, {300, Minute5}, {900, Minute15}, {1800, Minute30}, {3600, Hour1}, {10800, Hour3}, {21600, Hour6}, {43200, Hour12}}

// WeightOf is weightByTime for chart times (seconds, read as UTC).
func WeightOf(cur, prev int64) Weight {
	c, p := time.Unix(cur, 0).UTC(), time.Unix(prev, 0).UTC()
	switch {
	case c.Year() != p.Year():
		return Year
	case c.Month() != p.Month():
		a, b := int(p.Month())-1, int(c.Month())-1
		switch {
		case a/6 != b/6:
			return HalfYear
		case a/2 != b/2:
			return Month2
		}
		return Month
	case c.Day() != p.Day():
		return Day
	}
	for i := len(intraday) - 1; i >= 0; i-- {
		d := intraday[i].div
		if floorDiv(prev, d) != floorDiv(cur, d) {
			return intraday[i].w
		}
	}
	return LessThanSecond
}

func floorDiv(a, b int64) int64 {
	q := a / b
	if a%b != 0 && (a < 0) != (b < 0) {
		q--
	}
	return q
}

// FillWeights is fillWeightsForPoints: the weights of times[start:], given the ones before.
// The first bar has no predecessor, so its weight is guessed from the average bar interval.
func FillWeights(times []int64, w []Weight, start int) {
	for i := max(start, 1); i < len(times); i++ {
		w[i] = WeightOf(times[i], times[i-1])
	}
	if start == 0 && len(times) > 1 {
		total := times[len(times)-1] - times[0]
		avg := int64(math.Ceil(float64(total) / float64(len(times)-1)))
		w[0] = WeightOf(times[0], times[0]-avg)
	}
}

// Mark is one time-axis label candidate: a bar index and its weight.
type Mark struct {
	Index  int
	Weight Weight
}

// TickMarks keeps each weight's bar indices and builds the marks for a bar spacing, cached
// until the spacing class or the bars change (the TickMarks class).
type TickMarks struct {
	// Uneven is for bars that don't come at the interval's times, as Renko's. A step of hours or days isn't a
	// number of such bars, so every boundary that has room has its label, the biggest first, as in the library.
	// SetPoints has to come after a change of it.
	Uneven bool

	byWeight  map[Weight][]int
	weights   []Weight // keys of byWeight, highest first
	cacheKey  marksKey
	cache     []Mark
	haveCache bool
}

// marksKey is the least distances between labels in bars, for most labels, for noon and for those with seconds.
type marksKey struct{ per, noon, second int }

// SetPoints is setTimeScalePoints: bars from firstChanged on are new or changed. The lists of bars
// keep their arrays, so that marks set again for all bars (a display rebuilt on each live update)
// allocate nothing new; a weight left without bars is dropped at the end.
func (t *TickMarks) SetPoints(w []Weight, firstChanged int) {
	if t.byWeight == nil {
		t.byWeight = map[Weight][]int{}
	}
	for k, idx := range t.byWeight {
		cut, _ := slices.BinarySearch(idx, firstChanged)
		t.byWeight[k] = idx[:cut]
	}
	for i := firstChanged; i < len(w); i++ {
		t.byWeight[w[i]] = append(t.byWeight[w[i]], i)
	}
	for k, idx := range t.byWeight {
		if len(idx) == 0 {
			delete(t.byWeight, k)
		}
	}
	t.weights = t.weights[:0]
	for k := range t.byWeight {
		t.weights = append(t.weights, k)
	}
	slices.SortFunc(t.weights, func(a, b Weight) int { return int(b) - int(a) })
	t.haveCache = false
}

// The least distance between two labels in CSS pixels. tradingview.com has labels 51.5 apart and none 51.3
// apart, on every interval, and noon between two days from 57.6 on but not 57.0. A label with seconds is as
// wide as that, so it has the library's distance for 8 characters.
const (
	labelDist  = 51.4
	noonDist   = 57.5
	secondDist = (FontSize + 4) * 5
)

// period is how many bars there are from one boundary of weight w or more to the next, as a rule. times is the
// bars' times.
func (t *TickMarks) period(w Weight, times []int64) float64 {
	n := len(times)
	if n < 2 || times[n-1] <= times[0] {
		return 1
	}
	sec := int64(365.2425 * 86400 / 12)
	switch w {
	case Month2:
		sec *= 2
	case HalfYear:
		sec *= 6
	case Year:
		sec *= 12
	case Day:
		sec = 86400
	}
	for _, d := range intraday {
		if d.w == w {
			return max(1, float64(d.div)/float64(step(times))) // bars of 4 hours cross one of 3 hours each
		}
	}
	first, last, count := n, 0, 0
	for k, idx := range t.byWeight {
		if k >= w && len(idx) > 0 {
			first, last, count = min(first, idx[0]), max(last, idx[len(idx)-1]), count+len(idx)
		}
	}
	if count > 1 {
		return float64(last-first) / float64(count-1)
	}
	return float64(sec) * float64(n-1) / float64(times[n-1]-times[0])
}

// step is the time from a bar to the next where there is no gap: the median of the last ones.
func step(times []int64) int64 {
	var d [33]int64
	k := 0
	for i := len(times) - 1; i > 0 && k < len(d); i-- {
		d[k] = times[i] - times[i-1]
		k++
	}
	slices.Sort(d[:k])
	return max(1, d[k/2])
}

// fits is whether the boundaries of weight w get labels at the distances of key. As on
// tradingview.com they do only if those at their usual distance have room, so that the labels are evenly
// spaced. Only days can have labels at every second to fifth of them, while there is room for more than five
// in a month, and years at any.
func (t *TickMarks) fits(w Weight, key marksKey, times []int64) bool {
	p, per := t.period(w, times), key.per
	switch {
	case w == Year || len(times) < 2:
		return true
	case w == LessThanSecond: // a second column of point & figure from the same bar
		return false
	case t.Uneven:
		return true
	case w == Hour12:
		per = key.noon
	case w < Minute1:
		per = key.second
	case w == Day:
		every := math.Ceil(float64(per) / p)
		// 30.4 bars in a month have labels at every fifth and 21 at every fourth, but none at every sixth or
		// fifth.
		return every <= 2 || t.period(Month, times)/(every*p) > 5.1
	}
	return p >= float64(per)
}

// Build is TickMarks.build: over all bars, take the highest weights first and keep a mark only if no kept
// mark lies within labelDist/spacing bars of it. Weights that don't fit are left out. times is the bars'
// times, of which SetPoints has the weights.
func (t *TickMarks) Build(spacing float64, times []int64) []Mark {
	key := marksKey{int(math.Ceil(labelDist / spacing)), int(math.Ceil(noonDist / spacing)), int(math.Ceil(secondDist / spacing))}
	if t.haveCache && t.cacheKey == key {
		return t.cache
	}
	var marks []Mark
	for _, w := range t.weights {
		if !t.fits(w, key, times) {
			continue
		}
		per := key.per
		if w < Minute1 {
			per = key.second
		}
		marks = t.add(marks, w, per)
	}
	t.cache, t.cacheKey, t.haveCache = marks, key, true
	return marks
}

// add is prev with the marks of weight w that are at least per bars from it and from each other.
func (t *TickMarks) add(prev []Mark, w Weight, per int) []Mark {
	marks := make([]Mark, 0, len(prev)+len(t.byWeight[w]))
	p := 0
	right, left := math.MaxInt, math.MinInt
	for _, idx := range t.byWeight[w] {
		for p < len(prev) {
			if prev[p].Index < idx {
				marks = append(marks, prev[p])
				left = prev[p].Index
				right = math.MaxInt
				p++
			} else {
				right = prev[p].Index
				break
			}
		}
		if sub(right, idx) >= per && sub(idx, left) >= per {
			marks = append(marks, Mark{idx, w})
			left = idx
		}
	}
	return append(marks, prev[p:]...)
}

// sub is a-b that saturates instead of overflowing at the ±infinity sentinels.
func sub(a, b int) int {
	if a == math.MaxInt || b == math.MinInt {
		return math.MaxInt
	}
	return a - b
}

// TimeLabel is a mark on the time axis.
type TimeLabel struct {
	Index  int
	X      float64 // centre of the label
	Weight Weight
	Text   string
	Bold   bool
}

// FontSize is the axes' text on tradingview.com.
const FontSize = 12

// TimeFormat is the time scale's timeVisible and secondsVisible. web/js/chart.js shows the
// time for intraday timeframes and seconds below one minute.
type TimeFormat struct{ TimeVisible, SecondsVisible bool }

// Labels are the time-axis labels for the view (TimeScale.marks): the built marks that fall
// in the visible range, formatted, with the biggest boundaries on screen bold. times can go on after the
// view's bars, and so do the labels.
func Labels(v View, tm *TickMarks, times []int64, f TimeFormat) []TimeLabel {
	if v.N == 0 || v.Spacing <= 0 {
		return nil
	}
	marks := tm.Build(v.Spacing, times)
	lo, hi := v.Strict()
	var out []TimeLabel
	for _, m := range marks {
		if m.Index < lo || m.Index > hi {
			continue
		}
		out = append(out, TimeLabel{Index: m.Index, X: v.X(float64(m.Index)), Weight: m.Weight, Text: FormatMark(times[m.Index], m.Weight, f)})
	}
	if len(out) == 0 {
		return out
	}
	maxW, week := LessThanSecond, false
	for _, l := range out {
		maxW = max(maxW, boldAs(l.Weight))
		week = week || startsWeek(times, l.Index)
	}
	// With days as the biggest, the first one of a week is bigger than the others.
	week = week && maxW == Day
	for i := range out {
		out[i].Bold = boldAs(out[i].Weight) == maxW && (!week || startsWeek(times, out[i].Index))
	}
	return out
}

// boldAs is the weight that decides whether a label is bold: every hour is as big as another ("it looks
// strange if 15:00 is bold but 14:00 is not", maxTickMarkWeight), every month, a quarter of an hour as
// five minutes, and every second.
func boldAs(w Weight) Weight {
	switch {
	case w > Second && w < Minute1:
		return Second
	case w == Minute15:
		return Minute5
	case w > Hour1 && w < Day:
		return Hour1
	case w > Month && w < Year:
		return Month
	}
	return w
}

// startsWeek is whether bar i is the first of its week, which starts on Monday.
func startsWeek(times []int64, i int) bool {
	const monday = 4 * 86400 // 5 January 1970 was one
	return i > 0 && floorDiv(times[i]-monday, 7*86400) != floorDiv(times[i-1]-monday, 7*86400)
}

// FormatMark is weightToTickMarkType plus defaultTickMarkFormatter, in en-US.
func FormatMark(t int64, w Weight, f TimeFormat) string {
	u := time.Unix(t, 0).UTC()
	switch {
	case w == Year:
		return strconv.Itoa(u.Year())
	case w >= Month:
		return u.Format("Jan")
	case w == Day || !f.TimeVisible:
		return strconv.Itoa(u.Day())
	case w < Minute1 && f.SecondsVisible:
		return u.Format("15:04:05")
	}
	return u.Format("15:04")
}
