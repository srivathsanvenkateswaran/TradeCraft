# Stage 4, PR 9: Paper Trading and Replay Trading Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** TradingView's Paper Trading on both surfaces: the header's Trade button opens the Trading panel at the bottom with the account summary and its tabs; the order ticket places market, limit, stop and stop-limit orders with take profit and stop loss; Buy and Sell buttons sit in the chart's status line; positions and orders are lines on the chart, dragged to modify and closed with their ×; the chart menu has Buy, Sell and Add order; a Long or Short position tool has Create limit order; Settings › Trading has its rows; and during a replay, Replay Trading trades a practice account at replayed prices.

**Architecture:** The shell holds the live account it last got from `TradingData` (the desktop's engine in process, the page's over `/api/paper/*` and the `paper` event) and draws from it; every action is a `TradingData` call, never a local fill. Replay trading uses `paper.Account` directly on `replayPaper`, fed by the replay's steps through `OnBar`, and writes it with one `State.Update` per fill. The panel, the ticket and the lines are each tab's shell's; the engine is the process's, and every shell hears of a change through `Changed`. Lines come from the slot's symbol's positions and orders through `Chart.SetPriceLines("orders", …)`.

**Tech Stack:** Go 1.27.1, the kit, PR 7's registries and bottom panel, `internal/paper`, stage 3's replay (`replay.Session`, `shell/replay.go`; PR 7 adds the step hook, which stage 3 doesn't have), stage 2's position tools.

**Spec:** overview decisions 3, 11 to 13, H2, H4; measurements 2 (Trade, x 1287.3, 60.8 × 28 outlined pill), 10 (Buy 1 X @ P limit ⌥⇧B, Sell 1 X @ P stop, Add order on X at P… ⇧T), 23.7 (Settings › Trading), [A4] (the panel, the ticket, the chart's buttons and lines, Replay Trading); stage 2's plan ("Create limit order" on a position's toolbar); stage 3's ("Replay trading").

> **Refreshed 2026-12-15** against `main` at `eb48466e` (stage 3 PRs 1 to 8, 10 and 11 merged) and PR 1's branch at `d2b39df5`. What changed:
>
> - `main` has no step hook. PR 7 adds it; its place is the end of `tryApply` in `shell/replay.go`. T40 now says which charts feed the account, that a forming bar is one bar over several steps, and that a jump fills nothing.
> - Trade's place is right of Settings, where the header has no group yet; PR 7 adds it (`afterSettings`), shared with PR 11's snapshot.
> - The panel and ticket are per tab, the live account per process; lines are per slot, and a replaying chart shows the replay account's. T36, T37, T38.
> - `lastClose` reads past the replay's cut, so the chart's menus would name limit and stop by a future price in replay; T38 changes it.
> - "Create limit order" needs a toolbar control that does something (PR 8's), and ⌥⇧B in a page needs `PageHasAltShift`. T38.
>
> **Ruled by the orchestrator, 2026-12-15:** one replay paper account stays (decision 13): two tabs that replay at different moments trade on the same one, and a fill in one shows in the other. This PR doesn't start before TM2 has settled where the Trading panel goes (decision 3).

## Global Constraints

The overview's apply. For this PR:

- Branch `app/stage-4-9-trading`, cut from `main` once PR 8 has merged (track A) **and TM2's row for the Trading panel's place is settled** in section [A4] (ruled by the orchestrator, 2026-12-15). The plan has the panel at the bottom; if TM2 finds it at the right, T36 and decision 3 change before any code.
- **The shell never fills the live account.** It shows what the engine says; a placed order shows as working until the engine's answer.
- **Replay trading is the shell's:** fills at the replayed bar's path, written to `replayPaper` only, one `State.Update` per fill.
- Quantities are in units; prices in the symbol's decimals (the series' `decimals`).
- Nothing is placed by a single click unless One-click trading is on (H2), as on TradingView.

## Review Focus

- **Dragging an order line past the market.** A buy limit dragged above the last price. Expected: as TradingView (P until TM2): the order becomes marketable and fills at the next price; a stop dragged the wrong side is refused with the engine's message. Task T38 `TestALimitDraggedThroughTheMarket`.
- **A position on a symbol not on any chart.** Expected: listed with its P&L from the hub's price; no line anywhere. Task T36 `TestAPositionOffTheChartsIsListed`.
- **The account changed by another surface** (the page closes a position the desktop shows). Expected: the desktop's panel and lines follow within one event. Task T36 `TestAnotherSurfacesChangeShows`.
- **Replay trading across a symbol change or Jump to real-time.** Expected: the account keeps its positions (P until TM2); the panel says the replay ended. Task T40 `TestReplayAccountOutlivesTheReplay`.

---

### Task T36: The Trade button and the Trading panel

**Files:**
- Create: `internal/desktop/shell/trading.go`, `trading_test.go`, `tradingpanel.go`, `tradingpanel_test.go`, `internal/webclient/trading.go`, `trading_test.go`, `cmd/tradecraft-desktop/wire_trading.go`, `cmd/tradecraft-web/wire_trading.go`, `internal/desktop/icons/src/trade.svg`
- Modify: `cmd/tradecraft-web/events.go` (the `paper` event)

**Interfaces:**
- Consumes: `TradingData`, `addHeaderItem` (PR 7's `afterSettings` group: `rightGroup` is drawn before the Settings button, and section 2 has Settings at 1131.3, Take a snapshot at 1207.3 and Trade at 1287.3. PR 11 puts the snapshot in the group at order 10 and this PR Trade at 20), `addBottomTab` ("trading", "Trading Panel" (P)), `paper.Account.Equity`, quotes from `Data.Quotes` for symbols off the charts.
- `Changed` calls on the engine's goroutine: the shell keeps the account under a mutex and reads it in the next frame. A hidden tab keeps the account, asks for no frame and no quotes; `Shell.price` is a shell's own, so a position off this tab's charts gets its price from `Data.Quotes` while the panel shows.
- Produces: `type tradingPanel struct{ /* tabs, tables, the account */ }`, `func (s *Shell) account() paper.Account`.

- [ ] **Step 1: Read** [A4]'s rows for the button, Paper Trading's connect, the panel's head, account summary and tabs into the test's table.
- [ ] **Step 2: Write the failing tests:** `TestTheTradeButton` (section 2's box and outline, its place at 1280; P: "Trade"); `TestTradeOpensThePanel` (the bottom panel on its tab; Paper Trading connected at once, TradeCraft having no other broker, P); `TestTheAccountSummary` (balance, equity, realized and unrealized P&L, from a fixture account with two positions); `TestThePositionsTab` (columns per [A4]; a row's close button is one `Close`); `TestTheOrdersTab` (a row's cancel is one `Cancel`; modify opens the ticket); `TestTheHistoryTab` (a delayed fill says delayed; one after a gap says so); `TestResetAsksFirst` (a dialog with the starting balance, 100,000 (P); one `Reset`); `TestCommissionSettings` (TradingView's dialog per [A4]: off by default, percent, fixed per order, per contract; an account from today's browser shows its `feePct` as a percent); `TestAPositionOffTheChartsIsListed`; `TestAnotherSurfacesChangeShows` (the page, and another tab's shell on the same `TradingData`); `TestAHiddenTabsPanelAsksNoQuotes`; `webclient`: `TestTradingOverHTTP`, `TestThePaperEventUpdates`.
- [ ] **Step 3: Run** `go test ./internal/desktop/shell/ ./internal/webclient/ -run 'TradeButton|TradeOpens|AccountSummary|PositionsTab|OrdersTab|HistoryTab|ResetAsks|CommissionSettings|PositionOffTheCharts|AnotherSurfaces|HiddenTabsPanel|TradingOverHTTP|PaperEventUpdates'`. Expected: FAIL.
- [ ] **Step 4: Implement;** `go generate ./internal/desktop/icons`.
- [ ] **Step 5: Run** the packages and `build/wasm-imports.sh`. Expected: PASS.
- [ ] **Step 6: Commit** `git commit -m "Trading: the Trade button and the Trading panel on the paper account"`

---

### Task T37: The order ticket

**Files:**
- Create: `internal/desktop/shell/orderticket.go`, `orderticket_test.go`

**Interfaces:**
- Consumes: `TradingData.Place`, `Modify`; the kit's number fields, tabs, checkboxes.
- The ticket is the shell's own and for a symbol: it stays when the chart it was opened from changes symbol or goes. One opened for a chart in replay is the replay account's (T40), keeps its slot, and `closeDialogsOf` closes it.
- Produces: `type orderTicket struct{ /* side, type, qty, prices, brackets */ }`, `func (s *Shell) openTicket(symbol string, side paper.Side, typ paper.OrderType, price float64, modify string)`.

- [ ] **Step 1: Read** [A4]'s ticket rows into the test's table (P: a side panel 300 wide at the right of the chart, as TradingView's).
- [ ] **Step 2: Write the failing tests:** `TestTheTicketsTabs` (Market, Limit, Stop, Stop Limit, or [A4]'s); `TestMarketShowsTheLastPrice`; `TestLimitTakesItsPrice`; `TestStopLimitTakesBoth`; `TestBracketsInPriceTicksMoneyAndPercent` (each converted to the price sent: a long at 100 with a stop 2% away sends 98); `TestTheOrderInfoLines` (the value, the commission, per [A4]); `TestBuyIsOnePlace`; `TestATicketsRetryKeepsItsCID` (a `Place` that times out is sent again with the same `cid`; the button stays disabled meanwhile); `TestAModifySendsModify`; `TestARejectionShowsTheEnginesMessage`; goldens: the ticket for a limit buy with brackets, both themes.
- [ ] **Step 3: Run** `go test ./internal/desktop/shell/ -run 'TicketsTabs|MarketShows|LimitTakes|StopLimitTakes|BracketsIn|OrderInfo|BuyIsOne|RetryKeepsItsCID|ModifySends|RejectionShows'`. Expected: FAIL.
- [ ] **Step 4: Implement.**
- [ ] **Step 5: Run** the package; draw the goldens in CI. Expected: PASS.
- [ ] **Step 6: Commit** `git commit -m "Trading: the order ticket with brackets"`

---

### Task T38: Trading on the chart

**Files:**
- Create: `internal/desktop/shell/orderlines.go`, `orderlines_test.go`, `buysell.go`, `buysell_test.go`, `tradingmenus.go`
- Modify: `internal/desktop/shell/chartmenu.go` (`lastClose`), `drawtoolbar.go` and `internal/desktop/drawings/tool_positions.go` ("Create limit order"), `keys.go` (`PageHasAltShift` reads the added bindings too)

**Interfaces:**
- Consumes: `Chart.SetPriceLines("orders", …)`, `PriceLineEvents`, `Chart.SetLegendExtras("trading", …)` and `LegendExtraEvents` for the Buy and Sell buttons beside the symbol's values, `addMenuRow` (`MenuChart` rows of H4 with ⌥⇧B and ⇧T; `MenuPositionTool` "Create limit order"), `addBinding`.
- From stage 2's code: the chart's right-click menu (`internal/desktop/shell/chartmenu.go`, 16 rows) and the + button's menu (`internal/desktop/chart/plusbutton.go`) already show the order rows ("Buy 1 X @ P limit" or "Sell 1 X @ P limit", the stop row, "Add order on X at P…" ⇧T), disabled. Both menus are built in `chartmenu.go`. This task enables those rows; it doesn't add them again.
- `positionToolbar` leaves "Create limit order" out (`tool_positions.go` says it is stage 4's); a `Control` only writes a key of the drawing, so it is PR 8's control that does something (T33).
- Each slot gets its own symbol's lines, in `forEachSlot`, and the events are read per slot, as PR 8's alert lines. A chart that replays shows the replay account's lines and not the live account's.
- **A bug on `main`, found 2026-12-15 and being fixed on its own:** the chart's right-click and + menus read `lastClose` past a replay's cut, so they word limit and stop by a future price. The rows are disabled, so only the words are wrong. If the fix has merged, this task keeps its test and drops the change. `lastClose` is the last of `Chart.Data`'s bars, which in replay is a bar after the cut: the menus' limit and stop words and the ticket's price take the last bar shown instead (`s.chart.Replay()`: its `Forming`, else the bar at `End`).
- `key` reads the added bindings before the letters, so ⇧T doesn't open symbol search. In a page ⌥⇧B and ⌥⇧S need `PageHasAltShift`, which knows only the drawing tools' keys.
- Produces: `func (s *Shell) orderLines(sl *slot) []chart.PriceLine`, `type buySell struct{ /* the two buttons with bid and ask */ }`.

- [ ] **Step 1: Write the failing tests:** `TestAPositionLine` (its entry price, its label with side, quantity and P&L in money (H2's default), the ×); `TestAnOrderLine` (type, quantity, price; the ×); `TestBracketLines` (take profit and stop loss above and below, dashed (P)); `TestDraggingAnOrderModifiesIt` (one `Modify` at the drop); `TestDraggingABracketModifiesIt`; `TestALimitDraggedThroughTheMarket`; `TestTheCloseXClosesOrCancels`; `TestBuySellButtonsInTheStatusLine` (shown when Settings › Trading's Buy/sell buttons is on; a click opens the ticket, or places at once with One-click trading); `TestTheChartMenusTradingRowsAreEnabled` (stage 2's three disabled rows of H4, now enabled, with the price under the pointer; Buy below the price is a limit, above a stop, as TradingView words them; from stage 2's code); `TestThePlusButtonsOrderRowsAreEnabled` (from stage 2's code); `TestAnOrderDragIsNotAnUndoEntry` (stage 2's undo holds zoom, scale, drawings and interval changes; an order lives with the broker, and TradingView's undo doesn't move it back, so a drag adds no entry; check on tradingview.com and flip the test if it differs; from stage 2's code); `TestOptionShiftBOrS` (stage 2's limit row carries ⌥⇧B below the last close and ⌥⇧S above it, with Sell as the limit; from stage 2's code); `TestShiftTOpensTheTicket` (and no symbol search); `TestTheMenusInReplayGoByTheCut`; `TestTwoChartsOfOneSymbolShowTheOrder`; `TestAReplayingChartHidesTheLiveLines`; `TestCreateLimitOrderFromALongPosition` (the tool's entry, target and stop become a limit with brackets in the ticket); goldens: a chart with a position, an order and brackets, both themes.
- [ ] **Step 2: Run** `go test ./internal/desktop/shell/ -run 'PositionLine|AnOrderLine|BracketLines|DraggingAnOrder|DraggingABracket|DraggedThroughTheMarket|CloseX|BuySellButtons|TradingRowsAreEnabled|PlusButtonsOrderRows|OrderDragIsNotAnUndo|OptionShiftB|ShiftTOpens|InReplayGoByTheCut|ShowTheOrder|HidesTheLiveLines|CreateLimitOrder'`. Expected: FAIL.
- [ ] **Step 3: Implement.**
- [ ] **Step 4: Run** the package; draw the goldens in CI. Expected: PASS.
- [ ] **Step 5: Commit** `git commit -m "Trading: positions, orders and brackets on the chart, Buy and Sell, and the menus' rows"`

---

### Task T39: Settings › Trading and executions' notifications

**Files:**
- Create: `internal/desktop/shell/settings_trading.go`, `settings_trading_test.go`, `executions.go`

**Interfaces:**
- Consumes: `addSettingsSection` (Trading, 60), `state.TradingSettings`, `TradingData.Changed`'s executions, `Notifier` (the execution sound), the kit's toast.
- A toast of an execution shows in a window's shown tab only, as an alert's (PR 8, T35).
- Produces: nothing new to call.

Rows (H2, section 23.7), each doing what its name says for the paper account: Buy/sell buttons; One-click trading; Execution sound with its sound select; Show only rejection notifications; Positions and orders, with Reverse position button and Trading controls [Visible on mouse over]; Project order for market orders; Profit and loss value with Positions [Money] and Brackets [Money]; Execution marks and Execution labels (marks on the bars where fills happened, through `Chart.SetTradeMarks`' layer shared with the tester, P); Extended price lines across the entire chart width; Order and position alignment [Right]; Orders, executions, and positions in chart snapshots.

- [ ] **Step 1: Write the failing tests:** `TestSettingsTradingRows` (in order, with section 23.7's defaults); `TestEachRowActs` (one subtest per row: its effect on the lines, buttons or toasts); `TestAnExecutionToastAndSound`; `TestOnlyRejections`; goldens of the section, both themes.
- [ ] **Step 2: Run** `go test ./internal/desktop/shell/ -run 'SettingsTrading|EachRowActs|ExecutionToast|OnlyRejections'`. Expected: FAIL.
- [ ] **Step 3: Implement.**
- [ ] **Step 4: Run** the package. Expected: PASS.
- [ ] **Step 5: Commit** `git commit -m "Trading: Settings › Trading's rows and execution notifications"`

---

### Task T40: Replay Trading, and the checks

**Files:**
- Create: `internal/desktop/shell/replaytrading.go`, `replaytrading_test.go`, `golden_cases_trading_test.go`, `golden_trading_test.go` (the `golden` tag's half), `exit_trading_test.go`

**Interfaces:**
- Consumes: `paper.Account` on `state.ReplayPaper`, stage 3's `replay.Session`, `addReplayStepHook` (PR 7: run from `tryApply`, `shell/replay.go`, once every chart shows the step and `rp.sess.At` is the step's moment), `addBottomTab` ("replay-trading", "Replay Trading", shown while a replay runs).
- A replay is one `Session` for the layout, and in all-charts mode the hook runs for every chart that replays. The account gets each symbol's price once a step, from the chart of that symbol with the shortest interval. The bar at the cut may be the one of the step before, grown (`chart.Replay.Forming`, with an update interval shorter than the chart's): then it is `OnForming` from the last one seen, and `OnBar` only for a bar that is new. A start, a jump to another moment and a change of update interval are no step: they set the last bar seen and fill nothing (P).
- A symbol change on a chart that replays ends the replay (`replayInUpdate`), as hiding the tab pauses it (`SetHidden`).
- The fill is written with `s.update`, which touches no layout: `replayPaper` is the state's, one for every layout and tab.
- Produces: `type replayTrading struct{ /* the account, its panel */ }`.

- [ ] **Step 1: Read** [A4]'s Replay Trading rows.
- [ ] **Step 2: Write the failing tests:** `TestTheReplayTradingTabShowsDuringReplay`; `TestAMarketOrderFillsAtTheReplayedClose`; `TestALimitFillsOnTheBarsPath`; `TestAFormingBarFillsOnce` (update interval 1h on a daily chart: 24 steps of one bar fill a crossed limit once, at its price); `TestTwoChartsOfOneSymbolFillOnce`; `TestAJumpFillsNothing`; `TestOneUpdatePerReplayFill`; `TestTheLiveAccountIsUntouchedDuringReplay`; `TestReplayAccountOutlivesTheReplay`; `TestTodaysReplayPaperReads` (a `replayPaper` written by today's browser); `TestExitTrading` (place a market buy, a limit sell with brackets, drag the limit, close half the position from its line, reset; replay three bars and trade; reload on the same store: the same; today's browser version's fixture reads `paper` and `replayPaper`).
- [ ] **Step 3: Run** `go test ./internal/desktop/shell/ -run 'ReplayTrading|FillsAtTheReplayed|FillsOnTheBars|FormingBarFills|OfOneSymbolFill|JumpFillsNothing|OneUpdatePerReplay|LiveAccountIsUntouched|OutlivesTheReplay|TodaysReplayPaper|ExitTrading'`. Expected: FAIL.
- [ ] **Step 4: Implement;** draw the goldens in CI (the Trading panel, Replay Trading), both themes, and look at each.
- [ ] **Step 5: Compare** the button, the panel, the ticket and the chart's lines with tradingview.com in both themes ([A4]); list what differs in the pull request.
- [ ] **Step 6: Commit** `git commit -m "Trading: Replay Trading on the practice account, golden images and exit checks"`

---

### Task T40a: The README

**Files:**
- Modify: `README.md` ("Desktop app (preview)": paper trading; the page's section)

- [ ] **Step 1: Write** how to open the Trading panel, place each order type with brackets, trade from the chart and its menu, drag and close lines, reset the account; that orders fill on the machine running TradeCraft with every window closed; Replay Trading's separate account.
- [ ] **Step 2: Check** each on a temp `-home` and `-port 0`.
- [ ] **Step 3: Commit** `git commit -m "README: paper trading and replay trading in the app"`

## Self-review notes

- **Checked against what it builds on:** T23's `paper` API and T24's routes and `paper` event; PR 7's `TradingData`, bottom panel and `SetPriceLines`; stage 3's replay and `replayPaper` left untouched there.
- **Checked in the code (2026-12-15):** `header.go`'s groups, `chartmenu.go`, `tool_positions.go`, `keys.go`, `replay.go`'s `tryApply`, `stepOnce` and `replayInUpdate`, `chart/replaycut.go`, `Shell.SetHidden`, `state.ReplayPaper` (raw JSON).
- Fills come from the server (T24: written first, a `cid` per order); the ticket makes the `cid` once per order and keeps it across a retry (`TestATicketsRetryKeepsItsCID` in T37).
- Execution marks use the trade-marks layer that PR 7's T28 draws, the same one the tester's marks use; neither track draws it.
