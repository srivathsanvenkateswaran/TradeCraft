package ta

import (
	"math"
	"strconv"
	"strings"
	"time"

	"tradecraft/internal/series"
)

var nan = math.NaN()

func isNum(v float64) bool { return !math.IsNaN(v) }

// nans returns n NaNs.
func nans(n int) []float64 {
	out := make([]float64, n)
	for i := range out {
		out[i] = nan
	}
	return out
}

// at is s[i], or NaN past either end (JS reads undefined there, which is NaN in arithmetic).
func at(s []float64, i int) float64 {
	if i < 0 || i >= len(s) {
		return nan
	}
	return s[i]
}

// orZero is JS `v || 0` for a number.
func orZero(v float64) float64 {
	if math.IsNaN(v) {
		return 0
	}
	return v
}

// jsRound is Math.round: halves round up, toward +Infinity.
func jsRound(x float64) float64 {
	if math.IsNaN(x) || math.IsInf(x, 0) {
		return x
	}
	r := math.Floor(x)
	if x-r >= 0.5 {
		r++
	}
	return r
}

// jsSign is Math.sign.
func jsSign(x float64) float64 {
	switch {
	case x > 0:
		return 1
	case x < 0:
		return -1
	}
	return x // 0, -0 or NaN
}

// jsMax and jsMin are Math.max/Math.min of two values: NaN if either is NaN.
func jsMax(a, b float64) float64 {
	if math.IsNaN(a) || math.IsNaN(b) {
		return nan
	}
	return math.Max(a, b)
}

func jsMin(a, b float64) float64 {
	if math.IsNaN(a) || math.IsNaN(b) {
		return nan
	}
	return math.Min(a, b)
}

// jsString is String(v) for a number, as JS writes it.
func jsString(v float64) string {
	switch {
	case math.IsNaN(v):
		return "NaN"
	case math.IsInf(v, 1):
		return "Infinity"
	case math.IsInf(v, -1):
		return "-Infinity"
	}
	if v == 0 {
		return "0"
	}
	abs := math.Abs(v)
	if abs < 1e-6 || abs >= 1e21 {
		s := strconv.FormatFloat(v, 'e', -1, 64) // 1.5e-07; JS writes 1.5e-7
		mant, exp, _ := strings.Cut(s, "e")
		sign := exp[0]
		exp = strings.TrimLeft(exp[1:], "0")
		return mant + "e" + string(sign) + exp
	}
	return strconv.FormatFloat(v, 'f', -1, 64)
}

// jsonNum is a number as JSON.stringify writes it: null for NaN and ±Infinity.
func jsonNum(v float64) string {
	if math.IsNaN(v) || math.IsInf(v, 0) {
		return "null"
	}
	return jsString(v)
}

// ---------- sources ----------

// Source picks a price series from the bars: open, high, low, volume, hl2, hlc3, ohlc4, hlcc4, or close
// for anything else.
func Source(bars []series.Candle, name string) []float64 {
	out := make([]float64, len(bars))
	switch name {
	case "open":
		for i, b := range bars {
			out[i] = b.Open
		}
	case "high":
		for i, b := range bars {
			out[i] = b.High
		}
	case "low":
		for i, b := range bars {
			out[i] = b.Low
		}
	case "volume":
		for i, b := range bars {
			out[i] = b.Volume
		}
	case "hl2":
		for i, b := range bars {
			out[i] = (b.High + b.Low) / 2
		}
	case "hlc3":
		for i, b := range bars {
			out[i] = (b.High + b.Low + b.Close) / 3
		}
	case "ohlc4":
		for i, b := range bars {
			out[i] = (b.Open + b.High + b.Low + b.Close) / 4
		}
	case "hlcc4":
		for i, b := range bars {
			out[i] = (b.High + b.Low + 2*b.Close) / 4
		}
	default:
		for i, b := range bars {
			out[i] = b.Close
		}
	}
	return out
}

// ---------- building blocks (ta.*) ----------

// Change is v[i] - v[i-n] (ta.change).
func Change(src []float64, n int) []float64 {
	out := make([]float64, len(src))
	for i, v := range src {
		if i >= n {
			out[i] = v - at(src, i-n)
		} else {
			out[i] = nan
		}
	}
	return out
}

