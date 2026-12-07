# Stage 1b, PR 3: The Shell Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Put the 1a chart inside the app: a window that starts from `state.json`, is the data folder's writer and serves the browser UI, with a top bar (symbol, timeframes, chart type, theme, help, status), symbol search, the change-interval box and shortcuts that go to the chart and never into a text field.

**Architecture:** `internal/desktop/shell` is the window's content: it owns one `chart.Chart`, a `kit.Host`, a `kit.FocusSet` and a view of the `state.Store`. The shell reads the state into a small `view` struct and applies the difference to the chart; every user action is a `Store.Update`. Bars load on a background goroutine as in 1a. `internal/desktop/single` decides at start whether this process is the writer or hands over to the one that is. `cmd/tradecraft-desktop` wires them and keeps 1a's bare window for measurements.

**Tech Stack:** Go 1.27.1, `gioui.org v0.10.3`, the kit from PR 2, `internal/state`, `internal/paths` and `internal/instance` from PR 1.

**Spec:** design "Who writes the data folder", "`internal/state`" (window sizes), "UI building blocks" (shortcuts), "Stages / 1b"; TradingView spec section 3 ("Text fields") and section 4 ("Typing"); `web/index.html`, `web/css/app.css` (`.topbar` to `.status`, `.pane-msg`, `.modal`, `.list`), `web/js/app.js` (`buildToolbar`, `syncToolbar`, `setTf`, `setSymbol`, `openSymbolSearch`, `bindKeys`). Overview: `2026-12-07-stage-1b-overview.md`.

## Global Constraints

The overview's Global Constraints apply. For this PR in particular:

- Branch `desktop/stage-1b-3-shell`, cut from `desktop/stage-1b-2-kit`.
- The package is `internal/desktop/shell`, not the design's `internal/desktop/app`: it imports `gioui.org/app`.
- Nothing that can wait runs on the UI thread: candle loads, symbol search and state writes are on goroutines that end with one `Wake()`. The shell asks for no frame of its own. `TestIdleShellAsksForNoFrames` (Task 20) holds every later task to that.
- A test never opens a real window, never listens on 3777 or 3778, and gets its data folder from `t.TempDir()`. A hand run by an agent uses `-home <temp folder> -port 0`.
- `Consumes` blocks name PR 1's and PR 2's interfaces as those plans define them. If a review there changed a name, the controller updates this file before dispatching a task.

## Review Focus

