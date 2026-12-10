# Stage 3, PR 5: Up to 16 Charts in One Window Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Show the open layout's grid of 1 to 16 charts, each loading, updating and drawing on its own, with the Layout setup menu, the active chart that the header, bottom bar and dialogs act on, splitters between charts, and maximize.

**Architecture:** First a refactor with no visible change: every shell field that belongs to one chart moves into a `slot` (its chart, view, load, live feed, studies, drawings, older-bars fetcher), and the shell keeps `slots` and the active index. The header becomes a list of registered items and the keys a table that files append to, so that later pull requests add buttons and keys without editing the same lines. Then the grid: `viewOf` reads the open layout through `layouts.OpenOf`, one slot per chart of its grid, laid out by `layouts.Grid.Rects`, with loads queued four at a time. The Layout setup menu writes the grid and the sync switches; splitters write `splits`; maximize is the window's own.

**Tech Stack:** Go 1.27.1, `gioui.org v0.10.3`, the kit, `internal/desktop/layouts` (PR 3), the chart's additions (PR 4).

**Spec:** overview decisions 1, 3, 4, 19, 20 and 23, Review Focus 2 and 4, "Performance budgets"; measurements 31.1 to 31.3 (the Layout setup button and menu), 31.7 (the keys), [P] (gaps, frame, splitter, what maximize does to the others, a new chart), sections 2 (the header's right group), 12 (`⌥↵`), 13 (regions and gaps); desktop design "Rendering and text" (no chart rebuilds another's body).

## Global Constraints

The overview's apply. For this PR:

- Branch `app/stage-3-5-grid`, cut from `main` once all of stage 2, PR 3 and PR 4 have merged.
- **Task L17 changes nothing on screen:** every shell test passes unchanged and every golden image is the same, byte for byte.
- One `State.Update` for a grid change (the `layout` key and the panes its new charts need), one for a splitter's release, one for a sync switch, one for an activation.
- A load, a live update, a study run or a drawing event belongs to its slot by the slot's identity, never by an index that may have moved.
- At most four loads at once per window, the active chart's first.
- Every chart records its body; a frame in which only one chart changed builds only that chart's body.

## Review Focus

- **A load for a chart that is gone** (overview, 4). The grid shrinks from 16 to 1 while 12 loads are queued or in flight. Expected: they are cancelled or their results dropped; none lands on the remaining chart; no feed of a gone chart keeps running. Task L19 `TestALoadForARemovedChartIsDropped`, `TestShrinkingStopsTheGoneFeeds`.
- **The active chart's index when charts go.** The fifth of eight is active and the grid becomes four. Expected: the active chart is the last that is left, the fourth, as the browser's `Math.min(active, count-1)` has it (P until [P]); the header shows it. Task L19 `TestShrinkingTheGridKeepsTheActiveChart`.
- **More panes than the grid, and fewer** (overview, 2). Task L19 `TestAGrowingGridWritesTheNewPanes`, `TestPanesBeyondTheGridStayInTheFile`.
- **A popup, a drag or a text box when the active chart changes.** The interval box, the indicator settings dialog or a drawing drag is open on chart 1 when chart 2 is clicked. Expected: the dialog keeps editing chart 1's indicator and writes to chart 1's pane; a drag in progress ends where it is. Task L19 `TestTheDialogKeepsItsChart`.

---

### Task L17: Slots, and the header's and keys' registries

**Files:**
- Create: `internal/desktop/shell/slot.go`, `slot_test.go`, `headeritems.go`, `headeritems_test.go`, `bindings.go`, `replay_state.go` and `compare_state.go` (each an empty struct type that PR 7 and PR 8 fill in that file alone)
- Modify: every shell file that reads `s.chart`, `s.shown`'s chart fields, `s.loads`, `s.asked`, `s.loadErr`, `s.emptyLoad`, `s.loading`, `s.msgButton`, `s.live`, `s.studies`, `s.draw` (stage 2) or `s.older` (PR 1): they read `s.cur()` or take a `*slot`. `view.go` (`view` keeps the window's fields and gets `Slots []slotView` and `Active int`), `prefs.go` (`Prefs.Charts`), `keys.go` (reads the table as well as `bindings`), `header.go` (lays out the registered items in their groups)

**Interfaces:**
- Consumes: the shell as stage 2 left it.
- Produces:

```go
// slot is one chart of the window and everything that belongs to it alone.
type slot struct {
	id       uint64 // never reused in a shell's life: what a goroutine's result is matched by
	chart    *chart.Chart
	view     slotView
	loads    loader.Loader[*loaded]
	asked    loadKey
	askedBars int
	loadErr  error
	emptyLoad, loading bool
	msgButton kit.Button
	live     liveChart
	studies  studies
	draw     drawState
	older    olderBars
	resolved resolvedSymbol // stage 1c's: the symbol this chart asked for and what the data resolved it to
	compare  compareState // PR 8 fills it
	replay   replayState  // PR 7 fills it
}
// slotView is what the window shows of one pane of the open layout.
type slotView struct {
	Pane                 int // index into the open layout's panes
	Symbol, TF, TypeID   string
	Type                 chart.Type
	Log, Inverted        bool
	Scale                string
	Indicators           []state.Indicator
	Drawings             []state.Drawing
	drawingsAs           string
	Compares             []string
	CompareOpts          map[string]state.CompareOpt
	Heights              map[string]float64 // each pane's share by its owner's uid, "" the price pane (from stage 2's code)
	Look                 state.Look      // settings.look with the pane's look over it (H4)
	SyncGroup            string          // the chart's sync tag, "" for none (H5)
	ChartDrawings        []state.Drawing // this chart's own drawings, sync off (H1)
	LayoutDrawings       []state.Drawing // the layout's drawings of this symbol (H1)
}
func (s *Shell) cur() *slot                    // the active slot
func (s *Shell) slotAt(p image.Point) (*slot, bool) // the slot whose rectangle has p
func (s *Shell) activate(sl *slot)             // makes sl active: one Update of "active" when it changed

// headerItem is a button of the header that a file adds for itself.
type headerGroup uint8
const (
	afterSymbol     headerGroup = iota // Compare
	afterIndicators                    // the Indicators chevron, Alert, Replay
	rightGroup                         // Layout setup, Save, Manage layouts
)
type headerItem struct {
	ID     string
	Group  headerGroup
	Order  int                                    // within the group
	Shown  func() bool
	Width  func(gtx layout.Context) int           // with its label, and without when the header is narrow (2.2)
	Layout func(gtx layout.Context, r image.Rectangle, narrow bool)
}
func (s *Shell) addHeaderItem(it headerItem)

// binding is a key of the window that a file adds for itself; keys.go reads them after its own table.
type binding struct {
	Name   key.Name
	Mods   key.Modifiers
	Web    bool        // also in the page
	Do     func()
}
func (s *Shell) addBinding(b binding)

// ChartsPrefs is what stage 3 remembers per surface: "charts".
type ChartsPrefs struct {
	ReplaySpeed float64 // steps a second: "replaySpeed" (the update interval is saved with the layout, H2)
	LoadSort    string  // the Load layout dialog's sort: "loadSort"
	CompareLabels bool  // "compareLabels": the first compare has turned the symbol labels on (L30, section 31.5)
	Extra       map[string]json.RawMessage
}
```

