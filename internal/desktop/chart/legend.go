package chart

import (
	"image"
	"image/color"
	"math"
	"slices"
	"strings"
	"time"

	"gioui.org/font"
	"gioui.org/io/system"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
	"gioui.org/unit"

	"tradecraft/internal/desktop/chart/scale"
)

// Where the legend is and how large its rows and text are, in dp and sp, as measured on tradingview.com
// (measurements file, sections 7 and 7.1).
const (
	legendX         = 4.0   // the legend's box from its pane's left edge and from its top
	legendRight     = 8.0   // what a row leaves free at the plot's right edge
	legendPaneRight = 112.0 // and that much more in an indicator pane
	legendRowH      = 24.0
	legendValuesH   = 18.5 // the line of the prices when they don't fit beside the title
	legendPad       = 5.0  // from a row's left edge to its text: a 1 dp border, then 1 and 3 dp of padding
	legendTitlePad  = 4.0  // after the title's or the name's text, inside its box
	legendValueGap  = 4.0  // before a row's first value and after its last
	legendValueStep = 6.0  // between two values
	legendLetterGap = 1.0  // between "O" and its price
	legendRadius    = 4.0  // of the box of the row under the pointer
	legendTitleText = 16   // sp
	legendText      = 13   // sp
)

// LegendVolume is the Study of the LegendEvents of the volume's row, which has the buttons of an
// indicator's row. The app maps them to ShowVolume, and to the volume's settings.
const LegendVolume = "$volume"

// legendRow is a line of the legend.
type legendRow struct{ parts []legendPart }

// legendPart is a piece of a row with a look of its own.
type legendPart struct {
	text     string
	col      color.NRGBA
	size     unit.Sp
	weight   font.Weight
	gapAfter unit.Dp
	// perBar is for a value that is another one for each bar. It is drawn by valueText.
	perBar bool
}

// piece is a part as it is drawn: its recording and its size.
type piece struct {
	call op.CallOp
	size image.Point
}

// partPiece shapes a part.
func (c *Chart) partPiece(gtx layout.Context, p *legendPart) piece {
	if p.perBar {
		call, size := c.valueText(gtx, p.text, p.size, p.col, p.weight)
		return piece{call, size}
	}
	call, size := c.text(gtx, p.text, p.size, p.col, p.weight)
	return piece{call, size}
}

// legendStatic draws the legend of a chart that has nothing to draw: rows, which are the title and
// maybe the line of values, as emptyLegendRows has them. The title still takes a click.
func (c *Chart) legendStatic(gtx layout.Context, f *frame, rows []legendRow) {
	l := &c.leg
	l.hits, l.ok = l.hits[:0], false
	c.legendMain(gtx, f, rows)
}

// emptyLegendRows is the legend of a chart with data but no bars to draw, as TradingView's is (measurements
// file, section 14.1): the title, then its values with "∅" for each value and for the change.
func (c *Chart) emptyLegendRows() []legendRow {
	th := &c.Theme
	small := func(s string, gap unit.Dp) legendPart {
		return legendPart{text: s, col: th.Legend, size: legendText, weight: font.Normal, gapAfter: gap}
	}
	var values []legendPart
	switch c.disp.typ {
	case Line, LineMarkers, StepLine, Area, Baseline, Columns:
	default:
		values = append(values, small("O", legendLetterGap), small(noValue, legendValueStep), small("H", legendLetterGap), small(noValue, legendValueStep),
			small("L", legendLetterGap), small(noValue, legendValueStep), small("C", legendLetterGap))
	}
	values = append(values, small(noValue, legendValueStep), small(noValue+" ("+noValue+"%)", 0))
	return []legendRow{{[]legendPart{c.legendTitlePart()}}, {values}}
}

// noValue is what TradingView's legend has for a value it doesn't have.
const noValue = "∅"

