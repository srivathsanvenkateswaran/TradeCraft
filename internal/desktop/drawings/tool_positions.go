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
		Finish: func(d *Drawing, sp Space) {
			writeLevels(d, DefaultPosition(sp, d.Points[0], dir))
		},
	}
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
