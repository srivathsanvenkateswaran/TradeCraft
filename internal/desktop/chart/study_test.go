package chart

import (
	"image/color"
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
	// Dots aren't a line: the body is the bars' with the dots and nothing else.
	lineToo := st
	lineToo.Series = []Series{st.Series[0], {Kind: LineSeries, Color: red, Values: values}}
	d, _ := studyChart(len(values), lineToo)
	if dump(&d.body).sum == dump(&c.body).sum {
		t.Fatal("the dots draw a line")
	}
	none, _ := studyChart(len(values))
	if dump(&none.body).sum == dump(&c.body).sum {
		t.Fatal("no dots are drawn")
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
		if rows := c.legendRows(&c.last, 1999); len(rows) != len(none.legendRows(&none.last, 1999)) {
			t.Errorf("a %s study has a legend row", tc.name)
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

// The studies' legend rows have each series' value at the bar, and none past its values.
func TestLegendOfStudies(t *testing.T) {
	c, _ := studyChart(5, Study{Name: "BB", Series: []Series{
		{Label: "Upper", Values: []float64{1, 2, 3, 4, 5}},
		{Label: "Lower", Values: []float64{1, 2, 3}},
	}})
	checkTexts(t, "bar 4", texts(c, 4)[3:], []string{"Upper", "5.00"}, []string{"Lower", "—"})
}
