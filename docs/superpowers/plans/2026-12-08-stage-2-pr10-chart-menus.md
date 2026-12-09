# Stage 2, PR 10: The Chart's Menus and Controls Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Build what stage 2 owes the chart itself (the drawing-tools spec's gap 23 and half of gap 13): the right-click menus on the chart, the price scale and the time scale, the crosshair's `+` button, the navigation buttons, the press-and-hold values tooltip, pane resizing with a pane's own scale drag, and the price scale's changes in the undo stack.

**Architecture:** The chart reports a secondary press as an event with what was under it; the shell opens a kit menu in the context look there. The `+` button, the navigation buttons and the values tooltip are drawn by the chart in its overlay and report clicks as events, as the legend's and the scale's buttons do. Tasks D64, D65 and D66 take their numbers from section 30 of the measurements (Task M1, 2026-12-09) and measure first only what it lacks. Task D68b lets a drawing belong to an indicator's pane.

**Tech Stack:** Go 1.27.1, `gioui.org v0.10.3`, the kit.

**Spec:** measurements 10 (the three menus), 12 (keys and the Undo button's labels), 24.8 (the `+` button), 24.10 (the axes), 30 (PR 0's Task M1) and 27 once Task M2 has it; drawing-tools spec section 4, gaps 13 and 23; stage 1b overview, decision 16 (pane resizing was left for this stage). Overview: `2026-12-08-stage-2-overview.md`.

## Global Constraints

The overview's apply. For this PR:

- Branch `app/stage-2-10-chart-menus`, cut from `app/stage-2-5-selected`: track A's last.
- A menu row whose feature isn't built isn't shown, and leaves no line behind: no alert, no order, no Table view, no Object tree, no Paste, no "Lock vertical cursor line by time", no "Lock price to bar ratio", no "Scale price chart only", no "Move scale to left", no Labels or Lines submenu, no Session breaks.
- Tasks D64, D65 and D66 read section 30.7 and 30.8 and measure first only what they lack (the light theme's colours of the values box, a separator's double click). If a first step can't measure a part, the part isn't built and the task says so in the pull request; no (P) value stands in for a whole control.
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

