package chart

import (
	"image"
	"image/color"
	"math"
	"time"

	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"golang.org/x/image/math/fixed"

	"tradecraft/internal/desktop/drawings"
	"tradecraft/internal/desktop/theme"
)

// The drawings are drawn in a layer, each in its pane and cut off at it (drawpanes.go), recorded in two parts in
// one build (measurements 30.11): the saved drawings under the volume and the series (underCall), which the body
// adds between the grid and the volume, and over everything but the crosshair the selected drawing, the one
// under the pointer, the one being placed, and Measure's or Zoom in's box (overCall). The layer is recorded once
// and replayed in every frame until something it shows changes: the body (data, view, size, theme, scale), the
// drawings, the override, the selection or the drawing under the pointer. A frame in which only the pointer
// moves replays it.

// drawLayer is the drawings on the chart, the space they are drawn in and the layer's recording.
type drawLayer struct {
	times    []int64 // the display bars' times, UTC, without Data.Shift
	timesVer uint64  // the dataVer they are of
	timesOK  bool

	future    []int64 // the times of the bars to come, UTC, reaching the view and reach; nil for none
	futureKey futureKey

	// reach is the latest time of a drawing's point, which the bars to come reach; 0 without one.
	reach float64

	saved   []drawings.Drawing // SetDrawings', copied: Style keeps what it works out in the drawing
	ver     uint64             // SetDrawings' ver
	set     bool               // whether SetDrawings was called
	over    drawings.Drawing   // the override, while overOn
	overOn  bool
	own     drawings.Drawing // the chart's own copy, while ownOn: a drawing it placed or one being dragged
	ownOn   bool
	ownTold bool // DrawingEvents has handed out the event of it since
	// preview is the drawing in progress, while previewOn, of which previewSet points are set.
	preview    drawings.Drawing
	previewOn  bool
	previewSet int
	// trans is Measure's or Zoom in's box, while transOn, drawn over everything (measure.go).
	trans   drawings.Drawing
	transOn bool
	seq     uint64 // goes up with every change of what is drawn that ver doesn't count

	shown   []*drawings.Drawing // what the last build drew: saved, with the override in its place or after them
	scenes  []drawings.Scene    // their scenes, kept for the next build and for hit testing
	handles [][]drawings.Handle // and their handles; none for a locked drawing
	panes   []int               // and their panes: -1 for the price pane, k for frame.panes[k], paneNone for none
	// byPane is the last build's drawings with something to draw, by their place in shown: for each part of the
	// layer (0 under the series, 1 over them) and each pane (0 the price pane, k+1 for frame.panes[k]).
	byPane [2][][]int

	ops       op.Ops    // the layer's recording
	underCall op.CallOp // its part under the volume and the series, which addBody adds
	overCall  op.CallOp // and its part over them, which addDrawings adds
	key       layerKey
	ok        bool
	builds    int

	sd          sceneDraw               // buffers for drawing scenes
	textCache   textCache               // the labels' lines, laid out (render_scene.go)
	fillCols    map[fillKey]color.NRGBA // the fills' colours as drawn (fillColour)
	figureCells map[int]fixed.Int26_6   // the widest digit at each size, for labels (figuresLabel)

	labels markLabels // the marks' labels on the axes (draw_axis.go)

	// recording keeps what the layer draws in shapes and axisMarks, for tests, which set it.
	recording bool
	shapes    []shapeRec    // what the last build drew
	took      time.Duration // and how long it took
	axisMarks []axisMarkRec // what the last frame drew on the axes
}

// layerKey is everything the layer is drawn from.
type layerKey struct {
	body bodyKey
	ver  uint64 // drawLayer.ver
	seq  uint64 // drawLayer.seq
}

