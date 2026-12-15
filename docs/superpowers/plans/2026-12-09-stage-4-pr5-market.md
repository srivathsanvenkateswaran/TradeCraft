# Stage 4, PR 5: Every Panel's Data Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** One set of pure types and one interface, `market.Source`, carry every panel's data with its freshness and, where nothing serves, what is missing and why: a symbol's details and key stats, news, the four calendars, the screener and heatmap with technical columns, fundamentals and financial series, chart events, dividends and splits, sessions and holidays. The server implements it in process from the source chains of the data design, serves it over HTTP, and the page's client implements it over that.

**Architecture:** `internal/market` holds the types and `Source` and imports only `series` (on the wasm allowed list). `internal/marketinfo.Local` implements `Source` by asking each feature's chain in rank order and stopping at the first answer, falling back on a source's error or rest and saying which served; `internal/providers/screener.go` grows into the screener's and heatmap's universes with technical columns computed from the bar store's daily bars. `internal/sessions` is trading hours and holidays per exchange as data in code. The routes are one file; `webclient.Market` and `cmd/tradecraft-desktop/market.go` give the shell `Source`.

**Tech Stack:** Go 1.27.1; `internal/marketinfo`, `internal/providers`, `internal/barstore`, `internal/ta` (technical columns), `internal/server`, `internal/webclient`.

**Spec:** data design, "Panels and other features" (the source chain of every row), "Gaps by stage" (sessions, holidays, pre- and post-market; dividends and splits; the keyless crypto heatmap budget), "Delays, gaps and how the app shows them" (missing data), "Terms and attribution"; item 10 of "What stage 4's plan takes from this"; overview decisions 17 to 22, 30.

> **Refreshed 2026-12-15** against `main` at `eb48466e` (stage 3 PRs 1 to 8, 10 and 11 merged) and PR 1's branch at `d2b39df5`. What changed:
>
> - TradeCraft's symbol ids aren't TradingView's: `Resolve` makes `US:AAPL` of "AAPL", `YAHOO:RELIANCE.NS` of an NSE listing (`.BO` on BSE) and `CME:NQ1!` of a future. `sessions.For`, the routes' examples and the checks go by those.
> - PR 1 declares Nasdaq's, CoinGecko's, Forex Factory's and the news feeds' requests with their hosts, so every function this PR calls waits at its source's limiter already. Chains are `ChainFor(class, kind, true)`, and a screener's requests carry `PriorityScreener`.
> - The desktop has a shell per tab: one `marketinfo.Local` per process serves them all and the server's routes.
> - `internal/market` reaches the page through `internal/webclient`, which `build/wasm-imports.sh` checks.

## Global Constraints

The overview's apply. For this PR:

- Branch `app/stage-4-5-market`, cut from `main` once PRs 3 and 4 have merged (it needs the new providers and the store).
- Today's `/api/screener`, `/api/calendar`, `/api/earnings`, `/api/dividends`, `/api/news` and `/api/financials` answer byte for byte as before: today's browser version reads them until stage 6. The new routes sit beside them.
- **Every answer has `Fresh` and, when empty or partial, `Missing`.** No empty list without a reason.
- Calendars and reference data go through the reference cache (`data/cache/ref/`) with the data design's lifetimes: catalogues and fundamentals a day, calendars an hour, news 5 minutes, Forex Factory an hour at least.
- **Symbols are ours:** `US:AAPL` for a US stock or ETF, `YAHOO:RELIANCE.NS` and `.BO` for India (and the `NSE:` ids PR 2's Upstox catalogue adds), `CME:NQ1!`, `BINANCE:BTCUSDT`. A US id doesn't name the exchange; `Details.Exchange` does, from Nasdaq's listing.
- India has no news and no fundamentals in stage 4: the answer says so in `Missing` (data design decision 8).

## Review Focus

- **A source resting while a panel asks.** Expected: the next source in the chain serves and the answer names it; when none is left, `Missing` says which source rests and until when. Task T19 `TestAPanelSaysWhenASourceRests`.
- **A screener over 6,000 US listings with technical columns.** Expected: technicals come from stored daily bars, never one upstream request per row; rows without stored bars show the column empty and are queued for the filler. Task T19 `TestTechnicalsComeFromTheStore`.
- **SEC's two revenue concepts, restated figures and fiscal years that aren't calendar years.** Expected: one revenue series per period, the latest filing's figure for a restated period, fiscal labels as the company files them (`FY2025`, `Q3 FY2025`). Task T18 `TestRestatedPeriodsTakeTheLatestFiling`.
- **A holiday, a half day and daylight saving in New York.** Expected: `StatusAt` is closed on 2026-12-25, closes at 13:00 on 2026-11-27, and its times follow New York's offset across the change. Task T20 `TestHolidaysAndHalfDays`.

---

### Task T17: `internal/market`'s types and `Source`

**Files:**
- Create: `internal/market/market.go`, `market_test.go`, `screen.go`, `calendar.go`, `financials.go`, `sources.go`
- Modify: `build/wasm-imports.sh` (allow `internal/market`), `internal/providers/finnhub.go`, `tiingo.go`, `coingecko.go`, `internal/server/routes_sources.go` (PR 2's local structs become `market` types)

**Interfaces:**
- Produces:

```go
type Missing struct {
	What     string // "News for NSE stocks"
	Why      string // our words: "No free source has news for Indian stocks yet."
	Provider string // a provider id whose key would fill it, or ""
	Until    time.Time // a resting source's return
}
type Stat struct{ Name, Value string; Num float64; Unit string }
type MarketStatus string // Open, PreMarket, PostMarket, Closed, Holiday
type Details struct {
	Symbol, Name, Exchange, Type, Currency, Sector, Industry string
	Price, Change, ChangePct, Volume, AvgVolume30 float64
	Status MarketStatus; NextChange time.Time
	Stats  []Stat // market cap, P/E, EPS, dividend yield, 52-week range… as the source has them
	Fresh  series.Freshness; Missing *Missing
}
type NewsQuery struct{ Symbol, Category string; Before time.Time; Limit int }
type NewsItem struct{ ID, Title, Summary, Source, URL string; Time time.Time; Symbols []string }
type NewsPage struct{ Items []NewsItem; Fresh series.Freshness; Missing *Missing }
type CalendarKind string // Economic, Earnings, Dividends, IPO
type CalendarQuery struct{ Kind CalendarKind; From, To time.Time; Countries []string; MinImpact int; Symbols []string }
type CalendarRow struct {
	Time time.Time; Country, Title, Symbol string; Impact int // 1 low, 2 medium, 3 high
	Actual, Forecast, Previous string // as published, units kept
	EPSEstimate, EPSActual, RevenueEstimate, RevenueActual *float64
	Amount *float64; ExDate, PayDate time.Time; Price, Shares string
}
type CalendarPage struct{ Rows []CalendarRow; Fresh series.Freshness; Missing *Missing }
type Column struct{ ID, Title, Unit string; Kind string /* "text","price","percent","number","money","rating" */ }
type ScreenFilter struct{ Column, Op string; Value, Value2 float64; Text string; Rules json.RawMessage /* our custom condition */ }
type ScreenQuery struct{ Market string /* "us","us-etf","india","crypto-pairs" */; Filters []ScreenFilter; Columns []string; Sort string; Desc bool; Offset, Limit int }
type ScreenRow struct{ Symbol, Name string; Values map[string]float64; Texts map[string]string }
type ScreenPage struct{ Columns []Column; Rows []ScreenRow; Total int; Fresh series.Freshness; Missing *Missing }
type HeatmapQuery struct{ Market string /* "us","india","crypto" */; SizeBy, ColorBy string }
type HeatTile struct{ Symbol, Name, Group string; Size, Change float64 }
type HeatmapPage struct{ Tiles []HeatTile; Fresh series.Freshness; Missing *Missing; Attribution string }
type Metric struct{ ID, Name, Category, Unit string } // "total_revenue", "Total revenue", "Income statement"
type MetricSeries struct{ Metric Metric; Period string; Points []MetricPoint; Fresh series.Freshness }
type MetricPoint struct{ Time int64; Value float64; Label string } // the report date, "Q3 FY2025"
type Statement struct{ Name, Period string; Columns []string; Rows []StatementRow }
type StatementRow struct{ Metric Metric; Values []*float64 }
type Financials struct{ Symbol string; Statements []Statement; Stats []Stat; Fresh series.Freshness; Missing *Missing; Attribution string }
type EventKind string // Earnings, Dividend, Split, Economic, Headline
type ChartEvent struct{ Kind EventKind; Time int64; Title, Detail, URL string; Impact int }
type SourceRow struct{ /* PR 2's /api/sources row */ }

type Source interface {
	Details(ctx context.Context, symbol string) (Details, error)
	News(ctx context.Context, q NewsQuery) (NewsPage, error)
	Calendar(ctx context.Context, q CalendarQuery) (CalendarPage, error)
	Screen(ctx context.Context, q ScreenQuery) (ScreenPage, error)
	Heatmap(ctx context.Context, q HeatmapQuery) (HeatmapPage, error)
	Metrics(ctx context.Context, symbol string) ([]Metric, error)
	MetricSeries(ctx context.Context, symbol, metric, period string) (MetricSeries, error)
	Financials(ctx context.Context, symbol, period string) (Financials, error)
	Events(ctx context.Context, symbol string, from, to int64, kinds []EventKind) ([]ChartEvent, error)
	Dividends(ctx context.Context, symbol string) ([]ChartEvent, error) // for ADJ
}
```

- [ ] **Step 1: Write the failing tests:** `TestTypesRoundTripJSON` (each type through `encoding/json` and back, with unknown fields of a later version ignored); `TestMissingIsOmittedWhenNil`; `TestMarketImportsOnlySeries` (`go list -deps` of `internal/market` holds no other package of this module).
- [ ] **Step 2: Run** `go test ./internal/market/`. Expected: FAIL.
- [ ] **Step 3: Implement;** move PR 2's local structs onto these types.
- [ ] **Step 4: Run** `go test ./internal/market/... ./internal/providers/... ./internal/server/...` and `build/wasm-imports.sh`. Expected: PASS.
- [ ] **Step 5: Commit** `git commit -m "Market: one set of types and an interface for every panel's data"`

---

### Task T18: Details, news, calendars, fundamentals, events and dividends

**Files:**
- Create: `internal/marketinfo/local.go`, `local_test.go`, `details.go`, `fundamentals.go`, `fundamentals_test.go`, `events.go`, `calendars.go`, `calendars_test.go`
- Modify: `internal/marketinfo/news.go` (chains), `financials.go` (SEC first), `internal/marketinfo/testdata/`

**Interfaces:**
- Consumes: the providers' functions of PR 2 (`finnhub*`, `fred*`, `sec*`, `coingeckoMarkets`), today's Nasdaq, Yahoo and RSS functions, the registry's `ChainFor` and `Resting` (PR 1: what rests and until when, for `Missing`), the reference cache, `market` types. `providers.EconomicCalendar` keeps Forex Factory's file 30 minutes; the new calendar keeps it an hour and leaves that function to today's route.
- Produces: `type Local struct{ /* chains */ }`, `func NewLocal() *Local` implementing `market.Source` except `Screen` and `Heatmap` (T19).

Chains (data design): details: the quote chain, then Nasdaq's summary or CoinGecko for coins, Finnhub `profile2` and basics (key); news: crypto RSS; US Finnhub company news (key) → Alpaca news (key, if the free plan has it, checked here and written in `docs/data-sources.md`) → Nasdaq; India `Missing`; forex and futures Finnhub market news (key) else `Missing`; economic calendar: Forex Factory this week, plus FRED release dates and actuals (key); earnings: Finnhub (key, with estimates) → Nasdaq; dividends: Nasdaq; IPOs: Finnhub (key) else `Missing` with `Provider: "finnhub"`; fundamentals and metric series: SEC EDGAR (contact set) → Finnhub reported (key) → FMP (key, T75) → Nasdaq; coins: CoinGecko; events: earnings, dividends and splits from the same chains, economic events from the calendar, headlines from news; dividends and splits for ADJ: Yahoo chart events → Nasdaq dividend history → Tiingo fields (key).

- [ ] **Step 1: Write the failing tests** (recorded answers): `TestDetailsForAStock`; `TestDetailsForACoin` (market cap, supply, ATH; `Attribution` "Data from CoinGecko"); `TestNewsChainUS` (Finnhub with a key, Nasdaq without, each answer naming its source); `TestNewsForIndiaIsMissing` (`Missing.Why` set, `Provider` ""); `TestEconomicCalendarMergesFRED` (a FRED release with an actual fills the Forex Factory row's Actual); `TestEarningsWithEstimates`; `TestIPOsWithoutAKeyAreMissing` (`Provider` "finnhub"); `TestFundamentalsSECFirst` (with a contact: SEC's figures; without: Finnhub's with a key, then FMP's with its key, else Nasdaq's); `TestRestatedPeriodsTakeTheLatestFiling`; `TestMetricSeriesStepsAtReportDates` (Total revenue FQ: points at each 10-Q's filing date with its fiscal label); `TestEventsMergeKinds`; `TestDividendsForAdjustment`.
- [ ] **Step 2: Run** `go test ./internal/marketinfo/ -run 'Details|NewsChain|NewsForIndia|EconomicCalendar|Earnings|IPOs|Fundamentals|Restated|MetricSeries|EventsMerge|DividendsFor'`. Expected: FAIL.
- [ ] **Step 3: Implement.**
- [ ] **Step 4: Run** `go test ./internal/marketinfo/...`. Expected: PASS, the existing tests unchanged.
- [ ] **Step 5: Commit** `git commit -m "Market info: details, news, calendars, fundamentals, events and dividends from the data design's chains"`

---

### Task T19: The screener's and heatmap's universes, with technicals from the store

**Files:**
- Create: `internal/providers/screen.go`, `screen_test.go`, `heatmap.go`, `heatmap_test.go`, `technicals.go`, `technicals_test.go`
- Modify: `internal/providers/screener.go` (today's functions kept for `/api/screener`), `internal/marketinfo/local.go` (`Screen`, `Heatmap` delegate)

**Interfaces:**
- Consumes: Nasdaq's stock and ETF screeners, Massive grouped daily (key), Alpaca snapshots (key), Binance 24h tickers, Upstox quotes for the Nifty 500 (key), Angel One's (key) when Upstox isn't set, or Yahoo spark for the Nifty 100, CoinGecko markets (10 minutes at most keyless), the bar store's daily bars, `internal/ta`, `backtest.ConditionFn` for the custom condition, as `/api/scan`'s `scanRoute` uses it, `Filler.Want(symbol, "screener")`. Requests carry `providers.WithPriority(ctx, providers.PriorityScreener)`, so a chart goes first.
- Produces: `func Screen(ctx context.Context, q market.ScreenQuery) (market.ScreenPage, error)`, `func Heatmap(ctx context.Context, q market.HeatmapQuery) (market.HeatmapPage, error)`, `func Technicals(bars []series.Candle) map[string]float64` (RSI 14, the SMA and EMA 20, 50 and 200 and the price's distance from each, MACD level and signal, the technical rating from the moving averages and oscillators as TradingView's help describes it (help, P)).

Columns a market's source can't fill aren't in its `Columns`. The universe is fetched once per refresh and sorted and filtered in memory; `Offset` and `Limit` page it.

- [ ] **Step 1: Write the failing tests:** `TestUSUniverseFromNasdaq`; `TestUSPricesOverlaidFromAlpaca` (with a key: the snapshot's price and `Fresh` live-partial); `TestMassiveGroupedDailyWhenNasdaqFails`; `TestIndiaHundredWithoutAKeyFiveHundredWith`; `TestCryptoPairsFromBinance`; `TestTechnicalsComeFromTheStore` (no upstream request per row; rows without stored bars are queued for the filler and their technical columns empty); `TestFiltersAndSort` (market cap over 10B, change % below 0, sorted by volume, the page's `Total`); `TestTheCustomConditionStillWorks` (today's rule `rsi < 30` gives today's `/api/scan` result); `TestColumnsWithoutASourceAreLeftOut`; `TestHeatmapUSIsTheFiveHundredLargest`; `TestHeatmapCryptoRefreshesEveryTenMinutesAtMost`; `TestAPanelSaysWhenASourceRests`; `TestTheOldScreenerRouteIsUnchanged`.
- [ ] **Step 2: Run** `go test ./internal/providers/ -run 'Universe|Overlaid|GroupedDaily|IndiaHundred|CryptoPairs|TechnicalsCome|FiltersAndSort|CustomCondition|ColumnsWithout|Heatmap|SourceRests|OldScreener'`. Expected: FAIL.
- [ ] **Step 3: Implement.**
- [ ] **Step 4: Run** `go test ./internal/providers/... ./internal/server/...`. Expected: PASS.
- [ ] **Step 5: Commit** `git commit -m "Providers: the screener's and heatmap's markets with filters, sorting and technicals from stored bars"`

---

### Task T20: Sessions and holidays, the routes, and `Source` on both surfaces

**Files:**
- Create: `internal/sessions/sessions.go`, `sessions_test.go`, `holidays.go`, `internal/server/routes_panels.go`, `routes_panels_test.go`, `internal/webclient/market.go`, `market_test.go`, `cmd/tradecraft-desktop/market.go`
- Modify: `build/wasm-imports.sh` (allow `internal/sessions`), `docs/api.md`, `docs/data-sources.md` ("Holidays: how to update them each year")

**Interfaces:**
- Produces:

```go
// package sessions
type Exchange struct{ ID, TZ string /* trading hours, pre and post, half days, holidays */ }
// For is the exchange of a symbol id: US: is New York's hours (Nasdaq's and NYSE's are the same), NSE: and
// YAHOO:….NS are NSE's, YAHOO:….BO is BSE's, CME: is CME's; crypto is always open; a spread or an id it doesn't
// know has no hours, and says nothing.
func For(symbol string) Exchange
func (e Exchange) StatusAt(t time.Time) (market.MarketStatus, time.Time /* next change */)
func (e Exchange) ExtendedHours() bool // has pre- and post-market sessions
```

Holidays for 2026 and 2027 from each exchange's published list (NYSE and Nasdaq, NSE, BSE, CME), with the year they cover; `sessions` imports `market` for the status and nothing else of this module; a year past them is treated as having no holidays and `docs/data-sources.md` says how a maintainer adds the next. Finnhub's market status (key) overrides the US day when it differs.

| Route | Answer |
|---|---|
| `GET /api/details?symbol=` | `market.Details` |
| `GET /api/news/list?symbol=&category=&before=&limit=` | `market.NewsPage` |
| `GET /api/calendars/{kind}?from=&to=&countries=&minImpact=&symbols=` | `market.CalendarPage` |
| `POST /api/screen` | `market.ScreenQuery` → `market.ScreenPage` |
| `GET /api/heatmap?market=&sizeBy=&colorBy=` | `market.HeatmapPage` |
| `GET /api/metrics?symbol=`, `GET /api/metrics/series?symbol=&metric=&period=` | `[]market.Metric`, `market.MetricSeries` |
| `GET /api/financials/v2?symbol=&period=` | `market.Financials` |
| `GET /api/chart-events?symbol=&from=&to=&kinds=` | `[]market.ChartEvent` |

- [ ] **Step 1: Write the failing tests:** `sessions`: `TestNasdaqOpenPreAndPost` (09:30 to 16:00 New York, pre from 04:00, post to 20:00), `TestHolidaysAndHalfDays`, `TestNSEHours` (09:15 to 15:30 IST), `TestCryptoIsAlwaysOpen`, `TestForReadsOurIds` (`US:AAPL`, `YAHOO:RELIANCE.NS`, `CME:NQ1!`, a spread), `TestAYearPastTheTableHasNoHolidays`; `server`: one test per route against `marketinfo.Local` with recorded sources, `TestRoutesKeepTheOldOnes`; `webclient`: `TestMarketOverHTTP` (each method against an `httptest` server of the routes); `cmd/tradecraft-desktop`: `TestTheDesktopsMarketIsLocal` (`market.go` gives `desktop` one `marketinfo.Local`, the server's own, for every tab's shell; PR 7 puts it in the `Config` that `newShell` makes).
- [ ] **Step 2: Run** `go test ./internal/sessions/ ./internal/server/ ./internal/webclient/ ./cmd/tradecraft-desktop/ -run 'Nasdaq|Holidays|NSEHours|Crypto|PastTheTable|ForReadsOurIds|Details|NewsList|Calendars|Screen|Heatmap|Metrics|FinancialsV2|ChartEvents|KeepTheOld|MarketOver|MarketIsLocal'`. Expected: FAIL.
- [ ] **Step 3: Implement,** and the routes in `docs/api.md`.
- [ ] **Step 4: Run** the four packages, `GOOS=js GOARCH=wasm go build ./internal/webclient/` and `build/wasm-imports.sh`. Expected: PASS.
- [ ] **Step 5: Commit** `git commit -m "Market: sessions and holidays, the panels' routes, and their data on the desktop and in the page"`

---

### Task T20a: The README

**Files:**
- Modify: `README.md` (the data sources' table: news, calendars, fundamentals, screener and heatmap by market, with and without each key)

- [ ] **Step 1: Write** the table rows from the data design's "Panels and other features" as they now ship, and that India has no news or fundamentals yet.
- [ ] **Step 2: Check** `curl …/api/details?symbol=US:AAPL`, `/api/calendars/economic`, `/api/news/list?symbol=YAHOO:RELIANCE.NS` (its `missing`) on a temp `-home`.
- [ ] **Step 3: Commit** `git commit -m "README: where each panel's data comes from"`

## Self-review notes

- **Checked in the code:** `marketinfo.GetNews`, `GetFinancials`, `Earnings`, `Dividends`, `CoinOf`; `providers.CryptoScreener`, `StockScreener(kind)`, `EconomicCalendar`; the `/api/scan` route's `ConditionFn` use (`routes_backtest.go`); `providers.Resolve`'s ids and `KindOf`.
- The technical rating's formula is TradingView's help's description; PR 14's comparison checks a few symbols' ratings against the screener page and lists differences.
