package chart

import (
	"image"
	"math"
	"testing"
	"time"

	"gioui.org/f32"
	"gioui.org/io/input"
	"gioui.org/io/key"
	"gioui.org/io/pointer"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/text"
	"gioui.org/unit"

	"tradecraft/internal/desktop/chart/scale"
	"tradecraft/internal/desktop/fonts"
	"tradecraft/internal/series"
)

// The chart sits below a 88 px toolbar in these tests, so window and chart coordinates differ.
const top = 88

// layoutFrame lays the chart out once through a Gio input router, the way a window frame does,
// at y = top in a 1600×1088 device-pixel window at 2× scale.
func layoutFrame(c *Chart, r *input.Router, ops *op.Ops) {
	layoutIn(c, r, ops, testContext())
}

// testContext is the context layoutFrame uses, without its ops and input.
func testContext() layout.Context {
	return layout.Context{Constraints: layout.Exact(image.Pt(1600, 1000)), Metric: unit.Metric{PxPerDp: 2, PxPerSp: 2}}
}

// layoutIn is layoutFrame with another size, scale or locale, taken from gtx.
func layoutIn(c *Chart, r *input.Router, ops *op.Ops, gtx layout.Context) {
	ops.Reset()
	gtx.Ops, gtx.Now, gtx.Source = ops, time.Now(), r.Source()
	t := op.Offset(image.Pt(0, top)).Push(ops)
	c.Layout(gtx)
	t.Pop()
	r.Frame(ops)
}

var shaper = text.NewShaper(text.NoSystemFonts(), text.WithCollection(fonts.Collection()))

func testBars(n int) []series.Candle {
	bars := make([]series.Candle, n)
	for i := range bars {
		p := 100 + 10*math.Sin(float64(i)/50)
		bars[i] = series.Candle{Time: int64(1700000000 + i*3600), Open: p, High: p + 1, Low: p - 1, Close: p + 0.5, Volume: 10}
	}
	return bars
}

func testChart() *Chart {
	c := New(shaper, Dark)
	c.SetSeries(&Data{Symbol: "TEST:X", Tf: "1h", Provider: "test", Bars: testBars(2000), Time: scale.TimeFormat{TimeVisible: true}})
	return c
}

func win(x, y float32) f32.Point { return f32.Pt(x, y+top) }

func TestFirstFrameShowsTheLast160Bars(t *testing.T) {
	c := testChart()
	var r input.Router
	var ops op.Ops
	layoutFrame(c, &r, &ops)
	if lo, hi := c.view.Visible(); lo != 2000-160 || hi != 1999 {
		t.Fatalf("visible %d..%d", lo, hi)
	}
}

func TestDragPansAndKeepsTheCrosshair(t *testing.T) {
	c := testChart()
	var r input.Router
	var ops op.Ops
	layoutFrame(c, &r, &ops)
	ro := c.view.RightOffset
	r.Queue(
		pointer.Event{Kind: pointer.Press, Source: pointer.Mouse, Buttons: pointer.ButtonPrimary, Position: win(800, 400)},
		pointer.Event{Kind: pointer.Move, Source: pointer.Mouse, Buttons: pointer.ButtonPrimary, Position: win(1000, 410)},
	)
	layoutFrame(c, &r, &ops)
	// 200 device px at 2× is 100 dp: older bars come into view.
	if want := ro - 100/c.view.Spacing; math.Abs(c.view.RightOffset-want) > 1e-6 {
		t.Fatalf("after drag right offset = %v, want %v", c.view.RightOffset, want)
	}
	if !c.hovering || c.hover != f32.Pt(1000, 410) {
		t.Fatalf("crosshair during drag: hovering %v at %v, want (1000,410) in chart coordinates", c.hovering, c.hover)
	}
	if f, _ := c.compute(c.gtx()); f.hover < 0 {
		t.Fatal("no crosshair while dragging")
	}
	r.Queue(pointer.Event{Kind: pointer.Release, Source: pointer.Mouse, Position: win(1000, 410)})
	layoutFrame(c, &r, &ops)
	if c.dragging {
		t.Fatal("still dragging after release")
	}
}

