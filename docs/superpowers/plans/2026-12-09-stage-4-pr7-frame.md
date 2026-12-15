# Stage 4, PR 7: The Frame Every Panel Stands On Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Give the shell, the chart and both binaries everything stage 4's three tracks need so that each adds its panels in files of its own: the rail's pages and the bottom panel, registries for menus, Settings sections and the Indicators dialog's sources, four chart layers, pages that open in a tab or at an address, notifications and sounds, the `Config` fields and data interfaces, the wiring of both binaries, the typed state keys, and the missing-data view. Nothing new is visible yet: each rail button, tab and menu row appears with the pull request that gives it content.

**Architecture:** Registries are package-level tables that a file appends to from an `init` function, each entry with an `order` taken from TradingView's measured order, so two tracks never edit one list. The bottom panel is a host under the chart and bottom bar with registered tabs, closed until a tab is opened (decision 3). `internal/desktop/pages` defines a `Page` (a kit widget with a title and an address) and a registry by address prefix; the desktop's tab strip (stage 3's L45) hosts a page in a tab, and the web's address router (stage 3's L41) shows one. The chart gets four layers, each a field with an empty type whose file the tracks fill. `Notifier` is an interface in the shell; `internal/desktop/notify` and `cmd/tradecraft-web/notify.go` implement it, with sounds from `internal/desktop/sounds`.

**Tech Stack:** Go 1.27.1, `gioui.org v0.10.3`, the kit, stage 3's slots, `addHeaderItem`, `addBinding`, tab strip and address router; `golang.org/x/sys/windows` (already in `go.mod`) for `PlaySoundW`; `godbus` (already in `go.mod`) for Linux notifications.

**Spec:** overview "Order" (what this PR sets up), decisions 2, 3, 9, 10; measurements 6.3 (the rail), 9 ("Bottom panel tabs: none"), 10 (menus), 13 (regions), 14 (messages), 23 (the Settings dialog's sections); desktop design "Notifications"; data design "Missing data never shows as an empty panel".

> **Refreshed 2026-12-15** against `main` at `eb48466e` (stage 3 PRs 1 to 8, 10 and 11 merged) and PR 1's branch at `d2b39df5`. What changed:
>
> - The desktop runs one shell per tab on one state, one `SharedPrefs` and one hub. Panels are the shell's; engines and notifications are the process's. T25, T26 and T29 say what that means for each.
> - `addHeaderItem` and `addBinding` are methods of a shell, called from the `init…` functions that `New` lists. T26 adds `addShellInit`, so that a track adds its button and keys without editing `shell.go`.
> - `Config.OpenURL` is there already and isn't added again.
> - The chart menu's and the + button's menus are both in `internal/desktop/shell/chartmenu.go`. The watchlist's row menu and the legend's study menu don't exist, so this PR makes them, unseen until a row is registered.
> - The header has no group right of Settings, where Trade and the snapshot go: T26 adds it once for PRs 9 and 11.
> - Replay has no step hook on `main`. T26 says where a step lands in `shell/replay.go` and what a hook is given.
> - A study's run is off the interface thread and per slot; T26's `studyKind` says what `Run` may touch, and that its bars are cut in a replay.
> - Tabs live in `cmd/tradecraft-desktop` (`deskTab`, `deskWindow`), not in `internal/desktop/tabs`, which only draws the strip. T27's files and tests moved accordingly. The page's `keepHistory` swallows `popstate`, which the Back button needs.
> - The legend's title row is in `legend.go` and recorded under a key; trade marks, events and values stop at a replay's cut, and values cover compares.
> - `godbus` is a direct dependency already (stage 3's PR 2).
>
> **Ruled by the orchestrator, 2026-12-15:** this PR waits for stage 3's PRs 9 (templates, which changes `settings.go`, `chartmenu.go` and the legend's menu) and 12. It also waits for TM2's row on where TradingView's Trading panel is, because decision 3 puts that tab in this PR's bottom panel. Decision 9 stays: closing the last window on Windows and Linux quits the app, as `windowClosed` does on `main`, and alerts and fills stop with it; TM3 still confirms what TradingView Desktop does.

## Global Constraints

The overview's apply. For this PR:

- Branch `app/stage-4-7-frame`, cut from `main` once stage 3's PRs 9 and 12 and PR 6 have merged: its interfaces carry `market` (PR 5) and `paper` (PR 6) types, and T26 adds `market.PairedBrowser` to PR 5's package.
- **Nothing visible changes** but what a test below names: every existing golden image is the same, byte for byte. A rail button is shown only once its page has content (unbuilt tools aren't shown); the registries hold entries without showing them until a track registers a page.
- `internal/desktop/notify`, `internal/desktop/sounds` and the binaries' wiring files are never imported by the shell; the shell sees only `Notifier`, for its sound list and the dialogs' preview.
- **One notification per event, at process level** (overview decision 9): the desktop process notifies and plays the sound from the engines' events, whether or not a window is open; shells show toasts only.
- **A shell is a tab.** Package-level registries are filled once and read by every shell, so an entry holds no state of its own: what a panel remembers while it is open is a field of the `Shell` (a page, a tab of the bottom panel) or of the `slot` (what belongs to one chart). What a panel writes of a chart goes through `layouts.Edit` on `s.layoutID` with `s.boundOrDropped` on the id it returns, as `activate` in `grid.go` does, never through the open layout (`state.LayoutID`), which another tab may have moved.
- **A hidden tab does nothing.** While `s.Hidden()` a shell's panels ask for no data and no frame, as its watchlist doesn't (`hidden.go`); shown again, an open panel refreshes.
- An open panel that updates rebuilds no chart body (`TestAPanelUpdateRebuildsNoChart`).

## Review Focus

- **A narrow window with the bottom panel open.** Expected: the chart keeps at least 296 wide (section 6.3's rule) and at least 120 high; the panel gives way first and closes under that, as the side panel does. Task T25 `TestTheBottomPanelGivesWayToTheChart`.
- **Two registrations with one order or one id** from two tracks. Expected: a test fails at start naming both files. Task T26 `TestRegistriesRefuseDuplicates`.
- **A page's address typed by hand** (`/app/screener/` before the screener exists, `/app/symbols/NOPE/`): the page says it isn't there and offers the chart, as TradingView's 404. Task T27 `TestAnUnknownPageAddress`.
- **A sound while another plays, and a sound in a page before any click** (browsers block audio until a gesture). Expected: the newer one replaces it; the page queues the first sound until the next click and says so once. Task T29 `TestANewSoundReplacesTheOld`, `TestThePageWaitsForAGesture`.

---

### Task T25: The rail's pages and the bottom panel

**Files:**
- Create: `internal/desktop/shell/rail.go`, `rail_test.go`, `bottompanel.go`, `bottompanel_test.go`, `panel_perf_test.go`
- Modify: `internal/desktop/shell/side.go` (the rail's buttons from the registry; Watchlist registers itself), `layout.go` (`regionsOf` and `regions`: the bottom panel's rectangle between the bottom bar and the window's foot), `shell.go` (`Layout` passes its height to `regionsOf`), `hidden.go` (an open page or tab is told that the shell is hidden or shown), `prefs.go` (a `panels` object, read and written as `ChartsPrefs` is: `Prefs.Panels` with `SidePage`, `BottomH`, `BottomTab` and `Overlay`)

**Interfaces:**
- Consumes: stage 1b's rail and side panel (`side.go`: `initSide`, `updateSide`, `layoutRail`, `layoutSidePanel`), stage 3's slots and `regionsOf`, the replay toolbar's row (`placeReplayBar` takes it from the bottom of the charts' region, so it stays right under the charts, above the bottom bar and the panel).
- Produces:

```go
type railPage struct {
	ID, Name string // "alerts", "Alerts" (the tooltip, measured, section 6.3)
	Order    int    // section 6.3's: watchlist 10, alerts 20, objecttree 30, screeners 50, editor 70, calendars 80
	Icon     func(gtx layout.Context, c color.NRGBA)
	Menu     func(s *Shell) []kit.MenuItem // a button that opens a menu instead of a page
	Overlay  bool // opens in the overlay panel, not the side panel: Screeners, the editor, Calendars (measured, section 32.4)
	Layout   func(s *Shell, gtx layout.Context) layout.Dimensions
	Head     func(s *Shell, gtx layout.Context) layout.Dimensions // the page's head row, as the watchlist's
}
func addRailPage(p railPage)
func (s *Shell) openRailPage(id string)

type bottomTab struct {
	ID, Name string // "tester", "Strategy Tester"
	Order    int
	Shown    func(s *Shell) bool // a tab is in the strip while Shown says so (a strategy on the chart, a replay)
	Layout   func(s *Shell, gtx layout.Context) layout.Dimensions
}
func addBottomTab(t bottomTab)
func (s *Shell) openBottom(id string) // opens the panel on that tab
func (s *Shell) closeBottom()
```

The bottom panel (P until TM1/TM2): a strip of tabs 38 high in the bottom bar's look over a body; its top edge a 5 dp strip with `ns-resize` (the right panel's handle, section 6.3, turned); 300 dp high at first, at least 100; a collapse button at the strip's right; `BottomH` and `BottomTab` remembered per surface. The desktop's tabs share one `desktop.json`: a shell reads the panel preferences when it is made, as it reads `SideOpen`, and writes them when its user changes them, so a new tab opens as the last change left it and an open tab keeps its own. The panel acts on the active chart (`s.cur()`); `Shown` is asked within it.

The overlay panel (measured, section 32.4): an `Overlay` rail page opens over the right half of the window, the header and the rail included, surface #fff / #000 with section 32.4's shadow; its head has "Move overlay to split-view" (34 dp), the page's name, "Collapse panel" and Close. In split view the window's layout (rail included) takes the left half and the panel the right, with a 4 dp `ew-resize` edge; Collapse hides it and marks the rail's button, which reopens it as it was. On the desktop the window is the shell's area under the tab strip: the overlay never covers the strip or another tab. A maximized chart stays maximized in what the overlay leaves. `Overlay` keeps the page, the mode and the split. `TestTheOverlayPanelModes` (overlay, split, collapsed, closed) joins Step 1's tests.

- [ ] **Step 1: Write the failing tests:** `TestTheRailListsRegisteredPagesInOrder` (watchlist, then a test page at order 20); `TestARailMenuButtonOpensAMenu`; `TestOpeningAPageReplacesTheWatchlist`; `TestTheOpenPageIsRemembered`; `TestTheBottomPanelIsClosedAtFirst` (no rectangle; goldens unchanged); `TestOpenBottomShowsTheTab`; `TestATabShownOnlyWhenItSays`; `TestDraggingTheBottomEdge` (at least 100, remembered at the release); `TestTheBottomPanelGivesWayToTheChart`; `TestTwoTabsKeepTheirOwnPages` (two shells on one `SharedPrefs`: opening a page in one leaves the other's, and a third opens on the last one); `TestAHiddenTabsPanelAsksForNothing`; `TestThePanelUnderAReplay` (the toolbar's row, the bottom bar, then the panel; the chart keeps its least height); `TestAPanelUpdateRebuildsNoChart` (a test page that changes every frame for 60 frames: `Chart.BodyBuilds` unchanged).
- [ ] **Step 2: Run** `go test ./internal/desktop/shell/ -run 'RailLists|RailMenuButton|OpeningAPage|OpenPageIsRemembered|BottomPanel|OpenBottom|TabShownOnly|DraggingTheBottom|GivesWay|TwoTabsKeep|HiddenTabsPanel|PanelUnderAReplay|PanelUpdateRebuilds'`. Expected: FAIL.
- [ ] **Step 3: Implement.**
- [ ] **Step 4: Run** `go test ./internal/desktop/shell/...` and the golden job. Expected: PASS, no golden changed.
- [ ] **Step 5: Commit** `git commit -m "Shell: the rail's pages and a bottom panel from registries"`

---

### Task T26: Menus, Settings sections, the Indicators dialog's sources, `Config` and the wiring

**Files:**
- Create: `internal/desktop/shell/registry.go`, `registry_test.go`, `data_stage4.go`, `fakes_stage4_test.go`, `cmd/tradecraft-desktop/wiring.go`, `wiring_test.go`, `files.go`, `files_test.go`, `cmd/tradecraft-web/wiring.go`, `files.go`
- Modify (also): `go.mod`, `go.sum` (`gioui.org/x`, for `explorer`)
- Modify: `internal/desktop/shell/shell.go` (`Config` fields; `New` runs the registered inits after its own), `slot.go` (the four stage 4 fields; `closeSlot` stops them and `closeDialogsOf` closes the dialogs opened for the slot), stage 3's `replay.go` (`tryApply` calls the hooks), `studies.go` (`dataLib`: a study whose id has a registered prefix goes to its kind), `headeritems.go` and `header.go` (a fourth group, `afterSettings`, between the Settings button and the sources' dot, its width counted in the header's content: `rightGroup` is left of Settings, and the snapshot of PR 11, at order 10, and Trade of PR 9, at 20, are right of it), `chartmenu.go` (the chart pane's menu and the + button's), `drawmenu.go` (a drawing's), `scalemenu.go` (the price scale's two), `studies_edit.go` (the legend's More, which has no menu yet), `watchlist.go` (the list's menu, `buildWatchMenu`; the row's right-click menu, which isn't there yet), `mainmenu.go`, `savebutton.go` (`layoutsMenuItems`, the Manage layouts menu), `settings.go` (sections from the registry), `picker.go` (the left column from the registry), `cmd/tradecraft-desktop/windows.go` (`newShell` makes a tab's `Config` and runs the wiring table on it), `run.go` (what the wiring shares, made once), and `cmd/tradecraft-web/page.go` or `main.go`, where the page's `Config` is made

**Interfaces:**
- Consumes: `market.Source` (PR 5), `paper` types (PR 6).
- Produces:

```go
type MenuID string // MenuChart, MenuPriceScale, MenuDrawing, MenuLegendStudy, MenuWatchlistRow, MenuWatchlistList, MenuMain, MenuLayouts, MenuPositionTool
type menuCtx struct{ Slot *slot; Price float64; Symbol string; Drawing string; Study string; Rows []string }
type menuRow struct {
	ID    string
	Order int // the place in the menu's measured order (section 10, 6.2)
	Group int // rows of one group sit between the same lines
	Row   func(s *Shell, c menuCtx) (kit.MenuItem, bool) // false: not shown here
}
func addMenuRow(m MenuID, r menuRow)

// addShellInit has fn run by New on every shell, after its own init functions and in the order of the ids:
// where a file calls s.addHeaderItem and s.addBinding and sets up its part of the Shell.
func addShellInit(id string, fn func(s *Shell))

type settingsSection struct{ ID, Name string; Order int; Icon func(layout.Context, color.NRGBA); Layout func(s *Shell, gtx layout.Context, d *chartSettingsDialog) layout.Dimensions; Apply func(s *Shell, st *state.State) }
func addSettingsSection(sec settingsSection) // Trading 60, Alerts 70, Events 80 (section 23.7), Data 90 (ours)

type pickerSource struct{ ID, Name, Group string /* "PERSONAL", "BUILT-IN" */; Order int; Items func(s *Shell) []pickerItem; Add func(s *Shell, it pickerItem) }
func addPickerSource(p pickerSource) // Technicals and My scripts register themselves; Strategies, Financials later

// studyKind runs studies whose id starts with its prefix instead of Data.Compute: "strategy:" (PR 10), "fin:" (PR 15).
// Run is called on the goroutine of the slot's run of studies: it reads cfg and its arguments, never the Shell
// or the slot. bars are the chart's display bars, cut at the moment in a replay. Its result comes back with
// the slot's other studies and is dropped with them when the bars have moved (studyRun.gen).
type studyKind struct {
	Prefix string
	Run    func(ctx context.Context, cfg *Config, ind state.Indicator, symbol, tf string, bars []series.Candle) (*ta.Result, error) // nil result: draws nothing. Run itself nil: the kind runs on its own, in its slot's field, and neither the slot's run nor a replay's step (tryApply, needsRun) waits for it: strategies
	Def    func(ind state.Indicator) *ta.Def              // its inputs for the settings dialog and the legend; nil: none
	Dialog func(s *Shell, sl *slot, key string) bool     // a dialog of its own instead of the indicator settings; false: the usual one
}
func addStudyKind(k studyKind)

// Config gains:
Alerts   AlertsData
Trading  TradingData
Market   market.Source
Sources  SourcesData
PTQ      PTQData
Files    Files
Custom   Custom  // the custom indicators' files (PR 11's editor)
Imports  Imports // CSV bars and signals (PRs 10 and 11)
Notifier Notifier
OpenPage func(addr string) // nil: the shell opens pages itself in the web version's router
// OpenURL is there already: the system's browser (server.OpenBrowser) or a new browser tab.

type AlertsData interface {
	List(ctx context.Context) ([]json.RawMessage, error) // the alerts as /api/alerts has them; the shell types what it reads
	Log(ctx context.Context) ([]json.RawMessage, error)
	Add(ctx context.Context, alert json.RawMessage) (json.RawMessage, error)
	Update(ctx context.Context, id string, patch json.RawMessage) (json.RawMessage, error)
	Remove(ctx context.Context, id string) error
	Fired(fn func(event json.RawMessage)) (stop func())
}
type TradingData interface {
	Account(ctx context.Context) (paper.Account, error)
	Place(ctx context.Context, o paper.Order) (paper.Account, error)
	Modify(ctx context.Context, id string, o paper.Order) (paper.Account, error)
	Cancel(ctx context.Context, id string) (paper.Account, error)
	Close(ctx context.Context, symbol string, qty float64) (paper.Account, error)
	Reverse(ctx context.Context, symbol string) (paper.Account, error)
	Reset(ctx context.Context, initial float64) (paper.Account, error)
	Changed(fn func(paper.Account, []paper.Execution)) (stop func())
}
type SourcesData interface {
	Rows(ctx context.Context) ([]market.SourceRow, bool /* host */, error)
	Set(ctx context.Context, id string, fields map[string]string) (market.SourceRow, error)
	Test(ctx context.Context, id string) (market.SourceRow, error)
	Remove(ctx context.Context, id string) error
	Login(ctx context.Context, id, paste string) (url string, row market.SourceRow, err error)
	SetContact(ctx context.Context, contact string) error
	Pairing(ctx context.Context) (code string, expires time.Time, browsers []market.PairedBrowser, err error)
	Revoke(ctx context.Context, id string) error
}
// Files opens and saves the user's files: the desktop through gioui.org/x/explorer (a save goes to the
// Downloads folder, as TradingView Desktop's downloads do, P), the page through a file input and a download.
type Files interface {
	Open(ctx context.Context, exts []string) (name string, data []byte, err error)
	Save(ctx context.Context, name string, data []byte) (where string, err error)
}
type Custom interface {
	List(ctx context.Context) ([]string, error)
	Read(ctx context.Context, name string) (string, error)
	Save(ctx context.Context, name, code string) error // the compile error, with its line, as today's /api/custom answers
	Delete(ctx context.Context, name string) error
	Changed(fn func(name string)) (stop func())
}
type Imports interface {
	Bars(ctx context.Context, name string, csv []byte) (symbol string, err error)        // /api/import/bars
	Signal(ctx context.Context, name string, csv []byte) (rules json.RawMessage, err error) // /api/import/signal
}
// addReplayStepHook runs fn on every replay step of a slot, after the cut moved (replay trading, strategies).
// bar is the last bar the chart shows, with its values so far while it forms (an update interval shorter than
// the chart's): the same Time comes again at the next step, grown; another Time is a new bar.
func addReplayStepHook(fn func(s *Shell, sl *slot, bar series.Candle))
type PTQData interface {
	Status(ctx context.Context) (json.RawMessage, error)
	Overview(ctx context.Context) (json.RawMessage, error)
	Check(ctx context.Context, strategy json.RawMessage) (json.RawMessage, error)
	KillSwitch(ctx context.Context) error
	Disarm(ctx context.Context, id string) error
}

// package main (both binaries)
// addWiring has f fill in a shell's Config: on the desktop for each tab's shell, from newShell, so f hands out
// what the process has once (desktop's alert manager, paper engine, market source) and makes nothing per call.
// a is the desktop, or the page's parts. A file per feature appends.
func addWiring(f func(c *shell.Config, a *desktop)) // the page's has its own type for a
```

`market.PairedBrowser` is added to `internal/market` here (`{ID, Name, LastSeen}`). A nil field is a feature the binary doesn't wire: its rail page, menu rows and Settings section aren't shown.

**The replay's step hook.** A step lands at the end of `tryApply` in `shell/replay.go`, when every replaying chart has its cut and its studies and they show in one frame: `rp.sess.At = rp.stepAt`. The hooks run right after that, for each slot that replays and whose cut moved, `within` it. They don't run for the step that starts or restarts a replay (`rp.start`, also a start picked at an earlier moment, where a replay account must not fill backwards), for a new cut at the same moment (an interval or mode change), or for `guardCut`'s safe cuts. An update interval divides every chart's, so one step ends at most one bar of a chart. A hook runs in a frame: what it writes goes in one `s.update`, and a fill at 10 steps a second isn't written at every step, as the replay itself isn't (`saveReplay`).

**Subscriptions.** Every shell of the desktop takes `AlertsData.Fired` and `TradingData.Changed` for itself, and `Close` stops them. Results that a panel asks for on behalf of a chart are matched by the slot's `id`, which is never used again, and dropped when `slotByID` finds none.

- From stage 2's code: the chart's right-click menu has 16 rows, and the rows for alerts and orders are there, disabled, as they are in the + button's menu (`openChartMenu` and `openPlusMenu` in `internal/desktop/shell/chartmenu.go`; both use the one `chartMenu` and act on the active chart); `addMenuRow(MenuChart, …)` enables them in place in both, by the row's id (`alert`, `limit`, `stop`, `order`, `objecttree`). The kit's menus have two looks, context menus (right-click) and the others. The settings dialog and the selected drawing's toolbar render rows from data (`Behaviour.Settings`, `Behaviour.Toolbar`), so a stage 4 row for a drawing is a data row there.
- [ ] **Step 1: Write the failing tests:** `TestMenuRowsInTheirOrder` (two rows registered out of order sit in order, with the line between groups); `TestARowCanHideItself`; `TestARowTakesThePlaceOfStage2sDisabledRow` (a row registered for "Add alert on X at P…", an order row or "Object tree" replaces stage 2's disabled row in the chart's menu and in the + button's, at the same place, enabled; from stage 2's code); `TestAMenuWithoutRowsDoesntOpen` (the watchlist's row menu and the legend's More, with nothing registered); `TestRightClickMenusUseTheContextLook` (`MenuChart`, `MenuPriceScale`, `MenuDrawing`, `MenuLegendStudy`, `MenuWatchlistRow` open in the kit's context-menu look, `MenuMain` and `MenuLayouts` in the other; from stage 2's code); `TestRegistriesRefuseDuplicates`; `TestSettingsSectionsAfterTheMeasuredOnes`; `TestPickerSourcesInOrder` (My scripts under Personal, Technicals under Built-In, as `pickerGroups` has them, then a test source in its group); `TestAStudyKindRunsItsStudies` (a `test:` study goes to its kind, never to `Data.Compute`; an unregistered prefix stays an unknown indicator, kept); `TestReplayStepHooksRun` (two hooks, each called once per step and replaying slot with the bar at the cut, in one-chart and all-charts mode; a 15m update interval on a 1h chart: four calls for one bar, its values growing); `TestAStartIsNoStep` (a start, a restart, an interval change and a resumed replay call none); `TestTheGroupRightOfSettings` (a test item sits there and the header sheds labels and scrolls by its width; none: the header as before); `TestShellInitsRunPerShell` (two shells: each has the button and the key); `TestASlotThatGoesStopsItsParts` (a smaller grid closes its dialogs and drops a late result); `TestANilFeatureShowsNothing` (`Config.Alerts` nil: no Alerts rail button, no Alert header item); `cmd/tradecraft-desktop`: `TestWiringRunsEveryEntry` (for a second tab's shell too, with the same sources), `TestSaveGoesToDownloads` (a temp home: the file there, its name made unique as `name (1).csv`); every existing menu, Settings and picker test unchanged.
- [ ] **Step 2: Run** `go test ./internal/desktop/shell/ ./cmd/tradecraft-desktop/ -run 'MenuRows|RowCanHide|TakesThePlaceOfStage2|UseTheContextLook|RefuseDuplicates|SettingsSections|PickerSources|StudyKind|ReplayStepHooks|IsNoStep|RightOfSettings|InitsRunPerShell|SlotThatGoes|WithoutRowsDoesnt|NilFeature|WiringRuns|SaveGoesTo'`. Expected: FAIL.
- [ ] **Step 3: Implement.**
- [ ] **Step 4: Run** `go test ./internal/desktop/shell/... ./cmd/tradecraft-desktop/...`, `GOOS=js GOARCH=wasm go build ./cmd/tradecraft-web/`, `build/wasm-imports.sh` and the golden job. Expected: PASS, no golden changed.
- [ ] **Step 5: Commit** `git commit -m "Shell: registries for menus, Settings sections and the Indicators dialog, and stage 4's data interfaces"`

---

### Task T27: Pages in a tab and at an address

**Files:**
- Create: `internal/desktop/pages/pages.go`, `pages_test.go`, `notfound.go`
- Modify: `build/wasm-imports.sh` (allow `internal/desktop/pages` and every package under it, `desktop/pages(/.*)?`), `cmd/tradecraft-desktop/windows.go` (a `deskTab` holds a page or a shell; `Config.OpenPage` opens a page tab in the window of the tab that asked), `tabactions.go` and `closequestion.go` (a page tab's title, close, reopen, duplicate and drag out; it has no layout, no unsaved changes and no colour tag), `internal/desktop/shell/sharedprefs.go` (`TabPrefs.Page`), `internal/webclient/address.go` (a page's path beside `LayoutOfPath`), `cmd/tradecraft-web/address.go` and `page.go`, `internal/webapp/webapp.go` (the server serves the page for `/app/<page addresses>`, beside `chartPage`)

**Interfaces:**
- Produces:

```go
// package pages
type Env struct {
	Theme  *kit.Theme
	Market market.Source
	Open   func(symbol string)  // show symbol on the last chart tab used
	Go     func(addr string)    // another page
	OpenURL func(url string)   // Config.OpenURL
	Now    func() time.Time
	Notify func(text string)    // a toast
}
type Page interface {
	Title() string // the tab's title, the document's title
	Addr() string  // "/screener/" (under /app in the page)
	Layout(gtx layout.Context) layout.Dimensions
	Close()
}
// Register adds a page kind for addresses starting with prefix.
func Register(prefix string, make func(env Env, addr string) Page)
func Open(env Env, addr string) Page // NotFound for an address no kind takes
```

On the desktop a page is a tab of the strip with its own title and no layout id; `TabPrefs` gains `page` (its address) so it is restored at launch. `internal/desktop/tabs` only draws the strip and needs no change. A `deskWindow` goes through its shown tab's shell for much of what it does, so a page tab needs an answer in each place: the theme (`sh.Theme()`; the page takes the process's, which `ShowTheme` follows), `SetWindow`, the pinch hook's `shownSh`, `focusedShell` for the menu bar's commands (the last chart tab's), `customChanged` and `ShowTheme` over `shellsLocked`, and `noteSeenLayout`. "The last chart tab used" is the window's last shown tab with a shell, else the one of the window focused last (`d.order`), else a new tab. Its `Env` and its market source are the process's; it is laid out while shown and asks for nothing while hidden.

In the browser, `/app/<addr>` shows the page instead of the chart, and the back button returns. Stage 3's page only replaces its address (`showAddress`, `replaceState`), so opening a page is its first `pushState`. `keepHistory` takes the window's `popstate` from Gio with `stopImmediatePropagation`: the page's own listener must be called from there, or it never hears of Back.

- [ ] **Step 1: Write the failing tests:** `pages`: `TestRegisterAndOpen`, `TestAnUnknownPageAddress` (the not-found page with a button back to the chart); `cmd/tradecraft-desktop` (with the fake windows of `windows_test.go`): `TestATabHoldsAPage` (shown, hidden, dragged to another window, closed and reopened), `TestAPageTabIsRestoredAtLaunch`, `TestOpenFromAPageShowsTheLastChartTab`, `TestMenuCommandsOnAPageTab`; `webclient`: `TestPageAddressesRoute` (`/app/screener/` shows the screener kind, the back button the chart); `webapp`: `TestTheServerServesPageAddresses`.
- [ ] **Step 2: Run** `go test ./internal/desktop/pages/ ./cmd/tradecraft-desktop/ ./internal/webclient/ ./internal/webapp/ -run 'RegisterAndOpen|UnknownPageAddress|HoldsAPage|PageTabIsRestored|OpenFromAPage|OnAPageTab|PageAddresses|ServesPageAddresses'`. Expected: FAIL.
- [ ] **Step 3: Implement.**
- [ ] **Step 4: Run** the four packages, the wasm build and `build/wasm-imports.sh`. Expected: PASS.
- [ ] **Step 5: Commit** `git commit -m "Pages: a page kind per address, in a tab on the desktop and at its address in the browser"`

---

### Task T28: The chart's four layers

**Files:**
- Create: `internal/desktop/chart/pricelines.go`, `pricelines_test.go`, `trademarks.go`, `timeevents.go`, `values.go`, `values_test.go`
- Modify: `internal/desktop/chart/chart.go` (four fields and the legend's extras), `legend.go` (`legendMain` draws the title and, after it, the sync button of stage 3: the extras go after that; `legendKey` gains their version, or the legend's recording stays as it was), `body.go` (trade marks with the markers, `drawSeriesMarkers`), `overlay.go` (price lines over the series under the crosshair, events on the time scale's strip), `input.go` (a price line's drag and its buttons)

**Interfaces:**
- Produces:

```go
type PriceLine struct {
	ID     string
	Price  float64
	Color  color.NRGBA
	Dash   []float32       // nil solid
	Label  string          // the box on the line ("Alert", "Buy 1 @ 101.50", "+12.40")
	Tag    string          // the price scale's tag text; "" the price
	Draggable bool
	Close  bool            // an × in the box
	Pane   int
}
func (c *Chart) SetPriceLines(owner string, lines []PriceLine) // owner: "alerts", "orders"; each replaces its own
type PriceLineEvent struct{ Owner, ID string; Kind string /* "drag", "drop", "close", "click" */; Price float64 }
func (c *Chart) PriceLineEvents() []PriceLineEvent

type TradeMark struct{ Time int64; Price float64; Up bool; Label string; Color color.NRGBA; Pair int /* a line to its exit */ }
func (c *Chart) SetTradeMarks(owner string, marks []TradeMark) // "strategy:<name>", "executions"

type TimeEvent struct{ Time int64; Kind, Letter, Title, Detail string; Color color.NRGBA }
func (c *Chart) SetTimeEvents(ev []TimeEvent)                  // drawn in PR 15
func (c *Chart) TimeEventHover() (TimeEvent, image.Rectangle, bool)

// LegendExtras are what the shell puts in the symbol's legend row: marks after the title (the freshness
// badge, the market-status icon: PR 12) and buttons after the values (Buy and Sell: PR 9), each with a tooltip.
type LegendMark struct{ ID, Text, Tip string; Icon func(gtx layout.Context, c color.NRGBA); Color color.NRGBA }
type LegendButton struct{ ID, Text, Sub string; Fill color.NRGBA }
func (c *Chart) SetLegendExtras(owner string, marks []LegendMark, buttons []LegendButton)
func (c *Chart) LegendExtraEvents() []string // the ids clicked

type SeriesValue struct{ Pane int; Name, Value string; Color color.NRGBA }
// ValuesAt is every series', compare's and study's value at bar time t, in the legend's order and format.
func (c *Chart) ValuesAt(t int64) []SeriesValue
```

This task draws price lines (PRs 8 and 9) and trade marks (PR 9's executions, PR 10's strategies: an arrow under a long entry and over a short one with its label, a dotted line to the exit, in the markers' sizes) and gives `ValuesAt` (PR 11); time events are stored here and drawn by PR 15 in `timeevents.go`.

The layers are the chart's, so each slot has its own: a symbol shown on two charts gets its alert lines and its orders on both, and `slot.alertLines` and `slot.orders` say what each has. In a replay nothing after the cut is drawn: trade marks and time events go by `afterCut`, and `ValuesAt` ends where the studies' values do (`valuesEnd`). Price lines stay, as they carry no time; whether the live account's and the alerts' lines show in a replay is PRs 8's and 9's. A price line is on the price pane's right scale, also when compares put the chart in percent (its y goes through the scale, its tag keeps the price) and when a compare has a left scale of its own.

- [ ] **Step 1: Write the failing tests:** `TestAPriceLineAndItsTag` (a dashed line across the plot, its tag on the price scale); `TestTwoOwnersKeepTheirLines`; `TestDraggingAPriceLine` (events drag then drop with the price under the pointer, snapped to the scale's tick); `TestTheCloseButton`; `TestAPriceLineChangeRebuildsNoBody` (the lines are an overlay: `BodyBuilds` unchanged); `TestTradeMarksAndTheirLines` (a long and a short with their exits; two owners keep theirs); `TestLegendExtrasAfterTheTitle` (a mark and two buttons from two owners, in order; a click reports the id; none: the row as before, byte for byte); `TestValuesAtIsTheLegends` (for a chart with EMA, RSI and a compare, the same strings as the legend shows at that bar); `TestNoMarksAfterTheReplaysCut`; `TestAPriceLineOnAPercentScale`; goldens of two price lines and of trade marks, both themes.
- [ ] **Step 2: Run** `go test ./internal/desktop/chart/ -run 'PriceLine|TwoOwners|DraggingAPrice|CloseButton|TradeMarks|LegendExtras|ValuesAt|NoMarksAfter|PercentScale'`. Expected: FAIL.
- [ ] **Step 3: Implement.**
- [ ] **Step 4: Run** `go test ./internal/desktop/chart/...` and the golden job. Expected: PASS; only the new goldens added.
- [ ] **Step 5: Commit** `git commit -m "Chart: price lines with drag and close, trade marks, and the layers for events and values"`

---

### Task T29: Notifications and sounds

**Files:**
- Create: `internal/desktop/shell/notifier.go`, `notifier_test.go`, `cmd/tradecraft-desktop/notify_events.go`, `notify_events_test.go`, `internal/desktop/sounds/gen/main.go`, `sounds.go`, `sounds_gen.go`, `sounds_test.go`, `play_darwin.go`, `play_linux.go`, `play_windows.go`, `play_other.go`, `internal/desktop/notify/notify.go`, `notify_darwin.go`, `notify_linux.go`, `notify_other.go`, `notify_test.go`, `cmd/tradecraft-web/notify.go`, `cmd/tradecraft-desktop/wire_notify.go`
- Modify: `cmd/tradecraft-desktop/run.go` (`open` starts `notifyEvents` after `server.New`; `close` stops it before `Server.Stop`)

**Interfaces:**
- Produces:

```go
// package shell
type Notification struct{ Title, Body string; Sound string; SoundSecs float64; Volume float64 /* 0..1 */; OS bool }
// Notifier is what the shell asks of its surface: the sound list and a preview in the dialogs. Notifying
// about an event isn't the shell's: the desktop process does it once (notifyEvents below), and the page does
// it only when its host doesn't (/api/health's "notifies").
type Notifier interface {
	Preview(n Notification)
	StopSound()
	Sounds() []string // the names, in order
}

// package main (cmd/tradecraft-desktop)
// notifyEvents sends the OS notification and plays the sound for each alert fire and paper execution once,
// by event id, from alerts.OnFire and the paper engine, with or without a window. /api/health gets
// "notifies": true while it runs.
func notifyEvents(m *alerts.Manager, e *engine.Engine, d *notify.Desktop, settings func() state.AlertSettings) (stop func())

// package sounds
var Names = []string{ /* our own, a dozen: "Bell", "Chime", "Pulse", … */ }
func WAV(name string, volume float64, secs float64) []byte // synthesized from tables; repeats to secs
func Play(wav []byte) (stop func(), err error)              // afplay, paplay or aplay, PlaySoundW

// package notify
type Desktop struct{ /* sounds, the OS notifier */ }
func New() *Desktop // macOS osascript, Linux org.freedesktop.Notifications, Windows: sound only until stage 5
```

The generator writes `sounds_gen.go` with the tone and envelope tables only (a few hundred bytes a sound), not WAV bytes; `WAV` renders at 22,050 Hz, 16-bit mono. The page's notifier uses Web Audio from the same tables (rendered in Go, played by `AudioBufferSourceNode`) and the Notification API, asking permission on the first alert that wants it, and notifies about an event only when its host says `notifies` is false (a headless server) or the page is on another machine. `notifies` is put in `/api/health` with `Server.OnHealth`. With no window open, the desktop process goes on running on macOS (`windowClosed`, stage 3's PR 11); on Windows and Linux it does what TM3 finds TradingView Desktop does when its last window closes (P: stage 3's rule, it quits).

Toasts are a shell's, and the desktop has a shell for every tab that was shown. An event's toast shows in the shown tab of the window that last had the keyboard and in no other: a shell whose tab is hidden drops it (a toast given to a hidden shell would come up when its tab is shown, long after), and `desktop.focusedShell` says which of the shown ones it is (P). `Shell.Toast` may be called on any goroutine.

- [ ] **Step 1: Write the failing tests:** `TestEverySoundRenders` (a valid RIFF header, the length for 2 s, no sample beyond the volume's peak); `TestVolumeScales` (volume 0.5: peak halves); `TestANewSoundReplacesTheOld` (a fake player: the first's `stop` called); `TestNotifyOnMac` (the `osascript` command built, the body escaped: quotes and backslashes); `TestNotifyOnLinux` (a fake D-Bus: `Notify` with app name "TradeCraft", summary and body); `TestNoOSNotificationOnWindowsYet` (no error, sound only); `TestThePageWaitsForAGesture` (a sound before a click is queued, one toast says sound starts after a click (our words)); `TestTheShellsNotifierIsOptional` (`Config.Notifier` nil: toasts only); `cmd/tradecraft-desktop`: `TestOneOSNotificationPerFireWithThreeWindows` (three shells open, one fire: one `Notify`, one sound), `TestNotifiesWithNoWindow` (no shell: a fire still notifies), `TestAnEventIdIsNotifiedOnce` (the same event delivered twice), `TestOneToastWithThreeTabs` (two windows, three tabs: the focused window's shown tab toasts); `cmd/tradecraft-web`: `TestThePageLeavesItToTheDesktop` (`notifies` true and the page on the host: no browser notification, no sound).
- [ ] **Step 2: Run** `go test ./internal/desktop/sounds/ ./internal/desktop/notify/ ./internal/desktop/shell/ ./cmd/tradecraft-web/ -run 'SoundRenders|VolumeScales|ReplacesTheOld|NotifyOn|NoOSNotification|WaitsForAGesture|NotifierIsOptional|PerFireWithThree|NotifiesWithNoWindow|NotifiedOnce|OneToastWith|LeavesItToTheDesktop'` and the same under `./cmd/tradecraft-desktop/`. Expected: FAIL.
- [ ] **Step 3: Implement;** `go generate ./internal/desktop/sounds`.
- [ ] **Step 4: Run** the packages, `GOOS=windows go vet ./internal/desktop/sounds/ ./internal/desktop/notify/`, the wasm build and `build/wasm-imports.sh`. Expected: PASS.
- [ ] **Step 5: Check** by hand on the Mac: each sound plays at three volumes; an OS notification appears in Notification Centre.
- [ ] **Step 6: Commit** `git commit -m "Notifications and our own sounds on the desktop and in the page"`

---

### Task T30: Stage 4's state keys and the missing-data view

**Files:**
- Create: `internal/state/stage4.go`, `stage4_test.go`, `testdata/stage4.json`, `internal/desktop/pages/missing.go`, `missing_test.go`, `internal/desktop/shell/missing.go`
- Modify: `internal/state/state.go` (the fields), `internal/state/store.go` (refuse a `paper` write whose origin isn't `"paper"` and whose bytes differ from the stored `paper`, as T24's route does: `Patch` returns the error; `Update`, which returns nothing, puts the stored bytes back and logs it, as it does for broken JSON, and the rest of the change stays), `docs/superpowers/specs/2026-12-06-native-desktop-design.md`'s state section (the keys)

**Interfaces:**
- Produces:

```go
// package state
type TradingSettings struct{ BuySell, OneClick *bool; ExecSound *string; OnlyRejections, Positions, Reverse *bool; Controls *string; Project, PnL *bool; PnLPositions, PnLBrackets *string; Marks, MarkLabels, Extended *bool; Align *string; InSnapshots *bool; Extra map[string]json.RawMessage }
type AlertSettings struct{ Lines *bool; LineColor *string; OnlyActive *bool; Volume *float64; HideToasts *bool; Extra map[string]json.RawMessage }
type EventSettings struct{ Economic, OnlyFuture, Breaks *bool; BreaksColor *string; News, NewsNotify *bool; Earnings, Dividends, Splits *bool; Extra map[string]json.RawMessage }
// Settings gains Trading *TradingSettings, Alerts *AlertSettings, Events *EventSettings, ExtendedHours *bool,
// Adjust *bool, BarStoreGB *float64; State gains WatchlistFlags map[string][]string (by colour id: "red",
// "orange", "green", "blue", "purple", "cyan", "pink", section 6.2's seven, P until TM2) and Screens
// map[string]json.RawMessage (saved screener screens by id, PR 14), and keeps Paper raw.
func PaperOf(st *State) (*paper.Account, error) // nil when absent

// package pages (so that pages, which can't import the shell, draw it too)
// MissingView draws a market.Missing: the sentence, and a link that calls settings with the provider when it names one.
func MissingView(gtx layout.Context, th *kit.Theme, m market.Missing, settings func(provider string)) layout.Dimensions
// package shell
func (s *Shell) missingView(gtx layout.Context, m market.Missing) layout.Dimensions // pages.MissingView opening Settings › Data
```

- [ ] **Step 1: Write the failing tests:** `TestStage4KeysRoundTrip` (`testdata/stage4.json` read and written semantically equal, unknown fields kept at every level); `TestAbsentStaysAbsent`; `TestAPaperWriteFromAnotherOriginIsRefused`; `TestAnUnchangedPaperFromTheDesktopPasses`; `TestTheMissingViewNamesTheKey` (a golden, both themes; a click on the link opens Settings at Data with the provider's row scrolled to).
- [ ] **Step 2: Run** `go test ./internal/state/ ./internal/desktop/shell/ -run 'Stage4Keys|AbsentStays|PaperWrite|UnchangedPaper|MissingView'`. Expected: FAIL.
- [ ] **Step 3: Implement.**
- [ ] **Step 4: Run** `go test ./internal/state/... ./internal/desktop/shell/...` and the round-trip tests of stage 1b. Expected: PASS.
- [ ] **Step 5: Commit** `git commit -m "State: stage 4's keys typed; the shell's missing-data view"`

---

### Task T30a: The README

**Files:**
- Modify: `README.md` ("Desktop app (preview)": notifications and sounds; the page's section: allowing notifications)

- [ ] **Step 1: Write** that alerts and fills notify through the system on macOS and Linux (Windows in a later release), that the sounds are TradeCraft's own, and that the page asks once for permission to notify.
- [ ] **Step 2: Check** the desktop on a temp `-home`: nothing on screen differs from before this PR.
- [ ] **Step 3: Commit** `git commit -m "README: notifications and sounds"`

## Self-review notes

- **Checked in the code on 2026-12-15:** stage 3's `addHeaderItem`, `addBinding`, `slot`, `closeSlot`, `closeDialogsOf`, `Prefs.Windows`, `deskTab`, `newShell`, `tryApply`, `webclient/address.go`, `keepHistory`; stage 2's menus are built from rows in its PR 10's files, which this task turns into registries without changing a row.
- The rail shows no new button in this PR: the Alerts page is registered by PR 8. Overview "Order" lists what the tracks then touch.
