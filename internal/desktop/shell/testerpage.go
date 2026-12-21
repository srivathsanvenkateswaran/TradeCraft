package shell

import (
	"image"
	"image/color"
	"math"
	"strconv"

	"gioui.org/f32"
	"gioui.org/font"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
	"gioui.org/unit"

	"tradecraft/internal/backtest"
	"tradecraft/internal/desktop/icons"
	"tradecraft/internal/desktop/kit"
	"tradecraft/internal/desktop/theme"
)

// The Strategy Tester's overview page and its list of trades, drawn to TradingView's lengths as read on
// tradingview.com on 2026-12-19 (tradingview-ui-measurements.md, 49.13). Every length here is in dp and is
// that section's unless it says (P).

// The page.
const (
	tlSide    = 20 // at the page's sides
	tlTop     = 14 // above the chart's card
	tlBottom  = 20 // (P) under the last part
	tlRadius  = 12 // a card's corners
	tlInset   = 21 // from a card's edge to what it holds: its line and 20
	tlGap     = 12 // between the chart's card and the cards, and between two cards
	tlSection = 32 // above a section's heading
)

// The chart's card.
const (
	tlChartCard = 557
	tlChartTop  = 59 // the chart, under the card's switch
	tlChartH    = 482
)

// The four cards.
const (
	tlCardH     = 90
	tlCardMin   = 160 // (P) narrower than this, the cards are two in a row
	tlCardLabel = 25  // a card's name, from its top
	tlCardValue = 45  // its figures
)

// The All metrics button and the table it opens.
const (
	tlMoreH      = 34
	tlMoreGap    = 8
	tlMetricsTop = 59 // the table's titles, from the card's top
	tlMetricsHd  = 41
	tlMetricsRow = 42
	tlMetricsEnd = 21
	tlMetricsDot = 32 // the room at the right of TradingView's rows, where each has a menu
)

// A section: its heading, its line of words and its card.
const (
	tlHeadingSub  = 28 // the line of words, from the heading's top
	tlHeadingCard = 64 // the card
	tlTabs        = 17 // a card's switches, from its top
	tlTabsSide    = 19
	tlTitle       = 68  // a card's title
	tlBody        = 109 // what a card holds under its title
	tlBarRow      = 36  // a row of Profits and losses
	tlBarRule     = 9   // the room of the line after the first one
	tlBarLeft     = 201 // where the bars start, from the card's edge
	tlBarH        = 8
	tlDistCard    = 416
	tlPlotH       = 216 // the distribution's columns at their highest
	tlPlotTop     = 12
	tlPitch       = 20  // a column and the room after it
	tlScaleW      = 30  // the counts at the plot's right
	tlDonutBlock  = 296 // the ring and its rows, at the card's right
	tlDonutGap    = 64
	tlDonut       = 180
	tlDonutWidth  = 18
	tlLegendTop   = 325 // the ring's rows, from the card's top
	tlLegendPitch = 26
)

// A row of switches.
const (
	tlSegH    = 34
	tlSegPad  = 3
	tlSegTab  = 28
	tlSegSide = 12 // at the sides of a tab's word
)

// The list of trades.
const (
	tlListSide   = 28
	tlListHead   = 49
	tlTradeRow   = 62 // a trade's row
	tlOrdersHead = 48
	tlOrderRow   = 36
	tlOrdersEnd  = 12
	tlOrdersGap  = 8 // under a trade's orders
)

// The words on the page that aren't a row's.
const (
	metricsTitle     = "All metrics"
	tlMetricsName    = "Metrics"
	performanceTitle = "Performance analysis"
	tlPerformanceSub = "What the trades won and lost, by signal or by side."
	analysisTitle    = "Trades analysis"
	tlAnalysisSub    = "How the closed trades' returns are spread."
	tlBreakdownTab   = "Breakdown"
	tlProfitsTitle   = "Profits and losses"
	tlDistTab        = "Distribution"
	tlDistTitle      = "Returns distribution"
	tlWinRate        = "Win rate"
	noTrades         = "No trades to report"
	tlNoTradesMore   = "This strategy made no trades with these settings. Try another symbol, interval, initial capital or order size."
)

var (
	tlByNames   = []string{"By signals", "By side"}
	tlSideNames = []string{"All", "Long", "Short"}
)

// tlPalette is the page's colours that the theme has no token for: TradingView's dark ones as read, and
// for the light theme the theme's own (P: its light page wasn't read).
type tlPalette struct {
	edge, track, pill, faint color.NRGBA // a card's line, a switch's track and its picked tab, a column's title
	gain, loss               color.NRGBA // a figure above and under zero
	gainDeep, lossDeep       color.NRGBA // the part of a bar that the other side takes back
	binGain, binLoss, binFar color.NRGBA // the distribution's columns, and the one that has what is beyond it
	even                     color.NRGBA // the trades that broke even
	long, short              color.NRGBA // a trade's arrow
	group                    color.NRGBA // behind a trade whose orders show
	avgWin, avgLoss          color.NRGBA // the averages' dashed lines
}

func (s *Shell) tlColors() tlPalette {
	th := s.th
	if th.Name == "dark" {
		return tlPalette{edge: th.Panel2, track: th.Panel2, pill: th.TabTrack, faint: theme.Hex("#707070"),
			gain: theme.Hex("#22ab94"), loss: theme.Hex("#f7525f"), gainDeep: theme.Hex("#004d40"), lossDeep: theme.Hex("#991f29"),
			binGain: theme.Hex("#06806b"), binLoss: theme.Hex("#cc2f3c"), binFar: theme.Hex("#f7525f"), even: theme.Hex("#fb8c00"),
			long: theme.Hex("#1e53e5"), short: theme.Hex("#f77c80"), group: theme.Hex("#131313"),
			avgWin: theme.Hex("#42bda8"), avgLoss: theme.Hex("#f77c80")}
	}
	return tlPalette{edge: th.Border, track: th.Panel2, pill: th.Bg, faint: th.Muted,
		gain: th.Up, loss: th.Down, gainDeep: theme.Hex("#ace5dc"), lossDeep: theme.Hex("#faa1a4"),
		binGain: th.Up, binLoss: th.Down, binFar: theme.Hex("#b22833"), even: theme.Hex("#fb8c00"),
		long: th.Accent, short: th.Down, group: th.Panel2, avgWin: th.Up, avgLoss: th.Down}
}

