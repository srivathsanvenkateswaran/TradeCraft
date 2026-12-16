package shell

import (
	"image"
	"strconv"
	"testing"

	"gioui.org/layout"

	"tradecraft/internal/desktop/kit"
)

// An open rail page and an open bottom tab that change in every frame rebuild no chart's body: 60 frames of
// both, and the chart has drawn its bars no more often than before (stage 4's budget for a panel that updates).
func TestAPanelUpdateRebuildsNoChart(t *testing.T) {
	n := 0
	changing := func(s *Shell, gtx layout.Context) layout.Dimensions {
		n++
		return s.th.Label(gtx, "frame "+strconv.Itoa(n), kit.Roomy, s.th.Text)
	}
	tryRailPage(t, railPage{ID: "test", Name: "Test page", Order: 20, Layout: changing})
	tryBottomTab(t, bottomTab{ID: "tab", Name: "Test tab", Order: 10, Layout: changing})
	ts := openTestShell(t, "", &memPrefs{}, image.Pt(1280, 800), 1)
	waitForLoad(t, ts.Shell, ts.w, ts.data)
	ts.openRailPage("test")
	ts.openBottom("tab")
	ts.w.Frame()
	ts.w.Frame()
	builds, before := ts.chart.BodyBuilds(), n
	for range 60 {
		ts.w.Frame()
	}
	if n-before != 120 {
		t.Fatalf("the page and the tab were laid out %d times in 60 frames", n-before)
	}
	if got := ts.chart.BodyBuilds() - builds; got != 0 {
		t.Errorf("60 frames of a changing panel built the chart's body %d times", got)
	}
}
