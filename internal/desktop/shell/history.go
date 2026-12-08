package shell

import (
	"context"
	"time"

	"tradecraft/internal/desktop/loader"
	"tradecraft/internal/series"
)

// tradingview.com shows a range tab only for a symbol whose history reaches back to the range's start,
// and puts All on the interval of the shortest range that covers the whole history (measurements file,
// section 9.1). It knows each symbol's first bar. TradeCraft's data sources don't say, so the shell learns
// it from what they answer:
//
//   - A load on 1D or a longer interval that brings fewer bars than it asked for has reached the first
//     bar. The default chart, 3,000 daily bars, tells this for any symbol younger than about eight years.
//   - A load that brings all it asked for says only that the history is at least that long, which
//     settles it when that is five years, the longest range.
//   - Otherwise one request for probeBars weekly bars, 5Y's own, gives the first bar to the week.
//
// Loads within the day teach nothing: a short answer there is how deep the source goes (60 days of 30m
// bars), not how old the symbol is. Until a symbol's history is known, all nine tabs show and All is on
// 1M.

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
	first int64 // the time of the first bar, or of a bar at or after it that is five years back
	known bool
}

// reaches is whether the bars go back to from, give or take historySlack. An unknown history reaches
// everything.
func (h history) reaches(from time.Time) bool {
	return !h.known || h.first <= from.Unix()+historySlack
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

// shallow is whether a source answers with a fixed number of bars at most, however old the symbol is, so
// that a short answer of its says nothing of the first bar: Coinbase has 1,500 daily bars and Kraken 720
// of any interval (internal/providers). The names are those a chart's Provider has.
func shallow(provider string) bool {
	return provider == "Coinbase" || provider == "Kraken"
}

// probed is a probe's answer.
type probed struct {
	symbol, resolved string
	first            int64
	exact, ok        bool // exact: the first bar itself; ok: there were bars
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

// learn takes what a load or a probe said of symbol's history: its first bar at first when exact, and
// otherwise a bar the history reaches back to at least, which says enough when it is five years back.
func (s *Shell) learn(symbol string, first int64, exact bool) {
	h := &s.ranges.hist
	if s.cfg.noHistory || symbol == "" {
		return
	}
	if !exact {
		longest := time.Time{}
		now := s.zoneNow()
		for i := range rangeTabs {
			if t := &rangeTabs[i]; t.Span {
				longest = t.From(now)
			}
		}
		if first > longest.Unix()+historySlack {
			return
		}
	}
	if old, ok := h.of[symbol]; ok && old.first <= first {
		return
	}
	if h.of == nil {
		h.of = map[string]history{}
	}
	h.of[symbol] = history{first: first, known: true}
}

// learnFromLoad takes what a load's answer says of the history, and starts a probe when the history of
// the symbol on screen still isn't known and no probe has answered for it.
func (s *Shell) learnFromLoad(l *loaded) {
	if s.cfg.noHistory || len(l.data.Bars) == 0 {
		return
	}
	if tf, err := series.ParseTf(l.data.Tf); err == nil && tf.Seconds >= 86400 {
		first, exact := l.data.Bars[0].Time, l.got < l.want && !shallow(l.data.Provider)
		s.learn(l.asked, first, exact)
		s.learn(l.data.Symbol, first, exact)
	}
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
				return probed{symbol: symbol, resolved: ch.Symbol, first: b.Time, ok: true,
					exact: len(ch.Candles) < probeBars && !shallow(ch.Provider)}, nil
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
		s.learn(p.symbol, p.first, p.exact)
		s.learn(p.resolved, p.first, p.exact)
	}
}

// stopProbe ends the probe under way unless it is for symbol.
func (s *Shell) stopProbe(symbol string) {
	if h := &s.ranges.hist; h.probing != symbol {
		h.probe.Stop()
		h.probing = ""
	}
}
