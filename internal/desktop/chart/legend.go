package chart

import (
	"image"
	"image/color"
	"math"
	"slices"
	"sort"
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
	"tradecraft/internal/desktop/icons"
	"tradecraft/internal/desktop/kept"
)

// Where the legend is and how large its rows and text are, in dp and sp, as measured on tradingview.com
// (measurements file, sections 7 and 7.1).
const (
	legendX         = 4.0   // the legend's box from its pane's left edge and from its top
	legendRight     = 8.0   // what a row leaves free at the plot's right edge
	legendPaneRight = 112.0 // and that much more in an indicator pane, but not in a narrow plot:
	legendNarrow    = 400.0 // under this width TradingView's rows go on to the plot's edge (P: seen at 227)
	rowSlack        = 4.0   // under a row's text, which needn't be in the pane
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
	// role says what the line of prices leaves out first where it doesn't fit (fitPrices).
	role priceRole
}

// priceRole is what a part of the line of prices is.
type priceRole uint8

const (
	priceClose  priceRole = iota // the close and its letter, and every part of another row
	priceOther                   // the open, the high, the low and the volume, with their letters
	priceChange                  // the change from the bar before
)

// roled is parts with the role.
func roled(role priceRole, parts ...legendPart) []legendPart {
	for i := range parts {
		parts[i].role = role
	}
	return parts
}

// piece is a part as it is drawn: its recording and its size.
type piece struct {
	call op.CallOp
	size image.Point
	text string
}

// partPiece shapes a part.
func (c *Chart) partPiece(gtx layout.Context, p *legendPart) piece {
	if p.perBar {
		call, size := c.valueText(gtx, p.text, p.size, p.col, p.weight)
		return piece{call, size, p.text}
	}
	call, size := c.text(gtx, p.text, p.size, p.col, p.weight)
	return piece{call, size, p.text}
}

// legendStatic draws the legend of a chart that has nothing to draw: rows, which are the title and
// maybe the line of values, as emptyLegendRows has them. The title still takes a click.
func (c *Chart) legendStatic(gtx layout.Context, f *frame, rows []legendRow) {
	l := &c.leg
	l.hits, l.fills, l.texts, l.ok = l.hits[:0], l.fills[:0], l.texts[:0], false
	c.legendMain(gtx, f, rows, f.size.X, f.size.X)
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
		values = append(values, roled(priceOther, small("O", legendLetterGap), small(noValue, legendValueStep), small("H", legendLetterGap), small(noValue, legendValueStep),
			small("L", legendLetterGap), small(noValue, legendValueStep))...)
		values = append(values, small("C", legendLetterGap))
	}
	values = append(values, small(noValue, legendValueStep))
	if !c.LegendNoChange {
		values = append(values, roled(priceChange, small(noValue+" ("+noValue+"%)", 0))...)
	}
	return []legendRow{{[]legendPart{c.legendTitlePart()}}, {values}}
}

// noValue is what TradingView's legend has for a value it doesn't have.
const noValue = "∅"

