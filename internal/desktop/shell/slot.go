package shell

import (
	"context"
	"image"
	"slices"
	"time"

	"gioui.org/f32"
	"gioui.org/layout"

	"tradecraft/internal/desktop/chart"
	"tradecraft/internal/desktop/kit"
	"tradecraft/internal/desktop/loader"
	"tradecraft/internal/desktop/theme"
	"tradecraft/internal/series"
)

// slot is one chart of the window and everything that belongs to it alone: its chart, what it shows of its
// pane, its load, its live feed, its indicators' runs and its drawings' bookkeeping. A grid of the open
// layout has one slot per chart (grid.go).
//
// The Shell embeds the slot it is working on: s.chart, s.shown, s.loads and the rest are that slot's. It is
// the active slot, but while within runs a function for another slot, which is how a load, a live update,
// a run of the indicators or a frame of a chart that isn't active is done by the same code that does them
// for the active one.
type slot struct {
	id    uint64 // never reused in a shell's life: what a goroutine's result is matched by
	chart *chart.Chart
	// shown is what this chart shows of the state, as of the last sync: the window's view with this chart's
	// pane in it (view.forPane).
	shown view
	// viewed is whether a sync has given it its view.
	viewed bool
	// chose is whether this window chose the symbol the chart shows (or found it there at the start), and
	// resolved the last symbol that the data resolved to another id (applyLoad).
	chose    bool
	resolved resolvedSymbol

	loads     loader.Loader[*loaded]
	asked     loadKey // what the latest load asked for
	askedBars int     // and for how many bars
	loadErr   error   // why the latest load failed, which the chart area says
	// emptyLoad is whether the latest load that ended failed or brought no bars: choosing its symbol or
	// timeframe again retries it.
	emptyLoad bool
	// loading is whether a load was in flight, or waits in the queue, at the start of this frame, before its
	// result was taken: the chart area's dots and message go by it, so that a result that arrives during the
	// frame doesn't show a message for a chart it hasn't reached yet.
	loading bool
	// msgButton is the button under the chart area's message, which opens symbol search.
	msgButton kit.Button
	// msgLink is the link in a failed load's message to the key a source lacks, and msgKey that source's
	// provider as of the frame that drew it (loadfailure.go).
	msgLink kit.Button
	msgKey  string

	live    liveChart  // live.go
	studies studies    // studies.go
	draw    drawState  // drawings.go
	older   *olderBars // olderbars.go: replay's and compare's pages of older bars (PR 7 and PR 8)
	compare compareState
	opts    slotOpts // extended.go
	replay  replayState
	heights paneHeights // paneheights.go

	// Stage 4's, each filled by its pull request (slot_stage4.go): the chart's alert lines, its orders' and
	// positions' lines, its strategy's run, and its events on the time scale.
	alertLines, orders, strategies, events slotPart
	// strat is the chart's strategy: its run and the report the Strategy Tester shows (strategy_run.go). Its
	// loader is stopped through strategies.
	strat strategySlot

	// pressed, pressAt: a primary press on the chart with no drawing tool armed, and where. clicked: it was let
	// go within clickSlop of there, which syncTime takes the moment of. timeAt is a moment that time sync
	// brought while this chart had no bars to show it on.
	pressed, clicked bool
	pressAt          f32.Point
	moves            int // chart.ViewMoves as of the last frame (syncRangeView)
	histMoves        int // chart.ViewMoves as histScrollBack last looked at them
	// histShort is whether the latest load's source had older bars that couldn't be had then, and histRetry
	// when they may be asked for again (hist_more.go).
	histShort bool
	histRetry time.Time
	// histTries is how many loads running have come short, for the wait before the next (histRetryWait), and
	// histLimited whether the latest one's source has older bars it doesn't join to them.
	histTries   int
	histLimited bool
	histKey     loadKey // what the load that histTries count for asked

	timeAt     *int64
	timeKey    loadKey // what the chart asked for when timeAt came: another load drops it
	timeLinked bool    // timeAt came from another tab (link.go): the layout's own time switch doesn't drop it
	// follow is a range tab or a Go to time that date range sync gave this chart while it isn't the active one
	// and has to load bars for it first (syncrange.go). loadedAll is whether the bars it shows are all the
	// source has.
	follow    follow
	loadedAll bool
	// cross is the synced crosshair this chart was told to show (syncCrosshair).
	cross crossShown
	// resume is whether the chart's feed was stopped because its tab was hidden (hidden.go).
	resume bool
	// fresh is how current the bars on the chart are, as their source said with the load that brought them,
	// and badge the legend's data item made from it (freshbadge.go).
	fresh series.Freshness
	badge freshBadge
	// market is the market item of the legend's pill: what the symbol's market does now (marketstatus.go).
	market marketStatus

	rect image.Rectangle // where the chart was laid out in the last frame, in px of the window
	// press is the tag of the handler over the chart that sees its presses go by: one in a chart that isn't
	// active makes it active, and takes the keyboard from a text field (pressOnChart).
	press byte
}

