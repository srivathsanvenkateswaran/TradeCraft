package ta

import (
	"math"

	"tradecraft/internal/series"
)

// MACDResult is ta.macd's result.
type MACDResult struct {
	MACD, Signal, Hist []float64
	Colors             []string // histogram colours: bright while growing, pale while shrinking
}

// MACD is the MACD line (fast EMA minus slow EMA), its signal EMA and the histogram between them.
func MACD(src []float64, fast, slow, signal int) MACDResult {
	f, sl := EMA(src, fast), EMA(src, slow)
	macd := make([]float64, len(f))
	for i, v := range f {
		macd[i] = v - sl[i]
	}
	sig := EMA(macd, signal)
	hist := make([]float64, len(macd))
	for i, v := range macd {
		hist[i] = v - sig[i]
	}
	colors := make([]string, len(hist))
	for i, v := range hist {
		prev := 0.0
		if i > 0 {
			prev = hist[i-1]
		}
		switch {
		case v >= 0 && v >= prev:
			colors[i] = "#26a69a"
		case v >= 0:
			colors[i] = "#b2dfdb"
		case v <= prev:
			colors[i] = "#ef5350"
		default:
			colors[i] = "#ffcdd2"
		}
	}
	return MACDResult{MACD: macd, Signal: sig, Hist: hist, Colors: colors}
}

// DMIResult is ta.dmi's result.
type DMIResult struct{ Plus, Minus, ADX []float64 }

// DMI is the directional movement index: +DI, -DI and ADX.
func DMI(bars []series.Candle, diLen, adxLen int) DMIResult {
	t := TR(bars)
	n := len(bars)
	plusDM, minusDM, trIn := make([]float64, n), make([]float64, n), make([]float64, n)
	for i, b := range bars {
		if i == 0 {
			plusDM[i], minusDM[i], trIn[i] = nan, nan, nan
			continue
		}
		up, down := b.High-bars[i-1].High, bars[i-1].Low-b.Low
		if up > down && up > 0 {
			plusDM[i] = up
		}
		if down > up && down > 0 {
			minusDM[i] = down
		}
		trIn[i] = t[i]
	}
	trur := RMA(trIn, diLen)
	plus, minus := RMA(plusDM, diLen), RMA(minusDM, diLen)
	dx := make([]float64, n)
	for i := range plus {
		plus[i] = (100 * plus[i]) / trur[i]
		minus[i] = (100 * minus[i]) / trur[i]
		s := plus[i] + minus[i]
		if s == 0 {
			s = 1
		}
		dx[i] = math.Abs(plus[i]-minus[i]) / s
	}
	adx := RMA(dx, adxLen)
	for i, v := range adx {
		adx[i] = 100 * v
	}
	return DMIResult{Plus: plus, Minus: minus, ADX: adx}
}

// PSAR is the parabolic stop and reverse (ta.sar). It starts on the second bar: up when that bar closed higher,
// from the first bar's low, else down from its high. The stop is tested against the bar as it was computed, and
// only then kept out of the range of the two bars before, also on the bar the trend turned. A bar without a price
// is passed over.
func PSAR(bars []series.Candle, start, inc, maxAF float64) []float64 {
	return overPriced(bars, 1, func(bars []series.Candle) [][]float64 { return [][]float64{psar(bars, start, inc, maxAF)} })[0]
}

func psar(bars []series.Candle, start, inc, maxAF float64) []float64 {
	out := nans(len(bars))
	if len(bars) < 2 {
		return out
	}
	up := bars[1].Close > bars[0].Close
	af := start
	ep, sar := bars[1].Low, bars[0].High
	if up {
		ep, sar = bars[1].High, bars[0].Low
	}
	for i := 1; i < len(bars); i++ {
		b, p := bars[i], bars[i-1]
		pp := p
		if i > 1 {
			pp = bars[i-2]
		}
		sar = sar + float64(af*(ep-sar))
		switch {
		case up && sar > b.Low:
			up, sar, ep, af = false, jsMax(b.High, ep), b.Low, start
		case !up && sar < b.High:
			up, sar, ep, af = true, jsMin(b.Low, ep), b.High, start
		case up && b.High > ep:
			ep, af = b.High, jsMin(af+inc, maxAF)
		case !up && b.Low < ep:
			ep, af = b.Low, jsMin(af+inc, maxAF)
		}
		if up {
			sar = jsMin(jsMin(sar, p.Low), pp.Low)
		} else {
			sar = jsMax(jsMax(sar, p.High), pp.High)
		}
		out[i] = sar
	}
	return out
}

