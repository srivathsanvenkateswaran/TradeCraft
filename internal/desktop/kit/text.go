package kit

import (
	"image"
	"image/color"
	"math"
	"unicode/utf8"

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
	Body     TextStyle = iota // 13 sp
	Small                     // 12 sp
	Tiny                      // 11 sp
	Title                     // 15 sp, semi-bold
	Emphasis                  // 13 sp, semi-bold
	Roomy                     // 14 sp: TradingView's menus, top bar, fields, selects and list rows
	Large                     // 16 sp: a symbol in symbol search's rows
	Badge                     // 8 sp, bold: a pill with a word in capitals, such as a symbol's type
	Heavy                     // 14 sp, semi-bold: the name in the head of TradingView's side panel
	Ten                       // 10 sp: the Save button's second line, which marks unsaved changes
	TenBold                   // 10 sp, bold: the watchlist's data-mode letter
	// Quote is Roomy whose digits Figures puts in cells of quoteCell em, as narrow as tradingview.com's
	// watchlist's: its figures are the system font's tabular ones, "45,528.99" 66.7 px at 14 px (measured
	// 21 Dec 2026), where Inter's widest digit makes 72 px. Inter's own tabular digits are wider still (9.08
	// px). Inter's digits have room in it: their widest ink, of "4", is under 8 px.
	Quote

	// The kit's own widgets draw with these.
	heading // 20 sp, semi-bold: a dialog's title
	lead    // 16 sp, semi-bold: a dialog's tabs
	wide    // 16 sp: a dialog's buttons, and the search and tall fields
	keyCap  // 12 sp, semi-bold: a key in a tooltip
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
	case Emphasis:
		f.Weight = font.SemiBold
	case Roomy, Quote:
		size = 14
	case Large:
		size = 16
	case Badge:
		f.Weight, size = font.Bold, 8
	case Heavy:
		f.Weight, size = font.SemiBold, 14
	case Ten:
		size = 10
	case TenBold:
		f.Weight, size = font.Bold, 10
	case heading:
		f.Weight, size = font.SemiBold, 20
	case lead:
		f.Weight, size = font.SemiBold, 16
	case wide:
		size = 16
	case keyCap:
		f.Weight, size = font.SemiBold, 12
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
	return th.Marked(gtx, s, st, col, 0, 0, col)
}

// Marked is Label with the runes from from to before to in mark, such as the part of a name that matches
// what was searched for. A cut-off text's "…" is in col.
func (th *Theme) Marked(gtx layout.Context, s string, st TextStyle, col color.NRGBA, from, to int, mark color.NRGBA) layout.Dimensions {
	_, size := th.face(st)
	height := lineBox(gtx, size)
	maxWidth := gtx.Constraints.Max.X
	th.shape(gtx, s, st, maxWidth)

	m := op.Record(gtx.Ops)
	width, textHeight, base := 0, 0, 0
	// The same glyphs in other paths give other pixels, so a long text is cut where widget.Label cuts it:
	// a path ends after 32 glyphs, and where the mark starts or ends.
	var buf [32]text.Glyph
	path := buf[:0]
	runes, marked := 0, false
	paint := func() {
		c := col
		if marked {
			c = mark
		}
		th.fillGlyphs(gtx.Ops, path, c)
		path = path[:0]
	}
	for g, ok := th.Shaper.NextGlyph(); ok; g, ok = th.Shaper.NextGlyph() {
		if textHeight == 0 {
			textHeight, base = g.Ascent.Ceil()+g.Descent.Ceil(), g.Ascent.Ceil()
		}
		if in := runes >= from && runes < to && g.Flags&text.FlagTruncator == 0; in != marked {
			paint()
			marked = in
		}
		width = max(width, (g.X + g.Advance).Ceil())
		if g.Flags&text.FlagClusterBreak != 0 {
			runes += int(g.Runes)
		}
		if path = append(path, g); len(path) == cap(path) {
			paint()
		}
	}
	paint()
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
	th.fillGlyphsAt(ops, gs, int(gs[0].Y), col)
}

// fillGlyphsAt paints glyphs of one line of text as one path, with their baseline at y.
func (th *Theme) fillGlyphsAt(ops *op.Ops, gs []text.Glyph, y int, col color.NRGBA) {
	if len(gs) == 0 {
		return
	}
	th.paintGlyphs(ops, gs, f32.Pt(float32(gs[0].X)/64, float32(y)), col)
}

