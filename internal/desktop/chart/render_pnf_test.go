package chart

import (
	"bytes"
	"fmt"
	"image"
	"math"
	"slices"
	"testing"
	"time"

	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/unit"

	"tradecraft/internal/desktop/chart/scale"
	"tradecraft/internal/desktop/theme"
	"tradecraft/internal/series"
)

// pfChart is a chart of these point & figure columns.
func pfChart(box float64, cols ...series.PFColumn) *Chart {
	c, _ := typeChart(PointFigure, closes(1, 2))
	d := &c.disp
	for i := range cols {
		cols[i].Time = int64(i) * 3600
		cols[i].Boxes = mathRound((cols[i].Hi-cols[i].Lo)/box) + 1
	}
	d.cols, d.box, d.bars, d.times = cols, box, series.PFCandles(cols), nil
	for _, b := range d.bars {
		d.times = append(d.times, b.Time)
	}
	c.setWeights(0)
	c.dataVer++
	return c
}

func TestPFCells(t *testing.T) {
	c := pfChart(1, series.PFColumn{Up: true, Lo: 10, Hi: 14})
	for _, ratio := range []float32{1, 1.5, 2} {
		f := frameAt(t, c, 20, 2, ratio)
		cells := pfCells(nil, f, &c.disp)
		if len(cells) != 5 {
			t.Fatalf("%g×: %d cells: %v", ratio, len(cells), cells)
		}
		width, _ := scale.CandleWidths(20, float64(ratio))
		x := centre(f, 0) - width/2
		for i, cell := range cells { // from the lowest price up
			r, price := cell.r, 10+float64(i)
			if want := (rect{x, priceY(f, price+0.5), x + width, priceY(f, price-0.5)}); r != want || !cell.up || cell.fill {
				t.Errorf("%g×: box %g is %+v, want %v", ratio, price, cell, want)
			}
			if i > 0 && r.y1 != cells[i-1].r.y0 {
				t.Errorf("%g×: box %g ends at %d, the one below starts at %d", ratio, price, r.y1, cells[i-1].r.y0)
			}
		}
		top := cells[4].r
		if mid, y := float64(top.y0+top.y1)/2, f.ps.Y(14)*f.ratio; math.Abs(mid-y) > 0.5 {
			t.Errorf("%g×: the top cell's middle is %v, 14 is at %v", ratio, mid, y)
		}
	}
}

func TestPFTinyCellsAreRects(t *testing.T) {
	c, _ := typeChart(PointFigure, fixtureBars(t, 50000))
	bars := len(c.disp.cols)
	f := frameAt(t, c, scale.MinSpacing, 2, 2)
	c.seriesRects(f)
	if len(c.batch.pf) == 0 || len(c.batch.pf) > bars || len(c.batch.up) == 0 || len(c.batch.down) == 0 {
		t.Fatalf("%d cells in %d and %d rectangles for %d columns", len(c.batch.pf), len(c.batch.up), len(c.batch.down), bars)
	}
	for _, cell := range c.batch.pf {
		if !cell.fill {
			t.Fatalf("%v isn't filled", cell)
		}
	}
	var ops op.Ops
	c.drawPF(&ops, f)
	if n := len(opsData(&ops)); n != 0 {
		t.Errorf("%d bytes of X and O", n)
	}

	// Boxes of 5 px are the smallest that are drawn as X and O, whatever the rows they round to.
	c = pfChart(1, series.PFColumn{Up: true, Lo: 0, Hi: 40})
	for _, tc := range []struct {
		px   float64
		fill bool
	}{{2.5, true}, {4.95, true}, {5.05, false}, {5.5, false}} {
		f = frameAt(t, c, 20, 2, 1)
		rows := float64(f.plotH*(1-scale.MarginTop-scale.MarginBottom) - 1)
		f.ps = scale.ManualPriceScale(f.plotH, scale.Range{Min: 0, Max: rows / tc.px}, scale.Conv{}, false)
		cells := pfCells(nil, f, &c.disp)
		for _, cell := range cells {
			if cell.fill != tc.fill || !tc.fill && cell.r.y1-cell.r.y0 < 5 {
				t.Errorf("%g px high boxes: cell %+v", tc.px, cell)
			}
		}
		if n := 41; tc.fill && len(cells) != 1 || !tc.fill && len(cells) != n {
			t.Errorf("%g px high boxes: %d cells", tc.px, len(cells))
		}
	}
}

