# Stage 2, PR 6: Rectangle, the Three Ranges, Measure and Zoom Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Add the tools that are a box between two points: Rectangle, Price range, Date range and Date and price range as saved drawings, and the two that are never saved, Measure and Zoom in with its Zoom out.

**Architecture:** `drawings/tool_boxes.go` holds the four saved tools over one helper for a box's corners, handles and drags, and `drawings/stats.go` the sums a range's label prints. Measure is the Date and price range's scene with TradingView's own colours for a ruler, kept by the chart for as long as it shows and never given to the shell. Zoom in is a box that ends in a change of the chart's view, which the shell records so that Zoom out and undo can step back.

**Tech Stack:** Go 1.27.1, `internal/desktop/drawings`, the chart's layer and input (PR 2).

**Spec:** measurements 24.6 (Measure), 24.7 (Zoom), 25.2, 25.4 (rows Price range to Rectangle); drawing-tools spec 1.6 to 1.9; design "Drawing schema v2" ("Measure"). Overview: `2026-12-08-stage-2-overview.md`.

## Global Constraints

The overview's apply. For this PR:

- Branch `app/stage-2-6-boxes`, cut from `app/stage-2-4-lines`.
- A saved `measure` drawing is the Date and price range, whoever made it: one the browser saved gets TradingView's blue box and three-line label in the app and keeps the browser's own look in the browser.
- Measure and Zoom in write nothing to `state.json` and make no drawing. A zoom is an undo entry; a measure isn't.
- A box's fill and lines are clipped to the pane (`ClipPoly`, `ClipSegment`); a label whose box is off the pane isn't drawn.
- The numbers in a label are formatted by the chart (`Space.PriceText`, `Space.VolumeText`), with U+2212 for a minus sign.

## Review Focus

- **A box drawn right to left or top to bottom, and a box of no width or no height.** Expected: the same box whichever corner came first; the arrows point from the first point to the second; a range of zero bars says `0 bars` and divides by nothing. Task D40 `TestABoxFromAnyCorner`, Task D41 `TestARangeOfNothing`.
- **A range on a symbol without volume, or over bars the chart hasn't loaded.** Expected: the "Vol" line stays and reads `Vol 0` (measured, section 30.4, on FX_IDC:EURUSD), and the bar count is still right from the times. Task D41 `TestAVolumeOfZero`, `TestARangeBeyondTheBars`.
- **Zoom in to a box one bar wide or a pixel high.** Expected: the view zooms to the chart's own limits (its maximum bar spacing, its smallest price range) and Zoom out comes back exactly. Task D43 `TestATinyZoomBox`.

---

### Task D40: Rectangle

**Files:**
- Create: `internal/desktop/drawings/tool_boxes.go`, `tool_boxes_test.go`
- Modify: `internal/state/testdata/drawings-v2.json`

**Interfaces:**
- Consumes: `Register`, `Behaviour`, `ClipPoly`, `ClipSegment`, `Handle`, `ShapeNS`, `ShapeEW`.
- Produces: the registered `rect`, and for this file's other tools:

```go
// box is the two saved points as a box on screen: its corners in the order top left, top right, bottom
// right, bottom left, and which saved point each side belongs to.
type box struct{ /* … */ }
func boxOf(d *Drawing, sp Space) box
// boxHandles adds the handles asked for: the two clicked corners, all four, and the four sides' middles.
func boxHandles(b box, corners4, mids bool, dst []Handle) []Handle
// boxDrag moves handle h: a clicked corner is its point; another corner takes the time of one point and the
// price of the other; a side's middle changes one point's price or time.
func boxDrag(d *Drawing, sp Space, h int, to Point)
```

Measured (25.4, 25.2): two clicks on opposite corners. The outline is #9c27b0, 2 px; the fill inside it rgba(156, 39, 176, 0.2). Handles: four round ones on the corners and four square ones on the sides' middles; a square one on the top or bottom side has the pointer `ns-resize` (25.1), one on the left or right side `ew-resize` (P). Axis feedback as 25.3: a mark on each point's price and time. The outline and the fill are the body.

