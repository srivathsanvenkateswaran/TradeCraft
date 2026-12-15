package shell

import (
	"image"
	"image/color"

	"gioui.org/f32"
	"gioui.org/io/pointer"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/op/paint"

	"tradecraft/internal/desktop/icons"
	"tradecraft/internal/desktop/kept"
	"tradecraft/internal/desktop/kit"
	"tradecraft/internal/desktop/theme"
)

// The window's right-hand side, as tradingview.com has it (measurements file, section 6.3): a rail of
// buttons at the window's edge, and the panel a button opens between the rail and the chart. 1b's rail has
// one button, Watchlist; the others come with their panels in later stages. The panel's head and body are
// the watchlist's (Task 34).
//
// The panel's width is dragged with a strip on its left edge, which draws nothing. Dragged almost to the
// rail the panel hides, and the same strip, then at the rail's edge, drags it out again. A small tab on
// the panel's edge near its bottom hides it too.

// sideLimits are the panel's widths in dp, in a room that is the window's width: 200 at least, and never
// so wide that the chart has less than 296 beside the gap, the line and the rail. Before the user has
// dragged it, it is 300.
var sideLimits = kit.Limits{
	Min:      sidePanelMin,
	KeepRest: sideChartMin + rightGap + railLine + railWidth,
	Fallback: sidePanelWidth,
}

// hiderArrowColour is the arrow on the hiding tab while the pointer isn't on it: tradingview.com's is the
// same grey in both themes.
var hiderArrowColour = theme.Hex("#b8b8b8")

// hiderArrows is the kept path of the hider's arrow, by the window's scale.
var hiderArrows = kept.New[float32](8)

// side is the shell's right-hand side.
type side struct {
	// width is the panel's width as the preferences have it, in dp, or 0 for none yet. It may be more
	// than the window allows: what is shown is within sideLimits.
	width int
	// open is whether the preferences say that the panel is open, which they do when they say nothing.
	open bool
	// squeezed is set by a window too narrow for the rail or the panel. It keeps the panel closed, also
	// when the window is wide again, until the rail's button or the strip opens it. The preferences don't
	// have it: the next window starts open.
	squeezed bool

	resizer kit.Resizer
	// laid is the width in dp of the panel that the last frame put the strip on the edge of: 0 with the
	// panel hidden, when the strip is at the rail's edge.
	laid int

	watch kit.Area // the rail's button
	hider kit.Area // the tab that hides the panel
}

// initSide reads the panel's width and whether it is open from the preferences.
func (s *Shell) initSide() {
	sd := &s.side
	sd.resizer.Limits = sideLimits
	s.prefs.view(func(p *Prefs) {
		sd.width = p.SideW
		sd.open = p.SideOpen == nil || *p.SideOpen
	})
}

// updateSide reads the clicks on the rail's button and the hiding tab and the drag of the strip, in a
// window available dp wide, and returns what the frame shows: the panel's width in dp, 0 for no panel, and
// whether there is a rail.
func (s *Shell) updateSide(gtx layout.Context, available int) (width int, rail bool) {
	sd := &s.side
	if s.host.Modal() {
		gtx = gtx.Disabled()
	}
	rail = available >= railMinWindow
	// The panel's room is the window's less the drawing column's (drawbar.go): tradingview.com's panel
	// leaves 296 beside the column (6.3).
	room := available - columnWidth()
	// Whether the panel has room at its least width.
	fits := rail && room-sideLimits.KeepRest >= sideLimits.Min
	if !fits && sd.open {
		sd.squeezed = true
	}
	if sd.watch.Clicked(gtx) {
		// In a window without room the click opens nothing, and the panel stays closed after it.
		s.setSideOpen(fits && sd.laid == 0)
	}
	if sd.hider.Clicked(gtx) {
		s.setSideOpen(false)
	}
	rz := &sd.resizer
	_, _, released := rz.Update(gtx, sd.laid, room)
	// A press that moves nothing isn't a drag: it leaves the width alone.
	if released && rz.Moved() && fits {
		if rz.Wanted() <= sideHideAt {
			// Let go while hidden: closed, as wide as it was before.
			s.setSideOpen(false)
		} else {
			// What was asked for past the greatest width is kept, as on tradingview.com: the panel has
			// it when the window has the room. It is never more than a panel that reaches the window's
			// left edge, which is as far as tradingview.com's pointer can ask for.
			most := available - railWidth - railLine - rightGap
			s.setSideWidth(max(sideLimits.Min, min(rz.Wanted(), most)))
			if !sd.open || sd.squeezed {
				s.setSideOpen(true)
			}
		}
	}
	switch {
	case !fits:
	case rz.Dragging() && rz.Moved():
		if rz.Wanted() > sideHideAt {
			width = kit.ClampSize(rz.Wanted(), room, sideLimits)
		}
	case sd.open && !sd.squeezed:
		width = sd.width
		if width == 0 {
			width = sideLimits.Fallback
		}
		width = kit.ClampSize(width, room, sideLimits)
	}
	sd.laid = width
	return width, rail
}

