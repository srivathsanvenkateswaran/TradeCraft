# Stage 2, PR 5: The Selected Drawing's Toolbar, Dialog and Menu Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Let a selected drawing be changed: the floating toolbar with its colour, width, style and font-size controls, Settings, Lock and Remove; the settings dialog with its tabs; and the right-click menu on a drawing.

**Architecture:** The toolbar and the dialog render data. Each tool's `Behaviour.Toolbar` lists its controls and `Behaviour.Settings` its tabs and rows, each naming the key it writes (`color`, `style.width`, `inputs.risk`); `shell/drawstyle.go` reads and writes those keys on a `state.Drawing`. A change in the toolbar is one `editDrawings`. The dialog and the opacity slider show their changes at once through `Chart.Override`, a copy the chart draws in place of the saved drawing, and write once at Ok or at the slider's release. The kit gains what TradingView's popups have and stage 1b left out: a floating card with a grip, a slider, and the colour popup's lower half.

**Tech Stack:** Go 1.27.1, `gioui.org v0.10.3`, the kit.

**Spec:** measurements 25.2 (the toolbar), 25.5 (the dialog), 8.4 (the colour popup), 10 (right-click menus), 26 and 27 once PR 0 has them; drawing-tools spec section 2. Overview: `2026-12-08-stage-2-overview.md`.

## Global Constraints

The overview's apply. For this PR:

