package shell

import (
	"gioui.org/layout"
	"gioui.org/unit"

	"tradecraft/internal/desktop/drawings"
	"tradecraft/internal/desktop/kit"
)

// The column's menus (measurements 24.4): a group's flyout with its built tools under TradingView's section
// headers, the Cursors flyout, and the toggles' menus. One menu at a time hangs from the button whose strip
// opened it, with its first row level with the button and its left edge 1 dp right of the column; in a
// window too low for it, it moves up to end at the window's bottom. Each tool's row has the toolbar
// button's tooltip, right of the flyout: the design's one addition to TradingView's toolbar.

// flyoutGap is between the column and a flyout: its left edge is at 53 (24.4).
const flyoutGap unit.Dp = 1

// barMenuRow is what a row of a column's menu does: picked, or its switch toggled.
type barMenuRow struct {
	pick   func()
	toggle func()
}

// barMenu is the column's one menu.
type barMenu struct {
	menu  kit.Menu
	owner string                                // the key of the button it hangs from, "" when closed
	build func() ([]kit.MenuItem, []barMenuRow) // its rows, built again in every frame while it is open
	rows  []barMenuRow
}

// flyoutRows is the rows of group g's flyout and what each does: its built tools in the catalogue's order,
// each section's under its header, and a line between sections (the kit draws it above every header but the
// first). A section without a built tool has no header.
func (s *Shell) flyoutRows(g drawings.Group) ([]kit.MenuItem, []barMenuRow) {
	tools, _ := s.groupOf(g)
	var items []kit.MenuItem
	var rows []barMenuRow
	section := ""
	for _, info := range tools {
		if info.Section != section {
			section = info.Section
			items = append(items, kit.MenuItem{Header: section})
			rows = append(rows, barMenuRow{})
		}
		it := kit.MenuItem{Label: info.Name, Icon: toolIcon(info.ID), Tip: s.toolTip(info)}
		if info.Key != "" {
			it.Keys = toolShortcut(*info)
		}
		id := info.ID
		items = append(items, it)
		rows = append(rows, barMenuRow{pick: func() { s.armTool(id) }})
	}
	return items, rows
}

// flyoutItems is the rows of group g's flyout.
func (s *Shell) flyoutItems(g drawings.Group) []kit.MenuItem {
	items, _ := s.flyoutRows(g)
	return items
}

// toggleBarMenu opens the menu that build makes from the column's button key, or closes it if it is open
// from there already.
func (s *Shell) toggleBarMenu(key string, flyout bool, build func() ([]kit.MenuItem, []barMenuRow)) {
	m := &s.bar.menu
	if m.menu.IsOpen(&s.host) && m.owner == key {
		m.menu.Close(&s.host)
		m.owner = ""
		return
	}
	it, ok := s.barItemFor(key)
	if !ok {
		return
	}
	m.owner, m.build = key, build
	m.menu.Items, m.rows = build()
	// Every menu of the column opens right of it; the Hide and Remove menus have text rows (24.4).
	m.menu.Flyout, m.menu.Beside, m.menu.Gap, m.menu.Flush = flyout, !flyout, flyoutGap, true
	m.menu.ToolCard = true
	m.menu.Open(&s.host, it.b)
}

// closeBarMenu closes the column's menu.
func (s *Shell) closeBarMenu() {
	if m := &s.bar.menu; m.menu.IsOpen(&s.host) {
		m.menu.Close(&s.host)
	}
	s.bar.menu.owner = ""
}

// barMenuOpen is whether the column's menu is open from the button key.
func (s *Shell) barMenuOpen(key string) bool {
	m := &s.bar.menu
	return m.owner == key && m.menu.IsOpen(&s.host)
}

// barMenuEvents does what a row of the column's menu was picked or toggled for, and builds an open menu's
// rows again, so that they show what the frame changed (a count, the picked row).
func (s *Shell) barMenuEvents(gtx layout.Context) {
	m := &s.bar.menu
	if m.owner == "" {
		return
	}
	if i, ok := m.menu.Picked(gtx); ok && i < len(m.rows) && m.rows[i].pick != nil {
		m.rows[i].pick()
	}
	for {
		i, ok := m.menu.Toggled(gtx)
		if !ok {
			break
		}
		if i < len(m.rows) && m.rows[i].toggle != nil {
			m.rows[i].toggle()
		}
	}
	if !m.menu.IsOpen(&s.host) {
		m.owner = ""
		return
	}
	m.menu.Items, m.rows = m.build()
}
