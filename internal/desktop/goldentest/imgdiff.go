// Package goldentest compares what a package draws with its golden images: the pictures in its
// testdata/golden, which someone has looked at.
//
// What draws has the golden build tag. The comparison itself doesn't, so every run of the tests checks it.
package goldentest

import (
	"image"
	"image/color"
)

const (
	goldenTol     = 2     // how far a channel may be off, of 255
	goldenMaxBad  = 0.001 // the part of an image's pixels that may be off by more
	goldenTile    = 32    // the side of a tile, in pixels
	goldenTileTol = 3     // how far a channel may be off in a tile
	goldenTileBad = 16    // how many pixels of a tile may be off by more than that
)

// badPixel marks a bad pixel in a diff. The others are dimmed and can't have this colour.
var badPixel = color.RGBA{255, 0, 0, 255}

// goldenMatch is how an image compares with its golden image.
type goldenMatch struct {
	ok         bool
	bad, total int // pixels
	tile       int // the most pixels in one tile that are off by more than goldenTileTol
	diff       *image.RGBA
}

// matchGolden applies the two limits: one for the whole image, and one for each tile, which a
// wrong or missing label goes over although it is a small part of the image.
//
// The second has more tolerance. How Gio rasterises a path depends a little on where in its texture the
// path is, and so on what else is drawn. That is off by 3 for up to 27 pixels of a tile, in a label or in the
// plot, as for Kagi's line, and by more than 3 for at most 6.
func matchGolden(want, got *image.RGBA) goldenMatch {
	var m goldenMatch
	m.bad, m.diff = Diff(want, got, goldenTol)
	m.total = m.diff.Rect.Dx() * m.diff.Rect.Dy()
	_, diff := Diff(want, got, goldenTileTol)
	m.tile = worstTile(diff)
	m.ok = want.Rect == got.Rect && float64(m.bad) <= goldenMaxBad*float64(m.total) && m.tile <= goldenTileBad
	return m
}

// worstTile is the most bad pixels any tile of a diff holds. Tiles start every half tile, so that
// a digit on the edge of one is inside another.
func worstTile(diff *image.RGBA) int {
	const half = goldenTile / 2
	cells := map[image.Point]int{} // bad pixels by half × half cell
	for y := diff.Rect.Min.Y; y < diff.Rect.Max.Y; y++ {
		for x := diff.Rect.Min.X; x < diff.Rect.Max.X; x++ {
			if diff.RGBAAt(x, y) == badPixel {
				cells[image.Pt(x-diff.Rect.Min.X, y-diff.Rect.Min.Y).Div(half)]++
			}
		}
	}
	worst := 0
	for c := range cells {
		// The four tiles that have this cell.
		for _, o := range []image.Point{{X: -1, Y: -1}, {X: 0, Y: -1}, {X: -1, Y: 0}, {}} {
			p := c.Add(o)
			worst = max(worst, cells[p]+cells[p.Add(image.Pt(1, 0))]+cells[p.Add(image.Pt(0, 1))]+cells[p.Add(image.Pt(1, 1))])
		}
	}
	return worst
}

// Diff compares two images, and returns how many pixels are bad. A pixel is bad when any of its channels differs by more than
// tol, or when only one image has it. diff is a dimmed copy of got with the bad pixels in red.
func Diff(want, got *image.RGBA, tol uint8) (bad int, diff *image.RGBA) {
	diff = image.NewRGBA(want.Rect.Union(got.Rect))
	for y := diff.Rect.Min.Y; y < diff.Rect.Max.Y; y++ {
		for x := diff.Rect.Min.X; x < diff.Rect.Max.X; x++ {
			p := image.Pt(x, y)
			w, g := want.RGBAAt(x, y), got.RGBAAt(x, y)
			off := max(absDiff(w.R, g.R), absDiff(w.G, g.G), absDiff(w.B, g.B), absDiff(w.A, g.A))
			if off > tol || p.In(want.Rect) != p.In(got.Rect) {
				bad++
				diff.SetRGBA(x, y, badPixel)
				continue
			}
			diff.SetRGBA(x, y, color.RGBA{g.R / 3, g.G / 3, g.B / 3, 255})
		}
	}
	return bad, diff
}

func absDiff(a, b uint8) uint8 { return max(a, b) - min(a, b) }
