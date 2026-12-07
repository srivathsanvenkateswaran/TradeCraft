# Stage 1b, PR 3: The Shell Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Put the 1a chart inside the app: a window that starts from the saved state, is the data folder's writer and serves the browser UI, with TradingView's header (menu, symbol, intervals, chart type), symbol search, the change-interval box and shortcuts that go to the chart and never into a text field. The shell is written so that the same package runs in a browser in stage 1c.

**Architecture:** `internal/desktop/shell` is the window's content: it owns one `chart.Chart`, a `kit.Host`, a `kit.FocusSet` and a view of the state. It gets everything from outside through two interfaces, `shell.Data` and `shell.State`, and a few small ones for what differs per surface (preferences, opening a link). It imports neither `internal/server`, `internal/providers`, `internal/paths` nor `os`, and has no cgo. `cmd/tradecraft-desktop` fills the interfaces with direct calls, runs the HTTP server in the same process, and holds everything native: the lock, the window, the pinch hook. A CI job builds the shell and a stub `cmd/tradecraft-web` for `GOOS=js GOARCH=wasm` from this PR on.

**Tech Stack:** Go 1.27.1, `gioui.org v0.10.3`, the kit from PR 2, `internal/state`, `internal/paths` and `internal/instance` from PR 1.

**Spec:** parity design "How it is built" and "Exactly like TradingView"; desktop design "Who writes the data folder", "`internal/state`" (window sizes), "UI building blocks" (shortcuts), "Stages / 1b"; TradingView spec section 3 ("Text fields") and section 4 ("Typing"); `docs/superpowers/specs/tradingview-ui-measurements.md`. `web/js/app.js` (`setTf`, `setSymbol`, `openSymbolSearch`, `init`) is read for behaviour that has to keep working with the saved state, not for looks. Overview: `2026-12-07-stage-1b-overview.md`.

## Global Constraints

The overview's Global Constraints apply, and its "Measuring and comparing" section says how the first and last step of every UI task are done. For this PR in particular:

- Branch `desktop/stage-1b-3-shell`, cut from `desktop/stage-1b-2-kit`.
- The package is `internal/desktop/shell`, not the design's `internal/desktop/app`: it imports `gioui.org/app`.
- **What the shell may import.** Non-test files of `internal/desktop/shell` import only the standard library without `os`, `os/*`, `net/http`, `syscall` and `runtime/cgo`; `gioui.org/...`; and of this module `internal/state`, `internal/series`, `internal/ta`, `internal/desktop/{chart,kit,icons,theme,fonts,loader,live,watch,indicators}`. Task 20a's CI step fails on anything else. Test files may use `os` and a real `state.Store`.
- Nothing that can wait runs on the UI thread: candle loads, symbol search and saving are on goroutines that end with one `Wake()`. The shell asks for no frame of its own. `TestIdleShellAsksForNoFrames` (Task 20) holds every later task to that.
- A test never opens a real window, never listens on 3777 or 3778, and gets its data folder from `t.TempDir()`. A hand run by an agent uses `-home <temp folder> -port 0`.
- The kit is used as PR 2 built it, which differs from PR 2's plan in the places its "As built" section lists: a popup hangs from a button through `kit.Popup.From`, the host is `th.Host`, `kit.Scroll` takes a `*kit.Scrollbar`, and tests find things with `kittest.Window.Find`, `FindButton` and `Texts`.
- Sizes, colours and timings come from `tradingview-ui-measurements.md`. A value in this file that is marked (browser) is today's browser UI's and holds only until the task's first step has measured TradingView's.

## Review Focus

