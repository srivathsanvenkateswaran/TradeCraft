package chart

import (
	"strconv"
	"testing"

	"gioui.org/f32"
	"gioui.org/io/key"
	"gioui.org/io/pointer"

	"tradecraft/internal/desktop/drawings"
)

// drawMouse is a mouse on a chart of testChart's bars that makes ids for new drawings.
func drawMouse(t *testing.T) *mouse {
	t.Helper()
	c := testChart()
	n := 0
	c.NewID = func() string { n++; return "new" + strconv.Itoa(n) }
	return newMouse(c)
}

// at is where bar i's middle and price p are, in the device pixels the mouse sends.
func (m *mouse) at(i int, p float64) (float32, float32) {
	f := &m.c.last
	return float32(f.view.X(float64(i)) * f.ratio), float32(f.ps.Y(p) * f.ratio)
}

// pressAt presses and lets go at bar i and price p.
func (m *mouse) pressAt(i int, p float64) {
	x, y := m.at(i, p)
	m.click(x, y)
}

// sendMods is send with modifiers.
func (m *mouse) sendMods(k pointer.Kind, b pointer.Buttons, x, y float32, mods key.Modifiers) {
	m.r.Queue(pointer.Event{Kind: k, Source: pointer.Mouse, Buttons: b, Position: win(x, y), Time: m.now, Modifiers: mods})
	m.frame()
}

// acts is the kinds of evs.
func acts(evs []DrawingEvent) []DrawAct {
	out := make([]DrawAct, len(evs))
	for i, e := range evs {
		out[i] = e.Act
	}
	return out
}

func sameActs(a, b []DrawAct) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

// decoded is the drawing of a DrawCreated or DrawChanged event.
func decoded(t *testing.T, e DrawingEvent) drawings.Drawing {
	t.Helper()
	d, ok := drawings.Decode(e.Drawing)
	if !ok {
		t.Fatalf("the event's drawing doesn't decode: %+v", e.Drawing)
	}
	return d
}

// Two presses place a Trendline on those bars at the pointer's prices; the tool disarms and the drawing is
// selected.
func TestArmAndPlaceATrendline(t *testing.T) {
	m := drawMouse(t)
	c := m.c
	if !c.ArmTool("trend") || c.Tool() != "trend" {
		t.Fatal("Trendline didn't arm")
	}
	m.pressAt(1950, 100)
	if evs := c.DrawingEvents(); len(evs) != 0 {
		t.Fatalf("the first press: %+v", evs)
	}
	m.pressAt(1980, 104)
	evs := c.DrawingEvents()
	if !sameActs(acts(evs), []DrawAct{DrawCreated, DrawSelected, ToolDone}) {
		t.Fatalf("the events are %v", acts(evs))
	}
	d := decoded(t, evs[0])
	if d.ID() != "new1" || evs[0].ID != "new1" || evs[1].ID != "new1" {
		t.Errorf("ids %q, %q, %q", d.ID(), evs[0].ID, evs[1].ID)
	}
	want := []drawings.Point{{Time: barTime(c, 1950), Price: c.last.ps.Price(c.last.ps.Y(100))}, {Time: barTime(c, 1980), Price: c.last.ps.Price(c.last.ps.Y(104))}}
	for i, p := range d.Points {
		if p.Time != want[i].Time || !near01(p.Price, want[i].Price) {
			t.Errorf("point %d is %+v, want %+v", i, p, want[i])
		}
	}
	if c.Tool() != "" {
		t.Errorf("the tool is still %q", c.Tool())
	}
	if id, ok := c.Selected(); !ok || id != "new1" {
		t.Errorf("selected %q, %v", id, ok)
	}
}

// With Keep the tool stays armed and the next two presses make another drawing.
func TestKeepStaysArmed(t *testing.T) {
	m := drawMouse(t)
	c := m.c
	c.SetDrawMode(DrawMode{Keep: true})
	c.ArmTool("trend")
	m.pressAt(1950, 100)
	m.pressAt(1980, 104)
	if a := acts(c.DrawingEvents()); !sameActs(a, []DrawAct{DrawCreated, DrawSelected}) {
		t.Fatalf("the events are %v", a)
	}
	if c.Tool() != "trend" {
		t.Fatalf("the tool is %q", c.Tool())
	}
	m.pressAt(1940, 99)
	m.pressAt(1960, 101)
	evs := c.DrawingEvents()
	if len(evs) == 0 || evs[0].Act != DrawCreated || evs[0].ID != "new2" {
		t.Errorf("the second drawing's events are %+v", evs)
	}
}

