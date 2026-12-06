# TradeCraft as a native desktop app

Status: draft for review, 2026-12-06.

## Why

TradeCraft's server is Go, but its UI is a web page: about 5,300 lines of JavaScript plus
TradingView's Lightweight Charts library, running in the user's browser. The owner wants it to be
as fast and as light as possible, and better than TradingView on low-power machines. A browser
tab costs hundreds of megabytes before the app does anything, and the JavaScript runs on top of
that. Listing TradeCraft in the ArtCraft launcher also needs a real desktop app: the launcher
only installs per-OS packages (`.dmg`, `.msi`, AppImage and so on) from GitHub releases.

So TradeCraft becomes a native desktop app written in Go, drawing its own window on the GPU,
with no browser and no JavaScript in the UI.

## Goals

- One Go program that opens a native window on macOS, Windows and Linux, drawn with Gio.
- The TradingView look and feel, as the browser UI has today: same colours, layout, chart and
  indicator colours, light and dark themes. Only the TradeCraft name and logo are our own.
- Every feature the browser UI has today, reached in stages (below), using the Go packages
  already ported (`providers`, `ta`, `backtest`, `quant`, `alerts`, `imports`, `marketinfo`,
  `ptq`, `customjs`) in-process, with no HTTP in between.
- A left drawing toolbar that matches TradingView's tools, grouping and behaviour, with a hover
  tooltip on every tool explaining what it does in plain words for beginners.
- Measurably lower memory and CPU than the browser UI for the same chart. The spike sets the
  baseline.
- Release packages that meet the ArtCraft launcher's rules (see Packaging).

## Non-goals

- Broker connections or live order placement (unchanged: paper trading only).
- Mobile apps, cloud sync, accounts.
- Changing data sources or the strategy/indicator formats.

## Anti-goals (would make this a failure even if it works)

- A new visual identity. The UI keeps TradingView's look; see docs/BRAND.md.
- Copying TradingView's icon files or other assets. Our icons are drawn to match their visual
  language, not copied.
- A native app that loses features or data the browser app had. Both UIs read and write the
  same `data/` files, so switching between them loses nothing.

## Approaches considered

| Approach | Trade-off | Decision |
|---|---|---|
| **Go + Gio native app** | Reuses all Go code in-process; GPU-drawn; one binary per OS; lowest memory. Biggest job: the chart and every panel are rebuilt in Go. Gio's widget set is thin, so menus, tables, dialogs and tooltips are ours to build. | **Chosen** by the owner |
| Rust + egui native app | ArtCraft's own stack and equally light, but the Go server we just finished would be rewritten in Rust or run as a second process. | Rejected |
| Keep the browser, move all calculation to Go | Small job, small gain: the browser's memory stays. Doesn't give a desktop app. | Rejected |
| Go compiled to WebAssembly in the browser | Large downloads, garbage collection inside WASM, and a costly bridge to the page. Often no faster. Keeps the browser. | Rejected |

## Shape of the program

```
cmd/tradecraft          the desktop app (default), and `tradecraft serve` for the browser UI + HTTP API
cmd/tradecraft-cli      command line and MCP server (separate PR)
internal/desktop/       the native UI
  app/                  window, layout, top bar, panels, keyboard shortcuts, persistence
  chart/                chart engine: price and time scales, panes, series renderers for every
                        chart type, crosshair, legend, pan/zoom, replay
  drawing/              drawing tools: model, hit testing, handles, magnet, render, selection toolbar
  widget/               toolbar buttons, tooltips, menus, dialogs, tables, text inputs, tabs
  theme/                TradingView light and dark colour tokens, fonts, sizes
  icons/                our own vector icons, drawn in TradingView's visual language
internal/state          the saved-state model (data/state.json) shared by both UIs
(existing packages)     providers, ta, backtest, quant, alerts, imports, marketinfo, ptq, customjs
```

