# Stage 2: Drawing Toolbar and 17 Tools Implementation Plan (overview)

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking. The tasks are in the twelve files listed under "Pull requests"; this file holds what they share.

**Goal:** Give the Go app TradingView's drawing toolbar and its first 17 tools (Trendline, Ray, Extended line, Horizontal line, Horizontal ray, Vertical line, Crossline, Parallel channel, Fib retracement, Long position, Short position, Price range, Date range, Date and price range, Rectangle, Text, Note), with the transient Measure and Zoom in and Zoom out, the selected drawing's toolbar and settings dialog, the right-click menus, an undo stack, and a saved format (schema v2) that today's browser version reads and keeps. The same code runs in the desktop window and, through stage 1c, as the page at `/app`.

**Architecture:** The drawing model first, with no Gio in it. `internal/state` gets typed fields for schema v2. `internal/desktop/drawings` holds the catalogue of tools, the mapping between saved points and the screen (`Space`), each tool's geometry as a `Scene` of lines, fills, labels and axis marks, hit testing, handles, placing, moving, snapping and the undo stack. The chart package draws a `Scene` and owns the pointer: it keeps the armed tool, the drawing in progress, the selection and the drag, and reports what happened as `DrawingEvents`, the way it reports `LegendEvents` and `ScaleEvents` today. The shell owns the state: every finished edit is one `State.Update` and one undo entry. A tool is one file in `drawings` that registers its behaviour, its toolbar controls and its settings rows as data, so the toolbar (PR 3), the selected drawing's toolbar and dialog (PR 5) and the tools (PRs 4, 6 to 9) are built side by side and meet at run time.

**Tech Stack:** Go 1.27.1, `gioui.org v0.10.3`, Inter 4.1, node 22 (`web/test`), Docker with Mesa llvmpipe in GitHub Actions (golden images), the Playwright tools on the owner's Chrome (measuring). No new module dependency.

**Spec:** `docs/superpowers/specs/2026-12-06-native-desktop-design.md` ("Stages / 2. Drawing toolbar" with its tool table and exit checks, "Drawing schema v2", "Decided" for undo, "UI building blocks", "Stages / 7. Drawing breadth" for what waits). `docs/superpowers/specs/2026-12-07-parity-design.md` (one interface for both surfaces; "Exactly like TradingView"). `docs/superpowers/specs/tradingview-drawing-tools.md` (sections 1 to 5, gaps 1 to 23, section 7's answers). `docs/superpowers/specs/tradingview-ui-measurements.md` sections 10, 11, 12, 24, 25 and 30: where a measurement of 2026-12-08 and an older text differ, the measurement counts. Stage 1b's plans (`2026-12-07-stage-1b-overview.md` and its seven files) and stage 1c's (`2026-12-07-stage-1c-web.md`). Today's saved format: `web/js/drawings.js`, `web/js/chart.js` (`onClick`, `adjustPoint`, `startDrag`, `logicalOf`, `timeOfLogical`), `web/js/app.js` (`saveDrawings`), `web/js/persist.js`.

The drawing-tools spec, section 7 answer 6, pointed at "measurements 22 and 23". Those sections were numbered 24 and 25 when they were committed (`7b60903`); PR 0's Task M1 corrected the sentence and measured what they left open as section 30 (the brief's "section 26": sections 26 to 29 went to stage 1c).

## In and out

**In.** The 17 tools and the three transient ones; the column with TradingView's groups, flyouts, sections and order; tooltips with the plain-words description; the cursors Cross, Dot, Arrow, Horizontal cursor, Vertical cursor and Eraser; Magnet (weak and strong), Keep drawing, Lock, Hide and Remove; the Shift constraint; the selected drawing's toolbar; the settings dialog; the right-click menus on a drawing, the chart, the price scale and the time scale; the crosshair's `+` button; the navigation buttons; the press-and-hold values tooltip; axis feedback and axis labels; undo and redo with the header's two buttons; schema v2; the browser patch; pane resizing and dragging a pane's scale, which stage 1b's decision 16 left for this stage.

**Out, with where it goes.**

