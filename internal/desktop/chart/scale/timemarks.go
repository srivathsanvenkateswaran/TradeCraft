// Ported from TradingView Lightweight Charts, Apache-2.0, src/model/tick-marks.ts,
// src/model/horz-scale-behavior-time/time-scale-point-weight-generator.ts,
// src/model/horz-scale-behavior-time/horz-scale-behavior-time.ts and the marks() method of
// src/model/time-scale.ts.

package scale

import (
	"math"
	"slices"
	"strconv"
	"time"
)

// Weight is how big a calendar boundary a bar starts (TickMarkWeight).
type Weight uint8

// TickMarkWeight values.
const (
	LessThanSecond Weight = 0
	Second         Weight = 10
	Minute1        Weight = 20
	Minute5        Weight = 21
	Minute30       Weight = 22
	Hour1          Weight = 30
	Hour3          Weight = 31
	Hour6          Weight = 32
	Hour12         Weight = 33
	Day            Weight = 50
	Month          Weight = 60
	Year           Weight = 70
)

var intraday = []struct {
	div int64
	w   Weight
}{{1, Second}, {60, Minute1}, {300, Minute5}, {1800, Minute30}, {3600, Hour1}, {10800, Hour3}, {21600, Hour6}, {43200, Hour12}}

// WeightOf is weightByTime for chart times (seconds, read as UTC).
func WeightOf(cur, prev int64) Weight {
	c, p := time.Unix(cur, 0).UTC(), time.Unix(prev, 0).UTC()
	switch {
	case c.Year() != p.Year():
		return Year
	case c.Month() != p.Month():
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
	byWeight  map[Weight][]int
	weights   []Weight // keys of byWeight, highest first
	cacheKey  int
	cache     []Mark
	haveCache bool
}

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

// Build is TickMarks.build: over all bars, take the highest weights first and keep a mark
// only if no kept mark lies within maxWidth/spacing bars of it.
func (t *TickMarks) Build(spacing, maxWidth float64) []Mark {
	per := int(math.Ceil(maxWidth / spacing))
	if t.haveCache && t.cacheKey == per {
		return t.cache
	}
	var marks []Mark
	for _, w := range t.weights {
		prev := marks
		marks = make([]Mark, 0, len(prev)+len(t.byWeight[w]))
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
		marks = append(marks, prev[p:]...)
	}
	t.cache, t.cacheKey, t.haveCache = marks, per, true
	return marks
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

// FontSize is web/js/chart.js's layout.fontSize.
const FontSize = 11

// MaxLabelWidth is the width Lightweight Charts reserves per time label: 8 characters at
// (fontSize+4)·5/8 px each (tickMarkMaxCharacterLength's default).
func MaxLabelWidth(fontSize float64) float64 { return (fontSize + 4) * 5 }

// TimeFormat is the time scale's timeVisible and secondsVisible. web/js/chart.js shows the
// time for intraday timeframes and seconds below one minute.
type TimeFormat struct{ TimeVisible, SecondsVisible bool }

// Labels are the time-axis labels for the view (TimeScale.marks): the built marks that fall
// in the visible range, formatted, with the highest weight on screen bold.
func Labels(v View, tm *TickMarks, times []int64, fontSize float64, f TimeFormat) []TimeLabel {
	if v.N == 0 || v.Spacing <= 0 {
		return nil
	}
	marks := tm.Build(v.Spacing, MaxLabelWidth(fontSize))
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
	maxW := out[0].Weight
	for _, l := range out {
		maxW = max(maxW, l.Weight)
	}
	// maxTickMarkWeight: "it looks strange if 15:00 is bold but 14:00 is not".
	if maxW > Hour1 && maxW < Day {
		maxW = Hour1
	}
	for i := range out {
		out[i].Bold = out[i].Weight >= maxW
	}
	return out
}

// FormatMark is weightToTickMarkType plus defaultTickMarkFormatter, in en-US.
func FormatMark(t int64, w Weight, f TimeFormat) string {
	u := time.Unix(t, 0).UTC()
	switch {
	case w == Year:
		return strconv.Itoa(u.Year())
	case w == Month:
		return u.Format("Jan")
	case w == Day || !f.TimeVisible:
		return strconv.Itoa(u.Day())
	case w <= Second && f.SecondsVisible:
		return u.Format("15:04:05")
	}
	return u.Format("15:04")
}
