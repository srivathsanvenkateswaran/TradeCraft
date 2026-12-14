package layouts

import (
	"time"

	"tradecraft/internal/state"
)

// Unnamed is the name shown for a layout that has none.
const Unnamed = "Unnamed"

// Open is a layout as the shell shows it: its working copy.
type Open struct {
	ID       string // "" for a state without layouts, until Ensure
	Name     string // Unnamed when none
	Named    bool   // it has a name of its own
	Grid     string // TradingView's id as the layout has it, also one this build doesn't know (see Of); "s" when none
	Panes    []state.Pane
	Active   int // in range of Panes, or 0
	Sync     SyncFlags
	Splits   []float64
	Replay   *state.ReplayState
	Autosave bool
	Unsaved  bool // it has a draft
}

// SyncFlags is the layout's sync, Crosshair on when its sync doesn't say.
type SyncFlags struct{ Symbol, Interval, Crosshair, Time, DateRange bool }

func on(b *bool) bool { return b != nil && *b }

func ms(t time.Time) *float64 {
	v := float64(t.UnixMilli())
	return &v
}

// autosave is the setting, which is on when the state doesn't say.
func autosave(st *state.State) bool {
	return st.Settings == nil || st.Settings.Autosave == nil || *st.Settings.Autosave
}

// openID is the id of the layout that is open, the one whose charts the store mirrors for today's browser
// version (state.OpenLayoutID). "" for a state without layouts.
func openID(st *state.State) string {
	id, _ := st.OpenLayoutID()
	return id
}

// OpenOf is layout id's working copy (its draft, or the entry). id "" is the state's layoutId; a layoutId
// or an id that names no layout is the one opened last (state.OpenLayoutID); a state without layouts is one Unnamed
// layout read from the top-level keys (its layout through state.GridOfBrowser) and the browser's sync
// settings, with ID "". Reading writes nothing, and the panes are copies.
func OpenOf(st *state.State, id string) Open {
	o := Open{Name: Unnamed, Grid: "s", Autosave: autosave(st), Sync: SyncFlags{Crosshair: true}}
	if !st.HasLayouts() {
		if st.Layout != nil {
			o.Grid, o.Splits = state.GridOfBrowser(*st.Layout)
		}
		o.Panes = clonePanes(st.Panes)
		o.Active = inRange(st.Active, len(o.Panes))
		if s := st.Settings; s != nil {
			o.Sync.Symbol = on(s.SyncSymbol)
			if s.SyncCrosshair != nil {
				o.Sync.Crosshair = *s.SyncCrosshair
			}
		}
		return o
	}
	l, ok := st.Layouts.Get(id)
	if id == "" || !ok {
		id = openID(st)
		l, _ = st.Layouts.Get(id)
	}
	o.ID = id
	if l.Name != nil && *l.Name != "" {
		o.Name = *l.Name
		o.Named = true
	}
	o.Replay = state.CloneLayout(l).Replay
	o.Unsaved = l.Draft != nil
	w := l.Working()
	if w.Grid != nil && *w.Grid != "" {
		o.Grid = *w.Grid
	}
	o.Panes = clonePanes(w.Panes)
	o.Active = inRange(w.Active, len(o.Panes))
	o.Splits = append([]float64(nil), w.Splits...)
	if s := w.Sync; s != nil {
		o.Sync = SyncFlags{Symbol: on(s.Symbol), Interval: on(s.Interval), Crosshair: s.Crosshair == nil || *s.Crosshair,
			Time: on(s.Time), DateRange: on(s.DateRange)}
	}
	return o
}

func clonePanes(ps []state.Pane) []state.Pane {
	if ps == nil {
		return nil
	}
	out := make([]state.Pane, len(ps))
	for i, p := range ps {
		out[i] = state.ClonePane(p)
	}
	return out
}

func inRange(i *int, n int) int {
	if i == nil || *i < 0 || *i >= n {
		return 0
	}
	return *i
}

