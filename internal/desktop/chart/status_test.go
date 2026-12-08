package chart

import (
	"image"
	"math"
	"slices"
	"testing"
	"time"
	"unsafe"

	"gioui.org/font"
	"gioui.org/io/input"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/unit"

	"tradecraft/internal/desktop/chart/fixture"
	"tradecraft/internal/series"
)

// flatEnd is the fixture's first n bars with the last 15 made flat but for a high 1e-9 above the
// close, so that the default box, the average true range of the last 14, is 1e-9.
func flatEnd(t *testing.T, n int) []series.Candle {
	t.Helper()
	raw, err := loadFixture()
	if err != nil {
		t.Fatal(err)
	}
	bars := slices.Clone(raw[:n])
	p := bars[n-16].Close
	for i := n - 15; i < n; i++ {
		bars[i].Open, bars[i].High, bars[i].Low, bars[i].Close = p, p+1e-9, p, p
	}
	return bars
}

// noPrices is n bars at the test bars' times whose prices aren't numbers.
func noPrices(n int) []series.Candle {
	bars := testBars(n)
	for i := range bars {
		b := &bars[i]
		b.Open, b.High, b.Low, b.Close = nan, nan, nan, nan
	}
	return bars
}

func TestStatus(t *testing.T) {
	if s := New(shaper, Dark).Status(); s != NoData {
		t.Fatalf("before a layout: %v, want NoData", s)
	}
	data := func(typ Type, bars []series.Candle) func(c *Chart) {
		return func(c *Chart) {
			c.SetType(typ)
			c.SetSeries(&Data{Symbol: fixture.Symbol, Tf: fixture.Tf, Bars: bars})
		}
	}
	for _, tc := range []struct {
		name string
		set  func(c *Chart)
		size image.Point
		want Status
	}{
		{"no series", func(*Chart) {}, image.Point{}, NoData},
		{"nil series", func(c *Chart) { c.SetSeries(nil) }, image.Point{}, NoData},
		{"no bars", data(Candles, nil), image.Point{}, NoBars},
		{"no bars as Renko", data(Renko, []series.Candle{}), image.Point{}, NoBars},
		{"Renko with a box of 1e-9", data(Renko, flatEnd(t, 500)), image.Point{}, NothingToShow},
		{"no prices", data(Candles, noPrices(500)), image.Point{}, NoPrices},
		{"no prices as a line", data(Line, noPrices(500)), image.Point{}, NoPrices},
		{"5×5 px", data(Candles, testBars(500)), image.Pt(5, 5), TooSmall},
		{"5 px high", data(Candles, testBars(500)), image.Pt(1600, 5), TooSmall},
		{"500 bars", data(Candles, testBars(500)), image.Point{}, Ready},
		{"500 bars as Renko", data(Renko, fixtureBars(t, 500)), image.Point{}, Ready},
	} {
		c := New(shaper, Dark)
		tc.set(c)
		var r input.Router
		var ops op.Ops
		gtx := testContext()
		if tc.size != (image.Point{}) {
			gtx.Constraints = layout.Exact(tc.size)
		}
		layoutIn(c, &r, &ops, gtx)
		if got := c.Status(); got != tc.want {
			t.Errorf("%s: %v, want %v", tc.name, got, tc.want)
		}
		// A frame that is kept from the last one keeps its status.
		layoutIn(c, &r, &ops, gtx)
		if got := c.Status(); got != tc.want {
			t.Errorf("%s, the next frame: %v, want %v", tc.name, got, tc.want)
		}
	}

	// The 1e-9 box is the default one, and too small: the bricks would be more than MaxStepBars.
	if _, box := series.Renko(flatEnd(t, 500), 0); math.Abs(box-1e-9) > 1e-11 {
		t.Fatalf("the default box is %v", box)
	}

	// The status follows the chart.
	c := testChart()
	var r input.Router
	var ops op.Ops
	layoutFrame(c, &r, &ops)
	for _, tc := range []struct {
		set  func()
		want Status
	}{
		{func() { c.SetSeries(&Data{Symbol: "TEST:X", Tf: "1h"}) }, NoBars},
		{func() { c.SetSeries(&Data{Symbol: "TEST:X", Tf: "1h", Bars: noPrices(100)}) }, NoPrices},
		{func() { c.SetSeries(&Data{Symbol: "TEST:X", Tf: "1h", Bars: testBars(100)}) }, Ready},
		{func() { c.SetSeries(nil) }, NoData},
	} {
		tc.set()
		if c.Status() == tc.want {
			t.Fatalf("the status is %v before the layout", tc.want)
		}
		layoutFrame(c, &r, &ops)
		if c.Status() != tc.want {
			t.Fatalf("%v, want %v", c.Status(), tc.want)
		}
	}
}

