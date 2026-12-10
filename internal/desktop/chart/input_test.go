package chart

import (
	"image"
	"math"
	"slices"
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

	"tradecraft/internal/desktop/chart/fixture"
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

// layoutIn is layoutFrame with another size, scale, locale or time, taken from gtx.
func layoutIn(c *Chart, r *input.Router, ops *op.Ops, gtx layout.Context) {
	ops.Reset()
	gtx.Ops, gtx.Source = ops, r.Source()
	if gtx.Now.IsZero() {
		gtx.Now = time.Now()
	}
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
	c.draw.recording = true // the drawing layer's tests read what it drew
	c.SetSeries(&Data{Symbol: "TEST:X", Tf: "1h", Provider: "test", Bars: testBars(2000), Time: scale.TimeFormat{TimeVisible: true}})
	return c
}

func win(x, y float32) f32.Point { return f32.Pt(x, y+top) }

// isHome checks that the view is the one that the first series is shown with, tradingview.com's: bars 6 dp apart
// and room for 10 after the last one.
func isHome(t *testing.T, c *Chart, when string) {
	t.Helper()
	if v := c.view; v.Spacing != 6 || v.RightOffset != 10 || v.N != len(c.disp.bars) {
		t.Fatalf("%s: the view is %+v of %d bars, want a spacing of 6 and 10 bars' room", when, v, len(c.disp.bars))
	}
}

func TestFirstFrameShowsTheLastBars(t *testing.T) {
	c := testChart()
	var r input.Router
	var ops op.Ops
	layoutFrame(c, &r, &ops)
	isHome(t, c, "the first frame")
}

func TestSetLogicalRange(t *testing.T) {
	c := testChart()
	var r input.Router
	var ops op.Ops
	c.SetLogicalRange(500, 899)
	layoutFrame(c, &r, &ops)
	isHome(t, c, "set before the first frame")
	c.SetLogicalRange(500, 899)
	if lo, hi := c.view.Visible(); lo != 500 || hi != 899 {
		t.Fatalf("visible %d..%d, want 500..899", lo, hi)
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

// The wheel zooms around the plot's right edge, as measured on tradingview.com (measurements file, section
// 27): the space right of the last bar stays as it is, with the last bar in view and without, wherever on
// the chart the pointer is but on the price axis. Ctrl, which is how a trackpad's pinch arrives in a page and on Windows, changes
// nothing about that.
func TestTheWheelZoomsAroundTheRightEdge(t *testing.T) {
	mods := []key.Modifiers{0}
	if !zoomsAtPointer(key.ModCtrl) {
		mods = append(mods, key.ModCtrl)
	}
	for _, back := range []float64{0, 400} {
		c := testChart()
		m := newMouse(c)
		c.Pan(back)
		for _, mod := range mods {
			for _, p := range []f32.Point{{X: 500, Y: 400}, {X: 1200, Y: 100}, {X: 500, Y: axisY}, {X: axisX, Y: axisY}} {
				for _, dy := range []float32{-400, -20, 60} {
					v := c.view
					m.r.Queue(pointer.Event{Kind: pointer.Scroll, Source: pointer.Mouse, Modifiers: mod, Position: win(p.X, p.Y), Scroll: f32.Pt(0, dy)})
					m.frame()
					want := v.Spacing * (1 + scale.WheelScale(scrollToCSS(float64(dy), 2))/10)
					if math.Abs(c.view.Spacing-want) > 1e-9 || c.view.RightOffset != v.RightOffset {
						t.Fatalf("%q with %v at %v: spacing %v and right offset %v, want %v and %v",
							mod, dy, p, c.view.Spacing, c.view.RightOffset, want, v.RightOffset)
					}
				}
			}
		}
	}
}

// With ⌘ on a Mac the wheel zooms around the pointer, and with Ctrl on Linux, where no pinch arrives.
// Right of the plot that is the plot's right edge. Without the modifier the same scroll ends elsewhere.
func TestTheWheelWithAModifierZoomsAtThePointer(t *testing.T) {
	if !zoomsAtPointer(key.ModShortcut) {
		t.Skip("Ctrl with the wheel is a pinch here")
	}
	c := testChart()
	m := newMouse(c)
	plain := newMouse(testChart())
	for mod, m := range map[key.Modifiers]*mouse{0: plain, key.ModShortcut: m} {
		m.r.Queue(pointer.Event{Kind: pointer.Scroll, Source: pointer.Mouse, Modifiers: mod, Position: win(500, 400), Scroll: f32.Pt(0, -120)})
		m.frame()
	}
	if c.view.Spacing != plain.c.view.Spacing || c.view.RightOffset == plain.c.view.RightOffset {
		t.Errorf("the view with the modifier is %+v, without it %+v", c.view, plain.c.view)
	}
	for _, p := range []f32.Point{{X: 500, Y: 400}, {X: 500, Y: axisY}, {X: axisX, Y: axisY}} {
		v, x := c.view, float32(math.Min(float64(p.X), 2*c.view.Width))
		at := c.IndexAt(x)
		m.r.Queue(pointer.Event{Kind: pointer.Scroll, Source: pointer.Mouse, Modifiers: key.ModShortcut, Position: win(p.X, p.Y), Scroll: f32.Pt(0, -120)})
		m.frame()
		if want := v.Spacing * (1 + scale.WheelScale(scrollToCSS(-120, 2))/10); math.Abs(c.view.Spacing-want) > 1e-9 || want <= v.Spacing {
			t.Fatalf("at %v: spacing %v, want %v", p, c.view.Spacing, want)
		}
		if got := c.IndexAt(x); math.Abs(got-at) > 1e-5 {
			t.Fatalf("at %v: bar %v under the pointer, was %v", p, got, at)
		}
	}
}

func TestZoomsAtPointerOn(t *testing.T) {
	for _, tc := range []struct {
		goos           string
		shortcut, mods key.Modifiers
		want           bool
	}{
		{"darwin", key.ModCommand, key.ModCommand, true},
		{"darwin", key.ModCommand, key.ModCommand | key.ModShift, true},
		{"darwin", key.ModCommand, key.ModCtrl, false},
		{"darwin", key.ModCommand, 0, false},
		{"js", key.ModCommand, key.ModCommand, true}, // a page on a Mac
		{"js", key.ModCommand, key.ModCtrl, false},   // a pinch
		{"js", key.ModCtrl, key.ModCtrl, false},      // a page elsewhere: a pinch, or the key
		{"js", key.ModCtrl, key.ModCommand, false},   // the Windows key
		{"windows", key.ModCtrl, key.ModCtrl, false}, // a pinch, or the key
		{"linux", key.ModCtrl, key.ModCtrl, true},
		{"linux", key.ModCtrl, 0, false},
	} {
		if got := zoomsAtPointerOn(tc.goos, tc.shortcut, tc.mods); got != tc.want {
			t.Errorf("on %s with the shortcuts' %q, %q: %v, want %v", tc.goos, tc.shortcut, tc.mods, got, tc.want)
		}
	}
}

func TestWheelLimits(t *testing.T) {
	c := testChart()
	var r input.Router
	var ops op.Ops
	layoutFrame(c, &r, &ops)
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

// The wheel over the price axis stretches the prices and leaves the time scale alone. A scroll sideways pans there
// as over the plot, and in percent, where the axis can't be dragged, a vertical one does nothing.
func TestWheelOverThePriceAxis(t *testing.T) {
	c := testChart()
	var r input.Router
	var ops op.Ops
	layoutFrame(c, &r, &ops)
	scroll := func(x, y float32) {
		r.Queue(pointer.Event{Kind: pointer.Scroll, Source: pointer.Mouse, Position: win(float32(c.last.plot.Max.X)+40, 400), Scroll: f32.Pt(x, y)})
		layoutFrame(c, &r, &ops)
	}
	view, was := c.view, c.last.ps.Range()
	scroll(0, -50)
	if want := scale.PriceWheelCoeff(c.last.plotH, 200, scrollToCSS(-50, 2)); c.AutoScale() || c.view != view || math.Abs((c.last.ps.Max-c.last.ps.Min)/(was.Max-was.Min)-want) > 1e-9 || want >= 1 {
		t.Errorf("the prices' range went from %v to %v, want %v of it; auto %v, the view %+v", was, c.last.ps.Range(), want, c.AutoScale(), c.view)
	}
	now := c.last.ps.Range()
	scroll(-100, 0)
	if c.view.RightOffset == view.RightOffset || c.last.ps.Range() != now {
		t.Errorf("a scroll sideways left the offset at %v and the prices at %v", c.view.RightOffset, c.last.ps.Range())
	}
	c.SetMode(scale.Percent)
	layoutFrame(c, &r, &ops)
	now, view = c.last.ps.Range(), c.view
	if scroll(0, -50); c.last.ps.Range() != now || c.view != view || !c.AutoScale() {
		t.Errorf("in percent the range went from %v to %v", now, c.last.ps.Range())
	}
}

// A scroll that goes both ways zooms and pans, but the smaller direction is left out when it is under about
// a third of the other: a swipe sideways doesn't zoom. Ctrl with a sideways scroll pans as without. The
// distances are those measured on tradingview.com.
func TestAScrollsSmallerDirection(t *testing.T) {
	for _, mod := range []key.Modifiers{0, key.ModCtrl} {
		for _, tc := range []struct {
			d         f32.Point
			zoom, pan bool
		}{
			{f32.Pt(15, -50), true, false},
			{f32.Pt(-15, 50), true, false},
			{f32.Pt(20, -50), true, true},
			{f32.Pt(50, 10), false, true},
			{f32.Pt(-50, 10), false, true},
			{f32.Pt(50, 20), true, true},
			{f32.Pt(30, 0), false, true},
		} {
			c := testChart()
			m := newMouse(c)
			c.Pan(400)
			v := c.view
			m.r.Queue(pointer.Event{Kind: pointer.Scroll, Source: pointer.Mouse, Modifiers: mod, Position: win(500, 400), Scroll: tc.d})
			m.frame()
			if got := c.view.Spacing != v.Spacing; got != tc.zoom {
				t.Errorf("%q with %v zooms: %v, want %v", mod, tc.d, got, tc.zoom)
			}
			if zoomsAtPointer(mod) && tc.zoom {
				continue // that moves the right edge too
			}
			want := v.RightOffset
			if tc.pan {
				want += 0.8 * scrollToCSS(float64(tc.d.X), 2) / c.view.Spacing
			}
			if math.Abs(c.view.RightOffset-want) > 1e-9 {
				t.Errorf("%q with %v: right offset %v, want %v (was %v)", mod, tc.d, c.view.RightOffset, want, v.RightOffset)
			}
		}
	}
}

// A trackpad's pinch on a Mac zooms around the right edge as the wheel does.
func TestPinch(t *testing.T) {
	c := New(shaper, Dark)
	c.Pinch(2) // no data yet: ignored, not queued
	c.SetSeries(&Data{Symbol: "TEST:X", Tf: "1h", Bars: testBars(500)})
	c.Pinch(2) // data but not laid out yet: ignored too
	var r input.Router
	var ops op.Ops
	layoutFrame(c, &r, &ops)
	isHome(t, c, "pinches before the first frame")
	sp, ro := c.view.Spacing, c.view.RightOffset
	c.Pinch(1.25)
	if want := sp * (1 + 100*math.Log(1.25)/100/10); math.Abs(c.view.Spacing-want) > 1e-9 {
		t.Fatalf("pinch: spacing %v, want %v", c.view.Spacing, want)
	}
	if c.view.RightOffset != ro {
		t.Fatalf("pinch: right offset %v, was %v", c.view.RightOffset, ro)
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
}

// A new symbol or interval keeps the bars' spacing and how many bars there are from the last one to the plot's
// right edge, as tradingview.com does. Where the new series has no bars that far back, it is shown as the first.
func TestANewSeriesKeepsTheView(t *testing.T) {
	c := testChart()
	var r input.Router
	var ops op.Ops
	layoutFrame(c, &r, &ops)
	for _, tc := range []struct{ spacing, offset float64 }{{12, 10}, {12, 3}, {12, -50}, {3, 100}} {
		c.view.Spacing, c.view.RightOffset = tc.spacing, tc.offset
		layoutFrame(c, &r, &ops)
		c.SetSeries(&Data{Symbol: "TEST:Y", Tf: "15m", Bars: testBars(300)})
		layoutFrame(c, &r, &ops)
		if v := c.view; v.Spacing != tc.spacing || v.RightOffset != tc.offset || v.N != 300 || !c.AutoScale() {
			t.Errorf("after a spacing of %v and an offset of %v the new series has %+v", tc.spacing, tc.offset, v)
		}
	}
	c.SetSeries(testChart().data)
	c.view.Spacing, c.view.RightOffset = 12, -1000
	layoutFrame(c, &r, &ops)
	if c.view.RightOffset != -1000 {
		t.Fatalf("the view is %+v", c.view)
	}
	c.SetSeries(&Data{Symbol: "TEST:Y", Tf: "15m", Bars: testBars(300)})
	layoutFrame(c, &r, &ops)
	isHome(t, c, "1,000 bars back, and a series of 300")
}

// A reloaded series (live data found bars missing) keeps the view: scrolled back, the bar that was at the
// left edge is there again though 40 bars were added at the end and 20 left out at the start; at the live
// edge, the new last bar is on screen. The type, the log scale and a manual price range stay.
func TestReplaceSeriesKeepsTheView(t *testing.T) {
	all := fixtureBars(t, 5040)
	for _, tc := range []struct {
		typ   Type
		async bool // rebuilt on a goroutine (Chart.Wake)
	}{{Candles, false}, {HeikinAshi, false}, {Renko, false}, {Renko, true}} {
		typ := tc.typ
		for _, back := range []bool{true, false} {
			name := typ.ID() + " at the live edge"
			if back {
				name = typ.ID() + " scrolled back"
			}
			if tc.async {
				name += " on a goroutine"
			}
			t.Run(name, func(t *testing.T) {
				c, frame := typeChart(typ, slices.Clone(all[:5000]))
				woke := make(chan struct{}, 1)
				if tc.async {
					c.Wake = func() { woke <- struct{}{} }
					defer c.Close()
				}
				c.SetMode(scale.Log)
				if back {
					c.Pan(400)
				}
				frame()
				c.SetAutoScale(false)
				manual := *c.manual
				lastShows := func() bool {
					_, hi := c.view.Visible()
					return hi == len(c.disp.bars)-1
				}
				if lastShows() == back {
					t.Fatalf("the last bar shows: %v", lastShows())
				}
				lo, _ := c.view.Visible()
				at, x := c.disp.times[lo], c.view.X(float64(lo))

				c.ReplaceSeries(&Data{Symbol: fixture.Symbol, Tf: fixture.Tf, Bars: slices.Clone(all[20:]), Shift: 19800, Time: scale.TimeFormat{TimeVisible: true}})
				if tc.async {
					frame() // starts the rebuild
					select {
					case <-woke:
					case <-time.After(5 * time.Second):
						t.Fatal("no Wake")
					}
				}
				frame()
				if c.Type() != typ || c.Mode() != scale.Log || c.AutoScale() || c.manual == nil || *c.manual != manual {
					t.Fatalf("type %v, mode %v, auto %v, manual %v (was %v)", c.Type().ID(), c.Mode(), c.AutoScale(), c.manual, manual)
				}
				if len(c.data.Bars) != 5020 {
					t.Fatalf("%d bars", len(c.data.Bars))
				}
				if !back {
					if !lastShows() {
						t.Fatal("the new last bar isn't on screen")
					}
					return
				}
				i := nearest(c.disp.times, at)
				if typ != Renko && c.disp.times[i] != at {
					t.Fatalf("the bar at %d is gone", at)
				}
				if got := c.view.X(float64(i)); math.Abs(got-x) > 1e-6 {
					t.Fatalf("the bar at the left edge moved from x %v to %v", x, got)
				}
				if lastShows() {
					t.Fatal("the view went to the last bar")
				}
			})
		}
	}
}

// A chart that had no bars has no view to keep: ReplaceSeries shows the bars as SetSeries does.
func TestReplaceSeriesOnAnEmptyChart(t *testing.T) {
	c := New(shaper, Dark)
	c.SetSeries(&Data{Symbol: "TEST:X", Tf: "1h"})
	var r input.Router
	var ops op.Ops
	layoutFrame(c, &r, &ops)
	c.ReplaceSeries(&Data{Symbol: "TEST:X", Tf: "1h", Bars: testBars(300)})
	layoutFrame(c, &r, &ops)
	isHome(t, c, "the first bars")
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
			if !c.AutoScale() || c.last.ps != computed(t, c).ps {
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

// computed is the frame the chart computes from its state now, without what Layout kept.
func computed(t *testing.T, c *Chart) frame {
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
	if isHome(t, c, "⌥R"); !c.AutoScale() {
		t.Fatal("auto scale is off")
	}
	if want := testFrame(t, scale.Normal).ps; c.last.ps != want {
		t.Fatalf("scale %+v, want %+v", c.last.ps, want)
	}
	m.key("R", key.ModAlt, key.Release)

	// With nothing to reset, the chart still takes input afterwards.
	m.key("R", key.ModAlt, key.Press)
	if isHome(t, c, "⌥R again"); !c.ready() {
		t.Fatal("the chart isn't ready")
	}

	// Without data there is nothing to do.
	New(shaper, Dark).ResetView()
}

// With Shortcuts off the chart reads none of its keys, and whatever is laid out after it gets them.
func TestShortcutsOff(t *testing.T) {
	if !New(shaper, Dark).Shortcuts {
		t.Fatal("New leaves Shortcuts off")
	}
	c := testChart()
	c.Shortcuts = false
	var r input.Router
	var ops op.Ops
	var got []key.Name
	frame := func() {
		gtx := testContext()
		ops.Reset()
		gtx.Ops, gtx.Source, gtx.Now = &ops, r.Source(), time.Now()
		c.Layout(gtx)
		for {
			ev, ok := gtx.Event(key.Filter{Name: "L", Required: key.ModAlt}, key.Filter{Name: "R", Required: key.ModAlt})
			if !ok {
				break
			}
			if e, ok := ev.(key.Event); ok && e.State == key.Press {
				got = append(got, e.Name)
			}
		}
		r.Frame(&ops)
	}
	frame()
	c.Pan(300)
	frame()
	v := c.view
	for _, n := range []key.Name{"L", "R"} {
		r.Queue(key.Event{Name: n, Modifiers: key.ModAlt, State: key.Press})
		frame()
	}
	if c.Mode() != scale.Normal || c.view != v {
		t.Fatalf("the chart took its keys: mode %d, view %+v, was %+v", c.Mode(), c.view, v)
	}
	if !slices.Equal(got, []key.Name{"L", "R"}) {
		t.Fatalf("the filter after the chart got %q", got)
	}
}

// Shift makes a pan of a vertical scroll, also of one that isn't quite straight, as from a trackpad.
func TestShiftWithTheWheelPans(t *testing.T) {
	for _, d := range []f32.Point{{Y: -120}, {X: 2, Y: -50}, {X: -2, Y: -50}} {
		c := testChart()
		m := newMouse(c)
		v := c.view
		m.r.Queue(pointer.Event{Kind: pointer.Scroll, Source: pointer.Mouse, Modifiers: key.ModShift, Position: win(500, 400), Scroll: d})
		m.frame()
		if want := v.RightOffset + 0.8*scrollToCSS(float64(d.Y), 2)/v.Spacing; c.view.Spacing != v.Spacing || math.Abs(c.view.RightOffset-want) > 1e-9 {
			t.Errorf("shift with %v: %+v, was %+v, want the right offset %v", d, c.view, v, want)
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

// gtx is a context for calling compute directly, matching layoutFrame's.
func (c *Chart) gtx() layout.Context {
	gtx := testContext()
	gtx.Ops = new(op.Ops)
	return gtx
}

// A range of times is fitted into the plot with the default space after the last bar.
func TestShowTimeRange(t *testing.T) {
	bars := testBars(2000)
	first, last := bars[0].Time, bars[1999].Time
	shown := func(c *Chart) (lo, hi int, right float64) {
		t.Helper()
		var r input.Router
		var ops op.Ops
		layoutFrame(c, &r, &ops)
		lo, hi = c.view.Visible()
		_, right = c.view.Logical()
		return lo, hi, right
	}

	// The last 100 hours, on a chart that has been laid out.
	c := testChart()
	shown(c)
	c.ShowTimeRange(last-99*3600, last)
	lo, hi, right := shown(c)
	if lo != 1900 || hi != 1999 {
		t.Errorf("the last 100 hours show bars %d..%d, want 1900..1999", lo, hi)
	}
	if want := float64(1999 + scale.DefaultRightOffset); right != want {
		t.Errorf("the plot's right edge is at bar %v, want %v: the default space after the last bar", right, want)
	}
	if n := c.VisibleBars(); n != 100 {
		t.Errorf("%d bars in view, want 100", n)
	}
	// A time between two bars starts at the next bar, and ends at the one before.
	c.ShowTimeRange(bars[500].Time+1, bars[700].Time-1)
	if lo, _, right := shown(c); lo != 501 || right != float64(699+scale.DefaultRightOffset) {
		t.Errorf("a range between bars shows from bar %d to the edge at %v, want from 501 to %v", lo, right, float64(699+scale.DefaultRightOffset))
	}

	// A from before the first bar starts at the first bar.
	c = testChart()
	shown(c)
	c.ShowTimeRange(first-1000*3600, bars[299].Time)
	if lo, _, right := shown(c); lo != 0 || right != float64(299+scale.DefaultRightOffset) {
		t.Errorf("a range that starts before the data shows from bar %d to the edge at %v, want from 0 to %v", lo, right, float64(299+scale.DefaultRightOffset))
	}

	// Called before the first layout, it is shown instead of the default view.
	c = testChart()
	c.ShowTimeRange(last-49*3600, last)
	if lo, hi, _ := shown(c); lo != 1950 || hi != 1999 {
		t.Errorf("a range set before the first frame shows bars %d..%d, want 1950..1999", lo, hi)
	}
	// It is applied once: the user's pan after it stays.
	c.Pan(60)
	if lo, _, _ := shown(c); lo == 1950 {
		t.Error("the range came back after a pan")
	}

	// Bar times are the data's, also when the chart shows them shifted to another time zone.
	c = New(shaper, Dark)
	c.SetSeries(&Data{Symbol: "TEST:X", Tf: "1h", Bars: testBars(2000), Shift: 19800, Time: scale.TimeFormat{TimeVisible: true}})
	c.ShowTimeRange(last-99*3600, last)
	if lo, hi, _ := shown(c); lo != 1900 || hi != 1999 {
		t.Errorf("with shifted times the range shows bars %d..%d, want 1900..1999", lo, hi)
	}

	// A range with no bar in it leaves the view as it is.
	c = testChart()
	shown(c)
	c.ShowTimeRange(last+3600, last+7200)
	shown(c)
	isHome(t, c, "a range after the data")
	// New data forgets a range that was waiting for a layout.
	c = testChart()
	c.ShowTimeRange(last-49*3600, last)
	c.SetSeries(&Data{Symbol: "TEST:Y", Tf: "1h", Bars: testBars(2000), Time: scale.TimeFormat{TimeVisible: true}})
	shown(c)
	isHome(t, c, "new data")
}

// With PickBar a click on the plot reports the bar under it. A drag pans as always and picks nothing, as
// in the browser version, and Esc ends the wait.
func TestPickBar(t *testing.T) {
	c := testChart()
	m := newMouse(c)
	if _, ok := c.PickedBar(); ok {
		t.Fatal("a bar was picked before PickBar")
	}
	c.PickBar(true)
	ro := c.view.RightOffset
	m.press(800, 400)
	m.drag(1000, 410)
	if want := ro - 100/c.view.Spacing; math.Abs(c.view.RightOffset-want) > 1e-6 {
		t.Fatalf("a drag while picking: right offset %v, want %v", c.view.RightOffset, want)
	}
	m.release(1000, 410)
	if _, ok := c.PickedBar(); ok || !c.PickingBar() || c.dragging {
		t.Fatalf("a drag picked a bar, or ended the wait (picking %v, dragging %v)", c.PickingBar(), c.dragging)
	}
	v := c.view
	// A click on an axis isn't on the plot.
	m.click(axisX, 400)
	if _, ok := c.PickedBar(); ok || !c.PickingBar() {
		t.Fatal("a click on the price axis picked a bar")
	}
	m.now += time.Second
	m.click(800, 400)
	want := c.disp.bars[c.view.IndexAt(800/2)].Time
	got, ok := c.PickedBar()
	if !ok || got != want {
		t.Fatalf("picked %d, %v; want bar time %d", got, ok, want)
	}
	if _, again := c.PickedBar(); again || c.PickingBar() {
		t.Fatal("the pick is reported twice, or the chart still waits")
	}
	if c.view != v || c.dragging {
		t.Fatalf("the pick moved the view: %+v, was %+v", c.view, v)
	}

	// Esc ends the wait, and is the chart's only while it waits.
	c.PickBar(true)
	m.frame() // the router knows who reads a key from the frame before it
	m.key(key.NameEscape, 0, key.Press)
	if c.PickingBar() {
		t.Fatal("Esc didn't end the wait")
	}
	m.click(800, 400)
	if _, ok := c.PickedBar(); ok {
		t.Fatal("a click after Esc picked a bar")
	}
}
