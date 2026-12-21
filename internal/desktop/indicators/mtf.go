package indicators

import (
	"cmp"
	"math"
	"slices"

	"tradecraft/internal/series"
	"tradecraft/internal/ta"
)

// OnChart is a result of higher-timeframe bars put on the chart's bars.
type OnChart struct {
	// Shown is what the chart draws. Through is nil, or true at each bar without a value of its own that a line
	// goes through to the next one.
	Shown   *ta.Result
	Through []bool
	// Known is the last value there was on each bar, which an indicator built on this one reads.
	Known *ta.Result
}

// Bars are the bars of an interval. Late is how many seconds past the end of it they may have prices from
// (series.Chart.Late): half an hour for a US stock's 4h bars, which are built from 1h bars that open at half past.
// Symbol is whose they are: a stock's daily bar ends when its session closes (ta.CloseOf), not at midnight UTC.
type Bars struct {
	List   []series.Candle
	Tf     string
	Late   int64
	Symbol string
}

// Closed is how many of b's bars have ended by at, all prices in.
func Closed(b Bars, at int64) int {
	n, _ := slices.BinarySearchFunc(b.List, at, func(c series.Candle, t int64) int { return cmp.Compare(c.Time, t) })
	for n > 0 && barEnd(b, n-1) > at {
		n--
	}
	return n
}

// LastEnd is when the newest of b's bars ends, and whether that is the known close of a session.
func LastEnd(b Bars) (at int64, session bool) {
	n := len(b.List)
	if n == 0 {
		return 0, false
	}
	return ta.CloseOf(b.Symbol, b.List[n-1].Time, ta.EndOf(b.Symbol, b.List[n-1].Time, b.Tf))
}

// MapToChart puts values computed on higher-timeframe bars higher onto the chart's bars, as TradingView's
// "Wait for timeframe closes" says (support/solutions/43000591555). A higher bar's value arrives on the chart
// bar that closes it, and no bar before that one ever has it: a bar closes when the last of its prices is in.
//
// With wait a value is on that bar alone, and a line joins them. Without it the bars up to the next one have it
// too, and the newest chart bar has the value of the higher bar that is still forming.
//
// asOf is the moment, in Unix seconds, the higher bars are from: the last of them has closed only when it ended by then. Every
// other one has, as another follows it.
//
// Every per-bar array at least as long as the higher bars is mapped, missing values becoming NaN, "" or false; shorter ones
// and the settings that aren't per bar are kept as they are. A break in a line is on the bar a value arrives on.
// Markers are dropped. res isn't changed.
func MapToChart(res *ta.Result, higher, shown Bars, wait bool, asOf int64) OnChart {
	hb, cb := higher.List, shown.List
	if res == nil {
		return OnChart{}
	}
	closed := len(hb)
	if closed > 0 && barEnd(higher, closed-1) > asOf {
		closed--
	}
	// arrives is the higher bar whose value arrives on each chart bar, and on those whose close falls on it.
	arrives, on := fill(len(cb), -1), fill(len(cb), -1)
	next := 0 // the first chart bar from the higher bar's end on
	for j := range closed {
		end := barEnd(higher, j)
		for next < len(cb) && cb[next].Time+shown.Late < end {
			next++
		}
		switch i := next - 1; {
		case i >= 0 && cb[i].Time >= hb[j].Time:
			arrives[i], on[i] = j, j
		case next < len(cb): // no chart bar inside it
			arrives[next] = j
			if i >= 0 {
				on[next] = j
			}
		}
	}
	known, last := make([]int, len(cb)), -1
	for i, j := range arrives {
		if j >= 0 {
			last = j
		}
		known[i] = last
	}
	if wait {
		through := make([]bool, len(cb))
		for i, j := range on {
			through[i] = j < 0
		}
		return OnChart{Shown: spread(res, len(hb), on, on), Through: through, Known: spread(res, len(hb), known, arrives)}
	}
	if n := len(cb); n > 0 && closed < len(hb) && hb[closed].Time < ta.EarliestEndOf(shown.Symbol, cb[n-1].Time, shown.Tf) {
		known[n-1], arrives[n-1] = closed, closed
	}
	out := spread(res, len(hb), known, arrives)
	return OnChart{Shown: out, Known: out}
}

// barEnd is when bar j of b ends: its interval after its start, a month by the calendar, or where the next one
// starts when that is sooner, or an hour later at most on a daily or slower one, the day the clocks go back. A
// longer gap is a night, a weekend or a holiday. Bars with later prices than their interval's end that much later.
// A daily or longer bar of a stock ends when the last session in it closes, where the exchange's tables say, and
// a stock's bar of several days, counted in sessions, holds only its own (ta.EndOf).
func barEnd(b Bars, j int) int64 {
	open := b.List[j].Time
	end := ta.EndOf(b.Symbol, open, b.Tf)
	till := end
	if j+1 < len(b.List) {
		till = min(end, b.List[j+1].Time)
	}
	if at, ok := ta.CloseOf(b.Symbol, open, till); ok {
		return at
	}
	if j+1 == len(b.List) {
		return end + b.Late
	}
	slack := int64(0)
	if tfSeconds(b.Tf) >= 86400 {
		slack = 3600
	}
	if next := b.List[j+1].Time; next <= end+slack {
		end = next
	}
	return end + b.Late
}

func fill(n, v int) []int {
	out := make([]int, n)
	for i := range out {
		out[i] = v
	}
	return out
}

// spread is res, of n bars, with bar idx[i]'s value on chart bar i, and nothing where that is -1. Breaks go by
// breaks, so that one isn't repeated on every bar that has its value.
func spread(res *ta.Result, n int, idx, breaks []int) *ta.Result {
	out := *res
	out.Markers = nil
	out.Series = make(map[string][]float64, len(res.Series))
	for k, v := range res.Series {
		out.Series[k] = mapped(v, n, idx, math.NaN())
	}
	out.Colors = mapped(res.Colors, n, idx, "")
	out.BarColors = mapped(res.BarColors, n, idx, "")
	out.Breaks = mapped(res.Breaks, n, breaks, false)
	if res.Extra != nil {
		out.Extra = make(map[string]any, len(res.Extra))
		for k, v := range res.Extra {
			if a, ok := v.([]any); ok {
				out.Extra[k] = mapped(a, n, idx, nil)
			} else {
				out.Extra[k] = v
			}
		}
	}
	return &out
}

// mapped is v[idx[i]] for each chart bar, or missing where idx is -1. A slice shorter than n bars
// (nil included) is returned as it is.
func mapped[T any](v []T, n int, idx []int, missing T) []T {
	if v == nil || len(v) < n {
		return v
	}
	out := make([]T, len(idx))
	for i, x := range idx {
		if x >= 0 {
			out[i] = v[x]
		} else {
			out[i] = missing
		}
	}
	return out
}

func tfSeconds(tf string) int64 {
	t, err := series.ParseTf(tf)
	if err != nil {
		return 0
	}
	return t.Seconds
}
