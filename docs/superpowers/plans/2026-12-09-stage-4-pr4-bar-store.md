# Stage 4, PR 4: The Bar Store Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Closed bars are kept on disk per source, symbol and base interval; a chart, a replay, a backtest and the screener's technical columns read the store first and ask upstream only for what it lacks; Tiingo and Massive fill daily bars in the background for the symbols the user charts, watches, screens or backtests; deep crypto history comes from Binance Vision's monthly files; removing a key deletes what it fetched.

**Architecture:** `internal/barstore` writes `data/cache/bars/<source>/<symbol>/<interval>/<YYYY-MM>.bin`: 48-byte records (time and five float64s, little-endian), the current month appended to, a closed month rewritten compressed (`.bin.gz`). An index in memory knows each month's first and last time and when it was last read; a size cap (2 GB by default, `settings.barStoreGB`) evicts the least recently read month. `providers.throughStore` wraps a chain's link (in `barsChain`, where PR 1 makes them): read the store for that source, ask the source for the newest bars and for any hole, write the closed bars back. Base intervals are 1s, 1m, 1h and 1D; longer ones are built from them as today's `finishTf` does. The `Filler` runs at `PriorityBackfill` and stops first.

**Tech Stack:** Go 1.27.1, `compress/gzip`, `internal/providers` (limiter, declarations), `archive/zip` for Vision files.

**Spec:** data design, "Caching and storage" (all of it), "Binance Vision data stays with the host's owner", "Background fill", "Removing a key deletes what it fetched", "Adjustments"; item 9 of "What stage 4's plan takes from this"; stage 3's overview decision 6 (replay's older bars come through `CandlesBefore`, which the store now sits behind).

> **Refreshed 2026-12-15** against `main` at `eb48466e` (stage 3 PRs 1 to 8, 10 and 11 merged) and PR 1's branch at `d2b39df5`. What changed:
>
> - PR 1 builds a chart's links in `barsChain` (`internal/providers/chain.go`), where each link has its provider's id and, for a stand-in, the instrument it serves. The store wraps the links there, once for charts and for `CandlesBefore`.
> - A link's `fn` takes no limit or end (they are in `barsAsk`) and answers bars already built to the asked interval by `finishTf` inside each source's function, so T15 says how base bars are had.
> - A page before a time must keep saying when the source ran out (`ranOut`, `series.Chart.Reached`): replay, scrolling back and compares go by it.
> - The server opens `usage.json` in `routes_market.go` and closes it in `Stop` on PR 1's branch; the store follows it. The CLI's half is `internal/cli/local.go` (`setupLimiter`, `withLock`).
> - Binance's link may be answered by Binance.US, which is another exchange.
>
> **For the owner:** The stored intervals are 1s, 1m, 1h and 1D, with longer ones built from them. Today a 4h or weekly chart asks the source's own 4h or weekly bars (`series.NativeBase` over `binanceNative`), so through the store a first 4h chart asks four times the bars, and a week or a session built here may not be the source's own. `TestTheStoreChangesNoChart` would fail on a source where they differ. The plan keeps the decision and has T15 leave such an interval to the source; storing the native intervals too would be the other way.

## Global Constraints

The overview's apply. For this PR:

- Branch `app/stage-4-4-bar-store`, cut from `main` once PR 2 has merged; it runs beside PR 3 (they share only `internal/server/server.go`'s start, for the controller to merge).
- **Closed bars only.** The forming bar is never written; a bar is closed when its open time plus its interval is before the source's latest bar's open.
- **Per source, never mixed.** A stand-in's bars go under the stand-in's source and its own instrument (`link.source`, `link.instrument`). Binance.US is inside Binance's link (`binanceGet`'s last host, declared `Within: "binance"`) and is another exchange with its own prices: bars it answered go under `binance-us`, so `binanceGet` has to say which host answered.
- **Only the lock holder writes;** the CLI's `Local` mode writes through `withLock` (`internal/cli/local.go`, T4), else keeps the bars in memory.
- A chart's answer from the store and upstream is the same series a chart got before this PR for the same request (`TestTheStoreChangesNoChart`).

## Review Focus

- **A month file cut short** (a crash mid-append). Expected: the partial record is dropped at open, the month is read up to it, the next fetch fills the rest. Task T14 `TestAShortTailIsDropped`.
- **A split** in a stored stock. Expected: the symbol's stored months for that source are invalidated and fetched again (data design). Task T16 `TestASplitInvalidatesTheSymbol`.
- **The cap reached while a replay reads.** Expected: a month being read isn't evicted; the least recently read others go. Task T14 `TestEvictionSparesWhatIsRead`.
- **A key removed while its bars are stored.** Task T16 `TestRemovingAKeyForgetsItsBars`.

