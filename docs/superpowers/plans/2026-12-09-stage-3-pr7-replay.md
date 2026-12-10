# Stage 3, PR 7: Bar Replay Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** TradingView's bar replay: the header's Replay button, a start picked by bar, by date, at the first available date or at random, the replay toolbar with play and pause, forward, speed, update interval, the choice of one chart or all charts, jump to real time and exit, older bars fetched as the replay needs them, indicators without look-ahead, and the replay saved with its layout and resumed when the layout is opened again.

**Architecture:** `internal/desktop/replay` is the model with no Gio: where a replay is, what one step does over the chart's bars and the update interval's bars, how a start is chosen. The shell keeps a `replayState` per slot (its window of bars, its cut, its pages in flight) and one replay for the layout (playing, speed, step), steps it on timed frames (no goroutine of its own), recomputes each chart's studies on its cut bars, and tells each chart `SetReplay`. Older and newer pages come through `olderBars` (PR 1). The toolbar is a kit card laid out under the charts.

**Tech Stack:** Go 1.27.1, `gioui.org v0.10.3`, the kit, `Data.CandlesBefore` and `olderBars` (PR 1), `Chart.SetReplay` and picking (PR 4), slots (PR 5), sync (PR 6).

**Spec:** overview decisions 6 to 8, H2 and H3 (the Bar Replay help page: saved sessions, one chart or all charts, larger intervals waiting, the keys, the starts), Review Focus 3, "Where history comes from", "Performance budgets"; measurements [A] (the button, the select-bar line, the toolbar, its menus and keys), [P] (update intervals, multi-chart replay), 2 (the header's Replay at 553.4, 90.2 × 38, icon and label), 9.2 (Go to's calendar, which Select date reuses); `web/js/chart.js` `startReplay`, `replayTo`, `replayStep`, `computeIndicator`'s replay filter; `web/js/app.js` `syncReplayFrom`.

## Global Constraints

The overview's apply. For this PR:

- Branch `app/stage-3-7-replay`, cut from `main` once PR 6 has merged (track A).
- `internal/desktop/replay` imports `internal/series`, the standard library and nothing from `gioui.org`; it joins `build/wasm-imports.sh`'s list and CI's no-Gio check.
- The replay is written to `layouts[id].replay` when it starts, pauses, changes its mode or update interval, and when its layout is left or its window closed (H2); nothing is written while it plays. The speed goes to `Prefs.Charts`.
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
- Consumes: `series.Candle`, `series.ParseTf`.
- Produces:

