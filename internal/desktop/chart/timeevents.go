package chart

import (
	"image"
	"image/color"
	"slices"
	"strconv"

	"gioui.org/f32"
	"gioui.org/font"
	"gioui.org/io/pointer"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
	"gioui.org/unit"
)

// TimeEvent is an event on the time scale: earnings, a dividend, a split, an economic release or news, at a
// bar's time. ID is its owner's name for it. Kind says which mark it has ("earnings" a hexagon, "dividend" and
// "split" the wide ring, any other the thin ring), Letter what the mark shows, and Title and Detail what its
// card says; the card is the app's, which a click on the mark asks for (TimeEventClicked). Line, with an alpha,
// is a vertical line through the panes at the event's bar: an economic event's break.
type TimeEvent struct {
	ID                          string
	Time                        int64
	Kind, Letter, Title, Detail string
	Color                       color.NRGBA
	Line                        color.NRGBA
	// Day is an event with a date and no time (earnings, a dividend's ex-date, a split): Time is the date's
	// 00:00 UTC. On an intraday chart its mark is on the first bar of that date on the axis, not the bar
	// before it.
	Day bool
}

// The marks' lengths in dp, as tradingview.com draws them (measurements 32.7): centred 12.5 above the time
// scale's top; earnings a hexagon about 24 × 26 in the pane's colour, stroked 1.5; dividends a ring of radius
// 9.5 and 2 on a disc of 11.5; news a ring of 9.8 and 1.5 on a disc of 10.5. Splits have the dividends' ring and
// economic events the news' (P: neither was seen), and so has the mark of several events, with their count (P).
const (
	eventRise    = 12.5
	eventHexW    = 24.0
	eventHexH    = 26.0
	eventHexLine = 1.5
	eventStack   = 24.0 // marks closer than this are one (P)
)

// eventShape is a mark's outline.
type eventShape uint8

const (
	eventRing eventShape = iota
	eventHexagon
)

// drawnEvent is a mark as the last frame drew it: the events it stands for, in their order.
type drawnEvent struct {
	ids                []string
	evs                []TimeEvent
	shape              eventShape
	ring, stroke, disc float64 // dp; a hexagon has only the stroke
	letter             string
	col                color.NRGBA
	centre             f32.Point       // device px
	box                image.Rectangle // device px
}

// timeEventState is the chart's time events.
type timeEventState struct {
	events []TimeEvent // in time order
	shown  []TimeEvent // see shownTimeEvents
	drawn  []drawnEvent
	lines  []image.Rectangle // the events' lines as the last frame drew them
	// pressed is the first id of the mark a press is on, and clicked the mark a click was on, until it is asked for.
	pressed    string
	hasPress   bool
	clicked    drawnEvent
	hasClicked bool
}

// SetTimeEvents replaces the chart's time events.
func (c *Chart) SetTimeEvents(ev []TimeEvent) {
	ev = slices.Clone(ev)
	slices.SortStableFunc(ev, func(a, b TimeEvent) int { return int(a.Time - b.Time) })
	c.timeEvents.events = ev
}

// TimeEvents is the chart's time events that can be shown, in time order: in a replay, those up to the cut.
func (c *Chart) TimeEvents() []TimeEvent { return slices.Clone(c.shownTimeEvents()) }

// TimeEventHover is the time event under the pointer, the first of its mark's, with where the mark is in the
// chart's local device pixels. A hover shows nothing on tradingview.com (32.7); the app may give the mark a
// tooltip.
func (c *Chart) TimeEventHover() (TimeEvent, image.Rectangle, bool) {
	if d, ok := c.timeEventAt(c.hover); ok && c.hovering {
		return d.evs[0], d.box, true
	}
	return TimeEvent{}, image.Rectangle{}, false
}

// TimeEventClicked is the events of the mark that was clicked, once, in their order, with where the mark is in
// the chart's local device pixels: the app opens their card there.
func (c *Chart) TimeEventClicked() (events []TimeEvent, at image.Rectangle, ok bool) {
	s := &c.timeEvents
	if !s.hasClicked {
		return nil, image.Rectangle{}, false
	}
	s.hasClicked = false
	return slices.Clone(s.clicked.evs), s.clicked.box, true
}

// shownTimeEvents is the time events that can be shown: in a replay, those up to the cut.
func (c *Chart) shownTimeEvents() []TimeEvent {
	s := &c.timeEvents
	s.shown = s.shown[:0]
	for _, e := range s.events {
		if !c.afterCut(e.Time) {
			s.shown = append(s.shown, e)
		}
	}
	return s.shown
}

// timeEventAt is the mark at pos.
func (c *Chart) timeEventAt(pos f32.Point) (*drawnEvent, bool) {
	pt := image.Pt(int(pos.X), int(pos.Y))
	for i := range c.timeEvents.drawn {
		if d := &c.timeEvents.drawn[i]; pt.In(d.box) {
			return d, true
		}
	}
	return nil, false
}

// timeEventPress takes a press at pos on a mark, timeEventRelease ends it, as a click when it is let go on the
// mark, and timeEventCancel forgets it. Each says whether a mark had the press.
func (c *Chart) timeEventPress(pos f32.Point) bool {
	d, ok := c.timeEventAt(pos)
	if !ok || !c.linesTakePointer() {
		return false
	}
	c.timeEvents.pressed, c.timeEvents.hasPress = d.ids[0], true
	return true
}

func (c *Chart) timeEventRelease(pos f32.Point) bool {
	s := &c.timeEvents
	if !s.hasPress {
		return false
	}
	s.hasPress = false
	if d, ok := c.timeEventAt(pos); ok && d.ids[0] == s.pressed {
		s.clicked, s.hasClicked = *d, true
		s.clicked.evs = slices.Clone(d.evs)
	}
	return true
}

