package shell

import (
	"encoding/json"
	"slices"
	"strings"

	"tradecraft/internal/desktop/drawings"
	"tradecraft/internal/desktop/layouts"
	"tradecraft/internal/state"
)

// Drawings' three sync modes (H1): off, a drawing on one chart of one layout; in layout, on every chart of its
// symbol in the layout; global, on every chart of every layout, which is all today's browser version knows and
// shows. A chart shows its own drawings, its layout's of its symbol and the global ones of its symbol, in that
// order, one above the other; hit testing, selection and the toolbar treat them as one list, and each edit
// writes back the list a drawing is kept in and no other.

// drawScope is where a drawing is kept.
type drawScope uint8

const (
	scopeChart  drawScope = iota // sync off: layouts[id].panes[i].drawings, this chart alone
	scopeLayout                  // in layout: layouts[id].drawings[symbol], every chart of the symbol in the layout
	scopeGlobal                  // global: the top-level drawings[symbol], every chart of every layout, and today's browser
)

// The values of settings.drawingsSync, the mode of new drawings: global when absent (P until [A]: the default
// of a new account wasn't seen; 31.8 found drawOnAllChartsMode 1 in a visitor's profile).
const (
	syncOff    = "off"
	syncLayout = "layout"
	syncGlobal = "global"
)

// scopeOfSetting is the scope of new drawings that settings.drawingsSync says.
func scopeOfSetting(st *state.State) drawScope {
	if st.Settings != nil && st.Settings.DrawingsSync != nil {
		switch *st.Settings.DrawingsSync {
		case syncOff:
			return scopeChart
		case syncLayout:
			return scopeLayout
		}
	}
	return scopeGlobal
}

// symbolKey is the key that a chart's own drawing keeps its symbol in: the chart's list has every symbol's,
// and a drawing shows on its own symbol's bars only. One without it shows on every symbol of the chart.
const symbolKey = "symbol"

// ownSymbol is the symbol a chart's own drawing is for, "" for none.
func ownSymbol(d state.Drawing) string {
	var sym string
	if raw, ok := d.Extra[symbolKey]; ok {
		json.Unmarshal(raw, &sym)
	}
	return sym
}

// withSymbol is d with its symbol, as a chart's own drawing keeps it.
func withSymbol(d state.Drawing, sym string) state.Drawing {
	if ownSymbol(d) == sym {
		return d
	}
	raw, _ := json.Marshal(sym)
	extra := make(map[string]json.RawMessage, len(d.Extra)+1)
	for k, v := range d.Extra {
		extra[k] = v
	}
	extra[symbolKey] = raw
	d.Extra = extra
	return d
}

// withoutSymbol is d without the symbol key, as the layout's and the global lists keep it: they are by symbol.
func withoutSymbol(d state.Drawing) state.Drawing {
	if _, ok := d.Extra[symbolKey]; !ok {
		return d
	}
	extra := make(map[string]json.RawMessage, len(d.Extra))
	for k, v := range d.Extra {
		if k != symbolKey {
			extra[k] = v
		}
	}
	if len(extra) == 0 {
		extra = nil
	}
	d.Extra = extra
	return d
}

// copyList is a copy of list that shares nothing with it, and its JSON.
func copyList(list []state.Drawing) ([]state.Drawing, string) {
	if list == nil {
		return nil, ""
	}
	return drawingsOf(&state.State{Drawings: oneList(list)}, "")
}

// oneList is an object of drawings with list under "".
func oneList(list []state.Drawing) *state.Ordered[[]state.Drawing] {
	o := state.NewOrdered[[]state.Drawing]()
	o.Set("", list)
	return o
}

// scopeLists is the three lists of sym that the chart of pane p of the shell's layout shows, as st has them:
// the chart's own of the symbol, the layout's working copy's and the global ones. They share st's drawings.
func (s *Shell) scopeLists(st *state.State, p int, sym string) (lists [3][]state.Drawing) {
	if pane := paneIn(st, s.layoutID, p); pane != nil {
		for _, d := range pane.Drawings {
			if o := ownSymbol(d); o == "" || o == sym {
				lists[scopeChart] = append(lists[scopeChart], d)
			}
		}
	}
	if st.HasLayouts() {
		if l, ok := st.Layouts.Get(boundLayout(st, s.layoutID)); ok {
			lists[scopeLayout], _ = l.Working().Drawings.Get(sym)
		}
	}
	lists[scopeGlobal], _ = st.Drawings.Get(sym)
	return lists
}

