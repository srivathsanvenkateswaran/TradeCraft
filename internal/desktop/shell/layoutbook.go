package shell

import (
	"strings"
	"time"

	"tradecraft/internal/desktop/kit"
	"tradecraft/internal/desktop/layouts"
	"tradecraft/internal/state"
)

// The book: TradingView's named layouts (Manage layouts, its dialogs and the Save button). Every action is
// one State.Update through internal/desktop/layouts; the store derives the mirror for today's browser
// version after it.
//
// A shell is bound to one layout (Shell.layoutID): Config.LayoutID, else the one open when it started or
// that its page's address named. It shows and edits that layout and no other, whatever another window
// opens meanwhile. Opening, creating or copying a layout here rebinds it and makes that one the state's open
// layout (layoutId); nothing else moves either (decision 1).

// layoutNameKind is what the dialog with a layout's name is for (layoutdialogs.go).
type layoutNameKind uint8

const (
	nameSaveLayout   layoutNameKind = iota // the first save of an Unnamed layout, which names it
	nameRenameLayout                       // another name for the layout
	nameNewLayout                          // a new layout of one chart
)

// boundLayout is the layout a shell bound to id shows: id while st has it, else the open one (st's
// layoutId, or the one opened last), "" for a state without layouts. A layout deleted elsewhere so leaves
// its shells on the one opened instead.
func boundLayout(st *state.State, id string) string {
	if _, ok := st.Layouts.Get(id); ok && id != "" {
		return id
	}
	open, _ := st.OpenLayoutID()
	return open
}

// rebind binds the shell to layout id. It may run inside an update or a View: leaving one layout for
// another only marks that the next sync drops what belonged to the old one's charts (leaveLayout).
func (s *Shell) rebind(id string) {
	if s.layoutID != "" && id != s.layoutID {
		s.book.left = true
	}
	s.layoutID = id
}

// droppedEdit is what a window says of an edit of its layout that another window deleted a moment before.
const droppedEdit = "This layout was deleted in another window, so the change wasn't saved."

// boundOrDropped follows an edit of the shell's layout that layouts.Edit wrote to id: a shell without a layout
// is bound to the one the edit made, and one whose layout is gone, deleted elsewhere before this window's next
// frame, had its edit dropped, which a toast says. The next sync shows the layout opened instead.
func (s *Shell) boundOrDropped(id string) {
	switch {
	case s.layoutID == "":
		s.layoutID = id
	case id == "":
		s.Toast(droppedEdit, kit.Failure, 0)
	}
}

// switchTo binds the shell to another layout that it opens, creates or copies into: also when it showed a
// state without layouts, whose charts' undo steps, maximized chart and dialogs don't belong to the new one.
func (s *Shell) switchTo(id string) {
	if id != s.layoutID {
		s.book.left = true
	}
	s.layoutID = id
}

// leaveLayout drops what belonged to the charts of the layout the shell has left: the undo stack, the
// maximized chart and the dialogs opened for them. sync calls it before it shows the new one's charts.
func (s *Shell) leaveLayout() {
	if !s.book.left {
		return
	}
	s.book.left = false
	s.textLeft() // before the undo stack goes, which a text that is written adds to
	s.book.question.close(s)
	if d := &s.book.name; d.then != nil { // the question's name dialog was about the layout left
		d.then = nil
		d.dialog.Close(&s.host)
	}
	s.undos.Clear()
	for _, sl := range s.slots {
		s.closeDialogsOf(sl)
	}
	// The Settings dialog edited the layout left: it closes, writing nothing, and the next layout isn't
	// previewed with it.
	if s.chartSettings.previewing {
		s.closeChartSettings()
	}
	if s.maximized != nil {
		s.setMaximized(nil)
	}
}

// book is the shell's part of the layouts: what its menu and dialogs keep.
type book struct {
	left bool // the shell was bound to another layout since the last sync
	// asked is the name dialog that askLayoutName opened last (layoutdialogs.go).
	asked layoutNameKind
	// open is the shell's layout as of the last sync, which the header draws from.
	open layouts.Open
	// told is the page's address as Config.OnAddress was last told it, or as the page was opened at.
	told string
	// leave is what the question's answer does to the layout left, in the update that leaves it: Save or
	// Don't save (beforeLeaving). nil for nothing.
	leave  func(st *state.State, now time.Time)
	button saveButton       // savebutton.go
	woven  wovenMenu        // the Manage layouts menu as layoutsMenuItems built it last
	name   layoutNameDialog // layoutdialogs.go
	load   loadDialog       // loaddialog.go
	// question asks before the shell leaves a layout with changes that aren't saved (layoutdialogs.go).
	question leaveQuestion
}

// openLayout opens layout id in this shell: one update that sets layoutId and the layout's opened time, and
// binds the shell to it. No chart is copied anywhere. The layout already shown, or one that isn't there,
// changes nothing.
func (s *Shell) openLayout(id string) {
	if id == "" || id == s.layoutID {
		return
	}
	now := s.cfg.Now()
	s.update(func(st *state.State) {
		if _, ok := st.Layouts.Get(id); !ok {
			return
		}
		s.leaving(st, now)
		layouts.SetOpen(st, id, now)
		s.switchTo(id)
	})
}

