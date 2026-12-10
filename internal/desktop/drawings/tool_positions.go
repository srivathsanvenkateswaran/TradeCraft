package drawings

import (
	"image/color"
	"math"
)

// Long position and Short position (measurements 25.4, 25.6): one click places TradingView's default box,
// a zone from the entry to the target and one from the entry to the stop.

func init() {
	Register("long", positionBehaviour(1))
	Register("short", positionBehaviour(-1))
}

// The positions' colours (25.4): the entry's line #808080, the target's zone rgba(8, 153, 129, 0.2) and the
// stop's rgba(242, 54, 69, 0.2), the text white at 12.
var (
	positionGrey       = color.NRGBA{0x80, 0x80, 0x80, 0xff}
	positionTargetFill = color.NRGBA{8, 153, 129, 51}
	positionStopFill   = color.NRGBA{242, 54, 69, 51}
	positionText       = color.NRGBA{0xff, 0xff, 0xff, 0xff}
)

// positionDefaults is TradingView's style of a position: lines 1 dp wide, the entry's in `color`.
func positionDefaults() Style {
	return Style{Line: positionGrey, Width: 1, Dash: Solid, Fill: positionTargetFill, Text: positionText, FontSize: 12,
		Stop: positionStopFill, Target: positionTargetFill}
}

// positionBehaviour is Long position's with dir 1 and Short position's with dir -1.
func positionBehaviour(dir float64) Behaviour {
	return Behaviour{
		Defaults: positionDefaults,
		Build:    buildPosition,
		Handles:  positionHandles,
		Drag:     dragPosition,
		Move:     movePosition,
		Finish: func(d *Drawing, sp Space, _ bool) {
			writeLevels(d, DefaultPosition(sp, d.Points[0], dir))
		},
		Toolbar:  positionToolbar,
		Settings: positionSettings,
	}
}

// positionToolbar is the selected position's toolbar, left of Settings (25.2). "Create limit order" is
// paper trading's, stage 4.
var positionToolbar = []Control{
	{TextColor, "Text color", "style.textColor"},
	{TargetColor, "Profit background color", "style.targetColor"},
	{StopColor, "Stop background color", "style.stopColor"},
}

// The Inputs tab's selects (25.4): Risk's unit, saved in inputs.riskUnit as "percent" and "money" (the app
// has no currencies, so the money unit is named "Money" (P)), and QTY precision, saved in
// inputs.qtyPrecision as the option's index: 0 for "Default", N for N decimals (P: TradingView's list
// wasn't read beyond its first row).
var (
	riskUnits     = []string{"%", "Money"}
	qtyPrecisions = []string{"Default", "1", "2", "3", "4", "5", "6", "7", "8"}
)

// positionSettings is a position's dialog (25.4): Inputs and Style, no Coordinates. Risk's row has its unit
// as Options: the select after its field writes inputs.riskUnit. The level rows' keys are LevelKeyValue's
// and SetLevelKey's. Not built (overview, decision 13): the account's currency, Price labels, Stats, Compact
// stats mode and Always show stats.
var positionSettings = []Tab{
	{Name: "Inputs", Rows: []Row{
		{Kind: RowNumber, Label: "Account size", Key: "inputs.accountSize"},
		{Kind: RowNumber, Label: "Lot size", Key: "inputs.lotSize"},
		{Kind: RowNumber, Label: "Risk", Key: "inputs.risk", Options: riskUnits},
		{Kind: RowNumber, Label: "Entry price", Key: "points.0.price"},
		{Kind: RowNumber, Label: "Leverage", Key: "inputs.leverage"},
		{Kind: RowHeader, Label: "PROFIT LEVEL"},
		{Kind: RowNumber, Label: "Ticks", Key: "profitLevel"},
		{Kind: RowNumber, Label: "Price", Key: "target"},
		{Kind: RowHeader, Label: "STOP LEVEL"},
		{Kind: RowNumber, Label: "Ticks", Key: "stopLevel"},
		{Kind: RowNumber, Label: "Price", Key: "points.1.price"},
		{Kind: RowSelect, Label: "QTY precision", Key: "inputs.qtyPrecision", Options: qtyPrecisions},
	}},
	{Name: "Style", Rows: []Row{
		{Kind: RowColor, Label: "Lines", Key: "color"},
		{Kind: RowColor, Label: "Stop color", Key: "style.stopColor"},
		{Kind: RowColor, Label: "Target color", Key: "style.targetColor"},
		{Kind: RowTextColor, Label: "Text", Key: "style.textColor", Options: fontSizes},
	}},
}

