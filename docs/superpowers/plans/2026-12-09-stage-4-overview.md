# Stage 4: Alerts, the Strategy Tester, Paper Trading, the Screener, the Heatmap, News, Calendars, Financials and the Other Panels Implementation Plan (overview)

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking. The tasks are in the seventeen files listed under "Pull requests"; this file holds what they share.

**Goal:** Everything around the chart that TradingView's Ultimate plan has and a local program can serve, in the desktop window and in the page at `/app`: alerts checked as prices arrive, with TradingView's conditions, its dialog, its panel, its lines on the chart, toasts, sounds, the alert volume and OS notifications; paper trading through TradingView's Trading panel and order ticket, filled by the server with every window closed, and replay trading; the strategy tester with TradingView's report, strategies on the chart and the quant checks; the screener and the heatmap as pages; news, calendars and events on the chart; financials drawn on the chart and on their own page; the watchlist's details, flags, sections, menus, import and export; the object tree and data window; the indicator editor, chart snapshots and chart data export; and under all of it the data design's hub: the provider registry with freshness, one limiter per source, keys in the OS's store with a Settings › Data section, shared live streams, and the bar store. Only the name and logo differ from TradingView.

**Architecture:** The data half has no Gio and runs in the lock-holding app (and the CLI's `Local` mode): `internal/providers` becomes a registry of declared providers with a limiter, `internal/keys` keeps keys, `internal/hub` holds the upstream streams and fans them out to the desktop, every page, alerts and paper fills, `internal/barstore` keeps closed bars on disk, and `internal/market` gives every panel's answer one set of pure types that the server, the page's client and the shell share. Alerts and paper fills become server engines fed by the hub. The interface half starts with a frame pull request that gives the shell registries (rail pages, bottom-panel tabs, menu rows, Settings sections, the Indicators dialog's sources), prepared chart layers (price lines, trade marks, time-scale events, values at the crosshair), a `Notifier`, pages (a tab on the desktop, an address under `/app` in the browser), and the `Config` fields every panel reads, so that three tracks then add their panels in their own files.

