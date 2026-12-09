package kit

import (
	"image"
	"image/color"

	"gioui.org/f32"
	"gioui.org/io/event"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
	"gioui.org/unit"

	"tradecraft/internal/desktop/icons"
)

// ToolButton is a button of the drawing column: an icon in a 52 × 38 dp box, and for a group or a toggle
// with a menu, a strip at its right edge that opens it.
//
// The button and the strip are two handlers and two stops for Tab: a click on the strip isn't a click on the
// button, and Space and Enter press the one with the focus. A popup hangs from the whole box (Popup.From
// takes the ToolButton), so a press on either part doesn't close the menu that it opened.
type ToolButton struct {
	Icon     *icons.Icon
	Tip      Tip  // of the button; it shows to the right of the column
	ArrowTip Tip  // of the strip; a zero one means no strip
	Active   bool // the armed tool, or the cursor while none is armed
	On       bool // a toggle that is on
	Open     bool // its menu is open

	main, arrow Button
}

// The column's button, measured on tradingview.com (tradingview-ui-measurements.md, 24.1 and 24.2).
const (
	toolWidth  unit.Dp = 52 // the column's width
	toolHeight unit.Dp = 38 // no gap to the next button
	toolIcon   unit.Dp = 28
	toolIconX  unit.Dp = 12 // the icon's left edge, and its top below the button's
	toolIconY  unit.Dp = 5
	// The square that is filled behind the icon: 34 at 9, 2.
	toolSquare       unit.Dp = 34
	toolSquareX      unit.Dp = 9
	toolSquareY      unit.Dp = 2
	toolSquareRadius unit.Dp = 6
	// The strip: 11 × 34 at x 41 and 2 below the top, its left corners rounded 4.
	toolStripX      unit.Dp = 41
	toolStripWidth  unit.Dp = 11
	toolStripRadius unit.Dp = 4
	// The chevron in it: 4 × 6 at x 44 (24.1 says 4 × 7 at 44.5; the comparison with tradingview.com drew
	// it at x 44 to 47 and 6 rows high), 1 dp further right while the pointer is on the strip.
	toolChevronX float32 = 44
	toolChevronW float32 = 4
	toolChevronH float32 = 6
)

// anchor is the whole box, strip and all.
func (b *ToolButton) anchor() (event.Tag, image.Point) { return b.main.anchor() }

// Clicked is whether the button's part was clicked: once for each click.
func (b *ToolButton) Clicked(gtx layout.Context) bool { return b.main.Clicked(gtx) }

// ArrowClicked is whether the strip was clicked: once for each click.
func (b *ToolButton) ArrowClicked(gtx layout.Context) bool {
	if b.ArrowTip.IsZero() {
		return false
	}
	return b.arrow.Clicked(gtx)
}

// Hovered is whether the pointer is on the button, the strip included.
func (b *ToolButton) Hovered() bool { return b.main.Hovered() || b.arrow.Hovered() }

// Focused is whether the button's part has the keyboard's focus, and ArrowFocused whether the strip has.
func (b *ToolButton) Focused() bool      { return b.main.Focused() }
func (b *ToolButton) ArrowFocused() bool { return b.hasStrip() && b.arrow.Focused() }

// hasStrip is whether the button has the strip.
func (b *ToolButton) hasStrip() bool { return !b.ArrowTip.IsZero() }

// stripShown is whether the strip's chevron is drawn: while the pointer is on the button, while its menu is
// open and while the strip has the keyboard's focus. It is invisible otherwise.
func (b *ToolButton) stripShown() bool {
	return b.hasStrip() && (b.Hovered() || b.Open || b.arrow.Focused())
}

// square is the fill behind the icon, and the icon's colour. The pointer on the strip fills the strip alone:
// the square stays as it is (the comparison with tradingview.com).
func (b *ToolButton) square(th *Theme) (fill, icon color.NRGBA) {
	hot := b.main.Hovered() && !b.Open
	held := b.main.pressed && b.main.hovered
	icon = th.Text
	switch {
	case b.On:
		fill, icon = th.ToggleOnBg, th.ToggleOnText
		if hot {
			fill = th.PrimaryHover
		}
	case b.Open:
		fill = th.Border
	case b.Active && (hot || held):
		fill = th.StarHover
	case b.Active:
		fill = th.Border
	case hot || held:
		fill = th.Hover
	}
	return fill, icon
}

