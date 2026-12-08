package chart

import (
	"image"
	"math"
	"testing"
	"time"

	"gioui.org/f32"
	"gioui.org/font"
	"gioui.org/io/input"
	"gioui.org/io/key"
	"gioui.org/io/pointer"
	"gioui.org/layout"
	"gioui.org/op"

	"tradecraft/internal/desktop/chart/scale"
	"tradecraft/internal/series"
)

// mouse sends pointer and key events to a chart and lays it out after each one.
type mouse struct {
	c   *Chart
	r   input.Router
	ops op.Ops
	gtx layout.Context
	now time.Duration // the time of the next events
}

func newMouse(c *Chart) *mouse {
	m := &mouse{c: c, gtx: testContext(), now: time.Hour}
	m.frame()
	return m
}

func (m *mouse) frame() { layoutIn(m.c, &m.r, &m.ops, m.gtx) }

func (m *mouse) send(k pointer.Kind, b pointer.Buttons, x, y float32) {
	m.r.Queue(pointer.Event{Kind: k, Source: pointer.Mouse, Buttons: b, Position: win(x, y), Time: m.now})
	m.frame()
}

func (m *mouse) press(x, y float32)   { m.send(pointer.Press, pointer.ButtonPrimary, x, y) }
func (m *mouse) drag(x, y float32)    { m.send(pointer.Move, pointer.ButtonPrimary, x, y) }
func (m *mouse) hover(x, y float32)   { m.send(pointer.Move, 0, x, y) }
func (m *mouse) release(x, y float32) { m.send(pointer.Release, 0, x, y) }

func (m *mouse) click(x, y float32) {
	m.press(x, y)
	m.release(x, y)
}

func (m *mouse) cancel() {
	m.r.Queue(pointer.Event{Kind: pointer.Cancel})
	m.frame()
}

func (m *mouse) key(n key.Name, mods key.Modifiers, s key.State) {
	m.r.Queue(key.Event{Name: n, Modifiers: mods, State: s})
	m.frame()
}

// stretchPrice drags the price axis up, which turns Auto off, and waits longer than a double click.
func (m *mouse) stretchPrice() {
	m.press(axisX, 500)
	m.drag(axisX, 400)
	m.release(axisX, 400)
	m.now += time.Second
}

// On the price axis and on the time axis in testContext, in device pixels.
const axisX, axisY = 1560, 970

func nearRange(a, b scale.Range) bool {
	return math.Abs(a.Min-b.Min) < 1e-9 && math.Abs(a.Max-b.Max) < 1e-9
}

func TestPriceAxisDragStretchesAndTurnsAutoOff(t *testing.T) {
	for _, mode := range []scale.Mode{scale.Normal, scale.Log} {
		for _, inverted := range []bool{false, true} {
			c := testChart()
			c.SetMode(mode)
			c.SetInverted(inverted)
			m := newMouse(c)
			f := c.last
			m.press(axisX, 500)
			if !c.AutoScale() {
				t.Fatal("the press turned Auto off")
			}
			for _, y := range []float32{400, 700, 500, 1200, -300, 400} { // also past both ends of the axis
				m.drag(axisX, y)
				want := f.ps.Range().ScaleAroundCenter(scale.PriceDragCoeff(f.plotH, 250, float64(y)/2))
				if got := c.last.ps.Range(); !nearRange(got, want) || c.AutoScale() {
					t.Fatalf("mode %d, inverted %v, dragged to %v: %v, want %v; auto %v", mode, inverted, y, got, want, c.AutoScale())
				}
			}
			if a, b := c.last.ps.Range(), f.ps.Range(); a.Max-a.Min >= b.Max-b.Min || c.last.ps.Conv != f.ps.Conv || c.last.view != f.view {
				t.Fatalf("mode %d: dragging up made %v of %v, in %v of %v", mode, a, b, c.last.ps.Conv, f.ps.Conv)
			}
			m.release(axisX, 400)
			want := c.last.ps.Range()
			m.hover(axisX, 300)
			if got := c.last.ps.Range(); got != want {
				t.Fatalf("the range followed the pointer after the release: %v, was %v", got, want)
			}
		}
	}
}

// The library takes up to 4 px, across and down together, for a click.
func TestSmallMovesOnAnAxisAreClicks(t *testing.T) {
	c := testChart()
	m := newMouse(c)
	for _, at := range []f32.Point{{X: axisX, Y: 500}, {X: 1000, Y: axisY}} {
		v := c.view
		m.press(at.X, at.Y)
		m.drag(at.X+4, at.Y-4)
		if !c.AutoScale() || c.view != v {
			t.Fatalf("4 dp at %v: auto %v, view %v, was %v", at, c.AutoScale(), c.view, v)
		}
		m.release(at.X+4, at.Y-4)
		m.press(at.X, at.Y)
		m.drag(at.X+5, at.Y-5)
		if at.X == axisX && c.AutoScale() || at.X != axisX && c.view == v {
			t.Fatalf("5 dp at %v did nothing", at)
		}
		m.drag(at.X, at.Y) // near the start again, but still a drag
		if at.X != axisX && math.Abs(c.view.Spacing-v.Spacing) > 1e-9 {
			t.Fatalf("back where it started: spacing %v, was %v", c.view.Spacing, v.Spacing)
		}
		m.release(at.X, at.Y)
		c.SetAutoScale(true)
	}
}

