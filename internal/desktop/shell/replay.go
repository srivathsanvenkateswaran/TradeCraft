package shell

import (
	"math/rand/v2"
	"slices"
	"strconv"
	"time"

	"gioui.org/layout"
	"gioui.org/op"

	"tradecraft/internal/desktop/chart"
	"tradecraft/internal/desktop/indicators"
	"tradecraft/internal/desktop/kit"
	"tradecraft/internal/desktop/layouts"
	"tradecraft/internal/desktop/replay"
	"tradecraft/internal/series"
	"tradecraft/internal/state"
	"tradecraft/internal/ta"
)

// Bar replay, as TradingView's (overview decisions 6 to 8, H2 and H3): the header's Replay button starts
// picking a bar on the charts, and the bar picked, a date, the first available date or a random bar starts
// the replay there. The replay toolbar under the charts plays, pauses and steps it, sets its speed, its
// update interval and whether one chart or all charts replay, jumps back to real time and exits.
//
// A replay is one Session for the layout. Each chart that replays keeps its own replayState in its slot: its
// cut, the pages of bars it asked for, the update interval's bars. A step goes from the session's moment to
// the next one: every chart that replays is cut there, its studies are computed on the cut bars, and once
// every chart has its studies, all of them show the step in one frame (tryApply). Playing asks for a frame
// at the next step's time and for none between; nothing runs on a goroutine of the replay's own.
//
// The replay is written to layouts[id].replay when it starts, pauses, changes its mode or update interval,
// and when its layout is left or its window closed; never while it plays (H2). Opening a layout that has
// one resumes it, paused. Jump to real-time takes it out of the layout.

// layoutReplay is the window's replay: the session, the picking of a start, and the toolbar.
type layoutReplay struct {
	// on is replay mode: the toolbar shows and the header's button is marked. picking is whether the charts
	// wait for the click that picks the start. has is whether there is a session.
	on, picking, has bool
	pickChart        int // the chart that picks in one-chart mode
	shown            int // steps shown that moved the moment (ReplayStats)
	// failSaid is whether a failed page has been told and no page has come since; failToasts counts the
	// toasts (tests).
	failSaid   bool
	failToasts int
	// ended is a replay that the window's own update ended and wrote (replayInUpdate): the sync after it ends
	// it without writing again. symbolWrite is whether the update under way is a symbol change of the
	// window's own, the only one that does so.
	ended, symbolWrite bool
	sess               replay.Session
	// stepping is whether a step to stepAt is under way: its cuts wait for their pages and studies. start is
	// whether that step is the session's first.
	stepping bool
	stepAt   int64
	start    bool
	// due is when the next step is due while playing, now the time of the frame being laid out. waiting is
	// whether the next step waits for a page.
	due, now time.Time
	waiting  bool
	// retryAt is when what a step waits for is asked again, while nothing is on its way (replayRetry).
	retryAt time.Time
	// forward is whether a step that forward asked for waits for a page, and is taken when it comes.
	forward bool
	// layoutID is the layout the window shows, and synced whether the first sync has read its replay.
	// saved is the replay as it was last written for it, so that the same isn't written again, while known
	// says that the layout has it; a layout opened with a replay that differs from what the window shows doesn't.
	layoutID string
	synced   bool
	saved    string
	known    bool
	// syncAll is settings.syncReplay: the mode of a replay started in a layout that has none.
	syncAll bool
	// later is what a sync found to do that writes the state, done at the next frame's start.
	later []func()
	rand  *rand.Rand

	bar    replayBar  // replaybar.go
	button kit.Area   // the header's Replay button
	date   selectDate // the Select date dialog (replaybar.go)
}

// replayContext is how many bars a window keeps before the start, and replayPage how many bars a page asks
// for after it (P); replayAhead is how near the window's end the cut comes before the next page is asked for.
const (
	replayContext = 500
	replayPage    = 1000
	replayAhead   = 100
)

// initReplay sets up the replay's button, toolbar and keys.
func (s *Shell) initReplay() {
	s.rp.rand = rand.New(rand.NewPCG(uint64(s.cfg.Now().UnixNano()), 7))
	s.initReplayBar()
}

// replaying is whether sl replays: every chart in all-charts mode, the session's chart in one-chart mode.
func (s *Shell) replaying(sl *slot) bool {
	rp := &s.rp
	return rp.has && (rp.sess.All || s.indexOf(sl) == rp.sess.Chart)
}

// replaySpeed is the speed the window remembers (Prefs.Charts.ReplaySpeed), DefaultSpeed when none.
func (s *Shell) replaySpeed() float64 {
	v := replay.DefaultSpeed
	s.prefs.view(func(p *Prefs) {
		if p.Charts.ReplaySpeed > 0 {
			v = p.Charts.ReplaySpeed
		}
	})
	return v
}

// stepEvery is how long a step lasts while playing.
func (s *Shell) stepEvery() time.Duration {
	sp := s.rp.sess.Speed
	if sp <= 0 {
		sp = replay.DefaultSpeed
	}
	return time.Duration(float64(time.Second) / sp)
}

// startReplay is the header's button: out of replay mode, it resumes the layout's saved replay, paused, or
// goes straight to picking a bar, with no start menu: its entries are behind the toolbar's caret (35.4); in
// replay mode it exits.
func (s *Shell) startReplay() {
	rp := &s.rp
	if rp.on {
		s.stopReplay()
		return
	}
	if r := s.savedReplay(); r != nil {
		s.resumeReplay(r)
		return
	}
	rp.on = true
	rp.sess.All = rp.syncAll
	s.keyFiltersChanged()
	s.startPicking()
}

