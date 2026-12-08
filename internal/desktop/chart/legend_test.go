package chart

import (
	"fmt"
	"image"
	"image/color"
	"slices"
	"strings"
	"testing"
	"unsafe"

	"gioui.org/f32"
	"gioui.org/font"
	"gioui.org/io/input"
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
	if p := rows[0].parts[0]; p.col != Dark.Legend || p.size != 13 || p.weight != font.SemiBold {
		t.Errorf("title %+v", p)
	}
	for k, p := range rows[1].parts {
		col, gap := Dark.Down, unit.Dp(6)
		if k%2 == 0 && k < 8 { // a letter
			col, gap = Dark.Legend, 2
		}
		if p.col != col || p.size != 12 || p.weight != font.Normal || k < 8 && p.gapAfter != gap {
			t.Errorf("prices, part %d: %+v", k, p)
		}
	}
	if p := rows[2].parts; p[0].col != Dark.Legend || p[1].col != volDown || p[0].size != 12 || p[1].size != 12 {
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
				"C", scale.FormatPrice(b.Close), scale.FormatChange(p.Close, b.Close),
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
	for i, want := range [][2]string{{"—", "1.50"}, {"50,000.50", "0.25"}} {
		checkTexts(t, "overlays", texts(c, i)[3:], []string{"EMA 21", want[0]}, []string{"SMA 9", want[1]})
	}
	if p := c.legendRows(&c.last, 0)[3].parts; p[0].col != Dark.Muted || p[1].col != Dark.Legend {
		t.Errorf("no value: %+v", p)
	}
	if p := c.legendRows(&c.last, 1)[3].parts; p[0].col != Dark.Muted || p[1].col != blue {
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

func TestLegendSmallWeight(t *testing.T) {
	c := legendChart(Candles)
	c.Theme.SmallWeight = font.Medium
	c.SetLines([]Overlay{{Label: "EMA", Values: []float64{1, 2}}})
	for k, r := range c.legendRows(&c.last, 1) {
		for _, p := range r.parts {
			if want := (map[bool]font.Weight{true: font.Medium, false: font.SemiBold})[p.size < 13]; p.weight != want || p.size < 13 != (k > 0) {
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

// A row is at most 90 dp narrower than the chart (.legend in web/css/app.css) and starts 8 dp from the
// left, so on a chart 300 dp wide it is cut off at 218. It isn't drawn over an axis either.
func TestLegendArea(t *testing.T) {
	c := testChart()
	var r input.Router
	var ops op.Ops
	gtx := testContext()
	for _, tc := range []struct {
		size image.Point // dp
		want int         // dp
	}{{image.Pt(300, 200), 218}, {image.Pt(800, 500), 718}} {
		for _, ratio := range []float32{1, 1.5, 2} {
			gtx.Metric = unit.Metric{PxPerDp: ratio, PxPerSp: ratio}
			gtx.Constraints.Max = image.Pt(int(float32(tc.size.X)*ratio), int(float32(tc.size.Y)*ratio))
			layoutIn(c, &r, &ops, gtx)
			if got, want := c.last.legendArea(), image.Rect(0, 0, int(float32(tc.want)*ratio), c.last.plot.Max.Y); got != want {
				t.Errorf("%v at %g×: %v, want %v", tc.size, ratio, got, want)
			}
		}
	}
	f := c.last
	f.plot.Max.X = 1000 // a wide axis
	if got := f.legendArea(); got != f.plot {
		t.Errorf("next to a wide axis: %v", got)
	}
	f.size.X, f.plot.Max.X = 100, 40
	if got := f.legendArea(); !got.Empty() {
		t.Errorf("in 50 dp: %v", got)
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
