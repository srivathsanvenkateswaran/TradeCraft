package shell

import (
	"image"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"
	"tradecraft/internal/desktop/chart/scale"

	"gioui.org/io/key"

	"tradecraft/internal/desktop/layouts"
	"tradecraft/internal/desktop/replay"
	"tradecraft/internal/series"
	"tradecraft/internal/state"
)

// barsOf is n bars of tf whose last one opened at last, each a step of tf before the next.
func barsOf(tf string, n int, last time.Time) []series.Candle {
	d := time.Duration(replay.Duration(tf)) * time.Second
	bars := make([]series.Candle, n)
	for i := range bars {
		t := last.Add(-time.Duration(n-1-i) * d).Unix()
		p := 100 + float64(i%37)
		bars[i] = series.Candle{Time: t, Open: p, High: p + 2, Low: p - 2, Close: p + 1, Volume: 10}
	}
	return bars
}

// replayBars is what the replay tests' data serves for each interval: hourly bars whose last is still open,
// and 4-hourly, daily and weekly ones that have all ended by testStart.
func replayBars() map[string][]series.Candle {
	day := testStart.Truncate(24 * time.Hour)
	return map[string][]series.Candle{
		"1h": openBars,
		"4h": barsOf("4h", 500, testStart.Add(-4*time.Hour)),
		"1D": barsOf("1D", 500, day.Add(-24*time.Hour)),
		"1W": barsOf("1W", 200, day.Add(-7*24*time.Hour)),
	}
}

const oneHourly = `{"panes":[{"symbol":"BINANCE:BTCUSDT","tf":"1h"}]}`

// replayShell is a shell on stateJSON whose charts have loaded, with replayBars, after setup.
func replayShell(t *testing.T, stateJSON string, setup func(f *fakeData)) *testShell {
	t.Helper()
	ts := openTestShellWith(t, stateJSON, &memPrefs{}, image.Pt(1280, 800), 1, func(f *fakeData, _ *Config) {
		f.tfBars = replayBars()
		if setup != nil {
			setup(f)
		}
	})
	waitForAll(t, ts)
	return ts
}

// startAt starts a replay at the end of the bar at index i of slot k's bars, and lays out its frame.
func (ts *testShell) startAt(k, i int) int64 {
	d := ts.slots[k].chart.Data()
	at := replay.End(d.Bars[i].Time, d.Tf)
	ts.replayFrom(at, k)
	ts.w.Frame()
	return at
}

// cutOf is the open time of the last bar slot k shows in replay, and whether it replays.
func (ts *testShell) cutOf(k int) (int64, bool) {
	r, ok := ts.slots[k].chart.Replay()
	return r.End, ok
}

// savedReplay is the open layout's replay as the store has it.
func (ts *testShell) savedReplay() *state.ReplayState {
	var r *state.ReplayState
	ts.store.View(func(st *state.State) { r = layouts.OpenOf(st, ts.layoutID).Replay })
	return r
}

// replayWrites counts the store's changes of the layouts from now on.
func (ts *testShell) replayWrites(t *testing.T) *int {
	n := new(int)
	cancel := ts.store.Subscribe(func(c state.Change) {
		if slices.Contains(c.Keys, "layouts") {
			*n++
		}
	})
	t.Cleanup(cancel)
	return n
}

// waitReplay lays out frames until the step under way is shown and no page is in flight.
func waitReplay(t *testing.T, ts *testShell) {
	t.Helper()
	deadline := time.After(5 * time.Second)
	for {
		ts.w.Frame()
		busy := ts.rp.stepping
		for _, sl := range ts.slots {
			if sl.replay.ask.kind != noPage || sl.replay.lower.asked.kind != noPage || sl.studies.runs.Busy() || sl.studies.due {
				busy = true
			}
		}
		if !busy {
			return
		}
		select {
		case <-ts.data.woke:
		case <-deadline:
			sl := ts.slots[0]
			t.Fatalf("the replay's step didn't show: stepping %v, the first chart's cut known %v, page %+v, update interval page %+v", ts.rp.stepping, sl.replay.cutOK, sl.replay.ask, sl.replay.lower.asked)
		case <-time.After(20 * time.Millisecond):
		}
	}
}

func TestTheReplayButton(t *testing.T) {
	ts := replayShell(t, oneHourly, nil)
	r := ts.headerItemRect("replay")
	inds := button(t, ts.w, indsLabel)
	// After the Indicators button, its chevron and a separator, where TradingView's Alert and Replay are (31.1);
	// Alert is stage 4's.
	if chev := ts.headerItemRect("indtemplates"); chev.Min.X != inds.Max.X || r.Min.X != chev.Max.X+separatorWidth || r.Dy() != 38 {
		t.Errorf("Replay is at %v, the Indicators button at %v", r, inds)
	}
	if b := button(t, ts.w, replayLabel); b != r {
		t.Errorf("the button called Replay is at %v, the item at %v", b, r)
	}
	if tip := ts.rp.button.Tip.Name; tip != "Bar replay" {
		t.Errorf("its tooltip is %q", tip)
	}
	if _, ok := ts.w.FindButton(jumpToRealTime); ok {
		t.Error("the toolbar shows before replay")
	}
	press(t, ts.w, replayLabel)
	ts.w.Frame()
	if !ts.rp.on || ts.rp.bar.rect.Empty() {
		t.Error("the button didn't start replay mode")
	}
	if ts.regions.chart.Max.Y != ts.rp.bar.rect.Min.Y || ts.rp.bar.rect.Max.Y != ts.regions.bottom.Min.Y {
		t.Errorf("the toolbar at %v isn't between the charts %v and the bottom bar %v", ts.rp.bar.rect, ts.regions.chart, ts.regions.bottom)
	}
	press(t, ts.w, replayLabel)
	ts.w.Frame()
	if ts.rp.on {
		t.Error("the button didn't end replay mode")
	}
}

