package shell

import (
	"image"

	"gioui.org/io/key"
	"gioui.org/layout"

	"tradecraft/internal/desktop/kit"
)

// A drawing's right-click menu: the rows of the drawing-tools spec's section 2 that are built (until section
// 27 of the measurements has the chart page's own rows and order): Lock, or Unlock for a locked drawing;
// Remove with ⌫; a line; Settings…. They do what the toolbar's buttons do. TradingView's menu surface
// (measurements 10 and 15.1) is kit.Menu's Context look. A right press on a drawing selects it first.

// drawMenu is the menu and the drawing it is for.
type drawMenu struct {
	menu  kit.Menu
	id    string
	woven wovenMenu // the rows as they were opened, with what each does
}

// The menu's rows.
const (
	menuLock     = "Lock"
	menuUnlock   = "Unlock"
	menuRemove   = "Remove"
	menuSettings = "Settings…"
	menuSync     = "Sync"
)

// syncRowsOf is the rows of the scopes, in the drawing's Sync submenu and the globe's menu, with the one
// checked that on is (P until [A]: TradingView's words for them weren't read signed in).
func syncRowsOf(on drawScope) []kit.MenuItem {
	rows := []kit.MenuItem{{Label: "Don't sync"}, {Label: "Sync in layout"}, {Label: "Sync globally"}}
	for i := range rows {
		rows[i].Radio, rows[i].Checked = true, drawScope(i) == on
	}
	return rows
}

// openDrawingMenu opens drawing id's menu at at, a place in the chart in px.
func (s *Shell) openDrawingMenu(id string, at image.Point) {
	d, _, ok := s.toolbarDrawing(id)
	if !ok {
		return
	}
	s.closeToolbarPopups()
	lock := menuLock
	if d.Locked() {
		lock = menuUnlock
	}
	m := &s.dmenu
	m.id = id
	sl := s.slot
	var b menuBuild
	b.add("lock", 10, 1, kit.MenuItem{Label: lock}, func() { s.toolbarAction("lock", id) })
	b.add("remove", 20, 1, kit.MenuItem{Label: menuRemove, Keys: kit.Shortcut{Key: string(key.NameDeleteBackward)}}, func() { s.toolbarAction("remove", id) })
	b.add("sync", 30, 2, kit.MenuItem{Label: menuSync, Sub: syncRowsOf(s.drawingScope(id))}, nil)
	scope := func(to drawScope) func() { return func() { s.setDrawingScope(sl, id, to) } }
	b.sub([]func(){scope(0), scope(1), scope(2)})
	b.add("settings", 40, 3, kit.MenuItem{Label: menuSettings}, func() { s.openDrawSettings(id) })
	c := s.chartCtx()
	c.Drawing = id
	m.woven = s.weave(MenuDrawing, c, &b, false)
	if t := d.Raw.Type; t != nil && (*t == "long" || *t == "short") {
		// A position's menu has the position tool's rows too (Create limit order, stage 4), placed among the
		// drawing's by the orders the rows have here.
		var pos menuBuild
		pos.addAll(nil, m.woven.items, m.woven.acts, m.woven.subs)
		m.woven = s.weave(MenuPositionTool, c, &pos, false)
	}
	m.menu = kit.Menu{Context: true, Items: m.woven.items}
	p := s.rect.Min.Add(at)
	m.menu.OpenAt(&s.host, image.Rectangle{Min: p, Max: p})
}

// drawMenuEvents does what a row of the menu was picked for.
func (s *Shell) drawMenuEvents(gtx layout.Context) {
	m := &s.dmenu
	for {
		i, sub, ok := m.menu.SubPicked(gtx)
		if !ok {
			break
		}
		m.woven.pickSub(i, sub)
	}
	for {
		i, ok := m.menu.Picked(gtx)
		if !ok {
			break
		}
		m.woven.pick(i)
	}
}

// drawMenuWatch closes the menu when its drawing isn't on the chart any more.
func (s *Shell) drawMenuWatch() {
	m := &s.dmenu
	if m.menu.IsOpen(&s.host) && indexOf(s.shown.Drawings, m.id) < 0 {
		m.menu.Close(&s.host)
	}
}
