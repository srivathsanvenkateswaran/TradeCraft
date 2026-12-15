package shell

import (
	"maps"
	"slices"
	"strings"

	"tradecraft/internal/state"
)

// Indicator panes' heights, kept in the layout (stage 2's decision 26, left to stage 3). From stage 2's code the
// chart keeps each pane's share by the uid of the indicator that owns it (chart.PaneWeights and PaneOwners), so a
// height survives a symbol change, an indicator hidden and shown, and another added or removed. The layout keeps
// the same: a pane drag's release, and its undo or redo, writes heights.<uid> of the chart's pane, "" for the
// price pane, in one update. An indicator added or removed writes nothing; the next drag writes the panes the
// chart has then.

// compareOwner is whether a pane's owner, as PaneOwners names it, is a compare's pane: the chart names it with
// a prefix that no indicator's uid has. The pane keeps the share the chart gives it, and none is written.
func compareOwner(o string) bool { return strings.HasPrefix(o, "\x00compare:") }

// nonCompare is how many of the panes whose owners are own are not a compare's.
func nonCompare(own []string) int {
	n := 0
	for _, o := range own {
		if !compareOwner(o) {
			n++
		}
	}
	return n
}

// paneHeights is what a slot is to give its chart of the layout's heights.
type paneHeights struct {
	byOwner map[string]float64 // the object form
	list    []float64          // a positional list, of an older file
	due     bool               // they are to be given to the chart once its panes are there
}

// wantHeights takes the heights of the view when they aren't those the slot had: they are given to the chart
// once its indicators have run (giveHeights).
func (s *Shell) wantHeights(v view, first bool) {
	h := &s.slot.heights
	if !first && maps.Equal(h.byOwner, v.Heights) && slices.Equal(h.list, v.HeightsList) {
		return
	}
	h.byOwner, h.list = maps.Clone(v.Heights), slices.Clone(v.HeightsList)
	h.due = len(h.byOwner) > 0 || len(h.list) > 0
}

// giveHeights gives the chart the shares that the layout has for its panes, once its indicators have run and
// its panes are there: a share by the pane's owner, and a pane the heights don't name keeps the one it has (the
// default for a new chart). A positional list is read by place when it has as many shares as the chart has
// panes. It runs within the slot, in every frame, and does nothing while nothing is due.
func (s *Shell) giveHeights() {
	h := &s.slot.heights
	if !h.due || s.studies.due || s.studies.runs.Pending() != "" || s.chart.Data() == nil {
		return
	}
	w, own := s.chart.PaneWeights(), s.chart.PaneOwners()
	// Once a run of the indicators has landed, with nothing due or pending, the panes there are are all that
	// will come: a named indicator without a pane, or a list of another length, holds nothing back.
	// The chart lays its panes out a frame after the run gives it its studies, so the run's panes must be among
	// the chart's before anything is given.
	studies := s.chart.Studies()
	ran := len(studies) > 0 || !slices.ContainsFunc(s.shown.Indicators, func(in state.Indicator) bool {
		return in.Hidden == nil || !*in.Hidden
	})
	for _, st := range studies {
		if st.Pane > 0 && st.ID != "" && !slices.Contains(own, st.ID) {
			ran = false
		}
	}
	if !h.ready(own, s.shown.Indicators) && !ran {
		return
	}
	h.due = false
	next := slices.Clone(w)
	switch {
	case len(h.byOwner) > 0:
		for i, o := range own {
			if x, ok := h.byOwner[o]; ok && x > 0 && i < len(next) {
				next[i] = x
			}
		}
	case len(h.list) == nonCompare(own):
		// By place among the panes that aren't a compare's: a list from the browser knows no compare panes.
		j := 0
		for i, o := range own {
			if compareOwner(o) || i >= len(next) {
				continue
			}
			if x := h.list[j]; x > 0 {
				next[i] = x
			}
			j++
		}
	}
	if !slices.Equal(next, w) {
		s.chart.SetPaneWeights(next)
	}
}

// ready is whether the chart's panes, whose owners are own, are there for the heights: every pane that the
// heights name of an indicator the chart shows is among them, and none is a pane whose indicator hasn't run
// yet. A positional list waits for as many panes as it has shares. An indicator that is hidden, or gone, has
// no pane to wait for.
func (h *paneHeights) ready(own []string, inds []state.Indicator) bool {
	for _, o := range own {
		if strings.HasPrefix(o, "pane ") {
			return false
		}
	}
	if len(h.byOwner) == 0 {
		return len(h.list) == nonCompare(own)
	}
	for k := range h.byOwner {
		if k == "" || slices.Contains(own, k) {
			continue
		}
		if slices.ContainsFunc(inds, func(in state.Indicator) bool {
			return in.UID != nil && *in.UID == k && (in.Hidden == nil || !*in.Hidden)
		}) {
			return false
		}
	}
	return true
}

// saveHeights writes the chart's panes' shares to its pane's heights in the layout, by owner, in one update:
// after a drag of the line between two panes, and after its undo or redo. The object form replaces a
// positional list.
func (s *Shell) saveHeights() {
	w, own := s.chart.PaneWeights(), s.chart.PaneOwners()
	by := state.NewOrdered[float64]()
	h := &s.slot.heights
	h.byOwner, h.list, h.due = map[string]float64{}, nil, false
	for i, o := range own {
		if i < len(w) && !compareOwner(o) { // a compare's pane isn't an indicator's: its owner is never saved
			by.Set(o, w[i])
			h.byOwner[o] = w[i]
		}
	}
	s.change(func(_ *state.State, p *state.Pane) { p.Heights = &state.PaneHeights{ByOwner: by} })
}
