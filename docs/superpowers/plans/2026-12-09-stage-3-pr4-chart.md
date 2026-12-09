# Stage 3, PR 4: What One Chart Needs for a Grid, Replay and Compare Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Teach the chart package what a chart in a grid is told from outside (a crosshair at a time, a time to scroll to), how it shows a replay (bars cut at a moment, a forming bar, the start line on the existing bar picking), how it draws compare series on its three scales, and how it lays out in a sixteenth of the window.

**Architecture:** Each addition is a file of its own in `internal/desktop/chart`. The synced crosshair and the replay's picking line are drawn in the overlay layer, so they never rebuild the recorded body. A replay cut and compare series are part of the body's key. Compare series reuse the studies' panes and line renderer, with their values turned into percent of their own base when the scale is Same %. The chart reports what the user did (a pan or zoom, a picked replay bar, a click on a compare's legend button) as it reports `LegendEvents` and `ScaleEvents`.

**Tech Stack:** Go 1.27.1, `gioui.org v0.10.3`, the chart package's `frame`, `scale`, `display`, studies and legend.

**Spec:** overview decisions 10, 11, 21 and 22, Review Focus 5; measurements 31 (Compare, Same % scale), [A] (the replay's line and what is dimmed), [P] (the synced crosshair), sections 7 (legend) and 17 (indicator panes); desktop design "Rendering and text" (a cached body per chart, the crosshair a separate layer).

## Global Constraints

The overview's apply. For this PR:

- Branch `app/stage-3-4-chart`, cut from `main` once stage 2's PR 10 has merged.
- Without a synced crosshair, a replay or compares, a chart builds the same ops as before: stage 1a's, 1b's and 2's golden images don't change.
- The synced crosshair and the replay's picking line are overlay only: `BodyBuilds` doesn't rise while they move.
- The chart knows nothing of other charts: it is told times and prices and reports its own.
- Times are UTC seconds without `Data.Shift`, as in `drawings.Space`.

## Review Focus

- **A synced time the chart has no bar for:** before its first bar, after its last, inside a weekend of a stock. Expected: the vertical line at the bar that holds the time (the last bar that opened at or before it), none before the first bar, and past the last bar at the time's place in the future area. Task L13 `TestASyncedTimeInAGapIsTheBarBefore`, `TestASyncedTimeBeforeTheFirstBarDrawsNothing`.
- **A compare series with other sessions** (overview, 5). Task L15 `TestCompareAlignsByTime`.
- **A replay cut and a chart type built from all bars** (Renko, Kagi, point & figure, line break, range bars, Heikin Ashi). Expected: the display is built from the bars up to the cut only, so no brick shows a later price. Task L14 `TestRenkoInReplayUsesOnlyTheCutBars`.

---

### Task L13: A crosshair and a scroll from outside

**Files:**
- Create: `internal/desktop/chart/sync.go`, `sync_test.go`
- Modify: `internal/desktop/chart/overlay.go` (draws the synced crosshair when the chart's own isn't shown), `legend.go` (the legend's bar is the synced one's then), `input.go` (a pan, a zoom, a wheel or an axis drag sets the moved flag)

**Interfaces:**
- Consumes: `frame.view` (`scale.View.X`, `FloatIndex`), `disp.bars`, `Chart.hover`, the crosshair's drawing in `drawOverlay`.
- Produces:

```go
// ShowCrosshairAt draws a crosshair that another chart's pointer stands for: its vertical line at the bar
// that holds t, and its horizontal line at price when withPrice. The legend shows that bar. It stays until
// HideSyncedCrosshair or until this chart's own pointer is over it.
func (c *Chart) ShowCrosshairAt(t int64, price float64, withPrice bool)
func (c *Chart) HideSyncedCrosshair()
// CrosshairAt is where this chart's own crosshair was in the last frame: the bar's time and the price
// under the pointer. ok is false when the pointer isn't over the price pane.
func (c *Chart) CrosshairAt() (t int64, price float64, ok bool)

// RightTime is the time at the right edge of the plot, in the future area too.
func (c *Chart) RightTime() int64
// ScrollTo moves the view so that t is at the right edge, keeping the bar spacing. It doesn't count as moved.
func (c *Chart) ScrollTo(t int64)
// ViewMoved is whether the user panned, zoomed or dragged an axis since the last call.
func (c *Chart) ViewMoved() bool
```

Look (P until [P]): the synced crosshair is the chart's own crosshair lines (colour and dash of section 1's crosshair), without the axis tags of the pointer's price; the time axis shows its tag. Decision 21 for the horizontal line.

