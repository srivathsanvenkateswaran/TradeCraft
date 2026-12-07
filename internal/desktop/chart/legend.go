package chart

import (
	"image"
	"image/color"
	"strings"

	"gioui.org/font"
	"gioui.org/layout"
	"gioui.org/op/clip"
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

// drawLegend draws rows at the legend's place.
func (c *Chart) drawLegend(gtx layout.Context, f *frame, rows []legendRow) {
	defer clip.Rect(f.legendArea()).Push(gtx.Ops).Pop()
	for i, row := range rows {
		x, y, h := f.px(legendX), f.px(legendY+legendRowH*float64(i)), f.px(legendRowH)
		for _, p := range row.parts {
			call, size := c.text(gtx, p.text, p.size, p.col, p.weight)
			drawAt(gtx.Ops, call, image.Pt(x, y+(h-size.Y)/2))
			x += size.X + gtx.Dp(p.gapAfter)
		}
	}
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
// the change, the volume and a row for each overlay. The change is from the previous bar that has a price.
// The types that only draw the close show no other price. The prices and the change have the colour that
// the bar is drawn in, so a rise can be red, and the volume has that of its column. What isn't a number is
// a dash.
func (c *Chart) legendRows(f *frame, i int) []legendRow {
	d, th, bar := c.data, &c.Theme, &c.disp.bars[i]
	parts := make([]legendPart, 0, 12+2*len(d.Lines)) // of all rows, which are made for every frame
	rows := make([]legendRow, 0, 3+len(d.Lines))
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
			col = th.Text
		}
		return small(format(v), col, gap)
	}

	add(c.legendTitlePart())

	col := th.Text
	if finite(bar.Close) {
		col = c.barColor(f, i)
	}
	var row [9]legendPart
	prices := row[:0]
	switch c.disp.typ {
	case Line, LineMarkers, StepLine, Area, Baseline, Columns:
	default:
		prices = append(prices,
			small("O", th.Text, 2), value(bar.Open, scale.FormatPrice, col, 6),
			small("H", th.Text, 2), value(bar.High, scale.FormatPrice, col, 6),
			small("L", th.Text, 2), value(bar.Low, scale.FormatPrice, col, 6),
			small("C", th.Text, 2))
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
		add(small(name, th.Text, 8), value(bar.Volume, scale.FormatVolume, c.volumeColor(i), 0))
	}
	for _, l := range d.Lines {
		if c.shows(l) {
			add(small(l.Label, th.Muted, 8), value(l.Values[i], scale.FormatPrice, l.Color, 0))
		}
	}
	return rows
}

// legendTitlePart is the legend's first row.
func (c *Chart) legendTitlePart() legendPart {
	return legendPart{legendTitle(c.data), c.Theme.Text, 13, font.SemiBold, 0}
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