// SetDrawings gives the chart the symbol's drawings, in the order they are saved: later ones are on top.
// ver changes whenever they do; a call with the ver the chart has changes nothing. The chart keeps a copy of
// the slice and doesn't change ds.
func (c *Chart) SetDrawings(ds []drawings.Drawing, ver uint64) {
	d := &c.draw
	if d.set && ver == d.ver {
		return
	}
	d.saved = append(d.saved[:0], ds...)
	d.ver, d.set = ver, true
	// A drawing that went while it was dragged, removed by another window or by ⌫, goes from the chart too:
	// the drag ends, and its release reports nothing. So does the drag of one that another window locked
	// meanwhile, which stays where it was: a locked drawing doesn't move.
	if in := &c.drawIn; in.drag.on && (!c.savedHas(in.drag.id) || c.savedLocked(in.drag.id)) {
		c.cancelDrag()
	}
	// The chart's own copy goes once the caller has read its event: the state has it now, or never will. One
	// whose points the state has goes before that.
	if d.ownOn && !c.drawIn.drag.on && (d.ownTold || c.savedAs(d.own)) {
		d.own, d.ownOn = drawings.Drawing{}, false
	}
	// Hit testing waits for the next build, whose scenes are of these drawings.
	d.ok = false
	in := &c.drawIn
	if in.selected != "" && !c.hasDrawing(in.selected) {
		in.selected = ""
	}
	if in.hoverID != "" && !c.hasDrawing(in.hoverID) {
		c.setDrawHover("", -1)
	}
	c.setReach()
}

// DrawingBuilds is how often Layout built the layer's operations, for tests.
func (c *Chart) DrawingBuilds() int { return c.draw.builds }

// Override has the chart draw d in place of the saved drawing with its id, or as one more drawing when none
// has it, until ClearOverride. The chart uses it itself for a drag in progress and for a drawing it has just
// placed; the shell uses it for changes that aren't written yet (the dialog, a slider, the text box).
func (c *Chart) Override(d drawings.Drawing) {
	c.draw.over, c.draw.overOn = d, true
	c.draw.seq++
	c.setReach()
}

// ClearOverride draws the saved drawings as they are.
func (c *Chart) ClearOverride() {
	if !c.draw.overOn {
		return
	}
	c.draw.over, c.draw.overOn = drawings.Drawing{}, false
	c.draw.seq++
	c.setReach()
}

// setReach makes the space's bars to come reach the latest point of the drawings.
func (c *Chart) setReach() {
	d := &c.draw
	reach := 0.0
	add := func(ds *drawings.Drawing) {
		for _, p := range ds.Points {
			reach = math.Max(reach, p.Time)
		}
	}
	for i := range d.saved {
		add(&d.saved[i])
	}
	if d.overOn {
		add(&d.over)
	}
	if d.ownOn {
		add(&d.own)
	}
	d.reach = reach
}

// hasDrawings is whether there is anything for the layer to draw.
func (d *drawLayer) hasDrawings() bool {
	return len(d.saved) > 0 || d.overOn || d.ownOn || d.previewOn || d.transOn
}

// addDrawings adds the layer's part over the series for the frame in c.last to gtx.Ops, after the body,
// recording the layer again if something it shows changed. A chart without drawings adds nothing.
func (c *Chart) addDrawings(gtx layout.Context) {
	if c.prepareDrawings(gtx) {
		c.draw.overCall.Add(gtx.Ops)
	}
}

// isOver is whether drawing i of the layer's list is drawn over the series: the selected one, the one under
// the pointer, the one being placed, and Measure's or Zoom in's box (30.11).
func (c *Chart) isOver(i int) bool {
	d, in := &c.draw, &c.drawIn
	dr := d.shown[i]
	if dr == &d.preview || dr == &d.trans {
		return true
	}
	id := dr.ID()
	return id != "" && (id == in.selected || id == in.hoverID && !in.touching())
}

