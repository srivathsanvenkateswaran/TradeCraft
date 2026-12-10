# Stage 3, PR 6: Sync in a Layout Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** The five switches of "Sync in layout" work as on TradingView: symbol and interval changes reach every chart, or every chart of the same sync tag (H5); the crosshair and a click's moment follow the chart the user is working in, and the date range follows it too.

**Architecture:** Symbol and interval sync are writes: the change the active chart makes is written to every pane of the open layout in the same update. Crosshair sync is in memory only: after the charts' `Layout`, the shell reads the pointer's chart's `CrosshairAt` and tells the others `ShowCrosshairAt` for the next frame. Time sync is in memory only too: on a click in a chart, the shell takes that moment from the clicked chart's `CrosshairAt` and tells the others `ScrollTo` it for the next frame (P: no help page describes it; the Time switch's tooltip (31.3) and a user's guide, section 33.6). Date range sync applies a range tab, Go to and a custom range to every chart on its own interval.

**Tech Stack:** Go 1.27.1, the shell's slots (PR 5), the chart's sync calls (PR 4).

**Spec:** overview decisions 5, 21 and 22, H5 ("How to sync the charts of my layout?": groups of charts by an emoji tag), "Performance budgets"; measurements 31.3 (the switches, their hints and defaults), [P] (what each does in a grid), 9.1 (range tabs), 9.2 (Go to); `web/js/app.js` `setSymbol` and `syncCrosshair` (what the browser does with its two switches).

## Global Constraints

The overview's apply. For this PR:

- Branch `app/stage-3-6-sync`, cut from `main` once PR 5 has merged (track A).
- A synced symbol or interval change is one `State.Update` for every pane. A crosshair or scroll moved by sync writes nothing and asks for one frame.
- With crosshair sync on and the pointer moving, no chart's body is rebuilt (`BodyBuilds` unchanged).
- Sync works only within the open layout here; across tabs and windows is PR 11's.

## Review Focus

- **Symbol sync and compare.** The new symbol is a compare symbol of another chart. Expected: as the browser does, it is taken out of that chart's `compare` (and `compareOpts`) in the same update. Task L22 `TestSyncedSymbolLeavesTheCompares`.
- **A synced chart still loading or failed.** Expected: the crosshair and a time-sync click skip it, and once its bars arrive it takes the clicked moment. Task L24 `TestALoadingChartTakesTheClickedMomentWhenLoaded`.
- **Time sync while one chart is in replay** (PR 7 builds replay; the rule is set here). Expected: a chart in replay is not moved past its cut by a time-sync click; the others move to the clicked moment as usual. Task L24 `TestTimeSyncStopsAtAReplayCut`.

---

### Task L22: Symbol and interval sync, in the layout and in groups

**Files:**
- Create: `internal/desktop/shell/sync.go`, `sync_test.go`
- Create: `internal/desktop/shell/syncgroup.go`, `syncgroup_test.go`, `internal/desktop/icons/src/sync-group.svg`
- Modify: `internal/desktop/shell/view.go` (`setSymbol` and `setTf` go through `syncSymbol` and `syncInterval`), `layoutmenu.go` (turning a switch on applies the active chart's value at once), `internal/desktop/chart/legend.go` (the status line's sync icon and the chart's tag, reported as a `LegendEvent`), `internal/desktop/icons/icons_gen.go`

**Interfaces:**
- Consumes: `layouts.Open.Sync`, `layouts.Edit`, `slot`, `cur`.
- Produces:

```go
// syncSymbol writes sym to the active pane; to every pane of the layout when symbol sync is on; and else
// to every pane with the active pane's sync tag, if it has one. One update. A pane whose compare list has
// sym loses it there.
func (s *Shell) syncSymbol(sym string)
// syncInterval does the same for an interval.
func (s *Shell) syncInterval(tf string)
// setSyncGroup sets or clears a pane's tag (H5): the status line's icon opens TradingView's list of tags.
func (s *Shell) setSyncGroup(sl *slot, tag string)
```

- [ ] **Step 1: Read [P]'s symbol and interval rows** and set what turning a switch on does (P: the others take the active chart's at once), and [A]'s sync tag row (the icon, the list of tags, how a tag shows).
- [ ] **Step 2: Write the failing tests:** `TestSymbolSyncWritesEveryPane` (one `Update`; four panes with the symbol); `TestSymbolSyncOffWritesOne`; `TestIntervalSync`; `TestTurningSymbolSyncOnAppliesIt`; `TestSyncedSymbolLeavesTheCompares`; `TestTheBrowsersSwitchIsTheLayouts` (a state with only `settings.syncSymbol: true` and no `layouts`: symbol sync is on); `TestAGroupFollowsItsSymbol` (four charts, two tagged alike, layout sync off: a symbol on one reaches the other tagged one only); `TestAGroupFollowsItsInterval`; `TestTheLayoutsSwitchWinsOverGroups`; `TestATagIsSetFromTheStatusLine` (one `Update` of `syncGroup`); `TestClearingATag`; goldens of a tagged chart's status line and the tag list, both themes.
- [ ] **Step 3: Run** `go test ./internal/desktop/shell/ ./internal/desktop/chart/ -run 'SymbolSync|IntervalSync|TurningSymbol|SyncedSymbol|BrowsersSwitch|AGroup|LayoutsSwitchWins|TagIs|ClearingATag'`. Expected: FAIL.
- [ ] **Step 4: Implement.**
- [ ] **Step 5: Run** the package. Expected: PASS.
- [ ] **Step 6: Commit** `git commit -m "Shell: symbol and interval sync across the layout's charts and in tagged groups"`

