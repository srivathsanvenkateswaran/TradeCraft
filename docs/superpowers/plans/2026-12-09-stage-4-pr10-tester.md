# Stage 4, PR 10: Strategies and the Strategy Tester Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Strategies work as TradingView's do, with rules in place of Pine: the Indicators dialog lists them under Strategies; one added to a chart gets a legend row and its trades on the chart, and opens the Strategy Tester with TradingView's report; its settings dialog has Inputs (the rule builder, "Edit as JSON", Import signal) and Properties; the report has our Quant checks tab and exports trades as CSV; "Check with PTQ" sends it to PTQ; the Indicators chevron's menu has favourite indicators.

**Architecture:** A strategy on a chart is a study of the pane (`state.Indicator` with id `strategy:<name>` and the rules and properties in `params`), so it is saved, synced and templated as studies are, and today's browser version keeps it as an indicator it doesn't know. The slot's `strategies` runs `backtest.Backtest` on a goroutine whenever the bars, the rules or the properties change (debounced by a frame, cancelled by a newer run), with the magnifier's lower-interval bars through `Data.Candles` or `CandlesBefore`. The result feeds the trade marks (`Chart.SetTradeMarks("strategy:<name>", …)`) and the tester's tabs; `quant.QuantChecks` runs on demand on its own goroutine.

**Tech Stack:** Go 1.27.1, the kit, `internal/backtest`, `internal/quant` (on the wasm allowed list from here), PR 7's registries and bottom panel, `PTQData`.

**Spec:** overview decisions 14 to 16, 28, 34; parity design "Calculations run where the interface runs", "Can't be matched" (strategies as rules); measurements 8.5 (the Indicators dialog), 7 (legend rows), 2 (the Indicators chevron), [A4] (a strategy on the chart, the tester's tabs and rows, Properties, the chevron's favourites); today's `web/js/panels.js` (`renderTester`, `runTester`, `showResult`, the import buttons, the JSON dialog), `quantui.js`, `ptq.js`' check; stage 3's plan (favourite indicators left to stage 4).

> **Refreshed 2026-12-15** against `main` at `eb48466e` (stage 3 PRs 1 to 8, 10 and 11 merged) and PR 1's branch at `d2b39df5`. What changed:
>
> - A run belongs to its slot: the loader, where it is made and stopped, what drops a result, and what it computes on in replay. T41.
> - Replay holds a step for every indicator on the chart, so a strategy must be left out of that wait. T41.
> - The tester follows the active chart, and each tab has its own panel; the settings dialog keeps its slot. T43, T44.
> - The picker has no star: it is built here. The text area is `kit.TextField` with `Lines`. T44, T45.
> - The Indicators chevron and `indtemplates.go` come from stage 3's PR 9, which isn't merged. T45.
> - `?bench=` runs measurements from `benches`, not scenarios. T42.

## Global Constraints

The overview's apply. For this PR:

- Branch `app/stage-4-10-tester`, cut from `main` once PR 7 has merged (track B).
- **The same numbers as today:** a strategy run in the shell gives the trades and stats `POST /api/backtest` gives for the same bars and rules (`TestTheShellsRunIsTheServers`), and those are today's browser's (`backtest`'s parity test).
- **A run never blocks a frame;** a newer run cancels an older one; a result for bars that have changed since is dropped.
- `state.strategies` (the saved rule sets) keeps its format; today's browser version lists the same saved strategies.

## Review Focus

- **A strategy on a live chart.** Expected: TradingView's default recalculates at a bar's close (P until TM2), so a forming bar doesn't move the report; a closed bar reruns it once. Task T41 `TestALiveChartRerunsAtTheClose`.
- **A strategy in replay.** Expected: it runs on the bars up to the replay's cut (today's `runTester` does), and steps rerun it. Task T41 `TestAStrategyInReplayStopsAtTheCut`.
- **50,000 bars in the page.** Expected: under 1.5 s in Chrome (P), the window drawing meanwhile. Task T42.
- **Rules naming an indicator the chart doesn't have, or a bad JSON.** Expected: the legend row and the tester say what is wrong (the server's message today), nothing is drawn, the chart is untouched. Task T41 `TestABadRuleSaysWhy`.

