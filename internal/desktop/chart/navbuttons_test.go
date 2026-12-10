package chart

import (
	"image"
	"math"
	"testing"
	"time"

	"gioui.org/f32"

	"tradecraft/internal/desktop/drawings"
	"tradecraft/internal/desktop/theme"
)

// navMouse is a mouse on a chart with the navigation buttons, whose frames are at a time the test moves.
func navMouse(t *testing.T) *mouse {
	t.Helper()
	c := testChart()
	c.NavButtons = true
	n := 0
	c.NewID = func() string { n++; return "new" + string(rune('0'+n)) }
	m := &mouse{c: c, gtx: testContext(), now: time.Hour}
	m.gtx.Now = time.Date(2026, 1, 5, 12, 0, 0, 0, time.UTC)
	m.frame()
	return m
}

// wait lets d pass, with a frame at its end.
func (m *mouse) wait(d time.Duration) {
	m.gtx.Now = m.gtx.Now.Add(d)
	m.now += d
	m.frame()
}

// navAt is the middle of navigation button b in the device pixels the mouse sends.
func (m *mouse) navAt(b navButton) (float32, float32) {
	r := m.c.nav.rects[b]
	return float32(r.Min.X+r.Max.X) / 2, float32(r.Min.Y+r.Max.Y) / 2
}

// showNav puts the pointer in the row's zone, a little above the row, and lets the fade end.
func (m *mouse) showNav() {
	c := m.c
	f := &c.last
	m.hover(float32(f.plot.Dx()/2), float32(f.bottom())-float32(f.px(70)))
	m.wait(time.Second)
}

// The row is 184 × 24 dp with its bottom 32 dp above the pane's bottom; Zoom out, Zoom in, 16, Scroll to the
// left, Scroll to the right, 16, Reset chart view, 24 × 24 each with 8 between a pair; the first four centred on
// the pane (30.8). Scroll to the most recent bar is 20 dp in from the pane's right edge, its top level with
// the row's.
func TestNavButtonMeasures(t *testing.T) {
	m := navMouse(t)
	c := m.c
	m.showNav()
	f := &c.last
	px := f.px
	mid := f.plot.Dx() / 2
	x0 := mid - px(64)
	top := f.bottom() - px(32) - px(24)
	for b, dx := range map[navButton]int{navZoomOut: 0, navZoomIn: 32, navLeft: 72, navRight: 104, navReset: 144} {
		want := image.Rect(x0+px(float64(dx)), top, x0+px(float64(dx))+px(24), top+px(24))
		if got := c.nav.rects[b]; got != want {
			t.Errorf("button %d is at %v, want %v", b, got, want)
		}
	}
	if got, want := c.nav.row, image.Rect(x0-px(8), top, x0-px(8)+px(184), top+px(24)); got != want {
		t.Errorf("the row is at %v, want %v", got, want)
	}
	want := image.Rect(f.plot.Dx()-px(44), top, f.plot.Dx()-px(20), top+px(24))
	if got := c.nav.rects[navLatest]; got != want {
		t.Errorf("the last-bar button is at %v, want %v", got, want)
	}
	if c.nav.radius != px(4) || c.nav.icon != px(18) {
		t.Errorf("corners %d, icons %d", c.nav.radius, c.nav.icon)
	}
	if c.nav.fill != c.Theme.NavButton || c.Theme.NavButton != Dark.NavButton {
		t.Errorf("the buttons are %v", c.nav.fill)
	}
}

// The row shows while the pointer is in its zone: about 100 dp each side of it, from about 75 dp above it down
// through the time axis. The fade takes 0.3 s.
func TestNavButtonsShowInTheirZone(t *testing.T) {
	m := navMouse(t)
	c := m.c
	if c.nav.rowAlpha != 0 {
		t.Fatalf("the row shows at %v before the pointer came", c.nav.rowAlpha)
	}
	m.showNav()
	if c.nav.rowAlpha != 1 {
		t.Fatalf("in its zone the row is at %v", c.nav.rowAlpha)
	}
	row := c.nav.row
	f := &c.last
	for _, p := range []image.Point{
		{row.Min.X - f.px(95), row.Min.Y - f.px(70)},
		{row.Max.X + f.px(95), row.Max.Y},
		{row.Min.X + 10, f.size.Y - 2}, // on the time axis
	} {
		m.hover(float32(p.X), float32(p.Y))
		m.wait(time.Second)
		if c.nav.rowAlpha != 1 {
			t.Errorf("at %v the row is at %v", p, c.nav.rowAlpha)
		}
	}
	// Halfway through the fade.
	m.hover(400, 100)
	m.wait(150 * time.Millisecond)
	if a := c.nav.rowAlpha; a <= 0.3 || a >= 0.7 {
		t.Errorf("0.15 s after the pointer left the row is at %v", a)
	}
}

