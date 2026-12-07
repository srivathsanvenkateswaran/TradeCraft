//go:build golden

package icons

import (
	"image"
	"image/color"
	"image/draw"
	"testing"

	"gioui.org/op"
	"gioui.org/op/paint"
	"gioui.org/unit"

	"tradecraft/internal/desktop/goldentest"
	"tradecraft/internal/desktop/theme"
)

var sheetSizes = []unit.Dp{14, 18, 28}

const sheetCell = 36 // dp: the largest icon and 4 around it

// drawStrip draws every icon, one in a column, at each of sheetSizes, one in a row.
func drawStrip(t *testing.T, tokens theme.Tokens, scale int) *image.RGBA {
	size := image.Pt(len(all)*sheetCell, len(sheetSizes)*sheetCell).Mul(scale)
	gtx := testContext(float32(scale))
	paint.Fill(gtx.Ops, tokens.Panel)
	for row, dp := range sheetSizes {
		for col, named := range all {
			at := image.Pt(col*sheetCell+4, row*sheetCell+4).Mul(scale)
			stack := op.Offset(at).Push(gtx.Ops)
			named.icon.Draw(gtx, dp, tokens.Text)
			stack.Pop()
		}
	}
	return goldentest.Render(t, gtx.Ops, size)
}

// TestContactSheet writes one picture of all icons to look at, with -golden-local: at 14, 18 and 28
// dp, at 1× and 2×, on the light and the dark panel. Each strip is there as it is drawn and enlarged, a
// pixel of 1× to eight and a pixel of 2× to four, so the two are the same size. The icons are in the
// order of their names.
//
//	GOLDEN_OUT=/tmp/out go test -tags golden ./internal/desktop/icons -run TestContactSheet -golden-local
func TestContactSheet(t *testing.T) {
	if !goldentest.Local() {
		t.Skip("the sheet is for looking at: run with -golden-local")
	}
	const gap = 12
	var strips []*image.RGBA
	for _, tokens := range []theme.Tokens{theme.Light, theme.Dark} {
		for _, scale := range []int{1, 2} {
			strip := drawStrip(t, tokens, scale)
			strips = append(strips, strip, enlarge(strip, 8/scale))
		}
	}
	size := image.Pt(0, gap)
	for _, s := range strips {
		size = image.Pt(max(size.X, s.Rect.Dx()+2*gap), size.Y+s.Rect.Dy()+gap)
	}
	sheet := image.NewRGBA(image.Rectangle{Max: size})
	draw.Draw(sheet, sheet.Rect, image.NewUniform(color.RGBA{128, 128, 128, 255}), image.Point{}, draw.Src)
	y := gap
	for _, s := range strips {
		draw.Draw(sheet, s.Rect.Add(image.Pt(gap, y)), s, image.Point{}, draw.Src)
		y += s.Rect.Dy() + gap
	}
	goldentest.Check(t, "testdata/golden", "sheet", sheet)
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

// drawOne draws an icon alone, 4 px from the corner of a square that is 8 px larger than it.
func drawOne(t *testing.T, ic *Icon, px int, col, bg color.NRGBA) *image.RGBA {
	gtx := testContext(1)
	paint.Fill(gtx.Ops, bg)
	stack := op.Offset(image.Pt(4, 4)).Push(gtx.Ops)
	ic.Draw(gtx, unit.Dp(px), col)
	stack.Pop()
	return goldentest.Render(t, gtx.Ops, image.Pt(px+8, px+8))
}

var (
	black = color.NRGBA{A: 255}
	white = color.NRGBA{R: 255, G: 255, B: 255, A: 255}
)

// Where two lines cross, where a line bends and in the middle of a dot, the pieces of the stroke
// overlap (see strokeLine). The icon is as solid there as in the middle of a line, also in a colour
// that is half transparent: the pieces don't cancel each other out, and don't add up to more.
func TestCrossingLinesAreSolid(t *testing.T) {
	for _, tc := range []struct {
		name     string
		icon     *Icon
		at, line image.Point // in the box of 24: where pieces overlap, and the middle of a line
	}{
		{"Close", Close, image.Pt(12, 12), image.Pt(8, 8)},
		{"ChevronDown", ChevronDown, image.Pt(12, 14), image.Pt(9, 12)},
		{"More", More, image.Pt(12, 12), image.Pt(5, 12)},
		{"Plus", Plus, image.Pt(12, 12), image.Pt(12, 8)},
	} {
		for _, col := range []color.NRGBA{white, {R: 255, G: 255, B: 255, A: 128}} {
			const px = 96 // 4 px for each unit, and a stroke of 6.4 px
			img := drawOne(t, tc.icon, px, col, black)
			at := func(p image.Point) uint8 { return img.RGBAAt(4+p.X*px/24, 4+p.Y*px/24).G }
			if got, want := at(tc.at), at(tc.line); max(got, want)-min(got, want) > 2 || want < 100 {
				t.Errorf("%s in %v: %d where its pieces overlap, %d in the middle of a line", tc.name, col, got, want)
			}
		}
	}
}

// A horizontal or vertical line covers whole pixels, on the light panel and on the dark one: the
// cross's lines are in the icon's colour for as many pixels as the stroke is wide, and the pixels next
// to them are the panel's.
func TestStraightLinesAreSharp(t *testing.T) {
	near := func(a color.RGBA, b color.NRGBA, tol uint8) bool {
		return max(a.R, b.R)-min(a.R, b.R) <= tol && max(a.G, b.G)-min(a.G, b.G) <= tol && max(a.B, b.B)-min(a.B, b.B) <= tol
	}
	for _, tokens := range []theme.Tokens{theme.Light, theme.Dark} {
		for _, tc := range []struct {
			px, first, wide int // the first pixel of the vertical line, and how many it is wide
		}{{14, 7, 1}, {18, 9, 1}, {28, 13, 2}, {36, 17, 2}, {42, 20, 3}, {56, 26, 4}} {
			img := drawOne(t, Plus, tc.px, tokens.Text, tokens.Panel)
			// A row and a column between the icon's edge and its middle, where the lines' round ends
			// aren't: across the vertical line and the horizontal one.
			for _, down := range []bool{false, true} {
				at := func(i int) color.RGBA {
					if down {
						return img.RGBAAt(4+tc.px*3/8, 4+i)
					}
					return img.RGBAAt(4+i, 4+tc.px*3/8)
				}
				for i := tc.first - 2; i < tc.first+tc.wide+2; i++ {
					want, what, tol := tokens.Panel, "the panel", uint8(1)
					if i >= tc.first && i < tc.first+tc.wide {
						// Within 2: the light theme's line is black, and next to black a step of 255 is so
						// little of a pixel that Mesa's full pixels of it are {2 2 2}.
						want, what, tol = tokens.Text, "the line", 2
					}
					if got := at(i); !near(got, want, tol) {
						t.Errorf("%s at %d px, down %v: pixel %d is %v, want %s's %v", tokens.Name, tc.px, down, i, got, what, want)
					}
				}
			}
		}
	}
}

// An icon leaves next to nothing of its colour away from its lines, on the dark panel, where it shows
// most. With clip.Stroke the eye at 56 px had streaks of up to 13 of 255 below its lines (see strokeLine).
func TestLinesLeaveNoHaze(t *testing.T) {
	bg := theme.Dark.Panel
	off := func(c color.RGBA) int { // how far a pixel is from the panel, over the three channels
		return int(max(c.R, bg.R)-min(c.R, bg.R)) + int(max(c.G, bg.G)-min(c.G, bg.G)) + int(max(c.B, bg.B)-min(c.B, bg.B))
	}
	for _, named := range all {
		for _, px := range []int{14, 18, 28, 36, 56} {
			img := drawOne(t, named.icon, px, theme.Dark.Text, bg)
			// A pixel is away from the lines if nothing within 2 px of it is more than faintly coloured.
			const faint = 100
			worst, n := 0, 0
			for y := 2; y < img.Rect.Dy()-2; y++ {
				for x := 2; x < img.Rect.Dx()-2; x++ {
					v := off(img.RGBAAt(x, y))
					if v == 0 {
						continue
					}
					away := true
					for dy := -2; dy <= 2 && away; dy++ {
						for dx := -2; dx <= 2 && away; dx++ {
							away = off(img.RGBAAt(x+dx, y+dy)) < faint
						}
					}
					if away {
						worst, n = max(worst, v), n+1
					}
				}
			}
			if worst > 9 {
				t.Errorf("%s at %d px: %d pixels away from its lines are coloured, by up to %d of 765", named.name, px, n, worst)
			}
		}
	}
}
