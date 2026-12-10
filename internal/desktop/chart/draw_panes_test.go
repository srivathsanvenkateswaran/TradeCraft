package chart

import (
	"image"
	"math"
	"testing"

	"tradecraft/internal/desktop/drawings"
)

// rsiMouse is a mouse on a chart with RSI (uid "rsi") in the pane under the price pane, making ids.
func rsiMouse(t *testing.T) *mouse {
	t.Helper()
	m := drawMouse(t)
	m.c.SetStudies([]Study{rsiStudy(2000, 1)})
	m.frame()
	return m
}

// inPane is where bar i and value v are in RSI's pane, in the device px the mouse sends.
func (m *mouse) inPane(i int, v float64) (float32, float32) {
	f := &m.c.last
	p := &f.panes[0]
	return float32(f.view.X(float64(i)) * f.ratio), float32(p.rect.Min.Y) + float32(p.ps.Y(v)*f.ratio)
}

// paneTrend is a Trendline from bar i0 at v0 to bar i1 at v1 in the pane of the indicator uid.
func paneTrend(t *testing.T, c *Chart, id, uid string, i0 int, v0 float64, i1 int, v1 float64) drawings.Drawing {
	t.Helper()
	d := trend(t, id, barTime(c, i0), v0, barTime(c, i1), v1, blue())
	d.Raw.Pane = &uid
	return d
}

// Arm Trendline and press twice in RSI's pane: one DrawCreated with pane RSI's uid and RSI's values at the
// presses (30.7).
func TestAPressInAnIndicatorPanePlacesThere(t *testing.T) {
	m := rsiMouse(t)
	c := m.c
	c.ArmTool("trend")
	c.DrawingEvents()
	p := c.last.panes[0]
	x0, y0 := float32(400), float32(p.rect.Min.Y+p.rect.Dy()/3)
	x1, y1 := float32(700), float32(p.rect.Min.Y+2*p.rect.Dy()/3)
	m.click(x0, y0)
	m.click(x1, y1)
	var made []DrawingEvent
	for _, e := range c.DrawingEvents() {
		if e.Act == DrawCreated {
			made = append(made, e)
		}
	}
	if len(made) != 1 {
		t.Fatalf("%d drawings made", len(made))
	}
	d := decoded(t, made[0])
	if d.Pane() != "rsi" {
		t.Errorf("the drawing's pane is %q", d.Pane())
	}
	r := c.last.ratio
	v := func(y float32) float64 { return p.ps.Price((float64(y) - float64(p.rect.Min.Y)) / r) }
	if len(d.Points) != 2 || math.Abs(d.Points[0].Price-v(y0)) > 1e-9 || math.Abs(d.Points[1].Price-v(y1)) > 1e-9 {
		t.Errorf("the points are %+v, want the values %v and %v", d.Points, v(y0), v(y1))
	}
	if d.Points[0].Price < 0 || d.Points[0].Price > 100 {
		t.Errorf("the first point's value %v isn't RSI's", d.Points[0].Price)
	}
}

// A drag of RSI's axis moves the line with RSI's scale; a line in the price pane doesn't move.
func TestAPaneDrawingMovesWithItsScale(t *testing.T) {
	m := rsiMouse(t)
	c := m.c
	c.SetDrawings([]drawings.Drawing{
		paneTrend(t, c, "p", "rsi", 1940, 40, 1980, 60),
		trend(t, "a", barTime(c, 1940), 100, barTime(c, 1980), 104, blue()),
	}, 1)
	m.frame()
	pb, _ := c.DrawingBox("p")
	ab, _ := c.DrawingBox("a")
	p := c.last.panes[0].rect
	y := float32(p.Min.Y + p.Dy()/4)
	m.press(axisX, y)
	m.drag(axisX, y+30)
	m.drag(axisX, y+60)
	m.release(axisX, y+60)
	if got, _ := c.DrawingBox("p"); got == pb {
		t.Errorf("the pane's line stayed at %v", got)
	}
	if got, _ := c.DrawingBox("a"); got != ab {
		t.Errorf("the price pane's line moved from %v to %v", ab, got)
	}
}

// A pane's drawing is drawn in its pane and cut to it.
func TestAPaneDrawingIsClippedToItsPane(t *testing.T) {
	m := rsiMouse(t)
	c := m.c
	c.SetDrawings([]drawings.Drawing{paneTrend(t, c, "p", "rsi", 1940, -500, 1980, 500)}, 1)
	m.frame()
	p := c.last.panes[0].rect
	lines := shapesOf(c, shapeLine)
	if len(lines) == 0 {
		t.Fatal("nothing drawn")
	}
	for _, s := range lines {
		in := image.Rect(int(s.min.X), int(s.min.Y), int(math.Ceil(float64(s.max.X))), int(math.Ceil(float64(s.max.Y))))
		if !in.In(p.Inset(-1)) {
			t.Errorf("a line at %v, outside the pane at %v", in, p)
		}
	}
	if b, ok := c.DrawingBox("p"); !ok || !b.Overlaps(p) {
		t.Errorf("the box is %v (%v), the pane %v", b, ok, p)
	}
}

