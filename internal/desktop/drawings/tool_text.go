package drawings

import (
	"image/color"

	"tradecraft/internal/state"
)

// The Text and notes section's tools (measurements 25.4, 25.2): Text, typed straight onto the chart.

func init() {
	Register("text", textBehaviour)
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

var whiteText = color.NRGBA{0xff, 0xff, 0xff, 0xff}

// textBehaviour is Text's: one click, which opens the text box (Behaviour.Text); the label is the body; no
// handles; the point's price and bar marked while it is selected.
var textBehaviour = Behaviour{
	Defaults: fallback, // #2962ff text at 14 sp
	Build:    buildText,
	Handles:  func(_ *Drawing, _ Space, dst []Handle) []Handle { return dst },
	// The app writes the text colour and the same colour as `color`, for the browser's box (overview,
	// decision 19).
	Finish: func(d *Drawing, _ Space) {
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
			l.Lines = []string{"Note"} // the browser's word for a Text without one
		}
		l.V, l.Box, l.BoxFill = AlignMiddle, true, st.Line
		l.PadX, l.PadY = browserTextPadX, (browserTextBox-browserTextSize)/2.0
		out.Labels = append(out.Labels, l)
		return
	}
	l := textLabel(d, Pt{at.X + textRight, at.Y + textBelow - st.FontSize/2}, st)
	if len(l.Lines) == 0 && !withPlaceholder(&l, d, lk) {
		return
	}
	out.Labels = append(out.Labels, l)
}
