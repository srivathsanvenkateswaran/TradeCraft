package chart

import (
	"image"
	"image/color"

	"gioui.org/f32"
	"gioui.org/font"
	"gioui.org/io/event"
	"gioui.org/io/pointer"
	"gioui.org/layout"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
	"gioui.org/unit"

	"tradecraft/internal/desktop/chart/scale"
	"tradecraft/internal/desktop/kept"
)

// ScaleAct is one of the two buttons at the foot of a pane's part of the price axis, as on
// tradingview.com: A, which fits the scale to what is in view, and L, the logarithmic scale.
type ScaleAct uint8

const (
	ScaleAuto ScaleAct = iota
	ScaleLog
)

// The buttons' lengths in dp, measured on tradingview.com's .price-axis__modeButtons (measurements file,
// section 9.3): a strip of the chart's background over the foot of the pane's part of the axis, with the
// two buttons about its middle.
const (
	scaleStripH  = 30.0
	scaleButtonW = 20.0
	scaleButtonH = 22.0
	scaleGap     = 4.0 // between the buttons, and under them
	scaleRadius  = 4.0
	scaleBorder  = 1.0
	scaleFont    = unit.Sp(14)
)

// scaleTarget is a button of a pane, numbered as frame.paneAt does. The zero value is none.
type scaleTarget struct {
	act  ScaleAct
	pane int
	ok   bool
}

// scaleHit is where a button was drawn, in the chart's local device pixels.
type scaleHit struct {
	scaleTarget
	r image.Rectangle
}

// paneScale is what an indicator pane's buttons have set for its scale. The zero value is a scale in
// prices that fits the values in view.
type paneScale struct {
	log   bool
	fixed bool // auto scale is off
	// manual is the range the scale keeps while fixed, in its units, with the log formula it was made
	// with. It is nil until a frame has a range to keep.
	manual    *scale.Range
	manualLog scale.LogFormula
}

// scaleState is the buttons as they were last drawn and what the pointer does on them.
type scaleState struct {
	tag    byte // its address is the buttons' input tag
	hits   []scaleHit
	press  scaleTarget
	events []ScaleAct
	// panes has the indicator panes' scales, without those that are as a new pane's, by the ID of the
	// pane's first study (paneFrame.owner): the panes' numbers move up when a pane above goes. A pane
	// whose first study has no ID, which the app's never are, goes by its number. ver goes up with every
	// change to one: the cached body depends on it.
	panes map[string]*paneScale
	ver   uint32
}

// ScaleButton is where the button act of pane is drawn, in the chart's local device pixels, while the
// pointer is on that pane's part of the price axis. pane is 0 for the price pane and k+1 for the k-th
// indicator pane from the top.
func (c *Chart) ScaleButton(pane int, act ScaleAct) (image.Rectangle, bool) {
	for _, h := range c.modes.hits {
		if h.pane == pane && h.act == act {
			return c.outRect(h.r), true
		}
	}
	return image.Rectangle{}, false
}

// ScaleOn is whether the button act of pane is drawn as on: auto scale, or the log scale.
func (c *Chart) ScaleOn(pane int, act ScaleAct) bool {
	if pane <= 0 {
		if act == ScaleLog {
			return c.mode == scale.Log
		}
		return c.auto
	}
	var ps paneScale
	if pane <= len(c.last.panes) {
		if p := c.modes.panes[c.last.panes[pane-1].owner]; p != nil {
			ps = *p
		}
	}
	if act == ScaleLog {
		return ps.log
	}
	return !ps.fixed
}

// ScaleHover is the button under the pointer, for the app's tooltip, with its pane and where it is.
func (c *Chart) ScaleHover() (act ScaleAct, pane int, r image.Rectangle, ok bool) {
	h, ok := c.scaleAt(c.hover)
	if !ok || !c.hovering {
		return 0, 0, image.Rectangle{}, false
	}
	return h.act, h.pane, c.outRect(h.r), true
}

// ScaleTip is the name of the button that ScaleHover reports, as tradingview.com's tooltips have them, or
// "" without one.
func (c *Chart) ScaleTip() string {
	act, _, _, ok := c.ScaleHover()
	switch {
	case !ok:
		return ""
	case act == ScaleLog:
		return "Logarithmic"
	}
	return "Auto (fits data to screen)"
}

// ScaleEvents is the clicks on the price pane's buttons since the last call, when Shortcuts is off: the
// app then does what they ask for, as it does for the keys. The slice is the chart's and is used again by
// the next call. The indicator panes' buttons are the chart's own business.
func (c *Chart) ScaleEvents() []ScaleAct {
	ev := c.modes.events
	c.modes.events = c.modes.events[:0]
	return ev
}

// ToggleAutoScale is what a click on the price pane's A does. In percent, where the scale fits whatever
// auto scale says, turning it on again goes back to prices, as measured on tradingview.com.
func (c *Chart) ToggleAutoScale() {
	if !c.auto && (c.mode == scale.Percent || c.mode == scale.Indexed) {
		c.SetMode(scale.Normal)
	}
	c.SetAutoScale(!c.auto)
}