// The handles' numbers (25.4): square on the target's and the stop's left ends, round on the entry's, and
// square on the entry's right end for the width.
const (
	handleTarget = iota
	handleEntry
	handleStop
	handleWidth
)

// positionHandles is the four handles in their numbers' order. The width's is on the right edge, whichever
// way round the points are saved.
func positionHandles(d *Drawing, sp Space, dst []Handle) []Handle {
	b := positionBoxOf(LevelsOf(d), sp)
	return append(dst,
		Handle{At: Pt{b.L, b.Target}, Square: true, Shape: ShapeNS},
		Handle{At: Pt{b.L, b.Entry}, Shape: ShapeDefault},
		Handle{At: Pt{b.L, b.Stop}, Square: true, Shape: ShapeNS},
		Handle{At: Pt{b.R, b.Entry}, Square: true, Shape: ShapeEW})
}

// dragPosition moves handle h to the point `to`, which the magnet has moved already: the target's or the
// stop's price alone; the width, the right edge's bar; the entry, its price and the left edge's bar, with
// target and stop keeping their prices, the entry kept a price step inside them and a bar left of the right
// edge (P). SetLevels keeps the target and the stop on their sides and writes rr.
func dragPosition(d *Drawing, sp Space, h int, to Point, _ Pt, _ Mods) {
	lv := LevelsOf(d)
	before := lv
	switch h {
	case handleTarget:
		lv.Target = to.Price
	case handleStop:
		lv.Stop = to.Price
	case handleWidth:
		lv.Right = to.Time
	case handleEntry:
		lv.Entry = entryBetween(lv, to.Price, priceStep(sp))
		lv.Left = atLeastABarLeft(sp.Axis(), to.Time, lv.Right)
	default:
		return
	}
	if lv == before { // a drag that ends where it began writes nothing, not even a missing target
		return
	}
	SetLevels(d, sp, lv)
}

// movePosition is a body drag by whole bars and dy dp: both edges move by the bars, keeping a fraction of
// a bar a point saved on another timeframe has, and every level by the entry's change of price, so that they
// keep their distances in price (25.1, on a log scale too). The target is written, also for a position the
// browser made without one.
func movePosition(d *Drawing, sp Space, bars, dy float64) {
	// A drag back to where it began writes nothing, not even a missing target. The chart works the press's
	// place out through the scale and back, which leaves a few 1e-14 dp of it.
	if bars == 0 && math.Abs(dy) < 1e-9 {
		return
	}
	lv := LevelsOf(d)
	axis := sp.Axis()
	shift := func(t float64) (float64, bool) {
		i, ok := axis.Position(t)
		if !ok {
			return 0, false
		}
		return axis.Time(i + bars)
	}
	left, okL := shift(lv.Left)
	right, okR := shift(lv.Right)
	if !okL || !okR {
		return
	}
	delta := sp.Price(sp.Y(lv.Entry)+dy) - lv.Entry
	lv.Left, lv.Right = left, right
	lv.Entry, lv.Stop, lv.Target = lv.Entry+delta, lv.Stop+delta, lv.Target+delta
	SetLevels(d, sp, lv)
}

// opaque is c at full opacity: the colour of a zone's line.
func opaque(c color.NRGBA) color.NRGBA {
	c.A = 0xff
	return c
}

