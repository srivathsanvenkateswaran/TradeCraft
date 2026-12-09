# Stage 2, PR 7: Parallel Channel and Fib Retracement Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Add the two tools that are several lines between two anchors: the Parallel channel with its dashed middle line and six handles, and the Fib retracement with a colour per level, bands between levels and a label on each.

**Architecture:** Both are one file, `drawings/tool_levels.go`. The channel keeps today's three saved points and derives its second line from the third, on screen, as the browser does. The Fib keeps its two points and reads its levels from `style.levels`, or TradingView's default list when the drawing has none. The Fib's level rows in the dialog are one row kind, `RowLevels`, that PR 5 renders.

**Tech Stack:** Go 1.27.1, `internal/desktop/drawings`.

**Spec:** measurements 25.2, 25.4 (rows Parallel channel and Fib retracement), 25.5 (the dialog is 457 wide for Fib); drawing-tools spec 1.3, 1.4, gaps 10 and 11; `web/js/drawings.js` (`channel`, `fib`, `FIB_LEVELS`). Overview: `2026-12-08-stage-2-overview.md`.

## Global Constraints

The overview's apply. For this PR:

- Branch `app/stage-2-7-channel-fib`, cut from `app/stage-2-6-boxes`.
- Both types are v1's: `points` keeps the length and meaning the browser expects (three for a channel, with the third anywhere; two for a Fib, level 1 first).
- A Fib without `style.levels` is drawn with the default list and writes none. Levels are written, all 24 rows of them, only when the user changes one.
- A channel's fill and a Fib's bands are clipped to the pane; a Fib whose 4.236 level is thousands of dp below the pane builds no path there.

## Review Focus

- **A channel whose first two points are on one bar.** The browser divides by `b.x − a.x || 1`. Expected: the second line is the first moved by the third point's distance, with no division by zero and no NaN. Task D45 `TestAChannelOnOneBar`.
- **A Fib drawn downward, or with both points at one price.** Expected: level 1 is the first click and level 0 the second, whichever is higher; with one price every level is on it and the labels don't divide. Task D46 `TestAFibEitherWay`, `TestAFlatFib`.
- **A `style.levels` somebody edited by hand:** a level without `value`, a value of text, a colour that isn't one, 200 levels. Expected: a level without a finite value isn't drawn and is kept; a bad colour reads as the default level's colour for its value, or else #808080; 200 levels draw. Task D46 `TestOddLevels`.

---

### Task D45: Parallel channel

**Files:**
- Create: `internal/desktop/drawings/tool_levels.go`, `tool_levels_test.go`
- Modify: `internal/state/testdata/drawings-v2.json`

**Interfaces:**
- Consumes: `Register`, `Behaviour` (`Finish`, `Drag`, `Move`), `ClipPoly`, `ClipSegment`, `Line.Pattern`.
- Produces: the registered `channel`.

Measured (25.4, 25.2):