---

### Task T14: The store's files, reads, writes and eviction

**Files:**
- Create: `internal/barstore/store.go`, `store_test.go`, `month.go`, `month_test.go`, `evict.go`, `bench_test.go`

**Interfaces:**
- Produces:

```go
type Key struct{ Source, Symbol, Interval string } // Interval: "1s", "1m", "1h", "1D"
type Store struct{ /* dir, cap, index, mu */ }
func Open(dir string, capBytes int64) (*Store, error)
// Read is the stored bars of k with from <= time < to, in order, and the spans inside [from, to) that
// the store doesn't have.
func (s *Store) Read(k Key, from, to int64) (bars []series.Candle, holes [][2]int64, err error)
func (s *Store) Write(k Key, bars []series.Candle, f series.Freshness) error // closed bars; duplicates replace
// Begins is the time of k's first bar ever, once its source has run out there (SetBegins, from ranOut); 0 unknown.
func (s *Store) Begins(k Key) int64
func (s *Store) SetBegins(k Key, t int64) error
func (s *Store) Forget(source string) error
func (s *Store) ForgetSymbol(source, symbol string) error
func (s *Store) Evict() error
func (s *Store) Size() int64
```

- [ ] **Step 1: Write the failing tests:** `TestWriteThenRead`; `TestRecordsAre48Bytes`; `TestAMonthIsCompressedWhenItCloses`; `TestHolesAreReported` (two stored months with a gap: the hole between); `TestAShortTailIsDropped`; `TestDuplicatesReplace`; `TestEvictionTakesTheLeastRecentlyRead`; `TestEvictionSparesWhatIsRead`; `TestForgetASource`; `TestFreshnessIsKeptPerMonth`; `TestBeginsIsKept`; `BenchmarkReadAYearOfMinutes` (525,600 bars: under 50 ms on the reference Mac, recorded).
- [ ] **Step 2: Run** `go test ./internal/barstore/`. Expected: FAIL.
- [ ] **Step 3: Implement.**
- [ ] **Step 4: Run** `go test -race ./internal/barstore/` and `go test -bench ReadAYear ./internal/barstore/`. Expected: PASS; the number in the commit message.
- [ ] **Step 5: Commit** `git commit -m "Bar store: monthly files of closed bars, holes, eviction by last read"`

---

### Task T15: Chains read the store

**Files:**
- Create: `internal/providers/store.go`, `store_test.go`
- Modify: `internal/providers/chain.go` (`barsChain` passes each link of a stored provider through `throughStore`; `CandlesBefore` goes the same way, through `loadCandles`), `crypto.go` (`binanceGet` says which host answered), `registry.go` (a declaration's `Stored bool`), `internal/server/routes_market.go` and `server.go` (the store opened beside `usage.json`, closed in `Stop`), `internal/cli/local.go` (the CLI's `Local` opens it read-mostly, beside its limiter)

**Interfaces:**
- Consumes: `barstore.Store`, `finishTf`, the limiter.
- Produces: `func SetStore(s *barstore.Store)`; `func throughStore(a barsAsk, l link, bars func(a barsAsk) []link) link`.

A link's `fn` is closed over its `barsAsk` and answers bars of the asked interval, so the wrapped link asks the same source again through `bars` with the base interval, the limit times `ratioFor` and the end of the span it lacks, and builds the answer with `finishTf`, as the sources do. Where that isn't the series the source itself gives for the interval, the link isn't wrapped for it (`TestTheStoreChangesNoChart` finds them). CSV imports, spreads' joined bars and the offline fixture don't pass `barsChain`; a spread's sides do, each on its own. A page that the store answers calls `ranOut(ctx)` when its first bar is the one the source once ran out at, which the store keeps per key (`Begins`): without it `Reached` is lost, and replay's first available date, scrolling back and a compare's older pages ask for ever. Compares load through the same `Candles` and `CandlesBefore`, so they read the store too.

