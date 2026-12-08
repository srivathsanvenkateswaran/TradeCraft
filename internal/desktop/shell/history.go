package shell

import (
	"context"
	"time"

	"tradecraft/internal/desktop/loader"
	"tradecraft/internal/series"
)

// tradingview.com shows a range tab only for a symbol whose history reaches back to the range's start,
// and puts All on the interval of the shortest range that covers the whole history (measurements file,
// section 9.1). It knows each symbol's first bar. TradeCraft's data sources say it with the bars they
// send, when they can (series.Chart.Reached), and the shell learns it from what they answer:
//
//   - A load whose source reached the first bar has it as its first bar, as fine as the load's interval.
//     The default chart, 3,000 daily bars, tells this for any symbol younger than about eight years.
//   - A load that didn't says only that the history is at least that long, which settles it when that is
//     five years, the longest range.
//   - Otherwise one request for probeBars weekly bars, 5Y's own, gives the first bar to the week.
//
// A source that sends a fixed number of bars at most, or bars within the day only as deep as it keeps
// them, doesn't say that it reached anything, and teaches nothing. Until a symbol's history is known, all
// nine tabs show and All is on 1M.

const (
	// historySlack is how much later than a range's start the first bar may be for the range's tab to
	// show. tradingview.com's edge isn't exact to the day (a first bar a day after 3M's start has the
	// tab, one two weeks after hasn't), and the probe knows the first bar to the week.
	historySlack = 7 * 24 * 3600
	// The probe: 5Y in weeks and a tenth more.
	probeTf   = "1W"
	probeBars = 288
	// probeTimeout bounds one probe.
	probeTimeout = 30 * time.Second
)

// history is what is known of how far back a symbol's bars go.
type history struct {
	// first is when the first bar opened, when exact; otherwise a bar the history reaches back to at
	// least, five years ago or more.
	first int64
	known bool
	exact bool
	// grain is the length in seconds of the bar that first is of: the first trade is in it, so up to that
	// long after first. 0 is a day's bar or finer.
	grain int64
}

// give is how much later than a range's start first may be for the history to count as reaching it:
// historySlack, less what a bar longer than a day may have opened before the first trade.
func (h history) give() int64 {
	return max(0, historySlack-max(0, h.grain-86400))
}

// reaches is whether the bars go back to from, give or take. An unknown history reaches everything.
func (h history) reaches(from time.Time) bool {
	return !h.known || h.first <= from.Unix()+h.give()
}

// shows is whether the bar has the tab at now.
func (h history) shows(t *rangeTab, now time.Time) bool {
	return !t.Hides || h.reaches(t.From(now))
}

// allTf is the interval All goes to at now: that of the first range of a fixed length, from 3M to 5Y,
// which the history doesn't reach, and so covers all of it; All's own 1M when it reaches them all.
func (h history) allTf(now time.Time) string {
	all := ""
	for i := range rangeTabs {
		t := &rangeTabs[i]
		if t.Span && !h.reaches(t.From(now)) {
			return t.Tf
		}
		if t.From(now).IsZero() {
			all = t.Tf
		}
	}
	return all
}

// probed is a probe's answer.
type probed struct {
	symbol, resolved string
	first            int64
	exact, ok        bool // exact: the first bar itself; ok: there were bars
}

// better is whether h is better knowledge than old: a first bar beats a bar the history only reaches;
// among first bars, the one from the shorter bars when it lies within the longer bar (the same first
// trade, told more finely), and otherwise the earlier: a first bar later than another's bar comes from a
// source that keeps less, or serves another instrument, and the earlier one is the symbol's.
func (h history) better(old history) bool {
	switch {
	case !old.known, h.exact != old.exact:
		return !old.known || h.exact
	case h.exact && h.grain != old.grain:
		fine, coarse := h, old
		if fine.grain > coarse.grain {
			fine, coarse = old, h
		}
		if fine.first >= coarse.first && fine.first < coarse.first+max(coarse.grain, 86400) {
			return h.grain < old.grain
		}
	}
	return h.first < old.first
}

// histories is what the shell has learned of its symbols' histories, and the probe under way. Everything
// but the probe's goroutine is the UI thread's.
type histories struct {
	of      map[string]history
	asked   map[string]bool // the symbols a probe has answered for: they aren't probed again
	probe   loader.Loader[probed]
	probing string // the symbol of the probe under way or just ended
}

// historyOf is what is known of the history of the symbol on screen.
func (s *Shell) historyOf() history { return s.ranges.hist.of[s.shown.Symbol] }

// learn takes what bars of tf said of symbol's history: its first bar at first when exact, and otherwise
// a bar the history reaches back to at least, which says enough when it is five years back. The best
// knowledge is kept (history.better).
func (s *Shell) learn(symbol string, first int64, tf string, exact bool) {
	h := &s.ranges.hist
	if s.cfg.noHistory || symbol == "" {
		return
	}
	got := history{first: first, known: true, exact: exact}
	if t, err := series.ParseTf(tf); err == nil && t.Seconds > 86400 {
		got.grain = t.Seconds
	}
	if !exact {
		longest := time.Time{}
		now := s.zoneNow()
		for i := range rangeTabs {
			if t := &rangeTabs[i]; t.Span {
				longest = t.From(now)
			}
		}
		if first > longest.Unix() {
			return
		}
		got.grain = 0
	}
	if !got.better(h.of[symbol]) {
		return
	}
	if h.of == nil {
		h.of = map[string]history{}
	}
	h.of[symbol] = got
}

// learnFromLoad takes what a load's answer says of the history, and starts a probe when the history of
// the symbol on screen still isn't known and no probe has answered for it.
func (s *Shell) learnFromLoad(l *loaded) {
	if s.cfg.noHistory || len(l.data.Bars) == 0 {
		return
	}
	first := l.data.Bars[0].Time
	s.learn(l.asked, first, l.data.Tf, l.reached)
	s.learn(l.data.Symbol, first, l.data.Tf, l.reached)
	h := &s.ranges.hist
	symbol := l.data.Symbol
	if h.of[symbol].known || h.asked[symbol] || h.probing == symbol && h.probe.Pending() != "" {
		return
	}
	h.probing = symbol
	data := s.cfg.Data
	h.probe.Start(symbol, func(ctx context.Context) (probed, error) {
		ch, err := data.Candles(ctx, symbol, probeTf, probeBars)
		if err != nil {
			return probed{}, err
		}
		for _, b := range ch.Candles {
			if b.Time > 0 {
				return probed{symbol: symbol, resolved: ch.Symbol, first: b.Time, ok: true, exact: ch.Reached}, nil
			}
		}
		return probed{symbol: symbol}, nil
	})
}

// takeProbe keeps a probe's answer, when one has come. A probe that failed leaves the symbol to be asked
// about again with its next load.
func (s *Shell) takeProbe() {
	h := &s.ranges.hist
	r, ok := h.probe.Take()
	if !ok || r.Err != nil {
		return
	}
	p := r.Val
	if h.asked == nil {
		h.asked = map[string]bool{}
	}
	h.asked[p.symbol] = true
	if p.ok {
		s.learn(p.symbol, p.first, probeTf, p.exact)
		s.learn(p.resolved, p.first, probeTf, p.exact)
	}
}

// stopProbe ends the probe under way unless it is for symbol.
func (s *Shell) stopProbe(symbol string) {
	if h := &s.ranges.hist; h.probing != symbol {
		h.probe.Stop()
		h.probing = ""
	}
}
