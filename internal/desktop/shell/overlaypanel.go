package shell

import (
	"image"

	"gioui.org/io/event"
	"gioui.org/io/pointer"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/unit"

	"tradecraft/internal/desktop/icons"
	"tradecraft/internal/desktop/kit"
)

// The overlay panel is where tradingview.com opens Screeners, the Pine Editor and Calendars (measurements
// 32.4): the right half of the window, over the header and the rail, with the window under it laid out as
// before. Its head has a button that moves it to a split view, in which the window's own layout, rail
// included, has the left part and an edge of 4 dp between them drags the split; "Collapse panel", which
// hides it and marks the rail's button, which then brings it back as it was; and Close.
//
// On the desktop the window is the shell's area under the tab strip, so the panel never covers the strip
// or another tab. A maximized chart stays maximized in what the panel leaves.

type overlayMode uint8

const (
	overlayOver  overlayMode = iota // over the right half of the window
	overlaySplit                    // beside the window's own layout
)

// The panel's lengths in dp. The head's buttons are measured (32.4: 34 × 34, 16 under the panel's top, the
// first 36 from its left, Close ending 20 before its right and Collapse 8 before Close); the head's height
// and the split's limits are proposals (P).
const (
	overlayHead     = 66 // 16, the buttons' 34 and 16 (P)
	overlayButton   = 34
	overlayTop      = 16
	overlayLeft     = 36
	overlayRight    = 20
	overlayBetween  = 8
	overlayNameGap  = 12  // from the first button to the page's name (P)
	overlayEdge     = 4   // the edge between the window's layout and the panel in split view
	overlaySplitMin = 320 // the panel's least width in split view (P)
	// What a split view leaves the window's own layout: a window that still has its rail (6.3: 601), and the edge (P).
	overlaySplitKeep = railMinWindow + overlayEdge
)

// The names of the head's buttons: tradingview.com's.
const (
	splitName           = "Move overlay to split-view"
	unsplitName         = "Move split-view to overlay"
	overlayCollapseName = "Collapse panel"
	overlayCloseName    = "Close"
)

// overlayPanel is what a shell keeps of its overlay panel.
type overlayPanel struct {
	page      string // the id of the open page, "" while the panel is closed
	mode      overlayMode
	collapsed bool
	split     int // the panel's width in split view as the preferences have it, in dp, 0 for half the window

	rect    image.Rectangle // where the last frame put the panel, in px of the window; empty without one
	resizer kit.Resizer
	laid    int // the panel's width in split view in the last frame, in dp
	// wasSplit is whether the last frame had the split view.
	wasSplit bool

	toSplit, collapse, close kit.Button
}

// initOverlay reads the panel's page, mode and split from the preferences.
func (s *Shell) initOverlay() {
	ov := &s.over
	for _, b := range []*kit.Button{&ov.toSplit, &ov.collapse, &ov.close} {
		b.Kind = kit.Bar
	}
	ov.collapse.Icon, ov.collapse.Tip = icons.PanelCollapse, kit.Tip{Name: overlayCollapseName}
	ov.close.Icon, ov.close.Tip = icons.Close, kit.Tip{Name: overlayCloseName}
	s.prefs.view(func(p *Prefs) {
		o := p.Panels.Overlay
		ov.page, ov.collapsed, ov.split = o.Page, o.Collapsed, o.Split
		if o.Mode == "split" {
			ov.mode = overlaySplit
		}
	})
	if _, ok := s.overlayPage(); !ok && !ov.collapsed {
		ov.page = ""
	}
}

// overlayPage is the page the panel shows. There is none while it is closed or collapsed, or when this
// shell doesn't have the page.
func (s *Shell) overlayPage() (railPage, bool) {
	ov := &s.over
	if ov.page == "" || ov.collapsed {
		return railPage{}, false
	}
	p, ok := railPages.find(ov.page)
	if !ok || !p.Overlay || !p.shown(s) {
		return railPage{}, false
	}
	return p, true
}

