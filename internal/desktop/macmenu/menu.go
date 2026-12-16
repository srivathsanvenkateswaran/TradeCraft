// Package macmenu is the app's menu bar on macOS: TradingView Desktop's menus, with TradeCraft's name.
// Elsewhere a window has no menu bar, and Install does nothing.
//
// The menus are TradingView Desktop's (its MainMenuService.buildTopBarMenu, read from the app bundle on
// 2026-12-08): the app menu, Edit, Window and View, in that order, with their items and key equivalents.
// About TradeCraft, first as on any Mac, opens the app's own dialog (stage 5), not AppKit's about panel.
// What TradeCraft hasn't built isn't there: Zoom, New tab, New window, the undo of a closed tab, Open link
// from clipboard. Hide others has no ⌥⌘H, which stage 2 gives to Hide all drawings
// (decision 19).
//
// An item is either one of the app's commands, which Install's handle runs, or an action of AppKit's own
// (terminate:, hide:, ...), which AppKit sends to the first responder as for any Mac app. So Quit goes
// through NSApplication's terminate: and the quit package's applicationShouldTerminate:.
package macmenu

import "strings"

// Command is an item of the menus that the app does itself.
type Command uint8

const (
	none Command = iota // an item that is an action of AppKit's, a submenu or a line

	Settings    // Settings… ⌘,
	ThemeSystem // Color theme ▸ System, checked while the window follows the system
	ThemeDark   // Color theme ▸ Dark, checked while the theme is dark and not followed
	ThemeLight  // Color theme ▸ Light
	Undo        // ⌘Z
	Redo        // ⇧⌘Z
	Cut         // ⌘X
	Copy        // ⌘C
	Paste       // ⌘V
	SelectAll   // ⌘A
	NewTab      // New tab ⌘T
	NewWindow   // New window ⌘N
	ReopenTab   // Reopen closed tab ⇧⌘T, enabled while a tab was closed in this run
	About       // About TradeCraft, the app's own dialog in the focused window's shown tab

	end
)

// All is every command of the menus.
func All() []Command {
	var all []Command
	for c := none + 1; c < end; c++ {
		all = append(all, c)
	}
	return all
}

// item is a row of a menu: a command, an AppKit action (a selector's name), a submenu, or a line when it
// has no title.
type item struct {
	Title  string
	Key    string // the key equivalent, a lower-case letter or ","; "" for none
	Mods   string // the modifiers with Key, as a Mac prints them: "⌘", "⇧⌘", "⌃⌘"
	Cmd    Command
	Action string
	Sub    []item
}

func (it item) line() bool { return it.Title == "" }

// menu is one of the menu bar's menus. Windows marks the one that the system lists the windows in.
type menu struct {
	Title   string
	Items   []item
	Windows bool
}

// bar is the menu bar. Electron gives an item with a role but no accelerator the role's key: that is where
// Undo's to Toggle full screen's come from, and the reason Settings… and Quit have theirs written out in
// TradingView's code.
var bar = []menu{
	{Title: "TradeCraft", Items: []item{
		{Title: "About TradeCraft", Cmd: About},
		{},
		{Title: "Settings…", Key: ",", Mods: "⌘", Cmd: Settings},
		{},
		{Title: "New tab", Key: "t", Mods: "⌘", Cmd: NewTab},
		{Title: "New window", Key: "n", Mods: "⌘", Cmd: NewWindow},
		{Title: "Reopen closed tab", Key: "t", Mods: "⇧⌘", Cmd: ReopenTab},
		{},
		{Title: "Color theme", Sub: []item{
			{Title: "System", Cmd: ThemeSystem},
			{Title: "Dark", Cmd: ThemeDark},
			{Title: "Light", Cmd: ThemeLight},
		}},
		{},
		{Title: "Quit", Key: "q", Mods: "⌘", Action: "terminate:"},
	}},
	{Title: "Edit", Items: []item{
		{Title: "Undo", Key: "z", Mods: "⌘", Cmd: Undo},
		{Title: "Redo", Key: "z", Mods: "⇧⌘", Cmd: Redo},
		{},
		{Title: "Cut", Key: "x", Mods: "⌘", Cmd: Cut},
		{Title: "Copy", Key: "c", Mods: "⌘", Cmd: Copy},
		{Title: "Paste", Key: "v", Mods: "⌘", Cmd: Paste},
		{Title: "Select all", Key: "a", Mods: "⌘", Cmd: SelectAll},
	}},
	{Title: "Window", Windows: true, Items: []item{
		{Title: "Hide TradeCraft", Key: "h", Mods: "⌘", Action: "hide:"},
		{Title: "Hide others", Action: "hideOtherApplications:"},
		{Title: "Minimize", Key: "m", Mods: "⌘", Action: "performMiniaturize:"},
	}},
	{Title: "View", Items: []item{
		{Title: "Toggle full screen", Key: "f", Mods: "⌃⌘", Action: "toggleFullScreen:"},
	}},
}

// modifiers is AppKit's NSEventModifierFlags.
type modifiers uint64

const (
	modShift   modifiers = 1 << 17
	modControl modifiers = 1 << 18
	modOption  modifiers = 1 << 19
	modCommand modifiers = 1 << 20
)

// keyEquivalent is the item's key equivalent as AppKit takes it: a letter with Shift is the capital letter
// with the other modifiers. AppKit matches that with a press of Shift and the letter, and prints the ⇧; it
// doesn't match a small letter with Shift in the mask (TestAKeyEquivalentRunsItsCommand).
func (it item) keyEquivalent() (string, modifiers) {
	k, m := it.Key, maskOf(it.Mods)
	if m&modShift != 0 && len(k) == 1 && 'a' <= k[0] && k[0] <= 'z' {
		k, m = strings.ToUpper(k), m&^modShift
	}
	return k, m
}

// maskOf is the modifier mask of a key equivalent written as a Mac prints it.
func maskOf(mods string) modifiers {
	var m modifiers
	for _, r := range mods {
		switch r {
		case '⇧':
			m |= modShift
		case '⌃':
			m |= modControl
		case '⌥':
			m |= modOption
		case '⌘':
			m |= modCommand
		}
	}
	return m
}