func TestTheButtonStartsPicking(t *testing.T) {
	ts := replayShell(t, `{"layout":"2h","panes":[{"symbol":"A","tf":"1h"},{"symbol":"B","tf":"1h"}],"settings":{"syncReplay":true}}`, nil)
	press(t, ts.w, replayLabel)
	ts.w.Frame()
	for i, sl := range ts.slots {
		if !sl.chart.PickingBar() {
			t.Errorf("chart %d isn't picking in all-charts mode", i)
		}
	}
	ts.endReplay()
	ts.update(func(st *state.State) { st.Settings.SyncReplay = nil })
	press(t, ts.w, replayLabel)
	ts.w.Frame()
	if !ts.slots[0].chart.PickingBar() || ts.slots[1].chart.PickingBar() {
		t.Errorf("in one-chart mode the charts pick: %v %v", ts.slots[0].chart.PickingBar(), ts.slots[1].chart.PickingBar())
	}
}

func TestAPickStartsTheReplay(t *testing.T) {
	ts := replayShell(t, `{"layout":"2h","panes":[{"symbol":"A","tf":"1h"},{"symbol":"B","tf":"1h"}],"settings":{"syncReplay":true}}`, nil)
	press(t, ts.w, replayLabel)
	ts.w.Frame()
	ts.w.Move(ts.inSlot(0, 0.5, 0.5))
	ts.w.Frame()
	ts.w.Click(ts.inSlot(0, 0.5, 0.5))
	ts.w.Frame()
	if ts.rp.picking || !ts.rp.has {
		t.Fatalf("the pick didn't start the replay: picking %v, has %v", ts.rp.picking, ts.rp.has)
	}
	at := ts.rp.sess.At
	for i := range ts.slots {
		end, ok := ts.cutOf(i)
		if !ok || replay.End(end, "1h") != at {
			t.Errorf("chart %d is cut at %d %v, want the bar that ends at %d", i, end, ok, at)
		}
	}
	if d := ts.slots[0].chart.Data(); at >= replay.End(d.Bars[len(d.Bars)-1].Time, "1h") || at <= d.Bars[0].Time {
		t.Errorf("the start %d isn't among the bars", at)
	}
	ts.store.View(func(st *state.State) {
		o := layouts.OpenOf(st, "")
		if len(o.Panes) != 2 || *o.Panes[0].Symbol != "A" || *o.Panes[0].TF != "1h" || o.Panes[0].Look != nil {
			t.Errorf("the panes changed: %+v", o.Panes)
		}
	})
	if r := ts.savedReplay(); r == nil || int64(*r.At) != at || *r.Mode != "all" || *r.Playing {
		t.Errorf("the replay written is %+v", r)
	}
}

// Esc ends the picking but leaves replay mode and its toolbar (35.4); the toolbar's exit ends it.
func TestEscWhilePickingEnds(t *testing.T) {
	ts := replayShell(t, oneHourly, nil)
	press(t, ts.w, replayLabel)
	ts.w.Frame()
	ts.w.Move(ts.inSlot(0, 0.5, 0.5))
	ts.w.Frame()
	ts.w.Press(key.NameEscape, 0)
	ts.w.Frame()
	if !ts.rp.on || ts.rp.picking || ts.slots[0].chart.PickingBar() || ts.rp.bar.rect.Empty() {
		t.Errorf("after Esc replay mode %v, picking %v, toolbar %v", ts.rp.on, ts.slots[0].chart.PickingBar(), ts.rp.bar.rect)
	}
	// Select bar picks again, without opening the start menu.
	press(t, ts.w, selectBarLabel)
	ts.w.Frame()
	if !ts.slots[0].chart.PickingBar() || ts.rp.bar.startMenu.IsOpen(&ts.host) {
		t.Errorf("Select bar: picking %v, start menu open %v", ts.slots[0].chart.PickingBar(), ts.rp.bar.startMenu.IsOpen(&ts.host))
	}
	ts.w.Press(key.NameEscape, 0)
	ts.w.Frame()
	press(t, ts.w, exitReplayLabel)
	ts.w.Frame()
	if ts.rp.on || !ts.rp.bar.rect.Empty() {
		t.Error("the exit left replay mode on")
	}
}

