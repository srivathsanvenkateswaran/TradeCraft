# Native desktop spike: Gio chart

`cmd/tradecraft-desktop` is a native window drawn with [Gio](https://gioui.org) v0.10.3. It loads
bars in-process with `providers.GetCandles`, computes EMA(21) with `ta.Compute`, and draws the
chart itself. There is no browser and no JavaScript. It was built to answer one question: is Gio
fast and light enough to replace the browser UI? It is not the app.

```bash
go run ./cmd/tradecraft-desktop                         # BINANCE:BTCUSDT 1W
go run ./cmd/tradecraft-desktop -tf 1h -limit 50000     # 50,000 bars
go run ./cmd/tradecraft-desktop -bench 15s              # scripted pan/zoom, prints frame stats, exits
```

Other flags: `-font go` (bundled Go fonts instead of the Mac's SF Pro), `-rects` (one rectangle
per candle instead of one path per colour), `-bench-zoomed-out`, `-crosshair x,y` (for
screenshots). Toolbar buttons and keys 1 to 8 switch between 1m, 5m, 1h, 4h, 1D, 1W, 50k × 1h and
50k × 1m.

## What the spike draws

- Candles and volume (volume in the bottom 18%, bars at 0x73 alpha), with the colours from
  `web/css/app.css` and `web/js/chart.js`: background `#131722`, grid `rgba(42,46,57,.6)`,
  border `#2a2e39`, text `#d1d4dc`, up `#089981`, down `#f23645`, EMA `#2962ff`.
- A price axis with `fmtPrice` labels and a time axis whose labels favour years, then months,
  days and hours, the way Lightweight Charts spaces them. Intraday times are local and D and up
  are UTC, as in `chart.js`.
- A grid, a dashed last-price line with its tag, the EMA's value tag, and Lightweight Charts'
  defaults for margins (20% top, 10% bottom), bar spacing (6px, minimum 0.5px) and right
  offset (8 bars).
- Pan by drag, zoom with the wheel or a two-finger vertical scroll (anchored at the cursor),
  horizontal scroll to pan, and trackpad pinch through a small cgo hook (see below).
- A crosshair snapped to the bar, with its price and time tags (`#131722`, dash 6/6), and the
  OHLC/change legend top left, which follows the hovered bar.
- Only visible bars are drawn. Candles and volume are batched into one path per colour, and
  every rectangle is snapped to device pixels, so Retina output is crisp.

## Measurements

These were taken on an Apple M4 (16 GB) running macOS 26.6 at Retina 2× on a 60 Hz display.
The windows were 1280×832 points. The native numbers use the default SF Pro system font unless
noted.

**Footprint** is macOS `footprint -p`, the number Activity Monitor and Chrome's Task Manager
show. **RSS** is `ps -o rss`, which counts shared framework pages again for every process.
**CPU** is the change in `ps -o time` over the sampling window, summed over processes. **Pan**
means 15 s of scripted panning and zooming, with memory and CPU sampled from 4 s to 12 s.
Natively, `-bench` drives the chart's own pan/zoom every frame. In the browser, a Node script
sends real mouse drag and wheel events through the DevTools protocol (`Input.dispatchMouseEvent`)
and counts `requestAnimationFrame` intervals.

The browser column is the current app: `go run ./cmd/tradecraft -port 3941` with a fresh data
folder and the state set to BTCUSDT with EMA 21 only. It runs in its own Chrome 158 instance
(fresh profile, `--app` window, `--disable-extensions`, occlusion throttling off so it keeps
painting) and adds up every Chrome process for that profile plus the Go server.

| | Native, SF Pro | Native, Go fonts | Browser (Chrome + server) |
|---|---|---|---|
| **1W (486 bars), idle** | 153 MB footprint, 200 MB RSS | 106 MB, 107 MB RSS | 479 MB footprint (GPU process 271, browser 97, page renderer 50, server 32, other 29), 577 MB RSS |
| 1W idle CPU over 10 s | 0 ms | 0 ms | 330 ms |
| **1W, panning** | 288 MB, 2,170 ms CPU per 8 s (27% of a core) | 228 MB, 2,100 ms (26%) | 470 MB, 3,440 ms (43%) |
| 1W frame rate | 60 fps; frame p50 2.4 ms, p95 4.0, p99 4.8 | 60 fps; 2.3 / 3.5 / 4.5 ms | 60 fps; rAF interval p99 18.7 ms |
| **50k × 1h, idle** | 172 MB, 202 MB RSS | 124 MB, 112 MB RSS | 831 MB (page renderer 377, GPU process 284, browser 100, server 41), 930 MB RSS |
| 50k idle CPU over 10 s | 0 ms | 0 ms | 910 ms |
| **50k, panning** (≈7 to 1,280 bars visible) | 298 to 316 MB, 2,170 ms (27%) | 234 to 242 MB, 1,700 ms (21%) | 909 MB, 3,740 ms (47%) |
| 50k frame rate | 60 fps; 2.5 / 4.2 / 5.3 ms | 60 fps; 1.6 / 3.9 / 4.4 ms | 59.2 fps; p99 18.8 ms, worst gap 50 ms |
| 50k fully zoomed out (≈2,400 bars on screen), panning | 350 MB, 3,280 ms (41%); 60 fps; 5.3 / 6.0 / 6.8 ms | | not measured |
| Startup to first frame (warm) | 160 ms | 90 to 110 ms | not measured |
| Startup to first chart frame, 1W | 240 to 275 ms (≈180 to 230 ms of that is the Binance request) | 210 to 220 ms | not measured |
| Startup, 50k | first frame 160 ms; chart after 9 to 13.7 s, all of it the 50 Binance requests `GetCandles` makes (the browser path waits for the same code) | | |
| Binary | 18.4 MB (12.8 MB with `-s -w`, 5.2 MB gzipped) | same | server 28.9 MB (20.6 MB stripped) plus a browser |

"Frame" is the time from Gio's `FrameEvent` to `e.Frame` returning: building the ops plus
submitting them to Metal. Building the ops (layout) alone is under 1.5 ms at p99 everywhere,
1.3 ms at 2,400 visible bars. FPS is capped by the 60 Hz display, so every configuration has
headroom.

### Caveats

- The browser page is the whole app: toolbar, drawing bar, watchlist with live quotes, bottom
  panel, and a live price stream for the last bar. The spike window is only a chart. That
  explains the browser's idle CPU, but not its memory: the 50k gap is the page renderer (377 MB
  of JS heap and canvas) and the GPU process.
