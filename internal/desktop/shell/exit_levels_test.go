package shell

import (
	"testing"

	"gioui.org/f32"
)

// The exit checks of the Parallel channel and the Fib retracement. The chart's plot is about 1,190 × 690
// dp; a click beside either is 250 dp right of its middle, past its right end.

// The channel: its first line from (250, 450) to (550, 350), the second 100 dp above it. Its middle is on the
// dashed middle line; the drag starts inside the fill between it and the first line.
func TestExitParallelChannel(t *testing.T) {
	checkTool(t, toolCase{
		ID:      "channel",
		Presses: []f32.Point{{X: 250, Y: 450}, {X: 550, Y: 350}, {X: 550, Y: 250}},
		Handles: 6,
		Squares: 2,
		Drag:    [2]f32.Point{{X: 400, Y: 370}, {X: 460, Y: 400}},
		Browser: "drawn",
		Beside:  f32.Point{X: 250},
	})
}

// The fib: level 1 at (250, 450), level 0 at (550, 250); the levels past 1 go down to the plot's bottom. The
// drag starts in the band between 0.236 and 0.382.
func TestExitFibRetracement(t *testing.T) {
	checkTool(t, toolCase{
		ID:      "fib",
		Presses: []f32.Point{{X: 250, Y: 450}, {X: 550, Y: 250}},
		Handles: 2,
		Drag:    [2]f32.Point{{X: 400, Y: 310}, {X: 460, Y: 340}},
		Browser: "drawn",
		Beside:  f32.Point{X: 250},
	})
}
