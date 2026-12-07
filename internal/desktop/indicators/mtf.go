package indicators

import (
	"math"

	"tradecraft/internal/series"
	"tradecraft/internal/ta"
)

// MapToChart puts values computed on higher-timeframe bars hb onto the chart's bars cb, as chart.js's
// mapToChart. A chart bar sees a higher-timeframe bar only once that bar has ended, so history never
// peeks ahead, except inside the newest one, where it shows the still-forming value (as TradingView
// does in real time). A higher-timeframe bar ends where the next one starts, and the last one a
// timeframe after its start.
//
// Every per-bar array at least as long as hb is mapped, missing values becoming NaN, "" or false;
// shorter ones and the settings that aren't per bar are kept as they are. Markers are dropped. res
// isn't changed. A timeframe that doesn't parse counts as zero seconds.
func MapToChart(res *ta.Result, hb []series.Candle, htf string, cb []series.Candle, ctf string) *ta.Result {
	if res == nil {
		return nil
	}
	hSec, cSec := tfSeconds(htf), tfSeconds(ctf)
	end := func(j int) int64 {
		if j+1 < len(hb) {
			return hb[j+1].Time
		}
		return hb[j].Time + hSec
	}
	idx := make([]int, len(cb))
	j := -1
	for i, c := range cb {
		cEnd := c.Time + cSec
		for j+1 < len(hb) && end(j+1) <= cEnd {
			j++
		}
		idx[i] = j
		if j+1 == len(hb)-1 && c.Time >= hb[len(hb)-1].Time {
			idx[i] = len(hb) - 1
		}
	}

	out := *res
	out.Markers = nil
	out.Series = make(map[string][]float64, len(res.Series))
	for k, v := range res.Series {
		out.Series[k] = mapped(v, len(hb), idx, math.NaN())
	}
	out.Colors = mapped(res.Colors, len(hb), idx, "")
	out.BarColors = mapped(res.BarColors, len(hb), idx, "")
	out.Breaks = mapped(res.Breaks, len(hb), idx, false)
	if res.Extra != nil {
		out.Extra = make(map[string]any, len(res.Extra))
		for k, v := range res.Extra {
			if a, ok := v.([]any); ok {
				out.Extra[k] = mapped(a, len(hb), idx, nil)
			} else {
				out.Extra[k] = v
			}
		}
	}
	return &out
}

// mapped is v[idx[i]] for each chart bar, or missing where idx is -1. A slice shorter than n bars
// (nil included) is returned as it is.
func mapped[T any](v []T, n int, idx []int, missing T) []T {
	if v == nil || len(v) < n {
		return v
	}
	out := make([]T, len(idx))
	for i, x := range idx {
		if x >= 0 {
			out[i] = v[x]
		} else {
			out[i] = missing
		}
	}
	return out
}

func tfSeconds(tf string) int64 {
	t, err := series.ParseTf(tf)
	if err != nil {
		return 0
	}
	return t.Seconds
}
