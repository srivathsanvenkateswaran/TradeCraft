# Stage 1b, PR 7: Bottom Bar, Settings, Mac Menu and the Owner's Checks Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Finish the shell: TradingView's bottom bar (range tabs, Go to, clock, and the `%`, `log` and `auto` toggles), the Settings dialog, the macOS menu bar, a measurement of the whole shell against 1a's limits, and the checklist the owner runs on macOS and Windows.

**Architecture:** The bottom bar is a strip of the shell built from kit buttons; its actions are the ones the chart and the state already have, plus two chart methods to show a time range and to go to a date. `internal/desktop/macmenu` is a small cgo package (a no-op elsewhere) that installs an `NSMenu` and calls back into Go. The measurements reuse 1a's hooks, pointed at the shell.

**Tech Stack:** Go 1.27.1, `gioui.org v0.10.3`, cgo with AppKit on macOS only, the kit.

**Spec:** design "UI building blocks" (macOS menu bar, shortcuts), "Stages / 1b" (bottom bar, exit checklist), "Go/no-go on Gio", "Testing" (performance); TradingView spec section 4 ("Bottom bar", "Price-scale menu"), section 3 (modifier table), gap 23; `web/js/app.js` `openSettings`. Overview: `2026-12-07-stage-1b-overview.md`.

## Global Constraints

The overview's Global Constraints apply. For this PR in particular:

- Branch `desktop/stage-1b-7-bottom-bar`, cut from `desktop/stage-1b-6-indicators`. Tasks 46 to 49 need PR 3; Task 50 needs PR 3; Task 51 needs every earlier PR.
- The bottom bar's clock is the one thing in the shell that changes with time alone. It may ask for one frame a second only while the chart is live (a countdown is showing or a feed is streaming) and one a minute otherwise.
- Nothing in `macmenu` runs on Windows or Linux, and the Windows build stays free of cgo.
- Values marked (P) are proposed here because the spec records none; Task 52 puts each before the owner.
- Tasks 46 to 49 suit a UI-focused implementer.

## Review Focus

- **A range the data can't fill** (`5Y` on a symbol with one year of history, `1D` on a market that is closed today). Expected: the chart shows the bars there are, from the first one, without an error. Test: Task 46 `TestARangeLongerThanTheData`.

---

### Task 46: The bottom bar: range tabs and the clock

**Files:**
- Create: `internal/desktop/shell/bottombar.go`, `internal/desktop/shell/ranges.go`, `internal/desktop/shell/bottombar_test.go`, `internal/desktop/shell/ranges_test.go`
- Modify: `internal/desktop/shell/layout.go`, `internal/desktop/chart/chart.go` (`ShowTimeRange`), `internal/desktop/chart/input_test.go`

**Interfaces:**
- Consumes: `kit.Button`, `kit.Tip`; `setTf`; `view.UTC`; the loader.
- Produces:

```go
// package chart
// ShowTimeRange fits the bars from the first at or after from to the last at or before to into the plot.
// Called before the chart has laid out its data, it applies at the next layout instead of the default view.
func (c *Chart) ShowTimeRange(from, to int64)

// package shell
type rangeTab struct {
	Label, Tf string
	Words     string // the tooltip
	From      func(now time.Time) time.Time // the zero time: from the first bar
}
var rangeTabs []rangeTab
```

The bar is under the chart and as wide as the chart; the side panel runs beside both. Height 38 dp (P), `Bg` fill, a 1 dp `Border` line on top. At its left the range tabs as text buttons in Small (hover `Hover`, radius 4, padding 0 8), then the Go to button (Task 47). At its right the clock, then the toggles (Task 48).

Range tabs, as TradingView's (spec section 4). The spec records the `5Y` tooltip; the other intervals and tooltips are TradingView's as far as known and are in Task 52's list to confirm:

| Tab | Interval | Tooltip | From |
|---|---|---|---|
| `1D` | `1m` | `1 day in 1 minute intervals` | now − 1 day |
| `5D` | `5m` | `5 days in 5 minute intervals` | now − 5 days |
| `1M` | `30m` | `1 month in 30 minute intervals` | now − 1 month |
| `3M` | `1h` | `3 months in 1 hour intervals` | now − 3 months |
| `6M` | `2h` | `6 months in 2 hour intervals` | now − 6 months |
| `YTD` | `1D` | `Year to day in 1 day intervals` | 1 January of this year |
| `1Y` | `1D` | `1 year in 1 day intervals` | now − 1 year |
| `5Y` | `1W` | `5 years in 1 week intervals` | now − 5 years |
| `All` | `1M` | `All data in 1 month intervals` | the first bar |

A click writes the interval (`setTf`), loads at least as many bars as the range needs (the range divided by the interval, plus 10%, at least the settings' count, at most `series.MaxBars`), and calls `ShowTimeRange(from, now)` when the load is applied. When the first bar is later than `from`, the view starts at the first bar.

The clock: `HH:MM:SS` and the zone as `UTC+5:30` (`UTC` alone for no offset), in Small `Muted`, in local time, or in UTC when the settings say so. While the chart is live it shows seconds and the bar asks for a frame at the next second; otherwise it shows `HH:MM` and asks for a frame at the next minute. TradingView's clock always shows seconds; the overview lists this under the decisions.

- [ ] **Step 1: Write the failing tests:** chart: `TestShowTimeRange` (bars one hour apart: a range of the last 100 hours shows about 100 bars with the last at the right; a `from` before the first bar starts at the first; called before the first layout it replaces the default 160-bar view); shell: `TestRangeTabsTable` (the nine labels in order, each interval parses with `series.ParseTf`), `TestRangeFrom` (with a fixed clock: `1M` is one calendar month back; `YTD` is 1 January 00:00 local; `All` is zero), `TestClickingARange` (`5Y`: the state's `tf` is `1W`, the load asked for at least 287 bars, the chart shows the bars since five years ago), `TestARangeLongerThanTheData` (the fake has 52 weekly bars: all 52 are in view and no toast), `TestRangeTooltips`, `TestClockFormat` (`11:21:03 UTC+5:30`; `11:21 UTC` when not live and in UTC), `TestClockFrames` (live: `Wakeup` is the next whole second; not live: the next whole minute), `TestBottomBarLayout` (38 dp high, as wide as the chart).
- [ ] **Step 2 to 4:** run `go test ./internal/desktop/chart/ ./internal/desktop/shell/ -run 'TimeRange|Range|Clock|BottomBar'` (FAIL), implement, run (PASS). `TestIdleShellAsksForNoFrames` changes to allow the clock's minute frame and nothing else.
- [ ] **Step 5: Commit** `git commit -m "Add the bottom bar with TradingView's range tabs and a clock"`

---

### Task 47: Go to a date

**Files:**
- Create: `internal/desktop/kit/calendar.go`, `internal/desktop/kit/calendar_test.go`, `internal/desktop/shell/goto.go`, `internal/desktop/shell/goto_test.go`
- Modify: `internal/desktop/chart/chart.go` (`GoToTime`), `internal/desktop/shell/bottombar.go`

**Interfaces:**
- Produces:

```go
// package kit
// Calendar is a month of days to pick one from.
type Calendar struct {
	Month time.Time // any time in the month shown
	Day   time.Time // the picked day; zero: none
}
func (c *Calendar) Layout(gtx layout.Context, th *Theme, today time.Time) layout.Dimensions
func (c *Calendar) Picked(gtx layout.Context) (time.Time, bool)

// package chart
// GoToTime puts the bar at or after t in the middle of the plot and keeps the bar spacing. It reports
// false when t is before the first bar or after the last.
func (c *Chart) GoToTime(t int64) bool
```

The bottom bar's button after the range tabs: `icons.Calendar`, tooltip `Go to`. It opens a dialog titled `Go to` with a date field `YYYY-MM-DD`, a time field `HH:mm` shown for intraday timeframes, a calendar under them, and the buttons `Cancel` and the primary `Go to`. The calendar and the fields follow each other. The calendar (P, TradingView's has the same parts): a header with the month and year between two chevron buttons, a row of weekday letters starting on Monday, six rows of days at 32 dp, days of other months in `Muted`, today ringed in `Border`, the picked day filled with `Accent` and white text. TradingView's dialog has a second tab, `Custom range`; it is left out of 1b.

`Go to` reads the fields in the time axis' zone (local, or UTC by the setting) and calls `GoToTime`. A date before the first loaded bar loads more bars first (enough to reach it at this interval, at most `series.MaxBars`) and then goes there; if the data still starts later, the chart goes to its first bar and a toast says `The data starts on <date>.` A date after the last bar goes to the last bar. A field that isn't a date marks the field in `Down` and `Go to` does nothing.

- [ ] **Step 1: Write the failing tests:** `TestCalendarMonth` (December 2026: 1 December is a Tuesday in the second column; 31 days; 42 cells), `TestCalendarPick` and `TestCalendarChevrons` (January after December changes the year), `TestGoToTime` (chart: the bar is within half a bar of the plot's middle; before the first bar: false and no change), `TestGoToDialog` (type `2025-07-28`, `Go to`: that day's bar is in the middle), `TestGoToLoadsOlderBars` (the date is 400 bars before the first loaded one: a load for more bars, then the bar is in the middle), `TestGoToBeforeTheData` (the toast, and the first bar is in view), `TestGoToBadDate`.
- [ ] **Step 2 to 4:** run (FAIL), implement, run (PASS). The calendar joins the gallery and gets one golden case, `kit-calendar` (4 files).
- [ ] **Step 5: Commit** `git commit -m "Add Go to: pick a date and the chart goes there"`

---

### Task 48: The `%`, `log` and `auto` toggles

**Files:**
- Create: `internal/desktop/shell/scaletoggles.go`, `internal/desktop/shell/scaletoggles_test.go`
- Modify: `internal/desktop/shell/view.go` (the view gains `Scale` and `Inverted`), `internal/desktop/shell/keys.go`, `internal/desktop/shell/bottombar.go`

**Interfaces:**
- Consumes: `Chart.SetMode`, `Mode`, `SetInverted`, `SetAutoScale`, `AutoScale`; `change`; `bindings` (Task 23).

The text toggles at the bar's right end are in Small text, the active ones with a `Hover` pill behind them (spec section 4: "the active one has a grey pill background"):

| Toggle | Tooltip | Does | Saved as |
|---|---|---|---|
| `%` | `Percent` and `⌥P` | percent scale on or off | the pane's `scale`: `"percent"`, absent when off |
| `log` | `Logarithmic` and `⌥L` | log scale on or off | the pane's `log`, the browser's key |
| `auto` | `Auto (fits data to screen)` | auto scale on or off | not saved |

`%` and `log` exclude each other, as the chart has one mode: turning one on turns the other off in the state too. `⌥I` writes the pane's `inverted` (`true`, absent when off). `scale` and `inverted` are new optional pane keys. The browser doesn't read them and keeps them: a pane's saved object is spread into its `cfg` and written back whole (`ChartPane`'s constructor and `persist`). `auto` follows the chart, which turns it off when the price axis is dragged and on again at a double click, a new symbol or a new mode, so the toggle reads `Chart.AutoScale()` each frame.

