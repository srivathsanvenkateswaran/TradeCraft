# Stage 1b, PR 4: Live Data Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Keep the chart on screen up to date: Binance klines over a WebSocket, polling for everything else, reconnecting after a drop, one frame per update and none when nothing arrives.

**Architecture:** `internal/desktop/live` has no Gio in it and nothing of `internal/providers`, so the browser page of stage 1c links it too. `PlanFor` turns a symbol, the provider that served it and a timeframe into a plan (a socket with its hosts, or a poll with its period), following `startLive` in `web/js/chart.js`. A `Feed` runs the plan on its own goroutine and hands bars to a callback. The shell asks for a feed through `shell.Data.Live`, queues what it delivers, wakes the window, and applies the bars to the chart in the next frame.

**Tech Stack:** Go 1.27.1, `github.com/coder/websocket v1.8.12` (already required, used by `internal/providers/deriv.go`) for the native socket only.

**Spec:** parity design "How it is built" (live updates come through `shell.Data`); desktop design "Live data"; `web/js/chart.js` `startLive`, `openSocket`, `poll`, `stopLive`, `merge`, `BINANCE_WS_TF`; 1a ledger Rulings Q and KK and the final fix wave's note on replaced bars. Overview: `2026-12-07-stage-1b-overview.md`.

## Global Constraints

The overview's Global Constraints apply. For this PR in particular:

- Branch `desktop/stage-1b-4-live`, cut from `desktop/stage-1b-3-shell`. Tasks 29 and 30 touch only `internal/desktop/live` and can be built while PR 2 and PR 3 are in progress; Task 31 needs PR 3.
- No test talks to Binance or any other host outside the machine. Sockets are faked through `live.Conn`, and one test uses a WebSocket server on `127.0.0.1` with a port the system picks.
- A feed's goroutines end when it is stopped: every test that starts one checks with `Feed.Done()` that they have.
- The chart gets a bar only on the UI thread, in a frame. An update costs one frame; a quiet market costs none.
- `internal/desktop/live` imports neither `internal/providers` nor `net/http` in files that build for `js`: `dial.go`, the socket through `coder/websocket`, has the constraint `!js`, and stage 1c supplies the browser's own `WebSocket` as a `live.Conn`. `build/wasm-imports.sh` and the `wasm` job (PR 3, Task 20a) check it.
- This PR has no screen of its own besides the status dot, which Task 24 measured, so no task here starts with a measurement. Task 31 ends with one comparison, of how the last bar and the countdown move.

## Review Focus

- **The laptop sleeps, or the network drops, with a chart open.** The socket goes silent without closing, and on waking the bars between then and now are missing. Expected: the feed notices the silence and reconnects, and the chart loads the missing bars instead of drawing a jump. Tests: Task 30 `TestASilentSocketReconnects`, Task 31 `TestAGapReloadsTheSeries`.

---

### Task 29: What feeds a chart

**Files:**
- Create: `internal/desktop/live/plan.go`, `internal/desktop/live/kline.go`, `internal/desktop/live/plan_test.go`

**Interfaces:**
- Produces:

```go
package live

type Kind uint8
const (Socket Kind = iota; Poll)

type Plan struct {
	Kind   Kind
	Hosts  []string      // Socket: WebSocket base URLs, tried in order
	Stream string        // Socket: "btcusdt@kline_1h"
	Every  time.Duration // Poll, and the fallback when no socket opens
}
func PlanFor(symbol, provider, tf string) Plan
func ParseKline(msg []byte) (series.Candle, bool) // Binance's {"k":{"t":ms,"o":"…","h":"…","l":"…","c":"…","v":"…"}}; false for anything else
```

The rules are the browser's. The exchange is the symbol's part before the colon and the ticker the part after it.

| Symbol and provider | Plan |
|---|---|
| exchange `BINANCE`, provider `Binance`, a streamed timeframe | Socket on `wss://stream.binance.com:9443/ws/`, then `wss://data-stream.binance.vision/ws/`; stream is the ticker in lower case, `@kline_`, the interval |
| exchange `BINANCE`, provider `Binance futures`, a streamed timeframe other than `1s` | Socket on `wss://fstream.binance.com/ws/`; the ticker in lower case without its trailing `.p` |
| anything else | Poll |

Streamed timeframes and their Binance intervals: `1s 1m 3m 5m 15m 30m 1h 2h 4h 6h 8h 12h` as they are, `1D` is `1d`, `3D` is `3d`, `1W` is `1w`, `1M` is `1M`. `Every` is 3 s when the exchange is one of `live.cryptoExchanges` (BINANCE, COINBASE, KRAKEN, BYBIT, BLOFIN) and 10 s otherwise, for socket plans too. The list is the package's own copy of `providers.CryptoExchanges`, so that `live` doesn't import `providers`; `TestCryptoExchangesMatchProviders` in `plan_test.go`, which may import it, keeps the two equal.