```go
// Session is a replay of one layout.
type Session struct {
	At      int64   // the moment the charts are cut at: the end of the last finished bar on the stepping interval (Task L28)
	Step    string  // the chosen update interval, "" for Auto (Task L28 computes Auto from every chart's interval)
	Speed   float64 // steps a second
	Playing bool
	All     bool    // "all charts" mode; else only Chart replays (H3)
	Chart   int     // the pane that replays alone in one-chart mode; in all-charts mode, the pane the replay was started on (it does not lead the steps, from TradingView's help pages, section 33.8)
}
// Speeds is TradingView's list ([A]); DefaultSpeed is 1 (decision 8).
func Speeds() []float64
const DefaultSpeed = 1.0
// Steps is the update intervals offered for the chart intervals in tfs. An interval is offered only
// when it divides every tf evenly. Intraday and daily charts go down to 1 minute. A weekly or monthly
// chart offers only 1D. In a list for several charts, 1D is offered when every tf is daily, weekly or
// monthly (from TradingView's help pages, section 33.8; decision 7).
func Steps(tfs ...string) []string
// AutoStep is Auto: with one chart, its own interval; with several, the largest interval common to
// all of them, 1D counted common to a daily, weekly or monthly chart (from TradingView's help pages,
// section 33.8).
func AutoStep(tfs ...string) string
// Next is the moment after at by one step: the next bar's end on tf, or at+step.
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

- [ ] **Step 1: Read [A]'s speed list, start menu and keys** and set `Speeds` and the start rules to them. Set `Steps` and `AutoStep` by the rules in the interface, from TradingView's help pages, section 33.8, not [P].
- [ ] **Step 2: Write the failing tests:** `TestNextByBars` (1h: an hour; 1D over a weekend on a stock's bars: the next session's end); `TestNextByStep` (1D with step 1h: an hour); `TestCutIsTheLastFinishedBar`; `TestCutBeforeTheFirstBar`; `TestFormingAggregatesTheLowerBars` (open of the first, high and low of all, close and volume of the last ones that ended by at); `TestFormingWithAGapInTheLowerBars`; `TestStepsDivideTheChartInterval` (5m: 1m and 5m; 17m: 1m only; 1h: only offered intervals that divide an hour evenly, none under 1m); `TestStepsOnAWeeklyOrMonthlyChartAreOnly1D`; `TestStepsWithSeveralChartsDivideEveryInterval` (5m with 1D: 1m and 5m; 2m with 17m: 1m only); `TestAutoStepIsTheLargestCommonInterval` (one chart: its own; 1h, 4h and 1D: 1h; 5m and 1D: 5m); `TestStartOfBar`, `TestFirstAvailable`, `TestRandomIsInItsRange` (a seeded `rand`); `TestSpeedsAreTradingViews`.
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
- Consumes: `addHeaderItem` (after Indicators, Alert's place left for stage 4), `addBinding`, `Chart.PickBarWith`, `PickedBar`, `replay.Session`, `layouts.Edit` (the saved replay), Go to's calendar (`goto.go`) for Select date, `Prefs.Charts`.
- Produces:

```go
type replayState struct { /* per slot: window bars, cut, forming, pages, waiting */ }
type layoutReplay struct { /* the Session, picking, the toolbar's buttons and menus */ }
func (s *Shell) startReplay()          // the button: picking on every chart, or the start menu
func (s *Shell) replayFrom(at int64)   // a picked bar, a date, the first available, a random bar
func (s *Shell) setReplayMode(all bool) // the toolbar's one chart or all charts (H3)
func (s *Shell) saveReplay()           // layouts[id].replay, as H2 says when
func (s *Shell) resumeReplay()         // on opening a layout that has one: cut there, paused
func (s *Shell) stopReplay()           // exit: every chart live again, loaded again where its bars are stale
func (s *Shell) jumpToRealTime()       // as [A] has it
func (s *Shell) togglePlay()
func (s *Shell) stepForward()
```

The toolbar, its place, size, buttons, menus, tooltips and keys are [A]'s; nothing about their look is proposed here. Rules: the keys are `⇧↓` to play and pause and `⇧→` to step forward (H3); there is no step back unless [A] finds one; Esc while picking ends the picking and the replay; a symbol change ends the replay (P until [A]: the help page saves "the symbols and intervals on your charts" with a session, which says nothing of a change during one); an interval change keeps the moment and cuts the new interval there (P until [A]); leaving the layout or closing the window saves the replay, and opening the layout again resumes it, paused (H2); Jump to real-time ends it and removes it from the layout.

- [ ] **Step 1: Measure** on tradingview.com, signed in (one agent on the owner's Chrome), what [A] left open about the toolbar, and add it to [A].
- [ ] **Step 2: Write the failing tests:** `TestTheReplayButton` (its place in the header, its label and tooltip, marked while replaying); `TestTheButtonStartsPicking` (every chart picking); `TestAPickStartsTheReplay` (every chart's `Replay()` cut at the picked moment, nothing written to the state); `TestEscWhilePickingEnds`; `TestSelectDateOpensTheCalendar`; `TestFirstAvailableAndRandom`; `TestPlayAsksForTimedFrames` (at speed 2 the next frame is asked for 500 ms on, and none between); `TestForwardSteps`; `TestTheSpeedIsRemembered` (`Prefs.Charts.ReplaySpeed`); `TestExitGoesLive` (the live feeds start again); `TestASymbolChangeEndsTheReplay`; `TestAnIntervalChangeKeepsTheMoment`; `TestTheReplayKeys` (`⇧↓` and `⇧→`; none fires in a text field); `TestAReplayIsSavedWhenPaused` (one `Update` of `layouts[id].replay`, and none during 20 steps of play); `TestLeavingTheLayoutSavesIt`; `TestReopeningTheLayoutResumesPaused`; `TestJumpToRealTimeRemovesIt`; `TestTheModeChoiceIsSaved`; `TestTheUpdateIntervalMenu` (Auto first (P: section 33.8 leaves the menu's label and order to L26); one chart: that chart's `Steps`; all charts: only intervals dividing every chart's interval, Auto marked, from TradingView's help pages, section 33.8); goldens of the toolbar playing and paused, and of picking, both themes.
- [ ] **Step 3: Run** `go test ./internal/desktop/shell/ -run 'Replay|Picking|APick|SelectDate|FirstAvailable|PlayAsks|Forward|SpeedIs|ExitGoes|SymbolChangeEnds|IntervalChangeKeeps|Leaving|Reopening|JumpToRealTime|ModeChoice|UpdateIntervalMenu'`. Expected: FAIL.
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
- Consumes: `replay.Session.At`, `replay.Cut`, `replay.AutoStep`, every slot's `replayState`.
- Produces: nothing new to call.

Rules (H3): in all-charts mode every chart of the layout shows the start line while picking, is cut at the session's moment, each at its own last finished bar, and steps with it, so that charts on larger intervals wait for the smaller ones' bars (a 1W chart shows a new bar after seven daily steps); stepping uses the largest interval common to all the charts, `replay.AutoStep` of every chart's interval, not the chart the replay was started on (from TradingView's help pages, section 33.8), or the chosen update interval when `Step` is set; a step is the next end of a bar on that interval; a chart whose bars don't reach the moment shows its loading or "no data" message. In one-chart mode only that chart replays and the others stay live. The mode is the toolbar's choice, saved in the layout's replay; a layout without one starts in the mode `settings.syncReplay` names, one chart when it is absent, as today's browser does.

- [ ] **Step 1: Read section 33.7's multi-chart replay rows and section 33.8's Automatic row** (from TradingView's help pages, section 33.8).
- [ ] **Step 2: Write the failing tests:** `TestEveryChartIsCutAtTheMoment` (1h, 4h, 1D charts: each's last bar is the last finished by the moment); `TestAllChartsStepByTheLargestCommonInterval` (1h, 4h and 1D charts, the replay started on the 1D chart: steps of 1h, not 1D, from TradingView's help pages, section 33.8); `TestAWeeklyChartWaitsForSevenDays`; `TestOneChartModeLeavesTheOthersLive`; `TestAMissingSyncReplayIsOneChart`; `TestAllChartsShowTheStartLine`; `TestAStepWaitsForItsStudies` (a fake studies run that is held: no next step until it returns); `TestSyncedReplayStepBuildsEachBodyOnce`; `TestAChartAddedToTheGridDuringReplayIsCut`.
- [ ] **Step 3: Run** `go test ./internal/desktop/shell/ -run 'EveryChartIsCut|LargestCommonInterval|WeeklyChartWaits|OneChartMode|MissingSyncReplay|StartLine|AStepWaits|SyncedReplayStep|AddedToTheGridDuringReplay'`. Expected: FAIL.
- [ ] **Step 4: Implement.**
- [ ] **Step 5: Run** the package. Expected: PASS.
- [ ] **Step 6: Commit** `git commit -m "Shell: replay every chart of the layout at the same moment"`

---

### Task L29: Golden images, exit checks and replay's budget

**Files:**
- Create: `internal/desktop/shell/golden_cases_replay_test.go`, `exit_replay_test.go`
- Modify: `cmd/tradecraft-desktop/perf.sh` (a `replay` section), `docs/desktop-perf.md`

- [ ] **Step 1: Write the failing tests:** `TestExitReplay` (start by a click, by a date ten years back on the fixture symbol, at the first available date and at random; play to the end of a page; forward; change the speed; switch to one-chart mode; pause, reopen the shell on the same store: the replay is where it was, paused; Jump to real-time: the chart is live and the layout has no `replay`); goldens: a 4-chart grid in replay with the toolbar, a forming bar, both themes.
- [ ] **Step 2: Run** `go test ./internal/desktop/shell/ -run ExitReplay`. Expected: FAIL, then PASS once the gaps it finds are fixed.
- [ ] **Step 3: Measure** `perf.sh replay` on the reference Mac: 16 synced charts at 10×, frame p99 and body builds per step; record in `docs/desktop-perf.md`.
- [ ] **Step 4: Compare** the toolbar, the picking line and a replayed chart with tradingview.com in both themes ([A]); list what differs in the pull request.
- [ ] **Step 5: Commit** `git commit -m "Exit checks, golden images and the budget of bar replay"`

---

### Task L29a: The README

**Files:**
- Modify: `README.md` ("Desktop app (preview)", the page's section, "Limits", the comparison table's replay row)

- [ ] **Step 1: Write** how to start a replay four ways, the toolbar's buttons and keys, the update intervals, one chart or all charts, that a replay is saved with its layout, which sources give older bars and which don't, and that replay trading comes with paper trading.
- [ ] **Step 2: Check** each on a temp `-home` and `-port 0`.
- [ ] **Step 3: Commit** `git commit -m "README: bar replay"`

## Self-review notes

- **Checked in the code:** the browser's replay keeps `index`, `playing`, `speed` and a `follower` flag per pane and cuts higher-interval indicators to finished bars; `replayPaper` is the browser's replay account, untouched here; the shell's studies run on a goroutine through `studies.runs` and the chart asks for timed frames with `InvalidateCmd{At}`.
- **Left open on purpose:** the toolbar's look and keys (L26 Step 1 measures what [A] didn't); what happens at the live end (P until [A]).
