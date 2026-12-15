package ta

import (
	"math"
	"testing"
	"time"

	"tradecraft/internal/series"
)

// sessionBars are stock bars of step seconds: six and a half hours from 14:30 UTC on weekdays, from day on.
func sessionBars(day time.Time, days int, step int64, seed uint64) []series.Candle {
	var at []int64
	for d := range days {
		x := day.AddDate(0, 0, d)
		if w := x.Weekday(); w == time.Saturday || w == time.Sunday {
			continue
		}
		open := x.Unix() + 14*3600 + 1800
		for t := open; t < open+6*3600+1800; t += step {
			at = append(at, t)
		}
	}
	out := synthBars(len(at), 0, 1, seed, 7, 11)
	for i := range out {
		out[i].Time = at[i]
	}
	return out
}

func monthBars(n int) []series.Candle {
	out := synthBars(n, 0, 1, 9, 0, 0)
	for i := range out {
		out[i].Time = time.Date(2015, time.Month(1+i), 1, 0, 0, 0, 0, time.UTC).Unix()
	}
	return out
}

// Historical Volatility is the deviation of the log returns by the year's 365 days over the bar's 1 or 7. The
// 365 is the input's own default: another number is the periods of a year as the person wrote it.
func TestHistoricalVolatilityByInterval(t *testing.T) {
	const day = 86400
	start := time.Date(2020, 1, 6, 0, 0, 0, 0, time.UTC)
	for _, c := range []struct {
		name   string
		bars   []series.Candle
		annual float64 // 0 for the default
		per    float64 // periods of a year
	}{
		{"hourly", synthBars(300, start.Unix(), 3600, 4, 0, 0), 0, 365},
		{"a stock's hours", sessionBars(start, 60, 3600, 4), 0, 365},
		{"daily", synthBars(300, start.Unix(), day, 4, 0, 0), 0, 365},
		{"weekly", synthBars(300, start.Unix(), 7*day, 4, 0, 0), 0, 365.0 / 7},
		{"monthly", monthBars(100), 0, 365.0 / 7},
		{"weekly, 52 written", synthBars(300, start.Unix(), 7*day, 4, 0, 0), 52, 52},
		{"daily, 252 written", synthBars(300, start.Unix(), day, 4, 0, 0), 252, 252},
	} {
		params := map[string]any{}
		if c.annual != 0 {
			params["annual"] = c.annual
		}
		lr := rmap(newRefData(c.bars).C, func(i int, x float64) float64 {
			if i == 0 {
				return math.NaN()
			}
			return math.Log(x / c.bars[i-1].Close)
		})
		got := mustCompute(t, "hv", c.bars, params).Get("value")
		for i, sd := range rSTDEV(lr, 10) {
			if want := 100 * sd * math.Sqrt(c.per); !same(got[i], want, 1e-9) {
				t.Fatalf("%s, bar %d: %v, want %v", c.name, i, got[i], want)
			}
		}
	}
}
