// Package series holds the bar type, timeframe parsing and resampling shared by the
// data providers, the indicator engine and the backtester. It mirrors web/lib/series.js,
// which the browser uses for the same job.
package series

import (
	"fmt"
	"regexp"
	"slices"
	"sort"
	"strconv"
	"strings"
	"time"
)

// Candle is one OHLCV bar. Time is UTC seconds at the bar's open.
type Candle struct {
	Time   int64   `json:"time"`
	Open   float64 `json:"open"`
	High   float64 `json:"high"`
	Low    float64 `json:"low"`
	Close  float64 `json:"close"`
	Volume float64 `json:"volume"`
}

// MaxBars is the most bars one chart loads.
const MaxBars = 50000

var unitSec = map[string]int64{"s": 1, "m": 60, "h": 3600, "D": 86400, "W": 604800, "M": 2592000}

// TF is a parsed timeframe: "15m" -> {N: 15, Unit: "m", Seconds: 900}.
type TF struct {
	N       int64
	Unit    string
	Seconds int64
}

var tfRe = regexp.MustCompile(`^(\d+)?([smhDWM])$`)

// ParseTf accepts 1s..59s, minutes, hours, D, W and M.
func ParseTf(tf string) (TF, error) {
	m := tfRe.FindStringSubmatch(strings.TrimSpace(tf))
	if m == nil {
		return TF{}, fmt.Errorf("Bad timeframe %q. Use forms like 1s, 5m, 4h, 1D, 1W, 1M.", tf)
	}
	n := int64(1)
	if m[1] != "" {
		v, err := strconv.ParseInt(m[1], 10, 64)
		if err != nil || v < 1 {
			return TF{}, fmt.Errorf("Bad timeframe %q", tf)
		}
		n = v
	}
	return TF{N: n, Unit: m[2], Seconds: n * unitSec[m[2]]}, nil
}

// MustParseTf is ParseTf for timeframes known to be valid.
func MustParseTf(tf string) TF {
	t, err := ParseTf(tf)
	if err != nil {
		panic(err)
	}
	return t
}

// IsIntraday reports whether tf is shorter than a day. Invalid timeframes are not intraday.
func IsIntraday(tf string) bool {
	t, err := ParseTf(tf)
	return err == nil && t.Seconds < 86400
}

// BarEnd is when a bar of tf that opened at UTC second t ends: a month's when its months do, a bar of several days
// at the end of the year at the year's end (BucketStart), every other one's its interval's seconds on.
func BarEnd(t int64, tf TF) int64 {
	if tf.Unit == "M" {
		return time.Unix(t, 0).UTC().AddDate(0, int(tf.N), 0).Unix()
	}
	if tf.Unit == "D" && tf.N > 1 {
		return min(t+tf.Seconds, newYear(t, 1))
	}
	return t + tf.Seconds
}

// newYear is 1 January, 00:00 UTC, of the year that is years after the one UTC second t is in.
func newYear(t int64, years int) int64 {
	return time.Date(time.Unix(t, 0).UTC().Year()+years, 1, 1, 0, 0, 0, 0, time.UTC).Unix()
}

// BucketStart is the start of the bucket a bar at UTC second t belongs to. Bars of several days count in days
// from 1 January, UTC, as TradingView's do (BINANCE:BTCUSDT 3D on 21 Dec 2026: ..., 27 Dec, 30 Dec, 1 Jan,
// 4 Jan): the year's last bar is short.
func BucketStart(t int64, tf TF) int64 {
	switch tf.Unit {
	case "D":
		if tf.N > 1 {
			jan1 := newYear(t, 0)
			return jan1 + floorDiv(t-jan1, tf.Seconds)*tf.Seconds
		}
	case "M":
		d := time.Unix(t, 0).UTC()
		months := int64(d.Year())*12 + int64(d.Month()-1)
		start := months - months%tf.N
		return time.Date(int(start/12), time.Month(start%12+1), 1, 0, 0, 0, 0, time.UTC).Unix()
	case "W":
		day := floorDiv(t, 86400)
		monday := day - (day+3)%7 // 1970-01-01 was a Thursday; % truncates like JS
		week := floorDiv(monday, 7)
		return (monday - (week%tf.N)*7) * 86400
	}
	size := tf.N * unitSec[tf.Unit]
	return floorDiv(t, size) * size
}

// Anchor is where the day's buckets of an intraday timeframe begin: for a bar at UTC second t, the UTC second of
// the session open that t's trading day counts from, and false when t has none (the epoch's grid then).
type Anchor func(t int64) (int64, bool)

