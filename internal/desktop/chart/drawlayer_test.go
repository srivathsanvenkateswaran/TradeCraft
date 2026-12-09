package chart

import (
	"image"
	"runtime"
	"strconv"
	"testing"
	"time"

	"gioui.org/f32"
	"gioui.org/io/input"
	"gioui.org/op"

	"tradecraft/internal/desktop/drawings"
	"tradecraft/internal/desktop/theme"
	"tradecraft/internal/series"
	"tradecraft/internal/state"
)

// lineTool gives Trendline, for the rest of the test, a behaviour that draws the line between its two points
// in its style, and counts how often it was built.
func lineTool(t *testing.T) *int {
	t.Helper()
	builds := new(int)
	t.Cleanup(drawings.Override("trend", drawings.Behaviour{
		Build: func(d *drawings.Drawing, sp drawings.Space, _ drawings.Look, out *drawings.Scene) {
			*builds++
			a, b := d.Points[0], d.Points[1]
			st := d.Style()
			out.Lines = append(out.Lines, drawings.Line{
				A: drawings.Pt{X: sp.X(a.Time), Y: sp.Y(a.Price)}, B: drawings.Pt{X: sp.X(b.Time), Y: sp.Y(b.Price)},
				Color: st.Line, Width: st.Width, Dash: st.Dash, Body: true,
			})
		},
	}))
	return builds
}

// sceneTool gives Trendline, for the rest of the test, a behaviour that adds what add adds, wherever the
// drawing's points are.
func sceneTool(t *testing.T, add func(out *drawings.Scene)) {
	t.Helper()
	t.Cleanup(drawings.Override("trend", drawings.Behaviour{
		Build: func(_ *drawings.Drawing, _ drawings.Space, _ drawings.Look, out *drawings.Scene) { add(out) },
	}))
}

// trend is a saved Trendline from bar time t0 at price p0 to t1 at p1, in colour col.
func trend(t *testing.T, id string, t0, p0, t1, p1 float64, col string) drawings.Drawing {
	t.Helper()
	d, ok := drawings.Decode(state.Drawing{
		ID: new(id), Type: new("trend"), Color: new(col),
		Points: []state.Point{{Time: new(t0), Price: new(p0)}, {Time: new(t1), Price: new(p1)}},
	})
	if !ok {
		t.Fatalf("%s doesn't decode", id)
	}
	return d
}

// barTime is the time of the chart's bar i, as a drawing saves it.
func barTime(c *Chart, i int) float64 { return float64(c.data.Bars[i].Time) }

// frameOf lays c out once and is its frame.
func frameOf(c *Chart) *frame {
	var r input.Router
	var ops op.Ops
	layoutFrame(c, &r, &ops)
	return &c.last
}

// shapesOf is the shapes of kind k that the layer's last build drew.
func shapesOf(c *Chart, k shapeKind) []shapeRec {
	var out []shapeRec
	for _, s := range c.draw.shapes {
		if s.kind == k {
			out = append(out, s)
		}
	}
	return out
}

func blue() string { return "#2962ff" }

// A saved drawing is drawn: its tool builds its scene once, and the layer has its line.
func TestSetDrawingsDraws(t *testing.T) {
	builds := lineTool(t)
	c := testChart()
	frameOf(c)
	d := trend(t, "a", barTime(c, 1900), 100, barTime(c, 1990), 105, "#ff0000")
	c.SetDrawings([]drawings.Drawing{d}, 1)
	f := frameOf(c)
	if c.DrawingBuilds() != 1 || *builds != 1 {
		t.Fatalf("%d builds of the layer, %d of the drawing", c.DrawingBuilds(), *builds)
	}
	lines := shapesOf(c, shapeLine)
	if len(lines) != 1 {
		t.Fatalf("%d lines", len(lines))
	}
	l := lines[0]
	if l.col != (theme.Hex("#ff0000")) {
		t.Errorf("the line is %v", l.col)
	}
	x0, x1 := float32(f.view.X(1900)*f.ratio), float32(f.view.X(1990)*f.ratio)
	if l.min.X > x0 || l.max.X < x1 || l.max.X > x1+4 || l.min.X < x0-4 {
		t.Errorf("the line's bounds %v to %v don't hold x %v to %v", l.min, l.max, x0, x1)
	}
}

// A frame in which only the pointer moved over empty chart replays the layer.
func TestPointerFramesReplayTheLayer(t *testing.T) {
	lineTool(t)
	c := testChart()
	frameOf(c)
	c.SetDrawings(manyTrends(t, c, 200), 1)
	var r input.Router
	var ops op.Ops
	layoutFrame(c, &r, &ops)
	for i := range 10 {
		c.SetHover(f32.Pt(float32(100+20*i), 900))
		layoutFrame(c, &r, &ops)
	}
	if n := c.DrawingBuilds(); n != 1 {
		t.Errorf("%d builds of the layer in eleven frames", n)
	}
}

