package shell

import "gioui.org/f32"

// ChartsShown is how many charts of the grid show their bars, with no load of theirs under way or waiting, and
// how many charts the grid has: the page's load-grid measurement waits for all of them (docs/web-perf.md). It
// is for the goroutine that lays the shell out.
func (s *Shell) ChartsShown() (shown, charts int) {
	for _, sl := range s.slots {
		if d := sl.chart.Data(); d != nil && len(d.Bars) > 0 && !sl.loads.Busy() && !s.queue.waits(sl) {
			shown++
		}
	}
	return shown, len(s.slots)
}

// ClickForTime does what a click on chart i at x, a part of its width, does with time sync on: the measured
// shell's -sync-click (cmd/tradecraft-desktop/perf.sh grid) calls it before a frame's Layout, which then moves
// the other charts to the clicked moment (syncTime), as a click of the mouse there would. It does nothing for a
// chart the grid doesn't have.
func (s *Shell) ClickForTime(i int, x float32) {
	if s.HoverAt(i, x) {
		s.slots[i].clicked = true
	}
}

// HoverAt puts the pointer over chart i at x, a part of its width, half way down: its crosshair is there, and
// the synced crosshair on the others (-sync-hover). It reports whether the grid has chart i.
func (s *Shell) HoverAt(i int, x float32) bool {
	if i < 0 || i >= len(s.slots) {
		return false
	}
	sl := s.slots[i]
	sl.chart.SetHover(f32.Pt(x*float32(sl.rect.Dx()), float32(sl.rect.Dy())/2))
	return true
}

// BodyBuilds is how many times each chart of the grid, in grid order, has built its body: what -sync-click
// counts per click. It is for the goroutine that lays the shell out.
func (s *Shell) BodyBuilds() []int {
	out := make([]int, len(s.slots))
	for i, sl := range s.slots {
		out[i] = sl.chart.BodyBuilds()
	}
	return out
}
