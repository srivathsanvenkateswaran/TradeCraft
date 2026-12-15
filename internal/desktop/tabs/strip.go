// Package tabs is the desktop's tab strip: TradingView Desktop's row of tabs in the window's title bar, with
// a close button on a tab, a + after the last one, the room of a Mac's traffic lights at the left and, on
// Windows, the window's own minimise, maximise and close buttons at the right. It is desktop only: the shell
// never imports it.
//
// The sizes are TradingView Desktop's, read from its bundle (measurements file, section 22.2) and, with the
// dark theme's colours, measured live (35.5). The light theme's colours weren't measured and stay the
// theme's own (P).
package tabs

import (
	"image"
	"image/color"

	"gioui.org/f32"
	"gioui.org/io/event"
	"gioui.org/io/pointer"
	"gioui.org/io/system"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
	"gioui.org/unit"

	"tradecraft/internal/desktop/icons"
	"tradecraft/internal/desktop/kept"
	"tradecraft/internal/desktop/kit"
	"tradecraft/internal/desktop/nativewin"
	"tradecraft/internal/desktop/theme"
)

// Sizes in dp. Those without (P) are TradingView Desktop's style sheet's (section 22.2).
const (
	Height        = unit.Dp(nativewin.StripHeight) // --window-header-height
	tabMost       = unit.Dp(250)                   // --tab-default-width
	tabLeast      = unit.Dp(25)                    // .tab's min-width
	tabPadLeft    = unit.Dp(12)                    // .tab's padding
	tabPadRight   = unit.Dp(8)
	tabRadius     = unit.Dp(4)
	dividerHeight = unit.Dp(16)
	linkHeight    = unit.Dp(3) // .tab-link-indicator
	linkGap       = unit.Dp(4)
	plusWidth     = unit.Dp(34)                     // --create-new-tab-button-width
	dragLeast     = unit.Dp(50)                     // .draggable-area's min-width
	captionWidth  = unit.Dp(nativewin.CaptionWidth) // .action-button
	closeBox      = unit.Dp(18)                     // (P) the close button's box: no tab showed one
	closeIcon     = unit.Dp(10)                     // (P)
	plusBox       = unit.Dp(22)                     // the + button's hover fill, in its 34 × 34 (35.5)
	plusIcon      = unit.Dp(18)
	captionIcon   = unit.Dp(12) // (P)
	closeFrom     = unit.Dp(48) // (P) a narrower tab that isn't active has no close button
	dragSlop      = unit.Dp(4)  // (P) a press becomes a drag after this
	outSlop       = unit.Dp(20) // (P) a tab let go this far above or below the strip leaves it
	unsavedDot    = unit.Dp(6)  // (P)
)

// captionCloseHover is the fill of the window's close button under the pointer (P: the Windows convention).
var captionCloseHover = color.NRGBA{R: 0xe8, G: 0x11, B: 0x23, A: 0xff}

// Tab is one tab as the strip draws it.
//
// With a Symbol the title is drawn as TradingView Desktop's: the symbol in semi-bold, a glyph for the day's
// direction, the price, the change, and "/ Name" muted (35.5). Without, it is Title in one piece.
type Tab struct {
	Title   string
	Unsaved bool        // its layout has changes that aren't saved: a dot after the title (P)
	Color   color.NRGBA // its colour tag; zero for none

	Symbol, Price, Change, Name string
	Dir                         int // the change's direction: -1 down, 1 up, 0 none
}

// look is the strip's colours. The dark theme's are TradingView Desktop's, measured (35.5); the light theme's
// are the theme's own (P).
type look struct {
	strip, active   color.NRGBA // the strip's fill, and the shown tab's
	plusHover       color.NRGBA // the + button's fill under the pointer
	plusIcon        color.NRGBA
	plusIconHover   color.NRGBA
	captionHover    color.NRGBA // a window button's fill under the pointer
	title, nameText color.NRGBA // the symbol and price, and the layout's name
}

func lookOf(th *kit.Theme) look {
	if th.Name == theme.Light.Name {
		return look{strip: th.Page, active: th.Bg, plusHover: th.Hover, plusIcon: th.Text, plusIconHover: th.Text,
			captionHover: th.Hover, title: th.Text, nameText: th.Muted}
	}
	return look{
		strip: theme.Hex("#1f1f1f"), active: theme.Hex("#0f0f0f"),
		plusHover: theme.Hex("#4a4a4a"), plusIcon: theme.Hex("#8c8c8c"), plusIconHover: theme.Hex("#dbdbdb"),
		captionHover: theme.Hex("#3d3d3d"), title: theme.Hex("#dbdbdb"), nameText: theme.Hex("#b8b8b8"),
	}
}

