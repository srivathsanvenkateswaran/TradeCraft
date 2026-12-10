# Stage 3, PR 0: Measuring Layouts, Replay, Compare, Templates and TradingView Desktop Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Measure on TradingView what stage 3 builds and nobody has measured yet, and write the numbers down before the tasks that use them start.

**Architecture:** LM1 is tradingview.com without signing in, through the Playwright tools in the owner's Chrome. LM2 is the same Chrome signed in to the owner's free account, on a layout the pass makes and deletes. LM3 is TradingView Desktop on the owner's Mac through Computer Use, which may touch that app and nothing else. LM4 is what needs a paid plan: the owner decides how it is seen. Each pass writes a section of `tradingview-ui-measurements.md` in the form of sections 24 and 25.

**Tech Stack:** The Playwright tools; Computer Use for TradingView Desktop only; no code.

**Spec:** `docs/superpowers/plans/2026-12-09-stage-3-overview.md`, "What couldn't be measured"; stage 1b overview, "Measuring and comparing"; `tradingview-ui-measurements.md` sections 22, 24 and 25 for the method (`getComputedStyle`, `getBoundingClientRect`, the page's canvas calls read back, `TradingViewApi.activeChart()` as section 9.1 used it, a `MutationObserver` for timings).

## Global Constraints

- Branch `docs/stage-3-measurements`, cut from `main`. Only `tradingview-ui-measurements.md` and, for one sentence, `2026-12-09-stage-3-overview.md`'s table change. No README task: the README says nothing about what is measured.
- The sections take the next free numbers after the highest on `main` when the branch is cut. `main` has 1 to 25; stage 1c's branch adds 26 to 29 and stage 2's measuring branch (`docs/stage-2-measurements-2`) 30 and on, so once both have merged stage 3's start after theirs. The plan called them [L] (LM1, now 31), [A] (LM2), [D] (LM3) and [P] (LM4); the first commit replaces those names with the numbers in every stage 3 plan file.
- Numbers and words only. No TradingView artwork, icon, screenshot or sentence-length text is saved; a screenshot taken to read pixels is deleted in the same step. A grid icon is described by its cells ("three columns, the first two rows high"), never traced.
- One agent on the owner's Chrome at a time, and one on TradingView Desktop: nothing else measures or compares while a pass runs.
- Each pass leaves TradingView as it found it and says so in its section's head: `localStorage` compared before and after, the theme, the layout, the chart's symbol and interval put back; for LM2 the layout it made deleted and the owner's own layouts untouched; for LM3 the app's tabs and windows as they were.
- Never change the account's settings, plan, payment or profile, never publish or share anything, never save over the owner's layouts or templates.
- A row that can't be measured goes into "Not seen" with why. The overview's proposal then stands, and the task that uses it says (P) in its code comment.

## Review Focus

- **A measurement that overturns a decision or a help page.** If a pass finds TradingView doing something other than the overview's decisions or its H1 to H8 say (a help page out of date, the default sync mode for new drawings, the question before leaving unsaved changes), the section says so in its first lines and the pull request's description lists every decision, H item and (P) it overturns, so that the controller changes the task before it is built.
- **A free account seeing less than the rows assume.** If the Layout setup menu, Compare, daily replay or templates refuse a free account, the row moves to LM4 with what was refused, and nothing is clicked that offers an upgrade or a trial.

---

### Task LM1: The visitor's pass [L], section 31

**Files:**
- Modify: `docs/superpowers/specs/tradingview-ui-measurements.md` (new section "31. Layouts, compare and replay as a visitor"; "Not seen")

**Interfaces:**
- Produces: section 31, whose rows the tasks named below cite.

Where: `https://www.tradingview.com/chart/?symbol=BINANCE%3ABTCUSDT&interval=D` not signed in, 1280 × 800, pixel ratio 1, dark then light (`&theme=light`) and back.

- [ ] **Step 1: Measure, a row each, with how it was read:**

| Row | How | Feeds |
|---|---|---|
| The header's Layout setup, Save, Manage layouts, Compare and Replay buttons at 1280: boxes, icons, labels, tooltips, their place against section 2's table | CSS | L18, L26, L30, L38 |
| The Layout setup menu: its card, sections and their headers, each grid's icon box, the icons' cells by chart count, their order, the selected one's mark, rows below the grids (the sync switches and their hints), widths, what a visitor gets on a grid of more than one chart | CSS, beh | L18, L22 |
| The Compare button's dialog: size, title, field, tabs or filters, a result row with its trailing buttons and their labels and tooltips, what a click on a row adds, what the legend shows after, the colour and width of the first five compares | CSS, canvas | L30, L32 |
| The price scale after Same % scale: what 0% is measured from when the chart is panned | `TradingViewApi.activeChart()`, canvas | L15 |
| A compare row in the legend: its buttons on hover (eye, settings, remove, more), its text, its value's format | CSS | L32 |
| The Replay button as a visitor: what opens; if the toolbar opens, every row of LM2's replay table | CSS, beh | L26 |
| The Settings dialog's Template list for a visitor: rows and what Save as… does | CSS, beh | L35 |
| The Indicators chevron ("Favorite indicators and indicators templates") for a visitor: its card and rows | CSS | L33 |
| Keys of section 12's drawer that stage 3 uses: Toggle maximize chart, Save chart layout, Load chart layout, the replay keys, Move to next chart if there is one | CSS (the drawer's rows) | L20, L26, L38, L39 |

