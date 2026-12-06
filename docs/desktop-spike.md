# Native desktop spike: Gio chart

This is the record of the spike, as it was merged in
[#5](https://github.com/srivathsanvenkateswaran/TradeCraft/pull/5) (commit b33cddb). The code has moved on
since, so the files, flags, behaviour and numbers below are the spike's and not today's. For the app that
is being built, read the [design](superpowers/specs/2026-12-06-native-desktop-design.md) and the
[plan for stage 1a](superpowers/plans/2026-12-06-stage-1a-chart-engine.md), the chart engine that grew
out of the spike.

The spike's `cmd/tradecraft-desktop` was a native window drawn with [Gio](https://gioui.org) v0.10.3. It
loaded bars in-process with `providers.LoadCandles`, computed EMA(21) with `ta.Compute`, and drew the
chart itself, with no browser and no JavaScript. It was built to answer one question: is Gio fast and
light enough to replace the browser UI? It was not the app, but its chart code was meant to be the base
of stage 1.

```bash
go run ./cmd/tradecraft-desktop                         # BINANCE:BTCUSDT 1W
go run ./cmd/tradecraft-desktop -tf 1h -limit 50000     # 50,000 bars
go run ./cmd/tradecraft-desktop -bench 15s              # scripted pan/zoom, prints frame stats, exits
```

Toolbar buttons and keys 1 to 8 switched between 1m, 5m, 1h, 4h, 1D, 1W, 50k × 1h and 50k × 1m.
`-rects` drew one rectangle per candle instead of one path per colour. The measurement and
screenshot hooks were in `cmd/tradecraft-desktop/diag.go` and only ran behind their flags:
`-bench`, `-bench-zoomed-out`, `-timing` (with `-launch-ns`), `-memlog`, `-heapprofile`,
`-free-after-load` and `-crosshair x,y`.

## Layout of the spike's code

- `internal/desktop/chart/scale` was the chart's geometry with no Gio imports: the time scale
  (bar spacing, right offset, zoom and pan limits), the price scale, tick spans, time-mark
  weights and label selection, candle and histogram widths, and `fmtPrice`. It was ported from
  Lightweight Charts v5.2.1, the version in `web/vendor`, and each ported file named its sources.
- `internal/desktop/chart` was the Gio widget. `frame.go` computed one frame's scales,
  `draw.go` painted them and `input.go` handled the pointer. Every coordinate it received or
  kept was local to the chart's own area.
- `internal/desktop/fonts` embedded Inter (Regular, SemiBold, Bold) under the OFL.
- `internal/desktop/pinch` reported macOS trackpad pinches per window.
- `cmd/tradecraft-desktop` was the window, toolbar and loader.

The chart took data through three calls: `SetSeries` for a new symbol or timeframe (reset the
view), `AppendBar` for a new bar (the view followed it only if the last bar was on screen, as
`shiftVisibleRangeOnNewBar` does) and `UpdateLastBar` for the forming bar.

## What the spike drew

- Candles and volume (volume on its own scale in the bottom 18%, bars at 0x73 alpha), with the
  colours from `web/css/app.css` and `web/js/chart.js`: background `#131722`, grid
  `rgba(42,46,57,.6)`, border `#2a2e39`, text `#d1d4dc`, up `#089981`, down `#f23645`, EMA
  `#2962ff`. Candle body and wick widths, histogram columns and gaps follow the library's
  renderers pixel for pixel.
- A chart opens on the last 160 bars with 8 bars of space after them, which is what
  `chart.js` asks for with `setVisibleLogicalRange`. Zoom limits are the library's: 0.5 px per
  bar, and at most half the plot width.
- A price axis with the library's tick spans (steps of 1, 2, 2.5, 4 and 5 × 10ⁿ above one,
  1, 2 and 5 × 10ⁿ below it, never finer than the series' price step) and `fmtPrice` labels,
  including the "1.23M" form from a million up. The axis is as wide as the labels it draws this
  frame: first and last ticks, the price tag and the crosshair label at the pane's top and
  bottom, as `PriceAxisWidget.optimalWidth` measures. It widens at once and narrows only when
  the labels shrink by 6 px or more, so it doesn't jitter.
- A time axis with the library's tick marks: each bar gets a weight (year, month, day, hour 12,
  6, 3 or 1, minute 30, 5 or 1, second), marks are chosen over all bars for the current bar
  spacing, highest weight first, and cached, so a label stays on its bar while panning. The
  highest weight on screen is bold (all hours together when hours are the highest). Intraday
  bars are shifted by the local UTC offset and D and up stay UTC, as in `chart.js`; times are
  shown for intraday charts only.
