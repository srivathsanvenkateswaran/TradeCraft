package shell

import (
	"cmp"
	"image"
	"image/color"
	"math"
	"slices"
	"strconv"
	"strings"
	"time"

	"gioui.org/io/key"
	"gioui.org/layout"
	"gioui.org/op"

	"tradecraft/internal/desktop/chart"
	"tradecraft/internal/desktop/chart/scale"
	"tradecraft/internal/desktop/icons"
	"tradecraft/internal/desktop/indicators"
	"tradecraft/internal/desktop/kit"
	"tradecraft/internal/series"
)

// The data window is the page's second tab (measurements 32.3 and 49.10): the date of a bar, and under a head
// for each source what the legend shows at that bar (Chart.ValuesAt): the symbol's prices, change, volume and
// the day's change, a compare's value, the volume's, each study's outputs, the price pane's before an
// indicator pane's. The bar is the one under the active chart's crosshair, which a synced crosshair stands in
// for while the pointer is on another chart of the layout, and the last bar when there is neither, in a
// replay the bar at the cut.
//
// Reading the values builds nothing of the chart: they are the legend's own texts, the bar's volume and the
// quote the title has.
//
// What TradingView has and this doesn't: a head's Hide data button.

// dataWindowKeys opens the data window: ⌥D (measurements 12, 32.15).
var dataWindowKeys = kit.Shortcut{Mods: key.ModAlt, Key: "D"}

// The window's lengths in dp, tradingview.com's signed in (49.10): the date's row 30 high and the others 26,
// with 14 sp text in their middle; 10 under the last row of a part; then a line of 1 from edge to edge and a
// source's head, 49 with the line, whose icon (in a box of 28) and title have their middle 26 under the
// line. The names are 16 in and the title 52, and the values end 16 before the right edge.
const (
	dataWinXRow     = 26
	dataWinXDate    = 30
	dataWinXEnd     = 10 // under a part's last row
	dataWinXHead    = 49
	dataWinXHeadMid = 26 // from the line to the middle of the title
	dataWinXPad     = 16
	dataWinXIconBox = 28
	dataWinXIcon    = 18
	dataWinXTitle   = 52
	dataWinXGap     = 8 // between a name and its value (P)
)

// windowRow is a row of the window: a source's head, or a name and its value.
type windowRow struct {
	head        bool
	name, value string
	col         color.NRGBA // the value's
	icon        *icons.Icon // a head's
	// date is the window's first row, which is higher, and last a row that ends a part, with room under it.
	date, last bool
}

// dataWindow is the data window's state.
type dataWindow struct {
	rows []windowRow
	at   int64 // the bar the rows are of
	has  bool  // whether there was one
	list layout.List
	// shownAt is the bar of the rows the last frame drew, for the frame after a pointer's move that the
	// panel was drawn before (dataWindowFrame).
	shownAt  int64
	shownHas bool
}

func init() {
	addPageAlt("D") // a page takes ⌥D from the browser, whose address bar it is on Windows
	addShellInit("datawindow", func(s *Shell) {
		s.addBinding(binding{Name: "D", Mods: key.ModAlt, Web: true, Do: func() { s.openObjectTree(1) }})
	})
	// The panel may be drawn before the chart has the frame's crosshair: a frame whose chart ends on
	// another bar than the window drew asks for one more.
	onSlotFrame(func(s *Shell, sl *slot, gtx layout.Context, late bool) {
		if !late || sl != s.cur() || !s.treeShown() {
			return
		}
		dw := &s.toolsOf().tree.dw
		if s.toolsOf().tree.tab != 1 {
			return
		}
		if at, ok := dataBar(sl.chart); ok != dw.shownHas || at != dw.shownAt {
			gtx.Execute(op.InvalidateCmd{})
		}
	})
}

// dataBar is the bar the window shows for a chart: the crosshair's, the chart's own or a synced one, else the
// last one.
func dataBar(c *chart.Chart) (int64, bool) {
	if t, ok := c.BarTime(); ok && len(c.ValuesAt(t)) > 0 {
		return t, true
	}
	return c.LastBarTime()
}

// dataTitle is the series' head: the symbol, the interval and the exchange (32.3 and 49.2: "AAPL · 1D ·
// NASDAQ"). The interval has its number, "1D" where the legend has "D".
func dataTitle(sym, tf string) string {
	if t, err := series.ParseTf(tf); err == nil {
		tf = strconv.FormatInt(t.N, 10) + t.Unit
	}
	title := ticker(sym) + " · " + tf
	if exch, _, ok := strings.Cut(sym, ":"); ok && !strings.HasPrefix(sym, "SPREAD:") {
		title += " · " + exch
	}
	return title
}

