package chart

import (
	"image"
	"math"
	"testing"
	"time"

	"gioui.org/f32"
	"gioui.org/font/gofont"
	"gioui.org/io/input"
	"gioui.org/io/pointer"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/text"
	"gioui.org/unit"

	"tradecraft/internal/series"
)

// frame lays the chart out once through a Gio input router, the way a window frame does.
func frame(c *Chart, r *input.Router, ops *op.Ops) {
	ops.Reset()
	gtx := layout.Context{
		Ops:         ops,
		Constraints: layout.Exact(image.Pt(1600, 1000)),
		Metric:      unit.Metric{PxPerDp: 2, PxPerSp: 2},
		Now:         time.Now(),
		Source:      r.Source(),
	}
	c.Layout(gtx)
	r.Frame(ops)
}

func testChart() *Chart {
	sh := text.NewShaper(text.NoSystemFonts(), text.WithCollection(gofont.Collection()))
	c := New(sh, Dark)
	bars := make([]series.Candle, 2000)
	for i := range bars {
		p := 100 + 10*math.Sin(float64(i)/50)
		bars[i] = series.Candle{Time: int64(1700000000 + i*3600), Open: p, High: p + 1, Low: p - 1, Close: p + 0.5, Volume: 10}
	}
	c.SetData(&Data{Symbol: "TEST:X", Tf: "1h", Provider: "test", Bars: bars, Intraday: true})
	return c
}

func TestDragPansAndWheelZoomsAtCursor(t *testing.T) {
	c := testChart()
	var r input.Router
	var ops op.Ops
	frame(c, &r, &ops)
	right0 := c.view.Right

	// Drag 200 px to the right: older bars come into view.
	r.Queue(
		pointer.Event{Kind: pointer.Press, Source: pointer.Mouse, Buttons: pointer.ButtonPrimary, Position: f32.Pt(800, 400)},
		pointer.Event{Kind: pointer.Move, Source: pointer.Mouse, Buttons: pointer.ButtonPrimary, Position: f32.Pt(1000, 400)},
		pointer.Event{Kind: pointer.Release, Source: pointer.Mouse, Position: f32.Pt(1000, 400)},
	)
	frame(c, &r, &ops)
	if want := right0 - 200/c.view.Spacing; math.Abs(c.view.Right-want) > 1e-6 {
		t.Fatalf("after drag right = %v, want %v", c.view.Right, want)
	}

	// Wheel at x=500: the bar under the cursor stays put while the spacing changes.
	at := c.view.Index(500)
	sp := c.view.Spacing
	r.Queue(pointer.Event{Kind: pointer.Scroll, Source: pointer.Mouse, Position: f32.Pt(500, 400), Scroll: f32.Pt(0, -100)})
	frame(c, &r, &ops)
	if c.view.Spacing <= sp {
		t.Fatalf("scrolling up should zoom in: spacing %v -> %v", sp, c.view.Spacing)
	}
	if math.Abs(c.view.Index(500)-at) > 1e-6 {
		t.Fatalf("zoom moved the bar under the cursor: %v -> %v", at, c.view.Index(500))
	}

	// A pinch (delivered outside Gio) zooms the same way.
	at = c.view.Index(300)
	sp = c.view.Spacing
	c.Zoom(0.5, 300)
	frame(c, &r, &ops)
	if math.Abs(c.view.Spacing-sp*0.5) > 1e-9 || math.Abs(c.view.Index(300)-at) > 1e-6 {
		t.Fatalf("pinch: spacing %v (want %v), anchor %v -> %v", c.view.Spacing, sp*0.5, at, c.view.Index(300))
	}

	// Hover shows the crosshair on the hovered bar.
	r.Queue(pointer.Event{Kind: pointer.Move, Source: pointer.Mouse, Position: f32.Pt(700, 300)})
	frame(c, &r, &ops)
	if !c.hovering || c.hover != f32.Pt(700, 300) {
		t.Fatalf("hover not tracked: %v %v", c.hovering, c.hover)
	}
	if c.VisibleBars() == 0 || c.VisibleBars() == len(c.data.Bars) {
		t.Fatalf("expected a window of bars to be drawn, got %d", c.VisibleBars())
	}
}