- [ ] **Step 1: Write the failing tests:** `TestShowCrosshairAtDrawsTheVerticalLine` (at the bar's middle, through every pane); `TestTheHorizontalLineOnlyWithPrice`; `TestTheLegendShowsTheSyncedBar`; `TestASyncedTimeInAGapIsTheBarBefore`; `TestASyncedTimeBeforeTheFirstBarDrawsNothing`; `TestASyncedTimePastTheLastBar`; `TestTheOwnPointerWins`; `TestASyncedCrosshairBuildsNoBody` (`BodyBuilds` unchanged over 20 frames of moving it); `TestCrosshairAtReportsBarAndPrice`; `TestCrosshairAtOutsideThePriceIsNotOK`; `TestScrollToKeepsSpacing` (`Spacing()` unchanged, `RightTime()` is t within half a bar); `TestViewMovedAfterAPanNotAfterScrollTo`.
- [ ] **Step 2: Run** `go test ./internal/desktop/chart/ -run 'ShowCrosshair|HorizontalLine|SyncedBar|SyncedTime|OwnPointer|SyncedCrosshair|CrosshairAt|ScrollTo|ViewMoved'`. Expected: FAIL.
- [ ] **Step 3: Implement.**
- [ ] **Step 4: Run** `go test ./internal/desktop/chart/...`. Expected: PASS, goldens unchanged.
- [ ] **Step 5: Commit** `git commit -m "Chart: a crosshair and a scroll told from another chart"`

---

### Task L14: The replay's cut and its picking line

**Files:**
- Create: `internal/desktop/chart/replaycut.go`, `replaycut_test.go`
- Modify: `internal/desktop/chart/display.go` (built from the bars up to the cut), `lastprice.go` (the cut bar's close; no countdown), `overlay.go` (the picking line), `input.go` (`PickBar` gains its options; no second picking mode), `chart.go` (the body's key has the cut)

**Interfaces:**
- Consumes: `disp`, `rebuild`, `frame`, the body key.
- Produces:

```go
// Replay is what a chart in replay shows: the bars that opened up to End, and Forming in place of the bar
// at End when an update interval builds it.
type Replay struct {
	End     int64          // open time of the last bar shown
	Forming *series.Candle // nil for whole bars
}
// SetReplay cuts the chart at r; nil shows every bar again. The view keeps its spacing and puts the cut's
// bar where the last bar was against the right edge.
func (c *Chart) SetReplay(r *Replay)
func (c *Chart) Replay() (Replay, bool)
// BarPick is how the existing bar picking (PickBar, PickedBar in input.go, which Go to and the range tabs
// use, with its press-then-drag and Esc) shows itself. Replay picks its start through it.
type BarPick struct {
	On       bool
	Line     bool // the start line that follows the pointer from bar to bar
	DimRight bool // the bars right of it drawn as [A] has it
}
// PickBarWith is PickBar with those options; PickBar(on) stays PickBarWith(BarPick{On: on}). A click ends
// the picking and PickedBar answers as it does today.
func (c *Chart) PickBarWith(p BarPick)
```

The shell computes studies on the cut bars (Task L27); the chart draws a study's values only up to the cut, whatever their length. Look of the line, the pointer and what is dimmed: [A] (P until then: a 1 dp #2962ff line from top to bottom of the panes, the pointer the crosshair, the bars right of it at 0.3 opacity).

- [ ] **Step 1: Read [A]'s replay rows** and set the look above to what it measured.
- [ ] **Step 2: Write the failing tests:** `TestReplayCutsTheBars` (no candle drawn right of End; the last price is End's close); `TestAFormingBarReplacesTheLast`; `TestReplayNilShowsAll`; `TestTheCutKeepsTheSpacing`; `TestRenkoInReplayUsesOnlyTheCutBars` (and Heikin Ashi, Kagi: the display's last price is at most End's close's brick); `TestStudiesStopAtTheCut`; `TestNoCountdownInReplay`; `TestPickingLineFollowsThePointerByBars`; `TestPickingDimsTheBarsRight`; `TestAClickPicksThroughPickedBar` (once, picking ends); `TestPickingBuildsNoBody`; `TestPickBarWithoutOptionsIsAsBefore` (Go to's existing picking tests unchanged); `TestAPressOnAnAxisDoesntPick`.
- [ ] **Step 3: Run** `go test ./internal/desktop/chart/ -run 'Replay|Forming|Renko.*Replay|Studies.*Cut|Countdown|Picking|Picks|PickBar|AxisDoesnt'`. Expected: FAIL.
- [ ] **Step 4: Implement.**
- [ ] **Step 5: Run** `go test ./internal/desktop/chart/...`. Expected: PASS.
- [ ] **Step 6: Commit** `git commit -m "Chart: cut the bars for replay, build a forming bar, and pick a start bar"`

---

### Task L15: Compare series

**Files:**
- Create: `internal/desktop/chart/compare.go`, `compare_test.go`
- Modify: `internal/desktop/chart/study.go` (a compare is laid out as a study on the price pane or in a pane of its own), `legend_rows.go` (a compare's row), `legend_input.go` (its buttons' events), `scale/mode.go` if the base needs an index, `chart.go` (the body's key has the compares' version)

**Interfaces:**
- Consumes: `Study`, `Series`, the studies' panes and line renderer, `scale.ToPercent`, the legend's rows and `LegendEvents`.
- Produces:

```go
type CompareScale uint8
const (
	ComparePercent CompareScale = iota // Same % scale: the price pane's scale shows percent, each series its own change
	ComparePrice                       // New price scale: its own scale on the pane's left
	ComparePane                        // New pane: a pane of its own under the price pane
)
type CompareSeries struct {
	Symbol string          // what the legend says
	Bars   []series.Candle // its own bars, on the chart's interval
	Color  color.NRGBA
	Width  float32 // dp
	Scale  CompareScale
	Hidden bool
	Err    string // a failed load, which the legend row says
}
// SetCompares replaces the chart's compare series; ver changes when they do.
func (c *Chart) SetCompares(cs []CompareSeries, ver uint64)
// LegendEvent gains a compare row's buttons: LegendCompare with Symbol and the button (eye, settings,
// remove, more, as section 31 has them).
```

Rules: a compare's value at a chart bar is the close of its last bar that opened at or before that bar's time, none before its first bar, and none when its last bar is older than the chart bar by more than one of its bar steps (so a stock's weekend shows a gap, not a flat line) (P). With any series on `ComparePercent`, the price scale is in percent mode while it lasts, as the browser does, and each series' percent is from its own value at the first visible bar (31, until then the first visible bar). A compare is drawn on the cut bars in replay.

- [ ] **Step 1: Read section 31's compare rows** and set the default width, the legend row and the base.
- [ ] **Step 2: Write the failing tests:** `TestCompareAlignsByTime` (a 24 × 7 crypto chart and a stock series with nights and weekends: values only where the stock has a bar, gaps where it doesn't); `TestComparePercentPutsTheScaleInPercent` (and back after `SetCompares(nil)`); `TestPercentFromTheFirstVisibleBar` (each series reads 0% there); `TestComparePriceHasItsOwnScale` (a left axis with its labels); `TestComparePaneAddsAPane`; `TestAHiddenCompareIsntDrawn`; `TestACompareRowInTheLegend` (its symbol, colour and value at the hovered bar; "—" where it has none); `TestACompareErrorInTheLegend`; `TestCompareButtonsSendEvents`; `TestComparesInReplayStopAtTheCut`; `TestNoComparesNoOps` (ops equal to before).
- [ ] **Step 3: Run** `go test ./internal/desktop/chart/ -run 'Compare|PercentFrom'`. Expected: FAIL.
- [ ] **Step 4: Implement.**
- [ ] **Step 5: Run** `go test ./internal/desktop/chart/...`. Expected: PASS.
- [ ] **Step 6: Commit** `git commit -m "Chart: compare series on the same % scale, their own scale, or their own pane"`

---

### Task L16: A chart in a sixteenth of the window, and the golden images

**Files:**
- Create: `internal/desktop/chart/small_test.go`, `golden_cases_stage3_test.go`
- Modify: `internal/desktop/chart/legend.go`, `frame.go`, `panes.go` (only where a small chart overlaps or hides what it must show)

**Interfaces:**
- Consumes: everything above.
- Produces: nothing to call; the golden cases.

At 1280 × 800 a 4 × 4 grid gives each chart about 290 × 170 dp after the header, toolbar, side panel and gaps. TradingView's charts at that size ([P]; until then (P)): the legend keeps its first line and folds the indicator rows behind its collapse button; axis labels thin out as they already do by room; the loading dots and the message card fit or are shortened to their title.

- [ ] **Step 1: Write the failing tests:** `TestASixteenthHasNoOverlap` (at 290 × 170 and 200 × 120: the legend, the axes, the last-price label and the scale buttons don't overlap, by their rectangles); `TestTheLegendFoldsInASmallChart`; `TestTheMessageFitsASmallChart`; `TestAChartOfZeroSizeDrawsNothing`; goldens: a synced crosshair, a replay cut with the picking line, the three compare scales, a 290 × 170 chart with two indicators, each in both themes at 1× and 2×.
- [ ] **Step 2: Run** `go test ./internal/desktop/chart/ -run 'Sixteenth|Folds|MessageFits|ZeroSize'`. Expected: FAIL.
- [ ] **Step 3: Implement,** and draw the goldens in CI, look at each, commit them.
- [ ] **Step 4: Compare** a small chart, Same % scale and the replay line with tradingview.com in both themes at 1280 × 800 (31, [A]); list what differs in the pull request.
- [ ] **Step 5: Commit** `git commit -m "Chart: lay out in a sixteenth of the window; golden images for sync, replay and compare"`

---

### Task L16a: The README

**Files:**
- Modify: `README.md` ("Where it's going")

- [ ] **Step 1: Write** that stage 3's chart part is built (nothing a user can reach yet).
- [ ] **Step 2: Commit** `git commit -m "README: stage 3's chart part"`

## Self-review notes

- **Checked in the code:** `drawOverlay`, `crosshairMarker`, `priceTag` and `timeTag` in `overlay.go`; `legendRows`, `legendMain` and `legendKey` in `legend.go`; `Study`, `Series`, `SetStudies`, `drawsOn` and `studySpan` in `study.go`; `scale.Percent` and `ToPercent`; `ShowTimeRange`, `SetLogicalRange`, `Spacing`, `RightOffset`, `BodyBuilds`; `rebuild` for the types built from all bars.
- **Left open on purpose:** the replay line's look and what is dimmed ([A], L14 Step 1); a compare's legend buttons (31, L15 Step 1).
