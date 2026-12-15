package shell

import (
	"gioui.org/layout"
	"gioui.org/op"

	"tradecraft/internal/desktop/layouts"
	"tradecraft/internal/state"
)

// Sync in a layout (PR 6). The symbol and the interval are writes: the change of the chart the shell works
// on goes to the panes it syncs with, in one update. The crosshair, the click's time and the date range are
// in memory only (below, and goto.go and ranges.go for the range).

// syncTargets is the panes a change of pane i's symbol or interval goes to, in grid order, i among them:
// every pane of the grid when the layout's switch is on, else every pane with i's sync tag when it has one
// (H5). The layout's switch wins over tags.
func (s *Shell) syncTargets(layoutOn bool, i int) []int {
	n := len(s.grid.Panes)
	if i < 0 || i >= n {
		return []int{i}
	}
	if layoutOn {
		out := make([]int, n)
		for k := range out {
			out[k] = k
		}
		return out
	}
	tag := s.grid.Panes[i].SyncGroup
	if tag == "" {
		return []int{i}
	}
	var out []int
	for k, p := range s.grid.Panes {
		if p.SyncGroup == tag {
			out = append(out, k)
		}
	}
	return out
}

// syncPanes writes put to the pane of the chart the shell works on and to the panes it syncs with: one
// update of the shell's layout. A change of that pane alone is the pane's own edit, as it is without sync.
func (s *Shell) syncPanes(layoutOn bool, put func(p *state.Pane)) {
	i := s.indexOf(s.slot)
	targets := s.syncTargets(layoutOn, i)
	if len(targets) < 2 {
		s.change(func(_ *state.State, p *state.Pane) { put(p) })
		return
	}
	s.writePanes(targets, func(_ int, p *state.Pane) { put(p) })
}

// writePanes is one update of the shell's layout that puts put on each of the panes. A pane of the grid that
// the layout has none for yet is made empty first, as change does.
func (s *Shell) writePanes(targets []int, put func(i int, p *state.Pane)) {
	now := s.cfg.Now()
	s.update(func(st *state.State) {
		s.boundOrDropped(layouts.Edit(st, s.layoutID, now, func(l *state.Layout) {
			for _, t := range targets {
				for len(l.Panes) <= t {
					l.Panes = append(l.Panes, state.Pane{})
				}
				put(t, &l.Panes[t])
			}
		}))
	})
}

// syncSymbol writes sym to the active pane; to every pane of the layout when symbol sync is on; and else
// to every pane with the active pane's sync tag, if it has one. One update. A pane whose compare list has
// sym loses it there. Choosing the symbol on screen again is a retry, as ever.
func (s *Shell) syncSymbol(sym string) {
	s.rp.symbolWrite = true // the update ends a replay of the chart whose symbol changes (replayInUpdate)
	defer func() { s.rp.symbolWrite = false }()
	same := sym == s.shown.Symbol
	s.syncPanes(s.grid.Sync.Symbol, func(p *state.Pane) { putSymbol(p, sym) })
	s.linkSend(linkEvent{Kind: linkSymbol, Symbol: sym}) // after the write: the tabs that follow see it saved
	if same {
		s.retry()
	}
}

// setSymbolEverywhere writes sym to every pane of the grid, whatever the switches say: a double click on a
// watchlist row does it on TradingView (help 33.4). One update.
func (s *Shell) setSymbolEverywhere(sym string) {
	targets := make([]int, len(s.grid.Panes))
	for i := range targets {
		targets[i] = i
	}
	if len(targets) < 2 {
		s.setSymbol(sym)
		return
	}
	same := sym == s.shown.Symbol
	s.rp.symbolWrite = true
	defer func() { s.rp.symbolWrite = false }()
	s.writePanes(targets, func(_ int, p *state.Pane) { putSymbol(p, sym) })
	if same {
		s.retry()
	}
}

// syncInterval does the same for an interval.
func (s *Shell) syncInterval(tf string) {
	same := tf == s.shown.TF
	s.syncPanes(s.grid.Sync.Interval, func(p *state.Pane) { p.TF = &tf })
	s.linkSend(linkEvent{Kind: linkInterval, Interval: tf})
	if same {
		s.retry()
	}
}

// setSyncGroup sets or clears a pane's tag (H5): the status line's icon opens TradingView's list of tags.
// "" clears it. It is the chart's own edit, one update.
func (s *Shell) setSyncGroup(sl *slot, tag string) {
	if !s.hasSlot(sl) {
		return
	}
	s.within(sl, func() {
		s.change(func(_ *state.State, p *state.Pane) {
			if tag == "" {
				p.SyncGroup = nil
				return
			}
			p.SyncGroup = &tag
		})
	})
}

