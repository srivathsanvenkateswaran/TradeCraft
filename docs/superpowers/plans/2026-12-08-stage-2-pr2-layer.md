# Stage 2, PR 2: The Drawing Layer Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Put drawings on the chart. A saved Trendline shows where it was drawn; `⌥T` arms the tool, two clicks place one, a click selects it, a drag moves it or one of its ends, `⌫` removes it, `⌘Z` and `⌘Y` undo and redo, and every one of those is one write of `state.json`.

**Architecture:** The chart package implements `drawings.Space` from its frame, draws a `drawings.Scene` (lines with dashes and round ends, fills, labels, dots), and records the whole layer once per change, as it records its body. It owns the pointer while a tool is armed or a drawing is under it, and reports what happened as `DrawingEvents`. The shell decodes the shown symbol's drawings into the chart on every sync, turns each event into one `State.Update` through `editDrawings`, and keeps the undo stack. Trendline is built here as the first tool, so that everything can be tested end to end; the other sixteen plug into the same code.

**Tech Stack:** Go 1.27.1, `gioui.org v0.10.3`, the kit, `internal/desktop/drawings` (PR 1).

**Spec:** measurements 25.1 (placing, selecting, editing), 25.3 (handles and axis feedback), 25.4 (Trendline), 2 (the header's Undo and Redo, rows 9 and 10), 12 (keys); desktop design "Rendering and text" (dashes, pixel snapping), "Testing"; drawing-tools spec section 2 ("Undo in TradeCraft"). Overview: `2026-12-08-stage-2-overview.md`.

## Global Constraints

The overview's apply. For this PR:

- Branch `app/stage-2-2-layer`, cut from `app/stage-2-1-model`.
- The chart's 1a and 1b golden images must not change: a chart without drawings builds the same ops as before.
- The drawing layer is clipped to the price pane's rectangle (`frame.plot`), and no path in it is larger than that rectangle.
- The layer is recorded in its own `op.Ops` and replayed while its key is unchanged. A frame in which only the pointer moved over empty chart rebuilds nothing.
- The chart writes nothing and knows nothing of the state: it gets decoded drawings and gives back events.
- Positions in `DrawingEvent` and in the chart's new methods are device pixels at the chart's origin, as `LegendHover`'s are.

## Review Focus

- **A line that leaves the screen by a long way** (overview, 2). Task D11 `TestAFarLineIsClippedToThePane`.
- **No bars** (overview, 4). Task D10 `TestNoBarsNoSpace`, Task D13 `TestAClickWithoutBarsPlacesNothing`.
- **The other window edits the same symbol** (overview, 3). Task D16 `TestARemoteEditKeepsTheSelection`, `TestUndoOfAMoveOfADrawingRemovedElsewhere` (it replaced Task D17's `TestUndoOfAVanishedDrawingIsDropped`).
- **Changing symbol in the middle of a placement** (overview, 5). Task D16 `TestSwitchingSymbolDropsTheDrawingInProgress`.
- **A press that is both a pan and a selection.** A press on a drawing that isn't dragged further than the click slop selects and doesn't move it by a pixel; a press on empty chart with a drawing selected deselects and pans. Task D14 `TestAClickOnADrawingDoesntMoveIt`.

---

### Task D10: The chart as a `Space`

**Files:**
- Create: `internal/desktop/chart/space.go`, `internal/desktop/chart/space_test.go`
- Modify: `internal/desktop/chart/chart.go` (a `draw drawLayer` field, whose type Task D11 fills)

**Interfaces:**
- Consumes: `drawings.Space`, `drawings.Axis`; `frame.view` (`scale.View.X`, `FloatIndex`), `frame.ps` (`scale.PriceScale.Y`, `Price`), `frame.plotW`, `frame.plotH`, `frame.minMove`, `Chart.disp.bars`, `Chart.tf`, `Chart.dataVer`.
- Produces: `func (c *Chart) space(f *frame) (drawings.Space, bool)`: false while `Chart.ready()` is false or the frame has no price scale.

`Axis.Times` is the times of the bars on screen (`disp.bars[i].Time`, UTC, without `Data.Shift`), kept in a slice that is filled again when `dataVer` changes. `Axis.Step` is the last two bars' distance, or the timeframe's seconds with fewer than two: the step before the first bar, and past the last when there is no `Axis.Future`. `Axis.Frame` is the timeframe's seconds (`Chart.tf.Seconds`), the step past `Axis.Future`'s end. The last two bars can be a weekend or a holiday apart, and by that step a time past the bars to come would land left of them; by the timeframe's it lands right of them, and `Axis.Index` never goes backwards (PR 1, `TestIndexPastTheBarsToComeGoesOn`). `X(t)` is `view.X(index)`; `Time(x)` is the axis's time at `view.FloatIndex(x) + 0.5`, `X`'s inverse: `FloatIndex` is Lightweight Charts' `coordinateToFloatIndex`, which gives i − 0.5 at bar i's middle (PR 1's `TestLinearIsTheChartsScales`). `Y` and `Price` are the price scale's, so log, percent, indexed and inverted scales need nothing more. `Visible` is `frame.lo` and `frame.hi`, the bars the price scale fits. `Bar(i)` is `disp.bars[i]`, whatever the chart type made of the raw bars (overview, decision 3). `CloseOnly` is true for Line, Line with markers, Step line, Area, Baseline and Columns, the types that draw only the close: the magnet then snaps to the close (measurements 25.1 measured Line; the others follow the same rule, (P)). `PriceText` is a price as the price axis writes one in its regular mode, with the frame's decimals (`scale.Conv{}.PriceLabel`), whatever mode the scale is in; `VolumeText` is the legend's volume format (`studyLabel` with the volume flag). A drawing's numbers so read as the chart's do.

- [ ] **Step 1: Write the failing tests,** driving the chart as `input_test.go` does (`testChart`, `layoutFrame`): `TestSpaceMatchesTheBars` (for ten bars in view, `X(bar's time)` is the bar's middle, `view.X(i)`, and `Time` of that x is the bar's time); `TestSpaceBetweenAndPastBars` (half way between two bars' times is half way between their middles; two steps past the last bar is two spacings right of it); `TestSpaceIgnoresTheTimeZone` (the same series with `Data.Shift` 0 and 19800: `X` of a UTC time is the same, since only the axis's labels move); `TestSpaceInEveryMode` (regular, log, percent, indexed to 100, inverted: `Y(Price(y))` is `y` within 0.01 dp for five heights, and a price above another is above it on screen unless inverted); `TestSpaceOnRenko` and `TestSpaceOnHeikinAshi` (`Axis.Times` are the bricks' times and `Bar(i)` is the brick; Heikin Ashi has the raw bars' times and its own prices); `TestAFuturePointLandsOnItsBar` (a time two steps past the last bar; after two `AppendBar` calls with the next two times, its `X` is the second new bar's middle); `TestNoBarsNoSpace` (before `SetSeries`, with an empty series, and with a Renko that made no bricks: `space` is false); `TestSpaceFollowsLiveBars` (`UpdateLastBar` then `AppendBar`: the times slice is the new bars' in the next frame).
- [ ] **Step 2: Run** `go test ./internal/desktop/chart/ -run 'Space|FuturePoint|NoBars'`. Expected: FAIL.
- [ ] **Step 3: Implement.**
- [ ] **Step 4: Run** the package. Expected: PASS, and the golden list test unchanged.
- [ ] **Step 5: Commit** `git commit -m "Chart: map a drawing's times and prices to the pane"`

---

### Task D11: Drawing a scene, and the layer that keeps it

**Files:**
- Create: `internal/desktop/chart/render_scene.go`, `drawlayer.go`, `render_scene_test.go`, `drawlayer_test.go`
- Modify: `internal/desktop/chart/draw.go` (`Layout` adds the layer between `addBody` and `drawOverlay`), `internal/desktop/chart/dash/dash.go` (two presets)

**Interfaces:**
- Consumes: `drawings.Scene`, `Build`, `HandlesOf`, `Bounds`, `Drawing.Hidden`; `Chart.space`; `Chart.bodyKey`; `dash.Pattern`; `Chart.label` and `Chart.measure` for text.
- Produces:

```go
// SetDrawings gives the chart the symbol's drawings, in the order they are saved: later ones are on top.
// ver changes whenever they do. The chart keeps the slice and doesn't change it.
func (c *Chart) SetDrawings(ds []drawings.Drawing, ver uint64)
// DrawingBuilds is how often Layout built the layer's operations, for tests.
func (c *Chart) DrawingBuilds() int
// Override has the chart draw d in place of the saved drawing with its id, or as one more drawing when none
// has it, until ClearOverride. The chart uses it itself for a drag in progress and for a drawing it has just
// placed; the shell uses it for changes that aren't written yet (the dialog, a slider, the text box).
func (c *Chart) Override(d drawings.Drawing)
func (c *Chart) ClearOverride()

// package dash
func Dashed(w float64) Pattern // {5w, 6w}: measurements 25.4, a channel's middle line (5, 6 at 1 px) and Fib's diagonal (10, 12 at 2 px)
func Dotted(w float64) Pattern // {w, 3w}: measured, section 30.2 (a dotted Trendline at widths 1 to 4); dashed is {5w, 6w} at every width too
```

Drawing rules:

- **Lines.** A line of width `w` dp is `max(1, round(w · ratio))` device px wide, drawn as a quad along it plus a half disc at each end ("round ends", 25.4), all in one path per colour and width, with no overlap inside a path (the design: Gio's fill rule isn't documented). A horizontal or vertical line is moved onto the pixel grid like the chart's own lines. A dashed or dotted line is its pattern's quads with butt ends. `Line.Pattern`, when set, is on and off in dp, and Build has brought `Line.Phase` within its period. For `Dashed` and `Dotted` the chart brings `Line.Phase` (times the ratio) within its pattern's period in float64 before it becomes a float32: a ray from a point far off the pane has a phase of millions of dp (PR 1 review, Minor 9). `Line.Head` adds two strokes of that length at `B`, each 45° off the line.
- **Fills.** `paint.FillShape` of the polygon, in the order the scene lists them, before the scene's lines.
- **Labels.** The text is shaped with `Chart.label` at `Label.Size` sp; each line is centred in the label when it has a box; the box is as wide as the widest line plus `2 · PadX`, at least `MinWidth`, and as high as the lines at `LineGap` plus `2 · PadY`, with corners of `Radius`. With `Angle`, the label is drawn under an `op.Affine` rotation about `At`. `Label.Rect` gets the box's four corners.
- **Order inside the layer:** each drawing in list order: fills, lines, dots, labels. Then the handles of the hovered and the selected drawing (Task D14).
- **What isn't built:** a drawing with `Hidden()`, every drawing while the mode says hide all (Task D13's `DrawMode`), and one whose `Bounds` don't touch the pane.