// StripKind is what a StripEvent says.
type StripKind uint8

const (
	Select      StripKind = iota // a press on tab Index
	Close                        // tab Index's close button, or a middle click on it (P)
	New                          // the + button
	Move                         // tab Index was dragged to place To
	DragOut                      // tab Index was let go outside the strip, at At
	Menu                         // a right click on tab Index, at At
	WindowMove                   // a drag began on the empty strip, at At
	Minimize                     // the window's own buttons, where the strip draws them (Windows)
	Maximize                     //
	CloseWindow                  //
)

// StripEvent is something the user did on the strip.
type StripEvent struct {
	Kind  StripKind
	Index int
	To    int         // Move
	At    image.Point // DragOut, Menu and WindowMove: px from the strip's top left
}

// Strip is the tab strip's state between frames. The zero value is ready.
type Strip struct {
	// Maximized is whether the window is maximised: its middle button then restores it (Windows).
	Maximized bool

	geo     geometry
	pointer f32.Point
	inside  bool
	press   pressed
	drag    dragged
}

// pressed is what the primary button went down on.
type pressed struct {
	on    bool
	part  part
	index int
	at    f32.Point
}

// dragged is a tab that follows the pointer.
type dragged struct {
	on    bool
	index int
	grab  float32 // the pointer's x in the tab when the drag began
}

// part is a piece of the strip.
type part uint8

const (
	partNone part = iota
	partTab
	partClose
	partPlus
	partEmpty
	partMinimize
	partMaximize
	partCloseWindow
)

// geometry is where the strip's pieces are, in px.
type geometry struct {
	size     image.Point
	tabs     []image.Rectangle
	closes   []image.Rectangle // empty for a tab without a close button
	plus     image.Rectangle
	captions [3]image.Rectangle // minimise, maximise, close; empty without them
	left     int                // where the tabs start
	tabW     int
}

// layoutOf places n tabs in a strip width px wide.
func layoutOf(gtx layout.Context, width, n, active int, in nativewin.Insets) geometry {
	g := geometry{size: image.Pt(width, gtx.Dp(Height))}
	left := gtx.Dp(unit.Dp(in.Left))
	right := width - gtx.Dp(unit.Dp(in.Right))
	if in.Captions {
		cw := gtx.Dp(captionWidth)
		for i := range g.captions {
			g.captions[i] = image.Rect(width-(3-i)*cw, 0, width-(2-i)*cw, g.size.Y)
		}
		right = min(right, width-3*cw)
	}
	g.left = left
	room := right - left - gtx.Dp(plusWidth) - gtx.Dp(dragLeast)
	if n > 0 {
		g.tabW = max(gtx.Dp(tabLeast), min(gtx.Dp(tabMost), room/n))
	}
	x := left
	for i := 0; i < n; i++ {
		r := image.Rect(x, 0, x+g.tabW, g.size.Y)
		g.tabs = append(g.tabs, r)
		var c image.Rectangle
		if i == active || g.tabW >= gtx.Dp(closeFrom) {
			box := gtx.Dp(closeBox)
			cx := r.Max.X - gtx.Dp(tabPadRight) - box
			if i == active && g.tabW < gtx.Dp(closeFrom) {
				cx = r.Min.X + (g.tabW-box)/2 // the narrowest active tab is its close button alone
			}
			cy := (g.size.Y - box) / 2
			c = image.Rect(cx, cy, cx+box, cy+box)
		}
		g.closes = append(g.closes, c)
		x += g.tabW
	}
	g.plus = image.Rect(x, 0, x+gtx.Dp(plusWidth), g.size.Y)
	return g
}

// at is the piece of the strip at p.
func (g *geometry) at(p f32.Point) (part, int) {
	pt := image.Pt(int(p.X), int(p.Y))
	if !pt.In(image.Rectangle{Max: g.size}) {
		return partNone, 0
	}
	for i, r := range g.tabs {
		if pt.In(r) {
			if pt.In(g.closes[i]) {
				return partClose, i
			}
			return partTab, i
		}
	}
	if pt.In(g.plus) {
		return partPlus, 0
	}
	for i, r := range g.captions {
		if pt.In(r) {
			return partMinimize + part(i), 0
		}
	}
	return partEmpty, 0
}

