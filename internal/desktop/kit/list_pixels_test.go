//go:build golden

package kit

import (
	"image"
	"image/color"
	"image/draw"
	"testing"

	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/paint"

	"tradecraft/internal/desktop/goldentest"
	"tradecraft/internal/desktop/kit/kittest"
	"tradecraft/internal/desktop/theme"
)

func solid(c color.NRGBA) color.RGBA { return color.RGBA{c.R, c.G, c.B, c.A} }

// pixelAt checks one pixel of a picture at scale, given in dp.
func pixelAt(t *testing.T, img *image.RGBA, scale, x, y int, what string, want color.NRGBA) {
	t.Helper()
	if got := img.RGBAAt(x*scale+scale/2, y*scale+scale/2); got != solid(want) {
		t.Errorf("at %d×, %s at (%d,%d) is %v, want %v", scale, what, x, y, got, solid(want))
	}
}

// The thumb shows while the pointer is over the list, and while it is dragged.
func TestScrollbarShowsOnHover(t *testing.T) {
	for _, scale := range []int{1, 2} {
		th := NewTheme(theme.Dark, shaper)
		size := image.Pt(300, 400).Mul(scale)
		l := &List{RowHeight: 32, Selected: -1}
		n := 100
		w := kittest.New(t, size, float32(scale), func(gtx layout.Context) {
			paint.Fill(gtx.Ops, th.Bg)
			gtx.Constraints = layout.Constraints{Max: image.Pt(size.X, 320*scale)}
			l.Layout(gtx, th, n, func(gtx layout.Context, i int, _ RowState) layout.Dimensions { return layout.Dimensions{} })
		})
		s := float32(scale)
		check := func(when string, y int, want color.NRGBA) {
			t.Helper()
			pixelAt(t, goldentest.Render(t, w.Ops(), size), scale, 296, y, when, want)
		}
		check("the bar without the pointer", 16, th.Bg)
		w.Move(50*s, 100*s)
		check("the thumb with the pointer over the list", 16, th.Scroll)
		check("the bar under the thumb", 40, th.Bg)
		w.Scroll(50*s, 100*s, 0, 1440*s/wheelPx(1, s))
		check("the thumb's old place", 16, th.Bg)
		check("the thumb in the middle", 160, th.Scroll)
		w.Move(50*s, 390*s)
		check("the bar with the pointer below the list", 160, th.Bg)
		w.Move(50*s, 100*s)
		n = 5
		w.Frame()
		check("the bar of a list that is all in view", 16, th.Bg)
	}
}

// A row's fill has round corners and all of the width, and so has a table's, but with a line below.
func TestRowPixels(t *testing.T) {
	th := NewTheme(theme.Light, shaper)
	for _, scale := range []int{1, 2} {
		size := image.Pt(200, 100).Mul(scale)
		l := &List{RowHeight: 32, Selected: 1}
		w := kittest.New(t, size, float32(scale), func(gtx layout.Context) {
			paint.Fill(gtx.Ops, th.Bg)
			l.Layout(gtx, th, 3, func(gtx layout.Context, i int, _ RowState) layout.Dimensions { return layout.Dimensions{} })
		})
		w.Move(50, 10)
		img := goldentest.Render(t, w.Ops(), size)
		pixelAt(t, img, scale, 100, 0, "the hovered row", th.Hover)
		pixelAt(t, img, scale, 0, 16, "its left edge", th.Hover)
		pixelAt(t, img, scale, 199, 48, "the selected row's right edge", th.Hover)
		pixelAt(t, img, scale, 100, 70, "the next row", th.Bg)
		if c := img.RGBAAt(0, 32*scale); c == solid(th.Hover) {
			t.Errorf("at %d×: the corner of a row isn't round", scale)
		}

		tab := &Table{Cols: []Col{{Title: "Symbol"}}, Header: true, SortBy: -1, List: List{Selected: 1}}
		w = kittest.New(t, size, float32(scale), func(gtx layout.Context) {
			paint.Fill(gtx.Ops, th.Bg)
			tab.Layout(gtx, th, 2, func(gtx layout.Context, _, _ int, _ RowState) layout.Dimensions { return layout.Dimensions{} })
		})
		img = goldentest.Render(t, w.Ops(), size)
		// The header is 28 dp with its line, and a row 30 dp and its line, as tradingview.com's watchlist.
		pixelAt(t, img, scale, 150, 26, "the header", th.Bg)
		pixelAt(t, img, scale, 150, 27, "the line below the header", th.Border)
		pixelAt(t, img, scale, 150, 28, "the first row", th.Bg)
		pixelAt(t, img, scale, 150, 58, "the line below it", th.Border)
		pixelAt(t, img, scale, 0, 59, "the selected row's corner", th.Hover)
		pixelAt(t, img, scale, 150, 88, "the selected row", th.Hover)
		pixelAt(t, img, scale, 150, 89, "the line below it", th.Border)
	}
}

