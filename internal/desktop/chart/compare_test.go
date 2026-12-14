package chart

import (
	"image"
	"image/color"
	"math"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"gioui.org/io/input"
	"gioui.org/op"

	"tradecraft/internal/desktop/chart/scale"
	"tradecraft/internal/series"
)

var msftBlue = color.NRGBA{R: 0x31, G: 0x79, B: 0xf5, A: 0xff}

// cmpBars is a compare's bars at the test chart's times, from 200 up, opening below where they close.
func cmpBars(n int) []series.Candle {
	bars := make([]series.Candle, n)
	for i := range bars {
		p := 200 + 20*math.Cos(float64(i)/40)
		bars[i] = series.Candle{Time: int64(1700000000 + i*3600), Open: p - 1, High: p + 1, Low: p - 2, Close: p}
	}
	return bars
}

// compareMouse is the test chart with one compare of sc, laid out.
func compareMouse(t *testing.T, sc CompareScale) *mouse {
	t.Helper()
	c := testChart()
	c.SetCompares([]CompareSeries{{Symbol: "NASDAQ:MSFT", Bars: cmpBars(2000), Color: msftBlue, Scale: sc}}, 1)
	m := newMouse(c)
	m.frame() // a left axis takes its width in a second round
	return m
}

// A stock compared on a chart that has a bar every hour of every day has a value only where the stock has a bar.
func TestCompareAlignsByTime(t *testing.T) {
	c := testChart()
	chart := c.data.Bars
	var stock []series.Candle
	open := map[int64]bool{}
	for _, b := range chart {
		tm := time.Unix(b.Time, 0).UTC()
		if wd := tm.Weekday(); wd == time.Saturday || wd == time.Sunday || tm.Hour() < 14 || tm.Hour() > 20 {
			continue
		}
		stock = append(stock, series.Candle{Time: b.Time, Open: 50, High: 51, Low: 49, Close: float64(b.Time % 1000)})
		open[b.Time] = true
	}
	c.SetCompares([]CompareSeries{{Symbol: "NYSE:IBM", Bars: stock, Color: msftBlue}}, 1)
	newMouse(c)
	vals := c.cmp[0].vals
	if len(vals) != len(chart) {
		t.Fatalf("%d values for %d bars", len(vals), len(chart))
	}
	gaps := 0
	for i, b := range chart {
		switch {
		case open[b.Time] && vals[i] != float64(b.Time%1000):
			t.Fatalf("bar %d: %v, want the stock's close %v", i, vals[i], b.Time%1000)
		case !open[b.Time] && finite(vals[i]):
			t.Fatalf("bar %d (%v) has %v where the stock has no bar", i, time.Unix(b.Time, 0).UTC(), vals[i])
		case !open[b.Time]:
			gaps++
		}
	}
	if gaps == 0 {
		t.Fatal("no gaps")
	}
	// Between two of the stock's bars an hour apart a chart bar half an hour later takes the earlier one.
	half := slices.Clone(stock[:3])
	c.SetCompares([]CompareSeries{{Symbol: "NYSE:IBM", Bars: half}}, 2)
	c.data.Bars = append(c.data.Bars[:0:0], series.Candle{Time: half[0].Time + 1800, Open: 1, High: 1, Low: 1, Close: 1})
	c.SetSeries(c.data)
	newMouse(c)
	if got := c.cmp[0].vals[0]; got != half[0].Close {
		t.Errorf("half an hour into the stock's bar: %v, want %v", got, half[0].Close)
	}
}

func TestComparePercentPutsTheScaleInPercent(t *testing.T) {
	c := testChart()
	c.SetMode(scale.Log)
	c.SetCompares([]CompareSeries{{Symbol: "NASDAQ:MSFT", Bars: cmpBars(2000), Scale: ComparePercent}}, 1)
	if c.Mode() != scale.Percent {
		t.Errorf("mode %v with a compare on Same %% scale", c.Mode())
	}
	c.SetCompares([]CompareSeries{{Symbol: "NASDAQ:MSFT", Bars: cmpBars(2000), Scale: ComparePrice}}, 2)
	if c.Mode() != scale.Log {
		t.Errorf("mode %v after the compare moved to its own scale, want Log back", c.Mode())
	}
	c.SetCompares([]CompareSeries{{Symbol: "NASDAQ:MSFT", Bars: cmpBars(2000), Scale: ComparePercent}}, 3)
	c.SetCompares(nil, 4)
	if c.Mode() != scale.Log {
		t.Errorf("mode %v after SetCompares(nil), want Log back", c.Mode())
	}
}

