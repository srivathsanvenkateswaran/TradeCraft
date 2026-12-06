package main

// Measurement and screenshot hooks. None of this runs unless one of its flags is set: the
// app's own loop only calls the nil-safe methods below.

import (
	"flag"
	"fmt"
	"image"
	"log"
	"math"
	"os"
	"runtime"
	"runtime/debug"
	"runtime/pprof"
	"sort"
	"time"

	"gioui.org/f32"
	"gioui.org/layout"

	"tradecraft/internal/desktop/chart"
)

type diagOpts struct {
	bench, launchNS, crosshair, heapProfile *string
	zoomOut, timing, memlog, freeAfterLoad  *bool
}

func diagFlags() *diagOpts {
	o := &diagOpts{
		bench:         flag.String("bench", "", "after the chart loads, pan and zoom by script for this long (e.g. 15s), print frame stats and exit. It calls the chart's Pan and ZoomAt each frame; no input events are involved"),
		zoomOut:       flag.Bool("bench-zoomed-out", false, "with -bench: zoom all the way out first (most bars on screen) and only pan"),
		timing:        flag.Bool("timing", false, "log the time to the first frame and to the first chart frame"),
		launchNS:      flag.String("launch-ns", "", "with -timing: the launch time in Unix nanoseconds, to measure startup from (default: process start)"),
		memlog:        flag.Bool("memlog", false, "log the Go heap after each load"),
		freeAfterLoad: flag.Bool("free-after-load", false, "call debug.FreeOSMemory after each load, as the first spike did before measuring idle memory"),
		crosshair:     flag.String("crosshair", "", "put the crosshair at x,y (fractions of the chart area), for screenshots"),
		heapProfile:   flag.String("heapprofile", "", "write a heap profile to this file after each load"),
	}
	return o
}

// start is nil when no diagnostic flag is set.
func (o *diagOpts) start() *diag {
	d := &diag{launch: time.Now(), crossX: -1, memlog: *o.memlog, free: *o.freeAfterLoad, heapProfile: *o.heapProfile, benchOut: *o.zoomOut, timing: *o.timing}
	if *o.bench != "" {
		dur, err := time.ParseDuration(*o.bench)
		if err != nil {
			log.Fatalf("-bench: %v", err)
		}
		d.bench, d.timing = dur, true
	}
	if *o.launchNS != "" {
		var ns int64
		if _, err := fmt.Sscan(*o.launchNS, &ns); err == nil {
			d.launch = time.Unix(0, ns)
		}
	}
	if *o.crosshair != "" {
		if _, err := fmt.Sscanf(*o.crosshair, "%f,%f", &d.crossX, &d.crossY); err != nil {
			log.Fatalf("-crosshair: want x,y fractions, got %q", *o.crosshair)
		}
	}
	if d.bench == 0 && !d.timing && !d.memlog && !d.free && d.heapProfile == "" && d.crossX < 0 {
		return nil
	}
	return d
}

type diag struct {
	launch                time.Time
	timing, memlog, free  bool
	heapProfile           string
	crossX, crossY        float32
	bench                 time.Duration
	benchOut              bool
	firstFrame, firstData bool
	benchStart            time.Time
	stats                 frameStats
}

// hover puts the crosshair where -crosshair says, in the chart's local device pixels.
func (d *diag) hover(u *ui, size image.Point) {
	if d == nil || d.crossX < 0 {
		return
	}
	u.chart.SetHover(f32.Pt(d.crossX*float32(size.X), d.crossY*float32(size.Y)))
}

// step pans and zooms by script while benchmarking, about what a user dragging and pinching
// does: a slow sweep left and right while the bar spacing breathes between about 1.3 and
// 27 px (6 px · e^±1.5), so 40 to 800 bars are on screen. It calls the chart's Pan and ZoomAt
// directly; no pointer events are involved.
func (d *diag) step(u *ui, gtx layout.Context) bool {
	if d == nil || d.benchStart.IsZero() || u.chart.Data() == nil {
		return false
	}
	t := time.Since(d.benchStart).Seconds()
	w := u.chart.PlotWidth()
	u.chart.Pan(math.Sin(t*1.3) * 30)
	if d.benchOut {
		u.chart.ZoomAt(w, -1) // stays at the minimum bar spacing
	} else {
		target := 6 * math.Exp(1.5*math.Sin(t*0.7))
		u.chart.ZoomAt(w*0.6, (target/u.chart.Spacing()-1)*10)
	}
	return true
}

