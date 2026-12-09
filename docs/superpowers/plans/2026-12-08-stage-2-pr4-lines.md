# Stage 2, PR 4: The Line Tools Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Add the six tools that are one line or two: Ray, Extended line, Horizontal line, Horizontal ray, Vertical line and Crossline, with their axis labels that stay and the four keys that drop one at the pointer.

**Architecture:** All six live in `internal/desktop/drawings/tool_lines.go` beside Trendline and share its code: `lineBehaviour(back, forth)` for the two-point lines, and one `levelBehaviour` for the one-point ones, which differ in which of a horizontal and a vertical line they draw and where it starts. Nothing in the chart or the shell knows them by name, except the instant keys, which the catalogue marks.

**Tech Stack:** Go 1.27.1, `internal/desktop/drawings`, the chart's layer (PR 2).

**Spec:** measurements 25.1 (the instant keys, Shift), 25.2 (their toolbar rows), 25.3, 25.4 (rows Ray to Crossline); drawing-tools spec 1.3; gap 9. Overview: `2026-12-08-stage-2-overview.md`.

## Global Constraints

The overview's apply. For this PR:

- Branch `app/stage-2-4-lines`, cut from `app/stage-2-2-layer`: track B's first. It touches `drawings/tool_lines.go`, `drawings/scene.go` (one field), the chart's layer (the same field), `shell/drawkeys.go`, the fixture, and its own test and golden files.
- A ray and an extended line are clipped to the pane with `drawings.Extend`; none is drawn as a long segment.
- Each tool's entry in `internal/state/testdata/drawings-v2.json` is what the app writes, and `web/test/drawings.test.mjs` reads the same file: a v1 type is drawn by the browser, `crossline` is skipped and kept.
- The style check of each tool's exit test is skipped until PR 5 sets `hasDrawToolbar` (overview, "Order").

## Review Focus

- **A horizontal line far above the view, a vertical line on a bar that scrolled out.** Expected: no line, no label on the axis, no handle, and the drawing is still selected if it was. Task D29 `TestALevelOutsideThePaneDrawsNothing`.
- **`⌥H` with the pointer over the header, a dialog, an indicator's pane or nowhere.** Expected: nothing is placed and nothing is written. Task D31 `TestAnInstantKeyNeedsThePointerOnThePricePane`.
- **A ray whose two points share a bar and a price.** Expected: it has no direction and draws only its handles. Task D28 `TestARayWithoutDirection`.

---

### Task D28: Ray and Extended line

**Files:**
- Modify: `internal/desktop/drawings/tool_lines.go`, `tool_lines_test.go`, `internal/state/testdata/drawings-v2.json`

**Interfaces:**
- Consumes: `lineBehaviour(back, forth bool) Behaviour` (Task D12), `Extend`.
- Produces: the registered `ray` (`lineBehaviour(false, true)`) and `extended` (`lineBehaviour(true, true)`).

Measured (25.4): Ray is the segment and on from the second point to the pane's edge; Extended line is the line through both points from edge to edge of the pane. Both: #2962ff, 2 px, solid, round ends, two round handles on the points, the axis feedback of 25.3, Trendline's toolbar and dialog rows. Shift holds the second point to 0°, 45° or 90° as for Trendline. The whole drawn line is the body: a press on a ray's extension selects it.

What the app writes: as Trendline with `"type": "ray"` or `"extended"`.

The coordinates in these tests are where a line is seen to end: at the pane's edge. `drawings.Build` keeps a line `Bleed` (2 dp) past the edges, so that one whose middle is just off the pane shows the inner half of its stroke, and the chart's clip to the plot cuts the rest. A ray and an extended line therefore end at (402, 49) and (−2, 251) in the scene, a Horizontal ray from left of the pane starts at −2, and a Horizontal line and a Vertical line, built from 0 to the pane's size, need no bleed.

