package main

import (
	"fmt"
	"time"

	"tradecraft/internal/desktop/bench"
	"tradecraft/internal/desktop/shell"
)

// syncClickFor is how long -sync-click measures, from the first click. Tests make it short.
var syncClickFor = 10 * time.Second

// syncClickBench is -sync-click's measurement of the measured grid (perf.sh grid): once every chart shows its
// bars, it clicks the grid's last chart in every other frame, at two places in turn, so that each click moves
// the other charts to its moment (the shell's syncTime). The click's frame and the next one, in which the
// others move, are timed as the pan benchmark times frames, for syncClickFor. Then it prints BENCH lines and
// the window ends.
type syncClickBench struct {
	wake      func() // the window's Invalidate
	hoverOnly bool   // -sync-hover: the pointer moves between the two places, and nothing clicks
	started   bool
	start     time.Time
	n         int // frames since the start
	clicks    int
	builds0   []int
	build     []time.Duration
	frame     []time.Duration
	moves     []time.Duration // the frames in which the other charts moved, with their submission
	perClick  float64         // the other charts' body builds per chart and click, once done
	done      bool
}

// beforeFrame clicks in every other frame once the measurement has started.
func (b *syncClickBench) beforeFrame(s *shell.Shell) {
	if b == nil || b.done || !b.started || b.n%2 != 0 {
		return
	}
	_, charts := s.ChartsShown()
	if x := []float32{0.2, 0.45}[b.clicks%2]; b.hoverOnly {
		s.HoverAt(charts-1, x)
	} else {
		s.ClickForTime(charts-1, x)
	}
	b.clicks++
}

// frameDone takes a frame that took build to lay out and total with its submission, and reports whether the
// measurement is over, after printing it. It asks for the next frame while it measures.
func (b *syncClickBench) frameDone(s *shell.Shell, build, total time.Duration) bool {
	if b == nil || b.done {
		return false
	}
	shown, charts := s.ChartsShown()
	if !b.started {
		if charts > 1 && shown == charts && s.Settled() {
			b.started, b.start = true, time.Now()
			b.builds0 = s.BodyBuilds()
			b.wake()
		}
		return false
	}
	if b.n%2 == 1 { // the frame after a click's
		b.moves = append(b.moves, total)
	}
	b.n++
	b.build, b.frame = append(b.build, build), append(b.frame, total)
	if time.Since(b.start) < syncClickFor {
		b.wake()
		return false
	}
	b.done = true
	builds, others := s.BodyBuilds(), 0
	for i := range charts - 1 { // the clicked chart, the last, doesn't move
		others += builds[i] - b.builds0[i]
	}
	if b.clicks > 0 && charts > 1 {
		b.perClick = float64(others) / float64(b.clicks) / float64(charts-1)
	}
	fmt.Printf("BENCH sync-click charts=%d clicks=%d builds-per-chart-click=%.2f frames=%d\n", charts, b.clicks, b.perClick, len(b.frame))
	for _, l := range []struct {
		name string
		t    bench.Times
	}{{"build(layout)", bench.TimesOf(b.build)}, {"frame(layout+submit)", bench.TimesOf(b.frame)}, {"moves(layout+submit)", bench.TimesOf(b.moves)}} {
		fmt.Printf("BENCH %s p50=%s p95=%s p99=%s max=%s\n", l.name, ms(l.t.P50), ms(l.t.P95), ms(l.t.P99), ms(l.t.Max))
	}
	if mb := peakRSSMB(); mb > 0 {
		fmt.Printf("BENCH peak RSS %.1f MB\n", mb)
	}
	return true
}
