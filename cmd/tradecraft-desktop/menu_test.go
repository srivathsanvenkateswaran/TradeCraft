package main

import (
	"testing"

	"tradecraft/internal/desktop/macmenu"
	"tradecraft/internal/desktop/shell"
)

// Every item of the menu bar that the app does itself reaches the shell, each as its own command.
func TestEveryMenuCommandIsMapped(t *testing.T) {
	seen := map[shell.Command]macmenu.Command{}
	own := map[macmenu.Command]bool{macmenu.NewTab: true, macmenu.NewWindow: true, macmenu.ReopenTab: true}
	for _, c := range macmenu.All() {
		if own[c] { // the desktop's own: menuDo
			continue
		}
		sc, ok := menuCommands[c]
		if !ok {
			t.Errorf("menu command %d has no shell command", c)
			continue
		}
		if was, ok := seen[sc]; ok {
			t.Errorf("menu commands %d and %d are both shell command %d", was, c, sc)
		}
		seen[sc] = c
	}
	if len(menuCommands)+len(own) != len(macmenu.All()) {
		t.Errorf("%d commands are mapped, the menus have %d", len(menuCommands), len(macmenu.All()))
	}
	for mc, sc := range map[macmenu.Command]shell.Command{
		macmenu.Settings: shell.CmdSettings, macmenu.ThemeDark: shell.CmdThemeDark, macmenu.ThemeLight: shell.CmdThemeLight,
		macmenu.Undo: shell.CmdUndo, macmenu.Redo: shell.CmdRedo, macmenu.Cut: shell.CmdCut, macmenu.Copy: shell.CmdCopy,
		macmenu.Paste: shell.CmdPaste, macmenu.SelectAll: shell.CmdSelectAll,
	} {
		if menuCommands[mc] != sc {
			t.Errorf("menu command %d is shell command %d, want %d", mc, menuCommands[mc], sc)
		}
	}
}