- [ ] **Step 1: Write the failing tests:** `TestRayScene` (in a 400 × 300 `Linear` space, points at (100, 200) and (200, 150): one body line from (100, 200) to where the line meets the right edge, (400, 50)); `TestExtendedScene` (the same points: from the left edge (0, 250) to (400, 50)); `TestRayPointingLeftEndsAtTheLeftEdge`; `TestARayWithoutDirection` (both points equal: no line, two handles); `TestAnExtendedLineOutsideThePane` (both points above the pane on a flat line: no line); `TestRayHitOnItsExtension`; `TestRayAndExtendedFixtures` (placing at the fixture's points gives the fixture's drawings).
- [ ] **Step 2: Run** `go test ./internal/desktop/drawings/ -run 'Ray|Extended'`. Expected: FAIL.
- [ ] **Step 3: Implement.**
- [ ] **Step 4: Run** `go test ./internal/desktop/drawings/ ./internal/state/ && node --test web/test/drawings.test.mjs`. Expected: PASS.
- [ ] **Step 5: Commit** `git commit -m "Add the Ray and Extended line tools"`

---

### Task D29: Horizontal line and Horizontal ray

**Files:**
- Modify: `internal/desktop/drawings/tool_lines.go`, `tool_lines_test.go`, the fixture

**Interfaces:**
- Consumes: `Behaviour.Move`, `Mark.Stay`, `Handle.Square`, `ShapeNS`.
- Produces: `levelBehaviour(horizontal, vertical, fromPoint bool) Behaviour`, and the registered `hline` (`true, false, false`) and `hray` (`true, false, true`).

Measured (25.4, 25.2):

| | Horizontal line | Horizontal ray |
|---|---|---|
| Clicks | 1 | 1 |
| Drawn | across the pane at the price | from the point's bar to the pane's right edge |
| Handles | a square one at 90% of the pane's width, on the line | a round one on the point |
| Axes | its price label stays while it isn't selected, in the line's colour; no time label | the price label stays; selected, the bar's time label too |
| Toolbar | Trendline's four controls | the same |
| Dialog | **Style**: the line row and the style select. **Text**: colour, size 12, the text. **Coordinates**: the price | the same with the bar's number beside the price |

Dragging a Horizontal line's body or handle changes its price only; its saved time stays what the click gave it, since the browser's `hitTest` and `handleAt` read it. The square handle's pointer is `ns-resize` (25.1). Dragging a Horizontal ray's body moves it in price and bars like any drawing; its handle moves its point.

What the app writes: `{"id": …, "type": "hline", "points": [{time, price}], "color": "#2962ff"}`, and the same with `hray`.

- [ ] **Step 1: Write the failing tests:** `TestHLineScene` (a body line from x 0 to the pane's width at the price's y); `TestHLineHandle` (one, square, at 0.9 × width, shape `ShapeNS`); `TestHLineMarks` (one price mark with `Stay` in the line's colour, no time mark); `TestHLineMovesInPriceOnly` (`Move` by 3 bars and 20 dp: the time is unchanged, the price is 20 dp of price on); `TestHRayScene` (from the point's x to the right edge); `TestHRayLeftOfThePane` (the point is off to the left: the line starts at x 0); `TestHRayMarks` (the price with `Stay`; the time without); `TestALevelOutsideThePaneDrawsNothing` (no line, no handle; the mark is there and Task D15 leaves its label out); `TestLevelFixtures`.
- [ ] **Step 2: Run** `go test ./internal/desktop/drawings/ -run 'HLine|HRay|ALevel|LevelFixtures'`. Expected: FAIL.
- [ ] **Step 3: Implement.**
- [ ] **Step 4: Run** the three test commands of Task D28. Expected: PASS.
- [ ] **Step 5: Commit** `git commit -m "Add the Horizontal line and Horizontal ray tools, with price labels that stay on the axis"`

---

### Task D30: Vertical line and Crossline

**Files:**
- Modify: `internal/desktop/drawings/tool_lines.go`, `tool_lines_test.go`, `scene.go` (`Line.Panes`), `internal/desktop/chart/drawlayer.go`, `render_scene.go`, `drawlayer_test.go`, the fixture