func (c *Chart) timeEventCancel() { c.timeEvents.hasPress = false }

// addTimeEventInput gives the marks the hand over the plot's own cursor.
func (c *Chart) addTimeEventInput(gtx layout.Context) {
	if !c.linesTakePointer() {
		return
	}
	for i := range c.timeEvents.drawn {
		a := clip.Rect(c.timeEvents.drawn[i].box).Push(gtx.Ops)
		pointer.CursorPointer.Add(gtx.Ops)
		a.Pop()
	}
}

// drawTimeEvents draws the events' lines and marks over the body, in every frame: a mark on its event's bar,
// which can be a bar to come, and one mark for the events whose bars are closer than a mark is wide.
func (c *Chart) drawTimeEvents(gtx layout.Context, f *frame) {
	s := &c.timeEvents
	s.drawn, s.lines = s.drawn[:0], s.lines[:0]
	if len(s.events) == 0 || len(c.disp.bars) == 0 {
		return
	}
	ops := gtx.Ops
	lw := f.lineWidth()
	cy := float32(float64(f.bottom()) - eventRise*f.ratio)
	lastLine := -1
	for _, e := range c.shownTimeEvents() {
		bar := c.eventBar(e)
		if bar < 0 {
			continue
		}
		x := f.px(f.view.X(float64(bar)))
		if x < f.plot.Min.X || x >= f.plot.Max.X {
			continue
		}
		if e.Line.A != 0 && x != lastLine {
			lastLine = x
			r := image.Rect(x-lw/2, 0, x-lw/2+lw, f.bottom())
			paint.FillShape(ops, e.Line, clip.Rect(r).Op())
			s.lines = append(s.lines, r)
		}
		if n := len(s.drawn); n > 0 && float64(x)-float64(s.drawn[n-1].centre.X) < eventStack*f.ratio {
			d := &s.drawn[n-1]
			d.ids, d.evs = append(d.ids, e.ID), append(d.evs, e)
			d.letter = strconv.Itoa(len(d.ids))
			continue
		}
		d := drawnEvent{ids: []string{e.ID}, evs: []TimeEvent{e}, letter: e.Letter, col: c.markColor(e.Color), centre: f32.Pt(float32(x), cy)}
		w, h := 0.0, 0.0
		switch e.Kind {
		case "earnings":
			d.shape, d.stroke = eventHexagon, eventHexLine
			w, h = eventHexW, eventHexH
		case "dividend", "split":
			d.ring, d.stroke, d.disc = 9.5, 2, 11.5
		default:
			d.ring, d.stroke, d.disc = 9.8, 1.5, 10.5
		}
		if d.shape == eventRing {
			w, h = 2*d.disc, 2*d.disc
		}
		size := image.Pt(f.px(w), f.px(h))
		d.box.Min = image.Pt(x-size.X/2, int(cy)-size.Y/2)
		d.box.Max = d.box.Min.Add(size)
		s.drawn = append(s.drawn, d)
	}
	r := float32(f.ratio)
	for i := range s.drawn {
		d := &s.drawn[i]
		var outline clip.PathSpec
		var p clip.Path
		p.Begin(ops)
		if d.shape == eventHexagon {
			hw, hh := float32(eventHexW/2)*r, float32(eventHexH/2)*r
			pts := [6]f32.Point{{Y: -hh}, {X: hw, Y: -hh / 2}, {X: hw, Y: hh / 2}, {Y: hh}, {X: -hw, Y: hh / 2}, {X: -hw, Y: -hh / 2}}
			for k := range pts {
				pts[k] = pts[k].Add(d.centre)
			}
			addPolygon(&p, pts[:])
			p.Close()
			outline = p.End()
			paint.FillShape(ops, c.Theme.Bg, clip.Outline{Path: outline}.Op())
		} else {
			circle(&p, d.centre, float32(d.disc)*r)
			paint.FillShape(ops, c.Theme.Bg, clip.Outline{Path: p.End()}.Op())
			var ring clip.Path
			ring.Begin(ops)
			circle(&ring, d.centre, float32(d.ring)*r)
			outline = ring.End()
		}
		paint.FillShape(ops, d.col, clip.Stroke{Path: outline, Width: float32(d.stroke) * r}.Op())
		size := unit.Sp(11)
		if len(d.letter) > 1 {
			size = 9
		}
		rec := op.Record(ops)
		dims := c.label(gtx, ops, d.letter, size, d.col, font.Bold)
		call := rec.Stop()
		drawAt(ops, call, image.Pt(int(d.centre.X)-dims.Size.X/2, int(d.centre.Y)-dims.Size.Y/2))
	}
}

// eventBar is the bar of e's mark: the bar at or before its time; for a day's event on an intraday chart the
// first bar of its date on the axis. The display's times are the axis's clock (Data.Shift), on which the
// date's 00:00 is e.Time itself, so that is a bar of that date in every zone. A date after the last bar is on
// the bar to come that its 00:00 falls in, or the one after it.
func (c *Chart) eventBar(e TimeEvent) int {
	if !e.Day || c.data == nil || c.tf.Seconds <= 0 || c.tf.Seconds >= 86400 {
		return c.barAt(e.Time)
	}
	times := c.disp.times
	if i, _ := slices.BinarySearch(times, e.Time); i < len(times) {
		return i
	}
	i := c.barAt(e.Time - c.data.Shift)
	if i >= len(times) && i-len(times) < len(c.future) && c.timeAt(i) < e.Time {
		i++
	}
	return i
}
