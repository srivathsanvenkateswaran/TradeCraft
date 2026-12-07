//go:build golden

package kit

import (
	"image"
	"image/color"
	"math"
	"testing"

	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/paint"
	"gioui.org/text"
	"gioui.org/widget"

	"tradecraft/internal/desktop/goldentest"
	"tradecraft/internal/desktop/theme"
)

// The shadow of a card on the window's background is what a browser shows for TradingView's box-shadow, 0 3px
// 9px and 0 0 2px. The wanted values aren't from a screenshot: beside a straight edge, a browser's shadow
// is its colour times half of erfc(d / (σ√2)), d outside the edge and σ half the blur's length.
func TestShadowIsLikeTheBrowsers(t *testing.T) {
	card := image.Rect(60, 60, 340, 220)
	for _, tokens := range []theme.Tokens{theme.Dark, theme.Light} {
		// want is the background's green d px outside the card's edge. down is 1 below the card, where the
		// larger layer is 3 px nearer.
		want := func(d, down float64) int {
			layer := func(alpha, blur, d float64) float64 { return alpha * math.Erfc(d/(blur/2)/math.Sqrt2) / 2 }
			a1, a2 := layer(tokens.ShadowAlpha, shadowBlur, d-shadowDown*down), layer(tokens.ShadowEdgeAlpha, edgeBlur, d)
			return int(math.Round(float64(tokens.Bg.G) * (1 - a1) * (1 - a2)))
		}
		for _, scale := range []int{1, 2} {
			th := NewTheme(tokens, shaper)
			size := image.Pt(400, 300).Mul(scale)
			gtx := testContext(size, float32(scale))
			paint.Fill(gtx.Ops, th.Bg)
			Shadow(gtx, th, image.Rectangle{Min: card.Min.Mul(scale), Max: card.Max.Mul(scale)}, 8*scale)
			img := goldentest.Render(t, gtx.Ops, size)
			for i := range 14 * scale { // every pixel out from the middle of the bottom and of the left side
				d := (float64(i) + 0.5) / float64(scale)
				for _, c := range []struct {
					where string
					at    image.Point
					want  int
				}{
					{"below", image.Pt(200*scale, 220*scale+i), want(d, 1)},
					{"left", image.Pt(60*scale-1-i, 140*scale), want(d, 0)},
				} {
					if got := int(img.RGBAAt(c.at.X, c.at.Y).G); max(got, c.want)-min(got, c.want) > 2 {
						t.Errorf("%s at %dx, %s: %v is %d, a browser's is %d", th.Name, scale, c.where, c.at, got, c.want)
					}
				}
			}
			// The rectangles meet without a line between them, also in the corner, where their edges are
			// antialiased: from outside to the card it gets darker, or lighter by one step of 255 at most.
			last := int(th.Bg.G)
			for i := range 60 * scale {
				got := int(img.RGBAAt(i, 284*scale-i).G)
				if got > last+1 {
					t.Errorf("%s at %dx: (%d,%d) is %d after %d further outside", th.Name, scale, i, 284*scale-i, got, last)
				}
				last = min(last, got)
			}
		}
	}
}

// Over the dark theme's black a shadow can't show. It still darkens what else is under it, such as a candle
// beside a menu.
func TestDarkShadowDarkensWhatIsNotTheBackground(t *testing.T) {
	th := NewTheme(theme.Dark, shaper)
	size := image.Pt(100, 100)
	gtx := testContext(size, 1)
	paint.Fill(gtx.Ops, th.Up)
	Shadow(gtx, th, image.Rect(30, 30, 70, 60), 6)
	img := goldentest.Render(t, gtx.Ops, size)
	if far := img.RGBAAt(5, 5); far != (color.RGBA{th.Up.R, th.Up.G, th.Up.B, 255}) {
		t.Errorf("far from the card the fill is %v", far)
	}
	if near := int(img.RGBAAt(50, 61).G); near > int(th.Up.G)*3/4 { // a browser's is about a third: Gio blends in linear light
		t.Errorf("2 px below the card the fill's green is %d of %d", near, th.Up.G)
	}
}

