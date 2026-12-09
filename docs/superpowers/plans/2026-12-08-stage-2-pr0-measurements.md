# Stage 2, PR 0: The Measurements Still Open Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Measure on TradingView what sections 24 and 25 of the measurements file left open and stage 2 builds on, and write the numbers down before the tasks that use them start.

**Architecture:** Both passes go through the Playwright tools in the owner's Chrome. The first needs no account and uses tradingview.com as a visitor and TradingView's chart widget. The second uses the free account that is signed in there, on a chart layout made for the purpose and deleted afterwards. Both write into `tradingview-ui-measurements.md` as sections 26 and 27, in the form of sections 24 and 25.

**Tech Stack:** The Playwright tools; no code.

**Spec:** `docs/superpowers/plans/2026-12-08-stage-2-overview.md`, "What couldn't be measured"; stage 1b overview, "Measuring and comparing"; `tradingview-ui-measurements.md` sections 24 and 25 for the method (the page's own canvas calls read back, `getComputedStyle`, `getBoundingClientRect`).

## Global Constraints

- Branch `docs/stage-2-measurements-2`, cut from `docs/stage-2-measurements`. Only the two spec files change. The README says nothing about what is measured here, so this is the one pull request of the stage without a README task.
- Numbers and words only. No TradingView artwork, icon, screenshot or sentence-length text is saved; a screenshot taken to read pixels is deleted in the same step. A sentence TradingView shows is described ("a one-line hint about holding the button"), not copied.
- The owner's Chrome is one window: nothing else measures or compares while a pass runs.
- Each pass leaves TradingView as it found it and says so in the section's head: `localStorage` compared before and after, the theme, the cursor and the toggles put back, and for M2 the layout it made deleted and the account's default layout untouched.
- A row that can't be measured is written into "Not seen" with why. The proposal in the overview's table then stands, and the task that uses it says (P) in its code comment.

## Review Focus

- **A measurement that changes a decision.** If M1 finds that a point saved on 1h sits on the day's bar on 1D, decision 1 is wrong. Expected: the section says so in its first lines, and the pull request's description lists every decision and (P) it overturns, so that the controller changes the task before it is built.

---

### Task M1: The visitor's pass

Done on 2026-12-09 as section 30 of the measurements, since stage 1c's pull request numbers its sections 26 to 29; the plans cite it as "measured, section 30.x".

**Files:**
- Modify: `docs/superpowers/specs/tradingview-ui-measurements.md` (new section "26. Drawing tools: what section 25 left open"; "Not seen"), `docs/superpowers/specs/tradingview-drawing-tools.md` (section 7 answer 6: "measurements 22 and 23" becomes "measurements 24 and 25"; a line under "Where each fact comes from" naming section 26)

**Interfaces:**
- Produces: section 26, whose rows the tasks named below cite.

Where: the widget of section 25 (`https://s.tradingview.com/widgetembed/?symbol=BINANCE%3ABTCUSDT&interval=D&theme=dark&style=1&hide_side_toolbar=0&withdateranges=1&allow_symbol_change=1`, and the same with `interval=60`, `theme=light`, and `studies=RSI%40tv-basicstudies` for the rows that need a pane), and `https://www.tradingview.com/chart/?symbol=BINANCE%3ABTCUSDT&interval=D` not signed in for the rows about the chart page. 1280 × 800, pixel ratio 1.

- [ ] **Step 1: Measure, a row each, with how it was read:**

| Row | How | Feeds |
|---|---|---|
| A Trendline drawn on 1h with its ends on two bars 30 hours apart, then the interval set to D: the x of each end against the day bars' middles | canvas `moveTo` and `lineTo` of the 2 px stroke | D5, decision 1 |
| The same line back on 1h after a change to 1D and back: the same two bars? | canvas | D5 |
| A Trendline set to Dashed line and to Dotted line at 1px, 2px, 3px and 4px: the dash and the gap of each | canvas `setLineDash` | D11 |
| The pointer's distance from a Trendline at which the pane's CSS cursor becomes `pointer`, across the line and past its end; the same for a round handle (`default`) | step the pointer 1 px at a time | D6, D14, decision 15 |
| The colour popup's `+`: what opens, its size, its fields, what a new colour's swatch looks like and where it is kept (`localStorage` key) | CSS, beh | D34, decision 14 |
| The opacity slider: its track, thumb, colours in both themes, and the `%` field | CSS | D34 |
| A Date range over 5 hours on 1h, over 26 hours, over 400 days on D: the label's second line | canvas `fillText` | D41 |
| A Date range on a symbol without volume (`FX_IDC:EURUSD` in the widget): is there a "Vol" line? | canvas | D41 |
| Fib retracement: pick a colour with the toolbar's colour button; which lines change. The colours of the 13 level rows that are off | canvas, CSS | D46 |
| Parallel channel: what a drag of each of its six handles changes (the two points, the width) | canvas | D45 |
| A Price range drawn downward: where its label is and whether any colour changes | canvas | D41 |
| The settings dialog's Coordinates tab: what a point's bar number counts from | CSS, beh | D37 |
| A text typed in the Text tab of a Parallel channel and of a Price range: where it is drawn | canvas | D57 |
| A Text whose box is left empty, and Esc in a box with text typed: what is kept | beh | D54, D55 |
| A Long position on D with the last bar far above the entry, and one whose stop a later bar crossed: the middle label's two lines and the numbers behind them (entry, last close, stop, qty) | canvas | D51 |
| A Long position's stop handle dragged above the entry; its target handle dragged below | canvas | D50, decision 6 |
| A Text's toolbar: the tooltip of the button between Lock and Remove, and what a click changes on screen and after panning | CSS, beh | D35 |
| ⌘Z after a colour change, after Lock, after an Ok in the dialog: one step each? | beh | D17, D35 |
| tradingview.com: the Undo button's label after ⌥L, ⌥P and a click on the auto toggle | CSS (`aria-label`) | D67 |
| tradingview.com, light theme: the fill of the crosshair's `+` button | canvas | D63 |
| 120 moves of one Trendline, then ⌘Z until nothing changes: how many went back | beh | D8 |
| The widget with an RSI pane: a Vertical line placed in the price pane: where its stroke ends; a click in the RSI pane with Trendline armed | canvas, beh | D30, decision 17 |
| The line between the price pane and the RSI pane: its hit height, the CSS cursor, what a drag does and its limits; a drag on the RSI's price axis and a double click on it | CSS, beh | D66 |
| tradingview.com: the navigation buttons under the chart (section 4 of the drawing-tools spec): the zone that shows them, each button's box, icon size, fill, the row's place, the fade's time, their tooltips, what one click of each does to the bar spacing and the right offset | CSS, beh | D64 |
| tradingview.com: press and hold on a bar with "Values tooltip on long press" on: the delay to the box, its place against the pointer, size, rows, fonts, colours, and when it goes | CSS or canvas, a `MutationObserver` for the delay | D65 |
| tradingview.com at 600, 480 and 360 px wide: is the drawing column there | CSS | D21, decision 22 |
| tradingview.com: the price-scale menu and the time-scale menu once more for stage 2: each row's check or radio mark and its place, the gear's row, the `Time zone` submenu's place and width | CSS | D61, D62 |

- [ ] **Step 2: Write** section 26 with its head (date, UTC times, browser, size, what was left as found) and the tables. Move what was measured out of "Not seen" and add what couldn't be.
- [ ] **Step 3: Correct** the drawing-tools spec's section 7 answer 6 and its head, and list in the pull request's description each decision or (P) of the overview that a row confirms or overturns.
- [ ] **Step 4: Commit** `git commit -m "Measurements for stage 2: what the drawing tools' first pass left open, without an account"`

---

### Task M2: The signed-in pass

**Files:**
- Modify: `docs/superpowers/specs/tradingview-ui-measurements.md` (new section "27. Drawings on the chart page, signed in"; "Not seen"), `docs/superpowers/specs/tradingview-drawing-tools.md` (section 7, answers 6 and 7: what is no longer open)

**Interfaces:**
- Produces: section 27.

Where: `https://www.tradingview.com/chart/` in the owner's Chrome, signed in to the free account, on a new layout named "tc-measure" that the pass creates first and deletes last. If the account can't make a second layout, the pass stops and says so: it never draws on the owner's own layout.

- [ ] **Step 1: Ask the owner** for a time, since the pass uses their signed-in window for about half an hour.
- [ ] **Step 2: Measure:**

| Row | How | Feeds |
|---|---|---|
| Right click on a Trendline: the menu's rows in order with separators, icons, shortcut hints, width, row height; the same on a Text and on a Long position | CSS | D38 |
| Right click on empty chart with one drawing and one indicator on it: the rows, against measurements 10 | CSS | D60 |
| Keep drawing on: place two Horizontal rays; which button is active between them and after Esc | beh | D24 |
| Lock on (mode `drawings`): drag a drawing's body; are handles drawn; can it be selected, removed with ⌫, erased | beh | D25 |
| Lock options, mode `indicators` with an RSI on the chart: what its legend buttons, its settings and its remove still do | beh | D25, decision 8 |
| Hide all on: are drawings selectable; does a new drawing show; what the button and its tooltip say; does it survive a reload | beh | D25 |
| Remove with three drawings, one of them locked, the switch off and then on: what goes; the Undo button's label after it | beh | D25 |
| Eraser: a click on a drawing, on a locked drawing, on empty chart; does it stay armed; Esc | beh | D23 |
| The crosshair's `+` button: a click, and the menu if there is one, with its rows | CSS, beh | D63, decision 16 |
| The chart's menu: "Lock vertical cursor line by time" on, then move the pointer | beh | D60 |
| The selected drawing's toolbar on the chart page against 25.2 (the widget): the card's fill and shadow, its place after a drag and after a reload, the More menu's rows | CSS | D35 |
| The Undo button's tooltip after a new drawing, a move, a style change, a removal and Remove all | CSS (`aria-label`) | D17 |
| ⌥H with the pointer in an indicator's pane | beh | D31 |

- [ ] **Step 3: Write** section 27 and update "Not seen". Delete the layout; compare `localStorage` with the copy taken at the start.
- [ ] **Step 4: List** in the pull request's description each decision or (P) of the overview that a row confirms or overturns. Decision 8 (Lock's menu) and decision 16 (the `+` button) are the two most likely to change.
- [ ] **Step 5: Commit** `git commit -m "Measurements for stage 2: drawings on the chart page with an account"`

## Self-review notes

- The rows are the overview's table of what couldn't be measured, less the two that need hardware nobody has measured with (a touch screen, TradingView Desktop), which stay proposals until the owner's checks in Task D75.
- The widget URL parameters `studies=` and `interval=60` are untried. If the widget takes no study, the three rows that need a pane move to M2.
