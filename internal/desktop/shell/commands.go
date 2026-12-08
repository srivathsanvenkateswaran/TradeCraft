package shell

import (
	"sync"
	"sync/atomic"

	"gioui.org/layout"

	"tradecraft/internal/desktop/kit"
	"tradecraft/internal/desktop/theme"
)

// Command is what a menu outside the window, the macOS menu bar, can ask of the shell. The menu's package
// isn't imported here: the caller maps its items to these.
type Command uint8

const (
	CmdSettings   Command = iota // the Settings dialog, which Task 49 builds
	CmdHelp                      // the README, as the main menu's Help
	CmdUndo                      // the Edit menu's six work on the text field with the keyboard, and do
	CmdRedo                      // nothing without one: Undo and Redo are the field's own until stage 2's
	CmdCut                       // undo stack
	CmdCopy                      //
	CmdPaste                     //
	CmdSelectAll                 //
	CmdThemeDark                 // the dark theme, checked while it is on screen
	CmdThemeLight                // the light theme, the same
)

// commands is what the shell keeps for Do, Enabled and Checked, which run on the menu's thread.
type commands struct {
	mu     sync.Mutex
	queued []Command

	dark atomic.Bool // the dark theme is on screen
}

// Do asks for c to be done. It may be called on any goroutine: c runs at the start of the next frame, which
// Do asks for once.
func (s *Shell) Do(c Command) {
	s.cmds.mu.Lock()
	s.cmds.queued = append(s.cmds.queued, c)
	s.cmds.mu.Unlock()
	s.cfg.Wake()
}

// Enabled is whether c can be chosen. It may be called on any goroutine and doesn't wait.
//
// AppKit's menu takes the key equivalent of a disabled item and drops it (macmenu's
// TestADisabledItemTakesItsKey): ⌘Z on a disabled Undo wouldn't reach the field. So the Edit menu's items are
// always enabled and do nothing when no field has the keyboard, as nothing else in 1b reads those keys.
// Settings waits for Task 49's dialog.
func (s *Shell) Enabled(c Command) bool { return c != CmdSettings }

// Checked is whether c has a check mark: the theme on screen does. It may be called on any goroutine.
func (s *Shell) Checked(c Command) bool {
	switch c {
	case CmdThemeDark:
		return s.cmds.dark.Load()
	case CmdThemeLight:
		return !s.cmds.dark.Load()
	}
	return false
}

// runCommands does what Do was asked, at the start of a frame after the keys.
func (s *Shell) runCommands(gtx layout.Context) {
	s.cmds.mu.Lock()
	queued := s.cmds.queued
	s.cmds.queued = nil
	s.cmds.mu.Unlock()
	for _, c := range queued {
		switch c {
		case CmdSettings:
			s.openSettings(gtx)
		case CmdHelp:
			s.cfg.OpenURL(helpURL)
		case CmdUndo:
			s.focus.Do(gtx, kit.EditUndo)
		case CmdRedo:
			s.focus.Do(gtx, kit.EditRedo)
		case CmdCut:
			s.focus.Do(gtx, kit.EditCut)
		case CmdCopy:
			s.focus.Do(gtx, kit.EditCopy)
		case CmdPaste:
			s.focus.Do(gtx, kit.EditPaste)
		case CmdSelectAll:
			s.focus.Do(gtx, kit.EditSelectAll)
		case CmdThemeDark:
			s.setTheme(theme.Dark.Name)
		case CmdThemeLight:
			s.setTheme(theme.Light.Name)
		}
	}
}

// openSettings opens the Settings dialog. Task 49 builds it; until then there is nothing to open, and
// Enabled keeps the menu's item disabled.
func (s *Shell) openSettings(gtx layout.Context) {}
