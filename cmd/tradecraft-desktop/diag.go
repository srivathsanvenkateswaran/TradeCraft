package main

// Measurement and screenshot hooks, and the card for judging text. None of this runs unless one of its
// flags is set: the app's own loop only calls the nil-safe methods of diag.

import (
	"errors"
	"flag"
	"fmt"
	"image"
	"log"
	"math"
	"os"
	"runtime"
	"runtime/pprof"
	"sort"
	"sync/atomic"
	"time"

	"gioui.org/f32"
	"gioui.org/font"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
	"gioui.org/unit"

	"tradecraft/internal/desktop/chart"
	"tradecraft/internal/desktop/chart/scale"
)

// idleWait is how long after the first chart frame -idle starts to measure. The app gives the memory that
// loading took back by itself right after that frame (see leavesGarbage), so the wait isn't for that. It keeps
// the CPU time of this and of the rest of the start out of the measurement.
const idleWait = 20 * time.Second

// chartWindow is a window whose chart the hooks drive and measure: 1a's bare window (*ui) or the shell.
type chartWindow interface {
	Chart() *chart.Chart
	// ChartRect is where the chart was laid out, in px of the window.
	ChartRect() image.Rectangle
}

// settled is whether w shows what it is to show. The shell computes its indicators after its bars have
// arrived, and a measurement starts once they are drawn too. 1a's window has its line with the bars.
func settled(w chartWindow) bool {
	s, ok := w.(interface{ Settled() bool })
	return !ok || s.Settled()
}

// shellMeasures is the flags of the hooks that work in the measured shell (-shell). -memlog and
// -heapprofile log after each load of 1a's window, which the shell has no hook for.
var shellMeasures = map[string]bool{
	"bench": true, "bench-bars": true, "bench-zoomed-out": true, "bench-hold": true, "idle": true,
	"timing": true, "launch-ns": true, "crosshair": true,
}

type diag struct {
	// wake asks the window for a frame, and end makes it close as when the user closes it (attach).
	wake, end func()

	launch         time.Time
	timing, memlog bool
	heapProfile    string
	cross          bool // whether there is a -crosshair
	crossX, crossY float32
	hovered        int // see hover

	bench, benchHold time.Duration
	benchBars        int
	benchOut         bool
	idle             time.Duration

	firstFrame, firstData bool
	frames                atomic.Int64 // drawn so far
	benchStart            time.Time    // zero when the benchmark isn't running
	sweep, swept          float64      // see pan
	stats                 frameStats
}

func (d *diag) addFlags(fs *flag.FlagSet) {
	d.launch = time.Now()
	fs.DurationVar(&d.bench, "bench", 0, "after the chart loads, pan and zoom by script for this long (e.g. 15s), print frame stats and exit. It calls the chart's Pan and ZoomAt each frame; no input events are involved")
	fs.BoolVar(&d.benchOut, "bench-zoomed-out", false, "with -bench: zoom all the way out first (most bars on screen) and only pan")
	fs.IntVar(&d.benchBars, "bench-bars", 0, "with -bench: show this many bars, or all if the chart type has fewer, and only pan")
	fs.DurationVar(&d.benchHold, "bench-hold", 0, "with -bench: after the stats, leave the chart still for this long, print \"BENCH hold\" and only then exit")
	fs.DurationVar(&d.idle, "idle", 0, "from 20s after the first chart frame, count the CPU time and the frames of this long (e.g. 10s), print them and exit")
	fs.BoolVar(&d.timing, "timing", false, "log the time to the first frame and to the first chart frame; -bench and -idle do, too")
	fs.Func("launch-ns", "with -timing: the launch time in Unix `nanoseconds`, to measure startup from (default: process start)", func(s string) error {
		var ns int64
		if _, err := fmt.Sscan(s, &ns); err != nil {
			return err
		}
		d.launch = time.Unix(0, ns)
		return nil
	})
	fs.BoolVar(&d.memlog, "memlog", false, "log the Go heap after each load")
	fs.Func("crosshair", "put the crosshair at `x,y` (fractions of the chart area), for screenshots", func(s string) error {
		if _, err := fmt.Sscanf(s, "%f,%f", &d.crossX, &d.crossY); err != nil {
			return errors.New("want x,y fractions")
		}
		d.cross = true
		return nil
	})
	fs.StringVar(&d.heapProfile, "heapprofile", "", "write a heap profile to this `file` after each load")
}

