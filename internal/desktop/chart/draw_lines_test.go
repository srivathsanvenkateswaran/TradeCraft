package chart

import (
	"image"
	"testing"

	"gioui.org/f32"
	"gioui.org/io/input"
	"gioui.org/io/pointer"
	"gioui.org/op"

	"tradecraft/internal/desktop/drawings"
	"tradecraft/internal/state"
)

// The line tools of the Lines section on the chart (PR 4), with their real behaviours.

// level is a saved one-point drawing of the tool typ at bar time t and price p.
func level(t *testing.T, id, typ string, tm, p float64) drawings.Drawing {
	t.Helper()
	d, ok := drawings.Decode(state.Drawing{ID: new(id), Type: new(typ), Color: new(blue()),
		Points: []state.Point{{Time: new(tm), Price: new(p)}}})
	if !ok {
		t.Fatalf("the %s doesn't decode", typ)
	}
	return d
}

// A selected Horizontal line that another window moves far above the view shows no line, no handle and no
// label on the axis, and stays selected.
func TestALevelOutsideThePaneShowsNothing(t *testing.T) {
	m := drawMouse(t)
	c := m.c
	f := &c.last
	c.SetDrawings([]drawings.Drawing{level(t, "h", "hline", barTime(c, 1950), 101)}, 1)
	m.frame()
	c.Select("h")
	m.frame()
	if len(shapesOf(c, shapeLine)) != 1 || len(handles(c)) != 1 || len(marksOf(c, markPriceLabel)) != 1 {
		t.Fatalf("in view: %d lines, %d handles, %d price labels",
			len(shapesOf(c, shapeLine)), len(handles(c)), len(marksOf(c, markPriceLabel)))
	}
	c.SetDrawings([]drawings.Drawing{level(t, "h", "hline", barTime(c, 1950), f.ps.Price(-5000))}, 2)
	m.frame()
	if len(c.draw.shapes) != 0 || len(c.draw.axisMarks) != 0 {
		t.Errorf("far above: the layer drew %+v and the axes %+v", c.draw.shapes, c.draw.axisMarks)
	}
	if id, _ := c.Selected(); id != "h" {
		t.Errorf("the selection is %q", id)
	}
	if n, _ := c.DrawingHandles("h"); n != 0 {
		t.Errorf("%d handles", n)
	}
}

// So does a selected Vertical line whose bar has scrolled out of the view, also in an indicator pane.
func TestAVerticalLineOnABarOutOfViewShowsNothing(t *testing.T) {
	m := panesMouse(t, func(c *Chart) []drawings.Drawing {
		return []drawings.Drawing{level(t, "v", "vline", barTime(c, 1950), 100)}
	})
	c := m.c
	c.Select("v")
	m.frame()
	if len(shapesOf(c, shapeLine)) != 3 || len(handles(c)) != 1 || len(marksOf(c, markTimeLabel)) != 1 {
		t.Fatalf("in view: %d lines, %d handles, %d time labels",
			len(shapesOf(c, shapeLine)), len(handles(c)), len(marksOf(c, markTimeLabel)))
	}
	c.SetDrawings([]drawings.Drawing{level(t, "v", "vline", barTime(c, 100), 100)}, 2)
	m.frame()
	if len(c.draw.shapes) != 0 || len(c.draw.axisMarks) != 0 {
		t.Errorf("out of view: the layer drew %+v and the axes %+v", c.draw.shapes, c.draw.axisMarks)
	}
	if id, _ := c.Selected(); id != "v" {
		t.Errorf("the selection is %q", id)
	}
	if n, _ := c.DrawingHandles("v"); n != 0 {
		t.Errorf("%d handles", n)
	}
}

