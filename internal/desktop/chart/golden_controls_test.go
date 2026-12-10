//go:build golden

package chart

import (
	"image"
	"testing"
	"time"

	"gioui.org/f32"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/unit"

	"tradecraft/internal/desktop/goldentest"
)

// renderControls draws c posed for gc.Controls.
func renderControls(gc goldenCase) func(t *testing.T, c *Chart, size image.Point, scale float32) *image.RGBA {
	return func(t *testing.T, c *Chart, size image.Point, s float32) *image.RGBA {
		t.Helper()
		var ops op.Ops
		px := image.Pt(int(float32(size.X)*s), int(float32(size.Y)*s))
		now := time.Unix(0, 0)
		lay := func() {
			ops.Reset()
			c.Layout(layout.Context{Ops: &ops, Constraints: layout.Exact(px), Metric: unit.Metric{PxPerDp: s, PxPerSp: s}, Now: now})
		}
		lay()
		if !c.lastOK {
			t.Fatal("the chart has nothing to draw")
		}
		f := &c.last
		switch gc.Controls {
		case "plus-button":
			c.PlusButton = true
			c.SetHover(f32.Pt(0.6*float32(f.plot.Dx()), 0.4*float32(f.plot.Dy())))
		case "nav-buttons":
			c.NavButtons = true
			c.view.ZoomRight(10 * (navZoom - 1)) // Reset shows
			lay()
			c.SetHover(f32.Pt(float32(f.plot.Dx())/2, float32(f.bottom())-float32(f.px(70))))
			lay()
			r := c.nav.rects[navZoomIn]
			c.SetHover(f32.Pt(float32(r.Min.X+r.Max.X)/2, float32(r.Min.Y+r.Max.Y)/2))
			lay()
			now = now.Add(time.Second)
		case "hold-tip":
			c.HoldTip = true
			at := f32.Pt(0.6*float32(f.plot.Dx()), 0.5*float32(f.plot.Dy()))
			c.SetHover(at)
			c.holdTip = holdTipState{on: true, pos: at, from: at}
		case "panes-resized":
			c.SetPaneWeights([]float64{1, 1})
			lay()
			sep := f.panes[0].rect.Min.Y - f.separator()
			c.SetHover(f32.Pt(0.4*float32(f.plot.Dx()), float32(sep)))
		}
		lay()
		return goldentest.Render(t, &ops, px)
	}
}
