package alerts

import (
	"cmp"
	"fmt"
	"math"
	"slices"
	"strings"
	"time"

	"tradecraft/internal/backtest"
	"tradecraft/internal/series"
	"tradecraft/internal/ta"
)

// MinBars is the fewest bars an alert or a scan loads: what they all loaded before they asked their indicators.
const MinBars = 400

// Needs is what the indicators of an alert's conditions, or a scan's rules, need of one symbol's bars.
type Needs struct {
	step   int64
	symbol string             // whose bars, for where their periods begin
	by     map[string]ta.Need // by the indicator's name in indicators
}

// NeedsOf is what the indicators that rules use need of symbol's bars of timeframe tf. An indicator that isn't
// known needs nothing: checking the rule says what is wrong with it.
func NeedsOf(indicators any, rules []any, symbol, tf string) Needs {
	t, _ := series.ParseTf(tf)
	n := Needs{step: t.Seconds, symbol: symbol, by: map[string]ta.Need{}}
	if !backtest.IsObject(indicators) {
		return n
	}
	for _, r := range rules {
		for _, key := range usedBy(r) {
			if _, done := n.by[key]; done {
				continue
			}
			spec := backtest.Prop(indicators, key)
			if !backtest.IsObject(spec) {
				continue
			}
			params, _ := backtest.Plain(backtest.Prop(spec, "params")).(map[string]any)
			if need, ok := ta.NeedOf(backtest.String(backtest.Prop(spec, "id")), params, n.step); ok {
				n.by[key] = need
			}
		}
	}
	return n
}

// usedBy is the names of the indicators that a rule's operands are.
func usedBy(rule any) []string {
	if backtest.IsNullish(rule) {
		return nil
	}
	var out []string
	for _, side := range []string{"left", "right"} {
		v, ok := backtest.Prop(rule, side).(string)
		if !ok {
			continue
		}
		if key, _, _ := strings.Cut(v, "."); key != "" && !slices.Contains(out, key) {
			out = append(out, key)
		}
	}
	return out
}

// Of is n for the bars of symbol as their source names it ("BINANCE:BTCUSDT" for "BTCUSDT"), "" for the one
// that n was made for.
func (n Needs) Of(symbol string) Needs {
	if symbol != "" {
		n.symbol = symbol
	}
	return n
}

// Load is how many of the newest bars to ask for at now: at least MinBars, and what every indicator needs.
func (n Needs) Load(now time.Time) int {
	most := MinBars
	for _, need := range n.by {
		most = max(most, need.Load(n.step, now.Unix()))
	}
	return min(most, series.MaxBars)
}

// settled is whether bars give every indicator the value on bar i that a chart with a long history has there.
// first says that the source has no bars before them.
func (n Needs) settled(bars []series.Candle, i int, first bool) bool {
	for _, need := range n.by {
		need.Symbol = n.symbol
		if !need.Covers(bars, i, first) || !first && i+1 < need.Warm {
			return false
		}
	}
	return true
}

// Short says why the bars give one of rule's indicators no value, or not the right one, on bar i: "" when they
// do. A cross needs the bar before i too. first says that the source has no bars before them.
func (n Needs) Short(rule any, bars []series.Candle, i int, first bool, tf string) string {
	at := []int{i}
	if op, _ := backtest.Prop(rule, "op").(string); strings.HasPrefix(op, "crosses") && i > 0 {
		at = append(at, i-1)
	}
	for _, key := range usedBy(rule) {
		need, ok := n.by[key]
		if !ok {
			continue
		}
		need.Symbol = n.symbol
		for _, k := range at {
			if !need.Covers(bars, k, first) || !first && k+1 < need.Least {
				return fmt.Sprintf("Too few bars for %s: the source gives %d bars of %s, and they don't reach back as far as its value needs", need.Name, len(bars), tf)
			}
		}
	}
	return ""
}

// kept is a symbol and timeframe's bars, kept from one check to the next so that a check asks only for the
// newest.
type kept struct {
	id     string // the symbol as the source names it
	bars   []series.Candle
	first  bool      // the source has no bars before bars[0]
	short  bool      // the last full load got fewer bars than it asked for, and the source didn't say why
	loaded time.Time // when the last full load was
	asked  time.Time // when the source was last asked and answered: newer bars opened after it, or were forming
}

// retryShort is how long a source that gave fewer bars than were asked for is left before it is asked again for
// all of them. Meanwhile the newest bars it gives are added to those kept, so that they reach further back.
const retryShort = time.Hour

// overlap is how many kept bars a request for the newest asks for again. The last two may have changed (one was
// forming, and a source may still correct the one before it); the others are checked, and when the source
// changed them, as after a share split, everything is loaded again.
const overlap = 5

// poll is how many of the newest bars to ask for so that they join on to k's at now, 0 when a full load is
// cheaper or k has none. It counts the bars that can have opened since the source was last asked, and not since
// the last bar kept, which a market that is shut for the night or the weekend leaves far behind.
func (k *kept) poll(step int64, now time.Time, want int) int {
	if k == nil || len(k.bars) < overlap || step <= 0 {
		return 0
	}
	gap := max(0, int64(now.Sub(k.asked)/time.Second)/step+1)
	n := int(min(gap, series.MaxBars)) + overlap
	if n > 100 && n > want/2 {
		return 0
	}
	return (n + 9) / 10 * 10 // shared by every check of the next bars
}

// join adds newer, the source's newest bars, to k's, and says whether they join on: they begin among k's bars,
// and those of k's they have too have the same prices, but for the last two.
func (k *kept) join(newer []series.Candle) bool {
	if len(newer) == 0 || len(k.bars) == 0 {
		return false
	}
	j, found := slices.BinarySearchFunc(k.bars, newer[0].Time, func(c series.Candle, t int64) int { return cmp.Compare(c.Time, t) })
	if !found {
		return false
	}
	end := len(k.bars) - 2
	if j+len(newer) < len(k.bars) || newer[len(newer)-1].Time < k.bars[len(k.bars)-1].Time {
		return false // the source is behind what it gave before
	}
	for m := j; m < end; m++ {
		if !samePrices(newer[m-j], k.bars[m]) {
			return false
		}
	}
	k.bars = append(k.bars[:j:j], newer...)
	return true
}

// trim keeps the newest most of k's bars.
func (k *kept) trim(most int) {
	if len(k.bars) > most {
		k.bars = slices.Clone(k.bars[len(k.bars)-most:])
		k.first = false
	}
}

// samePrices is whether a and b are one bar with the same prices, a NaN the same as a NaN. Volume isn't compared:
// a source may add late trades to it, and the newer bar takes the kept one's place anyway. A split changes the
// prices.
func samePrices(a, b series.Candle) bool {
	eq := func(x, y float64) bool { return x == y || math.IsNaN(x) && math.IsNaN(y) }
	return a.Time == b.Time && eq(a.Open, b.Open) && eq(a.High, b.High) && eq(a.Low, b.Low) && eq(a.Close, b.Close)
}
