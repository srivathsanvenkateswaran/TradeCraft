# Stage 4, PR 1: The Provider Registry, Freshness and the Limiter Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Every data source is a declared provider; today's chains are rebuilt from the declarations with today's results; every answer carries its freshness; a URL that may hold a key is redacted before it is logged or shown; and every upstream request waits on one limiter per source, by priority, with daily and monthly budgets counted in `data/usage.json`, in the app and in the CLI's `Local` mode alike.

**Architecture:** `internal/providers/registry.go` holds `Provider` values registered from one `declare_<source>.go` file per source, beside today's source files, which stay as they are. `chain.go` builds a chain for an asset class and kind from the declarations (rank, interactive, keys set), and `loadCandles`, `GetQuotes` and the screener's functions ask it for their order instead of their hand-written lists; a test pins each chain to today's. `series.Freshness` comes from the serving provider's declaration (and TM5's numbers). `httpx.Do` passes through the limiter, which reads the source from a context value the provider sets, and the priority from another.

**Tech Stack:** Go 1.27.1; `internal/providers`, `internal/httpx`, `internal/series`, `internal/cli`; `golang.org/x/time` is already an indirect dependency, but the token bucket is ours (a few lines) so that weights, `Retry-After` and budgets fit one type.

**Spec:** data design, "How paid providers plug in", "Rate limits: one hub per data folder", "Delays, gaps and how the app shows them" (the freshness kinds), "Keys in URLs", the sources' tables (limits); items 3 and 4 of "What stage 4's plan takes from this"; overview Review Focus 3 and 4.

## Global Constraints

The overview's apply. For this PR:

- Branch `app/stage-4-1-registry`, cut from `main` once stage 3's PR 2 has merged: both change `internal/httpx/httpx.go` (its proxy atomic; this PR's redactor and the limiter's hooks in `Do`). It touches `internal/providers` (new files, and the chain-building lines of `candles.go`, `quotes.go`, `screener.go`, `search.go`), `internal/httpx/httpx.go` (one hook), `internal/series` (a new file and one field), `internal/cli/backend.go` and a new `local.go`. It leaves `deriv.go`'s dial to stage 3's PR 2.
- **Byte for byte as before:** every existing test of `internal/providers`, `internal/server`, `internal/alerts` and `internal/cli` passes unchanged; for a given symbol, the sources asked and their order are today's (`TestChainsAreTodays`).
- `Chart.Provider` and `Chart.Notes` keep their values; `Freshness` is added beside them and omitted from JSON when zero, so today's browser version sees the same body.
- No key, no user name and no machine id in any header but the provider's own (`Declaration.Headers`).

## Review Focus

- **A chart behind a backfill.** Tiingo's quota is nearly spent and a backfill and a chart ask at once. Expected: the chart's request goes first; backfill waits or stops. Task T3 `TestAChartNeverWaitsBehindBackfill`.
- **A 429 with `Retry-After`, a Binance 418.** Expected: the source rests for the time given (Binance's 418 for its `Retry-After`, Yahoo 10 minutes as today), `Resting` lists it with its return time, and the next source in the chain serves meanwhile. Task T3 `TestRetryAfterRestsTheSource`, `TestA418RestsBinance`.
- **A restart mid-month.** Expected: Tiingo's and CoinGecko's counts survive in `usage.json`; a corrupt file is renamed and counting restarts at the provider's own header where it sends one. Task T3 `TestUsageSurvivesARestart`, `TestACorruptUsageFileIsKept`.
- **A key in a URL** (FRED, FMP later): in an error, in `Health`, in a cache key, in a 502 text. Task T2 `TestRedactedEverywhere`.

---

### Task T1: Freshness, the registry and today's chains from declarations

**Files:**
- Create: `internal/series/freshness.go`, `freshness_test.go`, `internal/providers/registry.go`, `registry_test.go`, `chain.go`, `chain_test.go`, `declare_binance.go`, `declare_crypto.go` (Bybit, BloFin, Coinbase, Kraken, Binance futures), `declare_yahoo.go`, `declare_nasdaq.go`, `declare_deriv.go`, `declare_feeds.go` (Alpaca, Massive, OANDA), `declare_info.go` (CoinGecko keyless, Forex Factory, the RSS feeds), `declare_csv.go`
- Modify: `internal/series/series.go` (`Chart.Freshness`), `internal/providers/candles.go` (`loadCandles` builds its links from `ChainFor`), `quotes.go`, `screener.go`, `search.go` (their source order from `ChainFor`), `docs/data-sources.md` ("The registry")

**Interfaces:**
- Consumes: today's source functions as they are; TM5's "Delays measured" for Yahoo's and Nasdaq's freshness (else `UnknownDelay`).
- Produces:

```go
// package series
type FreshKind string

const (
	Live         FreshKind = "live"
	LivePartial  FreshKind = "live-partial"  // one venue (Alpaca IEX): volume undercounted
	Delayed      FreshKind = "delayed"       // DelayMin minutes
	EndOfDay     FreshKind = "eod"
	Indicative   FreshKind = "indicative"
	NotExchange  FreshKind = "not-exchange"  // a broker's own prices (OANDA)
	UnknownDelay FreshKind = "unknown-delay"
	StandIn      FreshKind = "stand-in"      // another instrument
)

// Freshness says how current an answer is, who gave it, why, and what would make it better.
type Freshness struct {
	Kind     FreshKind `json:"kind,omitempty"`
	DelayMin int       `json:"delayMin,omitempty"`
	Venue    string    `json:"venue,omitempty"`  // "IEX"
	Source   string    `json:"source,omitempty"` // the provider's display name
	Reason   string    `json:"reason,omitempty"` // our words: "CME charges for live futures data"
	Fix      string    `json:"fix,omitempty"`    // a provider id whose key would make it better
}
// Worse is the less current of two (a spread or a joined chart takes the worse side's).
func Worse(a, b Freshness) Freshness

// package providers
type AssetClass string // Crypto, CryptoPerp, USStock, USIndex, INStock, Forex, Futures, Economic, CSV
type Kind string       // Bars, Trades, Quotes, Fundamentals, News, Calendar, Options, Screener, Catalogue
type Capability struct{ Class AssetClass; Kind Kind; Fresh series.Freshness }
type Limit struct {
	Per    time.Duration // second, minute, half hour, hour, day, month
	N      int
	PerKey bool // counted per key, not per IP
	Weight bool // Binance: counted in request weight
	Budget bool // kept across restarts in usage.json (a day's or a month's)
	Bytes  bool // N counts bytes received, not requests (Tiingo's 1 GB, FMP's 500 MB a month)
}
type Terms struct{ PersonalOnly, DeleteOnRemoval bool; Attribution string }
type KeyField struct{ Name, Label string; Secret bool }
type Plan map[string]string // "feed": "sip", "plan": "stocks-basic"
type Declaration struct {
	Name        string // shown in Settings and freshness: "Alpaca"
	Serves      []Capability
	Limits      []Limit
	Terms       Terms
	Interactive bool // false: fills the store in the background only
	Rank        int  // lower first: paid live, free live, delayed, end of day; official before unofficial
	Headers     httpx.Headers
	SignUp      string // the provider's sign-up page
	Adds        string // one line for Settings: what the key adds
}
type Provider interface {
	ID() string
	Declare(Plan) Declaration
	Fields() []KeyField // nil for a keyless source
	Probe(ctx context.Context) error
}
func Register(p Provider)
func All() []Provider // in registration order
// ChainFor is the providers serving class and kind on the user's keys and plans, in rank order, keyless
// sources and those whose keys are set; interactive only when interactive is true.
func ChainFor(class AssetClass, kind Kind, interactive bool) []Provider
```

The declarations carry today's facts: Yahoo `UnknownDelay` (or TM5's) and CME futures `Delayed` 10 with the reason and `Fix: "massive"`; Binance, Coinbase, Kraken, Bybit, BloFin `Live`; Alpaca `LivePartial` venue IEX; Massive `EndOfDay`, not interactive; OANDA `NotExchange`; a stand-in link's chart `StandIn` with the instrument in `Reason`. Limits from the data design's tables, set below the published ones (Binance by weight from `X-MBX-USED-WEIGHT-1M`; Coinbase 8 a second; Massive 5 a minute; Alpaca 180 a minute; OANDA 2 new connections a second).

- [ ] **Step 1: Write the failing tests:** `series`: `TestWorseIsTheLessCurrent` (live and delayed 10: delayed 10; delayed 10 and delayed 15: 15; live and stand-in: stand-in), `TestZeroFreshnessIsOmitted` (a `Chart` without it marshals as before); `providers`: `TestEveryProviderDeclares` (each registered id is unique, has a name, at least one capability and a limit), `TestChainsAreTodays` (for BINANCE:BTCUSDT, BINANCE:BTCUSDT.P, COINBASE:BTC-USD, NASDAQ:AAPL with and without an Alpaca key, NSE:RELIANCE, OANDA:EUR_USD with and without an OANDA token, CME_MINI:NQ1!, XAUUSD, CSV:MYFILE: the source names tried, in order, equal a recorded list taken from today's `loadCandles`), `TestAStandInSaysSo` (Coinbase serving BTCUSDT: `Freshness.Kind` stand-in, the note unchanged), `TestYahooFuturesAreDelayedTen`, `TestMassiveNeverServesAChart` (with a Massive key: not in the interactive bars chain), `TestQuotesUseTheChain` (the batch sources in today's order).
- [ ] **Step 2: Run** `go test ./internal/series/ ./internal/providers/ -run 'Worse|ZeroFreshness|Declares|ChainsAreTodays|StandInSaysSo|DelayedTen|MassiveNever|QuotesUse'`. Expected: FAIL.
- [ ] **Step 3: Implement;** `loadCandles` keeps `tryChain`, `link` and `standIn`, built from `ChainFor` and each provider's bars function in a table keyed by id.
- [ ] **Step 4: Run** `go test ./internal/series/... ./internal/providers/... ./internal/server/... ./internal/alerts/... ./internal/cli/...`. Expected: PASS, every existing test unchanged.
- [ ] **Step 5: Commit** `git commit -m "Providers: a registry of declared sources, chains built from it, freshness on every chart"`

---

### Task T2: Redaction as a registry rule

**Files:**
- Create: `internal/providers/redact.go`, `redact_test.go`
- Modify: `internal/providers/providers.go` (`mark` stores a redacted error), `feeds.go` (`getFeed`'s errors), `internal/httpx/httpx.go` (`Error.Msg` and `Cached`'s key through a redactor hook), `internal/server/routes_market.go` (the 502 text)

**Interfaces:**
- Produces:

```go
// Redact replaces the value of every query parameter a registered provider names as a key field
// (api_key, apikey, token, key, …) and every user:password in rawURL with "REDACTED".
func Redact(rawURL string) string
// RedactText redacts every URL inside a text (an error's message).
func RedactText(s string) string
// in httpx: Redactor is applied to error messages and cache keys; providers sets it at init.
var Redactor = func(s string) string { return s }
```

- [ ] **Step 1: Write the failing tests:** `TestRedactQuery` (`https://api.stlouisfed.org/fred/series?series_id=GDP&api_key=abc123&file_type=json` keeps `series_id` and `file_type`, `api_key=REDACTED`); `TestRedactUserInfo`; `TestRedactTextInsideAnError`; `TestRedactedEverywhere` (an `httptest` provider registered with a key field `api_key` answering 500: the key appears in none of `Health()`, the error returned, the server's 502 body, `httpx.Shared`'s keys); `TestHeadersAreNotTouched` (a key sent in a header stays in the request).
- [ ] **Step 2: Run** `go test ./internal/providers/ ./internal/httpx/ ./internal/server/ -run 'Redact|HeadersAreNot'`. Expected: FAIL.
- [ ] **Step 3: Implement.**
- [ ] **Step 4: Run** `go test ./internal/providers/... ./internal/httpx/... ./internal/server/...`. Expected: PASS.
- [ ] **Step 5: Commit** `git commit -m "Providers: redact keys from every URL before it is logged, shown or used as a cache key"`

---

### Task T3: One limiter per source, priorities, budgets and resting

**Files:**
- Create: `internal/providers/limit.go`, `limit_test.go`, `priority.go`, `usage.go`, `usage_test.go`
- Modify: `internal/httpx/httpx.go` (`Do` calls a `Before(ctx, req)` and `After(ctx, resp)` hook), `internal/providers/providers.go` (the source on the context; Yahoo's 10-minute rest moves into `Rest`), `feeds.go` (the minute's skip of a refusing key provider becomes a `Rest`), `internal/server/server.go` (`/api/health`'s `providers` gains `resting` with the time it comes back)

**Interfaces:**
- Produces:

```go
type Priority int

const (
	PriorityChart Priority = iota // a chart the user is looking at
	PriorityLive
	PriorityWatchlist
	PriorityAlerts
	PriorityScreener // screener and heatmap
	PriorityBackfill
)
func WithPriority(ctx context.Context, p Priority) context.Context
func PriorityOf(ctx context.Context) Priority // PriorityChart when unset
func WithSource(ctx context.Context, id string) context.Context

// Limiter is one token bucket per (source, limit) and the budgets. Wait blocks until the request may go,
// lower priorities waiting while a higher one waits for the same source; PriorityBackfill gives up with
// ErrBusy instead of waiting behind anything.
type Limiter struct{ /* buckets, waiters by priority, rests, usage */ }
func NewLimiter(u *Usage) *Limiter
func (l *Limiter) Wait(ctx context.Context, source string, weight int) error
func (l *Limiter) Observe(source string, h http.Header, status int) // Retry-After, 418, X-MBX-USED-WEIGHT-1M, quota headers
func (l *Limiter) Rest(source string, until time.Time, why string)
var ErrBusy = errors.New("the source is busy with more urgent requests")
type Rest struct{ Source, Why string; Until time.Time }
func Resting() []Rest

// Usage is the day's and the month's counts per source, kept in data/usage.json.
type Usage struct{ /* counts by source and window, path */ }
func OpenUsage(path string) (*Usage, error) // a corrupt file is renamed usage.json.bad-<time>
func (u *Usage) Add(source string, n int) error
func (u *Usage) Count(source string, window time.Duration, now time.Time) int
func (u *Usage) Flush() error // at most once a second; at Close
```

- [ ] **Step 1: Write the failing tests** (a fake clock throughout): `TestABucketSpacesRequests` (Coinbase at 8 a second: the ninth waits 125 ms); `TestBinanceCountsWeight` (a 20-weight request takes 20; the header's used weight corrects the count); `TestAChartNeverWaitsBehindBackfill` (a source with one token left: a backfill and a chart ask, the chart goes, the backfill gets `ErrBusy`); `TestPrioritiesQueueInOrder` (alerts, watchlist and live wait for one source; tokens go live, watchlist, alerts); `TestRetryAfterRestsTheSource` (`Retry-After: 30`: `Resting` lists it until 30 s later, the chain's next source answers); `TestA418RestsBinance`; `TestYahooRestsTenMinutes` (today's rule, now a `Rest`); `TestUsageSurvivesARestart` (Tiingo 37 today, reopened: 37); `TestACorruptUsageFileIsKept`; `TestBudgetsRefuseOverTheDay` (Tiingo's 1,000 a day: the next is refused with a message naming the time it resets); `TestByteBudgetsCountBodies` (Tiingo's month counts each answer's bytes); `TestHealthListsRests`.
- [ ] **Step 2: Run** `go test ./internal/providers/ ./internal/server/ -run 'Bucket|CountsWeight|NeverWaits|PrioritiesQueue|RetryAfter|418|RestsTen|Usage|Budgets|ByteBudgets|HealthLists'`. Expected: FAIL.
- [ ] **Step 3: Implement;** the server opens `usage.json` in the data folder when it starts and closes it on stop.
- [ ] **Step 4: Run** `go test ./internal/providers/... ./internal/httpx/... ./internal/server/...` and `go test -race` on the same. Expected: PASS.
- [ ] **Step 5: Commit** `git commit -m "Providers: one limiter per source, by priority, with budgets kept in usage.json and rests shown in health"`

---

### Task T4: The CLI's `Local` mode under the same rules

**Files:**
- Create: `internal/cli/local.go`, `local_test.go`
- Modify: `internal/cli/backend.go` (`Local.setup` opens the limiter and `usage.json` read-only; writes go through `withLock`)

**Interfaces:**
- Consumes: `NewLimiter`, `OpenUsage`, the data folder's lock (`internal/filelock`, as alert changes take it today).
- Produces: `func (l *Local) withLock(fn func() error) (skipped bool, err error)`: takes the lock for one write; when an app holds it, skips the write and says so in `skipped`.

- [ ] **Step 1: Write the failing tests:** `TestLocalUsesTheLimiter` (two `candles` commands in one process share Coinbase's bucket); `TestLocalWritesUsageUnderTheLock` (the count is in `usage.json` after the command); `TestLocalSkipsTheWriteWhenAnAppHoldsTheLock` (a lock held by another process: the command still answers, the file is unchanged, the next command goes to the app as `running.go` decides today).
- [ ] **Step 2: Run** `go test ./internal/cli/ -run 'LocalUses|LocalWrites|LocalSkips'`. Expected: FAIL.
- [ ] **Step 3: Implement.**
- [ ] **Step 4: Run** `go test ./internal/cli/...`. Expected: PASS.
- [ ] **Step 5: Commit** `git commit -m "CLI: the local mode shares the limiter and writes usage only under the lock"`

---

### Task T4a: The README

**Files:**
- Modify: `README.md` (the data sources' section; "Limits")

- [ ] **Step 1: Write** that each source has a rate limit TradeCraft keeps below the provider's, that a chart on screen goes before background work, that a source that refuses rests and comes back (and `/api/health` says until when), and that charts from delayed or stand-in sources say so.
- [ ] **Step 2: Check** `curl localhost:<port>/api/health` on a temp `-home` and `-port 0` shows `providers` with no `resting`; `curl '…/api/candles?symbol=CME_MINI:NQ1!&tf=1D&limit=10'` has `freshness.kind` `delayed` and `delayMin` 10.
- [ ] **Step 3: Commit** `git commit -m "README: rate limits, rests and freshness"`

## Self-review notes

- **Checked in the code:** `loadCandles`' `add`, `standIn` and the futures' "Yahoo (delayed)" link; `tryChain`; `isKeyProvider`'s minute of skipping; `httpx.Do`, `Cached` and `Shared`; `Chart.Provider`, `Notes`, `Reached`; `cli.Local.setup` and `Paths`.
- The declarations' freshness for Yahoo and Nasdaq waits for TM5; until then `UnknownDelay`, which is what the data design asks for.