// startPicking has the charts wait for the click that picks a start: every chart in all-charts mode, the
// active one otherwise, each with the start line under the pointer and what is right of it dimmed (PR 4's
// look, P until measurements [A]).
func (s *Shell) startPicking() {
	rp := &s.rp
	rp.picking = true
	// In one-chart mode the chart that replays picks, or the active one before there is a replay; a click on
	// another chart makes that one active and leaves the picking as it is, as TradingView's one-chart mode does.
	rp.pickChart = s.active
	if rp.has && !rp.sess.All {
		rp.pickChart = rp.sess.Chart
	}
	for i, sl := range s.slots {
		on := rp.sess.All || i == rp.pickChart
		sl.chart.ArmTool("") // the pick takes the next click, not a drawing tool
		sl.chart.PickBarWith(chart.BarPick{On: on, Line: on, DimRight: on})
	}
}

// Picking is whether the charts wait for a pick of the replay's start.
func (s *Shell) Picking() bool { return s.rp.picking }

// PrepareClose makes the next frame one that leaves no hidden pointer behind: the charts stop picking and the
// Eraser goes, and the pointer is the system's arrow over them. Gio hides the pointer for the whole process, and
// a window that goes while it is hidden may leave it so. It says whether anything was hiding it, so that the next
// frame is needed. It is for the window's goroutine.
func (s *Shell) PrepareClose() bool {
	hidden := s.rp.picking || s.bar.eraser
	if s.rp.picking {
		s.endPicking()
	}
	s.bar.eraser = false
	if s.chart != nil && s.chart.Cursor() == chart.CursorDot {
		hidden = true
	}
	s.closing = hidden
	return hidden
}

// endPicking ends the charts' wait for a pick.
func (s *Shell) endPicking() {
	s.rp.picking = false
	for _, sl := range s.slots {
		if sl.chart.PickingBar() {
			sl.chart.PickBar(false)
		}
	}
}

// replayPicks runs after the charts' Layout while the charts pick: a bar picked on one starts the replay at
// that bar's end, so that the bar is the last one shown; Esc on one ends the picking and leaves the toolbar
// and the replay under way, as TradingView Desktop's does (35.4). The toolbar's exit ends replay mode.
func (s *Shell) replayPicks() {
	rp := &s.rp
	if !rp.picking {
		return
	}
	for i, sl := range s.slots {
		if t, ok := sl.chart.PickedBar(); ok {
			tf := sl.shown.TF
			if d := sl.chart.Data(); d != nil && d.Tf != "" {
				tf = d.Tf
			}
			s.replayFrom(ta.EarliestEndOf(sl.shown.Symbol, t, tf), i)
			return
		}
	}
	for i, sl := range s.slots {
		if (rp.sess.All || i == rp.pickChart) && !sl.chart.PickingBar() {
			s.endPicking()
			return
		}
	}
}

// replayFrom starts a replay at the moment at, paused, with chart the pane it was started on: a picked
// bar's end, a date, the first available date or a random bar. A replay under way starts again there.
func (s *Shell) replayFrom(at int64, chartIdx int) {
	rp := &s.rp
	s.endPicking()
	was := rp.has
	rp.has, rp.on = true, true
	if !was {
		rp.sess.Speed, rp.sess.Step = s.replaySpeed(), ""
	}
	rp.sess.At, rp.sess.Playing, rp.sess.Chart = at, false, min(max(chartIdx, 0), len(s.slots)-1)
	rp.waiting, rp.failSaid = false, false
	s.keyFiltersChanged()
	s.forEachSlot(func(sl *slot) {
		switch {
		case s.replaying(sl) && s.replay.on:
			s.restartReplay(at)
		case s.replaying(sl):
			s.enterReplay()
		case s.replay.on:
			s.leaveReplay()
		}
	})
	rp.start = true
	s.stepTo(at)
	s.saveReplay()
}

// resumeReplay shows a saved replay: cut at its moment, paused (H2).
func (s *Shell) resumeReplay(r *state.ReplayState) {
	rp := &s.rp
	s.endPicking()
	rp.has, rp.on, rp.waiting, rp.failSaid = true, true, false, false
	rp.sess = replay.Session{Speed: s.replaySpeed(), All: rp.syncAll}
	if r.At != nil {
		rp.sess.At = int64(*r.At)
	}
	if r.Step != nil {
		rp.sess.Step = *r.Step
	}
	if r.Mode != nil {
		rp.sess.All = *r.Mode == "all"
	}
	if r.Chart != nil {
		rp.sess.Chart = min(max(*r.Chart, 0), len(s.slots)-1)
	}
	// A record saved playing is paused now, which the next write says.
	rp.saved, rp.known = replayKey(s.replayRecord(false)), r.Playing == nil || !*r.Playing
	s.keyFiltersChanged()
	s.forEachSlot(func(sl *slot) {
		if s.replaying(sl) {
			s.enterReplay()
		}
	})
	rp.start = true
	s.stepTo(rp.sess.At)
}

// enterReplay makes the chart the shell works on one that replays: its live bars are dropped from now on.
func (s *Shell) enterReplay() {
	rs := &s.replay
	if rs.on {
		return
	}
	pages := rs.lower.pages
	*rs = replayState{on: true, joined: true, lower: lowerBars{pages: pages}}
}

