# Stage 4, PR 12: Settings › Data and Freshness on Screen Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** The Settings dialog gets our Data section, on both surfaces: a row per provider grouped by asset class with what its key adds, sign-up link, fields, Test, Remove, quota use, personal-use and attribution notes, Upstox's login with the paste fallback, the SEC contact, the pairing code and paired browsers on the host; keys are typed only on the host. The legend and the watchlist show TradingView's freshness badge with our tooltip that names the source, the reason and the key that would fix it; the legend shows the market-status icon; extended hours and ADJ work; a chart that can't load says what it tried in plain words; CoinGecko's and FRED's notices are shown where their data is.

**Architecture:** `dataSection` registers through `addSettingsSection` (order 90, after TradingView's) and reads `SourcesData` (desktop in process, page over `/api/sources`). `freshBadge` draws from a chart's or quote's `series.Freshness` and is used by the legend (a hook in stage 1b's legend rows for a mark after the symbol) and the watchlist row. `marketStatus` reads `internal/sessions` in the shell, so it changes on time with no request. Settings and the badges are each tab's shell's; keys, pairing and quotas are the process's, and every open tab's section is told of a change. Extended hours ask the bars chain with pre- and post-market (Yahoo `includePrePost`, Alpaca IEX) and the chart shades those bars; ADJ applies the symbol's dividends to daily bars on read (data design "Adjustments").

**Tech Stack:** Go 1.27.1, the kit, PR 7's registries and `missingView`, `market.SourceRow`, `internal/sessions`, the legend (stage 1b, 3), the watchlist rows (stage 1b).

**Spec:** data design, "Keys: the settings screen" (the sketch, the rows' rules, Upstox and Angel One, SEC contact, "The web page never holds a key"), "On screen, as TradingView does it", "Missing data", "Pairing" (the host's Settings), "Terms and attribution"; items 6, 7 and 11 of "What stage 4's plan takes from this"; overview decisions 30 to 32, H8; measurements 6.1 (the data-mode letter), 7 (legend), 9 (ADJ), 14 (the chart's messages), 23 (the Settings dialog), 32 (the badge, its tooltip, the market-status icon, extended hours, ADJ).

> **Refreshed 2026-12-15** against `main` at `eb48466e` (stage 3 PRs 1 to 8, 10 and 11 merged) and PR 1's branch at `d2b39df5`. What changed:
>
> - `shell.Data`'s calls have no place for extended hours, and six paths load bars since stage 3 (a load, a reload, older pages, compares, replay's pages, the live poll). T54 carries the option in the context and names the files.
> - A toggle of ADJ or extended hours reloads every chart and compare in every tab; `loadKey` gets both. T54.
> - Freshness is kept per slot and per compare; `chart.Data` and PR 1's `providers.Quote` don't carry it. T52 lists the eight kinds PR 1 has.
> - CoinGecko's notice uses PR 1's declared words; the main menu has no About row yet. T55.
> - Keys and pairing are the process's, the section each tab's; `Pairing`'s methods named. T51.

## Global Constraints

The overview's apply. For this PR:

- Branch `app/stage-4-12-data-settings`, cut from `main` once PR 7 has merged (track C). It uses PR 2's providers and PR 5's `sessions`, `SourceRow` and `Dividends`, all merged before PR 7.
- **A paired page never shows a key field to type in:** the rows show masked values and the sentence that keys are added on the host (our words), and the server refuses anyway.
- The badge and tooltip follow section 32; our tooltip's sentence names source, reason and fix, and its link opens Settings › Data at that provider.
- Nothing delayed, end of day or stand-in is shown without its badge, in the legend or in the watchlist.

## Review Focus

