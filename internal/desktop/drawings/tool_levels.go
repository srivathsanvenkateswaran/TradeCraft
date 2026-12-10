package drawings

import (
	"image/color"
	"math"
	"slices"
	"strconv"
	"strings"

	"tradecraft/internal/state"
)

// The tools that are several lines between their anchors (measurements 25.4): the Parallel channel, two
// parallel lines with a dashed middle line and a fill between them, and the Fib retracement, a line per level
// between two points with bands between the levels.

func init() {
	Register("channel", channelBehaviour)
	Register("fib", fibBehaviour)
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

// squareLineY is the first line's y at x for a square handle's drag: lineY, or the line's middle when its
// two points are on one bar, where lineY's slope is the line's height a dp and a pointer a little beside the
// bar would throw the line far away.
func (ch channelLines) squareLineY(x float64) float64 {
	if ch.B.X == ch.A.X {
		return (ch.A.Y + ch.B.Y) / 2
	}
	return ch.lineY(x)
}

// second is the second line's ends.
func (ch channelLines) second() (Pt, Pt) {
	return Pt{ch.A.X, ch.A.Y + ch.Off}, Pt{ch.B.X, ch.B.Y + ch.Off}
}

// channelPattern is the middle line's dash: 5 on and 6 off, 1 dp wide (25.4).
var channelPattern = [2]float64{5, 6}

// channelBehaviour is the Parallel channel's: three clicks, the first two the first line and the third the
// second line's price at the second point's bar; TradingView's blue, 2 px, with a fill at 0.2 (the fallback's).
var channelBehaviour = Behaviour{
	Defaults: fallback,
	Build:    buildChannel,
	Handles:  channelHandles,
	Drag:     channelDrag,
	// The third click sets the second line through the pointer's price at the second point's bar, whichever
	// bar the pointer is on (25.4), and saves it as TradingView does, on the first point's bar (30.4).
	Finish: func(d *Drawing, sp Space, _ bool) {
		ch := channelOn(d, sp)
		setChannel(d, sp, d.Points[0], d.Points[1], sp.Y(d.Points[2].Price)-ch.B.Y)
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
		textTabAt("Top", "Left"),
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
func buildChannel(d *Drawing, sp Space, lk Look, out *Scene) {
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
		out.Fills = append(out.Fills, Fill{P: []Pt{ch.A, ch.B, b2, a2}, Color: st.FillShown(), Body: !st.NoFill})
		out.Marks = append(out.Marks, Mark{Price: sp.Price(b2.Y), Color: st.Line})
		channelText(d, ch, st, lk, out)
	}
	out.Marks = append(out.Marks, Mark{Time: a.Time, OnTime: true, Color: st.Line}, Mark{Time: b.Time, OnTime: true, Color: st.Line})
}

// channelTextAbove is how far above the upper line's left end a channel's text is, in dp (30.5).
const channelTextAbove = 11

// channelText adds a channel's text, or its hint: along the upper of its two lines, whichever point made it,
// left-aligned from that line's left end, the middle of its line 11 dp above it (30.5: alignment "Top" and
// "Left").
func channelText(d *Drawing, ch channelLines, st Style, lk Look, out *Scene) {
	left, right := ch.A, ch.B
	if right.X < left.X {
		left, right = right, left
	}
	// The upper line for Top, which is where it is without a saved alignment; the middle line for Middle and
	// the lower line for Bottom (P: only Top and Left were measured).
	up, down := min(ch.Off, 0), max(ch.Off, 0)
	off := up
	switch {
	case st.Aligned && st.AlignV == 0:
		off = ch.Off / 2
	case st.Aligned && st.AlignV > 0:
		off = down
	}
	left.Y, right.Y = left.Y+off, right.Y+off
	lift := max(0, channelTextAbove-st.FontSize/2)
	alongText(d, left, right, upright(math.Atan2(right.Y-left.Y, right.X-left.X)), -1, -1, lift, st, lk, out)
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
		dy := toY - ch.squareLineY(at.X)
		a.Price, b.Price = sp.Price(ch.A.Y+dy), sp.Price(ch.B.Y+dy)
		off -= dy
	case 5:
		off = toY - ch.squareLineY(at.X)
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
//   - "offset": a Parallel channel's price offset (25.4), a float64: the third point's price less the first
//     line's at the third point's time, which on a linear scale is the second line's price less the first's at
//     every bar, the second point's too. A channel whose first two points are on one bar has the third point's
//     price less the first's.
//   - "style.levels.*.color": a Fib retracement's colour button (30.4). It reads as the colours of the levels
//     that are on, in their order, a []color.NRGBA for the button's gradient; a color.NRGBA written to it
//     becomes every level's colour, those that are off too, and the diagonal's (`color`).
//   - "style.levels": how many level rows a Fib's dialog has (RowLevels), an int: the saved levels', or 24.
//   - "style.levels.N.visible", "style.levels.N.value", "style.levels.N.color": row N's check (a bool), its
//     number (a float64, or nil for a saved level without one) and its colour (a color.NRGBA), read from the
//     saved levels or the default list. The first write of any of them on a Fib without saved levels writes
//     the default list first (25.4: the levels are written, all 24, when the user changes one).
//   - "colorVisible": a Fib's Trend line check (a bool), the dialog's RowCheckColor of the key `color`. It is
//     saved as `style.trendLine`, absent for ticked; `color` stays as it is, so the levels and marks that take
//     it, and the browser's own levels, keep their colour.
//   - "target" and "points.1.price" of a Long or Short position (tool_positions.go): the target and the stop
//     as the position is drawn, float64s, also for a browser's position without a target or with its stop on
//     the wrong side. They are written through SetLevelKey, which needs the space for the clamps.

// KeyValue is the value of key for d, and false for a key d's tool doesn't have here.
func KeyValue(d *Drawing, key string) (any, bool) {
	tool := ""
	if d.Info != nil {
		tool = d.Info.ID
	}
	switch {
	case tool == "channel" && key == "offset" && len(d.Points) >= 3:
		return channelOffset(d.Points), true
	case isPosition(tool) && (key == "target" || key == "points.1.price") && len(d.Points) >= 2:
		lv := LevelsOf(d)
		if key == "target" {
			return lv.Target, true
		}
		return lv.Stop, true
	case tool != "fib":
		return nil, false
	case key == "style.levels.*.color":
		var out []color.NRGBA
		for _, l := range d.Style().Levels {
			if l.Visible {
				out = append(out, l.Color)
			}
		}
		return out, true
	case key == "style.levels":
		if d.Raw.Style != nil && d.Raw.Style.Levels != nil {
			return len(d.Raw.Style.Levels), true
		}
		return len(fibLevels), true
	case key == "colorVisible":
		return trendLineOn(d.Raw.Style), true
	}
	if i, part, ok := levelKey(key); ok {
		var l state.FibLevel
		switch {
		case d.Raw.Style != nil && d.Raw.Style.Levels != nil:
			if i >= len(d.Raw.Style.Levels) {
				return nil, false
			}
			l = d.Raw.Style.Levels[i]
		case i < len(fibLevels):
			lv := DefaultFibLevels()[i]
			l = state.FibLevel{Value: new(lv.Value), Visible: new(lv.Visible), Color: new(FormatColor(lv.Color))}
		default:
			return nil, false
		}
		lv, hasValue := readLevel(l, DefaultFibLevels(), fibGrey)
		switch part {
		case "visible":
			return lv.Visible, true
		case "value":
			if !hasValue {
				return nil, true
			}
			return lv.Value, true
		case "color":
			return lv.Color, true
		}
	}
	return nil, false
}

// levelKey reads "style.levels.N.visible", "style.levels.N.value" and "style.levels.N.color".
func levelKey(key string) (i int, part string, ok bool) {
	rest, ok := strings.CutPrefix(key, "style.levels.")
	if !ok {
		return 0, "", false
	}
	n, part, ok := strings.Cut(rest, ".")
	if !ok || part != "visible" && part != "value" && part != "color" {
		return 0, "", false
	}
	i, err := strconv.Atoi(n)
	if err != nil || i < 0 {
		return 0, "", false
	}
	return i, part, true
}

// SetKey writes v to key in raw, and is false for a key raw's tool doesn't have here or a value of the wrong
// kind, leaving raw as it was.
func SetKey(raw *state.Drawing, key string, v any) bool {
	tool := ""
	if raw.Type != nil {
		tool = *raw.Type
	}
	switch {
	case tool == "text" && key == "style.textColor":
		// A Text's colour is its text's and the browser's box behind it (overview, decision 19).
		c, ok := v.(color.NRGBA)
		if !ok {
			return false
		}
		st := state.Style{}
		if raw.Style != nil {
			st = *raw.Style
		}
		st.TextColor, raw.Color = new(FormatColor(c)), new(FormatColor(c))
		raw.Style = &st
		return true
	case tool == "channel" && key == "offset":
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
	case tool != "fib":
		return false
	case key == "style.levels.*.color":
		c, ok := v.(color.NRGBA)
		if !ok {
			return false
		}
		text := FormatColor(c)
		levels := savedLevels(raw)
		for i := range levels {
			levels[i].Color = new(text)
		}
		raw.Color = new(text)
		return true
	case key == "colorVisible":
		on, ok := v.(bool)
		if !ok {
			return false
		}
		st := state.Style{}
		if raw.Style != nil {
			st = *raw.Style
		}
		st.TrendLine = &on
		raw.Style = &st
		return true
	}
	i, part, ok := levelKey(key)
	if !ok {
		return false
	}
	var visible *bool
	var value *float64
	var colour *string
	switch x := v.(type) {
	case bool:
		visible = &x
	case float64:
		value = &x
	case color.NRGBA:
		colour = new(FormatColor(x))
	}
	switch {
	case part == "visible" && visible == nil, part == "value" && (value == nil || !finite(*value)), part == "color" && colour == nil:
		return false
	}
	n := len(fibLevels)
	if raw.Style != nil && raw.Style.Levels != nil {
		n = len(raw.Style.Levels)
	}
	if i >= n {
		return false
	}
	l := &savedLevels(raw)[i]
	switch part {
	case "visible":
		l.Visible = visible
	case "value":
		l.Value = value
	case "color":
		l.Color = colour
	}
	return true
}

// savedLevels gives raw a style of its own with a list of levels of its own, the default list when it had
// none, and is that list, whose levels share nothing with what raw had but their Extra, which a write
// doesn't change.
func savedLevels(raw *state.Drawing) []state.FibLevel {
	st := state.Style{}
	if raw.Style != nil {
		st = *raw.Style
	}
	if st.Levels == nil {
		for _, l := range DefaultFibLevels() {
			st.Levels = append(st.Levels, state.FibLevel{Value: new(l.Value), Color: new(FormatColor(l.Color)), Visible: new(l.Visible)})
		}
	} else {
		st.Levels = slices.Clone(st.Levels)
		for i, l := range st.Levels {
			st.Levels[i] = state.FibLevel{Value: clonePtr(l.Value), Color: clonePtr(l.Color), Visible: clonePtr(l.Visible), Extra: l.Extra}
		}
	}
	raw.Style = &st
	return st.Levels
}

func clonePtr[T any](p *T) *T {
	if p == nil {
		return nil
	}
	return new(*p)
}

// channelOffset is the price offset of a channel with the points p: the third point's price less the first
// line's at the third point's time, which on a linear scale is the offset at any bar; the third point's price
// less the first's when the third point is on the first's bar or the first two are on one bar.
func channelOffset(p []Point) float64 {
	a, b, c := p[0], p[1], p[2]
	if c.Time == a.Time || b.Time == a.Time {
		return c.Price - a.Price
	}
	return c.Price - (a.Price + (b.Price-a.Price)*(c.Time-a.Time)/(b.Time-a.Time))
}

// fibGrey is the Fib retracement's diagonal and its levels 0 and 1 (25.4).
var fibGrey = color.NRGBA{0x80, 0x80, 0x80, 0xff}

// fibLevels is TradingView's list of levels in its dialog's order (25.4): the eleven that are on, then the
// thirteen that are off, each with its colour (30.4).
var fibLevels = []struct {
	v   float64
	col uint32
	on  bool
}{
	{0, 0x808080, true}, {0.236, 0xf23645, true}, {0.382, 0xff9800, true}, {0.5, 0x4caf50, true},
	{0.618, 0x089981, true}, {0.786, 0x00bcd4, true}, {1, 0x808080, true}, {1.618, 0x2962ff, true},
	{2.618, 0xf23645, true}, {3.618, 0x9c27b0, true}, {4.236, 0xe91e63, true},
	{1.272, 0xff9800, false}, {1.414, 0xf23645, false}, {2.272, 0xff9800, false}, {2.414, 0x4caf50, false},
	{2, 0x089981, false}, {3, 0x00bcd4, false}, {3.272, 0x808080, false}, {3.414, 0x2962ff, false},
	{4, 0xf23645, false}, {4.272, 0x9c27b0, false}, {4.414, 0xe91e63, false}, {4.618, 0xff9800, false},
	{4.764, 0x089981, false},
}

// DefaultFibLevels is TradingView's 24 levels, eleven of them on, in a new list.
func DefaultFibLevels() []Level {
	out := make([]Level, len(fibLevels))
	for i, l := range fibLevels {
		out[i] = Level{Value: l.v, Color: color.NRGBA{uint8(l.col >> 16), uint8(l.col >> 8), uint8(l.col), 0xff}, Visible: l.on}
	}
	return out
}

// LevelText is a level's value as its label writes it: "0", "0.236", "1", "1.618".
func LevelText(v float64) string { return strconv.FormatFloat(v, 'f', -1, 64) }

// The labels of a Fib's levels (25.4): 12 sp in the level's colour, their right end 8 dp left of the lines.
const (
	fibLabelSize = 12
	fibLabelAway = 8
)

// fibBehaviour is the Fib retracement's: two clicks, the first level 1 and the second level 0; a line per
// level that is on between the two bars, the bands between them, the dashed diagonal and the labels. Two
// round handles, one on each point.
var fibBehaviour = Behaviour{
	Defaults: func() Style {
		fill := fibGrey
		fill.A = 51
		return Style{Line: fibGrey, Width: 2, Dash: Solid, Fill: fill, Text: fibGrey, FontSize: fibLabelSize, Levels: DefaultFibLevels()}
	},
	Build: buildFib,
	Toolbar: []Control{
		{LineColor, "Line tool colors", "style.levels.*.color"},
		{WidthMenu, "Line tool width", "style.width"},
	},
	// The dialog is 457 dp wide for its levels (25.5). Extend, Use one color, Background, Reverse, Prices,
	// Levels, Labels, Text, Font size and Fib levels based on log scale aren't built (overview, decision 13),
	// nor the levels line's style.
	Settings: []Tab{
		{Name: "Style", Rows: []Row{
			{Kind: RowCheckColor, Label: "Trend line", Key: "color"},
			{Kind: RowWidth, Label: "Levels line", Key: "style.width"},
			{Kind: RowLevels, Label: "Levels", Key: "style.levels"},
		}},
		{Name: "Coordinates", Rows: []Row{
			{Kind: RowPoint, Label: "#1", Key: "points.0"},
			{Kind: RowPoint, Label: "#2", Key: "points.1"},
		}},
	},
}

// fibTexts is a Fib's labels' lines as they were last built, kept on the drawing so that a build of a Fib
// that hasn't moved writes no text: the price step they were written with, and each level that is on's price
// and line, in the list's order. A build that finds another price or step makes a new one, so the lines a scene
// has already got stay as they were.
type fibTexts struct {
	min    float64
	prices []float64
	lines  []string
}

// fibLines is the labels' lines of the levels that are on, at the prices of their level, from d's fibTexts or
// written now.
func fibLines(d *Drawing, sp Space, on []Level, price func(v float64) float64) []string {
	min := sp.MinMove()
	if t := d.fib; t != nil && t.min == min && len(t.prices) == len(on) {
		same := true
		for i, lv := range on {
			if t.prices[i] != price(lv.Value) {
				same = false
				break
			}
		}
		if same {
			return t.lines
		}
	}
	t := &fibTexts{min: min, prices: make([]float64, len(on)), lines: make([]string, len(on))}
	for i, lv := range on {
		p := price(lv.Value)
		t.prices[i], t.lines[i] = p, LevelText(lv.Value)+" ("+sp.PriceText(p)+")"
	}
	d.fib = t
	return t.lines
}

// buildFib adds the levels' lines, in the list's order, then the diagonal unless the Trend line is off; the bands between the levels that
// are on, taken by value, each in the colour of the one farther from 0 at 0.2, but for those wholly above or
// below the pane; and a label per level whose line is on the pane or within a label's height of it. A level's
// price is b + (a − b) · value, as in drawings.js, with a the first point and b the second.
func buildFib(d *Drawing, sp Space, _ Look, out *Scene) {
	st := d.Style()
	a, b := d.Points[0], d.Points[1]
	pa, pb := Pt{sp.X(a.Time), sp.Y(a.Price)}, Pt{sp.X(b.Time), sp.Y(b.Price)}
	x0, x1 := min(pa.X, pb.X), max(pa.X, pb.X)
	h := sp.Size().Y
	price := func(v float64) float64 { return b.Price + (a.Price-b.Price)*v }

	var buf [32]Level
	on := buf[:0]
	for _, lv := range st.Levels {
		if lv.Visible {
			on = append(on, lv)
		}
	}
	lines := fibLines(d, sp, on, price)
	for i, lv := range on {
		y := sp.Y(price(lv.Value))
		out.Lines = append(out.Lines, Line{A: Pt{x0, y}, B: Pt{x1, y}, Color: lv.Color, Width: st.Width, Dash: st.Dash, Body: true})
		if y >= -fibLabelSize && y <= h+fibLabelSize {
			out.Labels = append(out.Labels, Label{
				At: Pt{x0 - fibLabelAway, y}, Lines: lines[i : i+1 : i+1],
				H: AlignEnd, V: AlignMiddle, Color: lv.Color, Size: fibLabelSize, Body: true,
			})
		}
	}
	// The diagonal is linestyle 2, dashed (30.4): 10 on and 12 off at 2 dp, as TradingView dashes it at
	// every width (30.2). The Trend line's check leaves it out.
	if trendLineOn(d.Raw.Style) {
		out.Lines = append(out.Lines, Line{A: pa, B: pb, Color: st.Line, Width: st.Width, Dash: Dashed, Body: true})
	}

	slices.SortStableFunc(on, func(p, q Level) int {
		switch {
		case p.Value < q.Value:
			return -1
		case p.Value > q.Value:
			return 1
		}
		return 0
	})
	for i := 1; i < len(on); i++ {
		lo, hi := on[i-1], on[i]
		y0, y1 := sp.Y(price(lo.Value)), sp.Y(price(hi.Value))
		if max(y0, y1) < 0 || min(y0, y1) > h {
			continue // wholly above or below the pane
		}
		col := hi.Color
		if abs(lo.Value) > abs(hi.Value) {
			col = lo.Color
		}
		col.A = uint8(float64(col.A)*0.2 + 0.5)
		corners := out.points(4)
		corners[0], corners[1], corners[2], corners[3] = Pt{x0, y0}, Pt{x1, y0}, Pt{x1, y1}, Pt{x0, y1}
		out.Fills = append(out.Fills, Fill{P: corners, Color: col, Body: true})
	}
	out.Marks = append(out.Marks,
		Mark{Price: a.Price, Color: st.Line}, Mark{Price: b.Price, Color: st.Line},
		Mark{Time: a.Time, OnTime: true, Color: st.Line}, Mark{Time: b.Time, OnTime: true, Color: st.Line})
}

// trendLineOn is whether a Fib's diagonal is drawn: its style's trendLine, true when it isn't saved.
func trendLineOn(st *state.Style) bool { return st == nil || st.TrendLine == nil || *st.TrendLine }

func abs(v float64) float64 {
	if v < 0 {
		return -v
	}
	return v
}