| Part | Measure |
|---|---|
| Clicks | 3: the first two make one line; the third sets the other line, parallel, through the pointer's price at the second point's bar |
| Lines | both 2 px, #2962ff, round ends; a middle line of 1 px with a dash of 5 and a gap of 6 |
| Fill | rgba(41, 98, 255, 0.2) between the outer lines |
| Handles | four round ones on the lines' ends, two square ones on the middles of the two outer lines |
| Axes | marks on three prices (the first point, the second, and the second line at the second point's bar) and two bars |
| Toolbar | Line tool colors, Line tool backgrounds, Line tool text colors, Line tool width in its narrow form without the number |
| Dialog | **Style**: a line row, Background (check and colour). **Text**: colour, size 14, the text. **Coordinates**: #1, #2 and the price offset (the second line's price less the first's at the second point's bar). The seven level rows and Extend aren't built |

Geometry, as `drawings.js` has it: with the points on screen `a`, `b` and `c`, the offset is `c.y − (a.y + (b.y − a.y) · (c.x − a.x) / (b.x − a.x))`, and the second line is `a` and `b` moved down by it. So the lines are parallel on screen in every scale mode. `Finish` saves the third point as TradingView saves it (measured, section 30.4): on the first point's bar, at the second line's price there, which is the second line's left end. Clicks at (300, 500), (600, 400) and (600, 300) save (298, 500), (598, 400) and (298, 400). The browser's formula reads a third point on any bar, so it draws this one as the app does.

What each handle changes (measured, section 30.4): either line's left end moves the first point and the third point together, by the same bars and price, so the width stays; either line's right end moves the second point alone, and the second line's right end follows it, so the width stays; the square on the first line (`ns-resize`) moves the first two points by one price so that the line passes through the pointer at the pointer's x, and leaves the second line where it is (a drag 30 right and 40 up on a line rising 1 in 3 moved it 30 up); the square on the second line moves it the same way, changing only the third point's price.

What the app writes: `{"id": …, "type": "channel", "points": [a, b, {time: a's, price}], "color": "#2962ff"}`.

- [ ] **Step 1: Write the failing tests:** `TestChannelScene` (two body lines of width 2, a middle line of width 1 with `Pattern` {5, 6} half way between them, one body fill of the four corners at alpha 0.2); `TestChannelIsParallelOnScreen` (also in a logarithmic space: the two lines' ends differ by the same dp); `TestChannelThirdPointAnywhere` (a browser-made one whose third point is between the first two in time: the offset is measured at its own bar, as the JavaScript's formula gives, checked against three hand-computed cases); `TestAChannelOnOneBar`; `TestChannelFinishPutsTheThirdPointOnTheFirstsBar` (section 30.4's three clicks give its three saved points); `TestChannelHandles` (six: four round on the ends, two square on the middles, the squares with the shape `ShapeNS`); `TestChannelHandleDrags` (the six rules above, each: which saved numbers change and that the width in dp is kept where the rule says so; the first line's square dragged 30 right and 40 up moves a line rising 1 in 3 by 30, section 30.4); `TestChannelMarks` (three prices, two times); `TestChannelPreview` (after two clicks the preview's second line follows the pointer); `TestChannelFixture`.
- [ ] **Step 2: Run** `go test ./internal/desktop/drawings/ -run Channel`. Expected: FAIL.
- [ ] **Step 3: Implement.**
- [ ] **Step 4: Run** `go test ./internal/desktop/drawings/ ./internal/state/ && node --test web/test/drawings.test.mjs`. Expected: PASS.
- [ ] **Step 5: Commit** `git commit -m "Add the Parallel channel tool"`

---

### Task D46: Fib retracement

**Files:**
- Modify: `internal/desktop/drawings/tool_levels.go`, `tool_levels_test.go`, `drawing.go` (`Style()` reads `style.levels`), the fixture

**Interfaces:**
- Consumes: `state.FibLevel`, `Level`, `Space.PriceText`, `Label`, `Line.Pattern`.
- Produces: the registered `fib`; `func DefaultFibLevels() []Level` (24 rows, eleven visible); `func LevelText(v float64) string` ("0", "0.236", "1", "1.618").

Measured (25.4):

| Part | Measure |
|---|---|
| Clicks | 2: the first is level 1, the second level 0 |
| Level lines | one per visible level between the two bars, 2 px: 0 #808080, 0.236 #f23645, 0.382 #ff9800, 0.5 #4caf50, 0.618 #089981, 0.786 #00bcd4, 1 #808080, 1.618 #2962ff, 2.618 #f23645, 3.618 #9c27b0, 4.236 #e91e63 |
| Bands | between two neighbouring visible levels, a fill at 0.2 opacity in the colour of the one farther from 0 |
| Diagonal | from point to point, #808080, 2 px, a dash of 10 and a gap of 12 |
| Labels | one per level, its right end 8 dp left of the lines' left end, 12 sp, in the level's colour: "0.618 (65,789.43)" |
| Handles | two round ones on the points |
| Toolbar | Line tool colors, whose bar is the gradient of the visible levels' colours, and Line tool width |
| Levels that are off by default | each with its own colour (measured, section 30.4): 1.272 #ff9800, 1.414 #f23645, 2.272 #ff9800, 2.414 #4caf50, 2 #089981, 3 #00bcd4, 3.272 #808080, 3.414 #2962ff, 4 #f23645, 4.272 #9c27b0, 4.414 #e91e63, 4.618 #ff9800, 4.764 #089981 |

A level's price is `second + (first − second) · value`, as in `drawings.js`. The level lines, the diagonal and the bands are the body. The toolbar's colour button sets every level's colour, the levels that are off too, and the diagonal's (`color`), and writes the 24 levels; the bands follow at 0.2 (measured, section 30.4). Its popup has no Opacity (268 dp high, section 30.4). The width is every level line's and the diagonal's.

What the app writes: `{"id": …, "type": "fib", "points": [two], "color": "#808080"}`. `color` is the diagonal's, and the grey the browser draws all its levels in today. The browser goes on drawing its own eight levels (the design: "drawn with the browser's levels").

- [ ] **Step 1: Write the failing tests:** `TestDefaultFibLevels` (24 in the order of 25.4's dialog, each with its measured colour, the thirteen that are off too: section 30.4); `TestLevelText`; `TestFibScene` (points at 70,000 and 60,000 on bars 100 dp apart: eleven body lines of width 2 between the two x, at `Y` of 60,000 + 10,000 · value, in their colours; ten bands, each in the farther level's colour at alpha 0.2; one diagonal with `Pattern` {10, 12} in #808080; eleven labels with `H` at the end, 8 dp left of the left x, reading as the table says through `PriceText`); `TestAFibEitherWay` (first point lower: level 1 is the lower price and 1.618 lies below it); `TestAFlatFib`; `TestFibFarLevelsAreClipped` (4.236 is 5,000 dp under the pane: no line or band has a point outside the pane, and its label isn't in the scene); `TestFibReadsSavedLevels` (`style.levels` with two levels, one invisible: one line, no band); `TestOddLevels`; `TestFibWidth` (`style.width` 4: every line and the diagonal); `TestFibHandlesAndMarks`; `TestFibColourControlSetsEveryLevel` (through `Behaviour.Toolbar`'s control key `style.levels.*.color`: 24 levels written, all in the colour, their values and visibility kept, and `color` set to it; section 30.4); `TestABrowserFibGetsTradingViewsLevels` (no `color`, no `style`: the default list, the diagonal in #808080); `TestFibFixture`.
- [ ] **Step 2: Run** `go test ./internal/desktop/drawings/ -run 'Fib|LevelText|OddLevels'`. Expected: FAIL.
- [ ] **Step 3: Implement.** `shell/drawstyle.go` (PR 5) learns the key `style.levels.*.color` in Task D47 if PR 5 has merged, and otherwise PR 5's Task D35 does when it rebases; the test here goes through `drawings` only.
- [ ] **Step 4: Run** the three test commands of Task D45. Expected: PASS.
- [ ] **Step 5: Commit** `git commit -m "Add the Fib retracement tool with TradingView's levels, bands and labels"`

---

### Task D47: The Fib's levels in the dialog

**Files:**
- Modify: `internal/desktop/drawings/tool_levels.go` (`Behaviour.Settings`), `tool_levels_test.go`, `internal/desktop/shell/drawsettings.go`, `drawstyle.go`, `drawsettings_test.go`

**Interfaces:**
- Consumes: `RowLevels`, `openDrawSettings`, `styleValue`, `setStyle`, `kit.Checkbox`, `kit.TextField` (`Numeric`), `kit.Swatch`.
- Produces: the keys `style.levels.N.visible`, `style.levels.N.value`, `style.levels.N.color` and `style.levels.*.color` in `styleValue` and `setStyle`. The first write of any of them on a drawing without `style.levels` writes the default list first.

Measured (25.4, 25.5): the dialog is 457 dp wide. **Style**: Trend line, a check and a colour #808080 (the diagonal: the key `color`; the check is `style.trendLine`, absent for ticked, and unticked leaves the diagonal out and `color` as it is, so the levels, the marks and the browser's own levels keep their colour (P)); Levels line, a width; the 24 level rows in two columns of twelve, each a checkbox, a number field with the value, and a colour button. **Coordinates**: #1, #2. No Text tab. Extend, "Use one color", Background, Reverse, Prices, Levels, Labels, Text, Font size and "Fib levels based on log scale" aren't built.

This task needs PR 5. If PR 5 hasn't merged when the track reaches it, the `Behaviour.Settings` part and its `drawings` test are built now and the shell's part waits as the first commit after the rebase onto PR 5; the pull request says which.

- [ ] **Step 1: Write the failing tests:** `drawings`: `TestFibSettings` (two tabs; Style's rows are the check-and-colour, the width and one `RowLevels`; Coordinates' are two `RowPoint`). Shell: `TestFibDialogIs457Wide`; `TestLevelRowsInTwoColumns` (12 and 12, in the default list's order, eleven ticked); `TestTickingALevelShowsItAtOnce` (1.272 ticked: the override draws twelve lines; nothing written); `TestOkWritesTheLevels` (`style.levels` has 24 entries, 1.272 visible; one `Update`); `TestALevelsValueAndColour` (0.5 changed to 0.55 and to #ffeb3b); `TestCancelLeavesNoLevels` (the drawing still has no `style`); `TestLevelsKeepUnknownKeys` (a saved level with an extra key keeps it through an edit of another level).
- [ ] **Step 2: Run** `go test ./internal/desktop/drawings/ ./internal/desktop/shell/ -run 'FibSettings|FibDialog|LevelRows|TickingALevel|OkWritesTheLevels|ALevelsValue|CancelLeavesNoLevels|LevelsKeep'`. Expected: FAIL.
- [ ] **Step 3: Implement.**
- [ ] **Step 4: Run** both packages. Expected: PASS.
- [ ] **Step 5: Commit** `git commit -m "Fib retracement's levels in its settings dialog"`

---

### Task D48: Exit checks, golden images and the comparison

**Files:**
- Create: `internal/desktop/shell/exit_levels_test.go`, `internal/desktop/chart/golden_cases_levels_test.go`, and the images

- [ ] **Step 1: Write the exit tests:** `TestExitParallelChannel` (3 presses, 6 handles of which 2 square, "drawn"); `TestExitFibRetracement` (2 presses, 2 handles, "drawn"). Add both to `TestDrawingsOpBuildBudget`'s mix: a Fib is the scene with the most parts, and the bound of 1.0 ms holds with 20 of them among the 200.
- [ ] **Step 2: Run** `go test ./internal/desktop/shell/ -run Exit && TRADECRAFT_PERF_BUDGET=ci go test ./internal/desktop/chart -run DrawingsOpBuildBudget -count=1 -v`. Expected: PASS.
- [ ] **Step 3: Golden images,** both themes at 1× and 2×: `draw-channel`, `draw-channel-selected`; `draw-fib` (upward, all eleven levels in view), `draw-fib-down-selected`; and the shell's `draw-settings-fib`. Take them from `golden-diff`, look, commit.
- [ ] **Step 4: Compare** with the widget, both themes: the channel's lines, dash and fill; the Fib's colours, bands, label places and the diagonal's dash, by number against 25.4. List what differs.
- [ ] **Step 5: Commit** `git commit -m "Exit checks and golden images for the channel and the Fib retracement"`

---

### Task D48a: The README

**Files:**
- Modify: `README.md` ("Desktop app (preview)")

- [ ] **Step 1: Write.** The built tools gain Parallel channel (three clicks, what the handles do) and Fib retracement (which click is which, how to switch levels on and off), with a line saying that today's browser version shows a Fib with its own eight levels.
- [ ] **Step 2: Check** in the app.
- [ ] **Step 3: Commit** `git commit -m "README: the parallel channel and the Fib retracement"`

## Self-review notes

- **Design table rows covered:** Parallel channel (3 clicks; 4 corners and 2 mid-edge; line, background, text colour, width; drawn) and Fib retracement (2; 2; levels' colours, width; drawn with the browser's levels).
- **Checked in the code:** the browser's `channel` case draws the first line when the third point is missing and computes `off` as written above; `FIB_LEVELS` is `[0, 0.236, 0.382, 0.5, 0.618, 0.786, 1, 1.618]` and a level's price is `b.price + (a.price − b.price) · lv`; the browser strokes a Fib in `d.color || "#787b86"`.
- **Measured by PR 0 (section 30.4):** the channel's handles and where its third point is saved, the Fib's colour button, the colours of the levels that are off.
