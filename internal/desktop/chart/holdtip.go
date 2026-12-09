package chart

import (
	"image"
	"image/color"
	"time"

	"gioui.org/f32"
	"gioui.org/font"
	"gioui.org/io/pointer"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
	"gioui.org/unit"

	"tradecraft/internal/desktop/chart/scale"
	"tradecraft/internal/desktop/theme"
)

// The values tooltip on a long press (measurements 30.8): a press held still on a pane for about 700 ms shows a
// box of the bar under the pointer, its open, high, low, close, change and volume, right of the pointer and level
// with it. While the press is held the box follows the pointer and the chart doesn't pan; it goes at the release.
// A finger does the same. The Cursors flyout's switch "Values tooltip on long press" turns it off (HoldTip).
//
// Not measured, and (P): the light theme's colours (the selected drawing's toolbar's card, FloatingBg, which is
// the dark theme's #131313 too, with the theme's text), and how far the pointer may move during the delay, which is
// a click's slop for the mouse and a tap's for a finger.

// HoldTip is the delay and the box's lengths in dp (30.8): 233 × 164 for six rows of 24 (3 dp above and below
// an 18 dp line), padding 10 16, corners of 6, 12 dp right of the pointer.
const (
	holdDelay  = 700 * time.Millisecond // 697 ms, one press
	holdGap    = 12.0
	holdWidth  = 233.0
	holdPadX   = 16.0
	holdPadY   = 10.0
	holdRow    = 24.0
	holdRadius = 6.0
	holdText   = unit.Sp(13)
	holdRows   = 6
)

// holdNames are the rows' names.
var holdNames = [holdRows]string{"Open", "High", "Low", "Close", "Change", "Vol"}

// holdTipState is a press that can become a hold, and the box while it shows.
type holdTipState struct {
	pending bool       // a press that hasn't moved, before the delay ends
	on      bool       // the box shows
	at      time.Time  // when the press came
	from    f32.Point  // where, in the chart's local device pixels
	pos     f32.Point  // where the pointer is now
	finger  bool       // the press is a finger's, of id
	id      pointer.ID //
	// What the last frame drew, for tests.
	box        image.Rectangle
	rows       [holdRows][2]string
	valueColor color.NRGBA
}

// holdPress is a press at pos that no drawing took: it can become a hold, with the switch on and no tool armed.
// A press on a drawing, a locked one which pans, isn't one: a finger held there opens the drawing's menu
// (draw_selected.go), and one thing answers a hold (P).
func (c *Chart) holdPress(pos f32.Point, finger bool, id pointer.ID) {
	c.holdTip = holdTipState{}
	if !c.HoldTip || c.drawIn.tool != "" || !c.inPlot(pos) || !c.ready() {
		return
	}
	if _, _, on := c.hitAt(pos); on {
		return
	}
	c.holdTip = holdTipState{pending: true, at: c.inputNow, from: pos, pos: pos, finger: finger, id: id}
}

// holdMove is the press moved to pos. It is true while the box shows, which takes the move from the pan; a move
// further than a click's slop before the delay ends the wait, and the press pans.
func (c *Chart) holdMove(pos f32.Point) bool {
	h := &c.holdTip
	if h.on {
		h.pos = pos
		return true
	}
	slop := float64(clickSlop)
	if h.finger {
		slop = tapSlop
	}
	if h.pending && !c.within(h.from, pos, slop) {
		h.pending = false
	}
	return false
}

// holdEnd is the press let go or taken away: the box goes.
func (c *Chart) holdEnd() { c.holdTip = holdTipState{} }

// placeHold shows the box once the delay is over, or asks for the frame at its end.
func (c *Chart) placeHold(gtx layout.Context) {
	h := &c.holdTip
	if !h.pending || h.on {
		return
	}
	if end := h.at.Add(holdDelay); gtx.Now.Before(end) {
		c.askFrame(gtx, end)
		return
	}
	h.pending, h.on = false, true
	c.dragging = false // the press pans no more
}

// drawHold draws the box of the bar under the pointer while the press is held.
func (c *Chart) drawHold(gtx layout.Context, f *frame) {
	h := &c.holdTip
	if !h.on || len(c.disp.bars) == 0 {
		return
	}
	i := max(0, min(f.view.IndexAt(float64(h.pos.X)/f.ratio), len(c.disp.bars)-1))
	bar := &c.disp.bars[i]
	conv := scale.Conv{Fixed: true, Decimals: f.decimals}
	change := ""
	if p := c.disp.lastPriced(i - 1); p >= 0 && finite(bar.Close) {
		change = conv.FormatChange(c.disp.bars[p].Close, bar.Close)
	}
	values := [holdRows]string{conv.PriceLabel(bar.Open), conv.PriceLabel(bar.High), conv.PriceLabel(bar.Low), conv.PriceLabel(bar.Close), change, scale.FormatVolume(bar.Volume)}
	for k := range holdRows {
		h.rows[k] = [2]string{holdNames[k], values[k]}
	}
	h.valueColor = c.barColor(f, i)

	th := &c.Theme
	w, ht := f.px(holdWidth), f.px(2*holdPadY+holdRows*holdRow)
	left := int(h.pos.X) + f.px(holdGap)
	top := max(0, min(int(h.pos.Y)-ht/2, f.size.Y-ht))
	h.box = image.Rect(left, top, left+w, top+ht)
	ops := gtx.Ops
	defer clip.Rect{Max: f.size}.Push(ops).Pop()
	radius := f.px(holdRadius)
	shadow(ops, f, h.box, radius, th.NavShadow, th.Bg)
	paint.FillShape(ops, th.Tokens.FloatingBg, clip.UniformRRect(h.box, radius).Op(ops))
	name := th.Tokens.Text
	if th.Tokens.Name == theme.Dark.Name {
		name = theme.Hex("#dbdbdb") // 30.8
	}
	for k := range holdRows {
		row := image.Rect(left+f.px(holdPadX), top+f.px(holdPadY+float64(k)*holdRow), left+w-f.px(holdPadX), top+f.px(holdPadY+float64(k+1)*holdRow))
		call, size := c.text(gtx, h.rows[k][0], holdText, name, font.Normal)
		drawAt(ops, call, image.Pt(row.Min.X, row.Min.Y+(row.Dy()-size.Y)/2))
		call, size = c.text(gtx, h.rows[k][1], holdText, h.valueColor, font.SemiBold)
		drawAt(ops, call, image.Pt(row.Max.X-size.X, row.Min.Y+(row.Dy()-size.Y)/2))
	}
}

// shadow is a card's shadow, 0 2px 4px in black at alpha, over bg (P: a few rounded rectangles, not a blur). The
// navigation buttons and the values tooltip have it.
func shadow(ops *op.Ops, f *frame, r image.Rectangle, radius int, alpha float64, bg color.NRGBA) {
	n := f.px(2)
	for i := n; i >= 1; i-- {
		a := alpha * float64(n-i+1) / float64(n+1) / 2
		sr := r.Add(image.Pt(0, f.px(2))).Inset(-i)
		paint.FillShape(ops, theme.ForLinearBlend(theme.RGBA(0, 0, 0, a), bg), clip.UniformRRect(sr, radius+i).Op(ops))
	}
}