Toolbar: Line tool colors #9c27b0, Line tool backgrounds, Line tool text colors #9c27b0, Line tool width, Style. Dialog: **Style**: Border (a line row), Background (a check and a colour: unticked writes the fill with alpha 0 (P)), the style select. **Text**: colour #9c27b0, size 14, the text. **Coordinates**: #1, #2. Extend and Middle line aren't built.

What the app writes: `{"id": …, "type": "rect", "points": [{time, price}, {time, price}], "color": "#9c27b0"}`. No `style`: the fill follows the colour at 0.2 (overview, decision 5), and the browser draws it purple with its own 0.12.

- [ ] **Step 1: Write the failing tests:** `TestRectScene` (four body lines and one body fill between the corners, width 2, the fill at alpha 0.2 of the line's colour); `TestRectDefaultsArePurple`; `TestABrowserRectIsBlue` (no `color`: #2962ff, decision 4); `TestABoxFromAnyCorner` (the four orders of two opposite corners give the same four lines); `TestRectHandles` (eight: four round on the corners, four square on the middles with `ShapeNS` top and bottom and `ShapeEW` at the sides); `TestDragACornerThatWasntClicked` (the top right corner of a box clicked bottom left then top right… and of one clicked top left then bottom right: the point that owns the time gets the new time, the other the new price, and the opposite corner doesn't move); `TestDragASide` (the top side's middle changes one price and no time); `TestRectHalfOutOfThePane` (the fill is its inner part, the lines are clipped, no NaN); `TestRectToolbarAndSettings`; `TestRectFixture`.
- [ ] **Step 2: Run** `go test ./internal/desktop/drawings/ -run 'Rect|ABox|DragACorner|DragASide'`. Expected: FAIL.
- [ ] **Step 3: Implement.**
- [ ] **Step 4: Run** `go test ./internal/desktop/drawings/ ./internal/state/ && node --test web/test/drawings.test.mjs`. Expected: PASS.
- [ ] **Step 5: Commit** `git commit -m "Add the Rectangle tool"`

---

### Task D41: Price range, Date range, Date and price range

**Files:**
- Create: `internal/desktop/drawings/stats.go`, `stats_test.go`
- Modify: `internal/desktop/drawings/tool_boxes.go`, `tool_boxes_test.go`, the fixture

**Interfaces:**
- Consumes: `boxOf`, `boxHandles`, `Space.PriceText`, `VolumeText`, `Bar`, `Axis.Index`, `MinMove`, `Line.Head`, `Label`.
- Produces:

```go
// Stats is what a range's label says about the way from a to b.
type Stats struct {
	Change, Percent float64 // b's price less a's, and that as a percent of a's
	Ticks      int64        // Change in price steps
	Bars       int          // whole bars from a to b
	Seconds    float64
	Volume     float64
	HasVolume  bool         // some bar between them has a volume
}
func StatsOf(sp Space, a, b Point) Stats
func (s Stats) PriceLine(sp Space) string // "12,384.16 (20.82%) 1,238,416"
func (s Stats) TimeLine() string          // "33 bars, 33d"
func (s Stats) VolumeLine(sp Space) string // "Vol 532.38 K", or "" without volume

// rangeScene builds a range's box, arrows and label into out, with the colours of `look`. Measure uses it too.
type rangeLook struct {
	Fill, Line, Arrow, LabelFill, LabelText color.NRGBA
	LineWidth, ArrowWidth, Head float64
	Price, Time bool // which arrows and which of the label's lines
	EdgeLines   bool
	LabelAsWideAsTheBox bool
}
func rangeScene(a, b Point, sp Space, lk rangeLook, out *Scene)
```

Measured (25.4):

| | Price range | Date range | Date and price range |
|---|---|---|---|
| Type id | `pricerange` (new) | `daterange` (new) | `measure` (v1) |
| Fill | rgba(41, 98, 255, 0.15) between the points | the same | the same |
| Lines, #2962ff, 2 px | one on the first price and one on the second, the box's width | one down each side | none |
| Arrow, in the line's colour and width | up the middle from the first price to the second, with a head of two 14 px strokes | across the middle from the first bar to the second | both |
| Label | 10 dp above the box: a box of radius 4, #222222 / #fff, 25 dp high, one line in #fff / #000, 12 sp | two lines, 45 dp high | three lines, 65 dp high, 20 dp apart |
| Label's lines | the price line | the time line, then the volume line | all three |
| Handles | two round ones on the clicked corners | the same | the same |
| Toolbar | Color, Background color, Line tool text colors, Line tool width | the same | the same |
| Dialog | **Style**: a line row, Background (check and colour). **Text**: colour, size, the text. **Coordinates**: #1, #2 | the same | the same |

The label's box is 18 dp wider than its widest line (P: the 9 dp of padding 24.6 gives for Measure's). When the second price is below the first, the label is 10 dp under the box and the price line's numbers carry U+2212; the colours stay the drawing's own, the fill, the lines and the #222222 label, and the arrow points down (measured, section 30.4).

