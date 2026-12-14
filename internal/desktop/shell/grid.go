package shell

import (
	"image"
	"math"

	"gioui.org/io/event"
	"gioui.org/io/key"
	"gioui.org/io/pointer"
	"gioui.org/layout"
	"gioui.org/op/clip"
	"gioui.org/op/paint"

	"tradecraft/internal/desktop/layouts"
	"tradecraft/internal/desktop/theme"
	"tradecraft/internal/state"
)

// The grid of charts (P until measurements [P]): the gap between two charts is of the page colour, as
// section 13's gaps between the window's regions are, and the active chart has a frame inside its rectangle
// while there is more than one chart.
const (
	chartGap   = 4 // dp
	frameWidth = 1 // dp
	// clickSlop is how far a press may move and still be a click, which time sync takes the moment of.
	clickSlop = 4 // dp
)

// frameColour is the active chart's frame (P).
var frameColour = theme.Hex("#2962ff")

// gridView is what the window shows of the open layout: its grid and one pane per chart of it.
type gridView struct {
	ID     string       // the layout's id, "" for a state without layouts
	GridID string       // the grid's id as the layout has it, also one this build doesn't know
	Grid   layouts.Grid // the grid on screen: GridID's, or the one an unknown id falls back to (layouts.Of)
	Splits []float64
	Sync   layouts.SyncFlags
	// Panes is a pane for each chart of the grid, in grid order: the layout's, or the default chart where
	// it has fewer. Active is the active chart's index, in range: the last chart when the layout's is beyond
	// the grid, as the browser's Math.min(active, count-1).
	Panes  []slotView
	Active int
}

// gridViewOf is the grid view of layout id in st ("" the open one, as layouts.OpenOf). Reading writes nothing.
func gridViewOf(st *state.State, id string) gridView {
	o := layouts.OpenOf(st, id)
	g, _ := layouts.Of(o.Grid)
	v := gridView{ID: o.ID, GridID: o.Grid, Grid: g, Splits: o.Splits, Sync: o.Sync}
	for i := range g.Count {
		v.Panes = append(v.Panes, slotViewOf(o.Panes, i))
	}
	v.Active = min(o.Active, g.Count-1)
	return v
}

// setSlots makes the slots the grid's: one per chart, the first ones kept with what they show, new ones made
// for the charts it adds, and those it no longer has closed, their loads, feeds and runs stopped and their
// results dropped. The active one is the grid's.
func (s *Shell) setSlots(g gridView) {
	n := g.Grid.Count
	changed := len(s.slots) != n
	for len(s.slots) < n {
		s.slots = append(s.slots, s.newSlot())
	}
	// The active one first, so that it is never one that goes.
	if g.Active != s.active {
		if !s.own { // another window's change: what was open on the active chart closes
			s.closeDialogsOf(s.cur())
		}
		s.switchActive(s.slots[g.Active])
	}
	gone := s.slots[n:]
	s.slots = s.slots[:n:n]
	for _, sl := range gone {
		s.closeSlot(sl)
	}
	if changed {
		s.keyFiltersChanged() // Tab moves between charts only while there are several
	}
	if s.maximized != nil && !s.hasSlot(s.maximized) {
		s.setMaximized(nil)
	}
	if s.depth == 0 {
		s.slot = s.cur()
	}
}

// hasSlot is whether sl is one of the window's slots.
func (s *Shell) hasSlot(sl *slot) bool {
	for _, x := range s.slots {
		if x == sl {
			return true
		}
	}
	return false
}

// indexOf is sl's index in the grid, -1 when it is gone.
func (s *Shell) indexOf(sl *slot) int {
	for i, x := range s.slots {
		if x == sl {
			return i
		}
	}
	return -1
}

// switchActive makes sl the active slot without writing anything: a drawing tool armed on the old one goes
// to it, so that it works in whichever chart is pressed; the old one's selected drawing is let go, with the
// selected drawing's toolbar; and the text box on the old one ends, its text kept.
func (s *Shell) switchActive(sl *slot) {
	i := s.indexOf(sl)
	if i < 0 || i == s.active {
		return
	}
	old := s.cur()
	if s.text.open || s.text.left != nil {
		s.within(old, s.endTextForView)
	}
	if tool := old.chart.Tool(); tool != "" {
		old.chart.ArmTool("")
		sl.chart.ArmTool(tool)
	}
	old.chart.Select("")
	// A range tab's bars and Go to's time wait for the old chart's load: the new one's mustn't take them.
	// Under date range sync they wait for every chart's, so the waits go with their charts: the old chart's
	// into its follow, and the new chart's follow into the waits the active chart has.
	if s.grid.Sync.DateRange {
		old.follow.tab, old.follow.key = s.ranges.pending, s.ranges.pendingFor
		old.follow.to = s.goTo.wait
		s.ranges.pending, s.ranges.pendingFor = sl.follow.tab, sl.follow.key
		s.goTo.wait = sl.follow.to
		sl.follow = follow{}
	} else {
		s.ranges.pending, s.goTo.wait = nil, goToWait{}
	}
	s.active = i
	if s.depth == 0 {
		s.slot = sl
	}
}

