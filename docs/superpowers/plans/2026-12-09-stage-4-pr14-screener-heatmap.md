# Stage 4, PR 14: The Screener and Heatmap Pages Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** TradingView's screener and heatmap as pages: the rail's Screeners button opens its menu (Stock Screener, ETF Screener, Crypto Pairs Screener; the heatmaps); the screener page has its market switch, filter pills, column-set tabs, a sortable table of thousands of rows, saved screens, and our "Custom condition" pill that keeps today's rule scan; the heatmap page groups by sector, sizes by market cap, colours by change, and opens a symbol's chart on a click. Each page is a tab on the desktop and an address in the browser; the rail's overlay shows the stock screener over a chart tab.

**Architecture:** Both are `internal/desktop/pages` kinds in their own packages, `pages/screener` and `pages/heatmap`, on the wasm allowed list, reading `market.Source` from their `Env`. The screener keeps its query (`market.ScreenQuery`) as its state, asks `Screen` with a page of rows at a time as the table scrolls, and keeps saved screens in `state.json`'s `screens`. The heatmap lays out tiles with a squarified treemap in `pages/heatmap/treemap.go` (pure geometry) and draws them in one op list rebuilt only when the data or size changes.

**Tech Stack:** Go 1.27.1, the kit (table, menus, pills from the kit's buttons), PR 7's pages and rail registry, `market.Source` (PR 5).

**Spec:** overview decisions 2, 17, 18; data design "Panels and other features" (screener and heatmap rows), "Gaps by stage" (the keyless crypto heatmap budget); measurements 6.3 (the rail's Screeners), 32 (the menu, the screener page, the heatmap page), [D4] (pages in tabs); today's `panels.js` (`renderScreener`, the rule scan, `renderHeatmap`, `drawHeatmap`); overview "Performance budgets".

> **Refreshed 2026-12-15** against `main` at `eb48466e` (stage 3 PRs 1 to 8, 10 and 11 merged) and PR 1's branch at `d2b39df5`. What changed:
>
> - A page tab has no shell, so its `Env` is filled by `cmd/tradecraft-desktop` from the process's state; only the overlay's comes from a shell. T60.
> - A row's click goes through the last chart tab's `setSymbol`, with its layout's sync, its colour tag and its replay. T61.
> - Tabs coming back at launch is tested in `cmd/tradecraft-desktop`, where tabs are. T63.
> - The overlay is per tab. T63.

## Global Constraints

The overview's apply. For this PR:

- Branch `app/stage-4-14-screener-heatmap`, cut from `main` once PR 13 has merged (track C).
- **Columns a market's source can't fill aren't shown;** a filter on such a column isn't offered.
- **A page that isn't shown asks nothing** (a hidden tab, a page navigated away from).
- The table's sort and scroll stay within one frame budget at 6,000 rows ("Performance budgets").
- The page's numbers follow section 32; what couldn't be measured is (P) in the code and listed in the pull request.

## Review Focus

- **A filter that leaves nothing.** Expected: the table says no symbol matches and offers to clear the filters (our words), never a blank page. Task T61 `TestNoMatchSaysSo`.
- **A screen saved with a column a later version renames or a market without it.** Expected: the screen opens with what it can and keeps the rest in its saved form. Task T60 `TestASavedScreenKeepsWhatItCantShow`.
- **The heatmap at a tiny window** (a page in a phone's width). Expected: small tiles drop their labels, then their change, never overflow; groups keep their names while there is room. Task T62 `TestSmallTilesDropTheirLabels`.
- **Crypto heatmap without a CoinGecko key, opened often.** Expected: at most one refresh every 10 minutes (data design), the page saying when the data is from. Task T62 `TestTheCryptoMapRefreshesAtMostEveryTenMinutes`.

---

### Task T60: The screener's query, filters and saved screens

**Files:**
- Create: `internal/desktop/pages/screener/query.go`, `query_test.go`, `filters.go`, `filters_test.go`, `screens.go`, `screens_test.go`
- Modify: `internal/desktop/pages/pages.go` (`Env.View`, `Env.Update`)

**Interfaces:**
- Consumes: `market.ScreenQuery`, `ScreenFilter`, `Column`, `state.State.Screens` through `Env.View` and `Env.Update` (two fields this task adds to T27's `Env`: `View(func(*state.State))` and `Update(func(*state.State))`, which whoever makes the `Env` fills: the shell for its overlay and the page's router, and `cmd/tradecraft-desktop` from the process's `state.Store` for a page tab, which has no shell; with the shell's `Origin`), `backtest`'s rule format for the custom condition.
- Produces:

```go
type filterDef struct{ Column, Name string; Ops []string; Presets []preset } // the pill's menu, P until TM1
type screen struct{ ID, Name, Market string; Filters []market.ScreenFilter; Columns []string; Tab, Sort string; Desc bool; Extra map[string]json.RawMessage }
func defaultScreen(market string) screen // TradingView's default columns per market, those a source fills
func (s screen) query(offset, limit int) market.ScreenQuery
```

- [ ] **Step 1: Read** section 32's screener rows: markets, pills and their menus, column-set tabs and their columns.
- [ ] **Step 2: Write the failing tests:** `TestDefaultScreensPerMarket` (only columns the market's source fills); `TestAPillsMenuBuildsAFilter` (Market cap > 10B; Change % between −2 and 2); `TestTheCustomConditionPill` (today's rule format; the same result as `/api/scan` for `rsi < 30`); `TestColumnTabsSwitchColumns`; `TestSaveAndOpenAScreen` (one `Update` of `screens`); `TestASavedScreenKeepsWhatItCantShow`.
- [ ] **Step 3: Run** `go test ./internal/desktop/pages/screener/`. Expected: FAIL.
- [ ] **Step 4: Implement.**
- [ ] **Step 5: Run** the package and `build/wasm-imports.sh` (PR 7 allowed `internal/desktop/pages/...`). Expected: PASS.
- [ ] **Step 6: Commit** `git commit -m "Screener: its query, TradingView's filter pills, our custom condition and saved screens"`

---

### Task T61: The screener page

**Files:**
- Create: `internal/desktop/pages/screener/page.go`, `page_test.go`, `table.go`, `table_test.go`, `perf_test.go`

**Interfaces:**
- Consumes: `pages.Register("/screener/", …)` (and `/screener/etf/`, `/screener/crypto-pairs/`), `market.Source.Screen`, `Env.Open`, the kit's table and menus, `pages.FreshMark` (PR 12) for rows, `pages.MissingView` (PR 7).
- `Env.Open` shows the symbol on the last chart tab used: its shell's `setSymbol`, which changes the active chart and follows the layout's symbol sync and the tab's colour tag, and ends a replay that runs there (`replayInUpdate`).
- Produces: `type page struct{ /* screen, rows, table */ }`.

- [ ] **Step 1: Read** section 32's page rows (sizes, fonts, the header row, a row's cells, sorting arrows, the address, what a row click does).
- [ ] **Step 2: Write the failing tests:** `TestThePagesHead` (the screen's name with its menu, the market switch, the pills row, the tabs row); `TestTheTablesHeaderAndRows` (section 32's sizes; prices in the symbol's decimals, percents signed and coloured, market cap as 1.2T, 340B); `TestSortingByAColumn` (a header click asks the source sorted; again reverses); `TestScrollingAsksTheNextRows`; `TestARowClickOpensTheChart` (`Env.Open` with the symbol); `TestNoMatchSaysSo`; `TestAMissingMarketSaysWhy` (India's 500 without Upstox: 100 rows and the line naming Upstox); `TestTheFreshnessLine` (when the data is from, and the source); `TestSortingSixThousandRows` (in memory, under 20 ms); `TestScrollingSixThousandRowsStaysInAFrame` (p99 at most 8 ms over 120 frames); goldens: US stocks and crypto pairs, both themes.
- [ ] **Step 3: Run** `go test ./internal/desktop/pages/... -run 'PagesHead|TablesHeader|SortingByA|ScrollingAsks|RowClickOpens|NoMatch|MissingMarket|FreshnessLine|SixThousand'`. Expected: FAIL.
- [ ] **Step 4: Implement.**
- [ ] **Step 5: Run** the packages; draw the goldens in CI. Expected: PASS.
- [ ] **Step 6: Commit** `git commit -m "Screener: the page with its table, sorting, paging and missing markets said"`

---

### Task T62: The heatmap page

**Files:**
- Create: `internal/desktop/pages/heatmap/page.go`, `page_test.go`, `treemap.go`, `treemap_test.go`, `colors.go`

**Interfaces:**
- Consumes: `pages.Register("/heatmap/stock/", …)`, `/heatmap/crypto/`, `market.Source.Heatmap`, `Env.Open`.
- Produces:

```go
type rect struct{ X, Y, W, H float64 }
// squarify lays out values (largest first) in r, keeping tiles near square (Bruls, Huizing and van Wijk).
func squarify(values []float64, r rect) []rect
// colorFor is the tile's colour for a change: one of seven discrete steps, not a blend (measured, section 32.10):
// ≤ −3 % #991f29, −2 % #f23645, −1 % #f77c80, 0 % #c9c9c9, +1 % #42bd7f, +2 % #089950, ≥ +3 % #056636 (light);
// the crypto map's steps at ±3, 8 and 13 %. The dark theme's colours are (P).
func colorFor(change float64, dark bool) color.NRGBA
```

- [ ] **Step 1: Read** section 32's heatmap rows.
- [ ] **Step 2: Write the failing tests:** `TestSquarifyFillsTheRect` (areas proportional within 0.1%, no overlap, inside `r`); `TestSquarifyKeepsTilesNearSquare` (worst aspect ratio under 3 for 500 values from a power law); `TestGroupsThenTiles` (sectors laid out first, then stocks inside each, the group's name on its top strip); `TestTheColourScale`; `TestSmallTilesDropTheirLabels`; `TestTheHoverCard` (symbol, price, the size's and the colour's values, in a dark card at the map's bottom centre, not at the pointer, measured, section 32.10); `TestATileClickOpensTheChart`; `TestTheUSMapSaysItIsTheLargestFiveHundred` (decision 18's line); `TestTheCryptoMapRefreshesAtMostEveryTenMinutes`; `TestCoinGeckoAttributionOnTheCryptoMap`; `TestTheTreemapLaysOutFiveHundredTiles` (under 4 ms); goldens: US and crypto, both themes.
- [ ] **Step 3: Run** `go test ./internal/desktop/pages/heatmap/`. Expected: FAIL.
- [ ] **Step 4: Implement.**
- [ ] **Step 5: Run** the package; draw the goldens in CI. Expected: PASS.
- [ ] **Step 6: Commit** `git commit -m "Heatmap: the page with sectors, a squarified treemap and TradingView's colour scale"`

---

### Task T63: The Screeners button, and the checks

**Files:**
- Create: `internal/desktop/shell/screeners.go`, `screeners_test.go`, `internal/desktop/icons/src/rail-screeners.svg`, `golden_cases_pages_test.go`, `golden_pages_test.go` (the `golden` tag's half), `exit_pages_test.go`, `cmd/tradecraft-desktop/exit_pages_test.go`

**Interfaces:**
- Consumes: `addRailPage` (order 50, `Overlay: true`: the button opens the stock screener in the overlay panel, whose title's menu switches to the ETF and crypto-pair screeners, measured, section 32.4 and 32.5; the heatmaps are reached from the main menu and their addresses, P), `Config.OpenPage`.
- The overlay belongs to the shell it was opened in, so each desktop tab has its own; a hidden tab's asks nothing. Its rows set the active chart's symbol.
- Produces: nothing new to call.

- [ ] **Step 1: Write the failing tests:** `TestTheScreenersButtonOpensTheOverlay` (measured, section 32.4); `TestAnOverlayRowSetsTheChartsSymbol` (measured, section 32.5); `TestAMenuRowOpensItsPage` (the desktop: a tab with the page's title; the page: its address); `TestExitPages` (open the stock screener, add two filters, sort, save the screen, open a row's chart; open both heatmaps and click a tile; reload on the same store: the screen is saved; in `cmd/tradecraft-desktop`, where the tabs are: the page tabs come back at launch, beside chart tabs bound to their layouts; today's browser version's fixture keeps `screens`).
- [ ] **Step 2: Run** `go test ./internal/desktop/shell/ -run 'ScreenersButtonOpens|OverlayRowSets|MenuRowOpensItsPage|ExitPages'` and `go test ./cmd/tradecraft-desktop/ -run ExitPages`. Expected: FAIL.
- [ ] **Step 3: Implement;** `go generate ./internal/desktop/icons`; draw the goldens in CI and look at each.
- [ ] **Step 4: Compare** the menu, the screener page and both heatmaps with tradingview.com in both themes (section 32), and the desktop's tabs with TradingView Desktop ([D4]); list what differs in the pull request, with a few symbols' technical ratings against the screener's.
- [ ] **Step 5: Commit** `git commit -m "Screeners: the rail's menu, golden images and exit checks"`

---

### Task T63a: The README

**Files:**
- Modify: `README.md` ("What's in it": Screener and Heatmap; "Desktop app (preview)": pages)

- [ ] **Step 1: Write** the screeners and heatmaps by market, the filters and the custom condition, saved screens, that pages open in a tab on the desktop and at their address in the browser, and what each free key adds to them.
- [ ] **Step 2: Check** each on a temp `-home` and `-port 0`, and `/app/screener/` typed in the browser.
- [ ] **Step 3: Commit** `git commit -m "README: the screener and heatmap pages"`

## Self-review notes

- **Checked in the code:** today's screener's universes (`crypto`, `us`, `etf`, `india`) and the rule scan through `/api/scan`; today's heatmap (US 200 by sector, crypto 100, size by cap or volume, colour by change).
- **Checked in the code (2026-12-15):** `cmd/tradecraft-desktop/windows.go` (`deskTab` has a layout and a shell made when it is first shown; `TabPrefs` has a layout and a colour), `exit_tabs_test.go`, `setSymbol`, `syncSymbol`, `replayInUpdate`, `web/js/panels.js`' `renderScreener` and `drawHeatmap`.
- The badge letters and the missing-data look are in `internal/desktop/pages` (PRs 7 and 12) because pages can't import the shell.
