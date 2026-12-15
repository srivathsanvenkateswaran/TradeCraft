package ta

import (
	"fmt"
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

// pivotLevels are the help page's formulas (support/solutions/43000521824), by output key.
func pivotLevels(typ string, o, h, l, c, open float64) map[string]float64 {
	r, p := h-l, (h+l+c)/3
	switch typ {
	case "Traditional":
		return map[string]float64{"p": p, "r1": p*2 - l, "s1": p*2 - h, "r2": p + r, "s2": p - r,
			"r3": p*2 + (h - 2*l), "s3": p*2 - (2*h - l), "r4": p*3 + (h - 3*l), "s4": p*3 - (3*h - l),
			"r5": p*4 + (h - 4*l), "s5": p*4 - (4*h - l)}
	case "Fibonacci":
		return map[string]float64{"p": p, "r1": p + .382*r, "s1": p - .382*r, "r2": p + .618*r, "s2": p - .618*r, "r3": p + r, "s3": p - r}
	case "Woodie":
		p = (h + l + 2*open) / 4
		r3, s3 := h+2*(p-l), l-2*(h-p)
		return map[string]float64{"p": p, "r1": 2*p - l, "s1": 2*p - h, "r2": p + r, "s2": p - r, "r3": r3, "s3": s3, "r4": r3 + r, "s4": s3 - r}
	case "Classic":
		return map[string]float64{"p": p, "r1": 2*p - l, "s1": 2*p - h, "r2": p + r, "s2": p - r, "r3": p + 2*r, "s3": p - 2*r, "r4": p + 3*r, "s4": p - 3*r}
	case "DM":
		x := 2*l + h + c
		if o == c {
			x = h + l + 2*c
		} else if c > o {
			x = 2*h + l + c
		}
		return map[string]float64{"p": x / 4, "r1": x/2 - l, "s1": x/2 - h}
	}
	r5 := h / l * c
	return map[string]float64{"p": p, "r1": c + 1.1*r/12, "s1": c - 1.1*r/12, "r2": c + 1.1*r/6, "s2": c - 1.1*r/6,
		"r3": c + 1.1*r/4, "s3": c - 1.1*r/4, "r4": c + 1.1*r/2, "s4": c - 1.1*r/2, "r5": r5, "s5": c - (r5 - c)}
}

func TestPivotPointsByTypeAndInterval(t *testing.T) {
	const day = 86400
	monday := time.Date(2024, 1, 1, 0, 0, 0, 0, time.UTC) // also a first of the month and the year
	stray := synthBars(400, monday.Unix(), 3600, 8, 0, 0)
	stray = append(stray[:1:1], stray[30:]...) // the first gap is over a day
	live := synthBars(400, monday.Unix(), 7*day, 8, 0, 0)
	live[399].Time = live[398].Time + 3*3600 // a provider's newest bar under the time of its last trade
	period := map[string]func(time.Time) string{
		"day":   func(x time.Time) string { return x.Format("2006-01-02") },
		"week":  func(x time.Time) string { y, w := x.ISOWeek(); return fmt.Sprint(y, " ", w) },
		"month": func(x time.Time) string { return x.Format("2006-01") },
		"year":  func(x time.Time) string { return x.Format("2006") },
	}
	for _, c := range []struct {
		name  string
		bars  []series.Candle
		per   string // the input
		want  string // the period
		whole bool   // the first period is
	}{
		{"1 minute", synthBars(5000, monday.Unix(), 60, 8, 0, 0), "auto", "day", true},
		{"15 minutes", synthBars(900, monday.Unix(), 900, 8, 0, 0), "auto", "day", true},
		{"15 minutes from the afternoon", synthBars(900, monday.Unix()+50000/900*900, 900, 8, 0, 0), "auto", "day", false},
		{"30 minutes", synthBars(900, monday.Unix(), 1800, 8, 0, 0), "auto", "week", true},
		{"a stock's hours", sessionBars(monday, 90, 3600, 8), "auto", "week", false},
		{"hourly, a hole at the start", stray, "auto", "week", true},
		{"daily", synthBars(400, monday.Unix(), day, 8, 0, 0), "auto", "month", true},
		{"daily from mid month", synthBars(400, monday.Unix()+9*day, day, 8, 0, 0), "auto", "month", false},
		{"weekly", synthBars(400, monday.Unix(), 7*day, 8, 0, 0), "auto", "month", true},
		{"weekly, a live bar", live, "auto", "month", true},
		{"monthly", monthBars(60), "auto", "month", true},
		{"daily by the year", synthBars(900, monday.Unix(), day, 8, 0, 0), "year", "year", true},
	} {
		for _, typ := range []string{"", "Traditional", "Fibonacci", "Woodie", "Classic", "DM", "Camarilla"} {
			params := map[string]any{"period": c.per}
			if typ != "" {
				params["type"] = typ
			} else {
				typ = "Traditional"
			}
			res := mustCompute(t, "pivots", c.bars, params)
			key := func(b series.Candle) string { return period[c.want](time.Unix(b.Time, 0).UTC()) }
			var groups [][]series.Candle
			bar := 0
			for i, b := range c.bars {
				if i == 0 || key(b) != key(c.bars[i-1]) {
					groups = append(groups, nil)
				}
				groups[len(groups)-1] = append(groups[len(groups)-1], b)
			}
			for g, group := range groups {
				var want map[string]float64
				if g > 1 || g == 1 && c.whole {
					prev := groups[g-1]
					h, l := math.Inf(-1), math.Inf(1)
					for _, b := range prev {
						h, l = math.Max(h, b.High), math.Min(l, b.Low)
					}
					want = pivotLevels(typ, prev[0].Open, h, l, prev[len(prev)-1].Close, group[0].Open)
				}
				for range group {
					for _, k := range []string{"p", "r1", "r2", "r3", "r4", "r5", "s1", "s2", "s3", "s4", "s5"} {
						w, has := want[k]
						if !has {
							w = math.NaN()
						}
						if v := res.Get(k); len(v) != len(c.bars) || !same(v[bar], w, 1e-9) {
							t.Fatalf("%s, %s, %s at bar %d: %v, want %v", c.name, typ, k, bar, append(v, nan)[min(bar, len(v))], w)
						}
					}
					bar++
				}
			}
		}
	}
}

// A layout that has 365 from before it was scaled can't say that it is to stay; the other input does.
func TestHistoricalVolatilityKeepsA365ThatWasChosen(t *testing.T) {
	bars := synthBars(200, time.Date(2020, 1, 6, 0, 0, 0, 0, time.UTC).Unix(), 7*86400, 4, 0, 0)
	last := func(params map[string]any) float64 {
		v := mustCompute(t, "hv", bars, params).Get("value")
		return v[len(v)-1]
	}
	scaled, kept := last(map[string]any{"annual": 365.0}), last(map[string]any{"annual": 365.0, "weekly": "365"})
	if !same(last(nil), scaled, 1e-12) || !same(kept, scaled*math.Sqrt(7), 1e-12) {
		t.Errorf("left alone %v, 365 saved %v, 365 chosen %v", last(nil), scaled, kept)
	}
	if v := last(map[string]any{"annual": 52.0, "weekly": "365"}); !same(v, kept*math.Sqrt(52.0/365), 1e-12) {
		t.Errorf("52 gives %v", v)
	}
}

// Without an interval the gaps under a minute don't count, and with one the bars' times don't at all.
func TestTheIntervalOfBarsASecondApart(t *testing.T) {
	var at []int64
	for d := range int64(60) {
		for k := range 1 + d%4 {
			at = append(at, 1_700_006_400+d*3600+k)
		}
	}
	bars := synthBars(len(at), 0, 1, 3, 0, 0)
	for i := range bars {
		bars[i].Time = at[i]
	}
	if s := barStep(bars); s <= 3500 || s > 3600 {
		t.Errorf("an hour's bricks are %d s apart", s)
	}
	if s := barStep(bars[2:3]); s != 86400 {
		t.Errorf("one bar: %d", s)
	}
	if s := barStep(synthBars(50, 1_700_006_400, 5, 3, 0, 0)); s != 60 {
		t.Errorf("bars of 5 seconds: %d", s)
	}
	var told []int64
	calc := func(b []series.Candle, p Params) (*Result, error) {
		told = append(told, p.Step())
		if in := p.Inputs(); len(in) != 0 {
			t.Errorf("the inputs have %v", in)
		}
		return value(nans(len(b)))
	}
	if _, err := RegisterSpec(map[string]any{"id": "custom:step", "name": "Step", "outputs": []any{map[string]any{"key": "value"}}, "calc": CalcFunc(calc)}); err != nil {
		t.Fatal(err)
	}
	defer Unregister("custom:step")
	told = nil // the check's own run
	Compute("custom:step", bars, nil)
	ComputeOn("custom:step", bars, nil, On{Tf: "4h"})
	ComputeOn("custom:step", bars, nil, On{Tf: "nonsense"})
	if fmt.Sprint(told) != "[0 14400 0]" {
		t.Errorf("told %v", told)
	}
}