// newSlot makes a slot with a chart set up as every chart of the window is. It isn't in s.slots yet.
func (s *Shell) newSlot() *slot {
	s.slotSeq++
	sl := &slot{id: s.slotSeq}
	c := chart.New(s.shaper, chart.ThemeFor(theme.Dark))
	if len(s.slots) > 0 {
		c.Theme = s.slots[0].chart.Theme // the window's theme, with its text weights
	}
	c.SetClock(s.cfg.Now)
	// Renko and the other types rebuilt from all raw bars do that on a goroutine after a live update.
	c.Wake = s.cfg.Wake
	// The shell reads ⌥L, ⌥P, ⌥I and ⌥R itself (Task 23), so that they don't fire while a text field has
	// the keyboard.
	c.Shortcuts = false
	// A new drawing's id is in the browser's form, as an indicator's uid.
	c.NewID = s.nextUID
	// A drawing being placed is in its tool's remembered style from its first point (drawstyle.go).
	c.ToolStyle = s.withToolStyle
	// On a Mac a Ctrl-click is a right click: it opens a drawing's menu (drawmenu.go).
	c.CtrlClickMenu = s.cfg.GOOS == "darwin"
	// An indicator's legend row has More, whose menu adds the indicator to the layout's other charts (H7).
	c.StudyMore = true
	s.prefs.view(func(p *Prefs) { c.LegendCollapsed = p.LegendCollapsed })
	sl.chart = c
	sl.loads.Timeout, sl.loads.Wake = loadTimeout, s.cfg.Wake
	sl.live.reloads.Timeout, sl.live.reloads.Wake = loadTimeout, s.cfg.Wake
	st := &sl.studies
	st.studyDefs = &s.defs
	st.runs.Timeout, st.runs.Wake = runTimeout, s.cfg.Wake
	st.mtf = map[mtfKey]*mtfBarsOf{}
	st.ctx, st.cancel = context.WithCancel(context.Background())
	s.defs.join(&st.rerun)
	sl.older = newOlderBars(s.cfg.Wake)
	return sl
}

// closeSlot stops everything of sl that runs on its own: its load, its feed and its reload, its indicators'
// run and their other timeframes' loads, its pages of older bars, and its chart's rebuild. Its results are
// dropped, so nothing of it lands on another chart.
func (s *Shell) closeSlot(sl *slot) {
	s.closeDialogsOf(sl)
	// The Settings dialog stays through another window's change of the active chart, editing the chart it was
	// opened for; it closes only with that chart.
	if d := &s.chartSettings; d.previewing && d.slot == sl {
		s.closeChartSettings()
	}
	s.queue.drop(sl)
	s.within(sl, func() {
		s.stopParts(sl)
		s.stopFeed()
		s.loads.Stop()
		s.stopStudies()
		s.older.stop()
		s.stopCompares()
		s.stopReplayPages()
		s.chart.Close()
	})
}

// cur is the active slot: the chart that the header, the bottom bar, the keys and the dialogs act on.
func (s *Shell) cur() *slot { return s.slots[s.active] }

