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
	menu kit.Menu
	id   string
}

// The menu's rows.
const (
	menuLock     = "Lock"
	menuUnlock   = "Unlock"
	menuRemove   = "Remove"
	menuSettings = "Settings…"
)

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
	m.menu = kit.Menu{Context: true, Items: []kit.MenuItem{
		{Label: lock},
		{Label: menuRemove, Keys: kit.Shortcut{Key: string(key.NameDeleteBackward)}},
		{},
		{Label: menuSettings},
	}}
	p := s.regions.chart.Min.Add(at)
	m.menu.OpenAt(&s.host, image.Rectangle{Min: p, Max: p})
}

// drawMenuEvents does what a row of the menu was picked for.
func (s *Shell) drawMenuEvents(gtx layout.Context) {
	m := &s.dmenu
	for {
		i, ok := m.menu.Picked(gtx)
		if !ok {
			break
		}
		if i < 0 || i >= len(m.menu.Items) {
			continue
		}
		switch m.menu.Items[i].Label {
		case menuLock, menuUnlock:
			s.toolbarAction("lock", m.id)
		case menuRemove:
			s.toolbarAction("remove", m.id)
		case menuSettings:
			s.openDrawSettings(m.id)
		}
	}
}

// drawMenuWatch closes the menu when its drawing isn't on the chart any more.
func (s *Shell) drawMenuWatch() {
	m := &s.dmenu
	if m.menu.IsOpen(&s.host) && indexOf(s.shown.Drawings, m.id) < 0 {
		m.menu.Close(&s.host)
	}
}
