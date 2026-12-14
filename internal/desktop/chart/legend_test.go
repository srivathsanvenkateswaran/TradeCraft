package chart

import (
	"fmt"
	"image"
	"image/color"
	"math"
	"slices"
	"strings"
	"testing"
	"time"
	"unsafe"

	"gioui.org/f32"
	"gioui.org/font"
	"gioui.org/io/input"
	"gioui.org/io/pointer"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/paint"
	"gioui.org/unit"
	"gioui.org/widget"

	"tradecraft/internal/desktop/chart/scale"
	"tradecraft/internal/desktop/theme"
	"tradecraft/internal/series"
)

// legendChart is a chart of two weeks of bitcoin, the second one the example in section 4 of
// docs/superpowers/specs/tradingview-drawing-tools.md.
func legendChart(typ Type) *Chart {
	c := New(shaper, Dark)
	c.SetType(typ)
	c.SetSeries(&Data{Symbol: "BINANCE:BTCUSDT", Tf: "1W", Provider: "Binance", Bars: []series.Candle{
		{Time: 1700438400, Open: 59000, High: 60500, Low: 58000, Close: 60013.02, Volume: 1234567},
		{Time: 1701043200, Open: 60013.02, High: 61500, Low: 40832.87, Close: 46694.97, Volume: 470820},
	}})
	return c
}

// texts is what each row of the legend for bar i says.
func texts(c *Chart, i int) [][]string {
	var rows [][]string
	for _, r := range c.legendRows(&c.last, i) {
		var row []string
		for _, p := range r.parts {
			row = append(row, p.text)
		}
		rows = append(rows, row)
	}
	return rows
}

// studyRowParts is what each indicator row of the legend for bar i says, in the studies' order.
func studyRowParts(c *Chart, i int) [][]legendPart {
	var rows [][]legendPart
	for k := range c.studies {
		if s := &c.studies[k]; c.hasRow(s) {
			rows = append(rows, c.studyParts(nil, s, i, 2))
		}
	}
	return rows
}

// showsValue is showsText for a value that is another one for each bar, which the legend paints glyph by
// glyph (valueText): whether o draws each of its glyphs in size, at the place between two pixels it has
// in a value drawn alone.
func showsValue(c *Chart, o *op.Ops, s string, size unit.Sp) bool {
	gtx := c.gtx()
	c.valueText(gtx, s, size, c.Theme.Text, font.Normal)
	want, got := dump(gtx.Ops), dump(o)
	for l := range want.lists {
		if _, ok := got.lists[l]; !ok && l != unsafe.Pointer(&gtx.Ops.Internal) {
			return false
		}
	}
	return len(want.lists) > 1
}

// studyTexts is the texts of studyRowParts.
func studyTexts(c *Chart, i int) [][]string {
	var rows [][]string
	for _, r := range studyRowParts(c, i) {
		var row []string
		for _, p := range r {
			row = append(row, p.text)
		}
		rows = append(rows, row)
	}
	return rows
}

// The volume's value has its column's colour without the alpha.
var volUp, volDown = withAlpha(Dark.VolumeUp, 255), withAlpha(Dark.VolumeDown, 255)

func checkTexts(t *testing.T, name string, got [][]string, want ...[]string) {
	t.Helper()
	if !slices.EqualFunc(got, want, slices.Equal[[]string]) {
		t.Errorf("%s: the legend is\n%q, want\n%q", name, got, want)
	}
}

func TestLegendRows(t *testing.T) {
	c := legendChart(Candles)
	checkTexts(t, "second bar", texts(c, 1),
		[]string{"BTCUSDT · 1W · Binance"},
		[]string{"O", "60,013.02", "H", "61,500.00", "L", "40,832.87", "C", "46,694.97", "−13,318.05 (−22.19%)"},
		[]string{"Vol · BTC", "470.82 K"})
	rows := c.legendRows(&c.last, 1)
	if p := rows[0].parts[0]; p.col != Dark.Legend || p.size != 16 || p.weight != font.Normal || p.perBar {
		t.Errorf("title %+v", p)
	}
	for k, p := range rows[1].parts {
		col, gap, value := Dark.Down, unit.Dp(6), true
		if k%2 == 0 && k < 8 { // a letter
			col, gap, value = Dark.Legend, 1, false
		}
		// A value is painted glyph by glyph (valueText), a letter as one path.
		if p.col != col || p.size != 13 || p.weight != font.Normal || k < 8 && p.gapAfter != gap || p.perBar != value {
			t.Errorf("prices, part %d: %+v", k, p)
		}
	}
	if p := rows[2].parts; p[0].col != Dark.Legend || p[1].col != volDown || p[0].size != 13 || p[1].size != 13 || p[0].perBar || !p[1].perBar {
		t.Errorf("volume %+v", p)
	}
}

func TestLegendFirstBarHasNoChange(t *testing.T) {
	c := legendChart(Candles)
	checkTexts(t, "first bar", texts(c, 0),
		[]string{"BTCUSDT · 1W · Binance"},
		[]string{"O", "59,000.00", "H", "60,500.00", "L", "58,000.00", "C", "60,013.02"},
		[]string{"Vol · BTC", "1.23 M"})
	rows := c.legendRows(&c.last, 0)
	for k, p := range rows[1].parts { // the bar is up
		if want := (map[bool]color.NRGBA{true: Dark.Up, false: Dark.Legend})[k%2 == 1]; p.col != want {
			t.Errorf("%q is %v", p.text, p.col)
		}
	}
	if p := rows[2].parts[1]; p.col != volUp {
		t.Errorf("the volume is %v, its column is up", p.col)
	}
}

func TestLegendNoVolumeRowForPriceOnly(t *testing.T) {
	for _, typ := range Types {
		c, _ := typeChart(typ, fixtureBars(t, 500))
		want := 3
		switch typ {
		case Renko, LineBreak, Kagi, PointFigure:
			want = 2
		}
		if n := len(c.legendRows(&c.last, 5)); n != want {
			t.Errorf("%s: %d rows, want %d", typ.ID(), n, want)
		}
		c.ShowVolume = false
		if n := len(c.legendRows(&c.last, 5)); n != 2 {
			t.Errorf("%s: %d rows with volume off, want 2", typ.ID(), n)
		}
	}
}

// The values are the display bars', and the change is from one display bar to the next. The types that
// only draw the close show that alone and without a letter, as on TradingView. Kagi has all four there.
func TestLegendShowsDisplayBars(t *testing.T) {
	for _, typ := range Types {
		c, _ := typeChart(typ, fixtureBars(t, 500))
		bars := DisplayBars(typ, c.data.Bars)
		for _, i := range []int{1, 7, len(bars) - 1} {
			b, p := bars[i], bars[i-1]
			want := []string{
				"O", scale.FormatPrice(b.Open), "H", scale.FormatPrice(b.High), "L", scale.FormatPrice(b.Low),
				"C", scale.FormatPrice(b.Close), scale.Conv{Fixed: true, Decimals: 2}.FormatChange(p.Close, b.Close),
			}
			switch typ {
			case Line, LineMarkers, StepLine, Area, Baseline, Columns:
				want = want[7:]
			}
			if got := texts(c, i)[1]; !slices.Equal(got, want) {
				t.Errorf("%s bar %d: %q, want %q", typ.ID(), i, got, want)
			}
		}
	}
}