func TestPriceAxisDoubleClickRestoresAuto(t *testing.T) {
	for _, tc := range []struct {
		name string
		gap  time.Duration
		dy   float32
		auto bool
	}{
		{"100 ms apart", 100 * time.Millisecond, 0, true},
		{"600 ms apart", 600 * time.Millisecond, 0, false},
		{"4 dp apart", 100 * time.Millisecond, 8, true},
		{"5 dp apart", 100 * time.Millisecond, 10, false},
	} {
		c := testChart()
		m := newMouse(c)
		want := c.last.ps
		m.stretchPrice()
		m.click(axisX, 600)
		if c.AutoScale() {
			t.Fatal("one click turned Auto on")
		}
		m.now += tc.gap
		m.click(axisX, 600+tc.dy)
		if c.AutoScale() != tc.auto || (c.last.ps == want) != tc.auto {
			t.Errorf("%s: auto %v, scale %+v", tc.name, c.AutoScale(), c.last.ps)
		}
	}
}

func TestADragIsNotHalfADoubleClick(t *testing.T) {
	c := testChart()
	m := newMouse(c)
	m.stretchPrice()

	// There and back, then a click where it started.
	m.press(axisX, 500)
	m.drag(axisX, 540)
	m.drag(axisX, 500)
	m.release(axisX, 500)
	m.click(axisX, 500)
	if c.AutoScale() {
		t.Fatal("a drag and a click turned Auto on")
	}

	// A click, then a press that becomes a drag: it goes on from the range on screen.
	m.now += time.Second
	m.click(axisX, 600)
	before := c.last.ps.Range()
	m.press(axisX, 600)
	m.drag(axisX, 700)
	want := before.ScaleAroundCenter(scale.PriceDragCoeff(c.last.plotH, 300, 350))
	if got := c.last.ps.Range(); !nearRange(got, want) {
		t.Fatalf("a drag right after a click: %v, want %v", got, want)
	}
	m.release(axisX, 700)
	if c.AutoScale() {
		t.Fatal("a click and a drag turned Auto on")
	}

	// A click on each axis.
	m.now += time.Second
	v := c.view
	m.click(axisX, 870) // on the axis, over the strip of A and L
	m.click(axisX-80, 946)
	if c.AutoScale() || c.view != v {
		t.Fatal("clicks on two axes made a double click")
	}
}

func TestTimeAxisDragStretches(t *testing.T) {
	c := testChart()
	m := newMouse(c)
	v := c.view
	m.press(1000, axisY)
	for _, x := range []float32{800, 1200, -100, 800} {
		m.drag(x, axisY)
		want := v.Spacing * (v.Width - math.Max(0, float64(x)/2)) / (v.Width - 500)
		if math.Abs(c.view.Spacing-want) > 1e-9 || c.view.RightOffset != v.RightOffset || !c.AutoScale() {
			t.Fatalf("dragged to %v: spacing %v, want %v; right offset %v, was %v; auto %v", x, c.view.Spacing, want, c.view.RightOffset, v.RightOffset, c.AutoScale())
		}
	}
	m.release(800, axisY)
	v = c.view
	m.hover(700, axisY)
	if c.view != v {
		t.Fatal("the view followed the pointer after the release")
	}
}

func TestTimeAxisDoubleClickRestoresDefault(t *testing.T) {
	c := testChart()
	m := newMouse(c)
	c.Pan(3000)
	m.click(1000, axisY)
	m.now += 600 * time.Millisecond
	v := c.view
	m.click(1000, axisY)
	if c.view != v {
		t.Fatalf("600 ms apart: %+v, was %+v", c.view, v)
	}
	m.now += 100 * time.Millisecond
	m.click(1000, axisY)
	if c.view.Spacing != 6 || c.view.RightOffset != 8 {
		t.Fatalf("spacing %v, right offset %v", c.view.Spacing, c.view.RightOffset)
	}
}

func TestPriceAxisDragDisabledInPercent(t *testing.T) {
	for _, mode := range []scale.Mode{scale.Percent, scale.Indexed} {
		c := testChart()
		c.SetMode(mode)
		m := newMouse(c)
		want := c.last.ps
		m.press(axisX, 500)
		m.drag(axisX, 300)
		m.release(axisX, 300)
		if c.last.ps != want || !c.AutoScale() {
			t.Fatalf("mode %d: auto %v, %+v, was %+v", mode, c.AutoScale(), c.last.ps, want)
		}
		c.SetAutoScale(false)
		m.now += time.Second
		m.click(axisX, 500)
		m.click(axisX, 500)
		if !c.AutoScale() {
			t.Fatalf("mode %d: a double click left Auto off", mode)
		}
	}
}

