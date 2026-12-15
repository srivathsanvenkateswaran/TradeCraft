package ta

// The window functions against sums taken afresh over each window with big.Float, which have no rounding worth
// speaking of. Nothing here uses the package's own helpers.

import (
	"fmt"
	"math"
	"math/big"
	"testing"

	"tradecraft/internal/series"
)

const bigPrec = 400

func bigOf(v float64) *big.Float { return new(big.Float).SetPrec(bigPrec).SetFloat64(v) }

// exactWindow is the sum, the mean and the sum of squared deviations of the n values ending at i, and false when
// there aren't n or one isn't a number.
func exactWindow(s []float64, i, n int) (sum, mean, dev2 *big.Float, ok bool) {
	if i-n+1 < 0 {
		return nil, nil, nil, false
	}
	sum = bigOf(0)
	for _, v := range s[i-n+1 : i+1] {
		if math.IsNaN(v) {
			return nil, nil, nil, false
		}
		sum.Add(sum, bigOf(v))
	}
	mean = new(big.Float).SetPrec(bigPrec).Quo(sum, bigOf(float64(n)))
	dev2 = bigOf(0)
	for _, v := range s[i-n+1 : i+1] {
		d := new(big.Float).SetPrec(bigPrec).Sub(bigOf(v), mean)
		dev2.Add(dev2, d.Mul(d, d))
	}
	return sum, mean, dev2, true
}

func exactStdev(s []float64, i, n int) float64 {
	_, _, d, ok := exactWindow(s, i, n)
	if !ok {
		return math.NaN()
	}
	v := new(big.Float).SetPrec(bigPrec).Quo(d, bigOf(float64(n)))
	if v.Sign() == 0 {
		return 0
	}
	f, _ := v.Sqrt(v).Float64()
	return f
}

// windowSeries are closes a moving window has trouble with.
func windowSeries() map[string][]float64 {
	r := &lcg{11}
	walk := func(from float64, n int) []float64 {
		out := make([]float64, n)
		for i := range out {
			from *= 1 + (r.next()-0.5)*0.04
			out[i] = from
		}
		return out
	}
	gaps := walk(100, 300)
	for _, i := range []int{0, 7, 8, 90, 200} {
		gaps[i] = math.NaN()
	}
	flat := make([]float64, 120)
	for i := range flat {
		flat[i] = 0.1 + 0.2 // no sum of these is exact
	}
	return map[string][]float64{
		"a walk":                  walk(100, 400),
		"with gaps":               gaps,
		"a fall from 1e7 to 3":    append(walk(1e7, 150), walk(3, 250)...),
		"a fall from 100 to 1e-4": append(walk(100, 150), walk(1e-4, 250)...),
		"flat after a walk":       append(walk(1e5, 100), flat...),
	}
}

func TestWindowsAreExactAfterAPriceCollapse(t *testing.T) {
	for name, s := range windowSeries() {
		for _, n := range []int{1, 2, 3, 20, 50} {
			sums, sds := Sum(s, n), Stdev(s, n)
			for i := range s {
				sum, _, _, whole := exactWindow(s, i, n)
				if !whole {
					if !math.IsNaN(sums[i]) || !math.IsNaN(sds[i]) {
						t.Fatalf("%s, %d bars, bar %d: sum %v and stdev %v of a window that isn't whole", name, n, i, sums[i], sds[i])
					}
					continue
				}
				want, _ := sum.Float64()
				if !(math.Abs(sums[i]-want) <= 1e-12*math.Abs(want)) {
					t.Fatalf("%s, %d bars, bar %d: sum %v, want %v", name, n, i, sums[i], want)
				}
				// A deviation is right to a few last places of the price: that is what the closes are known to.
				sd := exactStdev(s, i, n)
				if tol := 1e-9*sd + 1e-14*math.Abs(want)/float64(n); !(math.Abs(sds[i]-sd) <= tol) {
					t.Fatalf("%s, %d bars, bar %d: stdev %v, want %v", name, n, i, sds[i], sd)
				}
			}
		}
	}
}

// A window of equal values has no deviation at all, and one of zeros no sum, whatever came before it.
func TestNothingIsLeftOfEarlierWindows(t *testing.T) {
	s := append([]float64{0.1, 0.7, 1e9, 3.3, 0.2, 1e-7}, make([]float64, 30)...)
	if got := Sum(s, 5)[30]; got != 0 {
		t.Errorf("the sum of five zeros is %v", got)
	}
	s = windowSeries()["flat after a walk"]
	sd, dev := Stdev(s, 20), Dev(s, 20)
	for i := 119; i < len(s); i++ {
		if sd[i] != 0 || dev[i] != 0 {
			t.Fatalf("bar %d of a flat price: stdev %v, deviation %v", i, sd[i], dev[i])
		}
	}
}

// BandWidth on the audit's two collapses, against four exact deviations over the mean.
func TestBandWidthAfterAPriceCollapse(t *testing.T) {
	for _, name := range []string{"a fall from 1e7 to 3", "a fall from 100 to 1e-4"} {
		s := windowSeries()[name]
		bars := make([]series.Candle, len(s))
		for i, c := range s {
			bars[i] = series.Candle{Time: int64(i) * 86400, Open: c, High: c, Low: c, Close: c, Volume: 1}
		}
		got := mustCompute(t, "bbw", bars, nil).Get("value")
		for i := 19; i < len(s); i++ {
			_, mean, _, _ := exactWindow(s, i, 20)
			m, _ := mean.Float64()
			if want := 100 * 4 * exactStdev(s, i, 20) / m; !near(got[i], want, 1e-8) {
				t.Fatal(fmt.Sprintf("%s: bar %d: %v, want %v", name, i, got[i], want))
			}
		}
	}
}
