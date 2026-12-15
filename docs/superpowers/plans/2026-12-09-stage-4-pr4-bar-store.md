# Stage 4, PR 4: The Bar Store Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Closed bars are kept on disk per source, symbol and base interval; a chart, a replay, a backtest and the screener's technical columns read the store first and ask upstream only for what it lacks; Tiingo and Massive fill daily bars in the background for the symbols the user charts, watches, screens or backtests; deep crypto history comes from Binance Vision's monthly files; removing a key deletes what it fetched.

**Architecture:** `internal/barstore` writes `data/cache/bars/<source>/<symbol>/<interval>/<YYYY-MM>.bin`, and daily bars in `1D/<YYYY>s.bin`, a file a decade: 48-byte records (time and five float64s, little-endian), the current file appended to, one whose time is over rewritten compressed (`.bin.gz`). An index in memory knows each file's size and when it was last used; a size cap (2 GB by default, `settings.barStoreGB`) evicts the least recently used file. `providers.throughStore` wraps a chain's link (in `barsChain`, where PR 1 makes them): read the store for that source, ask the source for the newest bars and for any hole, write the closed bars back. Base intervals are 1s, 1m, 1h and 1D; longer ones are built from them as today's `finishTf` does. The `Filler` runs at `PriorityBackfill` and stops first.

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
> **Ruled by the orchestrator, 2026-12-15:** 4h and weekly bars stay the source's own. T15 leaves such an interval to the source, as written; the store doesn't build it from shorter bars where the two differ.

## Global Constraints

The overview's apply. For this PR:

- Branch `app/stage-4-4-bar-store`, cut from `main` once PR 3 has merged: both change `internal/providers/registry.go` and `internal/server/server.go`, so they don't run side by side (the owner's rule of 2026-12-15).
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
- Create: `internal/barstore/store.go`, `store_test.go`, `month.go`, `month_test.go`, `names.go`, `read.go`, `keep.go`, `forget.go`, `evict.go`, `disk.go`, their tests and `bench_test.go`

**Interfaces:**
- Produces:

```go
type Key struct{ Source, Symbol, Interval string } // Interval: "1s", "1m", "1h", "1D"
type Store struct{ /* dir, cap, index, mu */ }
// mayWrite is whether this process holds the data folder's lock; a change without it is ErrNotWriter.
func Open(dir string, capBytes int64, mayWrite func() bool) (*Store, error)
func (s *Store) Close() error

// Read is the stored bars of k with from <= time < to, what of [from, to) the store doesn't have, and the
// ticket that the answer to it needs.
func (s *Store) Read(k Key, from, to int64) (Found, error)
type Found struct {
	Bars   []series.Candle
	Holes  [][2]int64
	Ticket Ticket
}

// Keep stores an answer's closed bars, and for which time they are all there are. ErrBadBar refuses the whole
// answer; ErrForgotten is for one that was asked for before a Forget, and no fault.
func (s *Store) Keep(k Key, a Answer) error
type Answer struct {
	Ticket         Ticket // from the Read before the source was asked
	From, To       int64  // what was asked for
	NoStart, NoEnd bool   // it had no start, no end: 0 is January 1st 1970, where a hole can end
	Bars           []series.Candle
	Newest         int64 // a later bar that the source was seen to have, if neither sent here nor stored
	CutOld, CutNew bool  // there may be older, newer bars in [From, To) than were sent
	NoPrice        []int64 // the times that came without a price
	Fresh          series.Freshness
}
func (s *Store) KeepVisionMonth(symbol, interval string, month time.Time, bars []series.Candle, f series.Freshness, t Ticket) error

func (s *Store) Freshness(k Key, from, to int64) series.Freshness
// Begins is when the symbol was first traded at k's source, if SetBegins was told.
func (s *Store) Begins(k Key) (begin int64, ok bool)
func (s *Store) SetBegins(k Key, begin int64, t Ticket) error
func (s *Store) ClearBegins(source string) error
func (s *Store) Forget(source string) error
func (s *Store) ForgetSymbol(source, symbol string) error
func (s *Store) Evict() error
func (s *Store) Size() int64
```

What a stored span means, as ruled in the review of 2026-12-15:

- The store knows all bars of a span. A later answer replaces everything inside its span, also bars at times that the later one doesn't have. An answer with no bars and no `NoPrice` only fills holes, and never removes a stored bar.
- "No bars" reaches no further than the latest bar that the source is known to have, sent in this answer or stored from an earlier one, also when `To` is now or later. A source that is 15 minutes late so leaves those 15 minutes a hole. A hole that ends at a stored bar is filled whole.
- A bar is closed when the source has a later one and its time is over by the clock. `Keep` drops the forming bar by itself and leaves the time from it on unknown, so callers hand over the answer as it came.
- The hole after the last bar has no time before which it isn't to be asked for again. A chart asks for the newest bars at every load in any case, and the in-memory cache answers repeated loads; a quiet market costs no request that it didn't cost before. Holes between bars, and those before the last one, are filled by one answer.
- A ticket is void once its source or its symbol was forgotten, also by another process. `Keep` and `SetBegins` refuse an answer without one, so an answer that was on its way can't bring back a removed key's bars.
- Daily bars are in a file a decade (`2020s.bin`), the other intervals in a file a month (`2026-03.bin`). The cap counts whole blocks of 4 KB.
- A file that a later version wrote reads as a hole and is left as it is.