func TestNavButtonsHideOutsideIt(t *testing.T) {
	m := navMouse(t)
	c := m.c
	m.showNav()
	row := c.nav.row
	f := &c.last
	for _, p := range []image.Point{
		{row.Min.X - f.px(110), row.Min.Y},
		{row.Max.X + f.px(110), row.Min.Y},
		{row.Min.X + 10, row.Min.Y - f.px(85)},
	} {
		m.hover(float32(p.X), float32(p.Y))
		m.wait(time.Second)
		if c.nav.rowAlpha != 0 || c.onControl(f32.Pt(float32(row.Min.X+10), float32(row.Min.Y+10))) {
			t.Errorf("at %v the row is at %v", p, c.nav.rowAlpha)
		}
		m.showNav()
	}
	m.cancel()
	m.wait(time.Second)
	if c.nav.rowAlpha != 0 {
		t.Errorf("with the pointer gone the row is at %v", c.nav.rowAlpha)
	}
}

// Zoom in: the bar spacing × 1.224 a click (6 → 7.346 → 8.993), the right offset kept; Zoom out the reverse.
func TestZoomButtons(t *testing.T) {
	m := navMouse(t)
	c := m.c
	m.showNav()
	near := func(a, b float64) bool { return math.Abs(a-b) < 0.0006 }
	m.click(m.navAt(navZoomIn))
	if !near(c.Spacing(), 7.346) || c.RightOffset() != 10 {
		t.Errorf("one click: spacing %v, offset %v", c.Spacing(), c.RightOffset())
	}
	m.click(m.navAt(navZoomIn))
	if !near(c.Spacing(), 8.993) || c.RightOffset() != 10 {
		t.Errorf("two clicks: spacing %v, offset %v", c.Spacing(), c.RightOffset())
	}
	m.click(m.navAt(navZoomOut))
	m.click(m.navAt(navZoomOut))
	if !near(c.Spacing(), 6) || c.RightOffset() != 10 {
		t.Errorf("and two out: spacing %v, offset %v", c.Spacing(), c.RightOffset())
	}
}

// Scroll to the left: the right offset one bar less a click; to the right one more.
func TestScrollButtons(t *testing.T) {
	m := navMouse(t)
	c := m.c
	m.showNav()
	m.click(m.navAt(navLeft))
	m.click(m.navAt(navLeft))
	if c.RightOffset() != 8 || c.Spacing() != 6 {
		t.Errorf("two clicks left: offset %v, spacing %v", c.RightOffset(), c.Spacing())
	}
	m.click(m.navAt(navRight))
	if c.RightOffset() != 9 {
		t.Errorf("one right: offset %v", c.RightOffset())
	}
}

// Reset chart view is transparent at the default view, and puts it back as ⌥R does.
func TestResetButton(t *testing.T) {
	m := navMouse(t)
	c := m.c
	m.showNav()
	if c.nav.resetShown {
		t.Error("Reset shows at the default view")
	}
	m.click(m.navAt(navZoomIn))
	m.click(m.navAt(navRight))
	c.SetAutoScale(false)
	m.frame()
	if !c.nav.resetShown {
		t.Fatal("Reset doesn't show after a zoom")
	}
	m.click(m.navAt(navReset))
	m.frame()
	if c.Spacing() != 6 || c.RightOffset() != 10 || !c.AutoScale() || c.nav.resetShown {
		t.Errorf("after Reset: spacing %v, offset %v, auto %v, shown %v", c.Spacing(), c.RightOffset(), c.AutoScale(), c.nav.resetShown)
	}
}

// The buttons report nothing: none of them is an undo entry (30.8).
func TestTheNavButtonsAreNoUndoEntries(t *testing.T) {
	m := navMouse(t)
	c := m.c
	m.showNav()
	c.DrawingEvents()
	for _, b := range []navButton{navZoomIn, navZoomOut, navLeft, navRight} {
		m.click(m.navAt(b))
	}
	if evs := c.DrawingEvents(); len(evs) != 0 {
		t.Errorf("the clicks reported %+v", evs)
	}
}

