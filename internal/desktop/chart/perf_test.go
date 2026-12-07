package chart

import (
	"image"
	"math"
	"os"
	"runtime"
	"slices"
	"testing"
	"time"

	"gioui.org/f32"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/unit"

	"tradecraft/internal/desktop/chart/fixture"
	"tradecraft/internal/desktop/chart/scale"
	"tradecraft/internal/series"
)

const (
	warmupFrames = 100
	timedFrames  = 2000
)

// budgets is the most that the 99th percentile of Layout's times may be while the chart pans, by the
// value of TRADECRAFT_PERF_BUDGET and by whether the type is candles. "mac" is for the reference Mac,
// an Apple M4, and "ci" for GitHub's Linux runners.
var budgets = map[string]map[bool]time.Duration{
	"ci":  {true: 3000 * time.Microsecond, false: 6000 * time.Microsecond},
	"mac": {true: 1500 * time.Microsecond, false: 3000 * time.Microsecond},
}

// panner pans a chart back and forth with the crosshair moving over it, so that each frame draws the
// body again and most frames have the legend of another bar.
type panner struct {
	c     *Chart
	gtx   layout.Context
	frame int
}

// newPanner is a panner for the whole fixture in a window of 1280 by 832 dp at 2×, after its warm-up
// frames. It shows about the last 1,280 bars, or all there are for a type with fewer. There are a few
// less than that when the price axis gets wider, which leaves the bar spacing as it is.
func newPanner(tb testing.TB, typ Type, batchPaths bool) *panner {
	tb.Helper()
	c := New(shaper, Dark)
	c.BatchPaths = batchPaths
	c.SetType(typ)
	c.SetSeries(&Data{
		Symbol: fixture.Symbol, Tf: fixture.Tf, Provider: fixture.Provider,
		Bars: fixtureBars(tb, 50000), Time: scale.TimeFormat{TimeVisible: true},
	})
	p := &panner{c: c, gtx: layout.Context{
		Ops:         new(op.Ops),
		Constraints: layout.Exact(image.Pt(2560, 1664)),
		Metric:      unit.Metric{PxPerDp: 2, PxPerSp: 2},
		Now:         time.Unix(0, 0),
	}}
	c.Layout(p.gtx)
	n := len(c.disp.bars)
	c.SetLogicalRange(float64(n-1280), float64(n-1))
	p.run(tb, warmupFrames)
	if c.last.hover < 0 || c.lastVisible < min(n, 1250) {
		tb.Fatalf("hovered bar %d, %d bars in view", c.last.hover, c.lastVisible)
	}
	return p
}

// run is how long each of the next n frames took. All of them have to draw the body again.
func (p *panner) run(tb testing.TB, n int) []time.Duration {
	tb.Helper()
	before := p.c.bodyBuilds
	times := make([]time.Duration, n)
	for i := range times {
		times[i] = p.next()
	}
	if built := p.c.bodyBuilds - before; built != n {
		tb.Fatalf("%d of %d frames drew the body again", built, n)
	}
	return times
}

// next lays the chart out after a pan and a move of the pointer by 7 dp, and returns how long the layout
// took.
func (p *panner) next() time.Duration {
	p.pan()
	plot := p.c.last.plot
	p.c.SetHover(f32.Pt(float32(p.frame*14%plot.Dx()), float32(plot.Dy())/2))
	return p.layout()
}

// pan moves the bars by 1 dp, to the right and to the left in turn.
func (p *panner) pan() {
	dx := 1.0
	if p.frame%2 == 1 {
		dx = -1
	}
	p.frame++
	p.c.Pan(dx)
}

func (p *panner) layout() time.Duration {
	p.gtx.Ops.Reset()
	start := time.Now()
	p.c.Layout(p.gtx)
	return time.Since(start)
}

// percentile is the duration that p% of times are no longer than. It sorts times.
func percentile(times []time.Duration, p int) time.Duration {
	slices.Sort(times)
	return times[max(1, len(times)*p/100)-1]
}

// drawings is the ways to draw rectangles (see Chart.BatchPaths). Every type has some, if only the grid
// and the price line. The budgets are for both. The first is the default.
var drawings = []struct {
	name       string
	batchPaths bool
}{{"rects", false}, {"paths", true}}

// TestOpBuildBudget times Layout for each chart type while it pans, with both drawings. How long that takes depends on the
// machine, so it only runs when TRADECRAFT_PERF_BUDGET says which one it is.
func TestOpBuildBudget(t *testing.T) {
	env := os.Getenv("TRADECRAFT_PERF_BUDGET")
	if env == "" {
		t.Skip(`TRADECRAFT_PERF_BUDGET isn't set to "ci" or "mac"`)
	}
	budget, ok := budgets[env]
	if !ok {
		t.Fatalf(`TRADECRAFT_PERF_BUDGET is %q, not "ci" or "mac"`, env)
	}
	for _, typ := range Types {
		for _, drawing := range drawings {
			t.Run(typ.ID()+"/"+drawing.name, func(t *testing.T) {
				times := newPanner(t, typ, drawing.batchPaths).run(t, timedFrames)
				p99, bound := percentile(times, 99), budget[typ == Candles]
				t.Logf("%s as %s: p50 %v, p95 %v, p99 %v of at most %v", typ.ID(), drawing.name, percentile(times, 50), percentile(times, 95), p99, bound)
				if p99 > bound {
					t.Errorf("p99 is %v, over %v", p99, bound)
				}
			})
		}
	}
}

