# TradingView drawing toolbar: spec for TradeCraft

Researched 2026-12-06 in a 1440x900 browser, logged out, macOS key glyphs.

## Where each fact comes from

Logged-out tradingview.com blocks every drawing tool. Picking any tool from a flyout opens a modal, "Unlock all drawings for your analysis. Join for free to access trendline and every other drawing tool." I did not sign in. Only Measure, Zoom in, the cursor modes and the toggle buttons work there.

So the facts below carry one of three labels:

- **[TV]** observed on `tradingview.com/chart/?symbol=BINANCE:BTCUSDT&interval=1W`, logged out. Toolbar layout, every flyout, tooltips, icons, Measure, Zoom, cursors, toggles, context menus, chart behaviour.
- **[LIB]** observed on TradingView's own public Advanced Charts demo, `charting-library.tradingview-widget.com`, switched to BTCUSD (Binance) 1W. Same toolbar and drawing engine, no login gate. All actual drawing, the selected-drawing toolbar, settings dialogs, magnet, Shift, lock, eraser, Alt shortcuts.
- **[inferred]** not drawn or not verified. Based on the tool's name, icon, and general knowledge of TradingView. Verify before relying on it.

The demo and the main site may differ in small ways (the main site has an extra "AI range" button and an alert entry in menus). Treat [LIB] as "how TradingView's drawing engine behaves", not as a pixel record of the logged-in main site.

Reference screenshots are in `.playwright-mcp/` inside the project (git-ignored). `tv-*` are the main site, `lib-*` are the demo, `crop-*` are enlarged crops of the toolbar and flyouts for icon study. No TradingView SVGs or other assets were saved.

---

## 1. Toolbar layout

### 1.1 Column structure [TV]

A 52px-wide column down the left edge. Each button is a 52x38 hit area with a 28px icon centred. Order, top to bottom, with thin horizontal separators where marked:

| # | Default button (tooltip) | Flyout arrow tooltip | Kind |
|---|---|---|---|
| 1 | Cross | Cursors | group |
| 2 | Trendline, plus hint `⇧ — drawing a straight line at angles of 45` | Trend tools | group |
| 3 | Fib retracement | Gann and Fibonacci tools | group |
| 4 | XABCD pattern | Patterns | group |
| 5 | Long position | Forecasting and measurement tools | group |
| 6 | Brush | Geometric shapes | group |
| 7 | Text | Annotation tools | group |
| 8 | Icon | Icons | group |
| — | separator | | |
| 9 | AI range (main site only, absent in the demo) | | button |
| 10 | Measure, plus hint `⇧ + Click on the chart` | | button |
| 11 | Zoom in | | button |
| 11b | Zoom out (only appears after a zoom) | | button |
| — | separator | | |
| 12 | Magnet mode snaps drawings placed near price bars to the closest OHLC value, plus hint `⌘` | Magnets | toggle + menu |
| 13 | Keep drawing | | toggle |
| 14 | Lock drawings and indicators (becomes "Unlock drawings and indicators" when on) | Lock options | toggle + menu |
| 15 | Hide all drawings, plus hint `⌘ + ⌥ + H` (becomes "Show all drawings" when on) | Hide options | toggle + menu |
| — | separator | | |
| 16 | Remove objects | Remove options | action + menu |
| 17 | Object tree (layers icon, pinned to the bottom of the column; demo only, tooltip not captured) | | button |

Group button behaviour:

- The left ~41px of a group button arms the tool currently shown on it. A separate 11px-wide strip on the right edge, with a small chevron that shows on hover, opens the flyout. [TV]
- The button shows the last tool picked from that group. After drawing a Horizontal ray, button 2 shows the horizontal-ray icon and its tooltip is "Horizontal ray". [LIB]
- An armed tool's button gets a light grey rounded-square background. After the drawing is finished the highlight returns to the cursor button, unless Keep drawing is on. [LIB]
- Tooltips are dark rounded pills that appear to the right of the button after a short hover delay. The hint part (key glyphs) is rendered in the same pill after the name. [TV]
- Flyout rows have no separate tooltip. The row label is the name. Each row has a hover-only action button on its right edge; from the markup this is the favourite star [inferred: tooltip "Add to favorites", and favourited tools appear in a small floating favourites bar].

Flyout layout [TV]: opens to the right of the column at x=53, white card with rounded corners and shadow. Rows are about 40px tall: 28px icon, label, then the shortcut right-aligned in grey. Sections have a small grey upper-case header with wide letter spacing (LINES is implied for the first section and not printed in two of the flyouts) and a 1px divider above. The selected item in the Cursors and Magnets menus is a dark filled row with white text.

Names are in sentence case exactly as below. Note the spelling "Trendline" (one word) and "Crossline".

### 1.2 Cursors [TV]

| Tool | Shortcut | What it does |
|---|---|---|
| Cross | | Default. Thin crosshair that follows the mouse. |
| Dot | | Mouse pointer becomes a small dot; crosshair lines still drawn. |
| Arrow | | Normal OS arrow pointer; no crosshair until you hover data. |
| Demonstration | | Presentation pointer. Holding `⌥` and dragging paints a thick translucent pink stroke that fades away. A toast says "Hold ⌥ for temporary drawing". |
| Magic | | Not tested. [inferred: decorative sparkle trail cursor] |
| Eraser | | Stays armed. Each click on a drawing deletes it (verified on the demo: 2 drawings became 1). [LIB] |
| Values tooltip on long press | | Switch at the bottom of the menu, on by default. Press and hold on the chart to get a floating box with that bar's values. A hint bubble "Press and hold to see detailed chart values" advertises it. |

