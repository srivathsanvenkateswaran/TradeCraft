package shell

import (
	"context"
	"image"
	"os"
	"sync"
	"testing"
	"time"

	"tradecraft/internal/desktop/chart/fixture"
	"tradecraft/internal/series"
)

// syncClickBudgets is the most that the 99th percentile of the op build of a frame of a click with time sync on
// over one of 16 charts may take, by TRADECRAFT_PERF_BUDGET (overview, "Performance budgets": frame p99 at most
// 12 ms on the reference Mac, P), twice that on GitHub's runners.
var syncClickBudgets = map[string]time.Duration{"mac": 12 * time.Millisecond, "ci": 24 * time.Millisecond}

// sixteenOverlapping is 16 charts in a window of 1280 × 800 dp at 2×, each with 3,000 bars of the fixture that
// end 75 bars before the previous chart's, with no live feeds: charts of their own, as sixteenShell's, but on
// the same stretch of time, as charts of a layout that a click's time is synced across show. Of sixteenShell's
// slices a quarter of 3,000 apart, the oldest and the newest have no hour in common.
func sixteenOverlapping(t *testing.T) *testShell {
	t.Helper()
	bars, err := fixture.Load()
	if err != nil {
		t.Fatal(err)
	}
	var mu sync.Mutex
	n := 0
	answer := func(_ context.Context, _, _ string, limit int) ([]series.Candle, bool, error) {
		mu.Lock()
		defer mu.Unlock()
		end := max(len(bars)-n*75, limit)
		n++
		return bars[end-limit : end], false, nil
	}
	now := time.Unix(bars[len(bars)-1].Time, 0).Add(2 * time.Hour)
	ts := openTestShellWith(t, sixteenOf(`,"settings":{"bars":3000}`), &memPrefs{}, image.Pt(2560, 1600), 2, func(f *fakeData, cfg *Config) {
		f.answer, f.noLive = answer, true
		cfg.Now = func() time.Time { return now }
	})
	waitForAll(t, ts)
	if len(ts.slots) != 16 {
		t.Fatalf("%d charts", len(ts.slots))
	}
	for range 4 {
		ts.w.Frame()
	}
	return ts
}

// TestTimeSyncClickOpBuildBudget times every frame of clicks with time sync on over one of 16 charts, at 1280 ×
// 800 dp and 2×: the click's own frames and the one in which the other 15 move to the clicked moment. The
// clicks go to two places in turn, so that every click moves the others. It runs only when
// TRADECRAFT_PERF_BUDGET says which machine it is on.
func TestTimeSyncClickOpBuildBudget(t *testing.T) {
	env := os.Getenv("TRADECRAFT_PERF_BUDGET")
	if env == "" {
		t.Skip(`TRADECRAFT_PERF_BUDGET isn't set to "ci" or "mac"`)
	}
	bound, ok := syncClickBudgets[env]
	if !ok {
		t.Fatalf(`TRADECRAFT_PERF_BUDGET is %q, not "ci" or "mac"`, env)
	}
	ts := sixteenOverlapping(t)
	ts.setSyncFlag("time", true)
	// The clicks go to the chart whose bars end first: every moment it shows is in the other charts' bars
	// too, so each of them can move to it. Which chart gets which slice goes by the order their loads were
	// answered in, and a click on one with later bars than another's left that other chart where it was,
	// which failed this test about one run in eight.
	src := 0
	for k, sl := range ts.slots {
		if bars, first := sl.chart.Data().Bars, ts.slots[src].chart.Data().Bars; bars[len(bars)-1].Time < first[len(first)-1].Time {
			src = k
		}
	}
	ts.scatter(src)
	const clicks, warmup = 200, 20
	builds := make([]int, len(ts.slots))
	var all, moves []time.Duration
	for i := range warmup + clicks {
		if i == warmup {
			for k, sl := range ts.slots {
				builds[k] = sl.chart.BodyBuilds()
			}
			ts.frameTimes = &all
		}
		ts.w.Click(ts.inSlot(src, []float32{0.2, 0.45}[i%2], 0.5))
		ts.w.Frame() // the others move
		if i >= warmup {
			moves = append(moves, ts.layoutTook)
		}
	}
	ts.frameTimes = nil
	for k, sl := range ts.slots {
		if d := sl.chart.BodyBuilds() - builds[k]; k != src && (d < clicks/2 || d > clicks+2) {
			t.Errorf("chart %d built its body %d times in %d clicks", k, d, clicks)
		}
	}
	p99 := max(shellPercentile(all, 99), shellPercentile(moves, 99))
	t.Logf("%d clicks over one of 16 charts with time sync on: the frames in which the others move p50 %v, p99 %v; all %d frames p50 %v, p99 %v; of at most %v",
		clicks, shellPercentile(moves, 50), shellPercentile(moves, 99), len(all), shellPercentile(all, 50), shellPercentile(all, 99), bound)
	if p99 > bound {
		t.Errorf("a frame of a synced click takes %v at the 99th percentile, over %v", p99, bound)
	}
}
