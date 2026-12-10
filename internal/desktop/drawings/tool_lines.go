package drawings

import "math"

// The Lines section's tools (measurements 25.4): Trendline, and Ray and Extended line, which are the same
// line drawn on past a point; and the one-point levels, Horizontal line, Horizontal ray, Vertical line and
// Crossline.

func init() {
	Register("trend", lineBehaviour(false, false))
	Register("ray", lineBehaviour(false, true))
	Register("extended", lineBehaviour(true, true))
	Register("hline", levelBehaviour(true, false, false))
	Register("hray", levelBehaviour(true, false, true))
	Register("vline", levelBehaviour(false, true, false))
	Register("crossline", levelBehaviour(true, true, false))
}

// lineBehaviour is the behaviour of a line through two points, drawn on from the first point back to the
// pane's edge with back, and from the second on to it with forth. Each point has a round handle, and each
// point's price and bar are marked on the axes while the line is selected (25.3), in the line's colour, as
// every drawing's marks are: 25.3 measured the default blue, and the drawing-tools spec's gap 9 has the
// levels' labels in the line's colour; one rule for all until a coloured line is measured (Task M2).
func lineBehaviour(back, forth bool) Behaviour {
	return Behaviour{
		Defaults: lineDefaults,
		Build: func(d *Drawing, sp Space, lk Look, out *Scene) {
			buildLine(d, sp, lk, out, back, forth)
		},
		Toolbar:  lineToolbar,
		Settings: lineSettings,
	}
}

// lineDefaults is TradingView's: #2962ff, 2 px, solid, with text in the same blue at 14 (25.4, 25.2). The
// fill isn't drawn; it is the fallback's, which follows the line.
func lineDefaults() Style { return fallback() }

// buildLine adds the line from the drawing's first point to its second, drawn on as back and forth say,
// its text over the middle of the two points (lineText), and the marks of both points. A line drawn on whose
// points are one spot has no direction and isn't drawn; its handles, text and marks are.
func buildLine(d *Drawing, sp Space, lk Look, out *Scene, back, forth bool) {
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
	lineText(d, a, b, st, lk, out)
	out.Marks = append(out.Marks,
		Mark{Price: p.Price, Color: st.Line}, Mark{Price: q.Price, Color: st.Line},
		Mark{Time: p.Time, OnTime: true, Color: st.Line}, Mark{Time: q.Time, OnTime: true, Color: st.Line})
}

// lineToolbar is the selected line's toolbar, left of Settings (25.2).
var lineToolbar = []Control{
	{LineColor, "Line tool colors", "color"},
	{TextColor, "Line tool text colors", "style.textColor"},
	{WidthMenu, "Line tool width", "style.width"},
	{StyleMenu, "Style", "style.dash"},
}

// The font sizes of the Text tab (25.2).
var fontSizes = []string{"8", "10", "11", "12", "14", "16", "18", "20", "22", "24", "28", "32", "40"}

// lineSettings is the settings dialog of a line (25.4). The rows of Extend, Middle point, Price labels and
// Stats aren't built (overview, decision 13). The line's style has no row of its own: it is in the popup of
// the Line row's colour and width, as on TradingView (compared on 2026-12-09, 30.11).
var lineSettings = []Tab{
	{Name: "Style", Rows: []Row{
		{Kind: RowLine, Label: "Line", Key: "color"},
	}},
	textTab("Top"),
	{Name: "Coordinates", Rows: []Row{
		{Kind: RowPoint, Label: "#1", Key: "points.0"},
		{Kind: RowPoint, Label: "#2", Key: "points.1"},
	}},
}

// textTab is a line's Text tab, as TradingView's (25.4, compared on 2026-12-09): the text's colour and size on
// one row without a name, the text, and Text alignment, vertical starting at valign and Center.
func textTab(valign string) Tab { return textTabAt(valign, "Center") }

