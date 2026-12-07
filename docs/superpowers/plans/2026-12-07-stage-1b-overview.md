# Stage 1b: Widget Kit and Shell Implementation Plan (overview)

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking. The tasks are in the seven files listed under "Pull requests"; this file holds what they share.

**Goal:** Turn stage 1a's chart in a bare window into the app's shell: a widget kit, a top bar with symbol search, timeframes and chart types, a watchlist, indicators with their panes and dialogs, a bottom bar, live data, and a `state.json` shared safely with the browser UI by making one process the data folder's only writer.

**Architecture:** State first, with no Gio in it: `internal/paths` finds the home, `internal/state` models `state.json` and keeps it in one `Store` per process, `internal/instance` holds the writer's lock, and the browser sends only the keys it changed. Then the kit (`internal/desktop/kit`, `icons`), then the shell (`internal/desktop/shell`) around 1a's chart, which also runs the HTTP server in-process. Live data, the watchlist and indicators each add a package without Gio (`live`, `watch`, `indicators`) and a part of the shell. The chart package grows by studies, panes and a few methods; its cached body and 1a's limits stay.

**Tech Stack:** Go 1.27.1, `gioui.org v0.10.3`, Inter 4.1, `github.com/coder/websocket v1.8.12`, `golang.org/x/sys`, cgo with AppKit on macOS only, node 22 (one JS test), Docker with Mesa llvmpipe in GitHub Actions (golden images).

**Spec:** `docs/superpowers/specs/2026-12-06-native-desktop-design.md` ("Stages / 1b", and "Data folder", "Rendering and text", "Input", "Live data", "UI building blocks", "Testing", "Decisions to confirm") and `docs/superpowers/specs/tradingview-drawing-tools.md` (sections 1.1, 1.13, 2, 3, 4, 5). The browser UI being matched is `web/index.html`, `web/css/app.css` and `web/js/{app,chart,watchlist,panels,resize,api}.js`. 1a's plan and ledger: `docs/superpowers/plans/2026-12-06-stage-1a-chart-engine.md`, `.superpowers/sdd/2026-12-06-stage-1a-chart-engine/progress.md`.

## Global Constraints

- Gio stays at `gioui.org v0.10.3`. No new module dependencies in 1b: `gioui.org/x` (file dialogs, notifications) is not needed until later stages.
- TradingView's look and behaviour; only the TradeCraft name and logo are our own. No TradingView icons, assets or sentence-length copy. Icons are our own drawings. When behaviour is open, do what TradingView does and say so.
- No JavaScript in the desktop UI. Custom indicators stay user JavaScript run by `internal/customjs`.
- Where a plan departs from the browser UI to follow TradingView, the departure is in "Departures from the browser UI" below. Nothing else changes behaviour silently.
- Light on low-power machines: nothing runs on the UI thread that can run elsewhere (loads, search, quotes, indicator maths, file writes); no frame is drawn when nothing changed; a timed frame is asked for once, at its deadline.
- 1a's limits still hold with the shell around the chart (design "Stages / 1a / Exit"): op-build p99 at most 1.5 ms for candles and 3.0 ms for every other type, frame p99 at most 8 ms, 60 fps while panning, idle footprint at most 150 MB, panning within 250 MB at about 1,280 bars and 300 MB zoomed out, on the reference Mac with the 50k × 1h fixture. CI fails over twice the op-build bounds. Idle CPU is 0 ms over 10 s while no live data arrives, apart from the bottom bar's clock (one frame a minute).
- `internal/paths`, `internal/state`, `internal/instance`, `internal/filelock`, `internal/desktop/live`, `internal/desktop/watch`, `internal/desktop/indicators` and the packages 1a already keeps free of Gio import nothing from `gioui.org`. CI checks it.
- One bundled font (Inter), system fonts off. Lengths are dp, text sizes sp. Shapes inside one `clip.Path` never overlap, except the stroke pieces 1a's Ruling Z allows.
- Golden images: at most 0.1% of pixels differing by more than 2/255, and no 32×32 tile with more than 16 such pixels, on linux/amd64 with Mesa's software renderer at 1× and 2×. They are drawn by GitHub Actions; a new image comes from the `golden-diff` artifact after someone has looked at it (1a Rulings R, U and W: a commit that needs new goldens may leave the `golden` job red until the commit that adds them; a pull request's head is green).
- UI is tested through Gio's `input.Router` (`kit/kittest`) and golden images. Agents can't send OS-level input on the owner's Mac. What only a person can check is in Task 52.
- No network in tests. No test, and no agent's hand run, uses port 3777 or 3778 or the owner's data folder: tests take `t.TempDir()` and port 0; a hand run takes a temp folder and `-port 3790` (the server) or `-home <temp> -port 0` (the desktop app).
- Branches and pull requests only, never a commit to `main`. Commit messages are plain, with no AI attribution. The git identity is read (`git config user.email`), never set or overridden.
- Each pull request ends with something usable and is opened as soon as its last task is reviewed.