// The toolbar is 49 high, its buttons 38 high, and the group is centred (35.4).
func TestTheReplayToolbarSizes(t *testing.T) {
	ts := replayShell(t, oneHourly, nil)
	press(t, ts.w, replayLabel)
	ts.w.Frame()
	if h := ts.rp.bar.rect.Dy(); h != 49 {
		t.Errorf("the toolbar is %d high", h)
	}
	r := ts.rp.bar.rect
	exit := button(t, ts.w, exitReplayLabel)
	pick := button(t, ts.w, selectBarLabel)
	caret := button(t, ts.w, startMenuLabel)
	for name, b := range map[string]image.Rectangle{"exit": exit, "Select bar": pick, "caret": caret} {
		if b.Dy() != 38 {
			t.Errorf("%s is %d high", name, b.Dy())
		}
	}
	if caret.Dx() != 24 || caret.Min.X != pick.Max.X {
		t.Errorf("the caret is %v after Select bar %v", caret, pick)
	}
	real := button(t, ts.w, jumpToRealTime)
	if real.Dx() != 38 {
		t.Errorf("Jump to real-time is %d wide", real.Dx())
	}
	left, right := pick.Min.X-r.Min.X, r.Max.X-real.Max.X
	if d := left - right; d < -1 || d > 1 {
		t.Errorf("the group isn't centred: %d before it and %d after", left, right)
	}
	if exit.Max.X > r.Max.X {
		t.Errorf("the exit %v is outside the toolbar %v", exit, r)
	}
}

func TestSelectDateOpensTheCalendar(t *testing.T) {
	ts := replayShell(t, oneHourly, nil)
	press(t, ts.w, replayLabel)
	ts.w.Frame()
	press(t, ts.w, startMenuLabel)
	ts.w.Frame()
	pressText(t, ts, selectDateLabel)
	ts.w.Frame()
	if !ts.rp.date.dialog.IsOpen(&ts.host) {
		t.Fatal("Select date… didn't open the dialog")
	}
	if _, ok := ts.w.Find(selectDateTitle); !ok {
		t.Errorf("no title %q among %v", selectDateTitle, ts.w.Texts())
	}
	// A day picked in the calendar and Start replay: the replay starts at that day's first bar.
	d := ts.slots[0].chart.Data()
	day := time.Unix(d.Bars[200].Time, 0).UTC().Truncate(24 * time.Hour)
	ts.rp.date.row.set(day, 0)
	press(t, ts.w, selectDateGo)
	ts.w.Frame()
	if !ts.rp.has {
		t.Fatal("Start replay didn't start it")
	}
	// The bars open at half past: the day's first moment is in the bar that opened at 23:30 the day before.
	if end, _ := ts.cutOf(0); end != day.Unix()-1800 {
		t.Errorf("the replay starts at %v, want the bar that holds %v", time.Unix(end, 0).UTC(), day)
	}
}

func TestFirstAvailableAndRandom(t *testing.T) {
	ts := replayShell(t, oneHourly, nil)
	bars := ts.slots[0].chart.Data().Bars
	ts.rp.on = true
	ts.pickStart(startFirst)
	ts.w.Frame()
	if end, ok := ts.cutOf(0); !ok || end != bars[100].Time {
		t.Errorf("the first available date is %d %v, want the 101st bar", end, ok)
	}
	for range 20 {
		ts.pickStart(startRandom)
		ts.w.Frame()
		end, ok := ts.cutOf(0)
		if !ok || end < bars[100].Time || end > bars[len(bars)-101].Time {
			t.Fatalf("a random bar at %d %v is out of its range", end, ok)
		}
	}
}

func TestPlayAsksForTimedFrames(t *testing.T) {
	ts := replayShell(t, oneHourly, nil)
	at := ts.startAt(0, 300)
	ts.setReplaySpeed(2)
	ts.w.Frame()
	press(t, ts.w, "Play")
	ts.w.Frame()
	start := ts.w.Now()
	if next, ok := ts.w.Wakeup(); !ok || !next.Equal(start.Add(500*time.Millisecond)) {
		t.Fatalf("playing at 2 asks for a frame at %v %v, want 500 ms on", next.Sub(start), ok)
	}
	frames := ts.w.Frames()
	ts.w.Advance(499 * time.Millisecond)
	if ts.w.Frames() != frames || ts.rp.sess.At != at {
		t.Errorf("%d frames before the step's time", ts.w.Frames()-frames)
	}
	ts.w.Advance(time.Millisecond)
	if ts.rp.sess.At != at+3600 {
		t.Errorf("after 500 ms the replay is at %d, want %d", ts.rp.sess.At, at+3600)
	}
	ts.w.Advance(2 * time.Second)
	if ts.rp.sess.At != at+5*3600 {
		t.Errorf("after 2.5 s the replay is at %d, want 5 steps on", (ts.rp.sess.At-at)/3600)
	}
	if !strings.Contains(ts.rp.bar.play.Tip.Name, "Pause") {
		t.Errorf("the play button's tooltip is %q while playing", ts.rp.bar.play.Tip.Name)
	}
}

func TestForwardSteps(t *testing.T) {
	ts := replayShell(t, oneHourly, nil)
	at := ts.startAt(0, 300)
	bars := ts.slots[0].chart.Data().Bars
	press(t, ts.w, "Forward")
	ts.w.Frame()
	if end, _ := ts.cutOf(0); end != bars[301].Time || ts.rp.sess.At != at+3600 || ts.rp.sess.Playing {
		t.Errorf("forward cut at %d, want the next bar %d", end, bars[301].Time)
	}
}

