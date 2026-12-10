package chart

import (
	"image"
	"image/color"
	"slices"

	"gioui.org/f32"
	"gioui.org/io/event"
	"gioui.org/io/pointer"
	"gioui.org/layout"
	"gioui.org/op/clip"
	"gioui.org/op/paint"

	"tradecraft/internal/desktop/chart/scale"
	"tradecraft/internal/desktop/theme"
)

// The lines between the panes and the indicator panes' axes (measurements 30.7). A line's hit strip is 7 dp, 3
// above it and 3 below, with the row-resize pointer, filled rgba(68, 138, 255, 0.2) under the pointer; a drag
// moves the two panes beside it with the pointer, each stopping at paneMin, and is one undo entry. A pane's axis
// has the ns-resize pointer; a drag stretches that pane's range about its middle by 24.10's rule with the pane's
// height and turns its fit off, a double click fits it again, and each is an undo entry "scale price". A double
// click on a line wasn't measured: it does nothing (P).

// sepPad is how far the hit strip reaches above and below the line, in dp.
const sepPad = 3.0

// sepHover is the strip under the pointer: rgba(68, 138, 255, 0.2) (30.7).
var sepHover = theme.RGBA(68, 138, 255, 0.2)

// sepState is the lines' hit strips as they were drawn last and a drag of one.
type sepState struct {
	tag    byte
	strips []image.Rectangle // in the chart's local device pixels, one above each indicator pane
	drag   sepDrag
	// What the last frame filled, for tests.
	fill      image.Rectangle
	fillColor color.NRGBA
}

// sepDrag is a press on the line above indicator pane k.
type sepDrag struct {
	on     bool
	k      int
	id     pointer.ID
	from   float32 // the press's row
	hs     []int   // the heights then, the price pane's first
	moved  bool
	before ScaleState
}

// sepAt is the line whose strip is at pos, as the strips were drawn last.
func (c *Chart) sepAt(pos f32.Point) (int, bool) {
	p := image.Pt(int(pos.X), int(pos.Y))
	for k, r := range c.sep.strips {
		if p.In(r) {
			return k, true
		}
	}
	return 0, false
}

// placeSeparators puts the strips where f has the lines, and fills the one under the pointer or being dragged.
func (c *Chart) placeSeparators(gtx layout.Context, f *frame) {
	s := &c.sep
	s.strips = s.strips[:0]
	pad := f.px(sepPad)
	for _, r := range f.separators(c.batch.separators[:0]) {
		s.strips = append(s.strips, image.Rect(0, r.y0-pad, f.size.X, r.y1+pad))
	}
	s.fill, s.fillColor = image.Rectangle{}, sepHover
	k, ok := c.sepAt(c.hover)
	if s.drag.on {
		k, ok = s.drag.k, true
	} else if !c.hovering || c.dragging || c.drawIn.drag.on {
		ok = false
	}
	if ok && k < len(s.strips) {
		s.fill = s.strips[k]
		paint.FillShape(gtx.Ops, theme.ForLinearBlend(sepHover, c.Theme.Bg), clip.Rect(s.fill).Op())
	}
}

// addSeparatorInput registers the strips over the panes, with the row-resize pointer.
func (c *Chart) addSeparatorInput(gtx layout.Context) {
	for _, r := range c.sep.strips {
		a := clip.Rect(r).Push(gtx.Ops)
		event.Op(gtx.Ops, &c.sep.tag)
		pointer.CursorRowResize.Add(gtx.Ops)
		a.Pop()
	}
}

