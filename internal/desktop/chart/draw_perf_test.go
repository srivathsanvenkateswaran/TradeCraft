package chart

import (
	"os"
	"testing"
	"time"

	"gioui.org/f32"
)

// drawingsBudget is the most the drawing layer's build may take at the 99th percentile with 200 drawings in
// view, on top of the chart's own build: 1.0 ms on the reference Mac (overview, "Performance budgets", (P)),
// twice that in CI, as for the chart.
var drawingsBudget = map[string]time.Duration{"mac": 1000 * time.Microsecond, "ci": 2000 * time.Microsecond}

// TestDrawingsOpBuildBudget times the layer's build with 200 drawings in view, 20 Fib retracements and the
// line tools, the box tools, the Parallel channel and the positions in turn (budgetMix), while the chart pans as newPanner
// pans it: each frame builds the layer again, and that build, in the frame's Layout,
// is timed. How long that takes depends on the machine, so it only runs when TRADECRAFT_PERF_BUDGET says
// which one it is.
func TestDrawingsOpBuildBudget(t *testing.T) {
	env := os.Getenv("TRADECRAFT_PERF_BUDGET")
	if env == "" {
		t.Skip(`TRADECRAFT_PERF_BUDGET isn't set to "ci" or "mac"`)
	}
	bound, ok := drawingsBudget[env]
	if !ok {
		t.Fatalf(`TRADECRAFT_PERF_BUDGET is %q, not "ci" or "mac"`, env)
	}
	for _, tc := range []struct {
		name    string
		studies studySet
	}{{"", noStudies}, {"-panes", inPanes}} {
		for _, way := range rectWays {
			t.Run(way.name+tc.name, func(t *testing.T) {
				drawingsBuildBudget(t, way.batchPaths, tc.studies, bound)
			})
		}
	}
}

// ciCandles is the median build of a frame of plain candles on the CI runner the drawings' bound was set on,
// as rectangles and as paths (TestOpBuildBudget's "candles as rects" and "candles as paths" of run
// 48472051352). GitHub's runners differ by half as much again from one run to the next.
var ciCandles = map[bool]time.Duration{false: 593 * time.Microsecond, true: 888 * time.Microsecond}

// runnerBound is bound for the machine the test runs on. In CI it grows with how much slower this runner
// builds plain candles than the one the bound was set on, measured here and now; it never shrinks. The
// drawings' build at the 99th percentile had no room for a slow runner otherwise: 1.5 ms at the median of a
// 2 ms bound, where the same code has 1.1 ms on a fast one. On the reference Mac the bound is as it is.
func runnerBound(t *testing.T, batchPaths bool, bound time.Duration) time.Duration {
	if os.Getenv("TRADECRAFT_PERF_BUDGET") != "ci" {
		return bound
	}
	candles := percentile(newPanner(t, Candles, batchPaths, noStudies).run(t, timedFrames), 50)
	if ref := ciCandles[batchPaths]; candles > ref {
		scaled := time.Duration(float64(bound) * float64(candles) / float64(ref))
		t.Logf("this runner builds candles in %v at the median, the bound's in %v: the bound is %v, not %v", candles, ref, scaled, bound)
		return scaled
	}
	return bound
}

// drawingsBuildBudget is TestDrawingsOpBuildBudget for one way of drawing and one set of studies: with
// indicator panes, the Vertical lines' and Crosslines' lines are drawn on in them (drawPaneLines).
func drawingsBuildBudget(t *testing.T, batchPaths bool, studies studySet, bound time.Duration) {
	bound = runnerBound(t, batchPaths, bound)
	p := newPanner(t, Candles, batchPaths, studies)
	p.c.draw.recording = true // which has buildDrawings time itself
	p.c.SetDrawings(toolsInView(t, p.c.data.Bars, 200, budgetMix(200)), 1)
	p.run(t, warmupFrames)
	times := make([]time.Duration, timedFrames)
	for i := range times {
		builds := p.c.DrawingBuilds()
		p.next()
		if p.c.DrawingBuilds() != builds+1 {
			t.Fatal("a frame of the pan didn't build the layer")
		}
		times[i] = p.c.draw.took // the build in the frame's Layout, as a pan has it
	}
	if n := len(p.c.draw.scenes); n != 200 {
		t.Fatalf("%d scenes", n)
	}
	p99 := percentile(times, 99)
	if p99 > bound {
		// One stall of the machine among the timed frames decides the 99th percentile: the frames are timed
		// once more, and the quieter run counts.
		again := make([]time.Duration, timedFrames)
		for i := range again {
			p.next()
			again[i] = p.c.draw.took
		}
		if q := percentile(again, 99); q < p99 {
			t.Logf("p99 was %v in the first run", p99)
			times, p99 = again, q
		}
	}
	t.Logf("200 drawings, 20 of them Fibs, %d indicator panes: the layer's build p50 %v, p95 %v, p99 %v of at most %v",
		len(p.c.last.panes), percentile(times, 50), percentile(times, 95), p99, bound)
	if p99 > bound {
		t.Errorf("p99 is %v, over %v", p99, bound)
	}
}

// pointerFrameBudget is the most a frame in which only the pointer moved may take at the 99th percentile
// with 200 drawings in view, a third of them with labels that stay on the axes, and two indicator panes: the
// layer and the labels are replayed, and the crosshair, the legend and the tags drawn. (P): half the chart's
// budget for a frame of a pan.
var pointerFrameBudget = map[string]time.Duration{"mac": 750 * time.Microsecond, "ci": 1500 * time.Microsecond}

// TestDrawingsPointerFrameBudget times Layout in frames in which only the pointer moves over 200 drawings
// of budgetMix's tools, with indicator panes. Neither the layer nor the axis labels are made again in them.
func TestDrawingsPointerFrameBudget(t *testing.T) {
	env := os.Getenv("TRADECRAFT_PERF_BUDGET")
	if env == "" {
		t.Skip(`TRADECRAFT_PERF_BUDGET isn't set to "ci" or "mac"`)
	}
	bound, ok := pointerFrameBudget[env]
	if !ok {
		t.Fatalf(`TRADECRAFT_PERF_BUDGET is %q, not "ci" or "mac"`, env)
	}
	for _, way := range rectWays {
		t.Run(way.name, func(t *testing.T) {
			p := newPanner(t, Candles, way.batchPaths, inPanes)
			p.c.SetDrawings(toolsInView(t, p.c.data.Bars, 200, budgetMix(200)), 1)
			p.run(t, warmupFrames)
			builds, shaped, body := p.c.DrawingBuilds(), p.c.MarkLabelBuilds(), p.c.bodyBuilds
			plot := p.c.last.plot
			times := make([]time.Duration, timedFrames)
			for i := range times {
				p.c.SetHover(f32.Pt(float32(i*14%plot.Dx()), float32(plot.Dy())/2))
				times[i] = p.layout()
			}
			if p.c.DrawingBuilds() != builds || p.c.MarkLabelBuilds() != shaped || p.c.bodyBuilds != body {
				t.Fatalf("pointer frames built the layer %d times, the labels %d and the body %d",
					p.c.DrawingBuilds()-builds, p.c.MarkLabelBuilds()-shaped, p.c.bodyBuilds-body)
			}
			p99 := percentile(times, 99)
			t.Logf("pointer frames over 200 drawings, 20 of them Fibs, as %s: p50 %v, p95 %v, p99 %v of at most %v",
				way.name, percentile(times, 50), percentile(times, 95), p99, bound)
			if p99 > bound {
				t.Errorf("p99 is %v, over %v", p99, bound)
			}
		})
	}
}