- Chrome's numbers swing with window state. A first run with the window treated as occluded
  measured 220 MB at 1W idle (GPU process 74 MB). The table uses the visible window.
- Startup is warm. The first launch of a freshly built binary took 0.7 to 1.35 s to its first
  frame, from macOS's first-run checks and from go-text building its system font index
  (`~/Library/Caches/fontscan`).
- I couldn't test pinch with a real trackpad. OS-level synthetic events (`CGEventPostToPid`) were
  ignored without Accessibility permission, and I didn't want to move the real cursor. Drag,
  wheel, hover and the pinch-to-zoom path are covered by `internal/desktop/chart/input_test.go`,
  which drives the chart through Gio's `input.Router`. The NSEvent magnify monitor is installed
  but hasn't been exercised by a physical pinch.

## Gio pain points

**Fonts and memory.** Gio shapes text with go-text, in Go, and parses fonts itself. macOS's
system font (SF Pro, what `-apple-system` gives the browser) is a variable font, and parsing its
`gvar` tables costs about 40 MB of Go heap (heap profile: `tables.ParseGlyphVariationData`
alone is 20 MB). That is the whole 153 vs 106 MB difference between the SF Pro and Go-font
columns. Helvetica Neue, a `.ttc`, took ~700 ms to its first frame. The fix is to bundle one
static font with the app (Inter or Roboto, a few hundred KB per weight) and turn off system
fonts. That also gives Windows and Linux the same text as macOS. Glyphs are drawn as GPU paths,
with no hinting or subpixel AA. They look right at Retina 2×, but on a 1× low-power Windows
laptop they will look softer than Chrome's text. I couldn't check 1× here.

**GPU memory while animating.** Gio's renderer rasterises each path into stencil textures as
big as the path's bounds. One path per colour spans the whole plot, so footprint rises
~130 MB while the chart moves (153 → 288 MB at 1W). Drawing every candle as its own
pixel-aligned `clip.Rect` skips the stencil pass and cuts that by 25 to 45 MB (256 to 264 MB in two runs),
but costs ~0.4 ms more per frame and ~2 points more CPU. Both are behind `-rects`. I didn't
measure whether the textures shrink again after panning stops. Gio also redraws the whole
window every frame, with no dirty rectangles.

