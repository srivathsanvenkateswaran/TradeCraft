package indicators

import (
	"context"
	"fmt"
	"math"
	"slices"
	"testing"
	"time"

	"tradecraft/internal/series"
	"tradecraft/internal/state"
	"tradecraft/internal/ta"
)

var none = math.NaN()

func TestMapToChart(t *testing.T) {
	const h = 3600
	hb := []series.Candle{{Time: 0}, {Time: 4 * h}, {Time: 8 * h}}
	var cb []series.Candle
	for i := range 11 {
		cb = append(cb, series.Candle{Time: int64(i) * h})
	}
	ext := 2
	res := &ta.Result{
		Series:        map[string][]float64{"value": {10, 20, 30}, "short": {1, 2}},
		Markers:       []ta.Marker{{Time: 0, Shape: "circle"}},
		Colors:        []string{"#a", "#b", "#c"},
		BarColors:     []string{"", "#y", "#z"},
		Breaks:        []bool{true, true, false},
		ExtendBars:    &ext,
		VolumeProfile: &ta.VolumeProfileSettings{Rows: 24},
		Extra:         map[string]any{"state": []any{"a", "b", "c"}, "note": "kept"},
	}
	// It is 10:30: the 4h bar from 8 is forming, and so is the hour from 10.
	const now = 10*h + h/2
	on := MapToChart(res, Bars{List: hb, Tf: "4h"}, Bars{List: cb, Tf: "1h"}, true, now)
	// Hour 3 closes the first 4h bar and hour 7 the second. The line goes through the others.
	if want := []float64{none, none, none, 10, none, none, none, 20, none, none, none}; !sameFloats(on.Shown.Series["value"], want) {
		t.Errorf("waiting: %v, want %v", on.Shown.Series["value"], want)
	}
	if want := []bool{true, true, true, false, true, true, true, false, true, true, true}; !slices.Equal(on.Through, want) {
		t.Errorf("the line goes through %v", on.Through)
	}
	if want := []float64{none, none, none, 10, 10, 10, 10, 20, 20, 20, 20}; !sameFloats(on.Known.Series["value"], want) {
		t.Errorf("waiting, what was known: %v, want %v", on.Known.Series["value"], want)
	}
	if want := []bool{false, false, false, true, false, false, false, true, false, false, false}; !slices.Equal(on.Shown.Breaks, want) {
		t.Errorf("waiting, breaks %v", on.Shown.Breaks)
	}

	live := MapToChart(res, Bars{List: hb, Tf: "4h"}, Bars{List: cb, Tf: "1h"}, false, now)
	got := live.Shown
	// Without waiting the hours hold the last closed value, and the newest alone has the forming one.
	if want := []float64{none, none, none, 10, 10, 10, 10, 20, 20, 20, 30}; !sameFloats(got.Series["value"], want) {
		t.Errorf("value %v, want %v", got.Series["value"], want)
	}
	if live.Through != nil || live.Known != got {
		t.Errorf("without waiting the line goes through %v", live.Through)
	}
	if !slices.Equal(got.Series["short"], []float64{1, 2}) {
		t.Errorf("a series shorter than the bars is kept as it is: %v", got.Series["short"])
	}
	if got.Markers != nil {
		t.Errorf("markers kept: %v", got.Markers)
	}
	if want := []string{"", "", "", "#a", "#a", "#a", "#a", "#b", "#b", "#b", "#c"}; !slices.Equal(got.Colors, want) {
		t.Errorf("colours %v", got.Colors)
	}
	if want := []string{"", "", "", "", "", "", "", "#y", "#y", "#y", "#z"}; !slices.Equal(got.BarColors, want) {
		t.Errorf("bar colours %v", got.BarColors)
	}
	// A break is where the value arrives, not on each bar that holds it.
	if want := []bool{false, false, false, true, false, false, false, true, false, false, false}; !slices.Equal(got.Breaks, want) {
		t.Errorf("breaks %v", got.Breaks)
	}
	if got.ExtendBars != res.ExtendBars || got.VolumeProfile != res.VolumeProfile {
		t.Errorf("the settings that aren't per bar weren't kept")
	}
	if st, _ := got.Extra["state"].([]any); len(st) != 11 || st[2] != nil || st[3] != "a" || st[10] != "c" {
		t.Errorf("extra array %v", got.Extra["state"])
	}
	if got.Extra["note"] != "kept" {
		t.Errorf("extra value %v", got.Extra["note"])
	}
	if !slices.Equal(res.Series["value"], []float64{10, 20, 30}) || res.Markers == nil {
		t.Errorf("MapToChart changed its input")
	}

	// The last 4h bar has closed only when its bars came after its end.
	cb = append(cb, series.Candle{Time: 11 * h})
	for at, want := range map[int64]float64{12*h - 1: none, 12 * h: 30} {
		if v := MapToChart(res, Bars{List: hb, Tf: "4h"}, Bars{List: cb, Tf: "1h"}, true, at).Shown.Series["value"][11]; !sameFloats([]float64{v}, []float64{want}) {
			t.Errorf("as of %d the hour that closes the 4h bar has %v, want %v", at, v, want)
		}
	}
}