// tone is a figure's colour by its tone: TradingView's lighter green and red on the page.
func (c tlPalette) tone(t tone, plain color.NRGBA) color.NRGBA {
	switch t {
	case toneUp:
		return c.gain
	case toneDown:
		return c.loss
	}
	return plain
}

// tlPen draws the page's text and shapes at lengths in dp.
type tlPen struct {
	s   *Shell
	gtx layout.Context
}

func (p tlPen) dp(v float32) int { return p.gtx.Dp(unit.Dp(v)) }

// text writes str at size sp on a line of line dp whose top is at y, from x on, or up to x when right is
// set. It returns the text's width.
func (p tlPen) text(x, y int, str string, size unit.Sp, w font.Weight, line float32, col color.NRGBA, right bool) int {
	if str == "" {
		return 0
	}
	gtx := p.gtx
	gtx.Constraints = layout.Constraints{Max: image.Pt(1<<20, 1<<20)}
	m := op.Record(gtx.Ops)
	d := p.s.th.Centred(gtx, str, size, w, p.dp(line), col)
	c := m.Stop()
	if right {
		x -= d.Size.X
	}
	st := op.Offset(image.Pt(x, y)).Push(gtx.Ops)
	c.Add(gtx.Ops)
	st.Pop()
	return d.Size.X
}

// width is how wide text would write str.
func (p tlPen) width(str string, size unit.Sp, w font.Weight) int {
	if str == "" {
		return 0
	}
	gtx := p.gtx
	gtx.Constraints = layout.Constraints{Max: image.Pt(1<<20, 1<<20)}
	m := op.Record(gtx.Ops)
	d := p.s.th.Centred(gtx, str, size, w, 1, color.NRGBA{})
	m.Stop()
	return d.Size.X
}

// middle writes str with its middle at x.
func (p tlPen) middle(x, y int, str string, size unit.Sp, w font.Weight, line float32, col color.NRGBA) {
	p.text(x-p.width(str, size, w)/2, y, str, size, w, line, col, false)
}

// icon draws ic size dp large at x, y.
func (p tlPen) icon(ic *icons.Icon, x, y int, size float32, col color.NRGBA) {
	st := op.Offset(image.Pt(x, y)).Push(p.gtx.Ops)
	ic.Draw(p.gtx, unit.Dp(size), col)
	st.Pop()
}

// area lays a over r, with corners of radius dp for its focus ring.
func (p tlPen) area(a *kit.Area, r image.Rectangle, radius float32) {
	st := op.Offset(r.Min).Push(p.gtx.Ops)
	a.Layout(p.gtx, p.s.th, r.Size(), unit.Dp(radius))
	st.Pop()
}

// dots draws a line of marks on px long and off px apart from (x, y): to the right for length px, or down
// when down is set, thick px thick.
func (p tlPen) dots(x, y, length, on, off, thick int, down bool, col color.NRGBA) {
	on, off, thick = max(on, 1), max(off, 1), max(thick, 1)
	for at := 0; at < length; at += on + off {
		n := min(on, length-at)
		r := image.Rect(x+at, y, x+at+n, y+thick)
		if down {
			r = image.Rect(x, y+at, x+thick, y+at+n)
		}
		paint.FillShape(p.gtx.Ops, col, clip.Rect(r).Op())
	}
}

// tlArc fills the part of a ring around c from angle a0 to a1, in turns clockwise from the top, between the
// radii inner and outer.
func tlArc(ops *op.Ops, c f32.Point, inner, outer float32, a0, a1 float64, col color.NRGBA) {
	if a1 <= a0 {
		return
	}
	at := func(r float32, a float64) f32.Point {
		sin, cos := math.Sincos(a * 2 * math.Pi)
		return f32.Pt(c.X+r*float32(sin), c.Y-r*float32(cos))
	}
	steps := max(2, int(math.Ceil((a1-a0)*180)))
	var path clip.Path
	path.Begin(ops)
	path.MoveTo(at(outer, a0))
	for i := 1; i <= steps; i++ {
		path.LineTo(at(outer, a0+(a1-a0)*float64(i)/float64(steps)))
	}
	for i := steps; i >= 0; i-- {
		path.LineTo(at(inner, a0+(a1-a0)*float64(i)/float64(steps)))
	}
	path.Close()
	paint.FillShape(ops, col, clip.Outline{Path: path.End()}.Op())
}

// tlArrow draws a trade's arrow in a box of 18 dp at x, y: up to the right for a long one, down to the right
// for a short one.
func (p tlPen) arrow(x, y int, long bool, col color.NRGBA) {
	u := float32(p.dp(18)) / 18
	pt := func(px, py float32) f32.Point {
		if !long {
			py = 18 - py
		}
		return f32.Pt(float32(x)+px*u, float32(y)+py*u)
	}
	var path clip.Path
	path.Begin(p.gtx.Ops)
	path.MoveTo(pt(5, 13))
	path.LineTo(pt(13, 5))
	path.MoveTo(pt(7, 5))
	path.LineTo(pt(13, 5))
	path.LineTo(pt(13, 11))
	paint.FillShape(p.gtx.Ops, col, clip.Stroke{Path: path.End(), Width: 1.5 * u}.Op())
}

// tlSegments is a row of switches on a track, of which one is picked: TradingView's rounded tabs.
type tlSegments struct {
	tabs []kit.Area
}

