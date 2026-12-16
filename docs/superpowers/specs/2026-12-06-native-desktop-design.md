# TradeCraft as a native desktop app

Status: draft, revised after design review, 2026-12-06.

Changed by `2026-12-07-parity-design.md`: the same interface also runs in the browser, and the goal is parity
with TradingView's website and desktop app. Where the two documents differ, that one counts.

## Why

TradeCraft's server is Go, but its UI is a web page running in the user's browser on top of
TradingView's Lightweight Charts library. `wc -l web/js/*.js web/lib/*.js` counts 9,852 lines:
5,347 in `web/js` (the UI itself) and 4,505 in `web/lib` (indicators, backtest, quant, series,
seasonals, look). The first four of those `web/lib` files already have Go ports in
`internal/ta`, `backtest`, `quant` and `series`. The vendored Lightweight Charts bundle is not
counted.

The owner wants TradeCraft as fast and as light as possible, and lighter than TradingView on
low-power machines. Listing TradeCraft in the ArtCraft launcher also needs a real desktop app:
the launcher installs per-OS packages (`.msi`, `.dmg`, AppImage, `.tar.gz`) from GitHub
releases, never a web page.

So TradeCraft becomes a native desktop app written in Go and drawn with Gio, with no browser and
no JavaScript in its UI.

### Stage 0 result: the Gio spike

The spike (draft PR #5, `docs/desktop-spike.md` on `spike/gio-chart`) drew a BTC chart with
volume, axes, crosshair, EMA, pan and zoom in a Gio window, and measured it against the browser
UI on an Apple M4 at Retina 2×:

| | Native (Gio) | Browser (Chrome + server) |
|---|---|---|
| Idle memory (footprint), 1W and 50k × 1h | 106 to 172 MB | 479 to 831 MB |
| Idle CPU over 10 s | 0 ms | 330 to 910 ms |
| Panning, share of one core | 21 to 27% | 43 to 47% |
| Building one frame's ops, p99 | under 1.5 ms (1.3 ms at 2,400 visible bars) | n/a |
| Binary | 12.8 MB stripped, 5.2 MB gzipped | 20.6 MB stripped server plus a browser |

Gio passed. The spike window is only a chart, so these are targets for the full app, not
promises: idle memory within 106 to 172 MB for one chart, and 0 ms idle CPU when no live data
is arriving.

## Goals

- One Go program that opens a native window on macOS, Windows and Linux, drawn with Gio.
- TradingView's look and feel, as the browser UI has today: same colours, layout, chart and
  indicator colours, light and dark themes. Only the TradeCraft name and logo are our own
  (`docs/BRAND.md`).
- Every feature the browser UI has today, reached in stages, using the Go packages already
  ported (`providers`, `ta`, `backtest`, `quant`, `alerts`, `imports`, `marketinfo`, `ptq`,
  `customjs`) in-process.
- A left drawing toolbar that matches TradingView's tools, grouping and behaviour. Every tool's
  tooltip shows the tool's name and shortcut, then a plain-words description for beginners.
- Lower memory and CPU than the browser UI for the same chart, with the spike's numbers as
  targets.
- Release packages that the ArtCraft launcher accepts (see Packaging).

## Non-goals

- Broker connections or live order placement (paper trading only, as today).
- Mobile apps, cloud sync, accounts.
- Changing data sources or the strategy and indicator formats.

## Anti-goals (would make this a failure even if it works)

- A new visual identity.
- Copying TradingView's icon files, sticker or icon sets, or other assets. Our icons are drawn
  in their visual language, not copied or traced.
- Losing data the browser app saved. Both UIs read the same data folder, and nothing either
  one writes destroys fields the other needs (see Drawing schema v2 and `internal/state`).

## Decided

The owner has decided these; they are not open:

- **Gio**, a native Go app with no browser or JavaScript in the UI.
- **TradingView's look**, with only the TradeCraft name and logo our own.
- **Do what TradingView does** for any open behaviour or UX question, unless that means copying
  their assets or sentence-length copy. The decisions below marked "as TradingView" follow from
  this rule.
- **Keep the browser UI.** `tradecraft serve` stays, so a phone or another computer on the
  network can open TradeCraft. The desktop process is the only writer of the data folder and
  hosts the HTTP server for the browser UI and for the CLI's `--connect` (see Who writes the
  data folder).
- **Undo instead of confirm().** Removing drawings happens at once, with no confirmation
  dialog, and `⌘Z` (Ctrl + Z) undoes it, as TradingView does. The undo stack arrives in stage 2.
- **Icon spec.** The toolbar spec's section 5 gives the visual-language rules plus a one-line
  depiction per icon, not a detailed description of each TradingView icon.
- **Our own icons**, never TradingView's files.
- **Staged pull requests**, one per stage or sub-stage.

## Approaches considered

| Approach | Trade-off | Decision |
|---|---|---|
| **Go + Gio** | Reuses all Go code in-process; GPU-drawn; one binary per OS; lowest memory in the spike. The chart and every panel are rebuilt in Go, and Gio's widget set is thin, so menus, tables, dialogs and tooltips are ours to build. | **Chosen**; the spike confirmed it for the chart |
| Go + miqt (Go bindings for Qt 6) | Native menus, widgets, accessibility and a mature text stack, with the Go packages still in-process. Costs: a much bigger download, LGPL packaging (Qt linked dynamically and shipped alongside), and a chart drawn with QPainter, mostly on the CPU. | **Fallback** if the Gio go/no-go after stage 1b fails |
| Rust + egui | ArtCraft's own stack and equally light, but the Go server would be rewritten in Rust or run as a second process. | Rejected |
| Keep the browser, move all calculation to Go | Small job, small gain: the browser's memory stays, and there is no desktop app. | Rejected |
| Go compiled to WebAssembly in the browser | Large downloads, garbage collection inside WASM, a costly bridge to the page, and the browser's memory stays. | Rejected |

