package shell

import (
	"context"
	"image"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"tradecraft/internal/desktop/layouts"
	"tradecraft/internal/desktop/replay"
	"tradecraft/internal/series"
	"tradecraft/internal/state"
	"tradecraft/internal/ta"
)

// threeCharts is 1h, 4h and 1D charts that replay together.
const threeCharts = `{"layout":"3h","panes":[{"symbol":"A","tf":"1h"},{"symbol":"B","tf":"4h"},{"symbol":"C","tf":"1D"}],` +
	`"settings":{"syncReplay":true}}`

// startAtMoment starts an all-charts replay at at from slot k, and lays out frames until it shows.
func (ts *testShell) startAtMoment(t *testing.T, at int64, k int) {
	t.Helper()
	ts.rp.sess.All = true
	ts.replayFrom(at, k)
	waitReplay(t, ts)
}

func TestEveryChartIsCutAtTheMoment(t *testing.T) {
	ts := replayShell(t, threeCharts, nil)
	bars := replayBars()
	at := bars["4h"][450].Time + 4*3600 + 3*3600 // three hours into a 4h bar, which hasn't ended
	ts.startAtMoment(t, at, 0)
	for i, tf := range []string{"1h", "4h", "1D"} {
		want, _ := replay.Cut(ts.slots[i].chart.Data().Bars, "", tf, at)
		if end, ok := ts.cutOf(i); !ok || end != want {
			t.Errorf("the %s chart is cut at %v %v, want its last finished bar %v", tf, time.Unix(end, 0).UTC(), ok, time.Unix(want, 0).UTC())
		}
	}
}

func TestAllChartsStepByTheLargestCommonInterval(t *testing.T) {
	// Hourly bars on the hour, as the 4h and daily ones are.
	ts := replayShell(t, threeCharts, func(f *fakeData) { f.tfBars["1h"] = barsOf("1h", 500, testStart.Add(-time.Hour)) })
	day := replayBars()["1D"]
	at := replay.End(day[480].Time, "1D")
	ts.startAtMoment(t, at, 2) // started on the 1D chart: it doesn't lead the steps (section 33.8)
	ts.forward(t)
	if ts.rp.sess.At != at+3600 {
		t.Errorf("a step went %v, want an hour", time.Duration(ts.rp.sess.At-at)*time.Second)
	}
}

func TestAWeeklyChartWaitsForSevenDays(t *testing.T) {
	ts := replayShell(t, `{"layout":"2h","panes":[{"symbol":"A","tf":"1D"},{"symbol":"B","tf":"1W"}],"settings":{"syncReplay":true}}`, nil)
	week := replayBars()["1W"]
	ts.startAtMoment(t, replay.End(week[150].Time, "1W"), 0)
	for i := 1; i <= 7; i++ {
		ts.forward(t)
		end, _ := ts.cutOf(1)
		want := week[150].Time
		if i == 7 {
			want = week[151].Time
		}
		if end != want {
			t.Errorf("after %d daily steps the weekly chart is cut at %v, want %v", i, time.Unix(end, 0).UTC(), time.Unix(want, 0).UTC())
		}
	}
}

func TestOneChartModeLeavesTheOthersLive(t *testing.T) {
	ts := replayShell(t, `{"layout":"2h","panes":[{"symbol":"A","tf":"1h"},{"symbol":"B","tf":"1h"}]}`, nil)
	ts.startAt(0, 300)
	if _, ok := ts.cutOf(1); ok || ts.slots[1].replay.on {
		t.Fatal("the other chart replays in one-chart mode")
	}
	var feed *fakeFeed
	for _, f := range ts.data.feeds {
		if f.symbol == "B" && !f.stopped() {
			feed = f
		}
	}
	next := openBars[499]
	next.Close += 7
	feed.tick(next)
	ts.w.Frame()
	if b := ts.slots[1].chart.Data().Bars; b[len(b)-1] != next {
		t.Error("the live chart didn't take its live bar")
	}
}

func TestAMissingSyncReplayIsOneChart(t *testing.T) {
	ts := replayShell(t, `{"layout":"2h","panes":[{"symbol":"A","tf":"1h"},{"symbol":"B","tf":"1h"}]}`, nil)
	ts.startReplay()
	if ts.rp.sess.All {
		t.Error("without settings.syncReplay the replay is in all-charts mode")
	}
}

func TestAllChartsShowTheStartLine(t *testing.T) {
	ts := replayShell(t, threeCharts, nil)
	ts.startReplay()
	ts.w.Frame()
	for i, sl := range ts.slots {
		if !sl.chart.PickingBar() {
			t.Errorf("chart %d has no start line", i)
		}
	}
}

func TestAStepWaitsForItsStudies(t *testing.T) {
	gate := make(chan struct{})
	var held atomic.Bool
	ts := replayShell(t, withEMA, func(f *fakeData) {
		f.compute = func(ctx context.Context, id string, bars []series.Candle, params map[string]any) (*ta.Result, error) {
			if held.Load() {
				select {
				case <-gate:
				case <-ctx.Done():
					return nil, ctx.Err()
				}
			}
			return ta.Compute(id, bars, params)
		}
	})
	waitReplay(t, ts)
	at := ts.startAt(0, 300)
	waitReplay(t, ts)
	held.Store(true)
	ts.stepForward()
	for range 5 {
		ts.w.Frame()
		time.Sleep(5 * time.Millisecond)
	}
	if end, _ := ts.cutOf(0); end != openBars[300].Time || ts.rp.sess.At != at || !ts.rp.stepping {
		t.Errorf("the step showed before its studies: cut %d, at %d", end, ts.rp.sess.At)
	}
	ts.togglePlay()
	ts.w.Advance(3 * time.Second)
	if ts.rp.sess.At != at {
		t.Error("a step was taken while the one before waited for its studies")
	}
	held.Store(false)
	close(gate)
	waitReplay(t, ts)
	if end, _ := ts.cutOf(0); end < openBars[301].Time {
		t.Errorf("the step didn't show once its studies came: %d", end)
	}
	if st := ts.slots[0].chart.Studies(); len(st) != 1 || st[0].Pending {
		t.Errorf("the step showed without its studies: %+v", st)
	}
}