// A stock's day ends with its last bar, and a month with its own last day.
func TestMapToChartWithGaps(t *testing.T) {
	at := func(m time.Month, d, h int) int64 { return time.Date(2024, m, d, h, 0, 0, 0, time.UTC).Unix() }
	bars := func(ts ...int64) []series.Candle {
		out := make([]series.Candle, len(ts))
		for i, x := range ts {
			out[i].Time = x
		}
		return out
	}
	day := ta.NewResult().Set("value", []float64{1, 2, 3})
	// Thursday, Friday and Monday, three hours each.
	hb := bars(at(1, 4, 14), at(1, 5, 14), at(1, 8, 14))
	cb := bars(at(1, 4, 14), at(1, 4, 15), at(1, 4, 16), at(1, 5, 14), at(1, 5, 15), at(1, 5, 16), at(1, 8, 14), at(1, 8, 15))
	for _, c := range []struct {
		wait bool
		want []float64
	}{{true, []float64{none, none, 1, none, none, 2, none, none}}, {false, []float64{none, none, 1, 1, 1, 2, 2, 3}}} {
		if got := MapToChart(day, Bars{List: hb, Tf: "1D"}, Bars{List: cb, Tf: "1h"}, c.wait, at(1, 8, 15)+60).Shown.Series["value"]; !sameFloats(got, c.want) {
			t.Errorf("days, wait %v: %v, want %v", c.wait, got, c.want)
		}
	}
	// January has 31 days and February 29.
	hb = bars(at(1, 1, 0), at(2, 1, 0), at(3, 1, 0))
	cb = bars(at(1, 30, 0), at(1, 31, 0), at(2, 1, 0), at(2, 28, 0), at(2, 29, 0), at(3, 1, 0))
	if got, want := MapToChart(day, Bars{List: hb, Tf: "1M"}, Bars{List: cb, Tf: "1D"}, true, at(3, 1, 12)).Shown.Series["value"], []float64{none, 1, none, none, 2, none}; !sameFloats(got, want) {
		t.Errorf("months: %v, want %v", got, want)
	}
	if got, want := MapToChart(day, Bars{List: hb[:2], Tf: "1M"}, Bars{List: cb[:5], Tf: "1D"}, true, at(2, 29, 23)).Shown.Series["value"], []float64{none, 1, none, none, none}; !sameFloats(got, want) {
		t.Errorf("the last day of February isn't over: %v, want %v", got, want)
	}
	// The day the clocks go back has 25 hours: its value isn't known in the 24th.
	hb = bars(at(11, 2, 4), at(11, 3, 4), at(11, 4, 5))
	cb = bars(at(11, 4, 2), at(11, 4, 3), at(11, 4, 4), at(11, 4, 5))
	if got, want := MapToChart(day, Bars{List: hb, Tf: "1D"}, Bars{List: cb, Tf: "1h"}, true, at(11, 4, 6)).Shown.Series["value"], []float64{none, none, 2, none}; !sameFloats(got, want) {
		t.Errorf("a day of 25 hours: %v, want %v", got, want)
	}
	// A chart without a bar inside the higher one has the value on its next.
	hb = bars(0, 3600, 7200)
	cb = bars(0, 1800, 7200)
	if got, want := MapToChart(day, Bars{List: hb, Tf: "1h"}, Bars{List: cb, Tf: "30m"}, false, 7300).Shown.Series["value"], []float64{none, 1, 3}; !sameFloats(got, want) {
		t.Errorf("a hole: %v, want %v", got, want)
	}
}

