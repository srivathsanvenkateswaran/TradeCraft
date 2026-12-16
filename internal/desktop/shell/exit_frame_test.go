package shell

import (
	"image"
	"slices"
	"strings"
	"testing"

	"tradecraft/internal/desktop/pages"
)

// The exit check of the frame (stage 4, PR 7). The frame shows nothing by itself: what it registers is what
// stage 3 had, and a window on that is stage 3's. Each later pull request adds its rows in its own files and
// its own exit check in a file beside this one; nothing here has to change for them.
func TestExitFrame(t *testing.T) {
	// What this pull request and stage 3 registered themselves is there. What later pull requests add is
	// theirs to check, each in its own exit check beside this one: this test doesn't list the tables.
	own := func(file string) bool {
		return strings.Contains(file, "/rail.go:") || strings.Contains(file, "/pickersources.go:")
	}
	var pagesHere, sourcesHere []string
	for _, r := range railPages.rows {
		if own(r.file) {
			pagesHere = append(pagesHere, r.id)
		}
	}
	for _, r := range pickerSources.rows {
		if own(r.file) {
			sourcesHere = append(sourcesHere, r.id)
		}
	}
	if !slices.Equal(pagesHere, []string{"watchlist"}) || !slices.Equal(sourcesHere, []string{"scripts", "technicals"}) {
		t.Errorf("the frame's own rows are the pages %v and the sources %v", pagesHere, sourcesHere)
	}
	if len(registryConflicts) != 0 {
		t.Errorf("registered twice:\n%s", strings.Join(registryConflicts, "\n"))
	}
	if len(pages.Conflicts) != 0 {
		t.Errorf("page kinds registered twice for %v", pages.Conflicts)
	}

	// With the tables as the frame left them, a window is stage 3's: the rail has its one button, there is
	// no bottom panel and no overlay, and nothing was written for any of it. Rows that later files
	// registered are taken out for this part, so that it stays a check of the frame.
	wasPages, wasTabs, wasInits := railPages.rows, bottomTabs.rows, shellInits
	railPages.rows, bottomTabs.rows, shellInits = nil, nil, nil
	for _, r := range wasPages {
		if own(r.file) {
			railPages.rows = append(railPages.rows, r)
		}
	}
	t.Cleanup(func() { railPages.rows, bottomTabs.rows, shellInits = wasPages, wasTabs, wasInits })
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
	if len(ts.header.shownItems(afterSettings)) != 0 {
		t.Error("the header has something right of Settings")
	}
	ts.openBottom("tester")
	ts.w.Frame()
	if !ts.regions.panel.Empty() {
		t.Error("a tab nobody registered opened the bottom panel")
	}
	ts.Close()
	if b, n := ts.mem.saved(); n != 0 && len(b) > 2 {
		t.Errorf("the preferences were written: %s", b)
	}
}