// textTabAt is textTab with Text alignment starting at valign and halign: where the tool draws its text.
// vertical is the tool's own names for the three vertical choices, when they aren't Top, Middle and Bottom.
func textTabAt(valign, halign string, vertical ...string) Tab {
	return Tab{Name: "Text", Rows: []Row{
		{Kind: RowTextStyle, Key: "style.textColor", Options: fontSizes},
		{Kind: RowText, Label: "Text", Key: "text"},
		{Kind: RowAlign, Label: "Text alignment", Key: "style.textAlign", Options: append([]string{valign, halign}, vertical...)},
	}}
}

// plainTextTab is the Text tab of a tool whose text has one place: the colour and size, and the text (a
// range's, and a Text's own, 25.4).
var plainTextTab = Tab{Name: "Text", Rows: []Row{
	{Kind: RowTextStyle, Key: "style.textColor", Options: fontSizes},
	{Kind: RowText, Label: "Text", Key: "text"},
}}

// UnitValues is how the units of a number row's select are saved, in the order of the row's Options, under
// the row's key and "Unit": Risk's "%" and "Money" are inputs.riskUnit's "percent" and "money".
func UnitValues(key string) []string {
	if key == "inputs.risk" {
		return []string{"percent", "money"}
	}
	return nil
}

// levelBehaviour is the behaviour of a one-point tool that marks a level: a horizontal line through the
// point's price with horizontal, across the pane or, with fromPoint, from the point's bar to the pane's right
// edge, and a vertical line down the pane on the point's bar with vertical, which the chart draws on through
// the indicator panes (Line.Panes). The labels of the lines' price and bar stay on the axes while the
// drawing isn't selected, in the line's colour (25.4).
//
// A Horizontal line (horizontal alone) has a square handle at 90% of the pane's width and moves in price
// only: its saved time stays what the click gave it, which the browser reads for the handle. A Vertical line
// (vertical alone) has one at 90% of the pane's height and moves in bars only, keeping its saved price. A
// Horizontal ray and a Crossline have a round handle on their point and move as any drawing does; the ray's
// bar is marked while it is selected. A handle whose place is off the pane is off: a level scrolled out of
// view shows nothing.
func levelBehaviour(horizontal, vertical, fromPoint bool) Behaviour {
	hline := horizontal && !vertical && !fromPoint
	vline := vertical && !horizontal
	b := Behaviour{
		Defaults: func() Style {
			s := fallback()
			if horizontal && !vertical {
				s.FontSize = 12 // 25.4: the Text tab's size of both horizontal levels
			}
			return s
		},
		Build: func(d *Drawing, sp Space, lk Look, out *Scene) {
			buildLevel(d, sp, lk, out, horizontal, vertical, fromPoint)
		},
		Handles: func(d *Drawing, sp Space, dst []Handle) []Handle {
			p := d.Points[0]
			size := sp.Size()
			h := Handle{At: Pt{sp.X(p.Time), sp.Y(p.Price)}, Shape: ShapeDefault}
			switch {
			case hline:
				h = Handle{At: Pt{0.9 * size.X, sp.Y(p.Price)}, Square: true, Shape: ShapeNS}
			case vline:
				h = Handle{At: Pt{sp.X(p.Time), 0.9 * size.Y}, Square: true, Shape: ShapeEW}
			}
			if !onPane(h.At, size) {
				h = Handle{Square: h.Square, Shape: h.Shape, Off: true}
			}
			return append(dst, h)
		},
		Toolbar:  lineToolbar,
		Settings: levelSettings(horizontal, vertical, fromPoint),
	}
	if horizontal && vertical {
		b.Toolbar = crossToolbar
	}
	switch {
	case hline:
		b.Move = func(d *Drawing, sp Space, _, dy float64) {
			p := d.Points[0]
			d.SetPoints([]Point{{p.Time, sp.Price(sp.Y(p.Price) + dy)}})
		}
		b.Drag = func(d *Drawing, _ Space, _ int, to Point, _ Pt, _ Mods) {
			d.SetPoints([]Point{{d.Points[0].Time, to.Price}})
		}
	case vline:
		b.Move = func(d *Drawing, sp Space, bars, _ float64) {
			p := d.Points[0]
			axis := sp.Axis()
			i, ok := axis.Index(p.Time)
			if !ok {
				return
			}
			if t, ok := axis.Time(i + bars); ok {
				d.SetPoints([]Point{{t, p.Price}})
			}
		}
		b.Drag = func(d *Drawing, _ Space, _ int, to Point, _ Pt, _ Mods) {
			d.SetPoints([]Point{{to.Time, d.Points[0].Price}})
		}
	}
	return b
}

