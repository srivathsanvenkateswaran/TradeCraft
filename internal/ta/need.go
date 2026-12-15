package ta

import (
	"math"
	"strings"

	"tradecraft/internal/series"
)

// Need is the bars an indicator has to be given for its value on a bar to be the one that a chart with a long
// history shows there.
type Need struct {
	// Name is the indicator's.
	Name string
	// Warm is how many bars before that bar it takes for the value to settle. With fewer there is a value, a
	// little off, and a chart with as few bars has the same.
	Warm int
	// Least is how many bars it takes to have a value at all, about: the sum of its lengths.
	Least int
	// Period is what it begins anew with ("day", "week", "month" or "year"), "" for nothing. It needs every bar
	// of the period that the bar is in, and of the Before periods before that one.
	Period string
	Before int
	// From is the time it counts from (a VWAP's anchor), 0 for none.
	From int64
	// Symbol is whose bars they are, for where its periods begin. The caller sets it.
	Symbol string

	step int64 // the bars' interval in seconds
}

const (
	// settle is how many times its length an average takes to forget the bars it began with: what is left of
	// them after 14 lengths is a millionth in an RMA, the slowest one.
	settle = 15
	// firstLoad is what a chart loads at first. An indicator that counts from the first bar there is, such as
	// On Balance Volume, has another value with every other number of bars.
	firstLoad = 3000
)

// inWindow are the indicators whose value comes from the bars within their lengths and no others, so that they
// need no more.
var inWindow = setOf("sma", "wma", "vwma", "alma", "lsma", "bb", "bbpb", "bbw", "bbtrend", "donchian", "envelope", "stdev", "hv",
	"stoch", "cci", "willr", "roc", "mom", "mfi", "cmo", "rci", "ao", "uo", "coppock", "kst", "aroon", "vortex", "chop",
	"trendstrength", "ichimoku", "pivotshl", "volume", "cmf", "eom")

// counted are those that count from the first bar, or that a price long ago may still hold where they are.
var counted = setOf("obv", "ad", "pvt", "markov", "psar", "supertrend", "vstop", "zigzag")

// fixed is the length of those that have one which isn't an input.
var fixed = map[string]int{"ribbon": 200, "guppy": 60, "ao": 34, "chopzone": 34, "netvol": 1}

// notLengths are the built-in indicators' whole numbers that don't count bars.
var notLengths = map[string]bool{"annual": true, "divisor": true, "rows": true, "width": true, "valueArea": true}

func setOf(ids ...string) map[string]bool {
	out := map[string]bool{}
	for _, id := range ids {
		out[id] = true
	}
	return out
}

// CountsBars is whether in, of a built-in indicator, is a number of bars.
func (in Input) CountsBars() bool { return in.Type == "int" && !notLengths[in.Key] }

// NeedOf is what indicator id needs with these params on bars of step seconds. ok is false for an unknown id.
func NeedOf(id string, params map[string]any, step int64) (n Need, ok bool) {
	d, ok := Get(id)
	if !ok {
		return Need{}, false
	}
	p := defaultsOf(d)
	for k, v := range params {
		if v != nil {
			p[k] = v
		}
	}
	n.Name, n.Least, n.step = d.Name, fixed[id], step
	for _, in := range d.Inputs {
		if v := p.Float(in.Key); in.CountsBars() && v > 0 {
			n.Least = min(n.Least+int(min(v, series.MaxBars)), series.MaxBars)
		}
	}
	switch {
	case strings.HasPrefix(id, "custom:"):
		n.Warm, n.Least = max(firstLoad, n.Least*settle), 0 // its numbers can mean anything
	case counted[id]:
		n.Warm = max(firstLoad, n.Least*settle)
	case inWindow[id]:
		n.Warm = n.Least
	default:
		n.Warm = n.Least * settle
	}
	switch id {
	case "vwap", "twap":
		if n.Period = p.String("anchor"); n.Period == "" {
			n.Period = "day"
		}
	case "pdhl":
		n.Period, n.Before = p.String("period"), 1
	case "pivots":
		if n.Period, n.Before = p.String("period"), 1; n.Period == "auto" {
			n.Period = autoPivots(step)
		}
	case "svp":
		n.Period = ProfilePeriod(p.String("period"), step)
	case "avwap":
		if n.From = clock(p.Float("anchor")); n.From == 0 {
			n.Warm = 150
		}
	case "frvp":
		if n.From = clock(p.Float("from")); n.From == 0 {
			n.Warm = 150
		}
		if to := clock(p.Float("to")); to != 0 {
			n.From = min(n.From, to)
		}
	}
	return n, true
}

// clock is an input's time, 0 when it has none.
func clock(v float64) int64 {
	if math.IsNaN(v) || math.Abs(v) > 1<<52 {
		return 0
	}
	return int64(v)
}

// autoPivots is the period that "auto" pivots go by on bars of step seconds, as pivotsOf has it
// (TestTheNeedOfAutoPivots).
func autoPivots(step int64) string {
	switch {
	case step <= 900:
		return "day"
	case step < 86400:
		return "week"
	case step < 7*86400:
		return "month"
	}
	return "year"
}

// longest is how long a period can be, in seconds.
var longest = map[string]int64{"day": 86400, "week": 7 * 86400, "month": 31 * 86400, "year": 366 * 86400}

// Load is how many of the newest bars, of step seconds, to ask a source for at the time now: two whole periods
// before the one of now, and the bars it takes to settle. A market that isn't always open has as many bars in
// a longer time.
func (n Need) Load(step, now int64) int {
	const more = 3 // the forming bar, the one that closed before it, and the one that a cross compares it with
	bars := int64(n.Warm)
	if step > 0 {
		if l := longest[n.Period]; l > 0 {
			bars = max(bars, 3*l/step)
		}
		if n.From > 0 && now > n.From {
			bars = max(bars, (now-n.From)/step)
		}
	}
	return int(min(bars+more, series.MaxBars))
}

// Covers is whether bars begin early enough for the value on bar i. first says that the source has no bars
// before them, so that there is nothing more to know. It doesn't ask for the Warm bars.
func (n Need) Covers(bars []series.Candle, i int, first bool) bool {
	if first || i < 0 || i >= len(bars) {
		return true
	}
	if n.From > 0 && bars[0].Time > n.From && bars[i].Time >= n.From {
		return false
	}
	if n.Period == "" {
		return true
	}
	period, opens := n.periods(bars)
	for k, left := period(bars[i].Time), n.Before; ; left-- {
		for i >= 0 && period(bars[i].Time) == k {
			i--
		}
		if i < 0 {
			return left == 0 && opens(bars[0].Time)
		}
		if left == 0 {
			return true
		}
		k = period(bars[i].Time)
	}
}

// periods is how Covers asks where a period of n's bars begins: the number of the one a bar at t is in, which
// is what the indicators themselves go by, and whether a bar at t is the first that its period can have. Its
// days are UTC's, as the indicators' are; when they go by the exchange's trading day, so does this, with
// n.Symbol and n.step.
func (n Need) periods(_ []series.Candle) (period func(t int64) int64, opens func(t int64) bool) {
	per := n.Period
	period = func(t int64) int64 { return periodNum(t, per) }
	return period, func(t int64) bool { return period(t-1) != period(t) }
}
