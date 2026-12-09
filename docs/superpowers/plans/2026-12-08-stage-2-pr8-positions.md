# Stage 2, PR 8: Long and Short Position Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Add the Long position and Short position tools as TradingView has them: one click places a box of a default size, the target and the stop are dragged on their own, and the labels say how much is risked for how much.

**Architecture:** `drawings/tool_positions.go` holds both tools, which differ by a sign. The saved shape is v1's two points plus schema v2's `target` and `inputs`: the first point is the entry and the box's left edge, the second point's price is the stop and its time the right edge. `drawings/position.go` has the sums: the levels, the default box, the amounts, the quantity and what price did since the entry. Every edit rewrites `rr`, so a browser without the patch still draws the right target.

**Tech Stack:** Go 1.27.1, `internal/desktop/drawings`.

**Spec:** design "Drawing schema v2" ("Long and short positions"); measurements 25.2, 25.4 (rows Long position and Short position), 25.6 (the default box and its labels); drawing-tools spec 1.6 and section 7 answer 5; `web/js/drawings.js` (`long`, `short`, and `positionLevels` after Task D3). Overview: `2026-12-08-stage-2-overview.md`.

## Global Constraints

The overview's apply. For this PR:

- Branch `app/stage-2-8-positions`, cut from `app/stage-2-7-channel-fib`.
- The stop is always on its side of the entry (below for a long, above for a short) and at least one price step from it; so is the target on the other side (measured, section 30.4: dragged past the entry, each stops one tick from it; overview, decision 6). The browser computes the stop as `entry − dir · |entry − points[1].price|`, so a stop saved on the wrong side would be drawn on the right one there and the two would disagree.
- `rr` is `|target − entry| / |entry − stop|` after every edit that changes any of the three, written with the edit.
- A position without `target` (one the browser made) reads as `entry + dir · |entry − stop| · (rr or 2)`. The first edit of it in the app writes `target`.
- `inputs` is written only when the user changes an input. A position without it reads as Account size 1000, Lot size 1, Risk 25%, the dialog's defaults (25.4).
- The PnL rule is measured (section 30.4); the sums still marked (P) below weren't.

## Review Focus

- **A default box on a chart with one bar in view, a flat market, or prices near zero.** The default distance is 20% of the range of the bars in view, which can be 0. Expected: a distance of at least ten price steps (P), and a box at least one bar wide. Task D49 `TestTheDefaultBoxIsNeverEmpty`.
- **A risk of 0, an account of 0, a stop a hair from the entry.** Expected: the quantity is 0 or finite, never ±Inf or NaN, and the labels print a number. Task D51 `TestSumsNeverDivideByZero`.
- **A browser-made position whose second point is left of the first.** The browser draws from the smaller x for at least 40 px. Expected: the app draws the same box and its width handle is on the right edge. Task D49 `TestABrowserPositionDrawnBackwards`.

---

### Task D49: The box and its default size

**Files:**
- Create: `internal/desktop/drawings/position.go`, `tool_positions.go`, and their `_test.go`
- Modify: `internal/state/testdata/drawings-v2.json`

**Interfaces:**
- Consumes: `Register`, `Behaviour.Finish`, `Space.Visible`, `Bar`, `Size`, `Axis`, `MinMove`, `ClipPoly`.
- Produces:

```go
// Levels is a position's prices and edges.
type Levels struct {
	Dir                 float64 // 1 long, -1 short
	Entry, Stop, Target float64
	Left, Right         float64 // times
	RR                  float64
}
func LevelsOf(d *Drawing) Levels
// DefaultPosition is the box one click at `at` gives.
func DefaultPosition(sp Space, at Point, dir float64) Levels
```

Measured (25.6, 25.4):

