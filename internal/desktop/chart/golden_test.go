//go:build golden

package chart

import (
	"flag"
	"fmt"
	"image"
	"image/color"
	"image/draw"
	"maps"
	"math"
	"math/rand/v2"
	"slices"
	"strings"
	"testing"
	"time"

	"gioui.org/f32"
	"gioui.org/font"
	"gioui.org/io/input"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
	"gioui.org/unit"
	"gioui.org/widget"

	"tradecraft/internal/desktop/chart/dash"
	"tradecraft/internal/desktop/chart/fixture"
	"tradecraft/internal/desktop/chart/scale"
	"tradecraft/internal/desktop/drawings"
	"tradecraft/internal/desktop/goldentest"
	"tradecraft/internal/desktop/theme"
	"tradecraft/internal/series"
	"tradecraft/internal/state"
	"tradecraft/internal/ta"
)

var goldenTypes = flag.String("golden-types", "", "with -golden-local: comma-separated chart type IDs to draw instead of the committed cases")

var goldenSize = image.Pt(1000, 600) // dp

// goldenChart is a chart of the fixture as gc says, 20 minutes into its last bar, which leaves 40:00.
// renderChart puts the crosshair on it.
func goldenChart(gc goldenCase) *Chart {
	bars, err := fixture.Load()
	if err != nil {
		panic(err)
	}
	c := New(shaper, gc.Theme)
	c.SetType(gc.Type)
	c.SetSeries(&Data{
		Symbol: fixture.Symbol, Tf: fixture.Tf, Provider: fixture.Provider,
		Bars: bars, Time: scale.TimeFormat{TimeVisible: true},
	})
	c.SetMode(gc.Conv.Mode)
	c.SetInverted(gc.Inverted)
	open := time.Unix(bars[len(bars)-1].Time, 0)
	c.SetClock(func() time.Time { return open.Add(20 * time.Minute) })
	if gc.Legend {
		c.SetStudies(legendStudies(c.disp.bars))
		c.Notes = []string{"Binance is not reachable: these bars are from a fallback source and may be a few minutes behind."}
	}
	if gc.Markers {
		c.SetStudies(markerGoldenStudies(c.disp.bars))
	}
	if gc.Profile != "" {
		c.SetStudies([]Study{profileGoldenStudy(gc.Profile, c.disp.bars)})
	}
	if gc.Engine != "" {
		c.SetStudies(engineGoldenStudies(gc.Engine, c.disp.bars))
	}
	if gc.Drawings {
		c.SetDrawings(drawingsGolden(bars), 1)
	}
	if gc.Selected {
		c.Select("a")
	}
	if gc.Lines != "" {
		ds, sel := linesGolden(gc.Lines, bars)
		c.SetDrawings(ds, 1)
		c.Select(sel)
	}
	if gc.Boxes != "" {
		ds, sel, tr := boxesGolden(gc.Boxes, bars)
		c.SetDrawings(ds, 1)
		c.Select(sel)
		if tr.set > 0 {
			c.drawIn.trans = tr
			c.showTransient()
		}
	}
	if gc.Levels != "" {
		ds, sel := levelsGolden(gc.Levels, bars)
		c.SetDrawings(ds, 1)
		c.Select(sel)
	}
	if gc.Positions != "" {
		ds, sel := positionsGolden(gc.Positions, bars)
		c.SetDrawings(ds, 1)
		c.Select(sel)
	}
	if gc.Texts != "" {
		ds, sel := textsGolden(gc.Texts, bars, gc.Theme.Tokens.Name == theme.Dark.Name)
		c.SetDrawings(ds, 1)
		c.Select(sel)
	}
	return c
}

// drawingsGolden is Trendlines over the last bars of the fixture: one as TradingView draws a new one, then
// one dashed 1 dp in red, one dotted 3 dp in green and flat, one upright 4 dp in orange, one dashed from 5,000
// bars back that the pane's left edge cuts, and one to two bars past the last.
func drawingsGolden(bars []series.Candle) []drawings.Drawing {
	n := len(bars)
	at := func(i int) float64 { return float64(bars[n-1].Time + int64(i-(n-1))*3600) }
	line := func(id string, i0 int, p0 float64, i1 int, p1 float64, col string, st *state.Style) drawings.Drawing {
		d, ok := drawings.Decode(state.Drawing{
			ID: &id, Type: new("trend"), Color: &col, Style: st,
			Points: []state.Point{{Time: new(at(i0)), Price: new(p0)}, {Time: new(at(i1)), Price: new(p1)}},
		})
		if !ok {
			panic(id)
		}
		return d
	}
	b := func(i int) series.Candle { return bars[i] }
	mid := (b(n-60).High + b(n-60).Low) / 2
	return []drawings.Drawing{
		line("a", n-120, b(n-120).Low, n-30, b(n-30).High, "#2962ff", nil),
		line("b", n-100, b(n-100).High, n-10, b(n-10).Close, "#f23645", &state.Style{Width: new(1.0), Dash: new("dashed")}),
		line("c", n-140, mid, n-50, mid, "#089981", &state.Style{Width: new(3.0), Dash: new("dotted")}),
		line("d", n-70, b(n-70).Low, n-70, b(n-70).High, "#ff9800", &state.Style{Width: new(4.0)}),
		line("e", n-5000, b(n-5000).Close, n-80, b(n-80).Close, "#9c27b0", &state.Style{Dash: new("dashed")}),
		line("f", n-20, b(n-20).Close, n+1, b(n-1).Close, "#2962ff", nil),
	}
}

// engineGoldenStudies is the studies of the images with indicators as the engine computes them on bars,
// with their default settings but for the EMA's length, and in the colours of the indicators' list: an EMA 21
// on the price pane and an RSI below, or Bollinger Bands on the price pane and a MACD below.
func engineGoldenStudies(kind string, bars []series.Candle) []Study {
	if kind == "macd-bb" {
		return []Study{
			engineStudy(bars, "bb", "BB", "20 2", 0, nil),
			engineStudy(bars, "macd", "MACD", "12 26 9", 1, nil),
		}
	}
	return []Study{
		engineStudy(bars, "ema", "EMA", "21 close", 0, map[string]any{"length": 21.0}),
		engineStudy(bars, "rsi", "RSI", "14 close 14", 1, nil),
	}
}

// engineStudy is the indicator id of ta's list on bars, as the shell hands one to the chart (its
// studiesOf): a series for each output in its colour, a histogram's colour per bar, and the levels.
func engineStudy(bars []series.Candle, id, name, args string, pane int, params map[string]any) Study {
	d, ok := ta.Get(id)
	if !ok {
		panic("there is no indicator " + id)
	}
	res, err := ta.Compute(id, bars, params)
	if err != nil {
		panic(err)
	}
	st := Study{ID: id, Name: name, Args: args, Pane: pane, Levels: d.Levels}
	for _, o := range d.Outputs {
		sr := Series{Label: o.Label, Color: theme.Hex(o.Color), Width: float32(o.LineWidth), Values: res.Get(o.Key)}
		if o.Kind == "histogram" {
			sr.Kind = HistogramSeries
			for _, col := range res.Colors {
				sr.Colors = append(sr.Colors, theme.Hex(col))
			}
		}
		st.Series = append(st.Series, sr)
	}
	return st
}

// profileGoldenStudy is the volume profile of the profiles' golden images with its default settings: of
// the bars in view, of each day, or of the bars from 100 to 30 before the last, which are in view.
func profileGoldenStudy(kind string, bars []series.Candle) Study {
	p := Profile{Kind: Visible, Rows: 24, Width: 30, ValueArea: 70}
	switch kind {
	case "sessions":
		p = Profile{Kind: Sessions, Period: "Auto", Rows: 24, Width: 70, ValueArea: 70}
	case "fixed":
		n := len(bars)
		p = Profile{Kind: FixedRange, From: bars[n-100].Time, To: bars[n-30].Time, Rows: 24, Width: 70, ValueArea: 70}
	}
	return Study{ID: "vp", Name: "Volume profile", Profile: &p}
}

// markerGoldenStudies is the studies of the markers' golden images, on the last 150 bars, which are in view:
// candle patterns with arrows and their names above and below the bars, pivots with circles and their prices,
// squares in the bars, one bar with two markers on each side, and bars in two colours.
func markerGoldenStudies(bars []series.Candle) []Study {
	n := len(bars)
	green, red, blue, orange, purple := theme.Hex("#26a69a"), theme.Hex("#ef5350"), theme.Hex("#2962ff"), theme.Hex("#ff9800"), theme.Hex("#9c27b0")
	patterns := Study{ID: "patterns", Name: "Patterns"}
	pivots := Study{ID: "pivots", Name: "Pivots HL", BarColors: make([]color.NRGBA, n)}
	for k := 150; k >= 1; k-- {
		i := n - k
		b := bars[i]
		switch k % 24 {
		case 0:
			patterns.Markers = append(patterns.Markers, Marker{Time: b.Time, Position: "belowBar", Shape: "arrowUp", Color: green, Text: "Engulfing"})
		case 12:
			patterns.Markers = append(patterns.Markers, Marker{Time: b.Time, Position: "aboveBar", Shape: "arrowDown", Color: red, Text: "Shooting star"})
		case 6:
			pivots.Markers = append(pivots.Markers, Marker{Time: b.Time, Position: "aboveBar", Shape: "circle", Color: red, Text: scale.FormatPrice(b.High)})
		case 18:
			pivots.Markers = append(pivots.Markers, Marker{Time: b.Time, Position: "belowBar", Shape: "circle", Color: green, Text: scale.FormatPrice(b.Low)})
		case 3, 15:
			patterns.Markers = append(patterns.Markers, Marker{Time: b.Time, Position: "inBar", Shape: "square", Color: blue, Text: "Doji"})
		}
		if k%9 == 0 {
			pivots.BarColors[i] = orange
		} else if k%9 == 4 {
			pivots.BarColors[i] = purple
		}
	}
	// Two markers on each side of one bar, with and without a text.
	b := bars[n-30]
	patterns.Markers = append(patterns.Markers,
		Marker{Time: b.Time, Position: "aboveBar", Shape: "arrowDown", Color: red, Text: "Cross down"},
		Marker{Time: b.Time, Position: "aboveBar", Shape: "square", Color: orange},
		Marker{Time: b.Time, Position: "belowBar", Shape: "arrowUp", Color: green},
		Marker{Time: b.Time, Position: "belowBar", Shape: "circle", Color: blue, Text: "Cross up"},
	)
	return []Study{patterns, pivots}
}

// legendStudies is the studies of the legend's golden images: an average on the price pane, a hidden one
// and one that failed after it, and an oscillator and one that waits for its values in a pane below.
func legendStudies(bars []series.Candle) []Study {
	ema, osc := make([]float64, len(bars)), make([]float64, len(bars))
	for i, b := range bars {
		ema[i], osc[i] = b.Close, 50+25*math.Sin(float64(i)/7)
		if i > 0 {
			ema[i] = ema[i-1] + (b.Close-ema[i-1])*2/22
		}
	}
	line := func(col string, vs []float64) []Series {
		return []Series{{Kind: LineSeries, Color: theme.Hex(col), Values: vs}}
	}
	return []Study{
		{ID: "ema", Name: "EMA", Args: "21 close", Series: line("#2962ff", ema)},
		{ID: "sma", Name: "SMA", Args: "50 close", Hidden: true, Series: line("#ff6d00", ema)},
		{ID: "vwap", Name: "VWAP", Err: "Its source indicator is missing"},
		{ID: "rsi", Name: "RSI", Args: "14 close", Pane: 1, Levels: []float64{30, 70}, Series: line("#7e57c2", osc)},
		{ID: "atr", Name: "ATR", Args: "14", Pane: 1, Pending: true},
	}
}

// renderLegend draws c, which has legendStudies, at size dp and scale device pixels per dp, with the
// pointer on the Settings button of the first indicator's row. The legend sees the pointer a frame after
// it has drawn what the pointer is on, so the row comes first.
func renderLegend(t *testing.T, c *Chart, size image.Point, scale float32) *image.RGBA {
	t.Helper()
	var ops op.Ops
	px := image.Pt(int(float32(size.X)*scale), int(float32(size.Y)*scale))
	gtx := layout.Context{
		Ops:         &ops,
		Constraints: layout.Exact(px),
		Metric:      unit.Metric{PxPerDp: scale, PxPerSp: scale},
		Now:         time.Unix(0, 0),
	}
	c.Layout(gtx)
	for _, act := range []LegendAct{actRow, ActSettings} {
		r, ok := hitOf(c, act, "ema")
		if !ok {
			t.Fatalf("the legend has nothing for act %d", act)
		}
		c.leg.pos, c.leg.inside = f32.Pt(float32(r.Min.X+r.Max.X)/2, float32(r.Min.Y+r.Max.Y)/2), true
		ops.Reset()
		c.Layout(gtx)
	}
	return goldentest.Render(t, &ops, px)
}

// renderChart draws c at size dp and scale device pixels per dp, with the crosshair on it.
func renderChart(t *testing.T, c *Chart, size image.Point, scale float32) *image.RGBA {
	t.Helper()
	var ops op.Ops
	return goldentest.Render(t, &ops, layoutChart(t, c, &ops, size, scale))
}