// handleSeparators reads the strips' events: a drag of a line moves the panes on either side of it.
func (c *Chart) handleSeparators(gtx layout.Context) {
	s := &c.sep
	for {
		ev, ok := gtx.Event(pointer.Filter{Target: &s.tag, Kinds: pointer.Press | pointer.Drag | pointer.Release | pointer.Cancel})
		if !ok {
			return
		}
		e, ok := ev.(pointer.Event)
		if !ok {
			continue
		}
		c.noteButtons(e)
		switch e.Kind {
		case pointer.Press:
			k, on := c.sepAt(e.Position)
			// A right click or a Mac's Ctrl-click on the line moves nothing. TradingView's menu there, if it has
			// one, wasn't measured (P).
			if !on || c.asksForMenu(e) || !startsDrag(e) || s.drag.on || len(c.paneHs) < k+2 {
				continue
			}
			s.drag = sepDrag{on: true, k: k, id: e.PointerID, from: e.Position.Y, hs: slices.Clone(c.paneHs), before: c.Scales()}
		case pointer.Drag:
			if s.drag.on && e.PointerID == s.drag.id {
				c.dragSeparator(e.Position.Y)
			}
		case pointer.Release:
			if !s.drag.on || e.PointerID != s.drag.id {
				continue
			}
			d := s.drag
			s.drag = sepDrag{}
			if after := c.Scales(); d.moved && !after.Same(d.before) {
				c.emit(DrawingEvent{Act: ScaleDragged, ScalesBefore: d.before, ScalesAfter: after})
			}
		case pointer.Cancel:
			// The drag ends where it is, as an axis's does, and is an undo entry as at a release.
			d := s.drag
			s.drag = sepDrag{}
			if after := c.Scales(); d.on && d.moved && !after.Same(d.before) {
				c.emit(DrawingEvent{Act: ScaleDragged, ScalesBefore: d.before, ScalesAfter: after})
			}
		}
	}
}

// dragSeparator puts the line being dragged at row y: the panes above and below it share their height as the
// pointer says, each at least paneMin, and the others keep theirs.
func (c *Chart) dragSeparator(y float32) {
	d := &c.sep.drag
	k := d.k
	least := c.last.px(paneMin)
	a, b := d.hs[k], d.hs[k+1]
	ha := max(min(a+int(y-d.from), a+b-least), least)
	w := make([]float64, len(d.hs))
	for i, h := range d.hs {
		w[i] = float64(h)
	}
	w[k], w[k+1] = float64(ha), float64(a+b-ha)
	if !slices.Equal(w, c.paneW) {
		d.moved = true
		c.paneW, c.paneWOwn = w, c.paneOwners()
		c.modes.ver++
	}
}

// paneAxisState is a press on an indicator pane's axis and what it has become.
type paneAxisState struct {
	tag    byte
	on     bool
	owner  string
	k      int // the pane in the frame's list
	id     pointer.ID
	start  f32.Point
	moved  bool
	from   scale.Range // the range the drag started from
	double bool        // the second press of a double click
	before ScaleState
	last   axisPress // the last press that a double click can start with
}

// addPaneAxisInput registers the indicator panes' parts of the price axis, with the ns-resize pointer. The A and
// L buttons are above them.
func (c *Chart) addPaneAxisInput(gtx layout.Context) {
	f := &c.last
	for k := range f.panes {
		a := clip.Rect(f.paneAxis(k)).Push(gtx.Ops)
		event.Op(gtx.Ops, &c.pAxis.tag)
		pointer.CursorNorthSouthResize.Add(gtx.Ops)
		a.Pop()
	}
}

// paneAxisAt is the indicator pane whose part of the price axis is at pos.
func (c *Chart) paneAxisAt(pos f32.Point) (int, bool) {
	f := &c.last
	p := image.Pt(int(pos.X), int(pos.Y))
	for k := range f.panes {
		if p.In(f.paneAxis(k)) {
			return k, true
		}
	}
	return 0, false
}

