package chart

import (
	"bytes"
	"fmt"
	"image"
	"image/color"
	"math"
	"slices"
	"testing"

	"gioui.org/io/input"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/unit"

	"tradecraft/internal/desktop/chart/scale"
	"tradecraft/internal/series"
)

// frameAt is c's frame with a bar spacing in dp, right bars of space after the last bar and
// ratio device pixels per dp.
func frameAt(t *testing.T, c *Chart, spacing, right float64, ratio float32) *frame {
	t.Helper()
	c.view.Spacing, c.view.RightOffset = spacing, right
	gtx := c.gtx()
	gtx.Constraints = layout.Exact(image.Pt(700, 400))
	gtx.Metric = unit.Metric{PxPerDp: ratio, PxPerSp: ratio}
	f, ok := c.compute(gtx)
	if !ok || f.view.Spacing != spacing {
		t.Fatalf("frame %v with spacing %v, want %v", ok, f.view.Spacing, spacing)
	}
	return &f
}

// mathRound is JavaScript's Math.round, which rounds halves up below zero too.
func mathRound(v float64) int { return int(math.Floor(v + 0.5)) }

// centre is the device pixel column of bar i.
func centre(f *frame, i int) int { return mathRound(f.view.X(float64(i)) * f.ratio) }

// priceY is the device pixel row of a price.
func priceY(f *frame, p float64) int { return mathRound(f.ps.Y(p) * f.ratio) }

func area(rs []rect) int {
	n := 0
	for _, r := range rs {
		n += (r.x1 - r.x0) * (r.y1 - r.y0)
	}
	return n
}

// overlaps is the first two rectangles that share a pixel.
func overlaps(rs []rect) (a, b rect, found bool) {
	for i, a := range rs {
		for _, b := range rs[i+1:] {
			if max(a.x0, b.x0) < min(a.x1, b.x1) && max(a.y0, b.y0) < min(a.y1, b.y1) {
				return a, b, true
			}
		}
	}
	return rect{}, rect{}, false
}

func TestHollowRectsDontOverlap(t *testing.T) {
	rs := hollowRects(nil, rect{0, 0, 10, 20}, 1)
	if len(rs) != 4 {
		t.Fatalf("%d rects: %v", len(rs), rs)
	}
	if a, b, found := overlaps(rs); found {
		t.Fatalf("%v overlaps %v", a, b)
	}
	inner := rect{1, 1, 9, 19}
	for _, r := range rs {
		if r.x0 < 0 || r.y0 < 0 || r.x1 > 10 || r.y1 > 20 {
			t.Errorf("%v is outside the body", r)
		}
		if _, _, found := overlaps([]rect{r, inner}); found {
			t.Errorf("%v is inside the frame", r)
		}
	}
	if got, want := area(rs), 10*20-8*18; got != want { // disjoint, in the frame and as large as it
		t.Errorf("they cover %d pixels, the frame has %d", got, want)
	}

	for _, tc := range []struct {
		name string
		body rect
		bw   int
		want []rect
	}{
		{"the sides meet", rect{5, 5, 9, 30}, 2, []rect{{5, 5, 9, 30}}},
		{"top and bottom meet", rect{0, 5, 10, 8}, 2, []rect{{0, 5, 10, 8}}},
		// fillRectInnerBorder draws the top and the bottom edge bw thick whatever the height is.
		{"lower than the border", rect{0, 5, 10, 6}, 2, []rect{{0, 5, 2, 6}, {2, 4, 8, 7}, {8, 5, 10, 6}}},
	} {
		if got := hollowRects(nil, tc.body, tc.bw); !slices.Equal(got, tc.want) {
			t.Errorf("%s: %v, want %v", tc.name, got, tc.want)
		}
	}
}