// renderOnHandle draws c as renderChart does, with the pointer on the second handle of the selected drawing
// "a" instead: its ring, and the crosshair's labels over the drawing's marks on the axes.
func renderOnHandle(t *testing.T, c *Chart, size image.Point, scale float32) *image.RGBA {
	t.Helper()
	var ops op.Ops
	px := layoutChart(t, c, &ops, size, scale)
	i := c.shownIndex("a")
	if i < 0 || len(c.draw.handles[i]) < 2 {
		t.Fatal("drawing a has no second handle")
	}
	h := c.draw.handles[i][1].At
	c.SetHover(f32.Pt(float32(h.X*c.last.ratio), float32(h.Y*c.last.ratio)))
	c.setDrawHover("a", 1) // what a move of the pointer there does
	ops.Reset()
	c.Layout(layout.Context{
		Ops:         &ops,
		Constraints: layout.Exact(px),
		Metric:      unit.Metric{PxPerDp: scale, PxPerSp: scale},
		Now:         time.Unix(0, 0),
	})
	return goldentest.Render(t, &ops, px)
}

// renderOnHint draws c as renderChart does, with the pointer on the middle of the selected Trendline "a"
// instead, which shows its "Add text" there.
func renderOnHint(t *testing.T, c *Chart, size image.Point, scale float32) *image.RGBA {
	t.Helper()
	var ops op.Ops
	px := layoutChart(t, c, &ops, size, scale)
	i := c.shownIndex("a")
	if i < 0 || len(c.draw.scenes[i].Lines) == 0 {
		t.Fatal("there is no line a")
	}
	l := c.draw.scenes[i].Lines[0]
	at := f32.Pt(float32((l.A.X+l.B.X)/2*c.last.ratio), float32((l.A.Y+l.B.Y)/2*c.last.ratio))
	// With input, which the chart keeps the drawing under the pointer with: a layout without it is one under a
	// modal dialog, where nothing is under the pointer. A new router's first frame cancels the pointer, so the
	// second is drawn.
	var r input.Router
	for range 2 {
		c.SetHover(at)
		c.setDrawHover("a", -1) // what a move of the pointer there does
		ops.Reset()
		c.Layout(layout.Context{
			Ops:         &ops,
			Constraints: layout.Exact(px),
			Metric:      unit.Metric{PxPerDp: scale, PxPerSp: scale},
			Now:         time.Unix(0, 0),
			Source:      r.Source(),
		})
		r.Frame(&ops)
	}
	return goldentest.Render(t, &ops, px)
}

// renderInPane draws c as renderChart does, with the crosshair in its first indicator pane instead, 60%
// across it and 40% down.
func renderInPane(t *testing.T, c *Chart, size image.Point, scale float32) *image.RGBA {
	t.Helper()
	var ops op.Ops
	px := layoutChart(t, c, &ops, size, scale)
	if len(c.last.panes) == 0 {
		t.Fatal("the chart has no indicator pane")
	}
	r := c.last.panes[0].rect
	c.SetHover(f32.Pt(0.6*float32(r.Dx()), float32(r.Min.Y)+0.4*float32(r.Dy())))
	ops.Reset()
	c.Layout(layout.Context{
		Ops:         &ops,
		Constraints: layout.Exact(px),
		Metric:      unit.Metric{PxPerDp: scale, PxPerSp: scale},
		Now:         time.Unix(0, 0),
	})
	return goldentest.Render(t, &ops, px)
}

// layoutChart puts what renderChart draws into ops and returns its size in device pixels. It lays
// the chart out once for the view and the plot's size, then again with the crosshair 60% across
// the plot and 40% down.
func layoutChart(t *testing.T, c *Chart, ops *op.Ops, size image.Point, scale float32) image.Point {
	t.Helper()
	px := image.Pt(int(float32(size.X)*scale), int(float32(size.Y)*scale))
	gtx := layout.Context{
		Ops:         ops,
		Constraints: layout.Exact(px),
		Metric:      unit.Metric{PxPerDp: scale, PxPerSp: scale},
		Now:         time.Unix(0, 0),
	}
	c.Layout(gtx)
	if !c.lastOK {
		t.Fatal("the chart has nothing to draw")
	}
	plot := c.last.plot
	c.SetHover(f32.Pt(0.6*float32(plot.Dx()), 0.4*float32(plot.Dy())))
	ops.Reset()
	c.Layout(gtx)
	return px
}

func TestGolden(t *testing.T) {
	cases := committedCases()
	if *goldenTypes != "" {
		if !goldentest.Local() {
			t.Fatal("-golden-types only works with -golden-local")
		}
		var types []Type
		for _, id := range strings.Split(*goldenTypes, ",") {
			typ, ok := ParseType(id)
			if !ok {
				t.Fatalf("-golden-types: there is no chart type %q", id)
			}
			types = append(types, typ)
		}
		cases = goldenCases(types...)
	}
	goldentest.Require(t)
	ways := rectWays // both have to match the same image
	if !goldentest.Comparing() {
		ways = ways[:1] // what is written is drawn as the app draws it
	}
	for _, gc := range cases {
		for _, way := range ways {
			t.Run(gc.Name+"/"+way.name, func(t *testing.T) {
				c := goldenChart(gc)
				c.BatchPaths = way.batchPaths
				img := renderChart
				switch {
				case gc.Stage3 != "":
					img = renderStage3(gc)
				case gc.Layers != "":
					img = renderLayers(gc)
				case gc.Controls != "":
					img = renderControls(gc)
				case gc.Selected:
					img = renderOnHandle
				case gc.Legend:
					img = renderLegend
				case gc.Engine != "":
					img = renderInPane
				case gc.Texts == "line-hint":
					img = renderOnHint
				}
				goldentest.CheckDrawn(t, goldenDir, gc.Name, way.name, img(t, c, goldenSize, gc.Scale))
			})
		}
	}
}

// Candles in a translucent colour of an indicator have nothing of their neighbours under them, at zooms where
// neighbours overlap, and the page's drawing is the desktop's. The image to match has one rectangle for each
// pixel, in the colour that the bar on top gives it, as both drawings had when every overlap was cut (b178614).
func TestTranslucentBarColorPixels(t *testing.T) {
	for _, th := range []Theme{Dark, Light} {
		for _, z := range []zoom{{1, 2.8}, {1, 1.3}, {2, 2.8}, {2, 0.66}, {2, 0.9}} {
			for _, batch := range []bool{false, true} {
				t.Run(fmt.Sprintf("%s %v batch=%v", th.Tokens.Name, z, batch), func(t *testing.T) {
					c := goldenChart(goldenCase{Type: Candles, Theme: th})
					c.BatchPaths, c.ShowVolume, c.NoVertGrid, c.NoHorzGrid = batch, false, true, true
					cols := make([]color.NRGBA, len(c.data.Bars))
					for i := range cols {
						cols[i] = testBarColor(i, 128)
					}
					c.SetStudies([]Study{{ID: "colours", BarColors: cols}})
					var ops op.Ops
					size := z.layout(t, c, &ops, goldenSize)
					f := &c.last
					ops.Reset()
					paint.FillShape(&ops, th.Bg, clip.Rect{Max: size}.Op())
					c.bodyCall.Add(&ops)
					got := goldentest.Render(t, &ops, size)

					paints := []color.NRGBA{th.Up, th.Down, th.onBg(testBarColor(3, 128)), th.onBg(testBarColor(4, 128))}
					colour := func(i int) uint8 {
						switch cols[i] {
						case testBarColor(3, 128):
							return 3
						case testBarColor(4, 128):
							return 4
						}
						if c.disp.up(i) {
							return 1
						}
						return 2
					}
					top := newCanvas(f)
					lwcCandles(top, f, &c.disp, colour)
					ops.Reset()
					paint.FillShape(&ops, th.Bg, clip.Rect{Max: size}.Op())
					translucent := 0
					for x := range top.w {
						for y := 0; y < top.h; {
							from, p := y, top.pix[y*top.w+x]
							for y < top.h && top.pix[y*top.w+x] == p {
								y++
							}
							if p > 0 {
								fillEach(&ops, []rect{{x, from, x + 1, y}}, paints[p-1])
							}
							if p > 2 {
								translucent += y - from
							}
						}
					}
					want := goldentest.Render(t, &ops, size)
					tol := uint8(1)
					if batch {
						tol = 20 // a few pixels of a path are off by up to 17 (see goldentest)
					}
					line := f.px(f.ps.Y(c.disp.bars[f.lineIdx].Close))
					for y := range top.h {
						if y >= line-2 && y < line+2 {
							continue // the price line
						}
						for x := range top.w {
							if g, w := got.RGBAAt(x, y), want.RGBAAt(x, y); !near(g, w, tol) {
								t.Fatalf("pixel (%d,%d) is %v, want %v", x, y, g, w)
							}
						}
					}
					if translucent < 500 {
						t.Errorf("only %d pixels in a study's colours", translucent)
					}
				})
			}
		}
	}
}

// A path of rectangles has the pixels of the rectangles one by one, opaque and translucent: columns that stand
// on a row or hang from it, side by side or not, and rectangles anywhere.
func TestRectsAsAPathHaveTheSamePixels(t *testing.T) {
	size := image.Pt(600, 400)
	rnd := rand.New(rand.NewPCG(1, 2))
	columns := func(below bool) (rs []rect) { // of one colour of a histogram: some are another colour's
		for x := 3; x < 590; {
			w := 1 + rnd.IntN(4)
			h := []int{1, 40 + rnd.IntN(4), rnd.IntN(190)}[rnd.IntN(3)]
			r := rect{x, 200 - h, x + w, 202}
			if below {
				r = rect{x, 200, x + w, 202 + h}
			}
			if rnd.IntN(3) > 0 {
				rs = append(rs, r)
			}
			if x += w; rnd.IntN(4) == 0 {
				x += rnd.IntN(3)
			}
		}
		return rs
	}
	var mixed, apart []rect
	for _, r := range columns(false) {
		if mixed = append(mixed, r); rnd.IntN(2) == 0 { // the next one hangs, as a histogram's that crosses 0
			mixed[len(mixed)-1] = rect{r.x0, 200, r.x1, 402 - r.y0}
		}
	}
	for x := 1; x < 590; x += 1 + rnd.IntN(3) {
		y := rnd.IntN(380)
		apart = append(apart, rect{x, y, x + 1, y + rnd.IntN(400-y)}) // some have no height
	}
	for _, tc := range []struct {
		name string
		rs   []rect
	}{{"standing", columns(false)}, {"hanging", columns(true)}, {"both", mixed}, {"apart", apart}} {
		for _, col := range []color.NRGBA{Dark.Up, {76, 250, 234, 23}} {
			t.Run(fmt.Sprint(tc.name, " ", col.A), func(t *testing.T) {
				var imgs [2]*image.RGBA
				for i, batch := range []bool{false, true} {
					c := New(shaper, Dark)
					c.BatchPaths = batch
					var ops op.Ops
					paint.FillShape(&ops, Dark.Bg, clip.Rect{Max: size}.Op())
					c.fillRects(&ops, tc.rs, col)
					imgs[i] = goldentest.Render(t, &ops, size)
				}
				// On black a stencil that isn't quite 0 can be 1 of 255 in a few pixels.
				if n, _ := goldentest.Diff(imgs[0], imgs[1], 1); n > 0 {
					t.Errorf("%d pixels differ", n)
				}
			})
		}
	}
}

// TestHeadlessSmoke is whether this machine can draw without a window at all.
func TestHeadlessSmoke(t *testing.T) {
	size := image.Pt(64, 64)
	var ops op.Ops
	paint.FillShape(&ops, theme.Hex("#2962ff"), clip.Rect{Max: size}.Op())
	img := goldentest.Render(t, &ops, size)
	want := color.RGBA{0x29, 0x62, 0xff, 0xff}
	for y := range size.Y {
		for x := range size.X {
			if got := img.RGBAAt(x, y); got != want {
				t.Fatalf("pixel (%d,%d) is %v, want %v", x, y, got, want)
			}
		}
	}
}