// awdBarAt is the chart's bar that opened at t, and its place among the bars.
func awdBarAt(d *chart.Data, t int64) (int, bool) {
	i, ok := slices.BinarySearchFunc(d.Bars, t, func(b series.Candle, t int64) int { return cmp.Compare(b.Time, t) })
	return i, ok
}

// awdDayChange is the symbol's change on its last trading day, as tradingview.com's "Last day change"
// (49.2), whatever bar the window shows: the quote's that the title and the watchlist have, and without one
// on a daily chart the last bar's from the close before it, which is all a replay has. ok is false when
// neither says.
func (s *Shell) awdDayChange() (text string, col color.NRGBA, ok bool) {
	c, th := s.chart, s.th
	conv := scale.Conv{Fixed: true, Decimals: c.Decimals()}
	prev, cur := math.NaN(), math.NaN()
	if !s.replaying(s.slot) {
		// The quote the title has (quoteForTitle): the watchlist's while the panel has a row of the symbol,
		// and otherwise the one that is asked for the title.
		sym := s.shown.Symbol
		q := s.titleQuote.quotes[sym]
		if s.watchShown() && slices.Contains(s.watchlist.syms, sym) {
			q = s.watchlist.quotes[sym]
		}
		if q != nil && !math.IsNaN(q.change) && q.price != 0 {
			prev, cur = q.price-q.change, q.price
		}
	}
	if t, err := series.ParseTf(s.shown.TF); math.IsNaN(prev) && err == nil && t.N == 1 && t.Unit == "D" {
		d := c.Data()
		if last, has := c.LastBarTime(); has {
			if i, found := awdBarAt(d, last); found && i > 0 {
				prev, cur = d.Bars[i-1].Close, d.Bars[i].Close
			}
		}
	}
	if text = conv.FormatChange(prev, cur); text == "" {
		return "", col, false
	}
	col = th.Text
	switch {
	case cur > prev:
		col = th.Up
	case cur < prev:
		col = th.Down
	}
	return text, col, true
}

// dataRows is the window's rows for the chart the shell works on, at its bar.
func (s *Shell) dataRows(rows []windowRow) ([]windowRow, int64, bool) {
	c := s.chart
	at, ok := dataBar(c)
	if !ok {
		return rows, 0, false
	}
	d := c.Data()
	shown := time.Unix(at+d.Shift, 0).UTC()
	rows = append(rows, windowRow{name: "Date", value: shown.Format("Mon 02 Jan '06"), col: s.th.Text, date: true})
	if series.IsIntraday(s.shown.TF) {
		rows = append(rows, windowRow{name: "Time", value: shown.Format("15:04"), col: s.th.Text})
	}
	source, first, short := "", true, ""
	values := c.ValuesAt(at)
	lib, specs := s.settingsLib(), indicators.SpecsOf(s.shown.Indicators)
	// The series' part ends with the bar's volume and the day's change, as tradingview.com's (49.2).
	var barCol color.NRGBA
	hasVol, ownDone := false, false
	endOwn := func() {
		if ownDone {
			return
		}
		ownDone = true
		if i, found := awdBarAt(d, at); found && !hasVol && d.Bars[i].Volume > 0 {
			rows = append(rows, windowRow{name: "Vol", value: scale.FormatVolume(d.Bars[i].Volume), col: barCol})
		}
		if text, col, ok := s.awdDayChange(); ok {
			rows = append(rows, windowRow{name: "Last day change", value: text, col: col})
		}
	}
	for i, v := range values {
		if first || v.Source != source {
			if !first && source == "" {
				endOwn()
			}
			source, first, short = v.Source, false, ""
			head := windowRow{head: true}
			switch {
			case v.Source == "":
				head.name, head.icon = dataTitle(s.shown.Symbol, s.shown.TF), icons.TypeCandles
			case v.Source == "volume":
				head.name, head.icon = "Vol", icons.Indicators
			default:
				head.name, head.icon = ticker(v.Source), icons.Compare
				for _, st := range c.Studies() {
					if st.ID == v.Source {
						head.name, head.icon = strings.TrimSpace(st.Name+" "+st.Args), icons.Indicators
						// TradingView's form, "RSI (14, close)", for a study of the library.
						if k := slices.IndexFunc(specs, func(sp indicators.Spec) bool { return sp.UID == st.ID }); k >= 0 {
							if title := indicators.WindowTitle(lib, specs[k], specs, s.shown.TF); title != "" {
								head.name = title
							}
						}
						// A study of one plot is named by itself, "EMA", as the export's column is: the plot's own
						// name is the study's long one. One of several plots that alone has a value here keeps
						// its own name ("Basis").
						if s.onePlot(st) && (i+1 == len(values) || values[i+1].Source != v.Source) {
							short = st.Name
						}
					}
				}
			}
			rows[len(rows)-1].last = true
			rows = append(rows, head)
		}
		name := v.Name
		switch {
		case v.Source == "volume":
			name = "Volume"
		case v.Source != "" && name == ticker(v.Source):
			name = "Close" // a compare's own value
		case short != "":
			name = short
		}
		if v.Source == "" {
			hasVol = hasVol || name == "Vol"
			if name == "Close" {
				barCol = v.Color
			}
		}
		rows = append(rows, windowRow{name: name, value: v.Value, col: v.Color})
	}
	if source == "" && !first {
		endOwn()
	}
	rows[len(rows)-1].last = true
	return rows, at, true
}