// The chart's series measures from its first visible open, the compare from its own first visible close.
func TestACompareMeasuresFromItsFirstVisibleClose(t *testing.T) {
	m := compareMouse(t, ComparePercent)
	c := m.c
	f := &c.last
	cb := cmpBars(2000)
	if got, want := f.ps.Conv.Base, c.disp.bars[f.lo].Open; got != want {
		t.Errorf("the chart's base is %v, want the first visible open %v", got, want)
	}
	st := &c.cmp[0]
	if st.base != cb[f.lo].Close {
		t.Errorf("the compare's base is %v, want its close at the first visible bar %v", st.base, cb[f.lo].Close)
	}
	// Drawn at its own percent change on the chart's scale.
	i := f.hi
	pct := (cb[i].Close - st.base) / st.base * 100
	if got := f.ps.Conv.To(st.drawn[i]); math.Abs(got-pct) > 1e-9 {
		t.Errorf("bar %d is at %v%% on the scale, want %v%%", i, got, pct)
	}
	c.Pan(-200)
	m.frame()
	if st.base != cb[c.last.lo].Close {
		t.Errorf("after a pan the base is %v, want %v", st.base, cb[c.last.lo].Close)
	}
}

// leftTexts is the texts drawn on the left axis in the last frame.
func leftTexts(c *Chart) []string { return c.batch.leftLabels }

func TestComparePriceHasItsOwnScale(t *testing.T) {
	m := compareMouse(t, ComparePrice)
	c := m.c
	if c.Mode() != scale.Normal {
		t.Errorf("mode %v", c.Mode())
	}
	if c.leftW <= 0 {
		t.Fatal("no left axis")
	}
	if got := c.PlotRect().Min.X; got != scale.Round(float64(c.leftW)*c.last.ratio) {
		t.Errorf("the plot starts at %d, the left axis is %d dp wide", got, c.leftW)
	}
	labels := leftTexts(c)
	if len(labels) < 3 {
		t.Fatalf("the left axis has %v", labels)
	}
	r := c.last.left.Range()
	for _, s := range labels {
		if !strings.Contains(s, ".") {
			continue
		}
		v, err := strconv.ParseFloat(s, 64)
		if err != nil || v < r.Min-1 || v > r.Max+1 {
			t.Errorf("label %q isn't within the compare's range %v", s, r)
		}
	}
	// The chart's own scale doesn't fit the compare's prices.
	if pr := c.last.ps.Range(); pr.Max > 150 {
		t.Errorf("the price scale reaches %v, for the compare's prices", pr.Max)
	}
	// The pointer's coordinates stay the chart's: a hover at the plot's x of a bar is on that bar.
	i := c.last.hi - 5
	x := float32(c.PlotRect().Min.X) + float32(c.last.view.X(float64(i))*c.last.ratio)
	m.hover(x, 300)
	if c.last.hover != i {
		t.Errorf("a hover over bar %d's middle is on bar %d", i, c.last.hover)
	}
	if got := c.IndexAt(x); math.Abs(got-float64(i)) > 0.5 {
		t.Errorf("IndexAt is %v, want about %d", got, i)
	}
}

func TestComparePaneAddsAPane(t *testing.T) {
	m := compareMouse(t, ComparePane)
	c := m.c
	if n := len(c.last.panes); n != 1 {
		t.Fatalf("%d panes, want 1", n)
	}
	p := &c.last.panes[0]
	r := p.ps.Range()
	if p.empty || r.Min < 150 || r.Max > 250 {
		t.Errorf("the pane's scale is %v, want the compare's prices", r)
	}
	if c.Mode() != scale.Normal {
		t.Errorf("mode %v", c.Mode())
	}
}