// What the chart draws with translucent colours is what Chrome shows for web/js/chart.js's colours
// on the same background. The wanted values were read from a screenshot of Lightweight Charts.
func TestTranslucentPixelsMatchTheBrowser(t *testing.T) {
	const grid, up, down, other = 1, 2, 4, 8
	for _, tc := range []struct {
		name  string
		theme Theme
		want  map[uint8]color.RGBA
	}{
		// The pixels of tradingview.com's chart: #13534d and #782a28; #92d2cc and #f7a9a7. The grid is dotted
		// and has a test of its own, TestGridPixels; its lines are left out here.
		{"dark", Dark, map[uint8]color.RGBA{up: {19, 83, 77, 255}, down: {120, 42, 40, 255}}},
		{"light", Light, map[uint8]color.RGBA{up: {146, 210, 204, 255}, down: {247, 169, 167, 255}}},
	} {
		for _, batch := range []bool{true, false} {
			t.Run(fmt.Sprintf("%s batch=%v", tc.name, batch), func(t *testing.T) {
				c := goldenChart(goldenCase{Type: Candles, Theme: tc.theme})
				c.BatchPaths = batch
				var ops op.Ops
				size := layoutChart(t, c, &ops, goldenSize, 2)
				// Only the body, without the legend and the crosshair on top of it.
				ops.Reset()
				paint.FillShape(&ops, c.Theme.Bg, clip.Rect{Max: size}.Op())
				c.bodyCall.Add(&ops)
				img := goldentest.Render(t, &ops, size)

				// What covers each pixel of the plot. The batch still has the frame's rectangles.
				f := &c.last
				over := image.NewGray(f.plot)
				cover := func(kind uint8, rs ...rect) {
					for _, r := range rs {
						r := image.Rect(r.x0, r.y0, r.x1, r.y1).Intersect(f.plot)
						for y := r.Min.Y; y < r.Max.Y; y++ {
							for x := r.Min.X; x < r.Max.X; x++ {
								p := &over.Pix[over.PixOffset(x, y)]
								if *p&kind != 0 { // two grid lines cross here
									*p |= other
								}
								*p |= kind
							}
						}
					}
				}
				cover(grid, c.batch.grid...)
				cover(up, c.batch.upVol...)
				cover(down, c.batch.downVol...)
				cover(other, c.batch.up...)
				cover(other, c.batch.down...)
				cover(other, c.batch.upOver...)
				w, h := f.plot.Dx(), f.plot.Dy()
				line := f.px(f.ps.Y(c.disp.bars[f.last].Close))
				cover(other, rect{0, line - 2, w, line + 2})

				seen := map[uint8]int{}
				for y := range h {
					for x := range w {
						kind := over.GrayAt(x, y).Y
						want, ok := tc.want[kind]
						if !ok {
							continue
						}
						seen[kind]++
						got := img.RGBAAt(x, y)
						if max(absDiff(got.R, want.R), absDiff(got.G, want.G), absDiff(got.B, want.B)) > 1 {
							t.Fatalf("pixel (%d,%d) of kind %d is %v, the browser's is %v", x, y, kind, got, want)
						}
					}
				}
				for kind := range tc.want {
					if seen[kind] < 1000 {
						t.Errorf("only %d pixels of kind %d", seen[kind], kind)
					}
				}
			})
		}
	}
}

// TestGridPixels is that the grid has tradingview.com's pixels at 1×, 2× and 3×: lines 1 dp wide, dotted
// one pixel in four from the plot's left and top edges. At 2× a dot is #303030 / #d3d3d3 and, where dots of
// a horizontal and a vertical line meet, #575757 in the dark theme. At 1× a line lies on the edge between two
// pixel rows and shows half its colour on both, #181818 / #e9e9e9. The other crossings, and 3×, weren't
// measured. They come from the same model as a canvas: a line w device pixels wide is centred on its tick's
// pixel edge and covers each row by how much of it lies in the line, so at 3× it is a row at half, two whole
// rows and a row at half. Where a horizontal and a vertical line meet, Grid is laid over the background
// twice, at each one's cover: #b0b0b0 at 2× in the light theme, #2e2e2e / #d5d5d5 at 1× (both half), and at
// 3× also #434343 / #c1c1c1 where a whole row meets a half column.
func TestGridPixels(t *testing.T) {
	gray := func(v uint8) color.RGBA { return color.RGBA{v, v, v, 255} }
	// The colour of a pixel by the cover of the horizontal and the vertical line's dot, the larger first.
	type cover [2]float64
	dark := map[cover]color.RGBA{
		{1, 0}: gray(0x30), {0.5, 0}: gray(0x18),
		{1, 1}: gray(0x57), {1, 0.5}: gray(0x43), {0.5, 0.5}: gray(0x2e),
	}
	light := map[cover]color.RGBA{
		{1, 0}: gray(0xd3), {0.5, 0}: gray(0xe9),
		{1, 1}: gray(0xb0), {1, 0.5}: gray(0xc1), {0.5, 0.5}: gray(0xd5),
	}
	for _, tc := range []struct {
		theme Theme
		scale int
		want  map[cover]color.RGBA
	}{
		{Dark, 2, dark}, {Light, 2, light},
		{Dark, 1, dark}, {Light, 1, light},
		{Dark, 3, dark}, {Light, 3, light},
	} {
		for _, batch := range []bool{false, true} {
			t.Run(fmt.Sprintf("%s %dx batch=%v", tc.theme.Tokens.Name, tc.scale, batch), func(t *testing.T) {
				c := goldenChart(goldenCase{Type: Candles, Theme: tc.theme})
				c.BatchPaths = batch
				var ops op.Ops
				size := layoutChart(t, c, &ops, goldenSize, float32(tc.scale))
				f := &c.last
				// Only the grid, over the background.
				ops.Reset()
				paint.FillShape(&ops, c.Theme.Bg, clip.Rect{Max: size}.Op())
				pc := clip.Rect(f.plot).Push(&ops)
				c.drawGrid(&ops, f)
				pc.Pop()
				img := goldentest.Render(t, &ops, size)

				// How much of each row the horizontal lines cover, and of each column the vertical ones: a
				// line scale pixels wide centred on the tick's pixel edge.
				w, h, lw := f.plot.Dx(), f.plot.Dy(), float64(tc.scale)
				rows, cols := make([]float64, h), make([]float64, w)
				mark := func(on []float64, edge int) {
					lo, hi := float64(edge)-lw/2, float64(edge)+lw/2
					for p := int(math.Floor(lo)); float64(p) < hi; p++ {
						if p >= 0 && p < len(on) {
							on[p] = max(on[p], min(hi, float64(p+1))-max(lo, float64(p)))
						}
					}
				}
				for _, tk := range f.ticks {
					mark(rows, f.px(tk.Y))
				}
				for _, l := range f.labels {
					mark(cols, f.px(l.X))
				}
				dot := func(p int) bool { return p%(4*tc.scale) < tc.scale }

				bg := color.RGBA{c.Theme.Bg.R, c.Theme.Bg.G, c.Theme.Bg.B, 255}
				seen := map[string]int{}
				for y := range h {
					for x := range w {
						var hc, vc float64
						if dot(x) {
							hc = rows[y]
						}
						if dot(y) {
							vc = cols[x]
						}
						exp, kind := bg, "gap"
						switch {
						case hc > 0 && vc > 0:
							exp, kind = tc.want[cover{max(hc, vc), min(hc, vc)}], fmt.Sprintf("crossing %g+%g", max(hc, vc), min(hc, vc))
						case hc > 0 || vc > 0:
							exp, kind = tc.want[cover{max(hc, vc), 0}], fmt.Sprintf("dot %g", max(hc, vc))
						case rows[y] == 0 && cols[x] == 0:
							kind = "background"
						}
						seen[kind]++
						got := img.RGBAAt(x, y)
						if exp.A == 0 || max(absDiff(got.R, exp.R), absDiff(got.G, exp.G), absDiff(got.B, exp.B)) > 1 {
							t.Fatalf("pixel (%d,%d), a %s, is %v, want %v", x, y, kind, got, exp)
						}
					}
				}
				t.Logf("pixels: %v", seen)
				least := map[string]int{"gap": 3000, "background": 100000}
				switch tc.scale {
				case 1:
					least["dot 0.5"], least["crossing 0.5+0.5"] = 1000, 4
				case 2:
					least["dot 1"], least["crossing 1+1"] = 1000, 4
				case 3:
					least["dot 1"], least["dot 0.5"], least["crossing 1+1"], least["crossing 1+0.5"], least["crossing 0.5+0.5"] = 1000, 1000, 4, 4, 4
				}
				for kind, n := range least {
					if seen[kind] < n {
						t.Errorf("only %d pixels of kind %s", seen[kind], kind)
					}
				}
			})
		}
	}
}

// bodyOnly draws c's body over its background, without the legend, the labels and the crosshair, at
// scale device pixels per dp.
func bodyOnly(t *testing.T, c *Chart, scale float32) *image.RGBA {
	t.Helper()
	var ops op.Ops
	size := layoutChart(t, c, &ops, goldenSize, scale)
	ops.Reset()
	paint.FillShape(&ops, c.Theme.Bg, clip.Rect{Max: size}.Op())
	c.bodyCall.Add(&ops)
	return goldentest.Render(t, &ops, size)
}

// TestDottedLinePixels is that the last-price line and Baseline's middle line have tradingview.com's
// pixels, from the plot's left edge, right of the last bar where nothing else is drawn. The last-price
// line is a lineWidth wide on whole pixel rows, dotted one pixel in four: a dot of 2 device pixels and a
// gap of 6 at 2×, as its canvas draws it, and of 1 and 3 at 1×, as measured. The middle line is dotted one
// pixel in five. At 1× it lies on the edge between two pixel rows and shows half of #8c8c8c on both,
// #464646 over black and #c5c5c5 over white; at 2× it is two whole rows of it.
func TestDottedLinePixels(t *testing.T) {
	rgba := func(c color.NRGBA) color.RGBA { return color.RGBA{c.R, c.G, c.B, 255} }
	for _, th := range []Theme{Dark, Light} {
		for _, ratio := range []int{1, 2} {
			for _, batch := range []bool{false, true} {
				name := fmt.Sprintf("%s %dx batch=%v", th.Tokens.Name, ratio, batch)
				t.Run("last price "+name, func(t *testing.T) {
					c := goldenChart(goldenCase{Type: Candles, Theme: th})
					c.BatchPaths = batch
					img := bodyOnly(t, c, float32(ratio))
					f := &c.last
					lw := f.lineWidth()
					col := rgba(c.barColor(f, f.lineIdx))
					y0 := f.px(f.ps.Y(c.disp.bars[f.lineIdx].Close)) - lw/2
					x0 := int(f.view.X(float64(f.last))*f.ratio) + f.px(10)
					dots, gaps := 0, 0
					for x := x0; x < f.plot.Dx(); x++ {
						for y := y0 - 1; y <= y0+lw; y++ {
							got, on := img.RGBAAt(x, y), y >= y0 && y < y0+lw && x%(4*lw) < lw
							if on {
								dots++
								if !near(got, col, 3) { // as one path, a few pixels are covered a little less
									t.Fatalf("pixel (%d,%d), a dot, is %v, want %v", x, y, got, col)
								}
							} else if gaps++; near(got, col, 40) {
								t.Fatalf("pixel (%d,%d), not a dot, is %v, the line's colour", x, y, got)
							}
						}
					}
					if dots < 8 || gaps < 3*dots {
						t.Errorf("only %d dots and %d other pixels", dots, gaps)
					}
				})
				t.Run("baseline middle "+name, func(t *testing.T) {
					c := goldenChart(goldenCase{Type: Baseline, Theme: th})
					c.BatchPaths = batch
					// The generated bars put the middle of the range on the 40,000 grid line, which would hide the middle line,
					// so the range is moved up by 3% first.
					layoutChart(t, c, new(op.Ops), goldenSize, float32(ratio))
					c.SetAutoScale(false)
					by := 0.03 * (c.manual.Max - c.manual.Min)
					c.manual.Min, c.manual.Max = c.manual.Min+by, c.manual.Max+by
					img := bodyOnly(t, c, float32(ratio))
					f := &c.last
					lw := f.lineWidth()
					mid := f.px(f.plotH / 2)
					dot := rgba(th.BaselineMiddle)
					if ratio == 1 {
						dot = map[string]color.RGBA{"dark": {70, 70, 70, 255}, "light": {197, 197, 197, 255}}[th.Tokens.Name]
					}
					masked := func(x, y int) bool {
						for _, r := range c.batch.grid {
							if x >= r.x0 && x < r.x1 && y >= r.y0 && y < r.y1 {
								return true
							}
						}
						return false
					}
					if line := f.px(f.ps.Y(c.disp.bars[f.lineIdx].Close)); line > mid-4 && line < mid+4 {
						t.Fatalf("the last price's line is in row %d, by the middle line's", line)
					}
					x0 := int(f.view.X(float64(f.last))*f.ratio) + f.px(10)
					dots := 0
					for x := x0; x < f.plot.Dx(); x++ {
						for y := mid - 2; y <= mid+1; y++ {
							if masked(x, y) {
								continue
							}
							want := rgba(th.Bg)
							if y >= mid-1 && y <= mid && x%(5*lw) < lw {
								want = dot
								dots++
							}
							if got := img.RGBAAt(x, y); !near(got, want, 1) {
								t.Fatalf("pixel (%d,%d) is %v, want %v", x, y, got, want)
							}
						}
					}
					if dots < 8 {
						t.Errorf("only %d dots", dots)
					}
				})
			}
		}
	}
}

