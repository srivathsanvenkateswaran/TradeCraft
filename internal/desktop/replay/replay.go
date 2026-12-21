// Package replay is bar replay's model: where a replay is, what one step does over a chart's bars and over
// an update interval's bars, which update intervals a layout's charts offer, and how a start is chosen. It
// draws nothing and holds no Gio, so that the shell, the page and the tests share it.
//
// Times are UTC seconds. A bar's moment of ending is its open time plus its interval (End), or for a stock's bar
// of several days the end of its last session (EndAt): a replay at a
// moment shows the bars that have ended by then, and builds the bar that is still forming from the lower
// interval's bars that have.
package replay

import (
	"cmp"
	"math/rand/v2"
	"slices"

	"tradecraft/internal/series"
	"tradecraft/internal/ta"
)

// Session is a replay of one layout.
type Session struct {
	// At is the moment the charts are cut at: the end of the last finished bar on the stepping interval.
	At int64
	// Step is the chosen update interval, "" for Auto (AutoStep of the replaying charts' intervals).
	Step string
	// Speed is steps a second.
	Speed   float64
	Playing bool
	// All is "all charts" mode; else only Chart replays (H3).
	All bool
	// Chart is the pane that replays alone in one-chart mode; in all-charts mode, the pane the replay was
	// started on, which doesn't lead the steps (from TradingView's help pages, section 33.8).
	Chart int
}

// DefaultSpeed is a replay's speed until one is chosen: a step a second (decision 8, P).
const DefaultSpeed = 1.0

// Speeds is the speeds the toolbar offers, in steps a second, slowest first: the overview's list (LM2's row,
// P until measurements [A] read the menu's entries and order).
func Speeds() []float64 { return []float64{0.1, 0.3, 0.5, 1, 3, 5, 10} }

// stepList is the update intervals a menu can hold, shortest first: TradingView's intervals from a minute to
// a day (from TradingView's help pages, section 33.8: at least 1 minute on intraday and daily charts, only 1
// day on weekly and monthly ones). Seconds and ticks are stage 9's.
var stepList = []string{"1m", "2m", "3m", "5m", "10m", "15m", "30m", "45m", "1h", "2h", "3h", "4h", "1D"}

const daySeconds = 86400

// parse is tf's interval, and whether it is one.
func parse(tf string) (series.TF, bool) {
	t, err := series.ParseTf(tf)
	return t, err == nil && t.Seconds > 0
}

// longBars is whether t is a weekly or monthly interval, whose bars don't have a fixed number of days in
// every source's calendar: only a day divides them.
func longBars(t series.TF) bool { return t.Unit == "W" || t.Unit == "M" }

// divides is whether step divides tf evenly. A day divides weekly and monthly bars and nothing shorter
// does.
func divides(step, tf series.TF) bool {
	if longBars(tf) {
		return step.Unit == "D" && step.N == 1
	}
	if longBars(step) {
		return false
	}
	return tf.Seconds%step.Seconds == 0
}

// forDivision is tfs as they count for what divides them: in a list with a chart shorter than a week, a weekly
// or monthly chart counts as a day, as TradingView's list is bounded by the smallest chart's interval and
// holds what divides every chart's (section 33.8); a list of weekly and monthly charts alone keeps them.
func forDivision(tfs []series.TF) []series.TF {
	if !slices.ContainsFunc(tfs, func(t series.TF) bool { return !longBars(t) }) {
		return tfs
	}
	day, _ := parse("1D")
	out := make([]series.TF, len(tfs))
	for i, t := range tfs {
		out[i] = t
		if longBars(t) {
			out[i] = day
		}
	}
	return out
}

// Steps is the update intervals offered for the chart intervals in tfs. An interval is offered only when it
// divides every tf evenly. Intraday and daily charts go down to 1 minute. A weekly or monthly chart offers
// only 1D. In a list for several charts, 1D is offered when every tf is daily, weekly or monthly (from
// TradingView's help pages, section 33.8; decision 7); a weekly or monthly chart among shorter ones counts as a
// daily one (forDivision). An interval that can't be read offers nothing.
func Steps(tfs ...string) []string {
	parsed := make([]series.TF, 0, len(tfs))
	for _, tf := range tfs {
		t, ok := parse(tf)
		if !ok {
			return nil
		}
		parsed = append(parsed, t)
	}
	if len(parsed) == 0 {
		return nil
	}
	parsed = forDivision(parsed)
	var out []string
	for _, s := range stepList {
		st, _ := parse(s)
		if !slices.ContainsFunc(parsed, func(tf series.TF) bool { return !divides(st, tf) }) {
			out = append(out, s)
		}
	}
	return out
}

// AutoStep is Auto: with one chart, its own interval; with several, the largest interval common to all of
// them, 1D counted common to a daily, weekly or monthly chart (from TradingView's help pages, section
// 33.8). Several charts of one interval step by it. It is "" when an interval can't be read.
func AutoStep(tfs ...string) string {
	if len(tfs) == 0 {
		return ""
	}
	parsed := make([]series.TF, 0, len(tfs))
	for _, tf := range tfs {
		t, ok := parse(tf)
		if !ok {
			return ""
		}
		parsed = append(parsed, t)
	}
	if !slices.ContainsFunc(tfs, func(tf string) bool { return tf != tfs[0] }) {
		return tfs[0] // one chart, or several of the same interval
	}
	parsed = forDivision(parsed)
	// The candidates: the menu's intervals and the charts' own, the longest that divides every chart's.
	cands := append(slices.Clone(stepList), tfs...)
	best, bestSec := "", int64(0)
	for _, c := range cands {
		ct, _ := parse(c)
		if longBars(ct) || ct.Seconds <= bestSec {
			continue
		}
		if !slices.ContainsFunc(parsed, func(tf series.TF) bool { return !divides(ct, tf) }) {
			best, bestSec = c, ct.Seconds
		}
	}
	if best == "" {
		return "1m" // every chart interval is a whole number of minutes or more
	}
	return best
}