- [ ] **Step 1: Write the failing tests**

```go
func TestPlanFor(t *testing.T) {
	spot := []string{"wss://stream.binance.com:9443/ws/", "wss://data-stream.binance.vision/ws/"}
	for _, c := range []struct {
		symbol, provider, tf string
		want                 Plan
	}{
		{"BINANCE:BTCUSDT", "Binance", "1h", Plan{Socket, spot, "btcusdt@kline_1h", 3 * time.Second}},
		{"BINANCE:BTCUSDT", "Binance", "1D", Plan{Socket, spot, "btcusdt@kline_1d", 3 * time.Second}},
		{"BINANCE:BTCUSDT", "Binance", "1s", Plan{Socket, spot, "btcusdt@kline_1s", 3 * time.Second}},
		{"BINANCE:BTCUSDT", "Binance", "7m", Plan{Kind: Poll, Every: 3 * time.Second}},     // not a streamed timeframe
		{"BINANCE:BTCUSDT", "Coinbase", "1h", Plan{Kind: Poll, Every: 3 * time.Second}},    // a fallback served it
		{"BINANCE:BTCUSDT.P", "Binance futures", "4h", Plan{Socket, []string{"wss://fstream.binance.com/ws/"}, "btcusdt@kline_4h", 3 * time.Second}},
		{"BINANCE:BTCUSDT.P", "Binance futures", "1s", Plan{Kind: Poll, Every: 3 * time.Second}},
		{"KRAKEN:XBTUSD", "Kraken", "1h", Plan{Kind: Poll, Every: 3 * time.Second}},
		{"US:AAPL", "Nasdaq", "1D", Plan{Kind: Poll, Every: 10 * time.Second}},
		{"SPREAD:BINANCE:BTCUSDT / BINANCE:ETHUSDT", "Binance", "1h", Plan{Kind: Poll, Every: 10 * time.Second}},
	} {
		if got := PlanFor(c.symbol, c.provider, c.tf); !reflect.DeepEqual(got, c.want) {
			t.Errorf("%s from %s on %s: %+v", c.symbol, c.provider, c.tf, got)
		}
	}
}
func TestParseKline(t *testing.T) // {"e":"kline","k":{"t":1717200000000,"o":"67000.5","h":"67100","l":"66900","c":"67050.25","v":"12.5"}} is {1717200000, 67000.5, 67100, 66900, 67050.25, 12.5}; {"result":null}, a price that isn't a number, and broken JSON are false
```

- [ ] **Step 2: Run** `go test ./internal/desktop/live/`. Expected: FAIL. **Step 3: Implement.** **Step 4: Run.** Expected: PASS. Add `./internal/desktop/live` to the workflow's check for Gio imports.
- [ ] **Step 5: Commit** `git commit -m "Add the live-data plan: which socket or poll keeps a chart up to date"`

---

### Task 30: The feed

**Files:**
- Create: `internal/desktop/live/feed.go`, `internal/desktop/live/dial.go` (build constraint `!js`), `internal/desktop/live/feed_test.go`, `internal/desktop/live/dial_test.go` (`!js`)

**Interfaces:**
- Consumes: `Plan`, `ParseKline` (Task 29).
- Produces:

```go
type Conn interface {
	Read(ctx context.Context) ([]byte, error) // one text message
	Close()
}

type Deps struct {
	Dial    func(ctx context.Context, url string) (Conn, error)                              // Dial below
	Candles func(ctx context.Context, symbol, tf string, limit int) (series.Chart, error) // the poll: shell.Data's Candles
	After   func(d time.Duration) <-chan time.Time                                         // time.After
}

type State uint8
const (Connecting State = iota; Streaming; Polling)

type Update struct {
	Bars  []series.Candle // one for a socket message, up to five for a poll; nil for a change of State only
	State State
}

func Start(ctx context.Context, symbol, tf string, p Plan, d Deps, out func(Update)) *Feed
func (f *Feed) Stop()                 // returns at once
func (f *Feed) Done() <-chan struct{} // closed when its goroutine has ended
func Dial(ctx context.Context, url string) (Conn, error) // coder/websocket, 10 s to connect; not in a js build
```

Behaviour, from `openSocket` and `poll`:

- Socket: dial `Hosts[0] + Stream`. A host that doesn't open is skipped for the next; when none opens, the feed polls from then on. A message that `ParseKline` accepts goes out as one bar.
- A socket that closes, or fails a read, after it had opened: wait 3 s, then start over from the first host.
- A socket that has opened and delivers nothing for 60 s is closed and treated the same way. The browser has no such rule; a browser tab is told when the machine wakes, a Go socket can stay half-open for minutes.
- Poll: every `Every`, `Candles(symbol, tf, 5)` and its bars go out together. An error is skipped and the next tick tries again.
- `out` is called on the feed's goroutine, never after `Done()` is closed.

- [ ] **Step 1: Write the failing tests** with a fake `Conn` fed from a channel, a fake `After` the test fires by hand, and a fake `Candles`: `TestSocketDeliversBars`, `TestSecondHostWhenTheFirstFails` (dialled URLs in order: the first host, then the second), `TestPollsWhenNoHostOpens` (both fail: state `Polling`, and each `After(3s)` tick gives the fake's five bars), `TestReconnectsThreeSecondsAfterAClose` (close the fake conn: no dial until `After(3s)` fires, then the first host again), `TestASilentSocketReconnects` (no message until `After(60s)` fires: the conn is closed and the feed goes the same way), `TestPollPlan`, `TestPollErrorsAreSkipped`, `TestStopEndsEverything` (stop while reading, while waiting to reconnect and while waiting for a poll: `Done()` closes within a second and `out` isn't called again), and in `dial_test.go` `TestDialReadsFromALocalServer` (an `httptest.Server` that accepts a WebSocket and sends two kline messages: `Dial` and two `Read`s return them).
- [ ] **Step 2: Run** `go test -race ./internal/desktop/live/`. Expected: FAIL. **Step 3: Implement.** **Step 4: Run.** Expected: PASS.
- [ ] **Step 5: Commit** `git commit -m "Add the live feed: Binance kline sockets with fallback, reconnect and polling"`

---

### Task 31: Live bars on the chart

**Files:**
- Create: `internal/desktop/shell/live.go`, `internal/desktop/shell/live_test.go`
- Modify: `internal/desktop/shell/load.go` (start and stop the feed), `internal/desktop/shell/data.go` (`Data.Live`, `Feed`), `internal/desktop/chart/chart.go` (`ReplaceSeries`), `internal/desktop/chart/input_test.go`, `cmd/tradecraft-desktop/data.go`, `cmd/tradecraft-web/stub.go`

**Interfaces:**
- Consumes: `live.PlanFor`, `live.Start`, `live.Deps`, `live.Update`; `Chart.UpdateLastBar`, `Chart.Data`; `cleanBars` (Task 22).
- Produces:

```go
// package shell: Data gains
// Live keeps a chart up to date: out gets new bars on the feed's goroutine until the feed is stopped.
// A Data without live updates returns nil (the measured shell of Task 51, the web stub).
Live(symbol, provider, tf string, out func(live.Update)) Feed

// Feed is what Live returns: *live.Feed is one.
type Feed interface {
	Stop()                 // returns at once
	Done() <-chan struct{} // closed when its goroutine has ended
}

func (s *Shell) price(symbol string) (float64, bool) // the last close a feed or a quote delivered; the watchlist reads it (PR 5)
func (s *Shell) onBars(fn func())                    // called in the frame that applied new bars; PR 6 recomputes indicators from it

// package chart
// ReplaceSeries swaps in a reloaded series without moving the view: the first bar in view is found
// again by its time, and a view that had the last bar on screen follows the new last bar. The type,
// the mode and the manual price range stay.
func (c *Chart) ReplaceSeries(d *Data)
```