// TestListSheet writes a picture of the lists' and tables' states to look at, with -golden-local. The columns
// are the dark theme at 2× and at 1× with every pixel doubled, and then the light one.
//
//	GOLDEN_OUT=/tmp/out go test -tags golden ./internal/desktop/kit -run TestListSheet -golden-local
func TestListSheet(t *testing.T) {
	if !goldentest.Local() {
		t.Skip("the sheet is for looking at: run with -golden-local")
	}
	window := func(tokens theme.Tokens, scale int, do func(w *kittest.Window, s float32)) *image.RGBA {
		g := &GalleryPage{th: NewTheme(tokens, shaper)}
		inner := g.lists()
		size := image.Pt(700, 270).Mul(scale)
		w := kittest.New(t, size, float32(scale), func(gtx layout.Context) {
			paint.Fill(gtx.Ops, g.th.Bg)
			defer op.Offset(image.Pt(0, gtx.Dp(9))).Push(gtx.Ops).Pop()
			inner(gtx)
		})
		do(w, float32(scale))
		return goldentest.Render(t, w.Ops(), size)
	}
	const table = galleryCaption + 300 + 24 // where it starts
	states := []func(w *kittest.Window, s float32){
		func(w *kittest.Window, s float32) {},
		func(w *kittest.Window, s float32) { w.Move(120*s, 60*s) },
		func(w *kittest.Window, s float32) {
			w.Move(120*s, 100*s)
			w.Scroll(120*s, 100*s, 0, 50*s/wheelPx(1, s))
		},
		func(w *kittest.Window, s float32) { w.Move((table+60)*s, 80*s) },
		func(w *kittest.Window, s float32) {
			w.Click((table+200)*s, 20*s) // the prices' title
			w.Move((table+60)*s, 100*s)
			w.Scroll((table+60)*s, 100*s, 0, 45*s/wheelPx(1, s))
		},
		func(w *kittest.Window, s float32) {
			w.Click((table+30)*s, 20*s)
			w.Click((table+30)*s, 20*s)
		},
	}
	const gap = 8
	cell := image.Pt(1400, 540)
	sheet := image.NewRGBA(image.Rect(0, 0, 4*(cell.X+gap)+gap, len(states)*(cell.Y+gap)+gap))
	draw.Draw(sheet, sheet.Rect, image.NewUniform(color.RGBA{128, 128, 128, 255}), image.Point{}, draw.Src)
	for row, do := range states {
		for col, c := range []struct {
			tokens theme.Tokens
			scale  int
		}{{theme.Dark, 2}, {theme.Dark, 1}, {theme.Light, 2}, {theme.Light, 1}} {
			img := window(c.tokens, c.scale, do)
			if c.scale == 1 {
				img = enlarge(img, 2)
			}
			draw.Draw(sheet, image.Rectangle{Max: cell}.Add(image.Pt(gap+col*(cell.X+gap), gap+row*(cell.Y+gap))), img, image.Point{}, draw.Src)
		}
	}
	goldentest.Check(t, "testdata/golden", "list-sheet", sheet)
}