// Ensure makes the Unnamed layout of a state without layouts, from the top-level keys, sets layoutId to it
// and returns its id: the migration, which the first layout edit does. On a state with layouts it returns
// the id of the open one, and sets layoutId to it when that named no layout.
//
// The new layout has the state's charts as they are: its grid through state.GridOfBrowser, its panes, its
// active chart, and of the sync switches those that the settings have. It has no name. The top-level keys
// stay, as the mirror that the store derives from here on.
func Ensure(st *state.State, now time.Time) string {
	if st.HasLayouts() {
		id := openID(st)
		if st.LayoutID == nil || *st.LayoutID != id {
			st.LayoutID = &id
		}
		return id
	}
	if st.Layouts == nil {
		st.Layouts = state.NewOrdered[state.Layout]()
	}
	l, _ := state.ChartsLayout(st, float64(now.UnixMilli()))
	l.Updated, l.Opened = ms(now), ms(now) // also for a state without charts
	id := NewID(st.Layouts.Taken)
	st.Layouts.Set(id, l)
	st.LayoutID = &id
	return id
}

// Edit changes layout id's working copy through fn: the entry itself when autosave is on (Updated is now,
// and a draft it still had is saved into it first), else its draft, made from the entry when there is none.
// fn gets the working copy and changes its Grid, Panes, Active, Sync, Splits and Drawings; a draft has no
// other field. id "" is Ensure's. Edit returns the id written, "" when id names no layout, and then fn
// isn't called. An fn that leaves the working copy as it was writes nothing.
// The store derives the mirror after.
func Edit(st *state.State, id string, now time.Time, fn func(l *state.Layout)) string {
	if id == "" {
		id = Ensure(st, now)
	}
	l, ok := st.Layouts.Get(id)
	if !ok {
		return ""
	}
	was := state.CloneLayout(l)
	if autosave(st) {
		l.SaveDraft()
		fn(&l)
		l.Updated = ms(now)
	} else {
		l.StartDraft()
		fn(l.Draft)
	}
	if state.SameLayout(workingOf(l), workingOf(was)) {
		// Nothing changed: no draft is started and Updated stays, so that choosing again what is shown, or a
		// retry, makes no unsaved change.
		st.Layouts.Set(id, was)
		return id
	}
	st.Layouts.Set(id, l)
	return id
}

// Normalize puts what fn changes into layout id's saved copy and into its draft when it has one, without
// starting a draft or changing Updated: a correction that is no edit of the user's, such as a symbol written as
// the id the data resolved it to. It reports whether it changed anything.
func Normalize(st *state.State, id string, fn func(l *state.Layout)) bool {
	l, ok := st.Layouts.Get(id)
	if !ok {
		return false
	}
	was := state.CloneLayout(l)
	fn(&l)
	if l.Draft != nil {
		fn(l.Draft)
	}
	if state.SameLayout(l, was) {
		st.Layouts.Set(id, was)
		return false
	}
	st.Layouts.Set(id, l)
	return true
}

// workingOf is the fields of l's working copy that an edit changes.
func workingOf(l state.Layout) state.Layout {
	w := l.Working()
	return state.Layout{Grid: w.Grid, Panes: w.Panes, Active: w.Active, Sync: w.Sync, Splits: w.Splits, Drawings: w.Drawings}
}

// SetOpen makes id the open layout: layoutId and its Opened. Only opening, loading, creating and deleting
// a layout call it, never a focus. An id that names no layout changes nothing.
func SetOpen(st *state.State, id string, now time.Time) {
	l, ok := st.Layouts.Get(id)
	if !ok {
		return
	}
	l.Opened = ms(now)
	st.Layouts.Set(id, l)
	st.LayoutID = &id
}

// Save copies id's draft into its entry and drops the draft. A layout without a draft stays as it is.
func Save(st *state.State, id string, now time.Time) {
	l, ok := st.Layouts.Get(id)
	if !ok || l.Draft == nil {
		return
	}
	l.SaveDraft()
	l.Updated = ms(now)
	st.Layouts.Set(id, l)
}

// Discard drops id's draft.
func Discard(st *state.State, id string) {
	l, ok := st.Layouts.Get(id)
	if !ok || l.Draft == nil {
		return
	}
	l.Draft = nil
	st.Layouts.Set(id, l)
}

// NewPane is the pane a grid adds: from's symbol and interval, and a copy of first's indicators and
// strategies (a strategy is a study in that list), without first's chart settings: its type, scale, Look,
// Compare, Drawings, Heights and SyncGroup are not taken. first may be the zero Pane when the layout has no
// panes yet.
func NewPane(first, from state.Pane) state.Pane {
	f, a := state.ClonePane(first), state.ClonePane(from)
	return state.Pane{Symbol: a.Symbol, TF: a.TF, Indicators: f.Indicators}
}