// As in the library, the crosshair is off over the axes and on over the plot, also while an axis is
// dragged. While the plot is dragged it stays on, at the plot's edge.
func TestCrosshairAroundTheAxes(t *testing.T) {
	c := testChart()
	m := newMouse(c)
	on := func(what string, want bool) {
		t.Helper()
		if (c.last.hover >= 0) != want {
			t.Errorf("%s: crosshair on is %v", what, !want)
		}
	}
	m.hover(500, 400)
	on("over the plot", true)
	m.hover(axisX, 400)
	on("over the price axis", false)
	m.hover(500, axisY)
	on("over the time axis", false)
	m.hover(axisX, axisY)
	on("over the corner", false)
	for _, at := range []f32.Point{{X: axisX, Y: 500}, {X: 1000, Y: axisY}} {
		m.press(at.X, at.Y)
		on("axis pressed", false)
		m.drag(at.X-20, at.Y-20)
		on("axis dragged", false)
		m.drag(700, 400)
		on("axis dragged over the plot", true)
		m.drag(at.X, at.Y)
		on("and back", false)
		m.release(at.X, at.Y)
		on("axis released", false)
	}
	m.press(500, 400)
	m.drag(axisX, 500)
	on("plot dragged over the price axis", true)
	if c.last.hoverY != 250 {
		t.Errorf("crosshair at %v", c.last.hoverY)
	}
	m.drag(700, -40)
	on("plot dragged above the chart", true)
	if c.last.hoverY != 0 {
		t.Errorf("crosshair at %v above the chart", c.last.hoverY)
	}
	m.release(700, -40)
	on("released there", false)
}

func TestCancelEndsAnAxisDrag(t *testing.T) {
	c := testChart()
	m := newMouse(c)
	for _, at := range []f32.Point{{X: axisX, Y: 500}, {X: 1000, Y: axisY}} {
		m.press(at.X, at.Y)
		m.drag(at.X-60, at.Y-60)
		view, ps := c.view, c.last.ps
		m.cancel()
		m.drag(at.X-200, at.Y-200) // Gio doesn't know about a press any more
		m.hover(at.X, at.Y)
		if c.view != view || c.last.ps != ps || c.drag != (axisDrag{}) {
			t.Fatalf("after a cancel: view %+v, was %+v; scale %+v, was %+v", c.view, view, c.last.ps, ps)
		}
	}
}

func TestBarsDuringAnAxisDrag(t *testing.T) {
	next := func(c *Chart, high float64) series.Candle {
		b := c.data.Bars[len(c.data.Bars)-1]
		b.Time += 3600
		b.High = high
		return b
	}

	// The first bar changes the range on screen between the press and the drag, which starts from
	// what is on screen then.
	for _, mode := range []scale.Mode{scale.Normal, scale.Log} {
		c := testChart()
		if mode == scale.Log {
			c = xrpChart() // the bar also changes the log formula
		}
		c.SetMode(mode)
		m := newMouse(c)
		m.press(axisX, 500)
		c.AppendBar(next(c, 130), nil)
		m.frame()
		from := c.last.ps
		m.drag(axisX, 480)
		c.AppendBar(next(c, 190), nil)
		b := c.data.Bars[len(c.data.Bars)-1]
		b.Low = 20
		c.UpdateLastBar(b, nil)
		for _, y := range []float32{480, 420} {
			m.drag(axisX, y)
			want := from.Range().ScaleAroundCenter(scale.PriceDragCoeff(c.last.plotH, 250, float64(y)/2))
			if got := c.last.ps.Range(); !nearRange(got, want) || c.last.ps.Conv != from.Conv {
				t.Fatalf("mode %d at %v: %v, want %v", mode, y, got, want)
			}
		}
	}

	// Scrolled back, the same bars stay on screen, and at the last bar the view follows it. Renko
	// makes all its bars again (see rebuild).
	for _, typ := range []Type{Candles, Renko} {
		for _, pan := range []float64{0, 900} {
			c, _ := typeChart(typ, fixtureBars(t, 3000))
			m := newMouse(c)
			c.Pan(pan)
			m.frame()
			m.press(1000, axisY)
			m.drag(960, axisY)
			b := c.data.Bars[len(c.data.Bars)-1]
			for range 4 {
				n, right := len(c.disp.bars), c.view.RightOffset
				_, edge := c.view.Logical()
				at := c.disp.times[c.last.lo]
				sp := c.view.Spacing
				b.Time += 3600
				b.Open, b.Close = b.Close, b.Close*1.03
				b.High, b.Low = b.Close, b.Open
				c.AppendBar(b, nil)
				m.drag(960, axisY)
				if len(c.disp.bars) == n {
					t.Fatalf("%s: no new bar", typ.ID())
				}
				if c.view.Spacing != sp {
					t.Fatalf("%s, panned by %v: spacing %v, was %v", typ.ID(), pan, c.view.Spacing, sp)
				}
				if pan == 0 {
					if c.view.RightOffset != right {
						t.Fatalf("%s: right offset %v, was %v", typ.ID(), c.view.RightOffset, right)
					}
					continue
				}
				if _, e := c.view.Logical(); typ == Candles && e != edge {
					t.Fatalf("%s: the right edge is at %v, was at %v", typ.ID(), e, edge)
				}
				if got := c.disp.times[c.last.lo]; typ == Renko && math.Abs(float64(got-at)) > 2*86400 {
					t.Fatalf("%s: the first bar is from %d, was from %d", typ.ID(), got, at)
				}
			}
		}
	}
}