// The prices and the change have the colour that the type draws the bar in, whichever way the change
// goes. The volume goes by close against open, as its column does.
func TestLegendColours(t *testing.T) {
	up, down, line := Dark.Up, Dark.Down, Dark.Accent
	for _, tc := range []struct {
		name              string
		prev, open, close float64
		change            string
		candles, hollow   color.NRGBA // candles and bars, hollow candles and columns
	}{
		{"up", 100, 101, 110, "+10.00 (+10.00%)", up, up},
		{"down", 100, 95, 90, "−10.00 (−10.00%)", down, down},
		{"higher than before, lower than its open", 100, 120, 110, "+10.00 (+10.00%)", down, up},
		{"lower than before, higher than its open", 100, 80, 90, "−10.00 (−10.00%)", up, down},
		{"unchanged", 100, 100, 100, "0.00 (0.00%)", up, up},
		{"from 0", 0, 4, 5, "", up, up}, // there is no percentage
		{"from a negative price", -20, -20, -10, "+10.00 (+50.00%)", up, up},
	} {
		for typ, want := range map[Type]color.NRGBA{
			Candles: tc.candles, Bars: tc.candles, HollowCandles: tc.hollow, Columns: tc.hollow,
			Line: line, LineMarkers: line, StepLine: line, Area: line,
		} {
			name := typ.ID() + ", " + tc.name
			c := legendChart(typ)
			c.data.Bars[0].Close, c.data.Bars[1].Open, c.data.Bars[1].Close = tc.prev, tc.open, tc.close
			rows := c.legendRows(&c.last, 1)
			changes := 0
			for _, p := range rows[1].parts {
				switch p.text {
				case "O", "H", "L", "C":
					if p.col != Dark.Legend {
						t.Errorf("%s: %q is %v", name, p.text, p.col)
					}
					continue
				case tc.change:
					changes++
				}
				if p.col != want {
					t.Errorf("%s: %q is %v, want %v", name, p.text, p.col, want)
				}
			}
			if changes != 1 && tc.change != "" || strings.Contains(rows[1].parts[len(rows[1].parts)-1].text, "%") != (tc.change != "") {
				t.Errorf("%s: %+v, the change is %q", name, rows[1].parts, tc.change)
			}
			volume := volUp
			if tc.close < tc.open {
				volume = volDown
			}
			if got := rows[2].parts[1].col; got != volume {
				t.Errorf("%s: the volume is %v", name, got)
			}
		}
	}
}

// With every type, the legend of a bar has the colour that the last price would have if the bar was the
// last one.
func TestLegendHasTheBarsColour(t *testing.T) {
	for _, typ := range Types {
		c, _ := typeChart(typ, fixtureBars(t, 3000))
		f := &c.last
		seen := map[color.NRGBA]int{}
		for i := f.lo; i <= f.hi; i++ {
			col := c.barColor(f, i)
			seen[col]++
			parts := c.legendRows(f, i)[1].parts
			if got := parts[len(parts)-1].col; got != col {
				t.Errorf("%s: the change of bar %d is %v, the bar %v", typ.ID(), i, got, col)
			}
			switch typ {
			case HeikinAshi, Renko, LineBreak, RangeBars:
				if b := c.disp.bars[i]; col == Dark.Up != (b.Close >= b.Open) {
					t.Errorf("%s: bar %d is %v", typ.ID(), i, col)
				}
			case Kagi:
				if col == Dark.Up != c.disp.yang[i] {
					t.Errorf("%s: bar %d is %v", typ.ID(), i, col)
				}
			case PointFigure:
				if col == Dark.Up != c.disp.cols[i].Up {
					t.Errorf("%s: bar %d is %v", typ.ID(), i, col)
				}
			case Baseline:
				if col == Dark.Up != (c.disp.bars[i].Close >= f.middlePrice()) {
					t.Errorf("%s: bar %d is %v", typ.ID(), i, col)
				}
			}
		}
		want := 2
		switch typ {
		case Line, LineMarkers, StepLine, Area:
			want = 1
		}
		if len(seen) != want {
			t.Errorf("%s: colours %v", typ.ID(), seen)
		}
	}
}

// What isn't a number is a dash in the text's colour, and the change is from the last bar before this
// one that has a price.
func TestLegendWithoutPrices(t *testing.T) {
	title := []string{"BTCUSDT · 1W · Binance"}
	c := legendChart(Candles)
	none := series.Candle{Time: 1701648000, Open: nan, High: nan, Low: nan, Close: nan, Volume: nan}
	after := series.Candle{Time: 1702252800, Open: nan, High: 50000, Low: 46000, Close: 48000, Volume: 12}
	c.data.Bars = append(c.data.Bars, none, after)
	c.SetSeries(c.data)
	checkTexts(t, "no price", texts(c, 2), title,
		[]string{"O", "—", "H", "—", "L", "—", "C", "—"}, []string{"Vol · BTC", "—"})
	for _, r := range c.legendRows(&c.last, 2) {
		for _, p := range r.parts {
			if p.col != Dark.Legend {
				t.Errorf("no price: %q is %v", p.text, p.col)
			}
		}
	}
	checkTexts(t, "after the gap", texts(c, 3), title,
		[]string{"O", "—", "H", "50,000.00", "L", "46,000.00", "C", "48,000.00", "+1,305.03 (+2.79%)"}, []string{"Vol · BTC", "12"})
	if p := c.legendRows(&c.last, 3)[1].parts; p[1].col != Dark.Legend || p[3].col != Dark.Up || p[8].col != Dark.Up {
		t.Errorf("after the gap: %+v", p)
	}
}

func TestLegendOverlays(t *testing.T) {
	blue, red := theme.Hex("#2962ff"), theme.Hex("#ff0000")
	c := legendChart(Candles)
	c.SetLines([]Overlay{
		{Label: "EMA 21", Color: blue, Values: []float64{nan, 50000.5}},
		{Label: "too short", Color: blue, Values: []float64{1}},
		{Label: "SMA 9", Color: red, Values: []float64{1.5, 0.25}},
	})
	// The line with a value too few isn't drawn and has no row, as in 1a.
	for i, want := range [][2]string{{"∅", "1.50"}, {"50,000.50", "0.25"}} {
		checkTexts(t, "overlays", studyTexts(c, i), []string{"EMA 21", want[0]}, []string{"SMA 9", want[1]})
	}
	if p := studyRowParts(c, 0)[0]; p[0].col != Dark.Legend || p[1].col != Dark.Legend {
		t.Errorf("no value: %+v", p)
	}
	if p := studyRowParts(c, 1)[0]; p[0].col != Dark.Legend || p[1].col != blue {
		t.Errorf("%+v", p)
	}
}

func TestLegendTitleAndUnit(t *testing.T) {
	for _, tc := range []struct{ symbol, provider, title, vol string }{
		{"NASDAQ:AAPL", "Yahoo", "AAPL · 1W · Yahoo", "Vol"},
		{"NASDAQ:AAPL", "", "AAPL · 1W · NASDAQ", "Vol"},
		{"BINANCE:ETHBTC", "Binance", "ETHBTC · 1W · Binance", "Vol · ETH"},
		{"AAPL", "Yahoo", "AAPL · 1W · Yahoo", "Vol"},
		{"SPREAD:BINANCE:BTCUSDT / BINANCE:ETHUSDT", "Binance + Binance", "BTCUSDT/ETHUSDT · 1W · Binance + Binance", "Vol"},
	} {
		c := legendChart(Candles)
		c.data.Symbol, c.data.Provider = tc.symbol, tc.provider
		if got := texts(c, 1); got[0][0] != tc.title || got[2][0] != tc.vol {
			t.Errorf("%s: %q and %q", tc.symbol, got[0][0], got[2][0])
		}
	}
}