The design puts the three toggles in stage 2 with the price-scale menu, and exit step 6 of 1b needs log and auto. They are built here as one small widget; the menu stays in stage 2 (overview, decisions).

- [ ] **Step 1: Write the failing tests:** `TestLogToggle` (click: `log: true`, the chart is in log, the pill is drawn; ⌥L turns it off and the pill goes), `TestPercentToggle` (`scale: "percent"`; with `log` on before: `log` is false after), `TestAutoToggle` (drag the price axis: the toggle is off; click it: the chart's auto scale is on), `TestInvertedIsSaved`, `TestScaleFromTheState` (a state with `scale: "percent"` starts in percent; an unknown value is ignored and kept), `TestToggleTooltipsPrintTheShortcut` (`⌥L` on darwin, `Alt + L` on windows).
- [ ] **Step 2 to 4:** run (FAIL), implement, run (PASS).
- [ ] **Step 5: Commit** `git commit -m "Add the percent, log and auto toggles to the bottom bar"`

---

### Task 49: The Settings dialog

**Files:**
- Create: `internal/desktop/shell/settings.go`, `internal/desktop/shell/settings_test.go`
- Modify: `internal/desktop/shell/topbar.go` (the Settings button between Help and Theme), `internal/desktop/shell/golden_cases_test.go`

**Interfaces:**
- Consumes: `kit.Dialog`, `Grid`, `Field`, `TextField` (Numeric), `Select`; `Store.Update`; `icons.Settings`.
- Produces: `func (s *Shell) openSettings()` (the top bar's button, and the macOS menu's Settings… in Task 50).

The fields are the ones of the browser's `openSettings` that the desktop reads in 1b, with the same labels:

| Field | Control | Key |
|---|---|---|
| `Bars to load per chart` | number, 200 to 50000 | `settings.bars` |
| `Time axis` | `My local time`, `UTC` | `settings.utc` |
| `Volume on the price chart` | `Show`, `Hide` | `settings.volume` |

Under them, in Small `Muted`: `Everything you save is in <the data folder's path>.` Foot: `Cancel` and the primary `Save`. `Save` writes the three keys, clamps the bars as the browser does (200 to `series.MaxBars`, 3000 for something that isn't a number), and the view's change reloads the chart. The browser's other settings (what happens after placing a drawing, crosshair sync, the chart look) belong to later stages; the dialog doesn't show them and saving leaves their values as they are.

Golden cases added: `shell-bottom` (the bottom bar with `log` on and the clock) and `shell-settings`, dark and light at 1× and 2× (8 files).

- [ ] **Step 1: Write the failing tests:** `TestSettingsShowsTheState`, `TestSaveSettings` (5000, UTC, Hide: the three keys; a load for 5000 bars; the volume is hidden; the time axis shifts), `TestBarsAreClamped` (`100` is 200; `99999` is 50000; empty is 3000), `TestOtherSettingsSurvive` (`look`, `csv` and `stayInDrawMode` are unchanged after `Save`), `TestSettingsButton`, `TestCancel`.
- [ ] **Step 2 to 4:** run (FAIL), implement, run (PASS); push and take the 12 new images (with Task 47's) from the artifact.
- [ ] **Step 5: Commit** `git commit -m "Add the Settings dialog for bars, time zone and volume"`

---

### Task 50: The macOS menu bar

**Files:**
- Create: `internal/desktop/macmenu/menu_darwin.go` (cgo), `internal/desktop/macmenu/menu_other.go`, `internal/desktop/macmenu/menu.go` (the commands), `internal/desktop/macmenu/menu_test.go`, `internal/desktop/shell/menu.go`, `internal/desktop/shell/menu_test.go`, `internal/desktop/kit/edit.go`
- Modify: `cmd/tradecraft-desktop/run.go`, `internal/desktop/kit/focus.go`

**Interfaces:**
- Consumes: `kit.FocusSet`; `openSettings`; `Data.OpenURL`.
- Produces:

```go
package macmenu

type Command uint8
const (About Command = iota; Settings; Undo; Redo; Cut; Copy; Paste; SelectAll; Help)

// Install replaces the app's menu bar. handle runs on the main thread when an item is chosen; enabled is
// asked before a menu opens and before a key equivalent is taken. On other systems it does nothing.
func Install(handle func(Command), enabled func(Command) bool)

// package kit
type EditCommand uint8
const (EditCut EditCommand = iota; EditCopy; EditPaste; EditSelectAll)
func (fs *FocusSet) Do(gtx layout.Context, c EditCommand) bool // on the focused text field; false when none has the focus
```

The menus, the standard set of a Mac app (design "macOS menu bar"):

| Menu | Items |
|---|---|
| TradeCraft | About TradeCraft · Settings… `⌘,` · Hide TradeCraft `⌘H` · Hide Others · Show All · Quit TradeCraft `⌘Q` |
| Edit | Undo `⌘Z` · Redo `⇧⌘Z` · Cut `⌘X` · Copy `⌘C` · Paste `⌘V` · Select All `⌘A` |
| View | Enter Full Screen `⌃⌘F` |
| Window | Minimize `⌘M` · Zoom · Bring All to Front |
| Help | TradeCraft Help |

About, Hide, Hide Others, Show All, Quit, Enter Full Screen, Minimize, Zoom and Bring All to Front use AppKit's own selectors (`orderFrontStandardAboutPanel:`, `hide:`, `hideOtherApplications:`, `unhideAllApplications:`, `terminate:`, `toggleFullScreen:`, `performMiniaturize:`, `performZoom:`, `arrangeInFront:`). Hide Others has no key equivalent: the usual `⌥⌘H` is TradingView's Hide all drawings (spec section 3), which stage 2 needs. Settings…, the Edit items and TradeCraft Help call `handle`. Gio builds its own two-item menu when the app starts (`os_macos.m`); `Install` sets the new main menu on the main queue after the window exists.

Routing. `handle` posts the command to the shell and wakes the window; the next frame runs it. Settings is `openSettings`; Help opens the README; Cut, Copy, Paste and Select All are `FocusSet.Do`, which uses the focused field's editor (`SelectedText` with `clipboard.WriteCmd`, `clipboard.ReadCmd` for the field's tag, deleting the selection, `SetCaret(0, Len())`). `enabled` is true for those four only while a text field has the focus (`FocusSet.Typing`, read from a value the shell updates each frame, since `enabled` is called on the main thread). Undo and Redo are disabled in 1b: the undo stack is stage 2, and Gio's editor undoes its own typing on `⌘Z` when the key reaches it.

To be pinned down in this task, on the owner's Mac, because an agent can't press keys: that the key equivalent of a disabled menu item goes on to the window, so `⌘Z` still undoes typing in a field and `⌘C` with no field focused reaches the chart; and that `⌘C`, `⌘V`, `⌘X` and `⌘A` work in a field through the menu's route. Step 5 is that check. If a disabled item swallows its key, Undo and Redo lose their key equivalents in 1b, and the four others stay enabled always with `Do` doing nothing when no field has the focus.

The design asks 1b to compare these menus with TradingView Desktop's. That needs the app installed and is in Task 52's list.

- [ ] **Step 1: Write the failing tests** (Go side; the menu itself can't be tested without a screen): `macmenu`: `TestCommandTable` (every command has a title and the key equivalent in the table above); `kit`: `TestEditCommands` (a focused field with `hello` and `ell` selected: Copy executes a `clipboard.WriteCmd` with `ell`; Cut also leaves `ho`; Select All selects 5 runes; Paste executes a `clipboard.ReadCmd` for the field; with no field focused each returns false); `shell`: `TestMenuCommandsRunInAFrame` (posting Settings from another goroutine opens the dialog in the next frame and wakes the window once), `TestEditItemsAreEnabledOnlyWhileTyping`, `TestUndoIsDisabledIn1b`.
- [ ] **Step 2 to 4:** run `go test ./internal/desktop/macmenu/ ./internal/desktop/kit/ ./internal/desktop/shell/ -run 'Command|Edit|Menu|Undo'` (FAIL), implement, run (PASS); `GOOS=windows GOARCH=amd64 CGO_ENABLED=0 go vet ./cmd/tradecraft-desktop/ ./internal/desktop/...` passes.
- [ ] **Step 5: The owner's key check** (five minutes, on the Mac): `go run ./cmd/tradecraft-desktop -home <temp folder> -port 0`; open symbol search; type `abc`; press `⌘A`, `⌘C`, `⌘V`, `⌘V`, `⌘Z`; the field should read `abc`, then `abcabc`, then `abc`. Choose the same from the Edit menu with the mouse. Report which worked; the implementer applies the fallback above if needed.
- [ ] **Step 6: Commit** `git commit -m "Add the macOS menu bar: app, Edit, View, Window and Help"`

---

### Task 51: The shell against 1a's limits

**Files:**
- Modify: `cmd/tradecraft-desktop/main.go`, `diag.go`, `perf.sh`, `flags_test.go`; `internal/desktop/shell/shell.go` (measurement hooks); `.github/workflows/desktop.yml` (`perf` job); `docs/desktop-perf.md`
- Create: `internal/desktop/shell/perf_test.go`

**Interfaces:**
- Consumes: 1a's `diag` (`-bench`, `-bench-bars`, `-bench-hold`, `-idle`), `fixture.LoadFile`.
- Produces: the flag `-shell`, which with `-fixture` opens the shell on the fixture's bars instead of the bare window: a temporary home, no lock, no server, no feed, no quotes, so a measurement never touches a real data folder or a port. `diag` drives whichever chart is on screen through a two-method interface (`Chart() *chart.Chart`, `ChartRect() image.Rectangle`) that both windows implement.

What is measured, on the reference Mac with the 50k × 1h fixture, and the bound for each (design, "Stages / 1a / Exit"; the constraint that 1a's limits still hold):

| Run | Bound |
|---|---|
| Shell idle for 10 s, watchlist panel open, EMA 21 and RSI on the chart | at most 1 frame (the clock's minute) and under 1 ms of CPU |
| The same, footprint at 20 s and 30 s | at most 150 MB |
| Panning candles at 1,280 bars, no indicators | build p99 at most 1.5 ms, frame p99 at most 8 ms, 59 fps or more, at most 250 MB |
| Panning candles with EMA 21, an RSI pane and a MACD pane | build p99 at most 3.0 ms, frame p99 at most 8 ms, at most 250 MB |
| Fully zoomed out, no indicators | at most 300 MB |

In CI, `TestShellOpBuildBudget` builds the shell's ops while panning (through `kittest`, no GPU) and fails over 3.0 ms p99 for candles alone and 6.0 ms with the three indicators, read from `TRADECRAFT_PERF_BUDGET` as the chart's test does; the `perf` job runs it.

`docs/desktop-perf.md` is created by 1a's Task 21, which was still open when this plan was written. This task adds a "Stage 1b shell" section with the table; if the file isn't there yet, it creates the file with that section alone.

- [ ] **Step 1: Write the failing tests:** `TestShellFlag` (`-shell -fixture f` opens the shell and no server; `-shell` without `-fixture` is an error), `TestShellOpBuildBudget`, `TestMeasuredShellTouchesNothing` (after a `-shell -fixture` start and stop, the fake home is the only folder written to and no listener was opened).
- [ ] **Step 2 to 4:** run (FAIL), implement, run (PASS).
- [ ] **Step 5: Measure.** `perf.sh` gains a `shell` section with the five runs. It needs the Mac unlocked and quiet for about 10 minutes, so ask the owner for a time, as in 1a's Task 21. Record the table in `docs/desktop-perf.md`. A missed bound is reported with its number and investigated before the PR is opened; it is not a reason to change the bound.
- [ ] **Step 6: Commit** `git commit -m "Measure the whole shell against the stage 1a limits and gate its op-build time in CI"`

---

### Task 52: The owner's hands-on checks

Only the owner can do these: they need a person at a Mac and at a Windows machine. Every item ends with accept or reject in the pull request. Use a copy of the data, never the live folder: `cp -R <checkout>/data /tmp/tc-check/data`, then run with `-home /tmp/tc-check -port 3790`. The owner's own servers on 3777 and 3778 can stay up; note that since PR 1 only one TradeCraft process runs per data folder.

**Build.** Mac: `go build -o /tmp/tc-check/tradecraft-desktop ./cmd/tradecraft-desktop`. Windows: on the Mac, `GOOS=windows GOARCH=amd64 go build -o dist/tradecraft-desktop.exe ./cmd/tradecraft-desktop`; copy it and a copy of `data/` to the Windows machine; run `tradecraft-desktop.exe -home <that folder> -port 3790`.

**A. The exit checklist** (design, "Stages / 1b"), each step on macOS and on Windows:

1. Launch on a `state.json` the browser UI wrote. The same symbol, timeframe, chart type, indicators, watchlists and theme appear.
2. Type `E`, pick ETHUSDT in symbol search. Type `4h` and Enter: the timeframe changes.
3. Switch through all 15 chart types from the menu.
4. Add EMA and RSI from Indicators. Change EMA's length in its settings dialog. Remove RSI from the legend.
5. Add a symbol to the watchlist, switch watchlists, open a symbol from the list.
6. Toggle `log` and `auto` in the bottom bar. Switch between the light and dark themes.
7. Open `http://localhost:3790` in a browser while the desktop app runs: the browser shows the same state. Add a watchlist symbol in the browser: the desktop shows it.
8. Start a second copy with the same `-home`: the first window comes forward and the second exits.
9. Type in a dialog's text field (the indicator settings' length, symbol search): no shortcut fires, `⌥L` and letters included. Esc closes the dialog.
10. Quit and relaunch: everything from steps 2 to 7 is still there. Stop it, start `go run ./cmd/tradecraft -port 3790` on the same folder (`QT_DATA_DIR=/tmp/tc-check/data`): the browser UI loads the file and shows the same.

**B. What an agent couldn't see or press**

1. Step 8's window really comes to the front, also when it was minimised, on both systems.
2. macOS menu bar: every item of the table in Task 50 does what it says. `⌘,` opens Settings. The Edit keys work in a text field (Task 50, step 5, if not done yet).
3. `⌥I` on a U.S. layout starts an accent in macOS text input. Press `⌥I` on the chart, then Esc, Enter and an arrow key: none of them should be swallowed.
4. Hold `⌥L`, let go of `⌥` first, then `L`; press `⌥L` again: the scale toggles once per press.
5. Live data: BTCUSDT on 1m for five minutes. The last candle and countdown move, a new candle starts on the minute. Close the laptop's lid for two minutes and open it: the chart catches up without a jump.
6. Idle: with a closed market symbol (US:AAPL at the weekend) the app's CPU in Activity Monitor stays at 0.0% apart from the clock's minute.

**C. Looks to judge against TradingView** (open tradingview.com beside the app; values marked (P) in the plans)

1. Tooltips: the delay before one shows (500 ms), the pill's size and corner, the dark theme's tooltip colour.
2. Menus: row height (32 dp), corner radius, the picked row's dark fill; the dark theme's menu and toggle colours (`MenuBg`, `ToggleOnBg`), which the spec left to be sampled.
3. The change-interval box: where it sits and what it shows. Whether a number alone means minutes (`240` gives 4 hours).
4. The bottom bar: its height, the range tabs' intervals and tooltips (the table in Task 46), the clock's format, the toggles' pill.
5. The Go to dialog's calendar.
6. The colour palette of the indicator settings' Style tab: sample TradingView's 70 colours if `palette_colors.go` says it holds stand-ins.
7. The indicator settings dialog (tabs Inputs and Style; Defaults, Cancel, Ok) and the legend's buttons (Hide, Settings, Remove; the collapse chevron).
8. Indicator panes: their share of the height, the legend rows inside each pane.
9. TradingView Desktop's menu bar against Task 50's table, if TradingView Desktop is installed (the design asks for this comparison in 1b).

**D. Golden images.** In each pull request's files view, look through the new PNGs: the kit (PR 2), the shell (PR 3), the watchlist (PR 5), indicators and dialogs (PR 6), the bottom bar, settings and calendar (PR 7).

**E. If the fixture was written by hand.** If Task 2's report says `browser-full.json` was written by hand, replace it: use the browser UI on a temp folder as Task 2's step 1 describes, copy the `state.json` in, and run `go test ./internal/state/`.

**F. The go/no-go on Gio** (design). The owner decides with these in hand: 1a's numbers and Task 51's table; the 1× text result from 1a's Task 22; and the effort of the widget kit against the chart engine. For the last, the controller's ledger gives, for 1a and for PRs 2 to 7 of 1b each, the number of tasks, the review rounds and the working days. Record the decision in the pull request.

- [ ] **Step 1:** The controller posts sections A to F as a checklist in PR 7's description and links the other six pull requests.
- [ ] **Step 2:** The owner works through it; each reject becomes a fix task on the branch it belongs to.
- [ ] **Step 3:** When A passes on both systems and the round-trip test is green, stage 1b's exit is met.