// A press that is dragged sets one point and shows the preview to the pointer; the chart doesn't pan; the
// next press finishes the drawing.
func TestPressAndDragSetsOnePoint(t *testing.T) {
	m := drawMouse(t)
	c := m.c
	c.ArmTool("trend")
	view := c.view
	x, y := m.at(1950, 100)
	m.press(x, y)
	m.drag(x+100, y+40)
	m.release(x+100, y+40)
	if evs := c.DrawingEvents(); len(evs) != 0 {
		t.Fatalf("the events are %+v", evs)
	}
	if c.view != view {
		t.Error("the chart panned")
	}
	pv, ok := c.preview()
	if !ok || len(pv.Points) != 2 {
		t.Fatalf("no preview: %+v", pv)
	}
	if want := barTime(c, c.view.IndexAt(float64(x+100)/2)); pv.Points[1].Time != want {
		t.Errorf("the preview ends at %v, the pointer's bar is at %v", pv.Points[1].Time, want)
	}
	if want := c.last.ps.Price(float64(y+40) / 2); !near01(pv.Points[1].Price, want) {
		t.Errorf("the preview ends at %v, the pointer's price is %v", pv.Points[1].Price, want)
	}
	m.pressAt(1990, 101)
	if a := acts(c.DrawingEvents()); len(a) == 0 || a[0] != DrawCreated {
		t.Errorf("the next press: %v", a)
	}
}

// The wheel zooms while a tool is armed, and the tool stays armed.
func TestTheWheelZoomsWhileArmed(t *testing.T) {
	m := drawMouse(t)
	c := m.c
	c.ArmTool("trend")
	spacing := c.view.Spacing
	m.r.Queue(pointer.Event{Kind: pointer.Scroll, Source: pointer.Mouse, Position: win(400, 300), Scroll: f32.Pt(0, -100)})
	m.frame()
	if c.view.Spacing == spacing || c.Tool() != "trend" {
		t.Errorf("spacing %v (was %v), tool %q", c.view.Spacing, spacing, c.Tool())
	}
}

// Esc after the first point drops the drawing and disarms.
func TestEscDropsTheDrawingInProgress(t *testing.T) {
	m := drawMouse(t)
	c := m.c
	c.ArmTool("trend")
	m.pressAt(1950, 100)
	if !c.CancelDrawing() {
		t.Fatal("CancelDrawing did nothing")
	}
	if a := acts(c.DrawingEvents()); !sameActs(a, []DrawAct{ToolDone}) {
		t.Errorf("the events are %v", a)
	}
	if _, ok := c.preview(); ok || c.Tool() != "" {
		t.Error("the drawing in progress is still there, or the tool armed")
	}
	m.pressAt(1980, 104)
	if evs := c.DrawingEvents(); len(evs) != 0 {
		t.Errorf("a press after Esc: %+v", evs)
	}
}

func TestEscDisarms(t *testing.T) {
	m := drawMouse(t)
	c := m.c
	c.ArmTool("trend")
	if !c.CancelDrawing() || c.Tool() != "" {
		t.Fatal("Esc didn't disarm")
	}
	if a := acts(c.DrawingEvents()); !sameActs(a, []DrawAct{ToolDone}) {
		t.Errorf("the events are %v", a)
	}
	if c.CancelDrawing() {
		t.Error("a second Esc did something")
	}
}

func TestEscDeselects(t *testing.T) {
	m := drawMouse(t)
	c := m.c
	c.ArmTool("trend")
	m.pressAt(1950, 100)
	m.pressAt(1980, 104)
	c.DrawingEvents()
	if !c.CancelDrawing() {
		t.Fatal("Esc did nothing with a drawing selected")
	}
	if evs := c.DrawingEvents(); len(evs) != 1 || evs[0].Act != DrawSelected || evs[0].ID != "" {
		t.Errorf("the events are %+v", evs)
	}
	if _, ok := c.Selected(); ok {
		t.Error("still selected")
	}
}

// Shift holds a second point at 15° to the first one's price, to the bit.
func TestShiftGivesAFlatLine(t *testing.T) {
	m := drawMouse(t)
	c := m.c
	c.ArmTool("trend")
	m.pressAt(1950, 100)
	x0, y0 := m.at(1950, 100)
	x, y := x0+200, y0-54 // about 15° up
	m.sendMods(pointer.Press, pointer.ButtonPrimary, x, y, key.ModShift)
	m.sendMods(pointer.Release, 0, x, y, key.ModShift)
	evs := c.DrawingEvents()
	if len(evs) == 0 || evs[0].Act != DrawCreated {
		t.Fatalf("the events are %+v", evs)
	}
	d := decoded(t, evs[0])
	if d.Points[0].Price != d.Points[1].Price {
		t.Errorf("the prices are %v and %v", d.Points[0].Price, d.Points[1].Price)
	}
}

