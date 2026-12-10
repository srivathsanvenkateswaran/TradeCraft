package main

import (
	"tradecraft/internal/desktop/macmenu"
	"tradecraft/internal/desktop/shell"
)

// menuCommands is the shell's command for each item of the macOS menu bar that the app does itself. Quit,
// Hide, Minimize and Toggle full screen are AppKit's.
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

// installMenu gives the app the macOS menu bar, whose items go to sh. The functions run on AppKit's main
// thread: Do only queues the command for the window's next frame, and Enabled and Checked read what the
// shell noted, so none of them waits for the window's goroutine. Elsewhere it does nothing.
func installMenu(sh *shell.Shell) {
	macmenu.Install(
		func(c macmenu.Command) {
			if sc, ok := menuCommands[c]; ok {
				sh.Do(sc)
			}
		},
		func(c macmenu.Command) bool {
			sc, ok := menuCommands[c]
			return ok && sh.Enabled(sc)
		},
		func(c macmenu.Command) bool {
			sc, ok := menuCommands[c]
			return ok && sh.Checked(sc)
		},
	)
}