The layer's key is the body's key (`bodyKey`: data, view, size, theme, scale mode and the rest), `ver`, the selected and the hovered drawing's ids, the hovered handle, the preview's and the drag's sequence numbers, and the mode's hide flag. While the key is unchanged, `Layout` adds the recorded call and builds nothing. Scenes and handle slices are kept per drawing and reused, so building allocates only when a scene grows.

- [ ] **Step 1: Write the failing tests:** `TestALineIsItsWidthInPixels` (a 2 dp line at 1× covers 2 px across and at 2× 4, read from a rendered image through `goldentest.Render`; in the plain test run, from the ops' paths' bounds); `TestRoundEnds` (the path's bounds reach `w/2` past each end); `TestDashedAndDotted` (a 100 dp line at width 1: 9 dashes of 5 for `Dashed`, 25 dots for `Dotted`); `TestAFarLineIsClippedToThePane` (a scene line from −1e6 to 1e6: every path's bounds are inside `frame.plot`); `TestFillThenLines`; `TestLabelBox` (two lines, `PadX` 9, `MinWidth` 100: the box is `max(100, widest + 18)` wide; `Label.Rect` is that box); `TestARotatedLabelKeepsItsAnchor`; `TestSetDrawingsDraws` (with a test behaviour registered: one drawing, one build, its line's quad in the ops); `TestPointerFramesReplayTheLayer` (200 drawings; ten frames with only `SetHover` over empty chart: `DrawingBuilds` stays 1); `TestPanningRebuildsTheLayer` (one build per pan step, not more); `TestALiveBarRebuildsTheLayerOnce` (`UpdateLastBar` then a frame: one more build); `TestOverrideReplacesTheSavedDrawing` (the layer draws the override's line and not the saved one's, and after `ClearOverride` the saved one again); `TestAnOverrideWithoutASavedDrawingIsDrawn`; `TestHiddenDrawingsArentBuilt`; `TestOffScreenDrawingsArentBuilt` (a drawing whose bars are 5,000 left of the view adds no ops); `TestNoDrawingsNoOps` (the ops of a chart without drawings equal those of the commit before, byte for byte in length, and 1a's goldens are untouched).
- [ ] **Step 2: Run** `go test ./internal/desktop/chart/ -run 'Line|RoundEnds|Dashed|FarLine|Fill|Label|Rotated|SetDrawings|PointerFrames|Panning|LiveBar|Hidden|OffScreen|NoDrawings'`. Expected: FAIL.
- [ ] **Step 3: Implement.**
- [ ] **Step 4: Run** `go test ./internal/desktop/chart/...` and `GOOS=js GOARCH=wasm go build ./internal/desktop/...`. Expected: PASS.
- [ ] **Step 5: Commit** `git commit -m "Chart: draw drawings' scenes in a layer that is recorded once per change"`