// liveUpdateBound is what Task 31 set for one live update on Renko, line break, range bars, Kagi and point &
// figure, which rebuild every display bar from all raw bars on each (decision 17): the shell applies their
// updates at most once a second, which is enough to keep the rebuild on the UI thread if one takes less.
const liveUpdateBound = 2 * time.Millisecond

// TestLiveUpdateTimes times UpdateLastBar on the 50k fixture for the types that are rebuilt from all raw
// bars, and the frame after it. Every tenth update starts a new bar, the rest move the last one's close.
// It runs, as TestOpBuildBudget does, only when TRADECRAFT_PERF_BUDGET is set, and logs the times and
// whether the slowest update is over liveUpdateBound. It doesn't fail: range bars are over it on the
// reference Mac already (Task 31's report), and moving the rebuild off the UI thread is the owner's call.
func TestLiveUpdateTimes(t *testing.T) {
	if os.Getenv("TRADECRAFT_PERF_BUDGET") == "" {
		t.Skip(`TRADECRAFT_PERF_BUDGET isn't set to "ci" or "mac"`)
	}
	const updates = 200
	for _, typ := range []Type{Renko, LineBreak, RangeBars, Kagi, PointFigure} {
		t.Run(typ.ID(), func(t *testing.T) {
			p := newPanner(t, typ, false)
			upd := make([]time.Duration, updates)
			frame := make([]time.Duration, updates)
			b := p.c.data.Bars[len(p.c.data.Bars)-1]
			for i := range updates {
				if i%10 == 9 {
					b = series.Candle{Time: b.Time + 3600, Open: b.Close, High: b.Close, Low: b.Close, Close: b.Close, Volume: 1}
				}
				// A walk of up to 0.2% a tick, so that bricks and boxes come and go.
				b.Close *= 1 + 0.002*math.Sin(float64(i))
				b.High, b.Low = max(b.High, b.Close), min(b.Low, b.Close)
				start := time.Now()
				p.c.UpdateLastBar(b, nil)
				upd[i] = time.Since(start)
				frame[i] = p.layout()
			}
			worst := slices.Max(upd)
			t.Logf("%s: UpdateLastBar p50 %v, p99 %v, max %v; the frame after it p50 %v, p99 %v, max %v",
				typ.ID(), percentile(upd, 50), percentile(upd, 99), worst, percentile(frame, 50), percentile(frame, 99), slices.Max(frame))
			if worst > liveUpdateBound {
				t.Logf("%s: the slowest update is over %v", typ.ID(), liveUpdateBound)
			}
		})
	}
}

// TestBodyReusesItsBuffers is that drawing the body again leaves next to no garbage for any type and
// drawing, as collecting it shows in the slowest frames. The pointer stays where it is, so there is no new text for
// the shaper, which does allocate.
func TestBodyReusesItsBuffers(t *testing.T) {
	const frames, most = 50, 16 << 10
	for _, typ := range Types {
		for _, drawing := range drawings {
			p := newPanner(t, typ, drawing.batchPaths)
			draw := func() {
				for range frames {
					p.pan()
					p.layout()
				}
			}
			draw()
			var before, after runtime.MemStats
			runtime.ReadMemStats(&before)
			draw()
			runtime.ReadMemStats(&after)
			if n := (after.TotalAlloc - before.TotalAlloc) / frames; n > most {
				t.Errorf("%s as %s: %d bytes a frame, over %d", typ.ID(), drawing.name, n, most)
			}
		}
	}
}

// BenchmarkLayoutPanning is the same frames for each chart type, and for candles drawn as paths instead
// of rectangles (see Chart.BatchPaths).
func BenchmarkLayoutPanning(b *testing.B) {
	run := func(name string, typ Type, batchPaths bool) {
		b.Run(name, func(b *testing.B) {
			p := newPanner(b, typ, batchPaths)
			b.ReportAllocs()
			b.ResetTimer()
			times := p.run(b, b.N)
			b.StopTimer()
			for _, at := range []struct {
				unit string
				p    int
			}{{"p50-µs", 50}, {"p95-µs", 95}, {"p99-µs", 99}} {
				b.ReportMetric(float64(percentile(times, at.p))/float64(time.Microsecond), at.unit)
			}
		})
	}
	for _, typ := range Types {
		run(typ.ID(), typ, false)
	}
	run("candles-paths", Candles, true)
}