// The legend's text is 16 sp for the title and 13 sp for the rest, in the regular weight as TradingView's:
// none of it is the small text that SmallWeight is for.
func TestLegendSmallWeight(t *testing.T) {
	c := legendChart(Candles)
	c.Theme.SmallWeight = font.Medium
	c.SetLines([]Overlay{{Label: "EMA", Values: []float64{1, 2}}})
	rows := c.legendRows(&c.last, 1)
	rows = append(rows, legendRow{studyRowParts(c, 1)[0]})
	for k, r := range rows {
		for _, p := range r.parts {
			if want := (map[bool]unit.Sp{true: 16, false: 13})[k == 0]; p.weight != font.Normal || p.size != want {
				t.Errorf("row %d: %+v", k, p)
			}
		}
	}
}

// The legend is for the hovered bar, with or without a price. Without a pointer it is for the last bar
// that has one, also when that is out of view.
func TestLegendBar(t *testing.T) {
	c := testChart()
	n := len(c.disp.bars)
	c.data.Bars[n-1].Close = nan
	c.SetSeries(c.data)
	var r input.Router
	var ops op.Ops
	layoutFrame(c, &r, &ops)
	check := func(name string, want int) {
		t.Helper()
		if got := legendBar(&c.last); got != want {
			t.Errorf("%s: bar %d, want %d", name, got, want)
		}
	}
	check("no pointer", n-2)
	for _, i := range []int{n - 50, n - 1} {
		x := float32(c.last.view.X(float64(i)) * c.last.ratio)
		if i == n-1 {
			x += 20 // right of the last bar
		}
		c.SetHover(win(x, 0))
		layoutFrame(c, &r, &ops)
		check("hovering", i)
	}
	c.hovering = false
	c.Pan(3000)
	layoutFrame(c, &r, &ops)
	if c.last.hi >= n-2 {
		t.Fatal("the last bar is in view")
	}
	check("scrolled back", n-2)
}

// A row ends 8 dp before the plot's right edge, as TradingView's legend does, and so never on the price
// axis. An indicator pane's rows end 112 dp before that, but in a narrow plot.
func TestLegendArea(t *testing.T) {
	c := testChart()
	rsi := rsiStudy(2000, 1)
	rsi.Args = "14 close, smoothed over 9"
	c.SetStudies([]Study{rsi})
	var r input.Router
	var ops op.Ops
	gtx := testContext()
	for _, size := range []image.Point{{X: 300, Y: 200}, {X: 800, Y: 500}} { // dp
		for _, ratio := range []float32{1, 1.5, 2} {
			gtx.Metric = unit.Metric{PxPerDp: ratio, PxPerSp: ratio}
			gtx.Constraints.Max = image.Pt(int(float32(size.X)*ratio), int(float32(size.Y)*ratio))
			layoutIn(c, &r, &ops, gtx)
			f := &c.last
			if got, want := f.legendArea(), image.Rect(0, 0, f.plot.Max.X-f.px(8), f.plot.Max.Y); got != want || got.Empty() {
				t.Errorf("%v at %g×: %v, want %v", size, ratio, got, want)
			}
			row, ok := hitOf(c, actRow, "rsi")
			limit := f.plot.Max.X - f.px(120)
			if size.X == 300 { // a narrow plot leaves out the 112 (legendNarrow)
				limit = f.plot.Max.X - f.px(8)
			}
			if !ok || row.Max.X > limit {
				t.Errorf("%v at %g×: the pane's row is %v (%v), the limit %d", size, ratio, row, ok, limit)
			}
		}
	}
	f := c.last
	f.size.X, f.plot.Max.X = 100, 8
	if got := f.legendArea(); !got.Empty() {
		t.Errorf("in a plot of 4 dp: %v", got)
	}
}

// BenchmarkOverlay builds the ops of what is drawn over the body: with the pointer going back and forth
// between two bars, whose texts the shaper then knows, and with a bar it hasn't seen in every frame.
func BenchmarkOverlay(b *testing.B) {
	for _, lines := range []int{0, 1, 5} {
		for _, bars := range []int{2, 50000} {
			b.Run(fmt.Sprintf("%d lines, %d bars", lines, bars), func(b *testing.B) {
				c, _ := typeChart(Candles, fixtureBars(b, 50000))
				var ls []Overlay
				for k := range lines {
					ls = append(ls, Overlay{Label: fmt.Sprintf("EMA %d", k), Color: Dark.Accent, Values: make([]float64, 50000)})
					for i := range ls[k].Values {
						ls[k].Values[i] = c.disp.bars[i].Close * (1 + float64(k+1)/100)
					}
				}
				c.SetLines(ls)
				gtx := benchContext()
				c.SetHover(f32.Pt(800, 600))
				c.Layout(gtx)
				b.ReportAllocs()
				for n := range b.N {
					c.last.hover = n % bars
					gtx.Ops.Reset()
					c.drawOverlay(gtx, &c.last)
				}
			})
		}
	}
}

// The label takes as much room as Gio's own and draws the same paths.
func TestLabelIsLikeGios(t *testing.T) {
	c := testChart()
	for _, s := range []string{
		"", " ", "0", "97,123.45", "Sun 06 Dec '26   00:00", "BTCUSDT · 1h · Binance", "−12.5%", "Ťy",
		strings.Repeat("8", 32), "EMA 200 of the average of high, low and close, 1 day",
	} {
		for _, size := range []unit.Sp{fontSize, 12, 13} {
			for _, w := range []font.Weight{font.Normal, font.SemiBold} {
				gtx := testContext()
				gtx.Constraints = layout.Constraints{Max: image.Pt(1<<20, 1<<20)}
				var got, want op.Ops
				size1 := c.label(gtx, &got, s, size, c.Theme.Text, w)
				gtx.Ops = &want
				m := op.Record(&want)
				paint.ColorOp{Color: c.Theme.Text}.Add(&want)
				fnt := c.Theme.Font
				fnt.Weight = w
				size2 := widget.Label{MaxLines: 1}.Layout(gtx, c.shaper, fnt, size, s, m.Stop())
				if size1 != size2 {
					t.Errorf("%q at %v, %v: %v, Gio's is %v", s, size, w, size1, size2)
				}
				// The shaper has one op list for each path, and both lists call it.
				paths := dump(&got).lists
				delete(paths, unsafe.Pointer(&got.Internal))
				for p := range paths {
					if _, ok := dump(&want).lists[p]; !ok {
						t.Errorf("%q at %v, %v: draws a path that Gio's doesn't", s, size, w)
					}
				}
				if n := (len([]rune(s)) + 31) / 32; strings.TrimSpace(s) != "" && len(paths) != n {
					t.Errorf("%q at %v, %v: %d paths, want %d", s, size, w, len(paths), n)
				}
			}
		}
	}
}

// emaStudy is an EMA-like line on the price pane with a value for each of n bars, from 1000 up.
func emaStudy(n int) Study {
	return Study{ID: "e1", Name: "EMA", Args: "21 close",
		Series: []Series{{Kind: LineSeries, Label: "EMA", Color: theme.Hex("#2962ff"), Values: rising(n, 1000)}}}
}

// legendMouse is a chart of 2,000 test bars with the studies, and a mouse on it.
func legendMouse(st ...Study) (*Chart, *mouse) {
	c := testChart()
	c.SetStudies(st)
	return c, newMouse(c)
}

