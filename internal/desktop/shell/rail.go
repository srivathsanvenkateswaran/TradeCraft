package shell

import (
	"image"
	"image/color"

	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"

	"tradecraft/internal/desktop/icons"
	"tradecraft/internal/desktop/kit"
)

// railPage is a button of the rail and what it opens: a page of the side panel, a page of the overlay
// panel, or a menu. A file registers its page from an init function with addRailPage; the rail shows the
// pages in their order (measurements 6.3: Watchlist 10, Alerts 20, Object tree and data window 30, then
// the room left, Screeners 50, the editor 70, Calendars 80).
//
// The row is the package's and every shell's: what an open page remembers is a field of the Shell.
type railPage struct {
	ID, Name string // "alerts", "Alerts": the name is the button's tooltip (6.3)
	Order    int
	Icon     func(gtx layout.Context, c color.NRGBA) // drawn in a box of railIcon at the origin
	// Shown is whether this shell has the button: a page whose data the binary doesn't wire isn't shown
	// (Config.Alerts nil: no Alerts). Nil is always.
	Shown func(s *Shell) bool
	// Menu makes the button open these rows instead of a page, and Picked is told the row that was chosen.
	Menu   func(s *Shell) []kit.MenuItem
	Picked func(s *Shell, item int)
	// Overlay is that the page opens in the overlay panel, not in the side panel: Screeners, the editor,
	// Calendars (32.4).
	Overlay bool
	// Head draws the page's head row at the origin, as wide as the constraints' Max, and returns its
	// height; nil is no head. Layout draws the body under it, in exactly the constraints' Max.
	Head   func(s *Shell, gtx layout.Context) layout.Dimensions
	Layout func(s *Shell, gtx layout.Context) layout.Dimensions
	// Hidden is told when the shell's tab is hidden and when it is shown again, while the page is open: a
	// hidden page asks for no data and no frame, and refreshes when it is shown (hidden.go). Nil is nothing.
	Hidden func(s *Shell, hidden bool)
	// Badge draws over the button, whose box is at the origin: the Alerts button's count of unread fires.
	// Nil is nothing.
	Badge func(s *Shell, gtx layout.Context)

	// window draws the whole page at r, in px of the window: the watchlist's own drawing, which was the
	// panel before there were pages.
	window func(s *Shell, gtx layout.Context, r image.Rectangle)
}

// railPages is the rail's pages, in their order.
var railPages = registry[railPage]{what: "rail page"}

// addRailPage registers a page, from an init function.
func addRailPage(p railPage) { railPages.add(p.ID, p.Order, p, 1) }

// watchlistPage is the id of the page a new window's panel shows.
const watchlistPage = "watchlist"

// railFoot is the order from which a page's button is at the rail's foot, under the room left: on
// tradingview.com the first three are at the top and Screeners and what follows after a filler (6.3).
// Where exactly the lower group ends wasn't measured, as TradingView has buttons under it that TradeCraft
// doesn't: railPad over the rail's foot (P).
const railFoot = 40

// railStep is from one button's top to the next one's (6.3: 46).
const railStep = railButton + railPad

func init() {
	addRailPage(railPage{
		ID: watchlistPage, Name: "Watchlist", Order: 10,
		Icon:   func(gtx layout.Context, c color.NRGBA) { icons.Watchlist.Draw(gtx, railIcon, c) },
		window: (*Shell).layoutWatchlist,
	})
}

// shown is whether the shell has p's button.
func (p *railPage) shown(s *Shell) bool { return p.Shown == nil || p.Shown(s) }

// sidePaged is whether p is a page of the side panel.
func (p *railPage) sidePaged() bool { return !p.Overlay && p.Menu == nil }

// railArea is the rail's button of the page with the id, made when it is first asked for.
func (s *Shell) railArea(id string) *kit.Area {
	sd := &s.side
	if sd.buttons == nil {
		sd.buttons = map[string]*kit.Area{}
	}
	b := sd.buttons[id]
	if b == nil {
		b = &kit.Area{}
		sd.buttons[id] = b
	}
	return b
}

// sidePage is the page the side panel shows: the one that was opened, or the watchlist when that one is
// gone from this shell (a build without it, or its Shown says no now).
func (s *Shell) sidePage() railPage {
	if p, ok := railPages.find(s.side.page); ok && p.sidePaged() && p.shown(s) {
		return p
	}
	p, _ := railPages.find(watchlistPage)
	return p
}

