package chart

import (
	"image"
	"image/color"
	"testing"
)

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
				diff.SetRGBA(x, y, color.RGBA{255, 0, 0, 255})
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
	red := color.RGBA{255, 0, 0, 255}
	for y := range 3 {
		for x := range 4 {
			want := x == 1 && y == 1 || x == 3 && y == 2
			if got := diff.RGBAAt(x, y) == red; got != want {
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
