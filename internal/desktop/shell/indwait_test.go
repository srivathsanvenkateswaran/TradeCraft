package shell

import (
	"math"
	"strings"
	"testing"
	"time"

	"tradecraft/internal/series"
	"tradecraft/internal/ta"
)

// dailyEMA is an EMA of daily bars on an hourly chart, with more in its entry.
func dailyEMA(more string) string {
	return `{"panes":[{"symbol":"A:ONE","tf":"1h","indicators":[{"uid":"e1","id":"ema","params":{"length":5},"tf":"1D"` + more + `}]}],"settings":{"volume":false}}`
}

// The wait for a timeframe's closes is on unless the layout says otherwise: the newest bar has no value then, and
// with it off the forming day's.
func TestTheNewestBarWaitsForTheTimeframe(t *testing.T) {
	last := len(openBars) - 1
	for more, live := range map[string]bool{``: false, `,"tfWait":true`: false, `,"tfWait":false`: true} {
		ts := openStudies(t, dailyEMA(more), func(f *fakeData) { f.tfBars = map[string][]series.Candle{"1D": dailyBars(60)} })
		for deadline := time.Now().Add(5 * time.Second); studyByID(t, ts.chart, "e1").Pending && time.Now().Before(deadline); {
			time.Sleep(time.Millisecond)
			waitForStudies(t, ts)
		}
		sr := studyByID(t, ts.chart, "e1").Series[0]
		if got := finiteAt(sr.Values, last); got != live {
			t.Errorf("%q: the newest bar has a value: %v", more, got)
		}
		for i, b := range openBars[:last] {
			closes := time.Unix(b.Time+3600, 0).UTC().Hour() == 0
			if finiteAt(sr.Values, i) != (closes || live) && i > 24 {
				t.Errorf("%q: the bar of %v has %v", more, time.Unix(b.Time, 0).UTC(), sr.Values[i])
				break
			}
			if through := i < len(sr.Through) && sr.Through[i]; through != (!live && !closes) {
				t.Errorf("%q: the line goes through the bar of %v: %v", more, time.Unix(b.Time, 0).UTC(), through)
				break
			}
		}
	}
}

// In replay no bar shows a higher timeframe's value from after its own end, or the replay's moment.
func TestNoLookAheadInAReplaysHigherTimeframe(t *testing.T) {
	four := replayBars()["4h"]
	closes := make([]float64, len(four))
	for i, b := range four {
		closes[i] = b.Close
	}
	// The EMA of what had closed by then: an average only looks back.
	ema := ta.EMA(closes, 5)
	for _, wait := range []string{"true", "false"} {
		ts := replayShell(t, `{"panes":[{"symbol":"BINANCE:BTCUSDT","tf":"1h","indicators":[{"uid":"e1","id":"ema","params":{"length":5},"tf":"4h","tfWait":`+wait+`}]}]}`, nil)
		waitReplay(t, ts)
		ts.startAt(0, 301)
		waitReplay(t, ts)
		for deadline := time.Now().Add(5 * time.Second); studyByID(t, ts.slots[0].chart, "e1").Pending && time.Now().Before(deadline); {
			time.Sleep(5 * time.Millisecond)
			waitReplay(t, ts)
		}
		for step := range 9 {
			cut, ok := ts.cutOf(0)
			if !ok {
				t.Fatal("the chart left the replay")
			}
			v := studyByID(t, ts.slots[0].chart, "e1").Series[0].Values
			seen := 0
			for i, b := range openBars {
				if b.Time > cut {
					if i < len(v) {
						t.Fatalf("wait %s, step %d: %d values, and the replay is at bar %d", wait, step, len(v), i)
					}
					break
				}
				want, lands := math.NaN(), false
				for j, h := range four {
					if h.Time+4*3600 <= b.Time+3600 {
						want, lands = ema[j], h.Time+4*3600 > b.Time // within this bar, whose hours start at the half
					}
				}
				if wait == "true" && !lands {
					want = math.NaN()
				}
				if got := v[i]; got != want && !(math.IsNaN(got) && math.IsNaN(want)) {
					t.Fatalf("wait %s, step %d: bar %d has %v, want %v", wait, step, i, got, want)
				}
				if !math.IsNaN(want) {
					seen++
				}
			}
			if seen < 10 {
				t.Fatalf("wait %s: only %d values", wait, seen)
			}
			ts.forward(t)
		}
	}
}

