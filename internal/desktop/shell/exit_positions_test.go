package shell

import (
	"math"
	"testing"

	"gioui.org/f32"

	"tradecraft/internal/state"
)

// The exit checks of Long position and Short position. One click places the default box with its left edge
// and entry at (400, 350); the box is 15% of the plot wide, about 180 dp, and a click beside it is 250 dp
// right of its middle. The drag starts inside the zone above the entry.

// positionSaved checks that a saved position has its target, on its side of the entry, and that rr is the
// ratio of its levels.
func positionSaved(dir float64) func(t *testing.T, d state.Drawing) {
	return func(t *testing.T, d state.Drawing) {
		t.Helper()
		if d.Target == nil || d.RR == nil || len(d.Points) != 2 {
			t.Fatalf("save: the position has no target or rr: %s", oneJSON(t, d))
		}
		entry, stop, target := *d.Points[0].Price, *d.Points[1].Price, *d.Target
		if dir*(target-entry) <= 0 || dir*(entry-stop) <= 0 {
			t.Errorf("save: entry %v, stop %v, target %v aren't on their sides", entry, stop, target)
		}
		if ratio := math.Abs(target-entry) / math.Abs(entry-stop); math.Abs(*d.RR-ratio) > 1e-9 {
			t.Errorf("save: rr is %v, the ratio %v", *d.RR, ratio)
		}
	}
}

func TestExitLongPosition(t *testing.T) {
	checkTool(t, toolCase{
		ID:      "long",
		Presses: []f32.Point{{X: 400, Y: 350}},
		Handles: 4,
		Squares: 3,
		Drag:    [2]f32.Point{{X: 450, Y: 335}, {X: 510, Y: 365}},
		Browser: "drawn",
		Beside:  f32.Point{X: 250},
		Saved:   positionSaved(1),
	})
}

// A short's zone above the entry is its stop's.
func TestExitShortPosition(t *testing.T) {
	checkTool(t, toolCase{
		ID:      "short",
		Presses: []f32.Point{{X: 400, Y: 350}},
		Handles: 4,
		Squares: 3,
		Drag:    [2]f32.Point{{X: 450, Y: 335}, {X: 510, Y: 365}},
		Browser: "drawn",
		Beside:  f32.Point{X: 250},
		Saved:   positionSaved(-1),
	})
}
