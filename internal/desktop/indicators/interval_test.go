package indicators

import (
	"context"
	"math"
	"testing"

	"tradecraft/internal/series"
	"tradecraft/internal/ta"
)

// types are the chart types whose bars are made from the chart's, as the chart makes them.
var types = map[string]func([]series.Candle) []series.Candle{
	"candles":     func(b []series.Candle) []series.Candle { return b },
	"heikin ashi": series.HeikinAshi,
	"renko":       func(b []series.Candle) []series.Candle { out, _ := series.Renko(b, 0); return out },
	"line break":  func(b []series.Candle) []series.Candle { return series.LineBreak(b, 3) },
	"range":       func(b []series.Candle) []series.Candle { out, _ := series.RangeBars(b, 0); return out },
	"point and figure": func(b []series.Candle) []series.Candle {
		out, _ := series.PointFigure(b, 0, 3)
		return series.PFCandles(out)
	},
	"kagi": func(b []series.Candle) []series.Candle {
		points, _ := series.Kagi(b, 0)
		out := make([]series.Candle, len(points))
		for i, p := range points {
			out[i] = series.Candle{Time: p.Time, Open: p.Value, High: p.Value, Low: p.Value, Close: p.Value}
		}
		return out
	},
}

// hvOf is Historical Volatility from its definition: the deviation of the last n log returns, for a year of
// the given periods, in percent.
func hvOf(bars []series.Candle, n int, year float64) []float64 {
	out := make([]float64, len(bars))
	for i := range bars {
		out[i] = math.NaN()
		if i < n {
			continue
		}
		mean, sq := 0.0, 0.0
		for j := i - n + 1; j <= i; j++ {
			mean += math.Log(bars[j].Close/bars[j-1].Close) / float64(n)
		}
		for j := i - n + 1; j <= i; j++ {
			d := math.Log(bars[j].Close/bars[j-1].Close) - mean
			sq += d * d
		}
		out[i] = 100 * math.Sqrt(sq/float64(n)*year)
	}
	return out
}

// TradingView's automatic pivots go by the chart's interval, whatever the chart draws: weekly levels from an hour on
// and monthly ones from a day on. So does the year of Historical Volatility.
func TestThePeriodIsTheChartsIntervalForEveryType(t *testing.T) {
	for _, c := range []struct {
		tf     string
		step   int64
		n      int
		period string
		year   float64
	}{{"15m", 900, 3000, "day", 365}, {"1h", 3600, 3000, "week", 365}, {"1D", 86400, 900, "month", 365}, {"1W", 604800, 900, "month", 365.0 / 7}} {
		for name, make := range types {
			bars := make(testBars(c.n, 1_600_041_600-3*86400, c.step)) // from a Monday on
			if len(bars) < 12 {
				t.Fatalf("%s %s: only %d bars", name, c.tf, len(bars))
			}
			got := run(Registry{}, []Spec{spec("p", "pivots", nil), spec("h", "hv", nil)}, bars, c.tf, nil)
			want, err := ta.Compute("pivots", bars, map[string]any{"period": c.period})
			if err != nil {
				t.Fatal(err)
			}
			if !sameFloats(lineOf(t, got[0], "p").Values, want.Series["p"]) {
				t.Errorf("%s %s: the automatic levels aren't the %s's", name, c.tf, c.period)
			}
			hv := hvOf(bars, 10, c.year)
			for i, v := range lineOf(t, got[1], "value").Values {
				if math.IsNaN(v) != math.IsNaN(hv[i]) || math.Abs(v-hv[i]) > 1e-9*(1+hv[i]) {
					t.Errorf("%s %s: HV on bar %d is %v, want %v", name, c.tf, i, v, hv[i])
					break
				}
			}
		}
	}
}

// On a higher timeframe the interval is that one's, not the chart's.
func TestThePeriodOfAHigherTimeframeIsItsOwn(t *testing.T) {
	const monday = 1_600_041_600
	weeks := testBars(40, monday, 604800)[:2] // too few to tell by
	weeks = append(weeks, testBars(40, monday, 604800)[2:]...)
	for i := range weeks { // a source that stamps two of them an hour apart
		if i == 5 || i == 9 {
			weeks[i].Time = weeks[i-1].Time + 3600
		}
	}
	days := testBars(280, monday, 86400)
	hv := spec("h", "hv", nil)
	hv.TF = "1W"
	res, err := RunAsOf(context.Background(), Registry{}, []Spec{hv}, days, "1D",
		func(string) ([]series.Candle, error, bool) { return weeks, nil, true }, Times{}, nil)
	if err != nil {
		t.Fatal(err)
	}
	want, seen := hvOf(weeks, 10, 365.0/7), 0
	for _, v := range lineOf(t, res[0], "value").Values {
		if math.IsNaN(v) {
			continue
		}
		found := false
		for _, w := range want {
			found = found || math.Abs(v-w) < 1e-9*(1+v)
		}
		if seen++; !found {
			t.Fatalf("%v isn't a weekly value", v)
		}
	}
	if seen < 20 {
		t.Errorf("%d values", seen)
	}
}
