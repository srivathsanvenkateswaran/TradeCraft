package drawings

import (
	"image/color"
	"math"
)

// The tools drawn as a box between two clicked corners (measurements 25.4): Rectangle, and the three
// ranges, Price range, Date range and Date and price range, which the browser saves as `measure`; and the
// transient Measure (24.6) and Zoom in (24.7), which the chart draws and never saves.

func init() {
	Register("rect", rectBehaviour)
	Register("pricerange", rangeBehaviour(true, false, true))
	Register("daterange", rangeBehaviour(false, true, true))
	Register("measure", rangeBehaviour(true, true, false))
	Register("tool:measure", measureBehaviour)
	Register("tool:zoomin", zoomBehaviour)
	Register("tool:zoomout", Behaviour{}) // a click on its button steps back; nothing is drawn
}

// box is the two saved points as a box on screen: its corners in the order top left, top right, bottom
// right, bottom left, and which saved point each side belongs to: the point whose price is the top side's
// and the bottom side's, and whose time is the left side's and the right side's.
type box struct {
	C                        [4]Pt
	Top, Bottom, Left, Right int
}

// boxOf is d's first two points as a box. Of two points on one level, or one bar, the first is the top, or
// the left.
func boxOf(d *Drawing, sp Space) box {
	a, b := d.Points[0], d.Points[1]
	pa, pb := Pt{sp.X(a.Time), sp.Y(a.Price)}, Pt{sp.X(b.Time), sp.Y(b.Price)}
	bx := box{Top: 0, Bottom: 1, Left: 0, Right: 1}
	if pb.X < pa.X {
		bx.Left, bx.Right = 1, 0
	}
	if pb.Y < pa.Y {
		bx.Top, bx.Bottom = 1, 0
	}
	p := [2]Pt{pa, pb}
	x0, x1 := p[bx.Left].X, p[bx.Right].X
	y0, y1 := p[bx.Top].Y, p[bx.Bottom].Y
	bx.C = [4]Pt{{x0, y0}, {x1, y0}, {x1, y1}, {x0, y1}}
	return bx
}

// corner is the corner of b that has point px's x and point py's y.
func (b box) corner(px, py int) Pt {
	x, y := b.C[0].X, b.C[0].Y
	if px == b.Right {
		x = b.C[1].X
	}
	if py == b.Bottom {
		y = b.C[2].Y
	}
	return Pt{x, y}
}

// boxHandles adds the handles asked for: the two clicked corners, round, the first point's first; with
// corners4 the other two after them, the first point's time with the second's price and then the other way
// round, and then each corner has a diagonal resize cursor, as a Rectangle's on TradingView (the comparison
// of PR 6, item 6); with mids the four sides' middles, square, clockwise from the top: ns-resize on the top
// and bottom (25.1), ew-resize on the sides (P).
func boxHandles(b box, corners4, mids bool, dst []Handle) []Handle {
	shape := func(px, py int) Shape {
		switch {
		case !corners4:
			return ShapeDefault
		case (px == b.Left) == (py == b.Top):
			return ShapeNWSE
		}
		return ShapeNESW
	}
	dst = append(dst, Handle{At: b.corner(0, 0), Shape: shape(0, 0)}, Handle{At: b.corner(1, 1), Shape: shape(1, 1)})
	if corners4 {
		dst = append(dst, Handle{At: b.corner(0, 1), Shape: shape(0, 1)}, Handle{At: b.corner(1, 0), Shape: shape(1, 0)})
	}
	if mids {
		mid := func(p, q Pt) Pt { return Pt{(p.X + q.X) / 2, (p.Y + q.Y) / 2} }
		dst = append(dst,
			Handle{At: mid(b.C[0], b.C[1]), Square: true, Shape: ShapeNS},
			Handle{At: mid(b.C[1], b.C[2]), Square: true, Shape: ShapeEW},
			Handle{At: mid(b.C[2], b.C[3]), Square: true, Shape: ShapeNS},
			Handle{At: mid(b.C[3], b.C[0]), Square: true, Shape: ShapeEW})
	}
	return dst
}

