package main

import (
	"tradecraft/internal/desktop/macmenu"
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
}

// installMenu gives the app the macOS menu bar, whose items go to the shown tab of the window that last had
// the keyboard. The functions run on AppKit's main thread: Do only queues the command for that window's next
// frame, and Enabled and Checked read what the shell noted, so none of them waits for a window's goroutine.
// Elsewhere it does nothing.
func installMenu(d *desktop) {
	macmenu.Install(d.menuDo, d.menuEnabled, d.menuChecked)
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
	if sc, ok := menuCommands[c]; ok {
		if sh := d.focusedShell(); sh != nil {
			sh.Do(sc)
		}
	}
}

func (d *desktop) menuEnabled(c macmenu.Command) bool {
	switch c {
	case macmenu.NewTab, macmenu.NewWindow:
		return !d.quitting()
	case macmenu.ReopenTab:
		return d.canReopen()
	}
	sc, ok := menuCommands[c]
	sh := d.focusedShell()
	return ok && sh != nil && sh.Enabled(sc)
}

func (d *desktop) menuChecked(c macmenu.Command) bool {
	sc, ok := menuCommands[c]
	sh := d.focusedShell()
	return ok && sh != nil && sh.Checked(sc)
}