func TestStatusString(t *testing.T) {
	for s, want := range map[Status]string{Ready: "Ready", NothingToShow: "NothingToShow", TooSmall: "TooSmall", TooSmall + 1: "Status(6)"} {
		if got := s.String(); got != want {
			t.Errorf("%d: %q, want %q", uint8(s), got, want)
		}
	}
}

// showsText is whether o draws s in size and weight w. As in showsAxisTextIn, the shaper keeps one
// path for a string in a size and a weight, so drawing it again reaches the same op lists.
func showsText(c *Chart, o *op.Ops, s string, size unit.Sp, w font.Weight) bool {
	gtx := c.gtx()
	c.text(gtx, s, size, c.Theme.Text, w)
	want, got := dump(gtx.Ops), dump(o)
	for l := range want.lists {
		if _, ok := got.lists[l]; !ok && l != unsafe.Pointer(&gtx.Ops.Internal) {
			return false
		}
	}
	return len(want.lists) > 1
}

// When no bar in view has a price, the legend still has its title, as TradingView's has.
func TestLegendTitleShowsWithoutPrices(t *testing.T) {
	const title = "X · 1h · test"
	c := New(shaper, Dark)
	c.SetSeries(&Data{Symbol: "TEST:X", Tf: "1h", Provider: "test", Bars: testBars(500)})
	var r input.Router
	var ops op.Ops
	layoutFrame(c, &r, &ops)
	if c.Status() != Ready || !showsText(c, &ops, title, 13, font.SemiBold) {
		t.Fatalf("with prices: status %v, no title", c.Status())
	}
	priced := c.last
	c.SetSeries(&Data{Symbol: "TEST:X", Tf: "1h", Provider: "test", Bars: noPrices(500)})
	layoutFrame(c, &r, &ops)
	if c.Status() != NoPrices {
		t.Fatalf("status %v", c.Status())
	}
	if !showsText(c, &ops, title, 13, font.SemiBold) {
		t.Fatal("no title without prices")
	}
	if showsText(c, &ops, "—", 12, c.Theme.SmallWeight) {
		t.Fatal("the price row is drawn too")
	}
	// The title is where it is with prices: the legend draws its rows at the same offset from the chart's
	// corner at the same scale, and cuts them off at the same area.
	if f := &c.last; f.ratio != priced.ratio || f.legendArea() != priced.legendArea() || f.legendArea().Empty() {
		t.Fatalf("ratio %v, legend area %v; with prices %v, %v", f.ratio, f.legendArea(), priced.ratio, priced.legendArea())
	}
}