func TestTheSpeedIsRemembered(t *testing.T) {
	mem := &memPrefs{}
	ts := openTestShellWith(t, oneHourly, mem, image.Pt(1280, 800), 1, func(f *fakeData, _ *Config) { f.tfBars = replayBars() })
	waitForAll(t, ts)
	if v := ts.replaySpeed(); v != replay.DefaultSpeed {
		t.Errorf("the speed is %v before one is chosen", v)
	}
	ts.startAt(0, 300)
	press(t, ts.w, "1x")
	ts.w.Frame()
	pressText(t, ts, "3x")
	ts.w.Frame()
	if ts.rp.sess.Speed != 3 {
		t.Errorf("the speed is %v", ts.rp.sess.Speed)
	}
	ts.Close()
	if b, _ := mem.saved(); !strings.Contains(string(b), `"replaySpeed":3`) {
		t.Errorf("the prefs saved are %s", b)
	}
	ts2 := openTestShell(t, oneHourly, mem, image.Pt(1280, 800), 1)
	if v := ts2.replaySpeed(); v != 3 {
		t.Errorf("a new window's speed is %v", v)
	}
}

func TestExitGoesLive(t *testing.T) {
	ts := replayShell(t, oneHourly, nil)
	ts.startAt(0, 300)
	feeds := len(ts.data.feeds)
	last := ts.slots[0].chart.Data().Bars[499]
	// A live bar during the replay doesn't reach the chart.
	moved := last
	moved.Close += 50
	ts.data.feeds[len(ts.data.feeds)-1].tick(moved)
	ts.w.Frame()
	if b := ts.slots[0].chart.Data().Bars[499]; b != last {
		t.Errorf("a live bar reached the replay: %+v", b)
	}
	press(t, ts.w, exitReplayLabel)
	ts.w.Frame()
	waitForAll(t, ts)
	if _, ok := ts.cutOf(0); ok || ts.rp.on {
		t.Error("the chart is still in replay")
	}
	if len(ts.data.feeds) <= feeds {
		t.Error("the chart that missed live bars wasn't loaded again with a new feed")
	}
	if r := ts.savedReplay(); r == nil || *r.Playing {
		t.Errorf("the exit didn't keep the replay, paused: %+v", r)
	}
}

func TestASymbolChangeEndsTheReplay(t *testing.T) {
	ts := replayShell(t, oneHourly, nil)
	ts.startAt(0, 300)
	ts.togglePlay()
	ts.w.Frame()
	ts.w.Advance(3 * time.Second)
	at := ts.rp.sess.At // played on: the layout has the start, not this
	updates := 0
	cancel := ts.store.Subscribe(func(state.Change) { updates++ })
	t.Cleanup(cancel)
	ts.setSymbol("BINANCE:ETHUSDT")
	waitForAll(t, ts)
	ts.w.Frame()
	if ts.rp.has || ts.rp.on {
		t.Error("the replay goes on after a symbol change")
	}
	if _, ok := ts.cutOf(0); ok {
		t.Error("the new symbol is cut")
	}
	// Written as the toolbar's exit writes it, paused where it was, in the update that changed the symbol.
	if r := ts.savedReplay(); r == nil || *r.Playing || int64(*r.At) != at {
		t.Errorf("the layout's replay is %+v, want it paused at %d", r, at)
	}
	if updates != 1 {
		t.Errorf("%d updates for the symbol and the replay", updates)
	}
}

// On a state without layouts the replay's first write makes the Unnamed layout and binds the shell to it, so
// that opening another layout writes the replay there.
func TestAReplayOnAStateWithoutLayoutsBindsTheShell(t *testing.T) {
	ts := replayShell(t, oneHourly, nil)
	ts.startAt(0, 300)
	if ts.layoutID == "" {
		t.Fatal("the shell isn't bound to the layout the replay was written to")
	}
	id := ts.layoutID
	ts.togglePlay()
	ts.w.Frame()
	ts.w.Advance(3 * time.Second)
	at := ts.rp.sess.At
	ts.newLayout("other")
	ts.w.Frame()
	var r *state.ReplayState
	ts.store.View(func(st *state.State) { r = layouts.OpenOf(st, id).Replay })
	if r == nil || int64(*r.At) != at {
		t.Errorf("the left layout's replay is %+v, want the moment %d", r, at)
	}
}

// In one-chart mode a click on another chart while picking makes it active and leaves the picking on the chart
// that picks.
func TestPickingInOneChartModeStaysOnItsChart(t *testing.T) {
	ts := replayShell(t, `{"layout":"2h","panes":[{"symbol":"A","tf":"1h"},{"symbol":"B","tf":"1h"}]}`, nil)
	press(t, ts.w, replayLabel)
	ts.w.Frame()
	ts.w.Click(ts.inSlot(1, 0.5, 0.5))
	ts.w.Frame()
	ts.w.Frame()
	if !ts.rp.on || !ts.slots[0].chart.PickingBar() || ts.active != 1 {
		t.Errorf("a click on the other chart: replay mode %v, the first chart picking %v, active %d", ts.rp.on, ts.slots[0].chart.PickingBar(), ts.active)
	}
}

// A grid that loses the chart that replays alone ends its replay, written as it was, rather than giving it to
// another chart.
func TestAGridWithoutTheReplayingChartEndsTheReplay(t *testing.T) {
	ts := replayShell(t, `{"layout":"2h","panes":[{"symbol":"A","tf":"1h"},{"symbol":"B","tf":"1h"}]}`, nil)
	ts.startAt(1, 300)
	ts.update(func(st *state.State) {
		layouts.Edit(st, "", testStart, func(l *state.Layout) {
			g := "s"
			l.Grid = &g
		})
	})
	waitForAll(t, ts)
	ts.w.Frame()
	if ts.rp.has {
		t.Error("the replay went on to the chart that stayed")
	}
	if _, ok := ts.cutOf(0); ok {
		t.Error("the chart that stayed is cut")
	}
	if r := ts.savedReplay(); r == nil || *r.Chart != 1 {
		t.Errorf("the layout's replay is %+v", r)
	}
}