**Interfaces:**
- Consumes: `levelBehaviour`, `ShapeEW`.
- Produces: `Line.Panes bool`: a vertical line that the chart draws from the price pane's top through every indicator pane to the last one's bottom, outside the price pane's clip. The registered `vline` (`levelBehaviour(false, true, false)`) and `crossline` (`levelBehaviour(true, true, false)`).

Measured (25.4, 25.2):

| | Vertical line | Crossline |
|---|---|---|
| Clicks | 1 | 1 |
| Drawn | down the pane on the bar | both lines through the point |
| Handles | a square one at 90% of the pane's height, on the line | a round one on the crossing |
| Axes | its time label stays; no price label | both labels stay |
| Toolbar | Trendline's four | Line tool colors, Line tool width, Style: no text colour |
| Dialog | **Style**: the line row and the style select. **Text**: colour, size 14, the text. **Coordinates**: the bar | **Style** and **Coordinates** (price and bar). No Text tab |

A Vertical line's body and handle change its bar only (the handle's pointer is `ew-resize` (P)); a Crossline moves both ways. The vertical line of both is drawn through every pane (measured, section 30.7: from 0 to the bottom of the price pane and of RSI's, while the line's Extend is on, its default; overview, decision 17): `Line.Panes` is set, and the chart draws that line once more per indicator pane at the same x. It can be hit only in the price pane (P). A Vertical line placed in an indicator's pane (Task D68b) belongs to that pane and is drawn through every pane the same way.

`crossline` is a new type: the browser skips it and keeps it (Task D3).

What the app writes: `{"id": …, "type": "vline", "points": [{time, price}], "color": "#2962ff"}`, and the same with `crossline`.

- [ ] **Step 1: Write the failing tests:** `TestVLineScene` (a body line from y 0 to the pane's height on the bar's x, with `Panes`); `TestVLineHandle` (square, at 0.9 × height, `ShapeEW`); `TestVLineMarks` (a time mark with `Stay`, no price mark); `TestVLineMovesInBarsOnly`; `TestCrosslineScene` (two body lines, the vertical one with `Panes`); `TestCrosslineHandleAndMarks` (one round handle on the crossing; both marks with `Stay`); `TestCrosslineHasNoTextControl`; chart: `TestAVerticalLineRunsThroughThePanes` (a chart with an RSI and a MACD pane: the line's quads are in all three pane rectangles and not in the separators between them); `TestAVerticalLineIsHitInThePricePaneOnly`; `TestVLineAndCrosslineFixtures`.
- [ ] **Step 2: Run** `go test ./internal/desktop/drawings/ ./internal/desktop/chart/ -run 'VLine|Crossline|AVerticalLine'`. Expected: FAIL.
- [ ] **Step 3: Implement.**
- [ ] **Step 4: Run** both packages, the state's, and the node test (it asserts that `crossline` isn't drawn and can't be hit). Expected: PASS.
- [ ] **Step 5: Commit** `git commit -m "Add the Vertical line and Crossline tools"`

---

### Task D31: A line at the pointer with one key

**Files:**
- Modify: `internal/desktop/shell/drawkeys.go`, `drawkeys_test.go`, `internal/desktop/chart/draw_input.go` (`Chart.Pointer`)

**Interfaces:**
- Consumes: `Chart.PlaceAt` (Task D13), `Info.Instant`, the catalogue's keys.
- Produces: `func (c *Chart) Pointer() (at f32.Point, ok bool)`: the pointer's place when it is over the price pane.

Measured (25.1): `⌥H`, `⌥V`, `⌥C` and `⌥J` put a Horizontal line, Vertical line, Crossline or Horizontal ray at the pointer at once, selected; the Cross cursor stays active, so no tool is armed before or after, also with Keep drawing on. The point is snapped like a click's: the bar under the pointer, and the magnet if it is on. Each is one update and one undo entry (`create horizontal line`). With the pointer anywhere but over the price pane, nothing happens (P for an indicator's pane: section 30.7 measured clicks there with a tool armed, which draw in that pane (Task D68b), but not these keys; Task M2 tries them).

`drawkeys.go` makes these from the catalogue as it makes the arm keys: a built tool with `Instant` gets a filter for its key, and its handler calls `PlaceAt(id, Pointer())`.

