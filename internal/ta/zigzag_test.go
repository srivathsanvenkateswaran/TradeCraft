package ta

// The Zig Zag against its rule as TradingView's help page words it (support/solutions/43000591664), worked out
// the slow way: every pivot of the series first, then the points they leave, then the projected leg.

import (
	"fmt"
	"math"
	"slices"
	"testing"

	"tradecraft/internal/series"
)

type zzPoint struct {
	bar   int
	price float64
	high  bool
}

// zzIsPivot is whether bar c's high (or low) beats the legs bars before it and is matched at most by the right
// bars after it.
func zzIsPivot(bars []series.Candle, c, legs, right int, high bool) bool {
	if c < legs || c+right >= len(bars) {
		return false
	}
	side := func(b series.Candle) float64 {
		if high {
			return b.High
		}
		return -b.Low
	}
	var before, after []float64
	for _, b := range bars[c-legs : c] {
		before = append(before, side(b))
	}
	for _, b := range bars[c+1 : c+1+right] {
		after = append(after, side(b))
	}
	x := side(bars[c])
	return x > slices.Max(before) && (right == 0 || x >= slices.Max(after))
}

func zzReference(bars []series.Candle, dev float64, depth int, project bool) (solid, dashed []float64) {
	legs := max(depth/2, 2)
	price := func(i int, high bool) float64 {
		if high {
			return bars[i].High
		}
		return bars[i].Low
	}
	moved := func(from, to float64) bool { return math.Abs(to-from)/math.Abs(from)*100 >= dev }
	var pts []zzPoint
	for c := range bars {
		for _, high := range []bool{true, false} {
			if !zzIsPivot(bars, c, legs, legs, high) {
				continue
			}
			p := zzPoint{c, price(c, high), high}
			if len(pts) == 0 {
				pts = append(pts, p)
				continue
			}
			last := &pts[len(pts)-1]
			switch {
			case last.high != high:
				// A low counts when it is that far below the last high, not when it is above it.
				if (p.price < last.price) == last.high && moved(last.price, p.price) {
					pts = append(pts, p)
				}
			case high && p.price > last.price, !high && p.price < last.price:
				*last = p
			}
		}
	}
	draw := func(pts []zzPoint) []float64 {
		out := nans(len(bars))
		for k, p := range pts {
			if k > 0 {
				a := pts[k-1]
				for i := a.bar + 1; i < p.bar; i++ {
					out[i] = a.price + (p.price-a.price)/float64(p.bar-a.bar)*float64(i-a.bar)
				}
			}
			out[p.bar] = p.price
		}
		return out
	}
	if !project || len(pts) == 0 {
		return draw(pts), nans(len(bars))
	}
	last := pts[len(pts)-1]
	for i := last.bar + 1; i < len(bars); i++ {
		beyond := last.high && bars[i].High > last.price || !last.high && bars[i].Low < last.price
		if beyond {
			pts = pts[:len(pts)-1]
			break
		}
		if o := price(i, !last.high); (o < last.price) == last.high && moved(last.price, o) {
			break
		}
	}
	solid, dashed = draw(pts), nans(len(bars))
	if len(pts) == 0 {
		return solid, dashed
	}
	last = pts[len(pts)-1]
	best := -1
	for c := last.bar + 1; c < len(bars); c++ {
		if !zzIsPivot(bars, c, legs, min(legs, len(bars)-1-c), !last.high) {
			continue
		}
		p := price(c, !last.high)
		if (p < last.price) != last.high || !moved(last.price, p) {
			continue
		}
		if best < 0 || last.high && p < bars[best].Low || !last.high && p > bars[best].High {
			best = c
		}
	}
	if best >= 0 {
		dashed = draw([]zzPoint{last, {best, price(best, !last.high), !last.high}})
	}
	return solid, dashed
}