// legendMain draws the legend's first rows in the price pane: the title in rows[0], and the values in
// rows[1], if there are any, beside it when they fit in the legend's area and on a line of their own under
// it when they don't. The owners' marks (SetLegendExtras) are between the title and what follows it, and their
// buttons after the values. While Loading the dots follow the values, or the title without any. It notes the
// title's text as the target of ActTitle.
//
// In a chart too narrow for them the title is cut off with "…", and the line of prices leaves out parts and never
// a piece of a number (fitPrices), as TradingView's does (measurements 7.3). The line ends before x1 and the title
// before titleX1. It returns where the last line starts and ends.
//
// Behind the text is a veil of the pane's colour, as behind an indicator's row, and under the pointer the
// title is in a box with a border, with a fill behind its text.
func (c *Chart) legendMain(gtx layout.Context, f *frame, rows []legendRow, x1, titleX1 int) (top, bottom int) {
	th, l, ops := &c.Theme, &c.leg, gtx.Ops
	area := f.legendArea()
	defer clip.Rect(area).Push(ops).Pop()
	x0, y, h := f.px(legendX), f.px(legendX), f.px(legendRowH)
	put := func(p piece, x, y, h int) int {
		l.drew(p, image.Pt(x, y+(h-p.size.Y)/2))
		drawAt(ops, p.call, image.Pt(x, y+(h-p.size.Y)/2))
		return x + p.size.X
	}

	textX := x0 + f.px(legendPad)
	hasMarks := c.extras.hasMarks()
	// The owners' marks take their room from the title, which is cut short for them. The buttons have a line of
	// their own under the values (legend_extras.go).
	mw := 0
	if hasMarks {
		mw = c.legendMarksWidth(gtx, f)
	}
	titlePart := c.elided(gtx, rows[0].parts[0], min(titleX1, area.Max.X)-textX-f.px(legendTitlePad)-mw)
	title := c.partPiece(gtx, &titlePart)
	titleEnd := textX + title.size.X + f.px(legendTitlePad)
	// The owners' marks follow the title (legend_extras.go), and what else is in the row follows them. They are
	// recorded here, where their width is known, and drawn after the title.
	head := titleEnd
	var marks op.CallOp
	if hasMarks {
		m := op.Record(ops)
		head = c.legendMarks(gtx, f, area, titleEnd, y, h)
		marks = m.Stop()
	}
	var buf [14]piece
	values := buf[:0]
	width := 0
	var parts []legendPart
	if len(rows) > 1 {
		parts = rows[1].parts
	}
	for k := range parts {
		values = append(values, c.partPiece(gtx, &parts[k]))
		width += values[k].size.X + gtx.Dp(parts[k].gapAfter)
	}
	// Where the values are: beside the title, or under it.
	x1 = min(x1, area.Max.X)
	vx, vy, vh := head+f.px(legendValueGap), y, h
	if len(values) > 0 && vx+width > x1 {
		vx, vy, vh = x0+f.px(legendValueGap), y+h, f.px(legendRowH+legendValuesH)-h
		parts, values, width = c.fitPrices(gtx, parts, values, width, x1-vx)
	}

	box := image.Rect(x0, y, titleEnd, y+h)
	t := legendTarget{act: ActTitle, ok: true}
	if l.hover == t {
		line, rad := f.lineWidth(), f.px(legendRadius)
		paint.FillShape(ops, th.LegendBorder, kept.RRect(clip.UniformRRect(box, rad)))
		paint.FillShape(ops, th.Bg, kept.RRect(clip.UniformRRect(box.Inset(line), rad-line)))
		fill := th.LegendButtonHover
		if l.press == t {
			fill = th.LegendButtonDown
		}
		in := image.Rect(x0+f.px(2), y+f.px(2), titleEnd-f.px(2), y+h-f.px(2))
		paint.FillShape(ops, fill, kept.RRect(clip.UniformRRect(in, f.px(3))))
	} else {
		paint.FillShape(ops, th.LegendVeil, clip.Rect(box).Op())
	}
	put(title, textX, y, h)
	l.hit(t, image.Rect(textX, y, textX+title.size.X, y+h).Intersect(area))
	if hasMarks {
		marks.Add(ops)
	}

	x := head
	if len(values) > 0 {
		veil := image.Rect(vx-f.px(legendValueGap), vy, vx+width+f.px(legendValueGap), vy+vh)
		paint.FillShape(ops, th.LegendVeil, clip.Rect(veil).Op())
		x = vx
		for k, v := range values {
			x = put(v, x, vy, vh) + gtx.Dp(parts[k].gapAfter)
		}
	}
	if c.SyncIcon {
		// In the title's row: after the values beside it, or after the title when they are under it.
		at := head
		if vy == y {
			at = max(x, head)
		}
		x = c.legendSync(gtx, f, area, at+f.px(legendValueGap), y, h)
		if vy != y {
			x = vx + width
		}
	}
	if c.Loading {
		c.loadingDots(gtx, f, x, vy+vh/2)
	}
	if c.extras.hasButtons() {
		// On a line of their own under the values, from where the title's text starts (legend_extras.go).
		return vy, c.legendButtons(gtx, f, area, textX, x1, vy+vh)
	}
	return vy, vy + vh
}