// restartReplay readies the chart the shell works on, which replays, for a new start at the moment at. It
// keeps its cut until the new one shows, so that no bar after either shows meanwhile. A window that doesn't
// hold the new start gives way to the load's bars, from which a new one is asked for when needed.
func (s *Shell) restartReplay(at int64) {
	rs := &s.replay
	// The update interval's bars are for the old start: those of the new one are asked for when needed.
	if lb := &rs.lower; lb.pages != nil {
		lb.pages.stop()
	}
	rs.lower = lowerBars{pages: rs.lower.pages}
	d := s.chart.Data()
	if !rs.window || d == nil {
		return
	}
	if len(d.Bars) > 0 && at >= ta.EarliestEndOf(d.Symbol, d.Bars[0].Time, d.Tf) && (rs.joined || at <= rs.to) {
		return
	}
	s.older.stop()
	nd := *d
	nd.Bars = rs.loaded
	s.chart.SetSeries(&nd)
	rs.data, rs.window, rs.loaded, rs.to, rs.joined, rs.ask = &nd, false, nil, 0, true, pageAsk{}
}

// leaveReplay shows the chart the shell works on live again: its cut goes, and a chart whose bars are a
// window or missed live bars is loaded again; the others compute their studies on all their bars again.
func (s *Shell) leaveReplay() {
	rs := &s.replay
	if !rs.on {
		return
	}
	s.older.stop()
	if rs.lower.pages != nil {
		rs.lower.pages.stop()
	}
	window, stale := rs.window, rs.stale
	pages := rs.lower.pages
	*rs = replayState{lower: lowerBars{pages: pages}}
	s.chart.SetReplay(nil)
	if window || stale {
		s.load(s.shown.Symbol, s.shown.TF, s.rangeBars(s.shown.Symbol, s.shown.TF, s.shown.Bars))
	} else {
		s.studies.due = true
	}
}

// stopReplayState ends the slot's replay when the slot goes: its pages stop.
func (s *Shell) stopReplayPages() {
	if p := s.replay.lower.pages; p != nil {
		p.stop()
	}
}

// stopReplay is the toolbar's exit and the header's button in replay mode: the replay is
// written as it is, paused (H2: "Bar Replay automatically saves your current session when you exit"), every
// chart is live again and the toolbar goes.
func (s *Shell) stopReplay() {
	rp := &s.rp
	if rp.has {
		rp.sess.Playing = false
		s.saveReplay()
	}
	s.endReplay()
}

// endReplay ends replay mode without writing anything.
func (s *Shell) endReplay() {
	rp := &s.rp
	s.endPicking()
	rp.on, rp.has, rp.stepping, rp.waiting, rp.forward, rp.failSaid = false, false, false, false, false, false
	rp.sess.Playing = false
	s.closeReplayMenus()
	s.keyFiltersChanged()
	s.forEachSlot(func(*slot) { s.leaveReplay() })
}

// jumpToRealTime is the toolbar's Jump to real-time: every chart live again and the replay taken out of the
// layout; the toolbar stays, so that another start can be picked from its menu.
func (s *Shell) jumpToRealTime() {
	rp := &s.rp
	if !rp.has {
		return
	}
	rp.has, rp.stepping, rp.waiting, rp.forward, rp.sess.Playing = false, false, false, false, false
	s.forEachSlot(func(*slot) { s.leaveReplay() })
	s.keyFiltersChanged()
	s.writeReplay(nil)
}

// togglePlay plays or pauses. A pause is written (H2); playing writes nothing until it pauses.
func (s *Shell) togglePlay() {
	rp := &s.rp
	if !rp.has {
		return
	}
	rp.sess.Playing = !rp.sess.Playing
	rp.due = time.Time{}
	if rp.sess.Playing {
		rp.due = rp.now.Add(s.stepEvery())
		return
	}
	rp.waiting = false
	s.saveReplay()
}

// pauseReplay pauses a replay that plays, and writes it.
func (s *Shell) pauseReplay() {
	if s.rp.has && s.rp.sess.Playing {
		s.togglePlay()
	}
}

// stepForward is the toolbar's forward button and ⇧→: one step, unless one is under way.
func (s *Shell) stepForward() {
	rp := &s.rp
	if !rp.has || rp.stepping {
		return
	}
	rp.forward = true
	s.stepOnce()
}

// setReplaySpeed sets the speed and remembers it (Prefs.Charts.ReplaySpeed, decision 8).
func (s *Shell) setReplaySpeed(v float64) {
	rp := &s.rp
	rp.sess.Speed = v
	if rp.sess.Playing {
		rp.due = rp.now.Add(s.stepEvery())
	}
	s.prefs.change(func(p *Prefs) bool {
		if p.Charts.ReplaySpeed == v {
			return false
		}
		p.Charts.ReplaySpeed = v
		return true
	})
}

// setReplayStep sets the update interval, "" for Auto: the charts are cut again at the moment, with a
// forming bar where the interval is shorter than theirs. It is written (H2).
func (s *Shell) setReplayStep(step string) {
	rp := &s.rp
	if !rp.has || rp.sess.Step == step {
		return
	}
	rp.sess.Step = step
	s.forEachSlot(func(sl *slot) {
		if s.replaying(sl) {
			if p := s.replay.lower.pages; p != nil {
				p.stop()
			}
			s.replay.lower = lowerBars{pages: s.replay.lower.pages}
		}
	})
	s.stepTo(rp.sess.At)
	s.saveReplay()
}

// setReplayMode is the toolbar's choice of one chart or all charts (H3): charts that join are cut at the
// moment, charts that leave are live again. In one-chart mode the active chart replays. It is written.
func (s *Shell) setReplayMode(all bool) {
	rp := &s.rp
	if rp.sess.All == all {
		return
	}
	rp.sess.All = all
	if !all {
		rp.sess.Chart = s.active
	}
	if !rp.has {
		if rp.picking {
			s.startPicking()
		}
		return
	}
	s.forEachSlot(func(sl *slot) {
		switch {
		case s.replaying(sl) && !s.replay.on:
			s.enterReplay()
		case !s.replaying(sl) && s.replay.on:
			s.leaveReplay()
		}
	})
	if !rp.stepping {
		s.stepTo(rp.sess.At)
	}
	s.saveReplay()
}

