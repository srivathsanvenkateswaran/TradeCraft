package chart

import (
	"image"
	"image/color"
	"testing"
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
	m.bad, m.diff = diffImages(want, got, goldenTol)
	m.total = m.diff.Rect.Dx() * m.diff.Rect.Dy()
	_, diff := diffImages(want, got, goldenTileTol)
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

// diffImages compares two images. A pixel is bad when any of its channels differs by more than
// tol, or when only one image has it. diff is a dimmed copy of got with the bad pixels in red.
func diffImages(want, got *image.RGBA, tol uint8) (bad int, diff *image.RGBA) {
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

func TestDiffImages(t *testing.T) {
	a := image.NewRGBA(image.Rect(0, 0, 100, 100))
	b := image.NewRGBA(a.Rect)
	b.Pix[0] = 2 // within tolerance
	if bad, _ := diffImages(a, b, 2); bad != 0 {
		t.Fatal(bad)
	}
	b.Pix[4] = 3 // one pixel off by 3
	if bad, _ := diffImages(a, b, 2); bad != 1 {
		t.Fatal(bad)
	}
}

func TestDiffImagesCountsPixelsNotChannels(t *testing.T) {
	a := image.NewRGBA(image.Rect(0, 0, 4, 3))
	b := image.NewRGBA(a.Rect)
	a.SetRGBA(1, 1, color.RGBA{200, 100, 50, 255})
	b.SetRGBA(1, 1, color.RGBA{100, 200, 50, 255}) // red is lower, green is higher
	b.SetRGBA(3, 2, color.RGBA{A: 9})              // only alpha differs
	bad, diff := diffImages(a, b, 2)
	if bad != 2 {
		t.Fatalf("%d bad pixels, want 2", bad)
	}
	for y := range 3 {
		for x := range 4 {
			want := x == 1 && y == 1 || x == 3 && y == 2
			if got := diff.RGBAAt(x, y) == badPixel; got != want {
				t.Errorf("(%d,%d) red is %v, want %v", x, y, got, want)
			}
		}
	}
}

// Pixels that only one of the images has are bad.
func TestDiffImagesOfOtherSizes(t *testing.T) {
	a := image.NewRGBA(image.Rect(0, 0, 10, 10))
	b := image.NewRGBA(image.Rect(0, 0, 12, 9))
	for _, p := range [][2]*image.RGBA{{a, b}, {b, a}} {
		bad, diff := diffImages(p[0], p[1], 2)
		if bad != 10+2*9 || diff.Rect != image.Rect(0, 0, 12, 10) {
			t.Fatalf("%d bad pixels in %v", bad, diff.Rect)
		}
	}
}

func TestMatchGolden(t *testing.T) {
	size := image.Rect(0, 0, 1000, 600)
	want := image.NewRGBA(size)
	fill := func(img *image.RGBA, r image.Rectangle) {
		for y := r.Min.Y; y < r.Max.Y; y++ {
			for x := r.Min.X; x < r.Max.X; x++ {
				img.SetRGBA(x, y, color.RGBA{209, 212, 220, 255})
			}
		}
	}
	every := func(step int) func(img *image.RGBA) {
		return func(img *image.RGBA) {
			for y := 0; y < size.Max.Y; y += step {
				for x := 0; x < size.Max.X; x += step {
					fill(img, image.Rect(x, y, x+1, y+1))
				}
			}
		}
	}
	patch := func(r image.Rectangle) func(img *image.RGBA) {
		return func(img *image.RGBA) { fill(img, r) }
	}
	off := func(by uint8) func(img *image.RGBA) { // a patch of 48 pixels
		return func(img *image.RGBA) {
			for i := range 48 {
				img.SetRGBA(100+i%8, 100+i/8, color.RGBA{by, by, by, 0})
			}
		}
	}
	for _, tc := range []struct {
		name   string
		change func(img *image.RGBA)
		ok     bool
	}{
		{"same", func(*image.RGBA) {}, true},
		{"single pixels within the limit", every(50), true},
		{"single pixels over the limit", every(30), false},
		{"a digit", patch(image.Rect(940, 100, 945, 108)), false},
		{"a digit where four tiles meet", patch(image.Rect(318, 316, 323, 324)), false},
		{"a digit where four half-step tiles meet", patch(image.Rect(334, 332, 339, 340)), false},
		{"a digit in the last corner", patch(image.Rect(995, 592, 1000, 600)), false},
		{"16 pixels in one place", patch(image.Rect(100, 100, 104, 104)), true},
		{"17 pixels in one place", patch(image.Rect(100, 100, 117, 101)), false},
		{"many in one place, off by 3", off(3), true},
		{"many in one place, off by 4", off(4), false},
	} {
		got := image.NewRGBA(size)
		tc.change(got)
		if m := matchGolden(want, got); m.ok != tc.ok {
			t.Errorf("%s: match is %v with %d bad pixels, %d in a tile", tc.name, m.ok, m.bad, m.tile)
		}
	}
	if matchGolden(want, image.NewRGBA(image.Rect(0, 0, 1000, 601))).ok {
		t.Error("an image of another size matches")
	}
}
