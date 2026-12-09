# TradingView drawing toolbar: spec for TradeCraft

Researched 2026-12-06 in a 1440x900 browser, logged out, macOS key glyphs.

## Where each fact comes from

Logged-out tradingview.com blocks every drawing tool. Picking any tool from a flyout opens a modal, "Unlock all drawings for your analysis. Join for free to access trendline and every other drawing tool." I did not sign in. Only Measure, Zoom in, the cursor modes and the toggle buttons work there.

So the facts below carry one of three labels:

- **[TV]** observed on `tradingview.com/chart/?symbol=BINANCE:BTCUSDT&interval=1W`, logged out. Toolbar layout, every flyout, tooltips, icons, Measure, Zoom, cursors, toggles, context menus, chart behaviour.
- **[LIB]** observed on TradingView's own public Advanced Charts demo, `charting-library.tradingview-widget.com`, switched to BTCUSD (Binance) 1W. Same toolbar and drawing engine, no login gate. All actual drawing, the selected-drawing toolbar, settings dialogs, magnet, Shift, lock, eraser, Alt shortcuts.
- **[inferred]** not drawn or not verified. Based on the tool's name, icon, and general knowledge of TradingView. Verify before relying on it.

The demo and the main site may differ in small ways (the main site has an extra "AI range" button and an alert entry in menus). Treat [LIB] as "how TradingView's drawing engine behaves", not as a pixel record of the logged-in main site.

Reference screenshots were kept in `.playwright-mcp/` inside the research checkout (git-ignored, not in the repo). The spec stands without them: every fact a builder needs is written here, and the screenshots are not a source for drawing icons. No TradingView SVGs or other assets were saved.

Rows marked **I** (inferred) in the tables below must be checked by hand on TradingView before the drawing-breadth stage builds them.