Newbie wording: "Cursor: how your pointer looks on the chart. Eraser deletes any drawing you click."

### 1.3 Trend tools [TV for names and shortcuts]

Clicks column: number of clicks to place. All are click-click (not press-drag); a rubber-band preview follows the mouse between clicks. [LIB for the ones marked O]

| Section | Tool | Shortcut | Clicks | What each click sets / what it shows | Plain-words description | Obs. |
|---|---|---|---|---|---|---|
| Lines | Trendline | ⌥T | 2 | Start point, end point. Segment only, no extension. Double-click the line to type a label on it ("Add text" placeholder appears along the line). | A straight line between two points. Connect lows in an uptrend or highs in a downtrend to see the trend's slope. | O |
| | Ray | | 2 | Start, direction point. Line continues forever past the second point. | A trend line that keeps going to the right, so you can see where the trend would be later. | O |
| | Info line | | 2 | Like Trendline, with a small box showing price change, %, bars, time and angle. | A trend line that also tells you how far and how long the move was. | I |
| | Extended line | | 2 | Two points, extends forever both ways. | A trend line stretched in both directions. | I |
| | Trend angle | | 2 | Like Trendline, with the angle in degrees drawn at the start. | Shows how steep a move is. | I |
| | Horizontal line | ⌥H | 1 | Price. Full-width line; its price appears as a coloured label on the price axis. Pressing ⌥H drops one at the mouse position immediately, no click needed. | Marks one price across the whole chart: support, resistance, a target. | O |
| | Horizontal ray | ⌥J | 1 | Start time and price. Runs right only. Price label on the axis. | A level that only starts from the bar where it matters. | O |
| | Vertical line | ⌥V | 1 | Time. Full-height line; date label on the time axis. ⌥V drops one at the mouse immediately. | Marks a date: an event, a session start. | O |
| | Crossline | ⌥C | 1 | A horizontal and a vertical line through one point. | Pins one exact price and time. | I |
| Channels | Parallel channel | | 3 | Clicks 1-2 draw the base line; click 3 sets the distance to the parallel line. Filled translucent band with a dashed mid line. Six handles when selected: four round corner handles and two square mid-edge handles. | Two parallel trend lines. Price often bounces between them. | O |
| | Regression trend | | 2 | Start and end bars; the channel is computed from prices between them. | A statistically fitted channel over a range of bars. | I |
| | Flat top/bottom | | 3 | A sloped line plus a horizontal one. | For triangles and wedges with one flat side. | I |
| | Disjoint channel | | 3 | Two lines that mirror each other's angle. | For converging or diverging ranges. | I |
| Pitchforks | Pitchfork, Schiff pitchfork, Modified Schiff pitchfork, Inside pitchfork | | 3 | Pivot, then the two swing points. Median line plus parallels. | Three-pronged channel drawn from three swing points; variants differ in where the median starts. | I |

### 1.4 Gann and Fibonacci tools [TV for names]

| Section | Tool | Shortcut | Clicks | Shows | Plain-words description | Obs. |
|---|---|---|---|---|---|---|
| Fibonacci | Fib retracement | ⌥F | 2 | Click 1 is level **1**, click 2 is level **0**. Horizontal levels 0, 0.236, 0.382, 0.5, 0.618, 0.786, 1 between the two prices (more below 1, e.g. 1.618, in a blue zone that ran off the bottom of my view). Each level is its own colour (grey, red, orange, green, teal, cyan, grey) with a translucent band between levels. Labels on the left: `0.618 (71,299.42)`. A dashed grey diagonal joins the two anchors. Levels span only the x-range between the clicks. | Draw from the start of a move to its end. The lines mark where a pullback commonly pauses. | O |
| | Trend-based fib extension | | 3 | Move start, move end, pullback end; projects targets. | Estimates how far the next leg may go. | I |
| | Fib channel, Fib time zone, Fib speed resistance fan, Trend-based fib time, Fib circles, Fib spiral, Fib speed resistance arcs, Fib wedge, Pitchfan | | 2-3 | Fib ratios applied to channels, time, fans, circles, arcs. | Specialist variants; low priority. | I |
| Gann | Gann box, Gann square fixed, Gann square, Gann fan | | 2 | Grids and fans at Gann angles. | Specialist; low priority. | I |

### 1.5 Patterns [TV for names, none drawn]

| Section | Tools | Clicks [inferred] | Plain words |
|---|---|---|---|
| Chart patterns | XABCD pattern (5), Cypher pattern (5), Head and shoulders (7), ABCD pattern (4), Triangle pattern (4), Three drives pattern (7) | One click per labelled point | Join swing points with labelled legs; harmonic tools print the ratios between legs. |
| Elliott waves | Elliott impulse wave (1·2·3·4·5), Elliott correction wave (A·B·C), Elliott triangle wave (A·B·C·D·E), Elliott double combo wave (W·X·Y), Elliott triple combo wave (W·X·Y·X·Z) | One click per wave point | Number or letter each swing of a wave count. |
| Cycles | Cyclic lines, Time cycles, Sine line | 2 | Repeating vertical lines, arcs or a sine wave at a fixed period. |

