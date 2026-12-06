# Stage 1a: Chart Engine Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Turn the spike's one-type chart into the stage 1a chart engine: all 15 chart types, price-scale modes, axis interactions, crosshair, legend, last-price countdown, volume, both themes, cached body ops, golden images and performance gates, in one bare window.

**Architecture:** Gio-free logic first: chart-type transforms in `internal/series` (ported from `web/lib/series.js` with a node parity test), scale modes, axis-drag maths, formatting and the countdown in `internal/desktop/chart/scale`, a dash helper in `internal/desktop/chart/dash`, theme tokens in `internal/desktop/theme`. The Gio widget in `internal/desktop/chart` then records the chart body into its own `op.Ops` once per change and replays it, drawing the crosshair, tags and legend as a per-frame layer. Golden images render headlessly in a pinned linux/amd64 Mesa container; op-build time is gated in CI; memory, frame time and idle CPU are measured on the reference Mac.

**Tech Stack:** Go 1.27.1, `gioui.org v0.10.3` (including `gioui.org/gpu/headless`), Inter 4.1, node (parity tests only), Docker with Mesa llvmpipe (golden images), GitHub Actions.

**Spec:** `docs/superpowers/specs/2026-12-06-native-desktop-design.md` (stage 1a under "Stages"; also "Rendering and text", "Input", "Live data", "Testing", "Decided", "Decisions to confirm") and `docs/superpowers/specs/tradingview-drawing-tools.md` (section 4; gap 23's scale modes and countdown). Read `docs/desktop-spike.md` for what the merged code already does.

## Global Constraints

- Gio stays at `gioui.org v0.10.3`. No new module dependencies; `gioui.org/gpu/headless` is part of that module.
- TradingView's look and behaviour; only the TradeCraft name and logo are our own. No TradingView assets, no sentence-length TradingView copy. When behaviour is open, do what TradingView does.
- Where this plan departs from the browser UI to follow TradingView, the departure is listed in "Departures from the browser UI" below and nowhere else is behaviour changed silently.
- `internal/series`, `internal/desktop/chart/scale`, `internal/desktop/chart/dash`, `internal/desktop/theme` and `internal/desktop/chart/fixture` import nothing from `gioui.org` (CI checks this with `go list -deps`).
- Lengths in `scale` are dp (Lightweight Charts' CSS pixels). The widget converts with `gtx.Metric.PxPerDp` and snaps rectangles to device pixels.
- Only visible bars are drawn (plus one each side). No frames when idle; the one timed redraw is the countdown, once a second, only while the last bar is still open.
- Shapes inside one `clip.Path` never overlap (Gio doesn't document its fill rule).
- One bundled font (Inter), system fonts off (`text.NoSystemFonts()`).
- Code ported from Lightweight Charts v5.2.1 names its source files in a header comment, as `scale/*.go` does today (Apache-2.0).
- No network in tests. The fixture is checked in.
- Work on branch `desktop/stage-1a` from `origin/main`; one PR for the stage. Commit messages are plain, with no AI attribution. Never set or override the git identity.
- Perf numbers (spec "Stages / 1a / Exit"): op-build p99 ≤ 1.5 ms candles, ≤ 3.0 ms every other type; frame p99 ≤ 8 ms; 60 fps panning; idle footprint ≤ 150 MB and idle CPU 0 ms over 10 s; panning ≤ 250 MB at about 1,280 visible bars and ≤ 300 MB fully zoomed out (about 2,400 visible), all on the reference Mac with the 50k × 1h fixture. CI fails when candles op-build p99 exceeds 3.0 ms on the Linux runner.
- Every commit keeps `go test ./internal/series/... ./internal/desktop/... ./cmd/tradecraft-desktop/...` and the `golden` job green.
- Golden match: no more than 0.1% of pixels differ by more than 2/255 in any channel, on linux/amd64 with Mesa's software renderer, at scales 1.0 and 2.0.

### Decisions this plan makes where the spec is open or inconsistent

- **Live data is not in 1a.** The design's "Live data" section names no stage, and neither 1a's nor 1b's list includes it. This plan leaves it out. The chart's `AppendBar` and `UpdateLastBar` keep working for every chart type (Task 8), so live data can plug in later.
- **Countdown and idle CPU.** The countdown redraws once a second only while `now` is before the last bar's close. The fixture's bars are closed, so the idle measurement sees no ticks; a chart with an open bar is "live" in the spec's sense.
- **Fonts.** The spec lists Inter Regular, Medium, SemiBold; the spike ships Regular, SemiBold, Bold (Bold draws the time axis' highest marks). Task 7 adds Medium and keeps Bold: four static faces.
- **The 1× text check's "dialog".** 1a has no dialogs. Task 20 adds a `-specimen` card that sets text at the sizes 1b's dialogs will use, so the owner can judge dialog-size text in 1a against the browser's Settings dialog.
- **CI.** The repo has no `.github/workflows` yet. Task 10 adds `desktop.yml`. The op-build gate for non-candle types in CI is 6.0 ms (twice their Mac bound, the same doubling the spec applies to candles); the spec only fixes the candles number.

### Departures from the browser UI (TradingView wins)

| Item | Browser today | 1a does (TradingView) |
|---|---|---|
| Hollow candles | colour by close vs open; up hollow, down filled | colour by close vs previous close; hollow when close ≥ open, filled when close < open |
| Point & figure | candle bodies spanning each column | X boxes in the up colour, O boxes in the down colour |
| Legend | OHLC on the title row, change as `+1.23%` | title row; then `O… H… L… C… +1,234.56 (+2.34%)`; letters in `--text`; a `Vol · BTC 470.82 K` row |
| Crosshair time tag | `06 Dec '26   00:00` | `Sun 06 Dec '26   00:00` |
| Last price | no countdown | countdown under the price while the bar is open |
| Price axis | no volume label | volume's last value as a small label |
| Scale modes | log only (percent only with compare) | auto, log, percent, indexed to 100, inverted; `⌥L`, `⌥P`, `⌥I` as TradingView's scale menu shows |

Task 22 has the owner confirm these on TradingView, plus the formats this plan had to pick (countdown above one day, crosshair day padding, baseline base level, Kagi line weights).

## Review Focus

1. **A zero box size.** All-flat closes at price 0 give Renko, range bars and P&F a box of 0; the JS loops forever on Renko and range bars and divides by zero on P&F. Go returns no bars and the chart shows its empty state. Test: Task 2 `TestTransformsZeroBox`.
2. **Log scale with prices at or below zero** (spreads, a flat 0 series). The scale must not produce NaN or Inf ticks, and the chart draws. Tests: Task 3 `TestLogConvHandlesZeroAndNegative`, Task 14 `TestLogScaleWithZeroPricesDraws`.
3. **Percent or indexed with a first visible close of 0.** Division by zero; the frame falls back to Normal for that frame. Tests: Task 3 `TestPercentBaseZeroFallsBack`, Task 14 `TestPercentWithZeroBaseDraws`.
4. **Moving the window to a display with another scale, or shrinking it.** A change of `PxPerDp` or size must rebuild the cached body; a plot under 10 px draws only the background. Test: Task 9 `TestBodyRebuildsOnScaleAndSize`.
5. **Live updates on a transformed type while scrolled back.** `UpdateLastBar` that adds a Renko brick, or `AppendBar` on Kagi with the last bar off screen, must keep the view where it is and keep the time marks consistent. Test: Task 8 `TestUpdatesOnTransformedTypesKeepTheView`.

## File map

| Path | Responsibility |
|---|---|
| `internal/desktop/chart/fixture/` | `fixture.go` (parse and load the checked-in 50k × 1h file), `gen/main.go` (one-time generator), `btcusdt-1h-50k.csv.gz` |
| `internal/series/transforms.go` | Heikin Ashi, Renko, line break, range bars, Kagi, P&F: ports of `web/lib/series.js` |
| `internal/series/testdata/seriesdump.mjs` | runs `web/lib/series.js` under node for the parity test |
| `internal/desktop/chart/scale/mode.go` | Normal, Log, Percent, Indexed conversions; `PriceScale` modes and inversion |
| `internal/desktop/chart/scale/drag.go` | price-axis stretch, price scroll, time-axis stretch, time reset |
| `internal/desktop/chart/scale/format.go`, `countdown.go` | percent, indexed, volume and change formats; crosshair date; countdown; volume unit |
| `internal/desktop/chart/scale/testdata/lwc_modes.html`, `lwc_modes_golden.json` | Lightweight Charts' own price labels in each mode, recorded in Chrome |
| `internal/desktop/chart/dash/dash.go` | dash patterns and splitting any segment into dash quads |
| `internal/desktop/theme/theme.go` | TradingView light and dark tokens from `web/css/app.css` |
| `internal/desktop/fonts/` | add `Inter-Medium.ttf` |
| `internal/desktop/chart/theme.go` | the chart's `Theme`, built from tokens |
| `internal/desktop/chart/types.go`, `display.go` | the 15 chart types and what each one shows (no Gio in `display.go`) |
| `internal/desktop/chart/body.go`, `overlay.go` | cached body ops; per-frame crosshair, tags, legend layer |
| `internal/desktop/chart/render_ohlc.go`, `render_line.go`, `render_pnf.go` | renderers per type family |
| `internal/desktop/chart/lastprice.go`, `legend.go` | last-price label, countdown, volume label; legend |
| `internal/desktop/chart/input.go` | plot, price-axis and time-axis input; keys |
| `internal/desktop/chart/golden_test.go`, `imgdiff_test.go`, `testdata/golden/` | headless render, compare, goldens |
| `internal/desktop/chart/perf_test.go` | op-build budget and benchmarks |
| `build/golden/Dockerfile`, `build/golden/run.sh` | the fixed golden platform |
| `.github/workflows/desktop.yml` | test, golden and perf jobs |
| `cmd/tradecraft-desktop/` | flags, dev keys, bench additions, `perf.sh` |
| `docs/desktop-perf.md` | stage 1a reference numbers |

---

### Task 1: The 50k × 1h BTCUSDT fixture

**Files:**
- Create: `internal/desktop/chart/fixture/fixture.go`, `internal/desktop/chart/fixture/fixture_test.go`, `internal/desktop/chart/fixture/gen/main.go`, `internal/desktop/chart/fixture/btcusdt-1h-50k.csv.gz`

**Interfaces:**
- Produces:
  - `func Parse(r io.Reader) ([]series.Candle, error)`: gzip CSV, header `time,open,high,low,close,volume`.
  - `func Load() ([]series.Candle, error)`: reads `btcusdt-1h-50k.csv.gz` next to `fixture.go`, found with `runtime.Caller(0)` (works for `go test` and `go run` inside a checkout).
  - `func LoadFile(path string) ([]series.Candle, error)`.
  - `const Symbol = "BINANCE:BTCUSDT"`, `const Tf = "1h"`, `const Provider = "Binance"`.

Format: gzip (best compression) of a CSV, one row per bar, numbers written with `strconv.FormatFloat(v, 'f', -1, 64)` so they round-trip exactly. About 1.2 MB. Generated once with network, then never again.

- [ ] **Step 1: Write the generator** `gen/main.go`: `providers.LoadCandles(ctx, "BINANCE:BTCUSDT", "1h", 50000)`, exit non-zero unless `ch.Provider == "Binance"` and `len(ch.Candles) == 50000`; write the file with `-out` (default `internal/desktop/chart/fixture/btcusdt-1h-50k.csv.gz`). Doc comment says it ran once on the date in the commit and must not be rerun casually (goldens depend on the bytes).
- [ ] **Step 2: Run it** `go run ./internal/desktop/chart/fixture/gen`. Expected: the file exists, size 0.8 to 1.6 MB.
- [ ] **Step 3: Write the failing test**

```go
func TestFixture(t *testing.T) {
	bars, err := Load()
	if err != nil { t.Fatal(err) }
	if len(bars) != 50000 { t.Fatalf("%d bars", len(bars)) }
	for i, b := range bars {
		if b.Time%3600 != 0 || (i > 0 && b.Time <= bars[i-1].Time) { t.Fatalf("bar %d time %d", i, b.Time) }
		if !(b.Low <= math.Min(b.Open, b.Close) && b.High >= math.Max(b.Open, b.Close) && b.Low > 0 && b.Volume >= 0) {
			t.Fatalf("bar %d %+v", i, b)
		}
	}
	// Pin the bytes: fill in the generated file's first and last times and last close.
	if bars[0].Time != firstTime || bars[49999].Time != lastTime || bars[49999].Close != lastClose { t.Fatal("fixture changed") }
}
func TestParseRejectsBadRows(t *testing.T) // a row with 5 fields, a non-number, a missing header: each an error
```

- [ ] **Step 4: Run** `go test ./internal/desktop/chart/fixture/`. Expected: FAIL (no `Load`).
- [ ] **Step 5: Implement** `Parse`, `Load`, `LoadFile`; fill `firstTime`, `lastTime`, `lastClose` from the generated file.
- [ ] **Step 6: Run** the test. Expected: PASS.
- [ ] **Step 7: Commit**

```bash
git add internal/desktop/chart/fixture
git commit -m "Add the 50k x 1h BTCUSDT chart fixture"
```

---

### Task 2: Chart-type transforms, ported from `web/lib/series.js`

**Files:**
- Create: `internal/series/transforms.go`, `internal/series/transforms_test.go`, `internal/series/parity_test.go` (package `series_test`, so it may import the fixture), `internal/series/testdata/seriesdump.mjs`

**Interfaces:**
- Consumes: `fixture.Load()` (Task 1), only in the parity test.
- Produces (size 0 means "ATR(14) of the last bars", as in JS; each returns the size it used):

```go
func RecentATR(bars []Candle, n int) float64
func HeikinAshi(bars []Candle) []Candle
func Renko(bars []Candle, box float64) ([]Candle, float64)        // bricks, Volume 0
func LineBreak(bars []Candle, lines int) []Candle                   // Volume 0
func RangeBars(bars []Candle, size float64) ([]Candle, float64)
type KagiPoint struct { Time int64; Value float64; Yang bool }
func Kagi(bars []Candle, reversal float64) ([]KagiPoint, float64)
type PFColumn struct { Time int64; Up bool; Lo, Hi float64; Boxes int }
func PointFigure(bars []Candle, box float64, reversal int) ([]PFColumn, float64)
func PFCandles(cols []PFColumn) []Candle // open/close/high/low as series.js maps them
```

Port line by line, keeping JS semantics: `x || y` fallbacks (0 and NaN both fall back), `uniqueTimes` stamping, `Math.max(...recent)`. JS `Math.round` differs from Go's for halves: use `math.Floor(x + 0.5)` for P&F `boxes`. Deliberate departure: a box, range or reversal that is not > 0 after the fallback returns no bars (JS hangs on Renko and range bars, divides by zero on P&F).

- [ ] **Step 1: Write the failing table tests** in `transforms_test.go`:

```go
func TestHeikinAshiFirstBars(t *testing.T)   // bars {o10 h12 l9 c11},{o11 h13 l10 c12}: ha[0]={o10.5 c10.5 h12 l9}, ha[1].Open=10.5, ha[1].Close=11.5
func TestRenkoReversalNeedsTwoBoxes(t *testing.T) // box 1, closes 10,11,12,11.5,10.9,9.9: bricks 10→11, 11→12, then one down brick 11→10 only once close ≤ 10; times strictly increase
func TestLineBreakThreeLines(t *testing.T)   // a reversal down needs a close below the low of the last 3 lines
func TestRangeBarsSplitLongBars(t *testing.T) // one bar o100 h130 l100 c130 with size 10: three full bars then the forming one; each full bar's high-low == 10
func TestKagiYinYang(t *testing.T)            // closes 10,12,11,13,9 with reversal 1: Yang until the close breaks the last low
func TestPointFigureColumns(t *testing.T)     // box 1, reversal 3: an X column 10..14, then an O column after a 3-box drop; Boxes == 5 for 10..14
func TestTransformsZeroBox(t *testing.T) {
	flat := make([]Candle, 50) // all zero prices
	for i := range flat { flat[i].Time = int64(i * 3600) }
	if b, _ := Renko(flat, 0); len(b) != 0 { t.Fatal("renko") }
	if b, _ := RangeBars(flat, 0); len(b) != 0 { t.Fatal("range") }
	if c, _ := PointFigure(flat, 0, 3); len(c) != 0 { t.Fatal("pnf") }
}
func TestTransformsShortInput(t *testing.T) // 0, 1 and 2 bars: lengths match series.js (Renko, Kagi, P&F need 2 bars; RangeBars of 1 bar is 1 bar)
```

- [ ] **Step 2: Run** `go test ./internal/series/ -run 'Test(HeikinAshi|Renko|LineBreak|RangeBars|Kagi|PointFigure|Transforms)'`. Expected: FAIL, undefined.
- [ ] **Step 3: Implement** `transforms.go`.
- [ ] **Step 4: Run** the same command. Expected: PASS.
- [ ] **Step 5: Write the parity test.** `seriesdump.mjs <series.js> <in.json> <out.json>` imports `web/lib/series.js` with `pathToFileURL`, runs each case `{fn, set, args}`, writes results with non-finite numbers as strings (as `internal/ta/testdata/jsdump.mjs` does). `TestTransformsMatchSeriesJS` skips when `node` isn't on PATH, runs every function on these sets: `btc` (the whole fixture), `btc3k` (its last 3,000 bars), `flat` (400 bars at 100), `gap` (300 bars with a 30% drop at bar 150), `zerovol` (volume 0), `short1`, `short2`. Arguments: defaults, Renko box 250 and 1000, LineBreak lines 2, 3 and 5, RangeBars 500, Kagi 800, P&F (500, 3), (500, 1), (0, 2). Floats compare with `==` (same IEEE operations), NaN equal to NaN; Kagi `color` `#089981` ↔ `Yang`; P&F `dir` 1 ↔ `Up`.
- [ ] **Step 6: Run** `go test ./internal/series/ -run TestTransformsMatchSeriesJS -v`. Expected: PASS with no skips (node is installed on the dev Mac and in CI).
- [ ] **Step 7: Commit**

```bash
git add internal/series
git commit -m "Port the chart-type transforms from series.js, with a node parity test"
```

---

### Task 3: Price-scale modes (log, percent, indexed to 100, inverted)

**Files:**
- Create: `internal/desktop/chart/scale/mode.go`, `internal/desktop/chart/scale/mode_test.go`, `internal/desktop/chart/scale/testdata/lwc_modes.html`, `internal/desktop/chart/scale/testdata/lwc_modes_golden.json`
- Modify: `internal/desktop/chart/scale/price.go` (`PriceScale`, `newScale`, `Y`, `Price`, `Ticks`), `internal/desktop/chart/scale/golden_test.go` (label text from `PriceTick.Label`)

**Interfaces:**
- Produces:

```go
type Mode uint8
const ( Normal Mode = iota; Log; Percent; Indexed )
type LogFormula struct{ LogicalOffset, CoordOffset float64 }
var DefaultLogFormula = LogFormula{4, 0.0001}
func LogFormulaFor(lo, hi float64) LogFormula // logFormulaForPriceRange
func ToLog(p float64, f LogFormula) float64;  func FromLog(v float64, f LogFormula) float64
func ToPercent(p, base float64) float64;      func FromPercent(v, base float64) float64
func ToIndexed(p, base float64) float64;      func FromIndexed(v, base float64) float64
type Conv struct { Mode Mode; Base float64; Log LogFormula }
func (c Conv) To(p float64) float64      // price → logical
func (c Conv) From(v float64) float64    // logical → price
func (c Conv) Label(v float64) string    // a logical value as the axis prints it
type Range struct{ Min, Max float64 }    // logical units
// PriceScale gains Conv and Inverted; Min/Max become logical.
type PriceScale struct { H, Min, Max, MarginTop, MarginBot float64; Conv Conv; Inverted bool }
func NewPriceScaleIn(h, lo, hi, minMove float64, c Conv, inverted bool) PriceScale // lo, hi are prices
func ManualPriceScale(h float64, r Range, c Conv, inverted bool) PriceScale        // keeps r as is
func (s PriceScale) Range() Range
type PriceTick struct { Price, Logical, Y float64; Label string } // was {Price, Y}
```

`NewPriceScale(h, lo, hi, minMove)` stays and means `NewPriceScaleIn(..., Conv{}, false)`.

Port from Lightweight Charts v5.2.1 `src/model/price-scale-conversions.ts` (the formulas: `toPercent` = `100·(v−b)/b`, negated when `b < 0`; `toIndexedTo100` = that `+100`; `toLog` = `log10(|p| + coordOffset) + logicalOffset`, signed, 0 below `1e-15`; `logFormulaForPriceRange`: default `{4, 0.0001}` when the range is ≥ 1 or < 1e-15, else `logicalOffset = 4 + ceil(|log10(range)|)`, `coordOffset = 10^−logicalOffset`), `src/model/price-scale.ts` (`_recalculatePriceRangeImpl`, `_invertedCoordinate`, margins when inverted, `formatLogical`) and `src/model/price-tick-mark-builder.ts` (`rebuildTickMarks` in logical space, labels by `formatLogical`). Labels: Normal and Log use `FormatPrice` of the price; Percent uses `FormatPercent` (Task 5), Indexed `FormatIndexed`. Until Task 5 lands, put those two formatters here; Task 5 moves them into `format.go` with their tests. A `Base` of 0 or non-finite makes `Conv.To`/`From` behave as Normal (Review Focus 3).

- [ ] **Step 1: Write the failing tests** in `mode_test.go`:

```go
func TestConvRoundTrips(t *testing.T)       // every mode, prices 0.0001..1e7 and negatives: From(To(p)) == p within 1e-9 relative
func TestLogFormula(t *testing.T)           // LogFormulaFor(100, 200) == DefaultLogFormula; LogFormulaFor(0.5, 0.5003): LogicalOffset 8, CoordOffset 1e-8
func TestLogConvHandlesZeroAndNegative(t *testing.T) // To(0)==0, To(-5) == -To(5); NewPriceScaleIn over [-3, 0] in Log gives finite ticks
func TestPercentBaseZeroFallsBack(t *testing.T)      // Conv{Mode: Percent, Base: 0}.To(42) == 42 and labels use FormatPrice
func TestPercentLabels(t *testing.T)        // base 100, range 90..120: every tick label ends in "%", one tick is "0.00%" at the base's y
func TestInvertedFlipsY(t *testing.T)       // same range, Inverted: Y(hi) > Y(lo); Price(Y(p)) == p
func TestManualRangeIsKept(t *testing.T)    // ManualPriceScale(500, Range{1, 2}, Conv{}, false).Range() == Range{1, 2}
```

- [ ] **Step 2: Run** `go test ./internal/desktop/chart/scale/ -run 'Conv|Log|Percent|Inverted|Manual'`. Expected: FAIL.
- [ ] **Step 3: Implement** `mode.go` and the `price.go` changes; update `TestGoldenPriceLabels` to compare `ticks[i].Label`.
- [ ] **Step 4: Run** `go test ./internal/desktop/chart/scale/`. Expected: PASS, including the existing 20 golden sets unchanged.
- [ ] **Step 5: Record Lightweight Charts' own labels per mode.** `lwc_modes.html` loads `../../../../../web/vendor/lightweight-charts.standalone.production.js`, rebuilds the `golden.bars()` Park-Miller generator, creates a chart with `web/js/chart.js`'s options, and for the sets `1h default`, `1D`, `XRP 1h`, `sub-cent` and `millions` (parameters from `lwc_golden.json`) applies each of `{mode: 1}`, `{mode: 2}`, `{mode: 3}`, `{mode: 0, invertScale: true}` to `priceScale('right')`, then records every `fillText` on the price axis (`{text, y}`), the pane height and the visible logical range. A Download button saves `lwc_modes_golden.json`. Open it in Chrome from `file://` (an agent can drive it with its browser tool; otherwise this one step goes to the owner) and save the JSON into `testdata/`.
- [ ] **Step 6: Write** `TestGoldenModePriceLabels`: for each recorded case, build the bars, the view and `NewPriceScaleIn` with that mode (Percent and Indexed base = close of the first bar in `View.Strict()`), and compare label text exactly and y within 1 px, as `TestGoldenPriceLabels` does.
- [ ] **Step 7: Run** `go test ./internal/desktop/chart/scale/ -run TestGoldenModePriceLabels -v`. Expected: PASS for 20 cases. Fix the port, not the JSON, on a mismatch.
- [ ] **Step 8: Commit**

```bash
git add internal/desktop/chart/scale
git commit -m "Add log, percent, indexed and inverted price scales, checked against Lightweight Charts"
```

---

### Task 4: Axis-drag maths and time-scale reset

**Files:**
- Create: `internal/desktop/chart/scale/drag.go`, `internal/desktop/chart/scale/drag_test.go`
- Modify: `internal/desktop/chart/scale/view.go`

**Interfaces:**
- Consumes: `Range`, `PriceScale` (Task 3).
- Produces:

```go
func PriceDragCoeff(h, startY, y float64) float64          // PriceScale.scaleTo's coefficient
func (r Range) ScaleAroundCenter(coeff float64) Range
func (r Range) Shift(d float64) Range
func (s PriceScale) ScrollRange(start Range, startY, y float64) Range // the range after dragging the plot from startY to y with Auto off
func (v *View) Stretch(start View, x0, x float64)            // TimeScale.scaleTo
func (v *View) RestoreDefault()                              // TimeScale.restoreDefault: Spacing 6, RightOffset 8
```

Ported from `src/model/price-scale.ts` (`startScale`/`scaleTo`, `startScroll`/`scrollTo`), `src/model/price-range-impl.ts` (`scaleAroundCenter`, `shift`) and `src/model/time-scale.ts` (`startScale`/`scaleTo`, `restoreDefault`). The coefficient, which no test below fully determines:

```
s0 = h − startY;  x = max(0, h − y)
coeff = max(0.1, (s0 + (h−1)·0.2) / (x + (h−1)·0.2))
```

`Stretch`: `Spacing = start.Spacing · clamp(W − x, 0, W) / clamp(W − x0, 0, W)`, unchanged when either length is 0; `RightOffset` is kept, so the right edge is the anchor; then `correct()`.

- [ ] **Step 1: Write the failing tests**

```go
func TestPriceDragCoeff(t *testing.T) {
	if c := PriceDragCoeff(500, 250, 200); math.Abs(c-349.8/399.8) > 1e-12 { t.Fatal(c) } // drag up 50 px: narrower range
	if c := PriceDragCoeff(500, 250, 2000); math.Abs(c-349.8/99.8) > 1e-12 { t.Fatal(c) } // dragged below the axis: x clamps to 0, wider range
	if c := PriceDragCoeff(500, 250, -1e5); c != 0.1 { t.Fatal(c) }                     // dragged far up: floored at 0.1
	if PriceDragCoeff(500, 250, 250) != 1 { t.Fatal("no move, no change") }
}
func TestScaleAroundCenter(t *testing.T)  // Range{10, 20}.ScaleAroundCenter(0.5) == Range{12.5, 17.5}; a zero-length range is unchanged
func TestScrollKeepsThePriceUnderThePointer(t *testing.T) // for Inverted false and true: the price at startY in the old range equals the price at y in the new one (1e-9)
func TestStretchAnchorsTheRightEdge(t *testing.T) {
	v := NewView(1000, 5000); start := v
	v.Stretch(start, 900, 800)
	if v.Spacing != 12 || v.RightOffset != start.RightOffset { t.Fatal(v) }
	v.Stretch(start, 900, 1000) // dragged onto the right edge: ignored
	if v.Spacing != 12 { t.Fatal(v) }
}
func TestRestoreDefault(t *testing.T) // after Pan and Zoom: Spacing 6, RightOffset 8
```

- [ ] **Step 2: Run** `go test ./internal/desktop/chart/scale/ -run 'Drag|Around|Scroll|Stretch|Restore'`. Expected: FAIL.
- [ ] **Step 3: Implement** `drag.go` and the two `View` methods.
- [ ] **Step 4: Run** the same command. Expected: PASS.
- [ ] **Step 5: Commit**

```bash
git add internal/desktop/chart/scale
git commit -m "Add the axis-drag and time-reset maths from Lightweight Charts"
```

---

### Task 5: Formats, crosshair date and the bar-close countdown

**Files:**
- Create: `internal/desktop/chart/scale/countdown.go`, `internal/desktop/chart/scale/format_test.go`
- Modify: `internal/desktop/chart/scale/format.go`, `internal/desktop/chart/scale/scale_test.go` (`TestCrosshairTimeAndShift`), `internal/desktop/chart/scale/golden_test.go` (crosshair comparison)

**Interfaces:**
- Produces:

```go
func FormatPercent(v float64) string  // LWC PercentageFormatter: 2 decimals, "−" (U+2212) for negatives, "%" suffix, no thousands separators
func FormatIndexed(v float64) string  // LWC PriceFormatter(100, 1): 2 decimals, "−" for negatives
func FormatVolume(v float64) string   // TradingView legend: "812.4", "470.82 K", "1.23 M", "4.56 B", "7.89 T"
func FormatChange(prev, cur float64) string // "+1,234.56 (+2.34%)", "−13,318.05 (−22.19%)", "0.00 (0.00%)"; "" when prev is 0 or NaN
func CrosshairTime(t int64, f TimeFormat) string // "Sun 06 Dec '26   00:00" (TradingView's weekday + LWC's format)
func VolumeUnit(symbol string) string // "BINANCE:BTCUSDT" → "BTC"; "" when no known quote suffix
func Countdown(now time.Time, open int64, tf series.TF) (string, bool)
```

`FormatChange` prints the absolute change with `FormatPrice` digits and sign (`+` or `−`), then the percent in parentheses with 2 decimals. `VolumeUnit` strips the exchange prefix and the first matching quote suffix from `USDT, USDC, FDUSD, BUSD, TUSD, USD, EUR, GBP, TRY, BTC, ETH, BNB` (longest first).

`Countdown`: the bar closes at `open + tf.Seconds` for `s`, `m`, `h`, `D`, `W`; for `M` at the first day of the month `N` months after `open`, UTC. Returns false when `now` is not before the close. Remaining time `r` rounded down to whole seconds: under an hour `MM:SS`; under a day `HH:MM:SS`; otherwise `Nd HHh` (Task 22 confirms this last form on TradingView).

- [ ] **Step 1: Write the failing tests** in `format_test.go`:

```go
func TestFormatPercentAndIndexed(t *testing.T) {
	for in, want := range map[float64]string{12.5: "12.50%", -3.25: "−3.25%", 0: "0.00%", 12345.6: "12345.60%"} {
		if got := FormatPercent(in); got != want { t.Errorf("%v: %q", in, got) }
	}
	if FormatIndexed(112.344) != "112.34" || FormatIndexed(-5) != "−5.00" { t.Fatal("indexed") }
}
func TestFormatVolume(t *testing.T)  // 470820 → "470.82 K"; 1234567 → "1.23 M"; 812.4 → "812.4"; 0 → "0"; NaN → "—"
func TestFormatChange(t *testing.T)  // (60013.02, 46694.97) → "−13,318.05 (−22.19%)"; (100, 102.5) → "+2.50 (+2.50%)"; (100, 100) → "0.00 (0.00%)"; (0, 5) → ""
func TestVolumeUnit(t *testing.T)    // BTCUSDT → BTC, ETHBTC → ETH, BINANCE:SOLFDUSD → SOL, NASDAQ:AAPL → ""
func TestCountdown(t *testing.T) {
	h1 := series.MustParseTf("1h")
	open := time.Date(2026, 12, 6, 12, 0, 0, 0, time.UTC).Unix()
	at := func(h, m, s int) time.Time { return time.Date(2026, 12, 6, h, m, s, 0, time.UTC) }
	if s, ok := Countdown(at(12, 20, 0), open, h1); !ok || s != "40:00" { t.Fatal(s) }
	if _, ok := Countdown(at(13, 0, 0), open, h1); ok { t.Fatal("closed bar shows a countdown") }
	w1 := series.MustParseTf("1W") // 2026-11-30 is a Monday
	wOpen := time.Date(2026, 11, 30, 0, 0, 0, 0, time.UTC).Unix()
	if s, _ := Countdown(time.Date(2026, 12, 6, 12, 38, 57, 0, time.UTC), wOpen, w1); s != "11:21:03" { t.Fatal(s) } // spec section 4's sample
	if s, _ := Countdown(time.Date(2026, 12, 1, 18, 0, 0, 0, time.UTC), wOpen, w1); s != "5d 06h" { t.Fatal(s) }
	m1 := series.MustParseTf("1M")
	if s, _ := Countdown(time.Date(2027, 2, 27, 0, 0, 0, 0, time.UTC), time.Date(2027, 2, 1, 0, 0, 0, 0, time.UTC).Unix(), m1); s != "2d 00h" { t.Fatal(s) }
}
```

Change `TestCrosshairTimeAndShift` to expect `"Sun 06 Dec '26   00:00"` and `"Sun 06 Dec '26"` (2026-12-06 is a Sunday), and `TestGoldenTimeLabels` to expect `weekday + " " + g.Crosshair`.

- [ ] **Step 2: Run** `go test ./internal/desktop/chart/scale/`. Expected: FAIL on the new tests.
- [ ] **Step 3: Implement** the formats and `countdown.go` (imports `tradecraft/internal/series` for `TF`; no cycle).
- [ ] **Step 4: Run** `go test ./internal/desktop/chart/scale/`. Expected: PASS.
- [ ] **Step 5: Commit**

```bash
git add internal/desktop/chart/scale
git commit -m "Add percent, indexed, volume and change formats and the bar-close countdown"
```

---

### Task 6: The dash helper

**Files:**
- Create: `internal/desktop/chart/dash/dash.go`, `internal/desktop/chart/dash/dash_test.go`

**Interfaces:**
- Produces:

```go
type Pattern []float64 // on, off, on, off … in device px; nil is solid
func Dashed(w float64) Pattern       // {2w, 2w}  LineStyle.Dashed (price line)
func LargeDashed(w float64) Pattern  // {6w, 6w}  LineStyle.LargeDashed (crosshair)
func Dotted(w float64) Pattern       // {w, w}
func SparseDotted(w float64) Pattern // {w, 4w}
type Pt struct{ X, Y float64 }
type Seg struct{ A, B Pt }
// Split cuts a→b into its "on" pieces, starting phase px into the pattern; it returns the
// phase at b so a polyline continues its pattern across vertices.
func Split(dst []Seg, a, b Pt, p Pattern, phase float64) ([]Seg, float64)
// Quad is the stroke of s with butt ends: four corners, counter-clockwise.
func Quad(s Seg, width float64) [4]Pt
```

Dash patterns are Lightweight Charts' `setLineStyle`. The Gio side (Task 9) fills all quads of one colour as one path; dashes along one line never overlap because every pattern's "off" length is > 0.

- [ ] **Step 1: Write the failing tests**

```go
func TestSplitHorizontal(t *testing.T) // (0,0)→(20,0) with {6,6}: [0,6] [12,18]; phase out 20 mod 12 == 8
func TestSplitDiagonal(t *testing.T)   // (0,0)→(30,40) length 50, {10,10}: 3 segments, each length 10, along the line
func TestSplitCarriesPhase(t *testing.T) // a polyline split piece by piece equals the same polyline split as one straight line when collinear
func TestSplitDegenerate(t *testing.T) // zero-length segment: no output, phase unchanged; nil pattern: one segment a→b
func TestQuad(t *testing.T)            // Quad({(0,0),(10,0)}, 2) == {(0,-1),(10,-1),(10,1),(0,1)}
func TestDashesNeverOverlap(t *testing.T) // for each preset at w 1 and 2, over a 1,000 px diagonal: consecutive segments are separated by ≥ the off length
```

- [ ] **Step 2: Run** `go test ./internal/desktop/chart/dash/`. Expected: FAIL.
- [ ] **Step 3: Implement** `dash.go`.
- [ ] **Step 4: Run** the same. Expected: PASS.
- [ ] **Step 5: Commit**

```bash
git add internal/desktop/chart/dash
git commit -m "Add a dash helper that splits any stroke into dash quads"
```

---

### Task 7: Theme tokens, Inter Medium and the chart's light and dark themes

**Files:**
- Create: `internal/desktop/theme/theme.go`, `internal/desktop/theme/theme_test.go`, `internal/desktop/chart/theme.go`, `internal/desktop/fonts/Inter-Medium.ttf`
- Modify: `internal/desktop/fonts/fonts.go`, `internal/desktop/fonts/fonts_test.go`, `internal/desktop/chart/chart.go` (move `Theme`, `Dark`, `Hex` out), `cmd/tradecraft-desktop/main.go` (`chart.Hex` → `theme.Hex`), `NOTICE` (Inter weights listed)

**Interfaces:**
- Produces:

```go
// package theme
type Tokens struct {
	Name string // "dark" or "light", as settings.theme
	Bg, Panel, Panel2, Border, Text, Muted, Accent, AccentSoft, Up, Down, Hover, Grid, Input, Scroll color.NRGBA
}
var Dark, Light Tokens
func ByName(name string) (Tokens, bool)
func Hex(s string) color.NRGBA        // moved from chart
func RGBA(r, g, b uint8, a float64) color.NRGBA // CSS rgba(); alpha rounded to nearest of 255

// package chart
type Theme struct {
	Tokens theme.Tokens
	Bg, Text, Muted, Border, Grid, Up, Down, Accent color.NRGBA
	Crosshair, CrosshairLabel color.NRGBA      // #9598a1, #131722 in both themes (LWC defaults)
	VolumeAlpha uint8                           // 0x73
	AreaTop, AreaBottom color.NRGBA             // rgba(41,98,255,0.35), rgba(41,98,255,0.02)
	BaseTopFill1, BaseTopFill2, BaseBotFill1, BaseBotFill2 color.NRGBA // rgba(8,153,129,0.25), (…,0.02), rgba(242,54,69,0.02), (…,0.25)
	Font        font.Font
	SmallWeight font.Weight // weight for text under 13 sp; font.Normal by default (Task 20's 1× check can raise it)
}
func ThemeFor(t theme.Tokens) Theme
var Dark, Light = ThemeFor(theme.Dark), ThemeFor(theme.Light)
```

Token values, verbatim from `web/css/app.css`: dark `--bg #131722`, `--panel #1e222d`, `--panel-2 #2a2e39`, `--border #2a2e39`, `--text #d1d4dc`, `--muted #787b86`, `--accent #2962ff`, `--accent-soft rgba(41,98,255,0.18)`, `--up #089981`, `--down #f23645`, `--hover #2a2e39`, `--grid rgba(42,46,57,0.6)`, `--input #131722`, `--scroll #363a45`; light `--bg #ffffff`, `--panel #f8f9fd`, `--panel-2 #eef0f6`, `--border #e0e3eb`, `--text #131722`, `--muted #6a6d78`, `--accent #2962ff`, `--accent-soft rgba(41,98,255,0.12)`, `--up #089981`, `--down #f23645`, `--hover #eef0f6`, `--grid rgba(224,227,235,0.7)`, `--input #ffffff`, `--scroll #c9cdd6`.

- [ ] **Step 1: Write the failing tests**

```go
// theme_test.go: the tokens are app.css's, so the two UIs can't drift apart.
func TestTokensMatchAppCSS(t *testing.T) // read ../../../web/css/app.css, parse the [data-theme="dark"] and [data-theme="light"] blocks, and for each token above compare to the field (hex exact; rgba alpha via RGBA's rounding)
func TestByName(t *testing.T)            // "dark", "light" found; "" and "blue" not
// fonts_test.go
func TestCollectionHasFourWeights(t *testing.T) // Normal, Medium, SemiBold, Bold, all Typeface "Inter"
```

- [ ] **Step 2: Run** `go test ./internal/desktop/theme/ ./internal/desktop/fonts/`. Expected: FAIL.
- [ ] **Step 3: Add** `Inter-Medium.ttf` from the Inter 4.1 release's static fonts (the same release as the three files already here; OFL.txt is unchanged), register it as `font.Medium`, write `theme.go` and `chart/theme.go`, and update callers.
- [ ] **Step 4: Run** `go test ./internal/desktop/... ./cmd/tradecraft-desktop/`. Expected: PASS (existing chart tests use `chart.Dark`, which now comes from `ThemeFor`).
- [ ] **Step 5: Commit**

```bash
git add internal/desktop/theme internal/desktop/fonts internal/desktop/chart cmd/tradecraft-desktop NOTICE
git commit -m "Add TradingView light and dark tokens from app.css and Inter Medium"
```

---

### Task 8: The 15 chart types and what each one displays

**Files:**
- Create: `internal/desktop/chart/types.go`, `internal/desktop/chart/display.go` (no Gio imports), `internal/desktop/chart/display_test.go`
- Modify: `internal/desktop/chart/chart.go` (`SetSeries`, `AppendBar`, `UpdateLastBar`, new `SetType`), `internal/desktop/chart/frame.go` (autoscale from the display)

**Interfaces:**
- Consumes: transforms (Task 2).
- Produces:

```go
type Type uint8
const ( Candles Type = iota; HollowCandles; Bars; HeikinAshi; Line; LineMarkers; StepLine; Area; Baseline; Columns; Renko; LineBreak; RangeBars; Kagi; PointFigure )
var Types = [15]Type{ /* in this order: web/js/chart.js CHART_TYPES */ }
func (t Type) ID() string   // "candles","hollow","bars","heikin","line","linemarkers","step","area","baseline","columns","renko","linebreak","range","kagi","pnf"
func (t Type) Name() string // "Candles","Hollow candles","Bars","Heikin Ashi","Line","Line with markers","Step line","Area","Baseline","Columns","Renko","Line break","Range bars","Kagi","Point & figure"
func ParseType(id string) (Type, bool)
func (t Type) PriceOnly() bool // Renko, LineBreak, Kagi, PointFigure: no volume (chart.js PRICE_ONLY)

type display struct {
	typ   Type
	bars  []series.Candle  // one per display bar; line types read Close
	times []int64          // bar times plus Data.Shift
	yang  []bool           // Kagi
	cols  []series.PFColumn // PointFigure
	box   float64          // Renko brick, range, Kagi reversal or P&F box; 0 otherwise
	base  float64          // Baseline: close of bar max(0, n−150), as chart.js
}
func buildDisplay(t Type, raw []series.Candle, shift int64) display
func (d *display) span(i int) (lo, hi float64) // what autoscale takes from bar i
func (d *display) up(i int) bool               // colour class
func DisplayBars(t Type, raw []series.Candle) []series.Candle // for callers computing overlays on what is shown

func (c *Chart) SetType(t Type) // rebuilds the display and resets the view, as chart.js render(true)
func (c *Chart) Type() Type
// Chart gains: ShowVolume bool (default true); dataVer uint64, bumped on every data or type change
```

`span`: OHLC family (candles, hollow, bars, Heikin Ashi, Renko, line break, range bars) low..high; line family (line, markers, step, area, baseline, Kagi) close..close; Columns `min(0, close)..max(0, close)` (a histogram's base is 0); P&F `lo − box/2 .. hi + box/2`. `up`: close ≥ open, except Hollow (close ≥ previous close; first bar close ≥ open) and Kagi (`yang[i]`). Volume shows when `ShowVolume && !typ.PriceOnly()`. `Data.Lines` are indexed by display bar; a line whose length differs from the display's bar count is skipped. Time weights and marks are built from `display.times`. `AppendBar`/`UpdateLastBar` on the raw bars: the four simple types extend the display incrementally as today; the transformed types rebuild it and call `View.SetBars(n)` with the new display length.

- [ ] **Step 1: Write the failing tests** in `display_test.go`:

```go
func TestTypesMatchChartJS(t *testing.T)   // 15 types, IDs and names in CHART_TYPES order; ParseType round-trips; PriceOnly exactly renko, linebreak, kagi, pnf
func TestDisplayPerType(t *testing.T)      // fixture's last 3,000 bars: Candles/Line/Area… len 3000; HeikinAshi equals series.HeikinAshi; Renko equals series.Renko; Kagi yang set; P&F cols set; Baseline base == bars[2850].Close
func TestSpanPerType(t *testing.T)         // Columns span of a close of 50 is 0..50; Line span is close..close; P&F span widens by half a box
func TestHollowColourUsesPreviousClose(t *testing.T) // close < open but above the previous close: up(i) true
func TestVolumeHiddenForPriceOnly(t *testing.T)      // compute() frame has no volume scale for Renko, LineBreak, Kagi, P&F; has one for RangeBars and HeikinAshi
func TestSetTypeResetsTheView(t *testing.T)          // pan back, SetType(Renko): first frame shows the last 160 display bars
func TestUpdatesOnTransformedTypesKeepTheView(t *testing.T) {
	// Review Focus 5. Renko on the fixture, panned 300 dp back. UpdateLastBar with a close
	// two boxes above the last brick adds bricks; the first visible bar's time is unchanged
	// and every time mark still has weight > 0. Same for AppendBar on Kagi.
}
```

- [ ] **Step 2: Run** `go test ./internal/desktop/chart/ -run 'Types|Display|Span|Hollow|Volume|SetType|Updates'`. Expected: FAIL.
- [ ] **Step 3: Implement** `types.go`, `display.go` and the `chart.go`/`frame.go` changes. `compute` autoscales over `display.span` for the strict visible range plus the overlays.
- [ ] **Step 4: Run** `go test ./internal/desktop/chart/`. Expected: PASS, old tests included.
- [ ] **Step 5: Commit**

```bash
git add internal/desktop/chart
git commit -m "Add the 15 chart types and build what each one displays"
```

---

### Task 9: Cached body ops and the per-frame overlay layer

**Files:**
- Create: `internal/desktop/chart/body.go`, `internal/desktop/chart/overlay.go`, `internal/desktop/chart/fill.go`, `internal/desktop/chart/body_test.go`
- Modify: `internal/desktop/chart/draw.go` (split: body parts to `body.go`, crosshair and tags to `overlay.go`, `fillRects`/dash helpers to `fill.go`), `internal/desktop/chart/frame.go`, `internal/desktop/chart/chart.go`

**Interfaces:**
- Consumes: `dash` (Task 6), `Theme` (Task 7), `display` (Task 8).
- Produces (unexported, used by every later rendering task):

```go
type bodyKey struct {
	data   uint64; view scale.View; size image.Point; ratio float32
	theme  Theme; typ Type; conv scale.Conv; inverted, auto bool; manual scale.Range
	volume bool; axisW int
}
// Chart gains: body op.Ops; bodyCall op.CallOp; bodyKey bodyKey; bodyOK bool
//              bodyBuilds, scaleBuilds int (counters for tests)
//              last frame; lastPre preKey (the bodyKey minus axisW) to reuse the frame on hover-only frames
func (c *Chart) drawBody(gtx layout.Context, f *frame)    // grid, volume, series, overlays' lines, price line, both axes' ticks and labels
func (c *Chart) drawOverlay(gtx layout.Context, f *frame) // crosshair lines and tags, last-price label (Task 16), legend (Task 17)
func fillQuads(ops *op.Ops, qs [][4]dash.Pt, col color.NRGBA)
func (c *Chart) dashedH(dst []rect, x0, x1, y, w int, p dash.Pattern) []rect // pixel-aligned dashes for horizontal lines; dashedV likewise
```

`Layout` order: input; if the pre-key matches, reuse last frame's scales and recompute only the hover fields, else `compute` (`scaleBuilds++`); if `bodyKey` changed, `c.body.Reset()`, record `drawBody` into `c.body` with `op.Record(&c.body)` (`bodyBuilds++`); add `c.bodyCall` to `gtx.Ops`; `drawOverlay` into `gtx.Ops`. Input ops (`event.Op`, cursors) are never inside the cached macro. The crosshair uses `dash.LargeDashed(lw)`, the price line `dash.Dashed(lw)`, as the spike does.

- [ ] **Step 1: Write the failing tests** in `body_test.go`:

```go
func TestHoverReusesTheBody(t *testing.T) {
	c := testChart(); var r input.Router; var ops op.Ops
	layoutFrame(c, &r, &ops)
	b, s := c.bodyBuilds, c.scaleBuilds
	for x := float32(100); x < 1000; x += 100 {
		r.Queue(pointer.Event{Kind: pointer.Move, Source: pointer.Mouse, Position: win(x, 300)})
		layoutFrame(c, &r, &ops)
	}
	if c.bodyBuilds != b || c.scaleBuilds != s { t.Fatalf("hover rebuilt: body %d→%d scales %d→%d", b, c.bodyBuilds, s, c.scaleBuilds) }
}
func TestBodyRebuildsOnChange(t *testing.T)          // each of Pan, SetType, Theme = Light, AppendBar, SetSeries: bodyBuilds +1
func TestBodyRebuildsOnScaleAndSize(t *testing.T)    // Review Focus 4: PxPerDp 2→1 rebuilds; size 1600×1000→1200×800 rebuilds; 15×15 px draws only the background and doesn't panic
func TestOverlayFollowsHoverWithoutRebuild(t *testing.T) // after a Move, compute's hover index changes while bodyBuilds stays
```

- [ ] **Step 2: Run** `go test ./internal/desktop/chart/ -run 'Hover|Body|Overlay'`. Expected: FAIL (no counters).
- [ ] **Step 3: Implement** the split and the cache.
- [ ] **Step 4: Run** `go test ./internal/desktop/chart/ ./cmd/tradecraft-desktop/`. Expected: PASS.
- [ ] **Step 5: Commit**

```bash
git add internal/desktop/chart
git commit -m "Cache the chart body's ops and draw the crosshair and legend per frame"
```

---

### Task 10: Headless rendering, golden comparison and CI

**Files:**
- Create: `internal/desktop/chart/imgdiff_test.go` (no build tag), `internal/desktop/chart/golden_test.go` (`//go:build golden`), `internal/desktop/chart/testdata/golden/candles-{dark,light}-{1,2}x.png`, `build/golden/Dockerfile`, `build/golden/run.sh`, `.github/workflows/desktop.yml`
- Modify: `.gitignore` (`/build/golden/out/`)

**Interfaces:**
- Consumes: `fixture.Load` (Task 1), `chart.Dark`/`Light` (Task 7), the body/overlay split (Task 9).
- Produces (test-only, used by Tasks 11 to 18):

```go
func diffImages(want, got *image.RGBA, tol uint8) (bad int, diff *image.RGBA) // a pixel is bad when any channel differs by more than tol
const goldenTol = 2          // 2/255
const goldenMaxBad = 0.001   // 0.1% of pixels
var goldenSize = image.Pt(1000, 600) // dp
type goldenCase struct { Name string; Type Type; Theme Theme; Scale float32; Conv scale.Conv; Inverted bool }
func goldenChart(gc goldenCase) *Chart // fixture, Symbol/Tf/Provider from the fixture package, Shift 0, Time{TimeVisible: true}; clock = last bar time + 20 min (countdown "40:00"); hover at 60%, 40% of the plot
func renderChart(t *testing.T, c *Chart, size image.Point, scale float32) *image.RGBA // two layouts (view, then hover), then headless.NewWindow, Frame, Screenshot
func checkGolden(t *testing.T, name string, got *image.RGBA)
// flags: -update (write testdata/golden/<name>.png), -golden-local (any OS: write PNGs to $GOLDEN_OUT and don't compare),
//        -golden-types ids (with -golden-local: render these type IDs in both themes and scales instead of the committed cases)
```

Golden file names: `<type id>-<theme>-<scale>x.png`, plus `candles-dark-2x-<log|percent|indexed|inverted>.png` (Task 18). On a mismatch `checkGolden` writes `<name>.actual.png` and `<name>.diff.png` (bad pixels red on a dimmed copy) into `$GOLDEN_OUT` (default `build/golden/out`). Outside linux/amd64 and without `-golden-local`, `TestGolden` skips.

The fixed platform: `build/golden/Dockerfile` is `FROM golang:1.27.1-trixie` pinned by digest, with `pkg-config libegl1-mesa-dev libgles2-mesa-dev libx11-dev libxkbcommon-x11-dev libx11-xcb-dev libwayland-dev libxcursor-dev libxfixes-dev`, `ENV EGL_PLATFORM=surfaceless LIBGL_ALWAYS_SOFTWARE=1`. Build tags `golden,novulkan` keep Gio's headless window on EGL (llvmpipe). `run.sh [-update] [-run regexp]` builds the image with `--platform linux/amd64` (so an Apple Silicon Mac produces the same pixels under emulation) and runs `go test -tags golden,novulkan ./internal/desktop/chart -run TestGolden` with the repo mounted.

`desktop.yml` jobs, all `ubuntu-24.04`:
- `test`: `actions/setup-go` with `go-version-file: go.mod`, `actions/setup-node` 22, apt Gio's Linux build deps (the Dockerfile's list plus `libvulkan-dev`); `go vet` and `go test` on `./internal/series/... ./internal/desktop/... ./cmd/tradecraft-desktop/...`; the Gio-free check `test -z "$(go list -deps ./internal/series ./internal/desktop/chart/scale ./internal/desktop/chart/dash ./internal/desktop/theme ./internal/desktop/chart/fixture | grep '^gioui.org')"`.
- `golden`: `build/golden/run.sh`; on failure upload `build/golden/out` as artifact `golden-diff`.
- `golden-update` (`workflow_dispatch` only): `build/golden/run.sh -update`; upload `internal/desktop/chart/testdata/golden` as artifact `goldens`.
- `perf` is added in Task 19.

Until Task 18 the committed cases are candles only. A later task that changes how candles look (Tasks 16 and 17 do) regenerates those four with `build/golden/run.sh -update` and commits them with its change, so the `golden` job stays green on every commit.

Golden review: a PR that changes goldens commits the new PNGs; GitHub's image diff shows old and new side by side, and the `golden-diff` artifact shows the pixels that moved. New goldens come from `run.sh -update` or the `golden-update` artifact, never from macOS.

- [ ] **Step 1: Write the failing test** for the comparison, in `imgdiff_test.go`:

```go
func TestDiffImages(t *testing.T) {
	a := image.NewRGBA(image.Rect(0, 0, 100, 100)); b := image.NewRGBA(a.Rect)
	b.Pix[0] = 2 // within tolerance
	if bad, _ := diffImages(a, b, 2); bad != 0 { t.Fatal(bad) }
	b.Pix[4] = 3 // one pixel off by 3
	if bad, _ := diffImages(a, b, 2); bad != 1 { t.Fatal(bad) }
}
```

- [ ] **Step 2: Run** `go test ./internal/desktop/chart/ -run TestDiffImages`. Expected: FAIL. Then implement `diffImages`; expected PASS.
- [ ] **Step 3: Write** `golden_test.go` with `TestGolden` over `candles` × {Dark, Light} × {1, 2}, and a `TestHeadlessSmoke` that renders a 64×64 solid `#2962ff` frame and checks every pixel.
- [ ] **Step 4: Check the platform:** `build/golden/run.sh -run TestHeadlessSmoke`. Expected: PASS. If `headless.NewWindow` fails under `EGL_PLATFORM=surfaceless`, run the tests under `xvfb-run -a` in the image instead, and record which one works in the Dockerfile's comment.
- [ ] **Step 5: Look at candles locally:** `go test -tags golden ./internal/desktop/chart -run TestGolden -golden-local` on the Mac (Metal), open the PNGs in `build/golden/out`, compare with the browser UI at the same symbol and timeframe.
- [ ] **Step 6: Generate the goldens:** `build/golden/run.sh -update`, then `build/golden/run.sh`. Expected: PASS twice in a row (rendering is deterministic).
- [ ] **Step 7: Commit**

```bash
git add internal/desktop/chart build/golden .github/workflows/desktop.yml .gitignore
git commit -m "Render the chart headlessly, compare golden images and add the desktop CI"
```

---

### Task 11: OHLC renderers (candles, hollow candles, bars, Heikin Ashi, Renko, line break, range bars)

**Files:**
- Create: `internal/desktop/chart/render_ohlc.go`, `internal/desktop/chart/render_ohlc_test.go`
- Modify: `internal/desktop/chart/body.go` (dispatch by type), `internal/desktop/chart/draw.go` (the spike's `candles` moves here)

**Interfaces:**
- Consumes: `display` (Task 8), `fillRects` (Task 9), `scale.CandleWidths`.
- Produces:

```go
func (c *Chart) candleRects(f *frame, body, border, wick bool) // fills c.batch.up/down (bodies and wicks) and c.batch.upBorder/downBorder
func (c *Chart) ohlcBarRects(f *frame)                          // Bars: vertical bar plus open tick left, close tick right
func hollowRects(dst []rect, body rect, bw int) []rect          // the four sides of a body as non-overlapping rects
```

Port from Lightweight Charts v5.2.1 `src/renderers/candlesticks-renderer.ts` (border width, hollow body = fill transparent with border, `_drawWicks`, `_drawBorder`, `_drawCandles`) and `src/renderers/bars-renderer.ts` (bar width from `optimalBarWidth`, `thinBars: true`, open and close tick lengths). Candles, Heikin Ashi, Renko, line break and range bars use the candle path with `borderVisible: false`, wicks on (chart.js defaults). Hollow: border on; hollow when close ≥ open (body as four border rects from `hollowRects`), filled otherwise; colour from `display.up`. Below one device pixel per bar the spike's column merging stays.

- [ ] **Step 1: Write the failing tests**

```go
func TestHollowRectsDontOverlap(t *testing.T)   // body {0,0,10,20}, bw 1: four rects, pairwise disjoint, union is the 1-px frame
func TestHollowCandleKinds(t *testing.T)        // four bars covering hollow/filled × up/down: the right batch gets each
func TestBarsTicks(t *testing.T)                // spacing 12 dp at 2×: open tick ends at the bar's left edge, close tick starts at its right; widths per bars-renderer
func TestOHLCFamilyDrawsOnlyVisibleBars(t *testing.T) // for each OHLC type: rect count ≤ 3·(dhi−dlo+1)+…; nothing left of dlo or right of dhi
```

- [ ] **Step 2: Run** `go test ./internal/desktop/chart/ -run 'Hollow|BarsTicks|OHLCFamily'`. Expected: FAIL.
- [ ] **Step 3: Implement.**
- [ ] **Step 4: Run** `go test ./internal/desktop/chart/`. Expected: PASS.
- [ ] **Step 5: Look:** `go test -tags golden ./internal/desktop/chart -run TestGolden -golden-local -golden-types candles,hollow,bars,heikin,renko,linebreak,range`; open the PNGs in `build/golden/out` beside the browser UI (and TradingView for hollow candles).
- [ ] **Step 6: Commit**

```bash
git add internal/desktop/chart
git commit -m "Draw candles, hollow candles, bars, Heikin Ashi, Renko, line break and range bars"
```

---

### Task 12: Line-family renderers (line, line with markers, step line, Kagi, area, baseline, columns)

**Files:**
- Create: `internal/desktop/chart/render_line.go`, `internal/desktop/chart/render_line_test.go`
- Modify: `internal/desktop/chart/body.go`

**Interfaces:**
- Consumes: `display`, `Theme` (Accent, Area*, Base*), `scale.HistogramColumns`.
- Produces:

```go
func linePoints(dst []f32.Point, f *frame, d *display, step bool) []f32.Point // device px; step inserts (x[i+1], y[i]) before each point
func markerGroups(n int, spacingPx, diameterPx float64) int                    // how many paths keep markers from overlapping
func splitAtBase(pts []f32.Point, baseY float32) (above, below [][]f32.Point) // closed polygons between the line and baseY
```

Values from `web/js/chart.js`: Line, markers and step: `Accent`, width 2 dp; step uses LWC `LineType.WithSteps` (horizontal to the next x, then vertical). Kagi: step line, width 2, each segment in the colour of the point it starts from (`yang` → Up, else Down), one path per colour. Area: line `Accent` width 2, fill to the pane bottom with a vertical gradient `AreaTop` → `AreaBottom` (`paint.LinearGradientOp`), per `src/renderers/area-renderer-base.ts`. Baseline: base = `display.base`; line width 3 (LWC default; chart.js sets none), Up above and Down below; fills `BaseTopFill1`→`BaseTopFill2` from the top down to the base and `BaseBotFill1`→`BaseBotFill2` from the base down, per `src/renderers/baseline-renderer-area.ts` and `baseline-renderer-line.ts`. Columns: histogram of close from 0, Up when close ≥ open, using `HistogramColumns`. Markers: radius from `src/renderers/line-renderer-base.ts` (`pointMarkersRadius` default), drawn as filled circles. Crosshair marker (radius 4, border 2 in `Bg`, fill = line colour) is drawn in the overlay for line, markers, step, area, baseline and Kagi (LWC `crosshairMarkerVisible`).

Markers overlap when zoomed out, and overlapping shapes can't share a path. `markerGroups` returns `k = max(1, ceil((diameterPx + 1) / spacingPx))`; marker `i` goes into path `i mod k`, so markers in one path are at least one pixel apart. Baseline polygons are split where the line crosses `baseY` (linear interpolation), so each polygon is simple and above and below never share a path.

- [ ] **Step 1: Write the failing tests**

```go
func TestStepPoints(t *testing.T)       // values 1,2,3 at x 10,20,30: points (10,y1)(20,y1)(20,y2)(30,y2)(30,y3)
func TestKagiSegmentColours(t *testing.T) // yang true,false,true: segment 0 Up, 1 Down
func TestMarkerGroups(t *testing.T)     // markerGroups(n, 12, 6) == 1; (n, 1, 6) == 7; (n, 0.5, 6) == 14
func TestSplitAtBase(t *testing.T)      // a line crossing the base twice: 2 polygons above, 1 below, crossing x interpolated exactly
func TestColumnsFromZero(t *testing.T)  // every column's bottom is y(0)
func TestLineFamilySkipsNaN(t *testing.T) // a NaN close breaks the line into two subpaths, no NaN coordinates emitted
```

- [ ] **Step 2: Run** `go test ./internal/desktop/chart/ -run 'Step|Kagi|Marker|SplitAt|Columns|LineFamily'`. Expected: FAIL.
- [ ] **Step 3: Implement.**
- [ ] **Step 4: Run** `go test ./internal/desktop/chart/`. Expected: PASS.
- [ ] **Step 5: Look:** `go test -tags golden ./internal/desktop/chart -run TestGolden -golden-local -golden-types line,linemarkers,step,kagi,area,baseline,columns`; compare with the browser UI.
- [ ] **Step 6: Commit**

```bash
git add internal/desktop/chart
git commit -m "Draw line, line with markers, step line, Kagi, area, baseline and columns"
```

---

### Task 13: Point & figure renderer

**Files:**
- Create: `internal/desktop/chart/render_pnf.go`, `internal/desktop/chart/render_pnf_test.go`
- Modify: `internal/desktop/chart/body.go`

**Interfaces:**
- Consumes: `display.cols`, `display.box`, `scale.CandleWidths`, `dash.Quad`.
- Produces: `func pfCells(dst []pfCell, f *frame, d *display) []pfCell` with `type pfCell struct{ r rect; up bool }`, one per box: centred on the column's x, width = the candle body width, height = `|Y(p+box/2) − Y(p−box/2)|` for box prices `lo, lo+box, …, hi`.

Drawing (TradingView's look): an X is two diagonals of its cell inset by one line width, in Up; an O is an ellipse ring inset by one line width, in Down. Line width `max(1, round(PxPerDp))`. All `╲` strokes go in one path, all `╱` in another (the two diagonals of one X cross, so they can't share a path); O rings are inset so neighbours never touch and share one path. A cell under 3 device px in either dimension is filled as a rect instead.

- [ ] **Step 1: Write the failing tests**

```go
func TestPFCells(t *testing.T)        // one X column lo 10 hi 14 box 1: 5 cells, stacked without gaps, top cell centred on y(14)
func TestPFTinyCellsAreRects(t *testing.T) // zoomed fully out: cells under 3 px take the rect path
```

- [ ] **Step 2: Run** `go test ./internal/desktop/chart/ -run PF`. Expected: FAIL.
- [ ] **Step 3: Implement.**
- [ ] **Step 4: Run** `go test ./internal/desktop/chart/`. Expected: PASS.
- [ ] **Step 5: Look:** `go test -tags golden ./internal/desktop/chart -run TestGolden -golden-local -golden-types pnf`; compare with TradingView's P&F on BTCUSDT 1h.
- [ ] **Step 6: Commit**

```bash
git add internal/desktop/chart
git commit -m "Draw point & figure as X and O boxes"
```

---

### Task 14: Scale modes in the chart, with ⌥L, ⌥P and ⌥I

**Files:**
- Modify: `internal/desktop/chart/chart.go`, `internal/desktop/chart/frame.go`, `internal/desktop/chart/body.go`, `internal/desktop/chart/overlay.go`, `internal/desktop/chart/input.go`
- Create: `internal/desktop/chart/modes_test.go`

**Interfaces:**
- Consumes: `scale.Conv`, `NewPriceScaleIn`, `ManualPriceScale` (Task 3).
- Produces:

```go
func (c *Chart) SetMode(m scale.Mode)   // turns Auto back on
func (c *Chart) Mode() scale.Mode
func (c *Chart) SetInverted(on bool)
func (c *Chart) Inverted() bool
func (c *Chart) SetAutoScale(on bool)   // off freezes the current range
func (c *Chart) AutoScale() bool
// Chart gains: manual *scale.Range (nil when Auto)
```

`compute`: Percent and Indexed base = close of the first display bar in `View.Strict()` (clamped to the data), LWC's `firstValue`; Log formula from the raw autoscaled price range. Overlay lines and the volume scale: overlays convert with the same `Conv`; volume stays Normal. Every price label (ticks, last-price label, crosshair tag) uses `Conv.Label`. Keys, registered with `key.Filter{Name: …, Required: key.ModAlt}` (no focus needed): `⌥L` toggles Log, `⌥P` toggles Percent, `⌥I` toggles inverted. Toggling off returns to Normal.

- [ ] **Step 1: Write the failing tests**

```go
func TestAltKeysSwitchModes(t *testing.T) {
	c := testChart(); var r input.Router; var ops op.Ops
	layoutFrame(c, &r, &ops)
	press := func(n key.Name) { r.Queue(key.Event{Name: n, Modifiers: key.ModAlt, State: key.Press}); layoutFrame(c, &r, &ops) }
	press("L"); if c.Mode() != scale.Log { t.Fatal("⌥L") }
	press("P"); if c.Mode() != scale.Percent { t.Fatal("⌥P") }
	press("P"); if c.Mode() != scale.Normal { t.Fatal("⌥P again") }
	press("I"); if !c.Inverted() { t.Fatal("⌥I") }
}
func TestPercentBaseIsFirstVisibleClose(t *testing.T) // after Pan, base == display.bars[max(lo,0)].Close; the tick at that price is labelled "0.00%"
func TestAutoOffFreezesTheRange(t *testing.T)         // SetAutoScale(false), Pan 300: ps.Range() unchanged
func TestLogScaleWithZeroPricesDraws(t *testing.T)    // Review Focus 2: bars at 0 and −1, Log: a frame with finite ticks, no panic
func TestPercentWithZeroBaseDraws(t *testing.T)       // Review Focus 3: first visible close 0, Percent: falls back to Normal labels this frame
func TestModeChangesRebuildTheBody(t *testing.T)      // SetMode, SetInverted: bodyBuilds +1 each
```

- [ ] **Step 2: Run** `go test ./internal/desktop/chart/ -run 'Alt|PercentBase|AutoOff|LogScale|PercentWith|ModeChanges'`. Expected: FAIL.
- [ ] **Step 3: Implement.**
- [ ] **Step 4: Run** `go test ./internal/desktop/chart/`. Expected: PASS.
- [ ] **Step 5: Commit**

```bash
git add internal/desktop/chart
git commit -m "Wire log, percent, indexed and inverted scales into the chart"
```

---

### Task 15: Axis drag, double-click reset, ⌥R and Ctrl+wheel

**Files:**
- Modify: `internal/desktop/chart/input.go`, `internal/desktop/chart/input_test.go`, `internal/desktop/chart/chart.go`

**Interfaces:**
- Consumes: `PriceDragCoeff`, `Range.ScaleAroundCenter`, `PriceScale.ScrollRange`, `View.Stretch`, `View.RestoreDefault` (Task 4).
- Produces:

```go
func (c *Chart) ResetView() // ⌥R: View.Reset() (last 160 bars, 8 bars of space) and Auto on
// Chart gains three input tags: the plot (c), the price axis (&c.priceAxis), the time axis (&c.timeAxis)
// and drag state: axisDrag {kind; start scale.Range or scale.View; startPos f32.Point}; lastPress {tag; at time.Duration; pos f32.Point}
```

Behaviour (Lightweight Charts' handlers, which the browser uses): price axis area (right of the plot, plot height) has `pointer.CursorNorthSouthResize`; dragging stretches the price range around its centre with `PriceDragCoeff` from the range at press, and turns Auto off; disabled in Percent and Indexed, as LWC's `startScale` is. Time axis area (below the plot) has `pointer.CursorEastWestResize`; dragging calls `View.Stretch`. Double-click (second press within 500 ms and 4 dp of the first) on the price axis sets Auto on; on the time axis calls `View.RestoreDefault`. Dragging the plot pans time as today and, when Auto is off, also scrolls the price range (`ScrollRange`). `⌥R` calls `ResetView`. Ctrl + vertical scroll zooms at the pointer like any vertical scroll (a Windows precision-touchpad pinch arrives this way); the existing Shift + wheel pan stays.

- [ ] **Step 1: Write the failing tests** (device px at 2×, chart at y = `top`, as the existing input tests):

```go
func TestPriceAxisDragStretchesAndTurnsAutoOff(t *testing.T) // press on the axis at y 500, drag to 400: range narrower by PriceDragCoeff(h, 250, 200) around the same centre; AutoScale() false
func TestPriceAxisDoubleClickRestoresAuto(t *testing.T)      // two presses 100 ms apart: AutoScale() true; 600 ms apart: still false
func TestTimeAxisDragStretches(t *testing.T)                 // press at x 1000, drag to 800: Spacing × (W−400 dp)/(W−500 dp); RightOffset unchanged
func TestTimeAxisDoubleClickRestoresDefault(t *testing.T)    // Spacing 6, RightOffset 8
func TestPlotDragScrollsPriceWhenAutoIsOff(t *testing.T)     // the price under the pointer at press is under it after a vertical drag
func TestAltRResetsTheView(t *testing.T)                     // after Pan, Zoom and an axis drag: visible = last 160 bars, AutoScale() true
func TestCtrlWheelZoomsAtThePointer(t *testing.T)            // Scroll{0,-120} with ModCtrl: spacing grows by WheelScale(scrollToCSS(-120,2))/10; bar under the pointer stays
func TestPriceAxisDragDisabledInPercent(t *testing.T)        // Percent mode: drag on the axis leaves the range and Auto unchanged
```

- [ ] **Step 2: Run** `go test ./internal/desktop/chart/ -run 'PriceAxis|TimeAxis|PlotDrag|AltR|CtrlWheel'`. Expected: FAIL.
- [ ] **Step 3: Implement.**
- [ ] **Step 4: Run** `go test ./internal/desktop/chart/`. Expected: PASS.
- [ ] **Step 5: Commit**

```bash
git add internal/desktop/chart
git commit -m "Stretch and reset the axes, add Alt+R, and zoom on Ctrl+wheel"
```

---

### Task 16: Last-price label with countdown, volume label, crosshair marker

**Files:**
- Create: `internal/desktop/chart/lastprice.go`, `internal/desktop/chart/lastprice_test.go`
- Modify: `internal/desktop/chart/overlay.go`, `internal/desktop/chart/frame.go` (`priceAxisWidth`), `internal/desktop/chart/chart.go`

**Interfaces:**
- Consumes: `scale.Countdown`, `scale.FormatVolume`, `Conv.Label`.
- Produces:

```go
func (c *Chart) SetClock(now func() time.Time) // default time.Now; goldens and tests fix it
func (c *Chart) lastPrice(gtx layout.Context, f *frame)   // label, countdown row, volume label
func (c *Chart) countdown(f *frame) (string, bool)        // only when f.tagIdx is the last display bar and the raw last bar is open
```

The label keeps the spike's rules (last visible bar's close, that bar's colour, dashed price line on the last bar in the body). With a countdown, the label grows a second row of the same height below the price row, same background, same text colour, and the price row stays centred on the price. While a countdown shows, the overlay schedules the next frame with `gtx.Execute(op.InvalidateCmd{At: next whole second of gtx.Now})`; with none it schedules nothing. The volume label: `FormatVolume` of the last visible bar's volume, on the price axis at that bar's volume height, background in that bar's Up/Down colour, only when volume shows. `priceAxisWidth` includes the countdown and volume label texts.

- [ ] **Step 1: Write the failing tests**

```go
func TestCountdownShowsWhileTheBarIsOpen(t *testing.T) {
	c := testChart() // 1h bars
	last := c.data.Bars[len(c.data.Bars)-1].Time
	c.SetClock(func() time.Time { return time.Unix(last+20*60, 0) })
	var r input.Router; var ops op.Ops
	layoutFrame(c, &r, &ops)
	f, _ := c.compute(c.gtx())
	if s, ok := c.countdown(&f); !ok || s != "40:00" { t.Fatal(s) }
	if _, ok := r.WakeupTime(); !ok { t.Fatal("no redraw scheduled") }
}
func TestNoCountdownNoWakeup(t *testing.T)        // clock past the close: no countdown, r.WakeupTime() reports none
func TestNoCountdownWhenScrolledBack(t *testing.T) // Pan so the last bar is off screen: none
func TestAxisFitsCountdownAndVolume(t *testing.T)  // axisW ≥ textInset + widest of the price, countdown and volume texts + axisPadInner
```

- [ ] **Step 2: Run** `go test ./internal/desktop/chart/ -run 'Countdown|NoCountdown|AxisFits'`. Expected: FAIL.
- [ ] **Step 3: Implement**, plus the crosshair marker from Task 12 in the overlay.
- [ ] **Step 4: Run** `go test ./internal/desktop/chart/`. Expected: PASS.
- [ ] **Step 5: Regenerate the candles goldens** (the countdown and volume label now show): `build/golden/run.sh -update`, then `build/golden/run.sh`. Expected: PASS.
- [ ] **Step 6: Commit**

```bash
git add internal/desktop/chart
git commit -m "Add the bar-close countdown under the last price and the volume label"
```

---

### Task 17: The legend (spec section 4)

**Files:**
- Create: `internal/desktop/chart/legend.go`, `internal/desktop/chart/legend_test.go`
- Modify: `internal/desktop/chart/draw.go` (remove the spike's `legend`), `internal/desktop/chart/overlay.go`

**Interfaces:**
- Consumes: `FormatChange`, `FormatVolume`, `VolumeUnit` (Task 5).
- Produces:

```go
type legendRow struct { parts []legendPart }
type legendPart struct { text string; col color.NRGBA; size unit.Sp; weight font.Weight; gapAfter unit.Dp }
func (c *Chart) legendRows(i int) []legendRow // pure layout data, tested without drawing
func (c *Chart) legend(gtx layout.Context, f *frame)
```

Rows, at x 8 dp, y 6 dp, 20 dp each (`web/css/app.css` `.legend`): (1) `BTCUSDT · 1h · Binance` in `Text`, 13 sp SemiBold; (2) `O` `H` `L` `C` letters in `Text`, 12 sp, 2 dp before each value, values and `FormatChange` in Up or Down by the change from the previous bar's close (`Text` on the first bar), 6 dp between groups; (3) when volume shows, `Vol · <VolumeUnit>` in `Text` (just `Vol` when the unit is empty) then `FormatVolume` in the bar's Up/Down colour; (4) one row per overlay line as today. The hovered bar, or the last bar when the pointer is off the chart. Text under 13 sp uses `Theme.SmallWeight`.

- [ ] **Step 1: Write the failing tests**

```go
func TestLegendRows(t *testing.T) {
	// two bars, prev close 60,013.02, this bar O60013.02 H61500 L40832.87 C46694.97 V470820
	rows := c.legendRows(1)
	// row 0 text: "BTCUSDT · 1W · Binance"
	// row 1 texts: "O","60,013.02","H","61,500.00","L","40,832.87","C","46,694.97","−13,318.05 (−22.19%)"; values in Down
	// row 2 texts: "Vol · BTC","470.82 K"
}
func TestLegendFirstBarHasNoChange(t *testing.T) // i == 0: no change part, values in Text
func TestLegendNoVolumeRowForPriceOnly(t *testing.T) // Renko: 2 rows
```

- [ ] **Step 2: Run** `go test ./internal/desktop/chart/ -run Legend`. Expected: FAIL.
- [ ] **Step 3: Implement.**
- [ ] **Step 4: Run** `go test ./internal/desktop/chart/`. Expected: PASS.
- [ ] **Step 5: Regenerate the candles goldens:** `build/golden/run.sh -update`, then `build/golden/run.sh`. Expected: PASS.
- [ ] **Step 6: Commit**

```bash
git add internal/desktop/chart
git commit -m "Lay the legend out as TradingView's: title, OHLC with change, volume"
```

---

### Task 18: Golden images for every type, theme and scale

**Files:**
- Modify: `internal/desktop/chart/golden_test.go`
- Create: `internal/desktop/chart/testdata/golden/*.png` (64 files)

**Interfaces:**
- Consumes: `goldenCase`, `goldenChart`, `renderChart`, `checkGolden` (Task 10); every renderer.

- [ ] **Step 1: Set the case list:** all 15 `Types` × {Dark, Light} × {1, 2} (60), plus Candles, Dark, 2× in Log, Percent, Indexed and Inverted (4). Names per Task 10.
- [ ] **Step 2: Render locally** with `-golden-local` and review all 64 against the browser UI (and TradingView for the departures table). Fix renderers, not goldens.
- [ ] **Step 3: Generate:** `build/golden/run.sh -update`. Expected: 64 PNGs, about 6 to 10 MB together.
- [ ] **Step 4: Verify:** `build/golden/run.sh`. Expected: PASS. Then `GOLDEN_OUT=/tmp/x build/golden/run.sh` after nudging one candle colour by 3/255 in a scratch edit: Expected FAIL with `.actual.png` and `.diff.png` written; revert the edit.
- [ ] **Step 5: Commit**

```bash
git add internal/desktop/chart/golden_test.go internal/desktop/chart/testdata/golden
git commit -m "Add golden images for all 15 chart types in both themes at 1x and 2x"
```

---

### Task 19: Op-build budget test, CI perf gate, paths vs rects

**Files:**
- Create: `internal/desktop/chart/perf_test.go`
- Modify: `.github/workflows/desktop.yml` (job `perf`)

**Interfaces:**
- Consumes: `fixture.Load`, `Chart.SetType`, `Chart.BatchPaths`.
- Produces:

```go
func (c *Chart) SetLogicalRange(from, to float64) // exported for the benchmark and cmd: View.SetLogicalRange after the first layout
var budgets = map[string]map[bool]time.Duration{ // env → candles? → p99 bound
	"ci":  {true: 3000 * time.Microsecond, false: 6000 * time.Microsecond},
	"mac": {true: 1500 * time.Microsecond, false: 3000 * time.Microsecond},
}
func TestOpBuildBudget(t *testing.T)        // skips unless TRADECRAFT_PERF_BUDGET is "ci" or "mac"
func BenchmarkLayoutPanning(b *testing.B)   // sub-benchmarks per type ID, plus "candles-rects" with BatchPaths false
```

Method: a 1280×832 dp chart at `PxPerDp` 2 (the spike's window on the reference Mac), the whole fixture, `SetLogicalRange(n−1280, n−1)` so about 1,280 bars show, crosshair on. Each frame pans by +1 dp then −1 dp alternately and moves the pointer by 7 dp, so every frame rebuilds the body (the panning case). 100 warm-up frames, then 2,000 timed `Layout` calls; p99 is the 1,980th of the sorted durations. The `perf` CI job runs `TRADECRAFT_PERF_BUDGET=ci go test ./internal/desktop/chart -run TestOpBuildBudget -count=1 -v` and prints each type's p50/p95/p99.

- [ ] **Step 1: Write** `TestOpBuildBudget` and `BenchmarkLayoutPanning`.
- [ ] **Step 2: Run** `TRADECRAFT_PERF_BUDGET=mac go test ./internal/desktop/chart -run TestOpBuildBudget -count=1 -v` on the reference Mac. Expected: PASS for all 15 types. A failure is a renderer to optimise (fewer allocations, reused buffers in `c.batch`, cached shaped labels), not a bound to raise.
- [ ] **Step 3: Run** `go test ./internal/desktop/chart -bench LayoutPanning -run '^$' -benchtime 2000x` and note `candles` against `candles-rects` for Task 21.
- [ ] **Step 4: Add** the `perf` job; push the branch and check it passes on the runner.
- [ ] **Step 5: Commit**

```bash
git add internal/desktop/chart/perf_test.go internal/desktop/chart/chart.go .github/workflows/desktop.yml
git commit -m "Gate op-build time per chart type and benchmark paths against rects"
```

---

### Task 20: The bare window: flags, dev keys, measurement hooks, text check aids

**Files:**
- Modify: `cmd/tradecraft-desktop/main.go`, `cmd/tradecraft-desktop/diag.go`, `cmd/tradecraft-desktop/loader_test.go`
- Create: `cmd/tradecraft-desktop/perf.sh`, `cmd/tradecraft-desktop/flags_test.go`

**Interfaces:**
- Consumes: `fixture.LoadFile`, `chart.ParseType`, `theme.ByName`, `chart.ThemeFor`, `SetMode`, `SetInverted`, `SetLogicalRange`, `DisplayBars`.
- Produces (flags):

| Flag | Meaning |
|---|---|
| `-fixture path` | load bars from a fixture file instead of the network (symbol BINANCE:BTCUSDT, 1h) |
| `-type id` | chart type, `candles` by default |
| `-theme dark\|light` | theme, `dark` by default |
| `-scale normal\|log\|percent\|indexed`, `-inverted` | price scale |
| `-volume=false` | hide volume |
| `-bench-bars N` | with `-bench`: show N bars and pan only, no zoom |
| `-bench-hold d` | with `-bench`: after the benchmark, stop moving, print `BENCH hold` after d, exit |
| `-idle d` | after the first chart frame plus 20 s, measure CPU (`getrusage`) and frames over d, print `IDLE cpu=…ms frames=…`, exit |
| `-small-text-weight regular\|medium\|semibold` | `Theme.SmallWeight` for the 1× text check |
| `-specimen` | draw a card over the chart with "The quick brown fox 0123456789" at 11, 12, 13 and 14 sp in Regular, Medium and SemiBold, `--panel` background, the sizes 1b's dialogs use |

Dev keys in the bare window only (1b replaces them): `T` next chart type, `Shift+T` previous, `K` toggles the theme. The window's EMA 21 overlay is computed on `chart.DisplayBars(type, bars)` and recomputed on a type change. `perf.sh` (macOS) builds the binary once and runs, for the fixture: idle (`-idle 10s`, footprint by `footprint -p` at 20 s and 30 s); panning at 1,280 bars per type (`-bench 15s -bench-bars 1280 -bench-hold 30s`, footprint sampled each second); fully zoomed out (`-bench 15s -bench-zoomed-out`); each of the panning runs again with `-rects`. It prints one markdown table with build p99, frame p99, fps, peak footprint, footprint 30 s after panning stopped, and idle CPU. Parse the total from `footprint -p` as the spike did; check its output once and keep the parser to that format.

- [ ] **Step 1: Write the failing test** `TestFlagsBuildTheChart`: parsing `-type renko -theme light -scale log -inverted` gives a chart with those settings; an unknown `-type` is an error naming the 15 IDs.
- [ ] **Step 2: Run** `go test ./cmd/tradecraft-desktop/`. Expected: FAIL. Implement; expected PASS.
- [ ] **Step 3: Run** `go run ./cmd/tradecraft-desktop -fixture internal/desktop/chart/fixture/btcusdt-1h-50k.csv.gz` and step through all 15 types with `T`, both themes with `K`, `⌥L`/`⌥P`/`⌥I`/`⌥R`, axis drags and double-clicks. Expected: each behaves as Tasks 11 to 17 describe.
- [ ] **Step 4: Commit**

```bash
git add cmd/tradecraft-desktop
git commit -m "Add fixture, type, theme and scale flags and the 1a measurement hooks to the desktop window"
```

---

### Task 21: Reference-Mac measurements, paths vs rects, texture release

**Files:**
- Create: `docs/desktop-perf.md`
- Modify: `internal/desktop/chart/chart.go` (the `BatchPaths` default, if the measurement says so)

- [ ] **Step 1: Run** `cmd/tradecraft-desktop/perf.sh` on the reference Mac (Apple M4, Retina 2×, 60 Hz, window 1280×832 points), nothing else heavy running. Expected, for every type: build p99 ≤ 1.5 ms candles / ≤ 3.0 ms others; frame p99 ≤ 8 ms; fps ≥ 59.0; idle footprint ≤ 150 MB; idle CPU 0 ms over 10 s with 0 frames; peak footprint ≤ 250 MB at 1,280 bars and ≤ 300 MB fully zoomed out.
- [ ] **Step 2: Decide paths vs rects:** keep whichever meets the memory budget with less CPU per frame (spec, "Panning memory budget"); if both meet it, the one with the lower build p99. Set `New`'s `BatchPaths` default to match and rerun that row.
- [ ] **Step 3: Texture release:** compare footprint 30 s after panning stops with the idle footprint. If it stays more than 20 MB above idle, try one experiment: the chart schedules one extra frame 1 s after the view last changed (`op.InvalidateCmd`), letting Gio's GPU cache drop textures no frame used. Keep it only if it brings footprint back within 20 MB and idle CPU stays 0 ms after that frame; record the result either way.
- [ ] **Step 4: Write** `docs/desktop-perf.md`: machine, OS, commit, method (link `perf.sh`), the table, the paths-vs-rects decision with both rows, the texture-release finding. Later releases are measured against this file (spec "Testing").
- [ ] **Step 5: Commit**

```bash
git add docs/desktop-perf.md internal/desktop/chart/chart.go
git commit -m "Record the stage 1a reference-Mac numbers and pick candle paths or rects"
```

---

### Task 22: Owner's manual verification

Only the owner can do these. Each item ends with the owner's accept or reject in the PR.

**A. 1× text on a low-end Windows laptop** (spec "Check 1× text early"; Decisions to confirm 7)

1. On the Mac: `GOOS=windows GOARCH=amd64 go build -o dist/tradecraft-desktop.exe ./cmd/tradecraft-desktop` and `GOOS=windows GOARCH=amd64 go build -o dist/tradecraft.exe ./cmd/tradecraft`. Copy both and `internal/desktop/chart/fixture/btcusdt-1h-50k.csv.gz` to the laptop.
2. Laptop: Settings → Display → Scale 100%.
3. Run `tradecraft.exe`; open `http://localhost:3777` in Chrome at 100% zoom; BINANCE:BTCUSDT, 1h, dark theme.
4. Run `tradecraft-desktop.exe -fixture btcusdt-1h-50k.csv.gz -specimen`. Put the two windows side by side at the same size.
5. Compare the price axis labels, the time axis labels and the legend; then the specimen card against Chrome's Settings dialog (gear in the top bar). Screenshot both (Win+Shift+S).
6. If the desktop text is too soft, rerun with `-small-text-weight medium`, then `semibold`, and compare again. Gio already places glyph baselines on whole pixels (`text.Glyph.Y` is an integer), so weight is the remaining lever.
7. Record the chosen weight in the PR; the implementer sets `Theme.SmallWeight` to it. Accepting the result is a stage 1a exit criterion.

**B. Physical Mac trackpad pinch** (spec "Input")

1. `go run ./cmd/tradecraft-desktop -fixture internal/desktop/chart/fixture/btcusdt-1h-50k.csv.gz`.
2. Pinch out over the left third of the plot: the chart zooms in and the bar under your fingers stays under them. Pinch in: zooms out.
3. Pinch over the toolbar: nothing happens.
4. Move the window to an external non-Retina display and repeat 2.

**C. Windows precision-touchpad pinch** (spec "Input")

1. On a laptop with a precision touchpad (Settings → Bluetooth & devices → Touchpad says "Your PC has a precision touchpad"), run `tradecraft-desktop.exe -fixture btcusdt-1h-50k.csv.gz`.
2. Pinch out and in over the plot: zooms anchored at the pointer, at about the speed of the same pinch in Chrome on the browser UI.
3. Two-finger horizontal swipe pans; two-finger vertical swipe zooms.

**D. TradingView details this plan had to pick** (compare on tradingview.com, BTCUSDT; change the named function and its test if TradingView differs)

1. Countdown format at 1D and 1W with more than a day left (`scale.Countdown`, `TestCountdown`'s `"5d 06h"`).
2. Crosshair date: weekday and day padding, e.g. `Mon 07 Jul '25` or `Mon 7 Jul '25` (`scale.CrosshairTime`).
3. Baseline chart's base level (the browser uses the close 150 bars back; TradingView may use 50% of the scale) (`buildDisplay`'s `base`).
4. Kagi line weights for yang and yin (`render_line.go`).
5. Hollow candles and P&F against the departures table above.
6. Price-axis drag in Percent mode (this plan follows Lightweight Charts and disables it).

**E. Golden image review**

1. Open the PR's files view; GitHub shows each of the 64 PNGs. Check every chart type in both themes at 1× and 2× against the browser UI and TradingView.
2. Approve, or name the images to change.

---

## Self-review notes

- Spec coverage: 15 types (Tasks 8, 11 to 13, 18); axes and scale modes (3, 14); crosshair with tags (9, 12, 16); legend (17); countdown (5, 16); axis drag and double-click (4, 15); pan, zoom, `⌥R` (15, existing); volume (8, 11, 16, 17); themes (7); cached body and crosshair layer (9); dash helper (6); fixture (1); goldens (10, 18); op-build gate (19); frame, fps, idle and memory numbers, paths vs rects, texture release (20, 21); 1× text, Mac and Windows pinch (22). Live data: deliberately out (Global Constraints).
- Names used across tasks: `display`, `buildDisplay`, `DisplayBars`, `SetType`, `SetMode`, `SetInverted`, `SetAutoScale`, `ResetView`, `SetClock`, `SetLogicalRange`, `Conv`, `Range`, `PriceTick.Label`, `goldenCase`, `checkGolden`, `bodyBuilds`, `scaleBuilds`.