- A dashed last-price line on the last bar, and a price tag showing the last *visible* bar's
  close in that bar's colour. Overlays on the main pane get no tag, as in the browser
  (`lastValueVisible: pane > 0`).
- Drag to pan, wheel or two-finger vertical scroll to zoom at the pointer, horizontal scroll or
  Shift+wheel to pan, and trackpad pinch to zoom. The crosshair stays on while dragging.
- A crosshair snapped to the bar, with its price and time tags (`#131722`, dash 6/6), and the
  OHLC/change legend top left, which follows the hovered bar.
- Only visible bars are drawn. The price scale fits the strict visible range; drawing covers one
  bar more on each side so lines reach the edges.

### Checked against the browser

`internal/desktop/chart/scale/testdata/lwc_golden.json` holds what Lightweight Charts drew in
Chrome for 20 fixed data sets: 1m to 1W, zoomed in and out, panned, a 0.91 price, a flat
series, a single bar, sub-cent and million-dollar prices. A test page created a chart with
`chart.js`'s options, fed it a seeded random walk, and recorded every `fillText` on the axes.
The golden tests rebuild the same scales in Go and get the same time labels (text, x and bold)
and the same price labels for all 20.

Screenshots of the native window next to the browser at the same symbol and timeframe show the
same tick values, tags, legend and bold marks. The browser's plot is about 420 px narrower
(the drawing bar and watchlist sit beside it), so it fits fewer hour labels.

## Measurements

These were taken on an Apple M4 (16 GB) running macOS 26.6 at Retina 2× on a 60 Hz display,
with the native window at 1280×832 points. Native numbers are for the spike's last revision:
bundled Inter, no system fonts.

**Footprint** is macOS `footprint -p`, the number Activity Monitor and Chrome's Task Manager
show. **RSS** is `ps -o rss`. **CPU** is the change in `ps -o time` over 8 s, from 4 s to 12 s
into the run. **Pan** is 15 s of `-bench`.

| | Native (Inter) | Browser (Chrome + server), first spike |
|---|---|---|
| **1W (486 bars), idle** | 120 MB footprint, 77 MB RSS | 479 MB footprint, 577 MB RSS |
| 1W idle CPU over 10 s | 0 ms | 330 ms |
| **1W, panning** | 232 to 239 MB, 430 ms CPU per 8 s (5% of a core) | 470 MB, 3,440 ms (43%) |
| 1W frame rate | 60 fps | 60 fps |
| **50k × 1h, idle** | 125 MB, 111 MB RSS | 831 MB, 930 MB RSS |
| 50k idle CPU over 10 s | 0 ms | 910 ms |
| **50k, panning** (46 to 908 bars visible) | 239 to 255 MB, 630 ms (8%) | 909 MB, 3,740 ms (47%) |
| 50k frame rate | 60 fps | 59.2 fps |
| 50k fully zoomed out (≈2,250 bars on screen), panning | 279 to 284 MB, 2,000 ms (25%); 60 fps | not measured |
| Startup to first frame | 130 to 230 ms | not measured |
| Startup to first chart frame, 1W | 262 to 604 ms (180 to 560 ms of it the Binance request) | not measured |
| Startup, 50k | chart after 11.0 to 12.2 s, all of it the 50 Binance requests | |
| Binary | 18.8 MB (12.9 MB with `-s -w`, 5.2 MB gzipped), Inter included | server 28.9 MB plus a browser |