// replayRecord is the session as layouts[id].replay has it.
func (s *Shell) replayRecord(playing bool) *state.ReplayState {
	rp := &s.rp
	at := float64(rp.sess.At)
	mode := "one"
	if rp.sess.All {
		mode = "all"
	}
	chartIdx := rp.sess.Chart
	r := &state.ReplayState{At: &at, Mode: &mode, Chart: &chartIdx, Playing: &playing}
	if rp.sess.Step != "" {
		step := rp.sess.Step
		r.Step = &step
	}
	return r
}

// replayKey is a record as text, to tell whether it changed.
func replayKey(r *state.ReplayState) string {
	if r == nil {
		return ""
	}
	k := strconv.FormatFloat(*r.At, 'f', -1, 64) + " " + *r.Mode + " " + strconv.Itoa(*r.Chart) + " " + strconv.FormatBool(*r.Playing)
	if r.Step != nil {
		k += " " + *r.Step
	}
	return k
}

// saveReplay writes the session into the open layout, when it isn't what was written last.
func (s *Shell) saveReplay() {
	if s.rp.has {
		s.writeReplay(s.replayRecord(s.rp.sess.Playing))
	}
}

// writeReplay writes r as the replay of the layout the shell is bound to, nil to remove it, in one update,
// unless it is what was written last.
func (s *Shell) writeReplay(r *state.ReplayState) {
	rp := &s.rp
	key := replayKey(r)
	if rp.known && key == rp.saved && s.layoutID == rp.layoutID {
		return
	}
	rp.saved, rp.known = key, true
	now := s.cfg.Now()
	s.update(func(st *state.State) {
		// On a state without layouts the write makes the Unnamed layout, which the shell is bound to from then
		// on; a layout deleted elsewhere drops it, as any edit of it.
		s.boundOrDropped(layouts.SetReplay(st, s.layoutID, now, r))
	})
	rp.layoutID = s.layoutID
}

// savedReplay is the open layout's replay, nil when it has none.
func (s *Shell) savedReplay() *state.ReplayState {
	var r *state.ReplayState
	s.cfg.State.View(func(st *state.State) { r = layouts.OpenOf(st, s.layoutID).Replay })
	return r
}

// syncReplay follows a sync of the state: the mode a new replay starts in, the open layout (another one is
// left, its replay written, and the new one's resumed, paused), the grid's charts, and the symbols of the
// charts that replay, whose change ends the replay (P until measurements [A]). What writes the state waits
// for the next frame, as a sync runs inside an update.
func (s *Shell) syncReplay() {
	rp := &s.rp
	var id string
	var saved *state.ReplayState
	s.cfg.State.View(func(st *state.State) {
		o := layouts.OpenOf(st, s.layoutID)
		id, saved = o.ID, o.Replay
		rp.syncAll = st.Settings != nil && st.Settings.SyncReplay != nil && *st.Settings.SyncReplay
	})
	if !rp.synced {
		rp.synced, rp.layoutID = true, id
		if saved != nil {
			s.resumeReplay(saved)
		}
		return
	}
	if id != rp.layoutID {
		if rp.layoutID == "" { // the first layout edit made the Unnamed layout: the same charts
			rp.layoutID = id
		} else {
			// The shell opened, created or copied into another layout, which wrote the old one's replay in that
			// same update (replayLeaving), or its layout was deleted elsewhere.
			rp.layoutID, rp.saved, rp.known = id, "", false
			s.endReplay()
			if saved != nil {
				s.resumeReplay(saved)
			}
			return
		}
	}
	if !rp.has {
		return
	}
	// The chart that replays alone gone from a smaller grid ends the replay, written as it was, rather than
	// passing it to another chart. A symbol changed on a chart that replays ends it the same way, as the
	// toolbar's exit does (P until measurements [A]).
	end := !rp.sess.All && rp.sess.Chart >= len(s.slots)
	for _, sl := range s.slots {
		if rs := &sl.replay; rs.on && rs.symbol != "" && sl.shown.Symbol != rs.symbol {
			end = true
		}
	}
	switch {
	case rp.ended: // ended and written in the update that changed the symbol
		rp.ended = false
		s.endReplay()
	case end:
		rp.later = append(rp.later, func() {
			if rp.has {
				s.stopReplay()
			}
		})
	}
}

// replayInUpdate ends the replay in the window's own update that changes the symbol of a chart that replays
// (syncSymbol and setSymbolEverywhere, never an update that binds the shell to another layout),
// writing it paused into that update as the toolbar's exit would (P until measurements [A]): one update for
// the symbol and the replay. The sync after it ends replay mode without writing again.
func (s *Shell) replayInUpdate(st *state.State) {
	rp := &s.rp
	if !rp.has || rp.ended {
		return
	}
	o := layouts.OpenOf(st, s.layoutID)
	for _, sl := range s.slots {
		rs := &sl.replay
		p := sl.shown.Pane
		if !rs.on || rs.symbol == "" || p >= len(o.Panes) || o.Panes[p].Symbol == nil || *o.Panes[p].Symbol == rs.symbol {
			continue
		}
		rp.sess.Playing = false
		rec := s.replayRecord(false)
		s.boundOrDropped(layouts.SetReplay(st, s.layoutID, s.cfg.Now(), rec))
		rp.saved, rp.known, rp.layoutID, rp.ended = replayKey(rec), true, s.layoutID, true
		return
	}
}