// handlePaneAxes reads the events of the indicator panes' axes.
func (c *Chart) handlePaneAxes(gtx layout.Context) {
	a := &c.pAxis
	for {
		ev, ok := gtx.Event(pointer.Filter{Target: &a.tag, Kinds: pointer.Press | pointer.Drag | pointer.Release | pointer.Cancel})
		if !ok {
			return
		}
		e, ok := ev.(pointer.Event)
		if !ok {
			continue
		}
		c.noteButtons(e)
		switch e.Kind {
		case pointer.Press:
			c.otherFingerDown(e)
			k, on := c.paneAxisAt(e.Position)
			if on && c.asksForMenu(e) && !a.on {
				// That pane's scale menu: a right click, or a Mac's Ctrl-click, which stretches nothing.
				c.emit(DrawingEvent{Act: PriceAxisMenu, Pane: k + 1, At: image.Pt(int(e.Position.X), int(e.Position.Y))})
				continue
			}
			if !on || !startsDrag(e) || a.on {
				continue
			}
			slop := float64(clickSlop)
			if e.Source == pointer.Touch {
				slop = tapSlop
			}
			p := a.last
			double := p.axis == &a.tag && e.Time-p.at <= doubleClick && c.within(p.pos, e.Position, slop)
			a.last = axisPress{&a.tag, e.Time, e.Position}
			if double {
				a.last = axisPress{}
			}
			owner := c.last.panes[k].owner
			*a = paneAxisState{tag: a.tag, on: true, owner: owner, k: k, id: e.PointerID, start: e.Position, double: double, before: c.Scales(), last: a.last}
		case pointer.Drag:
			if a.on && e.PointerID == a.id {
				c.dragPaneAxis(e.Position)
			}
		case pointer.Release:
			if !a.on || e.PointerID != a.id {
				continue
			}
			a.on = false
			if a.double && !a.moved {
				c.fitPane(a.owner)
			}
			if after := c.Scales(); !after.Same(a.before) {
				c.emit(DrawingEvent{Act: ScaleDragged, Label: "scale price", ScalesBefore: a.before, ScalesAfter: after})
			}
		case pointer.Cancel:
			// The drag ends where it is, as the price axis's does, and is an undo entry as at a release.
			if after := c.Scales(); a.on && a.moved && !after.Same(a.before) {
				c.emit(DrawingEvent{Act: ScaleDragged, Label: "scale price", ScalesBefore: a.before, ScalesAfter: after})
			}
			a.on = false
		}
	}
}

// dragPaneAxis stretches the pressed pane's range for the pointer at pos, from the range it had at the press:
// 24.10's rule with the pane's height, about the range's middle. Its fit goes off.
func (c *Chart) dragPaneAxis(pos f32.Point) {
	a := &c.pAxis
	f := &c.last
	if a.k >= len(f.panes) || f.panes[a.k].owner != a.owner {
		return
	}
	p := &f.panes[a.k]
	if !a.moved {
		if c.isClick(a.start, pos) || p.empty {
			return
		}
		a.moved, a.last = true, axisPress{}
		a.from = p.ps.Range()
	}
	ps := c.paneScaleOf(a.owner)
	r, top := f.ratio, float64(p.rect.Min.Y)
	coeff := scale.PriceDragCoeff(p.h, (float64(a.start.Y)-top)/r, (float64(pos.Y)-top)/r)
	got := a.from.ScaleAroundCenter(coeff)
	ps.fixed, ps.manual, ps.manualLog = true, &got, p.ps.Conv.Log
	c.modes.ver++
}

// paneScaleOf is the scale settings of the pane with owner, made when it has none.
func (c *Chart) paneScaleOf(owner string) *paneScale {
	s := &c.modes
	if s.panes == nil {
		s.panes = make(map[string]*paneScale)
	}
	ps := s.panes[owner]
	if ps == nil {
		ps = &paneScale{}
		s.panes[owner] = ps
	}
	return ps
}

// fitPane lets the pane with owner fit its values again, in the mode it has.
func (c *Chart) fitPane(owner string) {
	ps := c.modes.panes[owner]
	if ps == nil {
		return
	}
	ps.fixed, ps.manual, ps.manualLog = false, nil, scale.LogFormula{}
	if *ps == (paneScale{}) {
		delete(c.modes.panes, owner)
	}
	c.modes.ver++
}
