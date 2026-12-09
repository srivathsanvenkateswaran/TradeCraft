package shell

import (
	"testing"

	"gioui.org/f32"
)

// The exit checks of the Lines section's tools: Trendline here, PR 4 adds the others.
func TestExitTrendline(t *testing.T) {
	checkTool(t, toolCase{
		ID:      "trend",
		Presses: []f32.Point{{X: 250, Y: 450}, {X: 550, Y: 250}},
		Handles: 2,
		Drag:    [2]f32.Point{{X: 400, Y: 350}, {X: 460, Y: 380}},
		Browser: "drawn",
	})
}