// The strong magnet puts a point 30 dp over a bar's high on the high.
func TestTheMagnetSnapsANewPoint(t *testing.T) {
	m := drawMouse(t)
	c := m.c
	c.SetDrawMode(DrawMode{Magnet: drawings.Magnet{On: true, Mode: drawings.MagnetStrong}})
	c.ArmTool("trend")
	high := c.disp.bars[1950].High
	x, y := m.at(1950, high)
	m.click(x, y-60)
	m.pressAt(1980, 104)
	evs := c.DrawingEvents()
	if len(evs) == 0 {
		t.Fatal("nothing placed")
	}
	if p := decoded(t, evs[0]).Points[0].Price; p != high {
		t.Errorf("the point's price is %v, the high %v", p, high)
	}
}

// ⌘ (Ctrl elsewhere) turns the magnet on for one point while it is off.
func TestCommandFlipsTheMagnet(t *testing.T) {
	m := drawMouse(t)
	c := m.c
	c.SetDrawMode(DrawMode{Magnet: drawings.Magnet{Mode: drawings.MagnetStrong}})
	c.ArmTool("trend")
	high := c.disp.bars[1950].High
	x, y := m.at(1950, high)
	m.sendMods(pointer.Press, pointer.ButtonPrimary, x, y-60, key.ModShortcut)
	m.sendMods(pointer.Release, 0, x, y-60, key.ModShortcut)
	m.pressAt(1980, 104)
	evs := c.DrawingEvents()
	if len(evs) == 0 {
		t.Fatal("nothing placed")
	}
	if p := decoded(t, evs[0]).Points[0].Price; p != high {
		t.Errorf("the point's price is %v, the high %v", p, high)
	}
}

// Without bars a press places nothing and the tool stays armed.
func TestAClickWithoutBarsPlacesNothing(t *testing.T) {
	c := New(shaper, Dark)
	c.NewID = func() string { return "x" }
	c.SetSeries(&Data{Symbol: "TEST:X", Tf: "1h"})
	m := newMouse(c)
	if !c.ArmTool("trend") {
		t.Fatal("Trendline didn't arm")
	}
	for range 3 {
		m.click(400, 300)
	}
	if evs := c.DrawingEvents(); len(evs) != 0 || c.Tool() != "trend" {
		t.Errorf("events %+v, tool %q", evs, c.Tool())
	}
	if _, ok := c.preview(); ok {
		t.Error("a drawing in progress")
	}
	if c.PlaceAt("trend", f32.Pt(400, 300)) {
		t.Error("PlaceAt placed something without bars")
	}
}

// A press in an indicator's pane, or on an axis, places nothing.
func TestAPressInAnIndicatorPanePlacesNothing(t *testing.T) {
	m := drawMouse(t)
	c := m.c
	c.SetStudies([]Study{macdStudy(2000, 1)})
	m.frame()
	c.ArmTool("trend")
	p := c.last.panes[0].rect
	m.click(400, float32(p.Min.Y+p.Dy()/2))
	m.click(400, float32(p.Min.Y+p.Dy()/2+20))
	m.click(axisX, 300)
	m.click(400, axisY)
	if evs := c.DrawingEvents(); len(evs) != 0 {
		t.Errorf("the events are %+v", evs)
	}
	if _, ok := c.preview(); ok {
		t.Error("a drawing in progress")
	}
}

// The new drawing is drawn in the frame after the last press, before the state brings it.
func TestTheNewDrawingShowsBeforeTheStateHasIt(t *testing.T) {
	m := drawMouse(t)
	c := m.c
	c.ArmTool("trend")
	m.pressAt(1950, 100)
	m.pressAt(1980, 104)
	m.frame()
	if l := shapesOf(c, shapeLine); len(l) != 1 {
		t.Fatalf("%d lines in the layer", len(l))
	}
	evs := c.DrawingEvents()
	d := decoded(t, evs[0])
	c.SetDrawings([]drawings.Drawing{d}, 1)
	m.frame()
	if l := shapesOf(c, shapeLine); len(l) != 1 {
		t.Fatalf("%d lines once the state has it", len(l))
	}
	if c.draw.ownOn {
		t.Error("the chart still draws its own copy")
	}
}