- **Typing fast.** The first letter opens symbol search; the next ones arrive before the search field has the keyboard. Expected: every letter ends up in the field, none is lost and none is taken as a shortcut. Test: Task 26 `TestTypingFastKeepsEveryLetter`.
- **A load that fails, or returns no bars** (offline, a symbol that doesn't exist, a market with no data on that timeframe). Expected: the chart area says why, the header keeps working, and the state keeps the symbol the user asked for. Test: Task 22 `TestFailedLoadSaysWhy`.
- **A window narrower than the header.** Expected: what TradingView's header does at that width (measured in Task 24), and the chart keeps its room. Test: Task 24 `TestNarrowWindowKeepsTheChart`.
- **A click on the chart while a field has the keyboard.** Expected: the field gives the keyboard up, as on TradingView, and the next `⌥L` reaches the chart. Test: Task 23 `TestPressOnTheChartLeavesTheField`.

---

### Task 19: The chart gives up its keys and says why it is empty

**Files:**
- Modify: `internal/desktop/chart/chart.go`, `internal/desktop/chart/input.go` (`handleKeys`), `internal/desktop/chart/frame.go`, `internal/desktop/chart/modes_test.go`, `internal/desktop/chart/input_test.go`
- Create: `internal/desktop/chart/status.go`, `internal/desktop/chart/status_test.go`

This is 1a's Ruling II (final review, Important 4 and 7) and Ruling JJ. It has no UI of its own, so it has no measuring step.

**Interfaces:**
- Produces:

```go
// Shortcuts is whether the chart reads ⌥L, ⌥P, ⌥I and ⌥R itself. New sets it; the shell clears it and
// calls the methods below for the chart that is active.
Shortcuts bool // field of Chart

func (c *Chart) ToggleMode(m scale.Mode) // m, or scale.Normal when m is on already

type Status uint8
const (
	Ready         Status = iota
	NoData               // SetSeries hasn't been called, or was called with nil
	NoBars               // the series has no bars
	NothingToShow        // there are bars, but the chart type makes none of them (a box or range too small for the data, 1a Rulings H and I)
	NoPrices             // no bar in view has a price
	TooSmall             // the plot is under 10 device px
)
func (c *Chart) Status() Status // as of the last Layout
```

With `Shortcuts` false the chart registers no key filter. `NoPrices` also fixes a 1a leftover: the legend's title row is drawn in that state, where it used to vanish.

- [ ] **Step 1: Write the failing tests:** `TestShortcutsOff` (a chart with `Shortcuts = false`: ⌥L through the router leaves `Mode()` Normal, and a `key.Filter{Name: "L", Required: key.ModAlt}` read after the chart's layout gets the event), `TestToggleMode`, `TestStatus` (a table: no series; an empty series; Renko with box 1e-9 on the fixture's first 500 bars; bars whose prices are all NaN; a 5×5 px chart; 500 ordinary bars is `Ready`), `TestLegendTitleShowsWithoutPrices`.
- [ ] **Step 2: Run** `go test ./internal/desktop/chart/ -run 'ShortcutsOff|ToggleMode|Status|LegendTitle'`. Expected: FAIL.
- [ ] **Step 3: Implement.** The existing key tests keep passing with `Shortcuts` true.
- [ ] **Step 4: Run** `go test ./internal/desktop/chart/ ./cmd/tradecraft-desktop/`. Expected: PASS; the golden job stays green (no pixel changes).
- [ ] **Step 5: Commit** `git commit -m "Let the app take the chart's shortcuts, and have the chart say why it is empty"`

---

### Task 20: The shell's frame, its interfaces, its flags and `desktop.json`

**Files:**
- Create: `internal/desktop/shell/shell.go`, `internal/desktop/shell/data.go` (the interfaces and their plain types), `internal/desktop/shell/layout.go`, `internal/desktop/shell/metrics.go` (every measured length of the shell, each with the row of the measurements file it comes from), `internal/desktop/shell/prefs.go`, `internal/desktop/shell/shell_test.go`, `internal/desktop/shell/prefs_test.go`, `internal/desktop/loader/loader.go` (moved from `cmd/tradecraft-desktop/loader.go`, exported as `loader.Loader[T]`, with its test)
- Create: `cmd/tradecraft-desktop/bare.go` (1a's `ui`, moved out of `main.go` unchanged), `cmd/tradecraft-desktop/data.go` (`shell.Data` from `internal/providers`), `cmd/tradecraft-desktop/prefsfile.go` (`shell.PrefsStore` on `data/desktop.json`), `cmd/tradecraft-desktop/data_test.go`
- Modify: `cmd/tradecraft-desktop/main.go` (flags, the choice between the shell and the bare window, the pinch hook handed to the shell), `cmd/tradecraft-desktop/flags_test.go`

**Interfaces:**
- Consumes: `kit.Theme` (its `Host` field), `kit.Host`, `kit.FocusSet`; `chart.New`, `Chart.Pinch`; `state.State`, `state.Change`.
- Produces:

```go
package shell

// Data is where the shell gets what it shows. The desktop app fills it with direct calls into
// internal/providers, the web version with the server's HTTP API (stage 1c), tests with a fake. Every
// method may block and is called on a goroutine, never in a frame.
type Data interface {
	Candles(ctx context.Context, symbol, tf string, limit int) (series.Chart, error)
	Search(ctx context.Context, q string) ([]Symbol, error)
	Resolve(ctx context.Context, raw string) (id string, err error)
	Quotes(ctx context.Context, symbols []string) (map[string]Quote, error)
	Sources(ctx context.Context) (map[string]Source, error) // the data sources by name: providers.Health
}
// PR 4 adds Live to Data, PR 6 adds Indicators and Compute.

type Symbol struct { // a search result; the JSON is /api/search's
	ID       string `json:"symbol"`
	Name     string `json:"name"`
	Type     string `json:"type"`
	Exchange string `json:"exchange"`
}
type Quote struct { // /api/quotes' value for one symbol
	Price     float64 `json:"price"`
	ChangePct float64 `json:"changePct"`
	Err       string  `json:"error"`
}
type Source struct {
	OK    bool   `json:"ok"`
	Error string `json:"error"`
}

// State is the saved state: what state.Store has. *state.Store is one; the web version's is
// internal/state/remote's (stage 1c).
type State interface {
	View(fn func(*state.State))
	Update(origin string, fn func(*state.State))
	Subscribe(fn func(state.Change)) (cancel func())
}

// PrefsStore keeps what one surface remembers for itself: data/desktop.json, or the browser's localStorage.
type PrefsStore interface {
	Load() ([]byte, error) // nil and no error when there is nothing yet
	Save(b []byte) error
}

type Config struct {
	State   State
	Data    Data
	Prefs   PrefsStore
	GOOS    string           // whose key names are printed: runtime.GOOS on the desktop, the visitor's system in a browser
	Web     bool             // in a browser page (stage 1c reads it)
	Now     func() time.Time // time.Now
	Wake    func()           // the window's Invalidate
	OpenURL func(url string) // the system's browser, or a new tab
}

func New(cfg Config) *Shell
func (s *Shell) Layout(gtx layout.Context) layout.Dimensions
func (s *Shell) SetWindow(size image.Point, mode string) // from app.ConfigEvent, in dp; remembered in the preferences
func (s *Shell) WindowSize() (size image.Point, mode string, ok bool)
func (s *Shell) Pinch(factor float64, x, y float32) // one step of a trackpad pinch at a place of the window, in px; over the chart it zooms
func (s *Shell) Close()                             // cancels loads and saves the preferences. It doesn't close the State: whoever made it does

// Prefs is what PrefsStore holds, as JSON.
type Prefs struct {
	Window struct {
		W, H int    // dp
		Mode string // "windowed", "maximized" or "fullscreen"
	}
	SideW    int   // PR 5
	SideOpen *bool // PR 5
	Extra    map[string]json.RawMessage // keys this build doesn't know
}
```

`shell.Origin = "desktop"` is the origin of the shell's own `Update` calls, the value `state.Change.Origin` documents. The web version passes the same word: its store adds what tells two pages apart.

**Step 1 measures** the regions on tradingview.com at 1280×800: the header's height and the line under it, the left toolbar's width (not built in 1b; recorded for stage 2), the right widget rail's width (PR 5), the bottom bar (38 dp and a 1 dp line, already in the file), and the chart's rectangle between them. Until then the header is 44 dp (browser) including its 1 dp `Border` line.

Regions, top to bottom: the header (Task 24); the middle row, which is the chart and from PR 5 the side panel and its rail at the right; from PR 7 the bottom bar. Over all of it `th.Host.Layout`, which the shell calls after its content as `kit.Host`'s comment says: content laid out with `gtx.Disabled()` while `host.Modal()`. Until Task 24 the header is an empty strip.

The preferences hold the window's size and mode, not its position: Gio v0.10.3's `app.Config` has no position to read or set. Unknown keys survive as in `state.json`. They are saved 400 ms after the last change on a goroutine, and in `Close`. `prefsfile.go` writes `data/desktop.json` through a temp file and a rename.

`cmd/tradecraft-desktop/data.go` is the desktop's `Data`: `Candles` is `providers.LoadCandles`, `Search` `providers.Search`, `Resolve` `providers.Resolve` (its `ID`), `Quotes` `providers.GetQuotes`, `Sources` `providers.Health`, each converted to the shell's types.

Flags of `tradecraft-desktop`: with none it opens the shell. `-home DIR` is `paths.Resolve`'s root and `-port N` is the first port the in-process server tries (3777 by default, 0 for any). Every flag 1a has (`-fixture`, `-type`, `-theme`, `-scale`, `-inverted`, `-volume`, `-rects`, `-symbol`, `-tf`, `-limit`, `-small-text-weight`, `-specimen` and the measurement flags) opens 1a's bare window as before, so `perf.sh` and 1a's tests are untouched; `-bare` alone does the same. A 1a flag together with `-home` or `-port` is an error. The window loop passes the pinch hook's events (`internal/desktop/pinch`, macOS only) to `Shell.Pinch`; the shell knows nothing of the hook.

- [ ] **Step 1: Measure** the regions listed above, in both themes, and write them into `tradingview-ui-measurements.md` under "Layout".
- [ ] **Step 2: Write the failing tests:** `TestShellRegions` (1280×800 at 1×: the chart's rectangle starts under the header's measured height and fills the rest; at 2× everything doubles), `TestIdleShellAsksForNoFrames` (after the first load is applied: five frames with no events, `Wakeup` is false or is the chart's countdown tick; with bars that are all closed it is false), `TestPrefsRoundTrip` (unknown keys, and a store that has nothing), `TestWindowSizeIsRemembered` (`SetWindow(1100×700, "windowed")`, `Close`, a new shell on the same store: `WindowSize` returns it), `TestPinchOverTheChartZooms` (a pinch at the chart's middle changes the bar spacing; one over the header doesn't), `TestCloseLeavesTheStateOpen` (after `Close` an `Update` on the store still works), `TestFlagsPickTheWindow` (no flags: shell; `-fixture x`: bare; `-fixture x -port 0`: an error), and in `data_test.go` `TestDataConvertsProviderTypes` (a `providers.SearchResult` and a `providers.Quote` with an error become the shell's).
- [ ] **Step 3: Run** `go test ./internal/desktop/shell/ ./internal/desktop/loader/ ./cmd/tradecraft-desktop/`. Expected: FAIL.
- [ ] **Step 4: Implement.** `kittest.Window` drives `Shell.Layout` in every shell test; `shell_test.go` has `newTestShell(t, stateJSON string) (*Shell, *kittest.Window, *fakeData)`, which opens a real `state.Store` on a temp folder holding `stateJSON`, an in-memory `PrefsStore`, and a `fakeData` that serves `testBars` for any symbol and records what was asked.
- [ ] **Step 5: Run** the same command. Expected: PASS.
- [ ] **Step 6: Commit** `git commit -m "Add the shell's frame around the chart, with its data and state behind interfaces"`

---

### Task 20a: The shell compiles for the browser

**Files:**
- Create: `cmd/tradecraft-web/main.go` (build constraint `js && wasm`), `cmd/tradecraft-web/stub.go` (the same constraint), `build/wasm-imports.sh`
- Modify: `.github/workflows/desktop.yml` (job `wasm`)

The parity design has CI compile the shell for WebAssembly from stage 1b on, so that nothing native gets into it before stage 1c builds the real page.

**Interfaces:**
- Consumes: `shell.New`, `shell.Config`, `shell.Data`, `shell.State`, `shell.PrefsStore`.
- Produces: `cmd/tradecraft-web`, a program that links for `GOOS=js GOARCH=wasm`. In this PR it opens the shell in a Gio window with `stubData`, whose every method returns the error `The web version isn't connected yet.`, `stubState`, a `state.State` in memory, and a `PrefsStore` that keeps nothing. Stage 1c replaces them.

`build/wasm-imports.sh` prints and fails on any of these, and prints nothing when the rule holds:

```sh
#!/bin/sh
# The shell and what it is made of must run in a browser: no server, no providers, no files, no cgo.
set -eu
export GOOS=js GOARCH=wasm
direct=$(go list -f '{{join .Imports "\n"}}' ./internal/desktop/shell | grep -E '^(os|os/.*|net/http|syscall|tradecraft/internal/(server|providers|paths|instance|store|customjs|cli))$' || true)
deps=$(go list -deps ./internal/desktop/shell ./cmd/tradecraft-web | grep -E '^tradecraft/internal/(server|providers|paths|instance|store|customjs|cli)$' || true)
# cgo is off for js, so this one asks as a Mac would: no file of the shell itself imports "C".
cgo=$(GOOS=darwin GOARCH=arm64 CGO_ENABLED=1 go list -f '{{join .CgoFiles " "}}' ./internal/desktop/shell)
[ -z "$direct$deps$cgo" ] || { echo "not allowed in the browser build:"; echo "$direct"; echo "$deps"; echo "$cgo"; exit 1; }
```

The `wasm` job (ubuntu-24.04, Go from `go.mod`, none of Gio's apt packages, which the browser build doesn't use):

```yaml
      - run: build/wasm-imports.sh
      - run: GOOS=js GOARCH=wasm go build ./internal/desktop/...
      - run: GOOS=js GOARCH=wasm go vet ./internal/desktop/shell/... ./cmd/tradecraft-web/...
      - run: GOOS=js GOARCH=wasm go build -o "$RUNNER_TEMP/app.wasm" ./cmd/tradecraft-web
      - run: ls -l "$RUNNER_TEMP/app.wasm" && gzip -9 -c "$RUNNER_TEMP/app.wasm" | wc -c
```

The last line prints the size; stage 1c turns it into a limit.

- [ ] **Step 1: Run** `GOOS=js GOARCH=wasm go build ./internal/desktop/...` on the branch as it is. Expected: PASS for `chart`, `kit`, `icons`, `theme`, `fonts`, `loader` and `shell` (the parity design's trial compiled 1a's chart unchanged; `pinch` has a file for every system but macOS). If a package fails, fix the build constraint that causes it before going on, and say which in the report.
- [ ] **Step 2: Write** the script, `cmd/tradecraft-web` and the job. Run the script with a line `import _ "os"` added to `shell.go` for a moment. Expected: it prints `os` and exits 1; without the line it prints nothing.
- [ ] **Step 3: Run** the job's commands locally. Expected: PASS, and a size under 30 MB raw.
- [ ] **Step 4: Commit** `git commit -m "Build the shell and a stub web page for WebAssembly in CI, and keep native code out of the shell"`

---

### Task 21: One writer, one window

**Files:**
- Create: `internal/desktop/single/single.go`, `internal/desktop/single/single_test.go`, `internal/server/listen.go` (`Listen`, `LocalURL`, `OpenBrowser`, moved from `cmd/tradecraft/main.go`'s `listen`, `localURL` and its browser launcher), `cmd/tradecraft-desktop/run.go`, `cmd/tradecraft-desktop/raise.go`, `cmd/tradecraft-desktop/raise_test.go`, `cmd/tradecraft-desktop/running.go` (the "already running" window)
- Modify: `cmd/tradecraft/main.go` (uses `server.Listen` and the others), `cmd/tradecraft-desktop/main.go`

All of this is native and none of it is in the shell.

**Interfaces:**
- Consumes: `instance.Acquire`, `Held`, `Writer.Announce`; `server.Config.State`, `Config.Raise`, `Server.Stop`, `POST /api/raise`; `state.Open`.
- Produces:

```go
package single

var ErrRaised = errors.New("another TradeCraft window came forward")

// Start makes this process the writer of dataDir. When another process is, it asks that one to bring its
// window forward: ErrRaised when it did, the *instance.Held when it has no window or didn't answer.
func Start(dataDir string) (*instance.Writer, error)

// package server
func Listen(host string, start, tries int) (net.Listener, int, error)
func LocalURL(host string, port int) string
func OpenBrowser(url string)

// package main (cmd/tradecraft-desktop)
// raiser is server.Config.Raise for a window: Raise, called on the server's goroutine, asks the window
// loop to bring the window forward and wakes it.
type raiser struct{ /* a flag and the window's Invalidate */ }
func (r *raiser) Raise() bool           // true; the loop does it at its next event
func (r *raiser) Pending() bool         // once per Raise
```

Start-up order in `run.go`: `paths.Resolve(-home, paths.OS())` and `Ensure`; `single.Start`, which takes the lock before anything reads the folder; on `ErrRaised` exit with status 0; on `*instance.Held` show the "already running" window; otherwise `store.DataDir = home.DataDir`, `state.Open`, `server.New(server.Config{Host: "127.0.0.1", Web: web.Files, CustomDir: home.CustomDir, Root: home.Root, State: st, Raise: r.Raise})` (which starts the alert checker, so alerts are evaluated by this process and no other), `server.Listen("127.0.0.1", port, 20)`, `Announce`, then `shell.New` with `State: st` and the window.

On the way out: `Shell.Close`, which stops the last thing besides the server that changes the state, and then `srv.Stop(hs, writer)`, which ends the event streams and the HTTP server, stops the alert checker, closes the store and frees the lock. `Server.Stop`'s comment asks for this order.

The window loop calls `w.Perform(system.ActionRaise)` when `raiser.Pending()`. Gio implements that on macOS, Windows and X11; on Wayland it does nothing, which is left as it is.

The design doesn't say what a desktop launch does when a headless `tradecraft` server holds the folder. This plan shows a small window, 420×180 dp, with the text `TradeCraft is already running as a server on this data folder.`, the server's URL, and the buttons `Open in browser` and `Quit`. It never starts a second writer. TradingView has no such window, so there is nothing to measure; it uses the kit's dialog sizes.

- [ ] **Step 1: Write the failing tests** (the holder is the test itself: it holds `instance.Acquire` on a temp folder and announces an `httptest.Server`): `TestStartTakesAFreeFolder`, `TestStartRaisesTheOther` (the holder answers `POST /api/raise` with 200: `ErrRaised`, and the holder saw one POST with the `x-qt` header), `TestStartWithAWindowlessHolder` (409: `*instance.Held` with the URL), `TestStartWithASilentHolder` (no record: `*instance.Held` with `Known` false, within 3 s), `TestRaiseAsksTheWindow` (`raiser.Raise` returns true and calls the wake function once; `Pending` is true once and then false), `TestStopOrder` (in `cmd/tradecraft-desktop`: a run on a temp folder that is stopped has written `desktop.json`, has no `tradecraft-app.json` left, and `instance.Acquire` on the folder succeeds).
- [ ] **Step 2: Run** `go test ./internal/desktop/single/ ./cmd/tradecraft-desktop/ -run 'Start|Raise|StopOrder'`. Expected: FAIL.
- [ ] **Step 3: Implement.**
- [ ] **Step 4: Run** `go test ./internal/desktop/... ./internal/server/... ./cmd/...` and `build/wasm-imports.sh`. Expected: PASS and no output.
- [ ] **Step 5: Try it by hand** with two temp-folder launches: `go run ./cmd/tradecraft-desktop -home /tmp/tc-a -port 0` twice. Expected: the second prints nothing and exits 0, and `curl -s -X POST -H 'x-qt: 1' <first's URL>/api/raise` answers `{"ok":true}`. Whether the window visibly comes forward is the owner's check in Task 52 (an agent can't see it).
- [ ] **Step 6: Commit** `git commit -m "Make the desktop app the data folder's writer and bring its window forward on a second launch"`

---

### Task 22: The state on screen: load it, show it, write it back

**Files:**
- Create: `internal/desktop/shell/view.go`, `internal/desktop/shell/load.go`, `internal/desktop/shell/view_test.go`, `internal/desktop/shell/load_test.go`

**Interfaces:**
- Consumes: `State.View`, `Update`, `Subscribe`; `Data.Candles`; `loader.Loader`; `chart.SetSeries`, `SetType`, `SetMode`, `Status`.
- Produces (package-private, used by every later shell task):

```go
// view is what the shell shows of the state, with the defaults filled in.
type view struct {
	Pane       int // index into state.Panes of the chart on screen
	Symbol, TF string
	Type       chart.Type
	Log        bool
	Indicators []state.Indicator
	Theme      string // "dark" or "light"
	Volume     bool
	Bars       int
	UTC        bool
}
func viewOf(s *state.State) view
func (s *Shell) change(fn func(st *state.State, p *state.Pane)) // State.Update(Origin, …) on the pane on screen, making panes[0] when there is none
func (s *Shell) setSymbol(sym string)
func (s *Shell) setTf(tf string)
func (s *Shell) setType(t chart.Type)
func (s *Shell) setTheme(name string)
func cleanBars(bars []series.Candle) (kept []series.Candle, dropped int)
```

Defaults are the ones today's browser version fills in, because both read the same file (`web/js/app.js` `init` and `ChartPane`): symbol `BINANCE:BTCUSDT`, timeframe `1D`, type `candles`, indicators EMA 21 and RSI when the state has no `panes` at all, theme `dark`, volume on, 3000 bars, local time. The pane on screen is `panes[active]`, or `panes[0]` when `active` is missing or out of range. 1b shows one chart whatever `layout` says; the other panes and `layout` are left as they are. An unknown `type` shows candles and is not rewritten. `Bars` is clamped to 200 to `series.MaxBars`.

`change` never writes defaults the user didn't touch (absent stays absent): `setTf` on a state without panes writes `{"panes":[{"tf":"4h"}]}`. `setSymbol` also removes the symbol from the pane's `compare`, as the browser's does. When a load returns another id than was asked for (the resolved one), the shell writes that id.

Each frame the shell compares `viewOf` with what it last applied: symbol, timeframe, `Bars` or `UTC` changed starts a load; `Type` changed is `SetType`; `Log` is `SetMode`; `Theme` swaps both themes, keeps `SmallWeight` and hands the kit theme's `Host` to the new one; `Volume` is `ShowVolume`. The comparison runs only when the state reported a change (a flag set by `Subscribe`, which also calls `Wake`), so changes made elsewhere reach the window (exit step 7) and an idle frame costs nothing.

`load.go`: one load at a time through `loader.Loader`; the newest wins. Its goroutine fetches with `Data.Candles`, clones the bars, runs `cleanBars`, which drops bars whose open, high, low or close isn't a finite number (1a Ruling KK: one such bar leaves Heikin Ashi empty from there on), and builds the `chart.Data` with `Shift` 0 when `UTC` and `scale.Shift` otherwise.

**Step 1 measures** what TradingView's chart area shows while a symbol loads, for a symbol with no data on an interval, and for a symbol that doesn't exist (the wording, its place, text size and colour, any spinner and its timing). Our wording stays our own where TradingView's is a sentence (design, "Differences that stay"): while loading `Loading BTCUSDT…`; after an error `Couldn't load BINANCE:BTCUSDT on 4h.` and the error on a second line; `NoBars`: `No data for this symbol and timeframe.`; `NothingToShow`: `This chart type's box size is too small for these bars.` Place, size and colour follow the measurement.

- [ ] **Step 1: Measure** the three states above, both themes, into the measurements file under "Chart area messages".
- [ ] **Step 2: Write the failing tests:** `TestViewDefaults` (an empty state), `TestViewOfTheBrowsersFile` (PR 1's `browser-full.json`: the active pane's symbol, timeframe, type, theme and four indicators), `TestViewWithABadActive` (`active` 9 with two panes: pane 0), `TestChangeWritesOnlyWhatChanged` (the `setTf` case above; `setSymbol("US:AAPL")` on a pane with `compare: ["US:AAPL","US:MSFT"]` leaves `["US:MSFT"]`), `TestChangeKeepsUnknownPaneKeys`, `TestStartLoadsTheStatesChart` (`fakeData` was asked for the state's symbol and timeframe with its `bars`; the chart has that type; the theme is the state's), `TestABrowserChangeReachesTheWindow` (`Store.Patch("http", {"panes":[{…"tf":"1h"}]})`: `Wake` was called; the next frame asks `fakeData` for 1h), `TestOurOwnChangeLoadsOnce`, `TestFailedLoadSaysWhy` (the fake fails: `w.Find` has the message with the symbol and the timeframe, and the error; the state still has the new symbol; a later `setSymbol` loads again; with zero bars: the no-data text), `TestCleanBars` (a NaN close and an infinite high are dropped, the rest is in order, `dropped` is 2), `TestResolvedSymbolIsWritten`, `TestThemeSwitchKeepsTheHost` (a popup that is open stays open across `setTheme`).
- [ ] **Step 3: Run** `go test ./internal/desktop/shell/ -run 'View|Change|Load|Start|Browser|Clean|Resolved|ThemeSwitch'`. Expected: FAIL.
- [ ] **Step 4: Implement.**
- [ ] **Step 5: Run** `go test -race ./internal/desktop/shell/` and `build/wasm-imports.sh`. Expected: PASS and no output.
- [ ] **Step 6: Commit** `git commit -m "Show the saved state in the window and write changes back through the State interface"`

---

### Task 23: Shortcuts go through the shell

**Files:**
- Create: `internal/desktop/shell/keys.go`, `internal/desktop/shell/keys_test.go`

This is 1a's "carry to 1b" (shortcuts fire in text fields; held keys repeat), the rest of Ruling JJ, and what PR 2's Task 14 carried here: `Typing` once per frame, `Focus` before `SetText`, and a press on the chart.

**Interfaces:**
- Consumes: `kit.FocusSet.Typing`, `kit.Host.Any`, `kit.Shortcut`; `Chart.ToggleMode`, `SetInverted`, `ResetView` with `Chart.Shortcuts = false`.
- Produces:

```go
type command uint8
const (cmdLog command = iota; cmdPercent; cmdInvert; cmdResetView)

// bindings is every shortcut of the app: the one table tooltips and menus print from. Web is false for a
// shortcut that a browser keeps for itself (⌘T, ⌘W, ⌘L, ⌘N and their Ctrl forms); none of 1b's is one.
var bindings = []struct {
	Keys kit.Shortcut
	Cmd  command
	Web  bool
}{
	{kit.Shortcut{Mods: key.ModAlt, Key: "L"}, cmdLog, true},
	{kit.Shortcut{Mods: key.ModAlt, Key: "P"}, cmdPercent, true},
	{kit.Shortcut{Mods: key.ModAlt, Key: "I"}, cmdInvert, true},
	{kit.Shortcut{Mods: key.ModAlt, Key: "R"}, cmdResetView, true},
}
func (s *Shell) readKeys(gtx layout.Context)     // first thing in Layout
func (s *Shell) Blur()                           // the window or the page lost the focus: held keys are forgotten
func (s *Shell) onLetter(fn func(letter string)) // Task 26
func (s *Shell) onDigit(fn func(digit string))   // Task 27
```

`readKeys` asks `focus.Typing(gtx)` once, before it reads the first key of the frame, and reads no filter at all when that or `th.Host.Any()` is true. It doesn't ask again in the frame: a field that gets the focus in the middle of a frame doesn't get that frame's keys as text, so the handlers put them in with `TextField.Insert` (Tasks 26 and 27, and `kit`'s `TestTheWindowsLettersAndTheFieldsAreInOrder`).

Otherwise it reads the bindings' filters and, for letters and digits, one filter per key: `key.Filter{Name: n, Optional: key.ModShift}` for `A` to `Z` and `0` to `9`. It doesn't use a catch-all filter with an empty name. In a browser Gio reports the Back button as a key (`key.NameBack`, `app/os_js.go`) and, when any filter takes it, sends the browser forward again, so a catch-all would stop the Back button from leaving the page.

A press of a shortcut counts once until its key is released: by the key's own release, by the release of Alt (macOS sends the letter's release without the modifier when Alt went up first), or when the window loses the focus. The window loop tells the shell with `Shell.Blur()`: on the desktop when `app.ConfigEvent` has `Focused` false. In a browser Gio's `Focused` says whether its hidden text area has the focus, not the page, so stage 1c calls `Blur` from the page's own `blur` event.