// positionBox is where lv is on screen: the left and right edges, at least a bar apart (a saved position
// on one bar is drawn a bar wide, (P)), and the entry's, the target's and the stop's y.
type positionBox struct {
	L, R, Entry, Target, Stop float64
}

func positionBoxOf(lv Levels, sp Space) positionBox {
	b := positionBox{L: sp.X(lv.Left), R: sp.X(lv.Right), Entry: sp.Y(lv.Entry), Target: sp.Y(lv.Target), Stop: sp.Y(lv.Stop)}
	if !(b.R > b.L) {
		b.R = b.L + sp.BarSpacing()
	}
	return b
}

// sumsMemo is a position's sums and what they were worked out from.
type sumsMemo struct {
	lv   Levels
	acc  Account
	data uint64
	last int
	sums Sums
}

// sumsOf is SumsOf, kept for the next build while the levels, the account, the bars' version and the last
// bar are the same, so that a frame of a pan doesn't walk every box's bars again. A Look without a version
// (Data 0) works it out each time.
func (d *Drawing) sumsOf(sp Space, lv Levels, acc Account, look Look) Sums {
	if m := d.sums; look.Data != 0 && m != nil && m.lv == lv && m.acc == acc && m.data == look.Data && m.last == look.LastIndex {
		return m.sums
	}
	s := SumsOf(sp, lv, acc, look)
	if look.Data != 0 {
		if d.sums == nil {
			d.sums = new(sumsMemo)
		}
		*d.sums = sumsMemo{lv: lv, acc: acc, data: look.Data, last: look.LastIndex, sums: s}
	}
	return s
}

// boxCorners is the box from x0 to x1 between the heights y0 and y1, clockwise from its top left corner, in
// the scene's memory for corners.
func boxCorners(out *Scene, x0, x1, y0, y1 float64) []Pt {
	top, bottom := math.Min(y0, y1), math.Max(y0, y1)
	p := out.points(4)
	p[0], p[1], p[2], p[3] = Pt{x0, top}, Pt{x1, top}, Pt{x1, bottom}, Pt{x0, bottom}
	return p
}

// buildPosition adds the target's zone, then the stop's, between the box's edges; then the entry's line,
// the target's and the stop's, 1 dp wide by default; the way since the entry (positionTrace); the labels
// while the position is selected or under the pointer (positionLabels); and the marks: the three prices in
// their colours, of which the entry's stays while the position isn't selected, and both edges' bars in
// 25.3's #2962ff, the colour of the band between them (P: 25.4 doesn't give the positions' time labels).
func buildPosition(d *Drawing, sp Space, look Look, out *Scene) {
	st := d.Style()
	lv := LevelsOf(d)
	b := positionBoxOf(lv, sp)
	zone := func(y float64, c color.NRGBA) Fill {
		return Fill{P: boxCorners(out, b.L, b.R, b.Entry, y), Color: c, Body: true}
	}
	level := func(y float64, c color.NRGBA) Line {
		return Line{A: Pt{b.L, y}, B: Pt{b.R, y}, Color: c, Width: st.Width, Body: true}
	}
	out.Fills = append(out.Fills, zone(b.Target, st.Target), zone(b.Stop, st.Stop))
	out.Lines = append(out.Lines, level(b.Entry, st.Line), level(b.Target, opaque(st.Target)), level(b.Stop, opaque(st.Stop)))
	acc := AccountOf(d)
	sums := d.sumsOf(sp, lv, acc, look)
	positionTrace(sp, lv, b, sums, st, out)
	if look.Selected || look.Hover {
		positionLabels(sp, lv, b, sums, acc, st, out)
	}
	out.Marks = append(out.Marks,
		Mark{Price: lv.Target, Color: opaque(st.Target)},
		Mark{Price: lv.Entry, Color: st.Line, Stay: true},
		Mark{Price: lv.Stop, Color: opaque(st.Stop)},
		Mark{Time: lv.Left, OnTime: true, Color: browserBlue},
		Mark{Time: lv.Right, OnTime: true, Color: browserBlue})
}

