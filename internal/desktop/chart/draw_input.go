package chart

import (
	"image"
	"math"

	"gioui.org/f32"
	"gioui.org/io/key"
	"gioui.org/io/pointer"

	"tradecraft/internal/desktop/drawings"
	"tradecraft/internal/desktop/theme"
	"tradecraft/internal/state"
)

// What the pointer does to drawings (measurements 25.1): with a tool armed each press in the price pane sets
// a point, and the chart reports what was made as DrawingEvents. The chart writes nothing itself.

// DrawMode is what the toolbar's toggles say.
type DrawMode struct {
	Magnet  drawings.Magnet
	Keep    bool // Keep drawing: the tool stays armed after a drawing
	LockAll bool
	HideAll bool
	Touch   bool // a wider tolerance, and handles only on the selected drawing (PR 11)
}

// DrawAct is what a DrawingEvent says happened.
type DrawAct uint8

const (
	DrawCreated  DrawAct = iota // Drawing is the new one
	DrawChanged                 // Drawing is it after a drag; Label says "move" or "change"
	DrawSelected                // ID, or "" when nothing is selected any more
	DrawErased                  // ID: the Eraser's click (Task D23)
	DrawMenu                    // a right click on drawing ID at At (Task D38)
	DrawText                    // the text of drawing ID is to be typed, in the box Rect (Task D54)
	ToolDone                    // the tool disarmed itself; the toolbar shows the cursor again
	// ChartMenu is a right press on the price pane beside any drawing: the chart's menu at At, for the price
	// Price there, which Label writes as the price axis does in prices (Task D60).
	ChartMenu
	PriceAxisMenu // a right press on the price axis, at At, on the part of pane Pane
	TimeAxisMenu  // a right press on the time axis, at At
	// PlusClicked is a click on the crosshair's plus button, whose box is Rect: its menu, for Price, which is at
	// At, the button's middle at the price pane's right edge (Task D63, 30.12).
	PlusClicked
	// ScaleDragged is a finished drag of the line between two panes (Label ""), or of a price axis or a double
	// click on one, the price pane's or an indicator pane's (Label "scale price"), with how the scales were set
	// before and after (Tasks D66 and D67).
	ScaleDragged
	DrawZoomed // Zoom in's box zoomed the chart from Before to After (zoombox.go)
)

// DrawingEvent is something the pointer did to the drawings. Positions are device pixels at the chart's
// origin.
type DrawingEvent struct {
	Act     DrawAct
	ID      string
	Drawing state.Drawing
	Label   string
	At      image.Point
	Rect    image.Rectangle
	Price   float64 // ChartMenu's and PlusClicked's
	// Pane is PriceAxisMenu's and ChartMenu's: 0 for the price pane or its part of the axis, k+1 for indicator pane
	// k or its part.
	Pane int
	// ScalesBefore and ScalesAfter are ScaleDragged's.
	ScalesBefore, ScalesAfter ScaleState
	// Pending is a DrawText's drawing that has no saved form yet: a Text or a Note just placed, which the
	// caller writes when its box closes with a text (Task D54).
	Pending bool
	// Before and After are the views of a DrawZoomed.
	Before, After ViewState
}

// drawInput is the pointer's state among the drawings.
type drawInput struct {
	mode     DrawMode
	tool     string            // the armed tool, "" for none
	placing  *drawings.Placing // the drawing in progress, nil before its first point
	pressing bool              // a press that set a point is down: its drag moves the preview
	// finishing is whether that press set the last point: the drawing is made at its release.
	finishing bool
	// rehover is whether what is under the pointer is to be found again once the layer has the new drawing,
	// so that the pointer's shape follows a placement at once, not at the next move.
	rehover  bool
	selected string // the selected drawing's id
	events   []DrawingEvent
	// placingPane is the pane the drawing in progress is in, -1 for the price pane, and placingUID that pane's
	// indicator's uid (drawpanes.go).
	placingPane int
	placingUID  string
	// textAsk is a drawing just placed whose tool asks for its text (drawings.AsksForText): the build that
	// draws it reports its DrawText, with the place of its text (askText).
	textAsk   drawings.Drawing
	textAskOn bool

	previewAt   f32.Point     // where the drawing in progress was last previewed, in device px
	previewMods drawings.Mods // and with which keys
	hoverID     string        // the drawing under the pointer, "" for none
	hoverHandle int           // the handle of it under the pointer, -1 for its body
	hoverHint   bool          // the pointer is on its "Add text" (drawings.Label.Hint)
	// finger is whether the last press was a finger's, which has no hover: the selected drawing is drawn as
	// if it were under the pointer, so that its "Add text" can be tapped.
	finger bool
	// tap is a finger's press with a tool armed that hasn't set its point yet (fingerTap).
	tap   fingerTap
	drag  bodyDrag
	trans transient // Measure's or Zoom in's box (measure.go)
}

// touching is whether the pointer is a finger, or the page says its last event was: the drawings are hit
// with a finger's reach and only the selected one shows handles (no hover).
func (in *drawInput) touching() bool { return in.mode.Touch || in.finger }