func TestSyncedReplayStepBuildsEachBodyOnce(t *testing.T) {
	var panes []string
	for range 16 {
		panes = append(panes, `{"symbol":"A","tf":"1h"}`)
	}
	ts := replayShell(t, `{"layout":"16c4","panes":[`+strings.Join(panes, ",")+`],"settings":{"syncReplay":true}}`, nil)
	ts.startAtMoment(t, replay.End(openBars[300].Time, "1h"), 0)
	ts.w.Frame()
	for step := range 3 {
		before := make([]int, len(ts.slots))
		for i, sl := range ts.slots {
			before[i] = sl.chart.BodyBuilds()
		}
		ts.forward(t)
		ts.w.Frame()
		for i, sl := range ts.slots {
			if d := sl.chart.BodyBuilds() - before[i]; d != 1 {
				t.Errorf("step %d: chart %d built its body %d times", step, i, d)
			}
		}
	}
}

func TestAChartAddedToTheGridDuringReplayIsCut(t *testing.T) {
	ts := replayShell(t, `{"panes":[{"symbol":"A","tf":"1h"}],"settings":{"syncReplay":true}}`, nil)
	at := replay.End(openBars[300].Time, "1h")
	ts.startAtMoment(t, at, 0)
	ts.update(func(st *state.State) {
		layouts.Edit(st, "", testStart, func(l *state.Layout) {
			g := "2h"
			l.Grid = &g
			l.Panes = append(l.Panes, state.Pane{})
		})
	})
	waitForAll(t, ts)
	waitReplay(t, ts)
	if len(ts.slots) != 2 {
		t.Fatalf("%d charts", len(ts.slots))
	}
	want, _ := replay.Cut(ts.slots[1].chart.Data().Bars, "", slotTf(ts.slots[1]), at)
	if end, ok := ts.cutOf(1); !ok || end != want {
		t.Errorf("the added chart is cut at %d %v, want %d", end, ok, want)
	}
}

// A new start before the moment shown cuts the chart there at once, with its studies waiting for values computed
// on that cut: no bar or value after the new start shows meanwhile.
func TestAnEarlierStartCutsAtOnce(t *testing.T) {
	gate := make(chan struct{})
	var held atomic.Bool
	ts := replayShell(t, withEMA, func(f *fakeData) {
		f.compute = func(ctx context.Context, id string, bars []series.Candle, params map[string]any) (*ta.Result, error) {
			if held.Load() {
				select {
				case <-gate:
				case <-ctx.Done():
					return nil, ctx.Err()
				}
			}
			return ta.Compute(id, bars, params)
		}
	})
	waitReplay(t, ts)
	ts.startAt(0, 300)
	waitReplay(t, ts)
	held.Store(true)
	at := ts.startAt(0, 200)
	ts.watchHeld(t, 0, at, 5)
	if end, ok := ts.cutOf(0); !ok || end != openBars[200].Time {
		t.Errorf("while the new start's studies run the chart is cut at %d %v", end, ok)
	}
	held.Store(false)
	close(gate)
	waitReplay(t, ts)
	if end, _ := ts.cutOf(0); end != openBars[200].Time {
		t.Errorf("the new start shows at %d", end)
	}
}

// While a replay runs, the clock's "Timezone" tooltip doesn't cover the replay bar's exit: the bar is the
// row over the bottom bar, and its × sits right over the clock (S3 of the 2026-12-21 dogfood). Without a
// replay the tip stays centred over the clock.
func TestTheTimezoneTipLeavesTheReplayExitUncovered(t *testing.T) {
	ts := replayShell(t, oneHourly, nil)
	hover := func() (tip, clock image.Rectangle) {
		clock = button(t, ts.w, clockName)
		ts.w.Move(600, 300)
		ts.w.Advance(time.Second)
		ts.w.Move(centre(clock))
		ts.w.Advance(time.Second)
		ts.w.Advance(time.Second)
		tip, ok := ts.w.Find(clockName)
		if !ok {
			t.Fatal("no Timezone tooltip")
		}
		return tip, clock
	}
	tip, clock := hover()
	if mid := (tip.Min.X + tip.Max.X) / 2; mid < (clock.Min.X+clock.Max.X)/2-2 || mid > (clock.Min.X+clock.Max.X)/2+2 {
		t.Errorf("without a replay the tip %v isn't centred over the clock %v", tip, clock)
	}
	ts.startAt(0, 100)
	ts.w.Frame()
	exit := button(t, ts.w, exitReplayLabel)
	tip, _ = hover()
	const pad = 8 // the tip's card is this much wider than its text, each side
	if card := tip.Inset(-pad); card.Overlaps(exit) {
		t.Errorf("the Timezone tip %v (card %v) covers the replay bar's exit %v", tip, card, exit)
	}
}
