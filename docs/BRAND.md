# TradeCraft brand

TradeCraft is a workbench: a dense tool someone looks at for hours. The chrome is warm and
quiet, numbers are set in mono so they line up, and one brass accent marks what is selected or
about to happen. Colour belongs to the data first.

The tokens live in `web/css/app.css` (`:root`, `[data-theme="dark"]`, `[data-theme="light"]`).
Canvases and chart series read them through `palette()` in `web/lib/look.js`. Change a value in
the stylesheet and here together.

## Name and wordmark

- Written **TradeCraft**: one word, capital T and C. Never "Trade Craft", "Tradecraft" or "TC".
- Wordmark: IBM Plex Sans 600, letter-spacing -0.01em. "Trade" in the text colour, "Craft" in
  the accent. Markup: `<span class="wordmark">Trade<b>Craft</b></span>`.
- On one-colour surfaces set the whole word in the text colour.

## Mark

A T whose stem is a candlestick: crossbar, wick, body. It also reads as a maker's mallet.
Three rectangles on a 32 grid, no strokes, no gradients:

```html
<svg viewBox="0 0 32 32">
  <rect x="4" y="5" width="24" height="5" rx="1.5" />
  <rect x="15" y="9" width="2" height="19" rx="1" />
  <rect x="12" y="14" width="8" height="9" rx="1.5" />
</svg>
```

- In the app: the bare glyph filled with `--accent`, 20px, left of the wordmark.
- Favicon and app icon: brass tile (`#e2a84b`, corner radius 7 of 32) with the glyph in
  `#131210`. The favicon in `web/index.html` is this tile as a data URI.
- Keep clear space of one crossbar height around it. Don't outline it, rotate it, or recolour
  it green or red (those mean up and down here).

## Colour

| Token | Dark | Light | Use |
|---|---|---|---|
| `--bg` | `#131210` | `#fbf9f4` | Chart ground, table ground |
| `--panel` | `#1a1917` | `#f3f0e9` | Top bar, tool rail, side panel, dialogs, cards |
| `--panel-2` | `#24221f` | `#e9e5dc` | Selected row, crosshair label |
| `--hover` | `#23211e` | `#ebe7de` | Hover on rows and buttons |
| `--input` | `#0f0e0c` | `#ffffff` | Text fields and selects |
| `--border` | `#2b2925` | `#dedacf` | Hairlines between regions |
| `--border-strong` | `#3b3833` | `#c9c4b7` | Buttons, dialogs, popovers |
| `--text` | `#e6e2d8` | `#1d1b17` | Primary text |
| `--muted` | `#8f897c` | `#6e695e` | Labels, axis text, secondary text |
| `--accent` | `#e2a84b` (brass) | `#9c6410` (bronze) | Selection, primary action, links, focus |
| `--accent-ink` | `#1a1305` | `#ffffff` | Text on an accent fill |
| `--accent-soft` | accent at 14% | accent at 12% | Active timeframe and tool, focus ring |
| `--up` | `#3fbf93` | `#0b7f5c` | Up candles, gains, healthy status |
| `--down` | `#eb5e74` | `#cf3a53` | Down candles, losses, errors, destructive actions |
| `--data-ink` | `#10100e` | `#ffffff` | Text on an up or down fill |
| `--warn` | `#f2803a` | `#c2560a` | Warnings, medium impact, fired alerts |
| `--grid` | text at 5% | text at 6% | Chart grid lines |

Rules:

- The grounds are warm neutrals, never blue-grey. No pure black and no pure white outside
  `--input` in the light theme.
- One accent. Don't add a second brand colour, and don't use blue for selection or links.
- Green and red mean direction or outcome and nothing else. A user can override candle colours
  in Settings; the UI's own gains and losses keep the theme values.
- Lines drawn beside the price (compare symbols, seasonal years, strategy entry marks) come from
  `SERIES_COLOURS` in `web/lib/look.js`: `#5aa9e6 #d96fa8 #49c2b1 #9b8af0 #a6c452 #c98a5e
  #7f93a8 #d9c75a #5c7fd6`. Take them in order.
- Default chart look: candles filled in `--up`/`--down` with matching wicks, no borders; grid at
  `--grid`; axis text in `--muted`; crosshair in `--muted` with a `--panel-2` label; line and
  area charts in `--accent`.

### Indicator palette

Built-in indicators take their default colours from ten hues. Each holds at least 3:1 against
both chart grounds, so one value serves the dark and the light theme. The values are set in
`web/lib/indicators.js` and repeated in the Go engine (`internal/ta`); `TestParityWithJS`
compares the two, so change them together. A user can still recolour any output in the
indicator's settings.

