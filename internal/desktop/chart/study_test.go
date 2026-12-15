package chart

import (
	"image/color"
	"math"
	"slices"
	"testing"

	"gioui.org/f32"
	"gioui.org/io/input"
	"gioui.org/op"

	"tradecraft/internal/desktop/theme"
)

// studyChart is a chart of n test bars with the studies, after its first frame.
func studyChart(n int, st ...Study) (*Chart, func()) {
	c := New(shaper, Dark)
	c.SetSeries(&Data{Symbol: "TEST:X", Tf: "1h", Provider: "test", Bars: testBars(n)})
	c.SetStudies(st)
	var r input.Router
	var ops op.Ops
	frame := func() { layoutFrame(c, &r, &ops) }
	frame()
	return c, frame
}

// line is a study with one LineSeries of the values.
func line(values []float64) Study {
	return Study{ID: "i1", Name: "EMA", Series: []Series{{Kind: LineSeries, Label: "EMA", Color: theme.Hex("#2962ff"), Width: 1, Values: values}}}
}

// rising is n values from v up by 1 each.
func rising(n int, v float64) []float64 {
	vs := make([]float64, n)
	for i := range vs {
		vs[i] = v + float64(i)
	}
	return vs
}

func TestSetLinesStillDraws(t *testing.T) {
	ema := rising(2000, 90)
	blue := theme.Hex("#2962ff")
	a := testChart()
	a.SetLines([]Overlay{{Label: "EMA 21", Color: blue, Width: 2, Values: ema}})
	b := testChart()
	b.SetStudies([]Study{{Name: "EMA 21", Series: []Series{{Label: "EMA 21", Color: blue, Width: 2, Values: ema}}}})
	var r input.Router
	var ops op.Ops
	layoutFrame(a, &r, &ops)
	layoutFrame(b, &r, &ops)
	if len(a.Studies()) != 1 || a.Studies()[0].Name != "EMA 21" {
		t.Fatalf("SetLines made the studies %+v", a.Studies())
	}
	if dump(&a.body).sum != dump(&b.body).sum {
		t.Fatal("the body of SetLines isn't that of the same SetStudies")
	}
	none := testChart()
	layoutFrame(none, &r, &ops)
	if dump(&none.body).sum == dump(&a.body).sum {
		t.Fatal("the line isn't drawn")
	}
}

// A study's line is cut where a value is missing and before each break. Of 1, 2, NaN, 4, 5 with a break at
// 5 the pieces are 1 to 2, 4 and 5, of which the last two have a single point and draw nothing, as in the
// browser. With a 6 after the 5 that piece is drawn too.
func TestLineBreaksAtGapsAndBreaks(t *testing.T) {
	for _, tc := range []struct {
		values []float64
		drawn  [][2]int // the pieces that are drawn, from value to value
	}{
		{[]float64{1, 2, nan, 4, 5}, [][2]int{{0, 1}}},
		{[]float64{1, 2, nan, 4, 5, 6}, [][2]int{{0, 1}, {4, 5}}},
	} {
		st := line(tc.values)
		st.Series[0].Breaks = []bool{4: true}
		c, _ := studyChart(len(tc.values), st)
		f := &c.last
		if f.dlo != 0 || f.dhi != len(tc.values)-1 {
			t.Fatalf("bars %d to %d drawn", f.dlo, f.dhi)
		}
		var ops op.Ops
		c.studyLine(&ops, f, &c.studies[0].Series[0])
		b := &c.batch
		x := func(i float64) float32 { return float32(f.view.X(i) * f.ratio) }
		finites := 0
		for _, v := range tc.values {
			if finite(v) {
				finites++
			}
		}
		if len(b.line) != finites {
			t.Errorf("%v: %d points", tc.values, len(b.line))
		}
		// Each straight part of a line is a piece of its own, and they are in order.
		if len(b.pieces) != len(tc.drawn) {
			t.Fatalf("%v: %d straight pieces, want %d", tc.values, len(b.pieces), len(tc.drawn))
		}
		for k, p := range b.pieces {
			lo, hi := p[0].X, p[0].X
			for _, pt := range p {
				lo, hi = min(lo, pt.X), max(hi, pt.X)
			}
			from, to := x(float64(tc.drawn[k][0])), x(float64(tc.drawn[k][1]))
			if lo < from-1 || hi > to+1 {
				t.Errorf("%v: piece %d spans x %v to %v, want %v to %v", tc.values, k, lo, hi, from, to)
			}
		}
	}
}