// TabRect, CloseRect and PlusRect are where the pieces were in the last Layout, in px from the strip's top
// left. CloseRect is empty for a tab without a close button.
func (s *Strip) TabRect(i int) image.Rectangle {
	if i < 0 || i >= len(s.geo.tabs) {
		return image.Rectangle{}
	}
	return s.geo.tabs[i]
}

func (s *Strip) CloseRect(i int) image.Rectangle {
	if i < 0 || i >= len(s.geo.closes) {
		return image.Rectangle{}
	}
	return s.geo.closes[i]
}

func (s *Strip) PlusRect() image.Rectangle { return s.geo.plus }

// CaptionRect is where the window's own button i (0 minimise, 1 maximise, 2 close) was, empty without them.
func (s *Strip) CaptionRect(i int) image.Rectangle {
	if i < 0 || i > 2 {
		return image.Rectangle{}
	}
	return s.geo.captions[i]
}

// Dragging is whether a tab follows the pointer.
func (s *Strip) Dragging() bool { return s.drag.on }

// Layout draws the strip across gtx's width, Height high, and returns what the user did since the last
// frame. active is the shown tab. The caller acts on the events before the next frame: after a Move it
// passes the tabs in their new order.
func (s *Strip) Layout(gtx layout.Context, th *kit.Theme, tabs []Tab, active int, in nativewin.Insets) []StripEvent {
	width := gtx.Constraints.Max.X
	s.geo = layoutOf(gtx, width, len(tabs), active, in)
	events, tabs, active := s.update(gtx, tabs, active)
	s.geo = layoutOf(gtx, width, len(tabs), active, in)
	s.draw(gtx, th, tabs, active, in)
	return events
}

// update reads the pointer. It returns the tabs as they are after the moves of this frame, for drawing.
func (s *Strip) update(gtx layout.Context, tabs []Tab, active int) ([]StripEvent, []Tab, int) {
	var out []StripEvent
	if s.drag.on && s.drag.index >= len(tabs) {
		s.drag = dragged{}
	}
	for {
		ev, ok := gtx.Event(pointer.Filter{Target: s, Kinds: pointer.Press | pointer.Release | pointer.Drag | pointer.Move | pointer.Enter | pointer.Leave | pointer.Cancel})
		if !ok {
			break
		}
		e, ok := ev.(pointer.Event)
		if !ok {
			continue
		}
		switch e.Kind {
		case pointer.Enter, pointer.Move:
			s.pointer, s.inside = e.Position, true
		case pointer.Leave:
			s.inside = false
		case pointer.Cancel:
			s.inside, s.press, s.drag = false, pressed{}, dragged{}
		case pointer.Press:
			s.pointer, s.inside = e.Position, true
			p, i := s.geo.at(e.Position)
			at := image.Pt(int(e.Position.X), int(e.Position.Y))
			switch {
			case e.Buttons.Contain(pointer.ButtonSecondary):
				if p == partTab || p == partClose {
					out = append(out, StripEvent{Kind: Menu, Index: i, At: at})
				}
			case e.Buttons.Contain(pointer.ButtonTertiary):
				if p == partTab || p == partClose {
					out = append(out, StripEvent{Kind: Close, Index: i})
				}
			case e.Buttons.Contain(pointer.ButtonPrimary):
				s.press = pressed{on: true, part: p, index: i, at: e.Position}
				if p == partTab {
					if i != active {
						out = append(out, StripEvent{Kind: Select, Index: i})
						active = i
					}
				}
			}
		case pointer.Drag:
			s.pointer = e.Position
			if !s.press.on {
				break
			}
			moved := abs(e.Position.X-s.press.at.X) > float32(gtx.Dp(dragSlop)) || abs(e.Position.Y-s.press.at.Y) > float32(gtx.Dp(dragSlop))
			switch s.press.part {
			case partEmpty:
				if moved {
					out = append(out, StripEvent{Kind: WindowMove, At: image.Pt(int(s.press.at.X), int(s.press.at.Y))})
					s.press = pressed{}
				}
			case partTab:
				if !s.drag.on && moved {
					s.drag = dragged{on: true, index: s.press.index, grab: s.press.at.X - float32(s.geo.tabs[s.press.index].Min.X)}
				}
				if s.drag.on && s.geo.tabW > 0 {
					centre := e.Position.X - s.drag.grab + float32(s.geo.tabW)/2
					to := min(max(int(centre-float32(s.geo.left))/s.geo.tabW, 0), len(tabs)-1)
					if centre < float32(s.geo.left) {
						to = 0
					}
					if from := s.drag.index; to != from {
						out = append(out, StripEvent{Kind: Move, Index: from, To: to})
						tabs = moved1(tabs, from, to)
						active = movedIndex(active, from, to)
						s.drag.index = to
					}
				}
			}
		case pointer.Release:
			s.pointer = e.Position
			pr, dr := s.press, s.drag
			s.press, s.drag = pressed{}, dragged{}
			if !pr.on {
				break
			}
			if dr.on {
				out2 := float32(gtx.Dp(outSlop))
				if e.Position.Y < -out2 || e.Position.Y > float32(s.geo.size.Y)+out2 {
					out = append(out, StripEvent{Kind: DragOut, Index: dr.index, At: image.Pt(int(e.Position.X), int(e.Position.Y))})
				}
				break
			}
			p, i := s.geo.at(e.Position)
			if p != pr.part || (p == partClose && i != pr.index) {
				break
			}
			switch p {
			case partClose:
				out = append(out, StripEvent{Kind: Close, Index: i})
			case partPlus:
				out = append(out, StripEvent{Kind: New})
			case partMinimize:
				out = append(out, StripEvent{Kind: Minimize})
			case partMaximize:
				out = append(out, StripEvent{Kind: Maximize})
			case partCloseWindow:
				out = append(out, StripEvent{Kind: CloseWindow})
			}
		}
	}
	return out, tabs, active
}