- **One click** is the entry price and the left edge.
- **Target and stop** are the same distance from the entry, a price: 20% of the price range (highest high less lowest low) of the bars in view when the tool is used. Stretching the price scale doesn't change it; showing more bars does. Risk/reward starts at 1.
- **Width:** 15% of the pane's width, to a whole bar (171.6 of 1144 px was 29 bars at 6 px).
- **Drawn:** a fill rgba(8, 153, 129, 0.2) between the entry and the target and rgba(242, 54, 69, 0.2) between the entry and the stop; 1 px lines: the entry's #808080, the target's and the stop's in their fill's colour at full opacity. A long has its target above; a short is the same upside down.
- **Axes:** selected, marks on the target (#089981), the entry (#808080) and the stop (#f23645), each label in its own colour, with the band, and on both edges' bars. Not selected, the entry's mark stays.

`Finish` sets the second point (the right edge's time, the stop's price), `target` and `rr: 1`. What the app writes: `{"id": …, "type": "long", "points": [{time, price}, {time, price}], "color": "#808080", "rr": 1, "target": …}`.

- [ ] **Step 1: Write the failing tests:** `TestDefaultPosition` (132 daily bars in view whose highs and lows span 46,562.8: target and stop each 9,312.56 from the entry, wherever the entry is; a pane 1144 dp wide at 6 dp a bar: 29 bars wide); `TestDefaultDistanceIgnoresTheScalesStretch` (the same bars in a `Linear` space with another `PerDp`: the same price distance); `TestDefaultDistanceFollowsTheBarsInView` (about 500 bars in view with a wider range: 20% of that); `TestTheDefaultBoxIsNeverEmpty`; `TestLevelsOf` (a saved long with `target`; one with only `rr` 3.5: target is entry + 3.5 × risk; one with neither: 2 × risk; a short: the stop above); `TestLevelsPutAWrongSideStopRight` (a long whose second point is above the entry reads its stop the same distance below, as the browser does); `TestLongScene` (two body fills, three lines of width 1 in the three colours; the green fill above the entry); `TestShortSceneIsUpsideDown`; `TestABrowserPositionDrawnBackwards`; `TestPositionMarks` (selected: five; not selected: the entry's price with `Stay`); `TestPositionFinish` (`rr` is 1, `target` is set, two points); `TestPositionFixtures`.
- [ ] **Step 2: Run** `go test ./internal/desktop/drawings/ -run 'Position|DefaultDistance|DefaultBox|LevelsOf|LevelsPut|LongScene|ShortScene'`. Expected: FAIL.
- [ ] **Step 3: Implement.**
- [ ] **Step 4: Run** `go test ./internal/desktop/drawings/ ./internal/state/ && node --test web/test/drawings.test.mjs` (the node test draws the fixture's `long` and reads its target from `target`). Expected: PASS.
- [ ] **Step 5: Commit** `git commit -m "Add Long and Short position: one click places TradingView's default box"`

---

### Task D50: The four handles

**Files:**
- Modify: `internal/desktop/drawings/tool_positions.go`, `position.go`, `tool_positions_test.go`

**Interfaces:**
- Consumes: `Behaviour.Drag`, `Behaviour.Move`, `Handle`.
- Produces: `func SetLevels(d *Drawing, lv Levels)`: writes the points, `target` and `rr` from the levels, clamped as the constraints say.

Measured (25.4): a round handle on the entry's left end, and square ones on the target's left end, the stop's left end and the entry's right end. Dragging the target or the stop changes that level and the ratio follows.

| Handle | Drag (the target's and the stop's limits measured, section 30.4; the width's and the entry's (P)) |
|---|---|
| Target (square, the pointer `ns-resize`) | the target's price, kept at least one step beyond the entry |
| Stop (square, `ns-resize`) | the stop's price, kept at least one step beyond the entry on its side |
| Width (square, `ew-resize`) | the right edge's bar, at least one bar right of the left edge |
| Entry (round) | the entry's price and the left edge's bar; target and stop keep their prices, and the entry is kept between them |
| Body | everything by the same bars and price, `target` too |

The magnet moves the price of whichever level is dragged.

- [ ] **Step 1: Write the failing tests:** `TestPositionHandles` (four, in the order target, entry, stop, width; the entry's round, the others square with their cursors); `TestDragTheTarget` (`target` changes, the points don't, `rr` is the new ratio); `TestDragTheStop` (the second point's price; `rr` follows); `TestTheStopStaysOnItsSide` (a long's stop dragged 50 dp above the entry ends one step below it; section 30.4); `TestTheTargetStaysOnItsSide` (dragged below the entry: one step above it, and the ratio prints as 0); `TestDragTheWidth` (only the second point's time; never left of the left edge); `TestDragTheEntry` (the first point; target and stop keep their prices; `rr` follows; dragged past the target it stops one step short); `TestMovingAPositionMovesItsTarget`; `TestTheFirstEditOfABrowserPositionWritesTarget` (`target` was absent and `rr` 3.5: after a move, `target` is the moved 3.5R price and `rr` is 3.5 still); `TestSetLevelsWritesRR`.
- [ ] **Step 2: Run** `go test ./internal/desktop/drawings/ -run 'PositionHandles|DragThe|StaysOnItsSide|MovingAPosition|FirstEditOfABrowserPosition|SetLevels'`. Expected: FAIL.
- [ ] **Step 3: Implement.**
- [ ] **Step 4: Run** the package. Expected: PASS.
- [ ] **Step 5: Commit** `git commit -m "Positions: drag the target, the stop, the entry and the width on their own"`

---

### Task D51: The labels and the price since the entry

**Files:**
- Modify: `internal/desktop/drawings/position.go`, `tool_positions.go`, `position_test.go`, `tool_positions_test.go`

**Interfaces:**
- Consumes: `Look.Selected`, `Hover`, `LastClose`, `LastIndex`; `Space.Bar`, `PriceText`; `Label`; `Line.Pattern`, `Line.Head`.
- Produces:

```go
// Account is a position's inputs with the dialog's defaults for what isn't saved.
type Account struct {
	Size, LotSize, Risk, Leverage float64
	RiskIsMoney  bool
	QtyDecimals  int
}
func AccountOf(d *Drawing) Account
// Sums is what the labels print.
type Sums struct {
	TargetDistance, StopDistance float64
	TargetPercent, StopPercent   float64 // of the entry
	TargetTicks, StopTicks       int64
	RiskMoney, Qty               float64
	AmountAtTarget, AmountAtStop float64
	PnL                          float64
	Closed, Gain                 bool
	From, To                     int // the bars of the trace
}
func SumsOf(sp Space, lv Levels, a Account, st Look) Sums
```

Measured (25.6):

| Label | Measure |
|---|---|
| When | while the box is selected or under the pointer |
| Target | 14 dp beyond the target line: a box 20 dp high, radius 4, #089981, 9 dp wider than its text, centred on the position's box; white 12 sp: "Target: 9,312.56 (14.270%) 931,256, Amount: 1250" (distance, percent of the entry to three places, price steps, the account after a win) |
| Stop | 14 dp beyond the stop line, #f23645: "Stop: 9,312.56 (14.270%) 931,256, Amount: 750" |
| Middle | 32 dp high with a 1 dp white line around it, two lines 12 dp apart: "Open PnL: 20,947.52, Qty: 0.027" and "Risk/reward ratio: 1". #089981 and 14 dp on the target's side of the entry line while the result is a gain; #f23645 and 14 dp on the stop's side while it is a loss |
| Amount and Qty | from Account size 1000 and Risk 25%: 1000 ± 250, and 250 divided by the stop's distance |
| Price since the entry | the fill between the entry and the last price drawn once more over the bars of the trace, and a dashed line #808080, 1 px, dash 5 and gap 6, from the entry at the trace's first bar to the last bar's price, with a 7 dp arrow head |

The sums: the risk in money is `Size · Risk / 100`, or `Risk` itself when the unit is money. `Qty = RiskMoney / (StopDistance · LotSize)`, printed with three decimals unless `qtyPrecision` says otherwise. `AmountAtStop = Size − RiskMoney`; `AmountAtTarget = Size + Qty · LotSize · TargetDistance`. The ratio is printed without trailing zeros to two places. The result (measured, section 30.4): only the bars from the left edge's bar to the right edge's count. The trace runs from the left edge's bar to the first later bar among them whose high or low reached the target or the stop, or to the right edge's bar, or to the last bar when the right edge is past it. When a level was reached the middle label reads "Closed PnL" and the result is that level's distance, with U+2212 for a loss ("Closed PnL: 9,312.56, Qty: 0.027", "Closed PnL: −9,312.56, Qty: 0.027"); otherwise "Open PnL" is the close of the trace's last bar less the entry, times `Dir`, a price distance ("Open PnL: 1,346.71" is 48,361.75 less 47,015.04; with the right edge at bar 169 before the last bar, "Open PnL: 782.48" is bar 169's close less the entry, though the target was reached at bar 188, after the box). The stop when one bar reached both stays (P). TradingView also saves the bar and price where a level was reached as a point of its own; the app computes them and saves nothing.

- [ ] **Step 1: Write the failing tests:** `TestAccountDefaults` (1000, 1, 25, percent, 3 decimals); `TestAccountReadsInputs`; `TestSums` (entry 65,260, stop and target 9,312.56 away: percents 14.270, ticks 931,256 with a step of 0.01, risk 250, qty 0.0268…, amounts 1250 and 750); `TestSumsWithMoneyRisk`; `TestSumsNeverDivideByZero` (risk 0; size 0; a stop distance of one step; a lot size of 0: every number is finite); `TestOpenPnL` (section 30.4's: entry 47,015.04, the box past the last bar, the last close 48,361.75: `PnL` 1,346.71, `Gain`, not `Closed`); `TestOpenPnLAtTheRightEdge` (entry 62,041.16, the right edge on a bar whose close is 62,824 before the last bar, the target reached later: "Open PnL: 782.48", not `Closed`, `To` the right edge's bar); `TestClosedAtTheTarget` (a bar inside the box whose high passes the target: `Closed`, `PnL` the target's distance, `To` that bar); `TestClosedAtTheStop` ("Closed PnL: −9,312.56"); `TestTheStopWinsInOneBar`; `TestAShortsGainIsAFall`; `TestPositionLabels` (selected: three labels with the measured sizes, fills and texts; the middle one on the target's side for a gain and on the stop's for a loss, with its white outline); `TestNoLabelsUnlessSelectedOrHovered`; `TestTheTrace` (a second, denser fill over the bars from `From` to `To` and a dashed line with `Pattern` {5, 6} and `Head` 7); `TestNoTraceBeforeTheEntryBar` (a position right of the last bar: no trace, "Open PnL: 0" (P)).
- [ ] **Step 2: Run** `go test ./internal/desktop/drawings/ -run 'Account|Sums|PnL|ClosedAt|StopWins|AShorts|PositionLabels|NoLabels|Trace'`. Expected: FAIL.
- [ ] **Step 3: Implement.**
- [ ] **Step 4: Run** the package. Expected: PASS.
- [ ] **Step 5: Commit** `git commit -m "Positions: target, stop and result labels, and the price's way since the entry"`

---

### Task D52: Inputs and style

**Files:**
- Modify: `internal/desktop/drawings/tool_positions.go` (`Toolbar`, `Settings`), `tool_positions_test.go`, `internal/desktop/shell/drawsettings_test.go`

**Interfaces:**
- Consumes: `Control`, `Tab`, `Row` kinds `RowNumber`, `RowSelect`, `RowHeader`, `RowColor`; the keys `inputs.*`, `points.0.price`, `points.1.price`, `target`, `style.stopColor`, `style.targetColor`, `style.textColor`, `style.fontSize`, `color`.

Measured (25.2, 25.4):

- **Toolbar:** Text color #ffffff, Profit background color rgba(8, 153, 129, 0.2), Stop background color rgba(242, 54, 69, 0.2). "Create limit order" isn't built.
- **Inputs tab:** Account size 1000; Lot size 1; Risk 25.00 with a select of `%` and the money unit; Entry price; Leverage; the header PROFIT LEVEL with Ticks and Price; the header STOP LEVEL with Ticks and Price; QTY precision, a select starting at "Default". Ticks and Price show the same level two ways: a change of either sets the level (`target`, or the second point's price) through `SetLevels`. The account's currency select isn't built: the app has no currencies.
- **Style tab:** Lines #808080 (`color`), Stop color, Target color, Text colour #ffffff and size 12. Price labels, Stats, "Compact stats mode" and "Always show stats" aren't built.
- No Coordinates tab.

A change of the target's or the stop's price in the dialog is clamped like a drag, and `rr` is written with it at Ok.

- [ ] **Step 1: Write the failing tests:** `drawings`: `TestPositionToolbar` (the three controls with TradingView's names and the keys `style.textColor`, `style.targetColor`, `style.stopColor`); `TestPositionSettings` (two tabs; Inputs' rows in the order above with their keys; Style's four). Shell, with PR 5 merged: `TestRiskChangesTheLabels` (Risk 10 in the dialog: the override's stop label reads "Amount: 900"; Ok writes `inputs.risk` 10 and nothing else new); `TestProfitTicksSetTheTarget` (Ticks 100,000 with a step of 0.01: `target` is the entry plus 1,000, `rr` follows); `TestStopPriceIsClamped`; `TestInputsAreWrittenOnlyWhenChanged` (open and Ok without a change: no `Update`).
- [ ] **Step 2: Run** `go test ./internal/desktop/drawings/ ./internal/desktop/shell/ -run 'PositionToolbar|PositionSettings|RiskChanges|ProfitTicks|StopPriceIsClamped|InputsAreWritten'`. Expected: FAIL.
- [ ] **Step 3: Implement.** As in Task D47, the shell's tests wait for PR 5 when it hasn't merged, and the pull request says so.
- [ ] **Step 4: Run** both packages. Expected: PASS.
- [ ] **Step 5: Commit** `git commit -m "Positions: account, risk and levels in the dialog, zone and text colours on the toolbar"`

---

### Task D53: Exit checks, golden images and the comparison

**Files:**
- Create: `internal/desktop/shell/exit_positions_test.go`, `internal/desktop/chart/golden_cases_positions_test.go`, and the images

- [ ] **Step 1: Write the exit tests:** `TestExitLongPosition` and `TestExitShortPosition` (1 press, 4 handles of which 3 square, "drawn"), each with an extra check that the saved drawing has `target` and that `rr` equals the ratio. Add both to the op-build test's mix.
- [ ] **Step 2: Run** `go test ./internal/desktop/shell/ -run Exit`. Expected: PASS.
- [ ] **Step 3: Golden images,** both themes at 1× and 2×: `draw-long` (unselected: the two zones and the entry's label on the axis); `draw-long-selected` (four handles, three labels, the trace, three axis labels with the band); `draw-short-selected-loss` (the middle label red, on the stop's side); `draw-long-closed`; the shell's `draw-settings-inputs`. Take them from `golden-diff`, look, commit.
- [ ] **Step 4: Compare** with the widget, both themes, at the three zooms of 25.6's table: the default box's size in dp and in price, the labels' places and texts, the handles. List what differs.
- [ ] **Step 5: Commit** `git commit -m "Exit checks and golden images for Long and Short position"`

---

### Task D53a: The README

**Files:**
- Modify: `README.md` ("Desktop app (preview)")

- [ ] **Step 1: Write.** Long position and Short position: one click, what the four handles do, what the three labels' numbers mean in plain words (how far to the target and the stop, what the account would be after each, how many units that risk buys), where account size and risk are set, and that this is a planning tool that places no order.
- [ ] **Step 2: Check** the numbers of one example in the app.
- [ ] **Step 3: Commit** `git commit -m "README: planning a trade with the position tools"`

## Self-review notes

- **Design table rows covered:** Long position and Short position (1 click; target, entry, stop, width; text, stop-zone, target-zone colour; drawn, target from `target`), and the design's "Long and short positions" paragraph: `target`, the fallback to `rr`, `rr` kept equal to the ratio.
- **Measurements used:** 25.6 whole; 25.4's two rows; 25.2's row less "Create limit order".
- **Checked in the code:** the browser's case reads `d.rr || 2`, takes `risk` as `|a.price − b.price| || a.price · 0.01`, draws from `min(a.x, b.x)` for `max(|b.x − a.x|, 40)` px; `browser-full.json` has a `long` with `rr` 3.5 and no `target`.
- **Needs `Space.Visible`** (Task D5) for the bars in view.
- **Measured by PR 0 (section 30.4):** the PnL rule and the target's and stop's limits.