// tallVolume is a chart of the fixture in which every bar has the same volume, so that the columns
// fill the bottom of the plot, and the last price is the lowest in view. Then the series, its price
// line and an overlay line all go through the volume. Some bars open above their close with a gap, so
// that a hollow candle's colour isn't always its volume's.
func tallVolume(typ Type, th Theme) *Chart {
	c := goldenChart(goldenCase{Type: typ, Theme: th})
	d := *c.data
	d.Bars = slices.Clone(d.Bars[len(d.Bars)-400:])
	// The gaps and the overlay's height were 300 and 1,500 on the recorded bars, whose last 400 spanned about 22,000:
	// they are 1.4% and 6.8% of the span of the bars now.
	lo, hi := math.Inf(1), math.Inf(-1)
	for _, b := range d.Bars {
		lo, hi = min(lo, b.Low), max(hi, b.High)
	}
	gap, lift := 0.014*(hi-lo), 0.068*(hi-lo)
	low := math.Inf(1)
	for i := range d.Bars {
		b := &d.Bars[i]
		if b.Volume = 1; i%3 == 0 {
			b.Open = b.Close + gap
			b.High = max(b.High, b.Open)
		}
		if i > 250 {
			low = min(low, d.Bars[i].Low)
		}
	}
	last := &d.Bars[len(d.Bars)-1]
	last.Close, last.Low = low, low
	c.SetSeries(&d)
	c.SetLines([]Overlay{{Label: "flat", Color: theme.Hex("#ff9800"), Width: 4, Values: constant(400, low+lift)}})
	return c
}

// Volume is under the main series, its price line and the overlays, as on tradingview.com. That stays so after
// another type and after volume was off. Beside them its colour is the one Chrome shows.
func TestVolumeIsUnderTheSeries(t *testing.T) {
	over := func(v, under color.NRGBA) color.RGBA { // as Chrome blends
		mix := func(v, u, a uint8) uint8 {
			return uint8(math.Round((float64(v)*float64(a) + float64(u)*float64(255-a)) / 255))
		}
		return color.RGBA{mix(v.R, under.R, v.A), mix(v.G, under.G, v.A), mix(v.B, under.B, v.A), 255}
	}
	opaque := func(c color.NRGBA) color.RGBA { return color.RGBA{c.R, c.G, c.B, 255} }
	for _, th := range []Theme{Dark, Light} {
		for k, typ := range []Type{Candles, HollowCandles, Bars, Columns, Line, Candles} {
			for _, batch := range []bool{true, false} {
				dense := k == 5 // neighbours overlap (see candleRects)
				t.Run(fmt.Sprintf("%s %s batch=%v dense=%v", typ.ID(), th.Tokens.Name, batch, dense), func(t *testing.T) {
					c := tallVolume(Area, th)
					c.BatchPaths = batch
					var ops op.Ops
					layoutChart(t, c, &ops, goldenSize, 2)
					lines := c.data.Lines
					c.SetType(typ)
					c.SetLines(lines)
					c.ShowVolume = false
					ops.Reset()
					layoutChart(t, c, &ops, goldenSize, 2)
					c.ShowVolume = true
					if dense {
						c.view.Spacing = 0.66
					}
					ops.Reset()
					size := layoutChart(t, c, &ops, goldenSize, 2)
					if dense && (c.view.Spacing != 0.66 || len(c.batch.upOver) == 0) {
						t.Fatalf("no rising candle is over a falling one at %v dp", c.view.Spacing)
					}
					ops.Reset()
					paint.FillShape(&ops, c.Theme.Bg, clip.Rect{Max: size}.Op())
					c.bodyCall.Add(&ops)
					img := goldentest.Render(t, &ops, size)

					f, b := &c.last, &c.batch
					layer := func(dst map[image.Point]color.NRGBA, col color.NRGBA, lists ...[]rect) {
						for _, rs := range lists {
							for _, r := range rs {
								for y := max(0, r.y0); y < min(r.y1, f.plot.Dy()); y++ {
									for x := max(0, r.x0); x < min(r.x1, f.plot.Dx()); x++ {
										dst[image.Pt(x, y)] = col
									}
								}
							}
						}
					}
					series := map[image.Point]color.NRGBA{} // the bars and the price line, which is over them
					layer(series, th.Up, b.up, b.upBorder)
					layer(series, th.Down, b.down, b.downBorder)
					layer(series, th.Up, b.upOver)
					dashes := map[image.Point]color.NRGBA{}
					y := f.px(f.ps.Y(c.disp.bars[f.lineIdx].Close)) - 1
					layer(dashes, c.barColor(f, f.lineIdx), c.dashedH(nil, 0, f.plot.Dx(), y, 2, dash.PriceLine(2)))
					maps.Copy(series, dashes)
					volume := map[image.Point]color.NRGBA{}
					layer(volume, th.VolumeUp, b.upVol)
					layer(volume, th.VolumeDown, b.downVol)

					line := c.data.Lines[0]
					half, lineY := float64(line.Width)/2*f.ratio, f.ps.Y(line.Values[0])*f.ratio
					bars, dashed, overlay, onLine, plain := 0, 0, 0, 0, 0
					for p, v := range volume {
						got := img.RGBAAt(p.X, p.Y)
						if off := math.Abs(float64(p.Y) + 0.5 - lineY); off < half+1 {
							if off < half-1 && p.X > 4 && float64(p.X) < f.view.X(float64(f.last))*f.ratio-4 {
								if overlay++; !near(got, opaque(line.Color), 8) {
									t.Fatalf("pixel %v of the overlay line is %v, want %v", p, got, line.Color)
								}
							}
							continue
						}
						if on, ok := series[p]; ok {
							if !near(got, opaque(on), 5) { // a stencil on the border of a path; 4 on the generated bars
								t.Fatalf("pixel %v of the series is %v, want %v", p, got, on)
							}
							if _, ok := dashes[p]; ok {
								dashed++
							} else {
								bars++
							}
							continue
						}
						if near(got, over(v, th.Bg), 3) {
							plain++
						} else if typ == Line && got == opaque(th.Accent) {
							onLine++
						}
					}
					t.Logf("over volume there are %d pixels of bars, %d of the price line, %d of the line and %d of the overlay, and %d are the volume's", bars, dashed, onLine, overlay, plain)
					if typ != Line && bars < 200 || typ == Line && onLine < 200 || typ != Columns && (dashed < 200 || overlay < 2000) || plain < 2000 {
						t.Error("too few to tell")
					}
				})
			}
		}
	}
}

func absDiff(a, b uint8) uint8 { return max(a, b) - min(a, b) }

func near(a, b color.RGBA, tol uint8) bool {
	return max(absDiff(a.R, b.R), absDiff(a.G, b.G), absDiff(a.B, b.B)) <= tol
}

// The fills of Area and Baseline over the plain background are what a browser shows for TradingView's
// gradients, in every row: a canvas interpolates and blends the gamma-encoded values. The formula was
// confirmed against screenshots of the browser UI, by device pixel row at 2×, when the chart had that UI's
// colours; with TradingView's there are no such rows.
func TestTranslucentPixelsMatchTheBrowserInFills(t *testing.T) {
	const tol = 2
	for _, tc := range []struct {
		typ    Type
		theme  Theme
		chrome map[int]color.RGBA
	}{
		{Area, Dark, nil},
		{Area, Light, nil},
		{Baseline, Dark, nil},
		{Baseline, Light, nil},
	} {
		for _, at := range zooms {
			t.Run(fmt.Sprintf("%s %s %v", tc.typ.ID(), tc.theme.Tokens.Name, at), func(t *testing.T) {
				scale := at.scale
				c := goldenChart(goldenCase{Type: tc.typ, Theme: tc.theme})
				c.ShowVolume = false
				var ops op.Ops
				size := at.layout(t, c, &ops, goldenSize)
				f := &c.last
				chrome := tc.chrome
				if scale != 2 || at.spacing != 0 && tc.typ == Baseline { // the base is in another row there
					chrome = nil
				}
				if f.plotH != 572 {
					t.Fatalf("the plot is %v dp high, the browser's 572", f.plotH)
				}
				ops.Reset()
				paint.FillShape(&ops, c.Theme.Bg, clip.Rect{Max: size}.Op())
				c.bodyCall.Add(&ops)
				img := goldentest.Render(t, &ops, size)

				// The fill in each row, as a canvas draws it.
				h := float64(f.plot.Dy())
				base := h / 2
				th := &c.Theme
				inBrowser := func(y int) color.RGBA {
					c0, c1, at := th.AreaTop, th.AreaBottom, (float64(y)+0.5)/h
					if tc.typ == Baseline {
						// Each gradient is a plot's height long, to the base and from it.
						if c0, c1, at = th.BaseTopFill1, th.BaseTopFill2, (float64(y)+0.5-(base-h))/h; at >= 1 {
							c0, c1, at = th.BaseBotFill1, th.BaseBotFill2, (float64(y)+0.5-base)/h
						}
					}
					a := (float64(c0.A) + (float64(c1.A)-float64(c0.A))*at) / 255
					over := func(v, bg uint8) uint8 { return uint8(math.Round(float64(v)*a + float64(bg)*(1-a))) }
					return color.RGBA{over(c0.R, th.Bg.R), over(c0.G, th.Bg.G), over(c0.B, th.Bg.B), 255}
				}
				grid := image.NewGray(f.plot)
				lines := c.batch.grid
				if tc.typ == Baseline {
					lines = slices.Concat(lines, c.batch.middle, c.batch.middleHalf)
				}
				for _, r := range lines {
					draw.Draw(grid, image.Rect(r.x0, r.y0, r.x1, r.y1), image.White, image.Point{}, draw.Src)
				}
				price := f.px(f.ps.Y(c.disp.bars[f.last].Close))

				pts := linePoints(nil, f, &c.disp, false)
				seen := map[int]bool{}
				filled, plain, worst, k := 0, 0, uint8(0), 1
				edge := 3 * scale
				for x := max(0, int(pts[0].X)+1); x < f.plot.Dx(); x++ {
					// The line above this column, and how far from its pixels to stay.
					lo, hi := float32(math.Inf(1)), float32(math.Inf(-1))
					for k < len(pts) && pts[k].X < float32(x)-edge {
						k++
					}
					last := pts[len(pts)-1].X < float32(x+1)
					for j := k; !last && j < len(pts) && pts[j-1].X < float32(x+1)+edge; j++ {
						lo, hi = min(lo, pts[j-1].Y, pts[j].Y), max(hi, pts[j-1].Y, pts[j].Y)
					}
					for y := range f.plot.Dy() {
						if grid.GrayAt(x, y).Y != 0 || max(y-price, price-y) <= 3 {
							continue
						}
						want, over := color.RGBA{th.Bg.R, th.Bg.G, th.Bg.B, 255}, false
						if !last {
							top, bottom := float32(y), float32(y+1)
							if top < hi+edge && bottom > lo-edge {
								continue // the line
							}
							under, b := top >= hi+edge, float32(base)
							over = tc.typ == Area && under || tc.typ == Baseline && (under && bottom <= b || !under && top >= b)
							if tc.typ == Baseline && top < b && bottom > b {
								continue // the base's own row is only partly filled
							}
						} else if x < int(pts[len(pts)-1].X)+int(edge) {
							continue
						}
						got := img.RGBAAt(x, y)
						if over {
							want = inBrowser(y)
							filled++
							if chrome, ok := chrome[y]; ok {
								seen[y] = true
								if d := max(absDiff(got.R, chrome.R), absDiff(got.G, chrome.G), absDiff(got.B, chrome.B)); d > tol {
									t.Fatalf("pixel (%d,%d) is %v, Chrome's is %v", x, y, got, chrome)
								}
							}
						} else {
							plain++
						}
						d := max(absDiff(got.R, want.R), absDiff(got.G, want.G), absDiff(got.B, want.B))
						if worst = max(worst, d); d > tol || !over && d > 1 {
							t.Fatalf("pixel (%d,%d) is %v, want %v", x, y, got, want)
						}
					}
				}
				t.Logf("%d pixels of the fill are within %d, %d of the background", filled, worst, plain)
				if filled < 10000 || plain < 10000 || len(seen) != len(chrome) {
					t.Errorf("only %d pixels in the fill, %d outside it and %d of Chrome's %d rows", filled, plain, len(seen), len(chrome))
				}
			})
		}
	}
}