// scaleAt is the button at p as the buttons were last drawn.
func (c *Chart) scaleAt(p f32.Point) (scaleHit, bool) {
	pt := image.Pt(int(p.X), int(p.Y))
	for _, h := range c.modes.hits {
		if pt.In(h.r) {
			return h, true
		}
	}
	return scaleHit{}, false
}

// scaleAxis is the pane whose part of the price axis the pointer is on, numbered as paneAt does, and
// that part. The buttons show there only, also while a pane is dragged to there.
func (c *Chart) scaleAxis(f *frame) (pane int, axis image.Rectangle, ok bool) {
	if !c.hovering || c.hover.X < float32(f.plot.Max.X) || c.hover.X >= float32(f.size.X) {
		return 0, image.Rectangle{}, false
	}
	switch pane = f.paneAt(c.hover.Y); {
	case pane < 0:
		return 0, image.Rectangle{}, false
	case pane == 0:
		axis = f.priceAxis()
	default:
		axis = f.paneAxis(pane - 1)
	}
	return pane, axis, true
}

// drawScaleButtons draws A and L at the foot of the part of the price axis the pointer is on, over what
// the axis has there, and notes where they are. A pane lower than the strip has none.
func (c *Chart) drawScaleButtons(gtx layout.Context, f *frame) {
	s := &c.modes
	s.hits = s.hits[:0]
	pane, axis, ok := c.scaleAxis(f)
	if !ok || axis.Dy() < f.px(scaleStripH) {
		return
	}
	defer clip.Rect(axis).Push(gtx.Ops).Pop()
	// tradingview.com's strip is 1 inside the axis at each side, where its axis has nothing. Here a label
	// starts at the axis' first pixel, so the fill is as wide as the axis.
	strip := image.Rect(axis.Min.X, axis.Max.Y-f.px(scaleStripH), axis.Max.X, axis.Max.Y)
	paint.FillShape(gtx.Ops, c.Theme.Bg, clip.Rect(strip).Op())
	mid := (axis.Min.X + axis.Max.X) / 2
	half, w, h := f.px(scaleGap/2), f.px(scaleButtonW), f.px(scaleButtonH)
	bottom := axis.Max.Y - f.px(scaleGap)
	s.hits = append(s.hits,
		scaleHit{scaleTarget{ScaleAuto, pane, true}, image.Rect(mid-half-w, bottom-h, mid-half, bottom)},
		scaleHit{scaleTarget{ScaleLog, pane, true}, image.Rect(mid+half, bottom-h, mid+half+w, bottom)})
	over, _ := c.scaleAt(c.hover)
	for _, b := range s.hits {
		label := "A"
		if b.act == ScaleLog {
			label = "L"
		}
		c.scaleButton(gtx, f, b.r, label, c.ScaleOn(pane, b.act), over.scaleTarget == b.scaleTarget, s.press == b.scaleTarget)
	}
}

// scaleButton draws one button in r: a letter in a box with a line around it, filled while it is on, under
// the pointer or pressed.
func (c *Chart) scaleButton(gtx layout.Context, f *frame, r image.Rectangle, label string, on, hover, pressed bool) {
	th := &c.Theme
	edge, fill, ink := th.ScaleButtonBorder, th.Bg, th.ScaleButtonText
	switch {
	case on && hover:
		edge, fill, ink = th.Tokens.PrimaryHover, th.Tokens.PrimaryHover, th.Tokens.ToggleOnText
	case on:
		edge, fill, ink = th.Tokens.ToggleOnBg, th.Tokens.ToggleOnBg, th.Tokens.ToggleOnText
	case hover && pressed:
		fill = th.LegendButtonDown
	case hover:
		fill = th.LegendButtonHover
	}
	rad, line := f.px(scaleRadius), f.px(scaleBorder)
	paint.FillShape(gtx.Ops, edge, kept.RRect(clip.UniformRRect(r, rad)))
	if fill != edge {
		paint.FillShape(gtx.Ops, fill, kept.RRect(clip.UniformRRect(r.Inset(line), max(0, rad-line))))
	}
	c.centred(gtx, r, label, ink)
}

// centred draws s in the buttons' size in the middle of r.
func (c *Chart) centred(gtx layout.Context, r image.Rectangle, s string, col color.NRGBA) {
	call, size := c.text(gtx, s, scaleFont, col, font.Normal)
	drawAt(gtx.Ops, call, image.Pt(r.Min.X+(r.Dx()-size.X)/2, r.Min.Y+(r.Dy()-size.Y)/2))
}

// addScaleInput registers the buttons as they were last drawn, inside the chart's own area and on top of
// the axis: the chart still has the pointer, so the buttons stay, and the axis gets nothing of a press on
// one. The strip beside the buttons is the axis', with its cursor and its drag, as on tradingview.com.
func (c *Chart) addScaleInput(gtx layout.Context) {
	for _, h := range c.modes.hits {
		a := clip.Rect(h.r).Push(gtx.Ops)
		event.Op(gtx.Ops, &c.modes.tag)
		pointer.CursorDefault.Add(gtx.Ops)
		a.Pop()
	}
}