// watchShown is whether the watchlist is on screen: the panel is open on its page.
func (s *Shell) watchShown() bool {
	return !s.regions.side.Empty() && s.sidePage().ID == watchlistPage
}

// openRailPage opens the page with the id as its button does when the page isn't open: a side page in
// the side panel, in the place of the page that was there; an overlay page in the overlay panel; a menu
// not at all. A page this shell doesn't have opens nothing.
func (s *Shell) openRailPage(id string) {
	p, ok := railPages.find(id)
	if !ok || !p.shown(s) || p.Menu != nil {
		return
	}
	if p.Overlay {
		s.openOverlay(id)
		return
	}
	s.setSidePage(id)
	s.setSideOpen(true)
}

// setSidePage makes id the side panel's page and remembers it. The watchlist is remembered as no page.
func (s *Shell) setSidePage(id string) {
	sd := &s.side
	was := s.sidePage()
	sd.page = id
	if now := s.sidePage(); s.side.laid > 0 {
		s.retold(was.ID, was.Hidden, now.ID, now.Hidden)
	}
	kept := id
	if id == watchlistPage {
		kept = ""
	}
	s.prefs.change(func(p *Prefs) bool {
		if p.Panels.SidePage == kept {
			return false
		}
		p.Panels.SidePage = kept
		return true
	})
}

// railClicks reads the clicks on the rail's buttons, in a window where the side panel fits or not.
func (s *Shell) railClicks(gtx layout.Context, fits bool) {
	sd := &s.side
	for i := range railPages.rows {
		p := &railPages.rows[i].v
		if !p.shown(s) {
			continue
		}
		b := s.railArea(p.ID)
		if !b.Clicked(gtx) {
			continue
		}
		switch {
		case p.Menu != nil:
			if sd.menu.IsOpen(&s.host) && sd.menuOf == p.ID {
				sd.menu.Close(&s.host)
				break
			}
			sd.menu.Items, sd.menuOf = p.Menu(s), p.ID
			sd.menu.Open(&s.host, &b.Button)
		case p.Overlay:
			s.overlayClicked(p.ID)
		default:
			// A click on the open page's button closes the panel; on another's it shows that page. In a
			// window without room the click opens nothing, and the panel stays closed after it.
			open := fits && (sd.laid == 0 || s.sidePage().ID != p.ID)
			if open {
				s.setSidePage(p.ID)
			}
			s.setSideOpen(open)
		}
	}
	if i, ok := sd.menu.Picked(gtx); ok {
		if p, found := railPages.find(sd.menuOf); found && p.Picked != nil {
			p.Picked(s, i)
		}
	}
}

// layoutRail draws the rail at r with its buttons: the pages before railFoot from the top, the others up
// from the foot. The button of the page that shows is on.
func (s *Shell) layoutRail(gtx layout.Context, r image.Rectangle, shown bool) {
	th := s.th
	defer clip.Rect(r).Push(gtx.Ops).Pop()
	kit.Fill(gtx, r, 0, th.Bg)
	size := gtx.Dp(railButton)
	x := r.Min.X + (r.Dx()-size)/2
	foot := 0
	for i := range railPages.rows {
		if p := &railPages.rows[i].v; p.Order >= railFoot && p.shown(s) {
			foot++
		}
	}
	top, low := 0, 0
	open := s.sidePage().ID
	for i := range railPages.rows {
		p := &railPages.rows[i].v
		if !p.shown(s) {
			continue
		}
		var y int
		if p.Order < railFoot {
			y = r.Min.Y + gtx.Dp(railPad) + top*gtx.Dp(railStep)
			top++
		} else {
			y = r.Max.Y - gtx.Dp(railPad) - size - (foot-1-low)*gtx.Dp(railStep)
			low++
		}
		b := s.railArea(p.ID)
		// The tip goes to the button's left, since it has no room at its right.
		b.Tip = kit.Tip{Name: p.Name, Side: kit.RightOf}
		mark := false
		switch {
		case p.Menu != nil:
			b.On, b.Open = false, s.side.menu.IsOpen(&s.host) && s.side.menuOf == p.ID
		case p.Overlay:
			b.On = s.over.page == p.ID && !s.over.collapsed
			mark = s.over.page == p.ID && s.over.collapsed
		default:
			b.On = shown && open == p.ID
		}
		s.layoutRailButton(gtx, image.Pt(x, y), b, p.Icon, mark)
		if p.Badge != nil {
			at := op.Offset(image.Pt(x, y)).Push(gtx.Ops)
			p.Badge(s, gtx)
			at.Pop()
		}
	}
}

