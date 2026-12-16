package shell

import (
	"image"

	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"

	"tradecraft/internal/desktop/icons"
	"tradecraft/internal/desktop/kit"
)

// The bottom panel: under the chart and the bottom bar, as wide as they are, a strip of tabs over the open
// tab's body. It is closed until something opens it, as tradingview.com's is (measurements 9: "Bottom
// panel tabs: none"); the Strategy Tester opens it when a strategy is on the chart, the header's Trade
// button on the Trading panel. Its tabs are registered by their files with addBottomTab.
//
// How TradingView's looks once it is open couldn't be measured on TradingView Desktop, so its lengths
// are proposals (P): the strip is the bottom bar's, the edge is the side panel's strip turned (6.3), and
// the gap over it is the one between every two regions (13).

// bottomTab is a tab of the bottom panel. The row is the package's and every shell's: what an open tab
// remembers is a field of the Shell, or of the slot for what belongs to one chart.
type bottomTab struct {
	ID, Name string // "tester", "Strategy Tester"
	Order    int
	// Shown is whether the tab is in the strip now: a strategy on the chart, a replay. It is asked within
	// the active chart, which the panel acts on. Nil is always.
	Shown  func(s *Shell) bool
	Layout func(s *Shell, gtx layout.Context) layout.Dimensions // the body, in exactly the constraints' Max
	// Hidden is told when the shell's tab is hidden and when it is shown again, while the tab is open
	// (railPage.Hidden). Nil is nothing.
	Hidden func(s *Shell, hidden bool)
}

// bottomTabs is the panel's tabs, in their order.
var bottomTabs = registry[bottomTab]{what: "bottom-panel tab"}

// addBottomTab registers a tab, from an init function.
func addBottomTab(t bottomTab) { bottomTabs.add(t.ID, t.Order, t, 1) }

// The panel's lengths in dp (P, see above).
const (
	panelTabs     = 38  // the strip of tabs, as high as the bottom bar's row
	panelFirst    = 300 // its height before the user has dragged it
	panelMin      = 100 // and its least
	panelChartMin = 120 // what it leaves the charts, over the replay's toolbar
	panelGap      = 4   // the page colour between the bottom bar and the panel
	panelEdge     = 5   // the strip that drags its height: panelEdgeOut over the panel and the rest in it
	panelEdgeOut  = 3
	panelButton   = 38 // the button that closes it, at the strip's right
	panelIcon     = 18
)

// collapseName is the name of the button that closes the panel (our word).
const collapseName = "Hide panel"

// bottomPanel is what a shell keeps of its bottom panel.
type bottomPanel struct {
	tab    string // the id of the tab that was opened, "" while the panel is closed
	height int    // as the preferences have it, in dp, 0 for none yet
	// squeezed is set by a window too low for the panel and the chart's least height. It keeps the panel
	// closed, also in a higher window, until something opens it, as the side panel's (side.go).
	squeezed bool

	resizer kit.Resizer
	laid    int // the height in dp the last frame gave the panel, 0 without one
	tabs    map[string]*kit.Area
	close   kit.Area
}

// initBottomPanel reads the panel's tab and height from the preferences.
func (s *Shell) initBottomPanel() {
	bp := &s.bottomPanel
	bp.resizer.Vertical = true
	s.prefs.view(func(p *Prefs) { bp.tab, bp.height = p.Panels.BottomTab, p.Panels.BottomH })
	if _, ok := bottomTabs.find(bp.tab); !ok {
		bp.tab = "" // a tab of another build: it stays in the preferences
	}
}

// tabArea is the strip's button of the tab with the id.
func (bp *bottomPanel) tabArea(id string) *kit.Area {
	if bp.tabs == nil {
		bp.tabs = map[string]*kit.Area{}
	}
	a := bp.tabs[id]
	if a == nil {
		a = &kit.Area{}
		bp.tabs[id] = a
	}
	return a
}

