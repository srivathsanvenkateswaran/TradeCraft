# Stage 5, PR 0: Generated Bars in Place of Binance's Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** The repository holds no market data fetched from an exchange: the chart fixture (50,000 hourly BTCUSDT bars from Binance's API) and the daily BTC file the Go tests and offline mode read are replaced by bars from a seeded generator, and the golden images and benchmark numbers that depended on the old bytes are redrawn and re-measured.

**Architecture:** `internal/desktop/chart/fixture` gains `synth.go`, a pure function from a seed and a few parameters to candles, whose arithmetic avoids anything that may round differently on amd64 and arm64 (no `math.Exp`, `math.Log`, `math.Sin`; every product wrapped in an explicit `float64(...)` so the compiler can't fuse it into an FMA). `gen/main.go` stops fetching and writes both files from it. Tests regenerate the bytes and compare them with the committed files on both architectures.

**Tech Stack:** Go 1.27.1, `math/rand/v2` (PCG), the golden platform (`build/golden/run.sh`, the `golden-update` workflow), `cmd/tradecraft-desktop/perf.sh` on the reference Mac, node 22 for `quant-terminal`'s tests.

**Spec:** data design, Risks ("The repository ships market data …") and decision 15; overview decision 19.

## Global Constraints

The overview's apply. For this PR:

- Branch `app/stage-5-0-fixtures`, cut from `main`.
- **Same shapes as before:** the hourly file keeps the CSV header `time,open,high,low,close,volume`, gzip, 50,000 rows, ascending times; the daily file keeps the JSON array of `{time, open, high, low, close, volume}` that `quant-terminal`'s tests and `series.Candle` read.
- **Deterministic to the byte** on linux/amd64 and darwin/arm64.
- Golden images are redrawn by CI (`golden-update`) and looked at before they are committed; nothing else in them may change but the bars.

## Review Focus

- **Rounding on another architecture.** A fused multiply-add on arm64 changes the last bit of a price, then a rounded cent, then the file. Expected: identical bytes. Task R1 `TestTheCommittedFixtureIsWhatGenWrites`, run in the Linux job and the macOS job.
- **Bars a chart can't draw:** a high below the open or close, a low above them, a zero or negative price, a zero volume, a repeated time. Expected: none. Task R1 `TestEveryBarIsWellFormed`.
- **Gaps:** the old file had none of the hourly gaps an exchange outage leaves. Expected: the new one has some, and nothing in the chart's tests assumed a constant step. Task R1 `TestTheHourlyFixtureHasGaps`.

---

### Task R1: The generator and the hourly fixture

**Files:**
- Create: `internal/desktop/chart/fixture/synth.go`, `synth_test.go`, `synthetic-1h-50k.csv.gz`
- Modify: `internal/desktop/chart/fixture/fixture.go` (constants, `FileName`), `gen/main.go` (rewritten), `fixture_test.go`, `cmd/tradecraft-desktop/main.go` (the `-symbol` default becomes the literal `"BINANCE:BTCUSDT"`, since it loads from the network without `-fixture`), `.github/workflows/desktop.yml` (the macOS job runs `go test ./internal/desktop/chart/fixture/`)
- Delete: `internal/desktop/chart/fixture/btcusdt-1h-50k.csv.gz`

**Interfaces:**
- Produces:

```go
// package fixture
const (
	Symbol   = "DEMO"      // what the window shows for the fixture's bars
	Tf       = "1h"
	Provider = "Generated"
	FileName = "synthetic-1h-50k.csv.gz"
	DailyFileName = "synthetic-1d.json"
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
var Daily = Params{Seed1: 2026, Seed2: 1209, Start: 1577836800, Step: 86400, Count: 1000,
	Price: 10000, Omega: 1.8e-5, Alpha: 0.08, Beta: 0.90, Volume: 30000, Gaps: 0}
func Synth(p Params) []series.Candle
```

The model, which the tests don't determine:

```text
z      = (sum of 12 uniforms in [0,1)) − 6               // near-normal, additions only
v      = Omega + Alpha·r_prev² + Beta·v_prev, v_0 = Omega / (1 − Alpha − Beta)
r      = sqrt(v) · z                                     // math.Sqrt is exact in IEEE on every platform
open   = previous close (the first: Price)
close  = open · (1 + r), reflected to stay above Price / 50
high   = max(open, close) · (1 + sqrt(v) · |z2| / 2)     // z2 another near-normal draw
low    = min(open, close) · (1 − sqrt(v) · |z3| / 2)
volume = Volume · (0.5 + u) · (1 + 8 · |r| / sqrt(v_0))   // busier bars on big moves
prices rounded to cents, volumes to 3 decimals, by math.Round(x·100)/100
gaps: Gaps start indexes and lengths drawn first from the same source; the bars in them are skipped (times advance)
```

Each product is written as `float64(a * b)` and each sum of a product as `float64(float64(a*b) + c)`, so no compiler may fuse them.

- [ ] **Step 1: Write the failing tests:** `TestSynthIsDeterministic` (two calls, same slice); `TestTheCommittedFixtureIsWhatGenWrites` (gzip-CSV of `Synth(Hourly)` equals `synthetic-1h-50k.csv.gz` byte for byte; the gzip header's time and name are zero, so the bytes don't depend on when it ran); `TestEveryBarIsWellFormed` (for both params: `low ≤ min(open, close)`, `high ≥ max(open, close)`, all prices above zero, volume above zero, times strictly ascending); `TestTheHourlyFixtureHasGaps` (12 stretches where the step exceeds 3,600 s, each at most 48 h, and 50,000 bars in all); `TestVolatilityClusters` (the autocorrelation of `|r|` at lag 1 above 0.1, so the series isn't plain noise); `TestNoMathFunctionsButSqrt` (a source scan of `synth.go`: no `math.` call but `math.Sqrt`, `math.Abs`, `math.Round`, `math.Max`, `math.Min`).
- [ ] **Step 2: Run** `go test ./internal/desktop/chart/fixture/`. Expected: FAIL.
- [ ] **Step 3: Implement** `Synth`, the gzip-CSV writer in `gen/main.go` (`-out` as before), the constants, and run `go run ./internal/desktop/chart/fixture/gen` to write the file. Remove the old file and `gen`'s network code. The doc comment says the generator can be rerun at any time and must produce the same bytes.
- [ ] **Step 4: Run** `go test ./internal/desktop/chart/fixture/ ./cmd/tradecraft-desktop/` on the Mac, and `GOARCH=amd64 go test ./internal/desktop/chart/fixture/` under Rosetta. Expected: PASS on both. (Other packages' golden and perf tests fail until R3.)
- [ ] **Step 5: Commit** `git commit -m "Fixture: 50,000 generated hourly bars in place of Binance's"`

---

### Task R2: The daily fixture

**Files:**
- Create: `quant-terminal/test/fixtures/synthetic-1d.json` (written by `gen -daily`)
- Modify: `internal/desktop/chart/fixture/gen/main.go` (`-daily`), `internal/desktop/chart/fixture/synth_test.go`, `internal/providers/candles.go` and `history.go` (offline mode reads `synthetic-1d.json`), `internal/ta/common_test.go`, `internal/backtest/common_test.go`, `internal/quant/quant_test.go`, `internal/customjs/common_test.go`, `internal/providers/main_test.go`, `internal/ta/testdata/jsdump.mjs` and `internal/series/testdata/seriesdump.mjs` if they name the file, `quant-terminal/test/backtest.test.js`, `indicators.test.js`, `series.test.js`, `reference.test.js`, `providers.test.js`, `quant.test.js`, `NOTICE`
- Delete: `quant-terminal/test/fixtures/btc-1d.json`

**Interfaces:**
- Consumes: `Synth(Daily)`, `DailyFileName`.
- Produces: the daily file at `quant-terminal/test/fixtures/synthetic-1d.json`, where `providers.FixtureDir` already points.

- [ ] **Step 1: Write the failing tests:** `TestTheDailyFixtureIsWhatGenWrites` (JSON of `Synth(Daily)` in the same field order and number format as the old file: integers without a decimal point, cents with at most two decimals); `TestOfflineServesTheDailyFixture` (in `providers`, `QT_OFFLINE=1`: a chart of 1,000 bars with `Provider: "fixture"`).
- [ ] **Step 2: Run** `go test ./internal/desktop/chart/fixture/ ./internal/providers/ -run 'DailyFixture|OfflineServes'`. Expected: FAIL.
- [ ] **Step 3: Implement:** `gen -daily -out quant-terminal/test/fixtures/synthetic-1d.json`; point every reader named above at the new file; delete the old one. A JS or Go test that pins a number read off the old bars (a trade count, a final equity) gets the number the current code computes on the new bars, and the commit lists each such change. Comments that say "real BTC daily data" say "generated daily bars". `NOTICE`'s sentence about `quant-terminal/` becomes: "The original is kept unchanged in quant-terminal/ under its own MIT licence, except its test fixture of daily BTC prices, replaced by generated bars (test/fixtures/synthetic-1d.json) so that the repository holds no exchange data."
- [ ] **Step 4: Run** `go test ./internal/...`, `node --test quant-terminal/test/` (from `quant-terminal`, as its CI does) and `node --test "web/test/*.test.mjs"`. Expected: PASS, apart from the golden and perf tests R3 redraws.
- [ ] **Step 5: Commit** `git commit -m "Fixture: generated daily bars for the tests and offline mode, in place of Binance's"`

---

### Task R3: Golden images, benchmarks, and the other recorded files

**Files:**
- Modify: every `internal/desktop/*/testdata/golden/*.png` the new bars change, `docs/desktop-perf.md` (a section "Generated fixture, 2026-12"), `docs/web-perf.md` where it quotes numbers on the fixture, `internal/desktop/chart/perf_test.go` and `internal/desktop/shell/perf_test.go` only if a bound no longer holds (with the reason)

- [ ] **Step 1: Redraw** with the `golden-update` workflow on the branch; download `goldens`, look at each image beside its old one (the bars differ; the axes, legend, colours, drawings and layout must not), and commit them.
- [ ] **Step 2: Re-measure** on the reference Mac with `cmd/tradecraft-desktop/perf.sh` (and stage 1c's `build/webbench` if it is on `main`), under `caffeinate -di`. Write the new tables beside the old ones with one line on what changed and why (the price range and gaps differ, the bar count doesn't). A CI bound that now fails is reported with both numbers before it is changed.
- [ ] **Step 3: Review** every other recorded file: `git ls-files | xargs -I{} sh -c 'test $(wc -c < "{}") -gt 4096 && echo "{}"' | grep -E '\.(json|csv|gz|txt)$'` and list in the pull request each data file, where it came from and why it may stay (the screener fixtures are made-up rows; `internal/server/testdata/blocklist.txt` is a list of host names). Anything else fetched from a market data source is replaced the same way in this task.
- [ ] **Step 4: Run** `go test ./...` and the `golden` job on the branch. Expected: PASS.
- [ ] **Step 5: Commit** `git commit -m "Golden images and benchmarks on the generated bars"`

---

### Task R4: The README

**Files:**
- Modify: `README.md` (the desktop app's `-fixture` example, "How it's built" or wherever the fixture is named, "Licence and credits")

- [ ] **Step 1: Write** the new file name in every command that names the old one, that `QT_OFFLINE=1` serves generated daily bars for every symbol, and one line in "Licence and credits": the repository ships no market data; the test bars are generated.
- [ ] **Step 2: Check** each command the README shows with the fixture, run once.
- [ ] **Step 3: Commit** `git commit -m "README: the generated fixture"`

## Self-review notes

- **Checked in the code:** `fixture.Symbol` is the `-symbol` default in `cmd/tradecraft-desktop/main.go`; `providers.FixtureDir` points at `quant-terminal/test/fixtures` from `routes_market.go` and `cli/backend.go`; the six Go test files and five JS tests named in R2 read `btc-1d.json`.
- The generator's parameters are the data design's "left to the builder"; this file fixes them so that the bytes are reviewable.
