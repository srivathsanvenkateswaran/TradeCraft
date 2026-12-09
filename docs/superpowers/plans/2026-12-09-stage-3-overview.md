# Stage 3: Layouts, Sync, Compare, Replay, Templates, Tabs and Windows Implementation Plan (overview)

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking. The tasks are in the thirteen files listed under "Pull requests"; this file holds what they share.

**Goal:** Up to 16 charts in one window with TradingView's grids, the sync of symbol, interval, crosshair, time and date range between them, Compare with its three scales, bar replay with a start bar, a date, speeds and update intervals, named layouts, indicator, drawing and chart templates, all in the desktop window and in the page at `/app`; then, on the desktop only, tabs, several windows restored at launch, sync across tabs and windows, following the system's theme, launch at login and a proxy. Only the name and logo differ from TradingView.

**Architecture:** The saved model comes first and holds no Gio: `internal/state` gets named layouts by id, templates, compare options and per-layout sync; `internal/desktop/layouts` knows every grid's cells and how a layout is read and written; `internal/desktop/replay` steps a replay over bars. The chart package learns what one chart needs from outside (a synced crosshair, a time to scroll to, a replay cut, compare series). The shell's single chart becomes a list of slots, each with its own chart, load, live feed, studies and drawings, laid out in the grid the open layout names; window-level parts (header, bottom bar, dialogs) act on the active slot. Data for replay and compare comes from a new `Data.CandlesBefore`, served by every source that takes an end time. The desktop's tabs and windows sit outside the shell: each tab is one `shell.Shell` bound to one layout id, and an in-process link carries the sync between them.

**Tech Stack:** Go 1.27.1, `gioui.org v0.10.3`, Inter 4.1, node 22 (`web/test`), small cgo hooks on macOS (title bar, appearance, as `macmenu` is), Docker with Mesa llvmpipe in GitHub Actions (golden images), the Playwright tools on the owner's Chrome and Computer Use on TradingView Desktop (measuring only). No new module dependency.

**Spec:** `docs/superpowers/specs/2026-12-07-parity-design.md` ("Stages", row 3; "Parity, item by item": the rows for stage 3; "How it is built": what differs per surface). `docs/superpowers/specs/2026-12-06-native-desktop-design.md` ("Stages / 3. Layouts"; "`internal/state`": unknown fields survive, absent stays absent, window and panel sizes in `data/desktop.json`; "Who writes the data folder": one writer, changed keys only, last write wins; "Rendering and text": a cached body per chart, so that hovering one of 16 charts doesn't rebuild 16). `docs/superpowers/specs/tradingview-ui-measurements.md`: sections 2 (the header's Compare, Replay, Layout setup, Save, Manage layouts), 9 (range tabs, Go to), 10 (menus), 12 (keys: `⌥↵`, `⌘S`, `.`), 13 (regions), 22 (TradingView Desktop's menu bar), 23 (the Settings dialog's Template), 26 to 29 (the page); the sections PR 0 adds. Stage 2's plans (`2026-12-08-stage-2-overview.md`: "Drawing templates", "Width and style on an indicator's Style tab" and "Pane heights" are left to this stage) and stage 1c's (`2026-12-07-stage-1c-web.md`). Today's browser version: `web/js/app.js` (`LAYOUTS`, `setLayout`, `setSymbol`, `syncCrosshair`, `syncReplayFrom`, the compare button), `web/js/chart.js` (`loadCompare`, `renderCompare`, `startReplay`, `replayTo`, `replayStep`, `computeIndicator`'s replay filter), `web/js/persist.js`.

Claims about code were checked against `main` at `5cc422b` (stage 1b), `origin/web/stage-1c` at `bbb5f25` and `origin/app/stage-2-2-layer` at `a669e86`. Each task's first reading step checks them again against what has merged by then.

## In and out

**In.** Grids of 1 to 16 charts with TradingView's menu, splitters and maximize; the active chart; sync in a layout (symbol, interval, crosshair, time, date range); Compare (same % scale, new price scale, new pane) with its legend rows, live and in replay; bar replay (select bar, select date, first available date, random bar, play and pause, forward, speed, update interval, jump to real time, exit, sync across the layout's charts); history before the loaded bars for replay and compare; named layouts (save, save as, rename, make a copy, new, load dialog, delete, recently used, autosave), the page's address per layout; indicator templates, drawing templates and chart templates; the indicator Style tab's width and line style; indicator pane heights kept in the layout; on the desktop: tabs, several windows, windows on several monitors, restoring them at launch, sync of symbol, interval, date range and crosshair across tabs and windows, the macOS menu's New tab, New window and the closed tab's undo, following the system's light or dark theme, launch at login, a proxy for data requests.

**Out, with where it goes.**

