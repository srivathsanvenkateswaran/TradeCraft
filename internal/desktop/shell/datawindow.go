package shell

import (
	"image"
	"image/color"
	"strings"
	"time"

	"gioui.org/io/key"
	"gioui.org/layout"
	"gioui.org/op"

	"tradecraft/internal/desktop/chart"
	"tradecraft/internal/desktop/icons"
	"tradecraft/internal/desktop/kit"
	"tradecraft/internal/series"
)

// The data window is the page's second tab (measurements 32.3): the date of a bar, and under a head for
// each source what the legend shows at that bar (Chart.ValuesAt): the symbol's prices, change and volume, a
// compare's value, the volume's, each study's outputs, the price pane's before an indicator pane's. The bar
// is the one under the active chart's crosshair, which a synced crosshair stands in for while the pointer is
// on another chart of the layout, and the last bar when there is neither, in a replay the bar at the cut.
//
// Reading the values builds nothing of the chart: they are the legend's own texts.
//
// What TradingView has and this doesn't: "Last day change", which needs the day's bars beside the chart's,
// and a head's Hide data button.

// dataWindowKeys opens the data window: ⌥D (measurements 12, 32.15).
var dataWindowKeys = kit.Shortcut{Mods: key.ModAlt, Key: "D"}

// The window's lengths in dp (32.3): rows 26 apart with 14 sp text, a source's head 38 high, the names 16
// in and the values ending 16 before the right edge. The head's icon and its gap are the tree's.
const (
	dataWinXRow  = 26
	dataWinXHead = 38
	dataWinXPad  = 16
	dataWinXIcon = 18
	dataWinXGap  = 8 // between a head's icon and its title, and between a name and its value (P)
)

// windowRow is a row of the window: a source's head, or a name and its value.
type windowRow struct {
	head        bool
	name, value string
	col         color.NRGBA // the value's
	icon        *icons.Icon // a head's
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

// dataTitle is the series' head: the symbol, the interval and the exchange, as the legend has them (32.3:
// "AAPL · 1D · NASDAQ").
func dataTitle(sym, tf string) string {
	title := ticker(sym) + " · " + tfLabel(tf)
	if exch, _, ok := strings.Cut(sym, ":"); ok && !strings.HasPrefix(sym, "SPREAD:") {
		title += " · " + exch
	}
	return title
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
	rows = append(rows, windowRow{name: "Date", value: shown.Format("Mon 02 Jan '06"), col: s.th.Text})
	if series.IsIntraday(s.shown.TF) {
		rows = append(rows, windowRow{name: "Time", value: shown.Format("15:04"), col: s.th.Text})
	}
	source, first, short := "", true, ""
	values := c.ValuesAt(at)
	for i, v := range values {
		if first || v.Source != source {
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
						// A study of one plot is named by itself, "EMA", as the export's column is: the plot's own
						// name is the study's long one. One of several plots that alone has a value here keeps
						// its own name ("Basis").
						if s.onePlot(st) && (i+1 == len(values) || values[i+1].Source != v.Source) {
							short = st.Name
						}
					}
				}
			}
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
		rows = append(rows, windowRow{name: name, value: v.Value, col: v.Color})
	}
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
			h := dp(dataWinXHead)
			x := pad
			if r.icon != nil {
				at := op.Offset(image.Pt(x, (h-dp(dataWinXIcon))/2)).Push(gtx.Ops)
				r.icon.Draw(gtx, dataWinXIcon, th.Text)
				at.Pop()
				x += dp(dataWinXIcon) + dp(dataWinXGap)
			}
			lineH := th.Measure(gtx, "", kit.Heavy).Y
			at := op.Offset(image.Pt(x, (h-lineH)/2)).Push(gtx.Ops)
			lgtx := gtx
			lgtx.Constraints = layout.Constraints{Max: image.Pt(max(0, size.X-x-pad), lineH)}
			th.Label(lgtx, r.name, kit.Heavy, th.Text)
			at.Pop()
			return layout.Dimensions{Size: image.Pt(size.X, h)}
		}
		h := dp(dataWinXRow)
		lineH := th.Measure(gtx, "", kit.Roomy).Y
		y := (h - lineH) / 2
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