// hitOf is where the legend last drew the target of act for study, and whether it did.
func hitOf(c *Chart, act LegendAct, study string) (image.Rectangle, bool) {
	for _, h := range c.leg.hits {
		if h.act == act && h.study == study {
			return h.r, true
		}
	}
	return image.Rectangle{}, false
}

// middle is the middle of r, which is in the chart's device pixels, as the mouse takes it.
func middle(r image.Rectangle) (x, y float32) {
	return float32(r.Min.X+r.Max.X) / 2, float32(r.Min.Y+r.Max.Y) / 2
}

// onto moves the mouse onto the target of act for study, which has to be drawn.
func onto(t *testing.T, m *mouse, act LegendAct, study string) image.Rectangle {
	t.Helper()
	r, ok := hitOf(m.c, act, study)
	if !ok {
		t.Fatalf("the legend has nothing for act %d of %q", act, study)
	}
	m.hover(middle(r))
	return r
}

// A study's row has its name, its inputs and each series' value at the hovered bar, or at the last one
// without a crosshair, in TradingView's sizes and colours.
func TestStudyRows(t *testing.T) {
	macd := macdStudy(2000, 0)
	macd.ID, macd.Name, macd.Args = "m1", "MACD", "12 26 close 9"
	vol := Study{ID: "v1", Name: "OBV", VolumeFormat: true, Series: []Series{{Label: "OBV", Color: theme.Hex("#ff6d00"), Values: constant(1990, 470820)}}}
	c, m := legendMouse(emaStudy(2000), macd, vol)
	if c.last.hover >= 0 {
		t.Fatal("the crosshair is on before the pointer is")
	}
	checkTexts(t, "last bar", studyTexts(c, legendBar(&c.last)),
		[]string{"EMA", "21 close", "2,999.00"},
		// MACD is in prices: the symbol's 2 decimals at 2,999 (Ruling 1b-AD).
		[]string{"MACD", "12 26 close 9", "0.38", "−1.10", "−1.48"},
		[]string{"OBV", "∅"})
	if !showsValue(c, &m.ops, "2,999.00", 13) || !showsText(c, &m.ops, "21 close", 13, font.Normal) {
		t.Error("the last bar's row isn't drawn in 13 sp")
	}

	m.hover(700, 500)
	bar := c.last.hover
	if bar < 0 || bar == 1999 || bar >= 1990 {
		t.Fatalf("hovered bar %d", bar)
	}
	rows := studyRowParts(c, legendBar(&c.last))
	want := scale.FormatPrice(1000 + float64(bar))
	if got := rows[0][2].text; got != want || !showsValue(c, &m.ops, want, 13) {
		t.Errorf("at bar %d the EMA's value is %q, want %q, drawn", bar, got, want)
	}
	if p := rows[0]; p[0].col != Dark.Legend || p[1].col != Dark.LegendArgs || p[2].col != theme.Hex("#2962ff") {
		t.Errorf("the name, inputs and value are %v, %v and %v", p[0].col, p[1].col, p[2].col)
	}
	// A histogram's value has its column's colour, and a study in volumes its format.
	if got, want := rows[1][2].col, macd.Series[0].Colors[bar]; got != want {
		t.Errorf("the histogram's value is %v, its column %v", got, want)
	}
	if got := rows[2][1].text; got != "470.82 K" {
		t.Errorf("a volume is %q", got)
	}
	for _, p := range slices.Concat(rows...) {
		if p.size != 13 || p.weight != font.Normal {
			t.Errorf("%q is %v sp, weight %v", p.text, p.size, p.weight)
		}
	}
}

// Each pane's studies have their rows in that pane: the price pane's after the title's row and the
// volume's, 24 dp each from 4 dp below the pane's top, and an indicator pane's from 4 dp below its top, as
// measured on TradingView.
func TestRowsAreInTheirPane(t *testing.T) {
	rsi, macd := rsiStudy(2000, 1), macdStudy(2000, 2)
	c, _ := legendMouse(emaStudy(2000), rsi, macd, Study{ID: "e2", Name: "SMA", Series: []Series{{Values: rising(2000, 900)}}})
	f := &c.last
	if len(f.panes) != 2 {
		t.Fatalf("%d panes", len(f.panes))
	}
	for _, tc := range []struct {
		id   string
		x, y int
	}{
		{LegendVolume, f.px(4), f.px(4 + 24)},
		{"e1", f.px(4), f.px(4 + 2*24)},
		{"e2", f.px(4), f.px(4 + 3*24)},
		{"rsi", f.px(4), f.panes[0].rect.Min.Y + f.px(4)},
		{"macd", f.px(4), f.panes[1].rect.Min.Y + f.px(4)},
	} {
		r, ok := hitOf(c, actRow, tc.id)
		if !ok || r.Min != image.Pt(tc.x, tc.y) || r.Dy() != f.px(24) {
			t.Errorf("%s: its row is at %v (%v), want one %d high at %d, %d", tc.id, r, ok, f.px(24), tc.x, tc.y)
		}
	}
	// The button that hides the rows is under the price pane's last one, and the other panes have none.
	if r, ok := hitOf(c, ActCollapse, ""); !ok || r != image.Rect(f.px(9), f.px(4+4*24+3), f.px(9+29), f.px(4+4*24+3+21)) {
		t.Errorf("the collapse button is at %v (%v)", r, ok)
	}
	n := 0
	for _, h := range c.leg.hits {
		if h.act == ActCollapse {
			n++
		}
	}
	if n != 1 {
		t.Errorf("%d collapse buttons", n)
	}
}

// A study that failed says why in the down colour, and one that waits for its values has the loading
// dots, which ask for the frames that move them.
func TestErrorAndPendingRows(t *testing.T) {
	failed, waiting := emaStudy(2000), emaStudy(2000)
	failed.Err = "Its source indicator is missing"
	waiting.ID, waiting.Pending = "e2", true
	c, m := legendMouse(failed, waiting)
	rows := studyRowParts(c, 1999)
	checkTexts(t, "rows", studyTexts(c, 1999), []string{"EMA", "21 close", "Its source indicator is missing"}, []string{"EMA", "21 close"})
	if p := rows[0][2]; p.col != Dark.Down {
		t.Errorf("the error is %v", p.col)
	}
	if !showsText(c, &m.ops, "Its source indicator is missing", 13, font.Normal) {
		t.Error("the error isn't drawn")
	}
	if _, due := m.r.WakeupTime(); !due {
		t.Error("a study that waits for its values has no loading dots: no frame is due")
	}
	before := dump(&m.ops).sum
	m.gtx.Now = time.Now().Add(400 * time.Millisecond)
	m.frame()
	if dump(&m.ops).sum == before {
		t.Error("the dots look the same 400 ms later")
	}
	// The row with the dots is as wide as they need, so the pointer has it there too.
	e1, _ := hitOf(c, actRow, "e1")
	e2, _ := hitOf(c, actRow, "e2")
	if e2.Dx() <= 0 || e2.Dx() >= e1.Dx() {
		t.Errorf("the rows are %v and %v wide", e1.Dx(), e2.Dx())
	}

	waiting.Pending = false
	c.SetStudies([]Study{waiting})
	m.frame()
	m.r.WakeupTime()
	m.frame()
	if _, due := m.r.WakeupTime(); due {
		t.Error("a frame is due without loading dots")
	}
}