// check is whether the flags make sense together. set has the names of those on the command line.
func (d *diag) check(set map[string]bool) error {
	for name, ok := range map[string]bool{"bench": d.bench > 0, "bench-bars": d.benchBars > 0, "bench-hold": d.benchHold > 0, "idle": d.idle > 0} {
		if set[name] && !ok {
			return fmt.Errorf("-%s has to be more than 0", name)
		}
	}
	for _, name := range []string{"bench-bars", "bench-hold", "bench-zoomed-out"} {
		if set[name] && d.bench == 0 {
			return fmt.Errorf("-%s only works with -bench", name)
		}
	}
	if d.benchBars > 0 && d.benchOut {
		return errors.New("-bench-bars and -bench-zoomed-out are two different zooms: use one of them")
	}
	if d.idle > 0 {
		if d.bench > 0 {
			return errors.New("-idle and -bench can't measure in the same run")
		}
		if _, ok := cpuTime(); !ok {
			return errors.New("-idle can't tell the CPU time on this system")
		}
	}
	return nil
}

// start is nil when no diagnostic flag is set.
func (d *diag) start() *diag {
	if d.bench > 0 || d.idle > 0 {
		d.timing = true
	}
	if !d.timing && !d.memlog && d.heapProfile == "" && !d.cross {
		return nil
	}
	return d
}

// attach gives the hooks the window: wake is its Invalidate, and end closes it once a measurement is over.
// Both may be called on any goroutine.
func (d *diag) attach(wake, end func()) {
	if d != nil {
		d.wake, d.end = wake, end
	}
}

// hover puts the crosshair where -crosshair says, as a part of the chart's area. Gio sends the chart a
// Cancel in its second frame, which hides it, so hover asks for frames until that has passed.
func (d *diag) hover(w chartWindow, gtx layout.Context) {
	if d == nil || !d.cross {
		return
	}
	c := w.Chart()
	if c.Data() == nil {
		return
	}
	size := w.ChartRect().Size()
	c.SetHover(f32.Pt(d.crossX*float32(size.X), d.crossY*float32(size.Y)))
	if d.hovered < 3 {
		d.hovered++
		gtx.Execute(op.InvalidateCmd{})
	}
}

// step moves the chart by script while benchmarking. It calls the chart's methods directly; no pointer
// events are involved. It is false when there is no benchmark running.
//
// Without -bench-bars and -bench-zoomed-out it is about what a user dragging and pinching does: a slow
// sweep left and right while the bar spacing breathes between about 1.3 and 27 px (6 px · e^±1.5), so
// 40 to 800 bars are on screen.
func (d *diag) step(w chartWindow) bool {
	if d == nil || d.benchStart.IsZero() {
		return false
	}
	c := w.Chart()
	if c.Data() == nil {
		return false
	}
	t := time.Since(d.benchStart).Seconds()
	if d.benchBars > 0 || d.benchOut {
		d.pan(c, t)
		return true
	}
	c.Pan(math.Sin(t*1.3) * 30)
	target := 6 * math.Exp(1.5*math.Sin(t*0.7))
	c.ZoomAt(c.PlotWidth()*0.6, (target/c.Spacing()-1)*10)
	return true
}

// pan moves the bars to where they are t seconds into a benchmark that only pans: from the last ones
// sweep dp towards the first and back, over and over. That is at most 2,800 dp, where it gets up to
// 30 dp a frame at 60 fps. A type with few bars has less, so that the plot stays full. If all its bars, or
// nearly all, are in view, they move the other way by a tenth of the plot.
func (d *diag) pan(c *chart.Chart, t float64) {
	if d.sweep == 0 {
		w := c.PlotWidth()
		bars := len(chart.DisplayBars(c.Type(), c.Data().Bars))
		show := min(d.benchBars, bars)
		if d.benchOut {
			show = int(w / scale.MinSpacing)
		}
		c.SetLogicalRange(float64(bars-show), float64(bars-1))
		d.sweep = min(2800, float64(bars-show)*c.Spacing())
		if d.sweep < w/10 {
			d.sweep = -w / 10
		}
	}
	at := d.sweep * (1 - math.Cos(t*1.3)) / 2
	c.Pan(at - d.swept)
	d.swept = at
}

// frameDone counts a frame of w and times it while the benchmark runs. The measurements start with the
// first frame that has the chart's bars and in which w has settled.
func (d *diag) frameDone(w chartWindow, build, total time.Duration, benching bool) {
	if d == nil {
		return
	}
	c := w.Chart()
	now := time.Now()
	d.frames.Add(1)
	if !d.firstFrame {
		d.firstFrame = true
		if d.timing {
			log.Printf("first frame %v after launch", now.Sub(d.launch).Round(time.Millisecond))
		}
	}
	if data := c.Data(); !d.firstData && data != nil && settled(w) {
		d.firstData = true
		if d.timing {
			log.Printf("first chart frame %v after launch (%d bars)", now.Sub(d.launch).Round(time.Millisecond), len(data.Bars))
		}
		if d.bench > 0 {
			d.benchStart = now
			d.stats = frameStats{}
			d.wake()
		}
		if d.idle > 0 {
			go func() {
				cpu, frames := d.measureIdle(idleWait, d.idle)
				fmt.Printf("IDLE cpu=%s frames=%d\n", ms(cpu), frames)
				d.end()
			}()
		}
	}
	if benching {
		d.stats.add(build, total, now, c.VisibleBars())
		if now.Sub(d.benchStart) < d.bench {
			d.wake()
			return
		}
		d.benchStart = time.Time{}
		d.stats.report(c.Data())
		if d.benchHold == 0 {
			d.end()
			return
		}
		time.AfterFunc(d.benchHold, func() {
			fmt.Println("BENCH hold")
			d.end()
		})
	}
}