// End is the moment a bar of tf that opened at open ends: a month's bar ends when its months do, every
// other one its interval's seconds on. An interval that can't be read is a minute.
func End(open int64, tf string) int64 {
	t, ok := parse(tf)
	if !ok {
		return open + 60
	}
	return series.BarEnd(open, t)
}

// Duration is how long a bar of tf lasts, a month as 30 days: for how far ahead a page reaches.
func Duration(tf string) int64 {
	t, ok := parse(tf)
	if !ok {
		return 60
	}
	if t.Unit == "M" {
		return t.N * 30 * daySeconds
	}
	return t.Seconds
}

// after is the index of the first bar of bars, ascending, that opened after t.
func after(bars []series.Candle, t int64) int {
	i, ok := slices.BinarySearchFunc(bars, t, func(b series.Candle, t int64) int { return cmp.Compare(b.Time, t) })
	if ok {
		i++
	}
	return i
}

// EndAt is when bar k of bars, a chart of symbol on tf, ends: End, except that a stock's bar of several days,
// counted in its sessions, ends after its last session (ta.EndOf), or where the next bar starts when that is
// sooner, as indicators' barEnd has it. AAPL's 3D bar of 11 Dec 2026 holds 11, 14 and 15 Dec and ends at 16 Dec.
func EndAt(bars []series.Candle, k int, symbol, tf string) int64 {
	t, ok := parse(tf)
	if !ok || t.Unit != "D" || t.N < 2 {
		return End(bars[k].Time, tf)
	}
	end := ta.EndOf(symbol, bars[k].Time, tf)
	if k+1 < len(bars) {
		end = min(end, bars[k+1].Time)
	}
	return end
}

// CutIndex is the index of the last bar of bars, a chart of symbol on tf, that has ended by at (EndAt), and
// false when none has.
func CutIndex(bars []series.Candle, symbol, tf string, at int64) (int, bool) {
	k := after(bars, at-1) - 1 // the last bar that opened before at
	for k >= 0 && EndAt(bars, k, symbol, tf) > at {
		k--
	}
	return k, k >= 0
}

// Cut is the open time of the last bar of bars that has ended by at, and false when none has.
func Cut(bars []series.Candle, symbol, tf string, at int64) (open int64, ok bool) {
	k, ok := CutIndex(bars, symbol, tf, at)
	if !ok {
		return 0, false
	}
	return bars[k].Time, true
}

// Next is the moment after at by one step over bars of tf: within the first bar that ends after at, the next
// multiple of step from its open, at most the bar's end; with step "" or as long as the bar, the bar's end.
// So a stock's weekend or a night without bars is passed in one step. Past the last bar it is at plus a
// step. A bar ends at EndAt.
func Next(bars []series.Candle, symbol, tf string, at int64, step string) int64 {
	stepSec := int64(0)
	if st, ok := parse(step); ok && step != tf && !longBars(st) {
		stepSec = st.Seconds
	}
	// The first bar that ends after at: the one at or after the last that opened before at.
	k := max(after(bars, at-1)-1, 0)
	for k < len(bars) && EndAt(bars, k, symbol, tf) <= at {
		k++
	}
	if k == len(bars) {
		if stepSec > 0 {
			return at + stepSec
		}
		return at + Duration(tf)
	}
	b, end := bars[k].Time, EndAt(bars, k, symbol, tf)
	if stepSec == 0 || stepSec >= end-b {
		return end
	}
	from := max(at, b)
	n := (from-b)/stepSec + 1
	return min(b+n*stepSec, end)
}

// The start's rules (P until measurements [A] read the start menu): the first available date and a random bar
// keep a hundred bars before them, so that a chart has something to show and its indicators something to be
// computed on.
const startMargin = 100

// StartOfBar is the open time of the bar of bars that holds t: the last that opened by t, or the first when t
// is before them all.
func StartOfBar(bars []series.Candle, t int64) (int64, bool) {
	if len(bars) == 0 {
		return 0, false
	}
	k := max(after(bars, t)-1, 0)
	return bars[k].Time, true
}

// FirstAvailable is the open time of the first bar after the first hundred, or of the last bar when there
// are fewer.
func FirstAvailable(bars []series.Candle) (int64, bool) {
	if len(bars) == 0 {
		return 0, false
	}
	return bars[min(startMargin, len(bars)-1)].Time, true
}

// Random is the open time of a bar picked uniformly from the hundredth to the hundredth from the end, both in,
// or of the last bar when there are too few for that.
func Random(bars []series.Candle, r *rand.Rand) (int64, bool) {
	if len(bars) == 0 {
		return 0, false
	}
	lo, hi := startMargin-1, len(bars)-startMargin // the 100th bar and the 100th from the end
	if hi < lo {
		return bars[len(bars)-1].Time, true
	}
	return bars[lo+r.IntN(hi-lo+1)].Time, true
}