Measured (10, and section 30.9 for the marks and the submenu's place): the tick is a 28 dp check mark in the column that starts 8 dp in, in the row's text colour, and the names start at 40 dp; a radio group's picked row has the same check mark, not a dot (`Radio` changes only that picking one clears the others). A row with a submenu shows a chevron 10 dp wide at the right (at 240 dp in a 270 dp menu, 132 in a 162 dp one). The submenu's left edge is on the menu's right edge, with no gap; a long one is as high as the window and scrolls (the time zones: 264 dp wide, 99 rows). It opens when the pointer rests on its row or Right is pressed, and closes with Left or Esc, which leaves the first menu open. Its delay wasn't measured: it opens at once (P), its top level with the row when it fits (P).

- [ ] **Step 1: Write the failing tests:** `TestASubmenuOpensBesideItsRow`; `TestSubPicked` (a click on the submenu's second row: `SubPicked` gives the row and 1, and both menus close); `TestSubmenuKeys` (Right opens, Left closes, Esc closes the submenu first and the menu at the second press); `TestRadioAndTickMarks` (the same check mark for both, 28 dp at 8 dp, the name at 40; section 30.9); `TestASubmenuSitsOnTheMenusEdge` (no gap; a submenu taller than the window is the window's height and scrolls); `TestAMenuWithoutSubsIsAsBefore` (stage 1b's menu tests pass unchanged).
- [ ] **Step 2: Run** `go test ./internal/desktop/kit/ -run 'Submenu|SubPicked|RadioAndTick|ASubmenuSits|AMenuWithoutSubs'`. Expected: FAIL.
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

Measured (10; section 30.9 read it again, 270 dp wide with Lock price to bar ratio's value at its right, opened at the pointer's height and moved left to end at the window's edge): 255 dp wide. Rows, the built ones in bold: **✓ Auto (fits data to screen)** · Lock price to bar ratio · Scale price chart only · **Invert scale** (`⌥ I`) — **✓ Regular** · **Percent** (`⌥ P`) · **Indexed to 100** · **Logarithmic** (`⌥ L`) — Move scale to left — Labels › · Lines › · **✓ Plus button** — **More settings…** with the gear icon.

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

Measured (10, and section 30.9): 162 dp wide, opened upward from the pointer when it doesn't fit under it: **Time zone ›** · Session breaks — **More settings…** (its gear 28 dp at 8). The zones' submenu opens on the menu's right edge, 264 dp wide, with the current zone's check at 8 dp (Task D59). The submenu lists the zones the clock's menu lists, in its order, with the current one ticked; picking one does what picking it in the clock's menu does. "More settings…" opens the chart's Settings dialog.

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

Measured (24.8, dark): at the pane's right edge, level with the pointer: a 21 × 21 dp box #303030 with left corners of radius 2, and in it a white plus of 8 × 8 with 1 dp strokes inside a white 1 dp ring of radius 7. In the light theme the box is #000 with the plus and the ring white (measured, section 30.8).

It shows while the crosshair's horizontal line does, in the price pane, with the tick of Task D61 on. A click emits `PlusClicked`; the shell places a Horizontal line at that price on the bar at the pane's right edge, selected, as `⌥H` would (overview, decision 16: (P) until section 27 has what TradingView's click does). The button takes the press: no pan starts, and a drawing under it isn't hit.

- [ ] **Step 1: Write the failing tests:** `TestThePlusButtonFollowsThePointer` (its box's middle is at the pointer's height, its right edge on the pane's); `TestThePlusButtonMeasures` (21 × 21, the ring of radius 7, the 8 × 8 plus, by pixel; #303030 dark and #000 light, section 30.8); `TestNoPlusButtonWhenOff`, `TestNoPlusButtonInAnIndicatorPane`, `TestNoPlusButtonWithTheArrowCursor` (no horizontal line, no button); `TestAClickOnThePlusButton` (`PlusClicked` with the price; the view didn't pan); shell: `TestThePlusButtonDrawsAHorizontalLine` (one `Update`, an `hline` at the price, one undo entry).
- [ ] **Step 2: Run** `go test ./internal/desktop/chart/ ./internal/desktop/shell/ -run PlusButton`. Expected: FAIL.
- [ ] **Step 3: Implement.**
- [ ] **Step 4: Run** both packages. Expected: PASS.
- [ ] **Step 5: Commit** `git commit -m "The crosshair's plus button draws a horizontal line at its price"`

---

### Task D64: The navigation buttons

**Files:**
- Create: `internal/desktop/chart/navbuttons.go`, `navbuttons_test.go`, the icons it needs in `internal/desktop/icons/src/`
- Modify: `internal/desktop/chart/overlay.go`, `input.go`

**Interfaces:**
- Consumes: `Chart.ZoomAt`, `Chart.Pan`, `Chart.ResetView`, `scale.View`.
- Produces: `Chart.NavButtons bool`; the buttons' tooltips through a `NavTip() (string, image.Rectangle, bool)` that the shell shows, as it shows `ScaleTip`.

Measured (section 30.8, tradingview.com at 1280 × 800, the pane at 56, 42, 794 × 691):

| Part | Measure |
|---|---|
| Row | 184 × 24 dp; its bottom 32 dp above the pane's bottom. Buttons 24 × 24, corners 4: Zoom out, Zoom in, 8 dp, then 16 dp, Scroll to the left, Scroll to the right, 8 dp, then 16 dp, Reset chart view. Without Reset the row's buttons are centred on the pane (386 to 518 in a pane whose middle is 453); Reset hangs to the right of them. Only one width was measured, so the centring is (P) |
| Look | #222222 / #fff, the icon 18 × 18 in #b8b8b8 / #000, shadow `0 2px 4px rgba(0, 0, 0, 0.4)` / `0.2`; under the pointer #f2f2f2 in the light theme (the dark theme's wasn't read: (P) #303030, the toolbar buttons' hover) |
| Reset chart view | in its place but transparent until the view differs from the default |
| Scroll to the most recent bar | 24 × 24, its top level with the row's, 20 dp in from the pane's right edge; shown only while the last bar is off the screen and the pointer is in its own zone |
| Zone of the row | from about 100 dp left of the row to 100 dp right of it, and from about 75 dp above it down through the time axis; the row stays while the pointer does |
| Zone of the last-bar button | from about 100 dp left of it to the price axis's right edge, and from about 75 dp above it down |
| Fade | opacity over 0.3 s for the row, 0.4 s for the last-bar button |
| Tooltips | 24 dp high, centred on the button, 4 dp above it: "Zoom in" `⌘ +`, "Zoom out" with `⌘` and a minus, "Scroll to the left" and "Scroll to the right" with an arrow key, "Reset chart view" `⌥ R`, "Scroll to the most recent bar" `⌥ ⇧ →` |
| A click | Zoom in: bar spacing × 1.224 (6 → 7.346 → 8.993), the right offset kept; Zoom out: ÷ 1.224. Scroll to the left: the right offset one bar less; to the right, one more. Reset chart view: spacing 6 and offset 10, as `⌥R`. Scroll to the most recent bar: offset 10, spacing kept. None is an undo entry |

- [ ] **Step 1: Read** section 30.8. What it lacks (the dark theme's fill under the pointer, the pressed fill, the row's place in a pane of another width) stays (P) in a comment, and Task D68's comparison reads it.
- [ ] **Step 2: Write the failing tests** from those rows: `TestNavButtonsShowInTheirZone` and `TestNavButtonsHideOutsideIt`; `TestNavButtonMeasures`; `TestZoomButtons` (one click: spacing 6 to 7.346, the right offset still 10); `TestScrollButtons` (one bar a click); `TestResetButton` (as `⌥R`; the button is transparent at the default view); `TestTheNavButtonsAreNoUndoEntries`; `TestScrollToTheLatestShowsWhenTheLastBarIsOut` (and a click brings the last bar to the default right offset); `TestAButtonOverADrawingTakesTheClick`; `TestNavButtonsAskForNoFramesAtRest` (frames only during the fade).
- [ ] **Step 3: Run** `go test ./internal/desktop/chart/ -run 'Nav|ZoomButtons|ScrollButtons|ResetButton|ScrollToTheLatest|AButtonOver'`. Expected: FAIL.
- [ ] **Step 4: Draw** the icons the row needs that the app lacks (a minus, the two scroll arrows if `chevron-left` and `chevron-right` don't fit the measured look, the "latest bar" arrow), implement, run the package. Expected: PASS.
- [ ] **Step 5: Commit** `git commit -m "The chart's navigation buttons: zoom, scroll, reset, back to the latest bar"`

---

### Task D65: The values tooltip on a long press

**Files:**
- Create: `internal/desktop/chart/holdtip.go`, `holdtip_test.go`
- Modify: `internal/desktop/chart/input.go`, `overlay.go`, `internal/desktop/shell/drawflyouts.go` (the Cursors flyout's switch), `drawmodes.go`, `docs/superpowers/specs/tradingview-ui-measurements.md` (the light theme's row)

**Interfaces:**
- Consumes: the legend's values for a bar (`legend_rows.go`), `Prefs.Draw.HoldTip`, `kit.MenuItem.Trailing` (`TrailingSwitch`), `kittest.Window.LongPress`.
- Produces: `Chart.HoldTip bool`.

Known (drawing-tools spec 1.2; measurements 24.4): the Cursors flyout ends with the switch "Values tooltip on long press", on by default. Measured (section 30.8, dark): the box appears about 700 ms after the press (697 ms, one press); its left edge 12 dp right of the pointer, its middle level with it, also near the pane's right edge, where it runs over the price axis. 233 × 164 dp for six rows, #131313, corners 6, shadow `0 2px 4px rgba(0, 0, 0, 0.4)`, padding 10 16; rows 24 dp (3 above and below an 18 dp line): Open, High, Low, Close, Change ("−1,016.15 (−1.34%)"), Vol ("9.46 K"), the name 13/18 sp #dbdbdb, the value 13/18 sp semibold, right-aligned, in the bar's colour. While held it follows the pointer and shows the bar under it, and the chart doesn't pan; it goes at the release.

- [ ] **Step 1: Measure** what section 30.8 lacks, on tradingview.com, not signed in: the box's colours in the light theme, and how far the pointer may move before the delay ends without starting a pan. Write the rows.
- [ ] **Step 2: Write the failing tests** from those rows: `TestAHoldShowsTheValues` (`LongPress` for 700 ms: a box 233 dp wide, 12 dp right of the pointer and centred on it, with the bar's open, high, low, close, change and volume as the legend prints them); `TestAShortPressShowsNothing`; `TestAMoveBeforeTheDelayIsAPan`; `TestTheBoxFollowsWhileHeld` (no pan); `TestTheBoxGoesAtTheRelease`; `TestNoHoldTipWhenSwitchedOff`; `TestNoHoldTipWhileAToolIsArmed`; `TestTheHoldAsksForOneTimedFrame`; shell: `TestTheSwitchInTheCursorsFlyout` (on at first; off writes `holdTip` false and the chart's flag follows).
- [ ] **Step 3: Run** `go test ./internal/desktop/chart/ ./internal/desktop/shell/ -run 'Hold|ShortPress|AMoveBefore|TheBoxFollows|TheBoxGoes|TheSwitchInTheCursors'`. Expected: FAIL.
- [ ] **Step 4: Implement,** run both packages. Expected: PASS.
- [ ] **Step 5: Commit** `git commit -m "Press and hold on a bar to see its values, with the switch in the Cursors flyout"`

---

### Task D66: Resizing panes and dragging a pane's scale

**Files:**
- Modify: `internal/desktop/chart/panes.go`, `input.go`, `scalebuttons.go`, `panes_test.go`, `internal/desktop/shell/undo.go` (a pane drag's entry)

**Interfaces:**
- Consumes: `paneHeights`, `paneStretch`, `frame.separators`, `paneFrame`, the price axis's drag code (`dragAxis`, `stretched`), `Chart.autoPaneScales`.
- Produces: `func (c *Chart) PaneWeights() []float64` and `SetPaneWeights([]float64)` (each pane's share of the height, the price pane first), which the shell keeps in memory for the symbol on screen and passes back after a rebuild.

Known: stage 1b's panes have fixed shares (`paneStretch`) and their scales always fit their values (overview of 1b, decision 16: "TradingView allows both; they fit with stage 2's price-scale menu"). Measured (section 30.7, the widget with RSI):

| Part | Measure |
|---|---|
| The line between two panes | 1 dp, #222222 (dark), from the pane's left edge to the price axis's right edge |
| Its hit strip | 7 dp: 3 above the line, the line, 3 below; pointer `row-resize`; under the pointer the strip is rgba(68, 138, 255, 0.2) |
| A drag | both panes follow the pointer as it moves (100 dp up: 459 and 229 became 359 and 329); each stops at 30 dp; one undo entry per drag (decision 26) |
| A pane's price axis | pointer `ns-resize`; a drag stretches that pane's range about its middle by 24.10's rule with that axis's height (1.392 times for a press 132 dp above a 229 dp axis's bottom and 50 dp down) and turns that pane's fit off, the price pane's staying on; a double click fits it again. Each is an undo entry, `scale price` |
| A double click on the line | not measured: it does nothing (P) |

- [ ] **Step 1: Read** section 30.7; the separator's double click stays (P) in a comment.
- [ ] **Step 2: Write the failing tests** from those rows: `TestDraggingASeparatorResizesItsTwoPanes` (the others keep their heights); `TestPanesKeepAMinimumHeight` (30 dp); `TestTheSeparatorsHitStrip` (7 dp, `row-resize`, the hover fill); `TestAPaneDragIsAnUndoEntry`; `TestPaneWeightsSurviveARebuild` (an indicator's values arrive again: the heights stay); `TestASmallerWindowKeepsEveryPane`; `TestTheSeparatorsPointer`; `TestDraggingAPanesAxisStretchesItsScale` (1.392 times for section 30.7's drag; its fit goes off and the price pane's doesn't; an undo entry `scale price`); `TestADoubleClickOnAPanesAxisFitsItAgain`; `TestPaneDragsAreNotDrawingDrags` (a Vertical line through the panes isn't moved by a press on a separator).
- [ ] **Step 3: Run** `go test ./internal/desktop/chart/ -run 'Separator|Panes|PaneWeights|ASmallerWindow|APaneDrag|APanesAxis|PaneDrags'`. Expected: FAIL.
- [ ] **Step 4: Implement,** run the package: stage 1b's pane goldens are unchanged, since the default weights are `paneStretch`'s. Expected: PASS.
- [ ] **Step 5: Commit** `git commit -m "Chart: drag the line between panes, and a pane's own price scale"`

---

### Task D67: The price scale's changes in the undo stack

**Files:**
- Modify: `internal/desktop/shell/undo.go`, `scaletoggles.go`, `scalemenu.go`, `keys.go` (`run`), `undo_test.go`, `internal/desktop/chart/input.go` (an event when a price-axis drag ends)

**Interfaces:**
- Consumes: `chart.ViewState`, `Chart.View`, `SetView` (Task D43), `viewChange`, `Shell.pushUndo`, `saveScale`.
- Produces: `func (s *Shell) viewEdit(label string, fn func())`: takes the view before, runs `fn`, and pushes an entry when the view changed. `DrawAct` `ScaleDragged` with `Before` and `After`.

Measured (12, 24.7, 24.10, 25.1): the same stack as the drawings' holds the chart's scale changes. The Undo button reads "Undo invert scale" after `⌥I`, "Undo scale price" after a drag of the price axis, "Undo zoom" after a zoom box. A drag of the time axis doesn't change the button's label, so it isn't an entry. After `⌥L`, `⌥P`, `⌥I` and the auto toggle it reads "Undo toggle log scale", "Undo toggle percentage scale", "Undo invert scale" and "Undo toggle auto scale" (measured, section 30.6). `indexed scale` and `regular scale` stand in for the menu's other two modes (P: not read).

Each of these is one entry: `⌥I`, `⌥L`, `⌥P`, the bottom bar's three toggles, the price-scale menu's rows, the price pane's `A` and `L` buttons, a finished drag of a price axis (an indicator pane's too, section 30.7), a double click on it, a pane's height dragged (Task D66). The interval's entry is Task D18b's. Undo sets the view back and saves the pane's keys as the toggle would have (`saveScale`), so the state follows; redo the same forwards. Pan, wheel zoom and time-axis drags aren't entries.

- [ ] **Step 1: Write the failing tests:** `TestInvertIsAnUndoEntry` (`⌥I`: the Undo button's tooltip is `Undo invert scale`; `⌘Z`: not inverted, and the pane's `inverted` key is as before; `⌘Y`: inverted again); `TestScalePriceIsAnUndoEntry` (a drag of the price axis: `Undo scale price`; undo restores the range and auto-scale); `TestLogAndPercentAreEntries` (`Undo toggle log scale`, `Undo toggle percentage scale`, and `Undo toggle auto scale` for the `A` button: section 30.6); `TestTheMenusRowsAreEntries`; `TestATimeAxisDragIsNot`; `TestPanAndWheelAreNot`; `TestTheNavButtonsAreNot`; `TestScaleAndDrawingEntriesShareTheStack` (a drawing, then `⌥I`, then a move: three undos go back in that order); `TestAScaleUndoAfterASymbolChangeIsDropped` (the entry belonged to other bars).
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

### Task D68b: Drawing in an indicator's pane

Overview, decision 17, measured (section 30.7): with Trendline armed, two clicks in RSI's pane made a Trendline there, belonging to RSI and moving with RSI's scale. It is in this PR because D66 gives each pane its own scale and drags. It builds on track A (PRs 1, 2, 3, 5) and tests with the Trendline; the Vertical line's case runs once PR 4 has merged, and every track B tool works in a pane through the same `Space` without a change of its own.

**Files:**
- Modify: `internal/state/state.go` (`Drawing.Pane`, its field and `clone`), `state_test.go`, `testdata/drawings-v2.json` (a Trendline with `pane`); `internal/desktop/drawings/drawing.go` (`Drawing.Pane`); `internal/desktop/chart/space.go` (a `Space` per pane), `drawlayer.go`, `draw_input.go`, `render_scene.go`, `draw_select_test.go`, `drawlayer_test.go`; `internal/desktop/shell/drawings.go`; `web/js/drawings.js` (`isShown`), `web/test/drawings.test.mjs`; `README.md` ("Desktop app (preview)")

**Interfaces:**
- Consumes: `state.Indicator.UID`, the chart's panes and their scales (Task D66), `Chart.Override`, `drawings.Build`, `HandlesOf`, `Hit`.
- Produces:

```go
// package state
type Drawing struct {
	// …
	Pane *string // "pane": the uid of the indicator whose pane the drawing is in; absent for the price pane
}
// package drawings
func (d *Drawing) Pane() string // "" for the price pane
// package chart: the space a drawing is built, hit and placed in is its pane's: that pane's rectangle and
// price scale, the shared time scale.
```

Rules:

- **Placing (measured, section 30.7).** With a tool armed, the first press in an indicator's pane starts the drawing there, and `DrawCreated` carries `pane` set to that indicator's `uid`. Prices are the indicator's values (RSI's 0 to 100). Later presses of the same drawing are read against that pane's scale wherever they land (P). Measure and Zoom in start only in the price pane (P, decision 17). An instant key (`⌥H`) over an indicator's pane places nothing until Task M2 has tried it (P, Task D31).
- **Drawing.** A drawing with `pane` is built in its pane's space, clipped to that pane, and its marks are on that pane's price axis and the time axis. It moves with that pane's scale: a drag or a double click on the pane's axis (Task D66) moves it, and the price pane's drawings don't move. A Vertical line or a Crossline's vertical part is drawn through every pane wherever it was placed (Task D30).
- **Hit, hover, select, drag** work in the drawing's own pane, with the reach of Task D18b. The magnet does nothing in an indicator's pane (P: "Snap to indicators" is off by default, measurements 24.4, and wasn't tried).
- **An indicator removed.** Its drawings stay in the file, unchanged, and aren't drawn or hit (P: not tried on TradingView). If an indicator with that `uid` comes back (the removal undone), they show again.
- **Today's browser version.** It keeps `pane`, as Task D2 keeps every field. It has nowhere to draw such a drawing, so `isShown(d)` is false for a `d.pane` that is a non-empty string, and it is neither drawn nor hit: one condition more in the design's third patch (Task D3), so decision 20 holds.
- What the app writes: `{"id": …, "type": "trend", "points": [two], "color": "#2962ff", "pane": "<the indicator's uid>"}`.

- [ ] **Step 1: Write the failing tests:** state: `TestDrawingKeepsPane` (the fixture's drawing with `pane` round-trips to the byte); `TestAPaneOfAnotherTypeStaysInExtra` (`"pane": 3`); chart: `TestAPressInAnIndicatorPanePlacesThere`, which replaces PR 2's `TestAPressInAnIndicatorPanePlacesNothing` (arm Trendline, press twice in RSI's pane: one `DrawCreated` with `pane` RSI's uid and the prices RSI's values at the presses); `TestAPaneDrawingMovesWithItsScale` (drag RSI's axis: the line's ends move by the measured rule; a price-pane line doesn't); `TestAPaneDrawingIsClippedToItsPane`; `TestAPaneDrawingIsHitInItsPane` (and not at the same height in the price pane); `TestAPaneDrawingsMarksAreOnItsAxis`; `TestNoMagnetInAnIndicatorPane`; `TestMeasureStartsOnlyInThePricePane`; `TestAPaneDrawingWithoutItsIndicatorIsntDrawn` (remove RSI: not drawn, the file unchanged; undo the removal: drawn again); shell: `TestAPaneDrawingIsSavedWithItsPane`; node: `a drawing with pane is kept and not drawn` (`isShown` false, no canvas call, `hitTest` null, and `drawingsToSave` keeps the key).
- [ ] **Step 2: Run** `go test ./internal/state/ ./internal/desktop/drawings/ ./internal/desktop/chart/ ./internal/desktop/shell/ -run 'Pane|IndicatorPane|NoMagnetIn|MeasureStartsOnly'` and `node --test web/test/drawings.test.mjs`. Expected: FAIL.
- [ ] **Step 3: Implement,** and write in the README how to draw in an indicator's pane.
- [ ] **Step 4: Run** `go test ./internal/state/... ./internal/desktop/...` and `node --test "web/test/*.test.mjs"`. Expected: PASS.
- [ ] **Step 5: Compare** with the widget with `studies=RSI%40tv-basicstudies`, 1280 × 800: a Trendline in RSI's pane, its handles and its axis labels, against section 30.7 and 25.3.
- [ ] **Step 6: Commit** `git commit -m "Draw in an indicator's pane, saved with the pane it belongs to"`

---

## Self-review notes

- **Decision 17 (measured, section 30.7):** D68b; the schema gains `pane`.
- **Spec coverage:** gap 13's chart half (D60), gap 23's price-scale menu (D61), navigation buttons (D64), `+` button (D63) and values tooltip (D65); the design's "time-axis menu" (D62); stage 1b's decision 16 (D66); the overview's decision 10 (D67). The `%`, `log`, `auto` toggles and the countdown were built in stages 1b and 1a.
- **Checked in the code:** `scale` has `Percent`, `Indexed` and `Log` modes and the chart `SetMode`, `ToggleMode`, `ToggleAutoScale`, `SetInverted`; `scaletoggles.go` has `scalePercent = "percent"` and `saveScale`; the chart's axis drags are `handleAxis`, `dragAxis` and `resetAxis`; panes have `paneStretch` and `paneHeights`, and their axes have no drag (`addInput`'s comment says so); the shell has `setUTC` and the clock's menu of two zones (`zoneUTC`, `zoneLocal`); `web/test/panekeys.test.mjs` exists.
- **Measured by PR 0 (section 30.7 to 30.9):** D59's marks and submenu, D62's submenu, D63's light fill, D64, D65 (dark), D66, D67's labels. Their first step reads section 30 and measures only what it lacks.
