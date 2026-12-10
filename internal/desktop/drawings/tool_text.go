package drawings

import (
	"image/color"

	"tradecraft/internal/state"
)

// The Text and notes section's tools (measurements 25.4, 25.2): Text, typed straight onto the chart, and Note,
// a label with a thin line to the spot it is about.

func init() {
	Register("text", textBehaviour)
	Register("note", noteBehaviour)
}

// Text's look (25.4): #2962ff, 14 sp, left-aligned, from 2.5 dp right of the point's bar, its first line's
// middle 10 dp below the point.
const (
	textRight = 2.5
	textBelow = 10
)

// The browser's Text (web/js/drawings.js, the "text" case): 13 px white text 5 px inside a box 18 px high in
// the drawing's colour, from the point on, its middle on the point.
const (
	browserTextSize = 13
	browserTextPadX = 5
	browserTextBox  = 18
)

var (
	whiteText   = color.NRGBA{0xff, 0xff, 0xff, 0xff}
	browserNote = []string{"Note"}
)

// textBehaviour is Text's: one click, which opens the text box (Behaviour.Text); the label is the body; no
// handles; the point's price and bar marked while it is selected.
var textBehaviour = Behaviour{
	Defaults: fallback, // #2962ff text at 14 sp
	Build:    buildText,
	Handles:  func(_ *Drawing, _ Space, dst []Handle) []Handle { return dst },
	// The app writes the text colour and the same colour as `color`, for the browser's box (overview,
	// decision 19).
	Finish: func(d *Drawing, _ Space, _ Look) {
		st := state.Style{TextColor: new(FormatColor(defaults("text").Text))}
		if d.Raw.Style != nil {
			st = *d.Raw.Style
			st.TextColor = new(FormatColor(defaults("text").Text))
		}
		d.Raw.Style = &st
	},
	Toolbar: []Control{
		{TextColor, "Text color", "style.textColor"},
		{FontSizeMenu, "Font size", "style.fontSize"},
	},
	// Background, Border and Text wrap aren't built; "Anchor drawing" isn't either (30.5: it needs a place on
	// the screen in the schema).
	Settings: []Tab{
		{Name: "Text", Rows: []Row{
			{Kind: RowTextColor, Label: "Text", Key: "style.textColor"},
			{Kind: RowText, Label: "Text", Key: "text"},
		}},
	},
	Text: true,
}

// buildText adds a Text's label and its marks. A Text the browser made (Style.BrowserText) is drawn as the
// browser draws it.
func buildText(d *Drawing, sp Space, lk Look, out *Scene) {
	st := d.Style()
	p := d.Points[0]
	at := Pt{sp.X(p.Time), sp.Y(p.Price)}
	if lk.Selected {
		out.Marks = append(out.Marks, Mark{Price: p.Price, Color: st.Line}, Mark{Time: p.Time, OnTime: true, Color: st.Line})
	}
	if st.BrowserText {
		bt := st
		bt.Text, bt.FontSize = whiteText, browserTextSize
		l := textLabel(d, at, bt)
		if len(l.Lines) == 0 && !d.Typing {
			l.Lines = browserNote // the browser's word for a Text without one
		}
		// The first line's middle on the point, as the browser has its one line; the others below it.
		l.Box, l.BoxFill = true, st.Line
		l.PadX, l.PadY = browserTextPadX, (browserTextBox-browserTextSize)/2.0
		l.At.Y -= browserTextBox / 2
		out.Labels = append(out.Labels, l)
		return
	}
	l := textLabel(d, Pt{at.X + textRight, at.Y + textBelow - st.FontSize/2}, st)
	if len(l.Lines) == 0 && !withPlaceholder(&l, d, lk) {
		return
	}
	out.Labels = append(out.Labels, l)
}

