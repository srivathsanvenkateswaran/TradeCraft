package shell

import (
	"bytes"
	"slices"

	"gioui.org/io/key"

	"tradecraft/internal/desktop/chart"
	"tradecraft/internal/desktop/drawings"
	"tradecraft/internal/desktop/kit"
	"tradecraft/internal/state"
)

// Undo and redo of the window's drawing edits (design, "Undo in TradeCraft"; measurements 25.1 and 2's rows 9
// and 10). Each edit that editDrawings writes is an entry; undo applies its changes back in one State.Update
// on its symbol, redo forth. The stack is the window's, isn't saved, and nothing clears it but closing the
// window.

// undoEntry is one edit to take back.
type undoEntry struct {
	Label  string // "move trendline"
	Symbol string
	// Slot is the id of the chart the entry was made on (slot.go). A view, a scale, an interval and an
	// indicator's removal belong to that chart, not to a symbol: with two charts of one symbol only the slot
	// says which. Undo of one whose chart is gone drops it and tries the next. A drawing's entry goes by its
	// symbol, on whichever chart shows it, but for a chart's own drawings, which go with their chart (withoutChart).
	Slot    uint64
	Changes []drawings.Change // nil for a view entry
	View    *viewChange       // Task D43 and D67 fill it
	// Scales is a change of how the scales are set: the price scale's, an indicator pane's, the panes' heights
	// (Tasks D66 and D67). Its symbol is Symbol, and Interval its interval: on other bars it is dropped.
	Scales   *scaleChange
	Interval *intervalChange // a change of interval: the window's, not a symbol's
	// Indicators is what an entry of Remove's took from the pane (Task D25), which undo puts back and redo
	// takes again, in the update of the drawings.
	Indicators *removedIndicators
	// Applied is an indicator template's or the layout rows' replacement of a chart's indicators (PR 9), which
	// undo puts back as it was and redo does again.
	Applied []appliedPart
	// Others is the changes of other symbols' drawings in the same update: those in the panes of indicators
	// that went (paneDrawingsGone).
	Others map[string][]drawings.Change
	// Scopes is where each drawing that the changes name was kept (H1): its own chart's list, the layout's or
	// the global one, which undo puts it back into. The chart's own is that of the entry's slot.
	Scopes map[string]drawScope
	// Moved is a drawing's move between those lists (setDrawingScope).
	Moved *scopeMove
}

// paneDrawingsGone takes out of st the drawings in the panes of the indicators uids, on every symbol and from
// each of the three lists the chart shows (H1), as TradingView removes a pane's drawings with its indicator
// (P: not tried with drawings on another symbol). It returns the changes of sym's drawings and those of the
// others, and where each drawing taken was kept, for undo.
func (s *Shell) paneDrawingsGone(st *state.State, uids []string, sym string) (own []drawings.Change, others map[string][]drawings.Change, scopes map[string]drawScope) {
	if len(uids) == 0 {
		return nil, nil, nil
	}
	p := s.shown.Pane
	for _, k := range s.symbolsWithDrawings(st, p) {
		list, was, _ := s.readDrawings(st, p, k)
		kept := slices.DeleteFunc(slices.Clone(list), func(d state.Drawing) bool { return d.Pane != nil && slices.Contains(uids, *d.Pane) })
		cs := drawings.Diff(list, kept)
		if len(cs) == 0 {
			continue
		}
		if !s.writeDrawings(st, p, k, kept, nil) {
			continue
		}
		for id, sc := range scopesOf(cs, was, nil) {
			if scopes == nil {
				scopes = map[string]drawScope{}
			}
			scopes[id] = sc
		}
		if k == sym {
			own = cs
			continue
		}
		if others == nil {
			others = map[string][]drawings.Change{}
		}
		others[k] = cs
	}
	return own, others, scopes
}

// uidsOf is the uids of inds.
func uidsOf(inds []state.Indicator) []string {
	var out []string
	for _, in := range inds {
		if in.UID != nil {
			out = append(out, *in.UID)
		}
	}
	return out
}

// removedIndicators is the indicators that Remove took from the pane, each with its place in the list then,
// and whether it took the volume, which the state keeps as settings.volume. Undo and redo go by their uids,
// so an indicator added or changed since stays as it is.
type removedIndicators struct {
	Inds   []state.Indicator
	At     []int
	Volume bool  // the volume was shown, and Remove turned it off
	Was    *bool // settings.volume before, which undo puts back
	// HiddenRow is that the volume was hidden with the legend's eye, its row kept with Show, and Remove took
	// the row: the window's (studies.volumeRow), which undo gives back.
	HiddenRow bool
}