// replayLeaving writes the replay of the layout the shell is leaving into st, in the update that opens,
// creates or copies into another (H2: leaving the layout saves the replay), unless the layout has it as it is.
// It runs inside that update, before the shell is bound to the other layout.
func (s *Shell) replayLeaving(st *state.State, now time.Time) {
	rp := &s.rp
	if !rp.has || s.layoutID == "" {
		return
	}
	rec := s.replayRecord(rp.sess.Playing)
	if rp.known && replayKey(rec) == rp.saved && rp.layoutID == s.layoutID {
		return
	}
	layouts.SetReplay(st, s.layoutID, now, rec)
	rp.saved, rp.known = replayKey(rec), true
}

// closeReplay writes the replay as it is when the window closes (H2).
func (s *Shell) closeReplay() {
	if s.rp.has {
		s.saveReplay()
	}
}

// ReplayStats is how many steps of the replay have shown since the window opened, how many charts replay, how
// many times all the charts have built their bodies, and whether every chart that replays has its bars and
// no page on its way: what the measured shell's -replay counts. It is for the goroutine that lays the shell out.
func (s *Shell) ReplayStats() (steps, charts, bodyBuilds int, ready bool) {
	ready = s.rp.has
	for _, sl := range s.slots {
		bodyBuilds += sl.chart.BodyBuilds()
		if !s.replaying(sl) {
			continue
		}
		charts++
		rs := &sl.replay
		if d := sl.chart.Data(); d == nil || rs.shownFor != d || rs.waitLoad || rs.ask.kind != noPage || rs.lower.asked.kind != noPage {
			ready = false
		}
	}
	return s.rp.shown, charts, bodyBuilds, ready
}

// PlayReplay plays the open layout's replay at speed steps a second, as the toolbar's play does, without
// remembering the speed: the measured shell's -replay (cmd/tradecraft-desktop). It does nothing without a
// replay. It is for the goroutine that lays the shell out.
func (s *Shell) PlayReplay(speed float64) {
	rp := &s.rp
	if !rp.has || speed <= 0 {
		return
	}
	rp.sess.Speed = speed
	if !rp.sess.Playing {
		rp.sess.Playing, rp.due = true, time.Time{}
	}
	s.cfg.Wake()
}

// replayFrame is the replay's part of a frame, after the loads, the live bars and the studies' results were
// taken: the pages that came, a step whose cuts and studies are all there shown at once, and while playing
// the next step when it is due, or a frame asked for at its time.
func (s *Shell) replayFrame(gtx layout.Context) {
	rp := &s.rp
	rp.now = gtx.Now
	for len(rp.later) > 0 {
		fn := rp.later[0]
		rp.later = rp.later[1:]
		fn()
	}
	if !rp.has {
		return
	}
	s.forEachSlot(func(sl *slot) {
		switch {
		case s.replaying(sl):
			s.enterReplay()
			s.takeReplayPages()
			s.guardCut() // before the chart is laid out: nothing after the moment shows, also for a frame
		case s.replay.on:
			s.leaveReplay()
		}
	})
	if !rp.stepping {
		// A load that came, of an interval changed during the replay or of a chart added to the grid, is cut at
		// the moment.
		for _, sl := range s.slots {
			if d := sl.chart.Data(); s.replaying(sl) && d != nil && d != sl.replay.data && sl.loads.Pending() == "" {
				s.stepTo(rp.sess.At)
				break
			}
		}
	}
	if rp.stepping {
		s.forEachSlot(func(sl *slot) {
			if rs := &s.replay; s.replaying(sl) && (!rs.cutOK || rs.data != s.chart.Data()) {
				rs.cutOK = false
				s.prepareCut()
			}
		})
		s.tryApply()
	}
	s.replayRetry(gtx)
	if !rp.stepping && rp.forward && !rp.waiting && !rp.sess.Playing {
		s.stepOnce() // a forward that waited for its page
	}
	if !rp.stepping && rp.sess.Playing && !rp.waiting {
		if rp.due.IsZero() {
			rp.due = gtx.Now.Add(s.stepEvery())
		}
		if !gtx.Now.Before(rp.due) {
			// The next step is due a step's time after this one was due, on the speed's clock, whenever this one
			// shows: a step that waits for its studies delays only itself. One that is more than a step late
			// starts the clock again from now, so that a wait for a page isn't made up in a burst of steps.
			rp.due = rp.due.Add(s.stepEvery())
			if rp.due.Before(gtx.Now) {
				rp.due = gtx.Now
			}
			s.stepOnce()
		}
	}
	if !rp.stepping && rp.sess.Playing && !rp.waiting {
		gtx.Execute(op.InvalidateCmd{At: rp.due})
	}
	for _, sl := range s.slots {
		if rs := &sl.replay; s.replaying(sl) && (rs.waitLoad || rs.ask.kind != noPage || rs.lower.asked.kind != noPage) {
			sl.chart.Loading = true
		}
	}
}

// replayRetry asks again for what a step waits for when nothing is on its way: a page that the pages refused
// during their wait after an error. It asks for a frame olderBackoff on and, at that frame, has the step or the
// waiting play or forward ask for its pages again.
func (s *Shell) replayRetry(gtx layout.Context) {
	rp := &s.rp
	stuck := rp.waiting
	for _, sl := range s.slots {
		rs := &sl.replay
		if !s.replaying(sl) {
			continue
		}
		if rs.waitLoad || rs.ask.kind != noPage || rs.lower.asked.kind != noPage {
			rp.retryAt = time.Time{} // on its way: its end wakes the window
			return
		}
		stuck = stuck || rp.stepping && !rs.cutOK
	}
	if !stuck {
		rp.retryAt = time.Time{}
		return
	}
	if rp.retryAt.IsZero() {
		rp.retryAt = gtx.Now.Add(olderBackoff)
	}
	if gtx.Now.Before(rp.retryAt) {
		gtx.Execute(op.InvalidateCmd{At: rp.retryAt})
		return
	}
	rp.retryAt, rp.waiting = time.Time{}, false
	if rp.stepping {
		s.forEachSlot(func(sl *slot) {
			if s.replaying(sl) && !s.replay.cutOK {
				s.prepareCut()
			}
		})
		s.tryApply()
	}
}

