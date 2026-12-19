package shell

import (
	"time"

	"gioui.org/layout"

	"tradecraft/internal/backtest"
	"tradecraft/internal/desktop/chart"
	"tradecraft/internal/desktop/chart/scale"
	"tradecraft/internal/series"
)

// tlCurves is what the report's chart can show, TradingView's three: the equity, the equity less the
// initial capital, and how far the equity is under its peak so far.
var tlCurves = []string{"Equity", "Cumulative PnL", "Drawdown"}

const (
	tlEquity = iota
	tlCumulative
	tlDrawdownCurve
)

// equityChart is the report's chart: a chart of its own in area mode on one of tlCurves of the run's equity,
// one point for each bar, with the bars' buy & hold beside it as a line when the card's switch is on (not
// beside the drawdown). It takes no input. A new run gives the same chart its points; nothing is made again.
type equityChart struct {
	chart *chart.Chart
	run   *strategyRun // whose equity it shows
	hold  bool         // with the buy & hold line
	curve int          // one of tlCurves
}

// show gives the chart curve of run's equity, and the buy & hold line when hold is set.
func (e *equityChart) show(s *Shell, run *strategyRun, hold bool, curve int) {
	if e.chart == nil {
		c := chart.New(s.shaper, s.slots[0].chart.Theme)
		c.ShowVolume, c.Shortcuts = false, false
		c.LegendNoChange = true // a bar's change means nothing for an equity: the value alone, as TradingView's
		c.SetType(chart.Area)
		e.chart = c
	}
	e.chart.Theme = s.slots[0].chart.Theme
	if e.run == run && e.hold == hold && e.curve == curve {
		return
	}
	e.run, e.hold, e.curve = run, hold, curve
	if run == nil || run.Result == nil {
		e.chart.SetSeries(&chart.Data{})
		return
	}
	eq := run.Result.Equity
	start := backtest.Num(backtest.Prop(backtest.Settings(run.Strategy), "initialCapital"))
	bars := make([]series.Candle, len(eq))
	peak := 0.0
	for i, p := range eq {
		v := p.Value
		if i == 0 || v > peak {
			peak = v
		}
		switch curve {
		case tlCumulative:
			v -= start
		case tlDrawdownCurve:
			v -= peak
		}
		bars[i] = series.Candle{Time: p.Time, Open: v, High: v, Low: v, Close: v}
	}
	intraday := series.IsIntraday(run.Tf)
	d := &chart.Data{Symbol: tlCurves[curve], Tf: run.Tf, Provider: run.Name, Bars: bars, Time: scale.TimeFormat{TimeVisible: intraday}}
	if !s.shown.UTC {
		d.Shift = scale.Shift(intraday, s.cfg.Now())
	}
	if hold && curve != tlDrawdownCurve && len(run.Bars) == len(eq) && len(eq) > 0 && run.Bars[0].Close != 0 {
		vals := make([]float64, len(eq))
		for i, b := range run.Bars {
			vals[i] = start * b.Close / run.Bars[0].Close
			if curve == tlCumulative {
				vals[i] -= start
			}
		}
		d.Lines = []chart.Overlay{{Label: "Buy & hold", Color: s.th.Muted, Width: 1, Values: vals}}
	}
	// No countdown under the last value: the clock is past every bar's end.
	if n := len(bars); n > 0 {
		end := time.Unix(bars[n-1].Time, 0).Add(366 * 24 * time.Hour)
		e.chart.SetClock(func() time.Time { return end })
	}
	e.chart.SetSeries(d)
	if n := len(bars); n > 1 {
		e.chart.FitTimeRange(bars[0].Time, bars[n-1].Time) // the whole run, as today's fitContent
	}
}

// Layout draws the chart in the constraints' Max, without input.
func (e *equityChart) Layout(gtx layout.Context) layout.Dimensions {
	if e.chart == nil {
		return layout.Dimensions{Size: gtx.Constraints.Max}
	}
	return e.chart.Layout(gtx.Disabled())
}
