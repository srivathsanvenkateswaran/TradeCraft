package shell

import (
	"tradecraft/internal/series"
)

// Older bars for the chart on screen, as tradingview.com loads them (measurements 49.3): when the chart is
// scrolled back to its first bar, and for a strategy on a daily, weekly or monthly chart, whose Strategy
// Tester runs on the whole history there (AAPL 1D from 12 Dec 1980). Both load the chart again with more bars,
// keeping the view, until the source has no more (loadedAll) or series.MaxBars. The sources keep what they
// sent (the bar store), so a symbol's older bars are asked for once.

// histStep is the least a scroll back adds to the bars a chart asks for.
const histStep = 2000

// histDeeper loads the chart the shell works on again with n bars, in place of the bars on screen and without
// moving the view (optsKeepView).
func (s *Shell) histDeeper(n int) {
	s.load(s.shown.Symbol, s.shown.TF, n)
	s.opts.keep, s.opts.keepOn = s.asked, true
}

// histMayLoad is whether the chart the shell works on has bars that came whole from a load, and its source may
// have older ones.
func (s *Shell) histMayLoad() bool {
	d := s.chart.Data()
	return d != nil && len(d.Bars) > 0 && !s.replay.on && !s.loading && !s.loadComing() && s.loadErr == nil &&
		!s.loadedAll && s.askedBars < series.MaxBars && s.asked.symbol == s.shown.Symbol && s.asked.tf == s.shown.TF
}

// histScrollBack loads older bars when the user has scrolled the chart back to its first bar. A view that the
// app moved there (a load, a range tab) doesn't: it loaded what it needs itself.
func (s *Shell) histScrollBack() {
	m := s.chart.ViewMoves()
	if m == s.histMoves || !s.histMayLoad() {
		return // a move while a load comes is looked at once it has come
	}
	s.histMoves = m
	if s.chart.SeesFirstBar() {
		s.histDeeper(min(max(2*s.askedBars, s.askedBars+histStep), series.MaxBars))
	}
}

// histForStrategy loads the whole history of a daily, weekly or monthly chart with a strategy, once, and
// reports whether the run waits for it.
func (s *Shell) histForStrategy() bool {
	tf, err := series.ParseTf(s.asked.tf)
	if err != nil || tf.Seconds < 86400 || !s.histMayLoad() {
		return false
	}
	s.histDeeper(series.MaxBars)
	return true
}
