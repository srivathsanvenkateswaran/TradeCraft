package chart

import (
	"image"
	"image/color"
	"math"
	"slices"
	"strconv"
	"strings"
	"time"

	"gioui.org/f32"
	"gioui.org/font"
	"gioui.org/io/system"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
	"gioui.org/text"
	"gioui.org/unit"
	"golang.org/x/image/math/fixed"

	"tradecraft/internal/desktop/chart/scale"
	"tradecraft/internal/desktop/icons"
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

// legendTitleOnly draws the legend's title row alone, which is what TradingView's legend has when no bar
// in view has a price. f needs its size, ratio and plot, which compute sets before it finds no prices.
func (c *Chart) legendTitleOnly(gtx layout.Context, f *frame) {
	c.drawLegend(gtx, f, []legendRow{{[]legendPart{c.legendTitlePart()}}})
}

// emptyLegendRows is the legend of a chart with data but no bars to draw, as TradingView's is (measurements
// file, section 14.1): the title, then its values row with "∅" for each value and for the change.
func (c *Chart) emptyLegendRows() []legendRow {
	th := &c.Theme
	small := func(s string, gap unit.Dp) legendPart {
		return legendPart{text: s, col: th.Legend, size: 12, weight: th.SmallWeight, gapAfter: gap}
	}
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
// title when there are none. title is where the first row's text is.
func (c *Chart) drawLegend(gtx layout.Context, f *frame, rows []legendRow) (title image.Rectangle) {
	defer clip.Rect(f.legendArea()).Push(gtx.Ops).Pop()
	dotsRow := min(1, len(rows)-1)
	for i, row := range rows {
		x, y, h := f.px(legendX), f.px(legendY+legendRowH*float64(i)), f.px(legendRowH)
		x0 := x
		for _, p := range row.parts {
			call, size := c.text(gtx, p.text, p.size, p.col, p.weight)
			drawAt(gtx.Ops, call, image.Pt(x, y+(h-size.Y)/2))
			x += size.X + gtx.Dp(p.gapAfter)
		}
		if i == 0 {
			title = image.Rect(x0, y, x, y+h)
		}
		if i == dotsRow && c.Loading {
			c.loadingDots(gtx, f, x, y+h/2)
		}
	}
	return title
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

// legendRows is the legend's first rows for display bar i of f: the title, the prices with the change, and
// the volume. The indicators' rows come after them (studyRow). The change is from the
// previous bar that has a price. The types that only draw the close show no other price. The prices and
// the change have the colour that the bar is drawn in, so a rise can be red, and the volume has that of its
// column. What isn't a number is a dash.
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
		return legendPart{text: s, col: col, size: 12, weight: th.SmallWeight, gapAfter: gap}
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
	return rows
}

// legendTitlePart is the legend's first row.
func (c *Chart) legendTitlePart() legendPart {
	return legendPart{text: legendTitle(c.data), col: c.Theme.Legend, size: 13, weight: font.SemiBold}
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

// The indicators' rows, the button that hides them and the notes, in dp. The rows and the button are
// TradingView's (measurements file, section 7.1); the notes are the browser version's (.legend .note of
// web/css/app.css).
const (
	studyRowH     = 24.0
	studyRowX     = 4.0 // a row's box from its pane's left edge, and the first row's from the pane's top
	studyNamePad  = 5.0 // from the box's edge to the name: a 1 dp border, then 1 and 3 dp of padding
	studyArgsGap  = 3.0 // between the name and the inputs
	studyTitlePad = 4.0 // after them, inside the box
	studyValueGap = 4.0 // before the first value and after each one
	studyText     = 13  // sp
	studyRadius   = 4.0 // of the hovered row's box
	studyButtonW  = 28.0
	studyButtonH  = 22.0
	studyButtonR  = 2.0 // of the fill under a button
	studyIcon     = 18.0

	toggleX       = 5.0 // from the rows' left edge
	toggleGap     = 3.0 // above and below the button
	toggleW       = 29.0
	toggleH       = 21.0
	toggleRadius  = 3.0
	toggleIcon    = 15.0
	toggleArrowW  = 19.0 // the arrow's part of the button while the rows are hidden, before their number
	toggleNumPad  = 4.0  // after the number
	noteText      = 11   // sp
	noteWidth     = 420.0
	legendButtons = 3 // Hide, Settings, Remove
)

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
	loading   bool
	collapsed bool
	bar       int
	barCol    color.NRGBA // a baseline chart's goes by where the view puts the base
	hover     legendTarget
	press     legendTarget
}

// legend draws the legend: the block at the top left of the price pane with the symbol, the prices of the
// hovered bar or the last one, its volume, a row for each indicator on the price pane, the button that
// hides those and the notes; and at the top left of each indicator pane a row for each of its indicators.
// A row that is too long is cut off, as in the browser.
//
// It is drawn from a recording that is made again only when what it shows changes: the bar, the data, the
// row or button under the pointer. Shaping its text is most of what a frame costs otherwise.
func (c *Chart) legend(gtx layout.Context, f *frame) {
	l := &c.leg
	bar := legendBar(f)
	key := legendKey{
		data: c.dataVer, size: f.size, plot: f.plot, panes: len(f.panes),
		ratio: gtx.Metric.PxPerDp, ratioSp: gtx.Metric.PxPerSp, locale: gtx.Locale,
		theme: c.Theme, typ: c.disp.typ, volume: c.ShowVolume, loading: c.Loading, collapsed: c.LegendCollapsed,
		bar: bar, barCol: c.barColor(f, bar), hover: l.hover, press: l.press,
	}
	if !l.ok || key != l.key || !slices.Equal(l.notes, c.Notes) {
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
	}
	l.call.Add(gtx.Ops)
}

// drawFullLegend draws what legend says, for display bar bar, and notes in c.leg.hits where its rows and
// buttons are.
func (c *Chart) drawFullLegend(gtx layout.Context, f *frame, bar int) {
	l := &c.leg
	rows := c.legendRows(f, bar)
	onPrice := 0
	for k := range c.studies {
		if s := &c.studies[k]; s.Pane == 0 && c.hasRow(s) {
			onPrice++
		}
	}
	// What the button hides: the volume's row and the indicators'. TradingView's volume is an indicator.
	collapsed, folded := c.LegendCollapsed && onPrice > 0, onPrice+max(0, len(rows)-2)
	if collapsed {
		rows = rows[:min(2, len(rows))]
	}
	area := f.legendArea()
	l.hit(legendTarget{act: ActTitle, ok: true}, c.drawLegend(gtx, f, rows).Intersect(area))

	cl := clip.Rect(area).Push(gtx.Ops)
	y := f.px(legendY + legendRowH*float64(len(rows)))
	if !collapsed {
		y = c.studyRows(gtx, f, 0, bar, area, y)
	}
	if onPrice > 0 {
		y = c.legendToggle(gtx, f, area, y, collapsed, folded)
	}
	for _, note := range c.Notes {
		lines := c.wrapped(gtx, note, noteText, c.Theme.LegendNote, f.px(noteWidth), f.px(legendRowH), image.Pt(f.px(legendX), y))
		y += lines * f.px(legendRowH)
	}
	cl.Pop()

	for k := range f.panes {
		p := &f.panes[k]
		area := p.rect.Intersect(image.Rect(0, 0, f.size.X-f.px(legendRight), f.size.Y))
		cl := clip.Rect(area).Push(gtx.Ops)
		c.studyRows(gtx, f, p.pane, bar, area, p.rect.Min.Y+f.px(studyRowX))
		cl.Pop()
	}
}

// hasRow is whether s has a row in the legend. Every study has one, also while it is hidden, failed or
// waiting for its values, except an overlay line that isn't drawn for want of a value for each bar.
func (c *Chart) hasRow(s *Study) bool {
	if s.exact {
		for i := range s.Series {
			if len(s.Series[i].Values) != len(c.disp.bars) {
				return false
			}
		}
	}
	return true
}

// studyRows draws a row for each study of the pane from y down, within area, and returns where they end.
func (c *Chart) studyRows(gtx layout.Context, f *frame, pane, bar int, area image.Rectangle, y int) int {
	n := 0
	for k := range c.studies {
		if s := &c.studies[k]; s.Pane == pane && c.hasRow(s) {
			c.studyRow(gtx, f, s, bar, area, y+f.px(studyRowH*float64(n)))
			n++
		}
	}
	return y + f.px(studyRowH*float64(n))
}

// studyParts appends to dst what s's row says for display bar bar: the name, the inputs if it has any,
// and then each series' value in its colour, or "∅" without one, as TradingView has it. A study that
// failed has its error for the values, and one that is hidden or waits for its values has none.
func (c *Chart) studyParts(dst []legendPart, s *Study, bar int) []legendPart {
	th := &c.Theme
	part := func(str string, col color.NRGBA) legendPart {
		return legendPart{text: str, col: col, size: studyText, weight: font.Normal}
	}
	nameCol, argsCol := th.Legend, th.LegendArgs
	if s.Hidden {
		nameCol, argsCol = th.LegendOff, th.LegendOff
	}
	dst = append(dst, part(s.Name, nameCol))
	if s.Args != "" {
		dst = append(dst, part(s.Args, argsCol))
	}
	switch {
	case s.Hidden:
	case s.Err != "":
		dst = append(dst, part(s.Err, th.Down))
	case s.Pending:
	default:
		format := scale.FormatPrice
		if s.VolumeFormat {
			format = scale.FormatVolume
		}
		for k := range s.Series {
			sr := &s.Series[k]
			if bar >= len(sr.Values) || !finite(sr.Values[bar]) {
				dst = append(dst, part(noValue, th.Legend))
				continue
			}
			col := sr.Color
			if sr.Kind == HistogramSeries {
				col = sr.colorAt(bar)
			}
			dst = append(dst, part(format(sr.Values[bar]), withAlpha(col, 255)))
		}
	}
	return dst
}

// studyRow draws s's row for display bar bar with its top at y: what studyParts says, and the loading
// dots for a study that waits for its values. A hidden study has the button that shows it again.
//
// Under the pointer the name is in a box with a border, and the buttons Hide, Settings and Remove are in
// another one beside it, over the values. A study without an ID has no buttons.
func (c *Chart) studyRow(gtx layout.Context, f *frame, s *Study, bar int, area image.Rectangle, y int) {
	th, l, ops := &c.Theme, &c.leg, gtx.Ops
	x0, h := f.px(studyRowX), f.px(studyRowH)
	hovered := s.ID != "" && l.hover.ok && l.hover.study == s.ID
	loading := s.Pending && !s.Hidden && s.Err == ""

	// The texts are laid out before anything is drawn, as their fill goes under them.
	type piece struct {
		call op.CallOp
		size image.Point
	}
	var partBuf [8]legendPart
	var buf [8]piece
	pieces := buf[:0]
	for _, p := range c.studyParts(partBuf[:0], s, bar) {
		call, size := c.text(gtx, p.text, p.size, p.col, p.weight)
		pieces = append(pieces, piece{call, size})
	}
	put := func(p piece, x int) int {
		drawAt(ops, p.call, image.Pt(x, y+(h-p.size.Y)/2))
		return x + p.size.X
	}
	name, values := pieces[0], pieces[1:]
	titleEnd := x0 + f.px(studyNamePad) + name.size.X
	var args piece
	if s.Args != "" {
		args, values = values[0], values[1:]
		titleEnd += f.px(studyArgsGap) + args.size.X
	}
	titleEnd += f.px(studyTitlePad)
	gap := f.px(studyValueGap)
	end := titleEnd
	if len(values) > 0 {
		end += gap
		for _, v := range values {
			end += v.size.X + gap
		}
	}
	if loading {
		end += f.px(loadingGap + 2*loadingPitch + loadingDot + studyValueGap)
	}
	buttons := image.Rectangle{}
	switch {
	case hovered:
		buttons = image.Rect(titleEnd, y, titleEnd+f.px(studyButtonW*legendButtons+1), y+h)
	case s.Hidden && s.ID != "":
		buttons = image.Rect(titleEnd, y, titleEnd+f.px(studyButtonW), y+h)
	}
	row := image.Rect(x0, y, max(end, buttons.Max.X), y+h)

	// The fills: a veil of the pane's colour under the text, and under the pointer the title's box.
	title := image.Rect(x0, y, titleEnd, y+h)
	line, rad := f.lineWidth(), f.px(studyRadius)
	if hovered {
		paint.FillShape(ops, th.LegendVeil, clip.Rect(image.Rect(titleEnd, y, row.Max.X, y+h)).Op())
		paint.FillShape(ops, th.LegendBorder, clip.RRect{Rect: title, NW: rad, SW: rad}.Op(ops))
		in := image.Rect(title.Min.X+line, title.Min.Y+line, title.Max.X, title.Max.Y-line)
		paint.FillShape(ops, th.Bg, clip.RRect{Rect: in, NW: rad - line, SW: rad - line}.Op(ops))
	} else {
		paint.FillShape(ops, th.LegendVeil, clip.Rect(row).Op())
	}

	x := put(name, x0+f.px(studyNamePad))
	if s.Args != "" {
		put(args, x+f.px(studyArgsGap))
	}
	x = titleEnd + gap
	for _, v := range values {
		x = put(v, x) + gap
	}
	if loading {
		c.loadingDots(gtx, f, titleEnd, y+h/2)
	}

	if s.ID == "" {
		return
	}
	l.hit(legendTarget{act: actRow, study: s.ID, ok: true}, row.Intersect(area))
	if buttons.Empty() {
		return
	}
	if hovered {
		paint.FillShape(ops, th.LegendBorder, clip.RRect{Rect: buttons, NE: rad, SE: rad}.Op(ops))
		in := image.Rect(buttons.Min.X, buttons.Min.Y+line, buttons.Max.X-line, buttons.Max.Y-line)
		paint.FillShape(ops, th.Bg, clip.RRect{Rect: in, NE: rad - line, SE: rad - line}.Op(ops))
	}
	eye := icons.Eye
	if s.Hidden {
		eye = icons.EyeOff
	}
	acts := [legendButtons]struct {
		act  LegendAct
		icon *icons.Icon
	}{{ActHide, eye}, {ActSettings, icons.Settings}, {ActRemove, icons.Close}}
	for k, b := range acts {
		r := image.Rect(titleEnd+f.px(studyButtonW*float64(k)), y, titleEnd+f.px(studyButtonW*float64(k+1)), y+h)
		if r.Min.X >= buttons.Max.X {
			break // a hidden study's row has only the first until the pointer is on it
		}
		t := legendTarget{act: b.act, study: s.ID, ok: true}
		c.legendButton(gtx, f, t, r, b.icon, studyIcon, th.Legend)
		l.hit(t, r.Intersect(area))
	}
}

// legendButton draws a button of a row in r, a row high: under the pointer it has a fill, which is 1 dp
// less high than the row at each end, and another one while it is pressed.
func (c *Chart) legendButton(gtx layout.Context, f *frame, t legendTarget, r image.Rectangle, ic *icons.Icon, size float64, col color.NRGBA) {
	th, l := &c.Theme, &c.leg
	if l.hover == t {
		fill := th.LegendButtonHover
		if l.press == t {
			fill = th.LegendButtonDown
		}
		top := r.Min.Y + (r.Dy()-f.px(studyButtonH))/2
		in := image.Rect(r.Min.X, top, r.Max.X, top+f.px(studyButtonH))
		paint.FillShape(gtx.Ops, fill, clip.UniformRRect(in, f.px(studyButtonR)).Op(gtx.Ops))
	}
	px := f.px(size)
	o := op.Offset(image.Pt(r.Min.X+(r.Dx()-px)/2, r.Min.Y+(r.Dy()-px)/2)).Push(gtx.Ops)
	ic.Draw(gtx, unit.Dp(size), col)
	o.Pop()
}

// legendToggle draws the button under the price pane's rows that hides them and shows them again, 3 dp
// below y, and returns where what follows it starts. While the rows are hidden its arrow points down and
// it says how many there are.
func (c *Chart) legendToggle(gtx layout.Context, f *frame, area image.Rectangle, y int, collapsed bool, folded int) int {
	th, l, ops := &c.Theme, &c.leg, gtx.Ops
	t := legendTarget{act: ActCollapse, ok: true}
	x, top, h := f.px(studyRowX+toggleX), y+f.px(toggleGap), f.px(toggleH)
	line := f.lineWidth()
	w, arrowW, icon := f.px(toggleW), f.px(toggleW)-2*line, icons.ChevronUp
	var num op.CallOp
	var numSize image.Point
	if collapsed {
		num, numSize = c.text(gtx, strconv.Itoa(folded), studyText, th.Legend, font.Normal)
		arrowW, icon = f.px(toggleArrowW), icons.ChevronDown
		w = 2*line + arrowW + numSize.X + f.px(toggleNumPad)
	}
	r := image.Rect(x, top, x+w, top+h)
	shape := clip.UniformRRect(r, f.px(toggleRadius))
	paint.FillShape(ops, th.LegendToggle, shape.Op(ops))
	arrow := th.Legend
	if l.hover == t {
		paint.FillShape(ops, th.LegendToggleHover, shape.Op(ops))
		arrow = th.LegendToggleArrow
	}
	// The border is the half of a line twice its width that is inside the button.
	in := shape.Push(ops)
	paint.FillShape(ops, th.LegendBorder, clip.Stroke{Path: shape.Path(ops), Width: float32(2 * line)}.Op())
	in.Pop()

	px := f.px(toggleIcon)
	o := op.Offset(image.Pt(x+line+(arrowW-px)/2, top+(h-px)/2)).Push(ops)
	icon.Draw(gtx, toggleIcon, arrow)
	o.Pop()
	if collapsed {
		drawAt(ops, num, image.Pt(x+line+arrowW, top+(h-numSize.Y)/2))
	}
	l.hit(t, r.Intersect(area))
	return top + h + f.px(toggleGap)
}

// wrapped draws s from at down on as many lines as it needs to stay within width, broken between words,
// each line lineH high with its text in the middle, and returns how many lines there are.
func (c *Chart) wrapped(gtx layout.Context, s string, size unit.Sp, col color.NRGBA, width, lineH int, at image.Point) int {
	fnt := c.Theme.Font
	fnt.Weight = c.Theme.SmallWeight
	c.shaper.LayoutString(text.Parameters{Font: fnt, PxPerEm: fixed.I(gtx.Sp(size)), MaxWidth: max(width, 1), Locale: gtx.Locale}, s)
	defer op.Offset(at).Push(gtx.Ops).Pop()
	line, top, base := 0, -1, 0
	var buf [32]text.Glyph
	path := buf[:0]
	flush := func() {
		if len(path) > 0 {
			o := op.Affine(f32.AffineId().Offset(f32.Pt(float32(path[0].X)/64, float32(line*lineH+top+base)))).Push(gtx.Ops)
			paint.FillShape(gtx.Ops, col, clip.Outline{Path: c.shaper.Shape(path)}.Op())
			o.Pop()
			path = path[:0]
		}
	}
	for g, ok := c.shaper.NextGlyph(); ok; g, ok = c.shaper.NextGlyph() {
		if top < 0 {
			base = g.Ascent.Ceil()
			top = (lineH - base - g.Descent.Ceil()) / 2
		}
		path = append(path, g)
		end := g.Flags&text.FlagLineBreak != 0
		if end || len(path) == cap(path) {
			flush()
		}
		if end {
			line++
		}
	}
	if len(path) > 0 {
		flush()
		line++
	}
	return line
}
