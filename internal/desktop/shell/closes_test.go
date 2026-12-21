package shell

import (
	"context"
	"errors"
	"image"
	"math"
	"sync/atomic"
	"testing"
	"time"

	"tradecraft/internal/desktop/replay"
	"tradecraft/internal/series"
	"tradecraft/internal/ta"
)

// dailyOnFive is Apple's 5m chart with a moving average of one day's closes on it, which is the day's close.
const dailyOnFive = `{"panes":[{"symbol":"US:AAPL","tf":"5m","indicators":[{"uid":"d1","id":"sma","tf":"1D","params":{"length":1}}]}]}`

// appleBars are 5m and daily bars of Monday and Tuesday, 14 and 15 December 2026, 09:30 to 16:00 New York (14:30 to
// 21:00 UTC). The days close at 201 and 202.
func appleBars() map[string][]series.Candle {
	monday := time.Date(2026, 12, 14, 0, 0, 0, 0, time.UTC).Unix()
	bar := func(at int64, p float64) series.Candle {
		return series.Candle{Time: at, Open: p, High: p + 1, Low: p - 1, Close: p, Volume: 10}
	}
	out := map[string][]series.Candle{}
	for d := range int64(2) {
		day := monday + d*86400
		for m := int64(14*60 + 30); m < 21*60; m += 5 {
			out["5m"] = append(out["5m"], bar(day+m*60, 100+float64(m%7)))
		}
		out["1D"] = append(out["1D"], bar(day, float64(201+d)))
	}
	return out
}

// Nothing live comes after the close. The day's bar is asked for again a minute after it, and then the day's value
// is on the day's last bar, the same evening and not at midnight UTC.
func TestADaysValueComesWithTheClose(t *testing.T) {
	for _, c := range []struct {
		name string
		kind series.Freshness
		due  time.Time // when the newest day counts
	}{
		{"live", series.Freshness{Kind: series.Live}, time.Date(2026, 12, 15, 21, 1, 0, 0, time.UTC)},
		{"20 minutes late", series.Freshness{Kind: series.Delayed, DelayMin: 20}, time.Date(2026, 12, 15, 21, 21, 0, 0, time.UTC)},
		{"of an unknown delay", series.Freshness{Kind: series.UnknownDelay}, time.Date(2026, 12, 15, 21, 21, 0, 0, time.UTC)},
	} {
		t.Run(c.name, func(t *testing.T) {
			quiet(t)
			var now atomic.Int64
			now.Store(time.Date(2026, 12, 15, 20, 59, 0, 0, time.UTC).Unix())
			var fail atomic.Bool
			var asked, final atomic.Int32
			ts := openTestShellWith(t, dailyOnFive, &memPrefs{}, image.Pt(1280, 800), 1, func(f *fakeData, cfg *Config) {
				f.noLive = true
				f.tfBars = appleBars()
				f.fresh = c.kind
				f.answer = func(_ context.Context, _, tf string, _ int) ([]series.Candle, bool, error) {
					if tf == "1D" {
						asked.Add(1)
						if fail.Load() {
							return nil, false, errors.New("no answer")
						}
					}
					bars := appleBars()[tf]
					if v := final.Load(); v != 0 && tf == "1D" {
						bars[1].Close = float64(v)
					}
					return bars, false, nil
				}
				cfg.Now = func() time.Time { return time.Unix(now.Load(), 0) }
			})
			values := func() []float64 {
				waitForStudies(t, ts)
				s := studyByID(t, ts.chart, "d1")
				if len(s.Series) == 0 {
					return nil
				}
				return s.Series[0].Values
			}
			last := func() float64 { v := values(); return v[len(v)-1] }
			// landed is whether the day's load in flight has ended and its end is recorded: a failure counts its
			// minute from then, by the clock at that moment.
			landed := func() bool {
				ts.studies.mtfMu.Lock()
				defer ts.studies.mtfMu.Unlock()
				e := ts.studies.mtf[mtfKey{"US:AAPL", "1D"}]
				return e != nil && !e.loading
			}
			waitFor(t, ts, "the daily bars", func() bool { return len(values()) > 0 })
			if v := values(); v[77] != 201 || !math.IsNaN(v[155]) || len(v) != 156 {
				t.Fatalf("before the close: Monday's last bar has %v, Tuesday's %v", v[77], v[155])
			}
			n := asked.Load()
			now.Store(c.due.Unix() - 1)
			if v := last(); !math.IsNaN(v) || asked.Load() != n {
				t.Errorf("a second too early: %v, asked %d times", v, asked.Load()-n)
			}
			// Asked for another reason in the meantime, the day isn't over in prices that are late.
			if c.kind.Kind != series.Live {
				now.Store(c.due.Unix() - 61)
				ts.studies.mtfMu.Lock()
				ts.loadMTF(&ts.studies, mtfKey{"US:AAPL", "1D"}, ts.studies.mtf[mtfKey{"US:AAPL", "1D"}], false)
				ts.studies.mtfMu.Unlock()
				waitFor(t, ts, "the question", func() bool { return asked.Load() == n+1 })
				waitFor(t, ts, "the answer", landed)
				ts.w.Frame()
				if v := last(); !math.IsNaN(v) {
					t.Errorf("a second before its prices are in, Tuesday has %v", v)
				}
				n = asked.Load()
			}
			// A source that doesn't answer leaves what there is, and is asked again a minute after the failure. The
			// clock moves on only once the failure is in: the minute is counted from it, and a failure that came in
			// after the clock moved would put the next question a minute after that, at a moment this clock never
			// reaches. Until then the source may also not have read fail.
			fail.Store(true)
			now.Store(c.due.Unix())
			waitFor(t, ts, "the failure", func() bool { return asked.Load() == n+1 && landed() })
			waitForStudies(t, ts)
			if v := values(); v[77] != 201 || asked.Load() != n+1 {
				t.Errorf("without an answer Monday's value is %v, asked %d times", v[77], asked.Load()-n)
			}
			fail.Store(false)
			now.Add(61)
			waitFor(t, ts, "Tuesday's value", func() bool { return last() == 202 })
			// What that answer had may have been from before the last price: it is asked for once more, half an hour
			// after the first time, and then no more.
			final.Store(250)
			now.Store(c.due.Unix() + 1799)
			if v := last(); v != 202 || asked.Load() != n+2 {
				t.Errorf("a second before the second question: %v, asked %d times", v, asked.Load()-n)
			}
			now.Store(c.due.Unix() + 1800)
			waitFor(t, ts, "the corrected value", func() bool { return last() == 250 })
			now.Add(36000)
			if last(); asked.Load() != n+3 {
				t.Errorf("asked %d times", asked.Load()-n)
			}
		})
	}
}