// fingerTap is a finger down with a tool armed. A tap sets its point where it lifts, which isn't where it
// came down, and a finger that drags sets its first point at the touch and previews to the finger, as a
// mouse's press and drag does. So nothing is set while the finger is still, and a second finger that comes
// takes the whole press back with nothing to undo (Task D70, (P)).
type fingerTap struct {
	on   bool
	from f32.Point // in the chart's local device pixels
	mods drawings.Mods
}

// bodyDrag is a press on a drawing that can become a drag of its body or of a handle.
type bodyDrag struct {
	on     bool
	moved  bool // further than the slop from the press: a drag, even if it comes back
	touch  bool
	id     string
	handle int // the handle pressed, -1 for the body
	pane   int // the drawing's pane, -1 for the price pane (drawpanes.go)
	// text is a press on the text of a drawing that was selected before it, whose tool asks for text, or on the
	// "Add text" of one: let go where it was pressed, it opens the text box (Task D54).
	text bool
	from f32.Point // the press, in the chart's local device pixels
	// fromT and fromP are the press's time and price, from which a body drag goes, so that a zoom or a pan
	// during the drag leaves the drawing under the pointer as the drag had it.
	fromT, fromP float64
	orig         drawings.Drawing
}

// SetDrawMode sets the toolbar's toggles.
func (c *Chart) SetDrawMode(m DrawMode) {
	if c.drawIn.mode != m {
		c.drawIn.mode = m
		c.draw.seq++
	}
}

// ArmTool arms the tool id, or disarms with "". It is false for a tool that isn't built, which leaves the
// armed one as it was. Arming drops a drawing in progress.
func (c *Chart) ArmTool(id string) bool {
	if id != "" && !drawings.Built(id) {
		return false
	}
	if info, ok := drawings.InfoOf(id); id != "" && (!ok || info.Clicks == 0) {
		return false
	}
	c.dropPlacing()
	c.drawIn.tool = id
	if id != "" {
		c.setDrawHover("", -1)
	}
	return true
}

// Tool is the armed tool, "" for none.
func (c *Chart) Tool() string { return c.drawIn.tool }

// DrawingEvents is what happened since the last call, in order.
func (c *Chart) DrawingEvents() []DrawingEvent {
	evs := c.drawIn.events
	c.drawIn.events = nil
	c.draw.ownTold = true
	return evs
}

func (c *Chart) emit(e DrawingEvent) {
	if c.leftPx > 0 { // in the chart's local device pixels (leftaxis.go)
		e.At = e.At.Add(image.Pt(c.leftPx, 0))
		e.Rect = c.outRect(e.Rect)
	}
	c.drawIn.events = append(c.drawIn.events, e)
}

// CancelDrawing is Esc: it drops the drawing in progress and disarms, else disarms, else removes a fixed
// measure, else deselects. It says whether it did anything.
func (c *Chart) CancelDrawing() bool {
	in := &c.drawIn
	switch {
	case in.drag.on:
		c.cancelDrag()
	case in.tool != "":
		c.dropPlacing()
		in.tool = ""
		c.emit(DrawingEvent{Act: ToolDone})
	case in.trans.set == 2:
		c.dropTransient(true)
	case in.selected != "":
		c.selectDrawing("", true)
	default:
		return false
	}
	return true
}

// dropPlacing forgets the drawing in progress.
func (c *Chart) dropPlacing() {
	in := &c.drawIn
	if in.placing != nil || c.draw.previewOn {
		c.draw.previewOn, c.draw.preview = false, drawings.Drawing{}
		c.draw.seq++
	}
	in.placing, in.pressing, in.tap = nil, false, fingerTap{}
	c.dropTransient(false)
}

// selectDrawing makes id the selected drawing, "" for none, and reports a change when tell says to.
func (c *Chart) selectDrawing(id string, tell bool) {
	if c.drawIn.selected == id {
		return
	}
	c.drawIn.selected = id
	c.draw.seq++
	if tell {
		c.emit(DrawingEvent{Act: DrawSelected, ID: id})
	}
}

// PlaceAt places a one-click tool at a pane position at once, without arming it: ⌥H and its kin (Task
// D31). at is in device pixels at the chart's origin. It is false without NewID, without bars, for a tool
// that isn't built or takes more than one click, for a position outside the price pane's plot, and while a
// drawing is being dragged.
func (c *Chart) PlaceAt(id string, at f32.Point) bool {
	at = c.inPt(at)
	info, ok := drawings.InfoOf(id)
	if !ok || info.Clicks != 1 || c.NewID == nil || !c.inPricePlot(at) || c.drawIn.drag.on {
		return false // a drawing being dragged is the chart's own copy, which a new one mustn't replace
	}
	sp, ok := c.space(&c.last)
	if !ok {
		return false
	}
	p, ok := drawings.Start(id)
	if ok {
		p.Dark = c.dark()
	}
	if !ok || !p.Click(sp, c.dp(at), c.drawIn.mode.Magnet, drawings.Mods{}) {
		return false
	}
	return c.finishPlacing(p, sp, "")
}