// prepareDrawings records the layer again for the frame in c.last if something it shows changed, and is
// whether there is a layer. addBody calls it before the axes' labels, which the marks' bands are under.
func (c *Chart) prepareDrawings(gtx layout.Context) bool {
	d := &c.draw
	if !d.hasDrawings() {
		if d.ok || len(d.shown) > 0 {
			d.shown, d.scenes, d.handles = d.shown[:0], d.scenes[:0], d.handles[:0]
			d.ok = false
		}
		return false
	}
	k := layerKey{c.bodyKey, d.ver, d.seq}
	if d.ok && k == d.key {
		return true
	}
	// The drawing in progress follows a zoom, a pan or a live bar as it follows the pointer.
	if in := &c.drawIn; in.placing != nil && d.previewOn && k.body != d.key.body {
		if sp, ok := c.spaceIn(&c.last, in.placingPane); ok {
			c.previewAt(sp, in.previewAt, in.previewMods)
			k.seq = d.seq
		}
	}
	c.buildDrawings(gtx)
	// The build may have found another drawing under the pointer (rehover), which it drew as such: the key
	// is of what it drew, so that the second call of this frame (addDrawings) builds nothing, after the body
	// has added the build's part under the series.
	k.seq = d.seq
	d.key, d.ok = k, true
	return true
}

// rehover finds what is under the pointer once a new drawing is in the scenes, so that the pointer's shape
// follows a placement at once, not at the next move, and is false when that is what it was. The scenes are
// the new ones; the build records them after this, once.
func (c *Chart) rehover() bool {
	in, d := &c.drawIn, &c.draw
	if !in.rehover {
		return false
	}
	in.rehover = false
	if !c.hovering {
		return false
	}
	seq := d.seq
	ok := d.ok
	d.ok = true // hitAt reads the scenes, which are this build's
	c.hoverAt(c.hover)
	d.ok = ok
	return d.seq != seq
}

// savedAs is whether a saved drawing has d's id and points.
func (c *Chart) savedAs(own drawings.Drawing) bool {
	for i := range c.draw.saved {
		if s := &c.draw.saved[i]; s.ID() == own.ID() && samePoints(*s, own) {
			return true
		}
	}
	return false
}

