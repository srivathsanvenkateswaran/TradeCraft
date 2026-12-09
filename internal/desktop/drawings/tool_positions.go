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
		Finish: func(d *Drawing, sp Space) {
			writeLevels(d, DefaultPosition(sp, d.Points[0], dir))
		},
	}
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
	switch h {
	case handleTarget:
		lv.Target = to.Price
	case handleStop:
		lv.Stop = to.Price
	case handleWidth:
		lv.Right = to.Time
	case handleEntry:
		step := priceStep(sp)
		lo, hi := math.Min(lv.Stop, lv.Target)+step, math.Max(lv.Stop, lv.Target)-step
		lv.Entry = math.Max(lo, math.Min(hi, to.Price))
		lv.Left = atLeastABarLeft(sp.Axis(), to.Time, lv.Right)
	default:
		return
	}
	SetLevels(d, sp, lv)
}

// movePosition is a body drag by whole bars and dy dp: both edges move by the bars, keeping a fraction of
// a bar a point saved on another timeframe has, and every level by the entry's change of price, so that they
// keep their distances in price (25.1, on a log scale too). The target is written, also for a position the
// browser made without one.
func movePosition(d *Drawing, sp Space, bars, dy float64) {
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

// buildPosition adds the target's zone, then the stop's, between the box's edges; then the entry's line,
// the target's and the stop's, 1 dp wide by default; and the marks: the three prices in their colours, of
// which the entry's stays while the position isn't selected, and both edges' bars.
func buildPosition(d *Drawing, sp Space, look Look, out *Scene) {
	st := d.Style()
	lv := LevelsOf(d)
	b := positionBoxOf(lv, sp)
	zone := func(y float64, c color.NRGBA) Fill { // clockwise from the top left corner
		top, bottom := math.Min(b.Entry, y), math.Max(b.Entry, y)
		return Fill{P: []Pt{{b.L, top}, {b.R, top}, {b.R, bottom}, {b.L, bottom}}, Color: c, Body: true}
	}
	level := func(y float64, c color.NRGBA) Line {
		return Line{A: Pt{b.L, y}, B: Pt{b.R, y}, Color: c, Width: st.Width, Body: true}
	}
	out.Fills = append(out.Fills, zone(b.Target, st.Target), zone(b.Stop, st.Stop))
	out.Lines = append(out.Lines, level(b.Entry, st.Line), level(b.Target, opaque(st.Target)), level(b.Stop, opaque(st.Stop)))
	out.Marks = append(out.Marks,
		Mark{Price: lv.Target, Color: opaque(st.Target)},
		Mark{Price: lv.Entry, Color: st.Line, Stay: true},
		Mark{Price: lv.Stop, Color: opaque(st.Stop)},
		Mark{Time: lv.Left, OnTime: true, Color: st.Line},
		Mark{Time: lv.Right, OnTime: true, Color: st.Line})
}
