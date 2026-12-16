package shell

import (
	"image"
	"slices"
	"testing"
)

// The exit check of the frame (stage 4, PR 7). The frame shows nothing by itself: the tables hold only
// what stage 3 had, registered by its own files, and a window on them is stage 3's. Each later pull request
// adds its rows in its own files, and its own exit check in a file beside this one.
func TestExitFrame(t *testing.T) {
	ids := func(rows []regRow[railPage]) (out []string) {
		for _, r := range rows {
			out = append(out, r.id)
		}
		return out
	}
	// The pages and tabs that are registered are listed here by the pull request that adds them.
	if got, want := ids(railPages.rows), []string{"watchlist", "alerts"}; !slices.Equal(got, want) {
		t.Errorf("the rail's pages are %v, want %v", got, want)
	}
	if n := len(bottomTabs.rows); n != 0 {
		t.Errorf("%d bottom-panel tabs are registered", n)
	}
	var sources []string
	for _, r := range pickerSources.rows {
		sources = append(sources, r.id)
	}
	if want := []string{"scripts", "technicals"}; !slices.Equal(sources, want) {
		t.Errorf("the Indicators dialog's sources are %v, want %v", sources, want)
	}
	if len(registryConflicts) != 0 {
		t.Errorf("registered twice: %v", registryConflicts)
	}

	ts := openTestShell(t, "", &memPrefs{}, image.Pt(1280, 800), 1)
	waitForLoad(t, ts.Shell, ts.w, ts.data)
	ts.w.Frame()
	r := ts.regions
	if r.chart != image.Rect(56, 42, 930, 761) || r.bottom != image.Rect(56, 761, 930, 800) || r.side != image.Rect(934, 42, 1234, 800) ||
		r.rail != image.Rect(1235, 42, 1280, 800) || !r.panel.Empty() || !ts.over.rect.Empty() {
		t.Errorf("the window's regions aren't stage 3's: %+v", r)
	}
	if len(ts.side.buttons) != 1 || ts.bottomOpen() != "" || !ts.watchShown() {
		t.Errorf("the window has %d rail buttons, the bottom panel on %q, the watchlist %v", len(ts.side.buttons), ts.bottomOpen(), ts.watchShown())
	}
	if !ts.headerItemRect("trade").Empty() || len(ts.header.shownItems(afterSettings)) != 0 {
		t.Error("the header has something right of Settings")
	}
	// A watchlist row's right-click menu and the bottom panel open on nothing.
	ts.openBottom("tester")
	ts.w.Frame()
	if !ts.regions.panel.Empty() {
		t.Error("a tab nobody registered opened the bottom panel")
	}
	// Nothing was written for any of it.
	ts.Close()
	if b, n := ts.mem.saved(); n != 0 && len(b) > 2 {
		t.Errorf("the preferences were written: %s", b)
	}
}