// layout draws the row with its top left at x, y, or its top right when right is set, and returns the tab
// that was clicked, -1 without one, and the row's width. With equal set the tabs are as wide as the widest.
func (g *tlSegments) layout(p tlPen, x, y int, names []string, on int, equal, right bool) (clicked, width int) {
	c := p.s.tlColors()
	th := p.s.th
	for len(g.tabs) < len(names) {
		g.tabs = append(g.tabs, kit.Area{})
	}
	pad, side := p.dp(tlSegPad), p.dp(tlSegSide)
	widths := make([]int, len(names))
	widest := 0
	for i, n := range names {
		widths[i] = p.width(n, 14, font.Medium) + 2*side
		widest = max(widest, widths[i])
	}
	width = pad
	for i := range widths {
		if equal {
			widths[i] = widest
		}
		width += widths[i] + pad
	}
	if right {
		x -= width
	}
	clicked = -1
	kit.Fill(p.gtx, image.Rect(x, y, x+width, y+p.dp(tlSegH)), p.dp(8), c.track)
	at := x + pad
	for i, n := range names {
		a := &g.tabs[i]
		a.Label, a.On = n, i == on
		if a.Clicked(p.gtx) {
			clicked = i
		}
		r := image.Rect(at, y+pad, at+widths[i], y+pad+p.dp(tlSegTab))
		col := th.Text
		if i == on {
			kit.Fill(p.gtx, r, p.dp(5), c.pill)
			col = th.Strong
		} else if a.Hovered() {
			col = th.Strong // (P) TradingView's tab under the pointer wasn't read
		}
		p.middle((r.Min.X+r.Max.X)/2, r.Min.Y+p.dp(5), n, 14, font.Medium, 18, col)
		p.area(a, r, 5)
		at += widths[i] + pad
	}
	return clicked, width
}

// layoutReport draws the overview, which scrolls as one page: the chart's card, the four cards, All metrics,
// Performance analysis and Trades analysis.
func (s *Shell) layoutReport(gtx layout.Context, run *strategyRun) {
	t := &s.tester
	if len(t.lines) == 0 {
		s.tlEmpty(gtx)
		return
	}
	t.equity.show(s, run, t.hold.Value, t.curve)
	height := s.reportPage(gtx, run, 0, false)
	t.page.Layout(gtx, s.th, height, func(pgtx layout.Context, top int) {
		pgtx.Constraints.Max = image.Pt(gtx.Constraints.Max.X, gtx.Constraints.Max.Y)
		s.reportPage(pgtx, run, top, true)
	})
}

// tlEmpty says in the body's middle that the run has no trades, as TradingView does in place of the report
// and of the list.
func (s *Shell) tlEmpty(gtx layout.Context) {
	p := tlPen{s, gtx}
	size := gtx.Constraints.Max
	width := min(p.dp(600), max(0, size.X-2*p.dp(tlSide)))
	lgtx := gtx
	lgtx.Constraints = layout.Constraints{Max: image.Pt(width, size.Y)}
	m := op.Record(gtx.Ops)
	more := s.tester.empty
	if more == "" {
		more = tlNoTradesMore
	}
	d := s.th.Centred(lgtx, more, 16, font.Normal, p.dp(24), s.th.Text)
	lines := m.Stop()
	y := max(0, (size.Y-p.dp(24+12)-d.Size.Y)/2)
	p.middle(size.X/2, y, noTrades, 18, font.SemiBold, 24, s.th.Text)
	st := op.Offset(image.Pt((size.X-d.Size.X)/2, y+p.dp(24+12))).Push(gtx.Ops)
	lines.Add(gtx.Ops)
	st.Pop()
}