// Opening another layout while the replay is paused, and written as it is, writes nothing more for it.
func TestLeavingAPausedReplayWritesNothingMore(t *testing.T) {
	ts := replayShell(t, replayLayouts, nil)
	ts.startAt(0, 300)
	var before *state.ReplayState
	ts.store.View(func(st *state.State) { before = layouts.OpenOf(st, "A").Replay })
	writes := ts.replayWrites(t)
	ts.openLayout("B")
	ts.w.Frame()
	waitForAll(t, ts)
	var after *state.ReplayState
	ts.store.View(func(st *state.State) { after = layouts.OpenOf(st, "A").Replay })
	if *writes != 1 || replayKey(after) != replayKey(before) { // opening B, and nothing more
		t.Errorf("%d updates of the layouts, A's replay %+v from %+v", *writes, after, before)
	}
}

func TestAnIntervalChangeKeepsTheMoment(t *testing.T) {
	ts := replayShell(t, oneHourly, nil)
	at := ts.startAt(0, 301)
	ts.setTf("4h")
	waitForAll(t, ts)
	waitReplay(t, ts)
	if ts.rp.sess.At != at {
		t.Errorf("the moment moved from %d to %d", at, ts.rp.sess.At)
	}
	four := ts.slots[0].chart.Data().Bars
	want, _ := replay.Cut(four, "", "4h", at)
	if end, ok := ts.cutOf(0); !ok || end != want {
		t.Errorf("the 4h chart is cut at %d %v, want %d", end, ok, want)
	}
}

func TestTheReplayKeys(t *testing.T) {
	ts := replayShell(t, oneHourly, nil)
	at := ts.startAt(0, 300)
	ts.w.Press(key.NameRightArrow, key.ModShift)
	ts.w.Frame()
	if ts.rp.sess.At != at+3600 {
		t.Errorf("⇧→ didn't step: %d", ts.rp.sess.At-at)
	}
	ts.w.Press(key.NameDownArrow, key.ModShift)
	ts.w.Frame()
	if !ts.rp.sess.Playing {
		t.Error("⇧↓ didn't play")
	}
	ts.w.Press(key.NameDownArrow, key.ModShift)
	ts.w.Frame()
	if ts.rp.sess.Playing {
		t.Error("⇧↓ didn't pause")
	}
	// In a text field the keys are the field's.
	ts.openSelectDate()
	ts.w.Frame()
	ts.w.Frame()
	ts.w.Press(key.NameDownArrow, key.ModShift)
	ts.w.Press(key.NameRightArrow, key.ModShift)
	ts.w.Frame()
	if ts.rp.sess.Playing || ts.rp.sess.At != at+3600 {
		t.Error("a replay key fired in a text field")
	}
}

func TestAReplayIsSavedWhenPaused(t *testing.T) {
	ts := replayShell(t, oneHourly, nil)
	ts.startAt(0, 100)
	writes := ts.replayWrites(t)
	ts.togglePlay()
	ts.w.Frame()
	ts.w.Advance(20 * time.Second)
	if *writes != 0 {
		t.Errorf("%d writes while playing", *writes)
	}
	at := ts.rp.sess.At
	ts.togglePlay()
	ts.w.Frame()
	if *writes != 1 {
		t.Errorf("%d writes for the pause", *writes)
	}
	if r := ts.savedReplay(); r == nil || int64(*r.At) != at || *r.Playing {
		t.Errorf("the pause wrote %+v, want the moment %d", r, at)
	}
}

const replayLayouts = `{"layout":"1","panes":[{"symbol":"BINANCE:BTCUSDT","tf":"1h"}],"active":0,"layoutId":"A","layouts":{` +
	`"A":{"layout":"s","panes":[{"symbol":"BINANCE:BTCUSDT","tf":"1h"}],"active":0},` +
	`"B":{"layout":"s","panes":[{"symbol":"BINANCE:BTCUSDT","tf":"1h"}],"active":0}}}`

func TestLeavingTheLayoutSavesIt(t *testing.T) {
	ts := replayShell(t, replayLayouts, nil)
	ts.startAt(0, 300)
	ts.togglePlay()
	ts.w.Frame()
	ts.w.Advance(3 * time.Second)
	at := ts.rp.sess.At
	// Opening B writes A's replay in the same update.
	writes := ts.replayWrites(t)
	ts.openLayout("B")
	if *writes != 1 {
		t.Errorf("opening B took %d updates", *writes)
	}
	ts.w.Frame()
	waitForAll(t, ts)
	var a *state.ReplayState
	ts.store.View(func(st *state.State) { a = layouts.OpenOf(st, "A").Replay })
	if a == nil || int64(*a.At) != at {
		t.Errorf("A's replay is %+v, want the moment %d", a, at)
	}
	if ts.rp.has {
		t.Error("B, which has no replay, replays")
	}
}

// A window is bound to its layout: another window opening another layout leaves its replay as it is.
func TestAnotherWindowsLayoutLeavesTheReplay(t *testing.T) {
	ts := replayShell(t, replayLayouts, nil)
	at := ts.startAt(0, 300)
	ts.store.Update("test", func(st *state.State) { id := "B"; st.LayoutID = &id })
	ts.w.Frame()
	if !ts.rp.has || ts.rp.sess.At != at || ts.savedReplay() == nil {
		t.Errorf("another window's layout ended the replay: has %v", ts.rp.has)
	}
}