func TestDots(t *testing.T) {
	values := []float64{nan, 95, 96, nan, 98, 99, 100, nan}
	red := theme.Hex("#f23645")
	st := Study{Name: "SAR", Series: []Series{{Kind: DotsSeries, Label: "SAR", Color: red, Values: values}}}
	c, _ := studyChart(len(values), st)
	f := &c.last
	var ops op.Ops
	c.studyDots(&ops, f, &c.studies[0].Series[0])
	var want []f32.Point
	for i, v := range values {
		if finite(v) {
			// At 2× lines are 2 px wide, so the dots are on the edge between two pixel columns.
			want = append(want, f32.Pt(float32(f.px(f.view.X(float64(i)))), float32(f.ps.Y(v)*f.ratio)))
		}
	}
	if !slices.Equal(c.batch.markers, want) {
		t.Fatalf("dots at %v, want %v", c.batch.markers, want)
	}
	// The study draws those dots, of 1.5 dp, and nothing else: no line through them.
	drawn := func(draw func(ops *op.Ops)) [32]byte {
		var o op.Ops
		draw(&o)
		return dump(&o).sum
	}
	study := drawn(func(o *op.Ops) { c.drawStudies(o, f, 0) })
	dots := func(r float64) func(o *op.Ops) {
		return func(o *op.Ops) {
			c.batch.markers = append(c.batch.markers[:0], want...)
			c.fillDots(o, f, r, red)
		}
	}
	if study != drawn(dots(dotRadius)) || study == drawn(dots(2)) || dotRadius != 1.5 {
		t.Fatal("the study isn't its dots of 1.5 dp")
	}
	c.studies[0].Series[0].Kind = LineSeries
	if drawn(func(o *op.Ops) { c.drawStudies(o, f, 0) }) == study {
		t.Fatal("a line draws what dots draw")
	}
}

// A histogram's columns rise from 0 in the colour of each value, or the series' colour where it has none,
// with the volume's columns' widths.
func TestStudyHistogram(t *testing.T) {
	up, down, plain := theme.Hex("#26a69a"), theme.Hex("#ef5350"), theme.Hex("#2962ff")
	values := []float64{-2, -1, nan, 1, 2, 3}
	st := Study{Name: "Hist", Series: []Series{{Kind: HistogramSeries, Color: plain, Values: values,
		Colors: []color.NRGBA{down, down, {}, up, up}}}}
	c, _ := studyChart(len(values), st)
	f := &c.last
	if f.ps.Min > -2 || f.ps.Max < 101 {
		t.Fatalf("the scale goes from %v to %v", f.ps.Min, f.ps.Max)
	}
	var ops op.Ops
	c.studyHistogram(&ops, f, &c.studies[0].Series[0])
	groups := c.batch.histGroups
	if len(groups) != 3 || groups[0].col != down || groups[1].col != up || groups[2].col != plain {
		t.Fatalf("groups %+v", groups)
	}
	zero := f.px(f.ps.Y(0))
	for g, want := range []int{2, 2, 1} {
		if len(groups[g].rects) != want {
			t.Errorf("%d columns in %v, want %d", len(groups[g].rects), groups[g].col, want)
		}
		for _, r := range groups[g].rects {
			if r.y0 > zero || r.y1 < zero {
				t.Errorf("column %+v doesn't reach 0 at %d", r, zero)
			}
		}
	}
}