// tabShown is whether t is in this shell's strip now, asked within the active chart.
func (s *Shell) tabShown(t *bottomTab) bool {
	if t.Shown == nil {
		return true
	}
	shown := false
	if !s.onSlot(s.cur(), func() { shown = t.Shown(s) }) {
		shown = t.Shown(s)
	}
	return shown
}

// bottomTabShown is the tab the panel shows: the one that was opened while it is in the strip, else the
// first that is. There is none while the panel is closed or no tab is in the strip.
func (s *Shell) bottomTabShown() (bottomTab, bool) {
	bp := &s.bottomPanel
	if bp.tab == "" || bp.squeezed {
		return bottomTab{}, false
	}
	if t, ok := bottomTabs.find(bp.tab); ok && s.tabShown(&t) {
		return t, true
	}
	for i := range bottomTabs.rows {
		if t := &bottomTabs.rows[i].v; s.tabShown(t) {
			return *t, true
		}
	}
	return bottomTab{}, false
}

// bottomOpen is the id of the tab the panel shows, "" while there is no panel.
func (s *Shell) bottomOpen() string {
	t, _ := s.bottomTabShown()
	return t.ID
}

// openBottom opens the panel on the tab with the id and remembers it. A tab that isn't registered or isn't
// in the strip now opens nothing.
func (s *Shell) openBottom(id string) {
	t, ok := bottomTabs.find(id)
	if !ok || !s.tabShown(&t) {
		return
	}
	s.setBottomTab(id)
}

// closeBottom closes the panel and remembers it.
func (s *Shell) closeBottom() { s.setBottomTab("") }

func (s *Shell) setBottomTab(id string) {
	bp := &s.bottomPanel
	if was, ok := s.bottomTabShown(); ok && was.ID != id && was.Hidden != nil && s.Hidden() {
		was.Hidden(s, false)
	}
	bp.tab, bp.squeezed = id, false
	s.prefs.change(func(p *Prefs) bool {
		if p.Panels.BottomTab == id {
			return false
		}
		p.Panels.BottomTab = id
		return true
	})
	s.cfg.Wake()
}

// updateBottomPanel reads the clicks on the strip and the drag of the panel's edge, in a window available
// dp high, and returns the panel's height in dp for the frame, 0 for no panel.
func (s *Shell) updateBottomPanel(gtx layout.Context, available int) int {
	bp := &s.bottomPanel
	if s.host.Modal() {
		gtx = gtx.Disabled()
	}
	for i := range bottomTabs.rows {
		if t := &bottomTabs.rows[i].v; bp.tabArea(t.ID).Clicked(gtx) && s.tabShown(t) {
			s.setBottomTab(t.ID)
		}
	}
	if bp.close.Clicked(gtx) {
		s.closeBottom()
	}
	// What the panel leaves: the header and its gap, the chart's least height, the replay's toolbar, the
	// bottom bar and the gap over the panel.
	keep := headerHeight + headerGap + panelChartMin + bottomBarHeight + panelGap
	if s.rp.on {
		keep += replayBarHeight
	}
	rz := &bp.resizer
	rz.Limits = kit.Limits{Min: panelMin, KeepRest: keep, Fallback: panelFirst}
	_, _, released := rz.Update(gtx, bp.laid, available)
	if _, ok := s.bottomTabShown(); !ok {
		bp.laid = 0
		return 0
	}
	if available-keep < panelMin {
		// Too low for both: the chart keeps its height and the panel closes, until something opens it.
		bp.squeezed, bp.laid = true, 0
		return 0
	}
	height := bp.height
	if height == 0 {
		height = panelFirst
	}
	switch {
	case released && rz.Moved():
		height = kit.ClampSize(rz.Wanted(), available, rz.Limits)
		s.setBottomHeight(height)
	case rz.Dragging() && rz.Moved():
		height = rz.Wanted()
	}
	bp.laid = kit.ClampSize(height, available, rz.Limits)
	return bp.laid
}