// The trace's line (25.6): 1 dp, dash 5 and gap 6, an arrow head of 7 dp.
var traceDash = [2]float64{5, 6}

const (
	traceWidth = 1
	traceHead  = 7
)

// positionTrace adds the way since the entry over the bars of sums' trace (25.6, 30.4): the zone between the
// entry and the result's price drawn once more, in the target's colour for a gain and the stop's for a loss,
// so that it is twice as dense there; and a dashed line in the entry's colour from the entry at the trace's
// first bar to that price at its last, with an arrow head. The result's price is the level reached, or the
// close of the trace's last bar. Neither is a body: the zones under them are.
func positionTrace(sp Space, lv Levels, b positionBox, sums Sums, st Style, out *Scene) {
	if sums.To <= sums.From {
		return
	}
	axis := sp.Axis()
	t0, ok0 := axis.Time(float64(sums.From))
	t1, ok1 := axis.Time(float64(sums.To))
	if !ok0 || !ok1 {
		return
	}
	x0, x1 := sp.X(t0), sp.X(t1)
	y := sp.Y(lv.Entry + lv.Dir*sums.PnL)
	col := st.Stop
	if sums.Gain {
		col = st.Target
	}
	out.Fills = append(out.Fills, Fill{P: boxCorners(out, x0, x1, b.Entry, y), Color: col})
	out.Lines = append(out.Lines, Line{A: Pt{x0, b.Entry}, B: Pt{x1, y}, Color: st.Line, Width: traceWidth, Pattern: traceDash, Head: traceHead})
}

// The labels (25.6): 14 dp beyond their line, a box of radius 4 about 9 dp wider than its text with 4 dp
// above and below each line, the middle one's two lines 12 dp apart (20 dp high for one line, 32 for two, at
// 12 sp).
const (
	positionLabelAway   = 14
	positionLabelRadius = 4
	positionLabelPadX   = 4.5
	positionLabelPadY   = 4
	positionLabelGap    = 12
)

// positionLabels adds the target's label beyond the target's line, the stop's beyond the stop's, and the
// result's on the target's side of the entry in the target's colour while it is a gain, or on the stop's
// side in the stop's colour while it is a loss, with a 1 dp white line round it. Each is centred on the box,
// in the text colour and size, and a body (P).
func positionLabels(sp Space, lv Levels, b positionBox, sums Sums, acc Account, st Style, out *Scene) {
	lines := sums.lines(sp, lv, acc)
	x := (b.L + b.R) / 2
	label := func(y float64, up bool, fill color.NRGBA, text ...string) Label {
		l := Label{At: Pt{x, y + positionLabelAway}, Lines: text, H: AlignMiddle, V: AlignStart, Align: AlignMiddle,
			Color: st.Text, Size: st.FontSize, Box: true, BoxFill: fill, Radius: positionLabelRadius,
			PadX: positionLabelPadX, PadY: positionLabelPadY, LineGap: positionLabelGap, Body: true}
		if up {
			l.At.Y, l.V = y-positionLabelAway, AlignEnd
		}
		return l
	}
	targetUp, stopUp := b.Target <= b.Entry, b.Stop < b.Entry // on screen, whichever way the scale goes
	middle := label(b.Entry, stopUp, opaque(st.Stop), lines[2], lines[3])
	if sums.Gain {
		middle = label(b.Entry, targetUp, opaque(st.Target), lines[2], lines[3])
	}
	middle.BoxLine = positionText
	out.Labels = append(out.Labels,
		label(b.Target, targetUp, opaque(st.Target), lines[0]),
		label(b.Stop, stopUp, opaque(st.Stop), lines[1]),
		middle)
}