// measureIdle waits and then counts the process' CPU time and the frames it draws over dur.
func (d *diag) measureIdle(wait, dur time.Duration) (cpu time.Duration, frames int64) {
	time.Sleep(wait)
	cpu0, _ := cpuTime()
	frames0 := d.frames.Load()
	time.Sleep(dur)
	cpu1, _ := cpuTime()
	return cpu1 - cpu0, d.frames.Load() - frames0
}

// loadFailed ends a run that has nothing to measure now.
func (d *diag) loadFailed(err error) {
	if d != nil && (d.bench > 0 || d.idle > 0) {
		log.Fatalf("nothing to measure: %v", err)
	}
}

// loaded runs after a load is shown.
func (d *diag) loaded() {
	if d == nil || !(d.memlog || d.heapProfile != "") {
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
	fmt.Printf("BENCH %s %s bars=%d frames=%d fps=%.1f visible=%d..%d\n", d.Symbol, d.Tf, len(d.Bars), len(s.total), fps, minV, maxV)
	fmt.Printf("BENCH build(layout) p50=%s p95=%s p99=%s max=%s\n", ms(pct(s.build, .5)), ms(pct(s.build, .95)), ms(pct(s.build, .99)), ms(pct(s.build, 1)))
	fmt.Printf("BENCH frame(layout+submit) p50=%s p95=%s p99=%s max=%s\n", ms(pct(s.total, .5)), ms(pct(s.total, .95)), ms(pct(s.total, .99)), ms(pct(s.total, 1)))
	fmt.Printf("BENCH interval p50=%s p95=%s p99=%s max=%s\n", ms(pct(s.gaps, .5)), ms(pct(s.gaps, .95)), ms(pct(s.gaps, .99)), ms(pct(s.gaps, 1)))
	if mb := peakRSSMB(); mb > 0 {
		fmt.Printf("BENCH peak RSS %.1f MB\n", mb)
	}
}

func ms(d time.Duration) string { return fmt.Sprintf("%.2fms", float64(d.Microseconds())/1000) }

// drawSpecimen draws a card in the middle of the chart with the same text in each size and weight, for
// comparing with the browser's Settings dialog. The card looks like that dialog (.modal-card and
// .modal-body in web/css/app.css).
func (u *ui) drawSpecimen(gtx layout.Context) {
	const (
		sample     = "The quick brown fox 0123456789"
		rowH, gap  = 22, 8 // a row, and what is between two sizes
		nameW      = 96
		padX, padY = 14, 12
		width      = padX + nameW + 250 + padX
		height     = padY + 4*3*rowH + 3*gap + padY
	)
	area, size := gtx.Constraints.Max, image.Pt(gtx.Dp(width), gtx.Dp(height))
	defer op.Offset(image.Pt((area.X-size.X)/2, (area.Y-size.Y)/2)).Push(gtx.Ops).Pop()
	line, r := max(1, gtx.Dp(1)), gtx.Dp(8)
	card := image.Rectangle{Max: size}
	paint.FillShape(gtx.Ops, u.theme.Tokens.Border, clip.UniformRRect(card, r).Op(gtx.Ops))
	paint.FillShape(gtx.Ops, u.theme.Tokens.Panel, clip.UniformRRect(card.Inset(line), r-line).Op(gtx.Ops))
	y := unit.Dp(padY)
	for _, sp := range []unit.Sp{11, 12, 13, 14} {
		for _, w := range []struct {
			name   string
			weight font.Weight
		}{{"Regular", font.Normal}, {"Medium", font.Medium}, {"SemiBold", font.SemiBold}} {
			u.label(gtx, fmt.Sprintf("%g sp %s", sp, w.name), 11, u.theme.Muted, font.Normal, image.Pt(gtx.Dp(padX), gtx.Dp(y)))
			u.label(gtx, sample, sp, u.theme.Text, w.weight, image.Pt(gtx.Dp(padX+nameW), gtx.Dp(y)))
			y += rowH
		}
		y += gap
	}
}