func TestReopeningTheLayoutResumesPaused(t *testing.T) {
	at := replay.End(openBars[250].Time, "1h")
	js := strings.Replace(replayLayouts, `"active":0},"B"`, `"active":0,"replay":{"at":`+itoa(at)+`,"mode":"one","chart":0,"playing":true}},"B"`, 1)
	ts := replayShell(t, js, nil)
	waitReplay(t, ts)
	if !ts.rp.has || ts.rp.sess.Playing || ts.rp.sess.At != at {
		t.Fatalf("the layout's replay is has %v, playing %v, at %d", ts.rp.has, ts.rp.sess.Playing, ts.rp.sess.At)
	}
	if end, ok := ts.cutOf(0); !ok || end != openBars[250].Time {
		t.Errorf("the chart is cut at %d %v", end, ok)
	}
}

func TestJumpToRealTimeRemovesIt(t *testing.T) {
	ts := replayShell(t, oneHourly, nil)
	ts.startAt(0, 300)
	press(t, ts.w, jumpToRealTime)
	ts.w.Frame()
	if _, ok := ts.cutOf(0); ok || ts.rp.has {
		t.Error("the chart is still cut")
	}
	if !ts.rp.on {
		t.Error("the toolbar went")
	}
	if r := ts.savedReplay(); r != nil {
		t.Errorf("the layout keeps %+v", r)
	}
}

// A replay that was saved playing (the window closed while it played) resumes paused, and Jump to real-time
// still takes it out of the layout.
func TestJumpToRealTimeRemovesAResumedPlayingReplay(t *testing.T) {
	at := replay.End(openBars[300].Time, "1h")
	js := strings.Replace(replayLayouts, `"active":0},"B"`, `"active":0,"replay":{"at":`+itoa(at)+`,"mode":"one","chart":0,"playing":true}},"B"`, 1)
	ts := replayShell(t, js, nil)
	waitReplay(t, ts)
	if !ts.rp.has || ts.rp.sess.Playing {
		t.Fatalf("resumed %v, playing %v", ts.rp.has, ts.rp.sess.Playing)
	}
	ts.jumpToRealTime()
	ts.w.Frame()
	if r := ts.savedReplay(); r != nil {
		t.Errorf("Jump to real-time left the layout's replay: %+v", r)
	}
}

func TestTheModeChoiceIsSaved(t *testing.T) {
	ts := replayShell(t, `{"layout":"2h","panes":[{"symbol":"A","tf":"1h"},{"symbol":"B","tf":"1h"}]}`, nil)
	ts.startAt(0, 300)
	if _, ok := ts.cutOf(1); ok {
		t.Error("in one-chart mode the other chart replays")
	}
	press(t, ts.w, currentChartLabel)
	ts.w.Frame()
	pressText(t, ts, allChartsLabel)
	ts.w.Frame()
	if _, ok := ts.cutOf(1); !ok {
		t.Error("in all-charts mode the other chart doesn't replay")
	}
	if r := ts.savedReplay(); r == nil || *r.Mode != "all" {
		t.Errorf("the mode written is %+v", r)
	}
}

func TestTheUpdateIntervalMenu(t *testing.T) {
	ts := replayShell(t, `{"layout":"2h","panes":[{"symbol":"A","tf":"1h"},{"symbol":"B","tf":"4h"}]}`, nil)
	ts.startAt(0, 300)
	press(t, ts.w, autoStepLabel)
	ts.w.Frame()
	var labels []string
	for _, it := range ts.rp.bar.stepMenu.Items {
		labels = append(labels, it.Label)
	}
	want := []string{autoStepLabel}
	for _, st := range replay.Steps("1h") {
		want = append(want, tfLabel(st))
	}
	if !slices.Equal(labels, want) || !ts.rp.bar.stepMenu.Items[0].Checked {
		t.Errorf("one chart's menu is %v, want %v with Auto ticked", labels, want)
	}
	ts.rp.bar.stepMenu.Close(&ts.host)
	ts.setReplayMode(true)
	ts.replayMenuItems()
	labels = labels[:0]
	for _, it := range ts.rp.bar.stepMenu.Items {
		labels = append(labels, it.Label)
	}
	want = []string{autoStepLabel}
	for _, st := range replay.Steps("1h", "4h") {
		want = append(want, tfLabel(st))
	}
	if !slices.Equal(labels, want) {
		t.Errorf("all charts' menu is %v, want %v", labels, want)
	}
	// A choice is written.
	ts.setReplayStep("15m")
	if r := ts.savedReplay(); r == nil || r.Step == nil || *r.Step != "15m" {
		t.Errorf("the update interval written is %+v", r)
	}
}

func itoa(v int64) string { return strconv.FormatInt(v, 10) }