// paintGlyphs paints glyphs of one line of text as one path, the first one's origin at at.
func (th *Theme) paintGlyphs(ops *op.Ops, gs []text.Glyph, at f32.Point, col color.NRGBA) {
	defer op.Affine(f32.AffineId().Offset(at)).Push(ops).Pop()
	paint.FillShape(ops, col, clip.Outline{Path: th.Shaper.Shape(gs)}.Op())
}

// Centred draws s at size in the theme's font of weight, broken between words into lines of at most
// gtx.Constraints.Max.X, each line centred in a box as wide as the longest one. The lines are lineHeight
// device pixels apart, with the text in the middle of each, for a size that none of the TextStyles has,
// such as a message over the chart. The box is labelled with s for screen readers and kittest.
func (th *Theme) Centred(gtx layout.Context, s string, size unit.Sp, weight font.Weight, lineHeight int, col color.NRGBA) layout.Dimensions {
	f := th.Font
	f.Weight = weight
	th.Shaper.LayoutString(text.Parameters{
		Font: f, PxPerEm: fixed.I(gtx.Sp(size)), MaxWidth: max(gtx.Constraints.Max.X, 1), Locale: gtx.Locale,
	}, s)
	type line struct {
		glyphs       []text.Glyph
		start, end   fixed.Int26_6 // the x of its first glyph, and where its last visible one ends
		ascent, desc int
	}
	var lines []line
	cur := line{}
	for g, ok := th.Shaper.NextGlyph(); ok; g, ok = th.Shaper.NextGlyph() {
		if len(cur.glyphs) == 0 {
			cur.start, cur.ascent, cur.desc = g.X, g.Ascent.Ceil(), g.Descent.Ceil()
		}
		cur.glyphs = append(cur.glyphs, g)
		// The space a line was broken at isn't part of its width.
		if g.Bounds.Max.X > g.Bounds.Min.X {
			cur.end = g.X + g.Advance
		}
		if g.Flags&text.FlagLineBreak != 0 {
			lines, cur = append(lines, cur), line{}
		}
	}
	if len(cur.glyphs) > 0 {
		lines = append(lines, cur)
	}
	width := 0
	for _, l := range lines {
		width = max(width, (l.end - l.start).Ceil())
	}
	for i, l := range lines {
		top := int(math.Round(float64(lineHeight-l.ascent-l.desc) / 2))
		x := float32(width-(l.end-l.start).Ceil()) / 2
		th.paintGlyphs(gtx.Ops, l.glyphs, f32.Pt(x, float32(i*lineHeight+top+l.ascent)), col)
	}
	box := image.Pt(width, len(lines)*lineHeight)
	area := clip.Rect{Max: box}.Push(gtx.Ops)
	semantic.LabelOp(s).Add(gtx.Ops)
	area.Pop()
	return layout.Dimensions{Size: box}
}

