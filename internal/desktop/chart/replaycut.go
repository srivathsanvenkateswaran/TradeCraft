package chart

import (
	"cmp"
	"image"
	"image/color"
	"slices"

	"gioui.org/f32"
	"gioui.org/layout"
	"gioui.org/op/clip"
	"gioui.org/op/paint"

	"tradecraft/internal/desktop/chart/scale"
	"tradecraft/internal/desktop/kept"
	"tradecraft/internal/series"
)

// Replay is what a chart in replay shows: the bars that opened up to End, and Forming in place of the bar
// at End when an update interval builds it.
type Replay struct {
	End     int64          // open time of the last bar shown, a time of Data.Bars
	Forming *series.Candle // nil for whole bars
}

// SetReplay cuts the chart at r; nil shows every bar again. The view keeps its spacing and puts the cut's
// bar where the last bar was against the right edge. The data stays as it is: live bars that come meanwhile
// are kept and shown when the replay ends. The display is made from the cut bars only, so Renko, Kagi and
// the other types made from all the bars show no later price. There is no countdown in replay.
//
// On the types that show the raw bars a study keeps its values, whose indices the cut doesn't move, and draws
// them up to the cut; on the others the studies wait for values computed on the cut bars (Pending).
func (c *Chart) SetReplay(r *Replay) {
	if r == nil && c.replay == nil {
		return
	}
	c.replay = nil
	if r != nil {
		cp := *r
		if cp.Forming != nil {
			f := *cp.Forming
			cp.Forming = &f
		}
		c.replay = &cp
	}
	if c.data == nil {
		return
	}
	c.dropRebuilds()
	c.dataVer++
	c.marksChanged()
	c.hold, c.drag = hold{}, axisDrag{}
	// A step of a replay mostly moves the cut on by a bar: the bars before the old cut are the same, in the
	// same array, and so are their times and time-axis weights, which only the new bars need. The display is
	// made again in the arrays of the old one, so that a step allocates nothing for it.
	old, raw := c.disp, c.rawBars()
	first := 0
	if !old.typ.rebuilt() && len(old.bars) > 0 && len(raw) > 0 && &old.bars[0] == &raw[0] &&
		len(old.times) > 0 && old.times[0] == raw[0].Time+c.data.Shift {
		first = min(len(old.bars), len(raw))
	}
	c.disp = buildDisplayInto(old.typ, raw, c.data.Shift, &old)
	c.setWeights(first)
	c.view.N = len(c.disp.bars) // with the same RightOffset: the cut's bar where the last one was
	if c.view.Width > 0 {
		c.view.SetWidth(c.view.Width)
	}
	if c.disp.typ.rebuilt() {
		c.barsReplaced()
	}
}

// Replay is the chart's replay cut, and whether it has one.
func (c *Chart) Replay() (Replay, bool) {
	if c.replay == nil {
		return Replay{}, false
	}
	r := *c.replay
	if r.Forming != nil {
		f := *r.Forming
		r.Forming = &f
	}
	return r, true
}

// rawBars is the raw bars the display is made from: Data.Bars, or in replay those that opened up to the
// cut, with the forming bar in place of the last.
func (c *Chart) rawBars() []series.Candle {
	if c.data == nil {
		return nil
	}
	bars := c.data.Bars
	if c.replay == nil {
		return bars
	}
	k, ok := slices.BinarySearchFunc(bars, c.replay.End, func(b series.Candle, t int64) int { return cmp.Compare(b.Time, t) })
	if ok {
		k++
	}
	if c.replay.Forming == nil {
		return bars[:k:k] // an append writes elsewhere
	}
	f := *c.replay.Forming
	c.cutBuf = append(c.cutBuf[:0], bars[:k]...)
	if k > 0 && f.Time <= c.cutBuf[k-1].Time {
		c.cutBuf[k-1] = f
	} else {
		c.cutBuf = append(c.cutBuf, f)
	}
	return c.cutBuf
}

// afterCut is whether a raw bar at t is after the replay's cut, where it changes nothing on screen.
func (c *Chart) afterCut(t int64) bool { return c.replay != nil && t > c.replay.End }

// valuesEnd is how many of a study's values a frame draws in replay: those up to the cut. It is 0 for all of
// them, without a replay.
func (c *Chart) valuesEnd() int {
	if c.replay == nil {
		return 0
	}
	return len(c.disp.bars)
}

// BarPick is how the existing bar picking (PickBar, PickedBar, which Go to and the range tabs use, with its
// press-then-drag and Esc) shows itself. Replay picks its start through it.
type BarPick struct {
	On       bool
	Line     bool // the start line that follows the pointer from bar to bar
	DimRight bool // the bars right of it drawn as measurements [A] has it
}