// volumeShown is whether st shows the volume: settings.volume, true when it isn't set.
func volumeShown(st *state.State) bool {
	return st.Settings == nil || st.Settings.Volume == nil || *st.Settings.Volume
}

// applyRemoved puts r back into pane p of the shell's layout in st, back, or takes it out again, and returns how many things it changed.
// A p out of range, as for a chart that is gone, leaves the panes as they are.
func (s *Shell) applyRemoved(r *removedIndicators, st *state.State, back bool, p int) int {
	n := 0
	if pane := paneIn(st, s.layoutID, p); p >= 0 && pane != nil {
		inds, k := r.apply(cloneIndicators(pane.Indicators), back)
		if k > 0 {
			if inds == nil {
				inds = []state.Indicator{}
			}
			s.editPane(st, p, func(pane *state.Pane) { pane.Indicators = inds })
			n += k
		}
	}
	if r.Volume && volumeShown(st) != back {
		if st.Settings == nil {
			st.Settings = &state.Settings{}
		}
		if back {
			st.Settings.Volume = clonePtr(r.Was)
		} else {
			off := false
			st.Settings.Volume = &off
		}
		n++
	}
	return n
}

// clonePtr is a copy of p, nil for nil.
func clonePtr(p *bool) *bool {
	if p == nil {
		return nil
	}
	v := *p
	return &v
}

// sameIndicator is whether a and b are the same entry of the pane: the same uid, or both without one and
// alike.
func sameIndicator(a, b state.Indicator) bool {
	if a.UID != nil || b.UID != nil {
		return a.UID != nil && b.UID != nil && *a.UID == *b.UID
	}
	return a.ID != nil && b.ID != nil && *a.ID == *b.ID && bytes.Equal(a.Params, b.Params)
}

// apply puts r's indicators back into inds, back, each where it was or at the end, unless the pane has it;
// or takes them out of inds again. It returns the list and how many it put or took.
func (r *removedIndicators) apply(inds []state.Indicator, back bool) ([]state.Indicator, int) {
	n := 0
	for i, in := range r.Inds {
		k := slices.IndexFunc(inds, func(x state.Indicator) bool { return sameIndicator(x, in) })
		switch {
		case back && k < 0:
			inds = slices.Insert(inds, min(r.At[i], len(inds)), cloneIndicators([]state.Indicator{in})...)
			n++
		case !back && k >= 0:
			inds = slices.Delete(inds, k, k+1)
			n++
		}
	}
	return inds, n
}

// intervalChange is a change of the chart's interval, an undo step on TradingView ("change resolution",
// measurements 30.6).
type intervalChange struct{ Before, After string }

// pickTf shows the chart on interval tf as the user picked it, from the header's menu, its interval buttons
// or the interval box, and pushes an undo entry "change resolution" when the interval changed. A range tab
// sets the interval as part of its range and pushes nothing (P: not tried); neither does undo.
func (s *Shell) pickTf(tf string) {
	before := s.shown.TF
	s.setTf(tf)
	if after := s.shown.TF; after != before {
		s.pushUndo(undoEntry{Label: "change resolution", Interval: &intervalChange{before, after}})
	}
}

// viewChange is a change of the view that can be undone (Tasks D43 and D67): the views before and after it,
// and what it did to the list of zooms to step back from (zoom.go): 1 for a zoom, which added a view, −1 for
// Zoom out, which took one, 0 for another change.
type viewChange struct {
	Before, After chart.ViewState
	Zooms         int
}

// scaleChange is how the scales were set before a change and after it, on the bars of an interval.
type scaleChange struct {
	Before, After chart.ScaleState
	TF            string
}

// scalesEntry is the undo entry of a change of the scales from before to what the chart has now, labelled as
// TradingView's stack labels it: "scale price", "invert scale", or none for a pane's height (30.6).
func (s *Shell) scalesEntry(label string, before chart.ScaleState) {
	after := s.chart.Scales()
	if after.Same(before) {
		return
	}
	s.pushUndo(undoEntry{Label: label, Symbol: s.shown.Symbol, Scales: &scaleChange{Before: before, After: after, TF: s.shown.TF}})
}