// boxDrag moves handle h of boxHandles' list with corners4 and mids to the point `to`: a clicked corner is
// its point; another corner takes the time of one point and the price of the other; a side's middle changes
// the price of the point whose side it is, or its time.
func boxDrag(d *Drawing, sp Space, h int, to Point) {
	p := append([]Point(nil), d.Points...)
	switch h {
	case 0, 1:
		p[h] = to
	case 2:
		p[0].Time, p[1].Price = to.Time, to.Price
	case 3:
		p[1].Time, p[0].Price = to.Time, to.Price
	case 4, 5, 6, 7:
		b := boxOf(d, sp)
		switch h {
		case 4:
			p[b.Top].Price = to.Price
		case 5:
			p[b.Right].Time = to.Time
		case 6:
			p[b.Bottom].Price = to.Price
		case 7:
			p[b.Left].Time = to.Time
		}
	default:
		return
	}
	d.SetPoints(p)
}

// boxMarks adds a mark on each of the two points' prices and bars in col, which show while the drawing is
// selected (25.3): a drawing's line colour, as the lines' marks are (tool_lines.go).
func boxMarks(a, b Point, col color.NRGBA, out *Scene) {
	out.Marks = append(out.Marks,
		Mark{Price: a.Price, Color: col}, Mark{Price: b.Price, Color: col},
		Mark{Time: a.Time, OnTime: true, Color: col}, Mark{Time: b.Time, OnTime: true, Color: col})
}

// rectPurple is Rectangle's colour (25.4).
var rectPurple = color.NRGBA{0x9c, 0x27, 0xb0, 0xff}

// rectBehaviour is Rectangle's: two clicks on opposite corners; an outline in the line's colour, width and
// style, and a fill inside it; round handles on the corners and square ones on the sides' middles.
var rectBehaviour = Behaviour{
	Defaults: func() Style {
		fill := rectPurple
		fill.A = 51 // 0.2
		return Style{Line: rectPurple, Width: 2, Dash: Solid, Fill: fill, Text: rectPurple, FontSize: 14}
	},
	Build: buildRect,
	Handles: func(d *Drawing, sp Space, dst []Handle) []Handle {
		return boxHandles(boxOf(d, sp), true, true, dst)
	},
	Drag: func(d *Drawing, sp Space, h int, to Point, _ Pt, _ Mods) {
		boxDrag(d, sp, h, to)
	},
	Toolbar: []Control{
		{LineColor, "Line tool colors", "color"},
		{FillColor, "Line tool backgrounds", "style.fill"},
		{TextColor, "Line tool text colors", "style.textColor"},
		{WidthMenu, "Line tool width", "style.width"},
		{StyleMenu, "Style", "style.dash"},
	},
	// Extend and Middle line aren't built (overview, decision 13). The border's style is in the popup of the
	// Border row, as a line's is (lineSettings).
	Settings: []Tab{
		{Name: "Style", Rows: []Row{
			{Kind: RowLine, Label: "Border", Key: "color"},
			{Kind: RowCheckColor, Label: "Background", Key: "style.fill"},
		}},
		// The text starts in the middle of the box, TradingView's "Inside" (25.4), which stands where a line
		// has Middle.
		textTabAt("Inside", "Center", "Top", "Inside", "Bottom"),
		lineSettings[2],
	},
}

