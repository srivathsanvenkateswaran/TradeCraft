// The axes' drags and clicks follow TradingView Lightweight Charts, Apache-2.0,
// src/gui/price-axis-widget.ts, src/gui/time-axis-widget.ts and src/gui/mouse-event-handler.ts.

package chart

import (
	"image"
	"math"
	"runtime"
	"time"

	"gioui.org/f32"
	"gioui.org/io/event"
	"gioui.org/io/key"
	"gioui.org/io/pointer"
	"gioui.org/layout"
	"gioui.org/op/clip"

	"tradecraft/internal/desktop/chart/scale"
)

const (
	doubleClick = 500 * time.Millisecond // from the first press to the second (Delay.ResetClick)
	// clickSlop is how far the pointer can be from a press, in dp across and down together, for it to
	// be a click and not a drag, and for a second press to make it a double click. The library's
	// limits are 5 whole pixels, not included.
	clickSlop = 4
	// tapSlop is the same for a finger's second press: a double tap is less exact. The library's limit is
	// 30, not included.
	tapSlop = 29
)

// axisDrag is a press on an axis and what it has become. The zero value is none.
type axisDrag struct {
	axis     event.Tag // &Chart.priceAxis or &Chart.timeAxis
	id       pointer.ID
	startPos f32.Point // in the chart's local device pixels
	double   bool      // the second press of a double click
	moved    bool      // further than clickSlop: a drag, even if it comes back

	// What the drag started from, and the size and scale of the chart then. They are zero until it
	// first changes something.
	prices scale.Range
	view   scale.View
	size   image.Point
	ratio  float64

	// before is how the scales were set at the press on the price axis: its drag, or a double click there, is an
	// undo entry "scale price" (Task D67), which the release reports as ScaleDragged.
	before ScaleState
}

// axisPress is the last press on an axis that a double click can start with.
type axisPress struct {
	axis event.Tag
	at   time.Duration
	pos  f32.Point
}

// addInput registers the chart's pointer areas for the frame in c.last, with their cursors. The axes
// are within the chart's own area, which so gets their events, too. The legend's rows are on top of it
// (see addLegendInput).
func (c *Chart) addInput(gtx layout.Context) {
	whole := clip.Rect{Max: gtx.Constraints.Max}.Push(gtx.Ops)
	event.Op(gtx.Ops, c)
	f := &c.last
	if f.plot.Empty() {
		whole.Pop()
		c.addLegendInput(gtx) // the title of a chart with nothing to draw
		return
	}
	// The lines between the panes and the indicator panes' axes are panedrag.go's, above the plots.
	for i := 0; i <= len(f.panes); i++ {
		r := f.plot
		if i > 0 {
			r = f.panes[i-1].rect
		}
		plot := clip.Rect(r).Push(gtx.Ops)
		c.modeCursor(i == 0).Add(gtx.Ops) // a drawing's under the pointer, or the mode's (cursor.go)
		plot.Pop()
	}
	c.addPriceLineInput(gtx)
	c.addTimeEventInput(gtx)
	price := clip.Rect(f.priceAxis()).Push(gtx.Ops)
	event.Op(gtx.Ops, &c.priceAxis)
	if c.canStretchPrice() {
		pointer.CursorNorthSouthResize.Add(gtx.Ops)
	}
	price.Pop()
	axis := clip.Rect(f.timeAxis()).Push(gtx.Ops)
	event.Op(gtx.Ops, &c.timeAxis)
	pointer.CursorEastWestResize.Add(gtx.Ops)
	axis.Pop()
	c.addPaneAxisInput(gtx)
	c.addSeparatorInput(gtx)
	c.addScaleInput(gtx)
	c.addPlusInput(gtx)
	c.addNavInput(gtx)
	whole.Pop()
	c.addLegendInput(gtx)
}