The Elliott names include the middle dots and brackets exactly as written.

### 1.6 Forecasting and measurement tools

| Section | Tool | Clicks | Shows | Plain-words description | Obs. |
|---|---|---|---|---|---|
| Forecasting | Long position | **1** | One click sets the entry price and left edge. The box appears with default size: on BTC weekly, target and stop each about 30% of the visible price range away (risk/reward 1) and about 23 bars wide. Green zone above entry (profit), red zone below (loss). Label above the target: `Target: 21,895.65 (30.473%) 2,189,565, Amount: 1250` (price distance, %, ticks, account value if hit). Label below the stop: `Stop: 21,895.65 (30.473%) 2,189,565, Amount: 750`. Centre label on a green or red pill: `Open PnL: 12,602.12, Qty: 0.011` / `Risk/reward ratio: 1`. A darker inner zone and dashed line trace price from entry to the latest bar. Four handles: target (top-left, square), entry (left, round), stop (bottom-left, square), width (right end of the entry line, square). Dragging the target or stop handle changes that level and the ratio updates live. Three price labels on the axis: target (green), entry (grey), stop (red). | Plan a buy: where you get in, where you take profit, where you give up. Shows how much you risk for how much you could gain. | O |
| | Short position | **1** | Mirror image: red stop zone above entry, green target zone below. When price has already reached the target the centre label reads `Closed PnL: 21,895.65, Qty: 0.011`. | Plan a sell-short: profit if price falls. | O |
| | Position forecast, Bars pattern, Ghost feed, Sector | 2+ | Not drawn. | Sketch a guessed future path, copy a run of bars elsewhere, draw imaginary candles. | I |
| Volume-based | Anchored VWAP | 1 | Not drawn. | Average price weighted by volume, starting from the bar you click. | I |
| | Fixed range volume profile | 2 | Not drawn. | Histogram of volume traded at each price between two dates. | I |
| | Anchored volume profile | 1 | Not drawn. | Same, from one bar to now. | I |
| Measurers | Price range | 2 | Translucent blue box between the two points, a vertical arrow up the middle pointing at the second price, solid lines on the top and bottom edges. Label above: `40,571.29 (106.65%) 4,057,129` (price change, %, ticks). | How far price moved between two levels. | O |
| | Date range | 2 | Same box, a horizontal arrow across the middle, solid lines on the left and right edges. Label: `40 bars, 280d` / `Vol 74.61 K`. | How long a move took and how much traded. | O |
| | Date and price range | 2 | Both arrows crossing in the middle. Three-line label: `40,571.29 (106.65%) 4,057,129` / `40 bars, 280d` / `Vol 74.61 K`. | Both at once. | O |

Position settings dialog [LIB], tabs Inputs / Style / Visibility. Inputs: Account size (1000, USD), Lot size (1), Risk (25.00, % or absolute), Entry price, Leverage, PROFIT LEVEL Ticks and Price, STOP LEVEL Ticks and Price, QTY precision. Style: Lines colour, Stop color, Target color, Text colour and size (12), Price labels, Stats (a multi-select: TP price offset, TP percent offset, TP tick offset, TP amount, Open/closed PL, Qty, Risk/reward ratio, SL price offset, SL percent offset, SL tick offset, SL amount), Compact stats mode, Always show stats. The 1250 and 750 "Amount" figures are account 1000 plus or minus the 25% risk.

### 1.7 Measure (toolbar button, not in a flyout) [TV, works logged out]

- Arm with the ruler button or by `⇧ + click` on the chart. The Shift-click is itself the first point.
- Click 1 sets the start, the box follows the mouse, click 2 freezes it.
- Shows a translucent blue box, a vertical and a horizontal arrow crossing at the centre, and a solid blue label box above: `28,999.55 (45.98%) 2,899,955` / `37 bars, 259d` / `Vol 6.87 M`.
- Both prices are highlighted as blue labels on the price axis with a tinted band between them; both dates likewise on the time axis.
- It is temporary. The next click anywhere removes it. It is not saved, cannot be selected and has no edit toolbar. This is the difference from the three Measurers above, which are normal persistent drawings.
- I only measured upward moves. [inferred: a downward measure is red.]

### 1.8 Zoom in [TV]

Two clicks mark opposite corners of a blue box and the chart zooms to that box on both axes. A "Zoom out" button (magnifier with a minus) then appears under "Zoom in" and steps back.

### 1.9 Geometric shapes [TV for names]