Native CPU cost per frame, for reference (it doesn't compare with the browser; see below):
building the ops takes 0.11 / 0.24 / 0.40 ms (p50 / p95 / p99) at 1W and 0.16 / 0.42 /
0.79 ms at 50k; building plus submitting to Metal takes 0.44 / 0.84 / 1.00 ms and
0.57 / 1.50 / 1.94 ms, and 3.4 / 3.8 / 4.0 ms fully zoomed out.

### How to read these numbers

- **The browser column is the whole app, not a chart against a chart.** It is the first
  spike's measurement of `go run ./cmd/tradecraft -port 3941`: toolbar, drawing bar, watchlist
  with live quotes, bottom panel and a live price stream, in its own Chrome 158 instance, every
  Chrome process for that profile plus the Go server. The native window is one chart and a
  toolbar. The browser column was not re-measured for this revision.
- **Only fps compares directly.** Native "frame time" is CPU time to build the ops and submit
  them. The browser's number in the first spike was the interval between
  `requestAnimationFrame` callbacks, which is capped by the display and includes everything else
  the page did. Both hold 60 fps.
- **`-bench` doesn't use input events.** It calls the chart's `Pan` and `ZoomAt` every frame:
  a sweep left and right while the bar spacing breathes between 1.3 and 27 px. The browser run
  sent real mouse drags and wheel events through the DevTools protocol, so its CPU includes
  input handling and the app's own listeners. This revision also changed the script (the first
  one zoomed until it hit the spacing limits, with up to 1,280 bars on screen), so native CPU
  here doesn't compare with the first spike's 21 to 27% either.
- **Idle memory is sampled 20 s and 30 s after the load, with nothing forced.** The first
  spike's idle numbers (153 MB with SF Pro, 106 MB with Go fonts at 1W) came after the app
  called `debug.FreeOSMemory()` on every load. The app no longer does; `-free-after-load` does
  it for comparison, which gives 102 MB at 1W and 123 MB at 50k. Without it, Go's scavenger
  returns the load's garbage over the first 20 s or so (136 MB at 10 s, 120 MB at 20 s for 1W).
- Chrome's numbers swing with window state. A first run with the window treated as occluded
  measured 220 MB at 1W idle.
- Startup is warm. The first launch of a freshly built binary takes longer, from macOS's
  first-run checks.

## Gio pain points

**Fonts.** Gio shapes text with go-text and parses fonts itself. macOS's system font (SF Pro,
what `-apple-system` gives the browser) is a variable font, and parsing its `gvar` tables cost
about 40 MB of Go heap in the first spike; it also never rendered bold. The app now bundles
Inter 4.1 in three static weights (1.25 MB), turns system fonts off, and bolds what the browser
bolds: the highest time marks and the legend title. Inter is the open font closest to SF Pro,
and it gives Windows and Linux the same text as macOS. Glyphs are drawn as GPU paths with no
hinting or subpixel AA; they look right at 2×, but on a 1× Windows laptop they will look softer
than Chrome's text. I couldn't check 1× here.

**GPU memory while animating.** Gio's renderer rasterises each path into stencil textures as
big as the path's bounds. One path per colour spans the whole plot, so footprint rises about
115 MB while the chart moves (120 → 232 to 239 MB at 1W). Drawing every candle as its own
pixel-aligned `clip.Rect` (`-rects`) skips the stencil pass and saves about 35 MB (198 to
220 MB), for 80 to 150 ms more CPU per 8 s. I didn't measure whether the textures shrink again
after panning stops. Gio also redraws the whole window every frame, with no dirty rectangles.

**HiDPI.** Gio works in device pixels and gives you `PxPerDp`. The chart works in dp, as
Lightweight Charts works in CSS pixels, and rounds to device pixels when it draws, the way the
library's bitmap renderers do. I didn't test moving the window between displays with different
scales.