// handleInput applies this frame's events. Gio reports positions in the chart's local device
// pixels; the view works in dp.
//
// Dragging is as with Lightweight Charts' defaults: dragging the plot pans, and scrolls
// the prices when auto scale is off. Dragging an indicator pane pans too. Vertical scroll (a mouse
// wheel, or two fingers up and down on a trackpad) zooms around the plot's right edge, also with Ctrl, which
// is how a pinch arrives in a page and on a Windows touchpad. With ⌘ it zooms at the pointer (see
// zoomsAtPointer). Horizontal scroll (two fingers sideways, or Shift with a wheel) pans, and a trackpad
// pinch zooms the way Chrome's ctrl+wheel pinch events do, in any pane. That is tradingview.com's mapping,
// measured (measurements file, section 27). Over the price axis a vertical scroll stretches that instead.
// The crosshair stays on while a pane is dragged. What fingers on a touch screen do is in touch.go.
// Dragging an axis stretches it and a double click there resets it.
func (c *Chart) handleInput(gtx layout.Context) {
	if !gtx.Enabled() {
		// Under a modal dialog the chart gets no events, so it never hears that the button or a finger was
		// let go. A finger that is down for ever would make two of the next one.
		c.fingers, c.pair, c.drag = c.fingers[:0], pair{}, axisDrag{}
		c.dragging, c.pick.pressed = false, false
		c.drawCancel() // a drawing's drag or a press setting a point
		c.priceLineCancel()
		if c.enabled { // nor that the pointer left for the dialog. A SetHover since stays.
			c.hovering = false
			c.leg.inside, c.leg.press = false, legendTarget{}
		}
	}
	c.enabled = gtx.Enabled()
	c.inputNow = gtx.Now
	c.handleKeys(gtx)
	c.handlePickKeys(gtx)
	c.handleLegend(gtx)
	c.handleScale(gtx)
	c.handlePlus(gtx)
	c.handleNav(gtx)
	c.handleSeparators(gtx)
	c.handlePaneAxes(gtx)
	c.handleAxis(gtx, &c.priceAxis)
	c.handleAxis(gtx, &c.timeAxis)
	r := float64(gtx.Metric.PxPerDp)
	for {
		ev, ok := gtx.Event(pointer.Filter{
			Target:  c,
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
		if e.Source == pointer.Touch && e.Kind != pointer.Scroll { // Gio's own scrolls say Touch, too
			c.touch(e, r)
			continue
		}
		c.noteButtons(e)
		ready := c.ready() && r > 0
		mods := modsOf(e.Modifiers)
		switch e.Kind {
		case pointer.Press:
			c.hover, c.hovering = e.Position, true
			// A fixed measure goes at the next press anywhere (24.6): one a menu or a button of the chart's
			// takes too, which drawPress never sees.
			if c.drawIn.trans.set == 2 {
				c.dropTransient(true)
			}
			if c.asksForMenu(e) && c.menuPress(e.Position) {
				c.pressTaken = true
				break // a drawing's menu or the chart's (draw_selected.go)
			}
			if c.onControl(e.Position) {
				c.pressTaken = true
				break // the plus button's, a navigation button's or a line between panes (plusbutton.go)
			}
			// The app's price lines are over the drawings, and take a press on them first (pricelines.go).
			if startsDrag(e) && (c.priceLinePress(e.Position) || c.timeEventPress(e.Position)) { // and an event's mark (timeevents.go)
				c.pressTaken = true
				break
			}
			if !c.pick.line && startsDrag(e) && c.drawPress(e.Position, mods, false) { // the pick takes the click first
				c.pressTaken = true
				break // a point or a drawing, not a pan
			}
			// While the chart waits for a pick the press pans as always, and is a pick if it is let go
			// where it was.
			c.pick.pressed = c.pick.on && startsDrag(e) && ready && c.inPlot(e.Position)
			c.pick.at = e.Position
			if startsDrag(e) && c.inPlot(e.Position) {
				c.dragging, c.dragPane, c.dragPos = true, c.last.paneAt(e.Position.Y), e.Position
				c.holdPress(e.Position, false, 0) // a hold shows the bar's values (holdtip.go)
			}
		case pointer.Drag:
			c.plines.shift = e.Modifiers.Contain(key.ModShift)
			if c.priceLineDrag(e.Position) {
				c.hover, c.hovering = e.Position, true
				break
			}
			if c.drawDrag(e.Position, mods) {
				c.hover, c.hovering = e.Position, true
				break
			}
			if c.holdMove(e.Position) {
				c.dragPos = e.Position
				c.hover, c.hovering = e.Position, true
				break // the values tooltip follows the pointer, and the chart doesn't pan
			}
			if c.dragging && ready {
				c.dragPlot(c.dragPane, c.dragPos, e.Position, r)
			}
			c.dragPos = e.Position
			c.hover, c.hovering = e.Position, true
		case pointer.Release:
			c.hover = e.Position
			c.plines.shift = e.Modifiers.Contain(key.ModShift)
			if c.priceLineRelease(e.Position) || c.timeEventRelease(e.Position) {
				break
			}
			if c.drawRelease(e.Position, mods) {
				break
			}
			c.dragging = false
			c.holdEnd()
			c.releasePick(e.Position, r)
		case pointer.Leave:
			// A drag goes on outside the chart.
			c.hovering = false
			c.drawLeave()
		case pointer.Cancel:
			// Cancel carries no position: the pointer was taken away, which is a leave. Gio also sends
			// it when the window loses the focus, and then the release of a held key never comes.
			c.dragging, c.hovering, c.heldKey = false, false, ""
			c.fingers, c.pair = c.fingers[:0], pair{}
			c.pick.pressed = false
			c.drawCancel()
			c.priceLineCancel()
			c.timeEventCancel()
			c.holdEnd()
		case pointer.Move, pointer.Enter:
			c.hover, c.hovering = e.Position, true
			c.drawMove(e.Position, mods)
		case pointer.Scroll:
			c.hover, c.hovering = e.Position, true
			c.scroll(e, r)
		}
	}
	c.holdForMenu(gtx) // draw_selected.go
}

// dragPlot moves the chart with a drag of pane's plot between two points, in the chart's local device
// pixels: the bars, and in the price pane the prices. The indicator panes' scales always fit their values.
func (c *Chart) dragPlot(pane int, from, to f32.Point, r float64) {
	c.view.Pan(float64(to.X-from.X) / r)
	c.moves++
	if pane == 0 {
		c.scrollPrice(float64(from.Y)/r, float64(to.Y)/r)
	}
}

// barPick is the state of PickBar.
type barPick struct {
	on      bool      // the next click on the plot is a pick
	line    bool      // with the start line at the bar under the pointer (PickBarWith)
	dim     bool      // and what is right of it dimmed
	pressed bool      // a press on the plot that can become that click
	at      f32.Point // where it was
	picked  bool      // a bar was picked and PickedBar hasn't said so yet
	time    int64
}

// PickBar makes the next click on the plot report its bar, the one the crosshair is on. A press that
// is dragged away pans as always, as in the browser version, picks nothing, and the chart goes on
// waiting. Esc ends it, and so does PickBar(false).
func (c *Chart) PickBar(on bool) { c.pick = barPick{on: on} }

// PickingBar is whether the chart waits for the click that PickBar asked for.
func (c *Chart) PickingBar() bool { return c.pick.on }

// PickedBar is the time of the display bar that was clicked since PickBar(true), once.
func (c *Chart) PickedBar() (t int64, ok bool) {
	if !c.pick.picked {
		return 0, false
	}
	c.pick.picked = false
	return c.pick.time, true
}

// releasePick ends a press on the plot at pos, which is a pick if the chart waits for one and the press
// was there.
func (c *Chart) releasePick(pos f32.Point, r float64) {
	if c.pick.on && c.pick.pressed && c.ready() && r > 0 && c.isClick(c.pick.at, pos) {
		i := max(0, min(c.view.IndexAt(float64(pos.X)/r), len(c.disp.bars)-1))
		c.pick = barPick{picked: true, time: c.disp.bars[i].Time}
	}
	c.pick.pressed = false
}

// onControl is whether pos, in the chart's local device pixels, is on one of the chart's own buttons over the
// plot, which take the pointer from the drawings and the pan.
func (c *Chart) onControl(pos f32.Point) bool {
	_, nav := c.navAt(pos)
	_, sep := c.sepAt(pos)
	return nav || sep || c.onPlus(pos)
}

// inPlot is whether pos, in the chart's local device pixels, is on a pane's plot.
func (c *Chart) inPlot(pos f32.Point) bool {
	return c.last.paneAt(pos.Y) >= 0 && pos.X >= 0 && pos.X < float32(c.last.plot.Max.X)
}

// handlePickKeys ends PickBar's wait at Esc. It reads the key only while the chart waits.
func (c *Chart) handlePickKeys(gtx layout.Context) {
	if !c.pick.on {
		return
	}
	for {
		ev, ok := gtx.Event(key.Filter{Name: key.NameEscape})
		if !ok {
			return
		}
		if e, ok := ev.(key.Event); ok && e.State == key.Press {
			c.pick = barPick{}
		}
	}
}

// scroll zooms for a vertical scroll and pans for a horizontal one, or for a vertical one with Shift. r is
// the device pixels per dp.
func (c *Chart) scroll(e pointer.Event, r float64) {
	if !c.ready() || r <= 0 {
		return
	}
	dx, dy := scale.WheelDirection(scrollToCSS(float64(e.Scroll.X), r), scrollToCSS(float64(e.Scroll.Y), r))
	if e.Modifiers.Contain(key.ModShift) && dx == 0 {
		dx, dy = dy, 0
	}
	if dy != 0 && e.Position.X >= float32(c.last.plot.Max.X) && c.last.paneAt(e.Position.Y) == 0 {
		c.stretchPrice(float64(e.Position.Y)/r, dy)
	} else if dy != 0 {
		if zoomsAtPointer(e.Modifiers) {
			c.view.Zoom(float64(e.Position.X)/r, scale.WheelScale(dy))
			c.moves++
		} else {
			c.view.ZoomRight(scale.WheelScale(dy))
			c.moves++
		}
	}
	if dx != 0 {
		c.view.Pan(scale.WheelPan(dx))
		c.moves++
	}
}

// stretchPrice is what the wheel does over the price pane's part of the price axis, at y dp: it stretches the axis
// as a drag does, and turns auto scale off.
func (c *Chart) stretchPrice(y, deltaY float64) {
	if !c.canStretchPrice() || !c.lastOK {
		return
	}
	if c.SetAutoScale(false); c.manual != nil {
		*c.manual = c.stretched(*c.manual, scale.PriceWheelCoeff(c.last.plotH, y, deltaY))
	}
}

// zoomsAtPointer is whether a scroll with mods zooms around the pointer instead of the right edge.
func zoomsAtPointer(mods key.Modifiers) bool {
	return zoomsAtPointerOn(runtime.GOOS, key.ModShortcut, mods)
}

// zoomsAtPointerOn is zoomsAtPointer on one system, whose shortcuts have the modifier shortcut. On a Mac,
// in a page too, it is ⌘. Elsewhere it is Ctrl where no trackpad's pinch arrives as a scroll with Ctrl: on
// Linux, which has none (Gio passes on no gesture there), but not on Windows and not in a page.
func zoomsAtPointerOn(goos string, shortcut, mods key.Modifiers) bool {
	if shortcut == key.ModCommand {
		return mods.Contain(key.ModCommand)
	}
	return goos != "windows" && goos != "js" && mods.Contain(key.ModCtrl)
}

// startsDrag is whether a press is a finger's, or the primary button's with no other one down. Gio sends
// a press for each button, with all that are down then, so with the primary among others it can be a
// second button in the middle of a drag, which must not start the drag again. And Gio ends a drag when
// any button is let go.
func startsDrag(e pointer.Event) bool {
	return e.Source == pointer.Touch || e.Buttons == pointer.ButtonPrimary
}

// scrollPrice moves the prices with a drag of the plot from y0 to y1, in dp. It does nothing while
// auto scale is on.
func (c *Chart) scrollPrice(y0, y1 float64) {
	ps := c.last.ps
	// A range that the last frame couldn't use, because it fell back to prices, stays as it is.
	if c.manual == nil || !c.lastOK || ps.Conv.Mode != c.mode {
		return
	}
	ps.Inverted = c.inverted
	*c.manual = c.scrolled(*c.manual, ps.ScrollRange(*c.manual, y0, y1))
}

// handleAxis applies this frame's events on an axis: a drag stretches it, a double click resets it. While
// one finger drags an axis, others on either do nothing.
func (c *Chart) handleAxis(gtx layout.Context, axis event.Tag) {
	for {
		ev, ok := gtx.Event(pointer.Filter{Target: axis, Kinds: pointer.Press | pointer.Drag | pointer.Release | pointer.Cancel})
		if !ok {
			return
		}
		e, ok := ev.(pointer.Event)
		if !ok {
			continue
		}
		c.noteButtons(e)
		if e.Kind == pointer.Press {
			c.otherFingerDown(e)
			switch {
			case c.asksForMenu(e) && c.drag.axis == nil:
				// The axis's menu (Task D60): a right click, or a Mac's Ctrl-click, which drags nothing.
				c.axisMenuPress(axis, e.Position)
			case startsDrag(e) && (c.drag.axis == nil || c.drag.id == e.PointerID):
				c.pressAxis(axis, e)
			}
			continue
		}
		if c.drag.axis != axis || e.PointerID != c.drag.id && e.Kind != pointer.Cancel { // a cancel has no id
			continue
		}
		switch e.Kind {
		case pointer.Drag:
			c.dragAxis(e.Position)
		case pointer.Release:
			d := c.drag
			c.drag = axisDrag{}
			if d.double && !d.moved {
				c.resetAxis(axis)
			}
			if after := c.Scales(); axis == &c.priceAxis && !after.Same(d.before) {
				c.emit(DrawingEvent{Act: ScaleDragged, Label: "scale price", ScalesBefore: d.before, ScalesAfter: after})
			}
		case pointer.Cancel:
			d := c.drag
			c.drag = axisDrag{}
			// The drag ends where it is, as Lightweight Charts ends one at a cancel, and is an undo entry as at a
			// release.
			if after := c.Scales(); axis == &c.priceAxis && d.moved && !after.Same(d.before) {
				c.emit(DrawingEvent{Act: ScaleDragged, Label: "scale price", ScalesBefore: d.before, ScalesAfter: after})
			}
		}
	}
}

func (c *Chart) pressAxis(axis event.Tag, e pointer.Event) {
	p, slop := c.lastPress, float64(clickSlop)
	if e.Source == pointer.Touch {
		slop = tapSlop
	}
	c.drag = axisDrag{
		axis:     axis,
		id:       e.PointerID,
		startPos: e.Position,
		double:   p.axis == axis && e.Time-p.at <= doubleClick && c.within(p.pos, e.Position, slop),
		before:   c.Scales(),
	}
	c.lastPress = axisPress{axis, e.Time, e.Position}
	if c.drag.double {
		c.lastPress = axisPress{} // a third press is the first of the next double click
	}
}

// isClick is whether two positions are near enough to be the same click.
func (c *Chart) isClick(a, b f32.Point) bool { return c.within(a, b, clickSlop) }

// within is whether two positions are at most slop dp apart, across and down together.
func (c *Chart) within(a, b f32.Point, slop float64) bool {
	d := b.Sub(a)
	return math.Abs(float64(d.X))+math.Abs(float64(d.Y)) <= slop*c.ratio
}

// resetAxis is what a double click on an axis does.
func (c *Chart) resetAxis(axis event.Tag) {
	if axis == &c.priceAxis {
		c.SetAutoScale(true)
	} else if c.ready() {
		c.view.RestoreDefault()
		c.hold = hold{}
	}
}

// canStretchPrice is whether the price axis can be dragged. The library doesn't do that in Percent
// and Indexed, where another bar at the left edge changes all the numbers.
func (c *Chart) canStretchPrice() bool { return c.mode != scale.Percent && c.mode != scale.Indexed }

// Limits for dragging the prices. The library has none, but without them one drag after another ends
// where both ends of the range are the same number, or where the labels are wider than the chart. On
// a log scale that is only a few drags away. A range that is past a limit to start with can stay
// there or be dragged back.
const (
	narrowestRange = 1e-9 // half the length, as a part of the value in the middle
	highestPrice   = 1e15 // at the edges of the plot
)

// plotReach is how far the edges of the plot can be from the middle of the range, in halves of its
// length. The larger margin can be at either end.
func (c *Chart) plotReach() float64 {
	m := c.margins()
	if m.Top+m.Bottom >= 1 { // no height for the range: it can't be made longer
		return math.Inf(1)
	}
	return 1 + 2*max(m.Top, m.Bottom)/(1-m.Top-m.Bottom)
}

// priceLimit is highestPrice in the units of the manual range.
func (c *Chart) priceLimit() float64 {
	return scale.Conv{Mode: c.mode, Log: c.manualLog}.To(highestPrice)
}

// stretched is r with its length multiplied by coeff, or by as much of that as the limits allow.
func (c *Chart) stretched(r scale.Range, coeff float64) scale.Range {
	mid, half := math.Abs(r.Min+r.Max)/2, (r.Max-r.Min)/2
	if !(half > 0) {
		return r
	}
	narrowest := narrowestRange * max(mid, c.last.minMove)
	widest := (c.priceLimit() - mid) / c.plotReach()
	return r.ScaleAroundCenter(max(min(1, narrowest/half), min(coeff, max(1, widest/half))))
}

// scrolled is to, which is from moved up or down, or as far on the way there as the limits allow.
func (c *Chart) scrolled(from, to scale.Range) scale.Range {
	mid, half := (from.Min+from.Max)/2, (from.Max-from.Min)/2
	room := max(0, c.priceLimit()-c.plotReach()*half)
	m := (to.Min + to.Max) / 2
	if lim := max(min(mid, -room), min(m, max(mid, room))); lim != m {
		return from.Shift(lim - mid)
	}
	return to
}

// dragAxis stretches the pressed axis for the pointer at pos. It always goes by how far that is from
// the press, so the axis is as it was when the pointer comes back.
func (c *Chart) dragAxis(pos f32.Point) {
	d, f := &c.drag, &c.last
	if !d.moved {
		if c.isClick(d.startPos, pos) {
			return
		}
		d.moved, c.lastPress = true, axisPress{}
	}
	if !c.ready() || f.plot.Empty() {
		return
	}
	price := d.axis == &c.priceAxis
	if price {
		if !c.canStretchPrice() || !c.lastOK {
			return
		}
		c.SetAutoScale(false)
		if c.manual == nil { // the range on screen is for another mode
			return
		}
	}
	if d.size != f.size || d.ratio != f.ratio {
		if d.size != (image.Point{}) {
			// How much a pixel stretches depends on the plot's size. In a new one the drag starts
			// again from here, or the axis would jump.
			d.startPos = pos
		}
		d.size, d.ratio, d.view = f.size, f.ratio, c.view
		if price {
			d.prices = *c.manual
		}
	}
	r := f.ratio
	if price {
		*c.manual = c.stretched(d.prices, scale.PriceDragCoeff(f.plotH, float64(d.startPos.Y)/r, float64(pos.Y)/r))
		return
	}
	// Only the spacing is from the start: new bars can have changed the offset since.
	from := d.view
	from.RightOffset = c.view.RightOffset
	c.view.Stretch(from, float64(d.startPos.X)/r, float64(pos.X)/r)
	c.moves++
}

// handleKeys applies TradingView's shortcuts for the scales: ⌥L and ⌥P switch the log and percent
// scales on and off, ⌥I turns the scale upside down, and ⌥R resets the view.
//
// On macOS ⌥ with a letter types another character (¬, π, and ⌥I starts an accent), but Gio names
// the key by what it types without ⌥, so the names are the plain letters.
//
// A key that is held arrives as one press after another, and only the first counts. The key's own
// release has no ⌥ when that was let go first, and the filters don't match it. So the release of ⌥
// ends it, too, and so does the pointer's Cancel (see handleInput).
//
// The filters need no focus, so they also match while a text field has it. With Shortcuts off the
// chart registers none, and the keys are the app's.
func (c *Chart) handleKeys(gtx layout.Context) {
	if !c.Shortcuts {
		c.heldKey = ""
		return
	}
	for {
		ev, ok := gtx.Event(
			key.Filter{Name: "L", Required: key.ModAlt},
			key.Filter{Name: "P", Required: key.ModAlt},
			key.Filter{Name: "I", Required: key.ModAlt},
			key.Filter{Name: "R", Required: key.ModAlt},
			key.Filter{Name: key.NameAlt, Optional: key.ModAlt | key.ModCtrl | key.ModShift | key.ModCommand | key.ModSuper},
		)
		if !ok {
			return
		}
		e, ok := ev.(key.Event)
		if !ok {
			continue
		}
		if e.State == key.Release {
			if e.Name == c.heldKey || e.Name == key.NameAlt {
				c.heldKey = ""
			}
			continue
		}
		if e.Name == c.heldKey {
			continue
		}
		c.heldKey = e.Name
		switch e.Name {
		case "L":
			c.ToggleMode(scale.Log)
		case "P":
			c.ToggleMode(scale.Percent)
		case "I":
			c.SetInverted(!c.inverted)
		case "R":
			c.ResetView()
		}
	}
}