// viewEdit runs fn, a change of the price scale, and pushes an undo entry labelled label when it changed how the
// scales are set (Task D67). Each of ⌥I, ⌥L, ⌥P, the axis's A and L and the price scale's menu's rows is one.
func (s *Shell) viewEdit(label string, fn func()) {
	before := s.chart.Scales()
	fn()
	s.scalesEntry(label, before)
}

// The labels of TradingView's undo stack for the price scale's changes (measurements 12 and 30.6). Indexed to
// 100 and Regular weren't read: ours (P).
const (
	undoInvert  = "invert scale"
	undoLog     = "toggle log scale"
	undoPercent = "toggle percentage scale"
	undoAuto    = "toggle auto scale"
	undoIndexed = "indexed scale"
	undoRegular = "regular scale"
)

// applyScales takes a change of the scales back, or does it again, and saves the pane's keys as the toggles do.
// It is false for a change made on other bars, which is dropped.
func (s *Shell) applyScales(e undoEntry, back bool) bool {
	c := e.Scales
	// A pane's height is the layout's (decision 26), and its step goes with it to any symbol; the price scale's
	// belong to their bars.
	if (e.Symbol != s.shown.Symbol || c.TF != s.shown.TF) && !c.Before.HeightsOnly(c.After) {
		return false
	}
	from, to := c.Before, c.After
	if back {
		from, to = to, from
	}
	s.chart.ApplyScales(from, to)
	s.saveScale()
	if c.Before.HeightsOnly(c.After) {
		s.saveHeights()
	}
	return true
}

// pushUndo adds e, and drops what could be redone.
func (s *Shell) pushUndo(e undoEntry) {
	if e.Slot == 0 {
		e.Slot = s.slot.id
	}
	s.undos.Push(e)
}

// undo takes back the latest entry that can still be taken back. An entry none of whose changes apply any
// more because its drawing is gone, removed by the other window, is dropped and the one before it tried.
// One that another window's later change stands in the way of, as a move of a drawing that was moved again
// there, is dropped too, since what another window did since is never taken back with it (drawings.Apply);
// but then undo stops and a toast says so, and the entry before it waits for the next ⌘Z: the user asked
// for one step back, the one the button named, and not for an older one in its place. It is false with
// nothing to undo.
func (s *Shell) undo() bool { return s.step(true) }

// redo does again the entry undo took back last.
func (s *Shell) redo() bool { return s.step(false) }

func (s *Shell) step(back bool) bool {
	// What the text box on the chart has is written first, and so is the first thing undo takes back. A new
	// drawing whose box is empty, open or left with Esc, is the top of TradingView's stack ("create text"):
	// undo takes it away and nothing else.
	b := &s.text
	if back && (b.left != nil || s.pendingText() && b.field.Text() == "") {
		s.closeTextBox(true)
		s.dropLeftText()
		return true
	}
	s.closeTextBox(true)
	s.dropLeftText()
	for {
		var e undoEntry
		var ok bool
		if back {
			e, ok = s.undos.Undo()
		} else {
			e, ok = s.undos.Redo()
		}
		if !ok {
			return false
		}
		sl := s.slotByID(e.Slot)
		if sl == nil && (e.View != nil || e.Interval != nil || e.Scales != nil) { // its chart is gone
			s.undos.Drop()
			continue
		}
		if sl == nil {
			if e, ok = e.withoutChart(); !ok {
				s.undos.Drop()
				continue
			}
		}
		if e.View != nil { // the chart's view: nothing is written
			s.within(sl, func() { s.applyView(e.View, back) })
			return true
		}
		if e.Interval != nil { // the chart's: no symbol, no toast
			tf := e.Interval.After
			if back {
				tf = e.Interval.Before
			}
			if tf == sl.shown.TF { // there already, as after another window picked it: as an entry that applies nothing
				s.undos.Drop()
				continue
			}
			s.within(sl, func() { s.setTf(tf) })
			return true
		}
		if e.Scales != nil {
			applied := false
			s.within(sl, func() { applied = s.applyScales(e, back) })
			if !applied {
				s.undos.Drop()
				continue
			}
			return true
		}
		applied, blocked := s.applyEntry(e, back)
		if applied {
			if e.Symbol != "" && e.Symbol != s.shown.Symbol { // the pane's indicators alone have no symbol
				verb := "Redid"
				if back {
					verb = "Undid"
				}
				s.host.Toast(verb+" "+e.Label+" on "+ticker(e.Symbol), kit.Info)
			}
			return true
		}
		s.undos.Drop()
		// A step of drawings that did nothing did nothing because of another window: it changed the drawing
		// (blocked) or removed it. Either way undo stops there and says so, rather than taking back the step
		// before it, which the user didn't ask for.
		if blocked || len(e.Changes) > 0 || len(e.Others) > 0 {
			verb := "redo"
			if back {
				verb = "undo"
			}
			where := ""
			if e.Symbol != "" && e.Symbol != s.shown.Symbol {
				where = " on " + ticker(e.Symbol)
			}
			why := "removed"
			if blocked {
				why = "changed"
			}
			s.host.Toast("Can't "+verb+" "+e.Label+where+": it was "+why+" in another window", kit.Info)
			return true
		}
	}
}

