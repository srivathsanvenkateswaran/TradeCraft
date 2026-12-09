# Stage 3, PR 3: Layouts, Sync, Compare Options and Templates in the Saved State Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Give `state.json` named layouts, per-layout sync, splitter positions, compare options, pane heights, indicator line styles and the three kinds of template, merged by layout id between the desktop, the page and the server, kept untouched by today's browser version; and give the app the catalogue of grids and the rules for reading and writing the open layout.

**Architecture:** `internal/state` types the new keys with the package's rules (unknown keys in `Extra`, absent stays absent). `layouts` is an object by id, merged by id wherever `drawings` is merged by symbol. `internal/desktop/layouts` holds no Gio: the grids as trees of rows and columns with weights, the rectangles and dividers of a grid in a box, and the open layout's reading (`OpenOf`) and writing (`Edit`, `SwitchTo`) under decision 1's mirror rule. Today's browser version only learns the new grids' chart counts.

**Tech Stack:** Go 1.27.1, node 22 (`web/test`).

**Spec:** overview decisions 1, 3, 4, 5, 11, 12, 13 and 23; Review Focus 1 and 2; desktop design "`internal/state`" (unknown fields survive, absent stays absent, the round-trip test) and "Who writes the data folder"; stage 1c's `State.Parts`, `Settle`, `Merge`, `Store.Patch`, `mergeDrawings`, `remote.Store.begin`; `web/js/app.js` `LAYOUTS` and `setLayout`.

## Global Constraints

The overview's apply. For this PR:

- Branch `app/stage-3-3-model`, cut from `main` once stage 1c and stage 2's PR 1 have merged.
- `internal/desktop/layouts` imports `internal/state`, the standard library and nothing from `gioui.org`; it is added to `build/wasm-imports.sh`'s list and to CI's no-Gio check.
- The round-trip fixtures of `internal/state` (`browser-full.json` and the rest) still round-trip byte for byte in meaning, and a fixture with every new key at every level, plus an unknown key beside each, round-trips too.
- A PATCH without `layouts` is merged exactly as before; one with it replaces the ids it names and removes those that are `null`.
- `web/js` changes by the grid counts only.

## Review Focus

- **Two layouts patched at once** (overview, 1). Expected: a patch from the page with `layouts.A` and one from the desktop with `layouts.B` leave both; a patch of top-level `panes` doesn't touch any `layouts` entry. Task L11 `TestTwoLayoutsPatchedAtOnceKeepBoth`.
- **An odd state** (overview, 2). Task L10 `TestOddLayoutsRead`, Task L12 `TestPanesBeyondTheGridAreKept`, `TestALayoutIdThatNamesNothingIsTheWorkingCopy`.
- **A layout written while the browser edits the working copy.** The browser sends top-level `panes`; the app's next edit of the open layout copies the whole working copy into `layouts[id]`, so the browser's change isn't lost from the saved copy. Task L12 `TestAnEditCopiesTheBrowsersChangeIntoTheSavedCopy`.

---

### Task L10: The new keys in `internal/state`