// grouped are bars put together n at a time from the bar at the start of a group on.
func grouped(bars []series.Candle, n int) []series.Candle {
	var out []series.Candle
	for i, b := range bars {
		if i%n == 0 {
			out = append(out, b)
			continue
		}
		g := &out[len(out)-1]
		g.High, g.Low, g.Close, g.Volume = math.Max(g.High, b.High), math.Min(g.Low, b.Low), b.Close, g.Volume+b.Volume
	}
	return out
}

// No bar's value ever comes from a bar after it: what a chart shows on a bar once it has closed is what it showed
// with no bar after it, in every one of its past moments. That goes for an indicator built on it too.
func TestAHigherTimeframeNeverLooksAhead(t *testing.T) {
	start := int64(1_700_006_400)
	bars := testBars(150, start, 3600)
	for _, live := range []bool{false, true} {
		rsi := spec("r", "rsi", map[string]any{"length": 5.0})
		rsi.TF, rsi.Live = "4h", live
		st := spec("t", "supertrend", nil)
		st.TF, st.Live = "4h", live
		child := spec("s", "ema", map[string]any{"length": 3.0, "source": "ind:r:value"})
		at := func(n int) []Result {
			now := start + int64(n)*3600
			res, err := RunAsOf(context.Background(), Registry{}, []Spec{rsi, st, child}, bars[:n], "1h",
				func(string) ([]series.Candle, error, bool) { return grouped(bars[:n], 4), nil, true }, Times{AsOf: func(string) int64 { return now }}, nil)
			if err != nil {
				t.Fatal(err)
			}
			return res
		}
		last := at(len(bars))
		seen := 0
		for n := 40; n < len(bars); n++ {
			for k, r := range at(n) {
				for _, l := range r.Lines {
					then, now := l.Values[:n-1], lineOf(t, last[k], l.Key).Values[:n-1]
					if !sameFloats(then, now) {
						i := 0
						for j := range then {
							if !sameFloats(then[j:j+1], now[j:j+1]) {
								i = j
								break
							}
						}
						t.Fatalf("live %v: %s.%s with %d bars: bar %d had %v and has %v later", live, r.Spec.ID, l.Key, n, i, then[i], now[i])
					}
					// The newest bar has the forming value only when it isn't waited for.
					if v := l.Values[n-1]; !math.IsNaN(v) {
						seen++
						if !live && r.Spec.TF != "" && n%4 != 0 {
							t.Fatalf("%s.%s: the 4h bar of bar %d isn't closed, and it has %v", r.Spec.ID, l.Key, n-1, v)
						}
					}
				}
			}
		}
		if seen == 0 {
			t.Error("no value at all")
		}
	}
}

func TestTheWaitForTimeframeClosesIsReadFromTheState(t *testing.T) {
	for js, live := range map[string]bool{``: false, `,"tfWait":true`: false, `,"tfWait":false`: true} {
		st, err := state.Parse([]byte(fmt.Sprintf(`{"panes":[{"indicators":[{"uid":"a","id":"rsi","tf":"4h"%s}]}]}`, js)))
		if err != nil {
			t.Fatal(err)
		}
		if got := SpecsOf(st.Panes[0].Indicators)[0].Live; got != live {
			t.Errorf("%q: live %v", js, got)
		}
	}
}