- [ ] **Step 1: Write the failing tests:** `TestWriteThenRead`; `TestRecordsAre48Bytes`; `TestAMonthIsCompressedWhenItCloses`; `TestHolesAreReported` (two stored months with a gap: the hole between); `TestAShortTailIsDropped`; `TestDuplicatesReplace`; `TestEvictionTakesTheLeastRecentlyRead`; `TestEvictionSparesWhatIsRead`; `TestForgetASource`; `TestFreshnessIsKeptPerMonth`; `TestBeginsIsKept`; `TestAnswers`; `TestALaterAnswerReplacesItsSpan`; `TestAnAnswerFromBeforeAForgetIsRefused`; `TestACrashAtAnyStep`; `TestRandomAnswers` (random operations against a map of bars and spans); `BenchmarkReadAYearOfMinutes` (525,600 bars: under 50 ms on the reference Mac, recorded).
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

A link's `fn` is closed over its `barsAsk` and answers bars of the asked interval, so the wrapped link asks the same source again through `bars` with the base interval, the limit times `ratioFor` and the end of the span it lacks, and builds the answer with `finishTf`, as the sources do. Where that isn't the series the source itself gives for the interval, the link isn't wrapped for it (`TestTheStoreChangesNoChart` finds them). CSV imports, spreads' joined bars and the offline fixture don't pass `barsChain`; a spread's sides do, each on its own. A page that the store answers calls `ranOut(ctx)` when it reaches the time the source once ran out at: without it `Reached` is lost, and replay's first available date, scrolling back and a compare's older pages ask for ever. `Begins` is that time only where it is a fact about the symbol (see the table); a source's depth limit or floor is worked out again from the declaration and the clock. Compares load through the same `Candles` and `CandlesBefore`, so they read the store too.

**How a source's answer is kept.** Each request to the source becomes one `Keep`, with the ticket of the `Read` that found the hole:

- Give it the source's own bars in the base interval, before `finishTf` builds a longer interval and before the chart's limit cuts them. Bars that were built, filtered by session or joined from two sources aren't an answer.
- Pass a hole on as `Read` gave it. A request without a start or an end says so with `NoStart` or `NoEnd`; an answer with neither limits nor these is refused.
- `Newest` can stay empty: the store goes by the bars it has. It is for an answer whose newer page isn't kept yet, and then it is a bar's open, never the clock's time, as a late source's forming bar would be kept for good. Keep the newest page first, or the pages of one question as one answer.
- Hold the data folder's lock around the whole `Keep`. The store asks `mayWrite` before a change and before each file, and refuses without it. The server holds the lock while it runs; the CLI calls `Keep` inside `withLock`. `instance.Writer` needs a method that says whether it is released, for `mayWrite` to ask.
- Call it when the chart has its bars, as it waits for the disk. Gather 1s bars and keep them every minute or so; an answer a second would wait for the disk each second.
- Don't take out a bad bar and keep the rest: `ErrBadBar` refuses the whole answer because the store would otherwise say that there is no bar at that time. Log it and go on.
- `ErrForgotten` is dropped without a word. Any other error is logged; the chart has its bars already.
- A command that writes looks through the whole folder first (once per process), so the CLI keeps only what it fetched in one go at its end.

What each source's function in `internal/providers` passes, checked against the code on 2026-12-15. `From` is 0 where the request has no start.