func (d *diag) frameDone(u *ui, build, total time.Duration, benching bool) {
	if d == nil {
		return
	}
	now := time.Now()
	if !d.firstFrame {
		d.firstFrame = true
		if d.timing {
			log.Printf("first frame %v after launch", now.Sub(d.launch).Round(time.Millisecond))
		}
	}
	if data := u.chart.Data(); !d.firstData && data != nil {
		d.firstData = true
		if d.timing {
			log.Printf("first chart frame %v after launch (%d bars)", now.Sub(d.launch).Round(time.Millisecond), len(data.Bars))
		}
		if d.bench > 0 {
			d.benchStart = now
			d.stats = frameStats{}
			u.w.Invalidate()
		}
	}
	if benching {
		d.stats.add(build, total, now, u.chart.VisibleBars())
		if now.Sub(d.benchStart) >= d.bench {
			d.stats.report(u.chart.Data())
			os.Exit(0)
		}
		u.w.Invalidate()
	}
}

// loaded runs after a load is shown.
func (d *diag) loaded() {
	if d == nil || !(d.memlog || d.free || d.heapProfile != "") {
		return
	}
	go func() {
		var m runtime.MemStats
		runtime.ReadMemStats(&m)
		if d.memlog {
			log.Printf("heap after load: alloc %.1f MB, sys %.1f MB, released %.1f MB", float64(m.HeapAlloc)/1e6, float64(m.HeapSys)/1e6, float64(m.HeapReleased)/1e6)
		}
		if d.heapProfile != "" {
			if out, err := os.Create(d.heapProfile); err == nil {
				_ = pprof.WriteHeapProfile(out)
				out.Close()
			}
		}
		if d.free {
			debug.FreeOSMemory()
			runtime.ReadMemStats(&m)
			log.Printf("heap after FreeOSMemory: alloc %.1f MB, released %.1f MB", float64(m.HeapAlloc)/1e6, float64(m.HeapReleased)/1e6)
		}
	}()
}

// frameStats collects frame times during the benchmark.
type frameStats struct {
	build, total []time.Duration
	last         time.Time
	gaps         []time.Duration
	visible      []int
}

func (s *frameStats) add(build, total time.Duration, now time.Time, visible int) {
	s.build = append(s.build, build)
	s.total = append(s.total, total)
	if !s.last.IsZero() {
		s.gaps = append(s.gaps, now.Sub(s.last))
	}
	s.last = now
	s.visible = append(s.visible, visible)
}

func (s *frameStats) report(d *chart.Data) {
	pct := func(xs []time.Duration, p float64) time.Duration {
		if len(xs) == 0 {
			return 0
		}
		ys := append([]time.Duration(nil), xs...)
		sort.Slice(ys, func(i, j int) bool { return ys[i] < ys[j] })
		return ys[min(len(ys)-1, int(p*float64(len(ys))))]
	}
	var sum time.Duration
	for _, g := range s.gaps {
		sum += g
	}
	fps := 0.0
	if sum > 0 {
		fps = float64(len(s.gaps)) / sum.Seconds()
	}
	minV, maxV := math.MaxInt, 0
	for _, v := range s.visible {
		minV, maxV = min(minV, v), max(maxV, v)
	}
	ms := func(d time.Duration) string { return fmt.Sprintf("%.2fms", float64(d.Microseconds())/1000) }
	fmt.Printf("BENCH %s %s bars=%d frames=%d fps=%.1f visible=%d..%d\n", d.Symbol, d.Tf, len(d.Bars), len(s.total), fps, minV, maxV)
	fmt.Printf("BENCH build(layout) p50=%s p95=%s p99=%s max=%s\n", ms(pct(s.build, .5)), ms(pct(s.build, .95)), ms(pct(s.build, .99)), ms(pct(s.build, 1)))
	fmt.Printf("BENCH frame(layout+submit) p50=%s p95=%s p99=%s max=%s\n", ms(pct(s.total, .5)), ms(pct(s.total, .95)), ms(pct(s.total, .99)), ms(pct(s.total, 1)))
	fmt.Printf("BENCH interval p50=%s p95=%s p99=%s max=%s\n", ms(pct(s.gaps, .5)), ms(pct(s.gaps, .95)), ms(pct(s.gaps, .99)), ms(pct(s.gaps, 1)))
	if mb := peakRSSMB(); mb > 0 {
		fmt.Printf("BENCH peak RSS %.1f MB\n", mb)
	}
}