// reportPage is the page's height in device pixels, and draws the parts of it that are in view from top
// when draw is set.
func (s *Shell) reportPage(gtx layout.Context, run *strategyRun, top int, draw bool) int {
	t, th := &s.tester, s.th
	p := tlPen{s, gtx}
	c := s.tlColors()
	dp := p.dp
	width, view := gtx.Constraints.Max.X, gtx.Constraints.Max.Y
	left := dp(tlSide)
	inner := max(0, width-2*left)
	rad, in := dp(tlRadius), dp(tlInset)
	seen := func(y, h int) bool { return draw && y+h > top && y < top+view }
	again := func() { gtx.Execute(op.InvalidateCmd{}) }

	// The chart's card: the switch between its three curves, Buy & hold at the right, and the chart.
	y := dp(tlTop)
	if h := dp(tlChartCard); seen(y, h) {
		card := image.Rect(left, y, left+inner, y+h)
		kit.Border(gtx, card, rad, c.edge)
		if k, _ := t.curves.layout(p, card.Min.X+dp(tlTabsSide), y+dp(13), tlCurves, t.curve, false, false); k >= 0 {
			t.curve = k
			again()
		}
		hgtx := gtx
		hgtx.Constraints = layout.Constraints{Max: image.Pt(inner, dp(tlSegH))}
		m := op.Record(gtx.Ops)
		hd := t.hold.Layout(hgtx, th)
		hold := m.Stop()
		st := op.Offset(image.Pt(card.Max.X-in-hd.Size.X, y+dp(13)+(dp(tlSegH)-hd.Size.Y)/2)).Push(gtx.Ops)
		hold.Add(gtx.Ops)
		st.Pop()
		egtx := gtx
		egtx.Constraints = layout.Exact(image.Pt(max(0, inner-2*in), dp(tlChartH)))
		st = op.Offset(image.Pt(card.Min.X+in, y+dp(tlChartTop))).Push(gtx.Ops)
		cl := clip.Rect{Max: egtx.Constraints.Max}.Push(gtx.Ops)
		t.equity.Layout(egtx)
		cl.Pop()
		st.Pop()
	}
	y += dp(tlChartCard) + dp(tlGap)

	// The cards: four in a row, each a quarter of the room, or two where that is too narrow.
	gap, cardH := dp(tlGap), dp(tlCardH)
	perRow := 4
	if (inner-3*gap)/4 < dp(tlCardMin) {
		perRow = 2
	}
	for i, card := range t.cards {
		x0 := left + (inner+gap)*(i%perRow)/perRow
		x1 := left + (inner+gap)*(i%perRow+1)/perRow - gap
		r := image.Rect(x0, y+(i/perRow)*(cardH+gap), x1, y+(i/perRow)*(cardH+gap)+cardH)
		if !seen(r.Min.Y, cardH) {
			continue
		}
		kit.Border(gtx, r, rad, c.edge)
		cl := clip.Rect(r.Inset(dp(1))).Push(gtx.Ops)
		p.text(r.Min.X+dp(17), r.Min.Y+dp(tlCardLabel), card.Label, 14, font.Normal, 18, th.Text, false)
		col := c.tone(card.Tone, th.Text)
		w := p.text(r.Min.X+dp(17), r.Min.Y+dp(tlCardValue), card.Value, 16, font.Medium, 24, col, false)
		p.text(r.Min.X+dp(17)+w+dp(8), r.Min.Y+dp(tlCardValue), card.Sub, 16, font.Medium, 24, col, false)
		cl.Pop()
	}
	rows := (len(t.cards) + perRow - 1) / perRow
	y += rows*cardH + max(0, rows-1)*gap + dp(tlMoreGap)

	// All metrics: a button as wide as the page that shows and hides the table.
	if h := dp(tlMoreH); seen(y, h) {
		r := image.Rect(left, y, left+inner, y+h)
		t.more.Label, t.more.On = metricsTitle, t.metricsOpen
		if t.more.Clicked(gtx) {
			t.metricsOpen = !t.metricsOpen
			again()
		}
		col, mark := th.Text, icons.ChevronDown
		if t.metricsOpen {
			col, mark = th.Strong, icons.ChevronUp
		}
		if t.metricsOpen || t.more.Hovered() { // (P) under the pointer: the open button's fill
			kit.Fill(gtx, r, dp(8), c.track)
		}
		w := p.width(metricsTitle, 14, font.Normal)
		x := r.Min.X + dp(11) + (inner-dp(18)-w-dp(4)-dp(18))/2
		p.text(x, y+dp(8), metricsTitle, 14, font.Normal, 18, col, false)
		p.icon(mark, x+w+dp(4), y+dp(8), 18, col)
		p.area(&t.more, r, 8)
	}
	y += dp(tlMoreH)
	if t.metricsOpen {
		y += dp(tlMoreGap)
		h := dp(tlMetricsTop) + dp(tlMetricsHd) + len(t.metricRows)*dp(tlMetricsRow) + dp(tlMetricsEnd)
		if seen(y, h) {
			card := image.Rect(left, y, left+inner, y+h)
			kit.Border(gtx, card, rad, c.edge)
			p.text(card.Min.X+in, y+dp(22), tlMetricsName, 16, font.SemiBold, 24, th.Text, false)
			x0, x1 := card.Min.X+in, card.Max.X-in
			col := int(math.Round(float64(x1-x0-dp(tlMetricsDot)) * 0.233))
			right := func(k int) int { return x1 - dp(tlMetricsDot) - (2-k)*col - dp(12) }
			ry := y + dp(tlMetricsTop)
			if seen(ry, dp(tlMetricsHd)) {
				for k, name := range tlSideNames {
					p.text(right(k), ry+dp(12), name, 13, font.Normal, 16, th.Muted, true)
				}
				kit.Fill(gtx, image.Rect(x0, ry+dp(tlMetricsHd)-dp(1), x1, ry+dp(tlMetricsHd)), 0, c.edge)
			}
			ry += dp(tlMetricsHd)
			for _, r := range t.metricRows {
				if rh := dp(tlMetricsRow); seen(ry, rh) {
					cl := clip.Rect(image.Rect(x0, ry, right(0)-col+dp(24), ry+rh)).Push(gtx.Ops)
					p.text(x0, ry+dp(12), r.Label, 14, font.Normal, 18, th.Text, false)
					cl.Pop()
					for k, v := range [...]string{r.All, r.Long, r.Short} {
						p.text(right(k), ry+dp(12), v, 14, font.Normal, 18, c.tone(textTone(v), th.Text), true)
					}
					kit.Fill(gtx, image.Rect(x0, ry+rh-dp(1), x1, ry+rh), 0, c.edge)
				}
				ry += dp(tlMetricsRow)
			}
		}
		y += h
	}

	heading := func(name, sub string) {
		y += dp(tlSection)
		if seen(y, dp(tlHeadingCard)) {
			p.text(left, y, name, 20, font.SemiBold, 24, th.Text, false)
			cl := clip.Rect(image.Rect(left, y, left+inner, y+dp(tlHeadingCard))).Push(gtx.Ops)
			p.text(left, y+dp(tlHeadingSub), sub, 16, font.Normal, 24, th.Muted, false)
			cl.Pop()
		}
		y += dp(tlHeadingCard)
	}

	// Performance analysis: what each signal's, or each side's, trades won and lost, as bars about zero.
	heading(performanceTitle, tlPerformanceSub)
	bars := t.bars[0]
	if t.bySide {
		bars = t.bars[1]
	}
	if h := dp(tlBody) + len(bars)*dp(tlBarRow) + dp(tlBarRule) + dp(tlInset); len(bars) > 0 {
		if seen(y, h) {
			card := image.Rect(left, y, left+inner, y+h)
			kit.Border(gtx, card, rad, c.edge)
			t.perfTab.layout(p, card.Min.X+dp(tlTabsSide), y+dp(tlTabs), []string{tlBreakdownTab}, 0, false, false)
			by := 0
			if t.bySide {
				by = 1
			}
			if k, _ := t.perfBy.layout(p, card.Max.X-dp(tlTabsSide), y+dp(tlTabs), tlByNames, by, true, true); k >= 0 {
				t.bySide = k == 1
				again()
			}
			p.text(card.Min.X+in, y+dp(tlTitle), tlProfitsTitle, 16, font.SemiBold, 24, th.Text, false)
			// The bars share a scale on which the first row's fills the room: its losses to the left of
			// zero and its gains to the right, 2 apart.
			values := make([]string, len(bars))
			widest := 0
			for i, b := range bars {
				values[i] = signedMoney(b.Net())
				if b.Profit == 0 && b.Loss == 0 {
					values[i] = money(0) // nothing traded: no sign and no colour
				}
				w := font.Normal
				if i == 0 {
					w = font.SemiBold
				}
				widest = max(widest, p.width(values[i], 13, w))
			}
			x0, x1 := card.Min.X+dp(tlBarLeft), card.Max.X-in-widest-dp(12)
			room := max(0, x1-x0-dp(2))
			per := 0.0 // px for one of the currency
			if sum := bars[0].Profit + bars[0].Loss; sum > 0 {
				per = float64(room) / sum
			}
			zero := x0 + int(math.Round(bars[0].Loss*per))
			ry := y + dp(tlBody)
			for i, b := range bars {
				size, w := unit.Sp(13), font.Normal
				if i == 0 {
					size, w = 14, font.Medium
				}
				cl := clip.Rect(image.Rect(card.Min.X+in, ry, x0-dp(8), ry+dp(tlBarRow))).Push(gtx.Ops)
				p.text(card.Min.X+in, ry+dp(9), b.Label, size, w, 18, th.Text, false)
				cl.Pop()
				by, bh := ry+dp(14), dp(tlBarH)
				net := b.Net()
				if lw := int(math.Round(b.Loss * per)); lw > 0 {
					kit.Fill(gtx, image.Rect(zero-lw, by, zero, by+bh), dp(4), c.lossDeep)
					kit.Fill(gtx, image.Rect(zero-lw/2, by, zero, by+bh), 0, c.lossDeep)
					if nw := min(lw, int(math.Round(-net*per))); net < 0 && nw > 0 {
						if nw == lw {
							kit.Fill(gtx, image.Rect(zero-nw, by, zero, by+bh), dp(4), th.Down)
							nw /= 2
						}
						kit.Fill(gtx, image.Rect(zero-nw, by, zero, by+bh), 0, th.Down)
					}
				}
				if pw := int(math.Round(b.Profit * per)); pw > 0 {
					z := zero + dp(2)
					kit.Fill(gtx, image.Rect(z, by, z+pw, by+bh), dp(4), c.gainDeep)
					kit.Fill(gtx, image.Rect(z, by, z+pw-pw/2, by+bh), 0, c.gainDeep)
					if nw := min(pw, int(math.Round(net*per))); net > 0 && nw > 0 {
						if nw == pw {
							kit.Fill(gtx, image.Rect(z, by, z+nw, by+bh), dp(4), th.Up)
							nw -= nw / 2
						}
						kit.Fill(gtx, image.Rect(z, by, z+nw, by+bh), 0, th.Up)
					}
				}
				vw := font.Normal
				if i == 0 {
					vw = font.SemiBold
				}
				p.text(card.Max.X-in, ry+dp(9), values[i], 13, vw, 18, c.tone(textTone(values[i]), th.Text), true)
				ry += dp(tlBarRow)
				if i == 0 {
					kit.Fill(gtx, image.Rect(card.Min.X+dp(33), ry+dp(4), card.Max.X-dp(33), ry+dp(5)), 0, c.edge)
					ry += dp(tlBarRule)
				}
			}
		}
		y += h
	}

	// Trades analysis: the closed trades' returns in columns, and the share that won as a ring.
	heading(analysisTitle, tlAnalysisSub)
	if h := dp(tlDistCard); seen(y, h) {
		card := image.Rect(left, y, left+inner, y+h)
		kit.Border(gtx, card, rad, c.edge)
		t.distTab.layout(p, card.Min.X+dp(tlTabsSide), y+dp(tlTabs), []string{tlDistTab}, 0, false, false)
		if k, _ := t.distSides.layout(p, card.Max.X-dp(tlTabsSide), y+dp(tlTabs), tlSideNames, t.distSide, true, true); k >= 0 {
			t.distSide = k
			again()
		}
		p.text(card.Min.X+in, y+dp(tlTitle), tlDistTitle, 16, font.SemiBold, 24, th.Text, false)
		s.tlDistribution(p, c, card, &t.dist[t.distSide])
	}
	y += dp(tlDistCard)

	// The run's bars, costs and fills, which TradingView's page hasn't.
	y += dp(tlGap)
	if h := dp(18); seen(y, h) {
		note := run.Result.Stats.FeesAndSlippage
		if f := run.Result.Stats.Fills; f != "" {
			note += " · " + f
		}
		note = strconv.Itoa(len(run.Bars)) + " bars · " + note
		if run.Note != "" {
			note += " · " + run.Note
		}
		if u := backtest.UnfilledNote(run.Result.Stats.Unfilled, len(run.Result.Trades) > 0 || run.Result.Open != nil, backtest.PointValueOf(run.Symbol)); u != "" {
			note += " · " + u
		}
		ngtx := gtx
		ngtx.Constraints.Max.X = inner
		s.textAt(ngtx, left, y, h, note, kit.Small, th.Muted, false)
	}
	return y + dp(18) + dp(tlBottom)
}