// A replay has the same value on the same bar, and not on the one before.
func TestAReplayHasADaysValueAtTheClose(t *testing.T) {
	ts := replayShell(t, dailyOnFive, func(f *fakeData) { f.tfBars = appleBars() })
	waitReplay(t, ts)
	for i, want := range map[int]float64{76: math.NaN(), 77: 201, 78: math.NaN(), 155: 202} {
		ts.startAt(0, i)
		waitReplay(t, ts)
		waitFor(t, ts, "the values", func() bool { return len(studyByID(t, ts.chart, "d1").Series) > 0 || math.IsNaN(want) })
		got := math.NaN()
		if s := studyByID(t, ts.chart, "d1").Series; len(s) > 0 {
			got = s[0].Values[i]
		}
		if got != want && !(math.IsNaN(got) && math.IsNaN(want)) {
			t.Errorf("cut at bar %d, which ends at %v: %v, want %v", i, time.Unix(replay.End(appleBars()["5m"][i].Time, "5m"), 0).UTC(), got, want)
		}
	}
}

// Every indicator is told the chart's symbol and the interval of the bars it is given, on the chart's bars, on
// another's line and on a higher timeframe.
func TestIndicatorsAreToldTheSymbol(t *testing.T) {
	ts := openStudies(t, `{"panes":[{"symbol":"AAPL","tf":"5m","indicators":[{"uid":"v1","id":"vwap","params":{}},`+
		`{"uid":"e1","id":"ema","params":{"source":"ind:v1:value"}},{"uid":"d1","id":"sma","tf":"1D","params":{"length":1}}]}]}`,
		func(f *fakeData) { f.symbolAs, f.tfBars = "US:AAPL", appleBars() })
	waitFor(t, ts, "the daily run", func() bool { return len(studyByID(t, ts.chart, "d1").Series) > 0 })
	seen := map[ta.On]bool{}
	for _, c := range ts.data.computes() {
		seen[c.On] = true
	}
	if len(seen) != 2 || !seen[ta.On{Symbol: "US:AAPL", Tf: "5m"}] || !seen[ta.On{Symbol: "US:AAPL", Tf: "1D"}] {
		t.Errorf("told %v", seen)
	}
}