// pfCells against one that goes through every box, in every mode of the price scale.
func TestPFCellsFollowThePriceScale(t *testing.T) {
	c := pfChart(2,
		series.PFColumn{Lo: -40, Hi: 60},
		series.PFColumn{Up: true, Lo: -38, Hi: 400},
		series.PFColumn{Lo: 20, Hi: 398},
		series.PFColumn{Up: true, Lo: 22, Hi: 30},
		series.PFColumn{Lo: -300, Hi: 28},
	)
	d := &c.disp
	for _, mode := range []scale.Mode{scale.Normal, scale.Log, scale.Percent, scale.Indexed} {
		for _, inverted := range []bool{false, true} {
			for _, prices := range [][2]float64{{-300, 400}, {1, 400}, {20, 60}, {-120, -5}, {-10, 10}, {100, 101}, {390, 800}, {900, 1000}} {
				for _, spacing := range []float64{0.9, 2.7, 30, 140} {
					f := frameAt(t, c, spacing, 2, 2)
					f.ps = scale.NewPriceScaleIn(f.plotH, prices[0], prices[1], 0.01, scale.Conv{Mode: mode, Base: 50}, inverted)
					width, _ := scale.CandleWidths(spacing, 2)
					var want []pfCell
					glyphs := 0
					for i := f.dlo; i <= f.dhi; i++ {
						col, x := d.cols[i], centre(f, i)-width/2
						joins := false // whether this box belongs to the filled cell before it
						for k := range col.Boxes {
							p := col.Lo + float64(k)*d.box
							y0, y1 := priceY(f, p+d.box/2), priceY(f, p-d.box/2)
							r := rect{x, min(y0, y1), x + width, max(y0, y1)}
							fill := width < 5 || math.Abs(f.ps.Y(p+d.box/2)-f.ps.Y(p-d.box/2))*f.ratio < 5
							// A filled cell that is cut off ends with a box that is at least partly in the plot.
							if y0, y1 := f.ps.Y(p+d.box/2), f.ps.Y(p-d.box/2); max(y0, y1) <= 0 || min(y0, y1) >= f.plotH || r.x1 <= 0 || r.x0 >= f.plot.Dx() {
								joins = false
								continue
							}
							if fill && joins {
								last := &want[len(want)-1].r
								last.y0, last.y1 = min(last.y0, r.y0), max(last.y1, r.y1)
								continue
							}
							want = append(want, pfCell{r, col.Up, fill})
							joins = fill
							if !fill {
								glyphs++
							}
						}
					}
					want = slices.DeleteFunc(want, func(c pfCell) bool { return c.r.y1 <= 0 || c.r.y0 >= f.plot.Dy() })
					if got := pfCells(nil, f, d); !slices.Equal(got, want) {
						t.Fatalf("mode %d, inverted %v, %v at %g dp, %d glyphs:\n got %v\nwant %v", mode, inverted, prices, spacing, glyphs, got, want)
					}
				}
			}
		}
	}
}