// Close against open says whether a body is filled, close against the previous close which
// colour it has. The bars have no wicks, so up and down hold nothing but the fills.
func TestHollowCandleKinds(t *testing.T) {
	oc := [][2]float64{
		{10, 12}, // hollow, up
		{8, 10},  // hollow, down
		{13, 11}, // filled, up
		{10, 8},  // filled, down
	}
	bars := make([]series.Candle, len(oc))
	for i, p := range oc {
		bars[i] = series.Candle{Time: int64(i) * 3600, Open: p[0], High: max(p[0], p[1]), Low: min(p[0], p[1]), Close: p[1]}
	}
	c, _ := typeChart(HollowCandles, bars)
	f := frameAt(t, c, 20, 2, 2)
	c.candleRects(f, true, true, true)
	width, _ := scale.CandleWidths(20, 2)
	// bodyOf is bar i's body without bw pixels on each side.
	bodyOf := func(i, bw int) rect {
		x := centre(f, i) - width/2
		return rect{x + bw, priceY(f, bars[i].High) + bw, x + width - bw, priceY(f, bars[i].Low) + 1 - bw}
	}
	b := &c.batch
	for _, tc := range []struct {
		name      string
		got, want []rect
	}{
		{"up fill", b.up, []rect{bodyOf(2, 2)}},
		{"down fill", b.down, []rect{bodyOf(3, 2)}},
		{"up border", b.upBorder, hollowRects(hollowRects(nil, bodyOf(0, 0), 2), bodyOf(2, 0), 2)},
		{"down border", b.downBorder, hollowRects(hollowRects(nil, bodyOf(1, 0), 2), bodyOf(3, 0), 2)},
	} {
		if !slices.Equal(tc.got, tc.want) {
			t.Errorf("%s: %v, want %v", tc.name, tc.got, tc.want)
		}
	}
}

// Each rectangle costs time in every frame that pans, so a candle whose wick is as wide as its body is one
// and not three.
func TestThinCandlesAreOneRectangle(t *testing.T) {
	c, _ := typeChart(Candles, []series.Candle{
		{Time: 0, Open: 10, High: 20, Low: 5, Close: 15},
		{Time: 3600, Open: 15, High: 20, Low: 5, Close: 10},
		{Time: 7200, Open: 10, High: 15, Low: 5, Close: 15}, // a wick on one side
	})
	f := frameAt(t, c, 1, 2, 2)
	if body, wick := scale.CandleWidths(1, 2); body != 2 || wick != 2 {
		t.Fatalf("body %d px, wick %d px, want 2 for both", body, wick)
	}
	c.seriesRects(f)
	of := func(i int, high, low float64) rect {
		x := centre(f, i)
		return rect{x - 1, priceY(f, high), x + 1, priceY(f, low) + 1}
	}
	if want := []rect{of(0, 20, 5), of(2, 15, 5)}; !slices.Equal(c.batch.up, want) {
		t.Errorf("up %v, want %v", c.batch.up, want)
	}
	if want := []rect{of(1, 20, 5)}; !slices.Equal(c.batch.down, want) {
		t.Errorf("down %v, want %v", c.batch.down, want)
	}
}

func TestBarsTicks(t *testing.T) {
	c, _ := typeChart(Bars, []series.Candle{
		{Time: 0, Open: 10, High: 20, Low: 5, Close: 15},
		{Time: 3600, Open: 20, High: 20, Low: 5, Close: 5}, // both ticks at the ends of the bar
	})
	f := frameAt(t, c, 12, 2, 2)
	c.ohlcBarRects(f)
	y := func(p float64) int { return priceY(f, p) }
	// barWidth is floor(12·0.3·2) = 7, made even like the 2 px line: 6. The ticks reach
	// ceil(6·1.5) = 9 px from the centre.
	x := centre(f, 0)
	if want := []rect{
		{x - 9, y(10) - 1, x - 1, y(10) + 1},
		{x - 1, y(20) - 1, x + 1, y(5) + 1},
		{x + 1, y(15) - 1, x + 10, y(15) + 1},
	}; !slices.Equal(c.batch.up, want) {
		t.Errorf("up bar %v, want %v", c.batch.up, want)
	}
	x = centre(f, 1)
	if want := []rect{
		{x - 9, y(20) - 1, x - 1, y(20) + 1},
		{x - 1, y(20) - 1, x + 1, y(5) + 1},
		{x + 1, y(5) - 1, x + 10, y(5) + 1},
	}; !slices.Equal(c.batch.down, want) {
		t.Errorf("down bar %v, want %v", c.batch.down, want)
	}

	f = frameAt(t, c, 2.9, 2, 2) // under floor(1.5·2) dp there are no ticks
	c.ohlcBarRects(f)
	if n := len(c.batch.up) + len(c.batch.down); n != 2 {
		t.Errorf("%d rects for two bars at 2.9 dp, want no ticks", n)
	}
}