func TestAHiddenCompareIsntDrawn(t *testing.T) {
	for _, sc := range []CompareScale{ComparePercent, ComparePrice, ComparePane} {
		c := testChart()
		c.SetCompares([]CompareSeries{{Symbol: "NASDAQ:MSFT", Bars: cmpBars(2000), Color: msftBlue, Scale: sc, Hidden: true}}, 1)
		m := newMouse(c)
		m.frame()
		if c.batch.compareLines != 0 {
			t.Errorf("scale %d: %d lines of a hidden compare drawn", sc, c.batch.compareLines)
		}
		if pr := c.last.ps.Range(); sc == ComparePercent && pr.Max > 50 {
			t.Errorf("the scale fits a hidden compare: %v", pr)
		}
		if sc == ComparePane && len(c.last.panes) != 1 {
			t.Errorf("a hidden compare's pane is gone")
		}
		if row := compareRowTexts(c); len(row) == 0 || row[0] != "MSFT" {
			t.Errorf("scale %d: a hidden compare's row is %v", sc, row)
		}
	}
}

// compareRowTexts is the texts of the compare's legend row for the legend's bar.
func compareRowTexts(c *Chart) []string {
	var out []string
	for _, p := range c.compareParts(nil, 0, legendBar(&c.last), pointed(&c.last)) {
		out = append(out, p.text)
	}
	return out
}

func TestACompareRowInTheLegend(t *testing.T) {
	m := compareMouse(t, ComparePercent)
	c := m.c
	cb := cmpBars(2000)
	base := c.cmp[0].base
	got := compareRowTexts(c)
	want := []string{"MSFT", "NASDAQ", formatChange((cb[len(cb)-1].Close - base) / base * 100)}
	if !slices.Equal(got, want) {
		t.Errorf("row %q, want %q", got, want)
	}
	parts := c.compareParts(nil, 0, legendBar(&c.last), pointed(&c.last))
	if parts[0].col != c.Theme.Legend || parts[1].col != c.Theme.Legend || parts[2].col != msftBlue {
		t.Errorf("colours %v %v %v", parts[0].col, parts[1].col, parts[2].col)
	}
	for _, tc := range []struct {
		v    float64
		want string
	}{{0.16, "0.16%"}, {-13.5, "−13.50%"}, {0, "0.00%"}, {-0.001, "0.00%"}} {
		if got := formatChange(tc.v); got != tc.want {
			t.Errorf("formatChange(%v) = %q, want %q", tc.v, got, tc.want)
		}
	}
	// At the hovered bar; "—" where the compare has no value.
	i := c.last.hi - 3
	m.hover(float32(c.last.view.X(float64(i))*c.last.ratio), 300)
	if got := compareRowTexts(c)[2]; got != formatChange((cb[i].Close-base)/base*100) {
		t.Errorf("at bar %d: %q", i, got)
	}
	c.SetCompares([]CompareSeries{{Symbol: "NASDAQ:MSFT", Bars: cmpBars(1000), Color: msftBlue}}, 9)
	m.frame()
	if got := compareRowTexts(c)[2]; got != "—" {
		t.Errorf("hovering past the compare's last bar: %q, want —", got)
	}
}

// Without a pointer the row shows the compare's last value, as its tag on the scale does: a stock on a crypto
// chart at the weekend still has its Friday close. A bar that is pointed at, here or on a synced chart, and
// has no value says so.
func TestACompareRowKeepsItsLastValue(t *testing.T) {
	c := testChart()
	cb := cmpBars(1960) // its last bar is 40 bars before the chart's
	c.SetCompares([]CompareSeries{{Symbol: "NASDAQ:MSFT", Bars: cb, Color: msftBlue}}, 1)
	m := newMouse(c)
	want := formatChange((cb[1959].Close - c.cmp[0].base) / c.cmp[0].base * 100)
	if got := compareRowTexts(c)[2]; got != want {
		t.Errorf("without a pointer: %q, want the last value's %q", got, want)
	}
	c.ShowCrosshairAt(c.data.Bars[1980].Time, 0, false)
	m.frame()
	if got := compareRowTexts(c)[2]; got != "—" {
		t.Errorf("with a synced crosshair after its last bar: %q, want —", got)
	}
	c.HideSyncedCrosshair()
	m.frame()
	if !legendSays(c, want) {
		t.Errorf("the legend isn't drawn with %q", want)
	}
	// The pointer on the chart's last bar, which the legend was for already, has another answer.
	m.hover(float32(c.last.view.X(1999)*c.last.ratio), 300)
	if !legendSays(c, "—") {
		t.Error("hovering the last bar, the legend still has the older value")
	}
}