// Values after the last bar's are drawn where bars would be, as far as the plot's right edge, and the time
// axis gets no labels for them.
func TestValuesPastTheLastBar(t *testing.T) {
	c := testChart()
	var r input.Router
	var ops op.Ops
	layoutFrame(c, &r, &ops)
	labels := slices.Clone(c.last.labels)
	n := len(c.disp.bars)
	c.SetStudies([]Study{line(constant(n+5, 100))}) // within the bars' prices, so the axis keeps its width
	layoutFrame(c, &r, &ops)
	f := &c.last
	if !slices.Equal(f.labels, labels) {
		t.Fatalf("time labels %v, were %v", f.labels, labels)
	}
	c.studyLine(&ops, f, &c.studies[0].Series[0])
	pts := c.batch.line
	if last, want := pts[len(pts)-1].X, float32(f.view.X(float64(n+4))*f.ratio); last != want || want > float32(f.plot.Dx()) {
		t.Fatalf("the line ends at x %v, want %v left of the plot's edge at %d", last, want, f.plot.Dx())
	}
	// Scrolled to the right the line goes one value past the edge, and the plot's clip cuts it there.
	c.view.RightOffset = 1
	layoutFrame(c, &r, &ops)
	f = &c.last
	_, right := f.view.Strict()
	c.studyLine(&ops, f, &c.studies[0].Series[0])
	pts = c.batch.line
	if got := pts[len(pts)-1].X; got != float32(f.view.X(float64(right+1))*f.ratio) || right+1 >= n+4 || got <= float32(f.plot.Dx()) {
		t.Fatalf("the line ends at x %v, with bar %d at the right edge %d", got, right, f.plot.Dx())
	}
}

func TestAutoscaleIncludesStudies(t *testing.T) {
	c, frame := studyChart(2000)
	plain := c.last.ps
	n := len(c.disp.bars)
	high := constant(n+5, 100)
	high[n-10] = 1000 // in view
	high[100] = 5000  // not in view
	c.SetStudies([]Study{line(high)})
	frame()
	if ps := c.last.ps; ps.Max < 1000 || ps.Max >= 5000 {
		t.Fatalf("with a study up to 1000 the scale is %v to %v; without it %v to %v", ps.Min, ps.Max, plain.Min, plain.Max)
	}
	future := constant(n+5, 100)
	future[n+3] = 2000 // in view right of the last bar
	c.SetStudies([]Study{line(future)})
	frame()
	if ps := c.last.ps; ps.Max < 2000 {
		t.Fatalf("a value right of the last bar isn't on the scale: up to %v", ps.Max)
	}
	hist := line(constant(n, 100))
	hist.Series[0].Kind = HistogramSeries
	c.SetStudies([]Study{hist})
	frame()
	if ps := c.last.ps; ps.Min > 0 {
		t.Fatalf("a histogram's 0 isn't on the scale: from %v", ps.Min)
	}
	// Without values it has no 0 either (Lightweight Charts has no range for a series without data).
	hist.Series[0].Values = nil
	c.SetStudies([]Study{hist})
	frame()
	if ps := c.last.ps; ps.Min <= 0 {
		t.Fatalf("an empty histogram put 0 on the scale: from %v", ps.Min)
	}
}

func TestNoAutoscale(t *testing.T) {
	c, frame := studyChart(2000)
	plain := c.last.ps
	st := line(constant(len(c.disp.bars), 1000))
	st.NoAutoscale = true
	c.SetStudies([]Study{st})
	frame()
	if ps := c.last.ps; ps.Min != plain.Min || ps.Max != plain.Max {
		t.Fatalf("the scale is %v to %v, without the study %v to %v", ps.Min, ps.Max, plain.Min, plain.Max)
	}
}

func TestHiddenAndFailedStudiesDrawNothing(t *testing.T) {
	none, _ := studyChart(2000)
	for _, tc := range []struct {
		name string
		edit func(s *Study)
	}{
		{"hidden", func(s *Study) { s.Hidden = true }},
		{"failed", func(s *Study) { s.Err = "Its source indicator is missing" }},
		{"pending", func(s *Study) { s.Pending = true }},
	} {
		st := line(constant(2000, 1000))
		tc.edit(&st)
		c, _ := studyChart(2000, st)
		if dump(&c.body).sum != dump(&none.body).sum || c.last.ps != none.last.ps {
			t.Errorf("a %s study is drawn, or on the scale", tc.name)
		}
		// It keeps its legend row, as on TradingView, without values.
		if rows := studyTexts(c, 1999); len(rows) != 1 || rows[0][0] != "EMA" || slices.Contains(rows[0], "1,000.00") {
			t.Errorf("a %s study's legend row is %q", tc.name, rows)
		}
	}
}

func TestSetStudiesRebuildsTheBody(t *testing.T) {
	c, frame := studyChart(2000)
	b, view := c.bodyBuilds, c.view
	c.SetStudies([]Study{line(constant(2000, 100))})
	frame()
	if c.bodyBuilds != b+1 || c.view != view {
		t.Fatalf("body built %d times, view %+v -> %+v", c.bodyBuilds-b, view, c.view)
	}
	c.SetHover(f32.Pt(400, 300))
	frame()
	if c.bodyBuilds != b+1 {
		t.Fatal("a hover built the body again")
	}
}

