# Stage 4, PR 6: Alerts as Prices Arrive, and Paper Fills on the Server Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Alerts are checked as each price arrives from the hub instead of every 15 seconds, with TradingView's operators, triggers, expiration, name and notification options, on prices, indicators, drawings, compare symbols, watchlists and financial figures; paper orders are filled by the server as prices arrive, with every window closed, in TradingView's Paper Trading model; today's browser version is patched to use the server's paper routes, and nothing it wrote is lost.

**Architecture:** `alerts.Manager` keeps its `backtest.Object` alerts and files and gets `UseHub`: each active alert subscribes its symbols at `PriorityAlerts`; an update for a symbol checks that symbol's alerts on its bars (the bar store and cache, plus the forming bar). The new operators and the financial operand are `alerts`' own, over `backtest.ResolveSeries`. `internal/paper` is the account as pure Go (orders, brackets, fills, P&L), on the wasm allowed list so that the shell's replay trading uses it too; `internal/paper/engine` holds the live account, subscribes the symbols of open orders and positions, writes fills with `state.Store.Patch` on `paper`, and serves `/api/paper/*`.

**Tech Stack:** Go 1.27.1; `internal/alerts`, `internal/backtest` (unchanged), `internal/hub`, `internal/market` (metric series), `internal/state`, `internal/server`; node 22 for `web/test`.

**Spec:** parity design rows "Alerts checked as prices arrive instead of every 15 s; alerts on financial figures"; data design "Panels and other features" (alerts on shared streams; paper fills at the best live price, delayed fills marked); desktop design "Who writes the data folder" (one writer evaluates alerts); overview decisions 4 to 9, 11, 12, 27, Review Focus 1, 2 and 5.

> **Refreshed 2026-12-15** against `main` at `eb48466e` (stage 3 PRs 1 to 8, 10 and 11 merged) and PR 1's branch at `d2b39df5`. What changed:
>
> - `State.Update` returns nothing and the file follows about 400 ms later, so it can't tell the engine that a write failed. `state.Store.Patch` writes the file before it returns, gives the error and leaves the state as it was: T24's engine writes `paper` with it, origin `"paper"`.
> - Stage 3's PR 3 is on `main`: a stale layout's 409 carries `staleLayout: true`, and `api.js` and `persist.js` act on it. T24's 409 for `paper` takes the same path, so those two files are in its list.
> - A drawing is now in one of three places (the chart's own list, its layout's, the global one), and a layout may have a draft. An alert's `line` operand has no drawing id today, only points. T22 says how it finds the drawing.
> - The CLI reads no watchlist, so T21 changes nothing in `internal/cli`.
> - The engines are the process's: every tab's shell and every page see the one alert manager and the one account. Order of stopping in `Server.Stop` is written down.
> - Ids are ours (`US:MSFT`, not `NASDAQ:MSFT`), so the NYSE, NASDAQ and AMEX rule asks `market.Details` for the exchange.
>
> **For the owner:** Decisions 7a and 11 name `State.Update` as the write a fill waits for. It is asynchronous and reports nothing, so the plan uses `Store.Patch` for the engine's writes; the rule (written, then shown) is unchanged. Decision 36 gives the CLI's watchlist reads as a user of `state.Symbols`; there are none.

## Global Constraints

The overview's apply. For this PR:

- Branch `app/stage-4-6-engines`, cut from `main` once PRs 3 and 5 have merged (`routes_state.go` has stage 3's 409 for a stale layout, `staleLayout: true`; this PR's for `paper` sits beside it).
- **`data/alerts.json` and `alert-log.json` keep their format** (decision 5): `TestOldAlertsReadAsBefore` loads today's fixture files and writes them back byte for byte when nothing fired.
- **`backtest` doesn't change;** its parity test with `web/lib/backtest.js` passes untouched.
- **The engine is the only writer of `paper`.** Its writes are one `state.Store.Patch` of `paper` per fill or order change, origin `"paper"`: `Patch` writes the file before it returns and changes nothing when that fails, which `Update` can't say.
- **Write before acting** (overview decision 7a). An alert's new state is in `alerts.json` before its log entry, and both before its webhook, event or notification; a webhook is sent at most once. A fill is applied to a copy, written, and only then swapped into memory and announced.
- **Today's browser version keeps working:** it lists, adds, patches and removes alerts as now; after the patch it places, modifies and cancels paper orders through `/api/paper/*` and draws the account from the state it receives; its replay account (`replayPaper`) stays client-side until PR 9 replaces that tab in the new interface.
- **One engine a process.** `server.New` makes the alert manager's hub subscriptions and the paper engine, in the desktop app and the headless server alike. The desktop's shells, one per tab, and every page are its clients; none of them checks an alert or fills a live order. A replay on a chart changes nothing here: alerts and the live account go by the market, not by the replayed moment.
- A fill records the price's freshness; a fill on delayed data says "delayed" in its history entry (data design).