- [ ] **Step 2: Write** section 31 with its head (date, UTC times, browser, size, what was left as found) and the tables. Move what was measured out of "Not seen" and add what couldn't be.
- [ ] **Step 3: List** in the pull request's description each decision or (P) of the overview that a row confirms or overturns.
- [ ] **Step 4: Commit** `git commit -m "Measurements for stage 3: layouts, compare and replay as a visitor"`

---

### Task LM2: The free account's pass [A]

**Files:**
- Modify: `docs/superpowers/specs/tradingview-ui-measurements.md` (new section "[A]. Layouts, replay and templates with a free account"; "Not seen")

**Interfaces:**
- Produces: section [A].

Where: `https://www.tradingview.com/chart/` in the owner's Chrome, signed in, on a new layout named "tc-measure-3" that the pass makes first and deletes last. If the account can't make a second layout, the pass says so and measures only what can be seen without saving: it never changes the owner's own layout.

- [ ] **Step 1: Ask the owner** for a time: the pass uses the signed-in window for about an hour.
- [ ] **Step 2: Measure:**

| Row | How | Feeds |
|---|---|---|
| Save with unsaved changes: the button's two lines, colours, the dot or mark; the same with autosave on | CSS | L38 |
| The Manage layouts menu: rows in order with separators, icons, shortcut hints, the Autosave switch, the recently used list (how many, their text), widths, row heights | CSS | L38 |
| The save dialog (a new layout), the rename dialog, the "Make a copy" result's name | CSS, beh | L39 |
| The Load layout dialog (`.`): size, search field, columns, sort, a row's buttons (star, delete), what a click opens, what Esc does | CSS, beh | L39 |
| Opening another layout with unsaved changes and autosave off: the question, its buttons, what each does | beh | L40 |
| How many layouts the free account keeps; what refuses the next | beh | L37 |
| The address after opening a layout: `/chart/<id>/`, the id's form and length; the title | CSS | L41 |
| The left toolbar's globe button (H1): its place, icon box, menu rows (off, in layout, global) and their texts, the default for a new account; a drawing's menu entry "Sync globally" and what it does to the drawing in other layouts | CSS, beh | L54 |
| A reload during replay, and a switch to another layout and back: the replay comes back where it was, paused or playing (H2) | beh | L26 |
| The replay toolbar's mode choice, one chart or all charts (H3): its control, its texts, where it is | CSS | L26, L28 |
| The chart Settings dialog's "Apply to all" (H4): its place and what it copies | CSS, beh | L35 |
| An indicator's menu entry "Add this indicator to the entire layout" and the chart menu's "Apply these indicators to the entire layout" (H7): their places and texts | CSS | L33 |
| A chart's sync tag (H5): the status line's sync icon, its emoji list, the tag shown on the chart | CSS | L22 |
| Replay on 1D: the select-bar line (colour, width, dash), the pointer, what right of it is dimmed and how; the toolbar's place, size, fill, buttons in order with tooltips; the start menu (Select bar, Select date, first available date, Random bar); the speed list; the update interval list (what a free account sees); Jump to real-time; the close button; keys; the watermark; the legend's and the last price's text while replaying; a step back if there is one | CSS, canvas, beh | L25, L26 |
| Replay: "Select date" on 1D for a date ten years back on BTCUSDT and on NASDAQ:AAPL: how far it goes | beh | L25 |
| Indicator templates: the chevron's menu signed in, "Save indicator template…" dialog (name, Remember symbol, Remember interval), the saved template's row, applying it on a chart with other indicators: replaced or added; symbol and interval | CSS, beh | L33 |
| Drawing templates: a Trendline's settings dialog Template list (Save as…, Apply default, the saved names), the save dialog, applying, the floating toolbar's template button if there is one | CSS, beh | L34 |
| The chart Settings dialog's Template › Save as…: the dialog, the saved row, applying it on another layout | CSS, beh | L35 |
| An indicator's Style tab: the line width and line style controls of a line output (EMA) | CSS | L36 |
| An indicator pane's height dragged, then the layout reopened: kept? | beh | L42 |