// guardCut gives the chart the shell works on, which replays, a safe cut at once when the one it shows may hold
// bars after the session's moment: when it has no cut, when its bars changed under the cut (an interval changed,
// a load, a window or a chart added to the grid), or when the cut was made for a later moment (a new start before
// it). The safe cut is the whole bars that have ended by the moment, none while they all end later (a window on
// its way), and the studies wait for values computed on it. Only a step forward keeps the cut it shows until its
// own cut and studies are there (tryApply).
func (s *Shell) guardCut() {
	rs := &s.replay
	d := s.chart.Data()
	if d == nil || len(d.Bars) == 0 {
		return
	}
	bound := s.rp.sess.At
	if _, has := s.chart.Replay(); has && rs.shownFor == d && rs.shownAt <= bound {
		return
	}
	r := chart.Replay{End: d.Bars[0].Time - 1}
	if k, ok := replay.CutIndex(d.Bars, d.Symbol, d.Tf, bound); ok {
		r.End = d.Bars[k].Time
	}
	s.chart.SetReplay(&r)
	rs.shownFor, rs.shownAt = d, bound
	s.studiesPendingNow()
}

// studiesPendingNow has the studies of the chart the shell works on wait for values computed on the bars it
// shows now: they draw nothing meanwhile.
func (s *Shell) studiesPendingNow() {
	if st := s.chart.Studies(); len(st) > 0 {
		pending := slices.Clone(st)
		for i := range pending {
			pending[i].Pending = true
		}
		s.chart.SetStudies(pending)
	}
	if s.needsRun() {
		s.studies.due = true
	}
}

// stepTo starts a step to the moment at: each chart that replays is cut there, and the step shows once every
// cut has its page and its studies (tryApply), which may be in this frame.
func (s *Shell) stepTo(at int64) {
	rp := &s.rp
	rp.stepping, rp.stepAt, rp.waiting = true, at, false
	s.forEachSlot(func(sl *slot) {
		if s.replaying(sl) {
			s.guardCut()
			rs := &s.replay
			rs.at, rs.cutOK, rs.readyOK, rs.ready, rs.pending = at, false, false, nil, nil
			s.prepareCut()
		}
	})
	s.tryApply()
}

// stepOnce takes the next step from the session's moment: the earliest next moment of the charts that
// replay, on the update interval or, with Auto, the largest interval common to them (from TradingView's help
// pages, section 33.8). A chart whose next bars are in a page that hasn't come makes the step wait. When no
// chart has a bar after the moment, the replay has reached the present and stops playing there (P until
// measurements [A]).
func (s *Shell) stepOnce() {
	rp := &s.rp
	at, step := rp.sess.At, s.stepInterval()
	now := s.cfg.Now().Unix()
	next, found, wait := int64(0), false, false
	s.forEachSlot(func(sl *slot) {
		if !s.replaying(sl) {
			return
		}
		if s.loadComing() {
			wait = true
			return
		}
		n, ok, w := s.nextMoment(at, step, now)
		wait = wait || w
		if ok && (!found || n < next) {
			next, found = n, true
		}
	})
	if !wait {
		rp.forward = false
	}
	switch {
	case wait:
		rp.waiting = true
	case !found:
		if rp.sess.Playing {
			rp.sess.Playing = false
			s.saveReplay()
		}
		s.host.Toast("The replay has reached the latest bars.", kit.Info)
	default:
		s.stepTo(next)
	}
}

// stepInterval is the interval the session steps by: the chosen update interval, or Auto's.
func (s *Shell) stepInterval() string {
	if s.rp.sess.Step != "" {
		return s.rp.sess.Step
	}
	var tfs []string
	for _, sl := range s.slots {
		if s.replaying(sl) {
			tfs = append(tfs, slotTf(sl))
		}
	}
	return replay.AutoStep(tfs...)
}

// slotTf is the interval of sl's bars: its data's, or what its pane asks for.
func slotTf(sl *slot) string {
	if d := sl.chart.Data(); d != nil && d.Tf != "" {
		return d.Tf
	}
	return sl.shown.TF
}

// formingStep is the update interval the chart the shell works on builds a forming bar with: the chosen one
// when it is shorter than the chart's interval and divides it, "" otherwise and with Auto, where a longer
// interval waits for its bars (H3: "charts with larger intervals wait for data from charts with smaller
// intervals"; P until measurements [P]).
func (s *Shell) formingStep(tf string) string {
	step := s.rp.sess.Step
	if step == "" || step == tf || s.replay.lower.none {
		return ""
	}
	if !slices.Contains(replay.Steps(tf), step) {
		return ""
	}
	return step
}