**Trackpad and wheel.** The wheel now follows Lightweight Charts exactly: each event zooms by
`min(1, |deltaY|/100)` tenths of the bar spacing, and a horizontal delta pans 0.8 px per px. Gio
reports scroll differently per platform, so `scroll_*.go` turns it back into browser pixels: on
macOS it is points times the backing scale (divide by `PxPerDp`), on Windows 120 per notch
(a browser notch is 100), on X11 10 per notch. Linux hasn't been checked against a browser.
Gio has no pinch event on any desktop platform; `internal/desktop/pinch` is about 50 lines of
cgo that installs an `NSEvent` monitor for magnify events and hands each one to the window it
happened in. The app hit-tests it against the chart and zooms the way Chrome's synthetic
ctrl+wheel pinch events zoom the browser chart (deltaY = −100·ln(scale)). I couldn't test a
physical pinch; `cmd/tradecraft-desktop/pinch_test.go` and the chart's input tests cover the
path from the event on. Windows and Linux would each need their own hook. Gio hides whether a
scroll came from a wheel or a trackpad and passes no gesture phase or momentum. There is no
dash or line-cap API for strokes, so dashed lines are small rectangles.

**macOS menu and bundle.** Gio's menu bar is fixed to Hide and Quit, with no API to add items.
Native menus would need our own cgo. `gogio -target macos` builds a `.app` with an icon;
signing and notarising are still `codesign` and `notarytool`. Gio needs cgo on macOS and Linux,
so release builds need a macOS runner and a Linux runner with X11/Wayland/Vulkan headers.
Windows cross-compiles without cgo (`GOOS=windows go build ./cmd/tradecraft-desktop` works).

**Input handling.** Gio's input model works well for this. Events are filtered per tag, a drag
keeps its pointer grab, positions arrive in the handler's local coordinates, and keys can be
matched globally. It is testable without a window: `input.Router` takes queued events, which
the chart's input tests use. The cursor set is fixed, but crosshair, grab and resize cursors
are all there.

**A full drawing toolbar with hover tooltips** would need:
- Icons. Gio has no SVG renderer. The 13 tool icons in `web/index.html` are stroked SVG paths,
  so they need converting to IconVG (`widget.Icon`) or to `clip.Path` code.
- Tooltips, popovers and menus. Core Gio has none. `gioui.org/x` (gio-x) has `component.Tooltip`
  and menus, or they can be built with `op.Defer` for layering plus a hover timer.
- The drawing layer itself: hit testing, handles, snapping (Shift for 45°, Cmd to OHLC), and
  serialising to the same JSON `drawings.js` saves. That is ordinary Go geometry, the same work
  `drawings.js` does today, and probably the largest single piece of the port.

**Multi-chart layouts.** Each `chart.Chart` is self-contained, so 2 to 16 charts are a
`layout.Flex` or grid of them, with crosshair sync done by sharing the hovered time. Because Gio
redraws every chart on every frame, hovering one chart in a 16-chart layout rebuilds all 16.
At 0.1 to 0.8 ms per chart that is 2 to 13 ms on this machine, more on a slow one. The fix is to
record each idle chart's ops once into its own `op.Ops` and replay the macro until its data or
view changes.

**API churn.** Gio is pre-1.0. Event handling changed completely in v0.5 and still shifts
between minor versions, so pinning (v0.10.3 here) and budgeting for upgrades is part of the
cost.

## Is Gio the right choice?

For the chart, yes, on this evidence. It holds 60 fps at 50,000 bars with under 2 ms of CPU per
frame (4 ms fully zoomed out), uses no CPU when idle, and runs in 120 to 125 MB idle against
479 to 831 MB for the browser app. It reuses the Go packages directly and ships as one 13 MB
binary.

The risk is the rest of the app rather than the chart. Forms, tables, the indicator settings
dialogs, the code editor in the Indicator editor tab, menus, tooltips and accessibility are all
thin or missing in Gio, and each needs building or taking from gio-x. If that UI work turns out
to dominate, the alternative I'd look at is [miqt](https://github.com/mappu/miqt) (Go bindings
for Qt 6). It has native menus, widgets, accessibility and a mature text stack, and keeps the
Go packages in-process. The costs are a bigger binary, LGPL packaging, and a chart drawn with
QPainter, mostly on the CPU. Fyne would be slower for a 50,000-bar custom canvas. Wails keeps a
webview, which defeats the point. Rust with egui or iced means rewriting the Go packages.

What I'd do next with Gio:
- Cache idle charts' ops.
- Build the drawing toolbar and one dialog to measure the cost of the widget gap before
  committing.