// Studies of SetStudies are for the bars they were computed on. A new series or a type that makes other
// bars leaves them waiting for new values; lines come with the data.
func TestStudiesWaitForNewBars(t *testing.T) {
	c, frame := studyChart(2000, line(rising(2000, 90)))
	pending := func() bool { return c.Studies()[0].Pending }
	c.SetType(Line)
	if pending() {
		t.Fatal("the same bars as a line are new ones")
	}
	c.SetType(Renko)
	if !pending() {
		t.Fatal("Renko's bricks have the candles' values")
	}
	c.SetStudies([]Study{line(rising(len(c.disp.bars), 90))})
	c.SetType(Candles)
	if !pending() {
		t.Fatal("the candles have Renko's values")
	}
	c.SetStudies([]Study{line(rising(2000, 90))})
	c.SetSeries(&Data{Symbol: "TEST:Y", Tf: "1h", Bars: testBars(500)})
	if len(c.Studies()) != 1 || !pending() {
		t.Fatalf("after a new series: %+v", c.Studies())
	}
	frame()
	if s := c.Studies(); len(s) != 1 || s[0].Series[0].Values == nil {
		t.Fatal("a frame dropped the study")
	}
	c.SetSeries(&Data{Symbol: "TEST:Y", Tf: "1h", Bars: testBars(500), Lines: []Overlay{{Label: "SMA", Values: constant(500, 100)}}})
	if s := c.Studies(); len(s) != 1 || s[0].Name != "SMA" || s[0].Pending {
		t.Fatalf("the data's lines: %+v", s)
	}
	c.SetSeries(&Data{Symbol: "TEST:Y", Tf: "1h", Bars: testBars(500)})
	if len(c.Studies()) != 0 {
		t.Fatalf("lines of the old data stayed: %+v", c.Studies())
	}
}

// A live bar leaves the studies as they are: they draw what they have until the next SetStudies.
func TestLiveBarsKeepTheStudies(t *testing.T) {
	c, frame := studyChart(2000, line(rising(2000, 90)))
	b := c.data.Bars[1999]
	b.Time += 3600
	c.AppendBar(b, []float64{1})
	frame()
	s := &c.Studies()[0]
	if s.Pending || len(s.Series[0].Values) != 2000 || !c.drawsOn(s, 0) {
		t.Fatalf("after a live bar: %+v", s)
	}
	var ops op.Ops
	c.studyLine(&ops, &c.last, &s.Series[0])
	if pts := c.batch.line; pts[len(pts)-1].X != float32(c.last.view.X(1999)*c.last.ratio) {
		t.Fatal("the line doesn't end at its last value")
	}
	// Lines get their value for the new bar.
	c.SetLines([]Overlay{{Label: "EMA", Values: rising(2001, 90)}})
	b.Time += 3600
	c.AppendBar(b, []float64{7})
	if v := c.Studies()[0].Series[0].Values; len(v) != 2002 || v[2001] != 7 {
		t.Fatalf("the line's study has %d values, the last %v", len(v), v[len(v)-1])
	}
}

// A study's legend row has each series' value at the bar, and "∅" past its values.
func TestLegendOfStudies(t *testing.T) {
	c, _ := studyChart(5, Study{Name: "BB", Series: []Series{
		{Label: "Upper", Values: []float64{1, 2, 3, 4, 5}},
		{Label: "Lower", Values: []float64{1, 2, 3}},
	}})
	checkTexts(t, "bar 4", studyTexts(c, 4), []string{"BB", "5.00", "∅"})
}

