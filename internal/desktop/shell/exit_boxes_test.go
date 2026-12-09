package shell

import (
	"image"
	"testing"

	"gioui.org/f32"
)

// The exit checks of Rectangle, the three ranges, Measure and Zoom in. The chart's plot is about 1,190 ×
// 690 dp; a click beside a box is 250 dp right of where the click that selects it is, outside it. An
// unselected box's inside isn't a hit, so that click is on a side or an arrow.

func TestExitRectangle(t *testing.T) {
	checkTool(t, toolCase{
		ID:      "rect",
		Presses: []f32.Point{{X: 250, Y: 450}, {X: 550, Y: 250}},
		Handles: 8,
		Squares: 4,
		// Inside, where a selected Rectangle is a hit, and away from its middle, where the selected Rectangle
		// under the pointer has its "Add text", a press on which opens the text box (PR 9).
		Drag:    [2]f32.Point{{X: 320, Y: 400}, {X: 380, Y: 430}},
		Browser: "drawn",
		On:      f32.Point{X: 400, Y: 250}, // its top side
		Beside:  f32.Point{X: 250},
	})
}

func TestExitPriceRange(t *testing.T) {
	checkTool(t, toolCase{
		ID:      "pricerange",
		Presses: []f32.Point{{X: 250, Y: 450}, {X: 550, Y: 250}},
		Handles: 2,
		Drag:    [2]f32.Point{{X: 400, Y: 350}, {X: 460, Y: 380}},
		Browser: "skipped",
		Beside:  f32.Point{X: 250},
	})
}

func TestExitDateRange(t *testing.T) {
	checkTool(t, toolCase{
		ID:      "daterange",
		Presses: []f32.Point{{X: 250, Y: 450}, {X: 550, Y: 250}},
		Handles: 2,
		Drag:    [2]f32.Point{{X: 400, Y: 350}, {X: 460, Y: 380}}, // on its arrow
		Browser: "skipped",
		On:      f32.Point{X: 400, Y: 350}, // its arrow, across the middle
		Beside:  f32.Point{X: 250},
	})
}

func TestExitDateAndPriceRange(t *testing.T) {
	checkTool(t, toolCase{
		ID:      "measure",
		Presses: []f32.Point{{X: 250, Y: 450}, {X: 550, Y: 250}},
		Handles: 2,
		Drag:    [2]f32.Point{{X: 400, Y: 350}, {X: 460, Y: 380}},
		Browser: "drawn",
		Beside:  f32.Point{X: 250},
	})
}

// exitShell is the exit checks' chart, and where a point of it in dp is in the window.
func exitShell(t *testing.T) (*testShell, func(p f32.Point) (float32, float32)) {
	t.Helper()
	ts := openTestShell(t, exitState, &memPrefs{}, image.Pt(1280, 800), 1)
	waitForLoad(t, ts.Shell, ts.w, ts.data)
	ts.w.Frame()
	return ts, func(p f32.Point) (float32, float32) {
		o := ts.regions.chart.Min
		return float32(o.X) + p.X, float32(o.Y) + p.Y
	}
}

// Measure is placed and dismissed: two presses show it, the third removes it, and nothing was saved or put
// on the undo stack.
func TestExitMeasure(t *testing.T) {
	ts, at := exitShell(t)
	before := string(ts.store.Raw())
	ts.useTool("tool:measure")
	ts.w.Click(at(f32.Pt(250, 450)))
	ts.w.Click(at(f32.Pt(550, 250)))
	ts.w.Frame()
	if ts.chart.Measuring() || !ts.chart.MeasureShown() || ts.chart.Tool() != "" {
		t.Errorf("place: shown %v, tool %q", ts.chart.MeasureShown(), ts.chart.Tool())
	}
	ts.w.Click(at(f32.Pt(800, 300)))
	ts.w.Frame()
	if ts.chart.MeasureShown() {
		t.Error("dismiss: the third press left it")
	}
	if after := string(ts.store.Raw()); after != before {
		t.Errorf("save: the state changed from %s to %s", before, after)
	}
	if _, ok := ts.undos.CanUndo(); ok {
		t.Error("save: there is something to undo")
	}
}

// Zoom in is placed and dismissed: two presses zoom, and Zoom out puts the view back. Nothing is saved.
func TestExitZoom(t *testing.T) {
	ts, at := exitShell(t)
	raw := string(ts.store.Raw())
	before := ts.view()
	ts.useTool("tool:zoomin")
	ts.w.Click(at(f32.Pt(250, 450)))
	ts.w.Click(at(f32.Pt(550, 250)))
	ts.settle()
	if ts.view() == before || !ts.toolShown("tool:zoomout") {
		t.Errorf("place: the view is %+v, was %+v", ts.view(), before)
	}
	ts.useTool("tool:zoomout")
	ts.settle()
	if got := ts.view(); got != before || ts.toolShown("tool:zoomout") {
		t.Errorf("dismiss: Zoom out put back %+v, want %+v", got, before)
	}
	if string(ts.store.Raw()) != raw {
		t.Error("save: the state changed")
	}
}