// nextMoment is the moment of the next step of the chart the shell works on after at: ok is false when it
// has no bar after at that has ended by now, and wait true when that bar is in a page still to come.
func (s *Shell) nextMoment(at int64, step string, now int64) (next int64, ok, wait bool) {
	rs := &s.replay
	d := s.chart.Data()
	if d == nil || len(d.Bars) == 0 {
		return 0, false, false
	}
	tf := d.Tf
	if fs := s.formingStep(tf); fs != "" {
		lb := &s.replay.lower
		if lb.from > at || !lb.done && lb.to <= replay.End(at, fs) {
			s.askLower(at)
			return 0, false, true
		}
		k := afterTime(lb.bars, at-replay.Duration(fs))
		for k < len(lb.bars) && replay.End(lb.bars[k].Time, fs) <= at {
			k++
		}
		if k < len(lb.bars) {
			if n := replay.End(lb.bars[k].Time, fs); n <= now {
				return n, true, false
			}
		}
		return 0, false, false
	}
	k, cut := replay.CutIndex(d.Bars, d.Symbol, tf, at)
	i := 0
	if cut {
		i = k + 1
	}
	if i >= len(d.Bars) || !rs.joined && d.Bars[len(d.Bars)-1].Time < at {
		if !rs.joined && !rs.noHistory {
			s.askNewer()
			return 0, false, true
		}
		return 0, false, false
	}
	n := replay.Next(d.Bars, d.Symbol, tf, at, step)
	if n > now {
		return 0, false, false
	}
	return n, true, false
}

// afterTime is the index of the first bar of bars that opened after t.
func afterTime(bars []series.Candle, t int64) int {
	i, _ := slices.BinarySearchFunc(bars, t+1, func(b series.Candle, t int64) int {
		switch {
		case b.Time < t:
			return -1
		case b.Time > t:
			return 1
		}
		return 0
	})
	return i
}

// prepareCut finds the cut of the chart the shell works on at its replay's moment: the last bar that has
// ended by then, or the bar forming then built from the update interval's bars. A cut that needs a page asks
// for it and waits.
func (s *Shell) prepareCut() {
	s.guardCut()
	rs := &s.replay
	at := rs.at
	if s.loadComing() {
		rs.waitLoad = true
		return
	}
	rs.waitLoad = false
	d := s.chart.Data()
	if d == nil || len(d.Bars) == 0 {
		rs.data = d
		s.setPending(nil)
		return
	}
	if d != rs.data {
		s.newReplayData(d)
	}
	bars, tf := d.Bars, d.Tf
	k, ok := replay.CutIndex(bars, d.Symbol, tf, at)
	if !ok {
		if s.askWindow(at) {
			return
		}
		s.setPending(&chart.Replay{End: bars[0].Time - 1}) // nothing has ended by then: no bars
		return
	}
	if rs.window && !rs.joined && (k >= len(bars)-replayAhead || rs.to < at) {
		s.askNewer()
		if rs.to < at {
			return // the bar forming at at is in the page to come
		}
	}
	r := chart.Replay{End: bars[k].Time}
	if fs := s.formingStep(tf); fs != "" && k+1 < len(bars) && bars[k+1].Time < at {
		open := bars[k+1].Time
		lb := &rs.lower
		if lb.from > open || !lb.done && lb.to < at {
			s.askLower(open)
			if !lb.none {
				return
			}
		} else if f, ok := replay.Forming(lb.bars, fs, open, at); ok {
			r = chart.Replay{End: open, Forming: &f}
		}
	}
	s.setPending(&r)
}

// setPending makes r the cut of the step for the chart the shell works on, nil for a chart without bars,
// and has its studies computed on it unless the chart shows it already.
func (s *Shell) setPending(r *chart.Replay) {
	rs := &s.replay
	rs.cutOK, rs.pending, rs.readyOK, rs.ready = true, r, false, nil
	cur, has := s.chart.Replay()
	rs.same = r == nil || has && sameCut(cur, *r)
	if !rs.same && s.needsRun() {
		s.studies.due = true
	}
}

// sameCut is whether two cuts show the same bars.
func sameCut(a, b chart.Replay) bool {
	if a.End != b.End || (a.Forming == nil) != (b.Forming == nil) {
		return false
	}
	return a.Forming == nil || *a.Forming == *b.Forming
}

// needsRun is whether the chart the shell works on has indicators to compute.
func (s *Shell) needsRun() bool { return len(indicators.SpecsOf(s.shown.Indicators)) > 0 }

// tryApply shows the step once every chart that replays has its cut and, unless the cut is the one it shows
// or the chart is hidden, the studies computed on it: each chart gets its cut and its studies in the same
// frame. Playing, the next step is due a step's time on.
func (s *Shell) tryApply() {
	rp := &s.rp
	if !rp.stepping {
		return
	}
	for _, sl := range s.slots {
		rs := &sl.replay
		if !s.replaying(sl) {
			continue
		}
		if !rs.cutOK {
			return
		}
		if !rs.same && !rs.readyOK && !s.hidden(sl) && len(indicators.SpecsOf(sl.shown.Indicators)) > 0 {
			return
		}
	}
	var moved []*slot // the charts whose cut this step moves
	s.forEachSlot(func(sl *slot) {
		if !s.replaying(sl) {
			return
		}
		rs := &s.replay
		if !rs.same {
			moved = append(moved, sl)
			s.chart.SetReplay(rs.pending)
			switch {
			case rs.readyOK:
				gen := s.chart.Generation()
				for i := range rs.ready {
					rs.ready[i].Generation = gen // computed on exactly the bars the cut shows
				}
				s.chart.SetStudies(rs.ready)
			case s.needsRun():
				s.studiesPendingNow() // a hidden chart: computed when it shows again
			}
		}
		rs.shownFor, rs.shownAt = s.chart.Data(), rs.at
		rs.symbol = s.shown.Symbol
		rs.cutOK, rs.readyOK, rs.ready, rs.pending, rs.same = false, false, nil, nil, false
	})
	// A step is a later moment of a replay that was under way: not its start, and not a new cut at the
	// same moment.
	step := !rp.start && rp.stepAt > rp.sess.At
	rp.stepping, rp.start = false, false
	if rp.stepAt != rp.sess.At {
		rp.shown++
	}
	rp.sess.At = rp.stepAt
	if step {
		s.runStepHooks(moved)
	}
	if !rp.sess.Playing {
		rp.due = time.Time{} // playing asks for its first step a step's time after it starts
	}
}

