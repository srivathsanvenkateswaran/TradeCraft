package chart

import (
	"image"
	"math"
	"testing"
)

// syncedChart is the test chart with an RSI pane, laid out once.
func syncedChart(t *testing.T) *mouse {
	t.Helper()
	c := testChart()
	c.SetStudies([]Study{rsiStudy(2000, 1)})
	return newMouse(c)
}

// verticalAt is how many device pixel rows of a vertical crosshair dash at display bar i the last frame has in r.
func verticalAt(c *Chart, i float64, r image.Rectangle) int {
	f := &c.last
	lw := f.lineWidth()
	x := f.px(f.view.X(i)) - lw/2
	n := 0
	for _, d := range c.batch.syncDash {
		if d.x0 == x && d.x1 == x+lw && image.Rect(d.x0, d.y0, d.x1, d.y1).In(r) {
			n += d.y1 - d.y0
		}
	}
	return n
}

// syncLines is which of the synced crosshair's lines the last frame drew.
func syncLines(c *Chart) (horizontal, vertical bool) {
	for _, d := range c.batch.syncDash {
		if d.x1-d.x0 > d.y1-d.y0 {
			horizontal = true
		} else {
			vertical = true
		}
	}
	return horizontal, vertical
}

// horizontals is the rows of the synced crosshair's horizontal dashes in the last frame.
func horizontals(c *Chart) map[int]bool {
	rows := map[int]bool{}
	for _, d := range c.batch.syncDash {
		if d.x1-d.x0 > d.y1-d.y0 {
			rows[d.y0] = true
		}
	}
	return rows
}

// The synced crosshair's vertical line is at the bar's middle in every pane, and the legend shows that bar.
func TestShowCrosshairAtDrawsTheVerticalLine(t *testing.T) {
	m := syncedChart(t)
	c := m.c
	i := len(c.data.Bars) - 30
	c.ShowCrosshairAt(c.data.Bars[i].Time, 0, false)
	m.frame()
	f := &c.last
	for k, r := range []image.Rectangle{f.plot, f.panes[0].rect} {
		if got := verticalAt(c, float64(i), r); got < r.Dy()/3 {
			t.Errorf("pane %d has %d px of the vertical line at bar %d", k, got, i)
		}
	}
}

// The horizontal line is drawn at the price only when the other chart sends one.
func TestTheHorizontalLineOnlyWithPrice(t *testing.T) {
	m := syncedChart(t)
	c := m.c
	i := len(c.data.Bars) - 30
	c.ShowCrosshairAt(c.data.Bars[i].Time, c.data.Bars[i].Close, false)
	m.frame()
	if h := horizontals(c); len(h) != 0 {
		t.Errorf("without a price: horizontal dashes at rows %v", h)
	}
	c.ShowCrosshairAt(c.data.Bars[i].Time, c.data.Bars[i].Close, true)
	m.frame()
	f := &c.last
	want := f.px(f.ps.Y(c.data.Bars[i].Close)) - f.lineWidth()/2
	if h := horizontals(c); len(h) != 1 || !h[want] {
		t.Errorf("with a price: horizontal dashes at rows %v, want %d", h, want)
	}
}

func TestTheLegendShowsTheSyncedBar(t *testing.T) {
	m := syncedChart(t)
	c := m.c
	i := len(c.data.Bars) - 30
	c.ShowCrosshairAt(c.data.Bars[i].Time, 0, false)
	m.frame()
	if got := legendBar(&c.last); got != i {
		t.Errorf("the legend is for bar %d, want %d", got, i)
	}
	c.HideSyncedCrosshair()
	m.frame()
	if got := legendBar(&c.last); got != len(c.data.Bars)-1 {
		t.Errorf("after HideSyncedCrosshair the legend is for bar %d, want the last", got)
	}
	if h, v := syncLines(c); h || v {
		t.Error("after HideSyncedCrosshair the crosshair is still drawn")
	}
}

// A time between two bars (a stock's night or weekend) is the bar that opened before it.
func TestASyncedTimeInAGapIsTheBarBefore(t *testing.T) {
	m := syncedChart(t)
	c := m.c
	i := len(c.data.Bars) - 30
	c.ShowCrosshairAt(c.data.Bars[i].Time+1800, 0, false)
	m.frame()
	if got := verticalAt(c, float64(i), c.last.plot); got == 0 {
		t.Errorf("no vertical line at bar %d for a time half an hour after it", i)
	}
	if got := legendBar(&c.last); got != i {
		t.Errorf("the legend is for bar %d, want %d", got, i)
	}
}

func TestASyncedTimeBeforeTheFirstBarDrawsNothing(t *testing.T) {
	m := syncedChart(t)
	c := m.c
	c.ShowCrosshairAt(c.data.Bars[0].Time-3600, 0, true)
	m.frame()
	if h, v := syncLines(c); h || v {
		t.Errorf("a time before the first bar draws lines: horizontal %v, vertical %v", h, v)
	}
	if got := legendBar(&c.last); got != len(c.data.Bars)-1 {
		t.Errorf("the legend is for bar %d, want the last", got)
	}
}