// Sum is the sum of the last n values (math.sum); NaN until the window holds n real values. Nothing is taken
// off a running total, which would keep the rounding of every value that has left the window: the series is
// cut into blocks of n, and a window is the end of one block plus the start of the next, each summed within
// its block. So a window of zeros is 0, whatever came before it.
func Sum(src []float64, n int) []float64 {
	out := nans(len(src))
	if n <= 0 || n > len(src) {
		return out
	}
	tail := make([]float64, n) // tail[k]: the last block's values from its k-th on
	for from := 0; from < len(src); from += n {
		head := 0.0
		for k, v := range src[from:min(from+n, len(src))] {
			head += v // NaN stays NaN to the end of the block
			switch {
			case k == n-1:
				out[from+k] = head
			case from > 0:
				out[from+k] = tail[k+1] + head
			}
		}
		if from+n > len(src) {
			break
		}
		t := 0.0
		for k := n - 1; k >= 0; k-- {
			t += src[from+k]
			tail[k] = t
		}
	}
	return out
}

// moments is the mean of the last n values and the mean of their squared deviations from it, NaN where the
// window doesn't hold n real values. The blocks are Sum's, with Welford's update within one and Chan's to join
// two, so no large numbers are subtracted: a price that fell a millionfold has an exact deviation again once
// the old prices have left the window, and a flat price has none at all.
func moments(src []float64, n int) (mean, variance []float64) {
	mean, variance = nans(len(src)), nans(len(src))
	if n <= 0 || n > len(src) {
		return mean, variance
	}
	fn := float64(n)
	type part struct{ m, d2 float64 }
	tail := make([]part, n)
	for from := 0; from < len(src); from += n {
		var h part
		for k, v := range src[from:min(from+n, len(src))] {
			d := v - h.m
			h.m += d / float64(k+1)
			h.d2 += float64(d * (v - h.m))
			switch {
			case k == n-1:
				mean[from+k], variance[from+k] = h.m, h.d2/fn
			case from > 0:
				t, share := tail[k+1], float64(k+1)/fn
				d := h.m - t.m
				mean[from+k] = t.m + float64(d*share)
				variance[from+k] = (t.d2 + h.d2 + float64(float64(d*d)*float64(share*float64(n-1-k)))) / fn
			}
		}
		if from+n > len(src) {
			break
		}
		var t part
		for k := n - 1; k >= 0; k-- {
			v := src[from+k]
			d := v - t.m
			t.m += d / float64(n-k)
			t.d2 += float64(d * (v - t.m))
			tail[k] = t
		}
	}
	return mean, variance
}

// SMA is the simple moving average (ta.sma).
func SMA(src []float64, n int) []float64 {
	out := Sum(src, n)
	fn := float64(n)
	for i := range out {
		out[i] /= fn
	}
	return out
}

// smoothed is the shared core of EMA and RMA: seeded with the SMA of the first n valid values, as Pine does.
func smoothed(src []float64, n int, alpha float64) []float64 {
	out := nans(len(src))
	prev := nan
	seedSum, seedCount := 0.0, 0
	beta := 1 - alpha
	for i, v := range src {
		if !isNum(v) {
			continue
		}
		if !isNum(prev) {
			seedSum += v
			seedCount++
			if seedCount == n {
				prev = seedSum / float64(n)
				out[i] = prev
			}
			continue
		}
		prev = float64(alpha*v) + float64(beta*prev)
		out[i] = prev
	}
	return out
}

// EMA is the exponential moving average (ta.ema), seeded with an SMA.
func EMA(src []float64, n int) []float64 { return smoothed(src, n, 2/float64(n+1)) }

// RMA is Wilder's moving average (ta.rma), seeded with an SMA.
func RMA(src []float64, n int) []float64 { return smoothed(src, n, 1/float64(n)) }

// WMA is the linearly weighted moving average (ta.wma).
func WMA(src []float64, n int) []float64 {
	out := nans(len(src))
	denom := float64(n*(n+1)) / 2
	for i := n - 1; i < len(src); i++ {
		if i < 0 {
			continue
		}
		s, ok := 0.0, true
		for j := 0; j < n; j++ {
			v := at(src, i-j)
			if !isNum(v) {
				ok = false
				break
			}
			s += float64(v * float64(n-j))
		}
		if ok {
			out[i] = s / denom
		}
	}
	return out
}

