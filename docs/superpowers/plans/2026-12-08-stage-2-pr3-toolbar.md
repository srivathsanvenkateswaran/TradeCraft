# Stage 2, PR 3: The Drawing Toolbar Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Build TradingView's left column: a group button per kind of tool with its flyout, tooltips that say in plain words what a tool is for, the cursors with the Eraser, and Measure's and Zoom's places, Magnet, Keep drawing, Lock, Hide and Remove.

**Architecture:** `kit.ToolButton` is the column's button with its states and its arrow strip. `shell/drawbar.go` lays the column out from the catalogue: a group shows once one of its tools is built, and a flyout lists the built ones under TradingView's section headers. The toggles write `Prefs.Draw` (per surface) or, for Keep drawing, the state's `settings.stayInDrawMode`, and reach the chart as its `DrawMode` and `Cursor`. The icons are ours, drawn to the spec's section 5.

**Tech Stack:** Go 1.27.1, `gioui.org v0.10.3`, the kit, the icon generator.

**Spec:** measurements 24.1 (column), 24.2 (button states), 24.3 (tooltips), 24.4 (flyouts), 24.8 (cursor modes), 24.9 (toggles), and 27 once Task M2 has written it; drawing-tools spec sections 1.1, 1.2, 1.12, 3 and 5; desktop design "UI building blocks". Overview: `2026-12-08-stage-2-overview.md`.

## Global Constraints

The overview's apply. For this PR:

- Branch `app/stage-2-3-toolbar`, cut from `app/stage-2-2-layer`. It runs beside track B's tool PRs and touches none of their files.
- A tool that isn't built has no row, and a group without a built tool has no button, with no gap where it would be. When this PR is built before the tool PRs, the column's first group holds only the cursors and the second only Trendline; the tests register test behaviours to see full flyouts.
- No star and no help button on a row (overview, "In and out").
- Every icon is a new SVG of ours in `internal/desktop/icons/src`, drawn from the spec's one-line depictions: 28 box, strokes of 1, hollow rings of 3 to 4 across on each point the user clicks, lines stopping at a ring's edge. Nothing is traced.
- The column's own sentences are ours: the magnet's tooltip, the toasts. TradingView's one-off bubbles ("Magnet mode is On…") aren't shown.
- Rows whose behaviour on drawings needs Task M2 (Lock, Hide, Remove, the Eraser, Keep drawing) are built from the spec's section 3 and marked (P) in a comment until section 27 exists; if it exists when the task starts, it is the source.

## Review Focus

- **A window too low for the column.** At 800 dp the column's last button ends at 695; a window 400 dp high can't hold it. Expected: the column scrolls with the wheel and the pointer's drag is never needed to reach Remove (P; TradingView's wasn't measured). Task D21 `TestALowWindowScrollsTheColumn`.
- **Hide all, forgotten.** Somebody hides all drawings, quits, and starts the app a week later with an empty-looking chart. Expected: the Hide button is shown on (the eye struck through, the dark square), and drawing a new drawing while hidden turns Hide all off (P). Task D25 `TestDrawingWhileHiddenShowsAllAgain`.
- **Remove all on a symbol with a locked drawing and an undo right after.** Expected: the locked one stays unless the switch is on, and one `⌘Z` brings back everything that went, indicators too. Task D25 `TestRemoveAllIsOneUndo`.

---

### Task D19: The column's button

**Files:**
- Create: `internal/desktop/kit/toolbutton.go`, `toolbutton_test.go`
- Modify: `internal/desktop/kit/gallery.go` (a row of tool buttons in every state), `internal/desktop/theme/` (a token for a value the tokens lack, each with its row of the "Colours" table)

**Interfaces:**
- Consumes: `kit.Area`, `kit.Tip` (`Desc`, `Side: RightOf`), `Host.Hover`, `icons.Icon`.
- Produces:

```go
// ToolButton is a button of the drawing column: an icon in a 52 × 38 dp box, and for a group or a toggle
// with a menu, a strip at its right edge that opens it.
type ToolButton struct {
	Icon   *icons.Icon
	Tip    Tip  // of the button
	ArrowTip Tip // of the strip; a zero one means no strip
	Active bool // the armed tool, or the cursor while none is armed
	On     bool // a toggle that is on
	Open   bool // its menu is open
	// …
}
func (b *ToolButton) Clicked(gtx layout.Context) bool      // the button's part
func (b *ToolButton) ArrowClicked(gtx layout.Context) bool // the strip
func (b *ToolButton) Layout(gtx layout.Context, th *Theme) layout.Dimensions
```

Measured (24.1, 24.2), dark / light:

| Part | Measure |
|---|---|
| Box | 52 × 38 dp, no gap to the next; icon 28 × 28 at 12, 5, in #b8b8b8 / #000 |
| Square behind the icon | 34 × 34 at 9, 2, corners 6 |
| Rest | no square |
| Under the pointer | #222222 / #f2f2f2 |
| `Active` | #303030 / #ebebeb; under the pointer and pressed #464646 / #dbdbdb |
| `Open` | #303030 / #ebebeb, and the strip #222222 / #f2f2f2 |
| `On` | #f2f2f2 / #222222 with the icon #000 / #fff; under the pointer #dbdbdb / #464646 |
| Strip | 11 × 34 at x 41, 2 below the top, corners 4 0 0 4; invisible until the pointer is on the button; under the pointer its own fill #222222 / #f2f2f2 |
| Chevron | 4 × 7 at x 44.5, #8c8c8c / #000; 1 dp to the right while the pointer is on the strip |
| Tooltip | to the right of the column: its left edge 4 dp from the column's (x 56), 24 dp high, centred on the button's height, with the kit's ear; the strip's tooltip the same |

A click on the strip is not a click on the button. The button and the strip are two stops for Tab; Space and Enter press the one with the focus.

- [ ] **Step 1: Write the failing tests:** `TestToolButtonSize`; `TestToolButtonStates` (the square's colour in each row of the table, both themes, read by pixel as the kit's `*_pixels_test.go` files do); `TestTheStripShowsOnHover`; `TestTheStripIsItsOwnClick` (a click at x 46: `ArrowClicked` and not `Clicked`; at x 20 the reverse); `TestNoStripWithoutAnArrowTip` (a click at x 46 is `Clicked`); `TestTheTooltipIsRightOfTheColumn` (after the hover delay the tip's left edge is 4 dp from the button's right edge and it is 24 dp high for a tip without `Desc`); `TestATipWithADescriptionHasTwoLines`; `TestToolButtonTabStops`.
- [ ] **Step 2: Run** `go test ./internal/desktop/kit/ -run 'ToolButton|TheStrip|NoStrip|TheTooltipIsRightOf|ATipWithADescription'`. Expected: FAIL.
- [ ] **Step 3: Implement.**
- [ ] **Step 4: Run** `go test ./internal/desktop/kit/... ./internal/desktop/theme/...`. Expected: PASS (`TestTokensAreTheMeasuredOnes` with any new token's row added to the measurements' "Colours").
- [ ] **Step 5: Commit** `git commit -m "Kit: the drawing column's button with its states and arrow strip"`

---

### Task D20: The icons

**Files:**
- Create: 31 files in `internal/desktop/icons/src/`: `cursor-cross.svg`, `cursor-dot.svg`, `cursor-arrow.svg`, `cursor-hline.svg`, `cursor-vline.svg`, `eraser.svg`; `tool-trend.svg`, `tool-ray.svg`, `tool-extended.svg`, `tool-hline.svg`, `tool-hray.svg`, `tool-vline.svg`, `tool-crossline.svg`, `tool-channel.svg`, `tool-fib.svg`, `tool-long.svg`, `tool-short.svg`, `tool-pricerange.svg`, `tool-daterange.svg`, `tool-datepricerange.svg`, `tool-rect.svg`, `tool-text.svg`, `tool-note.svg`; `measure.svg`, `zoom-in.svg`, `zoom-out.svg`; `magnet.svg`, `magnet-strong.svg`, `keep-drawing.svg`, `lock.svg`, `lock-open.svg`
- Modify: `internal/desktop/icons/icons_gen.go` (generated), `internal/desktop/icons/icons_test.go`, `internal/desktop/kit/gallery.go`

**Interfaces:**
- Produces: `icons.CursorCross` … `icons.LockOpen`, named by the generator from the file names, as the existing ones are. `eye.svg`, `eye-off.svg` and `trash.svg` exist and are Hide's and Remove's.

Each is drawn from its line of the spec's section 5 table and nothing else:

| Icon | Depiction (spec, section 5) |
|---|---|
| Cross, Dot, Arrow | plus with a gap; a dot; a tilted pointer |
| Horizontal cursor, Vertical cursor | a plus whose horizontal, or vertical, bar runs the box's width and whose other bar is short (ours: section 5 has no line for them) |
| Eraser | slanted eraser block |
| Trendline, Ray, Extended line | 45° line with two rings; runs past the top ring; runs past both |
| Horizontal line, Horizontal ray, Vertical line, Crossline | flat line, ring in the middle; flat line, ring at the left; upright line, ring in the middle; plus with a ring at the crossing |
| Parallel channel | two parallel slanted lines with rings |
| Fib retracement | stacked horizontal lines with rings |
| Long position, Short position | three horizontal lines with rings, a small `L` or `S` made of strokes |
| Price range, Date range, Date and price range | vertical arrow between two lines; horizontal arrow between two lines; box with crossed arrows |
| Rectangle | the shape with rings on its corners |
| Text, Note | serif T; T in a box on a ringed stem |
| Measure, Zoom in, Zoom out | ruler at 45°; magnifier with `+`; magnifier with `−` |
| Magnet, Strong magnet | horseshoe magnet; the same with two squiggles under it |
| Keep drawing | pencil with a small padlock |
| Lock, its open form | padlock closed; padlock open |

- [ ] **Step 1: Write the failing test:** `TestDrawingIconsExist` lists the 31 names and asserts each has the 28 box and a stroke of 1; `TestEveryToolHasAnIcon` is in Task D21.
- [ ] **Step 2: Draw** the files, run `go generate ./internal/desktop/icons`, add them to the gallery's icon sheet.
- [ ] **Step 3: Run** `go test ./internal/desktop/icons/...`. Expected: PASS (the generator's own tests refuse a fill or a shape it can't stroke).
- [ ] **Step 4: Look** at the gallery's sheet at 1× and 2× in both themes (`tradecraft-desktop -gallery`, or the golden of the gallery from CI): each icon reads at 28 dp at 1×, its rings are open, and none could be taken for a copy of TradingView's when the two are side by side.
- [ ] **Step 5: Commit** `git commit -m "Icons for the drawing column: cursors, the seventeen tools and the utilities"`

---

### Task D21: The column