// Scroll to the most recent bar shows only while the last bar is off the screen and the pointer is in its zone;
// a click puts the right offset back to 10 and keeps the spacing.
func TestScrollToTheLatestShowsWhenTheLastBarIsOut(t *testing.T) {
	m := navMouse(t)
	c := m.c
	f := &c.last
	at := func() (float32, float32) {
		r := c.nav.rects[navLatest]
		return float32(r.Min.X + r.Dx()/2), float32(r.Min.Y - f.px(20))
	}
	m.hover(at())
	m.wait(time.Second)
	if c.nav.lastAlpha != 0 {
		t.Fatalf("with the last bar on screen the button is at %v", c.nav.lastAlpha)
	}
	c.Pan(300) // the bars right, past the plot's edge
	m.frame()
	m.hover(at())
	m.wait(time.Second)
	if c.nav.lastAlpha != 1 {
		t.Fatalf("with the last bar off the screen the button is at %v", c.nav.lastAlpha)
	}
	spacing := c.Spacing()
	m.click(m.navAt(navLatest))
	if c.RightOffset() != 10 || c.Spacing() != spacing {
		t.Errorf("after a click: offset %v, spacing %v (%v before)", c.RightOffset(), c.Spacing(), spacing)
	}
	m.hover(400, 100)
	m.wait(time.Second)
	if c.nav.lastAlpha != 0 {
		t.Errorf("out of its zone it is at %v", c.nav.lastAlpha)
	}
}

// A button over a drawing takes the click: the drawing isn't selected or dragged, and the button acts.
func TestAButtonOverADrawingTakesTheClick(t *testing.T) {
	m := navMouse(t)
	c := m.c
	m.showNav()
	r := c.nav.rects[navZoomIn]
	price := c.last.ps.Price(float64(r.Min.Y+r.Max.Y) / 2 / c.last.ratio)
	c.SetDrawings([]drawings.Drawing{level(t, "h", "hline", barTime(c, 1950), price)}, 1)
	m.frame()
	m.showNav()
	c.DrawingEvents()
	x, y := m.navAt(navZoomIn)
	m.hover(x, y)
	if c.drawIn.hoverID != "" {
		t.Errorf("the pointer on the button is on drawing %q", c.drawIn.hoverID)
	}
	m.press(x, y)
	m.drag(x+60, y+20)
	m.release(x+60, y+20)
	if evs := c.DrawingEvents(); len(evs) != 0 {
		t.Errorf("a press on the button over the line: %+v", evs)
	}
	if c.RightOffset() != 10 {
		t.Errorf("the drag from the button panned: offset %v", c.RightOffset())
	}
	m.click(x, y)
	if c.Spacing() == 6 {
		t.Error("the click didn't zoom")
	}
	if _, ok := c.Selected(); ok {
		t.Error("the click selected the line")
	}
}

// At rest the buttons ask for no frame; while they fade they ask for the next one.
func TestNavButtonsAskForNoFramesAtRest(t *testing.T) {
	m := navMouse(t)
	c := m.c
	m.frame()
	if _, ok := c.NextFrame(); ok {
		t.Error("a chart at rest asks for a frame")
	}
	f := &c.last
	m.hover(float32(f.plot.Dx()/2), float32(f.bottom()-f.px(70)))
	if at, ok := c.NextFrame(); !ok || at.After(m.gtx.Now.Add(50*time.Millisecond)) {
		t.Errorf("fading in, the next frame is at %v (%v)", at, ok)
	}
	m.wait(time.Second)
	m.frame()
	if _, ok := c.NextFrame(); ok {
		t.Error("shown, it asks for a frame")
	}
}

// Under the pointer a button stays #222222 in the dark theme and is #f2f2f2 in the light one (30.12).
func TestNavButtonUnderThePointer(t *testing.T) {
	if Dark.NavButtonHover != theme.Hex("#222222") || Light.NavButtonHover != theme.Hex("#f2f2f2") {
		t.Errorf("the buttons under the pointer are %v dark and %v light", Dark.NavButtonHover, Light.NavButtonHover)
	}
}
