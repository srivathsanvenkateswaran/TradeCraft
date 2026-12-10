# Stage 3, PR 12: The Page, the Round Trips and the Stage's Checks Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Everything stage 3 built for both surfaces works in the page at `/app` in Chrome, Firefox and Safari; files written by the app open in today's browser version and the other way round; the page and the desktop are within the stage's limits; the stage is compared with TradingView and checked by the owner.

**Architecture:** No new feature. The page's key forwarding learns stage 3's keys and cancels the browser's own where TradingView does; the page's limits are measured with 4 and 16 charts; round trips run the browser version's saver in node against fixtures the app wrote, and the Go store against what the browser wrote; the checklists are the stage's exit.

**Tech Stack:** Go 1.27.1, node 22 (`web/test`), the Playwright tools in the owner's Chrome (one agent at a time), Firefox and Safari by hand, stage 1c's `build/webbench`.

**Spec:** parity design ("Each stage now ends with both surfaces working … A stage's golden images and tests are shared; each surface adds a short checklist", "Limits for the web version", "Exactly like TradingView": compared at the end of each stage); overview "Performance budgets", Review Focus 1 to 5; measurements 26 to 29 (the page's keys, wheel, address and browsers); stage 1c's `cmd/tradecraft-web/keys.go`, `internal/webclient/keys.go`, `docs/web-perf.md`.

## Global Constraints

The overview's apply. For this PR:

- Branch `app/stage-3-12-web-and-checks`, cut from `main` once PRs 1 to 11 have merged.
- The page has no tabs or windows: ⌘T, ⌘W, ⌘N and ⌘L are the browser's, as stage 1c has them.
- Measuring uses the owner's one Chrome; nothing else measures meanwhile.

## Review Focus

- **Sixteen charts in a page and the browser's six connections to a host.** Each chart that polls through the server and the state's event stream share them. Expected: polls queue and none starves the event stream; a chart's live price is at most one poll period late with 16 charts (P). Task L49 `TestSixteenPollingChartsKeepTheEventStream`.
- **The browser's own keys.** `⌘S` would save the page, `.` is typed nowhere, `⌥↵` may be the browser's. Expected: as TradingView's page does (section 31.7's keys, 26's method). Task L48 `TestCmdSIsTheLayoutsInThePage`.
- **Today's browser version on a file with a grid it doesn't have.** Expected: with L12's patch it knows every grid's count, shows that many charts in its nearest grid and keeps them; only a grid id newer than this stage's (count unknown, so one chart) makes its next save drop the panes beyond the first, and that save goes to its own layout through the header. Task L50 `TestTheBrowserOnAFiveChartLayout`, `TestTheBrowserOnAnUnknownGrid`.
- **Today's browser version left open across a layout opened elsewhere.** Expected: its next save lands in the layout it loaded, never the one opened since; an older cached script without the header gets the 409 and the reload message. Task L50 `the browser's save after a switch goes to its own layout`.

---

### Task L48: Stage 3's keys and pointers in the page

**Files:**
- Modify: `internal/webclient/keys.go`, `keys_test.go`, `cmd/tradecraft-web/keys.go`, `keys_test.go`, `cmd/tradecraft-web/gesture.go` if a splitter's drag needs the pointer captured

**Interfaces:**
- Consumes: the shell's `addBinding` rows marked `Web: true` (`⌘S`, `.`, `⌥↵`, `⌥` + click, Tab and `⇧Tab`, the replay keys `⇧↓` and `⇧→`; section 31.7), stage 1c's forwarding by `code`.
- Produces: nothing new to call.

- [ ] **Step 1: Write the failing tests:** `TestCmdSIsTheLayoutsInThePage` (the browser's default is prevented and the shell saves); `TestDotOpensLoadInThePage`; `TestOptionEnterMaximizesInThePage` (forwarded by `code` on a Mac, where the key is `Enter`); `TestTheReplayKeysInThePage`; `TestBrowserKeysStayTheBrowsers` (`⌘T`, `⌘W`, `⌘N` are not prevented); `TestASplitterDragKeepsThePointer` (a drag that leaves the canvas ends on release).
- [ ] **Step 2: Run** `go test ./internal/webclient/ ./cmd/tradecraft-web/ -run 'CmdSIs|DotOpens|OptionEnter|ReplayKeys|BrowserKeys|SplitterDrag'` (the page's tests under node, as stage 1c runs them). Expected: FAIL.
- [ ] **Step 3: Implement.**
- [ ] **Step 4: Run** both packages. Expected: PASS.
- [ ] **Step 5: Check** in Chrome, Firefox and Safari: a 4-chart grid, sync, compare, replay, save and load a layout, a template, the address `/app/chart/<id>/`; list what fails in the pull request and fix it or say why not.
- [ ] **Step 6: Commit** `git commit -m "Page: stage 3's keys, and the layouts, replay and compare in three browsers"`

---

### Task L49: The page's limits with many charts

**Files:**
- Modify: `build/webbench/main.go` (a grid scenario), `cmd/tradecraft-web/bench.go`, `docs/web-perf.md` ("Stage 3")

- [ ] **Step 1: Write the failing tests:** `TestSixteenPollingChartsKeepTheEventStream` (a server test with 16 symbols on polled sources and the event stream open: a state change reaches the page within a second); `TestTheBenchHasAGridScenario`.
- [ ] **Step 2: Run** `go test ./internal/server/ ./build/webbench/ -run 'SixteenPolling|GridScenario'`. Expected: FAIL.
- [ ] **Step 3: Implement.**
- [ ] **Step 4: Measure** in Chrome on the reference Mac: the page's gzipped size against stage 1c's (at most 300 KB more, P); 4 charts, panning one (at least 55 frames a second); 16 charts loaded on the fixture server (time to the last chart's first bars); idle with 16 charts (no frames). Firefox and Safari's numbers are recorded, not limited. Write `docs/web-perf.md`'s "Stage 3".
- [ ] **Step 5: Commit** `git commit -m "Page: the limits with a grid of charts"`

---

### Task L50: Round trips with today's browser version

**Files:**
- Create: `web/test/stage3.test.mjs`, `internal/state/testdata/stage3-app.json` (written by the app in a test), `internal/state/testdata/stage3-browser.json` (written by the browser's saver in node)
- Modify: `internal/state/state_test.go`

- [ ] **Step 1: Write the failing tests:** node: `the browser opens the app's layout` (the mirror's panes, its grid count, its compares as percent lines, the global drawings only, `settings.look`, `layouts` and templates untouched after a save), `the browser's save sends no layouts`, `the browser's save after a switch goes to its own layout` (against the Go server in a test process, as stage 1c's round trips run); Go: `TestTheAppReadsTheBrowsersSave` (the browser's edits to `panes` are the open layout's working copy), `TestTheBrowserOnAFiveChartLayout`, `TestTheBrowserOnAnUnknownGrid`, `TestTemplatesSurviveTheBrowser`, `TestLayoutAndChartDrawingsSurviveTheBrowser`, `TestPaneHeightsZoneAndPaneDrawingsSurviveTheBrowser` (a pane's `heights` by owner, its `look.utc`, and a global drawing's `pane` come back from the browser's save as they were; from stage 2's code).
- [ ] **Step 2: Run** `node --test web/test/stage3.test.mjs` and `go test ./internal/state/ -run 'BrowsersSave|FiveChart|UnknownGrid|TemplatesSurvive|DrawingsSurvive|PaneDrawingsSurvive'`. Expected: FAIL.
- [ ] **Step 3: Implement** what the tests find (fixtures, or a fix in the browser patch of L12).
- [ ] **Step 4: Run** `node --test web/test/` and `go test ./internal/state/...`. Expected: PASS.
- [ ] **Step 5: Commit** `git commit -m "Round trips of layouts, compares and templates with today's browser version"`

---

### Task L51: The stage beside TradingView, and its numbers

**Files:**
- Modify: `docs/superpowers/specs/tradingview-ui-measurements.md` (a section "Stage 3 beside tradingview.com and TradingView Desktop": what the comparison changed, what is the same, what still differs), `docs/desktop-perf.md`, `docs/web-perf.md`

- [ ] **Step 1: Compare** every screen stage 3 touched with TradingView in both themes at 1280 × 800, by number against the sections and by eye: the header's new items, the Layout setup menu, 2v, 4 and 16 grids, the active chart, a synced crosshair, the Compare dialog and three compares, replay picking and the toolbar, the Save button, the Manage layouts menu and the three dialogs, the templates' menus and dialogs, the Style tab, the desktop's tab strip and its menus. Fix each difference or list it with its reason.
- [ ] **Step 2: Measure** the whole stage on the reference Mac (ask the owner for quiet time): `perf.sh grid`, `perf.sh replay`, the tabs' footprint, against the overview's budgets; a missed bound is reported and looked into before the stage closes.
- [ ] **Step 3: Commit** `git commit -m "Stage 3 beside TradingView, and its numbers"`

---

### Task L52: The owner's checks

**Files:**
- Modify: the stage's last pull request's description (the checklists below, ticked by whoever ran them)

**The desktop's checklist** (macOS and Windows):

1. Launch with a `state.json` the browser version wrote with `layout: "4"`: four charts in the 2 × 2 grid with its symbols.
2. Layout setup: pick `16c4`, then `3s`, then `2v` (two rows); drag a splitter and double-click it; `⌥↵` and `⌥`-click on one chart and back; Tab through the charts.
3. Turn on symbol, interval, crosshair, time and date range sync; change the symbol and interval; move the pointer; pan; click 1M. Turn symbol sync off, tag two charts alike, change one's symbol.
4. Compare ETHUSDT on the same % scale, AAPL on a new price scale and SPY in a new pane; hide one; remove one.
5. Replay from a picked bar, from a date five years back, at random; play at 10×; change the update interval; switch between one chart and all charts; pause, quit and launch: the replay is back, paused; jump to real time.
6. Save the layout as "Test", rename it, make a copy, create a new one, load "Test" from `.`, delete the copy; turn autosave off, change something, open another layout and answer the question.
7. Save an indicator template with symbol and interval, apply it on another chart; add an indicator to the entire layout; save a Trendline template and apply it; change one chart's settings, Apply to all, save a chart template and apply it. Draw with sync off, in layout and global, and open another layout: only the global drawing is there.
8. ⌘T, ⌘W, ⇧⌘T, ⌘N; drag a tab out to a new window and onto another window; quit with three windows on two displays and launch: they are back.
9. Tag two tabs with one colour and change the symbol in one; turn on the crosshair across windows; follow the system's theme; turn launch at login on and log in again; set a proxy and see a chart load through it.
10. Open `http://localhost:<port>/` (today's version) and `/app/chart/<id>/` while the app runs: both show the open layout; a change in the page reaches the app. Open another layout in the app, then change something in the old browser tab: it says to reload, and the other layout is untouched.

**The page's checklist** (Chrome, Firefox, Safari): items 2 to 7 and 10 of the desktop's, in the page.

- [ ] **Step 1: Ask the owner** for the time, and run both lists with the owner, or give them the lists to run.
- [ ] **Step 2: Fix** what fails, each in a commit of its own on this branch, or list it in the pull request with the owner's ruling.
- [ ] **Step 3: Update** `README.md` so that "Where it's going" says stage 3 is done and "Limits" has what the checks left, and check every key and menu row it names.
- [ ] **Step 4: Commit** `git commit -m "Stage 3: the owner's checks, and the README at the stage's end"`

## Self-review notes

- **Checked in the code:** stage 1c's page forwards keys by `code` (`cmd/tradecraft-web/keys.go`) and prevents the browser's defaults by a table; `build/webbench` drives Chrome for the page's numbers; stage 1c's README notes that a seventh tab doesn't load while six are open in Chrome, the same six connections that L49 measures with 16 charts in one page.
- The checklists are the parity design's "short checklist of its own" per surface; the shared part is the golden images and tests of PRs 3 to 11.