// On a price scale or in a pane of its own a compare's row has its price and the change from its bar before,
// in its colour (measured on the widget, section 31.6).
func TestACompareOnItsOwnScaleShowsItsPrice(t *testing.T) {
	cb := cmpBars(2000)
	for _, sc := range []CompareScale{ComparePrice, ComparePane} {
		m := compareMouse(t, sc)
		c := m.c
		row := func(i int) []string {
			conv := scale.Conv{Fixed: true, Decimals: c.cmp[0].dec}
			return []string{"MSFT", "NASDAQ", conv.PriceLabel(cb[i].Close), conv.FormatChange(cb[i-1].Close, cb[i].Close)}
		}
		if got, want := compareRowTexts(c), row(1999); !slices.Equal(got, want) {
			t.Errorf("scale %d: %q, want %q", sc, got, want)
		}
		for _, p := range c.compareParts(nil, 0, 1999, false)[2:] {
			if p.col != msftBlue {
				t.Errorf("scale %d: %q is in %v", sc, p.text, p.col)
			}
		}
		i := c.last.hi - 5
		m.hover(float32(c.PlotRect().Min.X)+float32(c.last.view.X(float64(i))*c.last.ratio), 300)
		if got, want := compareRowTexts(c), row(i); !slices.Equal(got, want) {
			t.Errorf("scale %d, at bar %d: %q, want %q", sc, i, got, want)
		}
	}
}

// targetsOf is the legend targets of the compare's row, buttons only, in their order.
func compareButtons(c *Chart) []legendHit {
	var out []legendHit
	for _, h := range c.leg.hits {
		if h.study == comparePrefix+"NASDAQ:MSFT" && h.act != actRow {
			out = append(out, h)
		}
	}
	return out
}

// hoverCompareRow puts the pointer on the compare's row and returns where the row is.
func hoverCompareRow(m *mouse) image.Rectangle {
	for _, h := range m.c.leg.hits {
		if h.study == comparePrefix+"NASDAQ:MSFT" && h.act == actRow {
			m.hover(float32(h.r.Min.X+5), float32(h.r.Min.Y+h.r.Dy()/2))
			return h.r
		}
	}
	return image.Rectangle{}
}

func TestTheCompareRowsButtonsOnHover(t *testing.T) {
	m := compareMouse(t, ComparePercent)
	c := m.c
	if b := compareButtons(c); len(b) != 0 {
		t.Errorf("%d buttons away from the row", len(b))
	}
	row := hoverCompareRow(m)
	if row.Empty() {
		t.Fatal("no compare row")
	}
	b := compareButtons(c)
	want := []LegendAct{ActHide, ActSettings, ActRemove, ActMore}
	if len(b) != len(want) {
		t.Fatalf("%d buttons, want 4", len(b))
	}
	f := &c.last
	for k, h := range b {
		if h.act != want[k] || h.r.Dx() != f.px(28) || h.r.Dy() != f.px(legendRowH) {
			t.Errorf("button %d: %v %v, want %v 28 dp wide", k, h.act, h.r, want[k])
		}
	}
	// The target is a row high; the button that is drawn, which its fill under the pointer shows, is 28 × 22.
	// The title and the buttons are on the pane's fill with no border, unlike an indicator's row.
	fills := c.leg.fills
	if len(fills) != 2 || fills[0].col != c.Theme.Bg || fills[1].col != c.Theme.Bg || fills[0].r != image.Rect(row.Min.X, row.Min.Y, b[0].r.Min.X, row.Max.Y) ||
		fills[1].r.Min != b[0].r.Min || fills[1].r.Max.X < b[3].r.Max.X {
		t.Errorf("the fills under the title and the buttons are %+v", fills)
	}
	m.hover(float32(b[1].r.Min.X+5), float32(b[1].r.Min.Y+10))
	fills = c.leg.fills
	if at := b[1].r.Inset(0); len(fills) != 3 || fills[2].col != c.Theme.LegendButtonHover ||
		fills[2].r != image.Rect(at.Min.X, at.Min.Y+f.px(1), at.Max.X, at.Min.Y+f.px(1)+f.px(22)) {
		t.Errorf("under the pointer the Settings button's fill is %+v, want 28 × 22 dp", fills)
	}
	if !c.leg.hover.ok || c.leg.hover.study != comparePrefix+"NASDAQ:MSFT" {
		t.Fatalf("the legend's hover is %+v", c.leg.hover)
	}
	m.hover(float32(b[3].r.Min.X+5), float32(b[3].r.Min.Y+5))
	if tip := c.LegendTip(); tip != "More" {
		t.Errorf("More's tooltip is %q", tip)
	}
}