// withoutChart is e without its changes of the own drawings of a chart that is gone: on another chart they would be
// that one's. ok is false when those were all of it.
func (e undoEntry) withoutChart() (left undoEntry, ok bool) {
	had := len(e.Changes) > 0 || len(e.Others) > 0 || e.Moved != nil
	kept := func(cs []drawings.Change) []drawings.Change {
		return slices.DeleteFunc(slices.Clone(cs), func(c drawings.Change) bool {
			sc, known := e.Scopes[c.ID]
			return known && sc == scopeChart
		})
	}
	e.Changes = kept(e.Changes)
	others := map[string][]drawings.Change{}
	for sym, cs := range e.Others {
		if cs = kept(cs); len(cs) > 0 {
			others[sym] = cs
		}
	}
	e.Others = others
	if e.Moved != nil && (e.Moved.From == scopeChart || e.Moved.To == scopeChart) {
		e.Moved = nil
	}
	has := len(e.Changes) > 0 || len(e.Others) > 0 || e.Moved != nil || e.Indicators != nil || len(e.Applied) > 0
	return e, has || !had
}

// applyEntry applies e's changes back or forth in one update of e's symbol. applied is false when none
// applied: then nothing is written, and blocked says whether that is because of what another window did to
// a drawing that is still there (drawings.Try).
func (s *Shell) applyEntry(e undoEntry, back bool) (applied, blocked bool) {
	done, stopped := 0, 0
	// An indicator's removal goes back into the pane of the chart it was taken from; when that chart is gone,
	// only its drawings and the volume do.
	sl, pane := s.slotByID(e.Slot), -1
	if sl == nil {
		sl = s.slot
	} else {
		pane = sl.shown.Pane
	}
	s.update(func(st *state.State) {
		if e.Indicators != nil {
			done += s.applyRemoved(e.Indicators, st, back, pane)
			if r := e.Indicators; r.HiddenRow && pane >= 0 && !volumeShown(st) && sl.studies.volumeRow != back {
				sl.studies.volumeRow = back // the sync after the update shows the row, or takes it
				done++
			}
		}
		for i := range e.Applied {
			n, b := s.applyPart(st, &e.Applied[i], back)
			done, stopped = done+n, stopped+b
		}
		p := sl.shown.Pane
		apply := func(sym string, cs []drawings.Change) {
			n, b := s.tryDrawings(st, p, sym, cs, e.Scopes, back)
			done, stopped = done+n, stopped+b
		}
		if e.Moved != nil && s.applyMove(st, p, e.Symbol, e.Moved, back) {
			done++
		}
		if len(e.Changes) > 0 {
			apply(e.Symbol, e.Changes)
		}
		for sym, cs := range e.Others {
			apply(sym, cs)
		}
	})
	return done > 0, stopped > 0
}

// tryDrawings applies the changes cs of sym's drawings, on chart pane p, back or forth, inside the update st:
// the drawings that come back go into the list they were taken from. It returns how many changes applied and
// how many another window's later change stopped.
func (s *Shell) tryDrawings(st *state.State, p int, sym string, cs []drawings.Change, kept map[string]drawScope, back bool) (done, stopped int) {
	list, scopes, _ := s.readDrawings(st, p, sym)
	returning := map[string]drawScope{}
	for id, sc := range kept {
		if _, there := scopes[id]; !there {
			returning[id] = sc
		}
	}
	out, n, b := drawings.Try(list, cs, back)
	if n == 0 {
		return 0, b
	}
	if !s.writeDrawings(st, p, sym, out, returning) {
		return 0, b
	}
	return n, b
}

