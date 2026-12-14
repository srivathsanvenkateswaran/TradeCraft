package shell

// toggleMaximize fills the grid's place with sl's chart, or brings the grid back when sl is the one maximized
// (⌥↵, ⌥ + click; 31.7). The others aren't laid out and keep their state. It isn't saved (decision 23). The
// maximized chart is made active.
func (s *Shell) toggleMaximize(sl *slot) {
	if len(s.slots) < 2 {
		return
	}
	if s.maximized == sl {
		s.maximized = nil
		return
	}
	s.maximized = sl
	s.activate(sl)
}
