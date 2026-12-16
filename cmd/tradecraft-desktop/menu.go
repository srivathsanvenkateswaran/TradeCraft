package main

import (
	"sync/atomic"

	"tradecraft/internal/desktop/macmenu"
	"tradecraft/internal/desktop/pages"
	"tradecraft/internal/desktop/shell"
)

// menuCommands is the shell's command for each item of the macOS menu bar that a tab's shell does. New tab,
// New window and Reopen closed tab are the desktop's own (menuDo); Quit, Hide, Minimize and Toggle full
// screen are AppKit's.
var menuCommands = map[macmenu.Command]shell.Command{
	macmenu.Settings:    shell.CmdSettings,
	macmenu.ThemeSystem: shell.CmdThemeSystem,
	macmenu.ThemeDark:   shell.CmdThemeDark,
	macmenu.ThemeLight:  shell.CmdThemeLight,
	macmenu.Undo:        shell.CmdUndo,
	macmenu.Redo:        shell.CmdRedo,
	macmenu.Cut:         shell.CmdCut,
	macmenu.Copy:        shell.CmdCopy,
	macmenu.Paste:       shell.CmdPaste,
	macmenu.SelectAll:   shell.CmdSelectAll,
	macmenu.About:       shell.CmdAbout,
}

// installMenu gives the app the macOS menu bar, whose items go to the shown tab of the window that last had
// the keyboard. The functions run on AppKit's main thread: Do only queues the command for that window's next
// frame, and Enabled and Checked read what the shell noted, so none of them waits for a window's goroutine.
// Elsewhere it does nothing.
//
// cur is the desktop, nil while the first run's screen shows: then every item that is the app's is off.
func installMenu(cur *atomic.Pointer[desktop]) {
	macmenu.Install(func(c macmenu.Command) {
		if d := cur.Load(); d != nil {
			d.menuDo(c)
		}
	}, func(c macmenu.Command) bool {
		d := cur.Load()
		return d != nil && d.menuEnabled(c)
	}, func(c macmenu.Command) bool {
		d := cur.Load()
		return d != nil && d.menuChecked(c)
	})
}

func (d *desktop) menuDo(c macmenu.Command) {
	// The tabs' commands wait while the window's question is open, as its keys do.
	switch c {
	case macmenu.NewTab:
		if w := d.focused(); w != nil {
			w.post(func() {
				if !w.host.Modal() {
					w.newTab()
				}
			})
		} else {
			d.newWindow(nil) // a Mac without a window: a new tab needs one
		}
		return
	case macmenu.NewWindow:
		if w := d.focused(); w != nil {
			w.post(func() {
				if !w.host.Modal() {
					d.newWindow(w)
				}
			})
		} else {
			d.newWindow(nil)
		}
		return
	case macmenu.ReopenTab:
		if w := d.focused(); w != nil {
			w.post(func() {
				if !w.host.Modal() {
					d.reopenTab()
				}
			})
		} else {
			d.reopenTab()
		}
		return
	}
	if w := d.focused(); w != nil && w.pageShown.Load() {
		d.pageCommand(w, c)
		return
	}
	if sc, ok := menuCommands[c]; ok {
		if sh := d.focusedShell(); sh != nil {
			sh.Do(sc)
		}
	}
}

// pageEdits is the page's command for each item of the Edit menu.
var pageEdits = map[macmenu.Command]pages.EditOp{
	macmenu.Undo: pages.EditUndo, macmenu.Redo: pages.EditRedo, macmenu.Cut: pages.EditCut,
	macmenu.Copy: pages.EditCopy, macmenu.Paste: pages.EditPaste, macmenu.SelectAll: pages.EditSelectAll,
}

// pageCommand is a command of the menu bar while window w shows a page. A chart tab that is out of sight
// takes none: it would do it at its next frame, long after. The Edit menu's go to the page, when it takes
// them (pages.Editor). Settings… and the themes are the charts': they show the window's last chart tab
// and act there.
func (d *desktop) pageCommand(w *deskWindow, c macmenu.Command) {
	if op, ok := pageEdits[c]; ok {
		w.post(func() {
			if t := w.shown(); t != nil && t.isPage() && !w.host.Modal() {
				t.pt.ops = append(t.pt.ops, op)
			}
		})
		return
	}
	sc, ok := menuCommands[c]
	if !ok {
		return
	}
	w.post(func() {
		if w.gone || w.host.Modal() {
			return
		}
		for i, t := range w.tabs {
			if t == w.lastChart {
				w.show(i)
				if sh := w.shell(); sh != nil {
					sh.Do(sc)
				}
				return
			}
		}
	})
}

// pageEnabled is whether command c is enabled while window w shows a page, and pageChecked whether it is
// ticked.
func (d *desktop) pageEnabled(w *deskWindow, c macmenu.Command) bool {
	if op, ok := pageEdits[c]; ok {
		return w.pageCan.Load()&(1<<op) != 0
	}
	_, ok := menuCommands[c]
	return ok && w.lastSh.Load() != nil
}

func (d *desktop) pageChecked(w *deskWindow, c macmenu.Command) bool {
	sc, ok := menuCommands[c]
	if _, edit := pageEdits[c]; edit || !ok {
		return false
	}
	sh := w.lastSh.Load()
	return sh != nil && sh.Checked(sc)
}

func (d *desktop) menuEnabled(c macmenu.Command) bool {
	switch c {
	case macmenu.NewTab, macmenu.NewWindow:
		return !d.quitting()
	case macmenu.ReopenTab:
		return d.canReopen()
	}
	if w := d.focused(); w != nil && w.pageShown.Load() {
		return d.pageEnabled(w, c)
	}
	sc, ok := menuCommands[c]
	sh := d.focusedShell()
	return ok && sh != nil && sh.Enabled(sc)
}

func (d *desktop) menuChecked(c macmenu.Command) bool {
	if w := d.focused(); w != nil && w.pageShown.Load() {
		return d.pageChecked(w, c)
	}
	sc, ok := menuCommands[c]
	sh := d.focusedShell()
	return ok && sh != nil && sh.Checked(sc)
}