// Renko holds a view that is scrolled back while its bars change (see hold). Going back to the last
// bar ends that, even when the held view happens to be the one it goes to.
func TestResetsFollowTheLastBarAgain(t *testing.T) {
	for _, tc := range []struct {
		name  string
		reset func(m *mouse)
		right float64
	}{
		{"⌥R", func(m *mouse) { m.key("R", key.ModAlt, key.Press); m.key("R", key.ModAlt, key.Release) }, 9},
		{"double click", func(m *mouse) { m.click(1000, axisY); m.click(1000, axisY) }, 8},
	} {
		c, _ := typeChart(Renko, fixtureBars(t, 3000))
		m := newMouse(c)
		b := c.data.Bars[len(c.data.Bars)-1]
		add := func() {
			b.Time += 3600
			b.Open, b.Close = b.Close, b.Close*1.03
			b.High, b.Low = b.Close, b.Open
			c.AppendBar(b, nil)
			m.frame()
		}
		follows := func(when string) {
			t.Helper()
			for range 5 {
				add()
				if _, hi := c.view.Visible(); hi != len(c.disp.bars)-1 || math.Abs(c.view.RightOffset-tc.right) > 1e-9 || c.hold.on {
					t.Fatalf("%s %s: the last bar on screen is %d of %d, right offset %v, held %v", tc.name, when, hi, len(c.disp.bars), c.view.RightOffset, c.hold.on)
				}
			}
		}
		c.Pan(2000)
		m.frame()
		add()
		if !c.hold.on {
			t.Fatal("the view isn't held")
		}
		tc.reset(m)
		follows("after a pan")

		m.now += time.Second
		tc.reset(m)
		m.now += time.Second
		c.hold = hold{on: true, view: c.view, time: c.disp.times[10], right: 100}
		tc.reset(m)
		m.now += time.Second
		follows("in the same view")
	}
}

// What replaces the bars or the range also ends the drag of it, so the old one can't come back.
func TestChangesThatEndAnAxisDrag(t *testing.T) {
	for _, tc := range []struct {
		name   string
		change func(c *Chart)
		time   bool // it ends a drag of the time axis, too
	}{
		{"type", func(c *Chart) { c.SetType(Area) }, true},
		{"series", func(c *Chart) { c.SetSeries(xrpChart().data) }, true},
		{"reset", (*Chart).ResetView, true},
		{"mode", func(c *Chart) { c.SetMode(scale.Log) }, false},
		{"auto", func(c *Chart) { c.SetAutoScale(true) }, false},
	} {
		for _, at := range []f32.Point{{X: axisX, Y: 500}, {X: 1000, Y: axisY}} {
			c := testChart()
			m := newMouse(c)
			m.press(at.X, at.Y)
			m.drag(at.X-60, at.Y-60)
			tc.change(c)
			m.frame()
			// A new mode leaves auto scale as the drag put it (TestModeKeepsAManualRange).
			view, ps, auto := c.view, c.last.ps, c.AutoScale()
			m.drag(at.X-100, at.Y-100)
			moved := c.view != view || c.last.ps != ps || c.AutoScale() != auto
			if ends := tc.time || at.X == axisX; moved == ends {
				t.Errorf("%s, dragged from %v: the chart moved: %v", tc.name, at, moved)
			}
			m.release(at.X-100, at.Y-100)
			c.SetAutoScale(true)
			m.now += time.Second
			m.stretchPrice()
			if c.AutoScale() {
				t.Errorf("%s: the next drag does nothing", tc.name)
			}
		}
	}
}

