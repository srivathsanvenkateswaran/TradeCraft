package shell

import (
	"image"
	"strings"
	"testing"

	"tradecraft/internal/version"
)

// The exit check of the shell's part of stage 5's PR 2 (installed copies): About TradeCraft and the update
// switch are main-menu rows of their own, nothing was registered twice, and a desktop shell has both while a
// page has About only.
func TestExitInstalled(t *testing.T) {
	for _, id := range []string{"about", "updates"} {
		if _, ok := menuRowsOf(MenuMain).find(id); !ok {
			t.Errorf("the main menu has no row %q", id)
		}
	}
	for _, c := range registryConflicts {
		if strings.Contains(c, `"about"`) || strings.Contains(c, `"updates"`) {
			t.Errorf("registered twice: %s", c)
		}
	}
	var set []bool
	ts, _ := updateShell(t, nil, &set)
	press(t, ts.w, "Main menu")
	button(t, ts.w, "Check for updates")
	press(t, ts.w, "About TradeCraft")
	ts.w.Frame()
	if !ts.saw("Version " + version.Short()) {
		t.Error("the desktop's About dialog doesn't show the version")
	}
	page := openTestShellWith(t, "", &memPrefs{}, image.Pt(1280, 800), 1, func(_ *fakeData, c *Config) { c.Web = true })
	waitForLoad(t, page.Shell, page.w, page.data)
	press(t, page.w, "Main menu")
	button(t, page.w, "About TradeCraft")
	if _, ok := page.w.FindButton("Check for updates"); ok {
		t.Error("the page has the update switch")
	}
}
