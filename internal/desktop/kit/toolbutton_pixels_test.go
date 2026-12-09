//go:build golden

package kit

import (
	"image"
	"image/color"
	"testing"

	"gioui.org/f32"
	"gioui.org/io/pointer"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/paint"

	"tradecraft/internal/desktop/goldentest"
	"tradecraft/internal/desktop/icons"
	"tradecraft/internal/desktop/kit/kittest"
	"tradecraft/internal/desktop/theme"
)

// The square behind a column button's icon, the strip and the icon in each state of the measurements' 24.2,
// in both themes: read where the square is beside the icon (x 10), on the strip right of its chevron (x 50)
// and on the plus's crossing in the icon's middle.
func TestToolButtonStates(t *testing.T) {
	for _, tokens := range []theme.Tokens{theme.Dark, theme.Light} {
		th := NewTheme(tokens, shaper)
		for _, c := range []struct {
			state                string
			active, on, open     bool
			pointer              image.Point // dp in the button; none for (0, 0)
			press                bool
			square, strip, icons color.NRGBA
		}{
			{"rest", false, false, false, image.Point{}, false, th.Bg, th.Bg, th.Text},
			{"under the pointer", false, false, false, image.Pt(20, 19), false, th.Hover, th.Bg, th.Text},
			{"active", true, false, false, image.Point{}, false, th.Border, th.Bg, th.Text},
			{"active under the pointer", true, false, false, image.Pt(20, 19), false, th.StarHover, th.Bg, th.Text},
			{"active and pressed", true, false, false, image.Pt(20, 19), true, th.StarHover, th.Bg, th.Text},
			{"open", false, false, true, image.Point{}, false, th.Border, th.Hover, th.Text},
			{"on", false, true, false, image.Point{}, false, th.ToggleOnBg, th.Bg, th.ToggleOnText},
			{"on under the pointer", false, true, false, image.Pt(20, 19), false, th.PrimaryHover, th.Bg, th.ToggleOnText},
			// Only the strip is filled: the square stays as it is (the comparison with tradingview.com).
			{"the strip under the pointer", false, false, false, image.Pt(46, 19), false, th.Bg, th.Hover, th.Text},
			{"the active button's strip under the pointer", true, false, false, image.Pt(46, 19), false, th.Border, th.Hover, th.Text},
		} {
			for _, scale := range []int{1, 2} {
				b := &ToolButton{Icon: icons.Plus, Tip: Tip{Name: "Cross"}, ArrowTip: Tip{Name: "Cursors"}, Active: c.active, On: c.on, Open: c.open}
				h := &Host{GOOS: "darwin"}
				th.Host = h
				size := image.Pt(100, 60).Mul(scale)
				w := kittest.New(t, size, float32(scale), func(gtx layout.Context) {
					paint.Fill(gtx.Ops, th.Bg)
					bgtx := gtx
					bgtx.Constraints.Min = image.Point{}
					off := op.Offset(image.Pt(0, 10*scale)).Push(gtx.Ops)
					b.Layout(bgtx, th)
					off.Pop()
					h.Layout(gtx, th)
				})
				if c.pointer != (image.Point{}) {
					x, y := float32(c.pointer.X*scale), float32((10+c.pointer.Y)*scale)
					w.Move(x, y)
					if c.press {
						w.Send(pointer.Event{Kind: pointer.Press, Source: pointer.Mouse, Buttons: pointer.ButtonPrimary, Position: f32.Pt(x, y)})
						w.Frame()
					}
				}
				img := goldentest.Render(t, w.Ops(), size)
				px := func(x, y int) color.NRGBA { // dp in the button, the middle of that dp
					c := img.RGBAAt(x*scale+scale/2, (10+y)*scale+scale/2)
					return color.NRGBA{R: c.R, G: c.G, B: c.B, A: 255}
				}
				for _, p := range []struct {
					what string
					x, y int
					want color.NRGBA
				}{
					{"the square", 10, 19, c.square},
					{"the strip", 50, 19, c.strip},
					{"the icon", 26, 19, c.icons},
					{"above the square", 20, 0, th.Bg},
				} {
					if got := px(p.x, p.y); !sameColour(got, p.want) {
						t.Errorf("%s at %d×, %s: %s at (%d, %d) is %v, want %v", tokens.Name, scale, c.state, p.what, p.x, p.y, got, p.want)
					}
				}
			}
		}
	}
}
