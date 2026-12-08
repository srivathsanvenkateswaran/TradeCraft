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
| Third pass | 2026-12-07, 17:33–17:41 UTC, same browser and viewport, not signed in, dark and then light (switched with `?theme=` in the URL and put back to dark): the widget kit's gallery beside the same elements here. Section 13 has what it measured and what still differs. The screenshots aren't kept in the repository. |
| Second pass | 2026-12-07, 17:01–17:04 UTC, same browser and viewport, dark theme, not signed in: the crosshair, and a dialog's buttons under the pointer and pressed. The pixel rows of "Colours" were sampled then from the first pass's screenshots, which aren't kept in the repository. |
| Third pass | 2026-12-07, 17:57–18:05 UTC, same browser, 1440 × 900, `?symbol=BINANCE:BTCUSDT` on 1D, not signed in, both themes: area and baseline charts, the last-price line, the disabled Undo and Redo buttons, and the grid and the crosshair at device pixel ratio 2 (set through the browser's device emulation). The theme and the chart type were put back to dark and candles. |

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
| TooltipBg | a tooltip's body | `tooltip-bg`; px | #222222 | #303030 |
| TooltipText | a tooltip's text | `common-tooltip-text` | #f2f2f2 | #f2f2f2 |
| TooltipKey | the box of a key in a tooltip, and the line between the name and the keys | computed style of `common-tooltip__hotkey-button` and of the block's `::before` | #636363 | #636363 |
| Scrim | the layer over the page behind symbol search and the Indicators dialog. Indicator settings, Go to and the change-interval box have none | `other-modal-background` | rgba(209, 209, 209, 0.3) | rgba(26, 26, 26, 0.4) |
| Legend | the legend's title and its "O", "H", "L", "C" labels | px | #000000 | #dbdbdb |
| Crosshair | the crosshair's dashed lines, 1 px wide | px at device pixel ratio 2 (dark): opaque #9c9c9c, 2 device pixels wide, which is `text-tertiary`. At ratio 1 it lies between pixel rows and shows half on two rows: #cdcdcd over white, #4e4e4e over black | #9c9c9c | #9c9c9c |
| CrosshairLabel | the fill of the crosshair's price and time labels; their text is white | px | #000000 | #303030 |
| ShadowAlpha | a menu's and a dialog's `box-shadow`, the layer `0 3px 9px`: #ebebeb / #000, as an alpha of black over the page | computed style | 0.08 | 1 |
| ShadowEdgeAlpha | the same shadow's layer `0 0 2px`: #dbdbdb / #000, as an alpha of black over the page | computed style | 0.14 | 1 |
| BaselineMiddle | the base line of a baseline chart, in the middle of the plot, 1 px, dotted one pixel in five | px: half of it on two rows at ratio 1, #c5c5c5 over white and #464646 over black | #8c8c8c | #8c8c8c |
| PercentBase | the line at the price that the Percent and Indexed to 100 scales measure from, 1 px and solid | (P): not seen; BaselineMiddle's grey | #8c8c8c | #8c8c8c |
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

Not measured: a danger button and a toast (see the proposed list), the line of the Percent and Indexed scales (PercentBase), a baseline chart whose base isn't in the middle of the plot, and whether the volume is drawn over the series' line and bars or under them (the app draws it over them and under the overlays, the order of the browser UI's `web/js/chart.js`).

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

**Buttons in dialogs** (CSS): height 34px, radius 8px, padding 0 11px, label 16px/24px (the button element itself says 14px; its label span has its own size, see 13.1).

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

---

## 3. Symbol search dialog

Opened by the symbol button or by typing any letter on the chart (beh: pressing "m" opened it with "m" in the field and results for M already listed).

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

---

## 4. Change-interval box and interval menu

### 4.1 Box opened by typing a digit on the chart

| Part | Measure | Seen |
|---|---|---|
| Dialog | 273×193 at 584,354 (centre of the chart area), padding 40px, radius 20px, dialog surface | CSS |
| Scrim | none (chart stays undimmed) | px |
| Title | "Change interval", 700 20px/28px, with an 18px info icon (#707070 light) after it | CSS |
| Field | large field 193×48, radius 8px, centred 16px/24px text, focus ring 2px #2962ff | CSS, px |
| Hint under the field | the parsed interval in words ("5 minutes"), 12px/18px, #8c8c8c / #707070 | CSS |
| Error | invalid input ("5Z") turns the ring #f23645 and the hint into "Not applicable" in #f23645 | beh, px |
| Input | letters upper-case as typed | beh |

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
| Current symbol row | 2px outline, about 4px radius, #8c8c8c / #222, no fill (px) |
| Selected row (right-click or multi-select) | fill #142e61 token / #bbd9fb measured |
| Details pane | split handle 5px at y 470 (page colour); symbol header 600 14px; description 12px/22px; price 600 28px/36px with "USD" 12px/16px; "Market open" 13px/18px #089981; labels 12px/16px #707070 / #8c8c8c |
| Resizing | handle exists (5px between watchlist and details); dragging not tried; panel width drag not tried |

### 6.2 Row context menu (beh, right-click on TSLA)

252 wide. Rows 32px: Flag/Unflag TSLA (shortcut ⌥ ↵) · a 28px row of flag colours · separator · Add TSLA to watchlist · Add TSLA to compare · Add note for TSLA · separator · Add section · Add symbol.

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
| Collapse chevron | "Hide indicator legend": 29×21 box at 65,139, radius 3px, 1px border #303030 / #dbdbdb, fill pane colour at 80% | CSS |

---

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
| %, log, auto | not in the bottom bar. Two 20×22 buttons "A" (Auto) and "L" (Logarithmic) sit at the bottom of the price scale (x 1038 and 1062, y 807): radius 4px, 1px border, on = filled #f2f2f2 text #000 (dark) / #222 text #fff (light), off = border #464646 (dark) / #ebebeb (light). No percent button was shown. | CSS |
| Bottom panel tabs | none on this layout (bottom area 0 px tall) | CSS |

Go-to dialog (beh): 302×565, radius 20px; title "Go to" 600 20px; tabs Date / Custom range; date field 150×34 + time field 64 wide (disabled, #f2f2f2); month header with prev/next 34×34 buttons radius 8px; weekday labels 14px #707070; day cells 34×34 radius 8px, today filled #222 with #fff text (light); future days #b8b8b8; footer Cancel and Go to.

---

## 10. Right-click menus

All use the menu surface of §1.4. Rows 32px tall (plain text menus and selects in the app have 32 dp rows after these; the chart-type menu's rows with icons are 40px, §5), full menu width (no side inset, radius 0), hover fill #222 / #f2f2f2 with text #c9c9c9 (dark). A 28px check/icon column starts at x+8 and the label at x+40. Shortcut hints 12px, #636363 / #9c9c9c, right-aligned. Separators 1px #303030 / #ebebeb with 6px margin above and below.

| Menu | Rows in order (separators as "—") | Width |
|---|---|---|
| Chart pane | Copy price 184.88 · Paste (⌘ V) — Add alert on AAPL at 184.88… (⌥ A) · Buy 1 AAPL @ 184.88 limit (⌥ ⇧ B) · Sell 1 AAPL @ 184.88 stop · Add order on AAPL at 184.88… (⇧ T) — Lock vertical cursor line by time — Table view · Object tree — Remove 1 indicator — Settings… | 296 |
| Price scale | ✓ Auto (fits data to screen) · Lock price to bar ratio (value "3.3368" as hint) · Scale price chart only · Invert scale (⌥ I) — ✓ Regular · Percent (⌥ P) · Indexed to 100 · Logarithmic (⌥ L) — Move scale to left — Labels › · Lines › · ✓ Plus button — More settings… (gear icon) | 255 |
| Time scale | Time zone › · Session breaks — More settings… | 162 |

---

## 11. Left drawing toolbar (brief; full spec in `tradingview-drawing-tools.md`)

| Part | Measure |
|---|---|
| Column | x 0, y 42, 52 wide, pane colour; 4px gap to the chart |
| Buttons | 52×38 hit area, 28px icon; group buttons have an 11×34 flyout arrow strip at x 41, radius 4 0 0 4, whose chevron is 4×7 and animates `transform 0.5s cubic-bezier(0.175,0.885,0.32,1.275)` |
| Flyout | opens at x 53 next to the button, 283 wide, menu surface (§1.4); section headers 11px uppercase 0.4px; shortcut hints 12px/16px #707070 (light) |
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

---

## 13. The widget kit beside tradingview.com

Each page of the kit's gallery (`go run ./cmd/tradecraft-desktop -gallery`, golden images in `internal/desktop/kit/testdata/golden`) was put beside the same kind of element here in both themes: a top-bar button and its tooltip, the chart-type and interval menus, the chart's right-click menu, the indicator settings of Volume, a text field at rest and with the focus, and symbol search's results. The browser draws at device pixel ratio 1, so the kit's 1× images were compared pixel for pixel and its 2× images against the same lengths doubled.

### 13.1 Measured in this pass (CSS unless marked px)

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

### 13.2 What the kit now takes from this

Bar buttons (34 dp box, radius 6, 28 dp icon box, 14 sp label, paddings as in section 2); dialog buttons (16 sp label, 12 dp at the sides) and the select's chevron; the dialog's title, close button and foot at the places above; round ends of the tab lines; menus (14 sp labels, 12 sp shortcuts, text 14 dp from the card's edge, 24 dp headers with 0.4 px letter spacing, lines as wide as the rows); tooltips (key boxes, the line before them, the ear).

Since the closing fixes of the kit's pull request, the size a widget has without being told (`kit.Size`, zero value `Regular`) is the measured one: a button, a select and a text field of 34 dp with corners of 8 dp (1.5); the search field of 40 dp and the change-interval field of 48 dp with 16 sp text (1.5, 4.1) as `Search` and `Tall`; a list's rows of 32 dp with corners of 8 dp and names in 14 sp (8.1); a table's rows of 30 dp and a line, under a header of 28 dp with titles in 14 sp (6.1). A text field has no fill (1.5). A top-bar button that is on has the AccentSoft fill ("Colours"). A menu's row can have the interval menu's star or the main menu's switch at its right, and the switch is a widget too (1.5; the star's and the main menu's measures are in the shell's part of this file). A dialog can be without a scrim, as indicator settings, Go to and the change-interval box are (the Scrim row of "Colours").

### 13.3 What still differs, and why

| Difference | Reason |
|---|---|
| The font: Inter everywhere; tradingview.com uses the system's (San Francisco on a Mac). Inter's letters are a little wider and read heavier on the dark theme | The app bundles one font so that it looks the same on every system (the design's decision 2) |
| Icons are the app's own drawings | Nothing is traced from TradingView |
| A top-bar icon is drawn at 18 dp in its 28 dp box: the glyph is about 13.5 dp where TradingView's is about 19 | The kit's icons are drawn in a box of 24 with a line of 1.6, which is 2 px at 28 dp. Icons in a box of 28 with a line of 1 are needed; `icons` already allows that form |
| The gallery's menu rows show the same zigzag icon with 2 px lines | The same: a 24-box drawing at 28 dp. The chart types and the drawing tools get their own 28-box icons with their menus |
| A dialog's close cross is 9 dp wide where TradingView's is about 13 | The same |
| Forms have the field's name above it in 11 sp muted text, two fields in a row; TradingView has one input in a row with its name at the left in 14 px | `Field` and `Grid` are the browser UI's form. Only a dialog with one input was seen; the form is settled with the indicator settings, which need a dialog with several inputs measured first |
| The chart's right-click menu is a second kind of menu (fills and lines from edge to edge, keys with spaces in a darker grey); the kit has one kind | Right-click menus come in stage 2 |
| Symbol search's hovered row is #1e1e1e on the dark card and 12 px inside the card's edges; the kit's list rows use `Hover` (#222222) over the list's whole width | The dark value is a translucent fill over glass; the row's shape belongs to the symbol search dialog |
| Dark dialogs and menus are opaque; TradingView's are glass with a blur | As in "Colours": Gio has no backdrop blur |
| No checkbox or chip in the kit | No task of this pull request needs them |
| (P) `Compact` buttons, selects and fields of 28 dp with corners of 4 dp and 13 sp text, and `Mini` buttons of 24 dp | The browser UI's sizes (`web/css/app.css`). Nothing of these sizes was measured here; they stay for the places that have no room for 34 dp |
| (P) A text field's text is 10 dp from its edge at 34 dp and 13 dp in the search field | Only the change-interval field's 8 dp was measured (4.1). Symbol search's field has a magnifier before its text and the Indicators dialog's wasn't read |
| (P) A list's row has 10 dp at its sides, a meta text at its right 10 dp from the name, and a group's heading 4 dp above the row's bottom | The Indicators dialog's rows have padding 0 16 0 4 around a star at their left, which the kit's rows don't have; its group headings weren't measured |
| (P) A table's cells have 8 dp at their sides, and a sorted column's arrow is 3 dp after its title | The watchlist's columns were measured by where they end, and its sort mark wasn't seen |
| (P) A switch that is off in the dark theme has a #636363 track, and a disabled switch its track at half opacity | Neither was seen ("Not seen") |
| A switch's thumb is at its place at once; TradingView's takes 0.25 s | The kit animates nothing but a tooltip's fade |
| (P) A menu's row keeps 24 dp between its label and its star, its switch or its shortcut; a tick is 18 dp with 6 dp after it; a menu hangs 4 dp from its button unless its caller says otherwise; a long menu shows a 4 dp mark while it scrolls | The chart-type menu's 24 dp before its help mark is the nearest measure. The help mark itself, and a section's fold chevron in the interval menu, aren't in the kit |
| (P) Tooltip: the next one shows at once within 300 ms of the last; a description is at most 240 dp wide, in 70% of the text's colour; 4 dp from the window's edge at least | TradingView's tooltips have one line (see the row on descriptions), and the warm time wasn't timed |
| (P) A dialog in a small window is at most 94% of its width (96% for a wide one) and 78% of its height, and 20 dp are over its foot | The browser UI's rule. Symbol search's own rule is in the shell's part of this file; the kit's `Dialog` wasn't put in a small window beside TradingView's |
| Toast | TradingView showed none; the kit keeps its own card |
| A tooltip's description lines (the kit's second line) | TradingView's tooltips have one line; the description is the app's own |
| (P) Segment, Tab, Toggle and Ghost buttons | They are the browser UI's and have no counterpart that was measured here |

---

## Not seen

- Toast notifications.
- Rendered hover state of an input field (only the token).
- Toggle "off" in the dark theme.
- Keyboard focus ring on toolbar buttons.
- A rendered scrollbar thumb (scrollbars are overlay and appear only while scrolling; tokens in §1.2).
- Favourites in the Indicators dialog and interval favourites beyond the current one (needs a signed-in account).
- Whether seconds/tick intervals and Volume footprint / TPO need a paid plan (not clicked).
- Panel resizing by drag.