// Either way up, Baseline's line is in the up colour above the middle of the plot and in the down colour
// below it, and the base line is dotted there. The label and the price line of the last price go by the
// price at the middle.
func TestBaselinePixels(t *testing.T) {
	rgba := func(c color.NRGBA) color.RGBA { return color.RGBA{c.R, c.G, c.B, 255} }
	labels := map[[2]bool]bool{}
	for _, inverted := range []bool{false, true} {
		seen := [2]int{}                               // points of the line above and below the middle
		for _, part := range []float64{0, -0.6, 0.4} { // of the range, by which it is moved; the generated last price is near the low, so -0.6 lifts it over the middle
			c := goldenChart(goldenCase{Type: Baseline, Theme: Light, Inverted: inverted})
			var ops op.Ops
			size := layoutChart(t, c, &ops, goldenSize, 2)
			c.SetAutoScale(false)
			by := part * (c.manual.Max - c.manual.Min)
			c.manual.Min, c.manual.Max = c.manual.Min+by, c.manual.Max+by
			c.hovering = false
			ops.Reset()
			c.Layout(layout.Context{Ops: &ops, Constraints: layout.Exact(size), Metric: unit.Metric{PxPerDp: 2, PxPerSp: 2}})
			img := goldentest.Render(t, &ops, size)
			f, th := &c.last, &c.Theme
			mid := float32(f.plot.Dy()) / 2
			priceRow := float32(f.ps.Y(c.disp.bars[f.lineIdx].Close) * f.ratio)
			for _, p := range linePoints(nil, f, &c.disp, false) {
				if p.X < 1000 || p.X > float32(f.plot.Dx()-1) || p.Y < 10 || p.Y > 0.8*float32(f.plot.Dy()) || // the legend, the volume
					max(p.Y-mid, mid-p.Y) < 10 || max(p.Y-priceRow, priceRow-p.Y) < 4 {
					continue
				}
				want, side := th.Up, 0
				if p.Y > mid {
					want, side = th.Down, 1
				}
				seen[side]++
				if got := img.RGBAAt(int(p.X), int(p.Y)); !near(got, rgba(want), 60) { // it can be a corner
					t.Fatalf("inverted %v, moved %v: the line is %v at %v, want %v", inverted, part, got, p, want)
				}
			}
			x := f.plot.Dx() - 10 // right of the line, where nothing is under the base line
			for dx := range 10 {
				want := th.Bg
				if (x+dx)%10 < 2 { // dotted one pixel in five
					want = th.BaselineMiddle
				}
				for _, y := range []int{int(mid) - 1, int(mid)} {
					if got := img.RGBAAt(x+dx, y); !near(got, rgba(want), 2) {
						t.Errorf("inverted %v, moved %v: the base line's pixel (%d,%d) is %v, want %v", inverted, part, x+dx, y, got, want)
					}
				}
			}
			above := priceRow < mid // on screen
			want := th.Down
			if above != inverted {
				want = th.Up
			}
			labels[[2]bool{inverted, above}] = true
			if f.labelShows(float64(priceRow)/f.ratio, 0) {
				if got := img.RGBAAt(f.plot.Max.X+f.px(5), min(max(int(priceRow), 16), f.plot.Dy()-48)); !near(got, rgba(want), 8) {
					t.Errorf("inverted %v, price above the base line %v: the label is %v, want %v", inverted, above, got, want)
				}
			}
		}
		if min(seen[0], seen[1]) < 20 {
			t.Errorf("inverted %v: only looked at %v points", inverted, seen)
		}
	}
	if len(labels) != 4 {
		t.Errorf("only saw the price in %v", labels)
	}
}

// zoom is a scale and a bar spacing to draw a chart at.
type zoom struct {
	scale   float32
	spacing float64 // dp, 0 for the one a chart starts with
}

// zooms is the bar spacing a chart starts with and the smallest one, at 1× and 2×.
var zooms = []zoom{{1, 0}, {1, scale.MinSpacing}, {2, 0}, {2, scale.MinSpacing}}

func (z zoom) String() string {
	if z.spacing == 0 {
		return fmt.Sprintf("%g×", z.scale)
	}
	return fmt.Sprintf("%g× %g dp", z.scale, z.spacing)
}

// layout is layoutChart at z.
func (z zoom) layout(t *testing.T, c *Chart, ops *op.Ops, size image.Point) image.Point {
	t.Helper()
	px := layoutChart(t, c, ops, size, z.scale)
	if z.spacing != 0 {
		c.view.Spacing = z.spacing
		layoutChart(t, c, ops, size, z.scale)
		if c.last.view.Spacing != z.spacing {
			t.Fatalf("the bar spacing is %v, want %v", c.last.view.Spacing, z.spacing)
		}
	}
	return px
}

// The digits on the axes are centred where Chrome has them. Lightweight Charts puts the middle of a
// price's ink, comma included, on its tick or in the middle of its tag, so the digits are a little
// higher. Times on the axis have the middle of the font's em box in a fixed place, and the time tag
// the middle of the ink of "Apr0". Chrome's numbers are for Inter, read in 11 px text and enlarged to 12. As in Chrome a baseline is on a
// whole device pixel, so a label can be half a pixel off.
func TestAxisLabelsMatchTheBrowser(t *testing.T) {
	const (
		price   = -0.91 * 12 / 11 // dp from the tick or the middle of the tag to the middle of the digits
		time    = 15 - 0.69*12/11 // and from the plot's bottom edge
		timeTag = 15 - 1.07*12/11
	)
	for _, ratio := range []float32{1, 1.25, 1.5, 2} {
		t.Run(fmt.Sprintf("%g×", ratio), func(t *testing.T) {
			c := goldenChart(goldenCase{Type: Candles, Theme: Dark})
			var ops op.Ops
			size := layoutChart(t, c, &ops, goldenSize, ratio)
			img := goldentest.Render(t, &ops, size)
			f := &c.last
			r := f.ratio
			// middle is the middle row, in device pixels, of the first glyph in box, which is on an
			// otherwise plain background. An edge pixel counts for as much of it as it covers.
			middle := func(box image.Rectangle) float64 {
				bg := img.RGBAAt(box.Min.X, box.Min.Y)
				dist := func(x, y int) float64 {
					p := img.RGBAAt(x, y)
					return float64(max(absDiff(p.R, bg.R), absDiff(p.G, bg.G), absDiff(p.B, bg.B)))
				}
				full, left := 0.0, box.Max.X
				for x := box.Max.X - 1; x >= box.Min.X; x-- {
					for y := box.Min.Y; y < box.Max.Y; y++ {
						d := dist(x, y)
						if full = max(full, d); d > 60 {
							left = x
						}
					}
				}
				top, bottom := math.Inf(1), math.Inf(-1)
				for y := box.Min.Y; y < box.Max.Y; y++ {
					row := 0.0
					for x := left; x < min(box.Max.X, left+f.px(5)); x++ {
						row = max(row, dist(x, y)/full)
					}
					if row > 0.12 {
						top, bottom = min(top, float64(y+1)-row), max(bottom, float64(y)+row)
					}
				}
				return (top + bottom) / 2
			}
			check := func(name string, got, want float64) {
				t.Helper()
				if off := got - want*r; math.Abs(off) > 0.5+0.35 {
					t.Errorf("%s: the digits' middle is at %.2f px, %.2f from where Chrome has it", name, got, off)
				}
			}
			ax := f.plot.Max.X
			axis := func(y, h float64) image.Rectangle { // h dp above and below y
				return image.Rect(ax+f.px(4), f.px(y-h), ax+f.px(60), f.px(y+h))
			}
			lastY, rawVolY := f.ps.Y(c.disp.bars[f.tagIdx].Close), f.vs.Y(c.disp.bars[f.volIdx].Volume)
			// The volume's label gives way to the last price's, so it is where placeLabels puts it.
			_, volY := f.placeLabels(lastY, rawVolY, f.countdownHeight())
			n, sum := 0, 0.0
			for _, tick := range f.ticks {
				// The label with the last price has a second row below it.
				free := (tick.Y < lastY-20 || tick.Y > lastY+f.countdownHeight()+20) && math.Abs(tick.Y-volY) > 20 && math.Abs(tick.Y-f.hoverY) > 22
				if free && tick.Y > 10 && tick.Y < f.plotH-10 {
					got := middle(axis(tick.Y, 8))
					check(tick.Label, got, tick.Y+price)
					sum += got/r - tick.Y
					n++
				}
			}
			if mean := sum / float64(n); n < 8 || math.Abs(mean-price) > 0.35 {
				t.Errorf("the digits of %d ticks are %.2f dp from them on average, want %v", n, mean, price)
			}
			for name, tag := range map[string]image.Rectangle{
				"last price":      f.priceTagBox(lastY, 0, 50),
				"crosshair price": f.priceTagBox(f.hoverY, crossPadY, 50),
			} {
				mid := float64(tag.Min.Y+tag.Max.Y) / 2 / r
				check(name, middle(axis(mid, 7)), mid+price)
			}
			ay := f.plot.Max.Y
			for _, l := range f.labels {
				if x := f.px(l.X); !l.Bold && x > f.px(20) && x < ax-f.px(20) && math.Abs(l.X-f.view.X(float64(f.hover))) > 90 {
					check(l.Text, middle(image.Rect(x-f.px(16), ay+f.px(4), x+f.px(16), ay+f.px(26)))-float64(ay), time)
				}
			}
			x := f.px(f.view.X(float64(f.hover)))
			check("crosshair time", middle(image.Rect(x-f.px(59), ay+f.px(4), x-f.px(30), ay+f.px(21)))-float64(ay), timeTag)
		})
	}
}

// The last price's label has the price on the dashed price line and the countdown 14 dp under it, in every
// mode and either way up. The crosshair's label is on top.
func TestLastPriceLabelPixels(t *testing.T) {
	for _, mode := range allModes {
		for _, inverted := range []bool{false, true} {
			for _, ratio := range []float32{1, 1.5, 2} {
				t.Run(fmt.Sprintf("mode %d inverted=%v %g×", mode, inverted, ratio), func(t *testing.T) {
					c := goldenChart(goldenCase{Type: Candles, Theme: Light, Conv: scale.Conv{Mode: mode}, Inverted: inverted})
					var ops op.Ops
					size := layoutChart(t, c, &ops, goldenSize, ratio)
					draw := func(y float32) *image.RGBA { // with the pointer at y
						c.SetHover(f32.Pt(100, y))
						ops.Reset()
						c.Layout(layout.Context{Ops: &ops, Constraints: layout.Exact(size), Metric: unit.Metric{PxPerDp: ratio, PxPerSp: ratio}})
						return goldentest.Render(t, &ops, size)
					}
					f := &c.last
					img := draw(20)
					col := c.barColor(f, f.tagIdx)
					fill := color.RGBA{col.R, col.G, col.B, 255}
					row := f.priceTagBox(f.ps.Y(c.disp.bars[f.tagIdx].Close), 0, 0)
					top, h, down := row.Min.Y, row.Dy(), f.px(countdownRow)
					x := f.plot.Max.X + f.px(5) // left of the text
					for y := top - 3; y < top+h+down+3; y++ {
						if in := y >= top && y < top+h+down; near(img.RGBAAt(x, y), fill, 8) != in {
							t.Errorf("row %d is %v, the label is in %d to %d", y, img.RGBAAt(x, y), top, top+h+down)
						}
					}
					if y := (row.Min.Y + row.Max.Y) / 2; !near(img.RGBAAt(0, y), fill, 8) {
						t.Errorf("the price line isn't in row %d, the middle of the price's", y)
					}
					// The price is white, the countdown white at 75%. The text's rows are within the label's,
					// with as much room above as in the first row, give or take the comma and the rounding.
					faint := func(v uint8) uint8 { return uint8((3*255 + int(v) + 2) / 4) }
					ink := func(y0 int, text color.RGBA) (first, last int) {
						first = -1
						full := false
						for y := y0 + f.px(2); y < y0+h; y++ { // the comma above the countdown ends there
							for dx := range f.px(30) {
								p := img.RGBAAt(x+dx, y)
								full = full || near(p, text, 8)
								if int(p.G) > int(text.G)+3 {
									t.Errorf("row %d has a pixel of %v, the text is %v", y, p, text)
								}
								if int(p.G)-int(fill.G) > 3*(int(text.G)-int(fill.G))/4 {
									if last = y - y0; first < 0 {
										first = last
									}
								}
							}
						}
						if !full && ratio == 2 { // in smaller text no pixel has to be all covered
							t.Errorf("rows %d to %d have no pixel of %v", y0, y0+h, text)
						}
						return first, last
					}
					p0, _ := ink(top, color.RGBA{255, 255, 255, 255})
					c0, c1 := ink(top+down, color.RGBA{faint(fill.R), faint(fill.G), faint(fill.B), 255})
					if p0 < 2 || c0 < p0-1 || c0 > p0+f.px(2) || c1 > h-3 {
						t.Errorf("the price starts in row %d of %d, the countdown is in rows %d to %d", p0, h, c0, c1)
					}

					// The pointer on the countdown: its label covers that, and the price stays where it is.
					img = draw(float32(top + down + h/2))
					cross := f.priceTagBox(f.hoverY, crossPadY, 0)
					if got := img.RGBAAt(x, (cross.Min.Y+cross.Max.Y)/2); !near(got, color.RGBA{c.Theme.CrosshairLabel.R, c.Theme.CrosshairLabel.G, c.Theme.CrosshairLabel.B, 255}, 8) {
						t.Errorf("under the pointer the axis is %v", got)
					}
					if !near(img.RGBAAt(x, top), fill, 8) || !near(img.RGBAAt(x, cross.Min.Y-1), fill, 8) {
						t.Error("the last price's label moved away from the crosshair's")
					}
				})
			}
		}
	}
}

