# Stage 4, PR 0: Measuring the Panels, Alerts, Trading and the Data Delays Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Measure on TradingView what stage 4 builds and nobody has measured yet, and measure Yahoo's and Nasdaq's delays, before the tasks that use them start.

**Architecture:** TM1 is tradingview.com without signing in, through the Playwright tools in the owner's Chrome. TM2 is the same Chrome signed in to the owner's free account, on a layout, an alert, a paper account and a watchlist the pass makes and deletes. TM3 is TradingView Desktop on the owner's Mac through Computer Use, which may touch that app and nothing else. TM4 is what needs a paid plan: the owner decides how it is seen. Each writes a section of `tradingview-ui-measurements.md` in the form of sections 24, 25 and 31. TM5 is a small Go program, `build/delaycheck`, run in market hours on the owner's machine with an Alpaca key and an Upstox login, and once from a GitHub runner, writing `docs/data-sources.md`'s delay table.

**Tech Stack:** The Playwright tools; Computer Use for TradingView Desktop only; Go 1.27.1 for `build/delaycheck`; a `workflow_dispatch` job in GitHub Actions.

**Spec:** overview, "What couldn't be measured" and H1 to H8; data design, "Unknown delays get measured" and item 2 of "What stage 4's plan takes from this"; `tradingview-ui-measurements.md` sections 22, 24, 25 and 31 for the method (`getComputedStyle`, `getBoundingClientRect`, canvas calls read back, a `MutationObserver` for timings, `localStorage` copied and put back).

## Global Constraints

- Branch `docs/stage-4-measurements`, cut from `main`. Only `tradingview-ui-measurements.md`, `docs/data-sources.md`, `build/delaycheck/`, `.github/workflows/delaycheck.yml` and, for the "Needs" column, `2026-12-09-stage-4-overview.md` change. No README task: the README says nothing about what is measured.
- The sections take the next free numbers on `main` when the branch is cut; the first commit replaces [V4] (done: 32), [A4], [D4] and [P4] with them in every stage 4 plan file.
- Numbers and words only. No TradingView artwork, icon, sound, screenshot or sentence-length text is saved; a screenshot taken to read pixels is deleted in the same step. A sound is described by its name and length, never recorded.
- One agent on the owner's Chrome at a time, and one on TradingView Desktop.
- Each pass leaves TradingView as it found it and says so in its section's head: `localStorage` compared before and after; for TM2 the alert, the layout, the watchlist and any order it made deleted, the paper account reset only if the pass made it, the owner's own alerts, lists and layouts untouched; for TM3 the app's tabs and windows as they were.
- Never change the account's settings, plan, payment or profile, never publish, share, connect a real broker or start a trial.
- `build/delaycheck` never writes a key to its output, a log or the repository; it reads them from `TC_KEY_*` variables or `data/feeds.json` and prints only times and differences.
- A row that can't be measured goes into "Not seen" with why. The overview's proposal then stands, and the task that uses it says (P) in its code comment.

## Review Focus

- **A measurement that overturns a decision.** The section says so in its first lines, and the pull request's description lists every decision, H item and (P) it overturns. Decisions 2, 3, 12, 14, 16, 20, 21 and 24 are the most likely to change.
- **A free account seeing less than the rows assume** (alerts capped, paper trading behind a step, the tester refusing a strategy). The row moves to TM4 with what was refused; nothing that offers an upgrade is clicked.
- **A delay that isn't one number.** Yahoo's delay may differ by symbol, by hour or by request. TM5 records a distribution (median, 90th percentile, most) per source and market, not one figure.

---

### Task TM1: The visitor's pass (section 32)

**Files:**
- Modify: `docs/superpowers/specs/tradingview-ui-measurements.md` (new section "32. Panels and pages as a visitor"; "Not seen")

Where: `https://www.tradingview.com/chart/?symbol=NASDAQ%3AAAPL&interval=D` and `…BINANCE%3ABTCUSDT…`, not signed in, 1280 × 800, pixel ratio 1, dark then light and back; the pages at their own addresses.

- [ ] **Step 1: Measure, a row each, with how it was read:**

