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
	CmdSettings Command = iota // the Settings dialog (settings.go)
	// CmdHelp opens the README, as the main menu's Help does. No menu sends it on the Mac, where
	// TradingView Desktop has no Help menu.
	CmdHelp
	CmdUndo        // the Edit menu's six work on the text field with the keyboard; without one, Undo and
	CmdRedo        // Redo are the drawings' undo stack's (undo.go) and the others do nothing
	CmdCut         //
	CmdCopy        //
	CmdPaste       //
	CmdSelectAll   //
	CmdThemeDark   // the dark theme, checked while it is on screen
	CmdThemeLight  // the light theme, the same
	CmdThemeSystem // follow the system's appearance (desktopsettings.go), checked while it is followed
	CmdAbout       // the About dialog (about.go)
)

// commands is what the shell keeps for Do, Enabled and Checked, which run on the menu's thread.
type commands struct {
	mu     sync.Mutex
	queued []Command

	dark atomic.Bool // the dark theme is on screen
	// system is whether the window follows the system's appearance, as the preferences have it.
	system atomic.Bool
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
// Settings… is too: chosen while a dialog is open, it does nothing.
func (s *Shell) Enabled(c Command) bool { return true }

// Checked is whether c has a check mark: the theme on screen does. It may be called on any goroutine.
func (s *Shell) Checked(c Command) bool {
	switch c {
	case CmdThemeSystem:
		return s.cmds.system.Load()
	case CmdThemeDark:
		return !s.cmds.system.Load() && s.cmds.dark.Load()
	case CmdThemeLight:
		return !s.cmds.system.Load() && !s.cmds.dark.Load()
	}
	return false
}

// Dark is whether the dark theme is on screen, as of the last frame, whether the state or the system chose it. It
// may be called on any goroutine.
func (s *Shell) Dark() bool { return s.cmds.dark.Load() }

// runCommands does what Do was asked, at the start of a frame after the keys.
func (s *Shell) runCommands(gtx layout.Context) {
	s.cmds.mu.Lock()
	queued := s.cmds.queued
	s.cmds.queued = nil
	s.cmds.mu.Unlock()
	for _, c := range queued {
		switch c {
		case CmdSettings:
			s.openChartSettings()
		case CmdHelp:
			s.cfg.OpenURL(helpURL)
		case CmdUndo: // the field's, with a field that has the keyboard; else the drawings' stack, but under an open popup
			if !s.focus.Do(gtx, kit.EditUndo) && !s.host.Any() {
				s.undo()
			}
		case CmdRedo:
			if !s.focus.Do(gtx, kit.EditRedo) && !s.host.Any() {
				s.redo()
			}
		case CmdCut:
			s.focus.Do(gtx, kit.EditCut)
		case CmdCopy:
			s.focus.Do(gtx, kit.EditCopy)
		case CmdPaste:
			s.focus.Do(gtx, kit.EditPaste)
		case CmdSelectAll:
			s.focus.Do(gtx, kit.EditSelectAll)
		case CmdThemeSystem:
			s.pickSystem()
		case CmdThemeDark:
			s.pickTheme(theme.Dark.Name)
		case CmdThemeLight:
			s.pickTheme(theme.Light.Name)
		case CmdAbout:
			s.openAbout()
		}
	}
}