// handleScale applies this frame's events on the buttons: a press and release on the same one is a click.
func (c *Chart) handleScale(gtx layout.Context) {
	s := &c.modes
	for {
		ev, ok := gtx.Event(pointer.Filter{Target: &s.tag, Kinds: pointer.Press | pointer.Release | pointer.Cancel})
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
			if h, ok := c.scaleAt(e.Position); ok && startsDrag(e) {
				s.press = h.scaleTarget
				c.pressTaken = true
			}
		case pointer.Release:
			h, ok := c.scaleAt(e.Position)
			if ok && s.press.ok && h.scaleTarget == s.press {
				c.clickScale(s.press)
			}
			s.press = scaleTarget{}
		case pointer.Cancel:
			s.press = scaleTarget{}
		}
	}
}

// clickScale does what a click on t asks for, or reports it to the app (see ScaleEvents).
func (c *Chart) clickScale(t scaleTarget) {
	switch {
	case t.pane > 0:
		if t.pane <= len(c.last.panes) {
			c.clickPaneScale(&c.last.panes[t.pane-1], t.act)
		}
	case !c.Shortcuts:
		c.modes.events = append(c.modes.events, t.act)
	case t.act == ScaleLog:
		c.ToggleMode(scale.Log)
	default:
		c.ToggleAutoScale()
	}
}

// TogglePaneScale is what a click on indicator pane k's A or L does, k numbered as ScaleButton's pane (1 for the
// first): its scale menu's rows (Task D60's PriceAxisMenu with Pane).
func (c *Chart) TogglePaneScale(pane int, act ScaleAct) {
	if pane > 0 && pane <= len(c.last.panes) {
		c.clickPaneScale(&c.last.panes[pane-1], act)
	}
}

// clickPaneScale is a click on a button of the indicator pane p: L turns its log scale on or off and keeps
// a fixed range in the new units, A fixes the range it shows or lets it fit again.
func (c *Chart) clickPaneScale(p *paneFrame, act ScaleAct) {
	s := &c.modes
	ps := s.panes[p.owner]
	if ps == nil {
		if s.panes == nil {
			s.panes = make(map[string]*paneScale)
		}
		ps = &paneScale{}
		s.panes[p.owner] = ps
	}
	if act == ScaleLog {
		from, to := scale.Normal, scale.Log
		if ps.log {
			from, to = to, from
		}
		ps.log = !ps.log
		ps.manual, ps.manualLog = convertRange(ps.manual, ps.manualLog, from, to)
	} else {
		ps.fixed, ps.manual, ps.manualLog = !ps.fixed, nil, scale.LogFormula{}
		if ps.fixed && !p.empty {
			r := p.ps.Range()
			ps.manual, ps.manualLog = &r, p.ps.Conv.Log
		}
	}
	if *ps == (paneScale{}) {
		delete(s.panes, p.owner)
	}
	s.ver++
}

// autoPaneScales lets every indicator pane's scale fit its values again, in the mode it has.
func (c *Chart) autoPaneScales() {
	s := &c.modes
	for n, ps := range s.panes {
		ps.fixed, ps.manual, ps.manualLog = false, nil, scale.LogFormula{}
		if *ps == (paneScale{}) {
			delete(s.panes, n)
		}
		s.ver++
	}
}

// dropPaneScales forgets the scales of the panes that panes doesn't have: a pane that comes back starts
// as a new one.
func (c *Chart) dropPaneScales(panes []paneFrame) {
	s := &c.modes
	for owner := range s.panes {
		found := false
		for i := range panes {
			found = found || panes[i].owner == owner
		}
		if !found {
			delete(s.panes, owner)
			s.ver++
		}
	}
}

// convertRange is a range set by hand in mode from, with its log formula, as mode to shows it: Lightweight
// Charts' PriceScale.setMode, which tradingview.com follows. Between prices and the log scale the range's
// ends stay where they are; a range in percent or indexed means nothing elsewhere and is dropped, so the
// next frame's fit takes its place.
func convertRange(r *scale.Range, lf scale.LogFormula, from, to scale.Mode) (*scale.Range, scale.LogFormula) {
	switch {
	case r == nil:
	case from == scale.Normal && to == scale.Log:
		// The library converts with the formula its scale has then, which is the default one until a
		// fit in log has made another. The chart keeps no formula beside a range in prices, so this is
		// the one a fit of the range itself would make: the default for every range at least 1 long.
		lf = scale.LogFormulaFor(r.Min, r.Max)
		return &scale.Range{Min: scale.ToLog(r.Min, lf), Max: scale.ToLog(r.Max, lf)}, lf
	case from == scale.Log && to == scale.Normal:
		if lf == (scale.LogFormula{}) {
			lf = scale.DefaultLogFormula
		}
		return &scale.Range{Min: scale.FromLog(r.Min, lf), Max: scale.FromLog(r.Max, lf)}, scale.LogFormula{}
	}
	return nil, scale.LogFormula{}
}