// applyPart takes back or does again what an apply did to one chart, inside the update st: its indicators by
// uid, so that one added or changed since stays, and its drawings. A chart
// that is gone has its part skipped.
func (s *Shell) applyPart(st *state.State, part *appliedPart, back bool) (done, stopped int) {
	sl := s.slotByID(part.Slot)
	if sl == nil {
		return 0, 0
	}
	s.within(sl, func() {
		p := s.shown.Pane
		pane := paneIn(st, s.layoutID, p)
		if pane == nil {
			return
		}
		out, in := part.After, part.Before
		if !back {
			out, in = part.Before, part.After
		}
		// What the change put in is kept as it is now, so that redo brings back a later change to it.
		for i := range out {
			if j := slices.IndexFunc(pane.Indicators, func(x state.Indicator) bool { return sameIndicator(x, out[i]) }); j >= 0 {
				out[i] = cloneIndicators(pane.Indicators[j : j+1])[0]
			}
		}
		list, changed := swapByUID(pane.Indicators, out, in)
		if changed {
			if back && part.BeforeNil && len(list) == 0 {
				list = nil
			}
			s.editPane(st, p, func(pn *state.Pane) { pn.Indicators = list })
			done++
		}
		n, b := 0, 0
		if len(part.Changes) > 0 {
			n, b = s.tryDrawings(st, p, part.Symbol, part.Changes, part.Scopes, back)
			done, stopped = done+n, stopped+b
		}
		for sym, cs := range part.Others {
			n, b = s.tryDrawings(st, p, sym, cs, part.Scopes, back)
			done, stopped = done+n, stopped+b
		}
	})
	return done, stopped
}

// undoKeys is the shortcuts of Undo and Redo on the system goos, from bindings: ⌘Z and ⌘Y on a Mac, as
// measured (12, 25.1), and Ctrl+Z and Ctrl+Y elsewhere (P). In a page goos is the visitor's system.
func undoKeys(goos string) (undo, redo kit.Shortcut) {
	for _, b := range bindings {
		k := b.Keys
		if k.Mods.Contain(key.ModShortcut) {
			k.Mods = k.Mods&^key.ModShortcut | shortcutMod(goos)
		}
		switch b.Cmd {
		case cmdUndo:
			undo = k
		case cmdRedo:
			redo = k
		}
	}
	return undo, redo
}

// pendingText is whether a new Text or Note isn't written yet, its box open or left empty with Esc: the top
// of TradingView's stack, "create text", which undo takes away and nothing else (step).
func (s *Shell) pendingText() bool {
	b := &s.text
	return b.left != nil || b.open && b.pending
}

// canUndo is what undo would take back: the stack's top entry, or before it a new Text that isn't written
// yet, as the entry that step makes of it, which is on no stack: "create text", or "change text text" once it has words. The header's Undo button and its tooltip ask it, so
// that the button does what ⌘Z does.
func (s *Shell) canUndo() (undoEntry, bool) {
	if s.pendingText() {
		raw := s.text.raw
		if s.text.left != nil {
			raw = *s.text.left
		}
		label := "create " + toolName(raw)
		if s.text.left == nil && s.text.field.Text() != "" {
			label = "change " + toolName(raw) + " text" // undo writes the Text and takes its words back first (30.6)
		}
		return undoEntry{Label: label, Symbol: s.shown.Symbol}, true
	}
	return s.undos.CanUndo()
}

// undoTip is the Undo or Redo button's tooltip: its name with the entry's label and the shortcut, as
// TradingView's aria-label "Undo invert scale" reads, or the plain name while there is nothing.
func (s *Shell) undoTip(back bool) kit.Tip {
	u, r := undoKeys(s.cfg.GOOS)
	name, keys := "Redo", r
	e, ok := s.undos.CanRedo()
	if back {
		name, keys = "Undo", u
		e, ok = s.canUndo()
	}
	if !ok {
		return kit.Tip{Name: name}
	}
	if e.Label == "" { // a pane's height dragged, which TradingView's stack doesn't name (30.6)
		return kit.Tip{Name: name, Keys: keys}
	}
	return kit.Tip{Name: name + " " + e.Label, Keys: keys}
}