// A column of a million boxes costs no more than what shows of it.
func TestPFCellCountIsBounded(t *testing.T) {
	const n = 1_000_000
	c := pfChart(1, series.PFColumn{Up: true, Lo: 1, Hi: n}, series.PFColumn{Lo: 1, Hi: n - 1})
	d := &c.disp
	f := frameAt(t, c, 20, 2, 2)
	auto := f.ps
	for _, tc := range []struct {
		name     string
		ps       scale.PriceScale
		min, max int // cells of both columns
	}{
		{"all of it", auto, 2, 2},
		{"all of it, log", scale.NewPriceScaleIn(f.plotH, 1, n, 0.01, scale.Conv{Mode: scale.Log}, false), 6, 10},
		{"20 boxes", scale.ManualPriceScale(f.plotH, scale.Range{Min: 5e5, Max: 5e5 + 20}, scale.Conv{}, false), 2 * 28, 2 * 31},
		{"half a box", scale.ManualPriceScale(f.plotH, scale.Range{Min: 5e5 - 0.2, Max: 5e5 + 0.3}, scale.Conv{}, false), 2, 4},
		{"above it", scale.ManualPriceScale(f.plotH, scale.Range{Min: 2 * n, Max: 2*n + 20}, scale.Conv{}, false), 0, 0},
		{"below it", scale.ManualPriceScale(f.plotH, scale.Range{Min: -n, Max: 20 - n}, scale.Conv{}, false), 0, 0},
	} {
		f.ps = tc.ps
		cells := pfCells(nil, f, d)
		if len(cells) < tc.min || len(cells) > tc.max {
			t.Errorf("%s: %d cells, want %d to %d", tc.name, len(cells), tc.min, tc.max)
		}
		for _, cell := range cells {
			if cell.r.y1 <= 0 || cell.r.y0 >= f.plot.Dy() {
				t.Errorf("%s: %v is outside the plot", tc.name, cell)
			}
		}
	}

	// And with columns on both sides of the plot.
	c, frame := typeChart(PointFigure, fixtureBars(t, 50000))
	c.view.Spacing, c.view.RightOffset = 20, -100
	frame()
	f = &c.last
	if f.dlo == 0 || f.dhi == f.last || len(c.batch.pf) == 0 {
		t.Fatalf("%d cells, drawn %d..%d of %d", len(c.batch.pf), f.dlo, f.dhi, f.last+1)
	}
	for _, cell := range c.batch.pf {
		if cell.r.x1 <= 0 || cell.r.x0 >= f.plot.Dx() {
			t.Fatalf("%v is beside the plot", cell)
		}
	}
}

// Filled columns look as if each was painted over the one before, and the shapes in one path don't
// overlap.
func TestPFFillsDontOverlap(t *testing.T) {
	c, _ := typeChart(PointFigure, fixtureBars(t, 50000))
	for _, ratio := range []float32{1, 1.25, 1.5, 2, 3} {
		for _, spacing := range []float64{0.5, 0.6, 0.7, 0.9, 1, 1.3, 2, 2.5, 2.8, 3, 5} {
			for _, rows := range []float64{1, 12} { // how many times higher than the plot the prices are
				f := frameAt(t, c, spacing, 2, ratio)
				f.ps.Max = f.ps.Min + (f.ps.Max-f.ps.Min)*rows
				name := fmt.Sprintf("%g dp, %g×, prices %g", spacing, ratio, rows)
				c.seriesRects(f)
				want, got := newCanvas(f), newCanvas(f)
				for _, cell := range pfCells(nil, f, &c.disp) {
					if r := cell.r; cell.fill {
						want.fillRect(map[bool]uint8{true: 1, false: 2}[cell.up], r.x0, r.y0, r.x1-r.x0, r.y1-r.y0)
					}
				}
				for k, rs := range [][]rect{c.batch.up, c.batch.down} {
					path := newCanvas(f)
					for _, r := range rs {
						path.fillRect(1, r.x0, r.y0, r.x1-r.x0, r.y1-r.y0)
						got.fillRect(uint8(1+k), r.x0, r.y0, r.x1-r.x0, r.y1-r.y0)
					}
					if n, sum := bytes.Count(path.pix, []byte{1}), clippedArea(f, rs); n != sum {
						t.Fatalf("%s: path %d covers %d pixels with an area of %d", name, k, n, sum)
					}
				}
				if i := firstDiff(want.pix, got.pix); i >= 0 {
					t.Fatalf("%s: pixel (%d,%d) is %d, want %d", name, i%want.w, i/want.w, got.pix[i], want.pix[i])
				}
			}
		}
	}
}

// The strokes are a pixel per dp, rounded, and a fifth of the cell where it is too small for that.
func TestPFStrokeWidth(t *testing.T) {
	for _, tc := range []struct {
		w, h  int
		ratio float64
		want  float64
	}{
		{10, 20, 1, 1}, {10, 20, 1.25, 1}, {10, 20, 1.5, 2}, {10, 20, 2, 2}, {10, 20, 0.4, 1},
		{5, 5, 1, 1}, {5, 5, 2, 1}, {6, 20, 2, 1.2}, {20, 6, 1.5, 1.2}, {10, 10, 2, 2}, {20, 12, 3, 2.4},
	} {
		if got := pfStroke(rect{7, 9, 7 + tc.w, 9 + tc.h}, tc.ratio); got != tc.want {
			t.Errorf("%d×%d at %g×: %v, want %v", tc.w, tc.h, tc.ratio, got, tc.want)
		}
	}
}

