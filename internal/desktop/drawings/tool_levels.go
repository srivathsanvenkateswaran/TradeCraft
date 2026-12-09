package drawings

import "tradecraft/internal/state"

// The tools that are several lines between their anchors (measurements 25.4): the Parallel channel, two
// parallel lines with a dashed middle line and a fill between them, and the Fib retracement, a line per level
// between two points with bands between the levels.

func init() {
	Register("channel", channelBehaviour)
}

// channelLines is a channel on screen: its first two points a and b, and off, how far the second line is
// below the first in dp, the same at every x. With fewer than three points the second line is the first.
type channelLines struct {
	A, B  Pt
	Off   float64
	Three bool
}

// channelOn is d's lines in sp. The offset is drawings.js's: with the points on screen a, b and c,
// c.y − (a.y + (b.y − a.y)(c.x − a.x)/(b.x − a.x)), where a and b on one bar divide by 1 instead, so that the
// lines are parallel on screen in every scale mode and the third point may be on any bar.
func channelOn(d *Drawing, sp Space) channelLines {
	a, b := d.Points[0], d.Points[1]
	ch := channelLines{A: Pt{sp.X(a.Time), sp.Y(a.Price)}, B: Pt{sp.X(b.Time), sp.Y(b.Price)}}
	if len(d.Points) >= 3 {
		c := d.Points[2]
		ch.Off, ch.Three = sp.Y(c.Price)-ch.lineY(sp.X(c.Time)), true
	}
	return ch
}

// lineY is the first line's y at x, as drawings.js has it.
func (ch channelLines) lineY(x float64) float64 {
	dx := ch.B.X - ch.A.X
	if dx == 0 {
		dx = 1
	}
	return ch.A.Y + (ch.B.Y-ch.A.Y)*(x-ch.A.X)/dx
}

// second is the second line's ends.
func (ch channelLines) second() (Pt, Pt) {
	return Pt{ch.A.X, ch.A.Y + ch.Off}, Pt{ch.B.X, ch.B.Y + ch.Off}
}

// channelPattern is the middle line's dash: 5 on and 6 off, 1 dp wide (25.4).
var channelPattern = [2]float64{5, 6}

// channelBehaviour is the Parallel channel's: three clicks, the first two the first line and the third the
// second line's place; TradingView's blue, 2 px, with a fill at 0.2 (the fallback's).
var channelBehaviour = Behaviour{
	Defaults: fallback,
	Build:    buildChannel,
	Handles:  channelHandles,
	Drag:     channelDrag,
	Finish: func(d *Drawing, sp Space) {
		ch := channelOn(d, sp)
		setChannel(d, sp, d.Points[0], d.Points[1], ch.Off)
	},
	Toolbar: []Control{
		{LineColor, "Line tool colors", "color"},
		{FillColor, "Line tool backgrounds", "style.fill"},
		{TextColor, "Line tool text colors", "style.textColor"},
		{WidthMenuNarrow, "Line tool width", "style.width"},
	},
	// The seven level rows and Extend aren't built (overview, decision 13).
	Settings: []Tab{
		{Name: "Style", Rows: []Row{
			{Kind: RowLine, Label: "Line", Key: "color"},
			{Kind: RowCheckColor, Label: "Background", Key: "style.fill"},
		}},
		lineSettings[1],
		{Name: "Coordinates", Rows: []Row{
			{Kind: RowPoint, Label: "#1", Key: "points.0"},
			{Kind: RowPoint, Label: "#2", Key: "points.1"},
			{Kind: RowNumber, Label: "Price offset", Key: "offset"},
		}},
	},
}

// buildChannel adds the two lines, the middle line half way between them, the fill between them, and the
// marks: the first two points' prices and bars, and the second line's price at the second point's bar. Before
// the third click it is the first line and its marks.
func buildChannel(d *Drawing, sp Space, _ Look, out *Scene) {
	st := d.Style()
	ch := channelOn(d, sp)
	line := Line{Color: st.Line, Width: st.Width, Dash: st.Dash, Body: true}
	line.A, line.B = ch.A, ch.B
	out.Lines = append(out.Lines, line)
	a, b := d.Points[0], d.Points[1]
	out.Marks = append(out.Marks, Mark{Price: a.Price, Color: st.Line}, Mark{Price: b.Price, Color: st.Line})
	if ch.Three {
		a2, b2 := ch.second()
		line.A, line.B = a2, b2
		out.Lines = append(out.Lines, line)
		mid := Line{A: Pt{ch.A.X, ch.A.Y + ch.Off/2}, B: Pt{ch.B.X, ch.B.Y + ch.Off/2}, Color: st.Line, Width: 1,
			Pattern: channelPattern, Body: true}
		out.Lines = append(out.Lines, mid)
		out.Fills = append(out.Fills, Fill{P: []Pt{ch.A, ch.B, b2, a2}, Color: st.Fill, Body: true})
		out.Marks = append(out.Marks, Mark{Price: sp.Price(b2.Y), Color: st.Line})
	}
	out.Marks = append(out.Marks, Mark{Time: a.Time, OnTime: true, Color: st.Line}, Mark{Time: b.Time, OnTime: true, Color: st.Line})
}