---

### Task D12: Trendline

**Files:**
- Create: `internal/desktop/drawings/tool_lines.go`, `tool_lines_test.go`
- Modify: `internal/state/testdata/drawings-v2.json` (the `trend` entry is what the app writes), `internal/desktop/drawings/behaviour_test.go` (the test-only `trend` goes)

**Interfaces:**
- Consumes: `Register`, `Behaviour`, `Scene`, `ClipSegment`, `Control`, `Tab`, `Row`.
- Produces: the registered behaviour of `trend`, and for PR 4 the helper `lineBehaviour(back, forth bool) Behaviour`, which Trendline calls with false, false.

Measured (25.4): a segment between the two points, #2962ff, 2 px, solid, round ends; two round handles; axis feedback as 25.3 (a mark on each point's price and time, none of which stays). Its toolbar (25.2): Line tool colors, Line tool text colors, Line tool width, Style. Its dialog: **Style**: a line row (colour and width) and a style select (Line, Dashed line, Dotted line); **Text**: colour, size 14, the text; **Coordinates**: #1 and #2, each a price and a bar number. The rows Extend, Middle point, Price labels and Stats aren't built (overview, decision 13).

What the app writes for a new one: `{"id": …, "type": "trend", "points": [{time, price}, {time, price}], "color": "#2962ff"}`.

- [ ] **Step 1: Write the failing tests:** `TestTrendDefaults`; `TestTrendScene` (in a `Linear` space: one body line from the first point's place to the second's, width 2, colour of `Style().Line`; with `style.dash` `dashed`, `Dash` is `Dashed`); `TestTrendHandles` (two round ones on the points, shape `ShapeDefault`); `TestTrendMarks` (four: two prices, two times, none with `Stay`); `TestTrendOffTheLeftEdgeIsClipped`; `TestTrendToolbarAndSettings` (the four controls in order with TradingView's names; the three tabs and their rows' keys: `color`, `style.width`, `style.dash`, `style.textColor`, `style.fontSize`, `text`, points 0 and 1); `TestTrendFixtureIsWhatTheAppWrites` (placing at the fixture's two points and `Finish` with the fixture's id gives the fixture's drawing, by `state.SameJSON`).
- [ ] **Step 2: Run** `go test ./internal/desktop/drawings/ -run Trend`. Expected: FAIL.
- [ ] **Step 3: Implement.**
- [ ] **Step 4: Run** `go test ./internal/desktop/drawings/ ./internal/state/` and `node --test web/test/drawings.test.mjs` (the fixture changed). Expected: PASS.
- [ ] **Step 5: Commit** `git commit -m "Add the Trendline tool"`

---

### Task D13: Arming a tool and placing a drawing

**Files:**
- Create: `internal/desktop/chart/draw_input.go`, `draw_input_test.go`
- Modify: `internal/desktop/chart/input.go` (`handleInput`'s press, drag and release ask the layer first; `addInput`'s cursor)

**Interfaces:**
- Consumes: `drawings.Start`, `Placing`, `Magnet`, `Mods`; `Chart.space`; `Chart.inPlot`; `clickSlop`.
- Produces:

```go
// DrawMode is what the toolbar's toggles say.
type DrawMode struct {
	Magnet  drawings.Magnet
	Keep    bool // Keep drawing: the tool stays armed after a drawing
	LockAll bool
	HideAll bool
	Touch   bool // a wider tolerance, and handles only on the selected drawing (PR 11)
}
func (c *Chart) SetDrawMode(m DrawMode)

// NewID makes the id of a new drawing. The shell sets it; without it the chart places nothing.
// (a field of Chart) NewID func() string

func (c *Chart) ArmTool(id string) bool // "" disarms. False for a tool that isn't built
func (c *Chart) Tool() string
// CancelDrawing is Esc: it drops the drawing in progress and disarms, else disarms, else deselects. It says whether it did anything.
func (c *Chart) CancelDrawing() bool
// PlaceAt places a one-click tool at a pane position at once, without arming it: ⌥H and its kin (Task D31).
func (c *Chart) PlaceAt(id string, at f32.Point) bool

type DrawAct uint8
const (
	DrawCreated  DrawAct = iota // Drawing is the new one
	DrawChanged                 // Drawing is it after a drag; Label says "move" or "change"
	DrawSelected                // ID, or "" when nothing is selected any more
	DrawErased                  // ID: the Eraser's click (Task D23)
	DrawMenu                    // a right click on drawing ID at At (Task D38)
	DrawText                    // the text of drawing ID is to be typed, in the box Rect (Task D54)
	ToolDone                    // the tool disarmed itself; the toolbar shows the cursor again
)
type DrawingEvent struct {
	Act     DrawAct
	ID      string
	Drawing state.Drawing
	Label   string
	At      image.Point
	Rect    image.Rectangle
}
// DrawingEvents is what happened since the last call, in order.
func (c *Chart) DrawingEvents() []DrawingEvent
```

Behaviour, all measured (25.1 and section 7 answer 6):

- **A point is set by a press** of the primary button in the price pane, not by a release. With a tool armed, a press and drag sets the first point at the press and shows the preview during the drag; the chart doesn't pan; the tool then waits for the next press. The wheel and the pinch still zoom, and the tool stays armed.
- **Preview.** After the first point the drawing is drawn to the pointer as it will be, in every frame the pointer moves, with a handle on the points already set.
- **After the last point** the chart emits `DrawCreated` with the drawing `Placing.Finish(space, NewID())` gives (it is false before the last click), selects the drawing, and, unless `Keep`, disarms and emits `ToolDone`. It goes on drawing the new drawing from its own copy until `SetDrawings` brings one with that id, so that there is no frame without it.
- **Shift and the magnet** come from the pointer event's modifiers: `Mods.Shift` from `key.ModShift`, `Mods.Flip` from `key.ModShortcut` (`⌘` on a Mac, Ctrl elsewhere).
- **A press in an indicator's pane or on an axis** with a tool armed places nothing; the axes keep their own drags. (Measured, section 30.7: TradingView draws in the indicator's pane; Task D68b in PR 10 changes this rule and its test.)
- **Without a space** (no bars) a press places nothing and the tool stays armed.
- **The pointer** over the pane is the crosshair while a tool is armed, as it is without one.