// moved1 is tabs with the one at from moved to place to, in a new slice.
func moved1(tabs []Tab, from, to int) []Tab {
	out := make([]Tab, 0, len(tabs))
	out = append(out, tabs[:from]...)
	out = append(out, tabs[from+1:]...)
	out = append(out[:to], append([]Tab{tabs[from]}, out[to:]...)...)
	return out
}

// movedIndex is where index i is after the item at from moved to place to.
func movedIndex(i, from, to int) int {
	switch {
	case i == from:
		return to
	case from < i && i <= to:
		return i - 1
	case to <= i && i < from:
		return i + 1
	}
	return i
}

// MovedIndex is where index i is after the tab at from moved to place to: what a caller does to its shown
// tab's index after a Move.
func MovedIndex(i, from, to int) int { return movedIndex(i, from, to) }

func abs(v float32) float32 { return max(v, -v) }

// draw paints the strip.
func (s *Strip) draw(gtx layout.Context, th *kit.Theme, tabs []Tab, active int, in nativewin.Insets) {
	g := &s.geo
	whole := image.Rectangle{Max: g.size}
	defer clip.Rect(whole).Push(gtx.Ops).Pop()
	lk := lookOf(th)
	paint.FillShape(gtx.Ops, lk.strip, clip.Rect(whole).Op())

	// The empty strip moves the window, where the system's title bar doesn't.
	if !in.SystemBar {
		area := clip.Rect(whole).Push(gtx.Ops)
		system.ActionInputOp(system.ActionMove).Add(gtx.Ops)
		area.Pop()
	}
	// The pieces the strip reads itself lie over that, each with the strip as its tag.
	take := func(r image.Rectangle) {
		if r.Empty() {
			return
		}
		a := clip.Rect(r).Push(gtx.Ops)
		event.Op(gtx.Ops, s)
		a.Pop()
	}
	if in.SystemBar {
		take(whole)
	} else {
		for _, r := range g.tabs {
			take(r)
		}
		take(g.plus)
		for _, r := range g.captions {
			take(r)
		}
		if s.drag.on {
			take(whole) // the tab that is dragged keeps the pointer wherever it goes
		}
	}

	hot, hotIndex := partNone, 0
	if s.inside && !s.drag.on {
		hot, hotIndex = g.at(s.pointer)
	}
	for i := range tabs {
		if !(s.drag.on && i == s.drag.index) {
			s.drawTab(gtx, th, lk, tabs, i, active, g.tabs[i], hot, hotIndex)
		}
	}
	if s.drag.on && s.drag.index < len(tabs) {
		i := s.drag.index
		x := int(s.pointer.X - s.drag.grab)
		x = min(max(x, g.left), max(g.left, g.plus.Min.X-g.tabW))
		off := op.Offset(image.Pt(x-g.tabs[i].Min.X, 0)).Push(gtx.Ops)
		s.drawTab(gtx, th, lk, tabs, i, active, g.tabs[i], partNone, 0)
		off.Pop()
	}

	// The + button.
	plusCol := lk.plusIcon
	if hot == partPlus {
		box := gtx.Dp(plusBox)
		r := centred(g.plus, box, box)
		paint.FillShape(gtx.Ops, lk.plusHover, kept.RRect(clip.UniformRRect(r, gtx.Dp(tabRadius))))
		plusCol = lk.plusIconHover
	}
	drawIcon(gtx, icons.Plus, plusIcon, g.plus, plusCol)

	// The window's own buttons.
	if in.Captions {
		for i, r := range g.captions {
			col := lk.plusIcon
			if hot == partMinimize+part(i) {
				col = lk.plusIconHover
				fill := lk.captionHover
				if i == 2 {
					fill, col = captionCloseHover, color.NRGBA{R: 0xff, G: 0xff, B: 0xff, A: 0xff}
				}
				paint.FillShape(gtx.Ops, fill, clip.Rect(r).Op())
			}
			ic := icons.WinMinimize
			switch {
			case i == 1 && s.Maximized:
				ic = icons.WinRestore
			case i == 1:
				ic = icons.WinMaximize
			case i == 2:
				ic = icons.Close
			}
			drawIcon(gtx, ic, captionIcon, r, col)
		}
	}
}