| Left out | Goes to |
|---|---|
| The rest of TradingView's tools (the spec counts about 95 in all), the Demonstration and Magic cursors, the Icons picker | Stage 7, groups 1 to 7 |
| Favourites (the star on a flyout row and the favourites bar), the object tree, visual order, visibility per timeframe (the dialog's Visibility tab), clone, copy and paste | Stage 7, group 8. `visibleOn` is kept in the file and not read |
| Hiding one drawing (More › Hide, and Hide in the right-click menu) | Stage 7, with the object tree: nothing in stage 2 could show such a drawing again. A `hidden: true` in the file is honoured and kept |
| Drawing templates (the dialog's Template select) | Stage 3 (parity design) |
| Alert on a drawing, which today's browser version has in its drawbar | Stage 4, with the Alerts panel. Today's version keeps its button |
| "Create limit order" on a position's toolbar; Buy, Sell and Add order in the chart's menu | Paper trading, stage 4 |
| The help button on a flyout row ("Click here to learn more") | Never: it opens TradingView's help pages |
| Width and style on an indicator's Style tab (stage 1b's "Stage 2's styles") | Stage 3, with indicator templates. PR 5's width and style menus are the controls it needs |
| "Snap to indicators" in the Magnets menu | Stage 7: the row isn't shown |
| Drawings in an indicator's pane | Not planned: schema v2 has no pane field, and today's version draws on the price pane only (`pointAt` returns nothing for `paneIndex > 0`) |

## Global Constraints

- Stage 1b's Global Constraints still bind, and so do stage 1c's for anything that runs in the page. The ones a drawing task meets most are restated here.
- **The wasm import rule.** Non-test files of `internal/desktop/shell` and everything under it import only the standard library without `os`, `os/*`, `net/http`, `syscall` and `runtime/cgo`; `gioui.org/...`; and the packages `build/wasm-imports.sh` allows. PR 1 adds `internal/desktop/drawings` to that list. No file of the shell, the chart, the kit or `drawings` has cgo or a build constraint that leaves it out of `GOOS=js GOARCH=wasm`. The `wasm` job stays green in every pull request.
- **`internal/desktop/drawings` imports nothing from `gioui.org`.** It imports `internal/state`, `internal/series`, `image/color`, `math` and the like. CI's "packages that don't draw don't import Gio" step gets the package in PR 1.
- **One `State.Update` per edit.** Placing a drawing, a finished drag, one change in the toolbar, an Ok in the dialog, a removal, Remove all: each calls `Shell.update` once, through `Shell.editDrawings`. Nothing is written while a pointer is down: the preview lives in the chart. Each such call is one undo entry.
- **Unknown keys are kept.** A drawing, its `style`, its `inputs`, a point and a Fib level each keep the keys this build doesn't know in `Extra` and write them back. A drawing the app can't draw (unknown type, too few points, a point without a finite time and price) is neither drawn nor hit and is written back as it was. An edit of one drawing rewrites only that drawing.
- **Absent stays absent.** Reading a drawing writes nothing. An edit writes the keys it changes and no defaults beside them, with the exceptions "Decisions" 4 and 5 name.
- **Frame and memory limits.** Stage 1a's and 1b's bounds hold with drawings on the chart: frame p99 at most 8 ms, 60 fps while panning, idle footprint at most 150 MB, panning within 250 MB, no frame when nothing changed. "Performance budgets" below adds the drawing layer's own.
- **A path never leaves the pane.** Gio rasterises a path into a texture as large as its bounds. Every line and fill is clipped to the price pane's rectangle in `drawings` before it becomes a `clip.Path`; a ray is never "a segment 100,000 px long".
- **Golden images are drawn by CI** (linux/amd64, Mesa llvmpipe, 1× and 2×, at most 0.1% of pixels differing by more than 2/255 and no 32×32 tile with more than 16). A new image comes from the `golden-diff` artifact after somebody has looked at it. A commit that needs new goldens may leave the `golden` job red until the commit that adds them; a pull request's head is green.
- **Our own icons.** Every icon is an SVG of ours in `internal/desktop/icons/src`, drawn from the spec's section 5 (28 box, 1 px strokes, hollow anchor rings) and never from TradingView's files or a screenshot. No TradingView artwork, icon or screenshot goes into the repository or a pull request.
- **Names as TradingView writes them, sentences in our words.** Tool names, menu labels and short tooltips are TradingView's ("Trendline", "Lock drawings and indicators"). Anything sentence-length is ours: the magnet's tooltip, the bubbles and toasts, every plain-words description.
- **Beginner tooltips.** Every tool has a plain-words description, the second line of its tooltip on the toolbar button and on its flyout row. The descriptions are the ones written in the drawing-tools spec, section 1; a tool without one fails `TestEveryToolHasADescription` (Task D4).
- **Measured, not guessed.** A number in a task names its row of the measurements file. (P) is a proposal with no source; (browser) is today's browser version's. Neither reaches code without a line in the measurements file or in the pull request's list of differences. A task that puts something on screen ends with a side-by-side comparison in both themes (stage 1b overview, "Measuring and comparing").
- **The README is current** before anything merges to `main`. Every pull request that changes the program ends with a README task; PR 0 changes only the two spec files.
- UI is tested through `kit/kittest` and golden images. No network in tests; no port 3777 or 3778; no data folder but `t.TempDir()`.
- Branches and pull requests only. Commit messages are plain, with no AI attribution. The git identity is read (`git config user.email`), never set or overridden.

## Performance budgets

Measured on the reference Mac with the 50k × 1h fixture at 1280 × 800, 2×, about 1,280 bars in view. The numbers are proposals (P) until Task D18 has measured the first of them; a missed bound is reported with its number and looked into, and isn't a reason to change the bound. CI fails over twice the op-build bounds (`TRADECRAFT_PERF_BUDGET=ci`), as for the chart.

| What | Bound | Checked in |
|---|---|---|
| Building the drawing layer's ops, 200 drawings in view (20 of each of ten tools), on top of the chart's own build | p99 at most 1.0 ms | D18 `TestDrawingsOpBuildBudget`; each tool PR adds its tools to the mix |
| A frame in which only the pointer moved, 200 drawings | the layer is replayed from its recording: `Chart.DrawingBuilds()` doesn't go up; so are the axis labels that stay (`Chart.MarkLabelBuilds()`); p99 at most 0.75 ms with two indicator panes (P) | D11 `TestPointerFramesReplayTheLayer`, PR 4 `TestPointerFramesReplayTheStayingLabels` and `TestDrawingsPointerFrameBudget` |
| Hit testing one pointer position against 1,000 drawings of a symbol | at most 100 µs, no allocation | D6 `BenchmarkHit1000` |
| Decoding on a state change | only the shown symbol's drawings, and only when their JSON changed; 5,000 drawings on 50 other symbols cost nothing | D16 `TestOtherSymbolsDrawingsArentDecoded` |
| Dragging one of 200 drawings | frame p99 at most 8 ms; no `State.Update` until the release | D14 `TestADragWritesOnce`, D18's measured run |
| Idle with 200 drawings and one selected | no frame in 10 s (the on-chart text box's caret is the one timed frame, while it is open) | D18 `TestIdleWithDrawingsAsksForNoFrames` |
| Footprint with 1,000 drawings loaded, idle | at most 10 MB over the same window without them | D18's measured run |
| A live bar under 200 drawings (one update a second) | frame p99 at most 8 ms; the layer is rebuilt once per update | D10 `TestALiveBarRebuildsTheLayerOnce` |
| The page (stage 1c's limits): load with gzip | at most 8 MB still; each PR's `wasm` job prints the size, and stage 2 adds at most 400 KB gzipped (P) | D73 |
| The page: panning 1,280 candles with 200 drawings in Chrome | at least 55 frames a second | D73 |

## Decisions this plan makes where the specs are open

Each is the plan's call, stated so the owner can overrule it. "Cost" is what a reversal takes.

1. **Where a saved point sits on another timeframe: on the bar that holds its time** (measured, section 30.1): the last bar at or before the point's time, at that bar's whole index, so 06:00, 12:00, 18:00 and 23:00 of one day all sit on that day's bar on 1D, and back on 1h each is on its own hour again. Before the first bar and past the last one the step rule of `logicalOf` stays (not measured). A new or dragged point's time is always a bar's own time (measurements 25.1). PR 1 built the browser's rule (between the bars); Task D18b changes `Axis.Index`. Today's browser version keeps its rule (decision 20), a departure listed below. Cost: one function and the goldens of mixed-timeframe cases.
2. **A point right of the last bar is saved as a time one bar step per bar further.** When real bars arrive there, the point is on the bar with that time, which after a weekend or a holiday isn't the bar it was drawn over. Today's version does the same. Cost: a session calendar per symbol, which the free data sources don't give.
3. **Drawings on a transformed chart type (Heikin Ashi, Renko, line break, range bars, Kagi, point & figure) use the bars on screen** for time, for the magnet's four prices, for the bar count and for the volume in a range label, as today's version uses `this.shown`. A drawing made on candles keeps its times and prices and lands between the bricks. Cost: none to keep; mapping through the raw bars instead is a change in `chart/space.go`. On a chart type that draws only the close (Line, Line with markers, Step line, Area, Baseline, Columns), the magnet snaps to the close alone, as TradingView's does on a Line chart (measurements 25.1); `Space.CloseOnly` says so.
4. **A drawing the Go app creates always writes `color`.** The browser draws in `d.color`, so a Rectangle made in the app is purple (#9c27b0, measurements 25.4) in both. A drawing without `color` is one the browser made and is drawn in the browser's blue #2962ff, except a Fib retracement (TradingView's level colours) and positions (their own colours). The design says an absent field reads as TradingView's default; for a browser-made Rectangle that would show purple in the app and blue in the browser. Cost: one line in `Style()`.
5. **A fill that isn't saved follows the line colour** at the tool's measured alpha (0.2 for Rectangle and Parallel channel, 0.15 for the three ranges). The first time the toolbar changes the line colour of such a drawing, the fill it had is written as `style.fill`, so the two are independent from then on, as on TradingView.
6. **Positions keep the stop on its side of the entry.** Dragging a Long position's stop to the entry or above it stops one price step below (measured, section 30.4: `stopLevel` 1, one tick). `target` is clamped the same way, one step above (measured, section 30.4). `rr` is rewritten on every edit, as the design says.
7. **`settings.stayInDrawMode` is Keep drawing.** The key exists and today's version reads it. Everything else the toolbar remembers is per surface, in `shell.Prefs` under `"draw"` (the desktop's `desktop.json`, the page's `localStorage`), as TradingView keeps it in `localStorage` (measurements 24.8 and 24.9): the cursor, the magnet and its mode, the last tool of each group, Lock all, Hide all and what Hide covers, the values-tooltip switch, the place of the selected drawing's toolbar. Cost: moving a key to `state.json` is one field each.
8. **Lock is the column's toggle without its menu.** "Lock drawings" is clear; what "Lock indicators" refuses couldn't be seen without an account (measurements 24.9), and an unbuilt row isn't shown. With one row left there is no menu and no arrow strip. M2 measures it; the two rows are then a small task. Hide's menu has Hide drawings, Hide indicators and Hide all (no "positions and orders": the app has none). Remove's menu has all its rows.
9. **Horizontal cursor and Vertical cursor are built,** though the design's list has only Cross, Dot, Arrow and Eraser: they were found on 2026-12-08 (24.8) and are one flag each on the crosshair. Dot, Eraser and these two have pointer drawings of our own where TradingView has its images. Cost of leaving them out: two rows less.
10. **The undo stack holds drawing edits, Zoom in, the price scale's changes, a pane's height dragged, and a change of interval** (invert, log, percent, auto, a drag of a price axis and a double click on it, an indicator pane's axis too), because TradingView's one stack holds them (measurements 12, 24.7, 24.10, 25.1; measured, section 30.6 and 30.7). The design names only drawing actions. A change of interval is an entry labelled `change resolution`, and its undo sets the interval back (measured, section 30.6, on the page); Task D18b adds it. A change of symbol was seen in the widget's stack but not tried from the page's own search (measurements, "Not seen"), so symbol, chart type and indicators stay out of it until it is. The stack has no limit (measured, section 30.6: 221 entries kept, and all 120 moves of one drawing undone): it keeps every entry for the window's life. PR 1 built a limit of 100; Task D18b removes it. Pans, the wheel and the navigation buttons aren't entries (measured, section 30.6 and 30.8). Cost of drawings only: Task D67 goes.
11. **Undo keys.** `⌘Z` and `⌘Y` on a Mac, as measured; `Ctrl + Z` and `Ctrl + Y` elsewhere (P, inferred in the spec). The macOS menu's Redo keeps `⇧⌘Z`, which stage 1b built and a Mac user expects, so both work in the desktop app; in the page only `⌘Y` does, as on tradingview.com. While a text field has the keyboard the keys are the field's.
12. **An undo acts on the symbol its entry belongs to,** also when another symbol is on screen, and says so in a toast in our words ("Undid move on BTCUSDT"). TradingView's behaviour after a symbol change wasn't measured. An entry whose drawing is gone, because another window removed it, is dropped without a message.
13. **The dialog's rows that stage 2 builds** are the ones the exit table's style controls need, plus Coordinates and the positions' Inputs. Not built, and so not shown: Extend, Middle point, Price labels, Stats and "Always show stats" on lines; a channel's level rows; Fib's Extend, Reverse, Prices, Levels, Labels, "Use one color" and "Fib levels based on log scale"; text alignment and orientation; Price label and Time label switches; the Template select; the Visibility tab; the rename pencil. Each tool's file lists its rows. Cost: a row each; `style` already keeps keys it doesn't know.
14. **The colour popup's `+` opens TradingView's colour picker in the same card** (measured, section 30.3): a swatch of the current colour, a hex field after a "#", an Add button, a saturation and brightness square and a hue strip. Add sets the colour and closes the popup; the colour joins the custom row, before the `+`. Custom colours are kept per surface in `Prefs`, as TradingView keeps them in `localStorage` (`pickerCustomColors`, a list of hex colours).
15. **A body is hit within half its line's width plus 3 dp, a handle within 8 dp** (measured, section 30.2: 3 dp at width 1, 4 at 2, 5 at 4; a handle 8 dp along, across and at 45°). Past a line's ends only its handle reaches. PR 1 built the browser's 7 dp for both; Task D18b changes it. On a touch screen it is 12 dp (P).
16. **The crosshair's `+` button draws a Horizontal line at its price** with one click (P). What TradingView's does is marked inferred in the spec and needs an account (M2); its menu's other rows (alert, order) aren't built anyway.
17. **A tool armed over an indicator's pane draws in that pane** (measured, section 30.7: a Trendline clicked in RSI's pane belongs to RSI and moves with its scale). The drawing saves the pane it belongs to in a new key, `pane`, the indicator's `uid`; Task D68b builds it (PR 10, beside the panes' own drags). Measure and Zoom in start only in the price pane (P: not tried). A Vertical line and a Crossline's vertical part are drawn through every pane (measured, section 30.7, with the line's Extend on, its default; Extend isn't built, so always).
18. **Switching symbol, interval or chart type drops a drawing in progress and keeps the tool armed** (P); an open text box is ended and its text kept.
19. **A Text made in the app writes `style.textColor` and no box,** as the design says, and also `color`, set to the same colour, so that the browser's box behind its white text has the colour the user chose.
20. **Today's browser version gets exactly the design's three patches** and nothing else: it doesn't learn the new tools, the styles or the toolbar.
21. **Tasks have the letter D and their own numbers** (D1 to D75, with M1 and M2 for the measuring pass), so they can't be taken for stage 1b's 1 to 52 or stage 1c's W1 to W12.
22. **The toolbar stays in a narrow window** (measured, section 30.8: the 52 dp column is there at 600, 480 and 360 px wide, also on a load at 360). Stage 1b's `railMinWindow` hides the right rail only.
23. **A new Text or Note is written when its text box closes, with its text, and not at all when the box is left empty** (measured, section 30.5: TradingView removes an empty Text when it is deselected; Esc keeps what was typed). An empty one closed with Esc stays on the chart, selected, with its placeholder and unwritten, until it is deselected. A text drawing is one write and two undo entries, `create text` and `change text text`, as TradingView's stack has them (measured, section 30.6); Task D18b lets one write push several entries. No empty text reaches the file, where today's browser version would print "Note" for it. Cost: one condition in `closeTextBox`.
24. **A Note keeps the colours of the theme it was made in,** written out like any drawing's colour (decision 4). A note made in the dark theme has light text on a dark label in the light theme too. Cost: leaving the three keys out and reading the theme's at draw time.
25. **Zoom out is itself an undo step** (P); TradingView's Undo button was read after a zoom, not after a Zoom out.
26. **Pane heights the user dragged are kept for the session, not saved** (P). TradingView keeps them in its layout, which is stage 3's. Each drag is an undo entry (measured, section 30.7), and each pane keeps at least 30 dp (measured, section 30.7).

## What couldn't be measured, and what the plan does until it is

"Visitor" can be measured without an account, on tradingview.com or on TradingView's chart widget; Task M1 did it on 2026-12-09, and section 30 of the measurements has the numbers. "Account" needs a signed-in page; the owner's Chrome has a free account, and Task M2 uses it. Until a row is measured the proposal holds, marked (P) in the code's comments. A row M1 measured gives its result in place of the proposal and says "measured, section 30.x".

| Not measured | Needs | Proposal (P), or what was measured | Used by |
|---|---|---|---|
| Where a point saved on one timeframe sits on another | measured, section 30.1 | on the bar that holds its time (decision 1, overturned) | D5, D18b |
| How close the pointer must be to a body and to a handle | measured, section 30.2 | half the line's width plus 3 dp; a handle 8 dp (decision 15, overturned) | D6, D14, D18b |
| The dash and gap of a line set to Dashed and to Dotted, per width | measured, section 30.2 | dashed 5 and 6 times the width, dotted 1 and 3 times, as proposed; both with butt ends | D11, D18b |
| What each of a Parallel channel's six handles changes | measured, section 30.4 | a line's left end moves the first and third points together, its right end the second point; a middle square moves its line through the pointer. The third point is saved on the first point's bar | D45 |
| A saved range drawn downward | measured, section 30.4 | the label under the box, the colours unchanged, as proposed | D41 |
| What a point's bar number in the dialog counts from | measured, section 30.4 | the chart's own index: the last bar at load is 299, older bars count down past 0, newer ones up | D37 |
| Where the text of a channel and of a range stands | measured, section 30.5 | a channel's 11 dp above the upper line's left end, along it; a range's in the middle of its box, 12 sp | D57 |
| A text box left empty, and Esc in a text box | measured, section 30.5 | decision 23 holds; Esc keeps what was typed | D54, D55 |
| The Undo button's label after log, percent and auto | measured, section 30.6 | `toggle log scale`, `toggle percentage scale`, `toggle auto scale`; `invert scale` | D67 |
| The `+` button's fill in the light theme | measured, section 30.8 | #000, as proposed | D63 |
| What the colour popup's `+` opens | measured, section 30.3 | a colour picker in the same card (decision 14, overturned) | D34 |
| The time span's form under a day and over a year ("33d" is all that was seen) | measured, section 30.4 | days and hours (`1d 2h`, `5h`), never weeks or years; calendar time, not bars; under an hour not seen | D41 |
| The volume line of a range on a symbol without volume | measured, section 30.4 | the line stays, `Vol 0` | D41 |
| What a Fib retracement's colour button does (its bar is a gradient); the colours of its 13 levels that are off | measured, section 30.4 | it sets all 24 levels and the diagonal; each level that is off has its own colour | D46 |
| "Open PnL" and "Closed PnL" of a position | measured, section 30.4 | price distances, as proposed, but only bars inside the box count, and an open result is the close at the box's right edge when that comes before the last bar | D51 |
| A position's stop dragged past its entry | measured, section 30.4 | decision 6, confirmed | D50 |
| "Anchor drawing" on a Text's toolbar | measured, section 30.5 | it pins the text to the screen; not built in stage 2 (it needs a screen place in the schema), so not shown | D35 |
| The navigation buttons' sizes, place, fade and the zone that shows them | measured, section 30.8 | the rows of 30.8 | D64 |
| The press-and-hold values tooltip: the delay and the box | measured, section 30.8 (dark only) | about 700 ms; the box of 30.8; the light theme's colours are D65's first step | D65 |
| Dragging the line between panes and a pane's price axis | measured, section 30.7 | the rows of 30.7; a drag is an undo entry | D66 |
| A Vertical line across indicator panes; a tool armed over an indicator's pane | measured, section 30.7 | through every pane; the tool draws in that pane (decision 17, overturned) | D30, D68b |
| The toolbar in a narrow window | measured, section 30.8 | it stays (decision 22, overturned) | D21 |
| Undo after a style change, a lock and a settings change | measured, section 30.6 | a colour and a lock one entry each; every change in the dialog is its own entry as it is made, and Ok adds none | D17, D35, D37 |
| How many steps undo keeps | measured, section 30.6 | no limit (decision 10) | D8, D18b |
| A change of interval and of symbol in the undo stack | measured, section 30.6 (interval on the page; symbol only in the widget's stack) | the interval is an entry; the symbol stays out until the page shows it | D18b |
| The right-click menu on a drawing: its rows, order, icons and width | Account | the spec's section 2 rows that are built: Lock, Remove (`⌫`), Settings…, on the menu surface of measurements 10 | D38 |
| Keep drawing, Lock all, Hide all and Remove acting on drawings; the Eraser on a drawing | Account | the spec's section 3 as written; a locked drawing survives the Eraser and Remove unless "Always remove locked drawings" is on | D23, D24, D25 |
| What "Lock indicators" refuses | Account | Decision 8 | D25 |
| The crosshair's `+` button's click and menu | Account | Decision 16 | D63 |
| "Lock vertical cursor line by time" in the chart's menu | Account | not shown | D60 |
| The Labels and Lines submenus of the price-scale menu, "Lock price to bar ratio", "Scale price chart only", "Move scale to left"; Session breaks | Account for some | not shown | D61, D62 |
| The dark values of the spec's three *new* tokens (1.13) | none | not needed: sections 24 and 25 give every surface in both themes | D19 |
| TradingView's behaviour on a touch screen: tolerance, long press on a drawing, handles | a touch device | Decision 15; a long press on a drawing opens its menu; handles show only while selected | D70 |
| TradingView Desktop's Edit menu keys | TradingView Desktop | Decision 11 | D17 |

## Departures from today's browser version (TradingView wins)

| Item | Browser today | Stage 2 does (TradingView) |
|---|---|---|
| Toolbar | a flat 44 px column of 14 buttons | a 52 dp column of eight groups with flyouts, then Measure, Zoom, Magnet, Keep drawing, Lock, Hide, Remove (24.1) |
| Names | "Trend line", "Text note", "Price range / measure" | "Trendline", "Text" and "Note", Price range, Date range, Date and price range, and a transient Measure |
| Line | 1.5 px, one blue | 2 px, per drawing: colour, width 1 to 4, solid, dashed or dotted |
| Long and short position | two clicks, target fixed at 2R | one click, the default box of 25.6, target and stop dragged on their own |
| Saved `measure` | green or red box with one line of text | Date and price range: blue box, both arrows, three lines |
| Fib retracement | grey levels, 1.618 inside the list | a colour per level with bands, eleven levels, labels left of the lines |
| Text | `prompt()`, white on a blue box | typed on the chart, in the text colour, no box |
| Shift | 45° steps all round | the nearest of 0°, 45° and 90° on screen (25.1) |
| `⌘` or Ctrl held | snaps to the bar's nearest price | turns the magnet the other way for that point (`⌘` only on a Mac) |
| Pan with a tool armed | the chart is frozen | a press is the first point; the wheel still zooms |
| Remove all | `confirm()` | at once, and undo brings them back |
| Alert and Delete buttons in the drawbar | there | Remove is in the selected drawing's toolbar; alerts wait for stage 4 |
| Keep the tool | a select in Settings | the Keep drawing toggle on the column, same key |
| Horizontal and vertical lines' values | text inside the chart | labels on the axes in the line's colour |
| A point saved on another timeframe | between the two bars around its time | on the bar that holds its time (decision 1, measured, section 30.1); the browser keeps its rule, so the two differ on mixed timeframes |
| A drawing in an indicator's pane | none | drawn in that pane; the browser keeps it and doesn't draw it (decision 17, Task D68b) |

## Differences from TradingView that stay

The design's own (name and logo, our icons, our sentences, no TradingView services, Inter). Known now for stage 2; a task that finds another adds it to its pull request.

| Difference | Reason |
|---|---|
| A flyout row has a tooltip, with the description as its second line | The owner's decision (design, "UI building blocks") |
| A flyout shows only the tools that are built | The design: TradingView shows no tool that doesn't work |
| No star and no help button on a flyout row; no favourites bar | Stage 7; the help button never |
| No Demonstration and Magic cursor, no Icons group, no Patterns group | Stage 7: a group without a built tool has no button |
| Lock has no menu | Decision 8 |
| No More button on the selected drawing's toolbar; no Hide, Clone, Copy, Visual order or Visibility in the drawing's menu | Stage 7 |
| The dialog has no Template select, no Visibility tab and fewer rows | Decision 13 |
| No "Create limit order", no trading rows in the chart's menu | Paper trading is stage 4 |
| The Dot and Eraser pointers, and the two line cursors', are our drawings | TradingView's are its images |
| Redo is also `⇧⌘Z` in the desktop app | Decision 11 |
| While Zoom in is armed the pointer is the crosshair, not a magnifier | Gio v0.10.3 has no zoom cursor |
| No one-off bubbles ("Magnet mode is On…", the hold hint, the wheel hint) | They are TradingView's sentences and first-use prompts; the tooltips say the same in our words |
| A point drawn over the empty space right of the last bar can land a bar off after a weekend | Decision 2 |
| An undo for another symbol says so in a toast | Decision 12 |

## Review Focus

The inputs and conditions the specs don't spell out that are most likely to bite somebody drawing on a chart, most likely first. Each has its test in the task that owns the code.

1. **A drawing the app can't read:** a type from a newer build, `points` missing or too short, a price that is `null` or a string, a time far outside the data. It isn't drawn, can't be clicked, and is in the file unchanged after any edit of its neighbours. Task D4 `TestAnOddDrawingIsKept`, Task D16 `TestEditingOneDrawingLeavesTheOthersBytes`.
2. **A line that leaves the screen by a long way:** an Extended line at a steep angle, a ray on a zoomed-in chart, a rectangle from 1990 to 2090, two points on the same spot. No path is larger than the pane, no coordinate is NaN, and memory doesn't move. Task D11 `TestAFarLineIsClippedToThePane`, Task D6 `TestZeroLengthShapes`.
3. **The other window edits the same symbol** while a drawing is selected or being dragged here. The selection follows the drawing by its id, a drawing that vanished is deselected, the drag's points are written onto the drawing as it arrived (the last move wins, and a text, style or lock saved elsewhere during the drag stays; a drawing locked elsewhere meanwhile isn't moved), and an undo entry applies only the keys it changed, where they still have the value it left: one whose change was changed again elsewhere, or whose drawing is gone, is dropped with a toast ("Can't undo move drawing(s): it was changed in another window", or "… it was removed in another window"), and undo stops there rather than taking back the step before it. Task D16 `TestARemoteEditKeepsTheSelection`, `TestUndoOfAMoveOfADrawingRemovedElsewhere`.
4. **No bars yet, or none at all:** the chart is loading, the load failed, a transform made no bricks. Nothing is drawn, a tool can be armed but a click places nothing, and the drawings are still in the state when the bars come. Task D10 `TestNoBarsNoSpace`, Task D13 `TestAClickWithoutBarsPlacesNothing`.
5. **Changing symbol, interval or type in the middle of something:** a drawing half placed, a drag under way, a text box open, the settings dialog open. The half-placed drawing goes, the text is kept, the dialog closes without writing to the wrong symbol. Task D16 `TestSwitchingSymbolDropsTheDrawingInProgress`, Task D37 `TestTheDialogClosesWhenItsDrawingGoes`.

## What needs stage 1c, and what can start without it

Stage 1c (`web/stage-1c`, Tasks W1 to W12) wasn't built when this plan was written. Stage 2 is cut from stage 1b's last branch and doesn't wait for it:

- **PRs 0 to 10 need only stage 1b.** The shell already builds for WebAssembly in CI (`wasm` job), so every task keeps the page compiling. Their agents' checks are `kittest`, golden images and node tests.
- **PR 11 needs stage 1c merged**, and everything in it does: the page's key forwarding (W5: `⌥T` arrives with the `key` `†` on a Mac and must be forwarded by its `code`; `⌘Z` and `⌘Y` must be cancelled before Chrome and Safari open their history), the touch handling it extends (W6's `chart/touch.go`), the page's own right-click (W7), the page's limits (W9) and the checks in the three browsers.
- **What a stage 2 task leaves open for PR 11** because only a page shows it: whether Gio's `pointer.CursorNone` hides the pointer on a canvas (D23, settled in D71), whether a right click reaches the shell or opens the browser's menu (D38 and D60, settled in D71), and whether `⌘⌥H` reaches a page at all on a Mac, where the system may take it for "Hide Others" (D26, settled in D69).
- **If stage 1c lands first,** PR 1 is cut from it instead and nothing else changes: `internal/state/remote` sends drawings by symbol already (W3), and one `State.Update` per edit is what it expects.
- **If stage 1c's go/no-go fails,** the web version goes back to two interfaces (parity design). Stage 2's desktop work stands; PR 11's page tasks go, and the browser patch of PR 1 becomes the start of a larger job in `web/js`, which is a new plan.

## Pull requests

Each has its own branch. PR 0 is documents only and is cut from `docs/stage-2-measurements`. PR 1 is cut from `desktop/stage-1b-7-bottom`, or from `main` once stage 1b is merged; each later one is cut from the branch it follows in "Order".

| PR | Branch | Plan file | Tasks | Count | Usable result |
|---|---|---|---|---|---|
| 0 | `docs/stage-2-measurements-2` | `2026-12-08-stage-2-pr0-measurements.md` | M1, M2 | 2 | The open rows of the table above, measured or marked as still open |
| 1 | `app/stage-2-1-model` | `2026-12-08-stage-2-pr1-model.md` | D1 to D9 | 9 | Schema v2 in Go and kept by today's browser version; the drawing model, hit testing, snapping and the undo stack as tested packages. Nothing on screen yet |
| 2 | `app/stage-2-2-layer` | `2026-12-08-stage-2-pr2-layer.md` | D10 to D18, D18a, D18b | 11 | A saved Trendline shows on the chart, and every other saved drawing will as its tool is built; a Trendline can be placed with `⌥T`, selected, moved, reshaped, removed and undone |
| 3 | `app/stage-2-3-toolbar` | `2026-12-08-stage-2-pr3-toolbar.md` | D19 to D27, D27a | 10 | The column with groups, flyouts, tooltips, cursors, Magnet, Keep drawing, Lock, Hide, Remove |
| 4 | `app/stage-2-4-lines` | `2026-12-08-stage-2-pr4-lines.md` | D28 to D32, D32a | 6 | Ray, Extended line, Horizontal line, Horizontal ray, Vertical line, Crossline |
| 5 | `app/stage-2-5-selected` | `2026-12-08-stage-2-pr5-selected-toolbar.md` | D33 to D39, D39a | 8 | The selected drawing's toolbar, the colour popup with opacity, the settings dialog, the drawing's right-click menu |
| 6 | `app/stage-2-6-boxes` | `2026-12-08-stage-2-pr6-boxes-and-measure.md` | D40 to D44, D44a | 6 | Rectangle, Price range, Date range, Date and price range, Measure, Zoom in and Zoom out |
| 7 | `app/stage-2-7-channel-fib` | `2026-12-08-stage-2-pr7-channel-and-fib.md` | D45 to D48, D48a | 5 | Parallel channel, Fib retracement |
| 8 | `app/stage-2-8-positions` | `2026-12-08-stage-2-pr8-positions.md` | D49 to D53, D53a | 6 | Long position, Short position |
| 9 | `app/stage-2-9-text` | `2026-12-08-stage-2-pr9-text.md` | D54 to D58, D58a | 6 | Text, Note, text on lines and rectangles |
| 10 | `app/stage-2-10-chart-menus` | `2026-12-08-stage-2-pr10-chart-menus.md` | D59 to D68, D68a, D68b | 12 | The chart's, price scale's and time scale's menus, the `+` button, navigation buttons, the values tooltip, pane resizing, the view's undo entries |
| 11 | `app/stage-2-11-web-and-checks` | `2026-12-08-stage-2-pr11-web-and-checks.md` | D69 to D75 | 7 | The same in the page: keys, touch, the round trips with today's version, the limits, the owner's checks |

88 tasks. D18b (PR 2, after it was built) and D68b (PR 10) carry what section 30 changed in built code and the drawing in an indicator's pane.

### Order, and what can run side by side

The owner's rule is quality over speed: at most two tracks at once, each agent in its own worktree.

```
PR 0 ─────────────────────────────┐ (documents; feeds the tasks its two tables name)
PR 1 ── PR 2 ──┬── track A: PR 3 ── PR 5 ── PR 10 ──┐
               └── track B: PR 4 ── PR 6 ── PR 7 ── PR 8 ── PR 9 ──┴── PR 11 (after stage 1c)
```

- **PR 0 beside PR 1.** PR 0 touches only the two spec files. It uses the owner's one Chrome, so nothing else measures or compares while it runs.
- **PR 1, then PR 2,** alone. Everything else stands on their interfaces.
- **Track A (how it looks around the chart) and track B (the tools) after PR 2.** They don't touch the same files, because PR 1 and PR 2 set these up:
  - A tool is its own file `internal/desktop/drawings/tool_<group>.go` and registers itself in `init` (`Register`). The catalogue with every tool's name, group, section, order, shortcut and description is whole from Task D4, so PR 3's flyouts need no tool PR, and show a row when its behaviour is registered (`Built`).
  - A tool's toolbar buttons and dialog rows are data in its file (`Behaviour.Toolbar`, `Behaviour.Settings`). PR 5 renders whatever is registered. A tool PR that merges before PR 5 passes seven of the eight exit checks; its style check is skipped with `t.Skip("needs the selected drawing's toolbar")` until `shell.hasDrawToolbar` is true, and PR 5's last task runs it for every tool merged by then.
  - Tool shortcuts come from the catalogue (`shell/drawkeys.go`, Task D16), not from `keys.go`'s `bindings`.
  - The column's buttons for Measure, Zoom in and Zoom out ask `Shell.toolShown` and `Shell.useTool` (Task D16), so PR 6 builds those tools without touching PR 3's files, and PR 3 lays their buttons out before the tools exist.
  - `Chart.Override`, which the dialog, the opacity slider and the text box draw their unsaved changes through, is PR 2's (Task D11).
  - Golden cases and exit checks are one file per pull request (`golden_cases_<name>_test.go` appending in `init`, `exit_<name>_test.go`), from Task D18.
- **The overlaps that remain,** each a few lines for the controller to merge: `README.md` in every pull request; `shell/layout.go` and `shell/shell.go` (PR 3 adds the column, PR 5 the floating toolbar, PR 10 the menus' events); `shell/prefs.go` (`Prefs.Draw` is created in D16 with every field both tracks use; track A alone adds `RemoveLocked` in D25 and `PlusButton` in D61); `chart/draw_input.go`, where both tracks add a case to the press's switch, each in a function of its own (track A: the Eraser's press in D23, the secondary button in D38 and D60; track B: Measure and Zoom in D42 and D43, the text box in D55 and D57).
- **Inside track B the order is fixed** by shared code: lines first (the extension and axis-label code), boxes (the label box and the stats), channel and Fib (levels over a box), positions (labels, the Inputs tab's rows), text last (the on-chart text box, which the "Add text" hint on lines and rectangles needs).
- **Inside track A:** PR 3 before PR 5 only because both lay out in `shell/layout.go`; PR 10 last, since its menus sit beside PR 5's.
- **PR 11 after both tracks and after stage 1c.**
- **Inside each pull request** the tasks run in number order unless its file says two can run side by side.
- **Comparing with TradingView uses the owner's one Chrome:** those steps run one at a time across both tracks.

### Tasks for a UI-focused implementer

Judged against tradingview.com, the measurements and golden images: D11 (how a scene is stroked), D14, D15, D19 to D27, D33 to D39, D42, D46, D51, D54 to D57, D59 to D66. The rest are model, geometry, state, input logic, JavaScript or the browser's plumbing.

## File map

| Path | Responsibility | PR |
|---|---|---|
| `internal/state/state.go`, `state_test.go`, `testdata/drawings-v2.json` | Schema v2's typed fields; the round-trip fixture both languages test | 1 |
| `web/js/persist.js`, `web/js/app.js`, `web/js/drawings.js`, `web/js/chart.js`, `web/test/drawings.test.mjs` | The browser patch | 1 |
| `internal/desktop/drawings/` | Catalogue, decode and encode, `Space` and `Axis`, `Scene`, hit testing, handles, placing, moving, magnet, Shift, stats, position sums, undo stack; one `tool_*.go` per group | 1, 2, 4, 6 to 9 |
| `internal/desktop/chart/space.go`, `render_scene.go`, `drawlayer.go`, `draw_input.go`, `draw_axis.go`, `cursor.go`, `measure.go`, `zoombox.go`, `navbuttons.go`, `plusbutton.go`, `holdtip.go` | The chart's side: mapping, drawing, the pointer, axis feedback, cursor modes, the transient tools, the chart-level controls | 2, 3, 6, 10 |
| `internal/desktop/chart/panes.go`, `input.go`, `overlay.go` | Pane resizing, pane scale drag, cursor modes, what a tool does to pan and click | 2, 3, 10 |
| `internal/desktop/kit/toolbutton.go`, `floating.go`, `slider.go`, `palette.go`, `menu.go`, `textfield.go`, `kittest/window.go` | Tool button, floating card, slider, colour popup's lower half, submenus and context look, a field of several lines, right click and long press in tests | 2, 3, 5, 9, 10 |
| `internal/desktop/icons/src/` | About 40 new drawings: undo and redo (2), the column's 31 (3), the toolbar's three (5), the navigation buttons' (10) | 2, 3, 5, 10 |
| `internal/desktop/shell/drawings.go`, `drawkeys.go`, `undo.go` | State to chart, events to one update, keys, undo | 2 |
| `internal/desktop/shell/drawbar.go`, `drawflyouts.go`, `drawmodes.go` | The column, its flyouts, the toggles and their menus | 3 |
| `internal/desktop/shell/drawtoolbar.go`, `drawstyle.go`, `drawsettings.go`, `drawmenu.go` | The selected drawing's toolbar, the reading and writing of a style key, the dialog and the menu | 5 |
| `internal/desktop/shell/drawtext.go` | The text box on the chart | 9 |
| `internal/desktop/shell/zoom.go` | The views before each zoom, for Zoom out | 6 |
| `internal/desktop/shell/chartmenu.go`, `scalemenu.go`, `timemenu.go` | The chart-level menus | 10 |
| `internal/desktop/shell/header.go`, `commands.go`, `keys.go`, `layout.go`, `metrics.go`, `prefs.go`, `view.go` | Undo and Redo buttons, the menu's commands, the bindings, the regions, `Prefs.Draw`, the view's drawings | 2, 3, 5, 10 |
| `internal/webclient/keys.go`, `cmd/tradecraft-web/`, `internal/desktop/chart/touch.go` | The page's keys and touch (stage 1c's files) | 11 |
| `build/wasm-imports.sh`, `.github/workflows/desktop.yml` | `drawings` on the allowed list and in the no-Gio check; the perf job's new test | 1, 2 |
| `docs/superpowers/specs/tradingview-ui-measurements.md`, `tradingview-drawing-tools.md` | What PR 0 and each task's first step measured | 0, and every UI task |
| `docs/desktop-perf.md` | "Stage 2: drawings" | 2, 11 |
| `README.md` | Current at every merge | every PR |

## Names used across files

Defined in the task named; later tasks use them as written.

- `state` (D1): `Drawing.Inputs`, `Locked`, `Hidden`, `Anchors`, `VisibleOn`, `Target`; `Style.Width`, `Dash`, `Fill`, `TextColor`, `FontSize`, `TextAlign`, `Levels`, `StopColor`, `TargetColor`; `FibLevel`; `Inputs`.
- `web/js` (D2, D3): `drawingsToSave`, `isKnown`, `positionLevels`, `withRR`.
- `drawings` (D4 to D8): `Pt`, `Point`, `Drawing`, `Decode`, `Style`, `Dash`, `Level`, `Info`, `Catalogue`, `InfoOf`, `Group`, `Behaviour`, `Register`, `Built`, `Control`, `Tab`, `Row`, `ParseColor`, `FormatColor`, `Axis`, `Space`, `Linear`, `Look`, `Scene`, `Line`, `Fill`, `Label`, `Dot`, `Mark`, `Handle`, `Shape`, `ClipSegment`, `Extend`, `ClipPoly`, `Build`, `HandlesOf`, `Hit`, `HitHandle`, `Bounds`, `Tolerance` (replaced by `BodyReach` and `HandleReach` in D18b), `Placing`, `Start`, `Move`, `DragHandle`, `Mods`, `Magnet`, `Snap`, `Constrain`, `Stack`, `Change`, `Diff`, `Apply`. Later: `lineBehaviour` (D12), `levelBehaviour`, `Row.Part`, `PointPart` (`PointBoth`, `PointPrice`, `PointBar`) (D29), `Line.Panes` (D30), `boxOf`, `boxHandles`, `boxDrag` (D40), `Stats`, `StatsOf`, `rangeScene` (D41), `DefaultFibLevels`, `LevelText` (D46), `Levels`, `LevelsOf`, `DefaultPosition`, `SetLevels`, `Account`, `Sums`, `SumsOf` (D49 to D51), `Behaviour.Text`, `textLabel` (D55), `Label.Hint`, `lineText` (D57), `TouchTolerance`, `TouchHandle` (D70); `state.Drawing.Pane` and `Drawing.Pane` (D68b).
- `chart` (D10 to D15): `Chart.space`, `SetDrawings`, `DrawingBuilds`, `Override`, `ClearOverride`, `NewID`, `ArmTool`, `Tool`, `CancelDrawing`, `PlaceAt`, `Select`, `Selected`, `DrawingBox`, `DrawMode`, `SetDrawMode`, `DrawingEvent`, `DrawAct` (`DrawCreated`, `DrawChanged`, `DrawSelected`, `DrawErased`, `DrawMenu`, `DrawText`, `ToolDone`), `DrawingEvents`; `dash.Dashed`, `dash.Dotted`. Later: `Cursor`, `SetCursor` (D23), `HideStudies` (D25), `Pointer` (D31), `Measuring` (D42), `ViewState`, `View`, `SetView`, `DrawZoomed` (D43), `ChartMenu`, `PriceAxisMenu`, `TimeAxisMenu` (D60), `PlusButton`, `PlusClicked` (D63), `NavButtons`, `NavTip` (D64), `HoldTip` (D65), `PaneWeights`, `SetPaneWeights` (D66), `ScaleDragged` (D67).
- `kit`: `kittest.Window.RightClick`, `ClickWith`, `LongPress` (D18); `ToolButton` (D19); `Floating`, `Slider` (D33); `Palette.Opacity`, `Alpha`, `Custom`, `Line`, `Added`, `AlphaChanged`, `WidthPicked`, `DashPicked` (D34); `Menu.Context` (D38); `TextField.Lines`, `Color`, `TextSize` (D54); `MenuItem.Sub`, `Radio`, `Menu.SubPicked` (D59).
- `shell`: `view.Drawings`, `Shell.editDrawings`, `drawEvents`, `armTool`, `toolShown`, `useTool`, `removeSelectedDrawing`, `DrawPrefs`, `Prefs.Draw` (D16); `undoEntry`, `pushUndo`, `undo`, `redo`, `cmdUndo`, `cmdRedo` (D17); `editSteps`, `step`, `undoEntry.Interval` (D18b); `checkTool`, `toolCase`, `hasDrawToolbar`, `addGoldenScenes` (D18); `regions.tools`, `toolIcon`, `toolTip`, `groupOf` (D21); `flyoutItems` (D22); `drawMode` (D24); `removeAll` (D25); `cmdHideAll` (D26); `styleValue`, `setStyle` (D35); `setLocked` (D36); `openDrawSettings` (D37); `viewChange`, `zoomOut` (D43); `textBox`, `openTextBox`, `closeTextBox` (D54); `viewEdit` (D67); `SetTouch` (D70).

## The design's stage 2, item by item

| The design says ("Stages / 2") | Tasks |
|---|---|
| The column, flyouts with TradingView's sections and order | D19, D21, D22 |
| Tooltips with the plain-words description | D4 (the texts), D19, D22 |
| Magnet, weak and strong | D7 (the rule), D24 |
| Shift constraints | D7, D13, D32 |
| Keep drawing | D13, D24 |
| Lock, Hide and Remove with their menus | D25 (Lock without a menu, decision 8) |
| Cursor modes Cross, Dot, Arrow and Eraser | D23 |
| The selected-drawing toolbar | D33 to D36 |
| The settings dialog | D37; D47 (Fib's levels), D52 (positions' Inputs) |
| Right-click menus on drawings and the chart (gap 13) | D38, D59, D60 |
| The time-axis menu | D62 |
| The price-scale menu and the `%`, `log`, `auto` toggles (gap 23) | D61; the toggles are stage 1b's Task 48 |
| The crosshair's `+` button | D63 |
| The hover navigation buttons | D64 |
| The press-and-hold values tooltip | D65 |
| Axis feedback for the selected drawing (gap 8) | D15 |
| Axis labels for horizontal and vertical lines (gap 9) | D29, D30 |
| The undo stack | D8, D17, D67 |
| Schema v2 | D1, D4 |
| The browser patch | D2, D3 |
| "Before stage 2 starts, the unverified behaviours … are checked by hand" | Done on 2026-12-08 (measurements 24 and 25) and 2026-12-09 without an account (M1, section 30); what is left: M2 |
| Exit: every tool passes all eight checks | D18 (`checkTool`), each tool task's `exit_*_test.go`, D72 (in a real browser), D75 (the owner) |

### The tool table, row by row

"Clicks", "Handles" and "Style controls" are the design's, as corrected on 2026-12-08. Each task's test names the eight checks for its row.

| Tool | Type id | Clicks | Handles | Style controls | Opens in browser | Task |
|---|---|---|---|---|---|---|
| Trendline | `trend` | 2 | 2 ends | line colour, text colour, width, style | drawn | D12 |
| Ray | `ray` | 2 | 2 | as Trendline | drawn | D28 |
| Extended line | `extended` | 2 | 2 | as Trendline | drawn | D28 |
| Horizontal line | `hline` | 1 | 1, at 90% of the pane's width | as Trendline | drawn | D29 |
| Horizontal ray | `hray` | 1 | 1 | as Trendline | drawn | D29 |
| Vertical line | `vline` | 1 | 1, at 90% of the pane's height | as Trendline | drawn | D30 |
| Crossline | `crossline` | 1 | 1 | line colour, width, style | skipped, kept | D30 |
| Parallel channel | `channel` | 3 | 4 corners, 2 mid-edge | line, background, text colour, width | drawn | D45 |
| Fib retracement | `fib` | 2 | 2 | levels' colours, width | drawn with the browser's levels | D46, D47 |
| Long position | `long` | 1 | target, entry, stop, width | text, stop-zone, target-zone colour | drawn, target from `target` | D49 to D52 |
| Short position | `short` | 1 | as Long | as Long | as Long | D49 to D52 |
| Price range | `pricerange` | 2 | 2 corners | line, background, text colour, width | skipped, kept | D41 |
| Date range | `daterange` | 2 | 2 corners | as Price range | skipped, kept | D41 |
| Date and price range | `measure` | 2 | 2 corners | as Price range | drawn as the browser's measure | D41 |
| Rectangle | `rect` | 2 | 4 corners, 4 mid-edge | line, background, text colour, width, style | drawn | D40 |
| Text | `text` | 1 | none drawn | text colour, font size | drawn | D55 |
| Note | `note` | 2 | point, label | line, background, text colour | skipped, kept | D56 |
| Measure, Zoom in, Zoom out | not saved | 2 | none | none | n/a: place and dismiss | D42, D43 |

The text colour control of the lines, the channel, the ranges and the rectangle changes a text that only PR 9 lets the user type (Task D57). Until PR 9 merges the control is there and sets `style.textColor`, which nothing shows yet.

## The drawing-tools spec's gaps, one by one

| Gap | Tasks |
|---|---|
| 1. Groups and flyouts | D21, D22 |
| 2. Tooltips, the new names, the description as a second line | D4, D19, D22 |
| 3. Selected-drawing toolbar | D33 to D36 (More's rows: stage 7) |
| 4. Measure as a transient tool; three persistent ranges; saved `measure` becomes Date and price range | D41, D42 |
| 5. Long and Short position | D49 to D52; `target` and `rr`: D1, D3 |
| 6. Bottom utilities: Magnet, Keep drawing, Lock all, Hide all, Remove, Zoom in, Zoom out | D24, D25, D43 |
| 7. Icons | D20 |
| 8. Axis feedback for a selected drawing | D15 |
| 9. Horizontal line, ray and vertical line labels on the axes | D29, D30 |
| 10. Fib retracement look | D46, D47 |
| 11. Parallel channel: dashed middle line, six handles | D45 |
| 12. Text: typed on the chart; a line's label | D54, D55, D57 (by the "Add text" hint, not a double click: 25.1) |
| 13. Right-click menu on drawings and on the chart | D38, D59, D60 |
| 14. Settings dialog per drawing | D37, D47, D52 (templates: stage 3; Visibility: stage 7) |
| 15. Keyboard | D16 (`⌫`, Esc), D17 (`⌘Z`, `⌘Y`), D26 (`⌥T`, `⌥F`, `⌥⇧R`, `⌘⌥H`), D31 (`⌥H`, `⌥V`, `⌥C`, `⌥J`), D42 (`⇧` + click); `⌥R` is stage 1a's |
| 16. Cursor modes | D23 (Demonstration and Magic: stage 7) |
| 17. Handle style: hover shows handles, square ones for sizes | D6, D14 |
| 18. Remove all without `confirm()`; undo and redo | D25, D8, D17 |
| 19. Panning while a tool is armed | D13 (measured: no pan, the wheel zooms, section 7 answer 6) |
| 23. Price-scale menu; `%`, `log`, `auto`; navigation buttons; `+` button; countdown; values tooltip | D61; stage 1b Task 48; D64; D63; stage 1a; D65 |
| 20's Crossline | D30. The rest of 20, and 21 and 22: stage 7 |

## Self-review notes

- **Coverage.** Every line of the design's stage 2 paragraph, every row of its tool table and every gap 1 to 19 and 23 maps to a task or a stated omission in the three tables above. The design's "Drawing schema v2" is Tasks D1 to D4, with decisions 4, 5 and 19 for what it leaves open; "Later tools" is "In and out".
- **Claims about existing code** were checked against `origin/desktop/stage-1b-7-bottom` at `2bb427e`: `state.Drawing` has `ID`, `Type`, `Points`, `Text`, `Color`, `RR`, `Style` and `Extra`, and `Style` has only `Extra`; `web/js/app.js` `saveDrawings` maps each drawing through `{id, type, points, text, color, rr}`; `drawings.js` `drawOne` falls through for a type it doesn't know while `hitTest`'s last branch still measures a segment for it; `chart.js` `startDrag` moves any drawing it hits; `logicalOf` and `timeOfLogical` interpolate between bars and step past the ends; the chart has `Chart.Layout`, `handleInput`, `addInput`, `drawOverlay`, `addBody`, `preKey`, `bodyKey`, `frame` with `ps scale.PriceScale` and `view scale.View`, `display.bars` and `display.times`, `Data.Shift`, `LegendEvents` and `ScaleEvents`, axis dragging and its double click, `PickBar`, and no drawing code; `chart/dash` has `Pattern`; the kit has `Menu` with `Flyout`, `MenuItem` with `Header`, `Tip`, `Trailing` and `Picked`, `Menu.OpenAt`, `Tip` with `Desc` and `Side`, `Popup` with `At` and `Stay`, `Palette` without custom colour and opacity, `Dialog`, `Tabs`, `Switch`, `Select`, `Checkbox`, `TextField` of one line, `Host.Toast`, and no slider, floating card or submenu; `kittest.Window` has `Click`, `Drag`, `Move`, `Scroll`, `Press`, `Type`, `Find`, `FindButton`, `Send`, `Cursor` and no right click; the shell has `Shell.update`, `change`, `view`, `viewOf`, `sync`, `bindings`, `command`, `run`, `readKeys`, `Command` with `CmdUndo` and `CmdRedo` that only reach a text field, `regionsOf`, `layoutRegions`, `Prefs`, `prefsKeeper`, `leftToolbarWidth` 52 and `leftGap` 4 in `metrics.go` (unused), `newUID`, `newTestShell`, `openTestShell`, `fakeData`, `goldenScenes`; `macmenu` has Undo on `⌘Z` and Redo on `⇧⌘Z`; `build/wasm-imports.sh` has the allowed list; `internal/state/testdata/browser-full.json` has a `long` with `rr` and a `trend`. `web/stage-1c` doesn't exist on the remote.
- **Less detailed on purpose,** each with what is to be pinned down written in its task: D70 (touch, which no TradingView measurement covers) and every (P) left in the table of what couldn't be measured. D51, D64, D65 and D66 now take their numbers from section 30; what it lacks, their first step measures.
- **Proportion.** The design's stage 2 section is 55 lines and the two measured sections are 310; the plan is long because stage 2 is twelve pull requests. Tasks give signatures, the measured values and each test's name with its assertions, and leave the bodies to the implementer.
