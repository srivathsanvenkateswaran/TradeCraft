package shell

import (
	"image"
	"math"
	"slices"
	"time"

	"gioui.org/f32"
	"gioui.org/io/event"
	"gioui.org/io/key"
	"gioui.org/io/pointer"
	"gioui.org/layout"
	"gioui.org/op/clip"

	"tradecraft/internal/desktop/layouts"
	"tradecraft/internal/state"
)

// The splitters between the charts of a grid (P until measurements [P]): a hit strip centred on each gap,
// and the least a chart may be made by a drag.
const (
	splitterHit = 6   // dp
	minChartW   = 120 // dp
	minChartH   = 80  // dp
)

// doubleClick is the most between the two presses of a double click on a splitter.
const doubleClick = 500 * time.Millisecond

// splitter is the grid's splitters: where they are, and the drag of one under way.
type splitter struct {
	tags []*byte // a handler tag per divider of the last frame, kept so that a drag keeps its handler

	dragging bool
	div      layouts.Divider   // the divider being dragged
	with     []layouts.Divider // those that move with it: ⇧ + drag moves every splitter in line with it
	from     f32.Point
	base     []float64 // the splits when the drag started
	live     []float64 // the splits the drag has made so far; nothing is written until the release

	lastPress time.Time // of the last press on a splitter, and which, for a double click
	lastAt    int
}

// gridBox is the chart region as layouts lays it out, in px.
func gridBox(r image.Rectangle) layouts.Rect {
	return layouts.Rect{X: float64(r.Min.X), Y: float64(r.Min.Y), W: float64(r.Dx()), H: float64(r.Dy())}
}

// splits is the grid's splits as the window shows them: a drag's while one is under way.
func (s *Shell) splits() []float64 {
	if s.split.dragging {
		return s.split.live
	}
	return s.grid.Splits
}

// layoutSplitters puts a handler on each splitter of the grid in the chart region r, over the charts' edges,
// and does what was done on them since the last frame: a drag moves the charts' edges, its release writes the
// splits once, and a double click takes them away so that the grid is equal again. A maximized chart has
// none.
func (s *Shell) layoutSplitters(gtx layout.Context, r image.Rectangle) {
	sp := &s.split
	if len(s.slots) < 2 || s.maximized != nil {
		sp.dragging = false
		return
	}
	gap := float64(gtx.Dp(chartGap))
	divs := s.grid.Grid.Dividers(gridBox(r), gap, s.splits())
	for len(sp.tags) < len(divs) {
		sp.tags = append(sp.tags, new(byte))
	}
	minRect := layouts.Rect{W: float64(gtx.Dp(minChartW)), H: float64(gtx.Dp(minChartH))}
	for i, d := range divs {
		tag := sp.tags[i]
		for {
			ev, ok := gtx.Event(pointer.Filter{Target: tag, Kinds: pointer.Press | pointer.Drag | pointer.Release | pointer.Cancel})
			if !ok {
				break
			}
			e, ok := ev.(pointer.Event)
			if !ok {
				continue
			}
			switch e.Kind {
			case pointer.Press:
				if !e.Buttons.Contain(pointer.ButtonPrimary) {
					continue
				}
				if gtx.Now.Sub(sp.lastPress) < doubleClick && sp.lastAt == i {
					sp.lastPress, sp.dragging = time.Time{}, false
					s.resetSplits()
					continue
				}
				sp.lastPress, sp.lastAt = gtx.Now, i
				sp.dragging, sp.div, sp.from = true, d, e.Position
				sp.base = s.grid.Grid.Weights(s.grid.Splits)
				sp.live = slices.Clone(sp.base)
				sp.with = nil
				if e.Modifiers.Contain(key.ModShift) {
					sp.with = inLine(divs, d)
				}
			case pointer.Drag:
				if !sp.dragging {
					continue
				}
				delta := float64(e.Position.Y - sp.from.Y)
				if sp.div.Cols {
					delta = float64(e.Position.X - sp.from.X)
				}
				live := sp.base
				for _, x := range append([]layouts.Divider{sp.div}, sp.with...) {
					live = s.grid.Grid.Drag(gridBox(r), gap, live, x, delta, minRect)
				}
				sp.live = live
			case pointer.Release:
				if sp.dragging {
					sp.dragging = false
					if !slices.Equal(sp.live, sp.base) {
						s.writeSplits(sp.live)
						sp.lastPress = time.Time{} // a drag is no first click of a double click
					}
				}
			case pointer.Cancel:
				sp.dragging = false
			}
		}
		hit := image.Rectangle{
			Min: image.Pt(int(math.Round(d.Rect.X)), int(math.Round(d.Rect.Y))),
			Max: image.Pt(int(math.Round(d.Rect.X+d.Rect.W)), int(math.Round(d.Rect.Y+d.Rect.H))),
		}
		cursor := pointer.CursorRowResize
		if extra := gtx.Dp(splitterHit) - int(gap); d.Cols {
			hit.Min.X, hit.Max.X = hit.Min.X-extra/2, hit.Max.X+extra-extra/2
			cursor = pointer.CursorColResize
		} else {
			hit.Min.Y, hit.Max.Y = hit.Min.Y-extra/2, hit.Max.Y+extra-extra/2
		}
		area := clip.Rect(hit).Push(gtx.Ops)
		cursor.Add(gtx.Ops)
		event.Op(gtx.Ops, tag)
		area.Pop()
	}
}

