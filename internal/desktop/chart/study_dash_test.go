package chart

import (
	"math"
	"testing"

	"gioui.org/op"

	"tradecraft/internal/desktop/chart/dash"
)

// A study's line with a dash is drawn as its dashes, with gaps between them, and not as a solid line; the
// dashes follow the line's width (PR 9).
func TestADashedStudyLine(t *testing.T) {
	for _, tc := range []struct {
		name    string
		pattern func(w float64) dash.Pattern
	}{{"dashed", dash.Dashed}, {"dotted", dash.Dotted}} {
		t.Run(tc.name, func(t *testing.T) {
			st := line(rising(2000, 90))
			st.Series[0].Width = 2
			st.Series[0].Dash = tc.pattern(2)
			c, _ := studyChart(2000, st)
			f := &c.last
			var ops op.Ops
			c.studyLine(&ops, f, &c.studies[0].Series[0])
			b := &c.batch
			if len(b.pieces) != 0 || len(b.dashQuads) < 3 {
				t.Fatalf("%d solid pieces and %d dashes", len(b.pieces), len(b.dashQuads))
			}
			// The pattern's share of the path is on, and there are gaps: the dashes cover on/(on+off) of the line.
			p := tc.pattern(2 * f.ratio)
			on, off := p[0], p[1]
			path, covered := 0.0, 0.0
			for k := 1; k < len(b.line); k++ {
				path += math.Hypot(float64(b.line[k].X-b.line[k-1].X), float64(b.line[k].Y-b.line[k-1].Y))
			}
			for _, q := range b.dashQuads {
				covered += math.Hypot(q[1].X-q[0].X, q[1].Y-q[0].Y)
			}
			if got, want := covered/path, on/(on+off); math.Abs(got-want) > 0.02 {
				t.Errorf("the dashes cover %.3f of the line, want %.3f", got, want)
			}
			q0 := b.dashQuads[0]
			// As thick as the line.
			if w := math.Hypot(q0[0].X-q0[3].X, q0[0].Y-q0[3].Y); math.Abs(w-2*f.ratio) > 0.01 {
				t.Errorf("a dash is %v px thick, want %v", w, 2*f.ratio)
			}
		})
	}
	// And it is another picture than the solid line.
	solid, dashed := line(rising(2000, 90)), line(rising(2000, 90))
	dashed.Series[0].Dash = dash.Dashed(1)
	a, _ := studyChart(2000, solid)
	b, _ := studyChart(2000, dashed)
	if dump(&a.body).sum == dump(&b.body).sum {
		t.Error("a dashed line is drawn as the solid one")
	}
}

// A line is as wide as the series says, in dp.
func TestAStudyLinesWidth(t *testing.T) {
	var sums []string
	for _, w := range []float32{1, 2, 4} {
		st := line(rising(2000, 90))
		st.Series[0].Width = w
		c, _ := studyChart(2000, st)
		d := dump(&c.body)
		sums = append(sums, string(d.sum[:]))
	}
	if sums[0] == sums[1] || sums[1] == sums[2] || sums[0] == sums[2] {
		t.Error("lines of 1, 2 and 4 dp are drawn alike")
	}
	dashedAt := func(w float32) float64 {
		st := line(rising(2000, 90))
		st.Series[0].Width = w
		st.Series[0].Dash = dash.Dashed(float64(w))
		c, _ := studyChart(2000, st)
		var ops op.Ops
		c.studyLine(&ops, &c.last, &c.studies[0].Series[0])
		q := c.batch.dashQuads[0]
		return math.Hypot(q[0].X-q[3].X, q[0].Y-q[3].Y) / c.last.ratio
	}
	if a, b := dashedAt(1), dashedAt(3); math.Abs(a-1) > 0.01 || math.Abs(b-3) > 0.01 {
		t.Errorf("dashes are %v and %v dp thick, want 1 and 3", a, b)
	}
}

// A dashed line far off the price scale makes no more dashes than the pane holds: each segment is cut to the
// pane before it is split, and the phase goes on by what was cut.
func TestADashedLineFarOffTheScaleIsBounded(t *testing.T) {
	n := 40
	vals := make([]float64, n)
	for i := range vals {
		vals[i] = 100 + float64(i%2)*2e3 - 1e3 // each step is a few hundred panes high
	}
	st := line(vals)
	st.NoAutoscale = true
	st.Series[0].Dash = dash.Dotted(1)
	c, _ := studyChart(n, st)
	var ops op.Ops
	c.studyLine(&ops, &c.last, &c.studies[0].Series[0])
	h := float64(c.last.plot.Dy())
	bound := float64(n) * (h/(2*c.last.ratio) + 4) // a dot and a gap are 4 dp apart at most
	if got := len(c.batch.dashQuads); float64(got) > bound {
		t.Errorf("%d dashes for %d points on a pane %v px high, want at most %v", got, n, h, bound)
	}
}