// Pointer is where the pointer is, in device pixels at the chart's origin, while it is over the price
// pane's plot with no button down: what PlaceAt takes for ⌥H and its kin. It is false with the pointer
// anywhere else, an indicator's pane and the axes too, outside the chart, and under a modal dialog; and
// while a mouse button is down, so that nothing is placed while the button is held, whatever the press
// began: a drag of a drawing or a handle, a point being set, a pan, a drag of an axis, also once Esc or a
// dialog has ended it. A drawing placed during a drag would take the place of the one being dragged.
func (c *Chart) Pointer() (at f32.Point, ok bool) {
	in := &c.drawIn
	if c.buttonDown || in.drag.on || in.pressing || c.dragging {
		return f32.Point{}, false
	}
	if !c.hovering || !c.enabled || !c.inPricePlot(c.hover) {
		return f32.Point{}, false
	}
	return c.outPt(c.hover), true
}

// setFinger notes whether the last press, or the mouse's last move, was a finger's.
func (c *Chart) setFinger(on bool) {
	if c.drawIn.finger != on {
		c.drawIn.finger = on
		c.draw.seq++
	}
}

// noteButtons keeps buttonDown from a mouse event: the buttons it says are down, none after a Cancel. A
// scroll says nothing of them.
func (c *Chart) noteButtons(e pointer.Event) {
	switch e.Kind {
	case pointer.Cancel:
		c.buttonDown = false
	case pointer.Press, pointer.Release, pointer.Drag, pointer.Move, pointer.Enter, pointer.Leave:
		if e.Source == pointer.Mouse {
			c.buttonDown = e.Buttons != 0
			if e.Kind == pointer.Press || e.Kind == pointer.Move {
				c.setFinger(false)
			}
		}
	}
}

// finishPlacing saves what p placed, in the pane of the indicator uid ("" for the price pane): the chart reports
// it, selects it and draws its own copy until the state brings it.
func (c *Chart) finishPlacing(p *drawings.Placing, sp drawings.Space, uid string) bool {
	raw, ok := p.Finish(sp, c.NewID())
	if !ok {
		return false
	}
	if uid != "" {
		raw.Pane = &uid
	}
	return c.placed(raw)
}

// PlaceAtPrice places a one-click tool on the price pane at price, on the bar at x in the chart's local device
// pixels, as DrawingEvent.At has it: the plus button's menu's "Draw horizontal line at …" (30.12). The point has that price whatever
// the scale shows by then, and the magnet doesn't move it. It is false where PlaceAt is, and for a price that
// isn't a number.
func (c *Chart) PlaceAtPrice(id string, x float32, price float64) bool {
	info, ok := drawings.InfoOf(id)
	if !ok || info.Clicks != 1 || c.NewID == nil || !finite(price) || c.drawIn.drag.on {
		return false
	}
	x -= float32(c.leftPx)
	f := &c.last
	sp, ok := c.space(f)
	if !ok || x < 0 || x >= float32(f.plot.Max.X) {
		return false
	}
	p, ok := drawings.Start(id)
	if !ok || !p.Click(sp, drawings.Pt{X: float64(x) / f.ratio, Y: f.ps.Y(price)}, drawings.Magnet{}, drawings.Mods{}) {
		return false
	}
	raw, ok := p.Finish(sp, c.NewID())
	if !ok {
		return false
	}
	for i := range raw.Points {
		v := price
		raw.Points[i].Price = &v
	}
	return c.placed(raw)
}

// placed is a drawing just placed: the chart reports it, selects it and draws its own copy until the state
// brings it.
func (c *Chart) placed(raw state.Drawing) bool {
	raw = c.styledRaw(raw) // draw_selected.go
	d, ok := drawings.Decode(raw)
	if !ok {
		return false
	}
	c.draw.own, c.draw.ownOn, c.draw.ownTold = d, true, false
	c.draw.seq++
	c.drawIn.rehover = true
	if drawings.AsksForText(d.Info.ID) {
		// Not written yet: its text box is asked for once the layer has drawn where its text goes.
		c.drawIn.textAsk, c.drawIn.textAskOn = d, true
	} else {
		c.emit(DrawingEvent{Act: DrawCreated, ID: d.ID(), Drawing: raw})
	}
	c.selectDrawing(d.ID(), true)
	return true
}

// askText reports the DrawText of a drawing just placed whose tool asks for its text, after the build that
// drew it, with where its text goes; the chart's own copy of it goes, as the caller draws it from now on
// (Chart.Override) and writes it when its box closes with a text.
func (c *Chart) askText() {
	in := &c.drawIn
	if !in.textAskOn {
		return
	}
	d := in.textAsk
	r, _ := c.textRect(d.ID()) // while textAskOn: the build that calls this has the scenes
	in.textAsk, in.textAskOn = drawings.Drawing{}, false
	if c.draw.ownOn && c.draw.own.ID() == d.ID() {
		c.draw.own, c.draw.ownOn = drawings.Drawing{}, false
		c.draw.seq++
	}
	c.emit(DrawingEvent{Act: DrawText, ID: d.ID(), Drawing: d.Raw, Rect: r, Pending: true})
}

