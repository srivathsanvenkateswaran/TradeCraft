package goldentest

import (
	"image"
	"image/color"
	"testing"
)

func TestDiffImages(t *testing.T) {
	a := image.NewRGBA(image.Rect(0, 0, 100, 100))
	b := image.NewRGBA(a.Rect)
	b.Pix[0] = 2 // within tolerance
	if bad, _ := Diff(a, b, 2); bad != 0 {
		t.Fatal(bad)
	}
	b.Pix[4] = 3 // one pixel off by 3
	if bad, _ := Diff(a, b, 2); bad != 1 {
		t.Fatal(bad)
	}
}

func TestDiffImagesCountsPixelsNotChannels(t *testing.T) {
	a := image.NewRGBA(image.Rect(0, 0, 4, 3))
	b := image.NewRGBA(a.Rect)
	a.SetRGBA(1, 1, color.RGBA{200, 100, 50, 255})
	b.SetRGBA(1, 1, color.RGBA{100, 200, 50, 255}) // red is lower, green is higher
	b.SetRGBA(3, 2, color.RGBA{A: 9})              // only alpha differs
	bad, diff := Diff(a, b, 2)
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
		bad, diff := Diff(p[0], p[1], 2)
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
		{"many in one place, off by 4", off(4), true},
		{"many in one place, off by 5", off(5), false},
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
