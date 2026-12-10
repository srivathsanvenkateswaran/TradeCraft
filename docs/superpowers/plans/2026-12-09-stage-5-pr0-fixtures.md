# Stage 5, PR 0: Generated Bars in Place of Binance's Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** The repository holds no market data fetched from an exchange. The two recorded files keep their paths and formats, `internal/desktop/chart/fixture/btcusdt-1h-50k.csv.gz` (50,000 hourly bars) and `quant-terminal/test/fixtures/btc-1d.json` (daily bars), and get generated contents; every golden image, test, benchmark, perf document and script that depended on the old bytes is redrawn, updated or re-measured.

**Architecture:** `internal/desktop/chart/fixture` gains `synth.go`, a pure function from a seed and a few parameters to candles, whose arithmetic avoids anything that may round differently on amd64 and arm64 (no `math.Exp`, `math.Log`, `math.Sin`; every product wrapped in an explicit `float64(...)` so the compiler can't fuse it into an FMA; uniforms drawn from PCG's `Uint64()` as `float64(x>>11) * 0x1p-53`, not from `rand.Float64()`, whose implementation isn't part of the API). `gen/main.go` stops fetching and writes both files from it. Because the paths stay, no reader of either file changes: `internal/providers`' offline mode, the Go parity tests, `quant-terminal/lib/providers.js` and its tests read the same names.

**Tech Stack:** Go 1.27.1, `math/rand/v2` (PCG), the golden platform (`build/golden/run.sh`, the `golden-update` workflow), `cmd/tradecraft-desktop/perf.sh` and stage 1c's `build/webbench` on the reference Mac, node 22 for `quant-terminal`'s tests.

**Spec:** data design, Risks ("The repository ships market data …") and decision 15; overview decision 19.

## Global Constraints

The overview's apply. For this PR:

- Branch `app/stage-5-0-fixtures`, cut from `main` once the open pull requests that carry golden images or measurements on the fixture have merged: #19 (stage 1c), #20, #26, #29, #31, #33 (stage 2) and #28 (stage 3, PR 1 in the page). Stage 2's, 3's and 4's later pull requests are cut after this one and draw their golden images on the generated bars from the start.
- **Same paths and shapes as before:** the hourly file keeps its name, the CSV header `time,open,high,low,close,volume`, gzip, 50,000 rows, ascending times; the daily file keeps its name and the JSON array of `{time, open, high, low, close, volume}`.
- **Deterministic:** the decompressed CSV and the JSON are byte-identical on linux/amd64 and darwin/arm64. The gzip wrapper is regenerated, never compared, since `compress/flate`'s output may change between Go releases.
- **What a redrawn golden image may change:** the bars and volume, the price axis's labels, the legend's values, the symbol's name (`DEMO`), the data source's name, and time labels next to a gap. **What it may not:** layout, sizes, colours, fonts, drawings' geometry relative to their anchors, and which elements are present.
- **Measuring needs a quiet Mac:** R3's re-measurements run with no other track building or testing on the reference Mac.

## Review Focus

- **Rounding on another architecture.** Task R1 `TestTheCommittedFixtureIsWhatGenWrites`, run in the Linux job and the macOS job.
- **Bars a chart can't draw:** a high below the open or close, a low above them, a zero or negative price, a zero volume, a repeated time. Task R1 `TestEveryBarIsWellFormed`.
- **Gaps:** the old file had none of the hourly gaps an exchange outage leaves. Expected: the new one has some, and nothing in the chart's tests assumed a constant step. Task R1 `TestTheHourlyFixtureHasGaps`, R3 Step 3.
- **An upstream test that pinned a number on the old daily bars.** Expected: found by running `quant-terminal`'s tests; its number updated to what its own code computes now; the file named in NOTICE. Task R2 Step 3.

---

### Task R1: The generator and the hourly fixture

**Files:**
- Create: `internal/desktop/chart/fixture/synth.go`, `synth_test.go`
- Modify: `internal/desktop/chart/fixture/btcusdt-1h-50k.csv.gz` (generated contents), `fixture.go` (constants), `gen/main.go` (rewritten), `fixture_test.go`; `cmd/tradecraft-desktop/main.go` (the `-symbol` default becomes the literal `"BINANCE:BTCUSDT"`, since without `-fixture` it loads from the network; the usage text at lines 17 and 26 says the fixture holds generated bars), `bare_test.go` (line 26: `fixture.Symbol` instead of `"BINANCE:BTCUSDT"`), `bare.go`, `measured.go` and `flags_test.go` where they name the symbol or source; `internal/desktop/shell/golden_test.go` (the `failed` case's error text no longer names Binance: "The data source didn't answer: …", keyed by `fixture.Provider`); `.github/workflows/desktop.yml` (the macOS job runs `go test ./internal/desktop/chart/fixture/`)

**Interfaces:**
- Produces:

```go
// package fixture
const (
	Symbol   = "DEMO"      // what the window shows for the fixture's bars
	Tf       = "1h"
	Provider = "Generated"
	FileName = "btcusdt-1h-50k.csv.gz" // the path stays; the contents are generated
	DailyFile = "quant-terminal/test/fixtures/btc-1d.json"
)
type Params struct {
	Seed1, Seed2 uint64
	Start        int64   // unix seconds of the first bar
	Step         int64   // seconds per bar
	Count        int
	Price        float64 // first open
	Omega, Alpha, Beta float64 // GARCH(1,1): v' = Omega + Alpha·r² + Beta·v
	Volume       float64 // median volume of a quiet bar
	Gaps         int     // stretches with no bars, 1 to 48 steps each
}
var Hourly = Params{Seed1: 2026, Seed2: 1206, Start: 1577836800 /* 2020-01-01 */, Step: 3600, Count: 50000,
	Price: 10000, Omega: 5e-7, Alpha: 0.08, Beta: 0.90, Volume: 1200, Gaps: 12}
var Daily = Params{Seed1: 2026, Seed2: 1209, Start: 1577836800, Step: 86400, Count: <the old file's bar count>,
	Price: 10000, Omega: 1.8e-5, Alpha: 0.08, Beta: 0.90, Volume: 30000, Gaps: 0}
func Synth(p Params) []series.Candle
func CSV(c []series.Candle) []byte // the uncompressed CSV, header first
```

The model, which the tests don't determine:

```text
u      = float64(pcg.Uint64() >> 11) * 0x1p-53                // uniform in [0,1)
z      = (sum of 12 u) − 6                                    // near-normal, additions only
v      = Omega + Alpha·r_prev² + Beta·v_prev, v_0 = Omega / (1 − Alpha − Beta)
r      = sqrt(v) · z                                          // math.Sqrt is exact in IEEE on every platform
open   = previous close (the first: Price)
close  = open · (1 + r), reflected to stay above Price / 50
high   = max(open, close) · (1 + sqrt(v) · |z2| / 2)          // z2 another near-normal draw
low    = min(open, close) · (1 − sqrt(v) · |z3| / 2)
volume = Volume · (0.5 + u) · (1 + 8 · |r| / sqrt(v_0))        // busier bars on big moves
prices rounded to cents, volumes to 3 decimals, by math.Round(float64(x*100))/100
gaps: Gaps start indexes and lengths drawn first from the same source; the bars in them are skipped (times advance)
```

Each product is written as `float64(a * b)` and each sum of a product as `float64(float64(a*b) + c)`.

- [ ] **Step 1: Write the failing tests:** `TestSynthIsDeterministic`; `TestTheCommittedFixtureIsWhatGenWrites` (the committed file, decompressed, equals `CSV(Synth(Hourly))` byte for byte); `TestEveryBarIsWellFormed` (for both params: `low ≤ min(open, close)`, `high ≥ max(open, close)`, prices above zero, volume above zero, times strictly ascending); `TestTheHourlyFixtureHasGaps` (12 stretches where the step exceeds 3,600 s, each at most 48 h, 50,000 bars in all); `TestVolatilityClusters` (the autocorrelation of `|r|` at lag 1 above 0.1); `TestNoMathFunctionsButSqrt` (a source scan of `synth.go`: no `math.` call but `Sqrt`, `Abs`, `Round`, `Max`, `Min`; no `rand.Float64`); `TestFixtureSymbolIsDemo` in `cmd/tradecraft-desktop` (the bare window on `-fixture` shows `DEMO`).
- [ ] **Step 2: Run** `go test ./internal/desktop/chart/fixture/ ./cmd/tradecraft-desktop/`. Expected: FAIL.
- [ ] **Step 3: Implement** `Synth`, `CSV`, the constants, the writer in `gen/main.go` (`-out` as before; gzip header time and name zero), and the test and usage-text changes listed above. Run `go run ./internal/desktop/chart/fixture/gen` to rewrite the file. The generator's doc comment says it can be rerun at any time and must produce the same CSV.
- [ ] **Step 4: Run** `go test ./internal/desktop/chart/fixture/ ./cmd/tradecraft-desktop/` on the Mac, and `GOARCH=amd64 go test ./internal/desktop/chart/fixture/` under Rosetta. Expected: PASS on both. The golden, perf and bench tests listed in R3 fail until R3.
- [ ] **Step 5: Commit** `git commit -m "Fixture: 50,000 generated hourly bars in place of Binance's, under the same file name"`

---

### Task R2: The daily fixture

**Files:**
- Modify: `quant-terminal/test/fixtures/btc-1d.json` (generated contents, `gen -daily`), `internal/desktop/chart/fixture/gen/main.go` (`-daily`), `synth_test.go`, `NOTICE`; any upstream or Go test Step 3 finds pinned to the old bars

**Interfaces:**
- Consumes: `Synth(Daily)`, `DailyFile`.

- [ ] **Step 1: Write the failing tests:** `TestTheDailyFixtureIsWhatGenWrites` (JSON of `Synth(Daily)` in the old file's field order and number format: integer times, prices with at most two decimals, volumes with at most five); `TestOfflineServesTheDailyFixture` (in `providers`, `QT_OFFLINE=1`: a chart with `Provider: "fixture"` and the generated closes).
- [ ] **Step 2: Run** `go test ./internal/desktop/chart/fixture/ ./internal/providers/ -run 'DailyFixture|OfflineServes'`. Expected: FAIL.
- [ ] **Step 3: Implement:** `gen -daily` rewrites `btc-1d.json`. Run `npm test` in `quant-terminal` (its `package.json` list) and `go test ./internal/ta/... ./internal/backtest/... ./internal/quant/... ./internal/customjs/... ./internal/providers/... ./internal/series/...`. A test that fails because it pinned a number read off the old bars gets the number its own code computes on the new bars; list each in the commit. `NOTICE`'s sentence about `quant-terminal/` becomes: "The original is kept unchanged in quant-terminal/ under its own MIT licence, except that the contents of test/fixtures/btc-1d.json, once daily BTC prices, are now generated bars, so that the repository holds no exchange data" and names any other upstream file Step 3 changed. Comments that say "real BTC daily data" (`quant-terminal/test/reference.test.js:4`, `internal/ta/common_test.go:22`) are left in the upstream file and corrected in ours.
- [ ] **Step 4: Run** the same commands and `node --test "web/test/*.test.mjs"`. Expected: PASS.
- [ ] **Step 5: Commit** `git commit -m "Fixture: generated daily bars in btc-1d.json for the tests and offline mode"`

---

### Task R3: Golden images, tests, benchmarks and perf documents

What depended on the old bytes, on `main` at `ddcf4df` and on the open branches named in the Global Constraints. All of it is on `main` when this task runs, so this task does all of it:

| What | Where it came from | What R3 does |
|---|---|---|
| `internal/desktop/chart/testdata/golden/*.png` (96 on `main`; 220 on `origin/app/stage-2-join`, from stage 2's code) | stage 1a, stage 2 | redraw, every stage 2 image too |
| `internal/desktop/shell/testdata/golden/*.png` (140 on `main`; 240 on `origin/app/stage-2-join`, from stage 2's code) | stage 1b, stage 2 | redraw, every stage 2 image too |
| `internal/desktop/kit/testdata/golden/*.png` | stage 1b | none: the kit's gallery uses no bars (checked in Step 1) |
| `internal/desktop/chart/display_test.go`, `input_test.go`, `rebuild_test.go`, `status_test.go` | stage 1a | run; fix any expectation tied to the old prices or a constant step |
| `internal/desktop/chart/perf_test.go`, `internal/desktop/shell/perf_test.go` (CI op-build bounds) | stage 1a, 1b | run in the `perf` job; a bound that no longer holds is reported with both numbers before it changes |
| `internal/series/parity_test.go` | stage 1a | run |
| `internal/desktop/bench/bench_test.go`, `cmd/tradecraft-web/bench_test.go`, `build/webbench/main.go` and `main_test.go` | stage 1c (#19) | run; re-measure with `build/webbench` |
| `cmd/tradecraft-desktop/perf.sh`, `measured.go` | stage 1a, 1b | re-measure (the path is unchanged) |
| `docs/desktop-perf.md` | stage 1a to 2 | a new section "Generated fixture" beside the old tables |
| `docs/web-perf.md` | stage 1c (#19), stage 3 PR 1 (#28) | the same |
| `README.md` lines that name the fixture or its symbol | every stage | R4 |

**Files:**
- Modify: every golden image above, `docs/desktop-perf.md`, `docs/web-perf.md`, any test file Step 3 has to correct, `internal/desktop/chart/perf_test.go` and `internal/desktop/shell/perf_test.go` only if a bound no longer holds (with the reason)

- [ ] **Step 1: List** again, on `main` as it is when this task starts, every file that names `fixture.`, `btcusdt-1h-50k` or `btc-1d` and every `testdata/golden` folder (`git grep -l -E 'fixture\.(Load|LoadFile|Symbol|Provider|FileName|Tf)|btcusdt-1h-50k|btc-1d' -- ':!quant-terminal' ':!docs/superpowers'`), and add any that the table lacks to the pull request's description with what was done.
- [ ] **Step 1a: Check** that the redraw covers stage 2's images (from stage 2's code): `TestEveryGoldenCaseHasAnImage` in `internal/desktop/chart` and `internal/desktop/shell` fails on a case with no image or an image with no case, so no stage 2 image is left on the old bars. The images draw in UTC, the time zone a new install starts in since stage 2; a chart saved before keeps local time until its first change, and the cases that cover it keep their own zone.
- [ ] **Step 2: Redraw** with the `golden-update` workflow on the branch; download `goldens`; look at each image beside its old one under the Global Constraints' "may change" and "may not" lists; commit them.
- [ ] **Step 3: Run** `go test ./...`, the `golden` job and the `perf` job; fix expectations tied to the old prices or to a constant step, each named in the commit.
- [ ] **Step 4: Re-measure** on the quiet reference Mac, under `caffeinate -di`: `cmd/tradecraft-desktop/perf.sh` and `build/webbench` as `docs/desktop-perf.md` and `docs/web-perf.md` describe. Write the new tables with one line on what changed and why (price range and gaps differ; bar count doesn't).
- [ ] **Step 5: Review** every other recorded data file (`git ls-files | grep -E '\.(json|csv|gz|txt)$'`, larger than 4 KB) and list in the pull request where each came from and why it may stay: the screener fixtures are made-up rows; `internal/server/testdata/blocklist.txt` is host names. Anything else fetched from a market data source gets generated contents the same way, in this task.
- [ ] **Step 6: Commit** `git commit -m "Golden images, benchmarks and perf documents on the generated bars"`

---

### Task R4: The README

**Files:**
- Modify: `README.md` (the desktop app's `-fixture` examples, "How it's built", "Licence and credits")

- [ ] **Step 1: Write** that the fixture file holds generated bars shown as `DEMO`; that `QT_OFFLINE=1` serves generated daily bars for every symbol and works only from a checkout (it reads `quant-terminal/test/fixtures` relative to the checkout's root); one line in "Licence and credits": the repository ships no market data, and its test bars are generated.
- [ ] **Step 2: Check** each command the README shows with the fixture, run once.
- [ ] **Step 3: Commit** `git commit -m "README: the generated fixture"`

## Self-review notes

- **Checked in the code** (`main` at `ddcf4df`, `origin/web/stage-1c`, the stage 2 and 3 branches of #20 to #33 and #28): `fixture.Symbol` is the `-symbol` default; `bare_test.go:26` hard-codes `"BINANCE:BTCUSDT"`; `perf.sh:72` names the hourly file; `shell/golden_test.go:127` keys a source by `fixture.Provider` beside an error that names Binance; `providers.FixtureDir` is relative; `quant-terminal/lib/providers.js:1200` reads `btc-1d.json` offline; `build/webbench/main.go:87` loads the hourly fixture.
- Keeping both paths means no reader changes; the cost is a file name that says BTC and Binance while holding generated bars, which the generator's comment, `NOTICE` and the README state.
