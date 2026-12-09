package shell

import (
	"gioui.org/io/key"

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
	Label    string // "move trendline"
	Symbol   string
	Changes  []drawings.Change // nil for a view entry
	View     *viewChange       // Task D43 and D67 fill it
	Interval *intervalChange   // a change of interval: the window's, not a symbol's
	// Indicators is the pane's indicators before and after, for an entry of Remove's that took them
	// (Task D25): undo writes the first back and redo the second, in the update of the drawings.
	Indicators *[2][]state.Indicator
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

// viewChange is a change of the view that can be undone (Tasks D43 and D67).
type viewChange struct{}

// pushUndo adds e, and drops what could be redone.
func (s *Shell) pushUndo(e undoEntry) { s.undos.Push(e) }

// undo takes back the latest entry that can still be taken back. An entry none of whose changes apply any
// more, as one of a drawing the other window removed, is dropped and the one before it tried. It is false
// with nothing to undo.
func (s *Shell) undo() bool { return s.step(true) }

// redo does again the entry undo took back last.
func (s *Shell) redo() bool { return s.step(false) }

func (s *Shell) step(back bool) bool {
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
		if e.Interval != nil { // the window's: no symbol, no toast
			tf := e.Interval.After
			if back {
				tf = e.Interval.Before
			}
			s.setTf(tf)
			return true
		}
		if s.applyEntry(e, back) {
			if e.Symbol != s.shown.Symbol {
				verb := "Redid"
				if back {
					verb = "Undid"
				}
				s.host.Toast(verb+" "+e.Label+" on "+ticker(e.Symbol), kit.Info)
			}
			return true
		}
		s.undos.Drop()
	}
}

// applyEntry applies e's changes back or forth in one update of e's symbol, and is false when none applied:
// then nothing is written.
func (s *Shell) applyEntry(e undoEntry, back bool) bool {
	done := 0
	s.update(func(st *state.State) {
		if e.Indicators != nil {
			if p := activePane(st); p >= 0 {
				inds := e.Indicators[1]
				if back {
					inds = e.Indicators[0]
				}
				st.Panes[p].Indicators = cloneIndicators(inds)
				done++
			}
		}
		list, _ := drawingsOf(st, e.Symbol)
		out, n := drawings.Apply(list, e.Changes, back)
		if n == 0 {
			return
		}
		done += n
		if st.Drawings == nil {
			st.Drawings = state.NewOrdered[[]state.Drawing]()
		}
		st.Drawings.Set(e.Symbol, out)
	})
	return done > 0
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

// undoTip is the Undo or Redo button's tooltip: its name with the entry's label and the shortcut, as
// TradingView's aria-label "Undo invert scale" reads, or the plain name while there is nothing.
func (s *Shell) undoTip(back bool) kit.Tip {
	u, r := undoKeys(s.cfg.GOOS)
	name, keys := "Redo", r
	e, ok := s.undos.CanRedo()
	if back {
		name, keys = "Undo", u
		e, ok = s.undos.CanUndo()
	}
	if !ok {
		return kit.Tip{Name: name}
	}
	return kit.Tip{Name: name + " " + e.Label, Keys: keys}
}
