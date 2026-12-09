# Stage 3, PR 7: Bar Replay Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** TradingView's bar replay: the header's Replay button, a start picked by bar, by date, at the first available date or at random, the replay toolbar with play and pause, forward, speed, update interval, jump to real time and exit, older bars fetched as the replay needs them, indicators without look-ahead, and every chart of the layout cut at the same moment.

**Architecture:** `internal/desktop/replay` is the model with no Gio: where a replay is, what one step does over the chart's bars and the update interval's bars, how a start is chosen. The shell keeps a `replayState` per slot (its window of bars, its cut, its pages in flight) and one replay for the layout (playing, speed, step), steps it on timed frames (no goroutine of its own), recomputes each chart's studies on its cut bars, and tells each chart `SetReplay`. Older and newer pages come through `olderBars` (PR 1). The toolbar is a kit card laid out under the charts.

**Tech Stack:** Go 1.27.1, `gioui.org v0.10.3`, the kit, `Data.CandlesBefore` and `olderBars` (PR 1), `Chart.SetReplay` and picking (PR 4), slots (PR 5), sync (PR 6).

**Spec:** overview decisions 6 to 10, Review Focus 3, "Where history comes from", "Performance budgets"; measurements [A] (the button, the select-bar line, the toolbar, its menus and keys), [P] (update intervals, multi-chart replay), 2 (the header's Replay at 553.4, 90.2 × 38, icon and label), 9.2 (Go to's calendar, which Select date reuses); `web/js/chart.js` `startReplay`, `replayTo`, `replayStep`, `computeIndicator`'s replay filter; `web/js/app.js` `syncReplayFrom`.

## Global Constraints

The overview's apply. For this PR:

- Branch `app/stage-3-7-replay`, cut from `main` once PR 6 has merged (track A).
- `internal/desktop/replay` imports `internal/series`, the standard library and nothing from `gioui.org`; it joins `build/wasm-imports.sh`'s list and CI's no-Gio check.
- Nothing is written to the state while a replay runs (decision 9); the speed and update interval go to `Prefs.Charts`.
- No value a chart shows during replay depends on a bar after its cut: candles, indicators (also those on another interval), compares, the last price, the legend, the bottom bar's clock (which shows the cut's time (P)).
- Playing asks for a frame at the next step's time and for none between steps.

## Review Focus

- **The edge of the data** (overview, 3). Task L27 `TestReplayWaitsForTheNextPage`, `TestReplayOnASourceWithoutHistory`, `TestLiveBarsDontReachAReplay`, `TestAFailedPageStopsPlayingAndSaysSo`; Task L26 `TestASymbolChangeEndsTheReplay`.
- **Indicators that look ahead.** A study whose value at a bar uses later bars (pivots, a zigzag, an indicator on a higher interval). Expected: computed on the cut bars, so its last value is the one the cut allows. Task L27 `TestStudiesAreComputedOnTheCutBars`, `TestAHigherIntervalIndicatorUsesOnlyFinishedBars`.
- **Playing at 10× with 16 charts and the studies' runs behind.** Expected: a step waits for the studies of the step before it; the step's bars and studies show in the same frame; no step is skipped. Task L28 `TestAStepWaitsForItsStudies`.

---

### Task L25: `internal/desktop/replay`

**Files:**
- Create: `internal/desktop/replay/replay.go`, `replay_test.go`, `forming.go`, `forming_test.go`
- Modify: `build/wasm-imports.sh`, `.github/workflows/desktop.yml`

