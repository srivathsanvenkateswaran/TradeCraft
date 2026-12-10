package chart

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"image"
	"image/color"
	"math"
	"reflect"
	"slices"
	"testing"

	"gioui.org/f32"
	"gioui.org/io/input"
	"gioui.org/layout"
	"gioui.org/op"

	"tradecraft/internal/desktop/chart/dash"
	"tradecraft/internal/desktop/chart/scale"
	"tradecraft/internal/desktop/theme"
	"tradecraft/internal/series"
)

// closes is one hourly bar per price, opening where the one before closed.
func closes(prices ...float64) []series.Candle {
	bars := make([]series.Candle, len(prices))
	open := prices[0]
	for i, p := range prices {
		bars[i] = series.Candle{Time: int64(i) * 3600, Open: open, High: max(open, p), Low: min(open, p), Close: p, Volume: 1}
		open = p
	}
	return bars
}

// at is where the close of bar i is in f, in device pixels.
func at(f *frame, i int, price float64) f32.Point {
	return f32.Pt(float32(f.view.X(float64(i))*f.ratio), float32(f.ps.Y(price)*f.ratio))
}

func TestStepPoints(t *testing.T) {
	c, _ := typeChart(StepLine, closes(1, 2, 3))
	f := frameAt(t, c, 10, 2, 1)
	p1, p2, p3 := at(f, 0, 1), at(f, 1, 2), at(f, 2, 3)
	if p2.X-p1.X != 10 || p3.X-p2.X != 10 || !(p1.Y > p2.Y && p2.Y > p3.Y) {
		t.Fatalf("bars at %v %v %v", p1, p2, p3)
	}
	want := []f32.Point{p1, f32.Pt(p2.X, p1.Y), p2, f32.Pt(p3.X, p2.Y), p3}
	if got := linePoints(nil, f, &c.disp, true); !slices.Equal(got, want) {
		t.Errorf("step: %v, want %v", got, want)
	}
	if got := linePoints(nil, f, &c.disp, false); !slices.Equal(got, []f32.Point{p1, p2, p3}) {
		t.Errorf("line: %v, want %v", got, []f32.Point{p1, p2, p3})
	}
}

// The types' lines are 2 dp wide at any spacing, except Kagi's.
func TestSeriesLineWidth(t *testing.T) {
	for _, typ := range lineTypes {
		for _, tc := range []struct{ spacing, kagi float64 }{
			{0.5, 1}, {3, 1}, {8.75, 2}, {10.5, 3}, {14, 4}, {17, 5}, {100, 5}, // the second and third were seen on TradingView
		} {
			want := 2.0
			if typ == Kagi {
				want = tc.kagi
			}
			if got := seriesLineWidth(typ, tc.spacing); got != want {
				t.Errorf("%s, %v dp a bar: %v dp wide, want %v", typ.ID(), tc.spacing, got, want)
			}
		}
	}
	// Both directions of Kagi are drawn that wide.
	c, _ := typeChart(Kagi, fixtureBars(t, 5000))
	f := frameAt(t, c, 14, 3, 2)
	var ops op.Ops
	c.drawLine(&ops, f)
	for i, pieces := range [][][]f32.Point{c.batch.pieces, c.batch.downPieces} {
		if len(pieces) == 0 {
			t.Fatalf("direction %d isn't in view", i)
		}
		for _, p := range pieces {
			a, b := p[0], p[3] // the two sides of the line
			if w := math.Hypot(float64(a.X-b.X), float64(a.Y-b.Y)); math.Abs(w-8) > 1e-3 {
				t.Fatalf("direction %d has a piece %v px wide, want 8", i, w)
			}
		}
	}
}

// A single bar is a flat piece as wide as the bar spacing (walk-line.ts).
func TestLineOfOneBar(t *testing.T) {
	c, _ := typeChart(Line, closes(5))
	f := frameAt(t, c, 10, 2, 2)
	p := at(f, 0, 5)
	want := []f32.Point{f32.Pt(p.X-10, p.Y), f32.Pt(p.X+10, p.Y)}
	for _, step := range []bool{false, true} {
		if got := linePoints(nil, f, &c.disp, step); !slices.Equal(got, want) {
			t.Errorf("step %v: %v, want %v", step, got, want)
		}
	}
}

// walk-line.ts changes the colour after the horizontal piece: that one has the colour of the bar
// it starts from, and the vertical piece the colour of the bar it ends at.
func TestKagiSegmentColours(t *testing.T) {
	pts := []f32.Point{{X: 0, Y: 5}, {X: 10, Y: 5}, {X: 10, Y: 1}, {X: 20, Y: 1}, {X: 20, Y: 9}, {X: 30, Y: 9}, {X: 30, Y: 2}}
	for _, tc := range []struct {
		name     string
		pts      []f32.Point
		yang     []bool
		up, down [][]f32.Point
	}{
		{"each bar another colour", pts[:5], []bool{true, false, true}, [][]f32.Point{pts[0:2], pts[3:5]}, [][]f32.Point{pts[1:4]}},
		{"two of one colour", pts, []bool{false, true, true, false}, [][]f32.Point{pts[1:6]}, [][]f32.Point{pts[0:2], pts[5:7]}},
		{"one colour", pts, []bool{true, true, true, true}, [][]f32.Point{pts}, nil},
		{"one bar", pts[:2], []bool{false}, nil, [][]f32.Point{pts[:2]}},
	} {
		var b batch
		b.kagiRuns(tc.pts, tc.yang)
		if !reflect.DeepEqual(b.yang, tc.up) || !reflect.DeepEqual(b.yin, tc.down) {
			t.Errorf("%s: up %v, down %v, want %v and %v", tc.name, b.yang, b.yin, tc.up, tc.down)
		}
	}
}