// The legend's rows are where TradingView has them (measurements file, sections 7 and 7.1): the title's
// text from 9 dp in a row of 24 dp that starts 4 dp down, the prices beside it, the volume's row under
// that and then the collapse button. On a narrow chart the prices are on a line of 18.5 dp under the
// title, and everything is cut off 8 dp from the plot's right edge, without an ellipsis.
func TestLegendPixels(t *testing.T) {
	for _, ratio := range []float32{1, 1.5, 2} {
		draw := func(width int) (*image.RGBA, *frame) {
			c := goldenChart(goldenCase{Type: Candles, Theme: Light})
			var ops op.Ops
			size := layoutChart(t, c, &ops, image.Pt(width, 600), ratio)
			f := &c.last
			// A bar whose prices have five digits and two decimals, as the recorded bar that this test used had: the last one.
			f.hover = slices.IndexFunc(c.disp.bars, func(b series.Candle) bool { return b.High == 36969.46 })
			if f.hover < 0 {
				t.Fatal("the fixture doesn't have the bar with these prices")
			}
			ops.Reset()
			paint.FillShape(&ops, c.Theme.Bg, clip.Rect{Max: size}.Op())
			c.legend(layout.Context{Ops: &ops, Metric: unit.Metric{PxPerDp: ratio, PxPerSp: ratio}}, f)
			return goldentest.Render(t, &ops, size), f
		}
		// ink is the box of what is darker than the collapse button's border, in rows of dp.
		ink := func(img *image.RGBA, f *frame, from, to float64) (box image.Rectangle) {
			for y := f.px(from); y < min(f.px(to), f.size.Y); y++ {
				for x := range f.size.X {
					if p := img.RGBAAt(x, y); min(p.R, p.G, p.B) < 150 {
						box = box.Union(image.Rect(x, y, x+1, y+1))
					}
				}
			}
			return box
		}
		starts := func(name string, f *frame, box image.Rectangle, x float64) {
			t.Helper()
			if d := float64(box.Min.X) - x*f.ratio; box.Empty() || d < -1 || d > 2.5*f.ratio {
				t.Errorf("%g×: %s is at %v, want it to start at %g dp", ratio, name, box, x)
			}
		}
		wide, f := draw(1000)
		main := ink(wide, f, 4, 28)
		starts("the title", f, main, 9)
		// "BTCUSDT · 1h · Binance" at 16 sp is about 170 dp wide, and the prices about 430 more.
		if w := float64(main.Dx()) / f.ratio; w < 550 || w > 680 {
			t.Errorf("%g×: the title and the prices are %g dp wide on one line", ratio, w)
		}
		starts("the volume", f, ink(wide, f, 28, 52), 9)
		starts("the collapse button's arrow", f, ink(wide, f, 55, 76), 9+1+(27-15)/2.0+3)
		if below := ink(wide, f, 76, 600); !below.Empty() {
			t.Errorf("%g×: there is something below the collapse button, at %v", ratio, below)
		}
		for _, width := range []int{300, 260} {
			img, f := draw(width)
			title, prices := ink(img, f, 4, 28), ink(img, f, 28, 46.5)
			starts("the title", f, title, 9)
			starts("the prices under the title", f, prices, 8)
			if w := float64(title.Dx()) / f.ratio; w > 180 {
				t.Errorf("%g×, %d dp wide: the title's line is %g dp wide", ratio, width, w)
			}
			starts("the volume", f, ink(img, f, 46.5, 70.5), 9)
			starts("the collapse button's arrow", f, ink(img, f, 73.5, 94.5), 9+1+(27-15)/2.0+3)
			edge := f.plot.Max.X - f.px(8)
			all := ink(img, f, 0, 600)
			if all.Max.X > edge {
				t.Errorf("%g×, %d dp wide: the legend reaches to %d, over its edge at %d", ratio, width, all.Max.X, edge)
			}
			// The close and its change are whole at 300, and the close with "…" at 260 (fitPrices).
			want := map[int]float64{300: 187, 260: 85}[width]
			if w := float64(prices.Dx()) / f.ratio; math.Abs(w-want) > 8 {
				t.Errorf("%g×, %d dp wide: the prices are %g dp wide, want about %g", ratio, width, w, want)
			}
		}
	}
}

// A value painted glyph by glyph (valueText) looks like the same text as one path: each glyph is at most
// 1/16 px from its place, which changes the pixels at its edges a little and no pixel much.
func TestValueTextIsLikeALabel(t *testing.T) {
	size := image.Pt(400, 40)
	for _, ratio := range []float32{1, 1.5, 2} {
		for _, s := range []string{"51,960.00", "−138.27 (−0.27%)", "470.82 K", "∅", "1,111.11"} {
			c := New(shaper, Dark)
			render := func(draw func(gtx layout.Context) (op.CallOp, image.Point)) (*image.RGBA, image.Point) {
				var ops op.Ops
				paint.FillShape(&ops, c.Theme.Bg, clip.Rect{Max: size}.Op())
				call, dims := draw(layout.Context{Ops: &ops, Metric: unit.Metric{PxPerDp: ratio, PxPerSp: ratio}})
				drawAt(&ops, call, image.Pt(7, 5))
				return goldentest.Render(t, &ops, size), dims
			}
			want, wantSize := render(func(gtx layout.Context) (op.CallOp, image.Point) {
				return c.text(gtx, s, 13, c.Theme.Text, font.Normal)
			})
			got, gotSize := render(func(gtx layout.Context) (op.CallOp, image.Point) {
				return c.valueText(gtx, s, 13, c.Theme.Text, font.Normal)
			})
			if gotSize != wantSize {
				t.Errorf("%q at %g×: its size is %v, a label's %v", s, ratio, gotSize, wantSize)
			}
			sum, worst, lit := 0, 0, 0
			for i := 0; i < len(want.Pix); i += 4 {
				d := int(absDiff(got.Pix[i], want.Pix[i]))
				sum, worst = sum+d, max(worst, d)
				if want.Pix[i] > 0 {
					lit++
				}
			}
			// A glyph moved by 1/16 px changes a pixel on its edge by 1/16 of full at most; two of them
			// can meet in one. A glyph a whole pixel off would change its edges by all of it.
			if lit == 0 || worst > 48 || sum > lit*8 {
				t.Errorf("%q at %g×: of %d lit pixels the worst differs by %d, all by %d together", s, ratio, lit, worst, sum)
			}
		}
	}
}

// A label of the price axis painted glyph by glyph (axisValue) looks like the same text as one path
// (axisText): every glyph starts at the 64th of a pixel that the shaper gave it.
func TestAxisValueIsLikeAxisText(t *testing.T) {
	size := image.Pt(400, 60)
	for _, ratio := range []float32{1, 1.5, 2} {
		for _, s := range []string{"51,960.00", "0.00001234", "−138.27", "470.82 K", "1,111.11", "07:59:41", "2D 11h"} {
			c := New(shaper, Dark)
			render := func(draw func(gtx layout.Context)) *image.RGBA {
				var ops op.Ops
				paint.FillShape(&ops, c.Theme.Bg, clip.Rect{Max: size}.Op())
				draw(layout.Context{Ops: &ops, Metric: unit.Metric{PxPerDp: ratio, PxPerSp: ratio}})
				return goldentest.Render(t, &ops, size)
			}
			want := render(func(gtx layout.Context) { c.axisText(gtx, s, c.Theme.Text, c.Theme.SmallWeight, 7, 31) })
			got := render(func(gtx layout.Context) { c.axisValue(gtx, s, c.Theme.Text, c.Theme.SmallWeight, 7, 31) })
			// How Gio rasterises a path depends a little on where in its texture the path is (see goldentest),
			// which is up to 7 of 255 here. A glyph an eighth of a pixel off would change its edges by 32.
			if bad, _ := goldentest.Diff(want, got, 16); bad > 0 {
				t.Errorf("%q at %g×: %d pixels differ by more than 16", s, ratio, bad)
			}
			blank := render(func(layout.Context) {})
			if ink, _ := goldentest.Diff(blank, want, 0); ink < 40 {
				t.Errorf("%q at %g×: the text has only %d pixels", s, ratio, ink)
			}
		}
	}
}

// The text has the pixels of Gio's own label, also where it is cut into more than one path.
func TestLabelPixelsAreLikeGios(t *testing.T) {
	const s = "EMA 200 of the average of high, low and close, 1 day"
	size := image.Pt(800, 60)
	for _, ratio := range []float32{1, 1.5, 2} {
		c := New(shaper, Dark)
		render := func(label func(gtx layout.Context)) *image.RGBA {
			var ops op.Ops
			paint.FillShape(&ops, c.Theme.Bg, clip.Rect{Max: size}.Op())
			at := op.Offset(image.Pt(7, 11)).Push(&ops)
			label(layout.Context{
				Ops: &ops, Constraints: layout.Constraints{Max: image.Pt(1<<20, 1<<20)},
				Metric: unit.Metric{PxPerDp: ratio, PxPerSp: ratio},
			})
			at.Pop()
			return goldentest.Render(t, &ops, size)
		}
		got := render(func(gtx layout.Context) {
			if d := c.label(gtx, gtx.Ops, s, 12, c.Theme.Accent, font.Medium); d.Size.X+7 > size.X {
				t.Fatalf("%gx: the text is %d px wide", ratio, d.Size.X)
			}
		})
		want := render(func(gtx layout.Context) {
			m := op.Record(gtx.Ops)
			paint.ColorOp{Color: c.Theme.Accent}.Add(gtx.Ops)
			fnt := c.Theme.Font
			fnt.Weight = font.Medium
			widget.Label{MaxLines: 1}.Layout(gtx, c.shaper, fnt, 12, s, m.Stop())
		})
		if bad, _ := goldentest.Diff(want, got, 0); bad > 0 {
			t.Errorf("%gx: %d pixels differ", ratio, bad)
		}
		blank := render(func(layout.Context) {})
		if ink, _ := goldentest.Diff(blank, want, 0); ink < 500 {
			t.Errorf("%gx: the text has only %d pixels", ratio, ink)
		}
	}
}

// The dot on the hovered bar has the line's colour there, with a ring of the background's that covers the
// line and the crosshair.
func TestCrosshairMarkerPixels(t *testing.T) {
	for _, typ := range []Type{Line, LineMarkers, StepLine, Area, Baseline, Kagi} {
		for _, ratio := range []float32{1, 1.5, 2} {
			t.Run(fmt.Sprintf("%s %g×", typ.ID(), ratio), func(t *testing.T) {
				c := goldenChart(goldenCase{Type: typ, Theme: Light})
				var ops op.Ops
				size := layoutChart(t, c, &ops, goldenSize, ratio)
				img := goldentest.Render(t, &ops, size)
				f := &c.last
				pt, r, ok := c.crosshairMarker(f)
				if !ok {
					t.Fatal("no marker")
				}
				col, bg := c.barColor(f, f.hover), c.Theme.Bg
				dot, ring := color.RGBA{col.R, col.G, col.B, 255}, color.RGBA{bg.R, bg.G, bg.B, 255}
				border := 2 * ratio
				dots, rings := 0, 0
				for y := int(pt.Y - 20); y < int(pt.Y+20); y++ {
					for x := int(pt.X - 20); x < int(pt.X+20); x++ {
						d := float32(math.Hypot(float64(x)+0.5-float64(pt.X), float64(y)+0.5-float64(pt.Y)))
						var want color.RGBA
						switch { // a pixel reaches up to 0.71 from its middle
						case d < r-0.75:
							want = dot
							dots++
						case d > r+0.75 && d < r+border-0.75:
							want = ring
							rings++
						default:
							continue
						}
						if got := img.RGBAAt(x, y); !near(got, want, 8) {
							t.Fatalf("pixel (%d,%d), %.2f px from the middle, is %v, want %v", x, y, d, got, want)
						}
					}
				}
				if dots < 30 || rings < 8 {
					t.Errorf("only %d pixels in the dot and %d in the ring", dots, rings)
				}
			})
		}
	}
}