## Review Focus

- **A crash, a restart or a gap** (overview, 1). Task T21 `TestAFireIsSavedBeforeItsWebhook`, `TestACrashAfterAFireDoesntFireAgain`, `TestShutdownMidFire`, `TestARestartChecksTheBarsMissedWhileDown`, `TestAGapIsCheckedOnce`; T24 `TestAFailedWriteDoesntFill`, `TestARestartResubscribesOpenOrders`, `TestNoFillAtAStalePriceAfterAGap`.
- **A retried order** (a timed-out request sent again). Task T24 `TestARetriedPlaceIsOneOrder`.
- **A stale browser** (overview, 2). Task T24 `TestAnUnpatchedBrowsersPaperWriteIsRefused`, `TestAMixedPatchKeepsItsOtherKeys`, T22 `TestAPatchKeepsTheFiredCount`.
- **A section in a watchlist alert's list** (`###TECH`). Expected: skipped, never subscribed or fetched. Task T21 `TestAWatchlistAlertSkipsSections`.
- **A watchlist alert whose list changes.** Expected: a symbol added is subscribed at the next state change; one removed is dropped; "Only once" stays once per symbol. Task T21 `TestAWatchlistEditMovesTheSubscriptions`.
- **An alert on a drawing that the user moves.** Expected: the condition follows the drawing's saved points at the next check. Task T22 `TestAnAlertOnADrawingFollowsIt`.
- **A bracket whose stop and target are both crossed by one bar of a gap.** Expected: the one the price reached first by the bar's path (open, then the nearer extreme), as TradingView's paper path; the other cancelled. Task T23 `TestABarThroughBothBracketsFillsTheNearer`.

---

### Task T21: Alerts checked as prices arrive

**Files:**
- Create: `internal/alerts/stream.go`, `stream_test.go`, `window.go`, `window_test.go`, `persist_test.go`, `bench_test.go`, `internal/state/symbols.go`, `symbols_test.go`
- Modify: `internal/alerts/alerts.go` (`evaluateOnce` split into a per-symbol `checkSymbol`; `fire` writes before it sends; the watchlists, which `evaluateOnce` reads from the raw `watchlists` through `m.watchlists()`, through `state.Symbols`), `internal/server/routes_alerts.go` (`m.UseHub(s.hub)` instead of `m.Start`), `internal/server/server.go` (`Stop`: the alert manager, then the paper engine, then the hub, then the state), `internal/barstore/fill.go` (its watchlists through `state.Symbols`)

**Interfaces:**
- Consumes: `hub.Subscribe` (a `hub.Sub`'s `Provider` is the one the window's load came from), `providers.PriorityAlerts` (the window's loads carry it with `WithPriority`), the bar store through `providers.GetCandles`, `state.Store.Subscribe` (a change whose keys have `watchlists` moves a watchlist alert's subscriptions).
- Produces:

```go
// UseHub subscribes every active alert's symbols and interval to h and checks a symbol's alerts on each
// update for it. Adding, changing, pausing or removing an alert, or a watchlist edit, moves the
// subscriptions. The app uses it instead of Start; Start and POST /api/alerts/check stay (public API, docs/api.md).
func (m *Manager) UseHub(h *hub.Hub)
// window is the last 400 bars of one symbol and interval, fetched once at subscribe, after a Gap and at the
// engine's start, and advanced from each update, so an update asks nothing upstream.
type window struct{ /* bars, ver */ }
func (w *window) apply(u hub.Update) (bars []series.Candle, reload bool)
// checkSymbol checks the alerts of one symbol and interval on the bars after each alert's checkedTo (or
// the last bar alone when it has none), the last of them possibly forming.
func (m *Manager) checkSymbol(symbol, tf string, bars []series.Candle, fresh series.Freshness) error
// package state
// Symbols is a watchlist's symbols without its ### sections.
func Symbols(list []string) []string
```

