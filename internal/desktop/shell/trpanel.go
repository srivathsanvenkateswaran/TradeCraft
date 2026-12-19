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

	"tradecraft/internal/desktop/kit"
	"tradecraft/internal/paper"
)

// The Trading panel's Activity log and Analytics tabs, as tradingview.com's (measurements 50.3 and 51). Both
// read the engine: the log is paper.Account.ActivityLog and every figure of Analytics is
// paper.Account.Analytics, which adds up the Trade history's round trips. Nothing of money is counted here.

// The Analytics tab's lengths in dp (measured, 51).
const (
	trAnalyticsLeast unit.Dp = 560 // narrower than this the tab moves sideways
	trAnalyticsHigh  unit.Dp = 360 // lower than this it scrolls: the figures and a plot of 200
	trStatTop        unit.Dp = 12  // from the tabs to the figures' names
	trStatValueTop   unit.Dp = 23  // from a name's top to its figure's
	trHeadTop        unit.Dp = 67  // from the names' top to "Performance"
	trLegendTop      unit.Dp = 36  // from "Performance" to the legend
	trPlotTop        unit.Dp = 22  // from the legend to the plot
	trAxisW          unit.Dp = 76  // the values at the plot's right
	trCurveLead      unit.Dp = 29  // from the plot's left to the first trade
	trCurveStep      unit.Dp = 60  // from a trade to the next
	trDot            unit.Dp = 3   // a trade's dot, its radius
)

// The Analytics tab's names, TradingView's.
const (
	trProfitable   = "Profitable trades"
	trProfitFactor = "Profit factor"
	trExpectancy   = "Expectancy"
	trAverageRR    = "Average R:R"
	trPerformance  = "Performance"
	trCumulative   = "Cumulative PnL"
	trNoTrades     = "No closed trades yet"
	trNoActivity   = "Nothing to show yet. Your account activity will appear here."
)

// trAnalytics is what a panel keeps of its Analytics tab: the last frame's curve, for tests.
type trAnalytics struct {
	scroll kit.ScrollArea
	points []image.Point // the trades' dots, in px of the tab's body
	plot   image.Rectangle
}

// trLayoutActivity is the Activity log: each call of the account and what came of it, newest first.
func (s *Shell) trLayoutActivity(gtx layout.Context, t *accountTables, v accountView) {
	th := s.th
	rows := v.acct.ActivityLog()
	t.activity.Layout(gtx, th, len(rows), func(gtx layout.Context, i, c int, _ kit.RowState) layout.Dimensions {
		r := rows[i]
		if c == 0 {
			return cellText(gtx, th, s.tradeTime(r.Time), th.Text)
		}
		// A sentence that doesn't fit on a line goes on, as far as the row has room.
		g := gtx
		g.Constraints.Max.Y = gtx.Dp(tkRowHeight) - gtx.Dp(8)
		defer clip.Rect{Max: g.Constraints.Max}.Push(gtx.Ops).Pop()
		return th.Wrapped(g, r.Text, kit.Roomy, th.Text)
	})
	if len(rows) == 0 {
		s.emptyRow(gtx, trNoActivity)
	}
}

// trFigure is a ratio as the Analytics tab writes it, or a dash where there is none.
func trFigure(v float64, has bool, decimals int) string {
	if !has || math.IsNaN(v) || math.IsInf(v, 0) {
		return "—"
	}
	return strconv.FormatFloat(v, 'f', decimals, 64)
}

// trStats is the Analytics tab's four figures as it writes them: each a name, its figure, and what follows
// the figure in small ("3/7" after the percent, the currency after the expectancy).
func trStats(an paper.Analytics, currency string) [4][3]string {
	exp := "—"
	if an.Trades > 0 {
		exp = amount(round8(an.Expectancy))
	} else {
		currency = ""
	}
	return [4][3]string{
		{trProfitable, strconv.FormatFloat(an.ProfitablePct, 'f', 2, 64) + "%", strconv.Itoa(an.Profitable) + "/" + strconv.Itoa(an.Trades)},
		{trProfitFactor, trFigure(an.ProfitFactor, an.HasProfitFactor, 3), ""},
		{trExpectancy, exp, currency},
		{trAverageRR, trFigure(an.AverageRR, an.HasRR, 2), ""},
	}
}

// trNiceStep is a step for an axis of span in about n steps: 1, 2, 2.5 or 5 times a power of ten.
func trNiceStep(span float64, n int) float64 {
	if !(span > 0) || n < 1 {
		return 1
	}
	raw := span / float64(n)
	pow := math.Pow(10, math.Floor(math.Log10(raw)))
	for _, m := range []float64{1, 2, 2.5, 5, 10} {
		if m*pow >= raw {
			return m * pow
		}
	}
	return 10 * pow
}