// buildDrawings records the layer: each drawing's scene in its pane's space (drawpanes.go), drawn pane by pane in
// the list's order inside that pane, with the handles of the drawings there.
func (c *Chart) buildDrawings(gtx layout.Context) {
	d := &c.draw
	f := &c.last
	d.builds++
	if d.recording { // how long the build in Layout takes, for TestDrawingsOpBuildBudget
		start := time.Now()
		defer func() { d.took = time.Since(start) }()
	}
	d.ops.Reset()
	d.textCache.trim()
	d.shapes = d.shapes[:0]
	d.underCall, d.overCall = op.CallOp{}, op.CallOp{}
	d.list()
	if _, ok := c.space(f); !ok {
		d.panes = resize(d.panes, len(d.shown))
		for i := range d.panes {
			d.panes[i] = paneNone
		}
		return
	}
	rec := gtx
	rec.Ops = &d.ops
	look := drawings.Look{Dark: c.Theme.Tokens.Name == theme.Dark.Name, LastClose: math.NaN(), LastIndex: f.lineIdx, Data: c.dataVer}
	if f.lineIdx >= 0 {
		look.LastClose = c.disp.bars[f.lineIdx].Close
	}
	if c.drawIn.mode.HideAll {
		d.shown = d.shown[:0]
	}
	in := &c.drawIn
	spaces := map[int]drawings.Space{}
	scenes := func() {
		d.scenes = resize(d.scenes, len(d.shown))
		d.handles = resize(d.handles, len(d.shown))
		d.panes = resize(d.panes, len(d.shown))
		for i, dr := range d.shown {
			s := &d.scenes[i]
			s.Reset()
			d.handles[i] = d.handles[i][:0]
			k, ok := c.drawingPane(f, dr)
			var sp drawings.Space
			if ok {
				if sp, ok = spaces[k]; !ok {
					if sp, ok = c.spaceIn(f, k); ok {
						spaces[k] = sp
					}
				}
			}
			if !ok {
				d.panes[i] = paneNone
				continue
			}
			d.panes[i] = k
			id := dr.ID()
			look.Selected, look.Hover, look.Preview = id != "" && id == in.selected, id != "" && id == in.hoverID, dr == &d.preview
			look.Hover = look.Hover || look.Selected && in.finger // a finger has no hover (setFinger)
			look.Locked = dr != &d.preview && c.locked(dr)
			drawings.Build(dr, sp, look, s)
			if dr == &d.preview || !c.locked(dr) { // Lock all leaves the drawing in progress its handles
				d.handles[i] = drawings.HandlesOf(dr, sp, d.handles[i])
			}
		}
	}
	scenes()
	// A placement's drawing may have come under the pointer, or put another there: what is drawn over the
	// series and how depends on it, so the scenes are made again before they are recorded, once.
	if c.rehover() {
		scenes()
	}
	// Each part is drawn pane by pane: a pane's drawings of that part in the list's order, cut off at the pane.
	// The list is sorted into the parts and panes once (byPane), without the scenes that have nothing to draw.
	for part := range d.byPane {
		d.byPane[part] = resize(d.byPane[part], len(f.panes)+1)
		for k := range d.byPane[part] {
			d.byPane[part][k] = d.byPane[part][k][:0]
		}
	}
	for i := range d.shown {
		if k := d.panes[i]; k != paneNone && !d.scenes[i].Empty() {
			part := 0
			if c.isOver(i) {
				part = 1
			}
			d.byPane[part][k+1] = append(d.byPane[part][k+1], i)
		}
	}
	for part, over := range [2]bool{false, true} {
		m := op.Record(&d.ops)
		for k := -1; k < len(f.panes); k++ {
			in := d.byPane[part][k+1]
			if len(in) == 0 && !(over && c.handlesIn(k)) {
				continue
			}
			r := paneRect(f, k)
			off := op.Offset(r.Min).Push(&d.ops)
			inPane := clip.Rect(image.Rectangle{Max: r.Size()}).Push(&d.ops)
			sc := sceneCtx{c: c, gtx: rec, ratio: f.ratio, pw: float32(r.Dx()), ph: float32(r.Dy()), off: layout.FPt(r.Min), over: over, series: k < 0}
			for _, i := range in {
				c.drawScene(&sc, &d.scenes[i], d.shown[i].Typing)
			}
			sc.flush()
			if over { // the handles are the selected drawing's, the hovered one's and the preview's
				c.drawHandles(&sc, k)
			}
			inPane.Pop()
			off.Pop()
		}
		c.drawPaneLines(rec, f, over)
		if over {
			d.overCall = m.Stop()
		} else {
			d.underCall = m.Stop()
		}
	}
	c.askText()
}

// handlesIn is whether a drawing in pane k has handles to draw though its scene is empty: the drawing in
// progress before its first line, or a selected one whose tool draws nothing in the pane.
func (c *Chart) handlesIn(k int) bool {
	d, in := &c.draw, &c.drawIn
	for i, dr := range d.shown {
		if d.panes[i] != k || len(d.handles[i]) == 0 {
			continue
		}
		if id := dr.ID(); dr == &d.preview || id != "" && (id == in.selected || id == in.hoverID) {
			return true
		}
	}
	return false
}