| Left out | Goes to |
|---|---|
| Replay by seconds and ticks; update intervals under a minute | Stage 9 (parity design) |
| Replay trading (orders filled at replayed prices; the browser's `replayPaper` account) | Stage 4, with paper trading. `replayPaper` is kept untouched |
| Alerts on a compare symbol or on a layout | Stage 4, with the Alerts panel |
| The watchlist row's "Add X to compare" | Stage 4, with the watchlist's right-click menu, which isn't built |
| Favourite indicators in the Indicators chevron's menu | Stage 4, with the indicator favourites of the picker (1b left them out: an account is needed to see them) |
| Sharing or publishing a layout, layouts in the cloud | Never: TradingView's services (parity design, non-goals) |
| Drawings per layout (TradingView's "sync drawings" modes other than global) | Not planned until the owner decides (decision 2) |
| Spreads typed as `A/B` in Compare | Already a symbol of its own (stage 1b); Compare takes it like any symbol |
| Opening pages other than a chart in a tab (screener, news) | Stage 4, as each panel is built |

## Global Constraints

- Stage 1b's, stage 1c's and stage 2's Global Constraints still bind. The ones a stage 3 task meets most are restated here.
- **The wasm import rule.** Non-test files of `internal/desktop/shell` and everything under it import only the standard library without `os`, `os/*`, `net/http`, `syscall` and `runtime/cgo`; `gioui.org/...`; and the packages `build/wasm-imports.sh` allows. PR 3 adds `internal/desktop/layouts`, PR 7 `internal/desktop/replay`. The tab strip, the windows, the native window hooks (title bar, frame), autostart, the appearance hook and the proxy are desktop only: they live in `internal/desktop/tabs`, `internal/desktop/nativewin`, `internal/desktop/autostart`, `internal/desktop/appearance` and `cmd/tradecraft-desktop`, and the shell imports none of them. The `wasm` job stays green in every pull request.
- **Packages that don't draw don't import Gio:** `internal/desktop/layouts`, `internal/desktop/replay`, `internal/desktop/autostart` join CI's check in the pull request that makes them.
- **One `State.Update` per user action.** A grid change, a splitter's release, a sync switch, a compare added, a layout opened, saved, renamed, copied or deleted, a template saved or applied: each is one `Shell.update`. A layout switch writes the old layout's copy and the new one's mirror in that same update. Nothing is written while a pointer is down or while replay plays.
- **Unknown keys are kept** at every new level: a layout, its sync, a compare option, each template, `desktop.json`'s windows and tabs. A layout id, a grid id or a template the build doesn't know is shown as well as it can be (a grid id falls back to its chart count, then to one chart) and written back as it was.
- **Absent stays absent.** Reading a state writes nothing. A state without `layouts` is one unnamed layout made from the top-level keys, and `layouts` and `layoutId` are written only by the first action that needs an id (decision 1).
- **Today's browser version keeps working** on every file stage 3 writes: it reads `layout`, `panes`, `active`, `compare` and `settings.sync*` as it does now and keeps every key it doesn't know.
- **Frame and memory limits.** Stage 1a's, 1b's and 2's bounds hold for one chart. "Performance budgets" below adds the grid's own. Every chart in a grid records its body and replays it; a frame in which one chart's crosshair moved rebuilds no other chart's body.
- **Golden images are drawn by CI** (linux/amd64, Mesa llvmpipe, 1× and 2×, at most 0.1% of pixels differing by more than 2/255 and no 32×32 tile with more than 16). A new image comes from the `golden-diff` artifact after somebody has looked at it. A pull request's head is green.
- **Our own icons.** The grid icons, Compare, Replay and its toolbar, Save, the tab strip's: SVGs of ours in `internal/desktop/icons/src`, drawn from TradingView's layout of the picture (which cells, how many) and never from its files or a screenshot.
- **Names as TradingView writes them, sentences in our words.** "Layout setup", "Sync in layout", "Same % scale", "Jump to real-time", "Save indicator template…" are TradingView's; every hint and toast sentence is ours.
- **Measured, not guessed.** A number in a task names its row of the measurements file. (P) is a proposal; (browser) is today's browser version's; (help) is read from TradingView's help pages where the feature needs a paid plan to see. None reaches code without a line in the measurements file or in the pull request's list of differences. A task that puts something on screen ends with a side-by-side comparison in both themes.
- **The README is current** before anything merges to `main`. Every pull request that changes the program ends with a README task; PR 0 changes only the spec files.
- UI is tested through `kit/kittest` and golden images. No network in tests; no port 3777 or 3778; no data folder but `t.TempDir()`. The desktop's window tests run under `caffeinate -di`, ended with the test.
- Branches and pull requests only. Commit messages are plain, with no AI attribution. The git identity is read (`git config user.email`), never set or overridden.

## Performance budgets

Measured on the reference Mac at 1280 × 800, 2×, each chart on its own slice of the 50k × 1h fixture with 3,000 bars loaded. The numbers are proposals (P) until Task L21 has measured the first of them; a missed bound is reported with its number and looked into, not a reason to change the bound. CI fails over twice the op-build bounds (`TRADECRAFT_PERF_BUDGET=ci`).

| What | Bound | Checked in |
|---|---|---|
| 16 charts, idle for 10 s | no frame but the bottom bar's minute | L21 `TestSixteenChartsAskForNoFrames` |
| The pointer moving over one of 16 charts, crosshair sync on | no chart's body is built again (`Chart.BodyBuilds` of all 16 unchanged); frame p99 at most 8 ms | L23 `TestASyncedCrosshairRebuildsNoBody`, L21's measured run |
| Panning one of 16 charts, time sync off | that chart's body only; frame p99 at most 8 ms | L21 `TestPanningOneChartBuildsOneBody` |
| Panning one of 16 charts, time sync on | each chart builds its body once per frame at most; frame p99 at most 12 ms (P) | L24 `TestTimeSyncBuildsEachBodyOncePerFrame` |
| Footprint, 16 charts idle | at most 450 MB (P: 60 MB for the window and about 24 MB per chart of 3,000 bars) | L21's measured run |
| Switching the grid from 1 to 16 charts | the next frame shows 16 loading charts; at most 4 loads run at once per window (decision 19) | L19 `TestAtMostFourLoadsAtOnce` |
| Replay at 10× on 16 synced charts | one body build per chart per step; frame p99 at most 8 ms | L28 `TestSyncedReplayStepBuildsEachBodyOnce` |
| An inactive tab with 4 charts | its live feeds stopped; at most 40 MB over the window without it (P) | L46 `TestAHiddenTabStopsItsFeeds`, L46's measured run |
| The page: 4 charts, panning one in Chrome | at least 55 frames a second | L49 |
| The page: load with gzip | at most 8 MB still; stage 3 adds at most 300 KB gzipped (P) | L49 |

## Decisions this plan makes where the specs are open

Each is the plan's call, stated so that the owner can overrule it. "Cost" is what a reversal takes.

1. **Named layouts live in `state.json`** under `layouts`, an object by layout id (`{name, layout, panes, active, sync, splits, updated}`), with `layoutId` naming the one that is open. The top-level `layout`, `panes` and `active`, and `settings.syncSymbol` and `settings.syncCrosshair`, stay the open layout's working copy, so that today's browser version and a build before stage 3 open the layout last used. `layouts[id]` is the saved copy; with autosave on (the default, as on TradingView) every change writes both in one update. The server and the page's saver merge `layouts` by id, as they merge `drawings` by symbol. Cost: a `layouts/` folder of files instead would need its own routes, lock rules and events.
2. **Drawings stay by symbol, shared by every layout and every chart,** as today: TradingView's "sync drawings globally". TradingView's per-layout drawings would need a layout field in schema v2 that today's browser version can't honour. LM2 measures TradingView's default; if it isn't global, the owner decides. Cost of per-layout drawings: a schema change and the browser patch that goes with it.
3. **Grid ids.** The browser's eight ids keep their meaning (`1`, `2v` side by side, `2h` one above the other, `3`, `4`, `6`, `8`, `16`). Every other grid of TradingView's menu gets an id of ours (`3v`, `4h`, `5s`…, in `layouts.Grids`). The menu, its icons and their order are TradingView's (LM1). Today's browser version learns each new id's chart count and shows that many charts in its nearest grid. Cost: none to add a grid later.
4. **A new chart in a grid** takes the active chart's symbol and interval and no indicators (P, LM4). The browser rotates through `1D, 4h, 1h, 15m…`. Cost: one function, `layouts.NewPane`.
5. **Sync is per layout, as on TradingView**, in `layouts[id].sync`. The open layout's symbol and crosshair switches are also written to `settings.syncSymbol` and `settings.syncCrosshair`, which the browser reads. `settings.syncReplay` stays the browser's and is read as "replay follows the layout" (decision 10).
6. **Replay and compare get older bars through `Data.CandlesBefore`**, served by every source that takes an end time: Binance spot and futures, Bybit, Coinbase, Yahoo, and the user's Alpaca, Polygon and OANDA keys. Kraken, BloFin, Nasdaq, Deriv and the CSV imports don't: there, replay starts within the bars a load brings (up to 50,000, `series.MaxBars`) and says so in the "Select date" calendar's limits. "Where history comes from" below has the depths.
7. **Update intervals** of whole minutes up to the chart's interval, the forming bar built from the lower interval's bars, as TradingView shows a forming candle. Seconds and ticks are stage 9's.
8. **Replay speed** is in steps a second: TradingView's list (LM2), 1 per second at the start (P). The speed and update interval are remembered per surface in `Prefs`, not saved in the state (P).
9. **Replay isn't saved.** Closing the window, reloading the page or switching layout ends it (P, LM2). The browser's replay isn't saved either.
10. **Replay in a grid follows the layout**: every chart of the layout cuts at the same moment, each at its own last finished bar, as the browser does with "All charts" ticked. TradingView's multi-chart replay needs a paid plan to see (LM4); until then (help) and `settings.syncReplay`, on when absent (P).
11. **Compare options in `compareOpts`,** an object by symbol beside the browser's `compare` list (`{scale: "percent" | "price" | "pane", color, width, hidden}`). Every compare symbol stays in `compare`, so the browser shows each one its one way (a percent line). Cost: none; a compare indicator in `indicators` instead would hide it from the browser.
12. **Templates are in `state.json`,** shared by both surfaces: `indicatorTemplates` and `chartTemplates` by id, `drawingTemplates` by tool type, each a list. TradingView keeps them in the account. Cost: one key each.
13. **Autosave is a setting, `settings.autosave`, on when absent.** With it off the working copy is still written (a crash loses nothing) and `layouts[id]` only by Save; the Save button shows the unsaved mark while the two differ, and opening another layout asks first (LM2 measures the question; P: Save, Don't save, Cancel).
14. **A tab is one named layout.** ⌘T opens a new unnamed layout with one chart of the active chart's symbol and interval (P, LM3). The tab that has the keyboard names the open layout (`layoutId`), so the page and today's browser follow the desktop's focused tab.
15. **Tabs in the title bar:** on macOS a cgo hook makes the title bar transparent over the content and keeps the native traffic lights, as TradingView Desktop's Electron window does; on Windows the window is undecorated and draws its own minimise, maximise and close buttons; on Linux the strip is a row under the system's decorations (P). Task L43 checks Gio v0.10.3 can do the first two before the strip is built on it.
16. **One process, many windows,** each a Gio `app.Window` with its own goroutine and its own tabs' shells, sharing one `state.Store`, one `Data` and one prefs keeper. A tab that isn't shown stops its charts' live feeds and loads them again when shown (P).
17. **Following the system's theme is a desktop preference** (`desktop.json`, `"theme": "system"`), applied without writing `settings.theme`, so the browser and the page keep the theme they were given. Cost: a third value of `settings.theme` that today's browser version would have to learn.
18. **The proxy** is one URL (`http://`, `https://` or `socks5://`) in `desktop.json`, used by every data request and socket of the desktop process; without it, the system's `HTTPS_PROXY` and `HTTP_PROXY` apply as today. The headless server keeps the environment variables only.
19. **At most four chart loads at once per window** (P), the rest queued in the grid's order with the active chart first, so that 16 charts don't trip a source's rate limit.
20. **One undo stack per tab,** for every chart in it, as stage 2's entries already carry their symbol (P, LM4).
21. **A synced crosshair** draws its vertical line at the same time in every other chart, and its horizontal line only in a chart of the same symbol (P, LM4). The other charts' legends show their bar at that time.
22. **Time sync keeps each chart's own bar spacing** and moves each chart so that the time under the pointer's chart's right edge is at its right edge (P, LM4).
23. **Maximize (`⌥↵`) isn't saved; splitter positions are,** in `layouts[id].splits` (P).
24. **The page's address per layout is `/app/chart/<id>/`**, TradingView's `/chart/<id>/` under `/app`, with `?symbol=` and `?interval=` as stage 1c reads them.
25. **The Settings dialog's Template applies to every chart** of the window, since `settings.look` is one for all (P). TradingView's chart template is per chart (LM2).
26. **Tasks have the letter L and their own numbers** (L1 to L52, LM1 to LM4 for measuring), so that they can't be taken for stage 2's D or stage 1c's W.

## Where history comes from

Each depth is confirmed by L1's first step against the source and written into `docs/data-sources.md`; until then each is (P), from the sources' documentation.

| Source | Key | End time parameter | How far back | Per request |
|---|---|---|---|---|
| Binance spot | none | `endTime` | each pair's listing (BTCUSDT from 2017-08), every interval to 1s | 1,000 bars |
| Binance futures | none | `endTime` | listing (BTCUSDT perpetual from 2019-09) | 1,500 |
| Bybit | none | `end` | listing | 1,000 |
| Coinbase | none | `end` | listing (BTC-USD 2015), 1m to 1D | 300 |
| Yahoo | none | `period2` | 1D, 1W, 1M: the whole history; 1h: 730 days; 5m to 30m: 60 days; 1m: 30 days | the window asked for |
| Alpaca (free IEX key) | user's | `end` | US stocks and ETFs from 2016, every interval | 10,000 |
| Polygon (free key) | user's | `to` | two years on the free plan, 5 requests a minute | 50,000 |
| OANDA (practice token) | user's | `to` | forex and CFDs from 2005 | 5,000 |
| Kraken, BloFin, Nasdaq, Deriv, CSV imports | | none | what one load brings | |

A replay or a compare asks for at most `series.MaxBars` bars before a time, in the source's pages; the server's cache keeps them as it keeps today's loads.

## What couldn't be measured, and what the plan does until it is

The plan files call PR 0's sections of the measurements file [L] (LM1, the visitor's pass), [A] (LM2, the free account's), [D] (LM3, TradingView Desktop) and [P] (LM4, what needs a paid plan) until their numbers are known. "Visitor" is tradingview.com without signing in. "Account" is the owner's free account, signed in in Chrome. "Desktop" is TradingView Desktop on the owner's Mac, through Computer Use. "Paid" needs a plan with several charts per tab, intraday replay or update intervals, which the owner's account doesn't have; LM4 asks the owner whether to start TradingView's trial or check those rows by hand, and otherwise takes them from TradingView's help pages, marked (help). Until a row is measured the proposal holds, marked (P) in the code's comments.

| Not measured | Needs | Proposal (P) | Used by |
|---|---|---|---|
| The Layout setup menu: its grids, sections, order, icons, sizes, the sync rows and their hints | Visitor | the grids of `layouts.Grids` in chart-count order, 40 dp rows of icons | L18 |
| The gap between charts, the active chart's frame (colour, width), the splitter's hit width, cursor and limits | Paid | 4 dp of the page colour between charts (section 13's gaps); a 1 dp #2962ff frame inside the active chart; a 6 dp hit strip; charts at least 120 × 80 dp | L19, L20 |
| What a new chart in a grid shows | Paid | decision 4 | L19 |
| Maximize: key, double-click, what the others do | Paid | `⌥↵` (section 12) toggles; the others are hidden, not closed | L20 |
| A synced crosshair's lines and legends in the other charts; what time sync keeps | Paid | decisions 21 and 22 | L23, L24 |
| Interval and symbol sync switched on: do the others change at once | Paid | they take the active chart's at once | L22 |
| Date range sync with a range tab and Go to | Paid | every chart gets the range on its own interval | L24 |
| Compare's dialog: size, rows, the per-row buttons for the three scales, the default colours and width, the legend row and its buttons | Visitor, Account | symbol search's dialog with the three choices as a row's trailing buttons; the browser's palette `#ff9800, #e91e63, #00bcd4, #8bc34a, #9c27b0`, 2 dp | L30 |
| What Same % scale measures from (the first visible bar or the first bar) | Visitor | the first visible bar, as the percent scale of stage 1a | L15 |
| The Replay button, the select-bar line and pointer, what's dimmed, the replay toolbar's place, size, buttons, menus and tooltips | Account (daily replay is free) | measured in L26's first step; nothing is built from a guess | L26 |
| Replay's speeds, keys, the watermark, what the legend and last price show | Account | 1, 3, 5, 10 steps a second and 0.5, 0.3, 0.1; `⇧→` steps; `⇧↓` plays and pauses | L25, L26 |
| Update interval's list and how a forming bar looks | Paid | decision 7 | L25, L27 |
| Multi-chart replay | Paid | decision 10 | L28 |
| How far back "Select date" goes, "first available date", "random bar" | Account | decision 6; random bar is uniform over the bars from the 100th to the 100th from the end | L25 |
| The Save button, the Manage layouts menu, the save, rename and load dialogs, autosave, recently used, "unsaved changes" question | Account | measured in L38's and L39's first steps | L38, L39 |
| How many layouts a free account keeps | Account | no limit in TradeCraft | L37 |
| Where drawings belong: a layout or a symbol | Account | decision 2 | none |
| Indicator templates: the chevron's menu, the save dialog, what applying does to the chart's indicators, symbol and interval | Account | applying replaces the indicators; symbol and interval only when the template remembers them | L33 |
| Drawing templates: the dialog's Template list, "Save as", "Apply default", the floating toolbar's template button | Account | the dialog's select only | L34 |
| The Settings dialog's Template › Save as…: its dialog, and whether a chart template is per chart | Account | decision 25 | L35 |
| One undo stack per layout or per chart | Paid | decision 20 | L19 |
| TradingView Desktop: the tab strip (heights, colours, widths, close and + buttons, the traffic lights' place), a new tab's content, ⌘T, ⌘W, ⌘N, ⇧⌘T, dragging a tab out, the tab's menu, restoring at launch | Desktop | measured in LM3 | L43 to L46 |
| TradingView Desktop: sync across tabs and windows (where it is switched, what it covers) | Desktop | symbol, interval, date range and crosshair, each a switch in the Layout setup menu's own section "Sync across tabs" (P) | L47 |
| TradingView Desktop: the theme's System choice, launch at login, the proxy setting, where each is | Desktop | the macOS menu's Color theme (section 22) and the Settings dialog's own section (P) | L5 to L7 |

## Departures from today's browser version (TradingView wins)

| Item | Browser today | Stage 3 does (TradingView) |
|---|---|---|
| Grid | a select with eight grids | the Layout setup menu with TradingView's grids and icons; splitters; maximize |
| Sync | "Sync symbol" checkbox in the toolbar; crosshair sync in Settings; "All charts" in the replay bar | Sync in layout: Symbol, Interval, Crosshair, Time, Date range, in the Layout setup menu, per layout |
| A new chart in the grid | the first chart's symbol and the next of eight intervals | decision 4 |
| Compare | one mode, a percent line, fixed palette | three scales, legend rows with their buttons, a colour per compare |
| Replay's start | a toast, then a click on a bar | the select-bar line that follows the pointer, plus Select date, first available date and random bar |
| Replay's bar | ◀◀ ▶ ▶▶, a speed select, "Jump to…", Exit, inside the chart | TradingView's replay toolbar under the chart, with its speeds and update intervals; a step back only if LM2 finds one |
| Replay's history | the bars loaded | older bars from the source (decision 6) |
| Layouts | one, unnamed | named layouts with TradingView's Save, menu and dialogs |
| Templates | none | indicator, drawing and chart templates |

## Differences from TradingView that stay

The design's own (name and logo, our icons, our sentences, no TradingView services, Inter). Known now for stage 3; a task that finds another adds it to its pull request.

| Difference | Reason |
|---|---|
| No limit on charts, layouts or templates by plan | TradeCraft has no plans; 16 charts is TradingView's most |
| Layouts and templates are on this computer, not in an account; no share or publish | Parity design, non-goals |
| Replay can't start before what a source keeps (Kraken, Nasdaq…) | Decision 6 |
| No update interval under a minute, no tick replay | Stage 9 |
| No replay trading | Stage 4 |
| Drawings are shared by every layout | Decision 2 |
| Following the system's theme doesn't reach the browser or the page | Decision 17 |
| Linux: the tab strip is under the system's title bar | Decision 15 |

## Review Focus

The inputs and conditions the specs don't spell out that are most likely to bite somebody using layouts and replay, most likely first. Each has its test in the task that owns the code.

1. **Two places edit layouts at once:** a desktop tab on layout A while the page has layout B open, and today's browser version writing the top-level `panes`. Nothing is lost but the same key edited twice (last write wins); one layout's panes never land in another's; the mirror follows `layoutId`. Task L11 `TestTwoLayoutsPatchedAtOnceKeepBoth`, Task L37 `TestTheBrowserEditsTheOpenLayout`, Task L44 `TestTwoTabsWriteTheirOwnLayouts`.
2. **A state no stage 3 build wrote, or an odd one:** no `layouts`; a `layout` of `"5"` or `"12x"`; more panes than the grid has and fewer; `active` out of range; `panes: null`; a `layoutId` that names no layout; a layout without `panes`. It reads without writing; the extra panes are kept, not dropped. Task L10 `TestOddLayoutsRead`, Task L12 `TestPanesBeyondTheGridAreKept`.
3. **Replay at the edge of the data:** a start on the first bar; a source without history before; playing past the loaded bars while the next page loads or after it failed; live bars arriving during replay; a symbol, interval or layout change during replay. Task L27 `TestReplayWaitsForTheNextPage`, `TestReplayOnASourceWithoutHistory`, `TestLiveBarsDontReachAReplay`, Task L26 `TestASymbolChangeEndsTheReplay`.
4. **Sixteen charts with failures and changes under way:** some symbols fail, a source rate-limits, a load is slow while the grid shrinks to one chart. A load for a slot that is gone never lands on another slot; the active slot's index stays right when slots go. Task L19 `TestALoadForARemovedChartIsDropped`, `TestShrinkingTheGridKeepsTheActiveChart`.
5. **Compare against mismatched sessions:** a stock compared on a crypto chart (weekends and nights), a compare symbol that fails or has fewer bars, the chart's own symbol, the same symbol twice. Task L15 `TestCompareAlignsByTime`, Task L30 `TestACompareThatFailsSaysSoInTheLegend`, `TestTheChartsOwnSymbolCantBeCompared`.

## What stage 3 needs from stages 1c and 2

Neither was merged when this plan was written: stage 1c is `web/stage-1c`, stage 2's PRs 1 and 2 are `app/stage-2-1-model` and `app/stage-2-2-layer`, and its PRs 3 to 11 are being built.

- **PR 1 needs stage 1c merged** and touches no file stage 2 touches: `internal/providers`, the server's candles route, `internal/webclient`, `shell/data.go` and the test fakes. **PR 2 needs stage 1c and stage 2's PR 2 merged:** it is mostly `cmd/tradecraft-desktop`, `macmenu` and new desktop packages, with a few lines in `shell/view.go`, `prefs.go`, `shell.go` and `mainmenu.go` that stage 2's later pull requests also change, for the controller to merge. Both start while stage 2 is still being built.
- **PR 3 needs stage 1c and stage 2's PR 1 merged** (`internal/state/state.go` has schema v2 and `Parts`).
- **PR 4 needs stage 2's PR 10 merged,** the last that changes `chart/input.go` and `chart/overlay.go`.
- **PRs 5 and after need all of stage 2 merged:** the slot refactor (L17) moves every shell field that holds a chart, including stage 2's drawing state, undo stack and floating toolbar.
- **If stage 1c's go/no-go has failed,** the page's tasks (L48, L49 and the page halves of L11 and L41) go, and stage 3 is desktop and today's browser version only; the rest stands.

## Pull requests

Each has its own branch, cut from `main` when what it needs has merged ("Order").

| PR | Branch | Plan file | Tasks | Count | Usable result |
|---|---|---|---|---|---|
| 0 | `docs/stage-3-measurements` | `2026-12-09-stage-3-pr0-measurements.md` | LM1 to LM4 | 4 | The open rows above measured, read from help pages, or marked as still open |
| 1 | `app/stage-3-1-history` | `2026-12-09-stage-3-pr1-history.md` | L1 to L4, L4a | 5 | `Data.CandlesBefore` from every source that takes an end time, on the desktop, the server and the page |
| 2 | `app/stage-3-2-desktop-settings` | `2026-12-09-stage-3-pr2-desktop-settings.md` | L5 to L9, L9a | 6 | The desktop follows the system's theme, starts at login, and takes a proxy |
| 3 | `app/stage-3-3-model` | `2026-12-09-stage-3-pr3-model.md` | L10 to L12, L12a | 4 | Layouts, sync, compare options and templates in `state.json`, merged by id, kept by today's browser version; the grid catalogue |
| 4 | `app/stage-3-4-chart` | `2026-12-09-stage-3-pr4-chart.md` | L13 to L16, L16a | 5 | The chart takes a synced crosshair, a time to scroll to, a replay cut and compare series, and lays out at a sixteenth of the window |
| 5 | `app/stage-3-5-grid` | `2026-12-09-stage-3-pr5-grid.md` | L17 to L21, L21a | 6 | Up to 16 charts in TradingView's grids, the Layout setup menu, splitters, maximize, the active chart |
| 6 | `app/stage-3-6-sync` | `2026-12-09-stage-3-pr6-sync.md` | L22 to L24, L24a | 4 | Sync in layout: symbol, interval, crosshair, time, date range |
| 7 | `app/stage-3-7-replay` | `2026-12-09-stage-3-pr7-replay.md` | L25 to L29, L29a | 6 | Bar replay with TradingView's toolbar, history pages, update intervals, synced across the layout |
| 8 | `app/stage-3-8-compare` | `2026-12-09-stage-3-pr8-compare.md` | L30 to L32, L32a | 4 | Compare with its three scales, live and in replay |
| 9 | `app/stage-3-9-templates` | `2026-12-09-stage-3-pr9-templates.md` | L33 to L36, L36a | 5 | Indicator, drawing and chart templates; the indicator Style tab's width and style |
| 10 | `app/stage-3-10-layouts` | `2026-12-09-stage-3-pr10-layouts.md` | L37 to L42, L42a | 7 | Named layouts: Save, the Manage layouts menu, the dialogs, autosave, the page's address, pane heights kept |
| 11 | `app/stage-3-11-tabs-windows` | `2026-12-09-stage-3-pr11-tabs-and-windows.md` | L43 to L47, L47a | 6 | Tabs and windows on the desktop, restored at launch, synced across |
| 12 | `app/stage-3-12-web-and-checks` | `2026-12-09-stage-3-pr12-web-and-checks.md` | L48 to L52 | 5 | The same in the page, the round trips with today's version, the limits, the owner's checks |

67 tasks, numbered in the order of the pull requests.

### Order, and what can run side by side

The owner's rule (2026-12-09): run every independent piece at once while quota is plentiful, each agent in its own worktree, one agent on the browser at a time; fall back to two tracks when quota is tight.

```
while stage 2 is built:   PR 0 (browser) ‖ PR 1 (data) ‖ PR 2 (desktop settings)
after stage 2's PR 1:     PR 3 (model)
after stage 2's PR 10:    PR 4 (chart)
after stage 2, PR 3, PR 4: PR 5 (grid)
after PR 5:               track A: PR 6 ── PR 7
                          track B: PR 8 ── PR 9
                          track C: PR 10 ── PR 11
after the three tracks:   PR 12
```

- **PR 0, PR 1 and PR 2 together,** while stage 2 is built. PR 0 touches only the spec files and holds the owner's Chrome and, for LM3, TradingView Desktop: nothing else measures meanwhile. PR 1 and PR 2 share no file but `README.md`; both touch `internal/providers`, PR 1 the sources' files and PR 2 only `providers.go`. PR 2's Task L8 waits for LM3's section [D].
- **PR 3 and PR 4 side by side,** once each can start: `internal/state`, `internal/server/routes_state.go`, `internal/state/remote`, `web/js` and `internal/desktop/layouts` against `internal/desktop/chart`.
- **PR 5 alone.** Everything after it stands on its slots.
- **Tracks A, B and C after PR 5** don't touch the same files, because L17 sets these up:
  - The header is a list of registered items (`header.items`, L17). Compare (PR 8), Replay (PR 7), Layout setup (PR 5), Save and Manage layouts (PR 10) and the Indicators chevron (PR 9) each add theirs from their own file.
  - `slotView`, the view of one chart, has from L17 every field later tasks read (`Compares`, `CompareOpts`, `Heights`), filled in by `viewOf`, so that no track edits `view.go` beyond its own function.
  - `Prefs.Charts` (L17) has every field the tracks remember per surface: the replay's speed and update interval, the Load layout dialog's sort, the switches of sync across tabs.
  - Keys come from a table each file appends to in `init` (`addBinding`, L17), not from `keys.go`'s `bindings` literal.
  - Golden cases and exit checks are one file per pull request, as in stage 2.
- **The overlaps that remain,** each a few lines for the controller to merge: `README.md` in every pull request; `shell/layout.go` (PR 7's replay toolbar sits under the charts; PR 11 lays out a shell in a tab's rectangle); `cmd/tradecraft-desktop/menu.go` and `macmenu` (PR 2's Color theme ▸ System, PR 11's New tab, New window and the closed tab's undo).
- **Inside track A** sync comes before replay, whose cut time sync has to respect (L24). **Inside track B** compare before templates only to keep one agent on the legend at a time. **Inside track C** layouts before tabs, since a tab is a layout.
- **PR 12 after the three tracks.**
- **Comparing with TradingView uses the owner's one Chrome** (and TradingView Desktop for PR 11): those steps run one at a time across the tracks.

### Tasks for a UI-focused implementer

Judged against TradingView, the measurements and golden images: L8, L18 to L20, L26, L30, L32 to L36, L38, L39, L45. The rest are model, geometry, data, state, input logic and the desktop's plumbing.

## File map

| Path | Responsibility | PR |
|---|---|---|
| `internal/providers/history.go`, `history_test.go`, the sources' files | `CandlesBefore` per source | 1 |
| `internal/server/routes_market.go`, `docs/api.md` | `end=` on `/api/candles` | 1 |
| `internal/webclient/data.go`, `internal/desktop/shell/data.go`, `cmd/tradecraft-desktop/data.go`, the shell's `fakeData` | `Data.CandlesBefore` | 1 |
| `internal/desktop/appearance/`, `internal/desktop/autostart/`, `cmd/tradecraft-desktop/proxy.go`, `menu.go`, `prefsfile.go` | System theme, launch at login, proxy | 2 |
| `internal/state/state.go`, `layouts.go`, `templates.go`, `store.go`, `testdata/layouts.json`; `internal/state/remote/saver.go`; `internal/server/routes_state.go` | The model; merging `layouts` by id | 3 |
| `web/js/app.js`, `web/test/layouts.test.mjs` | The browser keeps the new keys and counts the new grids | 3 |
| `internal/desktop/layouts/` | Grids, cells, splits, the open layout's reading and writing | 3 |
| `internal/desktop/chart/sync.go`, `replaycut.go`, `compare.go`, `small_test.go` | The chart's side | 4 |
| `internal/desktop/shell/slot.go`, `grid.go`, `layoutmenu.go`, `splitter.go`, `headeritems.go`, `bindings.go` | Slots, the grid, the menu, splitters, maximize, the header's registry, the keys' table | 5 |
| `internal/desktop/shell/sync.go`, `link.go` | Sync in a layout; the link a tab's shell shares with others | 6, 11 |
| `internal/desktop/replay/`, `internal/desktop/shell/replay.go`, `replaybar.go`, `replaypages.go` | Replay | 7 |
| `internal/desktop/shell/compare.go`, `comparedialog.go` | Compare | 8 |
| `internal/desktop/shell/indtemplates.go`, `drawtemplates.go`, `charttemplates.go`, `indsettings.go`, `drawsettings.go`, `settings.go` | Templates and the indicator Style tab | 9 |
| `internal/desktop/shell/layoutbook.go`, `savebutton.go`, `loaddialog.go`, `internal/webclient/address.go`, `internal/webapp/webapp.go`, `cmd/tradecraft-web/page.go` | Named layouts and the page's address | 10 |
| `internal/desktop/tabs/`, `internal/desktop/nativewin/`, `internal/desktop/shell/link.go`, `hidden.go`, `sharedprefs.go`, `cmd/tradecraft-desktop/windows.go`, `run.go` | Tabs, windows, the title bar and a window's frame, the link between tabs | 11 |
| `internal/desktop/icons/src/` | The grid icons (about 30), Compare, Replay and its toolbar's, Save, the tab strip's | 5, 7, 8, 10, 11 |
| `build/wasm-imports.sh`, `.github/workflows/desktop.yml` | The new packages on the allowed list and in the no-Gio check; the perf job's tests | 3, 5, 7 |
| `docs/superpowers/specs/tradingview-ui-measurements.md` | What PR 0 and each task's first step measured | 0, and every UI task |
| `docs/data-sources.md` | "History before the loaded bars" | 1 |
| `docs/desktop-perf.md`, `docs/web-perf.md` | "Stage 3: many charts" | 5, 12 |
| `README.md` | Current at every merge | every PR |

## Names used across files

Defined in the task named; later tasks use them as written.

- `providers` (L1): `CandlesBefore`, `ErrNoHistory`. `shell.Data.CandlesBefore`, `webclient.Client.CandlesBefore` (L3).
- `appearance` (L5): `Dark() (bool, bool)`, `Watch(func(dark bool)) (stop func())`. `autostart` (L6): `Enabled() (bool, error)`, `Set(on bool, exe string) error`. `cmd/tradecraft-desktop` (L7): `proxyFunc`, `applyProxy`.
- `state` (L10): `State.LayoutID`, `Layouts`, `IndicatorTemplates`, `DrawingTemplates`, `ChartTemplates`; `Layout` (`Name`, `Grid`, `Panes`, `Active`, `Sync`, `Splits`, `Heights`, `Updated`); `Sync` (`Symbol`, `Interval`, `Crosshair`, `Time`, `DateRange`); `Pane.CompareOpts`, `CompareOpt` (`Scale`, `Color`, `Width`, `Hidden`); `Pane.Heights`; `Indicator.Styles`, `LineStyle`; `Settings.Autosave`; `IndicatorTemplate`, `DrawingTemplate`, `ChartTemplate`. (L11) `Parts` and `Settle` return `keyed map[string]map[string]json.RawMessage`.
- `layouts` (L12): `Grid`, `Cell`, `Grids`, `Of`, `Count`, `Rects`, `Split`, `Open` (the open layout's view), `OpenOf`, `Edit`, `SwitchTo`, `NewID`, `NewPane`, `Unnamed`.
- `chart` (L13 to L15): `ShowCrosshairAt`, `HideSyncedCrosshair`, `CrosshairAt`, `ScrollTo`, `RightTime`, `ViewMoved`, `SetReplay`, `Replay`, `ReplayPicking`, `ReplayPicked`, `SetCompares`, `CompareSeries`, `CompareScale` (`ComparePercent`, `ComparePrice`, `ComparePane`), `LegendCompare`.
- `shell` (L17 to L21): `slot`, `slotView`, `Shell.slots`, `cur`, `slotAt`, `activate`, `header.items`, `headerItem`, `addHeaderItem`, `addBinding`, `Prefs.Charts`, `ChartsPrefs`, `gridMenu`, `splitter`, `maximized`. (L22 to L24) `syncSymbol`, `syncInterval`, `syncCrosshair`, `syncTime`. (L47) `link`, `linkEvent`. (L25 to L29) `replay.Session`, `replay.Step`, `replay.Random`, `replayBar`, `startReplay`, `stopReplay`. (L30 to L32) `addCompare`, `removeCompare`, `compareDialog`. (L37 to L42) `book`, `openLayout`, `saveLayout`, `saveLayoutAs`, `renameLayout`, `copyLayout`, `newLayout`, `deleteLayout`, `loadDialog`, `unsaved`. (L33 to L36) `applyIndicatorTemplate`, `saveIndicatorTemplate`, `applyDrawingTemplate`, `applyChartTemplate`. `Config.LayoutID` (L37), `Config.Link` (L47).
- `tabs` (L45): `Strip`, `Tab`, `StripEvent`. `nativewin` (L43): `Install(v app.ViewEvent) Insets`, `Frame`, `SetFrame`, `Displays`. `shell` (L44): `SharedPrefs`, `OpenSharedPrefs`, `Config.SharedPrefs`, `Shell.SetHidden`, `Prefs.Windows`, `WindowPrefs`.

## The parity design's stage 3, item by item

| The parity design says | Tasks |
|---|---|
| Up to 16 charts | L12 (grids), L17 to L21 |
| Sync | L22 to L24 (in a layout); L47 (across tabs and windows) |
| Compare | L1 to L3 (history), L15, L30 to L32 |
| Replay | L1 to L3, L14, L25 to L29 |
| Named layouts | L10 to L12, L37 to L42 |
| Indicator templates, drawing templates | L33, L34; chart templates L35 |
| Tabs, several windows, windows on several monitors, restoring them at launch | L43 to L46 |
| Symbol, interval, date range and crosshair sync across tabs and windows | L47 |
| Following the system's light or dark theme, launch at login, proxy setting | L5 to L7 |
| A stage's golden images and tests are shared; each surface adds a short checklist | L21, L52 (desktop), L48 to L51 (page) |
| Stage 2's leftovers: drawing templates, the indicator Style tab's width and style, pane heights in the layout | L34, L36, L42 |

## Self-review notes

- **Coverage.** Every stage 3 row of the parity design's tables and its stage 3 line maps to a task above; the desktop design's "3. Layouts" line (multi-chart up to 16, symbol and crosshair sync, compare, bar replay) is in it. Stage 2's three leftovers have tasks.
- **Claims about existing code** checked: `state.State` has `Layout *string`, `Panes []Pane`, `Active *int`, `Settings.SyncCrosshair`, `SyncSymbol`, `SyncReplay`; `Pane.Compare []string`; `state.Ordered` has `Keys`, `Get`, `Set`, `Delete`, `Rename`, `Move`, `Clone`; on `web/stage-1c` `State.Parts`, `Settle`, `Merge` and `Store.Patch` merge `drawings` by symbol (`mergeDrawings`) and `remote.Store.begin` diffs keys and drawings; the shell has one `chart *chart.Chart`, `shown view`, `loads`, `live`, `studies`, `ranges`, and `viewOf` reads `panes[active]` and ignores `layout` ("1b shows one chart whatever layout says"); `regionsOf` makes one `chart` rectangle; `Prefs` has `Window`, `SideW`, `SideOpen`, `LegendCollapsed`; `cmd/tradecraft-desktop/run.go` makes one `app.Window`; `macmenu` has a fixed command table; `providers.binanceCandles` pages back with `endTime`; `series.MaxBars` is 50,000; `web/js/app.js` has `LAYOUTS = {1, 2v, 2h, 3, 4, 6, 8, 16}` and skips an unknown indicator id while keeping it.
- **Less detailed on purpose,** each with what is to be pinned down in its task: L26 and L39 (their first step measures the toolbar and the dialogs; nothing about their look is proposed here), L43 (a spike decides the title bar), L5 to L7 (where TradingView Desktop puts the switches is LM3's).
- **Proportion.** The specs' stage 3 lines are short; the plan is long because stage 3 is thirteen pull requests and most of its look is still to be measured. Tasks give signatures, values and test names with their assertions, and leave the bodies to the implementer.