**Interfaces:**
- Consumes: `series.Candle`, `series.ParseTF` (or the package's interval parser).
- Produces:

```go
// Session is a replay of one layout.
type Session struct {
	At      int64   // the moment the charts are cut at: the end of the last finished bar of the chart that leads
	Step    string  // the update interval, "" for whole bars of each chart's own interval
	Speed   float64 // steps a second
	Playing bool
}
// Speeds is TradingView's list ([A]); DefaultSpeed is 1 (decision 8).
func Speeds() []float64
const DefaultSpeed = 1.0
// Steps is the update intervals offered on a chart of tf: whole minutes up to tf ([P]; decision 7).
func Steps(tf string) []string
// Next is the moment after at by one step: the next bar's end on the leading chart's interval, or at+step.
func Next(at int64, tf, step string) int64
// Cut is the open time of the last bar of bars that has ended by at, and false when none has.
func Cut(bars []series.Candle, tf string, at int64) (open int64, ok bool)
// Forming is the bar of tf that opened at open, built from the lower bars that ended by at; false when none has.
func Forming(lower []series.Candle, lowerTF string, open int64, at int64) (series.Candle, bool)
// StartOfBar, FirstAvailable and Random choose a start: the bar that holds t; the first bar after the
// first hundred; a bar uniformly between the hundredth and the hundredth from the end (P until [A]).
func StartOfBar(bars []series.Candle, t int64) (int64, bool)
func FirstAvailable(bars []series.Candle) (int64, bool)
func Random(bars []series.Candle, r *rand.Rand) (int64, bool)
```

- [ ] **Step 1: Read [A]'s speed list, start menu and keys,** and [P]'s update intervals; set `Speeds`, `Steps` and the start rules to them.
- [ ] **Step 2: Write the failing tests:** `TestNextByBars` (1h: an hour; 1D over a weekend on a stock's bars: the next session's end); `TestNextByStep` (1D with step 1h: an hour); `TestCutIsTheLastFinishedBar`; `TestCutBeforeTheFirstBar`; `TestFormingAggregatesTheLowerBars` (open of the first, high and low of all, close and volume of the last ones that ended by at); `TestFormingWithAGapInTheLowerBars`; `TestStepsAreWholeMinutesUpToTheInterval`; `TestStartOfBar`, `TestFirstAvailable`, `TestRandomIsInItsRange` (a seeded `rand`); `TestSpeedsAreTradingViews`.
- [ ] **Step 3: Run** `go test ./internal/desktop/replay/`. Expected: FAIL.
- [ ] **Step 4: Implement.**
- [ ] **Step 5: Run** `go test ./internal/desktop/replay/` and `build/wasm-imports.sh`. Expected: PASS.
- [ ] **Step 6: Commit** `git commit -m "Replay: stepping, cutting and forming bars, and choosing a start"`

---

### Task L26: The Replay button, the start, and the replay toolbar

**Files:**
- Create: `internal/desktop/shell/replay.go`, `replay_test.go`, `replaybar.go`, `replaybar_test.go`, `internal/desktop/icons/src/replay*.svg` (the header's, play, pause, forward, jump to real time, close, the start menu's)
- Modify: `internal/desktop/shell/replay_state.go` (L17's empty `replayState` gets its fields), `layout.go` (the toolbar's place under the charts), `internal/desktop/icons/icons_gen.go`

**Interfaces:**
- Consumes: `addHeaderItem` (after Indicators, Alert's place left for stage 4), `addBinding`, `Chart.SetReplayPicking`, `ReplayPicked`, `replay.Session`, Go to's calendar (`goto.go`) for Select date, `Prefs.Charts`.
- Produces:

```go
type replayState struct { /* per slot: window bars, cut, forming, pages, waiting */ }
type layoutReplay struct { /* the Session, picking, the toolbar's buttons and menus */ }
func (s *Shell) startReplay()          // the button: picking on every chart, or the start menu
func (s *Shell) replayFrom(at int64)   // a picked bar, a date, the first available, a random bar
func (s *Shell) stopReplay()           // exit: every chart live again, loaded again where its bars are stale
func (s *Shell) jumpToRealTime()       // as [A] has it
func (s *Shell) togglePlay()
func (s *Shell) stepForward()
```

The toolbar, its place, size, buttons, menus, tooltips and keys are [A]'s; nothing about their look is proposed here. Rules: Esc while picking ends the picking and the replay; a symbol change ends the replay (P until [A]); an interval change keeps the moment and cuts the new interval there (P until [A]); switching layout or closing the window ends it.

- [ ] **Step 1: Measure** on tradingview.com, signed in (one agent on the owner's Chrome), what [A] left open about the toolbar, and add it to [A].
- [ ] **Step 2: Write the failing tests:** `TestTheReplayButton` (its place in the header, its label and tooltip, marked while replaying); `TestTheButtonStartsPicking` (every chart picking); `TestAPickStartsTheReplay` (every chart's `Replay()` cut at the picked moment, nothing written to the state); `TestEscWhilePickingEnds`; `TestSelectDateOpensTheCalendar`; `TestFirstAvailableAndRandom`; `TestPlayAsksForTimedFrames` (at speed 2 the next frame is asked for 500 ms on, and none between); `TestForwardSteps`; `TestTheSpeedIsRemembered` (`Prefs.Charts.ReplaySpeed`); `TestExitGoesLive` (the live feeds start again); `TestASymbolChangeEndsTheReplay`; `TestAnIntervalChangeKeepsTheMoment`; `TestTheReplayKeys` ([A]'s keys; none fires in a text field); goldens of the toolbar playing and paused, and of picking, both themes.
- [ ] **Step 3: Run** `go test ./internal/desktop/shell/ -run 'Replay|Picking|APick|SelectDate|FirstAvailable|PlayAsks|Forward|SpeedIs|ExitGoes|SymbolChangeEnds|IntervalChangeKeeps'`. Expected: FAIL.
- [ ] **Step 4: Implement;** `go generate ./internal/desktop/icons`.
- [ ] **Step 5: Run** the package; draw the goldens in CI. Expected: PASS.
- [ ] **Step 6: Commit** `git commit -m "Shell: the Replay button, the start of a replay and TradingView's replay toolbar"`

---

### Task L27: The replay's bars: pages, studies and update intervals

**Files:**
- Create: `internal/desktop/shell/replaypages.go`, `replaypages_test.go`
- Modify: `internal/desktop/shell/replay.go`, `studies.go` (a slot in replay is computed on its cut bars), `live.go` (a slot in replay takes no live bars)

**Interfaces:**
- Consumes: `olderBars`, `joinOlder`, `Data.CandlesBefore`, `shell.ErrNoHistory`, `replay.Cut`, `replay.Forming`, the studies' run.
- Produces: `func joinNewer(have, newer []series.Candle) []series.Candle`; `const replayContext = 500` (bars kept before the start, P); `const replayPage = 1000` (bars a page asks for, P).

Rules: a start before the slot's first loaded bar asks `CandlesBefore(start + replayPage bars, replayContext + replayPage)` and replays in that window; when the cut is within 100 bars of the window's last bar, the next page is asked for with an end `replayPage` bars on, joined with `joinNewer`; while a page is missing the replay waits (play shows as playing, no step is taken); a page with nothing newer means the replay has reached the bars the chart had live, and it stops playing there (P until [A]); `ErrNoHistory` for a start before the loaded bars moves the start to the first loaded bar and says so in a toast in our words. With an update interval, the slot also holds the lower interval's bars for the window, paged the same way, and the forming bar is `replay.Forming`'s. Studies are run on the bars up to the cut (with the forming bar last), and an indicator on another interval gets only that interval's bars that ended by the cut, as the browser's `computeIndicator` does.

- [ ] **Step 1: Write the failing tests:** `TestAStartInsideTheBarsNeedsNoPage`; `TestAStartBeforeTheBarsLoadsAWindow` (the fake data's `CandlesBefore` call and its arguments); `TestReplayWaitsForTheNextPage`; `TestPagesJoinAsTheReplayGoes` (no repeated time, no gap but the source's); `TestReplayOnASourceWithoutHistory`; `TestAFailedPageStopsPlayingAndSaysSo`; `TestReachingTheLiveBarsStopsPlaying`; `TestLiveBarsDontReachAReplay`; `TestStudiesAreComputedOnTheCutBars`; `TestAHigherIntervalIndicatorUsesOnlyFinishedBars`; `TestUpdateIntervalBuildsTheFormingBar` (1D with 1h steps: 24 steps, the chart's last bar grows each time); `TestComparesAreCutToo` (once PR 8 has merged; skipped before with `t.Skip("needs compare")`).
- [ ] **Step 2: Run** `go test ./internal/desktop/shell/ -run 'AStart|ReplayWaits|PagesJoin|ReplayOn|FailedPage|ReachingTheLive|LiveBarsDont|StudiesAreComputed|HigherInterval|UpdateInterval|ComparesAreCut'`. Expected: FAIL.
- [ ] **Step 3: Implement.**
- [ ] **Step 4: Run** `go test ./internal/desktop/shell/...` and `go test -race ./internal/desktop/shell/...`. Expected: PASS.
- [ ] **Step 5: Commit** `git commit -m "Shell: a replay's older and newer pages, its studies without look-ahead, and update intervals"`

---

### Task L28: Replay across the layout

**Files:**
- Modify: `internal/desktop/shell/replay.go`, `replay_test.go`, `sync.go` (time sync and a cut)

**Interfaces:**
- Consumes: `replay.Session.At`, `replay.Cut`, every slot's `replayState`.
- Produces: nothing new to call.

Rules (decision 10, until [P]): with `settings.syncReplay` on or absent, every chart of the layout is cut at the session's moment, each at its own last finished bar, and steps with it; the chart that leads the steps is the one the replay was started on, and a step is the next end of a bar on its interval (or the update interval); a chart whose bars don't reach the moment shows its loading or "no data" message. With `syncReplay` false only the started chart replays, as the browser's unticked "All charts".

- [ ] **Step 1: Read [P]'s multi-chart replay row.**
- [ ] **Step 2: Write the failing tests:** `TestEveryChartIsCutAtTheMoment` (1h, 4h, 1D charts: each's last bar is the last finished by the moment); `TestTheLeaderSetsTheStep`; `TestSyncReplayOffReplaysOneChart`; `TestAStepWaitsForItsStudies` (a fake studies run that is held: no next step until it returns); `TestSyncedReplayStepBuildsEachBodyOnce`; `TestAChartAddedToTheGridDuringReplayIsCut`.
- [ ] **Step 3: Run** `go test ./internal/desktop/shell/ -run 'EveryChartIsCut|LeaderSets|SyncReplayOff|AStepWaits|SyncedReplayStep|AddedToTheGridDuringReplay'`. Expected: FAIL.
- [ ] **Step 4: Implement.**
- [ ] **Step 5: Run** the package. Expected: PASS.
- [ ] **Step 6: Commit** `git commit -m "Shell: replay every chart of the layout at the same moment"`

---

### Task L29: Golden images, exit checks and replay's budget

**Files:**
- Create: `internal/desktop/shell/golden_cases_replay_test.go`, `exit_replay_test.go`
- Modify: `cmd/tradecraft-desktop/perf.sh` (a `replay` section), `docs/desktop-perf.md`

- [ ] **Step 1: Write the failing tests:** `TestExitReplay` (start by a click, by a date ten years back on the fixture symbol, at the first available date and at random; play to the end of a page; forward; change the speed; exit: the chart is live and the state unchanged byte for byte); goldens: a 4-chart grid in replay with the toolbar, a forming bar, both themes.
- [ ] **Step 2: Run** `go test ./internal/desktop/shell/ -run ExitReplay`. Expected: FAIL, then PASS once the gaps it finds are fixed.
- [ ] **Step 3: Measure** `perf.sh replay` on the reference Mac: 16 synced charts at 10×, frame p99 and body builds per step; record in `docs/desktop-perf.md`.
- [ ] **Step 4: Compare** the toolbar, the picking line and a replayed chart with tradingview.com in both themes ([A]); list what differs in the pull request.
- [ ] **Step 5: Commit** `git commit -m "Exit checks, golden images and the budget of bar replay"`

---

### Task L29a: The README

**Files:**
- Modify: `README.md` ("Desktop app (preview)", the page's section, "Limits", the comparison table's replay row)

- [ ] **Step 1: Write** how to start a replay four ways, the toolbar's buttons and keys, the update intervals, that every chart of the layout follows, which sources give older bars and which don't, and that replay trading comes with paper trading.
- [ ] **Step 2: Check** each on a temp `-home` and `-port 0`.
- [ ] **Step 3: Commit** `git commit -m "README: bar replay"`

## Self-review notes

- **Checked in the code:** the browser's replay keeps `index`, `playing`, `speed` and a `follower` flag per pane and cuts higher-interval indicators to finished bars; `replayPaper` is the browser's replay account, untouched here; the shell's studies run on a goroutine through `studies.runs` and the chart asks for timed frames with `InvalidateCmd{At}`.
- **Left open on purpose:** the toolbar's look and keys (L26 Step 1 measures what [A] didn't); what happens at the live end (P until [A]).
