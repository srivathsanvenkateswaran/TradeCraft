# TradeCraft brand

TradeCraft keeps the TradingView-style look it inherited from Quant Terminal: the same colours,
fonts, layout, chart and indicator colours. Only the name and the logo are TradeCraft's own.

## Name

Written **TradeCraft**: one word, capital T and capital C. The binary, Go module and folder use
`tradecraft`.

## Logo

A T whose stem is a candlestick: a crossbar, a wick, and a body. It sits in white on a rounded
tile in the app's accent colour (`var(--accent)`, TradingView blue `#2962ff` in both themes).
The same glyph on a `#2962ff` tile is the favicon. Both are inline SVG in `web/index.html`.

```svg
<svg viewBox="0 0 32 32">
  <rect width="32" height="32" rx="7" fill="#2962ff" />
  <g fill="#fff">
    <rect x="6" y="6" width="20" height="4.5" rx="1.5" />
    <rect x="15" y="9" width="2" height="18" rx="1" />
    <rect x="12" y="14" width="8" height="8" rx="1.5" />
  </g>
</svg>
```

## What stays as it is

Everything else in `web/` matches `quant-terminal/public/`, apart from the product name in the
copy, the Help link (TradeCraft's README) and the Part-Time Quant Academy ad ribbon, which was
removed. Keep the Lightweight Charts attribution logo on the chart: its Apache 2.0 licence asks
for it.