// panesMouse is a mouse on a chart with an RSI pane and a MACD pane under the price pane, and the drawings ds.
func panesMouse(t *testing.T, ds func(c *Chart) []drawings.Drawing) *mouse {
	t.Helper()
	m := drawMouse(t)
	c := m.c
	c.SetStudies([]Study{
		{ID: "rsi", Name: "RSI", Pane: 1, Series: []Series{{Kind: LineSeries, Color: Dark.Up, Values: rising(2000, 40)}}},
		{ID: "macd", Name: "MACD", Pane: 2, Series: []Series{{Kind: LineSeries, Color: Dark.Down, Values: rising(2000, 1)}}},
	})
	m.frame()
	c.SetDrawings(ds(c), 1)
	m.frame()
	if len(c.last.panes) != 2 {
		t.Fatalf("%d indicator panes", len(c.last.panes))
	}
	return m
}

// within is whether s is inside r, in device px at the chart's origin.
func within(s shapeRec, r image.Rectangle) bool {
	return s.min.X >= float32(r.Min.X) && s.min.Y >= float32(r.Min.Y) && s.max.X <= float32(r.Max.X) && s.max.Y <= float32(r.Max.Y)
}

// A Vertical line, solid or dashed, is drawn down the price pane and down each indicator pane at the same x,
// and not on the separators between them. A Trendline isn't drawn in them.
func TestAVerticalLineRunsThroughThePanes(t *testing.T) {
	for _, dash := range []string{"solid", "dashed"} {
		m := panesMouse(t, func(c *Chart) []drawings.Drawing {
			v := level(t, "v", "vline", barTime(c, 1950), 100)
			v.Edit(func(raw *state.Drawing) { raw.Style = &state.Style{Dash: new(dash)} })
			return []drawings.Drawing{v, trend(t, "a", barTime(c, 1940), 100, barTime(c, 1980), 104, blue())}
		})
		c := m.c
		f := &c.last
		kind := shapeLine
		if dash == "dashed" {
			kind = shapeDashes
		}
		x := float32(f.view.X(1950) * f.ratio)
		rects := []image.Rectangle{f.plot, f.panes[0].rect, f.panes[1].rect}
		in := make([]int, len(rects))
		for _, s := range shapesOf(c, kind) {
			if s.col != markBlue || !(s.min.X <= x && x <= s.max.X) {
				continue // the Trendline
			}
			placed := false
			for k, r := range rects {
				if within(s, r) {
					in[k]++
					placed = true
				}
			}
			if !placed {
				t.Errorf("%s: a shape of the line at %v to %v is outside the panes", dash, s.min, s.max)
			}
			for _, sep := range f.separators(nil) {
				if s.min.Y < float32(sep.y1) && s.max.Y > float32(sep.y0) {
					t.Errorf("%s: a shape of the line at %v to %v is on the separator %v", dash, s.min, s.max, sep)
				}
			}
		}
		for k, n := range in {
			if n == 0 {
				t.Errorf("%s: nothing of the line in pane %d", dash, k)
			}
		}
		// The line is drawn down the whole of each indicator pane.
		for k, r := range rects[1:] {
			lo, hi := float32(r.Max.Y), float32(r.Min.Y)
			for _, s := range shapesOf(c, kind) {
				if s.col == markBlue && within(s, r) && s.min.X <= x && x <= s.max.X {
					lo, hi = min(lo, s.min.Y), max(hi, s.max.Y)
				}
			}
			if lo > float32(r.Min.Y)+1 || hi < float32(r.Max.Y)-6*float32(f.ratio) {
				t.Errorf("%s: in indicator pane %d the line is from %v to %v of %v", dash, k, lo, hi, r)
			}
		}
	}
}

// A Vertical line is hit in the price pane only: a click on it in an indicator pane doesn't select it.
func TestAVerticalLineIsHitInThePricePaneOnly(t *testing.T) {
	m := panesMouse(t, func(c *Chart) []drawings.Drawing {
		return []drawings.Drawing{level(t, "v", "vline", barTime(c, 1950), 100)}
	})
	c := m.c
	f := &c.last
	x := float32(f.view.X(1950) * f.ratio)
	for _, r := range []image.Rectangle{f.panes[0].rect, f.panes[1].rect} {
		m.click(x, float32(r.Min.Y+r.Max.Y)/2)
		if id, ok := c.Selected(); ok {
			t.Errorf("a click in the indicator pane %v selected %q", r, id)
		}
	}
	m.click(x, float32(f.plot.Max.Y)/2)
	if id, _ := c.Selected(); id != "v" {
		t.Errorf("a click in the price pane selected %q", id)
	}
}