// setSideOpen opens or closes the panel and remembers it.
func (s *Shell) setSideOpen(open bool) {
	sd := &s.side
	sd.open = open
	if open {
		sd.squeezed = false
	}
	s.prefs.change(func(p *Prefs) bool {
		if p.SideOpen != nil && *p.SideOpen == open {
			return false
		}
		p.SideOpen = &open
		return true
	})
}

// setSideWidth remembers the panel's width.
func (s *Shell) setSideWidth(width int) {
	s.side.width = width
	s.prefs.change(func(p *Prefs) bool {
		if p.SideW == width {
			return false
		}
		p.SideW = width
		return true
	})
}

// layoutSide draws the right-hand side as s.regions has it: the gap and the line in the page colour, the
// panel, the rail, and over them the strip and the hiding tab.
func (s *Shell) layoutSide(gtx layout.Context) {
	r := s.regions
	if r.rail.Empty() {
		return
	}
	th := s.th
	shown := !r.side.Empty()
	paint.FillShape(gtx.Ops, th.Page, clip.Rect(r.sideGap).Op())
	radius := gtx.Dp(chartRadius)
	if shown {
		paint.FillShape(gtx.Ops, th.Page, clip.Rect(r.sideLine).Op())
		s.layoutSidePanel(gtx, r.side)
		roundTopCorners(gtx.Ops, r.side, radius, th.Page, true, false)
	}
	s.layoutRail(gtx, r.rail, shown)
	if !shown {
		// Without the panel the gap is beside the rail, whose corner is round then.
		roundTopCorners(gtx.Ops, r.rail, radius, th.Page, true, false)
	}

	// The strip is on the panel's left edge. While the panel is hidden it is where the edge of a panel
	// without a width would be, so that a drag out of it is measured as any other.
	edge := r.rail.Min.X - gtx.Dp(railLine)
	if shown {
		edge = r.side.Min.X
	}
	sgtx := gtx
	sgtx.Constraints = layout.Exact(image.Pt(gtx.Dp(sideStrip), r.rail.Dy()))
	at := op.Offset(image.Pt(edge-gtx.Dp(sideStripOut), r.rail.Min.Y)).Push(gtx.Ops)
	s.side.resizer.Add(sgtx)
	at.Pop()
	if shown {
		s.layoutHider(gtx, r.side)
	}
}

// layoutDragCursor keeps the strip's cursor over the whole window while the strip is dragged, over
// everything else: the pointer leaves the strip when the panel is at a limit, and would show the cursor
// of what is under it then. tradingview.com's strip captures the pointer, so its cursor stays too.
func (s *Shell) layoutDragCursor(gtx layout.Context) {
	if !s.side.resizer.Dragging() {
		return
	}
	area := clip.Rect(image.Rectangle{Max: gtx.Constraints.Max}).Push(gtx.Ops)
	pointer.CursorEastWestResize.Add(gtx.Ops)
	area.Pop()
}

// layoutSidePanel draws the panel at r, in px of the window.
func (s *Shell) layoutSidePanel(gtx layout.Context, r image.Rectangle) {
	paint.FillShape(gtx.Ops, s.th.Bg, clip.Rect(r).Op())
	s.layoutWatchlist(gtx, r)
}

