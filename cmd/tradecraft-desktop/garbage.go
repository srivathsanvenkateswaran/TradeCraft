package main

import (
	"runtime/debug"

	"tradecraft/internal/desktop/chart"
	"tradecraft/internal/desktop/shell"
)

// collectSooner lets Go's garbage grow to 35% of what is in use instead of all of it. That is 30 MB or so
// with 50,000 bars and three indicators, and Go's memory is that and what it lets grow: 53 MB at 35%, 60 MB
// at 1a's 50% (bare.go), 67 MB or more by default. A panning chart leaves 2 to 9 MB of garbage a second, so
// Go then collects every 1 to 5 seconds, for about 1 ms each time. A still chart leaves none.
func collectSooner() { debug.SetGCPercent(gcPercent) }

const gcPercent = 35

// garbage tells when the app's window has left much more garbage than its other frames do, so that it is
// worth giving the memory back to the system at once: Go would take minutes to. 1a's window has the same
// rule in leavesGarbage.
type garbage struct {
	data    *chart.Data // the bars at the last frame
	settled bool        // whether they have been drawn with their indicators
	freed   int         // the bars in view when memory was last given back
}

// left is whether the frame just drawn left a lot of garbage. data is the chart's bars, settled whether the
// window shows all it is to show of them, and visible how many are in view.
//
// That is the first frame with a load's bars and their indicators: what they were parsed and computed from
// is garbage then, 25 to 30 MB for 50,000 bars. And it is a frame with over a quarter more bars in view than
// when memory was last given back: Gio's buffers grow by a quarter at a time and leave their smaller
// versions behind. A live bar changes the bars in place and runs the indicators again; that isn't a load.
func (g *garbage) left(data *chart.Data, settled bool, visible int) bool {
	if data != g.data {
		g.data, g.settled, g.freed = data, false, 0
	}
	if data == nil {
		return false
	}
	if !g.settled {
		if !settled {
			return false
		}
		g.settled, g.freed = true, visible
		return true
	}
	if visible <= g.freed*5/4 {
		return false
	}
	g.freed = visible
	return true
}

// giveBack gives memory back after a frame of sh that left a lot of garbage. It collects on another
// goroutine: the window's next frame doesn't wait for it.
func (g *garbage) giveBack(sh *shell.Shell) {
	if c := sh.Chart(); g.left(c.Data(), sh.Settled(), c.VisibleBars()) {
		go debug.FreeOSMemory()
	}
}