// legendMain draws the legend's first rows in the price pane: the title in rows[0], and the values in
// rows[1], if there are any, beside it when they fit in the legend's area and on a line of their own under
// it when they don't. While Loading the dots follow the values, or the title without any. It notes the
// title's text as the target of ActTitle and returns where the rows end.
//
// Behind the text is a veil of the pane's colour, as behind an indicator's row, and under the pointer the
// title is in a box with a border, with a fill behind its text.
func (c *Chart) legendMain(gtx layout.Context, f *frame, rows []legendRow) int {
	th, l, ops := &c.Theme, &c.leg, gtx.Ops
	area := f.legendArea()
	defer clip.Rect(area).Push(ops).Pop()
	x0, y, h := f.px(legendX), f.px(legendX), f.px(legendRowH)
	put := func(p piece, x, y, h int) int {
		drawAt(ops, p.call, image.Pt(x, y+(h-p.size.Y)/2))
		return x + p.size.X
	}

	title := c.partPiece(gtx, &rows[0].parts[0])
	textX := x0 + f.px(legendPad)
	titleEnd := textX + title.size.X + f.px(legendTitlePad)
	var buf [12]piece
	values := buf[:0]
	width := 0
	if len(rows) > 1 {
		for k := range rows[1].parts {
			p := &rows[1].parts[k]
			values = append(values, c.partPiece(gtx, p))
			width += values[k].size.X + gtx.Dp(p.gapAfter)
		}
	}
	// Where the values are: beside the title, or under it.
	vx, vy, vh, bottom := titleEnd+f.px(legendValueGap), y, h, y+h
	if len(values) > 0 && vx+width > area.Max.X {
		vx, vy, vh = x0+f.px(legendValueGap), y+h, f.px(legendRowH+legendValuesH)-h
		bottom = vy + vh
	}

	box := image.Rect(x0, y, titleEnd, y+h)
	t := legendTarget{act: ActTitle, ok: true}
	if l.hover == t {
		line, rad := f.lineWidth(), f.px(legendRadius)
		paint.FillShape(ops, th.LegendBorder, clip.UniformRRect(box, rad).Op(ops))
		paint.FillShape(ops, th.Bg, clip.UniformRRect(box.Inset(line), rad-line).Op(ops))
		fill := th.LegendButtonHover
		if l.press == t {
			fill = th.LegendButtonDown
		}
		in := image.Rect(x0+f.px(2), y+f.px(2), titleEnd-f.px(2), y+h-f.px(2))
		paint.FillShape(ops, fill, clip.UniformRRect(in, f.px(3)).Op(ops))
	} else {
		paint.FillShape(ops, th.LegendVeil, clip.Rect(box).Op())
	}
	put(title, textX, y, h)
	l.hit(t, image.Rect(textX, y, textX+title.size.X, y+h).Intersect(area))

	x := titleEnd
	if len(values) > 0 {
		veil := image.Rect(vx-f.px(legendValueGap), vy, vx+width+f.px(legendValueGap), vy+vh)
		paint.FillShape(ops, th.LegendVeil, clip.Rect(veil).Op())
		x = vx
		for k, v := range values {
			x = put(v, x, vy, vh) + gtx.Dp(rows[1].parts[k].gapAfter)
		}
	}
	if c.Loading {
		c.loadingDots(gtx, f, x, vy+vh/2)
	}
	return bottom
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
	if c.dots = true; c.loadingSince.IsZero() {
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
	c.askFrame(gtx, gtx.Now.Add(LoadingFrame))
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

// legendArea is the part of the price pane the legend can cover, in device pixels: the plot up to 8 dp
// from its right edge, where TradingView's legend ends.
func (f *frame) legendArea() image.Rectangle {
	return image.Rect(0, 0, f.plot.Max.X-f.px(legendRight), f.size.Y).Intersect(f.plot)
}

// legendBar is the bar the legend is for: the hovered one, the synced crosshair's (the last bar when that is
// after it), or the last one that has a price.
func legendBar(f *frame) int {
	switch {
	case f.hover >= 0:
		return f.hover
	case f.syncOn:
		return min(f.synced, f.last)
	case f.lineIdx >= 0:
		return f.lineIdx
	}
	return f.last
}

// legendVolGap is between "Vol" and the volume in the line of prices (LegendVolume), in dp.
const legendVolGap unit.Dp = 4

// legendRows is what the legend says of display bar i of f besides the indicators: the title, the prices
// with the change, and the volume's name and value, which are drawn as an indicator's row is (legendRow). The
// change is from the previous bar that has a price. The types that only draw the close show no other
// price. The prices and the change have the colour that the bar is drawn in, so a rise can be red, and the
// volume has that of its column. What isn't a number is a dash. A hidden volume (VolumeHidden) has its
// name in the hidden indicators' colour and no value.
func (c *Chart) legendRows(f *frame, i int) []legendRow {
	d, th, bar := c.data, &c.Theme, &c.disp.bars[i]
	parts := make([]legendPart, 0, 12) // of all rows
	rows := make([]legendRow, 0, 3)
	add := func(ps ...legendPart) {
		n := len(parts)
		parts = append(parts, ps...)
		rows = append(rows, legendRow{parts[n:]})
	}
	small := func(s string, col color.NRGBA, gap unit.Dp) legendPart {
		return legendPart{text: s, col: col, size: legendText, weight: font.Normal, gapAfter: gap}
	}
	value := func(v float64, format func(float64) string, col color.NRGBA, gap unit.Dp) legendPart {
		if !finite(v) {
			col = th.Legend
		}
		p := small(format(v), col, gap)
		p.perBar = true
		return p
	}

	add(c.legendTitlePart())

	// The legend has prices in every mode of the scale.
	conv := scale.Conv{Fixed: true, Decimals: c.priceDecimals()}
	price := conv.PriceLabel
	col := th.Legend
	if finite(bar.Close) {
		col = c.barColor(f, i)
	}
	var row [11]legendPart
	prices := row[:0]
	switch c.disp.typ {
	case Line, LineMarkers, StepLine, Area, Baseline, Columns:
	default:
		prices = append(prices,
			small("O", th.Legend, legendLetterGap), value(bar.Open, price, col, legendValueStep),
			small("H", th.Legend, legendLetterGap), value(bar.High, price, col, legendValueStep),
			small("L", th.Legend, legendLetterGap), value(bar.Low, price, col, legendValueStep),
			small("C", th.Legend, legendLetterGap))
	}
	prices = append(prices, value(bar.Close, price, col, legendValueStep))
	if p := c.disp.lastPriced(i - 1); p >= 0 && finite(bar.Close) {
		if change := conv.FormatChange(c.disp.bars[p].Close, bar.Close); change != "" {
			part := small(change, col, 0)
			part.perBar = true
			prices = append(prices, part)
		}
	}
	if c.LegendVolume && !c.disp.typ.PriceOnly() {
		prices[len(prices)-1].gapAfter = legendValueStep
		// A word and not a letter: a space's width before the number, 4 dp (P; TradingView writes "Vol 6.97 K",
		// and the gap wasn't measured).
		prices = append(prices, small("Vol", th.Legend, legendVolGap), value(bar.Volume, scale.FormatVolume, col, 0))
	}
	add(prices...)

	if (c.ShowVolume || c.VolumeHidden) && !c.disp.typ.PriceOnly() {
		name := "Vol"
		if u := scale.VolumeUnit(d.Symbol); u != "" && !strings.HasPrefix(d.Symbol, spreadPrefix) {
			name += " · " + u
		}
		if !c.ShowVolume {
			add(small(name, th.LegendOff, 0))
			return rows
		}
		// The value has the volume bar's colour without its alpha.
		add(small(name, th.Legend, 0), value(bar.Volume, scale.FormatVolume, c.volumeColor(i), 0))
	}
	return rows
}

// legendTitlePart is the legend's title.
func (c *Chart) legendTitlePart() legendPart {
	return legendPart{text: legendTitle(c.data), col: c.Theme.Legend, size: legendTitleText, weight: font.Normal}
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

// legendKey is everything the legend's recording was drawn from, except the notes, which are compared
// with the ones it has. What a row shows of a study changes only with SetStudies, which bumps dataVer.
type legendKey struct {
	data      uint64
	size      image.Point
	plot      image.Rectangle
	panes     int
	ratio     float32
	ratioSp   float32
	locale    system.Locale
	theme     Theme
	typ       Type
	volume    bool
	volumeOff bool
	inPrices  bool // LegendVolume
	loading   bool
	collapsed bool
	bar       int
	barCol    color.NRGBA // a baseline chart's goes by where the view puts the base
	// compares is their version, and the bars in view, which their 0% goes by; zero without compares.
	compares uint64
	lo, hi   int
	hover     legendTarget
	press     legendTarget
}

// legend draws the legend: at the top left of the price pane the title, the prices of the hovered bar or
// the last one, a row for the volume and for each indicator on the price pane, the button that hides those
// rows, and the notes; and at the top left of each indicator pane a row for each of its indicators. A row
// that is too long is cut off.
//
// It is drawn from a recording that is made again only when what it shows changes: the bar, the data, the
// row or button under the pointer. Shaping its text is most of what a frame costs otherwise.
func (c *Chart) legend(gtx layout.Context, f *frame) {
	l := &c.leg
	bar := legendBar(f)
	key := legendKey{
		data: c.dataVer, size: f.size, plot: f.plot, panes: len(f.panes),
		ratio: gtx.Metric.PxPerDp, ratioSp: gtx.Metric.PxPerSp, locale: gtx.Locale,
		theme: c.Theme, typ: c.disp.typ, volume: c.ShowVolume, volumeOff: c.VolumeHidden, inPrices: c.LegendVolume, loading: c.Loading, collapsed: c.LegendCollapsed,
		bar: bar, barCol: c.barColor(f, bar), hover: l.hover, press: l.press,
	}
	if len(c.compares) > 0 {
		key.compares, key.lo, key.hi = c.cmpVer, f.lo, f.hi
	}
	// The rows can move under a pointer that doesn't: when one is removed, or grows. Then what the pointer
	// is on is another row or button, which is drawn as that in the same frame. A row under the pointer
	// has its buttons, one of which the pointer can be on, so this can take three rounds.
	for round := 0; !l.ok || key != l.key || !slices.Equal(l.notes, c.Notes); round++ {
		l.ops.Reset()
		rec := gtx
		rec.Ops = &l.ops
		m := op.Record(&l.ops)
		l.hits = l.hits[:0]
		c.drawFullLegend(rec, f, bar)
		l.call = m.Stop()
		// Loading dots move with the clock, so a legend that has some is drawn for every frame.
		l.key, l.notes, l.ok = key, append(l.notes[:0], c.Notes...), !c.dots
		l.builds++
		if round == 2 || !l.retarget() {
			break
		}
		key.hover = l.hover
	}
	l.call.Add(gtx.Ops)
}

// drawFullLegend draws what legend says, for display bar bar, and notes in c.leg.hits where its rows and
// buttons are.
func (c *Chart) drawFullLegend(gtx layout.Context, f *frame, bar int) {
	rows := c.legendRows(f, bar)
	// The rows the button hides: the volume's and the indicators' on the price pane.
	var volume []legendPart
	folded := 0
	if len(rows) > 2 {
		volume, folded = rows[2].parts, 1
	}
	for k := range c.studies {
		if s := &c.studies[k]; s.Pane == 0 && c.hasRow(s) {
			folded++
		}
	}
	collapsed := c.LegendCollapsed && folded > 0
	area := f.legendArea()
	y := c.legendMain(gtx, f, rows[:2])

	cl := clip.Rect(area).Push(gtx.Ops)
	y = c.compareRows(gtx, f, 0, bar, area, y) // under the series' row, before the indicators' (31.6)
	// Rows that wouldn't fit in the price pane with the button under them fold behind it, as in a small chart
	// of a grid (P until measurements [P]): the first line stays, and LegendCollapsed is the user's still.
	if fit := y + f.px(legendRowH*float64(folded)+2*toggleGap+toggleH); folded > 0 && fit > f.plot.Max.Y {
		collapsed = true
	}
	if !collapsed {
		if volume != nil {
			c.legendRow(gtx, f, &rowSpec{id: LegendVolume, parts: volume, hidden: !c.ShowVolume, noSettings: true}, area, y)
			y += f.px(legendRowH)
		}
		y = c.studyRows(gtx, f, 0, bar, area, y)
	}
	if folded > 0 {
		y = c.legendToggle(gtx, f, area, y, collapsed, folded)
	}
	c.legendNotes(gtx, f, area, y)
	cl.Pop()

	for k := range f.panes {
		p := &f.panes[k]
		area := p.rect.Intersect(image.Rect(0, 0, f.plot.Max.X-f.px(legendRight+legendPaneRight), f.size.Y))
		cl := clip.Rect(area).Push(gtx.Ops)
		y := c.compareRows(gtx, f, p.pane, bar, area, p.rect.Min.Y+f.px(legendX))
		c.studyRows(gtx, f, p.pane, bar, area, y)
		cl.Pop()
	}
}
