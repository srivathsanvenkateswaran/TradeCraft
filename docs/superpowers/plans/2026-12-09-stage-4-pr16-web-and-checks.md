# Stage 4, PR 16: The Page, the Round Trips and the Stage's Checks Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Everything stage 4 built for both surfaces works in the page at `/app` in Chrome, Firefox and Safari, including its pages' addresses, notifications and sounds; what the app writes opens in today's browser version and the other way round; the page and the desktop are within the stage's limits with the hub, alerts and every panel; the stage is compared with TradingView and checked by the owner.

**Architecture:** No new feature. The page's key forwarding learns stage 4's keys and cancels the browser's own where TradingView's page does; the round trips run today's browser version's code in node against fixtures the app wrote, and the Go side against what the browser wrote; the limits are measured with `build/webbench`; the checklists are the stage's exit.

**Tech Stack:** Go 1.27.1, node 22 (`web/test`), the Playwright tools in the owner's Chrome (one agent at a time), Firefox and Safari by hand, stage 1c's `build/webbench`, Computer Use on TradingView Desktop for the desktop's comparison.

**Spec:** parity design ("Each stage now ends with both surfaces working … each surface adds a short checklist", "Limits for the web version", "Exactly like TradingView": compared at the end of each stage); overview "Performance budgets", Review Focus 1 to 5; measurements 26 to 29 (the page's keys, wheel, address and browsers), 32, [A4], [D4]; stage 1c's `cmd/tradecraft-web/keys.go`, `internal/webclient/keys.go`, `docs/web-perf.md`.

> **Refreshed 2026-12-15** against `main` at `eb48466e` (stage 3 PRs 1 to 8, 10 and 11 merged) and PR 1's branch at `d2b39df5`. What changed:
>
> - Stage 3's PR 12 isn't merged: this PR waits for it and takes what it leaves. Constraints, T69.
> - What a page forwards today, and why Back needs more than PR 7's router. T69.
> - `internal/state/roundtrip_test.go` doesn't exist; the round trip is in `state_test.go`. The fixtures now hold layouts, drafts and replays. T70.
> - The limits name today's `pageLimit` and `benches`, and tabs that are hidden. T71.
> - The owner's list has tabs, bound layouts and a replay beside live trading. T73.

## Global Constraints

The overview's apply. For this PR:

- Branch `app/stage-4-16-web-and-checks`, cut from `main` once PRs 0 to 15 and stage 3's PRs 9 and 12 have merged. Stage 3's PR 12 (L48 to L52: its keys in the page, sixteen charts, round trips, the stage beside TradingView, the owner's lists) isn't merged on 2026-12-15. What it leaves open when it merges is done here, in the task of the same subject.
- The browser's own keys stay the browser's (⌘T, ⌘W, ⌘N, ⌘L, ⌘F outside the editor), as stage 1c has them.
- Measuring uses the owner's one Chrome; nothing else measures meanwhile.

## Review Focus

- **Notifications and sound in a browser that blocks them.** Expected: alerts still toast; the first blocked sound or notification says once how to allow it (our words); nothing retries in a loop. Task T69 `TestABlockedNotificationSaysSoOnce`.
- **Six HTTP connections per host** with the event stream, the hub's subscribe, polls, a screener page's requests and 16 charts. Expected: the event stream is never starved; a state change reaches the page within a second. Task T71 `TestPanelsAndChartsKeepTheEventStream`.
- **Today's browser version beside the new one for a week:** alerts edited in both, paper orders from both, lists with sections and flags, strategies on charts. Expected: nothing lost, nothing filled twice, nothing shown wrong. Task T70.
- **A key typed on the host's own page versus a paired page** in each browser. Task T69 `TestKeysOnlyFromTheHostsPage`.

---

### Task T69: Stage 4's keys, addresses and notifications in the page

**Files:**
- Modify: `internal/desktop/shell/keys.go` (what a page may take, from the added bindings), `internal/webclient/keys.go`, `keys_test.go`, `cmd/tradecraft-web/keys.go`, `keys_test.go`, `cmd/tradecraft-web/notify.go`, `notify_test.go`, `internal/webclient/address.go`, `address_test.go`

**Interfaces:**
- Consumes: the shell's `addBinding` rows marked `Web: true` (⌥A, ⌥D, ⌥⌘S and the copy key, ⌥⇧B, ⇧T, ⌥↵ in the watchlist, ⌘S and ⌘F inside the editor; section 32's drawer), PR 7's page addresses.
- On `main`, `webclient.Forward` sends ⌥ with a letter only when `shell.PageHasAlt` or `PageHasAltShift` knows it (PR 8's T33 and PR 9's T38 have them read the added bindings), and of the keys with ⌘ or Ctrl only Z, Y and Hide all drawings. `⌘S`, `⌥↵` and the rest of stage 3's `Web: true` bindings are L48's. If L48 hasn't merged they are done here.
- A key typed in a text field reaches Gio's text area and goes through `editingKey`, which cancels only select all, undo and redo: the editor's ⌘S and ⌘F go there.
- Back: `keepHistory` (`cmd/tradecraft-web/address.go`) takes Gio's history entry away and keeps `popstate` from it, and a layout's address is put in with `replaceState`. PR 7's page addresses need entries of their own and a `popstate` listener; a layout change still makes none.
- Produces: nothing new to call.

- [ ] **Step 1: Write the failing tests:** `TestOptionAInThePage` (forwarded by `code`, the browser's default prevented); `TestOptionDInThePage`; `TestSnapshotKeysInThePage`; `TestTheEditorsKeysInThePage` (⌘S saves the file, not the page; ⌘F finds in the editor); `TestBrowserKeysStayTheBrowsers`; `TestPageAddressesAndBack` (`/app/screener/` → a row → the chart → back → the screener, its filters kept); `TestABlockedNotificationSaysSoOnce`; `TestKeysOnlyFromTheHostsPage` (a paired page's Settings › Data has no field to type in).
- [ ] **Step 2: Run** `go test ./internal/webclient/ ./cmd/tradecraft-web/ -run 'OptionAIn|OptionDIn|SnapshotKeys|EditorsKeys|BrowserKeysStay|PageAddressesAndBack|BlockedNotification|KeysOnlyFrom'` (the page's tests under node, as stage 1c runs them). Expected: FAIL.
- [ ] **Step 3: Implement.**
- [ ] **Step 4: Run** both packages. Expected: PASS.
- [ ] **Step 5: Check** in Chrome, Firefox and Safari: create and fire an alert (toast, sound, browser notification), trade on paper and see a fill with the tab closed, add a strategy and read its tester, open the screener, the heatmap, News Flow and a financials page by address, the Calendars panel, the object tree and data window, the editor, a snapshot download and copy, Settings › Data on the host and from a paired machine. List what fails in the pull request and fix it or say why not.
- [ ] **Step 6: Commit** `git commit -m "Page: stage 4's keys, page addresses and notifications in three browsers"`

---

### Task T70: Round trips with today's browser version

**Files:**
- Create: `web/test/stage4-roundtrip.test.mjs`, `internal/state/testdata/stage4-from-browser.json`, `internal/alerts/testdata/alerts-from-browser.json`
- Modify: `internal/state/state_test.go` (where `TestRoundTrip` is), `internal/alerts/alerts_test.go`

- [ ] **Step 1: Write the failing tests:** node: `the browser loads the app's state with stage 4's keys and writes it back unchanged` (flags, sections, screens, strategy and `fin:` studies, trading, alerts and events settings, beside `layouts`, their drafts, replays and drawings, and the mirror's `panes`; the save goes to the layout the browser loaded, as `layouts.test.mjs` has it); `the browser lists the app's alerts and pauses one without losing a field`; `the browser places a paper order and the app's account has it`; Go: `TestTheAppReadsTheBrowsersState` (a state today's browser wrote after every stage 4 patch); `TestTheAppReadsTheBrowsersAlerts` (alerts made in today's browser's form, checked by the hub); `TestNothingFillsTwice` (the browser open and the server running: one execution per crossing).
- [ ] **Step 2: Run** `node --test web/test/stage4-roundtrip.test.mjs` and `go test ./internal/state/ ./internal/alerts/ -run 'ReadsTheBrowsers|NothingFillsTwice'`. Expected: FAIL.
- [ ] **Step 3: Implement** what fails (a fixture or a missing patch line), never by dropping a field.
- [ ] **Step 4: Run** `node --test web/test/` and the Go packages. Expected: PASS.
- [ ] **Step 5: Commit** `git commit -m "Round trips: stage 4's state, alerts and paper account between the app and today's browser"`

---

### Task T71: The limits

**Files:**
- Modify: `build/webbench/main.go` (a panels measurement), `cmd/tradecraft-web/bench.go` (it, in `benches`), `internal/webapp/size_test.go` (`pageLimit`, 8,000,000 bytes gzipped, if the stage needs more), `docs/web-perf.md` ("Stage 4"), `docs/desktop-perf.md` ("Stage 4"), `internal/server/events_test.go`

- [ ] **Step 1: Write the failing tests:** `TestPanelsAndChartsKeepTheEventStream` (a server test: 16 polled charts, a screener paging, the alerts page and the event stream on one client: a state change within a second); `TestTheBenchHasAPanelsScenario`.
- [ ] **Step 2: Run** `go test ./internal/server/ ./build/webbench/ -run 'PanelsAndCharts|PanelsScenario'`. Expected: FAIL.
- [ ] **Step 3: Implement.**
- [ ] **Step 4: Measure** on the reference Mac: the page's gzipped size against stage 3's (at most 700 KB more, P); the screener page's scroll and the heatmap's draw in Chrome (frames a second); a 50,000-bar backtest in the page (T42's number again); the desktop with every rail page and the bottom panel open, with three windows of four tabs each (a hidden tab draws no frame and asks nothing), idle for 10 s (no frame but the clock's and live prices'); the hub with three pages of 16 charts (one upstream per stream, from `/api/health`); 2,000 alerts on 500 symbols (T21's benchmark on this machine). Firefox and Safari's numbers are recorded, not limited. Write both perf files' "Stage 4".
- [ ] **Step 5: Commit** `git commit -m "Limits: stage 4's page size, panels, backtests, the hub and alerts at scale"`

---

### Task T72: The stage beside TradingView

**Files:**
- Modify: `docs/superpowers/specs/tradingview-ui-measurements.md` (a section "Stage 4 beside TradingView": what the comparison changed, what is the same, what still differs and why)

- [ ] **Step 1: Compare** every screen stage 4 touched with tradingview.com in light and dark at 1280 × 800, in the order of the overview's "The specs' stage 4, item by item": the Alert button and dialog, the Alerts page, alert lines and toasts; the Trade button, the Trading panel, the ticket, the chart's trading lines; a strategy and the Strategy Tester; the object tree and data window; the snapshot menu; the details pane, flags, sections and menus; the screener, the heatmaps, News Flow, the Calendars page, events on the chart, a financial study and the financials page; the badge, the status icon, ADJ. And the desktop's pages in tabs and notifications beside TradingView Desktop ([D4]).
- [ ] **Step 2: Fix** each difference that is a mistake, in the file it belongs to, with its golden redrawn and looked at; list the rest with their reasons in the new section and in the overview's "Differences from TradingView that stay" when they stay.
- [ ] **Step 3: Commit** `git commit -m "Stage 4 beside TradingView: what was fixed and what stays different"`

---

### Task T73: The owner's checks, and the README's stage line

**Files:**
- Create: `docs/superpowers/checks/stage-4.md` (the checklists, ticked by the owner; the folder is new: stage 3's lists are in its PR 12's plan)
- Modify: `README.md` (the stage line: "Built so far" gains stage 4; "Limits" loses what stage 4 built)

- [ ] **Step 1: Write** the desktop's checklist (macOS and Windows): an alert from each entry point fires with the window open and, on macOS, with every window closed, with one sound and one notification however many windows and tabs are open, and a toast in each window's shown tab; on Windows, what closing the last window does as TM3 found it (P: it quits, and a fire after the next launch covers the bars missed); a crash (kill) right after a fire doesn't fire it again; a limit order fills with the window closed; a strategy's tester, quant checks and CSV; each page in a tab, restored at launch; two tabs on two layouts, one in replay with a practice trade, the other live with its orders' lines; alerts' lines on both charts of one symbol; Settings › Data with a real free key of each kind the owner has; the badge on a delayed symbol; the object tree hides a drawing; the editor saves an indicator. And the page's (Chrome, Firefox, Safari): the same where the page has it, from the host and from a paired machine.
- [ ] **Step 2: Ask the owner** to go through both lists; fix what fails in the file it belongs to.
- [ ] **Step 3: Write** the README's stage line and "Limits".
- [ ] **Step 4: Commit** `git commit -m "Stage 4: the owner's checks, and the README's stage line"`

## Self-review notes

- **Checked in the code (2026-12-15):** `webclient/keys.go`, `shell/keys.go` and `bindings.go`, `cmd/tradecraft-web/address.go`, `events.go` and `bench.go`, `webapp/size_test.go`, `internal/state`'s and `web/test`'s files, stage 3's PR 12 plan.
- This PR adds no feature; each check names the task whose code it exercises.
- The owner's checklist names only keys the owner has; a provider without one is checked with `httptest` in its own task.
