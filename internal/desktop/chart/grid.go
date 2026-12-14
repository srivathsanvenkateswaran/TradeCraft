package chart

import (
	"image"
	"image/color"
	"math"

	"gioui.org/op"
	"gioui.org/op/paint"
)

// The grid is drawn as on tradingview.com: lines a lineWidth wide, dotted one pixel in four, in
// Theme.Grid. A dot is a lineWidth long, and the dots of every line start at the plot's left or top
// edge, as tradingview.com's canvas starts them. A line is centred on the pixel edge at its tick, as a
// canvas strokes it, so with an odd width its outer rows are covered by half: at 1× it is two rows at half
// the colour. Where a dot of a horizontal line and one of a vertical line meet, the colour is laid on
// twice.
//
// The dots are opaque: Grid laid over Bg and nothing else. They hide whatever is under them, so the grid
// has to be the first thing drawn on the plot's background, and a dot over anything else is wrong.
//
// One image holds the dots of a horizontal line as wide as the plot, and another those of a vertical
// one, opaque on the dots and clear between them. Every line paints one of the two at its place, which
// takes no stencil pass and five ops a line. Each image is made again only when its own length, the line
// width or the colours change. A path with every dot in it would take about a thousand rectangles a frame,
// and Gio would rasterise it into a stencil texture as large as the plot.

// gridPeriod is how many dot lengths one dot and the gap after it take.
const gridPeriod = 4

// gridKey is what one of the grid's images is made from: its length along the line, the line's width
// and the colours.
type gridKey struct {
	n, lw    int
	grid, bg color.NRGBA
}

// gridImage is the dots of one kind of line, horizontal or vertical, and what they were made from.
type gridImage struct {
	key gridKey
	img paint.ImageOp
	ok  bool
}

// gridImages is the dots of a horizontal line (row) and of a vertical one in the price pane (col) and in
// each indicator pane (panes), which can each have another height.
type gridImages struct {
	row, col gridImage
	panes    []gridImage
}

// colImage is the column image of the pane f draws in.
func (g *gridImages) colImage(f *frame) *gridImage {
	if f.gridSlot == 0 {
		return &g.col
	}
	for len(g.panes) < f.gridSlot {
		g.panes = append(g.panes, gridImage{})
	}
	return &g.panes[f.gridSlot-1]
}

// gridSpan is the pixel rows (or columns) a grid line at the pixel edge c covers, from and to-1.
// With an odd width the first and the last are covered by half.
func gridSpan(c, lw int) (from, to int) {
	if lw%2 == 0 {
		return c - lw/2, c + lw/2
	}
	return c - (lw+1)/2, c + (lw+1)/2
}

// gridFull is whether the row i of a span of a line lw wide is fully covered.
func gridFull(i, from, to, lw int) bool { return lw%2 == 0 || i != from && i != to-1 }

// gridDot is whether a line's dot covers pixel p along it.
func gridDot(p, lw int) bool { return p >= 0 && p%(gridPeriod*lw) < lw }

// over is c at its alpha times cover laid over the opaque under, rounded as a browser stores it.
func over(c color.NRGBA, cover float64, under color.NRGBA) color.NRGBA {
	a := float64(c.A) / 255 * cover
	mix := func(v, u uint8) uint8 { return uint8(math.Round(float64(v)*a + float64(u)*(1-a))) }
	return color.NRGBA{mix(c.R, under.R), mix(c.G, under.G), mix(c.B, under.B), 255}
}

// gridCover is how much of a pixel a line's row covers.
func gridCover(full bool) float64 {
	if full {
		return 1
	}
	return 0.5
}

