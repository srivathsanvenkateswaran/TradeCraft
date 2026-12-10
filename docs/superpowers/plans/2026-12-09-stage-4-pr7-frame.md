# Stage 4, PR 7: The Frame Every Panel Stands On Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Give the shell, the chart and both binaries everything stage 4's three tracks need so that each adds its panels in files of its own: the rail's pages and the bottom panel, registries for menus, Settings sections and the Indicators dialog's sources, four chart layers, pages that open in a tab or at an address, notifications and sounds, the `Config` fields and data interfaces, the wiring of both binaries, the typed state keys, and the missing-data view. Nothing new is visible yet: each rail button, tab and menu row appears with the pull request that gives it content.

**Architecture:** Registries are package-level tables that a file appends to from an `init` function, each entry with an `order` taken from TradingView's measured order, so two tracks never edit one list. The bottom panel is a host under the chart and bottom bar with registered tabs, closed until a tab is opened (decision 3). `internal/desktop/pages` defines a `Page` (a kit widget with a title and an address) and a registry by address prefix; the desktop's tab strip (stage 3's L45) hosts a page in a tab, and the web's address router (stage 3's L41) shows one. The chart gets four layers, each a field with an empty type whose file the tracks fill. `Notifier` is an interface in the shell; `internal/desktop/notify` and `cmd/tradecraft-web/notify.go` implement it, with sounds from `internal/desktop/sounds`.

**Tech Stack:** Go 1.27.1, `gioui.org v0.10.3`, the kit, stage 3's slots, `addHeaderItem`, `addBinding`, tab strip and address router; `golang.org/x/sys/windows` (already in `go.mod`) for `PlaySoundW`; `godbus` (indirect in `go.mod`, now direct) for Linux notifications.

**Spec:** overview "Order" (what this PR sets up), decisions 2, 3, 9, 10; measurements 6.3 (the rail), 9 ("Bottom panel tabs: none"), 10 (menus), 13 (regions), 14 (messages), 23 (the Settings dialog's sections); desktop design "Notifications"; data design "Missing data never shows as an empty panel".

## Global Constraints

The overview's apply. For this PR:

- Branch `app/stage-4-7-frame`, cut from `main` once stages 2 and 3 and PR 6 have merged: its interfaces carry `market` (PR 5) and `paper` (PR 6) types, and T26 adds `market.PairedBrowser` to PR 5's package.
- **Nothing visible changes** but what a test below names: every existing golden image is the same, byte for byte. A rail button is shown only once its page has content (unbuilt tools aren't shown); the registries hold entries without showing them until a track registers a page.
- `internal/desktop/notify`, `internal/desktop/sounds` and the binaries' wiring files are never imported by the shell; the shell sees only `Notifier`, for its sound list and the dialogs' preview.
- **One notification per event, at process level** (overview decision 9): the desktop process notifies and plays the sound from the engines' events, whether or not a window is open; shells show toasts only.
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
- Modify: `internal/desktop/shell/side.go` (the rail's buttons from the registry; Watchlist registers itself), `layout.go` (the bottom panel's rectangle between the bottom bar and the window's foot), `prefs.go` (`Prefs.SidePage`, `Prefs.BottomH`, `Prefs.BottomTab`)

**Interfaces:**
- Consumes: stage 1b's rail and side panel, stage 3's slots and `regionsOf`.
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

The bottom panel (P until TM1/TM2): a strip of tabs 38 high in the bottom bar's look over a body; its top edge a 5 dp strip with `ns-resize` (the right panel's handle, section 6.3, turned); 300 dp high at first, at least 100; a collapse button at the strip's right; `Prefs.BottomH` and `BottomTab` remembered per surface.

The overlay panel (measured, section 32.4): an `Overlay` rail page opens over the right half of the window, the header and the rail included, surface #fff / #000 with section 32.4's shadow; its head has "Move overlay to split-view" (34 dp), the page's name, "Collapse panel" and Close. In split view the window's layout (rail included) takes the left half and the panel the right, with a 4 dp `ew-resize` edge; Collapse hides it and marks the rail's button, which reopens it as it was. `Prefs.Overlay` keeps the page, the mode and the split. `TestTheOverlayPanelModes` (overlay, split, collapsed, closed) joins Step 1's tests.

- [ ] **Step 1: Write the failing tests:** `TestTheRailListsRegisteredPagesInOrder` (watchlist, then a test page at order 20); `TestARailMenuButtonOpensAMenu`; `TestOpeningAPageReplacesTheWatchlist`; `TestTheOpenPageIsRemembered`; `TestTheBottomPanelIsClosedAtFirst` (no rectangle; goldens unchanged); `TestOpenBottomShowsTheTab`; `TestATabShownOnlyWhenItSays`; `TestDraggingTheBottomEdge` (at least 100, remembered at the release); `TestTheBottomPanelGivesWayToTheChart`; `TestAPanelUpdateRebuildsNoChart` (a test page that changes every frame for 60 frames: `Chart.BodyBuilds` unchanged).
- [ ] **Step 2: Run** `go test ./internal/desktop/shell/ -run 'RailLists|RailMenuButton|OpeningAPage|OpenPageIsRemembered|BottomPanel|OpenBottom|TabShownOnly|DraggingTheBottom|GivesWay|PanelUpdateRebuilds'`. Expected: FAIL.
- [ ] **Step 3: Implement.**
- [ ] **Step 4: Run** `go test ./internal/desktop/shell/...` and the golden job. Expected: PASS, no golden changed.
- [ ] **Step 5: Commit** `git commit -m "Shell: the rail's pages and a bottom panel from registries"`

---

### Task T26: Menus, Settings sections, the Indicators dialog's sources, `Config` and the wiring

**Files:**
- Create: `internal/desktop/shell/registry.go`, `registry_test.go`, `data_stage4.go`, `fakes_stage4_test.go`, `cmd/tradecraft-desktop/wiring.go`, `wiring_test.go`, `files.go`, `files_test.go`, `cmd/tradecraft-web/wiring.go`, `files.go`
- Modify (also): `go.mod`, `go.sum` (`gioui.org/x`, for `explorer`)
- Modify: `internal/desktop/shell/shell.go` (`Config` fields), stage 3's `replay.go` (its step calls the hooks), `studies.go` (a study whose id has a registered prefix goes to its kind), the chart menu's file of stage 2 (`drawmenu.go` or where the chart pane's menu is built), the price scale's, the legend's, the watchlist's two menus, `mainmenu.go`, stage 3's Manage layouts menu, `settings.go` (sections from the registry), `picker.go` (the left column from the registry), `cmd/tradecraft-desktop/run.go` and `cmd/tradecraft-web/main.go` (run the wiring table)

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

type settingsSection struct{ ID, Name string; Order int; Icon func(layout.Context, color.NRGBA); Layout func(s *Shell, gtx layout.Context, d *chartSettingsDialog) layout.Dimensions; Apply func(s *Shell, st *state.State) }
func addSettingsSection(sec settingsSection) // Trading 60, Alerts 70, Events 80 (section 23.7), Data 90 (ours)

type pickerSource struct{ ID, Name string; Order int; Items func(s *Shell) []pickerItem; Add func(s *Shell, it pickerItem) }
func addPickerSource(p pickerSource) // Technicals and My scripts register themselves; Strategies, Financials later

// studyKind runs studies whose id starts with its prefix instead of Data.Compute: "strategy:" (PR 10), "fin:" (PR 15).
type studyKind struct {
	Prefix string
	Run    func(s *Shell, sl *slot, ind state.Indicator, bars []series.Candle) (*ta.Result, error) // nil result: draws nothing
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
OpenURL  func(url string)  // an http(s) page in the system's browser (open, xdg-open, rundll32) or a new browser tab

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
func addReplayStepHook(fn func(s *Shell, sl *slot, bar series.Candle))
type PTQData interface {
	Status(ctx context.Context) (json.RawMessage, error)
	Overview(ctx context.Context) (json.RawMessage, error)
	Check(ctx context.Context, strategy json.RawMessage) (json.RawMessage, error)
	KillSwitch(ctx context.Context) error
	Disarm(ctx context.Context, id string) error
}

// package main (both binaries)
func addWiring(f func(c *shell.Config, a *app)) // a file per feature appends
```

`market.PairedBrowser` is added to `internal/market` here (`{ID, Name, LastSeen}`). A nil field is a feature the binary doesn't wire: its rail page, menu rows and Settings section aren't shown.

- From stage 2's code: the chart's right-click menu has 16 rows, and the rows for alerts and orders are there, disabled (`internal/desktop/shell/chartmenu.go`, `internal/desktop/chart/plusbutton.go`); `addMenuRow` enables them in place. The kit's menus have two looks, context menus (right-click) and the others. The settings dialog and the selected drawing's toolbar render rows from data (`Behaviour.Settings`, `Behaviour.Toolbar`), so a stage 4 row for a drawing is a data row there.
- [ ] **Step 1: Write the failing tests:** `TestMenuRowsInTheirOrder` (two rows registered out of order sit in order, with the line between groups); `TestARowCanHideItself`; `TestARowTakesThePlaceOfStage2sDisabledRow` (a row registered for "Add alert on X at P…", an order row or "Object tree" replaces stage 2's disabled row in `chartmenu.go` or `plusbutton.go`, at the same place, enabled; from stage 2's code); `TestRightClickMenusUseTheContextLook` (`MenuChart`, `MenuPriceScale`, `MenuDrawing`, `MenuLegendStudy`, `MenuWatchlistRow` open in the kit's context-menu look, `MenuMain` and `MenuLayouts` in the other; from stage 2's code); `TestRegistriesRefuseDuplicates`; `TestSettingsSectionsAfterTheMeasuredOnes`; `TestPickerSourcesInOrder` (Technicals, My scripts, then a test source); `TestAStudyKindRunsItsStudies` (a `test:` study goes to its kind, never to `Data.Compute`; an unregistered prefix stays an unknown indicator, kept); `TestReplayStepHooksRun` (two hooks, each called once per step with the bar at the cut); `TestANilFeatureShowsNothing` (`Config.Alerts` nil: no Alerts rail button, no Alert header item); `cmd/tradecraft-desktop`: `TestWiringRunsEveryEntry`, `TestSaveGoesToDownloads` (a temp home: the file there, its name made unique as `name (1).csv`); every existing menu, Settings and picker test unchanged.
- [ ] **Step 2: Run** `go test ./internal/desktop/shell/ ./cmd/tradecraft-desktop/ -run 'MenuRows|RowCanHide|TakesThePlaceOfStage2|UseTheContextLook|RefuseDuplicates|SettingsSections|PickerSources|StudyKind|ReplayStepHooks|NilFeature|WiringRuns|SaveGoesTo'`. Expected: FAIL.
- [ ] **Step 3: Implement.**
- [ ] **Step 4: Run** `go test ./internal/desktop/shell/... ./cmd/tradecraft-desktop/...`, `GOOS=js GOARCH=wasm go build ./cmd/tradecraft-web/`, `build/wasm-imports.sh` and the golden job. Expected: PASS, no golden changed.
- [ ] **Step 5: Commit** `git commit -m "Shell: registries for menus, Settings sections and the Indicators dialog, and stage 4's data interfaces"`

---

### Task T27: Pages in a tab and at an address

**Files:**
- Create: `internal/desktop/pages/pages.go`, `pages_test.go`, `notfound.go`
- Modify: `build/wasm-imports.sh` (allow `internal/desktop/pages` and every package under it, `desktop/pages(/.*)?`), `internal/desktop/tabs/` (stage 3's: a tab may hold a page), `cmd/tradecraft-desktop/windows.go` (`Config.OpenPage` opens a page tab), `internal/webclient/address.go` (stage 3's router: page addresses), `cmd/tradecraft-web/page.go`, `internal/webapp/webapp.go` (the server serves the page for `/app/<page addresses>`)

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

On the desktop a page is a tab of the strip with its own title and no layout id; `Prefs.Windows`' tab entry gains `page` (its address) so it is restored at launch. In the browser, `/app/<addr>` shows the page instead of the chart, and the back button returns.

- [ ] **Step 1: Write the failing tests:** `pages`: `TestRegisterAndOpen`, `TestAnUnknownPageAddress` (the not-found page with a button back to the chart); `tabs`: `TestATabHoldsAPage`, `TestAPageTabIsRestoredAtLaunch`, `TestOpenFromAPageShowsTheLastChartTab`; `webclient`: `TestPageAddressesRoute` (`/app/screener/` shows the screener kind, the back button the chart); `webapp`: `TestTheServerServesPageAddresses`.
- [ ] **Step 2: Run** `go test ./internal/desktop/pages/ ./internal/desktop/tabs/ ./internal/webclient/ ./internal/webapp/ -run 'RegisterAndOpen|UnknownPageAddress|HoldsAPage|PageTabIsRestored|OpenFromAPage|PageAddresses|ServesPageAddresses'`. Expected: FAIL.
- [ ] **Step 3: Implement.**
- [ ] **Step 4: Run** the four packages, the wasm build and `build/wasm-imports.sh`. Expected: PASS.
- [ ] **Step 5: Commit** `git commit -m "Pages: a page kind per address, in a tab on the desktop and at its address in the browser"`

---

### Task T28: The chart's four layers

**Files:**
- Create: `internal/desktop/chart/pricelines.go`, `pricelines_test.go`, `trademarks.go`, `timeevents.go`, `values.go`, `values_test.go`
- Modify: `internal/desktop/chart/chart.go` (four fields and the legend's extras), `legend_rows.go` (the symbol row draws the extras), `draw.go` (each layer drawn in its place: trade marks with the markers, price lines over the series under the crosshair, events on the time scale's strip, values read at the crosshair), `input.go` (a price line's drag and its buttons)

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
// ValuesAt is every series' and study's value at bar time t, in the legend's order and format.
func (c *Chart) ValuesAt(t int64) []SeriesValue
```

This task draws price lines (PRs 8 and 9) and trade marks (PR 9's executions, PR 10's strategies: an arrow under a long entry and over a short one with its label, a dotted line to the exit, in the markers' sizes) and gives `ValuesAt` (PR 11); time events are stored here and drawn by PR 15 in `timeevents.go`.

- [ ] **Step 1: Write the failing tests:** `TestAPriceLineAndItsTag` (a dashed line across the plot, its tag on the price scale); `TestTwoOwnersKeepTheirLines`; `TestDraggingAPriceLine` (events drag then drop with the price under the pointer, snapped to the scale's tick); `TestTheCloseButton`; `TestAPriceLineChangeRebuildsNoBody` (the lines are an overlay: `BodyBuilds` unchanged); `TestTradeMarksAndTheirLines` (a long and a short with their exits; two owners keep theirs); `TestLegendExtrasAfterTheTitle` (a mark and two buttons from two owners, in order; a click reports the id; none: the row as before, byte for byte); `TestValuesAtIsTheLegends` (for a chart with EMA and RSI, the same strings as the legend shows at that bar); goldens of two price lines and of trade marks, both themes.
- [ ] **Step 2: Run** `go test ./internal/desktop/chart/ -run 'PriceLine|TwoOwners|DraggingAPrice|CloseButton|TradeMarks|LegendExtras|ValuesAt'`. Expected: FAIL.
- [ ] **Step 3: Implement.**
- [ ] **Step 4: Run** `go test ./internal/desktop/chart/...` and the golden job. Expected: PASS; only the new goldens added.
- [ ] **Step 5: Commit** `git commit -m "Chart: price lines with drag and close, trade marks, and the layers for events and values"`

---

### Task T29: Notifications and sounds

**Files:**
- Create: `internal/desktop/shell/notifier.go`, `notifier_test.go`, `cmd/tradecraft-desktop/notify_events.go`, `notify_events_test.go`, `internal/desktop/sounds/gen/main.go`, `sounds.go`, `sounds_gen.go`, `sounds_test.go`, `play_darwin.go`, `play_linux.go`, `play_windows.go`, `play_other.go`, `internal/desktop/notify/notify.go`, `notify_darwin.go`, `notify_linux.go`, `notify_other.go`, `notify_test.go`, `cmd/tradecraft-web/notify.go`, `cmd/tradecraft-desktop/wire_notify.go`
- Modify: `go.mod` (`godbus` direct)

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

The generator writes `sounds_gen.go` with the tone and envelope tables only (a few hundred bytes a sound), not WAV bytes; `WAV` renders at 22,050 Hz, 16-bit mono. The page's notifier uses Web Audio from the same tables (rendered in Go, played by `AudioBufferSourceNode`) and the Notification API, asking permission on the first alert that wants it, and notifies about an event only when its host says `notifies` is false (a headless server) or the page is on another machine. With no window open, the desktop process goes on running on macOS (stage 3); on Windows and Linux it does what TM3 finds TradingView Desktop does when its last window closes (P: stage 3's rule, it quits).

- [ ] **Step 1: Write the failing tests:** `TestEverySoundRenders` (a valid RIFF header, the length for 2 s, no sample beyond the volume's peak); `TestVolumeScales` (volume 0.5: peak halves); `TestANewSoundReplacesTheOld` (a fake player: the first's `stop` called); `TestNotifyOnMac` (the `osascript` command built, the body escaped: quotes and backslashes); `TestNotifyOnLinux` (a fake D-Bus: `Notify` with app name "TradeCraft", summary and body); `TestNoOSNotificationOnWindowsYet` (no error, sound only); `TestThePageWaitsForAGesture` (a sound before a click is queued, one toast says sound starts after a click (our words)); `TestTheShellsNotifierIsOptional` (`Config.Notifier` nil: toasts only); `cmd/tradecraft-desktop`: `TestOneOSNotificationPerFireWithThreeWindows` (three shells open, one fire: one `Notify`, one sound), `TestNotifiesWithNoWindow` (no shell: a fire still notifies), `TestAnEventIdIsNotifiedOnce` (the same event delivered twice); `cmd/tradecraft-web`: `TestThePageLeavesItToTheDesktop` (`notifies` true and the page on the host: no browser notification, no sound).
- [ ] **Step 2: Run** `go test ./internal/desktop/sounds/ ./internal/desktop/notify/ ./internal/desktop/shell/ ./cmd/tradecraft-web/ -run 'SoundRenders|VolumeScales|ReplacesTheOld|NotifyOn|NoOSNotification|WaitsForAGesture|NotifierIsOptional|PerFireWithThree|NotifiesWithNoWindow|NotifiedOnce|LeavesItToTheDesktop'` and the same under `./cmd/tradecraft-desktop/`. Expected: FAIL.
- [ ] **Step 3: Implement;** `go generate ./internal/desktop/sounds`.
- [ ] **Step 4: Run** the packages, `GOOS=windows go vet ./internal/desktop/sounds/ ./internal/desktop/notify/`, the wasm build and `build/wasm-imports.sh`. Expected: PASS.
- [ ] **Step 5: Check** by hand on the Mac: each sound plays at three volumes; an OS notification appears in Notification Centre.
- [ ] **Step 6: Commit** `git commit -m "Notifications and our own sounds on the desktop and in the page"`

---

### Task T30: Stage 4's state keys and the missing-data view

**Files:**
- Create: `internal/state/stage4.go`, `stage4_test.go`, `testdata/stage4.json`, `internal/desktop/pages/missing.go`, `missing_test.go`, `internal/desktop/shell/missing.go`
- Modify: `internal/state/state.go` (the fields), `internal/state/store.go` (refuse a `paper` write whose origin isn't `"paper"` and whose bytes differ from the stored `paper`, as T24's route does), `docs/superpowers/specs/2026-12-06-native-desktop-design.md`'s state section (the keys)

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

- **Checked against the plans it builds on:** stage 3's `addHeaderItem`, `addBinding`, `slot`, `Prefs.Windows`, `tabs.Strip`, `webclient/address.go`; stage 2's menus are built from rows in its PR 10's files, which this task turns into registries without changing a row.
- The rail shows no new button in this PR: the Alerts page is registered by PR 8. Overview "Order" lists what the tracks then touch.
