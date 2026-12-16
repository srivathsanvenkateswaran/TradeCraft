//go:build golden

package chart

import (
	"image"
	"testing"
	"time"

	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/unit"

	"tradecraft/internal/desktop/goldentest"
)

// renderLayers draws c after gc.Pose: a layout for the pose to place things by, the pose, and the picture.
func renderLayers(gc goldenCase) func(t *testing.T, c *Chart, size image.Point, scale float32) *image.RGBA {
	return func(t *testing.T, c *Chart, size image.Point, s float32) *image.RGBA {
		t.Helper()
		var ops op.Ops
		px := image.Pt(int(float32(size.X)*s), int(float32(size.Y)*s))
		lay := func() {
			ops.Reset()
			c.Layout(layout.Context{Ops: &ops, Constraints: layout.Exact(px), Metric: unit.Metric{PxPerDp: s, PxPerSp: s}, Now: time.Unix(0, 0)})
		}
		lay()
		if !c.lastOK {
			t.Fatal("the chart has nothing to draw")
		}
		gc.Pose(c)
		lay()
		return goldentest.Render(t, &ops, px)
	}
}