// VWMA is the volume-weighted moving average (ta.vwma).
func VWMA(src, vol []float64, n int) []float64 {
	pvIn := make([]float64, len(src))
	for i, v := range src {
		pvIn[i] = v * at(vol, i)
	}
	pv, vv := SMA(pvIn, n), SMA(vol, n)
	for i, v := range pv {
		if d := at(vv, i); d != 0 && isNum(d) {
			pv[i] = v / d
		} else {
			pv[i] = nan
		}
	}
	return pv
}

// HMA is the Hull moving average (ta.hma).
func HMA(src []float64, n int) []float64 {
	half := WMA(src, max(1, floorDiv(n, 2)))
	full := WMA(src, n)
	diff := make([]float64, len(src))
	for i, v := range half {
		diff[i] = 2*v - full[i]
	}
	if n < 0 { // Math.sqrt of a negative length is NaN, and a NaN window draws nothing
		return nans(len(src))
	}
	return WMA(diff, max(1, int(math.Floor(math.Sqrt(float64(n))))))
}

// DEMA is the double EMA.
func DEMA(src []float64, n int) []float64 {
	e1 := EMA(src, n)
	e2 := EMA(e1, n)
	out := make([]float64, len(e1))
	for i, v := range e1 {
		out[i] = 2*v - e2[i]
	}
	return out
}

// TEMA is the triple EMA.
func TEMA(src []float64, n int) []float64 {
	e1 := EMA(src, n)
	e2 := EMA(e1, n)
	e3 := EMA(e2, n)
	out := make([]float64, len(e1))
	for i, v := range e1 {
		out[i] = float64(3*(v-e2[i])) + e3[i]
	}
	return out
}

// ALMA is the Arnaud Legoux moving average (ta.alma).
func ALMA(src []float64, n int, offset, sigma float64) []float64 {
	out := nans(len(src))
	if n <= 0 {
		return out
	}
	m := offset * float64(n-1)
	s := float64(n) / sigma
	w := make([]float64, n)
	norm := 0.0
	for i := range w {
		d := float64(i) - m
		w[i] = math.Exp(-(d * d) / (2 * s * s))
	}
	for _, x := range w {
		norm += x
	}
	for t := n - 1; t < len(src); t++ {
		acc, ok := 0.0, true
		for i := 0; i < n; i++ {
			v := src[t-(n-1-i)]
			if !isNum(v) {
				ok = false
				break
			}
			acc += float64(v * w[i])
		}
		if ok {
			out[t] = acc / norm
		}
	}
	return out
}

// LinReg is the least-squares line through the last n values, read at offset bars back (ta.linreg).
func LinReg(src []float64, n int, offset float64) []float64 {
	out := nans(len(src))
	fn := float64(n)
	for t := n - 1; t < len(src); t++ {
		if t < 0 {
			continue
		}
		sx, sy, sxy, sxx, ok := 0.0, 0.0, 0.0, 0.0, true
		for i := 0; i < n; i++ {
			y := at(src, t-n+1+i)
			if !isNum(y) {
				ok = false
				break
			}
			fi := float64(i)
			sx += fi
			sy += y
			sxy += float64(fi * y)
			sxx += fi * fi
		}
		if !ok {
			continue
		}
		slope := (float64(fn*sxy) - float64(sx*sy)) / (float64(fn*sxx) - float64(sx*sx))
		intercept := (sy - float64(slope*sx)) / fn
		out[t] = intercept + float64(slope*(fn-1-offset))
	}
	return out
}

// Stdev is the population standard deviation over n values (ta.stdev), from the deviations of each window.
func Stdev(src []float64, n int) []float64 {
	_, v := moments(src, n)
	for i := range v {
		v[i] = math.Sqrt(v[i])
	}
	return v
}

// Dev is the mean absolute deviation (ta.dev), used by CCI.
func Dev(src []float64, n int) []float64 {
	m, _ := moments(src, n)
	for i, mean := range m {
		if !isNum(mean) {
			continue
		}
		s := 0.0
		for j := 0; j < n; j++ {
			s += math.Abs(at(src, i-j) - mean)
		}
		m[i] = s / float64(n)
	}
	return m
}

