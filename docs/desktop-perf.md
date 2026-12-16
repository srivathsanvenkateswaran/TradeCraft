# Desktop chart: measurements on the reference Mac

These are the numbers for the native chart at the end of stage 1a. Later releases are measured the same way
and compared with them. The limits come from the
[design](superpowers/specs/2026-12-06-native-desktop-design.md).

| | Limit | Measured, as the app draws by default |
| --- | --- | --- |
| Build p99, candles | 1.5 ms | 1.42 ms |
| Build p99, other types | 3.0 ms | 1.96 ms at most (line with markers, zoomed out) |
| Frame p99 | 8 ms | 7.47 ms at most (step line, zoomed out) |
| Frames per second while panning | 59.0 | 59.9 at least |
| Footprint, idle | 150 MB | 60 MB |
| Idle for 10 s | 0 ms of CPU, 0 frames | **0.41 ms**, 0 frames |
| Peak footprint, 1,280 bars in view | 250 MB | 242 MB at most (area) |
| Peak footprint, zoomed out | 300 MB | 281 MB at most (baseline) |
| Footprint 30 s after panning | 20 MB over idle | **53 MB over idle** (candles, 113 MB) |

The two in bold miss their limit. [Footprint after panning](#footprint-after-panning) and
[Idle CPU](#idle-cpu) say why.

The margin under 250 MB is thin. With 1,280 bars in view, area peaks at 242 MB, and line with markers and kagi
at 240. The same run repeated gave peaks up to 10 MB apart, so another run can go over the limit without any
change to the app.

## After the TradingView corrections

Baseline, Kagi and columns changed after the run above (Baseline's base moved to the middle of the plot, Kagi's
width follows the zoom, columns are coloured by the previous close). They were measured again on 7 December 2026
at 21:48, at commit 82c086f, the same way, with the Mac unlocked and kept awake. Peak footprint in MB and build p99
in ms, as the app draws by default (rectangles):

| | 1,280 bars: build | peak | after | Zoomed out: build | peak |
| --- | ---: | ---: | ---: | ---: | ---: |
| baseline | 1.61 | 228 | 124 | 2.03 | 251 |
| kagi | 1.55 | 234 | 124 | 1.79 | 233 |
| columns | 1.16 | 207 | 109 | 1.35 | 220 |

All three are within every limit, and Baseline zoomed out fell from 281 to 251 MB. Idle, candles stood at 59 MB
and used 0.33 ms of CPU in 10 s with no frames.

## How it was measured

- Apple M4 with 10 cores and 16 GB, macOS 26.6.2, the built-in display at 2× and 60 Hz, Go 1.27.1, Gio
  v0.10.3.
- [`cmd/tradecraft-desktop/perf.sh`](../cmd/tradecraft-desktop/perf.sh) without arguments, on 7 December 2026
  from 18:33 to 19:05. It takes about half an hour. The window is 1280 × 832 points with the title bar, and
  the chart has the 50,000 one-hour bars in `internal/desktop/chart/fixture` and an EMA.
- Every row below was measured at commit dd2f59c, unless it says 1ed9723. That is the commit before the
  changes described here, measured the same way from 17:14 to 17:45 the same day.
- The screen was unlocked all the time. The Mac was in use: a Firefox tab kept one core busy during both
  runs, and macOS' photo analysis a second one until about 17:32, in the first.

Build is the time to lay out a frame. Frame is that plus submitting it to the GPU. Both include the toolbar.
Footprint is what `footprint -p` prints, the number in Activity Monitor, in MB of 1024 × 1024 bytes. It is
sampled about once a second, and the peak is the highest sample. The same run repeated gave peaks up to
10 MB apart.

## Every type, drawn as rectangles

This is the default: each candle and each volume bar is its own rectangle. The times are the 99th percentile
in ms, the footprints are in MB. "After" is the footprint 30 s after panning stopped.

| | 1,280 bars: build | frame | fps | peak | after | Zoomed out, 2,400 bars: build | frame | fps | peak |
| --- | ---: | ---: | ---: | ---: | ---: | ---: | ---: | ---: | ---: |
| candles | 1.25 | 5.13 | 60.0 | 212 | 113 | 1.42 | 6.95 | 60.0 | 232 |
| hollow | 1.17 | 5.56 | 60.0 | 218 | 118 | 1.43 | 7.04 | 60.0 | 230 |
| bars | 1.25 | 5.11 | 60.0 | 211 | 113 | 1.39 | 6.74 | 60.0 | 225 |
| heikin | 1.29 | 5.29 | 60.0 | 213 | 114 | 1.52 | 7.20 | 60.0 | 234 |
| line | 1.51 | 5.13 | 60.0 | 222 | 121 | 1.74 | 6.61 | 60.0 | 240 |
| linemarkers | 1.56 | 5.48 | 60.0 | 240 | 137 | 1.96 | 7.24 | 60.0 | 267 |
| step | 1.61 | 5.47 | 60.0 | 229 | 127 | 1.94 | 7.47 | 60.0 | 270 |
| area | 1.44 | 5.24 | 60.0 | 242 | 126 | 1.76 | 6.34 | 60.0 | 254 |
| baseline | 1.44 | 5.25 | 60.0 | 239 | 126 | 1.80 | 6.90 | 60.0 | 281 |
| columns | 1.19 | 5.41 | 60.0 | 209 | 111 | 1.33 | 6.02 | 60.0 | 214 |
| renko | 1.09 | 4.89 | 60.0 | 199 | 102 | 1.12 | 5.87 | 60.0 | 210 |
| linebreak | 1.31 | 5.13 | 60.0 | 203 | 106 | 1.26 | 5.92 | 60.0 | 216 |
| range | 1.27 | 5.47 | 60.0 | 210 | 111 | 1.43 | 6.84 | 60.0 | 226 |
| kagi | 1.57 | 5.11 | 60.0 | 240 | 129 | 1.94 | 5.87 | 59.9 | 249 |
| pnf | 1.61 | 5.23 | 59.9 | 226 | 123 | 1.02 | 5.20 | 60.0 | 213 |

Point & figure makes 413 columns of the 50,000 bars, so it has all of them in view in both runs. Idle,
candles stand at 60 MB both 20 s and 29 s after the first frame.

## Every type, drawn as paths

With `-paths` all candles and volume bars of one colour are one path.

| | 1,280 bars: build | frame | fps | peak | after | Zoomed out, 2,400 bars: build | frame | fps | peak |
| --- | ---: | ---: | ---: | ---: | ---: | ---: | ---: | ---: | ---: |
| candles | 1.84 | 4.49 | 60.0 | 248 | 143 | 2.36 | 5.56 | 60.0 | 272 |
| hollow | 1.86 | 4.56 | 60.0 | 274 | 163 | 2.33 | 5.50 | 60.0 | 284 |
| bars | 1.82 | 4.54 | 60.0 | 245 | 140 | 2.33 | 5.53 | 60.0 | 252 |
| heikin | 1.86 | 4.53 | 60.0 | 251 | 146 | 2.32 | 5.52 | 59.9 | 278 |
| line | 1.67 | 4.78 | 59.9 | 252 | 146 | 2.05 | 5.57 | 59.9 | 265 |
| linemarkers | 1.76 | 5.16 | 60.0 | 284 | 155 | 2.19 | 6.22 | 60.0 | 294 |
| step | 1.72 | 5.18 | 60.0 | 256 | 144 | 2.19 | 6.14 | 60.0 | 262 |
| area | 1.67 | 4.95 | 60.0 | 325 | 157 | 1.98 | 5.59 | 60.0 | 366 |
| baseline | 1.56 | 4.86 | 60.0 | 311 | 152 | 1.97 | 5.67 | 60.0 | 366 |
| columns | 1.72 | 4.44 | 60.0 | 236 | 134 | 2.06 | 4.96 | 60.0 | 250 |
| renko | 1.45 | 4.46 | 60.0 | 230 | 128 | 1.79 | 4.86 | 60.0 | 237 |
| linebreak | 1.60 | 4.73 | 60.0 | 235 | 132 | 1.92 | 4.98 | 60.0 | 247 |
| range | 1.87 | 4.71 | 60.0 | 254 | 148 | 2.27 | 5.51 | 60.0 | 246 |
| kagi | 1.55 | 4.90 | 60.0 | 291 | 172 | 1.92 | 5.74 | 60.0 | 303 |
| pnf | 1.61 | 5.03 | 60.0 | 287 | 156 | 1.44 | 4.25 | 60.0 | 232 |

## Why candles are rectangles

The design left open whether candles are one path per colour or a rectangle each, and asked for the one that
stays within the memory budget with less CPU. These are candles with 1,280 bars in view:

| | Commit | Build p99 | Frame p99 | Peak footprint |
| --- | --- | ---: | ---: | ---: |
| Paths | 1ed9723 | 1.85 ms | 4.29 ms | 263 MB |
| Rectangles | 1ed9723 | 1.42 ms | 5.13 ms | 223 MB |
| Paths | dd2f59c | 1.84 ms | 4.49 ms | 248 MB |
| Rectangles | dd2f59c | 1.25 ms | 5.13 ms | 212 MB |

Paths were over both the build limit and the memory budget when this was decided, and are still over the
build limit. A frame with rectangles takes 0.6 to 0.8 ms longer in all, because Gio submits each one on its
own, and stays within 8 ms.

## Memory of lines, dots and point & figure

At 1ed9723 three types were over the budget even with rectangles. Peak footprint in MB, with rectangles:

| | 1,280 bars, 1ed9723 | dd2f59c | Zoomed out, 1ed9723 | dd2f59c |
| --- | ---: | ---: | ---: | ---: |
| line with markers | 356 | 240 | 534 | 267 |
| kagi | 251 | 240 | 280 | 249 |
| point & figure | 256 | 226 | 227 | 213 |

With a copy of Gio that prints the sizes of its textures, and the categories that `footprint` lists, the
memory was in these places:

- **Stencil textures.** Gio rasterises every path into a texture as large as the path's bounds and packs
  those of a frame into one. The dots of a line with markers were spread over 7 paths with 1,280 bars in
  view, and more zoomed out, so that no two dots in a path overlapped. Each of these paths had the bounds of
  the whole line. The texture had 74 MB, and 107 MB zoomed out. The dots are one shape now, as in Lightweight
  Charts, and lines, dots, fills, X and O are drawn in strips 128 pixel columns wide (`fillStrips`). A strip
  is only as tall as the prices move in it. The texture for a line with markers now has 2 to 6 MB.
- **Garbage.** Parsing the 50,000 bars leaves about 20 MB. When more bars come into view, Gio's vertex buffer
  grows by a quarter at a time: on the way to 4 MB for a Kagi chart it allocates 25 MB. While the chart pans
  it hardly allocates, so Go took seconds to collect this. The app now gives memory back to macOS after the
  first frame of a load or a chart type, and when there are over a quarter more bars in view than before
  (`leavesGarbage`). It also lets garbage grow to half of what is in use instead of all of it.

What is left is mostly not the chart's. With only 40 candles in view the footprint was 200 MB while panning
at 1ed9723: about 90 MB of it is memory that Metal holds while the window redraws at 60 fps, and 48 MB the
window's three buffers.

Some peaks are higher than at 1ed9723. These are the ones that rose by more than the 10 MB between repeats, in
MB:

| | Bars in view | 1ed9723 | dd2f59c |
| --- | --- | ---: | ---: |
| baseline, default | zoomed out | 265 | 281 |
| area, `-paths` | 1,280 | 263 | 325 |
| area, `-paths` | zoomed out | 285 | 366 |
| baseline, `-paths` | 1,280 | 271 | 311 |
| baseline, `-paths` | zoomed out | 291 | 366 |
| kagi, `-paths` | 1,280 | 260 | 291 |
| kagi, `-paths` | zoomed out | 292 | 303 |
| point & figure, `-paths` | 1,280 | 271 | 287 |

With `-paths`, the strips of area and baseline are packed next to the textures of the volume bars' paths,
which are as wide as the plot, and leave much of the common texture empty. Nothing uses that combination by
default. I didn't look into why the other rows rose.

## Footprint after panning

30 s after panning, candles with rectangles stand at 113 MB. A chart that never moved stands at 60 MB. The
limit is 20 MB over that, so this is 33 MB too much. At 1ed9723 it was 125 MB.

The textures aren't the reason. Metal frees its 90 MB by itself within 5 s of the last frame. This is where
the rest is, by `footprint`'s categories, about 28 s after 8 s of panning:

| MB | Never moved | After panning |
| --- | ---: | ---: |
| Window buffers (IOSurface) | 16 | 48 |
| Go's memory | 21 | 38 |
| Total footprint | 59 | 110 |

While a window redraws, macOS gives its layer three buffers of 16 MB, and the layer keeps them. Go's part is
the vertex and drawing buffers for 1,280 bars, kept for the next frame, and some garbage.

The experiment was to draw one more frame 1 s after the view last changed, so that Gio could drop the textures
that no frame uses. It drew one frame and then none, and the footprint was the same 110 MB. So it isn't in
the app.

What does free two of the three buffers is to change the `drawableSize` of the window's `CAMetalLayer` and set
it back, once, 2 s after the last frame. In a trial that left 79 MB, 20 over idle. That isn't in the app
either: it reaches past Gio into a layer that Gio owns, and relies on what macOS does with the buffers, which
isn't documented.

## Idle CPU

A still chart draws no frames, and the process used 0.41 ms of CPU in 10 s, 0.004%. The limit says 0 ms. At
1ed9723 it was 0.48 ms, and two more runs without `footprint` gave 0.30 and 0.49 ms. A Go program that does
nothing but sleep and read its own CPU time uses 0.06 to 0.15 ms in 10 s. So part of it is Go's runtime and
the measurement itself. I didn't look for the rest.

## Stage 1b shell

Stage 1a's limits hold with the whole window around the chart: the header, the bottom bar, the side panel with
its rail, and indicators in panes. The window is the app's own, opened by `-shell` on the fixture: its data
serves the 50,000 one-hour bars for any symbol and has no live feed and no quotes, its state is in a temp
folder that it removes when it closes, and it takes no lock and starts no server. The last two rows are on
BINANCE:BTCUSDT 1D from the network: the app itself on a temp `-home` with `-port 0`, and 1a's bare window.

| Run | Limit | Measured |
| --- | --- | --- |
| Idle for 10 s, the side panel on the watchlist, EMA 21 and RSI on the chart | at most 1 frame (the clock's minute), under 1 ms of CPU | 0 frames, 0.71 ms |
| The same, footprint 20 s and 29 s after the chart was drawn | 150 MB | 83 MB and 83 MB |
| Panning candles, 1,280 bars in view, no indicators | build p99 1.5 ms, frame p99 8 ms, 59 fps or more, peak 250 MB | build 0.98 ms, frame 5.30 ms, 60.0 fps, peak 209 MB |
| Panning candles, 1,280 bars in view, EMA 21, an RSI pane and a MACD pane | build p99 3.0 ms, frame p99 8 ms, peak 250 MB | build 1.71 ms, frame 7.26 ms, 60.0 fps, peak 243 MB |
| Panning fully zoomed out, no indicators | peak 300 MB | 211 MB (build 1.07 ms, frame 5.89 ms, 60.0 fps) |
| Idle for 10 s on BINANCE:BTCUSDT 1D, live, no indicators, the side panel closed: frames, CPU, footprint at 20 s and 29 s | none, recorded | 15 frames, 154.60 ms, 188 MB and 188 MB; needs measuring again, as the tabs now ask for their prices from the desktop app, once every 5 s, and an idle window with steady prices draws no frame for them |
| 1a's bare window, the same | none, recorded | 10 frames, 92.23 ms, 150 MB and 150 MB |

The fixture's last bar has closed, so its idle run has the bottom bar's clock at most, one frame a minute. On
a live symbol the last bar is open, and the countdown to its close asks for a frame a second; the live runs
record what that costs. Their side panel is closed so that the watchlist's quotes, every 5 seconds, aren't in
the numbers. PR 3's review measured 172 to 192 MB and 20 to 30 ms of CPU in 10 s there, for the app and for
the bare window alike.

`cmd/tradecraft-desktop/perf.sh shell` makes the six runs and prints the table's numbers. Build, frame, fps and
footprint are measured as for 1a above, and build is the whole window's layout. The numbers are one run at
commit 8e38ec9 on an Apple M4 with macOS 26.6.2, at a load average of 2 to 3 from other apps.

The indicator pan is the run nearest its limits. In five more runs at a load of 3 to 4 its frame p99 was 7.22
to 7.46 ms and its peak 226 to 244 MB; at a load of 5 to 7 the p99 went to 8.4 ms and once to 11 ms, with a
median of 6.6 ms throughout. Three things brought it there from a 277 MB peak and a 7.84 ms p99:

- The price axis's labels of the last values and the countdown are painted glyph by glyph from kept paths
  (`axisValue`). Each was a new text in every frame of a pan, and Gio builds a new path for a text it hasn't
  drawn: 386 to 461 KB of garbage a frame, now 27 to 36 KB.
- An indicator's line has up to 8 straight pieces in one polygon where they are within 4 dp of each other
  (`strokePieces`), a third fewer sides. Gio encodes every side of a path again in each frame that moves the
  chart, 128 bytes a side: 5 MB a frame for the five lines before.
- The app's window lets Go's garbage grow to 35% of what is in use (`collectSooner`) and gives memory back
  after a load and after a large zoom out (`garbage` in `garbage.go`). 1a's bare window has 50% and
  `leavesGarbage` in `bare.go`.

The live window's 15 frames are the 10 of the countdown, which the bottom bar's clock shares, and one for each
of the 5 bars that Binance's socket sent in the 10 seconds, each with another close or volume. A bar that
repeats the last one asks for no frame. Both windows use 9 to 10 ms of CPU a frame, so the app's 62 ms more
are its 5 more frames.

PR 3's review measured 20 to 30 ms for the same 10 seconds, 2 to 3 ms a frame. Why a frame costs more now
isn't known. It does in the bare window too, which has no shell and no feed. The run was made at a load of 2
to 3, which may be a part of it; that wasn't tried. The two live rows are to be measured again on a quiet Mac
before the go/no-go on Gio, and until then they don't say what an open bar costs.

In CI the `perf` job runs `TestShellOpBuildBudget` (`internal/desktop/shell/perf_test.go`) with
`TRADECRAFT_PERF_BUDGET=ci`: the shell's layout in a 1280 × 832 dp window at 2× while the chart pans over
1,280 bars, without a GPU. It fails over twice the bounds, 3.0 ms p99 for candles alone and 6.0 ms with the
three indicators. With `TRADECRAFT_PERF_BUDGET=mac` the bounds are 1.5 and 3.0 ms.

## Stage 1c

Stage 1c changed what the desktop chart draws, not how: the axes have tradingview.com's 12 px text and bold prices,
the time axis goes on into the bars to come, the volume is under the candles and a quarter of the pane, a dotted line
is one image, and a candle isn't cut where the next one is over it. The window's runs above weren't made again: they
open windows on the Mac, which the owner was using. They are of 8e38ec9 and dd2f59c.

What was measured again is the layout without a window, as CI's `perf` job does, with `TRADECRAFT_PERF_BUDGET=mac`
on the reference Mac at commit 2942a00, 2026-12-09 at about 10:15 IST, at a load of about 2:

| Test | Bound | p50 | p99 |
| --- | --- | ---: | ---: |
| The shell's window panning 1,280 candles (`TestShellOpBuildBudget`) | 1.5 ms | 0.38 ms | 0.52 ms |
| The same with EMA 21, an RSI pane and a MACD pane | 3.0 ms | 1.14 ms | 1.30 ms |
| The chart alone, candles as rectangles (`TestOpBuildBudget`) | 1.5 ms | 0.29 ms | 0.36 ms |
| The chart alone, the slowest other type (step line as paths) | 3.0 ms | 0.63 ms | 0.68 ms |
| The chart alone with the three indicators in panes, as paths | 3.0 ms | 1.30 ms | 1.81 ms |

These are the time to lay out a frame, without the window's submission to the GPU, so they are below the build
numbers of the window's runs and not to be put beside them. Every one of the 38 cases is within its bound. The page's
numbers in Chrome are in [web-perf.md](web-perf.md).

## Stage 2: drawings

The drawing layer is recorded once per change and replayed: a frame in which only the pointer moves, or nothing
changes, builds nothing (`TestPointerFramesReplayTheLayer`, `TestSelectedDrawingIsIdle`), and an idle window
with 200 drawings, one selected, lays out no frame in 10 s (`TestIdleWithDrawingsAsksForNoFrames`). Building
it again allocates nothing more than a frame without drawings (`TestTheLayerReusesItsBuffers`).

The overview's bounds and what was measured so far, on the reference Mac (M-series, the 50,000-bar fixture at
2560 × 1664 px, 2×, about 1,280 bars in view), in tests and benchmarks, not yet in the window:

| What | Bound | Measured |
|---|---|---|
| The layer's build, 200 Trendlines in view, a third dashed (`TestDrawingsOpBuildBudget`) | p99 at most 1.0 ms (P); CI twice that | p50 162 µs, p99 176 µs (rects); p50 163 µs, p99 175 µs (paths) |
| A frame of a pan that builds the layer again (`BenchmarkLayoutPanningWithDrawings`) | frame p99 at most 8 ms | 460 µs/op (rects), 555 µs/op (paths), against 296 and 392 without drawings |
| Hit testing 1,000 drawings (`BenchmarkHit1000`, PR 1) | 100 µs, no allocation | as PR 1 |

### In the window and the page

Measured on 10 December 2026, 19:15 to 19:45 IST, on the reference Mac with nothing else running but the editor and
T3 Code, on the generated bars. `perf.sh drawings` gives the window generated drawings (`-shell -drawings N`: all 17
tools in turn over the last 1,200 bars) and measures idle and panning with 200 and with 1,000. The page was measured
in Chrome 158 through Playwright at 1280 × 800 and 2×, median of five, with `?bench=pan-drawings`, `idle-drawings`
(200 drawings) and `memory-drawings` (1,000).

| What | Bound | Window | Page |
|---|---|---|---|
| Idle for 10 s, 200 drawings | 0 frames | 0 frames, 0.58 ms of CPU | 0 frames |
| Idle for 10 s, 1,000 drawings | 0 frames | 0 frames, 0.61 ms of CPU | 0 frames |
| Footprint at 20 s and 30 s, 200 drawings | 150 MB idle | 88 and 88 MB | - |
| Footprint at 20 s and 30 s, 1,000 drawings | 150 MB idle | 93 and 93 MB | 64 MB of WebAssembly memory |
| Panning 1,280 bars, 200 drawings | build p99 3.0 ms, frame p99 8 ms, 59 fps (window); 55 fps (page) | build 1.27 ms, frame 5.54 ms, 60.0 fps, peak 211 MB | 59.6 fps, build p99 4.06 ms, frame p99 9.22 ms |
| Panning 1,280 bars, 1,000 drawings | as above | build 1.38 ms, frame 5.64 ms, 60.0 fps, peak 217 MB | - |
| First chart, cached | 1,000 ms | - | 233 ms |
| The page's program with gzip | 8,000,000 bytes; growth over stage 1c at most 400 KB (P) | - | **5,949,248 bytes, 536,961 over stage 1c** |

Every bound holds but the proposed growth. The page grew 537 KB over stage 1c's 5,412,287 bytes. PR 11 adds about
7 KB of it; the rest is stage 2's PRs 1 to 10, about 18,800 lines of Go in the shell, the chart, the drawings, the kit
and the icons that the page carries as the window does. Each page pan had one gap of about 120 ms between frames,
when the drawings are first laid out.

Not measured, because they take a person: a live symbol with 200 drawings for 60 s, and dragging one drawing.

## Stage 3: many charts

A window shows up to 16 charts. Each chart records its body and replays it, so a frame in which one chart pans
or only the pointer moves builds that chart's body alone (`TestPanningOneChartBuildsOneBody`), 16 idle charts ask
for no frame but the bottom bar's clock's (`TestSixteenChartsAskForNoFrames`), and at most four loads run at
once, the active chart's first (`TestAtMostFourLoadsAtOnce`). A chart hidden under a maximized one asks for no
frame for its live bars (`TestHiddenChartsAskForNoFrames`).

The overview's bounds for a grid, at 1280 × 800 and 2×, each chart on its own 3,000 bars of the fixture:

| What | Bound | Checked by | Measured |
|---|---|---|---|
| 16 charts idle for 10 s | no frame but the clock's | `TestSixteenChartsAskForNoFrames`; `perf.sh grid` | 0 frames and 0.55 ms of CPU over 10 s |
| The pointer over one of 16 charts | no body built again; the frame's op build p99 at most 2.0 ms over one chart's (CI 4.0 ms) | `TestGridOpBuildBudget` | on a busy M4 with `TRADECRAFT_PERF_BUDGET=ci`, not a measured run: p99 310 µs with 16 charts, 221 µs with one |
| Panning one of 16 charts | that chart's body only; frame p99 at most 8 ms | `TestPanningOneChartBuildsOneBody`; `perf.sh grid` | frame p99 5.67 ms, build p99 1.20 ms, 60 fps (276 bars in the active chart's sixteenth, 1,280 asked) |
| Footprint of 16 idle charts | at most 450 MB (P) | `perf.sh grid` | 111 MB at 20 s and at 29 s; 228 MB at its peak while one chart pans |

`perf.sh grid` opens the window as `-shell -fixture … -grid 16c4`: sixteen charts, each a slice of the fixture
that ends a quarter of 3,000 bars before the one before it (`fixtureData`, "DEMO~3"). It measures idle (footprint at
20 s and 29 s, CPU and frames over 10 s) and panning the active chart with 1,280 bars in view while the other 15
stay still. Crosshair sync is on in that layout (its default), so the idle run has it on; the pointer over one chart is timed by the shell's
`TestGridOpBuildBudget` in a test window, which CI's perf job runs, and `TestASyncedCrosshairRebuildsNoBody` shows that the
synced crosshair builds no chart's body. A click with time sync on is covered by `TestTimeSyncBuildsEachBodyOncePerFrame`
(each of 16 charts builds its body at most once in the frame after the click), by `TestTimeSyncClickOpBuildBudget` in CI's perf job (the op build of a click's frames), and in the window by `perf.sh grid`'s third run, below. Panning one of 16 charts under date range sync is covered the same way by `TestPanningOneOfSixteenUnderDateRangeSyncBuildsEachBodyOncePerFrame`.