func TestCancelHidesTheCrosshairWithoutMovingIt(t *testing.T) {
	c := testChart()
	var r input.Router
	var ops op.Ops
	layoutFrame(c, &r, &ops)
	r.Queue(pointer.Event{Kind: pointer.Move, Source: pointer.Mouse, Position: win(700, 300)})
	layoutFrame(c, &r, &ops)
	if !c.hovering || c.hover != f32.Pt(700, 300) {
		t.Fatalf("hover %v %v, want (700,300) local to the chart", c.hovering, c.hover)
	}
	r.Queue(pointer.Event{Kind: pointer.Cancel})
	layoutFrame(c, &r, &ops)
	if c.hovering || c.dragging {
		t.Fatalf("after cancel: hovering %v, dragging %v", c.hovering, c.dragging)
	}
	if c.hover != f32.Pt(700, 300) {
		t.Fatalf("cancel moved the crosshair to %v", c.hover)
	}
}

func TestWheelZoomsLikeTheBrowser(t *testing.T) {
	c := testChart()
	var r input.Router
	var ops op.Ops
	layoutFrame(c, &r, &ops)
	for _, dy := range []float32{-400, -20, 60} {
		x := float32(500)
		at := c.view.FloatIndex(float64(x) / 2)
		sp := c.view.Spacing
		r.Queue(pointer.Event{Kind: pointer.Scroll, Source: pointer.Mouse, Position: win(x, 400), Scroll: f32.Pt(0, dy)})
		layoutFrame(c, &r, &ops)
		want := sp * (1 + scale.WheelScale(scrollToCSS(float64(dy), 2))/10)
		if math.Abs(c.view.Spacing-want) > 1e-9 {
			t.Fatalf("scroll %v: spacing %v -> %v, want %v", dy, sp, c.view.Spacing, want)
		}
		if math.Abs(c.view.FloatIndex(float64(x)/2)-at) > 1e-5 {
			t.Fatalf("scroll %v moved the bar under the pointer: %v -> %v", dy, at, c.view.FloatIndex(float64(x)/2))
		}
	}
	// One wheel event never zooms more than 10%, at any display scale.
	sp := c.view.Spacing
	r.Queue(pointer.Event{Kind: pointer.Scroll, Source: pointer.Mouse, Position: win(500, 400), Scroll: f32.Pt(0, -5000)})
	layoutFrame(c, &r, &ops)
	if math.Abs(c.view.Spacing/sp-1.1) > 1e-9 {
		t.Fatalf("a big wheel event zoomed by %v", c.view.Spacing/sp)
	}
	// Horizontal scroll pans 0.8 px per px, towards newer bars for a positive delta.
	ro := c.view.RightOffset
	r.Queue(pointer.Event{Kind: pointer.Scroll, Source: pointer.Mouse, Position: win(500, 400), Scroll: f32.Pt(-100, 0)})
	layoutFrame(c, &r, &ops)
	if want := ro + 0.8*scrollToCSS(-100, 2)/c.view.Spacing; math.Abs(c.view.RightOffset-want) > 1e-9 {
		t.Fatalf("horizontal scroll: right offset %v -> %v, want %v", ro, c.view.RightOffset, want)
	}
}

func TestPinch(t *testing.T) {
	c := New(shaper, Dark)
	c.Pinch(2, 100) // no data yet: ignored, not queued
	c.SetSeries(&Data{Symbol: "TEST:X", Tf: "1h", Bars: testBars(500)})
	c.Pinch(2, 100) // data but not laid out yet: ignored too
	var r input.Router
	var ops op.Ops
	layoutFrame(c, &r, &ops)
	if lo, hi := c.view.Visible(); lo != 500-160 || hi != 499 {
		t.Fatalf("pinches before the first frame changed the view: %d..%d", lo, hi)
	}
	at := c.view.FloatIndex(300)
	sp := c.view.Spacing
	c.Pinch(1.25, 600) // chart-local device px: 300 dp
	if want := sp * (1 + 100*math.Log(1.25)/100/10); math.Abs(c.view.Spacing-want) > 1e-9 {
		t.Fatalf("pinch: spacing %v, want %v", c.view.Spacing, want)
	}
	if math.Abs(c.view.FloatIndex(300)-at) > 1e-5 {
		t.Fatal("pinch moved the bar under the fingers")
	}
}