- [ ] **Step 1: Write the failing tests:** `TestArmAndPlaceATrendline` (arm, press at two places: one `DrawCreated` whose drawing has those bars' times and the pointer's prices, then `ToolDone`; `Tool()` is `""`; the drawing is selected); `TestKeepStaysArmed` (no `ToolDone`, `Tool()` is still `trend`, and a third and fourth press make a second drawing); `TestPressAndDragSetsOnePoint` (press, drag 100 px, release: no event, the view didn't pan, the preview ends at the pointer; the next press finishes it); `TestTheWheelZoomsWhileArmed`; `TestEscDropsTheDrawingInProgress` (`CancelDrawing` after one point: no drawing, disarmed, `ToolDone`); `TestEscDisarms`; `TestEscDeselects`; `TestShiftGivesAFlatLine` (second press at 15° with Shift: both points have the same price, to the bit); `TestTheMagnetSnapsANewPoint` (strong: the press 30 dp over a bar's high gives the high); `TestCommandFlipsTheMagnet`; `TestAClickWithoutBarsPlacesNothing`; `TestAPressInAnIndicatorPanePlacesNothing`; `TestTheNewDrawingShowsBeforeTheStateHasIt` (the frame after the last press draws it though `SetDrawings` wasn't called); `TestArmAnUnbuiltTool` (false, nothing armed); `TestPlaceAtNeedsANewID`.
- [ ] **Step 2: Run** `go test ./internal/desktop/chart/ -run 'Arm|Keep|PressAndDrag|WheelZooms|Esc|Shift|Magnet|Command|WithoutBars|IndicatorPane|NewDrawing|PlaceAt'`. Expected: FAIL.
- [ ] **Step 3: Implement.**
- [ ] **Step 4: Run** the package: 1b's input tests (pan, wheel, pick a bar, axis drags) still pass. Expected: PASS.
- [ ] **Step 5: Commit** `git commit -m "Chart: arm a drawing tool and place a drawing with presses, as TradingView does"`

---

### Task D14: Selecting, hovering, handles and dragging

**Files:**
- Modify: `internal/desktop/chart/draw_input.go`, `drawlayer.go`, `render_scene.go`, `input.go`
- Create: `internal/desktop/chart/draw_select_test.go`

**Interfaces:**
- Consumes: `drawings.Hit`, `HitHandle`, `HandlesOf`, `Move`, `DragHandle`, `Tolerance`, the handle constants of Task D6, `Drawing.Locked`.
- Produces:

```go
func (c *Chart) Select(id string) bool // "" deselects; false when the chart has no such drawing
func (c *Chart) Selected() (id string, ok bool)
// DrawingBox is the box around a drawing on screen, for what hangs from it.
func (c *Chart) DrawingBox(id string) (image.Rectangle, bool)
```

Behaviour (25.1, 25.3):

- **Hover.** The pointer on a drawing's body or handle, with no tool armed, shows that drawing's handles at the hover size: radius 5.5 dp (square 11 × 11) with a 1 dp line. The pointer's shape is `pointer` over a body, `default` over a round handle, and the handle's own (`ns-resize`) over a square one. Topmost wins: the list's last drawing first.
- **Selected.** Handles with radius 5.25 dp (square 10.5 × 10.5, corners 3), filled with the pane's colour, with a 1.5 dp line in #1e53e5. The handle under the pointer has a ring around it: #1e53e5 at 0.2 opacity, 3 dp, radius 7.5 (square: 15 × 15, corners 4.5). A press on a body selects; a press on empty chart deselects and pans as ever. `DrawSelected` is emitted on each change.
- **Dragging a body** moves the drawing once the pointer is further than `clickSlop` from the press: `drawings.Move` from the press's position, redrawn each frame from the chart's own copy. The release emits one `DrawChanged` with `Label` "move", and none when the drawing ended where it began. The chart doesn't pan meanwhile.
- **Dragging a handle** of the selected drawing calls `drawings.DragHandle` with the mode's magnet and the event's modifiers; the release emits one `DrawChanged` with `Label` "change".
- **Locked** (the drawing's own `locked`, or `LockAll`): a press selects it, no handles are drawn, and a drag on its body pans the chart.
- **Cancel** (the pointer is taken away, or Esc during a drag): the drawing is back where it was and nothing is emitted.

- [ ] **Step 1: Write the failing tests:** `TestHoverShowsHandles` (the pointer 3 dp from the line: two rings of radius 5.5 in the layer; 20 dp away: none); `TestHoverCursor` (`pointer` on the body, `default` on a handle, the crosshair elsewhere, read from the router's cursor); `TestAClickSelects` (`DrawSelected` with the id; handles at 5.25 with a 1.5 dp line in #1e53e5 on the pane's colour); `TestAClickOnADrawingDoesntMoveIt` (press and release 3 px apart: selected, no `DrawChanged`, points unchanged, the view not panned); `TestAClickOnEmptyChartDeselects`; `TestTheTopDrawingIsHit` (two crossing lines: the later one); `TestDraggingABodyMovesByWholeBars` (a drag of 2.4 bar spacings and 30 dp: one `DrawChanged` "move" at the release whose points are 2 bars and 30 dp of price on); `TestADragWritesOnce` (20 drag steps: one event, at the release); `TestDraggingAHandleMovesOnePoint` (`Label` "change"; the other point is where it was); `TestHandleDragUsesTheMagnetAndShift`; `TestTheHandleUnderThePointerHasARing`; `TestALockedDrawingPans` (the view pans, the drawing stays, no handles, it is selected); `TestLockAllLocksEveryDrawing`; `TestCancelPutsTheDrawingBack`; `TestSelectByID` and `TestDrawingBox`.
- [ ] **Step 2: Run** `go test ./internal/desktop/chart/ -run 'Hover|Click|TopDrawing|Dragging|ADragWrites|HandleDrag|Ring|Locked|LockAll|Cancel|SelectByID|DrawingBox'`. Expected: FAIL.
- [ ] **Step 3: Implement.** The hit test for a pointer move reads the scenes the layer has built already; it builds none.
- [ ] **Step 4: Run** the package. Expected: PASS.
- [ ] **Step 5: Commit** `git commit -m "Chart: select, hover and drag drawings and their handles"`

---

### Task D15: Axis feedback

**Files:**
- Create: `internal/desktop/chart/draw_axis.go`, `draw_axis_test.go`
- Modify: `internal/desktop/chart/overlay.go` (`drawOverlay` draws the marks inside the axes' clips, before the last price's and the crosshair's labels)

**Interfaces:**
- Consumes: `Scene.Marks`; `Chart.priceTag`'s and `timeTag`'s text helpers; the time axis's label format for the crosshair.
- Produces: nothing to call.

Measured (25.3, and 24.6 for the chart page's widths):

| Part | Measure |
|---|---|
| Price label | #2962ff, from 1 dp inside the axis's left edge to 5 dp before its right edge, 17 dp high, centred on the price, right corners of radius 2, white 12 sp text 9 dp in |
| Price band | rgba(41, 98, 255, 0.25) across the axis from the lowest to the highest of the drawing's price marks |
| Time label | #2962ff, 24 dp high from the axis's top, bottom corners of radius 2, the text with 9 dp on each side, centred on the bar; the text is the crosshair's time label's ("Fri 18 Sep '26") |
| Time band | the same colour between the first and the last of the drawing's time marks |
| When | for the selected drawing, and for a drawing in progress (the set points and the pointer). Nothing for a drawing that isn't selected, except a mark with `Stay`, which is drawn in the mark's colour with white or black text by `contrast`, and stays in that colour when its drawing is selected (P) |

A label is drawn only when its price or bar is inside the pane. The crosshair's labels are drawn after these and cover them.

- [ ] **Step 1: Write the failing tests:** `TestSelectedDrawingMarksTheAxes` (a selected Trendline: two price labels at the points' prices with the measured box, two time labels, a band on each axis between them, all in #2962ff and its 0.25 band); `TestNothingOnTheAxesUnselected`; `TestAStayingMarkShowsUnselected` (a test behaviour with one `Stay` price mark in red: its label is red and the others absent); `TestThePreviewMarksTheAxes` (one point set: labels for it and for the pointer); `TestAMarkOutsideThePaneHasNoLabel` (and the band is cut at the pane's edge); `TestAxisTextIsTheScalesFormat` (a price in percent mode reads as the axis's own labels do; a time on a 1h chart has the hour).
- [ ] **Step 2: Run** `go test ./internal/desktop/chart/ -run 'Marks|OnTheAxes|Staying|Preview|OutsideThePane|AxisText'`. Expected: FAIL.
- [ ] **Step 3: Implement.**
- [ ] **Step 4: Run** the package. Expected: PASS.
- [ ] **Step 5: Commit** `git commit -m "Chart: show a selected drawing's prices and bars on the axes"`

---

### Task D16: The shell: state to chart, events to one update

**Files:**
- Create: `internal/desktop/shell/drawings.go`, `drawkeys.go`, `drawings_test.go`, `drawkeys_test.go`
- Modify: `internal/desktop/shell/view.go` (`view`, `viewOf`, `sync`, `viewKey`), `layout.go` (`layoutRegions` calls `drawEvents` after the chart's `Layout`), `keys.go` (`keyFilters` and `key` take the drawing keys), `prefs.go` (`Prefs.Draw`), `shell.go` (`New` sets `chart.NewID`)

**Interfaces:**
- Consumes: `Shell.update`, `Shell.nextUID`, `state.Ordered.Get` and `Set`, `drawings.Decode`, `Catalogue`, `Built`, `Chart.SetDrawings`, `DrawingEvents`, `ArmTool`, `CancelDrawing`, `Selected`.
- Produces:

```go
// view gains:
//   Drawings   []state.Drawing // the shown symbol's, a copy
//   drawingsAs string          // their JSON, to tell a change

// editDrawings changes the shown symbol's drawings with fn in one State.Update, and returns what changed.
// label names the edit for undo ("move"). A fn that changes nothing writes nothing.
func (s *Shell) editDrawings(label string, fn func(list []state.Drawing) []state.Drawing) []drawings.Change

// drawEvents applies the chart's DrawingEvents. It runs once a frame, after the chart's Layout.
func (s *Shell) drawEvents(gtx layout.Context)

func (s *Shell) armTool(id string) // arms it on the chart and remembers it as its group's last tool

// toolShown is whether the column has a button for a tool that isn't in a group (Measure, Zoom in, Zoom out):
// it is built, and its own condition holds. useTool is that button's click: armTool, unless the tool's task
// set another action. A tool's task fills toolActions for what isn't plain arming (Zoom out, Task D43).
func (s *Shell) toolShown(id string) bool
func (s *Shell) useTool(id string)
type toolAction struct{ Shown func() bool; Use func() } // s.toolActions map[string]toolAction
func (s *Shell) removeSelectedDrawing() bool

// Prefs gains Draw, written whole in this task so that later ones only use its fields:
type DrawPrefs struct {
	Cursor     string            // "cross", "dot", "arrow", "hline", "vline": "cursor"
	Magnet     bool              // "magnet"
	MagnetMode string            // "weak" or "strong": "magnetMode"
	LastTool   map[string]string // group name to tool id: "lastTool"
	LockAll    bool              // "lockAll"
	HideAll    bool              // "hideAll"
	HideMode   string            // "drawings", "indicators" or "all": "hideMode"
	HoldTip    *bool             // the values tooltip on a long press, on when nil: "holdTip"
	ToolbarAt  *[2]int           // the selected drawing's toolbar after a drag, dp from the chart's top left: "toolbarAt"
	Colors     []string          // the user's own colours: "colors"
	Extra      map[string]json.RawMessage
}
```

Rules:

- `sync` decodes `view.Drawings` and calls `SetDrawings` only when `drawingsAs` changed, with a counter as `ver`. The other symbols' drawings are never decoded.
- Each event is one edit: `DrawCreated` appends the drawing; `DrawChanged` replaces the drawing with that id; `DrawErased` removes it. `editDrawings` reads the list inside the update, so an edit made elsewhere a moment before isn't lost: only the one drawing is replaced, by id, and one whose id is gone meanwhile is dropped and the selection cleared.
- `⌫` and Delete remove the selected drawing; Esc is `Chart.CancelDrawing`. Neither is read while a text field has the keyboard or a popup is open, as `readKeys` already has it.
- `drawkeys.go` makes the arm keys from the catalogue: for each built tool with a `Key` and no `Instant`, its shortcut arms it (`⌥T` here). They are `key.Filter`s added in `keyFilters`, and they print in tooltips through `toolShortcut(info) kit.Shortcut`.
- A symbol, interval or chart-type change calls `Chart.CancelDrawing` first when a drawing is in progress, and re-arms the tool (overview, decision 18).
- The selection is the chart's; after a sync the shell asks `Selected()` and clears what hangs from a drawing that is gone.

- [ ] **Step 1: Write the failing tests** with `openTestShell` on a state with two trendlines on BTCUSDT and one on ETHUSDT: `TestStartShowsTheStatesDrawings` (the chart got two, decoded); `TestOtherSymbolsDrawingsArentDecoded` (a counting hook in `Decode`'s caller: 2, and a watchlist edit adds 0); `TestSwitchingSymbolShowsItsDrawings`; `TestPlacingWritesOnce` (`⌥T`, two presses: the fake state counts one `Update`, and the state's list has three with the new one last, with `id`, `type`, `points`, `color` only); `TestMovingWritesOnce`; `TestBackspaceRemovesTheSelected` (and Delete); `TestBackspaceInAFieldTypes` (symbol search open: the drawing stays); `TestEscCancels`; `TestEditingOneDrawingLeavesTheOthersBytes` (the state has a `pitchfork` and a trend with unknown keys beside the one that is moved: after the move their JSON is what it was); `TestARemoteEditKeepsTheSelection` (select A; the state is patched with origin "browser" moving A and adding C: A is still selected and drawn at its new place); `TestARemoteRemovalDeselects`; `TestADragOverARemoteEditWins` (the release writes the dragged drawing over the remote change to it, and keeps the remote change to another); `TestSwitchingSymbolDropsTheDrawingInProgress` (one point set, then `setSymbol`: nothing is written to either symbol and the tool is still armed); `TestAnArmKeyComesFromTheCatalogue`; `TestUseToolArmsOrActs` (a tool without an action is armed; one with an action runs it, and `toolShown` follows the action's `Shown`); `TestDrawPrefsRoundTrip` (every field, and an unknown key under `draw` kept).
- [ ] **Step 2: Run** `go test ./internal/desktop/shell/ -run 'Drawings|Placing|Moving|Backspace|EscCancels|Editing|Remote|ADragOver|SwitchingSymbol|ArmKey|DrawPrefs'`. Expected: FAIL.
- [ ] **Step 3: Implement.**
- [ ] **Step 4: Run** `go test ./internal/desktop/shell/... && go test -race ./internal/desktop/shell/... && build/wasm-imports.sh`. Expected: PASS, the script silent.
- [ ] **Step 5: Commit** `git commit -m "Shell: show the state's drawings on the chart and write each edit once"`

---

### Task D17: Undo and redo

**Files:**
- Create: `internal/desktop/shell/undo.go`, `undo_test.go`, `internal/desktop/icons/src/undo.svg`, `redo.svg`
- Modify: `internal/desktop/shell/drawings.go` (`editDrawings` pushes), `keys.go` (`bindings`: `cmdUndo`, `cmdRedo`), `commands.go` (`CmdUndo` and `CmdRedo` reach the stack when no field has the keyboard), `header.go` (two buttons), `internal/desktop/icons/icons_gen.go` (generated)

**Interfaces:**
- Consumes: `drawings.Stack`, `Change`, `Apply`; `kit.FocusSet.Typing` and `Do`; `Host.Toast`.
- Produces:

```go
type undoEntry struct {
	Label   string             // "move trendline"
	Symbol  string
	Changes []drawings.Change  // nil for a view entry
	View    *viewChange        // Task D43 and D67 fill it
}
func (s *Shell) pushUndo(e undoEntry)
func (s *Shell) undo() bool // false with nothing to undo
func (s *Shell) redo() bool
```

Rules:

- **Keys:** `key.ModShortcut` + `Z` undoes and `key.ModShortcut` + `Y` redoes: `⌘Z`, `⌘Y` on a Mac as measured (12, 25.1), `Ctrl + Z`, `Ctrl + Y` elsewhere (P). `⌘⇧Z` isn't bound in the shell. The macOS menu's Undo (`⌘Z`) and Redo (`⇧⌘Z`) send `CmdUndo` and `CmdRedo` as before: with a text field focused they are the field's, otherwise the stack's (overview, decision 11). In the page both bindings are `Web: true`; cancelling the browser's own `⌘Y` is Task D69.
- **An entry** is pushed by `editDrawings` with the changes it returns. Undo applies them back with one `State.Update` on the entry's symbol; redo applies them forth. Neither pushes.
- **An entry for another symbol** than the one on screen is applied there, and a toast says so: `Undid <label> on <ticker>` or `Redid <label> on <ticker>` (decision 12).
- **An entry none of whose changes can be applied** (`Apply`'s `done` is 0) is dropped, and the next one is tried.
- **Labels** (P, until section 27 has TradingView's): `create <name>`, `move <name>`, `change <name>`, `remove <name>`, with the tool's name in lower case, and `remove all drawings`. Section 30.6 read the widget's stack; Task D18b takes its words.
- **The header's buttons:** Undo and Redo, 38 × 38 with a 28 dp icon (measurements 2, rows 9 and 10), after the Indicators button and a 9 dp separator. Disabled, at 0.5 opacity, while there is nothing to undo or redo ("Colours", the disabled top-bar button). Tooltips: `Undo <label>` and `Redo <label>` with the shortcut, as TradingView's `aria-label` reads "Undo invert scale"; plain "Undo" and "Redo" while disabled.
- **The stack isn't saved** and is cleared by nothing but closing the window.

- [ ] **Step 1: Write the failing tests:** `TestUndoTakesBackAPlacement` (place, `⌘Z`: the state's list is as before, one `Update` more; `⌘Y`: the drawing is back with the same id); `TestUndoAMoveAndARemoval`; `TestUndoRestoresAUnknownKey` (remove the trend with unknown keys, undo: its JSON is what it was); `TestRedoIsDroppedByANewEdit`; `TestUndoInATextFieldIsTheFields` (symbol search open with text typed: `⌘Z` changes the field and not the drawings); `TestTheMenusUndoReachesTheStack` (`Do(CmdUndo)` with no field focused); `TestUndoOfAVanishedDrawingIsDropped` (move A here, remove A through a patch from "browser", `⌘Z`: nothing is written, the next entry is tried, no panic; later replaced by `TestUndoOfAMoveOfADrawingRemovedElsewhere`, where undo stops there with a toast); `TestUndoForAnotherSymbol` (edit on BTCUSDT, switch to ETHUSDT, `⌘Z`: BTCUSDT's list changes and a toast names it); `TestTheButtonsFollowTheStack` (both disabled at the start; after an edit Undo is enabled with the tooltip `Undo create trendline`; after `⌘Z` Redo is); `TestAClickOnUndo`; `TestCtrlZOffTheMac` (`Config.GOOS` "windows").
- [ ] **Step 2: Run** `go test ./internal/desktop/shell/ -run 'Undo|Redo|TheButtons|CtrlZ'`. Expected: FAIL.
- [ ] **Step 3: Draw** the two icons in the 28 box (a curved arrow turning back to the left; its mirror), run `go generate ./internal/desktop/icons`, and implement.
- [ ] **Step 4: Run** `go test ./internal/desktop/shell/... ./internal/desktop/icons/... ./cmd/tradecraft-desktop/...`. Expected: PASS; 1b's header goldens change by the two buttons and are redrawn in Task D18.
- [ ] **Step 5: Commit** `git commit -m "Undo and redo for drawing edits, with the header's buttons and the menu's commands"`

---

### Task D18: The exit checks' helper, golden images and the budget

**Files:**
- Create: `internal/desktop/shell/exit_test.go`, `exit_lines_test.go`, `golden_cases_draw_test.go`, `internal/desktop/chart/golden_cases_draw_test.go`, `internal/desktop/chart/draw_perf_test.go`
- Modify: `internal/desktop/kit/kittest/window.go` (`RightClick`, `ClickWith`, `LongPress`), `internal/desktop/shell/golden_cases_test.go` and `internal/desktop/chart/golden_cases_test.go` (the lists become registries), `.github/workflows/desktop.yml` (`perf` job), `cmd/tradecraft-desktop/perf.sh`, `docs/desktop-perf.md`

**Interfaces:**
- Produces:

```go
// package kittest
func (w *Window) RightClick(x, y float32)
func (w *Window) ClickWith(x, y float32, mods key.Modifiers)
func (w *Window) LongPress(x, y float32, d time.Duration)

// package shell (test files)
type toolCase struct {
	ID      string
	Presses []f32.Point // in the chart, dp
	Handles int         // how many are drawn when selected
	Squares int         // how many of them are square
	Drag    [2]f32.Point // a body drag
	Browser string      // "drawn" or "skipped"
}
// checkTool runs the design's exit checks on one tool: place, select, move, handles, style, save, reload, and
// the half of "opens in browser" a Go test can see. The style check needs the selected drawing's toolbar and
// is skipped until hasDrawToolbar is true.
func checkTool(t *testing.T, tc toolCase)
var hasDrawToolbar = false // PR 5 sets it

func addGoldenScenes(names ...string) // from a file's init; TestGoldenScenesHavePoses and the list check see them
// package chart (test files): addGoldenCases(cases ...goldenCase)
```

`checkTool`, check by check: **place** arms the tool and presses, and the state has one drawing of the type; **select** clicks beside it and on it; **move** drags and the points moved by whole bars; **handles** counts the handle outlines in the layer; **style** changes each control of `Behaviour.Toolbar` through the toolbar and reads the key it names from the state; **save** compares the saved drawing with the tool's entry in `drawings-v2.json` apart from id, times and prices; **reload** closes the shell, opens another on the same store and compares the chart's drawings; **opens in browser** asserts that the fixture's entry has the id the catalogue says and that `tc.Browser` matches `web/js/drawings.js`'s list (a v1 type is "drawn"), the rest being `web/test/drawings.test.mjs` and Task D72.

Golden images added: the chart with a selected Trendline and with an unselected dashed one, both themes, 1× and 2× (`draw-trend-*`); the shell's window with the Undo button enabled and its tooltip (`undo`). 1b's shell goldens that show the header are redrawn for the two new buttons.

- [ ] **Step 1: Write the failing tests:** `exit_lines_test.go` with `TestExitTrendline` (`checkTool` with two presses, 2 handles, 0 squares, "drawn"); `TestDrawingsOpBuildBudget` (200 trendlines in view, panning as `newPanner` does: the layer's build p99 at most 1.0 ms, twice that with `TRADECRAFT_PERF_BUDGET=ci`); `TestIdleWithDrawingsAsksForNoFrames` (200 drawings, one selected, 10 s of the test window's clock: no frame but the bottom bar's minute); `TestGoldenListsAreRegistries` (a case added from another file's `init` is in the list the golden test walks); kittest: `TestRightClickSendsTheSecondaryButton`, `TestLongPressHoldsForItsTime`.
- [ ] **Step 2: Run** `go test ./internal/desktop/... -run 'Exit|OpBuildBudget|IdleWithDrawings|GoldenLists|RightClick|LongPress'`. Expected: FAIL.
- [ ] **Step 3: Implement,** and add `TestDrawingsOpBuildBudget` to the `perf` job's chart line.
- [ ] **Step 4: Draw the goldens** in CI (`golden-update`), look at each, commit them.
- [ ] **Step 5: Measure** on the reference Mac (ask the owner for a quiet ten minutes, as stage 1b's Task 51 did): `perf.sh` gains a `drawings` section with the shell on the fixture and 200 and 1,000 generated trendlines: idle frames and CPU over 10 s, footprint at 20 s and 30 s with and without the drawings, panning's build and frame p99, and dragging one drawing. Record the table in `docs/desktop-perf.md` under "Stage 2: drawings", beside the overview's bounds. A missed bound is reported and looked into before the pull request is opened.
- [ ] **Step 6: Compare** a selected Trendline with the widget's, both themes, 1280 × 800: the line, the handles, the axis labels and bands by number against 25.3 and 25.4, the picture by eye. List what differs in the pull request.
- [ ] **Step 7: Commit** `git commit -m "Exit checks for a drawing tool, golden images for the layer, and its op-build budget in CI"`

---

### Task D18a: The README

**Files:**
- Modify: `README.md` ("Desktop app (preview)", "Limits", "Where it's going")

- [ ] **Step 1: Write.** "Desktop app (preview)" says that drawings saved by the browser version show on the chart once their tool is built, that `⌥T` draws a trend line, how to select, move and remove one, and `⌘Z`, `⌘Y`. "Limits" says the toolbar and the other tools are still to come. "Where it's going" names PR 2 of stage 2 as built.
- [ ] **Step 2: Check** every command and key the changed sections name, on a temp `-home` and `-port 0`.
- [ ] **Step 3: Commit** `git commit -m "README: drawings on the desktop chart, with undo"`

### Task D18b: What section 30 changed

PRs 1 and 2 were built before Task M1 measured (measurements, section 30, 2026-12-09). This task brings their code in line, on a branch cut from `app/stage-2-2-layer` as merged, before track A and track B start.

**Files:**
- Modify: `internal/desktop/drawings/axis.go` (`Index`, `Time`), `axis_test.go`, `scene.go` (`Tolerance`), `hit.go` (`Hit`), `hit_test.go`, `undo.go` (`Stack`), `undo_test.go`; `internal/desktop/chart/draw_input.go` (`hitAt`), `draw_select_test.go`, `internal/desktop/chart/dash/dash.go` (the comment on `Dotted`), `render_scene.go` (the ends of a dashed line); `internal/desktop/shell/undo.go`, `drawings.go` (`editDrawings`, `editSteps`), `view.go` (`setTf`), `header.go`, `intervals.go`, `interval.go` (the three places that pick an interval), `undo_test.go`

**Interfaces:**
- Consumes: `Axis`, `Hit`, `HitHandle`, `Stack`, `undoEntry`, `editDrawings`, `Shell.setTf`.
- Produces:

```go
// package drawings
const BodyReach = 3.0   // dp beyond half a body line's width that a press still takes it (measured, section 30.2)
const HandleReach = 8.0 // dp from a handle's centre (measured, section 30.2)
func Hit(s *Scene, at Pt, reach float64) bool // a Body line within l.Width/2 + reach; fills and labels as before
// Tolerance goes; HitHandle is called with HandleReach.

// package shell
type step struct {
	Label string
	Fn    func(list []state.Drawing) []state.Drawing
}
// editSteps writes the steps' result in one State.Update and pushes one undo entry per step that changed
// something, in order, each with its own changes. editDrawings is editSteps with one step.
func (s *Shell) editSteps(steps ...step) []drawings.Change
type intervalChange struct{ Before, After string }
// undoEntry gains Interval *intervalChange.
```

What changes, each measured:

- **Decision 1 (measured, section 30.1).** `Axis.Index` gives the bar that holds `t`: between two bars, the whole index of the last bar at or before `t`, not the share of the way to the next. Before the first bar and past the last the step rule stays, and the bars to come are as before. `Time` stays the bar's own time for a whole index. The `// (P) decision 1` comment goes.
- **Decision 15 (measured, section 30.2).** A body line is hit within half its `Width` plus `BodyReach` (3.5 dp at width 1, so 3 hits and 4 doesn't; 4 dp at width 2; 5 dp at width 4); a handle within `HandleReach`, 8 dp. Past a line's ends only its handles reach, as `segmentDistance` already gives. `hitAt` passes `BodyReach` and `HandleReach`; the touch values of Task D70 replace them while `DrawMode.Touch`.
- **Dashes (measured, section 30.2).** `Dashed` {5w, 6w} and `Dotted` {w, 3w} are TradingView's at every width; their comments say so. A dashed or dotted line has butt ends; a solid one keeps round ends. If `render_scene.go` rounds the dashes' ends, it stops.
- **Decision 10, the limit (measured, section 30.6).** `Stack`'s zero value keeps every entry; a `Limit` above 0 still caps it.
- **Decision 10, the interval (measured, section 30.6).** A change of interval from the header's menu, the interval bar or the interval box pushes an entry labelled `change resolution` with `Interval` {before, after}. Undo calls `setTf(Before)` and redo `setTf(After)`, neither pushing; the entry belongs to the window, not to a symbol, so it gives no toast. A range tab (`ranges.go`) sets the interval as part of a range and pushes nothing (P: not tried). A symbol change pushes nothing (decision 10: seen only in the widget's stack).
- **Decision 23, a Text's two entries (measured, section 30.6).** TradingView's stack has `create text` and then `change text text` for one typed Text. `editSteps` lets one write push both: PR 9's `closeTextBox` writes a new Text with two steps, its creation without text and then its text. PR 5's dialog uses it too, one step per changed control (section 30.6).
- **Labels (measured in the widget's stack, section 30.6).** A new drawing `create <name>`; a body drag `move drawing(s)`; a removal with `⌫` `remove <name>`; Remove all `remove drawings`; a lock `lock <name>` and `unlock <name>`; a colour from the toolbar `change line tool(s) color`, a style `change line tool(s) line style`. A handle's drag keeps `change <name>` (P: its label wasn't read). The tooltip is `Undo ` and the label, as the page's `aria-label` reads.

- [ ] **Step 1: Change the failing tests to the measurements:** `TestIndexBetweenBars` (bars at 0, 3600, 7200: 1800 is 0 and 5400 is 1); `TestIndexAcrossAGap` (46800 is 1: on the Friday bar, not half way across the weekend); `TestADayPointOnAnHourChart` (unchanged: a day's time is an hour bar's own); `TestAnHourPointOnADayChart` (06:00, 12:00, 18:00 and 23:00 of a day all give that day's bar, as section 30.1's two Trendlines); `TestTimeIsTheInverse` (`Index(Time(i))` is `i` for whole `i` among the bars, and for any `i` before the first bar or past the last); `TestLimit` becomes `TestNoLimit` (300 pushes: 300 undos) and `TestALimitStillCaps` (`Limit` 5); `TestBodyReachFollowsTheWidth` (a level line at widths 1, 2 and 4: hit at 3, 4 and 5 dp, not at 4, 5 and 6); `TestHandleReach` (8 dp along, across and at 45°: hit; 9: not); `TestNoBodyPastTheEnd` (9 dp past an end, beyond its handle: no hit); chart: `TestHoverCursorAtTheMeasuredDistances` (`pointer` at 4 dp from a 2 dp Trendline, the crosshair at 5; `default` 8 dp past its end, the crosshair at 9); `TestDashedLinesHaveButtEnds`; shell: `TestAnIntervalChangeIsAnUndoEntry` (pick 1h from the header's menu: the Undo tooltip is `Undo change resolution`; `⌘Z`: the chart is on 1D again and nothing is pushed; `⌘Y`: 1h); `TestTheIntervalBoxIsAnEntry`; `TestARangeTabIsNot`; `TestUndoAcrossAnIntervalChange` (a Trendline drawn on 1h, then 1D: two `⌘Z` take back the interval and then the drawing); `TestEditStepsWritesOnceAndPushesEach` (two steps: one `Update`, two entries; `⌘Z` takes back the second only); `TestTheMeasuredLabels`.
- [ ] **Step 2: Run** `go test ./internal/desktop/drawings/ ./internal/desktop/chart/ ./internal/desktop/shell/ -run 'Index|Inverse|PointOn|Limit|Reach|PastTheEnd|HoverCursorAt|ButtEnds|Interval|RangeTab|EditSteps|MeasuredLabels'`. Expected: FAIL.
- [ ] **Step 3: Implement.** The goldens of mixed timeframes and of a dashed Trendline change where the ends moved; redraw them in CI and look at each.
- [ ] **Step 4: Run** `go test ./internal/desktop/...` and `node --test "web/test/*.test.mjs"` (the browser is untouched). Expected: PASS.
- [ ] **Step 5: Compare** on the widget, 1280 × 800: a Trendline drawn on 1h, seen on 1D, against section 30.1; the hover distances against 30.2.
- [ ] **Step 6: Commit** `git commit -m "Drawings: points on the bar that holds their time, TradingView's hit distances, an undo stack without a limit, the interval in it"`

---

## Self-review notes

- **Measurements used:** 25.1 every row but text on a line (PR 9) and the instant keys (PR 4); 25.3 every row; 25.4's Trendline row; 2's rows 9 and 10; 12's undo keys.
- **Checked in the code:** the chart's pointer handler is `handleInput` in `input.go` with one filter on the chart's tag, and `startsDrag` tests the primary button; `Chart.inPlot` and `frame.paneAt` tell the price pane from the others; `key.ModShortcut` is Gio's `⌘` on a Mac and Ctrl elsewhere, and in a page by the visitor's system (stage 1c's table); `Shell.nextUID` makes ids in the browser's form; `kit.FocusSet.Do` runs an edit command on the focused field; `Ordered` has `Get` and `Set`.
- **Left open on purpose:** the undo labels' words on the chart page (M2; the widget's are in section 30.6 and Task D18b); whether a `Stay` mark turns blue when its drawing is selected (P).
- **Changed after it was built:** Task D18b carries what section 30 measured into PRs 1 and 2's code.