var ohlcTypes = []Type{Candles, HollowCandles, Bars, HeikinAshi, Renko, LineBreak, RangeBars}

func TestOHLCFamilyDrawsOnlyVisibleBars(t *testing.T) {
	for _, typ := range ohlcTypes {
		c, frame := typeChart(typ, fixtureBars(t, 20000))
		c.Pan(500) // bars on both sides of the plot
		frame()
		f, b := &c.last, &c.batch
		if f.dlo == 0 || f.dhi == f.last {
			t.Fatalf("%s: drawn %d..%d of %d, too near the ends", typ.ID(), f.dlo, f.dhi, f.last+1)
		}
		n := f.dhi - f.dlo + 1
		if got := len(b.up) + len(b.down); got < n/2 || got > 3*n {
			t.Errorf("%s: %d rects for %d bars", typ.ID(), got, n)
		}
		if got := len(b.upBorder) + len(b.downBorder); typ == HollowCandles && (got < n || got > 4*n) || typ != HollowCandles && got != 0 {
			t.Errorf("%s: %d border rects for %d bars", typ.ID(), got, n)
		}
		half := int(math.Ceil(f.view.Spacing * f.ratio / 2))
		left, right := centre(f, f.dlo)-half, centre(f, f.dhi)+half
		for _, rs := range [][]rect{b.up, b.down, b.upBorder, b.downBorder} {
			for _, r := range rs {
				if r.x0 < left || r.x1 > right+1 {
					t.Fatalf("%s: %v is outside the drawn bars' %d..%d", typ.ID(), r, left, right)
				}
			}
		}
	}
}

func hasPrices(b series.Candle) bool {
	return finite(b.Open) && finite(b.High) && finite(b.Low) && finite(b.Close)
}

// brokenBars is b with one or more prices that aren't numbers, in every way that matters.
func brokenBars(b series.Candle) []series.Candle {
	inf := math.Inf(1)
	var out []series.Candle
	for _, v := range []float64{nan, inf, -inf} {
		for k := range 4 {
			x := b
			*[]*float64{&x.Open, &x.High, &x.Low, &x.Close}[k] = v
			out = append(out, x)
		}
		out = append(out, series.Candle{Time: b.Time, Open: v, High: v, Low: v, Close: v, Volume: b.Volume})
	}
	// What a spread makes of a bar without any price (internal/providers).
	return append(out, series.Candle{Time: b.Time, Open: nan, High: -inf, Low: inf, Close: nan, Volume: b.Volume})
}

// withBrokenBars is a copy of bars in which every seventh is broken, and some next to each other.
func withBrokenBars(bars []series.Candle) []series.Candle {
	bars = slices.Clone(bars)
	for i := range bars {
		if i%7 == 0 || i%35 == 1 {
			all := brokenBars(bars[i])
			bars[i] = all[i/7%len(all)]
		}
	}
	return bars
}

// A merged column goes from the highest high to the lowest low of the bars that have all four prices,
// and is as if the others weren't there. Without any such bar there is no column.
func TestMergedColumnsLeaveOutBrokenBars(t *testing.T) {
	all := fixtureBars(t, 3000)
	for _, typ := range []Type{Candles, HollowCandles, Bars} {
		for k := range brokenBars(all[0]) {
			bars := slices.Clone(all)
			c, _ := typeChart(typ, bars)
			f := frameAt(t, c, 0.5, 8, 1)
			// Two bars in a column: the first is broken, the second, both.
			want := map[int]rect{} // by column
			up := map[int]bool{}
			for i := f.dlo; i <= f.dhi; {
				first, x := i, centre(f, i)
				for i++; i <= f.dhi && centre(f, i) == x; i++ {
				}
				if i-first != 2 {
					continue
				}
				kind := x % 4
				if kind&1 != 0 {
					bars[first] = brokenBars(bars[first])[k]
				}
				if kind&2 != 0 {
					bars[first+1] = brokenBars(bars[first+1])[k]
				}
			}
			c.dataVer++
			f = frameAt(t, c, 0.5, 8, 1)
			prev := nan // the last close before the column
			for i := f.dlo - 1; i >= 0 && !finite(prev); i-- {
				prev = bars[i].Close
			}
			for i := f.dlo; i <= f.dhi; {
				x, high, low, from, last := centre(f, i), math.Inf(-1), math.Inf(1), nan, nan
				for ; i <= f.dhi && centre(f, i) == x; i++ {
					b := bars[i]
					if hasPrices(b) {
						if !finite(from) {
							if from = b.Open; typ == HollowCandles {
								from = prev
							}
						}
						high, low, last = max(high, b.High), min(low, b.Low), b.Close
					}
					if finite(b.Close) {
						prev = b.Close
					}
				}
				if finite(last) {
					want[x] = rect{x, priceY(f, high), x + 1, priceY(f, low) + 1}
					up[x] = last >= from
				}
			}
			c.seriesRects(f)
			n := len(c.batch.up) + len(c.batch.down)
			if n != len(want) || n < 300 || n > 3000/4 {
				t.Fatalf("%s, broken in way %d: %d columns, want %d", typ.ID(), k, n, len(want))
			}
			for j, rs := range [][]rect{c.batch.up, c.batch.down} {
				for _, r := range rs {
					if r != want[r.x0] || up[r.x0] != (j == 0) {
						t.Fatalf("%s, broken in way %d: column %v with up %v, want %v with up %v", typ.ID(), k, r, j == 0, want[r.x0], up[r.x0])
					}
				}
			}
		}
	}
}