func TestAppendAndUpdateBars(t *testing.T) {
	c := testChart()
	c.SetLines([]Overlay{{Label: "EMA", Values: make([]float64, 2000)}})
	var r input.Router
	var ops op.Ops
	layoutFrame(c, &r, &ops)
	ro := c.view.RightOffset
	b := c.data.Bars[1999]
	b.Time += 3600
	c.AppendBar(b, []float64{42})
	layoutFrame(c, &r, &ops)
	if len(c.data.Bars) != 2001 || c.data.Lines[0].Values[2000] != 42 || c.view.RightOffset != ro {
		t.Fatalf("append: %d bars, line %v, right offset %v -> %v", len(c.data.Bars), c.data.Lines[0].Values[2000], ro, c.view.RightOffset)
	}
	if _, hi := c.view.Visible(); hi != 2000 {
		t.Fatalf("the new bar is not on screen: visible up to %d", hi)
	}
	b.Close += 5
	c.UpdateLastBar(b, []float64{43})
	if len(c.data.Bars) != 2001 || c.data.Bars[2000].Close != b.Close || c.data.Lines[0].Values[2000] != 43 {
		t.Fatal("update last bar")
	}
	// A new symbol resets the view.
	c.view.Pan(500)
	c.SetSeries(&Data{Symbol: "TEST:Y", Tf: "1h", Bars: testBars(300)})
	layoutFrame(c, &r, &ops)
	if lo, hi := c.view.Visible(); lo != 140 || hi != 299 {
		t.Fatalf("new series visible %d..%d", lo, hi)
	}
}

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
	m.click(axisX, 940)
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

func TestPlotDragScrollsPriceWhenAutoIsOff(t *testing.T) {
	for _, mode := range []scale.Mode{scale.Normal, scale.Log} {
		for _, inverted := range []bool{false, true} {
			c := testChart()
			c.SetMode(mode)
			c.SetInverted(inverted)
			m := newMouse(c)
			m.press(600, 400)
			m.drag(600, 300)
			if !c.AutoScale() || c.last.ps != c.compute0(t).ps {
				t.Fatalf("mode %d: a drag with Auto on: auto %v", mode, c.AutoScale())
			}
			m.release(600, 300)

			c.SetAutoScale(false)
			m.frame()
			at, idx, ps := c.last.ps.Price(200), c.IndexAt(600), c.last.ps
			m.press(600, 400)
			for _, p := range []f32.Point{{X: 620, Y: 500}, {X: 500, Y: 130}, {X: 500, Y: -60}, {X: 640, Y: 260}} { // the third is above the chart
				m.drag(p.X, p.Y)
				if got := c.last.ps.Price(float64(p.Y) / 2); math.Abs(got-at) > 1e-9 {
					t.Fatalf("mode %d, inverted %v, at %v: price %v under the pointer, was %v", mode, inverted, p, got, at)
				}
				if got := c.IndexAt(p.X); math.Abs(got-idx) > 1e-5 {
					t.Fatalf("at %v: bar %v under the pointer, was %v", p, got, idx)
				}
			}
			if a, b := c.last.ps.Range(), ps.Range(); math.Abs((a.Max-a.Min)-(b.Max-b.Min)) > 1e-9 || c.last.ps.Conv != ps.Conv || a == b {
				t.Fatalf("mode %d: %v from %v", mode, a, b)
			}

			// Turned over in the same frame, the prices already move the new way.
			before := *c.manual
			c.SetInverted(!inverted)
			m.drag(640, 280)
			if up := c.manual.Min > before.Min; up != inverted {
				t.Fatalf("inverted %v: dragged down, %v became %v", !inverted, before, *c.manual)
			}
		}
	}
}

// compute0 is a frame computed from what the chart has now.
func (c *Chart) compute0(t *testing.T) frame {
	t.Helper()
	f, ok := c.compute(c.gtx())
	if !ok {
		t.Fatal("nothing to draw")
	}
	return f
}

func TestAltRResetsTheView(t *testing.T) {
	c := testChart()
	m := newMouse(c)
	c.Pan(700)
	c.ZoomAt(300, 4)
	m.frame()
	m.stretchPrice()
	m.key("R", key.ModAlt, key.Press)
	v := c.view
	lo, hi := v.Visible()
	if lo != 2000-160 || hi != 1999 || !c.AutoScale() || math.Abs(v.Spacing-v.Width/169) > 1e-9 || v.RightOffset != 9 {
		t.Fatalf("visible %d..%d, auto %v, view %+v", lo, hi, c.AutoScale(), v)
	}
	if want := testFrame(t, scale.Normal).ps; c.last.ps != want {
		t.Fatalf("scale %+v, want %+v", c.last.ps, want)
	}
	m.key("R", key.ModAlt, key.Release)

	// With nothing to reset, the chart still takes input afterwards.
	m.key("R", key.ModAlt, key.Press)
	if !c.ready() || c.view != v {
		t.Fatalf("again: ready %v, view %+v", c.ready(), c.view)
	}

	// Without data there is nothing to do.
	New(shaper, Dark).ResetView()
}