// leaving does, in the update that leaves the shell's layout, what the question before it was answered with.
func (s *Shell) leaving(st *state.State, now time.Time) {
	s.textLeaving(st)
	s.replayLeaving(st, now) // its replay, as it is (H2)
	if fn := s.book.leave; fn != nil {
		s.book.leave = nil
		fn(st, now)
	}
}

// shownLayout is the layout the shell shows, as the state has it now.
func (s *Shell) shownLayout() layouts.Open {
	var o layouts.Open
	s.cfg.State.View(func(st *state.State) { o = layouts.OpenOf(st, s.layoutID) })
	return o
}

// saveLayout is Save (⌘S): a layout with a name gets its draft saved, one update; an Unnamed one asks for a
// name first (the save dialog), as TradingView's first save does.
func (s *Shell) saveLayout() {
	if o := s.shownLayout(); !o.Named {
		s.askLayoutName(nameSaveLayout)
		return
	}
	now := s.cfg.Now()
	s.update(func(st *state.State) { layouts.Save(st, s.layoutID, now) })
}

// saveLayoutAs saves what the shell shows under name, in one update. An Unnamed layout is named where it is,
// its draft saved: the first save of a state without layouts makes its one entry. A named one is left as it
// was last saved, and a new layout with its working copy is made, opened and bound. While another tab shows the named
// one, its draft stays for that tab.
func (s *Shell) saveLayoutAs(name string) {
	name = strings.TrimSpace(name)
	if name == "" {
		return
	}
	now, elsewhere := s.cfg.Now(), s.layoutElsewhere()
	s.update(func(st *state.State) {
		id := s.layoutID
		if _, ok := st.Layouts.Get(id); !ok || id == "" {
			id = layouts.Ensure(st, now)
		}
		if !layouts.OpenOf(st, id).Named {
			layouts.Save(st, id, now)
			layouts.Rename(st, id, name, now)
			layouts.SetOpen(st, id, now)
			s.rebind(id)
			return
		}
		s.textLeaving(st)
		s.replayLeaving(st, now) // the replay as it is, which the new layout starts with too
		l, _ := layouts.WorkingCopy(st, id)
		if !elsewhere {
			layouts.Discard(st, id)
		}
		s.switchTo(layouts.Create(st, l, name, now))
	})
}

// renameLayout gives the shell's layout another name, in one update. An empty name changes nothing.
func (s *Shell) renameLayout(name string) {
	name = strings.TrimSpace(name)
	if name == "" {
		return
	}
	now := s.cfg.Now()
	s.update(func(st *state.State) {
		id := s.layoutID
		if _, ok := st.Layouts.Get(id); !ok || id == "" {
			id = layouts.Ensure(st, now)
			s.rebind(id)
		}
		layouts.Rename(st, id, name, now)
	})
}

// copyName is the name of a copy of a layout called name (P until [A]: "<name> copy").
func copyName(name string) string { return name + " copy" }

// copyLayout is Make a copy: a new layout with the shell's working copy, its indicators' uids kept, named
// after it, opened and bound, in one update. The layout copied keeps what it has, its draft too.
func (s *Shell) copyLayout() {
	now := s.cfg.Now()
	s.update(func(st *state.State) {
		id := s.layoutID
		if _, ok := st.Layouts.Get(id); !ok || id == "" {
			id = layouts.Ensure(st, now)
		}
		s.textLeaving(st)
		s.replayLeaving(st, now) // the replay as it is, which the copy starts with too
		l, _ := layouts.WorkingCopy(st, id)
		s.switchTo(layouts.Create(st, l, copyName(layouts.OpenOf(st, id).Name), now))
	})
}

// newLayout is Create new layout: a layout called name ("" for an Unnamed one) with one chart of the active
// chart's symbol and interval (P until [A]), opened and bound, in one update.
func (s *Shell) newLayout(name string) {
	sym, tf := s.cur().shown.Symbol, s.cur().shown.TF
	grid := "s"
	now := s.cfg.Now()
	s.update(func(st *state.State) {
		if !st.HasLayouts() {
			layouts.Ensure(st, now) // the charts shown so far stay, as an Unnamed layout
		}
		s.leaving(st, now)
		active := 0
		l := state.Layout{Grid: &grid, Panes: []state.Pane{{Symbol: &sym, TF: &tf}}, Active: &active}
		s.switchTo(layouts.Create(st, l, strings.TrimSpace(name), now))
	})
}

// deleteLayout takes layout id out of the state, in one update. When it was the open layout the one used
// most recently of the others opens; when it was the last, an Unnamed layout with its charts takes its place
// (layouts.Delete). A shell bound to it is bound to the one that opens.
func (s *Shell) deleteLayout(id string) {
	now := s.cfg.Now()
	s.update(func(st *state.State) {
		if _, ok := st.Layouts.Get(id); !ok {
			return
		}
		layouts.Delete(st, id, now)
		if id == s.layoutID {
			s.rebind(boundLayout(st, ""))
		}
	})
}

// recentLayouts is at most n layouts by the time they were last opened, newest first: recently used, not
// recently changed.
func (s *Shell) recentLayouts(n int) []layouts.Open {
	var out []layouts.Open
	s.cfg.State.View(func(st *state.State) { out = layouts.Recent(st, n) })
	return out
}
