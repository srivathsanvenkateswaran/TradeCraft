package chart

import (
	"image"
	"strings"

	"gioui.org/f32"

	"tradecraft/internal/desktop/chart/scale"
	"tradecraft/internal/desktop/drawings"
)

// Drawings in an indicator's pane (Task D68b, measurements 30.7): a drawing whose "pane" is an indicator's uid
// is built, drawn, hit and dragged in that indicator's pane, with the pane's price scale and the shared time
// scale, and its marks are on that pane's part of the price axis. A tool armed over an indicator's pane places
// there, and the later presses of that drawing are read against that pane's scale wherever they land (P).
// Measure and Zoom in start only in the price pane (P), and the magnet does nothing in an indicator's pane (P:
// "Snap to indicators" is off by default). A drawing whose indicator isn't on the chart is neither drawn nor hit
// and stays in the file as it is; it shows again when the indicator comes back.

// paneNone is a drawing that isn't drawn: its indicator isn't on the chart.
const paneNone = -2

// drawingPane is the pane drawing d is in in f: -1 for the price pane, k for f.panes[k], or false when the chart
// hasn't d's indicator. A drawing of an indicator drawn on the price pane is in the price pane.
func (c *Chart) drawingPane(f *frame, d *drawings.Drawing) (int, bool) {
	uid := d.Pane()
	if uid == "" {
		return -1, true
	}
	for i := range c.studies {
		s := &c.studies[i]
		if s.ID != uid {
			continue
		}
		if s.Pane <= 0 {
			return -1, true
		}
		for k := range f.panes {
			if f.panes[k].pane == s.Pane {
				return k, true
			}
		}
		return paneNone, false
	}
	return paneNone, false
}

// paneRect is pane k's plot in f, the price pane's for -1.
func paneRect(f *frame, k int) image.Rectangle {
	if k < 0 || k >= len(f.panes) {
		return f.plot
	}
	return f.panes[k].rect
}

// spaceIn is pane k of f as drawings see it: the price pane's space for -1, and for an indicator's pane the same
// time scale with that pane's price scale and height, at the pane's top left corner. It is false for a pane
// without a scale.
func (c *Chart) spaceIn(f *frame, k int) (drawings.Space, bool) {
	sp, ok := c.space(f)
	if !ok || k < 0 {
		return sp, ok
	}
	if k >= len(f.panes) || f.panes[k].empty {
		return nil, false
	}
	p := &f.panes[k]
	cs := sp.(*chartSpace)
	dec := p.dec
	switch {
	case p.volume:
		dec = paneMinDecimals
	case p.precision > 0:
		dec = p.precision
	}
	cs.ps, cs.h, cs.decimals, cs.minMove = p.ps, p.h, dec, scale.MinMove(dec)
	return cs, true
}

// dpIn is pos, in the chart's local device pixels, in dp of pane k: from its top left corner.
func (c *Chart) dpIn(pos f32.Point, k int) drawings.Pt {
	r := c.last.ratio
	top := float64(paneRect(&c.last, k).Min.Y)
	return drawings.Pt{X: float64(pos.X) / r, Y: (float64(pos.Y) - top) / r}
}

// drawPaneAt is the pane at pos that drawings can be in: -1 for the price pane's plot, k for indicator pane k's,
// paneNone elsewhere (a line between panes, an axis, outside).
func (c *Chart) drawPaneAt(pos f32.Point) int {
	f := &c.last
	if f.plot.Empty() || pos.X < 0 || pos.X >= float32(f.plot.Max.X) {
		return paneNone
	}
	switch p := f.paneAt(pos.Y); {
	case p < 0:
		return paneNone
	default:
		return p - 1
	}
}

// paneOwner is the uid of the indicator whose pane k is, which a drawing placed there saves; false for a pane
// whose first study has no uid.
func (c *Chart) paneOwner(k int) (string, bool) {
	f := &c.last
	if k < 0 || k >= len(f.panes) {
		return "", false
	}
	o := f.panes[k].owner
	for i := range c.studies {
		if c.studies[i].ID == o && o != "" {
			return o, true
		}
	}
	return "", false
}

// magnetIn is the magnet for pane k: none in an indicator's pane.
func (c *Chart) magnetIn(k int) drawings.Magnet {
	if k >= 0 {
		return drawings.Magnet{}
	}
	return c.drawIn.mode.Magnet
}

// priceOnly is whether tool id starts only in the price pane: Measure and Zoom in, the transient tools (P).
func priceOnly(id string) bool { return strings.HasPrefix(id, "tool:") }

// inPlotPos is pos moved into the price pane's plot: inPaneRect of the price pane, which PR 6's Measure calls.
func (c *Chart) inPlotPos(pos f32.Point) f32.Point { return c.inPaneRect(pos, -1) }

// inPaneRect is pos moved into pane k's plot, for a drag that leaves it.
func (c *Chart) inPaneRect(pos f32.Point, k int) f32.Point {
	p := paneRect(&c.last, k)
	if p.Empty() {
		return pos
	}
	return f32.Pt(max(float32(p.Min.X), min(pos.X, float32(p.Max.X-1))), max(float32(p.Min.Y), min(pos.Y, float32(p.Max.Y-1))))
}

// DrawingPlot is the plot of the pane that drawing id was drawn in in the last build, in device pixels at the
// chart's origin: the price pane's, or an indicator's. The text box on the chart is cut off at it, as the
// drawing's text is. It is the price pane's for a drawing the layer didn't draw.
func (c *Chart) DrawingPlot(id string) image.Rectangle {
	d := &c.draw
	if i := c.shownIndex(id); i >= 0 && i < len(d.panes) && d.panes[i] != paneNone {
		return c.outRect(paneRect(&c.last, d.panes[i]))
	}
	return c.outRect(c.last.plot)
}

// DrawingSpace is the space drawing id is drawn in, as of the last frame: its pane's (spaceIn), or the price
// pane's for a drawing the layer didn't draw. The settings dialog reads and writes a position's levels with it,
// in price steps. It is false before the chart has bars, and for a drawing whose indicator isn't on the chart.
func (c *Chart) DrawingSpace(id string) (drawings.Space, bool) {
	d := &c.draw
	k := -1
	if i := c.shownIndex(id); i >= 0 && i < len(d.panes) {
		if d.panes[i] == paneNone {
			return nil, false
		}
		k = d.panes[i]
	}
	return c.spaceIn(&c.last, k)
}