// activate makes sl the active chart: the header, the bottom bar, the keys and the dialogs opened from now
// on act on it. When it wasn't active it is one update of the layout's active.
func (s *Shell) activate(sl *slot) {
	i := s.indexOf(sl)
	if i < 0 || i == s.active {
		return
	}
	s.switchActive(sl)
	now := s.cfg.Now()
	s.update(func(st *state.State) {
		s.boundOrDropped(layouts.Edit(st, s.layoutID, now, func(l *state.Layout) {
			for len(l.Panes) <= i { // a chart of the grid beyond the layout's panes gets one, as change does
				l.Panes = append(l.Panes, state.Pane{})
			}
			l.Active = &i
		}))
	})
}

// chartRects is each slot's rectangle in the chart region r, with a gap of the page colour between
// neighbours, in px; a maximized chart has all of r and the others none.
func (s *Shell) chartRects(gtx layout.Context, r image.Rectangle) []image.Rectangle {
	out := make([]image.Rectangle, len(s.slots))
	if s.maximized != nil {
		out[s.indexOf(s.maximized)] = r
		return out
	}
	box := layouts.Rect{X: float64(r.Min.X), Y: float64(r.Min.Y), W: float64(r.Dx()), H: float64(r.Dy())}
	rects := s.grid.Grid.Rects(box, float64(gtx.Dp(chartGap)), s.splits())
	for i := range out {
		if i < len(rects) {
			out[i] = pixelRect(rects[i])
		}
	}
	return out
}

// pixelRect is a box in px with its edges on whole pixels: the neighbours of a gap meet it exactly.
func pixelRect(b layouts.Rect) image.Rectangle {
	x0, y0 := int(math.Round(b.X)), int(math.Round(b.Y))
	x1, y1 := int(math.Round(b.X+b.W)), int(math.Round(b.Y+b.H))
	return image.Rect(x0, y0, max(x0, x1), max(y0, y1))
}

// slotPresses reads the presses on the charts of the frame before, before the charts have them: a press in
// a chart that isn't active makes it active and goes on to it as a press (P until [P]), so that a drawing tool
// armed in the column places its drawing there. Any press on a chart takes the keyboard from a text field, as
// a click outside a field does on a web page.
func (s *Shell) slotPresses(gtx layout.Context) {
	slop := float32(gtx.Dp(clickSlop))
	for _, sl := range s.slots {
		for {
			ev, ok := gtx.Event(pointer.Filter{Target: &sl.press, Kinds: pointer.Press | pointer.Release | pointer.Cancel})
			if !ok {
				break
			}
			e, ok := ev.(pointer.Event)
			if !ok {
				continue
			}
			switch e.Kind {
			case pointer.Cancel:
				sl.pressed = false
				continue
			case pointer.Release:
				// A press and release that didn't pan is a click: time sync takes its moment (syncTime).
				d := e.Position.Sub(sl.pressAt)
				if sl.pressed && d.X*d.X+d.Y*d.Y <= slop*slop {
					sl.clicked = true
				}
				sl.pressed = false
				continue
			}
			gtx.Execute(key.FocusCmd{})
			if e.Modifiers.Contain(key.ModAlt) && e.Buttons.Contain(pointer.ButtonPrimary) && len(s.slots) > 1 {
				s.toggleMaximize(sl) // ⌥ + click (31.7)
				continue
			}
			sl.chart.ClearPressTaken() // the chart's layout in this frame says whether the press was its own
			sl.pressed = e.Buttons.Contain(pointer.ButtonPrimary) && sl.chart.Tool() == ""
			sl.pressAt = e.Position
			s.activate(sl)
		}
	}
}

// pressOnChart puts the handler of slotPresses over the chart at r. It lets every press through to the chart.
func (s *Shell) pressOnChart(gtx layout.Context, r image.Rectangle) {
	pass := pointer.PassOp{}.Push(gtx.Ops)
	area := clip.Rect(r).Push(gtx.Ops)
	event.Op(gtx.Ops, &s.slot.press)
	area.Pop()
	pass.Pop()
}

// frameRect is the rectangle the active chart's frame is drawn inside, and whether there is one: only while
// the grid has more than one chart on screen.
func (s *Shell) frameRect() (image.Rectangle, bool) {
	if len(s.slots) < 2 || s.maximized != nil {
		return image.Rectangle{}, false
	}
	return s.cur().rect, true
}

// layoutFrame draws the active chart's frame inside its rectangle, while the grid has more than one chart on
// screen.
func (s *Shell) layoutFrame(gtx layout.Context) {
	r, ok := s.frameRect()
	if !ok {
		return
	}
	w := max(1, gtx.Dp(frameWidth))
	if r.Dx() <= 2*w || r.Dy() <= 2*w {
		return
	}
	for _, side := range [4]image.Rectangle{
		{Min: r.Min, Max: image.Pt(r.Max.X, r.Min.Y+w)},
		{Min: image.Pt(r.Min.X, r.Max.Y-w), Max: r.Max},
		{Min: image.Pt(r.Min.X, r.Min.Y+w), Max: image.Pt(r.Min.X+w, r.Max.Y-w)},
		{Min: image.Pt(r.Max.X-w, r.Min.Y+w), Max: image.Pt(r.Max.X, r.Max.Y-w)},
	} {
		paint.FillShape(gtx.Ops, frameColour, clip.Rect(side).Op())
	}
}