func TestSplitAtBase(t *testing.T) {
	pt := f32.Pt
	for _, tc := range []struct {
		name         string
		pts          []f32.Point
		above, below [][]f32.Point
	}{
		{
			"crosses twice",
			[]f32.Point{pt(0, 10), pt(10, 50), pt(20, 10)}, // the base is 20: a quarter and three quarters of the way
			[][]f32.Point{{pt(0, 20), pt(0, 10), pt(2.5, 20)}, {pt(17.5, 20), pt(20, 10), pt(20, 20)}},
			[][]f32.Point{{pt(2.5, 20), pt(10, 50), pt(17.5, 20)}},
		},
		{
			"touches the base in a point",
			[]f32.Point{pt(0, 10), pt(10, 20), pt(20, 10)},
			[][]f32.Point{{pt(0, 20), pt(0, 10), pt(10, 20)}, {pt(10, 20), pt(20, 10), pt(20, 20)}},
			nil,
		},
		{
			"crosses in a point and then lies on the base",
			[]f32.Point{pt(0, 10), pt(10, 20), pt(20, 30), pt(30, 20), pt(40, 20)},
			[][]f32.Point{{pt(0, 20), pt(0, 10), pt(10, 20)}},
			[][]f32.Point{{pt(10, 20), pt(20, 30), pt(30, 20)}},
		},
		{"flat on the base", []f32.Point{pt(0, 20), pt(10, 20)}, nil, nil},
		{"below", []f32.Point{pt(0, 25), pt(10, 30)}, nil, [][]f32.Point{{pt(0, 20), pt(0, 25), pt(10, 30), pt(10, 20)}}},
	} {
		var b batch
		b.splitAtBase(tc.pts, 20)
		if !reflect.DeepEqual(b.above, tc.above) || !reflect.DeepEqual(b.below, tc.below) {
			t.Errorf("%s: above %v, below %v, want %v and %v", tc.name, b.above, b.below, tc.above, tc.below)
		}
	}
}

func TestColumnsFromZero(t *testing.T) {
	bars := closes(10, 14, 12, 12, -6, -2)
	c, _ := typeChart(Columns, bars)
	f := frameAt(t, c, 20, 2, 2)
	c.seriesRects(f)
	b := &c.batch
	if len(b.up) != 4 || len(b.down) != 2 {
		t.Fatalf("up %v, down %v", b.up, b.down)
	}
	zero := priceY(f, 0)
	for i, r := range slices.Concat(b.up, b.down) {
		bar := []series.Candle{bars[0], bars[1], bars[3], bars[5], bars[2], bars[4]}[i]
		y := priceY(f, bar.Close)
		// The base is a line 2 px thick around y(0), and a column ends with it.
		want := [2]int{y, zero + 1}
		if bar.Close < 0 {
			want = [2]int{zero - 1, y + 1}
		}
		if got := [2]int{r.y0, r.y1}; got != want {
			t.Errorf("close %v: rows %v, want %v", bar.Close, got, want)
		}
	}
}

// Columns are coloured by the close before, and the volume under them by close against open.
func TestColumnColours(t *testing.T) {
	bars := closes(10, 14, 12, 13)
	bars[1].Open, bars[2].Open = 15, 11 // up from 10 but below its open, and down from 14 but above its open
	c, _ := typeChart(Columns, bars)
	f := frameAt(t, c, 20, 2, 2)
	c.seriesRects(f)
	c.volume(f)
	b := &c.batch
	for _, tc := range []struct {
		name string
		rs   []rect
		want []int // the bars
	}{{"up", b.up, []int{0, 1, 3}}, {"down", b.down, []int{2}}, {"up volume", b.upVol, []int{0, 2, 3}}, {"down volume", b.downVol, []int{1}}} {
		var got []int
		for _, r := range tc.rs {
			got = append(got, f.view.IndexAt(float64(r.x0+r.x1)/2/f.ratio))
		}
		if !slices.Equal(got, tc.want) {
			t.Errorf("%s: bars %v, want %v", tc.name, got, tc.want)
		}
	}
}

