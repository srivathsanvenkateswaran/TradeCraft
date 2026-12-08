package chart

import (
	"image"
	"image/color"

	"gioui.org/op"
	"gioui.org/op/paint"
)

// A dotted line across the plot has 300 dots at 2× and 1,280 dp, and Gio draws every rectangle with a draw
// call of its own. In a browser that is nine WebGL calls each, 2 µs of the frame. So a line's dots are one
// image, opaque on the dots and clear between them, as the grid's are, and a line is one draw call.

// dashKey is what the image of a dashed line is made from: the line's length and width, the length of
// a dash and of a dash with its gap, all in device pixels, and the colour.
type dashKey struct {
	horizontal   bool
	n, w         int
	dash, period int
	col          color.NRGBA
}

// maxDashImages is how many images of dashed lines a chart keeps before it starts again. A chart needs one
// for the price line in each of its two colours, one for the levels, and one for the crosshair's horizontal
// line and for its vertical one in each pane.
const maxDashImages = 32

// minDashes is how many dashes a line has at least to be an image. Fewer are drawn one by one.
const minDashes = 4

// fillDashes paints the dashes of lines, those of one line after those of another, each from dashedH or
// dashedV, in one colour. An opaque line is one image. In the other colours the dashes are painted as
// fillRects does: an image has its colours multiplied with the alpha in 8 bits, which isn't exact.
func (c *Chart) fillDashes(ops *op.Ops, rs []rect, col color.NRGBA) {
	if col.A != 255 {
		c.fillRects(ops, rs, col)
		return
	}
	for len(rs) > 0 {
		k, n := dashLine(rs)
		if n < minDashes {
			fillEach(ops, rs[:n], col)
			rs = rs[n:]
			continue
		}
		k.col = col
		t := op.Offset(image.Pt(rs[0].x0, rs[0].y0)).Push(ops)
		c.dashImage(k).Add(ops)
		paint.PaintOp{}.Add(ops)
		t.Pop()
		rs = rs[n:]
	}
}

// dashLine is how many of the first rectangles of rs are dashes of one line, and what its image is made
// from, without the colour. All are as long as the first and as far from each other as the first two, but
// for the last, which the line's end can cut.
func dashLine(rs []rect) (k dashKey, n int) {
	a := rs[0]
	if len(rs) == 1 {
		return k, 1
	}
	k.horizontal = rs[1].y0 == a.y0
	along := func(r rect) (from, to, x0, x1 int) {
		if k.horizontal {
			return r.x0, r.x1, r.y0, r.y1
		}
		return r.y0, r.y1, r.x0, r.x1
	}
	from, to, x0, x1 := along(a)
	next, _, _, _ := along(rs[1])
	k.dash, k.period, k.w = to-from, next-from, x1-x0
	for n = 0; n < len(rs); n++ {
		f, t, a0, a1 := along(rs[n])
		if f != from+n*k.period || a0 != x0 || a1 != x1 || t > f+k.dash || k.period < k.dash && n > 0 {
			break
		}
		k.n = t - from
		if t < f+k.dash {
			n++
			break
		}
	}
	return k, n
}

// dashImage is the dashes of k, from a kept image if there is one.
func (c *Chart) dashImage(k dashKey) paint.ImageOp {
	if img, ok := c.dashImages[k]; ok {
		return img
	}
	if c.dashImages == nil || len(c.dashImages) >= maxDashImages {
		c.dashImages = map[dashKey]paint.ImageOp{}
	}
	img := paint.NewImageOp(dashPixels(k))
	img.Filter = paint.FilterNearest
	c.dashImages[k] = img
	return img
}

// dashPixels draws the dashes of k.
func dashPixels(k dashKey) *image.RGBA {
	size := image.Pt(k.w, k.n)
	if k.horizontal {
		size = image.Pt(k.n, k.w)
	}
	img := image.NewRGBA(image.Rectangle{Max: size})
	px := color.RGBA{k.col.R, k.col.G, k.col.B, 255}
	for p := range k.n {
		if p%k.period >= k.dash {
			continue
		}
		for i := range k.w {
			if k.horizontal {
				img.SetRGBA(p, i, px)
			} else {
				img.SetRGBA(i, p, px)
			}
		}
	}
	return img
}
