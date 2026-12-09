# Stage 3, PR 6: Sync in a Layout Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** The five switches of "Sync in layout" work as on TradingView: symbol and interval changes reach every chart; the crosshair, the scroll and the date range follow the chart the user is working in.

**Architecture:** Symbol and interval sync are writes: the change the active chart makes is written to every pane of the open layout in the same update. Crosshair and time sync are in memory only: after the charts' `Layout`, the shell reads the pointer's chart's `CrosshairAt` and `ViewMoved`, and tells the others `ShowCrosshairAt` and `ScrollTo` for the next frame. Date range sync applies a range tab, Go to and a custom range to every chart on its own interval.

**Tech Stack:** Go 1.27.1, the shell's slots (PR 5), the chart's sync calls (PR 4).

**Spec:** overview decisions 5, 21 and 22, "Performance budgets"; measurements [L] (the switches' hints), [P] (what each does in a grid), 9.1 (range tabs), 9.2 (Go to); `web/js/app.js` `setSymbol` and `syncCrosshair` (what the browser does with its two switches).

## Global Constraints

The overview's apply. For this PR:

- Branch `app/stage-3-6-sync`, cut from `main` once PR 5 has merged (track A).
- A synced symbol or interval change is one `State.Update` for every pane. A crosshair or scroll moved by sync writes nothing and asks for one frame.
- With crosshair sync on and the pointer moving, no chart's body is rebuilt (`BodyBuilds` unchanged).
- Sync works only within the open layout here; across tabs and windows is PR 11's.

## Review Focus

- **Symbol sync and compare.** The new symbol is a compare symbol of another chart. Expected: as the browser does, it is taken out of that chart's `compare` (and `compareOpts`) in the same update. Task L22 `TestSyncedSymbolLeavesTheCompares`.
- **A synced chart still loading or failed.** Expected: the crosshair and the scroll skip it, and once its bars arrive it takes the scroll of the moment. Task L24 `TestALoadingChartJoinsTheScrollWhenLoaded`.
- **Time sync while one chart is in replay** (PR 7 builds replay; the rule is set here). Expected: a chart in replay doesn't scroll past its cut; the others scroll as usual. Task L24 `TestTimeSyncStopsAtAReplayCut`.

---

### Task L22: Symbol and interval sync

**Files:**
- Create: `internal/desktop/shell/sync.go`, `sync_test.go`
- Modify: `internal/desktop/shell/view.go` (`setSymbol` and `setTf` go through `syncSymbol` and `syncInterval`), `layoutmenu.go` (turning a switch on applies the active chart's value at once)

**Interfaces:**
- Consumes: `layouts.Open.Sync`, `layouts.Edit`, `slot`, `cur`.
- Produces:

```go
// syncSymbol writes sym to the active pane, and to every pane of the open layout when symbol sync is on,
// in one update. A pane whose compare list has sym loses it there.
func (s *Shell) syncSymbol(sym string)
// syncInterval does the same for an interval.
func (s *Shell) syncInterval(tf string)
```

- [ ] **Step 1: Read [P]'s symbol and interval rows** and set what turning a switch on does (P: the others take the active chart's at once).
- [ ] **Step 2: Write the failing tests:** `TestSymbolSyncWritesEveryPane` (one `Update`; four panes with the symbol); `TestSymbolSyncOffWritesOne`; `TestIntervalSync`; `TestTurningSymbolSyncOnAppliesIt`; `TestSyncedSymbolLeavesTheCompares`; `TestTheBrowsersSwitchIsTheLayouts` (a state with only `settings.syncSymbol: true` and no `layouts`: symbol sync is on).
- [ ] **Step 3: Run** `go test ./internal/desktop/shell/ -run 'SymbolSync|IntervalSync|TurningSymbol|SyncedSymbol|BrowsersSwitch'`. Expected: FAIL.
- [ ] **Step 4: Implement.**
- [ ] **Step 5: Run** the package. Expected: PASS.
- [ ] **Step 6: Commit** `git commit -m "Shell: symbol and interval sync across the layout's charts"`

---

### Task L23: Crosshair sync

**Files:**
- Modify: `internal/desktop/shell/sync.go`, `sync_test.go`, `layout.go` (after the charts' `Layout`, `syncCrosshair`)

**Interfaces:**
- Consumes: `Chart.CrosshairAt`, `ShowCrosshairAt`, `HideSyncedCrosshair`.
- Produces: `func (s *Shell) syncCrosshair(gtx layout.Context)`.

The chart under the pointer is the source; every other chart of the layout shows its time, with the price only when it has the same symbol (decision 21, until [P]); when the pointer leaves the charts, every synced crosshair goes. One frame is asked for when what is shown changed.

- [ ] **Step 1: Read [P]'s crosshair row.**
- [ ] **Step 2: Write the failing tests:** `TestCrosshairSyncShowsTheTimeElsewhere`; `TestCrosshairPriceOnlyOnTheSameSymbol`; `TestCrosshairSyncOffShowsNothing`; `TestLeavingTheChartsHidesThem`; `TestASyncedCrosshairRebuildsNoBody` (16 charts, 30 pointer moves: every `BodyBuilds` unchanged); `TestNoFrameWhenNothingMoved`.
- [ ] **Step 3: Run** `go test ./internal/desktop/shell/ -run 'CrosshairSync|CrosshairPrice|LeavingTheCharts|SyncedCrosshair|NoFrameWhen'`. Expected: FAIL.
- [ ] **Step 4: Implement.**
- [ ] **Step 5: Run** the package. Expected: PASS.
- [ ] **Step 6: Commit** `git commit -m "Shell: the crosshair's time on every chart of the layout"`

---

### Task L24: Time and date range sync

**Files:**
- Modify: `internal/desktop/shell/sync.go`, `sync_test.go`, `ranges.go` (a range tab), `goto.go` (Go to and a custom range)

**Interfaces:**
- Consumes: `Chart.ViewMoved`, `RightTime`, `ScrollTo`, `ShowTimeRange`; the range tabs' and Go to's functions on a slot.
- Produces: `func (s *Shell) syncTime(gtx layout.Context)`; `func (s *Shell) eachRangeTarget(fn func(sl *slot))` (the active slot, or every slot with date range sync).

Time sync (decision 22, until [P]): when the active or pointer's chart's view moved, every other chart scrolls so that the same time is at its right edge, keeping its own spacing. Date range sync: a range tab, Go to and a custom range act on every chart, each on the interval the range tab would give it on its own.

- [ ] **Step 1: Read [P]'s time and date range rows.**
- [ ] **Step 2: Write the failing tests:** `TestTimeSyncScrollsTheOthers` (their `RightTime` is the source's within a bar); `TestTimeSyncKeepsEachSpacing`; `TestTimeSyncBuildsEachBodyOncePerFrame`; `TestALoadingChartJoinsTheScrollWhenLoaded`; `TestTimeSyncStopsAtAReplayCut` (a slot with `SetReplay`: its right edge stays at the cut); `TestARangeTabWithDateRangeSync` (four charts on 1D, 1h, 4h, 1W: each shows 1M on its own interval); `TestGoToWithDateRangeSync`; `TestRangeOffActsOnTheActiveChart`.
- [ ] **Step 3: Run** `go test ./internal/desktop/shell/ -run 'TimeSync|LoadingChartJoins|ARangeTab|GoToWith|RangeOff'`. Expected: FAIL.
- [ ] **Step 4: Implement.**
- [ ] **Step 5: Run** the package, and `perf.sh grid` with crosshair and time sync on; add the rows to `docs/desktop-perf.md`. Expected: PASS and the overview's bounds.
- [ ] **Step 6: Compare** the five switches' behaviour with [P]'s rows and list what differs in the pull request.
- [ ] **Step 7: Commit** `git commit -m "Shell: time and date range sync across the layout's charts"`

---

### Task L24a: The README

**Files:**
- Modify: `README.md` ("Desktop app (preview)")

- [ ] **Step 1: Write** the five switches of Layout setup and what each does, and that the browser version reads the symbol and crosshair switches.
- [ ] **Step 2: Check** each on a temp `-home` and `-port 0` with a 4-chart grid.
- [ ] **Step 3: Commit** `git commit -m "README: sync in a layout"`

## Self-review notes

- **Checked in the code:** `setSymbol` takes a symbol out of the pane's `compare` as the browser does; the range tabs live in `ranges.go` and Go to in `goto.go`, both on the one chart today, both moved onto a slot by L17.
- `syncCrosshair` and `syncTime` are the in-layout halves; PR 11's `link` carries the same events between tabs and windows.