// TextRect is where the text of drawing id is on screen, in device pixels at the chart's origin, as the layer
// last drew it: the room of the lines of its Editable label, without the label's padding, upright about the
// label's middle when the label is turned. It is false for a drawing that has no such label in the last
// build, and for one whose text is outside its pane's plot: the price pane's, or the indicator's whose pane the
// drawing is in (drawpanes.go).
func (c *Chart) TextRect(id string) (image.Rectangle, bool) {
	r, ok := c.textRect(id)
	return c.outRect(r), ok
}

// textRect is TextRect in the inner area's pixels (leftaxis.go).
func (c *Chart) textRect(id string) (image.Rectangle, bool) {
	d := &c.draw
	i := c.shownIndex(id)
	if i < 0 || i >= len(d.scenes) || !d.ok && !c.drawIn.textAskOn { // !ok: a SetDrawings since the last build
		return image.Rectangle{}, false
	}
	if i >= len(d.panes) || d.panes[i] == paneNone {
		return image.Rectangle{}, false
	}
	pane := paneRect(&c.last, d.panes[i])
	for _, l := range d.scenes[i].Labels {
		if !l.Editable || l.Rect == ([4]drawings.Pt{}) {
			continue
		}
		mid := drawings.Pt{X: (l.Rect[0].X + l.Rect[2].X) / 2, Y: (l.Rect[0].Y + l.Rect[2].Y) / 2}
		w := math.Hypot(l.Rect[1].X-l.Rect[0].X, l.Rect[1].Y-l.Rect[0].Y)/2 - l.PadX
		h := math.Hypot(l.Rect[3].X-l.Rect[0].X, l.Rect[3].Y-l.Rect[0].Y)/2 - l.PadY
		ratio := c.last.ratio
		r := image.Rect(int(math.Round((mid.X-w)*ratio)), int(math.Round((mid.Y-h)*ratio)),
			int(math.Round((mid.X+w)*ratio)), int(math.Round((mid.Y+h)*ratio)))
		r = r.Add(image.Pt(0, pane.Min.Y)) // the label is in its pane's dp, from the pane's top
		if !r.Overlaps(pane) && !(r.Dx() == 0 && r.Min.In(pane)) {
			return image.Rectangle{}, false
		}
		return r, true
	}
	return image.Rectangle{}, false
}

// dark is whether the chart has the dark theme.
func (c *Chart) dark() bool { return c.Theme.Tokens.Name == theme.Dark.Name }

// inPricePlot is whether pos, in the chart's local device pixels, is on the price pane's plot.
func (c *Chart) inPricePlot(pos f32.Point) bool {
	f := &c.last
	return !f.plot.Empty() && f.paneAt(pos.Y) == 0 && pos.X >= 0 && pos.X < float32(f.plot.Max.X)
}

// dp is pos in dp of the price pane.
func (c *Chart) dp(pos f32.Point) drawings.Pt {
	r := c.last.ratio
	return drawings.Pt{X: float64(pos.X) / r, Y: float64(pos.Y) / r}
}

// modsOf is the keys of m that change where a point goes: Shift, and ⌘ (Ctrl elsewhere) for the magnet.
func modsOf(m key.Modifiers) drawings.Mods {
	return drawings.Mods{Shift: m.Contain(key.ModShift), Flip: m.Contain(key.ModShortcut)}
}

// drawPress is a press of the primary button or a finger at pos. It is true when the drawings took it,
// and then the chart doesn't pan.
func (c *Chart) drawPress(pos f32.Point, mods drawings.Mods, touch bool) bool {
	in := &c.drawIn
	// A press whose release the chart never heard, as under a modal dialog, is over.
	if in.drag.on {
		c.cancelDrag()
	}
	if in.finishing {
		in.finishing = false
		c.dropPlacing()
	}
	in.pressing = false
	in.tap = fingerTap{}
	// The transient tools first: a fixed measure goes at any press, the eraser's too.
	if took, done := c.transientPress(pos, mods); done {
		return took
	}
	if in.tool == "" && c.pointerMode.cursor == CursorEraser {
		return c.erasePress(pos)
	}
	if in.tool == "" {
		return c.pressDrawing(pos, touch)
	}
	// The first press says the pane: the price pane or an indicator's, where the tool may start there; the later
	// ones are read against that pane's scale (drawpanes.go).
	if in.placing == nil {
		k := c.drawPaneAt(pos)
		uid, named := c.paneOwner(k)
		if k == paneNone || k >= 0 && (priceOnly(in.tool) || !named) {
			return false
		}
		in.placingPane, in.placingUID = k, uid
	} else if in.placingPane < 0 && !c.inPricePlot(pos) || in.placingPane >= 0 && !c.inPlot(pos) {
		return false
	}
	sp, ok := c.spaceIn(&c.last, in.placingPane)
	if !ok || c.NewID == nil {
		return true // nothing to place on, or nothing to name it with: the tool stays armed
	}
	if in.placing == nil {
		if in.placing, ok = drawings.Start(in.tool); !ok {
			return true
		}
		in.placing.Dark = c.dark()
	}
	if touch {
		in.tap = fingerTap{on: true, from: pos, mods: mods}
		return true
	}
	c.setPoint(sp, pos, mods)
	return true
}