// buildRect adds the fill and the four sides, clockwise from the top left corner as a stroked rectangle is
// drawn, so that a dashed outline's dashes go on round the corners. The sides are Joined: the corners are
// square, as strokeRect's are (25.4).
func buildRect(d *Drawing, sp Space, look Look, out *Scene) {
	st := d.Style()
	b := boxOf(d, sp)
	// Its inside is a hit only while it is selected (the comparison of PR 6 with TradingView, item 2).
	out.Fills = append(out.Fills, Fill{P: append([]Pt(nil), b.C[:]...), Color: st.FillShown(), Body: look.Selected && !st.NoFill})
	along := 0.0
	for i := range 4 {
		p, q := b.C[i], b.C[(i+1)%4]
		out.Lines = append(out.Lines, Line{A: p, B: q, Color: st.Line, Width: st.Width, Dash: st.Dash, Phase: along, Body: true, Joined: true})
		along += math.Hypot(q.X-p.X, q.Y-p.Y)
	}
	// Its text, or its hint, in the box's middle (25.4: "Inside" and "Center"), or where its saved Text
	// alignment says: above the box for Top and under it for Bottom, lineTextGap away; from its left side for
	// Left and up to its right side for Right, that far in when it is inside (P: only the default was
	// measured).
	at, ha, va := Pt{(b.C[0].X + b.C[2].X) / 2, (b.C[0].Y + b.C[2].Y) / 2}, AlignMiddle, AlignMiddle
	if st.Aligned {
		x0, x1 := min(b.C[0].X, b.C[2].X), max(b.C[0].X, b.C[2].X)
		y0, y1 := min(b.C[0].Y, b.C[2].Y), max(b.C[0].Y, b.C[2].Y)
		in := 0.0
		switch {
		case st.AlignV < 0:
			at.Y, va = y0-lineTextGap, AlignEnd
		case st.AlignV > 0:
			at.Y, va = y1+lineTextGap, AlignStart
		default:
			in = lineTextGap
		}
		switch {
		case st.AlignH < 0:
			at.X, ha = x0+in, AlignStart
		case st.AlignH > 0:
			at.X, ha = x1-in, AlignEnd
		}
	}
	placedText(d, at, 0, ha, va, 0, st, look, true, out)
	// The marks are #2962ff whatever the line's colour: TradingView's purple Rectangle has blue ones (the
	// comparison of PR 6, item 3), against the rule PR 4 set for the lines (P: a coloured range not tried).
	boxMarks(d.Points[0], d.Points[1], browserBlue, out)
}

// rangeLook is how rangeScene draws a range: its colours (Marks the labels on the axes'), the widths of the edge lines and the arrows, the
// arrows' heads, which arrows and which lines of the label (Price, Time), whether the box has lines on the
// edges the arrows cross, the label's padding above and below its lines, and whether the label is at least
// as wide as the box.
type rangeLook struct {
	Fill, Line, Arrow, LabelFill, LabelText, Marks color.NRGBA
	LineWidth, ArrowWidth, Head                    float64
	Price, Time                                    bool
	EdgeLines                                      bool
	LabelPadY                                      float64
	LabelAsWideAsTheBox                            bool
}

// The label of a range (measurements 25.4, 24.6): 12 sp, its lines 20 dp apart and centred, 9 dp of room on
// each side of the widest (P: 24.6's 18 dp for Measure's), a box of radius 4, 10 dp from the range's box.
const (
	rangeLabelSize   = 12
	rangeLabelGap    = 20
	rangeLabelPadX   = 9
	rangeLabelRadius = 4
	rangeLabelAway   = 10
)