| Name | Hex | Use |
|---|---|---|
| Azure | `#4a90d9` | The main line: moving averages, MACD, %K, band envelopes, VWAP |
| Amber | `#c7801c` | The second line: signal, %D, basis, slow average, pivot |
| Violet | `#8f7ae6` | Bounded oscillators (RSI, MFI, %R), outer bands, Ichimoku lagging span |
| Orchid | `#c460a8` | A third line, or a lone line that isn't directional: ADX, TRIX, Alligator teeth |
| Moss | `#789626` | Volume and flow lines: CMF, A/D, EOM, DPO, Alligator lips |
| Cyan | `#2a98b0` | Inner bands, %B, Elder force index |
| Clay | `#b8714a` | ATR |
| Slate | `#8a8f98` | Neutral: flat or undecided states |
| Jade | `#1c9f77` | Bullish only: up trend, +DI, Aroon up, support levels, rising histogram bars |
| Rose | `#e0506a` | Bearish only: down trend, -DI, Aroon down, resistance levels, falling histogram bars |

- Jade and rose sit between the two themes' `--up` and `--down`. No output uses them unless it
  means up or down. Their soft forms, `#5fa08a` and `#c97a87`, mark the Ichimoku spans and the
  middle RSI zones.
- Histogram bars that are weakening use jade or rose at 45% alpha (MACD); volume bars use 60%.
- Guppy runs six fast averages from `#63b4cc` to `#277593` and six slow ones from `#dba266` to
  `#a65f2b`. The MA ribbon takes azure, amber, orchid, violet for 20, 50, 100, 200.
- Chop Zone: jade, soft jade, cyan, moss from the steepest rise to the shallowest; rose, soft
  rose, orchid, clay for falls; slate when flat.
- Every moving average defaults to azure, so two of them on one chart look alike until one is
  recoloured.

## Type

- **IBM Plex Sans** (400, 500, 600) for words. Base size 13px, line-height 1.4.
- **IBM Plex Mono** (400, 500, 600) for every figure: prices, percentages, table cells, axis
  labels, timeframes, tickers in the symbol well, code. Tokens: `--font-ui`, `--font-num`.
- Both load from Google Fonts. The stacks fall back to system fonts if they can't load.
- Section labels, tabs and table headers: 10.5 to 11px, weight 500 or 600, uppercase,
  letter-spacing 0.06 to 0.08em, in `--muted`. Everything else is sentence case.

## Shape and density

- Radius: 3px controls (`--r-1`), 5px cards and popovers (`--r-2`), 8px dialogs (`--r-3`).
  No pills.
- Controls are 28px high (`--ctl-h`), small buttons 24px. Top bar 44px, tab bars 36px,
  tool rail 44px wide.
- Regions are separated by 1px hairlines, not shadows. Shadows are only for things that float:
  dialogs, toasts, tooltips, the replay bar.
- Selected state is a brass mark on the edge: a 2px underline on the open tab, a 2px bar on the
  left of the current watchlist row and the highlighted search result. Active timeframe and
  drawing tool get brass text on `--accent-soft`.
- Primary buttons are a solid accent fill with `--accent-ink` text; at most one per view.
  Other buttons are outlined in `--border-strong` with no fill.
- Focus: accent border plus a 2px `--accent-soft` ring on fields, a 2px accent outline elsewhere.

## Icons

24 by 24 grid, outline only, 1.5px stroke, round caps and joins, `currentColor`, no fills.
Drawn at 16px in the top bar and 18px in the tool rail. Icons rest in `--muted` and take the
text colour on hover and the accent when active.

## UI copy

- Plain and specific. Say what the control does or what happened: "Run on chart", "No alerts
  yet", "Click the bar you want replay to start from."
- Sentence case for buttons, labels and messages. No exclamation marks, no emoji.
- Buttons are verbs ("Create alert", "Scan top 100"). Avoid "OK" and "Submit".
- Errors say what went wrong and what to do next, in that order.
- Figures carry their unit and sign: `+4.13%`, `-61.38%`, `3.59B`. Times state their zone when
  it isn't the user's.
- The product is "TradeCraft" in copy, never "the terminal" or "the platform".

## Other products

TradeCraft carries its own brand only: no third-party banners, badges or upsells.

- The PTQ tab and the "Check with PTQ" box connect to PTQ, a separate program a user may run on
  the same computer. They are drawn with TradeCraft's tokens and say plainly that PTQ is not part
  of TradeCraft. Links there go to PTQ's own pages for setting it up and for the strategy,
  integrations and autopilot screens.
- The Lightweight Charts logo on each chart is that library's attribution and stays visible and
  unstyled.