// setPoint sets the next point of the drawing in progress at pos.
func (c *Chart) setPoint(sp drawings.Space, pos f32.Point, mods drawings.Mods) {
	in := &c.drawIn
	if !in.placing.Click(sp, c.dpIn(pos, in.placingPane), c.magnetIn(in.placingPane), mods) {
		in.pressing = in.placing.Set() > 0
		c.previewAt(sp, pos, mods)
		return
	}
	// The last point is set; the drawing is written at the release, so that nothing is written while the
	// button is down (global constraints).
	in.pressing, in.finishing = true, true
}

// commitTap sets the point that a finger's press asked for, at at: its release, or the press if it dragged.
func (c *Chart) commitTap(at f32.Point) {
	in := &c.drawIn
	tap := in.tap
	in.tap = fingerTap{}
	if in.placing == nil {
		return
	}
	if sp, ok := c.spaceIn(&c.last, in.placingPane); ok {
		c.setPoint(sp, at, tap.mods)
	}
}

// finishAtRelease saves the drawing whose last point the press set, at its release.
func (c *Chart) finishAtRelease() {
	in := &c.drawIn
	p := in.placing
	in.finishing = false
	k, uid := in.placingPane, in.placingUID
	c.dropPlacing()
	sp, ok := c.spaceIn(&c.last, k)
	if p == nil || !ok {
		return
	}
	c.finishPlacing(p, sp, uid)
	if !in.mode.Keep {
		in.tool = ""
		c.emit(DrawingEvent{Act: ToolDone})
	}
}

// drawDrag is a drag to pos of what drawPress took. It is false when it took nothing.
func (c *Chart) drawDrag(pos f32.Point, mods drawings.Mods) bool {
	if c.drawIn.drag.on {
		c.dragDrawing(pos, mods)
		return true
	}
	if tap := c.drawIn.tap; tap.on {
		if c.within(tap.from, pos, touchDragSlop) {
			return true // still a tap
		}
		c.commitTap(tap.from) // a drag: its first point is the touch
	}
	if !c.drawIn.pressing {
		return false
	}
	if c.transientMove(pos) {
		return true
	}
	if sp, ok := c.spaceIn(&c.last, c.drawIn.placingPane); ok && !c.drawIn.finishing {
		c.previewAt(sp, c.inPaneRect(pos, c.drawIn.placingPane), mods)
	}
	return true
}

// drawRelease ends what drawPress took. It is false when it took nothing.
func (c *Chart) drawRelease(pos f32.Point, mods drawings.Mods) bool {
	if c.drawIn.drag.on {
		c.releaseDrawing()
		return true
	}
	if c.drawIn.tap.on {
		c.commitTap(pos) // a tap sets its point where it lifted
	}
	if !c.drawIn.pressing {
		return false
	}
	c.drawIn.pressing = false
	if c.drawIn.finishing {
		c.finishAtRelease()
	}
	return true
}

// drawMove is the pointer moving to pos with no button down: the drawing in progress follows it.
func (c *Chart) drawMove(pos f32.Point, mods drawings.Mods) {
	if c.transientMove(pos) {
		return
	}
	if c.drawIn.tool == "" {
		c.hoverAt(pos)
		return
	}
	if c.drawIn.placing == nil || !c.inPlot(pos) {
		return
	}
	if sp, ok := c.spaceIn(&c.last, c.drawIn.placingPane); ok {
		c.previewAt(sp, c.inPaneRect(pos, c.drawIn.placingPane), mods)
	}
}

// drawCancel is the pointer taken away: a drag puts the drawing back, and nothing is under the pointer.
func (c *Chart) drawCancel() {
	c.drawIn.pressing = false
	c.drawIn.tap = fingerTap{}
	if c.drawIn.finishing { // the last press's release won't come: the drawing isn't made
		c.drawIn.finishing = false
		c.dropPlacing()
	}
	if c.drawIn.drag.on {
		c.cancelDrag()
	}
	c.setDrawHover("", -1)
}

// drawLeave is the pointer leaving the chart.
func (c *Chart) drawLeave() {
	if !c.drawIn.drag.on {
		c.setDrawHover("", -1)
	}
}