Measured on 2026-12-08 for stage 2: `tradingview-ui-measurements.md`, section 24 (the column, flyouts, tooltips, favourites, Measure, Zoom, cursors, axes, on tradingview.com) and section 25 (the stage 2 tools, their handles, toolbar, settings and default sizes, on TradingView's chart widget). Where a number or a default there differs from this spec, the measurement wins. What it changes here: a Rectangle's default colour is purple (#9c27b0), not the blue of 1.13; the flyout shows a "Lines" header like every other section; the Cursors flyout also has Horizontal cursor and Vertical cursor; each flyout row has a help button beside the star; the visitor's page has no Object tree button in the column; a Long or Short position's default size is 20% of the price range of the bars in view, not about 30% of the visible range; a double click on a line did nothing in the widget, and its text is added from the "Add text" hint on the selected line.

Measured on 2026-12-09 for stage 2: `tradingview-ui-measurements.md`, section 30 (what sections 24 and 25 left open, without an account: a point on another timeframe, dashes and hit distances, the colour picker, ranges, Fib levels, the channel's handles, positions' PnL, Text, undo, indicator panes, the navigation row, the long-press values box, a narrow window, the scale menus). Where it differs from this spec it wins too: section 4's row of round buttons shows only while the pointer is near it (30.8), and a point saved on one timeframe is drawn on another on the bar that holds its time (30.1).

### Text and assets

- Tool names, menu labels and short tooltips are kept exactly as TradingView writes them ("Trendline", "Lock drawings and indicators"), because the toolbar must match.
- Sentence-length TradingView strings are reworded in our own words, never copied. That covers the magnet tooltip, the one-off bubbles and toasts ("Hold ⌥ for temporary drawing", "Press and hold ⌘ while zooming…", "Press and hold to see detailed chart values", the "Magnet mode is On" bubble) and the login modal. The quotes in this spec record what TradingView shows; the app's own wording is written in stage 2.
- Every plain-words description in this spec is our own writing.
- Left out: the Stickers and Icons tabs of the Icons picker (TradingView's artwork), and Post, Idea and AI range (they need TradingView's services). Image stays, as a picture from the user's computer.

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
- Tooltips are dark rounded pills that appear to the right of the button after a short hover delay. The hint part (key glyphs) is rendered in the same pill after the name. [TV] TradeCraft adds the tool's plain-words description as a second line in the same pill (the owner's decision).
- Flyout rows have no separate tooltip on TradingView. The row label is the name. TradeCraft gives each row the same two-line tooltip as a toolbar button, shown to the right of the flyout. Each row has a hover-only action button on its right edge; from the markup this is the favourite star [inferred: tooltip "Add to favorites", and favourited tools appear in a small floating favourites bar].

Flyout layout [TV]: opens to the right of the column at x=53, white card with rounded corners and shadow. Rows are about 40px tall: 28px icon, label, then the shortcut right-aligned in grey. Sections have a small grey upper-case header with wide letter spacing (LINES is implied for the first section and not printed in two of the flyouts) and a 1px divider above. The selected item in the Cursors and Magnets menus is a dark filled row with white text.

Names are in sentence case exactly as below. Note the spelling "Trendline" (one word) and "Crossline".

### 1.2 Cursors [TV]

| Tool | Shortcut | What it does | Plain-words description |
|---|---|---|---|
| Cross | | Default. Thin crosshair that follows the mouse. | The normal pointer: two thin lines show the exact price and time under your mouse. |
| Dot | | Mouse pointer becomes a small dot; crosshair lines still drawn. | Like Cross, but the pointer itself is a small dot. |
| Arrow | | Normal OS arrow pointer; no crosshair until you hover data. | A plain mouse arrow, for when the crosshair lines get in the way. |
| Demonstration | | Presentation pointer. Holding `⌥` and dragging paints a thick translucent pink stroke that fades away. A toast says "Hold ⌥ for temporary drawing". | For showing a chart to someone: hold Alt (⌥ on a Mac) and drag to draw a mark that fades by itself. |
| Magic | | Not tested. [inferred: decorative sparkle trail cursor] (I) | A decorative pointer for presentations. |
| Eraser | | Stays armed. Each click on a drawing deletes it (verified on the demo: 2 drawings became 1). [LIB] | Click any drawing to delete it. Stays on until you pick another tool. |
| Values tooltip on long press | | Switch at the bottom of the menu, on by default. Press and hold on the chart to get a floating box with that bar's values. A hint bubble "Press and hold to see detailed chart values" advertises it. | Press and hold on a bar to see all its values in a small box. |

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
| Pitchforks | Pitchfork | | 3 | Pivot, then the two swing points. Median line plus parallels. | Three parallel lines drawn from three swing points; price often drifts back to the middle one. | I |
| | Schiff pitchfork | | 3 | As Pitchfork; the median starts from a shifted point. | A pitchfork whose starting point is moved halfway toward the second point, for flatter trends. | I |
| | Modified Schiff pitchfork | | 3 | As Schiff, shifted differently. | Another shifted pitchfork, between the plain and the Schiff version in steepness. | I |
| | Inside pitchfork | | 3 | As Pitchfork, a different median construction. | A pitchfork variant with a different starting point for its middle line. | I |

### 1.4 Gann and Fibonacci tools [TV for names]

| Section | Tool | Shortcut | Clicks | Shows | Plain-words description | Obs. |
|---|---|---|---|---|---|---|
| Fibonacci | Fib retracement | ⌥F | 2 | Click 1 is level **1**, click 2 is level **0**. Horizontal levels 0, 0.236, 0.382, 0.5, 0.618, 0.786, 1 between the two prices (more below 1, e.g. 1.618, in a blue zone that ran off the bottom of my view). Each level is its own colour (grey, red, orange, green, teal, cyan, grey) with a translucent band between levels. Labels on the left: `0.618 (71,299.42)`. A dashed grey diagonal joins the two anchors. Levels span only the x-range between the clicks. | Draw from the start of a move to its end. The lines mark where a pullback commonly pauses. | O |
| | Trend-based fib extension | | 3 | Move start, move end, pullback end; projects targets. | Estimates how far the next leg may go. | I |
| | Fib channel | | 3 | Fib ratios as parallel sloped lines. | Fibonacci levels drawn as sloped parallel lines, for markets that trend. | I |
| | Fib time zone | | 2 | Vertical lines at Fibonacci bar counts. | Vertical lines spaced by Fibonacci numbers of bars, hinting when a turn may come. | I |
| | Fib speed resistance fan | | 2 | Lines from one point at Fib fractions of the move. | Lines fanning out from the start of a move; price often reacts when it reaches one. | I |
| | Trend-based fib time | | 3 | Time projections from a move and its pullback. | Estimates possible turning dates from how long an earlier move and its pullback took. | I |
| | Fib circles | | 2 | Concentric circles at Fib distances. | Circles at Fibonacci distances around a point, mixing price and time. | I |
| | Fib spiral | | 2 | A golden-ratio spiral. | A golden-ratio spiral laid over the chart to look for turning points. | I |
| | Fib speed resistance arcs | | 2 | Arcs at Fib distances from the move's start. | Arcs at Fibonacci distances from a move's start, marking where a pullback may stop. | I |
| | Fib wedge | | 3 | Fib levels as arcs inside a wedge. | Fibonacci levels drawn as arcs between two lines from one point. | I |
| | Pitchfan | | 3 | A fan through pitchfork-style levels. | A fan of lines from one point, spaced like the lines of a pitchfork. | I |
| Gann | Gann box | | 2 | Box divided at Gann and Fib fractions. | A box split into fractions of price and time, to see where the two meet. | I |
| | Gann square fixed | | 2 | Fixed-ratio Gann grid. | A Gann grid with a fixed shape, for comparing moves in price and time. | I |
| | Gann square | | 2 | Gann grid sized to the move, with diagonals. | A Gann grid you size to a move; its diagonals mark price and time in balance. | I |
| | Gann fan | | 2 | Lines at Gann angles (1×1, 1×2…) from one point. | Lines from one point at fixed angles; the 1×1 line is where price and time move in balance. | I |

### 1.5 Patterns [TV for names, none drawn]

Every row here is I. Clicks are inferred: one per labelled point.

| Section | Tool | Clicks | Plain-words description |
|---|---|---|---|
| Chart patterns | XABCD pattern | 5 | Join five swing points X, A, B, C, D; the ratios between the legs show whether it fits a harmonic pattern. |
| | Cypher pattern | 5 | A five-point harmonic pattern with its own set of leg ratios. |
| | Head and shoulders | 7 | Mark a peak between two lower peaks and the neckline under them: a common reversal shape. |
| | ABCD pattern | 4 | Four points where two legs are about the same size; the ratios show how close. |
| | Triangle pattern | 4 | Four points that outline a narrowing triangle. |
| | Three drives pattern | 7 | Three pushes in one direction, each measured against the last; often seen before a reversal. |
| Elliott waves | Elliott impulse wave (1·2·3·4·5) | 6 | Number the five waves of a trending move. |
| | Elliott correction wave (A·B·C) | 4 | Letter the three waves of a pullback. |
| | Elliott triangle wave (A·B·C·D·E) | 6 | Letter the five waves of a sideways triangle. |
| | Elliott double combo wave (W·X·Y) | 4 | Label a pullback made of two parts. |
| | Elliott triple combo wave (W·X·Y·X·Z) | 6 | Label a pullback made of three parts. |
| Cycles | Cyclic lines | 2 | Vertical lines repeated every so many bars, to look for regular cycles. |
| | Time cycles | 2 | Arcs repeated at a fixed interval along the time axis. |
| | Sine line | 2 | A sine wave with a period you set, to compare with price swings. |

The Elliott names include the middle dots and brackets exactly as written. Elliott click counts include the starting point [inferred].

### 1.6 Forecasting and measurement tools

| Section | Tool | Clicks | Shows | Plain-words description | Obs. |
|---|---|---|---|---|---|
| Forecasting | Long position | **1** | One click sets the entry price and left edge. The box appears with default size: on BTC weekly, target and stop each about 30% of the visible price range away (risk/reward 1) and about 23 bars wide. Green zone above entry (profit), red zone below (loss). Label above the target: `Target: 21,895.65 (30.473%) 2,189,565, Amount: 1250` (price distance, %, ticks, account value if hit). Label below the stop: `Stop: 21,895.65 (30.473%) 2,189,565, Amount: 750`. Centre label on a green or red pill: `Open PnL: 12,602.12, Qty: 0.011` / `Risk/reward ratio: 1`. A darker inner zone and dashed line trace price from entry to the latest bar. Four handles: target (top-left, square), entry (left, round), stop (bottom-left, square), width (right end of the entry line, square). Dragging the target or stop handle changes that level and the ratio updates live. Three price labels on the axis: target (green), entry (grey), stop (red). | Plan a buy: where you get in, where you take profit, where you give up. Shows how much you risk for how much you could gain. | O |
| | Short position | **1** | Mirror image: red stop zone above entry, green target zone below. When price has already reached the target the centre label reads `Closed PnL: 21,895.65, Qty: 0.011`. | Plan a sell-short: profit if price falls. | O |
| | Position forecast | 2 | Not drawn. | Sketch where you expect price to go next, with the expected change shown. | I |
| | Bars pattern | 2 | Not drawn. | Copy a run of bars and place it elsewhere, to compare or to project. | I |
| | Ghost feed | 2+ | Not drawn. | Draw imaginary future candles by hand. | I |
| | Sector | 3 | Not drawn. | A wedge from one point, marking a range of price and time. | I |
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

Plain-words description: "A quick ruler: shows the price change, percent, bars and time between two clicks, and disappears on your next click."

### 1.8 Zoom in [TV]

Two clicks mark opposite corners of a blue box and the chart zooms to that box on both axes. A "Zoom out" button (magnifier with a minus) then appears under "Zoom in" and steps back.

Plain-words descriptions. Zoom in: "Click two corners of a box and the chart zooms to just that area." Zoom out: "Goes back to the view before your last zoom."

### 1.9 Geometric shapes [TV for names]

| Section | Tool | Shortcut | Clicks | Notes | Plain-words description | Obs. |
|---|---|---|---|---|---|---|
| Brushes | Brush | | press-drag | Freehand line. | Draw freehand on the chart, like a pen. | I |
| | Highlighter | | press-drag | Thick translucent freehand stroke. | A thick see-through stroke to highlight an area. | I |
| Arrows | Arrow marker | | 2 | Fat block arrow. | A big arrow to point at something on the chart. | I |
| | Arrow | | 2 | Trend line with an arrowhead. | A line with an arrowhead, to show a direction. | I |
| | Arrow mark up | | 1 | Small up arrow stamp. | A small up arrow stuck to a bar. | I |
| | Arrow mark down | | 1 | Small down arrow stamp. | A small down arrow stuck to a bar. | I |
| Shapes | Rectangle | ⌥⇧R | 2 | Opposite corners. Outline plus translucent fill. Toolbar adds a background-colour button. | Box a zone: a range price is stuck in, or an area where buyers or sellers stepped in. | O |
| | Rotated rectangle | | 3 | One edge, then width. | A box you can tilt, for zones that slope with the trend. | I |
| | Path | | n, double-click or Esc to end | Connected segments with an arrowhead. | Connected lines ending in an arrow, to sketch the route you expect price to take. | I |
| | Circle | | 2 | Centre and radius. | A circle, to ring an area. | I |
| | Ellipse | | 3 | | An oval, to ring an area that is wider than it is tall. | I |
| | Polyline | | n, close on first point | Closed polygon. | A closed shape with as many corners as you need. | I |
| | Triangle | | 3 | | A three-cornered shape, for outlining a triangle on the chart. | I |
| | Arc | | 3 | | A curved line through three points. | I |
| | Curve | | 3 | | A smooth curve, for sketching a rounded move. | I |
| | Double curve | | 4 | | An S-shaped curve. | I |

### 1.10 Annotation tools [TV for names]

| Section | Tool | Clicks | Notes | Plain-words description | Obs. |
|---|---|---|---|---|---|
| Text and notes | Text | 1 | Click places a box with an "Add text" placeholder already in edit mode; type directly on the chart, click away to finish. Toolbar: text colour, font size (14), settings, lock, anchor toggle, remove, more. | Type a note straight onto the chart. | O |
| | Note | 2 | Click 1 is the point being annotated, click 2 is where the label sits; a thin leader line joins them. Label opens in edit mode with "Add text". Toolbar: line colour, background colour, text colour, settings, lock, remove, more. | A note with a thin line pointing at the exact spot it is about. | O |
| | Price note | 2 | Like Note, with the anchored price printed. | A note that also shows the price of the spot it points at. | I |
| | Pin | 1 | Map pin; text shows on hover. | A small pin whose note shows when you hover over it. | I |
| | Table | 1 | Editable grid. | A small grid of text you fill in on the chart. | I |
| | Callout | 2 | Speech bubble with a pointer. | A speech bubble pointing at a spot. | I |
| | Comment | 1 | Rounded bubble. | A rounded bubble holding a comment. | I |
| | Price label | 1 | Tag showing the price where you clicked. | A tag that shows the price where you clicked. | I |
| | Signpost | 1 | Marker on a bar with a note. | A marker above a bar with a short note. | I |
| | Flag mark | 1 | Small flag. | A small flag to mark a bar. | I |
| Content | Image | 1 | Embed an image. TradingView uploads it; TradeCraft takes a file from the user's computer. | Put a picture from your computer on the chart. | I |
| | Post, Idea | 1 | Embed an X post or a TradingView idea. Need TradingView's services; left out. | | I |

### 1.11 Icons [TV]

The flyout is a picker with three tabs, Emojis / Stickers / Icons, with category headers such as "SMILES & PEOPLE". Pick one, then one click stamps it on the chart [inferred]. TradeCraft keeps the Emojis tab only, drawn from an open-licence emoji font; Stickers and Icons are TradingView's artwork and are left out.

Plain-words description for the Icons button: "Stamp an emoji on the chart to mark a moment."

### 1.12 Toolbar buttons outside the flyouts

| Button | Plain-words description |
|---|---|
| Measure | See section 1.7. |
| Zoom in, Zoom out | See section 1.8. |
| Magnet | Makes new points jump to the nearest open, high, low or close of a bar, so lines start exactly on a price. |
| Weak magnet, Strong magnet (menu) | Weak snaps only when you are already close to a price; Strong always snaps to the nearest one. |
| Keep drawing | Keeps the same tool picked after you finish a drawing, so you can draw several in a row. |
| Lock | Stops drawings and indicators from being moved by accident. |
| Hide | Hides all drawings so you see the bare chart; click again to bring them back. |
| Remove | Deletes all drawings, or indicators too from its menu. Undo brings them back. |
| Object tree | A list of everything on the chart, to select, hide or reorder it. |
| AI range | Left out: needs TradingView's services. |

### 1.13 Colours as theme tokens

The spec above was observed in TradingView's light theme. Each colour maps to a token in `web/css/app.css` (the desktop's `theme` package uses the same names); dark values come from `app.css`. Tokens marked *new* don't exist in `app.css` yet; their dark values are to be sampled from TradingView's dark theme in stage 2.