After a load is applied and has bars, the shell asks `Data.Live(d.Symbol, d.Provider, d.Tf, out)` for a feed. The desktop's `Data` answers with `live.Start(ctx, symbol, tf, live.PlanFor(symbol, provider, tf), live.Deps{Dial: live.Dial, Candles: providers.LoadCandles, After: time.After}, out)`. Starting a new load, or closing, stops it. The feed's callback puts the update in a queue under a mutex and calls `Wake`. The next frame takes the queue, keeps the last bar for each time, runs `cleanBars` over them, and gives each to `Chart.UpdateLastBar`, which adds, replaces or ignores it by its time (1a's final fix wave).

Renko, line break, range bars, Kagi and point & figure are rebuilt from all raw bars on every update, and their default box comes from the latest bars, so a tick can redraw every brick. As in the browser the box is not frozen (1a Ruling Q; TradingView's ATR-sized bricks move the same way). To keep a busy stream from rebuilding 50,000 bars several times a second on the UI thread, those five types take queued bars at most once a second: the queue is held and one frame is asked for at the end of the second. To be pinned down in this task: measure `Chart.UpdateLastBar` on the 50k fixture for each of the five types; if the slowest is under 2 ms on the CI runner the once-a-second rule is the whole answer, and the number goes into the commit message; if not, say so in the task report, because the rebuild then has to move off the UI thread, which is a change to the chart package.

A gap: a bar whose time is more than one timeframe after the chart's last bar (socket), or a poll whose oldest bar is after the chart's last bar, means bars are missing. The shell then loads the series again with the same symbol, timeframe and count, and applies it with `ReplaceSeries`. A reload runs at most once every 30 s.

The top bar's status dot turns `Up` when a feed reports `Streaming` or delivers its first poll.

- [ ] **Step 1: Write the failing tests:** chart: `TestReplaceSeriesKeepsTheView` (scrolled back: the same bar is at the left edge afterwards though 40 bars were added; at the live edge: the new last bar is on screen; Heikin Ashi and Renko too); shell, with `fakeData.Live` handing the test the callback: `TestAFeedStartsAfterTheLoad` (`Live` got the loaded chart's symbol, provider and timeframe; a failed or empty load starts none), `TestNoFeedIsFine` (`Live` returns nil: the chart shows its bars and nothing panics at the next load or at `Close`), `TestATickUpdatesTheLastBar` (the chart's last bar has the tick's close; exactly one frame was asked for), `TestANewBarIsAppended`, `TestAQuietFeedAsksForNoFrames`, `TestTicksOutsideAFrameAreCoalesced` (five ticks of one bar before the next frame: the chart's `bodyBuilds` went up by one), `TestRebuiltTypesTakeTicksOnceASecond` (Renko: three ticks in 300 ms are applied in one frame 1 s after the first), `TestAGapReloadsTheSeries` (last bar at T, a tick at T + 5 timeframes: `fakeData.Candles` is asked again and the chart has the bars between; a second gap 5 s later doesn't reload), `TestBrokenTicksAreDropped` (a NaN close changes nothing), `TestChangingTheSymbolStopsTheFeed` (`Done()` closes), `TestPriceOfTheChartsSymbol`.
- [ ] **Step 2: Run** `go test -race ./internal/desktop/shell/ ./internal/desktop/chart/ -run 'Replace|Feed|Tick|NewBar|Quiet|Coalesced|Rebuilt|Gap|Broken|Stops|Price'`. Expected: FAIL.
- [ ] **Step 3: Implement.** `cmd/tradecraft-desktop/data.go` gets `Live` as above, and its test `TestLiveUsesThePlan` (a `Dial` that records its URL: `BINANCE:BTCUSDT` from `Binance` on `1h` dials the spot host with `btcusdt@kline_1h`). The web stub's `Live` returns nil.
- [ ] **Step 4: Run** `go test -race ./internal/desktop/... ./cmd/tradecraft-desktop/`, `build/wasm-imports.sh` and `GOOS=js GOARCH=wasm go build ./internal/desktop/... ./cmd/tradecraft-web`. Expected: PASS, no output, and it builds.
- [ ] **Step 5: Try it by hand:** `go run ./cmd/tradecraft-desktop -home <temp folder> -port 0` on BTCUSDT 1m for two minutes, with the log printing each feed state. Expected: `Streaming` within a few seconds, the last candle and the countdown move, a new candle appears on the minute. Then switch the network off for 90 s and on again: `Connecting`, `Streaming`, and no jump in the bars. This uses the network and stays out of the tests.
- [ ] **Step 6: Compare** with tradingview.com on the same symbol and interval for two minutes: the last candle and the price label move with each trade there; note how often ours moves, whether the countdown agrees to the second, and whether a new candle starts at the same moment. Fix what is ours to fix; a difference that comes from the data source (Binance's kline stream sends about twice a second) is listed in the pull request.
- [ ] **Step 7: Commit** `git commit -m "Feed live bars to the chart through shell.Data, one frame per update"`

---

### Task 31a: The README

**Files:**
- Modify: `README.md` ("Where the data comes from", "Where it's going")

- [ ] **Step 1: Write.** "Where the data comes from" gains how the desktop chart stays up to date: Binance's kline stream for Binance symbols on the intervals it streams, a poll every 3 s for other crypto and every 10 s for the rest, and that it reconnects after sleep. "Where it's going" marks live data as done on the desktop.
- [ ] **Step 2: Commit** `git commit -m "README: how the desktop chart stays up to date"`, then open the pull request into `desktop/stage-1b-3-shell`.