// applySyncOn is what turning symbol or interval sync on does: the other panes take the active chart's
// symbol or interval at once (P: no help page says, and a user's guide shows every chart switching together).
// It runs inside the layout's edit that sets the switch.
func (s *Shell) applySyncOn(l *state.Layout, flag string) {
	cur := s.cur()
	for len(l.Panes) < s.grid.Grid.Count {
		l.Panes = append(l.Panes, state.Pane{})
	}
	for k := range l.Panes[:s.grid.Grid.Count] {
		switch flag {
		case "symbol":
			putSymbol(&l.Panes[k], cur.shown.Symbol)
		case "interval":
			tf := cur.shown.TF
			l.Panes[k].TF = &tf
		}
	}
}

// crossShown is the crosshair a slot's chart was told to show for another chart's pointer.
type crossShown struct {
	on        bool
	t         int64
	price     float64
	withPrice bool
}

// syncReady is whether sl's chart shows the bars of what its pane asks for: one that is loading, failed or
// has none is skipped by the crosshair and by a time-sync click (it takes the click's moment when its bars
// are there, syncTime).
func (s *Shell) syncReady(sl *slot) bool {
	d := sl.chart.Data()
	return d != nil && len(d.Bars) > 0 && !sl.loading && sl.loadErr == nil && d.Symbol == sl.shown.Symbol && d.Tf == sl.shown.TF
}

// syncCrosshair runs after the charts' Layout: the chart under the pointer is the source, and every other
// chart of the layout shows its time, with the price only when it has the same symbol (decision 21, until
// [P]). When the pointer leaves the charts, or the switch is off, every synced crosshair goes. A frame is
// asked for when what a chart shows changed, and a crosshair that stands still asks for none. Nothing here
// builds a body: ShowCrosshairAt is overlay only.
func (s *Shell) syncCrosshair(gtx layout.Context) {
	var src *slot
	var t int64
	var price float64
	if s.grid.Sync.Crosshair {
		for _, sl := range s.slots {
			if s.hidden(sl) {
				continue
			}
			if at, p, ok := sl.chart.CrosshairAt(); ok {
				src, t, price = sl, at, p
				break
			}
		}
	}
	s.linkCrosshairs(src, t, price)
	changed := false
	for _, sl := range s.slots {
		want := crossShown{}
		if lc := s.link.cross; lc != nil && src == nil && s.grid.Sync.Crosshair && !s.hidden(sl) && s.syncReady(sl) {
			// Another tab's crosshair (link.go), while the pointer is on no chart of this one.
			want = crossShown{on: true, t: lc.T}
			if sl.shown.Symbol == lc.Symbol {
				want.price, want.withPrice = lc.Price, true
			}
		}
		if src != nil && sl != src && !s.hidden(sl) && s.syncReady(sl) {
			want = crossShown{on: true, t: t}
			if sl.shown.Symbol == src.shown.Symbol {
				want.price, want.withPrice = price, true
			}
		}
		if want == sl.cross {
			continue
		}
		sl.cross, changed = want, true
		if want.on {
			sl.chart.ShowCrosshairAt(want.t, want.price, want.withPrice)
		} else {
			sl.chart.HideSyncedCrosshair()
		}
	}
	if changed {
		gtx.Execute(op.InvalidateCmd{})
	}
}

// syncTime runs after the charts' Layout, with syncCrosshair. A click on a chart (a press and release that
// is not a pan, with no drawing tool armed) moves every other chart of the layout to the clicked moment
// when time sync is on (decision 22), each through ScrollTo, which keeps its own bar spacing; the clicked
// chart doesn't move. The click's moment is the clicked chart's crosshair of this frame. A chart that is
// loading or failed, or has other bars than its pane asks for, takes the moment once its bars are there. A
// chart in replay is not moved past its cut. A frame is asked for when a chart was told to move: ScrollTo
// applies at its next layout, which builds its body once.
func (s *Shell) syncTime(gtx layout.Context) {
	moved := false
	for _, src := range s.slots {
		if !src.clicked {
			continue
		}
		src.clicked = false
		if src.chart.PressTaken() { // a control of the chart's own took the press: the plus button, a legend or scale button, a drawing
			continue
		}
		t, _, ok := src.chart.CrosshairAt()
		if ok {
			s.within(s.cur(), func() { s.linkSend(linkEvent{Kind: linkTime, Time: t}) }) // to the tabs of its colour
		}
		if !ok || !s.grid.Sync.Time || len(s.slots) < 2 {
			continue
		}
		for _, sl := range s.slots {
			if sl != src {
				at := t
				sl.timeAt, sl.timeKey = &at, loadKey{sl.shown.Symbol, sl.shown.TF}
			}
		}
	}
	for _, sl := range s.slots {
		if sl.timeAt == nil {
			continue
		}
		if !s.grid.Sync.Time && !sl.timeLinked { // switched off while the chart waited for its bars
			sl.timeAt = nil
			continue
		}
		if !s.syncReady(sl) {
			continue
		}
		t := *sl.timeAt
		sl.timeAt, sl.timeLinked = nil, false
		if r, ok := sl.chart.Replay(); ok {
			t = min(t, r.End)
		}
		sl.chart.ScrollTo(t)
		moved = true
	}
	if moved {
		gtx.Execute(op.InvalidateCmd{})
	}
}
