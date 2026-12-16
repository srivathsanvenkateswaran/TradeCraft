package chart

import (
	"image"
	"image/color"
	"strings"

	"gioui.org/f32"
	"gioui.org/io/event"
	"gioui.org/io/pointer"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
)

// LegendAct is what a click in the legend asks for.
type LegendAct uint8

const (
	// ActTitle is a click on the symbol in the legend's first row.
	ActTitle LegendAct = iota
	// ActHide is the first button of an indicator's row, or of the volume's: Hide, or Show for a hidden
	// indicator.
	ActHide
	ActSettings
	ActRemove
	// ActCollapse is the button under the price pane's rows that hides them and shows them again.
	ActCollapse
	// ActMore is a compare row's last button, More, for its menu.
	ActMore
	// ActSync is the status line's sync icon, which opens the list of sync tags (H5). It shows while SyncIcon is set.
	ActSync
	// ActExtra is a mark or a button that an owner put in the symbol's row (SetLegendExtras). Its clicks are
	// reported by LegendExtraEvents, not LegendEvents; LegendHover and LegendTip tell of it as of the others.
	ActExtra

	// actRow is an indicator's row outside its buttons, which a click does nothing on.
	actRow LegendAct = 255
	// actFold is the chip for the rows that don't fit, and the button that closes them again. The chart does it
	// itself and reports nothing.
	actFold LegendAct = 254
)

// LegendEvent is a click in the legend. The chart only reports it: the app hides or removes the
// indicator, opens its settings, or sets LegendCollapsed.
type LegendEvent struct {
	Act   LegendAct
	Study string // the study's ID, or LegendVolume; "" for ActTitle, ActCollapse and a compare's row
	// Compare is the symbol of the compare whose row's button it is: Hide, Settings, Remove or More.
	Compare string
}

// legendTarget is a part of the legend that takes the pointer: the title, an indicator's row or one of
// its buttons, or the collapse button. The zero value is none.
type legendTarget struct {
	act   LegendAct
	study string
	ok    bool
}

// legendHit is where a target was drawn, in the chart's local device pixels.
type legendHit struct {
	legendTarget
	r image.Rectangle
}

// legendState is the legend's recording and what the pointer does on it.
type legendState struct {
	tag byte // its address is the input tag of the legend's rows and buttons

	// hits are the targets of the legend as it was last drawn, a row before its buttons.
	hits []legendHit
	// The pointer, while it is on one of them, and what it was pressed on.
	pos          f32.Point
	inside       bool
	hover, press legendTarget
	events       []LegendEvent

	ops    op.Ops // the recording (see Chart.legend)
	call   op.CallOp
	key    legendKey
	notes  []string
	ok     bool
	folded int // how many rows the collapse button hides, as it was last drawn
	builds int // how often it was made, for tests
	// fold is which rows of the price pane show where they don't all fit: 0 for the first, and otherwise one more
	// than the index of the row that the opened legend starts with; foldNext is what a click on the chip makes it.
	fold, foldNext int
	fills          []legendFill // under a compare's row and a button, as last drawn, for tests
	texts          []drawnText  // its texts, as last drawn, for tests
	scratch        op.Ops       // for measuring
}

// drawnText is a text the legend drew, and where.
type drawnText struct {
	r image.Rectangle
	s string
}

// legendFill is a fill the legend drew.
type legendFill struct {
	r   image.Rectangle
	col color.NRGBA
}

// drew notes that a text was drawn at p.
func (l *legendState) drew(t piece, p image.Point) {
	l.texts = append(l.texts, drawnText{image.Rectangle{Min: p, Max: p.Add(t.size)}, t.text})
}

// hit notes that t was drawn in r, the part of it that shows.
func (l *legendState) hit(t legendTarget, r image.Rectangle) {
	if !r.Empty() {
		l.hits = append(l.hits, legendHit{t, r})
	}
}

// retarget sets hover to what the pointer is on in the legend as it was last drawn, and says whether that
// is something else than before.
func (l *legendState) retarget() bool {
	t := legendTarget{}
	if h, ok := l.at(l.pos); ok && l.inside {
		t = h.legendTarget
	}
	changed := t != l.hover
	l.hover = t
	return changed
}

// at is the target at p: the last one drawn there, which is a button rather than the row it is on.
func (l *legendState) at(p f32.Point) (legendHit, bool) {
	pt := image.Pt(int(p.X), int(p.Y))
	for i := len(l.hits) - 1; i >= 0; i-- {
		if pt.In(l.hits[i].r) {
			return l.hits[i], true
		}
	}
	return legendHit{}, false
}

// LegendEvents is what was clicked in the legend since the last call. The slice is the chart's and is
// used again by the next call.
func (c *Chart) LegendEvents() []LegendEvent {
	ev := c.leg.events
	c.leg.events = c.leg.events[:0]
	return ev
}