// drawPaneLines draws the lines of the scenes that go on through the panes (drawings.Line.Panes) once more in
// each of the other panes: at the same x, from the pane's top to its bottom, with the dashes starting at its top,
// as the crosshair's vertical line is drawn. over says which part of the layer: the drawings drawn over the
// series or those under them. Each pane cuts off what is outside it, so nothing is drawn on the separators
// between them. A Vertical line placed in an indicator's pane goes through the price pane too.
func (c *Chart) drawPaneLines(gtx layout.Context, f *frame, over bool) {
	d := &c.draw
	if len(f.panes) == 0 {
		return
	}
	n := min(len(d.scenes), len(d.shown), len(d.panes))
	has := false
	for i := range d.scenes[:n] {
		for _, l := range d.scenes[i].Lines {
			has = has || l.Panes && d.panes[i] != paneNone && c.isOver(i) == over
		}
	}
	if !has {
		return
	}
	for k := -1; k < len(f.panes); k++ {
		r := paneRect(f, k)
		if r.Empty() {
			continue
		}
		off := op.Offset(r.Min).Push(gtx.Ops)
		cl := clip.Rect(image.Rectangle{Max: r.Size()}).Push(gtx.Ops)
		sc := sceneCtx{c: c, gtx: gtx, ratio: f.ratio, pw: float32(r.Dx()), ph: float32(r.Dy()), off: layout.FPt(r.Min), over: over}
		h := float64(r.Dy()) / f.ratio
		for i := range d.scenes[:n] {
			if d.panes[i] == k || d.panes[i] == paneNone || c.isOver(i) != over {
				continue
			}
			for _, l := range d.scenes[i].Lines {
				if !l.Panes {
					continue
				}
				l.A, l.B, l.Phase, l.Head = drawings.Pt{X: l.A.X, Y: 0}, drawings.Pt{X: l.A.X, Y: h}, 0, 0
				sc.line(&l)
			}
		}
		sc.flush()
		cl.Pop()
		off.Pop()
	}
}

// drawHandles draws the handles of the drawing under the pointer at the hover size, of the selected one at
// the selected size, with a ring around the one under the pointer, and of the drawing in progress on the
// points that are set (25.3). The touch mode shows the selected drawing's alone. It draws those of the drawings in
// pane k.
func (c *Chart) drawHandles(sc *sceneCtx, k int) {
	d, in := &c.draw, &c.drawIn
	for i, dr := range d.shown {
		if i >= len(d.panes) || d.panes[i] != k {
			continue
		}
		id := dr.ID()
		hs := d.handles[i]
		selected := id != "" && id == in.selected
		switch {
		case dr == &d.preview:
			hs, selected = hs[:min(len(hs), d.previewSet)], true
		case selected:
		case id != "" && id == in.hoverID && !in.touching():
		default:
			continue
		}
		for k, h := range hs {
			if h.Off {
				continue
			}
			ring := id != "" && id == in.hoverID && k == in.hoverHandle
			sc.handle(h, selected, ring)
		}
	}
}

// list puts in shown the drawings to draw: the saved ones, with the chart's own copy or else the override in
// place of the one with its id, then those of the two that no saved drawing has, then the drawing in
// progress, then Measure's or Zoom in's box.
func (d *drawLayer) list() {
	d.shown = d.shown[:0]
	ownPlaced, overPlaced := false, false
	for i := range d.saved {
		dr := &d.saved[i]
		switch id := dr.ID(); {
		case id == "":
		case d.ownOn && !ownPlaced && id == d.own.ID():
			dr, ownPlaced = &d.own, true
		case d.overOn && !overPlaced && id == d.over.ID():
			dr, overPlaced = &d.over, true
		}
		d.shown = append(d.shown, dr)
	}
	if d.ownOn && !ownPlaced {
		d.shown = append(d.shown, &d.own)
	}
	if d.overOn && !overPlaced && !(d.ownOn && d.own.ID() == d.over.ID()) {
		d.shown = append(d.shown, &d.over)
	}
	if d.previewOn {
		d.shown = append(d.shown, &d.preview)
	}
	if d.transOn {
		d.shown = append(d.shown, &d.trans)
	}
}

// savedLocked is whether the saved drawing id is locked.
func (c *Chart) savedLocked(id string) bool {
	d := &c.draw
	for i := range d.saved {
		if d.saved[i].ID() == id {
			return d.saved[i].Locked()
		}
	}
	return false
}

// savedHas is whether a saved drawing, or the override, has the id.
func (c *Chart) savedHas(id string) bool {
	d := &c.draw
	if d.overOn && d.over.ID() == id {
		return true
	}
	for i := range d.saved {
		if d.saved[i].ID() == id {
			return true
		}
	}
	return false
}