// layoutRailButton draws one button of the rail at at, with a dot at its corner when mark is set: a
// collapsed overlay page's (32.4; the mark's own look wasn't measured, P).
func (s *Shell) layoutRailButton(gtx layout.Context, at image.Point, b *kit.Area, icon func(layout.Context, color.NRGBA), mark bool) {
	th := s.th
	size := gtx.Dp(railButton)
	defer op.Offset(at).Push(gtx.Ops).Pop()
	box := image.Rectangle{Max: image.Pt(size, size)}
	if fill := railFillColour(th, b.On || b.Open, b.Hovered()); fill.A != 0 {
		kit.Fill(gtx, box.Inset((size-gtx.Dp(railFill))/2), gtx.Dp(railFillRadius), fill)
	}
	// The focus ring is around the fill, as tradingview.com's outline is.
	b.RingInset = (railButton - railFill) / 2
	if icon != nil {
		px := gtx.Dp(railIcon)
		t := op.Offset(image.Pt((size-px)/2, (size-px)/2)).Push(gtx.Ops)
		icon(gtx, th.Text)
		t.Pop()
	}
	if mark {
		d := gtx.Dp(railMark)
		in := (size-gtx.Dp(railFill))/2 + gtx.Dp(railMarkIn)
		kit.Fill(gtx, image.Rect(size-in-d, in, size-in, in+d), d/2, th.Accent)
	}
	b.Layout(gtx, th, box.Max, railFillRadius)
}

// railMark is the dot on a collapsed overlay page's button, railMarkIn inside the fill's top right corner (P).
const (
	railMark   = 6
	railMarkIn = 4
)

// layoutSidePanel draws the panel at r, in px of the window: the open page's head and, under it, its body.
func (s *Shell) layoutSidePanel(gtx layout.Context, r image.Rectangle) {
	kit.Fill(gtx, r, 0, s.th.Bg)
	p := s.sidePage()
	if p.window != nil {
		p.window(s, gtx, r)
		return
	}
	defer clip.Rect(r).Push(gtx.Ops).Pop()
	defer op.Offset(r.Min).Push(gtx.Ops).Pop()
	s.layoutPage(gtx, r.Size(), p.Head, p.Layout)
}

// layoutPage draws a page's head and body at the origin in size px: the head as high as it says, the body
// in what is left.
func (s *Shell) layoutPage(gtx layout.Context, size image.Point, head, body func(*Shell, layout.Context) layout.Dimensions) {
	top := 0
	if head != nil {
		hgtx := gtx
		hgtx.Constraints = layout.Constraints{Max: size}
		top = min(max(0, head(s, hgtx).Size.Y), size.Y)
	}
	if body == nil {
		return
	}
	rest := image.Pt(size.X, size.Y-top)
	defer op.Offset(image.Pt(0, top)).Push(gtx.Ops).Pop()
	defer clip.Rect{Max: rest}.Push(gtx.Ops).Pop()
	gtx.Constraints = layout.Exact(rest)
	body(s, gtx)
}

// retold is for a page or a tab that takes another's place while the shell's tab is hidden: the one that
// goes is told that it isn't hidden any more, as it isn't the open one, and the one that comes that it is.
// A page's subscriptions are the shell's (addShellInit with onClose): Hidden is where it stops and starts
// asking, and it gets no other word of being replaced.
func (s *Shell) retold(was string, wasHidden func(*Shell, bool), now string, nowHidden func(*Shell, bool)) {
	if !s.Hidden() || was == now {
		return
	}
	if was != "" && wasHidden != nil {
		wasHidden(s, false)
	}
	if now != "" && nowHidden != nil {
		nowHidden(s, true)
	}
}

// tellPanels tells the open side page, the open overlay page and the open bottom tab that the shell's tab
// was hidden or is shown again.
func (s *Shell) tellPanels(hidden bool) {
	if p := s.sidePage(); p.Hidden != nil && s.side.laid > 0 {
		p.Hidden(s, hidden)
	}
	if p, ok := s.overlayPage(); ok && p.Hidden != nil {
		p.Hidden(s, hidden)
	}
	if t, ok := s.bottomTabShown(); ok && t.Hidden != nil && s.bottomPanel.laid > 0 {
		t.Hidden(s, hidden)
	}
}