**HiDPI.** This is easy. Gio works in device pixels and gives you `PxPerDp`, so snapping to
pixels is just integer maths. I didn't test moving the window between displays with different
scales.

**Trackpad and wheel.** Gio has no pinch/magnify event on any desktop platform. I added
`internal/desktop/pinch`, about 50 lines of cgo that installs an `NSEvent` local monitor for
magnify events and feeds them into the same cursor-anchored zoom. Windows and Linux would each
need their own hook. Gio also hides whether a scroll came from a wheel or a trackpad (it
consumes `hasPreciseScrollingDeltas`) and passes no gesture phase or momentum. So I can't copy
TradingView exactly; the spike maps vertical scroll to zoom and horizontal to pan. There is
also no dash or line-cap API for strokes, so the dashed crosshair and price line are drawn as
small rectangles. Gio doesn't document its fill rule either, so I split wicks around bodies to
avoid overlapping shapes.

**macOS menu and bundle.** Gio's menu bar is fixed to Hide and Quit, with no API to add items
(File, Edit with copy/paste, Window, Help). Native menus would need our own cgo. `gogio -target
macos` builds a `.app` with an icon; signing and notarising are still `codesign` and
`notarytool`. Gio needs cgo on macOS and Linux, so ArtCraft packages need a macOS runner and a
Linux runner with X11/Wayland/Vulkan headers. Windows cross-compiles without cgo
(`GOOS=windows go build ./cmd/tradecraft-desktop` works).

**Input handling.** Gio's input model works well for this. Events are filtered per tag, a drag
keeps its pointer grab, and keys can be matched globally. It is also testable without a window:
`input.Router` takes queued events, which made the input test easy. The cursor set is fixed,
but crosshair, grab and resize cursors are all there.

**A full drawing toolbar with hover tooltips** would need:
- Icons. Gio has no SVG renderer. The 13 tool icons in `web/index.html` are stroked SVG paths,
  so they need converting to IconVG (`widget.Icon`) or to `clip.Path` code by hand or with a
  small generator.
- Tooltips, popovers and menus. Core Gio has none. `gioui.org/x` (gio-x) has `component.Tooltip`
  and menus, or they can be built with `op.Defer` for layering plus a hover timer.
- The drawing layer itself: hit testing, handles, snapping (Shift for 45°, Cmd to OHLC), and
  serialising to the same JSON `drawings.js` saves. That is ordinary Go geometry, the same work
  `drawings.js` does today, and probably the largest single piece of the port.

**Multi-chart layouts.** Each `chart.Chart` is already a self-contained widget, so 2 to 16 charts
are a `layout.Flex` or grid of them, with crosshair sync done by sharing the hovered time.
Building one chart's ops costs 0.3 to 1.3 ms here. Because Gio redraws every chart on every
frame, hovering one chart in a 16-chart layout rebuilds all 16, roughly 8 to 16 ms on this
machine and more on a slow one. The fix is to record each idle chart's ops once into its own
`op.Ops` and replay the macro until its data or view changes.

**API churn.** Gio is pre-1.0. Event handling changed completely in v0.5 and still shifts
between minor versions, so pinning (v0.10.3 here) and budgeting for upgrades is part of the
cost.

## Is Gio the right choice?

For the chart, yes, on this evidence. It holds 60 fps with 1.5 to 7 ms frames at 50,000 bars,
uses zero CPU when idle, and runs in 106 to 172 MB idle against 479 to 831 MB for Chrome plus
the server. Panning uses 21 to 27% of a core against the browser's 43 to 47%. It reuses the Go
packages directly and ships as one 13 MB binary.

The risk is the rest of the app rather than the chart. Forms, tables, the indicator settings
dialogs, the code editor in the Indicator editor tab, menus, tooltips and accessibility are all
thin or missing in Gio, and each needs building or taking from gio-x. If that UI work turns out
to dominate, the alternative I'd look at is [miqt](https://github.com/mappu/miqt) (Go bindings
for Qt 6). It has native menus, widgets, accessibility and a mature text stack, and keeps the
Go packages in-process. The costs are a bigger binary, LGPL packaging, and a chart drawn with
QPainter, mostly on the CPU. Fyne would be slower for a 50,000-bar custom canvas. Wails keeps a
webview, which defeats the point. Rust with egui or iced means rewriting the Go packages.

What I'd do next with Gio:
- Bundle one static font.
- Cache idle charts' ops.
- Build the drawing toolbar and one dialog to measure the cost of the widget gap before
  committing.
