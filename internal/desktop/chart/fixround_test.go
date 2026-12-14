package chart

import (
	"testing"

	"tradecraft/internal/desktop/chart/scale"
	"tradecraft/internal/desktop/drawings"
	"tradecraft/internal/desktop/theme"
	"tradecraft/internal/state"
)

// A time inside the last bar is that bar's, not the one to come: the pointer of a 1m chart at the current minute
// beside a 1h chart. The same times scroll to the last bar.
func TestASyncedTimeInsideTheLastBar(t *testing.T) {
	m := syncedChart(t)
	c := m.c
	n := len(c.data.Bars)
	last := c.data.Bars[n-1].Time
	for _, tc := range []struct {
		after int64
		want  int
	}{{0, n - 1}, {1, n - 1}, {1800, n - 1}, {3599, n - 1}, {3600, n}, {3600 + 1800, n}, {5*3600 + 1, n + 4}} {
		c.ShowCrosshairAt(last+tc.after, 0, false)
		m.frame()
		if got := c.last.synced; got != tc.want {
			t.Errorf("%d s after the last bar's open: bar %d, want %d", tc.after, got, tc.want)
		}
		c.ScrollTo(last + tc.after)
		m.frame()
		if got := c.view.RightOffset; got != float64(tc.want-(n-1)) {
			t.Errorf("ScrollTo %d s after the last bar's open: offset %v, want %d", tc.after, got, tc.want-(n-1))
		}
	}
	// Past the bars to come that the axis has, and inside the last of them.
	k := len(c.future)
	end := c.future[k-1] - c.data.Shift
	for after, want := range map[int64]int{0: n + k - 1, 1800: n + k - 1, 3600: n + k, 2*3600 + 5: n + k + 1} {
		if got := c.barAt(end + after); got != want {
			t.Errorf("%d s after the last bar to come: %d, want %d", after, got, want)
		}
	}
}

// The plus button's menu and the chart's hand the chart back the At it gave them, with a left axis too.
func TestPlaceAtPriceWithALeftAxis(t *testing.T) {
	for _, sc := range []CompareScale{ComparePercent, ComparePrice} {
		m := compareMouse(t, sc)
		c := m.c
		c.PlusButton, c.NewID = true, func() string { return "new" }
		x := float32(c.PlotRect().Min.X + c.PlotRect().Dx()/2)
		m.hover(x, 300)
		box, ok := c.PlusBox()
		if !ok {
			t.Fatalf("scale %d: no plus button", sc)
		}
		m.click(float32(box.Min.X+box.Dx()/2), float32(box.Min.Y+box.Dy()/2))
		var at DrawingEvent
		for _, e := range c.DrawingEvents() {
			if e.Act == PlusClicked {
				at = e
			}
		}
		if at.Act != PlusClicked || !c.PlaceAtPrice("hline", float32(at.At.X), at.Price) {
			t.Errorf("scale %d: the line of the plus menu isn't placed at %v", sc, at.At)
		}
		// A click in the plot anchors the line at the bar under it.
		i := c.last.hi - 20
		x = float32(c.PlotRect().Min.X) + float32(c.last.view.X(float64(i))*c.last.ratio)
		var got state.Drawing
		c.DrawingEvents()
		if !c.PlaceAtPrice("vline", x, 100) {
			t.Fatalf("scale %d: no line at bar %d", sc, i)
		}
		for _, e := range c.DrawingEvents() {
			if e.Drawing.ID != nil {
				got = e.Drawing
			}
		}
		d, ok := drawings.Decode(got)
		if !ok || len(d.Points) == 0 || int64(d.Points[0].Time) != c.data.Bars[i].Time {
			t.Errorf("scale %d: placed %+v, want the time of bar %d, %d", sc, d.Points, i, c.data.Bars[i].Time)
		}
	}
}

