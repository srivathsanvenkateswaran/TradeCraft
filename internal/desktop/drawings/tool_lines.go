package drawings

import "math"

// The Lines section's two-point tools (measurements 25.4): Trendline, and Ray and Extended line, which are
// the same line drawn on past a point.

func init() {
	Register("trend", lineBehaviour(false, false))
	Register("ray", lineBehaviour(false, true))
	Register("extended", lineBehaviour(true, true))
}

// lineBehaviour is the behaviour of a line through two points, drawn on from the first point back to the
// pane's edge with back, and from the second on to it with forth. Each point has a round handle, and each
// point's price and bar are marked on the axes while the line is selected (25.3).
func lineBehaviour(back, forth bool) Behaviour {
	return Behaviour{
		Defaults: lineDefaults,
		Build: func(d *Drawing, sp Space, st Look, out *Scene) {
			buildLine(d, sp, out, back, forth)
		},
		Toolbar:  lineToolbar,
		Settings: lineSettings,
	}
}

// lineDefaults is TradingView's: #2962ff, 2 px, solid, with text in the same blue at 14 (25.4, 25.2). The
// fill isn't drawn; it is the fallback's, which follows the line.
func lineDefaults() Style { return fallback() }

// buildLine adds the line from the drawing's first point to its second, drawn on as back and forth say,
// and the marks of both points. A line drawn on whose points are one spot has no direction and isn't drawn;
// its handles and marks are.
func buildLine(d *Drawing, sp Space, out *Scene, back, forth bool) {
	st := d.Style()
	p, q := d.Points[0], d.Points[1]
	a, b := Pt{sp.X(p.Time), sp.Y(p.Price)}, Pt{sp.X(q.Time), sp.Y(q.Price)}
	l := Line{A: a, B: b, Color: st.Line, Width: st.Width, Dash: st.Dash, Body: true}
	ok := true
	if back || forth {
		var from, to Pt
		// Extend is false for no direction and for a line that misses the pane.
		if from, to, ok = Extend(a, b, sp.Size(), back, forth); ok {
			// The dashes keep their place from the first point on, wherever the line starts.
			if from != a {
				l.Phase = -math.Hypot(a.X-from.X, a.Y-from.Y)
			}
			l.A, l.B = from, to
		}
	}
	if ok {
		out.Lines = append(out.Lines, l)
	}
	out.Marks = append(out.Marks,
		Mark{Price: p.Price, Color: browserBlue}, Mark{Price: q.Price, Color: browserBlue},
		Mark{Time: p.Time, OnTime: true, Color: browserBlue}, Mark{Time: q.Time, OnTime: true, Color: browserBlue})
}

// lineToolbar is the selected line's toolbar, left of Settings (25.2).
var lineToolbar = []Control{
	{LineColor, "Line tool colors", "color"},
	{TextColor, "Line tool text colors", "style.textColor"},
	{WidthMenu, "Line tool width", "style.width"},
	{StyleMenu, "Style", "style.dash"},
}

// The Style menu's rows and the font sizes of the Text tab (25.2).
var (
	styleNames = []string{"Line", "Dashed line", "Dotted line"}
	fontSizes  = []string{"8", "10", "11", "12", "14", "16", "18", "20", "22", "24", "28", "32", "40"}
)

// lineSettings is the settings dialog of a line (25.4). The rows of Extend, Middle point, Price labels and
// Stats aren't built (overview, decision 13).
var lineSettings = []Tab{
	{Name: "Style", Rows: []Row{
		{Kind: RowLine, Label: "Line", Key: "color"},
		{Kind: RowSelect, Label: "Style", Key: "style.dash", Options: styleNames},
	}},
	{Name: "Text", Rows: []Row{
		{Kind: RowColor, Label: "Color", Key: "style.textColor"},
		{Kind: RowSelect, Label: "Size", Key: "style.fontSize", Options: fontSizes},
		{Kind: RowText, Label: "Text", Key: "text"},
	}},
	{Name: "Coordinates", Rows: []Row{
		{Kind: RowPoint, Label: "#1", Key: "points.0"},
		{Kind: RowPoint, Label: "#2", Key: "points.1"},
	}},
}
