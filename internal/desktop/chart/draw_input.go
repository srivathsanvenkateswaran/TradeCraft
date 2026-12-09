package chart

import (
	"image"

	"gioui.org/f32"
	"gioui.org/io/key"

	"tradecraft/internal/desktop/drawings"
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
}

// drawInput is the pointer's state among the drawings.
type drawInput struct {
	mode     DrawMode
	tool     string             // the armed tool, "" for none
	placing  *drawings.Placing  // the drawing in progress, nil before its first point
	pressing bool               // a press that set a point is down: its drag moves the preview
	selected string             // the selected drawing's id
	events   []DrawingEvent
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
	return true
}

// Tool is the armed tool, "" for none.
func (c *Chart) Tool() string { return c.drawIn.tool }

// DrawingEvents is what happened since the last call, in order.
func (c *Chart) DrawingEvents() []DrawingEvent {
	evs := c.drawIn.events
	c.drawIn.events = nil
	return evs
}

func (c *Chart) emit(e DrawingEvent) { c.drawIn.events = append(c.drawIn.events, e) }

// CancelDrawing is Esc: it drops the drawing in progress and disarms, else disarms, else deselects. It
// says whether it did anything.
func (c *Chart) CancelDrawing() bool {
	in := &c.drawIn
	switch {
	case in.tool != "":
		c.dropPlacing()
		in.tool = ""
		c.emit(DrawingEvent{Act: ToolDone})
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
	in.placing, in.pressing = nil, false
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
// that isn't built or takes more than one click, and for a position outside the price pane's plot.
func (c *Chart) PlaceAt(id string, at f32.Point) bool {
	info, ok := drawings.InfoOf(id)
	if !ok || info.Clicks != 1 || c.NewID == nil || !c.inPricePlot(at) {
		return false
	}
	sp, ok := c.space(&c.last)
	if !ok {
		return false
	}
	p, ok := drawings.Start(id)
	if !ok || !p.Click(sp, c.dp(at), c.drawIn.mode.Magnet, drawings.Mods{}) {
		return false
	}
	return c.finishPlacing(p, sp)
}

// finishPlacing saves what p placed: the chart reports it, selects it and draws its own copy until the
// state brings it.
func (c *Chart) finishPlacing(p *drawings.Placing, sp drawings.Space) bool {
	raw, ok := p.Finish(sp, c.NewID())
	if !ok {
		return false
	}
	d, ok := drawings.Decode(raw)
	if !ok {
		return false
	}
	c.draw.own, c.draw.ownOn = d, true
	c.draw.seq++
	c.emit(DrawingEvent{Act: DrawCreated, ID: d.ID(), Drawing: raw})
	c.selectDrawing(d.ID(), true)
	return true
}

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
func (c *Chart) drawPress(pos f32.Point, mods drawings.Mods) bool {
	in := &c.drawIn
	if in.tool == "" {
		return false
	}
	if !c.inPricePlot(pos) {
		return false
	}
	sp, ok := c.space(&c.last)
	if !ok || c.NewID == nil {
		return true // nothing to place on, or nothing to name it with: the tool stays armed
	}
	if in.placing == nil {
		if in.placing, ok = drawings.Start(in.tool); !ok {
			return true
		}
	}
	if !in.placing.Click(sp, c.dp(pos), in.mode.Magnet, mods) {
		in.pressing = in.placing.Set() > 0
		c.previewAt(sp, pos, mods)
		return true
	}
	p := in.placing
	c.dropPlacing()
	c.finishPlacing(p, sp)
	if !in.mode.Keep {
		in.tool = ""
		c.emit(DrawingEvent{Act: ToolDone})
	}
	return true
}

// drawDrag is a drag to pos of what drawPress took. It is false when it took nothing.
func (c *Chart) drawDrag(pos f32.Point, mods drawings.Mods) bool {
	if !c.drawIn.pressing {
		return false
	}
	if sp, ok := c.space(&c.last); ok {
		c.previewAt(sp, pos, mods)
	}
	return true
}

// drawRelease ends what drawPress took. It is false when it took nothing.
func (c *Chart) drawRelease(pos f32.Point, mods drawings.Mods) bool {
	if !c.drawIn.pressing {
		return false
	}
	c.drawIn.pressing = false
	return true
}

// drawMove is the pointer moving to pos with no button down: the drawing in progress follows it.
func (c *Chart) drawMove(pos f32.Point, mods drawings.Mods) {
	if c.drawIn.placing == nil || !c.inPricePlot(pos) {
		return
	}
	if sp, ok := c.space(&c.last); ok {
		c.previewAt(sp, pos, mods)
	}
}

// drawCancel is the pointer taken away.
func (c *Chart) drawCancel() { c.drawIn.pressing = false }

// previewAt shows the drawing in progress as the next click at pos would make it.
func (c *Chart) previewAt(sp drawings.Space, pos f32.Point, mods drawings.Mods) {
	in := &c.drawIn
	if in.placing == nil || in.placing.Set() == 0 {
		return
	}
	d, ok := in.placing.Preview(sp, c.dp(pos), in.mode.Magnet, mods)
	if !ok {
		return
	}
	c.draw.preview, c.draw.previewOn = d, true
	c.draw.previewSet = in.placing.Set()
	c.draw.seq++
}

// preview is the drawing in progress as it is drawn, for tests.
func (c *Chart) preview() (drawings.Drawing, bool) { return c.draw.preview, c.draw.previewOn }

// Selected is the selected drawing's id.
func (c *Chart) Selected() (id string, ok bool) { return c.drawIn.selected, c.drawIn.selected != "" }
