# Stage 3, PR 3: Layouts, Their Mirror, and Templates in the Saved State Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Give `state.json` named layouts that are the only source of their charts, each with its own working copy, a top-level mirror that the store derives for today's browser version, a guard that keeps a stale browser from writing one layout's charts into another, merging by layout id on the server and in the page's store; and per-layout sync, splitter positions, the saved replay, layout and chart drawings, compare options, pane heights, per-chart looks, sync groups, indicator line styles and the three kinds of template. And give the app the catalogue of grids and the rules for reading and writing a layout.

**Architecture:** `internal/state` types the new keys with the package's rules (unknown keys in `Extra`, absent stays absent). `layouts` is an object by id, merged by id wherever `drawings` is merged by symbol. After every `Update` and `Patch`, `state.Store` derives the top-level `layout`, `panes`, `active`, `settings.syncSymbol` and `settings.syncCrosshair` from the open layout's working copy (decision 1). A PATCH of those keys names the layout its sender loaded, in a header, and lands in that layout; without the header, on a state with `layouts`, it is refused. The page's store learns `layouts` by id in every place it knows `drawings` by symbol, and never sends the mirror. `internal/desktop/layouts` holds no Gio: the grids, and the reading (`OpenOf`) and writing (`Edit`, `SetOpen`, `Save`, `Ensure`) of one layout by id.

**Tech Stack:** Go 1.27.1, node 22 (`web/test`).

**Spec:** overview decisions 1, 3, 4, 5, 11, 12, 13 and 23, H1 to H5; Review Focus 1 and 2; the review of 2026-12-09, C1 and I5; desktop design "`internal/state`" (unknown fields survive, absent stays absent, the round-trip test) and "Who writes the data folder"; stage 1c's `State.Parts`, `Settle`, `Merge`, `Store.Patch`, `mergeDrawings`, `remote.Store.begin` and `remote/store.go` (`parts`, `part`, `changedKeys`, `settled`, `partsOf`, `restored`, `take`, `olderOfTwo`), `server/events.go`; `web/js/app.js` (`LAYOUTS`, `setLayout`, `listenAlerts`: the browser hears only alerts and never reloads the state), `web/js/persist.js`, `web/js/api.js`.

## Global Constraints

The overview's apply. For this PR:

- Branch `app/stage-3-3-model`, cut from `main` once stage 1c and stage 2's PR 1 have merged.
- `internal/desktop/layouts` imports `internal/state`, the standard library (`crypto/rand` included) and nothing from `gioui.org`; it is added to `build/wasm-imports.sh`'s list and to CI's no-Gio check.
- The round-trip fixtures of `internal/state` (`browser-full.json` and the rest) still round-trip byte for byte in meaning, and a fixture with every new key at every level, plus an unknown key beside each, round-trips too.
- A state without `layouts` behaves exactly as before for every writer: the mirror isn't derived, a PATCH is merged as today.
- A PATCH without `layouts` and without the mirror keys is merged exactly as before; one with `layouts` replaces the ids it names and removes those that are `null`.
- `web/js` changes by the grid counts, the layout header on its PATCH, and the message for a refused save.

## Review Focus