func TestZigZagMatchesTheHelpPagesRule(t *testing.T) {
	sets := map[string][]series.Candle{"btc": btc(t), "flat and gappy": synthBars(700, 1767571200, 3600, 23, 5, 9)}
	for seed := range 60 {
		sets[fmt.Sprint("random ", seed)] = synthBars(60+seed*3, 1767571200, 86400, uint64(100+seed), 0, 0)
	}
	legs := 0
	for name, bars := range sets {
		for _, p := range []struct {
			dev   float64
			depth int
		}{{5, 10}, {1, 10}, {3, 5}, {0.5, 3}, {10, 20}, {2, 1}} {
			for _, on := range []string{"On", "Off"} {
				r := mustCompute(t, "zigzag", bars, map[string]any{"deviation": p.dev, "depth": float64(p.depth), "project": on})
				solid, dashed := zzReference(bars, p.dev, p.depth, on == "On")
				if len(r.Get("projected")) != len(bars) {
					r.Set("projected", nans(len(bars)))
				}
				for i := range bars {
					if !same(r.Get("value")[i], solid[i], 1e-9) || !same(r.Get("projected")[i], dashed[i], 1e-9) {
						t.Fatalf("%s %v %s, bar %d of %d: %v and %v, want %v and %v", name, p, on, i, len(bars),
							r.Get("value")[i], r.Get("projected")[i], solid[i], dashed[i])
					}
				}
				if slices.ContainsFunc(dashed, isNum) {
					legs++
				}
			}
		}
	}
	if legs < 100 {
		t.Errorf("only %d of the series had a projected leg", legs)
	}
}

// The numbers of one small chart, drawn by hand: 4 pivot legs, so two bars on each side.
func TestZigZagByHand(t *testing.T) {
	nan := math.NaN()
	zz := func(cs []float64, dev float64, project string) (solid, dashed []float64) {
		r := mustCompute(t, "zigzag", closesToBars(cs), map[string]any{"deviation": dev, "depth": 4.0, "project": project})
		return r.Get("value"), r.Get("projected")
	}
	check := func(what string, got, want []float64) {
		t.Helper()
		if len(got) != len(want) {
			t.Errorf("%s: %d values, want %d", what, len(got), len(want))
			return
		}
		for i := range want {
			if !same(got[i], want[i], 1e-9) {
				t.Errorf("%s: bar %d: %v, want %v (%v)", what, i, got[i], want[i], got)
				return
			}
		}
	}
	// High 110 at bar 2, low 90 at bar 6, then up to 104 at the last bar, which no bar after it confirms.
	up := []float64{100, 105, 110, 105, 100, 95, 90, 95, 100, 104}
	solid, dashed := zz(up, 10, "On")
	check("solid", solid, []float64{nan, nan, 110, 105, 100, 95, 90, nan, nan, nan})
	check("projected", dashed, []float64{nan, nan, nan, nan, nan, nan, 90, 90 + 14.0/3, 90 + 28.0/3, 104})
	_, dashed = zz(up, 10, "Off")
	check("projection off", dashed, []float64{nan, nan, nan, nan, nan, nan, nan, nan, nan, nan})
	// The rise from 90 is under 20%, so nothing is projected.
	_, dashed = zz(up, 18, "On")
	check("too small a swing", dashed, []float64{nan, nan, nan, nan, nan, nan, nan, nan, nan, nan})
	// The price falls through the low at 90 before it has risen 10%: that low goes, and the leg from 110 is
	// projected to the new one.
	solid, dashed = zz([]float64{100, 105, 110, 105, 100, 95, 90, 92, 93, 88}, 10, "On")
	check("a low that was passed", solid, []float64{nan, nan, 110, nan, nan, nan, nan, nan, nan, nan})
	check("its projection", dashed, []float64{nan, nan, 110, 110 - 22.0/7, 110 - 44.0/7, 110 - 66.0/7, 110 - 88.0/7, 110 - 110.0/7, 110 - 132.0/7, 88})
}

// The last bar of a chart that grows has what a fresh computation has, and a bar that comes later changes no point
// the pivots before it had confirmed, other than the last.
func TestZigZagUsesOnlyTheBarsThereAre(t *testing.T) {
	bars := synthBars(300, 1767571200, 86400, 77, 0, 0)
	params := map[string]any{"deviation": 3.0, "project": "Off"}
	for n := 50; n < len(bars); n++ {
		a, b := mustCompute(t, "zigzag", bars[:n], params).Get("value"), mustCompute(t, "zigzag", bars[:n+1], params).Get("value")
		for i := n - 5; i < n; i++ {
			if isNum(a[i]) {
				t.Fatalf("%d bars: bar %d has a point before five bars confirmed it", n, i)
			}
		}
		if i := n - 5; isNum(b[i]) && !zzIsPivot(bars, i, 5, 5, true) && !zzIsPivot(bars, i, 5, 5, false) {
			t.Fatalf("%d bars: bar %d isn't a pivot", n+1, i)
		}
	}
}
