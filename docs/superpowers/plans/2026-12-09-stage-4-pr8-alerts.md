# Stage 4, PR 8: Alerts in the Window and the Page Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** TradingView's alerts on both surfaces: the header's Alert button and ⌥A open the Create alert dialog; every "Add alert…" entry (chart menu, the price scale's +, a drawing, an indicator's legend, a compare's legend, a watchlist row, a list) opens it filled in; the Alerts page in the rail lists alerts and their log with Edit, Pause, Restart, Clone and Remove; active alerts draw their lines on the chart and can be dragged; a firing alert shows a toast in every open window and page, and the process notifies once (PR 7's `notifyEvents`: its sound at the alert volume and, on the desktop, an OS notification, with or without a window); Settings › Alerts has its four rows.

**Architecture:** The shell keeps alerts as `json.RawMessage` from `AlertsData` and types only what it shows (`alertView`), so fields of the server's it doesn't know are sent back untouched on Edit. `alertSeed` is what an entry point knows (symbol, interval, operand, price, drawing id, study key); `openAlertDialog(seed)` builds the dialog's state from it. Lines come from the slot's alerts on its symbol through `Chart.SetPriceLines("alerts", …)`; a drop PATCHes the price. Fired events arrive from `AlertsData.Fired` (the desktop in process, the page on the `alert` event), and become a toast in the shown tab of each window; the sound and the OS notification are the process's (PR 7), never the shell's. One desktop process has a shell per tab (`desktop.newShell`, `cmd/tradecraft-desktop/windows.go`) and one alerts engine: every shell reads the same `AlertsData`, and the page, dialog and lines are each shell's own.

**Tech Stack:** Go 1.27.1, the kit, PR 7's registries, `Chart.SetPriceLines`, `Notifier`; `internal/webclient/alerts.go` over `/api/alerts`.

**Spec:** overview decisions 4 to 9, 27, H1, H4, H5; measurements 2 (Create alert, x 475.6, 77.8 × 38, icon and label), 6.2 (the row menu), 10 (the chart menu's "Add alert on X at P…" ⌥A), 12 (⌥A), 23.7 (Settings › Alerts), [A4] (the dialog, the page, toasts, lines; TM2), [P4] (watchlist alerts, counts); stage 2's plan ("Alert on a drawing"), stage 3's ("Alerts on a compare symbol").

> **Refreshed 2026-12-15** against `main` at `eb48466e` (stage 3 PRs 1 to 8, 10 and 11 merged) and PR 1's branch at `d2b39df5`. What changed:
>
> - One process has a shell per tab and one engine: the dialog, page and lines are per shell, the list is read from the one `AlertsData`, and only a window's shown tab shows a toast (`Shell.Toast` would keep a hidden tab's until it shows). T31, T34, T35.
> - The alert lines are per slot, and the dialog keeps its slot and closes through `closeDialogsOf`. T32, T35.
> - T33's entry points as they are: Alert goes in `afterIndicators` at order 10 and takes Replay's separator; `Behaviour.Toolbar` holds only controls that write a key; the drawing's menu has no alert row; an indicator's legend row and a watchlist row have no menu, and a compare's More does nothing.
> - Files that T31 and T35 change and didn't name: `cmd/tradecraft-web/events.go`, `internal/webclient/client.go`, `internal/desktop/kit/toast.go`, and the `golden` half of the golden scenes.
> - A page gets an added ⌥ key only when `PageHasAlt` knows it (T33).

## Global Constraints

The overview's apply. For this PR:

- Branch `app/stage-4-8-alerts`, cut from `main` once PR 7 has merged (track A).
- **An Edit sends only what changed** (a PATCH of the changed keys), so the server's counters and fields the shell doesn't show survive (T22's `TestAPatchKeepsTheFiredCount` from the client's side).
- Opening the dialog writes nothing; Create is one `Add`, Save one `Update`.
- The dialog's numbers come from [A4]; where it couldn't be measured the code says (P) and the pull request lists it.

