package kit

import (
	"image"

	"gioui.org/f32"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
	"gioui.org/unit"

	"tradecraft/internal/desktop/theme"
)

// Lengths of a checkbox, in dp: tradingview.com's in its Settings dialog (tradingview-ui-measurements.md, 19).
const (
	checkboxSide   unit.Dp = 18
	checkboxRadius unit.Dp = 3
	checkboxGap    unit.Dp = 8 // between the box and the label
	checkboxTick   unit.Dp = 2 // the tick's stroke
)

// The tick's three points in the box, in dp: TradingView's goes 3 down and to the right and then 6 up and
// to the right, in a box of 11 × 9 that is 3.5 from the checkbox's left and 4.5 from its top.
var checkboxTickPoints = [3]f32.Point{{X: 4.5, Y: 8.5}, {X: 7.5, Y: 11.5}, {X: 13.5, Y: 5.5}}

// Checkbox is TradingView's: a box of 18 dp that is filled and ticked while Value is set, and its label
// after it. The caller keeps it between frames.
//
// A click on the box or the label flips it, and so does Space when Tab has given it the focus, which it
// shows with a ring. Enter doesn't, as on tradingview.com.
type Checkbox struct {
	Label    string
	Value    bool
	Disabled bool

	area    Area
	changed bool
}

// update flips the checkbox for each click.
func (c *Checkbox) update(gtx layout.Context) {
	c.area.Disabled, c.area.spaceOnly = c.Disabled, true
	for c.area.Clicked(gtx) {
		c.Value, c.changed = !c.Value, true
	}
}

// Focused is whether the checkbox has the keyboard's focus, as of its last Layout.
func (c *Checkbox) Focused() bool { return c.area.Focused() }

// Changed is whether the checkbox was flipped since it was asked last. Value is the new state. It may be
// asked with a context without events for a checkbox that is laid out with them, as a Button's Clicked.
func (c *Checkbox) Changed(gtx layout.Context) bool {
	c.update(gtx)
	changed := c.changed
	c.changed = false
	return changed
}

// Layout draws the box and the label, 18 dp high. A label that has no room is cut off.
func (c *Checkbox) Layout(gtx layout.Context, th *Theme) layout.Dimensions {
	// A click that is found here wasn't there for a Changed before this Layout: that of a caller who asks
	// with a context without events. It hears of it in the next frame.
	if was := c.Value; gtx.Enabled() {
		if c.update(gtx); c.Value != was {
			gtx.Execute(op.InvalidateCmd{})
		}
	}
	side, gap := gtx.Dp(checkboxSide), gtx.Dp(checkboxGap)
	box := image.Rectangle{Max: image.Pt(side, side)}
	fill, tick, text := th.ToggleOnBg, th.SwitchThumb, th.Text
	if c.Disabled { // (P): TradingView's wasn't seen
		fill = theme.ForLinearBlend(theme.RGBA(fill.R, fill.G, fill.B, disabledAlpha), th.Panel)
		text = th.DisabledText
	}
	radius := gtx.Dp(checkboxRadius)
	if c.Value {
		Fill(gtx, box, radius, fill)
		scale := gtx.Metric.PxPerDp
		var p clip.Path
		p.Begin(gtx.Ops)
		p.MoveTo(checkboxTickPoints[0].Mul(scale))
		p.LineTo(checkboxTickPoints[1].Mul(scale))
		p.LineTo(checkboxTickPoints[2].Mul(scale))
		paint.FillShape(gtx.Ops, tick, clip.Stroke{Path: p.End(), Width: float32(checkboxTick) * scale}.Op())
	} else {
		Border(gtx, box, radius, fill)
	}

	size := image.Pt(side, side)
	if c.Label != "" {
		lgtx := gtx
		lgtx.Constraints = layout.Constraints{Max: image.Pt(max(0, gtx.Constraints.Max.X-side-gap), 1<<20)}
		m := op.Record(gtx.Ops)
		label := th.Label(lgtx, c.Label, Roomy, text).Size
		call := m.Stop()
		at := op.Offset(image.Pt(side+gap, (side-label.Y)/2)).Push(gtx.Ops)
		call.Add(gtx.Ops)
		at.Pop()
		size.X += gap + label.X
	}
	a := &c.area
	a.Label, a.Disabled, a.On, a.spaceOnly = c.Label, c.Disabled, c.Value, true
	return a.Layout(gtx, th, size, checkboxRadius)
}