**Files:**
- Create: `internal/state/layouts.go`, `internal/state/templates.go`, `internal/state/testdata/layouts.json`, `internal/state/testdata/layouts-unknown.json`
- Modify: `internal/state/state.go` (`State`, `Pane`, `Settings`, their `fields` and `clone`), `internal/state/state_test.go`, `web/test/persist.test.mjs` (the fixture goes through the browser's saver untouched)

**Interfaces:**
- Produces:

```go
// State gains:
LayoutID           *string                       // "layoutId": the open layout
Layouts            *Ordered[Layout]              // "layouts", by id
IndicatorTemplates *Ordered[IndicatorTemplate]   // "indicatorTemplates", by id
DrawingTemplates   *Ordered[[]DrawingTemplate]   // "drawingTemplates", by tool type
ChartTemplates     *Ordered[ChartTemplate]       // "chartTemplates", by id

// Layout is a saved chart layout.
type Layout struct {
	Name    *string   // "name"
	Grid    *string   // "layout": a grid id, as the top-level key
	Panes   []Pane    // "panes"
	Active  *int      // "active"
	Sync    *Sync     // "sync"
	Splits  []float64 // "splits": the grid's weights, depth first (layouts.Grid)
	Updated *float64  // "updated": ms since 1970 of the last write of this entry
	Extra   map[string]json.RawMessage
}
type Sync struct {
	Symbol, Interval, Crosshair, Time, DateRange *bool // "symbol", "interval", "crosshair", "time", "dateRange"
	Extra                                         map[string]json.RawMessage
}

// Pane gains:
CompareOpts *Ordered[CompareOpt] // "compareOpts", by symbol; the symbols stay in Compare
Heights     []float64            // "heights": the price pane's and each indicator pane's share of the chart

type CompareOpt struct {
	Scale  *string // "scale": "percent", "price" or "pane"
	Color  *string // "color"
	Width  *int    // "width"
	Hidden *bool   // "hidden"
	Extra  map[string]json.RawMessage
}

// Indicator gains:
Styles *Ordered[LineStyle] // "styles": an output's line width and style, by output key

type LineStyle struct {
	Width *int    // "width", 1 to 4
	Dash  *string // "dash": "solid", "dashed" or "dotted", as a drawing's style.dash
	Extra map[string]json.RawMessage
}

// Settings gains:
Autosave *bool // "autosave", on when absent

type IndicatorTemplate struct {
	Name       *string     // "name"
	Indicators []Indicator // "indicators"
	Symbol, TF *string     // "symbol", "tf": present only when the template remembers them
	Extra      map[string]json.RawMessage
}
type DrawingTemplate struct {
	Name  *string // "name"
	Color *string // "color"
	Style *Style  // "style", schema v2's
	Extra map[string]json.RawMessage // what a tool keeps beside color and style, as it was
}
type ChartTemplate struct {
	Name  *string         // "name"
	Look  json.RawMessage // "look": a copy of settings.look
	Extra map[string]json.RawMessage
}
```

- [ ] **Step 1: Write the failing tests:** `TestLayoutsRoundTrip` (`layouts.json`: two layouts, one with every field, one with only a name; `SameJSON` after `Parse` and `Marshal`); `TestUnknownKeysAtEveryNewLevel` (`layouts-unknown.json`: an unknown key in a layout, its sync, a pane's `compareOpts` entry, an indicator's `styles` entry, each template); `TestOddLayoutsRead` (`layout: 5`, `layouts: []`, `layoutId: 7`, a layout whose `panes` is a string, `splits: "x"`: each lands in `Extra` and is written back as it was, the field nil); `TestAbsentStaysAbsent` (`{}` and `browser-full.json` gain no key); `TestCloneSharesNothing` (a change to the clone's layout, compare option and template leaves the original's JSON as it was); `persist.test.mjs`: `the browser's saver sends nothing for layouts it didn't change`.
- [ ] **Step 2: Run** `go test ./internal/state/ -run 'Layouts|UnknownKeys|OddLayouts|Absent|Clone'` and `node --test web/test/persist.test.mjs`. Expected: FAIL.
- [ ] **Step 3: Implement.**
- [ ] **Step 4: Run** `go test ./internal/state/...` and `node --test web/test/`. Expected: PASS.
- [ ] **Step 5: Commit** `git commit -m "State: named layouts, sync, compare options, pane heights and templates"`

---

### Task L11: Merging `layouts` by id

**Files:**
- Modify: `internal/state/state.go` (`Parts`, `Settle`, `Merge`), `internal/state/store.go` (`Store.Patch`: `mergeDrawings` becomes `mergeByKey`), `internal/state/remote/saver.go` (`begin` diffs `layouts` by id), `internal/server/routes_state.go` (the PATCH's description), their tests, `docs/api.md`

**Interfaces:**
- Consumes: stage 1c's `Parts`, `Settle`, `Merge`, `Store.Patch`, `mergeDrawings`, `remote.Store.begin`, `changes`, `state.Join`.
- Produces:

```go
// keyedKeys are the top-level keys whose objects are merged member by member: "drawings" by symbol,
// "layouts" by id.
var keyedKeys = []string{"drawings", "layouts"}

// Parts and Settle return the keyed keys' members apart:
func (s *State) Parts() (keys map[string]json.RawMessage, keyed map[string]map[string]json.RawMessage, err error)
func (s *State) Settle() (keys map[string]json.RawMessage, keyed map[string]map[string]json.RawMessage, err error)
// mergeByKey replaces the members that sent has in stored and removes those it has as null.
func mergeByKey(stored, sent json.RawMessage) json.RawMessage
```

`keyed["drawings"]` is what `Parts` returned as `drawings` before; every caller is changed in this task. The page's saver sends `{"layouts": {"<id>": {...}}}` with only the changed ids, and `null` for one that was deleted.

- [ ] **Step 1: Write the failing tests:** `state`: `TestPartsSplitsLayoutsById`, `TestMergeLayoutsById` (a patch with A replaces A and keeps B; `{"layouts": {"A": null}}` removes A); `store`: `TestTwoLayoutsPatchedAtOnceKeepBoth`, `TestAPanesPatchLeavesTheLayouts`, `TestTheChangeNamesLayouts` (the subscription's `Change.Keys` has `layouts`); `remote`: `TestTheSaverSendsOnlyTheChangedLayout`, `TestADeletedLayoutIsSentAsNull`, `TestAFailedLayoutPatchIsSentAgain` (as stage 1c's drawings case); `server`: `TestPatchMergesLayouts`; the existing drawings tests unchanged.
- [ ] **Step 2: Run** `go test ./internal/state/... ./internal/server/ -run 'Layouts|PanesPatch|ChangeNames|Saver|Deleted|FailedLayout|PatchMerges'`. Expected: FAIL.
- [ ] **Step 3: Implement,** and write in `docs/api.md`'s `PATCH /api/state` that `layouts` is merged by id as `drawings` is by symbol.
- [ ] **Step 4: Run** `go test ./internal/state/... ./internal/server/... ./internal/webclient/...`, `go test -race ./internal/state/...` and `GOOS=js GOARCH=wasm go build ./cmd/tradecraft-web/`. Expected: PASS.
- [ ] **Step 5: Commit** `git commit -m "State: merge layouts by id, as drawings are merged by symbol"`

---

### Task L12: `internal/desktop/layouts`: grids and the open layout

**Files:**
- Create: `internal/desktop/layouts/grids.go`, `grids_test.go`, `open.go`, `open_test.go`, `ids.go`
- Modify: `build/wasm-imports.sh`, `.github/workflows/desktop.yml` (the no-Gio check), `web/js/app.js` (`LAYOUTS` gains the new ids' counts; `setLayout` puts an unknown id's charts in the nearest of its eight grids), `web/test/layouts.test.mjs` (new)

**Interfaces:**
- Consumes: `state.State`, `Layout`, `Sync`, `Pane`, `Ordered`.
- Produces:

```go
// A grid is a tree: a node splits its box into rows or columns by weights, and a leaf is one chart.
type Node struct {
	Cols     bool   // the children side by side; else one above the other
	Children []Node // none for a chart
	Weights  []float64
}
type Grid struct {
	ID    string
	Count int
	Root  Node
}
// Grids is every grid in TradingView's menu order ([L]): the browser's eight with their meaning, then ours.
var Grids []Grid
// Of is the grid with id; an id it doesn't know is the grid of its chart count when it starts with one
// ("5x" is 5), else "1". known is false then.
func Of(id string) (g Grid, known bool)
// Weights is the grid's weights, depth first, with splits over them where splits fits (its length).
func (g Grid) Weights(splits []float64) []float64
type Rect struct{ X, Y, W, H float64 }
// Rects is each chart's box inside box, in chart order, with gap between neighbours.
func (g Grid) Rects(box Rect, gap float64, splits []float64) []Rect
type Divider struct {
	Rect     Rect // the gap between two boxes, the splitter's place
	Cols     bool // a vertical gap between columns
	Node, At int  // which node's weights, and which boundary
}
func (g Grid) Dividers(box Rect, gap float64, splits []float64) []Divider
// Drag moves divider d by delta (in box units) and returns the new splits; no chart gets smaller than min.
func (g Grid) Drag(box Rect, gap float64, splits []float64, d Divider, delta float64, min Rect) []float64

// The open layout.
const Unnamed = "Unnamed"
type Open struct {
	ID       string     // "" while the state has no layouts
	Name     string     // Unnamed when none
	Grid     string
	Panes    []state.Pane
	Active   int        // in range of Panes, or 0
	Sync     SyncFlags
	Splits   []float64
	Autosave bool
	Unsaved  bool       // autosave off and the working copy differs from layouts[ID]
}
type SyncFlags struct{ Symbol, Interval, Crosshair, Time, DateRange bool }
// OpenOf is the layout id as the shell shows it. id "" or the state's layoutId is the working copy (the
// top-level keys, and settings.syncSymbol and syncCrosshair), with the rest from layouts[id]. Another id
// is layouts[id] alone. An id the state doesn't have is the working copy.
func OpenOf(st *state.State, id string) Open
// Edit changes layout id through fn. For the open layout, fn's Layout is the working copy; afterwards the
// working copy is written to the top-level keys, and the whole of it to layouts[id] when autosave is on.
// For another id, layouts[id] is changed. ensure makes the id and its entry when the state has none
// (Unnamed, layoutId set); without ensure, a state without layouts gets only the top-level keys written.
// It returns the id written.
func Edit(st *state.State, id string, ensure bool, now time.Time, fn func(l *state.Layout)) string
// SwitchTo makes id the open layout in one change of st: the working copy goes into layouts[old] when
// autosave is on, the top-level keys are set from layouts[id], and layoutId is id.
func SwitchTo(st *state.State, id string, now time.Time)
// NewID is a layout id of eight letters and digits, as TradingView's are ([A]).
func NewID(now time.Time, seq int) string
// NewPane is the pane a grid adds after from, the active chart's (decision 4).
func NewPane(from state.Pane) state.Pane
```

The grids (P until [L]; ours where TradingView's has no id): `1`; `2v` two columns, `2h` two rows (the browser's meaning); `3` a column of two-thirds and a column of two rows (the browser's `2fr 1fr` with the first spanning both rows); `3v` three columns; `3h` three rows; `3t` one row on top, two below; `4` two by two; `4v` four columns; `4h` four rows; `4l` one column and three rows beside it; `5c` two on top and three below; `5s` one column and four in two by two beside it; `7` three on top and four below; `6` three by two (the browser's); `6c` two by three; `8` four by two (the browser's); `8c` two by four; `9` three by three; `10` five by two; `12` four by three; `14` seven by two; `16` four by four (the browser's). L12's first step replaces this list with [L]'s, keeping the browser's eight.

- [ ] **Step 1: Read [L]** and write the catalogue in its order, with an icon description per grid for Task L18.
- [ ] **Step 2: Write the failing tests:** `TestTheBrowsersEightAreItsGrids` (for `1, 2v, 2h, 3, 4, 6, 8, 16` the rects at 1000 × 600, gap 0, equal `web/js/app.js`'s CSS grid by its columns, rows and the `3` span); `TestEveryGridHasItsCount`; `TestOfAnUnknownId` (`"5x"` is a 5-chart grid, `"zz"` is `1`, both `known` false); `TestRectsTileTheBoxWithGaps` (no overlap, the gaps exactly `gap`, every rect inside); `TestDragKeepsTheMinimum`; `TestDividersAreTheGaps`; `TestSplitsThatDontFitAreIgnored`; `TestOpenOfAStateWithoutLayouts` (ID "", Name Unnamed, Grid from `layout`, the browser's sync keys); `TestOpenOfAnotherLayoutIsItsEntry`; `TestALayoutIdThatNamesNothingIsTheWorkingCopy`; `TestPanesBeyondTheGridAreKept` (a `4` grid and six panes: `OpenOf` has six, the shell shows four, an `Edit` writes six); `TestEditWithoutEnsureWritesOnlyTheWorkingCopy` (a state without layouts: after a symbol change, no `layouts`, no `layoutId`); `TestEditWithEnsureMakesTheEntry`; `TestAnEditCopiesTheBrowsersChangeIntoTheSavedCopy`; `TestAutosaveOffLeavesTheSavedCopy` (and `Unsaved` is true after); `TestSwitchToSavesAndLoads` (A open with changes, switch to B: `layouts.A` has them, the top-level keys are B's, `layoutId` B, all in one call); `TestSyncMirrors` (`Sync.Symbol` and `Crosshair` of the open layout are also `settings.syncSymbol` and `syncCrosshair`); `TestNewIDIsEightLettersAndDigits`; `TestNewPaneTakesSymbolAndInterval`; `web/test/layouts.test.mjs`: `a new grid id shows its count`, `an unknown id shows one chart`.
- [ ] **Step 3: Run** `go test ./internal/desktop/layouts/` and `node --test web/test/layouts.test.mjs`. Expected: FAIL.
- [ ] **Step 4: Implement.**
- [ ] **Step 5: Run** `go test ./internal/desktop/layouts/ ./internal/state/...`, `node --test web/test/`, `build/wasm-imports.sh`. Expected: PASS, the script silent.
- [ ] **Step 6: Commit** `git commit -m "Layouts: TradingView's grids and the rules for the open layout"`

---

### Task L12a: The README

**Files:**
- Modify: `README.md` ("Your data"; the browser version's section)

- [ ] **Step 1: Write** in "Your data" that `state.json` also keeps named layouts and templates, which the browser version keeps without showing, and that a layout of more charts than the browser's grids opens there in its nearest grid.
- [ ] **Step 2: Check** that `./start.sh` with a `state.json` holding `layouts` and a `5c` grid opens the browser version on five charts and saves without dropping `layouts`.
- [ ] **Step 3: Commit** `git commit -m "README: layouts and templates in the saved state"`

## Self-review notes

- **Checked in the code:** `state.Ordered` (`Keys`, `Get`, `Set`, `Delete`, `Rename`, `Move`, `Clone`); the codecs (`optional`, `array`, `raw`, `recordCodec`, `orderedCodec`, `listCodec`); on `web/stage-1c`, `Parts` returns `(keys, drawings, err)`, `mergeDrawings` and `remote.Store.begin`'s `changes(s.sent.drawings, s.now.drawings)`; `web/js/persist.js` `snapshot` splits only `drawings`, so the browser sends `layouts` only if it changed it, which it never does.
- **Left open on purpose:** the grids' list and their ids beyond the browser's eight ([L], Step 1 of L12).