// previewAt shows the drawing in progress as the next click at pos would make it.
func (c *Chart) previewAt(sp drawings.Space, pos f32.Point, mods drawings.Mods) {
	in := &c.drawIn
	if in.placing == nil || in.placing.Set() == 0 {
		return
	}
	d, ok := in.placing.Preview(sp, c.dpIn(pos, in.placingPane), c.magnetIn(in.placingPane), mods)
	if !ok {
		return
	}
	if in.placingPane >= 0 {
		uid := in.placingUID
		d.Raw.Pane = &uid
	}
	d = c.styledPreview(d) // draw_selected.go
	c.draw.preview, c.draw.previewOn = d, true
	c.draw.previewSet = in.placing.Set()
	in.previewAt, in.previewMods = pos, mods
	c.draw.seq++
}

// preview is the drawing in progress as it is drawn, for tests.
func (c *Chart) preview() (drawings.Drawing, bool) { return c.draw.preview, c.draw.previewOn }

// Selected is the selected drawing's id.
func (c *Chart) Selected() (id string, ok bool) { return c.drawIn.selected, c.drawIn.selected != "" }

// touchDragSlop is how far a finger on a drawing goes before it drags it, in dp across and down together: a
// finger's tap is less exact than a click (clickSlop). (P): TradingView's wasn't measured.
const touchDragSlop = 10

// locked is whether d can't be moved: its own lock or Lock all.
func (c *Chart) locked(d *drawings.Drawing) bool { return d.Locked() || c.drawIn.mode.LockAll }

// hitAt is the drawing at pos, in the chart's local device pixels, as the layer last drew them: its place in
// the layer's list and the handle there, -1 for its body. The selected drawing's handles come first, then
// each drawing from the top down, its handles before its body. The drawing in progress isn't hit.
func (c *Chart) hitAt(pos f32.Point) (i, h int, ok bool) {
	d := &c.draw
	pane := c.drawPaneAt(pos)
	if pane == paneNone || !d.ok || c.drawIn.mode.HideAll { // !ok: a SetDrawings since the last build
		return 0, 0, false
	}
	// TradingView's distances (30.2), and a finger's (Task D70). Each drawing is hit in its own pane.
	touch := c.drawIn.touching()
	at, body, handle := c.dpIn(pos, pane), drawings.BodyReach, drawings.HandleReach
	if touch {
		body, handle = drawings.TouchTolerance, drawings.TouchHandle
	}
	n := min(len(d.shown), len(d.scenes), len(d.handles), len(d.panes))
	if sel := c.drawIn.selected; sel != "" {
		for k := range n {
			if dr := d.shown[k]; dr.ID() == sel && dr != &d.preview && d.panes[k] == pane {
				if h := drawings.HitHandle(d.handles[k], at, handle); h >= 0 {
					return k, h, true
				}
			}
		}
	}
	for k := n - 1; k >= 0; k-- {
		if d.shown[k] == &d.preview || d.shown[k].ID() == "" || d.panes[k] != pane {
			continue
		}
		// The touch mode shows the selected drawing's handles alone, and so hits no others.
		if !touch {
			if h := drawings.HitHandle(d.handles[k], at, handle); h >= 0 {
				return k, h, true
			}
		}
		if touch && drawings.HitCentre(&d.scenes[k], at, body) || !touch && drawings.Hit(&d.scenes[k], at, body) {
			return k, -1, true
		}
	}
	return 0, 0, false
}

// hoverAt finds what is under the pointer at pos. A control of the chart over the drawings covers them.
func (c *Chart) hoverAt(pos f32.Point) {
	if c.drawIn.drag.on {
		return
	}
	if c.onControl(pos) {
		c.setDrawHover("", -1)
		return
	}
	if i, h, ok := c.hitAt(pos); ok {
		c.setDrawHover(c.draw.shown[i].ID(), h)
		c.drawIn.hoverHint = h < 0 && drawings.HitHint(&c.draw.scenes[i], c.dpIn(pos, c.draw.panes[i]))
		return
	}
	c.setDrawHover("", -1)
}

// setDrawHover puts the drawing id and its handle h under the pointer.
func (c *Chart) setDrawHover(id string, h int) {
	in := &c.drawIn
	if id == "" {
		h = -1
	}
	if id != in.hoverID || h >= 0 {
		in.hoverHint = false
	}
	if in.hoverID != id || in.hoverHandle != h {
		in.hoverID, in.hoverHandle = id, h
		c.draw.seq++
	}
}

// pressDrawing is a press at pos with no tool armed: on a drawing it selects it and can drag it or a handle;
// elsewhere on a plot it deselects. It is true when the chart doesn't pan.
func (c *Chart) pressDrawing(pos f32.Point, touch bool) bool {
	in := &c.drawIn
	i, h, ok := c.hitAt(pos)
	if !ok {
		if c.inPlot(pos) {
			c.selectDrawing("", true)
		}
		return false
	}
	dr := c.draw.shown[i]
	// A click on the text of a selected Text or Note opens its box again (measurements 25.4), and so does a
	// click on the "Add text" of a selected line (25.1), at its release: a drag from either moves the drawing.
	k := c.draw.panes[i]
	at := c.dpIn(pos, k)
	text := h < 0 && in.selected == dr.ID() && (dr.Info != nil && drawings.AsksForText(dr.Info.ID) &&
		drawings.HitText(&c.draw.scenes[i], at) || drawings.HitHint(&c.draw.scenes[i], at))
	c.selectDrawing(dr.ID(), true)
	if c.locked(dr) {
		return false // a locked drawing pans the chart
	}
	if !touch {
		c.setDrawHover(dr.ID(), h)
	}
	in.drag = bodyDrag{on: true, touch: touch, id: dr.ID(), handle: h, pane: k, from: pos, orig: *dr, text: text}
	if sp, ok := c.spaceIn(&c.last, k); ok {
		at := c.dpIn(pos, k)
		in.drag.fromT, in.drag.fromP = sp.Time(at.X), sp.Price(at.Y)
	}
	return true
}