// lwcColumns paints with histogram-renderer.ts's loops, one column after the other.
func lwcColumns(c *canvas, f *frame, d *display) {
	type item struct {
		left, right, rounded int
		centre               float64
	}
	ratio, barSpacing := f.ratio, f.view.Spacing
	spacing := max(1, int(math.Floor(ratio)))
	if math.Ceil(barSpacing*ratio) <= 1 {
		spacing = 0
	}
	width := mathRound(barSpacing*ratio) - spacing
	items := make([]item, f.dhi-f.dlo+1)
	for k := range items {
		x := centre(f, f.dlo+k)
		if width%2 != 0 {
			half := (width - 1) / 2
			items[k] = item{left: x - half, right: x + half}
		} else {
			half := width / 2
			items[k] = item{left: x - half, right: x + half - 1}
		}
		items[k].rounded, items[k].centre = x, f.view.X(float64(f.dlo+k))*ratio
	}
	for k := 1; k < len(items); k++ {
		cur, prev := &items[k], &items[k-1]
		if cur.left-prev.right != spacing+1 {
			if float64(prev.rounded) > prev.centre {
				prev.right = cur.left - spacing - 1
			} else {
				cur.left = prev.right + spacing + 1
			}
		}
	}
	minWidth := int(math.Ceil(barSpacing * ratio))
	for k := range items {
		cur := &items[k]
		cur.right = max(cur.right, cur.left)
		minWidth = min(minWidth, cur.right-cur.left+1)
	}
	if spacing > 0 && minWidth < 4 {
		for k := range items {
			cur := &items[k]
			if cur.right-cur.left+1 > minWidth {
				if float64(cur.rounded) > cur.centre {
					cur.right--
				} else {
					cur.left++
				}
			}
		}
	}

	tick := max(1, int(math.Floor(ratio)))
	topBase := priceY(f, 0) - tick/2
	bottomBase := topBase + tick
	for k, cur := range items {
		b := d.bars[f.dlo+k]
		col := uint8(1)
		if !d.up(f.dlo + k) {
			col = 2
		}
		y, top, bottom := priceY(f, b.Close), 0, 0
		if y <= topBase {
			top, bottom = y, bottomBase
		} else {
			top, bottom = topBase, y-tick/2+tick
		}
		c.fillRect(col, cur.left, top, cur.right-cur.left+1, bottom-top)
	}
}

func TestColumnPixelsMatchLightweightCharts(t *testing.T) {
	bars := fixtureBars(t, 3000)
	mid := bars[2800].Close
	for i := range bars { // columns on both sides of 0
		b := &bars[i]
		b.Open, b.High, b.Low, b.Close = b.Open-mid, b.High-mid, b.Low-mid, b.Close-mid
	}
	c, _ := typeChart(Columns, bars)
	for _, tc := range []struct {
		mode     scale.Mode
		inverted bool
	}{{scale.Normal, false}, {scale.Normal, true}, {scale.Log, false}, {scale.Percent, true}} {
		c.SetMode(tc.mode)
		c.SetInverted(tc.inverted)
		for _, ratio := range []float32{1, 1.25, 1.5, 2, 3} {
			for _, spacing := range []float64{0.5, 0.7, 0.9, 1, 1.3, 2, 2.2, 2.5, 3, 4.1, 5, 8, 12.3, 20} {
				for _, right := range []float64{8, -30.37} {
					f := frameAt(t, c, spacing, right, ratio)
					name := fmt.Sprintf("mode %d, inverted %v, %g dp, %g×, offset %g", tc.mode, tc.inverted, spacing, ratio, right)
					want, got := newCanvas(f), newCanvas(f)
					lwcColumns(want, f, &c.disp)
					c.seriesRects(f)
					for k, rs := range [][]rect{c.batch.up, c.batch.down} {
						path := newCanvas(f)
						for _, r := range rs {
							path.fillRect(1, r.x0, r.y0, r.x1-r.x0, r.y1-r.y0)
							got.fillRect(uint8(1+k), r.x0, r.y0, r.x1-r.x0, r.y1-r.y0)
						}
						if n, sum := bytes.Count(path.pix, []byte{1}), clippedArea(f, rs); n != sum {
							t.Fatalf("%s: the columns in path %d cover %d pixels with an area of %d: they overlap", name, k, n, sum)
						}
					}
					if i := firstDiff(want.pix, got.pix); i >= 0 {
						t.Fatalf("%s: pixel (%d,%d) is %d, Lightweight Charts' is %d", name, i%want.w, i/want.w, got.pix[i], want.pix[i])
					}
				}
			}
		}
	}
}

func firstDiff(a, b []uint8) int {
	for i := range a {
		if a[i] != b[i] {
			return i
		}
	}
	return -1
}

var lineTypes = []Type{Line, LineMarkers, StepLine, Kagi, Area, Baseline}

