# Stage 3, PR 1: History Before the Loaded Bars Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Let replay and compare ask for bars that end at a given time, from every source that can give them, on the desktop, through the server and in the page.

**Architecture:** Each source function that takes an end time gets an `end` argument (0 is now, as today). `providers.CandlesBefore` resolves a symbol as `GetCandles` does and calls the sources that can; the others answer `ErrNoHistory`, which callers take as "only what a load brings". The server's `/api/candles` takes `end=`. `shell.Data` gains `CandlesBefore`, filled by direct calls on the desktop and by the server in the page. A small fetcher in the shell, `olderBars`, asks for pages of older bars on a goroutine; replay (PR 7) and compare (PR 8) use it.

**Tech Stack:** Go 1.27.1; `internal/providers`, `internal/server`, `internal/webclient`, `internal/desktop/loader`.

**Spec:** overview, decision 6 and "Where history comes from"; parity design, "Limited by data"; data strategy (free public sources and free-tier keys); `docs/api.md` (`/api/candles`); stage 1c's `internal/webclient/data.go`.

## Global Constraints

The overview's apply. For this PR:

- Branch `app/stage-3-1-history`, cut from `main` once stage 1c has merged. The one file it shares with stage 2 is `shell/shell_test.go`, where `fakeData` lives and which stage 2's toolbar PR also changes.
- `GetCandles` with no end behaves byte for byte as before: the existing provider tests pass unchanged, and a request without `end=` is the same request to the source.
- Keys only ever travel in headers, to their own provider (`feeds.go`'s rule).
- Tests use recorded responses (`httptest.Server` and the providers' existing test hooks); no network.

## Review Focus

- **An end inside a gap or before the listing.** An end on a weekend for a stock, an end before BTCUSDT's first bar, an end in the future. Expected: bars before the end, as many as there are, `Reached` true when the source ran out; no error for "nothing there" but an empty chart with `Reached`. Task L1 `TestBeforeTheFirstBarIsEmptyAndReached`, `TestAnEndInTheFutureIsNow`.
- **A page that overlaps the last.** Two calls whose ends are one bar apart. Expected: the caller gets bars strictly before each end, so pages join without a repeat. Task L4 `TestPagesJoinWithoutARepeat`.

---

### Task L1: `providers.CandlesBefore`

**Files:**
- Create: `internal/providers/history.go`, `history_test.go`, `docs/data-sources.md` (a section "History before the loaded bars")
- Modify: `internal/providers/crypto.go` (`binanceCandles`, `bybitCandles`, `coinbaseCandles` take `end int64`), `yahoo.go` (`yahooCandles`), `feeds.go` (`alpacaCandles`, `polygonCandles`, `oandaCandles`), `candles.go` (`loadCandles` and `spreadCandles` pass `end`; the cache key has it)

**Interfaces:**
- Consumes: `resolve` and the source order of `loadCandles`; `cached`, `ttlFor`; `series.Chart.Reached`.
- Produces:

```go
// ErrNoHistory is CandlesBefore's answer for a symbol whose sources can't give bars before a time.
var ErrNoHistory = errors.New("this data source can't give older bars")

// CandlesBefore is up to limit bars of rawSymbol on tf that opened before end (UTC seconds), the latest
// last, from the first source in loadCandles' order that takes an end time. end <= 0 or after now is now.
// A spread asks both sides with the same end. Reached is true when the source ran out before limit.
func CandlesBefore(ctx context.Context, rawSymbol, tf string, end int64, limit int) (series.Chart, error)
```

Per source: Binance spot and futures `endTime` in ms, `end − 1` (the parameter is inclusive); Bybit `end` in ms; Coinbase `end` in ISO time, with `start` 300 bars before; Yahoo `period1` and `period2`, only for intervals and depths Yahoo keeps (the depth table), else `ErrNoHistory`; Alpaca `end` RFC 3339; Polygon the `to` date of its range; OANDA `to`. Kraken, BloFin, Nasdaq, Deriv and CSV imports: `ErrNoHistory`. The fixture provider slices its bars.

- [ ] **Step 1: Check each depth** in the overview's table against each source's documentation and one recorded response, and write the table into `docs/data-sources.md` with the date. A depth that differs changes the overview's table in this commit.
- [ ] **Step 2: Write the failing tests,** each source against an `httptest.Server` with recorded pages: `TestBinanceBefore` (the request has `endTime=end·1000−1`; the bars all open before end; two pages joined for 1,500 bars); `TestBinanceFuturesBefore`; `TestBybitBefore`; `TestCoinbaseBefore` (`start` and `end` 300 bars apart; a window without trades is skipped, as `coinbaseCandles` does today); `TestYahooBeforeOnDays`; `TestYahooBeforeOnMinutesPastItsDepth` (`ErrNoHistory`); `TestAlpacaBeforeSendsTheKeyInAHeader`; `TestPolygonBefore`; `TestOandaBefore`; `TestKrakenHasNoHistory`; `TestBeforeTheFirstBarIsEmptyAndReached`; `TestAnEndInTheFutureIsNow`; `TestASpreadBefore` (both sides end at end; the joined bars are the times both have); `TestFixtureBefore`; `TestNoEndIsTheSameRequest` (with `end` 0 every source's request URL is the one it sent before this task, compared with a recorded list).
- [ ] **Step 3: Run** `go test ./internal/providers/ -run 'Before|NoHistory|NoEnd'`. Expected: FAIL.
- [ ] **Step 4: Implement.**
- [ ] **Step 5: Run** `go test ./internal/providers/...` and `go test -race ./internal/providers/...`. Expected: PASS.
- [ ] **Step 6: Commit** `git commit -m "Providers: bars before a time from every source that takes an end"`

---

### Task L2: `end=` on `/api/candles`

**Files:**
- Modify: `internal/server/routes_market.go`, `routes_market_test.go`, `docs/api.md`

**Interfaces:**
- Consumes: `providers.CandlesBefore`, `ErrNoHistory`, `lastQuery`, `providers.ParseLimit`.
- Produces: `GET /api/candles?symbol=&tf=&limit=&end=<unix seconds>`; with `end` it answers `CandlesBefore`'s chart; `ErrNoHistory` is a 422 with `{"error": "...", "noHistory": true}`. Without `end`, as before.

- [ ] **Step 1: Write the failing tests:** `TestCandlesWithEnd` (the fixture provider: the bars end before `end`); `TestCandlesWithoutEndIsUnchanged`; `TestNoHistoryIs422` (and the body's `noHistory`); `TestABadEndIsA400` (`end=abc`, `end=1e30`).
- [ ] **Step 2: Run** `go test ./internal/server/ -run 'CandlesWith|NoHistoryIs|BadEnd'`. Expected: FAIL.
- [ ] **Step 3: Implement,** and add `end` to `docs/api.md`'s `/api/candles` row with the 422.
- [ ] **Step 4: Run** `go test ./internal/server/...`. Expected: PASS.
- [ ] **Step 5: Commit** `git commit -m "Server: /api/candles takes end= for bars before a time"`

---

### Task L3: `Data.CandlesBefore` on the desktop and in the page

**Files:**
- Modify: `internal/desktop/shell/data.go` (the interface), `cmd/tradecraft-desktop/data.go` (`providerData`), `internal/webclient/data.go`, `data_test.go`, the shell's test fake (`fakeData` in `shell_test.go` or where stage 2 left it), `cmd/tradecraft-desktop/measured.go`'s data if it implements `Data`

**Interfaces:**
- Consumes: `providers.CandlesBefore` (desktop), `GET /api/candles?end=` (page).
- Produces:

```go
// Data gains:
// CandlesBefore is up to limit bars of symbol on tf that opened before end, the latest last.
// ErrNoHistory when its sources can't give them.
CandlesBefore(ctx context.Context, symbol, tf string, end int64, limit int) (series.Chart, error)

// package shell
var ErrNoHistory = errors.New("this data source can't give older bars") // what both surfaces return
```

The page maps the server's 422 with `noHistory` to `shell.ErrNoHistory`; the desktop maps `providers.ErrNoHistory` to it. `fakeData` keeps its bars by symbol and slices them, and counts the calls.

- [ ] **Step 1: Write the failing tests:** `webclient`: `TestCandlesBeforeAsksWithEnd` (the request's query), `TestNoHistoryFromTheServer`; `cmd/tradecraft-desktop`: `TestProviderDataBefore` (the fixture symbol); `shell`: `TestFakeDataBefore`.
- [ ] **Step 2: Run** `go test ./internal/webclient/ ./cmd/tradecraft-desktop/ ./internal/desktop/shell/ -run 'Before|NoHistory'`. Expected: FAIL.
- [ ] **Step 3: Implement.**
- [ ] **Step 4: Run** `go test ./internal/webclient/... ./cmd/tradecraft-desktop/... ./internal/desktop/shell/...`, `GOOS=js GOARCH=wasm go build ./internal/desktop/... ./cmd/tradecraft-web/` and `build/wasm-imports.sh`. Expected: PASS, the script silent.
- [ ] **Step 5: Commit** `git commit -m "Data: CandlesBefore on the desktop and in the page"`

---

### Task L4: `olderBars`, a fetcher of older pages

**Files:**
- Create: `internal/desktop/shell/olderbars.go`, `olderbars_test.go`

**Interfaces:**
- Consumes: `Data.CandlesBefore`, `loader.Loader`.
- Produces:

```go
// olderBars fetches pages of bars before a time on its own goroutine, one at a time. Replay (PR 7) and
// compare (PR 8) hold one each per chart.
type olderBars struct{ /* loader, the symbol and tf it is for, done */ }

// ask starts fetching up to n bars of symbol on tf before end, unless the same is in flight. A new ask
// for another symbol or tf drops the one in flight.
func (o *olderBars) ask(d Data, symbol, tf string, end int64, n int)
// take is the page that arrived since the last call: its bars, whether the source has nothing older
// (Reached or ErrNoHistory), and its error. ok is false when nothing arrived.
func (o *olderBars) take() (bars []series.Candle, exhausted bool, err error, ok bool)
func (o *olderBars) stop()
// join puts older before have without a repeat: a bar of older whose time is have[0]'s or later is dropped.
func joinOlder(older, have []series.Candle) []series.Candle
```

- [ ] **Step 1: Write the failing tests:** `TestPagesJoinWithoutARepeat`; `TestAskForAnotherSymbolDropsTheFlight` (the first page never arrives); `TestNoHistoryIsExhausted`; `TestReachedIsExhausted`; `TestAnErrorArrivesOnce`; `TestStopEndsTheFlight` (no goroutine left, by `goleak`-style counting the shell's tests already use).
- [ ] **Step 2: Run** `go test ./internal/desktop/shell/ -run 'Pages|AskFor|Exhausted|ErrorArrives|StopEnds'`. Expected: FAIL.
- [ ] **Step 3: Implement.**
- [ ] **Step 4: Run** `go test -race ./internal/desktop/shell/ -run 'Pages|AskFor|Exhausted|ErrorArrives|StopEnds'`. Expected: PASS.
- [ ] **Step 5: Commit** `git commit -m "Shell: fetch pages of older bars for replay and compare"`

---

### Task L4a: The README

**Files:**
- Modify: `README.md` (the data sources' section; "Limits")

- [ ] **Step 1: Write** one sentence in the data sources' section that the app can fetch older bars from Binance, Bybit, Coinbase, Yahoo (to its depths) and the three key providers, with a link to `docs/data-sources.md`; "Limits" names the sources that can't.
- [ ] **Step 2: Check** `curl 'localhost:<port>/api/candles?symbol=BINANCE:BTCUSDT&tf=1h&limit=10&end=1600000000'` on a temp `-home` and `-port 0` returns ten bars before that time.
- [ ] **Step 3: Commit** `git commit -m "README: older bars for replay and compare, and where they come from"`

## Self-review notes

- **Checked in the code:** the source functions and their signatures (`binanceCandles(ctx, ticker, tf, limit, futures)`, `bybitCandles`, `coinbaseCandles`, `krakenCandles`, `blofinCandles`, `alpacaCandles(ctx, k, ticker, tf, limit)`, `polygonCandles`, `oandaCandles`, `nasdaqCandles`, `derivCandles`, `yahooCandles(ctx, symbol, tf, limit, fresh)`); `binanceCandles` already pages back with `endTime`; `loadCandles`'s `add` and `standIn`; `series.Chart.Reached`; stage 1c's `GET /api/candles` handler and `webclient.Client.Candles`.
- `olderBars` is a plain type with no `*Shell` field, so PR 5's slot refactor moves it into the slot without changing it.

---

## Added after the plan's review (2026-12-09)

L1 to L4a are being built as first written. This task changes what the review found wrong in them, as commits after theirs.

### Task L53: Polygon, Yahoo's minutes, the CSV imports, and the flight test

**Files:**
- Modify: `internal/providers/feeds.go` (`polygonCandles` takes no end), `internal/providers/yahoo.go` (1m before a time in 7-day windows), `internal/providers/history.go`, `history_test.go`, `internal/imports/imports.go` (`CSVCandlesBefore`), `imports_test.go`, `docs/data-sources.md`, `internal/desktop/shell/olderbars_test.go`

**Interfaces:**
- Consumes: L1's `CandlesBefore` and `ErrNoHistory`; `imports.CSVCandles`.
- Produces:

```go
// package imports
// CSVCandlesBefore is CSVCandles cut to the bars that opened before end, the last limit of them; Reached
// when the file has no more before them.
func CSVCandlesBefore(name, tf string, end int64, limit int) (series.Chart, error)
```

What changes, and why:

- **Polygon (Massive) answers `ErrNoHistory`.** The data design (`docs/superpowers/specs/2026-12-09-data-sources-design.md`, the providers table and "Source chains") has its free tier at end of day only, 5 calls a minute, and never serving an interactive load; paging a replay at 5 calls a minute would stall it. `CandlesBefore` skips Polygon and goes on to the next source in `loadCandles`' order, and answers `ErrNoHistory` when none is left. A paid Massive key that the data design makes interactive later takes this up again.
- **Yahoo's 1m is paged in 7-day windows.** The data design gives 7 to 8 days per 1m request and about 30 days reachable (not confirmed live). `CandlesBefore` on 1m asks `period1 = period2 − 7 days` and pages back until it has `limit` bars or 30 days; past them it answers what it has with `Reached`. 2m to 30m stay one request within 60 days.
- **The CSV imports are sliced locally,** as they are a file on disk; `CandlesBefore` calls `CSVCandlesBefore` for an imported symbol.
- **L4's `TestStopEndsTheFlight`** can't count goroutines with a helper "the shell's tests already use": none exists under `internal/` on any branch. It waits on the loader's `Done` channel with a timeout instead. If L4 added a helper of its own, this step keeps it and says so in the commit.

- [ ] **Step 1: Write the failing tests:** `TestPolygonHasNoHistory` (a Polygon key configured: `CandlesBefore` on a US stock goes to Alpaca when there is an Alpaca key, else `ErrNoHistory`; no request reaches Polygon's server); `TestYahooBeforeOnMinutesPagesByWeek` (an `httptest` Yahoo: 1m with 5,000 bars before `end` asks windows of 7 days, each `period2` the last one's `period1`); `TestYahooMinutesStopAtThirtyDays` (`Reached`); `TestCSVBefore` (an imported file: the bars before `end`, the last `limit`, `Reached` at its start); `TestStopEndsTheFlight` changed as above. The earlier `TestPolygonBefore` goes.
- [ ] **Step 2: Run** `go test ./internal/providers/ ./internal/imports/ ./internal/desktop/shell/ -run 'Polygon|YahooBeforeOnMinutes|YahooMinutes|CSVBefore|StopEnds'`. Expected: FAIL.
- [ ] **Step 3: Implement,** and correct `docs/data-sources.md`'s table: Polygon none, Yahoo 1m paged by week to about 30 days, the CSV imports the whole file.
- [ ] **Step 4: Run** `go test ./internal/providers/... ./internal/imports/... ./internal/desktop/shell/...`. Expected: PASS.
- [ ] **Step 5: Commit** `git commit -m "History: Polygon gives no older bars, Yahoo's minutes come a week at a time, CSV imports are sliced"`