// A source that doesn't answer after a close is asked again after one minute, two, four and eight, and every fifteen
// from then on. An answer starts that over.
func TestAFailingSourceIsAskedLessAndLess(t *testing.T) {
	quiet(t)
	due := time.Date(2026, 12, 15, 21, 1, 0, 0, time.UTC).Unix()
	var now atomic.Int64
	now.Store(due - 60)
	var fail atomic.Bool
	var asked atomic.Int32
	ts := openTestShellWith(t, dailyOnFive, &memPrefs{}, image.Pt(1280, 800), 1, func(f *fakeData, cfg *Config) {
		f.noLive = true
		f.fresh = series.Freshness{Kind: series.Live}
		f.answer = func(_ context.Context, _, tf string, _ int) ([]series.Candle, bool, error) {
			if tf == "1D" {
				asked.Add(1)
				if fail.Load() {
					return nil, false, errors.New("no answer")
				}
			}
			return appleBars()[tf], false, nil
		}
		cfg.Now = func() time.Time { return time.Unix(now.Load(), 0) }
	})
	idle := func() bool {
		ts.studies.mtfMu.Lock()
		defer ts.studies.mtfMu.Unlock()
		e := ts.studies.mtf[mtfKey{"US:AAPL", "1D"}]
		return e != nil && !e.loading && !e.at.IsZero()
	}
	waitFor(t, ts, "the daily bars", idle)
	waitForStudies(t, ts)
	fail.Store(true)
	n, at := asked.Load(), due
	for k, wait := range []int64{0, 60, 120, 240, 480, 900, 900} {
		at += wait
		now.Store(at - 1)
		if ts.settle(); wait > 0 && asked.Load() != n {
			t.Fatalf("try %d came before its time", k)
		}
		now.Store(at)
		n++
		waitFor(t, ts, "the question", func() bool { return asked.Load() == n && idle() })
	}
	fail.Store(false)
	now.Store(at + 900)
	waitFor(t, ts, "the answer", func() bool { return asked.Load() == n+1 && idle() })
	ts.studies.mtfMu.Lock()
	defer ts.studies.mtfMu.Unlock()
	if e := ts.studies.mtf[mtfKey{"US:AAPL", "1D"}]; e.fails != 0 || e.err != nil {
		t.Errorf("after an answer: %d failures, %v", e.fails, e.err)
	}
}

// A live refresh that fails five minutes before the close keeps the values there were, and the day's bar is still
// asked for after the close: the evening doesn't show an error in place of the daily line.
func TestALiveRefreshThatFailsBeforeTheClose(t *testing.T) {
	quiet(t)
	closes := time.Date(2026, 12, 15, 21, 0, 0, 0, time.UTC).Unix()
	var now atomic.Int64
	now.Store(closes - 7*60)
	var fail atomic.Bool
	var asked atomic.Int32
	ts := openTestShellWith(t, dailyOnFive, &memPrefs{}, image.Pt(1280, 800), 1, func(f *fakeData, cfg *Config) {
		f.noLive = true
		f.fresh = series.Freshness{Kind: series.Live}
		f.answer = func(_ context.Context, _, tf string, _ int) ([]series.Candle, bool, error) {
			if tf == "1D" {
				asked.Add(1)
				if fail.Load() {
					return nil, false, errors.New("no answer")
				}
			}
			return appleBars()[tf], false, nil
		}
		cfg.Now = func() time.Time { return time.Unix(now.Load(), 0) }
	})
	idle := func() bool {
		ts.studies.mtfMu.Lock()
		defer ts.studies.mtfMu.Unlock()
		e := ts.studies.mtf[mtfKey{"US:AAPL", "1D"}]
		return e != nil && !e.loading && !e.at.IsZero()
	}
	values := func() []float64 {
		waitForStudies(t, ts)
		if s := studyByID(t, ts.chart, "d1"); len(s.Series) > 0 {
			return s.Series[0].Values
		}
		return nil
	}
	waitFor(t, ts, "the daily bars", func() bool { return idle() && len(values()) > 0 })
	fail.Store(true)
	n := asked.Load()
	now.Store(closes - 5*60)
	ts.onLiveBars()
	waitFor(t, ts, "the live refresh", func() bool { return asked.Load() == n+1 && idle() })
	if v := values(); len(v) < 78 || v[77] != 201 {
		t.Errorf("after a failed live refresh Monday's value is gone: %v", studyByID(t, ts.chart, "d1").Err)
	}
	now.Store(closes)
	fail.Store(false)
	now.Store(closes + 61)
	waitFor(t, ts, "Tuesday's value", func() bool {
		v := values()
		return len(v) == 156 && v[77] == 201 && v[155] == 202
	})
}