---

### Task L23: Crosshair sync

**Files:**
- Modify: `internal/desktop/shell/sync.go`, `sync_test.go`, `layout.go` (after the charts' `Layout`, `syncCrosshair`)

**Interfaces:**
- Consumes: `Chart.CrosshairAt`, `ShowCrosshairAt`, `HideSyncedCrosshair`.
- Produces: `func (s *Shell) syncCrosshair(gtx layout.Context)`.

Crosshair sync is on in a layout whose `sync` doesn't say (measured, section 31.3; `layouts.SyncFlags`). The chart under the pointer is the source; every other chart of the layout shows its time, with the price only when it has the same symbol (decision 21, until [P]); when the pointer leaves the charts, every synced crosshair goes. One frame is asked for when what is shown changed.

- [ ] **Step 1: Read [P]'s crosshair row.**
- [ ] **Step 2: Write the failing tests:** `TestCrosshairSyncShowsTheTimeElsewhere`; `TestCrosshairSyncIsOnByDefault` (a four-chart layout without `sync`: the pointer over one shows the others' crosshairs); `TestCrosshairPriceOnlyOnTheSameSymbol`; `TestCrosshairSyncOffShowsNothing`; `TestLeavingTheChartsHidesThem`; `TestASyncedCrosshairRebuildsNoBody` (16 charts, 30 pointer moves: every `BodyBuilds` unchanged); `TestNoFrameWhenNothingMoved`.
- [ ] **Step 3: Run** `go test ./internal/desktop/shell/ -run 'CrosshairSync|CrosshairPrice|LeavingTheCharts|SyncedCrosshair|NoFrameWhen'`. Expected: FAIL.
- [ ] **Step 4: Implement.**
- [ ] **Step 5: Run** the package. Expected: PASS.
- [ ] **Step 6: Commit** `git commit -m "Shell: the crosshair's time on every chart of the layout"`

---

### Task L24: Time and date range sync

**Files:**
- Modify: `internal/desktop/shell/sync.go`, `sync_test.go`, `ranges.go` (a range tab), `goto.go` (Go to and a custom range)

**Interfaces:**
- Consumes: `Chart.CrosshairAt`, `ScrollTo`, `ShowTimeRange`; the range tabs' and Go to's functions on a slot.
- Produces: `func (s *Shell) syncTime(gtx layout.Context)`; `func (s *Shell) eachRangeTarget(fn func(sl *slot))` (the active slot, or every slot with date range sync).

Time sync (decision 22): a click on a chart (a press and release that is not a pan) moves every other chart to the clicked moment, through `ScrollTo` with that moment, keeping its own spacing (P: no help page describes it; the Time switch's tooltip (31.3) and a user's guide, section 33.6). Panning or zooming a chart moves nothing under Time sync; that is Date range sync's. Date range sync: a range tab, Go to and a custom range act on every chart, each on the interval the range tab would give it on its own.

- [ ] **Step 1: Read [P]'s time and date range rows.**
- [ ] **Step 2: Write the failing tests:** `TestTimeSyncShowsTheClickedMomentOnTheOthers` (a click at t on one chart: every other chart's view shows t within a bar, the clicked chart's view unchanged); `TestTimeSyncKeepsEachSpacing`; `TestTimeSyncBuildsEachBodyOncePerFrame`; `TestALoadingChartTakesTheClickedMomentWhenLoaded`; `TestTimeSyncStopsAtAReplayCut` (a slot with `SetReplay`: a time-sync click does not move it past the cut); `TestARangeTabWithDateRangeSync` (four charts on 1D, 1h, 4h, 1W: each shows 1M on its own interval); `TestGoToWithDateRangeSync`; `TestRangeOffActsOnTheActiveChart`.
- [ ] **Step 3: Run** `go test ./internal/desktop/shell/ -run 'TimeSync|LoadingChartTakes|ARangeTab|GoToWith|RangeOff'`. Expected: FAIL.
- [ ] **Step 4: Implement.**
- [ ] **Step 5: Run** the package, and `perf.sh grid` with crosshair and time sync on; add the rows to `docs/desktop-perf.md`. Expected: PASS and the overview's bounds.
- [ ] **Step 6: Write** `exit_sync_test.go`'s `TestExitSync` (a 4-chart grid: each of the five switches on and off, a tagged group, a reload of the shell on the same store: the switches and tags are as left) and `golden_cases_sync_test.go` (a 4-chart grid with the crosshair synced from the second chart, both themes, 1× and 2×); draw the goldens in CI and look at each.
- [ ] **Step 7: Compare** the five switches' behaviour with [P]'s rows and list what differs in the pull request.
- [ ] **Step 8: Commit** `git commit -m "Shell: time and date range sync across the layout's charts, with exit checks and golden images"`

---

### Task L24a: The README

**Files:**
- Modify: `README.md` ("Desktop app (preview)")

- [ ] **Step 1: Write** the five switches of Layout setup and what each does, the sync tags of the status line, and that the browser version reads the symbol and crosshair switches.
- [ ] **Step 2: Check** each on a temp `-home` and `-port 0` with a 4-chart grid.
- [ ] **Step 3: Commit** `git commit -m "README: sync in a layout"`

## Self-review notes

- **Checked in the code:** `setSymbol` takes a symbol out of the pane's `compare` as the browser does; the range tabs live in `ranges.go` and Go to in `goto.go`, both on the one chart today, both moved onto a slot by L17.
- `syncCrosshair` and `syncTime` are the in-layout halves; PR 11's `link` carries the same events between tabs and windows.
