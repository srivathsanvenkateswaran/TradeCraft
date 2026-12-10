package chart

import (
	"flag"
	"fmt"
	"image"
	"math/rand/v2"
	"slices"
	"testing"
	"time"

	"gioui.org/f32"
	"gioui.org/io/key"
	"gioui.org/io/pointer"
	"gioui.org/layout"
	"gioui.org/unit"

	"tradecraft/internal/desktop/chart/scale"
)

var randomSteps = flag.Int("random-steps", 800, "how many random steps TestRandomInput takes from each seed")

// Whatever is done to the chart, in any order, it draws the next frame and ⌥R brings back the last bars.
func TestRandomInput(t *testing.T) {
	for seed := range uint64(6) {
		t.Run(fmt.Sprint("seed ", seed), func(t *testing.T) {
			u := &randomUser{mouse: newMouse(testChart()), rnd: rand.New(rand.NewPCG(seed, 15)), fits: true}
			checked := 0
			for i := range *randomSteps {
				u.now += time.Duration(u.rnd.IntN(800)) * time.Millisecond
				when := fmt.Sprintf("step %d, %s", i, u.step(t))
				if u.hasPicture() {
					drawn(t, u.c, when)
					u.checkReset(t, when)
					checked++
				}
			}
			if checked < *randomSteps/2 {
				t.Fatalf("only %d of %d steps had something to draw", checked, *randomSteps)
			}
		})
	}
}

type randomUser struct {
	*mouse
	rnd  *rand.Rand
	fits bool // the chart is at least as big as the smallest window
}

// hasPicture is whether there is something to draw and room for it. Renko and its like can have no bars
// when there are few raw ones.
func (u *randomUser) hasPicture() bool { return u.fits && len(u.c.disp.bars) > 0 }

// at is a position in or near the chart, in device pixels: in the plot, on an axis or anywhere.
func (u *randomUser) at() f32.Point {
	size := layout.FPt(u.gtx.Constraints.Max)
	plot := layout.FPt(u.c.last.plot.Max)
	in := func(lo, hi float32) float32 { return lo + (hi-lo)*u.rnd.Float32() }
	switch u.rnd.IntN(4) {
	case 0:
		return f32.Pt(in(0, plot.X), in(0, plot.Y))
	case 1:
		return f32.Pt(in(plot.X, size.X), in(0, plot.Y))
	case 2:
		return f32.Pt(in(0, plot.X), in(plot.Y, size.Y))
	}
	return f32.Pt(in(-0.2*size.X, 1.2*size.X), in(-0.2*size.Y, 1.2*size.Y))
}