// tlPct is a return on the distribution's scale: two decimals and a per cent.
func tlPct(v float64) string {
	if math.IsNaN(v) {
		return noValue
	}
	return money(v) + "%"
}

// tlDistribution draws what the Trades analysis card holds under its title: the columns with their scales
// and the averages' lines at the left, and the ring with its rows at the right.
func (s *Shell) tlDistribution(p tlPen, c tlPalette, card image.Rectangle, d *tlDist) {
	th, gtx, dp := s.th, p.gtx, p.dp
	in := dp(tlInset)
	x0, y0 := card.Min.X+in, card.Min.Y+dp(tlBody)
	room := max(dp(120), card.Dx()-2*in-dp(tlDonutBlock)-dp(tlDonutGap)) // the columns, their counts and the legend
	pitch := min(dp(tlPitch), max(3, (room-dp(tlScaleW)-dp(2))/tlBins))
	plot := dp(2) + tlBins*pitch
	base, high := y0+dp(tlPlotTop)+dp(tlPlotH), dp(tlPlotH)

	// The counts' lines and labels.
	grid := theme.InBrowser(th.Grid, th.Bg)
	for n := 0; n <= d.Top; n += d.Tick {
		ly := base - high*n/d.Top
		if n == 0 {
			kit.Fill(gtx, image.Rect(x0, ly-dp(1), x0+plot, ly), 0, th.Muted)
		} else {
			p.dots(x0, ly-dp(1), plot, dp(1), dp(3), dp(1), false, grid)
		}
		p.text(x0+plot+dp(tlScaleW), ly-dp(7), strconv.Itoa(n), 11, font.Normal, 14, th.Text, true)
	}
	zero := x0 + dp(2) + tlBins/2*pitch
	p.dots(zero-dp(1), y0+dp(tlPlotTop), high, dp(1), dp(3), dp(1), true, grid)
	// The columns: losses left of zero and gains right of it, the first and the last with what is beyond.
	for i, n := range d.Bins {
		if n == 0 {
			continue
		}
		col := c.binGain
		switch {
		case i == 0:
			col = c.binFar
		case i < tlBins/2:
			col = c.binLoss
		}
		h := max(dp(2), high*n/d.Top)
		x := x0 + dp(2) + i*pitch
		r := image.Rect(x, base-h, x+max(1, pitch-dp(4)), base-dp(1))
		kit.Fill(gtx, r, dp(2), col)
		kit.Fill(gtx, image.Rect(r.Min.X, r.Min.Y+r.Dy()/2, r.Max.X, r.Max.Y), 0, col)
		// The trades that broke even are in the first column right of zero, at its foot in their own colour,
		// which is the ring's (P: TradingView's column with one wasn't seen).
		if i == tlBins/2 && d.Flat > 0 {
			fh := max(dp(2), high*d.Flat/d.Top)
			if d.Flat == n {
				kit.Fill(gtx, r, dp(2), c.even)
			}
			kit.Fill(gtx, image.Rect(r.Min.X, max(r.Min.Y+min(dp(2), r.Dy()/2), base-fh), r.Max.X, r.Max.Y), 0, c.even)
		}
	}
	// The averages' lines, and the returns under every fifth column's edge.
	for _, a := range [...]struct {
		v   float64
		col color.NRGBA
	}{{d.AvgLoss, c.avgLoss}, {d.AvgWin, c.avgWin}} {
		if !math.IsNaN(a.v) {
			x := zero + int(math.Round(a.v/d.Step*float64(pitch)))
			x = min(max(x, x0), x0+plot-dp(2))
			p.dots(x-dp(1), y0+dp(tlPlotTop), high, dp(6), dp(4), dp(2), true, a.col)
		}
	}
	for k := -2; k <= 2; k++ {
		p.middle(zero+k*5*pitch, y0+dp(236), tlPct(float64(k*5)*d.Step), 11, font.Normal, 14, th.Text)
	}
	// The legend, in the middle under the columns.
	type item struct {
		name, value string
		col         color.NRGBA
		dash        bool
	}
	items := []item{{"Loss", "", c.binLoss, false}, {"Profit", "", c.binGain, false},
		{"Average loss", tlPct(d.AvgLoss), c.avgLoss, true}, {"Average profit", tlPct(d.AvgWin), c.avgWin, true}}
	total := 0
	for i, it := range items {
		w := dp(8) + dp(8) + p.width(it.name, 12, font.Normal)
		if it.dash {
			w += dp(4)
		}
		if it.value != "" {
			w += dp(8) + p.width(it.value, 12, font.SemiBold)
		}
		if i > 0 {
			w += dp(16)
		}
		total += w
	}
	x, ly := x0+(plot+dp(tlScaleW)-total)/2, y0+dp(269)
	for i, it := range items {
		if i > 0 {
			x += dp(16)
		}
		if it.dash {
			p.dots(x, ly+dp(7), dp(12), dp(3), dp(2), dp(2), false, it.col)
			x += dp(12) + dp(8)
		} else {
			kit.Fill(gtx, image.Rect(x, ly+dp(4), x+dp(8), ly+dp(12)), dp(4), it.col)
			x += dp(8) + dp(8)
		}
		x += p.text(x, ly, it.name, 12, font.Normal, 16, th.Muted, false)
		if it.value != "" {
			x += dp(8) + p.text(x+dp(8), ly, it.value, 12, font.SemiBold, 16, th.Text, false)
		}
	}

	// The ring: winners from the top clockwise, then the trades that broke even, then the losers.
	bx := card.Max.X - in - dp(tlDonutBlock)
	size := float32(dp(tlDonut))
	centre := f32.Pt(float32(bx)+float32(dp(tlDonutBlock))/2, float32(card.Min.Y+dp(121))+size/2)
	all := d.Won + d.Even + d.Lost
	if all == 0 {
		tlArc(gtx.Ops, centre, size/2-float32(dp(tlDonutWidth)), size/2, 0, 1, c.track)
	} else {
		a, b := float64(d.Won)/float64(all), float64(d.Won+d.Even)/float64(all)
		tlArc(gtx.Ops, centre, size/2-float32(dp(tlDonutWidth)), size/2, 0, a, c.binGain)
		tlArc(gtx.Ops, centre, size/2-float32(dp(tlDonutWidth)), size/2, a, b, c.even)
		tlArc(gtx.Ops, centre, size/2-float32(dp(tlDonutWidth)), size/2, b, 1, c.binLoss)
	}
	share := func(n int) string {
		if all == 0 {
			return noValue
		}
		return backtest.ToFixed(float64(n)/float64(all)*100, 2) + "%"
	}
	cx, cy := int(centre.X), card.Min.Y+dp(121)
	p.middle(cx, cy+dp(69), tlWinRate, 14, font.Medium, 18, th.Text)
	p.middle(cx, cy+dp(87), share(d.Won), 18, font.SemiBold, 24, c.gain)
	for i, row := range [...]struct {
		name string
		n    int
		col  color.NRGBA
	}{{"Winning", d.Won, c.binGain}, {"Losing", d.Lost, c.binLoss}, {"Breakevens", d.Even, c.even}} {
		ry := card.Min.Y + dp(tlLegendTop) + i*dp(tlLegendPitch)
		kit.Fill(gtx, image.Rect(bx, ry+dp(5), bx+dp(8), ry+dp(13)), dp(4), row.col)
		p.text(bx+dp(16), ry, row.name, 14, font.Normal, 18, th.Text, false)
		count := strconv.Itoa(row.n) + " trades"
		if row.n == 1 {
			count = "1 trade"
		}
		p.text(bx+dp(220), ry, count, 14, font.Normal, 18, th.Text, true)
		p.text(bx+dp(tlDonutBlock), ry, share(row.n), 14, font.Normal, 18, th.Text, true)
	}
}

