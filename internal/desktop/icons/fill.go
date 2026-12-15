package icons

import (
	"image"
	"image/color"
	"strings"

	"gioui.org/f32"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
	"gioui.org/unit"
)

// DrawFilled draws the icon as Draw does and fills what its closed subpaths enclose: the star of
// something that is starred. An open subpath is only stroked.
//
// The fill and the stroke are two shapes that overlap, so col should have no transparency: where both
// are, a colour that has some would be drawn twice.
func (ic *Icon) DrawFilled(gtx layout.Context, size unit.Dp, col color.NRGBA) layout.Dimensions {
	px := gtx.Dp(size)
	if px <= 0 {
		return layout.Dimensions{}
	}
	fill := fills.Path(iconAt{ic, px}, func(o *op.Ops) clip.PathSpec {
		var buf [192]f32.Point
		pts, _, _ := ic.fit(buf[:0], px)
		var p clip.Path
		p.Begin(o)
		i, filled := 0, false
		for v := 0; v < len(ic.verbs); v++ {
			switch ic.verbs[v] {
			case 'M':
				// Only a subpath that closes before the next one starts has an inside.
				rest := ic.verbs[v+1:]
				if end := strings.IndexByte(rest, 'M'); end >= 0 {
					rest = rest[:end]
				}
				if filled = strings.IndexByte(rest, 'Z') >= 0; filled {
					p.MoveTo(pts[i])
				}
				i++
			case 'L':
				if filled {
					p.LineTo(pts[i])
				}
				i++
			case 'C':
				if filled {
					p.CubeTo(pts[i], pts[i+1], pts[i+2])
				}
				i += 3
			case 'Z':
				if filled {
					p.Close()
				}
				filled = false
			}
		}
		return p.End()
	})
	paint.FillShape(gtx.Ops, col, clip.Outline{Path: fill}.Op())
	ic.Draw(gtx, size, col)
	return layout.Dimensions{Size: image.Pt(px, px)}
}
