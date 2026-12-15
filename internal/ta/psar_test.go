package ta

import (
	"fmt"
	"math"
	"testing"

	"tradecraft/internal/series"
)

// sarReference walks Wilder's trades the way TradingView's help page (support/solutions/43000502597) and the Pine
// manual's ta.sar describe them, keeping each trade's own extreme over again from its bars.
func sarReference(bars []series.Candle, start, inc, top float64) []float64 {
	out := nans(len(bars))
	if len(bars) < 2 {
		return out
	}
	type trade struct {
		long  bool
		entry int // its first bar
	}
	// extreme is the trade's furthest price from its entry to bar i, and how often a bar after the entry set a new one.
	extreme := func(t trade, i int) (ep float64, news int) {
		far := func(j int) float64 {
			if t.long {
				return bars[j].High
			}
			return -bars[j].Low
		}
		ep = far(t.entry)
		for j := t.entry + 1; j <= i; j++ {
			if far(j) > ep {
				ep = far(j)
				news++
			}
		}
		if !t.long {
			ep = -ep
		}
		return ep, news
	}
	factor := func(news int) float64 {
		af := start
		for range news {
			af = math.Min(af+inc, top)
		}
		return af
	}
	limit := func(long bool, i int, sar float64) float64 {
		for j := max(i-2, 0); j < i; j++ {
			if long {
				sar = math.Min(sar, bars[j].Low)
			} else {
				sar = math.Max(sar, bars[j].High)
			}
		}
		return sar
	}
	tr := trade{bars[1].Close > bars[0].Close, 1}
	sar := bars[0].High
	if tr.long {
		sar = bars[0].Low
	}
	for i := 1; i < len(bars); i++ {
		ep, news := extreme(tr, max(i-1, tr.entry))
		sar += factor(news) * (ep - sar)
		if tr.long && bars[i].Low < sar {
			sar = math.Max(ep, bars[i].High)
			tr = trade{false, i}
		} else if !tr.long && bars[i].High > sar {
			sar = math.Min(ep, bars[i].Low)
			tr = trade{true, i}
		}
		sar = limit(tr.long, i, sar)
		out[i] = sar
	}
	return out
}

func TestParabolicSAR(t *testing.T) {
	sets := map[string][]series.Candle{"btc": btc(t), "flat bars": synthBars(500, 1767571200, 3600, 3, 7, 4), "one price": closesToBars([]float64{5, 5, 5, 5, 5})}
	for seed := range 60 {
		sets[fmt.Sprint("random ", seed)] = synthBars(2+seed*4, 1767571200, 86400, uint64(seed+1), 0, 0)
	}
	for name, bars := range sets {
		for _, p := range [][3]float64{{0.02, 0.02, 0.2}, {0.1, 0.05, 0.3}} {
			got := mustCompute(t, "psar", bars, map[string]any{"start": p[0], "inc": p[1], "max": p[2]}).Get("value")
			for i, want := range sarReference(bars, p[0], p[1], p[2]) {
				if !same(got[i], want, 1e-9) {
					t.Fatalf("%s %v, bar %d of %d: %v, want %v", name, p, i, len(bars), got[i], want)
				}
			}
		}
	}
}

// A low between the two-bar limit and the SAR itself turns the trend: the SAR is tested as it was computed. The
// limit is then taken over the bars before, which here leaves the turn's price as it is.
func TestParabolicSARTurnsBeforeTheLimit(t *testing.T) {
	// Up from bar 1, with the SAR rising past the low of bar 2 (101), which limits it at bar 3.
	highs := []float64{100, 110, 130, 131, 131}
	lows := []float64{99, 100, 101, 102, 101.5}
	bars := hand(highs, lows)
	got := PSAR(bars, 0.5, 0, 0.5)
	// Bar 1: 99 + .5*(110-99) = 104.5, over the low 100: down at once, from 110; bar 0's high doesn't raise it.
	if got[1] != 110 {
		t.Errorf("bar 1: %v, want 110", got[1])
	}
	// Bar 2: 110 + .5*(100-110) = 105, under the high 130: up, from 100; the low of bar 0 takes it to 99.
	if got[2] != 99 {
		t.Errorf("bar 2: %v, want 99", got[2])
	}
	// Bar 3: 99 + .5*(130-99) = 114.5, over the low 102: down, from 131. Limited first it would be 100, and stay up.
	if got[3] != 131 {
		t.Errorf("bar 3: %v, want 131", got[3])
	}
}