func TestResizeDuringADrag(t *testing.T) {
	for _, at := range []f32.Point{{X: axisX, Y: 500}, {X: 1000, Y: axisY}} {
		c := testChart()
		m := newMouse(c)
		m.press(at.X, at.Y)
		m.drag(at.X-100, at.Y-100)
		m.gtx.Constraints = layout.Exact(image.Pt(1100, 700))
		m.frame()
		sp, r := c.view.Spacing, c.last.ps.Range()
		m.drag(at.X-100, at.Y-100)
		m.drag(at.X-102, at.Y-102)
		// What 1 dp more does in the new size.
		x, y := float64(at.X-100)/2, float64(at.Y-100)/2
		if at.X == axisX {
			r = r.ScaleAroundCenter(scale.PriceDragCoeff(c.last.plotH, y, y-1))
			if got := c.last.ps.Range(); !nearRange(got, r) {
				t.Errorf("the range is %v, want %v", got, r)
			}
		} else if want := sp * (c.view.Width - x + 1) / (c.view.Width - x); math.Abs(c.view.Spacing-want) > 1e-9 {
			t.Errorf("the spacing is %v, want %v", c.view.Spacing, want)
		}
	}
}

func TestAxisInputWithoutBars(t *testing.T) {
	for _, d := range []*Data{nil, {Symbol: "TEST:X", Tf: "1h"}} {
		c := New(shaper, Dark)
		if d != nil {
			c.SetSeries(d)
		}
		m := newMouse(c)
		for _, at := range []f32.Point{{X: axisX, Y: 500}, {X: 1000, Y: axisY}, {X: 500, Y: 400}} {
			m.press(at.X, at.Y)
			m.drag(at.X-60, at.Y-60)
			m.release(at.X-60, at.Y-60)
			m.click(at.X, at.Y)
			m.click(at.X, at.Y)
		}
		m.key("R", key.ModAlt, key.Press)
		if !c.AutoScale() {
			t.Fatal("a drag turned Auto off")
		}
		c.SetSeries(testChart().data)
		m.frame()
		if lo, hi := c.view.Visible(); lo != 2000-160 || hi != 1999 {
			t.Fatalf("visible %d..%d", lo, hi)
		}
	}
}

// However often the axis is dragged, there is a scale to draw.
func TestPriceAxisDragLimits(t *testing.T) {
	for _, mode := range []scale.Mode{scale.Normal, scale.Log} {
		// From 880 and not from the axis' foot: its lowest 30 dp are the strip of A and L.
		for _, to := range []float32{0, 880} {
			c := testChart()
			c.SetMode(mode)
			m := newMouse(c)
			for i := range 500 {
				m.press(axisX, 880-to)
				m.drag(axisX, to)
				m.release(axisX, to)
				r := c.last.ps.Range()
				if !c.lastOK || !finite(r.Min) || !finite(r.Max) || r.Min >= r.Max || len(c.last.ticks) > 100 {
					t.Fatalf("mode %d, %d drags to %v: drawn %v, %v, %d ticks", mode, i+1, to, c.lastOK, r, len(c.last.ticks))
				}
				for _, p := range c.last.ticks {
					if !finite(p.Y) || !finite(p.Logical) {
						t.Fatalf("mode %d, %d drags to %v: tick %+v", mode, i+1, to, p)
					}
				}
				m.now += time.Second
			}
			m.click(axisX, 500)
			m.click(axisX, 500)
			// The axis can be wider than at first, with fewer bars in view.
			got, want := c.last.ps, testFrame(t, mode).ps
			if !c.AutoScale() || math.Abs(got.Min-want.Min) > 0.5 || math.Abs(got.Max-want.Max) > 0.5 {
				t.Fatalf("mode %d: %+v after a double click, want %+v", mode, got, want)
			}
		}
	}
}

// testFrame is the first frame of testChart in a mode.
func testFrame(t *testing.T, mode scale.Mode) frame {
	t.Helper()
	c := testChart()
	c.SetMode(mode)
	newMouse(c)
	return c.last
}

func TestDragsRebuildTheBody(t *testing.T) {
	c := testChart()
	m := newMouse(c)
	for _, tc := range []struct {
		name string
		at   f32.Point
	}{{"price axis", f32.Pt(axisX, 500)}, {"time axis", f32.Pt(1000, axisY)}, {"plot", f32.Pt(700, 400)}} {
		m.press(tc.at.X, tc.at.Y)
		for i := range 3 {
			before, b := dump(&c.body).sum, c.bodyBuilds
			m.drag(tc.at.X-float32(i+1)*30, tc.at.Y-float32(i+1)*30)
			after := dump(&c.body).sum
			if c.bodyBuilds != b+1 || after == before {
				t.Fatalf("%s: the body was built %d times, same picture %v", tc.name, c.bodyBuilds-b, after == before)
			}
			c.bodyOK, c.lastOK = false, false
			m.frame()
			if dump(&c.body).sum != after {
				t.Fatalf("%s: the cached body isn't what a new one draws", tc.name)
			}
		}
		b := c.bodyBuilds
		m.release(tc.at.X-90, tc.at.Y-90)
		m.hover(tc.at.X, tc.at.Y)
		if c.bodyBuilds != b {
			t.Fatalf("%s: built again without a drag", tc.name)
		}
	}
}