// setBottomHeight remembers the panel's height.
func (s *Shell) setBottomHeight(height int) {
	s.bottomPanel.height = height
	s.prefs.change(func(p *Prefs) bool {
		if p.Panels.BottomH == height {
			return false
		}
		p.Panels.BottomH = height
		return true
	})
}

// layoutBottomPanel draws the panel as s.regions has it: the gap, the strip of tabs with the button that
// closes it, the open tab's body, and over its top edge the strip that drags its height.
func (s *Shell) layoutBottomPanel(gtx layout.Context) {
	r, bp, th := s.regions.panel, &s.bottomPanel, s.th
	if r.Empty() {
		return
	}
	open, ok := s.bottomTabShown()
	if !ok {
		return
	}
	dp := gtx.Dp
	kit.Fill(gtx, s.regions.panelGap, 0, th.Page)
	kit.Fill(gtx, r, 0, th.Bg)
	left, right := roundedCorners(r, gtx.Constraints.Max.X)
	roundTopCorners(gtx.Ops, r, dp(chartRadius), th.Page, left, right)

	// The strip: the tabs from the left, the closing button at the right.
	height := min(dp(panelTabs), r.Dy())
	strip := clip.Rect(image.Rect(r.Min.X, r.Min.Y, r.Max.X, r.Min.Y+height)).Push(gtx.Ops)
	cols := headerColoursOf(th.Name)
	x := r.Min.X + dp(bottomLeft)
	for i := range bottomTabs.rows {
		t := &bottomTabs.rows[i].v
		if !s.tabShown(t) {
			continue
		}
		a := bp.tabArea(t.ID)
		a.Label, a.On = t.Name, t.ID == open.ID
		w := th.Measure(gtx, t.Name, kit.Roomy).X + 2*dp(bottomPad)
		at := op.Offset(image.Pt(x, r.Min.Y)).Push(gtx.Ops)
		box := image.Rect(0, 0, w, height)
		barFill(gtx, th, box, a, a.On, cols)
		barLabel(gtx, th, box, t.Name)
		a.Layout(gtx, th, box.Size(), barRadius)
		at.Pop()
		x += w
	}
	b := &bp.close
	b.Tip = kit.Tip{Name: collapseName, Side: kit.Above}
	side := dp(panelButton)
	at := op.Offset(image.Pt(r.Max.X-dp(bottomRight)-side, r.Min.Y)).Push(gtx.Ops)
	box := image.Rect(0, 0, side, height)
	barFill(gtx, th, box, b, false, cols)
	icon := op.Offset(image.Pt((side-dp(panelIcon))/2, (height-dp(panelIcon))/2)).Push(gtx.Ops)
	icons.ChevronDown.Draw(gtx, panelIcon, th.Text)
	icon.Pop()
	b.Layout(gtx, th, box.Size(), barRadius)
	at.Pop()
	strip.Pop()

	// The body, for the active chart.
	if open.Layout != nil && r.Dy() > height {
		size := image.Pt(r.Dx(), r.Dy()-height)
		body := clip.Rect(image.Rect(r.Min.X, r.Min.Y+height, r.Max.X, r.Max.Y)).Push(gtx.Ops)
		off := op.Offset(image.Pt(r.Min.X, r.Min.Y+height)).Push(gtx.Ops)
		bgtx := gtx
		bgtx.Constraints = layout.Exact(size)
		if !s.onSlot(s.cur(), func() { open.Layout(s, bgtx) }) {
			open.Layout(s, bgtx)
		}
		off.Pop()
		body.Pop()
	}

	// The strip on the top edge, which draws nothing.
	sgtx := gtx
	sgtx.Constraints = layout.Exact(image.Pt(r.Dx(), dp(panelEdge)))
	edge := op.Offset(image.Pt(r.Min.X, r.Min.Y-dp(panelEdgeOut))).Push(gtx.Ops)
	bp.resizer.Add(sgtx)
	edge.Pop()
}