| Row | How | Feeds |
|---|---|---|
| The rail's Alerts, Object tree and data window, Screeners, Pine Editor, Calendars buttons: what each opens (a page of the side panel, a menu, a page, a dialog), and for a visitor what is refused | CSS, beh | T25, T32, T47, T49, T61, T66 |
| The details under the watchlist for AAPL and BTCUSDT: every section in order (price, change, session, key stats, news, seasonals, performance), sizes, fonts, colours, what a click does | CSS, beh | T56, T59 |
| The Object tree page: its tabs, rows for the series, an indicator and the panes, row height, the buttons under the pointer (eye, lock, remove), what a click selects; the Data window tab: rows and their values while the crosshair moves | CSS, beh | T47, T48 |
| The Screeners menu and the stock screener page: the market switch, filter pills and their menus, column-set tabs, header row, a row's cells and fonts, sorting, row height, what a row click does, the page's address | CSS, beh | T61 |
| The stock and crypto heatmap pages: grouping, tile labels and their sizes by tile size, the colour scale's stops, the timeframe and size-by switches, hover card, address | CSS, canvas, beh | T62 |
| News Flow: filters, a headline row, a headline's card or dialog, what a click opens | CSS, beh | T64, T65 |
| The Calendars button's page (or panel): tabs, filters (country, importance), a row of each kind (economic with actual, forecast, previous; earnings; dividends; IPO) | CSS, beh | T66 |
| Settings › Events on a chart: the marks on the time scale (earnings, dividends, splits, economic events, news), their size, letters or icons, colours, the card under the pointer | CSS, canvas, beh | T67 |
| The Indicators dialog's Financials source as a visitor: its column, categories, rows | CSS | T68 |
| The freshness badge after the symbol in the legend on a delayed symbol (`CME_MINI:ES1!`, `NSE:RELIANCE`), its tooltip; the data-mode letter's tooltip in the watchlist (H8); the market-status icon in each state (open, pre, post, closed, holiday if one can be found), its tooltip; the bottom bar's ADJ and any extended-hours control | CSS, beh | T52 to T54 |
| The header's Alert, Take a snapshot and Trade buttons for a visitor: what opens; the snapshot menu's rows | CSS, beh | T33, T36, T50 |
| The shortcut drawer (⌘/): every key in its Alerts, Trading, Screener and Pine Script® Editor sections, and Chart's Open data window, Save chart image, Copy chart image | CSS | T33, T38, T48, T49, T50 |

- [ ] **Step 2: Write** section 32 with its head (date, UTC times, browser, size, what was left as found) and the tables. Move what was measured out of "Not seen" and add what couldn't be.
- [ ] **Step 3: List** in the pull request's description each decision or (P) of the overview that a row confirms or overturns.
- [ ] **Step 4: Commit** `git commit -m "Measurements for stage 4: panels and pages as a visitor"`

---

### Task TM2: The free account's pass [A4]

**Files:**
- Modify: `docs/superpowers/specs/tradingview-ui-measurements.md` (new section "[A4]. Alerts, trading, the tester and lists with a free account"; "Not seen")

Where: `https://www.tradingview.com/chart/` in the owner's Chrome, signed in, on a new layout "tc-measure-4" the pass makes first and deletes last, with one alert, one watchlist "tc-measure-4" and paper orders the pass makes and removes. If the account can't make one of them, the pass says so and measures only what it can see without saving.

- [ ] **Step 1: Ask the owner** for a time: the pass uses the signed-in window for about two hours, and Paper Trading's account may need connecting.
- [ ] **Step 2: Measure:**