// drawTab paints tab i at r.
func (s *Strip) drawTab(gtx layout.Context, th *kit.Theme, lk look, tabs []Tab, i, active int, r image.Rectangle, hot part, hotIndex int) {
	t := tabs[i]
	isActive := i == active
	hovered := (hot == partTab || hot == partClose) && hotIndex == i
	rad := gtx.Dp(tabRadius)
	shape := kept.RRect(clip.RRect{Rect: r, NW: rad, NE: rad})
	switch {
	case isActive:
		paint.FillShape(gtx.Ops, lk.active, shape)
		s.drawFeet(gtx, lk, r)
	case hovered:
		paint.FillShape(gtx.Ops, th.Hover, shape) // (P)
	}
	// A divider at the right of a tab that is neither active nor hovered, nor left of one that is.
	nextHot := (hot == partTab || hot == partClose) && hotIndex == i+1
	if !isActive && !hovered && i+1 != active && !nextHot && i+1 < len(tabs) {
		h := gtx.Dp(dividerHeight)
		line := image.Rect(r.Max.X-max(1, gtx.Dp(1)), (r.Dy()-h)/2, r.Max.X, (r.Dy()+h)/2)
		paint.FillShape(gtx.Ops, th.Border, clip.Rect(line).Op())
	}
	closeR := s.geo.closes[i]
	showClose := !closeR.Empty() && (isActive || hovered)
	narrow := r.Dx() < gtx.Dp(closeFrom)
	left := r.Min.X + gtx.Dp(tabPadLeft)
	right := r.Max.X - gtx.Dp(tabPadRight)
	if !closeR.Empty() && !narrow {
		right = closeR.Min.X - gtx.Dp(linkGap)
	}
	if !(narrow && isActive) && right > left {
		col := th.Muted // (P): the inactive tabs' text wasn't measured
		if isActive {
			col = lk.title
		}
		room := right - left
		if t.Unsaved {
			room -= gtx.Dp(unsavedDot) + gtx.Dp(linkGap)
		}
		if room > 0 {
			width := drawTitle(gtx, th, lk, t, isActive, col, image.Pt(left, 0), image.Pt(room, r.Dy()))
			if t.Unsaved {
				dot := gtx.Dp(unsavedDot)
				x := left + min(width, room) + gtx.Dp(linkGap)
				c := image.Rect(x, (r.Dy()-dot)/2, x+dot, (r.Dy()+dot)/2)
				paint.FillShape(gtx.Ops, col, clip.Ellipse(c).Op(gtx.Ops))
			}
		}
		// The colour tag, in the tab's bottom row.
		if t.Color.A != 0 {
			h := gtx.Dp(linkHeight)
			bar := image.Rect(left, r.Max.Y-h, right, r.Max.Y)
			paint.FillShape(gtx.Ops, t.Color, kept.RRect(clip.UniformRRect(bar, h/2)))
		}
	}
	if showClose {
		col := th.Muted
		if hot == partClose && hotIndex == i {
			paint.FillShape(gtx.Ops, th.Hover, kept.RRect(clip.UniformRRect(closeR, gtx.Dp(tabRadius))))
			col = th.Text
		}
		drawIcon(gtx, icons.Close, closeIcon, closeR, col)
	}
}