- **A key typed and tested while the network is down.** Expected: the key is stored, the row says the test couldn't reach the provider (not that the key is wrong), and a Test later succeeds. Task T51 `TestATestThatCantConnectKeepsTheKey`.
- **Upstox's login on a headless host from a paired page.** Expected: the paired page can't start it; on the host's own page the redirect fails and the paste field takes the address. Task T51 `TestUpstoxLoginOnAHeadlessHost`.
- **The market-status icon at the moment the session changes,** with no data arriving. Expected: it changes on time (a frame scheduled for the next change), not at the next price. Task T53 `TestTheIconChangesOnTime`.
- **ADJ on a symbol with no dividend source.** Expected: ADJ is shown off and disabled with a tooltip saying why (P: TradingView hides it where it doesn't apply). Task T54 `TestADJWithoutDividends`.

---

### Task T51: Settings › Data

**Files:**
- Create: `internal/desktop/shell/datasettings.go`, `datasettings_test.go`, `internal/webclient/sources.go`, `sources_test.go`, `cmd/tradecraft-desktop/sources.go`, `cmd/tradecraft-desktop/wire_sources.go`, `cmd/tradecraft-web/wire_sources.go`, `internal/desktop/icons/src/settings-data.svg`

**Interfaces:**
- Consumes: `addSettingsSection` (Data, 90), `SourcesData`, `market.SourceRow`, `market.PairedBrowser`, the kit's text fields (secret), buttons, link, progress (quota), the server's `/api/sources` and `/api/pairing` (`routesPairing`; on the desktop the `*server.Pairing` in the process: `Code`, `Browsers`, `Revoke`, which also answers how many were revoked).
- Produces: `type dataSection struct{ /* rows by class, editing, pairing */ }`.

The section follows the data design's sketch in the dialog's style (section 23): headings by asset class (US stocks, India, Forex, Crypto, Fundamentals and economics); a row's name, its one line of what it adds, its state dot and words (Works, Not set, Refused, Expired, Resting until 14:05), its fields with Test and Remove (or Save while not set), "Get a free key ↗", its quota ("312 of 1,000 today"), and when they apply the personal-use note and the attribution text; Upstox's redirect address to register and Log in again; the SEC contact field with its sentence (SEC only, never logged); for providers that count per key, that another install using the same key shares its quota (data design, "Keys aren't IP-shared", our words); Angel One's row with the day's TOTP code field and its session's expiry; FMP's row; at the end "Keys stay on this computer and go only to their own provider." and the backend ("in the login keychain", or the file with the macOS trade-off sentence). A "Network" part on the host: the pairing code with its expiry, paired browsers with last seen and Revoke, and, while any are paired, the personal-use and Binance Vision warning.

- [ ] **Step 1: Write the failing tests:** `TestTheDataSectionIsLast`; `TestRowsByClass` (Alpaca, Massive, OANDA, Finnhub, Tiingo, FRED, CoinGecko, Upstox, Angel One, FMP, SEC, in the design's groups); `TestAngelOneTakesTheDaysCode` (one `Login`, the field cleared after); `TestSharedQuotaNote`; `TestSaveTestsTheKey` (one `Set`, the row's state from its answer); `TestATestThatCantConnectKeepsTheKey`; `TestRemoveAsksAndForgets`; `TestTheQuotaShows`; `TestPersonalUseNoteForFinnhubTiingoUpstox`; `TestFREDsNoticeIsShown` (the data design's sentence, verbatim); `TestUpstoxLogInOpensTheBrowser` (the desktop opens the URL; the row waits, then shows the expiry); `TestUpstoxLoginOnAHeadlessHost` (the paste field, its exchange); `TestAPairedPageCantTypeKeys`; `TestThePairingPartOnTheHost` (the code, a browser, Revoke is one call); `TestTheWarningWhileBrowsersArePaired`; `webclient`: `TestSourcesOverHTTP`; goldens: the section with a key set and one not, the host's Network part, both themes.
- [ ] **Step 2: Run** `go test ./internal/desktop/shell/ ./internal/webclient/ -run 'DataSectionIsLast|RowsByClass|AngelOneTakes|SharedQuota|SaveTests|CantConnectKeeps|RemoveAsks|QuotaShows|PersonalUseNote|FREDsNotice|UpstoxLog|PairedPageCant|PairingPart|WarningWhile|SourcesOverHTTP'`. Expected: FAIL.
- [ ] **Step 3: Implement;** `go generate ./internal/desktop/icons`.
- [ ] **Step 4: Run** the packages and `build/wasm-imports.sh`; draw the goldens in CI. Expected: PASS.
- [ ] **Step 5: Commit** `git commit -m "Settings › Data: keys, tests, quotas, logins, the SEC contact and pairing, on the host"`

---

### Task T52: Freshness badges in the legend and the watchlist

**Files:**
- Create: `internal/desktop/pages/fresh.go`, `fresh_test.go` (pages draw the letter too), `internal/desktop/shell/freshbadge.go`, `freshbadge_test.go`
- Modify: `internal/desktop/shell/watchlist_draw.go` (the data-mode letter), `quotes.go` (quotes keep their freshness), `load.go` (`loaded` keeps the chart's), `compare_state.go` (each compare's own), `internal/providers/quotes.go` (`providers.Quote` has no freshness on PR 1's branch; take PR 3's or PR 5's if one has added it)

**Interfaces:**
- Consumes: `Chart.SetLegendExtras("fresh", …)`, `series.Chart.Freshness` (PR 1; `chart.Data` doesn't carry it, so the slot keeps it beside its bars), the quotes' freshness (`shell.Quote` gains `Fresh series.Freshness`; `/api/quotes` and `webclient` carry it, a line each), section 32's badge and tooltip.
- The kinds are PR 1's eight (`series/freshness.go`): live, live-partial, delayed, eod, indicative, not-exchange, unknown-delay, stand-in; the zero value says nothing and shows nothing.
- Each chart's badge is its own slot's, also after a reload, an older page or a resumed tab (`hidden.go`). A compare served by another source has its own mark on its legend row (P).
- Produces: in `pages`, `func FreshMark(f series.Freshness) (letter string, show bool)` and `func FreshTip(f series.Freshness) string`; the shell's `freshBadge` draws them.

H8: "D" for delayed and end of day, 700 10px #ff9800, in the watchlist (TradingView's tooltip "Quotes are delayed by N min", the details' "R" "Real-time", measured, section 32.8). In the legend TradingView shows no letter but a status pill after the symbol (measured, section 32.1): a market item and a data item, each an 18 dp icon and a 12 dp word on its colour at 15 % (light) or 20 % (dark), "10 min delayed" in #e65100 with a button in #fb8c00, and a card on click; the legend follows it with our words. The other letters (P: "R" for real-time partial is TradingView's, ours shows nothing for live and live-partial, "D" for delayed, end of day and unknown delay, "S" for stand-in, P). Tooltip (ours): "Delayed 10 minutes: CME charges for live futures data. A Massive futures key makes it live." with a link to Settings › Data at the provider.

- [ ] **Step 1: Read** section 32's badge, letters and tooltip.
- [ ] **Step 2: Write the failing tests:** `TestTheLettersByKind` (one case per `FreshKind`); `TestTheTooltipNamesSourceReasonAndFix`; `TestTheBadgeInTheLegend` (CME_MINI:NQ1!: after the symbol, as section 32.1's pill, after the symbol's title and its buttons); `TestTheLetterInTheWatchlist` (section 6.1's font and colour); `TestTheLinkOpensSettingsAtTheProvider`; `TestLiveShowsNothing`; `TestEachChartHasItsOwnBadge`; goldens: the legend and a watchlist with a delayed, a stand-in and a live row, both themes.
- [ ] **Step 3: Run** `go test ./internal/desktop/shell/ ./internal/desktop/pages/ -run 'LettersByKind|TooltipNames|BadgeInTheLegend|LetterInTheWatchlist|LinkOpensSettings|LiveShowsNothing|ItsOwnBadge'`. Expected: FAIL.
- [ ] **Step 4: Implement.**
- [ ] **Step 5: Run** the packages; draw the goldens in CI. Expected: PASS.
- [ ] **Step 6: Commit** `git commit -m "Freshness: TradingView's badge in the legend and the watchlist, with a tooltip that says why and what fixes it"`

---

### Task T53: The market-status icon, and the chart's own words for missing data

**Files:**
- Create: `internal/desktop/shell/marketstatus.go`, `marketstatus_test.go`, `internal/desktop/icons/src/status-open.svg`, `status-pre.svg`, `status-post.svg`, `status-closed.svg`, `status-holiday.svg`
- Modify: `internal/desktop/shell/settings.go` (Settings › Status line's "Open market status" row typed and shown, section 23.7: `settingsValues`, which previews and saves the dialog's values, has only Volume there), `internal/desktop/shell/load.go` (a failed load's message from the sources tried and `Missing`: `message` gives the error's text as it is)

**Interfaces:**
- Consumes: `Chart.SetLegendExtras("status", …)`, `sessions.For`, `StatusAt`, `missingView`, the chart's message card (section 14).
- The frame at the next change is asked for with `InvalidateCmd{At}`, for the soonest of the charts; a hidden tab lays nothing out and is right in its first frame. The status is the market's now, also while the chart replays (P).
- Produces: `type marketStatus struct{ /* exchange, status, next */ }`, `func (s *Shell) statusFor(symbol string, now time.Time) (market.MarketStatus, time.Time)`.

- [ ] **Step 1: Read** section 32's icon rows.
- [ ] **Step 2: Write the failing tests:** `TestTheIconPerStatus` (open #056656 "Open", pre-market #e65100 "Pre-market", closed #464646 "Closed", measured, section 32.1; post, holiday P; crypto shows "Open" in the pill, measured); `TestTheTooltipSaysWhenItChanges` ("Market open. Closes in 2 h 15 min", our words, P); `TestTheIconChangesOnTime` (a fake clock at 15:59:59 New York: a frame asked for 16:00:00, then closed); `TestOpenMarketStatusSettingHidesIt`; `TestAFailedLoadNamesWhatItTried` ("Couldn't load NSE:XYZ: Upstox (not set), Yahoo (no such symbol)", our words, section 14's card); `TestAMissingSourceOffersTheKey`; goldens, both themes.
- [ ] **Step 3: Run** `go test ./internal/desktop/shell/ -run 'IconPerStatus|TooltipSaysWhen|ChangesOnTime|OpenMarketStatusSetting|FailedLoadNames|MissingSourceOffers'`. Expected: FAIL.
- [ ] **Step 4: Implement;** `go generate ./internal/desktop/icons`.
- [ ] **Step 5: Run** the package; draw the goldens in CI. Expected: PASS.
- [ ] **Step 6: Commit** `git commit -m "Legend: the market-status icon on time, and a failed load's sources in plain words"`

---

### Task T54: Extended hours and ADJ

**Files:**
- Create: `internal/desktop/shell/adj.go`, `adj_test.go`, `extended.go`, `extended_test.go`
- Modify: `internal/desktop/shell/bottombar.go` (ADJ after the clock, section 9), the Symbol section of Settings (`settings.go`: "Extended trading hours" row, P where section 32 puts it), `internal/series` (the option, below), `internal/desktop/shell/load.go`, `olderbars.go`, `compare_state.go` and `replaypages.go` (every load asks with it, and adjusts), `internal/providers/yahoo.go` and `feeds.go` (Yahoo's two URLs have `includePrePost=false` written in and Alpaca's extended bars when asked; `noend_test.go` pins today's URLs, which stay for a request without it), `internal/server/routes_market.go` (`/api/candles?eth=1`), `internal/webclient/data.go` (passes it), `internal/desktop/chart/` (shading of out-of-session bars, a new file `sessionshade.go`)

**Interfaces:**
- Consumes: `state.Settings.ExtendedHours`, `Adjust`, `market.Source.Dividends`, `sessions.Exchange.ExtendedHours`.
- `Data.Candles` and `CandlesBefore` have no place for extended hours, and a load, a reload, an older page, a compare, a replay's page and the live feed's poll all go through them. The option travels in the context (P: `series.WithExtended(ctx)`), and is part of the cache's key and of the bar store's.
- A change of either setting loads every chart again in every tab, since the settings are the state's: `loadKey` is a symbol and an interval only, so it gets both. A compare is adjusted as the chart's symbol is (P). A replay's bars are adjusted by the dividends up to its cut (P).
- Produces: `type adjButton struct{}`, `func adjust(bars []series.Candle, divs []market.ChartEvent) []series.Candle` (back-adjusted by each dividend's ratio before its ex-date, as TradingView's help describes, P), `func (c *Chart) SetSessionShade(out []bool)`.

- [ ] **Step 1: Read** section 32's ADJ and extended-hours rows.
- [ ] **Step 2: Write the failing tests:** `TestADJTogglesAdjust` (one `Update`; daily bars of a dividend stock adjusted before the ex-date by the ratio, after it unchanged); `TestADJOnlyOnDailyAndUp` (P); `TestADJWithoutDividends`; `TestExtendedHoursAsksForPrePost` (the request has `includePrePost=true`); `TestOutOfSessionBarsAreShaded` (P: the colour from section 32); `TestExtendedHoursOffOnCrypto` (no change); `TestAToggleReloadsEveryChart` (a grid with a compare: each load asked once more, the view kept); `TestOlderBarsAreAdjustedToo`; goldens, both themes.
- [ ] **Step 3: Run** `go test ./internal/desktop/shell/ ./internal/desktop/chart/ ./internal/providers/ -run 'ADJ|ExtendedHours|OutOfSession|ToggleReloads|OlderBarsAreAdjusted'`. Expected: FAIL.
- [ ] **Step 4: Implement.**
- [ ] **Step 5: Run** the packages; draw the goldens in CI. Expected: PASS.
- [ ] **Step 6: Commit** `git commit -m "Chart: extended trading hours and ADJ, adjusting daily bars for dividends"`

---

### Task T55: Attribution, the checks

**Files:**
- Create: `internal/desktop/shell/attribution.go`, `attribution_test.go`, `golden_cases_data_test.go`, `golden_data_test.go` (the `golden` tag's half), `exit_data_test.go`
- Modify: the Data section's foot (the main menu has no About row on `main`; stage 5's PR 1 plans one); FRED symbols' notice goes in the freshness mark's tooltip

**Interfaces:**
- Consumes: `Declaration.Terms.Attribution`, answers' `Attribution`.
- Produces: `func attributionFor(source string) string`.

Where (data design, "Terms and attribution"): "Data provided by CoinGecko" (the words PR 1 declares, `declare_info.go`) with its link wherever CoinGecko's figures show (details, heatmap, coin financials); FRED's notice in Settings › Data and on FRED charts' tooltips; nothing for Binance Vision but the warning while browsers are paired; the README names Binance only as a source.

- [ ] **Step 1: Write the failing tests:** `TestCoinGeckoAttributionWhereItsDataShows` (a coin's details); `TestFREDNoticeOnAFREDChart`; `TestExitData` (set a Finnhub key on the host, test it, remove it; a paired page sees it masked and can't type one; a delayed chart's badge and tooltip; the status icon; ADJ and extended hours on and off; reload: the same; `state.json` holds no key).
- [ ] **Step 2: Run** `go test ./internal/desktop/shell/ -run 'CoinGeckoAttribution|FREDNotice|ExitData'`. Expected: FAIL.
- [ ] **Step 3: Implement;** draw the goldens in CI and look at each.
- [ ] **Step 4: Compare** the badge, the tooltip's place, the status icon and ADJ with tradingview.com in both themes (section 32); list what differs in the pull request. Settings › Data is ours and isn't compared, but sits in the dialog's measured style (section 23).
- [ ] **Step 5: Commit** `git commit -m "Attribution and terms where their data shows, golden images and exit checks"`

---

### Task T55a: The README

**Files:**
- Modify: `README.md` (the data sources' section; "Desktop app (preview)": Settings › Data; "Running a server for other machines": pairing in Settings)

- [ ] **Step 1: Write** Settings › Data (where, what each row does, that keys are typed only on the host), the badge and what its letters mean, the market-status icon, extended hours, ADJ, and the attribution lines.
- [ ] **Step 2: Check** each on a temp `-home` and `-port 0`, and from a second machine paired to it.
- [ ] **Step 3: Commit** `git commit -m "README: Settings › Data, freshness badges, market status, extended hours and ADJ"`

## Self-review notes

- **Checked against what it builds on:** PR 2's `/api/sources` and its host rule; PR 5's `sessions` and `Dividends`; the merged pairing's `/api/pairing` routes and `Pairing.Browsers`, `Revoke`; stage 1b's legend rows and the watchlist row's columns (section 6.4's TradeCraft table).
- **Checked in the code (2026-12-15):** `data.go`, `load.go`, `settings.go`, `mainmenu.go`, `olderbars.go`, `pairing.go`; on PR 1's branch `series/freshness.go`, `registry.go`, `declare_info.go`, `quotes.go`, `yahoo.go`, `noend_test.go`.
- Angel One and FMP have their rows (decision 30, after the review).