// legendSync draws the sync button in a row at (x, y) h high, behind a veil of the pane's colour: the icon, or a
// disc in the chart's tag colour while it has a tag. It returns where its right edge is.
func (c *Chart) legendSync(gtx layout.Context, f *frame, area image.Rectangle, x, y, h int) int {
	l, ops := &c.leg, gtx.Ops
	r := image.Rect(x, y, x+f.px(legendButtonW), y+h)
	paint.FillShape(ops, c.Theme.LegendVeil, clip.Rect(r).Op())
	t := legendTarget{act: ActSync, ok: true}
	if !c.SyncTag {
		c.legendButton(gtx, f, t, r, icons.SyncGroup, legendIcon, c.Theme.Legend)
	} else {
		c.legendButton(gtx, f, t, r, nil, 0, color.NRGBA{})
		d := f.px(syncDisc)
		disc := image.Rect(0, 0, d, d).Add(image.Pt(r.Min.X+(r.Dx()-d)/2, r.Min.Y+(r.Dy()-d)/2))
		paint.FillShape(ops, c.SyncTagColor, kept.RRect(clip.UniformRRect(disc, d/2)))
	}
	l.hit(t, r.Intersect(area))
	return r.Max.X
}

// syncDisc is the diameter in dp of the disc that shows a sync tag.
const syncDisc = 10.0

// ellipsis is what stands for what a line of the legend leaves out.
const ellipsis = "…"

// fitPrices is the line of prices as it fits in room device pixels: all of it, or the close and its change
// without the open, high, low and volume, or the close alone with "…" for the change. A close that doesn't fit
// isn't drawn: half a number reads as another one.
func (c *Chart) fitPrices(gtx layout.Context, parts []legendPart, pieces []piece, width, room int) ([]legendPart, []piece, int) {
	for _, drop := range []priceRole{priceOther, priceChange} {
		if width <= room {
			return parts, pieces, width
		}
		var ps []legendPart
		var qs []piece
		for k, p := range parts {
			if p.role == priceOther {
				continue
			}
			if p.role == priceChange && drop == priceChange {
				p = legendPart{text: ellipsis, col: c.Theme.Legend, size: p.size, weight: p.weight, role: priceChange}
				pieces[k] = c.partPiece(gtx, &p)
			}
			ps, qs = append(ps, p), append(qs, pieces[k])
		}
		if n := len(ps); n > 0 {
			ps[n-1].gapAfter = 0 // the volume's gap before it
		}
		parts, pieces, width = ps, qs, 0
		for k := range parts {
			width += pieces[k].size.X + gtx.Dp(parts[k].gapAfter)
		}
	}
	if n := len(parts); width > room && n > 0 && parts[n-1].role == priceChange { // not even the "…"
		width -= pieces[n-1].size.X
		parts, pieces = parts[:n-1], pieces[:n-1]
	}
	if width > room {
		return nil, nil, 0
	}
	return parts, pieces, width
}

