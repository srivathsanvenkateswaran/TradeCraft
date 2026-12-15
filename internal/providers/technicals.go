package providers

// The screener's technical columns, from a symbol's stored daily bars: RSI 14, the simple and exponential
// averages of 20, 50 and 200 days with the price's distance from each, MACD 12, 26, 9, and TradingView's
// technical rating. The rating follows TradingView's help ("Technical Ratings", read 2026-12-16): the 15
// averages and filters vote buy when below the price and sell when above (Ichimoku by its own rule); each
// oscillator votes by its rule; a group's rating is its buys less its sells over its votes, and the rating is
// the mean of the two groups', from -1 (strong sell) to 1 (strong buy). Stochastic RSI and Bull Bear Power,
// whose rules need a trend the help doesn't define, aren't among the oscillators' votes: ratingLeavesOut.

import (
	"math"
	"strconv"

	"tradecraft/internal/series"
	"tradecraft/internal/ta"
)

// Technicals is the technical columns of bars (daily, oldest first) by column id. A column that needs more bars
// than there are is left out.
func Technicals(bars []series.Candle) map[string]float64 {
	out := map[string]float64{}
	n := len(bars)
	if n < 2 {
		return out
	}
	closes := ta.Source(bars, "close")
	price := closes[n-1]
	last := func(v []float64) (float64, bool) {
		if len(v) == 0 || math.IsNaN(v[len(v)-1]) || math.IsInf(v[len(v)-1], 0) {
			return 0, false
		}
		return v[len(v)-1], true
	}
	prev := func(v []float64) (float64, bool) {
		if len(v) < 2 || math.IsNaN(v[len(v)-2]) {
			return 0, false
		}
		return v[len(v)-2], true
	}
	if v, ok := last(ta.RSI(closes, 14)); ok {
		out["rsi"] = v
	}
	for _, length := range []int{20, 50, 200} {
		l := strconv.Itoa(length)
		for kind, ma := range map[string][]float64{"sma": ta.SMA(closes, length), "ema": ta.EMA(closes, length)} {
			if v, ok := last(ma); ok && n >= length {
				out[kind+l] = v
				if v != 0 {
					out[kind+l+"_dist"] = (price - v) / v * 100
				}
			}
		}
	}
	m := ta.MACD(closes, 12, 26, 9)
	if v, ok := last(m.MACD); ok {
		out["macd"] = v
	}
	if v, ok := last(m.Signal); ok {
		out["macd_signal"] = v
	}

	// The averages' votes.
	var maBuy, maSell, maN int
	vote := func(v float64, ok bool) {
		if !ok {
			return
		}
		maN++
		switch {
		case v < price:
			maBuy++
		case v > price:
			maSell++
		}
	}
	for _, length := range []int{10, 20, 30, 50, 100, 200} {
		if n >= length {
			vote(last(ta.SMA(closes, length)))
			vote(last(ta.EMA(closes, length)))
		}
	}
	if n >= 20 {
		vote(last(ta.VWMA(closes, ta.Source(bars, "volume"), 20)))
	}
	if n >= 9 {
		vote(last(ta.HMA(closes, 9)))
	}
	if c, b, a, bb, ok := ichimokuNow(bars); ok {
		maN++
		switch ichimokuVote(price, c, b, a, bb) {
		case 1:
			maBuy++
		case -1:
			maSell++
		}
	}

	// The oscillators' votes: 1 buy, -1 sell, 0 neutral; ok false when there are too few bars.
	var oscBuy, oscSell, oscN int
	osc := func(v int, ok bool) {
		if !ok {
			return
		}
		oscN++
		if v > 0 {
			oscBuy++
		} else if v < 0 {
			oscSell++
		}
	}
	rising := func(v []float64) (now float64, up, down, ok bool) {
		a, ok1 := last(v)
		b, ok2 := prev(v)
		return a, a > b, a < b, ok1 && ok2
	}
	// RSI 14: buy under 30 and rising, sell over 70 and falling.
	if v, up, down, ok := rising(ta.RSI(closes, 14)); ok {
		osc(pick(v < 30 && up, v > 70 && down), true)
	}
	// Stochastic 14, 3, 3: buy with both lines under 20 and %K over %D, sell over 80 and under.
	if r, err := ta.Compute("stoch", bars, map[string]any{"k": 14, "smoothK": 3, "d": 3}); err == nil {
		k, ok1 := last(r.Get("k"))
		d, ok2 := last(r.Get("d"))
		osc(pick(k < 20 && d < 20 && k > d, k > 80 && d > 80 && k < d), ok1 && ok2)
	}
	// CCI 20: buy under -100 and rising, sell over 100 and falling.
	if r, err := ta.Compute("cci", bars, map[string]any{"length": 20}); err == nil {
		v, up, down, ok := rising(r.Get("value"))
		osc(pick(v < -100 && up, v > 100 && down), ok)
	}
	// ADX 14.
	dmi := ta.DMI(bars, 14, 14)
	if adx, ok := last(dmi.ADX); ok {
		was, ok0 := prev(dmi.ADX)
		p, ok1 := last(dmi.Plus)
		mi, ok2 := last(dmi.Minus)
		osc(adxVote(adx, was, p, mi), ok0 && ok1 && ok2)
	}
	// Awesome Oscillator.
	if r, err := ta.Compute("ao", bars, nil); err == nil {
		v := r.Get("value")
		if len(v) >= 3 && !math.IsNaN(v[len(v)-3]) {
			osc(aoVote(v[len(v)-3:]), true)
		}
	}
	// Momentum 10: buy rising, sell falling.
	if n > 11 {
		mom := make([]float64, n)
		for i := range mom {
			mom[i] = math.NaN()
			if i >= 10 {
				mom[i] = closes[i] - closes[i-10]
			}
		}
		_, up, down, ok := rising(mom)
		osc(pick(up, down), ok)
	}
	// MACD: buy with the line over its signal, sell under.
	if a, ok1 := last(m.MACD); ok1 {
		s, ok2 := last(m.Signal)
		osc(pick(a > s, a < s), ok2)
	}
	// Williams %R 14: buy under -80 and rising, sell over -20 and falling.
	if r, err := ta.Compute("willr", bars, map[string]any{"length": 14}); err == nil {
		v, up, down, ok := rising(r.Get("value"))
		osc(pick(v < -80 && up, v > -20 && down), ok)
	}
	// Ultimate Oscillator 7, 14, 28: buy over 70, sell under 30.
	if r, err := ta.Compute("uo", bars, nil); err == nil {
		v, ok := last(r.Get("value"))
		osc(pick(v > 70, v < 30), ok)
	}

	if maN > 0 && oscN > 0 {
		ma := float64(maBuy-maSell) / float64(maN)
		o := float64(oscBuy-oscSell) / float64(oscN)
		out["rating"] = (ma + o) / 2
		out["rating_ma"], out["rating_osc"] = ma, o
	}
	return out
}