- **Typing fast.** The first letter opens symbol search; the next ones arrive before the search field has the keyboard. Expected: every letter ends up in the field, none is lost and none is taken as a shortcut. Test: Task 26 `TestTypingFastKeepsEveryLetter`.
- **A load that fails, or returns no bars** (offline, a symbol that doesn't exist, a market with no data on that timeframe). Expected: the chart area says why, the top bar keeps working, and the state keeps the symbol the user asked for. Test: Task 22 `TestFailedLoadSaysWhy`.
- **A window narrower than the top bar.** Expected: the bar scrolls sideways as the browser's does and the chart keeps its room. Test: Task 24 `TestNarrowWindowKeepsTheChart`.

---

### Task 19: The chart gives up its keys and says why it is empty

**Files:**
- Modify: `internal/desktop/chart/chart.go`, `internal/desktop/chart/input.go` (`handleKeys`, from line 329), `internal/desktop/chart/frame.go`, `internal/desktop/chart/modes_test.go`, `internal/desktop/chart/input_test.go`
- Create: `internal/desktop/chart/status.go`, `internal/desktop/chart/status_test.go`

This is 1a's Ruling II (final review, Important 4 and 7) and Ruling JJ.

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

### Task 20: The shell's frame, its flags and `desktop.json`

**Files:**
- Create: `internal/desktop/shell/shell.go`, `internal/desktop/shell/layout.go`, `internal/desktop/shell/prefs.go`, `internal/desktop/shell/shell_test.go`, `internal/desktop/shell/prefs_test.go`, `internal/desktop/loader/loader.go` (moved from `cmd/tradecraft-desktop/loader.go`, exported as `loader.Loader[T]`, with its test)
- Modify: `cmd/tradecraft-desktop/main.go` (flags, the choice between the shell and the bare window), `cmd/tradecraft-desktop/flags_test.go`
- Create: `cmd/tradecraft-desktop/bare.go` (1a's `ui`, moved out of `main.go` unchanged)

**Interfaces:**
- Consumes: `kit.Theme`, `kit.Host`, `kit.FocusSet`; `chart.New`; `state.Store`; `paths.Home`.
- Produces:

```go
package shell

// Data is where the shell gets what it shows. cmd/tradecraft-desktop fills it from internal/providers; tests fake it.
type Data struct {
	Candles func(ctx context.Context, symbol, tf string, limit int) (series.Chart, error)
	Search  func(ctx context.Context, q string) []providers.SearchResult
	Resolve func(ctx context.Context, raw string) (providers.Symbol, error)
	Quotes  func(ctx context.Context, symbols []string) map[string]providers.Quote
	Health  func() map[string]providers.HealthEntry
	OpenURL func(url string)
}

type Config struct {
	Home  paths.Home
	Store *state.Store
	Data  Data
	GOOS  string           // runtime.GOOS; tests set it to check shortcut labels
	Now   func() time.Time // time.Now
	Wake  func()           // the window's Invalidate
}

func New(cfg Config) *Shell
func (s *Shell) Layout(gtx layout.Context) layout.Dimensions
func (s *Shell) SetWindow(size image.Point, mode string) // from app.ConfigEvent, in dp; remembered in desktop.json
func (s *Shell) WindowSize() (size image.Point, mode string, ok bool)
func (s *Shell) Close() // cancels loads, writes desktop.json, flushes the store

// Prefs is data/desktop.json: what only the desktop app keeps.
type Prefs struct {
	Window struct {
		W, H int    // dp
		Mode string // "windowed", "maximized" or "fullscreen"
	}
	SideW    int  // PR 5
	SideOpen *bool
	Extra    map[string]json.RawMessage
}
func LoadPrefs(dataDir string) Prefs
func (p Prefs) Save(dataDir string) error
```

Regions, top to bottom: the top bar, 44 dp high including the 1 dp `Border` line at its bottom (Task 24); the middle row, which is the chart and from PR 5 the side panel at its right; from PR 7 the bottom bar. Over all of it `Host.Layout`. Until Task 24 the top bar is an empty strip.

`desktop.json` holds the window's size and mode, not its position: Gio v0.10.3's `app.Config` has no position to read or set. Unknown keys survive as in `state.json`. It is written 400 ms after the last change on a goroutine, and in `Close`.

Flags of `tradecraft-desktop`: with none it opens the shell. `-home DIR` is `paths.Resolve`'s root and `-port N` is the first port the in-process server tries (3777 by default, 0 for any). Every flag 1a has (`-fixture`, `-type`, `-theme`, `-scale`, `-inverted`, `-volume`, `-rects`, `-symbol`, `-tf`, `-limit`, `-small-text-weight`, `-specimen` and the measurement flags) opens 1a's bare window as before, so `perf.sh` and 1a's tests are untouched; `-bare` alone does the same. A 1a flag together with `-home` or `-port` is an error.

- [ ] **Step 1: Write the failing tests:** `TestShellRegions` (1280×800 at 1×: the chart's rectangle is (0,44)-(1280,800); at 2× everything doubles), `TestIdleShellAsksForNoFrames` (after the first load is applied: five frames with no events, `Wakeup` is false or is the chart's countdown tick; with bars that are all closed it is false), `TestPrefsRoundTrip` (unknown keys and a missing file), `TestWindowSizeIsRemembered` (`SetWindow(1100×700, "windowed")`, `Close`, a new shell on the same folder: `WindowSize` returns it), `TestFlagsPickTheWindow` (no flags: shell; `-fixture x`: bare; `-fixture x -port 0`: an error).
- [ ] **Step 2: Run** `go test ./internal/desktop/shell/ ./internal/desktop/loader/ ./cmd/tradecraft-desktop/`. Expected: FAIL.
- [ ] **Step 3: Implement.** `kittest.Window` drives `Shell.Layout` in every shell test; `shell_test.go` has `newTestShell(t, stateJSON string) (*Shell, *kittest.Window, *fakeData)` where `fakeData` serves `testBars` for any symbol and records what was asked.
- [ ] **Step 4: Run** the same command. Expected: PASS.
- [ ] **Step 5: Commit** `git commit -m "Add the shell's frame around the chart, its flags and desktop.json"`

---

### Task 21: One writer, one window

**Files:**
- Create: `internal/desktop/single/single.go`, `internal/desktop/single/single_test.go`, `internal/server/listen.go` (`Listen`, `LocalURL`, `OpenBrowser`, moved from `cmd/tradecraft/main.go`), `cmd/tradecraft-desktop/run.go`, `cmd/tradecraft-desktop/running.go` (the "already running" window)
- Modify: `cmd/tradecraft/main.go` (uses `server.Listen` and the others), `cmd/tradecraft-desktop/main.go`, `internal/desktop/shell/shell.go` (`Raise`)

**Interfaces:**
- Consumes: `instance.Acquire`, `Held`, `Writer.Announce`, `Writer.Release`; `server.Config.State`, `Config.Raise`, `POST /api/raise`; `state.Open`.
- Produces:

```go
package single

var ErrRaised = errors.New("another TradeCraft window came forward")

// Start makes this process the writer of dataDir. When another process is, it asks that one to bring its
// window forward: ErrRaised when it did, the *instance.Held when it has no window or didn't answer.
func Start(dataDir string) (*instance.Writer, error)

// package shell
func (s *Shell) Raise() bool // called from the server's goroutine: asks the window to come forward

// package server
func Listen(host string, start, tries int) (net.Listener, int, error)
func LocalURL(host string, port int) string
func OpenBrowser(url string)
```

Start-up order in `run.go`: `paths.Resolve(-home, paths.OS())` and `Ensure`; `single.Start`; on `ErrRaised` exit with status 0; on `*instance.Held` show the "already running" window; otherwise `store.DataDir = home.DataDir`, `state.Open`, `server.New(server.Config{Host: "127.0.0.1", Web: web.Files, CustomDir: home.CustomDir, Root: home.Root, State: st, Raise: sh.Raise})` (which starts the alert checker, so alerts are evaluated by this process and no other), `server.Listen("127.0.0.1", port, 20)`, `Announce`, then the window. On the way out: the HTTP server's `Shutdown`, `Shell.Close`, `Store.Close`, `Release`.

`Raise` calls `w.Perform(system.ActionRaise)`. Gio implements that on macOS, Windows and X11; on Wayland it does nothing, which is left as it is.

The design doesn't say what a desktop launch does when a headless `tradecraft` server holds the folder. This plan shows a small window, 420×180 dp, with the text `TradeCraft is already running as a server on this data folder.`, the server's URL, and the buttons `Open in browser` and `Quit`. It never starts a second writer.

- [ ] **Step 1: Write the failing tests** (the holder is the test itself: it holds `instance.Acquire` on a temp folder and announces an `httptest.Server`): `TestStartTakesAFreeFolder`, `TestStartRaisesTheOther` (the holder answers `POST /api/raise` with 200: `ErrRaised`, and the holder saw one POST with the `x-qt` header), `TestStartWithAWindowlessHolder` (409: `*instance.Held` with the URL), `TestStartWithASilentHolder` (no record: `*instance.Held` with `Known` false, within 3 s), `TestRaiseAsksTheWindow` (`Shell.Raise` returns true and calls `Wake`; the next frame runs the raise hook once).
- [ ] **Step 2: Run** `go test ./internal/desktop/single/ ./internal/desktop/shell/ -run 'Start|Raise'`. Expected: FAIL.
- [ ] **Step 3: Implement.**
- [ ] **Step 4: Run** `go test ./internal/desktop/... ./internal/server/... ./cmd/...`. Expected: PASS.
- [ ] **Step 5: Try it by hand** with two temp-folder launches: `go run ./cmd/tradecraft-desktop -home /tmp/tc-a -port 0` twice. Expected: the second prints nothing and exits 0, and `curl -s -X POST -H 'x-qt: 1' <first's URL>/api/raise` answers `{"ok":true}`. Whether the window visibly comes forward is the owner's check in Task 52 (an agent can't see it).
- [ ] **Step 6: Commit** `git commit -m "Make the desktop app the data folder's writer and bring its window forward on a second launch"`

---

### Task 22: The state on screen: load it, show it, write it back

**Files:**
- Create: `internal/desktop/shell/view.go`, `internal/desktop/shell/load.go`, `internal/desktop/shell/view_test.go`, `internal/desktop/shell/load_test.go`

**Interfaces:**
- Consumes: `state.Store.View`, `Update`, `Subscribe`; `loader.Loader`; `chart.SetSeries`, `SetType`, `SetMode`, `Status`.
- Produces (package-private, used by every later shell task):

```go
// view is what the shell shows of the state, with the browser's defaults filled in.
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
func (s *Shell) change(fn func(st *state.State, p *state.Pane)) // Store.Update("desktop", …) on the pane on screen, making panes[0] when there is none
func (s *Shell) setSymbol(sym string)
func (s *Shell) setTf(tf string)
func (s *Shell) setType(t chart.Type)
func (s *Shell) setTheme(name string)
func cleanBars(bars []series.Candle) (kept []series.Candle, dropped int)
```

Defaults, from `web/js/app.js` `init` and `ChartPane`: symbol `BINANCE:BTCUSDT`, timeframe `1D`, type `candles`, indicators EMA 21 and RSI when the state has no `panes` at all, theme `dark`, volume on, 3000 bars, local time. The pane on screen is `panes[active]`, or `panes[0]` when `active` is missing or out of range. 1b shows one chart whatever `layout` says; the other panes and `layout` are left as they are. An unknown `type` shows candles and is not rewritten. `Bars` is clamped to 200 to `series.MaxBars`.

`change` never writes defaults the user didn't touch (absent stays absent): `setTf` on a state without panes writes `{"panes":[{"tf":"4h"}]}`. `setSymbol` also removes the symbol from the pane's `compare`, as the browser's does. When a load returns another id than was asked for (`r.symbol`, the resolved one), the shell writes that id.

Each frame the shell compares `viewOf` with what it last applied: symbol, timeframe, `Bars` or `UTC` changed starts a load; `Type` changed is `SetType`; `Log` is `SetMode`; `Theme` swaps both themes and keeps `SmallWeight`; `Volume` is `ShowVolume`. The comparison runs only when the store reported a change (a flag set by `Subscribe`, which also calls `Wake`), so changes made in the browser reach the window (exit step 7) and an idle frame costs nothing.

`load.go`: one load at a time through `loader.Loader`; the newest wins. Its goroutine fetches with `Data.Candles`, clones the bars, runs `cleanBars`, which drops bars whose open, high, low or close isn't a finite number (1a Ruling KK: one such bar leaves Heikin Ashi empty from there on), and builds the `chart.Data` with `Shift` 0 when `UTC` and `scale.Shift` otherwise.

What the chart area says, centred in `Muted` Body text (`.pane-msg`), from `Chart.Status()` and the load: while loading `Loading BTCUSDT…`; after an error `Couldn't load BINANCE:BTCUSDT on 4h.` and the error on a second line; `NoBars`: `No data for this symbol and timeframe.`; `NothingToShow`: `This chart type's box size is too small for these bars.` The first three are the browser's texts.

- [ ] **Step 1: Write the failing tests:** `TestViewDefaults` (an empty state), `TestViewOfTheBrowsersFile` (PR 1's `browser-full.json`: the active pane's symbol, timeframe, type, theme and four indicators), `TestViewWithABadActive` (`active` 9 with two panes: pane 0), `TestChangeWritesOnlyWhatChanged` (the `setTf` case above; `setSymbol("US:AAPL")` on a pane with `compare: ["US:AAPL","US:MSFT"]` leaves `["US:MSFT"]`), `TestChangeKeepsUnknownPaneKeys`, `TestStartLoadsTheStatesChart` (`fakeData` was asked for the state's symbol and timeframe with its `bars`; the chart has that type; the theme is the state's), `TestABrowserChangeReachesTheWindow` (`Store.Patch("http", {"panes":[{…"tf":"1h"}]})`: `Wake` was called; the next frame asks `fakeData` for 1h), `TestOurOwnChangeLoadsOnce`, `TestFailedLoadSaysWhy` (the fake fails: the message with the symbol, the timeframe and the error is drawn; the state still has the new symbol; a later `setSymbol` loads again; with zero bars: the no-data text), `TestCleanBars` (a NaN close and an infinite high are dropped, the rest is in order, `dropped` is 2), `TestResolvedSymbolIsWritten`.
- [ ] **Step 2: Run** `go test ./internal/desktop/shell/ -run 'View|Change|Load|Start|Browser|Clean|Resolved'`. Expected: FAIL.
- [ ] **Step 3: Implement.**
- [ ] **Step 4: Run** `go test -race ./internal/desktop/shell/`. Expected: PASS.
- [ ] **Step 5: Commit** `git commit -m "Show the saved state in the desktop window and write changes back through the store"`

---

### Task 23: Shortcuts go through the shell

**Files:**
- Create: `internal/desktop/shell/keys.go`, `internal/desktop/shell/keys_test.go`

This is 1a's "carry to 1b" (shortcuts fire in text fields; held keys repeat) and the rest of Ruling JJ.

**Interfaces:**
- Consumes: `kit.FocusSet.Typing`, `kit.Host.Any`, `kit.Shortcut`; `Chart.ToggleMode`, `SetInverted`, `ResetView` with `Chart.Shortcuts = false`.
- Produces:

```go
type command uint8
const (cmdLog command = iota; cmdPercent; cmdInvert; cmdResetView)

// bindings is every shortcut of the app: the one table tooltips and menus print from.
var bindings = []struct {
	Keys kit.Shortcut
	Cmd  command
}{
	{kit.Shortcut{Mods: key.ModAlt, Key: "L"}, cmdLog},
	{kit.Shortcut{Mods: key.ModAlt, Key: "P"}, cmdPercent},
	{kit.Shortcut{Mods: key.ModAlt, Key: "I"}, cmdInvert},
	{kit.Shortcut{Mods: key.ModAlt, Key: "R"}, cmdResetView},
}
func (s *Shell) readKeys(gtx layout.Context)   // first thing in Layout
func (s *Shell) onLetter(fn func(letter string)) // Task 26
func (s *Shell) onDigit(fn func(digit string))   // Task 27
```

`readKeys` reads no filter at all while `focus.Typing(gtx)` or `host.Any()` is true. Otherwise it reads the bindings' filters and one catch-all, `key.Filter{Name: "", Optional: key.ModShift}`, which Gio matches for every key no other filter takes. A catch-all press whose name is one letter `A` to `Z` goes to the letter handler, one digit to the digit handler, anything else is dropped. A press of a shortcut counts once until its key is released: by the key's own release, by the release of Alt (macOS sends the letter's release without the modifier when Alt went up first), or when the window loses the focus (`app.ConfigEvent` with `Focused` false, passed in by `run.go`). `cmdLog` writes the pane's `log` through `change`, as the browser's Log button does; percent and inverted are kept in the chart only until Task 48 gives them keys in the state.

- [ ] **Step 1: Write the failing tests:** `TestShortcutsReachTheChart` (⌥L: log and `log: true` in the state; ⌥L again: off; ⌥P; ⌥I; ⌥R after a pan: the first view), `TestNoShortcutWhileTyping` (a focused `kit.TextField`: ⌥L, ⌥R and the letter E change nothing and open nothing), `TestNoShortcutUnderADialogOrMenu`, `TestAHeldKeyCountsOnce` (three presses without a release: one toggle; release, press: the second), `TestAltReleasedFirst` (press ⌥L, release Alt, release L, press ⌥L: two toggles), `TestFocusLossEndsAHeldKey`, `TestLettersAndDigitsGoToTheirHandlers` (E: the letter handler got "E"; Shift+E: "E"; 4: the digit handler got "4"; F5, Left and Space: neither).
- [ ] **Step 2 to 4:** run `go test ./internal/desktop/shell/ -run 'Shortcut|Held|Alt|Focus|Letters'` (FAIL), implement, run (PASS).
- [ ] **Step 5: Commit** `git commit -m "Route shortcuts through the shell: to the active chart, once per press, and never while typing"`

---

### Task 24: The top bar

**Files:**
- Create: `internal/desktop/shell/topbar.go`, `internal/desktop/shell/tf.go`, `internal/desktop/shell/logo.go` (1a's `logo`, moved from `cmd/tradecraft-desktop`), `internal/desktop/shell/topbar_test.go`, `internal/desktop/shell/tf_test.go`

Suits a UI-focused implementer.

**Interfaces:**
- Consumes: `kit.Button` (Bar, Segment), `kit.TextField`, `kit.Tip`, `icons.Moon`; `view`, `setTf`, `setTheme`; `Data.Health`, `Data.OpenURL`.
- Produces:

```go
var quickTfs = []string{"1m", "5m", "15m", "1h", "4h", "1D", "1W"} // TF_QUICK
func normalizeTf(s string) (string, error) // shared with Task 27
func ticker(id string) string              // "BINANCE:BTCUSDT" → "BTCUSDT"; a spread as web/js/api.js's ticker
```

Left to right, with `app.css`'s sizes (`.topbar`: 44 high, padding 0 8, gap 2):

| Item | Look | Tooltip | Does |
|---|---|---|---|
| Logo | 22 dp mark, padding 0 8 0 2 | none | nothing |
| Symbol | Bar button, the ticker in SemiBold 14 sp | `BINANCE:BTCUSDT` and the hint `change symbol, or just start typing` | opens symbol search (Task 26) |
| Separator | 1×22 dp `Border`, margin 0 6 | | |
| Timeframes | Segment buttons for `quickTfs`; the chart's one is on | none | `setTf` |
| Custom timeframe | text field 46×28, centred, 4 dp left margin; placeholder `7m`, or the chart's timeframe when it isn't a quick one | `Any timeframe: 1s, 7m, 2h, 3D, 2W, 3M` | Enter: `normalizeTf`, then `setTf`, empties the field and gives up the focus; an error is an error toast with the parser's text |
| Separator | | | |
| Chart type | Task 25 | `Chart type` | |
| (spring) | | | |
| Help | Bar button `Help` | `What's new, how to update, and common questions` | `Data.OpenURL("https://github.com/srivathsanvenkateswaran/TradeCraft#readme")` |
| Theme | Bar icon button, `icons.Moon` | `Light / dark` | `setTheme` to the other one |
| Status | 9 dp dot, margin 0 6 0 8: `Up`, `#f7a600`, `Down`, or `Muted` before the first load | `All data sources responding`, or `Some sources are failing (a, b); fallbacks are in use.` | nothing |

The Indicators button joins in PR 6 and the Settings button in PR 7. The browser's Compare, layout, Sync, Replay, Alert, image and CSV buttons belong to later stages and are not shown; its Log button becomes the bottom bar's `log` toggle in PR 7.

`normalizeTf`: trims; `(\d+)d` and `(\d+)w` become `D` and `W` (the browser's rule); a number alone is minutes, written as hours when it is a whole number of hours and as days when a whole number of days (`240` is `4h`, `1440` is `1D`); `h` and `s` in either case; `m` is minutes and `M` months; then `series.ParseTf` decides.

The status dot is worked out from `Data.Health()` when a load ends, not on a timer: the browser asks every 60 s, which would be a frame a minute in an idle window.

A bar wider than the window scrolls sideways with a horizontal wheel or Shift and the wheel, without a scrollbar, as `.topbar` does (`overflow-x: auto`).

- [ ] **Step 1: Write the failing tests:** `TestNormalizeTf` (`4h`→`4h`, `4H`→`4h`, `1d`→`1D`, `2w`→`2W`, `240`→`4h`, `90`→`90m`, `1440`→`1D`, `5`→`5m`, `3M`→`3M`, `30s`→`30s`, ``, `x` and `0m`: errors), `TestTopBarShowsTheState` (BTCUSDT; 4h is the segment that is on; with 7m none is on and the field's placeholder is `7m`), `TestTimeframeButtons` (click `1h`: the state's `tf`, a load for 1h), `TestCustomTimeframe` (focus the field, type `2h`, Enter: `tf` is `2h`, the field is empty and not focused; `zz`: an error toast and no change), `TestThemeButton` (the state's `settings.theme` is `light`, the chart's background is white), `TestHelpOpensTheReadme`, `TestStatusDot` (all providers ok: `Up` and the first tooltip; one failing: amber and its name in the tooltip), `TestTooltipsOnTheBar` (hover Theme for 500 ms: `Light / dark`), `TestNarrowWindowKeepsTheChart` (600 px wide: the chart is 600 wide; Shift and the wheel bring Theme into view and it can be clicked).
- [ ] **Step 2 to 4:** run `go test ./internal/desktop/shell/ -run 'Tf|TopBar|Timeframe|Theme|Help|Status|Tooltips|Narrow'` (FAIL), implement, run (PASS).
- [ ] **Step 5: Commit** `git commit -m "Add the top bar: symbol, timeframes, theme, help and the data status"`

---

### Task 25: The chart-type menu

**Files:**
- Create: `internal/desktop/shell/charttype.go`, `internal/desktop/shell/charttype_test.go`

**Interfaces:**
- Consumes: `kit.Select` (Bar kind); `chart.Types`, `Type.Name`, `Type.ID`; `setType`.

The button shows the type's name and a chevron, as the browser's `select.tb` does. The menu lists the 15 names in `chart.Types` order with the current one as the picked row. Picking writes the pane's `type` and calls `SetType`, which resets the view as the browser does. No per-type icons in 1b: the browser has none, and TradingView's are its own artwork.

- [ ] **Step 1: Write the failing tests:** `TestChartTypeMenuListsAll15` (the names in order), `TestPickingAType` (for each of the 15: pick it; the button's label, the chart's `Type()` and the state's `type` id agree, and `Status()` is `Ready` on the test bars), `TestTypeFromTheBrowserIsShown` (a patch with `"type":"renko"`: the label is `Renko`).
- [ ] **Step 2 to 4:** run (FAIL), implement, run (PASS).
- [ ] **Step 5: Commit** `git commit -m "Add the chart-type menu with all 15 types"`

---

### Task 26: Symbol search

**Files:**
- Create: `internal/desktop/shell/search.go`, `internal/desktop/shell/search_test.go`

Suits a UI-focused implementer.

**Interfaces:**
- Consumes: `kit.Dialog`, `kit.TextField` (Big), `kit.List`; `Data.Search`; `onLetter` (Task 23); `setSymbol`.
- Produces:

```go
// openSearch opens the dialog. pick is what choosing a symbol does (nil: setSymbol).
func (s *Shell) openSearch(title, initial string, pick func(symbol string))
```

As `openSymbolSearch` in `web/js/app.js`: title `Symbol search`; a big field with the placeholder `BTC, AAPL, EURUSD, ^FTSE, VOD.L…`; under it the results, at most 30, each with the ticker in SemiBold, the name in `Muted`, and at the right `type · exchange` in Small `Muted`; when there are none and the field has text, one row `Open <TEXT IN CAPITALS>` with `press Enter` at the right; under the list the browser's hint in Small `Muted`: `Crypto: Binance (falls back to Coinbase and Kraken). US stocks and ETFs: Nasdaq. Forex: Kraken. Global indices, futures and non-US stocks use Yahoo symbols (YAHOO:^FTSE, YAHOO:GC=F) when Yahoo is reachable.`

The search runs 180 ms after the last change to the field (one timed frame), on a goroutine, and its result is shown only if the field still has that text. Down and Up move the highlighted row and stop at the ends; Enter picks it, or the typed text when there are no results; a click picks a row. Picking closes the dialog. Esc closes it (first leaving the field, then the dialog, as every dialog).

A letter typed in the window opens it with that letter in the field and searches at once. The field gets the keyboard one frame later, so until `field.Focused(gtx)` is true the shell's letter and digit handlers put what they get into the field with `Insert`.

To be pinned down in this task: what Gio reports for `^` (Shift and 6 on a U.S. layout). The browser opens the search for `^` too. If Gio names the key `6` with Shift, then Shift and a digit opens symbol search with `^`; say in the task report what was found.

- [ ] **Step 1: Write the failing tests:** `TestSearchOpensFromTheSymbolButton`, `TestSearchRunsAfterAPause` (type `eth`: `fakeData.Search` isn't called until 180 ms have passed, then once with `eth`), `TestStaleResultsAreDropped` (results for `et` arrive after the field says `eth`: not shown), `TestRows` (ticker, name, `crypto · Binance`), `TestKeysPick` (Down, Enter: the second result's symbol is the state's and the dialog is closed), `TestRawSymbol` (no results, `vod.l`, Enter: `setSymbol("vod.l")`, and the row reads `Open VOD.L`), `TestClickPicks`, `TestALetterOpensSearch` (press E: the dialog is open, the field says `E`, a search for `E` ran), `TestTypingFastKeepsEveryLetter` (press E, T, H with no frame between the first and the others beyond what `kittest` does, then `Type("USDT")`: the field says `ETHUSDT`, and no shortcut ran), `TestPickIsCalled` (with a `pick` function: it gets the symbol and the state's symbol is unchanged).
- [ ] **Step 2 to 4:** run `go test ./internal/desktop/shell/ -run 'Search|Rows|Keys|Raw|Click|Letter|Typing|Pick'` (FAIL), implement, run (PASS).
- [ ] **Step 5: Commit** `git commit -m "Add symbol search, opened by its button or by typing a letter"`

---

### Task 27: The change-interval box

**Files:**
- Create: `internal/desktop/shell/interval.go`, `internal/desktop/shell/interval_test.go`

**Interfaces:**
- Consumes: `kit.Popup` (modal, `Centered`), `kit.TextField`; `onDigit`; `normalizeTf`; `setTf`.
- Produces: `func tfWords(tf string) string` (`4h` is `4 hours`, `1D` is `1 day`, `30s` is `30 seconds`, `1M` is `1 month`).

TradingView opens a small box when a digit is typed and switches the interval on Enter (spec section 4, "Typing"). The spec records no measurements of it, so the layout here is proposed and goes to the owner in Task 52: a card 240 dp wide in the middle of the chart, `Panel` fill, radius 8, shadow; the title `Change interval` in Small `Muted`; a big centred text field with what was typed; under it, in Small, the interval in words in `Muted`, or `Not applicable` in `Down` when `normalizeTf` fails. Enter applies a valid interval and closes; Enter on an invalid one does nothing; Esc or a press outside closes without a change. The browser opens symbol search for digits; TradingView's behaviour wins (overview, departures).

- [ ] **Step 1: Write the failing tests:** `TestTfWords`, `TestADigitOpensTheBox` (press 4: the box is open with `4` and `4 minutes`), `TestTypeAndEnter` (press 4, `Type("h")`, Enter: the state's `tf` is `4h`, the box is closed, a load ran), `TestInvalidInterval` (`4x`: `Not applicable`, Enter changes nothing and the box stays), `TestEscCancels`, `TestDigitsTypedFastAreKept` (press 2, 4, 0 before the field has the keyboard: `240`, `4 hours`).
- [ ] **Step 2 to 4:** run (FAIL), implement, run (PASS).
- [ ] **Step 5: Commit** `git commit -m "Add the change-interval box, opened by typing a digit"`

---

### Task 28: The shell's golden images

**Files:**
- Create: `internal/desktop/shell/golden_test.go` (build tag `golden`), `internal/desktop/shell/golden_cases_test.go`, `internal/desktop/shell/testdata/golden/*.png`

**Interfaces:**
- Consumes: `goldentest`; `fixture.Load`; `newTestShell`.

The shell is rendered at 1280×800 dp with the fixture's last 3,000 bars as BINANCE:BTCUSDT 1h, the clock fixed as in the chart's goldens, and no network. Cases, each dark and light at 1× and 2× (20 files): `shell` (as it starts), `shell-search` (the dialog with five fake results, the second highlighted), `shell-types` (the chart-type menu open on Heikin Ashi), `shell-interval` (the box with `4h`), `shell-failed` (a load that failed). `TestGoldenFilesAreTheCommittedCases` is copied for this folder.

- [ ] **Step 1: Write** the cases and `TestGolden`.
- [ ] **Step 2: Push;** take the images from the `golden-diff` artifact.
- [ ] **Step 3: Look at each** next to the browser UI at the same size (`QT_DATA_DIR=<temp> go run ./cmd/tradecraft -port 3790`, a browser tool at 1280×800, same symbol and theme): the top bar's heights, gaps and text sizes, the dialog's place and size, the menu. Fix what is off.
- [ ] **Step 4: Commit the images**, then `git commit -m "Add golden images of the shell"`, and open the pull request into `desktop/stage-1b-2-kit`. The description lists exit steps 1, 2, 3, 8, 9 and the theme half of 6 as ready for the owner, and what an agent could not check (the window coming forward).