// rangeScene builds a range from a to b into out with the colours of lk: the box's fill, the edge lines, the
// arrows from a to b, the label over the box's middle, and the marks of both points in lk.Marks. The label is
// 10 dp from the box on the side the price arrow points to: above it for a rise, under it for a fall of a
// price step or more (measurements 30.4). Measure uses it too.
func rangeScene(a, b Point, sp Space, lk rangeLook, out *Scene) {
	pa, pb := Pt{sp.X(a.Time), sp.Y(a.Price)}, Pt{sp.X(b.Time), sp.Y(b.Price)}
	x0, x1 := math.Min(pa.X, pb.X), math.Max(pa.X, pb.X)
	y0, y1 := math.Min(pa.Y, pb.Y), math.Max(pa.Y, pb.Y)
	mid := Pt{(x0 + x1) / 2, (y0 + y1) / 2}
	// The inside is never a hit; the edge lines, the arrows and the label are (the comparison of PR 6, item 2).
	out.Fills = append(out.Fills, Fill{P: []Pt{{x0, y0}, {x1, y0}, {x1, y1}, {x0, y1}}, Color: lk.Fill})

	edge := Line{Color: lk.Line, Width: lk.LineWidth, Body: true}
	arrow := Line{Color: lk.Arrow, Width: lk.ArrowWidth, Head: lk.Head, Body: true}
	if lk.EdgeLines && lk.Price {
		edge.A, edge.B = Pt{x0, pa.Y}, Pt{x1, pa.Y}
		out.Lines = append(out.Lines, edge)
		edge.A, edge.B = Pt{x0, pb.Y}, Pt{x1, pb.Y}
		out.Lines = append(out.Lines, edge)
	}
	if lk.EdgeLines && lk.Time {
		edge.A, edge.B = Pt{pa.X, y0}, Pt{pa.X, y1}
		out.Lines = append(out.Lines, edge)
		edge.A, edge.B = Pt{pb.X, y0}, Pt{pb.X, y1}
		out.Lines = append(out.Lines, edge)
	}
	// An arrow of no length is no arrow, and one shorter than its head has no head (the comparison of PR 6,
	// item 10: a Date range over two bars 6 px apart is a shaft alone).
	add := func(a, b Pt) {
		l := arrow
		l.A, l.B = a, b
		if math.Hypot(b.X-a.X, b.Y-a.Y) < l.Head {
			l.Head = 0
		}
		out.Lines = append(out.Lines, l)
	}
	if lk.Time && pa.X != pb.X {
		add(Pt{pa.X, mid.Y}, Pt{pb.X, mid.Y})
	}
	if lk.Price && pa.Y != pb.Y {
		add(Pt{mid.X, pa.Y}, Pt{mid.X, pb.Y})
	}

	st := statsOf(sp, a, b, lk.Time) // the volume only for the volume line
	var lines []string
	if lk.Price {
		lines = append(lines, st.PriceLine(sp))
	}
	if lk.Time {
		lines = append(lines, st.TimeLine(), st.VolumeLine(sp))
	}
	l := Label{
		At: Pt{mid.X, y0 - rangeLabelAway}, Lines: lines, H: AlignMiddle, V: AlignEnd, Align: AlignMiddle,
		Color: lk.LabelText, Size: rangeLabelSize, Box: true, BoxFill: lk.LabelFill,
		Radius: rangeLabelRadius, PadX: rangeLabelPadX, PadY: lk.LabelPadY, LineGap: rangeLabelGap, Body: true,
	}
	// Where the price arrow points: above the box for a rise and under it for a fall (30.4), the other way
	// round on an inverted scale, where higher prices are lower down (P: not tried on TradingView).
	if higherUp := sp.Price(0) >= sp.Price(sp.Size().Y); falls(sp, a, b) == higherUp {
		l.At, l.V = Pt{mid.X, y1 + rangeLabelAway}, AlignStart
	}
	if lk.LabelAsWideAsTheBox {
		l.MinWidth = x1 - x0
	}
	out.Labels = append(out.Labels, l)
	boxMarks(a, b, lk.Marks, out)
}

// The saved ranges' label (25.4): #222222 with white text in the dark theme, white with black text in the
// light one, 25 dp high for one line (6.5 dp above and below a 12 sp line), 45 for two and 65 for three.
var (
	rangeLabelDark  = color.NRGBA{0x22, 0x22, 0x22, 0xff}
	rangeLabelLight = color.NRGBA{0xff, 0xff, 0xff, 0xff}
)

const rangeLabelPadY = 6.5

// rangeBehaviour is a saved range's: with price, the Price range's arrow up the middle and its line; with
// time, the Date range's arrow across and its lines; both, a Date and price range. edges draws a line on
// each of the two prices (Price range) or down each side (Date range). Two clicks; a round handle on each
// clicked corner, which is its point.
func rangeBehaviour(price, time, edges bool) Behaviour {
	return Behaviour{
		Defaults: func() Style {
			fill := browserBlue
			fill.A = 38 // 0.15
			return Style{Line: browserBlue, Width: 2, Dash: Solid, Fill: fill, Text: browserBlue, FontSize: 12}
		},
		Build: func(d *Drawing, sp Space, look Look, out *Scene) {
			st := d.Style()
			lk := rangeLook{
				Fill: st.FillShown(), Line: st.Line, Arrow: st.Line, LabelFill: rangeLabelLight, LabelText: color.NRGBA{A: 0xff}, Marks: st.Line,
				LineWidth: st.Width, ArrowWidth: st.Width, Head: 14, Price: price, Time: time, EdgeLines: edges,
				LabelPadY: rangeLabelPadY,
			}
			if look.Dark {
				lk.LabelFill, lk.LabelText = rangeLabelDark, rangeLabelLight
			}
			rangeScene(d.Points[0], d.Points[1], sp, lk, out)
			// Its text in the middle of the box, centred, 12 sp, selected or not (measurements 30.5); no hint.
			b := boxOf(d, sp)
			placedText(d, Pt{(b.C[0].X + b.C[2].X) / 2, (b.C[0].Y + b.C[2].Y) / 2}, 0, AlignMiddle, AlignMiddle, 0, st, look, false, out)
			if n := len(out.Labels); n > 0 && out.Labels[n-1].Editable {
				out.Labels[n-1].Body = false // a range's inside is never a hit (PR 6), its text with it
			}
		},
		Handles: func(d *Drawing, sp Space, dst []Handle) []Handle {
			return boxHandles(boxOf(d, sp), false, false, dst)
		},
		Toolbar: rangeToolbar,
		// Extend, Stats, Label and Label background aren't built (overview, decision 13), nor the Date and
		// price range's Border.
		Settings: []Tab{
			{Name: "Style", Rows: []Row{
				{Kind: RowLine, Label: "Line", Key: "color"},
				{Kind: RowCheckColor, Label: "Background", Key: "style.fill"},
			}},
			plainTextTab,
			lineSettings[2],
		},
	}
}