- **Two layouts patched at once** (overview, 1). Expected: a patch from the page with `layouts.A` and one from the desktop with `layouts.B` leave both. Task L11 `TestTwoLayoutsPatchedAtOnceKeepBoth`.
- **A stale browser after a switch** (overview, 1; the review's C1). Today's browser loads on A, the desktop opens B, the browser PATCHes `panes`. Expected: A's working copy has the browser's panes, B is untouched, the mirror is B's. The same browser with an older script that sends no header gets a 409 and its message. Task L11 `TestAStaleBrowserAfterASwitchDoesntTouchTheOtherLayout`, `TestAHeaderlessPanesPatchIsRefusedOnceLayoutsExist`.
- **The page's unsent edit and another writer's** (the review's I5). The page edits `layouts.A` and hasn't sent it when an event says `layouts.B` changed. Expected: the refetch asks for B alone and A's unsent edit is sent. Task L11 `TestARemoteEditOfBKeepsThePagesUnsentA`.
- **An odd state** (overview, 2). Task L10 `TestOddLayoutsRead`, Task L12 `TestPanesBeyondTheGridAreKept`, `TestALayoutIdThatNamesNothingOpensTheFirst`.

---

### Task L10: The new keys in `internal/state`

**Files:**
- Create: `internal/state/layouts.go`, `internal/state/templates.go`, `internal/state/testdata/layouts.json`, `internal/state/testdata/layouts-unknown.json`
- Modify: `internal/state/state.go` (`State`, `Pane`, `Indicator`, `Settings`, their `fields` and `clone`), `internal/state/state_test.go`, `web/test/persist.test.mjs` (the fixture goes through the browser's saver untouched)

**Interfaces:**
- Produces:

```go
// State gains:
LayoutID           *string                     // "layoutId": the layout last opened, loaded or created
Layouts            *Ordered[Layout]            // "layouts", by id
IndicatorTemplates *Ordered[IndicatorTemplate] // "indicatorTemplates", by id
DrawingTemplates   *Ordered[[]DrawingTemplate] // "drawingTemplates", by tool type
ChartTemplates     *Ordered[ChartTemplate]     // "chartTemplates", by id

// Layout is a chart layout: its saved copy, and its working copy in Draft while autosave is off and the
// two differ.
type Layout struct {
	Name     *string             // "name"
	Grid     *string             // "layout": TradingView's grid id (measured, section 31.2); the top-level key keeps the browser's (decision 3)
	Panes    []Pane              // "panes"
	Active   *int                // "active"
	Sync     *Sync               // "sync"
	Splits   []float64           // "splits": the grid's weights, depth first (layouts.Grid)
	Drawings *Ordered[[]Drawing] // "drawings": the drawings synced in this layout, by symbol (H1)
	Replay   *ReplayState        // "replay" (H2)
	Draft    *Layout             // "draft": its Grid, Panes, Active, Sync, Splits and Drawings are the working copy
	Updated  *float64            // "updated": ms since 1970 of the last write of the saved copy
	Opened   *float64            // "opened": ms since 1970 of the last time it was opened
	Extra    map[string]json.RawMessage
}
type Sync struct {
	Symbol, Interval, Crosshair, Time, DateRange *bool // "symbol", "interval", "crosshair", "time", "dateRange"; absent Crosshair is on (measured, section 31.3)
	Extra                                         map[string]json.RawMessage
}
// ReplayState is a layout's replay as it was left (H2, H3).
type ReplayState struct {
	At      *float64 // "at": the moment, UTC seconds
	Step    *string  // "step": the chosen update interval, absent for Auto
	Mode    *string  // "mode": "one" or "all"
	Chart   *int     // "chart": the pane that replays alone in "one" mode; in "all", the pane the replay was started on, which does not lead the steps (from TradingView's help pages, section 33.8)
	Playing *bool    // "playing": it comes back paused all the same
	Extra   map[string]json.RawMessage
}

// Pane gains:
CompareOpts *Ordered[CompareOpt] // "compareOpts", by symbol; the symbols stay in Compare
Heights     *PaneHeights         // "heights": each pane's share of the chart by the uid of the indicator that owns it (from stage 2's code)
Look        *Look                // "look": this chart's settings over settings.look (H4)
SyncGroup   *string              // "syncGroup": the chart's symbol and interval sync tag (H5)
Drawings    []Drawing            // "drawings": the drawings of this chart alone, sync off (H1)

// PaneHeights is a chart's pane heights as stage 2's chart keeps them (`paneW` by `paneWOwn`, from stage 2's
// code): by owner, not by place, so a height stays with its indicator through a symbol change, a hidden or
// shown indicator, and another indicator added or removed. The app writes the object form only.
type PaneHeights struct {
	ByOwner *Ordered[float64] // the object form: the price pane under "", each indicator pane under its uid
	List    []float64         // a positional list (the price pane's first), read and kept as found, never written
}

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

// Look gains (L30 writes it):
SymbolLabels *bool // "symbolLabels": the price scale's labels carry the series' symbol name; absent is off (measured, section 31.5)
// Look gains, in panes[i].look only (L35 writes it; from stage 2's code, whose zone is settings.utc):
UTC *bool // "utc": this chart's time zone, UTC or local, when it differs from settings.utc (H4)

// Settings gains:
Autosave     *bool   // "autosave", on when absent
DrawingsSync *string // "drawingsSync": "off", "layout" or "global", the mode of new drawings (H1)

type IndicatorTemplate struct {
	Name       *string     // "name"
	Indicators []Indicator // "indicators"
	Symbol, TF *string     // "symbol", "tf": present only when the template remembers them
	Extra      map[string]json.RawMessage
}
type DrawingTemplate struct {
	ID    *string // "id": what the template is applied and deleted by
	Name  *string // "name"
	Color *string // "color"
	Style *Style  // "style", schema v2's
	Extra map[string]json.RawMessage // what a tool keeps beside color and style, as it was
}
type ChartTemplate struct {
	Name  *string         // "name"
	Look  json.RawMessage // "look": a copy of a chart's look
	Extra map[string]json.RawMessage
}
```

Pane heights, from stage 2's code: the chart keeps each pane's share in memory for the window's life, keyed by the uid of the indicator that owns the pane ("" for the price pane), and a height change is an undo entry (a `ScaleState`). A layout saves the same thing, `heights` by owner. Today's browser version saves no heights (it sets every indicator pane's stretch to 0.28 in `web/js/chart.js`); `List` is for a positional list should a file have one, and L42 translates it by place against the chart's pane owners when the chart first lays out, then writes the object form. Today's browser version doesn't read `heights` and keeps the key when it saves a pane, as it keeps stage 2's `scale` and `inverted`; a uid it removed stays in `heights` and the app passes over it. A chart's zone in `panes[i].look.utc` works the same way for it: it reads only `settings.utc`.

- [ ] **Step 1: Write the failing tests:** `TestLayoutsRoundTrip` (`layouts.json`: two layouts, one with every field and a draft, one with only a name; `SameJSON` after `Parse` and `Marshal`); `TestUnknownKeysAtEveryNewLevel` (`layouts-unknown.json`: an unknown key in a layout, its draft, its sync, its replay, a pane's `compareOpts` entry and `look`, an indicator's `styles` entry, each template); `TestOddLayoutsRead` (`layout: 5`, `layouts: []`, `layoutId: 7`, a layout whose `panes` is a string, `splits: "x"`, `draft: 3`: each lands in `Extra` and is written back as it was, the field nil); `TestAbsentStaysAbsent` (`{}` and `browser-full.json` gain no key); `TestCloneSharesNothing` (a change to the clone's layout, draft, compare option, pane look, pane heights and template leaves the original's JSON as it was); `TestPaneHeightsByOwnerRoundTrip` (`"heights": {"": 1, "r1": 0.4}` reads into `ByOwner` and is written back the same; from stage 2's code); `TestAPositionalHeightsListIsKept` (`"heights": [1, 0.28]` reads into `List` and is written back as it was); `TestAChartsZoneRoundTrips` (`panes[0].look.utc` beside `settings.utc`); `persist.test.mjs`: `the browser's saver sends nothing for layouts it didn't change`, `the browser's saver keeps a pane's heights and look.utc` (it doesn't read them, as it keeps stage 2's `scale` and `inverted`).
- [ ] **Step 2: Run** `go test ./internal/state/ -run 'Layouts|UnknownKeys|OddLayouts|Absent|Clone|PaneHeights|PositionalHeights|ChartsZone'` and `node --test web/test/persist.test.mjs`. Expected: FAIL.
- [ ] **Step 3: Implement.**
- [ ] **Step 4: Run** `go test ./internal/state/...` and `node --test web/test/`. Expected: PASS.
- [ ] **Step 5: Commit** `git commit -m "State: named layouts with their working copies, sync, replay, drawings, compare options, looks and templates"`

---

### Task L11: Layouts by id, the derived mirror, and the stale browser's guard

**Files:**
- Create: `internal/state/mirror.go`, `mirror_test.go`
- Modify: `internal/state/state.go` (`Parts`, `Settle`, `Merge`), `internal/state/store.go` (`Store.Update` and `Store.Patch` derive the mirror; `mergeDrawings` becomes `mergeByKey`; `PatchFrom`), `internal/state/remote/store.go` (`parts`, `part`, `changedKeys`, `settled`, `partsOf`, `restored`, `take`, `olderOfTwo` learn `layouts` by id; the mirror keys aren't sent), `internal/state/remote/saver.go` (`begin`), `internal/server/routes_state.go` (the header, the 409, `ids=` on `GET /api/state`), `internal/server/events.go` (the changed ids in the state event), their tests, `web/js/persist.js` and `web/js/api.js` (the header; a 409's message), `web/test/persist.test.mjs`, `docs/api.md`

**Interfaces:**
- Consumes: stage 1c's `Parts`, `Settle`, `Merge`, `Store.Patch`, `mergeDrawings`, `remote.Store`'s keyed parts, `state.Join`, the server's state event.
- Produces:

```go
// keyedKeys are the top-level keys whose objects are merged member by member: "drawings" by symbol,
// "layouts" by id.
var keyedKeys = []string{"drawings", "layouts"}
func (s *State) Parts() (keys map[string]json.RawMessage, keyed map[string]map[string]json.RawMessage, err error)
func (s *State) Settle() (keys map[string]json.RawMessage, keyed map[string]map[string]json.RawMessage, err error)
func mergeByKey(stored, sent json.RawMessage) json.RawMessage

// mirrorKeys are the top-level keys derived from the open layout: "layout", "panes", "active".
// DeriveMirror sets them, and settings.syncSymbol and syncCrosshair, from layouts[layoutId]'s working copy
// (its Draft when there is one): the grid through BrowserGrid, syncCrosshair true when the layout's sync
// doesn't say. A state without layouts, or whose layoutId names none, is left as it is.
func DeriveMirror(s *State)

// BrowserGrid is the id today's browser version has for TradingView's grid id: s is 1, 2h (two columns) is
// 2v, 2v (two rows) is 2h, 3s is 3, 16c4 is 16; 4, 6, 8 and every other id are themselves (measured,
// section 31.2; decision 3).
func BrowserGrid(id string) string
// GridOfBrowser is the reverse, for a state without layouts and for the browser's PATCH of layout. The
// browser's 3 is 3s with its columns 2 : 1, as the browser draws it; splits is nil for the others.
func GridOfBrowser(b string) (grid string, splits []float64)

// ErrStaleLayout is PatchFrom's answer to a PATCH of the mirror keys that can't be put in a layout.
var ErrStaleLayout = errors.New("the layout was opened elsewhere; reload to go on")
// PatchFrom is Patch from a writer that loaded layout (the X-TradeCraft-Layout header; "" for none).
// On a state with layouts, a patch with mirror keys and without "layouts" is applied to that layout's
// working copy (its layout through GridOfBrowser), settings' syncSymbol and syncCrosshair to its sync, and the mirror derived again; with no
// layout, or one the state doesn't have, it is ErrStaleLayout and nothing is applied. On a state without
// layouts it is Patch.
func (s *Store) PatchFrom(origin, layout string, patch map[string]json.RawMessage) error

// Change gains IDs: for a keyed key, the members that changed ("layouts": ["A"]).
```

The server's `PATCH /api/state` reads `X-TradeCraft-Layout` and answers `ErrStaleLayout` with 409 and `{"error": "...", "staleLayout": true}`. Its state event carries `ids` beside `keys`, and `GET /api/state?keys=layouts&ids=A,B` answers only those members. Today's browser version sends the header with the `layoutId` it loaded, when it loaded one, and on a 409 stops retrying and shows, in our words, that the layout was opened elsewhere and the page must be reloaded. The page's store sends `layouts` by id and never `layout`, `panes` or `active` once the state has `layouts`; after its own update it runs `DeriveMirror` so that its `View` agrees with the server's.

- [ ] **Step 1: Write the failing tests:** `state`: `TestPartsSplitsLayoutsById`, `TestMergeLayoutsById` (a patch with A replaces A and keeps B; `{"layouts": {"A": null}}` removes A), `TestDeriveMirrorFromTheWorkingCopy` (with a draft, the draft's panes), `TestDeriveMirrorLeavesAStateWithoutLayouts`; `store`: `TestTheMirrorIsDerivedInTheSameUpdate` (one subscription call whose `Keys` has `layouts` and `panes`), `TestTwoLayoutsPatchedAtOnceKeepBoth`, `TestAPatchOfAnotherLayoutLeavesTheMirror`, `TestAStaleBrowserAfterASwitchDoesntTouchTheOtherLayout` (layoutId A; the desktop's update opens B; a `PatchFrom("browser", "A", {panes})`: `layouts.A`'s panes are the patch's, `layouts.B` unchanged byte for byte, the top-level `panes` are B's), `TestAHeaderlessPanesPatchIsRefusedOnceLayoutsExist` (`ErrStaleLayout`, the state unchanged), `TestAHeaderlessPatchWithoutLayoutsIsAsBefore`, `TestAPatchForALayoutThatIsGoneIsRefused`, `TestTheChangeNamesTheLayoutIds`, `TestTheBrowsersGridsTranslateBothWays` (the eight pairs of decision 3, and `3` to `3s` with splits 2 : 1), `TestOtherGridIdsPassThrough` (`5s`, `2-3-l`, `zz`), `TestTheMirrorWritesTheBrowsersGrid` (`layouts.A.layout` `2h` gives the top-level `layout` `2v`), `TestABrowserPatchOfTheGridIsTranslated` (`PatchFrom("browser", "A", {layout: "2h"})`: A's working copy has `2v`), `TestTheMirrorsCrosshairIsOnWhenAbsent` (a layout without `sync.crosshair`: `settings.syncCrosshair` true); `remote`: `TestTheSaverSendsOnlyTheChangedLayout`, `TestADeletedLayoutIsSentAsNull`, `TestAFailedLayoutPatchIsSentAgain` (as stage 1c's drawings case), `TestThePageSendsNoMirrorKeys`, `TestThePagesEditAfterASwitchElsewhereStaysInItsLayout` (the page on A; an event says `layoutId` changed to B; the page's next edit of A sends `layouts.A` alone), `TestARemoteEditOfBKeepsThePagesUnsentA`, `TestFetchAsksOnlyTheChangedLayouts` (the request's `ids=B`); `server`: `TestPatchMergesLayouts`, `TestAStalePatchIs409`, `TestTheEventCarriesIds`, `TestGetStateByIds`; node: `the browser names the layout it loaded`, `a 409 stops the retries and says to reload`; the existing drawings tests unchanged.
- [ ] **Step 2: Run** `go test ./internal/state/... ./internal/server/ -run 'Layouts|Mirror|TwoLayouts|Stale|Headerless|LayoutThatIsGone|ChangeNames|GridsTranslate|PassThrough|GridIsTranslated|Saver|Deleted|FailedLayout|SendsNoMirror|AfterASwitch|RemoteEditOfB|FetchAsks|PatchMerges|409|EventCarries|ByIds'` and `node --test web/test/persist.test.mjs`. Expected: FAIL.
- [ ] **Step 3: Implement,** and write in `docs/api.md` the header, the 409, `ids=` and that `layouts` is merged by id as `drawings` is by symbol, and that the mirror keys are derived.
- [ ] **Step 4: Run** `go test ./internal/state/... ./internal/server/... ./internal/webclient/...`, `go test -race ./internal/state/...`, `node --test web/test/` and `GOOS=js GOARCH=wasm go build ./cmd/tradecraft-web/`. Expected: PASS.
- [ ] **Step 5: Commit** `git commit -m "State: layouts by id, a mirror derived for the browser, and a stale browser kept out of other layouts"`

---

### Task L12: `internal/desktop/layouts`: grids and the open layout

**Files:**
- Create: `internal/desktop/layouts/grids.go`, `grids_test.go`, `open.go`, `open_test.go`, `ids.go`
- Modify: `build/wasm-imports.sh`, `.github/workflows/desktop.yml` (the no-Gio check), `web/js/app.js` (`LAYOUTS` gains the chart count of every TradingView id the mirror can carry beside the browser's eight, the 47 that `BrowserGrid` leaves as they are; `setLayout` puts an id's charts in the nearest of its eight grids that holds that many), `web/test/layouts.test.mjs` (new)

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
	ID      string // TradingView's id (measured, section 31.2)
	Count   int
	Picture string // the menu's icon; 6v, 8v, 9v and 10v share one, 7h, 8h, 9h, 10h and 12h one, 14c7 and 16c8 one
	Root    Node
}
// Grids is TradingView's 55 grids in its menu's order, with its ids (measured, section 31.2).
var Grids []Grid
// Of is the grid with id; an id it doesn't know is the first grid of its chart count when it starts with
// one ("5x" is 1-4, the first grid of five), else "s". known is false then. The browser's ids come through
// state.GridOfBrowser first.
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

// A layout as the shell shows it.
const Unnamed = "Unnamed"
type Open struct {
	ID       string     // "" for a state without layouts, until Ensure
	Name     string     // Unnamed when none
	Grid     string
	Panes    []state.Pane
	Active   int        // in range of Panes, or 0
	Sync     SyncFlags
	Splits   []float64
	Replay   *state.ReplayState
	Autosave bool
	Unsaved  bool       // it has a draft
}
// SyncFlags is the layout's sync, Crosshair on when its sync doesn't say (measured, section 31.3).
type SyncFlags struct{ Symbol, Interval, Crosshair, Time, DateRange bool }
// OpenOf is layout id's working copy (its draft, or the entry). id "" is the state's layoutId; a layoutId
// that names no layout is the first by Opened; a state without layouts is one Unnamed layout read from the
// top-level keys (its layout through state.GridOfBrowser) and the browser's sync settings, with ID "".
func OpenOf(st *state.State, id string) Open
// Ensure makes the Unnamed layout of a state without layouts, from the top-level keys, sets layoutId to it
// and returns its id; on a state with layouts it returns layoutId.
func Ensure(st *state.State, now time.Time) string
// Edit changes layout id's working copy through fn: the entry itself when autosave is on (Updated is now, a
// draft is dropped), else its draft, made from the entry when there is none. id "" is Ensure's. It
// returns the id written. The store derives the mirror after.
func Edit(st *state.State, id string, now time.Time, fn func(l *state.Layout)) string
// SetOpen makes id the open layout: layoutId and its Opened. Only opening, loading, creating and deleting
// call it, never a focus.
func SetOpen(st *state.State, id string, now time.Time)
// Save copies id's draft into its entry and drops the draft; Discard drops it.
func Save(st *state.State, id string, now time.Time)
func Discard(st *state.State, id string)
// NewID is eight letters and digits from crypto/rand, drawn again while taken says the id is in use.
func NewID(taken func(id string) bool) string
// NewPane is the pane a grid adds: from's symbol and interval (decision 4; still (P), section 33.2),
// and a copy of first's indicators and strategies (a strategy is a study in that list), without first's
// chart settings: first's Look, Compare, Drawings, Heights and SyncGroup are not taken (from
// TradingView's help pages, section 33.2). first may be the zero Pane when the layout has no panes yet.
func NewPane(first, from state.Pane) state.Pane
```

The grids, measured, section 31.2: TradingView's 55, in its menu's order and with its ids, a row per chart count (no 11, 13 or 15). `Picture` names the icon: three groups of grids share one, so there are 47.

| Charts | Grids (id: charts, and the picture where it differs) |
|---|---|
| 1 | `s`: one |
| 2 | `2h`: two columns · `2v`: two rows |
| 3 | `3h`: three columns · `3v`: three rows · `3s`: a column left, two rows right · `3r`: two rows left, a column right · `2-1`: two on top, one below · `1-2`: one on top, two below |
| 4 | `4`: two by two · `4v`: four rows · `4h`: four columns · `4s`: a column left, three rows right · `4s-l`: three rows left, a column right · `1-3` · `3-1` · `2-2-l`: two columns left, two rows right · `2-2-r`: two rows left, two columns right · `2-2`: two side by side in the top half, two full-width rows under them |
| 5 | `1-4` · `5h`: five columns · `5v`: five rows · `5s`: a column left, four rows right · `5s-l`: the mirror of `5s` · `2-3` · `3-2` · `4-1` · `2-3-l`: two columns left, three rows right · `2-3-r`: its mirror |
| 6 | `6`: three columns by two rows · `6h`: six columns · `6v`: six rows (picture: five rows) · `6c`: two columns by three rows · `2-4` · `4-2` |
| 7 | `4-3` · `7h`: seven columns (picture: six columns) · `7s`: a column left, six rows right (picture: five rows right) |
| 8 | `8`: four by two · `8c`: two by four · `8h`: eight columns (six-column picture) · `8v`: eight rows (five-row picture) |
| 9 | `9s`: three by three · `5-4` · `9h` (six-column picture) · `9v` (five-row picture) |
| 10 | `10c5`: five by two · `10h` (six-column picture) · `10v` (five-row picture) |
| 12 | `12c6`: six by two · `12c4`: three columns by four rows · `12h` (six-column picture) |
| 14 | `14c7`: seven by two (picture: six by two) |
| 16 | `16c8`: eight by two (picture: six by two) · `16c4`: four by four |

`a-b` is a row of a charts over a row of b; `-l` and `-r` say which side the columns are on. The pictures' cells are section 31.2's; a split the picture doesn't show is equal. Today's browser version reads these ids only through the mirror (decision 3): its `1`, `2v`, `2h`, `3`, `4`, `6`, `8` and `16` are `s`, `2h`, `2v`, `3s` (columns 2 : 1), `4`, `6`, `8` and `16c4` here.

- [ ] **Step 1: Write the catalogue** from the table above, each grid's tree from its cells in section 31.2, and each `Picture` with the cells L18 draws.
- [ ] **Step 2: Write the failing tests:** `TestTheCatalogueIsTradingViews` (55 grids, ids in section 31.2's order, counts 1 to 10, 12, 14 and 16); `TestFortySevenPictures` (the distinct `Picture`s; the three shared groups); `TestTheBrowsersEightReadAsTheirGrids` (for the browser's `1, 2v, 2h, 3, 4, 6, 8, 16` through `state.GridOfBrowser`: the rects at 1000 × 600, gap 0, equal `web/js/app.js`'s CSS grid by its columns, rows and the `3` span); `TestEveryGridHasItsCount`; `TestOfAnUnknownId` (`"5x"` is a 5-chart grid, `"zz"` is `s`, both `known` false); `TestRectsTileTheBoxWithGaps` (no overlap, the gaps exactly `gap`, every rect inside); `TestDragKeepsTheMinimum`; `TestDividersAreTheGaps`; `TestSplitsThatDontFitAreIgnored`; `TestOpenOfAStateWithoutLayouts` (ID "", Name Unnamed, Grid from `layout` through `GridOfBrowser`: `2v` opens as `2h`, two columns; the browser's sync keys); `TestCrosshairSyncIsOnWhenAbsent` (a layout without `sync`: `Crosshair` true, the other four false; a state without layouts and with `settings.syncCrosshair: false`: false); `TestOpenOfAnotherLayoutIsItsEntry`; `TestOpenOfReadsTheDraft`; `TestALayoutIdThatNamesNothingOpensTheFirst`; `TestPanesBeyondTheGridAreKept` (a `4` grid and six panes: `OpenOf` has six, the shell shows four, an `Edit` keeps six); `TestTheFirstEditMigrates` (a state without layouts: the edit writes `layouts` with one Unnamed entry holding the top-level charts, and `layoutId`); `TestEditWithAutosaveWritesTheEntry`; `TestEditWithoutAutosaveWritesTheDraft` (the entry unchanged; `Unsaved`); `TestEachLayoutKeepsItsOwnDraft` (drafts of A and B side by side); `TestSaveAndDiscard`; `TestSetOpenOnlyMovesLayoutId` (no panes copied anywhere); `TestEditOfANotOpenLayoutLeavesLayoutId`; `TestNewIDAvoidsTakenIds` (a `taken` that refuses the first three draws); `TestNewPaneTakesActivesSymbolAndIntervalAndFirstsIndicators` (from's symbol and interval; a copy of first's indicators, a strategy study among them; first's Look, compare, drawings, heights and syncGroup not taken; editing the copy's indicator leaves first's unchanged); `web/test/layouts.test.mjs`: `a TradingView grid id shows its count` (`2-3-l` is five charts, `16c8` sixteen), `an unknown id shows one chart`.
- [ ] **Step 3: Run** `go test ./internal/desktop/layouts/` and `node --test web/test/layouts.test.mjs`. Expected: FAIL.
- [ ] **Step 4: Implement.**
- [ ] **Step 5: Run** `go test ./internal/desktop/layouts/ ./internal/state/...`, `node --test web/test/`, `build/wasm-imports.sh`. Expected: PASS, the script silent.
- [ ] **Step 6: Commit** `git commit -m "Layouts: TradingView's grids and the rules for the open layout"`

---

### Task L12a: The README

**Files:**
- Modify: `README.md` ("Your data"; the browser version's section)

- [ ] **Step 1: Write** in "Your data" that `state.json` also keeps named layouts and templates, which the browser version keeps without showing; that the browser version shows the layout last opened, in its nearest grid, with the global drawings and the shared look; and that a browser tab left open while a layout is opened elsewhere must be reloaded before it can save.
- [ ] **Step 2: Check** that `./start.sh` with a `state.json` holding `layouts` and a `2-3` grid opens the browser version on five charts and saves without dropping `layouts`, and that a layout on `2h` opens it on its `2v`, two columns.
- [ ] **Step 3: Commit** `git commit -m "README: layouts and templates in the saved state"`

## Self-review notes

- **Checked in the code (and by the review):** today's browser listens to `/api/events` for `alert` only and never reloads the state while open (`web/js/app.js` `listenAlerts`), and on any edit PATCHes its whole `panes`, `active` and `layout` (`collectPanes`, `persist.js` `changedKeys`): hence the header and the 409. `state.Ordered` (`Keys`, `Get`, `Set`, `Delete`, `Rename`, `Move`, `Clone`); the codecs (`optional`, `array`, `raw`, `recordCodec`, `orderedCodec`, `listCodec`); on `web/stage-1c`, `Parts` returns `(keys, drawings, err)`, `mergeDrawings` and `remote.Store.begin`'s `changes(s.sent.drawings, s.now.drawings)`; `web/js/persist.js` `snapshot` splits only `drawings`, so the browser sends `layouts` only if it changed it, which it never does.
- **Settled by section 31.2:** the grids' list, their ids and meanings (TradingView's), and the translation of the browser's eight (decision 3).