- **Rendering:** draw only visible bars; build each frame's candles, wicks and volume as a few
  batched paths per colour; cache axis labels. Idle means no frames and near-zero CPU.
- **Data:** the chart asks `providers` directly, on background goroutines, and redraws when data
  arrives. Live updates poll the same way the browser does today.
- **State:** `internal/state` gives the browser's `state.json` (watchlists, panes, indicators,
  drawings, settings, paper account, strategies) Go types, so both UIs read and write the same
  file. Alerts keep `alerts.json`.
- **Custom indicators:** user JavaScript files, as today, run through `internal/customjs`
  (goja). This is the one place JavaScript remains, because it's the users' indicator format.
- **Notifications:** native OS notifications for alerts.
- **The browser UI** stays available through `tradecraft serve` until the native app reaches
  parity. Whether it stays after that is an open question below.
- **Licence note:** the native app doesn't use Lightweight Charts, so it doesn't need that
  library's attribution logo. The browser UI keeps it.

## Stages

Each stage is its own branch and pull request, and ends with something usable.

0. **Spike** (in progress, draft PR): a Gio window with BTC candles, volume, axes, crosshair,
   EMA, pan and zoom; memory, frame time and startup measured against the browser UI. Go or
   no-go on Gio.
1. **Chart core.** One chart, all 15 chart types, price and time axes, auto and log scale,
   crosshair and legend, pan/zoom like TradingView, top bar with symbol search and timeframes,
   watchlist panel, indicators on the chart and in their own panes with a settings dialog, light
   and dark themes, saved state. Exit: usable day to day for one chart.
2. **Drawing toolbar.** TradingView's tool set and grouping, flyouts, magnet, Shift constraints,
   handles, the selected-drawing toolbar, lock, hide and remove, all saved in the existing
   drawing format. Built from the toolbar research spec
   (`docs/superpowers/specs/tradingview-drawing-tools.md`), P0 and P1 gaps first, then breadth.
   Every tool's hover tooltip goes beyond TradingView's: the name and shortcut on the first line,
   then one plain-words line saying what the tool is for, so beginners can learn the toolbar by
   hovering (the owner's request).
3. **Layouts.** Multi-chart layouts (up to 16), symbol and crosshair sync, compare, bar replay.
4. **Panels.** Alerts with notifications, strategy tester with quant checks, screener, heatmap,
   seasonals, financials, news, calendars, paper trading, PTQ connector, CSV imports, indicator
   editor.
5. **Packaging and release.** GitHub Actions builds tagged `vX.Y.Z` releases: macOS universal
   `.dmg` (signed and notarised), Windows `.msi` and portable `.zip`, Linux AppImage, `.deb`,
   `.rpm` and `.tar.gz`, plus `SHA256SUMS.txt`. Then approach the ArtCraft maintainers.
6. **Switch over.** The native app becomes the default; the browser UI is kept or retired as
   decided below.

## Testing

- Unit tests for scales, tick generation, hit testing, drawing geometry and state round-trips
  (a `state.json` written by the browser UI loads, saves and loads again unchanged).
- Golden-image tests: render charts headlessly to images and compare against reviewed
  references, so rendering changes are visible in review.
- A performance check in CI: frame time and memory for 50,000 bars must not regress.

## Decisions for the owner

1. **Keep the browser UI after the switch?** Keeping `tradecraft serve` lets a phone or another
   computer on your network open TradeCraft, at the cost of maintaining two UIs. Retiring it
   leaves one UI and no JavaScript at all.
2. **Apple Developer account.** The ArtCraft launcher only installs a macOS app signed with a
   Developer ID and notarised, which needs a paid Apple Developer membership in your name.
   Without it, macOS users would install TradeCraft by hand.
3. **Indicator editor.** A code editor inside the app (a substantial widget to build in Gio), or
   "open in your editor" with live reload when the file is saved.

## Left to the builder

Widget internals, the order of work inside a stage, the icon drawings (within TradingView's
visual language), test fixtures, and the CI layout.