// layoutRail draws the rail at r, with its button, which is on while the panel shows.
func (s *Shell) layoutRail(gtx layout.Context, r image.Rectangle, shown bool) {
	th := s.th
	defer clip.Rect(r).Push(gtx.Ops).Pop()
	paint.Fill(gtx.Ops, th.Bg)
	b := &s.side.watch
	// The tip goes to the button's left, since it has no room at its right.
	b.Tip = kit.Tip{Name: "Watchlist", Side: kit.RightOf}
	b.On = shown
	size := gtx.Dp(railButton)
	defer op.Offset(image.Pt(r.Min.X+(r.Dx()-size)/2, r.Min.Y+gtx.Dp(railPad))).Push(gtx.Ops).Pop()
	box := image.Rectangle{Max: image.Pt(size, size)}
	if fill := railFillColour(th, shown, b.Hovered()); fill.A != 0 {
		kit.Fill(gtx, box.Inset((size-gtx.Dp(railFill))/2), gtx.Dp(railFillRadius), fill)
	}
	// The focus ring is around the fill, as tradingview.com's outline is.
	b.RingInset = (railButton - railFill) / 2
	icon := gtx.Dp(railIcon)
	at := op.Offset(image.Pt((size-icon)/2, (size-icon)/2)).Push(gtx.Ops)
	icons.Watchlist.Draw(gtx, railIcon, th.Text)
	at.Pop()
	b.Layout(gtx, th, box.Max, railFillRadius)
}

// railFillColour is the fill of a rail button whose panel is open or not, with the pointer over it or not:
// none at rest, and no alpha means none.
func railFillColour(th *kit.Theme, open, hot bool) color.NRGBA {
	switch {
	case open && hot:
		return th.StarHover // tradingview.com's #464646 / #dbdbdb, the step that a star under the pointer has
	case open:
		return th.Border
	case hot:
		return th.Hover
	}
	return color.NRGBA{}
}

// layoutHider draws the tab that hides the panel at panel, in px of the window: on the panel's left edge
// near its bottom, in the pane's colour with a line of the page's, and inverted under the pointer.
func (s *Shell) layoutHider(gtx layout.Context, panel image.Rectangle) {
	th := s.th
	size := image.Pt(gtx.Dp(hiderWidth), gtx.Dp(hiderHeight))
	top := panel.Max.Y - gtx.Dp(hiderBottom) - size.Y
	if top < panel.Min.Y {
		return
	}
	b := &s.side.hider
	b.Tip = kit.Tip{Name: "Hide Tab", Side: kit.Above}
	defer op.Offset(image.Pt(panel.Min.X-gtx.Dp(hiderOut), top)).Push(gtx.Ops).Pop()
	fill, line, arrow := th.Bg, th.Page, hiderArrowColour
	if b.Hovered() {
		fill, line, arrow = th.ToggleOnBg, th.PrimaryHover, th.ToggleOnText
	}
	box := image.Rectangle{Max: size}
	radius := gtx.Dp(hiderRadius)
	kit.Fill(gtx, box, radius, fill)
	kit.Border(gtx, box, radius, line)
	// The arrow points at the rail: a line of 1 dp from (3.5, 10) over (5.5, 13.5) to (3.5, 17), as one
	// outline.
	scale := gtx.Metric.PxPerDp
	path := hiderArrows.Path(scale, func(o *op.Ops) clip.PathSpec {
		var p clip.Path
		p.Begin(o)
		for i, at := range [...]f32.Point{{X: 3, Y: 10}, {X: 4, Y: 10}, {X: 6, Y: 13.5}, {X: 4, Y: 17}, {X: 3, Y: 17}, {X: 5, Y: 13.5}} {
			if at = at.Mul(scale); i == 0 {
				p.MoveTo(at)
			} else {
				p.LineTo(at)
			}
		}
		p.Close()
		return p.End()
	})
	paint.FillShape(gtx.Ops, arrow, clip.Outline{Path: path}.Op())
	b.Layout(gtx, th, size, hiderRadius)
}