// trAxisText is a value of the Cumulative PnL's axis with the decimals its step needs.
func trAxisText(v, step float64) string {
	dec := 0
	for d := step; dec < 4 && math.Abs(d-math.Round(d)) > 1e-9; d *= 10 {
		dec++
	}
	if math.Abs(v) < step/1e6 {
		return "0"
	}
	text := strconv.FormatFloat(v, 'f', dec, 64)
	if v < 0 {
		return "−" + text[1:]
	}
	return text
}

// trSmooth adds to p the curve through pts that keeps between its points (a monotone cubic), starting from a
// MoveTo at the first.
func trSmooth(p *clip.Path, pts []f32.Point) {
	n := len(pts)
	if n < 2 {
		return
	}
	slope := make([]float32, n-1)
	for i := 0; i < n-1; i++ {
		if dx := pts[i+1].X - pts[i].X; dx != 0 {
			slope[i] = (pts[i+1].Y - pts[i].Y) / dx
		}
	}
	tan := make([]float32, n)
	tan[0], tan[n-1] = slope[0], slope[n-2]
	for i := 1; i < n-1; i++ {
		if slope[i-1]*slope[i] > 0 {
			tan[i] = 2 * slope[i-1] * slope[i] / (slope[i-1] + slope[i]) // the harmonic mean: no overshoot
		}
	}
	for i := 0; i < n-1; i++ {
		dx := (pts[i+1].X - pts[i].X) / 3
		p.CubeTo(f32.Pt(pts[i].X+dx, pts[i].Y+tan[i]*dx), f32.Pt(pts[i+1].X-dx, pts[i+1].Y-tan[i+1]*dx), pts[i+1])
	}
}

// trLayoutAnalytics is the Analytics tab, which scrolls in a panel that is too low for it.
func (s *Shell) trLayoutAnalytics(gtx layout.Context, t *accountTables, v accountView) {
	high := max(gtx.Constraints.Max.Y, gtx.Dp(trAnalyticsHigh))
	t.analytics.scroll.Layout(gtx, s.th, high, func(gtx layout.Context, _ int) {
		gtx.Constraints.Max.Y = high
		s.trAnalyticsBody(gtx, t, v)
	})
}