---

### Task T41: Strategies in the Indicators dialog and on the chart

**Files:**
- Create: `internal/desktop/shell/strategies.go`, `strategies_test.go`, `strategy_run.go`, `strategy_run_test.go`
- Modify: `internal/desktop/shell/slot.go` (the slot's `strategies`: made in `newSlot`, stopped in `closeSlot`), `studies_edit.go` (the legend's Settings on a strategy), `replay.go` (a step doesn't wait for a strategy), `build/wasm-imports.sh` (allow `internal/backtest`, `internal/quant`)

**Interfaces:**
- Consumes: `addPickerSource` (Strategies, after My scripts: the examples of `backtest.ExampleStrategies()` and `state.strategies`), `addStudyKind` (`strategy:`; its `Run` is nil, since the kind runs itself: neither the slot's run nor a replay step waits for it, its `Dialog` opens `strategyDialog`), the studies' model, `backtest.Backtest`, `backtest.MagnifierTf`, `Data.Candles`.
- A run is the slot's, as `studies.runs` is: a `loader.Loader` in `slot.strategies` with the shell's `Wake`, its result taken within the slot and dropped when the chart's generation or cut has moved. It computes on the raw bars (`Chart.Data`), in replay on the cut ones as `replayRun` gives them, never on `DisplayBars`' Heikin Ashi or Renko (P).
- The study is added, replaced and edited with `changeIndicators`, which writes the pane of the window's layout through `layouts.Edit` (`editPane`); one in the other charts of the layout stays.
- `tryApply` holds a replay's step until the studies of every chart that replays are there. `needsRun` and `tryApply` count every indicator of the pane, so a strategy is left out of the count: its report follows the step, and at 10 steps a second a newer run cancels it.
- A hidden tab or a chart behind a maximized one starts no run; it runs when it shows again.
- Produces:

```go
type strategyRun struct{ Result *backtest.Result; Bars []series.Candle; Err error; Ver uint64 }
type strategies struct{ /* per study key: runs, cancel */ } // in slot.strategies; one strategy study per chart (decision 14; from TradingView's help pages, section 34.4)
func (s *Shell) runStrategy(sl *slot, key string)
func strategyOf(ind state.Indicator) (rules *backtest.Object, props *backtest.Object, err error)
```

- [ ] **Step 1: Write the failing tests:** `TestStrategiesInTheDialog` (the examples and two saved ones under "Strategies", after My scripts); `TestAddingAStrategyIsOneUpdate` (a study `strategy:Golden cross` with its rules); `TestAddingASecondStrategyReplacesTheFirst` (one update: the old strategy study is removed and the new one added, so one strategy study is on the chart; one at a time from TradingView's help pages, section 34.4, that adding another replaces the first (P)); `TestItsLegendRow` (its name and properties' short form, P until TM2; Hide, Settings, Remove); `TestTheShellsRunIsTheServers` (the fixture's 5,000 bars and each example: trades and stats equal `POST /api/backtest`'s); `TestALiveChartRerunsAtTheClose`; `TestAStrategyInReplayStopsAtTheCut` (each step reruns it through `addReplayStepHook`, PR 7; the step shows without waiting for the run); `TestANewerRunCancelsTheOlder`; `TestARunLandsOnItsOwnChart` (two charts with a strategy each, the runs ending in the other order; one whose chart went is dropped); `TestTheMagnifierLoadsLowerBars` (an hour chart: 1m bars asked for the span, as today's `runTester`); `TestABadRuleSaysWhy`; `TestTheBrowserKeepsTheStudy` (the state written holds the study; today's browser fixture loads it and writes it back).
- [ ] **Step 2: Run** `go test ./internal/desktop/shell/ -run 'StrategiesInTheDialog|AddingAStrategy|SecondStrategy|ItsLegendRow|ShellsRunIsTheServers|RerunsAtTheClose|StopsAtTheCut|NewerRunCancels|RunLandsOnItsOwn|MagnifierLoads|BadRuleSays|BrowserKeepsTheStudy'`. Expected: FAIL.
- [ ] **Step 3: Implement.**
- [ ] **Step 4: Run** `go test -race ./internal/desktop/shell/...`, the wasm build and `build/wasm-imports.sh`. Expected: PASS.
- [ ] **Step 5: Commit** `git commit -m "Tester: rule strategies in the Indicators dialog, run on the chart in the shell"`

---

### Task T42: Trades on the chart, and the run's cost in the page

**Files:**
- Create: `internal/desktop/shell/strategy_marks.go`, `strategy_marks_test.go`
- Modify: `cmd/tradecraft-web/bench.go` (a backtest measurement in `benches`, which `?bench=` names), `build/webbench/main.go` if it should run it, `docs/web-perf.md` ("Stage 4: a backtest")

**Interfaces:**
- Consumes: `Chart.SetTradeMarks`, `strategyRun`.
- Produces: `func tradeMarks(r *backtest.Result, name string) []chart.TradeMark`.

- [ ] **Step 1: Write the failing tests:** `TestEntriesAndExitsAsMarks` (a long entry an arrow under its bar labelled per [A4] (P: "Long"), its exit over its bar with the exit's label and a dotted line between, short the other way); `TestAHiddenStrategyDrawsNoMarks`; `TestReplacingAStrategyReplacesItsMarks` (the chart's strategy replaced: the old marks are gone and the new strategy's are drawn; one strategy on the chart from TradingView's help pages, section 34.4, the replacement itself (P)); goldens: the fixture with "Golden cross", both themes.
- [ ] **Step 2: Run** `go test ./internal/desktop/shell/ -run 'EntriesAndExits|HiddenStrategy|ReplacingAStrategy'`. Expected: FAIL.
- [ ] **Step 3: Implement.**
- [ ] **Step 4: Run** the package; draw the goldens in CI.
- [ ] **Step 5: Measure** in Chrome on the reference Mac: a 50,000-bar backtest in the page (time to the marks), with the frame rate meanwhile; write it into `docs/web-perf.md`.
- [ ] **Step 6: Commit** `git commit -m "Tester: trades on the chart, and a backtest's time in the page"`

---

### Task T43: The Strategy Tester's report

**Files:**
- Create: `internal/desktop/shell/tester.go`, `tester_test.go`, `testertabs.go`, `equitychart.go`

**Interfaces:**
- Consumes: `addBottomTab` ("tester", "Strategy Tester", shown while a strategy is on the active chart; opened when one is added), `strategyRun`, `backtest.Stats`, `backtest.TradesCSV`, the chart package for the equity curve (a small `chart.Chart` in line mode on the equity points, no input), the kit's table.
- The tab shows the active chart's strategy (`s.cur()`): another chart made active shows its own, and one without a strategy takes the tab out of the strip. Each desktop tab has its own panel.
- Produces: `type testerTab struct{ /* the chart's one strategy, the tab */ }`.

- [ ] **Step 1: Read** [A4]'s tester rows and section 34.4's header row into the test's table: the head (its settings button, the date range, Buy & hold and a strategy menu, export, from TradingView's help pages, section 34.4; the menu lists the chart's one strategy, decision 14, and picking another strategy from it is (P): section 34.4's picking row is the Pine Script manual's several-on-a-chart case), each tab with its rows and charts, the list of trades' columns; where a stat has no `backtest.Stats` field, the row isn't shown and the pull request lists it.
- [ ] **Step 2: Write the failing tests:** `TestTheTesterOpensWithAStrategy`; `TestTheTesterShowsTheChartsOneStrategy` (the report is the chart's one strategy's; its head has the date range, Buy & hold and a strategy menu, from TradingView's help pages, section 34.4, and the menu lists the chart's one strategy (decision 14); picking another from the menu is (P)); `TestTheMetrics` (TradingView's Metrics tab, its name from TradingView's help pages, section 34.4: [A4]'s key numbers from `Stats`, Sharpe, Sortino and profit factor among them (P: section 34.4 names the tabs only, not which stats Metrics holds)); `TestThePerformanceRows` (TradingView's Performance analysis tab: all, long, short columns where [A4] has them, from TradingView's help pages, section 34.4); `TestTradesAnalysis`; `TestTheListOfTrades` (columns, newest first or [A4]'s order, a row's click shows its bar on the chart); `TestExportTradesIsTodaysCSV`; `TestANewRunUpdatesWithoutRebuildingTheChart`; goldens: each tab on the fixture, both themes.
- [ ] **Step 3: Run** `go test ./internal/desktop/shell/ -run 'TesterOpens|ShowsTheChartsOneStrategy|TheMetrics|PerformanceRows|TradesAnalysis|ListOfTrades|ExportTrades|NewRunUpdates'`. Expected: FAIL.
- [ ] **Step 4: Implement.**
- [ ] **Step 5: Run** the package; draw the goldens in CI. Expected: PASS.
- [ ] **Step 6: Commit** `git commit -m "Tester: the Strategy Tester's report with TradingView's tabs"`

---

### Task T44: The strategy's settings, Import signal, and Check with PTQ

**Files:**
- Create: `internal/desktop/shell/strategydialog.go`, `strategydialog_test.go`, `rulebuilder.go`, `rulebuilder_test.go`, `ptqcheck.go`, `ptqcheck_test.go`, `internal/webclient/ptq.go`, `cmd/tradecraft-desktop/wire_ptq.go`, `cmd/tradecraft-web/wire_ptq.go`

**Interfaces:**
- The dialog keeps the slot it was opened for (`onSlot`), and `closeDialogsOf` closes it, as the indicator settings (`settings.slot`).
- Consumes: the kit's dialog, tabs, selects, number fields, text area (`kit.TextField` with `Lines`); `Config.Files`; `Config.Imports.Signal` (PR 7: the page through `/api/import/signal`, the desktop through `imports` in process); `PTQData.Check`; `state.strategies`.
- Produces: `type strategyDialog struct{ /* Inputs, Properties, Style */ }`, `type ruleBuilder struct{ /* groups of conditions */ }`, `func (s *Shell) importSignal()`, `func (s *Shell) checkWithPTQ(key string)`.

Inputs: today's four groups (Buy when, Sell when, Enter short when, Exit short when), each a list of conditions (operand, operator, operand) with "+ Condition"; Exits (all or any, after N bars); Risk (stop loss %, take profit %, trailing stop %); "Edit as JSON…"; "Import signal (CSV)…"; "Save as…" to `state.strategies`. Properties (TradingView's names, P until TM2): Initial capital, Order size (% of equity), Commission (%), Slippage (%), our Spread (%) with "Live spread" (today's), Fill orders: standard OHLC, Using bar magnifier, and our "Stop first when a bar touches both". Style: the marks' visibility.

- [ ] **Step 1: Write the failing tests:** `TestInputsAreTodaysRuleGroups`; `TestAConditionsOperandsListTheChartsStudies`; `TestEditAsJSONRoundTrips` (today's format, and a bad JSON says why in the dialog); `TestPropertiesMapToSettings` (each control to its `backtest.Settings` key); `TestOKIsOneUpdate` (the study's `params`); `TestSaveAsWritesStrategies`; `TestImportSignalLoadsRules` (a recorded CSV: the rules the server's import gives); `TestCheckWithPTQ` (a fake `PTQData`: the strategy sent, PTQ's answer shown; PTQ not running: today's message); `webclient`: `TestPTQOverHTTP` (each `PTQData` method against today's `/api/ptq/*` routes); goldens: Inputs and Properties, both themes.
- [ ] **Step 2: Run** `go test ./internal/desktop/shell/ ./internal/webclient/ -run 'InputsAreTodays|OperandsList|EditAsJSON|PropertiesMap|OKIsOne|SaveAsWrites|ImportSignal|CheckWithPTQ|PTQOverHTTP'`. Expected: FAIL.
- [ ] **Step 3: Implement.**
- [ ] **Step 4: Run** the packages; draw the goldens in CI. Expected: PASS.
- [ ] **Step 5: Commit** `git commit -m "Tester: a strategy's Inputs and Properties, Import signal, and Check with PTQ"`

---

### Task T45: Quant checks, favourite indicators, and the checks

**Files:**
- Create: `internal/desktop/shell/quanttab.go`, `quanttab_test.go`, `favourites.go`, `favourites_test.go`, `golden_cases_tester_test.go`, `golden_tester_test.go` (the `golden` tag's half), `exit_tester_test.go`
- Modify: the Indicators chevron's menu (stage 3's `indtemplates.go`: favourites above the templates, H8 of stage 3; its PR 9 isn't merged on 2026-12-15, and without it the chevron is made here as an `afterIndicators` header item at order 0), `internal/desktop/shell/picker.go` (a star on each row)

**Interfaces:**
- Consumes: `quant.QuantChecks`, `testerTab`, `settings.favIndicators`, typed here in `state.Settings` (stage 1b's picker has no star and stores no favourites; section 32.13 has the star, 22 × 22, before the name).
- Produces: `type quantTab struct{ /* run, result */ }`.

- [ ] **Step 1: Write the failing tests:** `TestTheQuantChecksTab` (ours, after TradingView's tabs; "Run quant checks" runs `QuantChecks` on a goroutine; the gates, walk-forward and Monte Carlo as today's `quantui.js` shows them; the same numbers as `POST /api/backtest` with `quantChecks`); `TestQuantChecksNeverBlockAFrame`; `TestFavouritesInTheChevronsMenu` (a starred indicator in the picker shows in the chevron's menu above the templates; a click adds it); `TestExitTester` (add Golden cross from the dialog; change its fast length in Inputs and its commission in Properties; open each tab; export trades; run the quant checks; reload on the same store: the study, its params and the saved strategies are the same; today's browser version's fixture keeps the study and lists the saved strategies).
- [ ] **Step 2: Run** `go test ./internal/desktop/shell/ -run 'QuantChecks|FavouritesInTheChevron|ExitTester'`. Expected: FAIL.
- [ ] **Step 3: Implement;** draw the goldens in CI and look at each.
- [ ] **Step 4: Compare** a strategy on the chart, the tester's tabs and the settings dialog with tradingview.com's MACD Strategy in both themes ([A4]); list what differs in the pull request.
- [ ] **Step 5: Commit** `git commit -m "Tester: the Quant checks tab, favourite indicators, golden images and exit checks"`

---

### Task T45a: The README

**Files:**
- Modify: `README.md` ("Desktop app (preview)": the strategy tester; "What's in it": Strategy tester)

- [ ] **Step 1: Write** how to add a strategy from the Indicators dialog, edit its rules and properties, read the tester's tabs, export trades, run the quant checks, import a signal and check with PTQ; that strategies are rules, not Pine.
- [ ] **Step 2: Check** each on a temp `-home` and `-port 0`.
- [ ] **Step 3: Commit** `git commit -m "README: strategies and the Strategy Tester in the app"`

## Self-review notes

- **Checked in the code:** `backtest.Backtest(bars, strategy, Options{SubBars})`, `Settings`, `ExampleStrategies`, `MagnifierTf`, `TradesCSV`, `Stats`' fields; `quant.QuantChecks`; `/api/backtest`'s `quantChecks` reply; `/api/import/signal`; the browser's tester form and `strategies` key.
- **Checked in the code (2026-12-15):** `studies.go`'s `startRun`, `replay.go`'s `tryApply`, `needsRun`, `replayRun` and `holdReplayRun`, `newSlot` and `closeSlot`, `picker.go`, `changeIndicators` and `editPane`, the kit's file list; `quant` and `backtest` import nothing the wasm check refuses.
- TradingView's report has rows our `Stats` doesn't compute (margin calls, max run-up); they aren't shown, and the pull request lists them as differences or computes them in `backtest` only if `web/lib/backtest.js` gets the same, to keep the parity test.
