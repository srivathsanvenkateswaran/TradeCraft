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

// PSAR is the parabolic stop and reverse.
func PSAR(bars []series.Candle, start, inc, maxAF float64) []float64 {
	out := nans(len(bars))
	if len(bars) < 2 {
		return out
	}
	up := bars[1].Close >= bars[0].Close
	af := start
	ep, sar := bars[0].Low, bars[0].High
	if up {
		ep, sar = bars[0].High, bars[0].Low
	}
	for i := 1; i < len(bars); i++ {
		b, p := bars[i], bars[i-1]
		sar = sar + float64(af*(ep-sar))
		if up {
			pp := p.Low
			if i > 1 {
				pp = bars[i-2].Low
			}
			sar = jsMin(jsMin(sar, p.Low), pp)
			if b.Low < sar {
				up = false
				sar = ep
				ep = b.Low
				af = start
			} else if b.High > ep {
				ep = b.High
				af = jsMin(af+inc, maxAF)
			}
		} else {
			pp := p.High
			if i > 1 {
				pp = bars[i-2].High
			}
			sar = jsMax(jsMax(sar, p.High), pp)
			if b.High > sar {
				up = true
				sar = ep
				ep = b.High
				af = start
			} else if b.Low < ep {
				ep = b.Low
				af = jsMin(af+inc, maxAF)
			}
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

// zigzagOf follows the current leg's extreme and calls it a pivot once price has reversed `deviation`
// percent from it, provided the extreme is at least `depth` bars after the previous pivot. A move through
// the previous pivot's price before that happens means the pivot was not the end of its swing, so it
// moves to the new extreme. The line runs straight between pivots and the unconfirmed last leg ends at
// its latest extreme.
func zigzagOf(bars []series.Candle, deviation float64, depth float64) []float64 {
	n := len(bars)
	out := nans(n)
	dev := deviation / 100
	type pivot struct {
		i     int
		price float64
	}
	var piv []pivot // confirmed pivots, alternating high and low
	dir, ext, hiI, loI := 0, 0, 0, 0
	for i := 1; i < n; i++ {
		b := bars[i]
		if dir == 0 {
			if b.High > bars[hiI].High {
				hiI = i
			}
			if b.Low < bars[loI].Low {
				loI = i
			}
			if i > hiI && b.Low <= bars[hiI].High*(1-dev) {
				piv = append(piv, pivot{hiI, bars[hiI].High})
				dir, ext = -1, i
			} else if i > loI && b.High >= bars[loI].Low*(1+dev) {
				piv = append(piv, pivot{loI, bars[loI].Low})
				dir, ext = 1, i
			}
			continue
		}
		last := piv[len(piv)-1]
		if dir == 1 {
			if b.High > bars[ext].High {
				ext = i
			} else if b.Low <= bars[ext].High*(1-dev) && float64(ext-last.i) >= depth {
				piv = append(piv, pivot{ext, bars[ext].High})
				dir, ext = -1, i
			} else if b.Low < last.price {
				piv[len(piv)-1] = pivot{i, b.Low}
				ext = i
			}
		} else if b.Low < bars[ext].Low {
			ext = i
		} else if b.High >= bars[ext].Low*(1+dev) && float64(ext-last.i) >= depth {
			piv = append(piv, pivot{ext, bars[ext].Low})
			dir, ext = 1, i
		} else if b.High > last.price {
			piv[len(piv)-1] = pivot{i, b.High}
			ext = i
		}
	}
	if dir != 0 && ext > piv[len(piv)-1].i {
		price := bars[ext].Low
		if dir == 1 {
			price = bars[ext].High
		}
		piv = append(piv, pivot{ext, price})
	}
	for k, a := range piv {
		out[a.i] = a.price
		if k+1 < len(piv) {
			b := piv[k+1]
			for i := a.i + 1; i < b.i; i++ {
				out[i] = a.price + ((b.price-a.price)*float64(i-a.i))/float64(b.i-a.i)
			}
		}
	}
	return out
}

// pivotsOf is Pivot Points Standard: each period's levels come from the period before it.
func pivotsOf(bars []series.Candle, period string) *Result {
	per := period
	if per == "auto" {
		step := int64(86400)
		for k := 1; k < len(bars); k++ { // the shortest gap, and not one over a night or a weekend
			if d := bars[k].Time - bars[k-1].Time; d > 0 && (k == 1 || d < step) {
				step = d
			}
		}
		switch {
		case step <= 900:
			per = "day"
		case step < 86400:
			per = "week"
		case step < 7*86400:
			per = "month"
		default:
			per = "year"
		}
	}
	n := len(bars)
	p, r1, s1, r2, s2, r3, s3 := nans(n), nans(n), nans(n), nans(n), nans(n), nans(n), nans(n)
	breaks := make([]bool, n)
	type hlc struct{ h, l, c float64 }
	var key int64
	haveKey, haveCur, havePrev := false, false, false
	var cur, prev hlc
	for i, b := range bars {
		k := periodNum(b.Time, per)
		if !haveKey || k != key {
			if haveCur {
				prev, havePrev = cur, true
			}
			cur, haveCur = hlc{b.High, b.Low, b.Close}, true
			key, haveKey = k, true
			breaks[i] = true
		} else {
			cur.h = jsMax(cur.h, b.High)
			cur.l = jsMin(cur.l, b.Low)
			cur.c = b.Close
		}
		if havePrev {
			P := (prev.h + prev.l + prev.c) / 3
			p[i] = P
			r1[i] = 2*P - prev.l
			s1[i] = 2*P - prev.h
			r2[i] = P + (prev.h - prev.l)
			s2[i] = P - (prev.h - prev.l)
			r3[i] = prev.h + 2*(P-prev.l)
			s3[i] = prev.l - 2*(prev.h-P)
		}
	}
	r := NewResult().Set("p", p).Set("r1", r1).Set("s1", s1).Set("r2", r2).Set("s2", s2).Set("r3", r3).Set("s3", s3)
	r.Breaks = breaks
	return r
}