// SupertrendResult is ta.supertrend's result: the line and its direction (-1 up trend, 1 down trend).
type SupertrendResult struct{ St, Dir []float64 }

// Supertrend is the ATR band that flips sides when the close crosses it.
func Supertrend(bars []series.Candle, factor float64, atrLen int) SupertrendResult {
	a := ATR(bars, atrLen)
	st, dir := nans(len(bars)), nans(len(bars))
	prevUpper, prevLower, prevSt := nan, nan, nan
	for i, b := range bars {
		mid := (b.High + b.Low) / 2
		if !isNum(a[i]) {
			continue
		}
		upper, lower := mid+float64(factor*a[i]), mid-float64(factor*a[i])
		prevClose := nan
		if i > 0 {
			prevClose = bars[i-1].Close
		}
		if isNum(prevLower) && !(lower > prevLower || prevClose < prevLower) {
			lower = prevLower
		}
		if isNum(prevUpper) && !(upper < prevUpper || prevClose > prevUpper) {
			upper = prevUpper
		}
		var d float64
		switch {
		case !isNum(prevSt):
			d = 1
		case prevSt == prevUpper:
			d = 1
			if b.Close > upper {
				d = -1
			}
		default:
			d = -1
			if b.Close < lower {
				d = 1
			}
		}
		if d == -1 {
			st[i] = lower
		} else {
			st[i] = upper
		}
		dir[i] = d
		prevUpper, prevLower, prevSt = upper, lower, st[i]
	}
	return SupertrendResult{St: st, Dir: dir}
}

// vstopOf is the Volatility Stop: a trailing stop that rides the best close of the trend minus a multiple
// of ATR, and flips (restarting from the closing price) when the close crosses it. While ATR is still
// warming up it uses the raw true range.
func vstopOf(bars []series.Candle, length int, factor float64) (up, down []float64) {
	a, t := ATR(bars, length), TR(bars)
	up, down = nans(len(bars)), nans(len(bars))
	hi, lo, stop := nan, nan, nan
	uptrend := true
	for i, b := range bars {
		m := t[i]
		if isNum(a[i]) {
			m = a[i] * factor
		}
		if i > 0 {
			hi, lo = jsMax(hi, b.Close), jsMin(lo, b.Close)
		} else {
			hi, lo = b.Close, b.Close
		}
		switch {
		case !isNum(stop):
			stop = b.Close
		case uptrend:
			stop = jsMax(stop, hi-m)
		default:
			stop = jsMin(stop, lo+m)
		}
		was := uptrend
		uptrend = b.Close-stop >= 0
		if uptrend != was {
			hi, lo = b.Close, b.Close
			if uptrend {
				stop = hi - m
			} else {
				stop = lo + m
			}
		}
		if uptrend {
			up[i] = stop
		} else {
			down[i] = stop
		}
	}
	return up, down
}