- Branch `app/stage-2-5-selected`, cut from `app/stage-2-3-toolbar`: track A's second.
- The toolbar is not a popup of the kit's `Host`: a host popup takes Esc and stops the shell's keys (`readKeys` reads nothing while `Host.Any()`), and `⌫` must still remove the drawing while the toolbar shows. It is laid out by the shell over the chart. Its menus and the colour popup are host popups that hang from its buttons.
- This PR names no tool. A control or row kind that no merged tool uses yet is still built and tested with a test behaviour, because the tool PRs on track B rely on it.
- Not built, and so not shown (overview, "In and out" and decision 13): More, the Template select, the Visibility tab, the rename pencil, "Create limit order", "Anchor drawing" (measured, section 30.5: it pins a Text to its place on the screen while the chart pans and zooms, one undo entry `anchor objects`; it needs a screen place in the schema, which stage 2 doesn't add).
- A button's tooltip is TradingView's name for it ("Line tool colors", "Line tool width", "Style", "Settings", "Lock", "Remove"), which each `Control.Name` carries.

## Review Focus

- **The drawing goes while something hangs from it:** removed by undo, by the other window, or by a symbol change, with the dialog, the colour popup or a menu open. Expected: what hangs from it closes, nothing is written, and no later Ok writes a drawing that isn't there. Task D37 `TestTheDialogClosesWhenItsDrawingGoes`, Task D35 `TestThePopupClosesWhenTheSelectionGoes`.
- **A drag of the opacity slider or the width's stepper.** Expected: the chart follows every step and the state is written once, at the end. Task D34 `TestTheSliderWritesAtItsRelease`.
- **Cancel after ten changes in the dialog.** Expected: the drawing is as it was, to the byte, and the undo stack has no new entry. Task D37 `TestCancelWritesNothing`.
- **Ok after three changes, then `⌘Z`.** Expected: only the last change goes back, as TradingView's dialog makes each change its own entry (measured, section 30.6). Task D37 `TestUndoAfterOkTakesBackOneChange`.

---

### Task D33: A floating card with a grip, and a slider

**Files:**
- Create: `internal/desktop/kit/floating.go`, `slider.go`, and their `_test.go`
- Modify: `internal/desktop/kit/gallery.go`

**Interfaces:**
- Produces:

```go
// Floating is a card that floats over the window's content and is moved by the grip at its left.
// It is laid out by its owner, not by the Host.
type Floating struct {
	Content layout.Widget // right of the grip, 38 dp high
	// …
}
// Layout draws the card with its top left corner at `at`, kept inside `within`, both in px of the window.
func (f *Floating) Layout(gtx layout.Context, th *Theme, at image.Point, within image.Rectangle) layout.Dimensions
// Moved is where a drag of the grip has put the card, once per frame while it moves.
func (f *Floating) Moved(gtx layout.Context) (at image.Point, ok bool)
func (f *Floating) Rect() image.Rectangle

// Slider is a value from 0 to 1 on a track.
type Slider struct{ Value float32 /* … */ }
func (s *Slider) Changed(gtx layout.Context) bool  // while it is dragged, and for a step by the arrow keys
func (s *Slider) Released(gtx layout.Context) bool // the drag ended, or a key stepped it
func (s *Slider) Layout(gtx layout.Context, th *Theme, width unit.Dp) layout.Dimensions
```

Measured (25.2, 24.5): the card is 38 dp high, #131313 / #fff, corners 6, shadow `0 0 2px #000, 0 3px 9px #000` / `0 0 2px #dbdbdb, 0 3px 9px #ebebeb`. The grip is 24 × 38 at the left with 2 × 3 dots in a box of 8 × 12, 8 dp from the left and 13 from the top, #555555 / #b8b8b8; the pointer over it is `grab`. The slider's track is 169 × 10 (8.4); its thumb and colours are section 26's rows, and until they exist the kit's switch colours stand in (P).

- [ ] **Step 1: Write the failing tests:** `TestFloatingCard` (38 dp high, the grip's dots where measured, the fill and corner by pixel in both themes); `TestTheGripMovesTheCard` (a drag of the grip by 100, 40: `Moved` reports the new corner; a drag on the content doesn't move it); `TestFloatingStaysWithin` (dragged past `within`'s right edge: it stops with its right edge on it); `TestFloatingTakesThePointer` (a press on the card doesn't reach a handler under it); `TestSliderDrag` (a press at 25% of the track: `Value` 0.25 and `Changed`; the release: `Released`); `TestSliderKeys` (Right adds 0.01, with Shift 0.1; `Changed` and `Released` in the same frame); `TestSliderClamps`.
- [ ] **Step 2: Run** `go test ./internal/desktop/kit/ -run 'Floating|TheGrip|Slider'`. Expected: FAIL.
- [ ] **Step 3: Implement.**
- [ ] **Step 4: Run** the package. Expected: PASS.
- [ ] **Step 5: Commit** `git commit -m "Kit: a floating card moved by its grip, and a slider"`

---

### Task D34: The colour popup's lower half

**Files:**
- Modify: `internal/desktop/kit/palette.go`, `palette_test.go`, `palette_pixels_test.go`, `gallery.go`

**Interfaces:**
- Consumes: `Slider`, `TextField`, the grid stage 1b built.
- Produces:

```go
// Palette gains:
//   Opacity bool           // the row of own colours and the opacity slider under the grid
//   Alpha   uint8          // the opacity, 0 to 255; Value's own alpha isn't looked at
//   Custom  []color.NRGBA  // the user's own colours, in the row after the "+"
//   Line    bool           // for a line: "Thickness" and "Line style" under that
//   Width   int            // 1 to 4
//   Dash    int            // 0 solid, 1 dashed, 2 dotted
func (p *Palette) Added(gtx layout.Context) (color.NRGBA, bool) // a colour typed after "+"
func (p *Palette) AlphaChanged(gtx layout.Context) (alpha uint8, done bool, ok bool) // done at the slider's release or the field's Enter
func (p *Palette) WidthPicked(gtx layout.Context) (int, bool)
func (p *Palette) DashPicked(gtx layout.Context) (int, bool)
```

Measured (8.4, 25.2): the card is 250 dp wide (248 on the widget); with `Opacity` it is 318 high. Under the grid: a line of 1 dp, #464646 / #dbdbdb, 12 dp under the last row; a row with a "+" in a 17 dp box, whose tooltip is "Add custom color", and after it the own colours as swatches of the grid's size; "Opacity" in 12 sp, #8c8c8c, over the slider of 169 × 10 and a field with "%" of 47 × 26. With `Line`, under that: "Thickness", four choices of 57 × 32 showing a line of 1, 2, 3 and 4; "Line style", three of 76 × 32: line, dashed, dotted; the card is then 436 high. A click on a swatch picks and leaves the popup open, as stage 1b's does.

Measured, section 30.3, the lower half's details: "Opacity" 12/14 sp, #8c8c8c / #707070, at 12, 256; the track 169 × 10 at 12, 282, radius 5, a checker on #000 / #fff under a gradient from transparent to the colour, with a 1 dp line in the colour, radius 4; the thumb a 12 dp circle with a 2 dp line, #000 with a #fff line / #fff with a #000 line, shadow `0 1px 2px rgba(0, 0, 0, 0.5)`, its left at the value's percent of 157 dp; the field 47 × 26 at 189, 274, radius 4, a 1 dp line #555555 / #dbdbdb, 14/24 sp #dbdbdb / #000, right-aligned with padding 0 14 0 5, then "%". The "+" is 17 × 17, radius 2, its plus two 1 dp bars 13 long in #dbdbdb (dark). The opacity is the colour's alpha.

The "+" opens a colour picker in the same card, in place of its content (measured, section 30.3; overview, decision 14): the card is 248 × 246; at 12, 12 a row 26 high with a 26 × 26 swatch of the current colour (radius 4), a "#" and a hex field 68 × 26 (radius 4, a 1 dp #2962ff line while it has the keyboard, 14 sp #dbdbdb, holding the colour without "#"), and "Add" at the right, 42 × 28, radius 8, #f2f2f2 with black 14 sp text; under it a saturation and brightness square 200 × 184 at 12, 50, radius 2, in the hue, with a 14 dp ring of a 2 dp white line on the colour; at 219, 50 a hue strip 17 × 184, radius 2, red to red from the top, with a 21 × 9 marker of a 2 dp white line, radius 2. The field takes `#rrggbb` or `rrggbb` and refuses anything else with its `Invalid` ring; the square and the strip set it as they are dragged. Add (or Enter in the field) sets the colour, closes the popup, and adds it to `Custom`; a new custom swatch stands before the "+" and is shown picked.

- [ ] **Step 1: Write the failing tests:** `TestPaletteWithOpacityIs318High`; `TestPaletteLowerHalfMeasures` (the line 12 dp under the grid, the "+" box of 17, the slider 169 × 10, the field 47 × 26); `TestOpacityDrag` (dragging the slider to its middle: `AlphaChanged` gives 128 with `done` false on the way and true at the release; the field reads `50`); `TestOpacityTyped` (`35` and Enter: alpha 89, `done`); `TestAddACustomColour` (click "+": the picker is in the same card, 248 × 246, its field holding the colour; type `ff8800`, click Add: `Added` gives the colour and the popup is closed; with `Custom` set to it, it is a swatch before the "+", picked); `TestThePickerMeasures` (the swatch, the field, Add, the square and the strip at section 30.3's places and sizes); `TestTheSquareAndTheStripSetTheField` (a drag to the square's top right corner with the strip at its top gives `ff0000`); `TestABadHexIsRefused`; `TestOpacityLooksAsMeasured` (the track, the thumb and the field in both themes, section 30.3); `TestThicknessAndStyle` (with `Line`: four and three choices, the current ones marked; a click reports through `WidthPicked` and `DashPicked`); `TestPaletteWithoutOpacityIsAsBefore` (stage 1b's size and its goldens unchanged).
- [ ] **Step 2: Run** `go test ./internal/desktop/kit/ -run 'Palette|Opacity|CustomColour|Picker|SquareAndTheStrip|BadHex|Thickness'`. Expected: FAIL.
- [ ] **Step 3: Implement.**
- [ ] **Step 4: Run** the package. Expected: PASS.
- [ ] **Step 5: Commit** `git commit -m "Kit: own colours, opacity, thickness and line style in the colour popup"`

---

### Task D35: The toolbar

**Files:**
- Create: `internal/desktop/shell/drawtoolbar.go`, `drawstyle.go`, `drawtoolbar_test.go`, `drawstyle_test.go`, `internal/desktop/icons/src/style-line.svg`, `style-text.svg`, `style-fill.svg`
- Modify: `internal/desktop/shell/layout.go` (`layoutRegions` lays the toolbar out after the chart), `shell.go`, `exit_test.go` (`hasDrawToolbar = true`), `internal/desktop/icons/icons_gen.go`

**Interfaces:**
- Consumes: `kit.Floating`, `Palette`, `Menu`, `drawings.Control`, `Behaviour.Toolbar`, `Chart.Selected`, `Chart.Override` and `ClearOverride` (Task D11), `Shell.editDrawings`, `Prefs.Draw.ToolbarAt`, `Prefs.Draw.Colors`.
- Produces:

```go
// styleValue reads the key a control or a row names from a drawing, with the tool's default when it isn't saved.
func styleValue(d *drawings.Drawing, key string) any // color.NRGBA, float64, string or bool
// setStyle writes it. A value equal to what an absent key reads as is still written: the user chose it.
func setStyle(raw *state.Drawing, key string, v any)
```

Keys: `color`, `text`, `target`, `style.width`, `style.dash`, `style.fill`, `style.textColor`, `style.fontSize`, `style.stopColor`, `style.targetColor`, `inputs.accountSize`, `inputs.lotSize`, `inputs.risk`, `inputs.riskUnit`, `inputs.leverage`, `inputs.qtyPrecision`, `points.N.price`, `points.N.time`. A colour is written with `drawings.FormatColor`. The first write of `color` on a drawing whose `style.fill` isn't saved also writes the fill it had (overview, decision 5).

Measured (25.2):

| Part | Measure |
|---|---|
| Place | its left edge on the window's middle, its top 10 dp under the chart's top, until the grip moves it; then where `Prefs.Draw.ToolbarAt` says, kept inside the chart's rectangle |
| Icon button | 38 × 38, icon 28 at 5, 5, #b8b8b8 / #000; under the pointer a 34 × 34 square with corners 6 (#f2f2f2 light; the dark one is the column's #222222 until compared) |
| Colour button | 38 × 38: a 16 dp icon at 11, 7 and under it a bar 22 × 4 with corners 2 in the colour; for a control over several colours the bar is their gradient |
| Width button | 70 wide: a line 18 long as thick as the width, 7 dp, then "2px" in 14 sp; padding 11 11 11 10. A tool may ask for the 38 dp form without the number (`Control.Kind` `WidthMenuNarrow`) |
| Tooltip | the control's name above it, 2 dp over the card |
| Popups | open 2 dp under the card, their left edge on the button's |
| Width menu | 80 wide, rows 32: a line 18 long at 13 dp, then 1px, 2px, 3px, 4px; the current row picked |
| Style menu | 138 wide, rows 32: a line sample 28 at 8 dp, the name at 40 dp: Line, Dashed line, Dotted line |
| Font size menu | 49 wide, rows 32: 8, 10, 11, 12, 14, 16, 18, 20, 22, 24, 28, 32, 40 |
| Colour popup | Task D34's with `Opacity` |

Order, left to right: the grip; the tool's `Toolbar` controls; Settings (`icons.Settings`); Lock; Remove (`icons.Trash`). It shows while a drawing is selected and no drawing is being placed. Each pick is one `editDrawings`, one undo entry (measured, section 30.6), labelled as TradingView's stack does: `change line tool(s) color` for a colour, `change line tool(s) line style` for a style, `change <name>` for the rest (P: not read); the opacity slider shows its steps through `Chart.Override` and writes at `done`. A colour added with "+" is appended to `Prefs.Draw.Colors`.

- [ ] **Step 1: Write the failing tests,** with a selected Trendline and with test behaviours that use every control kind: `TestToolbarShowsForTheSelection` (and goes when nothing is selected, and while a tool is placing); `TestToolbarPlace` (in a 1280 × 800 window: left edge at 640, top 10 dp under the chart's); `TestToolbarButtonsFollowTheTool` (Trendline: grip, Line tool colors, Line tool text colors, Line tool width, Style, Settings, Lock, Remove, 360 dp wide as measured; a tool without a text control: one button less); `TestAColourPickWritesOnce` (open the popup, click #f23645: one `Update`, the drawing's `color` is `#f23645`, an undo entry `change trendline`, and the popup is still open); `TestTheBarShowsTheColour`; `TestWidthMenu` (pick 4px: `style.width` is 4; the button reads `4px`); `TestStyleMenu` (`style.dash` is `dashed`); `TestFontSizeMenu`; `TestOpacityWritesRGBA` (50%: `color` is `rgba(41, 98, 255, 0.5)`); `TestTheSliderWritesAtItsRelease` (ten steps: the chart's override changes ten times, one `Update` at the release); `TestTheFirstColourChangeKeepsTheFill` (a rectangle-like test tool without a saved fill: after a line colour pick the state has `style.fill` at the old colour's default alpha); `TestDraggingTheToolbarIsKept` (`Prefs.Draw.ToolbarAt`, and a new shell puts it there); `TestThePopupClosesWhenTheSelectionGoes`; `TestStyleValueDefaults` and `TestSetStyleKeepsUnknownKeys`; `TestBackspaceStillRemovesWithTheToolbarShown`.
- [ ] **Step 2: Run** `go test ./internal/desktop/shell/ -run 'Toolbar|ColourPick|TheBar|WidthMenu|StyleMenu|FontSize|Opacity|TheSlider|FirstColourChange|ThePopupCloses|StyleValue|SetStyle|BackspaceStill'`. Expected: FAIL.
- [ ] **Step 3: Draw** the three icons (a pencil, a serif T, a bucket, each leaving the bottom 6 dp of the 16 dp box free for the colour bar), generate, implement.
- [ ] **Step 4: Run** `go test ./internal/desktop/...`: every `TestExit…` that has merged now runs its style check. Expected: PASS.
- [ ] **Step 5: Commit** `git commit -m "The selected drawing's toolbar: colours with opacity, width, style and font size"`

---

### Task D36: Lock and Remove on a drawing

**Files:**
- Modify: `internal/desktop/shell/drawtoolbar.go`, `drawtoolbar_test.go`

**Interfaces:**
- Consumes: `state.Drawing.Locked`, `Shell.removeSelectedDrawing`, `icons.Lock`, `icons.LockOpen`.
- Produces: `func (s *Shell) setLocked(id string, on bool)`.

Measured (25.1, 25.2): the toolbar's Lock becomes Unlock, shown pressed, while the drawing is locked; a locked drawing can be selected, shows no handles, and a drag on it pans. Locking writes `"locked": true`; unlocking removes the key, so that a drawing that was never locked has none. Each is one update with the label `lock <name>` or `unlock <name>`. Remove removes the drawing, as `⌫` does, with the label `remove <name>`. A locked drawing can be removed from its own toolbar and by `⌫` (P; Task M2's row).

- [ ] **Step 1: Write the failing tests:** `TestLockADrawing` (click Lock: one `Update`, `locked` true; the button's tooltip is "Unlock" and it is shown `On`; the chart draws no handles; a drag pans); `TestUnlockRemovesTheKey`; `TestLockIsOneUndo` (measured, section 30.6: `lock trendline`, and `unlock trendline` for the reverse); `TestRemoveFromTheToolbar` (the drawing is gone, the toolbar too, one undo entry); `TestALockedDrawingStillOpensInTheBrowser` (the saved JSON has `locked: true` and every other key it had).
- [ ] **Step 2: Run** `go test ./internal/desktop/shell/ -run 'LockADrawing|Unlock|LockIsOneUndo|RemoveFromTheToolbar|ALockedDrawing'`. Expected: FAIL.
- [ ] **Step 3: Implement.**
- [ ] **Step 4: Run** the package. Expected: PASS.
- [ ] **Step 5: Commit** `git commit -m "Lock and remove a drawing from its toolbar"`

---

### Task D37: The settings dialog

**Files:**
- Create: `internal/desktop/shell/drawsettings.go`, `drawsettings_test.go`
- Modify: `internal/desktop/shell/drawtoolbar.go` (the Settings button), `shell.go`

**Interfaces:**
- Consumes: `kit.Dialog` (`NoScrim`, `KeepTop`), `Tabs`, `Checkbox`, `Select`, `TextField` (`Numeric`, `Stepper`), `Swatch`, `SwatchLine`, `Palette` (`Line`), `drawings.Tab`, `Row`, `Behaviour.Settings`, `styleValue`, `setStyle`, `Chart.Override`.
- Produces: `func (s *Shell) openDrawSettings(id string)`.

Measured (25.5):

| Part | Measure |
|---|---|
| Card | 380 dp wide (457 for a tool with a `RowLevels`), in the window's middle; as high as its rows, at most the window's height less 40, where the content scrolls |
| Header | 68 high: the tool's name in 600 20 sp at 20, 20; the close button |
| Tabs | the kit's underlined tabs, 600 16 sp, 24 dp apart |
| Content | padding 16 20; a row 50 high (a 34 dp control with 8 above and below); a `RowHeader` 32 high, 11 sp upper case, #8c8c8c |
| A row | the name in 14 sp at the left; the controls start at one x, 20 dp after the widest name of the tab |
| Checkbox | 18 × 18, its name 8 dp after it |
| Select | 180 × 34, or 100 × 34 for one whose options are all under 8 characters |
| Colour and width button (`RowLine`) | 75 × 34: `kit.SwatchLine`, which opens the popup with `Line` |
| Colour button (`RowColor`, `RowCheckColor`) | 34 × 34: `kit.Swatch`, the popup with `Opacity` |
| Number field (`RowNumber`) | 70 × 34 with step buttons |
| Text field (`RowText`) | 334 × 94, or 334 × 166 when the tab has no other row; placeholder "Add text" |
| `RowPoint` | the row's `Label` (`#1`), then the fields its `Part` names: `PointBoth` a price field and a bar-number field, `PointPrice` the price field alone (a Horizontal line's), `PointBar` the bar-number field alone (a Vertical line's). `Options` isn't read for it |
| Foot | "Cancel" and "Ok" at the right, the kit's dialog buttons; no Template select |

Behaviour: the title is the tool's name. The tabs are `Behaviour.Settings` in order; the dialog opens on the tab last used for that tool in this window. Every change shows on the chart at once through `Chart.Override` and nothing is written. Ok writes the drawing once and closes; it pushes one undo entry per control changed, in the order they were changed (`editSteps`, Task D18b), labelled as TradingView's stack names them, `change <name> <what>` ("change trendline middle point visibility"), so that `⌘Z` after Ok takes back the last change only (measured, section 30.6: each change in TradingView's dialog is an entry the moment it is made, and Ok adds none). Cancel, the close button, Esc and a symbol change close it and clear the override. Enter in a field applies the field; Enter elsewhere is Ok. A `RowPoint`'s bar number is the chart's own index as TradingView numbers it (measured, section 30.4): the bar that was last when the symbol was loaded is 299, older bars count down from it (below 0 past the 300th), and newer ones up; the shell keeps the last bar's index at load to number from. A number past the last bar is a whole step past it.

- [ ] **Step 1: Write the failing tests,** with a test behaviour that has every row kind in three tabs: `TestDialogOpensFromTheToolbar` (title, tabs, 380 dp wide); `TestRowsStartAtOneX`; `TestEachRowKind` (the measured sizes of the seven controls); `TestAPointRowOfOnePart` (a `RowPoint` with `PointPrice` shows the price field and no bar number, one with `PointBar` the bar number and no price, and an edit of either keeps the other coordinate as saved); `TestAChangeShowsAtOnceAndWritesNothing` (a width pick: the chart's override has width 3, the fake state counted no `Update`); `TestOkWritesOnce` (three changes on two tabs, Ok: one `Update` with all three keys, three undo entries); `TestUndoAfterOkTakesBackOneChange` (after that Ok, `⌘Z`: the last change is back as it was, the other two stay); `TestCancelWritesNothing` (ten changes, Cancel: the state's JSON is what it was, the chart draws the saved drawing, the undo stack didn't grow); `TestEscAndCloseAreCancel`; `TestCoordinatesMoveThePoint` (bar number plus 5: the point's time is five bars on; a price typed: the point's price); `TestBarNumbersCountFromTheLoad` (the last bar at load is 299, the one before 298, a bar that arrives later 300); `TestTheDialogReopensOnItsLastTab`; `TestTheDialogClosesWhenItsDrawingGoes` (a patch from "browser" removes the drawing: the dialog closes, and nothing is written); `TestOkAfterARemoteChangeKeepsIt` (the browser changes the drawing's colour while the dialog is open with a new width: after Ok the state has both, since Ok writes the keys that were changed in the dialog and no others); `TestNoShortcutUnderTheDialog` (`⌫` in a field deletes a character and not the drawing).
- [ ] **Step 2: Run** `go test ./internal/desktop/shell/ -run 'Dialog|RowsStart|EachRowKind|APointRow|AChangeShows|OkWrites|UndoAfterOk|CancelWrites|EscAndClose|Coordinates|BarNumbers|OkAfter|NoShortcutUnder'`. Expected: FAIL.
- [ ] **Step 3: Implement.** The dialog keeps the list of keys the user changed and their values; Ok applies them to the drawing as it is in the state then.
- [ ] **Step 4: Run** the package. Expected: PASS.
- [ ] **Step 5: Commit** `git commit -m "The drawing settings dialog: tabs and rows from each tool's own list, written at Ok"`

---

### Task D38: The right-click menu on a drawing

**Files:**
- Create: `internal/desktop/shell/drawmenu.go`, `drawmenu_test.go`
- Modify: `internal/desktop/kit/menu.go`, `menu_test.go` (`Menu.Context`), `internal/desktop/chart/draw_input.go` (the secondary button), `draw_select_test.go`

**Interfaces:**
- Consumes: `kit.Menu.OpenAt`, `DrawMenu` (declared in Task D13), `kittest.Window.RightClick`.
- Produces: `Menu.Context bool`: the look of TradingView's right-click menus.

`Menu.Context`, measured (10, 15.1): rows 32 dp high, as wide as the card, with no inset and square corners; the fill under the pointer #222 / #f2f2f2 reaches the card's edges; a 28 dp column for a tick or an icon starts 8 dp in, and the label 40 dp in; shortcut hints 12 sp, #636363 / #9c9c9c, with a space between keys, at the right; a line between groups is 1 dp, #303030 / #ebebeb, with 6 dp above and below.

The chart: a press of the secondary button on a drawing's body or handle selects it and emits `DrawMenu` with the pointer's place; it starts no drag and places no point, also while a tool is armed. A secondary press on empty chart is left for Task D60.

The menu, at the pointer, with the rows the spec's section 2 lists that are built (until section 27 gives the chart page's own rows and order): Lock, or Unlock for a locked drawing; Remove with the hint `⌫`; a line; Settings…. The rows do what the toolbar's buttons do.

- [ ] **Step 1: Write the failing tests:** kit: `TestContextMenuLook` (row height 32, hover fill to the card's edges, label at 40 dp, the line's margins, by pixel in both themes); chart: `TestARightPressOnADrawingAsksForItsMenu` (`DrawSelected` then `DrawMenu` with `At`; the view didn't pan and nothing moved); `TestARightPressWhileArmedPlacesNothing`; shell: `TestDrawingMenuRows` (Lock, Remove `⌫`, a line, Settings…; for a locked one Unlock); `TestTheMenuOpensAtThePointer`; `TestMenuRemove` (one `Update`, one undo entry); `TestMenuSettingsOpensTheDialog`; `TestTheMenuClosesWhenItsDrawingGoes`.
- [ ] **Step 2: Run** `go test ./internal/desktop/kit/ ./internal/desktop/chart/ ./internal/desktop/shell/ -run 'ContextMenu|RightPress|DrawingMenu|TheMenuOpens|MenuRemove|MenuSettings|TheMenuCloses'`. Expected: FAIL.
- [ ] **Step 3: Implement.**
- [ ] **Step 4: Run** the three packages. Expected: PASS.
- [ ] **Step 5: Commit** `git commit -m "A right click on a drawing opens its menu: lock, remove, settings"`

---

### Task D39: Golden images and the comparison

**Files:**
- Create: `internal/desktop/shell/golden_cases_selected_test.go`, and the images
- Modify: `internal/desktop/shell/golden_test.go`, `internal/desktop/kit/golden_cases_test.go`, `docs/superpowers/specs/tradingview-ui-measurements.md` ("The selected drawing's toolbar and dialog beside TradingView")

Scenes, both themes at 1× and 2×: `draw-toolbar` (a selected Trendline, the pointer on Line tool width with its tooltip); `draw-toolbar-colour` (the colour popup open, opacity at 50%, one own colour); `draw-toolbar-width`, `draw-toolbar-style`; `draw-toolbar-locked`; `draw-settings-style`, `draw-settings-text`, `draw-settings-coordinates` (Trendline's three tabs); `draw-menu` (the right-click menu, the pointer on Remove). Kit: the palette with its lower half and with `Line`; the floating card; the slider.

- [ ] **Step 1: Add** the scenes; take the images from `golden-diff`; look; commit.
- [ ] **Step 2: Compare** with the widget (the toolbar, its popups, the dialog) and, if section 27 exists, with the chart page's menu, both themes, 1280 × 800, by number against 25.2, 25.5 and 8.4. Our toolbar ends at Remove (no More), the dialog has no Template select and no Visibility tab, and a tab has fewer rows; everything else that differs is fixed or listed with its reason.
- [ ] **Step 3: Run** every merged tool's exit test once more with the toolbar there: `go test ./internal/desktop/shell/ -run Exit -v` shows no skipped style check.
- [ ] **Step 4: Commit** `git commit -m "Golden images for the selected drawing's toolbar, dialog and menu"`

---

### Task D39b: A tool keeps its last style

Measured, section 30.3: on TradingView a change of a drawing's style becomes its tool's default, and the next drawing of that tool starts with it. The owner's rule is that TradingView wins, so TradeCraft does the same.

**Files:**
- Modify: `internal/desktop/shell/prefs.go` (`DrawPrefs` gains `Styles map[string]state.Style`, by tool id, kept with its unknown keys), `internal/desktop/shell/drawings.go` (placing starts from the tool's saved style), the toolbar's and the dialog's write paths (D35, D37)
- Test: `internal/desktop/shell/drawstyle_test.go`

- [ ] **Step 1: Write the failing tests:** `TestAStyleChangeIsTheToolsNextStyle` (change a Trendline's colour and width from the toolbar, place a new one: it has them), `TestTheDialogsOkSetsTheToolsStyle`, `TestCancelLeavesTheToolsStyle`, `TestAnotherToolKeepsItsOwn` (a Ray placed after the Trendline's change has the Ray's defaults), `TestTheToolsStyleSurvivesARestart` (prefs written and read back), `TestPointsAndTextArentPartOfTheStyle` (only `style` is kept, never points, text or a position's inputs).
- [ ] **Step 2: Run** them (FAIL), implement, run the shell package whole (PASS).
- [ ] **Step 3:** Check in the page that the preference is kept in its own storage as the other preferences are, and say in the README that a tool remembers its last style.
- [ ] **Step 4: Commit** `git commit -m "A drawing tool starts from the style of its last change, as TradingView's does"`

---

### Task D39a: The README

**Files:**
- Modify: `README.md` ("Desktop app (preview)")

- [ ] **Step 1: Write.** How to change a drawing: select it, the floating toolbar (colour with opacity, width, style, lock, remove), the settings dialog with exact prices, the right-click menu; that every change can be undone.
- [ ] **Step 2: Check** each name against the app.
- [ ] **Step 3: Commit** `git commit -m "README: changing a drawing's look and its exact prices"`

## Self-review notes

- **Measurements used:** 25.2's card, grip, icon button, colour button, width button, tooltip, popups, colour popup, width, style and font-size menus (More, Visual order and Visibility on intervals: stage 7); 25.5 every row but Visibility and the foot's Template; 8.4's lower half; 10's menu surface.
- **Checked in the code:** `kit.Palette`'s comment names exactly what this PR adds ("a row of the user's own colours with a "+" … an opacity slider; and for a line, its thickness and its style"); `kit.Swatch` and `SwatchLine` are 34 and 75 dp wide; `Dialog` has `NoScrim` and `KeepTop`; `Menu.OpenAt` takes a rectangle in window pixels; `readKeys` returns early while `host.Any()`; `icons.Settings` and `icons.Trash` exist.
- **Measured by PR 0 (section 30):** the "+" (30.3), the bar number's origin (30.4), undo after the dialog (30.6), "Anchor drawing" (30.5). **Still open:** the dark fill under a toolbar button, the drawing menu's real rows (section 27).