// manyTrends is n Trendlines over the bars in view.
func manyTrends(t *testing.T, c *Chart, n int) []drawings.Drawing {
	ds := make([]drawings.Drawing, n)
	for i := range ds {
		k := 1990 - i%150
		ds[i] = trend(t, "d"+string(rune('a'+i%26))+string(rune('a'+i/26)), barTime(c, k-40), 95+float64(i%20), barTime(c, k), 100+float64(i%17), blue())
	}
	return ds
}

// Each step of a pan builds the layer once.
func TestPanningRebuildsTheLayer(t *testing.T) {
	lineTool(t)
	c := testChart()
	frameOf(c)
	c.SetDrawings(manyTrends(t, c, 20), 1)
	var r input.Router
	var ops op.Ops
	layoutFrame(c, &r, &ops)
	for i := range 5 {
		c.Pan(30)
		layoutFrame(c, &r, &ops)
		if n := c.DrawingBuilds(); n != i+2 {
			t.Fatalf("after %d pan steps, %d builds", i+1, n)
		}
	}
}

// A live bar's new price builds the layer once more.
func TestALiveBarRebuildsTheLayerOnce(t *testing.T) {
	lineTool(t)
	c := testChart()
	frameOf(c)
	c.SetDrawings(manyTrends(t, c, 200), 1)
	frameOf(c)
	b := c.data.Bars[len(c.data.Bars)-1]
	b.Close += 0.25
	c.UpdateLastBar(b, nil)
	frameOf(c)
	frameOf(c)
	if n := c.DrawingBuilds(); n != 2 {
		t.Errorf("%d builds, want 2", n)
	}
}

// An override is drawn in place of the saved drawing with its id, and the saved one again after
// ClearOverride.
func TestOverrideReplacesTheSavedDrawing(t *testing.T) {
	lineTool(t)
	c := testChart()
	frameOf(c)
	c.SetDrawings([]drawings.Drawing{trend(t, "a", barTime(c, 1900), 100, barTime(c, 1990), 105, "#ff0000")}, 1)
	frameOf(c)
	c.Override(trend(t, "a", barTime(c, 1900), 100, barTime(c, 1990), 105, "#00ff00"))
	frameOf(c)
	if l := shapesOf(c, shapeLine); len(l) != 1 || l[0].col != theme.Hex("#00ff00") {
		t.Fatalf("with the override, the lines are %+v", l)
	}
	c.ClearOverride()
	frameOf(c)
	if l := shapesOf(c, shapeLine); len(l) != 1 || l[0].col != theme.Hex("#ff0000") {
		t.Fatalf("after ClearOverride, the lines are %+v", l)
	}
	if n := c.DrawingBuilds(); n != 3 {
		t.Errorf("%d builds, want 3", n)
	}
}

// An override whose id no saved drawing has is drawn after them.
func TestAnOverrideWithoutASavedDrawingIsDrawn(t *testing.T) {
	lineTool(t)
	c := testChart()
	frameOf(c)
	c.SetDrawings([]drawings.Drawing{trend(t, "a", barTime(c, 1900), 100, barTime(c, 1990), 105, "#ff0000")}, 1)
	c.Override(trend(t, "new", barTime(c, 1900), 102, barTime(c, 1990), 98, "#00ff00"))
	frameOf(c)
	l := shapesOf(c, shapeLine)
	if len(l) != 2 || l[0].col != theme.Hex("#ff0000") || l[1].col != theme.Hex("#00ff00") {
		t.Fatalf("the lines are %+v", l)
	}

	// On a chart without saved drawings too.
	c = testChart()
	frameOf(c)
	c.Override(trend(t, "new", barTime(c, 1900), 102, barTime(c, 1990), 98, "#00ff00"))
	frameOf(c)
	if l := shapesOf(c, shapeLine); len(l) != 1 {
		t.Fatalf("the lines are %+v", l)
	}
}

// A hidden drawing isn't built.
func TestHiddenDrawingsArentBuilt(t *testing.T) {
	builds := lineTool(t)
	c := testChart()
	frameOf(c)
	d := trend(t, "a", barTime(c, 1900), 100, barTime(c, 1990), 105, "#ff0000")
	d.Raw.Hidden = new(true)
	c.SetDrawings([]drawings.Drawing{d}, 1)
	frameOf(c)
	if *builds != 0 || len(c.draw.shapes) != 0 {
		t.Errorf("%d builds, %d shapes", *builds, len(c.draw.shapes))
	}
}

