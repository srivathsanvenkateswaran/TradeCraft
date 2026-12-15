package shell

import (
	"maps"
	"slices"

	"gioui.org/layout"
	"gioui.org/op"

	"tradecraft/internal/series"
	"tradecraft/internal/state"
)

// Date range sync: a range tab, Go to and a custom range act on every chart of the layout, each on the
// interval the tab would give it on its own (P: no page says, and a user's guide shows a 1-minute, 1-hour and
// daily chart showing the same span at their own bar density). The active chart goes the way it always did
// (ranges.go, goto.go); each other chart has its own wait for bars in its slot's follow.

// follow is what a chart that isn't the active one waits for after date range sync gave it a range or a
// moment: the tab whose range it shows when the load for key has brought its bars, or a time or range of Go
// to that waits for a load of older bars.
type follow struct {
	tab *rangeTab
	key loadKey
	to  goToWait
}

// dropFor drops what doesn't wait for the load of key with bars bars: another load of the chart.
func (f *follow) dropFor(key loadKey, bars int) {
	if f.tab != nil && f.key != key {
		f.tab = nil
	}
	if f.to.on && (f.to.key != key || f.to.bars != bars) {
		f.to = goToWait{}
	}
}

// eachRangeTarget runs fn within the active slot, or within every slot when the layout has date range
// sync on.
func (s *Shell) eachRangeTarget(fn func(sl *slot)) {
	if !s.grid.Sync.DateRange || len(s.slots) < 2 {
		fn(s.cur())
		return
	}
	s.forEachSlot(func(sl *slot) {
		if sl == s.cur() || s.chart.Type().TimeBased() { // Renko, Kagi and the like have no date range to share
			fn(sl)
		}
	})
}

// syncRangeView runs after the charts' Layout. When the user panned or zoomed a chart of a time-based type
// under date range sync, every other chart of such a type fits the bars of its span (FitTimeRange, which
// applies at its next layout and builds its body once). A chart that was told to move isn't a source:
// ViewMoves counts the user's moves only.
func (s *Shell) syncRangeView(gtx layout.Context) {
	var src *slot
	for _, sl := range s.slots {
		m := sl.chart.ViewMoves()
		if m == sl.moves {
			continue
		}
		sl.moves = m
		if src == nil && s.grid.Sync.DateRange && !s.hidden(sl) && sl.chart.Type().TimeBased() {
			src = sl
		}
	}
	if src == nil || len(s.slots) < 2 {
		return
	}
	from, to, ok := src.chart.VisibleSpan()
	if !ok {
		return
	}
	moved := false
	for _, sl := range s.slots {
		// A chart hidden under a maximized one takes the span too: it shows it when it is laid out again.
		if sl != src && sl.chart.Type().TimeBased() && s.syncReady(sl) {
			sl.chart.FitTimeRange(from, to)
			moved = true
		}
	}
	if moved {
		gtx.Execute(op.InvalidateCmd{})
	}
}

// pickRange shows the tab's range: on the active chart alone, or on every chart of the layout under date
// range sync, each on the interval the tab gives it. The intervals that change are written in one update.
func (s *Shell) pickRange(t *rangeTab) {
	s.linkSend(linkEvent{Kind: linkRange, Range: t.Label})
	if !s.grid.Sync.DateRange || len(s.slots) < 2 {
		s.showRange(t)
		return
	}
	writes := map[int]string{}
	var same []*slot
	s.eachRangeTarget(func(sl *slot) {
		tf := s.rangeTf(t)
		if s.shown.TF == tf {
			same = append(same, sl)
			return
		}
		key := loadKey{s.shown.Symbol, tf}
		if sl == s.cur() {
			s.ranges.pending, s.ranges.pendingFor = t, key
		} else {
			sl.follow = follow{tab: t, key: key}
		}
		writes[s.indexOf(sl)] = tf
	})
	if len(writes) > 0 {
		s.writeEach(writes)
	}
	for _, sl := range same {
		s.within(sl, func() {
			if sl == s.cur() {
				s.showRange(t)
			} else {
				s.followRange(t)
			}
		})
	}
}

// writeEach is one update that puts each interval on its pane.
func (s *Shell) writeEach(tfs map[int]string) {
	targets := slices.Sorted(maps.Keys(tfs))
	s.writePanes(targets, func(i int, p *state.Pane) {
		tf := tfs[i]
		p.TF = &tf
	})
}

// followRange shows the tab's range on a chart that isn't the active one and is on the tab's interval: at
// once when its bars are enough, else after a load.
func (s *Shell) followRange(t *rangeTab) {
	tf := s.rangeTf(t)
	need := s.needBars(t, tf, s.shown.Bars)
	d := s.chart.Data()
	loaded := d != nil && len(d.Bars) > 0 && s.loads.Pending() == "" && s.loadErr == nil
	if loaded && s.shown.TF == tf && s.asked.tf == tf && s.askedBars >= need {
		s.applyFollowRange(t)
		return
	}
	s.follow = follow{tab: t, key: loadKey{s.shown.Symbol, tf}}
	s.load(s.shown.Symbol, tf, need)
}

// applyFollowRange puts the chart's time scale on the tab's range, and marks nothing: the tabs' mark is the
// active chart's.
func (s *Shell) applyFollowRange(t *rangeTab) {
	if from, to, ok := s.rangeSpan(t); ok {
		s.chart.ShowTimeRange(from, to)
	}
}

// goToCharts shows the time, or the range, of Go to on the active chart, and under date range sync on the
// others too.
func (s *Shell) goToCharts(w goToWait) {
	s.linkSend(linkEvent{Kind: linkRange, Range: linkRangeOf(w)})
	s.eachRangeTarget(func(sl *slot) {
		if sl == s.cur() {
			s.goToTime(w)
		} else {
			s.followTime(w)
		}
	})
}

// followTime is goToTime for a chart that isn't the active one: its wait for older bars is its slot's.
func (s *Shell) followTime(w goToWait) {
	if s.loads.Pending() != "" {
		w.on, w.key, w.bars = true, s.asked, s.askedBars
		s.follow.to = w
		return
	}
	d := s.chart.Data()
	if d == nil || len(d.Bars) == 0 || s.loadErr != nil {
		return
	}
	if w.from < d.Bars[0].Time && !s.loadedAll && s.askedBars < series.MaxBars {
		need := barsIn(s.cfg.Now().Unix()-w.from, d.Tf, s.askedBars)
		need = min(need+goToSpare, series.MaxBars)
		if need > s.askedBars {
			w.on, w.key, w.bars = true, loadKey{s.shown.Symbol, s.shown.TF}, need
			s.follow.to = w
			s.load(s.shown.Symbol, s.shown.TF, need)
			return
		}
	}
	s.showTime(w)
}

// followLoaded shows what a chart that isn't the active one waited for, with its load's bars on screen.
func (s *Shell) followLoaded() {
	f := s.follow
	s.follow = follow{}
	if f.tab != nil && f.key == s.asked {
		if tf := s.rangeTf(f.tab); tf != s.asked.tf {
			// The load told the history, and with it that the tab belongs on another interval (All): go on
			// to it, as the active chart does (applyLoad).
			s.follow = follow{tab: f.tab, key: loadKey{s.shown.Symbol, tf}}
			s.change(func(_ *state.State, p *state.Pane) { p.TF = &tf })
		} else {
			s.applyFollowRange(f.tab)
		}
	}
	if f.to.on && f.to.key == s.asked {
		f.to.on = false
		s.followTime(f.to) // again from the start: the load may not reach the date
	}
}