// A line is drawn as pieces that overlap on the inner side of each bend, in one path (see
// strokePieces). That needs Gio to fill what more than one of them covers. If a new version of Gio
// fills by another rule, the bends get holes and this fails.
//
// A study's line has several pieces in a polygon, which covers the inner side of a sharp bend twice itself.
// The third line here is one through the closes.
func TestLinesAreSolidInBends(t *testing.T) {
	for _, typ := range []Type{Line, StepLine, Candles} {
		for _, z := range zooms {
			name := typ.ID()
			if typ == Candles {
				name = "study"
			}
			t.Run(fmt.Sprintf("%s %v", name, z), func(t *testing.T) {
				c := goldenChart(goldenCase{Type: typ, Theme: Dark})
				if typ == Candles {
					closes := make([]float64, len(c.disp.bars))
					for i, b := range c.disp.bars {
						closes[i] = b.Close
					}
					c.SetLines([]Overlay{{Label: "Close", Color: Dark.Accent, Width: 2, Values: closes}})
				}
				var ops op.Ops
				size := z.layout(t, c, &ops, goldenSize)
				f := &c.last
				ops.Reset()
				paint.FillShape(&ops, Dark.Bg, clip.Rect{Max: size}.Op())
				if typ == Candles {
					c.studyLine(&ops, f, &c.studies[0].Series[0])
					// Only pieces that are close together are one polygon (see strokePieces).
					n, pieces := len(c.batch.pieces), f.dhi-f.dlo
					t.Logf("%d polygons for %d pieces", n, pieces)
					if n == 0 || z.spacing != 0 && n*3 > pieces*2 {
						t.Fatalf("%d polygons for %d pieces", n, pieces)
					}
				} else {
					c.drawLine(&ops, f)
				}
				img := goldentest.Render(t, &ops, size)

				// How many pieces cover each of 5 × 5 points in every pixel, from corner to corner.
				w, h := f.plot.Dx(), f.plot.Dy()
				cover := make([][25]uint8, w*h)
				for _, poly := range c.batch.pieces {
					lo, hi := poly[0], poly[0]
					for _, p := range poly {
						lo, hi = f32.Pt(min(lo.X, p.X), min(lo.Y, p.Y)), f32.Pt(max(hi.X, p.X), max(hi.Y, p.Y))
					}
					for y := max(0, int(lo.Y)-1); y < min(h, int(hi.Y)+1); y++ {
						for x := max(0, int(lo.X)-1); x < min(w, int(hi.X)+1); x++ {
							for k := range 25 {
								p := f32.Pt(float32(x)+float32(k%5)/4, float32(y)+float32(k/5)/4)
								if n := winding(poly, p); n > 0 {
									cover[y*w+x][k] += uint8(n)
								} else if n < 0 {
									t.Fatalf("%v goes round %v the other way", poly, p)
								}
							}
						}
					}
				}
				want := color.RGBA{Dark.Accent.R, Dark.Accent.G, Dark.Accent.B, 255}
				bends, worst := 0, uint8(0)
				for i, n := range cover {
					if slices.Min(n[:]) == 0 || slices.Max(n[:]) < 2 { // not inside the line, or not in a bend
						continue
					}
					bends++
					x, y := i%w, i/w
					got := img.RGBAAt(x, y)
					d := max(absDiff(got.R, want.R), absDiff(got.G, want.G), absDiff(got.B, want.B))
					// A notch in the outline can go between the points. A hole is much darker.
					if worst = max(worst, d); d > 16 {
						t.Fatalf("pixel (%d,%d), which pieces cover %v times, is %v, want %v", x, y, n, got, want)
					}
				}
				t.Logf("%d pixels are inside bends, all within %d", bends, worst)
				if bends < 50 {
					t.Errorf("only %d pixels are inside bends", bends)
				}
			})
		}
	}
}

// offBlack is the dark theme on a background that isn't black, for the tests that compare how shapes are
// rasterised. Next to black, one step of 255 is a far smaller part of a pixel than elsewhere: there a
// renderer's stray coverage of a few thousandths, well away from a shape, is several steps, and more in one
// large path than in the strips the chart draws. On macOS that is up to 3 steps of blue beside the chart's
// own markers, up to 10 beside its lines, and up to 12 beside a line drawn as one path. Each test has one
// run on the dark theme itself with a bound for that.
var offBlack = func() Theme {
	tokens := theme.Dark
	tokens.Bg = theme.Hex("#131722")
	return ThemeFor(tokens)
}()

// Kagi's lines are on whole pixels: each is as wide as it should be and has no pixels of another colour
// than its own, also in the corners and where the colour changes. Of lines wider than 1 px the corners are
// rounded, so there only the pixels away from them are compared.
func TestKagiIsOnWholePixels(t *testing.T) {
	widths := map[int]bool{}
	for _, th := range []Theme{Dark, Light} {
		for _, z := range []zoom{{1, 0}, {1, 1}, {1, 1.3}, {1, 3.7}, {1, 8.75}, {1, 11.1}, {1, 14.3}, {1, 21}, {1.5, 8.75}, {2, 0}, {2, 1.1}, {2, 12.7}, {2, 30}} {
			for _, way := range []struct {
				inverted bool
				pan      float64
				flat     float64 // how much of the price range is added at both ends, which leaves steps of 0 and 1 px
			}{{false, 0, 0}, {true, 0, 0}, {false, 123.4, 0}, {false, 300, 8}} {
				t.Run(fmt.Sprintf("%s %v %v", th.Tokens.Name, z, way), func(t *testing.T) {
					c := goldenChart(goldenCase{Type: Kagi, Theme: th, Inverted: way.inverted})
					var ops op.Ops
					size := z.layout(t, c, &ops, goldenSize)
					c.Pan(way.pan)
					if way.flat > 0 {
						c.SetAutoScale(false)
						by := way.flat * (c.manual.Max - c.manual.Min)
						c.manual.Min, c.manual.Max = c.manual.Min-by, c.manual.Max+by
					}
					ops.Reset()
					c.Layout(layout.Context{Ops: &ops, Constraints: layout.Exact(size), Metric: unit.Metric{PxPerDp: z.scale, PxPerSp: z.scale}})
					f, d := &c.last, &c.disp
					ops.Reset()
					paint.FillShape(&ops, th.Bg, clip.Rect{Max: size}.Op())
					c.drawLine(&ops, f)
					img := goldentest.Render(t, &ops, size)

					w := int(seriesLineWidth(Kagi, f.view.Spacing) * f.ratio)
					widths[w] = true
					// The same with rectangles, one bar after the other, each from the close before it.
					want := image.NewRGBA(f.plot)
					draw.Draw(want, f.plot, image.NewUniform(th.Bg), image.Point{}, draw.Src)
					corner := image.NewGray(f.plot)
					col := func(i int) int { return f.px(f.view.X(float64(i))) - w/2 }
					row := func(i int) int { return f.px(f.ps.Y(d.bars[i].Close)) - w/2 }
					fill := func(x0, y0, x1, y1, i int) { // from one w × w square to another
						r := image.Rect(min(x0, x1), min(y0, y1), max(x0, x1)+w, max(y0, y1)+w)
						draw.Draw(want, r, image.NewUniform(c.barColor(f, i)), image.Point{}, draw.Src)
						for _, p := range []image.Point{{x0, y0}, {x1, y1}} {
							draw.Draw(corner, image.Rect(p.X, p.Y, p.X+w, p.Y+w), image.White, image.Point{}, draw.Src)
						}
					}
					for i := f.dlo + 1; i <= f.dhi; i++ {
						fill(col(i-1), row(i-1), col(i), row(i-1), i-1)
						fill(col(i), row(i-1), col(i), row(i), i)
					}
					lines := 0
					for y := range f.plot.Dy() {
						for x := range f.plot.Dx() {
							if w > 1 && corner.GrayAt(x, y).Y != 0 {
								continue
							}
							got, want := img.RGBAAt(x, y), want.RGBAAt(x, y)
							// The GPU is off by 0.2% or so of what is covered, which is a lot in a dark channel.
							if !near(got, want, 12) {
								t.Fatalf("%d px wide: pixel (%d,%d) is %v, want %v", w, x, y, got, want)
							}
							if want != (color.RGBA{th.Bg.R, th.Bg.G, th.Bg.B, 255}) {
								lines++
							}
						}
					}
					if lines < 1000 && way.flat == 0 {
						t.Errorf("only %d pixels of the line", lines)
					}

					// The last bar ends in the row of its price line.
					last := f.lineIdx
					if p := image.Pt(f.px(f.view.X(float64(last))), f.px(f.ps.Y(d.bars[last].Close))); w == 1 && p.In(f.plot) {
						b := c.barColor(f, last)
						if got := img.RGBAAt(p.X, p.Y); !near(got, color.RGBA{b.R, b.G, b.B, 255}, 12) {
							t.Errorf("the end of the line at %v is %v, want %v", p, got, b)
						}
					}
				})
			}
		}
	}
	for _, w := range []int{1, 2, 3, 4, 5, 6, 10} {
		if !widths[w] {
			t.Errorf("no line was %d px wide", w)
		}
	}
}

// The dots of a line with markers are in one path too and overlap when the bars are close. Inside them is
// their colour and nothing else, outside them nothing.
func TestMarkersAreSolidWhereTheyOverlap(t *testing.T) {
	type run struct {
		name  string
		theme Theme
		tol   uint8
		z     zoom
	}
	// What a renderer leaves beside a shape may be 3 steps: on the dark theme itself, and on the other
	// ground too since the prices have TradingView's margins, with which Mesa leaves one such pixel
	// (blue 37 for 34) beside a dot at 2× with bars 0.5 dp apart.
	runs := []run{{"dark 2×", Dark, 3, zoom{2, 0}}}
	for _, z := range append([]zoom{{1, 2}, {1.5, 4}, {2, 0.95}}, zooms...) {
		runs = append(runs, run{z.String(), offBlack, 3, z})
	}
	for _, r := range runs {
		z, th, tol := r.z, r.theme, r.tol
		t.Run(r.name, func(t *testing.T) {
			c := goldenChart(goldenCase{Type: LineMarkers, Theme: th})
			var ops op.Ops
			size := z.layout(t, c, &ops, goldenSize)
			f := &c.last
			ops.Reset()
			paint.FillShape(&ops, th.Bg, clip.Rect{Max: size}.Op())
			c.drawMarkers(&ops, f)
			img := goldentest.Render(t, &ops, size)

			odd := float64(f.lineWidth()%2) / 2
			r := markerRadius*f.ratio + odd
			const in, edge = 1, 2
			over := image.NewGray(f.plot)
			for _, m := range c.batch.markers {
				for y := max(0, int(float64(m.Y)-r)-2); y < min(f.plot.Dy(), int(float64(m.Y)+r)+3); y++ {
					for x := max(0, int(float64(m.X)-r)-2); x < min(f.plot.Dx(), int(float64(m.X)+r)+3); x++ {
						p := &over.Pix[over.PixOffset(x, y)]
						switch d := math.Hypot(float64(x)+0.5-float64(m.X), float64(y)+0.5-float64(m.Y)); {
						case d < r-1:
							*p |= in
						case d < r+1:
							*p |= edge
						}
					}
				}
			}
			inside := 0
			for y := range f.plot.Dy() {
				for x := range f.plot.Dx() {
					want := th.Bg
					switch kind := over.GrayAt(x, y).Y; {
					case kind&in != 0:
						want = th.Accent
						inside++
					case kind&edge != 0:
						continue
					}
					if got := img.RGBAAt(x, y); !near(got, color.RGBA{want.R, want.G, want.B, 255}, tol) {
						t.Fatalf("pixel (%d,%d) is %v, want %v", x, y, got, want)
					}
				}
			}
			if inside < 1000 {
				t.Errorf("only %d pixels are inside markers", inside)
			}
		})
	}
}

// Lines and fills in strips have the pixels of the same shape in one path, but for how exactly the GPU
// rasterises the two (see fillStrips). Where two strips meet there is no gap. Nothing is painted twice
// there either, which shows in the fills, as they are translucent.
func TestStripsDrawLikeOnePath(t *testing.T) {
	for _, typ := range []Type{Line, StepLine, Area, Baseline} {
		for _, z := range append([]zoom{{1, 2}, {1.5, 40}, {2, 0.95}}, zooms...) {
			t.Run(fmt.Sprintf("%s %v", typ.ID(), z), func(t *testing.T) {
				c := goldenChart(goldenCase{Type: typ, Theme: offBlack})
				var ops op.Ops
				size := z.layout(t, c, &ops, goldenSize)
				f, b := &c.last, &c.batch
				bands := solid(f.plot.Dy(), offBlack.Accent)
				paths := [][][]f32.Point{b.pieces} // the polygons of each path
				strips := func() { fillPieces(&ops, f, b.pieces, float32(seriesLineWidth(typ, f.view.Spacing)*f.ratio), bands) }
				if typ == Area || typ == Baseline {
					bands = b.bands
					level := float32(f.plot.Dy())
					if typ == Baseline {
						y, _ := f.middle()
						level = float32(y)
					}
					paths = nil
					for _, lines := range [][][]f32.Point{b.above, b.below} {
						var polys [][]f32.Point
						for _, pts := range lines {
							polys = append(polys, append(slices.Clone(pts), f32.Pt(pts[len(pts)-1].X, level), f32.Pt(pts[0].X, level)))
						}
						paths = append(paths, polys)
					}
					strips = func() {
						fillToLevel(&ops, f, b.above, level, bands)
						fillToLevel(&ops, f, b.below, level, bands)
					}
				}
				var imgs [2]*image.RGBA
				for i, fill := range []func(){strips, func() {
					for _, polys := range paths {
						var p clip.Path
						p.Begin(&ops)
						for _, poly := range polys {
							addPolygon(&p, poly)
						}
						shape := clip.Outline{Path: p.End()}.Op().Push(&ops)
						for _, band := range bands {
							paintBand(&ops, 0, f.plot.Dx(), band)
						}
						shape.Pop()
					}
				}} {
					ops.Reset()
					paint.FillShape(&ops, offBlack.Bg, clip.Rect{Max: size}.Op())
					fill()
					imgs[i] = goldentest.Render(t, &ops, size)
				}
				worst := 0
				for y := range f.plot.Dy() {
					for x := range f.plot.Dx() {
						got, want := imgs[0].RGBAAt(x, y), imgs[1].RGBAAt(x, y)
						d := int(max(absDiff(got.R, want.R), absDiff(got.G, want.G), absDiff(got.B, want.B)))
						if worst = max(worst, d); d > 8 {
							t.Fatalf("pixel (%d,%d), %d right of its strip's edge, is %v, in one path %v", x, y, x%stripWidth, got, want)
						}
					}
				}
				t.Logf("all pixels are within %d", worst)
			})
		}
	}
	// Once on the dark theme itself, beside the line. On macOS about one pixel in 700 there has up to 10
	// steps of blue from the strips, 3 px and more from the line, which the eye can't find on black. This
	// is the bound that keeps it so: within 12, and fewer than one pixel in 200.
	for _, typ := range []Type{Line, StepLine} {
		t.Run(typ.ID()+" dark 2×", func(t *testing.T) {
			c := goldenChart(goldenCase{Type: typ, Theme: Dark})
			var ops op.Ops
			size := zoom{2, 0}.layout(t, c, &ops, goldenSize)
			f, b := &c.last, &c.batch
			bands := solid(f.plot.Dy(), Dark.Accent)
			var imgs [2]*image.RGBA
			for i, fill := range []func(){
				func() { fillPieces(&ops, f, b.pieces, float32(seriesLineWidth(typ, f.view.Spacing)*f.ratio), bands) },
				func() {
					var p clip.Path
					p.Begin(&ops)
					for _, poly := range b.pieces {
						addPolygon(&p, poly)
					}
					shape := clip.Outline{Path: p.End()}.Op().Push(&ops)
					for _, band := range bands {
						paintBand(&ops, 0, f.plot.Dx(), band)
					}
					shape.Pop()
				},
			} {
				ops.Reset()
				paint.FillShape(&ops, Dark.Bg, clip.Rect{Max: size}.Op())
				fill()
				imgs[i] = goldentest.Render(t, &ops, size)
			}
			bg := color.RGBA{Dark.Bg.R, Dark.Bg.G, Dark.Bg.B, 255}
			away, onLine, stray := 0, 0, 0
			for y := range f.plot.Dy() {
				for x := range f.plot.Dx() {
					// Beside the line is where nothing within 2 px is more than faintly coloured: the line's
					// own antialiased edge isn't.
					beside := true
					for dy := -2; dy <= 2 && beside; dy++ {
						for dx := -2; dx <= 2 && beside; dx++ {
							beside = near(imgs[1].RGBAAt(x+dx, y+dy), bg, 16) || !image.Pt(x+dx, y+dy).In(imgs[1].Rect)
						}
					}
					if !beside {
						onLine++
						continue
					}
					away++
					if got := imgs[0].RGBAAt(x, y); got != bg {
						if stray++; !near(got, bg, 12) {
							t.Fatalf("pixel (%d,%d) beside the line is %v, in one path %v", x, y, got, imgs[1].RGBAAt(x, y))
						}
					}
				}
			}
			t.Logf("%d of %d pixels beside the line aren't the background", stray, away)
			if away < 100000 || onLine < 1000 || stray*200 > away {
				t.Errorf("%d pixels beside the line, %d of them not the background, and %d on it", away, stray, onLine)
			}
		})
	}
}

