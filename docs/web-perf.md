# The page at /app: measurements in a browser

The page measures itself when its address has `?bench=`, and [`build/webbench`](../build/webbench) serves it the
50,000 one-hour bars that the desktop app is measured with ([desktop-perf.md](desktop-perf.md)). The limits come
from the [design](superpowers/specs/2026-12-06-native-desktop-design.md) and hold for Chrome on the reference Mac
(Apple M4, the built-in display at 2× and 60 Hz) in a page of 1280 × 800. Firefox and Safari are recorded, without
a limit.

## Results

2026-12-09, 04:57 to 05:05 IST, commit cdcef42, the reference Mac at a load of about 3: a Firefox tab of the owner's
held one core all the time. Chrome 158 was driven by Playwright with the page set to 1280 × 800 at 2×. Every number
is the median of five runs. Firefox and Safari aren't measured yet.

| | Limit in Chrome | Chrome | Firefox | Safari |
| --- | --- | ---: | ---: | ---: |
| Version | | 158 | | |
| Size of the program with gzip (`build.json`) | 8,000,000 bytes | 5,391,145 | | |
| First chart, first visit, median of five | 2,000 ms | 249 ms | | |
| First chart, cached, median of five | 1,000 ms | 253 ms | | |
| Panning 1,280 candles | 55 fps | 60.1 fps | | |
| Idle for 10 s, EMA 21 and RSI on the chart | 0 frames | 0 | | |

One of the five idle runs had 1 frame. The bottom bar's clock draws one when the minute changes.

The server is on the same Mac, so the first visit has no network in it: the 5.4 MB came within 70 ms. From another
computer the download adds its own time. The first of the five first visits took 405 ms. In the other four Chrome had
already run the program once, which `-fresh` doesn't undo.

**With indicators the page misses frames.** EMA 21, RSI and MACD pan at 41.5 fps. A frame takes 24 ms, of which the
layout is 5.6 ms and the rest is giving it to WebGL. The limit is for candles alone, and those take 11 ms.

Recorded, without a limit:

| | Chrome | Firefox | Safari |
| --- | ---: | ---: | ---: |
| Panning 1,280 candles: between frames p50, p99, longest | 16.7, 18.5, 27.5 ms | | |
| The same: build p99, frame p99 | 2.0, 12.5 ms | | |
| Panning with EMA 21, an RSI pane and a MACD pane: fps | 41.5 | | |
| The same: between frames p50, p99, longest | 23.8, 29.7, 55.4 ms | | |
| The same: build p99, frame p99 | 6.1, 26.0 ms | | |
| Panning with a custom indicator and a live bar every 2 s: fps, runs of the indicator | 58.1, 4 | | |
| The same: between frames p50, p99, longest | 16.6, 60.2, 73.5 ms | | |
| Decoding the answer with 50,000 bars: the first time, p50, longest | 93.5, 91.6, 95.0 ms | | |
| `Update` of a state with 5,000 drawings: the first time, p50, longest | 25.1, 26.6, 34.4 ms | | |
| Memory after a pan (`memoryMB`) | 45 MB, 86 MB with the indicators | | |
| Smallest step of the clock (`clockMs`), with `?bench=pan` and with `?bench=load` | 0.005, 0.1 ms | | |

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