**Files:**
- Create: `internal/desktop/shell/drawbar.go`, `drawtools.go`, `drawbar_test.go`
- Modify: `internal/desktop/shell/layout.go` (`regions.tools`, `regionsOf`, `layoutRegions`), `metrics.go` (the column's lengths beside `leftToolbarWidth` and `leftGap`), `shell.go`

**Interfaces:**
- Consumes: `kit.ToolButton`, `drawings.Catalogue`, `Built`, `Shell.armTool`, `Chart.Tool`, `Prefs.Draw.LastTool`.
- Produces:

```go
// regions gains tools: the column, and leftGap of the page colour right of it.
// toolIcon is a tool's icon and toolTip its tooltip: the name, the shortcut and the description.
func toolIcon(id string) *icons.Icon
func (s *Shell) toolTip(info *drawings.Info) kit.Tip
// groupOf is a group's built tools in TradingView's order, and the one its button shows.
func (s *Shell) groupOf(g drawings.Group) (tools []*drawings.Info, shown *drawings.Info)
```

Measured (24.1):

| Part | Measure |
|---|---|
| Column | at the window's left edge under the header and its gap, 52 dp wide, down to the window's bottom, the pane's colour (#000 / #fff), its top right corner rounded 4; 4 dp of the page colour between it and the chart. The chart and the bottom bar start at 56 dp |
| First group | 6 dp of padding above and below; one button per group with a built tool, in the order Cursors, Trend tools, Gann and Fibonacci tools, Forecasting and measurement tools, Geometric shapes, Annotation tools |
| Later groups | each starts with a line 36 × 1 at x 8, #303030 / #ebebeb, 6 dp above its first button, and ends 6 dp under its last |
| Second group | Measure, Zoom in, and Zoom out while there is a zoom to step back from, which moves what is below it down by 38 |
| Third group | Magnet, Keep drawing, Lock, Hide |
| Fourth group | Remove |

Behaviour (24.2, spec 1.1): the button of the armed tool is `Active`, and the cursor's button is while no tool is armed. A click on a group's button arms the tool it shows. A group's button shows the tool last picked from it (`Prefs.Draw.LastTool`), and at first Trendline, Fib retracement, Long position, the Shapes group's first built tool and Text, or the group's first built tool when that one isn't built. The second group's buttons are the catalogue's tools without a group (Measure, Zoom in, Zoom out), each shown while `Shell.toolShown` says so and calling `Shell.useTool` at a click, so they appear when PR 6 builds those tools and this file needs no change then. The toggles' buttons get their behaviour in Tasks D24 and D25, and one without it isn't shown. The column stays at every window width (measured, section 30.8: there at 600, 480 and 360 px; overview, decision 22). In a window too low for the column, the wheel over it scrolls it.

- [ ] **Step 1: Write the failing tests:** `TestRegionsWithTheColumn` (1280 × 800: `tools` is 0, 42, 52 × 758 and the chart's `Min.X` is 56, as is the bottom bar's); `TestTheColumnStaysInANarrowWindow` (a window 360 dp wide: `tools` is 0, 42, 52 × 758 at 800 high, and the chart starts at 56; measured, section 30.8); `TestTheColumnShowsBuiltGroupsOnly` (with only `trend` built: the cursor's button and Trendline's, and no other group's; with test behaviours for all 17: six buttons in the measured order at y 48, 86, 124, 162, 200, 238); `TestSeparatorsBetweenGroups` (a 36 × 1 line at x 8, 6 dp above the next group's first button); `TestAClickArmsTheShownTool` (the chart's `Tool()` is `trend`, the button is `Active` and the cursor's isn't; after the second press on the chart the cursor's is again); `TestEveryToolHasAnIcon` (every `Saved` tool of the catalogue and the three transient ones); `TestTheSecondGroupFollowsToolShown` (with test behaviours for `tool:measure` and `tool:zoomin` and a test action for `tool:zoomout`: Measure at y 403 less the groups that aren't there, Zoom in under it, Zoom out only while its action's `Shown` is true, which moves Magnet down by 38; a click calls `useTool`); `TestTheTooltipHasTheDescription` (Trendline's: name "Trendline", keys `⌥T`, and `Desc` the catalogue's); `TestTheGroupRemembersItsLastTool` (arm Ray through `armTool`: the Trend button shows Ray's icon and name, and a new shell on the same prefs does too); `TestALowWindowScrollsTheColumn`.
- [ ] **Step 2: Run** `go test ./internal/desktop/shell/ -run 'Regions|TheColumn|Separators|AClickArms|EveryToolHasAnIcon|TooltipHasTheDescription|GroupRemembers|ALowWindow'`. Expected: FAIL.
- [ ] **Step 3: Implement.** 1b's region tests and its goldens' chart rectangle move by 56 dp; update the numbers those tests name.
- [ ] **Step 4: Run** `go test ./internal/desktop/shell/...`. Expected: PASS. The shell's goldens are redrawn in Task D27.
- [ ] **Step 5: Commit** `git commit -m "Shell: the drawing column with a button per group of built tools"`

---

### Task D22: Flyouts

**Files:**
- Create: `internal/desktop/shell/drawflyouts.go`, `drawflyouts_test.go`
- Modify: `internal/desktop/shell/drawbar.go`, `internal/desktop/kit/menu.go` (only if a measured length below isn't what `Flyout` has)

**Interfaces:**
- Consumes: `kit.Menu` with `Flyout`, `MenuItem.Header`, `Icon`, `Keys`, `Tip`, `Picked`; `ToolButton.ArrowClicked`, `Open`.
- Produces: `func (s *Shell) flyoutItems(g drawings.Group) []kit.MenuItem`, and the cursors' and each toggle's menu through the same path.

Measured (24.4):

| Part | Measure |
|---|---|
| Card | the kit's menu surface; its left edge 1 dp right of the column (x 53); its top 6 dp above its button's top, moved up as far as needed to end at the window's bottom; as wide as its widest row |
| Padding | 6 dp above and below; rows 6 dp in from the card's sides |
| Section header | 24 dp high, text 8 dp from the row's left, 11 sp, upper case, letter spacing 0.4, #8c8c8c / #707070. Every section has one, "Lines" too |
| Tool row | 40 dp high, corners 6; icon 28 at 4 dp from the row's left; the name 4 dp after it, 14 sp, #b8b8b8 / #000 |
| Shortcut | 12 sp, #8c8c8c / #707070, with a space between keys ("⌥ T", "⌥ ⇧ R"), at the row's right; at least 24 dp after the name |
| Row under the pointer | #222222 / #f2f2f2 |
| Picked row | #f2f2f2 / #222222 with name and icon #000 / #fff: the current cursor, and the magnet's mode while the magnet is on |
| Line between sections | a block 13 dp high with a 1 dp line in its middle, #303030 / #ebebeb |
| Text row (Hide's and Remove's) | 32 dp high, the name 8 dp from the row's left |
| Switch row | the kit's 38 × 20 switch 8 dp from the row's right |

Rows are the group's built tools in the catalogue's order under their section's header; a section with no built tool has no header and no line. A click on a row arms the tool, makes it the group's shown tool and closes the flyout. Each row has the toolbar button's tooltip (name, shortcut, description), shown to the right of the flyout: the design's one addition to TradingView's toolbar. The group's button is `Open` while its flyout is.

- [ ] **Step 1: Write the failing tests,** with test behaviours for all 17: `TestTrendFlyoutRows` (LINES, Trendline `⌥ T`, Ray, Extended line, Horizontal line `⌥ H`, Horizontal ray `⌥ J`, Vertical line `⌥ V`, Crossline `⌥ C`, a line, CHANNELS, Parallel channel: and no Info line, no Pitchforks header); `TestForecastFlyoutRows` (FORECASTING, Long position, Short position, a line, MEASURERS, the three ranges: no VOLUME-BASED); `TestOnlyBuiltRows` (with `trend` and `hline` built: LINES and those two); `TestFlyoutPlace` (left edge 1 dp right of the column, top 6 dp above the button; for the last group in a low window it ends at the window's bottom); `TestRowMeasures` (40 dp, icon at 4, the shortcut 12 sp with a space between keys); `TestARowArmsItsTool` (click Ray: armed, the flyout closed, the group's button shows Ray); `TestARowHasTheToolbarsTooltip` (hover a row for the tip's delay: a tip right of the flyout with the description); `TestTheButtonIsOpenWhileTheFlyoutIs`; `TestEscClosesTheFlyout` (and the tool that was armed stays armed).
- [ ] **Step 2: Run** `go test ./internal/desktop/shell/ -run 'Flyout|OnlyBuiltRows|RowMeasures|ARowArms|ARowHas|ButtonIsOpen'`. Expected: FAIL.
- [ ] **Step 3: Implement.**
- [ ] **Step 4: Run** the shell's and the kit's tests. Expected: PASS.
- [ ] **Step 5: Commit** `git commit -m "Shell: flyouts with TradingView's sections, and a tooltip with a description on every row"`

---

### Task D23: Cursor modes and the Eraser

**Files:**
- Create: `internal/desktop/chart/cursor.go`, `cursor_test.go`, `internal/desktop/shell/drawmodes.go`, `drawmodes_test.go`
- Modify: `internal/desktop/chart/overlay.go` (`drawOverlay`'s crosshair), `input.go` (`addInput`'s pointer), `draw_input.go` (the Eraser's press), `internal/desktop/shell/drawflyouts.go`

**Interfaces:**
- Consumes: `Chart.crosshairLines`, `DrawErased`, `Prefs.Draw.Cursor`.
- Produces:

```go
type Cursor uint8
const (CursorCross Cursor = iota; CursorDot; CursorArrow; CursorHLine; CursorVLine; CursorEraser)
func (c *Chart) SetCursor(k Cursor)
func (c *Chart) Cursor() Cursor
```

Measured (24.8), and what stands in for TradingView's own pointer images:

| Mode | Pointer | Crosshair lines |
|---|---|---|
| Cross | the system's crosshair | both |
| Dot | hidden (`pointer.CursorNone`), and a dot of radius 3 dp (P) drawn at the pointer in the crosshair's colour | both |
| Arrow | the system's arrow | none |
| Horizontal cursor | the system's crosshair | the horizontal one only |
| Vertical cursor | the system's crosshair | the vertical one only |
| Eraser | hidden, and `icons.Eraser` drawn at the pointer, 28 dp (P) | both |

The axis labels follow the lines: a mode without the vertical line has no time label, one without the horizontal line no price label (P). The legend follows the pointer in every mode. Cross, Dot, Arrow and the two line cursors are kept in `Prefs.Draw.Cursor`; the Eraser isn't and a new window starts on the kept one (24.8).

The Cursors flyout (24.4): Cross, Horizontal cursor, Vertical cursor, Dot, Arrow, a line, Eraser. The current one is the picked row. The switch "Values tooltip on long press" is added by Task D65. Picking a cursor disarms a tool.

The Eraser (spec 1.2; (P) until section 27): it stays armed; a press on a drawing's body emits `DrawErased`, which the shell turns into a removal with its undo entry; a locked drawing isn't erased; a press on empty chart pans; Esc, or picking a cursor or a tool, ends it. The Cursors button is `Active` and shows the Eraser's icon while it is on.

- [ ] **Step 1: Write the failing tests:** chart: `TestCursorLines` (each mode: which of the crosshair's two lines' rects are in the overlay); `TestShapePointer` (the router's cursor per mode); `TestDotAndEraserAreDrawnAtThePointer`; `TestNoTimeLabelWithoutTheVerticalLine`; `TestTheEraserErasesOnAPress` (`DrawErased` with the id, and still `CursorEraser` after); `TestTheEraserSparesALockedDrawing`; `TestTheEraserPansOnEmptyChart`. Shell: `TestCursorsFlyout` (the six rows and the line, Cross picked); `TestPickingACursorIsKept` (Dot: `Prefs.Draw.Cursor` is `dot`, and a new shell starts on it); `TestTheEraserIsNotKept`; `TestErasingIsOneUndo` (erase two: two entries, and `⌘Z` twice brings both back); `TestEscEndsTheEraser`; `TestPickingACursorDisarms`.
- [ ] **Step 2: Run** `go test ./internal/desktop/chart/ ./internal/desktop/shell/ -run 'Cursor|DotAndEraser|NoTimeLabel|Eraser|Erasing'`. Expected: FAIL.
- [ ] **Step 3: Implement.**
- [ ] **Step 4: Run** both packages. Expected: PASS; 1a's goldens (Cross) unchanged.
- [ ] **Step 5: Commit** `git commit -m "Cursor modes Cross, Dot, Arrow, Horizontal, Vertical and the Eraser"`

---

### Task D24: Magnet and Keep drawing

**Files:**
- Modify: `internal/desktop/shell/drawmodes.go`, `drawbar.go`, `drawflyouts.go`, `drawmodes_test.go`, `view.go` (`view.Keep` from `settings.stayInDrawMode`)

**Interfaces:**
- Consumes: `Chart.SetDrawMode`, `DrawMode.Magnet`, `DrawMode.Keep`, `Prefs.Draw.Magnet`, `MagnetMode`, `Shell.update`, `state.Settings.StayInDrawMode`.
- Produces: `func (s *Shell) drawMode() chart.DrawMode`, called in `sync` and after every toggle.

Measured (24.3, 24.4, 24.9, 25.1):

- **Magnet's button** toggles the magnet and keeps the mode. Its icon is `icons.Magnet` in the weak mode and `icons.MagnetStrong` in the strong one. Its tooltip is a sentence of ours on two lines with the hint `⌘` (Ctrl off the Mac): what the magnet does, and that holding the key turns it the other way for one point. A first start has the magnet off with Strong as the mode.
- **Magnets menu:** Weak magnet and Strong magnet, 40 dp rows with their icons. A click turns the magnet on in that mode and closes the menu. The row of the current mode is the picked row while the magnet is on; neither is while it is off. "Snap to indicators" isn't shown.
- **Keep drawing** is a toggle with the tooltip "Keep drawing" and no menu. It writes `settings.stayInDrawMode` with one `Shell.update`, which isn't an undo entry, and today's browser version reads the same key. The button follows the state, so a change made in the browser shows here.
- **What they do** is Tasks D7 and D13's: a point snaps as 25.1 says, and with Keep the tool stays armed after a drawing.

- [ ] **Step 1: Write the failing tests:** `TestMagnetToggles` (the button is `On`, `Prefs.Draw.Magnet` true, the chart's mode has it); `TestMagnetStartsOffAndStrong`; `TestMagnetsMenu` (two rows; with the magnet off none is picked; a click on Weak magnet: on, weak, the menu closed, the button's icon is `icons.Magnet`; reopened, Weak magnet is picked); `TestMagnetTooltipIsOurs` (two lines, the hint `⌘` on darwin and `Ctrl` on windows, and none of TradingView's sentence's first five words in order); `TestKeepDrawingWritesTheSetting` (one `Update`; the state's `settings.stayInDrawMode` is true; no undo entry); `TestKeepDrawingFollowsTheState` (a patch from "browser" turns the button on); `TestKeepDrawingKeepsTheToolArmed` (two trendlines with four presses).
- [ ] **Step 2: Run** `go test ./internal/desktop/shell/ -run 'Magnet|KeepDrawing'`. Expected: FAIL.
- [ ] **Step 3: Implement.**
- [ ] **Step 4: Run** the package. Expected: PASS.
- [ ] **Step 5: Commit** `git commit -m "Magnet with its two modes, and Keep drawing on the column"`

---

### Task D25: Lock, Hide and Remove

**Files:**
- Modify: `internal/desktop/shell/drawmodes.go`, `drawbar.go`, `drawflyouts.go`, `drawmodes_test.go`, `drawings.go`, `undo.go` (`undoEntry.Indicators`), `prefs.go` (`DrawPrefs.RemoveLocked`, "removeLocked"), `internal/desktop/chart/study.go` (`Chart.HideStudies bool`)

**Interfaces:**
- Consumes: `DrawMode.LockAll`, `HideAll`; `Shell.editDrawings`; `Shell.changeIndicators`; `kit.MenuItem.Trailing` (`TrailingSwitch`).
- Produces: `func (s *Shell) removeAll(drawingsToo, indicatorsToo bool)`; `undoEntry.Indicators *[2][]state.Indicator` (the pane's indicators before and after, which undo and redo write back with the drawings in the same update).

From the spec's section 3 and measurements 24.3, 24.4 and 24.9; the rows marked (P) are what Task M2 checks:

- **Lock.** A toggle: tooltip "Lock drawings and indicators", and "Unlock drawings and indicators" while on, when the icon is the closed padlock. It sets `Prefs.Draw.LockAll` and the chart's `LockAll`: every drawing can be selected, none moves, none shows handles (25.1's locked drawing). No menu and no strip (overview, decision 8).
- **Hide.** A toggle: "Hide all drawings" with the keys `⌘ ⌥ H`, and "Show all drawings" while on, when the icon is the struck-through eye. Its menu "Hide options": Hide drawings, Hide indicators, Hide all, 32 dp text rows. A row sets `Prefs.Draw.HideMode` and turns the toggle on (P, as the Magnets rows do). While on, `drawings` hides every drawing (`DrawMode.HideAll`: none is built, none can be hit), `indicators` sets `Chart.HideStudies` (the studies and their panes aren't drawn; nothing is written to the state), `all` both. A drawing placed while drawings are hidden turns the toggle off (P).
- **Remove.** A click removes every drawing of the symbol on screen at once, in one update and one undo entry labelled `remove all drawings`. Its menu "Remove options": "Remove N drawings", "Remove N indicators", "Remove N drawings & N indicators" with live counts and the singular for 1 ("Remove 0 drawings", "Remove 1 indicator", as measured), a line, and the switch "Always remove locked drawings" (off; `Prefs.Draw.RemoveLocked`). A locked drawing survives unless the switch is on (P). The rows that remove indicators carry the pane's indicators in the same undo entry.
- **No confirmation** anywhere (design, "Undo instead of confirm()").

- [ ] **Step 1: Write the failing tests:** `TestLockAll` (the button is `On` with the closed padlock and the "Unlock…" tooltip; a drag on a drawing pans; the pref is kept over a restart); `TestLockHasNoMenu` (no strip: a click at x 46 toggles); `TestHideAll` (the layer builds nothing; a press where a drawing was selects nothing; the tooltip is "Show all drawings"; kept over a restart with the button shown on); `TestHideOptions` (three rows; Hide indicators: the chart's `HideStudies` is true and the drawings still show; the state's indicators are untouched); `TestDrawingWhileHiddenShowsAllAgain`; `TestRemoveAll` (three drawings: one `Update`, an empty list for the symbol, the other symbol's untouched); `TestRemoveAllSparesLocked` (and takes it with the switch on); `TestRemoveOptionsCount` ("Remove 3 drawings", "Remove 1 indicator", "Remove 3 drawings & 1 indicator"; after one removal the open menu says 2); `TestRemoveAllIsOneUndo` (the third row, then `⌘Z`: the drawings and the indicator are back in one `Update`); `TestTheSwitchIsKept`.
- [ ] **Step 2: Run** `go test ./internal/desktop/shell/ -run 'LockAll|LockHas|HideAll|HideOptions|DrawingWhileHidden|RemoveAll|RemoveOptions|TheSwitchIsKept'`. Expected: FAIL.
- [ ] **Step 3: Implement.**
- [ ] **Step 4: Run** the shell's and the chart's tests. Expected: PASS.
- [ ] **Step 5: Commit** `git commit -m "Lock, Hide and Remove on the column, with Hide's and Remove's menus"`

---

### Task D26: The column's keys

**Files:**
- Modify: `internal/desktop/shell/keys.go` (`bindings`: `cmdHideAll`), `drawkeys.go`, `drawkeys_test.go`, `cmd/tradecraft-desktop/keys_test.go`

**Interfaces:**
- Consumes: `bindings`, `command`, `run`; the catalogue's arm keys (Task D16).
- Produces: `cmdHideAll` on `key.ModShortcut | key.ModAlt` + `H`.

`⌘⌥H` toggles Hide (spec 3, measurements 12 and 24.3). Stage 1b's decision 19 left the macOS menu's "Hide Others" without that key so that it is free here; this task checks that it reaches the window. The arm keys `⌥T`, `⌥F` and `⌥⇧R` already come from the catalogue as each tool is built; this task tests the three together and their printing: glyphs on a Mac (`⌥T`), `Alt + T` elsewhere, as `kit.Shortcut.Label` prints; a flyout row prints the parts with a space between them (`⌥ T`), from `kit.Shortcut.Parts`. In the page, `⌘⌥H` is `Web: true` and Task D69 finds out whether a Mac's browser gets it.

- [ ] **Step 1: Write the failing tests:** `TestHideAllKey` (`⌘⌥H` toggles the button; again, back); `TestArmKeys` (with the three tools registered: each key arms its tool; with `⇧` missing, `⌥R` still resets the view and doesn't arm Rectangle); `TestToolKeysArePrintedPerSystem` (`Config.GOOS` "windows": the Trendline tooltip's keys read `Alt + T`); `TestNoToolKeyWhileTyping`; `TestHeldArmKeyArmsOnce`; in `cmd/tradecraft-desktop/menu_test.go`: `TestHideOthersHasNoKey` (new: no item of the menu that `macmenu` builds has `h` with `⌥⌘`).
- [ ] **Step 2: Run** `go test ./internal/desktop/shell/ ./cmd/tradecraft-desktop/ -run 'HideAllKey|ArmKeys|ToolKeys|NoToolKey|HeldArmKey|HideOthers'`. Expected: FAIL for `TestHideAllKey`; the others may pass already, which is what they are there to keep.
- [ ] **Step 3: Implement.**
- [ ] **Step 4: Run** both packages. Expected: PASS.
- [ ] **Step 5: Commit** `git commit -m "Keys for the drawing column: the tools' shortcuts and Hide all"`

---

### Task D27: Golden images and the comparison

**Files:**
- Create: `internal/desktop/shell/golden_cases_drawbar_test.go`, and the images under `internal/desktop/shell/testdata/golden/` and `internal/desktop/kit/testdata/golden/`
- Modify: `internal/desktop/shell/golden_test.go` (the poses), `docs/superpowers/specs/tradingview-ui-measurements.md` (a subsection "The drawing column beside tradingview.com")

**Interfaces:**
- Consumes: `addGoldenScenes` (Task D18).

Scenes, each in both themes at 1× and 2×, with test behaviours for all 17 tools so that the flyouts are whole: `drawbar` (the window as it starts, the pointer rested on Trendline's button with its two-line tooltip); `drawbar-armed` (Trendline armed, the pointer on the Trend group's strip); `drawbar-trend` (the Trend flyout, the pointer on Horizontal line, its tooltip to the right); `drawbar-forecast`; `drawbar-cursors` (Dot picked); `drawbar-toggles` (Magnet on in the strong mode, Keep drawing on, Lock on, Hide on); `drawbar-remove` (the Remove menu with counts, the switch on). Every 1b golden of the whole window is redrawn with the column and the header's two buttons.

- [ ] **Step 1: Add** the scenes and their poses; push; take the images from `golden-diff`; look at each; commit them.
- [ ] **Step 2: Compare** with tradingview.com, not signed in, 1280 × 800, both themes, one state at a time (the column at rest; a button under the pointer; the Trend tools flyout; the Cursors flyout; the Magnets menu; the Remove menu): positions and sizes by number against 24.1 to 24.4, colours by value, the picture by eye. Our flyouts are shorter (built tools only) and have no star or help button; everything else that differs is fixed or written into the pull request's description with its reason, and into the new subsection.
- [ ] **Step 3: Commit** `git commit -m "Golden images for the drawing column, and what still differs from tradingview.com"`

---

### Task D27a: The README

**Files:**
- Modify: `README.md` ("Desktop app (preview)", "Limits", "Where it's going")

- [ ] **Step 1: Write.** "Desktop app (preview)" gets a "Drawing toolbar" part: the groups and their flyouts, that a tooltip says what each tool is for, the cursors and the Eraser, Magnet (with what weak and strong mean, in a line), Keep drawing, Lock, Hide, Remove and that undo brings removed drawings back. It lists the tools that are built at the time of writing and says the rest of the seventeen follow. "Limits": no favourites, no object tree.
- [ ] **Step 2: Check** each key and each name the text gives against the app.
- [ ] **Step 3: Commit** `git commit -m "README: the drawing toolbar"`

## Self-review notes

- **Measurements used:** 24.1 every row but AI range (TradingView's service) and the bottom's empty group; 24.2 every state; 24.3's rows for the buttons that are built; 24.4's card, header, row, shortcut, picked row, line, text row and switch rows; 24.8's table; 24.9's first four rows. 24.5 (favourites) is stage 7.
- **Checked in the code:** `metrics.go` has `leftToolbarWidth = 52` and `leftGap = 4` unused; `regionsOf` builds from the right and has no left part; `kit.Menu.Flyout` exists with 40 dp icon rows, a 24 dp header, a 13 dp line and `MenuItem.Tip` shown beside the menu; `MenuItem.Picked` is the dark row; `TrailingSwitch` exists; `eye.svg`, `eye-off.svg` and `trash.svg` exist; `railMinWindow` is 601.
- **Depends on PR 0** for what Lock, Hide, Remove and the Eraser do to drawings. Without section 27 the spec's section 3 stands and each rule above marked (P) says so in a comment.
