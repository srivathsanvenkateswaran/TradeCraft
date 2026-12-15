package ta

import (
	"fmt"
	"math"
	"strings"
	"testing"

	"tradecraft/internal/series"
)

// degenerateSets are bars a formula divides by nothing on: flat prices, no volume, single bars, zero prices.
func degenerateSets() map[string][]series.Candle {
	const t0 = 1767571200
	flat := synthBars(120, t0, 3600, 2, 0, 0)
	for i := range flat {
		b := &flat[i]
		b.Open, b.High, b.Low, b.Close = 0.3, 0.3, 0.3, 0.3
	}
	quiet := synthBars(260, t0, 3600, 3, 1, 0)
	halt := synthBars(400, t0, 86400, 4, 0, 0) // trades, then stands still without volume, then trades again
	for i := 100; i < 220; i++ {
		c := halt[99].Close
		halt[i] = series.Candle{Time: halt[i].Time, Open: c, High: c, Low: c, Close: c}
	}
	zero := closesToBars(make([]float64, 80))
	half := synthBars(160, t0, 86400, 5, 0, 0)
	for i := 60; i < 90; i++ {
		half[i] = series.Candle{Time: half[i].Time, Volume: 10}
	}
	return map[string][]series.Candle{
		"flat": flat, "no volume": quiet, "a halt": halt, "zeros": zero, "zeros inside": half,
		"none": nil, "one bar": flat[:1], "two bars": quiet[:2], "a fall": fallBars(),
	}
}

func TestNoBuiltinReturnsAnInfinity(t *testing.T) {
	sweep := map[string][]any{"int": {1.0, 2.0}, "float": {0.0, 1.0}}
	for name, bars := range degenerateSets() {
		for _, d := range All() {
			if strings.HasPrefix(d.ID, "custom:") {
				continue
			}
			cases := []map[string]any{nil}
			for _, in := range d.Inputs {
				for _, v := range sweep[in.Type] {
					cases = append(cases, map[string]any{in.Key: v})
				}
			}
			for _, p := range cases {
				r, err := Compute(d.ID, bars, p)
				if err != nil {
					t.Errorf("%s %v on %s: %v", d.ID, p, name, err)
					continue
				}
				for key, s := range r.Series {
					for i, v := range s {
						if math.IsInf(v, 0) {
							t.Errorf("%s.%s %v on %s: bar %d is %v", d.ID, key, p, name, i, v)
							break
						}
					}
				}
			}
		}
	}
}

// Chaikin Money Flow is the money flow volume over the volume of the same bars (support/solutions/43000501974):
// nothing until there are enough bars, and nothing where none of them traded.
func TestChaikinMoneyFlowByHand(t *testing.T) {
	bars := hand([]float64{12, 14, 16, 16, 16, 16, 20}, []float64{8, 10, 12, 12, 12, 12, 10})
	for i, c := range []float64{11, 10, 15, 13, 13, 13, 20} {
		bars[i].Close = c
		bars[i].Volume = []float64{100, 300, 0.1, 0, 0, 0, 50}[i]
	}
	// Multipliers: +.5, -1, +.5, -.5, -.5, -.5, +1.
	want := []float64{nan, (50 - 300.0) / 400, (-300 + 0.05) / 300.1, 0.5, nan, nan, 1}
	got := mustCompute(t, "cmf", bars, map[string]any{"length": 2.0}).Get("value")
	for i := range want {
		if !same(got[i], want[i], 1e-12) {
			t.Errorf("bar %d: %v, want %v", i, got[i], want[i])
		}
	}
}

// A %B, a CCI and a money flow index divide nothing by nothing on a price that stands still, and draw nothing.
func TestAStandingPriceHasNoBandsToBeIn(t *testing.T) {
	bars := degenerateSets()["a halt"]
	// The first bar whose window has nothing but the standing price (bar 99 closed at it, in a range of its own),
	// and for the index nothing but bars without volume.
	for id, first := range map[string]int{"bbpb": 118, "cci": 119, "mfi": 113} {
		v := mustCompute(t, id, bars, nil).Get("value")
		for i := range v {
			if halted := i >= first && i < 220; halted != math.IsNaN(v[i]) && i > 100 {
				t.Errorf("%s: bar %d is %v", id, i, v[i])
				break
			}
		}
	}
}

// A bar without a price is passed over: the bars around it have the values they have without it.
func TestABarWithoutAPriceIsPassedOver(t *testing.T) {
	whole := synthBars(300, 1767571200, 86400, 31, 0, 0)
	gaps := map[int]bool{0: true, 40: true, 41: true, 150: true}
	var holed []series.Candle
	for i, b := range whole {
		if gaps[len(holed)] {
			holed = append(holed, series.Candle{Time: b.Time - 3600, Open: nan, High: nan, Low: nan, Close: nan})
			if gaps[len(holed)] {
				holed = append(holed, series.Candle{Time: b.Time - 1800, Open: nan, High: nan, Low: nan, Close: nan})
			}
		}
		_ = i
		holed = append(holed, b)
	}
	for id, keys := range map[string][]string{"psar": {"value"}, "fisher": {"fisher", "trigger"}} {
		a, b := mustCompute(t, id, whole, nil), mustCompute(t, id, holed, nil)
		for _, key := range keys {
			k := 0
			for i, bar := range holed {
				want := nan
				if isNum(bar.Close) {
					want = a.Get(key)[k]
					k++
				}
				if !same(b.Get(key)[i], want, 1e-12) {
					t.Fatalf("%s.%s at bar %d: %v, want %v", id, key, i, b.Get(key)[i], want)
				}
			}
		}
	}
}

// What one bar without a price in the middle does to the end of every built-in: nothing that isn't there without it.
func TestOneBarWithoutAPriceDoesNotBlankTheRest(t *testing.T) {
	bars := synthBars(900, 1767571200, 86400, 31, 0, 0)
	holed := append([]series.Candle(nil), bars...)
	holed[300] = series.Candle{Time: bars[300].Time, Open: nan, High: nan, Low: nan, Close: nan}
	for _, d := range All() {
		a, b := mustCompute(t, d.ID, bars, nil), mustCompute(t, d.ID, holed, nil)
		for _, o := range d.Outputs {
			n := 0
			for i := 800; i < 900; i++ {
				if isNum(a.Get(o.Key)[i]) && !isNum(b.Get(o.Key)[i]) {
					n++
				}
			}
			if n > 0 {
				t.Error(fmt.Sprintf("%s.%s: %d of the last 100 bars are blank", d.ID, o.Key, n))
			}
		}
	}
}