// pick is a vote: 1 for buy, -1 for sell, 0 for neither.
func pick(buy, sell bool) int {
	switch {
	case buy:
		return 1
	case sell:
		return -1
	}
	return 0
}

// ratingLeavesOut is what the technical rating doesn't count of TradingView's, as its column says.
const ratingLeavesOut = "Without Stochastic RSI and Bull Bear Power, whose rules need a trend TradingView's help doesn't define"

// adxVote is ADX's: buy with +DI over -DI, ADX over 20 and rising; sell with +DI under -DI, ADX over 20 and
// falling.
func adxVote(adx, was, plus, minus float64) int {
	return pick(plus > minus && adx > 20 && adx > was, plus < minus && adx > 20 && adx < was)
}

// aoVote is the Awesome Oscillator's on its last three values: buy as it crosses over 0, or with a saucer above
// it (two bars over 0, the one before last lower than the one before it, the last higher); sell the other way.
func aoVote(v []float64) int {
	a, b, c := v[len(v)-3], v[len(v)-2], v[len(v)-1]
	return pick(b < 0 && c > 0 || b > 0 && c > 0 && b < a && c > b, b > 0 && c < 0 || b < 0 && c < 0 && b > a && c < b)
}

// ichimokuVote is the Ichimoku Cloud's: buy with span A over span B, the base line over span A, the conversion
// line over the base line and the price over the conversion line; sell with each the other way.
func ichimokuVote(price, conversion, base, spanA, spanB float64) int {
	return pick(spanA > spanB && base > spanA && conversion > base && price > conversion,
		spanA < spanB && base < spanA && conversion < base && price < conversion)
}

// ichimokuNow is the Ichimoku Cloud's lines (9, 26, 52) as worked out from the last bar: the conversion and base
// lines, and the leading spans before they are drawn 26 bars ahead, which is what TradingView's rating compares.
func ichimokuNow(bars []series.Candle) (conversion, base, spanA, spanB float64, ok bool) {
	n := len(bars)
	if n < 52 {
		return 0, 0, 0, 0, false
	}
	hi, lo := ta.Source(bars, "high"), ta.Source(bars, "low")
	mid := func(k int) float64 { return (ta.Highest(hi, k)[n-1] + ta.Lowest(lo, k)[n-1]) / 2 }
	conversion, base, spanB = mid(9), mid(26), mid(52)
	spanA = (conversion + base) / 2
	ok = !math.IsNaN(conversion) && !math.IsNaN(base) && !math.IsNaN(spanB)
	return conversion, base, spanA, spanB, ok
}
