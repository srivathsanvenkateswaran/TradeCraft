package chart

import (
	"image"
	"image/color"
	"testing"

	"gioui.org/io/input"
	"gioui.org/io/pointer"
	"gioui.org/op"

	"tradecraft/internal/desktop/chart/dash"
)

// The images that fillDashes paints have the pixels of the dashes one by one, whatever lines there are.
func TestDashImagesHaveTheDashesPixels(t *testing.T) {
	c := testChart()
	lines := func(rss ...[]rect) (all []rect) {
		for _, rs := range rss {
			all = append(all, rs...)
		}
		return all
	}
	h := func(x0, x1, y, w int, p dash.Pattern) []rect { return c.dashedH(nil, x0, x1, y, w, p) }
	v := func(x, y0, y1, w int, p dash.Pattern) []rect { return c.dashedV(nil, x, y0, y1, w, p) }
	for _, tc := range []struct {
		name   string
		rs     []rect
		images int // how many lines are an image; the others have too few dashes
	}{
		{"a price line", h(0, 200, 5, 2, dash.PriceLine(2)), 1},
		{"one that ends within a dot", h(0, 193, 5, 2, dash.PriceLine(2)), 1},
		{"at 1×", h(0, 200, 5, 1, dash.PriceLine(1)), 1},
		{"a baseline", h(0, 200, 5, 3, dash.BaselineMiddle(3)), 1},
		{"a line down", v(7, 11, 190, 2, dash.Crosshair(2)), 1},
		{"a crosshair in three panes", lines(h(0, 200, 30, 2, dash.Crosshair(2)), v(90, 0, 101, 2, dash.Crosshair(2)), v(90, 103, 150, 2, dash.Crosshair(1)), v(90, 152, 200, 2, dash.Crosshair(1))), 4},
		{"two level lines", lines(h(0, 200, 30, 2, dash.Level(2)), h(0, 200, 70, 2, dash.Level(2))), 2},
		{"a short line", h(0, 20, 30, 2, dash.Level(2)), 0},
		{"one dash, then a line down", lines(h(0, 10, 30, 2, dash.Crosshair(2)), v(90, 0, 200, 2, dash.Crosshair(2))), 1},
		{"a solid line", h(0, 200, 30, 2, nil), 0},
		{"none", nil, 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			col := color.NRGBA{10, 200, 30, 255}
			size := image.Rect(0, 0, 200, 200)
			want, got := image.NewRGBA(size), image.NewRGBA(size)
			one := func(dst *image.RGBA, r rect) {
				for y := r.y0; y < r.y1; y++ {
					for x := r.x0; x < r.x1; x++ {
						dst.SetRGBA(x, y, color.RGBA(col))
					}
				}
			}
			for _, r := range tc.rs {
				one(want, r)
			}
			images := 0
			for rs := tc.rs; len(rs) > 0; {
				k, n := dashLine(rs)
				if n < 1 {
					t.Fatalf("a line without dashes at %v", rs[0])
				}
				if n < minDashes {
					for _, r := range rs[:n] {
						one(got, r)
					}
				} else {
					images++
					k.col = col
					img := dashPixels(k)
					for y := range img.Rect.Dy() {
						for x := range img.Rect.Dx() {
							if px := img.RGBAAt(x, y); px.A != 0 {
								got.SetRGBA(rs[0].x0+x, rs[0].y0+y, px)
							}
						}
					}
				}
				rs = rs[n:]
			}
			if string(got.Pix) != string(want.Pix) {
				t.Error("the images have other pixels than the dashes")
			}
			if images != tc.images {
				t.Errorf("%d images, want %d", images, tc.images)
			}
		})
	}
}

// The images are kept while the chart pans and the pointer moves, and only so many of them.
func TestDashImagesAreKept(t *testing.T) {
	c := testChart()
	c.SetStudies([]Study{rsiStudy(2000, 1), macdStudy(2000, 2)})
	var r input.Router
	var ops op.Ops
	layoutFrame(c, &r, &ops)
	r.Queue(pointer.Event{Kind: pointer.Move, Source: pointer.Mouse, Position: win(700, 100)})
	layoutFrame(c, &r, &ops)
	// The levels', the price line's, the crosshair's horizontal line and its vertical one in three panes,
	// of which two can be as high.
	n := len(c.dashImages)
	if n < 5 || n > 6 {
		t.Fatalf("%d images", n)
	}
	for range 5 {
		c.Pan(0.5)
		r.Queue(pointer.Event{Kind: pointer.Move, Source: pointer.Mouse, Position: win(650, 120)})
		layoutFrame(c, &r, &ops)
	}
	if len(c.dashImages) > n+1 { // the price line's other colour
		t.Errorf("%d images after a pan, %d before", len(c.dashImages), n)
	}
	for i := range 3 * maxDashImages {
		c.dashImage(dashKey{horizontal: true, n: 100 + i, w: 2, dash: 2, period: 8, col: c.Theme.Muted})
		if len(c.dashImages) > maxDashImages {
			t.Fatalf("%d images are kept", len(c.dashImages))
		}
	}
}