// PickBarWith is PickBar with those options; PickBar(on) stays PickBarWith(BarPick{On: on}). A click ends
// the picking and PickedBar answers as it does today.
func (c *Chart) PickBarWith(p BarPick) {
	c.pick = barPick{on: p.On, line: p.On && p.Line, dim: p.On && p.Line && p.DimRight}
}

// The picking line's look (measurements 35.4): a 2 dp line of TradingView's blue from the top of the price
// pane to the bottom of the last pane, and what is right of it under the background at 70%, which leaves the
// bars at about 30%.
var pickLineColor = color.NRGBA{R: 0x29, G: 0x62, B: 0xff, A: 0xff}

const pickDimAlpha = 179 // 70% of 255

// pickLineDp is the line's width in dp.
const pickLineDp = 2

// drawPickLine draws the picking line at the bar under the pointer, and dims what is right of it. It is
// overlay only: the body stays as it was recorded.
func (c *Chart) drawPickLine(gtx layout.Context, f *frame) {
	b := &c.batch
	b.pickLine, b.pickDim = b.pickLine[:0], b.pickDim[:0]
	if !c.pick.line || f.hover < 0 || !c.hovering || !c.inPlot(c.hover) {
		return
	}
	lw := max(f.lineWidth(), f.px(pickLineDp))
	i := min(f.cross, f.last)
	x := f.px(f.view.X(float64(i))) - lw/2
	b.pickLine = append(b.pickLine, rect{x, 0, x + lw, f.bottom()})
	if c.pick.dim {
		for k := 0; k <= len(f.panes); k++ {
			r := f.plot
			if k > 0 {
				r = f.panes[k-1].rect
			}
			if x+lw < r.Max.X {
				b.pickDim = append(b.pickDim, rect{x + lw, r.Min.Y, r.Max.X, r.Max.Y})
			}
		}
		bg := c.Theme.Bg
		bg.A = pickDimAlpha
		c.fillRects(gtx.Ops, b.pickDim, bg)
	}
	c.fillRects(gtx.Ops, b.pickLine, pickLineColor)
}

// pickTimeTag is the label the picking line has on the time axis, "Re: " and the bar's time as the crosshair
// has it, white on the line's blue (35.4).
func (c *Chart) pickTimeTag(gtx layout.Context, f *frame) {
	i := min(f.cross, f.last)
	s := "Re: " + scale.CrosshairTime(c.timeAt(i), c.data.Time)
	c.batch.pickTag = s
	w := c.axisTextWidth(gtx, f, zeros(s, '1'))
	x1, box := f.timeTagBox(f.view.X(float64(i)), float64(scale.Round(w)))
	rad := f.px(2)
	paint.FillShape(gtx.Ops, pickLineColor, kept.RRect(clip.RRect{Rect: box, SE: rad, SW: rad}))
	base := float64(timeTextY*f.ratio) + c.inkMiddle(gtx, "Apr0", c.Theme.SmallWeight)
	c.axisText(gtx, s, color.NRGBA{R: 255, G: 255, B: 255, A: 255}, c.Theme.SmallWeight, f.px(x1+timePadX), f.bottom()+scale.Round(base))
}

// The scissors that are the pointer while the charts pick, drawn as strokes in dp around the line: the pivot
// is the pointer, two blades go up from it and two rings hang under it.
const (
	scissorsBlade = 11.0
	scissorsSpan  = 4.5 // how far apart the blades' tips are, either side
	scissorsRingY = 8.0
	scissorsRingX = 4.0
	scissorsRingR = 3.2
	scissorsWidth = 1.5
)

// drawScissors draws the scissors with the pivot at p.
func drawScissors(gtx layout.Context, f *frame, p f32.Point, col color.NRGBA) image.Rectangle {
	k := float32(f.ratio)
	at := func(x, y float32) f32.Point { return f32.Pt(p.X+x*k, p.Y+y*k) }
	var path clip.Path
	path.Begin(gtx.Ops)
	// The blades cross at the pivot and end in the rings.
	path.MoveTo(at(-scissorsRingX, scissorsRingY-scissorsRingR))
	path.LineTo(at(scissorsSpan, -scissorsBlade))
	path.MoveTo(at(scissorsRingX, scissorsRingY-scissorsRingR))
	path.LineTo(at(-scissorsSpan, -scissorsBlade))
	for _, x := range [...]float32{-scissorsRingX, scissorsRingX} {
		circle(&path, at(x, scissorsRingY), scissorsRingR*k)
	}
	paint.FillShape(gtx.Ops, col, clip.Stroke{Path: path.End(), Width: scissorsWidth * k}.Op())
	return image.Rectangle{
		Min: at(-scissorsRingX-scissorsRingR-1, -scissorsBlade-1).Round(),
		Max: at(scissorsRingX+scissorsRingR+1, scissorsRingY+scissorsRingR+1).Round(),
	}
}
