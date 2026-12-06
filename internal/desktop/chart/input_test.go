package chart

import (
	"image"
	"math"
	"testing"
	"time"

	"gioui.org/f32"
	"gioui.org/io/input"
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

// gtx is a context for calling compute directly, matching layoutFrame's.
func (c *Chart) gtx() layout.Context {
	gtx := testContext()
	gtx.Ops = new(op.Ops)
	return gtx
}