| Element | Observed (light) | Token | Light | Dark |
|---|---|---|---|---|
| Toolbar background | white | `--bg` | `#ffffff` | `#131722` |
| Icon stroke, button text | near-black | `--text` | `#131722` | `#d1d4dc` |
| Separators, card borders | thin grey line | `--border` | `#e0e3eb` | `#2a2e39` |
| Button hover, armed tool | light grey rounded square | `--hover` | `#eef0f6` | `#2a2e39` |
| Flyout header, shortcut text | grey | `--muted` | `#6a6d78` | `#787b86` |
| Flyout, menu and selected-drawing toolbar card | white, rounded, soft shadow | `--menu-bg` *new*, `--shadow` | `#ffffff`, `0 8px 32px rgba(0,0,0,.15)` | sample; `0 8px 32px rgba(0,0,0,.45)` |
| Toggle on, selected menu row | dark rounded square, white icon | `--toggle-on-bg` *new* | `#131722` | sample |
| Tooltip pill | dark pill, white text | `--tooltip-bg` *new* | `#131722` | sample |
| Default drawing colour, handle ring, selection axis labels, Measure box and label | blue | `--accent` | `#2962ff` | `#2962ff` |
| Selection band on the axes | pale blue | `--accent-soft` | `rgba(41,98,255,.12)` | `rgba(41,98,255,.18)` |
| Handle fill | white | (fixed) | `#ffffff` | `#ffffff` |
| Position target zone, profit labels | green | `--up` | `#089981` | `#089981` |
| Position stop zone, loss labels | red | `--down` | `#f23645` | `#f23645` |
| Fib levels | grey, red, orange, green, teal, cyan, grey | per level, in `style.levels` | sample in stage 2 | same as light |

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