| Source | Request | `CutOld` | `NoPrice` and other care | `SetBegins` |
|---|---|---|---|---|
| Binance, Binance.US, Bybit | Newest 1,000 before an end | Yes, unless the last page was short or empty and no limit stopped the paging | The last bar of the newest page is forming. Binance.US is a source of its own | First bar, when paging ended on a short page |
| BloFin | Pages of 1,440 back from `after` | Yes, unless an empty page ended it | As Binance | First bar, after an empty page |
| Coinbase | Windows of 300 with start and end | No inside a window: `From` and `To` are the windows asked. Periods without trades are left out, and are known to be empty | At most 1,500 bars: `From` is the oldest window's start | Not from empty windows; a quiet market has them too |
| Kraken | The last 720 bars, no end | Yes when 720 came | The last bar is forming | First bar only when fewer than 720 came |
| Yahoo | `range=`, or `period1` and `period2` | Yes for `range=`; no for a span that lies inside the interval's depth | `parseYahooChart` drops rows with a null open or close: it has to return their times for `NoPrice`. A null high or low comes as 0 and has to be treated the same way. `parseYahooChart` dates a daily bar with today's `gmtoffset`. For a market stamped at its local midnight that moves a day by a whole day between summer and winter, and a later answer doesn't repair the days outside its span. Before any of Yahoo's days are stored, date each by the offset that its exchange had on that bar's own date (the zone is `exchangeTimezoneName`), stamped with midnight, UTC, of the trading date | Only at `firstTradeDate`. Not at the rolling depth, nor on "Data doesn't exist" |
| Alpaca | From a start, newest first, 10,000 a page, at most 12 pages | Yes when a page token is left | The source's bars outside the US session are dropped in the function: the span is then "no bars in session" for a key that is read the same way. Keep it so, or store all and filter after `Read` | Not at 2016, which is the source's floor |
| Massive, Polygon | From a start, newest first, at most 6 pages | Yes when pages were left | Polygon futures: rows without a close go to `NoPrice` | Not at 2003 |
| OANDA | `count` up to 5,000 before `to` | Yes when `count` came | Candles without `mid` go to `NoPrice`. The function doesn't read `complete`; the last candle is forming unless it says so | Not at 2005. First bar when fewer than `count` came and it is after 2005 |
| Upstox, Angel One | Windows back from the newest | No inside a window, as Coinbase | The trading day comes in a request of its own: keep it as its own answer | Not at the floor (Upstox 2022 and 2000), nor after empty windows |
| Nasdaq | Ten years of days | Yes | Rows without a close go to `NoPrice`. Today's bar is built from the intraday feed and isn't the source's: leave it out | No |

`loadCandles` forgets `ranOut` for every link but the last one asked, so a wrapped link has to note it where its own source is asked. `SetBegins` comes after the `Keep` of the answer with the first bar: it is refused unless a stored bar opens at that time, and when it comes after another bar or a gap. Log that and go on. When a key is added or its plan changes, the sources route calls `ClearBegins(source)`.

- [ ] **Step 1: Write the failing tests:** `TestTheStoreChangesNoChart` (for the chains of PR 1's `TestEveryChainIsMains` in `chain_test.go` and its recorded answers, the series equal those without a store); `TestAStoredChartAsksOnlyForTheNewest` (a second load of 5,000 1h bars asks upstream for the bars after the last stored one); `TestScrollingBackFillsAHole`; `TestTheFormingBarIsNotStored`; `TestARowWithoutAPriceStaysAHole` (Yahoo, OANDA); `TestALimitOfDepthIsNoBegin` (Yahoo minutes, Alpaca in 2016); `TestWhatEachSourceCuts` (for every source of the table a full page, a short one and an empty one from its recorded answers: `CutOld`, `CutNew`, `NoStart` and `NoEnd` as the table says, because leaving one out claims too much); `TestYahoosDaysKeepTheirDates` (a market of each hemisphere, answers from summer and from winter: the same dates); `TestAnAnswerAfterARemovedKeyIsDropped`; `TestAStandInIsStoredUnderItsOwnSource`; `TestCandlesBeforeReadsTheStore` (a replay's page from stored months asks nothing upstream); `TestAStoredPageSaysWhenHistoryEnds` (`Reached` as without the store); `TestBinanceUSIsStoredApart`; `TestTheCLIKeepsBarsInMemoryWithoutTheLock`.
- [ ] **Step 2: Run** `go test ./internal/providers/ ./internal/cli/ -run 'StoreChangesNo|AsksOnlyForTheNewest|FillsAHole|FormingBar|StoredUnderItsOwn|BeforeReadsTheStore|HistoryEnds|USIsStoredApart|InMemoryWithout'`. Expected: FAIL.
- [ ] **Step 3: Implement.**
- [ ] **Step 4: Run** `go test ./internal/providers/... ./internal/server/... ./internal/cli/...`. Expected: PASS.
- [ ] **Step 5: Commit** `git commit -m "Providers: charts, replay and history read the bar store first"`

---

### Task T16: Background fill, Binance Vision, splits and forgetting

**Files:**
- Create: `internal/barstore/fill.go`, `fill_test.go`, `vision.go`, `vision_test.go`, `testdata/vision/`
- Modify: `internal/providers/store.go` (`Want`), `internal/server/routes_sources.go` (DELETE calls `Forget`; a key added or a plan changed calls `ClearBegins`), `internal/server/routes_market.go` (a chart load calls `Want(symbol, "chart")`)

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

PR 4's first part has `ParseVision(zip, checksum, symbol, interval, month)` with its recorded files and `KeepVisionMonth`; `Vision` downloads the two files and passes them on. The ticket comes from a `Read` before the download.

- `Forget` can return an error on Windows while another process reads one of the source's files. What is left is no wrong bar, and the key's route tries again: now, and at the next start for sources without a key.
- `Evict` goes through the whole folder: call it at the start in the background and then daily. `Keep` holds the cap by itself.
- `KeepVisionMonth` refuses a month without bars.
- After a split, `ForgetSymbol` comes first and the `Read` for the ticket after it.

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