`Shell.Chart()`, `ChartRect()` and `Settled()` keep their meaning for the active chart, for the desktop's measuring hooks. `shown`, `synced` and `syncs` stay the window's (its view as of the last sync), and so do `ranges` (the bottom bar's tabs and their history probe) and stage 2's floating toolbar. On `main` the shell has `defaultUIDs`; stage 1c removes it, so the slot doesn't carry it.

Stage 2's `undoEntry` (`shell/undo.go`) gains `Slot uint64`. From stage 2's code, two kinds of entry belong to one chart, not to a symbol: a view entry (`View`, a `viewChange` of two `chart.ViewState`s: Zoom in and out, D43) and a scale entry (`Scales`, a `scaleChange` of two `chart.ScaleState`s with its interval: auto, log, percent, inverted, a drag of the price axis or of an indicator pane's axis, and a pane height, D66 and D67). With two charts of one symbol only the slot says which. Undo and redo apply a scale entry with that slot's `Chart.ApplyScales`, which changes only what the entry changed, and a view entry with its `SetView`. Undo of either whose slot is gone drops it and tries the next, as stage 2 drops a drawing entry whose drawing is gone (decision 20); a scale entry whose slot now shows another symbol or interval is dropped, as stage 2 drops one on other bars.

- [ ] **Step 1: Write the failing tests:** `TestOneSlotByDefault`; `TestCurIsTheActiveSlot`; `TestAResultIsMatchedBySlotID` (a load result carrying a slot id that isn't there is dropped); `TestHeaderItemsInTheirGroups` (three test items: their x order and the separators around each group as section 2 has them); `TestANarrowHeaderDropsLabelsFirst` (2.2's rule for an item with a label); `TestAnAddedBindingFires`; `TestAnAddedBindingNotInAField`; `TestChartsPrefsRoundTrip`; `TestUndoOfAScaleChangeActsOnItsChart` (two slots on BTCUSDT, invert the second's scale, activate the first, `⌘Z`: the second is upright again, the first untouched); `TestUndoOfAPaneHeightActsOnItsChart` (two slots with an RSI each, drag the second's pane line, activate the first, `⌘Z`: the second's `PaneWeights` are as before, the first's untouched; from stage 2's code); `TestUndoOfAZoomActsOnItsChart` (the same with Zoom in: the second's `ViewState` back, the first's unchanged; from stage 2's code); `TestAViewEntryOfAGoneSlotIsDropped`; `TestAScaleEntryOfAGoneSlotIsDropped`.
- [ ] **Step 2: Run** `go test ./internal/desktop/shell/ -run 'OneSlot|CurIs|MatchedBySlot|HeaderItems|NarrowHeader|AddedBinding|ChartsPrefs|ScaleChangeActs|PaneHeightActs|ZoomActs|GoneSlot'`. Expected: FAIL.
- [ ] **Step 3: Implement.** Move the fields first and let the compiler find every use; nothing changes behaviour.
- [ ] **Step 4: Run** `go test ./internal/desktop/shell/...`, `go test -race ./internal/desktop/shell/...`, the golden job, and `build/wasm-imports.sh`. Expected: PASS with no golden changed.
- [ ] **Step 5: Commit** `git commit -m "Shell: one slot per chart, and registries for the header's items and the keys"`

---

### Task L18: The Layout setup menu

**Files:**
- Create: `internal/desktop/shell/layoutmenu.go`, `layoutmenu_test.go`, `internal/desktop/icons/src/grid-*.svg` (one per `Picture`: 47 for the 55 grids)
- Modify: `internal/desktop/icons/icons_gen.go` (generated)

**Interfaces:**
- Consumes: `addHeaderItem` (right group, before the settings button), `layouts.Grids`, `layouts.Of`, `layouts.Edit`, `kit.Menu`, `kit.Switch`.
- Produces: `type gridMenu struct{...}`; `func (s *Shell) setGrid(id string)`; `func (s *Shell) setSyncFlag(flag string, on bool)` (`"symbol"`, `"interval"`, `"crosshair"`, `"time"`, `"dateRange"`).

`setGrid` writes the layout's grid (TradingView's id; the store writes the browser's in the mirror, decision 3) and, for each chart of the new grid beyond its panes, `layouts.NewPane(first pane, active pane)`, through `layouts.Edit` in one update; panes beyond the new grid stay. A new pane takes the active chart's symbol and interval and a copy of the first chart's indicators and strategies, not its chart settings (from TradingView's help pages, section 33.2; decision 4). `setSyncFlag` writes `sync` through `layouts.Edit`; the store derives the browser's two keys (decision 5). What a switch does is PR 6's.

Measured, section 31.1 to 31.3 (dark / light): the header's button is 38 × 38, before Save, and shows the open grid's picture in a 21 × 19 box, tooltip "Layout setup". The card opens under it, its left on the button's left, 2 below the header: 428 wide (747 high at 1280 × 800), section 1.4's menu with radius 10. Thirteen grid rows by chart count (1 to 10, 12, 14, 16), each 28 high with the count in an 18-wide column (13px, #808080) and the grid buttons after it, 10 apart; a 1 px line #303030 / #ebebeb 6 below each row and 6 above the next (rows 41 apart), inset 12. A button is 29 × 27, radius 4, padding 4 round a 21 × 19 picture (eight grids: a 19 × 17 picture in 27 × 25, 1 lower); at rest the picture #b8b8b8 / #000, under the pointer the fill #222222 / #f2f2f2 and the picture #c9c9c9 / #000, the open grid filled #f2f2f2 with #000 / #222222 with #fff; no tooltips. After 8, the header "Sync in layout" (upper case, 11px/16px, 0.4px letter spacing, #808080, padding 10 12), then Symbol, Interval, Crosshair, Time, Date range, rows 32 high (padding 5 12): the name 14px/18px, an 18 dp info icon 7 after it (#555555 / #b8b8b8) whose tooltip is our sentence, and a switch 38 × 20 at the right (off #636363 / #9c9c9c, on #f2f2f2 / #222222, the thumb 14 dp #222222 / #fff, 3 in). Crosshair is on in a new layout (L12's `SyncFlags`); with one chart the five switches are disabled and a click changes nothing. Each picture is drawn from its cells (section 31.2) in a 1 dp outline with 1 dp lines between cells.

- [ ] **Step 1: Draw the 47 pictures** from section 31.2's cells, as the paragraph above says, and check the other numbers against section 31.1 to 31.3.
- [ ] **Step 2: Write the failing tests:** `TestTheLayoutButtonIsInTheRightGroup`; `TestTheLayoutButtonShowsTheOpenGrid` (its picture in 21 × 19); `TestTheMenuListsTheGridsInOrder` (55 buttons in 13 rows, section 31.2's order); `TestTheMenusRowsAre41Apart` (and 428 wide, buttons 29 × 27 and 10 apart); `TestTheOpenGridIsMarked`; `TestPickingAGridWritesOnce` (the fake state counts one `Update`; the layout's `layout` is TradingView's id, `2h` for two columns, and the top-level mirror `2v`; panes grew by the new charts with the active chart's symbol and interval and the first chart's indicators and strategies, its look not copied (from TradingView's help pages, section 33.2)); `TestTheSyncSwitchesWrite` (each of the five on a two-chart layout, and symbol and crosshair also in `settings`); `TestTheSyncSwitchesAreDisabledWithOneChart` (a click writes nothing); `TestCrosshairIsOnInANewLayout`; `TestTheMenuClosesOnEsc`; goldens of the menu, both themes.
- [ ] **Step 3: Run** `go test ./internal/desktop/shell/ -run 'LayoutButton|TheMenuLists|RowsAre41|OpenGrid|PickingAGrid|SyncSwitches|CrosshairIsOn|MenuCloses'`. Expected: FAIL.
- [ ] **Step 4: Implement;** `go generate ./internal/desktop/icons`.
- [ ] **Step 5: Run** the package; draw the menu's goldens in CI. Expected: PASS.
- [ ] **Step 6: Commit** `git commit -m "Shell: the Layout setup menu with TradingView's grids and the sync switches"`

---

### Task L19: The grid, the active chart, the loads and each chart's drawings

**Files:**
- Create: `internal/desktop/shell/grid.go`, `grid_test.go`, `loadqueue.go`, `loadqueue_test.go`
- Modify: `internal/desktop/shell/view.go` (`viewOf` through `layouts.OpenOf`), `layout.go` (`regions.charts []image.Rectangle`; each slot laid out in its rectangle; the active frame), `load.go` (through the queue), `drawings.go` and `undo.go` (stage 2's: per slot, one stack for the shell), `bottombar.go`, `ranges.go`, `goto.go`, `indsettings.go`, `picker.go`, `search.go` (act on the slot they were opened for)

**Interfaces:**
- Consumes: `layouts.OpenOf`, `layouts.Of`, `Grid.Rects`, `layouts.NewPane`; `slot`, `cur`, `activate`.
- Produces:

```go
// loadQueue runs at most four loads at once for the window, the active slot's first, then in grid order.
type loadQueue struct{ /* ... */ }
func (q *loadQueue) want(sl *slot, k loadKey, bars int)
func (q *loadQueue) drop(sl *slot)
const maxLoads = 4 // decision 19 (P)

// regions gains charts []image.Rectangle, one per slot, and frame image.Rectangle, the active one's.
```

Rules: a press in a chart that isn't active makes it active and goes on to the chart as a press (P until [P]); the header, the bottom bar, the interval box, symbol search, the indicator picker and Go to act on the active slot, and a dialog opened for a slot keeps that slot until it closes; a drawing tool armed in the column works in whichever chart is pressed; an undo entry carries its symbol, and a view or scale entry its slot (decision 20; from stage 2's code); each slot's chart keeps its own pane heights by owner for the window's life, as stage 2's one chart does; between charts a gap of the page colour ([P]; (P) 4 dp, section 13's); the active chart's frame ([P]; (P) 1 dp #2962ff inside its rectangle), drawn only with more than one chart.