// rangeToolbar is a range's toolbar, left of Settings (25.2).
var rangeToolbar = []Control{
	{LineColor, "Color", "color"},
	{FillColor, "Background color", "style.fill"},
	{TextColor, "Line tool text colors", "style.textColor"},
	{WidthMenu, "Line tool width", "style.width"},
}

// measureLook is the look of Measure (24.6), the same in both themes: upward a fill rgba(41, 98, 255, 0.2),
// arrows #1e53e5 1 dp wide with heads of two 7 dp strokes, and a #2962ff label with white text; downward a
// fill rgba(247, 82, 95, 0.2) with the arrows and the label #f7525f. Both arrows, no edge lines; the label
// is 70 dp high for its three lines, and as wide as the box or its widest line and 18 dp.
func measureLook(down bool) rangeLook {
	lk := rangeLook{
		Fill: color.NRGBA{41, 98, 255, 51}, Arrow: color.NRGBA{0x1e, 0x53, 0xe5, 0xff},
		LabelFill: browserBlue, LabelText: color.NRGBA{0xff, 0xff, 0xff, 0xff}, Marks: browserBlue, // blue downward too
		ArrowWidth: 1, Head: 7, Price: true, Time: true, LabelPadY: 9, LabelAsWideAsTheBox: true,
	}
	if down {
		red := color.NRGBA{0xf7, 0x52, 0x5f, 0xff}
		lk.Fill, lk.Arrow, lk.LabelFill = color.NRGBA{0xf7, 0x52, 0x5f, 51}, red, red
	}
	return lk
}

// measureBehaviour draws Measure from its two points, which the chart keeps: it has no handles, and the
// chart neither selects it nor writes it.
var measureBehaviour = Behaviour{
	Build: func(d *Drawing, sp Space, _ Look, out *Scene) {
		a, b := d.Points[0], d.Points[1]
		rangeScene(a, b, sp, measureLook(falls(sp, a, b)), out)
	},
	Handles: func(_ *Drawing, _ Space, dst []Handle) []Handle { return dst },
}

// zoomBehaviour draws Zoom in's box from its two points, which the chart keeps (24.7, the same in both
// themes): a fill rgba(41, 98, 255, 0.3) inside a 1 dp line rgba(41, 98, 255, 0.8) on its edges, as
// fillRect and strokeRect draw them. The line is four fills that don't overlap, so that no part of it is
// blended twice, and the fill is inside it. Nothing of it is a body.
var zoomBehaviour = Behaviour{
	Build: func(d *Drawing, sp Space, _ Look, out *Scene) {
		b := boxOf(d, sp)
		x0, y0, x1, y1 := b.C[0].X, b.C[0].Y, b.C[2].X, b.C[2].Y
		rect := func(l, t, r, bt float64, c color.NRGBA) Fill {
			return Fill{P: []Pt{{l, t}, {r, t}, {r, bt}, {l, bt}}, Color: c}
		}
		const h = 0.5 // half the line
		line := color.NRGBA{41, 98, 255, 204}
		out.Fills = append(out.Fills,
			rect(x0+h, y0+h, x1-h, y1-h, color.NRGBA{41, 98, 255, 77}), // 0.3
			rect(x0-h, y0-h, x1+h, y0+h, line),
			rect(x0-h, y1-h, x1+h, y1+h, line),
			rect(x0-h, y0+h, x0+h, y1-h, line),
			rect(x1-h, y0+h, x1+h, y1-h, line))
	},
	Handles: func(_ *Drawing, _ Space, dst []Handle) []Handle { return dst },
}