// zigzagOf draws straight legs between pivots, as TradingView's help page describes it. A bar is a pivot high
// when its high is over those of the legs bars before it and not under those of the legs bars after it, legs being
// half of depth and at least 2; a pivot low is the mirror of it. The first point is the first pivot. After it an
// opposite pivot adds a point when it is deviation percent away from the last one, a pivot of the same kind moves
// the last point when it goes further, and any other is passed over.
//
// With project, projected is the leg from the last point to a pivot the bars after it haven't confirmed yet.
// Before that the last point goes when the price went beyond it without turning deviation percent first (within
// one bar nobody knows which came first, and the point goes).
func zigzagOf(bars []series.Candle, deviation, depth float64, project bool) (value, projected []float64) {
	n := len(bars)
	value, projected = nans(n), nans(n)
	if h := math.Floor(depth / 2); h >= float64(n) {
		return value, projected
	}
	legs := 2
	if h := math.Floor(depth / 2); h > 2 {
		legs = int(h)
	}
	type point struct {
		i     int
		price float64
		dir   float64 // 1 a high, -1 a low
	}
	// side is bar i's high, or its low with the sign turned, so that further out is always more.
	highs, lows := make([]float64, n), make([]float64, n)
	for i := range bars {
		highs[i], lows[i] = bars[i].High, -bars[i].Low
	}
	sides := func(dir float64) []float64 {
		if dir > 0 {
			return highs
		}
		return lows
	}
	side := func(i int, dir float64) float64 { return sides(dir)[i] }
	// pivot is whether bar c is a pivot, as far as the bars there are say.
	pivot := func(c int, dir float64) bool {
		if c < legs {
			return false
		}
		s := sides(dir)
		x := s[c]
		for _, v := range s[c-legs : c] {
			if !(v < x) {
				return false
			}
		}
		for _, v := range s[c+1 : min(c+1+legs, n)] {
			if !(v <= x) {
				return false
			}
		}
		return true
	}
	// turned is whether v (a side) is an opposite point deviation percent away from p.
	turned := func(p point, v float64) bool {
		price := float64(-p.dir * v)
		return p.dir*(price-p.price) < 0 && 100*math.Abs(price-p.price)/math.Abs(p.price) >= deviation
	}
	var points []point
	for c := legs; c+legs < n; c++ {
		for _, dir := range []float64{1, -1} {
			if !pivot(c, dir) {
				continue
			}
			p := point{c, float64(dir * side(c, dir)), dir}
			if len(points) == 0 {
				points = append(points, p)
				continue
			}
			last := &points[len(points)-1]
			if last.dir == dir {
				if dir*(p.price-last.price) > 0 {
					*last = p
				}
			} else if turned(*last, side(c, dir)) {
				points = append(points, p)
			}
		}
	}
	draw := func(out []float64, a, b point) {
		for i := a.i; i < b.i; i++ {
			out[i] = a.price + ((b.price-a.price)*float64(i-a.i))/float64(b.i-a.i)
		}
		out[b.i] = b.price
	}
	var next *point
	if project && len(points) > 0 {
		last := points[len(points)-1]
		for i := last.i + 1; i < n; i++ {
			if side(i, last.dir) > last.dir*last.price {
				points = points[:len(points)-1]
				break
			}
			if turned(last, side(i, -last.dir)) {
				break
			}
		}
	}
	if project && len(points) > 0 {
		last := points[len(points)-1]
		best := math.Inf(-1)
		for c := last.i + 1; c < n; c++ {
			if x := side(c, -last.dir); x > best && turned(last, x) && pivot(c, -last.dir) {
				best, next = x, &point{c, float64(-last.dir * x), -last.dir}
			}
		}
	}
	for k, p := range points {
		if k > 0 {
			draw(value, points[k-1], p)
		} else {
			value[p.i] = p.price
		}
	}
	if next != nil {
		draw(projected, points[len(points)-1], *next)
	}
	return value, projected
}

// pivotKeys are Pivot Points Standard's levels, which is the order pivotLevelsOf gives them in.
var pivotKeys = [...]string{"p", "r1", "s1", "r2", "s2", "r3", "s3", "r4", "s4", "r5", "s5"}

// pivotLevelsOf are the levels a period of open o, high h, low l and close c makes for the next one, which opens
// at open, by the formulas on TradingView's help page. A level the type doesn't have is NaN.
func pivotLevelsOf(typ string, o, h, l, c, open float64) [len(pivotKeys)]float64 {
	r, p := h-l, (h+l+c)/3
	// around is p, and each distance over and under mid.
	around := func(p, mid, d1, d2, d3, d4 float64) [len(pivotKeys)]float64 {
		return [...]float64{p, mid + d1, mid - d1, mid + d2, mid - d2, mid + d3, mid - d3, mid + d4, mid - d4, nan, nan}
	}
	switch typ {
	case "Fibonacci":
		return around(p, p, float64(0.382*r), float64(0.618*r), r, nan)
	case "Classic":
		v := around(p, p, nan, r, float64(2*r), float64(3*r))
		v[1], v[2] = float64(2*p)-l, float64(2*p)-h
		return v
	case "Camarilla":
		k := float64(1.1 * r)
		v := around(p, c, k/12, k/6, k/4, k/2)
		v[9] = h / l * c
		v[10] = c - (v[9] - c)
		return v
	case "Woodie":
		p = (h + l + float64(2*open)) / 4
		r3, s3 := h+float64(2*(p-l)), l-float64(2*(h-p))
		return [...]float64{p, float64(2*p) - l, float64(2*p) - h, p + r, p - r, r3, s3, r3 + r, s3 - r, nan, nan}
	case "DM":
		x := float64(2*l) + h + c
		if o == c {
			x = h + l + float64(2*c)
		} else if c > o {
			x = float64(2*h) + l + c
		}
		return [...]float64{x / 4, x/2 - l, x/2 - h, nan, nan, nan, nan, nan, nan, nan, nan}
	}
	return [...]float64{
		p, float64(2*p) - l, float64(2*p) - h, p + r, p - r,
		float64(2*p) + (h - float64(2*l)), float64(2*p) - (float64(2*h) - l),
		float64(3*p) + (h - float64(3*l)), float64(3*p) - (float64(3*h) - l),
		float64(4*p) + (h - float64(4*l)), float64(4*p) - (float64(4*h) - l),
	}
}