func TestCtrlWheelZoomsAtThePointer(t *testing.T) {
	c := testChart()
	m := newMouse(c)
	wheel := func(x, y float32, mods key.Modifiers) {
		m.r.Queue(pointer.Event{Kind: pointer.Scroll, Source: pointer.Mouse, Modifiers: mods, Position: win(x, y), Scroll: f32.Pt(0, -120)})
		m.frame()
	}
	// On the axes too, as in the browser. Right of the plot the zoom is at its right edge.
	for _, p := range []f32.Point{{X: 500, Y: 400}, {X: 500, Y: axisY}, {X: axisX, Y: 400}, {X: axisX, Y: axisY}} {
		v, x := c.view, float32(math.Min(float64(p.X), 2*c.view.Width))
		at := c.IndexAt(x)
		wheel(p.X, p.Y, key.ModCtrl)
		if want := v.Spacing * (1 + scale.WheelScale(scrollToCSS(-120, 2))/10); math.Abs(c.view.Spacing-want) > 1e-9 || want <= v.Spacing {
			t.Fatalf("at %v: spacing %v, want %v", p, c.view.Spacing, want)
		}
		if got := c.IndexAt(x); math.Abs(got-at) > 1e-5 {
			t.Fatalf("at %v: bar %v under the pointer, was %v", p, got, at)
		}
	}
	// Shift still pans.
	v := c.view
	wheel(500, 400, key.ModShift)
	if c.view.Spacing != v.Spacing || c.view.RightOffset == v.RightOffset {
		t.Fatalf("shift and the wheel: %+v, was %+v", c.view, v)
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

func TestCursors(t *testing.T) {
	c := testChart()
	m := newMouse(c)
	for _, mode := range allModes {
		c.SetMode(mode)
		m.frame()
		price := pointer.CursorNorthSouthResize
		if mode == scale.Percent || mode == scale.Indexed {
			price = pointer.CursorDefault
		}
		for _, tc := range []struct {
			x, y float32
			want pointer.Cursor
		}{{500, 400, pointer.CursorCrosshair}, {axisX, 400, price}, {500, axisY, pointer.CursorEastWestResize}, {axisX, axisY, pointer.CursorDefault}} {
			m.hover(tc.x, tc.y)
			m.frame()
			if got := m.r.Cursor(); got != tc.want {
				t.Errorf("mode %d at %v, %v: %v, want %v", mode, tc.x, tc.y, got, tc.want)
			}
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

// A press on the corner or with another button drags nothing.
func TestPressesThatDontDrag(t *testing.T) {
	c := testChart()
	m := newMouse(c)
	v := c.view
	m.press(axisX, axisY)
	m.drag(axisX-300, axisY-300)
	m.release(axisX-300, axisY-300)
	for _, at := range []f32.Point{{X: 500, Y: 400}, {X: axisX, Y: 500}, {X: 1000, Y: axisY}} {
		m.send(pointer.Press, pointer.ButtonSecondary, at.X, at.Y)
		m.send(pointer.Move, pointer.ButtonSecondary, at.X-100, at.Y-100)
		m.release(at.X-100, at.Y-100)
	}
	if c.view != v || !c.AutoScale() {
		t.Fatalf("view %+v, was %+v; auto %v", c.view, v, c.AutoScale())
	}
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
			view, ps := c.view, c.last.ps
			m.drag(at.X-100, at.Y-100)
			moved := c.view != view || c.last.ps != ps || !c.AutoScale()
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
		for _, to := range []float32{0, 940} {
			c := testChart()
			c.SetMode(mode)
			m := newMouse(c)
			for i := range 500 {
				m.press(axisX, 940-to)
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

// gtx is a context for calling compute directly, matching layoutFrame's.
func (c *Chart) gtx() layout.Context {
	gtx := testContext()
	gtx.Ops = new(op.Ops)
	return gtx
}