// dragDrawing is the press of pressDrawing dragged to pos: once it is past the slop, the drawing moves, or
// its handle, from the copy it was pressed as.
func (c *Chart) dragDrawing(pos f32.Point, mods drawings.Mods) {
	g := &c.drawIn.drag
	if !g.moved {
		slop := float64(clickSlop)
		if g.touch {
			slop = touchDragSlop
		}
		if c.within(g.from, pos, slop) {
			return
		}
		g.moved = true
	}
	sp, ok := c.spaceIn(&c.last, g.pane)
	if !ok {
		return
	}
	d := g.orig
	if g.handle < 0 {
		from := drawings.Pt{X: sp.X(g.fromT), Y: sp.Y(g.fromP)}
		if !(from.X == from.X && from.Y == from.Y) { // NaN: no place for the press's time or price
			from = c.dpIn(g.from, g.pane)
		}
		drawings.Move(&d, sp, from, c.dpIn(c.inPaneRect(pos, g.pane), g.pane))
	} else {
		drawings.DragHandle(&d, sp, g.handle, c.dpIn(pos, g.pane), c.magnetIn(g.pane), mods)
	}
	c.draw.own, c.draw.ownOn = d, true
	c.draw.seq++
	c.setReach()
}

// releaseDrawing ends a drag: a drawing that moved is reported once, and drawn from the chart's copy until
// the state brings it. A press that wasn't dragged, or a drag that ended where it began, reports nothing.
func (c *Chart) releaseDrawing() {
	g := c.drawIn.drag
	c.drawIn.drag = bodyDrag{}
	if !g.moved && g.text {
		r, _ := c.textRect(g.id)
		c.emit(DrawingEvent{Act: DrawText, ID: g.id, Drawing: g.orig.Raw, Rect: r})
		return
	}
	if !g.moved || !c.draw.ownOn {
		return
	}
	if samePoints(c.draw.own, g.orig) {
		c.draw.own, c.draw.ownOn = drawings.Drawing{}, false
		c.draw.seq++
		return
	}
	label := "move"
	if g.handle >= 0 {
		label = "change"
	}
	c.draw.ownTold = false
	c.emit(DrawingEvent{Act: DrawChanged, ID: g.id, Drawing: c.draw.own.Raw, Label: label})
}

// samePoints is whether a and b have the same points, and the same target.
func samePoints(a, b drawings.Drawing) bool {
	if len(a.Points) != len(b.Points) {
		return false
	}
	for i := range a.Points {
		if a.Points[i] != b.Points[i] {
			return false
		}
	}
	ta, tb := a.Raw.Target, b.Raw.Target
	return ta == tb || ta != nil && tb != nil && *ta == *tb
}

// cancelDrag puts a dragged drawing back where it was, and reports nothing.
func (c *Chart) cancelDrag() {
	c.drawIn.drag = bodyDrag{}
	if c.draw.ownOn {
		c.draw.own, c.draw.ownOn = drawings.Drawing{}, false
		c.draw.seq++
		c.setReach()
	}
}

// Select selects the drawing id, or nothing with "". It is false when the chart has no such drawing, and
// then the selection stays. It reports nothing: the caller knows.
func (c *Chart) Select(id string) bool {
	if id != "" && !c.hasDrawing(id) {
		return false
	}
	c.selectDrawing(id, false)
	return true
}

// hasDrawing is whether the chart has a drawing with the id: saved, its own copy or the override.
func (c *Chart) hasDrawing(id string) bool {
	d := &c.draw
	if d.ownOn && d.own.ID() == id || d.overOn && d.over.ID() == id {
		return true
	}
	for i := range d.saved {
		if d.saved[i].ID() == id {
			return true
		}
	}
	return false
}

// shownIndex is the place of drawing id in the list the layer last drew, or -1.
func (c *Chart) shownIndex(id string) int {
	d := &c.draw
	for i, dr := range d.shown {
		if dr.ID() == id && dr != &d.preview {
			return i
		}
	}
	return -1
}

// DrawingBox is the box around a drawing on screen, for what hangs from it, in device pixels at the
// chart's origin. It is false for a drawing the layer didn't draw.
func (c *Chart) DrawingBox(id string) (image.Rectangle, bool) {
	r, ok := c.drawingBox(id)
	return c.outRect(r), ok
}