// tlListCols is where the list's columns are, in px from the body's left edge: the first four from the left,
// the last three by their right edges.
type tlListCols struct {
	left, right               int
	status, entry, exit       int
	size, pnl, pct, pctHeader int
}

// tlColumns places the list's columns in a body width px wide. Where the body is as wide as TradingView's
// they are where it has them; in a narrower one the last three are closer together (P).
func (s *Shell) tlColumns(p tlPen, width int, intraday bool) tlListCols {
	dp := p.dp
	c := tlListCols{left: dp(tlListSide), right: width - dp(tlListSide)}
	c.status = c.left + dp(134)
	c.entry = c.left + dp(220)
	c.exit = c.entry + dp(114)
	if intraday {
		c.exit = c.entry + dp(150) // (P) a time of day after the date
	}
	c.pct, c.pctHeader, c.pnl, c.size = c.right, c.right-dp(36), c.right-dp(160), c.right-dp(284)
	if c.right-c.left < dp(960) {
		c.pctHeader, c.pnl, c.size = c.right, c.right-dp(110), c.right-dp(214)
	}
	return c
}

// tlGroupHeight is how high a trade's row is with shown of its orders under it, in dp.
func tlGroupHeight(shown int) int {
	if shown == 0 {
		return tlTradeRow
	}
	return tlTradeRow + 2 + tlOrdersHead + shown*tlOrderRow + tlOrdersEnd + tlOrdersGap
}