// image returns the dots of a line for k, horizontal or not, making them if k is new.
func (g *gridImage) image(k gridKey, horizontal bool) paint.ImageOp {
	if g.ok && g.key == k {
		return g.img
	}
	from, to := gridSpan(0, k.lw)
	t := to - from
	r := image.Rect(0, 0, t, k.n)
	if horizontal {
		r = image.Rect(0, 0, k.n, t)
	}
	img := image.NewRGBA(r)
	for i := range t {
		c := over(k.grid, gridCover(gridFull(from+i, from, to, k.lw)), k.bg)
		px := color.RGBA{c.R, c.G, c.B, 255}
		for p := range k.n {
			if !gridDot(p, k.lw) {
				continue
			}
			if horizontal {
				img.SetRGBA(p, i, px)
			} else {
				img.SetRGBA(i, p, px)
			}
		}
	}
	g.key, g.ok = k, true
	g.img = paint.NewImageOp(img)
	g.img.Filter = paint.FilterNearest
	return g.img
}

// drawGrid draws the grid of f in the plot, which ops has at its origin, over the theme's background. In an
// indicator pane (see frame.inPane) the dots start at the pane's top, as each of TradingView's panes is a
// canvas of its own.
// It leaves each line's extent in batch's grid, horizontal lines first.
func (c *Chart) drawGrid(ops *op.Ops, f *frame) {
	b := &c.batch
	lw := f.lineWidth()
	w, h := f.plot.Dx(), f.plot.Dy()
	b.grid = b.grid[:0]
	if !c.NoHorzGrid {
		base, hasBase := f.percentBaseY()
		for _, t := range f.ticks {
			// The line of the 0% is opaque over its own grid line, whose two half rows at ratio 1 would leave one
			// beside it.
			if hasBase && f.px(t.Y) == base {
				continue
			}
			from, to := gridSpan(f.px(t.Y), lw)
			b.grid = append(b.grid, rect{0, from, w, to})
		}
	}
	horizontal := len(b.grid)
	if !c.NoVertGrid {
		for _, l := range f.labels {
			from, to := gridSpan(f.px(l.X), lw)
			b.grid = append(b.grid, rect{from, 0, to, h})
		}
	}
	if len(b.grid) == 0 || w <= 0 || h <= 0 {
		return
	}

	th := &c.Theme
	row := c.grid.row.image(gridKey{w, lw, th.Grid, th.Bg}, true)
	col := c.grid.colImage(f).image(gridKey{h, lw, th.Grid, th.Bg}, false)
	paintAt := func(img paint.ImageOp, x, y int) {
		t := op.Offset(image.Pt(x, y)).Push(ops)
		img.Add(ops)
		paint.PaintOp{}.Add(ops)
		t.Pop()
	}
	for _, r := range b.grid[:horizontal] {
		paintAt(row, 0, r.y0)
	}
	for _, r := range b.grid[horizontal:] {
		paintAt(col, r.x0, 0)
	}

	// Where dots of both kinds meet, by how many of the two cover the pixel fully.
	for i := range b.gridCross {
		b.gridCross[i] = b.gridCross[i][:0]
	}
	for _, hr := range b.grid[:horizontal] {
		for _, vr := range b.grid[horizontal:] {
			for y := max(hr.y0, 0); y < min(hr.y1, h); y++ {
				if !gridDot(y, lw) {
					continue
				}
				for x := max(vr.x0, 0); x < min(vr.x1, w); x++ {
					if !gridDot(x, lw) {
						continue
					}
					n := 0
					if gridFull(y, hr.y0, hr.y1, lw) {
						n++
					}
					if gridFull(x, vr.x0, vr.x1, lw) {
						n++
					}
					rs := &b.gridCross[n]
					if k := len(*rs) - 1; k >= 0 && (*rs)[k].y0 == y && (*rs)[k].x1 == x {
						(*rs)[k].x1++
					} else {
						*rs = append(*rs, rect{x, y, x + 1, y + 1})
					}
				}
			}
		}
	}
	// They are few, so each is a clip.Rect in both drawings: one path of them would have a stencil as large
	// as the plot.
	for n, rs := range b.gridCross {
		first, second := gridCover(n > 0), gridCover(n > 1)
		fillEach(ops, rs, over(th.Grid, second, over(th.Grid, first, th.Bg)))
	}
}