**Undo in TradeCraft (decided).** As TradingView, an undo stack in stage 2 covers drawing actions: create, move, resize, style and settings changes, lock, hide, remove and remove all. Removing happens at once with no confirmation, and undo brings it back. Undo and redo buttons sit in the top bar, on `⌘Z` and `⌘⇧Z` (Ctrl + Z and Ctrl + Y on Windows and Linux [inferred, verify with the other unverified keys]). The stack is per window and is not saved across restarts.

---

## 3. Utilities and modes

**Magnet** [TV + LIB]. Click toggles it. The flyout picks Weak magnet or Strong magnet and has a "Snap to indicators" switch. Turning it on shows a one-off bubble starting "Magnet mode is On. Drawing anchors … snap to the closest OHLC or ind…". On the demo with Strong magnet, a click 18px away from a candle landed exactly on that bar's centre and on one of its OHLC prices. Weak magnet [inferred] only snaps when the pointer is already close to an OHLC value; strong always snaps to the nearest one. The Strong icon has two small squiggles under the magnet. The `⌘` in the tooltip means holding Cmd (Ctrl on Windows) flips magnet on temporarily while placing a point [inferred from the hint; not exercised].

**Keep drawing** [LIB]. A toggle. When on, the tool stays armed after each drawing (two horizontal rays placed back to back without re-picking). When off, the tool reverts to the cursor after one drawing.