// centred is a w × h rectangle in the middle of r.
func centred(r image.Rectangle, w, h int) image.Rectangle {
	x, y := r.Min.X+(r.Dx()-w)/2, r.Min.Y+(r.Dy()-h)/2
	return image.Rect(x, y, x+w, y+h)
}

// drawIcon draws ic size dp wide in the middle of r.
func drawIcon(gtx layout.Context, ic *icons.Icon, size unit.Dp, r image.Rectangle, col color.NRGBA) {
	px := gtx.Dp(size)
	defer op.Offset(centred(r, px, px).Min).Push(gtx.Ops).Pop()
	ic.Draw(gtx, size, col)
}

// titleGap is between the parts of a title (35.5: a space of the 13 sp text, about).
const titleGap = unit.Dp(4)

// drawTitle draws a tab's title with its top left at at, within box, and returns how wide it is. A tab with a
// Symbol has the parts of TradingView Desktop's: the symbol in semi-bold, the change's arrow and the price,
// the change in semi-bold, and "/ Name" in the layout name's colour (35.5); the rest is cut off at box's right.
func drawTitle(gtx layout.Context, th *kit.Theme, lk look, t Tab, active bool, col color.NRGBA, at, box image.Point) int {
	defer clip.Rect(image.Rectangle{Min: at, Max: at.Add(box)}).Push(gtx.Ops).Pop()
	x := 0
	put := func(text string, st kit.TextStyle, c color.NRGBA) {
		if text == "" || x >= box.X {
			return
		}
		size := th.Measure(gtx, text, st)
		if room := box.X - x; size.X > room && room < 2*th.Measure(gtx, "…", st).X {
			x = box.X // no room for a letter and its "…": the part is left out, not drawn as a dot or two
			return
		}
		g := gtx
		g.Constraints = layout.Constraints{Max: image.Pt(box.X-x, box.Y)}
		off := op.Offset(image.Pt(at.X+x, at.Y+(box.Y-size.Y)/2)).Push(gtx.Ops)
		d := th.Label(g, text, st, c)
		off.Pop()
		x += d.Size.X + gtx.Dp(titleGap)
	}
	if t.Symbol == "" {
		put(t.Title, kit.Body, col)
		return max(0, x-gtx.Dp(titleGap))
	}
	dirCol := th.Muted
	switch {
	case t.Dir < 0:
		dirCol = th.Down
	case t.Dir > 0:
		dirCol = th.Up
	}
	name := lk.nameText
	if !active {
		name = col
	}
	put(t.Symbol, kit.Emphasis, col)
	switch {
	case t.Dir < 0:
		put("▼", kit.Body, dirCol)
	case t.Dir > 0:
		put("▲", kit.Body, dirCol)
	}
	put(t.Price, kit.Body, col)
	put(t.Change, kit.Emphasis, dirCol)
	if t.Name != "" {
		put("/ "+t.Name, kit.Body, name)
	}
	return max(0, x-gtx.Dp(titleGap))
}

// drawFeet draws the shown tab's two concave feet: 6 × 6 corners in its fill at the strip's bottom, one at each
// side of the tab, that curve the strip into the tab (35.5).
func (s *Strip) drawFeet(gtx layout.Context, lk look, r image.Rectangle) {
	e := float32(gtx.Dp(feet))
	y := float32(r.Max.Y)
	foot := func(x, dir float32) {
		// x is the tab's edge and dir -1 for the left foot, 1 for the right: the square beside the edge,
		// without the quarter disc whose centre is its far top corner.
		var p clip.Path
		p.Begin(gtx.Ops)
		p.MoveTo(f32.Pt(x, y-e))
		p.LineTo(f32.Pt(x, y))
		p.LineTo(f32.Pt(x+dir*e, y))
		p.QuadTo(f32.Pt(x, y), f32.Pt(x, y-e))
		p.Close()
		paint.FillShape(gtx.Ops, lk.active, clip.Outline{Path: p.End()}.Op())
	}
	foot(float32(r.Min.X), -1)
	foot(float32(r.Max.X), 1)
}

// feet is the size of the shown tab's concave feet (35.5).
const feet = unit.Dp(6)
