package chart

import (
	"image"
	"image/color"
	"math"
	"strings"
	"time"

	"gioui.org/font"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
	"gioui.org/unit"

	"tradecraft/internal/desktop/chart/scale"
)

// Where the legend is, in dp, from .legend in web/css/app.css.
const (
	legendX     = 8.0
	legendY     = 6.0
	legendRowH  = 20.0
	legendRight = 82.0 // what a row leaves free at the chart's right edge: its max-width is 90 less than the chart's
)

// legendRow is a line of the legend.
type legendRow struct{ parts []legendPart }

// legendPart is a piece of a row with a look of its own.
type legendPart struct {
	text     string
	col      color.NRGBA
	size     unit.Sp
	weight   font.Weight
	gapAfter unit.Dp
}

// legend draws the block at the top left: the symbol, the prices of the hovered bar or the last one,
// its volume, and the overlays. A row that is too long is cut off, as in the browser.
func (c *Chart) legend(gtx layout.Context, f *frame) {
	c.drawLegend(gtx, f, c.legendRows(f, legendBar(f)))
}

// legendTitleOnly draws the legend's title row alone, which is what TradingView's legend has when no bar
// in view has a price. f needs its size, ratio and plot, which compute sets before it finds no prices.
func (c *Chart) legendTitleOnly(gtx layout.Context, f *frame) {
	c.drawLegend(gtx, f, []legendRow{{[]legendPart{c.legendTitlePart()}}})
}

// emptyLegendRows is the legend of a chart with data but no bars to draw, as TradingView's is (measurements
// file, section 14.1): the title, then its values row with "∅" for each value and for the change.
func (c *Chart) emptyLegendRows() []legendRow {
	th := &c.Theme
	small := func(s string, gap unit.Dp) legendPart { return legendPart{s, th.Legend, 12, th.SmallWeight, gap} }
	var values []legendPart
	switch c.disp.typ {
	case Line, LineMarkers, StepLine, Area, Baseline, Columns:
	default:
		values = append(values, small("O", 2), small(noValue, 6), small("H", 2), small(noValue, 6),
			small("L", 2), small(noValue, 6), small("C", 2))
	}
	values = append(values, small(noValue, 6), small(noValue+" ("+noValue+"%)", 0))
	return []legendRow{{[]legendPart{c.legendTitlePart()}}, {values}}
}

// noValue is what TradingView's legend has for a value it doesn't have.
const noValue = "∅"

// drawLegend draws rows at the legend's place, and while Loading the dots after the prices, or after the
// title when there are none.
func (c *Chart) drawLegend(gtx layout.Context, f *frame, rows []legendRow) {
	defer clip.Rect(f.legendArea()).Push(gtx.Ops).Pop()
	dotsRow := min(1, len(rows)-1)
	for i, row := range rows {
		x, y, h := f.px(legendX), f.px(legendY+legendRowH*float64(i)), f.px(legendRowH)
		for _, p := range row.parts {
			call, size := c.text(gtx, p.text, p.size, p.col, p.weight)
			drawAt(gtx.Ops, call, image.Pt(x, y+(h-size.Y)/2))
			x += size.X + gtx.Dp(p.gapAfter)
		}
		if i == dotsRow && c.Loading {
			c.loadingDots(gtx, f, x, y+h/2)
		}
	}
}

// The loading dots, from TradingView's legend (measurements file, section 14.3): three 4 dp circles 3 dp
// apart, 4 dp after the text, each pulsing in opacity once a second from its own delay.
const (
	loadingGap   = 4.0
	loadingDot   = 4.0
	loadingPitch = 7.0
)

// LoadingFrame is how often the loading dots are drawn anew: 25 times a second is smooth for a pulse that
// slow, and half the frames of the display's rate. The chart asks for its next frame itself while it is
// laid out with events; an app that lays it out disabled, under a modal popup, asks for it.
const LoadingFrame = 40 * time.Millisecond

// loadingDelays is when each dot starts to pulse after the dots appear.
var loadingDelays = [3]time.Duration{100 * time.Millisecond, 300 * time.Millisecond, 450 * time.Millisecond}

// loadingDots draws the dots from x on, centred on y, as they are at the frame's time, and asks for the
// frame that moves them on.
func (c *Chart) loadingDots(gtx layout.Context, f *frame, x, y int) {
	if c.loadingSince.IsZero() {
		c.loadingSince = gtx.Now
	}
	since := gtx.Now.Sub(c.loadingSince)
	d := f.px(loadingDot)
	x += f.px(loadingGap)
	for i, delay := range loadingDelays {
		col := c.Theme.LoadingDots
		col.A = uint8(math.Round(255 * loadingAlpha(since, delay)))
		x0 := x + f.px(loadingPitch*float64(i))
		r := image.Rect(x0, y-d/2, x0+d, y-d/2+d)
		paint.FillShape(gtx.Ops, c.Theme.onBg(col), clip.Ellipse(r).Op(gtx.Ops))
	}
	gtx.Execute(op.InvalidateCmd{At: gtx.Now.Add(LoadingFrame)})
}

// loadingAlpha is a dot's opacity since after the dots appeared, for a dot that starts after delay: the
// keyframes 0 % 1, 30 % 0.2, 60 % 0.4, 100 % 1 of a second, each step eased with CSS's ease. Before its
// delay a dot is opaque, as CSS draws an element whose animation hasn't started.
func loadingAlpha(since, delay time.Duration) float64 {
	if since < delay {
		return 1
	}
	p := float64((since-delay)%time.Second) / float64(time.Second)
	keys := [...]struct{ at, v float64 }{{0, 1}, {0.3, 0.2}, {0.6, 0.4}, {1, 1}}
	for i := 1; i < len(keys); i++ {
		if a, b := keys[i-1], keys[i]; p <= b.at {
			return a.v + (b.v-a.v)*cssEase((p-a.at)/(b.at-a.at))
		}
	}
	return 1
}