// AAPL's 3D bars of December 2026 hold sessions: 8 Dec (8, 9, 10), 11 Dec (11, 14, 15) and 16 Dec (16, 17, 18). On a
// daily chart, with "wait for timeframe closes", each bar's value arrives on the day of its last session.
func TestStockThreeDaysArriveOnTheirLastSession(t *testing.T) {
	d := func(s string) int64 {
		at, _ := time.Parse(time.DateOnly, s)
		return at.Unix()
	}
	var cb []series.Candle
	for _, s := range []string{"2026-12-08", "2026-12-09", "2026-12-10", "2026-12-11", "2026-12-14", "2026-12-15", "2026-12-16", "2026-12-17", "2026-12-18"} {
		cb = append(cb, series.Candle{Time: d(s)})
	}
	hb := []series.Candle{{Time: d("2026-12-08")}, {Time: d("2026-12-11")}, {Time: d("2026-12-16")}}
	res := &ta.Result{Series: map[string][]float64{"value": {1, 2, 3}}}
	got := MapToChart(res, Bars{List: hb, Tf: "3D", Symbol: "NASDAQ:AAPL"}, Bars{List: cb, Tf: "1D", Symbol: "NASDAQ:AAPL"}, true, d("2027-01-01"))
	v := got.Shown.Series["value"]
	want := []float64{none, none, 1, none, none, 2, none, none, 3}
	for i := range want {
		if math.IsNaN(want[i]) != math.IsNaN(v[i]) || !math.IsNaN(want[i]) && want[i] != v[i] {
			t.Fatalf("values on the daily bars %v, want %v", v, want)
		}
	}
	// The classic page's closes of the same bars: the close of the third session of each.
	closes := ta.Closes(hb, ta.On{Symbol: "NASDAQ:AAPL", Tf: "3D"})
	for i, s := range []string{"2026-12-10", "2026-12-15", "2026-12-18"} {
		if want := d(s) + 21*3600; closes[i] != want {
			t.Errorf("3D bar %d closes at %s, want %s", i, time.Unix(closes[i], 0).UTC(), time.Unix(want, 0).UTC())
		}
	}
}

// In 2022 the holiday table has no dates, so the sessions can't be counted: the 3D bar of 14 Jan holds 14, 18 and
// 19 Jan (17 Jan was Martin Luther King Day), and its value must not show before the 19th, the next bar's start
// being its end.
func TestStockThreeDaysBeforeTheTableWaitForTheNextBar(t *testing.T) {
	d := func(s string) int64 {
		at, _ := time.Parse(time.DateOnly, s)
		return at.Unix()
	}
	var cb []series.Candle
	for _, s := range []string{"2022-01-11", "2022-01-12", "2022-01-13", "2022-01-14", "2022-01-18", "2022-01-19", "2022-01-20", "2022-01-21", "2022-01-24"} {
		cb = append(cb, series.Candle{Time: d(s)})
	}
	hb := []series.Candle{{Time: d("2022-01-11")}, {Time: d("2022-01-14")}, {Time: d("2022-01-20")}}
	res := &ta.Result{Series: map[string][]float64{"value": {1, 2, 3}}}
	got := MapToChart(res, Bars{List: hb, Tf: "3D", Symbol: "NASDAQ:AAPL"}, Bars{List: cb, Tf: "1D", Symbol: "NASDAQ:AAPL"}, true, d("2023-01-01"))
	v := got.Shown.Series["value"]
	want := []float64{none, none, 1, none, none, 2, none, none, 3}
	for i := range want {
		if math.IsNaN(want[i]) != math.IsNaN(v[i]) || !math.IsNaN(want[i]) && want[i] != v[i] {
			t.Fatalf("values on the daily bars %v, want %v", v, want)
		}
	}
}