- [ ] **Step 1: Write the failing tests:** `TestAltHDropsAHorizontalLine` (the pointer at a place in the pane, `⌥H`: one `Update`; the state has an `hline` whose price is the pointer's and whose time is the bar's; it is selected; `Chart.Tool()` is `""`); `TestTheFourInstantKeys` (`V`, `C`, `J` each make their type); `TestAnInstantKeyUsesTheMagnet`; `TestAnInstantKeyNeedsThePointerOnThePricePane` (the pointer on the header, on an indicator's pane, on the price axis, and outside the window: no update); `TestAnInstantKeyUnderADialogDoesNothing`; `TestAnInstantKeyIsOneUndo`; `TestAHeldInstantKeyPlacesOne` (six repeated key-downs: one line, as `⌥L` toggles once, measurements 12.1).
- [ ] **Step 2: Run** `go test ./internal/desktop/shell/ -run 'AltH|InstantKey'`. Expected: FAIL.
- [ ] **Step 3: Implement.**
- [ ] **Step 4: Run** the package. Expected: PASS.
- [ ] **Step 5: Commit** `git commit -m "Drop a horizontal or vertical line, a crossline or a horizontal ray at the pointer with one key"`

---

### Task D32: Exit checks, golden images and the comparison

**Files:**
- Modify: `internal/desktop/shell/exit_lines_test.go`
- Create: `internal/desktop/chart/golden_cases_lines_test.go`, and the images

**Interfaces:**
- Consumes: `checkTool`, `toolCase`, `addGoldenCases` (Task D18).

- [ ] **Step 1: Write the exit tests,** one per tool, with the design's table: `TestExitRay` and `TestExitExtended` (2 presses, 2 handles, "drawn"); `TestExitHLine` (1 press, 1 handle, 1 square, "drawn"); `TestExitHRay` (1, 1 round, "drawn"); `TestExitVLine` (1, 1 square, "drawn"); `TestExitCrossline` (1, 1 round, "skipped"). Add the six to `TestDrawingsOpBuildBudget`'s mix.
- [ ] **Step 2: Run** `go test ./internal/desktop/shell/ -run Exit`. Expected: PASS for the seven checks that don't need the toolbar; the style check says skipped unless PR 5 has merged.
- [ ] **Step 3: Golden images,** both themes at 1× and 2×: `draw-lines` (one of each of the seven line tools, none selected: the three labels that stay on the price axis and the two on the time axis show); `draw-hline-selected` (the square handle at 90%, the blue label); `draw-crossline-selected`; `draw-ray-dotted` (a dotted ray of width 4 and a dashed extended line of width 1); `draw-vline-panes` (a vertical line through an RSI pane). Take them from `golden-diff`, look, commit.
- [ ] **Step 4: Compare** with the widget, both themes: each of the six placed at the same bar and price as in ours; handles, lines and axis labels by number against 25.3 and 25.4. List what differs.
- [ ] **Step 5: Commit** `git commit -m "Exit checks and golden images for the line tools"`

---

### Task D32a: The README

**Files:**
- Modify: `README.md` ("Desktop app (preview)")

- [ ] **Step 1: Write.** The list of built tools gains the six, with the four keys (`⌥H`, `⌥J`, `⌥V`, `⌥C`) and one line on Shift.
- [ ] **Step 2: Check** the keys in the app.
- [ ] **Step 3: Commit** `git commit -m "README: the line tools"`

## Self-review notes

- **Design table rows covered:** Ray, Extended line, Horizontal line, Horizontal ray, Vertical line, Crossline, each with its clicks, handles, style controls and browser column.
- **Measurements used:** 25.4's six rows; 25.1's instant keys; 25.3 through Task D15. The dialog rows Extend, Price label, Time label and text alignment aren't built (overview, decision 13).
- **Checked in the code:** the browser's `hitTest` treats `hline` by `|y − a.y|`, `hray` from `a.x − 4` and `vline` by `|x − a.x|`, so the saved time of an `hline` and the saved price of a `vline` matter only to `handleAt`; both are written, as today.
