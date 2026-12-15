# Stage 4, PR 2: Keys, the New Providers and Their Catalogues Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Keys live in the operating system's credential store (else a 0600 file), arrive from `tradecraft keys`, environment variables, `feeds.json` or, from PR 12, Settings › Data on the host; Finnhub, Tiingo, FRED, CoinGecko Demo, SEC EDGAR, Upstox, FMP and Angel One are declared providers with probes; their catalogues feed symbol search; and the server answers `/api/sources` for the Settings screen, refusing keys from any machine but the host.

**Architecture:** `internal/keys` wraps `zalando/go-keyring` (one item per provider and field, service `TradeCraft <data folder id>`), falls back to `data/secrets.json`, and lets `TC_KEY_<PROVIDER>_<FIELD>` win. `providers` reads keys only through a `KeySource` set at start (the app's `*keys.Keys`), never a file of its own; `feeds.json` is read once to import. Each new provider is one file with its declaration, probe and the functions for what it serves (bars, quotes, news, calendars, fundamentals, catalogue); the panels that use them come in PR 5. Upstox's daily login runs a listener on `127.0.0.1:3790` only while a login waits, and accepts the pasted redirect address instead on a headless host.

**Tech Stack:** Go 1.27.1; `github.com/zalando/go-keyring` (new; its `MockInit` in tests); `internal/providers`, `internal/server`, `internal/cli`, `cmd/tradecraft`.

**Spec:** data design, "Keys: the settings screen and where keys are stored", "Free keys a user can sign up for", "With each free key", "A server on another machine" (daily logins, keys never entered from another machine), "Gaps by stage" row 4 "Symbol search and catalogues", "Terms and attribution"; items 5 and 6 (providers) of "What stage 4's plan takes from this"; overview decisions 30 and 31.

> **Refreshed 2026-12-15** against `main` at `eb48466e` and PR 1's branch `app/stage-4-1-registry` at `d2b39df5` (in review, so read its final form first). What changed:
>
> - Chains are built from each declaration's `Rank` and from `classOf` in `chain.go`. T8, T9 and T75 pointed at `candles.go` for this; they now name `chain.go` and what FRED's and India's symbols need there.
> - The server opens what the sources need in `routes_market.go`, and the headless CLI in `Local.setup`. T6 opens the keys in both places, and the desktop app gets them through `server.New`.
> - CoinGecko is already registered without a key, and Massive has a `plan` field. T7 takes over the first; T6's import carries the second.
> - `Limit` can't count distinct symbols, which Tiingo's 500 a month needs. T7 adds it.
> - The CLI's `keys set` and `keys remove` follow the one-writer rule: through the running app when there is one.
> - `hostOnly`'s message is about custom indicators only; T10 changes it. `go-keyring` needs the third-party notices regenerated, which CI has checked since stage 5's PR 1.
>
> **Ruled by the orchestrator, 2026-12-15:** the desktop proxy's password moves to the credential store. It is T76 below.

## Global Constraints

The overview's apply. For this PR:

- Branch `app/stage-4-2-keys`, cut from `main` once PR 1 has merged.
- **Keys are never written** to a log, an error, a test's output, `Health`, a cache key or any answer but a masked form (`PK••••••••3F2Q`: the first two and last four characters, at most, and nothing of a key under 12 characters).
- **Only the host enters keys.** `PUT`, `DELETE` and `login` on `/api/sources` answer 403 unless `hostOnly(r)` passes; a paired page reads rows with masked keys.
- **Tests never touch the real keychain:** `keyring.MockInit()` in every test of `internal/keys`, and a `t.TempDir()` data folder.
- Every new provider's requests carry `TradeCraft/<version>` as User-Agent (data design, "Terms"), except SEC's, which adds the contact the user typed.
- Removing a key calls `forget` hooks (the bar store's in PR 4, the reference cache's here) before the key goes.
- **Only the process that holds the data folder's lock writes there** (`instance.Acquire`): `secrets.json`, the import's rename and `data/cache/ref/` included. `server.New`'s callers hold it; the CLI takes it for one write (`Local.withLock`) and, while an app runs, sends the change to the app.
- One process has one key store (the desktop opens it before its server, T76). The desktop app's windows and tabs each have a shell (`desktop.newShell`), and all of them reach keys through the one server in their process.
- A new provider registers from its own file's `init` with PR 1's `source` struct (`declare`, `fields`, `probe`, `keySet`, `plan`, `bars`); its place in a chain is its `Rank`, never a list in `candles.go`. Every dependency added needs `go run ./build/notices` and the regenerated `internal/notices/THIRD_PARTY_NOTICES.txt` committed, or the `core` job fails.

## Review Focus

- **A machine with no keychain** (a headless Linux, a tiling window manager): `Open` falls back to the file and `Backend()` says so; a keychain that fails mid-run (locked) is reported once, not per request. Task T5 `TestNoSecretServiceFallsBackToTheFile`, `TestALockedKeychainIsReportedOnce`.
- **Two sources of one key:** `TC_KEY_FINNHUB_KEY` set and a stored key. Expected: the variable wins, the row says it comes from the environment and can't be edited there. Task T6 `TestTheEnvironmentWins`.
- **`feeds.json` edited after the import.** Expected: it keeps working, read after the store (data design). Task T6 `TestAFeedsFileStillWorksAfterTheImport`.
- **Upstox's token expiring at 03:30 IST, mid-chart.** Expected: the chain falls back to Yahoo, marked, and the row says the login has expired. Task T9 `TestAnExpiredUpstoxTokenFallsBack`.
- **A key sent from a paired browser.** Task T10 `TestAKeyFromAPairedBrowserIsRefused`.

---

### Task T5: The key store

**Files:**
- Create: `internal/keys/keys.go`, `keys_test.go`, `file.go`, `file_test.go`
- Modify: `go.mod`, `go.sum` (`github.com/zalando/go-keyring`), `internal/notices/THIRD_PARTY_NOTICES.txt` (regenerated), `.github/workflows/desktop.yml` (`./internal/keys/...` joins the `core` job's `PACKAGES` and the `windows` job)

**Interfaces:**
- Produces:

```go
type Options struct {
	DataDir string
	ID      string            // the data folder's id (instance.DirID(DataDir)), so two folders keep apart
	Env     func(string) string // os.Getenv in the app
	NoOS    bool              // the CLI's tests and -keys file: never ask the OS
}
type Keys struct{ /* backend, file, env, cache */ }
func Open(opt Options) (*Keys, error)
// Backend is "keychain", "credential-manager", "secret-service" or "file".
func (k *Keys) Backend() string
func (k *Keys) Get(provider, field string) (value string, from string, ok bool) // from: "env", "store", "feeds.json"
func (k *Keys) Set(provider string, fields map[string]string) error
func (k *Keys) Remove(provider string) error
func (k *Keys) Masked(provider string) map[string]string
func (k *Keys) Providers() []string // providers with any field set
// EnvName is TC_KEY_ + the provider id and the field name in upper case, nothing else changed:
// TC_KEY_FINNHUB_KEY, TC_KEY_ALPACA_KEYID, TC_KEY_ALPACA_SECRETKEY, TC_KEY_OANDA_TOKEN, TC_KEY_UPSTOX_TOKEN.
func EnvName(provider, field string) string
func Mask(v string) string
```

- [ ] **Step 1: Write the failing tests** (`keyring.MockInit()`): `TestSetGetRemove`; `TestTwoDataFoldersKeepApart`; `TestNoSecretServiceFallsBackToTheFile` (`keyring` answering `ErrUnsupportedPlatform` or a D-Bus error: `Backend()` "file", the value in `secrets.json`); `TestTheFileIsOwnerOnly` (0600 on Unix; on Windows the test is skipped); `TestALockedKeychainIsReportedOnce` (two `Get`s on a failing backend: one error kept for `Health`); `TestMask` (`PKAB12CD34EF3F2Q` → `PK••••••••3F2Q`; an 8-character key → `••••••••`); `TestNoKeyInErrors` (every error's text, for a key of 40 random characters).
- [ ] **Step 2: Run** `go test ./internal/keys/`. Expected: FAIL.
- [ ] **Step 3: Implement.**
- [ ] **Step 4: Run** `go test ./internal/keys/...` and `GOOS=windows go vet ./internal/keys/`, `GOOS=linux go vet ./internal/keys/`. Expected: PASS.
- [ ] **Step 5: Commit** `git commit -m "Keys: the OS's credential store, a 0600 file when there is none"`

---

### Task T6: The environment, `feeds.json` and `tradecraft keys`

**Files:**
- Create: `internal/keys/env.go`, `import.go`, `import_test.go`, `internal/cli/keys.go`, `keys_test.go`
- Modify: `internal/providers/feeds.go` (`feedConfig` asks the `KeySource` first and the file after it; `declare_feeds.go`'s `keySet`, `plan` and `bars` all read `feedConfig()`, so they need no change; its memo is by the file's mtime and must not hide a key set since), `internal/providers/registry.go` (`SetKeys(KeySource)`, which also drops `hostSources`, as `Register` does), `internal/providers/candles.go` (the OANDA error and the CME note name `data/feeds.json` as the place for a key), `internal/server/routes_market.go` (opens `keys` and runs the import in the `register` function that opens `usage.json`, before the limiter is set; both `cmd/tradecraft` and the desktop app go through it), `internal/cli/backend.go` and `local.go` (`Local.setup` opens `keys` read-only beside `setupLimiter`, since a headless command asks the sources in its own process), `cmd/tradecraft/main.go` (`tradecraft keys …` is looked for before `flag.Parse`, which has no subcommands today, and goes to `cli` with the folders `paths.Resolve` found, since `cli.FindPaths` knows only checkouts and `QT_DATA_DIR` until stage 5's R9), `internal/cli/commands.go` (a row in the `commands` table)

**Interfaces:**
- Produces:

```go
// package providers
type KeySource interface{ Get(provider, field string) (string, string, bool) }
func SetKeys(k KeySource)
// package keys
// ImportFeeds copies Alpaca's keyId, secretKey and feed, Polygon's or Massive's apiKey and plan (as "massive",
// from either top-level name, as feedConfig reads them) and OANDA's token and account from data/feeds.json into k.
// feed, plan and account aren't secret: T1's Plan has feed and plan, and oandaHost reads account, so a SIP payer
// stays on SIP, a "stocks-basic" key stays out of charts and a live OANDA account on the live host. A Massive key
// without a plan is stored without one, and keeps serving charts (massiveDeclare). The file is renamed feeds.json.imported only after every field was stored;
// a failure leaves it in place and in use. It does nothing when the file is absent or already imported.
func ImportFeeds(k *Keys, dataDir string) (imported []string, err error)
```

`tradecraft keys list` prints each provider, its backend, the masked fields and where each comes from; `tradecraft keys set <provider>` reads each field from the terminal without echo (or from stdin when not a terminal); `tradecraft keys remove <provider>`; `tradecraft keys test <provider>` runs the probe. The same as `tradecraft-cli keys …`. `set` and `remove` go to the TradeCraft running on the folder when there is one, found as `alerts` finds it (`Local.FindApp`), through T10's routes: it holds the lock and has the keys in memory. This task writes the headless path, and T10 adds the other.

- [ ] **Step 1: Write the failing tests:** `TestTheEnvironmentWins`; `TestImportFeeds` (a recorded `feeds.json` with all three: the store has them, the file is renamed, a second start does nothing); `TestImportKeepsFeedAndAccount` (`feed: "sip"` and `account: "live"` reach the declarations: SIP first, OANDA's live host; Massive's `plan: "stocks-basic"` stays out of `ChainFor(USStock, Bars, true)`); `TestImportTakesMassiveByEitherName`; `TestAPartialImportKeepsTheFile` (the store refuses the second field: the file isn't renamed and keeps serving); `TestEnvNames` (the five above); `TestAFeedsFileStillWorksAfterTheImport` (a new `feeds.json` written later is read after the store); `TestKeysListIsMasked`; `TestKeysSetReadsStdin`; `TestKeysRemoveForgets` (the forget hooks ran); `TestKeysTestRunsTheProbe` (an `httptest` Finnhub answering 401: "the key was refused").
- [ ] **Step 2: Run** `go test ./internal/keys/ ./internal/cli/ ./internal/providers/ -run 'Environment|ImportFeeds|ImportKeeps|ImportTakes|PartialImport|EnvNames|FeedsFileStill|KeysList|KeysSet|KeysRemove|KeysTest'`. Expected: FAIL.
- [ ] **Step 3: Implement.**
- [ ] **Step 4: Run** `go test ./internal/keys/... ./internal/cli/... ./internal/providers/... ./internal/server/...`. Expected: PASS.
- [ ] **Step 5: Commit** `git commit -m "Keys: environment variables, feeds.json's import and tradecraft keys"`

---

### Task T7: Finnhub, Tiingo and CoinGecko Demo

**Files:**
- Create: `internal/providers/finnhub.go`, `finnhub_test.go`, `tiingo.go`, `tiingo_test.go`, `coingecko.go`, `coingecko_test.go`, `testdata/finnhub/`, `testdata/tiingo/`, `testdata/coingecko/`
- Modify: `internal/providers/declare_info.go` (its keyless `coingecko` registration moves into `coingecko.go`: `Register` panics on a second one), `internal/providers/registry.go`, `limit.go` and `usage.go` (a limit counted in distinct symbols a month, which `Limit` has no field for: it counts requests, weight or bytes), `internal/marketinfo` (its CoinGecko requests carry the Demo key when one is set)

**Interfaces:**
- Consumes: `Register`, `source`, `Declaration`, the limiter (through `httpx.Before`, by `Declaration.Hosts`), `KeySource`, `version.UserAgent()` (`internal/version`; `httpx.Do` sends a browser's User-Agent unless the request's headers name another).
- Produces: providers `finnhub`, `tiingo`, `coingecko` (the keyless CoinGecko that T1 registers in `declare_info.go` becomes this one's keyless plan, so its `keySet` is always true: `keyed` takes a source with `Fields` and no `keySet` for one whose key is missing; the key only changes the limits and the header). Functions PR 5 calls:

```go
func finnhubQuote(ctx context.Context, ticker string) (Quote, error)
func finnhubNews(ctx context.Context, ticker string, from, to time.Time) ([]market.NewsItem, error) // company news; "" for market news
func finnhubEarnings(ctx context.Context, from, to time.Time) ([]market.CalendarRow, error)
func finnhubIPOs(ctx context.Context, from, to time.Time) ([]market.CalendarRow, error)
func finnhubBasics(ctx context.Context, ticker string) ([]market.Stat, error)
func finnhubReported(ctx context.Context, ticker, freq string) ([]market.Statement, error)
func finnhubHolidays(ctx context.Context) ([]time.Time, error)
func tiingoDaily(ctx context.Context, ticker string, from, to time.Time) ([]series.Candle, []Dividend, []Split, error)
func coingeckoMarkets(ctx context.Context, page int) ([]CoinRow, error) // 250 a page
```

`market` types are PR 5's; until it lands these functions return local types of the same fields and PR 5 moves them (one commit there). Declarations: Finnhub `USStock` quotes `Live`, news, calendar, fundamentals, 50 a minute and 30 a second, per key, personal use only, delete on removal; Tiingo `USStock` bars `EndOfDay`, not interactive, 50 an hour, 1,000 a day and 500 distinct symbols a month as budgets, personal use only; CoinGecko Demo 100 a minute, 10,000 a month, "Data from CoinGecko" attribution.

- [ ] **Step 1: Write the failing tests** against `httptest` with recorded answers: `TestFinnhubSendsTheKeyInAHeader` (`X-Finnhub-Token`, never the URL); `TestFinnhubQuote`; `TestFinnhubCompanyNews`; `TestFinnhubEarningsWithEstimates`; `TestFinnhubPremiumIsNotCalled` (no request to `/stock/candle`, `/calendar/economic` or `/stock/dividend`); `TestTiingoDailyAdjusted` (split-adjusted closes, dividends and splits returned); `TestTiingoCountsDistinctSymbols` (the 501st new symbol in a month is refused); `TestTiingoIsNotInteractive` (not in `ChainFor(USStock, Bars, true)`); `TestCoinGeckoDemoKeyHeader` (`x-cg-demo-api-key`); `TestCoinGeckoKeylessStillWorks`; `TestEachProbe` (a good key, a 401, a 429).
- [ ] **Step 2: Run** `go test ./internal/providers/ -run 'Finnhub|Tiingo|CoinGecko|EachProbe'`. Expected: FAIL.
- [ ] **Step 3: Implement.**
- [ ] **Step 4: Run** `go test ./internal/providers/...`. Expected: PASS.
- [ ] **Step 5: Commit** `git commit -m "Providers: Finnhub, Tiingo and CoinGecko's Demo key"`

---

### Task T8: FRED and SEC EDGAR

**Files:**
- Create: `internal/providers/fred.go`, `fred_test.go`, `sec.go`, `sec_test.go`, `testdata/fred/`, `testdata/sec/`
- Modify: `internal/providers/chain.go` (`classOf`: the `FRED` exchange is `Economic`; today it falls to `Global` and Yahoo would be asked for it), `search.go` (FRED's series in the results), `symbols.go` only if a series id fails `validRe` (`Resolve` already splits `FRED:GDP` at its colon)

**Interfaces:**
- Produces: providers `fred` and `sec`.

```go
func fredSeries(ctx context.Context, id string, from time.Time) ([]series.Candle, error) // daily or slower; o=h=l=c
func fredSearch(ctx context.Context, q string) ([]Symbol, error)
func fredReleases(ctx context.Context, from, to time.Time) ([]ReleaseDate, error) // with actuals where published
// SetSECContact sets the contact SEC's User-Agent carries; "" stops asking SEC.
func SetSECContact(contact string)
func secFacts(ctx context.Context, ticker string) (*CompanyFacts, error) // companyfacts JSON, cached a day
func secTickers(ctx context.Context) (map[string]int, error)           // ticker → CIK, cached a day
```

FRED takes its key in the URL (`api_key`), so every FRED URL passes `Redact` (T2); its declaration's attribution is the notice the data design quotes. SEC: `User-Agent: TradeCraft/<version> <contact>`, 10 a second at most (set to 8), asked only when a contact is set; the contact is kept in `internal/keys` as provider `sec`, field `contact`, and never logged.

- [ ] **Step 1: Write the failing tests:** `TestFredSeriesAsBars`; `TestFredKeyIsRedacted` (an error's text has `api_key=REDACTED`); `TestFredSymbolsResolve` (`FRED:GDP`); `TestFredSearch`; `TestFredReleasesWithActuals`; `TestSecUserAgentCarriesTheContact`; `TestSecIsNotAskedWithoutAContact`; `TestSecFactsRevenue` (`Revenues` and `RevenueFromContractWithCustomerExcludingAssessedTax` both read as revenue, by period); `TestTheContactIsNeverLogged`.
- [ ] **Step 2: Run** `go test ./internal/providers/ -run 'Fred|Sec'`. Expected: FAIL.
- [ ] **Step 3: Implement.**
- [ ] **Step 4: Run** `go test ./internal/providers/...`. Expected: PASS.
- [ ] **Step 5: Commit** `git commit -m "Providers: FRED series as symbols, and SEC EDGAR's facts with the user's own contact"`

---

### Task T9: Upstox, its daily login and its catalogue

**Files:**
- Create: `internal/providers/upstox.go`, `upstox_test.go`, `catalogue.go`, `catalogue_test.go`, `testdata/upstox/`
- Modify: `internal/providers/search.go` (catalogues merged after today's sources: an entry in `lookups`, and the chain asked for is `USStock`'s alone, so India's catalogue needs `INStock`'s too), `chain.go` (`classOf`: `NSE:` and `BSE:` symbols are `INStock`, where today only `YAHOO:` ones ending `.NS` or `.BO` are; `linkFreshness` for the `Fix`), `declare_yahoo.go` (its India link maps `NSE:RELIANCE` to `RELIANCE.NS` and `BSE:` to `.BO`, or the fallback asks Yahoo for a ticker it doesn't have), `quotes.go` (`quoteBatches`), `feeds.go` (`keyProviderRe`, so that a fallback's note says it was your key)

**Interfaces:**
- Produces: provider `upstox` with fields `api_key`, `api_secret` (and the day's `token`, stored by the login, expiring 03:30 IST).

```go
const UpstoxRedirect = "http://127.0.0.1:3790/oauth/upstox"
func UpstoxLoginURL() (string, error)                    // Upstox's authorize URL with the client id and redirect
func UpstoxExchange(ctx context.Context, codeOrURL string) (expires time.Time, err error) // a code or the pasted redirect address
func upstoxCandles(ctx context.Context, key string, tf string, limit int, end int64) ([]series.Candle, error)
func upstoxQuotes(ctx context.Context, keys []string) (map[string]Quote, error) // batch
// Catalogue is a provider's instruments, refreshed daily into data/cache/ref/<id>.json.
type Catalogue struct{ /* symbols by id and by name */ }
func Catalogues() []*Catalogue // of the providers whose keys are set: Upstox's instrument file, OANDA's account instruments, Alpaca's assets
```

Limits 40 a second, 450 a minute, 1,800 per 30 minutes (below 50, 500, 2,000), any window over refusing. The chain, by `Rank` below Yahoo's 40 in the `INStock` class: Upstox (key) → store (PR 4) → Yahoo; `keySet` is false for an expired token, so `ChainFor` drops Upstox out and the row has the message, the chart's freshness then Yahoo's with `Fix: "upstox"`.

- [ ] **Step 1: Write the failing tests:** `TestUpstoxLoginURL`; `TestUpstoxExchangeTakesACode`; `TestUpstoxExchangeTakesThePastedAddress` (`http://127.0.0.1:3790/oauth/upstox?code=abc&state=…`); `TestUpstoxTokenExpiresAt0330IST`; `TestAnExpiredUpstoxTokenFallsBack` (Yahoo serves, `Freshness.Fix` "upstox"); `TestUpstoxCandlesPageByItsWindows` (1m: a month a request; days: a decade); `TestUpstoxLimitsAllWindows`; `TestCataloguesMergeIntoSearch` (with an Upstox key "RELIANCE" finds `NSE:RELIANCE` from the instrument file after today's results; without, as today); `TestACatalogueIsRefreshedDaily`.
- [ ] **Step 2: Run** `go test ./internal/providers/ -run 'Upstox|Catalogue'`. Expected: FAIL.
- [ ] **Step 3: Implement.**
- [ ] **Step 4: Run** `go test ./internal/providers/...`. Expected: PASS.
- [ ] **Step 5: Commit** `git commit -m "Providers: Upstox with its daily login, and providers' catalogues in symbol search"`

---

### Task T10: `/api/sources` and the Upstox redirect

**Files:**
- Create: `internal/server/routes_sources.go`, `routes_sources_test.go`, `oauth.go`, `oauth_test.go`
- Modify: `internal/server/pairing.go` (`hostOnly`'s refusal names custom indicators only; it takes what is refused), `routes_custom.go` (its two calls), `internal/cli/keys.go` (`set` and `remove` through the running app), `docs/api.md`, `docs/cli.md`

**Interfaces:**
- Consumes: `providers.All`, `Declare`, `Fields`, `Probe`, `keys.Keys`, `Usage`, `Resting`, `UpstoxLoginURL`, `UpstoxExchange`, `SetSECContact`, `hostOnly`.
- Produces (JSON as `market.SourceRow` will type it in PR 5; until then a local struct of the same fields):

| Route | Answer |
|---|---|
| `GET /api/sources` | rows by asset class: `{id, name, adds, signUp, fields: [{name, label, secret, masked, from}], state: "works"|"not-set"|"refused"|"expired"|"resting", until, usage: {today, month, limits}, personalOnly, attribution, login: {expires}}`, plus `backend` and `host: true|false` |
| `PUT /api/sources/{id}` | host only; body `{fields}`; stores, probes, answers the row |
| `POST /api/sources/{id}/test` | the probe's result in the row |
| `DELETE /api/sources/{id}` | host only; forgets its data and the key |
| `POST /api/sources/{id}/login` | host only; Upstox: `{}` answers `{url}` and opens the listener on 3790 for 10 minutes; `{paste}` exchanges the pasted address |
| `PUT /api/sources/sec/contact` | host only; `{contact}` |

- [ ] **Step 1: Write the failing tests:** `TestSourcesListsEveryProvider`; `TestSourcesAreMaskedForAPairedPage`; `TestAKeyFromAPairedBrowserIsRefused` (403, nothing stored); `TestPutProbesAndAnswersTheRow`; `TestDeleteForgets`; `TestUpstoxLoginOpensAndClosesTheListener` (port 3790 replaced by `-oauth-port 0` in tests: the listener answers once, then closes; after 10 minutes unused it closes); `TestUpstoxPaste`; `TestSecContactIsHostOnly`; `TestNoKeyInAnyAnswer` (every route's body for a stored 40-character key); `TestKeysSetGoesToTheRunningApp` (a server on the folder: `keys set` from the CLI reaches its store, and the next request uses the key without a restart).
- [ ] **Step 2: Run** `go test ./internal/server/ -run 'Sources|KeyFromAPaired|KeysSetGoes|PutProbes|DeleteForgets|UpstoxLogin|UpstoxPaste|SecContact|NoKeyInAny'`. Expected: FAIL.
- [ ] **Step 3: Implement,** and the routes in `docs/api.md`.
- [ ] **Step 4: Run** `go test ./internal/server/...`. Expected: PASS.
- [ ] **Step 5: Commit** `git commit -m "Server: /api/sources for keys, tests, usage and Upstox's login, keys only from the host"`

---

### Task T75: FMP and Angel One

Added after the plan's review (2026-12-09): the data design's chains name both, so they are in stage 4 (overview decision 30).

**Files:**
- Create: `internal/providers/fmp.go`, `fmp_test.go`, `angelone.go`, `angelone_test.go`, `testdata/fmp/`, `testdata/angelone/`
- Modify: `internal/providers/feeds.go` (`keyProviderRe`), `internal/server/routes_sources.go` (Angel One's `login` takes `{totp}`)

India's order (Upstox → Angel One → store → Yahoo) comes from Angel One's `Rank`, between Upstox's and Yahoo's in `INStock`.

**Interfaces:**
- Produces: providers `fmp` (field `apiKey`, in the URL, so every FMP URL passes `Redact`; 250 calls a day and 500 MB per 30 days as budgets; personal use only) and `angelone` (fields `apiKey`, `clientCode`, `pin`; the day's session from a login with the TOTP code the user types, which is never stored; limits from the data design, not confirmed: candles 3 a second, 180 a minute, 5,000 an hour; 3 socket connections).

```go
func fmpStatements(ctx context.Context, ticker, period string) ([]market.Statement, error) // PR 5's fundamentals chain: SEC → Finnhub → FMP → Nasdaq
func AngelOneLogin(ctx context.Context, totp string) (expires time.Time, err error)
func angelCandles(ctx context.Context, token, tf string, limit int, end int64) ([]series.Candle, error)
func angelQuotes(ctx context.Context, tokens []string) (map[string]Quote, error)
```

- [ ] **Step 1: Write the failing tests:** `TestFMPKeyIsRedacted`; `TestFMPStatements`; `TestFMPBudgetPerDay`; `TestAngelOneLoginTakesTheDaysCode` (the code is sent once and kept nowhere: not in the store, a log or an answer); `TestAngelOneComesAfterUpstox` (with both: Upstox; Upstox expired: Angel One; neither: Yahoo, marked); `TestAngelOneCandles`; `TestAngelOneLoginIsHostOnly`.
- [ ] **Step 2: Run** `go test ./internal/providers/ ./internal/server/ -run 'FMP|AngelOne'`. Expected: FAIL.
- [ ] **Step 3: Implement.**
- [ ] **Step 4: Run** `go test ./internal/providers/... ./internal/server/...`. Expected: PASS.
- [ ] **Step 5: Commit** `git commit -m "Providers: FMP for fundamentals and Angel One for India, with its daily TOTP login"`

---

### Task T76: The proxy's password in the credential store

Added by the orchestrator's ruling of 2026-12-15: the README promises it and no task did it.

**Files:**
- Create: `cmd/tradecraft-desktop/proxysecret.go`, `proxysecret_test.go`
- Modify: `cmd/tradecraft-desktop/run.go` (`open` opens the key store before `applySavedProxy`, which runs before `server.New`, and hands it on), `proxy.go` (`applySavedProxy` and `applyProxy` put the stored password into the URL), `desktopmenu.go` (the `SetProxy` hook), `internal/server/server.go` (`Config.Keys *keys.Keys`; nil makes the server open its own, as `Config.State` does) and `routes_market.go` (uses it), `internal/desktop/shell/desktopsettings.go` (the dialog), `README.md`

**Interfaces:**
- Consumes: `keys.Keys` (T5), `prefsFile`, `redactProxy`.
- Produces:

```go
// The password is field "password" of "proxy" in the key store. "proxy" isn't a registered provider, so
// /api/sources and `tradecraft keys list` don't show it.
// splitProxy takes the password out of a proxy's URL: what desktop.json keeps, and what the store keeps.
func splitProxy(raw string) (keep, password string, has bool)
// migrateProxy moves the password of the URL that desktop.json has into the store, and then writes
// desktop.json without it. When the store refuses, the file stays as it is and the proxy keeps working.
func migrateProxy(dir string, k *keys.Keys) error
// DesktopHooks.SetProxy gives back the URL to save, which has no password.
SetProxy func(raw string) (keep string, err error)
```

`desktop.json` keeps the URL with its user and without the password. The migration runs in `open`, under the folder's lock and before `OpenSharedPrefs` reads the file: the store is written and read back first, and the file after it, through `prefsFile.Save`, so that a crash between the two leaves the password in the file and the next launch moves it. A password that someone writes into the file by hand later is moved the same way. Without an OS store the password goes to `secrets.json` (0600), as keys do.

The dialog shows the saved URL without the password and says under the field that one is saved. Ok with the same user and host and no password keeps it (P); another user or host, or an empty field, removes it.

- [ ] **Step 1: Write the failing tests** (`keyring.MockInit()`): `TestTheProxysPasswordMovesOnce` (a `desktop.json` with `socks5://me:secret@host:1080`: the store has it, the proxy used has it, a second launch writes nothing); `TestNoCopyOfThePasswordIsLeft` (no file of the data folder holds it, `desktop.json`'s unknown keys kept); `TestARefusedStoreKeepsTheFile`; `TestACrashBeforeTheFileIsWritten` (the next launch finishes); `TestTheDialogShowsNoPassword`; `TestOkWithoutAPasswordKeepsIt`; `TestAnotherHostDropsThePassword`; `TestAnEmptyProxyRemovesThePassword`; `TestTheProxyIsNoSource` (not in `/api/sources`); the tests of `proxy_secret_test.go` unchanged.
- [ ] **Step 2: Run** `go test ./cmd/tradecraft-desktop/ ./internal/desktop/shell/ ./internal/server/ -run 'ProxysPassword|NoCopyOfThePassword|RefusedStore|CrashBefore|DialogShowsNo|WithoutAPassword|AnotherHostDrops|EmptyProxy|ProxyIsNoSource'`. Expected: FAIL.
- [ ] **Step 3: Implement,** and change the README: "Theme, launch at login and proxy" and "Limits" both say the password is in plain text in `desktop.json`.
- [ ] **Step 4: Run** the three packages and `build/wasm-imports.sh`. Expected: PASS, the script silent.
- [ ] **Step 5: Commit** `git commit -m "Desktop: the proxy's password in the credential store, moved out of desktop.json once"`

---

### Task T10a: The README

**Files:**
- Modify: `README.md` ("Where the data comes from", "Your own data feed (optional)", which tells people to write `data/feeds.json`, and "Open it from another machine"), `docs/data-sources.md` (the new providers)

- [ ] **Step 1: Write** where keys are kept on each system, the macOS trade-off the data design states (any program of the same user can read them), `tradecraft keys set|list|remove|test`, the `TC_KEY_<PROVIDER>_<FIELD>` variables for servers, that `feeds.json` is imported once, and one line per new provider on what its free key adds, with its sign-up link and whether its terms are personal-use only; Upstox's redirect address to register; Angel One's daily TOTP code; the SEC contact; that two installs on one key share its quota.
- [ ] **Step 2: Check** `tradecraft keys list` and `tradecraft keys set finnhub` with a test key on a temp `-home`; `curl …/api/sources` shows it masked.
- [ ] **Step 3: Commit** `git commit -m "README: keys and the new free sources"`

## Self-review notes

- **Checked in the code** (2026-12-15, PR 1's branch): `providers.feedConfig` and `FeedsFile`; `source`, `keyed`, `planOf`, `ChainForTf` and `classOf`; `search.go`'s `lookups`; `server.hostOnly` and `fromHost`; where `usage.json` is opened; `cmd/tradecraft/main.go`'s flag handling; `cli.Local.setup` and `internal/cli/commands.go`'s table.
- The Settings screen is PR 12's; until then `tradecraft keys` is how keys are added.
