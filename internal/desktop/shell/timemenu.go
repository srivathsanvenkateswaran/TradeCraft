package shell

import (
	"image"

	"gioui.org/unit"

	"tradecraft/internal/desktop/icons"
	"tradecraft/internal/desktop/kit"
)

// The time scale's right-click menu (measurements 10 and 30.9): "Time zone" with its submenu, a line, "More
// settings…" with the gear. Session breaks aren't built and aren't shown. The submenu has the zones of the
// clock's menu (bottombar.go), in its order, the current one ticked; a pick does what it does there. It opens
// beside the menu, 264 dp wide. A drawing's points are UTC: the zone changes the axis's labels and a selected
// drawing's time labels, and moves no drawing.

// The menu's width and its submenu's (30.9).
const (
	timeMenuWidth unit.Dp = 162
	zoneMenuWidth unit.Dp = 264
)

const menuTimeZone = "Time zone"

// openTimeMenu is a right click on the time axis at at, a place in the chart in px.
func (s *Shell) openTimeMenu(at image.Point) {
	s.markZones()
	var zones []kit.MenuItem
	var picks []func()
	for i, it := range s.bottom.zoneMenu.Items {
		zones = append(zones, kit.MenuItem{Label: it.Label, Checked: it.Checked, Radio: true})
		utc := i == zoneUTC
		picks = append(picks, func() {
			if utc != s.shown.UTC {
				s.setUTC(utc)
			}
		})
	}
	items := []kit.MenuItem{
		{Label: menuTimeZone, Sub: zones, SubWidth: zoneMenuWidth},
		{},
		{Label: menuMoreSets, Icon: icons.Settings},
	}
	s.openChartMenuAt(timeScaleMenu, timeMenuWidth, items, []func(){nil, nil, s.openChartSettings}, at)
	s.cmenu.subs = map[int][]func(){0: picks}
}