// openOverlay opens the panel on the page with the id, as it was: in the mode and with the split it had.
func (s *Shell) openOverlay(id string) {
	ov := &s.over
	was, _ := s.overlayPage()
	ov.page, ov.collapsed = id, false
	now, _ := s.overlayPage()
	s.retold(was.ID, was.Hidden, now.ID, now.Hidden)
	s.saveOverlay()
}

// overlayClicked is a click on the rail's button of the overlay page with the id: it closes the panel that
// shows the page, brings a collapsed one back, and opens the page otherwise.
func (s *Shell) overlayClicked(id string) {
	ov := &s.over
	if ov.page == id && !ov.collapsed {
		s.closeOverlay()
		return
	}
	s.openOverlay(id)
}

// closeOverlay shuts the panel. Its mode and split stay for the next page.
func (s *Shell) closeOverlay() {
	ov := &s.over
	was, _ := s.overlayPage()
	s.retold(was.ID, was.Hidden, "", nil)
	ov.page, ov.collapsed = "", false
	s.saveOverlay()
}

// saveOverlay remembers the panel's page, mode, split and whether it is collapsed.
func (s *Shell) saveOverlay() {
	ov := &s.over
	mode := ""
	if ov.mode == overlaySplit {
		mode = "split"
	}
	s.prefs.change(func(p *Prefs) bool {
		o := &p.Panels.Overlay
		if o.Page == ov.page && o.Mode == mode && o.Split == ov.split && o.Collapsed == ov.collapsed {
			return false
		}
		o.Page, o.Mode, o.Split, o.Collapsed = ov.page, mode, ov.split, ov.collapsed
		return true
	})
	s.cfg.Wake()
}

// updateOverlay reads the clicks on the head's buttons and the drag of the split's edge, places the panel
// in a window of size px, and returns the size the window's own layout has: all of it under an overlay,
// the left part beside a split view.
func (s *Shell) updateOverlay(gtx layout.Context, size image.Point) image.Point {
	ov := &s.over
	if s.host.Modal() {
		gtx = gtx.Disabled()
	}
	if ov.toSplit.Clicked(gtx) {
		if ov.mode == overlaySplit {
			ov.mode = overlayOver
		} else {
			ov.mode = overlaySplit
		}
		s.saveOverlay()
	}
	if ov.collapse.Clicked(gtx) && ov.page != "" {
		ov.collapsed = true
		s.saveOverlay()
	}
	if ov.close.Clicked(gtx) {
		s.closeOverlay()
	}
	available := int(float32(size.X) / max(gtx.Metric.PxPerDp, 1e-6))
	rz := &ov.resizer
	rz.Limits = kit.Limits{Min: overlaySplitMin, KeepRest: overlaySplitKeep, Fallback: (available - overlayEdge) / 2}
	_, _, released := rz.Update(gtx, ov.laid, available)
	ov.rect, ov.laid = image.Rectangle{}, 0
	page, open := s.overlayPage()
	// A window too narrow for a split view has the panel over it.
	split := open && ov.mode == overlaySplit && available-overlaySplitKeep >= overlaySplitMin
	// Beside a split view the side panel is closed, as tradingview.com's is (32.4), until its rail button
	// opens it; it is back when the split view ends.
	s.side.beside = split && (s.side.beside || !ov.wasSplit)
	ov.wasSplit = split
	if !open {
		return size
	}
	if !split {
		ov.rect = image.Rect(size.X-size.X/2, 0, size.X, size.Y)
		// A page that keeps the rail ends at the line before it, in a window wide enough to have one.
		if page.KeepRail && available >= railMinWindow {
			ov.rect.Max.X = max(ov.rect.Min.X, size.X-gtx.Dp(railWidth+railLine))
		}
		return size
	}
	width := ov.split
	if width == 0 {
		width = rz.Limits.Fallback
	}
	switch {
	case released && rz.Moved():
		width = kit.ClampSize(rz.Wanted(), available, rz.Limits)
		ov.split = width
		s.saveOverlay()
	case rz.Dragging() && rz.Moved():
		width = rz.Wanted()
	}
	ov.laid = kit.ClampSize(width, available, rz.Limits)
	px := min(gtx.Dp(unit.Dp(ov.laid)), size.X)
	ov.rect = image.Rect(size.X-px, 0, size.X, size.Y)
	return image.Pt(max(0, ov.rect.Min.X-gtx.Dp(overlayEdge)), size.Y)
}