// A hidden study's row is greyed and has no values, and the button that shows it again stays on it.
func TestHiddenRowIsDim(t *testing.T) {
	st := emaStudy(2000)
	st.Hidden = true
	c, m := legendMouse(st)
	rows := studyRowParts(c, 1999)
	checkTexts(t, "hidden", studyTexts(c, 1999), []string{"EMA", "21 close"})
	if p := rows[0]; p[0].col != Dark.LegendOff || p[1].col != Dark.LegendOff {
		t.Errorf("the name and the inputs are %v and %v", p[0].col, p[1].col)
	}
	eye, ok := hitOf(c, ActHide, "e1")
	if _, settings := hitOf(c, ActSettings, "e1"); !ok || settings {
		t.Fatalf("away from the pointer the row has Show: %v, Settings: %v", ok, settings)
	}
	if row, _ := hitOf(c, actRow, "e1"); eye.Dx() != c.last.px(28) || eye.Dy() != c.last.px(24) || eye.Max.X != row.Max.X {
		t.Errorf("the button is %v in the row %v", eye, row)
	}
	m.hover(middle(eye))
	if tip := c.LegendTip(); tip != "Show" {
		t.Errorf("its tooltip is %q", tip)
	}
	if _, ok := hitOf(c, ActRemove, "e1"); !ok {
		t.Error("under the pointer the row doesn't have all its buttons")
	}
	m.click(middle(eye))
	if ev := c.LegendEvents(); !slices.Equal(ev, []LegendEvent{{Act: ActHide, Study: "e1"}}) {
		t.Errorf("a click on Show reports %v", ev)
	}
}

// A row has its buttons only while the pointer is on it: Hide, Settings and Remove, 28 dp each, from the
// end of the name's box. The crosshair is off meanwhile.
func TestHoverShowsTheButtons(t *testing.T) {
	c, m := legendMouse(emaStudy(2000), rsiStudy(2000, 1))
	buttons := func() (n int) {
		for _, h := range c.leg.hits {
			if h.act == ActHide || h.act == ActSettings || h.act == ActRemove {
				n++
			}
		}
		return n
	}
	m.hover(700, 500)
	if n := buttons(); n != 0 || c.last.hover < 0 {
		t.Fatalf("%d buttons with the pointer on the plot, hovered bar %d", n, c.last.hover)
	}
	rest := dump(&m.ops).sum
	for _, id := range []string{"e1", "rsi"} {
		onto(t, m, actRow, id)
		row, _ := hitOf(c, actRow, id)
		f := &c.last
		if n := buttons(); n != 3 || c.last.hover >= 0 {
			t.Fatalf("%s: %d buttons with the pointer on the row, hovered bar %d", id, n, c.last.hover)
		}
		if dump(&m.ops).sum == rest {
			t.Errorf("%s: the row looks the same under the pointer", id)
		}
		// The buttons' box is 86 dp wide: three buttons, 1 dp of margin and the border.
		if hide, _ := hitOf(c, ActHide, id); id == "rsi" && row.Max.X-hide.Min.X != f.px(86) {
			t.Errorf("%s: the buttons' box is %d px wide", id, row.Max.X-hide.Min.X)
		}
		x := -1
		for _, act := range []LegendAct{ActHide, ActSettings, ActRemove} {
			r, _ := hitOf(c, act, id)
			if r.Dx() != f.px(28) || r.Min.Y != row.Min.Y || r.Dy() != f.px(24) || x >= 0 && r.Min.X != x {
				t.Errorf("%s: button %d is at %v, after one that ends at %d", id, act, r, x)
			}
			x = r.Max.X
		}
		// Each button changes under the pointer and again while it is pressed.
		over := dump(&m.ops).sum
		r, _ := hitOf(c, ActSettings, id)
		m.hover(middle(r))
		on := dump(&m.ops).sum
		m.press(middle(r))
		if down := dump(&m.ops).sum; on == over || down == on {
			t.Errorf("%s: Settings looks the same under the pointer or pressed", id)
		}
		m.release(middle(r))
		c.LegendEvents()
		if got := m.r.Cursor(); got != pointer.CursorDefault {
			t.Errorf("%s: the cursor on a button is %v", id, got)
		}
	}
	m.hover(700, 500)
	if n := buttons(); n != 0 || c.last.hover < 0 {
		t.Errorf("back on the plot: %d buttons, hovered bar %d", n, c.last.hover)
	}
	// A line of 1a has a row and no buttons: the title, the volume's row and the collapse button are all
	// that takes the pointer.
	lines := testChart()
	lines.SetLines([]Overlay{{Label: "EMA", Color: theme.Hex("#2962ff"), Values: rising(2000, 100)}})
	lm := newMouse(lines)
	lm.hover(40, float32(lines.last.px(4+2*24+12)))
	if len(lines.leg.hits) != 3 || lines.last.hover < 0 {
		t.Errorf("a line's row takes the pointer: %+v, hovered bar %d", lines.leg.hits, lines.last.hover)
	}
}

// A click on a button reports it with the study's ID, once, and a click on the title reports ActTitle.
// The row itself reports nothing, and neither does a press that is let go elsewhere.
func TestLegendButtonsReportEvents(t *testing.T) {
	c, m := legendMouse(emaStudy(2000), rsiStudy(2000, 1))
	if ev := c.LegendEvents(); len(ev) != 0 {
		t.Fatalf("events before a click: %v", ev)
	}
	for _, id := range []string{"e1", "rsi"} {
		for _, act := range []LegendAct{ActHide, ActSettings, ActRemove} {
			onto(t, m, actRow, id)
			r := onto(t, m, act, id)
			m.click(middle(r))
			if ev := c.LegendEvents(); !slices.Equal(ev, []LegendEvent{{Act: act, Study: id}}) {
				t.Errorf("a click on button %d of %s reports %v", act, id, ev)
			}
			if ev := c.LegendEvents(); len(ev) != 0 {
				t.Errorf("the click is reported again: %v", ev)
			}
		}
	}
	title, ok := hitOf(c, ActTitle, "")
	if !ok || title.Min != image.Pt(c.last.px(9), c.last.px(4)) || title.Dy() != c.last.px(24) {
		t.Fatalf("the title is at %v (%v)", title, ok)
	}
	m.click(middle(title))
	if ev := c.LegendEvents(); !slices.Equal(ev, []LegendEvent{{Act: ActTitle}}) {
		t.Errorf("a click on the title reports %v", ev)
	}

	view := c.view
	row := onto(t, m, actRow, "e1")
	m.click(float32(row.Min.X+10), float32(row.Min.Y+10))
	r := onto(t, m, ActRemove, "e1")
	m.press(middle(r))
	m.drag(700, 500)
	m.release(700, 500)
	m.send(pointer.Press, pointer.ButtonSecondary, float32(r.Min.X+5), float32(r.Min.Y+5))
	m.release(float32(r.Min.X+5), float32(r.Min.Y+5))
	if ev := c.LegendEvents(); len(ev) != 0 || c.view != view {
		t.Errorf("a click on the row, a press let go elsewhere or the other button reports %v; the view moved: %v", ev, c.view != view)
	}
}