// layoutTrades draws the list of trades: the columns' titles, then a row for each trade, the newest first,
// with its orders in a table under it while it is expanded.
func (s *Shell) layoutTrades(gtx layout.Context) {
	t, th := &s.tester, s.th
	if len(t.lines) == 0 {
		s.tlEmpty(gtx)
		return
	}
	p := tlPen{s, gtx}
	c := s.tlColors()
	dp := p.dp
	size := gtx.Constraints.Max
	intraday := t.rowsFor != nil && tlDate(t.rowsFor.Tf) != tlDate("1D")
	cols := s.tlColumns(p, size.X, intraday)
	t.cols = cols

	// The titles.
	head := dp(tlListHead)
	for i, title := range tradeColumns {
		switch x := [...]int{cols.left, cols.status, cols.entry, cols.exit, cols.size, cols.pnl, cols.pctHeader}[i]; {
		case i >= 4:
			p.text(x, dp(16), title, 14, font.Normal, 16, c.faint, true)
		default:
			p.text(x, dp(16), title, 14, font.Normal, 16, c.faint, false)
		}
	}
	kit.Fill(gtx, image.Rect(cols.left, head-dp(1), cols.right, head), 0, c.edge)

	// The rows.
	height := 0
	for i := 0; i < len(t.flat); {
		n := 1
		for i+n < len(t.flat) && t.flat[i+n].line == t.flat[i].line {
			n++
		}
		height += dp(float32(tlGroupHeight(n - 1)))
		i += n
	}
	clicked := -1
	body := image.Rect(0, head, size.X, size.Y)
	if body.Dy() <= 0 {
		return
	}
	st := op.Offset(body.Min).Push(gtx.Ops)
	lgtx := gtx
	lgtx.Constraints = layout.Exact(body.Size())
	t.list.Layout(lgtx, th, height, func(gtx layout.Context, top int) {
		p := tlPen{s, gtx}
		view := body.Dy()
		y := 0
		for i := 0; i < len(t.flat); {
			n := 1
			for i+n < len(t.flat) && t.flat[i+n].line == t.flat[i].line {
				n++
			}
			h := dp(float32(tlGroupHeight(n - 1)))
			if y+h > top && y < top+view {
				if k := s.tlTrade(p, c, cols, y, i, n-1); k >= 0 {
					clicked = k
				}
			}
			y += h
			i += n
		}
	})
	st.Pop()
	if clicked >= 0 {
		s.tradeClicked(clicked)
		gtx.Execute(op.InvalidateCmd{})
	}
}

// tlRowArea is the click area of the list's row at, made when it is first drawn.
func (t *testerTab) tlRowArea(at tradeAt) *kit.Area {
	if t.rowAreas == nil {
		t.rowAreas = map[tradeAt]*kit.Area{}
	}
	a := t.rowAreas[at]
	if a == nil {
		a = &kit.Area{}
		t.rowAreas[at] = a
	}
	return a
}