**Tech Stack:** Go 1.27.1, `gioui.org v0.10.3`, Inter 4.1, node 22 (`web/test`), `github.com/coder/websocket` (already in `go.mod`), Docker with Mesa llvmpipe in GitHub Actions (golden images), the Playwright tools on the owner's Chrome and Computer Use on TradingView Desktop (measuring only, PR 0). New module dependencies: `github.com/zalando/go-keyring` (the data design's key store, PR 2) and `gioui.org/x` for `explorer` (file open and save, the desktop design's choice, PR 7). Nothing else.

**Spec:** `docs/superpowers/specs/2026-12-07-parity-design.md` ("Stages", row 4; "Parity, item by item": already there in today's browser version, and the stage 4 rows: financials drawn on the chart; alerts checked as prices arrive, alerts on financial figures, alert volume; watchlist import and export; "Can't be matched"). `docs/superpowers/specs/2026-12-09-data-sources-design.md` (all of it; "What stage 4's plan takes from this" is binding, items 2 to 11, item 1 merged as PR #24). `docs/superpowers/specs/2026-12-06-native-desktop-design.md` ("4. Panels"; "UI building blocks": notifications, file dialogs; "Who writes the data folder": one writer, the only one that evaluates alerts; "`internal/state`": unknown fields survive, absent stays absent; "Decisions to confirm" 6). `docs/superpowers/specs/tradingview-ui-measurements.md`: sections 1.4 (surfaces, toast), 2 (the header's Alert, Take a snapshot and Trade), 6 (the rail, the details under the list, the row and list menus, the data-mode letter), 7 (legend), 8.5 (the Indicators dialog), 9 (the bottom bar's ADJ; "Bottom panel tabs: none"), 10 (menus: Add alert, Buy, Sell, Add order, Object tree), 12 (the drawer's Alerts, Trading, Screener and Pine sections; ⌥A, ⌥D, ⌥⌘S), 13, 14, 23.7 (Settings › Trading, Alerts, Events), and the sections PR 0 adds. Stage 2's and 3's plans for what they left to this stage. Today's browser version: `web/js/panels.js` (every tab), `paper.js`, `research.js`, `quantui.js`, `ptq.js`, `web/lib/backtest.js`, `robustness.js`, `seasonals.js`; the Go it calls: `internal/alerts`, `internal/backtest`, `internal/quant`, `internal/marketinfo`, `internal/providers/screener.go`, `internal/ptq`, `internal/imports`, `internal/server/routes_*.go`.

Claims about code were checked against `main` at `0d39b61` and again at `9fefc1e` after the review (one test fix between them), `origin/web/stage-1c` at `84713eb`, and stage 2's `origin/app/stage-2-2-layer` to `origin/app/stage-2-7-channel-fib`. Each task's first reading step checks them again against what has merged by then.

## In and out

**In.** The data design's items 2 to 11. Alerts: TradingView's Create alert dialog and its conditions (price, indicator, drawing, compare symbol, watchlist, financial figure), operators, triggers, expiration, name and message, notifications (in app, toast, sound with the alert volume, OS notification, webhook with today's Discord, Slack and Telegram forms, plain text), the Alerts panel with its log, alert lines on the chart, ⌥A and every "Add alert…" entry, alerts checked as prices arrive on the server. Paper trading: TradingView's Trade button, Trading panel with its account summary and tabs, order ticket (market, limit, stop, stop limit, take profit, stop loss), Buy and Sell buttons on the chart, position and order lines dragged to modify, the chart menu's Buy, Sell and Add order, the position tool's Create limit order, Settings › Trading, fills on the server as prices arrive, marked when delayed; replay trading. The strategy tester: strategies from the Indicators dialog on the chart, their settings dialog (Inputs as rules, Properties), trade marks on the chart, the Strategy Tester's report, the quant checks, trades as CSV, CSV imports of bars and signals, the PTQ check. Pages: the stock, ETF and crypto-pair screeners, the stock and crypto heatmaps, News Flow, a symbol's financials. Panels: the watchlist's details (price, session, key stats, news, seasonals), flags, sections, the row's and the list's menus (Add to compare, Add alert), import and export; the Calendars panel (economic, earnings, dividends, IPOs); the object tree and data window, with hiding one drawing; the indicator editor; the PTQ tab. On the chart: financials as indicators, events on the time scale (earnings, dividends, splits, economic events, latest news), freshness badges, the market-status icon, extended hours, ADJ. Settings: Trading, Alerts, Events, and our Data section with the host's pairing rows. Snapshots (Download image, Copy image) and Export chart data. Stage 3's leftovers: replay trading, alerts on a compare symbol, the watchlist row's Add to compare, favourite indicators in the Indicators chevron's menu, pages in a tab. Stage 2's: alert on a drawing, Create limit order, the chart menu's trading rows, Object tree in the chart menu.

**Out, with where it goes.**

| Left out | Goes to |
|---|---|
| Deep backtesting, the XLSX report, replay by seconds and ticks | Stage 9 (parity design) |
| Bond, coin and DEX screeners, the ETF heatmap, options panels, portfolios | Stage 9 (data design, "Gaps by stage") |
| Second-based alerts and intervals, tick bars | Stage 8 |
| Visual order and grouping in the object tree, Visibility on intervals, clone, copy and paste of drawings | Stage 7, group 8 (desktop design) |
| Email, SMS and the TradingView app's push notifications for alerts | Never: they are TradingView's services, and TradeCraft has no mail service (parity design, non-goals). Webhooks and OS notifications stand in |
| Ideas, community, Notifications and Chats in the rail, AI Copilot, Pine Screener | Never (parity design and data design, non-goals) |
| Notes ("Add note for X") | Stage 9, with the further panels: TradingView keeps them in a service of its own |
| Real broker connections | Never (parity design, non-goals) |
| Table view in the chart's menu | Stage 9 |

## Global Constraints

- Stage 1b's, 1c's, 2's and 3's Global Constraints still bind. The ones a stage 4 task meets most are restated here.
- **The wasm import rule.** Non-test files of `internal/desktop/shell` and everything the page links import only the standard library without `os`, `os/*`, `net/http`, `syscall` and `runtime/cgo`; `gioui.org/...`; and the packages `build/wasm-imports.sh` allows. Stage 4 adds `internal/backtest`, `internal/quant` (decision 15), `internal/paper`, `internal/market`, `internal/sessions`, `internal/seasonals` and `internal/desktop/pages/...` to the allowed list in the pull request that first imports each from the shell. `internal/hub`, `internal/barstore`, `internal/keys`, `internal/paper/engine`, `internal/desktop/notify` and `internal/desktop/sounds` are never imported by the shell. The `wasm` job stays green in every pull request.
- **One writer.** Only the lock-holding process evaluates alerts, fills paper orders, writes `data/alerts.json`, `data/alert-log.json`, `state.json`'s `paper`, `data/usage.json`, the bar store and the key file. The CLI's `Local` mode writes the store and `usage.json` only under the data folder's lock, per write (data design).
- **Keys never leave the host.** A key or a login paste is accepted only from the host itself (`hostOnly` in `internal/server/pairing.go`), is never written to a log, an error, `Health`, a 502 text or a cache key, and reaches a paired page only masked. Every URL that may carry a key passes `providers.Redact` before it is logged or shown.
- **Freshness everywhere.** Every chart, quote, panel answer, alert event and fill carries a `series.Freshness`, and nothing delayed or stand-in is shown as live (data design anti-goal).
- **Missing data is said, never blank.** A panel with nothing to show says what is missing and why, and names the free key that would fill it (`market.Missing`, the frame's `missingView`).
- **One `State.Update` per user action,** as before. The engines write `paper` and nothing else of `state.json`.
- **Unknown keys are kept** at every new level: an alert, its condition and notify block, a paper order, a strategy, a watchlist flag map, the Settings sections' objects, `usage.json`.
- **Today's browser version keeps working** on everything stage 4 writes: it lists, adds and removes alerts through `/api/alerts` as now, reads `paper` and, after PR 6's patch, places orders through `/api/paper/*` instead of filling them itself; it skips `###` section rows and keeps `flags` it doesn't know.
- **Frame and memory limits.** Stage 1a's to 3's bounds hold. "Performance budgets" below adds stage 4's. An open panel that changes rebuilds no chart's body.
- **Golden images are drawn by CI** (linux/amd64, Mesa llvmpipe, 1× and 2×, at most 0.1% of pixels differing by more than 2/255 and no 32×32 tile with more than 16). A new image comes from the `golden-diff` artifact after somebody has looked at it.
- **Our own icons and sounds.** Every icon (Alert, the snapshot's camera, Trade, the rail's Alerts, Object tree, Screeners, Calendars, the editor, flags, the market-status marks) is an SVG of ours in `internal/desktop/icons/src`. Every sound is synthesized by our own generator (decision 10); none is TradingView's.
- **Names as TradingView writes them, sentences in our words.** "Create alert", "Crossing Up", "Once per bar close", "Trading panel", "Strategy Tester", "Data window", "Object tree" are TradingView's; every hint, toast and missing-data sentence is ours.
- **Measured, not guessed.** A number in a task names its row of the measurements file. (P) is a proposal; (browser) is today's browser version's; (help) is read from TradingView's help pages where a paid plan is needed. None reaches code without a line in the measurements file or in the pull request's list of differences. A task that puts something on screen ends with a side-by-side comparison in both themes.
- **No network in tests;** recorded responses through `httptest` and the providers' hooks. No port 3777, 3778 or 3790; no data folder but `t.TempDir()`; no real keychain (the key store's tests use go-keyring's mock). Window tests run under `caffeinate -di`, ended with the test.
- **The README is current** before anything merges to `main`. Every pull request that changes the program ends with a README task; PR 0 changes only the spec files, `docs/data-sources.md` and the measuring tool.
- Branches and pull requests only. Commit messages are plain, with no AI attribution. The git identity is read (`git config user.email`), never set or overridden.

## Performance budgets

Measured on the reference Mac. The numbers are proposals (P) until the task named has measured them; a missed bound is reported with its number and looked into. CI fails over twice the op-build bounds (`TRADECRAFT_PERF_BUDGET=ci`).

| What | Bound | Checked in |
|---|---|---|
| 2,000 active alerts on 500 symbols, one live update | that symbol's alerts checked in at most 2 ms p99; no other symbol's | T21 `BenchmarkAnUpdateChecksOneSymbol` |
| The hub with 3 pages, each 16 charts and 50 watchlist rows | one upstream stream per symbol and interval; no state event dropped; market data coalesced to the newest per stream | T12 `TestThreePagesShareOneStream`, `TestSlowPageLosesDataNotState` |
| Binance subscribe messages | at most 4 a second per connection, pings counted | T11 `TestSubscribesArePaced` |
| An open rail panel or bottom panel that updates (alerts list, positions' P&L, data window) | no chart body rebuilt; frame p99 at most 8 ms | T25 `TestAPanelUpdateRebuildsNoChart` |
| Screener with 6,000 rows, sorting and scrolling | frame p99 at most 8 ms; sorting 6,000 rows under 20 ms | T61 `TestSortingSixThousandRows` |
| Heatmap of 500 tiles | layout under 4 ms; one frame per refresh | T62 `TestTheTreemapLaysOutFiveHundredTiles` |
| A backtest of 50,000 bars in the page | under 1.5 s in Chrome (P); the window stays responsive (it runs on a goroutine) | T42 |
| Bar store read of a year of 1m bars | under 50 ms from a warm disk | T14 `BenchmarkReadAYearOfMinutes` |
| Idle with every panel open | no frame but the clock's and live prices' | T71 |
| The page: load with gzip | stage 4 adds at most 700 KB gzipped to stage 3's (P) | T71 |

## Decisions this plan makes where the specs are open

Each is the plan's call, stated so that the owner can overrule it. "Cost" is what a reversal takes.

1. **Tasks are numbered T1 to T75, measuring TM1 to TM5** (T74 and T75 were added after the review), so they can't be taken for stage 3's L or stage 2's D.
2. **Panels and pages as TradingView has them** (P until TM1, TM3): the rail's Watchlist, details and news; Alerts; Object tree and data window; and Calendars open a page of the side panel. Screeners, the heatmap, News Flow and a symbol's financials are pages: a tab of their own on the desktop (stage 3's tab strip), an address in the browser (`/app/screener/`, `/app/screener/etf/`, `/app/screener/crypto-pairs/`, `/app/heatmap/stock/`, `/app/heatmap/crypto/`, `/app/news-flow/`, `/app/symbols/<EXCHANGE>-<TICKER>/financials-overview/`: TradingView's paths under `/app`). A symbol clicked on a page shows it on the last chart tab used, as a chart link. Cost: one switch per page.
3. **The bottom panel is closed until something opens it,** as measured (section 9: "Bottom panel tabs: none"): the Strategy Tester when a strategy is on the chart, the Trading panel from the header's Trade button, Replay Trading while a replay runs, the PTQ tab from its menu row. Its tabs, height and collapse follow TM1 and TM2.
4. **Alerts run on the server and are checked as prices arrive.** The alert engine subscribes each alert's symbols and interval to the hub at alerts priority; every update of a symbol checks that symbol's alerts once, on a rolling window of its last 400 bars that the engine keeps per symbol and interval: fetched once when the subscription starts, again after a gap and at the engine's start, and advanced from the stream, so updates ask nothing upstream. Each alert keeps `checkedTo`, the last bar it was checked on (per symbol for a watchlist alert), in `alerts.json`; a gap, a restart and a wake from sleep check the bars after it. The 15 s loop goes; `POST /api/alerts/check` stays, as it is public API (`docs/api.md`). Cost: the loop is kept in `alerts.Manager.Start` and could be put back.
5. **`data/alerts.json` keeps its format.** New fields are added beside the old (`name`, `expires`, `notify`, `cond` kinds); every alert written today reads as it did, and today's browser version lists, pauses and removes the new ones and keeps their fields.
6. **TradingView's operators, mapped onto today's** (help, P until TM2): Crossing `crosses`, Crossing Up `crossesAbove`, Crossing Down `crossesBelow`, Greater Than `>`, Less Than `<`, and new in alerts only: Entering Channel, Exiting Channel, Inside Channel, Outside Channel (a lower and an upper bound), Moving Up, Moving Down (by a value within N bars), Moving Up %, Moving Down %. `>=` and `<=` are read and kept but not offered. The new operators are `alerts`' own, built on `backtest.ResolveSeries`; `backtest.Ops` and the tester's parity with `web/lib/backtest.js` don't change.
7. **Triggers as TradingView's help gives them** ("Why is the Once Per Bar option missing?"): a price alert (the symbol's price against a value, with no interval) has Only Once and Every Time, and shows no interval; an interval-dependent alert (an indicator, a drawing, a compare symbol, a financial figure) has Only Once, Once Per Bar, Once Per Bar Close and Once Per Minute. Every Time and Once Per Minute are stored as `oncePerMinute` (new). **Several conditions:** "Add condition", up to five, all of which must hold, on one symbol, mixed intervals allowed, the alert's frequency following the smallest interval (help, "Multi-condition alerts"); the server's `conditions` and `match` already carry them. An alert from today's browser with `match: "any"` keeps it and shows it; the dialog offers no Any.
7a. **Write before acting.** On a fire the engine, holding the alert's lock, (1) writes the alert's new state (`checkedTo`, `lastBar`, `lastBars`, `active`, `fired`, `stopReason`) to `alerts.json` (temp file and rename), (2) appends the event to `alert-log.json` with its webhook `pending`, then (3) sends the webhook, the event and the notification. A webhook is sent at most once: its outcome is written to the log entry; a crash between (2) and (3) leaves `pending`, which the next start turns into "not sent: TradeCraft stopped before sending it" (our words) and never sends. `alerts.json` is written only when a check changed something. Paper fills follow the same rule: a fill is applied to a copy of the account, written with `State.Update`, and swapped into memory and announced only after the write succeeded.
8. **Expiration:** open-ended unless the user sets a time, as on Ultimate (help, P until TM4). An expired alert stops and its log says so.
9. **Notifications:** Notify in app (the log), Show pop-up (a toast; "Automatically hide toasts" in Settings › Alerts), Play sound (a sound and how long; the alert volume from Settings › Alerts scales it), Webhook URL (today's Discord, Slack and Telegram forms kept), Send plain text, and an OS notification on the desktop. Email and SMS aren't offered (but see the owner's list). **Once, at process level:** the desktop process sends the OS notification and plays the sound once per event id, from `alerts.OnFire` and the paper engine's executions, whether or not a window is open; shells show only toasts. A page shows the browser's notification and plays the sound only when its host has no desktop process notifying (a headless server, or a page on another machine), which `/api/health`'s `notifies` says. While no window is open the desktop process keeps running on macOS; closing the last window on Windows and Linux does what TradingView Desktop does there (TM3; P: stage 3's rule, it quits, and then alerts and fills wait for the next launch or for a headless server). This replaces the desktop design's `gioui.org/x/notify`, which needs a signed bundle on macOS. OS notifications: macOS through `osascript -e 'display notification …'` until stage 5 signs a bundle, Linux through `org.freedesktop.Notifications` over the `godbus` module already in `go.mod`, Windows toasts in stage 5 (they need the MSI's AppUserModelID); the browser's Notification API in the page, asked for on the first alert. Cost: a `Notifier` per surface.
10. **Sounds are ours:** a generator (`go generate ./internal/desktop/sounds`) synthesizes a dozen short WAVs from tone and envelope tables, each with our own name; the desktop plays them through each system's player without a new dependency (`afplay` on macOS, `paplay` then `aplay` on Linux, `PlaySoundW` through `golang.org/x/sys/windows`), the page through Web Audio. The alert volume (0 to 100) scales the samples.
11. **Paper trading moves to the server.** One engine (`internal/paper/engine`) fills orders as prices arrive from the hub, with every window closed, as alerts do. The account stays in `state.json`'s `paper`, written only by the engine through `State.Update`; the page and the desktop act through `/api/paper/*` (the desktop in-process). Today's browser version is patched (PR 6) to send its orders there and stop filling them itself; an unpatched browser's whole-account write is refused with 409 like stage 3's stale layout. Cost: the engine's routes and the patch.
12. **Paper's model is TradingView's Paper Trading** (P until TM2): Market, Limit, Stop and Stop Limit orders; take profit and stop loss brackets in price, ticks or money; quantities in units; positions, orders, history and the account summary (balance, equity, realized and unrealized P&L); a reset with a starting balance, 100,000 USD (TradingView's default, P); TradingView's Commission Settings (off by default; percent, fixed per order or per contract, P until TM2). Every order carries a client id (`cid`) that the engine de-duplicates, so a retried request is one order. Limit and stop orders fill from the forming bar's high and low since the last update (the bar's path), not from its close alone, so a wick between two updates fills them. An account written by today's browser keeps its `feePct`; a new one has TradingView's paper commission (P: 0). Fills on data the hub marks delayed say so in the history. Leverage and margin stay 1:1 until TM2 says otherwise.
13. **Replay trading** (stage 3's leftover) uses `replayPaper`, filled in the shell at replayed prices by `internal/paper`, in TradingView's Replay Trading tab (P until TM2). Jump to real-time leaves the account as it is.
14. **Strategies are rule sets, shown as TradingView shows strategies:** the examples and the user's saved `strategies` are in the Indicators dialog under Strategies; added, a strategy gets a legend row, trade marks on the chart and the Strategy Tester; its settings dialog has Inputs (the rule builder and "Edit as JSON") and Properties (initial capital, order size as % of equity, commission, slippage, our spread, fill orders: standard OHLC, bar magnifier, and our "stop first"). Several strategies may be on a chart; the tester shows the one picked in its header (P until TM2). A strategy on a chart is a study of the pane with id `strategy:<name>` and its rules in `params`, so today's browser version keeps it as an indicator it doesn't know.
15. **The tester and the quant checks run where the interface runs** (parity design, "Calculations run where the interface runs"): `internal/backtest` and `internal/quant` join the wasm allowed list. `POST /api/backtest` stays for the CLI.
16. **The tester's report has TradingView's tabs** (P until TM2: Overview, Performance, Trades analysis, Risk/performance ratios, List of trades) and one of ours, Quant checks. Trades export as today's CSV from the list's menu.
17. **The screener is TradingView's screener page:** a market switch, filter pills, column sets as tabs, sortable columns (P until TM1). Only columns a source fills are shown. Today's technical rule filter becomes TradingView's technical filters (RSI, the moving averages, MACD), and the rule builder stays reachable as our own "Custom condition" pill. Universes: US stocks, US ETFs, India (Nifty 100 keyless, Nifty 500 with Upstox), crypto pairs (Binance USDT pairs).
18. **The heatmap is TradingView's heatmap page:** grouped by sector, sized by market cap, coloured by change, with its colour scale (P until TM1). Markets: US stocks (the 500 largest by cap: TradingView's S&P 500 needs a constituents list no free source gives; stated on the page), India (as the screener), crypto coins (CoinGecko's top 100 with Binance's prices). A tile's click opens its chart.
19. **Headlines link out.** A headline opens the publisher's page in the system's browser (desktop) or a new browser tab (page); TradeCraft shows headline, source, time and summary only (data design).
20. **Calendars are a rail panel** with Economic, Earnings, Dividends and IPO, filters by country and importance, actual, forecast and previous (P until TM1).
21. **Events on the chart are Settings › Events:** Economic events (with Only future events and Events breaks), Latest news, News notification, and earnings, dividends and splits as TradingView's marks on the time scale with their cards (P until TM1). Ideas isn't built.
22. **Financials on the chart are indicators:** the Indicators dialog gets TradingView's Financials source with its categories (income statement, balance sheet, cash flow, statistics); a metric is a study with id `fin:<metric>`, in a pane of its own, its period (FQ, FY, TTM) in `params`, stepping at report dates. Alerts can take the same operand (`{"financial": "<metric>", "period": "FQ"}`).
23. **The object tree and data window come in stage 4,** because they are one rail page (the third button). Hiding one drawing comes with the tree's eye. Visual order and grouping stay in stage 7, group 8.
24. **The indicator editor is in the app,** in the Pine Editor's place (P until TM1), editing the files in `custom/` with a code editor of the kit's; a change on disk from another editor reloads it. This answers the desktop design's "Decisions to confirm" 6 the way TradingView does (the owner's ruling on the review, 2026-12-09).
25. **Watchlists:** flags in TradingView's seven colours (`watchlistFlags`, by colour, a list of symbols), sections as `###NAME` entries (TradingView's own list format), import and export as a `.txt` of comma-separated symbols with sections (TradingView's format, P until TM2), the details pane under the list.
26. **Seasonals live in the details pane** as a section (P until TM1), computed in the shell by `internal/seasonals`, a port of `web/lib/seasonals.js`.
27. **No limit on alerts, orders or strategies.** The engines are built for 2,000 active alerts (Ultimate's 1,000 price and 1,000 technical alerts, help, P until TM4). Ultimate's limit on watchlist alerts (TM4 reads it) isn't kept.
28. **The PTQ connector is a bottom-panel tab of ours,** as today's browser version has it, plus the tester's "Check with PTQ". TradingView has nothing like it.
29. **Snapshots:** Download image saves a PNG of the chart area to the Downloads folder with a toast naming it (desktop) or downloads it (page); Copy image puts it on the clipboard (`osascript` on macOS, the Win32 clipboard, `wl-copy` or `xclip` when present on Linux, `ClipboardItem` in the page). The other rows are TradingView's services.
30. **Settings › Data's rows are the data design's chains' providers:** Alpaca, Massive, OANDA, Finnhub, Tiingo, FRED, CoinGecko Demo, Upstox, the SEC contact, and FMP and Angel One, which item 6 doesn't list but its chains name (fundamentals SEC EDGAR → Finnhub → FMP → Nasdaq; India Upstox → Angel One → store → Yahoo, live the same order). Angel One's row takes the day's TOTP code; the seed is never stored (data design decision 4).
31. **Upstox's redirect address is `http://127.0.0.1:3790/oauth/upstox`,** a listener opened only while a login waits (the data design leaves port and path to the builder). A fixed port is what Upstox's exact-match rule needs; 3790 is outside TradeCraft's 3777 and the next few it tries.
35. **Binance Vision's bars are stored under their own source, `binance-vision`,** served like any other, with Settings' warning while other browsers are paired (the data design warns, it doesn't block).
36. **A watchlist's `###` entries are sections everywhere:** `state.Symbols(list)` skips them, and alerts, the hub's subscriptions, the filler and the CLI's watchlist reads use it.
37. **Today's browser version on `paper`:** a PATCH that carries `paper` with other keys has the other keys applied and `paper` dropped, with `"ignored": ["paper"]` in the answer; a PATCH of `paper` alone is a 409. The patched browser takes `paper` from the `state` event (a listener it didn't have) and calls `saver.assume("paper", …)` so it never sends it back. The store's refusal compares `paper`'s bytes, so a desktop `Update` that carries it unchanged passes.
38. **The replay's step is a hook list** (`addReplayStepHook`) that replay trading and strategies append to, so stage 3's `replay.go` is changed once, in PR 7.
32. **The pairing code and paired browsers show in the desktop's Settings › Data** (data design, "Pairing"), beside `/pair`.
33. **Export chart data** is TradingView's dialog in the Manage layouts menu (P until TM2), with today's own options (columns, separator, date pattern, decimals) kept under it.
34. **CSV imports stay:** Import bars in the main menu, Import signal in a strategy's Inputs; both TradeCraft's own.

## Decisions for the owner

Only what neither TradingView nor the data design settles.

1. **How the paid-plan rows get measured** (TM4: watchlist alerts, Ultimate's alert counts and expiry, several strategies on one chart, Ultimate's limit on watchlist alerts): a trial of a paid plan that the owner starts and cancels, the owner checking them by hand, or TradingView's help pages, marked (help).
2. **Email for alerts through the user's own mail account.** TradingView sends alert emails from its own service, which TradeCraft can't be (parity design, non-goals). TradeCraft could send them through an SMTP account the user enters in Settings › Data, with its password kept like a key; or leave email out and rely on webhooks and OS notifications, as this plan does until the owner says otherwise.

## Settled from TradingView's help pages and the measurements already on `main`

- **H1. "Alert volume" is a setting,** Settings › Alerts › Notifications › Alert volume, beside Automatically hide toasts (measured, section 23.7). The parity design's "alert volume" row is that: the sound's volume. Task T34.
- **H2. Settings › Trading's rows** (section 23.7): Buy/sell buttons, One-click trading, Execution sound, Show only rejection notifications; Positions and orders with Reverse position button and Trading controls, Project order for market orders, Profit and loss value (Positions, Brackets), Execution marks and labels, Extended price lines, Order and position alignment, in chart snapshots. Task T39.
- **H3. Settings › Events' rows** (section 23.7): Ideas, Economic events (Only future events, Events breaks), Latest news, News notification. Task T67.
- **H4. The chart menu's trading and alert rows** (section 10): "Add alert on X at P…" ⌥A, "Buy 1 X @ P limit" ⌥⇧B, "Sell 1 X @ P stop", "Add order on X at P…" ⇧T, and "Object tree". Tasks T33, T38, T47.
- **H5. The keys** (section 12): Add alert ⌥A, Open data window ⌥D, Save chart image ⌥⌘S; the drawer's Alerts, Trading, Screener and Pine sections give the rest in TM1. Tasks T33, T48, T50.
- **H6. The rail's order** (section 6.3): Watchlist, details, and news · Alerts · Object tree and data window · (room) · … Screeners · … Pine Editor · Calendars · …. TradeCraft shows only what it builds. Task T25.
- **H7. The watchlist's row menu** (section 6.2): Flag/Unflag X ⌥↵ · seven flag colours · Add X to watchlist › · Add X to compare · Add note for X · Add section · Add symbol, 252 wide, rows 32. Notes are out. Task T57.
- **H8. Delayed data in the watchlist** carries a data-mode letter ("D", "R"), 700 10px #ff9800 (section 6.1). TM1 measures its tooltip and the legend's badge. Task T52.

## What couldn't be measured, and what the plan does until it is

PR 0's sections of the measurements file are called [V4] (TM1, the visitor's pass), [A4] (TM2, the free account's), [D4] (TM3, TradingView Desktop) and [P4] (TM4, what needs a paid plan) until their numbers are known. TM5 measures the data delays into `docs/data-sources.md`. Until a row is measured its proposal holds, marked (P) in the code's comments.

| Not measured | Needs | Proposal (P) | Used by |
|---|---|---|---|
| The rail's Alerts, Object tree and data window, Calendars and Pine Editor pages, their heads, tabs and rows | Visitor; Alerts' list needs an account | the watchlist's page head (section 6.1), a 28 tab strip, rows of 32 | T25, T32, T47, T66, T49 |
| The Screeners button's menu, the screener page, its pills, column tabs, rows | Visitor | decision 17; rows of 40, 13 px | T61 |
| The heatmap page: groups, labels, colour scale, timeframe | Visitor | decision 18; −3 % to +3 % in seven steps from #f23645 through #313131 to #089981 | T62 |
| News Flow, a headline's card, the details pane's news | Visitor | decision 19 | T65, T56 |
| The Calendars panel or page | Visitor | decision 20 | T66 |
| Events on the time scale: marks, cards, colours | Visitor | 16 dp circles with E, D, S on the time scale, a card under the pointer | T67 |
| The freshness badge in the legend, its tooltip; the market-status icon, its tooltip and states; extended hours' look; ADJ | Visitor | the watchlist's letter (H8) after the symbol in the legend; a 12 dp sun, moon, crescent and closed mark | T52 to T54 |
| The Indicators dialog's Financials source and a financial study on the chart | Visitor (the list); account (adding) | decision 22 | T68 |
| The Create alert dialog, every control, its menus; the Alerts list and log; a toast; sounds' names; alert lines and their drag | Account | the kit's dialog with Settings and Notifications tabs; a toast of 360 at the bottom right; an alert line dashed in the alert colour with a bell on the price scale | T32 to T35 |
| The Trade button's panel, Paper Trading's connect, account summary, tabs, columns; the order ticket; Buy and Sell on the chart; position and order lines | Account | decision 12; the panel 300 high at first | T36 to T39 |
| The Strategy Tester's tabs, header and rows; a strategy's Properties tab | Account | decision 16 | T41 to T44 |
| Watchlist flags, sections, import and export, the list menu signed in | Account | decision 25 | T57, T58 |
| The object tree's rows and buttons; the data window's rows | Visitor | rows of 32 with an eye, a lock and a bin under the pointer | T47 |
| Export chart data's dialog; the snapshot menu | Account | decision 33, decision 29 | T50 |
| Replay Trading | Account | decision 13 | T40 |
| TradingView Desktop: pages in tabs, OS notifications, sounds | Desktop | decision 2, decision 9 | T27, T35 |
| TradingView Desktop on Windows and Linux: what closing the last window does (quits, or keeps running for alerts) | TM3 on a Windows or Linux machine if the owner has one, else TradingView's help, marked (help) | stage 3's rule: it quits | T29, T35, T73 |
| Paper Trading's Commission Settings | Account | decision 12 | T36 |
| Watchlist alerts, alert counts and expiry on Ultimate | Paid | decisions 8 and 27 (help) | T21, T32 |
| Yahoo's and Nasdaq's delay for US and NSE stocks; datacenter answers | TM5: an Alpaca key, an Upstox login, market hours, a GitHub runner | "Unknown delay" | T1, T52 |

## Departures from today's browser version (TradingView wins)

| Item | Browser today | Stage 4 does (TradingView) |
|---|---|---|
| Alerts | a side tab with a form; checked every 15 s | the Create alert dialog, the Alerts rail page with its log, alert lines; checked as prices arrive |
| Alert conditions | seven operators, three triggers, all or any | TradingView's thirteen operators, its triggers by alert kind, up to five conditions that must all hold, expiry, name |
| Paper trading | a bottom tab; orders fill in the page while it is open | the Trading panel and order ticket; the server fills with every window closed |
| Replay paper | the same tab on the replay account | Replay Trading |
| Strategy tester | a bottom tab with the rule form beside the result | strategies added from the Indicators dialog, a settings dialog, the Strategy Tester report |
| Screener and heatmap | bottom tabs | pages, in a tab on the desktop |
| News, calendars | side tabs | details' news, News Flow, the Calendars panel, events on the chart |
| Financials | a bottom tab of tables | financial indicators on the chart and a financials page |
| Seasonals | a bottom tab | a section of the details pane |
| Indicator editor | a bottom tab | the Pine Editor's place |
| CSV export | a dialog of ours | Export chart data, with ours under it |

## Differences from TradingView that stay

The design's own (name and logo, our icons and sounds, our sentences, no TradingView services, Inter).

| Difference | Reason |
|---|---|
| No email, SMS or app push for alerts; OS notifications instead | Decision 9 |
| Strategies are rules, not Pine; the editor edits JavaScript | Parity design, "Can't be matched" |
| The Quant checks tab, the "stop first" fill, the spread setting, the PTQ tab, CSV imports and our export options | Today's browser version has them, and TradingView has nothing in their place |
| The heatmap's US market is the 500 largest by cap, not the S&P 500 | Decision 18 |
| Columns, metrics and calendars a free source can't fill aren't shown; India has no news or fundamentals | Data design, decision 8 |
| Windows has no OS notification until stage 5 | Decision 9 |
| No limit on alerts, orders, strategies or watchlist alerts | Decision 27 |
| A webhook is sent at most once; a crash between the write and the send loses it, and the log says so | Decision 7a |
| Alerts from today's browser with Any of the conditions keep it | Decision 7 |

## Review Focus

The inputs and conditions the specs don't spell out that are most likely to bite somebody, most likely first. Each has its test in the task that owns the code.

1. **A stream that drops, a host that sleeps, a restart or a crash, while alerts and paper orders are armed.** Expected: an alert fired is written before anything is sent, so a crash never fires it again (T21 `TestAFireIsSavedBeforeItsWebhook`, `TestACrashAfterAFireDoesntFireAgain`, `TestShutdownMidFire`, `TestARestartChecksTheBarsMissedWhileDown`); a fill is written before it is shown (T24 `TestAFailedWriteDoesntFill`); on the next update after a gap the bars missed are loaded; a crossing inside the gap fires once at most (on the bar it happened on, as the old loop would have), never twice; no paper order fills at a price older than the gap, and a fill after one says it came after a gap. Task T21 `TestAGapIsCheckedOnce`, T24 `TestNoFillAtAStalePriceAfterAGap`.
2. **Today's browser version and the new app on the same account and alerts, and a retried request,** one of them stale: an unpatched browser filling paper orders itself, a browser editing an alert the server has just fired and stopped. Expected: the server is the only one to fill; a stale whole-account write is refused (409) and the browser says so; an alert's PATCH changes only the fields sent. Task T24 `TestARetriedPlaceIsOneOrder`, `TestAMixedPatchKeepsItsOtherKeys`, `TestAnUnpatchedBrowsersPaperWriteIsRefused`, T22 `TestAPatchKeepsTheFiredCount`.
3. **Keys and paired browsers.** A key typed on a paired machine, a key in a URL in an error, a key removed while its data is cached. Expected: 403 and nothing stored; the URL redacted everywhere; the bars and reference data it fetched deleted. Task T2 `TestRedactedEverywhere`, T10 `TestAKeyFromAPairedBrowserIsRefused`, T16 `TestRemovingAKeyForgetsItsBars`.
4. **A source that runs out mid-session:** Finnhub's minute budget, Tiingo's 500 symbols a month, Yahoo resting 10 minutes. Expected: charts load before backfill; panels fall to the next source or say what is missing and when it comes back; nothing older is shown as live. Task T4 `TestAChartNeverWaitsBehindBackfill`, T19 `TestAPanelSaysWhenASourceRests`.
5. **Scale:** 2,000 alerts, a watchlist alert on 300 symbols, Alpaca's 30 socket slots. Expected: alerts get at most half the scarce slots and are polled beyond them, marked; one update checks one symbol's alerts. Task T12 `TestAlertsTakeAtMostHalfTheSlots`, T21 `BenchmarkAnUpdateChecksOneSymbol`.

## What stage 4 needs from stages 1c, 2 and 3

None was fully merged when this plan was written: stage 1c is `web/stage-1c`, stage 2 is `app/stage-2-1-model` to `app/stage-2-7-channel-fib` and later, stage 3 has merged only its PR 0 and PR 1's desktop half.

- **PR 1 needs stage 3's PR 2 merged:** both change `internal/httpx/httpx.go` (stage 3's proxy atomic; PR 1's redactor and the limiter's hooks in `Do`). PR 1 adds Deriv's declaration in a file of its own and leaves `deriv.go`'s dial to stage 3's PR 2. PR 2 needs PR 1.
- **PR 3 needs stage 1c and stage 3's PR 3 merged:** stage 1c's `events.go` with client queues, `internal/webclient` and the page's live feed; stage 3's PR 3 changes `events.go` (layout ids in the state event) and `routes_state.go` (the stale layout's 409), which PRs 3 and 6 change too. PR 4 needs PR 2 (both change the chains in `providers/candles.go`). PR 5 needs PRs 3 and 4. PR 6 needs PRs 3 and 5.
- **PR 7 (the frame) needs PR 6 and all of stage 2 and stage 3 merged:** `market` and `paper` types (PRs 5 and 6) are in its interfaces; slots (stage 3's L17), `addHeaderItem` and `addBinding`, the tab strip (L45) for pages, replay (L25) for Replay Trading, compare (L30) for alerts on a compare symbol, the drawings' menus and the position tool (stage 2) for alerts on drawings and Create limit order.
- **If stage 1c's go/no-go has failed,** the page's halves (the `webclient` files of PRs 3, 5 and 12, the page's `Notifier`, its pages' addresses, PR 16's page tasks) go; the rest stands.

## Pull requests

Each has its own branch, cut from `main` when what it needs has merged ("Order").

| PR | Branch | Plan file | Tasks | Count | Usable result |
|---|---|---|---|---|---|
| 0 | `docs/stage-4-measurements` | `2026-12-09-stage-4-pr0-measurements.md` | TM1 to TM5 | 5 | The open rows above measured, or marked as still open; Yahoo's and Nasdaq's delays known |
| 1 | `app/stage-4-1-registry` | `2026-12-09-stage-4-pr1-registry.md` | T1 to T4, T4a | 5 | Providers declared in a registry, chains built from it, freshness on every answer, one limiter per source with priorities and `usage.json`, keys redacted from every URL |
| 2 | `app/stage-4-2-keys` | `2026-12-09-stage-4-pr2-keys.md` | T5 to T10, T75, T10a | 8 | Keys in the OS's store, `tradecraft keys`, the `/api/sources` routes; Finnhub, Tiingo, FRED, CoinGecko Demo, SEC EDGAR, Upstox, FMP and Angel One; their catalogues in search |
| 3 | `app/stage-4-3-hub` | `2026-12-09-stage-4-pr3-hub.md` | T11 to T13, T74, T13a | 5 | One upstream stream per symbol shared by the desktop, every page, alerts and fills, Binance and the key providers' sockets; pages stop dialling Binance |
| 4 | `app/stage-4-4-bar-store` | `2026-12-09-stage-4-pr4-bar-store.md` | T14 to T16, T16a | 4 | Closed bars on disk, read before upstream; background fill from Tiingo and Massive; Binance Vision months for replay and backtests |
| 5 | `app/stage-4-5-market` | `2026-12-09-stage-4-pr5-market.md` | T17 to T20, T20a | 5 | Every panel's data with freshness and missing-data answers: details, screener, heatmap, fundamentals and financial series, news, calendars, chart events, dividends and splits, sessions |
| 6 | `app/stage-4-6-engines` | `2026-12-09-stage-4-pr6-engines.md` | T21 to T24, T24a | 5 | Alerts checked as prices arrive with TradingView's conditions; paper orders filled on the server; today's browser patched |
| 7 | `app/stage-4-7-frame` | `2026-12-09-stage-4-pr7-frame.md` | T25 to T30, T30a | 7 | The shell's registries, chart layers, pages, notifications and wiring that every panel uses |
| 8 | `app/stage-4-8-alerts` | `2026-12-09-stage-4-pr8-alerts.md` | T31 to T35, T35a | 6 | Alerts in the window and the page: dialog, panel, lines, toasts, sounds, OS notifications |
| 9 | `app/stage-4-9-trading` | `2026-12-09-stage-4-pr9-trading.md` | T36 to T40, T40a | 6 | Paper trading through the Trading panel, order ticket and chart; replay trading |
| 10 | `app/stage-4-10-tester` | `2026-12-09-stage-4-pr10-tester.md` | T41 to T45, T45a | 6 | Strategies on the chart and the Strategy Tester's report, quant checks, CSV imports, the PTQ check |
| 11 | `app/stage-4-11-chart-tools` | `2026-12-09-stage-4-pr11-chart-tools.md` | T46 to T50, T50a | 6 | Object tree and data window, the indicator editor, snapshots, Export chart data, the PTQ tab |
| 12 | `app/stage-4-12-data-settings` | `2026-12-09-stage-4-pr12-data-settings.md` | T51 to T55, T55a | 6 | Settings › Data with keys, logins, usage, terms and pairing; freshness badges, missing-data messages, market status, extended hours, ADJ |
| 13 | `app/stage-4-13-watchlist` | `2026-12-09-stage-4-pr13-watchlist.md` | T56 to T59, T59a | 5 | The details pane with news and seasonals; flags, sections, menus, import and export |
| 14 | `app/stage-4-14-screener-heatmap` | `2026-12-09-stage-4-pr14-screener-heatmap.md` | T60 to T63, T63a | 5 | The screener and heatmap pages |
| 15 | `app/stage-4-15-news-calendars-financials` | `2026-12-09-stage-4-pr15-news-calendars-financials.md` | T64 to T68, T68a | 6 | News Flow, the Calendars panel, events on the chart, financials on the chart and their page |
| 16 | `app/stage-4-16-web-and-checks` | `2026-12-09-stage-4-pr16-web-and-checks.md` | T69 to T73 | 5 | The same in the page in three browsers, round trips with today's version, the limits, the owner's checks |

95 tasks.

### Order, and what can run side by side

```
now:                           PR 0 (Chrome, TradingView Desktop, market hours)
beside stage 3's build:        track D: (stage 3 PR 2) PR 1 ── PR 2 ──┬─ (stage 1c, stage 3 PR 3) PR 3 ─┬─ PR 5 ── PR 6
                                                                       └─ PR 4 ──────────────────────────┘
after stage 3 and PR 6:        PR 7 (the frame), alone
after PR 7:                    track A: PR 8 ── PR 9
                               track B: PR 10 ── PR 11
                               track C: PR 12 ── PR 13 ── PR 14 ── PR 15
after the three tracks:        PR 16
```

- **PR 0 runs now; track D runs while stage 3 is built,** gated where they share files ("What stage 4 needs"). What track D shares with stage 3: `README.md` (every pull request); `internal/httpx/httpx.go` (stage 3's PR 2, so PR 1 waits for it); `internal/server/events.go` and `routes_state.go` (stage 3's PR 3, so PRs 3 and 6 wait for it); `internal/server/server.go`, where several of both stages' pull requests add a line at start, for the controller to merge; and `docs/api.md`. Track D doesn't touch the shell, the chart or `internal/state`'s types, which stage 3 changes most; PR 6's browser patch changes `web/js/panels.js`, which stage 3 doesn't. PR 0 holds the owner's Chrome and TradingView Desktop: nothing else measures meanwhile. TM5 waits for market hours and the owner's keys.
- **PR 4 beside PR 3,** after PR 2: PR 4 adds `internal/barstore` and a hook in `providers/candles.go` and `history.go` (`throughStore`); PR 3 adds `internal/hub` and changes `internal/server/events.go`, `internal/webclient` and the binaries' live feeds. The one file both change is `internal/server/server.go`, where each opens its part at start (a few lines, for the controller to merge). Track D is otherwise one pull request after another, because PRs 1, 2 and 5 all rebuild chains in `internal/providers`.
- **PR 7 alone, after PR 6 and stage 3.** Its interfaces carry `market` and `paper` types, so it can't start earlier; every later pull request stands on its registries. Track D finishing before stage 3 does keeps PR 7 from waiting on it.
- **Tracks A, B and C after PR 7.** A fourth would share files with them. Each track's pull requests touch the same files one after another (A: `internal/alerts`, `internal/paper`, the chart's price lines; B: the Indicators dialog's sources, the chart's trade marks, the bottom panel's tabs; C: the watchlist's files, the legend, the bottom bar, `internal/desktop/pages`). Since PR 7 waits for PR 6, everything after it has PRs 5 and 6.
- **What PR 7 sets up so that the tracks touch few of the same files:** `Config` has every stage 4 field (`Alerts`, `Trading`, `Market`, `Sources`, `PTQ`, `Files`, `Custom`, `Imports`, `Notifier`, `OpenPage`, `OpenURL`); the replay's step has a hook list (decision 38); `state` has every stage 4 key typed; `chart.Chart` has its four layers as fields and takes marks and buttons into the symbol's legend row from any owner; `slot` has `alertLines`, `orders`, `strategies`, `events`; the rail, the bottom panel, every menu, the Settings dialog, the Indicators dialog's left column, the studies that aren't computed (`strategy:`, `fin:`) and the wiring of both binaries are registries that files append to; golden cases and exit checks are one file per pull request.
- **Files more than one track changes,** a few lines each, for the controller to merge when the second lands: `README.md` (every pull request); `internal/desktop/icons/icons_gen.go`, which is generated: the second merge runs `go generate ./internal/desktop/icons` rather than merging lines; `docs/superpowers/specs/tradingview-ui-measurements.md` (every comparison step adds rows to its own section); `build/wasm-imports.sh`'s allowed list (PR 10's `backtest` and `quant`, PR 13's `seasonals`; PR 7 allows every package under `internal/desktop/pages`); `internal/desktop/kit/gallery.go` when a track adds a kit widget (B's code editor and tree, C's treemap stays in its page). Nothing else is shared between A, B and C.
- **Comparing with TradingView uses the owner's one Chrome** (and TradingView Desktop for PRs 8 and 14): those steps run one at a time across the tracks.
- **When quota is tight,** tracks A and B merge into one (A then B); C stays beside it.

### Tasks for a UI-focused implementer

Judged against TradingView, the measurements and golden images: T25 to T27, T31 to T40, T41, T43, T44, T46 to T49, T51 to T54, T56 to T58, T60 to T62, T64 to T68. The rest are data, engines, state, server routes and plumbing.

## File map

| Path | Responsibility | PR |
|---|---|---|
| `docs/superpowers/specs/tradingview-ui-measurements.md`, `docs/data-sources.md`, `build/delaycheck/`, `.github/workflows/delaycheck.yml` | What PR 0 measured; the delays | 0 |
| `internal/series/freshness.go` | `Freshness` | 1 |
| `internal/providers/registry.go`, `declare_*.go`, `chain.go`, `redact.go`, `limit.go`, `priority.go`, `usage.go` | Registry, chains, redaction, limiter, priorities, quotas | 1 |
| `internal/cli/local.go` | The CLI's `Local` mode: limiter, writes under the lock | 1 |
| `internal/keys/` | Credential store, file fallback, environment, `feeds.json` import | 2 |
| `internal/providers/finnhub.go`, `tiingo.go`, `fred.go`, `coingecko.go`, `sec.go`, `upstox.go`, `catalogue.go` | The new providers and catalogues | 2 |
| `internal/server/routes_sources.go`, `oauth.go`; `internal/cli/keys.go`; `cmd/tradecraft/main.go` | `/api/sources`, the Upstox redirect, `tradecraft keys` | 2 |
| `internal/hub/`, `internal/server/events.go`, `routes_live.go`, `internal/webclient/live.go`, `cmd/tradecraft-web/socket.go`, `cmd/tradecraft-desktop/data.go` | Shared streams | 3 |
| `internal/barstore/`, `internal/providers/store.go` | The bar store, fill and backfill | 4 |
| `internal/market/`, `internal/sessions/`, `internal/marketinfo/*.go`, `internal/providers/screener.go`, `internal/server/routes_panels.go`, `internal/webclient/market.go`, `cmd/tradecraft-desktop/market.go` | Every panel's data | 5 |
| `internal/alerts/`, `internal/paper/`, `internal/paper/engine/`, `internal/server/routes_alerts.go`, `routes_paper.go`, `web/js/panels.js`, `web/test/paper.test.mjs` | The engines and the browser's patch | 6 |
| `internal/desktop/shell/rail.go`, `bottompanel.go`, `registry.go`, `notifier.go`, `missing.go`, `data_stage4.go`, `internal/desktop/pages/` (with `missing.go`), `cmd/tradecraft-desktop/files.go`, `cmd/tradecraft-web/files.go`, `internal/desktop/chart/pricelines.go`, `trademarks.go`, `timeevents.go`, `values.go`, `internal/desktop/notify/`, `internal/desktop/sounds/`, `cmd/tradecraft-desktop/wiring.go`, `cmd/tradecraft-web/wiring.go`, `notify.go`, `internal/state/stage4.go` | The frame | 7 |
| `internal/desktop/shell/alerts*.go`, `internal/webclient/alerts.go`, `cmd/tradecraft-desktop/wire_alerts.go` | Alerts' interface | 8 |
| `internal/desktop/shell/trading*.go`, `orderticket.go`, `replaytrading.go`, `internal/webclient/trading.go` | Trading's interface | 9 |
| `internal/desktop/shell/strategy*.go`, `tester*.go`, `imports.go`, `ptqcheck.go` | The tester | 10 |
| `internal/desktop/shell/objecttree.go`, `datawindow.go`, `editor.go`, `snapshot.go`, `exportdata.go`, `ptqtab.go`, `internal/desktop/kit/codeedit.go`, `tree.go`, `internal/desktop/clipimage/` | Chart tools | 11 |
| `internal/desktop/shell/datasettings.go`, `freshbadge.go`, `marketstatus.go`, `adj.go`, `internal/webclient/sources.go`, `cmd/tradecraft-desktop/sources.go` | Settings › Data and freshness | 12 |
| `internal/desktop/shell/details.go`, `wlflags.go`, `wlsections.go`, `wlmenus.go`, `wlimport.go`, `internal/seasonals/` | The watchlist | 13 |
| `internal/desktop/pages/screener/`, `internal/desktop/pages/heatmap/` | Screener and heatmap pages | 14 |
| `internal/desktop/pages/newsflow/`, `internal/desktop/pages/financials/`, `internal/desktop/shell/calendars.go`, `chartevents.go`, `financials.go` | News, calendars, events, financials | 15 |
| `internal/webclient/keys.go`, `cmd/tradecraft-web/keys.go`, `build/webbench/`, `docs/web-perf.md`, `web/test/` | The page and the checks | 16 |
| `internal/desktop/icons/src/` | Every new icon | 7 to 15 |
| `README.md` | Current at every merge | every PR |

## Names used across files

Defined in the task named; later tasks use them as written.

- `series` (T1): `Freshness{Kind FreshKind; DelayMin int; Venue, Source, Reason, Fix string}`, `FreshKind` (`Live`, `LivePartial`, `Delayed`, `EndOfDay`, `Indicative`, `NotExchange`, `UnknownDelay`, `StandIn`), `Chart.Freshness`.
- `providers` (T1 to T4): `Provider`, `Declaration`, `Capability`, `AssetClass` (`Crypto`, `CryptoPerp`, `USStock`, `USIndex`, `INStock`, `Forex`, `Futures`, `Economic`, `CSV`), `Kind` (`Bars`, `Trades`, `Quotes`, `Fundamentals`, `News`, `Calendar`, `Options`, `Screener`, `Catalogue`), `Limit`, `Terms`, `KeyField`, `Plan`, `Register`, `All`, `ChainFor`, `Redact`, `RedactText`, `KeySource`, `SetKeys` (T6), `Limiter`, `Priority` (`PriorityChart`, `PriorityLive`, `PriorityWatchlist`, `PriorityAlerts`, `PriorityScreener`, `PriorityBackfill`), `WithPriority`, `PriorityOf`, `Usage`, `Resting`, `Rest`. (T7 to T9) `UpstoxLoginURL`, `UpstoxExchange`, `Catalogues`, `SetSECContact`.
- `keys` (T5, T6): `Keys`, `Open`, `Options`, `Get`, `Set`, `Remove`, `Masked`, `Backend`, `ImportFeeds`, `EnvName`.
- `server` (T10): `GET /api/sources`, `PUT /api/sources/{id}`, `POST /api/sources/{id}/test`, `DELETE /api/sources/{id}`, `POST /api/sources/{id}/login`, `PUT /api/sources/sec/contact`; `market.SourceRow` (T17).
- `hub` (T11, T12): `Hub`, `New`, `Options`, `Sub`, `Update`, `Subscribe`, `Reachable`, `Slots`; server `POST /api/live/subscribe`, the `live` event; `webclient.Client.Live` (T13).
- `barstore` (T14 to T16): `Store`, `Open`, `Key`, `Read`, `Write`, `Forget`, `Evict`, `Filler`, `Want`, `Vision`.
- `market` (T17): `Source`, `Details`, `Stat`, `MarketStatus` (`Open`, `PreMarket`, `PostMarket`, `Closed`, `Holiday`), `NewsQuery`, `NewsItem`, `NewsPage`, `CalendarKind` (`Economic`, `Earnings`, `Dividends`, `IPO`), `CalendarQuery`, `CalendarRow`, `ScreenQuery`, `ScreenFilter`, `Column`, `ScreenRow`, `ScreenPage`, `HeatmapQuery`, `HeatTile`, `HeatmapPage`, `Financials`, `Statement`, `Metric`, `MetricSeries`, `ChartEvent`, `EventKind` (`Earnings`, `Dividend`, `Split`, `Economic`, `Headline`), `Missing`, `SourceRow`, `Usage`. `sessions` (T20): `Exchange`, `For`, `StatusAt`, `ExtendedHours`. `marketinfo.Local` (T18), `webclient.Market` (T20).
- `alerts` (T21, T22): `Manager.UseHub`, `Manager.UseMarket`, the fields `checkedTo` and `checkedToBySymbol`, the log entry's `webhook: "pending"`, `ChannelOps`, `MovingOps`, `TriggerOncePerMinute`, the alert fields `name`, `expires`, `notify`, operand `{"financial", "period"}`. `paper` (T23): `Account`, `Position`, `Order` (with `CID`), `OrderType` (`Market`, `Limit`, `Stop`, `StopLimit`), `Side`, `Bracket`, `Execution`, `Fresh`, `Place`, `Modify`, `Cancel`, `ClosePosition`, `Reverse`, `OnPrice`, `OnBar`, `Equity`, `Reset`, `SyncBrackets`, `ErrRejected`. `paper/engine` (T24): `Engine`, `New`; routes `/api/paper`, `/api/paper/orders`, `/api/paper/orders/{id}`, `/api/paper/positions/{symbol}/close`, `/reverse`, `/api/paper/reset`; the `paper` event.
- `shell` (T25 to T30): `railPage`, `addRailPage`, `bottomTab`, `addBottomTab`, `openBottom`, `MenuID` (`MenuChart`, `MenuPriceScale`, `MenuDrawing`, `MenuLegendStudy`, `MenuWatchlistRow`, `MenuWatchlistList`, `MenuMain`, `MenuLayouts`, `MenuPositionTool`), `menuRow`, `addMenuRow`, `settingsSection`, `addSettingsSection`, `pickerSource`, `addPickerSource`, `studyKind`, `addStudyKind`, `Config.Alerts`, `Config.Trading`, `Config.Market`, `Config.Sources`, `Config.PTQ`, `Config.Files`, `Config.Custom`, `Config.Imports`, `Config.Notifier`, `Config.OpenPage`, `Config.OpenURL`, `addReplayStepHook`, `AlertsData`, `TradingData`, `SourcesData`, `PTQData`, `Files`, `Notifier`, `Notification`, `missingView`, `slot.alertLines`, `slot.orders`, `slot.strategies`, `slot.events`. `pages` (T27): `Page`, `Env`, `Register`, `Open`; `MissingView` (T30), `FreshMark`, `FreshTip` (T52), `HeadlineRow` (T64). `chart` (T28): `PriceLine`, `SetPriceLines`, `PriceLineEvents`, `PriceLineEvent`, `TradeMark`, `SetTradeMarks`, `TimeEvent`, `SetTimeEvents`, `TimeEventHover`, `SetLegendExtras`, `LegendMark`, `LegendButton`, `LegendExtraEvents`, `ValuesAt`, `SeriesValue`; `SetSessionShade` (T54). `notify` (T29): `Desktop`, `New`. `sounds` (T29): `Names`, `WAV`, `Play`.
- `state` (T21): `Symbols(list []string) []string`. (T30): `Settings.Trading`, `Settings.Alerts` (`Lines`, `OnlyActive`, `Volume`, `HideToasts`), `Settings.Events`, `Settings.ExtendedHours`, `Settings.Adjust`, `Settings.BarStoreGB`, `State.WatchlistFlags`, `State.Screens`, `PaperOf` (`paper` stays raw in the struct).
- Later shell names: (T31 to T35) `alertDialog`, `alertSeed`, `openAlertDialog`, `alertsPage`, `alertLines`, `showAlertToast`; (T36 to T40) `tradingPanel`, `orderTicket`, `orderLines`, `buySell`, `replayTrading`; (T41 to T45) `strategies`, `strategyDialog`, `testerTab`, `runStrategy`, `quantTab`, `importSignal`; (T46 to T50) `kit.Tree`, `kit.CodeEditor`, `objectTreePage`, `dataWindow`, `editorPage`, `snapshot`, `exportData`, `importBars`, `ptqTab`; (T51 to T55) `dataSection`, `freshBadge`, `marketStatus`, `adjButton`; (T56 to T59) `detailsPane`, `flags`, `sections`, `rowMenu`, `parseList`, `formatList`; (T64 to T68) `calendarsPage`, `chartEvents`, `financialsSource`.

## The specs' stage 4, item by item

| The specs say | Tasks |
|---|---|
| Alerts panel with notifications (desktop design) | T31 to T35, T29 |
| Alerts checked as prices arrive; alerts on financial figures; alert volume (parity design) | T21, T22; T34 (H1) |
| Strategy tester with quant checks | T41 to T45 |
| Screener, heatmap | T18, T60 to T63 |
| Seasonals | T59 |
| Financials; financials drawn on the chart | T18, T68 |
| News, calendars | T18, T64 to T67 |
| Paper trading | T23, T24, T36 to T40 |
| PTQ connector, CSV imports, indicator editor | T44, T49, T50 |
| Watchlist import and export; watchlist details | T56 to T59 |
| The object tree and data window | T47, T48 |
| Data design items 2 to 11 | TM5 (2); T1 to T4 (3, 4); T5 to T10, T75 (5, 6's providers); T51 (6's screen); T52 to T54 (7); T11 to T13, T74 (8); T14 to T16 (9); T17 to T20, T21, T23 (10); T55 (11) |
| Stage 3's leftovers | T40 (replay trading), T31 (alerts on compare), T57 (Add to compare), T45 (favourite indicators), T27 (pages in tabs) |
| Stage 2's leftovers | T31 (alert on a drawing), T38 (Create limit order, trading rows), T47 (Object tree row) |
| A stage's golden images and tests are shared; each surface adds a checklist | every UI PR's last task; T69 to T73 |

## Self-review notes

- **The review of 2026-12-09** (`.superpowers/plan-review.md`, not in the repository) was checked point by point in the code and on TradingView's help pages and taken in: write before acting and at-most-once webhooks (C1, decision 7a); the order graph and what track D shares with stage 3 (I1, I2); paper fills written first, client order ids and fills from the bar's path (I3); `checkedTo` and restarts as gaps (I4); a rolling window per stream (I5); notifications once at process level (I6); the old browser's mixed PATCH (I7); `feeds.json`'s plan fields (I8); sections everywhere (I9); triggers by alert kind and "Add condition" (I10, confirmed on "Why is the Once Per Bar option missing?" and "Multi-condition alerts"); FMP and Angel One in (I11, the owner's ruling); `Config.Custom` and `Imports` (I12); and the minor points (M1 to M8). On M9: the data design's file still says "draft", and the owner's ruling of 2026-12-09 is that the merged data design decides data questions, so the plan treats it as binding. Where the review went further than its source: the multi-condition page doesn't say watchlist alerts can't have several conditions, so that rule is (P) until TM4; the watchlist-alerts page names no Ultimate limit, so TM4 reads it. It also missed that PR 3 opened no socket for the key providers (Alpaca, Finnhub, OANDA, Upstox, Angel One), whose slots it hands out: T74 adds them.

- **Coverage.** Every row of the parity design's stage 4 and "already there" lists that today's browser version has (alerts with several conditions on a symbol or a watchlist, webhooks, strategy tester, screener for crypto, US stocks and ETFs, CSV and image export) maps to a task; the desktop design's "4. Panels" list does; the data design's items 2 to 11 do (item 1 is merged).
- **Claims about existing code** checked on `main` at `0d39b61`: `alerts.Manager` has `Add`, `Update` (merges a patch's keys), `Remove`, `Evaluate`, `Start(15 * time.Second)`, `OnFire`, `UseState`, `Candles` and `Client` hooks, and keeps `data/alerts.json` and `data/alert-log.json` as `backtest.Object` lists in JS key order; `backtest.Ops` is `>`, `<`, `>=`, `<=`, `crossesAbove`, `crossesBelow`, `crosses`; `backtest` and `quant` import no `os`, `net` or `syscall`; `/api/scan`, `/api/backtest`, `/api/screener`, `/api/calendar`, `/api/earnings`, `/api/dividends`, `/api/news`, `/api/financials`, `/api/ptq/*`, `/api/custom`, `/api/import/*` are the server's; paper trading is client-side in `web/js/panels.js` (`fill`, `checkOrders` on `app.priceListeners`) and `paper.js` (`syncBrackets`), with `paper` and `replayPaper` in `state.json`; the tester runs `web/lib/backtest.js` in the browser and the quant checks `web/lib/robustness.js`; `shell.Data` has `Candles`, `CandlesBefore`, `Search`, `Resolve`, `Quotes`, `Sources`, `Indicators`, `Compute`, `Live`; `build/wasm-imports.sh`'s allowed list on `web/stage-1c`; `server.hostOnly` and `fromHost` in `pairing.go`; `providers.feedConfig` reads `data/feeds.json`; on `web/stage-1c` `Hub.Broadcast` closes a client 256 events behind.
- **Less detailed on purpose,** with what is to be pinned down in the task: T32, T36, T43, T61, T62 and T66 start with their own measuring step, which reads PR 0's sections first; nothing about their look is proposed beyond the table above.
- **Proportion.** The specs' stage 4 lines are short; the plan is long because stage 4 is seventeen pull requests on both the data and the interface side and most of its look is still to be measured. Tasks give signatures, values and test names with their assertions, and leave the bodies to the implementer.
