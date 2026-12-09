package chart

import (
	"os"
	"slices"
	"testing"
	"time"
)

// drawingsBudget is the most the drawing layer's build may take at the 99th percentile with 200 drawings in
// view, on top of the chart's own build: 1.0 ms on the reference Mac (overview, "Performance budgets", (P)),
// twice that in CI, as for the chart.
var drawingsBudget = map[string]time.Duration{"mac": 1000 * time.Microsecond, "ci": 2000 * time.Microsecond}

// TestDrawingsOpBuildBudget times the layer's build with 200 drawings in view, of each line tool and each
// box tool in turn (toolsInView), while the chart pans as newPanner pans it: each frame builds the layer again, and that
// build, in the frame's Layout, is timed. How long that takes depends on the machine, so it only runs when
// TRADECRAFT_PERF_BUDGET says which one it is.
func TestDrawingsOpBuildBudget(t *testing.T) {
	env := os.Getenv("TRADECRAFT_PERF_BUDGET")
	if env == "" {
		t.Skip(`TRADECRAFT_PERF_BUDGET isn't set to "ci" or "mac"`)
	}
	bound, ok := drawingsBudget[env]
	if !ok {
		t.Fatalf(`TRADECRAFT_PERF_BUDGET is %q, not "ci" or "mac"`, env)
	}
	for _, way := range rectWays {
		t.Run(way.name, func(t *testing.T) {
			p := newPanner(t, Candles, way.batchPaths, noStudies)
			p.c.draw.recording = true // which has buildDrawings time itself
			p.c.SetDrawings(toolsInView(t, p.c.data.Bars, 200, append(slices.Clone(lineTools), boxTools...)), 1)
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
			t.Logf("200 drawings of the line and box tools as %s: the layer's build p50 %v, p95 %v, p99 %v of at most %v",
				way.name, percentile(times, 50), percentile(times, 95), p99, bound)
			if p99 > bound {
				t.Errorf("p99 is %v, over %v", p99, bound)
			}
		})
	}
}
