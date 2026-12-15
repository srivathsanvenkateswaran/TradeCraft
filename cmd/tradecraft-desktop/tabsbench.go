package main

import (
	"strconv"
	"time"

	"tradecraft/internal/desktop/shell"
)

// tabsHold is how long the window with -tabs stays open once it is back on the first tab: perf.sh reads its
// footprint 20 s and 29 s after that, with time to spare under load.
const tabsHold = 40 * time.Second

// tabLayoutID is the id of the layout of the measured window's tab i, from 0 (-tabs).
func tabLayoutID(i int) string { return "t" + strconv.Itoa(i+1) }

// tabsBench is -tabs: the measured window's tabs, each a shell on a layout of four charts, of which one is
// shown and laid out, as a desktop window has them (deskWindow). It shows each tab in turn until its charts
// show their bars, then the first again, and the others stay hidden: their feeds stopped, their charts kept.
// perf.sh reads the footprint then.
type tabsBench struct {
	shells []*shell.Shell // nil for a tab not yet shown
	shown  int
	ready  bool // back on the first tab after every one has shown its charts
}

// beforeFrame shows the next tab once the shown one's charts show, and reports whether the window has just
// gone back to the first tab with all of them loaded.
func (b *tabsBench) beforeFrame(m *measuredShell) bool {
	if b == nil || b.ready {
		return false
	}
	sh := b.shells[b.shown]
	if shown, n := sh.ChartsShown(); n == 0 || shown < n || !sh.Settled() {
		return false
	}
	next := b.shown + 1
	if next == len(b.shells) {
		next, b.ready = 0, true
	}
	if next != b.shown {
		sh.SetHidden(true)
		if b.shells[next] == nil {
			b.shells[next] = m.newShell(tabLayoutID(next))
		}
		b.shown, m.shell = next, b.shells[next]
		m.shell.SetHidden(false)
		m.wake()
	}
	return b.ready
}
