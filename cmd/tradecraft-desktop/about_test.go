package main

import (
	"testing"

	"tradecraft/internal/desktop/macmenu"
)

// The menu bar's About TradeCraft opens the dialog in the shown tab of the window that has the keyboard, and
// in no other; with no window it is off.
func TestTheMacMenuOpensAbout(t *testing.T) {
	d, _, screens, _ := twoDesk(t)
	d.setFocus(d.wins[1])
	if !d.menuEnabled(macmenu.About) {
		t.Fatal("About TradeCraft is off with a window open")
	}
	d.menuDo(macmenu.About)
	for _, s := range screens {
		s.Frame()
		s.Frame()
	}
	if _, ok := screens[1].Find("Open-source licences"); !ok {
		t.Error("the focused window shows no About dialog")
	}
	if _, ok := screens[0].Find("Open-source licences"); ok {
		t.Error("the other window shows the About dialog too")
	}
}
