package shell

import (
	"fmt"
	"image"
	"os"
	"slices"
	"strings"
	"testing"
	"time"

	"gioui.org/f32"

	"tradecraft/internal/desktop/chart/fixture"
	"tradecraft/internal/series"
)

const (
	shellWarmupFrames = 100
	shellTimedFrames  = 2000
)

// shellBudgets is the most that the 99th percentile of the shell's Layout may take while the chart pans,
// by the value of TRADECRAFT_PERF_BUDGET and by whether the chart has indicators: the chart's own bounds
// for candles and for everything else (internal/desktop/chart's perf_test.go), which hold with the shell
// around the chart. "mac" is for the reference Mac, an Apple M4, and "ci" for GitHub's Linux runners.
var shellBudgets = map[string]map[bool]time.Duration{
	"ci":  {false: 3000 * time.Microsecond, true: 6000 * time.Microsecond},
	"mac": {false: 1500 * time.Microsecond, true: 3000 * time.Microsecond},
}

// perfIndicators is the chart's indicators for the panning with indicators: an EMA 21 on the prices, and
// RSI and MACD in panes of their own.
const perfIndicators = `{"uid":"e1","id":"ema","params":{"length":21}},{"uid":"r1","id":"rsi","params":{}},` +
	`{"uid":"m1","id":"macd","params":{}}`

// shellPanner pans the chart of a whole shell back and forth with the crosshair moving over it, as the
// chart's own panner does, so that each frame draws the chart's body again and most have the legend of
// another bar.
type shellPanner struct {
	ts    *testShell
	frame int
}

// newShellPanner is a shell on the fixture's 50,000 hourly bars in a window of 1280 by 832 dp at 2×, with
// the side panel open on the watchlist, after its warm-up frames. The chart shows about the last 1,280
// bars, with indicators (a list of state.json's indicator objects) when there are any.
func newShellPanner(t *testing.T, indicators string) *shellPanner {
	t.Helper()
	bars, err := fixture.Load()
	if err != nil {
		t.Fatal(err)
	}
	stateJSON := fmt.Sprintf(`{"panes":[{"symbol":%q,"tf":%q,"type":"candles","indicators":[%s]}],"settings":{"bars":%d}}`,
		fixture.Symbol, fixture.Tf, indicators, series.MaxBars)
	// After the last bar has closed, as the fixture's has: no countdown.
	now := time.Unix(bars[len(bars)-1].Time, 0).Add(2 * time.Hour)
	ts := openTestShellWith(t, stateJSON, &memPrefs{}, image.Pt(2560, 1664), 2, func(f *fakeData, cfg *Config) {
		f.bars = bars
		cfg.Now = func() time.Time { return now }
	})
	waitForLoad(t, ts.Shell, ts.w, ts.data)
	waitForStudies(t, ts)
	if !ts.Settled() {
		t.Fatal("the shell isn't settled after its load and its indicators")
	}
	c := ts.Chart()
	if d := c.Data(); d == nil || len(d.Bars) != len(bars) {
		t.Fatal("the chart doesn't have the fixture's bars")
	}
	if want := strings.Count(indicators, `"id"`); len(c.Studies()) != want {
		t.Fatalf("%d indicators on the chart, want %d", len(c.Studies()), want)
	}
	if !ts.side.open {
		t.Fatal("the side panel is closed")
	}
	c.SetLogicalRange(float64(len(bars)-1280), float64(len(bars)-1))
	p := &shellPanner{ts: ts}
	p.run(t, shellWarmupFrames)
	if n := c.VisibleBars(); n < 1250 {
		t.Fatalf("%d bars in view", n)
	}
	return p
}

// run is how long the shell's Layout took in each of the next n frames. All of them have to draw the
// chart's body again.
func (p *shellPanner) run(t *testing.T, n int) []time.Duration {
	t.Helper()
	c, w := p.ts.Chart(), p.ts.w
	builds := c.BodyBuilds()
	times := make([]time.Duration, n)
	for i := range times {
		dx := 1.0
		if p.frame%2 == 1 {
			dx = -1
		}
		c.Pan(dx)
		area := p.ts.ChartRect()
		c.SetHover(f32.Pt(float32(p.frame*14%int(c.PlotWidth())), float32(area.Dy())/3))
		p.frame++
		frames := w.Frames()
		w.Frame()
		if got := w.Frames() - frames; got != 1 {
			t.Fatalf("%d frames for one pan", got)
		}
		times[i] = p.ts.layoutTook
	}
	if built := c.BodyBuilds() - builds; built != n {
		t.Fatalf("%d of %d frames drew the chart's body again", built, n)
	}
	return times
}

// shellPercentile is the duration that p% of times are no longer than. It sorts times.
func shellPercentile(times []time.Duration, p int) time.Duration {
	slices.Sort(times)
	return times[max(1, len(times)*p/100)-1]
}

// TestShellOpBuildBudget times the shell's Layout while the chart pans, with candles alone and with an EMA,
// an RSI pane and a MACD pane, through kittest and without a GPU. How long that takes depends on the
// machine, so it only runs when TRADECRAFT_PERF_BUDGET says which one it is.
func TestShellOpBuildBudget(t *testing.T) {
	env := os.Getenv("TRADECRAFT_PERF_BUDGET")
	if env == "" {
		t.Skip(`TRADECRAFT_PERF_BUDGET isn't set to "ci" or "mac"`)
	}
	budget, ok := shellBudgets[env]
	if !ok {
		t.Fatalf(`TRADECRAFT_PERF_BUDGET is %q, not "ci" or "mac"`, env)
	}
	for _, tc := range []struct {
		name       string
		indicators string
	}{{"candles", ""}, {"candles-indicators", perfIndicators}} {
		t.Run(tc.name, func(t *testing.T) {
			times := newShellPanner(t, tc.indicators).run(t, shellTimedFrames)
			p99, bound := shellPercentile(times, 99), budget[tc.indicators != ""]
			t.Logf("%s: p50 %v, p95 %v, p99 %v of at most %v", tc.name, shellPercentile(times, 50), shellPercentile(times, 95), p99, bound)
			if p99 > bound {
				t.Errorf("p99 is %v, over %v", p99, bound)
			}
		})
	}
}

// The measurement hooks: the chart on screen, where it was laid out, and whether the shell has settled.
func TestMeasurementHooks(t *testing.T) {
	gate := make(chan struct{})
	ts := openTestShellWith(t, `{"panes":[{"indicators":[{"uid":"r1","id":"rsi","params":{}}]}]}`, &memPrefs{}, image.Pt(1280, 800), 1,
		func(f *fakeData, _ *Config) { f.gates = map[string]chan struct{}{defaultTf: gate} })
	if ts.Settled() {
		t.Error("settled before the first load ended")
	}
	close(gate)
	waitForLoad(t, ts.Shell, ts.w, ts.data)
	waitForStudies(t, ts)
	if !ts.Settled() {
		t.Error("not settled with the bars and the indicators on the chart")
	}
	if ts.Chart() != ts.chart || ts.Chart().Data() == nil {
		t.Error("Chart isn't the chart on screen")
	}
	if r := ts.ChartRect(); r != ts.regions.chart || r.Empty() {
		t.Errorf("ChartRect is %v, the chart is at %v", r, ts.regions.chart)
	}
	ts.load(defaultSymbol, "1h", defaultBars)
	if ts.Settled() {
		t.Error("settled while a load is under way")
	}
	waitForLoad(t, ts.Shell, ts.w, ts.data)
	waitForStudies(t, ts)
	if !ts.Settled() {
		t.Error("not settled after the second load")
	}
}
