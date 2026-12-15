package shell

import (
	"context"
	"fmt"
	"image"
	"os"
	"strings"
	"sync"
	"testing"
	"time"

	"gioui.org/f32"

	"tradecraft/internal/desktop/chart/fixture"
	"tradecraft/internal/series"
)

// gridBudgets is the most that the 99th percentile of a frame's op build of a grid of 16 charts may take on
// top of one chart's while the pointer moves over one of them, by TRADECRAFT_PERF_BUDGET (overview,
// "Performance budgets"): 2 ms on the reference Mac, twice that on GitHub's runners.
var gridBudgets = map[string]time.Duration{"mac": 2 * time.Millisecond, "ci": 4 * time.Millisecond}

// sixteenOf is a layout of four by four charts on the fixture's symbol, sixteen panes.
func sixteenOf(extra string) string {
	panes := strings.Repeat(`,{"symbol":"X:F","tf":"1h"}`, 15)
	return fmt.Sprintf(`{"layout":"16c4","panes":[{"symbol":"X:F","tf":"1h"}%s]%s}`, panes, extra)
}

// fixtureSlices answers each load with its own slice of the fixture's 50,000 hourly bars, as many as it asks
// for, the slices further back for each chart: as sixteen charts of their own would have.
func fixtureSlices(t *testing.T) func(ctx context.Context, symbol, tf string, limit int) ([]series.Candle, bool, error) {
	return fixtureSlicesApart(t, 4)
}

// fixtureSlicesApart is fixtureSlices with each slice ending a parts-th of what a load asks for before the one
// before it: with 40, sixteen charts of 3,000 bars show nearly the same stretch of time, as perf.sh's
// -sync-click charts do.
func fixtureSlicesApart(t *testing.T, parts int) func(ctx context.Context, symbol, tf string, limit int) ([]series.Candle, bool, error) {
	bars, err := fixture.Load()
	if err != nil {
		t.Fatal(err)
	}
	var mu sync.Mutex
	n := 0
	return func(ctx context.Context, symbol, tf string, limit int) ([]series.Candle, bool, error) {
		mu.Lock()
		end := len(bars) - n*limit/parts
		n++
		mu.Unlock()
		end = max(end, limit)
		return bars[end-limit : end], false, nil
	}
}

// sixteenShell is a shell of 16 charts on slices of the fixture in a window of 1280 × 800 dp at scale, every
// chart loaded and settled, with no live feeds: the bars' last has closed.
func sixteenShell(t *testing.T, size image.Point, scale float32) *testShell {
	t.Helper()
	return sixteenShellOn(t, size, scale, fixtureSlices(t))
}

// sixteenShellOn is sixteenShell with the bars that answer gives.
func sixteenShellOn(t *testing.T, size image.Point, scale float32, answer func(ctx context.Context, symbol, tf string, limit int) ([]series.Candle, bool, error)) *testShell {
	t.Helper()
	bars, _ := fixture.Load()
	now := time.Unix(bars[len(bars)-1].Time, 0).Add(2 * time.Hour)
	ts := openTestShellWith(t, sixteenOf(`,"settings":{"bars":3000}`), &memPrefs{}, size, scale, func(f *fakeData, cfg *Config) {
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

// Sixteen charts idle for 10 s ask for no frame but the bottom bar's clock's.
func TestSixteenChartsAskForNoFrames(t *testing.T) {
	ts := sixteenShell(t, image.Pt(1280, 800), 1)
	frames, clock := ts.w.Frames(), clockFrames(ts.w, 10*time.Second)
	ts.w.Advance(10 * time.Second)
	if got := ts.w.Frames() - frames; got != clock {
		t.Errorf("%d frames in ten idle seconds, want the clock's %d", got, clock)
	}
}

// Panning one of 16 charts builds that chart's body alone.
func TestPanningOneChartBuildsOneBody(t *testing.T) {
	ts := sixteenShell(t, image.Pt(1280, 800), 1)
	builds := make([]int, len(ts.slots))
	for i, sl := range ts.slots {
		builds[i] = sl.chart.BodyBuilds()
	}
	for range 5 {
		ts.slots[6].chart.Pan(3)
		ts.w.Frame()
	}
	for i, sl := range ts.slots {
		got := sl.chart.BodyBuilds() - builds[i]
		if i == 6 && got != 5 || i != 6 && got != 0 {
			t.Errorf("chart %d built its body %d times", i, got)
		}
	}
}

// hoverTimes is how long the shell's Layout took in each of n frames with the pointer moving over the active
// chart, after warm-up frames.
func hoverTimes(t *testing.T, ts *testShell, n int) []time.Duration {
	t.Helper()
	c := ts.Chart()
	builds := make([]int, len(ts.slots))
	for i, sl := range ts.slots {
		builds[i] = sl.chart.BodyBuilds()
	}
	times := make([]time.Duration, 0, n)
	for i := range shellWarmupFrames + n {
		c.SetHover(f32.Pt(float32(i*7%int(max(1, c.PlotWidth()))), float32(ts.ChartRect().Dy())/3))
		ts.w.Frame()
		if i >= shellWarmupFrames {
			times = append(times, ts.layoutTook)
		}
	}
	for i, sl := range ts.slots {
		if got := sl.chart.BodyBuilds() - builds[i]; got != 0 {
			t.Errorf("chart %d built its body %d times while the pointer moved", i, got)
		}
	}
	return times
}

// TestGridOpBuildBudget times the frames of 16 charts with the pointer moving over one, against one chart's,
// at 1280 × 800 dp and 2×. It runs only when TRADECRAFT_PERF_BUDGET says which machine it is on.
func TestGridOpBuildBudget(t *testing.T) {
	env := os.Getenv("TRADECRAFT_PERF_BUDGET")
	if env == "" {
		t.Skip(`TRADECRAFT_PERF_BUDGET isn't set to "ci" or "mac"`)
	}
	bound, ok := gridBudgets[env]
	if !ok {
		t.Fatalf(`TRADECRAFT_PERF_BUDGET is %q, not "ci" or "mac"`, env)
	}
	size := image.Pt(2560, 1600)
	grid := sixteenShell(t, size, 2)
	many := shellPercentile(hoverTimes(t, grid, shellTimedFrames), 99)
	grid.setGrid("s")
	waitForAll(t, grid)
	one := shellPercentile(hoverTimes(t, grid, shellTimedFrames), 99)
	t.Logf("p99 with 16 charts %v, with one %v: %v more, of at most %v", many, one, many-one, bound)
	if many-one > bound {
		t.Errorf("16 charts take %v more than one, over %v", many-one, bound)
	}
}