// drawn fails unless the last frame has a plot and a scale to draw in it.
func drawn(t *testing.T, c *Chart, when string) {
	t.Helper()
	f := &c.last
	ok := c.lastOK && f.plot.Dx() >= 10 && finite(f.ps.Min) && finite(f.ps.Max) && f.ps.Min < f.ps.Max && len(f.ticks) <= 200
	ok = ok && finite(f.view.Spacing) && f.view.Spacing > 0 && finite(f.view.RightOffset)
	for _, p := range f.ticks {
		ok = ok && finite(p.Y) && finite(p.Logical) && finite(p.Price)
	}
	for _, l := range f.labels {
		ok = ok && finite(l.X)
	}
	for _, y := range []float64{0, f.plotH} {
		ok = ok && finite(f.ps.Price(y))
	}
	if !ok {
		t.Fatalf("%s: drawn %v, axis %v dp, plot %v, range %v, %d ticks, view %+v", when, c.lastOK, f.axisW, f.plot, f.ps.Range(), len(f.ticks), f.view)
	}
}

// isReset fails unless the chart shows its last 160 bars with Auto on.
func isReset(t *testing.T, c *Chart, when string) {
	t.Helper()
	drawn(t, c, when)
	n := len(c.disp.bars)
	left, right := c.view.Logical()
	if math.Abs(left-float64(max(0, n-160))) > 1e-6 || math.Abs(right-float64(n+8)) > 1e-6 || !c.AutoScale() || c.last.axisW > 100 {
		t.Fatalf("%s: from %v to %v of %d bars, auto %v, axis %v dp", when, left, right, n, c.AutoScale(), c.last.axisW)
	}
}

// resets are the ways back to a normal chart.
var resets = []struct {
	name string
	do   func(m *mouse)
}{
	{"⌥R", func(m *mouse) { m.key("R", key.ModAlt, key.Press) }},
	{"series", func(m *mouse) { m.c.SetSeries(xrpChart().data); m.frame() }},
	{"type", func(m *mouse) { m.c.SetType(Area); m.frame() }},
}

// On a log scale a drag of a wide range is many decades, and the labels of such prices can be wider
// than the chart.
func TestAxisAndPlotDragsKeepTheChart(t *testing.T) {
	for _, mode := range []scale.Mode{scale.Normal, scale.Log} {
		for _, inverted := range []bool{false, true} {
			for _, down := range []bool{false, true} {
				for _, reset := range resets {
					c := testChart()
					c.SetMode(mode)
					c.SetInverted(inverted)
					m := newMouse(c)
					from, to := float32(940), float32(0)
					if down {
						from, to = to, from
					}
					for i := range 39 {
						if i%13 < 3 {
							m.press(axisX, 0)
							m.drag(axisX, 940)
							m.release(axisX, 940)
							drawn(t, c, "after dragging the axis")
							m.now += time.Second
							continue
						}
						m.press(500, from)
						m.drag(500, (from+to)/2)
						drawn(t, c, "dragging the plot")
						m.drag(500, to)
						m.release(500, to)
						drawn(t, c, "after dragging the plot")
					}
					if c.last.axisW > 100 {
						t.Fatalf("mode %d: the axis is %v dp wide", mode, c.last.axisW)
					}
					reset.do(m)
					isReset(t, c, reset.name)
				}
			}
		}
	}
}

// The limit stops a drag of the plot at it, not before it.
func TestPlotDragGoesToTheLimit(t *testing.T) {
	for _, step := range []float32{10, 940} {
		c := testChart()
		c.SetMode(scale.Log)
		m := newMouse(c)
		for range 3 {
			m.press(axisX, 0)
			m.drag(axisX, 940)
			m.release(axisX, 940)
			m.now += time.Second
		}
		for range 3 {
			m.press(500, 0)
			for y := step; y <= 940; y += step {
				m.drag(500, y)
			}
			m.release(500, 940)
		}
		if got := c.last.ps.Price(0); got < 0.8e15 || got > 1.2e15 {
			t.Errorf("in steps of %v px the top of the plot is at %v", step, got)
		}
	}
}

