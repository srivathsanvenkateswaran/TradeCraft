# Stage 4, PR 15: News, Calendars, Events on the Chart and Financials Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** News Flow as a page; the Calendars panel in the rail with economic, earnings, dividend and IPO calendars; events on the chart's time scale as Settings › Events turns them on (economic events, latest news, earnings, dividends, splits) with their cards; financials drawn on the chart as indicators from the Indicators dialog's Financials source; and a symbol's financials page with its statements. Today's browser version's News, Calendar and Financials tabs are covered.

**Architecture:** News Flow (`pages/newsflow`) and the financials page (`pages/financials`) are page kinds. The Calendars panel is a rail page in the shell. Events are fetched per slot, matched by the slot's id, for its symbol and visible range through `market.Source.Events` (and the calendar for economic events), drawn by the chart's time-events layer, which this PR draws in `chart/timeevents.go`. A financial study is a study with id `fin:<metric>`; the studies' runner asks `MetricSeries` instead of computing, and steps the points onto the chart's bars by report date.

**Tech Stack:** Go 1.27.1, the kit, PR 7's pages, rail, picker and Settings registries, `Chart.SetTimeEvents`, `market.Source` (PR 5), the headline rows of PR 13.

**Spec:** overview decisions 19 to 22, H3; parity design row "Financials drawn on the chart"; data design "Panels and other features" (news, calendars, fundamentals), decision 8 (India); measurements 23.7 (Settings › Events), 8.5 (the Indicators dialog), 17 (indicator panes), 32 (News Flow, the Calendars page, events' marks and cards, the Financials source), [A4] (a financial study on the chart); today's `research.js` (`renderNews`, `renderFinancials`), `panels.js` (`renderCalendar`).

> **Refreshed 2026-12-15** against `main` at `eb48466e` (stage 3 PRs 1 to 8, 10 and 11 merged) and PR 1's branch at `d2b39df5`. What changed:
>
> - Events are kept per slot and asked for once per symbol and range across the grid; a hidden tab asks nothing. T67.
> - In replay no event and no reported figure after the cut shows, and a financial study doesn't make a step wait for a request. T67, T68.
> - The visible range comes from `Chart.VisibleSpan`, in shifted time. T67.
> - The Calendars panel is per tab and takes its zone from the active chart. T66.

## Global Constraints

The overview's apply. For this PR:

- Branch `app/stage-4-15-news-calendars-financials`, cut from `main` once PR 14 and PR 8 have merged (track C; PR 8 for `openAlertDialog` and `alertseed.go`, which T67 adds `seedFromEarnings` to).
- **Headlines link out** (decision 19); no article text is fetched or kept.
- A financial study is saved, synced and templated as any study is; today's browser version keeps it as an indicator it doesn't know.
- Events are fetched for the visible range and a margin, at most once per symbol and range per five minutes (news) or an hour (calendars), as the reference cache's lifetimes.

## Review Focus

- **Many events on one bar** (an FOMC day with five releases). Expected: one mark with a count, the card listing them, as TradingView stacks them (P until TM1). Task T67 `TestEventsOnOneBarStack`.
- **A financial study on a crypto or Indian symbol.** Expected: the Financials source shows what the symbol has (coins: market cap, supply) or says nothing is available and why; adding nothing writes nothing. Task T68 `TestFinancialsForASymbolWithout`.
- **A fiscal quarter's figure restated.** Expected: the study draws the latest filing's figure for the period (T18's rule). Task T68 `TestARestatedQuarterDrawsTheLatest`.
- **The economic calendar across a week boundary** (Forex Factory holds this week only). Expected: next week's rows say they aren't available yet, FRED's release dates fill what they can. Task T66 `TestNextWeekSaysWhatIsMissing`.

---

### Task T64: Headlines, linked out

**Files:**
- Create: `internal/desktop/pages/headlines.go`, `headlines_test.go`
- Modify: `internal/desktop/shell/headlines.go` (PR 13's rows call these)

**Interfaces:**
- Consumes: `Env.OpenURL` (PR 7).
- Produces: `func HeadlineRow(gtx layout.Context, th *kit.Theme, it market.NewsItem, now time.Time) layout.Dimensions`.

- [ ] **Step 1: Read** section 32's headline row and card.
- [ ] **Step 2: Write the failing tests:** `TestAHeadlineRow` (title, source, age as "3h", P from section 32); `TestAClickOpensThePublisher` (the URL passed to `OpenURL`, nothing fetched); `TestOnlyHTTPLinksOpen` (a `javascript:` or `file:` URL from a feed isn't opened).
- [ ] **Step 3: Run** `go test ./internal/desktop/pages/ -run 'HeadlineRow|ClickOpensThePublisher|OnlyHTTPLinks'`. Expected: FAIL.
- [ ] **Step 4: Implement.**
- [ ] **Step 5: Run** the packages. Expected: PASS.
- [ ] **Step 6: Commit** `git commit -m "News: headline rows that open the publisher's page"`

---

### Task T65: News Flow

**Files:**
- Create: `internal/desktop/pages/newsflow/page.go`, `page_test.go`

**Interfaces:**
- Consumes: `pages.Register("/news-flow/", …)`, `market.Source.News`, `HeadlineRow`, `MissingView`.
- Produces: `type page struct{ /* filters, items */ }`.

- [ ] **Step 1: Read** section 32's News Flow rows.
- [ ] **Step 2: Write the failing tests:** `TestNewsFlowsFilters` (the categories our sources have: crypto, stocks, the watchlist's symbols, P until TM1); `TestNewerFirstAndMoreOnScroll`; `TestAFilterWithoutASourceSaysWhy` (India); `TestASymbolFilterFromTheDetails` (PR 13's "More news" opens it filtered); goldens, both themes.
- [ ] **Step 3: Run** `go test ./internal/desktop/pages/newsflow/`. Expected: FAIL.
- [ ] **Step 4: Implement.**
- [ ] **Step 5: Run** the package; draw the goldens in CI. Expected: PASS.
- [ ] **Step 6: Commit** `git commit -m "News Flow: the news page with its filters"`

---

### Task T66: The Calendars panel

**Files:**
- Create: `internal/desktop/shell/calendars.go`, `calendars_test.go`, `internal/desktop/icons/src/rail-calendars.svg`

**Interfaces:**
- Consumes: `addRailPage` (order 80, "Calendars", `Overlay: true`: the overlay panel, measured, section 32.6), `market.Source.Calendar`, `missingView`.
- The panel is each tab's own; the chart's zone is the active chart's (`s.cur().shown.UTC`).
- Produces: `type calendarsPage struct{ /* kind, range, filters */ }`.

- [ ] **Step 1: Read** section 32's Calendars rows into the test's table.
- [ ] **Step 2: Write the failing tests:** `TestTheFourKinds` (Economic, Earnings, Dividends, IPO tabs); `TestCalendarTimesFollowTheChartsZone` (UTC on a new install; a chart saved before stage 2 keeps local time until the first change of zone; from stage 2's code); `TestEconomicRows` (62 high: time in the chart's zone, the next one in a red badge, country, three-bar importance mark, title; Actual, Forecast, Prior, the actual in the text colour at 600, measured, section 32.6); `TestTheFilterMenu` (Primary listing, Only high importance, Categories, Countries… with G20 by default, Timezone, measured, section 32.6); `TestEarningsWithEstimates` (EPS estimate and actual, revenue, with a Finnhub key; without, Nasdaq's columns only); `TestWatchlistOnlyFilter` (today's browser's "mine" switch, kept as TradingView's watchlist filter, P); `TestIPOsWithoutAKeySayWhy`; `TestNextWeekSaysWhatIsMissing`; `TestARowsSymbolOpensItsChart`; goldens: each kind, both themes.
- [ ] **Step 3: Run** `go test ./internal/desktop/shell/ -run 'FourKinds|CalendarTimesFollow|EconomicRows|TheFilterMenu|EarningsWithEstimates|WatchlistOnlyFilter|IPOsWithout|NextWeekSays|RowsSymbolOpens'`. Expected: FAIL.
- [ ] **Step 4: Implement;** `go generate ./internal/desktop/icons`.
- [ ] **Step 5: Run** the package; draw the goldens in CI. Expected: PASS.
- [ ] **Step 6: Commit** `git commit -m "Calendars: economic, earnings, dividends and IPOs in the rail"`

---

### Task T67: Events on the chart and Settings › Events

**Files:**
- Create: `internal/desktop/shell/chartevents.go`, `chartevents_test.go`, `settings_events.go`, `settings_events_test.go`
- Modify: `internal/desktop/chart/timeevents.go` (PR 7's stub: draws the marks on the time scale's strip and their hover card), `timeevents_test.go`, `internal/desktop/shell/alertseed.go` (PR 8's seeds: `seedFromEarnings` joins them here, with the mark it seeds from), `internal/desktop/shell/slot.go` (the slot's `events`: made in `newSlot`, stopped in `closeSlot`)

**Interfaces:**
- Consumes: `addSettingsSection` (Events, 80), `state.EventSettings`, `market.Source.Events` and `Calendar`, `Chart.SetTimeEvents`, `TimeEventHover`, the slot's visible range (`Chart.VisibleSpan`, in the time axis' time: less `Data.Shift` for UTC), `openAlertDialog` (PR 8).
- Two charts of one symbol ask once: the answers are the shell's, by symbol and range, and each slot draws those in its view. A symbol change drops the old symbol's marks in the same frame. A hidden tab and a chart behind a maximized one ask nothing. Compares have no events.
- A chart in replay shows no event after its cut's moment, future economic events included (P); News notification is about the present and goes on. Its toast shows in a window's shown tab only (PR 8, T35).
- Produces: `type chartEvents struct{ /* per slot: fetched ranges, events */ }`, `func (s *Shell) seedFromEarnings(sl *slot, figure string) alertSeed` // figure is "eps" or "revenue"; the Earnings mark's card calls it and opens the dialog with its seed (decision 22, from TradingView's help pages, section 34.3)

Settings › Events (H3, section 23.7): ☐ Ideas isn't built; ☑ Economic events, under it ☑ Only future events and ☐ Events breaks ■; ☑ Latest news; ☐ News notification. Earnings, dividends and splits as TradingView's marks on the time scale (the series keeps `esdShowEarnings`, `esdShowDividends`, `esdShowSplits` and `showLastNews`, measured, section 32.7; where TradingView offers those switches wasn't seen, so they stay on for stocks, P).

- [ ] **Step 1: Read** section 32's events rows.
- [ ] **Step 2: Write the failing tests:** `chart`: `TestTimeEventMarks` (measured, section 32.7: earnings a hexagon about 24 × 26 with E, stroked 1.5 in the beat or miss colour; dividends a ring of radius 9.5, 2 dp #2962ff, with D on a disc of 11.5 in the pane's colour; news a ring of 9.8 in #9c27b0 / #ab47bc; centred 12.5 above the time scale's top; splits P), `TestEventsOnOneBarStack`, `TestAClickOpensTheCard` (a click, not a hover, measured, section 32.7); `shell`: `TestEarningsDividendsSplitsOnAStock` (from a recorded `Events`); `TestSeedFromAnEarningsMark` (the symbol and figure, no financial operand); `TestAnEarningsMarkOpensAnEarningsAlert` (the earnings card's alert action for a figure calls `seedFromEarnings` with that figure and opens the dialog on its seed, from TradingView's help pages, section 34.3); `TestEconomicEventsOnlyFuture`; `TestEventsBreaksDrawVerticalLines` (in their colour); `TestLatestNewsMarks`; `TestNewsNotification` (a new headline for the chart's symbol: a toast); `TestEventsFetchedOncePerRange` (two charts of AAPL: one request); `TestAnAnswerLandsOnItsOwnChart`; `TestNoEventAfterTheReplaysCut`; `TestSettingsEventsRows`; goldens: AAPL with earnings, a dividend and economic events, both themes.
- [ ] **Step 3: Run** `go test ./internal/desktop/chart/ ./internal/desktop/shell/ -run 'TimeEventMarks|OneBarStack|ClickOpensTheCard|EarningsDividendsSplits|SeedFromAnEarningsMark|EarningsMarkOpens|EconomicEventsOnly|EventsBreaks|LatestNewsMarks|NewsNotification|FetchedOncePerRange|LandsOnItsOwnChart|AfterTheReplaysCut|SettingsEventsRows'`. Expected: FAIL.
- [ ] **Step 4: Implement,** and wire the Earnings mark's card to `seedFromEarnings` and `openAlertDialog` (PR 8's dialog takes the seed as built there).
- [ ] **Step 5: Run** the packages; draw the goldens in CI. Expected: PASS.
- [ ] **Step 6: Commit** `git commit -m "Events: earnings, dividends, splits, economic events and news on the time scale, and Settings › Events"`

---

### Task T68: Financials on the chart and their page, and the checks

**Files:**
- Create: `internal/desktop/shell/financials.go`, `financials_test.go`, `internal/desktop/pages/financials/page.go`, `page_test.go`, `addr.go`, `addr_test.go`, `golden_cases_news_test.go`, `golden_news_test.go` (the `golden` tag's half), `exit_news_test.go`

**Interfaces:**
- Consumes: `addStudyKind` (`fin:`: `Run` asks `MetricSeries` and steps it onto the bars; `Def` gives its period input, FQ, FY or TTM, so the usual settings dialog shows it), `addPickerSource` (Built-In › Fundamentals with tabs Income statement, Balance sheet, Cash flow, Statistics, Forecasts, measured, section 32.13; rows 32 high under "Metric name"; the symbol's `Metrics`), `market.Source.MetricSeries`, `Financials`, `pages.Register("/symbols/", …)` (the financials-overview address), PR 13's details ("More financials" opens it), the alert dialog's operand list (PR 8 reads `Metrics` itself; nothing here).
- A study is added with `changeIndicators`, to the active chart's pane in the window's layout. In replay it is one of the studies a step waits for (`tryApply`), so its points are asked for once and kept: a step only steps them onto the cut bars, and no figure reported after the cut shows.
- The page's address has the real exchange, as TradingView's: `US:AAPL` is `/symbols/NASDAQ-AAPL/…` (overview decision 2, ruled by the orchestrator, 2026-12-15). The exchange is `Details.Exchange`, which comes from search's catalogue (Nasdaq's listing), in TradingView's short form (a listing's `NASDAQ-GS` is `NASDAQ`). Read back, `NASDAQ`, `NYSE`, `AMEX` and the other US exchanges are `US:`, since `Resolve` would take `NASDAQ:AAPL` for another symbol; every other exchange is the id's own (`BINANCE-BTCUSDT`). `US-AAPL` opens the same page, whose address changes to the real one once the exchange is known, and stays while it isn't.
- Produces: `func Addr(symbol, exchange string) string`, `func SymbolOf(addr string) (symbol string, ok bool)`, `type financialsSource struct{}`, `func stepMetric(bars []series.Candle, pts []market.MetricPoint) []float64`.

- [ ] **Step 1: Read** section 32's Financials source and [A4]'s financial study rows.
- [ ] **Step 2: Write the failing tests:** `TestTheFinancialsSourceListsCategories`; `TestAddingAMetricIsOneUpdate` (a study `fin:total_revenue` with `period` FQ); `TestAFinancialStudyStepsAtReportDates` (`stepMetric`: each bar takes the last report on or before it; before the first, nothing drawn); `TestItsPaneAndLegend` (its own pane, columns as [A4], the legend's value with its unit and fiscal label); `TestChangingThePeriod` (FQ to FY in its settings: one `Update`, the series asked again); `TestARestatedQuarterDrawsTheLatest`; `TestAReplayStepAsksNothing`; `TestFinancialsForASymbolWithout`; `TestAddressesHaveTheRealExchange` (`US:AAPL` on Nasdaq and a NYSE stock, there and back); `TestUSAAPLRedirects` (the address becomes `NASDAQ-AAPL`, with no extra step for Back); `TestAnUnknownExchangeKeepsUS`; `TestTheFinancialsPage` (`/symbols/NASDAQ-AAPL/financials-overview/`: income statement, balance sheet, cash flow and statistics, annual and quarterly, the source and freshness; a coin's: CoinGecko's figures with its attribution); `TestExitNews` (open News Flow and a headline, the Calendars panel's four kinds, turn each event kind on and off, add Total revenue and EPS to AAPL, open the financials page; reload on the same store: the same; today's browser version keeps the `fin:` studies); goldens: AAPL with Total revenue, the financials page, both themes.
- [ ] **Step 3: Run** `go test ./internal/desktop/shell/ ./internal/desktop/pages/financials/ -run 'FinancialsSource|AddingAMetric|StepsAtReportDates|ItsPaneAndLegend|ChangingThePeriod|RestatedQuarter|ReplayStepAsksNothing|FinancialsForASymbol|RealExchange|USAAPLRedirects|UnknownExchange|TheFinancialsPage|ExitNews'`. Expected: FAIL.
- [ ] **Step 4: Implement;** draw the goldens in CI and look at each.
- [ ] **Step 5: Compare** News Flow, the Calendars page, events on the chart, a financial study and the financials page with tradingview.com in both themes (section 32, [A4]); list what differs in the pull request.
- [ ] **Step 6: Commit** `git commit -m "Financials on the chart and their page, with golden images and exit checks"`

---

### Task T68a: The README

**Files:**
- Modify: `README.md` ("What's in it": Calendars, News and financials; "Desktop app (preview)")

- [ ] **Step 1: Write** News Flow, the Calendars panel, events on the chart and their settings, financial indicators and the financials page; which markets have what, and what a Finnhub, FRED or SEC contact adds.
- [ ] **Step 2: Check** each on a temp `-home` and `-port 0`.
- [ ] **Step 3: Commit** `git commit -m "README: news, calendars, events and financials"`

## Self-review notes

- **Checked in the code:** today's news (`GetNews`, crypto RSS and Nasdaq), calendars (`/api/calendar`, `/api/earnings`, `/api/dividends` for five days), financials (`GetFinancials` with annual and quarterly, coins' stats) as today's browser shows them; stage 1b's studies' runner and pane placement.
- **Checked in the code (2026-12-15):** `slot.go`, `studies.go`' `startRun`, `replay.go`'s `tryApply` and `replayRun`, `chart/timerange.go`, `hidden.go`, `drawings.go`' `ChartMenu`; `webapp.Handler` serves only `/app` and `/app/chart/<id>/` until PR 7.
- `pages/financials` registers `/symbols/` for the financials-overview address only; other symbol pages TradingView has aren't built.