// An overlay line changes nothing more than 4 dp away from it. With clip.Stroke a long one left a
// haze of its colour in much of the plot (see strokePieces).
func TestOverlayLinesLeaveNoHaze(t *testing.T) {
	for _, th := range []Theme{Dark, Light} {
		for k, z := range slices.Concat(zooms, zooms) {
			whole := k >= len(zooms) // as one path and not in strips
			t.Run(fmt.Sprintf("%s %v batch=%v", th.Tokens.Name, z, whole), func(t *testing.T) {
				c := goldenChart(goldenCase{Type: Candles, Theme: th})
				c.BatchPaths = whole
				ema := make([]float64, len(c.disp.bars))
				for i, b := range c.disp.bars {
					ema[i] = b.Close
					if i > 0 {
						ema[i] = ema[i-1] + (b.Close-ema[i-1])/10
					}
				}
				c.SetLines([]Overlay{{Label: "EMA", Color: theme.Hex("#2962ff"), Width: 2, Values: ema}})
				var ops op.Ops
				size := z.layout(t, c, &ops, goldenSize)
				f := &c.last
				ops.Reset()
				paint.FillShape(&ops, th.Bg, clip.Rect{Max: size}.Op())
				c.studyLine(&ops, f, &c.studies[0].Series[0])
				img := goldentest.Render(t, &ops, size)

				at := func(i int) (x, y float64) { return f.view.X(float64(i)) * f.ratio, f.ps.Y(ema[i]) * f.ratio }
				plain, bars := 0, 0
				first := f.dlo // the last bar that is left of the column and what is near it
				away := 4 * f.ratio
				for x := range f.plot.Dx() {
					for first < f.dhi {
						if bx, _ := at(first + 1); bx >= float64(x)-away {
							break
						}
						first++
					}
					lo, hi := math.Inf(1), math.Inf(-1) // of the line near the column
					for i := first; i <= f.dhi; i++ {
						bx, y := at(i)
						lo, hi = min(lo, y), max(hi, y)
						if bx > float64(x+1)+away {
							break
						}
					}
					for y := range f.plot.Dy() {
						if float64(y+1) > lo-away && float64(y) < hi+away {
							continue
						}
						plain++
						if got := img.RGBAAt(x, y); got != (color.RGBA{th.Bg.R, th.Bg.G, th.Bg.B, 255}) {
							t.Fatalf("pixel (%d,%d) is %v, %.0f px from the line", x, y, got, max(lo-float64(y), float64(y)-hi))
						}
					}
				}
				for i := f.lo + 1; i < f.hi; i++ {
					x, y := at(i)
					// The pixel around a point of the line is inside it, which is at least 2 px wide, at 2×.
					if p := image.Pt(int(x), int(y)); z.scale == 2 && p.In(f.plot) {
						if bars++; !near(img.RGBAAt(p.X, p.Y), color.RGBA{0x29, 0x62, 0xff, 255}, 16) {
							t.Fatalf("pixel %v on the line is %v", p, img.RGBAAt(p.X, p.Y))
						}
					}
				}
				if plain < 50000 || z.scale == 2 && bars < 100 {
					t.Errorf("only %d pixels away from the line and %d on it", plain, bars)
				}
			})
		}
	}
}

// A bar with a price that isn't a number leaves no mark, nor does a volume that isn't one. Only the
// pixels tell: what such a price is as a whole number depends on the processor.
func TestBrokenBarsLeaveNoMark(t *testing.T) {
	const group = 5 // broken bars in a row, so that their neighbours don't reach the one in the middle
	volumes := []float64{nan, math.Inf(1), math.Inf(-1)}
	for _, typ := range []Type{Candles, HollowCandles, Bars, Columns} {
		for _, z := range append([]zoom{{1, 1}, {1.5, 2.75}, {2, 20}}, zooms...) {
			for _, batch := range []bool{true, false} {
				t.Run(fmt.Sprintf("%s %v batch=%v", typ.ID(), z, batch), func(t *testing.T) {
					c := goldenChart(goldenCase{Type: typ, Theme: Dark})
					bars := slices.Clone(c.data.Bars[len(c.data.Bars)-3000:])
					var middles []int
					last := len(bars) - 3
					for k := 0; last > group; k++ {
						all := brokenBars(bars[last])
						for i := last - group + 1; i <= last; i++ {
							x := bars[i]
							bars[i] = brokenBars(x)[k%len(all)]
							if typ == Columns { // which needs no more than the close
								bars[i].Close = volumes[k%3]
							}
							bars[i].Volume = volumes[k%3]
						}
						middles = append(middles, last-group/2)
						last -= group + 3
					}
					d := *c.data
					d.Bars = bars
					c.SetSeries(&d)
					c.BatchPaths = batch
					var ops op.Ops
					size := z.layout(t, c, &ops, goldenSize)
					ops.Reset()
					paint.FillShape(&ops, c.Theme.Bg, clip.Rect{Max: size}.Op())
					c.bodyCall.Add(&ops)
					img := goldentest.Render(t, &ops, size)

					f := &c.last
					lw, w := f.lineWidth(), f.plot.Dx()
					price := f.px(f.ps.Y(c.disp.bars[f.lineIdx].Close)) - lw/2
					lines := image.NewGray(f.plot) // the grid and the price line
					for _, r := range append(slices.Clone(c.batch.grid), rect{0, price, w, price + lw}) {
						draw.Draw(lines, image.Rect(r.x0, r.y0, r.x1, r.y1), image.White, image.Point{}, draw.Src)
					}
					checked := 0
					for _, i := range middles {
						x := f.px(f.view.X(float64(i)))
						if x < 0 || x >= f.plot.Dx() {
							continue
						}
						for y := range f.plot.Dy() {
							if lines.GrayAt(x, y).Y != 0 {
								continue
							}
							checked++
							if got := img.RGBAAt(x, y); got != (color.RGBA{c.Theme.Bg.R, c.Theme.Bg.G, c.Theme.Bg.B, 255}) {
								t.Fatalf("pixel (%d,%d) on bar %d, %+v, is %v", x, y, i, bars[i], got)
							}
						}
					}
					if checked < 2*f.plot.Dy() {
						t.Errorf("only %d pixels", checked)
					}
				})
			}
		}
	}
}

// Every O that isn't a filled rectangle has a hole and a ring around it, and every X has four arms
// with gaps between them. Neither leaves its cell.
func TestPointFigurePixels(t *testing.T) {
	for _, ratio := range []float32{1, 1.5, 2} {
		seen := 0 // spacings with X and O; at 1× the boxes are too small for them in the first view
		for _, spacing := range []float64{0, 2.5, 3, 4, 6, 8, 10, 12, 16, 20, 30, 40} {
			z := zoom{ratio, spacing}
			t.Run(z.String(), func(t *testing.T) {
				c := goldenChart(goldenCase{Type: PointFigure, Theme: Dark})
				var ops op.Ops
				size := z.layout(t, c, &ops, goldenSize)
				f := &c.last
				ops.Reset()
				paint.FillShape(&ops, c.Theme.Bg, clip.Rect{Max: size}.Op())
				c.drawPF(&ops, f)
				img := goldentest.Render(t, &ops, size)

				// cover is how much of a pixel has the colour col. Gio blends linear light.
				linear := func(v uint8) float64 { return math.Pow((float64(v)/255+0.055)/1.055, 2.4) }
				cover := func(x, y int, col color.NRGBA) float64 {
					got, bg, full := img.RGBAAt(x, y).R, c.Theme.Bg.R, col.R
					if col == c.Theme.Up {
						got, bg, full = img.RGBAAt(x, y).G, c.Theme.Bg.G, col.G
					}
					return (linear(got) - linear(bg)) / (linear(full) - linear(bg))
				}
				inCell := image.NewGray(image.Rectangle{Max: size})
				xs, os, badX, badO := 0, 0, 0, 0
				for _, cell := range c.batch.pf {
					r := image.Rect(cell.r.x0, cell.r.y0, cell.r.x1, cell.r.y1)
					draw.Draw(inCell, r, image.White, image.Point{}, draw.Src)
					if cell.fill || !r.In(f.plot) {
						continue
					}
					// The middle is one pixel, or two or four where a side is even.
					x0, x1 := (r.Min.X+r.Max.X-1)/2, (r.Min.X+r.Max.X)/2
					y0, y1 := (r.Min.Y+r.Max.Y-1)/2, (r.Min.Y+r.Max.Y)/2
					if cell.up {
						xs++
						in := int(math.Round(pfStroke(cell.r, f.ratio))) // where the arms start
						arm, gap := cover(r.Min.X+in, r.Min.Y+in, Dark.Up), cover(x0, r.Min.Y+in, Dark.Up)
						if mid := cover(x0, y0, Dark.Up); mid < 0.5 || arm < gap+0.25 {
							if badX++; badX == 1 {
								t.Errorf("the X in %v (%v) covers %.2f of its middle, %.2f of an arm and %.2f between two", r, r.Size(), mid, arm, gap)
							}
						}
						continue
					}
					os++
					hole := max(cover(x0, y0, Dark.Down), cover(x1, y0, Dark.Down), cover(x0, y1, Dark.Down), cover(x1, y1, Dark.Down))
					side := 0.0
					for x := r.Min.X; x < x0; x++ {
						side = max(side, cover(x, y0, Dark.Down))
					}
					// The stroke is at least 1 px wide. Between two pixels, as in a cell 9 px wide at 1×, it
					// covers exactly half of each, and drivers round that up or down.
					if hole > 0.15 || side < 0.5-0.02 {
						if badO++; badO == 1 {
							t.Errorf("the O in %v (%v) covers %.2f of its middle and %.2f of its side", r, r.Size(), hole, side)
						}
					}
				}
				if badX+badO > 0 {
					t.Errorf("%d of %d X and %d of %d O", badX, xs, badO, os)
				}
				for y := range f.plot.Dy() {
					for x := range f.plot.Dx() {
						if inCell.GrayAt(x, y).Y == 0 && max(math.Abs(cover(x, y, Dark.Up)), math.Abs(cover(x, y, Dark.Down))) > 0.01 {
							t.Fatalf("pixel (%d,%d) is %v and in no cell", x, y, img.RGBAAt(x, y))
						}
					}
				}
				if xs > 20 && os > 20 {
					seen++
				}
			})
		}
		if seen < 4 {
			t.Errorf("%g×: X and O at only %d spacings", ratio, seen)
		}
	}
}