func TestArmAnUnbuiltTool(t *testing.T) {
	m := drawMouse(t)
	c := m.c
	t.Cleanup(drawings.Unbuild("note")) // listed, and not built for this test
	if c.ArmTool("pitchfork") || c.ArmTool("note") || c.Tool() != "" {
		t.Errorf("an unbuilt tool armed: %q", c.Tool())
	}
	c.ArmTool("trend")
	if c.ArmTool("note") || c.Tool() != "trend" {
		t.Errorf("arming an unbuilt tool changed the armed one: %q", c.Tool())
	}
	if !c.ArmTool("") || c.Tool() != "" {
		t.Error(`ArmTool("") didn't disarm`)
	}
}

// PlaceAt places a one-click tool at once, and needs NewID.
func TestPlaceAtNeedsANewID(t *testing.T) {
	t.Cleanup(drawings.Override("hline", drawings.Behaviour{Build: func(d *drawings.Drawing, sp drawings.Space, _ drawings.Look, out *drawings.Scene) {
		y := sp.Y(d.Points[0].Price)
		out.Lines = append(out.Lines, drawings.Line{A: drawings.Pt{X: 0, Y: y}, B: drawings.Pt{X: sp.Size().X, Y: y}, Color: red, Width: 1, Body: true})
	}}))
	m := drawMouse(t)
	c := m.c
	x, y := m.at(1950, 100)
	c.NewID = nil
	if c.PlaceAt("hline", f32.Pt(x, y)) {
		t.Error("placed without NewID")
	}
	c.NewID = func() string { return "h1" }
	if c.PlaceAt("trend", f32.Pt(x, y)) {
		t.Error("PlaceAt placed a two-click tool")
	}
	if !c.PlaceAt("hline", f32.Pt(x, y)) {
		t.Fatal("PlaceAt didn't place")
	}
	evs := c.DrawingEvents()
	if !sameActs(acts(evs), []DrawAct{DrawCreated, DrawSelected}) || evs[0].ID != "h1" {
		t.Fatalf("the events are %+v", evs)
	}
	if p := decoded(t, evs[0]).Points[0]; p.Time != barTime(c, 1950) || !near01(p.Price, c.last.ps.Price(c.last.ps.Y(100))) {
		t.Errorf("the point is %+v", p)
	}
}

// A finger places a drawing as the mouse does.
func TestAFingerPlacesADrawing(t *testing.T) {
	s := newTouchScreen()
	c := s.c
	c.NewID = func() string { return "f1" }
	c.ArmTool("trend")
	f := &c.last
	x0, y0 := float32(f.view.X(1950)), float32(f.ps.Y(100))
	x1, y1 := float32(f.view.X(1980)), float32(f.ps.Y(104))
	view := c.view
	s.down(1, x0, y0)
	s.move(1, x0+30, y0+10)
	s.up(1, x0+30, y0+10)
	s.down(1, x1, y1)
	s.up(1, x1, y1)
	evs := c.DrawingEvents()
	if len(evs) == 0 || evs[0].Act != DrawCreated {
		t.Fatalf("the events are %+v", evs)
	}
	if d := decoded(t, evs[0]); d.Points[0].Time != barTime(c, 1950) || d.Points[1].Time != barTime(c, 1980) {
		t.Errorf("the points are %+v", d.Points)
	}
	if c.view != view {
		t.Error("the finger panned")
	}
}

// The last point is set by its press and the drawing is written at the release: nothing while the button is
// down.
func TestPlacingFinishesOnTheRelease(t *testing.T) {
	m := drawMouse(t)
	c := m.c
	c.ArmTool("trend")
	m.pressAt(1950, 100)
	x, y := m.at(1980, 104)
	m.press(x, y)
	if evs := c.DrawingEvents(); len(evs) != 0 {
		t.Fatalf("the last press reported %+v", evs)
	}
	m.release(x, y)
	evs := c.DrawingEvents()
	if len(evs) == 0 || evs[0].Act != DrawCreated {
		t.Fatalf("the release reported %+v", evs)
	}
	if p := decoded(t, evs[0]).Points[1]; p.Time != barTime(c, 1980) {
		t.Errorf("the last point is at %v, the press's bar", p.Time)
	}
}

// The pointer's shape follows a new drawing at once: right after the last click it is the arrow over the new
// line's handle, not the crosshair until the next move (as on TradingView).
func TestTheCursorFollowsANewDrawingAtOnce(t *testing.T) {
	m := drawMouse(t)
	c := m.c
	c.ArmTool("trend")
	m.pressAt(1950, 100)
	m.pressAt(1980, 104)
	if got := m.r.Cursor(); got != pointer.CursorDefault {
		t.Errorf("right after the last click: %v, want the arrow over the new handle", got)
	}
}