// drawingBox is DrawingBox in the inner area's pixels (leftaxis.go).
func (c *Chart) drawingBox(id string) (image.Rectangle, bool) {
	d := &c.draw
	if id == "" || !d.ok {
		return image.Rectangle{}, false
	}
	for i := range min(len(d.shown), len(d.scenes)) {
		if d.shown[i].ID() != id || d.shown[i] == &d.preview {
			continue
		}
		lo, hi, ok := drawings.Bounds(&d.scenes[i])
		if !ok || i >= len(d.panes) || d.panes[i] == paneNone {
			return image.Rectangle{}, false
		}
		r := c.last.ratio
		at := paneRect(&c.last, d.panes[i]).Min
		return image.Rect(int(math.Floor(lo.X*r)), int(math.Floor(lo.Y*r)), int(math.Ceil(hi.X*r)), int(math.Ceil(hi.Y*r))).Add(image.Pt(0, at.Y)), true
	}
	return image.Rectangle{}, false
}

// drawCursor is the pointer's shape over the price pane: a hand over a drawing's body and a closed one while
// the body is dragged, the arrow over a round handle, a square handle's own; the crosshair with a tool armed
// and elsewhere (25.1).
func (c *Chart) drawCursor() pointer.Cursor {
	in := &c.drawIn
	if in.drag.on && in.drag.moved && in.drag.handle < 0 {
		return pointer.CursorGrabbing // a body being dragged, as on TradingView
	}
	if in.tool != "" || in.hoverID == "" {
		return pointer.CursorCrosshair
	}
	if in.hoverHandle < 0 && in.hoverHint {
		return pointer.CursorText // over "Add text" (25.1)
	}
	if in.hoverHandle < 0 {
		return pointer.CursorPointer
	}
	i := c.shownIndex(in.hoverID)
	if i < 0 || i >= len(c.draw.handles) || in.hoverHandle >= len(c.draw.handles[i]) {
		return pointer.CursorCrosshair
	}
	switch c.draw.handles[i][in.hoverHandle].Shape {
	case drawings.ShapeNS:
		return pointer.CursorNorthSouthResize
	case drawings.ShapeEW:
		return pointer.CursorEastWestResize
	case drawings.ShapeText:
		return pointer.CursorText
	case drawings.ShapeNWSE:
		return pointer.CursorNorthWestSouthEastResize
	case drawings.ShapeNESW:
		return pointer.CursorNorthEastSouthWestResize
	case drawings.ShapePointer:
		return pointer.CursorPointer
	}
	return pointer.CursorDefault
}

// DropDrawing drops the drawing in progress and a drag, as Esc does, but keeps the tool armed and reports
// nothing: what a change of symbol, interval or chart type does before the chart shows other bars (overview,
// decision 18).
func (c *Chart) DropDrawing() {
	c.dropPlacing()
	c.dropTransient(true)
	if c.drawIn.drag.on {
		c.cancelDrag()
	}
}

// DrawingHandles is how many handles drawing id has where the layer last drew it, and how many of them are
// square; none for a drawing it didn't draw, a locked one or a hidden one.
func (c *Chart) DrawingHandles(id string) (n, squares int) {
	i := c.shownIndex(id)
	if i < 0 || i >= len(c.draw.handles) {
		return 0, 0
	}
	for _, h := range c.draw.handles[i] {
		if !h.Off {
			n++
			if h.Square {
				squares++
			}
		}
	}
	return n, squares
}

// resetDrawings is what a new series does to the drawings' input: the drawing half placed, a drag, the
// selection, the pointer's drawing and the chart's own copy of a placed drawing go, which belong to the old
// bars; the tool stays armed.
func (c *Chart) resetDrawings() {
	c.DropDrawing()
	c.drawIn.selected = ""
	c.setDrawHover("", -1)
	if c.draw.ownOn {
		c.draw.own, c.draw.ownOn = drawings.Drawing{}, false
	}
	c.draw.seq++
}

// dropFingerPress undoes the first finger's press on the drawings, for a pinch of it and a second finger. It
// is false for a drawing the finger has dragged already, which it goes on dragging. A point it set goes when
// it was a drawing's first, with the drawing in progress; a later point stays set.
func (c *Chart) dropFingerPress() bool {
	in := &c.drawIn
	switch {
	case in.drag.on && in.drag.moved:
		return false
	case in.drag.on:
		in.drag = bodyDrag{}
	case in.tap.on: // nothing was set yet
		in.tap = fingerTap{}
		if in.placing != nil && in.placing.Set() == 0 {
			in.placing = nil
		}
	case in.pressing:
		in.pressing = false
		// The point it set goes with the drawing in progress when it was the first; a last point that waited
		// for its release (finishing) goes with the drawing too, which isn't made.
		if in.placing != nil && (in.placing.Set() <= 1 || in.finishing) {
			c.dropPlacing()
		}
		in.finishing = false
		c.dropTransient(false) // a growing box's first corner was this press
	}
	return true
}