// A bar without a price breaks the line in two and leaves nothing in what the chart draws that
// isn't a number.
func TestLineFamilySkipsNaN(t *testing.T) {
	bars := fixtureBars(t, 300)
	c, _ := typeChart(Line, bars)
	f := frameAt(t, c, 20, 2, 2)
	gap := f.dlo + 7
	c.disp.bars[gap].Close = nan
	var runs [][2]int
	var pts []f32.Point
	eachRun(f, &c.disp, func(g *frame) {
		runs = append(runs, [2]int{g.dlo, g.dhi})
		pts = linePoints(pts, g, &c.disp, true)
	})
	if want := [][2]int{{f.dlo, gap - 1}, {gap + 1, f.dhi}}; !slices.Equal(runs, want) {
		t.Errorf("runs %v, want %v", runs, want)
	}
	for _, p := range pts {
		if p.X != p.X || p.Y != p.Y {
			t.Fatalf("a point at %v", p)
		}
	}

	for _, typ := range append(slices.Clone(lineTypes), Columns) {
		c, frame := typeChart(typ, fixtureBars(t, 5000))
		whole := len(opsData(&c.body))
		for _, edit := range []func(i int) bool{
			func(i int) bool { return i == 1 },       // one
			func(i int) bool { return i%2 == 0 },     // every other one, which leaves runs of one bar
			func(i int) bool { return i > -1000000 }, // all in view
		} {
			d := &c.disp
			d.bars = slices.Clone(d.bars)
			for i := c.last.dlo; i < c.last.dhi-1; i++ {
				if edit(i - c.last.dlo) {
					d.bars[i].Close = nan
				}
			}
			c.dataVer++
			frame()
			if !c.lastOK || math.IsNaN(c.last.ps.Min) || math.IsNaN(c.last.ps.Max) {
				t.Fatalf("%s: drawn %v, scale %v to %v", typ.ID(), c.lastOK, c.last.ps.Min, c.last.ps.Max)
			}
			if n := len(opsData(&c.body)); n < 1000 || n == whole {
				t.Errorf("%s: %d bytes of ops, %d with all bars", typ.ID(), n, whole)
			}
			if typ == Columns {
				if n := len(c.batch.up) + len(c.batch.down); n > c.last.dhi-c.last.dlo {
					t.Errorf("%d columns for bars %d..%d, not all of which have a price", n, c.last.dlo, c.last.dhi)
				}
				continue
			}
			for _, p := range slices.Concat(c.batch.line, c.batch.outline) {
				if !finite(float64(p.X)) || !finite(float64(p.Y)) {
					t.Fatalf("%s: a point at %v", typ.ID(), p)
				}
			}
			if typ == LineMarkers {
				var ops op.Ops
				c.drawMarkers(&ops, &c.last)
				for _, bits := range []uint32{0x7fc00000, 0xffc00000} { // NaN as arm64 and amd64 convert it
					if bytes.Contains(opsData(&ops), binary.LittleEndian.AppendUint32(nil, bits)) {
						t.Fatal("there is a NaN in the markers' ops")
					}
				}
			}
		}
	}
}

// opsData is the data of the ops in o, without the lists they call.
func opsData(o *op.Ops) []byte {
	return reflect.ValueOf(&o.Internal).Elem().FieldByName("data").Bytes()
}

// winding is how often poly goes round p.
func winding(poly []f32.Point, p f32.Point) int {
	n := 0
	for i, a := range poly {
		b := poly[(i+1)%len(poly)]
		if (a.Y <= p.Y) == (b.Y <= p.Y) {
			continue
		}
		if side := (b.X-a.X)*(p.Y-a.Y) - (p.X-a.X)*(b.Y-a.Y); b.Y > a.Y && side > 0 {
			n++
		} else if b.Y < a.Y && side < 0 {
			n--
		}
	}
	return n
}