- [ ] **Step 1: Write the failing tests** with `openTestShell` on a state with `layout: "4"` and four panes: `TestFourChartsFourSlots` (each loads its own symbol and interval); `TestEachChartHasItsRectangle` (`Grid.Rects` of the chart region with the gap); `TestAPressActivates` (one `Update` of `active`; the header's symbol is the new chart's); `TestTheHeaderActsOnTheActiveChart` (an interval change writes that pane only); `TestAtMostFourLoadsAtOnce` (16 charts on a fake data that holds every load: four in flight, the active chart's among them); `TestALoadForARemovedChartIsDropped`; `TestShrinkingStopsTheGoneFeeds`; `TestShrinkingTheGridKeepsTheActiveChart`; `TestAGrowingGridWritesTheNewPanes` (each new pane: the active chart's symbol and interval, a copy of the first chart's indicators and strategies, none of its chart settings, from TradingView's help pages, section 33.2); `TestPanesBeyondTheGridStayInTheFile`; `TestTheDialogKeepsItsChart`; `TestADrawingOnOneChartShowsOnAnotherOfTheSameSymbol` (two charts of BTCUSDT: a Trendline placed in the first is in the second's `SetDrawings` in the same frame); `TestOneUndoStackForTheWindow`; `TestEachChartKeepsItsPaneHeights` (two charts with an RSI each: a drag in one leaves the other's `PaneWeights`, and both survive a symbol change of the first; from stage 2's code); `TestTheActiveFrameOnlyWithMoreThanOneChart`; `TestAnOddGridShowsItsCount` (`layout: "5x"` shows five charts and writes nothing).
- [ ] **Step 2: Run** `go test ./internal/desktop/shell/ -run 'FourCharts|EachChart|APressActivates|HeaderActs|AtMostFour|RemovedChart|Shrinking|GrowingGrid|BeyondTheGrid|DialogKeeps|OnAnotherOfTheSame|OneUndoStack|KeepsItsPaneHeights|ActiveFrame|OddGrid'`. Expected: FAIL.
- [ ] **Step 3: Implement.**
- [ ] **Step 4: Run** `go test ./internal/desktop/shell/...` and `go test -race ./internal/desktop/shell/...`. Expected: PASS; a one-chart window's goldens unchanged.
- [ ] **Step 5: Commit** `git commit -m "Shell: the open layout's grid, the active chart, four loads at a time, drawings on every chart"`

---

### Task L20: Splitters and maximize

**Files:**
- Create: `internal/desktop/shell/splitter.go`, `splitter_test.go`
- Modify: `internal/desktop/shell/layout.go`, `bindings.go` (`⌥↵`, `⌥` + click, Tab, `⇧Tab`)

**Interfaces:**
- Consumes: `Grid.Dividers`, `Grid.Drag`, `layouts.Edit`.
- Produces: `type splitter struct{...}`; `Shell.maximized *slot` (nil for none).

Splitter (P until [P]): a hit strip of 6 dp centred on each gap; the pointer `col-resize` or `row-resize`; a drag moves the boundary with charts no smaller than 120 × 80 dp; the release writes `splits` once; nothing is written while dragging. Keys, measured, section 31.7: "Toggle maximize chart" is `⌥↵` or `⌥` + click; "Switching between charts in multi-charts layout" is Tab and `⇧Tab`, which make the next or previous chart in grid order active (around from the last to the first) when no field has the keyboard; "Reset layout grid" is a double click, here on a splitter: `splits` is removed in one update and the grid is equal again; "Adjust multiple charts' edges" is `⇧` + drag (P until [P]: a drag of a splitter with `⇧` moves every splitter in line with it). A double click inside a chart is the pane's own "Toggle maximize pane", not the chart's. Maximize: `⌥↵` or `⌥` + click on a chart fills the grid's region with it, the others aren't laid out and keep their state; again, or Esc with nothing else open, brings the grid back. Not saved (decision 23).

- [ ] **Step 1: Read [P]'s splitter and maximize rows** and set the (P) values above to what was measured; the keys are section 31.7's.
- [ ] **Step 2: Write the failing tests:** `TestTheSplitterCursor`; `TestDraggingASplitterWritesOnceOnRelease`; `TestASplitterStopsAtTheMinimum`; `TestSplitsAreRead` (a layout with `splits` lays out by them); `TestMaximizeFillsTheGrid`; `TestOptionClickMaximizes`; `TestMaximizeAgainRestores`; `TestTabMovesToTheNextChart` (and around from the last); `TestShiftTabToThePrevious`; `TestTabInAFieldStaysTheFields`; `TestDoubleClickOnASplitterResetsTheGrid` (one `Update`, `splits` gone); `TestShiftDragMovesTheSplittersInLine`; `TestTheOthersKeepTheirViewWhileHidden` (their `Spacing` and `RightOffset` after restore); `TestMaximizeIsntWritten`; `TestHiddenChartsAskForNoFrames` (a live update on a hidden chart asks for none).
- [ ] **Step 3: Run** `go test ./internal/desktop/shell/ -run 'Splitter|SplitsAre|Maximize|OptionClick|Tab|DoubleClickOnASplitter|ShiftDrag|TheOthersKeep|HiddenCharts'`. Expected: FAIL.
- [ ] **Step 4: Implement.**
- [ ] **Step 5: Run** the package. Expected: PASS.
- [ ] **Step 6: Commit** `git commit -m "Shell: splitters between charts, maximize with ⌥↵ and ⌥-click, and Tab between charts"`

---

### Task L21: Golden images, exit checks and the grid's budget

**Files:**
- Create: `internal/desktop/shell/golden_cases_grid_test.go`, `exit_grid_test.go`, `grid_perf_test.go`
- Modify: `.github/workflows/desktop.yml` (the perf job runs the grid's tests), `cmd/tradecraft-desktop/perf.sh` (a `grid` section), `docs/desktop-perf.md` ("Stage 3: many charts")

**Interfaces:**
- Produces: the golden cases `grid-2h` (two columns, TradingView's id), `grid-4`, `grid-16c4`, `grid-menu`, `grid-maximized`, both themes, 1× and 2×.

- [ ] **Step 1: Write the failing tests:** `TestExitGrid` (for every grid of the catalogue: pick it from the menu, count the charts, each loads, activate the last, change its interval, reload the shell on the same store: the same); `TestSixteenChartsAskForNoFrames` (10 s of the test window's clock: no frame but the minute's); `TestPanningOneChartBuildsOneBody` (the other 15 `BodyBuilds` unchanged); `TestGridOpBuildBudget` (16 charts, the pointer moving over one: the frame's op build p99 at most 2.0 ms on top of one chart's, twice that with `TRADECRAFT_PERF_BUDGET=ci`).
- [ ] **Step 2: Run** `go test ./internal/desktop/shell/ -run 'ExitGrid|SixteenCharts|PanningOneChart|GridOpBuild'`. Expected: FAIL.
- [ ] **Step 3: Implement** what the tests find; draw the goldens in CI, look at each, commit them.
- [ ] **Step 4: Measure** on the reference Mac (ask the owner for a quiet ten minutes): `perf.sh grid` with 16 charts of the fixture: idle frames and CPU over 10 s, footprint at 20 s and 30 s, the pointer over one chart with crosshair sync off and on (PR 6 adds on), panning one chart. Record the table in `docs/desktop-perf.md` beside the overview's bounds. A missed bound is reported and looked into before the pull request is opened.
- [ ] **Step 5: Compare** the `2h`, `4` and `16c4` grids and the menu with TradingView in both themes at 1280 × 800 (31.2, [P]); list what differs in the pull request.
- [ ] **Step 6: Commit** `git commit -m "Exit checks, golden images and the budget of a grid of charts"`

---

### Task L21a: The README

**Files:**
- Modify: `README.md` ("Desktop app (preview)", the page's section, "Limits")

- [ ] **Step 1: Write** how to pick a grid from Layout setup, that a click or Tab makes a chart active and the header acts on it, the splitters and a double click to even them, `⌥↵` and `⌥`-click, and that the browser version shows a grid it doesn't have in its nearest one.
- [ ] **Step 2: Check** each on a temp `-home` and `-port 0`.
- [ ] **Step 3: Commit** `git commit -m "README: up to 16 charts in a window"`

## Self-review notes

- **Checked in the code:** the shell's per-chart fields (`chart`, `loads`, `asked`, `askedBars`, `loadErr`, `emptyLoad`, `loading`, `msgButton`, `live`, `studies`, and on stage 1c `resolved`) and stage 2's `draw`, undo stack (`undoEntry` with `Symbol`, `Changes`, `View`, and from stage 2's code `Scales`, `Interval`, `Indicators` and `Others`) and floating toolbar; `shown`, `synced`, `syncs` and `ranges` are the window's; `defaultUIDs` is on `main` and gone on stage 1c; `regionsOf` makes one chart rectangle; `bindings` is a literal slice in `keys.go`; `layoutHeader` lays the header out by hand; `Prefs` keeps unknown keys.
- **Decided here:** a dialog keeps the slot it was opened for; the active chart after a shrink is the browser's (until [P]).
