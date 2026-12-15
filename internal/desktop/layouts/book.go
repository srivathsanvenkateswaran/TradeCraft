package layouts

import (
	"cmp"
	"slices"
	"time"

	"tradecraft/internal/state"
)

// What the Manage layouts menu and its dialogs do to the state. Each is part of one State.Update of the
// caller's; none copies charts from one layout to another but Create, whose new layout starts as a copy.

// Recent is the layouts by the time they were last opened, newest first, at most n of them (all for n <= 0):
// recently used, not recently changed. Layouts never opened come last, in id order. A state without layouts
// has none.
func Recent(st *state.State, n int) []Open {
	if !st.HasLayouts() {
		return nil
	}
	type at struct {
		id     string
		opened float64
	}
	var all []at
	for _, id := range st.Layouts.Keys() {
		l, _ := st.Layouts.Get(id)
		o := 0.0
		if l.Opened != nil {
			o = *l.Opened
		}
		all = append(all, at{id, o})
	}
	slices.SortStableFunc(all, func(a, b at) int { return cmp.Or(cmp.Compare(b.opened, a.opened), cmp.Compare(a.id, b.id)) })
	if n > 0 && len(all) > n {
		all = all[:n]
	}
	out := make([]Open, len(all))
	for i, a := range all {
		out[i] = OpenOf(st, a.id)
	}
	return out
}

// WorkingCopy is a copy of what layout id shows: its working copy's grid, panes, active chart, sync,
// splits and drawings, and its replay, without its name, times or draft. ok is false when id names no
// layout. A copy keeps the indicators' uids, so that its pane heights and the drawings' panes still name
// its indicators.
func WorkingCopy(st *state.State, id string) (l state.Layout, ok bool) {
	e, ok := st.Layouts.Get(id)
	if !ok {
		return state.Layout{}, false
	}
	c := state.CloneLayout(e)
	w := c.Working()
	return state.Layout{Grid: w.Grid, Panes: w.Panes, Active: w.Active, Sync: w.Sync, Splits: w.Splits,
		Drawings: w.Drawings, Replay: c.Replay, Extra: w.Extra}, true
}

// Create adds the layout l, named name ("" for none), written and opened now, and opens it (SetOpen). Its id
// is NewID's, drawn against the state's ids. It returns the id.
func Create(st *state.State, l state.Layout, name string, now time.Time) string {
	if st.Layouts == nil {
		st.Layouts = state.NewOrdered[state.Layout]()
	}
	l.Name, l.Draft = nil, nil
	if name != "" {
		l.Name = &name
	}
	l.Updated, l.Opened = ms(now), ms(now)
	id := NewID(st.Layouts.Taken)
	st.Layouts.Set(id, l)
	SetOpen(st, id, now)
	return id
}

// Rename gives layout id the name, and saves it as it is named.
func Rename(st *state.State, id, name string, now time.Time) {
	l, ok := st.Layouts.Get(id)
	if !ok {
		return
	}
	l.Name = &name
	l.Updated = ms(now)
	st.Layouts.Set(id, l)
}

// Delete takes layout id out of the state. When it was the open one, the one opened most recently of the
// others is opened. When it was the last one the state has no layouts and no layoutId: its charts stay in the
// top-level keys, the mirror the store derived from it, and read as one Unnamed layout (P until [A]).
func Delete(st *state.State, id string, now time.Time) {
	if _, ok := st.Layouts.Get(id); !ok {
		return
	}
	open := openID(st)
	if st.Layouts.Len() == 1 {
		state.DeriveMirror(st) // its charts, which stay
	}
	st.Layouts.Delete(id)
	if !st.HasLayouts() {
		st.Layouts, st.LayoutID = nil, nil
		return
	}
	if open == id {
		next := Recent(st, 1)[0].ID
		SetOpen(st, next, now)
	}
}
