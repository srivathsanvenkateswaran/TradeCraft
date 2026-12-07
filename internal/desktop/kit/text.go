package kit

import (
	"image"
	"image/color"
	"math"

	"gioui.org/font"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/paint"
	"gioui.org/text"
	"gioui.org/unit"
	"gioui.org/widget"
	"golang.org/x/image/math/fixed"
)

// TextStyle is a size and a weight of text.
type TextStyle uint8

const (
	Body   TextStyle = iota // 13 sp
	Small                   // 12 sp
	Tiny                    // 11 sp
	Title                   // 15 sp, semi-bold
	Strong                  // 13 sp, semi-bold
)

// lineHeight is app.css's, of the text's size.
const lineHeight = 1.4

// face is the font and the size of a style.
func (th *Theme) face(st TextStyle) (font.Font, unit.Sp) {
	f := th.Font
	size := unit.Sp(13)
	switch st {
	case Small:
		f.Weight, size = th.SmallWeight, 12
	case Tiny:
		f.Weight, size = th.SmallWeight, 11
	case Title:
		f.Weight, size = font.SemiBold, 15
	case Strong:
		f.Weight = font.SemiBold
	}
	return f, size
}

// lineBox is how high a line of text of that size is, in device pixels.
func lineBox(gtx layout.Context, size unit.Sp) int {
	return int(math.Round(float64(lineHeight * float32(size) * gtx.Metric.PxPerSp)))
}

// Label draws s on one line, cut off with "…" at gtx.Constraints.Max.X. It is as high as a line in the
// browser, with the text where the browser has it.
func (th *Theme) Label(gtx layout.Context, s string, st TextStyle, col color.NRGBA) layout.Dimensions {
	f, size := th.face(st)
	in := gtx
	in.Constraints = layout.Constraints{Max: image.Pt(gtx.Constraints.Max.X, 1<<20)}

	material := op.Record(gtx.Ops)
	paint.ColorOp{Color: col}.Add(gtx.Ops)
	colour := material.Stop()
	line := op.Record(gtx.Ops)
	d := widget.Label{MaxLines: 1, WrapPolicy: text.WrapGraphemes}.Layout(in, th.Shaper, f, size, s, colour)
	call := line.Stop()

	height := lineBox(gtx, size)
	top := int(math.Round(float64(height-d.Size.Y) / 2)) // half of what the line has over the text is above it
	at := op.Offset(image.Pt(0, top)).Push(gtx.Ops)
	call.Add(gtx.Ops)
	at.Pop()
	outer := gtx.Constraints.Constrain(image.Pt(d.Size.X, height))
	return layout.Dimensions{Size: outer, Baseline: outer.Y - (top + d.Size.Y - d.Baseline)}
}

// Measure is the size of s as Label draws it when it has the room, without drawing it.
func (th *Theme) Measure(gtx layout.Context, s string, st TextStyle) image.Point {
	f, size := th.face(st)
	th.Shaper.LayoutString(text.Parameters{
		Font: f, PxPerEm: fixed.I(gtx.Sp(size)), MaxLines: 1, MaxWidth: 1 << 20, WrapPolicy: text.WrapGraphemes, Locale: gtx.Locale,
	}, s)
	width := 0
	for g, ok := th.Shaper.NextGlyph(); ok; g, ok = th.Shaper.NextGlyph() {
		width = max(width, (g.X + g.Advance).Ceil())
	}
	return image.Pt(width, lineBox(gtx, size))
}