// The pieces of a line cover what a canvas stroke with round joins and butt caps covers, and all go
// round it the same way, so that none cancels another.
func TestStrokePieces(t *testing.T) {
	bars := fixtureBars(t, 400)
	merged := 0 // the pieces that are in a polygon with the one before them
	for _, step := range []bool{false, true} {
		for _, spacing := range []float32{0.5, 1, 2.3, 5.47, 11} {
			for _, width := range []float32{2, 3, 4, 6} {
				var pts []f32.Point
				for i := range 20 {
					p := f32.Pt(10+float32(i)*spacing, 100+float32(bars[300+i].Close-bars[300].Close)/60)
					if step && i > 0 {
						pts = append(pts, f32.Pt(p.X, pts[len(pts)-1].Y))
					}
					pts = append(pts, p)
				}
				lo, hi := f32.Pt(1e6, 1e6), f32.Pt(-1e6, -1e6)
				for _, p := range pts {
					lo = f32.Pt(min(lo.X, p.X), min(lo.Y, p.Y))
					hi = f32.Pt(max(hi.X, p.X), max(hi.Y, p.Y))
				}
				each, _ := strokePieces(nil, nil, pts, width, 1, 0)
				for _, most := range []int{1, 3, maxContour} {
					polys, _ := strokePieces(nil, nil, pts, width, most, 1000)
					if most == 1 && len(polys) != len(pts)-1 {
						t.Fatalf("step %v, spacing %g, width %g: %d polygons for %d pieces", step, spacing, width, len(polys), len(pts)-1)
					}
					if len(polys) > len(each) || len(polys)*most < len(each) {
						t.Fatalf("step %v, spacing %g, width %g: %d polygons of at most %d pieces for %d", step, spacing, width, len(polys), most, len(each))
					}
					merged += len(each) - len(polys)
					for y := lo.Y - width; y < hi.Y+width; y += 0.37 {
						for x := lo.X - width; x < hi.X+width; x += 0.37 {
							p := f32.Pt(x, y)
							d := strokeDistance(pts, p, width)
							if in := inside(t, polys, p, most); math.Abs(d) > 0.06 && in != (d < 0) {
								t.Fatalf("step %v, spacing %g, width %g, %d in one: %v is inside is %v, its distance from the edge %.2f", step, spacing, width, most, p, in, d)
							}
						}
					}
				}
			}
		}
	}
	// Across the edge of a strip no two pieces are one polygon.
	edge := []f32.Point{{X: stripWidth - 9, Y: 5}, {X: stripWidth - 4, Y: 5}, {X: stripWidth + 4, Y: 5}, {X: stripWidth + 9, Y: 5}}
	if got, _ := strokePieces(nil, nil, edge, 2, maxContour, 1000); len(got) != 3 {
		t.Errorf("%d polygons across the edge of a strip, want 3", len(got))
	}
	if got, _ := strokePieces(nil, nil, edge[:2], 2, maxContour, 1000); len(got) != 1 {
		t.Errorf("%d polygons for a piece", len(got))
	}
	// A polygon of several pieces is narrow or flat: with half the line's width it is within near pixels.
	far := []f32.Point{{X: 10, Y: 5}, {X: 13, Y: 6}, {X: 16, Y: 5}, {X: 19, Y: 6}, {X: 22, Y: 5}, {X: 25, Y: 14}, {X: 28, Y: 23}, {X: 31, Y: 32}}
	for near, want := range map[float32]int{0: 7, 1.9: 7, 2.1: 4, 7.1: 3, 13.1: 2, 1000: 1} {
		if got, _ := strokePieces(nil, nil, far, 2, maxContour, near); len(got) != want {
			t.Errorf("%d polygons within %g px of the line, want %d", len(got), near, want)
		}
	}
	if merged < 200 {
		t.Errorf("only %d pieces are in a polygon with the one before them", merged)
	}
	// Points in the same place and flat pieces, as step lines of equal prices have.
	same := []f32.Point{{X: 11, Y: 5}, {X: 11, Y: 5}, {X: 14, Y: 5}, {X: 14, Y: 5}, {X: 19, Y: 5}, {X: 19, Y: 5}}
	for most, want := range map[int]int{1: 2, maxContour: 1} {
		got, _ := strokePieces(nil, nil, same, 2, most, 8)
		if !inside(t, got, f32.Pt(15, 5.9), most) || inside(t, got, f32.Pt(15, 6.1), most) || inside(t, got, f32.Pt(10.9, 5), most) || inside(t, got, f32.Pt(19.1, 5), most) || len(got) != want {
			t.Errorf("%d in one: pieces of a flat line: %v", most, got)
		}
		if got, _ := strokePieces(nil, nil, same[:2], 2, most, 8); len(got) != 0 {
			t.Errorf("%d in one: pieces of a point: %v", most, got)
		}
	}
}

// inside is whether p is in any of polys. None goes round it the other way, and one of a single straight
// piece goes round it once: a polygon of several pieces covers the inner side of a sharp bend twice, and more
// often where the pieces are shorter than the line is wide.
func inside(t *testing.T, polys [][]f32.Point, p f32.Point, most int) bool {
	t.Helper()
	in := false
	for _, poly := range polys {
		switch w := winding(poly, p); {
		case w == 0:
		case w == 1, w > 1 && most > 1:
			in = true
		default:
			t.Fatalf("%v goes round %v %d times", poly, p, w)
		}
	}
	return in
}

// strokeDistance is how far p is outside the stroke along pts, negative inside. At the corners it
// is only good enough for the sign.
func strokeDistance(pts []f32.Point, p f32.Point, width float32) float64 {
	best, half := math.Inf(1), float64(width)/2
	beyond := 0.0 // how far p is past the end of the piece before
	for i := 1; i < len(pts); i++ {
		a, b := pts[i-1], pts[i]
		dx, dy := float64(b.X-a.X), float64(b.Y-a.Y)
		l := math.Hypot(dx, dy)
		if l == 0 {
			continue
		}
		px, py := float64(p.X-a.X), float64(p.Y-a.Y)
		along, off := (px*dx+py*dy)/l, math.Abs(py*dx-px*dy)/l
		best = min(best, max(off-half, -along, along-l)) // the piece itself, a rectangle
		if i > 1 {                                       // the wedge between it and the one before
			best = min(best, max(math.Hypot(px, py)-half, along, -beyond))
		}
		beyond = along - l
	}
	return best
}

// The price line and the label on the price axis have the colour of the line, as series-bar-
// colorer.ts has it. For Baseline see TestBaselineIsInTheMiddle.
func TestColourOfTheLastPrice(t *testing.T) {
	bars := fixtureBars(t, 300)
	base := bars[298].Close
	for _, tc := range []struct {
		typ         Type
		open, close float64 // of the last bar, from the close before it
		want        color.NRGBA
	}{
		{Line, 500, 1, Dark.Accent},
		{LineMarkers, 500, 1, Dark.Accent},
		{StepLine, 500, -1, Dark.Accent},
		{Area, 500, -1, Dark.Accent},
		{Columns, 500, 1, Dark.Up},
		{Columns, -500, -1, Dark.Down},
	} {
		last := &bars[299]
		last.Open, last.Close = base+tc.open, base+tc.close
		c, _ := typeChart(tc.typ, bars)
		if got := c.barColor(&c.last, c.last.last); got != tc.want {
			t.Errorf("%s: %v, want %v", tc.typ.ID(), got, tc.want)
		}
	}
}