// Past the last bar the line is at the time's place among the bars to come, and the legend shows the last bar.
func TestASyncedTimePastTheLastBar(t *testing.T) {
	m := syncedChart(t)
	c := m.c
	n := len(c.data.Bars)
	c.ShowCrosshairAt(c.data.Bars[n-1].Time+5*3600, 0, false)
	m.frame()
	if got := verticalAt(c, float64(n-1+5), c.last.plot); got == 0 {
		t.Errorf("no vertical line five bars after the last")
	}
	if got := legendBar(&c.last); got != n-1 {
		t.Errorf("the legend is for bar %d, want the last, %d", got, n-1)
	}
}

// The chart's own pointer draws its own crosshair, and ends the synced one.
func TestTheOwnPointerWins(t *testing.T) {
	m := syncedChart(t)
	c := m.c
	i := len(c.data.Bars) - 30
	c.ShowCrosshairAt(c.data.Bars[i].Time, 0, false)
	m.frame()
	m.hover(400, 300)
	own := c.last.hover
	if own < 0 || own == i {
		t.Fatalf("the pointer is on bar %d", own)
	}
	if got := verticalAt(c, float64(i), c.last.plot); got != 0 {
		t.Error("the synced line is drawn under the chart's own pointer")
	}
	if got := legendBar(&c.last); got != own {
		t.Errorf("the legend is for bar %d, want the pointer's %d", got, own)
	}
	m.cancel()
	c.hovering = false
	m.frame()
	if h, v := syncLines(c); h || v {
		t.Error("the synced crosshair came back after the chart's own pointer was over it")
	}
}

// Moving the synced crosshair is overlay only.
func TestASyncedCrosshairBuildsNoBody(t *testing.T) {
	m := syncedChart(t)
	c := m.c
	m.frame()
	builds := c.BodyBuilds()
	n := len(c.data.Bars)
	for k := range 20 {
		c.ShowCrosshairAt(c.data.Bars[n-60+2*k].Time, c.data.Bars[n-60+2*k].Close, k%2 == 0)
		m.frame()
	}
	if got := c.BodyBuilds(); got != builds {
		t.Errorf("20 frames of a moving synced crosshair built the body %d times", got-builds)
	}
}

func TestCrosshairAtReportsBarAndPrice(t *testing.T) {
	m := syncedChart(t)
	c := m.c
	if _, _, ok := c.CrosshairAt(); ok {
		t.Error("CrosshairAt is ok without a pointer")
	}
	m.hover(400, 300)
	f := &c.last
	tm, p, ok := c.CrosshairAt()
	if !ok {
		t.Fatal("CrosshairAt is not ok over the price pane")
	}
	if want := c.data.Bars[f.hover].Time; tm != want {
		t.Errorf("time %d, want bar %d's %d", tm, f.hover, want)
	}
	if want := f.ps.Price(300.0 / f.ratio); math.Abs(p-want) > 1e-9 {
		t.Errorf("price %v, want %v", p, want)
	}
	// Under a shift the time is still Data.Bars', without it.
	c.data.Shift = 3600
	c.SetSeries(c.data)
	m.frame()
	m.hover(400, 301)
	tm, _, _ = c.CrosshairAt()
	if want := c.data.Bars[c.last.hover].Time; tm != want {
		t.Errorf("with a shift: time %d, want %d", tm, want)
	}
}

func TestCrosshairAtOutsideThePriceIsNotOK(t *testing.T) {
	m := syncedChart(t)
	c := m.c
	r := c.last.panes[0].rect
	m.hover(400, float32(r.Min.Y+20))
	if c.last.hover < 0 {
		t.Fatal("no crosshair in the RSI pane")
	}
	if _, _, ok := c.CrosshairAt(); ok {
		t.Error("CrosshairAt is ok in an indicator pane")
	}
	m.hover(float32(c.last.plot.Max.X+20), 300)
	if _, _, ok := c.CrosshairAt(); ok {
		t.Error("CrosshairAt is ok over the price axis")
	}
}

// ScrollTo puts the bar that holds t at the right edge and keeps the spacing.
func TestScrollToKeepsSpacing(t *testing.T) {
	m := syncedChart(t)
	c := m.c
	c.Pan(-200) // away from the home view
	m.frame()
	spacing := c.Spacing()
	for _, i := range []int{1000, 1500, 1990} {
		c.ScrollTo(c.data.Bars[i].Time + 60)
		m.frame()
		if c.Spacing() != spacing {
			t.Errorf("bar %d: spacing %v, was %v", i, c.Spacing(), spacing)
		}
		v := c.view
		// The bar's middle is half a bar and scale.View.X's 1 dp from the edge.
		if d := (v.Width - v.X(float64(i))) / v.Spacing; math.Abs(d-0.5-1/v.Spacing) > 1e-6 {
			t.Errorf("bar %d's middle is %.3f bars from the right edge, want %.3f", i, d, 0.5+1/v.Spacing)
		}
	}
}
