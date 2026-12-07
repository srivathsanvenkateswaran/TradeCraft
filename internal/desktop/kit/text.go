package kit

import (
	"image"
	"image/color"
	"math"

	"gioui.org/f32"
	"gioui.org/font"
	"gioui.org/io/semantic"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
	"gioui.org/text"
	"gioui.org/unit"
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
	Large                   // 15 sp, in the search field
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
	case Large:
		size = 15
	}
	return f, size
}

// lineBox is how high a line of text of that size is, in device pixels.
func lineBox(gtx layout.Context, size unit.Sp) int {
	return int(math.Round(float64(lineHeight * float32(size) * gtx.Metric.PxPerSp)))
}

// shape lays s out on one line of at most maxWidth device pixels. The glyphs come from th.Shaper.
func (th *Theme) shape(gtx layout.Context, s string, st TextStyle, maxWidth int) {
	f, size := th.face(st)
	th.Shaper.LayoutString(text.Parameters{
		Font: f, PxPerEm: fixed.I(gtx.Sp(size)), MaxLines: 1, MaxWidth: maxWidth, WrapPolicy: text.WrapGraphemes, Locale: gtx.Locale,
	}, s)
}

// Label draws s on one line, cut off with "…" at gtx.Constraints.Max.X. It is as high as a line in the
// browser, with the text where the browser has it.
//
// It draws the glyphs of widget.Label in the same places. It doesn't use that because its text for screen
// readers, which kittest finds labels by, has the bounds of the constraints and not of the text.
func (th *Theme) Label(gtx layout.Context, s string, st TextStyle, col color.NRGBA) layout.Dimensions {
	_, size := th.face(st)
	height := lineBox(gtx, size)
	maxWidth := gtx.Constraints.Max.X
	th.shape(gtx, s, st, maxWidth)

	m := op.Record(gtx.Ops)
	width, textHeight, base := 0, 0, 0
	// The same glyphs in other paths give other pixels, so a long text is cut where widget.Label cuts it.
	var buf [32]text.Glyph
	path := buf[:0]
	for g, ok := th.Shaper.NextGlyph(); ok; g, ok = th.Shaper.NextGlyph() {
		if textHeight == 0 {
			textHeight, base = g.Ascent.Ceil()+g.Descent.Ceil(), g.Ascent.Ceil()
		}
		width = max(width, (g.X + g.Advance).Ceil())
		if path = append(path, g); len(path) == cap(path) {
			th.fillGlyphs(gtx.Ops, path, col)
			path = path[:0]
		}
	}
	th.fillGlyphs(gtx.Ops, path, col)
	glyphs := m.Stop()

	top := int(math.Round(float64(height-textHeight) / 2)) // half of what the line has over the text is above it
	at := op.Offset(image.Pt(0, top)).Push(gtx.Ops)
	if width > maxWidth { // not even the "…" fits
		width = maxWidth
		cut := clip.Rect{Max: image.Pt(width, textHeight)}.Push(gtx.Ops)
		glyphs.Add(gtx.Ops)
		cut.Pop()
	} else {
		glyphs.Add(gtx.Ops)
	}
	at.Pop()

	box := clip.Rect{Max: image.Pt(width, height)}.Push(gtx.Ops)
	semantic.LabelOp(s).Add(gtx.Ops)
	box.Pop()
	outer := gtx.Constraints.Constrain(image.Pt(width, height))
	return layout.Dimensions{Size: outer, Baseline: outer.Y - top - base}
}

// fillGlyphs paints glyphs of one line of text as one path.
func (th *Theme) fillGlyphs(ops *op.Ops, gs []text.Glyph, col color.NRGBA) {
	if len(gs) == 0 {
		return
	}
	defer op.Affine(f32.AffineId().Offset(f32.Pt(float32(gs[0].X)/64, float32(gs[0].Y)))).Push(ops).Pop()
	paint.FillShape(ops, col, clip.Outline{Path: th.Shaper.Shape(gs)}.Op())
}

// Measure is the size of s as Label draws it when it has the room, without drawing it.
func (th *Theme) Measure(gtx layout.Context, s string, st TextStyle) image.Point {
	_, size := th.face(st)
	th.shape(gtx, s, st, 1<<20)
	width := 0
	for g, ok := th.Shaper.NextGlyph(); ok; g, ok = th.Shaper.NextGlyph() {
		width = max(width, (g.X + g.Advance).Ceil())
	}
	return image.Pt(width, lineBox(gtx, size))
}