// canvas is the plot as bars are painted on it: a colour for each pixel, 0 for none.
type canvas struct {
	w, h int
	pix  []uint8
}

func newCanvas(f *frame) *canvas {
	return &canvas{f.plot.Dx(), f.plot.Dy(), make([]uint8, f.plot.Dx()*f.plot.Dy())}
}

// fillRect is CanvasRenderingContext2D.fillRect, which takes negative sizes too.
func (c *canvas) fillRect(col uint8, x, y, w, h int) {
	x0, x1 := max(0, min(x, x+w)), min(c.w, max(x, x+w))
	y0, y1 := max(0, min(y, y+h)), min(c.h, max(y, y+h))
	for y := y0; y < y1; y++ {
		for x := x0; x < x1; x++ {
			c.pix[y*c.w+x] = col
		}
	}
}

// lwcCandles paints with candlesticks-renderer.ts's loops, one after the other, with later bars
// over earlier ones.
//
// It differs in one thing. On an inverted scale the library starts a wick at the high, which is
// below the body then, and gives it a negative height up to the body's top, and the other one the same
// way. They go behind the body, where the browser UI's hollow candles let them show through. Here
// hollow candles stay empty.
//
// A bar without all four prices is whitespace, which the library doesn't give its renderers.
// colour is each bar's.
func lwcCandles(c *canvas, f *frame, d *display, colour func(i int) uint8) {
	border := d.typ == HollowCandles
	hr := f.ratio
	lw := int(math.Floor(hr))
	width, wick := scale.CandleWidths(f.view.Spacing, hr)
	bw := lw
	each := func(draw func(i, x, top, bottom, high, low int, col uint8)) {
		for i := f.dlo; i <= f.dhi; i++ {
			b, y := d.bars[i], func(p float64) int { return priceY(f, p) }
			if !hasPrices(b) {
				continue
			}
			draw(i, centre(f, i), min(y(b.Open), y(b.Close)), max(y(b.Open), y(b.Close)), y(b.High), y(b.Low), colour(i))
		}
	}
	patch := func(prev *int, left, right int) int {
		left = min(max(*prev+1, left), right)
		*prev = right
		return left
	}
	prev := math.MinInt32
	each(func(_, x, top, bottom, high, low int, col uint8) {
		right := x - wick/2 + wick - 1
		left := patch(&prev, x-wick/2, right)
		if f.ps.Inverted && border {
			c.fillRect(col, left, low+1, right-left+1, max(0, top-low-1))
			c.fillRect(col, left, bottom+1, right-left+1, max(0, high-bottom-1))
			return
		}
		c.fillRect(col, left, high, right-left+1, top-high)
		c.fillRect(col, left, bottom+1, right-left+1, low-bottom)
	})
	if border {
		prev = math.MinInt32
		each(func(_, x, top, bottom, _, _ int, col uint8) {
			right := x - width/2 + width - 1
			left := patch(&prev, x-width/2, right)
			w, h := right-left+1, bottom-top+1
			if f.view.Spacing*hr <= float64(2*bw) {
				c.fillRect(col, left, top, w, h)
				return
			}
			c.fillRect(col, left+bw, top, w-2*bw, bw)
			c.fillRect(col, left+bw, top+h-bw, w-2*bw, bw)
			c.fillRect(col, left, top, bw, h)
			c.fillRect(col, left+w-bw, top, bw, h)
		})
	}
	if border && width <= 2*bw {
		return
	}
	each(func(i, x, top, bottom, _, _ int, col uint8) {
		left := x - width/2
		right := left + width - 1
		if border {
			if d.bars[i].Close >= d.bars[i].Open {
				return
			}
			left, top, right, bottom = left+bw, top+bw, right-bw, bottom-bw
		}
		if top <= bottom {
			c.fillRect(col, left, top, right-left+1, bottom-top+1)
		}
	})
}

