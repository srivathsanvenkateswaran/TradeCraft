# Stage 2, PR 10: The Chart's Menus and Controls Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Build what stage 2 owes the chart itself (the drawing-tools spec's gap 23 and half of gap 13): the right-click menus on the chart, the price scale and the time scale, the crosshair's `+` button, the navigation buttons, the press-and-hold values tooltip, pane resizing with a pane's own scale drag, and the price scale's changes in the undo stack.

**Architecture:** The chart reports a secondary press as an event with what was under it; the shell opens a kit menu in the context look there. The `+` button, the navigation buttons and the values tooltip are drawn by the chart in its overlay and report clicks as events, as the legend's and the scale's buttons do. Tasks D64, D65 and D66 start by measuring, because sections 24 and 25 didn't cover their part; nothing about their look is proposed in this plan.

**Tech Stack:** Go 1.27.1, `gioui.org v0.10.3`, the kit.

**Spec:** measurements 10 (the three menus), 12 (keys and the Undo button's labels), 24.8 (the `+` button), 24.10 (the axes), 26 and 27 once PR 0 has them; drawing-tools spec section 4, gaps 13 and 23; stage 1b overview, decision 16 (pane resizing was left for this stage). Overview: `2026-12-08-stage-2-overview.md`.

## Global Constraints

The overview's apply. For this PR:

- Branch `app/stage-2-10-chart-menus`, cut from `app/stage-2-5-selected`: track A's last.
- A menu row whose feature isn't built isn't shown, and leaves no line behind: no alert, no order, no Table view, no Object tree, no Paste, no "Lock vertical cursor line by time", no "Lock price to bar ratio", no "Scale price chart only", no "Move scale to left", no Labels or Lines submenu, no Session breaks.
- Tasks D64, D65 and D66 measure first (their rows of Task M1, or their own first step if section 26 isn't there). If a first step can't measure a part, the part isn't built and the task says so in the pull request; no (P) value stands in for a whole control.
- The chart's 1a and 1b goldens change only where a task says so.
- In the page a right click must reach the shell and not open the browser's menu. Stage 1c's table says Gio cancels it; PR 11 checks it.

## Review Focus

- **A right click that lands on two things:** a drawing on the price axis's edge, the legend, a pane's separator, a popup that is already open. Expected: one menu, the topmost thing's; a second right click moves the menu instead of stacking another. Task D60 `TestOneMenuAtATime`.
- **A pane dragged to nothing.** Expected: a pane never gets smaller than the measured minimum, the price pane neither, and a window made smaller afterwards keeps every pane visible. Task D66 `TestPanesKeepAMinimumHeight`.
- **Navigation buttons over a drawing or a handle.** Expected: the button takes the click and the drawing under it isn't selected or dragged. Task D64 `TestAButtonOverADrawingTakesTheClick`.

---

### Task D59: Submenus and marks in a context menu

**Files:**
- Modify: `internal/desktop/kit/menu.go`, `menu_test.go`, `gallery.go`

**Interfaces:**
- Consumes: `Menu.Context` (Task D38), `MenuItem.Checked`.
- Produces: `MenuItem.Sub []MenuItem` (a row with `›` at its right that opens a second menu beside it); `MenuItem.Radio bool` (the tick is one of a pick-one group); `func (m *Menu) SubPicked(gtx layout.Context) (item, sub int, ok bool)`.

Measured (10, and section 26's rows for the marks and the submenu's place): the tick or radio mark is in the 28 dp column that starts 8 dp in. A row with a submenu shows `›` at the right; the submenu opens beside the row when the pointer rests on it or Right is pressed, and closes with Left or Esc, which leaves the first menu open. Until section 26 gives the submenu's gap and delay, it opens at once with its top level with the row (P).

- [ ] **Step 1: Write the failing tests:** `TestASubmenuOpensBesideItsRow`; `TestSubPicked` (a click on the submenu's second row: `SubPicked` gives the row and 1, and both menus close); `TestSubmenuKeys` (Right opens, Left closes, Esc closes the submenu first and the menu at the second press); `TestRadioAndTickMarks` (their place in the column, by pixel); `TestAMenuWithoutSubsIsAsBefore` (stage 1b's menu tests pass unchanged).
- [ ] **Step 2: Run** `go test ./internal/desktop/kit/ -run 'Submenu|SubPicked|RadioAndTick|AMenuWithoutSubs'`. Expected: FAIL.
- [ ] **Step 3: Implement.**
- [ ] **Step 4: Run** the package. Expected: PASS.
- [ ] **Step 5: Commit** `git commit -m "Kit: submenus and radio marks in context menus"`

---

### Task D60: The right-click menu on the chart

**Files:**
- Create: `internal/desktop/shell/chartmenu.go`, `chartmenu_test.go`
- Modify: `internal/desktop/chart/draw_input.go`, `input.go` (the secondary press on empty chart and on the axes), `draw_select_test.go`

**Interfaces:**
- Consumes: `kit.Menu` (`Context`, `OpenAt`), `Shell.removeAll`, `Shell.openChartSettings` (stage 1b's Settings dialog), `clipboard.WriteCmd`.
- Produces: `DrawAct` values `ChartMenu` (a secondary press on the price pane beside any drawing; the event has `At` and `Price`), `PriceAxisMenu` and `TimeAxisMenu`; `DrawingEvent.Price float64`.

Measured (10): the chart pane's menu is 296 dp wide, in the context look. Its rows, with "—" for a line between groups as the measurements write it, and the built ones in bold: **Copy price 184.88** · Paste — Add alert… · Buy… · Sell… · Add order… — Lock vertical cursor line by time — Table view · Object tree — **Remove 1 indicator** — **Settings…**. The drawing-tools spec, section 4, saw "Reset chart view" with `⌥ R` as the first row on 2026-12-06 and measurements 10 doesn't have it; it is shown as the first row if section 27 finds it, and left out otherwise.

Behaviour: "Copy price" has the price under the pointer as the axis writes it and puts that text on the clipboard. "Remove N indicators" is shown while the chart has an indicator, with the count and the singular for 1, and removes them as the Remove menu's row does, with its undo entry. "Settings…" opens the chart's Settings dialog. A secondary press on a drawing is Task D38's; on the legend, nothing.

- [ ] **Step 1: Write the failing tests:** chart: `TestARightPressOnEmptyChart` (a `ChartMenu` with the price under the pointer; no pan starts; a drawing that was selected stays selected); `TestARightPressOnTheAxes` (`PriceAxisMenu`, `TimeAxisMenu`; no axis drag starts). Shell: `TestChartMenuRows` (with one indicator: Copy price 67,000.50, a line, Remove 1 indicator, a line, Settings…; without indicators: no Remove row and one line); `TestChartMenuWidth` (296 dp); `TestCopyPrice` (the clipboard command has the text `67,000.50`); `TestChartMenuRemovesIndicators` (and one `⌘Z` brings them back); `TestChartMenuSettings`; `TestOneMenuAtATime` (a second right click elsewhere: one menu, at the new place).
- [ ] **Step 2: Run** `go test ./internal/desktop/chart/ ./internal/desktop/shell/ -run 'RightPress|ChartMenu|CopyPrice|OneMenuAtATime'`. Expected: FAIL.
- [ ] **Step 3: Implement.**
- [ ] **Step 4: Run** both packages. Expected: PASS.
- [ ] **Step 5: Commit** `git commit -m "The chart's right-click menu: copy the price, remove indicators, settings"`

---

### Task D61: The price-scale menu

**Files:**
- Create: `internal/desktop/shell/scalemenu.go`, `scalemenu_test.go`
- Modify: `internal/desktop/shell/scaletoggles.go` (`saveScale` and `view.mode` learn "indexed"), `view.go`, `prefs.go` (`DrawPrefs.PlusButton *bool`, "plusButton")

**Interfaces:**
- Consumes: `PriceAxisMenu`; `Chart.ToggleAutoScale`, `SetMode`, `Mode`, `SetInverted`, `Inverted`; `scale.Normal`, `Percent`, `Indexed`, `Log`; `MenuItem.Radio`; stage 1b's `saveScale`.
- Produces: the pane's `scale` key takes `"indexed"` beside `"percent"`.

Measured (10): 255 dp wide. Rows, the built ones in bold: **✓ Auto (fits data to screen)** · Lock price to bar ratio · Scale price chart only · **Invert scale** (`⌥ I`) — **✓ Regular** · **Percent** (`⌥ P`) · **Indexed to 100** · **Logarithmic** (`⌥ L`) — Move scale to left — Labels › · Lines › · **✓ Plus button** — **More settings…** with the gear icon.

Behaviour: Auto is a tick that follows the chart and toggles auto-scale, as the bottom bar's `auto` does. Invert is a tick. The four modes are a radio group; picking one sets the chart's mode and saves it as stage 1b's toggles do (`log`, and `scale` with `"percent"` or `"indexed"`; today's browser version keeps `scale` without reading it). "Plus button" is a tick, on unless `Prefs.Draw.PlusButton` is false, and Task D63 reads it. "More settings…" opens the chart's Settings dialog. Each scale change is an undo entry once Task D67 is in.

- [ ] **Step 1: Write the failing tests:** `TestScaleMenuRows` (the eight built rows with two lines between the three groups, 255 dp wide, the hints `⌥ I`, `⌥ P`, `⌥ L`); `TestScaleMenuFollowsTheChart` (log on through `⌥L`: Logarithmic has the radio mark; auto off after an axis drag: Auto has no tick); `TestPickingIndexed` (the chart's mode is `scale.Indexed` and the pane's `scale` is `"indexed"`; a new shell on that state starts indexed); `TestPickingRegularClearsTheKeys`; `TestInvertFromTheMenu`; `TestAutoFromTheMenu`; `TestPlusButtonTickIsKept`; `TestMoreSettingsOpensSettings`.
- [ ] **Step 2: Run** `go test ./internal/desktop/shell/ -run 'ScaleMenu|PickingIndexed|PickingRegular|InvertFromTheMenu|AutoFromTheMenu|PlusButtonTick|MoreSettings'`. Expected: FAIL.
- [ ] **Step 3: Implement.**
- [ ] **Step 4: Run** the package and `node --test web/test/panekeys.test.mjs` (the browser keeps a pane key it doesn't read). Expected: PASS.
- [ ] **Step 5: Commit** `git commit -m "The price scale's right-click menu: auto, invert, the four modes, the plus button"`

---

### Task D62: The time-scale menu

**Files:**
- Create: `internal/desktop/shell/timemenu.go`, `timemenu_test.go`

**Interfaces:**
- Consumes: `TimeAxisMenu`; `MenuItem.Sub`, `Menu.SubPicked`; the zones of the clock's menu (`bottomBar.zoneMenu`: UTC and the local zone) and `Shell.setUTC` (stage 1b's bottom bar).

Measured (10): 162 dp wide: **Time zone ›** · Session breaks — **More settings…**. The submenu lists the zones the clock's menu lists, in its order, with the current one ticked; picking one does what picking it in the clock's menu does. "More settings…" opens the chart's Settings dialog.

A drawing's place doesn't depend on the zone: its points are UTC, and only the axis's labels and a selected drawing's time labels change. This task tests that.

- [ ] **Step 1: Write the failing tests:** `TestTimeMenuRows` (Time zone with `›`, a line, More settings…; 162 dp wide); `TestTheZoneSubmenuIsTheClocks` (the same names in the same order, the current one ticked); `TestPickingAZone` (the state has what the clock's menu would have written, and the clock shows the zone); `TestAZoneChangeMovesNoDrawing` (a Trendline on two bars: after the change its ends are on the same two bars' middles and the state's points are unchanged; the selected drawing's time labels read the new zone's hours).
- [ ] **Step 2: Run** `go test ./internal/desktop/shell/ -run 'TimeMenu|ZoneSubmenu|PickingAZone|AZoneChange'`. Expected: FAIL.
- [ ] **Step 3: Implement.**
- [ ] **Step 4: Run** the package. Expected: PASS.
- [ ] **Step 5: Commit** `git commit -m "The time scale's right-click menu, with the time zones"`

---

### Task D63: The crosshair's plus button

**Files:**
- Create: `internal/desktop/chart/plusbutton.go`, `plusbutton_test.go`
- Modify: `internal/desktop/chart/overlay.go`, `input.go`, `internal/desktop/shell/drawings.go`, `drawmodes.go`

**Interfaces:**
- Consumes: `frame.hoverY`, `frame.hoverPane`; `Chart.PlaceAt`; `Prefs.Draw.PlusButton`.
- Produces: `Chart.PlusButton bool` (the shell sets it); `DrawAct` `PlusClicked` with `Price`.

Measured (24.8, dark): at the pane's right edge, level with the pointer: a 21 × 21 dp box #303030 with left corners of radius 2, and in it a white plus of 8 × 8 with 1 dp strokes inside a white 1 dp ring of radius 7. The light theme's fill wasn't read: the crosshair label's #000 stands in until it is (P), and Task D68's comparison reads it.

It shows while the crosshair's horizontal line does, in the price pane, with the tick of Task D61 on. A click emits `PlusClicked`; the shell places a Horizontal line at that price on the bar at the pane's right edge, selected, as `⌥H` would (overview, decision 16: (P) until section 27 has what TradingView's click does). The button takes the press: no pan starts, and a drawing under it isn't hit.

- [ ] **Step 1: Write the failing tests:** `TestThePlusButtonFollowsThePointer` (its box's middle is at the pointer's height, its right edge on the pane's); `TestThePlusButtonMeasures` (21 × 21, the ring of radius 7, the 8 × 8 plus, by pixel); `TestNoPlusButtonWhenOff`, `TestNoPlusButtonInAnIndicatorPane`, `TestNoPlusButtonWithTheArrowCursor` (no horizontal line, no button); `TestAClickOnThePlusButton` (`PlusClicked` with the price; the view didn't pan); shell: `TestThePlusButtonDrawsAHorizontalLine` (one `Update`, an `hline` at the price, one undo entry).
- [ ] **Step 2: Run** `go test ./internal/desktop/chart/ ./internal/desktop/shell/ -run PlusButton`. Expected: FAIL.
- [ ] **Step 3: Implement.**
- [ ] **Step 4: Run** both packages. Expected: PASS.
- [ ] **Step 5: Commit** `git commit -m "The crosshair's plus button draws a horizontal line at its price"`

---

### Task D64: The navigation buttons

**Files:**
- Create: `internal/desktop/chart/navbuttons.go`, `navbuttons_test.go`, the icons it needs in `internal/desktop/icons/src/`
- Modify: `internal/desktop/chart/overlay.go`, `input.go`, `docs/superpowers/specs/tradingview-ui-measurements.md` (if section 26 lacks the rows)

**Interfaces:**
- Consumes: `Chart.ZoomAt`, `Chart.Pan`, `Chart.ResetView`, `scale.View`.
- Produces: `Chart.NavButtons bool`; the buttons' tooltips through a `NavTip() (string, image.Rectangle, bool)` that the shell shows, as it shows `ScaleTip`.

Known (drawing-tools spec, section 4): hovering the lower middle of the chart shows a row of round buttons, Zoom out, Zoom in, Scroll to the left, Scroll to the right, Reset chart view, and at the right edge "Scroll to the most recent bar". Their sizes, colours, place, the zone that shows them, the fade and what one click does weren't measured.

- [ ] **Step 1: Measure,** if section 26 doesn't have these rows: on tradingview.com, not signed in, 1280 × 800, both themes: the zone, each button's box and icon, fills at rest, under the pointer and pressed, the row's place, the fade's time and delay, the tooltips' names, and for one click of each the bar spacing and right offset before and after (from the page's own canvas calls, as section 24.10 read the axes). When "Scroll to the most recent bar" shows. Write the rows into the measurements file with the date.
- [ ] **Step 2: Write the failing tests** from those rows: `TestNavButtonsShowInTheirZone` and `TestNavButtonsHideOutsideIt`; `TestNavButtonMeasures`; `TestZoomButtons` (one click changes the spacing by the measured factor about the measured anchor); `TestScrollButtons` (the measured number of bars); `TestResetButton` (as `⌥R`); `TestScrollToTheLatestShowsWhenTheLastBarIsOut` (and a click brings the last bar to the default right offset); `TestAButtonOverADrawingTakesTheClick`; `TestNavButtonsAskForNoFramesAtRest` (frames only during the fade).
- [ ] **Step 3: Run** `go test ./internal/desktop/chart/ -run 'Nav|ZoomButtons|ScrollButtons|ResetButton|ScrollToTheLatest|AButtonOver'`. Expected: FAIL.
- [ ] **Step 4: Draw** the icons the row needs that the app lacks (a minus, the two scroll arrows if `chevron-left` and `chevron-right` don't fit the measured look, the "latest bar" arrow), implement, run the package. Expected: PASS.
- [ ] **Step 5: Commit** `git commit -m "The chart's navigation buttons: zoom, scroll, reset, back to the latest bar"`

---

### Task D65: The values tooltip on a long press

**Files:**
- Create: `internal/desktop/chart/holdtip.go`, `holdtip_test.go`
- Modify: `internal/desktop/chart/input.go`, `overlay.go`, `internal/desktop/shell/drawflyouts.go` (the Cursors flyout's switch), `drawmodes.go`, `docs/superpowers/specs/tradingview-ui-measurements.md` (if section 26 lacks the rows)

**Interfaces:**
- Consumes: the legend's values for a bar (`legend_rows.go`), `Prefs.Draw.HoldTip`, `kit.MenuItem.Trailing` (`TrailingSwitch`), `kittest.Window.LongPress`.
- Produces: `Chart.HoldTip bool`.

Known (drawing-tools spec 1.2; measurements 24.4): the Cursors flyout ends with the switch "Values tooltip on long press", on by default. Pressing and holding on the chart shows a floating box with that bar's values. The delay, the box's place and its look weren't measured.

- [ ] **Step 1: Measure,** if section 26 doesn't have these rows: the delay from the press to the box (a `MutationObserver` or the canvas calls), how far the pointer may move meanwhile, the box's place against the pointer, its size, rows, fonts and colours in both themes, whether it follows a drag, and when it goes. Write the rows.
- [ ] **Step 2: Write the failing tests** from those rows: `TestAHoldShowsTheValues` (`LongPress` for the measured delay: a box with the bar's open, high, low, close, change and volume as the legend prints them); `TestAShortPressShowsNothing`; `TestAMoveBeforeTheDelayIsAPan`; `TestTheBoxGoesAtTheRelease` (or as measured); `TestNoHoldTipWhenSwitchedOff`; `TestNoHoldTipWhileAToolIsArmed`; `TestTheHoldAsksForOneTimedFrame`; shell: `TestTheSwitchInTheCursorsFlyout` (on at first; off writes `holdTip` false and the chart's flag follows).
- [ ] **Step 3: Run** `go test ./internal/desktop/chart/ ./internal/desktop/shell/ -run 'Hold|ShortPress|AMoveBefore|TheBoxGoes|TheSwitchInTheCursors'`. Expected: FAIL.
- [ ] **Step 4: Implement,** run both packages. Expected: PASS.
- [ ] **Step 5: Commit** `git commit -m "Press and hold on a bar to see its values, with the switch in the Cursors flyout"`

---

### Task D66: Resizing panes and dragging a pane's scale

**Files:**
- Modify: `internal/desktop/chart/panes.go`, `input.go`, `scalebuttons.go`, `panes_test.go`, `docs/superpowers/specs/tradingview-ui-measurements.md` (if section 26 lacks the rows)

**Interfaces:**
- Consumes: `paneHeights`, `paneStretch`, `frame.separators`, `paneFrame`, the price axis's drag code (`dragAxis`, `stretched`), `Chart.autoPaneScales`.
- Produces: `func (c *Chart) PaneWeights() []float64` and `SetPaneWeights([]float64)` (each pane's share of the height, the price pane first), which the shell keeps in memory for the symbol on screen and passes back after a rebuild.

Known: stage 1b's panes have fixed shares (`paneStretch`) and their scales always fit their values (overview of 1b, decision 16: "TradingView allows both; they fit with stage 2's price-scale menu"). What a drag of the line between two panes does, its limits, the pointer's shape and a pane's own axis drag and double click weren't measured.

- [ ] **Step 1: Measure,** if section 26 doesn't have these rows, on the widget with a study in a pane (or on tradingview.com signed in, with Task M2): the separator's hit height and pointer, how the two panes' heights follow a drag and where it stops, whether a double click on it does anything, and a pane's price axis: the pointer, the drag's formula against 24.10's, and the double click. Write the rows.
- [ ] **Step 2: Write the failing tests** from those rows: `TestDraggingASeparatorResizesItsTwoPanes` (the others keep their heights); `TestPanesKeepAMinimumHeight`; `TestPaneWeightsSurviveARebuild` (an indicator's values arrive again: the heights stay); `TestASmallerWindowKeepsEveryPane`; `TestTheSeparatorsPointer`; `TestDraggingAPanesAxisStretchesItsScale` (by the measured formula; its auto fit goes off); `TestADoubleClickOnAPanesAxisFitsItAgain`; `TestPaneDragsAreNotDrawingDrags` (a Vertical line through the panes isn't moved by a press on a separator).
- [ ] **Step 3: Run** `go test ./internal/desktop/chart/ -run 'Separator|Panes|PaneWeights|ASmallerWindow|APanesAxis|PaneDrags'`. Expected: FAIL.
- [ ] **Step 4: Implement,** run the package: stage 1b's pane goldens are unchanged, since the default weights are `paneStretch`'s. Expected: PASS.
- [ ] **Step 5: Commit** `git commit -m "Chart: drag the line between panes, and a pane's own price scale"`

---

### Task D67: The price scale's changes in the undo stack

**Files:**
- Modify: `internal/desktop/shell/undo.go`, `scaletoggles.go`, `scalemenu.go`, `keys.go` (`run`), `undo_test.go`, `internal/desktop/chart/input.go` (an event when a price-axis drag ends)

**Interfaces:**
- Consumes: `chart.ViewState`, `Chart.View`, `SetView` (Task D43), `viewChange`, `Shell.pushUndo`, `saveScale`.
- Produces: `func (s *Shell) viewEdit(label string, fn func())`: takes the view before, runs `fn`, and pushes an entry when the view changed. `DrawAct` `ScaleDragged` with `Before` and `After`.

Measured (12, 24.7, 24.10, 25.1): the same stack as the drawings' holds the chart's scale changes. The Undo button reads "Undo invert scale" after `⌥I`, "Undo scale price" after a drag of the price axis, "Undo zoom" after a zoom box. A drag of the time axis doesn't change the button's label, so it isn't an entry. The labels after `⌥L`, `⌥P` and the auto toggle weren't read: `log scale`, `percent scale`, `indexed scale`, `regular scale` and `auto scale` stand in (P) until section 26's row.

Each of these is one entry: `⌥I`, `⌥L`, `⌥P`, the bottom bar's three toggles, the price-scale menu's rows, the price pane's `A` and `L` buttons, a finished drag of the price axis, a double click on it. Undo sets the view back and saves the pane's keys as the toggle would have (`saveScale`), so the state follows; redo the same forwards. Pan, wheel zoom and time-axis drags aren't entries.

- [ ] **Step 1: Write the failing tests:** `TestInvertIsAnUndoEntry` (`⌥I`: the Undo button's tooltip is `Undo invert scale`; `⌘Z`: not inverted, and the pane's `inverted` key is as before; `⌘Y`: inverted again); `TestScalePriceIsAnUndoEntry` (a drag of the price axis: `Undo scale price`; undo restores the range and auto-scale); `TestLogAndPercentAreEntries`; `TestTheMenusRowsAreEntries`; `TestATimeAxisDragIsNot`; `TestPanAndWheelAreNot`; `TestScaleAndDrawingEntriesShareTheStack` (a drawing, then `⌥I`, then a move: three undos go back in that order); `TestAScaleUndoAfterASymbolChangeIsDropped` (the entry belonged to other bars).
- [ ] **Step 2: Run** `go test ./internal/desktop/shell/ -run 'IsAnUndoEntry|AreEntries|IsNot|AreNot|ShareTheStack|AScaleUndo'`. Expected: FAIL.
- [ ] **Step 3: Implement.**
- [ ] **Step 4: Run** the shell's and the chart's tests. Expected: PASS.
- [ ] **Step 5: Commit** `git commit -m "Undo and redo the price scale's changes, as TradingView's one stack does"`

---

### Task D68: Golden images and the comparison

**Files:**
- Create: `internal/desktop/shell/golden_cases_chartmenus_test.go`, `internal/desktop/chart/golden_cases_controls_test.go`, and the images
- Modify: `docs/superpowers/specs/tradingview-ui-measurements.md` ("The chart's menus and controls beside tradingview.com")

Scenes, both themes at 1× and 2×: `chart-menu`, `scale-menu` (log picked, auto off), `time-menu` (the zones' submenu open); the chart's `plus-button`, `nav-buttons` (the pointer on Zoom in), `hold-tip`, `panes-resized`.

- [ ] **Step 1: Add** the scenes; take the images from `golden-diff`; look; commit.
- [ ] **Step 2: Compare** with tradingview.com, not signed in, 1280 × 800, both themes: the three menus by number against measurements 10 (ours are shorter by the rows that aren't built), the `+` button against 24.8 with the light theme's fill read now, the navigation buttons, the values tooltip and a pane drag against the rows their tasks wrote. Fix or list each difference.
- [ ] **Step 3: Commit** `git commit -m "Golden images for the chart's menus and controls, and what still differs"`

---

### Task D68a: The README

**Files:**
- Modify: `README.md` ("Desktop app (preview)", "Limits")

- [ ] **Step 1: Write.** Right click on the chart, the price scale and the time scale, with what each menu offers; the `+` beside the crosshair; the buttons that appear at the bottom of the chart; press and hold for a bar's values; dragging the line between panes; that scale changes can be undone. "Limits" loses "panes can't be resized".
- [ ] **Step 2: Check** in the app.
- [ ] **Step 3: Commit** `git commit -m "README: the chart's menus, navigation buttons and resizable panes"`

## Self-review notes

- **Spec coverage:** gap 13's chart half (D60), gap 23's price-scale menu (D61), navigation buttons (D64), `+` button (D63) and values tooltip (D65); the design's "time-axis menu" (D62); stage 1b's decision 16 (D66); the overview's decision 10 (D67). The `%`, `log`, `auto` toggles and the countdown were built in stages 1b and 1a.
- **Checked in the code:** `scale` has `Percent`, `Indexed` and `Log` modes and the chart `SetMode`, `ToggleMode`, `ToggleAutoScale`, `SetInverted`; `scaletoggles.go` has `scalePercent = "percent"` and `saveScale`; the chart's axis drags are `handleAxis`, `dragAxis` and `resetAxis`; panes have `paneStretch` and `paneHeights`, and their axes have no drag (`addInput`'s comment says so); the shell has `setUTC` and the clock's menu of two zones (`zoneUTC`, `zoneLocal`); `web/test/panekeys.test.mjs` exists.
- **Measured first, by design:** D64, D65, D66. If PR 0's Task M1 has run, their first step is reading section 26.
