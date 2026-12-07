//go:build golden

package kit

import (
	"image"
	"image/color"
	"testing"

	"gioui.org/layout"
	"gioui.org/op/paint"
	"gioui.org/unit"

	"tradecraft/internal/desktop/goldentest"
	"tradecraft/internal/desktop/theme"
)

// Marked draws Label's pixels, with the marked runes in their colour and nothing else in it.
func TestMarkedPixels(t *testing.T) {
	const s = "Ethereum / TetherUS"
	th := NewTheme(theme.Dark, shaper)
	red := color.NRGBA{R: 255, A: 255}
	for _, scale := range []float32{1, 2} {
		render := func(label func(gtx layout.Context) layout.Dimensions) (*image.RGBA, layout.Dimensions) {
			gtx := testContext(image.Pt(400, 1<<20), scale)
			paint.Fill(gtx.Ops, th.Bg)
			d := label(gtx)
			return goldentest.Render(t, gtx.Ops, image.Pt(400, 40).Mul(int(scale))), d
		}
		plain, pd := render(func(gtx layout.Context) layout.Dimensions { return th.Label(gtx, s, Large, th.Text) })
		same, sd := render(func(gtx layout.Context) layout.Dimensions { return th.Marked(gtx, s, Large, th.Text, 0, 0, red) })
		if bad, _ := goldentest.Diff(plain, same, 0); bad > 0 || pd != sd {
			t.Errorf("%gx: Marked with nothing marked differs from Label in %d pixels, %v and %v", scale, bad, pd, sd)
		}
		// "Eth" is red, the rest is the text's colour.
		marked, _ := render(func(gtx layout.Context) layout.Dimensions { return th.Marked(gtx, s, Large, th.Text, 0, 3, red) })
		eth := th.Measure(testContext(image.Pt(400, 100), scale), "Eth", Large).X
		reds, others := 0, 0
		for y := 0; y < marked.Bounds().Dy(); y++ {
			for x := 0; x < marked.Bounds().Dx(); x++ {
				c := marked.RGBAAt(x, y)
				switch {
				case c.R > 100 && c.G < 40 && c.B < 40:
					if x > eth+1 {
						t.Fatalf("%gx: a red pixel at %d, after the mark's end at %d", scale, x, eth)
					}
					reds++
				case c.G > 100:
					others++
				}
			}
		}
		if reds < 30 || others < 100 {
			t.Errorf("%gx: %d red pixels and %d of the text's colour", scale, reds, others)
		}
	}
}

// A bare field draws no line and no ring, with or without the focus: only its text and caret.
func TestBareFieldPixels(t *testing.T) {
	for _, tokens := range []theme.Tokens{theme.Dark, theme.Light} {
		th := NewTheme(tokens, shaper)
		for _, focus := range []bool{false, true} {
			img := fieldPicture(t, tokens, image.Pt(240, 56), 1, &TextField{Size: Search, Bare: true}, focus, nil)
			// The field is 8 dp from the window's edges, 224 × 40: with no text, every pixel is the ground
			// the picture is on, except a focused field's caret at its left edge.
			bg := th.Panel2
			for y := 0; y < img.Bounds().Dy(); y++ {
				for x := 0; x < img.Bounds().Dx(); x++ {
					if c := img.RGBAAt(x, y); (c.R != bg.R || c.G != bg.G || c.B != bg.B) && !(focus && x <= 10) {
						t.Fatalf("%s, focus %v: the pixel at %d, %d is %v, not the ground %v", tokens.Name, focus, x, y, c, bg)
					}
				}
			}
		}
	}
}

// Inset keeps a selected row's fill that far inside the row's sides.
func TestListInsetPixels(t *testing.T) {
	th := NewTheme(theme.Light, shaper)
	for _, inset := range []int{0, 12} {
		l := &List{Selected: 0, RowHeight: 58, Inset: unit.Dp(inset)}
		gtx := testContext(image.Pt(300, 200), 1)
		paint.Fill(gtx.Ops, th.Bg)
		l.Layout(gtx, th, 3, func(gtx layout.Context, i int, st RowState) layout.Dimensions {
			return layout.Dimensions{Size: gtx.Constraints.Max}
		})
		img := goldentest.Render(t, gtx.Ops, image.Pt(300, 200))
		is := func(x, y int, c color.NRGBA) bool {
			p := img.RGBAAt(x, y)
			return p.R == c.R && p.G == c.G && p.B == c.B
		}
		if !is(inset+10, 29, th.Hover) || !is(300-inset-10, 29, th.Hover) {
			t.Errorf("inset %d: the fill isn't %d dp inside the row", inset, inset)
		}
		if inset > 0 && (!is(inset-2, 29, th.Bg) || !is(300-inset+1, 29, th.Bg)) {
			t.Errorf("inset %d: the fill reaches the row's sides", inset)
		}
		if !is(150, 58+29, th.Bg) {
			t.Error("the second row, which isn't selected, has a fill")
		}
	}
}