// Layout draws the button at the origin, 52 × 38 dp.
func (b *ToolButton) Layout(gtx layout.Context, th *Theme) layout.Dimensions {
	tip, arrowTip := b.Tip, b.ArrowTip
	tip.Side, arrowTip.Side = RightOf, RightOf
	b.main.Tip, b.main.Open, b.main.On = tip, b.Open, b.On
	b.arrow.Tip, b.arrow.Open = arrowTip, b.Open
	b.main.read(gtx, th)
	if b.hasStrip() {
		b.arrow.read(gtx, th)
	} else {
		b.arrow = Button{}
	}

	size := image.Pt(gtx.Dp(toolWidth), gtx.Dp(toolHeight))
	sq := image.Rectangle{Min: image.Pt(gtx.Dp(toolSquareX), gtx.Dp(toolSquareY))}
	sq.Max = sq.Min.Add(image.Pt(gtx.Dp(toolSquare), gtx.Dp(toolSquare)))
	strip := image.Rect(gtx.Dp(toolStripX), sq.Min.Y, size.X, sq.Max.Y)

	area := b.main.reach(gtx, size)
	fill, icon := b.square(th)
	radius := gtx.Dp(toolSquareRadius)
	if fill.A != 0 {
		Fill(gtx, sq, radius, fill)
	}
	if b.Icon != nil {
		at := op.Offset(image.Pt(gtx.Dp(toolIconX), gtx.Dp(toolIconY))).Push(gtx.Ops)
		b.Icon.Draw(gtx, toolIcon, icon)
		at.Pop()
	}
	if b.main.focused {
		width := gtx.Dp(focusRing)
		ring(gtx.Ops, sq, radius, sq.Inset(width), radius-width, th.Accent)
	}
	area.Pop()

	if !b.hasStrip() {
		return layout.Dimensions{Size: size}
	}
	// The strip is above the button's area and beside it, not in it: its press isn't the button's.
	defer op.Offset(strip.Min).Push(gtx.Ops).Pop()
	area = b.arrow.reach(gtx, strip.Size())
	box := image.Rectangle{Max: strip.Size()}
	if b.arrow.Hovered() || b.Open {
		// Only the left corners are round: the right ones are cut off.
		rad := gtx.Dp(toolStripRadius)
		Fill(gtx, image.Rectangle{Max: box.Max.Add(image.Pt(rad, 0))}, rad, th.Hover)
	}
	if b.stripShown() {
		x := toolChevronX - float32(toolStripX)
		if b.arrow.Hovered() {
			x++
		}
		chevron(gtx, x, float32(toolSquare), th.ToolChevron)
	}
	if b.arrow.focused {
		width, rad := gtx.Dp(focusRing), gtx.Dp(toolStripRadius)
		ring(gtx.Ops, box, rad, box.Inset(width), rad-width, th.Accent)
	}
	area.Pop()
	return layout.Dimensions{Size: size}
}

// chevron strokes a chevron that points right, 4 × 6 dp with its left edge x dp into a box h dp high, in
// the middle of its height, with a line of 1 dp.
func chevron(gtx layout.Context, x, h float32, col color.NRGBA) {
	s := gtx.Metric.PxPerDp
	left, top := x*s, (h-toolChevronH)/2*s
	var p clip.Path
	p.Begin(gtx.Ops)
	p.MoveTo(f32.Pt(left, top))
	p.LineTo(f32.Pt(left+toolChevronW*s, top+toolChevronH/2*s))
	p.LineTo(f32.Pt(left, top+toolChevronH*s))
	paint.FillShape(gtx.Ops, col, clip.Stroke{Path: p.End(), Width: max(1, s)}.Op())
}