// readDrawings is the one list of sym that the chart of pane p shows, a copy, with where each drawing is kept by
// its id (the first list that has it), and the list's JSON with the scopes, which tells a change. Each element is
// as its list keeps it: a chart's own drawing has its "symbol".
func (s *Shell) readDrawings(st *state.State, p int, sym string) (list []state.Drawing, scopes map[string]drawScope, as string) {
	lists := s.scopeLists(st, p, sym)
	scopes = map[string]drawScope{}
	var parts []string
	for sc, l := range lists {
		c, js := copyList(l)
		for _, d := range c {
			if d.ID != nil {
				if _, seen := scopes[*d.ID]; !seen {
					scopes[*d.ID] = drawScope(sc)
				}
			}
			list = append(list, d)
		}
		parts = append(parts, js)
	}
	return list, scopes, strings.Join(parts, "|")
}

// elemJSON is one drawing's JSON as its list writes it, which tells an element without an id of its own from
// another.
func elemJSON(d state.Drawing) string {
	_, js := copyList([]state.Drawing{d})
	return js
}

// writeDrawings writes list, the one list of sym of the chart of pane p, back into the three. Each element goes
// to the list it came from: a drawing by its id when that id is in one place only, and an element without such an
// id (none, one that two lists have, an element that isn't a drawing) by being the same as one of the lists' own.
// override moves the drawings it names, and puts back the ones it names that aren't there; a new drawing goes
// where settings.drawingsSync says. A drawing that joins the chart's own list gets its symbol, and one that
// leaves it loses it. A list that is as it was isn't written. It runs in an update.
//
// With the shell's layout deleted elsewhere, a change of the chart's or the layout's list has nowhere to go. Then none
// of the three is written, so that a drawing on its way from the global list into one of them stays where it is;
// a toast says so, and writeDrawings is false.
func (s *Shell) writeDrawings(st *state.State, p int, sym string, list []state.Drawing, override map[string]drawScope) bool {
	type old struct {
		js   string
		id   string
		sc   drawScope
		used bool
	}
	was := s.scopeLists(st, p, sym)
	var olds []*old
	count := map[string]int{}
	byID := map[string]drawScope{}
	for sc, l := range was {
		for _, d := range l {
			o := &old{js: elemJSON(d), sc: drawScope(sc)}
			if d.ID != nil {
				o.id = *d.ID
				count[o.id]++
				byID[o.id] = drawScope(sc)
			}
			olds = append(olds, o)
		}
	}
	def := scopeOfSetting(st)
	var split [3][]state.Drawing
	for _, d := range list {
		id := ""
		if d.ID != nil {
			id = *d.ID
		}
		sc, from, known := def, def, false
		if id != "" && count[id] == 1 {
			sc, from, known = byID[id], byID[id], true
		} else {
			js := elemJSON(d)
			for _, o := range olds {
				if !o.used && o.js == js && o.id == id {
					o.used, sc, from, known = true, o.sc, o.sc, true
					break
				}
			}
			if !known && id != "" {
				for _, o := range olds {
					if !o.used && o.id == id {
						o.used, sc, from, known = true, o.sc, o.sc, true
						break
					}
				}
			}
		}
		if to, ok := override[id]; ok && id != "" {
			sc = to
		}
		switch {
		case sc == scopeChart && (!known || from != scopeChart) && ownSymbol(d) == "":
			d = withSymbol(d, sym)
		case sc != scopeChart && known && from == scopeChart:
			d = withoutSymbol(d)
		}
		split[sc] = append(split[sc], d)
	}
	same := func(sc drawScope) bool {
		_, a := copyList(was[sc])
		_, b := copyList(split[sc])
		return a == b
	}
	if (!same(scopeLayout) || !same(scopeChart)) && s.layoutGone(st) {
		return false
	}
	if !same(scopeGlobal) {
		if st.Drawings == nil {
			st.Drawings = state.NewOrdered[[]state.Drawing]()
		}
		st.Drawings.Set(sym, emptyNotNil(split[scopeGlobal]))
	}
	if !same(scopeLayout) {
		list := emptyNotNil(split[scopeLayout])
		id := layouts.Edit(st, s.layoutID, s.cfg.Now(), func(l *state.Layout) {
			if l.Drawings == nil {
				l.Drawings = state.NewOrdered[[]state.Drawing]()
			}
			l.Drawings.Set(sym, list)
		})
		s.boundOrDropped(id)
	}
	if !same(scopeChart) {
		own := split[scopeChart]
		s.editPane(st, p, func(pane *state.Pane) {
			var kept []state.Drawing
			for _, d := range pane.Drawings {
				if o := ownSymbol(d); o != "" && o != sym {
					kept = append(kept, d)
				}
			}
			pane.Drawings = append(kept, own...)
		})
	}
	return true
}