// inLine is the dividers other than d that are in line with it: of the same direction, at the same place
// across it. A grid of two rows of two columns has its two column dividers in line.
func inLine(divs []layouts.Divider, d layouts.Divider) []layouts.Divider {
	var out []layouts.Divider
	for _, x := range divs {
		if x == d || x.Cols != d.Cols {
			continue
		}
		if d.Cols && math.Abs(x.Rect.X-d.Rect.X) < 1 || !d.Cols && math.Abs(x.Rect.Y-d.Rect.Y) < 1 {
			out = append(out, x)
		}
	}
	return out
}

// writeSplits writes the layout's splits in one update: a splitter's release.
func (s *Shell) writeSplits(splits []float64) {
	now := s.cfg.Now()
	s.update(func(st *state.State) {
		s.boundOrDropped(layouts.Edit(st, s.layoutID, now, func(l *state.Layout) { l.Splits = slices.Clone(splits) }))
	})
}

// resetSplits takes the layout's splits away in one update, so that the grid is equal again: "Reset layout
// grid", a double click on a splitter (31.7). A grid without splits writes nothing.
func (s *Shell) resetSplits() {
	if s.grid.Splits == nil {
		return
	}
	now := s.cfg.Now()
	s.update(func(st *state.State) {
		s.boundOrDropped(layouts.Edit(st, s.layoutID, now, func(l *state.Layout) { l.Splits = nil }))
	})
}

// toggleMaximize fills the grid's place with sl's chart, or brings the grid back when sl is the one maximized
// (⌥↵, ⌥ + click; 31.7). The others aren't laid out and keep their state; their live bars wait. It isn't
// saved (decision 23). The maximized chart is made active.
func (s *Shell) toggleMaximize(sl *slot) {
	if len(s.slots) < 2 {
		return
	}
	if s.maximized == sl {
		s.setMaximized(nil)
		return
	}
	s.setMaximized(sl)
	s.activate(sl)
}

// setMaximized makes sl the maximized chart, nil for none. The charts it hides ask for no frames for their
// live bars; those shown again get a frame for what came meanwhile.
func (s *Shell) setMaximized(sl *slot) {
	s.maximized = sl
	for _, x := range s.slots {
		quiet := sl != nil && x != sl
		if x.live.quiet.Swap(quiet) && !quiet {
			s.cfg.Wake()
		}
	}
}

// stepActive makes the next chart in grid order active, or the previous one when back, around from the last
// to the first: Tab and ⇧Tab (31.7).
func (s *Shell) stepActive(back bool) {
	n := len(s.slots)
	if n < 2 {
		return
	}
	i := (s.active + 1) % n
	if back {
		i = (s.active + n - 1) % n
	}
	if s.maximized != nil {
		s.setMaximized(s.slots[i])
	}
	s.activate(s.slots[i])
}

// initGridKeys adds the grid's keys: ⌥↵ toggles maximize of the active chart, Tab and ⇧Tab go through the
// charts. They are read only while the grid has several charts, so that Tab goes through the header's
// buttons in a window of one.
func (s *Shell) initGridKeys() {
	several := func() bool { return len(s.slots) > 1 }
	s.addBinding(binding{Name: key.NameReturn, Mods: key.ModAlt, Web: true, When: several, Do: func() { s.toggleMaximize(s.cur()) }})
	s.addBinding(binding{Name: key.NameTab, Web: true, When: several, Do: func() { s.stepActive(false) }})
	s.addBinding(binding{Name: key.NameTab, Mods: key.ModShift, Web: true, When: several, Do: func() { s.stepActive(true) }})
}