// LegendHover is the button under the pointer with its place, and LegendTip its name. The title and a
// row outside its buttons have no tooltip.
func TestLegendHoverForTooltips(t *testing.T) {
	c, m := legendMouse(emaStudy(2000))
	if _, _, ok := c.LegendHover(); ok || c.LegendTip() != "" {
		t.Fatal("a button is hovered before the pointer is there")
	}
	onto(t, m, actRow, "e1")
	if _, _, ok := c.LegendHover(); ok || c.LegendTip() != "" {
		t.Error("the row itself has a tooltip")
	}
	for act, tip := range map[LegendAct]string{ActHide: "Hide", ActSettings: "Settings", ActRemove: "Remove"} {
		want := onto(t, m, act, "e1")
		if got, r, ok := c.LegendHover(); !ok || got != act || r != want || c.LegendTip() != tip {
			t.Errorf("on button %d: %d at %v (%v), %q; want it at %v, %q", act, got, r, ok, c.LegendTip(), want, tip)
		}
	}
	onto(t, m, ActTitle, "")
	if _, _, ok := c.LegendHover(); ok {
		t.Error("the title has a tooltip")
	}
	want := onto(t, m, ActCollapse, "")
	if got, r, ok := c.LegendHover(); !ok || got != ActCollapse || r != want || c.LegendTip() != "Hide indicators legend" {
		t.Errorf("on the collapse button: %d at %v (%v), %q", got, r, ok, c.LegendTip())
	}
	m.hover(700, 500)
	if _, _, ok := c.LegendHover(); ok {
		t.Error("a button is hovered with the pointer on the plot")
	}
}

// The button under the price pane's rows reports ActCollapse. With LegendCollapsed the volume's row and
// the indicators' are gone, the button is where they started, with the arrow turned and their number, and
// an indicator pane keeps its row.
func TestCollapse(t *testing.T) {
	c, m := legendMouse(emaStudy(2000), rsiStudy(2000, 1))
	f := &c.last
	open := onto(t, m, ActCollapse, "")
	shown := dump(&m.ops).sum
	if !showsText(c, &m.ops, "Vol", 13, font.Normal) {
		t.Fatal("no volume row")
	}
	if tip := c.LegendTip(); tip != "Hide indicators legend" {
		t.Errorf("the tooltip is %q", tip)
	}
	m.click(middle(open))
	if ev := c.LegendEvents(); !slices.Equal(ev, []LegendEvent{{Act: ActCollapse}}) {
		t.Fatalf("a click on the button reports %v", ev)
	}
	if _, ok := hitOf(c, actRow, "e1"); !ok || c.LegendCollapsed {
		t.Fatal("the chart collapsed the legend itself")
	}

	c.LegendCollapsed = true
	m.frame()
	if _, ok := hitOf(c, actRow, "e1"); ok || showsText(c, &m.ops, "Vol", 13, font.Normal) || showsText(c, &m.ops, "21 close", 13, font.Normal) {
		t.Error("collapsed, the price pane still has the volume's row or the indicator's")
	}
	if _, ok := hitOf(c, actRow, "rsi"); !ok {
		t.Error("collapsed, the indicator pane lost its row")
	}
	shut, ok := hitOf(c, ActCollapse, "")
	if !ok || shut.Min != image.Pt(f.px(9), f.px(4+24+3)) || shut.Dy() != f.px(21) || shut.Dx() <= f.px(1+19+4+1) {
		t.Errorf("collapsed, the button is at %v (%v)", shut, ok)
	}
	if !showsText(c, &m.ops, "2", 13, font.Normal) || dump(&m.ops).sum == shown {
		t.Error("collapsed, the button doesn't say that two rows are hidden")
	}
	m.hover(middle(shut))
	if tip := c.LegendTip(); tip != "Show indicators legend" {
		t.Errorf("collapsed, the tooltip is %q", tip)
	}
	m.click(middle(shut))
	if ev := c.LegendEvents(); !slices.Equal(ev, []LegendEvent{{Act: ActCollapse}}) {
		t.Errorf("a click on the collapsed button reports %v", ev)
	}
	c.LegendCollapsed = false
	m.frame()
	if r, ok := hitOf(c, ActCollapse, ""); !ok || r != open {
		t.Errorf("shown again, the button is at %v, was at %v", r, open)
	}

	// With the volume's row alone the button is there, and its tooltip says "indicator", as TradingView's.
	c.SetStudies([]Study{rsiStudy(2000, 1)})
	m.frame()
	only := onto(t, m, ActCollapse, "")
	if tip := c.LegendTip(); only.Min.Y != f.px(4+2*24+3) || tip != "Hide indicator legend" {
		t.Errorf("with the volume alone the button is at %v, its tooltip %q", only, tip)
	}
	c.LegendCollapsed = true
	m.frame()
	onto(t, m, ActCollapse, "")
	if tip := c.LegendTip(); tip != "Show indicator legend" || showsText(c, &m.ops, "Vol", 13, font.Normal) {
		t.Errorf("collapsed with the volume alone: tooltip %q", tip)
	}
	// Without a row on the price pane there is no button, and nothing is hidden.
	c.ShowVolume = false
	m.frame()
	if _, ok := hitOf(c, ActCollapse, ""); ok {
		t.Error("without a row on the price pane there is a button")
	}
}

// The notes are under the rows, each on as many lines as it needs to stay within 420 dp.
func TestNotesWrap(t *testing.T) {
	c, m := legendMouse(emaStudy(2000))
	f := &c.last
	lines := func(s string) int {
		gtx := c.gtx()
		return c.wrapped(gtx, s, 11, c.Theme.LegendNote, f.px(420), f.px(20), image.Point{})
	}
	short, long := "Delayed by 15 minutes", strings.Repeat("Prices are from a fallback source and may lag. ", 4)
	if n := lines(short); n != 1 {
		t.Errorf("%q is on %d lines", short, n)
	}
	if n := lines(long); n < 3 {
		t.Errorf("a note of %d characters is on %d lines", len(long), n)
	}
	// No line is wider than 420 dp: the same text in half the width has about twice the lines.
	if a, b := lines(long), c.wrapped(c.gtx(), long, 11, c.Theme.LegendNote, f.px(210), f.px(20), image.Point{}); b < 2*a-1 {
		t.Errorf("%d lines in 420 dp and %d in 210", a, b)
	}
	before, builds := dump(&m.ops).sum, c.leg.builds
	c.Notes = []string{short, long}
	m.frame()
	if dump(&m.ops).sum == before || c.leg.builds != builds+1 {
		t.Error("the notes aren't drawn")
	}
	c.Notes = []string{short, long}
	m.frame()
	if c.leg.builds != builds+1 {
		t.Error("the same notes in another slice draw the legend again")
	}
	if c.Theme.LegendNote != theme.Hex("#f7a600") {
		t.Errorf("the notes are %v", c.Theme.LegendNote)
	}
}

// Beside the rows the legend takes nothing: the crosshair is on there, and a drag from there pans.
func TestThePlotStillGetsThePointerBesideRows(t *testing.T) {
	c, m := legendMouse(emaStudy(2000))
	row, _ := hitOf(c, actRow, "e1")
	x, y := float32(row.Max.X+60), float32(row.Min.Y+row.Dy()/2)
	m.hover(x, y)
	if c.last.hover < 0 || len(c.leg.hits) == 0 {
		t.Fatalf("right of the row the crosshair is off (hovered bar %d)", c.last.hover)
	}
	if got := m.r.Cursor(); got != pointer.CursorCrosshair {
		t.Errorf("the cursor there is %v", got)
	}
	v := c.view
	m.press(x, y)
	m.drag(x+200, y)
	m.release(x+200, y)
	if got, want := v.RightOffset-c.view.RightOffset, 100/v.Spacing; math.Abs(got-want) > 1e-9 {
		t.Errorf("a drag of 100 dp from beside the row moved the view by %v bars, want %v", got, want)
	}
	// A drag that starts on a row doesn't pan, and scrolling there zooms as on the plot.
	v = c.view
	r := onto(t, m, actRow, "e1")
	rx, ry := middle(r)
	m.press(rx, ry)
	m.drag(rx+200, ry)
	m.release(rx+200, ry)
	if c.view != v {
		t.Error("a drag from a row moved the view")
	}
	m.hover(rx, ry)
	m.r.Queue(pointer.Event{Kind: pointer.Scroll, Source: pointer.Mouse, Position: win(rx, ry), Scroll: f32.Pt(0, 120), Time: m.now})
	m.frame()
	if c.view.Spacing == v.Spacing {
		t.Error("scrolling on a row doesn't zoom")
	}
}

