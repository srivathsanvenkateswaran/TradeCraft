package shell

import (
	"testing"

	"gioui.org/f32"
)

// The exit checks of the Lines section's tools. The chart's plot is about 1,190 × 690 dp.
func TestExitTrendline(t *testing.T) {
	checkTool(t, toolCase{
		ID:      "trend",
		Presses: []f32.Point{{X: 250, Y: 450}, {X: 550, Y: 250}},
		Handles: 2,
		Drag:    [2]f32.Point{{X: 400, Y: 350}, {X: 460, Y: 380}},
		Browser: "drawn",
	})
}

func TestExitRay(t *testing.T) {
	checkTool(t, toolCase{
		ID:      "ray",
		Presses: []f32.Point{{X: 250, Y: 450}, {X: 400, Y: 350}},
		Handles: 2,
		Drag:    [2]f32.Point{{X: 325, Y: 400}, {X: 385, Y: 430}},
		Browser: "drawn",
	})
}

func TestExitExtended(t *testing.T) {
	checkTool(t, toolCase{
		ID:      "extended",
		Presses: []f32.Point{{X: 250, Y: 450}, {X: 400, Y: 350}},
		Handles: 2,
		Drag:    [2]f32.Point{{X: 325, Y: 400}, {X: 385, Y: 430}},
		Browser: "drawn",
	})
}

func TestExitHLine(t *testing.T) {
	checkTool(t, toolCase{
		ID:      "hline",
		Presses: []f32.Point{{X: 400, Y: 300}},
		Handles: 1,
		Squares: 1,
		Drag:    [2]f32.Point{{X: 200, Y: 300}, {X: 260, Y: 340}},
		Browser: "drawn",
		Moves:   movesPriceOnly,
	})
}

func TestExitHRay(t *testing.T) {
	checkTool(t, toolCase{
		ID:      "hray",
		Presses: []f32.Point{{X: 400, Y: 300}},
		Handles: 1,
		Drag:    [2]f32.Point{{X: 600, Y: 300}, {X: 660, Y: 340}},
		Browser: "drawn",
	})
}

func TestExitVLine(t *testing.T) {
	checkTool(t, toolCase{
		ID:      "vline",
		Presses: []f32.Point{{X: 400, Y: 300}},
		Handles: 1,
		Squares: 1,
		Drag:    [2]f32.Point{{X: 400, Y: 200}, {X: 460, Y: 240}},
		Browser: "drawn",
		Beside:  f32.Point{X: 60},
		Moves:   movesBarsOnly,
	})
}

func TestExitCrossline(t *testing.T) {
	checkTool(t, toolCase{
		ID:      "crossline",
		Presses: []f32.Point{{X: 400, Y: 300}},
		Handles: 1,
		Drag:    [2]f32.Point{{X: 600, Y: 300}, {X: 660, Y: 340}},
		Browser: "skipped",
		On:      f32.Point{X: 500, Y: 300},
		Beside:  f32.Point{X: 0, Y: 60},
	})
}