// A Note's colours in the dark theme and the light one (25.4, 25.2): the line and the text, and the label.
var (
	noteDark  = Style{Line: color.NRGBA{0xdb, 0xdb, 0xdb, 0xff}, Fill: color.NRGBA{0x22, 0x22, 0x22, 0xff}, Text: color.NRGBA{0xdb, 0xdb, 0xdb, 0xff}}
	noteLight = Style{Line: color.NRGBA{A: 0xff}, Fill: color.NRGBA{0xff, 0xff, 0xff, 0xff}, Text: color.NRGBA{A: 0xff}}
)

// noteColours is a Note's colours in the theme, Width 1 and size 14 with them.
func noteColours(dark bool) Style {
	s := noteLight
	if dark {
		s = noteDark
	}
	s.Width, s.Dash, s.FontSize = 1, Solid, 14
	return s
}

// A Note's label (25.4): 26 dp high for a line of 14 sp, radius 4, the text 8 dp in; its dot radius 2.
const (
	noteLabelPadX   = 8
	noteLabelPadY   = 6
	noteLabelRadius = 4
	noteDotR        = 2
)

// paneColour is the chart's background in the theme, which a Note's dot is ringed in.
func paneColour(dark bool) color.NRGBA {
	if dark {
		return color.NRGBA{A: 0xff}
	}
	return color.NRGBA{0xff, 0xff, 0xff, 0xff}
}

// noteBehaviour is Note's: two clicks, the spot and then where the label sits, after which the text box opens;
// a 1 dp line between them, a dot on the spot and the label, which are the body; a round handle on each point.
// A new Note writes the colours of the theme it is made in (overview, decision 24), so it keeps them when the
// theme changes; the defaults, for a saved Note without them, are the dark theme's.
var noteBehaviour = Behaviour{
	Defaults: func() Style { return noteColours(true) },
	Build:    buildNote,
	Finish: func(d *Drawing, _ Space, lk Look) {
		c := noteColours(lk.Dark)
		st := state.Style{}
		if d.Raw.Style != nil {
			st = *d.Raw.Style
		}
		st.Fill, st.TextColor = new(FormatColor(c.Fill)), new(FormatColor(c.Text))
		d.Raw.Color, d.Raw.Style = new(FormatColor(c.Line)), &st
	},
	Toolbar: []Control{
		{LineColor, "Line tool colors", "color"},
		{FillColor, "Line tool backgrounds", "style.fill"},
		{TextColor, "Line tool text colors", "style.textColor"},
	},
	// Label border isn't built.
	Settings: []Tab{
		{Name: "Style", Rows: []Row{
			{Kind: RowCheckColor, Label: "Label background", Key: "style.fill"},
			{Kind: RowColor, Label: "Line color", Key: "color"},
		}},
		{Name: "Text", Rows: []Row{
			{Kind: RowTextColor, Label: "Text", Key: "style.textColor"},
			{Kind: RowText, Label: "Text", Key: "text"},
		}},
		{Name: "Coordinates", Rows: []Row{
			{Kind: RowPoint, Label: "#1", Key: "points.0"},
			{Kind: RowPoint, Label: "#2", Key: "points.1"},
		}},
	},
	Text: true,
}

// buildNote adds a Note's line, dot and label, and while it is selected the marks of its two points.
func buildNote(d *Drawing, sp Space, lk Look, out *Scene) {
	st := d.Style()
	p, q := d.Points[0], d.Points[1]
	a, b := Pt{sp.X(p.Time), sp.Y(p.Price)}, Pt{sp.X(q.Time), sp.Y(q.Price)}
	out.Lines = append(out.Lines, Line{A: a, B: b, Color: st.Line, Width: 1, Body: true})
	out.Dots = append(out.Dots, Dot{At: a, R: noteDotR, Color: st.Line, Ring: paneColour(lk.Dark)})
	l := textLabel(d, b, st)
	l.V, l.Box, l.BoxFill = AlignMiddle, true, st.Fill
	l.Radius, l.PadX, l.PadY = noteLabelRadius, noteLabelPadX, noteLabelPadY
	if len(l.Lines) == 0 {
		withPlaceholder(&l, d, lk) // or a box without text
	}
	out.Labels = append(out.Labels, l)
	if lk.Selected {
		boxMarks(p, q, st.Line, out)
	}
}