// Highest is the highest value of the last n (ta.highest). NaNs inside the window are skipped, and a
// window of nothing but NaN gives -Inf, as the JS does. O(n): see extreme.
func Highest(src []float64, n int) []float64 { return extreme(src, n, true) }

// Lowest is the lowest value of the last n (ta.lowest); see Highest.
func Lowest(src []float64, n int) []float64 { return extreme(src, n, false) }

// extreme is the rolling max (high) or min over n values by van Herk/Gil-Werman: split the series into
// blocks of n, take running extremes forward within each block (g) and backward (h), and the window
// ending at i is the better of h[i-n+1] and g[i]. NaN counts as -Inf for a max and +Inf for a min,
// which is exactly the JS rule of skipping NaN and giving -Inf (+Inf) for an all-NaN window.
func extreme(src []float64, n int, high bool) []float64 {
	l := len(src)
	out := nans(l)
	if n <= 0 { // the JS inner loop never runs: every bar gets the empty value
		empty := math.Inf(1)
		if high {
			empty = math.Inf(-1)
		}
		for i := range out {
			out[i] = empty
		}
		return out
	}
	if n > l {
		return out
	}
	// A min is the max of the negated values, negated back (negation is exact).
	sgn := 1.0
	if !high {
		sgn = -1
	}
	inf := math.Inf(-1)
	g := out                // running max from the start of i's block to i (overwritten below)
	h := make([]float64, l) // running max from i to the end of i's block
	for start := 0; start < l; start += n {
		end := min(start+n, l)
		run := inf
		for i := start; i < end; i++ {
			if v := sgn * src[i]; v > run { // false for NaN
				run = v
			}
			g[i] = run
		}
		run = inf
		for i := end - 1; i >= start; i-- {
			if v := sgn * src[i]; v > run {
				run = v
			}
			h[i] = run
		}
	}
	for i := l - 1; i >= n-1; i-- {
		a := h[i-n+1]
		if g[i] > a {
			a = g[i]
		}
		out[i] = sgn * a
	}
	for i := 0; i < n-1; i++ {
		out[i] = nan
	}
	return out
}

// extremeBars is the offset (0 or negative) of the highest/lowest value within the last n bars, like
// ta.highestbars. The newest bar wins a tie.
func extremeBars(src []float64, n int, high bool) []float64 {
	out := nans(len(src))
	for i := n - 1; i < len(src); i++ {
		if i < 0 {
			continue
		}
		best, off := src[i], 0
		for j := 1; j < n; j++ {
			v := at(src, i-j)
			if (high && v > best) || (!high && v < best) {
				best, off = v, -j
			}
		}
		out[i] = float64(off)
	}
	return out
}

// TR is the true range (ta.tr): the first bar's is its high minus its low.
func TR(bars []series.Candle) []float64 {
	out := make([]float64, len(bars))
	for i, b := range bars {
		if i == 0 {
			out[i] = b.High - b.Low
			continue
		}
		pc := bars[i-1].Close
		out[i] = jsMax(jsMax(b.High-b.Low, math.Abs(b.High-pc)), math.Abs(b.Low-pc))
	}
	return out
}

// ATR is the average true range (ta.atr), RMA-smoothed.
func ATR(bars []series.Candle, n int) []float64 { return RMA(TR(bars), n) }

// Crossover is true where a crosses above b (ta.crossover).
func Crossover(a, b []float64) []bool {
	out := make([]bool, len(a))
	for i := 1; i < len(a); i++ {
		out[i] = a[i] > at(b, i) && a[i-1] <= at(b, i-1)
	}
	return out
}

// Crossunder is true where a crosses below b (ta.crossunder).
func Crossunder(a, b []float64) []bool {
	out := make([]bool, len(a))
	for i := 1; i < len(a); i++ {
		out[i] = a[i] < at(b, i) && a[i-1] >= at(b, i-1)
	}
	return out
}

// CrossoverValue is Crossover against a constant.
func CrossoverValue(a []float64, k float64) []bool {
	out := make([]bool, len(a))
	for i := 1; i < len(a); i++ {
		out[i] = a[i] > k && a[i-1] <= k
	}
	return out
}