// slotByID is the slot with the id, or nil when it is gone.
func (s *Shell) slotByID(id uint64) *slot {
	for _, sl := range s.slots {
		if sl.id == id {
			return sl
		}
	}
	return nil
}

// slotAt is the slot whose rectangle of the last frame has p, in px of the window.
func (s *Shell) slotAt(p image.Point) (*slot, bool) {
	for _, sl := range s.slots {
		if p.In(sl.rect) {
			return sl, true
		}
	}
	return nil, false
}

// within runs fn with sl as the slot the shell works on, and then goes back to the one it worked on before,
// or to the active one when fn's change of the grid took that one away.
func (s *Shell) within(sl *slot, fn func()) {
	was := s.slot
	s.slot = sl
	s.depth++
	defer func() {
		s.depth--
		if slices.Contains(s.slots, was) {
			s.slot = was
		} else {
			s.slot = s.cur()
		}
	}()
	fn()
}

// onSlot runs fn within sl, and reports that it did, when sl is one of the window's slots and not the one the
// shell works on. A dialog that was opened for a chart calls it first, so that it goes on editing that chart
// after another has become active. A chart that goes closes its dialogs first (closeDialogsOf).
func (s *Shell) onSlot(sl *slot, fn func()) bool {
	if sl == nil || sl == s.slot || !s.hasSlot(sl) {
		return false
	}
	s.within(sl, fn)
	return true
}

// onSlotLayout is onSlot for a dialog's widget.
func (s *Shell) onSlotLayout(sl *slot, gtx layout.Context, w layout.Widget) (d layout.Dimensions, ok bool) {
	ok = s.onSlot(sl, func() { d = w(gtx) })
	return d, ok
}

// forEachSlot runs fn within each slot, in grid order. A slot that an update in fn took out of the grid is
// passed by.
func (s *Shell) forEachSlot(fn func(sl *slot)) {
	for _, sl := range s.slots {
		if s.hasSlot(sl) {
			s.within(sl, func() { fn(sl) })
		}
	}
}

// closeDialogsOf closes the dialogs that were opened for sl's chart: an indicator's settings (cancelled), Go
// to, the change-interval box, symbol search and the indicator picker. With sl the active chart it closes the
// drawing settings (cancelled, the chart's preview taken away) and the chart's and a drawing's menus too, which
// act on the active chart. Its chart is going, or stops being the active one by another window's change.
func (s *Shell) closeDialogsOf(sl *slot) {
	if st := &s.settings; st.open && st.slot == sl {
		// Its OnClose writes nothing and syncs nothing: closeDialogsOf runs inside a sync, whose view of the
		// chart has the state's indicators again in place of the dialog's preview.
		st.open = false
		st.palette.Close(&s.host)
		st.dialog.Close(&s.host)
	}
	if s.goTo.slot == sl && s.goTo.dialog.IsOpen(&s.host) {
		s.goTo.dialog.Close(&s.host)
	}
	if s.box.slot == sl && s.host.IsOpen(&s.box.popup) {
		s.host.Close(&s.box.popup)
	}
	if s.search.slot == sl && s.search.dialog.IsOpen(&s.host) {
		s.closeSearch()
	}
	if s.picker.slot == sl && s.picker.dialog.IsOpen(&s.host) {
		s.picker.dialog.Close(&s.host)
	}
	s.closeTemplateDialog(sl)
	for _, fn := range slotDialogClosers {
		fn(s, sl)
	}
	if st := &s.cmpSettings; st.open && st.slot == sl {
		st.cancelled = true
		st.dialog.Close(&s.host)
	}
	if sl == s.cur() {
		s.within(sl, func() { s.closeDrawSettings(false) })
		s.cmenu.menu.Close(&s.host)
		s.dmenu.menu.Close(&s.host)
	}
}

// closeChartSettings closes the Settings dialog without writing and without a sync of its own: it runs inside
// a sync, whose views have the state's look again in place of the dialog's preview.
func (s *Shell) closeChartSettings() {
	d := &s.chartSettings
	d.previewing = false
	d.dialog.Close(&s.host)
}