// It is hit in its pane, and not at the same height in the price pane.
func TestAPaneDrawingIsHitInItsPane(t *testing.T) {
	m := rsiMouse(t)
	c := m.c
	c.SetDrawings([]drawings.Drawing{paneTrend(t, c, "p", "rsi", 1940, 40, 1980, 60)}, 1)
	m.frame()
	x0, y0 := m.inPane(1940, 40)
	x1, y1 := m.inPane(1980, 60)
	x, y := (x0+x1)/2, (y0+y1)/2
	m.hover(x, y)
	if c.drawIn.hoverID != "p" {
		t.Errorf("on the line in RSI's pane the pointer is on %q", c.drawIn.hoverID)
	}
	m.hover(x, y-float32(c.last.panes[0].rect.Min.Y))
	if c.drawIn.hoverID != "" {
		t.Errorf("at the same height in the price pane the pointer is on %q", c.drawIn.hoverID)
	}
	// A drag moves it in its pane's values.
	m.press(x, y)
	m.drag(x, y+40)
	m.release(x, y+40)
	evs := c.DrawingEvents()
	var moved *DrawingEvent
	for i := range evs {
		if evs[i].Act == DrawChanged {
			moved = &evs[i]
		}
	}
	if moved == nil {
		t.Fatal("the drag moved nothing")
	}
	if d := decoded(t, *moved); d.Pane() != "rsi" || d.Points[0].Price >= 40 || d.Points[0].Price < 0 {
		t.Errorf("after the drag: pane %q, points %+v", d.Pane(), d.Points)
	}
}

// Selected, its marks are on its pane's part of the price axis, in its values, and on the time axis.
func TestAPaneDrawingsMarksAreOnItsAxis(t *testing.T) {
	m := rsiMouse(t)
	c := m.c
	c.SetDrawings([]drawings.Drawing{paneTrend(t, c, "p", "rsi", 1940, 40, 1980, 60)}, 1)
	c.Select("p")
	m.frame()
	axis := c.last.paneAxis(0)
	p := &c.last.panes[0]
	prices := marksOf(c, markPriceLabel)
	if len(prices) != 2 {
		t.Fatalf("the price labels are %+v", prices)
	}
	for k, want := range []float64{40, 60} {
		if !prices[k].box.Overlaps(axis) || prices[k].text != p.label(want) {
			t.Errorf("label %d is %q at %v, the pane's axis at %v", k, prices[k].text, prices[k].box, axis)
		}
	}
	if tm := marksOf(c, markTimeLabel); len(tm) != 2 {
		t.Errorf("the time labels are %+v", tm)
	}
}

// The magnet does nothing in an indicator's pane (P: "Snap to indicators" is off by default).
func TestNoMagnetInAnIndicatorPane(t *testing.T) {
	m := rsiMouse(t)
	c := m.c
	c.SetDrawMode(DrawMode{Magnet: drawings.Magnet{On: true, Mode: drawings.MagnetStrong}})
	c.ArmTool("trend")
	c.DrawingEvents()
	p := c.last.panes[0]
	y0, y1 := float32(p.rect.Min.Y+p.rect.Dy()/3), float32(p.rect.Min.Y+p.rect.Dy()/2)
	m.click(400, y0)
	m.click(700, y1)
	for _, e := range c.DrawingEvents() {
		if e.Act != DrawCreated {
			continue
		}
		d := decoded(t, e)
		want := p.ps.Price((float64(y0) - float64(p.rect.Min.Y)) / c.last.ratio)
		if math.Abs(d.Points[0].Price-want) > 1e-9 {
			t.Errorf("the first point is at %v, the pointer at %v", d.Points[0].Price, want)
		}
		return
	}
	t.Fatal("nothing made")
}

// Measure and Zoom in start only in the price pane (P).
func TestMeasureStartsOnlyInThePricePane(t *testing.T) {
	m := rsiMouse(t)
	c := m.c
	if !c.ArmTool("tool:measure") {
		t.Fatal("Measure can't be armed")
	}
	p := c.last.panes[0].rect
	m.click(400, float32(p.Min.Y+p.Dy()/2))
	if c.MeasureShown() || !c.Measuring() {
		t.Error("Measure started in RSI's pane, or the press there put the tool away")
	}
	m.click(400, 300)
	if !c.MeasureShown() {
		t.Error("Measure didn't start in the price pane")
	}
	// A press in RSI's pane doesn't set its second corner: the box goes on growing.
	m.click(700, float32(p.Min.Y+p.Dy()/2))
	if !c.Measuring() || c.drawIn.trans.set != 1 {
		t.Errorf("a press in RSI's pane with the box growing: armed %v, set %d", c.Measuring(), c.drawIn.trans.set)
	}
}

// Without its indicator a pane's drawing isn't drawn or hit, and its saved form isn't touched; with the
// indicator back it is drawn again.
func TestAPaneDrawingWithoutItsIndicatorIsntDrawn(t *testing.T) {
	m := rsiMouse(t)
	c := m.c
	d := paneTrend(t, c, "p", "rsi", 1940, 40, 1980, 60)
	c.SetDrawings([]drawings.Drawing{d}, 1)
	m.frame()
	if _, ok := c.DrawingBox("p"); !ok {
		t.Fatal("it isn't drawn with RSI")
	}
	c.SetStudies(nil)
	m.frame()
	if _, ok := c.DrawingBox("p"); ok {
		t.Error("it is drawn without RSI")
	}
	if len(shapesOf(c, shapeLine)) != 0 {
		t.Error("something of it is drawn")
	}
	if *c.draw.saved[0].Raw.Pane != "rsi" || len(c.draw.saved[0].Raw.Points) != 2 {
		t.Errorf("its saved form is %+v", c.draw.saved[0].Raw)
	}
	m.hover(400, 300)
	c.SetStudies([]Study{rsiStudy(2000, 1)})
	m.frame()
	if _, ok := c.DrawingBox("p"); !ok {
		t.Error("it isn't drawn with RSI back")
	}
}