// A border is whole pixels wide, inside its rectangle, and has the corners of a fill with the same radius.
func TestBorderPixels(t *testing.T) {
	line, bg := color.NRGBA{R: 255, A: 255}, color.NRGBA{B: 255, A: 255}
	on, off := color.RGBA{R: 255, A: 255}, color.RGBA{B: 255, A: 255}
	size := image.Pt(80, 60)
	r := image.Rect(10, 10, 70, 50)
	for _, scale := range []float32{1, 1.5, 2, 3} {
		for _, radius := range []int{0, 4, 100} {
			render := func(draw func(ops *op.Ops)) *image.RGBA {
				var ops op.Ops
				paint.Fill(&ops, bg)
				draw(&ops)
				return goldentest.Render(t, &ops, size)
			}
			width := max(1, int(scale+0.5))
			got := render(func(ops *op.Ops) {
				gtx := testContext(size, scale)
				gtx.Ops = ops
				Border(gtx, r, radius, line)
			})
			want := render(func(ops *op.Ops) {
				gtx := testContext(size, scale)
				gtx.Ops = ops
				Fill(gtx, r, radius, line)
				Fill(gtx, r.Inset(width), max(0, min(radius, 20)-width), bg)
			})
			// The corners' edges are blended once here and twice there.
			if bad, _ := goldentest.Diff(want, got, 40); bad > 0 {
				t.Errorf("%gx, radius %d: %d pixels aren't like a fill in a fill", scale, radius, bad)
			}
			for _, c := range []struct {
				p    image.Point
				want color.RGBA
			}{
				{image.Pt(40, 9), off}, {image.Pt(40, 10), on}, {image.Pt(40, 9+width), on}, {image.Pt(40, 10+width), off},
				{image.Pt(40, 50), off}, {image.Pt(40, 49), on}, {image.Pt(40, 50-width), on}, {image.Pt(40, 49-width), off},
			} {
				if g := got.RGBAAt(c.p.X, c.p.Y); g != c.want {
					t.Errorf("%gx, radius %d: %v is %v, want %v", scale, radius, c.p, g, c.want)
				}
			}
		}
	}
}

// Rectangles that have no room for the radius or the line are filled as far as they go.
func TestTinyShapes(t *testing.T) {
	col := color.NRGBA{R: 255, A: 255}
	size := image.Pt(20, 20)
	for _, r := range []image.Rectangle{{}, image.Rect(5, 5, 5, 9), image.Rect(5, 5, 6, 6), image.Rect(5, 5, 8, 7), image.Rect(5, 5, 9, 9)} {
		for name, draw := range map[string]func(ops *op.Ops){
			"Fill":   func(ops *op.Ops) { gtx := testContext(size, 2); gtx.Ops = ops; Fill(gtx, r, 0, col) },
			"Border": func(ops *op.Ops) { gtx := testContext(size, 2); gtx.Ops = ops; Border(gtx, r, 0, col) },
		} {
			var ops op.Ops
			paint.Fill(&ops, color.NRGBA{A: 255})
			draw(&ops)
			img := goldentest.Render(t, &ops, size)
			for y := range size.Y {
				for x := range size.X {
					if on := img.RGBAAt(x, y).R == 255; on != image.Pt(x, y).In(r) {
						t.Fatalf("%s of %v: (%d,%d) is filled: %v", name, r, x, y, on)
					}
				}
			}
		}
	}
}

// The text has the pixels of Gio's own label, also where it is cut off and where it has more than one path.
func TestLabelPixelsAreLikeGios(t *testing.T) {
	const s = "EMA 200 of the average of high, low and close, 1 day"
	th := NewTheme(theme.Dark, shaper)
	size := image.Pt(800, 60)
	for _, scale := range []float32{1, 1.5, 2} {
		for _, width := range []int{780, 150} {
			render := func(label func(gtx layout.Context)) *image.RGBA {
				gtx := testContext(image.Pt(width, 1<<20), scale)
				paint.Fill(gtx.Ops, th.Bg)
				label(gtx)
				return goldentest.Render(t, gtx.Ops, size)
			}
			var base int
			got := render(func(gtx layout.Context) {
				defer op.Offset(image.Pt(7, 11)).Push(gtx.Ops).Pop()
				d := th.Label(gtx, s, Body, th.Text)
				base = 11 + d.Size.Y - d.Baseline
			})
			want := render(func(gtx layout.Context) {
				m := op.Record(gtx.Ops)
				paint.ColorOp{Color: th.Text}.Add(gtx.Ops)
				col := m.Stop()
				m = op.Record(gtx.Ops)
				d := widget.Label{MaxLines: 1, WrapPolicy: text.WrapGraphemes}.Layout(gtx, th.Shaper, th.Font, 13, s, col)
				call := m.Stop()
				defer op.Offset(image.Pt(7, base-(d.Size.Y-d.Baseline))).Push(gtx.Ops).Pop()
				call.Add(gtx.Ops)
			})
			if bad, _ := goldentest.Diff(want, got, 0); bad > 0 {
				t.Errorf("%gx in %d px: %d pixels differ", scale, width, bad)
			}
			if ink, _ := goldentest.Diff(render(func(layout.Context) {}), got, 0); ink < 300 {
				t.Errorf("%gx in %d px: the text has only %d pixels", scale, width, ink)
			}
		}
	}
}