// CrossunderValue is Crossunder against a constant.
func CrossunderValue(a []float64, k float64) []bool {
	out := make([]bool, len(a))
	for i := 1; i < len(a); i++ {
		out[i] = a[i] < k && a[i-1] >= k
	}
	return out
}

// RSI is the relative strength index (ta.rsi), RMA-based.
func RSI(src []float64, n int) []float64 {
	ch := Change(src, 1)
	upIn, dnIn := make([]float64, len(ch)), make([]float64, len(ch))
	for i, v := range ch {
		if isNum(v) {
			upIn[i] = math.Max(v, 0)
			dnIn[i] = math.Max(-v, 0)
		} else {
			upIn[i], dnIn[i] = nan, nan
		}
	}
	up, dn := RMA(upIn, n), RMA(dnIn, n)
	for i, u := range up {
		d := dn[i]
		switch {
		case !isNum(u) || !isNum(d):
			up[i] = nan
		case d == 0:
			up[i] = 100
		case u == 0:
			up[i] = 0
		default:
			up[i] = 100 - 100/(1+u/d)
		}
	}
	return up
}

func stochOf(src, high, low []float64, n int) []float64 {
	hh, ll := Highest(high, n), Lowest(low, n)
	out := make([]float64, len(src))
	for i, v := range src {
		if hh[i]-ll[i] == 0 {
			out[i] = nan
		} else {
			out[i] = (100 * (v - ll[i])) / (hh[i] - ll[i])
		}
	}
	return out
}

// cum is the running total, NaNs counted as 0.
func cum(src []float64) []float64 {
	out := make([]float64, len(src))
	s := 0.0
	for i, v := range src {
		if isNum(v) {
			s += v
		}
		out[i] = s
	}
	return out
}

// shiftForward draws the value computed at bar i at bar i + k (k may be negative). A positive k makes
// the series k bars longer than src.
func shiftForward(src []float64, k int) []float64 {
	out := nans(len(src) + max(0, k))
	for i, v := range src {
		if i+k >= 0 && i+k < len(out) {
			out[i+k] = v
		}
	}
	return out
}

// whole keeps out[i] only where the n src values ending at i are all real: Highest and Lowest skip a NaN
// inside their window, Pine gives na until the whole window is real.
func whole(out, src []float64, n int) []float64 {
	res := make([]float64, len(out))
	run := 0 // real values in a row ending at i
	for i, v := range out {
		if isNum(at(src, i)) {
			run++
		} else {
			run = 0
		}
		if n > 0 && run < n {
			res[i] = nan
		} else {
			res[i] = v
		}
	}
	return res
}

// pearson is the Pearson correlation of two equal-length slices (ta.correlation); NaN when either is flat.
func pearson(x, y []float64) float64 {
	n := float64(len(x))
	sx, sy := 0.0, 0.0
	for i := range x {
		sx += x[i]
		sy += y[i]
	}
	mx, my := sx/n, sy/n
	sxy, sxx, syy := 0.0, 0.0, 0.0
	for i := range x {
		dx, dy := x[i]-mx, y[i]-my
		sxy += float64(dx * dy)
		sxx += float64(dx * dx)
		syy += float64(dy * dy)
	}
	if sxx != 0 && syy != 0 && isNum(sxx) && isNum(syy) {
		return sxy / math.Sqrt(sxx*syy)
	}
	return nan
}

// avgRanks ranks values 1..n from lowest to highest; tied values share the average of the ranks they span.
func avgRanks(v, out []float64) {
	for i, a := range v {
		less, eq := 0, 0
		for _, b := range v {
			if b < a {
				less++
			} else if b == a {
				eq++
			}
		}
		out[i] = float64(less) + float64(eq+1)/2
	}
}

// percentRank is the share of the n values before this one that are lower or equal, in percent
// (ta.percentrank).
func percentRank(src []float64, n int) []float64 {
	out := nans(len(src))
outer:
	for i, v := range src {
		if i < n || !isNum(v) {
			continue
		}
		less := 0
		for j := 1; j <= n; j++ {
			w := src[i-j]
			if !isNum(w) {
				continue outer
			}
			if w <= v {
				less++
			}
		}
		out[i] = float64(100*less) / float64(n)
	}
	return out
}