// lwcBars is bars-renderer.ts with thinBars and openVisible, its defaults. It leaves out the same bars
// as lwcCandles.
func lwcBars(c *canvas, f *frame, d *display) {
	hr := f.ratio
	lw := int(math.Floor(hr))
	barWidth := max(lw, int(math.Floor(math.Floor(f.view.Spacing*0.3*hr))))
	if barWidth >= 2 && lw%2 != barWidth%2 {
		barWidth--
	}
	line := min(barWidth, lw)
	for i := f.dlo; i <= f.dhi; i++ {
		b, y := d.bars[i], func(p float64) int { return priceY(f, p) }
		if !hasPrices(b) {
			continue
		}
		col := uint8(1)
		if !d.up(i) {
			col = 2
		}
		half := line / 2
		centre := centre(f, i)
		bodyLeft := centre - half
		bodyRight := bodyLeft + line - 1
		bodyTop, bodyBottom := min(y(b.High), y(b.Low))-half, max(y(b.High), y(b.Low))+half
		bodyHeight := max(bodyBottom-bodyTop, line)
		c.fillRect(col, bodyLeft, bodyTop, line, bodyHeight)
		side := int(math.Ceil(float64(barWidth) * 1.5))
		if f.view.Spacing < math.Floor(1.5*hr) {
			continue
		}
		tick := func(p float64) (top, height int) {
			top = max(bodyTop, y(p)-half)
			bottom := top + line - 1
			if bottom > bodyTop+bodyHeight-1 {
				bottom = bodyTop + bodyHeight - 1
				top = bottom - line + 1
			}
			return top, bottom - top + 1
		}
		top, h := tick(b.Open)
		c.fillRect(col, centre-side, top, bodyLeft-(centre-side), h)
		top, h = tick(b.Close)
		c.fillRect(col, bodyRight+1, top, centre+side-bodyRight, h)
	}
}