- [ ] **Step 3: Write** section [A] and update "Not seen". Delete the layout and any template the pass made; compare `localStorage` with the copy taken at the start.
- [ ] **Step 4: List** in the pull request's description each decision or (P) of the overview that a row confirms or overturns. Decisions 2, 9, 13 and 25 are the most likely to change.
- [ ] **Step 5: Commit** `git commit -m "Measurements for stage 3: layouts, replay and templates with a free account"`

---

### Task LM3: TradingView Desktop [D]

**Files:**
- Modify: `docs/superpowers/specs/tradingview-ui-measurements.md` (new section "[D]. TradingView Desktop: tabs, windows and its own settings"; section 22's table where the live app shows more; "Not seen")

**Interfaces:**
- Produces: section [D].

Where: TradingView Desktop on the owner's Mac, through Computer Use, which may open, click and type in that app only. Sizes are read from screenshots in points, which are deleted after reading; the app's own menus by their items. The app is left with the tabs and windows it had.

- [ ] **Step 1: Ask the owner** for a time and say which app the pass will drive.
- [ ] **Step 2: Measure:**

| Row | How | Feeds |
|---|---|---|
| The tab strip: its height, the traffic lights' place, a tab's width (least, most), padding, title text and its size, the close button, the active and other tabs' fills in both themes, the + button, what's right of the tabs | px | L43, L45 |
| ⌘T: what the new tab shows (which layout, which symbol); ⌘W on the last tab; ⌘N; ⇧⌘T after closing a tab | beh | L46 |
| A tab dragged within the strip, and out of the window: a new window where it was let go | beh | L46 |
| The tab's right-click menu: rows in order | px, beh | L46 |
| Quit with two windows of two tabs each, then launch: what comes back, where, at which size, on which display | beh | L44 |
| Colour tags (H6): where a tab's colour is set, the colours and their order, how a tag shows on the tab, where each group's switches (symbol, interval, date range, time) are; Settings' "Sync crosshair across windows" | px, beh | L47 |
| The macOS menu bar with the app running, against section 22's table read from the bundle: the items macOS adds, which are greyed, Color theme ▸ System | beh | L8, L46 |
| The app's settings: launch at login, the proxy (fields, kinds, where), the theme's System choice, and anything else desktop-only | px, beh | L5 to L8 |

- [ ] **Step 3: Write** section [D] and correct section 22 where the live app differs from what was read in its bundle.
- [ ] **Step 4: Commit** `git commit -m "Measurements for stage 3: TradingView Desktop's tabs, windows and settings"`

---

### Task LM4: What needs a paid plan [P]

**Files:**
- Modify: `docs/superpowers/specs/tradingview-ui-measurements.md` (new section "[P]. Several charts, multi-chart replay and update intervals"; "Not seen"), `docs/superpowers/plans/2026-12-09-stage-3-overview.md` (the "Needs" column of what was settled)

**Interfaces:**
- Produces: section [P].

- [ ] **Step 1: Ask the owner** how the rows below are to be seen: (a) TradingView's free trial of a paid plan, started and cancelled by the owner, with the pass measuring as in LM2; (b) the owner checks the rows by hand and reports; (c) neither, and the rows are read from TradingView's help pages and marked (help). The pass never starts a trial itself.
- [ ] **Step 2: Measure or read:**

| Row | Feeds |
|---|---|
| The gap between charts, the active chart's frame, the splitter (hit width, cursor, limits, double-click), the smallest chart | L19, L20 |
| What a new chart in a grid shows when the grid grows; what the dropped charts keep when it shrinks and grows again | L19 |
| Maximize: `⌥↵`, a double-click on a chart's header or legend, what the others do | L20 |
| Symbol and interval sync switched on: do the others take the active chart's at once | L22 |
| A synced crosshair in the others: its lines, the legends' values | L23 |
| Time sync: what moves, whether the bar spacing follows; date range sync with a range tab and with Go to | L24 |
| One undo stack per layout or per chart | L19 |
| Multi-chart replay: which charts follow, how each cuts, what the toolbar shows | L28 |
| Update interval on an intraday chart: the list, and how a forming bar looks and moves | L25, L27 |
| Replay on 1m: how far back "Select date" goes | L25 |

- [ ] **Step 3: Write** section [P] with the method (a, b or c) in its head, and set the overview table's "Needs" for each row to what settled it.
- [ ] **Step 4: Commit** `git commit -m "Measurements for stage 3: several charts, multi-chart replay and update intervals"`

## Self-review notes

- The rows are the overview's table of what couldn't be measured, grouped by what each needs. Nothing about the look of the replay toolbar or the layout dialogs is proposed in the plan: L26, L38 and L39 start with their own measuring step, which reads this PR's sections first.
- TradingView's help pages are the fallback only for LM4's rows, and the README never cites them.
