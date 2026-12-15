package kittest

import (
	"image"
	"image/color"
	"testing"

	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
)

// A path in the frame's own ops is new in every frame; one in a list that is kept is new only in the first
// frame that draws it, and again after a frame that doesn't, or once its list has been reset.
func TestPathsCountsWhatIsNew(t *testing.T) {
	var kept op.Ops
	shape := clip.UniformRRect(image.Rect(0, 0, 20, 10), 3).Path(&kept)
	var frame op.Ops
	var p Paths
	draw := func(own, fromKept bool) int {
		frame.Reset()
		paint.ColorOp{Color: color.NRGBA{A: 255}}.Add(&frame)
		if own {
			paint.FillShape(&frame, color.NRGBA{A: 255}, clip.UniformRRect(image.Rect(5, 5, 30, 30), 4).Op(&frame))
			paint.FillShape(&frame, color.NRGBA{A: 255}, clip.Rect(image.Rect(0, 0, 9, 9)).Op()) // no path
		}
		if fromKept {
			paint.FillShape(&frame, color.NRGBA{A: 255}, clip.Outline{Path: shape}.Op())
		}
		return p.Frame(t, &frame)
	}
	for i, c := range []struct {
		own, kept bool
		want      int
	}{
		{true, true, 2},
		{true, true, 1},
		{false, true, 0},
		{false, false, 0},
		{false, true, 1}, // the frame before didn't draw it
		{true, true, 1},
	} {
		if got := draw(c.own, c.kept); got != c.want {
			t.Errorf("frame %d: %d new paths, want %d", i, got, c.want)
		}
	}
	kept.Reset()
	shape = clip.UniformRRect(image.Rect(0, 0, 20, 10), 3).Path(&kept)
	if got := draw(false, true); got != 1 {
		t.Errorf("a path of a list that was reset: %d new paths, want 1", got)
	}
}