// Pointer is the pointer's place over the price pane's plot, and nothing over an indicator's pane, the axes,
// or after it left the chart.
func TestThePointerIsOnThePricePaneOnly(t *testing.T) {
	m := panesMouse(t, func(*Chart) []drawings.Drawing { return nil })
	c := m.c
	f := &c.last
	if _, ok := c.Pointer(); ok {
		t.Error("a pointer before it came")
	}
	in := f32.Pt(float32(f.plot.Dx())/2, float32(f.plot.Dy())/2)
	m.hover(in.X, in.Y)
	if at, ok := c.Pointer(); !ok || at != in {
		t.Errorf("over the plot: %v, %v", at, ok)
	}
	for _, p := range []f32.Point{
		{X: in.X, Y: float32(f.panes[0].rect.Min.Y+f.panes[0].rect.Max.Y) / 2}, // the RSI's pane
		{X: float32(f.plot.Max.X) + 10, Y: in.Y},                               // the price axis
		{X: in.X, Y: float32(f.panes[1].rect.Max.Y) + 5},                       // the time axis
	} {
		m.hover(p.X, p.Y)
		if at, ok := c.Pointer(); ok {
			t.Errorf("at %v: %v", p, at)
		}
	}
	m.hover(in.X, in.Y)
	m.r.Queue(pointer.Event{Kind: pointer.Leave, Source: pointer.Mouse, Position: win(-5, -5)})
	m.frame()
	if at, ok := c.Pointer(); ok {
		t.Errorf("after it left: %v", at)
	}
}

// While a drawing is dragged the pointer is no place for an instant key, and PlaceAt refuses: the drag's
// copy stays the dragged drawing, and its release reports it under its own id.
func TestNoPlacingDuringADrag(t *testing.T) {
	m := selectMouse(t)
	c := m.c
	x, y := m.onLine(0.5)
	m.hover(x, y)
	m.press(x, y)
	m.drag(x+40, y+30)
	if _, ok := c.Pointer(); ok {
		t.Error("Pointer is ok during a drag")
	}
	if c.PlaceAt("hline", f32.Pt(x+40, y+30)) {
		t.Error("PlaceAt placed during a drag")
	}
	m.release(x+40, y+30)
	evs := c.DrawingEvents()
	last := evs[len(evs)-1]
	if last.Act != DrawChanged || last.ID != "a" || *last.Drawing.Type != "trend" {
		t.Errorf("the events are %+v", acts(evs))
	}
	if _, ok := c.Pointer(); !ok {
		t.Error("Pointer isn't ok after the release")
	}
}

// The labels that stay on the axes are shaped when the layer is built, and replayed in a frame in which only
// the pointer moved; a change of the selection shapes them again. They are still drawn in each frame.
func TestPointerFramesReplayTheStayingLabels(t *testing.T) {
	c := testChart()
	frameOf(c)
	ds := []drawings.Drawing{
		level(t, "h", "hline", barTime(c, 1950), 101),
		level(t, "x", "crossline", barTime(c, 1960), 103),
	}
	c.SetDrawings(ds, 1)
	var r input.Router
	var ops op.Ops
	layoutFrame(c, &r, &ops)
	shaped := c.MarkLabelBuilds()
	for i := range 10 {
		c.SetHover(f32.Pt(float32(100+20*i), 300))
		layoutFrame(c, &r, &ops)
		if p, tm := len(marksOf(c, markPriceLabel)), len(marksOf(c, markTimeLabel)); p != 2 || tm != 1 {
			t.Fatalf("frame %d: %d price labels and %d time labels", i, p, tm)
		}
	}
	if n := c.MarkLabelBuilds() - shaped; n != 0 {
		t.Errorf("the labels were shaped %d times in ten pointer frames", n)
	}
	c.Select("h")
	layoutFrame(c, &r, &ops)
	if c.MarkLabelBuilds() == shaped {
		t.Error("a new selection didn't shape the labels again")
	}
}