// emptyNotNil is list, or an empty one for none: a symbol whose drawings all went keeps its key, as the
// browser writes it.
func emptyNotNil(list []state.Drawing) []state.Drawing {
	if list == nil {
		return []state.Drawing{}
	}
	return list
}

// scopeFrom is where a drawing is kept, for an undo entry: where scopes has it, else where new drawings go.
func scopeFrom(st *state.State, scopes map[string]drawScope) func(id string) drawScope {
	def := scopeOfSetting(st)
	return func(id string) drawScope {
		if sc, ok := scopes[id]; ok {
			return sc
		}
		return def
	}
}

// scopesOf is the scopes of the drawings that cs change, as they were before or are after.
func scopesOf(cs []drawings.Change, before, after map[string]drawScope) map[string]drawScope {
	var out map[string]drawScope
	for _, c := range cs {
		if c.ID == "" {
			continue
		}
		sc, ok := before[c.ID]
		if !ok {
			sc, ok = after[c.ID]
		}
		if ok {
			if out == nil {
				out = map[string]drawScope{}
			}
			out[c.ID] = sc
		}
	}
	return out
}

// scopeMove is an undo entry's move of a drawing from one list to another.
type scopeMove struct {
	ID       string
	From, To drawScope
}

// setDrawingScope moves the drawing id of sl's chart to scope to, keeping its id and everything else of it: one
// update and one undo entry. "Sync globally" moves it into the global list, and so out of the layout's or the
// chart's; one moved out of the global list leaves the other layouts.
func (s *Shell) setDrawingScope(sl *slot, id string, to drawScope) {
	run := func() {
		sym, p := s.shown.Symbol, s.shown.Pane
		var move *scopeMove
		s.update(func(st *state.State) {
			list, scopes, _ := s.readDrawings(st, p, sym)
			from, ok := scopes[id]
			if !ok || from == to {
				return
			}
			// It goes on top of the list it joins (P).
			if i := indexOf(list, id); i >= 0 {
				d := list[i]
				list = append(slices.Delete(list, i, i+1), d)
			}
			if s.writeDrawings(st, p, sym, list, map[string]drawScope{id: to}) {
				move = &scopeMove{ID: id, From: from, To: to}
			}
		})
		if move != nil {
			s.pushUndo(undoEntry{Label: "sync drawing", Symbol: sym, Moved: move})
		}
	}
	if !s.onSlot(sl, run) {
		run()
	}
}

// applyMove takes a move between scopes back, or does it again, in an update: false when the drawing isn't
// where the move left it.
func (s *Shell) applyMove(st *state.State, p int, sym string, m *scopeMove, back bool) bool {
	from, to := m.From, m.To
	if back {
		from, to = to, from
	}
	list, scopes, _ := s.readDrawings(st, p, sym)
	if sc, ok := scopes[m.ID]; !ok || sc != from {
		return false
	}
	return s.writeDrawings(st, p, sym, list, map[string]drawScope{m.ID: to})
}

// drawingScope is where the drawing id of the chart the shell works on is kept.
func (s *Shell) drawingScope(id string) drawScope {
	sc := scopeGlobal
	s.cfg.State.View(func(st *state.State) {
		_, scopes, _ := s.readDrawings(st, s.shown.Pane, s.shown.Symbol)
		if x, ok := scopes[id]; ok {
			sc = x
		}
	})
	return sc
}

// setDrawingsSync sets the mode of new drawings, settings.drawingsSync: one update. It moves no drawing.
func (s *Shell) setDrawingsSync(mode string) {
	s.update(func(st *state.State) {
		if st.Settings == nil {
			st.Settings = &state.Settings{}
		}
		st.Settings.DrawingsSync = &mode
	})
}

// drawingsSync is the mode of new drawings as the state has it.
func (s *Shell) drawingsSync() string {
	mode := syncGlobal
	s.cfg.State.View(func(st *state.State) {
		switch scopeOfSetting(st) {
		case scopeChart:
			mode = syncOff
		case scopeLayout:
			mode = syncLayout
		}
	})
	return mode
}

// symbolsWithDrawings is every symbol that the chart of pane p has drawings of in any of the three lists.
func (s *Shell) symbolsWithDrawings(st *state.State, p int) []string {
	syms := st.Drawings.Keys()
	add := func(k string) {
		if !slices.Contains(syms, k) {
			syms = append(syms, k)
		}
	}
	if st.HasLayouts() {
		if l, ok := st.Layouts.Get(boundLayout(st, s.layoutID)); ok {
			for _, k := range l.Working().Drawings.Keys() {
				add(k)
			}
		}
	}
	if pane := paneIn(st, s.layoutID, p); pane != nil {
		for _, d := range pane.Drawings {
			if o := ownSymbol(d); o != "" {
				add(o)
			}
		}
	}
	return syms
}