// A live bar that changes display bars before the last one, as one that changes Renko's box does, leaves
// the studies waiting for new values; one that only adds a bar keeps them. Studies computed on bars that
// were gone by the time they came are taken as Pending.
func TestLiveBarsThatMoveBarsLeaveStudiesPending(t *testing.T) {
	c, frame := typeChart(HeikinAshi, fixtureBars(t, 3000))
	c.SetStudies([]Study{line(constant(len(c.disp.bars), 45000))})
	gen := c.Generation()
	b := c.data.Bars[2999]
	b.Time += 3600
	c.AppendBar(b, nil)
	if c.Studies()[0].Pending || c.Generation() != gen {
		t.Fatal("a new Heikin Ashi bar left the studies pending")
	}

	c, frame = typeChart(Renko, fixtureBars(t, 3000))
	c.SetStudies([]Study{line(constant(len(c.disp.bars), 45000))})
	gen, box := c.Generation(), c.disp.box
	c.UpdateLastBar(c.data.Bars[2999], nil) // the same bar again: the same bricks
	if c.Studies()[0].Pending || c.Generation() != gen {
		t.Fatal("the same bricks left the studies pending")
	}
	b = c.data.Bars[2999]
	b.Time += 3600
	b.High, b.Low = b.Close*1.3, b.Close*0.7
	c.AppendBar(b, nil)
	if c.disp.box == box {
		t.Fatal("the bar didn't change the box; the test proves nothing")
	}
	if !c.Studies()[0].Pending || c.Generation() == gen {
		t.Fatal("bricks of another box have the old ones' values")
	}
	frame()
	if c.drawsOn(&c.Studies()[0], 0) {
		t.Fatal("a pending study is drawn")
	}

	stale := line(constant(len(c.disp.bars), 45000))
	stale.Generation = gen
	current := stale
	current.Generation = c.Generation()
	c.SetStudies([]Study{stale, current, line(constant(len(c.disp.bars), 45000))})
	if s := c.Studies(); !s[0].Pending || s[1].Pending || s[2].Pending {
		t.Fatalf("pending: %v %v %v, want true false false", s[0].Pending, s[1].Pending, s[2].Pending)
	}
	c.SetType(Candles)
	if !c.Studies()[1].Pending {
		t.Fatal("bricks' values stayed on candles")
	}
}

// A live bar with fewer lines than the chart has studies for doesn't fail: the studies follow the lines
// there are.
func TestLiveBarWithFewerLines(t *testing.T) {
	c, _ := studyChart(2000)
	c.SetLines([]Overlay{{Values: constant(2000, 100)}, {Values: constant(2000, 101)}})
	c.data.Lines = c.data.Lines[:1]
	b := c.data.Bars[1999]
	b.Time += 3600
	c.AppendBar(b, []float64{7})
	if v := c.Studies()[0].Series[0].Values; len(v) != 2001 || v[2000] != 7 {
		t.Fatalf("the line's study has %d values", len(v))
	}
}

// A higher timeframe's line goes through the bars without a value of their own, also when both the values beside the
// view are out of it, and is cut at the view. A bar that should have a value and hasn't still ends it.
func TestALineGoesThroughTheBarsBetweenItsValues(t *testing.T) {
	const n, after = 400, 600
	values, through := make([]float64, after), make([]bool, after)
	for i := range values {
		values[i], through[i] = nan, true
	}
	values[0], values[after-1] = 100, 160
	st := line(values)
	st.Series[0].Through = through
	c, _ := studyChart(n, st)
	f, s := &c.last, &c.studies[0].Series[0]
	lo, hi := f.studyDrawn(after)
	if lo <= 0 || hi >= after-1 {
		t.Fatalf("values %d to %d are drawn: the view doesn't lie between the two", lo, hi)
	}
	var ops op.Ops
	c.studyLine(&ops, f, s)
	y := func(i int) float32 {
		a, b := f.ps.Y(100), f.ps.Y(160)
		return float32((a + (b-a)*float64(i)/(after-1)) * f.ratio)
	}
	got := c.batch.line
	if len(got) != 2 {
		t.Fatalf("%d points, want the line's two ends", len(got))
	}
	for k, i := range []int{lo, hi} {
		x := float32(f.view.X(float64(i)) * f.ratio)
		if math.Abs(float64(got[k].X-x)) > 0.5 || math.Abs(float64(got[k].Y-y(i))) > 0.5 {
			t.Errorf("end %d is at %v, want %v,%v", k, got[k], x, y(i))
		}
	}
	if a, b := c.studySpan(f, 0, math.Inf(1), math.Inf(-1)); a != 100 || b != 160 {
		t.Errorf("the scale sees %v to %v of it", a, b)
	}
	s.Through[(lo+hi)/2] = false
	c.studyLine(&ops, f, s)
	if len(c.batch.pieces) != 0 {
		t.Errorf("a line over a bar that has no value: %d pieces", len(c.batch.pieces))
	}
}