// Opening a layout of other symbols with its own replay during a replay writes the old layout's replay there
// and resumes the new one's: the new layout's symbols are no symbol change of a chart that replays.
func TestOpeningAnotherLayoutResumesItsOwnReplay(t *testing.T) {
	bAt := openBars[200].Time + 3600
	js := `{"layout":"1","panes":[{"symbol":"BINANCE:BTCUSDT","tf":"1h"}],"active":0,"layoutId":"A","layouts":{` +
		`"A":{"layout":"s","panes":[{"symbol":"BINANCE:BTCUSDT","tf":"1h"}],"active":0},` +
		`"B":{"layout":"s","panes":[{"symbol":"BINANCE:ETHUSDT","tf":"1h"}],"active":0,"replay":{"at":` + itoa(bAt) + `,"mode":"one","chart":0,"playing":false}}}}`
	ts := replayShell(t, js, nil)
	aAt := ts.startAt(0, 300)
	waitReplay(t, ts)
	ts.openLayout("B")
	ts.w.Frame()
	waitForAll(t, ts)
	waitReplay(t, ts)
	var a, b *state.ReplayState
	ts.store.View(func(st *state.State) { a = layouts.OpenOf(st, "A").Replay; b = layouts.OpenOf(st, "B").Replay })
	if a == nil || int64(*a.At) != aAt {
		t.Errorf("A's replay %+v, want at %d", a, aAt)
	}
	if b == nil || int64(*b.At) != bAt {
		got := int64(-1)
		if b != nil {
			got = int64(*b.At)
		}
		t.Errorf("B's own replay was overwritten: at %d, want %d (A's is %d)", got, bAt, aAt)
	}
	if !ts.rp.has || ts.rp.sess.At != bAt {
		t.Errorf("B's replay isn't resumed: has %v at %d", ts.rp.has, ts.rp.sess.At)
	}
}

// In a replay a tab shows the close of the bar the replay is cut at, never the live quote; out of replay it
// has none to give (35.5).
func TestTheTabsPriceInReplayIsTheCuts(t *testing.T) {
	ts := replayShell(t, oneHourly, nil)
	ts.cfg.TabPrice = true
	if _, ok := ts.TabReplayPrice(); ok {
		t.Fatal("a price before replay")
	}
	ts.startAt(0, 100)
	ts.w.Frame()
	d := ts.slots[0].chart.Data()
	end, _ := ts.cutOf(0)
	var want float64
	for _, b := range d.Bars {
		if b.Time <= end {
			want = b.Close
		}
	}
	got, ok := ts.TabReplayPrice()
	if !ok || got != signed(scale.Conv{Fixed: true, Decimals: ts.slots[0].chart.Decimals()}.PriceLabel(want)) {
		t.Errorf("the tab's price in replay is %q (%v), want the cut's close %v", got, ok, want)
	}
	ts.stopReplay()
	ts.w.Frame()
	if _, ok := ts.TabReplayPrice(); ok {
		t.Error("the price stays after replay")
	}
}

// In a chart area too narrow for the whole group, the group scrolls with the wheel and stays clear of the exit:
// Jump to real-time is reachable at the end (35.4).
func TestEveryReplayButtonIsReachableAtAnyWidth(t *testing.T) {
	ts := replayShell(t, oneHourly, nil)
	press(t, ts.w, replayLabel)
	ts.w.Frame()
	ts.w.Resize(image.Pt(420, 800))
	ts.w.Frame()
	r := ts.rp.bar.rect
	exit := button(t, ts.w, exitReplayLabel)
	if exit.Max.X > r.Max.X || exit.Min.X < r.Min.X {
		t.Fatalf("the exit %v is outside the toolbar %v", exit, r)
	}
	room := exit.Min.X
	clear := func(name string) bool {
		b, ok := ts.w.FindButton(name)
		return ok && b.Min.X >= r.Min.X && b.Max.X <= room
	}
	if clear(jumpToRealTime) {
		t.Fatalf("the test's window is wide enough for the group: %v", r)
	}
	if !clear(selectBarLabel) {
		t.Errorf("Select bar isn't in view at the start")
	}
	for range 10 {
		ts.w.Scroll(float32(r.Min.X+r.Dx()/3), float32(r.Min.Y+20), 200, 0)
		ts.w.Frame()
	}
	if !clear(jumpToRealTime) {
		b, _ := ts.w.FindButton(jumpToRealTime)
		t.Errorf("after scrolling to the end Jump to real-time is at %v, the exit at %v", b, exit)
	}
	// Back at the start, with the wheel the other way.
	for range 10 {
		ts.w.Scroll(float32(r.Min.X+r.Dx()/3), float32(r.Min.Y+20), -200, 0)
		ts.w.Frame()
	}
	if !clear(selectBarLabel) {
		t.Error("Select bar didn't come back")
	}
	// Wide again: the group is centred as before and nothing scrolls.
	ts.w.Resize(image.Pt(1280, 800))
	ts.w.Frame()
	if ts.rp.bar.scroll != 0 || ts.rp.bar.most != 0 {
		t.Errorf("the bar still scrolls: %d of %d", ts.rp.bar.scroll, ts.rp.bar.most)
	}
}

// While playing, the window draws one frame at each step and none between (README, Bar replay), the tab's price
// included.
func TestPlayingDrawsOneFramePerStep(t *testing.T) {
	ts := replayShell(t, oneHourly, nil)
	ts.startAt(0, 300)
	ts.setReplaySpeed(10)
	ts.w.Frame()
	press(t, ts.w, "Play")
	ts.w.Frame()
	frames, at := ts.w.Frames(), ts.rp.sess.At
	for range 50 {
		ts.w.Advance(ts.stepEvery())
	}
	if steps := (ts.rp.sess.At - at) / 3600; steps != 50 {
		t.Fatalf("%d steps, want 50", steps)
	}
	if got := ts.w.Frames() - frames; got != 50 {
		t.Errorf("50 steps drew %d frames", got)
	}
}