// A drawing far left of the view adds nothing to the layer.
func TestOffScreenDrawingsArentBuilt(t *testing.T) {
	lineTool(t)
	c := testChart()
	frameOf(c)
	shown := trend(t, "a", barTime(c, 1900), 100, barTime(c, 1990), 105, "#ff0000")
	far := barTime(c, 0) - 5000*3600
	off := trend(t, "b", far, 100, far+40*3600, 105, "#00ff00")

	c.SetDrawings([]drawings.Drawing{shown}, 1)
	frameOf(c)
	alone := len(opsData(&c.draw.ops))
	c.SetDrawings([]drawings.Drawing{shown, off}, 2)
	frameOf(c)
	if n := len(opsData(&c.draw.ops)); n != alone {
		t.Errorf("the layer's ops are %d bytes with a drawing off screen, %d without", n, alone)
	}
	if l := shapesOf(c, shapeLine); len(l) != 1 {
		t.Errorf("%d lines", len(l))
	}
}

// A chart without drawings adds nothing to a frame, and builds no layer.
func TestNoDrawingsNoOps(t *testing.T) {
	lineTool(t)
	size := func(c *Chart) int {
		var r input.Router
		var ops op.Ops
		layoutFrame(c, &r, &ops)
		layoutFrame(c, &r, &ops)
		return len(opsData(&ops))
	}
	plain := testChart()
	want := size(plain)

	empty := testChart()
	empty.SetDrawings(nil, 1)
	if n := size(empty); n != want {
		t.Errorf("with no drawings set the frame is %d bytes, without SetDrawings %d", n, want)
	}

	cleared := testChart()
	frameOf(cleared)
	cleared.SetDrawings([]drawings.Drawing{trend(t, "a", barTime(cleared, 1900), 100, barTime(cleared, 1990), 105, blue())}, 1)
	frameOf(cleared)
	cleared.SetDrawings(nil, 2)
	if n := size(cleared); n != want {
		t.Errorf("with the drawings taken away the frame is %d bytes, without any %d", n, want)
	}
	if plain.DrawingBuilds() != 0 || empty.DrawingBuilds() != 0 {
		t.Error("a layer was built without drawings")
	}
}

// The latest point of the drawings is where the space's bars to come reach.
func TestTheBarsToComeReachTheDrawings(t *testing.T) {
	lineTool(t)
	c := testChart()
	frameOf(c)
	last := c.data.Bars[len(c.data.Bars)-1].Time
	far := float64(last + 3000*3600)
	c.SetDrawings([]drawings.Drawing{trend(t, "a", barTime(c, 1990), 100, far, 105, blue())}, 1)
	frameOf(c)
	sp, _ := c.space(&c.last)
	if f := sp.Axis().Future; len(f) == 0 || float64(f[len(f)-1]) < far {
		t.Fatalf("the bars to come don't reach the drawing's point")
	}
	c.Override(trend(t, "a", barTime(c, 1990), 100, far+1000*3600, 105, blue()))
	frameOf(c)
	sp, _ = c.space(&c.last)
	if f := sp.Axis().Future; float64(f[len(f)-1]) < far+1000*3600 {
		t.Fatalf("the bars to come don't reach the override's point")
	}
}

// The layer is clipped to the price pane, and a frame in which it is replayed adds it within that clip.
func TestTheLayerIsInThePricePane(t *testing.T) {
	lineTool(t)
	c := testChart()
	c.SetStudies([]Study{macdStudy(2000, 1)})
	f := frameOf(c)
	if len(f.panes) == 0 {
		t.Fatal("no indicator pane")
	}
	c.SetDrawings([]drawings.Drawing{trend(t, "a", barTime(c, 1900), -1e6, barTime(c, 1990), 1e6, blue())}, 1)
	f = frameOf(c)
	for _, s := range c.draw.shapes {
		if !inPlot(s, f.plot) {
			t.Errorf("a shape from %v to %v is outside the price pane %v", s.min, s.max, f.plot)
		}
	}
}

// inPlot is whether s's bounds are inside r.
func inPlot(s shapeRec, r image.Rectangle) bool {
	return s.min.X >= float32(r.Min.X) && s.min.Y >= float32(r.Min.Y) && s.max.X <= float32(r.Max.X) && s.max.Y <= float32(r.Max.Y)
}