// buildLevel adds a level's lines, its text and its marks. A Horizontal line's and a Horizontal ray's text is
// centred over the line's part in the pane, above it (P: the dialog's "Middle" and "Bottom" weren't seen
// drawn); a Vertical line's is turned a quarter, beside the line at the middle of the pane's height (P:
// "Text orientation: Vertical"). A Crossline has none.
func buildLevel(d *Drawing, sp Space, lk Look, out *Scene, horizontal, vertical, fromPoint bool) {
	st := d.Style()
	p := d.Points[0]
	size := sp.Size()
	line := Line{Color: st.Line, Width: st.Width, Dash: st.Dash, Body: true}
	if horizontal {
		y, x := sp.Y(p.Price), 0.0
		if fromPoint {
			x = sp.X(p.Time)
		}
		// A ray from the right edge or past it goes nowhere in the pane.
		if x < size.X {
			l := line
			l.A, l.B = Pt{x, y}, Pt{size.X, y}
			out.Lines = append(out.Lines, l)
			if !vertical {
				alongText(d, Pt{max(x, 0), y}, Pt{size.X, y}, 0, -1, 0, lineTextGap, st, lk, out)
			}
		}
		out.Marks = append(out.Marks, Mark{Price: p.Price, Color: st.Line, Stay: true})
	}
	if vertical {
		x := sp.X(p.Time)
		l := line
		l.A, l.B, l.Panes = Pt{x, 0}, Pt{x, size.Y}, true
		out.Lines = append(out.Lines, l)
		if !horizontal {
			alongText(d, Pt{x, size.Y}, Pt{x, 0}, -math.Pi/2, -1, 0, lineTextGap, st, lk, out)
		}
	}
	if fromPoint || vertical {
		out.Marks = append(out.Marks, Mark{Time: p.Time, OnTime: true, Color: st.Line, Stay: vertical})
	}
}

// onPane is whether p is a finite place on the pane, edges included.
func onPane(p, size Pt) bool {
	return finitePt(p) && p.X >= 0 && p.X <= size.X && p.Y >= 0 && p.Y <= size.Y
}

// crossToolbar is a Crossline's toolbar, which has no text colour (25.2).
var crossToolbar = []Control{
	{LineColor, "Line tool colors", "color"},
	{WidthMenu, "Line tool width", "style.width"},
	{StyleMenu, "Style", "style.dash"},
}

// levelSettings is a level's dialog (25.4): the line and its style; the text, at 12 for a horizontal level
// and 14 for a Vertical line, and none for a Crossline; and the coordinates: the price of a Horizontal line,
// the bar of a Vertical line, both for a Horizontal ray and a Crossline. The point is "#1" in all four, as
// a Trendline's are: TradingView's names for it weren't measured (PR 5 settles them). The Price label, Time
// label and Extend switches aren't built (overview, decision 13).
func levelSettings(horizontal, vertical, fromPoint bool) []Tab {
	point := Row{Kind: RowPoint, Label: "#1", Key: "points.0"}
	switch {
	case horizontal && !vertical && !fromPoint:
		point.Part = PointPrice
	case vertical && !horizontal:
		point.Part = PointBar
	}
	coords := Tab{Name: "Coordinates", Rows: []Row{point}}
	if horizontal && vertical {
		return []Tab{lineSettings[0], coords}
	}
	// The text's place: Middle on a Horizontal line, Bottom on a Horizontal ray (25.4), Top on a Vertical
	// line (P: its Text orientation, Vertical, isn't built).
	valign := "Top"
	switch {
	case horizontal && fromPoint:
		valign = "Bottom"
	case horizontal:
		valign = "Middle"
	}
	return []Tab{lineSettings[0], textTab(valign), coords}
}