`cmdLog` writes the pane's `log` through `change`; percent and inverted are kept in the chart only until Task 48 gives them keys in the state.

A press on the chart takes the keyboard from a text field: when the chart's rectangle gets a pointer press, the shell executes `key.FocusCmd{}`. TradingView and any web page do this; without it somebody who clicks the interval field, then the chart, and presses `⌥L` gets nothing. Buttons already do it (PR 2, Ruling 1b-M).

- [ ] **Step 1: Measure** on tradingview.com: with the cursor in symbol search's field, click the chart: does the dialog close, and does the next `⌥L` toggle the log scale. Hold `⌥L`: does the scale toggle once or repeat. Record both under "Keys".
- [ ] **Step 2: Write the failing tests:** `TestShortcutsReachTheChart` (⌥L: log and `log: true` in the state; ⌥L again: off; ⌥P; ⌥I; ⌥R after a pan: the first view), `TestNoShortcutWhileTyping` (a focused `kit.TextField`: ⌥L, ⌥R and the letter E change nothing and open nothing), `TestTypingIsAskedOncePerFrame` (`w.Send` E, T, H with no frame between: the letter handler got all three though the handler focused a field at E), `TestNoShortcutUnderADialogOrMenu`, `TestAHeldKeyCountsOnce` (three presses without a release: one toggle; release, press: the second), `TestAltReleasedFirst` (press ⌥L, release Alt, release L, press ⌥L: two toggles), `TestBlurEndsAHeldKey`, `TestLettersAndDigitsGoToTheirHandlers` (E: the letter handler got "E"; Shift+E: "E"; 4: the digit handler got "4"; F5, Left and Space: neither), `TestBackIsNotTaken` (a `key.Event{Name: key.NameBack}` sent to the window asks for no frame: `w.Frames()` doesn't change), `TestPressOnTheChartLeavesTheField` (focus a field, click the chart: `focus.Typing` is false in the next frame, and ⌥L then toggles the scale).
- [ ] **Step 3: Run** `go test ./internal/desktop/shell/ -run 'Shortcut|Typing|Held|Alt|Blur|Letters|Back|PressOnTheChart'`. Expected: FAIL. **Step 4: Implement.** **Step 5: Run.** Expected: PASS.
- [ ] **Step 6: Commit** `git commit -m "Route shortcuts through the shell: to the active chart, once per press, and never while typing"`

---

### Task 24: The header

**Files:**
- Create: `internal/desktop/shell/header.go`, `internal/desktop/shell/mainmenu.go`, `internal/desktop/shell/tf.go`, `internal/desktop/shell/intervals.go`, `internal/desktop/shell/logo.go` (1a's `logo`, moved from `cmd/tradecraft-desktop`), `internal/desktop/shell/header_test.go`, `internal/desktop/shell/tf_test.go`, `internal/desktop/shell/intervals_test.go`
- Modify: `internal/desktop/icons/src/` (`menu.svg`, `star.svg`, `star-filled.svg`, drawn by us), `internal/desktop/icons/icons_gen.go`

Suits a UI-focused implementer.

**Interfaces:**
- Consumes: `kit.Button` (Bar, Segment), `kit.Menu`, `kit.Tip`; `view`, `setTf`, `setTheme`; `Data.Sources`, `Config.OpenURL`.
- Produces:

```go
var defaultFavourites = []string{"1m", "5m", "15m", "1h", "4h", "1D", "1W"} // today's TF_QUICK, until the user stars others
func normalizeTf(s string) (string, error) // shared with Task 27 and stage 1c's page address
func ticker(id string) string              // "BINANCE:BTCUSDT" → "BTCUSDT"; a spread as web/js/api.js's ticker
func (s *Shell) favourites() []string      // settings.favoriteTfs, or defaultFavourites
```

TradingView's header is the reference, not the browser UI's top bar. The table says what TradingView has, left to right, and what 1b builds of it. What is left out belongs to a later stage and leaves no gap (design, "Differences that stay").

| TradingView | 1b |
|---|---|
| Main menu button (the account's picture) with theme switch, help and more | A button with the TradeCraft mark that opens a menu: `Dark theme` with a toggle switch (38 × 20, thumb 14, measured), `Help`, which opens the README through `Config.OpenURL`. No account entries |
| Symbol button: magnifier and the symbol | The same, with our `icons.Search`; opens symbol search (Task 26) |
| Compare | Stage 3 |
| Interval: the starred intervals as buttons, the current one marked, then a button that opens the interval menu | The same. The menu lists `1m 3m 5m 15m 30m 45m`, `1h 2h 3h 4h`, `1D 1W 1M` and the second-based ones TradeCraft loads, in TradingView's sections and order, each row with a star at the right that adds it to or takes it from the buttons. When the current interval isn't starred, the menu's button shows it |
| Chart type: an icon button | Task 25 |
| Indicators | PR 6 |
| Indicator templates, Alert, Replay, undo and redo | Stages 3 and 4 |
| At the right: layout name, quick search, settings, full screen, snapshot, publish | Settings in PR 7. The rest: later stages, or never (publish) |
| (none) | A 9 dp dot at the far right for the state of the data sources: `Up`, `#f7a600`, `Down`, or `Muted` before the first load. Tooltip `All data sources responding`, or `Some sources are failing (a, b); fallbacks are in use.` TradeCraft's own, kept because fallbacks are how its free data works |

The starred intervals are saved in the state as `settings.favoriteTfs`, an array of interval strings, a new optional key that today's browser version keeps without reading. While it is absent the buttons are `defaultFavourites`. The browser UI's custom-interval field has no counterpart on TradingView and isn't built: typing digits opens the change-interval box (Task 27).

`normalizeTf`: trims; `(\d+)d` and `(\d+)w` become `D` and `W`; `D`, `W` and `M` alone are `1D`, `1W` and `1M`; a number alone is minutes, written as hours when it is a whole number of hours and as days when a whole number of days (`240` is `4h`, `1440` is `1D`); `h` and `s` in either case; `m` is minutes and `M` months; then `series.ParseTf` decides. Step 1 checks the rule for a number alone against TradingView's box and corrects it here if it differs.

The status dot is worked out from `Data.Sources` when a load ends, on that load's goroutine, not on a timer: the browser asks every 60 s, which would be a frame a minute in an idle window.

- [ ] **Step 1: Measure** on tradingview.com at 1280×800 and at 600×800, both themes: the header's height, padding and line; for the menu button, the symbol button, an interval button (plain, hovered, pressed, current), the interval menu's button, and a separator: size, padding, gap, radius, text size and weight, colours per state, and the tooltip's text and shortcut; the main menu's width, row height, padding and the switch; the interval menu's section headers, rows, star (plain, hovered, on) and order; what the header does at 600 px (which items go, whether it scrolls); what a number alone means in the change-interval box. Write them under "Header", with the date and how each was read.
- [ ] **Step 2: Write the failing tests:** `TestNormalizeTf` (`4h`→`4h`, `4H`→`4h`, `1d`→`1D`, `D`→`1D`, `2w`→`2W`, `240`→`4h`, `90`→`90m`, `1440`→`1D`, `5`→`5m`, `3M`→`3M`, `30s`→`30s`, ``, `x` and `0m`: errors), `TestHeaderShowsTheState` (`w.FindButton("BTCUSDT")`; the `4h` button is on; with 7m none is on and the menu's button reads `7m`), `TestIntervalButtons` (click `1h`: the state's `tf`, a load for 1h), `TestIntervalMenu` (open it, click `45m`: `tf` is `45m`; the row order is the measured one), `TestStarringAnInterval` (star `45m`: `settings.favoriteTfs` is the seven defaults and `45m` in the menu's order, and a button `45m` is in the header; unstar `1m`: it goes), `TestFavouritesFromTheState`, `TestThemeSwitch` (the state's `settings.theme` is `light`, the chart's background is the light theme's), `TestHelpOpensTheReadme`, `TestStatusDot` (all sources ok: `Up` and the first tooltip; one failing: amber and its name in the tooltip), `TestTooltipsOnTheHeader` (hover the symbol button for the measured delay: its tooltip), `TestHeaderSizes` (each measured size at 1× and 2×), `TestNarrowWindowKeepsTheChart` (600 px wide: the chart is 600 wide, and the header does what was measured).
- [ ] **Step 3: Run** `go test ./internal/desktop/shell/ -run 'Tf|Header|Interval|Starring|Favourites|Theme|Help|Status|Tooltips|Narrow'`. Expected: FAIL. **Step 4: Implement.** **Step 5: Run.** Expected: PASS.
- [ ] **Step 6: Compare.** Render the header in both themes at 1280×800 and put it next to TradingView's at the same size (overview, "Measuring and comparing"). Fix what differs; what stays different goes into the pull request's list with its reason.
- [ ] **Step 7: Commit** `git commit -m "Add the header: menu, symbol, starred intervals and the data status"`

---

### Task 25: The chart-type menu

**Files:**
- Create: `internal/desktop/shell/charttype.go`, `internal/desktop/shell/charttype_test.go`, `internal/desktop/icons/src/type-*.svg` (one per chart type, 28-box, drawn by us)
- Modify: `internal/desktop/icons/icons.go`, `internal/desktop/icons/icons_gen.go`

**Interfaces:**
- Consumes: `kit.Button` (Bar, icon only), `kit.Menu` (rows with icons: 40 dp, measured), `Menu.Open(th.Host, &button)`; `chart.Types`, `Type.Name`, `Type.ID`; `setType`.
- Produces: `func typeIcon(t chart.Type) *icons.Icon`.

TradingView's button shows the current type's icon, with the tooltip naming the type; its menu lists the types with icon and name, the current one as the inverted row. PR 2 measured the menu (rows 40 dp, padding 2 4, row radius 6, inset 6, icon 28, text 14 sp, 1 dp separators). The 15 icons are our own drawings in the 28-box, 1 px stroke family (TradingView spec, section 5); none is traced. The menu lists TradeCraft's 15 types in TradingView's order and groups; Step 1 records that order. Picking writes the pane's `type` and calls `SetType`, which resets the view.

- [ ] **Step 1: Measure** the button (size, states, tooltip), and the menu's order, groups and separators, both themes; the rows are measured already. Under "Chart type".
- [ ] **Step 2: Draw** the 15 icons and run `go generate ./internal/desktop/icons`. `TestGeneratedFileIsCurrent` and `TestEveryIconDraws` pass.
- [ ] **Step 3: Write the failing tests:** `TestChartTypeMenuListsAll15` (the names in the measured order, a separator between groups, an icon in every row), `TestPickingAType` (for each of the 15: pick it; the button's icon is `typeIcon` of it, its tooltip the name, the chart's `Type()` and the state's `type` id agree, and `Status()` is `Ready` on the test bars), `TestTypeFromTheBrowserIsShown` (a patch with `"type":"renko"`: the tooltip is `Renko`), `TestTheMenuHangsFromItsButton` (the menu's `Popup.Rect()` starts under the button's rectangle from `w.FindButton`).
- [ ] **Step 4: Run** (FAIL), implement, run (PASS).
- [ ] **Step 5: Compare** the open menu with TradingView's in both themes; fix or list.
- [ ] **Step 6: Commit** `git commit -m "Add the chart-type menu with all 15 types and their icons"`

---

### Task 26: Symbol search

**Files:**
- Create: `internal/desktop/shell/search.go`, `internal/desktop/shell/search_test.go`

Suits a UI-focused implementer.

**Interfaces:**
- Consumes: `kit.Dialog`, `kit.TextField` (Big), `kit.List`, `kit.ListItem`; `Data.Search`; `onLetter` (Task 23); `setSymbol`.
- Produces:

```go
// openSearch opens the dialog. pick is what choosing a symbol does (nil: setSymbol). PR 5 passes its own
// to add a symbol to a watchlist.
func (s *Shell) openSearch(title, initial string, pick func(symbol string))
```

TradingView's dialog is the reference: a title, a field with a magnifier, a row of category tabs, the result rows, a foot. 1b builds the title `Symbol search`, the field, and the rows; a result is the ticker in the measured weight, the name, and at the right the type and exchange. TradingView's category tabs filter by asset class; TradeCraft's search has no such filter yet, so the tabs aren't shown. When there are no results and the field has text, one row `Open <TEXT IN CAPITALS>` with `press Enter` at the right. Under the list, TradeCraft's own hint about where its data comes from stays, in the measured foot's style: `Crypto: Binance (falls back to Coinbase and Kraken). US stocks and ETFs: Nasdaq. Forex: Kraken. Global indices, futures and non-US stocks use Yahoo symbols (YAHOO:^FTSE, YAHOO:GC=F) when Yahoo is reachable.` At most 30 results.

The search runs after the pause that Step 1 measures (180 ms in the browser UI) since the last change to the field, on one timed frame and a goroutine, and its result is shown only if the field still has that text. Down and Up move the highlighted row and stop at the ends; the shell reads those two keys before it calls any method of the field that takes a context, because Gio's editor takes them while it has the focus. Enter picks the highlighted row, or the typed text when there are no results; a click picks a row. Picking closes the dialog. Esc first leaves the field, then closes the dialog, as every dialog.

A letter typed in the window opens the dialog with that letter in the field and searches at once. The order is `field.Focus(gtx)` first and `field.SetText(letter)` after it; the other way round the letter is selected and the next one replaces it. Letters and digits that `readKeys` hands over in the same frame go in with `field.Insert`.

To be pinned down in this task: what Gio reports for `^` (Shift and 6 on a U.S. layout). If Gio names the key `6` with Shift, then Shift and a digit opens symbol search with `^`, as the browser UI does; say in the task report what was found, on macOS and in a browser.

- [ ] **Step 1: Measure** TradingView's dialog, both themes: its place and size at 1280×800 and at 600×800, radius, shadow, scrim; the title; the field (height, icon, text size, placeholder's wording and colour, the clear button); a result row (height, padding, the columns and their text sizes, weights and colours; hovered and highlighted); the foot; the pause between the last key and the request (from the page's network requests); what Down, Up, Enter, Esc and a click outside do; what typing a letter on the chart does to the field. Under "Symbol search".
- [ ] **Step 2: Write the failing tests:** `TestSearchOpensFromTheSymbolButton`, `TestSearchRunsAfterAPause` (type `eth`: `fakeData.Search` isn't called until the measured pause has passed, then once with `eth`), `TestStaleResultsAreDropped` (results for `et` arrive after the field says `eth`: not shown), `TestRows` (`w.Find("ETHUSDT")`, the name, `crypto · Binance`), `TestKeysPick` (Down, Enter: the second result's symbol is the state's and the dialog is closed), `TestRawSymbol` (no results, `vod.l`, Enter: `setSymbol("vod.l")`, and the row reads `Open VOD.L`), `TestClickPicks`, `TestALetterOpensSearch` (press E: the dialog is open, `field.Text()` is `E`, a search for `E` ran), `TestTypingFastKeepsEveryLetter` (`w.Send` the presses of E, T, H before any frame, then `Type("USDT")`: the field says `ETHUSDT`, and no shortcut ran), `TestPickIsCalled` (with a `pick` function: it gets the symbol and the state's symbol is unchanged), `TestSearchSizes` (the measured ones at 1× and 2×).
- [ ] **Step 3: Run** `go test ./internal/desktop/shell/ -run 'Search|Rows|Keys|Raw|Click|Letter|Typing|Pick'` (FAIL), implement, run (PASS).
- [ ] **Step 4: Compare** the dialog with five results with TradingView's, both themes; fix or list.
- [ ] **Step 5: Commit** `git commit -m "Add symbol search, opened by its button or by typing a letter"`

---

### Task 27: The change-interval box

**Files:**
- Create: `internal/desktop/shell/interval.go`, `internal/desktop/shell/interval_test.go`
- Modify: `internal/desktop/kit/textfield.go`, `internal/desktop/kit/textfield_test.go` (the large field), `internal/desktop/kit/gallery.go`

**Interfaces:**
- Consumes: `kit.Popup` (`Modal`, `Place: kit.Centered`, no `From`), `th.Host.Open`; `onDigit`; `normalizeTf`; `setTf`.
- Produces:

```go
// package kit: TextField gains
Large   bool // the change-interval box's field: 48 dp high, radius 8
Invalid bool // the ring and the border are in the Down colour, also without the focus

// package shell
func tfWords(tf string) string // "4h" is "4 hours", "1D" is "1 day", "30s" is "30 seconds", "1M" is "1 month"
```

PR 2 measured the box on TradingView (`tv-measured.md`, copied into the measurements file by Task 17a): 273 × 193, padding 40, radius 6, the title `Change interval` in 20 sp bold; the field 193 × 48 with radius 8 and a 2 dp focus ring in `#2962ff`; under it a 12 sp hint such as `1 minute`; for something that isn't an interval the ring and the hint are in the down colour and the hint reads `Not applicable` (seen for `1X`, `0`, `13M`, `1441` and an empty field). The kit's `TextField` has neither that height nor an error ring, so this task adds `Large` and `Invalid`.

Enter applies a valid interval and closes; Enter on an invalid one does nothing; Esc or a press outside closes without a change. A digit typed in the window opens the box: `field.Focus(gtx)`, then `field.SetText(digit)`, and the digits of the same frame through `Insert`. `1441` being refused shows that TradingView limits minutes to a day; `normalizeTf` follows whatever limits Step 1 finds.

- [ ] **Step 1: Measure** what is still missing, both themes: the box's place in the window, its fill, shadow and scrim, the field's text size and alignment, the hint's colour, which inputs are valid (`1`, `90`, `1440`, `1441`, `1h`, `25h`, `1D`, `400D`, `1W`, `53W`, `1M`, `12M`, `13M`, `30s`, `1S`, `1t`), and their hints. Under "Change interval".
- [ ] **Step 2: Write the failing tests:** kit: `TestLargeField` (48 dp high, radius 8), `TestInvalidRing` (the border's pixels are the `Down` colour, focused or not); shell: `TestTfWords`, `TestADigitOpensTheBox` (press 4: the box is open with `4` and `4 minutes`), `TestTypeAndEnter` (press 4, `Type("h")`, Enter: the state's `tf` is `4h`, the box is closed, a load ran), `TestInvalidInterval` (`4x`: `Not applicable`, `Invalid` is set, Enter changes nothing and the box stays), `TestEscCancels`, `TestDigitsTypedFastAreKept` (`w.Send` 2, 4, 0 before any frame: `240`, `4 hours`), `TestBoxSizes` (273 × 193 and the rest at 1× and 2×), `TestMeasuredLimits` (the table of Step 1).
- [ ] **Step 3: Run** (FAIL), implement, run (PASS).
- [ ] **Step 4: Compare** the box with `4h` and with `4x` with TradingView's, both themes; fix or list.
- [ ] **Step 5: Commit** `git commit -m "Add the change-interval box, opened by typing a digit"`

---

### Task 28: The shell's golden images and the side-by-side comparison

**Files:**
- Create: `internal/desktop/shell/golden_test.go` (build tag `golden`), `internal/desktop/shell/golden_cases_test.go`, `internal/desktop/shell/testdata/golden/*.png`

**Interfaces:**
- Consumes: `goldentest`; `fixture.Load`; `newTestShell`.

The shell is rendered at 1280×800 dp with the fixture's last 3,000 bars as BINANCE:BTCUSDT 1h, the clock fixed as in the chart's goldens, and no network. Cases, each dark and light at 1× and 2× (28 files): `shell` (as it starts), `shell-menu` (the main menu open), `shell-intervals` (the interval menu open), `shell-search` (the dialog with five fake results, the second highlighted), `shell-types` (the chart-type menu open on Heikin Ashi), `shell-interval` (the box with `4h`), `shell-failed` (a load that failed). `TestGoldenFilesAreTheCommittedCases` is copied for this folder.

- [ ] **Step 1: Write** the cases and `TestGolden`.
- [ ] **Step 2: Push;** take the images from the `golden-diff` artifact.
- [ ] **Step 3: Compare every case** with tradingview.com in the same state, same theme, 1280×800 (overview, "Measuring and comparing"): the header's heights, gaps and text sizes, the menus, the dialog's place and size, the box. Fix what is off in the code, not the images. Write the differences that stay, each with its reason, into the pull request's description.
- [ ] **Step 4: Commit the images**, then `git commit -m "Add golden images of the shell"`.

---

### Task 28a: The README

**Files:**
- Modify: `README.md` ("Run it", "How it's built", "Where it's going")

The owner wants the README current before anything merges to `main`.

- [ ] **Step 1: Write.** "Run it" gains how to start the desktop app from a checkout (`go run ./cmd/tradecraft-desktop`), that it serves the browser version on the same port while it runs, and that a second launch brings the first window forward. "How it's built" gains `internal/desktop/shell` with its two interfaces and the line that CI compiles it for WebAssembly. "Where it's going" marks what of stage 1b is done after this pull request.
- [ ] **Step 2: Check** every command in the changed sections by running it with a temp `-home` and `-port 0`.
- [ ] **Step 3: Commit** `git commit -m "README: the desktop app's window, and how the shell is built"`, and open the pull request into `desktop/stage-1b-2-kit`. The description lists exit steps 1, 2, 3, 8, 9 and the theme half of 6 as ready for the owner, the differences from TradingView that stay, and what an agent could not check (the window coming forward).
