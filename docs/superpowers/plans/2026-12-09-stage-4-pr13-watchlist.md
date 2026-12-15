# Stage 4, PR 13: The Watchlist's Details, Flags, Sections, Menus, Import and Export Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** The watchlist page becomes TradingView's "Watchlist, details, and news": under the list, the chart symbol's details (price, change, session, key stats, headlines, seasonals) behind a split handle; rows can be flagged in seven colours and flagged lists shown; `###` sections group rows; the row's right-click menu and the list's menu have their rows (Add to watchlist, Add to compare, Add alert through PR 8's registration, Add section, Upload list…, Export list…); lists import from and export to TradingView's text format.

**Architecture:** `detailsPane` asks `market.Source.Details` and `News` for the chart's symbol (cancelled when it changes) and computes seasonals from daily bars with `internal/seasonals`, a port of `web/lib/seasonals.js`. Flags are `state.WatchlistFlags` (colour → symbols), shown as a coloured mark at the row's left and as virtual lists in the list menu, as TradingView's flagged lists. Sections are entries `###NAME` in a list; the row layout draws them as section 6.4's sticky headings. Import and export go through PR 7's `Config.Files`.

**Tech Stack:** Go 1.27.1, the kit, stage 1b's watchlist (`watchlist.go`, `watchlist_draw.go`, `watchlist_dialogs.go`, `wldrag.go`), PR 7's registries, `market.Source`, `Config.Files`.

**Spec:** overview decisions 25, 26, H7; measurements 6.1 (the details pane, the row), 6.2 and 6.4 (the row menu, sections' headings, the list menu and what TradeCraft left out), 6.5 (dragging), 32 (the details' sections), [A4] (flags, sections, the list menu signed in, the file format); parity design row "Watchlist import and export"; stage 3's plan ("Add X to compare"); today's `research.js` (news), `web/lib/seasonals.js`.

> **Refreshed 2026-12-15** against `main` at `eb48466e` (stage 3 PRs 1 to 8, 10 and 11 merged) and PR 1's branch at `d2b39df5`. What changed:
>
> - The details pane follows the grid's active chart, is each tab's own and asks nothing in a hidden tab. T56.
> - No right click reaches a watchlist row on `main`: the kit's list has to report one. Click and double click have their meaning since stage 3. T57.
> - `addCompare` takes the slot and a scale. T57.
> - `###` sections sit beside All lists' headings in `wlSec`, and `internal/desktop/watch` moves entries as symbols; T58 names what changes.
>
> **Ruled by the orchestrator, 2026-12-15:** the watchlist moves off its 5-second polling onto the hub's slots. It is T77 below, a new task.

## Global Constraints

The overview's apply. For this PR:

- Branch `app/stage-4-13-watchlist`, cut from `main` once PR 12 has merged (track C).
- **Sections are skipped wherever symbols are read:** the Go side through `state.Symbols` (PR 6: alerts, the hub's subscriptions, the filler); the shell's quotes (`rebuildWatchlist`'s `syms` and `all`) and `Data.Resolve` calls through it too.
- **Today's browser version keeps working on the lists:** it skips `###` entries (a one-line patch in `web/js/watchlist.js` and the quotes it asks for) and keeps `watchlistFlags`, which it doesn't know.
- A flag, a section, a move between sections, an import: one `State.Update` each.
- The details pane asks nothing while it is collapsed or the page isn't shown, or while its tab is hidden (`Shell.Hidden`): each desktop tab has its own pane.

## Review Focus

- **A symbol in two sections, or a section with no rows.** Expected: as TradingView, a symbol is once per list (adding it again moves nothing, P until TM2); an empty section's heading stays. Task T58 `TestASymbolIsOncePerList`, `TestAnEmptySectionStays`.
- **An imported file from TradingView with symbols TradeCraft can't resolve** (`TVC:DXY`, `ECONOMICS:USGDP`). Expected: they are kept in the list as entered and shown with the "no data" mark the row gives today, not dropped; the import says how many didn't resolve. Task T58 `TestUnresolvedImportsAreKept`.
- **Flags across lists.** Expected: a flag belongs to the symbol, not the list (TradingView's flagged lists gather from every list, P until TM2). Task T57 `TestAFlagFollowsTheSymbol`.
- **Details for a symbol whose sources rest or don't exist (India's news).** Expected: each section says what is missing, the price section still shows. Task T56 `TestAMissingSectionSaysWhy`.

---

### Task T56: The details pane and its headlines

**Files:**
- Create: `internal/desktop/shell/details.go`, `details_test.go`, `headlines.go`, `headlines_test.go`
- Modify: `internal/desktop/shell/watchlist.go` (the split handle and the pane under the list), `prefs.go` (`Prefs.DetailsH`, `DetailsOpen`)

**Interfaces:**
- Consumes: `market.Source.Details`, `News`, `missingView`, `freshBadge`, `marketStatus`, `Config.OpenPage` (a headline's "More news" opens News Flow; TradingView opens a News view over the chart area with "Back to chart", measured, section 32.8: the shell does the same, its rows PR 15's), `Config.OpenURL` (PR 7).
- The chart's symbol is the active chart's (`s.cur().shown.Symbol`): making another chart of the grid active changes the pane. An answer is matched by its symbol, not by the slot. `Prefs.DetailsH` and `DetailsOpen` are in the `SharedPrefs` every tab has. In replay the pane shows the market's present figures (P).
- Produces: `type detailsPane struct{ /* symbol, details, news, seasonals */ }`, `func (s *Shell) headlineRows(items []market.NewsItem) []kit.ListRow` (PR 15's News Flow uses it).

- [ ] **Step 1: Read** section 32's details rows into the test's table (section 6.1 has the sizes measured so far).
- [ ] **Step 2: Write the failing tests:** `TestTheSplitHandle` (5 dp, `ns-resize`, at section 6.4's place; the height remembered); `TestTheHead` (ticker 600 14px, the name and exchange 12/22, the type 12/17 #8c8c8c, section 6.4); `TestThePriceAndChange` (600 28/36 with the currency 12/16; the change 600 16/24); `TestTheSessionLine` ("Market open" 13/18 #089981, from `marketStatus`); `TestKeyStats` (Volume and Avg. volume (30D), then section 32's rows the source fills); `TestHeadlinesUnderTheStats` (a row's title, source and age; a click opens the publisher's page); `TestAMissingSectionSaysWhy`; `TestTheChartsSymbolDrivesIt` (a symbol change cancels the old request); `TestAnotherActiveChartDrivesIt`; `TestNothingAskedWhileCollapsed`; `TestNothingAskedWhileTheTabIsHidden`; goldens: AAPL and BTCUSDT, both themes.
- [ ] **Step 3: Run** `go test ./internal/desktop/shell/ -run 'SplitHandle|TheHead|PriceAndChange|SessionLine|KeyStats|HeadlinesUnder|MissingSection|ChartsSymbolDrives|AnotherActiveChart|NothingAskedWhile'`. Expected: FAIL.
- [ ] **Step 4: Implement.**
- [ ] **Step 5: Run** the package; draw the goldens in CI. Expected: PASS.
- [ ] **Step 6: Commit** `git commit -m "Watchlist: the chart symbol's details and headlines under the list"`

---

### Task T57: Flags and the row's menu

**Files:**
- Create: `internal/desktop/shell/wlflags.go`, `wlflags_test.go`, `wlmenus.go`, `wlmenus_test.go`, `internal/desktop/icons/src/flag.svg`
- Modify: `internal/desktop/shell/watchlist_draw.go` (the flag's mark), `watchlist.go` (right click opens the menu; multi-select for the menu as section 6.4's selected row fill), `internal/desktop/kit/list.go` (the table's rows are its: a row reports a right click; today it has `Clicked` and `DoubleClicked`)

**Interfaces:**
- Consumes: `state.WatchlistFlags`, `addMenuRow` (`MenuWatchlistRow`: the rows of H7 in their order, the alert row registered by PR 8), stage 3's `addCompare(sl, sym, scale)` (`compare.go`), with the active slot and `chart.ComparePercent`.
- A click on a row sets the active chart's symbol and, with sync on, the other charts'; a double click sets every chart's (`setSymbolEverywhere`, section 33.4). Both stay; selecting several rows is ⌘ or ⇧ with a click (P).
- Produces: `type flags struct{}`, `func (s *Shell) setFlag(symbols []string, colour string)`, `type rowMenu struct{}`.

- [ ] **Step 1: Write the failing tests:** `TestTheRowMenusRowsInOrder` (H7: Flag/Unflag X ⌥↵, the seven colours, a line, Add X to watchlist ›, Add X to compare, a line, Add section, Add symbol; 252 wide, rows 32; Add note isn't shown); `TestFlagIsOneUpdate`; `TestOptionEnterFlags` (the row's last colour, P: red); `TestAFlagFollowsTheSymbol`; `TestTheFlagsMark` (at the row's left, [A4]'s size); `TestFlaggedListsInTheListMenu` (each colour with a flag is a list to show); `TestAddToWatchlistSubmenu` (every list; one `Update`); `TestAddToCompare` (the active chart's `compare`, stage 3's colour rule); `TestTheSelectedRowsFill` (section 6.4's #142e61 / #bbd9fb); goldens: the menu and flagged rows, both themes.
- [ ] **Step 2: Run** `go test ./internal/desktop/shell/ -run 'RowMenusRows|FlagIsOne|OptionEnterFlags|FlagFollows|FlagsMark|FlaggedLists|AddToWatchlistSub|AddToCompare|SelectedRowsFill'`. Expected: FAIL.
- [ ] **Step 3: Implement;** `go generate ./internal/desktop/icons`.
- [ ] **Step 4: Run** the package; draw the goldens in CI. Expected: PASS.
- [ ] **Step 5: Commit** `git commit -m "Watchlist: flags in seven colours, and the row's menu with Add to compare"`

---

### Task T58: Sections, the list's menu, import and export

**Files:**
- Create: `internal/desktop/shell/wlsections.go`, `wlsections_test.go`, `wlimport.go`, `wlimport_test.go`, `web/test/watchlist-sections.test.mjs`
- Modify: `internal/desktop/watch/watch.go` (a move of a section, or to one), `internal/desktop/shell/watchlist.go` (`rebuildWatchlist`, `buildWatchMenu`, `watchAct`), `internal/desktop/shell/watchlist_draw.go` (section headings, sticky), `wldrag.go` (dragging into and out of sections), the list menu (`MenuWatchlistList`: Add section, Upload list…, Export list…, and the alert row of PR 8; 6.4's "left out" rows now built), `web/js/watchlist.js` (skip `###`), `web/js/panels.js` (the quotes it asks for skip `###`)

**Interfaces:**
- Consumes: `Config.Files`, `Data.Resolve`.
- All lists already draws a heading per list (`wlSec`, `wlHead`); a `###` section is a heading inside one, so a list's rows are no longer its entries one for one: `wlSec`, `flatOf`, `dropAt` and `watch.Move`'s `before` count entries. Sorted by a column, the list shows no sections (P).
- `watch.Add` and `watch.Move` treat an entry as a symbol and keep one of each, so two sections of one name in a list can't be told apart: a second one gets a number (P).
- Produces: `type sections struct{}`, `func parseList(text string) (entries []string)`, `func formatList(entries []string) string` (TradingView's: comma-separated, `###NAME` for a section, P until TM2), `func (s *Shell) importList()`, `func (s *Shell) exportList(name string)`.

- [ ] **Step 1: Write the failing tests:** `TestAddSectionAsksItsName` (one `Update`: `###NAME` after the row it was asked on); `TestTheSectionHeading` (section 6.4: 300 × 37, the chevron, 11/16 capitals, sticky at the top while its rows scroll); `TestCollapsingASection` (P: not saved, as section 6.4 couldn't see); `TestDraggingIntoASection`; `TestASymbolIsOncePerList`; `TestAnEmptySectionStays`; `TestParseAndFormatRoundTrip` (a TradingView export with sections: the same text back); `TestUploadListMakesANewList` (named after the file, P until TM2); `TestUnresolvedImportsAreKept`; `TestExportListWritesTheFile`; node: `the browser skips sections`, `the browser keeps watchlistFlags`; goldens: a list with two sections, both themes.
- [ ] **Step 2: Run** `go test ./internal/desktop/shell/ -run 'AddSection|SectionHeading|CollapsingASection|DraggingIntoA|OncePerList|EmptySection|ParseAndFormat|UploadList|UnresolvedImports|ExportList'` and `node --test web/test/watchlist-sections.test.mjs`. Expected: FAIL.
- [ ] **Step 3: Implement.**
- [ ] **Step 4: Run** the package and `node --test web/test/`; draw the goldens in CI. Expected: PASS.
- [ ] **Step 5: Commit** `git commit -m "Watchlist: sections, the list's menu, and import and export in TradingView's format"`

---

### Task T59: Seasonals in the details, and the checks

**Files:**
- Create: `internal/seasonals/seasonals.go`, `seasonals_test.go`, `testdata/`, `internal/desktop/shell/seasonals.go`, `seasonals_view_test.go`, `golden_cases_watchlist_test.go`, `golden_watchlist_test.go` (the `golden` tag's half), `exit_watchlist_test.go`
- Modify: `build/wasm-imports.sh` (allow `internal/seasonals`)

**Interfaces:**
- Consumes: daily bars through `Data.Candles` (10 years, 2,600 bars) for the chart's symbol, the details pane.
- Produces:

```go
// package seasonals: web/lib/seasonals.js in Go.
type Year struct{ Year int; Path []float64 } // % from 1 January, by day of year
type Result struct{ Years []Year; Average []float64; Monthly map[int][12]float64 }
func Of(bars []series.Candle, years int) Result
```

- [ ] **Step 1: Write the failing tests:** `seasonals`: `TestOfIsTheBrowsers` (the fixture's daily bars: the same paths, average and monthly table as `web/lib/seasonals.js` gives, recorded from node into `testdata/`); `shell`: `TestTheSeasonalsSection` (section 32's place in the details; P: a small chart of the last three years and the average, the monthly table under it on a click); `TestExitWatchlist` (flag two rows, add a section and drag a row into it, export, import the file as a new list, add a row to compare, open its details; reload on the same store: the same; today's browser version's fixture shows the lists without the section rows and keeps the flags); goldens, both themes.
- [ ] **Step 2: Run** `go test ./internal/seasonals/ ./internal/desktop/shell/ -run 'OfIsTheBrowsers|SeasonalsSection|ExitWatchlist'`. Expected: FAIL.
- [ ] **Step 3: Implement;** draw the goldens in CI and look at each.
- [ ] **Step 4: Compare** the details pane, the row menu, flags and sections with tradingview.com in both themes (section 32, [A4]); list what differs in the pull request.
- [ ] **Step 5: Commit** `git commit -m "Watchlist: seasonals in the details, golden images and exit checks"`

---

### Task T77: The watchlist's prices from the hub

Added by the orchestrator's ruling of 2026-12-15: PR 3 hands out slots to watchlist rows, and nothing subscribed them.

**Files:**
- Create: `internal/hub/quote.go`, `quote_test.go`
- Modify: `internal/hub/hub.go` (`Sub.Kind` "quote"), `internal/server/routes_live.go` and `routes_live_test.go` (the kind in a subscribe, a `quote` in the `live` event), `internal/desktop/shell/data.go` (`Data.LiveQuotes`), `quotes.go` and `quotes_test.go` (`quoteFeed` subscribes in place of `fetchLoop`'s ticker), `cmd/tradecraft-desktop/data.go`, `measured.go` (none: nil), `internal/webclient/live.go`, `docs/api.md`

**Interfaces:**
- Consumes: `hub.Subscribe` at `providers.PriorityWatchlist`, `Slots`, `providers.GetQuotes`.
- Produces: `LiveQuotes(symbols []string, out func(map[string]Quote)) Feed` on `shell.Data`; nil for a `Data` without live updates, and then `quoteFeed` polls `Data.Quotes` as today.

The numbers stay those of `Data.Quotes`: a price and the day's change as its source counts it. So a row doesn't take its change from a bar. On Binance it is the symbol's 24-hour ticker stream, on the hub's combined connection. A symbol of a key provider with a slot takes the price from that provider's stream and the change from the last quote's previous close. Every other symbol is polled by the hub, one `GetQuotes` for all such symbols of all subscribers every 5 seconds, so two windows and a page ask once. A row that loses its slot is polled and says so in its freshness.

What `quoteFeed` does now stays: only the symbols on screen are subscribed, none while the panel is closed, the window can't be seen (`Config.Visible`) or the tab is hidden; texts are made off the interface's thread; a price that didn't change wakes nothing; the digits' colour comes 500 ms later. Updates are gathered for at most 250 ms (P), so that a busy list doesn't ask for a frame per tick. `Data.Quotes` stays for the title, the details pane and positions off the charts.

- [ ] **Step 1: Write the failing tests:** `hub`: `TestAQuoteIsGetQuotes` (the recorded 24-hour ticker and `GetQuotes`' answer for BTCUSDT: the same price and change); `TestQuotesArePolledInOneBatch` (two shells and a page with 30 Nasdaq symbols between them: one request every 5 seconds); `TestRowsTakeTheSlotsLeft` (PR 3's order, with real rows); `shell`: `TestTheWatchlistDoesntPoll` (with `LiveQuotes`, no `Data.Quotes` call for the rows in a minute of the fake clock); `TestRowsOffScreenAreUnsubscribed`; `TestAHiddenTabsRowsAreUnsubscribed`; `TestTicksAreGathered` (100 updates in a second: at most 4 frames, besides the digits'); `TestWithoutLiveQuotesItPolls`; `webclient`: `TestQuotesComeOnTheEventStream`.
- [ ] **Step 2: Run** `go test ./internal/hub/ ./internal/server/ ./internal/desktop/shell/ ./internal/webclient/ -run 'QuoteIsGetQuotes|PolledInOneBatch|RowsTakeTheSlots|WatchlistDoesntPoll|RowsOffScreen|HiddenTabsRows|TicksAreGathered|WithoutLiveQuotes|QuotesComeOn'`. Expected: FAIL.
- [ ] **Step 3: Implement.**
- [ ] **Step 4: Run** the four packages with `-race`, `go test ./cmd/tradecraft-desktop/...`, the wasm build and `build/wasm-imports.sh`. Expected: PASS, the script silent.
- [ ] **Step 5: Commit** `git commit -m "Watchlist: prices from the hub's streams and its one batch poll"`

---

### Task T59a: The README

**Files:**
- Modify: `README.md` ("Desktop app (preview)": the watchlist; "What's in it": Seasonals)

- [ ] **Step 1: Write** the details pane, flags, sections, the row's and list's menus, Upload list… and Export list… with the file's format, seasonals; that the list's prices come from the app's shared streams, and from one shared request every 5 seconds where a source has none.
- [ ] **Step 2: Check** each on a temp `-home` and `-port 0`; import a list exported from TradingView if the owner has one at hand.
- [ ] **Step 3: Commit** `git commit -m "README: the watchlist's details, flags, sections, import and export"`

## Self-review notes

- **Checked in the code:** stage 1b's watchlist files and section 6.4's table of what it left out (sections, the list menu's rows, the right click, details under the list); `web/js/watchlist.js` and `addSymbol`; `web/lib/seasonals.js` (95 lines).
- **Checked in the code (2026-12-15):** `watchlist.go`, `wldrag.go`, `quotes.go`, `internal/desktop/watch`, `kit/list.go`'s `Clicked` and `DoubleClicked`, `compare.go`'s `addCompare`, `sync.go`, `hidden.go`; `web/js/panels.js` asks for the quotes of every entry of the shown lists.
- Notes ("Add note for X") stay out (overview, "Out").