// A range can be beyond the limits from the start: prices can be that high, or flat.
func TestRangesBeyondTheLimitsCanBeDraggedBack(t *testing.T) {
	for _, mode := range []scale.Mode{scale.Normal, scale.Log} {
		price := func(p float64) float64 { return scale.Conv{Mode: mode}.To(p) }
		for _, tc := range []struct {
			name string
			r    scale.Range
			y    float32 // where the axis is dragged to from 500
		}{
			{"too wide", scale.Range{Min: -price(1e17), Max: price(1e17)}, 300},
			{"too high", scale.Range{Min: price(1e16), Max: price(1e17)}, 300},
			{"too narrow", scale.Range{Min: price(100), Max: price(100) + 1e-11}, 700},
		} {
			c := testChart()
			c.SetMode(mode)
			m := newMouse(c)
			c.SetAutoScale(false)
			r := tc.r
			c.manual = &r
			m.frame()
			m.press(axisX, 500)
			m.drag(axisX, tc.y)
			want := tc.r.ScaleAroundCenter(scale.PriceDragCoeff(c.last.plotH, 250, float64(tc.y)/2))
			got := c.last.ps.Range()
			if tol := (want.Max - want.Min) / 1e2; math.Abs(got.Min-want.Min) > tol || math.Abs(got.Max-want.Max) > tol {
				t.Errorf("mode %d, %s: %v became %v, want %v", mode, tc.name, tc.r, got, want)
			}
			m.drag(axisX, 1000-tc.y) // the other way, further out
			if got := c.last.ps.Range(); math.Abs(got.Min-tc.r.Min) > 1e-9*math.Abs(tc.r.Min) || math.Abs(got.Max-tc.r.Max) > 1e-9*math.Abs(tc.r.Max) {
				t.Errorf("mode %d, %s: dragged out, %v became %v", mode, tc.name, tc.r, got)
			}
			m.release(axisX, 1000-tc.y)
			if tc.name == "too high" {
				before := *c.manual
				m.press(500, 600)
				m.drag(500, 700) // to higher prices
				if *c.manual != before {
					t.Errorf("mode %d: scrolled out from %v to %v", mode, before, *c.manual)
				}
				m.drag(500, 500)
				if c.manual.Max >= before.Max {
					t.Errorf("mode %d: %v can't be scrolled back", mode, before)
				}
			}
		}
	}
}

// The width of the price axis is kept from frame to frame. One that leaves no plot must not stay,
// wherever it came from, and while it was there it must not have changed the view.
func TestStaleAxisWidthRecovers(t *testing.T) {
	for _, w := range []int{300, 740, 790, 796, 828, 100000} {
		c := testChart()
		m := newMouse(c)
		c.ZoomAt(300, 10)
		c.ZoomAt(300, 10)
		c.ZoomAt(300, 10)
		m.frame()
		v, ps := c.view, c.last.ps
		c.axisW, c.lastOK = w, false
		m.frame()
		drawn(t, c, "the next frame")
		if c.view.Spacing != v.Spacing || c.view.RightOffset != v.RightOffset || c.last.axisW > 70 || math.Abs(c.last.ps.Min-ps.Min) > 0.5 {
			t.Errorf("%d dp: view %+v, was %+v; axis %v dp", w, c.view, v, c.last.axisW)
		}
		for _, reset := range resets {
			c := testChart()
			m := newMouse(c)
			c.axisW = w
			reset.do(m)
			isReset(t, c, reset.name)
		}
	}
}

func TestNarrowWindowRecovers(t *testing.T) {
	// In device pixels. From 130 there is a plot, and the view is fitted to it, as in the library.
	for _, w := range []int{1, 40, 100, 119, 129, 130, 150, 200} {
		c := testChart()
		m := newMouse(c)
		v := c.view
		size := m.gtx.Constraints
		for range 2 {
			m.gtx.Constraints = layout.Exact(image.Pt(w, 1000))
			m.frame()
			m.frame()
			if c.lastOK == c.last.plot.Empty() {
				t.Fatalf("%d px: drawn %v in the plot %v", w, c.lastOK, c.last.plot)
			}
			m.gtx.Constraints = size
			m.frame()
			drawn(t, c, "wide again")
			if w < 130 && (c.view.Spacing != v.Spacing || c.view.RightOffset != v.RightOffset) {
				t.Errorf("%d px: view %+v, was %+v", w, c.view, v)
			}
		}
		m.key("R", key.ModAlt, key.Press)
		isReset(t, c, "⌥R")
	}
}

// A window can have room for the width the axis starts with, but not for its labels.
func TestWindowTooNarrowForTheLabels(t *testing.T) {
	c := testChart()
	for i := range c.data.Bars {
		b := &c.data.Bars[i]
		b.Open, b.High, b.Low, b.Close = b.Open*1000, b.High*1000, b.Low*1000, b.Close*1000
	}
	m := newMouse(c)
	v, size := c.view, m.gtx.Constraints
	if c.last.axisW < 66 {
		t.Fatalf("the axis is %v dp wide", c.last.axisW)
	}
	m.gtx.Constraints = layout.Exact(image.Pt(2*int(c.last.axisW)+8, 1000))
	m.frame()
	if c.lastOK || !c.last.plot.Empty() {
		t.Fatalf("drawn %v, plot %v", c.lastOK, c.last.plot)
	}
	m.press(60, 500) // there is nothing to drag
	m.drag(20, 300)
	m.release(20, 300)
	m.gtx.Constraints = size
	m.frame()
	drawn(t, c, "wide again")
	if c.view != v || !c.AutoScale() {
		t.Fatalf("view %+v, was %+v; auto %v", c.view, v, c.AutoScale())
	}
}

