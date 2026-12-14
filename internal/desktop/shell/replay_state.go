package shell

import (
	"tradecraft/internal/desktop/chart"
	"tradecraft/internal/series"
)

// replayState is what a chart's bar replay keeps (replay.go, replaypages.go).
type replayState struct {
	// on is whether the chart replays now. data is the chart's data as the replay last cut it: another is a
	// load that came (an interval change, a chart added to the grid), which is cut again at the moment.
	on     bool
	data   *chart.Data
	symbol string // the symbol it replays: another one ends the replay
	// shownFor is the data the cut the chart shows was made for, and shownAt the moment it was made at: a
	// chart with other data, or a cut for a later moment than the session's, gets a safe one at once (guardCut).
	shownFor *chart.Data
	shownAt  int64
	// window is whether the chart's bars are a window of older bars that the replay asked for, not its
	// load's; loaded is the load's bars, which newer pages join once they reach them. to is the end the last
	// page was asked before: every bar that opened before it is there. joined is whether nothing newer is to
	// be asked for: the bars reach the load's, or the present.
	window bool
	loaded []series.Candle
	to     int64
	joined bool
	// noHistory is whether the chart's source can't give older bars (ErrNoHistory).
	noHistory bool
	// ask is the page of the chart's interval in flight (on the slot's olderBars), lowerAsk the update
	// interval's (on lower.pages).
	ask   pageAsk
	lower lowerBars
	// stale is whether live bars came and were dropped: the chart loads again when the replay ends.
	stale bool

	// The step under way: the cut the chart is to show at the moment at, and the studies computed on it.
	// cutOK is whether the cut is known; same that it is the one the chart shows, so that nothing is done.
	at       int64
	cutOK    bool
	same     bool
	pending  *chart.Replay // nil: nothing to cut (the chart has no bars)
	ready    []chart.Study
	readyOK  bool
	waitLoad bool // its load is under way: the step waits for it
}

// pageAsk is a page asked for: which kind, before which end, how many bars.
type pageAsk struct {
	kind  pageKind
	end   int64
	limit int
}

type pageKind uint8

const (
	noPage     pageKind = iota
	windowPage          // the bars around a start before the loaded ones
	newerPage           // the bars after the window's last
)

// lowerBars is the update interval's bars of a chart whose interval is longer, which the forming bar is built
// from: every bar between from and to is there. tf is their interval; done is whether they reach the present.
type lowerBars struct {
	tf       string
	bars     []series.Candle
	from, to int64
	done     bool
	none     bool // the source can't give them: the chart steps by its own bars
	pages    *olderBars
	asked    pageAsk
}