// The chart paints each colour at once, and Lightweight Charts bar after bar. Neighbours overlap at some
// spacings, and the pixels have to be the same all the same. Only candles without borders overlap in what is
// painted at once (see candleRects).
func TestOHLCPixelsMatchLightweightCharts(t *testing.T) {
	bars := fixtureBars(t, 3000)
	broken := withBrokenBars(bars)
	for _, tc := range []struct {
		typ      Type
		mode     scale.Mode
		inverted bool
		broken   bool  // some of the bars don't have all four prices
		alpha    uint8 // of the two colours a study gives some of them, 0 for none
	}{
		{typ: Candles}, {typ: HollowCandles}, {typ: Bars}, {typ: Renko},
		{typ: Candles, inverted: true}, {typ: HollowCandles, mode: scale.Log, inverted: true},
		{typ: Bars, mode: scale.Percent, inverted: true}, {typ: Candles, mode: scale.Log},
		{typ: Candles, broken: true}, {typ: HollowCandles, broken: true}, {typ: Bars, broken: true},
		{typ: Candles, inverted: true, broken: true},
		{typ: Candles, alpha: 255}, {typ: Candles, broken: true, alpha: 255},
		{typ: Candles, alpha: 128}, {typ: Candles, broken: true, alpha: 128}, {typ: Candles, inverted: true, alpha: 128},
	} {
		typ := tc.typ
		c, _ := typeChart(typ, bars)
		if tc.broken {
			c, _ = typeChart(typ, broken)
		}
		cols := make([]color.NRGBA, len(bars))
		if tc.alpha > 0 {
			for i := range cols {
				cols[i] = testBarColor(i, tc.alpha)
			}
			c.SetStudies([]Study{{ID: "colours", BarColors: cols}})
		}
		colour := func(i int) uint8 { // 1 and 2 are up and down, and the study's colours come after them
			switch {
			case cols[i].R == 250:
				return 3
			case cols[i].R == 90:
				return 4
			case c.disp.up(i):
				return 1
			}
			return 2
		}
		c.SetMode(tc.mode)
		c.SetInverted(tc.inverted)
		for _, ratio := range []float32{1, 1.25, 1.5, 2, 3} {
			for _, spacing := range []float64{0.5, 0.7, 0.9, 1, 1.3, 2, 2.2, 2.5, 2.8, 3, 3.5, 4.1, 5, 6, 8, 10, 12.3, 20} {
				for _, right := range []float64{8, -30.37} {
					if spacing*float64(ratio) < 1 {
						continue // merged columns, which Lightweight Charts doesn't have
					}
					f := frameAt(t, c, spacing, right, ratio)
					name := fmt.Sprintf("%s in mode %d, inverted %v, broken %v, colours' alpha %d, at %g dp, %g×, offset %g", typ.ID(), tc.mode, tc.inverted, tc.broken, tc.alpha, spacing, ratio, right)
					want, got := newCanvas(f), newCanvas(f)
					if typ == Bars {
						lwcBars(want, f, &c.disp)
					} else {
						lwcCandles(want, f, &c.disp, colour)
					}
					c.placeMarks()
					c.seriesRects(f)
					b := &c.batch
					type layer struct {
						col uint8
						rs  []rect
					}
					layers := []layer{{1, b.up}, {2, b.down}, {1, b.upOver}} // in the order in which drawBody paints them
					for _, g := range b.colored {
						layers = append(layers, layer{map[uint8]uint8{250: 3, 90: 4}[g.col.R], g.rects})
					}
					if (len(b.colored) != 0) != (tc.alpha > 0) {
						t.Fatalf("%s: %d colours of a study", name, len(b.colored))
					}
					covers := newCanvas(f) // how many shapes are on each pixel
					for k, l := range append(layers, layer{1, b.upBorder}, layer{2, b.downBorder}) {
						path := newCanvas(f)
						for _, r := range l.rs {
							for y := max(r.y0, 0); y < min(r.y1, covers.h); y++ {
								for x := max(r.x0, 0); x < min(r.x1, covers.w); x++ {
									covers.pix[y*covers.w+x]++
								}
							}
							path.fillRect(1, r.x0, r.y0, r.x1-r.x0, r.y1-r.y0)
							got.fillRect(l.col, r.x0, r.y0, r.x1-r.x0, r.y1-r.y0)
						}
						if typ == Candles || typ == Renko {
							continue // neighbours of one colour can overlap
						}
						if n, sum := bytes.Count(path.pix, []byte{1}), clippedArea(f, l.rs); n != sum {
							t.Fatalf("%s: the shapes in path %d cover %d pixels with an area of %d: they overlap", name, k, n, sum)
						}
					}
					for i := range want.pix {
						if want.pix[i] != got.pix[i] {
							t.Fatalf("%s: pixel (%d,%d) is %d, Lightweight Charts' is %d", name, i%want.w, i/want.w, got.pix[i], want.pix[i])
						}
						// What is under a translucent colour would show through it, and the same colour twice is another.
						if tc.alpha == 128 && got.pix[i] > 2 && covers.pix[i] != 1 {
							t.Fatalf("%s: pixel (%d,%d) of a translucent colour has %d shapes", name, i%want.w, i/want.w, covers.pix[i])
						}
					}
				}
			}
		}
	}
}

// testBarColor is a colour for bar i as an indicator gives it, or none: two colours with that alpha, with
// neighbours of the same, of the other and of none.
func testBarColor(i int, alpha uint8) color.NRGBA {
	return []color.NRGBA{{}, {}, {250, 160, 10, alpha}, {250, 160, 10, alpha}, {}, {90, 90, 250, alpha}}[i*i%11%6]
}