Measured on 2026-12-14 on an Apple M4 with macOS 26.6.2, at commit 0eabd3bf, with `caffeinate -di cmd/tradecraft-desktop/perf.sh grid`:

| Run | Most bars in view | Build p99 | Frame p99 | fps | Peak footprint, MB | Footprint, MB | Idle over 10 s |
| --- | ---: | ---: | ---: | ---: | ---: | ---: | ---: |
| Shell, 16 charts of 3,000 bars, idle | - | - | - | - | - | 111 at 20 s, 111 at 29 s | 0.55 ms, 0 frames |
| Shell, 16 charts, panning one with 1,280 bars | 276 | 1.20 ms | 5.67 ms | 60.0 | 228 | - | - |

## Stage 3: bar replay

Sixteen charts replaying together at 10 steps a second, the overview's bound: one body build per chart per step,
and the frame's p99 at most 8 ms (P). A step shows once every chart has its cut and the indicators computed on
it, all in one frame, so no chart builds its body twice for a step (`TestSyncedReplayStepBuildsEachBodyOnce`, in
CI's perf job too), and playing asks for a frame at the next step's time and none between
(`TestPlayAsksForTimedFrames`).

| What | Bound | Checked by | Measured |
|---|---|---|---|
| A step of 16 synced charts at 10× | one body build per chart; the step's frame op build p99 at most 8 ms (CI 16 ms) | `TestSyncedReplayStepBuildsEachBodyOnce`; `TestReplayOpBuildBudget` | on an M4 with `TRADECRAFT_PERF_BUDGET=ci`, not a measured run: op build p99 2.37 ms over 200 steps, each chart on its own window of older bars |
| 16 charts playing at 10× in a window | frame p99 at most 8 ms | `perf.sh replay` | frame p99 not reported by this run (see below); CPU 2.25 s and 152 frames over 10 s, 235 MB; with an EMA 21 on each chart 2.71 s, 163 frames, 238 MB |

`perf.sh replay` opens the window as `-shell -fixture … -grid 16c4 -replay 10`: the measured layout has a replay of
all its charts 20,000 bars before the fixture's end, which the shell resumes paused and the window plays once the
charts show, each chart asking `CandlesBefore` for its window and its pages as a replay into the past does. Since
the review's fix round `-replay` measures itself: from the first step shown, for 10 s, it times each frame's build
and its total with the submission as the pan benchmark does, counts the steps shown against the 100 that 10 a
second asks for and the body builds per chart and step, and prints them as `BENCH` lines, which `perf.sh` reads
with the peak footprint; without indicators and with an EMA 21 on each chart. That run waits for the reference
Mac. The run before it, which measured footprint, CPU and frames over 10 s:

Measured on 2026-12-14 on an Apple M4 with macOS 26.6.2, at commit a14e855c, with `caffeinate -di cmd/tradecraft-desktop/perf.sh replay`:

| Run | Footprint, MB | Playing over 10 s |
| --- | ---: | ---: |
| Shell, 16 charts replaying at 10x | 235 at 20 s, 235 at 29 s | 2247.24 ms of CPU, 152 frames |
| Shell, 16 charts replaying at 10x, EMA 21 on each | 237 at 20 s, 238 at 29 s | 2711.98 ms of CPU, 163 frames |

About 100 steps in 10 s took 152 frames, so playing asks for few frames beyond the steps.

The first timed run, on 2026-12-15 at commit c0e6af34 with the load average about 7, missed the bound:

| Run | Steps shown of expected | Body builds per chart and step | Build p99 | Frame p99 | Peak footprint, MB |
| --- | ---: | ---: | ---: | ---: | ---: |
| Shell, 16 charts replaying at 10x | 87 of 100 | 1.00 | 13.40 ms | 19.57 ms | 227 |
| Shell, 16 charts replaying at 10x, EMA 21 on each | 75 of 100 | 1.00 | 13.08 ms | 20.23 ms | 269 |

Where a step's time goes, from a CPU profile of `TestReplayOpBuildBudget` (16 charts at 2×, every chart on its own window): the 16 charts' Layout is about half of it, their body builds and the axes; a quarter was the chart's time-axis work after the cut moved (`computeScales`, `axisTimes`), and most of that was clearing newly allocated memory: every step made each chart's display again in new arrays, filled the time axis' weights of all its 3,000 bars again and made the bars to come and their weights again in new arrays; an eighth was `SetReplay` itself; the legends' and price tags' text is most of the rest. Since then a step makes the display in the old one's arrays, a cut that moves on keeps the times and weights of the bars before it and fills only the new ones', and the bars to come grow the times' own array once instead of a new one each time. In-process, under the same load, a step's op build went from p50 2.5 to 2.9 ms and p99 3.0 to 5.7 ms (three runs) to p50 2.1 to 2.3 ms and p99 2.6 to 2.8 ms.

That is far under the 13.4 ms the window measured. The window's run also timed the frames while the charts still waited for their windows of older bars, which load as the replay starts (87 steps shown of 100 says it waited), so `-replay` now starts timing at the first step after every chart has its bars and prints the time until then apart. Whether the rest of the gap is the window's own (its GPU submission is the 6 ms between build and frame p99) or the load the run had takes a run on the reference Mac with a low load.

Measured on 2026-12-15 on an Apple M4 with macOS 26.6.2, at commit 5970dfe9, with the load average at 1.9 and `caffeinate -di cmd/tradecraft-desktop/perf.sh replay`:

| Run | Until every chart had its bars | Steps shown of expected | Body builds per chart and step | Build p99 | Frame p99 | Peak footprint, MB |
| --- | ---: | ---: | ---: | ---: | ---: | ---: |
| Shell, 16 charts replaying at 10x | 148.79 ms | 86 of 100 | 1.00 | 2.68 ms | 5.96 ms | 202 |
| Shell, 16 charts replaying at 10x, EMA 21 on each | 133.50 ms | 75 of 100 | 1.00 | 2.69 ms | 6.45 ms | 207 |

The frame bound holds: frame p99 5.96 and 6.45 ms, of at most 8 ms. The build is what the test measures in-process, so the first run's 13.4 ms was its load and the start it timed.

The steps shown say the replay played slow: about 8.6 and 7.5 steps a second at 10. Each step was asked for a step's time after the one before had shown, so the frame that shows a step, and the run of the studies an EMA makes it wait for, were added to every step's time. The next step is now due a step's time after the one before was due, on the speed's clock, whenever that one shows; a step that waits for its studies delays only itself, and one more than a step late starts the clock again from now rather than catching up in a burst. `TestPlayingKeepsTheSpeed` plays 10 s at 10 with an EMA, each step shown a frame of 10 ms after it was asked for: 90 steps showed before, about 100 since. The measured run of that waits for the reference Mac.

Measured again on 2026-12-15 on an Apple M4 with macOS 26.6.2, at commit ca7ca44d, after playing was put on the speed's clock, with the load average at 2.1 and `caffeinate -di cmd/tradecraft-desktop/perf.sh replay`:

| Run | Until every chart had its bars | Steps shown of expected | Body builds per chart and step | Build p99 | Frame p99 | Peak footprint, MB |
| --- | ---: | ---: | ---: | ---: | ---: | ---: |
| Shell, 16 charts replaying at 10x | 148.85 ms | 101 of 100 | 1.00 | 2.40 ms | 5.76 ms | 172 |
| Shell, 16 charts replaying at 10x, EMA 21 on each | 133.52 ms | 100 of 100 | 1.00 | 2.26 ms | 6.32 ms | 207 |

Both runs keep the speed and stay within the 8 ms frame bound, with one body build per chart and step.

## Generated fixture

Every table above was measured on 50,000 hourly bars recorded from Binance. Since stage 5's first pull request the
fixture file (`internal/desktop/chart/fixture/btcusdt-1h-50k.csv.gz`, same name and shape) holds generated bars:
the same 50,000 rows, but with prices between about 9,800 and 69,800, twelve
stretches of up to 48 hours with no bars, which an exchange outage leaves and the recorded file never had, and a
symbol that reads `DEMO`. The bar count, which sets what a frame builds, is the same. The tables above stay as
they were measured.

The generated bars were measured on 10 December 2026, 17:45 to 18:30 IST, at commit 76bcd20, on the reference Mac
with nothing else running but the editor and T3 Code, the Mac kept awake (`caffeinate -di`).

| | Limit | Generated bars, as the app draws by default |
| --- | --- | --- |
| Build p99, candles | 1.5 ms | 1.17 ms |
| Build p99, other types | 3.0 ms | 1.90 ms at most (Kagi, zoomed out) |
| Frame p99 | 8 ms | 7.17 ms at most (hollow candles, zoomed out) |
| Frames per second while panning | 59.0 | 59.9 at least |
| Footprint, idle | 150 MB | 65 MB |
| Idle for 10 s | 0 ms of CPU, 0 frames | **0.32 ms**, 0 frames |
| Peak footprint, 1,280 bars in view | 250 MB | **251 MB** (area); 255 MB in a second run of area alone |
| Peak footprint, zoomed out | 300 MB | 263 MB at most (area) |
| Footprint 30 s after panning | 20 MB over idle | **42 MB over idle** (candles, 107 MB) |

Area with 1,280 bars in view now misses its limit: 242 MB on the recorded bars, 251 and 255 MB on these. The app
didn't change between the two, only the bars. The other two misses are the ones described above.

`perf.sh`, every type:

| Type | Run | Drawn as | Most bars in view | Build p99 | Frame p99 | fps | Peak footprint, MB | Footprint 30s after panning, MB | Idle CPU over 10 s |
| --- | --- | --- | ---: | ---: | ---: | ---: | ---: | ---: | ---: |
| candles | idle | rects | - | - | - | - | 65 at 20 s, 65 at 29 s | - | 0.32 ms, 0 frames |
| candles | panning, 1,280 bars | rects | 1281 | 1.17 ms | 5.28 ms | 60.0 | 206 | 107 | - |
| candles | panning, zoomed out | rects | 2405 | 1.17 ms | 6.33 ms | 60.0 | 217 | - | - |
| candles | panning, 1,280 bars | paths | 1281 | 1.67 ms | 4.49 ms | 60.0 | 247 | 141 | - |
| candles | panning, zoomed out | paths | 2405 | 2.10 ms | 5.24 ms | 60.0 | 256 | - | - |
| hollow | panning, 1,280 bars | rects | 1281 | 0.96 ms | 5.89 ms | 60.0 | 210 | 110 | - |
| hollow | panning, zoomed out | rects | 2405 | 1.16 ms | 7.17 ms | 60.0 | 226 | - | - |
| hollow | panning, 1,280 bars | paths | 1281 | 1.81 ms | 4.82 ms | 60.0 | 263 | 154 | - |
| hollow | panning, zoomed out | paths | 2405 | 2.16 ms | 5.47 ms | 60.0 | 273 | - | - |
| bars | panning, 1,280 bars | rects | 1281 | 1.04 ms | 5.15 ms | 60.0 | 204 | 106 | - |
| bars | panning, zoomed out | rects | 2405 | 1.05 ms | 6.39 ms | 60.0 | 220 | - | - |
| bars | panning, 1,280 bars | paths | 1281 | 1.68 ms | 4.81 ms | 60.0 | 238 | 135 | - |
| bars | panning, zoomed out | paths | 2405 | 2.00 ms | 5.32 ms | 60.0 | 251 | - | - |
| heikin | panning, 1,280 bars | rects | 1281 | 1.17 ms | 5.29 ms | 60.0 | 208 | 108 | - |
| heikin | panning, zoomed out | rects | 2405 | 1.23 ms | 6.26 ms | 60.0 | 219 | - | - |
| heikin | panning, 1,280 bars | paths | 1281 | 1.68 ms | 4.34 ms | 60.0 | 247 | 142 | - |
| heikin | panning, zoomed out | paths | 2405 | 1.98 ms | 4.75 ms | 60.0 | 241 | - | - |
| line | panning, 1,280 bars | rects | 1281 | 1.38 ms | 5.10 ms | 60.0 | 215 | 114 | - |
| line | panning, zoomed out | rects | 2405 | 1.62 ms | 5.90 ms | 60.0 | 230 | - | - |
| line | panning, 1,280 bars | paths | 1281 | 1.66 ms | 4.84 ms | 60.0 | 230 | 130 | - |
| line | panning, zoomed out | paths | 2405 | 1.96 ms | 5.30 ms | 60.0 | 240 | - | - |
| linemarkers | panning, 1,280 bars | rects | 1281 | 1.51 ms | 5.58 ms | 60.0 | 232 | 121 | - |
| linemarkers | panning, zoomed out | rects | 2405 | 1.82 ms | 6.39 ms | 60.0 | 234 | - | - |
| linemarkers | panning, 1,280 bars | paths | 1281 | 1.73 ms | 4.86 ms | 60.0 | 275 | 147 | - |
| linemarkers | panning, zoomed out | paths | 2405 | 1.95 ms | 5.49 ms | 60.0 | 284 | - | - |
| step | panning, 1,280 bars | rects | 1281 | 1.64 ms | 5.49 ms | 60.0 | 225 | 120 | - |
| step | panning, zoomed out | rects | 2405 | 1.88 ms | 6.41 ms | 60.0 | 246 | - | - |
| step | panning, 1,280 bars | paths | 1281 | 1.77 ms | 5.07 ms | 60.0 | 225 | 123 | - |
| step | panning, zoomed out | paths | 2405 | 2.99 ms | 6.80 ms | 59.7 | 264 | - | - |
| area | panning, 1,280 bars | rects | 1281 | 1.41 ms | 5.10 ms | 59.9 | 251 | 131 | - |
| area | panning, zoomed out | rects | 2405 | 1.57 ms | 6.04 ms | 60.0 | 263 | - | - |
| area | panning, 1,280 bars | paths | 1281 | 1.57 ms | 4.53 ms | 60.0 | 416 | 204 | - |
| area | panning, zoomed out | paths | 2405 | 1.81 ms | 5.08 ms | 60.0 | 396 | - | - |
| baseline | panning, 1,280 bars | rects | 1281 | 1.42 ms | 5.16 ms | 60.0 | 230 | 121 | - |
| baseline | panning, zoomed out | rects | 2405 | 1.59 ms | 5.87 ms | 60.0 | 248 | - | - |
| baseline | panning, 1,280 bars | paths | 1281 | 1.56 ms | 4.49 ms | 60.0 | 265 | 154 | - |
| baseline | panning, zoomed out | paths | 2405 | 1.80 ms | 5.15 ms | 60.0 | 273 | - | - |
| columns | panning, 1,280 bars | rects | 1281 | 0.92 ms | 4.93 ms | 60.0 | 201 | 103 | - |
| columns | panning, zoomed out | rects | 2401 | 0.99 ms | 5.69 ms | 60.0 | 211 | - | - |
| columns | panning, 1,280 bars | paths | 1281 | 1.59 ms | 4.57 ms | 60.0 | 229 | 128 | - |
| columns | panning, zoomed out | paths | 2401 | 1.80 ms | 4.91 ms | 60.0 | 232 | - | - |
| renko | panning, 1,280 bars | rects | 1281 | 1.13 ms | 4.81 ms | 60.0 | 203 | 105 | - |
| renko | panning, zoomed out | rects | 2405 | 1.05 ms | 5.79 ms | 60.0 | 213 | - | - |
| renko | panning, 1,280 bars | paths | 1281 | 2.36 ms | 5.73 ms | 60.0 | 233 | 130 | - |
| renko | panning, zoomed out | paths | 2405 | 1.80 ms | 4.76 ms | 60.0 | 240 | - | - |
| linebreak | panning, 1,280 bars | rects | 1281 | 1.15 ms | 4.95 ms | 60.0 | 202 | 105 | - |
| linebreak | panning, zoomed out | rects | 2405 | 1.14 ms | 5.84 ms | 60.0 | 213 | - | - |
| linebreak | panning, 1,280 bars | paths | 1281 | 2.43 ms | 5.73 ms | 60.0 | 235 | 132 | - |
| linebreak | panning, zoomed out | paths | 2405 | 1.89 ms | 4.69 ms | 60.0 | 243 | - | - |
| range | panning, 1,280 bars | rects | 1281 | 1.11 ms | 5.22 ms | 60.0 | 211 | 114 | - |
| range | panning, zoomed out | rects | 2405 | 1.21 ms | 6.39 ms | 60.0 | 223 | - | - |
| range | panning, 1,280 bars | paths | 1281 | 1.83 ms | 5.00 ms | 60.0 | 249 | 144 | - |
| range | panning, zoomed out | paths | 2405 | 2.05 ms | 5.12 ms | 60.0 | 263 | - | - |
| kagi | panning, 1,280 bars | rects | 1281 | 1.58 ms | 5.16 ms | 60.0 | 241 | 135 | - |
| kagi | panning, zoomed out | rects | 2405 | 1.90 ms | 5.63 ms | 60.0 | 262 | - | - |
| kagi | panning, 1,280 bars | paths | 1281 | 1.61 ms | 4.63 ms | 60.0 | 257 | 142 | - |
| kagi | panning, zoomed out | paths | 2405 | 1.98 ms | 5.42 ms | 60.0 | 255 | - | - |
| pnf | panning, 1,280 bars | rects | 1281 | 1.04 ms | 5.00 ms | 60.0 | 208 | 109 | - |
| pnf | panning, zoomed out | rects | 1458 | 0.90 ms | 5.22 ms | 60.0 | 210 | - | - |
| pnf | panning, 1,280 bars | paths | 1281 | 2.17 ms | 5.33 ms | 60.0 | 236 | 127 | - |
| pnf | panning, zoomed out | paths | 1458 | 1.46 ms | 4.55 ms | 60.0 | 261 | - | - |

`perf.sh shell`, the app's whole window:

| Run | Most bars in view | Build p99 | Frame p99 | fps | Peak footprint, MB | Footprint, MB | Idle over 10 s |
| --- | ---: | ---: | ---: | ---: | ---: | ---: | ---: |
| Shell, fixture, idle: watchlist, EMA 21, RSI | - | - | - | - | - | 85 at 20 s, 85 at 29 s | 0.62 ms, 0 frames |
| Shell, panning 1,280 bars | 1281 | 1.20 ms | 5.53 ms | 60.0 | 209 | - | - |
| Shell, panning 1,280 bars: EMA 21, RSI, MACD | 1278 | 1.94 ms | 7.14 ms | 60.0 | 238 | - | - |
| Shell, panning zoomed out | 1593 | 1.12 ms | 5.68 ms | 60.0 | 211 | - | - |
| Shell, BINANCE:BTCUSDT 1D, idle, live | - | - | - | - | - | 192 at 20 s, 192 at 29 s | 139.56 ms, 15 frames |
| 1a's bare window, BINANCE:BTCUSDT 1D, idle, live | - | - | - | - | - | 189 at 20 s, 149 at 29 s | 93.49 ms, 10 frames |


### Stage 3: sync in a layout

Measured on 2026-12-14 on an Apple M4 with macOS 26.6.2, at commit 62905745, with `caffeinate -di cmd/tradecraft-desktop/perf.sh grid`, crosshair sync on (the layout's default) and the status line's sync button on every chart. The machine was running CI builds and other work at the same time, so the panning row is a busy run:

| Run | Most bars in view | Build p99 | Frame p99 | fps | Peak footprint, MB | Footprint, MB | Idle over 10 s |
| --- | ---: | ---: | ---: | ---: | ---: | ---: | ---: |
| Shell, 16 charts of 3,000 bars, idle | - | - | - | - | - | 133 at 20 s, 133 at 29 s | 0.54 ms, 0 frames |
| Shell, 16 charts, panning one with 1,280 bars | 276 | 1.31 ms | 7.74 ms | 59.9 | 232 | - | - |

Both are inside the overview's bounds (no frame but the clock's while idle; panning frame p99 at most 8 ms).

### Stage 3: a click with time sync on

`perf.sh grid` runs the window as `-shell -fixture … -grid 16c4 -sync-click`: the layout has time sync on, and its
charts the same stretch of time (each ends 75 bars before the one before it, `DEMO~k/40`, so that a click's moment
is on every chart; with the quarter slices of the other runs the oldest and the newest share no hour). Once every
chart shows its bars, the window clicks the last chart in every other frame for 10 s, at two places in turn
(`Shell.ClickForTime`), and each click moves the other 15. `TestTimeSyncClickOpBuildBudget` does the same in a test
window without a GPU.

Measured on 2026-12-16 between 00:31 and 00:35 IST on the reference Mac at commit d68dac86 and 701bc497, **at a load
average of 5 to 11** from other agents' builds and tests:

| Run | Clicks | Build p50, p99 | Frame p50, p99 | Bound |
| --- | --- | ---: | ---: | --- |
| `TestTimeSyncClickOpBuildBudget`, 200 clicks, op build only | 1.00 body builds per chart and click | 1.10, 1.54 ms (the moving frames) | - | 12 ms (CI 24) |
| `perf.sh grid`, 16 charts, a click in every other frame | 293, 1.00 body builds per chart and click | -, 4.23 ms | -, **24.58 ms** | frame p99 12 ms (P) |
| The same, run alone | 301 | 2.38, 3.55 ms | 14.40, **18.13 ms**; the moving frames 15.17, 18.36 ms | |
| The same with the pointer only, no click (`-sync-hover`; measured with a trial build of it before the flag was added) | 0 body builds | 1.65, 2.69 ms | 12.57, **17.66 ms** | the pointer over one of 16: frame p99 8 ms |

Measured again on 2026-12-16 at 01:03 to 01:05 IST at commit 9d503f09, with `caffeinate -di cmd/tradecraft-desktop/perf.sh grid`,
at a load average of 2.8 to 4.0:

| Run | Most bars in view | Build p99 | Frame p99 | fps | Peak footprint, MB | Footprint, MB | Idle over 10 s |
| --- | ---: | ---: | ---: | ---: | ---: | ---: | ---: |
| Shell, 16 charts of 3,000 bars, idle | - | - | - | - | - | 116 at 20 s, 116 at 29 s | 0.32 ms, 0 frames |
| Shell, 16 charts, panning one with 1,280 bars | 276 | 1.25 ms | 6.11 ms | 60.0 | 231 | - | - |
| Shell, 16 charts, time sync, a click in every other frame | 300 clicks, 1.00 body builds per chart and click | 1.73 ms | **8.18 ms** | - | 247 | - | - |
| Shell, 16 charts, the pointer moving over one, no click | 301 moves, 0.00 body builds | 1.40 ms | **7.94 ms** | - | 244 | - | - |

At that load both hold: the click's frames have 8.18 ms at p99 against 12 ms, and the pointer's 7.94 ms against
8 ms, with little to spare. So the misses of the first runs were the load's. Where the time goes when the Mac is
busy: a CPU profile of the click run at a load of 5 to 8 (10 s, 600 frames) has 2.0 s in Metal's `newBuffer` and
2.2 s in `CFRelease` under Gio's `gpu.buildPath` and `opCache.frame`. Every frame makes new vertex buffers for the
paths it hasn't drawn before and frees those of the frame before: with the crosshair synced, each of the 16 charts
draws a new crosshair with its time label and its legend another bar's values, as new text. Keeping such paths from frame
to frame is what "Stage 3: paths kept between frames" below did, after these runs; the runs above are of the window
before it.

### Stage 3: paths kept between frames

The window lays out every frame in full, and only the charts' bodies and legends were recorded into op lists
that last. Everything else, the window's icons, its rounded buttons, the corners of each chart, the price
axes' label boxes and the shadow of the navigation buttons, was recorded into the frame's own ops. Gio v0.10.3
keeps a path's vertex buffer under the op list it is in, its place there and the list's version, and frees it
after a frame that doesn't draw it, so each of those was a new Metal buffer, made and freed again, in every
frame. With 16 charts that was 135 to 151 new paths in a frame in which nothing moved, and up to 257 when the
pointer moved (with the navigation buttons showing, 219 in a still frame). The CPU profile of the pointer
moving over one of 16 charts had about 4 s of 10 in Metal's `newBuffer` and `CFRelease`.

Package `kept` now records each such path once, into an op list of its own that is never reset, under a key
of everything it is made from: an icon and its size, a rounded rectangle, a corner of a ring, an ellipse. It
is drawn with the same coordinates and transform as before, so its pixels are the same: on this Mac all 662
images of `TestGolden` (chart, kit, shell, tabs), drawn with `-golden-local` before and after, are identical to
the last channel value. `TestAMovingPointerMakesFewNewPaths` (shell) counts the new paths of each frame with
`kittest.Paths`: none in a frame in which nothing moved, and at most 32 in one in which the pointer moved
(measured: at most 26, 3 on average). What is still new is what shows a new value: the crosshair's time
label, a label box where the pointer hasn't been yet, and glyphs of the legends' values, which the chart keeps
but Gio forgets after a frame that doesn't draw them.

Measured on 2026-12-16 on the reference M4 at commit 0bc5865c (stage 3's PR 12, which has `-sync-click`)
before and with this change on top, with `caffeinate -di tradecraft-desktop -shell -fixture … -sync-click
-grid 16c4`: the click run as `perf.sh grid` has it, and a pointer run of the same window that clicks once to
bring the charts to the same moment and then moves the pointer across the last chart in every frame, without
clicking, so that the other 15 show the synced crosshair. The pointer run is a local change to `-sync-click`
for this measurement and isn't in the repository. Before and after ran in turn, four times each, with the load
average beside each run; the machine was shared with other agents. Frame is layout and submission, in ms:

| Run | Load | Frame p50 | Frame p99 | Build p99 |
| --- | ---: | ---: | ---: | ---: |
| Pointer, before | 3.6, 3.9, 3.6, 5.1 | 5.93, 6.23, 6.45, 6.47 | 7.68, 8.38, 18.19, 8.38 | 1.44, 1.15, 3.11, 1.16 |
| Pointer, after | 3.7, 4.3, 6.2, 5.1 | 2.85, 4.45, 2.73, 4.75 | 4.53, 5.75, 6.05, 5.96 | 1.40, 1.27, 1.18, 1.34 |
| Time-synced click, before | 3.7, 4.0, 5.7, 4.6 | 6.81, 6.88, 6.82, 6.82 | 8.27, 8.59, 8.44, 8.44 | 1.72, 1.75, 1.73, 1.59 |
| Time-synced click, after | 3.9, 3.9, 5.6, 4.5 | 4.58, 4.47, 4.57, 4.69 | 6.13, 6.03, 6.11, 6.11 | 1.70, 1.63, 1.78, 1.73 |

Both are inside their bounds now: the pointer over one of 16 charts at most 8 ms, a time-synced click at most
12 ms. The click still builds each other chart's body once (1.00 body builds per chart and click). In the
pointer run's profile after the change, Metal's buffer calls fell from about 2.2 s to about 1.1 s of the 10 s
(at a load of about 4); what is left is the legends' glyphs.

### Stage 3: an inactive tab

`perf.sh tabs` runs the window as `-shell -fixture … -tabs 1` and `-tabs 5`: tabs of four charts, each chart on its own
3,000 bars, each tab shown until its charts have their bars and then hidden, and the first shown again. It reads the
footprint 20 s and 29 s after that. Four tabs are hidden in the second run, so a quarter of the difference is one.

Measured on 2026-12-16 at 01:05 IST at commit 9d503f09, with `caffeinate -di cmd/tradecraft-desktop/perf.sh tabs`,
at a load average of 3.2 to 4.2:

| Run | Footprint, MB |
| --- | ---: |
| Shell, one tab of 4 charts | 93 at 20 s, 93 at 29 s |
| Shell, 5 tabs of 4 charts, the first shown | 114 at 20 s, 114 at 29 s |

Four hidden tabs add 21 MB, about 5.25 MB each, against the bound of 40 MB a tab (P). A first run at 00:29 at a
load of 9 to 12 had 110 and 112 to 119 MB, still rising, and isn't to be used. The measured shell's charts are
slices of one array of the fixture's bars, which the shell copies only when it changes them, so a hidden tab here
doesn't pay for its own bars; a tab on the network would, about 0.6 MB for 12,000 bars, and is still far within the
bound.

What is checked without a window: a hidden tab stops every chart's feed and asks for no frame (`TestAHiddenTabStopsItsFeeds`, `TestHiddenAsksForNoFrames`), and a tab that was never shown has no shell at all (`TestLaunchOpensTheSavedWindows`). The estimate written before `-tabs` existed, some 8 MB a hidden tab from the footprint of 16 charts, is replaced by the run above.

## Stage 4

Measured on 2026-12-16 between 19:27 and 19:36 IST, at commit 885d0b60 with PR 16's tests, on the reference Mac at a
load average of 3.9 to 4.9 for the alerts and the hub and of 8.9 for the panels' tests (another program's tests ran
then). These are the Go tests and benchmarks that hold the overview's bounds, run with `TRADECRAFT_PERF_BUDGET=mac`, not
windows on the screen.

| What | Bound | Measured | Where |
| --- | --- | ---: | --- |
| 2,000 active alerts on 500 symbols, one live update: that symbol's alerts checked, p99 | 2 ms | 34 to 46 µs in three runs of 2,000 updates (8.5 to 9.7 µs mean) | `go test ./internal/alerts -bench AnUpdateChecksOneSymbol -benchtime 2000x -count 3` |
| The hub with 3 pages of 16 charts | one upstream stream per symbol and interval | one | `TestThreePagesShareOneStream` in `internal/hub` and `internal/server` |
| Screener with 6,000 rows: sorting | 20 ms | 6.0 ms | `TestSortingSixThousandRows` |
| The same: a frame of scrolling, p99 | 8 ms | 5.7 ms (p50 0.6 ms, 246 frames) | `TestScrollingSixThousandRowsStaysInAFrame` |
| Heatmap of 500 tiles: layout | 4 ms | 0.03 ms | `TestTheTreemapLaysOutFiveHundredTiles` |
| An open panel that updates | no chart body rebuilt | none | `TestAPanelUpdateRebuildsNoChart` |
| Idle with each rail page open in turn (watchlist, Alerts, Object tree, Screeners, the editor, Calendars) and the Trading panel at the bottom, ten minutes each | no frame but the clock's | the clock's only | `TestIdleWithEveryPanelAsksForNoFrames` |
| A hidden tab | no frame, nothing asked | none | `TestHiddenAsksForNoFrames`, `TestAHiddenTabStopsItsFeeds` |

The page's numbers for the same panels are in [web-perf.md](web-perf.md), "Stage 4: the limits".

Not measured: three windows of four tabs each on the screen, idle for 10 s, with `perf.sh`. `perf.sh` has no mode with
stage 4's panels open yet, and the idle frames of one window are counted by the test above on the kit's test window; the
windows' footprint and CPU with every panel open are left for a `perf.sh` mode of their own.