// Grid is how the bars of one symbol fall into buckets beyond BucketStart's. The zero Grid is BucketStart's.
type Grid struct {
	// Open anchors the buckets of an intraday timeframe (BucketStartAt).
	Open Anchor
	// Trades, when set, is whether the exchange trades on the date of UTC midnight day: bars of several days
	// are then counted in the exchange's sessions from the year's first one (ResampleAt), as TradingView counts
	// a stock's 3D bars (AAPL: 2 Jan, 7 Jan, 12 Jan, ...).
	Trades func(day int64) bool
}

// BucketStartAt is BucketStart with an intraday tf's buckets counted from the session open a gives, as
// TradingView does for a stock: a 2h chart of a US stock has bars at 9:30, 11:30 and 13:30 New York, not on the
// hour. A bar before the open is in the buckets that run back from it.
func BucketStartAt(t int64, tf TF, a Anchor) int64 {
	if a != nil && tf.Seconds < 86400 && tf.Unit != "W" && tf.Unit != "M" {
		if open, ok := a(t); ok {
			return open + floorDiv(t-open, tf.Seconds)*tf.Seconds
		}
	}
	return BucketStart(t, tf)
}

// Resample merges ascending bars into a larger timeframe.
func Resample(bars []Candle, tf TF) []Candle { return ResampleAt(bars, tf, Grid{}) }

// ResampleAt is Resample on the grid g: an intraday tf's buckets anchored by g.Open (BucketStartAt), and with
// g.Trades, bars of several days counted in sessions (sessionBuckets).
func ResampleAt(bars []Candle, tf TF, g Grid) []Candle {
	var starts []int64
	if tf.Unit == "D" && tf.N > 1 && g.Trades != nil {
		starts = sessionBuckets(bars, tf.N, g.Trades)
	}
	out := make([]Candle, 0, len(bars)/2+1)
	cur := -1
	for i, b := range bars {
		var start int64
		if starts != nil {
			start = starts[i]
		} else {
			start = BucketStartAt(b.Time, tf, g.Open)
		}
		if cur < 0 || out[cur].Time != start {
			out = append(out, Candle{Time: start, Open: b.Open, High: b.High, Low: b.Low, Close: b.Close, Volume: b.Volume})
			cur = len(out) - 1
			continue
		}
		c := &out[cur]
		if b.High > c.High {
			c.High = b.High
		}
		if b.Low < c.Low {
			c.Low = b.Low
		}
		c.Close = b.Close
		c.Volume += b.Volume
	}
	return out
}

// sessionBuckets is the bucket start of each of the ascending daily bars when n sessions make a bar: the k-th
// session of a year (from 0) is in the bar that opens with its session k - k%n, stamped at that session's
// date. A bar is a session. Before the first bar the sessions are counted by trades, so a load that starts
// within the year buckets as one that starts before it; trades is the exchange's calendar, which for a year
// without a holiday table counts every weekday the exchange keeps.
func sessionBuckets(bars []Candle, n int64, trades func(day int64) bool) []int64 {
	starts := make([]int64, len(bars))
	var year int
	var k, last, start int64 // the session's number in its year, its day and its bucket's start
	for i, b := range bars {
		day := floorDiv(b.Time, 86400) * 86400
		y := time.Unix(day, 0).UTC().Year()
		switch {
		case i == 0:
			jan1 := newYear(day, 0)
			k = 0
			for d := jan1; d < day; d += 86400 {
				if trades(d) {
					k++
				}
			}
			// The bucket's first session, which may be before the first bar.
			start = day
			for back := k % n; back > 0 && start > jan1; {
				start -= 86400
				if trades(start) {
					back--
				}
			}
		case y != year:
			k, start = 0, day
		case day != last:
			k++
			if k%n == 0 {
				start = day
			}
		}
		year, last = y, day
		starts[i] = start
	}
	return starts
}

// Late is how many seconds past the end of its interval a bar that Resample makes of bars, of the interval
// base, may have prices from. Bars that open on the hour fit a larger bucket; a US stock's 1h bars open at half
// past, so the 4h bar of 12:00 UTC has the one of 15:30 and its prices up to 16:30: 1800. The newest
// bar isn't asked when none before it opens as far into base: a source may stamp it at its last trade, 15:42.
func Late(bars []Candle, base, tf TF) int64 { return LateAt(bars, base, tf, Grid{}) }