An alert gets `checkedTo` (the time of the last closed bar it was checked on) and, for a watchlist alert, `checkedToBySymbol`; both are written with the alert. A check covers the closed bars after `checkedTo` and the forming bar; a crossing on one of them fires once, on that bar, and the first update after the engine starts counts as a gap, so the bars that closed while it was down are checked. On a fire, still holding `m.mu`: (1) the alert's new state goes to `alerts.json` (`writeList`'s temp file and rename), (2) the event goes to `alert-log.json` with `"webhook": "pending"` when it has one, (3) the lock is released and the webhook, the hub event and `OnFire`'s listeners run; the webhook's outcome replaces `pending` in one more log write. At start, every `pending` becomes `"not sent: TradeCraft stopped before sending it"` (our words) and nothing is resent. `alerts.json` is written only when a check changed an alert. Fired events carry the update's freshness.

- [ ] **Step 1: Write the failing tests** (a fake hub that the test feeds): `TestAnUpdateChecksItsSymbol` (an alert on BTCUSDT crossing 100,000 fires on the update that crosses, within the same call); `TestAnUpdateChecksOnlyItsSymbol` (alerts on 500 symbols: one update checks one group, counted); `TestPausingUnsubscribes`; `TestAWatchlistEditMovesTheSubscriptions`; `TestAGapIsCheckedOnce` (a crossing inside a gap fires once with that bar's time; the next update doesn't fire again); `TestAFireIsSavedBeforeItsWebhook` (the webhook stub reads `alerts.json` and finds the new `lastBar`, `checkedTo` and, for Only Once, `active: false`); `TestACrashAfterAFireDoesntFireAgain` (the files as they were when the webhook was called, loaded into a new manager, the same update: no second fire); `TestShutdownMidFire` (Stop during the webhook: the alert's state and log entry written; the entry `pending`, and "not sent…" after the next start, never resent); `TestARestartChecksTheBarsMissedWhileDown` (`checkedTo` an hour back, a crossing 30 minutes back: it fires once at start); `TestUpdatesAskNothingUpstream` (100 updates after the subscribe: the candles fake called once); `TestNothingIsWrittenWhenNothingChanged`; `TestAWatchlistAlertSkipsSections`; `TestSymbolsSkipsSections`; `TestOncePerBarCloseWaitsForTheClose`; `TestFiredEventsCarryFreshness`; `TestTheCheckRouteStillWorks` (`POST /api/alerts/check`); `BenchmarkAnUpdateChecksOneSymbol` (2,000 alerts on 500 symbols: at most 2 ms p99 for one update, recorded).
- [ ] **Step 2: Run** `go test ./internal/alerts/ ./internal/server/ -run 'AnUpdateChecks|PausingUnsub|WatchlistEdit|GapIsChecked|FireIsSaved|CrashAfterAFire|ShutdownMidFire|RestartChecks|AskNothingUpstream|NothingIsWritten|SkipsSections|OncePerBarClose|CarryFreshness|CheckRoute'`. Expected: FAIL.
- [ ] **Step 3: Implement.**
- [ ] **Step 4: Run** `go test -race ./internal/alerts/... ./internal/server/... ./internal/state/... ./internal/barstore/...` and the benchmark. Expected: PASS; the number in the commit message.
- [ ] **Step 5: Commit** `git commit -m "Alerts: checked as each price arrives, on a window per stream, written before anything is sent"`

---

### Task T22: TradingView's conditions, triggers, expiry and notifications

**Files:**
- Create: `internal/alerts/ops.go`, `ops_test.go`, `financial.go`, `financial_test.go`, `notify.go`, `notify_test.go`, `testdata/alerts-today.json`, `testdata/alert-log-today.json`
- Modify: `internal/alerts/alerts.go` (`Validate`, `Add`, `Describe`, `fire`, `check`), `webhook.go` (plain text), `docs/api.md` (the alert's fields)

**Interfaces:**
- Consumes: `backtest.ResolveSeries`, `backtest.ConditionFn` for today's operators, `market.Source.MetricSeries` for valuation metrics and `market.Source.Calendar`'s earnings rows for EPS and revenue (through `UseMarket`).
- Produces:

```go
var ChannelOps = []string{"enteringChannel", "exitingChannel", "insideChannel", "outsideChannel"} // right and right2 bound it
var MovingOps = []string{"movingUp", "movingDown", "movingUpPct", "movingDownPct"}             // by right within bars
const TriggerOncePerMinute = "oncePerMinute" // also TradingView's Every Time for a price alert
// IntervalDependent is false for a price alert: one condition, the symbol's price (close) against a number,
// no indicator, drawing, compare or financial operand. Such an alert offers Only Once and Every Time.
func IntervalDependent(a *backtest.Object) bool
func (m *Manager) UseMarket(s market.Source)
```

An alert gains, beside today's fields: `name` (string), `expires` (ISO time or null for open-ended), `notify` (`{app: true, toast: true, sound: "<id>", soundSecs: 2, webhook: "", plainText: false}`; today's top-level `webhook` stays and is read as `notify.webhook` when that is empty), `editedAt` (ISO time, set on Add and on any PATCH that changes the alert), `active` false with `stopReason` `"expired"`, `"triggered"` or `"stale"`; a condition gains `right2` (a channel's other bound) and `bars` (moving's window). `Validate` refuses `oncePerBar` and `oncePerBarClose` on a price alert (overview decision 7) and more than five conditions, as today. A PATCH of `active: true` on an expired alert clears `stopReason`; if `expires` is still past, the next check stops it again with one log line saying it had expired (our words). `Validate` refuses open-ended expiry (`expires` null) on a watchlist alert (from TradingView's help pages, section 34.1). At a check and at start, an active alert whose `createdAt` is over a year old and whose `lastFiredAt` and `editedAt` are both over a year old (an absent `lastFiredAt` or `editedAt` counts as its `createdAt`) is turned off: `active` false, `stopReason` `"stale"`, one log line in our words (from TradingView's help pages, section 34.2). A financial operand may be `{"financial": "<metric id>", "period": "FQ"|"FY"|"TTM"}` only for the eleven valuation metrics of overview decision 22, and only on a stock (from TradingView's help pages, section 34.3): `Validate` refuses any other metric (a statement line, EPS, revenue and the rest) and a non-stock symbol, in our words saying why. A permitted one is resolved on the metric's value stepped onto the bars by report date, and acts on that value, not a price-line crossing; a symbol without the metric is an error on the alert (`error`), as an unknown indicator is today. EPS and revenue are not financial operands: they carry their own condition (`figure` `"eps"` or `"revenue"`, one of Published, Beats estimates by N %, Misses estimates by N %, Greater than a value, Less than a value) and their own expiry (`expires` `"nextReport"` or null for open-ended, never) (from TradingView's help pages, section 34.3). The published actual and the estimate it is checked against are the calendar earnings row's (`market.CalendarRow`'s `EPSActual`/`EPSEstimate` or `RevenueActual`/`RevenueEstimate`, through `market.Source.Calendar`), not a metric or a metric series. It fires on the published figure: Published always, Beats/Misses when the actual differs from the estimate by at least N % in that direction (P: section 34.3 names Beats and Misses by N %, not whether N % is a floor), Greater/Less than against the value. A Next report expiry turns it off after that report's check, with a log line in our words. `Validate` refuses an EPS/revenue condition in a multi-condition or a watchlist alert, and on a symbol not listed on NYSE, NASDAQ or AMEX (from TradingView's help pages, section 34.3). An id such as `US:AAPL` doesn't say the exchange, so that rule reads `market.Source.Details`' `Exchange`, and a symbol whose exchange can't be had is refused with the reason. An operand may name a compare symbol's price (`{"symbol": "US:MSFT", "field": "close"}`; a chart's compares are in its pane's `compare`), its bars subscribed beside the alert's own.

An operand on a drawing is today `{"line": {t1, p1, t2, p2, extend}}`, the points as they were when the alert was made (`backtest.LinePrice`). It gains `"drawing": "<id>"` beside `line`: at a check the id is looked up in the state, in the global `drawings` of the symbol, then in every layout's own `drawings` and its panes' `drawings` (stage 3 keeps a drawing in one of the three), and `line` is made anew from its points. The saved copy of a layout counts, not its draft, so with autosave off an alert follows a moved drawing once the layout is saved (P). A drawing that is gone stops nothing: the alert goes on with the last `line` it had, which is what an alert without `drawing` does (P until TM2).

- [ ] **Step 1: Write the failing tests:** `TestOldAlertsReadAsBefore`; `TestEnteringChannel` (close moves from above 110 into 100 to 110: fires; inside to inside: doesn't); `TestExitingChannel`; `TestInsideAndOutsideChannel`; `TestMovingUpByAValueWithinBars` (close 100 to 106 within 3 bars, `right` 5: fires); `TestMovingDownPct`; `TestOncePerMinute` (two crossings 30 s apart: one fire; one 61 s later: a second); `TestAnExpiredAlertStops` (`active` false, `stopReason` "expired", a log entry saying so, no fire after); `TestRestartingAnExpiredAlert` (PATCH `active: true` with `expires` past: `stopReason` cleared, then stopped again at the next check with one log line; with `expires` moved on: it runs); `TestPriceAlertsTakeTwoTriggers` (Only Once and `oncePerMinute` accepted, `oncePerBar` refused with TradingView's reason in our words; an indicator alert takes all four); `TestUpToFiveConditionsAllMustHold` (`match` all; a sixth refused; a saved `match: "any"` still evaluates as any); `TestOpenEndedNeverExpires` (a recently made non-watchlist alert with `expires` null: no expiry stop); `TestAWatchlistAlertCannotBeOpenEnded` (`expires` null on a watchlist alert refused, a date accepted, from TradingView's help pages, section 34.1); `TestAStaleAlertIsTurnedOff` (`createdAt` 13 months ago, never fired or edited: `active` false, `stopReason` `"stale"`, a log line; fired or edited 6 months ago: stays on; restarted by a PATCH, which sets `editedAt`: runs, from TradingView's help pages, section 34.2); `TestAValuationMetricOperand` (P/E crossing 20 on a recorded metric series fires at the report that crosses, on the metric's value); `TestAFinancialOperandRefusesOtherMetrics` (total revenue and EPS as `{"financial": …}` refused, a valuation metric on a non-stock symbol refused, from TradingView's help pages, section 34.3); `TestAnEarningsAlert` (on calendar earnings rows: EPS Beats estimates by 5 % fires on an actual 6 % above the estimate and not on one 4 % above; Misses by N %, Published, Greater than and Less than likewise, on EPS and on Revenue; `nextReport` stops it after that report, null never does; in a multi-condition, on a watchlist alert and off NYSE, NASDAQ and AMEX refused, from TradingView's help pages, section 34.3); `TestACompareSymbolOperand` (AAPL crossing MSFT's close); `TestAnAlertOnADrawingFollowsIt` (the `line` operand made from the saved drawing by its id after a move, for a drawing kept globally, in its layout and with its chart; an unsaved draft's move changes nothing; a removed drawing leaves the last line); `TestPlainTextWebhook` (the body is the message alone with `Content-Type: text/plain`); `TestNotifyWebhookAndTheOldField`; `TestAPatchKeepsTheFiredCount` (a PATCH of `name` keeps `fired` and `lastFiredAt`); `TestDescribeUsesTradingViewsWords` ("BTCUSDT 1h: close Crossing Up 100000", P until TM2).
- [ ] **Step 2: Run** `go test ./internal/alerts/ -run 'OldAlerts|Channel|Moving|OncePerMinute|Expired|RestartingAnExpired|TakeTwoTriggers|UpToFive|OpenEnded|WatchlistAlertCannot|StaleAlert|ValuationMetric|FinancialOperandRefuses|EarningsAlert|CompareSymbol|OnADrawing|PlainText|NotifyWebhook|PatchKeeps|Describe'`. Expected: FAIL.
- [ ] **Step 3: Implement,** and the fields in `docs/api.md`.
- [ ] **Step 4: Run** `go test ./internal/alerts/... ./internal/backtest/... ./internal/server/...`. Expected: PASS; `backtest`'s parity test unchanged.
- [ ] **Step 5: Commit** `git commit -m "Alerts: TradingView's channel and moving operators, once per minute, expiry, notify options and financial operands"`

---

### Task T23: `internal/paper`, the account

**Files:**
- Create: `internal/paper/paper.go`, `paper_test.go`, `orders.go`, `orders_test.go`, `brackets.go`, `brackets_test.go`, `testdata/browser-account.json`
- Modify: `build/wasm-imports.sh` (allow `internal/paper`)

**Interfaces:**
- Produces:

```go
type Side string      // "buy", "sell"
type OrderType string // Market, Limit, Stop, StopLimit
type Bracket struct{ TakeProfit, StopLoss *float64 } // prices
type Order struct {
	ID, Symbol string; Side Side; Type OrderType; Qty float64
	Price, StopPrice *float64 // Limit: Price; Stop: StopPrice; StopLimit: both
	Bracket Bracket; Parent, OCO, Note string; Placed int64
	CID string // the client's id for this order: a second Place with the same CID is the first order
	Extra map[string]json.RawMessage // today's fields this model doesn't know
}
type Position struct{ Qty, Avg float64; Extra map[string]json.RawMessage }
type Execution struct {
	Time int64; Symbol string; Side Side; Qty, Price, Fee, Realized float64; Note string
	Fresh series.Freshness // "delayed" in the history when Fresh is
	AfterGap bool
}
type Commission struct{ Kind string /* "", "percent", "fixed", "perContract" */; Value float64 } // TradingView's Commission Settings, off by default (P until TM2)
type Account struct {
	Initial, Cash, FeePct float64
	Commission *Commission // set: it replaces FeePct; nil: FeePct as today's browser kept it
	Positions map[string]Position; Orders []Order; History []Execution
	Extra map[string]json.RawMessage
}
var ErrRejected = errors.New("order rejected")
func Fresh(initial float64) *Account // 100,000 and TradingView's paper commission (P: 0)
func (a *Account) Place(o Order, last float64, at int64, f series.Freshness) ([]Execution, error)
func (a *Account) Modify(id string, o Order) error
func (a *Account) Cancel(id string) error
func (a *Account) ClosePosition(symbol string, qty float64, last float64, at int64, f series.Freshness) ([]Execution, error)
func (a *Account) Reverse(symbol string, last float64, at int64, f series.Freshness) ([]Execution, error)
// OnPrice fills what px triggers for symbol, in the order a price path meets them, and returns the fills.
func (a *Account) OnPrice(symbol string, px float64, at int64, f series.Freshness) []Execution
// OnBar is OnPrice along a bar's path (open, the nearer extreme, the farther, close), for gaps and replay.
func (a *Account) OnBar(symbol string, b series.Candle, f series.Freshness) []Execution
// OnForming fills from the change in the forming bar since prev: a new high above prev.High or a new low
// below prev.Low is a price the market reached, so a wick between two updates fills a limit or a stop;
// then the close, as OnPrice.
func (a *Account) OnForming(symbol string, prev, now series.Candle, f series.Freshness) []Execution
func (a *Account) Clone() *Account
func (a *Account) Equity(price func(symbol string) (float64, bool)) float64
func (a *Account) SyncBrackets(symbol string) // today's paper.js rule
func (a *Account) Reset(initial float64)
```

Its JSON is today's `paper` key's: `{initial, cash, feePct, positions: {sym: {qty, avg}}, orders: [...], history: [...]}` with every field today's browser writes kept, `history` capped at 500 as today.

- [ ] **Step 1: Write the failing tests:** `TestTheBrowsersAccountRoundTrips` (`testdata/browser-account.json` read and written semantically equal); `TestFillIsTodaysFill` (the cases of `panels.js`' `fill`: opening, adding, reducing, flipping, closing, fees, realized P&L, the history entry); `TestLimitAndStopTrigger` (today's `checkOrders` rules); `TestStopLimitBecomesALimit`; `TestBracketsComeWithTheParentsFill`; `TestOCOCancelsTheOther`; `TestSyncBracketsIsPaperJs` (the rules in `web/js/paper.js`' comment and code, written as cases here, as no `web/test` file tests `syncBrackets`: scaling out shrinks the stop and target to what is left, closing the position removes them, an exit whose parent is still working is left alone); `TestAWickFillsALimit` (prev high 100, now high 101.5 and close 100.2: a sell limit at 101 fills at 101); `TestACIDIsOneOrder` (two `Place` with one `CID`: one order, the second answer the first's); `TestCommissionKinds` (percent, fixed, per contract; none set: `FeePct`); `TestABarThroughBothBracketsFillsTheNearer`; `TestRejectedWithoutEnoughCash` (P: TradingView's paper rejects an order over the buying power at 1:1); `TestADelayedFillSaysSo`; `TestEquity`; `TestResetKeepsTheFeePctOfAnOldAccount`.
- [ ] **Step 2: Run** `go test ./internal/paper/`. Expected: FAIL.
- [ ] **Step 3: Implement.**
- [ ] **Step 4: Run** `go test ./internal/paper/...`, `GOOS=js GOARCH=wasm go build ./internal/paper/` and `build/wasm-imports.sh`. Expected: PASS.
- [ ] **Step 5: Commit** `git commit -m "Paper: the account, orders, brackets and fills in Go, as the browser's and TradingView's"`

---

### Task T24: The paper engine, its routes, and today's browser on them

**Files:**
- Create: `internal/paper/engine/engine.go`, `engine_test.go`, `internal/server/routes_paper.go`, `routes_paper_test.go`, `web/test/paper.test.mjs`
- Modify: `internal/server/routes_state.go` (a PATCH or PUT that carries `paper` with other keys: the others applied, `paper` dropped, `"ignored": ["paper"]` in the answer; `paper` alone: 409 with `{"error": …, "paper": true}`; a `paper` whose bytes equal the stored one passes), `web/js/panels.js` (orders go to `/api/paper/*` with a `cid` made once per order and kept across retries; `fill` and `checkOrders` removed for the live account), `web/js/api.js` and `persist.js` (a 409's `paper` reaches `onError` beside `staleLayout`, and the key isn't sent again), `web/js/app.js` (a `state` event listener, which today's browser doesn't have, takes `paper` through `GET /api/state?keys=paper` and calls `saver.assume("paper", …)` so the saver never sends it back), `docs/api.md`

**Interfaces:**
- Consumes: `paper.Account`, `hub.Subscribe` at `PriorityLive`, `state.Store.Patch`, the event stream's `Broadcast` (`server.Events`, PR 3).
- Produces:

```go
type Engine struct{ /* store, hub, account, subs */ }
func New(st *state.Store, h *hub.Hub, now func() time.Time) *Engine
func (e *Engine) Account() paper.Account
func (e *Engine) Place(o paper.Order) (paper.Account, error)
func (e *Engine) Modify(id string, o paper.Order) (paper.Account, error)
func (e *Engine) Cancel(id string) (paper.Account, error)
func (e *Engine) Close(symbol string, qty float64) (paper.Account, error)
func (e *Engine) Reverse(symbol string) (paper.Account, error)
func (e *Engine) Reset(initial float64) (paper.Account, error)
func (e *Engine) Stop()
```

Routes: `GET /api/paper`; `POST /api/paper/orders`; `PATCH /api/paper/orders/{id}`; `DELETE /api/paper/orders/{id}`; `POST /api/paper/positions/{symbol}/close` (`{qty}`, 0 all); `POST /api/paper/positions/{symbol}/reverse`; `POST /api/paper/reset` (`{initial}`); each answers the account. An event `paper` carries each execution for toasts. A market order fills at the hub's last price for the symbol, asked for at once if none is held. Every change runs on a `Clone` of the account: written with `Store.Patch("paper", {"paper": …})`, then swapped into memory, then announced; a failed write leaves the account and the order as they were and answers the error. At start the engine reads `paper`, subscribes every working order's and position's symbol, and treats the first update of each as a gap (the bar's path since the account's last write). Each hub update goes through `OnForming` with the forming bar the engine last saw.

- [ ] **Step 1: Write the failing tests:** `TestAMarketOrderFillsAtTheLastPrice`; `TestAFailedWriteDoesntFill` (the store's write fails, so `Patch` returns the error: no execution announced, the order still working, the account in memory unchanged); `TestARetriedPlaceIsOneOrder` (two POSTs with one `cid`: one order, both answers the same); `TestARestartResubscribesOpenOrders` (a new engine on the saved state subscribes the working orders' symbols and fills one the market crossed while it was down, by the bars' path); `TestAWickBetweenUpdatesFills`; `TestAMixedPatchKeepsItsOtherKeys` (a PATCH of `watchlists` and `paper`: `watchlists` applied, `paper` unchanged, `ignored` in the answer); `TestAnUnchangedPaperPasses`; `TestALimitFillsWithEveryWindowClosed` (no client connected; the hub's update crosses: `paper` in `state.json` has the fill); `TestOneUpdatePerFill`; `TestOrdersSubscribeTheirSymbols` (and a cancelled last order unsubscribes); `TestNoFillAtAStalePriceAfterAGap` (an update with `Gap`: the bar's path from the reloaded bars decides, the execution has `AfterGap`); `TestAnUnpatchedBrowsersPaperWriteIsRefused` (409; `state.json`'s `paper` unchanged); `TestOtherKeysStillPatch` (the same PATCH without `paper` applies); `TestThePaperEventCarriesTheExecution`; node: `the browser doesn't echo the server's paper` (a state event with a new `paper`: no PATCH carries it), `a retried order keeps its cid`, `the browser places an order through the route`, `the browser draws the account from the state`, `the browser no longer fills on a price`, `a 409 on paper shows "Paper trading moved to the app. Reload this page."` (our words).
- [ ] **Step 2: Run** `go test ./internal/paper/engine/ ./internal/server/ -run 'MarketOrder|FailedWrite|RetriedPlace|RestartResubscribes|WickBetween|MixedPatch|UnchangedPaper|EveryWindowClosed|OneUpdatePerFill|SubscribeTheirSymbols|StalePrice|Unpatched|OtherKeysStill|PaperEvent'` and `node --test web/test/paper.test.mjs`. Expected: FAIL.
- [ ] **Step 3: Implement,** and the routes in `docs/api.md`.
- [ ] **Step 4: Run** `go test -race ./internal/paper/... ./internal/server/...` and `node --test web/test/`. Expected: PASS.
- [ ] **Step 5: Check** by hand on a temp `-home`: today's browser version at `/` places a limit order on BINANCE:BTCUSDT just above the price, the tab is closed, the price crosses, the tab is opened again: the fill is there.
- [ ] **Step 6: Commit** `git commit -m "Paper: the server fills orders as prices arrive; today's browser places them through its routes"`

---

### Task T24a: The README

**Files:**
- Modify: `README.md` ("What's in it": Alerts and Paper trading rows; the alerts section)

- [ ] **Step 1: Write** that alerts are checked as prices arrive on the machine running TradeCraft (and the Raspberry Pi note the parity design gives), the new conditions, triggers and expiry, alerts on financial figures and compare symbols, plain-text webhooks, that a webhook is sent at most once and a crash between an alert firing and its webhook loses that webhook, which the log then says; that paper orders fill on that machine with every window closed and fills on delayed data say so.
- [ ] **Step 2: Check** the alerts and paper examples in `docs/api.md` with `curl` on a temp `-home`.
- [ ] **Step 3: Commit** `git commit -m "README: alerts as prices arrive, and paper orders filled by the app"`

## Self-review notes

- **Checked in the code:** `alerts.Manager`'s `check` (the `lastBar` and `lastBars` rules), `fire`, `Describe`, `opWords`, `Validate` (five conditions, `match`, the webhook pattern); `backtest.ResolveSeries` and `ConditionFn`; `web/js/panels.js`' `fill`, `checkOrders`, `freshAccount` (100,000 and `feePct` 0.05), `app.priceListeners`; `web/js/paper.js`' `syncBrackets`; `state.Store`'s `Update`, `Patch` and `Flush`; `routes_state.go`'s `PatchFromIf` and its two 409s; `api.js`' and `persist.js`' `staleLayout`.
- **After the review (2026-12-09):** `cli.Local` never evaluates alerts (`internal/cli/backend.go`), so `Start` and `/api/alerts/check` stay as public API, not for the CLI; no `web/test` file tests `syncBrackets`, so its cases are written from `paper.js`.
- The engine fills the live account only; `replayPaper` is the shell's (PR 9) and today's browser keeps its own replay account in the page until stage 6.