// LegendHover is the legend button under the pointer, for the app's tooltip, with where it is in the
// chart's local device pixels. LegendTip has the tooltip's words.
func (c *Chart) LegendHover() (act LegendAct, r image.Rectangle, ok bool) {
	l := &c.leg
	if !l.hover.ok || l.hover.act == ActTitle || l.hover.act == actRow || l.hover.act == actFold {
		return 0, image.Rectangle{}, false
	}
	for _, h := range l.hits {
		if h.legendTarget == l.hover {
			return h.act, c.outRect(h.r), true
		}
	}
	return 0, image.Rectangle{}, false
}

// LegendTip is the name of the button that LegendHover reports, as TradingView's tooltips have them,
// or "" without one.
func (c *Chart) LegendTip() string {
	act, _, ok := c.LegendHover()
	if !ok {
		return ""
	}
	switch act {
	case ActHide:
		if c.leg.hover.study == LegendVolume && !c.ShowVolume {
			return "Show"
		}
		if k := c.compareOf(c.leg.hover.study); k >= 0 && c.compares[k].Hidden {
			return "Show"
		}
		for i := range c.studies {
			if c.studies[i].ID == c.leg.hover.study && c.studies[i].Hidden {
				return "Show"
			}
		}
		return "Hide"
	case ActSettings:
		return "Settings"
	case ActRemove:
		return "Remove"
	case ActMore:
		return "More"
	case ActSync:
		return "Sync charts"
	case ActExtra:
		return c.extraTip(c.leg.hover.study)
	case ActCollapse:
		// TradingView's says "indicator" for one row and "indicators" for more.
		tip := "Hide indicator"
		if c.LegendCollapsed {
			tip = "Show indicator"
		}
		if c.leg.folded > 1 {
			tip += "s"
		}
		return tip + " legend"
	}
	return ""
}

// addLegendInput registers the legend's rows and buttons as they were last drawn. They are on top of the
// chart's own area and not inside it, so the plot gets nothing of the pointer while it is on one: the
// crosshair goes, as on TradingView. Beside them the plot has the pointer as it has without a legend.
func (c *Chart) addLegendInput(gtx layout.Context) {
	for _, h := range c.leg.hits {
		a := clip.Rect(h.r).Push(gtx.Ops)
		event.Op(gtx.Ops, &c.leg.tag)
		if h.act == ActExtra {
			pointer.CursorPointer.Add(gtx.Ops)
		} else {
			pointer.CursorDefault.Add(gtx.Ops)
		}
		a.Pop()
	}
}

// handleLegend applies this frame's events on the legend: it notes what the pointer is on, and reports a
// press and release on the same button, or on the title, as a LegendEvent. Scrolling there zooms and pans
// the chart as it does on the plot.
func (c *Chart) handleLegend(gtx layout.Context) {
	l := &c.leg
	for {
		ev, ok := gtx.Event(pointer.Filter{
			Target:  &l.tag,
			Kinds:   pointer.Press | pointer.Drag | pointer.Release | pointer.Cancel | pointer.Move | pointer.Enter | pointer.Leave | pointer.Scroll,
			ScrollX: pointer.ScrollRange{Min: -1 << 20, Max: 1 << 20},
			ScrollY: pointer.ScrollRange{Min: -1 << 20, Max: 1 << 20},
		})
		if !ok {
			break
		}
		e, ok := ev.(pointer.Event)
		if !ok {
			continue
		}
		c.noteButtons(e)
		switch e.Kind {
		case pointer.Leave:
			// While a button is held the pointer stays on it for the legend, as it does for the plot
			// that is dragged.
			if !l.press.ok {
				l.inside = false
			}
		case pointer.Drag:
			if !l.press.ok {
				l.pos, l.inside = e.Position, true
			}
		case pointer.Cancel:
			l.inside, l.press = false, legendTarget{}
		case pointer.Press:
			l.pos, l.inside = e.Position, true
			if h, ok := l.at(e.Position); ok && startsDrag(e) {
				l.press = h.legendTarget
				c.pressTaken = true
			}
		case pointer.Release:
			h, ok := l.at(e.Position)
			switch {
			case !ok || !l.press.ok || h.legendTarget != l.press || l.press.act == actRow:
			case l.press.act == actFold:
				l.fold = l.foldNext
			case l.press.act == ActExtra:
				c.extras.events = append(c.extras.events, strings.TrimPrefix(l.press.study, extraPrefix))
			default:
				ev := LegendEvent{Act: l.press.act, Study: l.press.study}
				if sym, ok := strings.CutPrefix(ev.Study, comparePrefix); ok {
					ev.Study, ev.Compare = "", sym
				}
				l.events = append(l.events, ev)
			}
			l.pos, l.inside, l.press = e.Position, ok, legendTarget{}
		case pointer.Scroll:
			l.pos, l.inside = e.Position, true
			c.scroll(e, float64(gtx.Metric.PxPerDp))
		default:
			l.pos, l.inside = e.Position, true
		}
	}
	l.retarget()
}