// LateAt is Late for bars that ResampleAt built on g.
func LateAt(bars []Candle, base, tf TF, g Grid) int64 {
	a := g.Open
	if base.Seconds >= 86400 || base.Seconds >= tf.Seconds {
		return 0
	}
	late := int64(0)
	if n := len(bars) - 1; n > 0 {
		phase := bars[n].Time % base.Seconds
		if !slices.ContainsFunc(bars[:n], func(b Candle) bool { return b.Time%base.Seconds == phase }) {
			bars = bars[:n]
		}
	}
	for _, b := range bars {
		if a != nil {
			// A bar whose start and last moment count from different opens, or that opens before its day's, is
			// a day's odd one (Yahoo's 13:15 Mumbai hour on NSE's Muhurat day of 2025, whose session ran from
			// 13:45 to 14:45): it says nothing of the grid the other days' bars are on.
			open, ok := a(b.Time)
			if end, eok := a(b.Time + base.Seconds - 1); ok && (!eok || end != open || b.Time < open) {
				continue
			}
		}
		// The last moment of the bar is in the next bucket when the bar goes past the end of its own.
		if next := BucketStartAt(b.Time+base.Seconds-1, tf, a); next > BucketStartAt(b.Time, tf, a) {
			late = max(late, b.Time+base.Seconds-next)
		}
	}
	return late
}

// Exact is a copy of bars that takes no more room than they need. What is kept for long should be one:
// Resample reserves room for half its source, and a few of a long slice's bars keep all of it.
func Exact(bars []Candle) []Candle {
	out := make([]Candle, len(bars))
	copy(out, bars)
	return out
}

// NativeBase picks the largest native timeframe that divides the requested one, or "".
func NativeBase(tf string, natives []string) string {
	want, err := ParseTf(tf)
	if err != nil {
		return ""
	}
	for _, n := range natives {
		if n == tf {
			return tf
		}
	}
	type cand struct {
		tf string
		TF
	}
	var cs []cand
	for _, n := range natives {
		c, err := ParseTf(n)
		if err != nil {
			continue
		}
		ok := false
		switch want.Unit {
		case "M":
			if c.Unit == "M" {
				ok = want.N%c.N == 0
			} else {
				ok = c.Seconds <= 86400
			}
		case "W":
			if c.Unit == "W" {
				ok = want.N%c.N == 0
			} else {
				ok = c.Seconds <= 86400 && 86400%c.Seconds == 0
			}
		default:
			ok = c.Unit != "M" && c.Unit != "W" && c.Seconds <= want.Seconds && want.Seconds%c.Seconds == 0
		}
		if ok {
			cs = append(cs, cand{n, c})
		}
	}
	if len(cs) == 0 {
		return ""
	}
	sort.SliceStable(cs, func(i, j int) bool { return cs[i].Seconds > cs[j].Seconds })
	return cs[0].tf
}

func floorDiv(a, b int64) int64 {
	q := a / b
	if (a%b != 0) && ((a < 0) != (b < 0)) {
		q--
	}
	return q
}

// Chart is a candle reply (GET /api/candles): the resolved symbol, the timeframe, which
// source served it, the bars, and plain-English notes about fallbacks or delays.
type Chart struct {
	Symbol   string   `json:"symbol"`
	Tf       string   `json:"tf"`
	Provider string   `json:"provider"`
	Candles  []Candle `json:"candles"`
	Notes    []string `json:"notes"`
	// Reached is whether the symbol's first bar is among Candles: the source ran out of bars before it
	// had as many as were asked for. False says nothing: a source that sends a fixed number of bars at
	// most, or doesn't say where it ends, leaves it so.
	Reached bool `json:"reached,omitempty"`
	// Short is whether the source has older bars than Candles that were asked for and couldn't be had just now
	// (Yahoo's days before Nasdaq's ten years while Yahoo failed or rested): asking again later may bring them.
	Short bool `json:"short,omitempty"`
	// Limited is whether the source has older bars than Candles that it doesn't join to them, so asking again
	// soon won't bring them (Yahoo's days before Nasdaq's ten years that differ from Nasdaq's at the join).
	Limited bool `json:"limited,omitempty"`
	// Late is how many seconds past the end of their interval the bars may have prices from (Late).
	Late int64 `json:"late,omitempty"`
	// Freshness is how current the bars are, from the serving source's declaration. Left out when zero, so a
	// chart nobody said anything about reads as it did before.
	Freshness Freshness `json:"freshness,omitzero"`
}
