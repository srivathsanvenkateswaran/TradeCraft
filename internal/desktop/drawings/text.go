package drawings

import (
	"image/color"
	"strings"
)

// A drawing's text (measurements 25.1, 25.4, 30.5): the label every tool with a text draws it in, and the
// placeholder "Add text" that stands in its place, which the text box on the chart opens over.

// textGap is how far apart the lines of a drawing's text are, in ems: the text box's (kit.TextField.Lines),
// Gio's default line height.
const textGap = 1.2

// placeholder is the text a drawing without one shows where the text box would open (25.4).
const placeholder = "Add text"

// textLabel is d's text as a label at `at`, from its top left corner, in st's text colour and size: its lines,
// left-aligned, textGap ems apart, Editable, a body. A tool sets where it stands.
func textLabel(d *Drawing, at Pt, st Style) Label {
	return Label{
		At: at, Lines: splitLines(d.Text()), Align: AlignStart, Color: st.Text, Size: st.FontSize,
		LineGap: textGap * st.FontSize, Body: true, Editable: true,
	}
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
	l.Lines, l.Color = []string{placeholder}, half(l.Color)
	return true
}