// trAnalyticsBody draws the Analytics tab: the four figures, and under "Performance" the Cumulative PnL after
// each closed trade, a trade a step.
func (s *Shell) trAnalyticsBody(gtx layout.Context, t *accountTables, v accountView) {
	th, dp := s.th, gtx.Dp
	size := gtx.Constraints.Max
	pad := dp(tradingPad) + dp(8)
	an := v.acct.Analytics()
	currency := ""
	if !v.replay {
		currency = pmCurrencyOf(v.acct)
	}
	st := &t.analytics
	st.points, st.plot = st.points[:0], image.Rectangle{}

	at := func(x, y int, w layout.Widget) image.Point {
		g := gtx
		g.Constraints = layout.Constraints{Max: image.Pt(max(0, size.X-x), size.Y)}
		defer op.Offset(image.Pt(x, y)).Push(gtx.Ops).Pop()
		return w(g).Size
	}
	line := func(x, y int, text string, sp unit.Sp, weight font.Weight, height unit.Dp, col color.NRGBA) image.Point {
		return at(x, y, func(gtx layout.Context) layout.Dimensions { return th.Line(gtx, text, sp, weight, dp(height), col) })
	}

	// The four figures, a quarter of the width each.
	y := dp(trStatTop)
	col := (size.X - 2*pad) / 4
	for i, f := range trStats(an, currency) {
		x := pad + i*col
		line(x, y, f[0], 14, font.Normal, 18, th.Text)
		w := line(x, y+dp(trStatValueTop), f[1], 16, font.Medium, 24, th.Text).X
		switch {
		case f[2] == "":
		case i == 0: // "3/7", in the figure's own size
			line(x+w+dp(8), y+dp(trStatValueTop), f[2], 16, font.Medium, 24, th.Text)
		default: // the currency, small
			line(x+w+dp(3), y+dp(trStatValueTop)+dp(4), f[2], 11, font.Normal, 18, th.Text)
		}
	}
	y += dp(trHeadTop)
	line(pad, y, trPerformance, 16, font.SemiBold, 24, th.Text)
	y += dp(trLegendTop)

	// The legend: the series' dot, its name and what the trades made in all.
	dot := dp(4)
	paint.FillShape(gtx.Ops, buySellBuy, clip.Ellipse{Min: image.Pt(pad+dp(2), y+dp(9)-dot), Max: image.Pt(pad+dp(2)+2*dot, y+dp(9)+dot)}.Op(gtx.Ops))
	w := line(pad+dp(2)+2*dot+dp(6), y, trCumulative, 13, font.Normal, 18, th.Text).X
	if an.Trades > 0 {
		line(pad+dp(2)+2*dot+dp(6)+w+dp(6), y, gain(round8(an.Net)), 13, font.Normal, 18, buySellBuy)
	}
	y += dp(trPlotTop)
	if an.Waiting > 0 {
		text := strconv.Itoa(an.Waiting) + " trades wait for a rate and aren't counted"
		if an.Waiting == 1 {
			text = "1 trade waits for a rate and isn't counted"
		}
		y += line(pad, y, text, 13, font.Normal, 18, th.Muted).Y + dp(4)
	}

	plot := image.Rect(pad, y, size.X-pad-dp(trAxisW), size.Y-dp(12))
	if an.Trades == 0 {
		line(pad, y+dp(4), trNoTrades, 14, font.Normal, 18, th.Muted)
		return
	}
	if plot.Dy() < dp(40) || plot.Dx() < dp(60) {
		return
	}
	st.plot = plot

	// The axis: from the lowest sum to the highest, 0 always on it, with room over and under.
	lo, hi := 0.0, 0.0
	for _, p := range an.Curve {
		lo, hi = math.Min(lo, p.Sum), math.Max(hi, p.Sum)
	}
	if hi == lo {
		hi = lo + 1
	}
	room := (hi - lo) * 0.08
	lo, hi = lo-room, hi+room
	step := trNiceStep(hi-lo, max(2, plot.Dy()/dp(36)))
	yOf := func(v float64) float32 {
		return float32(plot.Max.Y) - float32((v-lo)/(hi-lo))*float32(plot.Dy())
	}
	px := max(1, dp(1))
	for tick := math.Ceil(lo/step) * step; tick <= hi; tick += step {
		ty := int(math.Round(float64(yOf(tick))))
		if math.Abs(tick) < step/1e6 {
			kit.Fill(gtx, image.Rect(plot.Min.X, ty, plot.Max.X, ty+px), 0, th.Muted) // the zero line is whole
		} else {
			for x := plot.Min.X; x < plot.Max.X; x += 4 * px {
				kit.Fill(gtx, image.Rect(x, ty, min(x+px, plot.Max.X), ty+px), 0, th.Border)
			}
		}
		text := trAxisText(tick, step)
		line(plot.Max.X+dp(10), ty-dp(9), text, 12, font.Normal, 18, th.Text)
	}

	// A trade a step from the left, closer when they don't fit.
	n := len(an.Curve)
	lead, stepX := float32(dp(trCurveLead)), float32(dp(trCurveStep))
	if n > 1 {
		stepX = min(stepX, (float32(plot.Dx())-lead-float32(dp(trDot)))/float32(n-1))
	}
	pts := make([]f32.Point, n)
	for i, p := range an.Curve {
		pts[i] = f32.Pt(float32(plot.Min.X)+lead+float32(i)*stepX, yOf(p.Sum))
		st.points = append(st.points, image.Pt(int(pts[i].X), int(pts[i].Y)))
	}
	area := clip.Rect(plot).Push(gtx.Ops)
	if n > 1 {
		// The area under the curve, to the plot's bottom.
		var fill clip.Path
		fill.Begin(gtx.Ops)
		fill.MoveTo(pts[0])
		trSmooth(&fill, pts)
		fill.LineTo(f32.Pt(pts[n-1].X, float32(plot.Max.Y)))
		fill.LineTo(f32.Pt(pts[0].X, float32(plot.Max.Y)))
		fill.Close()
		under := clip.Outline{Path: fill.End()}.Op().Push(gtx.Ops)
		top, bottom := buySellBuy, buySellBuy
		top.A, bottom.A = 0x80, 0x26
		paint.LinearGradientOp{Stop1: f32.Pt(0, float32(plot.Min.Y)), Color1: top, Stop2: f32.Pt(0, float32(plot.Max.Y)), Color2: bottom}.Add(gtx.Ops)
		paint.PaintOp{}.Add(gtx.Ops)
		under.Pop()
		var curve clip.Path
		curve.Begin(gtx.Ops)
		curve.MoveTo(pts[0])
		trSmooth(&curve, pts)
		paint.FillShape(gtx.Ops, buySellBuy, clip.Stroke{Path: curve.End(), Width: float32(px)}.Op())
	}
	r := dp(trDot)
	for _, p := range st.points {
		paint.FillShape(gtx.Ops, buySellBuy, clip.Ellipse{Min: p.Sub(image.Pt(r, r)), Max: p.Add(image.Pt(r, r))}.Op(gtx.Ops))
	}
	area.Pop()

	// The last sum, as a tag on the axis.
	last := an.Curve[n-1].Sum
	text := trAxisText(round8(last), 0.01)
	tw := th.LineWidth(gtx, text, 12, font.Normal)
	ty := int(math.Round(float64(yOf(last))))
	tag := image.Rect(plot.Max.X+dp(6), ty-dp(9), plot.Max.X+dp(6)+tw+dp(8), ty+dp(9))
	kit.Fill(gtx, tag, dp(2), buySellBuy)
	line(tag.Min.X+dp(4), tag.Min.Y, text, 12, font.Normal, 18, color.NRGBA{R: 255, G: 255, B: 255, A: 255})
}