// The line types leave nothing behind from the type drawn before, and draw only what is in view.
func TestLineFamilyDrawsOnlyVisibleBars(t *testing.T) {
	for _, typ := range lineTypes {
		c, frame := typeChart(Candles, fixtureBars(t, 20000))
		c.SetType(typ)
		frame()
		c.Pan(500)
		frame()
		f, b := &c.last, &c.batch
		if n := len(b.up) + len(b.down) + len(b.upBorder) + len(b.downBorder); n != 0 {
			t.Errorf("%s: %d rectangles of candles", typ.ID(), n)
		}
		if f.dlo == 0 || f.dhi == f.last {
			t.Fatalf("%s: drawn %d..%d of %d, too near the ends", typ.ID(), f.dlo, f.dhi, f.last+1)
		}
		pts := linePoints(nil, f, &c.disp, false)
		same := func(p f32.Point, i int) bool { // Kagi's are rounded
			q := at(f, i, c.disp.bars[i].Close)
			return p == q || typ == Kagi && p == f32.Pt(float32(math.Round(float64(q.X))), float32(math.Round(float64(q.Y))))
		}
		if len(pts) != f.dhi-f.dlo+1 || !same(pts[0], f.dlo) || !same(pts[len(pts)-1], f.dhi) {
			t.Errorf("%s: %d points for bars %d..%d", typ.ID(), len(pts), f.dlo, f.dhi)
		}
	}
}

func TestNothingToDrawWithoutAPrice(t *testing.T) {
	for _, typ := range append(slices.Clone(lineTypes), Columns) {
		c, frame := typeChart(typ, fixtureBars(t, 5000))
		d := &c.disp
		d.bars = slices.Clone(d.bars)
		for i := c.last.dlo; i <= c.last.dhi; i++ {
			d.bars[i].Close = nan
		}
		c.dataVer++
		frame()
		if c.lastOK {
			t.Errorf("%s: drawn with a scale from %v to %v", typ.ID(), c.last.ps.Min, c.last.ps.Max)
		}
	}
}

// Where a yang line starts, it is drawn again over the end of the yin line before it.
func TestKagiCorner(t *testing.T) {
	for _, tc := range []struct {
		name     string
		from, to f32.Point
		dense    bool
		want     [4]dash.Pt
	}{
		{"up", f32.Pt(50, 100), f32.Pt(50, 20), false, [4]dash.Pt{{X: 48, Y: 100}, {X: 51, Y: 100}, {X: 51, Y: 98}, {X: 48, Y: 98}}},
		{"down", f32.Pt(50, 100), f32.Pt(50, 140), false, [4]dash.Pt{{X: 48, Y: 100}, {X: 51, Y: 100}, {X: 51, Y: 102}, {X: 48, Y: 102}}},
		{"short", f32.Pt(50, 100), f32.Pt(50, 99), false, [4]dash.Pt{{X: 48, Y: 100}, {X: 51, Y: 100}, {X: 51, Y: 99}, {X: 48, Y: 99}}},
		{"dense", f32.Pt(50, 100), f32.Pt(50, 20), true, [4]dash.Pt{{X: 48, Y: 100}, {X: 50, Y: 100}, {X: 50, Y: 20}, {X: 48, Y: 20}}},
	} {
		if got := kagiCorner(tc.from, tc.to, 2, 0, tc.dense); got != tc.want {
			t.Errorf("%s: %v, want %v", tc.name, got, tc.want)
		}
	}
	// Of lines that are an odd number of pixels wide and on whole ones, it is whole pixels too.
	for _, tc := range []struct {
		name  string
		width float64
		toY   float32
		want  [4]float64 // left, start, right, end
	}{
		{"1 px up", 1, 20.5, [4]float64{50, 101, 51, 100}},
		{"1 px down", 1, 140.5, [4]float64{50, 100, 51, 101}},
		{"1 px flat", 1, 100.5, [4]float64{50, 100, 51, 101}},
		{"3 px up", 3, 20.5, [4]float64{49, 101, 51, 99}},
		{"5 px, shorter than its width", 5, 101.5, [4]float64{48, 100, 51, 102}},
	} {
		q := kagiCorner(f32.Pt(50.5, 100.5), f32.Pt(50.5, tc.toY), tc.width/2, 0.5, false)
		if got := [4]float64{q[0].X, q[0].Y, q[2].X, q[2].Y}; got != tc.want {
			t.Errorf("%s: %v, want %v", tc.name, got, tc.want)
		}
	}
}

// A gradient's bands share one path in each strip, however many there are.
func TestBandsShareThePath(t *testing.T) {
	c, _ := typeChart(Area, fixtureBars(t, 5000))
	f := frameAt(t, c, 0.5, 8, 2)
	pts := linePoints(nil, f, &c.disp, false)
	size := func(bands []theme.Band) int {
		var ops op.Ops
		fillToLevel(&ops, f, [][]f32.Point{pts}, float32(f.plot.Dy()), bands)
		return len(opsData(&ops))
	}
	h, strips := f.plot.Dy(), f.plot.Dx()/stripWidth+1
	one := size(theme.GradientBands(nil, 0, float64(h), Dark.Up, Dark.Up, Dark.Bg, 0, h))
	bands := theme.GradientBands(nil, 0, float64(h), Dark.AreaTop, Dark.AreaBottom, Dark.Bg, 0, h)
	if many := size(bands); len(bands) < 4 || one < 20000 || many > one+strips*len(bands)*60 {
		t.Errorf("%d bytes with one band, %d with %d", one, many, len(bands))
	}
}