// Building the layer again reuses its scenes and buffers: with 200 drawings a pan step costs next to no more
// garbage than without them.
func TestTheLayerReusesItsBuffers(t *testing.T) {
	lineTool(t)
	perFrame := func(ds int) uint64 {
		c := testChart()
		frameOf(c)
		if ds > 0 {
			c.SetDrawings(manyTrends(t, c, ds), 1)
		}
		var r input.Router
		var ops op.Ops
		step := func() {
			for i := range 40 {
				c.Pan(float64(1 - 2*(i%2)))
				layoutFrame(c, &r, &ops)
			}
		}
		step()
		var before, after runtime.MemStats
		runtime.ReadMemStats(&before)
		step()
		runtime.ReadMemStats(&after)
		if ds > 0 && (c.DrawingBuilds() < 80 || len(c.draw.shapes) == 0) {
			t.Fatalf("%d builds, %d shapes", c.DrawingBuilds(), len(c.draw.shapes))
		}
		return (after.TotalAlloc - before.TotalAlloc) / 40
	}
	without, with := perFrame(0), perFrame(200)
	t.Logf("%d bytes a frame without drawings, %d with 200", without, with)
	if with > without+2048 {
		t.Errorf("200 drawings add %d bytes a frame", with-without)
	}
}

// BenchmarkLayoutPanningWithDrawings is BenchmarkLayoutPanning's candles with 200 Trendlines over the bars
// in view, each frame building the layer again: how much the layer adds to a frame of a pan.
func BenchmarkLayoutPanningWithDrawings(b *testing.B) {
	for _, way := range rectWays {
		b.Run(way.name, func(b *testing.B) {
			p := newPanner(b, Candles, way.batchPaths, noStudies)
			p.c.SetDrawings(trendsInView(b, p.c.data.Bars, 200), 1)
			p.run(b, warmupFrames)
			before := p.c.DrawingBuilds()
			b.ReportAllocs()
			b.ResetTimer()
			times := p.run(b, b.N)
			b.StopTimer()
			if built := p.c.DrawingBuilds() - before; built != b.N {
				b.Fatalf("%d of %d frames built the layer", built, b.N)
			}
			for _, at := range []struct {
				unit string
				p    int
			}{{"p50-µs", 50}, {"p99-µs", 99}} {
				b.ReportMetric(float64(percentile(times, at.p))/float64(time.Microsecond), at.unit)
			}
		})
	}
}

// A flat dashed drawing is drawn as rectangles, not as one of the chart's dash images: a line the pane's edge
// cuts has another length at each step of a pan, and an image of each would fill the cache the price line and
// the crosshair keep theirs in.
func TestFlatDashesMakeNoImages(t *testing.T) {
	lineTool(t)
	c := testChart()
	frameOf(c)
	d := trend(t, "a", barTime(c, 1000), 100, barTime(c, 1990), 100, "#ff0000")
	d.Raw.Style = &state.Style{Dash: new("dotted")}
	d, _ = drawings.Decode(d.Raw)
	c.SetDrawings([]drawings.Drawing{d}, 1)
	for range 5 {
		c.Pan(7)
		frameOf(c)
	}
	if len(shapesOf(c, shapeDashes)) != 1 {
		t.Fatal("no dashes drawn")
	}
	for k := range c.dashImages {
		if k.col == theme.Hex("#ff0000") {
			t.Errorf("an image of the drawing's dashes: %+v", k)
		}
	}
}

// Outside the tests the layer keeps no record of what it drew.
func TestTheLayerKeepsNoRecordOutsideTests(t *testing.T) {
	lineTool(t)
	c := testChart()
	c.draw.recording = false
	frameOf(c)
	c.SetDrawings([]drawings.Drawing{trend(t, "a", barTime(c, 1900), 100, barTime(c, 1990), 105, blue())}, 1)
	c.Select("a")
	frameOf(c)
	if c.DrawingBuilds() != 1 || len(c.draw.shapes) != 0 || len(c.draw.axisMarks) != 0 {
		t.Errorf("%d builds; %d shapes and %d axis marks kept", c.DrawingBuilds(), len(c.draw.shapes), len(c.draw.axisMarks))
	}
}

// trendsInView is n Trendlines over the last 1,260 of bars, a third of them dashed.
func trendsInView(tb testing.TB, bars []series.Candle, n int) []drawings.Drawing {
	tb.Helper()
	last := len(bars) - 1
	ds := make([]drawings.Drawing, n)
	for i := range ds {
		k := last - (i*6)%1200
		id, col := "d"+strconv.Itoa(i), blue()
		st := &state.Style{}
		if i%3 == 1 {
			st.Dash = new("dashed")
		}
		var ok bool
		ds[i], ok = drawings.Decode(state.Drawing{ID: &id, Type: new("trend"), Color: &col, Style: st, Points: []state.Point{
			{Time: new(float64(bars[k-60].Time)), Price: new(bars[k-60].Low)}, {Time: new(float64(bars[k].Time)), Price: new(bars[k].High)},
		}})
		if !ok {
			tb.Fatal(id)
		}
	}
	return ds
}