// cssEase is CSS's ease, cubic-bezier(0.25, 0.1, 0.25, 1), at progress x from 0 to 1.
func cssEase(x float64) float64 {
	bez := func(t, p1, p2 float64) float64 { u := 1 - t; return 3*u*u*t*p1 + 3*u*t*t*p2 + t*t*t }
	// The curve's x grows with t, so halving finds the t of x.
	lo, hi := 0.0, 1.0
	for range 30 {
		if m := (lo + hi) / 2; bez(m, 0.25, 0.25) < x {
			lo = m
		} else {
			hi = m
		}
	}
	return bez((lo+hi)/2, 0.1, 1)
}

// legendArea is the part of the chart the legend can cover, in device pixels. It is never over an axis,
// which the browser's is when the price axis is wide.
func (f *frame) legendArea() image.Rectangle {
	return image.Rect(0, 0, f.size.X-f.px(legendRight), f.size.Y).Intersect(f.plot)
}

// legendBar is the bar the legend is for: the hovered one, or the last one that has a price.
func legendBar(f *frame) int {
	switch {
	case f.hover >= 0:
		return f.hover
	case f.lineIdx >= 0:
		return f.lineIdx
	}
	return f.last
}

// legendRows is the legend for display bar i of f, laid out as TradingView's: the title, the prices with
// the change, the volume and a row for each series of a study on the price pane. The change is from the
// previous bar that has a price. The types that only draw the close show no other price. The prices and
// the change have the colour that the bar is drawn in, so a rise can be red, and the volume has that of its
// column. What isn't a number is a dash.
func (c *Chart) legendRows(f *frame, i int) []legendRow {
	d, th, bar := c.data, &c.Theme, &c.disp.bars[i]
	outputs := 0
	for k := range c.studies {
		outputs += len(c.studies[k].Series)
	}
	parts := make([]legendPart, 0, 12+2*outputs) // of all rows, which are made for every frame
	rows := make([]legendRow, 0, 3+outputs)
	add := func(ps ...legendPart) {
		n := len(parts)
		parts = append(parts, ps...)
		rows = append(rows, legendRow{parts[n:]})
	}
	small := func(s string, col color.NRGBA, gap unit.Dp) legendPart {
		return legendPart{s, col, 12, th.SmallWeight, gap}
	}
	value := func(v float64, format func(float64) string, col color.NRGBA, gap unit.Dp) legendPart {
		if !finite(v) {
			col = th.Legend
		}
		return small(format(v), col, gap)
	}

	add(c.legendTitlePart())

	col := th.Legend
	if finite(bar.Close) {
		col = c.barColor(f, i)
	}
	var row [9]legendPart
	prices := row[:0]
	switch c.disp.typ {
	case Line, LineMarkers, StepLine, Area, Baseline, Columns:
	default:
		prices = append(prices,
			small("O", th.Legend, 2), value(bar.Open, scale.FormatPrice, col, 6),
			small("H", th.Legend, 2), value(bar.High, scale.FormatPrice, col, 6),
			small("L", th.Legend, 2), value(bar.Low, scale.FormatPrice, col, 6),
			small("C", th.Legend, 2))
	}
	prices = append(prices, value(bar.Close, scale.FormatPrice, col, 6))
	if p := c.disp.lastPriced(i - 1); p >= 0 && finite(bar.Close) {
		if change := scale.FormatChange(c.disp.bars[p].Close, bar.Close); change != "" {
			prices = append(prices, small(change, col, 0))
		}
	}
	add(prices...)

	if c.ShowVolume && !c.disp.typ.PriceOnly() {
		name := "Vol"
		if u := scale.VolumeUnit(d.Symbol); u != "" && !strings.HasPrefix(d.Symbol, spreadPrefix) {
			name += " · " + u
		}
		// The value has the volume bar's colour without its alpha.
		vol := withAlpha(th.VolumeDown, 255)
		if volumeUp(&c.disp, i) {
			vol = withAlpha(th.VolumeUp, 255)
		}
		add(small(name, th.Legend, 8), value(bar.Volume, scale.FormatVolume, vol, 0))
	}
	for k := range c.studies {
		if s := &c.studies[k]; c.drawsOn(s, 0) {
			for _, sr := range s.Series {
				v := nan
				if i < len(sr.Values) {
					v = sr.Values[i]
				}
				add(small(sr.Label, th.Muted, 8), value(v, scale.FormatPrice, sr.Color, 0))
			}
		}
	}
	return rows
}

// legendTitlePart is the legend's first row.
func (c *Chart) legendTitlePart() legendPart {
	return legendPart{legendTitle(c.data), c.Theme.Legend, 13, font.SemiBold, 0}
}

// spreadPrefix starts the symbol of a spread, "SPREAD:BINANCE:BTCUSDT / BINANCE:ETHUSDT".
const spreadPrefix = "SPREAD:"

// legendTitle is the symbol without its exchange, the timeframe, and where the bars are from, as
// updateLegend in web/js/chart.js has them.
func legendTitle(d *Data) string {
	ticker := func(s string) string { return s[strings.LastIndexByte(s, ':')+1:] }
	name := ticker(d.Symbol)
	if s, ok := strings.CutPrefix(d.Symbol, spreadPrefix); ok {
		name = ""
		for _, part := range strings.Fields(s) {
			name += ticker(part)
		}
	}
	from := d.Provider
	if from == "" {
		from, _, _ = strings.Cut(d.Symbol, ":")
	}
	return name + " · " + d.Tf + " · " + from
}