**Lock** [TV + LIB]. Click locks everything and the tooltip becomes "Unlock drawings and indicators". Flyout: Lock drawings, Lock indicators, Lock all. A locked drawing can still be selected but dragging does not move it (verified).

**Hide** [TV]. Click hides all drawings and the tooltip becomes "Show all drawings"; the icon gains a strike-through. Flyout: Hide drawings, Hide indicators, Hide positions and orders, Hide all. Shortcut `⌘ + ⌥ + H`.

**Remove** [TV + LIB]. Click removes all drawings at once with no confirmation (demo); TradeCraft does the same and relies on undo (section 2). Flyout rows carry live counts: "Remove 3 drawings", "Remove 1 indicator", "Remove 3 drawings & 1 indicator", and a switch "Always remove locked drawings".

**Active state.** A toggle that is on is drawn as a dark rounded square (about 34px) with the icon in white. An armed tool is a light grey rounded square with the icon unchanged.

**Favourites.** Each flyout row has a hover-only star on the right. [inferred: starred tools appear in a small draggable floating bar.] I could not test this logged out.

**Shift constraint** [LIB]. Holding `⇧` while placing the second point of a Trendline locked it to the nearest of horizontal, 45° and vertical. A drag toward 22° came out exactly horizontal.

**Keyboard shortcuts confirmed on the demo.** `⌥T` arms Trendline. `⌥F` arms Fib retracement. `⌥H` and `⌥V` place a horizontal or vertical line at the pointer straight away. `⇧`+click starts a Measure. Shown in menus but not exercised: `⌥J` Horizontal ray, `⌥C` Crossline, `⌥⇧R` Rectangle, `⌘⌥H` hide all, `⌘C` copy, `⌫` remove.

`Esc`: my automated Esc presses did not disarm an armed tool on the demo (the button stayed highlighted). That may be a focus quirk of the automation. Treat "Esc returns to the cursor" as unverified.