| Section | Tool | Shortcut | Clicks | Notes | Obs. |
|---|---|---|---|---|---|
| Brushes | Brush | | press-drag | Freehand line. | I |
| | Highlighter | | press-drag | Thick translucent freehand stroke. | I |
| Arrows | Arrow marker | | 2 | Fat block arrow. | I |
| | Arrow | | 2 | Trend line with an arrowhead. | I |
| | Arrow mark up, Arrow mark down | | 1 | Small up or down arrow stamp. | I |
| Shapes | Rectangle | ⌥⇧R | 2 | Opposite corners. Outline plus translucent fill. Toolbar adds a background-colour button. | O |
| | Rotated rectangle | | 3 | One edge, then width. | I |
| | Path | | n, double-click or Esc to end | Connected segments with an arrowhead. | I |
| | Circle | | 2 | Centre and radius. | I |
| | Ellipse | | 3 | | I |
| | Polyline | | n, close on first point | Closed polygon. | I |
| | Triangle | | 3 | | I |
| | Arc, Curve, Double curve | | 3-4 | | I |

Plain words for Rectangle: "Box a zone: a consolidation range, a supply or demand area."

### 1.10 Annotation tools [TV for names]

| Section | Tool | Clicks | Notes | Obs. |
|---|---|---|---|---|
| Text and notes | Text | 1 | Click places a box with an "Add text" placeholder already in edit mode; type directly on the chart, click away to finish. Toolbar: text colour, font size (14), settings, lock, anchor toggle, remove, more. | O |
| | Note | 2 | Click 1 is the point being annotated, click 2 is where the label sits; a thin leader line joins them. Label opens in edit mode with "Add text". Toolbar: line colour, background colour, text colour, settings, lock, remove, more. | O |
| | Price note | 2 | Like Note, with the anchored price printed. | I |
| | Pin | 1 | Map pin; text shows on hover. | I |
| | Table | 1 | Editable grid. | I |
| | Callout | 2 | Speech bubble with a pointer. | I |
| | Comment | 1 | Rounded bubble. | I |
| | Price label | 1 | Tag showing the price where you clicked. | I |
| | Signpost | 1 | Marker on a bar with a note. | I |
| | Flag mark | 1 | Small flag. | I |
| Content | Image, Post, Idea | 1 | Embed an image, an X post, a TradingView idea. Need outside services. | I |

### 1.11 Icons [TV]

The flyout is a picker with three tabs, Emojis / Stickers / Icons, with category headers such as "SMILES & PEOPLE". Pick one, then one click stamps it on the chart [inferred].

---

## 2. Selected-drawing toolbar [LIB]

A drawing is selected right after it is drawn, and whenever you click it.

**Selection visuals.** Round handles at each anchor: white fill, 1.5px blue ring, about 10px across. Some tools add square handles for secondary dimensions (channel width, position target/stop/width). The price axis shows a blue label for each anchor price and a pale blue band between them; the time axis does the same with date labels. Hovering a drawing shows the same handles before clicking.

**The floating toolbar.** A white rounded card with a soft shadow, 38px high, floating over the top of the chart (at about x=720, y=53 in my window). A six-dot grip on the left lets you drag it anywhere. Buttons left to right for a Trendline, with exact tooltips:

| Button | Tooltip | Behaviour |
|---|---|---|
| Pencil with a colour bar under it | Line tool colors | Popup: 10 greys, 10 base colours, a 5x10 tint grid, a `+` for a custom colour, an Opacity slider with a % field. |
| "T" with a colour bar | Line tool text colors | Same palette, for the label text. |
| Line sample and `2px` | Line tool width | 1px / 2px / 3px / 4px. |
| Line sample | Style | Line / Dashed line / Dotted line. |
| Hexagon nut | Settings | Opens the settings dialog. |
| Open padlock | Lock | Locks this drawing in place; the icon closes. |
| Bin | Remove | Deletes it. |
| Three dots | More | Visual order, Visibility on intervals, Clone, Copy, Hide. |

Buttons by tool (data from the demo):

| Tool | Buttons |
|---|---|
| Trendline, Ray, Horizontal line, Horizontal ray | line colour, text colour, width, style, settings, lock, remove, more |
| Parallel channel | line colour, background colour, text colour, width, settings, lock, remove, more |
| Rectangle | line colour, background colour, text colour, width, style, settings, lock, remove, more |
| Fib retracement | line colour (rainbow underline, since each level has its own), width, settings, lock, remove, more |
| Long / Short position | text colour, stop-zone colour, target-zone colour, settings, lock, remove, more |
| Price range, Date range, Date and price range | line colour, background colour, text colour, width, settings, lock, remove, more |
| Text | text colour, font size, settings, lock, anchor toggle, remove, more |
| Note | line colour, background colour, text colour, settings, lock, remove, more |

**Right-click menu on a drawing.** Visual order ›, Visibility on intervals ›, Object tree…, Clone (`⌘ Drag`), Copy (`⌘ C`), Lock, Hide, Remove (`⌫`), Settings…

**Settings dialog.** Title is the tool name with a rename pencil. Tabs for a Trendline: Style, Text, Coordinates, Visibility. Text has font size (14) and Text alignment (Top, Center). Coordinates lists `#1 (price, bar)` and `#2 (price, bar)` as editable numbers. Visibility has a row per timeframe unit (Seconds, Minutes, Hours, Days, Weeks, Months). Footer: a Template dropdown, Cancel, Ok. The dialog reopens on the tab last used.

**Editing by mouse.**