// Changing to point & figure and back leaves nothing of the other type, and the cached body follows
// its colours and data.
func TestPFBodyFollowsItsColours(t *testing.T) {
	c, frame := typeChart(Candles, fixtureBars(t, 5000))
	c.SetType(PointFigure)
	frame()
	if n := len(c.batch.up) + len(c.batch.down) + len(c.batch.upBorder) + len(c.batch.downBorder); n != 0 {
		t.Errorf("%d rectangles next to the X and O", n)
	}
	for _, tc := range []struct {
		name   string
		change func()
	}{
		{"Up", func() { c.Theme.Up = theme.Hex("#808080") }},
		{"Down", func() { c.Theme.Down = theme.Hex("#818181") }},
		{"a new column", func() {
			b := c.data.Bars[len(c.data.Bars)-1]
			b.Time, b.Close = b.Time+3600, b.Close+20*c.disp.box
			c.AppendBar(b, nil)
		}},
	} {
		before, builds := dump(&c.body).sum, c.bodyBuilds
		tc.change()
		frame()
		after := dump(&c.body).sum
		if c.bodyBuilds != builds+1 || after == before {
			t.Errorf("%s: the body was built %d times, changed is %v", tc.name, c.bodyBuilds-builds, after != before)
		}
		c.bodyOK, c.lastOK = false, false
		frame()
		if dump(&c.body).sum != after {
			t.Errorf("%s: the cached body isn't what a new one draws", tc.name)
		}
	}
	c.SetType(Candles)
	frame()
	var ops op.Ops
	c.drawPF(&ops, &c.last)
	if n := len(opsData(&ops)); n != 0 {
		t.Errorf("%d bytes of X and O on candles", n)
	}
}

// With more X and O in view than are drawn in time, all boxes are filled, and each column is one cell again.
func TestPFManyCellsAreFilled(t *testing.T) {
	const n = 400
	boxes := pfMaxDrawn / n
	for _, more := range []int{0, 1} {
		cols := make([]series.PFColumn, n)
		for i := range cols {
			cols[i] = series.PFColumn{Up: i%2 == 0, Lo: 1, Hi: float64(boxes)}
		}
		cols[0].Hi += float64(more)
		c := pfChart(1, cols...)
		gtx := benchContext()
		c.Layout(gtx)
		c.view.Spacing, c.view.RightOffset = 2.5, 0
		gtx.Ops.Reset()
		c.Layout(gtx)
		drawn, filled := 0, 0
		for _, cell := range c.batch.pf {
			if cell.fill {
				filled++
			} else {
				drawn++
			}
		}
		if more == 0 && (drawn != pfMaxDrawn || filled != 0) {
			t.Errorf("at the limit: %d X and O and %d filled cells, want %d and 0", drawn, filled, pfMaxDrawn)
		}
		if more == 1 && (drawn != 0 || filled != n) {
			t.Errorf("over the limit: %d X and O and %d filled cells, want 0 and %d", drawn, filled, n)
		}
	}
}

// benchContext is a window of 1440 by 800 dp at 2×.
func benchContext() layout.Context {
	return layout.Context{
		Ops: new(op.Ops), Constraints: layout.Exact(image.Pt(2880, 1600)),
		Metric: unit.Metric{PxPerDp: 2, PxPerSp: 2}, Now: time.Unix(0, 0),
	}
}

// BenchmarkPointFigure builds the body with the whole fixture in view, and with boxes two thirds of
// the size, which is nearly as small as they can get before they are filled.
func BenchmarkPointFigure(b *testing.B) {
	for _, part := range []float64{1, 1.5} {
		for _, spacing := range []float64{2, 2.5, 3, 6} {
			c, _ := typeChart(PointFigure, fixtureBars(b, 50000))
			if part > 1 {
				cols, box := series.PointFigure(c.data.Bars, c.disp.box/part, pfReversal)
				c = pfChart(box, cols...)
			}
			c.view.Spacing, c.view.RightOffset = spacing, 8
			gtx := benchContext()
			c.Layout(gtx)
			b.Run(fmt.Sprintf("box 1÷%g, %g dp, %d cells", part, spacing, len(c.batch.pf)), func(b *testing.B) {
				for range b.N {
					c.bodyOK, c.lastOK = false, false
					gtx.Ops.Reset()
					c.Layout(gtx)
				}
			})
		}
	}
}