// The legend is drawn from its recording until what it shows changes.
func TestLegendIsCached(t *testing.T) {
	c, m := legendMouse(emaStudy(2000), rsiStudy(2000, 1))
	builds := c.leg.builds
	m.frame()
	m.frame()
	if c.leg.builds != builds {
		t.Fatalf("the legend was drawn %d times for frames with nothing new", c.leg.builds-builds)
	}
	m.hover(700, 500)
	bar := c.last.hover
	m.hover(701, 520) // the same bar
	if c.last.hover != bar || c.leg.builds != builds+1 {
		t.Errorf("bar %d then %d: drawn %d times", bar, c.last.hover, c.leg.builds-builds)
	}
	// A drag keeps the pointer on its bar.
	m.press(701, 520)
	m.drag(741, 520)
	m.release(741, 520)
	if c.last.hover != bar || c.leg.builds != builds+1 {
		t.Errorf("after a drag, on bar %d, was %d: drawn %d times", c.last.hover, bar, c.leg.builds-builds)
	}
	m.hover(900, 500)
	if c.last.hover == bar || c.leg.builds != builds+2 {
		t.Errorf("on another bar: drawn %d times", c.leg.builds-builds)
	}
	for _, tc := range []struct {
		name   string
		change func()
	}{
		{"the studies", func() { c.SetStudies([]Study{emaStudy(2000)}) }},
		{"the theme", func() { c.Theme = Light }},
		{"the row under the pointer", func() { onto(t, m, actRow, "e1") }},
		{"the button under the pointer", func() { onto(t, m, ActHide, "e1") }},
		{"LegendCollapsed", func() { c.LegendCollapsed = true }},
	} {
		name, change := tc.name, tc.change
		n := c.leg.builds
		change()
		m.frame()
		if c.leg.builds == n {
			t.Errorf("%s changed and the legend wasn't drawn again", name)
		}
	}
}

// BenchmarkLegend is what the legend of a chart with indicators on the price pane and in two panes costs
// a frame: for the same bar, which is drawn from the recording, and for another bar in every frame.
func BenchmarkLegend(b *testing.B) {
	for _, move := range []bool{false, true} {
		name := "same bar"
		if move {
			name = "another bar"
		}
		b.Run(name, func(b *testing.B) {
			p := newPanner(b, Candles, false, inPanes)
			c, f := p.c, &p.c.last
			ops := new(op.Ops)
			gtx := p.gtx
			gtx.Ops = ops
			b.ReportAllocs()
			for i := 0; b.Loop(); i++ {
				if move {
					f.hover = f.lo + i%(f.hi-f.lo)
				}
				ops.Reset()
				c.legend(gtx, f)
			}
		})
	}
}

// When a row goes and the next one moves up under a pointer that doesn't move, that row is the one under
// the pointer in the next frame, with its buttons, and a click there is for it.
func TestRowsMoveUnderAStillPointer(t *testing.T) {
	// The second row has the first one's title and two values, so that away from the pointer it reaches
	// to where the first one's Remove is.
	second := emaStudy(2000)
	second.ID = "e2"
	second.Series = append(second.Series, second.Series[0])
	c, m := legendMouse(emaStudy(2000), second)
	onto(t, m, actRow, "e1")
	r := onto(t, m, ActRemove, "e1")
	c.SetStudies([]Study{second}) // as the app does after Remove, with no event from the pointer
	m.frame()
	if act, at, ok := c.LegendHover(); !ok || act != ActRemove || c.leg.hover.study != "e2" || at != r {
		t.Fatalf("after the row above went, the pointer is on act %d of %q at %v (%v), want Remove of e2 at %v", act, c.leg.hover.study, at, ok, r)
	}
	if _, due := m.r.WakeupTime(); due {
		t.Error("the legend asks for another frame")
	}
	m.click(middle(r))
	if ev := c.LegendEvents(); !slices.Equal(ev, []LegendEvent{{Act: ActRemove, Study: "e2"}}) {
		t.Errorf("a click there reports %v", ev)
	}
	// With no row left there, nothing is under the pointer.
	c.SetStudies(nil)
	m.frame()
	if c.leg.hover.ok {
		t.Errorf("with the rows gone the pointer is on %+v", c.leg.hover)
	}
}

// The volume's row has Hide and Remove, which report LegendVolume, in a box as wide as two buttons. It
// has no Settings: the volume has no settings in TradeCraft yet (its dialog is a difference for the PR).
func TestVolumeRowHasButtons(t *testing.T) {
	c, m := legendMouse()
	var boxes []image.Rectangle
	for _, act := range []LegendAct{ActHide, ActRemove} {
		onto(t, m, actRow, LegendVolume)
		r := onto(t, m, act, LegendVolume)
		boxes = append(boxes, r)
		m.click(middle(r))
		if ev := c.LegendEvents(); !slices.Equal(ev, []LegendEvent{{Act: act, Study: LegendVolume}}) {
			t.Errorf("button %d of the volume's row reports %v", act, ev)
		}
	}
	if _, ok := hitOf(c, ActSettings, LegendVolume); ok {
		t.Error("the volume's row has a Settings button that does nothing")
	}
	if f := &c.last; boxes[1].Min.X != boxes[0].Max.X {
		t.Errorf("Remove is at %v after Hide at %v, want right after it (%d px a button)", boxes[1], boxes[0], f.px(legendButtonW))
	}
	onto(t, m, ActHide, LegendVolume)
	if tip := c.LegendTip(); tip != "Hide" {
		t.Errorf("the tooltip is %q", tip)
	}
	c.ShowVolume = false
	m.frame()
	if _, ok := hitOf(c, actRow, LegendVolume); ok || len(c.leg.hits) != 1 {
		t.Errorf("with the volume off the legend takes the pointer at %+v", c.leg.hits)
	}
}

// A hidden volume keeps its row, greyed, without its value and with Show away from the pointer too, as
// TradingView keeps a hidden volume's; the volume itself isn't drawn.
func TestHiddenVolumeKeepsItsRow(t *testing.T) {
	c, m := legendMouse()
	c.ShowVolume, c.VolumeHidden = false, true
	m.frame()
	rows := c.legendRows(&c.last, c.last.last)
	if len(rows) != 3 || len(rows[2].parts) != 1 || rows[2].parts[0].col != c.Theme.LegendOff {
		t.Fatalf("the hidden volume's row is %+v", rows[len(rows)-1])
	}
	if _, ok := hitOf(c, ActHide, LegendVolume); !ok {
		t.Error("the hidden volume's row has no Show away from the pointer")
	}
	onto(t, m, actRow, LegendVolume)
	r := onto(t, m, ActHide, LegendVolume)
	if tip := c.LegendTip(); tip != "Show" {
		t.Errorf("the tooltip is %q", tip)
	}
	m.click(middle(r))
	if ev := c.LegendEvents(); !slices.Equal(ev, []LegendEvent{{Act: ActHide, Study: LegendVolume}}) {
		t.Errorf("Show reports %v", ev)
	}
	// With the volume shown VolumeHidden says nothing.
	c.ShowVolume = true
	m.frame()
	if rows := c.legendRows(&c.last, c.last.last); len(rows[2].parts) != 2 {
		t.Errorf("the shown volume's row has %d parts", len(rows[2].parts))
	}
}

