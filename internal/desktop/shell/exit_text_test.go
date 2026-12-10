package shell

import (
	"testing"

	"gioui.org/f32"
)

// The exit checks of Text and Note (PR 9). The last press opens the text box, where the fixture's text is
// typed and Esc closes it.

func TestExitText(t *testing.T) {
	checkTool(t, toolCase{
		ID:      "text",
		Presses: []f32.Point{{X: 400, Y: 350}},
		Handles: 0,
		Drag:    [2]f32.Point{{X: 430, Y: 360}, {X: 490, Y: 390}},
		Browser: "drawn",
		Text:    "Retest <here> & \"hold\" ₹",
	})
}

// A click on the Note's label selects it: the middle of its box is the empty room between the spot and the
// label.
func TestExitNote(t *testing.T) {
	checkTool(t, toolCase{
		ID:      "note",
		Presses: []f32.Point{{X: 400, Y: 400}, {X: 500, Y: 300}},
		Handles: 2,
		On:      f32.Point{X: 540, Y: 300},
		Drag:    [2]f32.Point{{X: 540, Y: 300}, {X: 600, Y: 330}},
		Browser: "skipped",
		Text:    "Earnings next week",
	})
}