// The cached body is drawn again when a colour or the base changes that only these types use.
func TestLineFamilyBodyFollowsItsColours(t *testing.T) {
	grey := theme.Hex("#80808080")
	for _, tc := range []struct {
		name   string
		typ    Type
		change func(c *Chart)
	}{
		{"Accent", Line, func(c *Chart) { c.Theme.Accent = grey }},
		{"AreaTop", Area, func(c *Chart) { c.Theme.AreaTop = grey }},
		{"AreaBottom", Area, func(c *Chart) { c.Theme.AreaBottom = grey }},
		{"BaseTopFill1", Baseline, func(c *Chart) { c.Theme.BaseTopFill1 = grey }},
		{"BaseTopFill2", Baseline, func(c *Chart) { c.Theme.BaseTopFill2 = grey }},
		{"BaseBotFill1", Baseline, func(c *Chart) { c.Theme.BaseBotFill1 = grey }},
		{"BaseBotFill2", Baseline, func(c *Chart) { c.Theme.BaseBotFill2 = grey }},
		{"BaselineMiddle", Baseline, func(c *Chart) { c.Theme.BaselineMiddle = grey }},
		{"the base's price", Baseline, func(c *Chart) { // the last price is under it now
			c.SetAutoScale(false)
			c.manual.Min, c.manual.Max = c.manual.Min+5000, c.manual.Max+5000
		}},
	} {
		c, frame := typeChart(tc.typ, fixtureBars(t, 300))
		before, builds := dump(&c.body).sum, c.bodyBuilds
		tc.change(c)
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
}

// Baseline's base is at half the plot's height, whatever the scale is, and the line and the fills have the
// colours of the side of it that they are on. The tag and the price line go by the price there instead,
// which is another thing when the scale is inverted. The scale doesn't depend on the base.
func TestBaselineIsInTheMiddle(t *testing.T) {
	seen := map[[2]bool]int{} // by inverted and whether the last price is above the base's
	for _, mode := range allModes {
		for _, inverted := range []bool{false, true} {
			c, _ := typeChart(Baseline, fixtureBars(t, 3000))
			c.SetMode(mode)
			c.SetInverted(inverted)
			var r input.Router
			var ops op.Ops
			gtx := testContext()
			frame := func() { layoutIn(c, &r, &ops, gtx) }
			frame()
			manual := func(by float64) func() { // moves the prices by that part of the range
				return func() {
					c.SetAutoScale(false)
					by := by * (c.manual.Max - c.manual.Min)
					c.manual.Min, c.manual.Max = c.manual.Min+by, c.manual.Max+by
				}
			}
			for _, step := range []struct {
				name string
				do   func()
			}{
				{"at first", func() {}},
				{"panned", func() { c.Pan(1234) }},
				{"zoomed", func() { c.ZoomAt(300, -5) }},
				{"at the end", c.ResetView},
				{"lower prices", manual(-0.6)},
				{"higher prices", manual(1.2)},
				{"reset", c.ResetView},
				{"another height", func() { gtx.Constraints = layout.Exact(image.Pt(1600, 701)) }},
			} {
				before, builds := c.last, c.bodyBuilds
				step.do()
				frame()
				f := &c.last
				if step.name == "another height" && (f.view != before.view || f.ps.Range() != before.ps.Range() || f.plot.Dy() == before.plot.Dy() || c.bodyBuilds != builds+1) {
					t.Errorf("mode %d, inverted %v: from %d to %d px, the body was built %d times", mode, inverted, before.plot.Dy(), f.plot.Dy(), c.bodyBuilds-builds)
				}
				name := fmt.Sprintf("mode %d, inverted %v, %s", mode, inverted, step.name)
				h := f.plot.Dy()
				if y, row := f.middle(); y != float64(h)/2 || row != (h+1)/2 && row != h/2 {
					t.Fatalf("%s: the base is at %v and from row %d on, the plot is %d px high", name, y, row, h)
				}
				if y := f.ps.Y(f.middlePrice()); math.Abs(y-f.plotH/2) > 1e-6 {
					t.Errorf("%s: the base's price is at %v of %v dp", name, y, f.plotH)
				}
				for _, pts := range c.batch.above {
					for _, p := range pts {
						if float64(p.Y) > float64(h)/2 {
							t.Fatalf("%s: the upper fill has a point at %v of %d", name, p, h)
						}
					}
				}
				for _, pts := range c.batch.below {
					for _, p := range pts {
						if float64(p.Y) < float64(h)/2 {
							t.Fatalf("%s: the lower fill has a point at %v of %d", name, p, h)
						}
					}
				}
				last := c.disp.bars[f.lineIdx].Close
				over := last > f.middlePrice()
				seen[[2]bool{inverted, over}]++
				want := Dark.Down
				if over {
					want = Dark.Up
				}
				if got := c.barColor(f, f.lineIdx); got != want {
					t.Errorf("%s: the last price %v is %v, the base is at %v", name, last, got, f.middlePrice())
				}
				if above := f.ps.Y(last) < f.plotH/2; above != (over != inverted) {
					t.Errorf("%s: the last price is above the base %v, on screen %v", name, over, above)
				}
				if c.auto {
					l, _ := typeChart(Line, fixtureBars(t, 3000))
					l.SetMode(mode)
					l.SetInverted(inverted)
					l.view, l.fresh, l.axisW = c.view, false, c.axisW
					var r input.Router
					var ops op.Ops
					if layoutIn(l, &r, &ops, gtx); l.last.ps != f.ps {
						t.Errorf("%s: the scale is %v, a line's %v", name, f.ps, l.last.ps)
					}
				}
				// The cached body is what a new one draws.
				cached := dump(&c.body).sum
				c.bodyOK, c.lastOK = false, false
				if frame(); dump(&c.body).sum != cached {
					t.Errorf("%s: the cached body isn't what a new one draws", name)
				}
			}
		}
	}
	if len(seen) != 4 {
		t.Errorf("only saw %v", seen)
	}
}

// The base line is dots of 1 dp with four times as much between them, across the plot. It is centred on
// the pixel edge in the middle of the plot, so with an odd width (1× and 1.5×) its top and bottom rows are
// half covered and drawn apart from the rest.
func TestBaselineMiddleLine(t *testing.T) {
	for _, ratio := range []float32{1, 1.5, 2, 3} {
		c, _ := typeChart(Baseline, fixtureBars(t, 400))
		f := frameAt(t, c, 5, 8, ratio)
		var ops op.Ops
		c.drawLine(&ops, f)
		lw := f.lineWidth()
		edge := mathRound(f.plotH / 2 * f.ratio)
		// The rows from top to bottom-1 are whole, and so are the half rows if there are any.
		top, bottom := edge-lw/2, edge+lw/2
		var halves []int
		if lw%2 == 1 {
			halves = []int{top - 1, bottom}
		}
		dots := func(name string, got []rect, rows ...[2]int) {
			var want []rect
			for _, r := range rows {
				for x := 0; x < f.plot.Dx(); x += 5 * lw {
					want = append(want, rect{x, r[0], min(x+lw, f.plot.Dx()), r[1]})
				}
			}
			if !slices.Equal(got, want) {
				t.Errorf("%g×, %s: %d dots %v..., want %d %v...", ratio, name, len(got), got[:min(3, len(got))], len(want), want[:min(3, len(want))])
			}
		}
		if bottom > top {
			dots("whole", c.batch.middle, [2]int{top, bottom})
		} else {
			dots("whole", c.batch.middle)
		}
		var half [][2]int
		for _, y := range halves {
			half = append(half, [2]int{y, y + 1})
		}
		dots("half", c.batch.middleHalf, half...)
	}
	if Dark.BaselineMiddle != theme.Hex("#8c8c8c") || Light.BaselineMiddle != theme.Hex("#8c8c8c") {
		t.Errorf("its colour is %v and %v", Dark.BaselineMiddle, Light.BaselineMiddle)
	}
}

// The row that has the lower colours is the first whose middle isn't above the base.
func TestBaselineRow(t *testing.T) {
	for h, want := range map[int]int{100: 50, 101: 50, 572: 286, 1145: 572} {
		f := &frame{}
		f.plot.Max.Y = h
		if y, row := f.middle(); y != float64(h)/2 || row != want {
			t.Errorf("%d px: %v and row %d, want %v and %d", h, y, row, float64(h)/2, want)
		}
	}
}

// An overlay is one piece per pair of neighbours that both have a value. A value on its own isn't
// drawn, and neither is an overlay without any.
func TestOverlayLineHasGaps(t *testing.T) {
	contourPieces = 1 // a polygon for each piece
	defer func() { contourPieces = maxContour }()
	c, frame := typeChart(Candles, fixtureBars(t, 400))
	values := func(without ...int) []float64 {
		v := make([]float64, 400)
		for i := range v {
			v[i] = c.data.Bars[i].Close
		}
		for _, i := range without {
			v[i] = nan
		}
		return v
	}
	pieces := func(v []float64) int {
		c.SetLines([]Overlay{{Label: "EMA", Color: Dark.Accent, Width: 2, Values: v}})
		frame()
		return len(c.batch.pieces)
	}
	all := pieces(values())
	if want := c.last.dhi - c.last.dlo; all != want {
		t.Fatalf("%d pieces for %d bars", all, want+1)
	}
	if got := pieces(values(350)); got != all-2 {
		t.Errorf("a gap of one bar leaves %d pieces of %d", got, all)
	}
	if got := pieces(values(350, 352)); got != all-4 {
		t.Errorf("two gaps with a bar between them leave %d pieces of %d", got, all)
	}
	if got := pieces(constant(400, math.Inf(1))); got != 0 {
		t.Errorf("%d pieces without a value", got)
	}
}