## Review Focus

- **An alert on a symbol that isn't on any chart.** Expected: it is listed and fires; it draws nowhere. Task T34 `TestAnAlertOffTheChartsIsListed`.
- **Dragging an alert line while the server fires it.** Expected: the drop's PATCH carries only the price; the fired count and `active` the server set stay. Task T35 `TestADropDuringAFireKeepsTheFire`.
- **Fifty alerts firing at once** (a watchlist alert on a market open). Expected: toasts stack to TradingView's most (P: 5) with "+45 more" (our words); the process plays one sound and sends one OS notification summing them. Task T35 `TestABurstIsSummed`.
- **The page in a background tab.** Expected: the toast waits for the tab; the browser notification shows at once if allowed and the host leaves notifying to the page (decision 9). Task T35 `TestABackgroundPageNotifies`.

---

### Task T31: Alerts' data on both surfaces, and seeds from everywhere

**Files:**
- Create: `internal/desktop/shell/alerts.go`, `alerts_test.go`, `alertseed.go`, `alertseed_test.go`, `internal/webclient/alerts.go`, `alerts_test.go`, `cmd/tradecraft-desktop/wire_alerts.go`, `cmd/tradecraft-web/wire_alerts.go`
- Modify: `cmd/tradecraft-web/events.go` (the page's `events` listens for `state` and `indicators` only: it gains `alert`), `internal/webclient/client.go` (it has `get` and `post`, and a PATCH for the state alone: `/api/alerts/{id}` needs PATCH and DELETE, through `do`)

**Interfaces:**
- Consumes: `AlertsData`, `addWiring`, `alerts.Manager` (desktop), `/api/alerts`, the `alert` event (page).
- Produces:

```go
type alertView struct {
	ID, Symbol, Watchlist, TF, Name, Message, Trigger, Status string // Status: "active", "stopped", "triggered", "expired", "stale"
	Conds   []alertCond
	Expires time.Time
	NextReport bool // the engine's expires "nextReport": the alert stops after the next report
	Fired   int
	LastFired time.Time
	Raw     json.RawMessage
}
type alertCond struct {
	Left, Op, Right, Right2 json.RawMessage
	Bars   int
	Figure string // "eps" or "revenue" on an earnings condition (the engine's figure)
}
type alertSeed struct {
	Symbol, TF string
	Left       json.RawMessage // "close", {"key":"ema_1","output":"value"}, {"line":{…drawing}}, {"financial":…}
	Price      float64         // the right side for a price alert
	Drawing    string          // a drawing's id
	Study      string          // a study's key
	Compare    string          // a compare symbol
	Watchlist  string
	Earnings   string // "eps" or "revenue", seeded from the chart's Earnings mark (decision 22; from TradingView's help pages, section 34.3)
}
func (s *Shell) seedFromChart(sl *slot, price float64) alertSeed
func (s *Shell) seedFromDrawing(sl *slot, id string) alertSeed // trend, ray, extended, hline, hray, channel (help)
func (s *Shell) seedFromStudy(sl *slot, key string) alertSeed
func (s *Shell) seedFromCompare(sl *slot, sym string) alertSeed
func (s *Shell) seedFromWatchlist(list string) alertSeed
```

The list is the shell's, not a slot's: `Fired` and the answers arrive on other goroutines, so they go under a mutex and the next frame reads them, as `slot.live`'s queue is read. A hidden tab (`Shell.Hidden`) keeps the list current and asks for no frame. A seed's drawing is looked up with `readDrawings` (`drawscope.go`), since it may be the chart's own, the layout's or global; its study's key is the indicator's `uid`.

`seedFromEarnings` is not built here. PR 15's T67 builds it with the chart's Earnings mark and calls it from there, then opens the dialog with the seed (decision 22; from TradingView's help pages, section 34.3).

- [ ] **Step 1: Write the failing tests:** `TestAlertViewReadsTodaysAlerts` (the server's fixture of T22: every field shown, an earnings alert's `Figure` and `NextReport` among them, `Raw` kept); `TestAnEditSendsOnlyTheChange`; `TestSeedFromChartIsCrossingThePrice` (P until TM2: "Crossing", the clicked price rounded to the scale's tick); `TestSeedFromATrendline` (the `line` operand as today's browser writes it); `TestSeedFromAHorizontalLineIsItsPrice`; `TestSeedFromAStudyIsItsFirstOutput`; `TestSeedFromACompare` (`{"symbol": "NASDAQ:MSFT", "field": "close"}`); `TestSeedFromAWatchlist`; `webclient`: `TestAlertsOverHTTP`, `TestFiredFromTheEventStream`.
- [ ] **Step 2: Run** `go test ./internal/desktop/shell/ ./internal/webclient/ -run 'AlertView|EditSendsOnly|SeedFrom|AlertsOverHTTP|FiredFromThe'`. Expected: FAIL.
- [ ] **Step 3: Implement.**
- [ ] **Step 4: Run** the packages and `build/wasm-imports.sh`. Expected: PASS.
- [ ] **Step 5: Commit** `git commit -m "Alerts: their data on the desktop and in the page, and what each entry point seeds"`

---

### Task T32: The Create alert dialog

**Files:**
- Create: `internal/desktop/shell/alertdialog.go`, `alertdialog_test.go`, `internal/desktop/icons/src/alert.svg`
- Modify: `internal/desktop/icons/icons_gen.go`, `internal/desktop/shell/slot.go` (`closeDialogsOf` closes the alert dialog of a chart that goes)

**Interfaces:**
- Consumes: `alertSeed`, the kit's dialog, select, text field, number field, calendar (expiration), checkbox, tabs; `Notifier.Sounds`; `market.Source.Metrics` for the eleven valuation metrics of decision 22 (stocks only); `market.Source.Calendar`'s earnings rows (`market.CalendarRow`'s `EPSActual`/`EPSEstimate`/`RevenueActual`/`RevenueEstimate`) for an earnings figure's published actual and estimate; the slot's studies and drawings for the source list.
- The dialog keeps the slot it was opened for, as `picker.slot` and `settings.slot` do, and reads its studies and drawings through `onSlot` after another chart has become active. One opened from a watchlist or the Alerts page has no slot.
- Produces: `type alertDialog struct{ /* the form */ }`, `func (s *Shell) openAlertDialog(seed alertSeed)`, `func (s *Shell) editAlert(id string)`.

- [ ] **Step 1: Read** section [A4]'s dialog rows and write the dialog's measured sizes, controls and menus into the test file's table; where [A4] has none, the overview's proposal (the kit's dialog with Settings and Notifications tabs) and (P).
- [ ] **Step 2: Write the failing tests:** `TestTheDialogsControlsInOrder` (from the table); `TestTheConditionSourceLists` (the symbol's price, each study's outputs, each drawing that can carry an alert, compares, the eleven valuation metrics when the symbol is a stock and none when it is not, from TradingView's help pages, section 34.3; EPS and revenue are not in this list); `TestFinancialOperandListsOnlyValuationMetrics` (market cap, P/E, PEG, P/B, price to tangible book, P/S, price to cash flow, price to free cash flow, dividend yield, buyback yield, earnings yield, stocks only; no statement metric, EPS or revenue, from TradingView's help pages, section 34.3); `TestTheEarningsAlertForm` (seeded from the Earnings mark, on NYSE, NASDAQ and AMEX symbols only: EPS or Revenue, then Published, Beats estimates by N %, Misses estimates by N %, Greater than, Less than, and Next report or Open-ended expiry; not offered in a multi-condition or a watchlist alert, from TradingView's help pages, section 34.3); `TestTheOperatorsAreTradingViews` (the thirteen names in [A4]'s order, `>=` and `<=` not offered); `TestAChannelOperatorAsksTwoValues`; `TestAMovingOperatorAsksBars`; `TestPriceAlertTriggers` (a price alert from the chart menu: Only Once and Every Time, no interval shown); `TestIntervalAlertTriggers` (from an indicator or a drawing: the four, with the interval); `TestAddConditionUpToFive` ("Add condition" adds a condition on the same symbol, each shown as a button with its preview that opens it again (help); a sixth isn't offered; once there are two, the triggers are the four); `TestNoAddConditionOnAWatchlist` (P until TM4: the help doesn't say); `TestAnAnyAlertKeepsAny` (an alert from today's browser with `match: "any"` shows it and saves it unchanged); `TestExpirationOpenEndedForOtherAlerts` (a chart alert: Open-ended offered and chosen until the user sets a date (P: the first choice, section 34.2); an EPS/revenue alert from the Earnings mark: Next report or Open-ended); `TestWatchlistExpirationHasNoOpenEnded` (no Open-ended choice on a watchlist alert, a date must be set before Create, from TradingView's help pages, section 34.1); `TestTheNameAndMessage` (the message's placeholders as [A4] lists them, P: `{{ticker}}`, `{{close}}`, `{{time}}`); `TestNotificationsDefaults` (in app and pop-up on, sound on with the first sound for 2 s (P), webhook empty); `TestCreateIsOneAdd`; `TestSaveIsOneUpdateOfTheChange`; `TestAServerRefusalShowsInTheDialog` (a 400's message under the field it names); `TestEscCancels`; `TestTheDialogKeepsItsChart` (two charts: opened on the first, the second made active: the source list is still the first's; the grid made smaller so that the first goes: the dialog closes and writes nothing); goldens: the dialog from a price, from a drawing and with a channel operator, both themes.
- [ ] **Step 3: Run** `go test ./internal/desktop/shell/ -run 'DialogsControls|ConditionSource|FinancialOperand|EarningsAlertForm|OperatorsAre|ChannelOperator|MovingOperator|AlertTriggers|AddCondition|NoAddCondition|AnyAlertKeepsAny|Expiration|NameAndMessage|NotificationsDefaults|CreateIsOne|SaveIsOne|ServerRefusal|EscCancels|DialogKeepsItsChart'`. Expected: FAIL.
- [ ] **Step 4: Implement;** `go generate ./internal/desktop/icons`.
- [ ] **Step 5: Run** the package; draw the goldens in CI and look at each. Expected: PASS.
- [ ] **Step 6: Commit** `git commit -m "Alerts: TradingView's Create alert dialog"`

---

### Task T33: The Alert button, ⌥A and every "Add alert…"

**Files:**
- Create: `internal/desktop/shell/alertentries.go`, `alertentries_test.go`
- Modify: `internal/desktop/shell/replaybar.go` (Replay's `Separated` goes while Alert is in the header), `drawtoolbar.go`, `drawmenu.go`, `internal/desktop/drawings/behaviour.go` and `tool_lines.go` (a control that does something), `studies_edit.go` and `internal/desktop/chart/legend_input.go` (an indicator row's menu, unless stage 3's PR 9 has built it), `compare.go` (`compareEvent`'s `ActMore`), `keys.go` (`PageHasAlt` reads the added bindings too)

**Interfaces:**
- Consumes: `addHeaderItem` (`Group: afterIndicators`, `Order: 10`, `Separated: true`; Replay is there at 20. Section 2 has one separator, before Alert, and none between Alert and Replay; on `main` Replay has `Separated: true`, which goes here, and the header's goldens are drawn again. The Indicators chevron comes with stage 3's PR 9, not merged yet, at an order under 10), `addBinding`, `addMenuRow` (`MenuChart` "Add alert on X at P…" ⌥A; `MenuPriceScale` and the crosshair's + button's menu; `MenuDrawing` "Add alert…"; `MenuLegendStudy` "Add alert on <study>…"; the compare legend row's More; `MenuWatchlistRow` "Add alert on X…"; `MenuWatchlistList` "Add alert on the list…"), the seeds.
- From stage 2's code: the chart's right-click menu (`internal/desktop/shell/chartmenu.go`, 16 rows) and the + button's menu (`internal/desktop/chart/plusbutton.go`) already show "Add alert on X at P…" ⌥A, disabled. Both are built in `chartmenu.go` (`openChartMenu`, `openPlusMenu`); the chart only draws the + button. This task enables those rows; it doesn't add them again. An indicator pane's chart menu has no alert row. On a drawing, "Add alert…" goes into `openDrawingMenu` (`drawmenu.go`), which has no alert row on `main`, and into the selected drawing's toolbar. A `Behaviour.Toolbar` entry is a `Control` that writes a key of the drawing, so the toolbar needs a `ControlKind` that runs something (P: `AddAlert`), which PR 9's "Create limit order" uses too.
- An indicator's legend row has Hide, Settings and Remove and no menu on `main`; a compare's row has More, whose click (`chart.ActMore`) does nothing yet. Stage 3's PR 9 plans a menu on the indicator's row: take it if it has merged, else build it here with this one row. The compare's More opens a menu with the alert row (P: TradingView's wasn't opened).
- A watchlist row has no right-click menu on `main`; PR 13 opens it on track C. This task registers its row with `addMenuRow`, and the row shows once that menu exists.
- A key added with `addBinding` and `Web: true` doesn't reach the shell in a page by itself: `webclient.Forward` asks `shell.PageHasAlt`, which reads only `keys.go`'s own table.
- Produces: the entries; nothing new to call.

- [ ] **Step 1: Write the failing tests:** `TestTheAlertButtonIsInItsPlace` (x after the Indicators chevron's separator, 77.8 × 38 with icon and "Alert", tooltip "Create alert", section 2); `TestTheAlertButtonLosesItsLabelWhenNarrow` (section 2.2); `TestOptionAOpensTheDialog` (on the active chart's last price); `TestOptionADoesNothingInATextField`; `TestTheChartMenusAlertRowIsEnabled` (stage 2's disabled row, now enabled: its text with the price under the pointer, its key hint; from stage 2's code); `TestTheDrawingMenusRow` (on a Trendline; not on a Text); `TestTheDrawingToolbarHasAddAlert` (a `Behaviour.Toolbar` row on a Trendline, none on a Text; from stage 2's code); `TestTheStudyMenusRow`; `TestTheWatchlistRowsRow` (the registered row and its seed; the menu itself is PR 13's); `TestTheCompareRowsMore`; `TestOneSeparatorBeforeAlert`; `TestPageHasTheAddedAltKeys`; `TestTheListMenusRow`; `TestThePlusButtonsAlertRowIsEnabled` (stage 2's disabled row in the + button's menu, now enabled; from stage 2's code).
- [ ] **Step 2: Run** `go test ./internal/desktop/shell/ -run 'AlertButton|OptionA|ChartMenusAlertRow|DrawingMenusRow|DrawingToolbarHasAddAlert|StudyMenusRow|WatchlistRowsRow|ListMenusRow|CompareRowsMore|OneSeparator|PageHasTheAdded|PlusButtonsAlertRow'`. Expected: FAIL.
- [ ] **Step 3: Implement.**
- [ ] **Step 4: Run** the package. Expected: PASS.
- [ ] **Step 5: Commit** `git commit -m "Alerts: the header's Alert button, ⌥A and every Add alert entry"`

---

### Task T34: The Alerts page and Settings › Alerts

**Files:**
- Create: `internal/desktop/shell/alertspage.go`, `alertspage_test.go`, `settings_alerts.go`, `settings_alerts_test.go`, `internal/desktop/icons/src/rail-alerts.svg`

**Interfaces:**
- Consumes: `addRailPage` (order 20, "Alerts"), `addSettingsSection` (Alerts, 70), `state.AlertSettings`.
- The page is each tab's own; whether it is open and its width are in `SharedPrefs`, so a new tab starts as the last one was left.
- Produces: `type alertsPage struct{ /* list, log, sort, filter */ }`.

Settings › Alerts (section 23.7): Chart line visibility: ☑ Alert lines ■ (the colour popup), ☑ Only active alerts; Notifications: ☑ Alert volume (a slider beside it, P until TM2), ☑ Automatically hide toasts.

- [ ] **Step 1: Read** [A4]'s page rows into the test's table.
- [ ] **Step 2: Write the failing tests:** `TestTheRailHasAlertsSecond`; `TestThePagesHeadAndTabs`; `TestARowShowsSymbolConditionAndStatus`; `TestTheRowMenu` (Edit, Pause or Restart, Clone, Remove, in [A4]'s order); `TestPauseIsOnePatch` (`active` false); `TestCloneIsOneAddOfTheSame`; `TestTheLogTab` (newest first, its time in the chart's zone); `TestAnAlertOffTheChartsIsListed`; `TestAClickOnARowShowsItsSymbol`; `TestSettingsAlertsRows` (the four, their defaults on, the volume 80 (P)); `TestAlertVolumeScalesTheSound` (a fake `Notifier` gets `Volume` 0.4 at 40); goldens: the page with three alerts and the log, both themes; Settings › Alerts.
- [ ] **Step 3: Run** `go test ./internal/desktop/shell/ -run 'RailHasAlerts|PagesHead|ARowShows|TheRowMenu|PauseIsOne|CloneIsOne|TheLogTab|OffTheCharts|ClickOnARow|SettingsAlerts|AlertVolume'`. Expected: FAIL.
- [ ] **Step 4: Implement;** `go generate ./internal/desktop/icons`.
- [ ] **Step 5: Run** the package; draw the goldens in CI. Expected: PASS.
- [ ] **Step 6: Commit** `git commit -m "Alerts: the rail's Alerts page with its log, and Settings › Alerts"`

---

### Task T35: Lines on the chart, toasts, sounds, OS notifications, and the checks

**Files:**
- Create: `internal/desktop/shell/alertlines.go`, `alertlines_test.go`, `alerttoast.go`, `alerttoast_test.go`, `golden_cases_alerts_test.go`, `golden_alerts_test.go` (the scenes' names and, built with the `golden` tag, their poses, as the other scenes have), `exit_alerts_test.go`
- Modify: `internal/desktop/kit/toast.go` (a toast is a text and a kind today: it gets a title, buttons and a most that show)

**Interfaces:**
- Consumes: `Chart.SetPriceLines("alerts", …)`, `PriceLineEvents`, the kit's toast, `Notifier`, `state.AlertSettings`.
- Each slot gets the lines of its own symbol, in `forEachSlot`, when the alerts, the settings or the slot's symbol change: two charts of one symbol both draw the line. `PriceLineEvents` are read in `layoutRegions`' loop over the slots, where `legendEvents` is, and a drag sends one PATCH whichever chart it was on. The lines are the chart's symbol's, so a compare's alert draws none. A chart in replay keeps its lines (P): the alerts run on live prices.
- `Shell.Toast` holds what it is given until the tab shows, which would show yesterday's fires when a hidden tab comes back. `showAlertToast` shows nothing while `s.Hidden()`; the log has them. A tab that wasn't shown since the launch has no shell.
- Produces: `func (s *Shell) alertLines(sl *slot) []chart.PriceLine`, `func (s *Shell) showAlertToast(ev json.RawMessage)`.

- [ ] **Step 1: Write the failing tests:** `TestActiveAlertsDrawLines` (a price alert on the chart's symbol: one line at its price in the Settings colour, its tag on the scale); `TestTwoChartsOfOneSymbolDrawTheLine`; `TestASymbolChangeMovesTheLines` (the old symbol's go in the same frame, `syncSymbol` on or off); `TestOnlyActiveHidesStopped`; `TestLinesOffHidesThem`; `TestDraggingALineMovesTheAlert` (one PATCH of the right side's price at the drop); `TestADropDuringAFireKeepsTheFire`; `TestAnAlertDragIsNotAnUndoEntry` (stage 2's undo holds zoom, scale, drawings and interval changes; an alert lives outside the chart, and TradingView's undo doesn't move it back, so a drag adds no entry and ⌘Z after it undoes the chart's last change; check on tradingview.com and flip the test if it differs; from stage 2's code); `TestAFireShowsAToast` (its text, its time, its buttons per [A4]); `TestAHiddenTabShowsNoToast` (`SetHidden(true)`, a fire, `SetHidden(false)`: no toast, the list and the log have it); `TestToastsHideByThemselvesWhenSet`; `TestTheDialogPreviewsTheSound` (picking a sound plays it once through `Notifier.Preview` at the alert volume); `TestTheShellNeverNotifiesTheOS` (a fire with three windows of one tab each: three toasts, no `Notifier` call; PR 7's `TestOneOSNotificationPerFireWithThreeWindows` covers the process); `TestABurstIsSummed`; `TestABackgroundPageNotifies`; `TestExitAlerts` (create from the chart menu, from a Trendline and from the watchlist list; drag one line; pause one; a fake hub fires one: toast, sound, log row; reload on the same store: the same; today's browser version's fixture lists them all).
- [ ] **Step 2: Run** `go test ./internal/desktop/shell/ -run 'DrawLines|DrawTheLine|MovesTheLines|HiddenTab|OnlyActiveHides|LinesOff|DraggingALine|DropDuringAFire|AlertDragIsNotAnUndo|ShowsAToast|ToastsHide|PreviewsTheSound|ShellNeverNotifies|BurstIsSummed|BackgroundPage|ExitAlerts'`. Expected: FAIL.
- [ ] **Step 3: Implement;** draw the goldens in CI (a chart with two alert lines; a toast), both themes, and look at each.
- [ ] **Step 4: Compare** the dialog, the page, a line and a toast with tradingview.com in both themes ([A4]); list what differs in the pull request.
- [ ] **Step 5: Commit** `git commit -m "Alerts: lines on the chart, toasts, sounds, OS notifications, golden images and exit checks"`

---

### Task T35a: The README

**Files:**
- Modify: `README.md` ("Desktop app (preview)": alerts; the page's section)

- [ ] **Step 1: Write** how to create an alert from the button, ⌥A, a drawing, an indicator, a compare and the watchlist; the operators and triggers; where the Alerts page and its log are; dragging a line; the alert volume; that alerts run on the machine running TradeCraft with every window closed.
- [ ] **Step 2: Check** each on a temp `-home` and `-port 0`.
- [ ] **Step 3: Commit** `git commit -m "README: alerts in the app"`

## Self-review notes

- **Checked against what it builds on:** T22's alert fields and operators; PR 7's `AlertsData`, registries and `SetPriceLines`; stage 2's drawing ids and the `line` operand today's browser writes for a drawn line (`alerts.Describe`'s "your drawn line").
- **Checked in the code (2026-12-15):** `chartmenu.go`, `drawmenu.go`, `drawtoolbar.go`, `headeritems.go`, `bindings.go`, `replaybar.go`, `compareEvent`, `legendEvent`, `closeDialogsOf`, `Shell.SetHidden`, `kit/toast.go`, `cmd/tradecraft-web/events.go`, `webclient.Forward`.
- Watchlist alerts are built (the server has them today); their dialog's form waits for [P4] and is (P) until then.