// step does something and says what.
func (u *randomUser) step(t *testing.T) string {
	c, rnd := u.c, u.rnd
	switch k := rnd.IntN(20); {
	case k < 7: // a few drags of the same kind, which get further than single ones
		a := u.at()
		for range 1 + rnd.IntN(5) {
			b := u.at()
			if rnd.IntN(2) == 0 { // straight up or down the chart
				a.Y, b.X, b.Y = 0, a.X, float32(c.last.plot.Max.Y)
				if rnd.IntN(2) == 0 {
					a.Y, b.Y = b.Y-1, 0
				}
			}
			u.press(a.X, a.Y)
			for range 1 + rnd.IntN(3) {
				mid := a.Add(b.Sub(a).Mul(rnd.Float32()))
				u.drag(mid.X, mid.Y)
				if u.hasPicture() {
					drawn(t, c, "dragging")
				}
				if rnd.IntN(8) == 0 {
					u.update()
				}
			}
			u.drag(b.X, b.Y)
			if rnd.IntN(10) == 0 {
				u.cancel()
			} else {
				u.release(b.X, b.Y)
			}
			u.now += 300 * time.Millisecond
		}
		return "drags"
	case k < 10:
		p, mods := u.at(), []key.Modifiers{0, 0, key.ModCtrl, key.ModShift}[rnd.IntN(4)]
		d := f32.Pt(float32(rnd.IntN(3)-1)*float32(rnd.IntN(400)), float32(rnd.NormFloat64()*500))
		for range 1 + rnd.IntN(20) {
			u.r.Queue(pointer.Event{Kind: pointer.Scroll, Source: pointer.Mouse, Modifiers: mods, Position: win(p.X, p.Y), Scroll: d})
			u.frame()
		}
		return fmt.Sprint("wheel ", d)
	case k < 12:
		p := u.at()
		u.click(p.X, p.Y)
		u.click(p.X, p.Y)
		return "double click"
	case k < 14:
		n := []key.Name{"L", "L", "P", "I", "I", "R"}[rnd.IntN(6)]
		u.key(n, key.ModAlt, key.Press)
		u.key(n, key.ModAlt, key.Release)
		return "⌥" + string(n)
	case k < 16:
		r := []float32{1, 1.25, 2, 3}[rnd.IntN(4)]
		w, h := 480+rnd.IntN(1500), 276+rnd.IntN(1000) // from the smallest window, less its toolbar
		if u.fits = rnd.IntN(4) > 0; !u.fits {
			w, h = 1+rnd.IntN(200), 1+rnd.IntN(200)
		}
		u.gtx.Metric = unit.Metric{PxPerDp: r, PxPerSp: r}
		u.gtx.Constraints = layout.Exact(image.Pt(int(float32(w)*r), int(float32(h)*r)))
		u.frame()
		return fmt.Sprintf("resize to %d×%d at %v", w, h, r)
	case k < 18:
		for range 1 + rnd.IntN(5) {
			u.update()
		}
		return "update"
	case k < 19:
		c.SetAutoScale(rnd.IntN(2) == 0)
		u.frame()
		return fmt.Sprint("auto ", c.AutoScale())
	}
	if rnd.IntN(2) == 0 {
		c.SetType(Types[rnd.IntN(len(Types))])
		u.frame()
		return c.Type().ID()
	}
	d := *testChart().data
	if rnd.IntN(2) == 0 {
		d = *xrpChart().data
	}
	n := []int{1, 2, 50, 900}[rnd.IntN(4)]
	d.Bars = slices.Clone(d.Bars[:n])
	c.SetSeries(&d)
	u.frame()
	return fmt.Sprint("series of ", n)
}

// update changes the last bar or adds one, mostly near the last price.
func (u *randomUser) update() {
	b := u.c.data.Bars[len(u.c.data.Bars)-1]
	move := 1 + u.rnd.NormFloat64()*0.003
	if u.rnd.IntN(20) == 0 {
		move = 0.5 + u.rnd.Float64()
	}
	add := u.rnd.IntN(2) == 0
	if add {
		b.Time += 3600
		b.Open, b.High, b.Low = b.Close, b.Close, b.Close
	}
	b.Close *= move
	b.High, b.Low = max(b.High, b.Close), min(b.Low, b.Close)
	if add {
		u.c.AppendBar(b, nil)
	} else {
		u.c.UpdateLastBar(b, nil)
	}
	u.frame()
}

// checkReset presses ⌥R on a copy of the chart, which goes on as it is.
func (u *randomUser) checkReset(t *testing.T, when string) {
	t.Helper()
	c := u.c
	d := New(shaper, Dark)
	d.data, d.tf, d.disp = c.data, c.tf, c.disp
	d.disp.times = slices.Clone(c.disp.times)
	d.setWeights(0)
	d.view, d.fresh, d.home, d.hold = c.view, c.fresh, c.home, c.hold
	d.mode, d.inverted, d.auto, d.manualLog, d.axisW = c.mode, c.inverted, c.auto, c.manualLog, c.axisW
	if c.manual != nil {
		r := *c.manual
		d.manual = &r
	}
	m := &mouse{c: d, gtx: u.gtx}
	m.frame()
	m.key("R", key.ModAlt, key.Press)
	isReset(t, d, "⌥R after "+when)
	if d.Mode() != c.Mode() || d.last.ps.Conv.Mode == scale.Log != (c.Mode() == scale.Log) {
		t.Fatalf("%s: ⌥R changed the mode", when)
	}
}
