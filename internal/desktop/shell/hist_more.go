package shell

import (
	"time"

	"tradecraft/internal/series"
)

// Older bars for a daily, weekly or monthly chart on screen, as tradingview.com loads them (measurements
// 49.3): when the chart is scrolled back to its first bar, and for a strategy, whose Strategy Tester runs on
// the whole history there (AAPL 1D from 12 Dec 1980). Both load the chart again with more bars, keeping the
// view, until the source has no more (loadedAll) or series.MaxBars. The sources keep what they sent (the bar
// store), so a symbol's older bars are asked for once. Bars within the day keep to the bars a load brings, and
// replay and compare to their pages before a time (olderbars.go).
//
// A load whose source had older bars it couldn't give then (series.Chart.Short: Yahoo's days before Nasdaq's
// ten years while Yahoo failed) isn't all the history: it is asked for again histRetryAfter later, and a
// strategy's report says that it ran on less (histShortNote).

// histStep is the least a scroll back adds to the bars a chart asks for.
const histStep = 2000

// histRetryAfter is how long after a short load the older bars are asked for again.
const histRetryAfter = time.Minute

// histShortNote is under the Strategy Tester's figures when the run had less history than the source has: ours.
const histShortNote = "Older history didn't load, so this ran on less of it"

// histDeeper loads the chart the shell works on again with n bars, in place of the bars on screen and without
// moving the view (optsKeepView).
func (s *Shell) histDeeper(n int) {
	s.load(s.shown.Symbol, s.shown.TF, n)
	s.opts.keep, s.opts.keepOn = s.asked, true
}

// histMayLoad is whether the chart the shell works on is a daily, weekly or monthly one whose bars came whole
// from a load, and whose source may have older ones: it hasn't said that these are all, or its last load was
// short and may be asked again now.
func (s *Shell) histMayLoad() bool {
	d := s.chart.Data()
	if d == nil || len(d.Bars) == 0 || s.replay.on || s.loading || s.loadComing() || s.loadErr != nil ||
		s.asked.symbol != s.shown.Symbol || s.asked.tf != s.shown.TF {
		return false
	}
	if tf, err := series.ParseTf(s.asked.tf); err != nil || tf.Seconds < 86400 {
		return false
	}
	if s.histShort {
		return !s.cfg.Now().Before(s.histRetry)
	}
	return !s.loadedAll && s.askedBars < series.MaxBars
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

// histForStrategy loads the whole history of a daily, weekly or monthly chart with a strategy, and reports
// whether the run waits for it.
func (s *Shell) histForStrategy() bool {
	if !s.histMayLoad() {
		return false
	}
	s.histDeeper(series.MaxBars)
	return true
}