## Assumptions from "Decisions to confirm"

The design leaves these to the owner. 1b builds on the design's proposal for the two it depends on.

| Decision | 1b assumes | If it changes later |
|---|---|---|
| 1. Data folder | The design's order: `QT_DATA_DIR`; `--root` or `TRADECRAFT_ROOT`; portable; source checkout; `os.UserConfigDir()/TradeCraft` | One function, `paths.Resolve`, and its table test. Folders already created under the old rule stay where they are and need a copy by hand, since the first-run import isn't built in 1b |
| 2. Bundled font | Inter, system fonts off, as 1a ships | Every golden image is redrawn (about 160 files with 1a's) and text widths in the kit's size tests change. No code besides `internal/desktop/fonts` |

Decisions 3 to 8 (binaries, packaging ids, the Apple account, the indicator editor, test hardware, performance numbers) aren't touched by 1b, except that Task 52 needs a Windows machine for the exit checklist.

## Decisions this plan makes where the design is open or doesn't fit the code

Each is the plan's call, stated so the owner can overrule it. "Cost" is what a reversal takes.

1. **The lock file is empty; the holder's pid and URL stay in `tradecraft-app.json`.** The design puts them in `tradecraft.lock`. `internal/instance` already writes that record and `tradecraft-cli` already reads it, and on Windows a locked byte range can't be read by another process. Cost: small, one file's format.
2. **A checkout is found with `cli.IsCheckout`'s rule, and the executable's checkout is tried before the working directory's.** The design names `server.ProjectRoot`, which accepts any folder with `web/index.html` and returns its argument when it finds nothing. Cost: a line in `paths.Resolve`.
3. **The CLI keeps its own path rules in 1b** (`cli.FindPaths`: `--root` must be a checkout, no installed home), and only joins the lock. Its rules agree with `internal/paths` for a source checkout, which is the only way TradeCraft runs before packaging. Switching it means its tests that expect "no checkout, no writes" change, which belongs with stage 5's installed and portable copies. Cost of doing it now: one task in PR 1.
4. **The first-run import isn't built in 1b.** It needs a folder picker (`gioui.org/x/explorer`, a new dependency) and installed copies, which arrive in stage 5. The design's first step of it can't happen as written: it looks for a checkout from the working directory, but when there is one, rule 4 has already made it the home. An installed-rule home with no `state.json` starts with the defaults. Cost: none until stage 5.
5. **`Watchlists` and `Drawings` keep their key order; `Strategies` stays raw.** The design's sketch has Go maps, which write keys sorted, and the browser shows watchlists in key order. Cost: none; the sketch's map form would reorder the user's lists.
6. **`desktop.json` has the window's size and mode, not its position.** Gio v0.10.3's `app.Config` has no position. Cost: a cgo hook per OS if the owner wants it.
7. **Package names `kit` and `shell`** for the design's `internal/desktop/widget` and `internal/desktop/app`, which would collide with `gioui.org/widget` and `gioui.org/app` in every file. Cost: a rename.
8. **1a's bare window stays** behind its own flags for measurements and 1a's open owner checks; with no flags `tradecraft-desktop` opens the shell. Cost: none.
9. **A desktop launch on a folder held by a headless server shows a small "already running as a server" window** with the URL, `Open in browser` and `Quit`. The design covers only a second desktop. Cost: small.
10. **`tradecraft serve` isn't added to the desktop binary in 1b.** `cmd/tradecraft` is the headless server until the switch-over (stage 6), and it takes the same lock. Cost: none.
11. **The bottom bar's `%`, `log` and `auto` toggles are built in 1b.** The design assigns them to stage 2 with the price-scale menu, and its own exit step 6 for 1b needs log and auto. The menu stays in stage 2. Percent and inverted are saved as new optional pane keys (`scale`, `inverted`), which the browser keeps without reading; auto isn't saved. Cost: if the keys should be named otherwise, one constant each and a fallback read.
12. **The clock shows seconds only while the chart is live, and minutes otherwise.** TradingView's always shows seconds. A seconds clock would draw a frame a second in an idle window, against the design's idle rule. Cost: one condition.
13. **The status dot is refreshed when a load ends,** not every 60 s as the browser does, for the same reason. Cost: one timer.
14. **Indicator settings follow TradingView's form (tabs Inputs and Style; Defaults, Cancel, Ok) with the browser's fields.** The colour popup is TradingView's swatch grid without the custom colour and opacity, which come with stage 2. Its 70 colours aren't in the spec; stand-ins are used until the owner samples them. Cost: one table.
15. **Volume profiles, markers and bar colours are in 1b** (Tasks 43 and 44), because exit step 1 promises the indicators of a browser-written `state.json` and the browser offers those. Indicator values past the last bar are drawn, but the time axis gets no future labels, which the browser has. Cost of leaving 43 and 44 out: those indicators show a legend row and nothing else.
16. **Panes can't be resized and a pane's scale can't be dragged in 1b.** TradingView allows both; they fit with stage 2's price-scale menu. Cost: a task each.
17. **Live updates on Renko, line break, range bars, Kagi and point & figure are applied at most once a second, and the default box isn't frozen** (1a Ruling Q), as in the browser and on TradingView. Task 31 measures whether that is enough to keep the rebuild on the UI thread. Cost if not: the rebuild moves to a goroutine, a change inside the chart package.
18. **Bars with a price that isn't a number are dropped before the chart gets them** (1a Ruling KK), from loads and from live data. The browser would draw them. Cost: one function.
19. **Hide Others has no `⌥⌘H` in the macOS menu,** so stage 2 can give that key to Hide all drawings as TradingView does. Cost: one line.
20. **Values the spec doesn't record are proposed and marked (P):** tooltip delay and pill, menu row height, the dark theme's menu, toggle and tooltip colours, the bottom bar's height, the interval box and the calendar. Task 52 section C puts each before the owner. Cost: constants in `kit` and three shell files.

## Departures from the browser UI (TradingView wins)

| Item | Browser today | 1b does (TradingView) |
|---|---|---|
| Typing a digit | opens symbol search | opens the change-interval box; letters open symbol search |
| Log scale | a `Log` button in the top bar | `%`, `log` and `auto` toggles at the bottom right; `⌥L`, `⌥P`, `⌥I` |
| Bottom bar | none | range tabs `1D` to `All`, Go to, clock |
| Tooltips | the system's `title` tooltips | dark pills with the name and the shortcut, after a hover delay |
| Chart type | a native select | a menu with the current type as the dark picked row |
| Indicator legend rows | all in the price pane; buttons Settings, Show/hide, Remove | in each indicator's own pane; buttons Hide, Settings, Remove; a chevron collapses the rows |
| Indicator settings | one form; Defaults, Apply | tabs Inputs and Style; Defaults, Cancel, Ok |
| New list, delete list | `prompt()` and `confirm()` | dialogs |
| Shortcuts while a dialog is open | letters still open symbol search unless a field has the focus | no shortcut while a dialog is open or a field has the focus |

Not shown in 1b because their stage hasn't come (the design's "unbuilt tools are not shown"): the drawing toolbar (stage 2); Compare, the layout select, Sync and Replay (stage 3); the Alert button, the Alerts, Calendar and News tabs, the bottom panel with the tester and the other tabs, the indicator editor's button, chart image and CSV export (stage 4). Alerts are still evaluated: the desktop process runs the server, which starts the checker, and a fired alert reaches open browser tabs; the desktop's own toast and OS notification are stage 4.