**Modifiers on Windows and Linux.** This spec writes shortcuts with macOS glyphs. TradeCraft prints them per platform, as TradingView does: glyphs on a Mac, words joined by `+` on Windows and Linux [inferred from TradingView's Windows build].

| macOS | Windows and Linux | Example |
|---|---|---|
| `⌥` Option | `Alt` | `⌥T` → `Alt + T` |
| `⌘` Command | `Ctrl` | `⌘⌥H` → `Ctrl + Alt + H` |
| `⇧` Shift | `Shift` | `⌥⇧R` → `Alt + Shift + R` |
| `⌫` Delete | `Backspace` or `Delete` | either key removes the selection |
| `⌘⇧Z` (redo) | `Ctrl + Y` | [inferred] |

On Linux some window managers take `Alt` + drag to move windows, which can swallow the Demonstration cursor's `Alt`-drag; nothing in TradeCraft works around that.

**Text fields.** While a text field has focus (symbol search, a dialog's input, text being typed on the chart), no chart or tool shortcut fires and typed letters go to the field, as in the browser UI's `bindKeys` today. `Esc` first leaves the field.

---

## 4. Chart behaviours [TV unless marked]

**Legend (top left).** Line 1: symbol logo, `Bitcoin / TetherUS · 1W · Binance`, then status pills. Line 2: `O60,013.02 H61,500.00 L40,832.87 C46,694.97 −13,318.05 (−22.19%)`. The letters are dark; the values, change and percent all have the colour the bar is drawn in: close against open for candles, bars and Heikin Ashi, the previous close for hollow candles and columns, the line's own colour for line types, area, baseline and Kagi. So a bar can be red with a positive change. Line, line with markers, step line, area, baseline and columns show one price without a letter, then the change. (Seen 2026-12-07.) It shows the bar under the crosshair, and the latest bar when the pointer is off the chart. Line 3 on the main site is a pair of SELL / BUY price buttons with the spread between them. Then one line per indicator: `Vol · BTC 470.82 K`. Hovering an indicator line reveals Hide, Settings, Remove, More. A small chevron button collapses the indicator lines.

**Crosshair.** Grey dashed horizontal and vertical lines. A dark pill with white text on the price axis shows the price (`102,617.72`) and one on the time axis shows the date (`Mon 28 Jul '25`). To the left of the price pill is a round `+` button (the "Plus button" in the scale menu) [inferred: opens add alert / add order / draw horizontal line here].

**Price axis extras.** Last price as a red or green label with a countdown to bar close under it (`46,694.97` / `11:21:03`) and a dotted line across the chart at that price. Volume has its own small label. With more than a day left the countdown reads `6d 10h`, with the hours rounded up and no leading zero; it is white at 75% opacity, and Kagi and point & figure have none. When labels collide, the last price stays on its price and the volume label goes right below or above it, over the pane's edge if there is no room; the crosshair's label never moves and covers both. (Seen 2026-12-07.)

**Baseline and Kagi (seen 2026-12-07).** Baseline's base is the middle of the pane at any zoom and position, not a price: a 1 px dotted #8c8c8c line, with a 2 px series line that is green above it and red below. The last price's label is green when the price is above the price at the base and red when it is below, also on an inverted scale (only red was seen there), where the line's colours go by the side on screen. Kagi's line has one width for both directions, which grows with the bar spacing: 1 px at 3 px a bar, 2 at about 8.75, up to 5.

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

Rules for drawing our own icons in the same family. They come from looking at TradingView's toolbar, not from its files, and no icon is traced from a screenshot.

- **Box and stroke.** 28×28 box, monoline stroke of about 1px in the icon colour (`--text`), no fills except tiny details, square-ish line ends, mitred corners, simple arcs for curves. Most of the box stays empty.
- **Anchor rings.** Every point the user clicks is a small hollow ring, 3 to 4px across, same stroke, background-coloured inside. Lines stop at the ring's edge; a line that runs past an anchor resumes on the other side.
- **Letters.** Small bold capitals or digits mark a variant (`L` and `S` on positions, wave labels on Elliott tools); the Text icon is a serif T.
- **State.** An "on" toggle changes the icon (padlock closes, eye gains a strike-through) as well as the button background.

One line per icon:

| Icon | Depiction |
|---|---|
| Cross, Dot, Arrow | Plus with a gap; a dot; a tilted pointer. |
| Demonstration, Magic, Eraser | Pointer in a circle; wand with sparkles; slanted eraser block. |
| Trendline, Ray, Extended line | 45° line with two rings; runs past the top ring; runs past both. |
| Info line, Trend angle | Trendline with a small box; trendline with a baseline and an angle arc. |
| Horizontal line, Horizontal ray, Vertical line, Crossline | Flat line, ring in the middle; flat line, ring at the left; upright line, ring in the middle; plus with a ring at the crossing. |
| Parallel channel, Regression trend, Flat top/bottom, Disjoint channel | Two parallel slanted lines with rings; slanted band with a centre line; sloped line over a flat one; two lines fanning apart. |
| Pitchfork family | Three prongs from a crossbar, three rings. |
| Fib tools | Stacked horizontal lines with rings, bent into each tool's shape (slanted, upright, circles, spiral, arcs, fan). |
| Gann tools | Square grid with rings on two corners; fans from one corner ring. |
| Patterns, Elliott, cycles | Zig-zag of rings (with tiny labels for Elliott); upright lines, arcs or a sine curve with rings. |
| Long position, Short position | Three horizontal lines with rings, a small `L` or `S`. |
| Position forecast, Bars pattern, Ghost feed, Sector | Small candlesticks; a quarter wedge for Sector. |
| Anchored VWAP, volume profiles | Candles crossed by a line with one ring; horizontal bars off a spine. |
| Price range, Date range, Date and price range | Vertical arrow between two lines; horizontal arrow between two lines; box with crossed arrows. |
| Brush, Highlighter | Brush head with a curved stroke; chisel marker. |
| Arrow marker, Arrow, Arrow mark up/down | Fat outlined arrow; line with an arrowhead and rings; chunky up or down arrow. |
| Rectangle, Rotated rectangle, Circle, Ellipse | Each shape with rings on its corners or extremes. |
| Path, Polyline, Triangle, Arc, Curve, Double curve | Each shape with a ring at every vertex or control point. |
| Text, Note, Price note | Serif T; T in a box on a ringed stem; the same with `$`. |
| Pin, Table, Callout, Comment, Price label, Signpost, Flag mark | Map pin; small grid; square speech bubble; rounded bubble; bubble whose tail ends in a ring; star on a post; swallow-tail flag. |
| Image | Framed landscape. |
| Icons (Emojis) | Smiling face in a circle. |
| Measure, Zoom in, Zoom out | Ruler at 45°; magnifier with `+`; magnifier with `−`. |
| Magnet, Keep drawing | Horseshoe magnet (Strong adds squiggles); pencil with a small padlock. |
| Lock, Hide, Remove, Object tree | Padlock; eye; bin; two stacked layers. |
| Selected-drawing toolbar | Pencil, T and bucket over colour bars; hex nut; padlock; bin; three dots; 2×3 dot grip. |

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

Where each item lands, per the design (`2026-12-06-native-desktop-design.md`): P0 and P1 (items 1 to 19) are stage 2 for the stage 2 tool list. Item 20's Crossline is stage 2 too. Items 20 to 22 otherwise are the drawing-breadth stage. Item 23 is split: the scale modes (Percent, Indexed to 100, Invert, Log, Auto) and the bar-close countdown are stage 1a, in the chart engine; the price-scale menu, the `%` / `log` / `auto` toggles, the hover navigation buttons, the crosshair `+` button and the press-and-hold values tooltip are stage 2. Section 4's legend, crosshair, mouse behaviour and reset are stage 1a; its right-click and time-axis menus are stage 2.

### P0: needed before it reads as the same toolbar

1. **Groups and flyouts.** Eight group buttons with a hover chevron, a flyout with section headers, right-aligned shortcuts, and the group button remembering the last tool used. Today every tool is its own button.
2. **Tooltips.** Styled pill tooltips with TradingView's exact names and key hints (section 1.1). Names to change: "Trend line" → "Trendline", "Fib retracement" stays, "Text note" → "Text" (and a separate "Note"), "Price range / measure" splits in three plus Measure. Each tooltip, on toolbar buttons and flyout rows alike, adds the tool's plain-words description from section 1 as a second line (decided by the owner; TradingView itself shows only the name).
3. **Selected-drawing toolbar.** Nothing like it exists. Needs colour, width, style, settings, lock, remove, more (clone, copy, hide, visual order). All drawings are currently one hard-coded blue at 1.5px (`COLORS.line`), with no per-drawing style in the data model beyond an unused `d.color`.
4. **Measure as a transient tool.** TradeCraft's `measure` is a saved drawing showing `+diff (+pct%)  N bars` in green or red. TradingView has a transient Measure (ruler button, Shift+click, vanishes on next click, blue, three-line label with ticks, days and volume) and three persistent tools: Price range, Date range, Date and price range. Missing from TradeCraft's label: tick count, time span, volume. Saved `measure` drawings become Date and price range drawings, keeping the type id `measure` (design, Drawing schema v2).
5. **Long / Short position.** TradeCraft uses 2 clicks (entry, then stop and width) with a fixed 2R target and three plain labels. TradingView uses 1 click with default size, four handles (target, entry, stop, width), separately draggable target and stop, the labels in 1.6 (distance, %, ticks, amount, open/closed P&L, qty, risk/reward ratio), an account-size and risk dialog, and three price-axis labels. TradeCraft stores only two points, so target cannot be moved independently. Schema v2 adds a `target` price that falls back to `rr` (design, Drawing schema v2).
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
18. **Remove all** without a blocking `confirm()`, relying on undo instead; and undo/redo for drawing actions in general (I found none in the drawing code). Decided: an undo stack in stage 2, as TradingView (section 2).
19. **Panning while a tool is armed.** TradeCraft disables scroll and scale for any non-cursor tool (`setInteractive(false)`). Not checked on TradingView.

### P2: breadth

20. Missing tools in groups that already half-exist: Info line, Trend angle, Crossline, Regression trend, Flat top/bottom, Disjoint channel, pitchforks; Trend-based fib extension and the other fib and Gann tools; Brush, Highlighter, arrows, Circle, Ellipse, Triangle, Path, Polyline, curves; Note, Price note, Callout, Comment, Price label, Pin, Signpost, Flag mark, Table.
21. Whole groups: Patterns (XABCD, Elliott, cycles), Icons/emoji, volume-based tools (Anchored VWAP, volume profiles; TradeCraft has `volume-profile.js` as an indicator, which may cover part of this).
22. Favourites bar, object tree, visibility per timeframe, visual order, clone by modifier-drag, copy/paste of drawings.
23. Chart level: price-scale menu (Percent, Indexed to 100, Invert, Lock ratio), the `%` / `log` / `auto` toggles as a set (TradeCraft has a single log button in the top bar), hover navigation buttons, crosshair `+` button, bar-close countdown under the last-price label, press-and-hold values tooltip.

### TradeCraft has, TradingView's toolbar does not

The Alert button ("Alert when price crosses the selected line") and Delete-selected button live in the drawbar. In TradingView, alert-on-drawing sits in the drawing's own toolbar or right-click menu on the logged-in site [inferred, not visible on the demo], and delete is the bin in the floating toolbar. If the toolbar is to match exactly, these two move to the selected-drawing toolbar.

---

## 7. Questions and answers

The owner's rule: for any behaviour or UX question, do what TradingView does, unless that means copying their assets or sentence-length copy. The answers below follow it; the design (`2026-12-06-native-desktop-design.md`) records them too.

1. **Scope.** "Match exactly in tool set" means about 95 tools. *Answer:* TradingView shows no tool that doesn't work, so a flyout row appears only once its tool is built. Flyouts keep TradingView's sections and order from the start. Stage 2 builds the tools listed in the design; the drawing-breadth stage adds the rest, group by group.
2. **Rows that depend on TradingView services** (Post, Idea, Image upload, AI range, stickers). *Answer:* Post, Idea, AI range and the Stickers and Icons tabs are left out: they need TradingView's services or are its artwork. Image stays, taking a picture from the user's computer. The Emojis tab stays, drawn from an open-licence emoji font.
3. **Beginner help.** *Answer (owner's decision):* the plain-words description is the second line of the tooltip, on toolbar buttons and on flyout rows. This is the one place TradeCraft adds to TradingView's toolbar.
4. **Shortcut display.** *Answer:* per platform, as TradingView: glyphs on a Mac, `Alt + T` style on Windows and Linux. The modifier table is in section 3.
5. **Position defaults.** *Answer (measured 2026-12-08, measurements 25.6):* one click places the box. Target and stop are the same distance from the entry, a price: 20% of the price range of the bars in view when the tool is used (113 px of a 689 px pane with auto-scale on, whatever the entry). Stretching the price scale doesn't change it; showing more bars does (9,312.56 with 132 daily bars in view, 17,073.35 with about 500). The width is 15% of the pane's width, on a bar (29 bars at 6 px a bar in a 1144 px pane). Risk/reward starts at 1. The Amount figures come from Account size 1000 and Risk 25%, and Qty is the risk amount over the stop's distance.
6. **Items that were unverified.** *Answers (measured 2026-12-08; measurements 24 and 25 have the numbers, and section 30 what they left open):*
   - Esc disarms an armed tool and the Cross cursor is active again (Measure and Zoom in on tradingview.com, Trendline in the widget). After a first click, Esc also drops the drawing in progress.
   - Undo is `⌘Z` and redo `⌘Y`; `⌘⇧Z` and Ctrl+Z do nothing on a Mac. They went back and forward over a new drawing, a move, a handle's drag, a removal and a Zoom in box, and in the widget over changes of the chart's scale too. The top bar's Undo button names the action ("Undo zoom", "Undo scale price" after a drag of the price axis); a drag of the time axis didn't change its label. Measured on 2026-12-09 (measurements 30.6): a colour change and a lock are one entry each, each change in the settings dialog is an entry as it is made, a change of interval is an entry too, and the stack held 221 entries with no sign of a limit. Hide wasn't tried.
   - `⌘` held while clicking a point turns the magnet the other way for that point: off becomes on in the stored mode, on becomes off. Ctrl does nothing on a Mac.
   - Weak magnet: a point's price goes to the nearest of its bar's open, high, low and close when the pointer is less than 50 px from it. Strong magnet: always, at any distance. A point's time is on the nearest bar with the magnet on or off.
   - A downward Measure is red: box rgba(247, 82, 95, 0.2), arrows and label #f7525f, with the label under the box. Its axis labels and bands stay blue.
   - The star's tooltip is "Add to favorites", and "Remove from favorites" once on. The favourites bar is a floating card with a grip and one 38 px button per tool, and works without an account (measurements 24.5).
   - Dragging the price axis stretches the scale about its middle and turns auto-scale off; a double click on it turns auto-scale on again. Dragging the time axis changes the bar spacing about the right edge; a double click on it puts the spacing back to 6 px with the default right offset (measurements 24.10).
   - With a tool armed, a press and drag doesn't pan: the press is the first point and the drag shows the preview. The wheel still zooms and the tool stays armed.
   - The Object tree's tooltip: not seen. The visitor's page has no such button in the drawing column.
   - Shift on a Trendline's second point: the nearest of 0°, 45° and 90° on screen (measurements 25.1).
   - *Still open:* the rows marked "I" in section 1, before the breadth stage builds them; the right-click menu on a drawing; Keep drawing, Lock all, Hide all, Remove and the Eraser acting on drawings. None of these could be reached without an account: tradingview.com arms no drawing tool for a visitor, and the widget has no right-click menu and none of those buttons. Section 2's menu rows and section 3's notes, from the Advanced Charts demo, stand until then.
7. **Logged-in main site differences.** *Still open:* someone with an account spot-checks sections 2 and 3 before stage 2. Seen without one on 2026-12-08: tradingview.com answers any drawing tool with a sign-up card, so every drawing fact in the measurements comes from TradingView's chart widget, which has the page's engine and column but no AI range, Keep drawing, Lock, Hide or Remove button, no right-click menu and no undo buttons, and whose position toolbar has a "Create limit order" button.
8. **Data model.** Per-drawing style, lock, hidden, text, and extra anchors (position target) are needed for P0. Existing saved drawings have only `id`, `type`, `points`, and sometimes `text`/`color`/`rr`. *Answer:* the design's Drawing schema v2 adds optional named fields, keeps every v1 field's meaning, and gives long and short positions a `target` price that falls back to `rr`. The parallel channel's width needs no new field: it comes from its third point.
