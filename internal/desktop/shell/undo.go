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
	Label   string // "move trendline"
	Symbol  string
	Changes []drawings.Change // nil for a view entry
	View    *viewChange       // Task D43 and D67 fill it
	// Indicators is the pane's indicators before and after, for an entry of Remove's that took them
	// (Task D25): undo writes the first back and redo the second, in the update of the drawings.
	Indicators *[2][]state.Indicator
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

// undoKeys is the shortcuts of Undo and Redo on the system goos: ⌘Z and ⌘Y on a Mac, as measured (12, 25.1),
// and Ctrl+Z and Ctrl+Y elsewhere (P). In a page goos is the visitor's system.
func undoKeys(goos string) (undo, redo kit.Shortcut) {
	mod := key.ModCtrl
	if goos == "darwin" || goos == "ios" {
		mod = key.ModCommand
	}
	return kit.Shortcut{Mods: mod, Key: "Z"}, kit.Shortcut{Mods: mod, Key: "Y"}
}

// undoKey does what a press of e asks of the stack, and reports whether it was Undo's or Redo's key.
func (s *Shell) undoKey(e key.Event) bool {
	u, r := undoKeys(s.cfg.GOOS)
	switch {
	case e.Name == key.Name(u.Key) && e.Modifiers == u.Mods:
		s.undo()
	case e.Name == key.Name(r.Key) && e.Modifiers == r.Mods:
		s.redo()
	default:
		return false
	}
	return true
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