// clippedArea is how many pixels of the plot rs cover, counting one that two of them cover twice.
func clippedArea(f *frame, rs []rect) int {
	n := 0
	for _, r := range rs {
		s := image.Rect(r.x0, r.y0, r.x1, r.y1).Intersect(f.plot).Size()
		n += s.X * s.Y
	}
	return n
}

// A merged column is one bar: its colour follows the type's own rule, which for hollow candles
// is against the close of the bar before the column.
func TestMergedColumnsFollowTheTypesColour(t *testing.T) {
	bars := fixtureBars(t, 3000)
	for i := range bars { // the fixture's bars open where the one before closed; these have gaps
		if i%3 == 0 {
			bars[i].Open = bars[i].High
		}
	}
	for _, typ := range []Type{Candles, HollowCandles, Bars} {
		c, _ := typeChart(typ, bars)
		f := frameAt(t, c, 0.5, 8, 1)
		c.seriesRects(f)
		up := map[int]bool{} // by column
		for _, r := range c.batch.up {
			up[r.x0] = true
		}
		for _, r := range c.batch.down {
			if up[r.x0] {
				t.Fatalf("%s: column %d is in both colours", typ.ID(), r.x0)
			}
			up[r.x0] = false
		}
		if n := f.dhi - f.dlo + 1; len(up) < n/2 || len(up) > n/2+1 {
			t.Fatalf("%s: %d columns for %d bars", typ.ID(), len(up), n)
		}
		if n := len(c.batch.upBorder) + len(c.batch.downBorder); n != 0 {
			t.Errorf("%s: %d borders in merged columns", typ.ID(), n)
		}
		other := 0 // columns where the two rules differ
		for i := f.dlo; i <= f.dhi; {
			first, x := i, centre(f, i)
			for i <= f.dhi && centre(f, i) == x {
				i++
			}
			last := c.disp.bars[i-1].Close
			byOpen, byPrev := last >= c.disp.bars[first].Open, last >= c.disp.bars[first-1].Close
			want := byOpen
			if typ == HollowCandles {
				want = byPrev
			}
			if byOpen != byPrev {
				other++
			}
			if up[x] != want {
				t.Fatalf("%s: column %d (bars %d to %d) up is %v", typ.ID(), x, first, i-1, up[x])
			}
		}
		if other == 0 {
			t.Errorf("%s: no column tells the two rules apart", typ.ID())
		}
	}
}

// No column of the volume is over another, so that its translucent colour isn't laid on twice.
func TestVolumeColumnsDontOverlap(t *testing.T) {
	for _, typ := range []Type{Candles, HollowCandles, Bars, Columns} {
		for _, ratio := range []float32{1, 1.5, 2} {
			for _, spacing := range []float64{0.5, 1, 1.4, 2.2, 2.75, 3, 5.4, 10, 41} {
				c := New(shaper, Dark)
				c.SetType(typ)
				bars := fixtureBars(t, 3000)
				for i := range bars {
					bars[i].Volume = 9 + float64(i*7%5)
				}
				c.SetSeries(&Data{Symbol: "TEST:X", Tf: "1h", Bars: bars})
				gtx := testContext()
				gtx.Metric.PxPerDp, gtx.Metric.PxPerSp = ratio, ratio
				var r input.Router
				var ops op.Ops
				layoutIn(c, &r, &ops, gtx)
				c.view.Spacing = spacing
				layoutIn(c, &r, &ops, gtx)
				f, b := &c.last, &c.batch
				grid := func(dst []uint8, rs []rect) []uint8 { // how many of rs cover each pixel
					w, h := f.plot.Dx(), f.plot.Dy()
					if dst = append(dst[:0], make([]uint8, w*h)...); len(rs) == 0 {
						return dst
					}
					for _, r := range rs {
						for y := max(0, r.y0); y < min(h, r.y1); y++ {
							for x := max(0, r.x0); x < min(w, r.x1); x++ {
								dst[y*w+x]++
							}
						}
					}
					return dst
				}
				cover, columns := grid(nil, slices.Concat(b.upVol, b.downVol)), 0
				for k, n := range cover {
					if n > 1 {
						t.Fatalf("%s at %v dp, %v×: pixel %d is in %d columns", typ.ID(), spacing, ratio, k, n)
					}
					columns += int(n)
				}
				if columns == 0 {
					t.Errorf("%s at %v dp, %v×: no volume", typ.ID(), spacing, ratio)
				}
			}
		}
	}
}
