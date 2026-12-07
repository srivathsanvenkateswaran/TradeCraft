# Stage 1b, PR 6: Indicators and Panes Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Show indicators on the chart and in their own panes, as the state lists them: add one from the Indicators dialog, change it in its settings dialog, hide or remove it from the legend.

**Architecture:** `internal/desktop/indicators` (no Gio) decides the order, computes each indicator with `internal/ta`, and says which pane it goes in, following `renderIndicators` and `computeIndicator` in `web/js/chart.js`. The chart package learns to draw what it gets: studies with line, histogram and dot series on the price pane, and stacked panes below it, each with its own price scale, all inside the cached body. The shell computes on a goroutine and hands the chart finished studies.

**Tech Stack:** Go 1.27.1, `gioui.org v0.10.3`, `internal/ta` (89 built-in indicators and the custom ones `internal/customjs` registers), the kit.

**Spec:** design "Stages / 1b" (indicators, settings dialog, legend hover buttons; exit step 4), "Rendering and text" (cacheable body, performance), "UI building blocks" (custom indicators); TradingView spec section 4 ("Legend") and section 2 (the colour popup); `web/js/chart.js` (`renderIndicators`, `computeIndicator`, `mapToChart`, `lineData`, `histData`, `indicatorParamsLabel`, `updateLegend`, `addIndicator`, `removeIndicator`), `web/js/app.js` (`openIndicatorPicker`, `openIndicatorSettings`, `pickAnchor`), `web/js/volume-profile.js`, `web/css/app.css` (`.legend`). Overview: `2026-12-07-stage-1b-overview.md`.

## Global Constraints

The overview's Global Constraints apply. For this PR in particular:

