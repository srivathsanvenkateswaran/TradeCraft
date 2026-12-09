package chart

import (
	"math"

	"tradecraft/internal/desktop/chart/scale"
	"tradecraft/internal/desktop/drawings"
)

// Zoom in (measurements 24.7): the box of two presses (measure.go) becomes the view. The bars across are the
// box's, from the bar of one side to the bar of the other; the prices up are its top and bottom, with
// auto-scale off. The chart's own limits hold: at least two bars across (scale.View), and a price range no
// narrower than a stretch of the price axis can make. The chart reports the views before and after as a
// DrawZoomed, which the shell keeps for Zoom out and undo.

// zoomToBox zooms to the box from a to b and reports it.
func (c *Chart) zoomToBox(sp drawings.Space, a, b drawings.Point) {
	axis := sp.Axis()
	ia, okA := axis.Index(a.Time)
	ib, okB := axis.Index(b.Time)
	if !okA || !okB {
		return
	}
	before := c.View()
	from, to := math.Round(min(ia, ib)), math.Round(max(ia, ib))
	conv := c.last.ps.Conv
	if c.mode == scale.Percent || c.mode == scale.Indexed {
		// They measure from the first bar in view, which the zoom changes: from the one the box's first bar
		// will be, as the frame after it takes it (conv).
		view := c.view
		view.SetLogicalRange(from, to)
		if base, ok := c.baseIn(view.Visible()); ok {
			conv.Base = base
		}
	}
	lo, hi := conv.To(a.Price), conv.To(b.Price)
	if lo > hi {
		lo, hi = hi, lo
	}
	if math.IsNaN(lo) || math.IsNaN(hi) || math.IsInf(lo, 0) || math.IsInf(hi, 0) {
		return // a price a log scale has no place for
	}
	mid := (lo + hi) / 2
	if narrowest := narrowestRange * max(math.Abs(mid), c.last.minMove); (hi-lo)/2 < narrowest {
		lo, hi = mid-narrowest, mid+narrowest
	}
	after := before
	after.From, after.To = from, to
	after.Auto, after.Prices, after.log = false, scale.Range{Min: lo, Max: hi}, conv.Log
	after.spacing = 0 // SetView goes by From and To
	c.SetView(after)
	c.emit(DrawingEvent{Act: DrawZoomed, Before: before, After: c.View()})
}