// replayCutOf is the cut the studies of the chart the shell works on are computed on: the step's under way,
// or the one the chart shows. ok is false when the chart doesn't replay.
func (s *Shell) replayCutOf() (r chart.Replay, at int64, ok bool) {
	rs := &s.replay
	if !rs.on {
		return chart.Replay{}, 0, false
	}
	if rs.cutOK && rs.pending != nil {
		return *rs.pending, rs.at, true
	}
	if cur, has := s.chart.Replay(); has {
		return cur, s.rp.sess.At, true
	}
	return chart.Replay{}, 0, false
}

// cutBars is raw cut at r as the chart shows it: the bars that opened up to r.End, with the forming bar in
// place of the last. It is a new slice.
func cutBars(raw []series.Candle, r chart.Replay) []series.Candle {
	k := afterTime(raw, r.End)
	out := slices.Clone(raw[:k])
	if r.Forming != nil {
		if n := len(out); n > 0 && r.Forming.Time <= out[n-1].Time {
			out[n-1] = *r.Forming
		} else {
			out = append(out, *r.Forming)
		}
	}
	return out
}

// replayRun is what a run of the studies of a chart in replay is computed on: the cut bars, and the bars of
// other intervals that ended by the cut's moment, as the browser's computeIndicator filters them.
func (s *Shell) replayRun(raw []series.Candle, tf string, mtf indicators.MTF, when indicators.Times) ([]series.Candle, indicators.MTF, indicators.Times, *chart.Replay) {
	r, at, ok := s.replayCutOf()
	if !ok {
		return raw, mtf, when, nil
	}
	cut := cutBars(raw, r)
	if n := len(cut); n > 0 && r.Forming == nil {
		// The newest bar is whole, with whatever prices it has from after its interval: what had closed by the
		// last of them shows on it, as it does on the same bar once the replay has gone on.
		at = max(at, replay.EndAt(raw, n-1, when.Symbol, tf)+when.ChartLate)
	}
	late := when.Late
	when.AsOf = func(string) int64 { return at }
	return cut, func(tf string) ([]series.Candle, error, bool) {
		bars, err, ready := mtf(tf)
		if !ready || err != nil {
			return bars, err, ready
		}
		k := indicators.Closed(indicators.Bars{List: bars, Tf: tf, Late: late(tf), Symbol: when.Symbol}, at)
		if k == 0 {
			return nil, nil, true
		}
		return bars[:k:k], nil, true
	}, when, &r
}

// holdReplayRun keeps a run's result for the step under way, which shows it with its cut (tryApply), and
// reports whether it did: a result for another cut is dropped, as the step's own run is coming. A run
// that failed as a whole is the step's result with its error.
func (s *Shell) holdReplayRun(val *studyRun, err error) bool {
	rs := &s.replay
	if !rs.on {
		return false
	}
	if err == nil && (val == nil || val.cut == nil) {
		// Computed on all the bars, before the chart replayed: it would show values after the cut.
		s.studies.due = true
		return true
	}
	if !rs.cutOK || rs.same || rs.readyOK {
		// No step waits for it: one that was computed on another cut than the chart's shows nothing true.
		if err == nil {
			if cur, has := s.chart.Replay(); !has || !sameCut(cur, *val.cut) {
				s.studies.due = true
				return true
			}
		}
		return false
	}
	if err != nil {
		rs.ready, rs.readyOK = s.failedStudies(err), true
		return true
	}
	if val.cut == nil || rs.pending == nil || !sameCut(*val.cut, *rs.pending) {
		return true
	}
	rs.ready, rs.readyOK = val.studies, true
	return true
}

// replayDropsLive is whether the chart the shell works on replays, which takes no live bars (Review Focus 3):
// what its feed brought is dropped, and the chart is loaded again when the replay ends.
func (s *Shell) replayDropsLive() bool {
	rs := &s.replay
	if !rs.on {
		return false
	}
	l := &s.live
	l.mu.Lock()
	if len(l.queue) > 0 {
		rs.stale = true
	}
	l.queue = nil
	l.mu.Unlock()
	if _, ok := l.reloads.Take(); ok {
		rs.stale = true
	}
	return true
}

// replayClock is the moment the bottom bar's clock shows while the active chart replays: the session's (P).
func (s *Shell) replayClock() (time.Time, bool) {
	if !s.cur().replay.on {
		return time.Time{}, false
	}
	t := time.Unix(s.rp.sess.At, 0)
	if s.shown.UTC {
		t = t.UTC()
	}
	return t, true
}

// runStepHooks calls the registered hooks for each of the charts a step moved, within it, with the last
// bar it shows (addReplayStepHook).
func (s *Shell) runStepHooks(moved []*slot) {
	if len(replayStepHooks) == 0 {
		return
	}
	for _, sl := range moved {
		if !s.hasSlot(sl) {
			continue
		}
		s.within(sl, func() {
			d := s.chart.Data()
			r, ok := s.chart.Replay()
			if d == nil || !ok {
				return
			}
			var bar series.Candle
			switch k := afterTime(d.Bars, r.End); {
			case r.Forming != nil:
				bar = *r.Forming
			case k > 0:
				bar = d.Bars[k-1]
			default:
				return
			}
			for _, fn := range replayStepHooks {
				fn(s, sl, bar)
			}
		})
	}
}