- Drag the body to move the whole drawing (verified on a horizontal ray).
- Drag a handle to move that anchor (verified on a Long position's target).
- Double-click a line to edit its text label in place.
- `⌘`-drag clones (listed in the menu; not exercised).
- Delete or Backspace removes the selection (shown as `⌫` in the menu).
- Undo and redo arrows in the top bar cover drawing actions [inferred: `⌘Z` / `⌘⇧Z`; my check of the result failed, so unverified].

---

## 3. Utilities and modes

**Magnet** [TV + LIB]. Click toggles it. The flyout picks Weak magnet or Strong magnet and has a "Snap to indicators" switch. Turning it on shows a one-off bubble starting "Magnet mode is On. Drawing anchors … snap to the closest OHLC or ind…". On the demo with Strong magnet, a click 18px away from a candle landed exactly on that bar's centre and on one of its OHLC prices. Weak magnet [inferred] only snaps when the pointer is already close to an OHLC value; strong always snaps to the nearest one. The Strong icon has two small squiggles under the magnet. The `⌘` in the tooltip means holding Cmd (Ctrl on Windows) flips magnet on temporarily while placing a point [inferred from the hint; not exercised].

**Keep drawing** [LIB]. A toggle. When on, the tool stays armed after each drawing (two horizontal rays placed back to back without re-picking). When off, the tool reverts to the cursor after one drawing.

**Lock** [TV + LIB]. Click locks everything and the tooltip becomes "Unlock drawings and indicators". Flyout: Lock drawings, Lock indicators, Lock all. A locked drawing can still be selected but dragging does not move it (verified).

**Hide** [TV]. Click hides all drawings and the tooltip becomes "Show all drawings"; the icon gains a strike-through. Flyout: Hide drawings, Hide indicators, Hide positions and orders, Hide all. Shortcut `⌘ + ⌥ + H`.

**Remove** [TV + LIB]. Click removes all drawings at once with no confirmation (demo). Flyout rows carry live counts: "Remove 3 drawings", "Remove 1 indicator", "Remove 3 drawings & 1 indicator", and a switch "Always remove locked drawings".

**Active state.** A toggle that is on is drawn as a dark rounded square (about 34px) with the icon in white. An armed tool is a light grey rounded square with the icon unchanged.

**Favourites.** Each flyout row has a hover-only star on the right. [inferred: starred tools appear in a small draggable floating bar.] I could not test this logged out.

**Shift constraint** [LIB]. Holding `⇧` while placing the second point of a Trendline locked it to the nearest of horizontal, 45° and vertical. A drag toward 22° came out exactly horizontal.

**Keyboard shortcuts confirmed on the demo.** `⌥T` arms Trendline. `⌥F` arms Fib retracement. `⌥H` and `⌥V` place a horizontal or vertical line at the pointer straight away. `⇧`+click starts a Measure. Shown in menus but not exercised: `⌥J` Horizontal ray, `⌥C` Crossline, `⌥⇧R` Rectangle, `⌘⌥H` hide all, `⌘C` copy, `⌫` remove.

`Esc`: my automated Esc presses did not disarm an armed tool on the demo (the button stayed highlighted). That may be a focus quirk of the automation. Treat "Esc returns to the cursor" as unverified.

---

## 4. Chart behaviours [TV unless marked]

**Legend (top left).** Line 1: symbol logo, `Bitcoin / TetherUS · 1W · Binance`, then status pills. Line 2: `O60,013.02 H61,500.00 L40,832.87 C46,694.97 −13,318.05 (−22.19%)`. The letters are dark; the values, change and percent are all green or all red according to that bar's direction. It shows the bar under the crosshair, and the latest bar when the pointer is off the chart. Line 3 on the main site is a pair of SELL / BUY price buttons with the spread between them. Then one line per indicator: `Vol · BTC 470.82 K`. Hovering an indicator line reveals Hide, Settings, Remove, More. A small chevron button collapses the indicator lines.

**Crosshair.** Grey dashed horizontal and vertical lines. A dark pill with white text on the price axis shows the price (`102,617.72`) and one on the time axis shows the date (`Mon 28 Jul '25`). To the left of the price pill is a round `+` button (the "Plus button" in the scale menu) [inferred: opens add alert / add order / draw horizontal line here].

**Price axis extras.** Last price as a red or green label with a countdown to bar close under it (`46,694.97` / `11:21:03`) and a dotted line across the chart at that price. Volume has its own small label.

**Mouse.** Vertical wheel zooms the time axis in and out. A toast on first use says "Press and hold ⌘ while zooming to maintain the chart position". Horizontal wheel or trackpad swipe scrolls through time. Drag on the chart pans. Hovering the lower middle of the chart reveals a row of round buttons: Zoom out, Zoom in, Scroll to the left, Scroll to the right, Reset chart view, and at the right edge "Scroll to the most recent bar".

**Reset.** `⌥R` or right-click → "Reset chart view" restores the default zoom and position (verified).

**Double-click.** On empty chart space: nothing visible happened. On a trend line: edits its label. I dragged and double-clicked the price and time axes but did not check the result. [inferred: dragging an axis stretches that scale and turns Auto off; double-clicking it resets.]

**Right-click on the chart.** Reset chart view (`⌥R`), Copy price 109,208.53, Paste (`⌘V`), Add alert on BTCUSDT at 109,208.53… (`⌥A`), Sell 1 BTCUSDT @ … limit (`⌥⇧S`), Buy 1 BTCUSDT @ … stop, Add order on BTCUSDT at … (`⇧T`), Lock vertical cursor line by time, Table view, Object tree, Remove 1 indicator, Settings…

**Price-scale menu** (right-click the axis, or the gear at its bottom). Auto (fits data to screen) ✓, Lock price to bar ratio, Scale price chart only, Invert scale (`⌥I`), then a radio group Regular ✓ / Percent (`⌥P`) / Indexed to 100 / Logarithmic (`⌥L`), Move scale to left, Labels ›, Lines ›, Plus button ✓, More settings…

**Time-axis menu.** Time zone, Session breaks, More settings…

**Bottom bar.** Left: range tabs 1D 5D 1M 3M 6M YTD 1Y 5Y All (tooltips like "5 years in 1 week intervals") and a "Go to" calendar button. Right: clock with timezone. The demo also has three text toggles at the far right, `%`, `log`, `auto`, where the active one has a grey pill background. The main site exposes "Auto (fits data to screen)" and "Logarithmic" buttons in the same corner.

**Typing.** Any letter opens Symbol search with that letter typed. Digits open a change-interval box; `1W` then Enter switched the demo to weekly. [LIB]

---

## 5. Icon visual language

For drawing original icons in the same family. Described from enlarged screenshots only.

**Canvas and stroke.** 28x28 box. Monoline, about 1px stroke, near-black (`#131722` range) on white, no fills except tiny details. Square-ish line ends, mitred corners; curves are simple arcs. Icons are light and airy: most of the box is empty.

**Anchor dots.** The signature motif. Every point the user will click is a small hollow circle, about 3-4px across, same 1px stroke, white inside. Lines stop at the circle's edge and do not pass through it. A line that continues past an anchor (ray, extended line) visibly resumes on the other side.

**Per icon.**

| Icon | Depiction |
|---|---|
| Cross | Four short strokes forming a plus with a gap in the middle. |
| Dot | A single small filled dot. |
| Arrow | Classic pointer outline, tilted. |
| Demonstration | A circle with a small pointer arrow inside. |
| Magic | A wand at 45° with small sparkles at its tip. |
| Eraser | A slanted rubber block outline on a baseline. |
| Trendline | A 45° line rising left to right, a ring at each end. |
| Ray | Same, but the line runs on past the upper ring to the corner. |
| Info line | Trendline with a small rounded rectangle tucked under it at lower right. |
| Extended line | Line overshoots both rings. |
| Trend angle | Trendline plus a horizontal baseline from the lower ring and a small arc between them. |
| Horizontal line | A flat line with one ring in the middle. |
| Horizontal ray | A flat line with a ring at the left end. |
| Vertical line | An upright line with a ring in the middle. |
| Crossline | A plus with a ring at the crossing. |
| Parallel channel | Two parallel 45° lines, two rings on one, one on the other. |
| Regression trend | A slanted parallelogram with a diagonal through it and rings on the left and right. |
| Flat top/bottom | One rising line over one flat line, rings at the ends. |
| Disjoint channel | Two lines fanning out from the left, rings at the ends. |
| Pitchfork family | Three parallel slanted prongs from a short crossbar, three rings; Schiff variants add a baseline, Inside has upright prongs. |
| Fib retracement (group default) | Four stacked horizontal lines, a ring at the right end of the top one and the left end of the bottom one. |
| Other fib tools | The same lines-and-rings idea bent into the tool's shape: slanted lines (channel), upright lines (time zone), concentric circles, a spiral, nested arcs, a quarter fan. |
| Gann box / squares | A square grid with a ring on two opposite corners; the squares add diagonals. |
| Gann fan / Pitchfan | Rays fanning from one ring at lower left. |
| XABCD pattern (group default) | Two triangles meeting at a middle point like a bow tie, five rings. |
| Elliott icons | A small zig-zag of rings with two tiny bold labels above (`1 5`, `A C`, `W Y`…). |
| Cycles | Upright lines with rings; a row of small arcs; a sine curve with a ring. |
| Long position (group default) | Three horizontal lines (target, entry, stop), a ring at the left of the top and bottom ones, and a small bold `L` between the upper pair. |
| Short position | Same with a small `S` between the lower pair. |
| Position forecast / Bars pattern / Ghost feed | Three or four tiny candlesticks; Ghost feed adds rings at each end. |
| Sector | A quarter-circle wedge with three rings. |
| Anchored VWAP | Candles with a line through them and one ring. |
| Volume profiles | Short horizontal bars of different lengths off a vertical spine, with rings. |
| Price range | A vertical arrow between a top and a bottom line, rings at opposite corners. |
| Date range | A horizontal arrow between a left and a right line, rings at opposite corners. |
| Date and price range | A square with rings on two corners and a crossed pair of arrows inside. |
| Brush (group default) | A teardrop brush head lying on a baseline with a small curved stroke leaving its tip. |
| Highlighter | A chisel-tip marker on a baseline. |
| Arrow marker | A fat outlined arrow pointing up-right. |
| Arrow | A line with a small filled arrowhead and two rings. |
| Arrow mark up / down | A chunky outlined arrow. |
| Rectangle | A square with a ring on each corner. |
| Rotated rectangle | A tilted rectangle with rings on corners and mid-edges. |
| Path | A zig-zag ending in an arrowhead, rings at the bends. |
| Circle | A circle with a ring at the centre and one on the edge. |
| Ellipse | An ellipse with four rings at the extremes. |
| Polyline / Triangle / Arc / Curve / Double curve | The shape itself with a ring at each vertex or control point. |
| Text (group default) | A serif capital T. |
| Note | A small box with a T inside, on a stem ending in a ring. |
| Price note | The same with a `$`. |
| Pin | A map pin with a circle inside. |
| Table | A rounded rectangle with one column line and two row lines. |
| Callout | A square speech bubble with the tail at lower left. |
| Comment | A bubble rounded on three corners. |
| Price label | A speech bubble whose tail ends in a ring. |
| Signpost | A circle with a star inside, on a stem. |
| Flag mark | A swallow-tail flag on a pole. |
| Image / Post / Idea | A framed landscape; an X glyph; a light bulb. |
| Icon (group default) | A smiling face in a circle. |
| AI range | A four-point sparkle between two tall vertical bars. |
| Measure | A ruler at 45° with five tick marks. |
| Zoom in / out | A magnifier with `+` or `−`, handle to lower right. |
| Magnet | A horseshoe magnet, poles down, a line across each pole tip. Strong adds two squiggles under the poles. |
| Keep drawing | A pencil at 45° with a small open padlock at lower right. |
| Lock | An open padlock with a keyhole dot; closed when on. |
| Hide | An eye with a tiny brush at lower right; struck through when on. |
| Remove | A bin with a lid and handle. |
| Object tree | Two stacked rhombus layers. |
| Edit toolbar | Pencil, T, paint bucket (each with a colour bar under it), a hexagonal nut for settings, padlock, bin, three small circles for More, a 2x3 dot grip. |

---

## 6. Gap list vs TradeCraft

What TradeCraft has today (`web/js/drawings.js`, `web/js/app.js` `buildDrawbar`/`setTool`/`bindKeys`, `web/js/chart.js` `onClick`/`adjustPoint`/`startDrag`, `web/css/app.css` `.drawbar`):

- A flat 44px column of 14 tool buttons with no groups or flyouts: Cursor, Trend line, Ray, Extended line, Horizontal line, Horizontal ray, Vertical line, Parallel channel, Rectangle, Fib retracement, Price range / measure, Long position, Short position, Text note. Then Alert, Delete selected, Remove all.
- Tooltips are native `title` attributes holding only the label.
- Icons are 24-box paths with small solid-looking 1.6-radius circles.
- Drawings are click-click, stored as time/price points, selectable, movable by body or by anchor.
- Shift locks to 45° steps. Ctrl/Cmd held snaps to the bar's nearest OHLC.
- "Keep the tool" exists, but as a select in the settings modal (`stayInDrawMode`), not on the toolbar.
- Esc returns to the cursor; Delete/Backspace removes the selection; typing a letter opens symbol search (same as TradingView).
- Remove all asks for confirmation with `confirm()`.

### P0: needed before it reads as the same toolbar

1. **Groups and flyouts.** Eight group buttons with a hover chevron, a flyout with section headers, right-aligned shortcuts, and the group button remembering the last tool used. Today every tool is its own button.
2. **Tooltips.** Styled pill tooltips with TradingView's exact names and key hints (section 1.1). Names to change: "Trend line" → "Trendline", "Fib retracement" stays, "Text note" → "Text" (and a separate "Note"), "Price range / measure" splits in three plus Measure. For beginners, the plain-words lines in section 1 could be a second line in the tooltip or a subtitle in the flyout row; TradingView itself shows only the name.
3. **Selected-drawing toolbar.** Nothing like it exists. Needs colour, width, style, settings, lock, remove, more (clone, copy, hide, visual order). All drawings are currently one hard-coded blue at 1.5px (`COLORS.line`), with no per-drawing style in the data model beyond an unused `d.color`.
4. **Measure as a transient tool.** TradeCraft's `measure` is a saved drawing showing `+diff (+pct%)  N bars` in green or red. TradingView has a transient Measure (ruler button, Shift+click, vanishes on next click, blue, three-line label with ticks, days and volume) and three persistent tools: Price range, Date range, Date and price range. Missing from TradeCraft's label: tick count, time span, volume.
5. **Long / Short position.** TradeCraft uses 2 clicks (entry, then stop and width) with a fixed 2R target and three plain labels. TradingView uses 1 click with default size, four handles (target, entry, stop, width), separately draggable target and stop, the labels in 1.6 (distance, %, ticks, amount, open/closed P&L, qty, risk/reward ratio), an account-size and risk dialog, and three price-axis labels. TradeCraft stores only two points, so target cannot be moved independently.
6. **Bottom utilities.** Missing: Magnet toggle with weak/strong, Keep drawing toggle on the toolbar, Lock all, Hide all, Remove with counts and options, Zoom in box, Zoom out.
7. **Icons.** Redraw in the 28-box, 1px, hollow-ring language of section 5. Current long/short icons are two stacked rectangles; TradingView's are three lines with an L or S. Current fib is four dashed lines with no rings. Current channel has no rings. Current text is a sans T without serifs.

### P1: behaviours a user will notice

8. **Axis feedback for a selected drawing.** Price labels and a tinted band on the price axis, date labels on the time axis. TradeCraft draws the price as text inside the chart for horizontal lines only.
9. **Horizontal line / ray / vertical line labels on the axes** in the line's colour, instead of in-chart text.
10. **Fib retracement look.** Per-level colours, translucent bands, the `0.618 (price)` label format on the left, dashed grey anchor diagonal. TradeCraft draws all levels grey with no bands and includes 1.618 inside its fixed list.
11. **Parallel channel.** Dashed mid line and six handles (width draggable from the mid-edge squares). TradeCraft has three anchors and no mid line.
12. **Text.** Inline editing on the chart with an "Add text" placeholder, and double-click a line to label it. TradeCraft uses `prompt()` and draws white text on a blue box.
13. **Right-click menu on drawings and on the chart.** None today.
14. **Settings dialog per drawing** with Style / Text / Coordinates / Visibility tabs and templates.
15. **Keyboard.** `⌥T`, `⌥H`, `⌥V`, `⌥F`, `⌥J`, `⌥C`, `⌥⇧R`, Shift+click measure, `⌘⌥H`, `⌥R` reset view. `bindKeys` currently returns early on any Alt/Ctrl/Meta combination, so these keys are free.
16. **Cursor modes.** Cross, Dot, Arrow, Demonstration, Eraser. TradeCraft has one cursor.
17. **Handle style.** White fill with blue ring matches already; add hover-to-show handles and square handles for secondary dimensions.
18. **Remove all** without a blocking `confirm()`, relying on undo instead; and undo/redo for drawing actions in general (I found none in the drawing code).
19. **Panning while a tool is armed.** TradeCraft disables scroll and scale for any non-cursor tool (`setInteractive(false)`). Not checked on TradingView.

### P2: breadth

20. Missing tools in groups that already half-exist: Info line, Trend angle, Crossline, Regression trend, Flat top/bottom, Disjoint channel, pitchforks; Trend-based fib extension and the other fib and Gann tools; Brush, Highlighter, arrows, Circle, Ellipse, Triangle, Path, Polyline, curves; Note, Price note, Callout, Comment, Price label, Pin, Signpost, Flag mark, Table.
21. Whole groups: Patterns (XABCD, Elliott, cycles), Icons/emoji, volume-based tools (Anchored VWAP, volume profiles; TradeCraft has `volume-profile.js` as an indicator, which may cover part of this).
22. Favourites bar, object tree, visibility per timeframe, visual order, clone by modifier-drag, copy/paste of drawings.
23. Chart level: price-scale menu (Percent, Indexed to 100, Invert, Lock ratio), the `%` / `log` / `auto` toggles as a set (TradeCraft has a single log button in the top bar), hover navigation buttons, crosshair `+` button, bar-close countdown under the last-price label, press-and-hold values tooltip.

### TradeCraft has, TradingView's toolbar does not

The Alert button ("Alert when price crosses the selected line") and Delete-selected button live in the drawbar. In TradingView, alert-on-drawing sits in the drawing's own toolbar or right-click menu on the logged-in site [inferred, not visible on the demo], and delete is the bin in the floating toolbar. If the toolbar is to match exactly, these two move to the selected-drawing toolbar.

---

## 7. Open questions

1. **Scope.** "Match exactly in tool set" means about 95 tools. Should the first build ship every flyout row (unbuilt ones disabled or hidden), or only the rows TradeCraft can draw, growing over time? The P0/P1/P2 split above assumes the second.
2. **Rows that depend on TradingView services** (Post, Idea, Image upload, AI range, stickers): leave out, or keep as placeholders?
3. **Beginner help.** TradingView's tooltips show only the name. The owner wants beginners to understand each tool, so where should the plain-words description go: a second tooltip line, a subtitle in the flyout row, or a help panel? This is the one place the brief asks for more than TradingView has.
4. **Shortcut display.** I saw macOS glyphs (`⌥ T`). On Windows TradingView shows `Alt + T` [inferred]. Which should TradeCraft print, or both by platform?
5. **Position defaults.** Is the default box size a fixed share of the visible range (it looked like about 30% of price range and 23 bars at this zoom)? I saw one zoom level only, so the rule is a guess.
6. **Unverified items to re-check with a logged-in account or by hand:** Esc disarming a tool; undo/redo keys for drawings; Cmd/Ctrl as a temporary magnet; weak versus strong magnet threshold; the colour of a downward Measure; the favourites star tooltip and bar; price-axis drag and double-click reset; panning while a tool is armed; the Object tree tooltip; every row marked "I" in section 1.
7. **Logged-in main site differences.** The demo may lag or differ from tradingview.com (for example an alert button in the drawing toolbar). If exactness matters at that level, someone with an account should spot-check sections 2 and 3.
8. **Data model.** Per-drawing style, lock, hidden, text, and extra anchors (position target, channel width) are needed for P0. Existing saved drawings have only `id`, `type`, `points`, and sometimes `text`/`rr`; a migration rule is needed (for long/short, derive the target from `rr`).
