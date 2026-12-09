package shell

import "tradecraft/internal/desktop/chart"

// Zoom in and Zoom out (measurements 24.7). The chart zooms to Zoom in's box and reports the views before
// and after; the shell keeps the view before each zoom in a list. Zoom out, the column's button under Zoom
// in, is there while the list isn't empty and puts back its last view. A zoom is an undo entry, "zoom", and
// so is Zoom out, "zoom out" (overview, decision 25, P). Nothing of it is written to the state. Another
// symbol or interval forgets the list and the zoom entries of the undo stack: those views are of other bars.

// zoomOutTool is the column's Zoom out button.
const zoomOutTool = "tool:zoomout"

// zoomed is the chart's DrawZoomed: the view before it goes on the list, and the zoom on the undo stack.
func (s *Shell) zoomed(e chart.DrawingEvent) {
	s.draw.zooms = append(s.draw.zooms, e.Before)
	s.pushUndo(undoEntry{Label: "zoom", Symbol: s.shown.Symbol, View: &viewChange{Before: e.Before, After: e.After, Zooms: 1}})
}

// zoomOut puts back the view before the last zoom, as an undo entry. It is false with no zoom to step back
// from.
func (s *Shell) zoomOut() bool {
	n := len(s.draw.zooms)
	if n == 0 {
		return false
	}
	before, after := s.chart.View(), s.draw.zooms[n-1]
	s.draw.zooms = s.draw.zooms[:n-1]
	s.chart.SetView(after)
	s.pushUndo(undoEntry{Label: "zoom out", Symbol: s.shown.Symbol, View: &viewChange{Before: before, After: after, Zooms: -1}})
	return true
}

// zoomOutAction is Zoom out's button: shown while there is a zoom to step back from.
func (s *Shell) zoomOutAction() toolAction {
	return toolAction{Shown: func() bool { return len(s.draw.zooms) > 0 }, Use: func() { s.zoomOut() }}
}

// applyView undoes a change of the view, or does it again: its view, and the list of zooms as it was.
func (s *Shell) applyView(v *viewChange, back bool) {
	to, zooms := v.After, v.Zooms
	if back {
		to, zooms = v.Before, -zooms
	}
	switch n := len(s.draw.zooms); {
	case zooms > 0 && back: // a Zoom out taken back: its view is a step again
		s.draw.zooms = append(s.draw.zooms, v.After)
	case zooms > 0: // a zoom done again
		s.draw.zooms = append(s.draw.zooms, v.Before)
	case zooms < 0 && n > 0:
		s.draw.zooms = s.draw.zooms[:n-1]
	}
	s.chart.SetView(to)
}

// forgetZooms forgets the zooms when the chart shows other bars.
func (s *Shell) forgetZooms() {
	s.draw.zooms = nil
	s.undos.Remove(func(e undoEntry) bool { return e.View != nil && e.View.Zooms != 0 })
}