// The box is under the timeframe, can be changed only for another timeframe than the chart's, shows at once and is
// written as tfWait false; waiting, and the chart's own timeframe, leave it out.
func TestTheWaitBoxInTheSettings(t *testing.T) {
	ts := openStudies(t, strings.Replace(dailyEMA(""), `,"tf":"1D"`, "", 1), func(f *fakeData) { f.tfBars = map[string][]series.Candle{"1D": dailyBars(60)} })
	settingsOf(t, ts, "e1")
	st := &ts.settings
	if !st.wait.Value || !st.wait.Disabled {
		t.Errorf("on the chart's timeframe the box is %v, disabled %v", st.wait.Value, st.wait.Disabled)
	}
	pressButton(t, ts, "Same as chart (1h)")
	pressText(t, ts, "1D")
	ts.w.Frame()
	if st.wait.Disabled {
		t.Error("the box can't be changed for daily bars")
	}
	pressText(t, ts, waitLabel)
	ts.w.Frame()
	if in := ts.shown.Indicators[0]; in.TFWait == nil || *in.TFWait {
		t.Error("the chart doesn't show the change")
	}
	pressButton(t, ts, "Ok")
	if in := paneIndicators(t, ts)[0]; !isJSON(t, in, `{"uid":"e1","id":"ema","params":{"length":5,"source":"close"},"colors":{"value":"#2962ff"},"tf":"1D","tfWait":false}`) {
		t.Errorf("the EMA is %v", in)
	}
	settingsOf(t, ts, "e1")
	if st.wait.Value {
		t.Error("the box is on again")
	}
	pressText(t, ts, waitLabel)
	pressButton(t, ts, "Ok")
	if in := paneIndicators(t, ts)[0]; !isJSON(t, in, `{"uid":"e1","id":"ema","params":{"length":5,"source":"close"},"colors":{"value":"#2962ff"},"tf":"1D"}`) {
		t.Errorf("waiting again, the EMA is %v", in)
	}
}

// A stock's 4h bars are built from 1h bars that open at half past. Each 4h close is on the chart bar that had that
// price, on the live chart and in a replay, and on no bar before it.
func TestABuiltTimeframeClosesWithItsLastHour(t *testing.T) {
	four := series.Resample(openBars, series.MustParseTf("4h"))
	// Each hour in quarters, of which only the last has its close.
	var quarters []series.Candle
	for _, b := range openBars {
		for q := range int64(4) {
			c := b
			if c.Time += q * 900; q < 3 {
				c.Close = b.Open
			}
			quarters = append(quarters, c)
		}
	}
	for _, chart := range []string{"15m", "1h", "2h"} {
		shown := openBars
		// The 4h bar that has the hour or quarter that opens at t.
		bucket := func(t int64) int64 { return ((t-1800)/3600*3600 + 1800) / 14400 }
		late := map[string]int64{"4h": 1800}
		switch chart {
		case "15m":
			shown = quarters
		case "2h":
			shown, late[chart] = series.Resample(openBars, series.MustParseTf(chart)), 1800
			bucket = func(t int64) int64 { return t / 14400 }
		}
		setup := func(f *fakeData) {
			f.tfBars, f.late = map[string][]series.Candle{"1h": openBars, chart: shown, "4h": four}, late
		}
		ts := replayShell(t, `{"panes":[{"symbol":"A:ONE","tf":"`+chart+`","indicators":[{"uid":"c1","id":"sma","params":{"length":1},"tf":"4h"},{"uid":"c2","id":"sma","params":{"length":1},"tf":"4h","tfWait":false}]}]}`, setup)
		check := func(how string, n int) {
			t.Helper()
			for deadline := time.Now().Add(5 * time.Second); studyByID(t, ts.slots[0].chart, "c1").Pending && time.Now().Before(deadline); {
				time.Sleep(5 * time.Millisecond)
				waitReplay(t, ts)
			}
			v, seen := studyByID(t, ts.slots[0].chart, "c1").Series[0].Values, 0
			for i, b := range shown[:n] {
				// The bar that has the last hour of its 4h bar, which closes it.
				end := i+1 < len(shown) && bucket(b.Time) != bucket(shown[i+1].Time)
				if end {
					seen++
				}
				if finiteAt(v, i) != end || end && v[i] != b.Close {
					t.Fatalf("%s, %s: bar %d of %v has %v, its close is %v", chart, how, i, time.Unix(b.Time, 0).UTC(), v[i], b.Close)
				}
			}
			if seen < 10 {
				t.Errorf("%s, %s: %d values", chart, how, seen)
			}
			// Without the wait, a bar in a replay shows the last 4h close there was, and none to come.
			last := math.NaN()
			for i := range n {
				if finiteAt(v, i) {
					last = v[i]
				}
			}
			if w := studyByID(t, ts.slots[0].chart, "c2").Series[0].Values; how == "replay" && w[n-1] != last {
				t.Fatalf("%s: without the wait, bar %d of %v has %v, the last close is %v", chart, n-1, time.Unix(shown[n-1].Time, 0).UTC(), w[n-1], last)
			}
		}
		waitReplay(t, ts)
		check("live", len(shown)-1)
		ts.startAt(0, 200)
		waitReplay(t, ts)
		for range 20 {
			cut, ok := ts.cutOf(0)
			if !ok {
				t.Fatal("the chart left the replay")
			}
			n := 0
			for n < len(shown) && shown[n].Time <= cut {
				n++
			}
			check("replay", n)
			ts.forward(t)
		}
	}
}