// Wrapped draws s on as many lines as it needs in gtx.Constraints.Max.X, broken between words, and at
// every "\n". The lines are as high as Label's, and the result is as wide as the longest of them.
func (th *Theme) Wrapped(gtx layout.Context, s string, st TextStyle, col color.NRGBA) layout.Dimensions {
	f, size := th.face(st)
	height := lineBox(gtx, size)
	th.Shaper.LayoutString(text.Parameters{
		Font: f, PxPerEm: fixed.I(gtx.Sp(size)), MaxWidth: max(gtx.Constraints.Max.X, 1), Locale: gtx.Locale,
	}, s)

	width, line, top, base := 0, 0, -1, 0
	var buf [32]text.Glyph
	path := buf[:0]
	for g, ok := th.Shaper.NextGlyph(); ok; g, ok = th.Shaper.NextGlyph() {
		if top < 0 {
			base = g.Ascent.Ceil()
			top = int(math.Round(float64(height-base-g.Descent.Ceil()) / 2))
		}
		// The space that a line was broken at isn't part of its width.
		if g.Bounds.Max.X > g.Bounds.Min.X {
			width = max(width, (g.X + g.Advance).Ceil())
		}
		path = append(path, g)
		end := g.Flags&text.FlagLineBreak != 0
		if end || len(path) == cap(path) {
			th.fillGlyphsAt(gtx.Ops, path, line*height+top+base, col)
			path = path[:0]
		}
		if end {
			line++
		}
	}
	if len(path) > 0 {
		th.fillGlyphsAt(gtx.Ops, path, line*height+top+base, col)
		line++
	}
	size2 := gtx.Constraints.Constrain(image.Pt(min(width, gtx.Constraints.Max.X), line*height))
	box := clip.Rect{Max: size2}.Push(gtx.Ops)
	semantic.LabelOp(s).Add(gtx.Ops)
	box.Pop()
	return layout.Dimensions{Size: size2, Baseline: size2.Y - top - base}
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

// Figures draws the number s on one line with every digit in a box as wide as the font's widest digit, so
// that a number is as wide as another with the same signs and as many digits, and a column of them keeps
// its width while they change. tradingview.com has its font's tabular figures for this; Gio's shaper can't
// ask a font for them, so each of Inter's proportional digits is put in the middle of its box, and what
// is between the digits has the width it has alone, without the font's kerning.
//
// The runes from from on are drawn in mark, as the digits of a price that have just changed are; a
// negative from marks none. The text isn't cut off: it is as wide as MeasureFigures says.
func (th *Theme) Figures(gtx layout.Context, s string, st TextStyle, col color.NRGBA, from int, mark color.NRGBA) layout.Dimensions {
	_, size := th.face(st)
	height := lineBox(gtx, size)
	fig := th.figureWidths(gtx, s, st)
	th.shape(gtx, s, st, 1<<20)

	var buf [32]text.Glyph
	path := buf[:0]
	top, base, started := 0, 0, false
	marked := false
	flush := func() {
		c := col
		if marked {
			c = mark
		}
		th.fillGlyphsAt(gtx.Ops, path, top+base, c)
		path = path[:0]
	}
	var pen fixed.Int26_6
	rest, runes := s, 0
	for g, ok := th.Shaper.NextGlyph(); ok; g, ok = th.Shaper.NextGlyph() {
		if !started {
			started, base = true, g.Ascent.Ceil()
			top = int(math.Round(float64(height-base-g.Descent.Ceil()) / 2))
		}
		if in := from >= 0 && runes >= from; in != marked {
			flush()
			marked = in
		}
		g.X, pen, rest, runes = fig.place(g, pen, rest, runes)
		if path = append(path, g); len(path) == cap(path) {
			flush()
		}
	}
	flush()

	width := pen.Ceil()
	box := clip.Rect{Max: image.Pt(width, height)}.Push(gtx.Ops)
	semantic.LabelOp(s).Add(gtx.Ops)
	box.Pop()
	return layout.Dimensions{Size: image.Pt(width, height), Baseline: height - top - base}
}

// MeasureFigures is how wide Figures draws s, in device pixels.
func (th *Theme) MeasureFigures(gtx layout.Context, s string, st TextStyle) int {
	fig := th.figureWidths(gtx, s, st)
	th.shape(gtx, s, st, 1<<20)
	var pen fixed.Int26_6
	rest, runes := s, 0
	for g, ok := th.Shaper.NextGlyph(); ok; g, ok = th.Shaper.NextGlyph() {
		_, pen, rest, runes = fig.place(g, pen, rest, runes)
	}
	return pen.Ceil()
}

// quoteCell is the Quote style's cell of a digit, in em: tradingview.com's tabular digits at 14 px are 8.4 px.
const quoteCell = 0.6

// styleCount is how many TextStyles there are.
const styleCount = int(keyCap) + 1

// figureSet is the figures of each style.
type figureSet [styleCount]figures

// figures is how wide the characters of numbers are alone, in one font at one size: what Figures places
// them by. cell is the widest digit, or Quote's cell.
type figures struct {
	font  font.Font
	px    fixed.Int26_6
	cell  fixed.Int26_6
	alone map[rune]fixed.Int26_6
}

// figureWidths is the widths for a style, with every character of s in them. It shapes what it doesn't
// know yet, so it is called before s is shaped.
func (th *Theme) figureWidths(gtx layout.Context, s string, st TextStyle) *figures {
	f, size := th.face(st)
	px := fixed.I(gtx.Sp(size))
	if th.figs == nil { // a theme that NewTheme didn't make
		th.figs = &figureSet{}
	}
	fig := &th.figs[st]
	if fig.alone == nil || fig.font != f || fig.px != px {
		*fig = figures{font: f, px: px, alone: map[rune]fixed.Int26_6{}}
		for r := '0'; r <= '9'; r++ {
			fig.cell = max(fig.cell, fig.width(th, gtx, st, r))
		}
		if st == Quote {
			fig.cell = fixed.Int26_6(float64(px)*quoteCell + 0.5)
		}
	}
	for _, r := range s {
		fig.width(th, gtx, st, r)
	}
	return fig
}

// width is how wide r is alone.
func (fig *figures) width(th *Theme, gtx layout.Context, st TextStyle, r rune) fixed.Int26_6 {
	if w, ok := fig.alone[r]; ok {
		return w
	}
	th.shape(gtx, string(r), st, 1<<20)
	var w fixed.Int26_6
	for g, ok := th.Shaper.NextGlyph(); ok; g, ok = th.Shaper.NextGlyph() {
		w += g.Advance
	}
	fig.alone[r] = w
	return w
}

// place puts one glyph of a number whose text from this glyph on is rest: at pen, or, a digit, in the
// middle of a box of cell from there. It returns the glyph's place, where the next one goes, and the text
// and the number of runes after it.
func (fig *figures) place(g text.Glyph, pen fixed.Int26_6, rest string, runes int) (x, next fixed.Int26_6, after string, n int) {
	if g.Flags&text.FlagClusterBreak == 0 || g.Runes != 1 || rest == "" {
		// Part of a cluster of several glyphs or runes, which numbers don't have: as the font has it.
		for i := 0; i < int(g.Runes) && rest != ""; i++ {
			_, size := utf8.DecodeRuneInString(rest)
			rest = rest[size:]
		}
		return pen, pen + g.Advance, rest, runes + int(g.Runes)
	}
	r, size := utf8.DecodeRuneInString(rest)
	alone, ok := fig.alone[r]
	if !ok {
		alone = g.Advance
	}
	if r >= '0' && r <= '9' {
		return pen + (fig.cell-alone)/2, pen + fig.cell, rest[size:], runes + 1
	}
	return pen, pen + alone, rest[size:], runes + 1
}

// Line draws s on one line at size in the theme's font of weight, cut off with "…" at
// gtx.Constraints.Max.X, in a box lineHeight device pixels high with the text in its middle: for a size or
// a line height that none of the TextStyles has, such as tradingview.com's 14 px text in lines of 18. The
// box is labelled with s for screen readers and kittest.
func (th *Theme) Line(gtx layout.Context, s string, size unit.Sp, weight font.Weight, lineHeight int, col color.NRGBA) layout.Dimensions {
	f := th.Font
	f.Weight = weight
	th.Shaper.LayoutString(text.Parameters{
		Font: f, PxPerEm: fixed.I(gtx.Sp(size)), MaxLines: 1, MaxWidth: max(gtx.Constraints.Max.X, 1), WrapPolicy: text.WrapGraphemes, Locale: gtx.Locale,
	}, s)
	var gs []text.Glyph
	width, ascent, desc := 0, 0, 0
	for g, ok := th.Shaper.NextGlyph(); ok; g, ok = th.Shaper.NextGlyph() {
		if len(gs) == 0 {
			ascent, desc = g.Ascent.Ceil(), g.Descent.Ceil()
		}
		gs = append(gs, g)
		width = max(width, (g.X + g.Advance).Ceil())
	}
	width = min(width, gtx.Constraints.Max.X)
	if len(gs) > 0 {
		top := int(math.Round(float64(lineHeight-ascent-desc) / 2))
		for len(gs) > 0 { // a path ends after 32 glyphs, as Label's
			n := min(len(gs), 32)
			th.fillGlyphsAt(gtx.Ops, gs[:n], top+ascent, col)
			gs = gs[n:]
		}
	}
	box := image.Pt(width, lineHeight)
	area := clip.Rect{Max: box}.Push(gtx.Ops)
	semantic.LabelOp(s).Add(gtx.Ops)
	area.Pop()
	return layout.Dimensions{Size: box}
}

// LineWidth is how wide Line draws s when it has the room, in device pixels.
func (th *Theme) LineWidth(gtx layout.Context, s string, size unit.Sp, weight font.Weight) int {
	f := th.Font
	f.Weight = weight
	th.Shaper.LayoutString(text.Parameters{Font: f, PxPerEm: fixed.I(gtx.Sp(size)), MaxLines: 1, MaxWidth: 1 << 20, Locale: gtx.Locale}, s)
	width := 0
	for g, ok := th.Shaper.NextGlyph(); ok; g, ok = th.Shaper.NextGlyph() {
		width = max(width, (g.X + g.Advance).Ceil())
	}
	return width
}
