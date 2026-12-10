# Stage 3, PR 8: Compare Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** TradingView's Compare: the header's button opens its dialog, a symbol is added on the same % scale, a new price scale or a new pane, each compare loads its bars on the chart's interval, follows live prices, has its legend row with eye, settings and remove, and is cut in replay.

**Architecture:** The dialog is symbol search's dialog in Compare's mode, without a title, 840 × 565, with three pills on the row under the pointer (measured, section 31.4); adding writes the symbol to the pane's `compare` and its options to `compareOpts` in one update. Each slot keeps a `compareState`: per compare symbol a load through `Data.Candles` on the chart's interval, older pages through `olderBars` until its bars reach the chart's first bar, and a live feed. The slot hands `Chart.SetCompares` the series; the chart's legend reports the row's buttons.

**Tech Stack:** Go 1.27.1, the kit, symbol search (`search.go`), `Data.Candles`, `Data.CandlesBefore`, `Data.Live`, `Chart.SetCompares` (PR 4), slots (PR 5).

**Spec:** overview decision 11, Review Focus 5; measurements 31.4 (the dialog), 31.5 (colours, width, the base of Same % scale, the symbol labels), 31.6 (the legend row), 2 (Compare symbols at x 188, 38 × 38), 3 (symbol search's dialog), 7 (legend rows and their buttons), 8.4 (the colour popup); `web/js/chart.js` `loadCompare`, `renderCompare`; `web/js/app.js` the compare button.

## Global Constraints

The overview's apply. For this PR:

- Branch `app/stage-3-8-compare`, cut from `main` once PR 7 has merged (track A, after replay: a compare is cut in replay through `replay.go`).
- Adding, removing, hiding or restyling a compare is one `State.Update`. Every compare symbol stays in `compare`, in the order added; `compareOpts` holds the colour picked at the add (decision 11) and what else differs from the defaults.
- A compare's load, page or live update belongs to its slot and its symbol; a compare removed meanwhile drops it.
- At most four compare loads at once per window, after the charts' own (the load queue of L19).

## Review Focus

- **Mismatched sessions** (overview, 5). Task L31 `TestAStockOnACryptoChartHasGaps`.
- **A compare that fails or has fewer bars.** Expected: the legend row says why in its value's place, the series isn't drawn, a retry happens with the chart's; fewer bars are paged back until they reach the chart's first bar or the source has none. Task L30 `TestACompareThatFailsSaysSoInTheLegend`, Task L31 `TestFewerBarsArePagedBack`.
- **The chart's own symbol, or one already compared.** Expected: the dialog doesn't offer them (not seen, section 31's "Not seen"; P: the row is shown greyed). Task L30 `TestTheChartsOwnSymbolCantBeCompared`, `TestTheSameSymbolTwiceIsOneCompare`.
- **The chart's symbol changes to a compared symbol.** Expected: as the browser does, it leaves `compare`. Covered by PR 6's `TestSyncedSymbolLeavesTheCompares` and `setSymbol`'s existing rule.

---

### Task L30: The Compare button and dialog

**Files:**
- Create: `internal/desktop/shell/compare.go`, `compare_test.go`, `comparedialog.go`, `comparedialog_test.go`, `internal/desktop/icons/src/compare.svg`
- Modify: `internal/desktop/shell/search.go` (a mode for Compare: no title row, its card's size, its rows' pills), `internal/desktop/icons/icons_gen.go`

**Interfaces:**
- Consumes: `addHeaderItem` (`afterSymbol`), symbol search's dialog and results, `Shell.change` on a slot, `state.CompareOpt`, `state.Look.SymbolLabels` (L10), `ChartsPrefs.CompareLabels` (L17).
- Produces:

```go
func (s *Shell) addCompare(sl *slot, sym string, scale chart.CompareScale)
func (s *Shell) removeCompare(sl *slot, sym string)
func (s *Shell) setCompareOpt(sl *slot, sym string, fn func(o *state.CompareOpt))
type compareDialog struct{ /* search's dialog in Compare's mode */ }
// compareColors is TradingView's loop for compares (measured, section 31.5); the n-th compare a chart gets,
// counting those it already has, takes compareColors[n%15].
var compareColors = [15]string{"#3179f5", "#00c853", "#ff9800", "#26c6da", "#c51162", "#fbc02d", "#2bd9bc",
	"#ff4081", "#82b1ff", "#aa00ff", "#ff3333", "#089981", "#ea80fc", "#7c4dff", "#ef6c00"}
```

The dialog, measured, section 31.4 (dark / light): symbol search's card, fill, radius 20, shadow and scrim, 840 × 565 and centred, with no title and no close button: its first row is the field (800 × 40, radius 8, no fill or line, a 28 dp magnifier #8c8c8c / #707070, 16px/24px text, placeholder "Symbol, ISIN, or CUSIP", typed text in upper case). With the field empty: "Recent symbols" over the compares added last, then TradingView's six defaults where a source has them (SPX, NDX, DJI, NI225, DEU30, UKX; P: TradeCraft's nearest symbols until the data design names them). With text: symbol search's type pills under the field and its result rows, 58 high. Under the pointer a row shows, on a strip of the card's own colour at its right, three pills 24 high, radius 999, padding 0 8, 13px, 8 apart, white at 10% with #fff text / black at 5% with #000: "Same % scale", "New price scale", "New pane", no tooltips. A click on the row itself adds on Same % scale (TradingView's Same scale for two bond yields has no symbol here to apply to). The first compare added on a surface also turns `settings.look.symbolLabels` on in the same update and sets `Prefs.Charts.CompareLabels`, so it happens once (measured, section 31.5).

- [ ] **Step 1: Write the failing tests:** `TestTheCompareButton` (its place after the symbol at 188, 38 × 38, its tooltip "Compare symbols", section 31.1); `TestTheDialogHasNoTitle` (840 × 565, centred, the field first); `TestTheRowsPillsUnderThePointer` (the three, in order); `TestARowClickAddsOnTheSamePercentScale` (one `Update`: `compare` has the symbol, `compareOpts` only its colour); `TestTheColourIsPickedAtTheAdd` (the first three compares #3179f5, #00c853, #ff9800; removing the second leaves the third's); `TestTheFirstCompareTurnsOnSymbolLabels` (in the same `Update`; a later compare, or one after the user turned them off, doesn't); `TestANewPriceScaleWritesItsOption` (`compareOpts[sym].scale` `"price"`); `TestANewPaneWritesItsOption`; `TestTheChartsOwnSymbolCantBeCompared`; `TestTheSameSymbolTwiceIsOneCompare`; `TestACompareThatFailsSaysSoInTheLegend`; `TestTheDialogStaysOpenForMore` (as section 31 has it; P: it stays open and marks what was added); goldens of the dialog, both themes.
- [ ] **Step 2: Run** `go test ./internal/desktop/shell/ -run 'CompareButton|HasNoTitle|RowsPills|RowClickAdds|ColourIsPicked|TurnsOnSymbolLabels|NewPriceScale|NewPane|OwnSymbol|SameSymbolTwice|CompareThatFails|DialogStaysOpen'`. Expected: FAIL.
- [ ] **Step 3: Implement;** `go generate ./internal/desktop/icons`.
- [ ] **Step 4: Run** the package; draw the goldens in CI. Expected: PASS.
- [ ] **Step 5: Commit** `git commit -m "Shell: the Compare button and dialog, with TradingView's three scales"`

---

### Task L31: A compare's bars, aligned and live

**Files:**
- Modify: `internal/desktop/shell/compare_state.go` (L17's empty `compareState` gets its fields), `compare.go`, `compare_test.go`, `loadqueue.go` (compare loads after the charts'), `live.go` (a feed per compare symbol)

**Interfaces:**
- Consumes: `loadQueue`, `Data.Candles`, `olderBars`, `joinOlder`, `Data.Live`, `Chart.SetCompares`, `chart.CompareSeries`.
- Produces: `type compareState struct{ /* per symbol: bars, err, older, feed, ver */ }`; `func (s *Shell) showCompares(sl *slot)`.

Rules: a compare loads as many bars as the chart on its interval; when its first bar is later than the chart's, older pages are asked for until it isn't or the source has none; a compare's colour is its `compareOpts` colour, and one without (a compare the browser added) takes `compareColors` by its place in `compare` (measured, section 31.5); a live feed per compare symbol updates its last bar, and a feed stops with its compare, its slot or the window; an interval or symbol change of the chart reloads the compares.

- [ ] **Step 1: Write the failing tests:** `TestACompareLoadsOnTheChartsInterval`; `TestFewerBarsArePagedBack`; `TestAStockOnACryptoChartHasGaps` (the series given to the chart has values only at the stock's bars); `TestACompareFollowsLivePrices`; `TestRemovingACompareStopsItsFeed`; `TestAnIntervalChangeReloadsTheCompares`; `TestComparesWaitBehindTheCharts` (16 charts and 4 compares: no compare load starts while a chart's is queued); `TestDefaultColoursInOrder` (a `compare` of five written by the browser: #3179f5, #00c853, #ff9800, #26c6da, #c51162).
- [ ] **Step 2: Run** `go test ./internal/desktop/shell/ -run 'CompareLoads|FewerBars|StockOnACrypto|CompareFollows|RemovingACompare|IntervalChangeReloads|ComparesWait|DefaultColours'`. Expected: FAIL.
- [ ] **Step 3: Implement.**
- [ ] **Step 4: Run** `go test ./internal/desktop/shell/...` and `go test -race ./internal/desktop/shell/...`. Expected: PASS.
- [ ] **Step 5: Commit** `git commit -m "Shell: load each compare on the chart's interval, back to its first bar, and keep it live"`

---

### Task L32: The compare's legend row, its settings, replay, and the checks

**Files:**
- Create: `internal/desktop/shell/golden_cases_compare_test.go`, `exit_compare_test.go`
- Modify: `internal/desktop/shell/replaypages_test.go` (L27's `TestComparesAreCutToo` loses its skip), `compare.go` (the legend's events), `indsettings.go` (a compare's settings: colour and width on Style, the scale on its own tab (P: TradingView's compare settings dialog wasn't opened, section 31's "Not seen")), `replay.go` (compares cut with their chart)

**Interfaces:**
- Consumes: `LegendCompare` events, the colour popup (stage 2's with opacity), `replayState`.
- Produces: nothing new to call.

- [ ] **Step 1: Write the failing tests:** `TestTheEyeHidesACompare` (`compareOpts[sym].hidden`, one `Update`); `TestRemoveFromTheLegend` (out of `compare` and `compareOpts`); `TestACompareSettingsColour`; `TestAComparesScaleCanChange` (same % to new pane); `TestComparesInReplay` (their last value is at the cut); `TestExitCompare` (add three, one per scale; hide one; change one's colour; reload on the same store: the same; the browser's fixture still has the three symbols in `compare`); goldens: a chart with three compares, one per scale, both themes.
- [ ] **Step 2: Run** `go test ./internal/desktop/shell/ -run 'EyeHides|RemoveFromTheLegend|CompareSettings|ComparesScale|ComparesInReplay|ExitCompare'`. Expected: FAIL.
- [ ] **Step 3: Implement;** draw the goldens in CI and look at each.
- [ ] **Step 4: Compare** the dialog, the three scales and the legend rows with tradingview.com and its chart widget in both themes (section 31.4 to 31.6); list what differs in the pull request.
- [ ] **Step 5: Commit** `git commit -m "Compare: its legend row, its settings, replay, golden images and exit checks"`

---

### Task L32a: The README

**Files:**
- Modify: `README.md` ("Desktop app (preview)", the page's section)

- [ ] **Step 1: Write** how to compare a symbol on each of the three scales, hide and remove it from the legend, and that the browser version shows every compare as a percent line.
- [ ] **Step 2: Check** each on a temp `-home` and `-port 0`.
- [ ] **Step 3: Commit** `git commit -m "README: Compare"`

## Self-review notes

- **Checked in the code:** the browser's compare is a symbol list per pane loaded with `api.candles(sym, tf, bars)` and drawn as `LW.LineSeries` with a five-colour palette, the scale in percent while any is there; `setSymbol` drops the new symbol from `compare`; symbol search is `search.go` with its own dialog and results.
- **Measured, section 31.4 to 31.6:** the dialog, its rows' pills, the colours, the width, the legend row and its buttons. **Left open:** the compare's settings dialog, what New price scale and New pane draw, and whether the dialog offers the chart's own symbol (section 31's "Not seen").