- Branch `desktop/stage-1b-6-indicators`, cut from `desktop/stage-1b-5-watchlist`. It needs PR 3 and Task 31's `onBars`. Task 36 touches only its own package and can be built any time after PR 1.
- No indicator is computed on the UI thread (1a's deferred note on the EMA). The UI thread only hands finished values to the chart.
- 1a's op-build bounds hold for the chart with studies: Task 38 extends `TestOpBuildBudget`.
- Code ported from Lightweight Charts v5.2.1 names its source files in a header comment, as 1a's does.
- The chart's 64 golden images of 1a must not change.
- Tasks 39, 41 and 42 suit a UI-focused implementer.

## Review Focus

- **An indicator the desktop doesn't know** (a custom indicator whose file is gone, or one a newer build added). Expected: it is not drawn and has no legend row, as in the browser, and it stays in `state.json` through every save. Test: Task 40 `TestAnUnknownIndicatorIsKept`.

---

### Task 36: The indicator engine

**Files:**
- Create: `internal/desktop/indicators/spec.go`, `internal/desktop/indicators/run.go`, `internal/desktop/indicators/mtf.go`, `internal/desktop/indicators/label.go`, and a `_test.go` for each

**Interfaces:**
- Consumes: `state.Indicator`; `ta.Get`, `ta.Compute`, `ta.Def`, `ta.Result`; `series.ParseTf`.
- Produces:

```go
package indicators

type Spec struct {
	UID, ID string
	Params  map[string]any    // numbers as float64, the rest as strings
	TF      string            // "" is the chart's
	Hidden  bool
	Colors  map[string]string // output key to #rrggbb
}
func SpecsOf(inds []state.Indicator) []Spec // an indicator without uid or id is left out

type Line struct {
	Key, Label string
	Kind       string // "line" or "histogram"
	Color      string // the spec's colour for the key, else the output's
	Width      int
	Dots       bool
	Values     []float64 // one per bar, and Extend more
}

type Result struct {
	Spec          Spec
	Known         bool   // ta has the indicator
	Name          string // "EMA 21", "SMA 5 on RSI 14 14", "RSI 14 14 (1D)"
	Pane          int    // 0 is the price pane; -1 when it draws nothing
	Lines         []Line
	Colors        []string // histogram colours by bar
	Breaks        []bool
	Extend        int
	Levels        []float64
	NoAutoscale   bool
	VolumeFormat  bool
	Markers       []ta.Marker
	BarColors     []string
	Profile       *ta.VolumeProfileSettings
	Session       *ta.SessionProfileSettings
	Range         *ta.RangeProfileSettings
	Err           string
	Pending       bool // waiting for another timeframe's bars
}

// MTF gives the bars of another timeframe: ready false while they are loading.
type MTF func(tf string) (bars []series.Candle, err error, ready bool)

func Run(specs []Spec, bars []series.Candle, chartTf string, mtf MTF) []Result // one per spec, in the specs' order
func ShortName(d ta.Def) string
func ParamsLabel(sp Spec, all []Spec, chartTf string) string
func MapToChart(res *ta.Result, hb []series.Candle, htf string, cb []series.Candle, ctf string) *ta.Result
```

`bars` are the bars the chart type shows (`chart.DisplayBars`), as in the browser, which computes on `this.shown`.

Rules, each from the JS named:

- **Order** (`renderIndicators`): an indicator whose `source` is `ind:<uid>:<key>` is computed after the one it names. Depth is counted with a guard against cycles.
- **Compute** (`computeIndicator`): with a `TF` other than the chart's: an error `Pick a timeframe at or above the chart's (<tf>)` when it is shorter; `Pending` when `mtf` isn't ready; its error when it failed; else compute on those bars (an `ind:` source becomes `close`) and map with `MapToChart`. With an `ind:` source: the parent's values become the open, high, low and close of each bar and the source becomes `close`; a missing parent is the error `Its source indicator is missing`. Otherwise `ta.Compute(id, bars, params)`.
- **Pane**: the parent's pane when built on another indicator; else 0 for an overlay; else the next pane number, counted over the indicators that are known, not hidden and have at least one output with values. A hidden indicator is computed, because others may be built on it, and gets `Pane` -1.
- **Markers and bar colours** only without a `TF`. **Levels** only when not built on a parent.
- `MapToChart` is `mapToChart`: a chart bar sees a higher-timeframe bar once that bar has ended, except inside the newest one.
- `ShortName`: the text in the name's last brackets up to ` / ` (`Exponential Moving Average (EMA)` is `EMA`), else the name. `ParamsLabel` is `indicatorParamsLabel`: the values of the inputs that aren't sources, separated by spaces (a time input as `7 Dec 2026`, or `latest` for the key `to` and `pick a bar` otherwise when it is 0), then ` on <parent's short name> <parent's label>` or ` on (missing)`, then ` (<tf>)` when the timeframe differs from the chart's.

- [ ] **Step 1: Write the failing tests:** `TestSpecsOf` (from `browser-full.json`: params decoded, a colour map, the hidden flag), `TestOrderFollowsSources` (an SMA listed before the RSI it is built on is computed after it; two that name each other both get an error and nothing hangs), `TestPanes` (EMA: 0; RSI: 1; MACD: 2; an SMA of the RSI: 1; a hidden RSI: -1, and the next own-pane indicator is 1), `TestComputeMatchesTa` (EMA 21 on the test bars equals `ta.Compute` directly), `TestIndicatorOnIndicator` (an SMA 5 of RSI 14 equals `ta.SMA(ta.RSI(close, 14), 5)`), `TestMissingSource`, `TestHigherTimeframe` (1h bars with a 4h RSI: the value on each 1h bar is the last finished 4h bar's, and inside the newest 4h bar the forming one's), `TestLowerTimeframeIsAnError`, `TestPendingUntilTheBarsCome`, `TestUnknownIndicator` (`Known` false, `Pane` -1, no error), `TestACalcThatFails` (`Err` has the message, the others still run), `TestShortName`, `TestParamsLabel` (EMA with length 21: `21`; an SMA 5 built on the RSI: `5 on RSI 14 14`, the RSI's two numbers being its length and its smoothing; the RSI on 1D under a 1h chart: `14 14 (1D)`; an anchored VWAP without an anchor: `pick a bar`).
- [ ] **Step 2 to 4:** run `go test ./internal/desktop/indicators/` (FAIL), implement, run (PASS). Add the package to the CI step that checks for Gio imports.
- [ ] **Step 5: Commit** `git commit -m "Add the indicator engine: order, panes, sources and timeframes as the browser computes them"`

---

### Task 37: Studies on the price pane

**Files:**
- Create: `internal/desktop/chart/study.go`, `internal/desktop/chart/render_study.go`, `internal/desktop/chart/study_test.go`
- Modify: `internal/desktop/chart/chart.go` (`Data.Lines` and `SetLines` are kept and built on studies), `internal/desktop/chart/frame.go` (autoscale), `internal/desktop/chart/body.go`, `internal/desktop/chart/draw.go`

**Interfaces:**
- Produces:

```go
type SeriesKind uint8
const (LineSeries SeriesKind = iota; HistogramSeries; DotsSeries)

type Series struct {
	Kind   SeriesKind
	Label  string
	Color  color.NRGBA
	Width  float32       // dp; 1 when 0
	Values []float64     // one per display bar; more are drawn past the last bar
	Colors []color.NRGBA // HistogramSeries: a colour per bar, or nil
	Breaks []bool        // a new piece of line starts at each true
}

type Study struct {
	ID           string // the indicator's uid
	Name         string // the legend's text
	Pane         int    // 0: the price pane; 1 and up: its own (Task 38)
	Series       []Series
	Levels       []float64
	NoAutoscale  bool
	VolumeFormat bool
	Hidden       bool
	Err          string
	Pending      bool
}

func (c *Chart) SetStudies(st []Study) // the chart owns them afterwards; the view stays
func (c *Chart) Studies() []Study      // for reading
```

On the price pane a line is drawn as 1a's overlays are, in pieces: a NaN or a `Breaks` entry ends a piece (the browser gets the same picture with transparent points, `lineData`). Dots are circles of 1.5 dp radius. A histogram's columns rise from 0. Values past the last bar are drawn at the positions bars would have there, up to the plot's right edge; the time axis gets no labels for them, where the browser adds future times (overview, departures). Autoscale takes in the studies' values in view unless `NoAutoscale`. A study with `Hidden`, `Err` or `Pending` draws nothing. `SetLines` builds one study per `Overlay`, so 1a's tests and the bare window keep working.

- [ ] **Step 1: Write the failing tests:** `TestSetLinesStillDraws` (the body's ops for `SetLines` are the same as for the equal `SetStudies`), `TestLineBreaksAtGapsAndBreaks` (values `1, 2, NaN, 4, 5` with `Breaks[4]`: three pieces, none crossing the gap), `TestDots`, `TestValuesPastTheLastBar` (5 extra values: drawn right of the last bar, clipped at the plot's edge, and the time labels are unchanged), `TestAutoscaleIncludesStudies` and `TestNoAutoscale`, `TestHiddenAndFailedStudiesDrawNothing`, `TestSetStudiesRebuildsTheBody` (`bodyBuilds` goes up by one, and a hover afterwards doesn't rebuild).
- [ ] **Step 2 to 4:** run `go test ./internal/desktop/chart/ -run 'SetLines|Breaks|Dots|PastTheLastBar|Autoscale|HiddenAndFailed|SetStudies'` (FAIL), implement, run the whole package (PASS), and push: the golden job stays green.
- [ ] **Step 5: Commit** `git commit -m "Draw indicator studies on the price pane: lines with gaps, dots and histograms"`

---

### Task 38: Indicator panes

**Files:**
- Create: `internal/desktop/chart/panes.go`, `internal/desktop/chart/render_pane.go`, `internal/desktop/chart/panes_test.go`
- Modify: `internal/desktop/chart/frame.go` (the frame gets its panes' rectangles and scales), `body.go`, `overlay.go` (the crosshair), `input.go` (pointer areas), `perf_test.go`

**Interfaces:**
- Consumes: `Study.Pane` (Task 37).
- Produces: nothing new to call. `SetStudies` with `Pane` 1 and up is what makes panes.

Layout, from the browser's Lightweight Charts panes (`setStretchFactor(i === 0 ? 1 : 0.28)`): the plot's height is shared in the proportion 1 for the price pane and 0.28 for each other pane, each rounded to whole device pixels; a 1 dp `Border` line separates panes; the time axis is below the last pane. Every pane has its own part of the price axis, and the axis is as wide as the widest label of any pane. Pane numbers that are missing are closed up.

Each pane: its own automatic price scale over its series' values in view (a histogram's 0 included), with 1a's margins and tick rules; grid lines; its series; its `Levels` as dashed 1 dp lines in `Muted` without a label; for each line or histogram series a tag on the axis with its last value in the series' colour (the browser's `lastValueVisible: pane > 0`); numbers through `scale.FormatVolume` when `VolumeFormat`. A pane's price scale can't be dragged in 1b, and panes can't be resized by their separators; TradingView allows both, and they come with the price-scale menu in stage 2.

The crosshair's vertical line runs through all panes. Its horizontal line and price tag are in the pane the pointer is in, in that pane's units. Dragging and scrolling in any pane pan and zoom time as on the price pane. Everything but the crosshair is part of the cached body.

Budget: `TestOpBuildBudget` gains the case "candles with EMA 21, RSI and MACD" (two panes) with the bound of the other types (3.0 ms on the Mac, 6.0 ms in CI). To be pinned down in this task: run it; if it misses, report the numbers per part before changing anything else.

- [ ] **Step 1: Write the failing tests:** `TestPaneHeights` (a 1000 px plot with two panes at 1×: 640, 179 and 179 px with a 1 px line after the first and the second, and the time axis below), `TestPanesAreClosedUp` (studies on panes 1 and 3: two panes), `TestPaneScaleFitsItsSeries` (RSI: the scale spans its values in view; a histogram's scale includes 0), `TestPaneLevels` (30 and 70 as dashed lines at the right y), `TestPaneLastValueTags`, `TestAxisWidthFitsAllPanes` (a volume-formatted pane with `470.82 K` widens the axis for all), `TestCrosshairAcrossPanes` (pointer in pane 1: the vertical line is in all three, the horizontal line and tag only in pane 1, and the tag is in the RSI's units), `TestPanAndZoomFromAPane`, `TestNoPanesNoChange` (without pane studies the frame is as in 1a: the plot's rectangle and every golden image), `TestPaneBodyIsCached`.
- [ ] **Step 2 to 4:** run `go test ./internal/desktop/chart/ -run 'Pane|Crosshair|AxisWidth|PanAndZoom|NoPanes'` (FAIL), implement, run the package and `TRADECRAFT_PERF_BUDGET=mac go test ./internal/desktop/chart -run TestOpBuildBudget -v` (PASS), push (goldens unchanged, `perf` job green).
- [ ] **Step 5: Commit** `git commit -m "Add indicator panes under the price pane, each with its own scale"`

---

### Task 39: The legend's indicator rows and their buttons

**Files:**
- Modify: `internal/desktop/chart/legend.go`, `internal/desktop/chart/legend_test.go`, `internal/desktop/chart/input.go`
- Create: `internal/desktop/chart/legend_input.go`

**Interfaces:**
- Consumes: `Study`; `icons.Eye`, `EyeOff`, `Settings`, `Close`, `ChevronUp`, `ChevronDown`.
- Produces:

```go
type LegendAct uint8
const (ActTitle LegendAct = iota; ActHide; ActSettings; ActRemove; ActCollapse)

type LegendEvent struct {
	Act   LegendAct
	Study string // the study's ID; "" for ActTitle and ActCollapse
}
func (c *Chart) LegendEvents() []LegendEvent // what was clicked since the last call

// LegendHover is the legend button under the pointer, for the app's tooltip.
func (c *Chart) LegendHover() (act LegendAct, r image.Rectangle, ok bool)

Notes           []string // field of Chart: the provider's notes, drawn under the rows
LegendCollapsed bool     // field of Chart: only the title and price rows are drawn
```

Rows, after 1a's title, price and volume rows (`.legend` in `app.css`: rows 20 dp high, text 12 sp):

- One row per study that the engine knows, in the state's order, in the legend of the pane the study is in: the price pane's legend for pane 0, the top left of its own pane otherwise. TradingView puts each pane's rows in that pane; the browser lists them all in the price pane (overview, departures).
- A row is the name in `Muted`, then each series' value at the legend's bar in the series' colour (through `FormatPrice`, or `FormatVolume` for a volume-formatted study); a study with an error shows the error in `Down`; a pending one shows `loading…` in `Muted`; a hidden one is drawn at 45% opacity.
- While the pointer is over a row it gets the `Panel` fill with a 3 dp radius and three buttons after the values, 14 dp icons in `Muted` that turn `Text` when hovered: Hide (`Eye`, or `EyeOff` when hidden), Settings, Remove. This is TradingView's order (spec section 4); its fourth button, More, is left out until it has something to offer. The tooltips are `Hide` or `Show`, `Settings` and `Remove`.
- Under the last row of the price pane, a small chevron button hides and shows the indicator rows (TradingView's collapse).
- `Notes` are rows in `#f7a600` at 11 sp, wrapped at 420 dp.
- A click on the title row's symbol reports `ActTitle`.

Only the rows and the title take the pointer; the rest of the legend's area passes it to the plot, so the crosshair and panning work under the legend as in 1a.

- [ ] **Step 1: Write the failing tests:** `TestStudyRows` (names and values at the hovered bar and at the last bar), `TestRowsAreInTheirPane`, `TestErrorAndPendingRows`, `TestHiddenRowIsDim`, `TestHoverShowsTheButtons` (no icon ops without a hover; three with it), `TestLegendButtonsReportEvents` (click each: one event with the study's ID; a click on the title: `ActTitle`), `TestLegendHoverForTooltips`, `TestCollapse` (the rows go, the chevron turns, `ActCollapse` was reported), `TestNotesWrap`, `TestThePlotStillGetsThePointerBesideRows` (a drag starting in the legend's area right of the rows pans).
- [ ] **Step 2 to 4:** run `go test ./internal/desktop/chart/ -run 'StudyRows|RowsAreIn|ErrorAndPending|HiddenRow|HoverShows|LegendButtons|LegendHover|Collapse|Notes|PlotStillGets'` (FAIL), implement, run the package (PASS). The legend's own pixel test of 1a (`TestLegendPixels`) must pass unchanged.
- [ ] **Step 5: Commit** `git commit -m "Add indicator rows to the legend with Hide, Settings and Remove on hover"`

---

### Task 40: Computing off the UI thread, and the state behind it

**Files:**
- Create: `internal/desktop/shell/studies.go`, `internal/desktop/shell/studies_test.go`
- Modify: `internal/desktop/shell/view.go`, `internal/desktop/shell/load.go`, `internal/desktop/shell/live.go`, `internal/desktop/shell/prefs.go` (`LegendCollapsed`)

**Interfaces:**
- Consumes: `indicators.SpecsOf`, `Run`, `Result`; `chart.SetStudies`, `LegendEvents`, `LegendHover`, `DisplayBars`; `loader.Loader`; `onBars`; `Data.Candles`.
- Produces:

```go
func (s *Shell) addIndicator(id string) (uid string) // appends {uid, id, params: {}} to the pane; toast "Added <name>"
func (s *Shell) removeIndicator(uid string)
func (s *Shell) toggleIndicator(uid string)            // hidden
func (s *Shell) setIndicator(uid string, params map[string]any, colors map[string]string, tf string)
func newUID(now time.Time, seq int) string             // "i" + the time in ms in base 36 + seq in base 36, as chart.js newUid
```

A run is started when the bars, the chart type or the pane's indicators change; the newest run wins, as with loads. Its goroutine calls `indicators.Run` on a copy of the display bars and turns the results into `chart.Study` values (colours parsed, kinds mapped, `Dots` to `DotsSeries`); the frame that follows `Wake` calls `SetStudies`. Bars of another timeframe come from `Data.Candles(symbol, tf, 2000)`, are cached per symbol and timeframe, and are fetched again when older than 60 s while a feed is running, as the browser does. After live bars (`onBars`) a run starts at most every 1.5 s, the browser's period.

The legend's events: Hide is `toggleIndicator`, Remove is `removeIndicator`, Settings opens Task 42's dialog, the title opens symbol search, Collapse flips `Prefs.LegendCollapsed`. `LegendHover` feeds `Host.Hover` for the tooltips. `removeIndicator` removes only that entry; an indicator built on it then shows the browser's `Its source indicator is missing`.

- [ ] **Step 1: Write the failing tests:** `TestStudiesFollowTheState` (the state's EMA and RSI: after the run, the chart has two studies with those names, on panes 0 and 1), `TestRunsAreOffTheUIThread` (the fake engine blocks: `Layout` returns at once and the chart keeps its old studies until the run ends), `TestNewestRunWins`, `TestAddIndicator` (the state gains `{uid, id: "ema", params: {}}` with a new uid; a toast `Added Exponential Moving Average (EMA)`), `TestRemoveFromTheLegend` and `TestHideFromTheLegend` (through the chart's legend buttons: the state's entry is gone, or has `hidden: true`), `TestAnUnknownIndicatorIsKept` (the state has `{"uid":"i1","id":"custom:gone","params":{"x":1},"extra":true}`: no study and no row; after adding and removing another indicator the entry is still there, byte for byte in meaning), `TestTypeChangeRecomputes` (Renko: values for the bricks), `TestLiveBarsRecomputeAtMostEvery1500ms`, `TestHigherTimeframeLoadsItsBars` (asks `fakeData` for 2000 bars of 1D once; `loading…` until they come), `TestABrowserChangeToIndicators`.
- [ ] **Step 2 to 4:** run `go test -race ./internal/desktop/shell/ -run 'Studies|Runs|NewestRun|AddIndicator|FromTheLegend|Unknown|TypeChange|LiveBarsRecompute|HigherTimeframe|BrowserChangeToIndicators'` (FAIL), implement, run (PASS).
- [ ] **Step 5: Commit** `git commit -m "Compute indicators off the UI thread and keep them in the saved state"`

---

### Task 41: The Indicators dialog

**Files:**
- Create: `internal/desktop/shell/picker.go`, `internal/desktop/shell/picker_test.go`
- Modify: `internal/desktop/shell/topbar.go` (the Indicators button), `internal/desktop/theme/theme.go` (token `Gold`: `#d4a514` dark, `#b8860b` light)

**Interfaces:**
- Consumes: `ta.All`; `kit.Dialog`, `kit.TextField` (Big), `kit.List`; `addIndicator`; `icons.Indicators`.

The top bar gets a Bar button after the chart type: `icons.Indicators` and the label `Indicators`, tooltip `Indicators`. It opens the dialog of `openIndicatorPicker`: title `Indicators`; a big field with the placeholder `Search <n> indicators…` where n is `len(ta.All())`; a list grouped by `Def.Group` (`Other` when empty) in the order the groups first appear, except that `Quant (bonus)` comes first and its header is in `Gold`; each row is the indicator's name and, at the right in Small `Muted`, `on price` or `own pane`. The field filters on the name, id and group, ignoring case. A click adds the indicator and leaves the dialog open, with the toast from `addIndicator`. An indicator with a `time` input closes the dialog and starts picking its anchor (Task 42). The foot's left side has the hint `No limit per chart.`; the browser's second sentence and its `New custom indicator` button point to the indicator editor, which is stage 4.

- [ ] **Step 1: Write the failing tests:** `TestPickerListsEveryIndicator` (the count in the placeholder and the number of rows equal `len(ta.All())`), `TestPickerGroups` (`Quant (bonus)` first and in `Gold`), `TestPickerFilter` (`rsi`: every row has it in its name, id or group; `zzz`: no rows), `TestPickerAdds` (click `Relative Strength Index (RSI)`: the state has it, the dialog is still open), `TestPickerMeta`, `TestCustomIndicatorsAreListed` (register a `ta.Def` with the id `custom:x`: it is under `Custom`), `TestIndicatorsButton`.
- [ ] **Step 2 to 4:** run (FAIL), implement, run (PASS).
- [ ] **Step 5: Commit** `git commit -m "Add the Indicators dialog and its top-bar button"`

---

### Task 42: The indicator's settings dialog

**Files:**
- Create: `internal/desktop/shell/indsettings.go`, `internal/desktop/shell/indsettings_test.go`, `internal/desktop/kit/palette.go`, `internal/desktop/kit/palette_colors.go`, `internal/desktop/kit/palette_test.go`
- Modify: `internal/desktop/chart/input.go` and `chart.go` (`PickBar`)

**Interfaces:**
- Consumes: `ta.Def`, `ta.Input`, `ta.Output`; `kit.Dialog`, `Tabs`, `Grid`, `Field`, `TextField` (Numeric), `Select`, `Button`; `setIndicator`; `indicators.ShortName`, `ParamsLabel`.
- Produces:

```go
// package kit
// Palette is the colour popup: a grid of swatches.
type Palette struct{ Value color.NRGBA }
func (p *Palette) Open(h *Host, anchor image.Rectangle)
func (p *Palette) Picked(gtx layout.Context) (color.NRGBA, bool)
func Swatch(gtx layout.Context, th *Theme, b *Button, c color.NRGBA) layout.Dimensions // the button that shows a colour and opens the palette

// package chart
// PickBar makes the next click on the plot report its bar instead of doing anything else. Esc ends it.
func (c *Chart) PickBar(on bool)
func (c *Chart) PickedBar() (t int64, ok bool) // the clicked bar's time, once
```

The dialog follows TradingView's form for an indicator (tabs, and `Defaults`, `Cancel`, `Ok`) with the browser's fields (overview, departures). Title: the indicator's full name. It opens on the tab used last.

- **Inputs tab**: a two-column grid with one field per input, labelled with the input's label. `int` and `float`: a numeric field, limited to the input's `Min` and `Max`. `select`: a select of its options. `source`: a select with the section `Price` (`close`, `open`, `high`, `low`, `hl2`, `hlc3`, `ohlc4`, `hlcc4`) and, when there are any, the section `Another indicator` with every output of the pane's other indicators, except this one and those built on it, shown as `<short name> <label>: <output's label>` and saved as `ind:<uid>:<key>`. `time`: a text field `YYYY-MM-DD HH:mm` in local time and a small button `Pick on chart`. After the inputs, the field `Timeframe` with `Same as chart (<tf>)`, `5m`, `15m`, `1h`, `4h`, `1D`, `1W`, `1M`, and under the grid the browser's hint: `A higher timeframe shows its value once each of its bars has closed, so history never peeks ahead.` An indicator with no inputs shows `No inputs.` above the timeframe.
- **Style tab**: one row per output with its label and a swatch that opens the palette.
- **Foot**: `Defaults` at the left; `Cancel` and the primary `Ok` at the right. `Ok` writes what the browser's Apply writes: `params` with every input (numbers as numbers, a time as Unix seconds or 0), `colors` with every output's `#rrggbb`, and `tf`, absent for the chart's own. `Defaults` writes empty `params` and `colors` and closes. `Cancel`, Esc and the close button change nothing.
- **Pick on chart**, and adding an indicator that has a `time` input: the dialog closes, a toast says `Click the bar to anchor it to.`, the chart is put in `PickBar`, and the next click sets that input to the bar's time. Esc keeps the value it had.

The palette is TradingView's grid (spec section 2): a row of 10 greys, a row of 10 base colours, and under them 5 rows of 10 tints, each swatch 20 dp with a 4 dp gap (proposed), the current colour ringed. The `+` for a custom colour and the opacity slider come with stage 2's drawing styles; indicator colours have no opacity. The spec doesn't record the 70 colour values. To be pinned down in this task: the table in `palette_colors.go`, sampled by the owner from TradingView's picker (Task 52 lists it), or, until then, greys from white to black in ten even steps, the base colours `#f23645 #ff9800 #ffeb3b #4caf50 #089981 #00bcd4 #2962ff #673ab7 #9c27b0 #e91e63`, and five lighter steps of each. Mark the file's comment with which of the two it holds.

- [ ] **Step 1: Write the failing tests:** `TestSettingsFieldsFollowTheDef` (EMA: `Length` numeric with 21, `Source` select with `close`; the timeframe field), `TestChangeLength` (type 50, `Ok`: the state's `params.length` is 50 as a number, the legend row says `EMA 50`, a run started), `TestMinAndMax`, `TestSourceListsOtherIndicators` (an RSI and an EMA on the pane: the EMA's dialog offers `RSI 14 14: RSI` and `RSI 14 14: RSI-based MA`, and saving the first writes `ind:<the RSI's uid>:value`; the RSI's own dialog doesn't offer the EMA built on it), `TestTimeframe` (`1D`: `tf` is `1D`; `Same as chart`: no `tf` key), `TestColours` (pick a swatch: `colors.value` is its hex; the line is that colour), `TestDefaults` (`params` and `colors` are `{}`), `TestCancelChangesNothing`, `TestOpensOnTheLastTab`, `TestNoShortcutWhileTheDialogIsOpen` (⌥L and the letter E do nothing; Esc closes it: exit step 9), `TestPickOnChart` (the dialog closes; a click on the plot at bar 100 writes that bar's time; Esc first keeps the old value), `TestPaletteGrid` (70 swatches, a click reports its colour once, the current one is ringed), `TestPickBar` (chart: with `PickBar(true)` a click reports the bar's time and doesn't start a pan).
- [ ] **Step 2 to 4:** run (FAIL), implement, run `go test ./internal/desktop/shell/ ./internal/desktop/kit/ ./internal/desktop/chart/` (PASS).
- [ ] **Step 5: Commit** `git commit -m "Add the indicator settings dialog with inputs, timeframe and colours"`

---

### Task 43: Markers and bar colours

**Files:**
- Create: `internal/desktop/chart/markers.go`, `internal/desktop/chart/markers_test.go`
- Modify: `internal/desktop/chart/study.go` (`Study.Markers`, `Study.BarColors`), `render_ohlc.go`, `internal/desktop/shell/studies.go`

**Interfaces:**
- Produces:

```go
type Marker struct {
	Time     int64  // a bar's time
	Position string // "aboveBar", "belowBar" or "inBar"
	Shape    string // "arrowUp", "arrowDown", "circle" or "square"
	Color    color.NRGBA
	Text     string
}
// Study gains: Markers []Marker; BarColors []color.NRGBA (a colour per display bar; the zero colour keeps the bar's own)
```

Markers are drawn as Lightweight Charts' series markers are (crosses, pivots and candle patterns from `internal/ta`): sizes and offsets are ported from v5.2.1's `src/plugins/series-markers/` (the renderer and its shape files), named in the header. To be pinned down in this task from that source: the shape size as a function of the bar spacing, the gap between the bar and the marker, and the text's size and place. A marker whose time isn't a bar's is left out. Bar colours recolour candles, hollow candles and bars only (`["candles", "hollow", "bars"]` in `renderIndicators`), body, border and wick together. Both are part of the cached body.

- [ ] **Step 1: Write the failing tests:** `TestMarkerPlaces` (above, below and in the bar, for the four shapes, at spacings 3, 6 and 20 dp: positions and sizes from the ported formulas), `TestMarkerText`, `TestMarkersOffTheBarsAreSkipped`, `TestBarColours` (bar 10 in `#ff9800` on candles, hollow candles and bars; unchanged on line and Renko), `TestMarkersComeFromTheEngine` (shell: MA Cross's markers reach the chart; with a `tf` they don't).
- [ ] **Step 2 to 4:** run (FAIL), implement, run (PASS); push (1a's goldens unchanged).
- [ ] **Step 5: Commit** `git commit -m "Draw indicator markers and bar colours"`

---

### Task 44: Volume profiles

**Files:**
- Create: `internal/desktop/chart/profile.go`, `internal/desktop/chart/profile_test.go`
- Modify: `internal/desktop/chart/study.go` (`Study.Profile`), `internal/desktop/shell/studies.go`

**Interfaces:**
- Consumes: `ta.VolumeProfileOf`, `ta.ProfileSessions`, `ta.ProfilePeriod`, `ta.RangeSpan` (the maths, already ported); `indicators.Result.Profile`, `Session`, `Range`.
- Produces: `type Profile struct{ Kind ProfileKind; Rows int; Width, ValueArea float64; Period string; From, To int64 }` with `ProfileKind` `Visible`, `Sessions` and `FixedRange`, set on a study.

A port of the three drawings in `web/js/volume-profile.js` (`VolumeProfile`, `SessionVolumeProfile`, `RangeVolumeProfile`), which draw behind the series on the price pane: rows of up volume in `rgba(8,153,129,…)` and down volume in `rgba(242,54,69,…)`, stronger inside the value area (0.45 against 0.2 for the visible-range profile; the other two use the alphas in that file), the point of control as an `#ff9800` line with its price, and for the fixed range a `rgba(41,98,255,0.06)` band over the range. The visible-range profile is computed from the bars in view, so it changes with every pan: it is drawn in the per-frame layer, not the cached body, and computed only when the visible range changed. Session and fixed-range profiles are in the body.

This task is written at the level of behaviour because the drawing code is 260 lines of canvas calls that the implementer ports with the file open. To be pinned down in the task: each rectangle's geometry (the profile's width as a share of the plot, which edge it grows from, row gaps), read from the JS and recorded as table tests before the code.

- [ ] **Step 1: Write the failing tests:** `TestVisibleProfileRows` (24 rows on the test bars: the widest row is `Width` percent of the plot, the value area's rows have the stronger alpha, the point of control's line is at its row's middle), `TestVisibleProfileFollowsTheView` (after a pan the rows are those of the new bars, and the body wasn't rebuilt), `TestSessionProfiles` (one per session of `ta.ProfileSessions`, each within its session's x range), `TestFixedRangeProfile` (between `From` and `To`; `To` 0 is the last bar; the band is drawn), `TestProfilesFromTheState` (shell: a `vpvr` indicator in the state gives the chart a `Visible` profile).
- [ ] **Step 2 to 4:** run (FAIL), implement, run (PASS).
- [ ] **Step 5: Commit** `git commit -m "Draw the visible-range, session and fixed-range volume profiles"`

---

### Task 45: Golden images with indicators

**Files:**
- Modify: `internal/desktop/chart/golden_cases_test.go`, `internal/desktop/shell/golden_cases_test.go`, both `testdata/golden/` folders

Chart cases, dark and light at 1× and 2× (12 files): `candles-ema-rsi` (EMA 21 on the price pane, RSI in a pane, the crosshair in the RSI pane), `candles-macd-bb` (Bollinger Bands, MACD with its histogram colours), `candles-markers-vpvr` (MA Cross markers and the visible-range profile). Shell cases (16 files): `shell-indicators` (EMA and RSI with a legend row hovered), `shell-picker` (the dialog filtered by `ma`), `shell-ind-settings` (EMA's Inputs tab), `shell-ind-style` (the Style tab with the palette open).

- [ ] **Step 1: Add the cases;** push; take the images from the artifact.
- [ ] **Step 2: Compare** `candles-ema-rsi` and `candles-macd-bb` with the browser UI showing the same fixture bars and indicators at the same size: line positions, pane heights, the level lines, the tags. Fix what is off in the code, not the images.
- [ ] **Step 3: Commit the images**, then `git commit -m "Add golden images of indicators, panes and their dialogs"`, and open the pull request into `desktop/stage-1b-5-watchlist`. Exit step 4 is ready for the owner.