// The prices are beside the title while they fit in the legend's width, and on a line of 18.5 dp under
// it when they don't, as TradingView's are. The rows under them move down by that.
func TestPricesWrapUnderTheTitle(t *testing.T) {
	c := testChart()
	var r input.Router
	for _, tc := range []struct {
		width int     // dp
		row   float64 // where the volume's row starts, dp
	}{{800, 4 + 24}, {300, 4 + 24 + 18.5}} {
		for _, ratio := range []float32{1, 1.5, 2} {
			layoutAt(c, &r, int(float32(tc.width)*ratio), int(500*ratio), ratio)
			f := &c.last
			if row, ok := hitOf(c, actRow, LegendVolume); !ok || row.Min.Y != f.px(tc.row) {
				t.Errorf("%d dp wide at %g×: the volume's row is at %v (%v), want it %d down", tc.width, ratio, row, ok, f.px(tc.row))
			}
		}
	}
}

// The title is in a box under the pointer, and takes a click on its text only, also on a chart that has
// no bars to draw.
func TestTitleTakesAClick(t *testing.T) {
	c, m := legendMouse()
	rest := dump(&m.ops).sum
	title := onto(t, m, ActTitle, "")
	if dump(&m.ops).sum == rest || c.last.hover >= 0 {
		t.Error("the title looks the same under the pointer, or the crosshair is on")
	}
	m.hover(float32(title.Max.X+c.last.px(40)), float32(title.Min.Y+10))
	if c.leg.hover.ok || c.last.hover < 0 {
		t.Errorf("beside the title's text the pointer is on %+v, hovered bar %d", c.leg.hover, c.last.hover)
	}

	for _, d := range []*Data{
		{Symbol: "TEST:X", Tf: "1h", Provider: "test"}, // no bars
		{Symbol: "TEST:X", Tf: "1h", Provider: "test", Bars: []series.Candle{{Time: 1700000000, Open: nan, High: nan, Low: nan, Close: nan}}}, // no prices
	} {
		c.SetSeries(d)
		m.frame()
		if c.Status() == Ready {
			t.Fatalf("a chart of %d bars is ready", len(d.Bars))
		}
		title, ok := hitOf(c, ActTitle, "")
		if !ok || len(c.leg.hits) != 1 {
			t.Fatalf("status %v: the legend's targets are %+v", c.Status(), c.leg.hits)
		}
		m.click(middle(title))
		if ev := c.LegendEvents(); !slices.Equal(ev, []LegendEvent{{Act: ActTitle}}) {
			t.Errorf("status %v: a click on the title reports %v", c.Status(), ev)
		}
	}
}

// While a button is held, the pointer stays on it for the legend wherever it is dragged, and letting go
// elsewhere reports nothing.
func TestAHeldButtonKeepsThePointer(t *testing.T) {
	c, m := legendMouse(emaStudy(2000))
	onto(t, m, actRow, "e1")
	settings := onto(t, m, ActSettings, "e1")
	remove, _ := hitOf(c, ActRemove, "e1")
	m.press(middle(settings))
	for _, to := range [][2]float32{{float32(remove.Min.X + 5), float32(remove.Min.Y + 5)}, {700, 500}} {
		m.drag(to[0], to[1])
		if act, _, ok := c.LegendHover(); !ok || act != ActSettings || c.leg.press.act != ActSettings {
			t.Errorf("dragged to %v, the pointer is on act %d (%v)", to, act, ok)
		}
	}
	m.drag(float32(remove.Min.X+5), float32(remove.Min.Y+5))
	m.release(float32(remove.Min.X+5), float32(remove.Min.Y+5))
	if ev := c.LegendEvents(); len(ev) != 0 {
		t.Errorf("let go on another button, it reports %v", ev)
	}
	if act, _, ok := c.LegendHover(); !ok || act != ActRemove {
		t.Errorf("after letting go on Remove the pointer is on act %d (%v)", act, ok)
	}
}

// With LegendVolume the prices' line ends with the bar's volume, as tradingview.com's Status line › Volume
// shows it: "Vol" and the number after the change. The volume's own row stays as it is.
func TestLegendVolumeInThePricesLine(t *testing.T) {
	c := legendChart(Candles)
	c.LegendVolume = true
	checkTexts(t, "second bar", texts(c, 1),
		[]string{"BTCUSDT · 1W · Binance"},
		[]string{"O", "60,013.02", "H", "61,500.00", "L", "40,832.87", "C", "46,694.97", "−13,318.05 (−22.19%)", "Vol", "470.82 K"},
		[]string{"Vol · BTC", "470.82 K"})
	rows := c.legendRows(&c.last, 1)
	p := rows[1].parts
	if n := len(p); p[n-3].gapAfter != 6 || p[n-2].col != Dark.Legend || p[n-2].gapAfter != legendVolGap || p[n-2].perBar || p[n-1].col != Dark.Down || !p[n-1].perBar {
		t.Errorf("the volume's parts are %+v and %+v after a change with a gap of %v", p[n-2], p[n-1], p[n-3].gapAfter)
	}
	// It is there without the volume bars too, and not on a type that has no volume.
	c.ShowVolume = false
	if got := texts(c, 1); len(got) != 2 || got[1][len(got[1])-2] != "Vol" {
		t.Errorf("without the volume bars the legend says %q", got)
	}
	c, _ = typeChart(Renko, fixtureBars(t, 500))
	c.LegendVolume = true
	for _, row := range texts(c, 5) {
		for _, s := range row {
			if s == "Vol" {
				t.Errorf("a chart without volume says %q", row)
			}
		}
	}
}

// Switching LegendVolume draws the legend again.
func TestLegendVolumeRedrawsTheLegend(t *testing.T) {
	c := testChart()
	var r input.Router
	var ops op.Ops
	layoutFrame(c, &r, &ops)
	layoutFrame(c, &r, &ops)
	builds := c.leg.builds
	c.LegendVolume = true
	layoutFrame(c, &r, &ops)
	if c.leg.builds == builds {
		t.Error("the legend wasn't drawn again when its volume was switched on")
	}
}

// The sync button is after the title, never over it, whether the prices are beside the title or under it.
func TestLegendSyncButtonIsAfterTheTitle(t *testing.T) {
	for _, width := range []int{1000, 500, 436} {
		c := testChart()
		c.data.Symbol, c.data.Tf, c.data.Provider = "BINANCE:BTCUSDT", "1h", "Generated"
		c.SyncIcon = true
		var r input.Router
		layoutAt(c, &r, width, 600, 1)
		var title, sync image.Rectangle
		for _, h := range c.leg.hits {
			switch h.act {
			case ActTitle:
				title = h.r
			case ActSync:
				sync = h.r
			}
		}
		if sync.Empty() || title.Empty() {
			t.Fatalf("width %d: title %v, sync %v", width, title, sync)
		}
		t.Logf("width %d: title %v sync %v", width, title, sync)
		if sync.Min.X < title.Max.X {
			t.Errorf("width %d: the sync button %v starts before the title ends %v", width, sync, title)
		}
	}
}
