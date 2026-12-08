package shell

import (
	"image"
	"image/color"

	"gioui.org/layout"
	"gioui.org/op/clip"
	"gioui.org/op/paint"

	"tradecraft/internal/desktop/theme"
)

// Logo draws docs/BRAND.md's mark with its top left corner at at, size px large: a T whose stem is a
// candlestick, white on a #2962ff tile. It is the same in both themes.
func Logo(gtx layout.Context, at image.Point, size int) {
	tile, white := theme.Hex("#2962ff"), color.NRGBA{R: 255, G: 255, B: 255, A: 255}
	s := float32(size) / 32
	r := func(x, y, w, h, rad float32) clip.RRect {
		rr := int(rad * s)
		return clip.RRect{Rect: image.Rect(at.X+int(x*s), at.Y+int(y*s), at.X+int((x+w)*s), at.Y+int((y+h)*s)), NW: rr, NE: rr, SW: rr, SE: rr}
	}
	paint.FillShape(gtx.Ops, tile, r(0, 0, 32, 32, 7).Op(gtx.Ops))
	paint.FillShape(gtx.Ops, white, r(6, 6, 20, 4.5, 1.5).Op(gtx.Ops))
	paint.FillShape(gtx.Ops, white, r(15, 9, 2, 18, 1).Op(gtx.Ops))
	paint.FillShape(gtx.Ops, white, r(12, 14, 8, 8, 1.5).Op(gtx.Ops))
}