The lines of a label:

- **Price line:** the change as `PriceText` of its size, with `−` before it when negative; the percent with two decimals in brackets; the change in price steps (`Change / MinMove`, rounded) with thousands separators. "12,384.16 (20.82%) 1,238,416", "−28,999.55 (−45.98%) −2,899,955".
- **Time line:** `N bars, ` and the time between the two points (measured, section 30.4): days and hours, `1d 2h`, `6d 6h`, `24 bars, 1d`, `5h`, `400d`, with a part of zero left out; never weeks or years. It is calendar time, not bars: 30 daily bars of EURUSD read `30 bars, 42d`. Drawn leftward both numbers carry an ASCII hyphen, `-5 bars, -5h`. Both points on one bar: `0 bars, ` and nothing after. Minutes, `5h 30m` and `45m`, are (P): no range under an hour was measured.
- **Volume line:** `Vol ` and `VolumeText` of the sum of the volumes of the bars from the first point's to the second's, both counted (P). The space before the suffix is U+202F (`Vol 28.39 K`; measured, section 30.4). Without volume the line stays and reads `Vol 0` (measured, section 30.4).

What the app writes: `{"id": …, "type": "pricerange" | "daterange" | "measure", "points": [two], "color": "#2962ff"}`.

- [ ] **Step 1: Write the failing tests:** `TestStatsOf` (from 59,500 to 71,884.16 over 33 daily bars with known volumes: change 12,384.16, percent 20.81…, ticks 1,238,416 with a step of 0.01, 33 bars, 2,851,200 s, the volume's sum); `TestPriceLine` ("12,384.16 (20.82%) 1,238,416", and the downward one with three U+2212); `TestTimeLine` (section 30.4's: "33 bars, 33d", "26 bars, 1d 2h", "49 bars, 2d 1h", "150 bars, 6d 6h", "24 bars, 1d", "5 bars, 5h", "400 bars, 400d", leftward "-5 bars, -5h" with ASCII hyphens; 30 daily bars over six weekends: "30 bars, 42d"; and (P) 5.5 hours on 30m bars: "11 bars, 5h 30m"); `TestVolumeLine` (U+202F before the suffix); `TestAVolumeOfZero` (bars with volume 0 or NaN: `Vol 0`, and the Date range's label keeps its two lines); `TestARangeOfNothing` (both points equal: "0 bars, ", percent 0, no NaN; measured, section 30.4); `TestARangeBeyondTheBars` (the second point five steps past the last bar: 5 more bars counted, the volume from the bars there are); `TestARangeFromAPriceOfZero` (percent is 0 and not ±Inf); `TestPriceRangeScene` (the fill, two edge lines of the box's width, one arrow with `Head` 14, one label with one line, 10 dp above the box, `Radius` 4); `TestDateRangeScene`; `TestMeasureScene` (both arrows, no edge lines, three lines, `LineGap` 20); `TestADownwardRangesLabelIsUnderTheBox` (10 dp under it, the colours unchanged, the arrow down; section 30.4); `TestRangeLabelFollowsTheTheme` (`Look.Dark`: #222222 with white text; light: white with black); `TestABrowserMeasureIsADateAndPriceRange` (the v1 fixture's `measure` decodes and builds this scene); `TestRangeFixtures`.
- [ ] **Step 2: Run** `go test ./internal/desktop/drawings/ -run 'Stats|PriceLine|TimeLine|VolumeLine|AVolumeOfZero|ARange|PriceRange|DateRange|Measure|Downward|RangeLabel|BrowserMeasure|RangeFixtures'`. Expected: FAIL.
- [ ] **Step 3: Implement.** Thousands separators are written by one helper in `stats.go`, used for the ticks.
- [ ] **Step 4: Run** the three test commands of Task D40; the node test asserts that `pricerange` and `daterange` are skipped and `measure` drawn. Expected: PASS.
- [ ] **Step 5: Commit** `git commit -m "Add Price range, Date range and Date and price range"`

---

### Task D42: Measure

**Files:**
- Create: `internal/desktop/chart/measure.go`, `measure_test.go`
- Modify: `internal/desktop/chart/draw_input.go` (the press with `⇧`, and the press that ends a measure), `draw_axis.go` (its bands and labels), `drawlayer.go`, `internal/desktop/drawings/tool_boxes.go` (`measureLook`, and the registered `tool:measure`), `internal/desktop/shell/drawings_test.go`

**Interfaces:**
- Consumes: `rangeScene`, `rangeLook`, `Chart.ArmTool("tool:measure")`, `ToolDone`, `Shell.useTool` (Task D16). The column's Measure button is PR 3's and shows once `tool:measure` is registered.
- Produces: `func (c *Chart) Measuring() bool`: a measure is armed, growing or shown.

Measured (24.6), the same in both themes:

| Part | Measure |
|---|---|
| Start | a click on the ruler button, or `⇧` + a press on the price pane with no tool armed, which is the first point. The button is `Active` while armed |
| Presses | the first sets a corner, the box follows the pointer, the second freezes it and the cursor's button is active again; the next press anywhere on the chart removes it. Esc while armed disarms, and Esc after the first press removes the box |
| Points | x on a bar's middle, y where the pointer is: no magnet |
| Box, upward | rgba(41, 98, 255, 0.2) |
| Arrows, upward | #1e53e5, 1 px, round ends: one across the box's middle height from the first point's side to the second's, one up its middle from the first price to the second, each with a head of two 7 px strokes |
| Label, upward | a box filled #2962ff, radius 4, as wide as the measure's box, or its widest line plus 18 dp when that is more; centred on the box's middle, 10 dp above it; three lines in white 12 sp, centred, 20 dp apart; 70 dp high |
| Downward | box rgba(247, 82, 95, 0.2), arrows and label #f7525f; the label 10 dp under the box; the numbers with U+2212 |
| Price axis | a band rgba(41, 98, 255, 0.25) between the two prices and a #2962ff label on each; blue for a downward measure too |
| Time axis | the same between the two bars |

The press that removes a frozen measure does what a press there does otherwise: it selects a drawing, or starts a pan (P). A measure isn't a drawing: it can't be selected, has no toolbar and no handles, isn't in `DrawingEvents` and isn't written. A symbol, interval or type change removes it. The button's tooltip is "Measure" with the key `⇧` and the hint "+ Click on the chart".

- [ ] **Step 1: Write the failing tests:** chart: `TestMeasureFromTheButton` (arm, two presses: the scene has the box, both arrows and a three-line label in the upward colours; `ToolDone` after the second; `Measuring` still true); `TestShiftPressStartsAMeasure` (no tool armed, `⇧` + press: that press is the first corner); `TestTheNextPressRemovesIt` (and the same press selects the drawing under it); `TestADownwardMeasureIsRed` (the fill, the arrows and the label's fill; the label under the box; the axis labels still #2962ff); `TestMeasureLabelWidth` (a box 300 dp wide: the label is 300; a box 60 dp wide: the widest line plus 18); `TestMeasureIgnoresTheMagnet`; `TestMeasureMarksTheAxes`; `TestEscWhileMeasuring` (armed: disarms; after one press: the box goes); `TestMeasureIsNotAnEvent` (no `DrawCreated`); `TestMeasureGoesWithTheSymbol`. Shell: `TestUseToolArmsMeasure` (`useTool("tool:measure")` arms it; after the second press no tool is armed; nothing is written and the undo stack is empty); `TestMeasureIsShown` (`toolShown` is true once the tool is registered).
- [ ] **Step 2: Run** `go test ./internal/desktop/chart/ ./internal/desktop/shell/ -run 'Measure|ShiftPress|TheNextPress'`. Expected: FAIL.
- [ ] **Step 3: Implement.**
- [ ] **Step 4: Run** both packages. Expected: PASS.
- [ ] **Step 5: Commit** `git commit -m "Measure: a ruler from the button or a Shift click that goes at the next click"`

---

### Task D43: Zoom in and Zoom out

**Files:**
- Create: `internal/desktop/chart/zoombox.go`, `zoombox_test.go`, `internal/desktop/shell/zoom.go`, `zoom_test.go`
- Modify: `internal/desktop/chart/draw_input.go`, `chart.go` (`ViewState`, `View`, `SetView`), `internal/desktop/drawings/tool_boxes.go` (the registered `tool:zoomin` and `tool:zoomout`), `internal/desktop/shell/undo.go` (`viewChange`)

**Interfaces:**
- Consumes: `scale.View.SetLogicalRange`, `Chart.SetAutoScale`, `Chart.manual`, `Shell.pushUndo`, `Shell.toolActions` (Task D16): `tool:zoomout` is shown while the list of views isn't empty, and its use is `zoomOut`.
- Produces:

```go
// package chart
// ViewState is what the chart shows: the bars across and the prices up, and how the price scale is set.
type ViewState struct {
	From, To float64     // logical bars at the plot's left and right edges
	Auto     bool
	Prices   scale.Range // while Auto is off
	Mode     scale.Mode
	Inverted bool
}
func (c *Chart) View() ViewState
func (c *Chart) SetView(v ViewState)
// DrawZoomed is the DrawAct of a finished zoom box: the event's Before and After are the views.
// DrawingEvent gains Before, After ViewState.

// package shell
type viewChange struct{ Before, After chart.ViewState }
func (s *Shell) zoomOut() bool
```

Measured (24.7):

| Part | Measure |
|---|---|
| Armed | the button is `Active`; Esc disarms. TradingView's pointer is `zoom-in`; Gio has no such cursor, so the crosshair stays (a difference that stays) |
| Box | after the first press: a fill rgba(41, 98, 255, 0.3) with a 1 px line rgba(41, 98, 255, 0.8); its sides on bars' middles, its top and bottom where the pointer is. The same in both themes |
| Second press | the bars across and the prices up become the box's, with auto-scale off; the cursor's button is active again |
| Zoom out | a button under Zoom in while there is a zoom to step back from; a click restores the view before the zoom, and the button goes when none is left |
| Undo | the header's Undo reads "Undo zoom"; `⌘Z` restores the view and takes one step off Zoom out; `⌘Y` zooms again |

The shell keeps the views before each zoom in a list. `DrawZoomed` pushes the event's `Before` on it and an undo entry labelled `zoom` with the `viewChange`. Zoom out pops the list and sets that view, and is itself an undo entry (`zoom out`) (P). Undoing a zoom entry sets `Before` and pops the list; redoing sets `After` and pushes. A symbol or interval change empties the list, since those views belong to other bars, and drops the zoom entries from the undo stack. Zoom in starts only in the price pane (overview, decision 17).

- [ ] **Step 1: Write the failing tests:** chart: `TestZoomBox` (after one press the layer has the fill and the 1 px outline from the pressed bar's middle to the pointer's bar's middle); `TestZoomToTheBox` (the second press: `View()` has the box's bars as `From` and `To`, `Auto` false and `Prices` the box's top and bottom; one `DrawZoomed` with `Before` the old view; then `ToolDone`); `TestATinyZoomBox` (one bar wide and 1 dp high: the view is within the chart's limits and `SetView(Before)` restores the old one exactly); `TestViewRoundTrips` (`SetView(View())` changes nothing, in auto and in manual, in log and inverted); `TestEscDropsTheZoomBox`; `TestZoomStartsInThePricePaneOnly`. Shell: `TestZoomInThenOut` (`toolShown("tool:zoomout")` becomes true; `useTool` restores the view; it is false again); `TestTwoZoomsTwoStepsBack`; `TestUndoZoom` (the Undo button's tooltip is `Undo zoom`; `⌘Z` restores and Zoom out is no longer shown; `⌘Y` zooms again and it is); `TestZoomWritesNothing` (no `State.Update`); `TestASymbolChangeForgetsTheZooms`.
- [ ] **Step 2: Run** `go test ./internal/desktop/chart/ ./internal/desktop/shell/ -run 'Zoom|ViewRoundTrips'`. Expected: FAIL.
- [ ] **Step 3: Implement.**
- [ ] **Step 4: Run** both packages. Expected: PASS.
- [ ] **Step 5: Commit** `git commit -m "Zoom in to a box, and step back with Zoom out or undo"`

---

### Task D44: Exit checks, golden images and the comparison

**Files:**
- Create: `internal/desktop/shell/exit_boxes_test.go`, `internal/desktop/chart/golden_cases_boxes_test.go`, and the images

- [ ] **Step 1: Write the exit tests:** `TestExitRectangle` (2 presses, 8 handles of which 4 square, "drawn"); `TestExitPriceRange` and `TestExitDateRange` (2 presses, 2 handles, "skipped"); `TestExitDateAndPriceRange` (2, 2, "drawn"); `TestExitMeasure` (place: two presses show it; dismiss: the third press removes it, and nothing was saved); `TestExitZoom` (place: the view changes; dismiss: Zoom out restores it). Add the four saved tools to `TestDrawingsOpBuildBudget`'s mix.
- [ ] **Step 2: Run** `go test ./internal/desktop/shell/ -run Exit`. Expected: PASS.
- [ ] **Step 3: Golden images,** both themes at 1× and 2×: `draw-rect-selected` (eight handles); `draw-ranges` (the three ranges side by side, upward); `draw-range-down`; `draw-measure-up`, `draw-measure-down` (with the axis bands); `draw-zoom-box`; and, when PR 3 has merged, the shell's `drawbar-zoomed` (the Zoom out button in the column). Take them from `golden-diff`, look, commit.
- [ ] **Step 4: Compare:** the Rectangle and the three ranges with the widget, Measure and Zoom in with tradingview.com not signed in, both themes: boxes, arrows, heads and labels by number against 24.6, 24.7 and 25.4. List what differs; the zoom pointer is one.
- [ ] **Step 5: Commit** `git commit -m "Exit checks and golden images for the box tools, Measure and Zoom"`

---

### Task D44a: The README

**Files:**
- Modify: `README.md` ("Desktop app (preview)")

- [ ] **Step 1: Write.** The built tools gain Rectangle and the three ranges with what each label's numbers are; Measure (the ruler button or `⇧` + click, gone at the next click, never saved); Zoom in and Zoom out.
- [ ] **Step 2: Check** in the app.
- [ ] **Step 3: Commit** `git commit -m "README: rectangles, ranges, the ruler and box zoom"`

## Self-review notes

- **Design table rows covered:** Price range, Date range, Date and price range, Rectangle; "Measure, Zoom in and Zoom out are not saved; their check is place and dismiss".
- **Measurements used:** 25.4's four rows; 24.6 and 24.7 whole. Not built (overview, decision 13): a range's Extend, Stats select, Label and Label background rows, the Date and price range's Border.
- **Checked in the code:** the browser's `measure` case draws a box and one label and its `hitTest` takes `rect`, `fib`, `measure`, `long` and `short` by their box, so a `measure` the app saves is selectable there; `scale.View` has `SetLogicalRange` and `Logical`; the chart has `SetAutoScale`, `AutoScale` and a private manual range that `ViewState.Prices` exposes; `pointer.Cursor` in Gio v0.10.3 has no zoom cursor.
- **Open until PR 0:** the time line's forms, the volume line without volume, a downward saved range's look.