// An empty chart keeps its title, as TradingView's legend does while a symbol loads, for a symbol that
// doesn't exist and for an interval without data (measurements file, section 14.1). It has no axes.
func TestEmptyChartShowsItsTitle(t *testing.T) {
	const title = "X · 1h · TEST"
	for _, tc := range []struct {
		name string
		set  func(c *Chart)
		want Status
	}{
		{"no bars", func(c *Chart) { c.SetSeries(&Data{Symbol: "TEST:X", Tf: "1h"}) }, NoBars},
		{"nothing to show", func(c *Chart) {
			c.SetSeries(&Data{Symbol: "TEST:X", Tf: "1h", Bars: testBars(1)})
			c.SetType(Renko)
		}, NothingToShow},
	} {
		c := New(shaper, Dark)
		tc.set(c)
		var r input.Router
		var ops op.Ops
		layoutFrame(c, &r, &ops)
		if c.Status() != tc.want {
			t.Fatalf("%s: status %v", tc.name, c.Status())
		}
		if !showsText(c, &ops, title, 13, font.SemiBold) {
			t.Errorf("%s: no title", tc.name)
		}
		if showsText(c, &ops, "100.00", fontSize, font.Normal) {
			t.Errorf("%s: an axis label is drawn", tc.name)
		}
		// Each value is "∅", as on TradingView: O∅ H∅ L∅ C∅ ∅ (∅%).
		w := c.Theme.SmallWeight
		if !showsText(c, &ops, "O", 12, w) || !showsText(c, &ops, "∅", 12, w) || !showsText(c, &ops, "∅ (∅%)", 12, w) {
			t.Errorf("%s: no values row", tc.name)
		}
	}
	// A type that draws only the close has no O, H and L.
	c := New(shaper, Dark)
	c.SetSeries(&Data{Symbol: "TEST:X", Tf: "1h"})
	c.SetType(Line)
	var lr input.Router
	var lops op.Ops
	layoutFrame(c, &lr, &lops)
	if w := c.Theme.SmallWeight; showsText(c, &lops, "O", 12, w) || !showsText(c, &lops, "∅ (∅%)", 12, w) {
		t.Error("a line chart's empty legend has the wrong values")
	}
	// Without data there is nothing to name.
	c = New(shaper, Dark)
	var r input.Router
	var ops op.Ops
	layoutFrame(c, &r, &ops)
	if c.Status() != NoData || showsText(c, &ops, " · ", 13, font.SemiBold) {
		t.Errorf("without data: status %v", c.Status())
	}
}

// While Loading is on, the legend has TradingView's three dots after it, whose opacity changes, so the
// chart asks for a frame a little later. Without it, it asks for none.
func TestLoadingDots(t *testing.T) {
	c := New(shaper, Dark)
	c.SetSeries(&Data{Symbol: "TEST:X", Tf: "1h"})
	var r input.Router
	var ops op.Ops
	at := time.Date(2026, 1, 5, 12, 0, 0, 0, time.UTC)
	frame := func() opsDump {
		gtx := testContext()
		gtx.Now = at
		layoutIn(c, &r, &ops, gtx)
		return dump(&ops)
	}
	still := frame()
	if _, due := r.WakeupTime(); due {
		t.Fatal("an empty chart that isn't loading asks for a frame")
	}
	c.Loading = true
	first := frame()
	if first.sum == still.sum {
		t.Fatal("no dots")
	}
	if when, due := r.WakeupTime(); !due || !when.Equal(at.Add(LoadingFrame)) {
		t.Fatalf("the next frame is due at %v (%v), want %v", when, due, at.Add(LoadingFrame))
	}
	at = at.Add(400 * time.Millisecond)
	if frame().sum == first.sum {
		t.Error("the dots look the same 400 ms later")
	}
	r.WakeupTime() // reading it clears it
	c.Loading = false
	if frame().sum != still.sum {
		t.Error("the dots stay after the load")
	}
	if _, due := r.WakeupTime(); due {
		t.Error("a frame is asked for after the load")
	}
}

// loadingAlpha follows TradingView's keyframes: 1 at 0 %, 0.2 at 30 %, 0.4 at 60 %, 1 at 100 % of a
// second, after the dot's delay; before it, 1.
func TestLoadingAlpha(t *testing.T) {
	ms := time.Millisecond
	for _, tc := range []struct {
		since, delay time.Duration
		want         float64
	}{
		{0, 100 * ms, 1},
		{99 * ms, 100 * ms, 1},
		{100 * ms, 100 * ms, 1},
		{400 * ms, 100 * ms, 0.2},
		{700 * ms, 100 * ms, 0.4},
		{1100 * ms, 100 * ms, 1},
		{1400 * ms, 100 * ms, 0.2},
		{750 * ms, 450 * ms, 0.2},
	} {
		if got := loadingAlpha(tc.since, tc.delay); math.Abs(got-tc.want) > 1e-6 {
			t.Errorf("%v after the start with a delay of %v: %v, want %v", tc.since, tc.delay, got, tc.want)
		}
	}
	// Between two keyframes it eases from one to the other.
	if a := loadingAlpha(250*ms, 100*ms); a <= 0.2 || a >= 1 {
		t.Errorf("half way to 30 %%: %v", a)
	}
}