## Shape of the program

```
cmd/tradecraft-desktop  the desktop app until the switch-over; then it becomes cmd/tradecraft
cmd/tradecraft          today's server + browser UI; at the switch-over it moves to cmd/tradecraft-server
cmd/tradecraft-cli      command line and MCP server (PR #4)
internal/desktop/
  app/                  window, layout, top bar, panels, keyboard shortcuts, undo stack
  chart/                chart engine: price and time scales, panes, renderers for all 15 chart
                        types, crosshair, legend, pan/zoom, replay
  drawing/              drawing tools: model, hit testing, handles, magnet, render, selection toolbar
  widget/               toolbar buttons, tooltips, flyouts, menus, dialogs, tables, text inputs, tabs
  theme/                TradingView light and dark colour tokens, the bundled font, sizes
  icons/                our own icons: SVG-path sources and the generated Go drawing code
  pinch/, macmenu/      small cgo hooks: trackpad pinch and the macOS menu bar
internal/state          the state.json model shared by both UIs, and its single writer
internal/paths          where the data folder is, for every binary
(existing packages)     providers, ta, backtest, quant, alerts, imports, marketinfo, ptq, customjs, server
```

### Desktop and headless binaries

Gio needs cgo and the OS's GUI libraries on macOS and Linux. A headless server built from the
same binary would need X11, Wayland, EGL and Vulkan libraries installed just to start, so the
desktop app and the headless server are separate binaries:

- `tradecraft` (desktop): opens the window, and in the same process runs the HTTP server for
  the browser UI and `--connect`. `tradecraft serve` runs that server without a window, on a
  machine that has the GUI libraries.
- `tradecraft-server` (headless): today's server, pure Go, built with `CGO_ENABLED=0` for
  servers, a Raspberry Pi or Docker. Same single-writer rule.

Until the switch-over (stage 6), `cmd/tradecraft` stays today's server and the start scripts
are unchanged. At the switch-over the default flips: `cmd/tradecraft` becomes the desktop app,
the server moves to `cmd/tradecraft-server`, and `start.sh`, `start.command` and `start.bat`
build and open the desktop app. `./start.sh serve` (and the same argument on the other two)
builds `tradecraft-server` and opens the browser, which is what the scripts do today.

## Data folder

### Where it is

`internal/paths` resolves one TradeCraft home folder, holding `data/` and `custom/` side by
side as a source checkout does today. The desktop app, `tradecraft serve`, `tradecraft-server`
and `tradecraft-cli` all use it, in this order:

1. `QT_DATA_DIR`, when set, names the data folder directly (as today).
2. The CLI's `--root` flag or `TRADECRAFT_ROOT` (as in PR #4).
3. **Portable:** a `portable.txt` file or a `data/` folder next to the executable makes the
   executable's folder the home. The Windows portable zip ships `portable.txt`, the same
   convention the ArtCraft launcher uses for itself.
4. **Source checkout:** when `server.ProjectRoot` finds a TradeCraft checkout from the working
   directory, its root is the home, so `./data` keeps working for `start.sh` and `go run`.
5. **Installed:** `os.UserConfigDir()/TradeCraft`, which is
   `~/Library/Application Support/TradeCraft` on macOS, `%AppData%\TradeCraft` on Windows and
   `$XDG_CONFIG_HOME/TradeCraft` (or `~/.config/TradeCraft`) on Linux. Inside the launcher's
   Flatpak sandbox the launcher sets `HOME`, so this lands in the app's sandboxed home.

### First run of an installed copy

When rule 5 applies and `data/state.json` does not exist yet, the app offers to import an
earlier TradeCraft folder. It looks for a checkout from the working directory first; if there
is none, the first-run screen has an "Import from an earlier TradeCraft folder…" button with a
folder picker. Importing copies every `data/*.json` file and `custom/*.js` into the new home,
leaves the source untouched, and writes `data/imported-from.txt` with the source path and date.
It never merges into a home that already has a `state.json`. Settings keeps the same import
command for later.

### Who writes the data folder

Today the browser PUTs its whole in-memory state to `/api/state` 400 ms after any change
(`web/js/app.js` `persist()`), the server merges it into `state.json` key by top-level key
(`internal/server/routes_state.go`), and the server's alert manager evaluates alerts every 15 s
(`routes_alerts.go`). A desktop app writing the same files directly would race the browser's
whole-state PUTs, and both processes would evaluate and fire every alert.

The rule:

- **One writer.** The process that holds `data/tradecraft.lock` is the only one that writes
  anything in the data folder and the only one that evaluates alerts. The lock is an OS file
  lock (`flock` on macOS and Linux, `LockFileEx` on Windows), held for the process's lifetime,
  so a crash releases it and there is no stale lock to clean up. The file records the holder's
  pid and URL.
- **The desktop app is that writer** whenever it runs. It runs the HTTP server in-process
  (127.0.0.1, port 3777 or the next free one, as today), so the browser UI and
  `tradecraft-cli --connect` talk to it. Browser edits arrive as HTTP patches to the desktop's
  in-memory state, which updates the desktop UI and writes the file.
- **Headless:** `tradecraft serve` and `tradecraft-server` take the same lock and play the same
  role when no desktop app runs.
