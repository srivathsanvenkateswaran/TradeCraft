package chart

import (
	"image"
	"math"
	"slices"
	"testing"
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