// A replay started on Apple's 3D bar of 11 Dec 2026 starts where that bar ends, after its third session (14 and 15
// Dec are in it too): at 16 Dec, not at 11 Dec + 3 days.
func TestAReplayOnAStocksThreeDaysStartsAfterItsSessions(t *testing.T) {
	d := func(s string) int64 {
		at, _ := time.Parse(time.DateOnly, s)
		return at.Unix()
	}
	ts := replayShell(t, `{"panes":[{"symbol":"US:AAPL","tf":"3D"}]}`, func(f *fakeData) {
		f.tfBars = map[string][]series.Candle{"3D": {
			{Time: d("2026-12-08"), Open: 1, High: 2, Low: 1, Close: 2},
			{Time: d("2026-12-11"), Open: 2, High: 3, Low: 2, Close: 3},
			{Time: d("2026-12-16"), Open: 3, High: 4, Low: 3, Close: 4},
		}}
	})
	ts.replayFromTime(d("2026-12-11") + 3600)
	if got := ts.rp.sess.At; got != d("2026-12-16") {
		t.Errorf("the replay starts at %v, want 2026-12-16", time.Unix(got, 0).UTC())
	}
}

// Stepping a replay across Apple's 3D bar of 11 Dec 2026, which holds the sessions of 11, 14 and 15 Dec, never shows
// the 15 Dec close before 16 Dec: with no update interval the bar comes whole at 16 Dec, and with 1D it forms from
// the days that have ended.
func TestAReplayStepsAcrossAStocksThreeDaysInSessions(t *testing.T) {
	d := func(s string) int64 {
		at, _ := time.Parse(time.DateOnly, s)
		return at.Unix()
	}
	const late = 1515 // the 15 Dec close, and so the 11 Dec 3D bar's
	bar := func(day string, c float64) series.Candle {
		return series.Candle{Time: d(day), Open: c, High: c, Low: c, Close: c, Volume: 1}
	}
	for _, step := range []string{"", "1D"} {
		t.Run("step "+step, func(t *testing.T) {
			ts := openTestShellWith(t, `{"panes":[{"symbol":"US:AAPL","tf":"3D"}]}`, &memPrefs{}, image.Pt(1280, 800), 1, func(f *fakeData, cfg *Config) {
				cfg.Now = func() time.Time { return time.Date(2026, 12, 20, 12, 0, 0, 0, time.UTC) }
				f.tfBars = map[string][]series.Candle{
					"3D": {bar("2026-12-08", 10), {Time: d("2026-12-11"), Open: 11, High: late, Low: 11, Close: late, Volume: 3}, bar("2026-12-16", 16)},
					"1D": {bar("2026-12-08", 8), bar("2026-12-09", 9), bar("2026-12-10", 10), bar("2026-12-11", 11),
						bar("2026-12-14", 14), bar("2026-12-15", late), bar("2026-12-16", 16)},
				}
			})
			waitForAll(t, ts)
			ts.replayFrom(d("2026-12-11"), 0) // the 8 Dec bar's end
			ts.rp.sess.Step = step
			waitReplay(t, ts)
			for range 10 {
				at := ts.rp.sess.At
				r, _ := ts.chart.Replay()
				shown := series.Candle{}
				if r.Forming != nil {
					shown = *r.Forming
				} else {
					for _, b := range ts.chart.Data().Bars {
						if b.Time == r.End {
							shown = b
						}
					}
				}
				if at < d("2026-12-16") && (shown.Close == late || shown.High == late) {
					t.Fatalf("at %v the chart shows %+v, with the 15 Dec close", time.Unix(at, 0).UTC(), shown)
				}
				if at >= d("2026-12-16") {
					if shown.Time != d("2026-12-11") || shown.Close != late {
						t.Fatalf("at %v the chart shows %+v, want the whole 11 Dec bar", time.Unix(at, 0).UTC(), shown)
					}
					return
				}
				ts.stepForward()
				waitReplay(t, ts)
			}
			t.Fatalf("the replay never reached 16 Dec: it is at %v", time.Unix(ts.rp.sess.At, 0).UTC())
		})
	}
}