## Review Focus

The inputs and conditions the design doesn't spell out that are most likely to bite a person using 1b, most likely first. Each has its test in the task that owns the code; the pull-request files list a few more.

1. **A `state.json` that isn't a JSON object** (cut off, or edited by hand). The app starts empty and keeps the bad file as `state.json.bad-<time>` instead of overwriting it. Task 3 `TestOpenKeepsAnUnreadableFile`.
2. **The laptop sleeps or the network drops with a live chart open.** The feed notices a silent socket and reconnects; the chart loads the bars it missed instead of drawing a jump. Task 30 `TestASilentSocketReconnects`, Task 31 `TestAGapReloadsTheSeries`.
3. **Typing faster than the search field gets the keyboard.** Every letter lands in the field and none becomes a shortcut. Task 26 `TestTypingFastKeepsEveryLetter`.
4. **A load that fails or returns nothing.** The chart area says why, the top bar keeps working, the state keeps what the user chose. Task 22 `TestFailedLoadSaysWhy`.
5. **An indicator the desktop doesn't know.** It isn't drawn and it isn't lost from the file. Task 40 `TestAnUnknownIndicatorIsKept`.

## Pull requests

Each pull request has its own branch, stacked in this order. A branch is cut from the one before it and its pull request targets that branch (`desktop/stage-1a` for the first, or `main` once 1a's PR #7 is merged).

| PR | Branch | Plan file | Tasks | Usable result |
|---|---|---|---|---|
| 1 | `desktop/stage-1b-1-state` | `2026-12-07-stage-1b-pr1-state-and-single-writer.md` | 1 to 7 | The browser UI saves only what changed; one process per data folder; `state.json` has a Go model with a round-trip test |
| 2 | `desktop/stage-1b-2-kit` | `2026-12-07-stage-1b-pr2-widget-kit.md` | 8 to 18 | `tradecraft-desktop -gallery` shows every widget; goldens for the kit |
| 3 | `desktop/stage-1b-3-shell` | `2026-12-07-stage-1b-pr3-shell.md` | 19 to 28 | The desktop app starts from `state.json`, serves the browser UI, and has its top bar, search, intervals and chart types |
| 4 | `desktop/stage-1b-4-live` | `2026-12-07-stage-1b-pr4-live-data.md` | 29 to 31 | The chart updates live |
| 5 | `desktop/stage-1b-5-watchlist` | `2026-12-07-stage-1b-pr5-watchlist.md` | 32 to 35 | The watchlist panel |
| 6 | `desktop/stage-1b-6-indicators` | `2026-12-07-stage-1b-pr6-indicators-and-panes.md` | 36 to 45 | Indicators, panes, the Indicators and settings dialogs |
| 7 | `desktop/stage-1b-7-bottom-bar` | `2026-12-07-stage-1b-pr7-bottom-bar-menu-and-checks.md` | 46 to 52 | Bottom bar, Settings, Mac menu, shell measurements, the owner's checklist |

### What can run at the same time

Work that touches no common file can go on in separate worktrees and be rebased onto the stack when its predecessor merges.

- PR 1 (Tasks 1 to 7) and PR 2 (Tasks 8 to 18) share nothing. So do Task 29 and Task 30 (`internal/desktop/live`), Task 33 (`internal/desktop/watch`, after Task 2) and Task 36 (`internal/desktop/indicators`, after Task 2).
- Inside PR 1: Tasks 1, 2 and 4 are independent; 3 follows 2; 5 follows 1, 3 and 4; 6 follows 4; 7 follows 5.
- Inside PR 2: Task 8 first. Then 9 and 10 side by side. Then 11. Then 12. After 12, Tasks 13, 14, 15, 16 and 17 each own their files; 13 and 15 both edit `host.go` and `button.go` by a few lines, so run 13 before 15 or give one implementer both. Task 18 last.
- Inside PR 3: 19 and 20 side by side; 21 and 22 after 20; 23 after 22; then 24, 25, 26 and 27 each own a file (24 first, since the others hang their buttons on the bar); 28 last.
- After PR 3: PR 4's Task 31, PR 5 and PR 6 touch different shell files apart from a few lines in `layout.go`, `view.go` and `studies.go`'s hook; PR 5 and PR 6 can be built side by side if one controller merges the small overlaps. Inside PR 6: 37 then 38 then 39 in the chart package, in that order; 40 after 36 and 37; 41 and 42 after 40, side by side; 43 and 44 after 38, side by side; 45 last.
- Inside PR 7: 46, 49 and 50 are independent; 47 and 48 follow 46; 51 after all; 52 last.

### Tasks for a UI-focused implementer

Tasks whose substance is how things look and feel, judged against `app.css` and golden images: 9, 10 (the drawings), 11, 13, 15, 16, 17, 18, 24, 25, 26, 27, 28, 34, 35, 39, 41, 42, 45, 46, 47, 48 and 49. The rest are logic, data, concurrency or cgo: 1 to 8, 12, 14, 19 to 23, 29 to 33, 36 to 38, 40, 43, 44, 50 and 51.

## File map

| Path | Responsibility | PR |
|---|---|---|
| `internal/paths/` | where the home, `data/` and `custom/` are | 1 |
| `internal/state/` | `state.json`'s types, parsing and writing with unknown, absent and ordered keys; `Store` | 1 |
| `internal/filelock/`, `internal/instance/` | `TryLock`; the writer's lock and record | 1 |
| `internal/server/routes_state.go`, `server.go`, `listen.go` | state through the store, `/api/raise`, shared listen helpers | 1, 3 |
| `cmd/tradecraft/` | takes the lock, uses `paths` | 1 |
| `internal/cli/backend.go` | alert writes under the lock | 1 |
| `web/js/persist.js`, `web/js/app.js`, `web/test/` | changed keys only | 1 |
| `internal/desktop/kit/`, `kit/kittest/` | widgets, popup host, focus set, gallery; the test window | 2, 5, 6, 7 |
| `internal/desktop/icons/` | SVG sources, generator, generated tables | 2 |
| `internal/desktop/goldentest/`, `build/golden/run.sh` | golden comparison for every package | 2 |
| `internal/desktop/theme/` | six new tokens, `Gold` | 2, 6 |
| `internal/desktop/shell/` | the window's content: layout, view of the state, loads, keys, top bar, dialogs, panels, bottom bar | 3 to 7 |
| `internal/desktop/single/`, `internal/desktop/loader/` | writer or raise at start; the generic loader | 3 |
| `cmd/tradecraft-desktop/` | flags, start-up order, 1a's bare window, measurements | 3, 4, 7 |
| `internal/desktop/chart/` | `Shortcuts`, `Status`, `ReplaceSeries`, studies, panes, legend rows and buttons, markers, profiles, `PickBar`, `ShowTimeRange`, `GoToTime` | 3, 4, 6, 7 |
| `internal/desktop/live/` | plan, kline parsing, feed | 4 |
| `internal/desktop/watch/` | watchlist operations, price formats | 5 |
| `internal/desktop/indicators/` | order, panes, sources, timeframes, labels | 6 |
| `internal/desktop/macmenu/` | the macOS menu bar | 7 |
| `.github/workflows/desktop.yml` | `core` job, more packages in `test`, `golden` and `perf` | 1, 2, 7 |

## The design's 1b scope, item by item

| Scope item ("Stages / 1b") | Tasks |
|---|---|
| Widgets: buttons | 11 |
| Widgets: tooltips | 13 (and toasts) |
| Widgets: flyouts, menus | 12 (host), 15 |
| Widgets: dialogs, tabs | 16 |
| Widgets: tables | 17 |
| Widgets: text inputs | 14 |
| Icons (design "UI building blocks") | 10 |
| Top bar with symbol search and timeframes | 24, 26 |
| Chart-type menu | 25 |
| Watchlist panel | 32, 33, 34, 35 |
| Indicators on the chart and in their own panes | 36, 37, 38, 40, 43, 44 |
| Indicator settings dialog | 42; adding one: 41 |
| The legend's hover buttons | 39, 40 |
| Bottom bar: range tabs, Go to, clock | 46, 47 (toggles: 48) |
| Typing a letter to open symbol search | 23, 26 |
| Typing digits to change the interval | 23, 27 |
| The lock file and single-writer server | 4, 5, 6, 21 |
| `internal/state` | 2, 3, 22 |
| The browser's changed-keys `persist()` patch and the per-symbol merge | 3, 5, 7 |
| Data folder resolution (design "Where it is") | 1 |
| Window and panel sizes in `desktop.json` | 20, 32 |
| Live data (design "Live data"; 1a left it to 1b) | 29, 30, 31 |
| Shortcuts printed per platform; none while a text field has the focus | 11, 14, 23 |
| macOS menu bar (design: 1b compares it with TradingView Desktop's) | 50, 52 C9 |
| Golden images and input tests for the UI (design "Testing") | 8, 18, 28, 35, 45, 49 |
| 1a's performance limits with the shell | 38, 51 |
| Go/no-go on Gio after 1b | 52 F |
| First-run import (design "First run of an installed copy") | left out, decision 4 |

## The exit checklist, step by step

"The round-trip test passes": Task 2 `TestRoundTrip`. Each step below is checked by the owner in Task 52 section A; the tasks listed are what makes it pass, and the test named is what an agent can check before that.

| Step | Tasks | Agent's check |
|---|---|---|
| 1. Launch with a browser-written `state.json`: same symbol, timeframe, type, indicators, watchlists, theme | 2, 22, 34, 40 | `TestViewOfTheBrowsersFile`, `TestStartLoadsTheStatesChart`, `TestPanelShowsTheStatesLists`, `TestStudiesFollowTheState` |
| 2. Type `E`, pick ETHUSDT; type `4h` and Enter | 23, 26, 27 | `TestALetterOpensSearch`, `TestKeysPick`, `TestTypeAndEnter` |
| 3. All 15 chart types from the menu | 25 | `TestPickingAType` |
| 4. Add EMA and RSI, change EMA's length, remove RSI from the legend | 39, 40, 41, 42 | `TestPickerAdds`, `TestChangeLength`, `TestRemoveFromTheLegend` |
| 5. Add a watchlist symbol, switch watchlists, open a symbol | 34 | `TestAddASymbol`, `TestSwitchingLists`, `TestOpenASymbol` |
| 6. Toggle log and auto scale; switch themes | 24, 48 | `TestLogToggle`, `TestAutoToggle`, `TestThemeButton` |
| 7. The browser on `localhost` shows the same state; a symbol added there shows in the desktop | 3, 5, 7, 21, 22, 34 | `TestStateRoutes`, `TestABrowserChangeReachesTheWindow`, `TestABrowserChangeShowsUp` |
| 8. A second desktop copy: the first comes forward, the second exits | 4, 21 | `TestStartRaisesTheOther`, `TestRaiseAsksTheWindow` |
| 9. Typing in a dialog's field fires no shortcut; Esc closes the dialog | 14, 16, 23 | `TestNoShortcutWhileTyping`, `TestNoShortcutWhileTheDialogIsOpen`, `TestEscLeavesTheFieldFirst` |
| 10. Quit and relaunch: all still there, and the browser UI still loads the file | 2, 3, 20, 22 | `TestRoundTrip`, `TestClose`, `TestChangeKeepsUnknownPaneKeys`, `TestAnUnknownIndicatorIsKept` |

## 1a's ledger, item by item

The ledger's final review report itself was not saved in `.superpowers/sdd/2026-12-06-stage-1a-chart-engine/` (the folder has the fix-wave report, the task reports and the diffs). What the review asked of 1b is taken from Rulings HH, II, JJ and KK, the fix-wave report's concerns and PR #7's "Left for stage 1b".

| Ledger entry | Lands in |
|---|---|
| Carry to 1b: `⌥L`, `⌥P`, `⌥I` fire while a text field has the focus (task 14's report recommends telling the chart not to read keys) | 14 (`FocusSet`), 19, 23 |
| Carry to 1b: held keys repeat the toggle; `⌥` released first; X11 repeat | 23; hands-on in 52 B4 |
| Task 14 report: `⌥I` starts an accent on macOS, which may swallow the next Esc, Enter or arrow | 52 B3 (a person must press the keys) |
| Ruling II, Important 4: shortcuts go to the first chart laid out | 19 (`Shortcuts` off), 23 (the shell sends them to the chart on screen) |
| Ruling II, Important 7: the shell can't see why a chart is blank | 19 (`Status`), 22 (the messages) |
| Ruling II: the API the chart needs for panes | 37, 38, 39, 43, 44 |
| Ruling II: the API the chart needs for live data | 31 (`ReplaceSeries`; `UpdateLastBar` already goes by time) |
| Ruling II: the API the chart needs for drawing tools | Left out: stage 2 builds drawings and defines that API with them. Task 42's `PickBar` is the one click hook 1b needs |
| Ruling JJ: in-chart shortcuts stay for 1a's window; 1b moves them to the shell | 19, 23; the bare window keeps them (decision 8) |
| Ruling Q: whether to freeze the default Renko box under live updates | 31, decision 17: not frozen |
| Ruling KK: Heikin Ashi stays empty after one bar that isn't a number | 22 and 31 (`cleanBars`), decision 18 |
| Fix-wave concern: replacing an old bar doesn't recompute overlay values | 40 (a run after live bars) |
| Task 2: empty transform output can mean "size too small for the data" | 19 (`NothingToShow`), 22 (its message) |
| Task 2 minor: a minimum box size belongs to the settings in 1b | Left out: neither UI has a box-size setting yet; it comes with the chart-type settings. Rulings H and I already stop the runaway cases |
| Task 7 minors: no `ThemeFor` table test; `main.go` sets the font twice | 9 (`TestThemesHaveEveryToken`); the second goes when `main.go` is split in 20 |
| Task 17 minor: the legend vanishes when no bar in view has a price | 19 |
| Task 17 minor: `VolumeUnit` is wrong for spread symbols outside the legend | Left out: spreads and compare are stage 3 |
| Task 20 minor: the EMA is computed on the UI thread on a type change | 40 |
| Task 20 minors: generic `BENCH`/`HOLD` names; the bare toolbar shows the chart type | Left out: they concern the bare measurement window only |
| Task 10 minor: apt packages in the golden image are unpinned | Left out: the base image is pinned by digest; pinning apt versions breaks whenever Debian drops one. Task 8 touches `run.sh` only |
| Ruling BB: a hovered series isn't lifted above the volume | Left out: a look detail of 1a's chart, not part of the shell |
| Carries to Task 19 and 21 (memory of line with markers, Kagi, P&F; texture release) | 1a's own open work (Tasks 21 and 22 there). Task 51 measures the shell with candles and doesn't change those types |
| PR #7 "Left for stage 1b": live data and the Renko box; shortcuts to the window; why a chart is empty | 29 to 31; 23; 19 and 22 |

## Self-review notes

- **Coverage.** Every line of the design's 1b paragraph, the ten exit steps and every 1b-bound ledger entry maps to a task or to a stated omission in the three tables above. The design sections that bind 1b: "Data folder" (Tasks 1 to 7, 20, 21; first-run import left out), "`internal/state`" (2, 3), "Rendering and text" (constraints; 9, 38, 51), "Input" (unchanged from 1a; pinch still reaches the chart through the shell's `chartRect`, Task 20), "Live data" (29 to 31), "UI building blocks" (10 to 17, 50; notifications, file dialogs and the emoji font belong to later stages), "Testing" (8, 18, 28, 35, 45, 51).
- **Claims about existing code** were checked against the tree at `1ed9723`: `internal/filelock` has only the blocking `Lock`; `internal/instance` writes `tradecraft-app.json` and has no lock; `internal/paths` and `internal/state` don't exist; `PUT /api/state` merges top-level keys only (`routes_state.go`); `persist()` sends the whole state; `server.ProjectRoot` returns its argument when it finds no `web/index.html`; the chart reads `⌥L/P/I/R` itself (`input.go`, `handleKeys`) and has one pane; `Data.Lines` are the only overlays; `desktop.yml` tests only `internal/series`, `internal/desktop` and `cmd/tradecraft-desktop`; the golden helpers are test files of the chart package; `coder/websocket` is used only by `providers/deriv.go`; Gio's `app.Config` has `Size`, `Mode` and `Focused` and no position; `system.ActionRaise` exists for macOS, Windows and X11.
- **Names used across files.** `paths.Home`, `Resolve`, `OS`; `state.State`, `Pane`, `Indicator`, `Ordered`, `NewOrdered`, `Parse`, `SameJSON`, `Store`, `Open`, `View`, `Patch`, `Update`, `Subscribe`, `Change`; `instance.Acquire`, `Held`, `Writer`, `Holder`; `filelock.TryLock`; `server.Config.State`, `Config.Raise`, `Listen`; `kit.Theme`, `Button`, `ButtonKind`, `Shortcut`, `Host`, `Popup`, `Tip`, `TextField`, `FocusSet`, `Menu`, `Select`, `Dialog`, `Tabs`, `Field`, `Grid`, `List`, `Table`, `Resizer`, `Palette`, `Calendar`; `kittest.Window`; `goldentest.Render`, `Check`; `icons.Icon`; `shell.Config`, `Data`, `Shell`, `Prefs`, `view`, `change`, `setSymbol`, `setTf`, `setType`, `setTheme`, `normalizeTf`, `openSearch`, `onLetter`, `onDigit`, `onBars`, `price`; `single.Start`, `ErrRaised`; `loader.Loader`; `live.Plan`, `PlanFor`, `Feed`, `Update`, `Deps`; `watch.Lists`, `Default`, `Shown`, `Move`; `indicators.Spec`, `Result`, `Run`, `ParamsLabel`; `chart.Status`, `Shortcuts`, `ToggleMode`, `ReplaceSeries`, `Study`, `Series`, `SetStudies`, `LegendEvents`, `LegendHover`, `PickBar`, `ShowTimeRange`, `GoToTime`.
- **Less detailed on purpose,** each with what is to be pinned down written in its task: Task 31 (whether one update a second is enough for rebuilt chart types), Task 38 (the op-build cost of panes), Task 42 (the palette's colours), Task 43 (marker sizes, from Lightweight Charts' source), Task 44 (the profile drawings, from `volume-profile.js`), Task 50 (how AppKit treats a disabled item's key), and the (P) values of PR 2 and PR 7.
- **Proportion.** The design is 685 lines, of which 1b's own paragraph is 25; this plan is long because 1b is seven pull requests. PR 1 carries full test code as the first to be built; later files give signatures, the browser's and TradingView's exact values, and each test's name with its assertions.