- [ ] **Step 1: Write the failing tests:** `TestTheStoreChangesNoChart` (for the chains of PR 1's `TestEveryChainIsMains` in `chain_test.go` and its recorded answers, the series equal those without a store); `TestAStoredChartAsksOnlyForTheNewest` (a second load of 5,000 1h bars asks upstream for the bars after the last stored one); `TestScrollingBackFillsAHole`; `TestTheFormingBarIsNotStored`; `TestAStandInIsStoredUnderItsOwnSource`; `TestCandlesBeforeReadsTheStore` (a replay's page from stored months asks nothing upstream); `TestAStoredPageSaysWhenHistoryEnds` (`Reached` as without the store); `TestBinanceUSIsStoredApart`; `TestTheCLIKeepsBarsInMemoryWithoutTheLock`.
- [ ] **Step 2: Run** `go test ./internal/providers/ ./internal/cli/ -run 'StoreChangesNo|AsksOnlyForTheNewest|FillsAHole|FormingBar|StoredUnderItsOwn|BeforeReadsTheStore|HistoryEnds|USIsStoredApart|InMemoryWithout'`. Expected: FAIL.
- [ ] **Step 3: Implement.**
- [ ] **Step 4: Run** `go test ./internal/providers/... ./internal/server/... ./internal/cli/...`. Expected: PASS.
- [ ] **Step 5: Commit** `git commit -m "Providers: charts, replay and history read the bar store first"`

---

### Task T16: Background fill, Binance Vision, splits and forgetting

**Files:**
- Create: `internal/barstore/fill.go`, `fill_test.go`, `vision.go`, `vision_test.go`, `testdata/vision/`
- Modify: `internal/providers/store.go` (`Want`), `internal/server/routes_sources.go` (DELETE calls `Forget`), `internal/server/routes_market.go` (a chart load calls `Want(symbol, "chart")`)

**Interfaces:**
- Produces:

```go
// Filler fetches daily bars from the background sources (Tiingo, Massive) for wanted symbols, within
// their hourly, daily and monthly budgets, at PriorityBackfill, and Vision months for deep crypto.
type Filler struct{ /* queue, store, limiter */ }
func NewFiller(s *Store, sources []BackgroundSource) *Filler
// Want queues symbol for filling; reason is "chart", "watchlist", "screener" or "backtest".
func (f *Filler) Want(symbol, reason string)
func (f *Filler) Progress() []FillProgress // {Symbol, Source, From, To, Done float64} for "Loading 2019 to 2021 from Alpaca, 40%"
// Vision fetches one month of Binance klines from data.binance.vision into the store, under source "binance-vision".
func Vision(ctx context.Context, s *Store, symbol, interval string, month time.Time) error
```

- [ ] **Step 1: Write the failing tests:** `TestWantedSymbolsAreFilled` (an `httptest` Tiingo: AAPL's 30 years of daily bars land under `tiingo`); `TestFillStopsAtTheBudget` (Tiingo's 50 an hour: the 51st waits for the hour); `TestFillNeverDelaysAChart` (a chart load while filling goes first); `TestVisionMonth` (a recorded zip: the month's 1m bars in the store, checksum file checked); `TestVisionBarsAreStoredApart` (under `binance-vision`, never under `binance`, and read by the crypto chain after the store's own `binance` months; overview decision 35: the data design warns while browsers are paired, it doesn't block); `TestASplitInvalidatesTheSymbol` (a split in Tiingo's answer: the symbol's months forgotten and fetched again); `TestRemovingAKeyForgetsItsBars` (DELETE `/api/sources/tiingo`: `data/cache/bars/tiingo` is gone); `TestProgressIsReported`.
- [ ] **Step 2: Run** `go test ./internal/barstore/ ./internal/server/ -run 'WantedSymbols|FillStops|FillNever|Vision|SplitInvalidates|ForgetsItsBars|Progress'`. Expected: FAIL.
- [ ] **Step 3: Implement.**
- [ ] **Step 4: Run** `go test -race ./internal/barstore/... ./internal/providers/... ./internal/server/...`. Expected: PASS.
- [ ] **Step 5: Commit** `git commit -m "Bar store: background fill from Tiingo and Massive, Binance Vision months, splits and forgetting"`

---

### Task T16a: The README

**Files:**
- Modify: `README.md` (the data folder's section; "Limits")

- [ ] **Step 1: Write** that bars are kept in `data/cache/bars` up to 2 GB (a setting), that Tiingo and Massive keys fill daily history in the background, that Binance Vision's monthly files serve deep crypto replay and backtests for the host's own use, and that removing a key deletes its bars.
- [ ] **Step 2: Check** loading BINANCE:BTCUSDT 1h twice on a temp `-home`: the second asks Binance only for the newest bars (the server's log line at debug level).
- [ ] **Step 3: Commit** `git commit -m "README: the bar store and background fill"`

## Self-review notes

- **Checked in the code:** `finishTf`, `ratioFor`, `joinPages` and `dedupe` in `providers.go`; `history.go`'s `CandlesBefore` on `main` (stage 3's PR 1); on PR 1's branch `barsChain`, `barsAsk`, `link`, `loadCandles` and `ranOut`.
- The `barStoreGB` setting is typed in PR 7 with the other stage 4 keys; until then the default holds.