// updownStreak counts consecutive closes: +1, +2, ... up, -1, -2, ... down, 0 when unchanged.
func updownStreak(src []float64) []float64 {
	out := make([]float64, len(src))
	ud := 0.0
	for i, v := range src {
		switch {
		case i == 0 || v == src[i-1]:
			ud = 0
		case v > src[i-1]:
			if ud <= 0 {
				ud = 1
			} else {
				ud++
			}
		default:
			if ud >= 0 {
				ud = -1
			} else {
				ud--
			}
		}
		out[i] = ud
	}
	return out
}

// swma is ta.swma: weights 1, 2, 2, 1 over the last four values.
func swma(src []float64) []float64 {
	out := make([]float64, len(src))
	for i := range src {
		if i >= 3 {
			out[i] = (src[i-3] + 2*src[i-2] + 2*src[i-1] + src[i]) / 6
		} else {
			out[i] = nan
		}
	}
	return out
}

// PeriodKey is the period a bar time (UTC seconds) falls in, as the JS writes it: "2024-0-15" for a
// day (month counted from 0), "2024-0" for a month, "2024" for a year, and "w<n>" for an ISO week
// (Monday start) for "week" or anything else. VWAP resets and pivot points use it on the trade date (barDays).
func PeriodKey(t int64, period string) string {
	d := time.Unix(t, 0).UTC()
	y, m := strconv.Itoa(d.Year()), strconv.Itoa(int(d.Month())-1)
	switch period {
	case "day":
		return y + "-" + m + "-" + strconv.Itoa(d.Day())
	case "month":
		return y + "-" + m
	case "year":
		return y
	}
	return "w" + strconv.FormatInt(floorDiv64(floorDiv64(t, 86400)+3, 7), 10)
}

// barStep is the seconds between bars for a calc that wasn't told their interval: the second smallest gap there
// is. Nights and weekends, holes and the start of the history make gaps longer, and only one may be shorter, a
// newest bar a provider puts under the time of its last trade. Gaps under a minute don't count: Renko and range
// bars made from one bar are a second apart. A day when there are no two bars, a minute when all are closer.
func barStep(bars []series.Candle) int64 {
	low, next, close := int64(math.MaxInt64), int64(math.MaxInt64), false
	for i := 1; i < len(bars); i++ {
		switch d := bars[i].Time - bars[i-1].Time; {
		case d <= 0:
		case d < 60:
			close = true
		case d < low:
			low, next = d, low
		case d < next:
			next = d
		}
	}
	switch {
	case low == math.MaxInt64 && close:
		return 60
	case low == math.MaxInt64:
		return 86400
	case next == math.MaxInt64 || len(bars) < 4:
		return low
	}
	return next
}

// stepOf is the interval of bars in seconds: what the calc was told, or what the bars look like.
func stepOf(bars []series.Candle, p Params) int64 {
	if s := p.Step(); s > 0 {
		return s
	}
	return barStep(bars)
}

// periodNum is PeriodKey as a number, for comparing keys in loops without building strings. Keys of
// different periods never meet, so they may overlap.
func periodNum(t int64, period string) int64 {
	switch period {
	case "day":
		return floorDiv64(t, 86400)
	case "month":
		d := time.Unix(t, 0).UTC()
		return int64(d.Year())*12 + int64(d.Month()) - 1
	case "year":
		return int64(time.Unix(t, 0).UTC().Year())
	}
	return floorDiv64(floorDiv64(t, 86400)+3, 7)
}

// sessionBreak breaks the line at a new period only when the last one had more than one bar. On a daily
// or longer chart with a daily anchor every bar is its own period, and breaking each one hid the line.
func sessionBreak(haveKey bool, start, i int) bool { return haveKey && i-start > 1 }

func floorDiv(a, b int) int {
	q := a / b
	if a%b != 0 && (a < 0) != (b < 0) {
		q--
	}
	return q
}

func floorDiv64(a, b int64) int64 {
	q := a / b
	if a%b != 0 && (a < 0) != (b < 0) {
		q--
	}
	return q
}
