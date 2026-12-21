# tradingview.com chart page: measurements for TradeCraft

| | |
|---|---|
| Date | 2026-12-07, 16:24–16:38 UTC |
| URL | `https://www.tradingview.com/chart/` (unsaved layout: AAPL, 3M, candles, Volume, watchlist panel open) |
| Viewport | 1440 × 900 CSS px |
| Device pixel ratio | 1 |
| Plan | Free, and **not signed in**. The Chrome profile the Playwright tools drive had no TradingView session: `<html>` carried `is-not-authenticated is-not-pro`, the main menu offered "Log in" and "Join now", and a sign-up promo ("Join for free") opened twice by itself. Nothing was saved, published or changed on any account. |
| Browser | Chrome 158 (Playwright MCP), macOS user agent, `mac_os_system` class on `<html>` |
| Themes | Dark was the starting theme. Light was measured first, dark second; the page was left in dark. |
| Third pass | 2026-12-07, 17:33–17:41 UTC, same browser and viewport, not signed in, dark and then light (switched with `?theme=` in the URL and put back to dark): the widget kit's gallery beside the same elements here. Section 15 has what it measured and what still differs. The screenshots aren't kept in the repository. |
| Second pass | 2026-12-07, 17:01–17:04 UTC, same browser and viewport, dark theme, not signed in: the crosshair, and a dialog's buttons under the pointer and pressed. The pixel rows of "Colours" were sampled then from the first pass's screenshots, which aren't kept in the repository. |
| Third pass | 2026-12-07, 17:57–18:05 UTC, same browser, 1440 × 900, `?symbol=BINANCE:BTCUSDT` on 1D, not signed in, both themes: area and baseline charts, the last-price line, the disabled Undo and Redo buttons, and the grid and the crosshair at device pixel ratio 2 (set through the browser's device emulation). The theme and the chart type were put back to dark and candles. |

The shell's pass: 2026-12-07, 20:42–20:56 UTC, Chrome through the Playwright tools, 1280 × 800 (and 1280 × 1400 for the menus' places), pixel ratio 1, not signed in, `?symbol=BINANCE:BTCUSDT&interval=60`, dark and then light after the main menu's "Dark theme" row. Seven intervals were starred and Heikin Ashi was picked for the pictures; the page was left dark, on BTCUSDT, 1D, candles, with nothing starred and the log scale off. Section 16 has what it compared and what still differs; sections 2.1, 2.3, 2.4, 12.1 and 13 have what it measured. The screenshots aren't kept in the repository.

The right panel's pass: 2026-12-07, 22:04–22:20 UTC, Chrome through the Playwright tools, 1280 × 800 (and 1920, and 320 to 1000 wide for the limits), pixel ratio 1, not signed in, `?symbol=BINANCE:BTCUSDT&interval=D`, dark and then light with `&theme=light` in the URL and back with `&theme=dark`. The panel was dragged, closed and opened; it was left open at 300, on BTCUSDT, 1D, dark. Section 6.3 has what it measured and what still differs. The screenshots aren't kept.

The watchlist's pass: 2026-12-07, 22:52–23:03 UTC, Chrome through the Playwright tools, 1280 × 800, pixel ratio 1, not signed in, `?symbol=BINANCE:BTCUSDT&interval=D`, dark, then light with `&theme=light` in the URL and back with `&theme=dark`. The list was sorted and put back to its own order, a row was clicked (BITSTAMP:BTCUSD) and the chart put back on BINANCE:BTCUSDT, menus and the Add symbol dialog were opened and closed. A visitor without an account can't add or remove a symbol or make, rename or delete a list: each of those opens a sign-up page, so nothing of the list changed. The log-in page left `signupSource` in `localStorage`, which was removed; the rest of `localStorage` was as before. Section 6.4 has what it measured and what still differs. The screenshots aren't kept.

The watchlist's dragging pass: 2026-12-08, 00:01–00:04 UTC, Chrome through the Playwright tools, 1280 × 800, pixel ratio 1, not signed in, the page as it opens (BINANCE:BTCUSDT, 1D), dark, then light with `?theme=light` and back with `?theme=dark`. A visitor's list can be reordered: FX:GBPUSD was dragged above FX:EURUSD and back, so the list was left as it was; the other drags were let go over the row itself, the chart or after Esc. Apart from two timestamps `localStorage` was as before. Section 6.5 has what it measured. The screenshots, read by pixel, aren't kept.

The watchlist's second dragging pass: 2026-12-08, 00:37–00:50 UTC, the same browser, not signed in, dark, 1280 × 800 and 1280 × 450 (where the list shows 126 px of rows), to see what the first pass hadn't tried: a release under the last row, the scroll near the list's edges, a drop on sorted rows. A visitor's reordering isn't kept: a reload shows the default list in its order, which it did at the end of the pass. Section 6.5 has what it measured.

The bottom bar's pass: 2026-12-08, 04:07–04:16 UTC and 04:28 UTC, Chrome through the Playwright tools, 1280 × 800 (and 240 to 900 wide for where the tabs give way), pixel ratio 1, not signed in, `?symbol=BINANCE:BTCUSDT&interval=D`, dark, then light with `&theme=light` in the URL and back with `&theme=dark`. Every range tab was clicked, on BTCUSDT, on NASDAQ:AAPL while its market was closed and on BINANCE:WIFUSDT, which has less than five years of bars; the chart was dragged and zoomed; the time zone was set to Kolkata and back to UTC. The page was left on BTCUSDT, 1D, UTC, dark, candles, with no tab marked; `tradingview.chart.lastUsedTimeBasedResolution` in `localStorage` was put back to `1D`, and the rest of `localStorage` was as before but for timestamps. What the chart showed was read from the page's own `TradingViewApi.activeChart()` (`resolution`, `getVisibleRange`, `getVisibleBarsRange`, `getTimeScale().barSpacing`). A sign-up promo opened once by itself and went with a reload. Section 9.1 has what it measured and what still differs. No screenshots were taken.

The Settings dialog's pass: 2026-12-08, 04:48–04:54 UTC, Chrome through the Playwright tools, 1280 × 800, pixel ratio 1, not signed in, `?symbol=BINANCE:BTCUSDT&interval=D`, dark, then light with `&theme=light` in the URL and back with `&theme=dark`. The chart's Settings dialog opens for a visitor. Every section was opened; "Chart values" on Status line was cleared and ticked to see what Cancel, the close button, Esc and Enter keep; the margins were typed over and put back; Template › Apply defaults was chosen once and then Cancel. The page was left on BTCUSDT, 1D, dark, with every setting as it was: `tradingview.chartproperties.mainSeriesProperties` in `localStorage` was the same string as before, `tradingview.properties_dialog.last_page_id`, which the dialog adds, was removed, and the rest was as before but for timestamps. What the price scale showed was read from the page's own `TradingViewApi.activeChart().getPanes()[0].getRightPriceScales()[0].getVisiblePriceRange()`. No screenshots were taken. Section 23 has what it measured and what TradeCraft's dialog leaves out.

The drawing toolbar's pass: 2026-12-08, 11:38–12:11 UTC, Chrome through the Playwright tools, 1280 × 800, pixel ratio 1, not signed in, `?symbol=BINANCE:BTCUSDT&interval=D`, dark, then light with `&theme=light` and back with `&theme=dark`. The page's column, flyouts, tooltips, favourites, Measure, Zoom in, cursor modes and axes were measured here (section 24). A visitor can't arm a drawing tool on this page, so the stage 2 tools were drawn on TradingView's chart widget, in both themes (section 25). Every drawing was removed, the magnet and the toggles were left as found, and `localStorage` was compared with a copy taken at the start. The screenshots aren't kept.

How things were seen, per row: **CSS** = `getComputedStyle` / `getBoundingClientRect` through `browser_evaluate`; **px** = pixel sampled from a CSS-scale screenshot (used where colour sits on a pseudo-element or a glass layer); **beh** = hovering, clicking or keys. Coordinates are CSS px from the viewport's top-left. Colour pairs are written dark / light.

TradingView ships its theme as CSS custom properties on `:root` (about 1,050 non-private ones, `--color-*`). Section 1 lists the ones that matter, read in both themes; later sections say which token a component uses wherever the computed value matched one.

---

## Colours

The desktop app's tokens (`internal/desktop/theme`, `theme.Tokens`) and where each was read. `TestTokensAreTheMeasuredOnes` compares the tokens with this table, so a value changes here and there together. Rows below the tokens are the chart's own colours (`internal/desktop/chart/theme.go`).

"Read from" is the custom property (without `--color-`) when the stylesheet has one for it, the element and property of its computed style otherwise, and "px" for a pixel of a screenshot at device pixel ratio 1. Where both are given, they agreed.

| Token | What on tradingview.com | Read from | Light | Dark |
|---|---|---|---|---|
| Bg | the chart's background; the top bar, the bottom bar, the scales and the side panels have the same | `pane-bg`; px | #ffffff | #000000 |
| Page | behind the panels: the 4 px gaps between them | `chart-page-bg`; px | #ebebeb | #222222 |
| Panel | a dialog's card (indicator settings, Go to, symbol search) | px. Dark is glass, `background-glass-primary` rgba(19, 19, 19, 0.85) with a blur, and shows #101010 over the page and #111111 to #121212 over the scrim; the app draws it opaque | #ffffff | #101010 |
| Panel2 | a raised surface inside a card: an unselected chip | `background-tertiary` | #f2f2f2 | #222222 |
| Border | the lines between a menu's sections, around a field and around the "Defaults" select, the top bar's separators | `divider-line-primary`; px | #ebebeb | #303030 |
| Text | a top-bar button's label and icon, a dialog's title and labels, menu rows, the axis text | `text-primary`; px | #000000 | #b8b8b8 |
| Muted | secondary labels: section headers in menus and lists, column headers, a field's hint | `text-secondary` | #707070 | #8c8c8c |
| Strong | the label and the line of an outlined dialog button ("Cancel") | `content-secondary-neutral-bold`, `border-primary-neutral-extra-heavy`; computed style | #000000 | #ffffff |
| Accent | the focus ring of a field, links, the label of a top-bar button that is on | `focus-outline-color-blue`, `toolbar-button-text-active` | #2962ff | #2962ff |
| AccentSoft | the fill of a top-bar button that is on | `toolbar-button-background-active` | #e3effd | #132042 |
| Up | a rising candle's body, the legend's values on a rising bar | `content-primary-success`; px | #089981 | #089981 |
| Down | a falling candle's body | `content-primary-danger`; px | #f23645 | #f23645 |
| OnDanger | the label of a danger button on its fill | `button-content-secondary-danger-hover`; not seen drawn | #ffffff | #ffffff |
| Warning | warnings and alerts: the data-mode letter in the watchlist | `content-primary-warning`; computed style | #ff9800 | #ff9800 |
| Hover | a top-bar button under the pointer, and pressed (the same); a menu row, a list row and a watchlist row under the pointer | `toolbar-button-background-hover`, `popup-element-background-hover`; computed style of `::before` | #f2f2f2 | #222222 |
| Grid | the chart's grid lines, 1 px wide and dotted, one pixel in four | px at device pixel ratio 2: a dot is #d3d3d3 / #303030 and a crossing #575757 in the dark theme, which is this colour once and twice over the background. At ratio 1 the lines lie between pixel rows and show half of it on two rows: #e9e9e9 / #181818 | rgba(34, 34, 34, 0.2) | rgba(242, 242, 242, 0.2) |
| Scroll | a scrollbar's thumb | `scroll-bg`; not seen drawn | #9c9c9c | #303030 |
| Selection | selected text | `selection-bg`; not seen drawn | #bbd9fb | #143a87 |
| RowSelected | a watchlist row that is selected (a right click), and the row being dragged with its picture (section 6.5) | computed style (2026-12-08) | #bbd9fb | #142e61 |
| DropRing | the fill inside the ring at the left end of the watchlist's drop mark (section 6.5) | computed style of `::before` (2026-12-08) | #ffffff | #222222 |
| MenuBg | a menu's card | px. Dark is glass, rgba(19, 19, 19, 0.75) with a blur, and shows #0e0e0e over the page | #ffffff | #0e0e0e |
| MenuEdge | the line around a menu's card | px. Dark is an inset 1 px rgba(140, 140, 140, 0.1) under the glass; light has none | #ffffff | #111111 |
| DialogEdge | the line around a dialog's card | px. Dark is an inset 1 px rgba(140, 140, 140, 0.1) over the card; light has none | #ffffff | #1d1d1d |
| ToggleOnBg | the inverted fill: the current row of the interval and chart-type menus, the "A" and "L" scale buttons when on, a dialog's main button ("Ok", "Go to"), the selected chip, the line under the selected tab | `container-fill-primary-neutral-extra-bold`; computed style; px | #222222 | #f2f2f2 |
| ToggleOnText | the text and icon on that fill | `content-secondary-inverse`; computed style | #ffffff | #000000 |
| PrimaryHover | a dialog's main button under the pointer (pressed, it is ToggleOnBg again); an outlined button while pressed (under the pointer, it is ToggleOnBg) | `container-fill-primary-neutral-bold`; computed style in the dark theme, the property's value in the light one | #464646 | #dbdbdb |
| TabTrack | the 4 px line under a row of underlined tabs | px | #f2f2f2 | #464646 |
| StarHover | the 24 px box of the star at the right of an interval menu's row, under the pointer | `container-fill-primary-neutral-normal`; computed style | #dbdbdb | #464646 |
| StarHoverOn | the same box on the menu's current row, over that row's inverted fill | computed style | rgba(99, 99, 99, 0.4) | rgba(99, 99, 99, 0.4) |
| SwitchOff | the track of a switch that is off (the main menu's "Dark theme" in the light theme). The dark value is proposed (P): no switch was seen off in the dark theme | computed style (light) | #9c9c9c | #636363 |
| SwitchThumb | a switch's thumb. Light was read on a switch that is off, dark on one that is on; the other state of each is taken to be the same | computed style | #ffffff | #222222 |
| DisabledBg | the fill of a filled button that is disabled | `background-disabled`; not seen drawn | #ebebeb | #303030 |
| DisabledText | its label | `text-disabled`; not seen drawn | #b8b8b8 | #555555 |
| FieldHover | the line around a text field while the pointer is on it | CSS, the Length field of an indicator's settings (8.3) | #a8a8a8 | #707070 |
| StepHover | the fill of a number field's step button under the pointer | CSS, the same field's `button[aria-label="Increase"]` | #f2f2f2 | #303030 |
| SwatchEdge | the line around a colour button; the ring around a swatch of the colour popup under the pointer | CSS, `[data-name="color-with-thickness-select"]` and a swatch's `::after` (8.3, 8.4) | #dbdbdb | #555555 |
| SwatchRing | the ring around the colour popup's current colour | CSS, `[data-role="swatch"][aria-pressed="true"]::after` (8.4) | #000000 | #dbdbdb |
| TooltipBg | a tooltip's body | `tooltip-bg`; px | #222222 | #303030 |
| TooltipText | a tooltip's text | `common-tooltip-text` | #f2f2f2 | #f2f2f2 |
| TooltipKey | the box of a key in a tooltip, and the line between the name and the keys | computed style of `common-tooltip__hotkey-button` and of the block's `::before` | #636363 | #636363 |
| FlyoutBg | the card of a drawing-column flyout or menu (24.4) | px of the comparison of 24.11 (2026-12-09). Dark is the menu's glass, rgba(19, 19, 19, 0.75) with `blur(11px) saturate(0.25)`, which shows #101010 to #161616 over the chart; the app draws the glass's own colour, opaque, as it has no blur | #ffffff | #131313 |
| ToolChevron | the chevron on the arrow strip at the right of a drawing-column button (24.1) | computed style of the strip's icon | #000000 | #8c8c8c |
| FloatingBg | the card of the selected drawing's toolbar (25.2) | CSS, `.tv-floating-toolbar` on the widget | #ffffff | #131313 |
| Grip | the dots of the grip at the left of the selected drawing's toolbar (25.2) | CSS, the grip's icon on the widget | #b8b8b8 | #555555 |
| Scrim | the layer over the page behind symbol search and the Indicators dialog. Indicator settings, Go to and the change-interval box have none | `other-modal-background` | rgba(209, 209, 209, 0.3) | rgba(26, 26, 26, 0.4) |
| Legend | the legend's title and its "O", "H", "L", "C" labels | px | #000000 | #dbdbdb |
| Crosshair | the crosshair's dashed lines, 1 px wide | px at device pixel ratio 2 (dark): opaque #9c9c9c, 2 device pixels wide, which is `text-tertiary`. At ratio 1 it lies between pixel rows and shows half on two rows: #cdcdcd over white, #4e4e4e over black | #9c9c9c | #9c9c9c |
| CrosshairLabel | the fill of the crosshair's price and time labels; their text is white | px | #000000 | #303030 |
| ShadowAlpha | a menu's and a dialog's `box-shadow`, the layer `0 3px 9px`: #ebebeb / #000, as an alpha of black over the page | computed style | 0.08 | 1 |
| ShadowEdgeAlpha | the same shadow's layer `0 0 2px`: #dbdbdb / #000, as an alpha of black over the page | computed style | 0.14 | 1 |
| BaselineMiddle | the base line of a baseline chart, in the middle of the plot, 1 px, dotted one pixel in five | px: half of it on two rows at ratio 1, #c5c5c5 over white and #464646 over black | #8c8c8c | #8c8c8c |
| PercentBase | the line at the price that the Percent and Indexed to 100 scales measure from, 1 px and solid | px on the embed widget (31.5, 2026-12-14): one whole pixel row at ratio 1 | #b8b8b8 | #636363 |
| AreaTop | an area chart's fill at the top of the plot | px down one column: the alpha falls evenly from 0.243 at row 140 to 0.012 at row 800 of a plot from 42 to 832, the same in both themes | rgba(41, 98, 255, 0.28) | rgba(41, 98, 255, 0.28) |
| AreaBottom | the same fill at the bottom of the plot | px | rgba(41, 98, 255, 0) | rgba(41, 98, 255, 0) |
| BaseTopFill1 | a baseline chart's fill above the base, a plot's height above it | px down one column, with the base in the middle of the plot: 0.166 at the plot's top, 0.05 at the base. That is half way from 0.05 to 0.28, so the gradient is taken to be a plot's height long; a chart with the base elsewhere wasn't measured | rgba(8, 153, 129, 0.28) | rgba(8, 153, 129, 0.28) |
| BaseTopFill2 | the same fill at the base | px | rgba(8, 153, 129, 0.05) | rgba(8, 153, 129, 0.05) |
| BaseBotFill1 | the fill below the base, at the base | px | rgba(242, 54, 69, 0.05) | rgba(242, 54, 69, 0.05) |
| BaseBotFill2 | the fill below the base, a plot's height below it: 0.164 at the plot's bottom | px | rgba(242, 54, 69, 0.28) | rgba(242, 54, 69, 0.28) |
| VolumeUp | a volume bar under a rising candle: #92d2cc over white, #13534d over black | px | rgba(38, 166, 154, 0.5) | rgba(38, 166, 154, 0.5) |
| VolumeDown | a volume bar under a falling candle: #f7a9a7 over white, #782a28 over black | px | rgba(239, 83, 80, 0.5) | rgba(239, 83, 80, 0.5) |

Also by pixel, and not a colour of their own:

- A text field has no fill (computed style: transparent), so what it is on shows through: #ffffff / #101010 on a dialog's card. The kit draws none and has no token for it.
- There is no line between the plot and the price scale or above the time scale.
- The last-price line is 1 px, dotted one pixel in four, in the last bar's colour without alpha: #089981 or #f23645 on candles, #2962ff on an area chart, and on a baseline chart the colour of the side of the base it is on.
- The last-price label is filled in that colour. Its price is white and its countdown white at 75%: the canvas draws them with `fillStyle` #ffffff and rgba(255, 255, 255, 0.75). At device pixel ratio 1 the thin text's brightest pixels are #fbc7cb and #fbbcc1 on the red label, which is why the pixels alone couldn't settle it.
- The grid and the last-price line are canvas strokes with a line dash: at device pixel ratio 2, `lineWidth` 2 and `setLineDash([2, 6])`, drawn from x 0 and y 0 of the pane's canvas with no dash offset, so the dots start at the plot's left and top edges. The last-price line lies on whole device pixels (y 907 with a width of 2).
- Read from the page's canvas calls (`fillText` and `stroke` wrapped through `browser_evaluate` and read back, nothing changed on the page): 2026-12-07, 19:22–19:25 UTC, Chrome (Playwright MCP), 1200 × 677 CSS px at device pixel ratio 2, `?symbol=BINANCE:BTCUSDT&interval=1D`, dark theme, candles, not signed in. The browser was closed after.
- A line, area or baseline chart's own line is #2962ff, or #089981 above the base and #f23645 below it.
- A disabled top-bar button (Undo and Redo on load) has its colour, #b8b8b8 / #000, at an opacity of 0.5 (computed style).

Proposed (P), for the owner to judge, because TradingView's wasn't seen:

- A danger button: a line and a label in Down, and under the pointer and pressed a fill of Down with the label in OnDanger. The stylesheet's properties for one are `button-fill_border-secondary-danger-default` #f23645, `-hover` #cc2f3c and `-active` #b22833, with `button-content-secondary-danger-hover` #fff.
- A toast: the card is Panel with a Border line and a 3 dp left edge in Accent, Down for an error and Warning for an alert.

Not measured: a danger button and a toast (see the proposed list), a baseline chart whose base isn't in the middle of the plot. The volume is drawn over the grid and under the series (section 29.1).

A dialog's buttons, read in the dark theme with the pointer over them and with the mouse button held (computed style), and the properties their rules name (`.black.primary`, `.black.secondary` and their `:hover` and `:active`):

| Button | Rest | Under the pointer | Pressed |
|---|---|---|---|
| Main ("Go to", "Ok") | fill and line #f2f2f2, text #000 | #dbdbdb | #f2f2f2 |
| Outlined ("Cancel") | no fill, line and text #fff | fill and line #f2f2f2, text #000 | #dbdbdb |
| Top bar ("Indicators", the interval) | no fill, #b8b8b8 | `::before` #222 | `::before` #222 |

---

## 1. Theme tokens

### 1.1 Page structure colours (px and CSS)

| Surface | Dark | Light | Seen |
|---|---|---|---|
| Page behind the panels (`body`), visible as the 4 px gaps between areas | `#222222` | `#ebebeb` | px at gaps; CSS `body` = rgb(34,34,34) in dark |
| Top bar, left toolbar, chart pane, price/time scales, watchlist, bottom bar, right icon strip | `#000000` | `#ffffff` | px; token `--color-pane-bg`, `--color-background-page-platform` |
| Gap between watchlist and details panes (5 px handle) | `#222222` | `#ebebeb` | px at y 472 |
| Line between watchlist panel and right icon strip (x 1394) | `#222222` 1 px | `#ebebeb` 1 px | px |
| Watchlist column-header bottom line | `#303030` 1 px | `#ebebeb` 1 px | px |
| Watchlist row separator | `#222222` 1 px | `#f2f2f2` 1 px | CSS border-top/bottom |

The panels have no borders. The 4 px gaps of page colour separate them. The chart container has radius `4px 4px 0 0`.

### 1.2 Core tokens (CSS, `:root`)

| Token (`--color-…`) | Dark | Light | Used for |
|---|---|---|---|
| `background-page-platform` | #000 | #fff | page |
| `pane-bg` | #000 | #fff | chart pane, panels |
| `pane-secondary-bg` | #131313 | #f2f2f2 | |
| `bg-primary` | #131313 | #fff | |
| `bg-primary-hover` | #222 | #f2f2f2 | |
| `background-secondary` | #131313 | #f9f9f9 | |
| `background-tertiary` | #222 | #f2f2f2 | |
| `background-disabled` | #303030 | #ebebeb | |
| `background-dialog-simple` | #131313 | #fff | dialogs (dark dialogs render as glass, §1.4) |
| `background-glass-primary` | #131313d9 | #fff | |
| `border` | #303030 | #ebebeb | |
| `border-hover` | #555 | #c9c9c9 | |
| `border-table` | #222 | #f2f2f2 | |
| `divider` | #464646 | #ebebeb | |
| `divider-line-primary` | #303030 | #ebebeb | |
| `divider-secondary` | #222 | #f2f2f2 | |
| `text-primary` | #b8b8b8 | #000 | body text |
| `text-secondary` | #8c8c8c | #707070 | secondary text, column headers |
| `text-tertiary` | #9c9c9c | #9c9c9c | |
| `text-disabled` | #555 | #b8b8b8 | |
| `content-secondary-neutral-bold` | #fff | #000 | strongest text |
| `content-icons-primary` | #b8b8b8 | #000 | icons |
| `content-icons-secondary` | #8c8c8c | #707070 | |
| `toolbar-button-text` | #b8b8b8 | #000 | toolbar icons/labels |
| `toolbar-button-background-hover` | #222 | #f2f2f2 | toolbar hover fill |
| `toolbar-button-background-active` | #132042 | #e3effd | |
| `toolbar-button-background-active-hover` | #142e61 | #bbd9fb | |
| `toolbar-button-text-active` | #2962ff | #2962ff | |
| `toolbar-button-text-active-hover` | #1e53e5 | #1e53e5 | |
| `toolbar-divider-background` | #464646 | #ebebeb | |
| `toolbar-opened-element-bg` | #222 | #f2f2f2 | button whose menu is open |
| `toolbar-toggle-button-background-active` | #2962ff | #2962ff | |
| `popup-background` | #131313 | #fff | menus |
| `popup-element-text` | #b8b8b8 | #000 | |
| `popup-element-text-hover` | #c9c9c9 | #000 | |
| `popup-element-hint-text` | #636363 | #9c9c9c | menu shortcuts |
| `popup-element-background-hover` | #222 | #f2f2f2 | |
| `popup-menu-separator` | #464646 | #ebebeb | (rendered separators measured #303030 / #ebebeb) |
| `tooltip-bg`, `common-tooltip-bg` | #303030 | #222 | |
| `common-tooltip-text` | #f2f2f2 | #f2f2f2 | |
| `tv-blue-500` (accent) | #2962ff | #2962ff | |
| `tv-blue-600` / `-700` | #1e53e5 / #1848cc | same | accent hover / pressed |
| `link`, `link-hover` | #2962ff, #1e53e5 | same | |
| `focus-outline-color-blue` | #2962ff | #2962ff | focus ring |
| `selection-bg` | #143a87 | #bbd9fb | text selection |
| `item-selected-blue` | #142e61 | #e3effd | |
| `list-item-bg-selected` | #142e61 | #bbd9fb | selected watchlist row (light measured #bbd9fb) |
| `list-item-bg-selected-hover` | #143a87 | #90bff9 | |
| `scroll-bg` | #303030 | #9c9c9c | scrollbar thumb |
| `scroll-border` | #131313 | #f2f2f2 | |
| `sb-scrollbar-body-bg` | #555 | #dbdbdb | |
| `input-bg` | #222 | #fff | |
| `input-placeholder-text` | #464646 | #a8a8a8 | |
| `text-field-border-default` | #555 | #dbdbdb | (rendered input borders measured #303030 / #ebebeb, see §1.5) |
| `text-field-border-hover` | grey (#808080) | #a8a8a8 | |
| `text-field-border-active` | #2962ff | #2962ff | |
| `text-field-border-error` | #f23645 | #f23645 | |
| `text-field-border-disabled` | #222 | #dbdbdb | |
| `text-field-fill-disabled` | #222 | #f2f2f2 | |
| `text-field-value-default` | #b8b8b8 | #000 | |
| `text-field-placeholder-default` | #8c8c8c | #707070 | |
| `text-field-description-error` | #f23645 | #f23645 | |
| `other-modal-background` | #1a1a1a66 | #d1d1d14d | scrim |
| `shadow-primary-neutral-extra-heavy` | #0006 | #0003 | |
| `box-shadow` | #000 | #b8b8b8 | |
| `content-primary-success` | #089981 | #089981 | up |
| `content-primary-danger` | #f23645 | #f23645 | down |
| `symbol-change-positive` | #22ab94 | #06806b | positive change text |
| `symbol-change-negative` | #f7525f | #cc2f3c | negative change text |
| `success` / `danger` | #056656 / #cc2f3c | #089981 / #f7525f | |
| `content-primary-warning` | #ff9800 | #ff9800 | |
| `container-fill-primary-success-extra-light` | #082621 | #daf2ee | |
| `container-fill-primary-danger-extra-light` | #331f20 | #ffebec | |
| `tv-dropdown-item-hover-bg` | #222 | #f2f2f2 | |

Up and down in the chart: candles and the legend's OHLC values use #089981 / #f23645 in both themes (CSS on legend values; px on candles). The volume legend value is #26a69a. Watchlist change text uses the `symbol-change-*` pair above.

The neutral scale is grey without a blue cast (#000, #131313, #222, #303030, #464646, #555, #636363, #707070, #8c8c8c, #9c9c9c, #a8a8a8, #b8b8b8, #c9c9c9, #dbdbdb, #ebebeb, #f2f2f2, #f9f9f9, #fff). TradingView no longer uses the navy greys (#131722, #1e222d, #2a2e39) on this page.

### 1.3 Fonts (CSS)

| Item | Value |
|---|---|
| Font stack (`body`) | `-apple-system, "system-ui", "Trebuchet MS", Roboto, Ubuntu, sans-serif` |
| Base size | 14px, line-height normal |
| Toolbar labels, menu rows, watchlist rows | 400 14px, line-height 18px where set |
| Legend symbol title | 400 16px |
| Legend OHLC and indicator rows | 400 13px |
| Tooltip | 400 13px/18px |
| Section headers in menus and lists | 400 11px/16px, uppercase, letter-spacing 0.4px |
| Menu shortcut hints | 400 12px |
| Dialog titles | 600 20px/28px (Indicators, Change interval 700 20px/28px, Go to, indicator settings) |
| Dialog tabs | 600 16px/24px |
| Watchlist header title | 600 14px/28px |
| Symbol button text | 600 14px/18px |
| Details panel price | 600 28px/36px |

### 1.4 Surfaces: menu, dialog, scrim, tooltip, toast

| Surface | Dark | Light | Shape | Seen |
|---|---|---|---|---|
| Menu (popup) | glass: `::before` bg rgba(19,19,19,0.75), `backdrop-filter: blur(11px) saturate(0.25)` | `::before` #fff, same filter | radius 6px; padding 6px 0 (rows inset 6px each side) | CSS |
| Menu shadow | `inset 0 0 0 1px rgba(140,140,140,0.1), 0 0 2px #000, 0 3px 9px #000` | `inset 0 0 0 1px transparent, 0 0 2px #dbdbdb, 0 3px 9px #ebebeb` | | CSS |
| Dialog | glass: bg rgba(19,19,19,0.85), `backdrop-filter: blur(15px) saturate(0.75)`; renders about #101010–#111111 over the chart | #fff | radius 20px (symbol search, change interval, go to, indicator settings); 12px (Indicators dialog); 16px (sign-up promo) | CSS, px |
| Dialog shadow | same three-layer shadow as menus, dark values | same as menus, light values | | CSS |
| Scrim behind dialogs | rgba(26,26,26,0.4) | rgba(209,209,209,0.3) | full viewport, no blur | CSS |
| Tooltip body | #303030, text #f2f2f2 | #222222, text #f2f2f2 | 13px/18px, padding 3px 8px, radius 2px, max-width 310px, 4 px "ear" pointing at the target | CSS, px |
| Toast | not seen | not seen | | |

Tooltip timing (beh, MutationObserver on the tooltip's class): the tooltip node is added hidden on `mouseover`, becomes visible **503 ms** later on a cold hover (515 ms in an earlier reading the same day; the app uses 500), and **at once** when the pointer moves straight from one tooltipped button to another. Opacity fades in over 0.15s linear. Position: centred under the button, 4 px below the 38 px top bar (button 188–226 → tooltip 143–270, y 42). Watchlist rows use a vertical variant (to the left of the row, two lines: name, then exchange · Real-time · Market open in green).

### 1.5 Controls

**Input field** (CSS, `container-N84XScGn`):

| State | Dark | Light |
|---|---|---|
| Rest | transparent fill, 1px #303030 border | transparent fill, 1px #ebebeb border |
| Focus | an inner highlight: 2px solid #2962ff, radius 8px (px: 2 px ring) | same |
| Error | 2px #f23645 ring (px), message below in #f23645 12px/18px | same |
| Disabled | fill #222 (token) | fill #f2f2f2, border #ebebeb, inner highlight 2px #b8b8b8 |
| Hover | not captured in a rendered state; token `text-field-border-hover` grey / #a8a8a8 | |
| Text | #b8b8b8 | #000 |
| Sizes | small: 34px tall, radius 8px (go-to date field 150×34; settings number field 100×34); large: 48px tall, 16px/24px text (change-interval box 193×48); search fields 40px tall, radius 8px | |

**Toggle** (CSS, main menu "Dark theme" / "Drawings panel"):

| | Value |
|---|---|
| Track | 38×20, radius 20px, 1px border same colour as fill |
| Thumb | 14×14 circle; off `translate(3px,3px)`, on `translate(21px,3px)` |
| On, dark | track #f2f2f2, thumb #222 |
| On, light | track #222, thumb #fff |
| Off, light | track #9c9c9c, thumb #fff |
| Off, dark | not captured |
| Motion | thumb `transform 0.25s cubic-bezier(0.23,1,0.32,1)`; track `background-color 0.25s, border-color 0.25s` |

**Checkbox** (CSS): 18×18, radius 3px, 1px border #222 (light) / #f2f2f2 (dark), transition `background-color 0.25s, border-color 0.25s`.

**Buttons in dialogs** (CSS): height 34px, radius 8px, padding 0 11px, label 16px/24px (the button element itself says 14px; its label span has its own size, see 15.1).

| Kind | Dark | Light |
|---|---|---|
| Primary ("Ok", "Go to") | fill #f2f2f2, text #000 | fill #222, text #fff |
| Secondary ("Cancel") | transparent, 1px #fff border, text #fff | transparent, 1px #000 border, text #000 |
| Neutral dropdown ("Defaults") | transparent, 1px #303030 border | transparent, 1px #ebebeb border |
| Promo CTA ("Join for free") | | #222, radius 12px, 56px tall |

Primary actions are neutral (black or near-white), not blue. Blue is kept for focus rings, links, the legend selection outline and the Buy button.

**Chips / segmented tabs** (symbol-search categories, Indicators dialog type filter): 28px tall, radius 14px, padding 0 11px, 1px border same colour as fill. Selected: #f2f2f2 fill with #000 text (dark) / #222 fill with #fff text (light). Others: #222 fill, #b8b8b8 text (dark) / #f2f2f2 fill, #000 text (light).

**Tabs with underline** (indicator settings "Inputs / Style / Visibility", Go-to "Date / Custom range"): 600 16px/24px, padding-bottom 8px, gap 24px; underline 4px: active #f2f2f2 / #222, track #464646 / #f2f2f2 (px).

**Focus ring for buttons via keyboard**: not seen.

---

## 2. Top bar

Height 38px (CSS, `.layout__area--top`), background = pane colour, no bottom border; a 4px page-colour gap follows (chart starts at y 42). The hamburger menu button sits left of it at 0,0 52×38. Real controls at 1440 wide (the DOM also holds hidden copies at narrower widths):

| # | Control (tooltip / aria-label) | x | w × h | Content and padding | Seen |
|---|---|---|---|---|---|
| — | Main menu (hamburger), red badge "1" | 0 | 52×38 | | CSS |
| 1 | Symbol button "AAPL" | 56 | 128×28, y 5 | pill, radius 14px, fill #303030 / #ebebeb, padding 0 34 0 12, text 600 14px; a 32×28 "Switch data type" action sits inside at its right end (radius 999px, 18px icon) | CSS |
| 2 | Compare symbols | 188 | 38×38 | 28px icon box, padding 0 5px | CSS |
| sep | | 226 | 9×38 (1×22 line at y 8) | line #303030 / #ebebeb | CSS |
| 3 | Interval "3 months" (shows "3M") | 235 | 40.8×38 | padding 0 10px; transition `background-color 0.35s, color 0.06s` | CSS |
| sep | | 275.8 | 9 | | |
| 4 | Chart type (tooltip = current type, "Candles") | 284.8 | 38×38 | 28px icon | CSS |
| sep | | 322.8 | 9 | | |
| 5 | Indicators, metrics, and strategies ("Indicators") | 331.8 | 110.8×38 | 28px icon + label, padding 0 10 0 5 | CSS |
| 6 | Favorite indicators and indicators templates (chevron) | 442.6 | 24×38 | 16×8 chevron | CSS |
| sep | | 466.6 | 9 | | |
| 7 | Create alert ("Alert") | 475.6 | 77.8×38 | icon + label | CSS |
| 8 | Bar replay ("Replay") | 553.4 | 90.2×38 | icon + label | CSS |
| sep | | 643.5 | 9 | | |
| 9 | Undo | 652.5 | 38×38 | disabled until a change; aria-label becomes "Undo invert scale" etc. | CSS, beh |
| 10 | Redo | 690.5 | 38×38 | same pattern ("Redo invert scale") | CSS, beh |
| — | (flexible space) | | | | |
| 11 | Layout setup | 957.3 | 38×38 | 21×19 icon | CSS |
| 12 | Save all charts… ("Save") | 995.3 | 65×38 | padding 0 6 0 5; shows a second small "Save" line under the label when there are unsaved changes | CSS |
| 13 | Manage layouts (chevron) | 1060.3 | 24×38 | | CSS |
| sep | | 1084.3 | 9 | | |
| 14 | Quick search | 1093.3 | 38×38 | | CSS |
| 15 | Settings | 1131.3 | 38×38 | | CSS |
| 16 | Fullscreen mode | 1169.3 | 38×38 | | CSS |
| 17 | Take a snapshot | 1207.3 | 38×38 | | CSS |
| 18 | Share your idea with the trade community | 1245.3 | 38×38 | | CSS |
| 19 | Trade | 1287.3 | 60.8×28, y 5 | outlined pill, radius 14px, padding 0 8px, 1px border (renders #181818 / #f5f5f5 antialiased) | CSS, px |
| 20 | Upgrade | 1356 | 80×28, y 5 | filled pill, radius 14px: #f2f2f2 with #000 text (dark) / #222 with #fff text (light) | CSS, px |

Common button facts (CSS):

| Property | Value |
|---|---|
| Icon box | 28×28 SVG, glyph about 19×19 |
| Text / icon colour | #b8b8b8 / #000 |
| Hover | `::before` 34×34 at inset 2px, radius 6px, fill #222 / #f2f2f2 |
| Transition | `background-color 0.06s, opacity 0.06s, color 0.06s` |
| Menu open | button keeps the hover fill (`toolbar-opened-element-bg`) while its menu is open |
| Separator | wrapper 9px wide with 4px side padding; the line 1×22 at y 8 |
| Gaps | none between adjacent buttons; groups split by the 9px separators |
| Tooltips | see §1.4 (text = the label in this table, below the button, 500 ms) |

### 2.1 Header: the controls 1b builds

2026-12-07, 18:04–18:55 UTC. Chrome through the Playwright tools, viewport **1280 × 800** and **600 × 800** CSS px, pixel ratio 1, not signed in, BTCUSDT on 1D, candles. Dark first, light after the main menu's "Dark theme" row, then back. Four intervals were starred to see the buttons and unstarred again; the page was left as it was found (dark, BTCUSDT, 1D, candles, nothing starred). **CSS** is `getComputedStyle` and `getBoundingClientRect`; **rule** is a rule of the page's style sheets, read through `document.styleSheets` (for states that can't be held while reading), with its custom properties resolved on `:root` in each theme; **beh** is hovering, clicking or typing. Values are dark / light.

| Element (selector) | State | Property | Value | Seen |
|---|---|---|---|---|
| Header (`.layout__area--top`) | | rectangle | 52, 0, 1228 × 38; no padding, no line | CSS |
| Main menu button (first `button`) | rest | box, content | 52 × 38; a 28 × 28 picture at 12, 5 (three lines when not signed in, the account's picture of 28 × 28 with radius 50% when signed in: rule `.userPic`) | CSS, rule |
| | hover, pressed | fill | `::before` inset 2 px, radius 6 px, #222222 / #f2f2f2 | CSS |
| | menu open | fill | `::before` inset 0, no radius: the whole 52 × 38, #222222 / #f2f2f2 | CSS |
| | | tooltip | none | beh |
| Symbol button (`#header-toolbar-symbol-search`) | rest | box | 128 × 28 at 56, 5 (width 128 and margin 0 4 px by rule); radius 14 px; fill #303030 / #ebebeb (`--color-container-fill-primary-neutral-light`) | CSS, rule |
| | | content | the ticker only, no magnifier: 600 14px/18px, tabular figures, #b8b8b8 / #000000, 12 px from the left edge; cut off with an 18 px fade. The right 34 px hold "Switch data type", a 32 × 28 action of TradingView's own | CSS |
| | hover | fill | #464646 / #dbdbdb (`…-neutral-normal`) | CSS, rule |
| | pressed | fill | as at rest (rule `:active`) | rule |
| | | tooltip | "Symbol search", no keys; 107 × 24 at 66, 37: centred under the pill, 4 px below it | beh |
| Separator (`.separatorWrap`) | | box | 9 × 38 with padding 0 4 px; the line 1 × 22 at y 8, #303030 / #ebebeb | CSS |
| Interval button, starred (`#header-toolbar-intervals button[role=radio]`) | rest | box | its text + 2 × 6 px wide ("30s" 36.5, "5m" 32.7, "1h" 28.8, "W" 25.4, "D" 22.0), 38 high, no gap to the next; text 400 14px, #b8b8b8 / #000000 | CSS |
| | hover, pressed | fill | `::before` inset 2 px, radius 6 px, #222222 / #f2f2f2; text unchanged; transition `background-color 0.06s` | CSS |
| | current | fill | the same shape in #303030 / #ebebeb; text unchanged | CSS |
| | current, hover | fill | #464646 / #dbdbdb | rule |
| | | label | "30s", "5m", "1h", and "D", "W", "M" for one day, week, month; "3M" for three months | beh |
| | | tooltip | the interval in words ("30 seconds", "1 day"), centred under the button at y 42 | beh |
| | | order | by length, shortest first, whatever the order of starring | beh |
| | seven starred (1m 5m 15m 1h 4h D W), 1h on screen | boxes | from x 235: 32.7, 32.7, 41.4, 28.8, 28.8, 22.0, 25.4 wide, then the menu's button 24 at 446.7, a separator, and the chart type's button at 479.7 (2026-12-07 20:43 UTC) | CSS |
| Extra interval button | | when | the interval on screen, when it isn't starred, has a button after the starred ones. It stays there after a starred one is chosen, until another unstarred one replaces it; it is gone after a reload | beh |
| Interval menu button, with starred intervals | rest | box | 24 × 38; a chevron of 8 × 4 with 8 px at its sides; tooltip "Chart interval" | CSS |
| | menu open | fill | the whole 24 × 38, #222222 / #f2f2f2, and the chevron upside down | CSS, px |
| Interval menu button, nothing starred | | box | the current interval's label with padding 0 10 px ("D": 37 wide, the group's least width); tooltip the interval in words | CSS |
| TradingView's starting set | | | nothing starred | beh |

### 2.2 Header narrower than its content

| What | Value | Seen |
|---|---|---|
| Items | none is removed. Buttons with a label (Indicators, Alert, Replay) lose the label first; the right group then follows the left one | beh at 1280, 1000, 800, 600, 420 |
| Scrolling | the content keeps its width (1239 px at 600) and moves sideways: by a horizontal wheel, 1 px per px; a vertical wheel does nothing | beh |
| Arrows | while the pointer is over the header, a 24 × 38 button at each edge that has more behind it (the left one from x 52). Fill #707070 at 60% / #131313 at 60%; a white arrow in a 10 × 20 box. A click moved the content from 120 to its end at 526 | CSS, beh |
| Main menu button | stays at the left | beh |
| Chart | keeps the width the panels leave it: 544 at 600 (the side panel is hidden there) | CSS |

### 2.3 Interval menu, beyond §4.2

| Part | Value | Seen |
|---|---|---|
| Place | its left edge at the left edge of the button that opened it (358.4 with four starred intervals, 446.7 with seven); from y 0 with the window's whole height because it is higher than the window. In a window it fits in (1280 × 1400, 2026-12-07 20:45 UTC) it is at y 40, 2 px under the header, 1,290 high: the chart-type menu's place | CSS |
| Card | 195.65 wide (least 140), padding 6 px 0, rows 6 px inside it | CSS |
| Row | 32 high; text 14px/18px, 8 px from the row's left edge, the interval in words ("5 minutes", "1 day") | CSS |
| Star | a 24 × 24 button with radius 4 px, 6 px from the row's right edge, an 18 px icon. Unstarred: an outline, #8c8c8c / #707070, shown only while the row is hovered. Starred: filled, #f2f2f2 / #222222, always shown. On the current row #000000 / #ffffff. Under the pointer its box is #464646 / #dbdbdb, on the current row rgba(99,99,99,0.4) | CSS |
| Star tooltip | "Add to favorites" / "Remove from favorites", above the star, 4 px from it | beh |
| Starring | works without an account; the menu stays open; the header gets or loses the button at once | beh |
| A click on a row | changes the interval and closes the menu | beh |
| Section title | 24 high, 11px/16px capitals, letter-spacing 0.4 px, #8c8c8c / #707070, 8 px from the row's left edge; an 18 px chevron at the right folds the section | CSS |
| Line between sections | 13 high, 1 px in its middle, as wide as the rows, #303030 / #ebebeb | CSS |
| Default minutes | 1, 3, 5, 15, 30, 45. The 2 and 10 of §4.2 carry a "Remove" button: they were custom intervals of that browser profile | CSS |

### 2.4 Main menu

| Part | Value | Seen |
|---|---|---|
| Place | 260 wide (least 260, most 320) at x 53, y 0: to the right of its button, from the window's top. The same in a window of 1280 × 1400, where its 485 px of height are far from filling it: it is at the top by rule, not for want of room | CSS, rule |
| Card | padding 6 px 0; rows 248 wide, 6 px inside it; the menu surface of §1.4 | CSS |
| Content, not signed in | TradingView's wordmark (34 high), a line, Home, Help, What's new, a line, Dark theme (switch), Drawings panel (switch), Language, Keyboard shortcuts (⌘ /), Get desktop app, a line, Log in, Join now | CSS |
| Row | 40 high, radius 6 px, fill #222222 / #f2f2f2 under the pointer; a 28 × 28 icon box 4 px from the row's left edge; text 14px/18px starting 36 px from it | CSS |
| Switch | 38 × 20, its right edge 8 px from the row's; thumb 14 at 3, 3 (off) or 21, 3 (on). On, in the dark theme: track #f2f2f2, thumb #222222. Off, in the light theme: track #9c9c9c, thumb #ffffff. These are its only two states | CSS |
| A click on Dark theme | switches the theme and leaves the menu open | beh |
| Line | 13 high, 1 px, #303030 / #ebebeb | CSS |

### 2.5 A number alone in the change-interval box

Typed on the chart at 1280 × 800 (beh; the hint under the field is quoted).

| Typed | Field | Hint |
|---|---|---|
| 1, 5, 7, 45, 59, 61, 90, 100 | as typed | "1 minute", "5 minutes", … "61 minutes", "90 minutes", "100 minutes" |
| 60, 120, 240, 720 | as typed | "1 hour", "2 hours", "4 hours", "12 hours" |
| 1440 | 1440 | "24 hours" (not "1 day") |
| 1441, 2880, 10080, 43200 | as typed | "Not applicable" |
| 5.5 | 5.5 | "Not applicable" |
| 1d, 2w, 4h, 30s | 1D, 2W, 4H, 30S | "1 day", "2 weeks", "4 hours", "30 seconds" |
| 1m, 1M, 3M | 1M, 1M, 3M | "1 month", "1 month", "3 months": the field writes capitals, so a typed m is months and minutes are a number alone |

So a number alone is minutes from 1 to 1440, said as hours when it is a whole number of them. `normalizeTf` follows that; it keeps a small m as minutes for the state's own strings ("5m") and for page addresses. Task 27's field writes capitals, so in the box a typed m is months, as here; the other units' limits are in 4.1.1.

---

## 3. Symbol search dialog

Opened by the symbol button or by typing any letter on the chart (beh: pressing "m" opened it with "m" in the field and results for M already listed).

The first table is from 2026-12-07 16:24–16:38 UTC at 1440 × 900. **3.1 to 3.4** are from 2026-12-07 19:00–19:08 UTC: Chrome 158 through the Playwright tools, viewport 1280 × 800 unless a row says otherwise, pixel ratio 1, not signed in, BTCUSDT on 1D, dark measured first, then light after the main menu's "Dark theme", then switched back. The dialog is found by `[data-name="symbol-search-items-dialog"]`, its rows by `[data-name="symbol-search-dialog-content-item"]`, the symbol button by `#header-toolbar-symbol-search`.

| Part | Measure | Seen |
|---|---|---|
| Dialog | 840×680 at 300,110 (centred horizontally, 110 from top); radius 20px; dark glass / white (§1.4) | CSS |
| Scrim | rgba(26,26,26,0.4) / rgba(209,209,209,0.3) | CSS |
| Field row | container 840×60, padding 16 20 4; field 800×40, radius 8px, no visible border; magnifier icon left; input 16px/24px, uppercase transform; placeholder "Symbol, ISIN, or CUSIP" | CSS |
| Field right side | "Clear" text button 14px/18px #707070 (dark) / #8c8c8c (light), then a calculator-style icon button | CSS |
| Category chips | y 178, 28px tall: All, Stocks, Funds, Futures, Forex, Crypto, Indices, Bonds, Economy, Options; gap 4px; look in §1.5 | CSS |
| Result row | 835×58, padding 8px 20px | CSS |
| Logo | 36×36 circle at the left; letter placeholder #222 / #ebebeb with white 700 16px letter | CSS |
| Symbol | 400 16px/24px; the matched part in #2962ff, the rest in text colour | CSS |
| Description | 13px/18px, #b8b8b8 / #464646, followed by a type badge | CSS |
| Type badge ("stock", "dr", "futures", "spot crypto defi") | 700 8px, uppercase, padding 0 4px, radius 3px, fill rgba(184,184,184,0.2) / rgba(99,99,99,0.15) | CSS |
| Exchange name | right-aligned, 13px/18px, #b8b8b8 / #464646 | CSS |
| "+16" more-exchanges pill | 24px tall, radius 999px, padding 0 4 0 8, fill white 10% / black 5%, chevron | CSS |
| Exchange / source logo | 24×24 circle at the far right | CSS |
| Selected / hovered row | fill #222-ish (renders #1d1d1d on the glass) / #f2f2f2, inset 12px left and right, radius 8px | px |
| Scrollbar | thin, inside the list's right edge | px |

Keyboard (beh): ArrowDown moves the selection to the first row and writes its full ticker ("NASDAQ:AAPL") into the field. Escape closes and returns focus to the chart. Enter (not pressed) would load the selected row.

### 3.1 Place and size

| Window | Card (x, y, w × h) | Seen |
|---|---|---|
| 1280 × 800 | 220, 60, 840 × 680 | CSS |
| 900 × 800 | 30, 60, 840 × 680 | CSS |
| 881 × 800 | 21, 60, 840 × 680 | CSS |
| 879 × 800 / 850 × 800 / 801 × 800 | 20, 60, 839 / 810 / 761 × 680 | CSS |
| 800 × 800 / 700 × 800 / 600 × 800 / 500 × 800 | 120 / 70 / 20 / 20, 119, 560 / 560 / 560 / 460 × 562 | CSS |
| 600 × 700 / 600 × 1000 / 600 × 560 | 20, 69 / 219 / 20, 560 × 562 / 562 / 520 | CSS |
| 1280 × 600 / 1280 × 500 | 220, 20, 840 × 560 / 460 | CSS |

So: in a window wider than 800 the card is at most 840 × 680, in one 800 wide or less at most 560 × 562, and always 20 from the window's edges at least, in the middle. The rule's breakpoint is between 800 (small card) and 801 (large). Radius 20. Fill rgba(19,19,19,0.85) with `backdrop-filter: blur(15px) saturate(0.75)` / #fff. Shadow `inset 0 0 0 1px rgba(140,140,140,0.1), 0 0 2px #000, 0 3px 9px #000` / `inset 0 0 0 1px transparent, 0 0 2px #dbdbdb, 0 3px 9px #ebebeb`. Scrim (`.backdrop-*`) rgba(26,26,26,0.4) / rgba(209,209,209,0.3), measured again (CSS).

### 3.2 What the dialog holds (1280 × 800, CSS)

| Part | Rectangle and look | Dark / light |
|---|---|---|
| Title | none drawn. The page has a node with the text "Symbol search" for screen readers (accessibility snapshot) | |
| Close button | none; Esc, a pick or a click outside close the dialog | |
| Field row | 220, 60, 840 × 60, padding 16 20 4 | |
| Field | 240, 76, 800 × 40, radius 8, padding 6 0, no fill, no border, no outline, no ring while it has the cursor | |
| Magnifier | a 28 × 28 box at the field's left edge (240, 82), the drawing 20 × 20 in it | #8c8c8c / #707070 |
| Text | input at 272, 84, 400 16px/24px, `text-transform: uppercase`; caret the text colour; selection #143a87 / #bbd9fb | #b8b8b8 / #000 |
| Placeholder | "Symbol, ISIN, or CUSIP" | #555555 / #b8b8b8 |
| Clear | 943, 82, 50 × 28, radius 8, padding 0 7, "Clear" 400 14px/18px; shown only while the field has text | #707070 / #8c8c8c |
| After Clear | a line 1 × 18 at 999, 87, then the calculator's button 28 × 28 at 1012, 82 (icon 18) | |
| Category tabs | 220, 120, 840 × 44, padding 8 20; chips from 240, 128 (§1.5) | |
| Gap under the tabs | 840 × 8 | |
| List | 220, 172, 840 × 568 (to the card's bottom); rows 835 wide; padding 1 0 6 | |
| Footer | none | |

### 3.3 A result row (CSS)

| Part | Rectangle (first row) and look | Dark / light |
|---|---|---|
| Row | 220, 173, 835 × 58, padding 8 20 | |
| Logo | 240, 184, 36 × 36, then 16 to the text | |
| Ticker | 292, 181, line 24, 400 16px/24px; the whole ticker in `em` #2962ff when the server marks it as matching (query "eth": ETHUSD and ETH all blue) | #b8b8b8 / #000, match #2962ff |
| Name | 292, 205 (under the ticker), line 18, 400 13px/18px; the parts that match in #2962ff ("Eth" of "Ether Futures") | #b8b8b8 / #464646 |
| Type pill | 6 after the name, 3 below the name line's top: 78 × 12 for "spot crypto", padding 0 4 plus 0 2 inside, radius 3, 700 8px, uppercase | fill rgba(184,184,184,0.2) / rgba(99,99,99,0.15); text #b8b8b8 / #000 |
| Right column | padding-left 24; the exchange 400 13px/18px in the middle of the row's height (y 193), ending 8 before a 24 × 24 logo whose right edge is the row's padding | #b8b8b8 / #464646 |
| Highlighted (keys) and hovered | `::before` inset 0 12, radius 8, `linear-gradient` of the state layer: white 5% / black 5% | renders #1d1d1d / #f2f2f2 |
| No results | the list shows a drawing and "No symbols match your criteria", centred | |
| Empty field | TradingView lists its own suggestions (53 rows) | |

### 3.4 Behaviour (beh)

| What | Result |
|---|---|
| Symbol button | opens the dialog with the chart's ticker ("BTCUSDT") in the field, all selected, and its results listed |
| A letter on the chart | opens it with that letter in the field, the caret after it (not selected), results listed; the next letter goes after it |
| Shift+6 (^) on the chart | opens it with "^" in the field |
| Highlight at the start | none |
| ArrowDown | the first Down highlights the first row; each Down the next. The field gets the row's full symbol ("BINANCE:BTCUSDT", "OKX:BTCUSDT", "CME:ETH1!"), caret at the end, and no new search is sent |
| ArrowUp | the row before; at the first row it stays there |
| Enter, a row highlighted | loads that row's symbol, closes |
| Enter, nothing highlighted | loads the typed text in capitals ("bitco" opened BITCO, an invalid symbol), even with results listed |
| Esc with the field typed in | closes at once; the focus goes to the page (`BODY`) |
| A click outside the card | closes it |
| The pause before a search | requests (`symbol_search`, read by wrapping `fetch`) go out 13 to 28 ms after a key; keys 3 to 15 ms apart sent one request for the last text, keys 20 ms or more apart one per key. So the pause is about 20 ms, not the browser version's 180 |
| Results | up to 50 rows at first, more on scrolling |

### 3.5 The watchlist's "Add symbol" dialog (2026-12-07 20:24 UTC, 1280 × 800, dark, CSS)

Opened by the watchlist's `[data-name="add-symbol-button"]` (tooltip "Add symbol"): `[data-name="watchlist-symbol-search-dialog"]`, the same dialog as symbol search. 220, 60, 840 × 680; the same field row (field 240, 76, 800 × 40, magnifier 28 at 240, input at 272, placeholder "Symbol, ISIN, or CUSIP"), tabs, list from 172 and rows of 835 × 58. **No title is drawn** and there is no close button; the only "Add symbol" text on the page is the button's tooltip (87 × 24). Each row has one more thing at its right: a 28 × 28 button with a plus (16 × 12) after the exchange's logo, at 1007, 188, which adds the symbol.

## 4. Change-interval box and interval menu

### 4.1 Box opened by typing a digit on the chart

| Part | Measure | Seen |
|---|---|---|
| Dialog | 273×193 at 584,354 in the 1440 × 900 viewport: the middle of the window (504, 304 at 1280 × 800, 4.1.1), padding 40px, radius 20px, dialog surface | CSS |
| Scrim | none (chart stays undimmed); a click outside closes the box and reaches what is under it (4.1.1) | px |
| Title | "Change interval", 700 20px/28px, with an 18px info icon (#707070 light) after it | CSS |
| Field | large field 193×48, radius 8px, centred 16px/24px text, focus ring 2px #2962ff | CSS, px |
| Hint under the field | the parsed interval in words ("5 minutes"), 12px/18px, #8c8c8c / #707070 | CSS |
| Error | invalid input ("5Z") turns the ring #f23645 and the hint into "Not applicable" in #f23645 | beh, px |
| Input | letters upper-case as typed | beh |

#### 4.1.1 Measured for Task 27

2026-12-07, 18:56–19:01 UTC. Chrome through the Playwright tools, viewport **1280 × 800** CSS px, pixel ratio 1, not signed in, BTCUSDT on 1D, candles. Dark first, light after the main menu's "Dark theme" row, then back. Intervals were chosen through the box and 1D chosen again; a "D" typed by mistake opened symbol search and loaded the symbol D, and BINANCE:BTCUSDT was loaded again; the page was left dark, BTCUSDT, 1D, candles. **CSS** is `getComputedStyle` and `getBoundingClientRect` (the box is `[class*="dialog-yWGN5P58"]`, its parts inside `[class*="dialogInner-"]`), **px** a pixel of a CSS-scale screenshot read in the page and not saved, **beh** typing and clicking. Values are dark / light.

| Part | Measure | Seen |
|---|---|---|
| Box | 273 × 193 at 504, 304: the middle of the **window** (at 1440 × 900 above it was 584, 354, the window's middle too). Radius **20** (not 6), padding 40. Dark: rgba(19,19,19,0.85) with `blur(15px) saturate(0.75)`, renders #141516 over the chart; light #fff. Shadow: the menus' three layers (1.4) | CSS, px |
| Title row | one row 174 wide, in the middle: "Change interval" 700 20px/28px (148 wide in the system font), 8 gap, an 18 × 18 info icon ("i" in a circle) at the title's top + 5, #8c8c8c / #707070. Margin under the row 16 | CSS |
| Info icon | its tooltip, 310 wide, above it: a sentence on how to type an interval (a number for minutes; or a number and S, H, D, W, M) | beh |
| Field | 193 × 48 at the box's 40, 84; 1px #303030 / #ebebeb line, radius 8, no fill (renders #161616 dark, #fff light); text 400 16px/24px, centred, #b8b8b8 / #000, 8 in from the edge (1 line, 2 margin, 5 padding) | CSS, px |
| Focus ring | 2 px #2962ff inside the edge, both themes | px |
| Error ring | 2 px #f23645 inside the edge, both themes | px |
| Hint | 3 under the field, 12px/18px, centred; #8c8c8c / #707070, "Not applicable" in #f23645 / #f23645 | CSS |
| Scrim | none | px |

Behaviour (beh):

| Action | Result |
|---|---|
| A digit on the chart | the box opens with the digit, caret at its end, the field has the keyboard |
| `,` on the chart | the box opens with the interval on screen, **all of it selected**: "1D", "1W", "3M", "5" for 5 minutes, **"240" for 4 hours** (hours as minutes) |
| A letter on the chart | symbol search, not the box |
| Enter on an interval | the chart changes to it and the box closes. 120 shows "2h"; **1440 shows 1D** (the hint said "24 hours"); 60S showed "1", 1 minute |
| Enter on "Not applicable" | **the box closes**, nothing changes |
| Esc | the box closes, nothing changes, the keyboard goes back to the page |
| A click outside | the box closes and **the click reaches what is under it**: on the header's Indicators button it opened the Indicators dialog |

What the field takes, typed letter by letter (the field shows capitals; the hint is quoted):

| Unit | Takes | Refuses ("Not applicable") |
|---|---|---|
| a number alone (minutes) | 1 to 1440: "90 minutes", "100 minutes"; whole hours as hours: 60 "1 hour", 120 "2 hours", 240 "4 hours", 1440 "24 hours"; a 0 in front: 05 "5 minutes" | 0, 00, 1441, 1.5, -1, +5, 1E2, a full-width digit |
| S | 1S to **299S** ("299 seconds"; 60S "60 seconds"), S alone "1 second" | 0S, 300S and more |
| H | 1H to **24H**, H alone "1 hour" | 0H, 25H |
| D | 1D to **365D**, D alone "1 day", 01D "1 day" | 0D, 366D, 400D, DD, 1DD |
| W | 1W to **52W**, W alone | 0W, 53W |
| M | 1M to **12M** (a typed m is months), M alone | 0M, 13M, 1440M |
| T (ticks) | 1T to 1000T: "1 tick" | 1001T |
| R (ranges) | 1R, 10R, 100R, 1000R: "10 ranges" | |
| anything else | | an empty field, a space before or after (" 5", "5 "), 1X, 4X, 1H1, H1 |

### 4.2 Interval menu (click on the interval button)

| Part | Measure | Seen |
|---|---|---|
| Menu | 195.6 wide, opens at x 235 (left edge of the button); fills the full height (y 0–900) and scrolls | CSS |
| First row | "Add custom interval…" with a + icon | CSS |
| Sections | Ticks, Seconds, Minutes, Hours, Days, Ranges; each header 24px tall, 11px/16px uppercase, letter-spacing 0.4px, #8c8c8c / #707070, a collapse chevron at the right | CSS |
| Rows | Ticks: 1, 10, 100, 1000 ticks. Seconds: 1, 5, 10, 15, 30, 45. Minutes: 1, 2, 3, 5, 10, 15, 30, 45. Hours: 1, 2, 3, 4. Days: 1 day, 1 week, 1 month, 3 months, 6 months, 12 months. Ranges: 1, 10, 100, 1000 ranges | CSS |
| Row box | 183.6×32 with padding 2px 4px; inner 28px; text 14px/18px with 4px left padding | CSS |
| Hover | fill #222 / #f2f2f2, radius 6px; a 24×24 star button (radius 4px, 18px icon, #8c8c8c / #707070) appears at the right | CSS |
| Current interval | fill #f2f2f2 with #000 text (dark) / #222 with #fff text (light) | CSS |
| Favourite star | hidden (opacity 0) unless hovered or favourited; with no favourites only the current interval shows in the top bar | CSS |
| Separators between sections | 1px, #303030 / #ebebeb | CSS |
| Paid-plan gating | not tested (seconds and ticks were not clicked) | |

---

## 5. Chart type menu

Menu 270.8 wide at x 284.8, same menu surface as §1.4, rows 40px tall (larger than the interval menu's 32px), 28px icon at x+10 and label at x+42. Groups separated by a 1px line with 6px above and below:

1. Bars, Candles, Hollow candles, Volume candles
2. Line, Line with markers, Step line
3. Area, HLC area, Baseline
4. Columns, High-low
5. Volume footprint, Time price opportunity, Session volume profile
6. Heikin Ashi, Renko, Line break, Kagi, Point & figure, Range

| State | Dark | Light |
|---|---|---|
| Current type | #f2f2f2 fill, #000 text and icon (by the interval menu's pattern; light measured) | #222 fill, #fff text and icon (px) |
| Hover | #222 | #f2f2f2, plus a "?" help icon and a star at the right (px) |

### 5.1 Chart type: the button and the menu, measured for Task 25

2026-12-07, 18:53–18:57 UTC. Chrome through the Playwright tools, viewport **1280 × 800** and **1280 × 1100** CSS px, pixel ratio 1, not signed in, BTCUSDT on 1D, candles, nothing starred (so the button is at x 281; with AAPL on 3M in section 2 it was at 284.8). Dark first, light after the main menu's "Dark theme" row, then back. Line was picked once and candles again; the page was left dark, on candles. **CSS** is `getComputedStyle` and `getBoundingClientRect`, **beh** is hovering, clicking or keys. Values are dark / light.

| Element (selector) | State | Property | Value | Seen |
|---|---|---|---|---|
| Button (`#header-toolbar-chart-styles button`) | rest | box | 38 × 38 at 281, 0, straight after the separator that follows the intervals; a 28 × 28 icon (`viewBox 0 0 28 28`) at 5, 5 in it; colour #b8b8b8 / #000000 | CSS |
| | | content | the icon of the type on screen, no text. `aria-label` and tooltip are the type's name ("Candles", "Line") | CSS, beh |
| | hover, pressed | fill | `::before` inset 2 px, radius 6 px, #222222 / #f2f2f2 | CSS |
| | menu open | fill | `::before` inset 0, no radius: the whole 38 × 38, #222222 / #f2f2f2; no tooltip | CSS |
| | | tooltip | the type's name, no keys: "Candles" 67 × 24 at 266, 42 and "Line" 43 × 24 at 278, 42: centred under the button, 4 px below the header; after about a second of hovering | beh |
| Menu (`[role=treegrid]`) | fits the window (1100 high) | place | 281, 40: its left edge at the button's, 2 px under the header | CSS |
| | higher than the window (800) | place | from y 0, over the header, as high as the window, and it scrolls | CSS |
| | | size | 270.78 × 917: padding 6 px, 21 rows of 40, 5 lines of 13. As wide as its longest name ("Time price opportunity", 146.78) and 124 more: 6 + 4 + the icon's 28 + 4 + the name + 74 + 4 + 6 | CSS |
| | | card | radius 6 px; fill rgba(19,19,19,0.75) over a blur of 11 px / #ffffff; shadow `0 0 2px, 0 3px 9px` in #000000 / #dbdbdb and #ebebeb; an inner 1 px line rgba(140,140,140,0.1) in dark only | CSS |
| Row (`[role=row]`) | rest | box | 258.78 × 40 at the card's x + 6, padding 2 px 4 px, radius 6 px; icon 28 × 28 at the card's x + 10; name 14px/18px, 400, at x + 42; #b8b8b8 / #000000 | CSS |
| | hover | fill | #222222 / #f2f2f2; text and icon unchanged | CSS |
| | the type on screen | fill, content | #f2f2f2 with #000000 text and icon / #222222 with #ffffff | CSS |
| | right end | actions | 74 wide: 24 empty, a help mark of 18 × 18 ("Click here to learn more"), 4, a star button of 24 × 24 with radius 4 px ("Add to favorites"), 4. Both show only while the row is hovered (opacity 0 otherwise) | CSS |
| Line between groups (`[role=separator]`) | | box | 258.78 × 13, as wide as the rows; the line 1 px in its middle, #303030 / #ebebeb | CSS |
| Order and groups | | | as in section 5 above, unchanged | beh |
| A click on a row | | | changes the type, closes the menu; the button shows the new type's icon and name | beh |
| A second click on the button | | | closes the menu | beh |
| Esc | | | closes the menu | beh |
| Down | | | moves the keyboard focus to the row of the type on screen; the menu itself has the focus when it opens | beh |

TradeCraft's menu lists its 15 types in this order: Bars, Candles, Hollow candles | Line, Line with markers, Step line | Area, Baseline | Columns | Heikin Ashi, Renko, Line break, Kagi, Point & figure, Range. TradingView's fifth group (Volume footprint, Time price opportunity, Session volume profile) and its Volume candles, HLC area and High-low have no TradeCraft type. TradeCraft's range bars are called "Range" here, as TradingView's.

---

## 6. Right sidebar and watchlist

### 6.1 Layout (CSS)

| Part | Measure |
|---|---|
| Right area | x 1094, 346 wide: panel 300 + 1px line + icon strip 45 |
| Icon strip | x 1395, 45 wide, padding 2px 0; buttons 44×44 (44px icon box), stacked at 46px pitch from y 44 |
| Strip order | Watchlist, details, and news · Alerts · Object tree and data window · (gap) · AI Copilot · Screeners · Pine Screener · Pine Editor · Calendars · Community · Notifications · Chats · Products · separator · Help (bottom, y 854) |
| Strip active | `::before` 38×38, radius 8px, #303030 / #ebebeb; icon #b8b8b8 / #000 |
| Panel header | y 42–90: title "Watchlist ▾" button 96×34 (600 14px/28px); right: Add symbol, Advanced view, Settings, each 38×38 |
| Column header | y 90–118 (28px), 14px/18px #8c8c8c / #707070: Symbol, Last, Chg, Chg%; sortable; bottom line 1px |
| Group header | 30px row + 6px top padding; chevron then "INDICES", 11px/16px uppercase #8c8c8c / #707070, text at x+42 |
| Row | 300×30 (31 incl. shared border), 1px separator line; logo 18px circle at x 1110; symbol 14px/14px at x 1134; data-mode letter ("D", "R") 700 10px #ff9800; numbers 14px, right-aligned columns ending at x 1256, 1326, 1386 |
| Last-price flash | the changed trailing digits are drawn in up/down colour |
| Hover | row fill #222 / #f2f2f2; a 22×22 remove (×) button appears at the right, radius 4px |
| Current symbol row | 2px outline, #8c8c8c / #222, no fill (px); its radius is 6 (section 6.4, CSS) |
| Selected row (right-click or multi-select) | fill #142e61 token / #bbd9fb measured |
| Details pane | split handle 5px at y 470 (page colour); symbol header 600 14px; description 12px/22px; price 600 28px/36px with "USD" 12px/16px; "Market open" 13px/18px #089981; labels 12px/16px #707070 / #8c8c8c |
| Resizing | handle exists (5px between watchlist and details); dragging not tried. The panel's width: section 6.3 |

### 6.2 Row context menu (beh, right-click on TSLA)

252 wide. Rows 32px: Flag/Unflag TSLA (shortcut ⌥ ↵) · a 28px row of flag colours · separator · Add TSLA to watchlist · Add TSLA to compare · Add note for TSLA · separator · Add section · Add symbol.

### 6.3 Right panel: the rail, the panel's width and what hides it

2026-12-07, 22:04–22:20 UTC, 1280 × 800 unless a row says otherwise, not signed in. Values are dark / light. The rectangles of the row's parts are in section 13.

**The rail** (`[data-name="right-toolbar"]`, in `.widgetbar-tabs`: 45 wide, pane colour, `padding: 2px 0`).

| What | Value | Seen |
|---|---|---|
| Buttons, top to bottom | Watchlist, details, and news (`base`) · Alerts (`alerts`) · Object tree and data window (`object_tree`) · a filler that takes the room left · AI Copilot · Screeners · Pine Screener · Pine Editor · Calendars · Community · Notifications · Chats · Products · a line of 33 × 1 (#303030 / #ebebeb) · Help. The first three open a page of the panel; the others open dialogs or TradingView's pages | CSS, `data-name` and `aria-label` |
| TradeCraft has now | the first only, as Watchlist. Alerts and the object tree come with stages 4 and 2; the rest are TradingView's services | |
| A button | 44 × 44 at x 1235.5 (in the middle of the 45), the first at y 44, the next 46 lower (`margin-top: 2px`). `cursor: default`. `tabindex="-1"` | CSS |
| Its icon | an `svg` of 44 × 44 filled with `currentColor` #b8b8b8 / #000000; the drawing is about 22 × 23 in the middle (`getBBox` of the first: 11, 10, 22 × 23) | CSS |
| Its fill | `::before`, 38 × 38 (`inset: 3px`), radius 8. None at rest. Under the pointer #222222 / #f2f2f2. The open panel's button (`aria-pressed="true"`) #303030 / #ebebeb, and #464646 / #dbdbdb under the pointer; pressed is the same as under the pointer. `transition: background-color 0.06s` | CSS, by moving the pointer onto it in steps |
| Tooltip | the button's name and no key: "Alerts" is 54 × 24 at 1178, 100, so it ends 3 left of the button and is level with its middle; #303030. After about half a second | CSS |
| Shortcut | none: no key in the tooltip and no hotkey attribute | CSS |
| Line between panel and rail | x 1234, 1 wide, the page colour: the right `border` of `.widgetbar-pages` | CSS, px |
| Top left corner | square while the panel is open, round 4 while it is closed, when the gap is beside it | CSS `border-start-start-radius` |

**The panel** (`.widgetbar-pages`: content 300, with a 1 px `border-inline` in the page colour; the left one lies in the gap, so the content starts at 934).

| What | Value | Seen |
|---|---|---|
| Width when first opened | 300 | CSS; `localStorage` `tradingview.widgetbar.layout-settings` has `settings.width` 300 |
| Least width | 200: the content stops at 200 while the pointer goes on towards the rail | beh, dragging in steps of 2 |
| Dragged to 50 or less | the panel hides (`.hidden`, width 1): at 52 asked for it is still 200, at 50 it is gone. Going back out with the button still down shows it again at 200 | beh |
| Let go while hidden | it stays closed, the button isn't pressed. Which width it has when it is opened again wasn't told apart: it was 200 before the drag and 200 after | beh |
| Greatest width | what leaves `.layout__area--center` 296 wide: 878 at 1280 (56 + 296 + 4 + 878 + 1 + 45), 1518 at 1920 | beh |
| What is remembered | the width asked for, at least 200 but not cut to the greatest: dragged to x 100 in a 1280 window it shows 878 and stores 1133, and in a 1920 window it is then 1133. A closed panel adds `"minimized": true` and keeps the width | `localStorage` after each release |
| When it is saved | at the release, and at a click on a rail button | `localStorage` |
| Opened again | as wide as it was | beh |
| A double click on its edge | nothing | beh |
| Clicking the open panel's rail button | closes it: the chart area is 56 to 1231, then the 4 gap, then the rail | beh, CSS |
| Window narrower than panel + 296 | the panel shrinks so that the chart area keeps 296 (window 700: 298; 660: 258; 602: 200). The stored width stays | beh, `page.setViewportSize` |
| Window too narrow for 200 | at 601 the panel closes and the rail stays; it stays closed when the window is wide again, and nothing is stored, so a reload opens it. A click on the rail's button at 601 opens nothing and stores `minimized` | beh |
| Window 600 or narrower | neither rail nor panel (`.js-hidden`): the chart area goes to the window's edge. At 601 both are back, the panel closed | beh |

**The strip** (`.widgetbar-handle`).

| What | Value | Seen |
|---|---|---|
| Place | 5 wide, the whole height, from 3 left of the panel's content to 2 into it (931 to 936); with the panel closed 1232 to 1237 | CSS |
| Cursor | `ew-resize` (the bottom panel's strip has `ns-resize`) | CSS |
| Under the pointer and while dragged | nothing is drawn: the gap's pixels stay the page colour | px |
| Dragging | the edge keeps its place under the pointer, 1 px for 1 px | beh |
| Cursor during a drag | the strip's, wherever the pointer goes: the strip holds the pointer's capture (`hasPointerCapture(1)` is true from the press to the release, 2026-12-07 23:05 UTC), and a browser shows the capturing element's cursor. What is under the pointer then (the chart's canvas with `crosshair`, a watchlist row with `default`) doesn't show its own | CSS, beh |

**The tab that hides the panel** (`.widgetbar-hider`, `title="Hide Tab"`).

| What | Value | Seen |
|---|---|---|
| Place | 9 × 27 at 931, 715: 3 left of the panel's content, `bottom: 58px`. Above the strip. Gone while the panel is closed | CSS |
| Drawing | a box of 8 × 26 with round corners of about 3, filled in the pane colour #000000 / #ffffff with a 1 px line in the page colour #222222 / #ebebeb; an arrow pointing at the rail, 2 × 7 at 3.5, 10, a 1 px line in #b8b8b8 in both themes | CSS (`fill`, `stroke`, `getBBox`), px |
| Under the pointer | fill #f2f2f2 / #222222, line #dbdbdb / #464646, arrow #000000 / #ffffff. The computed styles say so; a screenshot taken then showed the resting colours | CSS |
| A click | closes the panel | beh |

**TradeCraft beside it** (the shell's golden images `shell`, `shell-side-closed` and `shell-side-hider`, and the numbers above).

The same: the row's widths at 1280 (gap 4, panel 300, line 1, rail 45), the button's box, fill and colours in each state, the tooltip left of the button, the corners, the panel's 200 and the chart's 296, hiding at 50, what is remembered and when (a drag out of the window's left edge stores a panel that reaches that edge, 1230 at 1280, which is as far as a pointer in TradingView's page gets: 1233), the strip's place, its cursor also while it is dragged away from under the pointer, its lack of a picture, the tab's place, size and colours, the rail and the panel going in a window of 600 and the panel staying closed after it.

| Part | Difference | Reason |
|---|---|---|
| Rail | One button | The other panels come with their stages; the rest are TradingView's services |
| The button's name | "Watchlist" | The panel has no details or news |
| Icons | The list and the tab's arrow are our drawings | Nothing is traced |
| Button at 1× | Starts at 1235, not 1235.5 | Whole pixels; at 2× it is in the middle |
| Tooltip | 4 from the button, with the kit's ear | The kit's tooltip, measured in section 15 |
| Closed panel's strip | 1 further left (1231 to 1236) | It is where the edge of a panel without a width would be, so a drag out of it is measured like any other |
| Let go while hidden | Opens again as wide as before the drag | Not told apart on TradingView (above) |
| The tab's tooltip | The kit's, above the tab | TradingView's is the browser's `title` |
| Motion | No 0.06 s fade of the fill | No frames for decoration |
| Tab key | Reaches the rail's button and the tab | The kit's buttons |

### 6.4 Watchlist

2026-12-07, 22:52–23:03 UTC, 1280 × 800, not signed in, the panel 300 wide from x 934 and y 42. Values are dark / light. Lengths are from the panel's left and top unless a row says otherwise. Found by `[data-name="watchlists-button"]`, `[data-name="add-symbol-button"]`, `[data-name="tree"]` and its `[data-symbol-full]` rows; the titles are the buttons of the row above the tree.

**The head** (300 × 48, `padding: 0 16px`).

| What | Value | Seen |
|---|---|---|
| The name's button | 96.1 × 34 at 8, 7 for "Watchlist": `padding: 0 1px 0 8px`, the name 600 14px/28px (63.1 wide), then a box of 24 × 34 with the chevron. Text #b8b8b8 / #000000. No tooltip | CSS |
| Its chevron | 8 × 4, 8 after the name, at y 22 of the head (the middle of the button). Under the pointer it is 2 lower. While the menu is open it is turned round (`matrix(-1, 0, 0, -1, 0, 0)`) | CSS, by hovering and opening |
| Its fill | `::before` over all of it, radius 6: none at rest, #222222 / #f2f2f2 under the pointer and while the menu is open | CSS |
| Head buttons | Add symbol, Advanced view, Settings: each 38 × 38 from x 178, 216 and 254, y 5, with a fill of 34 × 34 (`inset: 2px`), radius 6, #222222 / #f2f2f2 under the pointer, and an icon in a 28 box in the text colour | CSS |
| Add symbol's tooltip | "Add symbol", 89 × 24, above the button and 4 from it, in the middle | CSS, after a hover |

**The list menu** (a click on the name's button; `[class*=watchlistMenu-]`).

| What | Value | Seen |
|---|---|---|
| Place | under the button, their left edges in line, 2 lower; 210 wide, `padding: 6px 0`, rows inset 6 | CSS |
| Rows | 32 high, radius 6, with an icon in a 28 box 4 from the row's left and the label 400 14px/18px 36 from it; #222222 under the pointer | CSS |
| Entries, not signed in | Share list (a switch, no icon) · Add alert on the list… · Make a copy… · Rename · Add section · Clear list · a line · Create new list… · Upload list… · a line · Open list… (⇧ W, 12px/16px #8c8c8c) | beh |
| What they do without an account | Create new list… opens a page about paid plans ("Multiple watchlists"); Rename opens the log-in page. The dialogs for a name, and for deleting, weren't seen | beh |
| Lists | not in the menu: Open list… has them, in a dialog (not seen without an account) | |

**The titles** (300 × 28 under the head; `border-bottom: 1px solid` #303030 / #ebebeb).

| What | Value | Seen |
|---|---|---|
| Titles | Symbol, Last, Chg, Chg%: 400 14px/18px, #8c8c8c / #707070, 4.5 under the row's top. Before Symbol, from x 0, a 12 × 13 mark that sorts by flag | CSS |
| Where they are | Symbol starts at 16 (48.2 wide). Chg% ends at 284, Chg at 224, Last at 155.6 with the columns below: each number's title ends 8 left of where its numbers end (6.7 for Last), because the titles' row is 4 narrower inside than a row and its last column has `margin-right: 8px` | CSS |
| Under the pointer | the title in the text colour #b8b8b8 / #000000 | CSS |
| A click | sorts the rows by that column, the smallest first (Symbol: by the ticker's letters). A second click turns the order round, a third turns it back: it never returns to the list's own order by itself. Each section is sorted by itself | beh: Last three times, Chg, Symbol twice |
| The sorted title | #2962ff, #1e53e5 under the pointer, with an arrow in a box of 18 × 18 (`margin: 0 -3px`, the drawing 8.7 × 10.2, #2962ff): before the title of a column of numbers, after Symbol. It points up for the smallest first and is turned upside down for the largest first | CSS, px |
| Back to the list's order | while the rows are sorted, a button of 18 × 24 at the row's right end (282 to 300, 2 under its top): an icon of 18 in #8c8c8c, and under the pointer #b8b8b8 on a fill of #222222 with radius 6, `inset: 2px`. Tooltip "Return to custom watchlist order", above it. A click undoes the sorting | CSS, beh. Dark only; light wasn't read |
| Kept? | no: after a reload the list is in its own order, and `localStorage` has no key for it | beh |

**The rows.**

| What | Value | Seen |
|---|---|---|
| A row | 300 × 31 every 30: `border-width: 1px 0` in #222222 / #f2f2f2, so each row's line is the next one's too, and the cells are in the 29 between. Fill: the pane colour | CSS |
| The symbol | a logo of 18 × 18 at 16 with 6 after it, then the ticker without its exchange (BTCUSDT), 400 14px/14px, text colour, in the middle of the row's 31. A ticker that has no room is cut off (BTCUS, EURUS) | CSS, px |
| The numbers | 400 14px, right-aligned, each ending 8 before its column's right edge: Chg% at 292, Chg at 232, Last at 162.3 with the widths below. `font-feature-settings: "lnum", "tnum"`: every digit is 8.67 wide, a comma or a point 4.03 | CSS |
| The columns | each column of numbers is as wide as its widest number and 8: Last 74.7 (26,454.17 is 66.7), Chg 69.7 (−0.00063 is 61.7), Chg% 60 (−10.36% is 52). The symbol's column has the rest, from 16 | CSS, over 17 rows |
| What the numbers say | Last with the symbol's decimals; Chg with as many decimals as Last (7,222.54 and −74.53; 1.08645 and −0.00063); Chg% with two. A fall has U+2212 before it, a rise no sign | text of the cells |
| Their colours | Last in the text colour; Chg and Chg% #22ab94 for a rise and #f23645 for a fall, in both themes | CSS |
| A price that changes | the new price is drawn in the text colour; 500 ms later its digits from the first one that changed to the end are #22ab94 or #f23645, by whether it rose or fell, and stay so until the next price comes | `MutationObserver` on BTCUSDT's cell over 12 s: 8 prices, each coloured 499 to 501 ms after it came |
| Under the pointer | the row's fill #222222 / #f2f2f2, and at its right end a button of 22 × 22, 6 from the row's edge and 4.5 under its top, radius 4, over the number: fill #222222 / #f2f2f2 with an icon of 18 in #808080; under the pointer fill #464646 / #dbdbdb and icon #b8b8b8 / #000000. No tooltip. It takes the symbol out of the list (not clicked) | CSS |
| The chart's symbol | `[data-active=true]`: a line of 2 in #8c8c8c / #222222 with radius 6 around the row's 29 (`::after`, `inset: 0`), no fill. The list is scrolled so that this row is in view when the page loads (`scrollTop` 365) | CSS |
| A click on a row | shows its symbol on the chart; the row is the active one, and the list has the keyboard: the arrows down and up then show the next and the previous symbol | beh |
| A right click | the row gets the fill #142e61 / #bbd9fb and a menu of 252 opens at the pointer: Flag/Unflag X (⌥ ↵) · a row of seven flag colours · a line · Add X to watchlist (a submenu) · Add X to compare · Add note for X · a line · Add section · Add symbol. Rows 32 with icons, as the list menu's | beh, CSS |
| A section's heading | 300 × 37: a line of 1 on top, 6 of padding, then 30 with a chevron in an 18 box at 16 (#808080) and the name at 42, 400 11px/16px in capitals, #8c8c8c / #707070. It stays at the list's top while its rows scroll under it (36 high there, without the line) | CSS |
| Adding a symbol | the + opens the dialog of section 3.5; each of its rows ends with a button of 28 × 28 ("Add to Watchlist"). Without an account a click on a row or on that button opens a sign-up page over the dialog, which stays open under it. Whether the dialog stays open after a symbol was added wasn't seen | beh |
| An empty list | not seen: the list can't be emptied without an account | |

**Under the list.** A strip of 5 (`ns-resize`) at y 378 of the panel, then the details of the chart's symbol from 377 to the bottom: a head of 48 with a logo of 24, the ticker 600 14px and three buttons of 38; the name and the exchange 12px/22px; the type 12px/17px #8c8c8c; the price 600 28px/36px with its currency 12px/16px; the change 600 16px/24px; "Market open" 13px/18px #089981; Volume and Avg. volume (30D), labels 12px/16px #707070 over values 13px/18px; then a card with news.

**TradeCraft beside it** (the shell's golden images, and the numbers above).

The same: the head's height, the name's button with its fill, its chevron and how it moves and turns, the + button's box and tooltip; the menu's place and width; the titles' row, where the titles are, their colours, the sorted title with its arrow, what clicks do, the button that undoes the sorting and its tooltip, and that the sorting isn't kept; the rows' height and lines, where the symbol and the numbers are, the columns' widths, the numbers' texts, signs and colours, the fill under the pointer, the remove button's place, size and colours, the line around the chart's symbol and that it is scrolled into view, and what a click on a row does.

| Part | Difference | Reason |
|---|---|---|
| Head | One button, +, where TradingView's third one is | Advanced view and the list's settings (which columns, the table's density) aren't built |
| List menu | The lists are in the menu, with the one on screen picked, and TradeCraft's All lists; Delete list is in it | TradingView switches and deletes lists in a dialog, Open list…, which wasn't seen without an account |
| List menu | No Share list, Add alert on the list…, Add section, Upload list…; no icons before the entries | Sharing is TradingView's service; alerts and import are stage 4; sections aren't built; the kit's menu rows with icons are the chart-type menu's 40, and the five icons aren't drawn yet |
| List menu in All lists | Make a copy, Rename, Clear and Delete name the list they act on, the active one: "Make a copy of Swing…", "Rename Swing", "Clear Swing", "Delete Swing" | All lists is TradeCraft's view, which shows every list, so a label without a name doesn't say which; tradingview.com has no such view, and a guest can't have a second list to see what its menu says then |
| Dialogs | "Create new list", "Rename list", "Make a copy", `Delete the list "X"?` and `Clear the list "X"?` are TradeCraft's wording in the kit's dialog | TradingView's weren't seen without an account |
| Dialogs | Enter in the dialog that asks before a list is deleted or cleared is Cancel | Proposed, as the safe one: TradingView's wasn't seen |
| Sections (`###Name` entries) | Not built: such an entry would show as a symbol | Today's browser version has none either (Task 33) |
| All lists | Every list under a heading of a row's height with its name in capitals and its count; the active list's in the accent colour | TradeCraft's own view; the heading is a row high because the kit's list has rows of one height |
| Titles | No mark that sorts by flag | No flags |
| Titles | Last's title ends 8 left of its numbers, not 6.7 | TradingView's 1.3 comes from its titles' row being squeezed |
| Rows | No logo: the symbol starts at 16 | TradeCraft has no logos |
| Rows | The symbol's text is 0.5 higher at 1× | Whole pixels |
| Digits | Inter's proportional digits, each in the middle of a box as wide as the widest (9.05 at 14 px, where TradingView's tabular ones have 8.67; a point or a comma is 4.03 in both) | Gio's shaper can't ask a font for its tabular figures |
| Decimals | Exchange rates and American and Indian shares have their market's (29.1), the same as on the chart, and any other price has as many as its size says, up to 8 under 0.01. A symbol's last digit of a pip isn't smaller | A quote doesn't say the size of a price's steps. The chart counts the decimals of the bars (29.1) |
| A narrow panel | When the numbers leave the symbols less than 72, the Chg column is left out, and it comes back when they leave 88 | Proposed: TradingView wasn't seen with numbers that long, and without it one price of eight decimals leaves every symbol two letters |
| Remove button | 4 under the row's top at 1×, not 4.5 | Whole pixels |
| Right click | No menu | Its entries are flags, compare, notes and sections, none of which is built; Add symbol is the head's + |
| Arrow keys | Don't step through the list | The list doesn't take the keyboard yet |
| Rows' tooltips | None | TradingView's has the symbol's name and its market's state, which TradeCraft doesn't have for a row |
| Add symbol | The dialog stays open after a pick and its row then has a tick; picking a symbol the list has does nothing | Proposed: it wasn't seen without an account |
| An empty list | "Empty list. Add a symbol with +." | Not seen on TradingView |
| Details under the list | Not built | They need the symbol's name, market hours, volume and news |


### 6.5 Watchlist, dragging

2026-12-08, 00:01–00:04 UTC and 00:37–00:50 UTC, the default list of a visitor, dark / light. Found by `[data-symbol-full]` rows, the drop mark `[class*="dropTarget-"]` and the picture under the pointer, the `position: fixed` element with `z-index: 100`. Mouse moves of one px at a time, 60 to 250 ms apart.

| What | Value | Seen |
|---|---|---|
| When a drag starts | after the pointer has gone more than 1 px from the press, up, down or sideways: at 1 px nothing, at 2 px the drag is on. A press and release without that is a click | beh, both directions, twice |
| The row being dragged | stays in its place with the fill of a selected row, #142e61 / #bbd9fb, until the drop | CSS |
| What follows the pointer | a box 300 wide (the panel's width) and 28.5 high whose top left corner is at the pointer, filled #142e61 / #bbd9fb, with the ticker (GBPUSD, no exchange) 400 14px in the text colour #b8b8b8 / #000000, `padding: 6px 16px`; the box and its text at `opacity: 0.5` together. It isn't cut to the panel: it goes over the rail and out of the window, and over the chart | CSS, px (#0a1731 over the dark pane, half of #142e61) |
| The drop mark | a line of 2, #2962ff in both themes, across the panel's 300 from its left edge, on the line between two rows: 262.5 to 264.5 for rows that meet at 263. At its left end a ring: 10 × 10 (6 inside a border of 2 in #2962ff, radius 5), filled #222222 / #ffffff, its middle on the line | CSS (`::before`: `top: -4px`, `left: 0`), px |
| Where the mark goes | over a row's upper half, above the row; over its lower half, below it. Over the row being dragged there is none. Over a section's heading: its lower half puts the mark above the section's first row, its upper half above the heading, at the end of the section before | beh, in steps of 4 and 2 px over three rows and the FOREX heading |
| A drop | the symbol goes where the mark is; the chart's symbol doesn't change (the release isn't a click). A visitor's list is back in its own order after a reload | beh |
| Under the last row | at the scroll's end, in the 5 px between the last row and the list's bottom edge: the mark stays where it last was (below the last row), and a release drops nothing | beh, at 1280 × 800 |
| Near the list's top or bottom edge | the rows scroll: from about 200 ms after the pointer got within 10 px of the edge, inside the list, by 1 px a frame for each px it is into that band at 60 frames a second (9 px from the edge 61 px/s, 8 122, 6 243, 4 367, 2 486, at the edge 609). They stop when the pointer leaves the band and at the scroll's end. Over the titles above the list, and over the strip under it, nothing scrolls | beh, `scrollTop` sampled at each animation frame, at 1280 × 450 |
| A drop on sorted rows | the mark goes between the rows as they are shown. The drop gives the whole list the order it is shown in, every section, with the symbol where the mark was, and ends the sorting: the button that undoes it goes, and the title is grey again | beh: sorted by Last, TVC:DJI dropped on TVC:DXY's upper half; the list then was VIX, DJI, DXY, SPX, NDQ, NFLX, AAPL, TSLA, SILVER, USOIL, GOLD, … |
| Leaving the panel | over the chart the mark stays where it last was and the picture follows the pointer. A release there drops nothing | beh |
| Esc | ends the drag: the picture and the mark go, the row keeps its selected fill, a release after it drops nothing, and moving on doesn't start another drag | beh |
| Cursor | none of its own: what is under the pointer shows its cursor (`default` over the rows, `crosshair` over the chart) | CSS |

**TradeCraft beside it.**

| Part | Difference | Reason |
|---|---|---|
| The picture | 28 high, not 28.5 | Whole dp |
| All lists | A list's heading is a heading of tradingview.com's sections: its upper half drops at the end of the list above, its lower half at the top of its own list. The first heading has no list above, so both its halves are the top of its list. Over the line of an empty list the drop goes into that list | TradeCraft's lists are tradingview.com's sections here; its first section's heading has unsectioned rows above it, which a TradeCraft list can't have |
| All lists | Over the row of the dragged symbol in another list nothing is marked, and a drop next to it puts the symbol in that row's place | The list can't have the symbol twice |
| A drop on sorted rows | Each list on screen takes the order it is shown in; in All lists that is every list, as tradingview.com's every section | TradeCraft's lists are its sections |
| Under the last row | Also with room under it, which tradingview.com's list has only 5 px of | |
| The row being dragged | Its fill is the selected row's, but a row isn't selected after the drop | TradeCraft's rows have no selection |
| The heading that stays at the top | In All lists it is a heading for the drag too: a press on it starts none, and a drop on it uses its halves, with the mark on its top or bottom edge since the places it stands for are out of view | Not tried on tradingview.com |
| Scrolling while dragging | The band is 10 dp at the bottom too; tradingview.com's strip under the list covers its last 2 px | TradeCraft's list has no strip under it |

---

## 7. Legend

| Part | Measure | Seen |
|---|---|---|
| Series row | x 60, y 46, 24px tall | CSS |
| Logo | 18px circle before the title | px |
| Title | "Apple Inc · 3M · NASDAQ", 400 16px, #dbdbdb / #000 by pixel (lighter than `text-primary` in the dark theme); three buttons ("Change symbol", "Change interval", exchange), 12px padding between parts with a dot separator | CSS |
| Status pill "Open" | 13px, #42bda8 (dark) / #056656 (light) on a tinted fill | CSS, px |
| Other badges | "Indicative data" (pink), "Get primary feed" (filled pink) | px |
| OHLC | label ("O") 13px in the title's colour (#dbdbdb / #000, px), value 13px in candle colour (#089981 / #f23645); groups about 6px apart; then change "+14.03 (+4.21%)" in the same colour | CSS |
| Buy / Sell boxes | 65.4×34, radius 6px, 1px border, 13px: Sell #f23645, Buy #2962ff, on pane colour; spread between them 10px/10px | CSS |
| Indicator row ("Vol 2.06 B") | y 112, 24px; name 13px in the title's colour (px), value #26a69a | CSS, px |
| Hover on a row's title | title box gets pane fill + 1px border (#303030 / #dbdbdb), radius 4 0 0 4; a 114×24 button group attaches to its right (radius 0 4 4 0) with Hide, Settings, Remove, More options, each 28×22 with an 18px icon | CSS, beh |
| Series hover buttons | "Flag symbol" and "More options for Apple Inc", 28×24, shown on hover only | CSS |
| Selected indicator | 1px outline #1848cc (dark) / #2962ff (light) around the row; plot shows selection points | px |
| Collapse chevron | "Hide indicator legend" (one indicator row; "indicators" with more, section 7.1): 29×21 box at 65,139, radius 3px, 1px border #303030 / #dbdbdb, fill pane colour at 80% | CSS |

### 7.1 Indicator rows, their buttons and the collapse button

2026-12-08 (23:34–23:50 UTC on the 7th), for PR 6's Task 39. Chrome (Playwright MCP), 1280 × 800, pixel ratio 1, not signed in. The chart page still asks for a sign-in before an indicator can be added, so this was measured on TradingView's chart widget, as section 17 was: `https://s.tradingview.com/widgetembed/?symbol=NASDAQ%3AAAPL&interval=D&theme=dark&style=1&studies=MAExp%40tv-basicstudies%1FRSI%40tv-basicstudies&hidesidetoolbar=1&hidetoptoolbar=1`, and the same with `theme=light`. Its legend has the chart page's classes (`legend-…`, `item-… study-…`, `titlesWrapper-…`, `buttons-…`, `toggler-…`), found here by `[class*="…"]`, `aria-label` and `title`. The widget's pane colour is #000000 (dark) and #ffffff (light). In the widget the EMA was hidden and shown again, the legend collapsed and opened, and the volume removed (light pass only); nothing belongs to an account. Values are dark / light, lengths CSS px from the pane's top left corner unless a row says otherwise. The browser was closed after.

| Part | Measure | Seen |
|---|---|---|
| Legend's place | each pane has its own legend, 4 from the pane's left edge and 4 from its top (price pane at 1, 40: legend at 5, 44; RSI pane at 1, 528: legend at 5, 532). `max-width: calc(100% - 56px)` in the price pane, `calc(100% - 112px)` in an indicator pane | CSS |
| Rows | the series' row is 24 high; each indicator's row is 24 high, directly under it and under each other (y 68, 92 for a legend at 44). The widget's volume is one of them ("Vol 29.99 M") | CSS |
| Where a pane's rows are | the EMA's and the volume's in the price pane's legend; the RSI's alone in the RSI pane's, at that pane's top left | CSS |
| Name | 13px, weight 400, line-height normal (15 high, in the middle of the row), #dbdbdb / #000000. It starts 5 right of the row's edge: a 1px border, 1px padding, 3px padding | CSS |
| Inputs ("9", "close") | 13px, 400, #8c8c8c / #636363; the first 3 after the name, the next 4.1 after the first (each is an element of its own, tooltip "Length", "Source") | CSS |
| Title box | from the row's left edge to 4 after the last input (`padding: 0 4px 0 1px`), 24 high; at rest `background` is the pane colour at 50% and the border transparent | CSS |
| Values | start 4 after the title box; each 13px, 400, in its plot's colour (EMA #3a78aa in the widget, RSI #8e1599, volume #26a69a). A value has 6 of padding after it and the last one 4 (MACD's three in the widget: 6, 6, 4), so they are 6 apart. Their box has the pane colour at 50% too | CSS |
| A value the bar doesn't have | "∅" in the name's colour (the volume's hidden MA value) | CSS |
| Row under the pointer | title box: pane colour, opaque, 1px border #303030 / #dbdbdb on its top, left and bottom, radius 4 0 0 4. A box of buttons attaches at its right, over the values, which stay where they are underneath: 114 × 24 for four buttons (28 each, 1 of margin after the last, the 1px border; the same on the chart page's volume row), pane colour, 1px border on its top, right and bottom, radius 0 4 4 0. Cursor `default` on the row and its buttons | CSS, beh |
| Buttons | Hide, Settings, Remove, More, in that order (`aria-label`; tooltips "Hide", "Settings", "Remove", "More"). Each 28 × 22 inside the box's border, the last with 1px of margin after it; an 18 × 18 icon in its middle, drawn in #dbdbdb / #000000 | CSS |
| Button under the pointer | a fill behind the icon, the button's size (`::after`, inset 1px 0), radius 2: #222222 / #f2f2f2; while pressed #303030 / #ebebeb. The icon keeps its colour | CSS, beh |
| Tooltip | the kit's tooltip (24 high, #303030, 13px), above the button | beh |
| Hidden indicator | class `disabled`: name and inputs #555555 / #b8b8b8, the values aren't shown, and the first button stays on the row, away from the pointer too: 28 × 24 at the title box's right, its icon a struck-through eye in #dbdbdb / #000000 over the pane colour at 50%, `aria-label` and tooltip "Show". Under the pointer the row has all its buttons | CSS, beh |
| Indicator that is loading | the row has the three loading dots of section 14.3 after its values (`span.loader`, hidden otherwise) | CSS (the element; not seen running) |
| Indicator that failed | not seen: the widget's indicators don't fail | |
| A click on the row | selects the indicator: the title box and the buttons' box get a 1px border #1848cc / #2962ff, and stay as under the pointer | beh |
| Collapse button | `button.toggler`, under the last row of the price pane: 29 × 21, 5 right of the rows' left edge and 3 below the last row (10, 119 for rows ending at 116; `padding-block: 3px` around it). Fill: pane colour at 80%; 1px border #303030 / #dbdbdb; radius 3. Inside, a 15 × 15 arrow (an 8.4 × 4.6 chevron pointing up) in #dbdbdb / #000000 | CSS |
| Collapse button's name | `aria-label` and tooltip: "Hide indicator legend" while the pane has one indicator row, "Hide indicators legend" with two or more; collapsed, "Show indicator legend" and "Show indicators legend". Read on the chart page with the volume alone (singular, both states), in the widget with EMA and volume (plural) and after removing the volume there (singular) | CSS, beh (second pass, below) |
| Collapse button under the pointer | an overlay rgba(184,184,184,0.2) / rgba(99,99,99,0.15) over it, and the arrow #f2f2f2 / #000000 | CSS |
| Collapsed | every indicator row of the pane is gone (the volume's too); the series' row stays. The button moves up to where the first row was (10, 71), its arrow turned to point down in a 19 wide box, followed by the number of hidden rows ("2"), 13px/16px in the arrow's colour with 4 of padding after it: 33.1 × 21. The arrow turns in 0.1 s | CSS, beh |
| Which panes have the button | the price pane, also with one indicator row (seen after removing the volume: 29 × 21 at 10, 95). An indicator pane with one indicator has none (`onlyOneSourceShown`: `display: none`) | CSS, beh |
| Pointer | only the title boxes, the values, the buttons and the collapse button take the pointer (`pointer-events: none` on the legend, `auto` on those); the rest of the legend's box leaves it to the chart | CSS |

Second pass, 2026-12-08 (00:23–00:30 UTC), for the main rows and the collapse button's name: `https://www.tradingview.com/chart/?symbol=BINANCE%3ABTCUSDT&interval=60`, Chrome (Playwright MCP), 1280 × 800, dark, not signed in (`is-not-authenticated`), the watchlist panel open, so the plot is 794 wide at 56, 42. The legend was collapsed and opened once. Then the widget again with EMA, RSI and MACD, at 1280 and at 560 wide. The browser was closed after.

| Part | Measure | Seen |
|---|---|---|
| Legend's width | on the chart page the legend is 782 wide in the 794 plot: 4 from its left edge and 8 from its right (`max-width: 100%`). It is inside the plot, not over the price axis. The widget's is narrower by 56 (its pane buttons), and an indicator pane's by 112 | CSS |
| Title row | 24 high. Title box as an indicator's: 1px border, 1 and 3 of padding, so the first text is 5 from the legend's edge, after an 18px logo and 4 more when there is one; 4 of padding after the last text. Texts 16px, weight 400, #dbdbdb, 19 high; the parts ("Bitcoin / TetherUS", "1h", "Binance") have 12 between them with a "·" in it | CSS |
| Prices | `valueItem`s: a letter ("O") 13px in #dbdbdb with 1 of padding after it, then the price 13px in the bar's colour; 6 of padding after each item, and after the change | CSS |
| Where the prices are | on the title's row when they fit after it: in the widget at 1280 the title box is 216 wide, the status pills 206, and the prices follow at 4 after them, in the same 24 row. When they don't fit they are on a line of their own under the title, 18.5 high, 4 from the legend's left edge: on the chart page at 1280 (title 262, pills 266, prices 446 in 782) and in the widget at 560. The rows after it move down by 18.5 (first indicator row at 44 + 24 + 18.5 in the widget) | CSS, by resizing |
| At 1280 wide | so on tradingview.com's chart page with the watchlist open the prices are under the title, because of the status pills ("Open", "Indicative data", "Get real-time"), which TradeCraft doesn't have. Without them the title and the prices need 262 + 4 + 446 of the 782 | CSS |
| Title under the pointer | the title box gets the pane colour and the 1px border #303030, radius 4 0 0 4, with buttons "Flag symbol" and "More" attached; the part under the pointer has a fill #222222 behind it, radius 3, 20 high. Cursor `default` | CSS, beh |
| Volume | an indicator row, "Vol · BTC" 13px #dbdbdb and the value in the column's colour without its alpha (#ef5350); its buttons under the pointer are Hide, Settings, Remove, More in a 114 wide box | CSS, beh |
| Between the rows | the Buy and Sell buttons, 42 high, which TradeCraft doesn't have | CSS |

What the chart takes: a legend 4 dp inside each pane, cut off 8 dp from the plot's right edge (and 112 more in an indicator pane); the title at 16 sp, weight 400, in a 24 dp row, 5 dp from the legend's edge; the prices at 13 sp beside it when they fit and on a line of 18.5 dp under it when they don't; the volume as an indicator row with the three buttons; each indicator's row of 24 dp with 13 sp text in these colours and at these offsets; the row under the pointer with its bordered title box and a box of three buttons (Hide, Settings, Remove) 86 dp wide, with 18 dp icons of our own; the button's fill under the pointer and pressed; a hidden indicator's grey name with Show beside it; the loading dots for an indicator that waits for its values; the collapse button with its two states and its two names, in the price pane whenever that has the volume's row or an indicator's; "∅" for a value the bar doesn't have; the title's box and the fill behind its text under the pointer.

Not measured or not followed, with what the chart does:

- (P) An indicator that failed: the error's text after the name, 13 sp in the Down colour, as the browser version shows it.
- More, the fourth button, is left out until it has something to offer, so the buttons' box is 86 dp wide. The title has no buttons (no Flag, no More), so its box has all four corners round.
- The title is one text, "BTCUSDT · 1h · Binance", and one target for a click, not three parts with 12 px between them.
- The fade at the right of the buttons' box (a 16 px radial gradient over the values, `valuesWrapper::after`) isn't drawn.
- A click on a row doesn't select the indicator: 1b has no selection.
- Indicator panes have no collapse button, also with two indicators or more. What TradingView's looks like there wasn't seen.
- The arrow turns at once, not in 0.1 s.
- A volume hidden with its row's Hide keeps the row, greyed, with Show, as on TradingView, but only while the window is open: the state has one `settings.volume`, which the browser reads, so after a restart a volume that is off has no row. Remove takes the row away; Volume in the Indicators dialog brings it back. The row has Hide and Remove, not Settings: TradingView's volume dialog (below) needs what TradeCraft doesn't have yet.
- The fills at 50% and 80% of the pane colour are drawn with alphas chosen for Gio's blending in linear light (0.78 and 0.97 dark, 0.38 and 0.72 light), which is near what a browser shows over a line or a candle and exact over the background.
- (browser) The notes under the rows: #f7a600, 11 sp, lines 20 dp apart, wrapped at 420 dp or at the legend's width if that is less (`.legend .note` of `web/css/app.css`). TradingView has nothing like them.


### 7.2 The volume's settings

2026-12-08 (04:19–04:25 UTC), for PR 6's closing fixes. Chrome (Playwright MCP), 1280 × 800, not signed in, TradingView's chart widget with BINANCE:BTCUSDT on 1h and its volume (`https://s.tradingview.com/widgetembed/?symbol=BINANCE%3ABTCUSDT&interval=60&theme=dark&style=1&hidesidetoolbar=1&hidetoptoolbar=1`), dark only. The dialog is `[data-name="indicator-properties-dialog"]`, opened by the volume row's Settings (`[data-qa-id="legend-settings-action"]`) and closed with Cancel; the browser was closed after. Lengths are CSS px from the dialog's top left corner.

| Part | Measure | Seen |
|---|---|---|
| Dialog | 380 wide; 311 high on Inputs, 606 on Style; title "Vol"; tabs Inputs, Style, Visibility (tabs at 20, 68, 32 high); Defaults, Cancel, Ok in the foot, as an indicator's (8.3) | CSS |
| Inputs | "MA Length", a field of 70 × 28 at 263, 127 with 20; "Color based on previous close", a checkbox (18 × 18 at 20, 174, off) with its name at 46 | CSS |
| Style | "Volume" with a checkbox (on) and two colour buttons of 75 × 34, Growing rgba(38, 166, 154, 0.5) and Falling rgba(239, 83, 80, 0.5); "Volume MA" with a checkbox (off) and #2962ff; then OUTPUT VALUES (Precision Default, Labels on price scale, Values in status line) and INPUT VALUES (Inputs in status line) | CSS |

What the chart takes: nothing yet. The volume's row has Hide and Remove without Settings. The dialog needs checkboxes, which the kit doesn't have (section 15.3), a volume moving average, which the chart doesn't draw, and settings for the colours and the average, which `state.json` doesn't have: `settings.volume`, whether the volume shows, is the browser version's only one.

---

### 7.3 The legend in a small chart

Measured on the embed widget at 290 × 170 and 200 × 120, dark and light, 2026-12-14, with an MA 9, the volume and an RSI 14, then with a compare added.

| Part | Seen |
|---|---|
| Title | cut off with an ellipsis where it doesn't fit ("Bitcoin / Tethe…") |
| Prices | the open, high and low are left out: "C47,381.01 −89.02 (−0.19%)". Narrower still the change is, too, with an ellipsis for it: "C47,336.22 …" |
| Indicator rows | on the chart, 24 high each, also where they cover all of it. There is no collapse button |
| Rows that don't fit | left out, with "+2" in a row of its own after the last one that fits, in the text of an indicator's name |
| An indicator pane's row | goes past the 112 that 7.1 has it leave free at the right: "RSI 14 close 42.29" ends at 133 in a plot 227 wide |
| 200 × 120 | the first indicator's row is cut in half by the pane's lower edge |

What a click on "+2" does wasn't seen. (P) In TradeCraft it shows all the rows over the panes below, or, where those don't fit either, the ones that were left out; another click closes them.

## 8. Indicators dialog and indicator settings

### 8.1 "Indicators, metrics, and strategies" (beh: top-bar button)

| Part | Measure | Seen |
|---|---|---|
| Dialog | 840×638 at 300,131, radius 12px | CSS |
| Title | 600 20px/28px; close button 34×34 at the top right | CSS |
| Search | 800×40, radius 8px, 1px #303030 / #ebebeb; 16px/24px; placeholder "Search" | CSS |
| Left column | 200 wide. Sections PERSONAL (My scripts, Purchased), BUILT-IN (Technicals, Fundamentals), COMMUNITY (Editors' picks, Top, Trending, Marketplace). Headers 11px uppercase. Rows 40px tall, padding 0 8px, radius 8px, 28px icon then 14px label | CSS |
| Left selected | fill #303030 / #ebebeb, label 600 | CSS |
| Favourites section | not shown (not signed in) | |
| Type chips | Indicators, Strategies, Profiles, Patterns, Options (chip look in §1.5) | CSS |
| List header | "SCRIPT NAME", 11px uppercase, 0.4px letter-spacing | CSS |
| Rows | 580×32, radius 8px, padding 0 16 0 4; name 14px; "BETA" tag after some names | CSS |
| Row hover | fill #222 / #f2f2f2; a 22×22 star (radius 4px, #808080) at the row's left | CSS |

### 8.2 Indicator settings (beh: legend → Settings on Volume)

| Part | Measure |
|---|---|
| Dialog | 380×311, radius 20px, padding 20px |
| Header | title 600 20px/28px; two 34×34 icon buttons (open in panel, close) |
| Tabs | Inputs, Style, Visibility (underline tabs, §1.5) |
| Field row | label 14px with padding 8 20 8 0; number field 100×34 right-aligned |
| Checkbox row | 18px box, 8px gap, 14px label |
| Footer | "Defaults" dropdown 100×34 at the left; Cancel and Ok at the right, 12px apart |

### 8.3 Indicator settings, measured for Task 42

2026-12-08, 01:46–02:00 UTC. Chrome (Playwright MCP), 1280 × 800, pixel ratio 1, not signed in. The chart page asks for a sign-in before an indicator can be added, so this is TradingView's chart widget, which adds indicators for a guest (section 17): `https://s.tradingview.com/widgetembed/?symbol=NASDAQ%3AAAPL&interval=D&theme=dark&style=1&studies=MAExp%40tv-basicstudies%1FRSI%40tv-basicstudies`, and the same with `theme=light`. The dialog is `[data-name="indicator-properties-dialog"]`, opened by the legend row's Settings button (`[data-qa-id="legend-settings-action"]`). Lengths are CSS px from the dialog's top left corner unless said otherwise; colours are dark / light. The widget draws the dialog's card and its menus in an older look than the chart page (corners of 6 px, one shadow); the card, the title, the tabs' look and the buttons are the chart page's, sections 1.4, 1.5, 8.2 and 15.1, and aren't repeated. The EMA was put back with "Reset settings" and Ok, and the key the widget had written for the tab used last was removed from the page's storage; the browser was closed after.

| Part | Measure | Seen |
|---|---|---|
| Card | 380 wide. EMA (three inputs) 348 high on Inputs and 480 on Style; RSI (two inputs) 311 on Inputs and 630 on Style. It opens in the window's middle: EMA at 450,226, RSI at 450,245 | CSS |
| Card when a tab is shown | its top left corner stays: the EMA's is at 226 on both tabs. A card that would reach under the window moves up: the RSI's Style, 630 high, is at y 170 and ends at 800 | CSS |
| Title | the indicator's short name, as in its legend row: "EMA", "RSI" (`data-dialog-name`); 600 20px/28px at 20,20 | CSS |
| Close button | 34 × 34 at 329,17 with an 18 icon; no "open in panel" button on the widget | CSS |
| Tabs | Inputs, Style, Visibility. The row is at y 68 and 32 high: a tab's text 600 16px/24px over a padding of 8, of which the lower 4 are the line (y 96 to 100). A tab has a margin of 12 at each side, so two are 24 apart; the first starts at 20. The selected tab's line #f2f2f2 / #222222; the track under all of them 340 × 4 from x 20, radius 2, #464646 / #f2f2f2 | CSS (the track is the `::before` of the tabs' wrapper) |
| The tab that opens | the one used last: closed on Style, the dialog opens on Style. The widget keeps it in the page's storage (`properties_dialog.active_tab.study`) | beh |
| Form | from y 100, with a padding of 16 20. It is 145 high at least (`min-height` of the scrolling part), which makes the RSI's card 311. The foot follows it: a padding of 16 20 around buttons of 34, with no line over it | CSS |
| Row | 50 high: a padding of 8 over and under a control of 34. So the first control is at y 124, the next at 174 | CSS |
| Inputs: columns | a grid of two columns, 240 and 100: the labels' column takes what the controls' leaves, and the controls are in a column at the right that stays 100 wide whatever is in it. A select stretches to the column (`stretch-…`) and cuts its text off: on a Pivots dialog (02:38–02:42 UTC, the review's pass) a select whose text was made longer stayed 98 wide, the number field 100 × 34 at x 260 and the grid 240 and 100 | CSS (`grid-template-columns`) |
| Label | 400 14px, #b8b8b8 / #000000, in the middle of the row's height; 20 between it and the control at least | CSS |
| Number field | 100 × 34 at x 260, 1px #303030 / #ebebeb, radius 8; text 14px/18px, 8 from the field's left edge (a line of 1, a margin of 2, a padding of 5) | CSS |
| Number field under the pointer | line #707070 / #a8a8a8; two buttons appear in a slot of 22 × 28 that is 3 from the field's right, top and bottom: "Increase" over "Decrease", each 22 × 14 with corners of 4 and a chevron about 10 × 6 in an 18 icon, #8c8c8c / #707070. The one under the pointer: fill #303030 / #f2f2f2, chevron #b8b8b8 / #000000 | CSS |
| Number field with the keyboard | 2px #2962ff inside its box | CSS |
| Typing a number | doesn't change the chart. The value is taken when the field is left and at Enter, and the legend and the line follow then. Enter leaves the dialog open and the field with the keyboard | beh: Length 20, legend read 0.1 s and 1.3 s later |
| A number out of range | Length (1 to 10000): "0" and "-3" stay in the field at Enter and are the old value again when the field is left; "100000" becomes "10000" when it is left. An empty field is the old value again. A "." or a letter can't be typed into a whole-number field ("2.7" is "27") | beh |
| Steps | a click on Increase or Decrease, and the arrows up and down in the field, change the value by 1 and the chart at once; after a click the field has the keyboard | beh |
| Select (Source) | 100 × 34, 1px #303030 / #ebebeb, radius 8; text 14px/18px at 8 from the left; an 18 chevron that ends 4 from the right, #8c8c8c / #707070. Its options: Open, High, Low, Close, Volume, (H + L)/2, (H + L + C)/3, (O + H + L + C)/4, (H + L + C + C)/4 | CSS |
| Select's list | right under the select with no gap, their left edges in line; rows of 32 that are 6 from the card's edges, text 14px/18px 14 from the card's edge; the current option's row is the dark picked row | CSS |
| Style: columns | the labels' column is as wide as its longest cell and 20 more, and the controls follow it: a box of 18 and 8 before each label, so for the EMA's "MA" the colour is at x 99, for the RSI's "Background" at 143 | CSS |
| Style: a line's row | a checkbox (18 × 18, section 1.5) that shows the output, its name in 14px, then the colour button, then at 8 from it a button of 34 × 34 with a 28 icon for the line's kind (line, step line, histogram…) | CSS |
| Colour button of a line | 75 × 34, 1px #555555 / #dbdbdb, radius 6; the colour 24 × 24 with corners of 3 at 5,5 over a chequered square that shows through an opacity; at 37 from the left a piece of the line 30 long and as thick as the line, in the colour (four dashes of 5 with 3 between for a dashed level) | CSS (`[data-name="color-with-thickness-select"]`) |
| Colour button of a fill | 34 × 34, the same without the line (the RSI's "Background") | CSS (`[data-name="color-select"]`) |
| Colour button under the pointer, and open | line #707070 / #a8a8a8; while its popup is open #2962ff | CSS |
| Style: the rest | a level's row has a number field of 100 after its colour; then the headings "OUTPUT VALUES" and "INPUT VALUES" (11px, uppercase, #8c8c8c / #707070, in a cell of 34) over a "Precision" select and the boxes "Labels on price scale", "Values in status line" and "Inputs in status line" | CSS |
| Foot | "Defaults" 100 × 34 at 20 from the left; "Cancel" 73.9 × 34 and "Ok" 44.4 × 34 at the right, 12 apart, "Ok" ending 20 from the right; all 16 above the card's bottom. "Ok" is the filled one | CSS |
| Defaults | a list right under the button: "Reset settings" and "Save as default", rows of 32 | CSS |
| Reset settings | puts every field back to the indicator's own (Length 33 to 9) and the chart with it, and leaves the dialog open | beh |
| Live changes | a colour picked in the popup, a select's option, a committed number and "Reset settings" show on the chart and in the legend while the dialog is open | beh |
| Cancel | puts back what the indicator had when the dialog opened, also after "Reset settings" | beh |
| Ok, the close button, a click beside the dialog | close it and keep the changes | beh |
| Esc | in a field it takes the keyboard from the field, which takes its value; the next Esc closes the dialog and keeps the changes. With the colour popup open it closes the popup only | beh |
| Enter | with nothing focused does nothing; in a field see "Typing a number" | beh |
| At opening | no field has the keyboard (the dialog itself has the focus) | beh |

What the shell takes: all of the above for the parts it has, which are the browser version's fields in TradingView's form. The title is the short name. The tabs are Inputs and Style. Inputs has a row for each input and one for the timeframe, with the controls in a column of 100 at the right, so the timeframe's "Same as chart (1h)" is cut off in its select and whole in its list; under them is the browser version's sentence about higher timeframes, which is TradeCraft's own. A source's options are the browser version's names (close, open, high, low, hl2, hlc3, ohlc4, hlcc4) under "Price", and the other indicators' outputs under "Another indicator". Style has a row for each output with its name and its colour button, with a piece of the line for a line and without for a histogram. Nothing is written until the dialog closes; the chart is computed from the form meanwhile.

What differs, and why:

| Difference | Reason |
|---|---|
| No Visibility tab | TradeCraft's indicators are shown on every timeframe |
| Style has no checkbox, no button for the line's kind, no precision and no "in status line" boxes | The browser version's indicators have none of those settings; a line's thickness and style come with stage 2 |
| "Defaults" has "Reset settings" only | There is nowhere to keep a user's own defaults for an indicator yet |
| A float input steps by 0.1, or by 0.01 when its own value is under 0.1 (P) | TradingView's step is each script's; the browser version's fields have none |
| The dialog can't be dragged, and nothing under it gets the pointer | The kit's dialogs are modal and stay where they open |
| The lists of a select and of Defaults hang 4 under their button, with corners of 6, and are as wide as their widest row or the button | They are the kit's menus, which are the chart page's (1.4) |
| (P) A time input has a text field `YYYY-MM-DD HH:mm` and a "Pick on chart" button in the row under it, both wider than the column of 100: as wide as a time; a long name beside them takes two lines. How TradingView lays out its date and time fields in the column wasn't measured | TradingView's has a date field with a calendar and a time field; TradeCraft's is the browser version's |
| A number over an input's most is cut to it at Enter already, with the text left until the field is left | On TradingView only the text after leaving the field was read; when the chart follows wasn't |
| The tab used last is remembered until the app closes | It isn't in the preferences file yet |

### 8.4 Colour popup, measured for Task 42

Same pass as 8.3: the popup that a colour button of the Style tab opens. Lengths are CSS px from the popup's top left corner.

| Part | Measure | Seen |
|---|---|---|
| Place | right under its button with no gap, their left edges in line (in a window 1400 high; in one of 800 it moves up to end at the window's bottom) | CSS |
| Card | 250 wide, 436 high with all of its parts. On the widget #131313 / #ffffff with corners of 6 and one shadow; the chart page's menus are section 1.4's | CSS |
| Grid | 80 swatches (`[data-role="swatch"]`), ten in a row, eight rows: the greys, the base colours, and the base colours' shades 1, 2, 3, 4, 7 and 9 | CSS |
| Swatch | 17 × 17 with corners of 2 (a line of 1 in its own colour is part of it), 23 from one to the next across and down. The first is at 12,15; the second row at y 38; the third at 67, which is 6 more, and the rows after it 23 apart to 182 | CSS |
| White swatch | has no line on the dark card, and a line #dbdbdb on the light one | CSS |
| Current colour | a ring 2 wide, 3 outside the swatch, with outer corners of 6 (`::after` with `inset: -5px`): #dbdbdb / #000000 | CSS (`[aria-pressed="true"]`) |
| Swatch under the pointer | the same ring in #555555 / #dbdbdb | CSS |
| A click on a swatch | takes the colour, which shows on the button, the chart and the legend at once; the popup stays open | beh |
| Under the grid | a line of 1 (#464646 / #dbdbdb) 12 under the last row; a row with a "+" of 17 ("Add custom color"); "Opacity" (12px/14px, #8c8c8c) over a slider of 169 × 10 and a field "%" of 47 × 26 | CSS |
| For a line, under that | "Thickness": four choices of 57 × 32 with a line of 1, 2, 3 and 4; "Line style": three of 76 × 32, line, dashed and dotted | CSS |
| Esc | closes the popup and leaves the dialog open; the button has the keyboard again | beh |

The 80 colours, the same in both themes, as each swatch's computed `background-color`:

| Row | Colours |
|---|---|
| 1 | #ffffff #dbdbdb #b8b8b8 #9c9c9c #808080 #636363 #464646 #222222 #000000 #000000 |
| 2 | #f23645 #ff9800 #ffeb3b #4caf50 #089981 #00bcd4 #2962ff #673ab7 #9c27b0 #e91e63 |
| 3 | #fccbcd #ffe0b2 #fff9c4 #c8e6c9 #ace5dc #b2ebf2 #bbd9fb #d1c4e9 #e1bee7 #f8bbd0 |
| 4 | #faa1a4 #ffcc80 #fff59d #a5d6a7 #70ccbd #80deea #90bff9 #b39ddb #ce93d8 #f48fb1 |
| 5 | #f77c80 #ffb74d #fff176 #81c784 #42bda8 #4dd0e1 #5b9cf6 #9575cd #ba68c8 #f06292 |
| 6 | #f7525f #ffa726 #ffee58 #66bb6a #22ab94 #26c6da #3179f5 #7e57c2 #ab47bc #ec407a |
| 7 | #b22833 #f57c00 #fbc02d #388e3c #056656 #0097a7 #1848cc #512da8 #7b1fa2 #c2185b |
| 8 | #801922 #e65100 #f57f17 #1b5e20 #00332a #006064 #0c3299 #311b92 #4a148c #880e4f |

The row of greys is named White, "Gray, shade 2" to "Gray, shade 9", Black (`aria-label`); shade 9 and Black are both #000000. The plan expected 70 colours in seven rows; there are 80 in eight.

What the kit takes: the grid with these colours, sizes and rings, on the kit's menu card (1.4), 250 wide and as high as the grid with 15 under it as over it (214). Not built yet, with decision 14: the line under the grid, the custom colour, the opacity, and a line's thickness and style. They come with stage 2's drawing styles.

### 8.5 The Indicators dialog, measured for Task 41

2026-12-08, 01:41–02:05 UTC. Chrome through the Playwright tools, 1280 × 800 unless a row says otherwise, pixel ratio 1, not signed in (`<html>` had `is-not-authenticated`), `?symbol=BINANCE:BTCUSDT&interval=D`, dark and then light with `?theme=light`. The dialog is `[data-name="indicators-dialog"]`, its rows `[data-role="list-item"]`, the header's button `[data-name="open-indicators-dialog"]`. A guest's click on a row opens a sign-up card and adds nothing, so what a click does was tried on TradingView's chart widget (`s.tradingview.com/widgetembed/`), which has the same dialog without the column at the left. Nothing was changed on an account; the browser was closed after. Values are dark / light. Where this differs from 8.1, this is the later reading.

| Element | State | Property | Value | Seen |
|---|---|---|---|---|
| Header button | rest | box, content | 110.8 × 38, after the chart type's button and a 9 px separator; padding 0 10 0 5; a 28 × 28 icon at 5, 5; the word "Indicators" 4 after it, 400 14px, #b8b8b8 / #000000, 63.8 wide | CSS |
| | | tooltip | "Indicators, metrics, and strategies" with the key `/` (`data-tooltip-hotkey`) | CSS |
| | | after it | a 24 × 38 button with a chevron of 8 × 4, "Favorite indicators and indicators templates" | CSS |
| `/` on the chart | | | opens the dialog, the field with the cursor | beh |
| Card | 1280 × 800 | rectangle | 220, 81, 840 × 638: in the middle both ways | CSS |
| | 1280 × 600 / 1280 × 500 | | 220, 20, 840 × 560 / 460: 20 from the top and the bottom at least | CSS |
| | 880 × 800 / 879 × 800 | | 20, 81, 840 × 638 | CSS |
| | 820 × 800 / 769 × 800 | | 10, 81, 800 / 749 × 638: 10 from the sides at least; the column at the left still has its names | CSS |
| | 768 / 767 / 700 / 600 / 480 × 800 | | 10, 81, 748 / 747 / 680 / 580 / 460 × 638; the column at the left has only its icons (78 wide) | CSS |
| | 600 × 560 | | 10, 20, 580 × 520 | CSS |
| | resized while open | | keeps its top left corner; it is placed when it opens | beh |
| | | look | radius 12; rgba(19,19,19,0.85) with `backdrop-filter: blur(15px) saturate(0.75)` / #ffffff; the shadow of symbol search's card (3.1) | CSS |
| Title | | | "Indicators, metrics, and strategies" at 240, 101, line 28, 600 20px/28px, #b8b8b8 / #000000; the head is 68 high | CSS |
| Close button | | | 34 × 34 at 1009, 98, an 18 × 18 cross; radius 8 | CSS |
| Field | | box | 240, 149, 800 × 40, radius 8, a line of 1 px #303030 / #ebebeb, no fill; no ring while it has the cursor after a click on the header's button | CSS |
| | | magnifier | a 28 × 28 box at 249, 155, the drawing 20 × 20, #8c8c8c / #707070 | CSS |
| | | text | input at 279, 152, 758 × 34, padding 0 5 0 2, 400 16px/24px, #b8b8b8 / #000000; placeholder "Search" #8c8c8c / #707070 | CSS |
| | with text | clear | an 18 × 18 cross at 1014, 160, #8c8c8c / #707070 | CSS |
| Column at the left | | box | 220, 189, 230 × 530, padding 8 10 16 20: its entries are 200 wide from x 240. No line at its right | CSS |
| | | groups | Personal (My scripts, Purchased), Built-in (Technicals, Fundamentals), Community (Editors' picks, Top, Trending, Marketplace); 8 between groups | CSS |
| | | group title | a row of 30 with padding 7 0 7 12; 400 11px/16px, uppercase, letter-spacing 0.4px, #8c8c8c / #707070 | CSS |
| | | entry | 200 × 40, radius 8, padding 0 8; a 28 × 28 icon at 8, 6; the name at 44, 400 14px/18px, #b8b8b8 / #000000 | CSS |
| | on screen | | fill #303030 / #ebebeb, the name 600 | CSS |
| | hover | | fill #222222 / #f2f2f2 | CSS |
| | window 768 wide or less | | 78 wide, padding 20 10 8 20: entries of 48 × 40 with the icon at 10, 6 and no name; no titles; from the second group on a row of 21 with a line of 1 px in its middle before the group; 8 between groups (My scripts at y 209, Technicals at 278) | CSS |
| | field has text | | no entry is marked | beh |
| Chips | Technicals | row | 450, 189, 610 × 52, padding 16 32 8 40: Indicators, Strategies, Profiles, Patterns, Options from 490, 205, each 28 high, radius 14, a line of 1 px in its fill's colour and padding 0 11, 4 apart, 400 14px | CSS |
| | on | | fill #f2f2f2 / #222222, text #000000 / #ffffff; the same under the pointer | CSS |
| | off | | fill #222222 / #f2f2f2, text #b8b8b8 / #000000 | CSS |
| | off, hover | | fill #303030 / #ebebeb, text #ffffff / #000000 | CSS |
| | My scripts, or the field has text | | no chips | beh |
| | window 768 wide or less | | the chips start 46 right of the column, the headings 42, the rows' names 40 | CSS |
| List | | box | 450, 241, 610 × 478 (to the card's bottom), scrolls; rows are 580 wide at x 460 (margin 0 15 0 10), so they end 20 before the card's edge | CSS |
| | | heading | a row of 32 with padding 8 99 8 40: "Script name" at 490, 249, 400 11px/16px, uppercase, letter-spacing 0.4px, #8c8c8c / #707070. It scrolls with the rows. Patterns has "Chart patterns" and "Candlestick patterns" as headings between its rows | CSS |
| | | row | 580 × 32, radius 8, padding 0 16 0 4; the name at 490, 400 14px, #b8b8b8 / #000000 | CSS |
| | hover | | fill #222222 / #f2f2f2; a 22 × 22 star at the row's left (464), #808080, "Add to favorites"; a 22 × 22 "Show description" button at its right (1002), #555555 / #dbdbdb | CSS |
| | | order | by name, whatever the case of the letters | beh |
| | Technicals | counts | Indicators 127, Profiles 8, Patterns 64 (19 chart patterns, 45 candlestick patterns) | beh |
| Field has text | "ma" | list | from 450, 189 (no chips): a heading of 40 for each collection with matches ("Technicals" at 490, 205; then "Fundamentals", "Community"), rows of 32 under it | CSS |
| | | matching | names that have the text, and names whose words start with its letters ("Moving average ribbon", "Exponential moving average"); the matched letters #2962ff | CSS |
| | | order | names that start with the text first (also by their words' letters), the rest after | beh |
| | "zzzqq" | | a drawing and "No indicators matched your criteria" at 480, 508, 546 × 24, 400 16px/24px, #b8b8b8, in the middle of the right part | CSS |
| Keys | Down, Down | | the first Down marks the first row, the second the second; the marked row has the fill #132042 / #e3effd and the class `selected`; the field keeps the cursor and its text | beh |
| | Esc with text in the field | | closes the dialog at once | beh |
| A click on a row | guest, chart page | | opens "You'll need a free account"; adds nothing | beh |
| | chart widget | | adds the indicator; the dialog stays open; the row keeps the selected fill (#132042) after the pointer has left; no toast. A second click adds a second one | beh |
| My scripts | guest | | no chips; in the middle "No personal scripts, yet" 600 18px/24px at y 453, a sentence 400 16px/24px 12 under it, and a "Create script" button | CSS |

Not seen: favourites and their entry in the column (they need an account); a row of My scripts; the scrollbar's thumb; whether Enter adds the marked row (on the widget Enter on a marked "Momentum" added nothing that the legend showed, after two indicators had been added by clicks).

What the shell takes, and what it leaves: TradeCraft's built-in indicators are Technicals and its custom ones My scripts; Purchased, Fundamentals, the community's entries and the chips Strategies and Options have nothing in TradeCraft and aren't there. Profiles has the three volume profiles and Patterns the candlestick patterns. The title and the tooltip say "Indicators". No favourites, no description button and no drawing over "No indicators matched your criteria". In a list with a text in the field every heading is a row of 32 with 8 over the first, where TradingView's are 40. Letters matched by the words' first letters aren't coloured. A text is looked for in the names, as TradingView's is ("vol" lists Volume, Net volume, Relative volatility index, Volatility stop and nothing without "vol" in its name; tried 2026-12-08 as a guest), and in TradeCraft's ids, but not in its groups. While TradeCraft has no list of indicators yet the right part is empty, and says "The list of indicators couldn't be read." when asking for it failed. The list's scrollbar is at the rows' right edge. Enter adds the marked row. The toast "Added <name>" is the browser version's.

---

## 9. Bottom bar

| Part | Measure | Seen |
|---|---|---|
| Bar | y 861, 1034×39 incl. 1px top border (#ebebeb light, #222222 dark, px); content 38px | CSS |
| Range buttons | 1D, 5D, 1M, 3M, 6M, YTD, 1Y, 5Y, All; 28–40 wide × 38, padding 0 6px, 14px; tooltips "1 day in 1 minute intervals" etc. | CSS |
| Range → interval | 1D → 1m, 5D → 5m, 1M → 30m, 3M → 1h, 6M → 2h, YTD → 1D, 1Y → 1D, 5Y → 1W, All → 1M | beh |
| Separator | 1×22 at y 870 | CSS |
| Go to | 38×38 calendar icon, tooltip "Go to" | CSS |
| Clock | "16:33:08 UTC", 14px/18px, 104 wide, tooltip "Timezone" | CSS |
| ADJ | "Adjust data for dividends" toggle | CSS |
| %, log, auto | not in the bottom bar. Two 20×22 buttons "A" (Auto) and "L" (Logarithmic) sit at the bottom of the price scale (x 1038 and 1062, y 807): radius 4px, 1px border, on = filled #f2f2f2 text #000 (dark) / #222 text #fff (light), off = border #464646 (dark) / #ebebeb (light). No percent button was shown. Section 9.3 has them in full. | CSS |
| Bottom panel tabs | none on this layout (bottom area 0 px tall) | CSS |

Go-to dialog (beh): 302×565, radius 20px; title "Go to" 600 20px; tabs Date / Custom range; date field 150×34 + time field 64 wide (disabled, #f2f2f2); month header with prev/next 34×34 buttons radius 8px; weekday labels 14px #707070; day cells 34×34 radius 8px, today filled #222 with #fff text (light); future days #b8b8b8; footer Cancel and Go to.

### 9.1 The range tabs and the clock, measured for PR 7 (2026-12-08, 1280 × 800, CSS unless marked)

The bar is `.chart-toolbar.chart-controls-bar`, 56, 761, 874 × 39 beside the open side panel. Values are dark / light. The section above was read at 1440 × 900 on AAPL; where the two differ, this one is the later.

| Element | State | Property | Value | Seen |
|---|---|---|---|---|
| Bar | | fill, line | `background` #000000 / #ffffff; `border-top: 1px solid` #222222 / #ebebeb, the page colour; content 38 high | CSS |
| Tabs' group | `[data-name="date-ranges-tabs"]` | place | 64, 762, 286.9 × 38: `margin-left: 8px`, so the first tab starts 8 after the bar's left edge; the tabs touch | CSS |
| A tab | `[data-name="date-range-tab-1D"]` and `-5D`, `-1M`, `-3M`, `-6M`, `-YTD`, `-12M`, `-60M`, `-ALL` | box | its text and `padding: 0 6px`, 38 high: 30.7, 30.7, 32.8, 32.8, 32.8, 39.8, 29.7, 29.7 and 28.1 wide with TradingView's font | CSS |
| | rest | text | 400 14px, #b8b8b8 / #000000, tabular figures; no fill | CSS |
| | under the pointer | fill | `::before` inset 2, radius 6: #222222 / #f2f2f2. `transition: background-color 0.06s` | CSS, beh |
| | pressed | fill | as under the pointer | beh |
| | marked: the one last clicked (class `isActive`) | fill | #303030 / #ebebeb; under the pointer #464646 / #dbdbdb. The text keeps its colour and weight | CSS, beh |
| | the mark goes | | when the chart is dragged, zoomed, put on another interval or another symbol. A click on the marked tab keeps it | beh |
| | tooltip | text | `1 day in 1 minute intervals`, `5 days in 5 minutes intervals`, `1 month in 30 minutes intervals`, `3 months in 1 hour intervals`, `6 months in 2 hours intervals`, `Year to day in 1 day intervals`, `1 year in 1 day intervals`, `5 years in 1 week intervals`, `All data in 1 month intervals` (also the `aria-label`) | CSS |
| | | place | over the tab, 24 high, its bottom 4 above the bar's content (y 734 to 758), centred on the tab; 10 from the window's left edge at the least (1D's is at 10) | beh |
| Separator | `hr` after the tabs | | `margin: 8px 4px`, `border-left: 1px solid` #303030 / #ebebeb, 22 high: at 354.9, 770 | CSS |
| Go to | `[data-name="go-to-date"]` | box | 38 × 38 at 359.9, 762, a 28 icon in its middle; tooltip `Go to` (Task 47) | CSS |
| Clock | `[data-name="time-zone-menu"]` | box | its text and `padding: 0 6px`, 38 high, ending 4 before the bar's right edge: 821.8, 762, 104.2 × 38 for `04:07:07 UTC`, 142.8 wide for `09:43:34 UTC+5:30` | CSS |
| | | text | `HH:MM:SS` and the zone, always with seconds: `UTC`, or `UTC+5:30` for a zone picked in the menu. 400 14px/18px, #b8b8b8 / #000000, tabular figures | CSS |
| | under the pointer, pressed | fill | `::before` inset 2, radius 6: #222222 / #f2f2f2 | CSS, beh |
| | menu open (class `isOpened`) | fill | `::before` inset 0, no radius: the whole 104 × 38, #222222 / #f2f2f2 | CSS |
| | tooltip | | `Timezone`, 77 × 24 at 835, 734: over the clock, centred | beh |
| Nothing else | | | BTCUSDT has no `ADJ` toggle, and no percent, log or auto toggle is in the bar (section 9) | CSS |

**What a tab shows** (beh, at 04:07 UTC on Tuesday 8 December 2026, chart in UTC; `getVisibleBarsRange` is the first and the last bar in view):

| Tab | Interval | BTCUSDT: first bar in view | AAPL, market closed: first bar in view |
|---|---|---|---|
| 1D | 1m | 8 Dec 00:00: today from midnight | 7 Dec 14:30: the whole of the last trading day |
| 5D | 5m | 4 Dec 00:00: five days with today | 1 Dec 14:30: five trading days |
| 1M | 30m | 8 Nov 00:00 | 9 Nov 14:30 (the 8th was a Sunday) |
| 3M | 1h | 3 Oct 11:00: 1,587 bars, all that fit at the least bar spacing | |
| 6M | 2h | 29 Jul 18:00: 1,587 bars again | |
| YTD | 1D | 1 Jan | |
| 1Y | 1D | 8 Dec 2025 | 8 Dec 2025 |
| 5Y | 1W | 6 Dec 2021: the week that 8 Dec 2021 is in | |
| All | 1M | Aug 2017, its first bar | |

- A range starts at midnight of its first day and runs to the last bar. The last bar is always in view, with **10 bars** of empty space after it: `getVisibleRange().to` is 10 bars after the last bar on every tab (04:17 for a last 1m bar of 04:07, 18 Dec for a last daily bar of 8 Dec).
- The bar spacing is the plot's width divided by the range's bars and those 10: 1Y on AAPL, 247 bars, is 3.103 of a plot 798 wide. It is 0.5 at the least, so 3M and 6M show their latest 1,587 bars and not the whole range.
- **A range the data can't fill.** A tab for more history than the symbol has isn't shown: WIFUSDT, with bars from March 2024, has no 5Y tab. Its 1Y tab, clicked nine months after an earlier first bar, showed the bars from the first one, fitted to the plot as any range, with no message. All on WIFUSDT switched to 1W, not 1M: its interval goes by how much history there is. The table below has the rule.
- A click on a tab whose interval the chart has already (YTD after 1Y) changes the range and loads nothing new.
- After another symbol is chosen no tab is marked and the bar spacing stays.

**Tabs by the symbol's history** (beh, 04:54–05:00 UTC the same day, read by the task's reviewer at 1200 × 677; the first bar is the first in view after a click on All):

| Symbol | First bar | Tabs shown | All goes to |
|---|---|---|---|
| CBOE:VXN2027 | 29 Oct 2026 | 1D 5D 1M All | 1h |
| BINANCE:BTCUSDH2027 | 9 Oct 2026 | 1D 5D 1M All | 1h |
| CBOE:VXM2027 | 22 Sep 2026 (77 days) | 1D 5D 1M All | 1h |
| CME:MBTF2027 | 9 Sep 2026 (90 days) | 1D 5D 1M 3M All | 2h |
| CBOE:VXK2027, VXJ2027, VXH2027 | 27 Aug, 28 Jul, 29 Jun 2026 | 1D 5D 1M 3M All | 2h |
| CBOE:VXG2027, VXF2027 | 26 May, 20 Apr 2026 | 1D 5D 1M 3M 6M All | 1D |
| BINANCE:INITUSDT, TRUMPUSDT, PENGUUSDT, WIFUSDT; CME:MBTZ2026 | Apr 2025 back to Mar 2024 | all but 5Y | 1W |
| BINANCE:BTCUSDT, NASDAQ:AAPL | 2017, 1980 | all nine | 1M |

- A tab shows when the history reaches back to its range's start, and All always. YTD goes by 1 January. The edge isn't exact to the day: MBTF2027's first bar is a day after 3M's start and has 3M; VXM2027's is two weeks after and hasn't. No symbol younger than a month was found, so 1D, 5D and 1M weren't seen hidden.
- All goes to the interval of the first of 3M, 6M, 1Y and 5Y that the history doesn't reach: the shortest range that covers all of it. Past five years it is 1M.
- All's tooltip says the interval: `All data in 1 week intervals` on WIFUSDT, `All data in 1 hour intervals` on VXN2027 (05:02 UTC).

**A pick in the clock's menu and the chart** (beh, 05:01 UTC, BTCUSDT): with 1M marked, picking Kolkata left the tab marked, the same first and last bar in view and the same bar spacing (0.5435). After a drag, a zoom and auto scale turned off, picking UTC left the bars in view, the spacing (0.5978), auto off and the price range as they were. Only the axis's labels and the clock change.

**The clock's menu** (`.context-menu` over the clock, CSS and beh):

| Element | Property | Value |
|---|---|---|
| Card | place | left edge in line with the clock's; from the window's top to the bar's content, 812.8, 0, 264.2 × 762 at 1280 × 800, and scrolled inside. TradingView's glass card: #131313 at 75% over a blur / #ffffff, radius 6 |
| Rows | | 99: `UTC`, `Exchange`, then 97 cities from `(UTC-10) Honolulu` to `(UTC+13:45) Chatham Islands`, each with its offset now in brackets |
| A row | box | 32 high, as wide as the card, 400 14px, #b8b8b8 / #000000. Under the pointer: the whole row #222222 / #f2f2f2, square, text #c9c9c9 / #000000 |
| | tick | the current zone's row has a tick in a 28 box that starts 8 from the card's left edge (the tick itself is 16 × 12); every label starts 42 from that edge and has 20 at its right |
| A pick | | closes the menu, the clock says the zone (`09:43:34 UTC+5:30` for Kolkata) and the time axis moves to it. Opened again, the menu isn't scrolled to the ticked row |

**A narrow bar** (beh, the viewport from 240 to 900 wide). The tabs, the separator and Go to are shown while the bar is 456 wide or more, and at 452 or less they are one button, `[data-name="date-ranges-menu"]`: `Date Range` and a chevron of 8 × 4 in a box of 24, `padding: 0 6px`, 110.9 × 38 at the tabs' place. Tabs and clock together are 450 wide, so about 4 are left between them at the least. The button's menu is over it, 2 above the bar (68, 415, 229.3 × 345): a row of 32 for each range with the tooltip's words, a line, and `Go to…`. The clock stays at every width.

**What TradeCraft's bar takes from this, and what still differs.**

| Part | TradeCraft | Reason |
|---|---|---|
| Sizes, colours, tooltips, the mark and when it goes, a range's start, the menu button of a narrow bar, a zone pick leaving the chart where it is | as measured | |
| Tabs by the history, and All's interval and tooltip | TradingView's rule, with a week's give at a range's start, less what a weekly or monthly first bar may have opened before the first trade. The first bar is learned: a load whose source ran out of bars has it (`series.Chart.Reached`), and otherwise one request for 288 weekly bars tells it to the week. Until then all nine tabs show and All is on 1M | the data sources have no list of where each history starts |
| A symbol whose source doesn't say that it ran out | all nine tabs always, All on 1M | Coinbase sends 1,500 daily bars at most and Kraken 720, whatever the symbol's age; Deriv, OANDA, the keyed stock and futures feeds, spreads and imported files don't say either |
| The mark and the window's size | the mark goes when the chart gets another size | the range no longer fills the plot; TradingView wasn't tried |
| The narrow bar's menu | the marked range's row is the picked one | TradingView's menu wasn't checked for a mark |
| A day | of the chart's time zone, UTC or local, not of the exchange's | TradeCraft has no exchange time zones or sessions |
| The local time zone | the zone the system had when the app started. A change to or from daylight saving time moves the clock and the chart's bars together, in the frame after it; a zone changed in the system's settings is seen after a restart | Go reads the system's zone once |
| The price scale after a tab | auto scale comes back on when the tab changes the interval; TradingView keeps a scale set by hand | every load shows a new series, which 1a starts with auto scale on |
| The clock's seconds | only while the chart is live | no frames in an idle window (decision 12) |
| The clock's menu | two rows, `UTC` and `(UTC+5:30) Local time` with the local offset; the kit's menu, whose rows are 6 inside the card with corners of 6 | the time axis has those two zones; the kit has TradingView's newer menu for every menu |
| Separator and Go to | as measured (9.2); the tabs give way to the menu button when they, the line and Go to have less than 4 beside the clock | |
| Tab and clock widths | Inter's, a few px from TradingView's | Inter is the font |

### 9.2 Go to, measured for PR 7 (2026-12-08, 07:11–07:53 UTC, 1280 × 800, CSS unless marked)

Chrome through the Playwright tools, not signed in, BTCUSDT on 1D and 1h and AAPL on 1D, the chart in UTC, dark and then light after the main menu's "Dark theme" row. Values are dark / light. Where it differs from the line "Go-to dialog" in section 9, this is the later. The page was left dark, on BTCUSDT, 1D; the session's `goToDateTabLastPickedDate` and the key `tradingview.GoToDialog.activeTab` that the dialog had written were removed. A sign-up card that the page puts over a visitor's chart after some minutes was taken out of the page's tree to go on.

**The bar's button** (`[data-name="go-to-date"]`).

| Element | Property | Value | Seen |
|---|---|---|---|
| Line before it | `hr` | `margin: 8px 4px`, 1 wide, 22 high, #303030 / #ebebeb: 4 after the last tab | CSS |
| Button | box | 38 × 38 at 359.9, 762: 4 after the line; an icon of 28 in its middle, #b8b8b8 / #000000 | CSS |
| | under the pointer, pressed | `::before` inset 2, radius 6, #222222 / #f2f2f2. It has no look of its own while the dialog is open | CSS, beh |
| | tooltip | `Go to` and the keys `⌥` `G`, 129 × 24 at 314, 734: over the button, centred | beh |
| | ⌥G | opens the dialog; with the dialog open it stays open | beh |
| Narrow bar | | the button goes with the tabs (section 9.1); the Date Range menu ends with a line and `Go to…` | beh |

**The card** (`[data-name="go-to-date-dialog"]`).

| Element | Property | Value | Seen |
|---|---|---|---|
| Card | size | 302 × 565 on the Date tab, 302 × 615 on Custom range; its top stays where it was | CSS |
| | place | 494, 126 at 1280 × 800, 574, 176 at 1440 × 900, 354, 76 at 1000 × 700: 5 right of and 8.5 below the window's middle at every size | CSS |
| | look | TradingView's dialog card: #131313 at 85% over a blur / #ffffff, radius 20, the dialogs' shadow. The window isn't dimmed | CSS |
| | beside it | nothing covers the window: a press beside the card closes it and reaches what is there (a drag moved the chart) | beh |
| Head | | 68 high: `Go to` 600 20px/28px from 20, 20; the close button 34 × 34, 17 from the top and the right | CSS |
| Tabs | `#go-to-date-tabs` | 32 high under the head, from 20: `Date` and `Custom range`, 600 16px/24px, 24 apart, a line of 4 under the selected one, #f2f2f2 / #222222 | CSS |
| Date field | box | 150 × 34, 17 under the tabs, radius 8, `1px solid` #303030 / #ebebeb; with the keyboard a ring of 2, #2962ff | CSS |
| | text | 400 14px, tabular figures, 8 from the edge, #b8b8b8 / #000000; placeholder `YYYY-MM-DD` | CSS |
| | icon | a calendar in a box of 28, 3 inside the right edge, #8c8c8c / #707070 | CSS |
| Time field | box | 100 × 34, 12 after the date field, with a clock of the same kind | CSS |
| | bars of a day or longer | disabled: `00:00`, fill #222222 / #f2f2f2, text #555555 / #707070 | CSS |
| | shorter bars | a field; with the keyboard its text is selected and a list of the 96 quarter hours opens under it (100 × 231, rows of 32, the nearest one marked #f2f2f2). Down and Up move the mark, Enter takes it and closes the list; the next Enter goes | beh |
| Range's second row | | the same two fields, 16 under the first | CSS |
| Calendar | place | 262 wide, 17 under the fields; 25 between its grid and the foot | CSS |
| Foot | | 66 high: `Cancel` (outlined) and `Go to` (the main button), 34 high, 12 apart, 16 from the bottom, ending 20 from the right edge | CSS |
| | `Go to`, nowhere to go | #303030 / #ebebeb with text #555555 / #b8b8b8, and it does nothing | CSS, beh |

**The calendar.**

| Element | Property | Value | Seen |
|---|---|---|---|
| Head | steps | two buttons of 34 × 34, radius 8, 3 from the calendar's sides, a chevron in each (#b8b8b8 / #000000). Under the pointer #222222 / #f2f2f2 with the chevron #ffffff / #000000. A step to a page with nothing to pick is disabled: #555555 / #b8b8b8 | CSS |
| | middle | a button with `December 2026`, 400 16px/24px, as wide as its text and 12 at each side, in the head's middle; under the pointer as the steps | CSS |
| | | it shows the year's months (`2026`), then twenty years (`2020 - 2039`), then the days again | beh |
| Bar | | 262 × 22, 12 under the head, radius 6, #222222 / #f9f9f9 | CSS |
| | days | `Mo Tu We Th Fr Sa Su`, 400 14px/18px, #8c8c8c / #707070, set out with equal room around each (`space-around`). The week starts on Monday | CSS |
| | months, years | the word `Months` or `Years` in its middle | CSS |
| Days | grid | 12 under the bar: cells of 34 × 34, radius 8, 4 apart; 226 high, six rows, whatever the month has. The days of other months aren't shown | CSS |
| | a day | its number, 400 16px/24px, #b8b8b8 / #000000 | CSS |
| | under the pointer | #222222 / #f2f2f2, number #ffffff / #000000 | CSS |
| | picked | #f2f2f2 / #222222, number #000000 / #ffffff; the same under the pointer | CSS |
| | today | a line under the number, 20 × 2, radius 1, 7 from the cell's left and 27 from its top, in the number's colour | CSS |
| | after today | #555555 / #b8b8b8, can't be picked | CSS, beh |
| | a range | its two ends as a picked day, the days between #222222 / #f2f2f2 with #ffffff / #000000 | CSS |
| | keyboard's ring | 2 wide, #2962ff, 2 outside the cell with corners of 12; not shown for a click | CSS |
| Months | grid | three in a row, 3 apart, rows 64 apart, 34 high: `Jan` to `Dec`. The picked day's month #222222 / #f2f2f2 | CSS |
| Years | grid | four in a row, 3 apart, rows 48 apart: twenty years from one that 20 divides. A year after this one is disabled | CSS |

**What it does** (beh).

- It opens with the keyboard in the date field, the caret after the text. The first time it has today and `00:00`; after that the date and time it went to last (kept in the tab's session storage, so until the tab closes), not what was typed and cancelled. It opens on the tab it had last (kept in local storage).
- The date field takes digits and writes them as `YYYY-MM-DD`: a dash follows the fourth and the sixth digit as they are typed (`2025` is `2025-`), eight digits at most; Backspace takes the dash alone. A complete date moves the calendar to its month and picks its day. `2025-02-30` becomes `2025-03-02`; `2025-13-45` and `0000-00-00` are no dates. Any year is taken (1800 was).
- A text that is no date changes nothing: when the field is left its date is back, and Enter goes to the date the dialog had.
- The time field writes digits as `HH:mm`, the colon before the third. Left with `7` it has `07:00`.
- A click on a day picks it, writes it into the field and goes nowhere. A click on a year shows its months, on a month its days; neither picks.
- Tab goes: close, the tabs (one stop), the date, the time when it is a field, the step back, the middle button, the step on, the grid (one stop), Cancel, Go to. In the grid the arrows move a ring by a day and by a week, into the next month too and not onto a day that can't be picked; Home goes to the month's first day; Space picks. In the months and years the arrows move by one and by a row, and Space opens.
- Enter is Go to wherever the keyboard is, on Cancel too. Esc closes; so does Cancel. A click on the bar's button while the dialog is open closes it at the press and opens it at the click.
- Go to closes the dialog and puts the date's bar in the plot's middle with the bar spacing as it was: of 133 bars in view it is the 67th, of 134 the 68th.
- The fields are read in the chart's time zone: `14:30` with the chart in UTC went to the bar of 14:00 UTC, in a browser whose own zone is five and a half hours ahead.
- A time inside a bar goes to that bar. A day without a bar (a Saturday on AAPL) goes to the next bar, the Monday's. A day after the last bar, such as today before the market opens, goes to the last bar.
- A date before the bars on screen loads older bars and goes there (seen within 0.8 s). A date before the first bar there is, or before what a visitor's plan has of an interval (1h starts on 1 January 2026), goes to the first bar, in the plot's middle with nothing left of it, and says nothing.
- A date after today can be typed and can't be gone to: the main button is off.
- Custom range: it opens with the range the chart shows. The calendar picks the first day and then, with the keyboard in the second date field, the last; while it picks the last, the days before the first can't be picked, and while it picks the first, those after the last. A range that ends before it starts turns the main button off. Go to shows the bars from the first at or after the start to the first at or after the end, filling the plot, with no room after them.
- A marked range tab loses its mark (09:43 UTC the same day: `1Y` marked, Go to 2026-06-01, a day inside the range; no tab was marked after). The bar spacing stayed at the range's 2.096.
- The load of older bars keeps the view: zoomed to a spacing of 2.305, Go to 2019-03-05, years before the bars on screen, left the spacing at 2.305 with that day in the middle, and auto scale as it was.
- End in the grid does nothing when the month's last day can't be picked (the ring on 1 December, the 9th to the 31st after today); Home went from the 8th to the 1st.
- Not tried: the dialog on a chart type without time bars (Renko and the like), and Go to while the chart is loading.

**What TradeCraft's Go to takes from this, and what still differs.**

| Part | TradeCraft | Reason |
|---|---|---|
| The button, the line, ⌥G, the tooltip, the menu's row, the card's sizes, the tabs, the fields' masks, the calendar with its months and years, its keyboard, Enter, Esc, the press beside the card, where a date goes, the zone, the range, a marked tab losing its mark, the zoom and the price scale kept through a load of older bars | as measured | |
| The card's place | the window's middle | TradingView's 5 and 8.5 off the middle looks like its layout's doing, not a choice |
| The time field's list of quarter hours | none: the time is typed | the kit has no field with a list; one use doesn't pay for it yet |
| A day counted on from a short month | 2025-02-30 is 2 March, as measured; a fourth digit typed in the middle of the text is put in its place and the dashes set again | TradingView leaves such a text as typed |
| Tabular figures in the fields | Inter's own digits | the kit's field has one way to draw text |
| The date kept | while the app runs; the tab last used too | TradingView keeps the date for the browser tab's session and the dialog's tab for good; TradeCraft's state has no key for either |
| Tab | isn't kept inside the dialog | as the chart's Settings (23.9): a card that isn't modal |
| Older bars | as many as reach the date on this interval and 300 more, `series.MaxBars` (50,000) at most; none when the source has said the bars are all it has, or brought fewer than were asked for | TradeCraft loads a count of bars, not a range of time |
| Go to while the chart is loading | waits for the bars and goes then; over a chart that failed to load the main button is off | not tried on TradingView |
| Renko, line break, Kagi, point & figure | the first brick at or after the date; the first one for a date before the data and the last for one after | not tried on TradingView |
| Older bars on Heikin Ashi, Renko and the other types made again from all bars | the view is kept as on the other types, and the date shows once the new bars are made | |
| The icons | TradeCraft's calendar, clock and chevrons | its own icons |

---

### 9.3 Scale toggles, measured for PR 7 (2026-12-08, 08:32–09:10 UTC, 1280 × 800, CSS unless marked)

Not signed in, BINANCE:BTCUSDT on 1D, dark; the light values are the stylesheet's rules for `.chart-widget__bottom--themed-light`, read with the widget's class switched and put back. The scale's state was read from `TradingViewApi.activeChart().getPanes()[i].getMainSourcePriceScale()` (`getMode`: 0 prices, 1 log, 2 percent; `isAutoScale`, `isInverted`, `getVisiblePriceRange`) and from the buttons' `activated` class.

**The bottom bar has no `%`, `log` or `auto`.** Its buttons at 1280 × 800 are the range tabs, Go to and the clock, on BTCUSDT and on NASDAQ:AAPL. AAPL had no `ADJ` button either for a visitor (section 9 saw one at 1440 × 900 on a signed-in account). The scale's two buttons are on the price axis: `A` and `L`. There is no button for percent and none for the inverted scale.

| Element | State | Property | Value (dark / light) | Seen |
|---|---|---|---|---|
| Strip | `.price-axis__modeButtons`, one in every pane's `.price-axis` | place | at the foot of the pane's part of the axis: `position: absolute; bottom: 0; margin-inline: 1px; width: calc(100% - 2px)`, 30 high, `z-index: 3` over the axis' labels. In an axis 80 wide of a pane 691 high: 851, 703, 78 × 30 | CSS |
| | | fill | inline `background`: the chart's background, #000000 / #ffffff | CSS |
| | shown | | only while the pointer is on that pane's part of the price axis, the strip included (the class `price-axis__modeButtons_hidden`, `visibility: hidden`, comes off). Hidden with the pointer on the plot, on the time axis and in the corner under the price axis. Seen shown in an axis from 691 down to 103 high; a lower one wasn't tried | beh |
| Buttons | `button[aria-label="Toggle auto scale"]` `A`, `button[aria-label="Toggle log scale"]` `L` | box | 20 × 22 each: `width: 20px; padding: 1px 0; border: 1px solid; border-radius: 4px`. Two halves of the strip, `padding: 4px`, the first `justify-content: flex-end; padding-inline-end: 2px`, the second `flex-start; padding-inline-start: 2px`: the buttons are 4 apart about the axis' middle, 4 over the pane's lower edge. A at 868, 707 and L at 892, 707 | CSS |
| | | text | 400 14px/18px, tabular figures, centred; `cursor: default` | CSS |
| | off | colours | text #dbdbdb / #000000, line #464646 / #ebebeb, no fill | CSS |
| | off, under the pointer | fill | #222222 / #f2f2f2 | CSS, beh |
| | off, pressed | fill | #303030 / #ebebeb (`:active`) | CSS |
| | on (class `priceScaleModeButton_activated`) | colours | fill and line #f2f2f2 / #222222, text #000000 / #ffffff | CSS |
| | on, under the pointer | fill and line | #dbdbdb / #464646; pressed the same (the `:hover` rule comes after `:active`) | CSS, beh |
| Tooltips | `data-tooltip` | text | `Auto (fits data to screen)` and `Logarithmic`. No keys in either | CSS |
| | | place | the common tooltip, 24 high, over the button with its lower edge 4 above it, centred on it: 169 wide at 793, 679 for A, 89 wide at 857, 679 for L | beh |

**What they do** (beh):

| Action | Result |
|---|---|
| Click on `A` | auto scale off: the range on screen stays (36,282..93,084 before and after). Again: on. Each click toggles |
| Drag of the price axis | auto scale off, `A` drawn off. A double click on the axis turns it on again |
| Click on `L`, or ⌥L | log on or off. **Auto scale stays as it is.** With auto off the range's two ends stay where they are on screen: 34,186..95,266 became 36,053..98,600 in log, which is the inner range (without the 10% and 8% margins) converted end by end, as Lightweight Charts' `PriceScale.setMode` does; back in prices it was 34,186..95,266 again |
| ⌥P | percent on or off. On turns **auto scale on**. Off leaves it on. `L` and `A` are the only buttons in percent too |
| ⌥L in percent, ⌥P in log | the one replaces the other (mode 1 and 2). ⌥P again after that goes to prices, not back to log |
| Drag of the price axis in percent, double click there | nothing: the range stays and auto stays on |
| Click on `A` in percent | `A` is drawn off and `isAutoScale` is false; the axis still shows percent and still can't be dragged. The range is then fixed: a pan moves it only by the new base, and a drag of the plot up 100 scrolled it (35,975..92,297 to 27,813..84,135; the task's reviewer, 09:45–09:50 UTC). A second click: auto on **and the scale back in prices** (mode 0) |
| ⌥L from percent with `A` off | log with auto off, on the range that fits |
| ⌥I | the main scale upside down or back. No button shows it |
| ⌥A | Add alert (the shortcuts list). Nothing for a visitor; auto scale has no key |
| ⌥L, ⌥P, ⌥I with an RSI pane, also after a click in that pane | the price pane's scale only. The RSI pane's stays in mode 0 |
| A press on the strip between `A` and `L` (890, 487 with an RSI pane), dragged up 100 | the axis': auto off and the scale stretched, 36,278..93,089 to 49,739..79,078. The buttons stay shown (the reviewer) |
| The plot dragged, the pointer brought over the axis | the buttons show (the reviewer) |
| ⌥R with the RSI pane's `A` off, and with the price pane's | both on again (the reviewer) |
| Right click on the price axis | the scale's menu, 270 × 480 at the pointer, rows 32 high: ✓ Auto (fits data to screen) · Lock price to bar ratio · Scale price chart only · Invert scale ⌥I — ✓ Regular · Percent ⌥P · Indexed to 100 · Logarithmic ⌥L — Move scale to left — Labels › · Lines › · ✓ Plus button — More settings… It is where percent, indexed and the inverted scale are reached with the mouse (the reviewer) |
| The RSI pane's own `A` and `L` | its own scale: `L` put it in log (4.03..95.09 became 9.31..110.16) and left the price pane alone; `A` fixed its range; a drag of its part of the axis turned its auto off and a double click on again |

Two clicks within about 300 ms on a button gave results that didn't repeat; they were read again with 900 ms between clicks, which is what the table has.

**What TradeCraft takes from this, and what still differs.**

| Part | TradeCraft | Reason |
|---|---|---|
| Where the switches are | `A` and `L` at the foot of each pane's part of the price axis while the pointer is on it; nothing in the bottom bar. The plan had `%`, `log` and `auto` at the bar's right | tradingview.com has them there |
| Sizes, colours, tooltips, when they show, also during a drag of the plot | as measured | |
| `L`, ⌥L, ⌥P, auto scale across them, `A` in percent | as measured: `Chart.SetMode` keeps auto scale and a range set by hand between prices and log, and turns auto on for percent. Stage 1a turned auto on at every change of mode | |
| Indicator panes | their own `A` and `L`, for their own scale. `A` off keeps the range on screen; the pane's part of the axis can't be dragged | Stage 2 (decision 16) |
| Touch | the buttons need a pointer that hovers, and percent and the inverted scale need ⌥ keys | for stage 1c's page on a touch screen: nothing shows them there yet |
| Saved | the price pane's log as `log`, percent as `scale: "percent"`, the inverted scale as `inverted: true`; auto scale and an indicator pane's scale are not | The state has a pane per chart, not per indicator pane; tradingview.com keeps a layout's scales in its account |
| A pane too low for the strip | no buttons in a pane under 30 high | not seen on tradingview.com, whose lowest pane tried was 103 |
| A press on the strip | on a button it is the button's and never the axis', so two quick clicks are two clicks (tradingview.com's quick clicks didn't repeat); beside the buttons it is the axis', as measured, in the price pane only: in an indicator pane it does nothing | an indicator pane's part of the axis can't be dragged yet (the row Indicator panes) |
| The strip's fill | as wide as the axis, not 1 inside it at each side | nothing shows there |
| Percent, Indexed to 100 and Invert scale by mouse; the rest of the price scale's right-click menu | not built: ⌥P and ⌥I until then, and indexed not at all | Stage 2, with the price-scale menu (decision 11) |
| Settings › Scales and lines › Scale modes (A and L) | not built: the buttons show on the pointer, tradingview.com's default | the Settings dialog has no Scales and lines section (section 23.9); the row wasn't opened in this pass |
| ⌥R | every pane's auto scale on again, as on tradingview.com | |
| A new symbol or interval | every pane's auto scale on again | every load shows a new series, which 1a starts with auto scale on (section 9.1) |
| `ADJ` | built in stage 4's PR 12, section 40.2 | at the bar's right end, after the clock |
| Letter widths | Inter's | Inter is the font |

## 10. Right-click menus

All use the menu surface of §1.4. Rows 32px tall (plain text menus and selects in the app have 32 dp rows after these; the chart-type menu's rows with icons are 40px, §5), full menu width (no side inset, radius 0), hover fill #222 / #f2f2f2 with text #c9c9c9 (dark). A 28px check/icon column starts at x+8 and the label at x+40. Shortcut hints 12px, #636363 / #9c9c9c, right-aligned. Separators 1px #303030 / #ebebeb with 6px margin above and below.

| Menu | Rows in order (separators as "—") | Width |
|---|---|---|
| Chart pane | Copy price 184.88 · Paste (⌘ V) — Add alert on AAPL at 184.88… (⌥ A) · Buy 1 AAPL @ 184.88 limit (⌥ ⇧ B) · Sell 1 AAPL @ 184.88 stop · Add order on AAPL at 184.88… (⇧ T) — Lock vertical cursor line by time — Table view · Object tree — Remove 1 indicator — Settings… | 355 (30.12; 296 was out of date) |
| Price scale | ✓ Auto (fits data to screen) · Lock price to bar ratio (value "3.3368" as hint) · Scale price chart only · Invert scale (⌥ I) — ✓ Regular · Percent (⌥ P) · Indexed to 100 · Logarithmic (⌥ L) — Move scale to left — Labels › · Lines › · ✓ Plus button — More settings… (gear icon) | 278 (30.12; 255 was out of date) |
| Time scale | Time zone › · Session breaks — More settings… | 160.7 (30.12) |

---

## 11. Left drawing toolbar (brief; full spec in `tradingview-drawing-tools.md`)

Sections 24 and 25 have the full measurements of 2026-12-08.

| Part | Measure |
|---|---|
| Column | x 0, y 42, 52 wide, pane colour; 4px gap to the chart |
| Buttons | 52×38 hit area, 28px icon; group buttons have an 11×34 flyout arrow strip at x 41, radius 4 0 0 4, whose chevron is 4×7 and animates `transform 0.5s cubic-bezier(0.175,0.885,0.32,1.275)` |
| Flyout | opens at x 53 next to the button, menu surface (§1.4); 283 wide for Trend tools, and each flyout has its own width (24.4); section headers 11px uppercase 0.4px; shortcut hints 12px/16px #707070 (light) |
| Tooltip | same tooltip as §1.4, shown to the right of the button |

---

## 12. Keyboard shortcuts

Confirmed by pressing them on the chart (macOS; Option = Alt):

| Keys | Result |
|---|---|
| Any letter | opens symbol search with that letter typed |
| Any digit | opens the change-interval box with that digit |
| Option+L | logarithmic scale on/off ("L" button fills) |
| Option+P | percent scale on/off (axis shows %) |
| Option+I | invert scale on/off; the Undo button relabels to "Undo invert scale" |
| Option+R | reset chart view (no visible change from the default view) |
| Cmd+Z | undo (reverted the last invert) |
| Cmd+Y | redo. Cmd+Shift+Z did nothing. |
| Esc | closes the open menu or dialog |
| Cmd+/ | opens the "Keyboard shortcuts" help drawer |

The shortcut drawer is a 704-wide panel on the right (x 736, full height, padding 66 80 66 100) with a breadcrumb, title 600 24px/28px, a "Find shortcut" field and collapsible sections: **Chart · Indicators and drawings · Watchlist · Screener · Pine Script® Editor · Trading · Alerts** (167 entries). Chart entries include: Quick search ⌘K; Open indicators /; Open data window ⌥D; Load chart layout . ; Save chart layout ⌘S; Change symbol (any letter); Change interval (any number or ,); Move 1 bar ← / →; Zoom in/out ⌘↑ / ⌘↓; Move further ⌥← / ⌥→; First/last bar ⌥⇧← / ⌥⇧→; Undo ⌘Z; Redo ⌘Y; Toggle maximize chart ⌥↵; Add alert ⌥A; Go to date ⌥G; Text note ⌥N; Save chart image ⌥⌘S; Copy chart image ⇧⌘S; Reset chart view ⌥R; Invert ⌥I; Log ⌥L; Percent ⌥P; Add to watchlist ⌥W; Fullscreen ⇧F; Hide all drawings ⌘⌥H; Trendline ⌥T; Horizontal line ⌥H; Horizontal ray ⌥J.

### 12.1 Keys

2026-12-07, 20:42–20:56 UTC. Chrome through the Playwright tools, viewport 1280 × 800, pixel ratio 1, not signed in, BTCUSDT on 1h, dark. **beh**: the keys and clicks were sent to the page, the log scale read from the class of `button[aria-label="Toggle log scale"]` (it has `activated` while log is on), and what a click landed on from a capturing `pointerdown` listener on `document`. The scale was left as it was found (log off).

| Question | Seen on tradingview.com | 1b does |
|---|---|---|
| With the cursor in symbol search's field, a click on the chart: does the dialog close, and does the chart get the click? | The dialog closes. The click lands on the dialog's backdrop (`div.backdrop-*`, which covers the window), not on the chart's canvas. The focus goes to `BODY` | the same: the dialog is modal, and a press outside a modal popup closes it without reaching the chart |
| Does the next ⌥L then toggle the log scale? | yes; a second ⌥L switched it off again | yes: no field has the keyboard after the click |
| A press on the chart while the change-interval box's field has the cursor | The box closes with no change of interval, the press lands on the chart's `CANVAS`, the focus goes to `BODY`, and the next ⌥L toggles the log scale | the same: the box isn't modal, a press outside closes it and reaches what it was on |
| ⌥L held down (Option down, L down, then six repeated key-downs of L 120 ms apart) | toggles once: log stayed on through all the repeats. After the release the next ⌥L toggled again | the same |
| ⌥L, then Option let go before L | log went on at the key-down and stayed; no symbol search opened for the L that was still down; the next ⌥L toggled again | the same |

---

## 13. Layout (regions of the window)

2026-12-07, 16:49–16:51 UTC. Chrome 158 through the Playwright tools, viewport **1280 × 800** CSS px, pixel ratio 1, not signed in, AAPL on 3M with the watchlist panel open, measured in dark, then in light after the main menu's "Dark theme" row, then switched back. Rectangles are `getBoundingClientRect` of the elements named; colours are pixels of a CSS-scale screenshot, read and then deleted. Values are dark / light where they differ.

| Region | Element (selector) | Rectangle x, y, w × h | Fill and edges | Seen |
|---|---|---|---|---|
| Main menu button | first `button` of the page | 0, 0, 52 × 38 | pane colour | CSS |
| Header | `.layout__area--top` | 52, 0, 1228 × 38 | pane colour #000 / #fff; no border, no line under it | CSS, px (600, 37) |
| Gap under the header | between the header and the panels | y 38 to 42, 4 high, full width | page colour #222222 / #ebebeb (pixels at y 38 to 41) | px |
| Left drawing toolbar (stage 2) | `.layout__area--left` | 0, 42, 52 × 758 | pane colour | CSS |
| Gap right of the toolbar | | x 52 to 56, 4 wide | page colour | px (52 to 55, 300 and 500) |
| Chart area (chart and bottom bar) | `.layout__area--center` | 56, 42, 874 × 758 | | CSS |
| Chart | `.chart-container` | 56, 42, 874 × 719 | pane colour; top corners rounded about 4 px (pixel (56, 42) is the page colour, (57, 42) and (56, 43) blend), bottom corners square | CSS, px |
| Bottom bar (PR 7) | `.chart-toolbar.chart-controls-bar` | 56, 761, 874 × 39 | pane colour; `border-top: 1px solid` #222222 / #ebebeb, the page colour, so the line reads as a 1 px gap; content 38 high | CSS, px (600, 761) |
| Gap left of the right area | | x 930 to 934, 4 wide | page colour | px |
| Right area (PR 5) | `.layout__area--right` | 934, 42, 346 × 758 | | CSS |
| Side panel | `.widgetbar-pages` | 933, 42, 302 × 758 | pane colour, radius 4 0 0 (top left) | CSS |
| Line between panel and rail | | x 1234, 1 wide | page colour | px (1234, 300) |
| Widget rail | `[data-name="right-toolbar"]` | 1235, 42, 45 × 758 | pane colour | CSS |
| Page behind the regions | `body` | | #222222 / #ebebeb | CSS |

Corners (px, 2026-12-07 20:43 UTC, BTCUSDT on 1h, dark): a region's top corner is rounded where the page colour is beside it and square at the window's edge. Rounded: the toolbar's top right (pixel (51, 42) is #222222), the chart's top left and top right ((56, 42) and (929, 42)), the side panel's top left ((934, 42)). Square: the toolbar's top left at the window's left edge ((0, 42) is #000000) and the rail's top right at its right edge ((1279, 42) is #000000). Bottom corners are all square.

The same numbers as at 1440 × 900 (sections 2, 6.1, 9 and 11): every region has a fixed size and the chart takes what is left. At 1280 × 800 the chart is 874 × 719 with the toolbar, the panel and the bottom bar shown.

---

## 14. Chart area messages

2026-12-07, 17:12–17:20 UTC. Chrome through the Playwright tools, viewport **1280 × 800** CSS px, pixel ratio 1, not signed in. States brought up by URL (`/chart/?symbol=NASDAQ%3AZZQQXY` for a symbol that doesn't exist, `?symbol=ECONOMICS%3AUSGDP&interval=1` for a symbol with no data on the interval), by typing a symbol on the chart and pressing Enter (a load with a chart on screen), and by loading the page with a `MutationObserver`-style poll every 40 ms (a load with nothing on screen). Measured in dark, then in light after the main menu's "Dark theme" row, then switched back. Rectangles are `getBoundingClientRect`; colours are `getComputedStyle` or pixels of a CSS-scale screenshot, read and then deleted. Values are dark / light where they differ.

### 14.1 What the chart shows in each state

| State | Chart area | Legend | Seen |
|---|---|---|---|
| Loading, with a chart on screen | The old chart stays as it was, axes, legend and all, until the new bars arrive (60 ms after Enter the header said MSFT and the chart still drew AAPL; at 210 ms it drew MSFT). No spinner, no text, no dimming | Three loading dots (14.3) after the values while the series loads | px, CSS, beh |
| Loading, nothing on screen yet | Empty pane colour: no axes, no grid, no text, no spinner | Title row with the requested id and interval ("NASDAQ:MSFT · 3M"), each value "∅" ("O∅ H∅ L∅ C∅ ∅ (∅%)"), then the three dots | px, CSS |
| Symbol doesn't exist | Empty pane, no axes, no grid; the message card (14.2) in the middle | Title kept ("NASDAQ:ZZQQXY · 3M"), values "∅", a red pill "Invalid symbol" after the title: fill #f23645 in both themes, white 12px text, 18 high, radius 100px | CSS, px |
| No data on the interval | Empty pane; the card: title "Interval is not supported", a sentence, a button "Switch to a 12M" | Title kept ("United States GDP · 1 · World Bank"), values "∅", a red "!" mark | CSS, px |
| Page can't reach the data at all (the data socket refused) | Its page-loading spinner ("space loader") in the middle of the chart, which stays: 64 × 64, a 52 px ring 1 px #303030, a 27 px planet and a 15 px satellite #f2f2f2 (dark) spinning in 0.9 s. It is the page's boot spinner, not a symbol load's | No legend | CSS, beh |
| Offline after the page loaded | A page-wide banner above the header ("You're offline…", 30 high); the chart on screen stays | Unchanged | px |

The legend keeps the symbol's title on an empty chart in every case: while loading, for a symbol that doesn't exist and for an interval without data.

### 14.2 The message card (`[data-name="error-card"]`)

| Part | Value | Seen |
|---|---|---|
| Where | centred in the pane less the price scale and the time axis: in a 874 × 719 chart, centred in its 822 × 691 top-left part (`errorCardRendererContainer`); the card's centre was (467, 387.5) | CSS |
| Card | padding 12; content `max-width: 640px`, `text-align: center`, a column | CSS |
| Icon | 120 × 120 picture (TradingView's artwork, a different one per case), margin-bottom 12, colour #b8b8b8 / #000000; hidden below 440 px of height | CSS |
| Title | 18px, weight 600, line height 24, margin-bottom 12; #b8b8b8 / #000000 | CSS |
| Text | 16px, weight 400, line height 24, wraps at the 640 width, each line centred; #b8b8b8 / #000000 | CSS |
| Button | margin-top 20; 34 high, padding 0 11, radius 8, 16px text: fill #f2f2f2 text #000000 (dark) / fill #222222 text #ffffff (light) | CSS |
| Sentences | "This symbol doesn't exist" / "Try picking another one for your analysis, and you'll see the data here." / button "Change symbol"; "Interval is not supported" / "Intervals less than 12M are not supported for this symbol. Please change the interval to any available one." / button "Switch to a 12M" | CSS |

### 14.3 Loading dots in the legend (`.loader-quatTGAC`)

| Part | Value | Seen |
|---|---|---|
| Place | after the legend's values, margin-left 4, padding-right 4; 22 × 4 box, vertically in the middle of the 24 high row (y 56 in the row 46 to 70) | CSS |
| Dots | three 4 × 4 circles, 3 apart (7 px pitch); #8c8c8c (dark) / #707070 (light), `--color-default-gray` | CSS |
| Animation | opacity, 1 s, `ease`, infinite; keyframes 0 % 1, 30 % 0.2, 60 % 0.4, 100 % 1; the three start 0.1 s, 0.3 s and 0.45 s after the dots appear | CSS |
| Timing | shown from the start of a load to the bars' arrival: about 1 s for MSFT 3M, up to 2.9 s after a symbol change | beh |

---

## 15. The widget kit beside tradingview.com

Each page of the kit's gallery (`go run ./cmd/tradecraft-desktop -gallery`, golden images in `internal/desktop/kit/testdata/golden`) was put beside the same kind of element here in both themes: a top-bar button and its tooltip, the chart-type and interval menus, the chart's right-click menu, the indicator settings of Volume, a text field at rest and with the focus, and symbol search's results. The browser draws at device pixel ratio 1, so the kit's 1× images were compared pixel for pixel and its 2× images against the same lengths doubled.

### 15.1 Measured in this pass (CSS unless marked px)

| Part | Measure |
|---|---|
| Tooltip with a shortcut | name 13px/18px with margin 3px 8px; then a line 1×18 in #636363 and 8px; then each key in a box: fill #636363, text #f2f2f2 600 12px/16px, padding 1px 6px, radius 4px, 18px high; a "+" in 13px between two keys, 13px wide; 8px after the last box. "⌥ + G" is two boxes. The same in both themes |
| Tooltip ear | a triangle 12 wide and 4 high in the tooltip's colour, in the 4px between the tooltip and its button, in the middle of the button |
| Interval menu (rows without icons) | row 183.6×32 at 6px from the card's edge, text 14px/18px at 8px from the row's edge; section header 24px high, 11px/16px, letter-spacing 0.4px, #8c8c8c / #707070, at the rows' text; 1px line with 6px above and below, as wide as the rows (px: it ends 6px from the card's edges) |
| Chart-type menu | rows as in section 5; the picked and the hovered fill are the row's whole 40px (px); the line between groups is as wide as the rows (px); shortcut and favourite column 12px/16px |
| Right-click menu on the chart | another kind of menu: rows 32px apart whose hover fill and separators reach the card's edges, icons in a column at the left, text 14px, shortcuts with a space between the keys ("⌘ V", "⌥ ⇧ B") in #636363 / #9c9c9c (px) |
| Indicator settings: card | 380 wide at 530,295; title at 20px from the top and left; close button 34×34, 17px from the top and right, 18px icon; tabs 20px under the title's 28px line; foot buttons 16px above the card's bottom and 20px from its right, 12px apart |
| Indicator settings: tabs | the selected tab's 4px line and the track have ends with a radius of 2px |
| Indicator settings: form | one row for each input: its name at the left in 14px in the text colour, the field 100×34 at the right |
| Dialog buttons | "Cancel" 73.9×34 and "Ok" 44.4×34: padding 0 11px inside a 1px line, label 16px/24px (not 14px, which is the button element's own size) |
| "Defaults" select | 100×34, label 14px at 9px from the left, an 18px chevron icon in #8c8c8c / #707070 that ends 4px from the right |
| Text field with the focus | 2px #2962ff inside the field's box, radius 8px (px), both themes |
| Symbol search: a result under the pointer | fill #1e1e1e over the card's #111111 (px), from 12px inside the card's edge, the row's whole 58px |

### 15.2 What the kit now takes from this

Bar buttons (34 dp box, radius 6, 28 dp icon box, 14 sp label, paddings as in section 2); dialog buttons (16 sp label, 12 dp at the sides) and the select's chevron; the dialog's title, close button and foot at the places above; round ends of the tab lines; menus (14 sp labels, 12 sp shortcuts, text 14 dp from the card's edge, 24 dp headers with 0.4 px letter spacing, lines as wide as the rows); tooltips (key boxes, the line before them, the ear).

Since the closing fixes of the kit's pull request, the size a widget has without being told (`kit.Size`, zero value `Regular`) is the measured one: a button, a select and a text field of 34 dp with corners of 8 dp (1.5); the search field of 40 dp and the change-interval field of 48 dp with 16 sp text (1.5, 4.1) as `Search` and `Tall`; a list's rows of 32 dp with corners of 8 dp and names in 14 sp (8.1); a table's rows of 30 dp and a line, under a header of 28 dp with titles in 14 sp (6.1). A text field has no fill (1.5). A top-bar button that is on has the AccentSoft fill ("Colours"). A menu's row can have the interval menu's star or the main menu's switch at its right, and the switch is a widget too (1.5; the star's and the main menu's measures are in the shell's part of this file). A dialog can be without a scrim, as indicator settings, Go to and the change-interval box are (the Scrim row of "Colours").

### 15.3 What still differs, and why

| Difference | Reason |
|---|---|
| The font: Inter everywhere; tradingview.com uses the system's (San Francisco on a Mac). Inter's letters are a little wider and read heavier on the dark theme | The app bundles one font so that it looks the same on every system (the design's decision 2) |
| Icons are the app's own drawings | Nothing is traced from TradingView |
| A top-bar icon is drawn at 18 dp in its 28 dp box: the glyph is about 13.5 dp where TradingView's is about 19 | The kit's icons are drawn in a box of 24 with a line of 1.6, which is 2 px at 28 dp. Icons in a box of 28 with a line of 1 are needed; `icons` already allows that form |
| The gallery's menu rows show the same zigzag icon with 2 px lines | The same: a 24-box drawing at 28 dp. The chart types and the drawing tools get their own 28-box icons with their menus |
| A dialog's close cross is 9 dp wide where TradingView's is about 13 | The same |
| The kit's `Field` and `Grid` put the field's name above it in 11 sp muted text, two fields in a row; TradingView has one input in a row with its name at the left in 14 px | Settled by the indicator settings (8.3): that dialog has TradingView's rows, names at the left in 14 sp and a column of 100 for the controls. `Field` and `Grid` are the browser UI's form, kept for the dialogs not yet put beside TradingView's |
| The chart's right-click menu is a second kind of menu (fills and lines from edge to edge, keys with spaces in a darker grey); the kit has one kind | Right-click menus come in stage 2 |
| Symbol search's hovered row is #1e1e1e on the dark card and 12 px inside the card's edges; the kit's list rows use `Hover` (#222222) over the list's whole width | The dark value is a translucent fill over glass; the row's shape belongs to the symbol search dialog |
| Dark dialogs and menus are opaque; TradingView's are glass with a blur | As in "Colours": Gio has no backdrop blur |
| No checkbox or chip in the kit | No task of this pull request needs them |
| (P) `Compact` buttons, selects and fields of 28 dp with corners of 4 dp and 13 sp text, and `Mini` buttons of 24 dp | The browser UI's sizes (`web/css/app.css`). Nothing of these sizes was measured here; they stay for the places that have no room for 34 dp |
| (P) A text field's text is 13 dp from its edge in the search field | At 34 dp it is 8 dp, measured on an indicator's settings (8.3), as the change-interval field's (4.1). Symbol search's field has a magnifier before its text and the Indicators dialog's wasn't read |
| (P) A list's row has 10 dp at its sides, a meta text at its right 10 dp from the name, and a group's heading 4 dp above the row's bottom | The Indicators dialog's rows have padding 0 16 0 4 around a star at their left, which the kit's rows don't have; its group headings weren't measured |
| (P) A table's cells have 8 dp at their left, and the kit's own titles have an arrow 3 dp after the sorted one | The 8 dp at a cell's right, the rows' height and their lines are the watchlist's (6.4). The watchlist draws its own titles as measured there; the kit's header is for tables that TradingView has no counterpart of |
| (P) A switch that is off in the dark theme has a #636363 track, and a disabled switch its track at half opacity | Neither was seen ("Not seen") |
| A switch's thumb is at its place at once; TradingView's takes 0.25 s | The kit animates nothing but a tooltip's fade |
| (P) A menu's row keeps 24 dp between its label and its star, its switch or its shortcut; a tick is 18 dp with 6 dp after it; a menu hangs 4 dp from its button unless its caller says otherwise; a long menu shows a 4 dp mark while it scrolls | The chart-type menu's 24 dp before its help mark is the nearest measure. The help mark itself, and a section's fold chevron in the interval menu, aren't in the kit |
| (P) Tooltip: the next one shows at once within 300 ms of the last; a description is at most 240 dp wide, in 70% of the text's colour; 4 dp from the window's edge at least | TradingView's tooltips have one line (see the row on descriptions), and the warm time wasn't timed |
| (P) A dialog in a small window is at most 94% of its width (96% for a wide one) and 78% of its height | The browser UI's rule. Symbol search's own rule is in the shell's part of this file; the kit's `Dialog` wasn't put in a small window beside TradingView's. The 16 dp over a dialog's foot are measured (8.3) |
| Toast | TradingView showed none; the kit keeps its own card |
| A tooltip's description lines (the kit's second line) | TradingView's tooltips have one line; the description is the app's own |
| (P) Segment, Tab, Toggle and Ghost buttons | They are the browser UI's and have no counterpart that was measured here |

---

## 16. The shell beside tradingview.com

The shell's golden images (`internal/desktop/shell/testdata/golden`, twelve scenes in both themes at 1× and 2×, drawn by CI on the chart fixture's last 3,000 bars as BINANCE:BTCUSDT on 1h) were put beside tradingview.com in the same state at 1280 × 800 in both themes: the window with a chart, the header with seven starred intervals and a tooltip, the interval menu, the main menu, the chart-type menu on Heikin Ashi, symbol search for "eth" with the second row highlighted, and the change-interval box with 4H and with 4X. The browser draws at pixel ratio 1, so the 1× images were compared pixel for pixel and the 2× images against the same lengths doubled. The empty, failed and loading charts were compared with section 14's numbers.

### 16.1 What the comparison changed

| Part | Was | Is, as measured |
|---|---|---|
| Interval menu | 4 dp under the header, and 8 dp inside the window when too high | 2 dp under the header (2.3); with the window's whole height, over the header, when it is too high |
| Chart-type menu, too high for the window | 8 dp inside the window | the window's whole height (5.1) |
| Main menu | 8 dp from the window's top | from the window's top (2.4) |
| Change-interval box | at 503, 303, on the menus' fill #0e0e0e with a #303030 line | at 504, 304, on the dialogs' fill #101010 with the dialogs' line #1d1d1d (TradingView's glass renders #101010 and #1d1d1d there, px) |
| The chart's top corners | both rounded | square at the window's edge, rounded only with the page colour beside them (13). The chart is as wide as the window until the side panel comes, so both are square now |
| Message of a load that failed or brought no bars | title and text | a "Change symbol" button 20 dp under the text, 34 dp high, in the inverted fill (14.2), which opens symbol search |

### 16.2 Seen to be the same

Header: 38 high, the 4 dp gap in #222222 / #ebebeb, the pill at 56, 5 of 128 × 28 in #303030 / #ebebeb, the current interval's fill in the same colour, a hovered button's #222222 / #f2f2f2 (it shows when the pointer is moved onto the button; a pointer placed there in one step leaves it unpainted), the separators, the 24 dp menu button with its chevron, the chart type's 38 dp button. Tooltip: #303030 with its ear in the 4 px under the header, text from y 45 to 63. Menus: cards of 196 and (name + 124) wide at their button's left edge, rows of 32 and 40, titles, lines, the picked row #f2f2f2 / #222222 with its inverted text, the filled stars. Box: 273 × 193, the ring #2962ff and #f23645, the hint #8c8c8c / #707070 and the red "Not applicable". Text #b8b8b8 / #000000 everywhere it was sampled. Loading from nothing: the title, "O∅ H∅ L∅ C∅ ∅ (∅%)" and the three dots after it (14.1), which is what the deferred check of the empty legend asked about.

### 16.3 What still differs

| Part | Difference | Reason |
|---|---|---|
| Window | No drawing toolbar at the left: the chart starts at the window's left edge. The side panel and its rail are section 6.3's and the bottom bar section 9.1's | stage 2 |
| Header | Only the main menu, the symbol, the intervals, the chart type, Indicators (PR 6) and Settings (PR 7, section 23). No Compare, Alert, Replay, Undo, Redo, layouts, Save, quick search, fullscreen, snapshot, publish, Trade or Upgrade; so the intervals start at x 197, not 235 | later pull requests and stages; Trade, Upgrade and publish are TradingView's services |
| Header | A dot for the data sources at the right end | TradeCraft's own (decision 25) |
| Main menu's button | TradeCraft's mark; TradingView has three lines and a red badge, or the account's picture | the name and logo are ours |
| Symbol pill | No "Switch data type" action at its right end; the pill keeps the 128 width | TradingView's feature |
| Main menu | Help and Dark theme only | no account, no TradingView pages; the drawings panel is stage 2 |
| Interval menu | No "Add custom interval…", no ticks and ranges, no 3, 6 and 12 months; sections don't fold (no chevron at a title) | ticks and ranges aren't TradeCraft intervals; other intervals are typed into the change-interval box |
| Chart-type menu | 15 types: no Volume candles, HLC area, High-low, Volume footprint, Time price opportunity, Session volume profile. No help mark and no star at a hovered row's right; their 74 dp are kept | TradeCraft has no such types; the help mark opens TradingView's pages; chart types have no favourites yet |
| Text | Inter. An interval's button is 1 to 3 px narrower than TradingView's (1m 30 against 32.7, 15m 39 against 41.4, 1h 26 against 28.8), "Change interval" is 155 wide against 148, and black text on white reads a little thinner | the bundled font (decision 2 of "Decisions to confirm") |
| Icons | Help, the moon, the chart types, the star and the box's "?" (TradingView's is an "i") are our drawings | nothing is traced from TradingView |
| Cards | Menus and dialogs are opaque (#0e0e0e and #101010); TradingView's are glass, which over a bright part of the chart renders up to #141414 | Gio has no backdrop blur |
| Motion | No slide of the switch's thumb, no fade of a hovered fill | no frames for decoration |
| Symbol search | No category tabs, so the rows start at y 129 instead of 173; no symbol and exchange logos and no "+12" pill, so the text starts at x 240 instead of 292; no spread calculator, so Clear ends at 1033 instead of 993 | no filter by asset class yet; TradeCraft has no logos and one row per symbol; the calculator is TradingView's feature |
| Symbol search | A foot with a line on TradeCraft's data sources; our placeholder; "Open X / press Enter" for a text that finds nothing, and no suggestions for an empty field; at most 30 rows; the whole ticker is blue when the text is in it, and the name's first match | the brief; TradingView's server marks the matches and has its own suggestions |
| Change-interval box | T and R (ticks and ranges) are "Not applicable"; the info icon's tooltip is a shorter sentence of ours | no such intervals; our wording |
| Chart area's message | Our sentences, no picture; in the middle of the chart's whole rectangle, where TradingView leaves the axes' room out (its card is 26 px further left and 14 px higher); the button is always "Change symbol" | TradingView's pictures are its artwork; an empty chart of ours has no axes to leave room for; TradeCraft doesn't know which interval a symbol has data on |
| Failed load | The chart is emptied and the message says why. TradingView does that for a symbol that doesn't exist; offline it keeps the chart under a page-wide banner | the design asks the chart area to say why |
| Legend and chart | The legend's rows are TradingView's since PR 6 (Ruling 1b-Y, section 7.1): 4 dp inside each pane, rows of 24 dp, a 16 sp title, 13 sp prices. The title is one text, "BTCUSDT · 1h · Binance", with no description, logo, status pills or Buy and Sell boxes. The axes are section 29's | the pills and the trading boxes are TradingView's services; TradeCraft has no symbol descriptions or logos |
| Volume | One volume setting for every chart, the browser version's `settings.volume`, which decides whether the volume and its legend row show. Hide on the row keeps it with Show only while the window is open and nothing turns the volume on; after a restart, or a change in the browser, a volume that is off has no row, as in the browser version. TradingView's volume is an indicator of each chart, and a hidden one keeps its row | the state has one volume setting, which the browser reads; a key of our own for the hidden row went stale when the browser's Settings changed the volume (Task 40) |
| Volume from the Indicators dialog | With the volume off, the dialog's Volume turns the overlay on, as TradingView's adds one. With the volume already on, TradingView adds a second Volume on the price pane; TradeCraft adds the browser version's separate volume pane | the browser version's indicator list has a volume pane, and the window keeps the browser's behaviour for a second one |
| Keys | On Windows, Shift+6 opens symbol search with "^" on every keyboard layout | Gio doesn't say which layout is in use |

---

## 17. Indicator panes

2026-12-08 (22:44–22:47 UTC on the 7th), for PR 6's Task 38. Chrome (Playwright MCP), 1280 × 800, not signed in. The chart page (`/chart/`) still asks for a sign-in before an indicator can be added, so the panes were measured on TradingView's own chart widget, which adds indicators for a guest: `https://s.tradingview.com/widgetembed/?symbol=NASDAQ%3AAAPL&interval=D&theme=dark&style=1&studies=RSI%40tv-basicstudies%1FMACD%40tv-basicstudies&hidesidetoolbar=1&hidetoptoolbar=1`, and the same with `theme=light` and RSI alone. It is the chart page's engine (its panes, separators and axes have the same class names and tokens), with the widget's own toolbars hidden. Its canvases are drawn at ratio 2 (a 1214 px wide pane has a 2428 px canvas); lengths are CSS px unless marked. Nothing was changed on an account; the browser was closed after.

| Part | Measure | Seen |
|---|---|---|
| Heights, RSI and MACD | price pane 365, separator 1, RSI 182, separator 1, MACD 182, time axis 28 (canvases at y 40, 406, 589, 771) | CSS (`getBoundingClientRect` of the panes' canvases) |
| Heights, RSI alone | price pane 487, separator 1, RSI 243 | CSS |
| Share | each indicator pane has half the price pane's height: 1 to 0.5, so 729 px for panes split 365, 182, 182 and 730 split 487, 243, as Lightweight Charts' ChartWidget rounds them (every pane but the last rounded, the last the rest). The browser version has 0.28 | from the heights |
| Separator | `div.paneSeparator-…`, 1 px high, across the plot and the price axis (1278 wide), `background-color` #222222 (dark) / #ebebeb (light): the page colour | CSS |
| Separator under the pointer | a 7 px handle (`top: -3px`) that gets `cursor: row-resize` and the fill `--color-overlay-accent-1-light` when hovered; dragging resizes the panes | the page's stylesheet; not tried |
| Price axis | one per pane, all 64 wide in this state: the axis is as wide for every pane | CSS (`div[data-name="price-axis-A"]` canvases) |
| Last-value tags | each pane's axis has a tag in the series' colour (the RSI's in its purple, 34 device rows = 17 px high), and MACD's are in their colours too | px |
| RSI levels | two lines across the pane (device rows 153 and 272 of 364), 2 device px thick at ratio 2, dashed 2 on and 6 off from x 0 (dotted one pixel in four), no label; #3b2d45 over the fill's #10021a in the dark theme | px |
| RSI fill | a purple fill behind the RSI from device row 95 to 332 of 364, wider than the two levels; #10021a over #000 in the dark theme and #f5e7ff over #fff in the light one. Which values it spans wasn't read | px |
| RSI line | 2 device px at ratio 2 (1 px), #8f15a3 at its middle | px |
| Crosshair, pointer in the RSI pane | the price pane's top canvas has only the vertical line (2 columns, dashed); the RSI pane's has the horizontal and vertical lines; only the RSI pane's axis has the crosshair's tag | px of the panes' top canvases after a pointer move inside the page |
| Cursor | crosshair over every pane | CSS |

What the chart takes: panes in the proportion 1 to 0.5, rounded as above; a 1 dp separator in the page colour (Page token) across the plot and the axis; one axis width for all panes; a last-value tag per line and histogram in its colour; levels dotted one pixel in four (`dash.Level`) in Muted, the browser version's colour, since TradingView's (the RSI's own grey over its band) belongs to the indicator's style; the crosshair's vertical line in every pane and its horizontal line and tag in the pane under the pointer.

Not measured, with the value the chart uses:

- (browser) The colour of an indicator's level line: Muted.
- A pane's tags that would overlap: measured in section 20, and moved apart since.
- (P) The RSI's fill isn't drawn: a Study has no fill yet.
- Histogram column widths at three spacings and Parabolic SAR's dots: the widget's AAPL daily chart wasn't zoomed. The chart keeps the volume's column widths and dots of 1.5 dp (browser).
- The scale of a pane in Percent and Indexed: each pane keeps its own price scale, in prices.
- (P) A pane's smallest height. The chart has none: in a low window an indicator pane can be a few pixels high while the price pane keeps its 10 px minimum. TradingView's minimum wasn't measured.

## 18. Indicator shapes

2026-12-08 (01:57–02:10 UTC), for PR 6's Task 43. Chrome (Playwright MCP), 1280 × 800, not signed in, on TradingView's chart widget as in section 17: `https://s.tradingview.com/widgetembed/?symbol=NASDAQ%3AAAPL&interval=D&theme=dark&style=1&studies=WilliamsFractal%40tv-basicstudies%1FPivotPointsHighLow%40tv-basicstudies&hidesidetoolbar=1&hidetoptoolbar=1`. The bar spacing was set through the page's own `chartWidget.model().timeScale().setBarSpacing()` and put back to 6; the main pane's canvas (drawn at ratio 2) was read with `getImageData`, each shape found by its pixels over or under a bar's high or low (`priceToCoordinate`, `indexToCoordinate`). Lengths are CSS px. Dark theme only. Nothing was changed on an account; the browser was closed after.

| Part | Measure | Seen |
|---|---|---|
| Williams Fractal's shapes | small chevrons (Pine `plotshape`, `size.small`) 10 wide and 6.5 high (20 × 13 device px) at bar spacings 3 and 6, the same at both: the size doesn't follow the bar spacing. At 20 they look the same size in a screenshot; the scan found none centred on a bar there | px |
| Their place | not a fixed gap from the bar: the nearest above or below a bar were most often 20.4–21 and 32.3–32.7 px away, others 40–65. Pine places a shape of `location.abovebar` with an offset from its own bar's high | px |
| Their colour | drawn translucent: the strongest pixel of a green one is #004000 to #185818, of a red one #800000 over #000000 | px |
| Pivots High Low's labels | a box 40 × 16 with a pointer to the bar, its text inside, 0.5 to 2 px from the high or the low; #e3effd in the dark theme | px |
| Stacking | not seen: neither indicator puts two shapes on one bar | — |

What the chart takes: nothing of the above. TradingView's built-ins draw Pine shapes and labels; TradeCraft's indicators (`internal/ta`, and the custom ones, whose result format is the browser version's) return Lightweight Charts' series markers (`aboveBar`, `belowBar`, `inBar`; `arrowUp`, `arrowDown`, `circle`, `square`), so the chart draws them as Lightweight Charts v5.2.1 does (`src/plugins/series-markers/`), which is what the browser version shows:

- (browser) A marker is `ceiledEven(ceiledOdd(s))` dp high for a bar spacing `s` held between 12 and 30: 10 at spacings 3 and 6, 18 at 20. An arrow is `ceiledOdd(max(size, 12))` wide with a stem `ceiledOdd(size / 2)` wide, as high as it is wide less one; a circle is `ceiledOdd(0.8 · max(size, 12))` across and a square `ceiledOdd(0.7 · max(size, 12))`.
- (browser) Gap: `max(ceiledOdd(0.1 · s), 3)` dp between the bar's high or low and the marker, and between markers stacked on one bar: 3 at every spacing up to 30.
- (browser) Text: the chart's 11 px font, in the marker's colour, centred on the bar, its middle 0.6 of its height beyond the shape (above an `aboveBar` shape; under the shape and its gap otherwise). A marker with a text takes 1.2 of the text's height more of its stack.
- (browser) The price scale keeps 1.5 markers and two gaps, 21 dp at spacing 6, above and below the prices when there are markers on that side, and half that on both sides when they are all in the bars.
- (P) Light theme not measured; the shapes take the indicator's colours in both.

## 19. Volume profiles

2026-12-08, for PR 6's Task 44. Not measured: TradingView offers its volume profiles (Visible Range, Session and Fixed Range) to paid plans only, and the owner's account is free. The owner may compare the three drawings with TradingView's with a paid account. Until then the chart draws them as the browser version does (`web/js/volume-profile.js`), and every value below is (browser). Lengths are dp (the file's CSS px).

| Part | Visible range (`vpvr`) | Session (`svp`) | Fixed range (`frvp`) |
|---|---|---|---|
| Bars | those in view (the strict visible range), again whenever it changes | each session's: days on intraday charts, months on daily ones, years on slower ones for `Auto`; or `Day`, `Week`, `Month` | from the first bar at or after Start to the last at or before End; no End is the last bar, no Start the last 150 bars |
| Where | against the plot's right edge | from half a bar before the session's first bar | from half a bar before the range's first bar |
| Width of the busiest row | `Width` % of the plot, 5 to 80 | `Width` % of the session, 5 to 100; a session is at least one bar spacing wide | `Width` % of the range, 5 to 100 |
| Rows | `Rows`, 4 to 200, each a dp less high than its price range and at least 1 | the same | the same |
| Up volume | `rgba(8,153,129,0.45)` in the value area, 0.2 outside, left of the down volume | `rgba(8,153,129,0.4)`, 0.16 outside, first from the left | `rgba(8,153,129,0.45)`, 0.18 outside, first from the left |
| Down volume | `rgba(242,54,69,…)`, same alphas, at the right edge | `rgba(242,54,69,…)`, same alphas, after the up volume | `rgba(242,54,69,…)`, same alphas, after the up volume |
| Point of control | `#ff9800` dashed 4 on, 3 off, 1 wide, across the plot, with "POC" in 10 px at 4 from the right edge, its baseline 4 above the line | `#ff9800` 1.5 wide across the session | `#ff9800` 1.5 wide across the range |
| Band | none | none | `rgba(41,98,255,0.06)` over the range, the pane's full height |
| Order | under everything, the grid included (primitives with zOrder `bottom`); the chart draws them right after the grid (below) | the same | the same |

What the chart does otherwise:

- On an upside-down scale the browser draws each row 1 px high, as it takes a row's top from its upper price. The chart draws the rows of the normal scale mirrored: each ends at its upper price, with the gap on the side of the lower one.
- Rows less than 1 dp apart (a session or range whose prices span under about `Rows` dp, as when zoomed out) are 1 dp high in the browser and overlap, and each translucent fill adds to the last: where two overlap, 0.4 becomes 0.64. The chart fills each row's own price range only, so that its rows don't overlap in one path, and such profiles are lighter than the browser's.
- The grid's dots are drawn opaque (the chart's `grid.go`), so the profiles are drawn over the grid rather than under it, which would leave holes at the dots. Where a dot crosses a profile, the profile over the grid comes within a few levels of the browser's grid over the profile.
- The visible range's profile is drawn under the session and fixed range ones whatever the order of the indicators.

---

## 20. Indicators beside tradingview.com

2026-12-08 (03:07–03:25 UTC), for PR 6's Task 45. Chrome (Playwright MCP), 1280 × 800, pixel ratio 1, not signed in. TradingView's chart widget with BINANCE:BTCUSDT on 1h, where a guest can have indicators: `https://s.tradingview.com/widgetembed/?symbol=BINANCE%3ABTCUSDT&interval=60&theme=dark&style=1&studies=MAExp%40tv-basicstudies%1FRSI%40tv-basicstudies&hidesidetoolbar=1&hidetoptoolbar=1`, the same with `theme=light`, and with `studies=BB%40tv-basicstudies%1FMACD%40tv-basicstudies`, that one also at 1280 × 1100. Our side is the golden images `candles-ema-rsi`, `candles-macd-bb` (1000 × 600 dp) and `shell-studies` (1280 × 800 dp). The Indicators dialog was opened once from the widget's toolbar and "ma" typed. Nothing was changed on an account; the browser was closed after and the screenshots deleted. Lengths are CSS px.

The values can't be compared with TradingView's, whose bars are other bars. They were compared with today's browser version on the fixture's bars under node (`web/lib/indicators.js`, `fmtPrice` of `web/js/api.js`), on all 50,000 bars and on the last 3,000, at the last bar and at the bar under the images' crosshair (4 Dec 2026 05:00). Every printed digit is the same: EMA 21 44,824.06 and 53,287.05; RSI 14 63.3268 and 34.002, its average 53.059 and 36.3507; MACD's histogram, line and signal 406.94, 357.44, −49.5007 and 92.6431, −1,258.06, −1,350.70; the bands 46,535.35, 44,328.53, 42,121.70 and 54,387.04, 52,625.13, 50,863.23.

### 20.1 What the comparison changed

| Part | TradingView | Before | Now |
|---|---|---|---|
| Tags of the price pane's indicators | the EMA has a tag on the price axis with its last value in its line's colour (47,081.16 on #3a78aa), and Bollinger Bands one for each of its three lines | none, as in the browser version (`lastValueVisible: pane > 0`) | a tag for each line and histogram of an indicator on the price pane, in the scale's mode |
| Tags that would overlap | one above the other, touching: MACD's three at 234.39, 66.05 and −168.34 were 17 apart, the lowest where its value is; around the last price the bands' tags go right above and right below it and the price stays | drawn where their values are, over each other (the histogram's was under the MACD line's) | the last price stays, with its countdown; without one the tag nearest above the pane's middle stays; the others go right above or below, each on its side (`spreadTags`, Lightweight Charts v4's `_fixLabelOverlap`) |
| Minus sign | "−168.34", "−500.00": U+2212 in the legend, in the tags and on the axis | a hyphen, as `toLocaleString` gives the browser version | U+2212 for an indicator's values, tags and pane axis (`scale.FormatValue`) |
| Decimals | RSI 43.48: two decimals, in the legend and the tag; MACD on BTCUSDT 2 | 63.3268 and −49.5007: by the value's size, as `fmtPrice` | Ruling 1b-AD: the oscillators 2 decimals, the rest the symbol's price precision (`chart.Study.Precision`) |
| Inputs in the legend | "EMA 9 close", "RSI 14 close": the source among them | "EMA 21", "RSI 14 14", as the browser version's `indicatorParamsLabel` | "EMA 21 close", "RSI 14 close 14" (`indicators.LegendArgs`) |

### 20.2 Seen to be the same

| Part | TradingView | The chart |
|---|---|---|
| Heights at 1280 × 800 | price pane 487, separator 1 (at y 527), indicator pane 243, time axis 28; at 1100 high 687, 1, 343, 28 | the same split 1 to 0.5 with a 1 dp separator: in `shell-studies` the price pane is 486 dp from y 42 (the widget's starts at 40 and has a 1 px frame), the separator is at y 528, the indicator pane is 243 dp and the time axis 28 |
| Legend rows | title row at the pane's top + 4, each indicator's row 24 high under it (y 44, 68, 92; the indicator pane's at its top + 4) | the same rows |
| MACD's values | histogram, MACD, signal, in that order, each in its plot's colour | the same order |
| Crosshair | the horizontal line and its tag only in the pane under the pointer, the vertical line in both | the same (`candles-ema-rsi`, `candles-macd-bb`) |
| A tag over a tick label | the tag covers the label | the same |
| Indicators dialog | the widget's is 409 wide without the left column; typing "ma" lists the names that have it or whose words start with its letters, the row marked with the keys in the picked fill | the chart page's dialog, which section 8.5 measured; that section has what differs |

### 20.3 What still differs

| Part | TradingView | The chart | Why |
|---|---|---|---|
| Decimals | RSI 43.48 | 2 decimals for the RSI and the other scores and percentages (Ruling 1b-AD; only the RSI's measured, the others follow it, `indicators.Precision`); the symbol's precision for the rest, and in a pane of its own at least 2, on the axis as in the legend (P). TradingView takes each built-in's own format, which may differ for some | a table of the desktop's, since TradeCraft's definitions have no format |
| Inputs in the legend | "MACD 12 26 close 9" | "MACD 12 26 9 close": the source among the inputs in the order of TradeCraft's definition | the definitions' order, shared with the browser version |
| Scale margins | about 10% of the pane above the highest value and 8.5% below the lowest, in both panes and at both heights (MACD's pane: 26 and 21 of 243, 34 and 29 of 343) | since PR 7 (Ruling 1b-AC, section 23.8) every pane has Settings › Canvas › Margins, 10% and 8% at the start; until then Lightweight Charts' 20% and 10% | 8% where the widget showed about 8.5%: the Settings dialog's own field says 8 |
| RSI's lines | one line; its smoothing average is off until switched on | the RSI and its 14-bar average, with two values and two tags | TradeCraft's RSI has `maLength` 14 by default, as in the browser version |
| Order of the bands' values | basis, upper, lower | upper, basis, lower | the order of the outputs in TradeCraft's definition |
| RSI's band | a fill between 30 and 70 (#10021a over #000, #f5e7ff over #fff) and dashed lines at 70 and 30 | dotted lines at 30, 50 and 70 in Muted, no fill | section 17: a study has no fill yet; the levels are the definition's |
| Bollinger Bands' fill | a fill between the upper and lower bands | none | the same |
| Indicators' colours | the widget's own (EMA #3a78aa, RSI #8e1599, MACD's histogram all in one pink) | the definitions' (#2962ff, #7e57c2, the histogram's four colours) | TradeCraft's list has its own colours; the widget's aren't the chart page's either |
| Buttons at an indicator pane's top right | move up, delete, collapse, maximise | none | panes can't be moved or resized in 1b (decision 16) |
| A tag pushed past the pane's edge | not seen | cut off by the axis, as the volume's tag was | Lightweight Charts v5 moves the whole group back in; not seen on TradingView |

## 21. Live data: updates and a dropped connection

2026-12-07, 20:37–20:42 UTC. Chrome through the Playwright tools, viewport 1280 × 800, not signed in, `BINANCE:BTCUSDT` on 1m (the legend says "Indicative data" without an account). The page's `WebSocket` was wrapped before load to keep a handle on its sockets (`wss://data.tradingview.com/socket.io/websocket`, `wss://pushstream.tradingview.com/…`). A drop was made by closing the data socket from the page, and a lost network by `context.setOffline(true)` plus closing both sockets. Legend, header and every text matching /connect|offline|lost|reconnect|network|problem/ were read every 0.3 to 2 s.

| What | Seen | How |
|---|---|---|
| The data socket closes while the network is up | Nothing changes on screen: the legend keeps its title, status words and last values, the header and the page title stay; no dots, no mark, no toast. A new data socket opened 3.7 to 5.7 s later and the values moved again | beh, DOM |
| The network is lost (offline) | The same for the first seconds; between 8 and 10 s after, the page-wide "You're offline…" banner (section 14.1) shows. Legend and header unchanged throughout | beh, DOM |
| The network comes back | Banner gone and a new data socket open within 1.5 s; the forming bar's values moved on from where they stopped, with no mark in the legend | beh, DOM |
| How often the last price moves | The page title (price and change) changed 59 times in 70 s: median 1.17 s apart, 0.12 s at the least, 3.0 s at the most | `document.title` read every 20 ms |

So while reconnecting TradingView shows nothing in its legend or header. TradeCraft's status dot (decision 25) is its own and only turns back Up when a feed streams or polls again.

---

## 22. The macOS menu bar (TradingView Desktop)

2026-12-08, for Task 50. TradingView Desktop (the Electron app in `/Applications/TradingView.app`) wasn't running, and it wasn't launched: the menu was read from its bundle, read-only, with `grep -a` over `Contents/Resources/app.asar`, where `MainMenuService.buildTopBarMenu` builds it (on macOS only, through `setupDarwinTopBarUpdates`). Nothing was seen on screen.

| Menu | Items, in order | How |
|---|---|---|
| TradingView (role `appMenu`) | Settings… `⌘,` (U+2026) · — · Zoom N% ▸ (Zoom + `⌘numadd`, Zoom - `⌘-`, Reset to 100% `⌘0`) · — · New tab `⌘T` · New window `⌘N` · Undo «closed tab» `⇧⌘T` (only when there is one) · Open link from clipboard · — · Color theme ▸ System, Dark, Light (checkboxes) · — · Quit `⌘Q` | template |
| Edit (role `editMenu`) | Undo · Redo · — · Cut · Copy · Paste · Select all | template; keys are Electron's role defaults: `⌘Z`, `⇧⌘Z`, `⌘X`, `⌘C`, `⌘V`, `⌘A` |
| Window (role `window`) | Hide TradingView · Hide others · Minimize | template; Electron's role defaults: `⌘H`, `⌥⌘H`, `⌘M` |
| View (role `viewMenu`) | Toggle full screen | template; Electron's role default `⌃⌘F` |

The order of the menus is the template's: Window before View. There is no About item and no Help menu. Settings…, the zoom items, New tab, New window and Quit have `registerAccelerator: false`: the menu shows the key without registering it, and a click that came from the key is ignored (`filterMenuAccelerator`).

TradeCraft's menu bar (`internal/desktop/macmenu`) is this one with TradeCraft's name: TradeCraft (Settings… `⌘,` · — · Color theme ▸ System, Dark, Light · — · Quit `⌘Q`), Edit as above, Window (Hide TradeCraft `⌘H` · Hide others · Minimize `⌘M`), View (Toggle full screen `⌃⌘F`). The Window menu is `NSApp.windowsMenu`, as Electron's `window` role makes it.

| Part | Difference | Reason |
|---|---|---|
| App menu | No Zoom ▸ (Zoom +, Zoom -, Reset to 100%) | TradeCraft has no page zoom: unbuilt tools aren't shown |
| App menu | No New tab, New window, undo of a closed tab, Open link from clipboard | TradeCraft has one window and no tabs or chart links |
| Color theme | The same three items. System is kept in `desktop.json` and writes nothing to `settings.theme`; Dark and Light stop following and write it as before | the browser and the page read `settings.theme` and keep their own theme (stage 3 decision 17) |
| Hide others | No `⌥⌘H` | Stage 2 gives that key to Hide all drawings (decision 19) |
| Edit menu | Never greyed, and acts on the text field with the keyboard; without one it does nothing. Undo and Redo are the field's own undo | AppKit takes the key of a disabled item and drops it (`TestADisabledItemTakesItsKey`); the undo stack is stage 2's |
| Window list, AutoFill, Dictation, Emoji & Symbols | What macOS adds by itself to the Window and Edit menus wasn't seen in either app | read from code only; Task 52 compares the live menus |
| App menu's bold title | The process's name: `tradecraft-desktop` under `go run` | the bundle's name comes with packaging |

The design's earlier table for this menu (an app menu with About TradeCraft, Settings…, Hide TradeCraft, Hide Others, Show All and Quit TradeCraft; View with Enter Full Screen; Window with Minimize, Zoom and Bring All to Front; a Help menu with TradeCraft Help) is superseded by TradingView Desktop's: no About, no Show All, no Zoom or Bring All to Front, no Help menu, Hide and Hide others in the Window menu, "Quit" and "Toggle full screen" as TradingView labels them, and the theme's items added.

### 22.1 The desktop's own settings beside TradingView Desktop's (stage 3, PR 2)

2026-12-10. Section [D] (LM3, TradingView Desktop measured live) hasn't been written yet, so this is what the app's bundle says, read as section 22 was: `grep -a` over `Contents/Resources/app.asar` of `/Applications/TradingView.app`, which wasn't launched and wasn't touched. Nothing here was seen on screen. Where TradingView Desktop puts the proxy dialog (the window it opens from, its place in a menu) isn't in the bundle's strings that were read, so where TradeCraft puts its three rows stays (P) until [D].

| Setting | TradingView Desktop (bundle) | TradeCraft |
|---|---|---|
| Color theme | System, Dark and Light in the app menu (section 22); System follows the OS | the same three, in the menu bar on a Mac and as a Color theme row of the main menu elsewhere. System is kept in `desktop.json` and writes nothing to `settings.theme` |
| Launch at login | no hit for `setLoginItemSettings`, `openAtLogin`, `autoLaunch` or the words "launch at login" in `app.asar`: the app has no such switch in the code that was read | a Launch at login switch in the main menu; it registers this executable, and reads as off when the entry names another copy |
| Proxy | a "PROXY SETTINGS" form: "Use a proxy server", "Proxy protocol" (HTTP or SOCKS5), "Server IP address or domain name", "Port", "Username" and "Password" (the password goes to the OS keychain); Ok tests the proxy through a session of its own with a limit of 10 s, and on success switches it on and relaunches the app; on failure it says "Please check your internet connection or try again later" | a Proxy… row opening a dialog of one field, Cancel and Ok. The field takes `http://`, `https://` or `socks5://` with an optional user and password, and a URL that isn't one is refused under the field. Ok applies it at once, with no test connection and no relaunch, and the app's requests and sockets, alert webhooks included, go through it. A proxy that doesn't answer shows as the provider's usual message naming the proxy |
| Proxy scope | one `proxySession` for the app's own requests | every request and socket of the desktop process: provider requests, the live sockets, Deriv's socket, the alert webhooks |

What a live pass of [D] still has to settle: where the proxy form opens from, its size and layout, whether TradingView Desktop's Color theme has a checked System by default, and what it does with a failed test.

### 22.2 Tabs and windows: [D] from the bundle (stage 3, PR 11)

2026-12-15. Section [D] (LM3, TradingView Desktop measured live) was never taken, so this too is the app's bundle, read as sections 22 and 22.1 were: strings and style sheets in `Contents/Resources/app.asar`, read-only; the app wasn't launched. Nothing here was seen on screen. Colours are CSS variables in the bundle whose values weren't followed; the dark theme's were then measured live (section 35.5), the light theme's are (P).

| What | In the bundle | TradeCraft |
|---|---|---|
| Window | `frame: false`, `titleBarStyle: "hidden"`, `trafficLightPosition: {x: 11, y: 10}`; a new window is 1024 × 768; one opened from another is 34 px right and below it | the same place for the lights; a new window is 1024 × 768 (the first launch keeps 1280 × 800), 34 dp right and below the focused one |
| Strip | `--window-header-height` 34 px; `--darwin-controls-width` 76 px, none in full screen; the strip is the drag region | 34 dp, 76 dp left of the tabs on a Mac |
| A tab | `--tab-default-width` 250 px, shrinking, `min-width` 25 px; padding 0 8px 0 12px; top corners 4 px; a divider 1 × 16 px between tabs that are neither active nor hovered; the active tab has a fill of its own, an inactive one is transparent and filled on hover | 250 dp at most, 25 dp at least (48 dp (P) while its close button shows), the same padding, corners and divider |
| Link indicator | `.tab-link-indicator`: 3 px high in the tab's bottom row, radius 3 px, in the tag's colour | the same |
| Close button | on every tab, over a fade of the tab's fill 36 px wide (24 and 16 on narrower tabs); hidden on an inactive tab of the narrowest size | on the active tab and the tab under the pointer (P): a fade needs the fills, which weren't read |
| New tab | `--create-new-tab-button-width` 34 px, after the last tab, title "New tab" | the same |
| Windows' buttons | `.action-button` 50 px wide, the strip's height | three of 50 dp at the right on Windows |
| Tab menu | Duplicate tab `⌘U` · Reload tab `⌘R` · Copy link · Pin tab / Unpin tab · Detach tab · — · Customize tab title… · — · Move tab ▸ (tab groups) · Close `⌘W` · Close other tabs · Close tabs to the right · a "Tab linking" section | Duplicate tab `⌘U` · Detach tab · — · Close `⌘W` · Close other tabs · Close tabs to the right · Tab linking. No Reload, Copy link, Pin, Customize tab title or tab groups: unbuilt tools aren't shown |
| Tab linking | a row of nine colour tags (Red, Green, Blue, Yellow, Orange, Sky Blue, Grapes Purple, Rose, Purple); a click on the tab's own colour unlinks it; with a colour, four switches: Symbol, Interval, Time, Date range (Interval, Time and Date range only on chart tabs). A newly linked colour starts with Symbol on and the rest off | the same nine names and four switches, Symbol on at first; the tags' colours are those measured (35.5) |
| Crosshair | "Sync crosshair across windows", a checkbox in the app's settings window beside "Auto-fill broker credentials" | a switch of that name in the main menu's desktop rows (P for its place) |
| Keys | New tab `⌘T`, New window `⌘N`, Undo «closed tab» `⇧⌘T` (section 22); Close `⌘W`, Duplicate tab `⌘U`; `Ctrl` for `⌘` off the Mac (`CtrlOrCmd`) | the same |

What TradeCraft does differently, knowingly:

| Part | Difference | Reason |
|---|---|---|
| Tab linking | the nine tags are rows of the tab menu with a disc of their colour, and the four switches are rows under them | the bundle has a row of colour buttons; its sizes and the switches' look weren't read |
| Closing a tab with unsaved changes | "Close tab?" with "Close without saving" and "Save and close", as the bundle names them, and a sentence of ours. Enter is "Save and close", never the button that drops the changes; it is left out for a layout without a name, which can't be saved without asking for one, and Enter does nothing then. Asked only when no other tab shows the layout. Close other tabs and Close tabs to the right leave such a tab open | the bundle asks once for several tabs, with Cancel, "Close all" and Close; its sentence is "There are unsaved changes on your chart layout. You will lose them if you close the tab." |
| Closing a window or quitting with unsaved tabs | "Close tab?" with Cancel and "Close all" for a window (the red light, the strip's close button on Windows, Alt+F4); "Quit TradeCraft?" with Cancel and "Quit anyway" for a quit on a Mac (`⌘Q`, the Dock, a logout). Cancel is the default. Neither drops anything: an unsaved layout's working copy stays in `state.json` as its draft | "Close all" is the bundle's button for several tabs; "Quit anyway" and "Close anyway" are its buttons after a save that failed while quitting or closing a tab group, the nearest it has. The titles' and sentences' wording for a quit wasn't found in the bundle: (P) |
| A tab's title | the symbol, the change's arrow, the price, the change, then "/ " and the layout's name, 13 sp (35.5) | measured; no symbol logo |
| Close button | on the shown tab and the tab under the pointer | the bundle shows it on every tab over a fade of the tab's fill |
| A double click on the empty strip | nothing on a Mac | Gio v0.10.3 hands a press on the strip's empty part to AppKit's window drag and doesn't report the click; on Windows the system maximises |
| The Dock's icon with no window open | opens the last window again, as a second launch and New window do | the same as TradingView Desktop; the handler is added to Gio's application delegate (`nativewin.OnReopen`) |
| A window's title | its shown tab's layout's name | (P): the Mac's Window menu and the task bar list the windows by it |
| Sync crosshair across windows | a switch in the main menu, on at first | (P): its place in TradingView Desktop is the settings window, and its default wasn't seen |
| Reopen closed tab | also brings back the tabs of a closed window, one by one | the bundle has a separate "Reopen closed window" |

What a live pass of [D] still has to settle: the light theme's colours of the strip and with the window inactive; other tabs' fills; the close button's icon and hover fill; the active tab's shadow; what a drag of a tab looks like while it moves and when it leaves the strip; what ⌘T opens (TradingView opens a "New tab" page, TradeCraft a new layout: decision 14); whether closing the last tab closes the window; what is restored at launch; the switches' look.

---

## 23. The chart's Settings dialog (2026-12-08, 1280 × 800, CSS unless marked)

Found by `[data-name="series-properties-dialog"]`; its card is that element's parent. Colours are dark / light.

### 23.1 The header's button

| Element | Property | Value | How |
|---|---|---|---|
| `#header-toolbar-properties` | place | in the header's right group, between Quick search and Fullscreen mode; 38 × 38, as high as the header | CSS |
| | icon | an `svg` of 28 × 28 in the middle (5 from each edge); the drawing in it is 21 × 18 | CSS |
| | under the pointer | the bar buttons' fill: #222222, corners 6, 2 inside the box | CSS (`::before`) |
| | tooltip | `Settings`, no key | beh |
| | a click | opens the dialog on the section it was last on (`tradingview.properties_dialog.last_page_id`), Symbol the first time | beh |

### 23.2 The card

| Element | Property | Value | How |
|---|---|---|---|
| Card | size | 750 wide; as high as its head (68), the selected section and its foot (66); at most the window less 20 above and under (760 of 800), and the section scrolls inside it then | CSS |
| | place | in the window's middle when it opens. Its top then stays where it is for every section: a higher one grows the card downwards (1280 × 1400: the top at 419 for Symbol 562 high, Canvas 958 and Events 498). Only a section that would pass the window's bottom moves the top up, to 20 from the window's top at the least, and it stays there for a shorter section (1280 × 800, after the merge with the indicators' pull request, 05:55 UTC) | beh |
| | fill, corners | rgba(19, 19, 19, 0.85) over a blur / #ffffff; 20 | CSS |
| | shadow | the dialogs' (section 1.4) | CSS |
| | lines | none between the head, the sections and the foot, and none between the two columns | CSS |
| Head | | 68 high: the title 20 from the left and the top, in a line of 28; the close button 34 × 34, 17 from the top and the right | CSS |
| Title | text | `Settings`, 20 px / 28 px, 600, #b8b8b8 / #000000 | CSS |
| Page under the dialog | | not dimmed and in use: nothing covers it (`elementsFromPoint` beside the card is the page's own toolbar), a press beside the card leaves the dialog open, and the chart can be dragged with the dialog open (the review's pass, 05:47–05:55 UTC) | beh |

### 23.3 The sections' column (`[role=tablist]`, "square-vertical-tabs")

| Element | Property | Value | How |
|---|---|---|---|
| Column | box | 236 wide with padding 8 10 0 20: the tabs are 206 wide, 20 from the card's left, and start 8 under the head | CSS |
| Tabs | entries | Symbol, Status line, Scales and lines, Canvas, Trading, Alerts, Events (`id` symbol, legend, scales, canvas, trading, alerts, events) | DOM |
| A tab | box | 206 × 40, corners 8, padding 0 16 0 12 | CSS |
| | icon | a box of 28 × 28, 12 from the tab's left, with 4 after it | CSS |
| | label | 14 px / 18 px, 400; the selected one's 600 | CSS |
| | at rest | no fill; text and icon #b8b8b8 / #000000 | CSS |
| | selected | fill #222222 / #f2f2f2; text and icon #ffffff / #000000 | CSS |
| | under the pointer | the selected one's fill and colour | beh |

### 23.4 A section's settings

The section is an inline grid of two columns in a box with padding 16 20 16 10, which starts where the sections' column ends: the settings are from 246 to 730 of the card (484 wide), and the first row is 16 under the head. The first column is as wide as its widest cell, the second has the rest.

| Element | Property | Value | How |
|---|---|---|---|
| Heading of a part | row | across both columns, 32 high | CSS |
| | text | 11 px, 400, capitals (`text-transform: uppercase`), #8c8c8c / #707070, in the row's middle | CSS |
| Row | height | 50: padding 8 above and under a control of 34 | CSS |
| | first cell | the label, or a checkbox with its label, with 20 of padding at its right: the controls start 20 after the widest label of the section | CSS |
| | label | 14 px, 400, #b8b8b8 / #000000, in the middle of the 34 | CSS |
| A row that is only a checkbox | | across both columns | CSS |
| Between two parts | | an empty row of 16 | CSS |
| Hint under a row | text | 13 px / 18 px, #8c8c8c / #707070 | CSS |
| Checkbox | box | 18 × 18, corners 3; its label 8 after it, 14 px | CSS |
| | on | fill and line #f2f2f2 / #222222; the tick is a stroke of 2 in #222222 / #ffffff through (1, 4), (4, 7), (10, 1) of a box of 11 × 9 that is 3.5 from the checkbox's left and 4.5 from its top | CSS |
| | off | no fill, a line of 1 in #f2f2f2 / #222222 | CSS |
| | under the pointer | as at rest | beh |
| Select | box | 34 high, 100, 150 or 180 wide by what it holds; line 1 px #303030 / #ebebeb, corners 8; under the pointer the line is #808080 / #a8a8a8 | CSS |
| | text | 14 px / 18 px, 8 from the left edge; a caret of 18 in a box of 20 × 28, 3 from the right edge, #8c8c8c / #707070 | CSS |
| | disabled | text #555555 / #707070 | CSS |
| | list | opens under the select, or over it when there is no room: a card with corners 10, rows of 32 | CSS |
| Number | box | 100 × 34, line 1 px #303030 / #ebebeb, corners 8; under the pointer #707070 / #a8a8a8, and two step buttons of 22 × 14 at its right; with the focus a ring of 2 in #2962ff | CSS |
| | text | 14 px, `inputmode="numeric"` | CSS |
| | unit | `%` or `bars`, 14 px, #b8b8b8 / #000000, 9 after the box | CSS |
| Colour button | box | 34 × 34 (75 wide with a line's thickness), line 1 px #555555 / #dbdbdb, corners 6; the swatch 24 × 24 with corners 3 | CSS |

### 23.5 The foot

| Element | Property | Value | How |
|---|---|---|---|
| Foot | box | 66 high: padding 16 20 | CSS |
| `Template` (`[data-name="theme-select"]`) | box | a select of 100 × 34 at the left | CSS |
| | list | `Apply defaults`, `Save as…`: a card of 120.67 × 76 with corners 10, right over the button, rows of 32 with 14 px text | beh |
| `Cancel` (`name="cancel"`) | | 73.88 × 34, line 1 px #ffffff / #000000 and text of that colour, corners 8, padding 0 11 | CSS |
| `Ok` (`name="submit"`) | | 44.41 × 34, fill #f2f2f2 / #222222, text #000000 / #ffffff, corners 8; 12 after Cancel and 20 from the card's right | CSS |

### 23.6 What it does (beh)

| Action | Result |
|---|---|
| A checkbox or a select is changed | the chart shows it at once, while the dialog is open |
| A number is typed | nothing changes while it is typed. When the field is left, or at Enter, the number is taken: `70` becomes `50`, an empty field goes back to the number it had. A point isn't accepted (`12.5` types as `125`). Top 50 and Bottom 50 are both taken: the scale becomes −16,046,614 to 16,081,717 and the prices a flat line |
| `Cancel` | the dialog closes and the chart is as it was when the dialog opened, also after Apply defaults |
| `Ok` | the dialog closes and the changes stay |
| The close button | the changes stay |
| Esc | the dialog closes and the changes stay. With a list open (Template's, a select's) Esc closes only the list. In a number field that was typed in, the first Esc drops what was typed, without applying it, and leaves the field; the second closes the dialog |
| Enter | closes nothing. In a number field it takes the number; on a checkbox it does nothing (Space flips it); on a section's tab it selects the section. With the close button holding the focus, as it does when the dialog opens, Enter presses that button |
| Tab | the sections' column is one stop (a roving tabindex) |
| A press beside the card | the dialog stays open |
| Template › Apply defaults | every section is back at its defaults at once, with no question; the dialog stays open, and Cancel still puts back what was there before |
| The dialog opened again | on the section it was closed on |

### 23.7 The sections' rows

Controls: ☑ a checkbox ticked at the start, ☐ one that isn't, [x] a select showing x, (n) a number, ■ a colour button.

| Section | Part | Rows |
|---|---|---|
| Symbol | Candles | ☐ Color bars based on previous close · ☑ Body ■■ · ☑ Borders ■■ · ☑ Wick ■■ |
| | Data modification | Precision [Default] · Timezone [UTC] (99 entries: UTC, Exchange, then the zones as `(UTC-10) Honolulu`) |
| Status line | Instrument | ☑ Logo · ☑ Title [Name] · ☑ Open market status · ☑ Chart values · ☑ Bar change values · ☐ Volume · ☐ Last day change values · ☑ Buy/sell buttons (hint: Displays buy and sell buttons directly on the chart) |
| | Indicators | ☑ Titles, under it ☑ Inputs · ☑ Values · ☑ Background |
| Scales and lines | Price Scale | Currency and Unit [Visible on mouse over] · Scale modes (A and L) [Visible on mouse over] · ☐ Lock price to bar ratio (n, disabled) · Scales placement [Auto] |
| | Price labels & lines | ☑ No overlapping labels · ☑ Plus button · ☑ Countdown to bar close · Symbol [Value, Line] ■ [Value according to scale] · Indicators and financials [Value] · High and low [Hidden] ■ · Bid and ask [Hidden] ■■ |
| | Time Scale | ☑ Day of week on labels · Date format [Mon 29 Sep '97] · Time hours format [24-hours] · ☐ Save chart left edge position when changing interval |
| Canvas | Chart basic styles | Background [Solid] ■ · ☑ Vertical grid lines ■ · ☑ Horizontal grid lines ■ · Cursor lines ■ · Watermark [Replay mode] ■ |
| | Scales | Text ■ [12] · Lines ■ |
| | Buttons | Navigation [Visible on mouse over] · Pane [Visible on mouse over] |
| | Margins | Top (10) % · Bottom (8) % · Right (10) bars |
| Trading | general | ☑ Buy/sell buttons · ☐ One-click trading · ☐ Execution sound [Alarm Clock] · ☐ Show only rejection notifications |
| | appearance | ☑ Positions and orders, under it ☑ Reverse position button and Trading controls [Visible on mouse over] · ☑ Project order for market orders · ☑ Profit and loss value, under it ☑ Positions [Money] and ☑ Brackets [Money] · ☑ Execution marks, under it ☐ Execution labels · ☑ Extended price lines across the entire chart width · Order and position alignment [Right] · ☐ Orders, executions, and positions in chart snapshots |
| Alerts | Chart line visibility | ☑ Alert lines ■ · ☑ Only active alerts |
| | Notifications | ☑ Alert volume · ☑ Automatically hide toasts |
| Events | Events | ☐ Ideas [All ideas] · ☑ Economic events, under it ☑ Only future events and ☐ Events breaks ■ · ☑ Latest news · ☐ News notification |

### 23.8 The margins (Ruling 1b-AC)

| What | Seen | How |
|---|---|---|
| Top 10, Bottom 8 | with the highest price in view at 87,395.67 and the lowest at 40,832.87, the scale showed 36,282.13 to 93,084.10 in a pane of 691 px: 10.0% of the pane's height above the highest and 8.0% under the lowest (0.1001 and 0.0801 of the scale's span of 56,801.97) | `getVisiblePriceRange` |
| Top 0, Bottom 0 | 40,832.87 to 87,395.67: the prices from edge to edge | the same |
| Top 20 | 20.0% above | the same |
| The fields | take whole numbers when they are left or at Enter; under 0 becomes 0 and over 50 becomes 50, for Top and for Bottom; a point isn't accepted and an empty field goes back to the number it had (section 23.6) | beh |

So the margins are Lightweight Charts' `scaleMargins` in percent, 0.10 and 0.08 at the start where the library's own are 0.2 and 0.1. TradeCraft's chart has them as its default from this pass on (`chart.DefaultMargins`), and both the desktop app and today's browser version read `settings.look.marginTop` and `settings.look.marginBottom` by the same rule: a whole number from 0 to 50, anything else the default. Both take 50 and 50, where the prices are one line, as on TradingView.

### 23.9 TradeCraft's dialog, and what it leaves out

It has TradingView's form and sizes with the sections and rows that TradeCraft has a setting for. A row is there only if it does something today.

| Section | Part | Row | Saved as |
|---|---|---|---|
| Symbol | Data modification | Timezone [UTC, (UTC+5:30) Local time] | `settings.utc` |
| | | Bars to load per chart (number, 200 to 50000) | `settings.bars` |
| Status line | Instrument | ☐ Volume: the bar's volume at the end of the legend's line of prices, `Vol 6.97 K`, as `legendProperties.showVolume` | `settings.look.legendVolume` |
| Canvas | Chart basic styles | ☑ Vertical grid lines · ☑ Horizontal grid lines | `settings.look.grid`: both, vert, horz, none |
| | Margins | Top (10) % · Bottom (8) % | `settings.look.marginTop`, `settings.look.marginBottom` |

Left out, with the reason:

| Section or row | Reason |
|---|---|
| Symbol › Candles: Color bars based on previous close, Body, Borders, Wick and their colours | the Go chart draws candles one way so far. Today's browser version has `look.up`, `look.down`, `look.borders` and `look.wicks`; they stay in the state untouched and come with the chart styles of stage 2, with the colour popup of the indicators' pull request |
| Symbol › Precision | a price's decimals come from the bars' prices (29.1); there is nothing to choose yet |
| Timezone: Exchange and the 97 zones | the time axis has UTC and the local time, as the clock's menu has (section 9.1) |
| Status line: Logo, Title, Open market status, Chart values, Bar change values, Last day change values, Buy/sell buttons; Indicators: Titles, Inputs, Values, Background | the legend has no switch for any of them yet. The volume bars and the `Vol` row are the Volume indicator's, as on TradingView: the legend's row hides or removes them, and this dialog leaves `settings.volume` alone |
| Scales and lines, the whole section | none of its rows has something to switch in 1b: the scale's menus, the plus button, the lines of the last price, of high and low and of bid and ask, and the time axis' formats are stage 2's price-scale work; the countdown is always shown |
| Canvas: Background, the grid lines' colours, Cursor lines, Watermark; Scales: Text, Lines; Buttons: Navigation, Pane | colours need the colour popup; the rest has nothing to switch yet. `look.bg` stays in the state untouched |
| Canvas › Margins › Right (bars) | the space after the last bar is 10 bars, TradingView's default; there is no setting for it yet |
| Trading, Alerts, Events | TradeCraft has no trading on the chart, and its alerts and events are stage 4's |
| Template › Save as… | there are no templates to save to |

What differs in the rows it has:

| Part | Difference | Reason |
|---|---|---|
| Bars to load per chart | TradeCraft's own row; TradingView has none. It isn't shown on the chart until the changes are kept | it is how much history a chart loads from the free data sources, and each change loads the chart again |
| Under the sections | `Everything you save is in <folder>.` in the hints' text style, 13 sp in lines of 18 | TradeCraft's own line: the browser version's Settings says where the data is |
| Section icons | our own drawings; Symbol has the candles of the chart-type menu | TradingView's are its artwork |
| Bars to load per chart | the number is taken as the margins' are (left or Enter, 200 to 50000, an empty field back to its number) | TradingView's rule for a number field |
| Tab | goes on from the dialog's last button into the window under it, and comes back | the dialog isn't modal, so that the window stays in use; whether TradingView keeps Tab inside wasn't tried |
| Shortcuts | a letter or a digit typed while the dialog is open opens nothing | no shortcut while a popup is open (departures table); TradingView's wasn't tried |
| A disabled checkbox | (P) the box and its tick at half strength over the card, the label in the disabled text colour | TradingView's wasn't seen; no checkbox of this dialog is ever disabled |
| Card | can't be dragged by its head | no dialog of the kit can yet |
| Template's list | opens under the button | the kit's lists open under their button when there is room |
| The section it opens on | the one it was last on in this run, Symbol after a start | TradingView keeps it in the browser's storage |
| Cancel and Ok | the kit's dialog buttons, with 16 sp text and 12 dp at the label's sides; this dialog's have 14 px and 11 | the kit has one size for every dialog's buttons, from section 1.5 |

---

## 24. Drawing toolbar

2026-12-08, 11:38–12:11 UTC, for stage 2. Chrome 158 through the Playwright tools, 1280 × 800, pixel ratio 1, not signed in, `https://www.tradingview.com/chart/?symbol=BINANCE%3ABTCUSDT&interval=D`, dark and then light with `&theme=light` and back with `&theme=dark`. **CSS** rows are `getBoundingClientRect` and `getComputedStyle`; **canvas** rows were read from the page's own drawing calls (`fill`, `stroke`, `fillRect`, `strokeRect`, `fillText` of `CanvasRenderingContext2D` wrapped through the page and read back, as in "Colours"), so a length is the number the page drew with, in CSS px; **beh** is a click, a drag or a key. Colour pairs are dark / light.

A visitor without an account can open every flyout, star a tool, switch the cursor, use Measure and Zoom in and flip the toggles. Picking a drawing tool opens a sign-up card instead of arming it, so section 25 was measured on TradingView's chart widget. On this page the pane's canvas is at 56, 42, 794 × 691, the price axis at 850, 42, 80 wide and the time axis at 56, 733, 28 high.

Left as found: the magnet off with Strong as its stored mode, Keep drawing, Lock and Hide off, the Cross cursor, no favourite. `localStorage` at the end had the 37 keys it began with; two timestamps differed, and two values the page rewrites on every load (`shortName` in the series properties, `outOfSession.available` in the sessions). The favourites' two keys, which a star creates, were removed.

### 24.1 Column (CSS)

| Part | Measure |
|---|---|
| Column | `.layout__area--left`, 0, 42, 52 × 758; fill #000 / #fff; radius 0 4px 0 0 |
| Button | 52 × 38, no gap between buttons; icon 28 × 28 at x 12 and 5 below the button's top, `viewBox` 0 0 28 28, in #b8b8b8 / #000 |
| First group | 6 px of padding above and below; the group buttons at y 48, 86, 124, 162, 200, 238, 276, 314 |
| Order of the first group | Cursors, Trend tools, Gann and Fibonacci tools, Patterns, Forecasting and measurement tools, Geometric shapes, Annotation tools, Icons |
| Separator | a line 36 × 1 at x 8 at the top of each later group, #303030 / #ebebeb, 6 px above the group's first button; the group ends 6 px under its last button |
| Second group | line at y 358; AI range 365, Measure 403, Zoom in 441; Zoom out at 479 while there is a zoom to step back from, which moves everything below it down by 38. In a window 600 px wide or less AI range isn't there and the rest moves up by 38: Measure 365, Zoom in 403, Magnet 454, Remove 619 (2026-12-09, the comparison of 24.11) |
| Third group | line at y 485; Magnet 492, Keep drawing 530, Lock 568, Hide 606 |
| Fourth group | line at y 650; Remove 657 |
| Bottom | empty: the last group (26 high at y 774) has no button. The visitor's page has no Object tree or favourites button in this column |
| Flyout arrow | a strip 11 × 34 at x 41, 2 below the button's top, radius 4px 0 0 4px, on the eight groups and on Magnet, Lock, Hide and Remove; opacity 0 until the pointer is on the button. Chevron 4 × 7 at x 44.5 in #8c8c8c / #000, which moves 1 px right while the pointer is on the strip. Read again by pixel on 2026-12-09 (the comparison of 24.11): 4 × 6, x 44 to 47 and y 16 to 21 below the button's top, its brightest pixel #696969 in the dark theme |

### 24.2 A button's states (CSS, the button's `::before`: 34 × 34 at x 9 and 2 below the button's top, radius 6px)

| State | Square | Icon |
|---|---|---|
| Rest | none | #b8b8b8 / #000 |
| Under the pointer | #222222 / #f2f2f2 | same |
| The armed tool, and the cursor while no tool is armed (`isActive`) | #303030 / #ebebeb | same |
| That button under the pointer, and pressed | #464646 / #dbdbdb | same |
| A group whose flyout is open | #303030 / #ebebeb, and its arrow strip #222222 / #f2f2f2 | same |
| A toggle that is on (Magnet, Keep drawing, Lock, Hide; `aria-pressed="true"`) | #f2f2f2 / #222222 | #000 / #fff |
| That toggle under the pointer | #dbdbdb / #464646 | #000 / #fff |
| The arrow strip under the pointer | the strip's own fill #222222 / #f2f2f2, and only the strip (x 41 to 51): the button's square stays as it was, #303030 on an active button (2026-12-09, the comparison of 24.11) | chevron as above |

Seen by clicking (beh): Measure and Zoom in take the active square while armed and the Cross button gets it back after the second click or Esc. A group button shows the tool last picked from its flyout, name and icon (Cross became Dot, Arrow and so on). Lock's label becomes "Unlock drawings and indicators" and Hide's "Show all drawings" while on.

### 24.3 Tooltips (CSS)

The tooltip of §1.4 and §15.1, to the right of the column: its left edge at x 56 (4 px from the column), 24 high, centred on the button's height, with the 4 × 12 ear on its left edge. Body #303030 / #222222, text #f2f2f2. The delay wasn't measured again (§1.4: 503 ms cold, none from button to button).

| Button | Text | Keys | Width |
|---|---|---|---|
| Group buttons at first load | Cross, Trendline, Fib retracement, XABCD pattern, Long position, Brush, Text, Icon | Trendline has a ⇧ box and a hint after it (the toolbar spec, 1.1) | 53, 361, 114, 110, 100, 53, 43, 44 |
| Their arrows | Cursors, Trend tools, Gann and Fibonacci tools, Patterns, Forecasting and measurement tools, Geometric shapes, Annotation tools, Icons | | 65, 86, 171, 69, 235, 128, 117, 50 |
| AI range | AI range | | 68 |
| Measure | Measure | ⇧, "+", then the words "Click on the chart" | 231 |
| Zoom in, Zoom out | Zoom in, Zoom out | | 67, 76 |
| Magnet | a sentence on two lines (the toolbar spec, 1.1; the app writes its own) | ⌘ | 420 × 42 |
| Magnet's arrow | Magnets | | 70 |
| Keep drawing | Keep drawing | | 100 |
| Lock, its arrow | Lock drawings and indicators; Lock options | | 194, 95 |
| Hide, its arrow | Hide all drawings; Hide options | ⌘ + ⌥ + H | 233, 95 |
| Remove, its arrow | Remove objects; Remove options | | 114, 115 |

### 24.4 Flyouts (CSS)

| Part | Measure |
|---|---|
| Card | the menu surface of §1.4 (glass rgba(19, 19, 19, 0.75) / #fff, radius 6px, the three-layer shadow); read again on 2026-12-09 (the comparison of 24.11): `menuCard` and its `::before` have radius 10px in both themes now, and the dark glass, `blur(11px) saturate(0.25)`, shows #101010 to #161616 over the chart (the app's FlyoutBg); the header's menus weren't read again; left edge at x 53; top 6 above its button's top, moved up as far as needed for the card to end at the window's bottom |
| Width | as wide as its widest row: Cursors 268, Trend tools 283, Gann and Fibonacci 293, Patterns 358, Forecasting and measurement 294, Geometric shapes 239, Annotation 191, Icons 354, Magnets 207, Lock 126, Hide 193, Remove 295 |
| Padding | 6 px above and below; rows 6 px in from the card's sides |
| Section header | 24 high; text at 8 px from the row's left, 11px/16px, upper case, letter-spacing 0.4px, #8c8c8c / #707070. Every section has one, "Lines" too |
| Tool row | 40 high, radius 6px; icon 28 × 28 at 4 px from the row's left and 6 from its top; name 4 px after the icon, 14px/18px, #b8b8b8 / #000 |
| Row's right end | shortcut 12px/16px in #8c8c8c / #707070 with a space between keys ("⌥ T", "⌥ ⇧ R"), then 4 px, a help button 18 × 18, 4 px, a star button 24 × 24 that ends 6 px from the row's right; at least 24 px between the name and this cluster |
| Row under the pointer | fill #222222 / #f2f2f2 |
| Picked row (the current cursor, the magnet's mode while the magnet is on) | fill #f2f2f2 / #222222, name and icon #000 / #fff |
| Line between sections | a block 13 high with a 1 px line in its middle, #303030 / #ebebeb, as wide as the rows |
| Text row (Lock, Hide and Remove's rows; a row with a switch) | 32 high, name at 8 px from the row's left |
| Switch | the 38 × 20 switch of §1.5, 8 px from the row's right; on: track #f2f2f2 / #222222, thumb #222222 / #fff |

Rows, in order, with "—" for a line between sections and the section headers in capitals:

| Flyout | Rows |
|---|---|
| Cursors | Cross, Horizontal cursor, Vertical cursor, Dot, Arrow, Demonstration, Magic — Eraser — switch "Values tooltip on long press" (on) |
| Trend tools | LINES Trendline ⌥T, Ray, Info line, Extended line, Trend angle, Horizontal line ⌥H, Horizontal ray ⌥J, Vertical line ⌥V, Crossline ⌥C — CHANNELS Parallel channel, Regression trend, Flat top/bottom, Disjoint channel — PITCHFORKS Pitchfork, Schiff pitchfork, Modified Schiff pitchfork, Inside pitchfork |
| Gann and Fibonacci tools | FIBONACCI Fib retracement ⌥F, Trend-based fib extension, Fib channel, Fib time zone, Fib speed resistance fan, Trend-based fib time, Fib circles, Fib spiral, Fib speed resistance arcs, Fib wedge, Pitchfan — GANN Gann box, Gann square fixed, Gann square, Gann fan |
| Patterns | CHART PATTERNS XABCD pattern, Cypher pattern, Head and shoulders, ABCD pattern, Triangle pattern, Three drives pattern — ELLIOTT WAVES the five Elliott rows of the toolbar spec, 1.5 — CYCLES Cyclic lines, Time cycles, Sine line |
| Forecasting and measurement tools | FORECASTING Long position, Short position, Position forecast, Bars pattern, Ghost feed, Sector — VOLUME-BASED Anchored VWAP, Fixed range volume profile, Anchored volume profile — MEASURERS Price range, Date range, Date and price range |
| Geometric shapes | BRUSHES Brush, Highlighter — ARROWS Arrow marker, Arrow, Arrow mark up, Arrow mark down — SHAPES Rectangle ⌥⇧R, Rotated rectangle, Path, Circle, Ellipse, Polyline, Triangle, Arc, Curve, Double curve |
| Annotation tools | TEXT AND NOTES Text, Note, Price note, Pin, Table, Callout, Comment, Price label, Signpost, Flag mark — CONTENT Image, Post, Idea |
| Icons | a strip of 8 category buttons; a header per category, 30 high, 11px upper case, letter-spacing 0.4px, rgb(128, 128, 128), text 18 px in; emoji 24 × 24 in 9 columns 37.4 apart and rows 38 apart; tabs Emojis, Stickers, Icons at the bottom in 16px/24px, the picked one #2962ff |
| Magnets | Weak magnet, Strong magnet (40 px rows with an icon) — switch "Snap to indicators" (off) |
| Lock options | Lock drawings, Lock indicators, Lock all |
| Hide options | Hide drawings, Hide indicators, Hide positions and orders, Hide all |
| Remove options | Remove 0 drawings, Remove 1 indicator, Remove 0 drawings & 1 indicator — switch "Always remove locked drawings" (off). The counts are live |

The Cursors rows have a star and no help button; the Magnets, Lock, Hide and Remove rows have neither.

### 24.5 Favourites (CSS, beh)

| Part | Measure |
|---|---|
| Star at rest | hidden; shown (opacity 1) while the pointer is on its row; icon 18 × 18, #8c8c8c / #707070 |
| Star under the pointer | a 24 × 24 box, radius 4px, #464646 / #dbdbdb, icon #b8b8b8 / #000; tooltip "Add to favorites", 114 × 24, above the star |
| Star that is on | stays shown, #f2f2f2 in the dark theme; tooltip "Remove from favorites". A click doesn't close the flyout |
| Help button | 18 × 18, #555555 / #b8b8b8, #8c8c8c under the pointer in the dark theme; tooltip "Click here to learn more" |
| Favourites bar | shows with the first star, without an account: at 640, 99 (its left edge on the window's middle), 38 high; a 24 px grip (2 × 3 dots, 8 × 12, #555555, cursor `grab`) and 38 px per tool; fill #131313 in the dark theme, radius 6px, shadow `0 0 2px #000, 0 3px 9px #000`. Light wasn't read here; the selected-drawing toolbar, the same component, is #fff with `0 0 2px #dbdbdb, 0 3px 9px #ebebeb` (25.2) |
| A tool on the bar | 38 × 38, icon 28; under the pointer a 34 × 34 square #222222, radius 2px; tooltip the tool's name, above |
| No favourite left | the bar hides |

### 24.6 Measure (canvas; the same in both themes unless marked)

| Part | Measure |
|---|---|
| Start | a click on the ruler button, or ⇧ + click on the chart, which is the first point. The button is active while armed |
| Clicks | the first sets a corner, the box follows the pointer, the second freezes it and the Cross cursor is active again; the next click anywhere removes it. Esc while armed disarms, and Esc after the first click removes the box |
| Points | x on a bar's middle (the nearest bar), y where the pointer is |
| Box, upward | `fillRect` rgba(41, 98, 255, 0.2) |
| Arrows, upward | #1e53e5, 1 px, round ends and joins: one across the box's middle height from the first point's side to the second's, one up the box's middle from the first price to the second, each with a head of two 7 px strokes (5 px back and 5 px to each side) |
| Label, upward | a box filled #2962ff, radius 4, as wide as the box, or its widest line plus 18 px when that is more (200 × 70 over a 199 px box; 222 wide over a 181 px box), centred on the box's middle, 10 px above the box; three lines in white 12px, centred, 20 px apart, the first 15.5 below the label's top |
| Label's lines | price change, percent in brackets and ticks ("12,348.26 (20.75%) 1,234,826"); bars and time ("33 bars, 33d"); volume ("Vol 528.92 K") |
| Downward | box rgba(247, 82, 95, 0.2), arrows and label #f7525f; the label is 10 px under the box; the numbers carry a minus sign (U+2212) |
| Price axis | a band rgba(41, 98, 255, 0.25) across the axis between the two prices, and a label on each price: #2962ff, from x 1 to 75, 17 high, right corners radius 2, white 12px text at x 9. Blue for a downward measure too |
| Time axis | a band of the same colour between the two times, and a label on each: #2962ff, 24 high from the axis's top, bottom corners radius 2, its text with 9 px on each side, centred on the bar ("Fri 18 Sep '26") |

### 24.7 Zoom in and Zoom out (canvas, beh)

| Part | Measure |
|---|---|
| Armed | the button is active; the chart's CSS cursor is `zoom-in`; Esc disarms |
| Box | after the first click: `fillRect` rgba(41, 98, 255, 0.3) and `strokeRect` rgba(41, 98, 255, 0.8), 1 px; its sides on bars' middles, its top and bottom where the pointer is. The same in both themes |
| Second click | the time range and the price range become the box's (132 days and 36,282–93,084 became 33 days and 57,888–77,973); the Cross cursor is active again |
| Zoom out | a button under Zoom in while a zoom can be undone; a click restores the range before the zoom and the button goes |
| Undo | the top bar's Undo reads "Undo zoom"; ⌘Z restores the range and removes the Zoom out button, ⌘Y zooms again, ⌘⇧Z does nothing |

### 24.8 Cursor modes (CSS cursor of the pane, canvas)

| Mode | Pointer | Crosshair lines |
|---|---|---|
| Cross | `crosshair` | both |
| Dot | TradingView's own dot image | both |
| Arrow | `default` | none |
| Horizontal cursor | its own image | the horizontal one only |
| Vertical cursor | its own image | the vertical one only |
| Demonstration | `default`, with a disc of radius 17 at the pointer, rgba(242, 54, 69, 0.25) | both |
| Magic | its own image | both |
| Eraser | its own image | both |

The crosshair's lines are #9c9c9c, 1 px, with a dash of 5 and a gap of 6 px at pixel ratio 1; the vertical one is on a bar's middle. Its labels on the axes are #303030 / #000, the price one 21 high. Cross, Dot, Arrow and the horizontal and vertical cursors are kept in `localStorage` (`tradingview.chart.cursorPreference`); Demonstration, Magic and Eraser aren't. The "+" button at the pane's right edge, level with the pointer: a 21 × 21 box #303030 with left corners radius 2, a white 8 × 8 plus of 1 px strokes inside a white 1 px ring of radius 7. Under the pointer the box is #636363 / #555555 with the CSS cursor `pointer`, and a click opens a menu (30.12).

### 24.9 Magnet, Keep drawing, Lock, Hide and Remove (beh, `localStorage`)

| Control | Seen |
|---|---|
| Magnet button | toggles the magnet and keeps the mode; `tradingview.drawings` holds `magnet` and `magnetMode` (0 weak, 1 strong; found as 1) |
| Weak magnet, Strong magnet rows | a click turns the magnet on in that mode and closes the menu; the row is the picked row while the magnet is on, neither is while it is off. The button's icon differs between the modes |
| Keep drawing | `stayInDrawingMode` in the same key |
| Lock, Hide | the button toggles; the menu's rows choose what the toggle covers (`tradingview.ChartToolsLockMode`, `tradingview.ChartToolsHideMode`, found as `all` and `drawings`) |
| On drawings | not seen: a visitor can't draw here, and the widget has none of these buttons |

### 24.10 The axes: drag and double-click (beh, on this page)

| Action | Seen |
|---|---|
| Pointer over the price axis | CSS cursor `ns-resize` |
| Drag on the price axis | the price range grows or shrinks about its middle and auto-scale goes off. From a press 433 px above the axis's bottom, 100 px down made the range 1.2123 times as large and 50 px up from the same press 0.9195 times: the factor is (s + 0.2 (H − 1)) / (y + 0.2 (H − 1)) with s and y the press's and the pointer's heights above the axis's bottom and H the axis's 691 px. The Undo button reads "Undo scale price" |
| Double-click on the price axis | auto-scale on again, the range as before the drag |
| Drag on the time axis | the bar spacing changes about the chart's right edge: 5.970 became 7.297 after 100 px left from a press 344 px into the pane, and 7.297 became 6.486 after 50 px right from the same place: the spacing times (W − x) / (W − s), with s and x the press's and the pointer's distances from the pane's left edge and W the pane's 794 px. The right offset stayed 10 bars. The Undo button's label didn't change |
| Double-click on the time axis | bar spacing 6 and the right offset 10 |

### 24.11 The drawing column beside tradingview.com

Stage 2, PR 3 (Tasks D19 to D27). Compared on 2026-12-09, 11:44–12:00 UTC (Chrome through the Playwright tools, 1280 × 800, not signed in, both themes; TradeCraft at 1455f56). What was compared:

| State | Compare |
|---|---|
| The column at rest | x, y and size of each button against 24.1 (the app's: 48, 86, …; Measure at 289, Magnet at 378, Remove at 543, with Patterns, Icons and AI range left out); the separators' places and colour; the column's fill and its rounded top right corner; the icons by eye |
| A button under the pointer, its strip under the pointer | the square's and the strip's fills (24.2), the chevron's place and its 1 px move, the tooltip's place (x 56, centred) and size |
| The Trend tools flyout | the card's place (x 53, 6 above the button) and width, the header, row and line heights, the shortcut's place and colour |
| The Cursors flyout | the picked row's fill and text colour |
| The Magnets menu | the rows with their icons; the picked row |
| The Remove menu | the text rows (32 high, name 8 in), the counts' wording, the switch's place and colours |

Differences that stay, and why:

| Difference | Reason |
|---|---|
| Flyouts list only the tools that are built, and the column has no Patterns, Icons or AI range button | the design: no tool that doesn't work; AI range needs TradingView's services |
| No star and no help button on a row, no favourites bar, no Object tree | stage 7; the help button opens TradingView's pages |
| A flyout row has the button's tooltip with a plain-words description; so does every column button | the owner's decision (design, "UI building blocks") |
| The magnet's tooltip is our sentence; Keep drawing, Lock, Hide and Remove have a description line | our words, TradingView's are its own |
| Lock has no menu; Hide's menu has no "Hide positions and orders"; the Magnets menu has no "Snap to indicators" | overview decision 8; the app has no positions or orders; stage 7 |
| Lock keeps TradingView's name "Lock drawings and indicators" but locks the drawings only, and its description says so | TradingView's Lock covers indicators in its mode "all" (24.9); nothing moves an indicator in the app yet |
| The Dot and the Eraser are drawn by the chart, the line cursors keep the system's crosshair | TradingView's pointers are its own images |
| The Cursors flyout has no Demonstration and Magic | stage 7 |
| Measure, Zoom in and Zoom out have no button yet, so Magnet is at 137 and Remove at 302 on this branch | they come with their tools (PR 6); the other groups and AI range with stage 7 |
| The dark flyout is flat #131313, where TradingView's glass blurs what is under it (#101010 to #161616 over the chart) | Gio has no backdrop blur |
| In the light theme the pixel just left of a flyout, on the column's gap, reads #d9d9d9 where TradingView's reads #eeeeee | the kit's shadow is black at an alpha worked out over the window's background (`kit/shadow.go`), so over the gap's page colour its 2 dp edge comes out darker; a change of the shadow is one for every card of the kit |
| The strip's chevron is brighter: its brightest pixel is #858585 in the dark theme, TradingView's #696969 | both are drawn in #8c8c8c (24.1, ToolChevron); TradingView's SVG line falls across pixel rows, so none is covered by more than about three quarters, where the kit's 1 dp line lies on whole pixels. Dimming the colour to match one pixel's reading would make the line itself another colour than measured |
| Short tooltips are 1 to 2 dp narrower ("Cursors" 64 against 65, "Hide options" 93 against 95) | the font: Inter, where tradingview.com has the system's (15.3) |

---

## 25. Drawing tools

2026-12-08, 11:50–12:08 UTC, for stage 2. tradingview.com's chart page arms no drawing tool for a visitor (section 24), so the tools were measured on TradingView's chart widget, as sections 17 and 18 were: `https://s.tradingview.com/widgetembed/?symbol=BINANCE%3ABTCUSDT&interval=D&theme=dark&style=1&hide_side_toolbar=0&withdateranges=1&allow_symbol_change=1`, and the same with `theme=light`. Chrome through the Playwright tools, 1280 × 800, not signed in. It is the chart page's engine with the page's drawing column (the eight groups, Measure, Zoom in and Magnet; no AI range, Keep drawing, Lock, Hide or Remove), and the canvases are drawn at ratio 2. The pane was 1144 × 689, the bars 6 px apart.

Every length is **canvas**: the page's own drawing calls read back, in CSS px. Colours are dark / light where they differ; a "pane" colour is the chart's background (#000 / #fff). Points were clicked with the magnet off. The widget keeps no drawing over a reload, which is how the chart was emptied; its `localStorage` was put back to the copy taken at the start (four keys it had added were removed).

Not measured here: the right-click menu on a drawing and on the chart (the widget opens none, and the page has no drawing to click; the chart's own menu is in section 10 and the drawing's rows in the toolbar spec, section 2), Keep drawing, Lock all, Hide all and Remove acting on drawings, the Eraser removing a drawing, the Demonstration cursor's stroke, and anything a signed-in page adds.

### 25.1 Placing, selecting and editing (beh)

| What | Seen |
|---|---|
| Clicks | each point is a click, not a press-and-drag. Pressing and dragging with a tool armed sets the first point at the press, shows the preview during the drag and leaves the tool waiting for the next click; the chart doesn't pan. The wheel still zooms and the tool stays armed |
| A point's place | x on the nearest bar's middle, always; y where the pointer is unless the magnet moves it |
| Preview | after the first click the drawing is drawn to the pointer as it will be, with a handle on the points already set and the axis feedback of 25.3 for the set points and the pointer |
| After the last click | the Cross cursor is active again, the drawing is selected and its toolbar shows |
| Esc | with a tool armed: the Cross cursor. After a first click: the drawing in progress goes and the Cross cursor is active. With a drawing selected: nothing selected |
| Click on a drawing | selects it; CSS cursor `pointer` over a body, `default` over a round handle, `ns-resize` over a square handle on a top or bottom edge |
| Drag | a body moves the drawing (both points by the same bars and price); a handle moves its point |
| Drag of a body on a log scale (2026-12-09, BTCUSDT, weekly bars) | a Trendline's points both moved by the same distance on screen, so each price was multiplied by the same factor, 1.5733: 25,792.09 went to 40,577.20 and 100,432.24 to 158,004.21. The ratio of the prices held, not their difference |
| The same for a Long position | the entry moved with the pointer, 35,419.59 to 55,723.58; the stop and the target stayed 22,144.73 from the entry in price, as before the drag. A position keeps its price distances, not its distances on screen |
| Magnet on a Line chart (2026-12-09, BTCUSDT, weekly bars, magnet on) | a click 3 px above a bar's high (64,603.12) saved the bar's close, 61,270.93: the magnet snaps to what the chart draws, the close on a Line chart, not to the bar's open, high and low |
| ⌫ | removes the selected drawing |
| ⌘Z, ⌘Y | undo and redo: a new drawing, a move, a handle's drag and a removal each went back and forward. ⌘⇧Z and Ctrl+Z did nothing. The same stack holds the chart's scale changes |
| ⌥H, ⌥V, ⌥C, ⌥J | put a Horizontal line, Vertical line, Crossline or Horizontal ray at the pointer at once, selected; the Cross cursor stays active |
| ⌥T, ⌥F, ⌥⇧R | arm Trendline, Fib retracement, Rectangle |
| ⇧ while placing a Trendline's second point | the line goes to the nearest of 0°, 45° and 90° on screen: pointers at 21.8° and −19.3° gave 0°; 27.7°, 35°, 43.5°, 55.3° and 60° gave 45°; 80° gave 90°. At 0° the end keeps the pointer's bar; at 90° the pointer's height; at 45° both offsets are the mean of the pointer's two, then the bar's middle |
| Weak magnet | a point's y goes to the nearest of its bar's open, high, low and close when the pointer is less than 50 px from it: 49 px snapped, 50 px didn't, above the high and below the low alike |
| Strong magnet | always the nearest of the four, 300 px away too |
| ⌘ held while clicking | turns the magnet the other way for that point: on (weak or strong) it didn't snap at 10 px, and off it snapped at 100 px in the stored mode (strong). Ctrl did nothing |
| Locking a drawing | the toolbar's Lock becomes Unlock (pressed); a drag on its body pans the chart; no handles are drawn while it is selected |
| Text on a line | a selected line shows "Add text" at half its colour's opacity over its middle while the pointer is on it (14px; 12px on a Horizontal line). A click on those words (CSS cursor `text`) opens a text box there; the text is drawn in the line's text colour, 14px, centred above the line's middle and turned with it. A double click on the line did nothing in the widget |

### 25.2 The selected drawing's toolbar (CSS, widget)

| Part | Measure |
|---|---|
| Card | `.tv-floating-toolbar`, 38 high, its left edge on the window's middle (x 640) and its top at y 53, 10 px under the pane's top; fill #131313 / #fff, radius 6px, shadow `0 0 2px #000, 0 3px 9px #000` / `0 0 2px #dbdbdb, 0 3px 9px #ebebeb` |
| Grip | 24 × 38 at the left; 2 × 3 dots, 8 × 12, at 8 from the left and 13 from the top, #555555 / #b8b8b8 |
| Icon button | 38 × 38, icon 28 × 28 at 5, 5, #b8b8b8 / #000; under the pointer a 34 × 34 square, radius 6px, #f2f2f2 in the light theme |
| Colour button | 38 × 38: a 16 × 16 icon at 11, 7 and under it a bar 22 × 4, radius 2px, in the colour; a bar over many colours (Fib retracement) is a gradient |
| Width button | 70 wide: a line 18 px long as thick as the width, then 7 px, then "2px" in 14px; padding 11px 11px 11px 10px. Parallel channel's is 38 wide, without the number |
| Tooltip | the button's name above it, 2 px over the card |
| Popups | open 2 px under the card with their left edge on the button's. In the widget their card is #131313, radius 6px, `0 2px 4px rgba(0, 0, 0, 0.4)`; the chart page's menus are the glass of §1.4 |
| Colour popup | the one of 8.4: 248 × 318; 10 swatches a row, 17 × 17 and 23 apart; a row of greys, a row of colours and six rows of tints; "Add custom color"; an Opacity slider with a % field |
| Width menu | 80 wide, rows 32: a line 18 px long at 13 px, then the name: 1px, 2px, 3px, 4px. The current row is the picked row (#f2f2f2 fill, #000 text in the dark theme) |
| Style menu | 138 wide, rows 32: icon 28 at 8 px, name at 40 px: Line, Dashed line, Dotted line |
| Font size menu (Text) | 49 wide, rows 32: 8, 10, 11, 12, 14, 16, 18, 20, 22, 24, 28, 32, 40 |
| More | 214 wide, rows 32 with an icon column: Visual order ›, Visibility on intervals › — Clone (hint "⌘ + Drag", 12px, #636363) — Hide. Lines between groups 13 high, #303030 |
| Visual order | opens to the left, 132 wide: Bring to front, Send to back, Bring forward, Send backward; the ones that can't apply are disabled |
| Visibility on intervals | 203 wide: Current interval and above, Current interval and below, Current interval only, All intervals |

Buttons, left to right after the grip, with the default colour of each colour button:

| Tool | Buttons | Width |
|---|---|---|
| Trendline, Ray, Extended line, Horizontal line, Horizontal ray, Vertical line | Line tool colors #2962ff · Line tool text colors #2962ff · Line tool width (2px) · Style · Settings · Lock · Remove · More | 360 |
| Crossline | Line tool colors #2962ff · Line tool width (2px) · Style · Settings · Lock · Remove · More | 322 |
| Parallel channel | Line tool colors #2962ff · Line tool backgrounds rgba(41, 98, 255, 0.2) · Line tool text colors #2962ff · Line tool width · Settings · Lock · Remove · More | 328 |
| Fib retracement | Line tool colors (gradient) · Line tool width (2px) · Settings · Lock · Remove · More | 284 |
| Long position, Short position | Text color #ffffff · Profit background color rgba(8, 153, 129, 0.2) · Stop background color rgba(242, 54, 69, 0.2) · Create limit order (a trading button) · Settings · Lock · Remove · More | 328 |
| Price range, Date range, Date and price range | Color #2962ff · Background color rgba(41, 98, 255, 0.15) · Line tool text colors #2962ff · Line tool width (2px) · Settings · Lock · Remove · More | 360 |
| Rectangle | Line tool colors #9c27b0 · Line tool backgrounds rgba(156, 39, 176, 0.2) · Line tool text colors #9c27b0 · Line tool width (2px) · Style · Settings · Lock · Remove · More | 398 |
| Text | Text color #2962ff · Font size (14) · Settings · Lock · Anchor drawing · Remove · More | 290 |
| Note | Line tool colors #dbdbdb / #000 · Line tool backgrounds #222222 / #fff · Line tool text colors #dbdbdb / #000 · Settings · Lock · Remove · More | 290 |

### 25.3 Handles and axis feedback (canvas)

| Part | Measure |
|---|---|
| Round handle, selected | a circle of radius 5.25, filled with the pane colour, with a 1.5 px line in #1e53e5 |
| Square handle, selected | 10.5 × 10.5 with corners of radius 3, the same fill and line |
| Handles of a drawing that isn't selected | drawn while the pointer is on it: radius 5.5 (square 11 × 11) with a 1 px line |
| The handle under the pointer | a ring around it: #1e53e5 at 0.2 opacity, 3 px, radius 7.5 (square: 15 × 15, radius 4.5) |
| Which handles | a round one on each point that was clicked; square ones for a size that isn't a point (25.4) |
| Price axis, selected | a label on each point's price: #2962ff, from x 1 to 74 of the widget's 78 px axis (1 to 75 of the chart page's 80), 17 high, centred on the price, right corners radius 2, white 12px text at 8 px (9 on the chart page); a band rgba(41, 98, 255, 0.25) across the axis from the lowest to the highest of them |
| Time axis, selected | a label on each point's bar: #2962ff, 24 high from the axis's top, bottom corners radius 2, its text with 9 px on each side ("07 Aug '26" in the widget; the chart page writes the weekday too); a band of the same colour between them |
| Not selected | nothing on the axes, except the labels 25.4 says stay |

### 25.4 The tools (canvas)

Lines are #2962ff, 2 px, solid, with round ends, unless a row says otherwise. "Settings" lists the dialog's tabs and rows with their defaults (25.5 has the dialog); every dialog ends with the Visibility tab.

| Tool | Clicks | Drawn | Handles | Axes | Settings |
|---|---|---|---|---|---|
| Trendline | 2 | a segment between the points | 2 round | 25.3 | **Style**: Line (colour and width, a left end and a right end), Extend "Don't extend", ☐ Middle point, ☐ Price labels, INFO: Stats "Hidden", Stats position "Right", ☐ Always show stats. **Text**: colour #2962ff, size 14, the text, Text alignment "Top" and "Center". **Coordinates**: #1 and #2, each a price and a bar number |
| Ray | 2 | the segment and on from the second point to the pane's edge | 2 round | 25.3 | as Trendline with Extend "Extend right line" |
| Extended line | 2 | the line through both points from edge to edge of the pane | 2 round | 25.3 | as Trendline with Extend "Extend left line, extend right line" |
| Horizontal line | 1 | across the pane at the price | a square one at 90% of the pane's width | its price label stays while it isn't selected; no time label | **Style**: Line, ☑ Price label. **Text**: size 12, alignment "Middle" and "Center". **Coordinates**: the price |
| Horizontal ray | 1 | from the point's bar to the pane's right edge | 1 round, on the point | the price label stays; selected, the bar's time label too | as Horizontal line with alignment "Bottom" and "Center" and a bar number |
| Vertical line | 1 | down the pane on the bar | a square one at 90% of the pane's height | its time label stays; no price label | **Style**: Line, ☑ Extend, ☑ Time label. **Text**: size 14, alignment, Text orientation "Vertical". **Coordinates**: the bar |
| Crossline | 1 | both lines through the point | 1 round, on the crossing | both labels stay | **Style**: Line, ☑ Price label, ☑ Time label. **Coordinates**: price and bar. No Text tab |
| Parallel channel | 3 | the first two clicks make one line; the third sets the other line, parallel, through the pointer's price at the second point's bar. Both lines 2 px with ends round; a middle line 1 px with a dash of 5 and a gap of 6; a fill rgba(41, 98, 255, 0.2) between the outer lines | 4 round on the lines' ends, 2 square on the middles of the two outer lines | labels on three prices (the first point, the second, and the second line at the second point's bar) and two bars | **Style**: seven level rows, −0.25, 0, 0.25, 0.5, 0.75, 1, 1.25 with 0, 0.5 and 1 on, each a colour and width; Extend "Don't extend"; ☑ Background rgba(41, 98, 255, 0.2). **Text**: size 14, "Top" and "Left". **Coordinates**: #1, #2, Price offset |
| Fib retracement | 2 | the first click is level 1, the second level 0. A line per level between the two bars, 2 px: 0 #808080, 0.236 #f23645, 0.382 #ff9800, 0.5 #4caf50, 0.618 #089981, 0.786 #00bcd4, 1 #808080, 1.618 #2962ff, 2.618 #f23645, 3.618 #9c27b0, 4.236 #e91e63. Between two levels a fill at 0.2 opacity in the colour of the one farther from 0. A line from point to point, #808080, 2 px, dash 10 and gap 12. A label per level, right-aligned 8 px left of the lines' left end, 12px in the level's colour: "0.618 (65,789.43)" | 2 round | 25.3 | **Style**: ☑ Trend line #808080; Levels line (a width and a style); Extend "Don't extend"; 24 level rows in two columns, the eleven above on and 1.272, 1.414, 2.272, 2.414, 2, 3, 3.272, 3.414, 4, 4.272, 4.414, 4.618, 4.764 off; Use one color; ☑ Background; ☐ Reverse; ☑ Prices; ☑ Levels "Values"; Labels "Left" and "Middle"; ☑ Text "Center" and "Middle"; Font size 12; ☐ Fib levels based on log scale. **Coordinates**: #1, #2. No Text tab |
| Long position | 1 | the click is the entry price and the left edge; 25.6 has the size. A fill rgba(8, 153, 129, 0.2) from the entry up to the target and rgba(242, 54, 69, 0.2) from the entry down to the stop; 1 px lines: entry #808080, target and stop in their fill's colour. Labels (25.6) while selected or under the pointer | round: the entry's left end. Square: the target's left end, the stop's left end, the entry's right end (the width) | selected: labels on the target (#089981), the entry (#808080) and the stop (#f23645) with the band, and on both edges' bars. Not selected: the entry's label stays | **Inputs**: Account size 1000 and its currency, Lot size 1, Risk 25.00 in %, Entry price, Leverage, PROFIT LEVEL Ticks and Price, STOP LEVEL Ticks and Price, QTY precision "Default". **Style**: Lines #808080, Stop color, Target color, Text #ffffff and 12, ☑ Price labels, INFO: Stats (eleven of them, all on), ☐ Compact stats mode, ☐ Always show stats. No Coordinates tab |
| Short position | 1 | the same upside down: the stop's red fill above the entry, the target's green below | as Long | as Long | as Long |
| Price range | 2 | a fill rgba(41, 98, 255, 0.15) between the points; a line on the first price and one on the second, the box's width; an arrow up the middle from the first price to the second with a head of two 14 px strokes. A label 10 px above the box: 25 high, radius 4, #222222 / #fff, one line in #fff / #000 12px: "12,384.16 (20.82%) 1,238,416" | 2 round, on the two clicked corners | 25.3 | **Style**: Line; ☑ Background rgba(41, 98, 255, 0.15); Extend "Don't extend"; INFO: Stats "Price range, percent change, change in pips"; Label #ffffff and 12; ☑ Label background rgba(34, 34, 34, 0.4). **Text**: colour, size, the text. **Coordinates**: #1, #2 |
| Date range | 2 | the same fill; a line down each side; an arrow across the middle from the first bar to the second. The label has two lines, 45 high: "33 bars, 33d" and "Vol 532.38 K" | 2 round | 25.3 | as Price range with Stats "Bars range, date/time range, volume" |
| Date and price range | 2 | the fill and both arrows, no lines on the edges. The label has three lines, 65 high, 20 apart | 2 round | 25.3 | as Price range without Extend, with ☐ Border (a colour and width) and Stats naming all six |
| Rectangle | 2 | opposite corners. `strokeRect` #9c27b0, 2 px; a fill rgba(156, 39, 176, 0.2) inside it. The text hint and the text are in #9c27b0 | 4 round on the corners, 4 square on the sides' middles | 25.3 | **Style**: Extend "Don't extend"; Border #9c27b0; ☐ Middle line; ☑ Background rgba(156, 39, 176, 0.2). **Text**: #9c27b0, 14, "Inside" and "Center". **Coordinates**: #1, #2 |
| Text | 1 | the click opens a text box on the chart at once, with "Add text" at half opacity and a 2 × 14 caret; the Cross cursor is already active. Text #2962ff, 14px, left-aligned, starting 2.5 px right of the point's bar with its line's middle 10 px below the point. A click elsewhere ends the typing and the selection | none drawn | selected: a label on the point's price and bar | **Text**: colour, size 14, the text (334 × 166), ☐ Background rgba(41, 98, 255, 0.25), ☐ Border #707070, ☐ Text wrap. No Style or Coordinates tab |
| Note | 2 | the first click is the place the note is about, the second where its label sits. A 1 px line between them in #dbdbdb / #000; a dot of radius 2 on the first point in the line's colour, ringed in the pane colour; a box 26 high, radius 4, #222222 / #fff, with the second point on the middle of its left side; the text 8 px in, 14px, #dbdbdb / #000, and the box 8 px wider than the text on each side. The text box opens after the second click | 2 round, on the point and on the label's left side | 25.3 | **Style**: ☑ Label background #222222, ☐ Label border #464646, Line color #dbdbdb. **Text**: Text #dbdbdb and 14, the text. **Coordinates**: #1, #2 |

Measure and Zoom in are in 24.6 and 24.7, measured on the chart page.

A text box on the chart is a `textarea` over the canvas: 14px, no fill, no border. With a Text selected a click on it opens the box again, so ⌫ then deletes a letter, not the drawing; a double click opens it too, and Esc leaves it and the selection.

### 25.5 The settings dialog (CSS, widget, dark)

| Part | Measure |
|---|---|
| Card | `[data-name="source-properties-editor"]`, 380 wide (459 on the Visibility tab, 457 for Fib retracement), in the window's middle; as high as its rows and at most the window's height less 40 (760), where its content scrolls. The dialog surface of §1.4 |
| Header | 68 high: the tool's name in 600 20px/28px at 20, 20; a close button 34 × 34, 17 from the top and the right, with an 18 px icon |
| Tabs | the underlined tabs of §1.5 at 68 px, 600 16px/24px, 24 px apart; the picked tab's 4 px line #f2f2f2 on a #464646 track |
| Content | padding 16px 20px; a row 50 high (a 34 px control with 8 above and below); a section header row 32 high, 11px upper case, #8c8c8c |
| A row | the name in 14px at the left; the controls start at one x, 20 px after the widest name |
| Checkbox | 18 × 18, radius 3px, 1 px line #f2f2f2; its name 8 px after it |
| Select | 180 × 34 (100 × 34 for a short one), radius 8px, 1 px line #303030, name at 8 px, a caret at the right |
| Colour and width button | 75 × 34; a colour-only button 34 × 34; a line-end select 34 × 34 |
| Number field | 70 × 34 with step buttons 22 wide |
| Text field | 334 × 94 (334 × 166 for Text and Note), placeholder "Add text" |
| Visibility | rows Seconds 1–59, Minutes 1–59, Hours 1–24, Days 1–366, Weeks 1–52, Months 1–12, each a checkbox and two number fields; then Ranges, a checkbox. All on |
| Foot | "Template" select 100 wide at the left; "Cancel" 74 and "Ok" 44 at the right, the dialog buttons of §1.5 |

### 25.6 Long and Short position: the default box and its labels (canvas)

One click places the box. Seven placements, each at the same pane point (443, 337) unless marked, with the bar spacing and the price scale changed in between:

| State | Bar spacing | Target and stop from the entry | Width |
|---|---|---|---|
| As loaded, auto-scale | 6 px | 113 px = 9,312.56 each | 174 px = 29 bars |
| The same, entry at y 157 | 6 px | 113 px = 9,312.56 (11.6% of that entry, 14.3% of the first) | 174 px |
| Price axis dragged 150 px (the scale stretched, auto off) | 6 px | 83 px = 9,312.56 | 168 px |
| Then the time axis dragged in | about 9 px | 83 px = 9,312.56 | 171.5 px |
| Time axis dragged out, auto off | about 2.2 px | 152.5 px = 17,073.35 | 169.5 px |
| The same with the price axis dragged again | about 2.2 px | 243 px = 17,073.35 | 169.5 px |
| The same with auto-scale back on | about 2.2 px | 113 px = 17,073.35 | 169.5 px |

So the distance is a price, the same for target and stop (risk/reward 1): 20% of the price range of the bars in view when the tool is used, which with auto-scale on is 20% of the 564 px the bars fill (the pane less its 10% top and 8% bottom margins), 113 px. Stretching the price scale doesn't change it, and showing more bars does. It isn't a percent of the entry. The width is 15% of the pane's width (171.6 of 1144 px), on a bar: 29 bars at 6 px.

| Label | Measure |
|---|---|
| When | while the box is selected or under the pointer ("Always show stats" off) |
| Target | above the target line by 14 px: a box 20 high, radius 4, #089981, about 9 px wider than its text, centred on the box; white 12px: "Target: 9,312.56 (14.270%) 931,256, Amount: 1250" (distance, percent of the entry, ticks, the account after a win) |
| Stop | 14 px under the stop line, #f23645: "Stop: 9,312.56 (14.270%) 931,256, Amount: 750" |
| Middle | 32 high with a 1 px white line around it, two lines 12 px apart: "Open PnL: 20,947.52, Qty: 0.027" and "Risk/reward ratio: 1". #089981 and 14 px above the entry line while the result is a gain; #f23645 and 14 px under it while it is a loss |
| Amount and Qty | from the dialog's Account size 1000 and Risk 25%: 1000 ± 250, and 250 divided by the stop's distance |
| Price since the entry | from the bar where price first left the entry to the last bar: the fill between the entry and the last price drawn once more (so twice as dense), and a dashed line #808080, 1 px, dash 5 and gap 6, from the entry at that bar to the last bar's price, with a 7 px arrow head |

---

## 26. Keys in the browser (2026-12-08, 20:09–20:12 UTC, 1280 × 800, for stage 1c's Task W5)

`https://www.tradingview.com/chart/?symbol=BINANCE%3ABTCUSDT&interval=60`, Chrome (Playwright MCP), dark, not signed in, after a click on the chart so that no field had the focus (`document.activeElement` was `BODY`). Each key was pressed once, and a listener on `window`, added after the page's own, read the `keydown`'s `defaultPrevented` at once and 150 ms later (the two never differed). A page that cancels a key keeps the browser from doing what it does with it: scrolling, moving the focus, going back, Firefox's quick find.

| Key | Cancelled | What the page did |
|---|---|---|
| a letter (`e`) | no | symbol search opened with the letter in its field: the page moves the focus to the field in its `keydown`, and the browser types the letter into it |
| a digit (`4`) | no | the change-interval box, the same way |
| `,` | yes | the change-interval box |
| `/` | yes | the Indicators dialog, its search field focused |
| `'` | no | symbol search, with the quote in it, as for every sign that types something: `-`, `=`, `+`, `;` and `[` did the same |
| `.` | yes | a menu opened (the focus went to a `DIV`); which one wasn't read |
| Space | yes | nothing seen |
| Backspace, Delete | yes | nothing seen (they delete a selected drawing) |
| Tab | yes | nothing seen |
| ← → ↑ ↓ | yes | the chart moved |
| Shift + ← | no | |
| ⌥ + ← | yes | |
| Home, End, Page Up, Page Down | no | |
| Enter | no | |
| Esc | no | |
| F1, F2 | no | |
| ⌥L, ⌥P, ⌥I, ⌥R | yes | log scale, percent, inverted, reset. ⌥L was sent twice: as Playwright names it (`key` `l`) and as a Mac names it (`key` `¬`, `code` `KeyL`, by CDP's `Input.dispatchKeyEvent`). Both toggled the scale, so the page goes by where the key is, not by its character |
| ⌥G | yes | Go to, its field focused |
| ⌥W | yes | something took the focus (a `DIV`); not read |
| ⌥1 | no | |
| Shift + F | yes | |
| ⌘K | yes | quick search. TradeCraft binds nothing with ⌘ in a page |

**What TradeCraft's page takes from this** (`internal/webclient/keys.go`, `Forward`). The page's app hears a key only when the page sends it on, so "cancelled" and "sent to the app" are separate answers.

- Cancelled as here: `,`, `/`, Space, Backspace, Delete, Tab, the arrows, ⌥ with L, P, I, R and G. Not cancelled as here: ⌥ with a digit, letters, digits, Enter, Esc, Home, End, the Page keys, the function keys. The plan's table cancelled Esc, Enter, Home, End and the Page keys; TradingView doesn't, and nothing scrolls in a page whose body can't.
- ⌥ with a letter is named by the event's `code`, as TradingView does. Only the letters that the app has bound are taken. ⌥ with any other is the browser's, as is ⇧⌥ with every letter: on Windows and Linux Alt + D is the address bar, Alt + F the menu, and on Linux Alt + 1 to 8 change the tab. ⌥ with a letter that TradingView has nothing for wasn't measured.
- A letter that isn't a Latin one (Cyrillic, Greek, Hebrew, Arabic) counts as the Latin letter at its key's place, both for opening symbol search and for select all, undo and redo in a text field. TradingView's on such a keyboard wasn't measured.
- **Differs: `'` and the other signs.** TradeCraft opens symbol search with a letter or `^` and nothing else, as on the desktop, so `'` isn't sent to the app; it is cancelled, because Firefox opens its quick find of links on it and TradingView escapes that only by moving the focus into a field.
- **Differs: ⌥ + ←.** TradingView cancels it. TradeCraft leaves ⌥ with anything but its five letters to the browser: on Windows and Linux Alt + ← is the Back button, which the stage's rules keep.
- **Differs: Shift + ←.** TradeCraft cancels every arrow, with or without Shift.
- `.`, ⌥W, Shift + F and ⌘K do things TradeCraft doesn't have yet. None is sent or cancelled.

---

## 27. Wheel and pinch (2026-12-08, 21:20–21:23 UTC, 1280 × 800, for stage 1c's Task W6)

`https://www.tradingview.com/chart/?symbol=BINANCE%3ABTCUSDT&interval=60`, Chrome 158 (Playwright MCP) at device pixel ratio 1, dark, not signed in. The bar spacing and the right offset (the bars between the last one and the right edge, negative when scrolled back) were read from the page's own `TradingViewApi.activeChart().getTimeScale()`, whose plot was 794 px wide. Before each row they were set to 10 px and −100. The wheel's events were made in the page (`new WheelEvent`, at x 400 of the plot); the touches came from CDP's `Input.dispatchTouchEvent`, in 10 steps. The default view was put back.

Chrome sends a trackpad's pinch as wheel events with `ctrlKey` and `deltaY = −100 · ln(scale)`, with `deltaX` 0: so it did for CDP's `Input.synthesizePinchGesture` with a trackpad, tried on TradeCraft's page. A pinch to twice the size is a `deltaY` of −69 in all, over many events.

| Wheel event | Spacing | Right offset | |
|---|---|---|---|
| `deltaY` −50, with `ctrlKey` or without | 10.5 | −100 | +1 % for each 10 of `deltaY` |
| `deltaY` 50, `ctrlKey` | 9.5 | −100 | |
| `deltaY` −5, with or without | 10.05 | −100 | 10 of them: 10.511 |
| `deltaY` −100 and −200, with or without | 11 | −100 | 10 % for an event at most |
| `deltaY` −50, `metaKey` | 10.5 | −101.976 | the bar under the pointer stays, within 0.1 of a bar |
| `deltaX` 30, with `ctrlKey` or without | 10 | −97.6 | a pan of 0.8 px for each px |
| `deltaX` 30, `deltaY` −50, with or without | 10.5 | −97.714 | both |
| `deltaX` 15 or less, `deltaY` −50, `ctrlKey` | 10.5 | −100 | no pan |
| `deltaX` 20 and more, `deltaY` −50, `ctrlKey` | 10.5 | −98.476 and on | pans |
| `deltaX` 50, `deltaY` 10 or less | 10 | −96 | no zoom |
| `deltaX` 50, `deltaY` 20 and more | 9.8 and on | −95.918 and on | zooms too |

- Every one of them is cancelled.
- The wheel and the pinch zoom around the plot's **right edge**: the right offset stays, also with the last bar in view (offset 10). With `⌘` the wheel zooms around the pointer.
- The smaller of the two directions is left out when it is under about a third of the other (between 0.3 and 0.4 for `deltaX`, between 0.2 and 0.4 for `deltaY`).

| Touch | Spacing | Right offset | |
|---|---|---|---|
| One finger, 100 px to the right | 10 | −110 | pans 1 px for each px |
| Two fingers, 200 px apart to 400, their middle at 300 | 25.937 | −130.454 | 1.1 to the power of 10: each step of 0.1 of the distance at the start is 10 %. The bar in the middle stays, within 0.2 of a bar |
| Two fingers, 400 px apart to 200 | 5.987 | −66.993 | 0.95 to the power of 10 |
| Two fingers, 200 apart, 100 px to the right | 10 | −100 | nothing |
| Two fingers above each other, 200 apart to 400 | 25.937 | −130.454 | the distance counts, not its direction |

The page's own zoom stayed at 1 in all of them.

**What TradeCraft does**, on the desktop and in the page alike, is the same for the wheel and a trackpad's pinch: how far an event zooms and pans, the right edge that stays, and Ctrl, which changes nothing. The smaller direction of an event is left out when it is under a third of the other in the page and in the desktop app on a Mac and on Wayland. Safari's pinch events and the Mac's native pinch zoom as a wheel event of `−100 · ln(scale)` does.

- **The zoom around the pointer** is with `⌘` on a Mac, in the desktop app and in the page, as here, and with Ctrl in the desktop app on Linux, where no pinch arrives as a scroll. There is none on Windows, nor in a page on Windows or Linux: a trackpad's pinch arrives there as a wheel event with Ctrl, and the event doesn't say whether the key is down. What TradingView does on Windows and Linux hasn't been measured.
- **Differs: the smaller direction in the desktop app on Windows and on X11.** There each event that Gio passes on has one direction, so there is none to leave out, and a trackpad scroll that isn't quite straight pans and zooms, unless the system keeps it straight. Not tried on either.
- **Differs: how far two fingers zoom.** They zoom around the middle they came down with and don't pan, as here, and when one lifts the other goes on dragging. But twice the distance is twice the spacing, in however many steps. TradingView's factor depends on the number of events (2.6 times in 10 steps).

---

## 28. Address and title (2026-12-08, 22:30–22:38 UTC, 1280 × 800, for stage 1c's Task W7)

`https://www.tradingview.com/chart/`, Chrome (Playwright MCP), dark, not signed in. The page's calls of `history.pushState` and `replaceState` and every change of its `<title>` were recorded from before its scripts ran. The symbol was changed three times by typing it and Enter, the interval twice or three times the same way. What the page's scripts say was read from the 125 that it had loaded. The chart was put back to BINANCE:BTCUSDT on 1h, and `tradingview.chart.lastUsedTimeBasedResolution` in `localStorage` to `1D`. A signed-in account's page wasn't seen.

**The address**

| | |
|---|---|
| Names and spellings | `?symbol=BINANCE%3ABTCUSDT&interval=240`: minutes as a number, `D`, `1D` and `1W` |
| After three symbols and then the intervals, opened as `/chart/` | still `/chart/`; `history.length` 2 before and after |
| The same, opened as `/chart/?symbol=BINANCE%3ABTCUSDT&interval=240` | still that address, which is no longer the chart's; `history.length` 3 before and after |
| Calls of `pushState`, `replaceState` | one `replaceState` with the page's own address while it loads, and none after that. Nothing in the scripts puts `symbol` or `interval` in an address |
| Back, after the changes | leaves the page at once. The browser asks first, because the chart has changes that aren't saved |
| `/chart/` after an address was opened | shows that address's symbol and interval: opening an address changes the saved chart |
| One of the two left out | stays as the saved chart has it |
| `symbol=A&symbol=KO` | KO, the last one |
| `symbol=aapl`, `symbol=btcusdt` | found, as when typed |
| `symbol=NOPE%3AXYZXYZ` | "This symbol doesn't exist", the card that a typed one gets (section 14.2); the title is `XYZXYZ` |
| `interval=zz` | ignored: the chart stays on the interval it had. No message was seen 5 s after the page opened |
| `interval=4h` | not read as 4 hours: the chart had an error, "Something went wrong…" |

**The title**

| | |
|---|---|
| Form | `BTCUSDT 47,447.47 ▲ +0.04%`, `ETHUSDT 1,433.74 ▼ −0.64%` |
| Parts | the symbol without its exchange, the last price as the price scale writes it, the arrow, the change in percent, and the layout's name when it has one (from the script; a visitor's has none). Single spaces between them, and no "TradingView" |
| The change | the day's, whatever the interval: KO had +0.74% on 1h, 4h, 1D and 15m. At most 2 decimals without a 0 at the end: `+0.4%`. The minus is U+2212. A change of 0 is `0%` without an arrow (from the script) |
| While it loads | "Live stock, index, futures, Forex and Bitcoin charts on TradingView", then the symbol alone, then all of it |
| Another symbol | the symbol alone at once, the price 0.3 to 0.6 s later |
| How often | when a quote comes: 12 changes in 12 s of BTCUSDT, 0.2 to 1.7 s apart |
| A hidden tab | goes on. `document.hidden` and `visibilityState` were faked and no animation frame was given to the page, because Chrome under Playwright counts a tab behind another one, and a minimised window, as shown: 36 changes in 60 s |

**What TradeCraft's page does.** `/app?symbol=…&interval=…` with the same names; the interval in any spelling that the interval box takes, so TradingView's too. The address stays as the page was opened, whatever the chart shows since, and the page calls neither `pushState` nor `replaceState`; the address's chart is saved, the last of two counts, a symbol is taken as a typed one, and Back leaves the page: as here. So a reload opens the address's symbol and interval again, and a plain `/app` the saved chart. The title has the same form and parts, with "TradeCraft" where the layout's name is, changes with the price once a second at most, and goes on in a hidden tab.

- **Differs: an interval that isn't one** is ignored with a message.
- **Differs: the title's change after a stock market's close.** TradeCraft's quotes have the price after hours and its change from the close (AAPL 353.15 ▼ −0.25%), which is what its watchlist shows; TradingView's title kept the close and the day's change (AAPL 354.05 ▲ +1.31%). For crypto TradeCraft's change is that of the last 24 hours, as in its watchlist, and TradingView's is not: BTCUSDT had ▲ +0.22% there and ▼ −0.86% here a few minutes later. What TradingView counts from wasn't looked into.
- **A hidden page draws no frames**, so a symbol that is changed elsewhere meanwhile shows in its title when the page is shown again, with the chart. Until then the title goes on with the old symbol's price. The day's change counts from the last quote before the page was hidden, since a hidden page asks for none.

---

## 29. In the browser (2026-12-09, 00:36–02:30 UTC, for stage 1c's Task W10)

TradeCraft's page at `/app` (39bb949 and the commits after it) and `https://www.tradingview.com/chart/?symbol=BINANCE%3ABTCUSDT&interval=60` in the same Chrome 158 (Playwright MCP), at 1280 × 800 and 1920 × 1080, pixel ratio 1, dark and light, not signed in. NASDAQ:AAPL, BINANCE:ETHUSDT and BINANCE:PEPEUSDT were loaded for single rows. What tradingview.com's chart draws was read from its canvas calls (`fillText`, `fillRect`, `stroke` and the path calls wrapped through `browser_evaluate`), and the view was set and read with the page's own `TradingViewApi.activeChart()`. Places on TradeCraft's page came from `window.tcRects()`, which a page has with `?debug=rects` in its address. The sign-up card came three times and went with a new tab; once a click landed on it and opened the sign-up page, which was closed. The theme was put back to dark and the chart to BTCUSDT on 1h with candles. The screenshots aren't kept.

tradingview.com draws its canvases at twice the size at pixel ratio 1 and lets the browser shrink them. Lengths are CSS px.

### 29.1 Price axis, volume and numbers

| What | tradingview.com | Seen |
|---|---|---|
| Text | `12px`, #b8b8b8 / #000000. The time axis has the same | canvas |
| A price on the axis | starts 9 right of the plot | canvas |
| Bold prices | `bold 12px`: every fifth when they are 1, 2 or 4 apart (or 10, 20, 40, …), every second when they are 2.5 or 5 apart. So 45,000 and 50,000 of 1,000 steps, 41,000 and 42,000 of 500 steps, 40,050 and 40,100 of 25 steps. The same in percent and indexed; none on a log scale | canvas, 28 ranges of prices and one in each other mode |
| At the axis' ends | a price whose middle is less than 6 from the edge isn't written. Its grid line is drawn | canvas |
| Label of the last price | from 1 right of the plot to 5 after the text, so 13 wider than the text; corners of 2 at the right; 17 high, or 31 with the countdown, which is 14 under the price | canvas |
| Digits | all as wide as each other (`font-feature-settings: "lnum", "tnum"` on the canvas), so a label has the same width for 47,174.23 and 47,200.00 (60.04), and a bold price is 64.74 wide | canvas (2026-12-09, 02:47–03:00 UTC) |
| A price of the axis behind a label | is always written, and the label is drawn over it, only as wide as its own text needs. The last price's label ends 75 right of the plot and covers a bold price, whose ink ends at 73. The volume's, `730`, ends at 37, and the rest of `40,000.00` shows right of it | canvas, 19 ranges of prices that moved 47,000.00 and 40,000.00 under the two labels, and a screenshot |
| Label under the crosshair | the same, 21 high | canvas |
| Width of the axis | 1 + 8 + the widest text + 5 + 5, made even: 80 for 60.04. Bold text counts as regular and reaches into the last 5 | canvas |
| Volume's height | the highest column in view is 25% of the pane: 345 of the canvas' 1,382 rows | canvas |
| Volume's place | over the grid and under the candles: the order is fill, grid, volume, candles, last-price line, crosshair | canvas |
| Volume's label on the axis | #26a69a or #ef5350 without the columns' alpha, as the legend's value | canvas |
| Volume's number | whole under 1,000 (533 for 533.39), then up to 2 decimals without a 0 at the end: `3.7 K`, `37.18 K`, `4.49 T` | legend, about 100 bars of BTCUSDT, PEPEUSDT and AAPL |
| Prices | always the symbol's decimals: 47,600.00, and 0.00000370 on PEPEUSDT | legend |
| A share's decimals | American: 2 from a dollar on and 4 under it, whatever the market's trades have (AAPL 354.05, BRK.A 866,780.00, PLUG 1.13; AUID 0.3987, FAMI 0.3791). NSE: 2 under 1,000, 1 from there and 0 from 10,000 (IFCI 56.32, HDFCBANK 870.90, RELIANCE 1,327.1, HAL 5,505.0, DIXON 13,666, BOSCHLTD 56,475). BSE: 2 (RELIANCE 1,326.50, FORCEMOT 24,174.75). VOD in London, SAP on Xetra and UKX 2, 005930 in Korea and 7203 in Tokyo 0 | legend, and `symbolInfo().pricescale` of 28 symbols, daily bars (2026-12-09, 03:25–03:27 UTC) |
| Change in the legend | −0.00% keeps its sign when the price changed: `−0.01 (−0.00%)`; `0.00000000 (0.00%)` when it didn't | legend |

TradeCraft has all of these, but for the digits: Inter's 1 is narrower in the text. Its labels and the axis are measured with a 0 for every digit, so that they cover what tradingview.com's do. The sources don't say how many decimals a symbol has. Exchange rates and American and Indian shares have their market's, which depends on the last price, in the chart, its title and the watchlist (`series.MarketDecimals`). For any other symbol the chart takes as many as all but a fiftieth of the last 300 bars' prices need. That can differ from tradingview.com's, and from one interval to another: VOD.L has 3 or 4, and ^FTSE 1 on 1D and 2 on 1h. A symbol whose prices have more than 8, as a spread's, has them by the price's size.

### 29.2 Time axis

Read at 1, 5, 15 and 60 minutes, 4 hours, 1 day, 1 week and 1 month, each at 6 to 18 bar spacings from 0.5 to 53 px, on BTCUSDT and (5, 15 and 60 minutes and 1 day) on AAPL. 62 of the cases are in `TestTimeLabelsAreTradingViews`.

- Labels are evenly spaced. tradingview.com takes one step for the whole axis and leaves a label out only where a larger unit's is too near (the 29th before 1 December).
- The steps are 1, 5, 15 and 30 minutes; 1, 3, 6 and 12 hours; 1 to 5 days, counted from the 1st of the month; 1 and 2 months and half a year, from January; and any number of years. It takes the smallest step that is 51.4 px or more: 51.3 was too little and 51.5 enough, on every interval. Only 12 hours need more, 57.0 was too little and 57.6 enough.
- Days in steps of more than one have labels only while there is room for more than five in a month. So a day has 12 px on BTCUSDT (every fifth) and has no label at 10, where every sixth would fit; on AAPL, with 21 days in a month, every fourth is the last.
- Bold are the largest units in view: years, or else months, or else days, or else hours, or else half hours. Of days only the first of a week is bold, if there is one in view.
- The axis goes on right of the last bar, with the times of the bars to come. AAPL's are in its hours, without weekends. The grid and the crosshair go on there, and the legend has the last bar's prices.
- Not explained: between the last `12:00` or day and the edge there is sometimes a label that doesn't fit the step, as `09:00` 54 px after a day where the other labels are 12 hours apart. It was there after the page loaded and not after the interval had been changed.

TradeCraft has these steps and limits. It doesn't have the label of the last point. Differs:

- A seconds chart has steps of 1, 5, 15 and 30 seconds, 80 px apart (P): tradingview.com's are for subscribers.
- The hours of the bars to come are those of the last week, so a holiday that comes is there as a trading day and one that was is missing a week later. The sources have no calendars.
- Renko, line break, range bars, Kagi and point & figure have no bars to come: the crosshair stays on the last one. Their bars don't come at even times, so they have no step either: the biggest units get labels first, and smaller ones where there is room, as in Lightweight Charts. Not seen on tradingview.com.
- Where every bar has room for a label, every bar has one, also on the intervals that the steps aren't multiples of (2m, 3m, 10m, 45m, 2h, 4h, 8h).

### 29.3 The view

| What | tradingview.com | Seen |
|---|---|---|
| A chart that opens | bars 6 apart and 10 bars' room after the last one | `barSpacing`, `rightOffset` |
| Another symbol, another interval | the spacing and the offset stay, also scrolled back (50 bars back stays 50 bars back) or with 200 bars' room | the same |
| Wheel over the price axis | stretches the prices around the middle of the pane and turns auto scale off; the time scale stays. It is what dragging the axis from the pointer by 0.3 px for each px of `deltaY` does: at 158 from the top of a pane 691 high, −100 makes 10,003 of range 9,575. In percent nothing | the same, 11 events |
| Wheel sideways over the price axis | pans, as over the plot | the same |
| ← and → | move the chart by one bar, to older and to newer ones. `↑` and `↓` do nothing | the same |
| ⌥ ← and →, ⌘ ↑ and ↓, ⌥ ⇧ → | half a screen, zoom, the last bar | the same |

TradeCraft does the first five rows, and keeps the view for another chart type too, unless the number of bars changes with it (Renko and the like): then it goes to the latest bars. A view scrolled further back than the new symbol has bars goes there as well. Differs:

- No ⌥ or ⌘ with the arrows. In a page they are the browser's (section 26); on the desktop they aren't built.
- An arrow moves the chart at once; tradingview.com's slides, and a held one is slower than the key repeats.
- The wheel over an indicator pane's part of the price axis zooms the time scale, since that part can't be stretched yet (section 9.3). tradingview.com stretches the pane's.

### 29.4 Cursor, tooltips and clicks

- The cursor is the arrow over every button, menu row, list row, tab, checkbox and the legend; the text cursor over a field's text, but not over its step buttons; the crosshair over the plot; `ns-resize` and `ew-resize` over the axes. There is no hand anywhere. TradeCraft had the hand over buttons and rows and has the arrow now, in the desktop app too.
- A tooltip comes 518 to 524 ms after the pointer in TradeCraft's page, measured as tradingview.com's 503 to 515 (1.4), and at once from one button to the next.
- A click on another button while a menu is open closes the menu and does what the button does, and a drag of the chart under an open menu closes it and moves the chart. The same in both.
- A ticker without room in the watchlist is cut off in the middle of a letter, without "…". TradeCraft does the same now.

### 29.5 Places and sizes

`getBoundingClientRect` of every text on tradingview.com's page was put beside `tcRects()` in the same state: the header, the interval menu, the change-interval box, Settings, Go to, the watchlist's head and the bottom bar. Symbol search, the main and chart-type menus, the Indicators dialog, an indicator's settings and the clock's menu weren't put beside tradingview.com's again: the golden images of these were, in stage 1b (16, 20, 23), and they haven't changed since. After what is listed in sections 2 to 23, nothing was off by more than 1 px but for what follows from Inter's widths.

### 29.6 What still differs

The differences in the sections before this one stand unless 29.1 to 29.5 say otherwise. This pass adds:

| Part | Difference | Size and reason |
|---|---|---|
| Corner under the price axis | tradingview.com has a gear there that opens the price scale's menu (9.3). TradeCraft has nothing | Comes with that menu in stage 2 |
| Crosshair | No + button beside its price | Stage 2's price-scale work |
| A new data folder's chart in today's browser version (`/`) | EMA 21 and an RSI pane. The desktop app and the page have the volume alone, as tradingview.com | Its own default, which stays (ruling 1c-C) |
| Pixel ratio 1 | Candles, wicks and text are drawn at ratio 1: a wick is one full pixel. tradingview.com's is drawn at 2 and shrunk, so a wick is a pixel wide at half strength and its text is smoother. At ratio 2 there is no difference | Drawing at 2 and shrinking is four times the pixels, on the screens with the weakest graphics cards. Half a day with its measurements |
| Text | Inter reads heavier than the system's font on black and thinner on white, most of all at pixel ratio 1 | Gio blends in linear light (section 15.3, decision 2) |
| Watchlist | The last digit of a pip isn't smaller; no arrows through the list; no sections and logos | 6.4 |
| Light theme, Up and Down in the watchlist | not compared again | 6.4 has them |

---

## 30. Drawing tools: what section 25 left open

2026-12-09, 09:56–10:21 UTC, for stage 2's Task M1. Chrome 158 through the Playwright tools, 1280 × 800, pixel ratio 1, not signed in. Most rows are on TradingView's chart widget, as in section 25 (`https://s.tradingview.com/widgetembed/?symbol=BINANCE%3ABTCUSDT&interval=D&theme=dark&style=1&hide_side_toolbar=0&withdateranges=1&allow_symbol_change=1`, with `interval=60`, `theme=light` and `studies=RSI%40tv-basicstudies` where a row says so; the widget takes `studies=` and draws RSI in a pane of its own). The rows marked **page** are on `https://www.tradingview.com/chart/?symbol=BINANCE%3ABTCUSDT&interval=D`, with `&theme=light` and back with `&theme=dark`. **canvas** is the page's own drawing calls read back, as in section 24; **CSS** is `getBoundingClientRect` and `getComputedStyle`; **beh** is a click, a drag or a key; **model** is the widget's own chart model read in the page (`chartWidgetCollection`: a drawing's saved points and properties, the time scale, the undo stack's entries and their names). Colour pairs are dark / light.

Left as found: both origins' `localStorage` was compared on disk after the browser closed. The widget's had its 7 keys with their values (the pass had added four, among them `tradingview-widget.pickerCustomColors` and `tradingview-widget.linetooltrendline`, which were removed); tradingview.com's had its 37 keys with their values. Theme dark, interval 1 day, the watchlist panel open, no drawing (the widget keeps none over a reload).

**What this changes in the stage 2 overview** (numbers are its "Decisions" and its table of what couldn't be measured):

- **Decision 1 is overturned.** A point saved on 1h is drawn on 1D on the day bar that holds its time, not between bars (30.1).
- **Decision 10 is overturned in two places.** The undo stack has no limit of 100: it held 221 entries and all 120 moves of one Trendline went back (30.6). A change of interval is an undo step on the page ("Undo change resolution", and ⌘Z goes back to 1 day), and a change of symbol is one in the widget's stack.
- **Decision 14 is overturned.** The colour popup's `+` opens a colour picker in the same card, with a hex field and an Add button (30.3).
- **Decision 15 is overturned.** A body is hit within half its width plus 3 px (4 px at 2 px wide), a handle within 8 px (30.2).
- **Decision 17 is overturned for indicator panes.** With Trendline armed, clicks in the RSI pane draw the line there, in that pane (30.7). The Vertical line through every pane is confirmed, while its Extend is on.
- **Decision 22 is overturned.** The drawing column stays, 52 wide, at 600, 480 and 360 px, also on a fresh load at 360 (30.8).
- **Decision 23 holds, with one difference:** an empty Text goes when it is deselected (its own undo entry), but a Text with text is two undo entries, "create text" and then "change text text", not one (30.5, 30.6).
- **Decision 6 is confirmed:** a dragged stop stops one tick below the entry, a target one tick above (30.4).
- **(P) overturned:** a point's bar number counts from the chart's own index, not from 1 (30.4); a channel's text sits above the *upper* line's left end and a range's text is drawn, in the middle of the box (30.5); a range on a symbol without volume keeps its line, as "Vol 0" (30.4); the 13 Fib levels that are off each have their own colour, not #808080 (30.4); the Undo labels read "toggle log scale", "toggle percentage scale" and "toggle auto scale" (30.6); every change in the settings dialog is its own undo entry the moment it is made, and Ok adds none (30.6); "Anchor drawing" was measured, and pins a Text to the screen (30.5); a position counts only the bars inside its box (30.4).
- **Task D45's rules, in PR 7's plan, change in two places.** TradingView saves a channel's third point on the *first* point's bar (the second line's left end), not the second's; and the square on the first line moves that line so that it passes through the pointer, not by the pointer's vertical distance (30.4). The other handle rules hold.
- **Also found:** a style change from the toolbar becomes the tool's default for the next drawing of that tool, kept in `localStorage` per tool (30.3); the navigation buttons are no undo step (30.8).
- **(P) confirmed:** dashed lines dash 5 and gap 6 times the width, dotted 1 and 3 times (30.2); a Price range drawn downward keeps its colours with the label under the box (30.4); the time span is in days, never weeks or years (30.4); the Fib colour button sets every level (30.4); Open and Closed PnL are price distances (30.4); the light theme's `+` button is #000 (30.8); a colour change and a lock are one undo entry each (30.6).

### 30.1 A point on another timeframe (canvas, model, widget)

| What | Seen |
|---|---|
| Drawn on 1h | a Trendline from 5 Dec 06:00 to 6 Dec 12:00 (bars 30 hours apart), its stroke at x 487 and 667 in the pane, the two bars' middles |
| The same line on 1D | its ends at x 1057 and 1063, exactly the middles of the 5 Dec and 6 Dec day bars (bars 6 px apart). Between the bars would have put them at 1058.5 and 1066 |
| A second line, 5 Dec 18:00 to 6 Dec 23:00 | on 1D also on the 5 Dec and 6 Dec bars, though 18:00 and 23:00 are nearer the next day: the bar is the one whose time the point's time is in (the last bar at or before it), not the nearest |
| Back on 1h | both lines on their first bars again (06:00 and 12:00; 18:00 and 23:00): the saved time is kept, and 1D only draws it elsewhere |

### 30.2 Lines: dashes and hit distance (canvas, CSS cursor, widget)

| What | Seen |
|---|---|
| Style menu's values | Line 0, Dotted line 1, Dashed line 2 (the drawing's `linestyle`) |
| Dashed line, width 1, 2, 3, 4 | `setLineDash` 5 6, 10 12, 15 18, 20 24: dash 5 and gap 6 times the width |
| Dotted line, width 1, 2, 3, 4 | 1 3, 2 6, 3 9, 4 12: dash 1 and gap 3 times the width |
| Ends | butt for dashed and dotted; round for a solid line (25.4) |
| A level Trendline, 2 px, not selected; the pointer stepped 1 px across its middle | CSS cursor `pointer` from 4 px above to 4 px below the stroke's centre, `crosshair` at 5. At a fractional position, 4.5 above didn't hit and 4.99 below did, so the edge is between 4 and 5 px and rounds with the pixel |
| The same at width 1 and 4 | `pointer` to 3 px at width 1 (not 4), to 5 px at width 4 (not 6): half the width plus 3 px |
| Selected | the same distances |
| Past an end | the end's handle takes over: `default` from 0 to 8 px past the end, along the line, straight up and at 45°; at 9 px `crosshair`. The handle is there while the pointer is on the drawing, also when it isn't selected, so a line has no body hit past its ends |
| A round handle | `default` within 8 px of its centre, `crosshair` at 9 |
| A candle under the pointer | gives `pointer` too: the series is hit like a drawing |

### 30.3 The colour popup's `+` and Opacity (CSS, beh, widget)

| Part | Measure |
|---|---|
| `+` | the last button of the custom-colours row under the grid's separator: 17 × 17, radius 2px, no fill; the plus drawn as two 1 px bars 13 long, #dbdbdb in the dark theme; tooltip "Add custom color" |
| A click on it | the popup's content becomes a colour picker in the same card (248 × 246 at the same place): a row at 12, 12, 26 high, with a 26 × 26 swatch of the drawing's colour (radius 4px), a "#" and a hex field 68 × 26 (radius 4px, 1 px #2962ff line while it has the keyboard, 14px #dbdbdb, holding "2962ff" with no "#"), and "Add" at the right, 42 × 28, radius 8px, #f2f2f2 with black 14px text. Under it a saturation and brightness square 200 × 184 at 12, 50, radius 2px, in the hue, with a 14 px ring (2 px white line) on the colour; at 219, 50 a hue strip 17 × 184, radius 2px, red to red top to bottom, with a 21 × 9 marker (2 px white line, radius 2px) |
| Add | sets the drawing's colour (`ff8800` became rgba(255, 136, 0, 1)) and closes the popup |
| Where it is kept | `localStorage` `tradingview-widget.pickerCustomColors`, a JSON list of hex colours (`["#ff8800"]`). The chart page's key would carry its own prefix (`tradingview.`, not seen) |
| The new swatch | at the start of the custom row, before the `+`, 17 × 17, radius 2px, a 1 px line in its own colour like the grid's; picked, its `::after` is 15 × 15 with a 2 px #dbdbdb line and radius 6px, at −5, −5 |
| The tool's defaults | the same colour change wrote `tradingview-widget.linetooltrendline` (`linecolor`, `textcolor`), and the next Trendline drawn came out in that colour: a style change becomes that tool's default for new drawings |
| Opacity title | "Opacity", 12px/14px, #8c8c8c / #707070, at 12, 256 |
| Track | 169 × 10 at 12, 282, radius 5px: a checker pattern on #000 / #fff, over it a gradient from transparent to the colour, with a 1 px line in the colour, radius 4px |
| Thumb | a 12 × 12 circle with a 2 px line, #000 with a #fff line / #fff with a #000 line, shadow `0 1px 2px rgba(0, 0, 0, 0.5)`; its left at the value's percent of 157 px |
| % field | 47 × 26 at 189, 274, radius 4px, a 1 px line #555555 / #dbdbdb, 14px/24px #dbdbdb / #000, right-aligned with padding 0 14px 0 5px, then "%" in 14px. 50 typed and Enter made the colour rgba(242, 54, 69, 0.5) and moved the thumb to 50% |
| Card | #131313 / #fff, radius 6px, shadow `0 2px 4px rgba(0, 0, 0, 0.4)` / `0 2px 4px rgba(0, 0, 0, 0.2)`; its separator 1 px #464646 / #dbdbdb |

### 30.4 The tools (canvas, model, widget)

| What | Seen |
|---|---|
| Date range on 1h | second line "1 bars, 1h", "5 bars, 5h", "24 bars, 1d", "26 bars, 1d 2h", "49 bars, 2d 1h", "150 bars, 6d 6h" |
| Date range on 1D | "7 bars, 7d", "30 bars, 30d", "364 bars, 364d", "365 bars, 365d", "366 bars, 366d", "400 bars, 400d": days only, never weeks or years |
| Drawn leftward | "-5 bars, -5h", "-30 bars, -30d": an ASCII hyphen here, where the price numbers use U+2212 |
| Both points on one bar | "0 bars, " with nothing after the comma |
| The span is time, not bars | on FX_IDC:EURUSD 1D, 30 bars read "30 bars, 42d" (weekends counted) |
| Volume line | "Vol 28.39 K", with a narrow no-break space (U+202F) before the "K". On EURUSD, which has no volume, the line stays: "Vol 0"; a Date and price range has the same third line |
| Price range drawn downward | the label 10 px under the box (its top at the box's bottom + 10), the same colours (fill rgba(41, 98, 255, 0.15), #2962ff lines, the #222222 label), the arrow pointing down, the numbers with U+2212: "−30,272.97 (−26.82%) −3,027,297" |
| Fib retracement's colour button | its popup has no Opacity (268 high). A pick sets all 24 levels, those off too, the trend line and the labels to that colour; the fills become that colour at 0.2 |
| The 13 Fib levels that are off | 1.272 #ff9800, 1.414 #f23645, 2.272 #ff9800, 2.414 #4caf50, 2 #089981, 3 #00bcd4, 3.272 #808080, 3.414 #2962ff, 4 #f23645, 4.272 #9c27b0, 4.414 #e91e63, 4.618 #ff9800, 4.764 #089981 (model, the levels the dialog shows). The trend line's `linestyle` is 2 (dashed) |
| Parallel channel's saved points | the first two clicks, and a third point **on the first point's bar** at the second line's price there: the second line's left end. Clicks at (300, 500), (600, 400), (600, 300) saved (298, 500), (598, 400), (298, 400) |
| Drag of the first line's left end | it and the second line's left end move together (the first and third points by the same bars and price); the right ends stay: the width is kept |
| Drag of the first line's right end | only the second point moves; the second line's right end follows it, so the width is kept |
| Drag of the second line's left end | the same as the first line's left end: the first and third points move together |
| Drag of the second line's right end | the same as the first line's right end |
| Drag of the square on the first line | CSS cursor `ns-resize`. The first line moves up or down, both points by the same price, so that it passes through the pointer at the pointer's x (a drag of 30 right and 40 up on a line rising 1 in 3 moved it 30 up); the second line stays, so the width changes. The pointer's x changes nothing else |
| Drag of the square on the second line | the same for the second line: only the third point's price changes |
| A point's bar number (Coordinates tab) | the chart's own bar index: the last bar is 299 when the chart loads (the first 300 bars are 0 to 299), bars loaded later to the left are negative (−268 here), and a new bar is 300. The channel's points read 159 and 209, with the price offset 8256.11 |
| Long position, open | the box's right edge after the last bar: "Open PnL: 1,346.71, Qty: 0.027" is the last close less the entry (48,361.75 − 47,015.04) |
| Right edge before the last bar | the close of the bar at the right edge counts, not the last close: an entry at 62,041.16 read "Open PnL: 782.48" (bar 169's close 62,824 less the entry), though the target was reached at bar 188, after the box |
| Target reached inside the box | "Closed PnL: 9,312.56, Qty: 0.027" (target less entry), and the box keeps the bar and price where it was reached as a saved point |
| Stop reached inside the box | "Closed PnL: −9,312.56, Qty: 0.027", the same; the second line stays "Risk/reward ratio: 1" |
| Stop dragged above the entry | stops 1 tick (0.01) below it: `stopLevel` 1. The labels then read "Stop: 0.01 (0.000%) 1, Amount: 998.39", "Qty: 161.183" |
| Target dragged below the entry | stops 1 tick above it: `profitLevel` 1, "Risk/reward ratio: 0" |
| Stop and target handles | CSS cursor `ns-resize` |
| Qty and the amounts (derived, not measured) | TradingView's post "Leverage in Long and Short Position tools" (tradingview.com/blog/en/leverage-in-long-and-short-position-tools-54658) gives `Qty = min(QtyRisk, QtyLvg)`, `QtyRisk = RiskSize / (|Entry − Stop| · PointValue) / LotSize`, `QtyLvg = AccountSize · Leverage / Entry · PointValue / LotSize`. With a point value of 1 it is the only formula found that gives the row above: 161.183 is 1000 · 10,000 / 62,041.16 (the entry of "Right edge before the last bar", assumed the same here), and 998.39 is 1000 − 161.183 · 0.01, so the amount at the stop is `Size − Qty · Lot · StopDistance`, not `Size − Risk`. 25.6's "Qty: 0.027" at an entry of 65,260 (250 / 9,312.56) needs a leverage above 1.75; a default leverage of 10,000 fits both and is what the app uses (P) until the Leverage field's default is read. 10,000 is also the square of a 0.01-tick symbol's price scale, so the factor may not be the leverage at all: still to measure is the field's default and 30.4's one-tick stop repeated on a symbol with another tick size (FX at 0.00001). The "782.48" of the row "Right edge before the last bar" is the label as read; its close "62,824" is 62,823.64 rounded |

### 30.5 Text (canvas, beh, widget)

| What | Seen |
|---|---|
| Text left empty, then a click elsewhere | the drawing goes; the undo stack gets "remove deselected empty line tools" |
| Text left empty, then Esc | the box closes, the Text stays selected with "Add text" at half opacity (rgba(41, 98, 255, 0.5)); the click that deselects it removes it |
| Text typed, then Esc | kept with its text, still selected, the keyboard back on the page |
| A Parallel channel's Text tab | the text is drawn 11 px above the **upper** line's left end, along the line, left-aligned, 14px in the text colour (alignment "Top" and "Left"). With the third click below the first line the upper line is the first; with it above, the second |
| A Price range's and a Date range's Text tab | drawn, in the box's middle (x and y), centred, 12px in the text colour, selected or not |
| "Anchor drawing" on a Text's toolbar | between Lock and Remove, tooltip "Anchor drawing", `aria-pressed` false. A click presses it (one undo entry, "anchor objects"); the text then keeps its place on the screen while the chart is panned and zoomed (after a pan and a wheel zoom its bar was 193 px left of where it had been, and the text hadn't moved). The saved point stays as it was |

### 30.6 Undo (beh, model; labels are the page's Undo button's `aria-label`)

| What | Seen |
|---|---|
| A colour from the toolbar | one entry, "change line tool(s) color"; the Style menu "change line tool(s) line style" |
| Lock | one entry, "lock trendline"; the button becomes Unlock ("unlock trendline") |
| The settings dialog | each control changed is an entry at once, as the drawing changes behind the dialog ("change trendline middle point visibility", "change trendline price labels visibility"); Ok adds nothing. ⌘Z after Ok undid only the last change |
| A Text | "create text", then "change text text" when its text is set: two entries |
| A handle's drag (2026-12-09, 11:19–11:38 UTC, the same widget) | one entry, "change point": a Trendline's and a Ray's round handles and a Vertical line's square one alike |
| 120 drags of one Trendline | 120 entries "move drawing(s)"; the stack then held 221 entries. 121 ⌘Z took back all 120 moves and the unlock before them |
| Also in the stack | "change resolution", "change symbol", "anchor objects", a pane height dragged (an entry without a name), "scale price" for a drag and for a double click on an indicator's axis |
| Not in it | a pan, the wheel, the navigation buttons (30.8) |
| page: ⌥L, ⌥P, ⌥I | "Undo toggle log scale", "Undo toggle percentage scale", "Undo invert scale"; ⌘Z put each back and the button to "Undo", disabled |
| page: the price axis's A button | "Undo toggle auto scale" |
| page: 1 hour picked in the interval menu | "Undo change resolution"; ⌘Z went back to 1 day |

### 30.7 Indicator panes (canvas, CSS, beh, widget with RSI)

With `studies=RSI%40tv-basicstudies` the price pane is 1144 × 459 at 57, 43 and RSI's 1144 × 229 at 57, 503.

| What | Seen |
|---|---|
| ⌥V in the price pane | the Vertical line is stroked from 0 to 459 in the price pane and from 0 to 229 in RSI's: through every pane. With its Extend off, only in the price pane |
| Trendline armed, two clicks in RSI's pane | a Trendline in that pane, belonging to RSI (it scales with RSI's axis) |
| The line between the panes | 1 px, #222222, at y 502, from the pane's left to the price axis's right; a hit strip 7 px high (499 to 505), CSS cursor `row-resize`; under the pointer the strip is rgba(68, 138, 255, 0.2) |
| Dragging it | both panes resize as it moves; 100 px up made them 359 and 329. Each pane stops at 30 px (658 and 30, 30 and 658); one undo entry per drag |
| RSI's price axis | CSS cursor `ns-resize`. A drag stretches RSI's range about its middle with the rule of 24.10 (a press 132 px above the axis's bottom and 50 px down made the range 74.6 into 103.8, 1.392 times, as (132 + 0.2 × 228) / (82 + 0.2 × 228) gives) and turns RSI's auto-scale off; the price pane's stays on. A double click turns it on and puts the range back |

### 30.8 The page's own controls (CSS, canvas, beh, page)

| Part | Measure |
|---|---|
| `+` button, light theme | the 21 × 21 box is #000 with left corners radius 2, the plus (two 8 × 1 bars) and the ring of radius 7 white, as in the dark theme (24.8) |
| Navigation row | `controlBar`, 184 × 24 at 382, 677 (the pane at 56, 42, 794 × 691): its bottom 32 px above the pane's bottom. Buttons 24 × 24, radius 4px: Zoom out at 390, Zoom in 422, Scroll to the left 462, Scroll to the right 494, Reset chart view 534 (8 px between the two of a pair, 16 between pairs). Fill #222222 / #fff, icon 18 × 18 in #b8b8b8 / #000, shadow `0 2px 4px rgba(0, 0, 0, 0.4)` / `0.2`; under the pointer #f2f2f2 in the light theme (read on the last-bar button) |
| Scroll to the most recent bar | 24 × 24 at 806, 677, 20 px in from the pane's right edge, the same look |
| When the row shows | while the pointer is in a zone from about 100 px left of the row to about 100 px right of it (x 282 to 666), and from about 75 px above it (y 602) down through the time axis. Opacity fades over 0.3 s (`opacity 0.3s, visibility 0.3s`); it stays while the pointer stays. Reset chart view is there, but transparent, until the view differs from the default |
| When the last-bar button shows | only when the last bar is off the screen and the pointer is within its own zone: from about 100 px left of it to the price axis's right edge, and from about 75 px above it (fade 0.4 s) |
| Tooltips | the button's name and keys, 24 high, centred on the button, 4 px above it: "Zoom in" ⌘ + (142 wide), "Zoom out" ⌘ and a minus drawn as an icon, "Scroll to the left" and "Scroll to the right" an arrow key each (icons, not read), "Reset chart view" ⌥ R, "Scroll to the most recent bar" ⌥ ⇧ → |
| A click | Zoom in: bar spacing 6 → 7.346 → 8.993 (×1.224 a click), the right offset kept at 10; Zoom out the reverse. Scroll to the left: the right offset 10 → 9 → 8, one bar a click; Scroll to the right +1. Reset chart view: spacing 6 and offset 10. The last-bar button from an offset of −60: offset 10, spacing kept. None is an undo entry |
| Values tooltip on long press | a press held still on a bar: the box appears 697 ms after the press (`MutationObserver`, one press). 233 × 164, its left 12 px right of the pointer and its middle level with it; #131313 (dark), radius 6px, shadow `0 2px 4px rgba(0, 0, 0, 0.4)`, padding 10px 16px. Six rows 24 high (3 px above and below an 18 px line): Open, High, Low, Close, Change ("−1,016.15 (−1.34%)"), Vol ("9.46 K"); the name 13px/18px #dbdbdb, the value 13px/18px 600, right-aligned, in the bar's colour (#f23645 on a falling bar) |
| Values tooltip, light theme and tolerance | measured in 30.12: #fff, names #000, shadow `0 2px 4px rgba(0, 0, 0, 0.2)`; any move during the delay cancels it; the delay is 404 ms, and the 697 ms above was a first press |
| While held | moving the pointer moves the box with it and shows the bar under it; the chart doesn't pan. At x 800 the box still opened to the right, over the price axis |
| When it goes | on release |
| Narrow window | at 600, 480 and 360 px wide the drawing column is there, 0, 42, 52 × 758, with all its buttons; at 600 the right toolbar is gone. A reload at 360 wide gave the same |

### 30.9 The scale menus once more (CSS, page)

| Menu | Measure |
|---|---|
| Price scale (right click on the axis) | 278 wide with room to its right (30.12; this pass's 270 was out of date), opened at the pointer's height and moved left to end at the window's edge. Rows 32 high, lines between groups 13: Auto (fits data to screen) ✓, Lock price to bar ratio (its ratio, "493.0585", at the right), Scale price chart only, Invert scale ⌥ I — Regular ✓, Percent ⌥ P, Indexed to 100, Logarithmic ⌥ L — Move scale to left — Labels ›, Lines ›, Plus button ✓ — More settings… |
| Marks | a checked row has a 28 × 28 check mark at x 8, in #b8b8b8; the Regular to Logarithmic group, a choice of one, uses the same check mark, not a dot. Names start at x 40 |
| Submenu rows | a chevron 10 wide at x 240 |
| The gear's row | More settings…, its gear 28 × 28 at x 8 |
| Time scale (right click on the axis) | 160.7 wide (30.12), at the pointer's x, moved up to end at the window's bottom: Time zone ›, Session breaks — More settings… (gear at x 10, 30.12); the chevron an 18 box at x 133 |
| Time zone submenu | to the right, its left edge 6 inside the menu's right edge (30.12), 258.2 wide (30.12), as high as the window (0 to 800) and scrolled; 99 rows of 32: UTC ✓ (the check at x 8), Exchange, then the cities with their offsets ("(UTC-10) Honolulu" …) |

### 30.10 A selected drawing's price label (canvas, widget, 2026-12-09, 11:19–11:38 UTC)

From the side-by-side comparison of stage 2's PRs 2 and 4 with the chart widget of sections 25 and 30, read through the widget's own canvas calls, dark theme, 1280 × 800.

| What | Seen |
|---|---|
| A selected drawing's price label | from x 1 to 74 of the widget's 78 px price axis (73 wide, ending 4 px before the axis' right edge), 17 high, centred on the price, right corners radius 2, as 25.3 has it |
| Beside it | a second piece 3 × 17 at x 75 to 78, fully rounded (radius 1.5), in the label's colour |
| Which labels | every price mark of a selected drawing and of one being placed: Trendline, Ray, Extended line, Horizontal line, Horizontal ray, Crossline, and the preview |
| A label that stays on a drawing that isn't selected | no second piece |

### 30.11 Drawings against the series (canvas, model, widget, 2026-12-09, 13:13–13:16 UTC)

The chart widget of sections 25 and 30 (BINANCE:BTCUSDT, 1D, dark, 1280 × 800), read through the page's own canvas calls (a hook on `CanvasRenderingContext2D` installed before the page's scripts) and the chart model's z-orders. A Rectangle (⌥⇧R) and a Trendline (⌥T) were drawn over candles, and one redraw of the pane's canvas (2288 × 1378 at ratio 2, after a press of ←) was read in each state. `localStorage` of `s.tradingview.com` was saved before and put back after (7 of 7 keys equal, nothing extra).

| What | Seen |
|---|---|
| Z-orders in the model | series 0, volume −10000, Rectangle −15000, Trendline −12500: each new drawing half way from the last to the volume (the comparison of PR 6 saw −15000, −12500, −11250, −10625, −10313) |
| Nothing selected, the pointer off the drawings | call 0 the background, 1–29 the grid, 30 the Rectangle's fill and 31 its `strokeRect`, 32 the Trendline, 33–218 the volume, 219–1414 the candles: every drawing **under** the volume and the candles, over the grid |
| The Rectangle selected | the Trendline (30) and the volume (31–216) and the candles (217–1412) first, then the Rectangle (1416–1417) and its handles (1420 on): the selected drawing is drawn **over** the candles |
| The Trendline selected | the Rectangle (30–31), the volume (32–218), the candles (219–1421), then the Trendline (1425) and its handles: the same |
| The pointer on the Trendline, nothing selected | the Trendline (1445) and its four handles after the candles (32–1234): the drawing under the pointer is drawn over them too; CSS cursor `pointer` |
| Measure | on the chart page it is drawn over everything (the comparison of PR 6) |


### 30.11 The selected drawing's toolbar and dialog beside TradingView (PR 5, to compare)

What stage 2's PR 5 drew from 25.2, 25.5, 8.4 and 30.3, written for the side-by-side comparison of its Task D39, which the controller runs on the widget (`https://s.tradingview.com/widgetembed/?symbol=BINANCE%3ABTCUSDT&interval=D&theme=dark&style=1&hide_side_toolbar=0`, and `theme=light`) and, for the right-click menu, on the chart page, at 1280 × 800, against the golden images `shell-draw-toolbar*`, `shell-draw-settings-*`, `shell-draw-menu*` and `kit-styles-*`. Each row is what to read on TradingView, and what TradeCraft has.

| What to compare | TradeCraft |
|---|---|
| The card's place with a Trendline selected | left edge on the window's middle, top 10 dp under the chart's; kept on the chart (with the side panel open the chart ends before 640 + 322, and the card's right edge is on the chart's) |
| The card | 38 high, #131313 / #fff, radius 6, the kit's two-layer shadow `0 3px 9px` and `0 0 2px` |
| The grip | 24 × 38; six dots of 2 dp at x 8 and 14, y 13, 18 and 23; square at 1×, round from 2× |
| Trendline's buttons | Line tool colors, Line tool text colors, Line tool width (70), Style, Settings, Lock, Remove: 322 dp; TradingView's 360 has More |
| An icon button | 38 × 38, icon 28 at 5, 5, under the pointer a 34 square at 2, 2 with radius 6 in Hover (#222222 dark, #f2f2f2 light): the dark fill wasn't measured |
| A colour button | a 16 dp icon at 11, 7 (our pencil, serif T and bucket), a bar 22 × 4 radius 2 at 8, 19 in the colour: read the bar's y on TradingView |
| The width button | a line 18 long at x 10 as thick as the width, then 7 dp, "2px" in 14 sp |
| The tooltip | the button's name above it; its gap to the card |
| The popups | 2 dp under the card, left edges on the button's |
| The width menu | 80 wide, rows 32, a line 18 long at 13 (the icon column at 8), the label at 40; the current row picked |
| The style menu | 138 wide, rows 32, icon 28 at 8, the name at 40 |
| The colour popup with Opacity | 250 × 318 (the widget's is 248); the line 12 under the grid; the own colours and the "+" at y 224; "Opacity" at 12, 256; the track at 12, 282; the field 47 × 26 at 189, 274: read each on TradingView |
| The picker | 248 × 246; the swatch, the field, Add, the square and the strip at 30.3's places |
| The dialog's card | 380 wide in the window's middle, the header, the tabs Style, Text, Coordinates |
| A tab's rows | 50 high; the controls 20 dp after the widest name; the colour and width button 75 × 34, a colour 34 × 34, a select 180 or 100 × 34, a number 70 × 34 |
| The Coordinates tab | a point's price field (120, P) and bar number field (70, P) and their gap (8, P): read TradingView's widths |
| The right-click menu on a drawing (page) | rows Lock, Remove with ⌫, a line, Settings…; rows 32, the label at 40, the hover fill to the card's edges, the keys 12 sp #636363 / #9c9c9c; read the page's real rows, icons and width (section 27 if it exists) |

Differences that stay, with their reason:

| Difference | Reason |
|---|---|
| No More button on the toolbar | Stage 7 (overview, "Differences from TradingView that stay") |
| No Template select, no Visibility tab, fewer rows in the dialog | Overview, decision 13 |
| The dialog's text is one line inside the 334 × 94 box | The kit's field of several lines is Task D54's (PR 9) |
| Our icons on the colour buttons and in the menus | Our own icons, never TradingView's |
| The colour popup on the chart page is 250 wide, the widget's 248 | 8.4 measured 250 on the page; the picker keeps 30.3's 248 |
| The right-click menu opens 4 dp under the pointer | The kit's menus hang 4 dp from what they open at (P) |
| An undo label for a width, a font size and each of the dialog's rows | Our words, "change <name> <what>" (P): 30.6 read only the colour's, the style's, Lock's and two dialog rows' |

**Compared on 2026-12-09** (18:01–18:18 UTC, the side-by-side pass of stage 2's menus: TradingView's widget, `www.tradingview.com/chart/` and TradeCraft's page at 1280 × 800, pixel ratio 1, dark and light; `.superpowers-compare/stage-2-menus-compare.md`, items 5, 6, 7, 10, 14, 15 and 20). What TradingView has, and what PR 5 now does:

| What | TradingView | PR 5 |
|---|---|---|
| A colour button's bar | 22 × 4 at x 8, **y 27** in the 38 px button, 4 px under the 16 px icon at 11, 7 | the same; the three icons fill their 16 dp box |
| The toolbar's tooltip | above the card, 2 px over it (y 27 to 51 over a card at 53), also where that covers the header | the same (kit.Tip.Gap) |
| The colour popup's lower block | the line under the grid at y 214, the `+` 17 × 17 at 12, 230, "Opacity" at 12, 262, the track at 12, 288, the field at 189, 280, 12 px under the field to the card's bottom; the card 318 high | the same. With Line the thickness and the style follow 6 dp lower, closer together, in the same 436 (P) |
| The dialog's Style tab (Trendline) | Line (the colour and width button and two line-end selects), Extend, Middle point, Price labels, INFO, Stats, Stats position, Always show stats; **no Style row**: the line's style is in the colour and width popup | Line alone; the other rows aren't built (decision 13) |
| The dialog's Text tab | the colour (34 × 34) and the font size (select 100 × 34) on one row with no name; the text box 334 × 94; Text alignment, two selects of 100 × 34, Top and Center | the same; the alignment is saved as `style.textAlign`, "top center", with each tool's default (Middle on a Horizontal line, Bottom on a Horizontal ray, 25.4) |
| The dialog's Coordinates tab | rows "#1 (price, bar)", "#2 (price, bar)"; the price with the symbol's decimals (`65190.91`) in a 100 × 34 field with step buttons (an input of 70 and the buttons' 22), the bar number (`193`) in another; 8 between them; the controls at x 132.9 | the same, the controls 20 after the widest name; a step is a tick of the price and one bar. A point of one part reads "(price)" or "(bar)" (P) |
| The grip's dots | `#555555` / `#b8b8b8` (computed, the widget) | drawn in those colours (FloatingBg's and Grip's tokens), and so in CI's golden images (each 2 × 2 dot exact at 1×). The page in Chrome showed `#4b4b4b` / `#c8c8c8`, about 78% of the colour over the card, on these dots alone; not explained yet |

### 30.12 The chart's menus and controls beside tradingview.com (stage 2, PR 10)

2026-12-09, 18:01–18:18 UTC, measured today beside PR 10's head (7190e7a) for its review: Chrome through the Playwright tools, 1280 × 800, pixel ratio 1, not signed in, BINANCE:BTCUSDT on 1D, dark and light; the chart page for the menus and controls, the widget with RSI for the panes. **CSS** is `getBoundingClientRect` and `getComputedStyle`, **beh** a click, a key or a timed press read with `MutationObserver`. Both origins' `localStorage` was saved first and put back after, key by key.

| What | Measured |
|---|---|
| Every right-click menu (chart, price scale, time scale, submenu) | card radius 10; padding 6 above and below; rows 32 high, inset 6 from each side of the card; the hover a 6-radius rounded rectangle on the inset row, #222222 / #f2f2f2; lines 13 high with a 1 px #303030 / #ebebeb line across the inset row; check and icon box 28 at x 10; names at x 42, 14px/18px #b8b8b8 / #000; key hints 12px/16px #8c8c8c / #707070, ending 10 before the card's right edge; a submenu's chevron an 18 box 28 from the card's right edge, #8c8c8c / #707070 |
| Where it opens (beh) | its top left corner exactly at the pointer; moved up to end at the window's bottom when it doesn't fit (the chart menu opened at y 600 went to 371; the time scale menu opened at 745 ran from 679 to 800) |
| The chart's menu | 355 × 429, 16 rows: Copy price 71,845.10 · Paste ⌘ V — Add alert on BTCUSDT at 71,845.10… ⌥ A · Sell 1 BTCUSDT @ 71,845.10 limit ⌥ ⇧ S · Buy 1 BTCUSDT @ 71,845.10 stop · Add order on BTCUSDT at 71,845.10… ⇧ T — Lock vertical cursor line by time — Table view · Object tree — Remove 1 indicator — Settings…; icons on Add alert, Sell, Buy, Add order and Settings (the price was above the last close; 10 saw Buy … limit ⌥ ⇧ B and Sell … stop below it) |
| The price scale's menu | 278 × 480 opened with room to its right, the rows of 10; Labels › 298.8 × 345 and Lines › 258 × 172 open to whichever side has room, moved up to end at the window's bottom |
| The time scale's menu | 160.7 × 121; the chevron an 18 box at x 133 |
| The time zone submenu | 258.2 wide, its left edge 6 inside the menu's right edge; as high as the window (0 to 800), scrolled, 99 rows; UTC ticked on a fresh chart, and the clock reads "18:03:46 UTC": UTC is the default zone |
| The `+` button | a click opens a menu 355 × 198, its right edge on the pane's edge and its top on the box's bottom: Add alert on BTCUSDT at 71,845.10… ⌥ A — Sell 1 BTCUSDT @ 71,845.10 limit ⌥ ⇧ S · Buy 1 BTCUSDT @ 71,845.10 stop · Add order on BTCUSDT at 71,845.10… ⇧ T — Draw horizontal line at 71,845.10 ⌥ H. Under the pointer the box is #636363 / #555555, CSS cursor `pointer` |
| Navigation buttons | under the pointer #222222 in the dark theme (no change; icon #b8b8b8) and #f2f2f2 in the light; light shadow #dcdcdc, #e4e4e4, #eeeeee in the 3 px under a button; tooltips with keys in boxes #636363 ("Zoom in" ⌘ +, 142 × 24) |
| Values tooltip, light theme | box #ffffff, radius 6, shadow `0 2px 4px rgba(0, 0, 0, 0.2)`, no border, padding 10px 16px; names #000000 13px/18px 400 at x 16; values 13px/18px 600 in the bar's colour, right-aligned to x 217 of 233; the same 233 × 164 and place as in the dark theme |
| Values tooltip, delay (beh) | 403.0, 403.3, 403.8, 404.4 (dark), 408.8, 404.2, 404.6, 403.6 ms (light) from `mousedown` to the box; the page's first press took 622 ms while the box's node was made; 30.8's 697 ms was probably a first press |
| Values tooltip, tolerance (beh) | 0 px: any `mousemove` while the button is held cancels the box (+1 px across, +1 px down, +0.4 px, and a move to the same coordinates, each 150 ms after the press, gave no box 1 s later); once the box shows, a 40 px move moves it |
| Panes (widget, RSI) | as 30.7: the line, the 7 px strip with `row-resize`, its tint, a drag of 100 px, 30 least, no double click, the axis's `ns-resize` and its 1.392 stretch |

What the app does where this wasn't measured, and still differs (P): the rows of what isn't built are shown disabled in the three menus and the `+`'s; the alert and order rows have no icons; in an indicator's pane the chart's menu copies the pane's value and has no alert or order rows; a right click on the `+` or a navigation button opens the chart's menu, and on a pane line nothing; a finger's tolerance during the hold's delay is a tap's; the box stays inside the chart at its right edge; navigation tooltips print only ⌥ R; a pane's scale menu has Auto, Regular and Logarithmic; the drawing's own right-click menu (Lock, Remove, Settings…) is still unread (a visitor can't draw on the chart page).

---

## 31. Layouts, compare and replay as a visitor

2026-12-09, 10:47–11:04 UTC, for stage 3's Task LM1. Chrome through the Playwright tools, 1280 × 800, pixel ratio 1, not signed in, `https://www.tradingview.com/chart/?symbol=BINANCE%3ABTCUSDT&interval=D`, dark, then light with `&theme=light` and back with `&theme=dark`. A visitor's page refuses Compare, Bar replay and Save with a sign-up card, so the compare rows are on TradingView's chart widget, as in sections 25 and 30: `https://s.tradingview.com/widgetembed/?symbol=…&interval=D&theme=dark&style=1&hide_side_toolbar=0&withdateranges=1&allow_symbol_change=1&compareSymbols=…`, where `compareSymbols` is a JSON list of `{symbol, position}` (BINANCE:ETHUSDT on BTCUSDT; NASDAQ:MSFT on NASDAQ:AAPL). **CSS** is `getBoundingClientRect` and `getComputedStyle`; **beh** a click, a hover or a key; **model** the page's own objects read in the page (`TradingViewApi` on the chart page, `chartWidget.model()` in the widget: a source's properties, the main series' `firstValue`, the studies' colour rotator); **drawer** the Keyboard shortcuts drawer's rows (⌘/), found with its "Find shortcut" field. Colour pairs are dark / light. A grid's icon is described by its cells, never traced.

Left as found: `localStorage` of both origins was copied before the pass (www.tradingview.com: 37 keys; s.tradingview.com: 7) and put back key for key on its own origin after it, then compared again: equal. The pass had added `signupSource` and `tradingview.IndicatorsWidget.menu.savedTab` on www and rewritten the series' interval keys there; in the widget it had added `tradingview-widget.enable_symbol_labels_on_inserting_compare_once`, turned the scale's symbol labels on and stored AAPL as the symbol. tradingview.com without www wasn't visited. The page was left dark, on BTCUSDT, 1 day, candles, one chart, nothing compared or saved. Nothing was clicked on the sign-up and upgrade cards but their Close button or Esc. The browser was closed.

**What this changes in the stage 3 overview** (its decisions, its table "What couldn't be measured" and the PR plans):

- **(P) overturned: the compare colours.** The first five compares are #3179f5, #00c853, #ff9800, #26c6da, #c51162, from a loop of 15 (31.5), not the browser's #ff9800, #e91e63, #00bcd4, #8bc34a, #9c27b0. The width, 2, holds.
- **(P) overturned in part: what Same % scale measures from.** The first visible bar holds, but the main series measures from that bar's **open**, on candles and on a line chart; a compare measures from its own first visible bar's close (31.5). Stage 1a's percent scale (`chart.conv` in `internal/desktop/chart/frame.go`) measures from the close, so L15 and the scale of stage 1a both need the open for the main series.
- **Decision 3's new ids collide with TradingView's.** TradingView names its 55 grids itself (`s`, `2h`, `2v`, `3h`, … `16c4`; 31.2). Its `2h` is two columns and `2v` two rows, the reverse of the browser's `2v` and `2h`; L12's proposed `3v` (three columns), `3h` (three rows), `4v` and `4h` mean the reverse of TradingView's ids of the same names. The browser's eight keep their meaning as decision 3 says; the other ids are L12's to choose with this in mind.
- **(P) settled: the Layout setup menu.** Chart-count order holds (rows 1 to 10, 12, 14, 16), but there are 55 grids drawn with 47 different pictures, not about 30 icons (the file map's count), and the rows are 41 px apart, not 40 (31.2).
- **The Compare dialog has no title** (PR 8's architecture says "with Compare's title"): it is a card 840 × 565 that starts with the search field, and the type filters show only once something is typed (31.4). The three trailing buttons of the (P) hold: "Same % scale", "New price scale", "New pane".
- **New default: Crosshair sync is on** in a new layout of one chart; the other four switches are off (31.3). Today's browser version starts with `syncCrosshair: false`, so decision 5's per-layout sync needs the default for a layout without `sync`.
- **Keys for L20 and L38:** ⌥↵ toggles maximize, as the (P) said, and so does ⌥ + click; ⇧ + drag moves the edges of several charts at once; a double click resets the layout grid; Tab and ⇧Tab move between charts. Replay's ⇧↓ and ⇧→ confirm H3, and there is no key to step back (31.7).
- **Confirmed:** a free account (Basic) has one chart per tab, so every grid row of the table stays "Paid" (31.2); "Compare symbols" is the button's tooltip (31.1).
- **Also found:** the first compare added to a chart turns the price scale's symbol labels on, once (31.5).

### 31.1 The header's buttons at 1280 (CSS, beh)

The same buttons as section 2 measured at 1440. The right group sits 160 further left (the window is 160 narrower); in the left group only Replay moved, because the interval button reads "D" here (37 wide) and "3M" there (40.8). Each button's hover is section 2's 34 × 34 square at inset 2, radius 6, #222222 / #f2f2f2. Tooltips are section 1.4's, 4 px under the header (y 42), centred on the button.

| Button (aria-label) | Box | Inside | Tooltip |
|---|---|---|---|
| Compare symbols | 188, 0, 38 × 38 | padding 0 5; an icon box 28 × 28 at 193, 5 | "Compare symbols", no keys, 127 × 24 at 143 |
| Bar replay | 549.6, 0, 90.2 × 38 | padding 0 10 0 5; icon box 28 × 28 at 554.6; the label "Replay" 14px 400, #b8b8b8 / #000, at 586.6 | "Bar replay", 79 × 24 at 555 |
| Layout setup | 797.3, 0, 38 × 38 | no padding; an icon box 21 × 19 at 805.8, 9.5 (centred), showing the current grid: for one chart a rounded rectangle 19 × 17 with a 1 px line and corners of radius 2.5, in #b8b8b8 / #000 | "Layout setup", 96 × 24 at 768 |
| Save all charts for all symbols and intervals on your layout | 835.3, 0, 65 × 38 | padding 0 6 0 5; the label "Save" 14px 400 at 851.7, 10.8; under it a second "Save", 10px/10px, #2962ff, hidden while nothing is unsaved | the label in full on two lines and ⌘ + S: 420 × 42 at 657 |
| Manage layouts | 900.3, 0, 24 × 38 | a chevron 8 × 4 at 908.3, 17; its hover square is 20 × 34 at inset 2, radius 6 | "Manage layouts", 113 × 24 at 855 |

Save and Manage layouts share one wrapper 89 wide; Layout setup stands alone before it.

A visitor's clicks: Bar replay opens a sign-up card (616 × 569 at 332, 116, radius 16, #131313, a 28 × 28 Close at its top right, a sign-up button and a link to the feature's help page) and the button stays unpressed; Save opens the same kind of card about saving the chart; Compare opens its dialog (31.4), whose adds are refused the same way.

### 31.2 The Layout setup menu (CSS, beh, dark then light)

The menu card opens under the button, its left edge on the button's left (797.3) and its top at 40, 2 under the header: 428 × 747 at 1280 × 800, no scrolling. It is section 1.4's menu (the glass, the shadow) with radius 10. Inside, 13 rows of grids, then 8 px, then the sync rows (31.3); the first row's top is 13 below the card's top and the last switch row ends 10 above its bottom.

| Part | Measure |
|---|---|
| A grid row | 404 wide inside 12 px of padding at each side; a label column 18 wide holding the chart count ("1" … "16"), 13px, #808080 in both themes, then the row's buttons from x 30 of the card. The row is 28 high (1 px padding on top) |
| Between rows | 6 px, a 1 px line #303030 / #ebebeb across the 404 px, 6 px: rows are 41 px apart (53, 94, 135 … 545) |
| A grid button | 29 × 27, radius 4, padding 4, holding a 21 × 19 icon; 10 px between buttons. Eight grids have a 19 × 17 icon in a 27 × 25 button, 1 px lower (marked "small" below) |
| At rest | no fill, icon #b8b8b8 / #000 |
| Under the pointer | fill #222222 / #f2f2f2, icon #c9c9c9 / #000 |
| The current grid (`aria-checked`) | fill #f2f2f2, icon #000 / fill #222222, icon #fff |
| Tooltips | none on the grid buttons |
| Icons | an outline of about 19 × 17 (a 1 px line, rounded corners) cut into cells by 1 px lines, the cells as below |
| A click on a grid of more than one chart | an upgrade card titled for several charts per tab, 616 × 618 at 332, 91, radius 16, #131313: it says the plan has a limit of one chart per tab and names the free Basic plan with 1 and the next plan, Plus, with 4 (2026-12-14; 2 on 2026-12-09). Esc closes it; the grid stays one chart (`TradingViewApi.layout()` is `s`) and the menu is closed |

The grids, row by row in their order, with TradingView's id (the button's `aria-label`) and the cells of its icon. Rows 11, 13 and 15 don't exist.

| Charts | Grids (id: cells) |
|---|---|
| 1 | `s`: one cell |
| 2 | `2h`: two columns · `2v`: two rows |
| 3 | `3h`: three columns · `3v`: three rows · `3s`: a column on the left, two rows on the right · `3r`: two rows on the left, a column on the right · `2-1`: two on top, one below · `1-2`: one on top, two below |
| 4 | `4`: two by two · `4v`: four rows · `4h`: four columns · `4s`: a column on the left, three rows on the right · `4s-l`: three rows on the left, a column on the right · `1-3`: one on top, three below · `3-1`: three on top, one below · `2-2-l` (small): two columns on the left, two rows on the right · `2-2-r` (small): two rows on the left, two columns on the right · `2-2`: two side by side in the top half, then two full-width rows |
| 5 | `1-4`: one on top, four below · `5h`: five columns · `5v`: five rows · `5s`: a column on the left, four rows on the right · `5s-l`: four rows on the left, a column on the right · `2-3`: two on top, three below · `3-2`: three on top, two below · `4-1`: four on top, one below · `2-3-l` (small): two columns on the left, three rows on the right · `2-3-r` (small): three rows on the left, two columns on the right |
| 6 | `6`: three columns by two rows · `6h`: six columns · `6v`: drawn as five rows · `6c`: two columns by three rows · `2-4`: two on top, four below · `4-2` (small): four on top, two below |
| 7 | `4-3` (small): four on top, three below · `7h`: drawn as six columns · `7s` (small): a column on the left, five rows on the right |
| 8 | `8`: four columns by two rows · `8c`: two columns by four rows · `8h`: drawn as six columns · `8v`: drawn as five rows |
| 9 | `9s`: three by three · `5-4` (small): five on top, four below · `9h`: drawn as six columns · `9v`: drawn as five rows |
| 10 | `10c5`: five columns by two rows · `10h`: drawn as six columns · `10v`: drawn as five rows |
| 12 | `12c6`: six columns by two rows · `12c4`: three columns by four rows · `12h`: drawn as six columns |
| 14 | `14c7`: drawn as six columns by two rows |
| 16 | `16c8`: drawn as six columns by two rows · `16c4`: four by four |

So 55 grids and 47 pictures: `6v`, `8v`, `9v` and `10v` share the five-row picture; `7h`, `8h`, `9h`, `10h` and `12h` the six-column one; `14c7` and `16c8` the six-by-two one. In the light theme the card is white with section 1.4's light shadow and the row lines #ebebeb.

### 31.3 The sync rows (CSS, beh)

| Part | Measure |
|---|---|
| Header | "Sync in layout", upper case, 11px/16px, weight 400, letter-spacing 0.4px, #808080 in both themes; padding 10 12, 36 high |
| Rows | Symbol, Interval, Crosshair, Time, Date range, in that order; each 32 high (padding 5 12), the whole 428 wide, no gap between them |
| Label | 14px/18px, #b8b8b8 / #000; #c9c9c9 under the pointer (dark) |
| Hint | an info icon 18 × 18, #555555 / #b8b8b8, 7 px after the label. Its tooltip is above it, 8 px off, centred, section 1.4's body with a maximum width of 310 (one line is 24 high: Symbol's is 298 × 24). What each says, in short: Symbol and Interval, a change goes to every chart of the layout; Crosshair, the crosshair is shared by the layout's charts; Time, a click on a chart makes every chart show the same moment; Date range, a range change goes to every chart. TradeCraft writes its own sentences |
| Switch | 38 × 20 at the row's right, 12 px in; a track of radius 20 with a 1 px line in its own fill. Off: #636363 / #9c9c9c. On: #f2f2f2 / #222222. The thumb is a circle 14 × 14, #222222 / #fff, 3 px in from the track's left when off and from its right when on |
| Defaults, a visitor's one-chart layout | Crosshair on; Symbol, Interval, Time and Date range off |
| With one chart | every switch is `aria-disabled` and a click changes nothing, though they are drawn as above and the rows still answer the pointer. How a disabled switch differs from an enabled one wasn't seen (a second chart needs a paid plan) |

### 31.4 The Compare dialog (CSS, beh, model)

| Part | Measure |
|---|---|
| Card | 840 × 565 at 220, 118: symbol search's card (section 3.1, its fill, radius 20, shadow and scrim in both themes) but 115 shorter and centred in the window's height |
| Title, close button | none: the first row is the field |
| Field row | padding 16 20 4; the field 800 × 40 at 240, 134, radius 8, no fill and no line; a magnifier icon 28 × 28 at its left in #8c8c8c / #707070; the input 16px/24px, #b8b8b8 / #000, placeholder "Symbol, ISIN, or CUSIP", typed text in upper case |
| Empty field | a heading "Recent symbols" (upper case, 11px/16px, #8c8c8c, padding 16 20 8) over the rows. A visitor without compares sees six defaults: SPX, NDQ, DJI, NI225, DEU40, UKX (the page's list is SP:SPX, TVC:NDX, DJ:DJI, TVC:NI225, TVC:DEU30, TVC:UKX) |
| Something typed | a row of type filters under the field (y 186): All, Stocks, Funds, Futures, Forex, Crypto, Indices, Bonds, Economy, Options, More. Pills 28 high, radius 14, padding 0 11, 14px, 4 apart, a 1 px line in their own fill. All is selected: #f2f2f2 with #000 text / #222222 with #fff. The others #222222 with #b8b8b8 / #f2f2f2 with #000. The results start at y 231 |
| Result row | 58 high, padding 8 20: a round logo 36 × 36, the ticker 16px/24px (#b8b8b8 / #000), under it the description 13px/18px (#b8b8b8 / #464646) and a type badge (8px, 700, radius 3, 20% of the text colour), at the right the exchange 13px and its round flag 24 × 24 at the card's right padding |
| Row under the pointer | the row's right part, from 16 px before the buttons to the exchange, is covered by a strip in the card's solid colour (#131313 / #fff) holding three pills: "Same % scale" (100.6 wide), "New price scale" (112.1), "New pane" (76.3). Each 24 high, radius 999, padding 0 8, 13px, fill white at 10% with #fff text / black at 5% with #000 text; 8 apart. No tooltips |
| A click, as a visitor | on the row or on a pill: a sign-up card (616 × 597 at 332, 102, radius 16) and nothing is added. After its Close the dialog shows the recent list again |
| What a click adds (model) | the page's code adds with Same % scale on a click on the row itself, or with Same scale when the chart and the symbol are both bond yields; the pills add with Same % scale, New price scale and New pane. The model's options are `SamePctScale`, `SameScale`, `NewPriceScale` and `NewPane` |

### 31.5 A compare on the chart (model, CSS, widget)

| What | Seen |
|---|---|
| What it is | a study `Overlay@tv-basicstudies` whose input is the symbol; drawn as a line (`style` 2), 2 px, solid, from the close, with no price line and with its label on the price scale |
| Its colour | the studies' colour rotator, a loop of 15 counted by the compares already on the chart: #3179f5, #00c853, #ff9800, #26c6da, #c51162, #fbc02d, #2bd9bc, #ff4081, #82b1ff, #aa00ff, #ff3333, #089981, #ea80fc, #7c4dff, #ef6c00, then #3179f5 again. Read by calling the rotator with each count; compares added by the widget's `compareSymbols` all came out #3179f5, the first |
| The price scale | Same % scale puts the main pane's right scale in percent (`percentage` true, auto scale on) |
| What 0% is, main series | the open of the first visible bar (`firstValue`, "first price"). AAPL 1D: bar 118 open 247.975, close 247.99, the bar before closed 248.96: 0% at 247.975. Panned to bar 95: 258.05 (its close 263.88); to bar 55: 275.01 (its close 271.84). The same with the chart switched to a line |
| What 0% is, a compare | its own first visible bar's close: MSFT at bar 55 closed 476.12 (opened 476.905), and its legend's 0.16% is 476.88 against 476.12 |
| Symbol labels | the first compare turns the price scale's symbol labels on (`scalesProperties.showSymbolLabels`), once: a key remembers it was done |

### 31.6 A compare's legend row (CSS, beh, widget, dark)

| Part | Measure |
|---|---|
| Place | a 24-high row under the series' row, before the indicators' (section 7.1's rows) |
| Content | a round logo 18 × 18, then the symbol's description ("Microsoft Corp.", "Ethereum / TetherUS"), 13px #dbdbdb, as a button with the tooltip "Change symbol"; then its exchange ("Cboe One", "Binance") in the same text; then one value: the change from its 0% to its last bar, in the compare's colour, 13px, a percent with two decimals, U+2212 for a minus and no plus ("0.16%", "−13.50%") |
| Under the pointer | the title part takes the pane's fill (#000) with radius 4 0 0 4, and four buttons 28 × 22 appear after it on the same fill: Hide (an eye), Settings, Remove, More ("More options for Microsoft Corp."), icons 18 × 18 in #dbdbdb. More's tooltip is "More", 49 × 24, above the button |

**A compare on its own scale, and the 0% line**, measured on the embed widget (the Advanced Chart widget, `compareSymbols` BINANCE:ETHUSDT on BINANCE:BTCUSDT, 1h, dark and light), 2026-12-14:

| Part | Measure |
|---|---|
| New price scale, the row's value | the compare's price, then its change from the bar before and that change in percent, all in the compare's colour: "1,485.77 +1.93 (+0.13%)" |
| New pane, the row's value | the same, in the row at the top left of the compare's pane: "1,486.75 +2.91 (+0.20%)" |
| Same % scale, the row's value | a percent only, as above |
| The line at 0% | 1 px, solid, on a whole pixel row, across the plot: #636363 dark, #b8b8b8 light; its label "0.00%" is bold |
| New pane's height | about 30% of the chart's (175 of 560), under a 1 px separator |

### 31.7 Keys (drawer)

| Row of the drawer | Keys |
|---|---|
| Toggle maximize chart | ⌥ Enter, or ⌥ + click |
| Toggle maximize pane | double click |
| Toggle collapse pane | ⌘ + double click |
| Adjust multiple charts' edges | ⇧ + drag |
| Reset layout grid | double click |
| Switching between charts in multi-charts layout | Tab, or ⇧ Tab |
| Save chart layout | ⌘ S |
| Load chart layout | . (the key cap reads "Dot") |
| Replay play/pause | ⇧ ↓ |
| Replay step forward | ⇧ → |

Nothing else matches "replay", "sync", "compare", "template", "real" or "jump" in the chart's sections: no key steps back, jumps to real time or opens Compare.

### 31.8 A visitor's menus for layouts and templates (CSS, beh)

| Menu | Measure |
|---|---|
| Manage layouts | 200.9 × 166 at 900.3, 40 (its left on the chevron's left): section 1.4's menu, rows 32 high (padding 2 4) inside 6 px: Save layout, with ⌘ S at the right (12px/16px, #8c8c8c) and no icon · Download chart data… — a line — Create new layout… — a line — Open layout…, with the key cap "Dot". The last three have a 28 × 28 icon before the name; the lines are 13 high with a 1 px #303030 in the middle; names 14px/18px #b8b8b8. Signed in it holds more (35.2) |
| The chart Settings dialog's Template | the foot's button (100 × 34 at 285, 631) opens a menu 120.7 × 76 straight under it (y 665), #131313, radius 10, padding 6: Apply defaults, Save as…, 32 high each; no saved templates. Save as… opens the full-window log-in dialog; it was closed and the Settings dialog left with Cancel |
| Favorite indicators and indicators templates (the chevron) | a menu 310 wide at 438.8, 40 (its left on the chevron's left), radius 10. At its top a segmented control 298 × 34 (padding 3, radius 8, #222222) with two tabs 144.5 × 28, radius 5: Indicators, Templates. The selected tab has a #464646 surface with section 1.4's inset line and 2 px shadow and #fff text, 14px/18px 500; the other #b8b8b8. Indicators, for a visitor: an empty text, "No favorite indicators added yet", in the middle of a 160-high area (card 212 high). Templates: Save indicator template… — a line — Open template…, rows 32 high with a 28 × 28 icon (card 129 high). The tab clicked last is kept in `localStorage` (`tradingview.IndicatorsWidget.menu.savedTab`) |

The profile's `localStorage` held `tradingview.drawings` with `drawOnAllCharts: true` and `drawOnAllChartsMode: 1` before the pass: the stored sync mode for new drawings that LM2 reads against the globe button's menu (H1).

## 32. Panels and pages as a visitor

2026-12-09, 13:57–14:15 UTC, for stage 4's Task TM1. Chrome through the Playwright tools, 1280 × 800, pixel ratio 1, not signed in. The chart page is `https://www.tradingview.com/chart/?symbol=NASDAQ%3AAAPL&interval=D` (a visitor's NASDAQ:AAPL resolves to BATS:AAPL, Cboe One), then `CME_MINI%3AES1%21`, `NSE%3ARELIANCE` and `BINANCE%3ABTCUSDT`; the pages at their own addresses (32.9 to 32.12). The profile's `theme` cookie was **light** at the start, so the page opened light; the dark rows come from `&theme=dark`, and the pass ended with `&theme=light`. **CSS** is `getBoundingClientRect` and `getComputedStyle`; **canvas** the page's own `CanvasRenderingContext2D` calls read back, as in section 24; **beh** a click, a hover or a key; **model** `TradingViewApi` read in the page; **drawer** the keyboard shortcuts list (⌘/). Colour pairs are light / dark where both were read; a single colour is light unless marked. Icons are described, never traced.

Left as found: `localStorage` of www.tradingview.com (37 keys) and s.tradingview.com (7 keys) was copied before the pass, read on a blank page of each origin served by the pass itself so that no TradingView script ran, and put back key for key on its own origin after it, then read again: equal. The pass had added 12 keys on www (the overlay's grid and mode, the calendar's dialog, the alerts widget's tab, the Pine editor's history and console, the status pill's blink memory) and changed 8 (among them the right panel's layout, the theme name and the interval); s.tradingview.com was untouched. tradingview.com without www held no keys and wasn't visited. The `theme` cookie ended `light`, as it began. The chart's symbol was changed by a screener row (32.5) and put back by reloading; nothing was saved, drawn, added or bought. Nothing was clicked on a sign-up or upgrade card but Esc, and on the Trade dialog only Paper Trading's tile, which opened a sign-up card. The browser was closed. Four screenshots were taken to read layouts and deleted at once.

**What this changes in the stage 4 overview** (its decisions and the table "What couldn't be measured"):

- **Decision 2 is overturned in part.** Alerts and Object tree and data window are pages of the side panel, as it says (32.2, 32.3). Screeners, Pine Editor and Calendars aren't: each opens TradingView's **overlay panel**, the right half of the window (640 × 800 at 640, 0, over the header and the rail), which a button moves to a **split view** beside the chart (the app's layout shrinks to 638 and the panel takes 638, with a 4 px `ew-resize` edge), "Collapse panel" hides (the rail's button keeps a collapsed mark and reopens it as it was) and Close shuts (32.4). The chart's screener is that overlay, not a page; `/screener/`, `/heatmap/…`, `/news-flow/` and `/symbols/…/financials-overview/` are pages of the site (32.9 to 32.12). A headline in the details opens a **News view over the chart area** with "Back to chart" (32.8).
- **Decision 20 is overturned.** The Calendars button opens the overlay panel above (32.6), titled "Calendar", with pill tabs Economic, Earnings, Dividends, IPO. Its filters are one menu, not pills: Primary listing and Only high importance (switches), Categories, Countries… (default G20) and Timezone. The economic row's labels are Actual, Forecast and **Prior**; the actual is the text colour at weight 600, not coloured against the forecast (the (P) of T66).
- **Decision 24 settled:** the Pine Editor's place is the same overlay panel (32.4), not a rail page or the bottom panel.
- **Decision 17, (P) overturned in part.** Rows are **41** high and **14 px** (P: 40, 13); the header row is 50 with 13/15 labels #707070. The market switch, filter pills and column sets are there, but in the chart's overlay the column sets are one dropdown ("Overview ▾"), while on the `/screener/` page they are tabs (32.5, 32.9). A row click changes the **chart's symbol** and leaves the overlay open.
- **Decision 18, (P) overturned: the colour scale.** Tiles take one of seven **discrete** colours, not a gradient: ≤ −3 % #991f29, −2 % #f23645, −1 % #f77c80, 0 % #c9c9c9, +1 % #42bd7f, +2 % #089950, ≥ +3 % #056636 (light; 32.10). The crypto map's stops are ±13 % (−13, −8, −3, 0, 3, 8, 13) and it has no grouping. A tile click did nothing for a visitor; decision 18's "a tile's click opens its chart" stays (P).
- **Decision 19 doesn't match TradingView.** A headline opens TradingView's own full-window story reader in the page (its address becomes `/news/<id>/`, Esc returns), not the publisher's page (32.8). The data design lets TradeCraft show headline, source, time and summary only, so the link-out stays a listed difference.
- **Decision 21, (P) overturned: the marks.** Earnings is a hexagonal mark about 24 × 26 with an "E", stroked 1.5 in green (#089981) after a beat; dividends a ring of radius 9.5, 2 px #2962ff, with a "D", on a disc of radius 11.5 in the pane's colour; news a purple ring (#9c27b0 / #ab47bc) with an icon, overlapped by a key-facts mark (#4527a0 / #b388ff). All centred 12.5 px above the time scale's top edge. A **click**, not a hover, opens the card (32.7).
- **Decision 22, (P) overturned in name and place.** The Indicators dialog has no "Financials" source: financial metrics are Built-In › **Fundamentals**, with tabs Income statement, Balance sheet, Cash flow, Statistics, **Forecasts** for a stock (Financials, Network, Derivatives, Ownership, Social for a crypto pair). Strategies are a tab of Built-In › Technicals (Indicators, Strategies, Profiles, Patterns, Options), which confirms decision 14's place (32.13).
- **T52's (P) overturned: the freshness mark in the legend is a status pill, not a letter.** After the symbol's title the legend shows one pill of up to two items: the market's state (an 18 px icon and Open, Pre-market or Closed) and the data's state ("10 min delayed" / "15 min delayed" with a "Get real-time" button, or "Indicative data" with "Get primary feed"), each on a 15 % tint; a click opens a card explaining both (32.1). The watchlist's letter tooltip is "Quotes are delayed by N min" (H8); the details' "R" is "Real-time".
- **T47's (P) overturned:** object tree rows are **38** high (P 32); under the pointer a study shows Hide and Remove (22 × 22), the series only Hide; no lock was seen (32.3).
- **Confirmed:** Seasonals is a section of the details (decision 26); the snapshot menu's Download image ⌥⌘S and Copy image ⇧⌘S (decision 29, H5), and Copy link ⌥S; ⌥A and ⌥D (H5); the data window shows the last bar with the crosshair off the chart (T48); the rail's order (H6); the alerts page has Alerts and Log tabs (32.2).
- **Seen, not settled:** the chart page carries an empty region labelled "Trading panel" at the right of the chart (934, 42, 0 × 758), which suggests the Trading panel opens at the right, not in the bottom panel (decision 3); TM2 settles it. The Trade button opens a dialog offering Paper Trading and Replay Trading side by side (32.14).

### 32.1 The legend's status pill and the market's state (CSS, beh)

| Part | Measure |
|---|---|
| Place | after the symbol's title and its flag and More buttons, in the legend's first row: the pill 18 high at y 49, its button 24 high (46) |
| Items | each 18 high, radius 2, padding 0 6 0 2, an icon 18 × 18 then the word 12px/16px; the fill is the item's colour at 15 % (light) or 20 % (dark) |
| Market open | "Open", #056656 on rgba(8, 153, 129, 0.15); the item 58.4 wide |
| Pre-market | "Pre-market", #e65100 / #ff9100 on rgba(255, 152, 0, 0.15 / 0.2); 91.6 wide |
| Closed | "Closed", #464646 on rgba(99, 99, 99, 0.15) |
| Delayed | "10 min delayed" (CME_MINI:ES1!), "15 min delayed" (NSE:RELIANCE), #e65100 on rgba(255, 152, 0, 0.15), then a button "Get real-time", white on #fb8c00, radius 100, padding 0 6; the item 184.9 wide |
| Indicative | "Indicative data" (a visitor's US stock, from Cboe One), #ad1457 / #ff4081 on rgba(233, 30, 99, 0.15) / rgba(255, 64, 129, 0.2), then "Get primary feed", white on #c2185b |
| Blinking | the data item pulses its fill's opacity after the symbol loads, then stays (a key in `localStorage` remembers it blinked) |
| Tooltip | section 1.4's, 8 px above the pill, centred: the states joined by " · ", e.g. "Market open · Data is delayed", "Market closed · Data is delayed", "Pre-market · Data updates once per second · NASDAQ by Cboe One", "Market open · Data updates once per second" (BTCUSDT) |
| A click | a card 344 wide under the pill (303, 74), white / the dark surface, radius 6, shadow 0 2 4 rgba(0,0,0,0.2); one section per state, divided by 1 px #f2f2f2: an 18 px icon at 16, a title 16px/22px 600 in the state's colour, a text 14px/21px with one phrase at 700 (when the session changes), for the market a day's strip with its hours (11px/14px #707070) and a 1 px "now" tick, "Exchange timezone: …" 11px/18px; for data, a button 28 high (radius 8, #f2f2f2) offering the paid feed. Esc closes it |
| Bottom bar | only the timezone (104 wide) and ADJ: "ADJ" 14px/18px in a button 38.7 × 38, tooltip "Adjust data for dividends", a toggle (`aria-pressed`) a visitor may use. No extended-hours control in the bottom bar |

### 32.2 The Alerts page (CSS, beh)

| Part | Measure |
|---|---|
| Head | a segmented control 268 × 34 at 950, 54 (16 in from the panel), radius 8, #f2f2f2 / #222222, with two tabs 129.5 × 28, radius 5: Alerts, Log; 14px/18px 500, selected #000 / #fff, the other #464646 / #b8b8b8 (section 31.8's control) |
| Toolbar | 38 × 38 buttons at y 90: "Create Alert" (a plus) at the left (942); Search, the sort button and Options at the right (1112, 1150, 1188) |
| Empty | a sentence 16px/24px centred in 260 width, then "Create alert" 108.9 × 34, radius 8, #222222 with #fff / #f2f2f2 with #000 |
| A visitor's Create alert | a sign-up card ("gopro"), nothing else |
| Sort menu | 260 wide: Symbol, Name, Message, each A to Z and Z to A; Date created and Time triggering, each oldest and newest first; the button's tooltip names the order ("Sorted by date created (newest first)") |
| Options (Alerts) | Restart all inactive · Pause all · Delete all inactive; SHOW ALERTS: All, Active only, Inactive only (radios, with counts); FILTER ALERTS: Current symbol, Current time interval; SHOW ALERTS BY TYPE: Price, Technicals, Watchlist (with counts n/m); CUSTOMIZE LIST: Name, Message, Source icon, Instrument logo, Last triggered (on); Alerts settings… The headings are 24 high, 11px/16px #808080 upper case, and fold |
| Log tab | toolbar "Clear log" at the left and Options; an empty text 16px/24px. Options: Download log as CSV; FILTER EVENTS: Current symbol, Current time interval; SHOW EVENTS BY TYPE: Price, Technicals, Watchlist; CUSTOMIZE LIST: Name, Message, Instrument logo, Webhook status (on). Menu 260 × 443, rows 32, checkboxes 18 |

### 32.3 Object tree and Data window (CSS, beh, model)

| Part | Measure |
|---|---|
| Head | the segmented control of 32.2 with Object tree and Data window |
| Tree toolbar | at y 90, 38 × 38: Create a group of drawings, Clone/Copy, Move to (left); Manage layout drawings (right) |
| Rows | 38 high, the full 300 wide; an icon 28 × 28 at 22, the name at 58: the series "AAPL · NASDAQ, 1D" 14px 600, a study "Vol" 14px 400; text #000 / #b8b8b8. Rows have 22 px of left padding |
| Under the pointer | #f2f2f2 / #222222; buttons 22 × 22, icons 18 in #808080, 30 apart, the last 8 from the right: a study has Hide (an eye) and Remove; the series only Hide |
| A click | selects the row (#bbd9fb / #142e61) and selects the study on the chart (`selection()` holds it) |
| Data window | a Date row (16 px in, value right-aligned at 1218); then per source a 38-high head (icon, the title "AAPL · 1D · NASDAQ" 14px/18px 600, a Hide data button 22 × 22) and rows 26 apart, 14px/18px: Open, High, Low, Close, Change, Vol, Last day change for the series; Volume for the Vol study |
| Values | the series' OHLC and Change in the bar's colour (#f23645 down, #089981 up), Last day change in its sign's colour, the volume in the study's colour; the crosshair's bar while it is on the chart, the last bar when it leaves |

### 32.4 The overlay panel (Screeners, Pine Editor, Calendars, keyboard shortcuts; CSS, beh)

| Part | Measure |
|---|---|
| Overlay | 640 × 800 at 640, 0, z-index 110, white / #000, shadow 0 4 16 and 0 0 2 in #ebebeb / #303030; the chart stays under it, full size |
| Head | "Move overlay to split-view" 34 × 34 at 676, 16 (radius 8); the panel's name 14px/18px (a button with a chevron for the screener: Stock, ETF, Bond, Crypto Coins, CEX, DEX Screener, rows 32, the current one #222222 with white text); "Collapse panel" at 1184, Close at 1226 |
| Split view | the app's layout takes 0–638 (the rail with it, the watchlist panel closed), the panel 642–1280; a 4 px `ew-resize` edge at 637; the head's first button becomes "Move split-view to overlay" |
| Collapse | the panel goes, the chart gets the full width back; the rail's button keeps a collapsed mark and reopens the panel as it was |
| Pine Editor | the script's name 20px/24px 600 with a menu, two 34 buttons, "Publish script"; the editor from y 110: line numbers 39 wide, 13px/18px 500 Menlo, #9c9c9c (the current line #464646), a minimap 64 wide at the right; a status line "Line 1, Col 1" |
| Shortcuts (⌘/) | a Help Center page in the same overlay, with folding sections Chart, Indicators and drawings, Watchlist, Screener, Pine Script® Editor, Trading, Alerts |

### 32.5 The screener in the overlay (CSS, beh)

| Part | Measure |
|---|---|
| Title row | the screen's name "All stocks" 20px/24px 600 with a chevron (a menu), "Save" (#2962ff), undo and redo, a settings button |
| Favourite screens | a tab list 28 high: round buttons 28 × 28 showing the screen's first letter (the page shows full names); the selected #222222 with white / #f2f2f2 with #000, the others white / #000 with a 1 px #ebebeb / #303030 line; a "More" button |
| Filters row | "AI" (53 × 34), "Filters" 96 × 34 with a count badge 14 × 14 (10px 500 white on #000, radius 7), a column-set dropdown "Overview" 137.7 × 34, refresh and full-screen buttons at the right. Buttons radius 8 with a 1 px #ebebeb line |
| Header row | 50 high; labels 13px/15px #707070 / #8c8c8c, right-aligned over numbers with a sort button 18 × 18 on the other side; the first column holds a 34 search button. Columns (Overview, US): Symbol, Price, Chg %, Vol, Rel vol, Mkt cap, P/E, EPS dil TTM, EPS dil growth TTM YoY, Div yield % TTM, Sector, Analyst rating, and an add-column button 45 wide |
| Row | 41 high, 14px, a 1 px line #f2f2f2 / #222222 under each; the symbol cell: a flag mark 12 × 13 (#c9c9c9), the logo, the ticker as a chip 56 × 24 (12px/24px 600, #f2f2f2 / #222222, radius 6), the data-mode letter (10px #ff9800 "D"); numbers right-aligned, "USD" smaller after prices; changes #06806b / #22ab94 up, red down |
| Under the pointer | #f2f2f2 / #222222. The current row (the chart's symbol) gets a 2 px outline, radius 8 |
| A click | the chart's symbol becomes the row's (here BATS:MSFT); the overlay stays |

### 32.6 Calendars (CSS, beh)

| Part | Measure |
|---|---|
| Tabs | pills 34 high, radius 17, 16px/24px: Economic, Earnings, Dividends, IPO; selected #222222 with white / #f2f2f2 with #000, others #f2f2f2 / #222222 |
| Toolbar | "Today" 67.5 × 34, a date-picker button, previous and next arrows, the range "Dec 7 — 13" 20px/24px 600; at the right the filter button with a count badge |
| Filter menu (Economic) | 241 wide: Primary listing (switch), Only high importance (switch) — a line — Categories (All categories ›), Countries… (G20) — a line — Timezone (UTC+5:30 ›); rows 32, icons 28 |
| Day head | 40 high, #f9f9f9 / #131313, the day "Wednesday, December 9" 14px/18px 600 (#707070 for past days); today's head has a dark bar at its left edge; sticky |
| Economic row | 62 high: a time column 79 wide (the time, in the chart's zone; the next event's time in a badge 22 high, radius 6, white on #f23645), under it the country's round flag 18 and an importance mark 18 (three bars, filled to its level, #2962ff for high, the text colour otherwise; tooltips High, Medium, Low importance); the title 14px/18px; a second line with Actual, Forecast, Prior labels 12px/16px #707070 and their values 14px/18px, the actual at 600, a dash when none |
| Coming soon | a pill 157.5 × 34, radius 17, #222222 with white, that scrolls to the next events |
| Earnings | rows 41 high in a wide table (scrolls sideways): logo, ticker chip, Estimate EPS, Actual EPS, EPS surprise (signed, coloured), Estimate revenue, Actual revenue, Revenue surprise, Market cap; buttons "Earnings materials" and "Earnings call" over it |
| Dividends | Amount, Ex-dividend date (600), Payment date, Dividend yield |
| IPO | "Top lists" first: Trending rumors (latest valuation), Biggest upcoming deals (deal amount), Biggest gainers (since IPO), rows 40 in cards of 566 |

### 32.7 Events on the time scale (canvas, beh)

| Mark | Drawn |
|---|---|
| Place | centred 678.5 in the pane's coordinates, 12.5 above the pane's bottom (the time scale's top), on the event's bar |
| Earnings | a hexagonal path about 24 × 26 filled with the pane's colour, stroked 1.5 in #089981 (a beat), the letter E filled in the same green |
| Dividends | a disc r 11.5 in the pane's colour, a ring r 9.5, 2 px #2962ff, the letter D in #2962ff |
| Latest updates | a disc r 10.5 in the pane's colour, a ring r 9.8, 1.5 px #9c27b0 / #ab47bc, an icon in it; a key-facts mark #4527a0 / #b388ff beside it, overlapping |
| A click | a card 308 wide above the mark (menu surface, radius 6): Earnings & Revenue (an "Earnings call" button; Date, Period Ending; EARNINGS Standardized, Reported, Estimate, Surprise in green at 700; REVENUE Reported, Estimate, Surprise; "See all AAPL earnings"); Dividends (Ex-dividend date, Amount, Payment date, "More AAPL dividends"); Latest updates (Key facts card, a headline, "See all"). Title 18px/24px 600 after a 28 icon; rows 14px/21px–22px, values at x +132; section labels 11px/16px #707070. A hover shows nothing |
| Settings | the model keeps `esdShowEarnings`, `esdShowDividends`, `esdShowSplits`, `showLastNews` in the series' properties and `chartEventsSourceProperties` (`futureOnly`, `breaks`) for economic events |

### 32.8 The details under the watchlist (CSS, beh)

The details scroll as one column under the list (from y 471 here; 300 wide, 16 in). Sections in order, AAPL: name and exchange (12px/22px links, a new tab), sector and industry (12px/17px #9c9c9c) · price 28px/36px 600 with the data-mode letter (12px, "R" #42bda8, tooltip "Real-time"; "D" #ff9800, "Quotes are delayed by 15 min") and the currency, change 16px/24px 600 · the session block ("Last update at …" 13px/18px #8c8c8c, the extended price 20px/24px 600, "Pre-market" 13px #fb8c00) · Volume and Avg. volume (30D) (labels 12px/16px #8c8c8c, values 13px/18px) · Key facts (a card 268 wide, radius 8, padding 8 12, rgba(94, 53, 177, 0.15); title 12px/16px 600 #4527a0; text 12px/16px; "Keep reading") · Key stats (title 13px/17px 600; rows 24 apart, label 13px/18px, value 600 right-aligned) · EPS (a chart, Actual and Estimate) · More info · Dividends (a ring 84 with the payout, rows) · More info · Income statement (Annual / Quarterly) · More financials · Performance (1W, 1M, 3M, 6M, YTD, 1Y: value 13px/18px 600 coloured over its label 11px/16px) · Seasonals (2026, 2025, 2024) · More seasonals · Technicals (a gauge, "Buy" 20px/24px 600) · More technicals · Analyst rating · See forecast · Highest YTM bonds · More bonds · Options volume and open interest by expiration · More on options · Browse community posts · Profile (Website, Employees, ISIN, CUSIP, FIGI, CFI code, a paragraph). "More …" buttons are 21 high, 12px/17px, centred. BTCUSDT: no bonds, options or profile; a **News** card (as Key facts, headed "News · 13 minutes ago", one headline, "More events") and Key stats of open interest, liquidations and funding rate.

| What a click does | Seen |
|---|---|
| A headline card | the News view replaces the chart area (0, 42, 930 × 758; the header keeps only the menu and symbol): the symbol and "• News" 16px/24px 600, "Back to chart" 34 × 34, link tabs Key facts and Latest news (34 high, radius 17), category tabs (All, Market moves, Crypto ETFs, Regulation, Adoption, Technology, More), then rows 69 high (an 18 px logo stack, the relative time and the provider 14px/18px #707070, the headline 14px/18px 500) |
| A headline row | TradingView's story reader, full window (z 150, white), at `/news/<id>/`: a breadcrumb, the title 48px/56px 600 in a column 680 wide at 300; Esc closes it and the address returns |

### 32.9 The screener page `/screener/` (CSS, beh)

Under the site's header (64): "Stock Screener" with a chevron (14px/18px) over the screen's name "All stocks" 24px/28px 600; favourite screens as named pills (28 high, radius 14) with More; the market switch "US" (a flag, 104 × 34) and Watchlist; filter pills 34 high, radius 8, 16px/24px #707070 with a chevron, wrapping to a second row: Index, Price, Chg %, Mkt cap, P/E, EPS dil growth, Div yield %, Sector, Analyst rating, Perf %, Revenue growth, PEG, ROE, Beta, Recent earnings date, Upcoming earnings date, then add-filter and more buttons; a view switch "Table"; column-set tabs 34 high, radius 6 (selected #f2f2f2 600): Overview, Performance, Technicals, Extended hours, Forecasts, Valuation, Dividends, Profitability, Income statement, Balance sheet, Cash flow, Per share (the last four under More). Rows 41, as 32.5. A pill's menu: a card 320 wide, radius 10, section 1.4's glass; its name 14px/18px 600 with Reset and a remove button; a search field 34; presets as two-line options 48 high (14px/18px and a hint 12px/16px #707070), e.g. for Price: above 100, 10 to 100, 10 and below, 5 and below, above and below EMA 50, crossing the Bollinger bands; a line; "Manual setup".

### 32.10 The stock heatmap `/heatmap/stock/` (CSS, canvas, beh)

| Part | Measure |
|---|---|
| Address | the state is JSON in the hash: `{"dataSource":"SPX500","blockColor":"change","blockSize":"market_cap_basic","grouping":"sector"}` |
| Head | "Stock Heatmap" 24px/28px 600 with a chevron; Share, Display settings, Fullscreen (34); a row of buttons 34 high: Source "S&P 500 Index", Size by "Market cap", Color by "Change 1D, %", Group by "Sector", and "Open in Screener" at the right |
| Canvas | 1280 × 589 from y 169 |
| Groups | a sector's name 12px #000 at its top-left, with a chevron (a click zooms), on a strip about 21 high; tiles 2 px apart |
| Tiles | coloured by the seven steps of the legend, not blended; the logo, the ticker and the change centred in white, at 20, 18, 14, 12 or 11 px by the tile's size; smaller tiles show only the change, truncated with "…", and the smallest only the logo |
| Legend | seven buttons 55.4 × 34 at the bottom left (y 762), radius 8 8 0 0: −3 %, −2 %, −1 %, 0 %, 1 %, 2 %, 3 % (13px/18px) over a strip 8 high in #991f29, #f23645, #f77c80, #c9c9c9, #42bd7f, #089950, #056636 |
| Hover | a card 436.5 × 65.5 at the canvas's bottom centre (not at the pointer), #131313, radius 6: logo, the ticker 18px 700 white, then Price, Market cap and Change 1D, % (18px white over 11px #707070 labels) |
| Zoom | +, − and fit buttons at the right edge |
| A click on a tile | nothing seen |

The crypto map `/heatmap/crypto/`: "Crypto Coins Heatmap", Source "Crypto coins", Size by "Market cap", Color by "Change 24h, %", no Group by (`"grouping":"no_group"`); the legend's stops −13 %, −8 %, −3 %, 0 %, 3 %, 8 %, 13 %.

### 32.11 News Flow `/news-flow/` (CSS)

"News Flow" 14px/18px over the feed's name "Full feed" 24px/28px 600 with a chevron; filter pills Watchlist, Instrument and "Add filter" (34 high, radius 8); the list at the left (766 wide), rows 68 high (86 with a two-line headline): an 18 px logo stack, the relative time and the provider 14px/18px #707070, the headline 14px/18px 500; the selected row #ebebeb; a 5 px divider at 764 (`presentation`), then the selected story at the right (title 24px/28px 700; for paid providers a "Read the full article" card with "Keep reading", #222222, radius 8). The first story is selected on load.

### 32.12 A symbol's financials `/symbols/NASDAQ-AAPL/financials-overview/` (CSS)

A breadcrumb (Markets / USA / Stocks / sector / industry / AAPL / Financials); the symbol's tabs Overview, Financials, Filings, News, Community, Technicals, Forecasts, Seasonals, Options, ETFs, Bonds (16px 600); "Fundamentals and stats" 28px 600; sub-tabs as links 34 high: Overview, Statements, Statistics, Estimates, Dividends, Earnings, Segments (each its own address, `financials-income-statement/` and so on); the overview's sections: Key facts, Valuation, Growth and Profitability, Segment revenue, Earnings, Dividends, Financial health (21px 700), with Annual / Quarterly switches (28 high).

### 32.13 The Indicators dialog's sources (CSS)

Left column: Personal (My scripts, Purchased) · Built-In (Technicals, Fundamentals) · Community (Editors' picks, Top, Trending) · Marketplace. Technicals' tabs (pills 28 high, radius 14): Indicators, Strategies, Profiles, Patterns, Options. Fundamentals' tabs for AAPL: Income statement, Balance sheet, Cash flow, Statistics, Forecasts; for BTCUSDT: Financials, Network, Derivatives, Ownership, Social. Under "Metric name" (11px/16px #8c8c8c) rows 32 apart with a star (22 × 22) before and a 22 button at the right; the list is flat within a tab (Total revenue, Cost of goods sold, … Gross profit, Operating expenses, …).

### 32.14 The header's Alert, Take a snapshot and Trade (CSS, beh)

| Button | A visitor's click |
|---|---|
| Alert ("Create alert") | the alerts sign-up card |
| Take a snapshot | a menu 224.2 × 196 under it (section 1.4's), headed "Chart snapshot" 11px/16px #707070, rows 32: Download image ⌥⌘S · Copy image ⇧⌘S · Copy link ⌥S · Open in new tab · Post image (keys 12px/16px #707070) |
| Trade | a dialog 996 × 736 at 142, 20 with a close button: "Practice risk-free" (20px/24px 600) over two tiles 422 × 114, radius 8: Paper Trading ("Brokerage simulator by TradingView") and Replay Trading ("Simulator on historical data"); then "Trade with your broker", a grid of brokers with ratings and favourite stars. Paper Trading's tile opens a sign-up card |

### 32.15 Keys (drawer)

| Section | Rows and keys |
|---|---|
| Chart | Open data window ⌥D · Add alert ⌥A · Save chart image ⌥⌘S · Copy chart image ⇧⌘S · Copy link to the chart image ⌥S |
| Alerts | Add alert ⌥A · Open Edit alert dialog: double click · Save changes in the Edit alert dialog ⌘↵ · Next alert/event ↓ or Space · Previous ↑ or ⇧Space · Select ⌘ + click · Select all ⌘A · Select next/previous ⇧↓ / ⇧↑ · Remove alert without confirmation ⇧⌫ or ⇧Delete |
| Trading | Open/close order ticket ⇧T · Place order to buy ⇧B · to sell ⇧S · Place limit order to buy ⇧⌥B · to sell ⇧⌥S · Drag the entire trading group ⇧ + drag · Show Plus button on cursor ⌥⌘ · DOM: Open/close DOM ⇧D, Place limit order: click in the DOM cell, Place stop order ⌘ + click in the DOM cell |
| Screener | Next symbol ↓ or Space · Previous ↑ or ⇧Space · Flag/unflag symbol ⌥↵ · Select all ⌘A · Select next/previous ⇧↓ / ⇧↑ · Create new screen ⇧N · Save screen ⌘S · Load screen . · Add new filter ⇧F · Add new column ⇧C · Maximize screener ⇧M · Undo ⌘Z · Redo ⌘Y |
| Pine Script® Editor | General: Add to chart/Update on chart ⌘↵ · New indicator ⌘K ⌘I · New strategy ⌘K ⌘S · New tab ⇧⌥T · New window ⇧⌥W · Open reference ⌘ + click · Open script ⌘O · Save script ⌘S · Command Palette F1 or ⇧⌘P · Toggle console ⌃ and the backtick key. Then Basic editing, Navigation (Go to line ⌃G), Search and replace (⌘F, ⌘G, ⌥⌘F, ⌘D), Multi-cursor and selection, Rich languages editing: the keys of a Monaco editor |

## 33. Several charts, multi-chart replay and update intervals, from TradingView's help pages

2026-12-10, for stage 3's Task LM4, method (c): the owner has no card for a trial, so nothing was measured. Every row is read from TradingView's help centre (`/support/solutions/`, `/support/folders/`), its blog (`/blog/en/`) and its pricing page, fetched as text without a browser or an account. "Stated" means the page says it; "inferred" means it follows from what the page says; "third party" marks a page not written by TradingView (a user's idea hosted on tradingview.com), used only where TradingView's pages say nothing. What no page settles stays (P) with the overview's proposal. Rows are marked (help) in the code's comments, as the plan asks. Blog dates are the posts' own; help pages carry none.

For scale, from the pricing page (https://www.tradingview.com/pricing/, stated): charts per tab are 2 on Essential, 4 on Plus, 8 on Premium and 16 on Ultimate; Ultimate has 200 parallel chart connections and 50 indicators per chart.

**What this changes in the stage 3 overview:**

- **Decision 4 is contradicted in part.** TradingView's help says the indicators and strategies of the first chart are applied to the charts a bigger grid adds, and its chart settings are not (33.2). Decision 4 gives a new chart no indicators. Which symbol and interval a new chart gets isn't stated.
- **Decision 7 and L25's `Steps` are contradicted.** TradingView's replay interval list holds only intervals that divide the chart's interval evenly, at least 1 minute on intraday and daily charts, only 1 day on weekly and monthly charts, and in a layout of several charts only those that divide every chart's interval (33.8). Decision 7 offers every whole minute up to the chart's interval, and `Steps(tf)` takes one chart's interval.
- **L28's leading chart is contradicted.** With the interval on automatic, a layout of several charts steps by the largest interval common to all of them (33.8), not by the bars of the chart the replay started on.
- **Decision 22 is in doubt, not contradicted by a help page.** The Time switch's own tooltip (31.3) and a user's guide (33.6) describe a click on one chart moving the others to that moment; decision 22 has the others follow the pointer chart's right edge. (P) holds until someone measures it.
- Decisions 20, 21 and 23 and the splitter's look are not answered by any page; they stay (P).

### 33.1 The splitter, the gaps and the active chart

| Row | Answer | Source | How |
|---|---|---|---|
| Resizing | drag a chart's side; a double click on any border puts the grid back to equal parts; ⇧ while dragging moves several borders at once. On mobile a tap selects a border and a double tap resets | https://www.tradingview.com/support/solutions/43000629993-i-would-like-to-resize-the-charts-of-my-layout/ ; blog "Resizing charts inside a layout", 2022-04-26, https://www.tradingview.com/blog/en/resizing-charts-inside-a-layout-31152/ | stated (help); matches 31.7's keys |
| Default sizes | the charts share the space equally until a splitter is dragged | https://www.tradingview.com/charting-library-docs/latest/trading_terminal/multiple-chart-layout/ (TradingView's library docs, not the site's help) | stated for the library, inferred for tradingview.com |
| Gap between charts, the active chart's frame, the splitter's hit width and cursor, the smallest chart, whether sizes are saved | not on any page | — | still (P): 4 dp gap, 1 dp #2962ff frame, 6 dp hit strip, 120 × 80 dp; decision 23 saves the splits |

### 33.2 A new chart in a grid, and charts dropped and restored

| Row | Answer | Source | How |
|---|---|---|---|
| What the added charts get | the first chart's indicators and strategies; not its chart settings | https://www.tradingview.com/support/solutions/43000629990-leveraging-multi-chart-layouts-in-your-analysis/ | stated (help) |
| Their symbol and interval | not on any page | — | still (P): the active chart's (decision 4) |
| Indicators afterwards | not kept in step: one indicator goes to every chart through "Add this indicator to entire layout", all of a chart's through "Apply these indicators to entire layout" (H7) | https://www.tradingview.com/support/solutions/43000762823-my-indicators-are-not-synchronized-to-all-charts-of-my-layout/ | stated (help) |
| Charts dropped when the grid shrinks | the library keeps the hidden charts so that a bigger grid brings them back as they were, unless the embedder unloads them | https://www.tradingview.com/charting-library-docs/latest/trading_terminal/multiple-chart-layout/ | stated for the library, inferred for tradingview.com |

### 33.3 Maximize

| Row | Answer | Source | How |
|---|---|---|---|
| Ways in | a Maximize chart button at the chart's lower right; ⌥↵ on the active chart; ⌥ + click on a chart; Tab moves between charts | https://www.tradingview.com/support/solutions/43000481234-how-to-maximize-a-chart-in-multichart-layout/ ; https://www.tradingview.com/support/solutions/43000629990-leveraging-multi-chart-layouts-in-your-analysis/ | stated (help); the keys match 31.7 |
| A double click on a chart's header or legend; how to leave; what the other charts do | not on any page | — | still (P): hidden, not closed |

### 33.4 Symbol and interval sync

| Row | Answer | Source | How |
|---|---|---|---|
| Symbol sync | every chart of the layout shows one symbol; a double click on a watchlist row changes every chart's symbol even with sync off | https://www.tradingview.com/support/solutions/43000629992-how-to-sync-the-charts-of-my-layout/ ; https://www.tradingview.com/support/solutions/43000473336-how-do-i-change-the-ticker-symbol-for-all-charts-of-layout-simultaneously/ | stated (help) |
| Same symbol, different intervals | Symbol on, Interval off | https://www.tradingview.com/support/solutions/43000762821-how-to-display-the-same-symbol-at-different-time-frames/ | stated (help) |
| Do the others take the active chart's at once when the switch goes on | no TradingView page says; a user's guide shows every chart switching together | third party: https://www.tradingview.com/chart/NQ1!/qlsLYJ8n-How-To-Sync-Multi-Chart-Layouts-In-Tradingview/ | still (P): at once |

### 33.5 Crosshair sync

| Row | Answer | Source | How |
|---|---|---|---|
| The legends | with crosshair sync on, every chart's status line shows its values at the shared point | https://www.tradingview.com/support/solutions/43000665052-how-to-enable-status-line-on-all-charts-in-layout/ | stated (help); decision 21's legends hold |
| The lines | no TradingView page says whether the horizontal line shows on charts of another symbol; a user's guide says the others' crosshairs go to the same point as the pointer's chart | third party: the guide in 33.4 | still (P): decision 21 |

### 33.6 Time and date range sync

| Row | Answer | Source | How |
|---|---|---|---|
| Date range | scrolling a chart or changing its visible range does the same on every chart of the window; time-based chart types only (Bars, Candles, Hollow candles, Line, Area, Baseline, Heikin Ashi) | https://www.tradingview.com/support/solutions/43000670346-how-to-synchronize-the-date-range-on-multichart/ ; blog "Date Range Synchronization", 2022-05-19, https://www.tradingview.com/blog/en/date-range-synchronization-31642/ | stated (help) |
| Date range with a range tab and with Go to | not on any page; the user's guide says a 1-minute, 1-hour and daily chart show the same span at their own bar density | third party: the guide in 33.4 | still (P): every chart gets the range on its own interval |
| Time | no help page describes it; the user's guide says a click on one chart brings the others to that moment, as the switch's tooltip does (31.3) | third party: the guide in 33.4 | still (P): decision 22; see the head of this section |

### 33.7 Multi-chart replay

| Row | Answer | Source | How |
|---|---|---|---|
| Which charts follow | in a layout of several charts the replay mode is the current chart or All charts; in All charts the start line is on every chart and each starts from the moment picked; charts may show different symbols and intervals; larger intervals wait for smaller ones (a weekly bar after seven daily ones) | blog "Synchronized Bar Replay", 2024-07-25, https://www.tradingview.com/blog/en/synchronized-bar-replay-45933/ ; https://www.tradingview.com/support/solutions/43000712747-bar-replay-how-and-why-to-test-a-strategy-in-the-past/ | stated (help); H3 holds |
| The interval it steps by | see 33.8 | | |
| What the toolbar shows in All charts mode | not on any page | — | still (P): L26 measures the toolbar |

### 33.8 Update intervals (TradingView's "replay interval")

| Row | Answer | Source | How |
|---|---|---|---|
| What it is | how much market time one replay update adds; chosen in the replay toolbar right of the speed | https://www.tradingview.com/support/solutions/43000739158-how-to-select-replay-interval-for-the-bar-replay/ ; blog "Select replay intervals in Bar Replay", 2025-02-10, https://www.tradingview.com/blog/en/intervals-in-bar-replay-50381/ | stated (help) |
| The list | at least 1 second on second charts, at least 1 minute on intraday and daily charts, only 1 day on weekly and monthly charts; only intervals that divide the chart's interval evenly | the two pages above | stated (help); the exact entries of a menu aren't listed |
| Several charts | the list is bounded by the smallest chart's interval and holds only what divides every chart's (5m with 1D: 1m and 5m; 2m with 17m: 1m only) | the two pages above | stated (help); the pages don't say whether one-chart mode counts the other charts |
| Automatic | the help page has "Auto select interval": the chart's own interval for one chart, the largest common one for several. The 2025 blog names the entries "Same as chart" and "Max available" | the two pages above | stated (help); the label is for L26 to measure |
| Ticks | Ultimate replays ticks for the last 7 days | https://www.tradingview.com/support/solutions/43000692816-how-much-data-is-available-for-bar-replay/ | stated (help); stage 9's |
| How the forming bar looks and moves | not on any page | — | still (P): decision 7's forming bar from the lower interval's bars |

### 33.9 How far back replay goes

| Row | Answer | Source | How |
|---|---|---|---|
| Daily and above | all the data the symbol has, on every plan | https://www.tradingview.com/support/solutions/43000692816-how-much-data-is-available-for-bar-replay/ | stated (help) |
| 1 minute, by plan | Essential 6 months, Plus 1 year, each times the interval in minutes (Plus: 2 years on 2m, 5 years on 5m); Premium, Expert and Ultimate: as far as the symbol's stored data goes (NASDAQ:AAPL's first 1m bar is 2000-01-03, its first 1s bar 2022-08-17); continuous futures are held to a year of 1m on those plans | the same page; the pricing page's "Intraday bar replay" row (180 days, 365 days, All, All) | stated (help) |
| Select date | "Select date…" then the first available day starts at the earliest bar the plan allows; a start before the data moves to the first available bar; switching to a lower interval with no data there keeps the interval and says "Data point unavailable" at the lower left | the same page | stated (help); the messages' look is L26's |
| Deeper 1m than the calendar | pick the start on a daily chart, then switch to 1m | the same page | stated (help) |

### 33.10 Undo with several charts

| Row | Answer | Source | How |
|---|---|---|---|
| One stack per layout or per chart | not on any page; the only rule found is that undo doesn't bring back drawings removed for a symbol the chart isn't showing | https://www.tradingview.com/support/solutions/43000692404-layouts-charts-drawings-indicators-and-their-interaction/ | still (P): decision 20 |

## 34. Ultimate's alerts and several strategies, from TradingView's help pages

2026-12-10, for stage 4's Task TM4, method (c), as section 33: no trial, every row read from TradingView's help centre, blog and pricing page as text, without a browser or an account; "stated", "inferred" and "third party" as there, rows marked (help) in the code's comments.

**What this changes in the stage 4 overview:**

- **Decision 8 and T32's `TestExpirationOpenEndedByDefault` are contradicted for watchlist alerts.** TradingView offers no open-ended expiry on a watchlist alert (34.1). Which expiry the dialog starts with isn't stated for any alert. TradingView also turns off an alert that was made more than a year ago and has neither fired nor been edited for a year (34.2); decision 8 has no such rule.
- **Decision 22 and T32's condition list are contradicted.** TradingView's alerts on financial figures cover eleven valuation and size metrics (P/E, market cap…), stocks only, on the metric's value, plus EPS and revenue alerts with their own form (Published, Beats or Misses estimates by a percentage, Greater or Less than) and their own expiry (Next report or open-ended) (34.3). Decision 22 lets an alert take any Fundamentals metric with a period, and the plan has no earnings form.
- **Decision 14 meets two TradingView pages that disagree.** The Pine Script manual says several strategies can be on a chart and the report shows one, picked by name from a menu in the report tab's header; a help page says only one strategy runs on a chart at a time (34.4). Decision 14 follows the manual; (P) holds until someone measures it.
- **Decision 16's tabs differ from the help page's.** The Strategy Report's help names its tabs Metrics, Performance analysis, Trades analysis and List of trades (34.4); decision 16 proposes Overview, Performance, Trades analysis, Risk/performance ratios and List of trades. TM2 measures them.
- **Confirmed:** decision 27's 1,000 price and 1,000 technical alerts on Ultimate, and T32's `TestNoAddConditionOnAWatchlist`.

### 34.1 Watchlist alerts

| Row | Answer | Source | How |
|---|---|---|---|
| How it is made | "Add alert on the list…" in the watchlists menu, or a watchlist picked in the Create alert dialog's symbol field; the same operators as other alerts; a Session choice (Extended adds pre- and post-market for US stocks and ETFs, 24 hours adds the overnight session; futures keep their electronic hours) | https://www.tradingview.com/support/solutions/43000739708-watchlist-alerts-your-trading-edge/ ; blog "Extended hours support for watchlist alerts", https://www.tradingview.com/blog/en/extended-hours-support-59226/ | stated (help) |
| What fires per symbol | each symbol is checked and fires on its own; the alert as a whole stops only once it has fired for every symbol; symbols added to the list later are watched, removed ones are dropped | the help page above; blog "Watchlist alerts: one alert to track them all", 2025-01-23, https://www.tradingview.com/blog/en/watchlist-alerts-on-tradingview-49839/ | stated (help); matches T21's "once per symbol" |
| "Add condition" | not offered: multi-condition alerts can't be used on watchlists | blog "Introducing multi-condition alerts", 2025-10-23, https://www.tradingview.com/blog/en/multi-condition-alerts-54525/ | stated (help); the help page on multi-condition alerts doesn't mention watchlists |
| Expiry | open-ended isn't available on a watchlist alert | https://www.tradingview.com/support/solutions/43000763312-learn-how-to-configure-alerts/ | stated (help) |
| Earnings alerts on a watchlist | not allowed (34.3); valuation-metric alerts are | the pages in 34.3 | stated (help) |
| How many | Premium 2, Ultimate 15 (Expert 10 in the 2025 blog; Expert isn't on today's pricing page); none on Essential and Plus | https://www.tradingview.com/pricing/ ; the 2025 blog above | stated (help) |
| The dialog's look, the notification per symbol, a list's size limit | not on any page | — | still (P): T32's dialog with the watchlist in the symbol field |

### 34.2 Ultimate's alerts: counts, kinds, expiry

| Row | Answer | Source | How |
|---|---|---|---|
| Counts | Ultimate: 1,000 active price alerts, 1,000 active technical alerts, 15 watchlist alerts. Premium 400 + 400 + 2, Plus 100 + 100, Essential 20 + 20 | https://www.tradingview.com/pricing/ ; https://www.tradingview.com/support/solutions/43000690941-how-to-get-more-active-alerts-per-subscription/ (Ultimate 2,000 = 1,000 + 1,000; Premium 800) | stated (help) |
| The kinds | a price alert is on the chart symbol's price; a technical alert is on a drawing, a Pine indicator or strategy, or a chart pattern. A multi-condition alert (Plus and up, up to five conditions on one symbol) counts as one technical alert, and so do alerts on fundamentals and on earnings | https://www.tradingview.com/support/solutions/43000520149-introduction-to-tradingview-alerts/ ; https://www.tradingview.com/support/solutions/43000761492-multi-condition-alerts/ ; the pages in 34.3 | stated (help) |
| Expiry on Ultimate | open-ended is offered on Premium and Ultimate (the Expiration control's Open-ended choice); otherwise a date, at most two months on the other plans; the pricing page's "Alert duration" is Unlimited on Premium and Ultimate | https://www.tradingview.com/support/solutions/43000688759-i-upgraded-to-the-premium-plan-but-my-alerts-still-expiring-in-2-months/ ; the introduction page above; the pricing page | stated (help) |
| Turned off on their own | an alert is deactivated when it was created over a year ago and has neither fired nor been edited for over a year | the two help pages above | stated (help) |
| Expiry the dialog starts with | not on any page | — | still (P): open-ended (decision 8), but never on a watchlist alert |

### 34.3 Alerts on financial figures

| Row | Answer | Source | How |
|---|---|---|---|
| Which figures | eleven: market cap, P/E, PEG, P/B, price to tangible book, P/S, price to cash flow, price to free cash flow, dividend yield, buyback yield, earnings yield; stocks only | https://www.tradingview.com/support/solutions/43000786831-alerts-on-fundamentals/ ; blog "Introducing alerts for valuation metrics" (dated Jun 29, year not shown), https://www.tradingview.com/blog/en/alerts-for-valuation-metrics-59089/ | stated (help) |
| How it is made and its form | the metric is first added from Indicators › Fundamentals; the alert comes from its legend's alert button or the + on its price scale; then the usual condition, trigger and expiry. It acts on the metric's value: crossing the price line isn't offered. Works on watchlists and as presets; one symbol each; counts as a technical alert | the same two pages | stated (help); the operator list isn't given, inferred to be the usual thirteen |
| EPS and revenue | from the chart's Earnings mark (Settings › Events › Earnings on): EPS or Revenue; Published, Beats estimates by N % (1 % at first), Misses estimates by N %, Greater than, Less than; expiry Next report (every paid plan) or Open-ended (Premium and Ultimate); NYSE, NASDAQ and AMEX only; not in multi-condition alerts, watchlist alerts or presets; a technical alert | blog "Introducing alerts for EPS and revenue" (dated Nov 12, year not shown), https://www.tradingview.com/blog/en/alerts-for-eps-and-revenue-62471/ | stated (help) |
| Statement lines (income, balance sheet, cash flow) | no page offers alerts on them | — | inferred from the lists above; decision 22 goes further (see the head) |

### 34.4 Several strategies on one chart

| Row | Answer | Source | How |
|---|---|---|---|
| How the tester picks one | the report shows one strategy at a time; with two or more on the chart, its name is picked from a menu opened by the arrow in the report tab's header | Pine Script manual, "Strategies", https://www.tradingview.com/pine-script-docs/concepts/strategies/ | stated (help); the v5 manual put the name at the report's top left instead |
| Can there be several | the help page "TradingView Strategy Report: How to start" says one strategy runs on a chart at a time, against the manual above | https://www.tradingview.com/support/solutions/43000764138-tradingview-strategy-report-how-to-start/ | stated, and contradicted; still (P): decision 14 |
| The report's tabs (found on the way) | Metrics; Performance analysis (Breakdown, Periodical, Benchmarking, Margin usage, Growth and decline); Trades analysis (Distribution, Streaks, Time patterns); List of trades; a date range, Buy & hold and a strategy menu | the help page above | stated (help); TM2 measures the look |

---

## 35. TradingView Desktop, signed in (2026-12-15, TradingView Desktop 3.5.1, signed in, free account, dark theme)

For the stage 3 follow-up that applies measured values to what PRs 7, 10 and 11 built from guesses. Raw DevTools protocol against the chart page, the window page (tab strip) and the `app/menu` page; the window was 1152 × 830 CSS at pixel ratio 2, no zoom. Sizes are CSS px (TradeCraft's dp), colours computed values. The account had one layout, "Unnamed" (NIFTY, 1D), one chart and no drawing. Opened and closed: Manage layouts, Rename (Cancel), two upgrade dialogs (their ×), the Layouts dialog, the replay toolbar (Esc, then Exit), the tab and main menus. Nothing was saved, renamed, created, copied, deleted or toggled. The light theme wasn't looked at: every light value in TradeCraft stays as it was.

### 35.1 The Save button and the Manage layouts chevron (CSS, beh)

| What | Measure |
|---|---|
| Place | Layout setup 661.1 (38 wide), Save 699.1 → 772.3 (73.1 × 38), the chevron 772.3 → 796.3 (24 × 38) |
| Label | the layout's name, "Unnamed" for one without; 14px/400 #b8b8b8, one line, no icon. Padding 0 6 0 5 around the text at its natural width ("Unnamed" text 62.1, button 73.1); the 54 least width of the visitor's "Save" (31.1) holds for a short name |
| Second line | a "Save" span, 10px/10px #2962ff, `hidden` (0 high) while all changes are saved |
| Fill | none; under the pointer the header's usual (31.1) |
| Save's tooltip | "All changes saved" while saved; body #303030, text #f2f2f2 13px, padding 3 8, radius 2, 24 high, 8 under the button, centred. While unsaved it is the button's full label and ⌘ + S (31.1) |
| Chevron's tooltip, hover, open | "Manage layouts"; a rounded dark fill; the glyph turns up while open |
| Long names | not measured (needs a rename) |

### 35.2 The Manage layouts menu, and the rename and upgrade dialogs (CSS, beh)

The card is 200.9 × 379 at 772.3, 40 (6 under the button's bottom, 2 under the header's row), radius 10, a `::before` of rgba(19,19,19,0.75) with `backdrop-filter: blur(11px) saturate(0.25)`, shadow `inset 0 0 0 1px rgba(140,140,140,0.1), 0 0 2px #000, 0 3px 9px #000`; padding 6; rows 188.9 × 32, radius 6, padding 2 4, content 28 high, hover #222222; names 14px/18px #b8b8b8, keys and right-hand text 12px #8c8c8c. Rows in order (y from the card's top, at the 40 offset):

| Row | y | What |
|---|---|---|
| Save layout | 46 | key cap ⌘ S at the right, no icon; the whole row at opacity 0.5 while all changes are saved |
| Autosave | 78 | a switch 38 × 20, thumb 14 #222222, track #f2f2f2 on, no icon; on for this account |
| Share layout | 110 | an 18 px "i" hint (#555555) after the name, a switch, off (track #636363) |
| Make a copy… | 142 | a 28 icon |
| Rename… | 174 | an icon |
| Download chart data… | 206 | an icon |
| line | 238 | 13 high, 1 px #303030 |
| Create new layout… | 251 | a plus icon |
| line | 283 | |
| "Recently used" | 296 | a header 24 high, 11px, upper case, letter-spacing 0.4px, #8c8c8c, padding 0 8 |
| the layouts | 320 | each 48 high: the name 14px, under it 12px "NIFTY, D" (symbol, interval as the interval button writes it). The open layout is listed, in the inverted colours (#f2f2f2, black text). A star, an action button, shows at the right under the pointer. How many rows it lists beyond one wasn't seen (one layout) |
| line | | |
| Open layout… | 381 | a folder icon; the key cap "Dot" at the right |

**Rename**: a dialog 480 × 233 at 336, 299, radius 20, the surface of the menu (rgba(19,19,19,0.85), blur(15px) saturate(0.75)), the same shadow. Title "Rename chart layout" 20px/24px 600 #b8b8b8 at 40 from the edges. The label "New layout name" 14px/21px #8c8c8c. The field 400 × 34, radius 8, 1 px #303030, an emoji picker button 28 × 28 at its left, the input 16px with its text selected on open; the focus ring 2 px #2962ff, radius 8. The foot: Cancel 73.9 × 34 (1 px #303030, white text) and Rename 82.7 × 34 (#f2f2f2, black text), radius 8, 12 apart, right-aligned, 24 under the field. The close × is 34 × 34 at 774, 307, an 18 icon, radius 8 on hover.

**Upgrade dialog** (opened by Make a copy… and Create new layout…, on this plan instead of a name dialog): 616 × 708 at 268, 61, radius 16, #131313, shadow 0 2 4 rgba(0,0,0,0.4); a 600 × 300 picture on top with a 28 close and a pause button, a heading, a short text, two cards 278 × 66 (the plan in use #1a1a1a, the recommended one with a 1 px #808080 line, radius 8) and a white "Upgrade now" 568 × 56, radius 12, 18px/600. **The Basic plan keeps 1 saved layout; the recommended plan 5.** The first save of an Unnamed layout could not be provoked: "Unnamed" is a real name on this account and Save layout is dimmed while saved.

### 35.3 The Layouts dialog (CSS, beh)

"Open layout…" and the "." key. The card is 480 × 540 at 336, 145, the surface and radius 20 of Rename. The title "Layouts" 20px/28px 600, the close × 34 × 34 at 765, 162. The search field 440 × 40 at 356, 213, radius 8, 1 px #636363, a 28 search icon #8c8c8c, the input 16px, placeholder "Search". The header row is 38 high (padding 6 8 4 34): the column title "Layout name" 11px, upper case, #8c8c8c, and at the right a 28 × 28 sort button, tooltip "Sort by layout name, date changed". One column. A row is an `<a>` to the layout's address, 48 high, radius 6, room for a 22 star at the left (364) and a 22 trash at the right (766), both shown under the pointer, tooltips "Add to favorites" and "Remove". The name 14px/18px, under it 12px/16px "NIFTY, 1D (Dec 7, 2026, 21:44)": symbol, interval spelled "1D", the short month, day, year and the 24-hour time in parentheses. The open layout's row is #f2f2f2 with black text, and the dialog opens on it. Esc closes. The default sort and the delete question weren't seen (deleting was off limits).

### 35.4 Bar replay (CSS, canvas, beh)

| What | Measure |
|---|---|
| The button | `#header-toolbar-replay`, 38 × 38 at 437, 0 at this width (icon only; 90.2 wide with its label at 1280, 31.1); the icon's box 28 at +5; label and tooltip "Bar replay" (79 × 24, no key, same body as Save's). Pressed (replay mode): `aria-pressed` true, a white (#f2f2f2) fill and a dark glyph; hover #222222, radius 6 |
| A click, signed in | goes straight to picking: no menu or dialog. The replay toolbar appears, a "Replay Trading" strip under the bottom bar, the Trade button turns into a split button, the legend's delay pill is replaced by a replay pill |
| The start line | the pane's full height, **2 px wide, #2962ff**, at the centre of the bar under the pointer, snapping to bars; its time label on the time axis, "Re: Fri 06 Nov '26", white on #2962ff |
| Dimming | the bars right of the line at about **30 %** of their colour (volume #12534d → #081817); candles and volume alike; the last-price line and the "D" marker fade too |
| Cursor | scissors, drawn on the canvas at the line; the legend reads the bar under the line |
| Select bar while picking | pressed: #303030 fill, the text and icon unchanged (the dark theme; the light theme's isn't measured and has its usual open fill, P) |
| Esc | ends the picking ("Select bar" loses its pressed look); the toolbar and the pressed Replay button stay; the toolbar's × ("Exit Bar Replay") or the Replay button closes it |
| The toolbar | `[data-name=replay-bottom-toolbar]` 746 × 49 at 56, 700 (the chart pane's width), under the pane, over the bottom bar's range row; black, a 1 px #222222 line, an inner row of 48. Buttons all 38 high: "Select bar" 110.6 wide (a 28 icon, 14px text, 5 padding) with a 24 × 38 caret for the start menu (its fill when open #303030-like, radius 6); a separator 9 wide with a 1 × 22 #808080 line; Play; Forward; Replay speed ("1x"); Update interval (shows "D"); a separator; Jump to real-time chart; at the far right Exit Bar Replay (×). No step back. Disabled buttons before a start are dimmed. The controls are centred in the row with 50 px fades at both ends when they overflow |
| Not opened | the start menu's rows, the speed and interval lists, the mode labels, the Select date dialog, the replay watermark, legend and clock in replay (they need a started session): (P) stays for those |

### 35.5 Tabs (CSS)

The window page `app/window/index.html` and the tab menu page; one tab. Replaces the (P) colours and the title of 22.2.

| What | Measure |
|---|---|
| Strip | `--window-header-height` 34, `.app` fill **#1f1f1f**; `.window-controls` 76; tabs start at x 76 |
| A tab | `flex-basis` 250, shrinks to `min-width` 25 (242.9 shown); padding 0 8 0 12; radius 4 4 0 0; 100 % high; a 3-high link-indicator row at its bottom (margin 0 4 0 0, radius 3, transparent untagged) |
| Title | an 18 round symbol logo, 4, then "NIFTY" 13px/600 #dbdbdb, "▼ " in #f23645, the price 13px/400 #dbdbdb, the change 13px/600 (#f23645 down), "/ Unnamed" 13px/400 #b8b8b8: the symbol, the change glyph, the price, the change, then the layout name. The font stack is the system's (-apple-system); the strip's own text 14px/400 |
| The shown tab | fill **#0f0f0f**, with 6 × 6 concave "extenders" of that fill at both feet (x 70 and 318.9, y 28) |
| Other tabs, a close button | not measured (one tab; the close button's container is 0 wide on a single tab) |
| The + button | 22 × 22, radius 4, in a 34 × 34 at 319, 0; icon 18 #8c8c8c; hover fill **#4a4a4a**, icon #dbdbdb |
| Right actions | "Open new window" 50 × 34 at 1051 (28 icon #8c8c8c, hover fill **#3d3d3d**, icon #dbdbdb), a divider 1 × 16 #636363 at 1101, "Main menu" 50 × 34 at 1102 (hover #3d3d3d) |
| The tab menu | its own window page; 282 × 307 at 4, 13, #1f1f1f, radius 6, shadow `0 2 4 rgba(0,0,0,0.4)`; rows 270 × 32 at x 10, padding 2 4, radius 4, hover **#2e2e2e**; text 14px #dbdbdb, keys 12px #8c8c8c; a 28 icon at the left. Duplicate tab ⌘U, Reload tab ⌘R, Copy link, Pin tab, a line, Customize tab title…, a line, Close ⌘W (no icon), a line, the section "Tab linking" (24 high, 11px, upper case, 0.4 letter-spacing, #8c8c8c, padding 0 8), then a row 270 × 40 (padding 11 6, gap 12) of nine 18 discs. The lines are 13 high rows with a 1 px **#4a4a4a** |
| The nine tags, left to right | #f23645, #4caf50, #3179f5, #fdd835, #fb8c00, #00bcd4, #9c27b0, #ff80ab, #651fff; no border. They are not the chart's sync tags (`syncTags`, eight colours, a different feature). The pass read the colours, not the names under them: the bundle's names (22.2) are matched by position (P) |
| Sync crosshair across windows | not in the main menu (Settings ⌘, · New tab · New window · Reopen closed tab · Open link from clipboard · Zoom − 100 % + · System/Dark/Light · Quit) nor the tab menu; Settings wasn't opened |
| The main menu card | 259 × 448 at 137, 0: the avatar and user name, then those rows; rows 247 × 32 at x 143 |

### 35.6 What TradeCraft does differently, knowingly

| Part | Difference | Reason |
|---|---|---|
| Plan limits | none: Make a copy… and Create new layout… always work | TradeCraft has no plan; TradingView's Basic keeps 1 layout (35.2) |
| Share layout, Download chart data… | not in the Manage layouts menu | Share is TradingView's service and Download has no counterpart |
| Icons on the menu's rows, the star, the emoji button | none | no icon is copied; a favourite needs state (a layout's star) that the state doesn't have; there is no emoji picker |
| The first save of an Unnamed layout | still asks for a name (a dialog titled "Save layout") | stage 3's decision; TradingView's "Unnamed" is a real name on its side |
| Save while everything is saved | the menu row is dimmed as TradingView's, but the button and ⌘S still reach the name question of an Unnamed layout | the data-safety behaviour the reviews asked for |
| Replay's start menu | its four rows are behind the caret of "Select bar", not a click on Replay | the click goes straight to picking as TradingView's does; the menu's rows themselves weren't seen (P) |
| Esc while picking, after Replay was pressed | the toolbar and the pressed button stay | as measured |
| Tab menu, dark values | the strip's, + button's, caption buttons' and menu's fills and lines are the dark theme's only | the light theme wasn't measured |
| The tab title's logo | no symbol logo | TradeCraft has no logo images |
| The pointer while picking a replay start | the crosshair is hidden and a pair of scissors of our own is drawn at the line | the pointer can be hidden and drawn (Gio's CursorNone), and TradingView's cursor image isn't copied |
| The replay's update interval | "Auto" where TradingView shows "D" | TradeCraft's Auto steps by the chart's interval, or the largest that divides all charts' |
| Every tab's price | one request every 5 s for the distinct symbols of the tabs in visible windows; none while every window is hidden or minimised | TradingView Desktop's own refresh rate wasn't measured (P) |
| A tab's price in a replay | the replay's last bar's close, with no change, one step behind the chart while playing | the change would have to be read from the day before the cut, which a tab doesn't load |
| Layouts dialog, the sort button's mark | an arrow with three lines, drawn here | no icon is copied |

## 36. Stage 3 beside tradingview.com and TradingView Desktop (stage 3's PR 12, 2026-12-15)

Stage 3's last pull request was to put every screen the stage touched beside TradingView in both themes at
1280 × 800. What could be compared was compared before it: tradingview.com as a visitor in section 31, the help
pages for what only a paid plan shows in section 33, and TradingView Desktop signed in to the owner's free account
in section 35, whose pass changed the Save button, the Manage layouts menu, the Layouts and rename dialogs, the
replay toolbar and the tab strip (pull request #77). 35.6 lists what stays different on purpose.

PR 12 itself compared nothing new. Its worker was not to use the owner's account or TradingView Desktop, and what is
left to see needs one of them or a paid plan: the Layout setup menu and the grids beyond one chart, the active
chart's frame and the splitters, a synced crosshair, the Compare dialog on a chart with three compares, replay's
start menu and lists, the templates' menus and dialogs, the Style tab, the light theme of every one of these, and
the rest under "Not seen" below. Until somebody looks, the overview's proposals (P) stand for them.

## 37. Stage 4's frame: proposals until TradingView Desktop is measured (stage 4's PR 7, 2026-12-16)

The frame's pull request measured nothing: TradingView Desktop couldn't be measured when it was built, and its
worker was not to use TradingView's apps or the owner's account. What it puts on screen follows the sections
above where they have a number, and these proposals where they don't. Each is (P) in the code's comments, to be
confirmed against TradingView Desktop, signed in.

| Part | Proposal (P) | From |
|---|---|---|
| Where the Trading panel goes (overview, decision 3) | A tab of the bottom panel, opened from the header's Trade button. The order ticket is a panel at the chart's right. Ruled by the owner's standing instruction to do what TradingView does; section 32 saw an empty region labelled "Trading panel" at the chart's right, which TM2 was to settle | the orchestrator, 2026-12-16 |
| The bottom panel closed | No region and no strip until a tab is opened | measured, section 9 ("Bottom panel tabs: none") |
| The bottom panel open | Under the chart and the bottom bar, as wide as they are; a gap of 4 over it; a strip of tabs 38 high in the bottom bar's look, tabs from 8 in with 6 at each side of their name; a button 38 wide at the strip's right that closes it ("Hide panel", our word); 300 high at first, 100 at least; top corners round where the page colour is beside them | section 13's gaps and corners, section 9.1's bar |
| Its edge | A strip of 5 with `ns-resize`, 3 over the panel and 2 in it, which draws nothing; the height is written at the release | section 6.3's strip, turned (which names the bottom panel's cursor) |
| The chart beside it | Keeps 120 of height over the replay's toolbar; the panel gives way first and closes when it can't have its 100, staying closed in a higher window until it is opened again, as the side panel does at 601 | section 6.3's rule for the side panel |
| The rail's lower group | Pages from Screeners on are at the rail's foot, the last 2 over it, 46 apart. TradingView has buttons under them that TradeCraft doesn't | section 6.3's order and step |
| A collapsed overlay page's rail button | A dot of 6 in the accent colour, 4 inside the fill's top right corner | section 32.4 says a mark is kept, not its look |
| The overlay panel's head | 66 high: the buttons' 16, 34 and 16; the page's name 12 after the first button | section 32.4's buttons |
| The split view's limits | The panel is 320 at least, and never so wide that the window's own layout loses its rail (601); a window too narrow for both shows the panel over it. Beside a split view the side panel is closed until its rail button opens it, and back when the split view ends | section 32.4 ("the watchlist panel closed"), section 6.3's 601 |
| A click on the open overlay page's rail button | Closes the panel | not seen |
| A watchlist row's menu | 252 wide, at the pointer, in the context look | section 6.2 (H7) |
| A page's tab on the desktop | The page's title, no colour tag, no unsaved mark; the tab menu without Tab linking | TradingView Desktop's page tabs weren't measured (TM3) |
| A price line on the chart | Its box as high as a price-axis tag in the line's colour, 8 from the plot's right edge, an × section of 16; the tag the price tag in the line's colour | not measured: needs an account |
| A trade mark | The indicator markers' arrow and label sizes; a dotted line, 1 on and 3 off, from an entry to its exit in the entry's colour | section 30.2's dotted pattern |
| Legend marks and buttons | Marks 18 high after the title, on a tint of 15 % (light) or 20 % (dark); buttons 22 high after the values | section 32.1's pill; the buttons need an account |
| A toast for an event | In the shown tab of the window that had the keyboard last, and in no other | not measured |

## 38. Strategies and the Strategy Tester: proposals until TradingView's report is measured (stage 4's PR 10, 2026-12-16)

The pull request measured nothing: the Strategy Report, a strategy on a chart and its settings need an account, and
its worker was not to use TradingView's apps or the owner's account. Measured rows it builds on: 8.5 and 32.13 (the
Indicators dialog, its star), 8.3 (the indicator settings' tabs, rows and foot), 34.4 (the report's tabs and its head,
from TradingView's help pages; one strategy on a chart) and section 37 (the bottom panel, a trade mark). Everything
below is (P) in the code's comments.

| Part | Proposal (P) | From |
|---|---|---|
| Strategies in the Indicators dialog | An entry "Strategies" of the left column, under My scripts in Personal, where TradingView has Purchased, so Technicals is at TradingView's 345. Its list has the examples and then the saved strategies under one heading. TradingView has Strategies as a chip of Technicals | 8.5's column; 32.13 |
| Its icon | The step line's, until the column has one of its own | none measured |
| Adding a second strategy | Replaces the first in the same update | 34.4 says one at a time, not what adding does |
| A strategy's legend row | Its name, then the initial capital, the order size and the commission ("10000 100% 0.1%"); Hide, Settings, Remove and More as an indicator's | 7.1's rows |
| When it recalculates | When a bar has closed and the next opened, once; not while a bar forms. In replay at every step | TradingView's default, "on bar close", from its help pages |
| What it runs on | The chart's raw bars, never Heikin Ashi's or Renko's | TradingView warns that strategies on non-standard charts give unrealistic results |
| An entry's mark | Arrow up under the bar labelled "Long" in #2962ff, or down over it labelled "Short" in #ff6d00 | today's browser tester's colours; section 37's mark |
| An exit's mark | Arrow on the other side labelled with the engine's reason ("Exit long", "Stop loss"), in #089981 for a gain and #f23645 for a loss; a dotted line from the entry | today's browser tester's colours; section 37 |
| The Strategy Tester's place | A bottom-panel tab, in the strip while the active chart has a strategy, opened when one is added; order 30 in the strip | overview, decision 3; section 37 |
| Its head | 44 high: the strategy's menu (the chart's strategy first, then the examples and the saved ones; picking one replaces the chart's), a gear ("Strategy settings"), the run's range as "Jan 2, 2006 — Jan 2, 2006", a checkbox "Buy & hold", "Recalculating…" while a run for other settings or another cut is in flight (the body then dimmed, (P)), and at the right "Export" (a menu with "Export trades (CSV)") and "Check with PTQ" | 34.4 names the menu, the range, Buy & hold and the export |
| Its tabs | Metrics, Performance analysis, Trades analysis, List of trades, and ours, Quant checks, as the dialogs' underlined tabs | 34.4; 8.3's tabs |
| Metrics | Tiles 148 × 62: Net profit (per cent, the amount under it), Max drawdown, Total trades, Percent profitable, Profit factor, Sharpe ratio, Sortino ratio, Buy & hold return, CAGR, Avg trade, Time in market; as many rows as leave the equity chart 120; a line with the bars, the costs and the fills; the equity as an area chart with buy & hold as a grey line | 34.4 names the tab only |
| Performance analysis | A table with All, Long and Short, each 104 wide: Net profit, Gross profit, Gross loss, Profit factor, Total trades, Percent profitable, Avg trade, Avg winning trade, Avg losing trade, Largest winning trade, Largest losing trade; All only: Buy & hold return, CAGR, Max drawdown, Sharpe ratio, Sortino ratio, Time in market | 34.4's "Breakdown"; the other parts it names (Periodical, Benchmarking, Margin usage, Growth and decline) aren't built |
| Trades analysis | The same table: Total, Winning and Losing trades, Max consecutive wins and losses, Avg bars in trades, in winning and in losing trades; at its right, in a body 640 wide or more, the distribution of the trades' returns in at most 24 columns | 34.4's Distribution and Streaks; Time patterns isn't built |
| List of trades | Trade #, Type, Date and time, Signal, Price, Qty, Net P&L, Bars; each trade a row of two lines 28 high, its exit ("Exit long") over its entry ("Entry long"), the number and the bars across both, the P&L in money on the exit's line and in per cent on the entry's; newest first; a click shows the entry's bar in the chart's middle | TradingView's two lines per trade and its column names; its run-up, drawdown and cumulative P&L aren't built, the bars are ours, the heights (P) |
| Quant checks | Today's box: its sentence, "Run quant checks", then the verdict, each check with Pass or Fail, the walk-forward's stretches, the nearby settings as a table (a star marks yours, where the browser version tints the cells), the Monte Carlo sentence | today's browser version |
| A strategy's settings | The indicator settings' dialog at 840 wide, with the tabs Inputs, Properties and Style, Cancel and Ok. Only Ok writes; there is no preview while it is open | 8.3; TradingView's strategy dialog has these three tabs (help) |
| Inputs | "Edit as JSON…", "Import signal (CSV)…" and "Save as…" first; today's four groups with "+ Condition", a row 40 high: operand 180, its number 64 or output 96, operator 132, operand, a cross; then Exits and Risk as rows of 44 with the control at 260 | today's browser tester; TradingView has a script's inputs here |
| Properties | Initial capital, Order size (% of equity), Commission (%), Slippage (%), Spread (%) with "Live spread", Fill orders: "Stop first when a bar touches both", "Standard OHLC", "Using bar magnifier" | TradingView's names from its help pages; Spread and the first fill are ours |
| Style | One checkbox, "Trades on chart" | TradingView's Style has "Trades on chart" among others (help) |
| A favourite's star | Stays at the row's left in the text's colour, "Remove from favorites"; an indicator's row under the pointer has TradingView's #808080 star, 22 × 22, 26 before the name | 8.5 (464 and 490); a favourite needs an account |
| Favourites in the chevron's menu | Rows of the templates' look above the save row, with a line under them; at most 8 | the chevron's menu wasn't opened (section 36's leftovers) |

The rows that name TradingView's help pages beyond 34.4 (the settings dialog's three tabs, Properties' names, "Trades on
chart", "on bar close", the warning about non-standard charts) are as its help pages were remembered, not read again
for this pull request: each is to be confirmed with the report itself. The same holds for the next paragraph.

Differences from TradingView's report in what a number means, where both have one: TradingView's Sharpe and Sortino
ratios are made of monthly returns with a risk-free rate of 2 % a year, ours of the returns from bar to bar, annualised
by the bars in a year, without a risk-free rate; its max drawdown has an intrabar figure beside the close-to-close one,
ours is of the equity at each bar's close; its orders fill at the next bar's open as ours do, with slippage in ticks
where ours is a per cent of the price; its commission can be a per cent, a sum per order or per contract, ours is a
per cent per side; its buy & hold starts at the first trade's entry, ours at the first bar. Rows of its report that the
engine has no number for aren't shown: margin calls, the max run-up, contracts held, the open P&L, and the per-period
and benchmark tables.

---

## 39. Alerts in the window and the page: proposals until TradingView's are measured signed in (stage 4's PR 8, 2026-12-16)

The alerts' pull request measured nothing new: its worker was not to use TradingView's apps or the owner's account, and section
[A4] (TM2, the Create alert dialog, the Alerts list, a toast and the lines, signed in) hasn't been measured. What it puts on
screen follows the sections above where they have a number (2 for the header's button, 10 for the menus' rows, 12 for `⌥A`,
23.7 for Settings › Alerts, 32.2 for the Alerts page's head, tabs, buttons, empty text and menus, 32.15 for the double click,
34 for what the help pages say), and these proposals where they don't. Each is (P) in the code's comments. Names are
TradingView's; the sentences are TradeCraft's; the two icons (a bell with a plus for Alert, a bell for the rail) are our own.

| Part | Proposal (P) | From |
|---|---|---|
| The Create alert dialog | The kit's dialog, 460 wide, no scrim, titled "Create alert on X" or "Edit alert on X", with the tabs Settings and Notifications and the foot's Cancel and Create (Save for an edit). Rows with a label column of 112 and controls 34 high | the overview's proposal; the indicator settings' form (8.3) |
| Settings' rows | Condition (the left side's select, the operator's select, then "Value" with a number field, or another side's select); Trigger; Expiration; Alert name; Message, with a line under it that names `{{ticker}}`, `{{close}}` and `{{time}}` | help pages; the order is ours |
| A channel operator | two number fields under the small labels "Upper bound" and "Lower bound" | help ("Entering Channel") |
| A moving operator | "Value" and "Bars" fields, the bars 10 at first; the interval shows beside the trigger, which stays a price alert's two when the left side is the price (the engine's rule) | help; the engine |
| The operators' order | Crossing, Crossing Up, Crossing Down, Greater Than, Less Than, the four channel ones, Moving Up, Moving Down, Moving Up %, Moving Down % | help, P until TM2 |
| A seed from the chart, a drawing, an indicator | "Crossing"; the price on the scale's tick; an indicator's first output against the price; a compare's close against a value | overview decision 6; not seen |
| Several conditions | each a button 34 high with its condition in words and an × beside it; the controls of the one picked under them; "Add condition" under those, gone at five | help ("Multi-condition alerts") says a button with a preview, not its look |
| An alert with Any of its conditions | a line under the condition says so; no control changes it | overview decision 7 |
| Expiration | a select, "Open-ended alert" first and chosen, then "On a date"; a date is a button with the date, a time field and, opened by the button, the kit's calendar in the dialog; a date starts a month from now. A watchlist alert has only the date, empty at first, and no value to start from | 34.1, 34.2; the look is ours |
| The earnings form | EPS or Revenue, then Published, Beats estimates by, Misses estimates by, Greater than, Less than, a number (1 % at first for a beat or a miss); expiry Next report or Open-ended alert; a line with the last report's actual and estimate. No trigger, no Add condition | 34.3; the look is ours |
| A financial figure | the eleven valuation metrics at the end of the left side's list, for a stock, with a period select beside it: TTM, FQ, FY | 34.3; the period's control is ours |
| Notifications | checkboxes Notify in app, Show toast notification, Play sound (with a sound select and seconds, the first sound for 2 s), a Webhook URL field, Send plain text; in app and toast on at first | overview decision 9 |
| A server's refusal | in the down colour under the row it is about (by its words: webhook, expiry, message, trigger, condition), else over the foot; the dialog stays open on that row's tab | ours |
| The Alerts page's rows | 56 high, 16 in: the ticker (or the watchlist's name) 14 semi-bold, the state at its right in 12 (Active in the up colour; Stopped, Triggered, Expired, Turned off in the muted one), and under them the alert's name, else its message, else its conditions in words, 13 muted | not seen: needs an account |
| The selected tab of the page's control | #464646 with white text (31.8) in the dark theme; the panel's white with black text in the light one | 31.8 measured dark only |
| A row's menu | a right click: Edit, Pause or Restart, Clone, Remove, 200 wide. A click shows the symbol on the chart; a double click edits (32.15) | not seen |
| The page's buttons | Create Alert (a plus), the sort button (an arrow) and Options (three dots) as measured in 32.2; Search isn't built. Options has the three actions on all, SHOW ALERTS with its counts and Alerts settings…; the filters by symbol, interval and type and CUSTOMIZE LIST aren't built. The log's Options has Download log as CSV; Clear log isn't built (the engine has no such request) | 32.2 |
| A log row | as an alert's row: the ticker, the time at its right as "4 Jan 2026 15:30" in the chart's zone, the event's text under them | not seen |
| An alert line | the chart's price line (section 37) in the alert colour of Settings › Alerts, #ff9800 until one is picked, dashed 4 on and 4 off, with the alert's name or its condition in the box (32 characters at most) and the price as the tag. A stopped alert's, with Only active alerts off, at half the opacity. A click on it opens the alert; a drag moves it and is no undo entry. A chart in replay keeps its lines | not seen: needs an account |
| A toast | the kit's toast with an amber edge: the alert's name (else the ticker) 13 semi-bold, what fired, the time as 15:04:05 in 12 muted, and an × at the top right; 10 s, or until closed with Automatically hide toasts off; a press shows the log. At most 5 show, over them a line "+N more" (our words) | 1.4 ("Toast: not seen") |
| A burst | fires within 300 ms of the first are one sound, the first's, and one system notification: "N alerts fired: <the first's text>, and N−1 more" (our words) | overview, Review Focus |
| Settings › Alerts | the four rows as measured (23.7); the colour's button beside Alert lines; a slider 140 wide beside Alert volume, at 80 until set, the box off being a volume of 0 | 23.7; the slider and the 80 are ours |
| The drawing's "Add alert…" | in the drawing's menu between Sync and Settings…, between lines; in the selected drawing's toolbar a bell between Settings and Lock, on the six tools that take an alert | not seen (M2) |
| An indicator's and a compare's More | "Add alert on <name>…" under the indicator's row for the layout; the compare's More opens a menu 260 wide with that one row | not seen |

## 40. Settings › Data and freshness on screen (stage 4's PR 12, 2026-12-16)

This pull request measured nothing: its worker was not to use TradingView's apps or the owner's account. Settings › Data
is TradeCraft's own screen, which TradingView has none of, drawn in the measured style of its Settings dialog
(section 23); the freshness pill, the watchlist's letter, the market's item and ADJ follow sections 6.1, 9 and 32.1
where they have a number. Everything else below is a proposal (P), in the code's comments too.

### 40.1 Settings › Data

| Part | What it is | From |
|---|---|---|
| The section | "Data", last in the sections' column, with an icon of ours (a cylinder in the 28 box); listed only where the binary wires the keys | section 23.3's tabs; (P) for the place, after TradingView's own |
| Headings | US STOCKS, INDIA, FOREX, CRYPTO, FUNDAMENTALS AND ECONOMICS, STORED HISTORY, NETWORK: 11 sp capitals in a row of 32, a blank row of 16 between two parts | section 23.4 |
| A provider's row | its name 14 sp semi-bold in a line of 28, at the right a dot of 8 and the state's words in 13 sp; under it what the key adds in the hints' 13 sp; 20 between two providers | (P); the hint's text is section 23.4's |
| The state's dot | the up colour for Works and a login that holds, the down colour for Refused, #f7a600 for Expired, Resting and Not tested, a ring in the muted colour for Not set and while something is under way | (P); the amber is the header's status dot's |
| A field's row | 50 high: the label at the left in 14 sp, wrapped before the control, and a field or a select 240 wide and 34 high at the section's right edge | section 23.4's row and controls; (P) for the 240 and the right edge |
| A key's field | shows the stored key masked as its placeholder; what is typed is drawn as dots and isn't copied or cut | (P), as a browser's password field |
| Buttons | the dialog's 34 high buttons in a row of 50, 8 apart: Save (the main button's fill) while something is typed or no key is set, else Test; Remove; for a daily login Log in, Log in again or Finish login | section 23.5's buttons; (P) for which show when |
| Remove | asks in the row itself, "Remove Tiingo's key from this computer, and the data it fetched?" with Remove in the down colour and Keep | (P) |
| "Get a free key ↗" | a 28 high outlined button under what the key adds, while no key is set | (P) |
| The quota | "312 of 1,000 today" in 13 sp over a bar 4 high with corners 2, the accent colour on the border colour, amber from 90 % | (P) |
| Notes | the personal-use note, the shared-limits note, the provider's attribution and the SEC's sentence in the hints' 13 sp | section 23.4's hint |
| A paired page | the same rows without a field or a button: a set field's label and masked value in a line of 28, and a sentence at the top that keys are added on the host | data design, "The web page never holds a key" |
| Stored history | "Keep up to (2) GB", the dialog's number field of 100 with its unit 9 after it; taken at Ok, as the number of bars is | section 23.4's number; (P) for the row |
| Network | the pairing code in 14 sp semi-bold with "until 14:05" 12 after it; each paired browser's name over when it was last seen, with a 28 high Revoke at the right, in a row of 50 | (P) |
| The sections' column | stays where it is while a long section scrolls in the card | section 23.2 ("the section scrolls inside it") |

### 40.2 ADJ and extended trading hours

| Part | What it is | From |
|---|---|---|
| ADJ, its place | the last thing in the bottom bar: its text with 6 at each side, 38 high, ending 4 before the bar's right edge, 9 after what is before it (the session's button, or the clock); the menu's fill while its menu is open | 48.2, measured |
| ADJ on | the button reads ADJ and has no fill of its own; with the prices as traded it reads TRD. A click opens the menu "Dividends": Adjusted for dividends and As traded, each with a second line, the one in use the dark row | 48.2, measured; the second lines are ours and one line each |
| ADJ where there are no dividends | not there (crypto, forex, futures, a program without a source of dividends): the clock is then the last thing in the bar | 48.2, measured on BINANCE:BTCUSDT and NSE:NIFTY |
| ADJ, which bars | a day's bars and longer, of US, NSE and BSE symbols. On bars within the day the button shows the setting and its tooltip adds "Bars within the day stay as they traded." | (P) |
| ADJ, the arithmetic | each dividend's ratio is (close − amount) / close of the last day before the ex-date, as traded; every bar before the ex-date has its open, high, low and close times the ratios of all later dividends; volume stays. A week's or a month's bar goes by the day it opens on. Splits aren't applied: the bars come split-adjusted | (help), (P) |
| ADJ in replay | the bars are adjusted as the chart's are, for every dividend to date, also those after the cut | (P); the plan's "up to its cut" isn't built |
| ADJ when the dividends can't be loaded | the chart shows its prices as they traded and ADJ stays unlit; its tooltip says the dividends couldn't be loaded and names the sources asked ("Yahoo (too many requests)"); a click asks again. Only split-adjusted amounts (Yahoo's, Tiingo's divided by its later splits) are used; Nasdaq's amounts as paid only mark the chart | (P) |
| Extended trading hours, the control | a button after the clock that reads RTH or ETH, on a chart of bars within the day of an exchange with those sessions, with the menu "Session": Regular and Extended; and still Settings › Symbol › DATA MODIFICATION, a checkbox row "Extended trading hours" under "Bars to load per chart", 50 high, taken at Ok; saved as `settings.extendedHours` | 48.2, measured, for the button; (P) for the row in Settings, which tradingview.com's dialog wasn't opened for |
| Extended trading hours, which bars | bars within the day of an exchange with pre- and post-market sessions: US stocks, 04:00 to 09:30 and 16:00 to 20:00 New York. Anything else is asked for as without it | (P) |
| The shade | behind each bar that opened outside the regular session, one bar slot wide, the pane's whole height in every pane, under the grid: #ff9800 at 8% before the open and #2962ff at 8% after the close, in both themes | 48.2, measured |

### 40.3 Freshness, the market's item and a failed load

| Part | What it is | From |
|---|---|---|
| The data item | after the symbol's title, the pill's item 18 high with its word and no icon: "10 min delayed" in #e65100 on a tint of #ff9800 (light); "End of day", "Delayed" (a delay nobody measured), "Stand-in" in the same colours; "Indicative data" and "Not exchange data" in #ad1457 on #e91e63 (light), #ff4081 (dark) | 32.1 for "10 min delayed", "Indicative data" and their light colours; (P) for the dark delay, #ff9100 on #ff9800 as the pre-market item, and for the other words |
| The data item's tooltip | its word, and under it our sentence: "Delayed 10 minutes, from Yahoo: CME charges for live futures data. A key from Massive makes it live."; FRED's notice after it on FRED's charts | (P): TradingView opens a card with "Get real-time", which TradeCraft has none of |
| A click on the data item | opens Settings › Data at the provider whose key would make it live | (P) |
| Live data | no item, and no letter in the watchlist | TradingView's "R" is in its details only (32.8) |
| A compare | its legend row has no item | (P) |
| The watchlist's letter | "D" for delayed, end of day and an unmeasured delay; "S" for a stand-in and "I" for indicative and a broker's own prices; 700 10px #ff9800 in both themes, 4 after the symbol and raised 1 over its letters' top | 6.1 for "D" and its font; 47.4 for the 4; (P) for "S", "I" and the 1 |
| The letter's tooltip | "Quotes are delayed by 10 min" for a delay of known minutes; else the item's word over the data item's sentence | 32.8 for the first; (P) |
| The market item | an icon of ours in 18 and the word: Open #056656 on #089981, Pre-market #e65100 on #ff9800, Closed #464646 on #636363 (light); dark: Open #42bda8, Pre-market #ff9100, Closed #b8b8b8. Post-market #1848cc / #5b9cf6 on #2962ff and Holiday as Closed | 32.1 and section 7 for Open, Pre-market and Closed in the light theme and Open's and Pre-market's dark; (P) for the rest |
| The market item's tooltip | "Market open. Closes in 2 h 15 min", "Pre-market. The market opens in 4 h 30 min", "Market closed for Christmas Day. Pre-market opens in 2 d 18 h", "Market open. It trades around the clock" for crypto | (P); TradingView's card with the day's hours isn't built |
| When it changes | at the session's change, by a frame asked for that moment, with no price arriving | (P) |
| Settings › Status line | "Open market status", a checkbox before Volume, ticked at the start; unticked hides the item; kept as the look's `legendMarketStatus` | 23.7 for the row and its order |
| A failed load's card | "Couldn't load NSE:XYZ on 1D." over the sources tried in plain words, "Upstox (not set), Angel One (not set), Yahoo (no such symbol)", then a link "Add a key for Upstox in Settings" when a source only lacks its key, then Change symbol. On a browser paired from another machine no link: the line ends ". A key for Upstox is added on the computer TradeCraft runs on." | 14.2 for the card; (P) for the words and the link |

## 42. Object tree, data window, indicator editor, snapshots and export: proposals where sections 2, 12 and 32 have no number (stage 4's PR 11, 2026-12-16)

The chart tools' pull request measured nothing new: its worker was not to use TradingView's apps or the owner's account, and
section [A4] (TM2: the snapshot menu's and the export dialog's own looks, signed in) hasn't been measured. What it puts on
screen follows the sections above where they have a number (2 for Take a snapshot's place and size, 6.3 for the rail, 10 for
the chart menu's "Object tree", 12 and 32.15 for `⌥D`, `⌥⌘S` and `⇧⌘S`, 32.2 for the page's head, 32.3 for the tree's and the
data window's rows, 32.4 for the overlay panel and the editor's line numbers and text, 32.14 for the snapshot menu), and
these proposals where they don't. Each is (P) in the code's comments. Names are TradingView's; the sentences are
TradeCraft's; the three icons (stacked sheets for the rail's Object tree, `</>` for the editor, a camera) are our own.

| Part | Proposal (P) | From |
|---|---|---|
| The tree's order | the series, the compares, the indicators on the price, the volume, then the symbol's drawings in the order the state has them; 32.3 was read with a series and a volume | 32.3 |
| A chart with an indicator pane | a row for each pane, "Main pane" and "Pane 2" on, without an icon or buttons, and what the pane holds one level in, 16 further right; a chart of one pane has no pane rows | not seen |
| A compare's row | the symbol without its exchange, with Hide and Remove | not seen |
| A drawing's row | the tool's icon and name, its text's first line after it in the muted colour; Hide, Lock and Remove under the pointer; 32.3 saw no lock on a study | not seen |
| A hidden or locked row | the crossed eye and the closed lock stay without the pointer, and a hidden row's name is in the muted colour; the drawing column's Hide and Lock dim every row they cover and are named in its tips, "Hide (all drawings are hidden)" and "Lock (all drawings are locked)", while the eye and the lock stay the row's own, which a click toggles | not seen |
| A row's icon | 24 in the row's box of 28; a button's fill under the pointer is the step button's, with corners of 4 | 32.3 has the boxes |
| The page's head | the Alerts page's control (32.2) and 12 under it; TradingView's toolbar over the tree isn't built | 32.2 |
| The chart's own series | no Hide: the app can't hide a chart's series; a click on a study's row selects it in the tree only | 32.3 has Hide, and the selection on the chart |
| Undo of the eye | "hide trendline" and "show trendline" | 30.6's form; the labels weren't read |
| The data window's head of a source | the tree's icon at 18, 8 before the title; no Hide data button; a compare's value is named Close | 32.3 |
| The data window's date | "Mon 22 Sep '25", and a Time row "20:00" for an interval under a day, in the chart's zone | the time axis' tag |
| The data window without "Last day change" | left out: it needs the day's bars beside the chart's | 32.3 has it |
| The editor's name | "Indicator editor": Pine Editor is TradingView's product, and the files are JavaScript | 32.4 |
| The editor's head | the indicator's name in a field, Save, "Save and add to chart" and Open with the files, in a row of 34 with 12 under it; a line of 12 muted about what an indicator may do | today's browser version's tab; 32.4 has the name at 20 px over two buttons and Publish script |
| The editor's text | Go Mono 13 on lines of 18, numbers in a column 39 wide ending 8 before its edge, the caret's line's number in the text colour; no minimap | 32.4 (Menlo, which isn't ours to ship) |
| The editor's colours | keywords in the accent colour, strings in the up colour, numbers and regular expressions in the warning colour, comments muted | not measured |
| An error's line | a tint of the down colour over the line, its number in the down colour, the message under the editor | not seen |
| The find field | a card 300 × 44 at the editor's top right: a field, "1 of 3" and a close button | not seen (Monaco's) |
| Tab | two spaces, as today's browser version; a tab character is drawn to the next stop of 4 | today's browser version |
| A file changed on disk | looked for every 2 s while an editor is open in the desktop app; without edits it is loaded, with edits a question with Reload and "Keep my edits" | overview, decision 24 |
| Closing a tab with unsaved edits | "Close tab?" with "Close without saving" alone | 22.2's question |
| The snapshot's menu | 224 wide under the button with the kit's header "Chart snapshot" and the two rows a local program can do; the header is drawn as the kit draws every menu header | 32.14 |
| The snapshot's picture | what the charts draw in the frame it is asked in, every chart of a grid or the maximized one, at the window's scale, the crosshair included when the pointer is on a chart, and nothing that is over the charts; `SYMBOL_2026-12-16_10-30-00.png` | not seen: needs a download |
| Copy image where it can't | the row greyed with a hint that names `wl-copy` and `xclip` | overview, decision 29 |
| Export chart data | in Manage layouts after Rename; a dialog with the chart, Time format (UNIX timestamp, ISO time, then today's own three), and today's options under them; the file's head `time,open,high,low,close,volume` and each plot by its title, a repeated title with " (2)" after it, a title with the separator, a quote or a line break in quotes | overview, decision 33; [A4] not measured; (P) for the repeats |
| Import bars and PTQ | rows of the main menu in a group of their own; the PTQ tab's lines are today's browser version's tab as text | ours |

## 43. The watchlist's details, flags, sections and menus (stage 4's PR 13, 2026-12-16)

This pull request measured nothing: its worker was not to use TradingView's apps or the owner's account. What it
puts on screen follows sections 6.1, 6.2, 6.4, 6.5 and 32.8 where they have a number, and these proposals where they
don't; each is (P) in the code's comments too. [A4] (flags, sections and the list menu signed in, the list's file)
and TM1's details rows will confirm or overturn them.

| Part | What it is | From |
|---|---|---|
| The split handle | 5 high, `ns-resize`, the page's colour; at 378 of a panel of 758 and at that share of any other; the details keep 148 at least (the head and 100), the list its head, titles and two rows | 6.4 for 5, the cursor and 378; (P) for the share and the limits |
| Collapsing the details | a button of 38 in the details' head, at the + button's place, a chevron down ("Collapse details") and up ("Show details"); collapsed, only the head of 48 shows and nothing is asked | (P): TradingView's head has three buttons that weren't opened |
| The details' column | 16 in; the name · exchange 12/22, the type 12/17 #8c8c8c, sector · industry 12/17 #9c9c9c, a gap of 8, the price 600 28/36, and 4 after it two lines of 16: the data's letter (#ff9800) over the currency 12/16 in the text colour; the change 600 16/24, its amount and its percent 8 apart ("+1.25" "+0.66%", up #22ab94, down the theme's); the session 13/18, the market item's icon in a box of 18 and then the words | 6.4 and 32.8 for the sizes; 47.3 for the letter over the currency, the 8 and the icon's box; (P) for the gap before the price (12 on TradingView Desktop for an index, which has no sector line) and for the icons, which are ours |
| The session's words | "Market open" #089981, "Pre-market" #fb8c00, "Post-market" #2962ff, "Market closed" #8c8c8c (also on a holiday), from the market's tables now, as the legend's market item | 6.4, 32.8 for the first two; (P) for the others |
| Volume | Volume at the left and Avg. volume (30D) at the right edge, labels 12/16 (#707070 dark, #8c8c8c light) over values 13/18 with a narrow space before the letter ("51.23 M", "18.25 K" from a thousand); 4 under the values a bar 6 high with round ends, #26c6da, its left part #3179f5 as wide as the volume's share of the volume and the average together; 4 under the bar | 6.4 for the type; 47.3 for the right edge, the dark label, the space and the bar; (P) for the K and the bar's light colours |
| Key stats | "Key stats" 600 13/17, then a row of 24 for each figure the source has: the name 13/18 at the left, the value 600 at the right | 32.8 |
| Headlines | "News" 600 13/17; up to three rows of the title 600 13/18 over "Source · 2 hours ago" 12/16 muted, 8 apart, the row's fill under the pointer with radius 6; "More news" 21 high, 12/17, accent, centred | 32.8 for "More …" buttons; (P) for the rows. A click opens the publisher's page (decision 19), not TradingView's News view |
| Seasonals | "Seasonals" 600 13/17, the last three years' names (accent, #ff9800, #9c27b0, newest first) and "Average" in 12/20, a chart 120 high of their paths and the average's (muted), a zero line; a click on the chart shows a table of the months, 20 a row: the month, its average change (coloured) and "N% up" | 32.8 confirms the section and the three years; (P) for the rest. Its bars are asked for once the section comes into view after the figures came |
| A missing section | the kit's missing view, 120 high, with what is missing, why, and a link to the key that would fill it | the data design's "Missing data" |
| The row menu | 252 wide at the pointer, rows of 32: Flag/Unflag X ⌥↵ · a row 42 high of the seven colours' discs, 16 in boxes of 28 from 6 before the labels, the flag's own with a ring · a line · Add X to watchlist › · Add X to compare · (PR 8's Add alert on X…) · a line · Add section… · Add symbol. Submenus 180 wide at least | 6.2 and 48.3 for the rows and the discs; (P) for the ring, which a visitor's menu doesn't show, and the 180 |
| The flag colours | Red #ff5252, Blue #2979ff, Green #81c784, Orange #fbc02d, Purple #ba68c8, Cyan #00e5ff, Pink #f48fb1, in tradingview.com's order, the same in both themes; ⌥↵ flags in the colour picked last, red at first | 48.3, measured; (P) for ⌥↵'s colour |
| The flag's mark | our flag icon filled in its colour, 12 square, 2 from the row's left, in the middle of the row | (P): the titles' 12 × 13 sort-by-flag mark is the only size seen (6.4) |
| Selected rows | ⌘ (Ctrl) and a click selects or deselects a row, ⇧ and a click the rows from the last clicked; their fill is a selected row's (#142e61 / #bbd9fb); a right-clicked row has it while its menu is open; a plain click selects none | 6.1 for the fill; (P) for the keys |
| Flagged lists | "Red list" and so on in the list menu after the lists, with the colour's swatch, for each colour that has a flag; the remove button there takes the flag off; not kept; when its last flag goes, the lists are shown again | (P) |
| A section's heading | 36 high over rows of 30: a line on top, 6 of room, then a chevron in an 18 box at 16 (#808080), down while open and right while collapsed, and the name at 42 in 11/16 capitals, muted, in the middle of 30 whose last pixel is the next row's line; it stays at the top while its rows scroll; collapsing isn't kept | 6.4 for the chevron, 42, the type and the heights; 47.4 confirms 36 in the list; (P) for collapsing |
| The list menu | Make a copy… · Rename · Add section… · Clear list · Delete list · a line · Create new list… · Upload list… · Export list… · a line · the lists · flagged lists · All lists | 6.4's order for the first; (P) for Export's place |
| The list's file | comma-separated entries, `###NAME` for a section, named `<list>.txt`; an upload is a new list named after the file, numbered when the name is taken; a symbol that doesn't resolve is kept as written; a file of 1 MB at most, its first 1,000 entries, none longer than 100 | (P) until TM2 |
| Sorted lists | show no sections: the list's symbols sorted together | (P) |
| Live prices of the rows | a Binance symbol's 24-hour ticker stream, every other symbol in one request every 5 s for all subscribers, and a row that comes into view on its own 100 ms after; gathered for 250 ms; the same in the page at `/app`, on its event stream | the plan's T77; (P) for the 100 and the 250 |

## Not seen

- Left over from section 35 (2026-12-15, TradingView Desktop signed in): the globe button and its menu (not present on a one-chart layout), a drawing's right-click menu (none on the chart), Share layout's behaviour, the Autosave-off flow, the delete question and the Layouts dialog's default sort, the first-save question, a long layout name on the Save button, how many layouts Recently used lists, the Layouts dialog's favourite star in use, the replay's start menu, speed and interval lists, Select date dialog, watermark and legend in replay, other tabs' fills and a tab's close button, the names under the tab tags' last three colours, "Sync crosshair across windows" (Settings not opened), and every light theme value.
- Left over from section 32 (2026-12-09, a visitor): the post-market and holiday states of the status pill and their icons' shapes; the pill in the dark theme for the delayed and closed states; ADJ's look when on; the extended-hours control (Settings › Symbol wasn't opened); a split mark (none was on the charts seen); several events on one bar; the economic events' marks on the chart and Events breaks; the place of the earnings, dividends and splits switches that the model keeps (`esdShow…`); the overlay panel's split width by drag and whether it is remembered; the Clone/Copy, Move to and Manage layout drawings menus; a drawing's row in the object tree and its lock; the data window on an intraday interval (a Time row); what "More info", "More seasonals" and the other details buttons open (not clicked, as they may open a tab); a tile's double click and the sector zoom on the heatmap; the heatmaps, the screener page and News Flow in the dark theme (the site's pages follow the theme cookie, which stayed light); the screener's market menu and the Filters panel; a row's right-click menu in the screener; the IPO calendar's list under its top lists; the Trading panel itself (TM2); a toast.
- Toast notifications.
- Left over from section 31 (2026-12-09, a visitor): the replay toolbar and everything after the Replay button, which opens a sign-up card (LM2); Compare on the chart page itself, its legend row in the light theme, and the tooltips of the row's Hide, Settings and Remove (only More's was read); what New price scale and New pane draw; whether the dialog offers the chart's own symbol or one already compared, and whether it stays open after an add (every add was refused); a result row's fill under the pointer; the sync switches in a grid of more than one chart and how a disabled switch looks against an enabled one (LM4); the Layout setup menu in a window lower than 800, where it may scroll; the Save button's unsaved mark; Save indicator template… and Open template… for a visitor (not clicked).
- LM2's and LM3's rows (stage 3's PR 0 plan) wait for their passes; until then the stage 3 overview's proposals stand for them. LM4's and TM4's were read from TradingView's help pages (sections 33 and 34); what those pages don't say is still (P) and needs a paid plan to see: the gap between charts, the active chart's frame, the splitter's hit width, cursor and limits, the smallest chart, what maximize does to the others, whether the others take a synced symbol or interval at once, a synced crosshair's lines, time sync, date range sync with a range tab and Go to, the replay toolbar in All charts mode, how a forming bar moves under an update interval, the undo stack's scope, the watchlist alert's dialog, the expiry the alert dialog starts with, and whether a chart takes several strategies.
- The right-click menu on a drawing, and Keep drawing, Lock, Hide, Remove and the Eraser acting on drawings (2026-12-08): a visitor can't draw on the chart page, and the chart widget has no right-click menu and none of those buttons (sections 24 and 25).
- Task M2's rows (2026-12-09), which need a signed-in page and weren't tried, since the browser of this pass has no account: the right-click menu on a Trendline, a Text and a Long position (D38); the chart's right-click menu with a drawing and an indicator on it (D60); Keep drawing between two Horizontal rays (D24); Lock drawings, Lock indicators with an RSI, Hide all and Remove with a locked drawing (D25, decision 8); the Eraser on a drawing, a locked drawing and empty chart (D23); the crosshair's `+` button's click and menu (D63, decision 16); "Lock vertical cursor line by time" (D60); the selected drawing's toolbar on the chart page against 25.2 (D35); the Undo button's label after a new drawing, a move, a style change, a removal and Remove all (D17); ⌥H with the pointer in an indicator's pane (D31). The overview's proposals stand for these until then.
- Left over from section 30 (2026-12-09): a Date range's span under an hour (the pass used 1h and 1D), a position whose stop and target one bar both touched, a symbol change's undo entry chosen from the page's own symbol search (it was seen in the widget's stack after a change made through the widget's model), the Undo label after Zoom out (decision 25), and the navigation row's place in a pane of another width (one width was measured, so the rule that places it isn't known).
- Rendered hover state of an input field (only the token).
- Toggle "off" in the dark theme.
- Keyboard focus ring on toolbar buttons.
- A rendered scrollbar thumb (scrollbars are overlay and appear only while scrolling; tokens in §1.2).
- Favourites in the Indicators dialog (needs a signed-in account). Interval favourites were seen without one: section 2.1.
- The main menu button with an account's picture.
- Whether seconds/tick intervals and Volume footprint / TPO need a paid plan (not clicked).
- Panel resizing by drag.
- An indicator's plot on the price pane (2026-12-08, for PR 6's Task 37). Not signed in, the Indicators dialog lists the built-in "Exponential moving average" (`data-id="STD;EMA"`) but lays a "You'll need a free account" card over the list, and a click adds nothing. Task 38 measured the panes on TradingView's chart widget (section 17), but not a plot on the price pane; until then the chart draws studies with the browser version's options (web/js/chart.js `renderIndicators`): a line's width is the output's `lineWidth` or 1 dp, with round joins and butt ends as Lightweight Charts strokes it; dots are circles of 1.5 dp radius; a histogram rises from 0 with the volume's column widths.

## 41. Paper trading in the window and the page: proposals until TradingView's are measured signed in (stage 4's PR 9, 2026-12-16)

The trading pull request measured nothing new: its worker was not to use TradingView's apps or the owner's account, and section
[A4] (TM2: the Trading panel, the order ticket, the chart's lines and Replay Trading, signed in) hasn't been measured. What it
puts on screen follows the sections above where they have a number (2 for the Trade button, 10 for the menus' order rows, 23.7
for Settings › Trading, 32.15 for the keys, 37 for where the panel and the ticket go), and these proposals where they don't. Each
is (P) in the code's comments. Names are TradingView's; the sentences are TradeCraft's; the one new icon (two arrows, for Settings ›
Trading's tab and "Create limit order") is our own.

| Part | Proposal (P) | From |
|---|---|---|
| The Trade button | The measured pill, 61 × 28 at y 5 with corners of 14 and a line of 1 in the text colour, 8 of room at each side, right of Settings and before the sources' dot. A click opens the bottom panel on the Trading panel and a second click closes it; it is filled as a hovered button while the panel shows. Without TradingView's dialog of brokers: Paper Trading is the only one, and connected | section 2; section 32.14 shows the dialog a visitor gets |
| The Trading panel | The bottom panel's tab "Trading Panel", order 20. A head 52 high: "Paper Trading", then Account balance, Equity, Realized P&L and Unrealized P&L as a small muted label over the value, 28 apart, a gain in the up colour and a loss in the down colour; at the right "Commission…" and "Reset account…", 28 high. Under it the kit's tabs Positions, Orders and History over the kit's table | not measured: needs an account |
| The summary's figures | The balance is the starting balance and everything realized, fees taken off; the equity adds what the open positions gain or lose at their last prices; Realized is the balance less the starting balance | overview decision 12 |
| Positions' columns | Symbol, Side (Long or Short), Qty, Avg Fill Price, Last Price, Unrealized P&L, then the row's buttons: reverse and close, the kit's ghost buttons with a tooltip that names the symbol | not measured |
| Orders' columns | Symbol, Side, Type (a bracket says Take profit or Stop loss), Qty, Limit Price, Stop Price, Placed, then modify (opens the ticket on the order) and cancel | not measured |
| History's columns | Time, Symbol, Side, Qty, Fill Price, Commission, Realized P&L, Note: the fill's own note, with "delayed" and "after a gap" | overview decision 12 |
| A position off the charts | Listed; its price asked for every 5 s while the panel shows and the tab isn't hidden; "—" until it is known | plan, Review Focus |
| Reset | A dialog that asks first, with the starting balance in a field, 100,000; Enter is Cancel. A refusal (a paired browser) stays in the dialog | overview decision 12 |
| Commission Settings | A dialog with a select (None, Percent of the order's value, Fixed per order, Per contract) and an amount. None is a commission of 0. An account of today's browser version shows its `feePct` as a percent | overview decision 12; set through the new `POST /api/paper/commission`, from the host only, as the reset |
| The order ticket | A panel 320 wide at the chart's right with a gap of 4, which takes its room from the chart (the plan's 300 cut the fourth tab off). A head 48 high with the symbol over the account's name and a close button; Sell and Buy, 44 high, each with the last price, the chosen one filled; the kit's tabs Market, Limit, Stop, Stop Limit; the prices and "Units"; Take profit and Stop loss, each a checkbox and a field, and "Brackets in" Price, Ticks, Money or %; Order value and Commission; the engine's refusal in the down colour; the button, which says what it sends ("Buy 1 BTCUSDT @ 101.50 LMT") | section 37; not measured |
| A bracket's units | A tick is the last decimal of the symbol's prices; money is for the whole order; percent is of the entry; money and percent are rounded to the tick. Each is sent as a price on the entry's gaining or losing side | plan, T37 |
| A ticket's retry | A Place or Modify unanswered after 10 s is sent again, three times at most, a new order under the same client id. The id is kept while the ticket's order stays the same, its brackets as entered and not as priced; any change makes it another order, with a new id. An answer for a ticket that was opened again since is a toast, not the new ticket's | overview decision 12 |
| A position's line | Solid, at the entry price, in the up colour for a long and the down colour for a short; its box "Long 2  +12.40"; an × that closes it; not draggable | section 37's price line |
| An order's line | Solid, in its side's colour, "Buy 1 Limit"; draggable; an ×; a stop limit's is at its stop price | the same |
| A bracket's line | Dashed 4 on 4 off, the take profit in the up colour and the stop loss in the down colour, "TP 2  +40.00" and "SL 2  −20.00": what it gains or loses from the position's entry, or from the waiting entry order's price | plan, T38 |
| A limit dragged through the price | The engine fills it at the last price, as it fills an order placed through it. The engine refuses no drag by its side of the market; what it does refuse is said in a toast and the line goes back | the engine (`paper.Marketable`) |
| A drag and undo | An order's drag is no undo entry | plan, T38; to check on tradingview.com |
| Buy and Sell | A line of two buttons 4 under the symbol's values, from where the title's text starts: each 34 high with corners of 6 and a line of 1 around the pane's colour, 10 inside the line at each side, the last price 12/16 at 600 over the name 11/12 in capitals, Sell in #f23645 and Buy in #2962ff, 8 apart; the rows under them start 4 lower. Each has the last price: TradeCraft's sources give no bid and ask, so there is no spread between the two. On a pane too narrow for them the line ends before the chip of the rows that don't fit: a button that doesn't fit whole is left out with the one after it, and in a pane too low for the line there is no line | 47.2 (TradingView Desktop, dark); (P) for the 8 between the two, where TradingView has the spread with 8 at each side, for the light theme's colours, for the fill under the pointer, and for narrow and low panes |
| The menus' order rows | Stage 2's three rows, enabled. A pick opens the ticket filled in; with One-click trading the limit and stop rows place the order. A row says the quantity it sends (the ticket's last, 1 at the start) and the price in the chart's decimals, which is the price sent; its side is the one it had when the menu opened. "Add order on X at P…" always opens the ticket. A chart that shows the symbol decides the account: a live chart's entry is the live account's while another chart replays it | section 10; the plan's rule that nothing is placed by one click |
| The keys | ⇧T opens and closes the ticket; ⌥⇧B and ⌥⇧S are a limit order to buy and to sell at the last price. ⇧B and ⇧S aren't built: a letter with ⇧ is symbol search's | section 32.15 |
| Create limit order | A row of a Long or Short position's menu and a button of its toolbar, left of Settings: the ticket with the tool's entry as a limit and its target and stop as brackets, in prices | stage 2's plan; section 25.2 |
| Settings › Trading | Section 23.7's rows in its order, under "GENERAL" and "APPEARANCE", the rows under another one 28 in. Reverse position button governs the Positions tab's button, since a line has one button. Trading controls is when a line's × shows: on the line's row, or always. Project order for market orders is a dotted line (2 on, 3 off) at the last price while the ticket is on Market. A tick is "+20 ticks", a percent "+1.25%". Short lines start at their box | section 23.7; the looks aren't measured |
| An execution | A toast in each window's shown tab, "Bought 3 BTCUSDT at 101.50"; a mark on its bar in the trade marks' layer, with "Buy 3 @ 101.50" when Execution labels is on; the execution sound once, from the process or a page that notifies itself, at the alert volume | overview decision 9; section 37's trade mark |
| Replay Trading | The bottom panel's tab "Replay Trading", order 40 (the Strategy Tester has 30), while a replay runs, and after it for as long as it stays open, where it says that the replay ended; the Trading panel's look with its own Reset and no Commission. A chart that replays shows the replay account's lines and marks, and its ticket says "Replay Trading". The account keeps its positions when the replay ends | overview decision 13; section 35.4 saw a "Replay Trading" strip under the bottom bar, not its look |
| A replay step's fills | Each symbol's price once a step, from its chart with the shortest interval; a bar that forms over several steps is fed by what it gained; a start and a jump fill nothing; a market order fills at the last close shown, at the replay's moment | plan, T40 |

## 44. The screener and the heatmaps: proposals where section 32 has no number (stage 4's PR 14, 2026-12-16)

The screener and heatmap pull request measured nothing new: its worker was not to use TradingView's apps or the owner's account.
What it puts on screen follows sections 6.3 (the rail's button), 32.4 and 32.5 (the overlay panel and the screener in it), 32.9
(the screener page) and 32.10 (the heatmaps) where they have a number, and these proposals where they don't. Each is (P) in the
code's comments. Names are TradingView's; the sentences are TradeCraft's; the one new icon (a funnel beside two lines, for the
rail's Screeners) is our own. No logo, flag or other art of TradingView's is drawn.

**The screener.**

| Part | Proposal (P) | From |
|---|---|---|
| The page's head | 20 at the left and right, 12 over the screener's name; the screener's name ("Stock Screener", 14 px, with a chevron and the menu of the other screeners and the heatmaps) in a row of 28; the screen's name in a row of 36, 24px/28px 600 on the page and 20px/24px 600 in the overlay; 8, the pills, 12, the column sets, then the table | section 32.9's names and sizes; the gaps weren't read |
| The screener's menu in the overlay | In the page's own first row, under the panel's head, which has the rail page's name "Screeners". tradingview.com has the menu in the panel's head | section 32.4; the frame's panel head takes a name, not a menu |
| The market switch | The stock screener's first pill, a select with US and India and no flag. India has no address of its own | section 32.9 ("US", a flag, 104 × 34); overview decision 17's universes |
| The pills | Every pill the market is offered is shown, in TradingView's order where it has them (Price, Chg %, Mkt cap, Sector), then Vol, RSI (14), Tech rating, EMA (50), SMA (200), MACD level and our Custom condition; no add-filter and no more button. 34 high, corners of 8, 16 px in the muted colour, the text colour once the pill has a filter, a line of 1 around it, 8 apart, wrapping | section 32.9 |
| The overlay's Filters button | 96 × 34 with corners of 8 and a line of 1, "Filters" in 14 px, and the count of the filters that are set in a badge of 14 with corners of 7, 10 px 500 in the inverted colours; no AI button and no full-screen button. A click shows the page's pills under the row, the market switch first, and another hides them: tradingview.com opens its filters' own dialog there, which wasn't read | section 32.5 |
| A pill with a filter | Says what it keeps after its name: "Mkt cap > 10B", "Chg % −2 to 2", "Sector Technology" | not measured |
| A pill's menu | The kit's menu, 320 wide: the presets as two-line rows 48 high (a name over a hint), the one that is set picked; a line; "Manual setup"; and "Reset" while the pill has a filter. Without the card's name row, its remove button and its search field | section 32.9's card |
| The presets | Price's four are section 32.9's without the EMA and Bollinger ones. Mkt cap's Mega, Large, Mid, Small, Micro and Nano at 200B, 10B, 2B, 300M and 50M are TradingView's as best known. The others are ours: Chg % at 0 and ±5, Vol at 1M and 10M, RSI at 30 and 70, the rating's five words, the price over or under an average, MACD over or under 0. Sector's are the sectors of the rows in memory | section 32.9; the other menus weren't read |
| Manual setup | A dialog with a select (Above, Above or equal, Below, Below or equal, Between; Is for a text) and one or two fields. A number may end in K, M, B or T | not measured |
| The Custom condition pill | Ours. Presets in the rule builder's format and "Edit as JSON…", a dialog 520 wide with a box of several lines; what can't be read is said under it before anything is asked | overview decision 17 |
| The column sets | Overview and Technicals, the only two with a column a source fills. Tabs 34 high with corners of 6, 12 at each side of the name, the selected one filled with the hover colour at 600; one select in the overlay | section 32.9; section 32.5 |
| The columns' names | TradingView's short ones for Price, Chg %, Vol, Mkt cap and Sector; ours in their manner for Tech rating, RSI (14), MACD level, MACD signal, SMA (20) and the other averages | section 32.5 |
| The columns' widths | The symbol 200 at least (170 in the overlay) and what is left; a price and a market cap 124, a change 96, a number 104, a text 176, the rating 124. A table too narrow for every column leaves columns out from the right; tradingview.com scrolls sideways | not measured |
| The header | 50 high, 13 px in the muted colour, the text colour under the pointer, right-aligned over numbers. The sorted column has an arrow after its title, ↓ for the largest first. No search button in the first column and no add-column button | section 32.5 (a sort button 18 × 18 on the other side) |
| A click on a title | The largest first, a text column from A; the next click reverses. With every row in memory the rows are put in order there, otherwise the source is asked | not seen |
| A row | 41 high with a line of 1 under it. The ticker as a chip 24 high, 12 px 600 on the hover colour with corners of 6; the data-mode letter after it for a market that isn't live; then the name in 14 px. No flag mark and no logo. Numbers at the right, the currency after a price and a market cap in 11 px in the muted colour: USD, INR for India, USDT for the pairs | section 32.5 |
| The chart's symbol's row in the overlay | Filled with the watchlist's colour of a selected row, where tradingview.com has a 2 px outline with corners of 8 | section 32.5; the kit's table fills a row |
| Prices | 2 decimals from 10 up, up to 4 under that, 8 under a cent with the zeros at the end cut: a screen's row doesn't carry its symbol's decimals | not measured |
| A change, a rating | The theme's up and down colours (section 32.5 has #06806b / #22ab94 for a rise). The rating's words are Strong sell to −0.5, Sell to −0.1, Neutral to 0.1, Buy to 0.5, Strong buy above | section 32.5; the rating's edges are ours |
| The line over the table | At the right of the column sets' row, 12 px in the muted colour: "5,812 symbols · Nasdaq · 15 min delayed · as of 14:32", the time the machine's own. A refresh button of 34 after it. The rows in view are asked for again when they are a minute old, while the page is laid out | ours |
| What is missing | With rows: one line of 12 px under the column sets, what and why, with the link to the provider's key at the right where there is a Settings to open. Without rows: the frame's missing view in the table's place. Filters that leave nothing: "No symbol matches these filters." and Clear filters. A request that failed: its message and Try again | overview, "Missing data is said, never blank" |
| Screens | Save, a button of 28 after the screen's name, only while the screen differs from what was opened; it asks for a name the first time. The name's menu: Save screen as…, Rename…, Delete screen, a line, the market's default screen and the saved ones by name. No row of favourite screens, no undo and redo, no settings button | section 32.5's title row |
| A saved screen | `state.json`'s `screens`, an object by id: `{id, name, market, tab, columns, filters, sort, desc}`, the filters as `/api/screener`'s. Keys this version doesn't know are kept in the screen and in each filter; a column, a filter or a tab it can't show is left out of what is asked and kept as saved | overview, "Unknown keys are kept" |

**The heatmaps.**

| Part | Proposal (P) | From |
|---|---|---|
| The head | 20 at the left and right, 12 over the name; the name 24px/28px 600 with a chevron and the menu of the other map and the screeners; 8; the buttons, 34 high and 8 apart, wrapping; 8; the lines of 12 px; 8; the map | section 32.10; the gaps weren't read |
| The buttons | Selects named by what is chosen: Source ("US largest 500", India; "Crypto coins"), Size by (Market cap, Volume), Color by (its one choice, "Change 1D, %" or "Change 24h, %"), Group by on the stock map (Sector, No group), then "Open in Screener" after them and not at the right edge. No Share, Display settings and Fullscreen, and no zoom buttons | section 32.10 |
| The lines under the buttons | Whose data it is, how old and when it came ("Nasdaq · 15 min delayed · as of 14:32"); the source's own notice ("Data from CoinGecko"); what the map lacks and why, which on the US map is that the 500 largest companies stand in for the S&P 500 | overview decision 18 |
| A sector | A strip of 21 with its name at 4 from the left in 12 px in the text colour, no chevron and no zoom on a click; sectors are 2 apart and their tiles reach their edges | section 32.10 |
| What a tile shows | The ticker at 600 over the change, both in white: 20 px from 160 × 90, 18 from 110 × 64, 14 from 72 × 44, 12 from 52 × 34, 11 from 38 × 28; the change alone at 11 px from 30 × 14; nothing under that, and nothing that doesn't fit its tile with 4 to spare. No logo. A coin's ticker is its pair's without USDT, and a coin Binance doesn't list has CoinGecko's name | section 32.10 (the five sizes; "smaller tiles show only the change", "the smallest only the logo") |
| Where a step begins | Halfway between two of the legend's stops: a change of 0.5 % is in the step of 1 %, 2.5 % in the step of 3 %; on the crypto map 1.5, 5.5 and 10.5 % | section 32.10 names the stops, not their edges |
| The dark theme's colours | #f23645, #b22833, #801922, #303030, #1a3326, #056636, #089950 from the largest fall to the largest rise | 48.4, measured |
| The legend | Seven cells of 55 × 34 at the bottom left, 13 px, each over a strip of 8 in its colour; labels, not buttons | section 32.10 |
| The tile under the pointer | A line of 1 around it in the text colour, in the gap | not read |
| The card | 436 × 66 (the measured 436.5 × 65.5), 8 over the map's bottom edge, #131313 in both themes with corners of 6: the ticker 18 px 700, then Price, Market cap (or Volume) and the change, each 18 px in white over an 11 px label in #707070, 24 apart. A map narrower than the card and 16 has a narrower card | section 32.10 |
| A click on a tile | Shows its chart, as overview decision 18 has it; a visitor's click on tradingview.com did nothing | section 32.10 |
| How often a map is asked for | The stock maps when they are a minute old, the crypto map when it is ten minutes old, while the page is laid out. An answer is kept for the process, so a map opened again within that time shows the answer that is there with its time | the data design's budget for CoinGecko without a key |

**Reaching them.**

| Part | Proposal (P) | From |
|---|---|---|
| The rail's Screeners button | At the rail's foot (order 50), our funnel; it opens the stock screener in the overlay panel, and is there only where the binary has market data | sections 6.3 and 32.4 |
| The main menu's rows | "Screeners" and "Heatmaps", each with its pages beside it, after the desktop's own rows and before Import bars. tradingview.com reaches its pages from its site's menus, which the app doesn't have, and TradingView Desktop's own way to them wasn't measured | not measured |
| A page's tab | The page's title, as section 37 has it | section 37 |


## 45. News Flow, Calendars, events on the chart and financials (stage 4's PR 15, 2026-12-16)

This pull request measured nothing: its worker was not to use TradingView's apps or the owner's account. What it
puts on screen follows sections 23.7, 32.4, 32.6, 32.7, 32.8, 32.11, 32.12, 32.13 and 34.3 where they have a number,
and these proposals where they don't; each is (P) in the code's comments too. TM1's and [A4]'s rows will confirm or
overturn them.

| Part | What it is | From |
|---|---|---|
| A headline's row | 68 high: "3 hours ago · Reuters" 14/18 muted over the headline 14/18 at 500, each on one line, and a line of 1 under the row, #222222 / #f2f2f2; no provider logos; a headline of two lines is cut, not a row of 86 | 32.11 and 48.4 for the row, the type and the line; (P) for the words of the age, which are the details' (43) |
| A headline's click | the publisher's page, in the system's browser or a new tab, only for an absolute http or https address with a host | overview, decision 19; TradingView opens its own reader (32.8) |
| News Flow | "News Flow" 14/18 over the feed's name 24/28 at 600, pills 34 high with radius 8, the list 766 wide; no story pane, no selected row | 32.11; (P) for the paddings of 20 and 12 |
| News Flow's filters | Watchlist (the active list's first 8 symbols, 10 headlines each, shown first and chosen when there is a list), Market, Crypto, Forex, Mergers, and the symbol of an address that names one | (P) until TM1: TradingView's are Watchlist, Instrument and "Add filter" |
| News Flow's address with a symbol | `/news-flow/US-AAPL/`: the symbol's exchange and ticker with "-", any other character as "_" and its code in hex | (P): the server takes letters, digits, "-" and "_" in a page's address |
| Pills | 34 high, 16/24, 12 each side of the word, 8 apart; the selected one #222222 with white (#f2f2f2 with black in the dark theme), the others the hover fill | 32.6 for the height, the type and the colours; (P) for 12 and 8 |
| The Calendars panel | the overlay panel over the window's right half, header and rail included, as measured (32.4, TM1's note on decision 2); titled with the rail button's name "Calendars" (tradingview.com's panel says "Calendar"); pills with radius 17; Today 34 high, the week's arrows, the week 20/24 at 600, "Filters" with the count of set filters in brackets at the right | 32.4, 32.6; (P) for the count's form, where TradingView has a badge. **To check**: 32.4 and TM1's note measured the overlay at 640, 0 over the rail on tradingview.com; the review of PR 15 says TradingView's Calendars leaves the rail visible, which this follows until TradingView Desktop is looked at |
| A day's head | 40 high, #f9f9f9 / #131313, the day 14/18 at 600, muted for a day that passed, a bar of 3 in the text colour at the left of today's (dark on tradingview.com's light theme, so pale on the dark one); it stays at the top while its rows scroll | 32.6 for the height, the colours, the type and today's bar; (P) for the bar's 3 |
| An economic row | 62 high with a line of 1 under it (#222222 / #f2f2f2); a time column of 79 with the time 14/18 in the chart's zone ("All day" for a row without a time), the next event's in a badge 22 high with radius 6, white on #f23645; under it the country's code 12/16 muted and the importance mark, three bars of 3 that are 6, 10 and 14 high, filled to the level in #2962ff for high and the text colour otherwise; the title 14/18; under it Actual, Forecast and Prior, each in its own third of what is right of the time's column, the name 12/16 muted with a colon and the value 14/18 after 4, the actual at 600; a figure that isn't there is left out with its name; a fall has U+2212 | 32.6 and 48.4; (P) for the code in the flag's place and the bars' sizes |
| The filters' menu | 241 wide: Only high importance (switch), a line, Countries › G20 or All countries, a line, Timezone with the chart's zone, which opens Settings › Symbol. Earnings and dividends: Watchlist only (switch), a line, Timezone. No Primary listing and no Categories: no source has them | 32.6; (P) for Watchlist only and for what Timezone opens |
| The other calendars | rows of 41: the ticker 14 at 600 and the company's name 12 muted, then columns right-aligned under titles 11 muted. In a table where a name doesn't fit beside its ticker (the earnings' eight columns leave the symbol 80), every name is on a line of its own under the ticker, as wide as the row, and the figures are on the ticker's line (tradingview.com's table is wider than the panel and scrolls sideways instead). Earnings: Time ("Before open", "After close", where the source says), EPS estimate, EPS, Surprise (signed percent, up and down colours), Revenue estimate, Revenue and Revenue surprise when a row has revenue, and Market cap when a row has one; amounts as the legend writes a volume (124.3 B); with more than six columns the figures are 13 and a title too wide for its column is on two lines. Dividends: Amount, Ex-dividend date (600), Payment date. IPO: Price range, Shares. No logos, no dividend yield, no "Earnings materials", no IPO top lists, no "Coming soon" pill, no date picker | 32.6 for the rows and the columns; (P) for the widths, the Time column's words (TradingView has an icon) and the 13 |
| A calendar older than an hour | asked for again when its panel is shown | the plan's lifetimes |
| Events' marks | as 32.7: 12.5 above the time scale's top; earnings a hexagon 24 × 26 stroked 1.5, #089981 after a beat (EPS at or over the estimate, as numbers the source gives), the theme's down colour after a miss, muted without both figures; a report, a dividend and a split are on the first bar of their date on intraday charts; dividends and splits a ring of 9.5 and 2 on a disc of 11.5 in #2962ff, with D and S; news a ring of 9.8 and 1.5 on a disc of 10.5 in #9c27b0 / #ab47bc with N in the icon's place; an economic event the news' ring in the muted colour with its country's code | 32.7; (P) for the miss, splits, the N, and economic events, whose marks weren't seen |
| Events close together | marks whose bars are less than 24 apart on screen are one mark, the first one's shape with their count | (P): stacked events weren't seen |
| With several panes | the marks are over the time scale, at the foot of the lowest pane | (P): measured on a chart with one pane |
| An event's card | a card 300 wide above the mark with corners of 10, a stripe of 4 at its left in the mark's colour and 16 of room inside: a section for each kind, its title 18/24 at 600 ("Earnings & Revenue", "Dividends", "Split", "Economic events", "Latest updates"), rows 14/22 with values at 132, section labels 11/16 muted; earnings: Date ("Mon 02 Nov '26"), Period Ending ("Sep '26"), EARNINGS and REVENUE each Reported, Estimate, Surprise (amount and percent, "0.111 (5.56%)", name and figures at 700 in the up or down colour); dividends: Ex-dividend date, Amount; a split: Date, Ratio; an economic event: its title at 600, Date, Actual, Forecast, Prior; a headline's row of 48 opens its publisher; an earnings mark of a US symbol ends with "Add alert on EPS…" and "Add alert on revenue…" in the accent colour. A row is filled only under the pointer; dates of a day's event are in UTC | 48.3 for the width, the stripe, the padding, the dates and the surprise; 32.7 for the sections, the type and 132; 34.3 for the alert; (P) for the padding, the heights of headline and alert rows, the split's and the economic event's rows, and the missing icon, "Earnings call", Standardized and "See all" |
| Events breaks | a line of the chart's line width through every pane at each economic event, #9598a1 at 60% until a colour is picked | 23.7 for the row and its colour button; (P) for the line and its first colour |
| Settings › Events | EVENTS: ☑ Economic events, under it ☑ Only future events and ☐ Events breaks ■ (both off while Economic events is off) · ☑ Latest news · ☐ News notification · ☑ Earnings · ☑ Dividends · ☑ Splits. No Ideas | 23.7; (P) for the last three rows: tradingview.com keeps them with the series (32.7) and where it shows their switches wasn't seen |
| News notification | a toast "AAPL: the headline" for a headline newer than the newest of the first answer that had the news (turning it on later tells nothing of the headlines there were); the last 32 are kept; asked every five minutes while a chart shows the symbol and its tab is shown | (P) |
| In replay | no event after the replay's moment, economic events to come included; News notification goes on | (P) |
| Fundamentals in the Indicators dialog | Built-In › Fundamentals after Technicals; the symbol's figures in one list under headings Income statement, Balance sheet, Cash flow, Statistics, Forecasts, rows of the dialog's own 32; a symbol without figures has one line that says why | 32.13 for the name, the place and the order; (P) for headings in the tabs' place and no star |
| A financial study | a pane of its own, one line of the studies' own look that steps at the report dates; the legend has the figure's name, " · " and its unit, then the period; the values written short (94.9 B); Period (FQ, FY, TTM) in its settings | [A4] not measured: (P) throughout |
| A symbol's financials page | the name 14 at 600 and the symbol 14 muted, "Fundamentals and stats" 28/36 at 600, a pill for each statement and Statistics, Annual and Quarterly beside them, a table with rows of 32, the names in 280 and a column of 120 for each period, right-aligned, as many as fit; where the figures are from at the foot | 32.12 for the title and the switches; (P) for the rest, and for the amounts, written as the legend writes a volume (29.1: "416.2 B", two decimals under a thousand). No breadcrumb, no tabs of the symbol's other pages, no charts |
| A symbol's address | `/symbols/NASDAQ-AAPL/financials-overview/`; NASDAQ, NYSE, AMEX, ARCA, BATS, CBOE, OTC and IEX read back as TradeCraft's `US:`; a listing's "NASDAQ-GS" and "NYSE Arca" are NASDAQ and NYSE; a ticker's "." is "_2E" | overview, decision 2 (ruled 2026-12-15); (P) for the list of US exchanges and the "_2E" |
| More financials | a "More …" link under the details' key stats, 21 high, 12/17, accent, centred | 32.8 |

## 46. About TradeCraft, the first run and the update notice: proposals until TradingView Desktop's About window is measured (stage 5's PR 2, 2026-12-16)

TradingView Desktop's About window wasn't measured for this pull request: the plan's Step 1 asks for one look at it with Computer Use, which the worker didn't have. Every row below is (P) until that look; no wording of TradingView's is used. Lengths in dp.

**About TradeCraft.**

| Part | Proposal (P) | From |
|---|---|---|
| Where it opens | The main menu's last row, after a line (order 90), on the desktop and in the page; on a Mac also the first item of the menu bar's TradeCraft menu, over a line, as on any Mac. It opens in the focused window's shown tab, and the menu bar's item is off while a Mac has no window | not measured |
| The dialog | The kit's dialog, 400 wide, titled "About TradeCraft", with its close button; Esc and a press beside it close it | the plan's fallback |
| The app's part | Centred: the mark at 64, 12, "TradeCraft" at 15 semi-bold, 4, "Version 0.1.0 (a1b2c3d4e5f6)" at 13 muted, 12, the licence's line at 12, 12, "Open-source licences" and "Source code" in the dialog's button size, 8 apart, 20 | not measured |
| A line | 1 in the border colour across the body, 20 under it | ours |
| The data's part | Left-aligned at 12 muted, 4 apart: FRED's sentence as its terms give it, "Data provided by CoinGecko" (the CoinGecko attribution in internal/providers) as the compact button that Settings › Data draws, the sentence on market data and advice, then 12 and NOTICE's sentences whole | the data design's terms; NOTICE |
| Open-source licences | The kit's wide dialog (840) over the About dialog, the notices a line a row of 17 at 12, broken at 100 characters, 20 in from each side, from the top each time it opens | ours |

**The first run.**

| Part | Proposal (P) | From |
|---|---|---|
| The window | 480 × 360, its own, titled "TradeCraft", not resizable, in the dark theme | ours: TradingView Desktop signs in instead |
| Its content | 32 in from every edge: the mark at 64 centred, 16, "Welcome to TradeCraft" at 15 semi-bold centred, 8, one muted paragraph at 13, 24, "Import from an earlier TradeCraft folder…" as a primary button the width of the column, 8, "Start fresh" as a plain one, 16, then "Importing…" in the muted colour or a refusal in the down colour | ours |
| After an import with keys to enter | "Imported", the sentence that names Settings › Data, the providers on one line joined by commas, 24, "Continue" | ours |
| After an import whose secrets.json couldn't be read | "Imported", then "The earlier folder's keys couldn't be read, so none of them came along. Enter them again in Settings › Data." muted, 24, "Continue" | ours |

**The update notice.**

| Part | Proposal (P) | From |
|---|---|---|
| The toast | The kit's toast with a close button: "TradeCraft 0.2.0 is available." at 13, 8, a compact primary "Download" button under it at the left. It stays until Download or × | ours: TradingView Desktop updates itself |
| The switch | "Check for updates" in the main menu after Proxy… (order 55), with the globe icon and the menu's switch, on by default; the desktop only, and not in a dev build or with TC_NO_UPDATE_CHECK=1, which never check | overview decision 5 |

**Launch at login waiting for approval (macOS).**

| Part | Proposal (P) | From |
|---|---|---|
| The row | The switch off, with "Waiting for your approval in Login Items" as the row's second line (the menu's Detail, which makes the row 48 high) | ours |
| Turning it on | The kit's toast with a close button that stays: "Allow TradeCraft in System Settings › General › Login Items to launch it at login." and a compact primary "Open Login Items" button, which opens that pane | ours |

## 47. Stage 4 beside TradingView (stage 4's PR 16b, 2026-12-16, TradingView Desktop 3.5.1, signed in, free account, dark theme)

Stage 4's comparison (the PR 16 plan's Task T72), widened into the check before launch: the numbers first, then the screens.

### 47.1 What could be looked at

TradingView Desktop was read over the DevTools protocol, without changing the owner's layout (NIFTY, 1D, one chart). From 19:02 IST its chart page was under an upgrade card that has no close button: `data-dialog-name="gopro"`, "Analyze markets in TradingView Desktop", the cards "Current plan Basic" and "Recommended Essential", and one button, "Upgrade now" (`data-qa-id="upgrade_paywall_button"`). Esc and a click beside it don't close it, and it was left alone: nothing was hidden, removed or clicked through. Under it the page was still drawn, so what was already on screen could be read from the DOM and from screenshots: the legend with its Sell and Buy buttons and status pill, the watchlist with four sections, and the details pane. Nothing could be opened, hovered or scrolled. The page's prices had stopped during the session of 15 Dec (the legend's bar is that day's, "Market open" at 19:04 IST on the 16th), so its last prices aren't the market's. The window was 1152 × 830 CSS px at pixel ratio 2, dark theme; no light value was seen.

Not seen because of the card, and still proposals (P) where they were: the Create alert dialog, the Alerts page, alert lines and toasts; the Trading panel, the order ticket, order and position lines and their tags beside the last price's; the Strategy Tester and its report; the Object tree and the Data Window; the Pine Editor's place; the snapshot menu and Export chart data; the freshness and market items' cards and the other states' icons; ADJ on; extended hours; a row's menu and the flag colours; the screener, the heatmap and News Flow in the dark theme; the Calendars panel on TradingView Desktop (rail covered or not); an event's card; a financial study; every light value. Each needs the owner's window without the card, or a paid plan where this document says so.

### 47.2 Sell and Buy in the legend (CSS)

| Part | Measure |
|---|---|
| The line | under the symbol's values: the series' item ends at 88.5 and the buttons start at 92.5 (4 under), 34 high, 208.7 wide, from 65, where the title's text starts (the legend's box at 60); the next row (Vol) starts at 130.5, 4 under them. Section 7's "Between the rows: 42" is this line with its room |
| A button | 85.2 × 34 for "25,881.70": a line of 1 in its colour, corners 6, the pane's colour inside, `padding: 0 10px 2px`; the price 600 12px/16px on top, the name 400 11px/12px in capitals under it, both centred, in the button's colour |
| Colours | Sell #f23645, Buy #2962ff (dark) |
| Between them | the spread, "0.00", 400 10px/10px #dbdbdb, with 8 at each side |

### 47.3 The details pane (CSS)

Measured for NSE:NIFTY, an index, in a pane 300 wide whose column is 16 in.

| Part | Measure |
|---|---|
| The head | 48 high: a logo of 24, then the ticker 600 14px in capitals at 48; three buttons of 38 at the right |
| Name and type | "Nifty 50 Index", a dot of 3 (#8c8c8c), "NSE": 12px/22px; under it the type, "Index", 12px/17px #8c8c8c in a box of 21 |
| The price | 12 under the type's box: 600 28px/36px, the digits that changed last in #f7525f; 4 after it two lines of 16: "D" 12px/16px #ff9800 over the unit ("POINT") 12px/16px #b8b8b8 |
| The change | under the price, 600 16px/24px #f7525f for a fall: the amount, then 8, then the percent |
| The session | under the change, 18 high, #089981: an icon box of 18 with a disc of 8, then "Market open" 13px/18px |
| Volume | 12 under the session: "Volume" at the left and "Avg. volume (30D)" at the right edge, 12px/16px #707070, each over its value 13px/18px ("117.29 M" and "354.46 M", a narrow no-break space before the letter); 4 under the values a bar 268 × 6 with corners 12, #26c6da, its left 66.6 in #3179f5: the volume's share of volume and average together (117.29 / 471.75 = 0.2486); 4 under the bar |
| News | 12 under the volume's block: a box with corners 8 and `padding: 8px 12px` on rgba(179,136,255,0.2), "News" 600 12px/16px #b388ff, a dot, the age #8c8c8c, the headline 12px/16px on two lines, "More events" #8c8c8c |

TradeCraft's pane now has the letter over the currency, the 8, the icon's box, the average at the right edge, the dark label, the narrow space and the bar. It keeps its own head (no logo, one button), a gap of 8 before the price, its headline rows (43) in place of the tinted box, and the theme's down colour for a fall.

### 47.4 The watchlist (CSS)

| Part | Measure |
|---|---|
| The rows' box | 6 of room over the first row and under the last |
| A row | 30 in the list; a logo of 18 at 16, the symbol 14px/14px at 40, the data's letter 700 10px/12px #ff9800 4 after the symbol, then Last, Chg and Chg% in 14px, a fall in #f23645 |
| A section's heading | 36 in the list (the element is 37: its last pixel is the next row's line): a line of 1 on top (#222222), 6 of room, then 30 with the chevron's 22 hit box at 14 (an 18 icon at 16, #808080) and the name at 42, 400 11px/16px in capitals, #8c8c8c |
| The Trade button | 60.8 × 28 at y 5, corners 14, as in section 2 |

### 47.5 The numbers

TradeCraft ran on a scratch folder with no key (Yahoo, Nasdaq, Binance), read through its API on 16 Dec 2026 at 19:05 IST. TradingView's are the frozen page's, so only what a frozen page still says rightly is compared: a finished part of a bar, and the previous close that a row's last and change imply.

| What | TradingView | TradeCraft | |
|---|---|---|---|
| NSE:NIFTY, 15 Dec, open, high, low | 26,017.20, 26,050.20, 25,815.25 | 26,017.20, 26,050.20, 25,815.25 | the same |
| NSE:NIFTY, close of 14 Dec | 25,931.50 (25,881.70 + 49.80) | 25,931.50 | the same |
| NSE:BANKNIFTY, close of 14 Dec | 64,391.65 | 64,391.65 | the same |
| NSE:RELIANCE, AXISBANK, HDFCBANK, ICICIBANK, BAJFINANCE, close of 14 Dec | 1,283.7, 1,462.9, 875.00, 1,678.4, 1,103.5 | 1,283.70, 1,462.90, 875.00, 1,678.40, 1,103.50 | the same |
| BSE:SENSEX, the close its row implies | 84,350.42 (84,360.69 − 10.27) | 84,602.55 for 14 Dec (Yahoo's ^BSESN); no day of Yahoo's closes at 84,350.42 | differs by 252; not explained: the row may have stopped at another moment than NSE's, or Yahoo's close is off. For the owner to look at on a live page |
| NSE:NIFTY, kind | Index | Stock | fixed: India's indices are an Index |
| NSE:NIFTY, volume | 117.29 M part-way through 15 Dec; 30-day average 354.46 M | 267.9 K for the whole of 15 Dec; 30-day average 369.98 K | Yahoo's volume of India's indices looks like thousands of shares. Not changed without a finished day to compare; for the owner to look at |
| FX:EURUSD, the close before 15 Dec | 1.07430 | 1.07849 (Yahoo's 14 Dec close), 1.07428 (its 15 Dec open) | a source's difference: TradingView's forex day ends at 17:00 New York, Yahoo's at midnight UTC |
| TVC:SPX, NSE:CNXIT, FX_IDC:USDINR, BITSTAMP: crypto, NSE futures | shown | no keyless source for these names | not compared |

Found on TradeCraft's own numbers while comparing, and fixed:

- **A US stock's last hour was one flat price without volume after the close.** Yahoo ends a chart of bars within the day with a row stamped at the session's end that is the closing price four times, with no volume. On the hour's grid it took the last hour's place (AAPL, 15 Dec, 20:30 UTC: 327.68 four times and 0, where the hour traded 329.69 to 330.375 to 327.63 on 4.71 M shares), and on five minutes it was a bar at 16:00 New York, after the session. It is now the close of the last bar, so that bar ends at the day's close (327.68). Where the session's last bar had no trade (an illiquid symbol, no row or one without a price), the closing price is that bar, and the bar before keeps its own close. The time of day is compared in the exchange's zone at each date's own offset, so a row of the other half of the year is neither folded nor missed across a change of the clocks. Forex and crypto, whose period Yahoo names as nearly a whole day, have no closing row: their last row is the forming bar, flat and without volume in its first seconds. Yahoo's period for EURUSD=X and BTC-USD (00:00 to 23:59) is taken from memory; the repository has no recorded Yahoo answer for them.

Looked at and right: AAPL's splits (2:1 on 16 Jun 1987, 21 Jun 2000 and 28 Feb 2005, 7:1 on 9 Jun 2014, 4:1 on 31 Aug 2020) and its bars across the last of them (28 Aug 2020 closes at 124.81 and 31 Aug at 129.04, both in today's shares); its dividends (0.27 with ex-dates 10 Aug and 12 Nov 2026); its last report (2 Nov 2026, EPS 2.05 against an estimate of 1.98); NSE's hours (pre-open 09:00, 09:15 to 15:30); the indicators, which `internal/ta`'s reference tests hold against a second implementation written from TradingView's published formulas. None of these could be read from TradingView under the card.

### 47.6 What this pass changed, what is the same, what still differs

Changed to the measured values: Sell and Buy (47.2); the details pane (47.3); the watchlist's section heading, 36, and the letter's 4 (47.4); a calendar's day, 40 (32.6). Changed because it was cut on screen: the Data Window's row of a one-plot study ("EMA", not "Exponential Moving Avera…"; a study of several plots of which only one has a value keeps that plot's name, "Basis"); Export chart data's pattern label ("Pattern", with the letters on a line under the fields); a company's name in the earnings calendar (under its ticker, whole).

The same: the Trade button; the row of 30; the status pill's Open (#42bda8) and "15 min delayed" (#ff9100, 12px/16px) in the dark theme; a section's chevron and name; today's bar on a calendar day (in the text colour, as measured in the light theme).

Still different, with the reason: a position's or an order's tag on the price scale covers the last price's tag when the two prices are close (TradingView's rule for these tags couldn't be seen under the card; the indicators' tags follow its `_fixLabelOverlap`); the flag colours are a submenu, not a row of discs (the row's menu couldn't be opened); the calendars' names go under the tickers where TradingView scrolls sideways; the details keep their own head, gap and headline rows (47.3); everything listed under 47.1.

## 48. Stage 4 beside tradingview.com, second part (stage 4's PR 16c, 2026-12-16, 15:10–16:30 UTC, a visitor)

Chrome through Playwright's library, 1280 × 800, pixel ratio 1, on the profile kept for these passes. The profile was **not signed in** (`is-not-authenticated`, no session cookie), so this is a visitor's pass like section 32, in the light theme and, with `?theme=dark`, the dark one. US markets were open. **CSS** is `getBoundingClientRect` and `getComputedStyle`; **px** a screenshot's pixel; **beh** a click or a hover. Colour pairs are light / dark. Nothing was saved, drawn or bought; the one sign-up card that opened without a close button (48.1) was left by loading the page again.

### 48.1 What a visitor can't open

Each of these opens a sign-up card ("Join for free"), so its screen is still as the sections above have it, a proposal (P) where they say so: an indicator from the Indicators dialog (the dialog itself opens and lists; "Access over 100,000 trading indicators"), so also RSI, EMA, MACD and Bollinger in the data window, the Strategy Tester, a financial study and the object tree's rows for studies; "Adjusted for dividends" in the Dividends menu (a card without a close button, `data-dialog-name="gopro"`, as section 47.1's; Esc and a click beside it don't close it); the Create alert dialog, the Alerts page's rows, alert lines and toasts; Paper Trading, the order ticket, order and position lines and their tags beside the last price's. These need a signed-in account.

### 48.2 The bottom bar's right end, the Dividends and Session menus, the session's shades (CSS, px, beh)

| Part | Measure |
|---|---|
| A crypto chart, an index (BINANCE:BTCUSDT, NSE:NIFTY) | the clock ("Timezone") is the last button and ends at the bar's last 4; no other button |
| A stock on 1D (NASDAQ:AAPL) | the clock 104.2 wide ending at 877.3; then 9; then `data-name="adj"` 39.7 × 38 at 886.3, padding 0 6, 14px/18px, reading **TRD** (aria "As traded — not adjusted for dividends") |
| A stock on 5m | the clock ending at 837.3; `data-name="session-menu"` 40 × 38 at 837.3 reading **RTH** (aria "Regular"), **ETH** with extended hours (aria "Extended"); then 9; then TRD at 886.3 |
| The Session menu | 124.9 wide over the button, radius 10, padding 6 0; a header "SESSION" 11px/16px #808080, capitals, letter-spacing 0.4px, padding 0 12; rows 32 high with the label 14px at 12: Regular, Extended, 23 hours (with a tag "NEW", 8px 700 white on #ff9800, radius 3), 24 hours; the one in use #222222 with white / #f2f2f2 with #000 |
| The Dividends menu | rows 268 wide in a card of 280: a title "Dividends" 14px/18px 600 with a help mark 18 (#b8b8b8) in a row of 40; "Adjusted for dividends" with a tag ADJ and "As traded" with a tag TRD, labels 14px/18px, each over a description 12px/16px #707070 that wraps to two or three lines (rows of 80 and 64); a tag is 8px 700 capitals, letter-spacing 0.5px, 12 high, radius 3, on #636363 at 15%; the row in use #222222 with white text / #f2f2f2 with black |
| Choosing Extended | works for a visitor: the button reads ETH and the chart loads the pre- and post-market bars |
| The shades with extended hours | behind the bars before the open **#ff9800 at 8%** (px #fff7eb / #140c00) and behind those after the close **#2962ff at 8%** (px #eef3ff / #030814), the pane's whole height |
| Symbol info (legend › More › Symbol info…) | a session bar for the day with the pre-market in orange, the regular session in green and the post-market in blue: AAPL 09:30 to 16:00, "Exchange timezone: New York (UTC-5)"; NIFTY 09:15 to 15:30 with a pre-open mark at 09:00, "Kolkata (UTC+5:30)" |

TradeCraft's bar now has both buttons, their menus and the two shades. Its Session menu has Regular and Extended only (no keyless source has the 23- and 24-hour sessions' bars), and the Dividends menu's second lines are one line each, in its own words.

### 48.3 Sell and Buy under the pointer, an event's card, a watchlist row's menu (CSS, px)

| Part | Measure |
|---|---|
| Sell and Buy at rest, both themes | as 47.2: the pane's colour (#ffffff / #000000) with a line of 1 in #f23645 and #2962ff, the texts in the line's colour |
| Sell under the pointer | fill #ffebec / #331f20, line #cc2f3c, texts unchanged |
| Buy under the pointer | fill #e3effd / #132042, line #1e53e5, texts unchanged |
| An event's card | 300 wide, radius 10, padding 16 16 16 20: the left 4 are a stripe in the mark's colour (#089981 after a beat, #2962ff for a dividend); fill #ffffff / #131313; shadow 0 0 2 #dbdbdb and 0 3 9 #ebebeb (black in the dark theme) |
| Its head | the mark's icon 28 at the left, the title 18px/24px 600 at 34 after it, a help mark 18 (#b8b8b8 / #555555) |
| Its rows | 14px/21px (dates) and 14px/22px (figures), the label at the left and the value 132 after it; group names EARNINGS and REVENUE 11px/16px #707070 / #8c8c8c, capitals, letter-spacing 0.4px |
| An earnings card (AAPL, 2 Nov 2026) | "Earnings call" (a button 28 high, radius 8, line #ebebeb / #303030); Date "Mon 02 Nov '26" with a moon mark for after the close; Period Ending "Sep '26"; EARNINGS: Standardized 2.099, Reported 2.10, Estimate 1.989, **Surprise 0.111 (5.56%)**; REVENUE: Reported 114.48 B, Estimate 113.4 B, **Surprise 1.07 B (0.95%)**; Surprise's name and figures 700 in #089981; "See all AAPL earnings" (a button 28 high) |
| A dividend's card | Ex-dividend date "Thu 12 Nov '26", Amount 0.27, Payment date "Mon 16 Nov '26"; "More AAPL dividends" |
| Amounts | a narrow no-break space (U+202F) before K, M, B and T, in the card, in the legend's volume and in the screener's cells |
| A watchlist row's menu (right click, a visitor) | 246 wide, radius 10, padding 6: rows 234 × 32 with radius 6, an icon 28 at 4 and the label 14px/18px at 36; "Flag/Unflag TSLA" with "⌥ ↵" 12px/16px #8c8c8c at the right; a row 42 high of seven discs 16 in boxes of 28, the first box 6 left of the labels; a line of 1 (#ebebeb / #303030) with 6 over and under it; Add TSLA to watchlist ›, Add TSLA to compare, Add note for TSLA; a line; Add section, Add symbol. A row under the pointer #f2f2f2 (light) |
| The discs | red #ff5252, blue #2979ff, green #81c784, orange #fbc02d, purple #ba68c8, cyan #00e5ff, pink #f48fb1, in that order, the same in both themes |

### 48.4 The pages and the Calendars panel in the dark theme (CSS, px)

| Part | Measure |
|---|---|
| The screener's cells | a volume "8.89 M", a market cap "4.74 T" with a small USD after it, "430.43 K": two decimals at most, U+202F before the letter; a plain figure "0.24", "36.35"; a fall with U+2212, #f7525f in the dark theme |
| The stock heatmap's legend, dark | −3% #f23645, −2% #b22833, −1% #801922, 0% #303030, 1% #1a3326, 2% #056636, 3% #089950; the light theme's are section 32.10's |
| News Flow's rows | 68 high (86 with a headline of two lines), the headline 14px/18px 500; a line of 1 under each, #f2f2f2 / #222222 |
| The Calendars panel, dark | the widget starts 16 after the panel's left edge and its content 20 further (676 of a panel from 640), to the panel's right edge; pills 34 high, radius 17, 16px/24px, padding 0 15, the chosen #f2f2f2 with #000 and the others #222222 with #b8b8b8: Economic, Earnings, Dividends, IPOs; Today, a date button 34 (line #303030, radius 8), the arrows and the range 20px/24px 600; a day's head 40 high #131313 with the day 14px/18px 600 at 20 |
| An economic row there | 62 high with a line of 1 #222222; the time's badge 54.7 × 22 at 12; the flag 18 at 19.5 and 35 down, the importance mark 18 after it; the title at 83; under it three columns of a third of the rest each (175 of 525): "Actual:", "Forecast:", "Prior:" 12px/16px #8c8c8c and the value 14px/18px (the actual 600) right after; a figure that isn't there isn't shown; "−1.4%" with U+2212; units after a narrow space ("1.771 B $") |

### 48.5 The numbers

TradeCraft ran on a scratch folder with no key (Yahoo, Nasdaq, Binance) and was read through its API; tradingview.com through its data window, bar by bar. A visitor's US stock prices within the day are Cboe One's ("NASDAQ by Cboe One").

| What | tradingview.com | TradeCraft | |
|---|---|---|---|
| NASDAQ:AAPL 1D, 1 to 15 Dec 2026, open, high, low, close, volume | 15 Dec: 332.21, 333.38, 327.63, 327.68, 39.99 M; the others in the pull request's report | the same on each of the eleven days (Nasdaq; 39,990,610) | the same |
| AAPL 1D, the forming day, 16 Dec 15:15 UTC | 326.58, 327.31, 323.20 | 325.0852, 327.06, 323.48 | **fixed**: Nasdaq's day so far is one price a minute; the bar takes its open, high and low from Yahoo's day (326.575, 327.315, 323.20) |
| AAPL 1h, 14 and 15 Dec | 15 Dec 20:30: 329.69, 330.38, 327.65, 327.67, 534.4 K | 329.69, 330.375, 327.63, 327.63, 4.71 M (Yahoo) | a source's difference: Cboe One's trades against the consolidated tape's; prices a few cents apart, volume about an eighth |
| AAPL 1h, the forming hour, 16 Dec 15:17 UTC | 326.61, 327.31, 323.20 | 325.55 four times, volume 0 | **fixed**: Yahoo's last-price row took the forming bar's place on every interval within the day; after the fix 326.575, 327.315, 323.20 |
| AAPL around the split of 31 Aug 2020, as traded | 28 Aug: 126.01, 126.44, 124.58, 124.81; 31 Aug: 127.58, 131.00, 126.00, 129.04 | 124.81 and 129.04 (47.5) | the same; adjusted for dividends needs an account (48.1) |
| BINANCE:BTCUSDT 1h, 16 Dec 11:00 to 14:00 UTC | 14:00: 43,798.37, 43,877.22, 43,268.00, 43,445.97, 2.67 K | 43798.37, 43877.22, 43268, 43445.97, 2666.24 | the same on each bar |
| NSE:NIFTY, BSE:SENSEX, NSE:BANKNIFTY 1D, 2 to 15 Dec, open, high, low, close | NIFTY 15 Dec: 26,017.20, 26,050.20, 25,815.25, 25,900.60 | the same to the paisa on each of the ten days (Yahoo) | the same |
| BSE:SENSEX, the close before 15 Dec | 84,602.55 (84,459.91 + 142.64) | 84,602.55 | the same: 47.5's 252 was the frozen page's |
| BSE:SENSEX, 16 Dec's close, read at 15:21, 15:59 and 16:23 UTC | 83,537.32 | 83,528.36, with no volume yet | Yahoo's row of the day is provisional for hours after the close (the days before agree); not changed |
| India's indices, a day's volume | NIFTY 267.88 M, SENSEX 12.17 M, BANKNIFTY 241.49 M on 15 Dec | 267,900, 12,200, 241,500 | **fixed**: Yahoo's are thousands of shares, on each of the ten days; charts now have 267.9 M |
| NIFTY 1h, volume | 19.39 M in the last hour | 0 | Yahoo has no volume within the day for India's indices |
| NIFTY 1W | 30 Nov: 25,785.70, 26,150.55, 25,457.15, 25,698.90, 1.84 B | bars of 1 Oct, 1 Nov, 1 Dec | **fixed**: Yahoo answers `interval=1wk&range=max` with a bar a month, for every symbol; asked with a window the weeks are tradingview.com's |
| RSI (14), EMA (10, 20, 50, 200), SMA (20, 200), MACD level (12, 26) on AAPL 1D (the technicals page, on its close of 326.91) | 32.61; 338.94, 343.37, 342.76, 315.18; 346.67, 309.93; −3.84 | 32.6142; 338.9385, 343.3729, 342.7629, 315.1814; 346.6735, 309.9320; −3.8369 on the same close | the same. MACD's signal and histogram and Bollinger's bands need an account; its basis is SMA (20) |
| AAPL's sessions and state | 09:30 to 16:00 New York, "Market open" | the same, open until 16:00 −05:00 | the same |
| AAPL's last dividend | ex 12 Nov 2026, 0.27, paid 16 Nov | ex 12 Nov 2026, 0.27, paid 16 Nov | the same |
| AAPL's last earnings (2 Nov 2026, Sep quarter) | Reported 2.10 (Standardized 2.099), Estimate 1.989 | 2.05 against 1.98 (Nasdaq's surprise table) | a source's difference, for the owner: Nasdaq's table and tradingview.com's provider count the quarter's EPS differently; SEC EDGAR's filed figure needs the owner's contact |
| Avg. volume (30D), AAPL | 42.96 M at 15:14 UTC, 43.07 M at 15:36 | 44.87 M | **fixed**: tradingview.com counts the forming day; TradeCraft counted the 30 days before it |
| MSFT 1D, the forming day's open, 15:48 UTC | 423.40 | 422.92 (Yahoo's) | a source's difference within the day (Cboe One's first trade against Yahoo's); the finished days agree |

### 48.6 What this pass changed, what is the same, what still differs

Changed to the measured values: the bottom bar's dividends and session buttons and their menus, and the two shades (48.2); Sell and Buy under the pointer, an event's card, the flags' colours and order as a row of discs, the row "Flag/Unflag X" (48.3); the screener's amounts, the dark heatmap's colours, the line under News Flow's and the economic calendar's rows, and the economic row's figures (48.4). Changed because the number was wrong: 48.5's five fixes.

Still different, with the reason: the row menu has no icons before its labels and no Add note; the Dividends menu's title is the kit's header (small capitals) and its second lines are one line each; the event card has no icon before its title, no Earnings call, no Standardized EPS, no Payment date and no "See all" button (TradingView's art, and figures no keyless source has); the Calendars panel's content starts 20 after the panel's edge, not 36, and has a Filters button with words where tradingview.com has a mark with a count; the legend's volume, the screener's and the cards' amounts have a plain space before the letter where tradingview.com has U+202F (the details' volume has it; the legend's is in every chart's golden image, so it is a change of its own); the Session menu has no 23 or 24 hours; everything in 48.1.

## 49. Beside TradingView, signed in (2026-12-17, 10:15–10:45 UTC, tradingview.com, Basic plan, dark theme)

Chrome through Playwright's library, headless, 1280 × 800, pixel ratio 1, on the profile kept for these passes, now signed in (`is-authenticated is-not-pro`). The account's own chart page was opened with `?symbol=…&interval=1D`; everything added to it was taken off again and nothing was saved. Every request to TradingView other than GET was stopped in the browser except the screener's reads (`scanner…/scan`) and `check_language`, so `savesettings`, layout saves, alert writes and the alerts' `get_offline_fires` never reached the account. US markets were shut (AAPL in pre-market), so AAPL's last bar, 16 Dec, was finished. TradeCraft ran from `main` (bd8ed8b7) as `tradecraft-server` on port 3949 with a scratch HOME, XDG folders, TMPDIR, `TC_KEY_STORE=file` and no keys (Nasdaq, Yahoo, Binance), and was read through its API, through `internal/ta`, `internal/backtest` and the shell's `adjust` on those bars, and in its page at `/app`. **CSS** is `getBoundingClientRect` and `getComputedStyle`; **px** a screenshot's pixel; **beh** a click.

### 49.1 What could and couldn't be looked at

Looked at: the Data Window with RSI, MACD, Bollinger, EMA, SMA and VWAP on NASDAQ:AAPL and BINANCE:BTCUSDT, 1D (the Basic plan holds two indicators on a chart, Volume counted, so they went on two at a time); a built-in strategy and the Strategy Tester; Adjusted for dividends; the financials pages; the Create alert dialog with its menus and its Message and Notifications views, opened and cancelled; the Alerts panel; the Trade button's broker picker and the Paper Trading card.

Not seen, and why: an alert's row in the Alerts panel, the log's rows, an alert line on the chart and a toast. The account has no alerts, and making one would change it. The order ticket, the Positions, Orders and History panels, and order and position lines: the account isn't connected to Paper Trading, and the card's **Connect** button would open a paper account on it. A custom testing period in the Strategy Tester: "Deep Backtesting" is a paid plan's. So sections 39 and 41 keep their proposals (P) for those parts.

### 49.2 Indicator values in the Data Window (CSS)

Read in the Data Window bar by bar. TradeCraft's are `internal/ta` on its own bars, the same code its chart runs. Its page's Data Window showed the same figures for BTCUSDT on 16 Dec (px). Inputs: RSI 14 with its RSI-based MA (SMA 14), MACD 12/26/9, Bollinger 20/2, EMA 20, SMA 50 and VWAP anchored to the session. TradingView's EMA and SMA open at 9 and were set to 20 and 50.

| NASDAQ:AAPL 1D | tradingview.com | TradeCraft |
|---|---|---|
| 16 Dec: RSI, RSI-based MA | 32.41, 47.09 | 32.4088, 47.0912 |
| 16 Dec: MACD, Signal line, Histogram | −3.86, −0.7145, −3.15 | −3.8640, −0.7145, −3.1495 |
| 16 Dec: Bollinger Basis, Upper, Lower | 346.66, 364.41, 328.90 | 346.6565, 364.4147, 328.8983 |
| 16 Dec: EMA 20, SMA 50, VWAP | 343.34, 345.70, 326.09 | 343.3405, 345.7043, 326.0900 |
| 15 Dec: RSI, MA; MACD, signal, hist; BB; EMA, SMA, VWAP | 33.09, 48.91; −2.78, 0.0729, −2.85; 347.92, 363.21, 332.63; 345.11, 345.85, 329.56 | the same to the last digit shown |
| 14, 11 and 10 Dec, every value above | e.g. 10 Dec: 42.82, 52.18; 0.6454, 1.75, −1.11; 351.17, 359.79, 342.55; 349.47, 345.80, 344.69 | the same to the last digit shown |

| BINANCE:BTCUSDT 1D | tradingview.com | TradeCraft |
|---|---|---|
| 16 Dec: RSI, MA | 27.17, 25.58 | 27.1728, 25.5761 |
| 16 Dec: MACD, Signal line, Histogram | −5,027.63, −5,203.64, 176.01 | −5027.6348, −5203.6399, 176.0050 |
| 16 Dec: Basis, Upper, Lower | 50,689.87, 63,039.17, 38,340.58 | 50689.8745, 63039.1667, 38340.5823 |
| 16 Dec: EMA 20, SMA 50, VWAP | 50,510.56, 62,275.58, 43,928.34 | 50510.5627, 62275.5788, 43928.3400 |
| 15, 14, 13 and 12 Dec, every value | e.g. 12 Dec: 32.06, 25.29; −5,347.77, −5,403.09, 55.32; 53,712.49, 66,746.89, 40,678.09; 53,089.52, 65,083.91, 47,618.39 | the same to the last digit shown |

On daily bars VWAP anchored to the session is each bar's (high + low + close) / 3 on both sides. The bars under all of these agree: AAPL's 16 Dec is 326.58, 328.50, 323.20, 326.57 and 55.22 M on both.

How the Data Window writes them (CSS and px, TradingView first):

| Part | tradingview.com | TradeCraft |
|---|---|---|
| The symbol's head | "AAPL · 1D · NASDAQ"; under its rows Open … Change, then **Vol** and **Last day change** | "BTCUSDT · D · BINANCE"; no Vol or Last day change row under Change (Volume is the Vol study's) |
| A study's head | the short name and its inputs in brackets: "RSI (14, close)", "MACD (close, 12, 26, 9)", "BB (20, SMA, close, 2)", "EMA (20, close)", "SMA (50, close)", "VWAP (Session)" | the legend's words: "RSI 14 close 14", "MACD 12 26 9 close", "Bollinger Bands 20 close 2" |
| Bollinger's rows | Basis, Upper, Lower | Upper, Basis, Lower |
| MACD's rows | Histogram, MACD, Signal line | Histogram, MACD, Signal |
| SMA's row | MA | not looked at on the page |
| VWAP's rows | VWAP, Upper Band #1, Lower Band #1 (the bands on, at 1 × stdev, equal to VWAP on a daily bar) | VWAP only |
| The legend | "BB 20 SMA close 2", "RSI 14 close", "MACD close 12 26 9", "Vol" | "Bollinger Bands 20 close 2", "RSI 14 close 14", "MACD 12 26 9 close", "Vol · BTC" |
| The Indicators dialog's names | sentence case: "Relative strength index", "Moving average convergence divergence", "Exponential moving average", "Simple moving average", "Volume-weighted average price", "Bollinger Bands" | "Relative Strength Index (RSI)", "MACD", … |

### 49.3 The Strategy Tester (CSS, px, beh)

The strategy is TradingView's built-in "RSI strategy" (legend "RSI str 14 30 70"): a long entry `RsiLE` when RSI 14 crosses up through 30 and a short entry `RsiSE` when it crosses down through 70, each reversing the other, as market orders at the next bar's open. TradeCraft ran the same rules through `internal/backtest` (`entryLong` RSI `crossesAbove` 30, `entryShort` `crossesBelow` 70), with no slippage and no spread, on its 2,513 daily bars from 16 Dec 2016.

| Part | tradingview.com | TradeCraft |
|---|---|---|
| Properties' defaults | Initial capital 100,000 USD; Default order size 100 % of equity (also Quantity, USD); Pyramiding 1; Bar detalization "Default (4 ticks per bar)"; Script execution "On bar close"; Commission 0 Percent; Long and Short leverage 1x; Slippage 0 ticks; Limit order execution "Requested price"; Order execution delay "One tick" | 10,000; 100 %; fee 0.1 % a side; slippage 0.05 % a side; spread 0 |
| The settings dialog | 469.5 × 760 at 406, 20: the title, a pin ("Dock to right"), ×; tabs Inputs, Properties, Style, Visibility; Inputs here Length, Oversold, Overbought; Style: Trades on chart, Signal labels, Quantity, "INPUT VALUES", Inputs in status line; the foot Defaults, Cancel, Ok | 840 wide, tabs Inputs, Properties, Style (38) |
| History tested | the whole chart, "Dec 12, 1980 — Dec 16, 2026"; "Custom date range" opens the Deep Backtesting upgrade card | the bars the chart has: Nasdaq's ten years |
| The default run on AAPL 1D | Total PnL −99,969.95 USD (−99.97 %), Max drawdown 203,024.63 USD (99.99 %), Profitable trades 10.28 % (22/214), Profit factor 0.62, Margin calls 174; equity 30.05 | not comparable: other capital, costs and history |
| The same run with 10,000 USD, 1 share an order, 0.1 % commission | Total PnL −98.18 USD (−0.98 %); Max drawdown 155.15 USD (1.55 %); 41/73 profitable (56.16 %); Profit factor 0.635; 74 trades, the last still open | trades from 13 Jan 2017 only (history), each on the same dates at the same prices as TradingView's 54 to 74 |
| A closed long's P&L % | #73 Jan 14 → Jun 2: +18.25 %; #71 +1.25 %; #69 +3.63 %; #67 +4.79 %; #65 +3.66 %; #63 +11.50 % | +18.25, +1.25, +3.63, +4.79, +3.66, +11.50: the same |
| A closed short's P&L % | #72 −14.01 %, #70 −17.88 %, #66 −20.27 %, #62 −49.20 %, #60 −24.27 %, #56 +3.14 %, #54 −37.10 % | −13.98, −17.84, −20.23, −49.10, −24.22, +3.15, −37.05: **differs** (below) |
| The open position at the end | #74 short from 2 Jun at 307.46, status **OPEN**, −19.74 USD (−6.42 %), not in Total trades or Profitable trades; Total PnL is net profit plus the open P&L | closed at the last close as a trade "End of data", counted in Total trades, Percent profitable and the averages |
| A trade's signal names | the order ids, RsiLE and RsiSE | "Long entry" or "Short entry" for the first, then "Reverse" for every entry and exit after it |

TradeCraft's short trades differ because it charges a short's exit commission on `qty × (2 × entry − exit)` (`closePos` in `internal/backtest/backtest.go`), where TradingView charges it on what the exit trades, `qty × exit`. On #70 (short at 190.98, covered at 224.74) TradingView's commission is 0.19 + 0.22 = 0.42 a share and its P&L −34.18; TradeCraft's is 0.19 + 0.16 and −34.11. So the exit's commission differs by 0.1 % of twice the price move: TradeCraft charges less than TradingView on a short that loses and more on one that gains. TradingView's P&L % is the P&L over the entry's value with its commission: −34.18 / 191.17 = −17.88 %.

**The history before Nasdaq's ten years, after the fix** (2026-12-17, 10:50–11:05 UTC; tradingview.com on the same profile, Basic plan, where NASDAQ:AAPL opens as BATS:AAPL; the bars read from the chart's own series after scrolling it back until no more came; TradeCraft from this branch through `tradecraft-cli` with a scratch data folder, Nasdaq and Yahoo live). A daily chart asked for more bars than Nasdaq's ten years have now takes Yahoo's days before 19 Dec 2016 (`internal/providers/nasdaq_older.go`):

| AAPL 1D | tradingview.com | TradeCraft |
|---|---|---|
| Bars, first and last | 11,590, 12 Dec 1980 to 16 Dec 2026 | 11,596, 12 Dec 1980 to 16 Dec 2026 |
| Days before 19 Dec 2016 | 9,078 | 9,084 (Yahoo's): TradeCraft has 10 Aug 1981, 23 Sep 1983, 17 and 27 Jan, 14 Feb and 12 Dec 1989 and 19 Oct 1990, which TradingView hasn't; TradingView has 27 Sep 1985 (Hurricane Gloria, NYSE shut), which Yahoo hasn't |
| 12 Dec 1980, O H L C V | 0.128348 four times, 469,034,068 | 0.128348, 0.128906, 0.128348, 0.128348, 469,033,600 |
| 19 Oct 1987 | 0.430803, 0.430803, 0.316964, 0.325893, 476,258,188 | 0.430804, 0.430804, 0.316964, 0.325893, 476,000,000 |
| 2 Jan 1990 | 0.314732, 0.334821, 0.3125, 0.332589, 183,198,580 | 0.314732, 0.334821, 0.3125, 0.332589, 183,198,400 |
| 3 Jan 2000 | 0.936383, 1.004463, 0.907923, 0.999441, 535,819,956 | 0.936384, 1.004464, 0.907924, 0.999442, 535,796,800 |
| 29 Sep 2008 | 4.272139, 4.274281, 3.592496, 3.759282, 2,622,057,468 | 4.272143, 4.274286, 3.5925, 3.759286, 2,622,057,200 |
| 16 Dec 2016, the last of Yahoo's days | 29.1175, 29.125, 28.91125, 28.9925, 177,404,536 | 29.1175, 29.125, 28.9125, 28.9925, 177,404,400 |
| 19 Dec 2016, the first of Nasdaq's | 28.95, 29.345, 28.9375, 29.16, 111,117,692 | 28.95, 29.345, 28.9375, 29.16, 111,027,040 (Nasdaq's volume, as before) |
| Closes more than 0.5 % apart, of the 9,078 days both have | | 9, all from 1987 to 1997 at prices under 0.41, where TradingView has six decimals: 6 Feb 1987 0.236607 against 0.241071 |
| The RSI strategy above, 1 % of equity an order, 0.1 % commission | 74 trades, 41 of the 73 closed profitable | 74 trades from 13 Mar 1981, 41 profitable (the 74th, closed as "End of data", is the open one) |

Yahoo's days and Nasdaq's are both split-adjusted and not adjusted for dividends: the five days from 19 Dec 2016 are the same opens, highs, lows and closes at both, which TradeCraft checks at each join. ADJ adjusts the older days like the newer ones. In the window and the page a daily, weekly or monthly chart asks for them when it is scrolled back to its first bar and when it has a strategy, which then runs on the whole history as TradingView's does. When they don't load or don't join, the Strategy Tester's note under the figures says "Older history didn't load, so this ran on less of it" (ours) and the range in its head shows where it started.

The report's layout (CSS, px):

| Part | tradingview.com | TradeCraft |
|---|---|---|
| Its head | a two-icon switch (report / list of trades), the testing period "Dec 12, 1980 — Dec 16, 2026" ▾, the capital "10 K USD" ▾, "Default detalization" ▾, the settings' button and an Add alert button; no tabs | the strategy's menu, a gear, the range, Buy & hold, Export, Check with PTQ; tabs Metrics, Performance analysis, Trades analysis, List of trades, Quant checks (38) |
| The chart | Equity, Cumulative PnL and Drawdown as pills (14px/18px 500), "$" and "%", a full-screen button; the legend's rows "Equity 9,901.19" and "Margin calls" 13px/18px #b8b8b8; trade-count discs under the curve | the equity as an area with buy & hold as a grey line |
| The cards | 200 × 90 with 12 between, radius 8: **Total PnL** "−98.18 USD −0.98 %", **Max drawdown** "155.15 USD 1.55 %", **Profitable trades** "56.16 % 41/73", **Profit factor** "0.635", and a › for more; the name 14px/18px #b8b8b8, the figure 16px/24px 500, a loss #f7525f | tiles 148 × 62: Net profit, Max drawdown, Total trades, Percent profitable, Profit factor, Sharpe ratio, Sortino ratio, Buy & hold return, CAGR, Avg trade, Time in market |
| All metrics | a table All, Long, Short: Total PnL, Net profit, Max drawdown, Win rate, Profit factor, Total trades, Commission, Annualized return (CAGR), Average holding time ("226D 6h"), Average win, Average loss; "Add metric" | the Performance analysis tab's table |
| Below it, on one page | Performance analysis (Breakdown, Periodical, Benchmarking, Margin usage, Growth and decline, More: Gross profit, Gross loss, Profit factor, Commission load, Profits and losses by signals and by side); Trades analysis (Distribution, Streaks, Time patterns, Excursions, More: Expectancy, Outliers PnL, Largest profit and loss, Returns distribution All/Long/Short, Win rate with Winning, Losing and Breakevens, Avg profit, Avg loss) | separate tabs |
| The list of trades | columns Trade number (with ↗ for a long and ↘ for a short), Status (a WIN, LOSS or OPEN badge), Entry date, Exit date ("Jun 2" for this year, "Aug 12, 2025" before), Size (the quantity over the entry's value, "1 / 307.46 USD"), Total PnL, Total PnL, % and a column picker; rows 62 high; newest first; a row's › opens its orders: Side, Date, Signal, Quantity | Trade #, Type, Date and time, Signal, Price, Qty, Net P&L, Bars; two lines of 28 for each trade |

### 49.4 Adjusted for dividends and the financials (CSS)

ADJ on: the bottom bar's TRD opens the Dividends menu, and "Adjusted for dividends" turns it to ADJ for a signed-in account (a visitor gets the upgrade card, 48.1). TradeCraft's figures are the shell's `adjust` on its bars and `/api/chart-dividends`.

| AAPL 1D, ADJ on | tradingview.com | TradeCraft |
|---|---|---|
| 16 Dec 2026 | 326.58, 328.50, 323.20, 326.57 | the same (no dividend after it) |
| 12 Nov 2026, the last ex-date | 357.81, 359.37, 354.41, 354.88 | 357.8100, 359.3684, 354.4100, 354.8800 |
| 11 Nov 2026 | 349.28, 355.64, 349.06, 355.36 | 349.2796, 355.6398, 349.0598, 355.3600 |
| 10 and 7 Aug 2026 | 306.60, 308.03, 304.38, 308.03; 310.95, 314.30, 310.24, 312.82 | 306.5970, 308.0260, 304.3787, 308.0260; 310.9454, 314.2999, 310.2365, 312.8223 |
| 2 Jan 2024 | 184.76, 186.03, 181.53, 183.26 | 184.7554, 186.0289, 181.5322, 183.2648 |
| 28 and 31 Aug 2020 | 122.03, 122.45, 120.64, 120.86; 123.55, 126.86, 122.02, 124.96 | 122.0308, 122.4472, 120.6411, 120.8638; 123.5487, 126.8607, 122.0187, 124.9626 |
| 16 Dec 2016 | 26.75, 26.76, 26.56, 26.64 | 26.7514, 26.7583, 26.5619, 26.6366 |

The financials (`/symbols/NASDAQ-AAPL/financials-…/?statements-period=FY`; TradeCraft's `/api/financials/v2?period=annual`, Nasdaq's):

| AAPL, fiscal years to Sep 2026, 2025, 2024, 2023 | tradingview.com | TradeCraft |
|---|---|---|
| Total revenue | 478.83 B, 416.16 B, 391.04 B, 383.29 B | 478,834, 416,161, 391,035, 383,285 M |
| Cost of goods sold, Gross profit, Operating income | −245.23 B, 233.60 B, 158.06 B (2026) | 245,232, 233,602, 158,063 M |
| Non-operating income, Pretax income, Taxes, Net income | 1.17 B, 159.24 B, −27.06 B, 132.18 B (2026); net income 112.01 B, 93.74 B, 97.00 B before | the same ("Add'l income/expense items", "Earnings Before Tax", "Income Tax", "Net Income") |
| EBIT | 158.06 B (operating income) | "Earnings Before Interest and Tax" 159,237 M: Nasdaq's figure, which is pretax income |
| EPS, shares, EBITDA | basic EPS 9.01, diluted 8.98 (TTM 8.97); diluted shares 14.72 B; EBITDA 171.49 B | no rows |
| Total assets, liabilities, equity | 404.55 B, 292.45 B, 112.09 B (2026), and the years before | the same |
| Cash from operating, investing, financing | 145.10 B, −17.28 B, −127.45 B (2026), and the years before | the same |
| Free cash flow, Total debt, Net debt | 136.06 B; 85.76 B; 29.04 B | no rows (capex −9,041 M is there) |
| Layout | years oldest to newest from left to right with TTM last, 96 apart; 2007 to 2021 behind "Locked" on Basic; rows 56 high with the change in % under the figure (13px, #089981 up); names and figures 14px/18px #b8b8b8; amounts "478.83 B" | newest first, four years, rows of 32 (45) |

### 49.5 Alerts (CSS, px, beh)

| Part | tradingview.com | TradeCraft |
|---|---|---|
| The header's Alert | opens a popover 328 wide under the button: "AI alerts" with a BETA tag, "Create manually ›", three suggestions ("RSI crosses 30", "Price crosses SMA", "Price drops 3% in a day") and a field "Alert me when…"; "Create manually" opens the dialog | opens the dialog |
| The dialog | 480 wide at 400 (content from 420 to 860, 20 in), 472 high for a price alert, no scrim; the title "Create alert on" 20px/28px 600 with the symbol's logo, "AAPL" 16px/24px 600 and a ▾; a button for watchlist alerts and ×; no tabs | 460 wide; tabs Settings and Notifications |
| Its rows | the names in a column of 132, 14px; Condition: the left side (Price, Vol, the chart's studies), the operator with its icon, then "Value" and a number field, each 34 high with 8 between; "+ Add condition" (#5b9cf6) with a help mark; a line; then rows of 30: Trigger "Once only ▾", Expiration "January 16, 2027 at 16:07 ▾", Message "AAPL Crossing 326.57 ›", Notifications "App, Toasts ›" | label column 112; rows Condition, Trigger, Expiration, Alert name, Message |
| What it starts with | the last price (326.57), Crossing, Once only, an expiry 30 days on at the current minute | Crossing, the price, Only Once, Open-ended alert |
| The operators | Crossing, Crossing Up, Crossing Down, then "Show more": Greater Than, Less Than, Entering Channel, Exiting Channel, Inside Channel, Outside Channel, Moving Up, Moving Down, Moving Up %, Moving Down % | the same order, all shown |
| Trigger | "Once only" (Triggers once when condition is met) and "Every time" (Triggers once per minute while condition remains met), each with that second line | "Only Once", "Every Time" for a price; Once Per Bar and Once Per Bar Close for an interval's alert |
| Expiration | Open-ended ("Won't expire"), End of trading session, End of next trading session, 1 week, 1 month, Custom date, each with its date at the right | Open-ended alert, On a date |
| Message | a view of its own, "Edit message" with ‹: Alert name (a field), Message (a box 200 high), "Add placeholder", Cancel and Apply | Alert name and Message rows in Settings |
| Notifications | a view of its own: Notify in app, Show toast notification, Send email, Webhook URL, Play sound, Send plain text, each a checkbox with a grey line under it; Notification schedule "24/7"; app and toast on at first | Notify in app, Show toast notification, Play sound, Webhook URL, Send plain text; no email, no schedule |
| The Alerts panel, empty | Alerts and Log as a segmented control; +, search, sort, ⋯; a picture, "Alerts notify you instantly when your conditions are met. Create one to get started." 16px/24px #b8b8b8 centred in 260, and a white button "Create alert" | "Alerts tell you the moment a price, an indicator or a drawing does what you are waiting for." |

### 49.6 Paper trading (CSS, px)

| Part | tradingview.com | TradeCraft |
|---|---|---|
| The Trade button | a dialog 996 wide: "Practice risk-free" with two cards (Paper Trading, "Brokerage simulator by TradingView"; Replay Trading, "Simulator on historical data"), then "Trade with your broker" with a search and cards of brokers with their ratings, "Show all brokers", "Need a broker?" | opens the Trading panel on Paper Trading (41) |
| Paper Trading's card | a dialog 480 wide: the logo, "Paper Trading", a white Connect button 48 high, two paragraphs, "Cannot connect to broker? Let us know." | none |

The rest of paper trading wasn't seen (49.1).

### 49.7 What differs, the money first

1. **A short trade's commission** (49.3, fixed in 49.12): TradeCraft's backtest charges the exit's commission on `qty × (2 × entry − exit)` and TradingView on `qty × exit`. Each short's P&L is off by 0.1 % of twice the move; on #62 it is −49.10 % against −49.20 %. Paper trading's engine wasn't compared.
2. **A position still open at the end** (49.3, fixed in 49.12): TradeCraft closes it as a trade at the last close, which counts in Total trades, Percent profitable, the averages and the trade list. TradingView keeps it OPEN, leaves it out of those, and adds its open P&L to Total PnL only.
3. **The history a strategy runs on** (49.3): on AAPL 1D TradingView tests from 1980 and TradeCraft from Dec 2016, Nasdaq's ten years. The same strategy reads −0.98 % with 73 closed trades there and starts with a 2017 trade here. Every trade both have is the same. Fixed since: a daily chart with a strategy, or scrolled back to its first bar, has Yahoo's days before Nasdaq's ten years, from 12 Dec 1980 for AAPL, and the same strategy makes the same 74 trades (49.3, "The history before Nasdaq's ten years").
4. **The tester's defaults** (49.3, fixed in 49.12): 100,000 USD, no commission and no slippage there; 10,000, 0.1 % and 0.05 % here. A strategy left on its defaults shows other money on each side.
5. **EBIT** (49.4): TradeCraft's "Earnings Before Interest and Tax" is Nasdaq's 159.24 B, which is pretax income; TradingView's EBIT is 158.06 B, operating income. EPS, EBITDA, free cash flow and debt aren't there.
6. **Signals in the trade list** (49.3, fixed in 49.12): "Reverse" where TradingView names the order (RsiLE, RsiSE).
7. **The alert dialog's starting expiry and names** (49.5): Open-ended where TradingView starts 30 days on; "Only Once" and "Every Time" where it has "Once only" and "Every time" with a line each; two expiry choices where it has six; no email or schedule among the notifications, and Play sound before Webhook URL. *Changed since: the dialog has TradingView's layout, start, names, six expiry choices and order (49.11); email and the schedule stay out.*
8. **The Data Window's words and order** (49.2): the study heads, Bollinger's Upper first, "Signal" for "Signal line", no Vol and Last day change rows, "D" for "1D"; the legends and the Indicators dialog's names. *Changed since: all of these are TradingView's now (49.9, 49.10); VWAP has no band rows.*
9. **The Strategy Tester's layout** (49.3): tabs where TradingView has one page with four cards and All metrics; other card sizes, metric names (Total PnL, Win rate, Average holding time) and list columns (Status, Size, the open trade). *Changed since: the overview and the list were read again and the desktop has their lengths, names and order (49.13); the analyses the engine doesn't compute are left out.*
10. **The financials' layout** (49.4): years newest first in rows of 32, where TradingView has oldest first with TTM, rows of 56 and the year's change under each figure.
11. Seen in passing: the details pane's key stats for BTCUSDT write Market cap "915458629452", Fully diluted value and 24h volume as whole numbers, where amounts elsewhere are "11.49 K".

The same on both sides: every indicator value read (49.2), every bar adjusted for dividends (49.4), the income statement's, balance sheet's and cash flow's figures where both have the row (49.4), the alert operators' order (49.5), and every trade's dates and prices in 49.3.

### 49.8 The financials' table and the lines worked out (2026-12-17, 10:50–11:05 UTC, the same account, CSS)

Read on `/symbols/NASDAQ-AAPL/financials-income-statement/`, `…-balance-sheet/` and `…-cash-flow/` with `?statements-period=FY` and `FQ`, at 1280 × 800, beside TradeCraft's `/api/financials/v2` on Nasdaq's figures (no keys, no SEC contact) after the change.

| Part | tradingview.com |
|---|---|
| The table | from x 12, 910 wide; the names' column 370 (the names 20 in, at 32), then the periods' columns, 80 wide and 96 apart, the last 20 from the table's right; the oldest period at the left, scrolled to show the newest |
| The head | 48 high over a line of 1 (#222222); "Metrics" 14px #8c8c8c over "Currency: USD" 14px #b8b8b8; each period right-aligned in its column: the year "2026" 14px/18px over its end "Sep 2026" 12px/16px, both #8c8c8c; a quarter "Q4 '26" over "Sep 2026"; "TTM" alone |
| A main line | 56 high: the name 14px/18px #b8b8b8 and each figure 14px/18px #b8b8b8 right-aligned, both 9 from the row's top; under the figure its change 13px/18px from 27, #089981 up and #f23645 down ("+15.06%", "−2.80%"); no change under TTM |
| Another line | 40 high, the name and the figures 9 from the top, no change |
| The line under a row | 1px #222222 (#131313 under a row drawn on the chart above, which is filled #132042) |
| A figure | two decimals always, a narrow space before the letter: "394.33 B", "97.00 B", "−565.00 M", "6.11", "0.00"; "—" for none |
| The change | (now − then) / \|then\|: 15.20 B after 2.94 B is "+417.72%", −17.28 B after 15.20 B "−213.72%"; in the quarterly view from the same quarter a year before (Q4 '26 114.48 B on Q4 '25 102.47 B: "+11.72%") |
| TTM | last, for the income statement and the cash flow; none on the balance sheet |
| Main lines | income: Total revenue, Gross profit, Operating income, Pretax income, Net income, Basic EPS, Diluted EPS, EBITDA, EBIT; balance sheet: Total assets, Total liabilities, Total equity; cash flow: from operating, investing and financing activities, Free cash flow |

TradingView's AAPL figures for the lines TradeCraft lacked, and where they come from:

| Line | tradingview.com, FY2026 (FY2025) | TradeCraft now (Nasdaq's lines) |
|---|---|---|
| EBIT | 158.06 B (133.05 B), operating income; Q4 '26 35.63 B | 158.06 B (133.05 B): Nasdaq's "Earnings Before Interest and Tax" (159.24 B, its pretax income) takes operating income's figures |
| EBITDA | 171.49 B (144.75 B); Q4 '26 39.08 B, Q3 39.02 B, Q2 39.32 B | operating income + Depreciation (13.42 B): 171.49 B (144.75 B); 39.08 B, 39.02 B, 39.32 B |
| Free cash flow | 136.06 B (98.77 B), 108.81 B for 2024 | Net Cash Flow-Operating 145.10 B less Capital Expenditures 9.04 B: 136.06 B (98.77 B), 108.81 B |
| TTM | revenue 478.83 B, EBITDA 171.49 B, free cash flow 136.06 B | the four quarters' sums: the same |
| Basic and diluted EPS | 9.01 and 8.98 (7.49 and 7.46); diluted TTM 8.97 | not in Nasdaq's statements: left out. From SEC EDGAR (with a contact) `EarningsPerShareBasic` and `EarningsPerShareDiluted`, FMP's `eps` and `epsDiluted` |
| Total debt | 85.76 B (112.38 B) | left out: Nasdaq's short-term debt 11.90 B and long-term debt 68.21 B make 80.11 B; TradingView's has the leases besides |
| Net debt | 29.04 B (57.68 B): total debt less cash and short-term investments (36.31 B + 20.42 B) | left out, as total debt is |

TradeCraft's details pane writes a coin's market cap, fully diluted value, volume and supplies, and a stock's market cap, as amounts ("915.96 B", "20.12 M", "4.75 T"), and the coin's distance from its all-time high as "−63.90%".

### 49.9 The Indicators dialog's names (CSS, 2026-12-17, 10:45–10:55 UTC)

The Technicals list, read row by row (`data-title`) while it was scrolled to its end: 127 names, in sentence case. Those TradeCraft has an indicator for, with the name it lists it by now (`internal/desktop/indicators/tvnames.go`): Accumulation/distribution, Arnaud Legoux moving average, Aroon, Average directional index, Average true range, Awesome oscillator, Balance of power, BBTrend, Bollinger Bands, Bollinger Bands %b, Bollinger BandWidth, Bull bear power, Chaikin money flow, Chaikin oscillator, Chande Kroll stop, Chande momentum oscillator, Chop zone, Choppiness index, Commodity channel index, Connors RSI, Coppock curve, Detrended price oscillator, Directional movement index, Donchian channels, Double exponential moving average, Ease of movement, Elder's force index, Envelope, Exponential moving average, Fisher transform, Historical volatility, Hull moving average, Ichimoku cloud, Keltner channels, Klinger oscillator, Know sure thing, Least squares moving average, Mass index, McGinley dynamic, Momentum, Money flow index, Moving average convergence divergence, Moving average crossover, Moving average ribbon, Net volume, On-balance volume, Parabolic SAR, Pivot points high low, Pivot points standard, Price oscillator, Price-volume trend, Rank correlation index, Rate of change, Relative strength index, Relative vigor index, Relative volatility index, Simple moving average, Smoothed moving average, Stochastic, Stochastic RSI, Supertrend, Time-weighted average price, Trend strength index, Triple exponential moving average, TRIX, True strength index, Ultimate oscillator, Volatility stop, Volume, Volume-weighted average price, Volume-weighted moving average, Vortex indicator, Weighted moving average, Williams alligator, Williams fractal, Williams percent range, Zigzag.

TradingView lists "SMI ergodic indicator" and "SMI ergodic oscillator" apart; TradeCraft's one indicator is "SMI ergodic indicator/oscillator". Its own that TradingView's list has no row for keep their names in the same case (P): Anchored VWAP, Guppy multiple moving average, Standard deviation, RSI candle colours, Previous day high/low, Volume oscillator, Candlestick patterns, the Markov regime and the three volume profiles.

### 49.10 The Data Window's lengths (CSS, NASDAQ:AAPL 1D with Vol, the panel at 934–1234 × 42–800)

| Part | Measure |
|---|---|
| The date's row | "Date" at 950, 106 (16 in), 14px/18px #b8b8b8; its value "Wed 16 Dec '26" ends at 1218 (16 before the edge) |
| A line between two parts | 1 px, #222222, from edge to edge (934–1234): at 140 under the date, 16 under its text; at 381 under "Last day change", 14 under its text |
| A source's head | an icon in a box of 28 at 950, 10.5 under the line; the title at 986 (52 in), 17 under the line, 14px/18px 600 #b8b8b8; Hide data 22 × 22 at 1196 with an icon of 18 in #808080 |
| The values | the first 53 under the line (193 under the line at 140), then 26 apart: Open 193, High 219, Low 245, Close 271, Change 297, Vol 323, Last day change 349; names 14px/18px #b8b8b8 at 950, values right-aligned at 1218 |
| Their colours | Open to Vol #f23645 on a falling bar; Last day change in its sign's colour; the Vol study's Volume #ef5350 |
| How they are written | "55.22 M" with a narrow no-break space (U+202F) before the unit; "−1.11 (−0.34%)" with U+2212 |

TradeCraft's window has these lengths now, and no Hide data button. Its volumes are written with an ordinary space, as on its chart.

### 49.11 The Create alert dialog's lengths (CSS, px; the dialog at 400, 164, opened from "Create manually" and cancelled)

| Part | Measure |
|---|---|
| The card | 480 × 473 at 400, 164: `rgba(19, 19, 19, 0.85)` over the chart, radius 20, shadow `0 0 0 1px rgba(140,140,140,.1) inset, 0 0 2px #000, 0 3px 9px #000`. It keeps its top when a view makes it higher, and moves up when it would pass the window's bottom |
| The head | 70 high. "Create alert on" 20px/28px 600 #b8b8b8 at 420, 187; the symbol's button 110 × 34 at 560, 183 (radius 8) with a logo, "AAPL" 16px/24px 600 at 598, 188 and a chevron of 18; the watchlist-alert button 34 × 34 at 782, 183; Close 34 × 34 at 826, 183 with an icon of 18 |
| The names | "Condition" 14px/18px #8c8c8c at 420, in a column of 132 |
| The condition's controls | from 552, 308 wide, 34 high, 8 between: the left side at 250, the operator at 292 (an icon of 28, then its name at 590), then "Value" 150 wide and the number 150 wide at 334, 8 between them. Lines 1 px #303030, radius 8; the text 14px/18px #b8b8b8 9 in; the chevron 18, #8c8c8c, 22 from the right |
| Add condition | at 552, 384: a plus of 18 and "Add condition" 14px/18px at 574, both #5b9cf6; a help mark of 18 in #555555 after it |
| The line | 440 × 1 at 420, 418, #222222 |
| The rows under it | names at 420 and texts at 552, 14px/18px, at 441, 471, 501 and 531 (30 apart): Trigger "Once only", Expiration "January 16, 2027 at 16:16", each with a chevron down of 18 two after the text; Message "AAPL Crossing 326.57" and Notifications "App, Toasts", each with a chevron right. The body ends at 571, 22 under the last text |
| The foot | 66 high: Cancel 73.89 × 34 at 701.86, 587 (line #303030, text #ffffff 16px/24px) and Create 72.25 × 34 at 787.75 (#f2f2f2, text #000000), 12 between, radius 8 |
| The Trigger menu | a card of 283 at 544, 463 (4 under the text), radius 10, #131313; rows 271 wide with 2 between them, an icon of 28, the name 14px/18px at 586 and under it a line 12px/16px #8c8c8c: 48 high with one line of it, 64 with two. The chosen row is #f2f2f2 with black text |
| The Expiration menu | a card of 312.6 × 214 at 544, 493, radius 10, #131313, 6 of padding; rows 32 high with 2 between, the name 14px/18px 8 in and its date 12px/16px #8c8c8c at the right ("Won't expire", "Dec 18, 02:30", "Dec 24, 16:16", "Jan 17, 16:16"); Custom date has a calendar icon there and is the chosen row for the starting expiry. On Basic, Open-ended opens an upgrade card and the calendar's days past 30 days on are greyed ("Maximum expiration time is 30 days") |
| Custom date | a card over the dialog, 263 of content: Back 34 × 34 and "Set custom date" 16px/28px 600 at 594; a date field ("YYYY-MM-DD") and a time field, each 125.5 × 34, at 66 under the card's top; the Go to dialog's calendar (9.2) at 112; a button 263 × 40 at 430, #f2f2f2, "Set 2027-01-16" 16px/24px 500 |
| Edit message | the card 506 high. Back 34 × 34 at 420, 182; "Edit message" 20px/28px 600 at 470, 185. "Alert name" at 420, 250, its field 440 × 34 at 276; "Message" at 326, its box 440 × 200 at 352 (text 8 in and 5 down, 14px/18px); "Add placeholder" 129.5 × 28 at 420, 560 (line #303030, radius 8, 14px/18px); Cancel and Apply |
| Notifications | checkboxes of 18 at 420 with the name at 446, 14px/18px #b8b8b8, and a line about each 13px/18px #8c8c8c 8 under it; 68 from one to the next (86 for one whose line wraps): Notify in app 207, Show toast notification 275, Send email 343, Webhook URL 429, Play sound 497, Send plain text 565 with the dialog at 113. A ticked one's control is 8 under its line and 24 above the next: Play sound has two selects of 150 × 34, 8 apart ("Thin", "Once"). Then a line at 625 and "Notification schedule" with a select of 240 ("24/7"). On Basic, Webhook URL opens an upgrade card |
| What the rows say | Notifications: "App, Toasts", and "App, Toasts, Sound" with the sound ticked. Message with a name: "zz name. AAPL Crossing 326.57". Expiration after a pick: its date, "December 24, 2026 at 16:21" for 1 week; "1 month" is a calendar month on (January 17), the starting expiry 30 days (January 16). End of trading session on AAPL before the open: "December 18, 2026 at 02:30" in UTC+5:30, 16:00 in New York |

Read again at 12:50 UTC with Bollinger Bands on the chart: the left side "BB (20, SMA, close, 2)" has a second select beside it for the plot, which starts on **Basis**; the right side starts on Value with the basis' value (346.66); a row "Interval" with "Same as chart" and "1 day" at its right is between the condition and Add condition; the message reads "Bollinger Bands (20, SMA, close, 2) Crossing 346.66 on AAPL, 1D". TradeCraft's alert from Bollinger Bands starts on Basis too; its right side is the price, its plots are entries of the one list, and its Interval row is under Trigger.

TradeCraft's dialog has these lengths and colours now. Still different: no logo or symbol menu in the head and no watchlist-alert button; no icons before the operators and the triggers; no help marks; the two menus are the kit's, whose rows touch where these are 2 apart (so the Expiration menu is 204 high, not 214) and whose Trigger rows have no icon column; an alert that goes by an interval has its row "Interval" under Trigger, where TradingView's is in the condition; the foot's Cancel has the kit's outlined button, whose line is white where this dialog's is #303030; the card's fill is #101010, which is what 85 % of #131313 gives over a black chart, without the blur of what is behind it; a sound has its seconds where TradingView has how often it plays; no Send email and no schedule, which the engine has nothing to send or keep with; Open-ended and the webhook are there for everyone. The lines under the triggers and the notifications are TradeCraft's own words. Whether the back arrow keeps what a view changed wasn't read; TradeCraft's puts it back, as Cancel.

### 49.12 The Strategy Tester's money again, after the fix (2026-12-17, 10:55–11:05 UTC, tradingview.com, Basic plan)

Items 1, 2, 4 and 6 of 49.7 fixed in `internal/backtest` (and the browser version's copy, `web/lib/backtest.js`), then the same comparison run again. TradingView: the built-in "RSI strategy" on NASDAQ:AAPL 1D, its Properties set to 10,000 USD, Quantity 1, Commission 0.1 Percent, the rest left; read in its report and its list of trades (CSS). TradeCraft: `internal/backtest` on the 5,000 daily bars its sources gave for AAPL (2 Feb 2007 to 16 Dec 2026), the same rules with `entryLongName` RsiLE and `entryShortName` RsiSE, 0.1 % commission, no slippage, an order size of 1 % of equity so that the account never runs dry (a trade's P&L per share and in per cent don't depend on its size). Nothing was saved on the account: every request to TradingView other than GET was stopped.

| Part | tradingview.com | TradeCraft |
|---|---|---|
| Properties' defaults (seen again) | Initial capital 100,000 USD, 100 % of equity, Pyramiding 1, Commission 0 Percent, Slippage 0 ticks | the same: 100,000, 100 %, no commission, no slippage; one position at a time |
| The open trade | #74 short from Jun 2 at 307.46, **OPEN**, exit date "—", −19.74 USD, −6.42 % | the report's `openTrade`: short from 2 Jun 2026 at 307.46, valued at the last close 326.57: −19.744 a share, −6.415 % |
| Counts | Total trades 73, Profitable trades 56.16 % (41/73) | the open trade is in none of them |
| Total PnL and Net profit | Total PnL −98.18 USD (−0.98 %); All metrics: Net profit −0.79 %, Total PnL −0.98 %: the open P&L is in Total PnL and not in Net profit | `stats.netProfit` of the closed trades, `stats.openPnl`, and `stats.totalPnl` = net profit + open P&L |
| Signals | By signals: RsiLE +114.15 USD, RsiSE −212.65 USD | an entry's signal is its name; a reversal's exit is named after the entry that reversed it: a long's exit RsiSE, a short's RsiLE |

The list of trades, P&L a share and in per cent (TradingView's numbers; TradeCraft's trade is on the same dates at the same prices):

| # | Side | Entry → exit | tradingview.com | TradeCraft |
|---|---|---|---|---|
| 74 | short | Jun 2, 2026 → open | −19.74, −6.42 % | −19.74, −6.42 % |
| 73 | long | Jan 14 → Jun 2, 2026 | +47.40, +18.25 % | +47.40, +18.25 % |
| 72 | short | Aug 12, 2025 → Jan 14, 2026 | −31.97, −14.01 % | −31.97, −14.01 % |
| 71 | long | Jan 23 → Aug 12, 2025 | +2.82, +1.25 % | +2.82, +1.25 % |
| 70 | short | May 23, 2024 → Jan 23, 2025 | −34.18, −17.88 % | −34.18, −17.88 % |
| 69 | long | Jan 9 → May 23, 2024 | +6.69, +3.63 % | +6.69, +3.63 % |
| 68 | short | Nov 27, 2023 → Jan 9, 2024 | +5.63, +2.96 % | +5.63, +2.96 % |
| 67 | long | Aug 9 → Nov 27, 2023 | +8.68, +4.79 % | +8.68, +4.79 % |
| 66 | short | Feb 7 → Aug 9, 2023 | −30.56, −20.27 % | −30.56, −20.27 % |
| 65 | long | Oct 4, 2022 → Feb 7, 2023 | +5.31, +3.66 % | +5.31, +3.66 % |
| 64 | short | Jul 20, 2021 → Oct 4, 2022 | −1.86, −1.29 % | −1.86, −1.29 % |
| 63 | long | Mar 2 → Jul 20, 2021 | +14.78, +11.50 % | +14.78, +11.50 % |
| 62 | short | Jun 12, 2020 → Mar 2, 2021 | −42.44, −49.20 % | −42.44, −49.20 % |
| 61 | long | Mar 3 → Jun 12, 2020 | +10.10, +13.29 % | +10.10, +13.29 % |
| 60 | short | Oct 30, 2019 → Mar 3, 2020 | −14.87, −24.27 % | −14.86, −24.27 % |
| 59 | long | Jun 5 → Oct 30, 2019 | +15.01, +32.55 % | +15.01, +32.55 % |
| 58 | short | Mar 26 → Jun 5, 2019 | +1.76, +3.66 % | +1.75, +3.65 % |
| 57 | long | Nov 29, 2018 → Mar 26, 2019 | +2.16, +4.72 % | +2.16, +4.72 % |
| 56 | short | May 14 → Nov 29, 2018 | +1.49, +3.14 % | +1.49, +3.16 % |
| 55 | long | Feb 7 → May 14, 2018 | +6.39, +15.66 % | +6.39, +15.66 % |
| 54 | short | Jan 13, 2017 → Feb 7, 2018 | −11.06, −37.10 % | −11.07, −37.12 % |

Every trade from the 2020 split on agrees to the cent, shorts and the open one included. The four before it that differ do so by their prices, not by the money: TradingView's bars before the 4-for-1 split of Aug 2020 are rounded to the cent after the split (#56 enters at 47.25 and covers at 45.67), where TradeCraft's keep the quarter of the price as it was (47.2525 and 45.665). On TradingView's prices TradeCraft's arithmetic gives its figures: #56 (47.25 − 45.67) − 0.04725 − 0.04567 = 1.4871, 3.14 % of 47.29725.

Paper trading (`internal/paper`, and `web/js/panels.js` in the browser version) was read for the same mistake and hasn't it: each fill pays its commission on its own quantity × price, a short's cover included.

Still open from 49.7: the report's layout (item 9), which is a later change. The history (item 3) was fixed beside this one, after the rerun: TradeCraft's sources gave 2007 on for it.

### 49.13 The Strategy Tester's overview and list of trades (2026-12-19, 12:05–12:45 UTC, tradingview.com, Basic plan, dark theme)

Item 9 of 49.7. The same Chrome profile as 49, headless at 1440 × 900 and, for the long page, up to 1440 × 3600; every request to TradingView other than GET was stopped and nothing was saved. The chart was NASDAQ:AAPL 1D with the built-in "RSI strategy", first on its defaults (100,000 USD, 100 % of equity: 214 trades and 174 margin calls), then with Quantity 1 (73 closed trades and an open short), then with an order size of 0 for the empty state. The panel was maximized: it is at 56–1090 × 38–, 1,034 wide. **CSS** is `getBoundingClientRect` and `getComputedStyle`; **px** a screenshot's pixel. Lengths are from the panel's left edge and, down the page, from the top of the part named. The light theme wasn't read.

TradingView's tester has no tabs. Its toolbar has a switch of two icons between the overview and the list of trades; the strategy's name is in the panel's own tab ("RSI str" with a menu).

**The toolbar** (CSS)

| Part | tradingview.com |
|---|---|
| The row | 52 high under the panel's top line; its controls' middle 25 from its top; the page scrolls under it |
| The switch | at 20: a track 65 × 34, #222222, corners 8, 3 inside and 3 between; two tabs 28 × 28, corners 5, an icon of 18 each; the picked one #000000 with a white icon, the other's icon #b8b8b8 |
| The range | 6 after it: 38 high, corners 10, an icon in a box of 28 at 10, "Dec 12, 1980 — Dec 18, 2026" 14/18 #b8b8b8 at 42, a chevron of 18 4 after it, 10 at the right. It opens a menu; "Custom date range" is an upgrade (49.3) |
| The capital | 4 after it, the same: an icon, "100 K" 14/18 and "USD" 11/14, a chevron. It opens the Properties |
| Detalization | 4 after it: "Default detalization" |
| The line and the buttons | 6, a line 1 × 28 #303030, 6, then two buttons 38 × 38 with corners of 10 and icons in boxes of 28: the settings, and an alert on the strategy |

**The overview** (CSS; the page has 20 at its sides and 14 above its first card)

| Part | tradingview.com |
|---|---|
| A card, everywhere on the page | a line of 1 in #222222, corners 12, no fill |
| The chart's card | 994 × 557. At 19, 13: a switch Equity, Cumulative PnL, Drawdown; at the right "$" and "%" and a button of 34 for an advanced mode. The chart at 21, 59: 862 × 436 with a scale of 90 at its right and a time scale of 46 under it. Its legend is "Equity 99,896.68" and "Margin calls 174" at 13/18. The equity is green above the initial capital and red under it |
| A switch of words | the track 34 high, #222222, corners 8, 3 inside and 3 between; a tab 28 high, corners 5, its word 14/18 in weight 500 with 12 at its sides; the picked one #464646 with white text (px), the others #b8b8b8. The switches at a card's right have tabs of one width, the widest's |
| The four cards | 12 under the chart's card, 12 apart, each a quarter of the room (239.5 × 90 here). The name at 17, 25: 14/18 #b8b8b8. The figures at 17, 45: 16/24 in weight 500, the second 8 after the first; "USD" 11/16 after an amount |
| Their contents | Total PnL "−103.32 USD −0.10%" in #f7525f (a gain in #22ab94); Max drawdown "150.24 USD 0.15%"; Profitable trades "56.16% 41/73"; Profit factor "0.659"; the last three in #b8b8b8 |
| All metrics | 8 under the cards: a button as wide as the page, 34 high, corners 8; "All metrics" 14/18 and a chevron of 18, 4 after it, in the middle. Open, its fill is #222222 and its text white, the chevron up |
| The metrics | 8 under the button, a card: "Metrics" 16/24 in weight 600 at 21, 22 and "Add metric" at the right; the titles All, Long, Short 13/16 #8c8c8c in a row 41 high from 59; rows of 42, each with a line of 1 in #222222 under it, the name 14/18 at 21 and the figures 14/18 at the right of columns 214 wide (23.3 % of the table less 32, the room of a menu at each row's end), 12 from each column's edge; 21 under the last row |
| Its rows | Total PnL, Net profit, Max drawdown, Win rate, Profit factor, Total trades, Commission, Annualized return (CAGR), Average holding time ("494D 19h"), Average win, Average loss. Total PnL, Net profit and Max drawdown are per cents here; Long and Short are empty for Total PnL, Max drawdown and CAGR |
| A section | 32 under what is before it: a heading 20/24 in weight 600, a line of words 16/24 #8c8c8c 28 under the heading's top, the card 64 under it |
| Performance analysis | The card's switches at 19, 17: Breakdown, Periodical, Benchmarking, Margin usage, Growth and decline, and at the right By signals, By side. Breakdown: "Profits and losses" 16/24 in weight 600 at 21, 68; rows of 36 from 109, the first ("All signals" or "Both sides", 14 in weight 500) with 9 and a line after it, then one for each signal (RsiLE, RsiSE) or side (Longs, Shorts) at 13. The bars start at 201 and end 12 before the widest amount, which ends at the card's right less 21; 8 high, corners 4 at their outer ends |
| A bar | the losses to the left of zero in #991f29 and the gains to the right in #004d40, 2 apart, on one scale on which the first row's fills the room; the part next to zero as long as the net result is brighter, #f23645 or #089981. The amount at the right has its sign and is 13/18, in weight 600 on the first row. The first row's amount is Total PnL: the open trade is in its signal's row |
| Trades analysis | 416 high. Switches: Distribution, Streaks, Time patterns, Excursions, and at the right All, Long, Short. Distribution: "Returns distribution" at 21, 68; the columns at 21, 109 in a box of 592 × 260; at the right a block 296 wide, 64 after the columns |
| The columns | 28 of them, 16 wide and 20 apart from 2, corners 2 at the top, fourteen each side of zero: losses #cc2f3c, gains #06806b, the outermost loss #f7525f. One is 10 % wide for returns within ±140 % and 200 % for returns to −2,500 %. They are 216 high at most, from a line 228 down the box; dotted lines (1 on, 3 off) at each count, with the count 11/14 at the box's right: 0 to 20 in fives, 0 to 150 in fifties. The returns 11/14 under every fifth column's edge, at 236. Dashed lines (6 on, 4 off, 2 wide) at the average loss (#f77c80) and the average profit (#42bda8). The legend at 269, in the middle: Loss, Profit, Average loss, Average profit at 12/16 #8c8c8c, the two averages after them in weight 600 |
| The ring | 180 across and 18 wide, 121 down the card, in the block's middle: winners #06806b from the top clockwise, then breakevens #fb8c00, then losers #cc2f3c. In it "Win rate" 14/18 in weight 500 at 69 and the rate 18/24 in weight 600 #22ab94 at 87. Under it from 325, 26 apart: a dot of 8, Winning, Losing, Breakevens 14/18 at 16, "41 trades" ending at 220 and "56.16%" at the block's right |
| No trades | in place of the page and of the list: an icon, a line 18/24 in weight 600 and, 12 under it, two lines 16/24 at most 600 wide, all in the panel's middle |

**The list of trades** (CSS, px)

| Part | tradingview.com |
|---|---|
| The titles | a row 49 high from 28 to 28 before the panel's right edge, with a line under it: Trade number, Status, Entry date, Exit date, Size, Total PnL, "Total PnL, %", 14/16 #707070; the column the list is sorted by in #b8b8b8, weight 500, with an arrow. They start at 0, 134, 220 and 334 from the row's left; the last three end 284, 160 and 36 before its right, where a button picks the columns |
| A trade | 62 high with a line of 1 under it. A chevron of 18 in a button of 28 at 1, 6; the number 14/20 at 30, 10; 5 after it an arrow of 18, up and #1e53e5 for a long, down and #f77c80 for a short. The dates 14/20 at 10. The size 14/20 ending at the column's right at 10 with the entry's value at 32. The PnL 14/20 in weight 600 and its per cent in 400, #22ab94 or #f7525f. "USD" 10 after amounts |
| The status | at 10, 20 high, corners 4, 6 at its sides: WIN, LOSS or OPEN, 11 in weight 600, capitals 0.55 apart. Win #22ab94 on rgba(34, 171, 103, 0.2); Loss #f7525f on rgba(242, 54, 69, 0.2); Open #b8b8b8 on rgba(184, 184, 184, 0.2) |
| The open trade | the newest row: OPEN, "—" for its exit in #707070, its PnL as of the last close; one order |
| Under the pointer | the row on #222222 (px), 8 wider at each side, with round corners |
| A click on the chevron | the trade's orders in a box under its row, and #131313 (px) behind both. The box: the row's width, a line of 1 in #303030, corners 12, #000000 inside. Titles 48 high, 14/16 #707070: Side at 20, Date at 220, Signal at 396, Quantity at 540, and ending at 860, 988 and 1,132 Price, Size and Realized PnL: the table is 1,152 wide whatever the box and scrolls sideways. Orders 36 high, 14/20, the newest first, a line between them from 20 to 20; a button that shows the order on the chart beside Side. 12 under the last order, and 8 under the box: 204 for a trade with two orders, 168 with one |
| An order | "Sell, Jun 2, RsiSE, −1, 307.46, 307.46 USD": the quantity is under zero for a sale. The order that closes the trade has its PnL in the last column |

**What TradeCraft does** (`internal/desktop/shell/testerpage.go`, golden scenes `shell-tester-report*` and `shell-tester-trades`). The lengths, sizes, weights, colours, names and orders above, in the dark theme. Where it differs, and why:

| Part | TradeCraft |
|---|---|
| The toolbar | the switch, the range (words, not a menu: the run covers the bars the chart has), the capital ("100 K", which opens the settings), the line and the settings. No detalization, no alert on a strategy. After them, its own: the strategy's menu (the bottom panel's tab is "Strategy Tester"), "Recalculating…", and at the right Quant checks, Check with PTQ and Export. In a narrow panel the range goes first, then the capital. The icons are TradeCraft's, drawn 20 large |
| The chart's card | the three curves. Buy & hold, a checkbox, where "$ %" are; no per cent mode and no advanced mode. The chart is TradeCraft's area chart with its own scale, 482 high in all, in the accent colour and not green over red; its legend has the curve's value alone, as TradingView's, without the chart's change from the bar before; no margin calls |
| The cards | no currency after an amount: a strategy has no account currency. Profit factor has two decimals, and is a dash for a run, or a side, without a losing trade: there is nothing to divide by. Under 160 a card, two in a row (P) |
| Max drawdown | the card's amount is the deepest fall of the equity from a peak before it, and its per cent is that fall over the peak it fell from, so the two are of one fall; the metrics' row is the same per cent. Whether TradingView's two figures are of one fall wasn't settled: 150.24 USD and 0.15 % agree with one fall from near 100,000, and so do 203,024.63 USD and 99.99 %, but neither run had a larger relative fall from a lower peak to tell them apart. Its signs are kept: the card writes the per cent without one ("0.15%") and the metrics with a minus, in red ("−100.0%"). The engine's `maxDrawdownPct`, the largest fall in per cent, is the row "Largest relative drawdown" |
| Per cents | two decimals everywhere ("56.16%", "-0.10%", "75.00%"), as TradingView's cards, rows and ring; its Max drawdown and CAGR rows alone have one ("−100.0%", "−16.1%"), which TradeCraft doesn't copy |
| Breakevens | a trade with a PnL of zero is neither a winner nor a loser, as in TradingView's ring ("Breakevens 3 trades"): Losing trades, Average loss, the losing streak and the bars in losing trades are of PnL under zero, worked out from the trades because the engine's `avgLossPct` has the breakevens among the losers; "Breakeven trades" is a row. In the columns they are at the foot of the first one right of zero in the ring's orange (P: a TradingView column with one wasn't seen) |
| Amounts | a minus sign is "-", as everywhere in TradeCraft, not "−" |
| The metrics | TradingView's rows without Commission, which the engine doesn't sum; Open PnL after Net profit; then the engine's other numbers (gross profit and loss, average and largest trades, the largest relative drawdown, buy & hold, Sharpe, Sortino, time in market, the counts of winners, losers and breakevens, the streaks, the bars held). No "Add metric" and no menu on a row. A side without trades has a dash for Net profit |
| Performance analysis | Breakdown only, by signals or by side: periodical results, benchmarking, margin and run-ups aren't computed. No arrows before Longs and Shorts. A row that traded nothing reads "0.00". An entry without a name is "Unnamed" |
| Trades analysis | Distribution only. A column is the smallest of 1, 2, 5 and their tens that puts the furthest return within fourteen; the counts go up in the smallest such step that needs at most four |
| The words under a heading | TradeCraft's own |
| Under the page | a line with the run's bars, costs and fills, 12 under the last card; 20 under it (P) |
| No trades | two lines of TradeCraft's own words, no icon |
| The list | no sorting and no choice of columns, so "Total PnL, %" ends at the row's right in a panel under 1,016 wide, where the last three columns are also 104 and 110 apart (P). On an intraday interval the dates have the time of day ("Sep 23, 2025 18:00") and Exit date is 150 after Entry date (P); the year is always written. The whole row is the button, not the chevron alone: a click also shows the trade on the chart. A click on an order shows its bar; it has no button of its own |
| The orders | in a box under 1,152 wide the columns are fitted to it instead of scrolling: Date under Entry date, the last three 104 apart at the right (P) |
| Under the pointer | a tab's word turns white, All metrics gets its open fill, an order's row #222222 (P: not read) |
| The light theme | the theme's own colours (P) |

Money, as 49.12 has it: Total PnL is `stats.totalPnl` (net profit and the open PnL), Net profit and every count and average are of the closed trades, the open trade is in the list, in the breakdown and in the export. `internal/backtest` wasn't changed.

## 50. Beside TradingView: alerts and paper trading (2026-12-17, 12:22–12:43 UTC, tradingview.com, Basic plan, dark theme)

The same browser and profile as section 49, now allowed to change the account: the owner keeps it for these passes, so alerts were made, fired, edited and deleted, Paper Trading was connected, and paper orders were placed, moved, cancelled and filled. Nothing was bought and no plan or trial was started. Alerts were read at 1280 × 800; paper trading at 1600 × 1000, so that the ticket, the chart and the account panel fit side by side. The chart was BINANCE:BTCUSDT at 1 minute, near 45,800 USDT. Afterwards both alerts left were deleted, and the paper account was left with no position and no working order (balance 100,014.03 USD). TradeCraft ran its build of `bd8ed8b7` (the code of `main` at `7edb8bd5`; only documents differ) as `tradecraft-server` on port 3950 with a scratch HOME, XDG folders, TMPDIR, `TC_KEY_STORE=file` and no keys, and was read in its page at `/app`, through `/api/alerts` and `/api/paper`, and through `internal/paper` fed TradingView's own fill prices. **CSS** is `getBoundingClientRect` and `getComputedStyle`; **px** a screenshot's pixel (TradeCraft's page is a canvas, so all of its figures are px); **beh** a click or a drag.

### 50.1 The money: the same fills through both engines

TradingView's paper account is in US dollars. BTCUSDT is priced in USDT, so every amount the account shows (P&L, trade value, margin, the brackets' P&L on the chart) is the USDT figure times a USDT→USD rate. The Balance history says so on each close: "Close long position for symbol BINANCE:BTCUSDT at price 45791.05 for 1 units. Position AVG Price was 45810.010000, currency: USDT, rate: 0.998840, point value: 1.000000". The rate was 0.998840 at 12:30 and 0.998830 from 12:37. TradeCraft's account has no currency: it adds a USDT P&L to a balance it calls dollars, one to one.

TradeCraft's column is `internal/paper` placing the same orders at TradingView's fill prices (`Place` for market orders at the price TradingView filled, `Reverse`, `ClosePosition`, and `OnPrice` with the price at which TradingView filled the limit and the stop). Commission is 0 on both: TradingView's Commission column stays empty and its trading settings have no commission; TradeCraft's account starts with None.

| Trade (UTC) | TradingView fills | TradingView realized | TradeCraft on the same fills |
|---|---|---|---|
| 1. Market buy 1, market sell 1 (12:29:35, 12:30:45) | buy at 45,810.01 (the ask; the bid was 45,810.00), sell at 45,791.05 (the bid) | **−18.94 USD** (−18.96 × 0.998840); balance 99,981.06 | **−18.96** |
| 2. Market buy 0.5, market buy 0.3 (12:35:35, 12:35:45) | 45,825.20 and 45,820.01; average **45,823.25** (45823.253750 in the log) | — | average 45,823.25375: the same |
| 2. Reverse (12:37:15) | one Sell Market 1.6 at 45,832.78 | +7.61 USD on the long (0.8 × 9.52625 × 0.998830) | **+7.62** (7.621) |
| 3. Close the short 0.8 (12:37:32) | Buy Market 0.8 at 45,800.01 | **+26.19 USD** (0.8 × 32.77 × 0.998830) | **+26.22** (26.216) |
| 4. Buy limit 0.2 at 45,769.41, then sell stop 0.2 at 45,766.33 (12:38:28–12:38:50) | the limit filled at **45,769.34**, 0.07 better than its price, when the ask reached it; the stop filled at 45,765.17, 1.16 past its price, at the bid after the trigger | −0.83 USD (0.2 × −4.17 × 0.998830) | the limit fills at its own price, **45,769.41**; the stop at 45,765.17; **−0.85** (−0.848) |
| The account after the four | — | +14.03 USD, balance 100,014.03 | +14.03, cash 100,014.03: equal here only because trade 4's worse limit fill took back what the rate gave in trades 1 to 3 |

Positions, read on TradingView while open:

| Moment | TradingView | TradeCraft would show |
|---|---|---|
| Just after the buy of 1 at 45,810.01 | Last price 45,810.00 (the bid: a long is valued at the bid), Unrealized PnL −0.01 USD, Trade value 45,756.87 USD (45,810.01 × 0.998840), Market value 45,737.81 USD, Leverage 2x, Margin 22,868.91 USD | last 45,810.01 if that was the last trade, Unrealized 0.00; Order value 45,810.01 |
| 0.8 long at 45,823.25, bid 45,839.68 | Unrealized PnL +13.13 USD (0.8 × 16.43 × 0.99884) | +13.14 at that price |
| 0.8 short at 45,832.78, ask 45,809.04 | Last price 45,809.04 (the ask: a short is valued at the ask), Unrealized PnL +18.97 USD | priced at the last trade, not the ask |
| A take profit at 45,963.75 on the 0.8 long | its line's box "0.8 \| +112.27 USD" | "TP 0.8 +112.40" (USDT) |

Buying power: TradingView's paper account trades crypto at 2x. The ticket says "Trade value (2x)" and "Available margin"; buying 1 BTC took 22,878.43 USD of margin and left Available funds 77,121.56 and Equity 99,999.99. TradeCraft's account is 1:1 (`buyingPower` in `internal/paper/orders.go`): the same buy took 45,750.81 of cash and left 54,249.19, so an order for 3 BTC with 100,000 that TradingView takes is refused here.

### 50.2 Alerts (CSS, px, beh)

| Part | tradingview.com | TradeCraft |
|---|---|---|
| A price alert firing | made at the last price with Crossing, it fired within a second (created 12:25:00 UTC, fired "17:54:59" in the chart's UTC+5:30), on the live price | made the same way at 12:40:51, it fired at 12:41:00, at the minute's turn, quoting "(price 45767.26)", the close of the bar that had just ended |
| The toast | bottom left of the chart (64, 679), 400 × 109, radius 12, #131313 with a 1 px #222222 line; a left strip 46 wide tinted #192628 with an alarm clock in #4dd0e1; "Alert on" 16/24 600 then the symbol as a chip (logo and "BTCUSDT", radius 30, #222222); the alert's message 14/18 #b8b8b8 ("BTCUSDT Crossing 45,759.82"); "Edit alert" 14/18 #5b9cf6; the fire time 14/18 500 #8c8c8c at the right; × at the top right. It was still there after 108 s: it doesn't close itself | bottom right, about 350 × 98, #101010 with a #303030 line and a 3 px #ff9800 left edge; the ticker as the title, then "BINANCE:BTCUSDT 1m: close Crossing 45777.16 (price 45767.26)" and the time "12:41:00"; × |
| The default message | "BTCUSDT Crossing 45,759.82", the price with thousands separators | the dialog shows "BTCUSDT Crossing 45777.16" as a placeholder and keeps an empty message, so the toast and the log use the engine's own text |
| The Alerts list's head | Alerts and Log as a segmented control (14/18 500; the chosen one white on #464646); +, search, sort, ⋯ | Alerts and Log; +, sort, ⋯ (no search) |
| A row | 300 × 55 with a 1 px #222222 line under it, 16 in; first the description 14/18 #b8b8b8 ("BTCUSDT Crossing 45,855.23"), then the logo 18 × 18, the ticker 12/18 #b8b8b8, "·" and the state 12/18; under the pointer the row turns #222222 and shows Stop, Edit and Delete as icons in #8c8c8c; a selected row is #142e61; a pointer held on it shows a card with the condition, "BINANCE:BTCUSDT · Active" and "Created: Thu 17 Dec '26 17:53:25" | the ticker first, bold, with the state at the right end, and the message under it; no logo |
| The states | **Active** #089981; **Stopped — Triggered** #ff9800 followed by the fire time "Thu 17 Dec '26 17:54:59" #8c8c8c, the row's text turning #8c8c8c; **Stopped manually** #8c8c8c. A fired Once only alert reads Stopped — Triggered. Expired wasn't reached: the nearest expiry offered on a crypto symbol is End of day (23:59 in the chart's zone) | Active in the up colour, Triggered in grey |
| Sorting | newest first by default; the sort menu has Symbol, Name and Message A to Z and Z to A, Date created and Time triggering, oldest or newest first | sort button with TradeCraft's orders |
| The row's right-click menu | 172 wide, rows 32 high, #0f0f0f: Pause, Edit…, Clone, Delete, a line, Restart all inactive, Pause all, Delete all inactive; 14/18 #b8b8b8 | Edit, Pause or Restart, Clone, Remove (39) |
| The list's ⋯ menu | Pause all, Delete all inactive; SHOW ALERTS (All, Active only, Inactive only, each with its count); FILTER ALERTS (Current symbol, Current time interval); SHOW ALERTS BY TYPE (Price "0/3", Technicals "0/0", Watchlist "0/0": the Basic plan's limits); CUSTOMIZE LIST (Name, Message, Source icon, Instrument logo) | the three actions on all and SHOW ALERTS (39) |
| The log | the same control's Log, with a red count of unread fires on it and on the rail's alerts button; Clear log (a broom), Mark all as read, Options; entries grouped under a date header 40 high ("DECEMBER 17", 11/16 #8c8c8c); an entry 55 high, #132042 while unread: the message 14/18, then the logo, ticker and time "17:54:59" 12/16 #8c8c8c | rows like the alerts' with the time at the right; no Clear log, no unread mark |
| Edit | double-click a row, the row's Edit or the toast's Edit alert: "Edit alert on" (20/28 600) and the same rows; a red-outlined bin (Delete alert, 34 × 34) at the foot's left, then Cancel and Save | "Edit alert on X" with Cancel and Save |
| Delete | the row's bin or the menu's Delete asks first: "Delete this alert?" (20/24 600), "Doing this will permanently delete your "BTCUSDT Crossing 45,759.82"", Cancel and a red Delete (#f23645, white text) | Remove acts at once (no confirmation in `alertspage.go`) |
| Pause | the row's Stop: the state reads Stopped manually and the line leaves the chart | Pause |

The alert's line on the chart (px, beh):

| Part | tradingview.com | TradeCraft |
|---|---|---|
| The line | 1 px #dbdbdb, dashed 5 on and 6 off, from the chart's left edge to a small ▸ (6 × 10, #dbdbdb) at its right end; no tag on the price axis | 1 px #ff9800, dashed 4 on and 4 off, with an orange box "BTCUSDT Crossing 45900" (17 high, white text) at the right end and an orange price tag on the axis |
| Its label | only under the pointer: a box centred on the chart, 216 × 20, a 1 px #dbdbdb outline round a black fill, radius 4, "BTCUSDT Crossing 45,900.00" 12 px #dbdbdb, a divider and a bin that deletes the alert; a blue circle near the right end | always shown at the right end |
| A drag | moves the alert at once, no confirmation, to an unrounded price (45,855.23); the price axis shows the price as it goes; the request is `modify_restart_alert`, the message follows the price ("BTCUSDT Crossing 45,855.23") | moves it (39) |
| A stopped or triggered alert | its line goes | the triggered alert's line went too |
| An alert made elsewhere | — | an alert added through `/api/alerts` showed on the open page only after a reload |

### 50.3 Paper trading (CSS, px, beh)

| Part | tradingview.com | TradeCraft |
|---|---|---|
| Connecting | Trade › Paper Trading › Connect: the account is "vathsan_music", 100,000.00 USD; the header's Trade button becomes "Trade" with TradingView's logo and a ▾, the order ticket opens at the chart's right and the account panel at the bottom, folded to its title "Paper Trading" | Trade opens the Trading panel; the ticket opens from the chart's Buy or Sell |
| The ticket | 316 wide at the chart's right, content 282 wide at 16 in. Head: the symbol's logo and "BTCUSDT" (14 600), a layout button, ⋯, ×. An Order / DOM segmented control (28 high). Sell and Buy as one block: "Sell" over 45,806.58 at the left, "Buy" over 45,806.59 in #2962ff on a blue-filled half at the right, the spread "0.01" (11/16) between them. Tabs Market, Limit, Stop (14/18, underlined in white). Then the fields | 320 wide; head "BTCUSDT" over "Paper Trading" and ×; Sell (red outline) and Buy (#089981 fill) as two buttons, each with the same last price; tabs Market, Limit, Stop, Stop Limit |
| Its fields | Price (Limit and Stop): the input, a ⇄ to switch to ticks, and "Ask − 1153" (13/18 #8c8c8c), how far from the ask in ticks. Units ▾: the input, ⇄, and the margin it takes "22874.51 USD ▾". A slider with five stops and the figure "23%". A grey box: Trade value (2x) and Available margin, 13/18, amounts with a small "USD". Exits ▴: Take profit price ▾ and Stop loss price ▾, each with a switch (38 × 20), the price, ⇄, and "75 ticks" or "25 ticks". Time in force "Week" (Limit and Stop only). With both exits on, a Risk/Reward line and "+ Add level". The button, 282 × 56, #2962ff for Buy and #f23645 for Sell: "Buy" 16/24 600 over "1 BTCUSDT @ 45,802.15 LIMIT" or "1 BTCUSDT MARKET" 13/18 | Market price; Units; Take profit and Stop loss as checkboxes with a field; Brackets in Price; Order value and Commission; the button "Buy 1 BTCUSDT MKT" in white |
| Its defaults | Units 1; Limit and Stop start at the ask for a buy and the bid for a sell ("Ask", "Bid + 1"); a switched-on take profit starts 75 ticks from the entry and a stop loss 25 ticks; a sell stop at or above the bid greys the button | Units 1 |
| After an order | the button reads "Start creating order" (grey) until a field changes | — |
| The account panel's head | the account as a pill (name, "100,000.00 USD", ▾), then Unrealized PnL, Realized PnL, Equity, Account margin, Available funds, Margin buffer "100.00%", each a 13/18 name and a 13/18 600 figure, on one line that scrolls, and an eye that hides the values | "Paper Trading", then Account balance, Equity, Realized P&L, Unrealized P&L, each a small label over the figure; Commission… and Reset account… |
| Its tabs | Positions, Orders, Order history, Balance history, Activity log, Trade history, Analytics, as pills (the chosen one white with black text), with counts ("Positions 1", "Orders 3", "Orders All 12" with a filter ▾); Close all positions or Cancel all orders at the right, and a download button | Positions, Orders, History |
| Positions' columns | Symbol (logo and "BINANCE:BTCUSDT" in a blue chip), Side (Long blue, Short red), Quantity, Avg fill price, Take profit, Stop loss, Last price, Unrealized PnL ("−19.06 USD"), Unrealized PnL %, Trade value, Market value, Leverage ("2x"), Margin, Expiration date; a column picker; per row an edit pencil and ×; rows 48 high, head 36, 14/18 | Symbol, Side, Qty, Avg Fill Price, Last Price, Unrealized P&L, reverse and × |
| Orders' columns | Symbol, Side, Type (Limit, Stop Loss, Take Profit, Market, Stop), Quantity, Limit price, Stop price, Fill price, Take profit, Stop loss, Instruction, Status (Working; a bracket waiting for its entry is Inactive; Filled; Cancelled), Placing time "2026-12-17 18:04:06" in the chart's zone, Order ID, Level ID, Expiry (a week for a limit, "2026-12-24 18:04:06"), Leverage, Margin | Symbol, Side, Type (Limit, Stop loss, Take profit), Qty, Limit Price, Stop Price, Placed "2026-12-17 12:42:49" in UTC |
| History | Order history (the Orders columns with Commission and Closing time), Balance history (Time, Balance before, Balance after, Realized PnL, Action: the sentence with the rate), Activity log (Time, Text: "Call to place market order to buy 1 units…", "Order … has been executed at price 45810.01 for 1 units"), Trade history (each round trip on two lines: Side LONG or SHORT, Exit and Entry, times, order ids, prices, Size "1 45.76 KUSD", Net PnL, Return "−0.04%"), Analytics (Profitable trades "0.00% 0/1", Profit factor, Expectancy "−18.94 USD", Average R:R, a Cumulative PnL chart) | one History table: Time, Symbol, Side, Qty, Fill Price, Commission, Realized P&L, Note |
| An execution's toast | bottom left, the alert toast's frame: a green check, "Market order executed on" and the symbol's chip, then "Buy 1" as a blue tag and "at 45,810.01"; a bracket placed: "Take Profit order placed on …", "Sell 1" in red "at 45,900.00"; they stack behind "Show more 2" | bottom right, one line "Bought 1 BTCUSDT at 45,750.81" with a blue edge |
| An execution on the chart | a blue ↑ under the bar for a buy and a red ↓ over it for a sell | a trade mark (41) |
| Close | the row's × opens "Close position": the symbol, "Short 0.8 @ 45,832.78", a Partial close box, Discard and Confirm | acts on the click (the code asks only before Reset) |
| Reverse | the line's ⇅ asks "Reverse BINANCE:BTCUSDT position?", Discard and Confirm; one market order of twice the size; the position's take profit is cancelled | one market order of twice the size at the last price; the stop loss and take profit go |
| Cancel an order | the row's × asks "Cancel order", "Buy Limit 1 @ 45,791.65", Discard and Confirm; cancelling the entry cancels its take profit and stop loss | cancels at once, with its brackets |

The lines on the chart (px):

| Line | tradingview.com | TradeCraft |
|---|---|---|
| A long position | 1 px #2962ff solid, whatever the side; a box at its right: the quantity "1" white on #2962ff, then the P&L "−20.87 USD" in red or green on black inside a #2962ff outline, 19 high, radius 4; the price tag on the axis. Under the pointer: × (close) and ⇅ (reverse) as blue circles to its left, and two ghost tabs "TP" above and "SL" below that are dragged out to add a take profit or a stop loss | 1 px #089981 solid; a green box "Long 1 +11.57"; a green tag |
| A short position | the same in #f23645: "−0.8 \| +18.97 USD" | the down colour, "Short …" (41; not looked at) |
| A working buy limit | #2962ff dashed 8, 3, 1, 3; box "1 \| Buy limit" with a grip; a blue-outlined tag | #089981 solid; "Buy 1 Limit"; a green tag |
| A take profit | #089981 dotted, 1 on and 3 off; box "1 \| +79.91 USD", what it gains from the entry, in a green outline | #089981 dashed 4 on and 4 off; "TP 1 +100.00" (USDT) |
| A stop loss | **#ff9800** dotted, 1 on and 3 off; box "1 \| −39.95 USD" in an orange outline | #f23645 dashed 4 on and 4 off; "SL 1 −50.00" |
| Dragging an order | the line moves to an unrounded price (45,791.65) and the ticket turns into the order's modify form ("BTCUSDT, order 3953381161", "Buy Limit 1 @ …"), with ✓ and ↶ on the line and Confirm and Discard in the ticket; nothing is sent until Confirm (`modify`); the brackets stay at their prices, and their boxes' P&L follows the new entry ("+108.22 USD"); a hint "Hold the Shift key to drag the entire group" | the order is changed as the drag ends (45675.62), no confirmation; the brackets stay at their prices |
| Dragging TP out of a position | the take profit appears where it is dropped (45,963.75, "14050 ticks"), the ticket shows it, and Confirm sends `modify_position` | not built from the line |

### 50.4 What differs, the money first

1. **P&L in the wrong currency for a USDT pair** (50.1). TradingView converts every USDT amount to the account's dollars at the day's rate (0.99884 here) and says so in the Balance history. TradeCraft adds USDT to dollars one to one. Each P&L, value and bracket figure here is 0.116 % too large in size: −18.96 for −18.94, +26.22 for +26.19, 1.16 on every 1,000 gained or lost. The engine has no currency at all, so a symbol quoted in euros or rupees is counted as dollars too, and there the error is the whole exchange rate. Suggested fix: give the paper account a currency (USD) and convert each fill's P&L, the trade value and the brackets' P&L from the symbol's currency at a rate from the data sources (USDT/USD, EUR/USD and so on), with the rate written into the history entry as TradingView does.
2. **A limit order that the price jumps through fills at its own price** (50.1). TradingView filled the buy limit at 45,769.41 at the ask, 45,769.34, a better price; TradeCraft fills at 45,769.41 (`atLimit` in `trigger`, "as today's browser fills"). Every limit hit by a gap costs the trader the gap in TradeCraft. Suggested fix: fill a limit at the price that reached it when that price is on the better side (the `atStart` rule `bar` already uses for a bar that opens through it), in `OnPrice` and `OnForming` too.
3. **No bid and ask** (50.1). TradingView buys at the ask and sells at the bid, values a long at the bid and a short at the ask, and shows the spread in the ticket. TradeCraft fills and values everything at the last trade, so a position opened and closed at once shows 0.00 where TradingView shows the spread lost (−0.01 USD here). For BTCUSDT the spread is a cent; for a thin symbol it is real money. Suggested fix: where a source gives a quote (Binance's book ticker, Yahoo's bid/ask), fill and value at it; where none, keep the last price and say "last" in the ticket.
4. **Buying power** (50.1). TradingView's paper account gives crypto 2x margin: Available funds 77,121.56 after buying 1 BTC, where TradeCraft has 54,249.19 and refuses orders above its cash. Suggested fix: a margin rate per market (2x for crypto as measured; stocks to be measured) in `buyingPower`, with Account margin and Available funds in the panel's head.
5. **Alerts fire later** (50.2). In the one firing seen on each side, TradingView fired a crossing within a second on the live price; TradeCraft fired at the next minute's turn and quoted that bar's close. A trader waiting for a level hears about it up to a bar late, at another price. Suggested fix: check price alerts (Once only and Every time) on each live update of the forming bar, against the last price, and put that price in the text. Done in 50.5, which measures TradingView's timing more closely.
6. **Brackets on the chart in other colours and values** (50.3): TradingView's stop loss is orange (#ff9800) and dotted, its take profit green and dotted, and both boxes show the dollar result with "USD"; TradeCraft's stop loss is red and dashed and its figures are USDT. A trader reading the chart sees different colours for the same order. Suggested fix: TradingView's colours, 1/3 dots and box form ("1 | +79.91 USD"). Done in 50.8.
7. **Position and order lines in the side's colour** (50.3): TradingView draws a long position and a buy order in #2962ff, with the quantity in a filled cell; TradeCraft draws them green. Suggested fix: TradingView's blue for buys and longs, red for sells and shorts, and the two-cell box. Done in 50.8.
8. **No confirmation** (50.2, 50.3): closing, reversing and cancelling ask first on TradingView (with Partial close on Close), and so does deleting an alert; TradeCraft acts on the click. Dragging an order on TradingView sends nothing until Confirm. A slip of the mouse on TradeCraft closes a position. Suggested fix: TradingView's three dialogs and the drag's Confirm/Discard, skipped when One-click trading is on. Done for trading in 50.8; an alert's delete is items 11 and 12's.
9. **The ticket** (50.3): no spread, no Ask/Bid offset beside the price, no margin, slider, Trade value or Time in force; checkboxes where TradingView has switches with tick distances (75 and 25 ticks at first); a Stop Limit tab TradingView doesn't show for this account; Buy in green where TradingView uses blue; a white button where TradingView's is the side's colour with two lines. Suggested fix: rebuild the ticket on 50.3's measurements. Done in 50.10.
10. **The account panel** (50.3): four figures where TradingView has six (Account margin, Available funds, Margin buffer); three tabs where TradingView has seven, so there is no Balance history, Activity log, Trade history or Analytics, and no Order history with cancelled and filled orders; fewer position and order columns; Placed in UTC where TradingView uses the chart's zone. Suggested fix: add the missing tabs and columns, starting with Trade history and Balance history, which are where a trader checks the money. Done in 50.10, less the Activity log and Analytics.
11. **The alert line** (50.2): TradingView's is a quiet #dbdbdb 5/6 dash with no axis tag and a label only under the pointer, centred, with a bin; TradeCraft's is orange with a permanent label and tag. Suggested fix: TradingView's line, hover label and bin; keep the alert colour setting for those who change it.
12. **The alert toast and list** (50.2): TradingView's toast is bottom left, 400 × 109, with "Alert on", the symbol chip, the message, Edit alert and the time, and stays until closed; TradeCraft's is bottom right and smaller, with the engine's text. The list puts the message first and the state with its time on the second line ("Stopped — Triggered" in orange, "Stopped manually"); TradeCraft puts the ticker first and says "Triggered". There is no search, no unread count, no Clear log, no date headers in the log, and no confirmation on delete. Suggested fix: those rows, states and toast as measured; the default message with thousands separators.
13. **Toasts for orders** (50.3): TradingView's say what happened with the symbol chip and a coloured side tag ("Market order executed on BINANCE:BTCUSDT / Buy 1 at 45,810.01", "Take Profit order placed on …"); TradeCraft's say "Bought 1 BTCUSDT at 45,750.81". Suggested fix: TradingView's frame and wording.
14. Seen in passing: an alert added in another window or through the API isn't on an open page until it reloads; TradeCraft's watchlist lists BTCUSDT as "BTCUSD" beside a chart titled BTCUSDT.

The same on both sides: the average price of a position built from two buys (45,823.25375), the size of the reverse order (twice the position), a stop filled at the price that crossed it, no commission by default, brackets that stay at their prices when the entry is dragged, cancelling an entry takes its brackets, a fired or paused alert's line leaving the chart, and an alert's drag sent with no confirmation.

### 50.5 When a price alert fires (2026-12-17, 13:10–13:19 UTC on tradingview.com, 13:26–13:35 UTC on TradeCraft)

The same browser, profile and account as 50.2, at 1280 × 800, on BINANCE:BTCUSDT at 1 minute near 45,600 USDT. Every alert was a Crossing of a value, made in Create alert › Create manually. A fire's time is the alert list's and the Log's, to the second (the chart's UTC+5:30, written here in UTC); the page was also read every 100 ms for the row turning "Stopped — Triggered" and for the toast. When the price crossed comes from Binance's own trades (`api/v3/aggTrades`, public, no key), and the bar's open, high and close from them too. The chart said "Indicative data" and its title's price moved about every 1.5 s; the alerts went by Binance's trades, not by that. The four alerts were deleted at 13:19 UTC, and the account holds none.

| Alert, and when it was made | The price and the minute's bar then | Binance's trades at the level | Fired |
|---|---|---|---|
| Only once at 45,608.48, 2 above the bar's high (13:12:46.6) | 45,595.13; open 45,598.28, high 45,606.48 | first at or over it at 13:13:13.179 (45,608.53) | 13:13:13; the row and the toast changed in the page 0.3 to 0.7 s after the trade |
| Only once at 45,617.43 (13:11:13.8) | 45,613.43; the bar opened at 45,617.80 at 13:11:00.04 (the bar before closed at 45,617.39) and was under the level from 13:11:00.6 | none after it was made: 45,611.05 to 45,613.43 from 13:11:08 to 13:11:18 | 13:11:15, 1.3 s after it was made |
| Every time at 45,603.43 (13:13:54.6) | 45,627.68; open 45,579.17 | its only crossing in that minute was at 13:13:04.4, before it was made | 13:13:56, 2.2 s after it was made |
| Every time at 45,606.43 (13:13:10.6) | under the level; the bar (open 45,579.17) had touched 45,606.44 at 13:13:04.9 and fallen back at 13:13:07.7 | crossed up at 13:13:13.179 | 13:13:13, at the crossing, not when it was made |

A crossing fires within a second of the trade that makes it, on the live price. A new alert doesn't start from the price at the moment it is made: it starts from the minute's open, so a level between the open and the price fires on the next price (the second and third rows, where nothing traded at the level after the alert was made), while a level the bar went past and came back from before the alert was made fires nothing (the fourth). The second row also tells the open from the last bar's close: the level was above the open and below that close, and it fired.

Every time, over five minutes:

| Alert | Binance's crossings (UTC) | Fired (UTC) |
|---|---|---|
| 45,606.43 | 13:13:13.18, 13:14:22.74, 13:14:30.78, 13:14:46.86, 13:14:50.92, 13:14:53.03, 13:15:23.11, 13:15:30.98, 13:17:54.13, 13:18:06.15, 13:18:06.62, 13:18:07.72, 13:18:08.53, 13:18:11.01, 13:18:16.18 | 13:13:13, 13:14:23, 13:15:23, 13:17:54, 13:18:06 |
| 45,603.43 | 13:14:22.75, 13:14:30.18, 13:14:46.87, 13:14:50.91, 13:14:53.45, 13:14:57.38, 13:15:00.19, 13:15:23.11, 13:15:30.98, 13:17:54.13, 13:18:06.15, 13:18:06.62, 13:18:07.99, 13:18:08.53, 13:18:11.02, 13:18:16.18 | 13:13:56 (when made), 13:14:23, 13:15:00, 13:17:54, 13:18:06 |

The first crossing of each clock minute fires and the others in that minute don't. Fires 27 s apart (13:13:56 and 13:14:23) and 12 s apart (13:17:54 and 13:18:06) show that the limit is the minute on the clock, not 60 s from the last fire; on a 1-minute chart that is once per bar. The trigger menu's own words: Only once "Triggers once when condition is met", Every time "Triggers once per minute while condition remains met". The dialog keeps the trigger chosen last for the next alert.

Alerts on an indicator couldn't be measured on this plan. One on the chart's Vol ("Volume Crossing 11 on BTCUSDT, 1", with an Interval row "Same as chart · 1 minute" and the trigger Once per bar by default) was refused on Create: "Right now, you have a limit of 0 technical alerts in your plan", with an offer to upgrade, which was closed.

TradeCraft after the change (the PR's branch, built as `tradecraft-server` on port 3951 with a scratch HOME, XDG folders, TMPDIR, `TC_KEY_STORE=file` and no keys; alerts added through `POST /api/alerts`; fire times and prices from `/api/alerts/log`; trades from Binance as above). The stream is Binance's 1-minute kline stream.

| Alert, and when it was made (UTC) | The price and the minute's bar then | Binance's trades at the level | Fired (UTC), and the price it quotes |
|---|---|---|---|
| Only once at 45,560.18, 2 above the bar's high (13:26:24.97) | 45,554.23; open 45,545.09, high 45,558.18 | first at it 13:26:27.914 | 13:26:28.070, 45,560.92: 0.16 s after the trade |
| Only once at 45,549.66, between the minute's open and the price (13:26:24.98) | 45,554.23; open 45,545.09 | crossed at 13:26:04.08, before it was made | 13:26:25.171, 45,554.23: on its first check, 0.2 s after it was made, as TradingView's second and third rows |
| Every time at 45,554.23, the last price (13:26:24.97) | 45,554.23, the stream's last price; Binance's had just gone to 45,554.22 at 13:26:24.64 | down 13:26:24.64 (before it was made), up 13:26:27.78, down 13:27:01.78 | 13:26:25.832 (45,552.58) and 13:27:02.067 (45,548.15, 0.29 s after the trade); the crossing at 13:26:27.78 fell in the first fire's minute and fired nothing |
| Every time at 45,563.16, 0.50 over the price (13:27:53.49) | 45,562.66 | up 13:27:53.561 (45,563.32) | 13:27:54.071, 45,568.41: 0.51 s after the trade, quoting the stream's next price |

Later in the same run the price fell fast: the fourth row's alert fired again at 13:30:16.055, 1.05 s after Binance's crossing at 13:30:15.005, and the third row's at 13:30:18.055, 1.15 s after 13:30:16.907. One more, Every time at 45,601.81 made at 13:29:57.37 at that very price with the minute's bar open at 45,591.85, fired at 13:30:00.074 on the next price, 45,601.82, as TradingView's would from the open. Binance's kline stream sends the forming bar about every 2 s, so a TradeCraft fire comes 0.2 s to about 2 s after the trade, where TradingView's came within a second; a stream of trades would close that gap, and the hub has none yet (`Kind: "trades"` has no upstream).

The third TradeCraft row is the one that differs from TradingView. TradeCraft's last price was the level itself, and the next price under it counted as crossing down; TradingView, starting from the minute's open (under the level), would have waited for the price to go over it at 13:26:27.78. It is the case of 50.2's first fire on both sides, an alert made at the last price, where the toast came within a second on TradingView too. After review the engine counts a price at the level exactly as on neither side, so this alert would now wait for the price to go over the level (13:26:27.78), as TradingView's would from the open; a touch of the level and back fires nothing.

What TradeCraft does now (`internal/alerts/ticks.go`): a price alert (one condition of the price against a value) that crosses, crosses up or down, or enters or exits a channel, firing Only once or Every time, compares each update's price with the price before it, fires on the first that is on the other side, and quotes it; the bar is not judged again when it closes. A new or edited one on a 1-minute stream starts from the minute's open, as TradingView's does; on a longer interval, whose minute open the stream doesn't give, from the first price it sees. After a restart it starts from the close of the last bar it was checked on, so the bars that closed while the app was down are prices in turn, and after a dropped stream from the last price it saw; the crossing it fired on before a restart doesn't fire again. Every time fires once in a clock minute at most; Once per minute on the other alerts keeps 60 s from the last fire, as TradingView's isn't measured. A price at the level exactly is on neither side. A manual check (`POST /api/alerts/check`) leaves a streamed price alert to its stream; after a gap longer than the bars kept, or a restart after more downtime than they reach, the alert starts from the oldest bar; bars from another source start it again from its checked bar; renaming it or changing its message doesn't. Greater than, less than, inside and outside a channel and moving up or down still hold or not on the forming bar's price at each update, as before; alerts on an indicator, a drawing, another symbol or a figure are judged on the forming bar against the bar before, as Pine's crossing does, and Once per bar fires on the first update that holds. An update checks the alerts of its own symbol and interval only, and a price alert's check works out no indicator: one update of a symbol that 500 price alerts watch takes about 1 ms on an M4 (`BenchmarkAnUpdateOfManyPriceAlerts`).

### 50.6 After the money fix: the same trades again (2026-12-17, 13:35–13:51 UTC, same account and browser)

The fix of 50.4's items 1 to 4 (the paper account in dollars at each currency's rate, a limit reached through it filled at the better price, the bid and the ask, and each market's margin) was checked against TradingView's paper account in three ways: TradingView's leverage on each market, read from its order ticket and its Orders tab; TradingView's USDT rate beside the free sources' at the same seconds; and new trades on BINANCE:BTCUSDT, whose fills, bids, asks and rate were then fed to `internal/paper` (`TestTradingViewsFillsInDollars`, with 50.1's four trades before them). One limit order on NASDAQ:AAPL was placed far from the price to read its Leverage column and then cancelled; nothing else was left working, and the account ended with no position at 100,013.64 USD.

Leverage (beh, the ticket's "Trade value (Nx)" and the Orders tab's Leverage and Margin):

| Market | tradingview.com | TradeCraft after the fix |
|---|---|---|
| Crypto | BINANCE:BTCUSDT 2x; BINANCE:ETHBTC 2x, its trade value in USD (1,441.80 for 0.2 at 2x), so a BTC-priced pair is turned into dollars too | 2x; ETHBTC in dollars at Coinbase's BTC-USD |
| Stocks | NASDAQ:AAPL 1x: the ticket says "Shares", has no Trade value box, and puts 328.15 USD beside 1 share; a buy limit of 1 at 250.00 had Leverage 1x and Margin 250.00 USD in the Orders tab. NYSE:BRK.B the same (557.99 USD for 1 share) | 1x |
| Forex | FX:EURUSD 20x (1,000 units: Trade value 1,070.83 USD, margin 53.54 USD, pip value 0.1 USD); FX:USDJPY 20x (1,000 at 161.257: Trade value 999.31 USD, margin 49.97 USD, so JPY is turned into dollars) | 20x |
| Futures | CME_MINI:ES1! 10x: 1 contract is Trade value 355,250.00 USD and margin 35,525.00 USD, its price times a point value of 50 | 10x, at the contract's point value (50.7) |
| NSE | NSE:RELIANCE is "Non-tradable symbol" on the paper account (delayed data only) | refused with "Non-tradable symbol" (an order that only closes a held position still goes through; on the live account only, not Replay Trading) |

The USDT rate (beh): TradingView's Balance history gave 0.998880 for each close between 13:50:49 and 13:51:10 UTC. At those seconds Kraken's USDTUSD was bid 0.99889–0.99891, ask 0.99892–0.99893, last 0.99890–0.99892, and Coinbase's USDT-USD bid 0.99889, ask 0.99890, last 0.99889–0.99890. TradingView's rate is 1 to 2 hundred-thousandths under both, so it isn't either of them (its source wasn't found). TradeCraft takes Kraken's last close (then Coinbase's): on a profit of 1,000 USDT that is about 0.02 USD more than TradingView's. Every rate TradeCraft used is in its history entry, as TradingView's is in its Balance history.

The trades (beh; TradingView's fills from its Balance history and Positions tab, at the bid and ask its ticket showed):

| Trade (UTC) | tradingview.com | TradeCraft on the same prices |
|---|---|---|
| 5. Market buy 0.5, market sell 0.5 (13:50:43, 13:50:49) | bought at 45,485.68, sold at 45,484.53: −0.57 USD (−0.575 × 0.998880), balance 100,013.45 | buys at the ask and sells at the bid it is given: −0.57, 100,013.45 |
| The 0.5 long while open | Last price 45,486.40 (the bid), Unrealized +0.36 USD, Trade value 22,717.37, Market value 22,717.73, Leverage 2x, Margin 11,358.86 | marked at the bid: +0.36, trade value 22,717.37, market value 22,717.73, 2x, margin 11,358.86 |
| 6. Buy limit 0.2 at 45,504.54, 20 over the ask (13:50:54) | filled at once at 45,472.80, the ask when it arrived, not at its own price; sold at 45,472.06: −0.15 USD, balance 100,013.30 | a marketable limit fills at the ask: 45,472.80, −0.15, 100,013.30 |
| 7. Market sell 0.3, market buy 0.3 (13:51:04, 13:51:10) | shorted at 45,468.00 (the bid), covered at 45,466.87 (the ask): +0.34 USD, balance 100,013.64 | +0.34, 100,013.64 |
| The 0.3 short while open | Last price 45,466.87 (the ask), Unrealized +0.34 USD, Trade value 13,625.12, Market value 13,625.46, Margin 6,812.73 | marked at the ask: +0.34, margin 6,812.73. TradingView's market value is the trade value and the P&L, which for a short is more than its size at the ask; TradeCraft counts it the same way |
| 50.1's four trades, through the fixed engine | −18.94, +7.61, +26.19, −0.83 USD, balance 100,014.03 | the same: −18.94, +7.61, +26.19, −0.83 (the limit now fills at 45,769.34), 100,014.03 |

Each market order filled 1 to 2 dollars away from the bid or ask the ticket showed 2.5 s before the click (45,483.50 shown, 45,485.68 filled): TradingView fills at the quote when the order arrives, and so does TradeCraft, which asks the exchange for its book when the order comes.

What still differs in the money: limit and stop orders that wait trigger on the last trade, not on the bid and ask (TradeCraft has no stream of quotes); NSE symbols, which TradeCraft now refuses as TradingView does; the rate's source, by about 0.002 %; and Replay Trading's practice account, which counts every symbol in its own currency at 1x.

### 50.7 Futures point values and the account panel's head (2026-12-17, 14:55–15:05 UTC, same account and browser)

TradingView's paper ticket counts a futures contract at its multiplier: its "Tick value" is the price's tick times the point value, and "Trade value (10x)" is the price times the point value for one contract. Read on the ticket's Market tab, one contract each, nothing placed (beh):

| Symbol | Tick value (tick) | Trade value (10x) | Point value | TradeCraft |
|---|---|---|---|---|
| CME_MINI:ES1! | 12.50 USD (0.25) | 355,250.00 USD | 50 | 50 |
| CME_MINI:NQ1! | 5.00 USD (0.25) | 541,895.00 USD | 20 | 20 |
| CME_MINI:MES1! | 1.25 USD (0.25) | 35,680.00 USD | 5 | 5 |
| CME_MINI:MNQ1! | 0.5 USD (0.25) | 54,170.50 USD | 2 | 2 |
| NYMEX:CL1! | 10.00 USD (0.01) | 80,510.00 USD | 1,000 | 1,000 |
| COMEX:GC1! | 10.00 USD (0.1) | 368,930.00 USD | 100 | 100 |
| COMEX:SI1! | 25.00 USD (0.005) | 217,700.00 USD | 5,000 | 5,000 |
| CBOT_MINI:YM1! | 5.00 USD (1) | 243,460.00 USD | 5 | 5 |

TradeCraft now counts a futures contract's P&L, trade value, margin and percent commission at its point value, from a table of the CME, CBOT, NYMEX and COMEX roots (`internal/paper/money.go`), for its own `CME:ES1!` style ids, Yahoo's `ES=F` and TradingView's `CME_MINI:ES1!`. A contract whose root isn't in the table is refused, not counted as its price. Replay Trading counts its contracts at their point value too.

The Trading panel's head at 1280 × 800 (px): with Account margin and Available funds added, its six figures (about 520 px) don't fit between "Paper Trading" and Commission… and Reset account… in the panel's 875 px. TradingView's head is one line that scrolls sideways (50.3). TradeCraft's now puts them closer together when the room is short, and on a row of their own under the name when even that isn't enough, so that none is cut: at 1280 they take the second row.

### 50.8 The lines and the confirmations as built (2026-12-19; 50.4 items 6 to 8)

Built from 50.3's table, with no new look at tradingview.com. What is TradeCraft's own guess is marked (P).

| Part | TradeCraft now |
|---|---|
| Colours | buys and longs #2962ff, sells and shorts #f23645, take profit #089981, stop loss #ff9800, on both themes and whatever the chart's up and down colours are |
| Dashes | a position solid; a working order 8, 3, 1, 3; a take profit and a stop loss 1 on and 3 off; the projected market order keeps 2, 3 (P) |
| The box | 19 high, radius 4: the quantity (a short's with "−") in white on the line's colour, 6 at each side of the text (P), then the P&L or the name on the chart's background inside a 1 px outline of the colour. The P&L is in the up or down colour and in the account's currency ("−359.78 USD"); a working order reads "Buy limit", and with Profit and loss value off a position reads "Long" and a bracket "TP" or "SL" (P) |
| The tag on the scale | filled for a position and a bracket; an outline in the line's colour for a working order |
| A position's buttons | × and ⇅ as circles of the box's height in the line's colour, 4 apart, at the box's left, under the pointer only unless Settings › Trading shows controls always; ⇅ goes with "Reverse position button". The strokes are TradeCraft's own |
| An order's × | a cell 18 wide at the box's right end (P): TradingView's grip isn't drawn |
| Close position | the symbol, "Long 0.5 @ 37,550.00", Partial close with a Quantity field that starts at the whole position, Discard and Confirm. A quantity of 0, under 0 or above the position is refused in the dialog. A position whose quantity is no longer the one the dialog named is not touched at Confirm, here and in Reverse position |
| Reverse position | "Reverse BINANCE:BTCUSDT position?", the position, "One market order to sell 1." and, when it has them, that its take profit and stop loss are cancelled (the two last lines are TradeCraft's) |
| Cancel order | the symbol, "Buy Limit 1 @ 80.00", and for an entry with brackets "Its take profit and stop loss are cancelled with it." (TradeCraft's) |
| A dragged order | the line stays where it was dropped with ✓ and ↶ at the box's left in place of its ×; the brackets stay at their prices and their boxes count from the dropped price, also while it moves; ✓ sends one `modify` of the price, ↶ puts the line back; an order that fills or is cancelled meanwhile forgets the drop |
| One-click trading | off at first; on, the three dialogs don't open and a drop sends the `modify` |

Not built: the ticket turning into the order's modify form during a drag with its own Confirm and Discard (the ticket is item 9's), the hint about Shift dragging the group, and the TP and SL ghost tabs that are dragged out of a position's line (`modify_position`).

Today's browser version (`web/`) draws the same lines as an overlay on its chart, with the box, the buttons, the tag and the drag, and asks the same three questions from the lines and from its Paper trading tab. Its dashes are exact (a CSS gradient of 8, 3, 1, 3 and of 1, 3). Its replay account, which the page fills itself, has no reverse.

### 50.9 The alert's line, toast, list and log, measured to the pixel (2026-12-17, 19:43–22:06 UTC, same account and browser)

The same browser, profile and account as 50.2, at 1280 × 800 in the dark theme, on BINANCE:BTCUSDT at 1 minute near 46,000 USDT. Two alerts were made in Create alert › Create manually: Crossing 46,020.00, Every time, which fired seven times, and Crossing 46,144.41 at the last price, Once only, which fired within a second. Both were deleted at 22:06 UTC and the account holds none. The chart's plot was at (56, 42), 794 × 649, the price axis 80 wide right of it, and the side panel at x 934, 300 wide. **CSS** is `getBoundingClientRect` and `getComputedStyle`, **px** a screenshot's pixel. Positions inside a part are from that part's top left corner.

The line (px):

| Part | tradingview.com |
|---|---|
| The line | 1 px #dbdbdb, 5 on and 6 off, the first dash starting at the plot's left edge. It ends 2 px before the plot's right edge; then 1 px of background, and the arrow on the price axis |
| The arrow | 6 wide and 10 high, #dbdbdb, its flat side on the axis' first column and its point to the right, centred on the line's row (rows −5 to +4, the widest on the line's row) |
| The label, under the pointer | a box 20 high centred on the line's row and on the plot's middle (x 346 to 561 of 56 to 850 for "BTCUSDT Crossing 46,020.00", 216 wide): a 1 px #dbdbdb outline with corners of radius 4 round the plot's black, the text 12 px #dbdbdb starting 8 inside the outline, a 1 px #222222 divider 8 after the text, and a bin in the 25 px right of it. The crosshair's own horizontal line doesn't show through the box |
| The ring | a blue (#2962ff) ring about 9 across with a 1.5 px line, its middle 36.5 px left of the plot's right edge, on the line |
| The axis | the crosshair's tag and its ⊕ on the line's row |

The toast (CSS):

| Part | tradingview.com |
|---|---|
| The layer | the whole window with a padding of 42 at the top and 56 at the left, so the toasts start at the chart's left edge; a group of toasts has 8 at its sides |
| A toast alone | 400 × 109 at (64, 679): 8 right of the chart's left edge, its bottom 12 above the window's |
| The card | #131313, radius 12, a 1 px #222222 line, shadow `0 2px 4px rgba(0,0,0,0.4)` |
| The strip | at (4, 4), 46 × 101, radius 8 at its left corners; the icon 28 × 28 in #4dd0e1 at (13, 40.5). Its fill is #192628 (px), the card with about a tenth of the icon's colour over it |
| The title | "Alert on" 16/24 600 #b8b8b8 at (62, 17) |
| The chip | 4 right of the title, at y 18: 22 high, radius 30, #222222, padding 2 7 2 2; the logo 18 × 18 at 3 from its left, then 4, then the ticker 14/18 #b8b8b8 |
| The message | 14/18 #b8b8b8 at (62, 49): "BTCUSDT Crossing 46,020.00" |
| The link | "Edit alert" 14/18 #5b9cf6 at (62, 75); under the pointer a box of radius 4 that is 8 wider and 4 higher at each side |
| The time | 14/18 500 #8c8c8c, its right end 12 from the card's, at y 75: "02:47:04" |
| The × | a button 12 × 12 at (376, 18), with a box 20 × 20 of radius 6 round it under the pointer |
| Several | they lie on each other. The front one is 400 × 109 with its bottom 28 above the window's; the three under it are drawn 384, 369.2 and 355.6 wide, centred, their bottom edges 7.6, 14.8 and 21.3 lower; older ones aren't seen |
| The buttons over a pile | 24 above the front toast's top, 28 high, radius 14, #000000 with a 1 px #303030 line: at the toasts' right end a round × (28 × 28, icon 18), and 8 left of it "Show more" 14/18 #b8b8b8 (padding 0 7 0 11) with the count after it, 12/16 black in a white disc 16 across, 4 from the words. 112.2 wide with one figure |
| Spread | Show more turns into "Show less" and the toasts into a column, the newest lowest, 109 high and 8 apart (y 562, 445, 328 …), which scrolls; the buttons stay over the top one |
| Orders | the layer has a second group, `orders`, with the same two buttons |

The Alerts page (CSS, px):

| Part | tradingview.com |
|---|---|
| The buttons' row | 39 high with a 1 px #222222 line under it; buttons 38 × 38 with icons of 28: Create Alert at x 8, then from the right Options, the sort button and Search (x 178, 216, 254 of 300) |
| The search row | under the buttons' row, 40 high with a 1 px #222222 line under it: a field 296 × 34 at (2, 2.5), radius 8, a loupe 18 × 18 at (18, 11), the text 14/18 #a8a8a8 from x 42, and with text an × 18 × 18 at (264, 10.5) in #8c8c8c. With the focus a 2 px #2962ff ring 298 × 36 at (1, 1.5), radius 8. A search that finds nothing: "0 alerts" 14/18 #8c8c8c, 16 in and 8 down |
| An alert's row | 300 × 55 with a 1 px #222222 line; the description 14/18 at (16, 7.5) in a box 21 high; the logo 18 × 18 at (16, 28.5); the ticker 12/18 at x 38, then "•" in #8c8c8c, 5.67 wide with 6 at each side, then the state 12/18, then "•" and the time of the last fire in #8c8c8c: "Fri 18 Dec '26   02:33:24" |
| Its colours | Active: the text #b8b8b8, the state #089981. Stopped — Triggered: the description and the ticker #8c8c8c, the state #ff9800 |
| Under the pointer | the row #222222 from side to side, square; a box 90 × 22 at (204, 6) in the row's colour with three icons 18 × 18 in #8c8c8c at x 222, 248 and 274, y 8: Stop, Edit, Delete |
| The Log tab's count | a disc 14 × 14, radius 7, #f23645, 4 right of the word, with the count 10/14 500 in white |
| The rail's count | on the Alerts button (44 × 44): 16 × 16, radius 8, #f23645 at (24, 3), the count 12/16 in white |
| The log's buttons | Clear log (a broom) at x 8 and Mark all as read (two ticks) at x 46, Options at the right |
| A day's heading | 40 high: "DECEMBER 18", 11/16 #8c8c8c, capitals, letter spacing 0.4, 16 in and 16 down |
| A log entry | 300 × 56 with a 1 px #222222 line, #132042 while unread and black once read; the message 14/18 #b8b8b8 at (16, 8); the logo at (16, 29); the ticker 12/16 #b8b8b8 at (38, 30), "•" and the time 12/16 #8c8c8c ("02:47:04"). Under the pointer one button in a box 38 × 22 at its right |
| Delete this alert? | 480 wide; the title 20/24 600 at (40, 39); "Doing this will permanently delete your "BTCUSDT Crossing 46,020.00" alert." 16/24, 40 in; Cancel (73.9 × 34, radius 8, a 1 px #303030 line) and 13 right of it Delete (70.9 × 34, #f23645, white 16/24); a × 18 × 18 at the top right |

What TradeCraft draws now (`internal/desktop/chart/pricelines.go`, `internal/desktop/kit/toastcard.go`, `internal/desktop/shell/alertspage.go`, `alerttoast.go`, `alertlines.go`, `aldelete.go`, `alsaid.go`, `executions.go`):

- **The line** as measured: #dbdbdb until Settings › Alerts has another colour, 5/6 dashes, the arrow on the axis and no tag; under the pointer the box in the plot's middle with the bin, the ring and the price on the axis. The crosshair's horizontal line isn't drawn while the pointer is on an alert's line. Of several alert lines under the pointer only the nearest shows its label, and a press on a label or its bin is that alert's even where an order's line is within reach. The bin opens "Delete this alert?". The light theme's line is #242424 (P: not measured).
- **The toast** as measured, 8 right of the chart's left edge: the card, the strip, "Alert on", the chip, the message, Edit alert, the time and the ×; the pile with its three cards under the front one, Show more and Show less with the count, and the × that closes all. It stays until closed; Settings › Alerts › Automatically hide toasts, now off until set, closes one after 10 s (P: TradingView's box is ticked in 23.7 and its toast was still there after 108 s, so what its box does wasn't seen). The column shows the toasts the window has room for and doesn't scroll (P).
- **What an alert says**: without a message, its condition as TradingView writes it, "BTCUSDT Crossing 46,020.00", the number with thousands separators and two decimals at least, in the dialog's preview, the row, the line's label, the toast and the log. A log entry and a toast are worded from what the entry has of the fire, so an entry keeps its level after the alert is moved or deleted: the engine writes the conditions it fired on into the entry, and an entry from before it did is reworded from its text ("BINANCE:BTCUSDT 1m: close Crossing 46144.41 (price 46144.5)"), where only the symbol and interval, a condition's leading price and a number that ends a condition are touched. A log entry's second line ends with the price it fired at (P: TradingView's entry has the ticker and the time).
- **The list and the log** as measured: the rows' two lines, the states "Active", "Stopped — Triggered", "Stopped manually" (and "Stopped — Expired", "Stopped — Turned off", P) with the time of the last fire, the square fill and the three buttons under the pointer, the selected row in #142e61, Search with its row and "0 alerts", the two counts, Clear log and Mark all as read, the days' headings and the unread entries' fill. A row's menu has TradingView's rows (50.2). Deleting asks first, from the row's bin, the menu and the line's bin; Delete all inactive and Clear log ask too (P: TradingView's questions weren't seen). The time the log was last read is in the settings (`alerts.logReadAt`, written at the first start when they have none), so every window counts the same. `DELETE /api/alerts/log` empties the log, and an `alert-log` event empties it in every window and page.
- **A fill's toast** in the same frame (50.3): a tick in the up colour, "Market order executed on" (Limit, Stop, Take Profit, Stop Loss by the order) with the chip, then the side and the quantity as a tag in the side's colour, blue for a buy and red for a sell, and "at" the price with thousands separators. Its card is 83 high, without the link's row, and goes after 10 s (P: TradingView's order toast was read for its words in 50.3, not measured in px or timed).

Still different: the instruments' logos (a disc in one of eight colours with the ticker's first letter, where TradingView has the logo), the icons (TradeCraft's own alarm, pause, gear, bin, eraser and tick, not copied), the delete dialog's size (the kit's dialog, 380 wide with its own title size), no button on a log entry under the pointer, a dot of 3 px between a row's parts where TradingView's font draws "•", and the light theme, which wasn't measured.

### 50.10 The ticket and the account panel rebuilt on 50.3 (2026-12-19, TradeCraft only)

50.4's items 9 and 10. Nothing new was read on tradingview.com: the left column of 50.3 is the reference, and this records what TradeCraft now draws and where it still differs. Lengths are dp in the shell (`internal/desktop/shell/orderticket.go`, `tradingpanel.go`, `tkwidgets.go`), which is also the page at `/app`. Every figure of money comes from `internal/paper` (`Summary`, `ValueOf`, `CostOf`, `QtyFor`, `BalanceHistory`, `Trades`); `web/js/paper.js` has the same functions for today's browser version, checked against the engine's own answers (`internal/paper/testdata/ledger.json`).

| Part | TradeCraft now | Still differs from 50.3 |
|---|---|---|
| The ticket | 316 wide, content 282 at 17 in. Head 48: the symbol 14/600 and ×. Sell and Buy as one block 282 × 52, radius 6, the name 13 over the price 14/600, the chosen half tinted with its colour at 16 % (#f23645 sell, #2962ff buy) and its text in that colour; the spread 11 in a pill on the line between them, "last" where no source quotes. Tabs Market, Limit, Stop, 14, 30 high, a 2 line in the text colour under the chosen one | no logo, layout button or ⋯; no Order / DOM control; the chosen Sell half is tinted red, which 50.3 didn't look at |
| Its fields | Price (Limit and Stop) with "Ask − 1153", "Bid + 1" or "Last ± n" at the name's right, 13 muted; a tick is the last decimal the chart writes the symbol's prices with. Units with the margin beside it ("22,878.44 USD"). A slider with a mark at each quarter and the figure "23%", the margin and the commission over the available funds. The grey box (radius 6, 12 in): "Trade value (2x)" and "Available margin", 13, amounts with an 11 "USD"; none at 1x. Exits: a 38 × 20 switch each, the value, and "75 ticks" beside the name. Time in force for Limit and Stop: Week at first, Day (to the session's close), Month, Good till cancelled. Risk/Reward "1 : 3" with both exits. The button 282 × 56, radius 8, #2962ff or #f23645, "Buy" 16 over "1 BTCUSDT @ 45,802.15 LIMIT" 13, white, at the ticket's bottom with the fields scrolling over it | no ⇄ beside a field; the exits' unit is one select for both (Price, Ticks, Money, %) and not a ▾ on each; no "+ Add level"; Units isn't "Shares" for a stock; the margin has thousands separators; a commission and the currency's rate with its age are two lines TradingView doesn't have |
| Its defaults | Units 1; Limit and Stop at the ask for a buy and the bid for a sell when a quote is at hand as the ticket opens, else at the last price; a switched-on take profit 75 ticks from the entry and a stop loss 25; a sell stop at or above the bid, or a buy stop at or under the ask, greys the button | — |
| After an order | grey "Start creating order" until a field changes; a press on it does the same | — |
| The account panel's head | 44 high: the account as an outlined pill 28 high ("Paper Trading" 14/600, "100,000.00 USD" 13 muted), then Unrealized PnL, Realized PnL, Equity, Account margin, Available funds, Margin buffer "100.00%", each a 13 muted name and a 13/600 figure, 20 apart; an eye that turns every figure into dots; Commission… and Reset account… at the right | no ▾ on the pill (its two dialogs are the buttons at the right); figures that don't fit beside the pill go to rows of 30 under it and don't scroll (50.7): at 1280 × 800 two are beside the pill and four under |
| Its tabs | pills 28 high, 14, the chosen one in the inverted fill: Positions, Orders, Order history, Balance history, Trade history, with a count on Positions and Orders when they have rows; Close all positions or Cancel all orders at the right, each behind a Discard / Confirm dialog | no Activity log, no Analytics, no "All" filter on the orders, no download button |
| Positions' columns | Symbol, Side (Long #2962ff, Short #f23645), Quantity, Avg fill price, Take profit, Stop loss, Last price, Unrealized PnL ("−19.06 USD"), Unrealized PnL %, Trade value, Market value, Leverage ("2x"), Margin; reverse and × at the row's right, which stay in reach when the table is moved sideways; rows 48, 14 | no logo or chip on the symbol, no Expiration date, no column picker, no edit pencil; the head row is the kit's 28, not 36 |
| Orders' columns | Symbol, Side, Type (Limit, Stop, Stop Loss, Take Profit), Quantity, Limit price, Stop price, Take profit, Stop loss, Status (Working, Inactive for an exit whose entry hasn't filled), Placing time in the chart's zone, Order ID, Expiry, Leverage, Margin; edit and × | no Fill price, Instruction or Level ID |
| History | Order history: Symbol, Side, Type, Quantity, Fill price, Status (Filled, Cancelled), Commission, Realized PnL, Closing time, Order ID, Note. Balance history: Time, Balance before, Balance after, Realized PnL, Action with TradingView's sentence, 11, on up to three lines of the row. Trade history: Symbol, Side LONG or SHORT, Exit over Entry, their times, order ids and prices, Size "1" over "45.76 K USD", Net PnL, Return "−0.04%" | a position closed from its row or its line has no exit order id (the engine makes no order of a close); a history of fills from before this version has no order ids; the histories reach back as far as the account's last 500 entries |

The engine gained what these needed: an order's expiry, cancelled unfilled at the first price at or after it; on each fill the order's id, how much of it closed a position and the balance after it; the margin buffer; a position's trade value and P&L percent. After review (2026-12-19): the slider and the ticket's percent count the margin and the commission together, the figure an order is checked against, so the slider's end is an order the account takes with any commission. A trade's Net PnL has its exit's commission and its share of the entry's; a fill that reverses a position keeps the closing part of its commission (`closeFee`), the rest being the new position's, so the trades add up to Realized PnL (0.1 %, USDT 0.99884: buy 1 at 40,000, sell 2 at 41,000, buy 1 at 40,500 is 917.93 and 418.01 USD). A profit realized without a rate gets a Balance history row when the rate comes ("Conversion of 100.000000 USDT realized without a rate, rate: 0.999000") and its trade is then in dollars. Time in force: Day ends at the regular session's close where the hours are known, Month is a calendar month; an order past its time reads Expired in the Orders tab until its symbol's next price cancels it; TradingView's own Day and Month weren't measured.

`TestTheBalanceHistoryIsTradingViews` and `TestTheTradeHistoryIsTradingViews` run 50.1's trades through it: the four closes read −18.94, +7.61, +26.19 and −0.83 USD with balances 99,981.06, 99,988.67, 100,014.86 and 100,014.03, and the first sentence is TradingView's to the letter.

## 51. Paper trading: a position's exits, the forms, the Activity log and Analytics (2026-12-19, 16:07–16:14 UTC, tradingview.com, Basic plan, dark theme)

The same browser profile and account as section 50, at 1600 × 1000, BINANCE:BTCUSDT at 1 minute near 47,200 USDT. Paper Trading was connected, and paper orders were placed, changed and cancelled; nothing else of the account was touched. What was done: a market buy of 0.01 (filled at 47,183.01), a take profit dragged out of the position's line, the position's form used to set a take profit at 47,300.00 and a stop loss at 47,168.52 (`modify_position`), a limit buy of 0.01 at 47,160.00 with a take profit at 47,240.00 and a stop loss at 47,120.00, its line dragged and the drag discarded, the order cancelled, and the position closed (47,234.68). The account was left with no position and no working order, balance 100,014.16 USD. Non-GET requests to tradingview.com other than those of `papertrading*.tradingview.com/trading/` were blocked. **CSS** is `getBoundingClientRect` and `getComputedStyle`; **px** a screenshot's pixel; **beh** a click, a drag or a typed value; **api** the body of a request or an answer of `papertrading-free.tradingview.com/trading/`.

### 51.1 The ghost tabs of a position's line (px, beh)

| Part | tradingview.com |
|---|---|
| When they show | while the pointer is on the position's line or its box: a tab "TP" over the box and "SL" under it, with the × and ⇅ circles at the box's left. A position that has a take profit has no TP tab, and one with a stop loss no SL tab |
| A tab | about 42 × 19, its left at the box's left, 6 from the box; a 1 px grey outline (the muted text colour) on the chart's background, its right end a point; inside it a grip of two columns of three dots and the name in the same grey, in the axis' font |
| The same tabs | also at the box of the market order that the open ticket projects ("0.2 \| Market") |
| Dragging one | the tab goes and a line follows the pointer at an unrounded price (47,246.00 here): green, dash and dot, with a box "0.01 \| +0.63 USD" in a green outline with a grip and a pointed right end, an outlined tag on the scale, and a band tinted green between the entry and the line. The ticket doesn't change while the pointer holds it |
| Dropped | the line stays; a "−" circle at its box's left takes it away again; the position's line has ↶ (outlined) and ✓ (filled) at its box's left in place of × and ⇅; the SL tab stays under the box; the ticket is the position's form (51.2). Nothing is sent |
| After Confirm | one `modify_position` (api): `{"symbol":"BINANCE:BTCUSDT","sl":47168.52,"tp":47300}`, both levels in one request, answered with the two orders' ids. The toasts "Take Profit order placed on …" and "Stop Loss order placed on …"; the lines keep their dash and dot, in green and in orange, each with a "−" circle and a grip on its row; the ticket is the new-order ticket again |

### 51.2 The position's form in the ticket (CSS, beh)

| Part | tradingview.com |
|---|---|
| Head | the logo and "BTCUSDT", ⋯, ×; under it "Long 0.01 @ 47,183.01" (13 px, muted); a line across |
| Exits | "Exits" (14/600); "Take profit price ▾" with its switch on, the field "47246.00", ⇄, and "6299 ticks" (from the entry: (47,246.00 − 47,183.01) / 0.01); "Stop loss price ▾" off, greyed, "47182.76" and "25 ticks" (25 ticks under the entry, whatever the price is) |
| Under them | a grey box "Trade value (2x)  471.45 USD"; with both exits on, "+ Add level" |
| The buttons | Confirm 282 × 40, #2962ff, radius 8, 16 px white; 8 under it Discard, the same size, a 1 px #303030 outline. They are under the fields, not at the ticket's bottom |
| A take profit under the price | 47,100 typed with the bid at 47,182: the field is outlined in red, a tooltip over it says **"Take profit must be above current bid."**, the ticks read "−8301 ticks", Confirm and the line's ✓ are grey |
| A stop loss over the price | 47,300 typed with the bid at 47,194: **"Stop loss must be below current bid."**; its line has a red "!" circle; the box reads "+1.17 USD", what it would make from the entry |
| A stop loss over the entry | 47,194.12 with the entry at 47,183.01 and the bid at 47,194.13: taken, no message. The check is against the bid and not the entry |
| At the bid exactly | not settled: the bid moved between the typing and the reading. The check runs when the field changes, not when the price does |

A short wasn't opened: its messages weren't read. TradeCraft takes them as the same with "below" and "above" exchanged, against the ask (P).

### 51.3 An order's form while its line is dragged (CSS, px, beh)

| Part | tradingview.com |
|---|---|
| The order's box | "0.01 \| Buy limit" in a blue outline with a pointed right end; under the pointer a grip (two columns of three dots, white on a blue cell) at its left and a "−" circle left of it that cancels |
| While it is dragged | the ticket turns into the order's form at once: head "BTCUSDT, order 3962690…" (cut with an ellipsis), under it "Buy Limit 0.01 @ 47,162.27" (the price the line had when the form opened; it didn't follow the pointer), then Price with "Ask − 5762", Units with the margin, the slider, the grey box, Exits with both switches on (47240.00 "6721 ticks", 47120.00 "5279 ticks"), Risk/Reward "1.27", "+ Add level", Confirm and Discard as in 51.2. The other lines of the chart are dimmed |
| Dropped | the line has ↶ and ✓ at its box's left; the take profit and stop loss stay at their prices |
| The hint | a blue (#2962ff) box at the chart's bottom middle, white 14 px: "Hold the Shift key to drag the entire group", with a ×. It was there after the drop and stayed until it was closed |
| Discard | the line is back at 47,160.00 and the ticket is the new-order ticket. Nothing was sent |
| Cancel | the "−" circle: `cancel` with the order's id; the log has "successfully cancelled" for the entry and for each of its two brackets |

### 51.4 The Activity log's sentences (api: `get_journal`)

Each entry is `{ msg, id, time }`, the time in seconds; the tab shows Time ("2026-12-17 19:21:10", the chart's zone) and Text in rows of 48, a long text on two lines. In the tab: Time 403 wide, Text 680, the head 36 high, 14 px.

| What was done | The log, oldest first |
|---|---|
| A market order | "Call to place market order to buy 0.01 units of symbol BINANCE:BTCUSDT " (with a space at its end), then "Order 3962686230 for symbol BINANCE:BTCUSDT has been executed at price 47183.01 for 0.01 units". A market order has no "successfully placed" line |
| A limit order with exits | "Call to place limit order to buy 0.01 units of symbol BINANCE:BTCUSDT at price 47160.00 with SL 47120.00 and TP 47240.00", then "Order 3962690900 successfully placed" and the same for each bracket (…901, …902) |
| A stop order | "Call to place stop order to sell 0.2 units of symbol BINANCE:BTCUSDT at price 45766.33 " |
| An order moved | "Modified order 3953381161 for symbol BINANCE:BTCUSDT with price 45791.65 for 1 units with SL 45780.00 and TP 45900.00", then "Order 3953381161 modification confirmed" |
| A position's exits | "Modify position for symbol BINANCE:BTCUSDT with SL 47168.52 and TP 47300.00" (with one level only: "… with TP 45963.75"), then "Order … successfully placed" for each |
| A cancel | "Order 3962690900 successfully cancelled", and one line for each of its brackets |
| A position closed | "Call to place market order to sell 0.01 units of symbol BINANCE:BTCUSDT ", "Order … successfully cancelled" for its stop loss and for its take profit, then the market order's "has been executed" line. A close is a market order with an id |

Prices are written with the symbol's decimals ("47160.00").

### 51.5 Analytics (CSS, px; the figures checked against the account's seven trades)

| Part | tradingview.com |
|---|---|
| The four figures | on one row, a quarter of the width each (x 76, 389, 673, 954 in a body 1,180 wide): the name 14/18 400 and 23 under its top the figure 16/24 500. "Profitable trades" 42.86% and, 8 on, 3/7; "Profit factor" 1.666; "Expectancy" 1.95 with a small "USD"; "Average R:R" 2.22 |
| What they are | the account's seven round trips made −18.94, +7.61, +26.19, −0.83, −0.57, −0.15 and +0.34 USD. Profitable trades is the wins over all (3/7). Profit factor is what the wins made over what the losses lost: 34.14 / 20.49 = 1.666. Expectancy is the mean: 13.65 / 7 = 1.95. Average R:R is the average win over the average loss: 11.38 / 5.12 = 2.22 |
| Performance | "Performance" 16/24 600, 67 under the names' top; 36 under it a legend, a blue dot, "Cumulative PnL" 13/18 and "+13.64" in blue |
| The curve | a smooth blue line through a dot for each trade, 60 px from one trade to the next whatever the time between them (trades of 12:30 to 13:51 are evenly spaced), the first 29 from the plot's left; the area under it filled blue, fading downwards, to the plot's bottom; dotted lines across at each value of the axis and a whole one at 0; the values at the right, every 2.50 here, and the last sum as a blue tag "13.64" |

### 51.6 What TradeCraft builds from this (2026-12-19)

In the shell (`internal/desktop/shell/trexits.go`, `trpanel.go`; the chart's part in `internal/desktop/chart/tradelines.go`), which is also the page at `/app`. The money and the checks are `internal/paper`'s (`SetExitsAt`, `CheckExits`, `CheckModify`, `MoveGroupAt`, `ActivityLog`, `Analytics`); `web/js/paper.js` has `activityLog` and `analytics` with the same answers (`internal/paper/testdata/ledger.json`).

| Part | TradeCraft now | Still differs |
|---|---|---|
| The ghost tabs | TP over the box and SL under it for the exit the position lacks, the box's height, 6 from it, their left at the box's left, a grey outline with a pointed right end, a grip and the name; they show while the pointer is on the line's row, or between the two tabs at the box | not at the projected market order's box |
| Dragging one | a dotted line in the exit's colour follows the pointer, with the quantity and what it would make from the entry; dropped, it stays, with a grip and an × that takes it away; the position's line has ✓ and ↶; the ticket is the position's form | no tinted band between the entry and the line; the line is dotted as a working exit's, not dash and dot; the box isn't an outline with a point; the ↶ isn't outlined |
| The position's form | the symbol over "Long 0.01 @ 47,183.01", Exits with a switch, the price and the ticks from the entry for each ("6299 ticks", "−8301 ticks" on the wrong side), a switched-on exit starting 75 and 25 ticks from the entry, the grey box "Trade value (2x)", Confirm and Discard 282 × 40 under the fields. A pencil in the position's row opens it too | no logo, ⋯ or ⇄; the exits are prices only; no "+ Add level" |
| The check | the engine's, in TradingView's words without the full stop, as a line in red over the buttons with Confirm grey: "Take profit must be above current bid", "Stop loss must be below current bid", for a short "… below current ask" and "… above current ask", and "the last price" where no source quotes. A level equal to the price is refused. The same check refuses a drag of a working exit to such a level, which used to fill it at once | the field isn't outlined in red and the line has no "!" |
| What Confirm sends | one `POST /api/paper/positions/{symbol}/exits` with both levels: a new level is an order for the whole position, one that is there is moved and made the position's size, one left out is cancelled, and the two cancel each other. A position with several exits of a kind keeps the first and loses the others (P: TradingView's own handling of several levels wasn't measured). Nothing fills | — |
| An order's form | "BTCUSDT, order o1" over the order as it works now ("Buy Limit 1 @ 45,791.65"), Price, Units, the slider and the grey box, Confirm and Discard. An open ticket turns into it when the line first moves, a closed one opens on the drop. Its Confirm and the line's ✓ are one confirmation: one `PATCH`, with the quantity when that was changed too. A price typed in it moves the line. Discard, Esc and the ↶ give the ticket back as it was | the form has no Exits (the order's take profit and stop loss are moved by their lines); its buttons are at the ticket's bottom; the other lines aren't dimmed; the line under the head is the order's working price, not the price the line had when the form opened |
| The order's box | a grip of two columns of three dots in a cell at the box's left, shown as the × is | the box is still a filled quantity cell and a square end, not an outline with a point; the × is in the box, not a "−" circle at its left |
| Shift | an entry's take profit and stop loss move with it by as much, while it is dragged and in one change (`POST /api/paper/orders/{id}/group`) | TradingView's own group drag wasn't tried |
| The hint | "Hold the Shift key to drag the entire group", once, as a toast after an entry with brackets was dropped without Shift | a toast at the window's corner, not a blue box at the chart's bottom |
| The Activity log | Time and Text, rows of 48, newest first, in TradingView's sentences; the engine keeps the last 500 lines, and reads the fills from before it kept them from the history | prices are written with the decimals they have ("47160", not "47160.00"); a market order's line has no space at its end; an expiry reads "Order o1 expired: its time in force ended" (TradingView's wasn't seen) |
| Analytics | the four figures with TradingView's decimals, "Performance", the legend, and the Cumulative PnL as a smooth line through a dot for each trade, 60 apart and 29 from the left (closer when they don't fit), the area under it, the dotted lines, the whole line at 0 and the last sum's tag. A ratio with nothing to divide by is "—". A trade that waits for a rate is left out and counted in a line under the legend | no settings or full-screen buttons on the chart; the tab scrolls when the panel is lower than 360 |
| Shares | the ticket's quantity is "Shares" for a stock (a US, Indian or Yahoo share) and "Units" otherwise | no ▾ beside it |

A live position in a symbol the paper account doesn't trade (NSE) has no ⇅ on its line, and an order on it that is filled for less than it asked, because only what is held can be closed, says so in its fill's note and in the log: "Order o1 filled 1 of 2: the rest cancelled, Non-tradable symbol" (TradeCraft's words).

Not built: "+ Add level" (several take profits and stop losses for parts of one order), in the ticket and in the position's form.

## 52. The Strategy Tester on futures, from TradingView's documentation (2026-12-21, 13:10–13:25 UTC)

Not measured on screen: the signed-in profile (`tradecraft-signed-in`) had been signed out (no `sessionid`, the user "Guest"), and a signed-out chart (`CME_MINI_EOD:ES1!`) asks for a free account before it adds a strategy. The answers are TradingView's Pine Script documentation (Concepts › Strategies; FAQ › Strategies) and Help Center ("Strategy properties", "How to simulate trading with leverage in Pine Script"). Each still wants a look at the report signed in.

| Question | TradingView, as its documentation says | TradeCraft (`internal/backtest`, `web/lib/backtest.js`) |
|---|---|---|
| A trade's P&L | price move × `syminfo.pointvalue` × quantity: 10 points on one ES contract is 500 USD, on CL × 1,000 | the same, from `paper`'s table of point values |
| A contract's value | "the chart price multiplied by the syminfo.pointvalue" | the list's Size value and an order's size are qty × price × point value |
| Percent-of-equity size | of the equity, "subject to constraints due to the minimum tradable quantities for the symbol", quantities truncated; too little capital for one contract is the first cause the FAQ gives for "no trades" | truncated to whole contracts on a futures symbol; an entry under one isn't filled and is counted (`stats.unfilled`, and the report says so). Shares keep fractional sizes, as before (TradingView trades whole shares: not changed here) |
| Percent commission | "applied on both entries and exits", a percentage of each order's value | the same, on the notional |
| Currency | the default base currency is the symbol's, "and there is no currency conversion" | every figure in the symbol's currency, converting nothing |
| Margin | 100 % by default; a margin call when the equity falls to the margin required, price × point value × size × margin % | not modelled |
