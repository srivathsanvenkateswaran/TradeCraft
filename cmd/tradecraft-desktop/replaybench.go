package main

import (
	"fmt"
	"time"

	"tradecraft/internal/desktop/bench"
	"tradecraft/internal/desktop/shell"
)

// replayFor is how long -replay measures, from the first step that shows.
const replayFor = 10 * time.Second

// replayBench is -replay's measurement of the measured shell (perf.sh replay): it plays the layout's replay at
// its speed once the charts show, and from the first step that shows once every chart has its bars, for
// replayFor, it times each frame, as the pan benchmark does, and counts the steps shown against those the speed asks for and the charts' body builds
// per step. Then it prints BENCH lines and ends the window.
type replayBench struct {
	speed    float64
	played   bool
	playedAt time.Time
	start    time.Time // the first step shown; zero before
	// What the shell had counted at the start.
	steps0, builds0 int
	build, frame    []time.Duration
	last            time.Time
	gaps            []time.Duration
}

// beforeFrame plays the replay once the shell has settled.
func (b *replayBench) beforeFrame(s *shell.Shell) {
	if b == nil || b.played || !s.Settled() {
		return
	}
	s.PlayReplay(b.speed)
	b.played, b.playedAt = true, time.Now()
}

// frameDone takes a frame that took build to lay out and total with its submission, and reports whether the
// measurement is over, after printing it.
func (b *replayBench) frameDone(s *shell.Shell, build, total time.Duration) bool {
	if b == nil || !b.played {
		return false
	}
	now := time.Now()
	steps, charts, builds, ready := s.ReplayStats()
	if b.start.IsZero() {
		// From the first step that shows once every chart has its window of older bars: the replay as it
		// plays on, without the start's pages and loads, whose time is printed apart.
		if steps > 0 && ready {
			b.start, b.steps0, b.builds0, b.last = now, steps, builds, now
			fmt.Printf("BENCH replay start %s\n", ms(now.Sub(b.playedAt)))
		}
		return false
	}
	b.build, b.frame = append(b.build, build), append(b.frame, total)
	b.gaps = append(b.gaps, now.Sub(b.last))
	b.last = now
	if now.Sub(b.start) < replayFor {
		return false
	}
	shown := steps - b.steps0
	expected := int(b.speed * now.Sub(b.start).Seconds())
	perStep := 0.0
	if shown > 0 && charts > 0 {
		perStep = float64(builds-b.builds0) / float64(shown) / float64(charts)
	}
	fmt.Printf("BENCH replay charts=%d speed=%g steps=%d expected=%d builds-per-chart-step=%.2f frames=%d\n",
		charts, b.speed, shown, expected, perStep, len(b.frame))
	for _, l := range []struct {
		name string
		t    bench.Times
	}{{"build(layout)", bench.TimesOf(b.build)}, {"frame(layout+submit)", bench.TimesOf(b.frame)}, {"interval", bench.TimesOf(b.gaps)}} {
		fmt.Printf("BENCH %s p50=%s p95=%s p99=%s max=%s\n", l.name, ms(l.t.P50), ms(l.t.P95), ms(l.t.P99), ms(l.t.Max))
	}
	if mb := peakRSSMB(); mb > 0 {
		fmt.Printf("BENCH peak RSS %.1f MB\n", mb)
	}
	return true
}
