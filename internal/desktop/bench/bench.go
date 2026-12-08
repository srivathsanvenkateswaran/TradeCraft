// Package bench moves a chart by script and times the frames it takes: -bench of the desktop app
// (cmd/tradecraft-desktop) and ?bench=pan of the page (cmd/tradecraft-web). Both make the same steps, so
// their numbers in docs/desktop-perf.md and docs/web-perf.md can be compared.
package bench

import (
	"math"
	"slices"
	"time"

	"tradecraft/internal/desktop/chart"
	"tradecraft/internal/desktop/chart/scale"
)

// Pan moves a chart for a while and times its frames. It calls the chart's methods directly; no pointer
// events are involved. It is for the goroutine that lays the chart out: Step before a frame's layout, and
// Done once the frame is submitted. Whoever draws the frames asks for the next one until Done says that it
// is over.
//
// Without Bars and ZoomedOut it is about what a user dragging and pinching does: a slow sweep left and right
// while the bar spacing breathes between about 1.3 and 27 px (6 px · e^±1.5), so 40 to 800 bars are on
// screen.
type Pan struct {
	For       time.Duration
	Bars      int  // show this many bars, or all if the chart type has fewer, and only pan
	ZoomedOut bool // zoom all the way out first (most bars on screen) and only pan

	start        time.Time // zero when it isn't running
	sweep, swept float64   // see pan

	build, frame, gaps     []time.Duration
	last                   time.Time
	minVisible, maxVisible int
}

// Start starts it.
func (p *Pan) Start(now time.Time) { p.start = now }

// Running is whether it has started and isn't over.
func (p *Pan) Running() bool { return !p.start.IsZero() }

// Step moves c to where it is at now. It is false, and c stays, when Pan isn't running or c has no bars.
func (p *Pan) Step(c *chart.Chart, now time.Time) bool {
	if !p.Running() || c.Data() == nil {
		return false
	}
	t := now.Sub(p.start).Seconds()
	if p.Bars > 0 || p.ZoomedOut {
		p.pan(c, t)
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
func (p *Pan) pan(c *chart.Chart, t float64) {
	if p.sweep == 0 {
		w := c.PlotWidth()
		bars := len(chart.DisplayBars(c.Type(), c.Data().Bars))
		show := min(p.Bars, bars)
		if p.ZoomedOut {
			show = int(w / scale.MinSpacing)
		}
		c.SetLogicalRange(float64(bars-show), float64(bars-1))
		p.sweep = min(2800, float64(bars-show)*c.Spacing())
		if p.sweep < w/10 {
			p.sweep = -w / 10
		}
	}
	at := p.sweep * (1 - math.Cos(t*1.3)) / 2
	c.Pan(at - p.swept)
	p.swept = at
}

// Done counts a frame that Step moved the chart for: it was submitted at now, took build to lay out and
// frame to lay out and submit, and has visible bars in view. It is true after the last one.
func (p *Pan) Done(now time.Time, build, frame time.Duration, visible int) (over bool) {
	p.build, p.frame = append(p.build, build), append(p.frame, frame)
	if len(p.frame) == 1 {
		p.minVisible = visible
	} else {
		p.gaps = append(p.gaps, now.Sub(p.last))
	}
	p.last = now
	p.minVisible, p.maxVisible = min(p.minVisible, visible), max(p.maxVisible, visible)
	if now.Sub(p.start) < p.For {
		return false
	}
	p.start = time.Time{}
	return true
}

// Result is what a Pan measured.
type Result struct {
	Frames                 int
	Seconds                float64 // from the first frame to the last
	FPS                    float64 // the frames after the first, by Seconds
	Build                  Times   // to lay a frame out
	Frame                  Times   // to lay a frame out and submit it
	Interval               Times   // between the ends of two frames
	MinVisible, MaxVisible int     // bars in view
}

// Result is what the frames so far took.
func (p *Pan) Result() Result {
	r := Result{
		Frames: len(p.frame), Build: TimesOf(p.build), Frame: TimesOf(p.frame), Interval: TimesOf(p.gaps),
		MinVisible: p.minVisible, MaxVisible: p.maxVisible,
	}
	var sum time.Duration
	for _, g := range p.gaps {
		sum += g
	}
	if sum > 0 {
		r.Seconds = sum.Seconds()
		r.FPS = float64(len(p.gaps)) / r.Seconds
	}
	return r
}

// Times is how long something took that was done many times: the percentiles and the longest.
type Times struct{ P50, P95, P99, Max time.Duration }

// TimesOf is the Times of ds, and zero for none.
func TimesOf(ds []time.Duration) Times {
	if len(ds) == 0 {
		return Times{}
	}
	sorted := slices.Sorted(slices.Values(ds))
	at := func(p float64) time.Duration { return sorted[min(len(sorted)-1, int(p*float64(len(sorted))))] }
	return Times{at(.5), at(.95), at(.99), at(1)}
}