// layoutOverlay draws the panel where updateOverlay put it: its shadow over the window, its head and the
// page, and in split view the edge beside it. What is under it gets none of the pointer's events.
func (s *Shell) layoutOverlay(gtx layout.Context) {
	ov, th := &s.over, s.th
	r := ov.rect
	p, ok := s.overlayPage()
	if r.Empty() || !ok {
		return
	}
	dp := gtx.Dp
	split := r.Min.X > 0 && ov.mode == overlaySplit && ov.laid > 0
	if split {
		kit.Fill(gtx, image.Rect(r.Min.X-dp(overlayEdge), r.Min.Y, r.Min.X, r.Max.Y), 0, th.Page)
	} else {
		kit.Shadow(gtx, th, r, 0, th.Bg)
	}
	area := clip.Rect(r).Push(gtx.Ops)
	kit.Fill(gtx, r, 0, th.Bg)
	// The panel takes what the pointer does over it, so that nothing under it is hovered, pressed or scrolled.
	event.Op(gtx.Ops, ov)
	for {
		if _, ok := gtx.Event(pointer.Filter{Target: ov, Kinds: pointer.Press | pointer.Release | pointer.Move | pointer.Drag | pointer.Scroll | pointer.Enter | pointer.Leave,
			ScrollX: pointer.ScrollRange{Min: -1 << 20, Max: 1 << 20}, ScrollY: pointer.ScrollRange{Min: -1 << 20, Max: 1 << 20}}); !ok {
			break
		}
	}
	off := op.Offset(r.Min).Push(gtx.Ops)

	// The head: the split button and the page's name from the left, Collapse and Close at the right.
	if split {
		ov.toSplit.Icon, ov.toSplit.Tip = icons.PanelOverlay, kit.Tip{Name: unsplitName}
	} else {
		ov.toSplit.Icon, ov.toSplit.Tip = icons.PanelSplit, kit.Tip{Name: splitName}
	}
	button := func(b *kit.Button, x int) {
		t := op.Offset(image.Pt(x, dp(overlayTop))).Push(gtx.Ops)
		bgtx := gtx
		bgtx.Constraints = layout.Exact(image.Pt(dp(overlayButton), dp(overlayButton)))
		b.Layout(bgtx, th)
		t.Pop()
	}
	button(&ov.toSplit, dp(overlayLeft))
	nameX := dp(overlayLeft) + dp(overlayButton) + dp(overlayNameGap)
	closeX := r.Dx() - dp(overlayRight) - dp(overlayButton)
	collapseX := closeX - dp(overlayBetween) - dp(overlayButton)
	if room := collapseX - nameX; room > 0 {
		ngtx := gtx
		ngtx.Constraints = layout.Constraints{Max: image.Pt(room, dp(overlayHead))}
		lineH := th.Measure(gtx, "", kit.Roomy).Y
		t := op.Offset(image.Pt(nameX, dp(overlayTop)+(dp(overlayButton)-lineH)/2)).Push(gtx.Ops)
		th.Label(ngtx, p.Name, kit.Roomy, th.Text)
		t.Pop()
	}
	button(&ov.collapse, collapseX)
	button(&ov.close, closeX)

	// The page.
	head := min(dp(overlayHead), r.Dy())
	body := op.Offset(image.Pt(0, head)).Push(gtx.Ops)
	s.layoutPage(gtx, image.Pt(r.Dx(), r.Dy()-head), p.Head, p.Layout)
	body.Pop()
	off.Pop()
	area.Pop()

	if split {
		sgtx := gtx
		sgtx.Constraints = layout.Exact(image.Pt(dp(overlayEdge), r.Dy()))
		edge := op.Offset(image.Pt(r.Min.X-dp(overlayEdge), r.Min.Y)).Push(gtx.Ops)
		ov.resizer.Add(sgtx)
		edge.Pop()
	}
}
