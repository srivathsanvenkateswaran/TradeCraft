package shell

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