// tlTrade draws the trade at row i of the list's rows with its top at y, and shown of its orders in a table
// under it. It returns the row that was clicked, -1 without one.
func (s *Shell) tlTrade(p tlPen, c tlPalette, cols tlListCols, y, i, shown int) (clicked int) {
	t, th, gtx, dp := &s.tester, s.th, p.gtx, p.dp
	at := t.flat[i]
	l := &t.lines[at.line]
	clicked = -1
	rowH := dp(tlTradeRow)
	row := image.Rect(cols.left, y, cols.right, y+rowH)
	a := t.tlRowArea(at)
	a.Label = "Trade " + l.Cells[0]
	if a.Clicked(gtx) {
		clicked = i
	}
	// Behind it: the fill of a trade whose orders show, or of the row under the pointer.
	wide := image.Rect(row.Min.X-dp(8), y, row.Max.X+dp(8), y+dp(float32(tlGroupHeight(shown))))
	under := th.Bg
	switch {
	case shown > 0:
		under = c.group
		kit.Fill(gtx, wide, dp(8), under)
	case a.Hovered():
		under = th.Hover
		kit.Fill(gtx, image.Rect(wide.Min.X, y, wide.Max.X, y+rowH), dp(8), under)
	default:
		kit.Fill(gtx, image.Rect(row.Min.X, row.Max.Y-dp(1), row.Max.X, row.Max.Y), 0, c.edge)
	}
	// The mark that says whether the orders show, the number and the side's arrow.
	mark := icons.ChevronRight
	if shown > 0 {
		mark = icons.ChevronDown
	}
	p.icon(mark, row.Min.X+dp(6), y+dp(11), 18, th.Muted)
	w := p.text(row.Min.X+dp(30), y+dp(10), l.Cells[0], 14, font.Normal, 20, th.Text, false)
	arrow := c.short
	if l.Long {
		arrow = c.long
	}
	p.arrow(row.Min.X+dp(30)+w+dp(5), y+dp(11), l.Long, arrow)
	// The status in capitals on a tint of its colour.
	tint, ink := color.NRGBA{R: 242, G: 54, B: 69, A: 51}, c.loss
	switch l.Cells[1] {
	case statusWin:
		tint, ink = color.NRGBA{R: 34, G: 171, B: 103, A: 51}, c.gain
	case statusOpen:
		tint, ink = color.NRGBA{R: th.Text.R, G: th.Text.G, B: th.Text.B, A: 51}, th.Text
	}
	// Its letters are 0.55 apart, which the text's shaper doesn't do: each is written on its own.
	xf := float64(cols.status + dp(6))
	m := op.Record(gtx.Ops)
	for _, r := range l.Cells[1] {
		xf += float64(p.text(int(math.Round(xf)), y+dp(13), string(tlUpper(r)), 11, font.SemiBold, 14, ink, false)) + 0.55*float64(gtx.Metric.PxPerDp)
	}
	word := m.Stop()
	kit.Fill(gtx, image.Rect(cols.status, y+dp(10), int(math.Round(xf))+dp(6), y+dp(30)), dp(4), theme.InBrowser(tint, under))
	word.Add(gtx.Ops)
	// The dates, the size over the entry's value, and the PnL in money and per cent.
	p.text(cols.entry, y+dp(10), l.Cells[2], 14, font.Normal, 20, th.Text, false)
	exit := th.Text
	if l.Open {
		exit = c.faint
	}
	p.text(cols.exit, y+dp(10), l.Cells[3], 14, font.Normal, 20, exit, false)
	p.text(cols.size, y+dp(10), l.Cells[4], 14, font.Normal, 20, th.Text, true)
	p.text(cols.size, y+dp(32), l.Value, 14, font.Normal, 20, th.Text, true)
	tone := c.tone(textTone(l.Cells[5]), th.Text)
	p.text(cols.pnl, y+dp(10), l.Cells[5], 14, font.SemiBold, 20, tone, true)
	p.text(cols.pct, y+dp(10), l.Cells[6], 14, font.Normal, 20, tone, true)
	p.area(a, row, 8)
	if shown == 0 {
		return clicked
	}

	// Its orders: a table in a box of its own, the newest first.
	box := image.Rect(row.Min.X, row.Max.Y, row.Max.X, row.Max.Y+dp(float32(2+tlOrdersHead+shown*tlOrderRow+tlOrdersEnd)))
	kit.Fill(gtx, box, dp(tlRadius), th.Bg)
	kit.Border(gtx, box, dp(tlRadius), th.Border)
	when := 0
	for k := 0; k < shown; k++ {
		when = max(when, p.width(l.Orders[t.flat[i+1+k].order].When, 14, font.Normal))
	}
	xs := tlOrderCols(p, box, cols.entry-cols.left, when)
	oy := box.Min.Y + dp(1)
	for k, title := range tlOrderColumns {
		p.text(xs[k], oy+dp(16), title, 14, font.Normal, 16, c.faint, k >= 4)
	}
	oy += dp(tlOrdersHead)
	for k := 0; k < shown; k++ {
		o := l.Orders[t.flat[i+1+k].order]
		oa := t.tlRowArea(t.flat[i+1+k])
		oa.Label = "Order " + l.Cells[0] + " " + o.Side
		if oa.Clicked(gtx) {
			clicked = i + 1 + k
		}
		r := image.Rect(box.Min.X+dp(1), oy, box.Max.X-dp(1), oy+dp(tlOrderRow))
		if oa.Hovered() {
			kit.Fill(gtx, r, 0, th.Hover) // (P) an order under the pointer
		}
		kit.Fill(gtx, image.Rect(box.Min.X+dp(20), oy, box.Max.X-dp(20), oy+dp(1)), 0, c.edge)
		for j, v := range [...]string{o.Side, o.When, o.Signal, o.Qty, o.Price, o.Size, o.PnL} {
			col := th.Text
			if j == 6 {
				col = c.tone(textTone(v), th.Text)
			}
			p.text(xs[j], oy+dp(8), v, 14, font.Normal, 20, col, j >= 4)
		}
		p.area(oa, r, 0)
		oy += dp(tlOrderRow)
	}
	return clicked
}

// tlOrderCols is where the columns of a trade's orders are in box: the first four by their left edges, the
// last three by their right ones. TradingView's table is 1,152 wide whatever its box, and scrolls sideways
// in a narrower one. In a box that wide the columns are where it has them. In a narrower one (P) the date is
// still under the list's entry date, date px from the box's edge, the last three are 104 apart at the box's
// right, and the signal and the quantity share what is between, the signal at least 16 after the widest date,
// which is when px wide.
func tlOrderCols(p tlPen, box image.Rectangle, date, when int) [7]int {
	dp := p.dp
	x := box.Min.X
	if box.Dx() >= dp(1152) {
		return [...]int{x + dp(20), x + dp(220), x + dp(396), x + dp(540), x + dp(860), x + dp(988), x + dp(1132)}
	}
	right := box.Max.X - dp(20)
	price := right - 2*dp(104)
	room := max(0, price-dp(80)-(x+date))
	signal := x + date + min(dp(176), max(room*47/100, when+dp(16)))
	return [...]int{x + dp(20), x + date, signal, signal + min(dp(144), room*25/100), price, right - dp(104), right}
}

// tlUpper is r in capitals.
func tlUpper(r rune) rune {
	if r >= 'a' && r <= 'z' {
		return r - 'a' + 'A'
	}
	return r
}