// The mode a user picked while a compare was on Same % scale stands when the compare goes.
func TestAModePickedDuringACompareStands(t *testing.T) {
	c := testChart()
	c.SetMode(scale.Log)
	percent := []CompareSeries{{Symbol: "NASDAQ:MSFT", Bars: cmpBars(2000)}}
	c.SetCompares(percent, 1)
	c.SetMode(scale.Indexed)
	c.SetCompares(nil, 2)
	if c.Mode() != scale.Indexed {
		t.Errorf("mode %v, want the Indexed the user picked", c.Mode())
	}
	c.SetCompares(percent, 3)
	c.SetCompares(nil, 4)
	if c.Mode() != scale.Indexed {
		t.Errorf("mode %v, want Indexed back", c.Mode())
	}
}

// The left axis stays, empty, while the view has no value of the compare that is on it, and the plot with it.
func TestTheLeftAxisStaysWhilePanning(t *testing.T) {
	c := testChart()
	c.SetCompares([]CompareSeries{{Symbol: "NASDAQ:MSFT", Bars: cmpBars(2000)[1900:], Color: msftBlue, Scale: ComparePrice}}, 1)
	m := newMouse(c)
	m.frame()
	left := c.PlotRect().Min.X
	if left == 0 {
		t.Fatal("no left axis")
	}
	c.ScrollTo(c.data.Bars[1000].Time) // long before the compare's first bar
	m.frame()
	if got := c.PlotRect().Min.X; got != left {
		t.Errorf("without a value in view the plot starts at %d, was %d", got, left)
	}
	if n := len(leftTexts(c)); n != 0 {
		t.Errorf("%d labels without a value in view", n)
	}
	c.SetCompares(nil, 2)
	m.frame()
	if got := c.PlotRect().Min.X; got != 0 {
		t.Errorf("without compares the plot starts at %d", got)
	}
	// A compare with no value in view from the start has its axis at once.
	c = testChart()
	c.SetCompares([]CompareSeries{{Symbol: "NASDAQ:MSFT", Bars: cmpBars(100), Scale: ComparePrice}}, 1)
	newMouse(c)
	if c.PlotRect().Min.X == 0 {
		t.Error("no left axis for a compare without a value in view")
	}
}

// A range asked for in the frame that gets its left axis is fitted to the plot beside the axis.
func TestARangeFitsThePlotBesideANewLeftAxis(t *testing.T) {
	c := testChart()
	m := newMouse(c)
	c.SetCompares([]CompareSeries{{Symbol: "NASDAQ:MSFT", Bars: cmpBars(2000), Scale: ComparePrice}}, 1)
	c.ShowTimeRange(c.data.Bars[1500].Time, c.data.Bars[1600].Time)
	m.frame()
	if c.leftPx == 0 {
		t.Fatal("no left axis")
	}
	if c.last.lo > 1500 || c.last.hi < 1600 {
		t.Errorf("bars %d to %d are in view, want 1500 to 1600", c.last.lo, c.last.hi)
	}
}

// The 0% line is one crisp row at ratio 1, with no row of the grid's beside it, in the colours measured on
// TradingView.
func TestTheBaseLineIsOneRow(t *testing.T) {
	if Dark.PercentBase != theme.Hex("#636363") || Light.PercentBase != theme.Hex("#b8b8b8") {
		t.Errorf("the colours are %v and %v", Dark.PercentBase, Light.PercentBase)
	}
	for _, mode := range []scale.Mode{scale.Percent, scale.Indexed} {
		c := testChart()
		c.SetMode(mode)
		m := newMouse(c)
		m.gtx.Metric.PxPerDp, m.gtx.Metric.PxPerSp = 1, 1
		m.frame()
		if len(c.batch.percentBase) != 1 {
			t.Fatalf("mode %d: %v", mode, c.batch.percentBase)
		}
		b := c.batch.percentBase[0]
		if b.y1-b.y0 != 1 {
			t.Errorf("mode %d: the line is %d rows", mode, b.y1-b.y0)
		}
		c.drawGrid(c.gtx().Ops, &c.last)
		for _, g := range c.batch.grid {
			if g.x1-g.x0 > g.y1-g.y0 && g.y0 < b.y1+1 && g.y1 > b.y0-1 {
				t.Errorf("mode %d: a grid line at rows %d to %d beside the base line at %d", mode, g.y0, g.y1, b.y0)
			}
		}
	}
}