// elided is p with its text cut off with "…" to take at most room device pixels; with no text where not even
// the "…" fits.
func (c *Chart) elided(gtx layout.Context, p legendPart, room int) legendPart {
	width := func(s string) int {
		m := op.Record(gtx.Ops)
		d := c.label(gtx, gtx.Ops, s, p.size, p.col, p.weight)
		m.Stop()
		return d.Size.X
	}
	if width(p.text) <= room {
		return p
	}
	rs := []rune(p.text)
	cut := func(n int) string { return strings.TrimRight(string(rs[:n]), " ·") + ellipsis }
	n := sort.Search(len(rs), func(n int) bool { return width(cut(n)) > room }) // the first that is too long
	if n == 0 {
		p.text = ""
		return p
	}
	p.text = cut(n - 1)
	return p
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
		paint.FillShape(gtx.Ops, c.Theme.onBg(col), kept.Ellipse(r))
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

// pointed is whether the legend's bar is one that a pointer is on, this chart's or a synced one's.
func pointed(f *frame) bool { return f.hover >= 0 || f.syncOn }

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
			small("L", th.Legend, legendLetterGap), value(bar.Low, price, col, legendValueStep))
		roled(priceOther, prices...)
		prices = append(prices, small("C", th.Legend, legendLetterGap))
	}
	prices = append(prices, value(bar.Close, price, col, legendValueStep))
	if p := c.disp.lastPriced(i - 1); p >= 0 && finite(bar.Close) && !c.LegendNoChange {
		if change := conv.FormatChange(c.disp.bars[p].Close, bar.Close); change != "" {
			part := small(change, col, 0)
			part.perBar, part.role = true, priceChange
			prices = append(prices, part)
		}
	}
	if c.LegendVolume && !c.disp.typ.PriceOnly() {
		prices[len(prices)-1].gapAfter = legendValueStep
		// A word and not a letter: a space's width before the number, 4 dp (P; TradingView writes "Vol 6.97 K",
		// and the gap wasn't measured).
		prices = append(prices, roled(priceOther, small("Vol", th.Legend, legendVolGap), value(bar.Volume, scale.FormatVolume, col, 0))...)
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
	compares          uint64
	lo, hi            int
	pointed           bool // a compare's value goes by it, too
	fold              int  // legendState.fold
	syncIcon, syncTag bool
	syncCol           color.NRGBA
	extras            uint64 // the owners' marks' and buttons' version (SetLegendExtras)
	hover             legendTarget
	press             legendTarget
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
		bar: bar, barCol: c.barColor(f, bar), hover: l.hover, press: l.press, fold: l.fold,
		syncIcon: c.SyncIcon, syncTag: c.SyncTag, syncCol: c.SyncTagColor, extras: c.extras.ver,
	}
	if len(c.compares) > 0 {
		key.compares, key.lo, key.hi, key.pointed = c.cmpVer, f.lo, f.hi, pointed(f)
	}
	// The rows can move under a pointer that doesn't: when one is removed, or grows. Then what the pointer
	// is on is another row or button, which is drawn as that in the same frame. A row under the pointer
	// has its buttons, one of which the pointer can be on, so this can take three rounds.
	for round := 0; !l.ok || key != l.key || !slices.Equal(l.notes, c.Notes); round++ {
		l.ops.Reset()
		rec := gtx
		rec.Ops = &l.ops
		m := op.Record(&l.ops)
		l.hits, l.fills, l.texts = l.hits[:0], l.fills[:0], l.texts[:0]
		c.drawFullLegend(rec, f, bar)
		l.call = m.Stop()
		key.fold = l.fold // a legend that has room again closes itself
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
//
// The price pane's rows are the compares', the volume's and the indicators'. The collapse button under them hides
// the last two. In a chart too low for the button the rows go on without it, over the chart, and those that don't
// fit either are behind a chip after the last one that does, "+2", as on TradingView (measurements 7.3). A
// click on the chip shows all of them over the panes below, or where those don't fit either the ones that
// were left out, and another one closes them again. Where there is no room under the rows for the chip or the
// button that closes them, it is at the right end of the last line, and where there is none for a row under the
// prices an opened row is in the prices' place. Only the chart knows that (legendState.fold):
// LegendCollapsed is the user's.
func (c *Chart) drawFullLegend(gtx layout.Context, f *frame, bar int) {
	l := &c.leg
	main := c.legendRows(f, bar)
	rows := c.compareSpecs(nil, f, 0, bar)
	compares := len(rows)
	if len(main) > 2 {
		rows = append(rows, rowSpec{id: LegendVolume, parts: main[2].parts, hidden: !c.ShowVolume, noSettings: true})
	}
	rows = c.studySpecs(rows, f, 0, bar)
	folded := len(rows) - compares // the rows the button hides
	collapsed := c.LegendCollapsed && folded > 0
	if collapsed {
		rows = rows[:compares]
	}

	area := f.legendArea()
	rowH, button := f.px(legendRowH), f.px(2*toggleGap+toggleH)
	// A row's text ends 4 dp above the row's end, so a row can reach that far under what it is in.
	end := f.plot.Max.Y + f.px(rowSlack)
	l.folded = folded
	if l.fold > len(rows) {
		l.fold = 0
	}
	// What is at the right end of the last line takes that room from the prices: the chip where there is none
	// for a row under them, and the opened legend's control where a row leaves none under it. A line that ends
	// too near the pane's edge for it has it higher up, beside the title.
	fullEnd := f.bottom() + f.px(rowSlack)
	lines, under := main[:2], f.px(legendX+legendRowH+legendValuesH)+c.legendButtonsHeight(f)+1 // a pixel for rounding
	chipW := c.chipWidth(gtx, f, len(rows))
	control := max(chipW, f.px(toggleW))
	x1, titleX1 := f.size.X, f.size.X
	if len(rows) > 0 && (l.fold == 0 && under+rowH > end || l.fold > 0 && under+rowH+button > f.bottom()) {
		x1 = area.Max.X - control
		if under+(rowH-f.px(legendValuesH))/2 > f.plot.Max.Y {
			titleX1 = x1
		}
	}
	bare := l.fold > 0 && under+rowH > fullEnd // the opened row is in the prices' place
	if bare {
		lines = main[:1]
	}
	top, y := c.legendMain(gtx, f, lines, x1, titleX1)
	inPane := clip.Rect(area).Push(gtx.Ops)
	if need := y + len(rows)*rowH; !bare && (folded > 0 && need+button <= f.plot.Max.Y || need <= end || len(rows) == 0) {
		l.fold = 0
		y = c.drawRows(gtx, f, rows, area, y)
		if folded > 0 && (y+button <= f.plot.Max.Y || collapsed) {
			y = c.legendToggle(gtx, f, area, y, collapsed, folded)
		}
		c.legendNotes(gtx, f, area, y)
		inPane.Pop()
		c.paneLegends(gtx, f, bar, 0)
		return
	}

	if l.fold == 0 {
		n := max((end-y)/rowH-1, 0) // the chip has a row of its own
		chip := legendTarget{act: actFold, ok: true}
		if y = c.drawRows(gtx, f, rows[:n], area, y); y+rowH <= end {
			c.legendChip(gtx, f, chip, len(rows)-n, area, f.px(legendX), y)
		} else {
			at := min((top+y-rowH)/2, f.plot.Max.Y-rowH)
			c.legendChip(gtx, f, chip, len(rows)-n, area, area.Max.X-chipW, at)
		}
		switch {
		case f.px(legendX+legendRowH)+rowH > fullEnd:
			l.foldNext = 0 // no room for a row, not even in the prices' place
		case y+(len(rows)-n)*rowH+button > f.bottom():
			l.foldNext = min(n+1, len(rows))
		default:
			l.foldNext = 1
		}
		inPane.Pop()
		c.paneLegends(gtx, f, bar, 0)
		return
	}
	inPane.Pop()
	// Open: from row fold-1 on, over the panes below, whose legends under it aren't drawn.
	area.Max.Y = f.bottom()
	from := l.fold - 1
	room, inline := f.bottom()-y-button, y+rowH+button > f.bottom()
	if inline {
		room = fullEnd - y
	}
	n := min(max(room/rowH, 1), len(rows)-from)
	rest := len(rows) - from - n
	cl := clip.Rect(area).Push(gtx.Ops)
	if bare {
		top = y // the control is on the row's line, which ends before it
		y = c.drawRows(gtx, f, rows[from:from+n], image.Rect(area.Min.X, area.Min.Y, x1, area.Max.Y), y)
	} else {
		y = c.drawRows(gtx, f, rows[from:from+n], area, y)
	}
	t := legendTarget{act: actFold, ok: true}
	lineEnd := top + rowH
	if !bare {
		lineEnd = y - n*rowH
	}
	chipX, chipY, toggleAt, toggleY := f.px(legendX), y, f.px(legendX+toggleX), y
	if inline {
		mid := min((top+lineEnd)/2, f.bottom()-rowH/2)
		chipX, chipY, toggleAt, toggleY = area.Max.X-c.chipWidth(gtx, f, rest), mid-rowH/2, area.Max.X-f.px(toggleW), mid-button/2
	}
	if rest > 0 {
		c.legendChip(gtx, f, t, rest, area, chipX, chipY)
		l.foldNext = from + n + 1
	} else {
		c.toggleButton(gtx, f, t, area, toggleAt, toggleY, 0)
		l.foldNext = 0
	}
	cl.Pop()
	if !inline {
		y += button
	}
	c.paneLegends(gtx, f, bar, y)
}

// drawRows draws the rows from y down, within area, and returns where they end.
func (c *Chart) drawRows(gtx layout.Context, f *frame, rows []rowSpec, area image.Rectangle, y int) int {
	for k := range rows {
		c.legendRow(gtx, f, &rows[k], area, y)
		y += f.px(legendRowH)
	}
	return y
}

// paneLegends draws the indicator panes' rows, but for the panes whose legend starts above from.
func (c *Chart) paneLegends(gtx layout.Context, f *frame, bar, from int) {
	right := legendRight
	if float64(f.plot.Max.X) >= f.ratio*legendNarrow {
		right += legendPaneRight
	}
	for k := range f.panes {
		p := &f.panes[k]
		top := p.rect.Min.Y + f.px(legendX)
		if top < from {
			continue
		}
		area := p.rect.Intersect(image.Rect(0, 0, f.plot.Max.X-f.px(right), f.size.Y))
		cl := clip.Rect(area).Push(gtx.Ops)
		c.drawRows(gtx, f, c.studySpecs(c.compareSpecs(nil, f, p.pane, bar), f, p.pane, bar), area, top)
		cl.Pop()
	}
}
