package shell

import (
	"image"
	"os"
	"slices"
	"testing"
	"time"

	"tradecraft/internal/desktop/chart/fixture"
	"tradecraft/internal/desktop/replay"
	"tradecraft/internal/series"
)

// replayBudgets is the most that the 99th percentile of the op build of a frame that shows a step of 16
// synced charts replaying at 10× may take, by TRADECRAFT_PERF_BUDGET (overview, "Performance budgets": frame
// p99 at most 8 ms on the reference Mac, P), twice that on GitHub's runners.
var replayBudgets = map[string]time.Duration{"mac": 8 * time.Millisecond, "ci": 16 * time.Millisecond}

// replayingSixteen is 16 charts on slices of the fixture in a window of 1280 × 800 dp at 2×, replaying
// together from 20,000 bars before the fixture's end at 10 steps a second, each on its own window of the
// fixture's older bars.
func replayingSixteen(t *testing.T) *testShell {
	t.Helper()
	answer := fixtureSlices(t)
	bars, err := fixture.Load()
	if err != nil {
		t.Fatal(err)
	}
	now := time.Unix(bars[len(bars)-1].Time, 0).Add(2 * time.Hour)
	ts := openTestShellWith(t, sixteenOf(`,"settings":{"bars":3000,"syncReplay":true}`), &memPrefs{}, image.Pt(2560, 1600), 2, func(f *fakeData, cfg *Config) {
		f.answer, f.noLive = answer, true
		f.older = olderFrom(map[string][]series.Candle{fixture.Tf: bars})
		cfg.Now = func() time.Time { return now }
	})
	waitForAll(t, ts)
	ts.rp.sess.All = true
	var start []time.Duration // the frames that show the start, the windows of older bars among them
	ts.frameTimes = &start
	ts.replayFrom(replay.End(bars[len(bars)-20000].Time, fixture.Tf), 0)
	waitReplay(t, ts)
	ts.frameTimes = nil
	if len(start) > 0 {
		t.Logf("the start: %d frames, the longest %v", len(start), slices.Max(start))
	}
	for _, sl := range ts.slots {
		if _, ok := sl.chart.Replay(); !ok {
			t.Fatal("a chart doesn't replay")
		}
	}
	ts.setReplaySpeed(10)
	return ts
}

// TestReplayOpBuildBudget times the frames that show the steps of 16 synced charts replaying at 10×, at 1280
// × 800 dp and 2×, and counts each chart's body builds per step. It runs only when TRADECRAFT_PERF_BUDGET says
// which machine it is on.
func TestReplayOpBuildBudget(t *testing.T) {
	env := os.Getenv("TRADECRAFT_PERF_BUDGET")
	if env == "" {
		t.Skip(`TRADECRAFT_PERF_BUDGET isn't set to "ci" or "mac"`)
	}
	bound, ok := replayBudgets[env]
	if !ok {
		t.Fatalf(`TRADECRAFT_PERF_BUDGET is %q, not "ci" or "mac"`, env)
	}
	ts := replayingSixteen(t)
	ts.togglePlay()
	ts.w.Frame()
	const steps = 200
	var times []time.Duration
	builds := make([]int, len(ts.slots))
	for i, sl := range ts.slots {
		builds[i] = sl.chart.BodyBuilds()
	}
	at := ts.rp.sess.At
	var all []time.Duration // every frame's, as the measured window's -replay times them
	ts.frameTimes = &all
	for range steps {
		was := ts.rp.sess.At
		ts.w.Advance(100 * time.Millisecond)
		if ts.rp.sess.At != was {
			times = append(times, ts.layoutTook)
		}
		select {
		case <-ts.data.woke: // a page that came
			ts.w.Frame()
		default:
		}
	}
	taken := int((ts.rp.sess.At - at) / 3600)
	if taken < steps/2 {
		t.Fatalf("%d steps in %d tenths of a second", taken, steps)
	}
	for i, sl := range ts.slots {
		if d := sl.chart.BodyBuilds() - builds[i]; d > taken+2 { // a window's or a page's bars may build it once more
			t.Errorf("chart %d built its body %d times in %d steps", i, d, taken)
		}
	}
	ts.frameTimes = nil
	p99 := shellPercentile(times, 99)
	t.Logf("%d steps of 16 charts: a step's op build p50 %v, p99 %v, of at most %v; all %d frames p99 %v", taken,
		shellPercentile(times, 50), p99, bound, len(all), shellPercentile(all, 99))
	if p99 > bound {
		t.Errorf("a step's frame takes %v at the 99th percentile, over %v", p99, bound)
	}
}