- **A second process** finds the lock held. A second desktop launch asks the running one to
  raise its window and exits. `serve` and `tradecraft-server` print the running instance's URL
  and exit with an error. The headless CLI still reads files directly but sends writes to the
  URL in the lock file, as `--connect` does; if that fails it refuses the write and says why.
- **The browser sends only changed keys.** `persist()` keeps the JSON it last sent for each
  top-level key and PUTs only the keys that differ; for `drawings` it sends only the symbols
  that changed, and the server merges `drawings` per symbol. Two UIs editing different keys or
  different symbols no longer overwrite each other. Two UIs editing the same key is last write
  wins. The browser sees the desktop's changes when it reloads.

This patch to `persist()` and the per-symbol merge land in stage 1b, the first stage in which
the desktop app saves state.

### `internal/state`: the state model

`internal/state` gives `state.json` Go types for every key the browser writes today:

```go
type State struct {
	Layout           *string                    `json:"layout,omitempty"`
	Panes            []Pane                     `json:"panes,omitempty"`
	Active           *int                       `json:"active,omitempty"`
	Watchlists       map[string][]string        `json:"watchlists,omitempty"`
	ActiveWatchlist  *string                    `json:"activeWatchlist,omitempty"`
	WatchlistShowAll *bool                      `json:"watchlistShowAll,omitempty"`
	Drawings         map[string][]Drawing       `json:"drawings,omitempty"` // by symbol
	Settings         *Settings                  `json:"settings,omitempty"`
	Paper            json.RawMessage            `json:"paper,omitempty"`       // account or null
	ReplayPaper      json.RawMessage            `json:"replayPaper,omitempty"` // account or null
	Strategies       map[string]json.RawMessage `json:"strategies,omitempty"`
	Extra            map[string]json.RawMessage `json:"-"` // keys this version doesn't know
}

type Pane struct { // symbol, tf, type, indicators, compare, log, plus Extra
	Symbol, TF, Type *string
	Indicators       []Indicator // {uid, id, params, tf}, plus Extra
	Compare          []string
	Log              *bool
	Extra            map[string]json.RawMessage
}
```

Rules for every level (state, pane, indicator, settings, drawing, drawing style):

- **Unknown fields survive.** Each struct keeps the keys it doesn't know in an `Extra` map of
  `json.RawMessage` and writes them back unchanged, so a newer browser or desktop build never
  loses an older one's data, and the reverse.
- **Absent stays absent.** Fields are pointers (or nil maps and slices), so a key the file
  doesn't have is not written back as `false`, `0` or `""`.
- **Values the desktop doesn't use yet stay raw.** Indicator `params`, paper accounts,
  strategies and settings the desktop doesn't read yet (`intrabar`, `exitMatch`, `look`, `csv`)
  stay `json.RawMessage` until a stage needs them typed.
- `settings` types the keys the browser reads today: `theme`, `volume`, `bars`, `utc`,
  `stayInDrawMode`, `syncCrosshair`, `syncSymbol`, `syncReplay`.
- Stage 4 types its own keys (`internal/state/stage4.go`), each section with its `Extra`:
  - `settings.trading`: `buySell`, `oneClick`, `execSound`, `onlyRejections`, `positions`, `reverse`,
    `controls`, `project`, `pnl`, `pnlPositions`, `pnlBrackets`, `marks`, `markLabels`, `extended`,
    `align`, `inSnapshots` (Settings › Trading).
  - `settings.alerts`: `lines`, `lineColor`, `onlyActive`, `volume` (0 to 100), `hideToasts`.
  - `settings.events`: `economic`, `onlyFuture`, `breaks`, `breaksColor`, `news`, `newsNotify`,
    `earnings`, `dividends`, `splits`.
  - `settings.extendedHours`, `settings.adjust` and `settings.barStoreGB` (the bar store's cap, 2 when
    absent).
  - `watchlistFlags`: by colour id (`red`, `orange`, `green`, `blue`, `purple`, `cyan`, `pink`), a list
    of symbols. `screens`: the screener's saved screens by id, kept raw. Both are written with their
    members sorted.
  - `paper` stays raw; `state.PaperOf` reads it. Only the paper engine (origin `"paper"`) changes it:
    the store refuses a `Patch` from another origin that changes it, and an `Update` that does gets the
    stored account back while the rest of its change stays. An account sent back unchanged passes.

**Window and panel sizes** are not in `state.json`. The browser keeps its bottom and side panel
sizes in `localStorage` (`web/js/resize.js`). The desktop keeps its window size and position and
its panel sizes in its own `data/desktop.json`, so the two UIs never fight over them.

**Round-trip test.** A `state.json` written by the current browser UI, with every panel used,
loads and saves through `internal/state`, and the output is semantically equal to the input:
both decode to the same JSON value, with object key order, whitespace and indentation ignored
and numbers compared by value. Fixtures: that file; the same file with an unknown key added at
every level, including inside a drawing's `style`; an empty file; and `{}`.

### Drawing schema v2

The browser cannot keep the drawing format as it is. `saveDrawings` (`web/js/app.js:106-116`)
rewrites a symbol's drawings through a whitelist of `id, type, points, text, color, rr`, so any
field the desktop adds is stripped on the browser's next save. And a drawing whose type the
browser doesn't know is not drawn (`drawOne` falls through) but still reaches `hitTest`, whose
last branch treats any two-point drawing as a segment, so it can be selected, dragged and
deleted while invisible.

Schema v2 keeps every v1 field with its meaning and adds optional named fields. A drawing
without them reads as TradingView's default for that tool.

