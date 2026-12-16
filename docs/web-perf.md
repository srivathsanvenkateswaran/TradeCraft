# The page at /app: measurements in a browser

The page measures itself when its address has `?bench=`, and [`build/webbench`](../build/webbench) serves it the
50,000 one-hour bars that the desktop app is measured with ([desktop-perf.md](desktop-perf.md)). The limits come
from the [design](superpowers/specs/2026-12-06-native-desktop-design.md) and hold for Chrome on the reference Mac
(Apple M4, the built-in display at 2× and 60 Hz) in a page of 1280 × 800. Firefox and Safari are recorded, without
a limit.

## Results

2026-12-09, 10:06 to 10:12 IST, commit 2942a00, the last commit of stage 1c that changes the page, on the reference Mac at a
load of about 2: a Firefox tab of the owner's held one core all the time. Chrome 158 was driven by Playwright with the page
set to 1280 × 800 at 2×. Every number is the median of five runs. Firefox and WebKit on the Mac are in [their own section](#firefox-and-webkit-on-the-mac) below, taken later at another commit; Safari itself isn't measured yet.

| | Limit in Chrome | Chrome | Firefox | Safari |
| --- | --- | ---: | ---: | ---: |
| Version | | 158 | | |
| Size of the program with gzip (`build.json`) | 8,000,000 bytes | 5,412,287 | | |
| First chart, first visit, median of five | 2,000 ms | 233 ms | | |
| First chart, cached, median of five | 1,000 ms | 252 ms | | |
| Panning 1,280 candles | 55 fps | 60.1 fps | | |
| Idle for 10 s, EMA 21 and RSI on the chart | 0 frames | 0 | | |

One of the five idle runs had 1 frame. The bottom bar's clock draws one when the minute changes.

The server is on the same Mac, so the first visit has no network in it: the 5.4 MB came within 40 to 116 ms. From
another computer the download adds its own time. The first of the five first visits took 417 ms. In the other four
Chrome had already run the program once, which `-fresh` doesn't undo.

Recorded, without a limit:

| | Chrome | Firefox | Safari |
| --- | ---: | ---: | ---: |
| Panning 1,280 candles: between frames p50, p99, longest | 16.7, 18.8, 19.8 ms | | |
| The same: build p50, p99, frame p50, p99 | 2.7, 3.7, 7.0, 8.4 ms | | |
| Panning with EMA 21, an RSI pane and a MACD pane: fps | 60.0 | | |
| The same: between frames p50, p99, longest | 16.7, 18.5, 31.4 ms | | |
| The same: build p50, p99, frame p50, p99 | 5.6, 6.6, 13.2, 15.4 ms | | |
| Panning with a custom indicator and a live bar every 2 s: fps, runs of the indicator | 58.8, 4 | | |
| The same: between frames p50, p99, longest | 16.7, 52.9, 67.2 ms | | |
| Decoding the answer with 50,000 bars: the first time, p50, longest | 95.1, 92.3, 96.1 ms | | |
| `Update` of a state with 5,000 drawings: the first time, p50, longest | 32.0, 28.1, 32.8 ms | | |
| Memory after a pan (`memoryMB`) | 43 MB, 69 MB with the indicators | | |
| Smallest step of the clock (`clockMs`), with `?bench=pan` and with `?bench=load` | 0.005, 0.1 ms | | |

The earlier measurements, at cdcef42 (the first chart), 3103260 (decoding and `Update`) and 11d6f93 (the pans), had
249 and 253 ms for the first chart, 60.1 fps for both pans, and the same decoding and `Update` within a few ms.

`Update` took 24.5 to 26.5 ms the first time and 27 ms after that until the page drew rectangles as paths, and 32 and
28 since. None of its code changed. In Node the 20 updates allocate 296 MB with and without the paths, and Go collects
garbage 10 or 11 times during them. The first `Update` takes 22 to 26 ms without a collection and 36 to 38 with one. What
the drawing leaves in memory decides where the first collection falls. The same wasn't traced in Chrome.

## Firefox and WebKit on the Mac

2026-12-10, commit 78346d8, on the bars recorded from Binance (before the generated fixture below), on the reference Mac (Apple M4, 10 cores, 16 GB) with the load average at about 2 the whole
time: another agent was running Go tests, so every number here is noisy, and nothing in this section changes a limit.
The page was 1280 × 800 at 2× in each run (the result's `window` says `1280x800@2`), served by `go run ./build/webbench`
(`-fresh` for the first visits), headless, and every number is the median of five runs. The program is 5,943,850 bytes
with gzip at this commit, where the Chrome numbers above were taken at 2942a00 with 5,412,287.

Three browsers were driven, and the first two are not the same Firefox:

- **Firefox 162.0**, the one installed on this Mac, started with its own temporary profile and driven over WebDriver BiDi
  (it is the owner's Firefox, but not the owner's profile or windows). The viewport was set to 1280 × 800 at 2× through
  BiDi. `programBytes` is no use here: Firefox reports the whole size in `transferSize` also for a page it revalidated.
- **Firefox 132.0 as Playwright 1.49.1 ships it**, a patched build from late 2024. On the program's own work it is 5 to 8 times
  slower than Firefox 162. Playwright's way of setting a pixel ratio gave `?bench=pan` and `?bench=idle` a ratio of 1 in
  this build and `?bench=load` 2, so those pages were loaded with `waitUntil: 'commit'` and then
  `setViewportSize`, which gave 2 in all 30 runs. The first set of pans at ratio 1 had 25.8 fps, and a headed run
  gave the same fps as the headless one (18.8).
- **WebKit 18.2 as Playwright ships it.** This is the engine Safari uses, not Safari: Safari on this Mac is 26.x, and
  its numbers are still to be taken by the owner.

None of the three engines reports a cached load the way Chrome does: `programBytes` was the whole 5,943,850 in every run,
also for a page the browser had. So "cached" below only means that the server was started without `-fresh` and the page
was loaded again, three times before the five that count in the two Playwright builds, and in Firefox 162 five times in
a row after the first visit. It did not fall for Playwright's builds (1,691 and 1,706 ms, 359 and 359 ms), and it fell
from 446 to 390 ms in Firefox 162.

| | Limit in Chrome | Chrome 158 | Firefox 162 | Firefox 132 (Playwright) | WebKit 18.2 (Playwright) |
| --- | --- | ---: | ---: | ---: | ---: |
| First chart, first visit | 2,000 ms | 233 ms | 446 ms (one visit) | 1,691 ms | 359 ms |
| First chart, cached | 1,000 ms | 252 ms | 390 ms | 1,706 ms | 359 ms |
| Panning 1,280 candles | 55 fps | 60.1 fps | 60.0 fps | 18.5 fps | 60.0 fps |
| The same with EMA 21, RSI and MACD | none | 60.0 fps | 51.4 fps | 8.5 fps | 44.1 fps |
| Idle for 10 s, EMA 21 and RSI | 0 frames | 0 | 0 (one run had 1) | 0 | 0 (one run had 1) |

The limits are Chrome's, and the design gives Firefox and Safari none. Against them, for orientation only: Firefox 132 is
below the panning limit (18.5 fps against 55) and above the cached-load limit (1,706 ms against 1,000); Firefox 162 and
WebKit meet both. One idle run in Firefox 162 and one in WebKit had 1 frame, which is the clock's minute, as in Chrome.

Recorded, without a limit:

| | Chrome 158 | Firefox 162 | Firefox 132 (Playwright) | WebKit 18.2 (Playwright) |
| --- | ---: | ---: | ---: | ---: |
| Panning 1,280 candles: between frames p50, p99, longest | 16.7, 18.8, 19.8 ms | 16.7, 18.7, 22.9 ms | 52.9, 89.3, 121.0 ms | 16.6, 19.5, 23.9 ms |
| The same: build p50, p99, frame p50, p99 | 2.7, 3.7, 7.0, 8.4 ms | 3.3, 4.4, 8.8, 10.9 ms | 21.3, 30.8, 52.0, 70.9 ms | 2.9, 4.7, 8.0, 10.9 ms |
| Panning with EMA 21, an RSI pane and a MACD pane: between frames p50, p99, longest | 16.7, 18.5, 31.4 ms | 19.3, 22.0, 43.9 ms | 118.2, 161.2, 161.2 ms | 21.9, 30.0, 43.5 ms |
| The same: build p50, p99, frame p50, p99 | 5.6, 6.6, 13.2, 15.4 ms | 7.8, 9.2, 18.9, 21.5 ms | 50.4, 74.1, 117.2, 187.1 ms | 6.6, 9.6, 17.1, 23.3 ms |
| Panning with a custom indicator and a live bar every 2 s: fps, runs of the indicator | 58.8, 4 | 58.1, 4 | 12.1, 4 | 58.5, 5 |
| The same: between frames p50, p99, longest | 16.7, 52.9, 67.2 ms | 16.6, 54.0, 67.1 ms | 62.5, 372.2, 403.8 ms | 16.6, 43.0, 60.9 ms |
| Decoding the answer with 50,000 bars: the first time, p50, longest | 95.1, 92.3, 96.1 ms | 162.8, 157.7, 160.5 ms | 893.1, 889.0, 925.5 ms | 143.5, 110.6, 113.8 ms |
| `Update` of a state with 5,000 drawings: the first time, p50, longest | 32.0, 28.1, 32.8 ms | 38.7, 46.0, 50.0 ms | 261.8, 335.9, 342.0 ms | 39.5, 37.4, 39.5 ms |
| Memory after a pan (`memoryMB`) | 43 MB, 69 MB with the indicators | 45 MB, 82 MB | 46 MB, 68 MB | 43 MB, 82 MB |
| Smallest step of the clock (`clockMs`), with `?bench=pan` and with `?bench=load` | 0.005, 0.1 ms | 0.02, 1.0 ms | 0.02, 1.0 ms | 0.02, 1.0 ms |

Notes on what the numbers say:

- Firefox 132 spends its time in the Go program, not in WebGL: decoding and `Update` take 9 to 12 times Chrome's time, and
  the build of a frame 8 times. It is the same code at a quarter of the speed, so the number is Firefox 132's.
  Firefox 162 is within 1.2 to 1.7 times Chrome on the same two. Whether Firefox ESR, which can be older than 162, is
  as slow as 132 is not known.
- With the three indicators WebKit and Firefox 162 are below 55 fps (44.1 and 51.4), where Chrome has 60.0. Their
  frames are 17 to 19 ms of work at p50, so they miss 16.7 ms by a little; the pan without indicators is at 60.
- The clock of Firefox and WebKit has steps of 1 ms in `?bench=load`, so `firstChartMs` and `programMs` are good to
  about a millisecond.

## What a frame costs

The first measurement, at cdcef42, had the pan with EMA 21, RSI and MACD at 41.5 fps, with 23.7 ms for a frame at the
median and 5.6 ms of that for the layout. Most of the rest was the number of calls. Gio draws each rectangle with a
draw call of its own, which is nine calls from Go to WebGL: the uniforms, the attributes and the draw. They take 2 µs
together with what Gio does for a rectangle before, and there were 6,600 rectangles in a frame.

Gio's paths cost by the side instead, about 0.2 µs for each: a side is written into the frame's operations and
hashed, read again, made 128 bytes of vertices, and copied to WebGL. So the page draws fewer, larger things:

| Commit | Change | Median frame with the indicators | Candles alone |
| --- | --- | ---: | ---: |
| cdcef42 | before | 23.7 ms, 41.5 fps | 11.3 ms |
| 76fc536 | a dotted line is one image, not 300 rectangles | 22.6 ms, 43.4 fps | 11.4 ms |
| 38807bb | the rectangles of a colour are one path, in a page | 16.9 ms, 57.5 fps | 8.0 ms |
| 67d929b | Gio's buffer for WebGL is used again (`keepUploadBuffer`) | 16.1 ms, 59.8 fps | 7.9 ms |
| f7785da | a candle isn't cut where the next one is over it: 1,980 rectangles for 1,282 candles, not 2,920 | 15.9 ms, 60.0 fps | 7.2 ms |
| f5dbf3c | a line is one path, in a page | 13.5 ms, 60.1 fps | 7.2 ms |
| 3103260 | no search for the strips of such a line | 13.2 ms, 60.1 fps | 7.1 ms |
| 11d6f93 | the volume under the candles, uncut, and tradingview.com's axes | 13.0 ms, 60.1 fps | 6.9 ms |

The first row and the last two are medians of five runs, the others are from one to three. A frame with the indicators
had 64,100 WebGL calls and 36,000 sides of paths, and with f5dbf3c it had 7,900 and 50,800. To count them, wrap the
functions of `WebGL2RenderingContext.prototype` before the page loads. For a profile with Go's names, build the page
without `-ldflags="-s -w"` and use Chrome's profiler.

The stencils of a frame are packed into one texture, which Gio replaces when they don't fit. Then the page waits for
the browser's graphics process. Paths as wide as the plot go under each other, and the texture stays. Narrow ones
are packed differently in each frame, and with them about every second frame had a new one.

What is left is mostly sides. Of the 50,800 the page with candles alone has 21,700, the EMA adds 4,400, the RSI with
its average 12,200, and the MACD with its signal and histogram 13,200.

The last row is the second set of five at 11d6f93. The first, seven minutes before, had 44.8 to 60.0 fps with the
indicators, median 58.0, and isn't in the tables. It wasn't the program: in between, builds of 6cdc34c, 96a15d0, f2cb1cb
and 11d6f93 were run in turn, three times each, and took 13.3, 13.3, 13.1 and 13.0 ms a frame. What else ran on the Mac
during the first set wasn't recorded.

## A run, step by step

Close other heavy programs, and keep the Mac awake with its display on. The page has to stay in front and
uncovered, with the pointer outside it: a browser stops the frames of a tab that can't be seen. The size of the
program is in step 1's output. The other results are read in step 4.

1. Build the page, then start the server for first visits. It prints its address and runs until Ctrl+C:

   ```sh
   go generate ./internal/webapp
   go run ./build/webbench -fresh
   ```

   Generate first: `go run` puts the page that is there into the server. With `-fresh` the browser gets the whole
   page every time and is told not to keep it, so no cache has to be emptied. `-port` is for another port than 3791.

2. Open `http://127.0.0.1:3791/app?bench=load` in a page of 1280 × 800.

   - Through the Playwright tools: `browser_resize` to 1280 × 800, then `browser_navigate`.
   - By hand, in any of the three browsers: open `http://127.0.0.1:3791/app/build.json`, open the console there
     (Safari has it under Develop, after Settings › Advanced › Show features for web developers) and enter
     `open("/app?bench=load", "", "width=1280,height=800")`. Allow the window if the browser asks, and close the
     developer tools before the next load: they slow the page down.

   The result's `window` has to be `1280x800@2`. If it isn't, change the size of the window and load again.

3. Wait until the tab's title starts with `{`. That is the result. The title says `Measuring` before.

4. Read it, and write it down with the address. Through Playwright: `browser_evaluate` with `() => window.tcBench`.
   By hand: `copy(JSON.stringify(tcBench))` in the page's console, which puts it on the clipboard.

5. Load the address again, four more times: `browser_navigate` again, or reload. The address doesn't change. The
   limit is for the median of the five `firstChartMs`. `programBytes` is above 5,000,000 in each.

6. Stop the server, and start it without `-fresh`:

   ```sh
   go run ./build/webbench
   ```

7. Open `?bench=load` again, three times without writing anything down: the browser gets the page, keeps it, and
   Chrome also keeps the machine code it made of it after some loads. Then five more times for the cached load.
   `programBytes` is now 0 or a few hundred, the answer that nothing changed. If it is the whole size, the
   browser didn't keep the page, and the run doesn't count.

8. Open each of these five times, and take the median of each number:

   | Address | Measures | Takes about |
   | --- | --- | --- |
   | `/app?bench=pan` | panning candles with 1,280 bars in view | 10 s |
   | `/app?bench=pan-indicators` | the same with EMA 21, an RSI pane and a MACD pane | 10 s |
   | `/app?bench=pan-custom` | the same with a custom indicator alone, and a live bar every 2 s | 10 s |
   | `/app?bench=idle` | the frames of a page that nobody touches, with EMA 21 and RSI | 15 s |
   | `/app?bench=decode` | making bars of the server's answer, 21 times | 3 s |
   | `/app?bench=state` | changing a drawing of a state with 5,000, 20 times | 1 s |
| `/app?bench=pan-drawings` | panning candles with 1,280 bars in view and 200 generated drawings, all 17 tools in turn | 10 s |
| `/app?bench=idle-drawings` | the frames of a page that nobody touches, with the same 200 drawings | 15 s |
| `/app?bench=memory-drawings` | the same idle page with 1,000 drawings: read `memoryMB` | 15 s |
| `/app?bench=pan-grid` | panning one of four charts, each on its own 3,000 bars, with 1,280 bars asked for (a quarter of the page holds about 715) | 10 s |
| `/app?bench=load-grid` | 16 charts: `lastChartMs`, from the start of the navigation to the frame in which the last of them shows its bars | 2 s |
| `/app?bench=idle-grid` | the frames of 16 idle charts | 15 s |
| `/app?bench=backtest` | EMA cross (9/21) run in the page on the 50,000 bars: `backtestMs`, and the frames meanwhile | 2 s |
| `/app?bench=screener` | the screener's page on webbench's 6,000 rows; from 5 s after the first frame, for 10 s, the frames a wheel over the rows makes (`window.tcBenchStarted` says when to start it) | 15 s |
| `/app?bench=heatmap` | the stock heatmap's page on webbench's 500 tiles, the same with the pointer moving over the tiles | 15 s |

   A result with `"hidden":true` doesn't count: the tab couldn't be seen for a while.

9. Stop the server with Ctrl+C. It removes its temp folder.

For the desktop's numbers beside these, `cmd/tradecraft-desktop/perf.sh shell` makes the same pans over the same
bars, for 15 s each.

## What the numbers are

Every result has `bench`, `window`, `clockMs` and `memoryMB`. When the chart didn't load, it has an `error` in the
place of the numbers.

| In the result | Is |
| --- | --- |
| `firstChartMs` | from the start of the navigation until the frame with the first chart was submitted and the loader page taken away (the mark `tc-first-chart`) |
| `programMs`, `programBytes` | when the last byte of `app.wasm` had come, on the same clock, and how much of it came over the connection |
| `fps` | the frames after the first, by the time from the first to the last (`seconds`). It can't be above the display's rate |
| `interval` | the time between the ends of two frames: `p50`, `p95`, `p99` and the longest, in ms. These percentiles are of the time between frames, so 16.7 is a full 60 fps, and 33.3 is a frame that was missed |
| `build` | the time to lay out a frame, the whole window's |
| `frame` | that, and giving it to WebGL. What the graphics card does with it isn't in it: a browser does that elsewhere, and if it takes too long, `interval` shows it |
| `visible` | the most bars in view in a frame |
| `runs` | how often the custom indicator came back from the server while the chart panned. With 0, the run says nothing about it |
| `frames` of `idle` | the frames in 10 s, counted from 5 s after the chart and its indicators were drawn |
| `firstMs`, `decode` | the first decoding of the 50,000 bars (`bytes` of JSON), before the page has run any of that code, and 20 more of the same answer |
| `updateMs`, `update` | the first of 20 `Update`s that each move one end of one trend line, and all of them. An `Update` encodes the whole state and holds its lock meanwhile, on the page's one thread |
| `memoryMB` | the memory Go has from the page (`runtime.MemStats.Sys`), in MB of 1024 × 1024 bytes. It isn't the tab's: the browser's own and the graphics card's are more |
| `clockMs` | the smallest step of the clock seen in the page |

**The clock.** Go reads `performance.now()` in a page, which browsers round so that a page can't time other
programs. [MDN](https://developer.mozilla.org/en-US/docs/Web/API/Performance/now) has steps of 0.1 ms, and of
0.005 ms in a page that is cross-origin isolated; browsers differ, and a privacy setting can make the steps much
longer. webbench sends the two headers that isolate a page with every measurement but `load`, which is measured as
TradeCraft's server sends the page. `clockMs` says what the steps were. No time in a result is finer than that,
which matters for `build` and `frame` and hardly for `interval`. On TradeCraft's own server the page isn't
isolated, and the steps are the longer ones.

**The pan** is the desktop's: [`internal/desktop/bench`](../internal/desktop/bench) moves the chart for both, from
the last bars up to 2,800 dp towards the first and back, by the time that has passed and not by a fixed step for
each frame. A test holds the steps to those that desktop-perf.md was measured with. They call the chart's methods,
so the browser's way of sending a drag isn't in the numbers. The desktop's pan starts when the window has settled,
as the page's does: the indicators are drawn.

**The custom indicator** is an average of 20 closes in webbench's server. A custom indicator is the user's
JavaScript, which only the server runs: the page sends it all 50,000 bars and reads as many values, for every run.
A live bar starts a run, at most every 1.5 s. Encoding and decoding hold the page's one thread, so look at the
longest `interval` beside that of `pan`. The live bar is the chart's last one with another close, made in the page.

**Loading** is over the loopback interface, so a download takes next to nothing, and a first visit is mostly the
browser compiling the program and the program starting. The chart's bars are another 5.1 MB of JSON without gzip,
which aren't in the 8 MB limit.

**Idle.** The market is a closed one: the fixture's last bar closed long ago, so it has no countdown, and no socket
is open. The page asks the server for the last bars every 3 s and gets the same ones. The clock in the bottom bar
asks for a frame when its minute changes, and a run over that has 1 frame. On a live symbol the clock and the
countdown draw a frame a second, as on the desktop.

## `?bench=` on TradeCraft's own server

The addresses work there too, and change nothing: such a page shows the measurement's chart and not the user's, has
the default preferences, and keeps nothing in the browser. The saved state is asked for, as in every load, and put
aside. A change made in the page stays in it: the request that would save it isn't sent. The tab's title says
`nothing here is saved` while it measures, and the address stays, so that a reload measures again.

The numbers aren't these, though. The bars come from Binance, and the server has no `webbench` indicator. Any other
word after `?bench=` opens the page as usual.

## Generated fixture

The numbers above were measured on 50,000 hourly bars recorded from Binance. The fixture's file now holds generated
bars with the same count and name (`internal/desktop/chart/fixture/btcusdt-1h-50k.csv.gz`): prices differ, and twelve
stretches of up to 48 hours have no bars. `build/webbench` serves the new file and `/api/candles` carries it as before. They were measured on 10 December 2026, 18:30 to 18:45 IST, at commit 76bcd20, as above: Chrome driven by Playwright
in a context of 1280 × 800 at 2×, every number the median of five runs, the Mac otherwise quiet.

| | Limit in Chrome | Chrome, generated bars |
| --- | --- | ---: |
| Size of the program with gzip (`build.json`) | 8,000,000 bytes | 5,944,892 |
| First chart, first visit | 2,000 ms | 242 ms |
| First chart, cached | 1,000 ms | 232 ms |
| Panning 1,280 candles | 55 fps | 60.1 fps |
| Idle for 10 s, EMA 21 and RSI on the chart | 0 frames | 0 |

Recorded, without a limit:

| | Chrome, generated bars |
| --- | ---: |
| Panning 1,280 candles: build p99, frame p99 | 4.0, 9.0 ms |
| Panning with EMA 21, an RSI pane and a MACD pane: fps, build p99, frame p99 | 60.0, 6.8, 15.7 ms |
| Panning with a custom indicator and a live bar every 2 s: fps, runs of the indicator | 58.7, 4 |
| Decoding the answer with 50,000 bars: the first time, p50 | 95.3, 92.2 ms |
| `Update` of a state with 5,000 drawings: p50 | 35.9 ms |

The first visit's first run took 351 ms; the program is 532,605 bytes larger than at 2942a00, from what stage 2
added to the page.

## Stage 3: a grid of charts

The page's grid measurements give each chart its own 3,000 bars of the fixture: webbench ends a symbol with `~k`
after it k quarters of 3,000 bars before the fixture's end, whatever a request's limit, so that a live poll stays in the slice.

2026-12-16, 01:06 to 01:08 IST, at commit 9d503f09, on the reference Mac at a load average of 3.2 to 3.9. Chrome 159
was driven by Playwright 1.66 headless (`channel: "chrome"`, a temporary profile), 1280 × 800 at 2×, with webbench on
port 3795. In the same setup one chart's `pan` made 60.1 fps and the cached first chart took 391 ms (252 ms headed,
in the run at the top). A first run at 00:36 at a load of 7.6 to 10.4 had 52.1 fps for `pan-grid`, 54.4 for `pan`
and 1,202 ms for `load-grid`; it isn't to be used.

| | Limit in Chrome | Chrome 159, headless |
| --- | --- | ---: |
| The page's program with gzip (`build.json`, Go 1.27.5) | 8,000,000 bytes; stage 3 adds at most 300 KB (P) | **6,527,972 bytes, 580,168 over stage 2's end** |
| Panning one of 4 charts (`pan-grid`), median of five | 55 fps | 60.1 fps |
| The same: build p99, frame p99 | | 3.4, 8.9 ms |
| 16 charts, cached, until the last shows its bars (`load-grid`), median of five after three | | 533 ms (one chart's first chart: 391 ms) |
| 16 charts idle for 10 s (`idle-grid`), three runs at 00:38, load 9 | 0 frames | 0, 0, 1 (the clock's minute) |
| WebAssembly memory with 16 charts | | 38 to 59 MB |

The size misses its proposed bound. Stage 2's last commit, c51c7906, built with the same Go, is 5,947,804 bytes,
so stage 3 adds 580,168. The growth is the stage's own code that the page carries as the window does: about 16,900
lines of Go more in the shell, the chart, the icons, the state, the layouts and replay packages, at about the rate
of stage 2's 537 KB for 18,800 lines. Nothing else in the page grew.

## Stage 4: a backtest

A strategy on the chart is run in the page, by the same engine the server has (`internal/backtest`, compiled into the
page), on a goroutine. A page has one thread, so the run hands it back every 8 ms: the engine asks its context between
two indicators and between two bars, and the page's context sleeps for a millisecond when 8 ms have passed since it
last did. Frames are drawn meanwhile.

`/app?bench=backtest` measures it: the chart of 50,000 bars with EMA cross (9/21) on it, and the result once the
report is there. `backtestMs` is from the run's start to its result, `framesMeanwhile` the frames drawn while it ran
and `longestGapMs` the longest wait between two of them.

| | Limit in Chrome | Measured |
| --- | --- | ---: |
| A backtest of 50,000 bars in the page (`backtestMs`), Chromium 159 headless, median of five | 1,500 ms (P) | 15.0 ms (10.9 to 15.6), at 885d0b60 (section below) |
| The same engine as WebAssembly in Node 26, without the page, best of three | | 26 to 50 ms for the five examples |
| The same natively on the reference Mac | | 5 to 10 ms |

2026-12-16, 07:58 IST, on the reference Mac at a load average of 21, while other builds ran. The Node and native rows
time `backtest.Backtest` alone on the fixture's 50,000 bars, for each example strategy (309 to 1,119 trades). They say
that the bound has two orders of magnitude of room; they aren't the page's number, which also has the frames between
the engine's slices. `TestMeasurements/backtest` runs the measurement in Node on a fake browser and checks that the
report comes and that frames were drawn while it ran. The Chrome row was taken with the run of "A run, step by step"
above, in "Stage 4: the limits" below.

## Stage 4's page

On 2026-12-16 the limit on the page's program with gzip went from 8,000,000 bytes to 9,000,000. With stage 4's
watchlist merged (commit 1ba00de6) the page was 7,999,770 bytes, and the screener and heatmap alone add about
143 KB; the news, calendars and financials pages come after them. The program's debug information was already left
out (`-ldflags=-s -w`, `-trimpath`), so staying under 8 MB would have meant leaving out about 40 % of a stage 4
page or splitting the page into parts loaded later. The tables above keep the limit each was measured against.
`TestThePageFitsItsLimit` holds the new one, and each pull request's `wasm` job prints the size.


## Stage 4: the limits

2026-12-16, 19:21 to 19:35 IST, at commit 885d0b60 (stage 4's last feature merged, with PR 16's page changes), on
the reference Mac (Apple M4) at a load average of 3.8 to 4.7 while Chromium ran and 4.0 to 5.3 while Firefox and WebKit
did: a Firefox tab of the owner's held one core all the time. webbench ran on port 3795 without `-fresh`. The browsers
were Playwright's own builds, headless, with a temporary profile each, 1280 × 800 at 2×, driven by a script of
Playwright 1.65.1 (Chromium) and 1.49.1 (Firefox and WebKit, the builds that were installed):

- **Chromium 159.0.8154.6** (Playwright's build 1255), started with `--use-angle=metal --ignore-gpu-blocklist`. Without
  those two switches headless Chromium draws WebGL in software, and `?bench=pan` made 8.7 fps; with them it made 60.0 fps
  in five runs, as the headed Chrome of the tables above. Every Chromium number below is the median of five runs.
- **Firefox 132.0 and WebKit 18.2** as Playwright 1.49.1 ships them, three runs each. Their numbers are recorded, not
  limited. Firefox 132 gave these pages a pixel ratio of 1 (`1280x800@1`), as it did in the section above.

The screener's and the heatmap's frames come from input: the script dispatches one wheel step (100 px down) or one
pointer move on Gio's canvas in each animation frame, from the moment the page sets `window.tcBenchStarted`. Playwright's
own `mouse.wheel` goes through a round trip each time, about ten a second, and measured that rate instead (10 to 12 fps).

| | Limit in Chrome | Chromium 159 | Firefox 132 | WebKit 18.2 |
| --- | --- | ---: | ---: | ---: |
| The page's program with gzip (`build.json`, Go 1.27.5) | 9,000,000 bytes; stage 4 adds at most 700 KB to stage 3's 6,527,972 (P) | **8,266,979 bytes, 1,739,007 over stage 3's** | | |
| The screener's page, scrolling 6,000 rows (`?bench=screener`) | 55 fps (the pan's) | 59.8 fps | 23.4 fps | 59.7 fps |
| The same: frame p50, p99 | 8 ms at p99 (T61, the window's) | 4.8, 8.9 ms | 37.6, 65.4 ms | 4.7, 8.3 ms |
| The same: build p50, p99 | | 1.9, 4.6 ms | 14.9, 28.5 ms | 1.7, 4.2 ms |
| The heatmap's page, the pointer over 500 tiles (`?bench=heatmap`) | 55 fps | 59.8 fps | 59.5 fps | 59.5 fps |
| The same: frame p50, p99 | | 1.9, 4.3 ms | 11.1, 14.3 ms | 3.9, 5.4 ms |
| A backtest of 50,000 bars (`?bench=backtest`, `backtestMs`) | 1,500 ms (P) | 15.0 ms | 60.1 ms | 19.7 ms |
| The same: the longest wait between two frames while the strategy was due or ran (`longestGapMs`) | | 145 ms | 1,091 ms | 211 ms |
| Panning 1,280 candles (`?bench=pan`), for comparison with the tables above | 55 fps | 60.0 fps | | |

The size misses its proposed bound by 1,039,007 bytes and is within the limit of 9,000,000 that "Stage 4's page"
above set. Stage 4 added the alerts, paper trading, strategies and their tester, the object tree, data window, editor and
snapshots, the watchlist's details, and the screener, heatmap, news, calendars and financials pages to the page, as the
window has them.

A backtest itself takes 15 ms in Chromium, two orders of magnitude under its bound. `longestGapMs` counts from the
frame in which the strategy became due, which is while the chart's 50,000 bars are still being laid out the first time:
the 145 ms is that first layout of the chart, not the run. The 1,091 ms in Firefox 132 is the same, at that build's
speed (its decoding of the bars took 893 ms in the section above).

The screener's frame p99 of 8.9 ms in Chromium is over T61's 8 ms, which is the window's bound for a frame's build. The
page's "frame" also has the submission to WebGL in it; its build p99, which is what T61 bounds, is 4.6 ms.

Firefox 132 scrolls the screener at 23 fps: its build of a frame of rows takes 15 ms at p50, the same factor of about
eight over Chrome that the section above found for this build on every other measurement. Firefox 162, the current one,
was within 1.2 to 1.7 times Chrome there, and wasn't run for stage 4: it isn't one of Playwright's builds. Safari itself
is the owner's to check (docs/superpowers/checks/stage-4.md).