// onePlot is whether st's indicator has one plot by its definition, or, for one without a definition the
// shell knows, whether st has one series.
func (s *Shell) onePlot(st chart.Study) bool {
	for _, in := range s.shown.Indicators {
		if in.UID == nil || *in.UID != st.ID || in.ID == nil {
			continue
		}
		if d, ok := s.indicatorDef(*in.ID); ok {
			return len(d.Outputs) == 1
		}
	}
	return len(st.Series) == 1
}

// layoutDataWindow draws the data window for the chart the shell works on, in the constraints' Max.
func (s *Shell) layoutDataWindow(gtx layout.Context) {
	dw, th, dp := &s.toolsOf().tree.dw, s.th, gtx.Dp
	dw.rows, dw.at, dw.has = s.dataRows(dw.rows[:0])
	dw.shownAt, dw.shownHas = dw.at, dw.has
	size := gtx.Constraints.Max
	if !dw.has {
		gtx.Constraints = layout.Constraints{Max: image.Pt(max(0, size.X-2*dp(dataWinXPad)), size.Y)}
		defer op.Offset(image.Pt(dp(dataWinXPad), dp(dataWinXPad))).Push(gtx.Ops).Pop()
		th.Wrapped(gtx, "The chart has no bars yet. The values of the bar under the crosshair show here.", kit.Roomy, th.Muted)
		return
	}
	dw.list.Axis = layout.Vertical
	gtx.Constraints = layout.Exact(size)
	dw.list.Layout(gtx, len(dw.rows), func(gtx layout.Context, i int) layout.Dimensions {
		r := &dw.rows[i]
		pad := dp(dataWinXPad)
		if r.head {
			h, mid := dp(dataWinXHead), dp(dataWinXHeadMid)
			line := max(1, dp(1))
			kit.Fill(gtx, image.Rect(0, 0, size.X, line), 0, th.Hover)
			if r.icon != nil {
				in := (dp(dataWinXIconBox) - dp(dataWinXIcon)) / 2
				at := op.Offset(image.Pt(pad+in, mid-dp(dataWinXIcon)/2)).Push(gtx.Ops)
				r.icon.Draw(gtx, dataWinXIcon, th.Text)
				at.Pop()
			}
			x := dp(dataWinXTitle)
			lineH := th.Measure(gtx, "", kit.Heavy).Y
			at := op.Offset(image.Pt(x, mid-lineH/2)).Push(gtx.Ops)
			lgtx := gtx
			lgtx.Constraints = layout.Constraints{Max: image.Pt(max(0, size.X-x-pad), lineH)}
			th.Label(lgtx, r.name, kit.Heavy, th.Text)
			at.Pop()
			return layout.Dimensions{Size: image.Pt(size.X, h)}
		}
		row := dp(dataWinXRow)
		if r.date {
			row = dp(dataWinXDate)
		}
		h := row
		if r.last {
			h += dp(dataWinXEnd)
		}
		lineH := th.Measure(gtx, "", kit.Roomy).Y
		y := (row - lineH) / 2
		valueW := min(th.MeasureFigures(gtx, r.value, kit.Roomy), max(0, size.X-2*pad))
		at := op.Offset(image.Pt(size.X-pad-valueW, y)).Push(gtx.Ops)
		th.Figures(gtx, r.value, kit.Roomy, r.col, -1, r.col)
		at.Pop()
		at = op.Offset(image.Pt(pad, y)).Push(gtx.Ops)
		lgtx := gtx
		lgtx.Constraints = layout.Constraints{Max: image.Pt(max(0, size.X-2*pad-valueW-dp(dataWinXGap)), lineH)}
		th.Label(lgtx, r.name, kit.Roomy, th.Text)
		at.Pop()
		return layout.Dimensions{Size: image.Pt(size.X, h)}
	})
}