```json
{
  "id": "i1k9x2a0",
  "type": "trend",
  "points": [{ "time": 1717200000, "price": 67000.5 }, { "time": 1719792000, "price": 71000 }],
  "text": "breakout",
  "color": "#2962ff",
  "style": { "width": 2, "dash": "dashed", "fill": "rgba(41,98,255,0.2)",
             "textColor": "#131722", "fontSize": 14, "textAlign": "top" },
  "inputs": {},
  "locked": false,
  "hidden": false,
  "anchors": {},
  "visibleOn": { "minutes": true, "hours": true, "days": true }
}
```

| Field | Meaning |
|---|---|
| `id`, `type`, `text`, `rr` | As in v1. |
| `points` | As in v1: `{time (UTC seconds), price}` in click order. **For a v1 type, `points` keeps exactly the length and meaning the browser expects**, because the browser treats every point as a handle and draws from `points[0..2]`. |
| `color` | As in v1: the line colour (for `text`, the label's box colour, as the browser draws it). |
| `style` | The settings dialog's Style and Text tabs: `width` (1 to 4 px), `dash` (`solid`, `dashed`, `dotted`), `fill` (background with alpha), `textColor`, `fontSize`, `textAlign`, and per-tool keys such as Fib `levels: [{value, color, visible}]` and position `stopColor`, `targetColor`. |
| `inputs` | The Inputs tab: for positions, `accountSize`, `lotSize`, `risk`, `riskUnit`, `leverage`, `qtyPrecision`. |
| `locked`, `hidden` | Per-drawing lock and hide. |
| `anchors` | Named extra anchors for a v1 type that needs more than its v1 points. |
| `visibleOn` | The Visibility tab: which timeframe units show the drawing. |
| `target` | Long and short positions only, below. |

**Long and short positions.** `points[0]` is the entry and `points[1]` keeps its v1 meaning:
its price is the stop and its time is the box's right edge. v2 adds `target`, the target
price, so the target handle moves on its own. When `target` is absent it is
`entry + dir × |entry − stop| × (rr or 2)`, the browser's current formula. The desktop also keeps
`rr` equal to `|target − entry| / |entry − stop|`, so a browser without the stage 2 patch still
draws the right target.

**Measure.** Saved `measure` drawings are TradingView's **Date and price range** tool, whose
label has the same price change, percent and bar count, plus time span and volume. The type id
`measure` is kept for that tool, so existing drawings need no migration and the browser keeps
drawing them its own way. Price range and Date range get the new ids `pricerange` and
`daterange`. TradingView's transient Measure (the ruler button, `⇧`-click) is never saved.

**Text.** TradingView's Text tool keeps type `text`. A browser `text` drawing has a `color` and
no `style`; the desktop draws it as the browser does (white text on a box in `color`). New Text
drawings from the desktop use `style.textColor` and no box, as TradingView does.

**New types** in stage 2: `crossline`, `pricerange`, `daterange`, `note`. Later tools get
lowercase ids with no spaces (`infoline`, `pitchfork`). A type neither UI knows is kept in the
file and neither drawn nor hit-tested, in both UIs.

**Browser patch, stage 2.** A small change to `web/js` so the browser keeps the desktop's work:

1. `saveDrawings` copies every field of each drawing instead of the six-field whitelist.
2. `drawings.js`: `drawOne`, `hitTest` and `handleAt` skip drawings whose type is not in
   `TOOL_BY_ID` and drawings with `hidden: true`; `startDrag` does not move a drawing with
   `locked: true`.
3. Long and short: draw the target from `target` when present; a body drag moves `target` by
   the same price change as the entry; any edit rewrites `rr` from `target`.

## Rendering and text

- **Pin Gio.** `gioui.org v0.10.3` (and the `gioui.org/x` release that matches it), as in the
  spike. Gio is pre-1.0 and its event API has changed between minor versions, so upgrades come
  only in dedicated PRs that rerun the golden images and benchmarks.
- **One bundled font, system fonts off.** The browser UI's stack is `-apple-system,
  BlinkMacSystemFont, "Segoe UI", Roboto, Ubuntu, "Helvetica Neue", Arial`
  (`web/css/app.css`), which is SF Pro on a Mac and Segoe UI on Windows. The desktop bundles
  **Inter** (static Regular, Medium and SemiBold instances, SIL Open Font License 1.1), the
  closest open-licence match to SF Pro, and builds its text shaper with system fonts turned
  off. In the spike, macOS's variable SF Pro cost about 40 MB of Go heap (153 MB against 106 MB
  idle), and indexing system fonts added 0.7 to 1.35 s to a first launch. A bundled font also
  gives all three OSes the same text. The OFL text ships in every package and in `NOTICE`.
- **Check 1× text early.** Gio draws glyphs as paths with no hinting or subpixel antialiasing.
  They look right at Retina 2×; nobody has checked 1×. In stage 1a, on a low-end Windows laptop
  at 100% scaling, compare the price axis, legend and a dialog against Chrome showing the
  browser UI, side by side, and let the owner judge. If the text is too soft, try a heavier
  weight for small sizes and baselines snapped to whole pixels before stage 1b builds on it.
- **Draw only what's visible.** Only visible bars are drawn, rectangles snapped to device
  pixels with `PxPerDp`, axis labels cached, and no frames at all when idle.
- **Cacheable chart body, separate crosshair layer.** Gio redraws the whole window every frame.
  Each chart records its body (grid, series, volume, indicators, axes, drawings not being
  edited) into its own ops with `op.Record` and replays that macro until its data, view, size,
  theme or drawings change. The crosshair, its axis tags, the legend's hovered values and the
  drawing being edited are a separate layer built every frame. Without this, hovering one chart
  in a 16-chart layout rebuilds all 16 (8 to 16 ms on the spike's M4).
- **Panning memory budget.** Gio rasterises each path into stencil textures as big as the
  path's bounds, so footprint rose by about 130 MB while panning in the spike (153 to 288 MB at
  1W with SF Pro; 228 to 242 MB with Go fonts). Budget: at most 250 MB while panning 50k × 1h
  bars with about 1,280 visible, and 300 MB fully zoomed out (about 2,400 visible), on the
  spike's reference Mac. Whether candles are drawn as one path per colour or as one pixel-aligned
  rectangle per candle (25 to 45 MB less memory, about 0.4 ms more per frame) stays open: stage
  1a measures both and keeps whichever meets the budget with less CPU. Stage 1a also measures
  whether the textures are released after panning stops, which the spike did not check.
- **Dashes.** Gio has no dash or line-cap API. A small helper splits strokes into segments for
  the crosshair, price lines, the dashed and dotted drawing styles and the Fib diagonal. Shapes
  in one path never overlap, because Gio doesn't document its fill rule.

## Input

| Input | Action |
|---|---|
| Drag on the chart | Pan |
| Vertical wheel or two-finger vertical scroll | Zoom the time axis around the plot's right edge |
| The same with `⌘` on a Mac, Ctrl on Linux | Zoom the time axis around the pointer |
| Horizontal wheel or two-finger horizontal scroll | Pan in time |
| Trackpad pinch | Zoom around the plot's right edge |
| Drag on the price or time axis | Stretch that scale; double-click resets it |
| `⌥R` (Alt + R) | Reset the chart view |

Gio hides whether a scroll came from a wheel or a trackpad and passes no gesture phase or
momentum, so vertical scroll always zooms and horizontal scroll always pans, the same mapping
TradingView uses for the wheel. When one direction is under about a third of the other, only the
larger one counts. On Windows and X11 that does nothing, because Gio passes on each direction as an
event of its own there. Until 2026-12-08 this design had the zoom anchored at the pointer; measured on
tradingview.com it is the right edge, and the pointer only with `⌘`
(`tradingview-ui-measurements.md`, section 27).

Pinch, per OS:

- **macOS:** Gio has no pinch event. The spike's `internal/desktop/pinch` (about 50 lines of
  cgo) installs an `NSEvent` local monitor for magnify events. Stage 1a tests it with a physical
  trackpad; the spike could only test it through synthetic events.
- **Windows:** precision touchpads send pinch to applications that don't use DirectManipulation
  as Ctrl + wheel, which Gio delivers as a scroll with the Ctrl modifier. Ctrl + vertical scroll
  zooms around the right edge as without Ctrl, with no hook. It can't be told from the Ctrl key
  with a wheel, so Windows has no zoom around the pointer. Stage 1a checks this on hardware.
- **Linux:** Gio exposes neither Wayland's pointer-gestures protocol nor X11's XInput 2.4
  gestures. Pinch is left out on Linux; scrolling zooms as above.

## Live data

The desktop chart asks `providers` directly on background goroutines and redraws when data
arrives, one frame per update. It follows the browser's live-update rules
(`web/js/chart.js`, `startLive`):

- **Binance spot:** a kline WebSocket (`<symbol>@kline_<interval>`) on
  `stream.binance.com:9443`, falling back to `data-stream.binance.vision`, for every timeframe
  Binance streams, 1s included.
- **Binance futures:** a kline WebSocket on `fstream.binance.com`, every streamed timeframe
  except 1s.
- **Everything else, and Binance when no socket opens:** poll the last 5 candles every 3 s for
  BINANCE, COINBASE, KRAKEN, BYBIT and BLOFIN symbols, every 10 s for the rest.
- A socket that closes after opening reconnects after 3 s.

The WebSocket client is `github.com/coder/websocket`, already in `go.mod` (v1.8.12) and used by
`internal/providers/deriv.go`. "0 ms idle CPU" applies when no live data is arriving; a live
chart spends one frame per update.

## UI building blocks

- **Icons:** our own SVG path sources (strokes, lines, arcs, circles only) in
  `internal/desktop/icons/src`, turned into Go functions that emit `clip.Path` strokes by a
  `go generate` tool. Gio has no SVG renderer, and IconVG is fill-only, so 1 px monoline icons
  would have to be converted to outlines. Generated paths stay crisp at 1× through pixel
  snapping.
- **Tooltips, flyouts, menus, dialogs:** our own, in `internal/desktop/widget`, layered with
  `op.Defer` and shown after a hover timer. gio-x's `component` package has tooltips and menus,
  but in Material styling, not TradingView's.
- **Tooltips on flyout rows.** TradingView's flyout rows have no tooltip. Because every tool
  must carry a plain-words description, each flyout row shows the same tooltip as a toolbar
  button (name, shortcut, plain-words description) to the right of the flyout after the hover
  delay. This is the one deliberate addition to TradingView's toolbar.
- **Unbuilt tools are not shown.** TradingView shows no tool that doesn't work. Flyouts keep
  TradingView's sections and order from stage 2, and a row appears once its tool is built.
- **Tools that need TradingView's services** are left out: Post, Idea, AI range, and the Stickers
  and Icons tabs of the Icons picker (TradingView's own artwork). Image stays, as a picture
  picked from the user's computer, and the Emojis tab stays, drawn from an open-licence emoji
  font (spec section 7, questions 1 and 2).
- **File dialogs:** `gioui.org/x/explorer`, for CSV import and export and the first-run import.
- **macOS menu bar:** the standard set a Mac app has (TradingView Desktop's own menus have not
  been checked item by item; stage 1b compares them): the app menu (About TradeCraft, Settings…, Hide, Quit), Edit (Undo, Redo, Cut, Copy, Paste, Select
  All, routed to the focused text field or the chart), View (Enter Full Screen), Window
  (Minimize, Zoom) and Help (TradeCraft's README). Gio's menu bar only has Hide and Quit, so
  `internal/desktop/macmenu` adds the rest through a small cgo `NSMenu` hook. Windows and Linux
  have no OS menu bar; commands live in the app's own top bar and menus, as in the browser UI.
- **Notifications:** as TradingView, an alert shows an in-app toast and an OS notification with
  the system sound. macOS and Linux use `gioui.org/x/notify` (a signed app bundle on macOS,
  `org.freedesktop.Notifications` on Linux). Windows uses a toast through a small WinRT call,
  which needs the AppUserModelID that the MSI's Start-menu shortcut sets (the launcher's own MSI
  does the same).
- **Shortcuts** are printed per platform, as TradingView does: macOS glyphs (`⌥T`) on a Mac and
  `Alt + T` on Windows and Linux. The spec's section 3 has the full modifier table. No chart or
  tool shortcut fires while a text field has focus.
- **Custom indicators** stay user JavaScript files run by `internal/customjs` (goja). This is
  the one place JavaScript remains, because it is the users' indicator format.
- **Licence note:** the desktop app doesn't use Lightweight Charts, so it doesn't need that
  library's attribution logo. The browser UI keeps it.

## Stages

Each stage is its own branch and pull request, and ends with something usable.

### 0. Spike (done, draft PR #5)

Result above. Gio is the toolkit.

### 1a. Chart engine

One chart in a bare window: all 15 chart types (candles, hollow candles, bars, Heikin Ashi,
line, line with markers, step line, area, baseline, columns, Renko, line break, range bars,
Kagi, point & figure), price and time axes, auto, log, percent, indexed-to-100 and inverted
scales, crosshair with axis tags, the legend (spec section 4), the last-price label with its
bar-close countdown (spec gap 23), axis drag and double-click reset, pan and zoom, `⌥R`, and
volume. Light and dark themes. The bundled font and the cached-body ops from the first commit.

Exit:

- Each of the 15 chart types matches a reviewed golden image of a fixed fixture (a checked-in
  50k × 1h BTCUSDT file, so no network) in both themes.
- On the spike's reference Mac, with the 50k × 1h fixture and about 1,280 visible bars: op
  building p99 at most 1.5 ms for candles (the spike's number) and at most 3.0 ms for every
  other type; frame p99 at most 8 ms; 60 fps while panning; idle footprint at most 150 MB and
  idle CPU 0 ms over 10 s; panning within the memory budget above.
- The 1× text check on low-end Windows is done and the owner has accepted the result.
- Pinch tested on a physical Mac trackpad, and Ctrl + wheel pinch on a Windows precision
  touchpad.

### 1b. Widget kit and shell

The widgets (buttons, tooltips, flyouts, menus, dialogs, tables, text inputs, tabs) and the
shell around one chart: top bar with symbol search and timeframes, chart-type menu, watchlist
panel, indicators on the chart and in their own panes with the settings dialog and the legend's
hover buttons, the bottom bar (range tabs, Go to, clock), typing a letter to open symbol search
and digits to change the interval, the lock file and single-writer server, `internal/state`, and
the browser's changed-keys `persist()` patch.

Exit: the round-trip test passes, and this workflow checklist passes by hand on macOS and
Windows:

1. Launch with a `state.json` the browser UI wrote: the same symbol, timeframe, chart type,
   indicators, watchlists and theme appear.
2. Type `E`, pick ETHUSDT in symbol search; type `4h` and Enter to change the timeframe.
3. Switch through all 15 chart types from the menu.
4. Add EMA and RSI, change EMA's length in its settings dialog, remove RSI from the legend.
5. Add a symbol to the watchlist, switch watchlists, open a symbol from the list.
6. Toggle log scale and auto scale; switch light and dark themes.
7. Open `http://localhost:3777` in a browser while the desktop app runs: the browser shows the
   same state. Add a watchlist symbol in the browser: the desktop shows it.
8. Start a second desktop copy: the first window comes forward and the second exits.
9. Type in a dialog's text field: no shortcut fires. Esc closes the dialog.
10. Quit and relaunch: everything from steps 2 to 7 is still there, and the browser UI still
    loads the file.

### Go/no-go on Gio

After 1b, Gio continues if 1a's numbers held, the 1× text was accepted, and the widget kit cost
no more effort than the chart engine did. Otherwise a miqt spike rebuilds steps 1 to 6 of the
checklist before more Gio work.

### 2. Drawing toolbar

Built from the toolbar spec (`docs/superpowers/specs/tradingview-drawing-tools.md`): its P0 and
P1 items (gaps 1 to 19) for the tool list below, plus the column, flyouts with TradingView's
sections and order, tooltips with the plain-words description, magnet (weak and strong), Shift
constraints, Keep drawing, Lock, Hide and Remove with their menus, cursor modes Cross, Dot,
Arrow and Eraser, the selected-drawing toolbar, the settings dialog, the right-click menus on
drawings and the chart (gap 13), the time-axis menu, the price-scale menu and the `%`, `log`,
`auto` toggles (gap 23), the crosshair's `+` button, the hover navigation buttons, the
press-and-hold values tooltip, axis feedback for the selected drawing (gap 8), axis labels for
horizontal and vertical lines (gap 9), the undo stack, schema v2 and the browser patch.

Tools in stage 2: Trendline, Ray, Extended line, Horizontal line, Horizontal ray, Vertical
line, Crossline, Parallel channel, Fib retracement, Long position, Short position, Price range,
Date range, Date and price range, Rectangle, Text, Note, plus the transient Measure and Zoom in
and Zoom out.

Exit: every tool passes all eight checks in this table: **place** (with the clicks shown),
**select**, **move** (drag the body), **handles** (each one listed), **style** (each listed
control in the selected-drawing toolbar works), **save** (written in schema v2), **reload**
(semantically equal after restart), **opens in browser** (the browser shows it as listed, or
skips it and keeps it in the file).

| Tool | Type id | Clicks | Handles | Style controls | Opens in browser |
|---|---|---|---|---|---|
| Trendline | `trend` | 2 | 2 ends | line colour, text colour, width, style | drawn |
| Ray | `ray` | 2 | 2 | as Trendline | drawn |
| Extended line | `extended` | 2 | 2 | as Trendline | drawn |
| Horizontal line | `hline` | 1 | 1, at 90% of the pane's width | as Trendline | drawn |
| Horizontal ray | `hray` | 1 | 1 | as Trendline | drawn |
| Vertical line | `vline` | 1 | 1, at 90% of the pane's height | as Trendline | drawn |
| Crossline | `crossline` | 1 | 1 | line colour, width, style (no text) | skipped, kept |
| Parallel channel | `channel` | 3 | 4 corners, 2 mid-edge | line, background, text colour, width | drawn |
| Fib retracement | `fib` | 2 | 2 | levels' colours, width | drawn with the browser's levels |
| Long position | `long` | 1 | target, entry, stop, width | text, stop-zone, target-zone colour | drawn, target from `target` |
| Short position | `short` | 1 | as Long | as Long | as Long |
| Price range | `pricerange` | 2 | 2 corners | line, background, text colour, width | skipped, kept |
| Date range | `daterange` | 2 | 2 corners | as Price range | skipped, kept |
| Date and price range | `measure` | 2 | 2 corners | as Price range | drawn as the browser's measure |
| Rectangle | `rect` | 2 | 4 corners, 4 mid-edge | line, background, text colour, width, style | drawn |
| Text | `text` | 1 | none drawn | text colour, font size | drawn |
| Note | `note` | 2 | point, label | line, background, text colour | skipped, kept |

Measure, Zoom in and Zoom out are not saved; their check is place and dismiss. The handles and style
controls of the two lines, Crossline, Rectangle and Text were corrected on 2026-12-08 from
`tradingview-ui-measurements.md`, sections 24 and 25.

Before stage 2 starts, the unverified behaviours in spec section 7, question 6 that these tools
use (Esc disarming a tool, the undo keys, Cmd/Ctrl as a temporary magnet, the weak magnet's
threshold, a downward Measure's colour, axis drag and double-click) are checked by hand on
TradingView, and the default Long and Short position box is measured at three or more zoom
levels (spec section 7, question 5).

### 3. Layouts

Multi-chart layouts (up to 16), symbol and crosshair sync, compare, bar replay.

### 4. Panels

Alerts panel with notifications (alert evaluation itself runs from 1b, in the writer process),
strategy tester with quant checks, screener, heatmap, seasonals, financials, news, calendars,
paper trading, PTQ connector, CSV imports, indicator editor.

### 5. Packaging and release

The release workflow in Packaging below, then the request to the ArtCraft maintainers.

### 6. Switch-over

The desktop app becomes `cmd/tradecraft` and the default in the start scripts;
`tradecraft-server` takes over the headless role (see Desktop and headless binaries). The
browser UI stays.

### 7. Drawing breadth

The remaining TradingView tools, one PR per group. A tool is built only after its row in the
spec, if marked "I" (inferred), has been checked by hand on TradingView.

1. Trend: Info line, Trend angle, Regression trend, Flat top/bottom, Disjoint channel,
   Pitchfork, Schiff pitchfork, Modified Schiff pitchfork, Inside pitchfork.
2. Fib and Gann: Trend-based fib extension, Fib channel, Fib time zone, Fib speed resistance
   fan, Trend-based fib time, Fib circles, Fib spiral, Fib speed resistance arcs, Fib wedge,
   Pitchfan, Gann box, Gann square fixed, Gann square, Gann fan.
3. Patterns: XABCD, Cypher, Head and shoulders, ABCD, Triangle pattern, Three drives, the five
   Elliott waves, Cyclic lines, Time cycles, Sine line.
4. Forecasting and volume: Position forecast, Bars pattern, Ghost feed, Sector, Anchored VWAP,
   Fixed range volume profile, Anchored volume profile.
5. Shapes: Brush, Highlighter, Arrow marker, Arrow, Arrow mark up, Arrow mark down, Rotated
   rectangle, Path, Circle, Ellipse, Polyline, Triangle, Arc, Curve, Double curve.
6. Annotations: Price note, Pin, Table, Callout, Comment, Price label, Signpost, Flag mark,
   Image.
7. Icons picker (Emojis tab) and the Demonstration and Magic cursors.
8. Toolbar extras: favourites bar, object tree, visibility per timeframe, visual order, clone
   by modifier-drag, copy and paste of drawings.

## Packaging

The ArtCraft launcher's rules (`storytold/craft-launcher`: `docs/install-sources.md`,
`docs/hosted-catalog.md`, `docs/releasing.md`, `crates/core/src/platform.rs`):

- **Asset names** are `tradecraft-<version>-<os>-<arch>[-portable].<ext>`, with the launcher's
  platform tokens:

  | Platform | Assets |
  |---|---|
  | Windows | `tradecraft-<ver>-windows-x64.msi`, `…-windows-x64-portable.zip`, `…-windows-arm64.msi`, `…-windows-arm64-portable.zip` |
  | macOS | `tradecraft-<ver>-macos-universal.dmg` |
  | Linux | `tradecraft-<ver>-linux-x86_64.{AppImage,tar.gz,deb,rpm}`, the same for `linux-aarch64` |
  | Headless and CLI | `tradecraft-server-<ver>-<os>-<arch>.{tar.gz,zip}`, `tradecraft-cli-<ver>-…` |
  | Every release | `SHA256SUMS.txt` |

  The launcher installs `.msi` then `-portable.zip` on Windows, `.dmg` on macOS, and AppImage
  then `.tar.gz` on Linux; `.deb` and `.rpm` are manual downloads. Its asset parser does not
  take `<app>-server-` or `<app>-cli-` files as the app (its tests check `figcraft-server` and
  `photocraft-cli`), so the headless and CLI assets can sit in the same release.
- **Ids.** Binary, package and asset stem `tradecraft`; display name TradeCraft. As a community
  app TradeCraft brings its own macOS bundle id, Flatpak id and desktop-file id, and its own MSI
  publisher name, which the launcher matches against the uninstall entry.
- **Community apps** are added only after maintainer review and a launcher release; the signed
  hosted catalog cannot add one.
- **macOS needs a Developer ID.** The launcher installs a `.dmg` only when the catalog's
  `mac_team` names the Apple Developer team that signed it; with no team it only opens a copy
  that is already there. So the `.app` is signed with a Developer ID, hardened runtime,
  notarised with `notarytool` and stapled.
- **Runners.** macOS and Linux need cgo, so they build on native runners: one macOS runner
  builds arm64 and x86_64 and joins them into a universal binary with `lipo`; Linux builds on
  x86_64 and arm64 runners with Gio's X11, Wayland, EGL and Vulkan headers. Windows builds
  without cgo, as the spike showed, and the MSI is made with WiX on a Windows runner.
- **Windows MSI** is per-user (no UAC prompt), like the launcher's own, and its Start-menu
  shortcut sets the AppUserModelID that toast notifications need. The portable zip ships
  `portable.txt`, so its data stays next to the exe.
- **Linux tarball** holds `bin/tradecraft` and `share/` (icon, `.desktop` file), the layout the
  launcher unpacks when it runs inside Flatpak.
- **Checksums.** The launcher verifies every download against `SHA256SUMS.txt` before running
  or installing it.
- Releases are tagged `vX.Y.Z` and built by GitHub Actions.

## Testing

- **Unit tests** for scales, tick generation, hit testing, drawing geometry, the dash helper,
  data-folder resolution, the lock, and the `internal/state` round trip.
- **Golden images** render each chart type, theme and drawing tool headlessly with
  `gioui.org/gpu/headless` on one fixed platform: the Linux CI runner with Mesa's software
  renderer, at scales 1.0 and 2.0. A result matches when no more than 0.1% of pixels differ by
  more than 2/255 in any channel. Golden updates go in a PR that shows the old and new images.
- **Input tests** drive the chart through Gio's `input.Router`, as the spike's
  `input_test.go` does.
- **Performance in CI** is gated on op-build time, which needs no GPU: a benchmark builds the
  ops for the 50k × 1h fixture with about 1,280 visible candles, and CI fails when p99 exceeds
  3.0 ms on the Linux runner (twice the spike's 1.5 ms on the M4, for slower CI hardware).
  Memory, frame time and idle CPU are measured on the reference Mac for each release, against
  the stage 1a numbers.

## Decisions to confirm

TradingView has no equivalent for these, so the owner decides:

1. **Data folder.** The resolution order above, with `os.UserConfigDir()/TradeCraft` for
   installed copies, and the first-run import that copies (never moves) an earlier folder.
2. **Bundled font.** Inter under the OFL, in place of the system font stack.
3. **Binaries.** A separate `tradecraft-server` for headless use, and the switch-over flipping
   `cmd/tradecraft` to the desktop app and the start scripts with it.
4. **Packaging ids.** The macOS bundle id (for example
   `io.github.srivathsanvenkateswaran.tradecraft`), the MSI publisher name, and whether to ship
   Windows arm64 and Linux aarch64 from the first release.
5. **Apple Developer account.** The launcher installs a macOS app only when it is signed with a
   Developer ID and notarised, which needs a paid Apple Developer membership. Without it, macOS
   users install TradeCraft by hand.
6. **Indicator editor.** A code editor inside the app (a substantial widget to build in Gio), or
   "open in your editor" with live reload when the file is saved. TradingView has an in-app
   editor, but it edits Pine Script, not JavaScript files on disk.
7. **Test hardware.** A low-end Windows laptop at 100% scaling for stage 1a's text check, and
   a Windows precision touchpad for the pinch check.
8. **Performance numbers.** The stage 1a bounds, the panning memory budget and the 3.0 ms CI
   ceiling.

## Left to the builder

Widget internals, the order of work inside a stage, the icon drawings (within the spec's visual
language), test fixtures, and the CI layout.