// Around 0 the length of the range is no part of the value.
func TestNarrowingAroundZero(t *testing.T) {
	c := testChart()
	m := newMouse(c)
	c.SetAutoScale(false)
	c.manual = &scale.Range{Min: -1, Max: 1}
	for range 500 {
		m.press(axisX, 880) // over the strip of A and L, which is the axis' lowest 30 dp
		m.drag(axisX, 0)
		m.release(axisX, 0)
		m.now += time.Second
	}
	drawn(t, c, "after 500 drags")
	if r := c.last.ps.Range(); r.Max > 1e-6 {
		t.Fatalf("the range is still %v", r)
	}
}

// A second button during a drag is no new press.
func TestSecondButtonDuringADrag(t *testing.T) {
	for _, at := range []f32.Point{{X: axisX, Y: 500}, {X: 1000, Y: axisY}, {X: 500, Y: 400}} {
		a, b := newMouse(testChart()), newMouse(testChart())
		both := pointer.ButtonPrimary | pointer.ButtonSecondary
		for _, m := range []*mouse{a, b} {
			m.press(at.X, at.Y)
			m.drag(at.X-60, at.Y-60)
			if m == b {
				m.send(pointer.Press, both, at.X-60, at.Y-60)
			}
			m.drag(at.X-100, at.Y-100)
		}
		if a.c.view != b.c.view || a.c.last.ps != b.c.last.ps {
			t.Errorf("from %v: view %+v, want %+v; scale %+v, want %+v", at, b.c.view, a.c.view, b.c.last.ps, a.c.last.ps)
		}
		b.send(pointer.Release, pointer.ButtonPrimary, at.X-100, at.Y-100)
		v, ps := b.c.view, b.c.last.ps
		b.drag(at.X, at.Y)
		b.release(at.X, at.Y)
		if b.c.view != v || b.c.last.ps != ps {
			t.Errorf("from %v: a drag after the release", at)
		}

		// With another button down first nothing starts.
		c := testChart()
		m := newMouse(c)
		v, ps = c.view, c.last.ps
		m.send(pointer.Press, pointer.ButtonSecondary, at.X, at.Y)
		m.send(pointer.Press, both, at.X, at.Y)
		m.drag(at.X-100, at.Y-100)
		if c.view != v || c.last.ps != ps {
			t.Errorf("from %v: the second button started a drag", at)
		}
	}
}

// All text on the axes has the weight for small text, except the bold time marks, and the price axis is
// as wide as that needs.
func TestAxesUseTheSmallWeight(t *testing.T) {
	width := func(w font.Weight) float64 {
		c := newClockChart("1h", 40*time.Minute)
		for i := range c.data.Bars { // long labels, for the weights to differ in width
			b := &c.data.Bars[i]
			b.Open, b.High, b.Low, b.Close = b.Open*1000, b.High*1000, b.Low*1000, b.Close*1000
		}
		c.SetSeries(c.data)
		c.Theme.SmallWeight = w
		c.frame()
		c.SetHover(f32.Pt(500, 300))
		c.frame()
		f := &c.last
		if f.hover < 0 || f.tagIdx < 0 || f.volIdx < 0 || c.text() != "40:00" {
			t.Fatalf("hovered bar %d, last price %d, volume %d, countdown %q", f.hover, f.tagIdx, f.volIdx, c.text())
		}
		price := []string{
			f.ps.Conv.PriceLabel(c.disp.bars[f.tagIdx].Close), c.text(),
			scale.FormatVolume(c.disp.bars[f.volIdx].Volume), f.ps.Conv.PriceLabel(f.ps.Price(f.hoverY)),
		}
		for _, tick := range f.ticks {
			price = append(price, tick.Label)
		}
		for _, s := range price {
			if need := axisNeeds(c.Chart, f, s); f.axisW < need {
				t.Errorf("weight %v: the axis is %v dp wide, %q needs %v", w, f.axisW, s, need)
			}
		}
		texts := append(price, scale.CrosshairTime(c.disp.times[f.hover], c.data.Time))
		bold := 0
		for _, l := range f.labels {
			if !l.Bold {
				texts = append(texts, l.Text)
				continue
			}
			bold++
			if !showsAxisTextIn(c.Chart, &c.ops, l.Text, font.Bold) {
				t.Errorf("weight %v: %q isn't bold", w, l.Text)
			}
		}
		if len(f.ticks) < 3 || bold == 0 || bold == len(f.labels) {
			t.Fatalf("%d prices, and %d of %d times are bold", len(f.ticks), bold, len(f.labels))
		}
		for _, s := range texts {
			for _, in := range []font.Weight{font.Normal, font.Medium, font.SemiBold} {
				if got := showsAxisTextIn(c.Chart, &c.ops, s, in); got != (in == w) {
					t.Errorf("weight %v: %q in weight %v: %v", w, s, in, got)
				}
			}
		}
		return f.axisW
	}
	regular := width(font.Normal)
	width(font.Medium)
	if w := width(font.SemiBold); w <= regular {
		t.Errorf("the axis is %v dp wide in SemiBold, %v in Regular", w, regular)
	}
}