// With a tab strip to feed, the price is published at each step and, at a pause, a frame shows it; playing adds none.
func TestTheTabPriceAddsNoFrameWhilePlaying(t *testing.T) {
	ts := replayShell(t, oneHourly, nil)
	ts.cfg.TabPrice = true
	ts.startAt(0, 300)
	ts.setReplaySpeed(10)
	ts.w.Frame()
	press(t, ts.w, "Play")
	ts.w.Frame()
	frames := ts.w.Frames()
	for range 20 {
		ts.w.Advance(ts.stepEvery())
	}
	if got := ts.w.Frames() - frames; got != 20 {
		t.Errorf("20 steps drew %d frames", got)
	}
	press(t, ts.w, "Pause")
	ts.w.Frame()
	ts.w.Frame()
	end, _ := ts.cutOf(0)
	var want float64
	for _, b := range ts.slots[0].chart.Data().Bars {
		if b.Time <= end {
			want = b.Close
		}
	}
	got, ok := ts.TabReplayPrice()
	if !ok || got != signed(scale.Conv{Fixed: true, Decimals: ts.slots[0].chart.Decimals()}.PriceLabel(want)) {
		t.Errorf("after the pause the tab has %q (%v), want the cut's close %v", got, ok, want)
	}
}

// Starting the pick disarms a drawing tool, and the click that follows picks the start instead of putting a point.
func TestPickingDisarmsTheDrawingTool(t *testing.T) {
	ts := replayShell(t, oneHourly, nil)
	ts.chart.ArmTool("trend")
	if ts.chart.Tool() != "trend" {
		t.Fatal("the tool isn't armed")
	}
	press(t, ts.w, replayLabel)
	ts.w.Frame()
	if ts.chart.Tool() != "" {
		t.Errorf("the tool %q is still armed while picking", ts.chart.Tool())
	}
	ts.w.Move(ts.inSlot(0, 0.5, 0.5))
	ts.w.Frame()
	ts.w.Click(ts.inSlot(0, 0.5, 0.5))
	ts.w.Frame()
	if ts.rp.picking || !ts.rp.has {
		t.Errorf("the click didn't start the replay: picking %v, has %v", ts.rp.picking, ts.rp.has)
	}
}

// The hidden buttons of a narrow toolbar are reached with the vertical wheel, with the arrows the header has, and
// by Tab, which scrolls the button that has the keyboard into view.
func TestANarrowReplayBarScrollsInEveryWay(t *testing.T) {
	setup := func() (*testShell, image.Rectangle) {
		ts := replayShell(t, oneHourly, nil)
		press(t, ts.w, replayLabel)
		ts.w.Frame()
		ts.w.Resize(image.Pt(700, 800))
		ts.w.Frame()
		return ts, ts.rp.bar.rect
	}
	inView := func(ts *testShell, name string) bool {
		r := ts.rp.bar.rect
		exit := button(t, ts.w, exitReplayLabel)
		b, ok := ts.w.FindButton(name)
		return ok && b.Min.X >= r.Min.X && b.Max.X <= exit.Min.X
	}
	// The vertical wheel.
	ts, r := setup()
	if inView(ts, jumpToRealTime) {
		t.Fatalf("the window is wide enough for the group: %v", r)
	}
	for range 10 {
		ts.w.Scroll(float32(r.Min.X+r.Dx()/3), float32(r.Min.Y+20), 0, 200)
		ts.w.Frame()
	}
	if !inView(ts, jumpToRealTime) {
		t.Errorf("after the vertical wheel the scroll is %d of %d", ts.rp.bar.scroll, ts.rp.bar.most)
	}
	// The arrows, which show while the pointer is over the bar and have more behind them.
	ts, r = setup()
	ts.w.Move(float32(r.Min.X+r.Dx()/3), float32(r.Min.Y+20))
	ts.w.Frame()
	ts.w.Frame()
	right, ok := ts.w.FindButton("Scroll right")
	if !ok {
		t.Fatal("no arrow to scroll right")
	}
	if _, ok := ts.w.FindButton("Scroll left"); ok {
		t.Error("an arrow to scroll left at the start")
	}
	for i := 0; i < 5 && !inView(ts, jumpToRealTime); i++ {
		ts.w.Click(centre(right))
		ts.w.Frame()
		ts.w.Frame()
		right, ok = ts.w.FindButton("Scroll right")
		if !ok {
			break
		}
	}
	if !inView(ts, jumpToRealTime) {
		t.Errorf("the arrow didn't reach Jump to real-time: scroll %d of %d", ts.rp.bar.scroll, ts.rp.bar.most)
	}
	// Tab goes through the buttons and shows each: with a replay started, Jump to real-time is enabled.
	ts, _ = setup()
	ts.startAt(0, 300)
	ts.w.Frame()
	for range 150 {
		ts.w.Press(key.NameTab, 0)
		ts.w.Frame()
		if b, ok := ts.w.FindButton(jumpToRealTime); ok && ts.rp.bar.realtime.Focused() && b.Max.X <= button(t, ts.w, exitReplayLabel).Min.X {
			return
		}
	}
	t.Errorf("Tab never showed Jump to real-time: scroll %d of %d", ts.rp.bar.scroll, ts.rp.bar.most)
}