| Row | How | Feeds |
|---|---|---|
| Create alert (⌥A and the header's button): the dialog's size, tabs or sections, every control in order with its menu's rows (condition source, operator list, value fields, channel bounds, moving's bars, trigger list, expiration, name, message with its placeholders), the Notifications part (in app, pop-up, sound list with each sound's name and length, duration, webhook, plain text, email), the buttons; the same opened from a drawing, an indicator's legend, the price scale's +, the chart menu, a watchlist row and the list menu | CSS, beh | T31 to T33 |
| The Alerts page: head, tabs (Alerts, Log), sort and filter, a row (symbol, condition, status, time), its menu (Edit, Pause, Restart, Clone, Remove), the log's row; what a stopped and an expired alert look like | CSS, beh | T34 |
| A firing alert: the toast's place, size, content, buttons, how long it stays, how several stack; the sound; the browser notification if asked | CSS, beh | T35 |
| The alert line on the chart: style, colour, the price scale's label, drag to change the price, the bell | CSS, canvas, beh | T35 |
| The Trade button: Paper Trading's connect steps, the Trading panel's place and height, its head, the account summary's fields, tabs (Positions, Orders, History, Account history, Journal) and their columns, a row's buttons; resetting the account and its dialog | CSS, beh | T36 |
| Paper Trading's Commission Settings: where, its kinds (percent, fixed per order, per contract) and default | CSS, beh | T36 |
| The order ticket: place, size, tabs (Market, Limit, Stop, Stop Limit), quantity units, Take profit and Stop loss in price, ticks, money and %, the order info lines, the buy and sell buttons; One-click trading | CSS, beh | T37 |
| On the chart: Buy and Sell buttons in the status line; a position line and an order line (labels, colours, the close ×, drag); "Create limit order" on a Long position tool; the chart menu's trading rows | CSS, canvas, beh | T38 |
| Replay Trading: its tab, account, what Jump to real-time does to it | CSS, beh | T40 |
| A built-in strategy (MACD Strategy) on the chart: its legend row, trade marks and their labels, the Strategy Tester's head (the strategy picker, the date range, the settings and export buttons), every tab with its rows and charts, the list of trades' columns; the strategy's settings dialog's Properties tab | CSS, canvas, beh | T41 to T44 |
| The Indicators chevron's menu with a favourite indicator and a template | CSS | T45 |
| Watchlist: flags (the row menu's colours, a flagged list), Add section, the list menu signed in (Upload list…, Export list…, Add alert on the list…), the exported file's format, an imported file with a section | CSS, beh, the downloaded file | T57, T58 |
| Export chart data… (where it is, the dialog, the file's columns); Take a snapshot's menu signed in | CSS, beh, the file | T50 |
| A financial indicator (Total revenue) on AAPL: its pane, style, legend, settings (period) | CSS, canvas | T68 |

- [ ] **Step 3: Write** section [A4] and update "Not seen". Delete everything the pass made; compare `localStorage` with the copy taken at the start.
- [ ] **Step 4: List** in the pull request's description each decision or (P) of the overview that a row confirms or overturns.
- [ ] **Step 5: Commit** `git commit -m "Measurements for stage 4: alerts, trading, the tester and lists with a free account"`

---

### Task TM3: TradingView Desktop [D4]

**Files:**
- Modify: `docs/superpowers/specs/tradingview-ui-measurements.md` (new section "[D4]. TradingView Desktop: pages in tabs and notifications")

Where: TradingView Desktop on the owner's Mac, through Computer Use, which may open, click and type in that app only. Sizes in points from screenshots, deleted after reading.

- [ ] **Step 1: Ask the owner** for a time and say which app the pass drives.
- [ ] **Step 2: Measure:**

| Row | How | Feeds |
|---|---|---|
| Opening the screener, a heatmap, News Flow and a symbol's financials: a new tab or the same one, the tab's title and icon, what a symbol click on the page does to the chart tabs | px, beh | T27, T61 to T65 |
| A firing alert with the app in front and behind: the OS notification's title and text, the sound, a click on it | px, beh | T29, T35 |
| The app's own settings for notifications and sounds, if any | px, beh | T29 |
| Closing the last window: on the Mac (the app stays, alerts still notify?), and on Windows and Linux if the owner has such a machine with TradingView Desktop (quit, or keep running in the tray); else TradingView's help pages, marked (help) | beh | T29, T35, T73 |

- [ ] **Step 3: Write** section [D4].
- [ ] **Step 4: Commit** `git commit -m "Measurements for stage 4: TradingView Desktop's pages in tabs and notifications"`

---

### Task TM4: What needs a paid plan [P4]

**Files:**
- Modify: `docs/superpowers/specs/tradingview-ui-measurements.md` (new section "[P4]. Ultimate's alerts and trading"), `docs/superpowers/plans/2026-12-09-stage-4-overview.md` (the "Needs" column)

- [ ] **Step 1: Ask the owner** how the rows are to be seen: (a) a trial started and cancelled by the owner, the pass measuring as in TM2; (b) the owner checks them by hand; (c) neither, and they are read from TradingView's help and pricing pages, marked (help). The pass never starts a trial itself.
- [ ] **Step 2: Measure or read:**

| Row | Feeds |
|---|---|
| Alerts on a watchlist: the dialog's form, what fires per symbol, whether "Add condition" is offered there, and how many watchlist alerts Ultimate allows | T31, T32 |
| How many alerts Ultimate allows, of which kinds; expiry on Ultimate (open-ended or not) | T21, T22 |
| Alerts on financial figures: the condition's form | T32 |
| Several strategies on one chart: how the tester picks one | T43 |

- [ ] **Step 3: Write** section [P4] with the method in its head, and set the overview table's "Needs" for each row to what settled it.
- [ ] **Step 4: Commit** `git commit -m "Measurements for stage 4: Ultimate's alerts and several strategies"`

---

### Task TM5: Yahoo's and Nasdaq's delays, and datacenter answers

**Files:**
- Create: `build/delaycheck/main.go`, `build/delaycheck/main_test.go`, `.github/workflows/delaycheck.yml`
- Modify: `docs/data-sources.md` (a section "Delays measured")

**Interfaces:**
- Consumes: today's `providers` functions for Yahoo (`yahooCandles` through `GetCandles` on `NASDAQ:AAPL`-style ids) and Nasdaq quotes, Alpaca's IEX latest trade (`/v2/stocks/{sym}/trades/latest`), Upstox's LTP quote; keys from `TC_KEY_ALPACA_KEYID`, `TC_KEY_ALPACA_SECRETKEY`, `TC_KEY_UPSTOX_TOKEN` (the names T6's `EnvName` gives) or `data/feeds.json`.
- Produces: a command, `go run ./build/delaycheck -market us|nse -for 30m -every 20s -symbols AAPL,MSFT,...`, that samples each source's latest bar or trade time and price beside the official source's and prints per source: samples, median, 90th percentile and largest lag in seconds, and how often the price differed beyond one tick; and `-reach`, which only asks each keyless source once and prints the status code and whether bars came back.

```go
// lag is how far behind the official source a sample is: the official trade time minus the sample's
// last trade or bar-close time, in seconds, never below 0.
func lag(official, sample time.Time) float64
// summary is the samples' median, 90th percentile and largest lag.
func summarize(lags []float64) (median, p90, most float64)
```

- [ ] **Step 1: Write the failing tests:** `TestLagIsNeverNegative`; `TestSummarizeOddAndEven` (median of 1, 2, 3, 10 is 2.5; p90 of 1 to 10 is 9.1 by linear interpolation; most 10); `TestNoKeyInTheOutput` (a run against `httptest` servers with a key set: the printed text holds neither the key nor its last four characters); `TestReachPrintsStatusOnly` (a 429 from the Yahoo stub prints `yahoo 429 no bars`).
- [ ] **Step 2: Run** `go test ./build/delaycheck/`. Expected: FAIL.
- [ ] **Step 3: Implement,** and the workflow: `workflow_dispatch` only, `ubuntu-latest`, `go run ./build/delaycheck -reach -market us` and `-market nse`, its output in the job's summary. No secrets in the workflow.
- [ ] **Step 4: Run** `go test ./build/delaycheck/`. Expected: PASS.
- [ ] **Step 5: Ask the owner** for an Alpaca key (a paper account's is enough) and, if they have one, an Upstox login for the day, set as environment variables in their own shell; then run during US hours (30 minutes, 20 large and small caps) and NSE hours (30 minutes, 20 Nifty stocks), and trigger the workflow once.
- [ ] **Step 6: Write** "Delays measured" in `docs/data-sources.md`: per source and market the date, the hours, the samples, median, 90th percentile and largest lag, the price differences, and whether a GitHub runner got answers from Yahoo, Nasdaq and Binance; and the freshness each declaration should carry (T1 reads it): `Delayed N min` where the median is within a minute of a whole number of minutes over 5, `Live` where under 5 s, else `Unknown delay` with the numbers in its tooltip.
- [ ] **Step 7: Commit** `git commit -m "Measure Yahoo's and Nasdaq's delays against Alpaca and Upstox, and their answers from a datacenter"`

## Self-review notes

- The rows are the overview's table of what couldn't be measured, grouped by what each needs. T32, T36, T43, T61, T62 and T66 also start with a step that reads these sections; nothing about those screens' look is proposed in the plan beyond the overview's table.
- TM5 is the data design's item 2. Without an Upstox account the NSE half is Yahoo against Yahoo's own `regularMarketTime` and stays "Unknown delay"; the section says so.
