package drawings

import (
	"image/color"
	"math"
	"strings"
)

// A drawing's text (measurements 25.1, 25.4, 30.5): the label every tool with a text draws it in, and the
// placeholder "Add text" that stands in its place, which the text box on the chart opens over.

// textGap is how far apart the lines of a drawing's text are, in ems: the text box's (kit.TextField.Lines),
// Gio's default line height.
const textGap = 1.2

// placeholder is the text a drawing without one shows where the text box would open (25.4), as a label's
// lines, which are only read.
var placeholder = []string{"Add text"}

// textLabel is d's text as a label at `at`, from its top left corner, in st's text colour and size: its lines,
// left-aligned, textGap ems apart, Editable, a body. A tool sets where it stands.
func textLabel(d *Drawing, at Pt, st Style) Label {
	return Label{
		At: at, Lines: d.textLines(), Align: AlignStart, Color: st.Text, Size: st.FontSize,
		LineGap: textGap * st.FontSize, Body: true, Editable: true,
	}
}

// textLines is d's text's lines, split once for the builds that follow while the text stays.
func (d *Drawing) textLines() []string {
	if t := d.Text(); t != d.linesOf || d.lines == nil && t != "" {
		d.lines, d.linesOf = splitLines(t), t
	}
	return d.lines
}

// splitLines is a text's lines; "" has none.
func splitLines(s string) []string {
	if s == "" {
		return nil
	}
	return strings.Split(s, "\n")
}

// half is c at half its opacity: the placeholder's colour (25.4, 30.5).
func half(c color.NRGBA) color.NRGBA {
	c.A /= 2
	return c
}

// withPlaceholder gives l, a label of a drawing without a text, the placeholder in place of its lines, at half
// its colour's opacity, and is true; or is false when the drawing shows none: only while it is selected, or
// its text is being typed (the chart draws no lines then, but the box opens where they are).
func withPlaceholder(l *Label, d *Drawing, lk Look) bool {
	if !lk.Selected && !d.Typing {
		return false
	}
	l.Lines, l.Color = placeholder, half(l.Color)
	return true
}

// placedText adds d's text as a label at `at` moved lift dp up the turned text (away from a line it is above),
// the label's point h and v of it, its lines lined up as h says, turned by angle. Without a text it adds "Add text" in its place: while the
// drawing is typed in, where the box opens, and, with hint, while it is selected and under the pointer as the
// Hint that opens the box (25.1); otherwise nothing.
func placedText(d *Drawing, at Pt, angle float64, h, v Align, lift float64, st Style, lk Look, hint bool, out *Scene) {
	sin, cos := math.Sincos(angle)
	l := textLabel(d, Pt{at.X + lift*sin, at.Y - lift*cos}, st)
	l.H, l.V, l.Align, l.Angle = h, v, h, angle
	if len(l.Lines) == 0 {
		switch {
		case d.Typing:
			withPlaceholder(&l, d, lk)
		case hint && lk.Selected && lk.Hover && !lk.Locked && !d.Locked():
			withPlaceholder(&l, d, lk)
			l.Hint = true
		default:
			return
		}
	}
	out.Labels = append(out.Labels, l)
}

// lineTextGap is how far above a line its text is, in dp (P: TradingView's wasn't measured).
const lineTextGap = 4

// lineText adds the text of a line through a and b, or its hint: centred above the middle of the segment
// between them, turned with it, and never upside down, so that a line drawn right to left reads left to right
// (25.1); or where its saved Text alignment says (alongText).
func lineText(d *Drawing, a, b Pt, st Style, lk Look, out *Scene) {
	alongText(d, a, b, upright(math.Atan2(b.Y-a.Y, b.X-a.X)), -1, 0, lineTextGap, st, lk, out)
}

// readAlign reads a saved Text alignment, two words in either order such as "top center" or "inside left":
// the vertical and the horizontal choice as Style has them. A word it doesn't know leaves its choice in the
// middle. It is false for a text without any word it knows.
func readAlign(saved string) (v, h int, ok bool) {
	for _, w := range strings.Fields(strings.ToLower(saved)) {
		switch w {
		case "top":
			v, ok = -1, true
		case "middle", "inside":
			v, ok = 0, true
		case "bottom":
			v, ok = 1, true
		case "left":
			h, ok = -1, true
		case "center":
			h, ok = 0, true
		case "right":
			h, ok = 1, true
		}
	}
	return v, h, ok
}

// alongText adds d's text, or its hint, along the segment a–b, turned by angle, which is the way it reads.
// v says where it stands against the line: above it by gap dp (-1, Top), on it (0, Middle) or under it by gap
// (1, Bottom). h says where along it: from the end the reading starts at (-1, Left), about its middle (0,
// Center) or up to its other end (1, Right). v and h are the tool's own place for its text, which the
// drawing's saved Text alignment replaces (25.4; P: what Middle does to the line under the text, and the
// gaps, weren't measured).
func alongText(d *Drawing, a, b Pt, angle float64, v, h int, gap float64, st Style, lk Look, out *Scene) {
	if st.Aligned {
		v, h = st.AlignV, st.AlignH
	}
	sin, cos := math.Sincos(angle)
	if (b.X-a.X)*cos+(b.Y-a.Y)*sin < 0 { // a is the end the reading starts at
		a, b = b, a
	}
	at, ha := Pt{(a.X + b.X) / 2, (a.Y + b.Y) / 2}, AlignMiddle
	switch {
	case h < 0:
		at, ha = a, AlignStart
	case h > 0:
		at, ha = b, AlignEnd
	}
	va, lift := AlignEnd, gap
	switch {
	case v == 0:
		va, lift = AlignMiddle, 0
	case v > 0:
		va, lift = AlignStart, -gap
	}
	placedText(d, at, angle, ha, va, lift, st, lk, true, out)
}

// upright is the angle a text along a line at angle has, turned half a turn when it would be upside down: in
// (−π/2, π/2].
func upright(angle float64) float64 {
	switch {
	case angle > math.Pi/2:
		return angle - math.Pi
	case angle <= -math.Pi/2:
		return angle + math.Pi
	}
	return angle
}