// channelHandles is the channel's six handles, in the order channelDrag numbers them: round ones on the
// first line's ends (the first point, then the second) and on the second line's, then square ones on the
// middles of the first line and the second. Before the third click, the round ones on the first line.
func channelHandles(d *Drawing, sp Space, dst []Handle) []Handle {
	ch := channelOn(d, sp)
	dst = append(dst, Handle{At: ch.A, Shape: ShapeDefault}, Handle{At: ch.B, Shape: ShapeDefault})
	if !ch.Three {
		return dst
	}
	a2, b2 := ch.second()
	mid := func(p, q Pt) Pt { return Pt{(p.X + q.X) / 2, (p.Y + q.Y) / 2} }
	return append(dst, Handle{At: a2, Shape: ShapeDefault}, Handle{At: b2, Shape: ShapeDefault},
		Handle{At: mid(ch.A, ch.B), Square: true, Shape: ShapeNS}, Handle{At: mid(a2, b2), Square: true, Shape: ShapeNS})
}

// channelDrag moves handle h to the point `to`, at the pointer `at` (measured, section 30.4). Either line's
// end on the first point's bar moves the first point, and the third with it, keeping the width; either end on
// the second point's bar moves the second point, keeping the width. The square on the first line moves it,
// both points by the same distance on screen, so that it passes through the pointer at the pointer's x, and
// leaves the second line where it is; the square on the second line moves that line the same way. The
// third point is then saved as Finish saves it, on the first point's bar.
func channelDrag(d *Drawing, sp Space, h int, to Point, at Pt, _ Mods) {
	if len(d.Points) < 3 {
		return
	}
	ch := channelOn(d, sp)
	a, b, off := d.Points[0], d.Points[1], ch.Off
	toY := sp.Y(to.Price)
	switch h {
	case 0:
		a = to
	case 1:
		b = to
	case 2:
		a = Point{to.Time, sp.Price(toY - off)}
	case 3:
		b = Point{to.Time, sp.Price(toY - off)}
	case 4:
		dy := toY - ch.lineY(at.X)
		a.Price, b.Price = sp.Price(ch.A.Y+dy), sp.Price(ch.B.Y+dy)
		off -= dy
	case 5:
		off = toY - ch.lineY(at.X)
	default:
		return
	}
	setChannel(d, sp, a, b, off)
}

// setChannel gives d the points a and b, and a third on a's bar off dp below a on screen, the second line's
// left end. It changes nothing when that has no price the scale can give.
func setChannel(d *Drawing, sp Space, a, b Point, off float64) {
	c := Point{a.Time, sp.Price(sp.Y(a.Price) + off)}
	d.SetPoints([]Point{a, b, c})
}

// The keys of this file's tools that a toolbar control or a dialog row names beside the style keys every tool
// has, for the selected drawing's toolbar and its dialog (PR 5) to read and write:
//
//   - "offset": a Parallel channel's price offset, the second line's price less the first's at the second
//     point's bar (25.4), a float64.

// KeyValue is the value of key for d, and false for a key this file doesn't have.
func KeyValue(d *Drawing, key string) (any, bool) {
	switch {
	case key == "offset" && d.Info != nil && d.Info.ID == "channel" && len(d.Points) >= 3:
		return channelOffset(d.Points), true
	}
	return nil, false
}

// SetKey writes v to key in raw, and is false for a key this file doesn't have or a value of the wrong kind.
func SetKey(raw *state.Drawing, key string, v any) bool {
	switch {
	case key == "offset":
		f, ok := v.(float64)
		if !ok || !finite(f) || len(raw.Points) < 3 {
			return false
		}
		d, ok := Decode(*raw)
		if !ok {
			return false
		}
		a := d.Points[0]
		if !d.SetPoints([]Point{a, d.Points[1], {a.Time, a.Price + f}}) {
			return false
		}
		raw.Points = d.Raw.Points
		return true
	}
	return false
}

// channelOffset is the price offset of a channel with the points p: the third point's price less the first
// line's at the third point's time, which on a linear scale is the offset at any bar.
func channelOffset(p []Point) float64 {
	a, b, c := p[0], p[1], p[2]
	if c.Time == a.Time {
		return c.Price - a.Price
	}
	dt := b.Time - a.Time
	if dt == 0 {
		dt = 1
	}
	return c.Price - (a.Price + (b.Price-a.Price)*(c.Time-a.Time)/dt)
}