// pivotsOf is Pivot Points Standard: each period's levels come from the period before it. The automatic period
// is the one TradingView's help page gives for the chart's interval. The first period counts only when the first
// bar opens it: the bars before the history may have had its high or low. step is the chart's interval in seconds.
// A period has its regular sessions' prices alone: the help page's "Use daily-based values", which is on unless a
// person turns it off, leaves pre- and post-market prices out.
func pivotsOf(bars []series.Candle, typ, period string, step int64, on On) *Result {
	per := period
	if per == "auto" {
		switch {
		case step <= 900:
			per = "day"
		case step < 20*3600: // a day in which the clocks change may have 23 hours
			per = "week"
		default:
			per = "month"
		}
	}
	n := len(bars)
	var out [len(pivotKeys)][]float64
	for k := range out {
		out[k] = nans(n)
	}
	breaks := make([]bool, n)
	type ohlc struct {
		o, h, l, c float64
		any, whole bool
	}
	var cur, prev ohlc
	days := daysOf(bars, on)
	var key int64
	var levels [len(pivotKeys)]float64
	for i, b := range bars {
		k := days.period(b.Time, per)
		fresh := i == 0 || k != key
		if fresh {
			if cur.any {
				prev = cur
			}
			key, cur = k, ohlc{whole: i > 0 || days.opens(b.Time, per)}
			breaks[i] = true
		}
		if priced(b) && days.regular(b.Time) {
			if !cur.any {
				cur.o, cur.h, cur.l, cur.any, fresh = b.Open, b.High, b.Low, true, true
			}
			cur.h, cur.l, cur.c = jsMax(cur.h, b.High), jsMin(cur.l, b.Low), b.Close
		}
		if !prev.any || !prev.whole {
			continue
		}
		if fresh {
			open := nan
			if cur.any {
				open = cur.o
			}
			levels = pivotLevelsOf(typ, prev.o, prev.h, prev.l, prev.c, open)
		}
		for j, v := range levels {
			out[j][i] = v
		}
	}
	r := NewResult()
	for j, k := range pivotKeys {
		r.Set(k, out[j])
	}
	r.Breaks = breaks
	return r
}

// overPriced runs calc, which returns n series, on the bars that have a price, and puts its values back on their
// bars with nothing on the others. An average that carries on from bar to bar would otherwise stay nothing from
// the first such bar on.
func overPriced(bars []series.Candle, n int, calc func([]series.Candle) [][]float64) [][]float64 {
	var at []int // the bars that have one, once one hasn't
	var kept []series.Candle
	for i, b := range bars {
		switch {
		case priced(b) && at != nil:
			at, kept = append(at, i), append(kept, b)
		case !priced(b) && at == nil:
			at = make([]int, i, len(bars))
			for j := range at {
				at[j] = j
			}
			kept = append(make([]series.Candle, 0, len(bars)), bars[:i]...)
		}
	}
	if at == nil {
		return calc(bars)
	}
	out := make([][]float64, n)
	for k, v := range calc(kept) {
		out[k] = nans(len(bars))
		for j, i := range at {
			out[k][i] = v[j]
		}
	}
	return out
}

// priced is whether a bar has all four prices.
func priced(b series.Candle) bool { return isNum(b.Open + b.High + b.Low + b.Close) }