func TestADefaultCompareIsTwoDpSolid(t *testing.T) {
	m := compareMouse(t, ComparePercent)
	s := m.c.compareSeries(0)
	if s.width() != 2 || s.Kind != LineSeries || len(s.Breaks) != 0 {
		t.Errorf("%+v", s)
	}
	m.c.SetCompares([]CompareSeries{{Symbol: "NASDAQ:MSFT", Bars: cmpBars(2000), Width: 3}}, 2)
	m.frame()
	if s := m.c.compareSeries(0); s.width() != 3 {
		w := s.width()
		t.Errorf("width %v, want 3", w)
	}
}

func TestTheSymbolLabelCarriesTheName(t *testing.T) {
	m := compareMouse(t, ComparePercent)
	c := m.c
	label := func() string {
		for _, tg := range c.priceTags(&c.last, nil) {
			if tg.col == msftBlue {
				return tg.label
			}
		}
		return ""
	}
	plain := label()
	if plain == "" || strings.Contains(plain, "MSFT") || !strings.HasSuffix(plain, "%") {
		t.Fatalf("the compare's tag is %q", plain)
	}
	c.SymbolLabels = true
	m.frame()
	// The wider label can narrow the plot and so move the 0%: the value is the frame's own.
	got := label()
	rest, ok := strings.CutPrefix(got, "MSFT ")
	if !ok || !strings.HasSuffix(rest, "%") || strings.Contains(rest, "MSFT") {
		t.Errorf("with symbol labels: %q, want MSFT and the value", got)
	}
}

func TestACompareErrorInTheLegend(t *testing.T) {
	c := testChart()
	c.SetCompares([]CompareSeries{{Symbol: "NASDAQ:MSFT", Color: msftBlue, Err: "No data"}}, 1)
	m := newMouse(c)
	parts := c.compareParts(nil, 0, legendBar(&m.c.last), false)
	if len(parts) != 3 || parts[2].text != "No data" || parts[2].col != c.Theme.Down {
		t.Errorf("parts %+v", parts)
	}
}

func TestCompareButtonsSendEvents(t *testing.T) {
	m := compareMouse(t, ComparePercent)
	c := m.c
	hoverCompareRow(m)
	b := compareButtons(c)
	if len(b) != 4 {
		t.Fatalf("%d buttons", len(b))
	}
	for _, h := range b {
		hoverCompareRow(m)
		x, y := float32(h.r.Min.X+h.r.Dx()/2), float32(h.r.Min.Y+h.r.Dy()/2)
		m.hover(x, y)
		m.click(x, y)
		ev := c.LegendEvents()
		if len(ev) != 1 || ev[0].Act != h.act || ev[0].Compare != "NASDAQ:MSFT" || ev[0].Study != "" {
			t.Errorf("a click on %v sent %+v", h.act, ev)
		}
	}
}

func TestComparesInReplayStopAtTheCut(t *testing.T) {
	m := compareMouse(t, ComparePercent)
	c := m.c
	k := 1960
	c.SetReplay(&Replay{End: c.data.Bars[k].Time})
	m.frame()
	if n := len(c.cmp[0].vals); n != k+1 {
		t.Errorf("%d compare values, want %d", n, k+1)
	}
	if _, hi := c.last.studyDrawn(len(c.cmp[0].drawn)); hi > k {
		t.Errorf("drawn up to %d", hi)
	}
}

// Without compares the chart builds the ops it built before: SetCompares(nil) is no compares.
func TestNoComparesNoOps(t *testing.T) {
	draw := func(c *Chart) [32]byte {
		var r input.Router
		var ops op.Ops
		layoutFrame(c, &r, &ops)
		layoutFrame(c, &r, &ops)
		return dump(&ops).sum
	}
	plain := draw(testChart())
	c := testChart()
	c.SetCompares([]CompareSeries{{Symbol: "NASDAQ:MSFT", Bars: cmpBars(2000), Scale: ComparePrice}}, 1)
	draw(c)
	c.SetCompares(nil, 2)
	if got := draw(c); got != plain {
		t.Error("the ops differ from a chart that never had compares")
	}
}
