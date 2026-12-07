//go:build golden

package kit

import (
	"image"
	"image/color"
	"image/draw"
	"testing"

	"tradecraft/internal/desktop/goldentest"
	"tradecraft/internal/desktop/theme"
)

// TestGallerySheet writes one picture of the gallery to look at, with -golden-local: in the dark and the
// light theme, at 2× and at 1× with every pixel doubled, so that all four are the same size. A theme is a row,
// with 2× on the left.
//
//	GOLDEN_OUT=/tmp/out go test -tags golden ./internal/desktop/kit -run TestGallerySheet -golden-local
func TestGallerySheet(t *testing.T) {
	if !goldentest.Local() {
		t.Skip("the sheet is for looking at: run with -golden-local")
	}
	const width, gap = 760, 12 // dp of the page, px between the pictures
	var pages []*image.RGBA
	for _, tokens := range []theme.Tokens{theme.Dark, theme.Light} {
		for _, scale := range []int{2, 1} {
			page := Gallery(NewTheme(tokens, shaper))
			gtx := testContext(image.Pt(width*scale, 1<<16), float32(scale))
			size := page.Layout(gtx).Size
			img := goldentest.Render(t, gtx.Ops, size)
			if scale == 1 {
				img = enlarge(img, 2)
			}
			pages = append(pages, img)
		}
	}
	// A theme in each row: 2× on the left, 1× on the right.
	cell := pages[0].Rect.Size()
	sheet := image.NewRGBA(image.Rectangle{Max: image.Pt(2*cell.X+3*gap, 2*cell.Y+3*gap)})
	draw.Draw(sheet, sheet.Rect, image.NewUniform(color.RGBA{128, 128, 128, 255}), image.Point{}, draw.Src)
	for i, p := range pages {
		at := image.Pt(gap+i%2*(cell.X+gap), gap+i/2*(cell.Y+gap))
		draw.Draw(sheet, p.Rect.Add(at), p, image.Point{}, draw.Src)
	}
	goldentest.Check(t, "testdata/golden", "gallery-sheet", sheet)
}

// enlarge repeats every pixel n times each way.
func enlarge(src *image.RGBA, n int) *image.RGBA {
	dst := image.NewRGBA(image.Rectangle{Max: src.Rect.Size().Mul(n)})
	for y := range dst.Rect.Dy() {
		for x := range dst.Rect.Dx() {
			dst.SetRGBA(x, y, src.RGBAAt(x/n, y/n))
		}
	}
	return dst
}
