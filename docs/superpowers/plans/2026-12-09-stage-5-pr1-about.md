# Stage 5, PR 1: The Version, Third-Party Notices and the About Dialog Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Every binary carries one version and commit, stamped by the release build; every binary carries the licences of what it links, generated and checked in CI; and the desktop window and the page at `/app` have an About dialog with the version, TradeCraft's licence, the open-source licences, the data notices and the not-affiliated sentence.

**Architecture:** `internal/version` holds two variables set by `-ldflags -X`, replacing `server.Version` and `cli.Version`. `build/notices` lists the modules each released binary links (`go list -deps -f '{{with .Module}}{{.Path}} {{.Version}} {{.Dir}}{{end}}'`), reads their `LICENSE*`, `COPYING*` and `NOTICE*` files from the module cache, adds the non-Go parts (Go's own licence, which covers `wasm_exec.js`; Inter's OFL; Lightweight Charts' Apache-2.0 for the classic page and the ported chart algorithms; Quant Terminal's MIT), and writes `internal/notices/THIRD_PARTY_NOTICES.txt`, which `internal/notices` embeds. The About dialog is a kit dialog registered in stage 4's main-menu registry; the macOS menu's About row opens it.

**Tech Stack:** Go 1.27.1, the shell's kit (dialog, scroll, text), stage 4's menu and dialog registries, Computer Use on TradingView Desktop (one look at its About window).

**Spec:** desktop design ("Rendering and text": the OFL text in every package and in `NOTICE`; "UI building blocks": the macOS menu's About TradeCraft); data design ("Terms and attribution, in the app": FRED's notice in the about box; User-Agent `TradeCraft/<version>`); parity design (anti-goals: nothing that looks licensed but isn't); overview decision 17.

## Global Constraints

The overview's apply. For this PR:

- Branch `app/stage-5-1-about`, cut from `main` once stage 4's PR 7 and PR 12 have merged.
- **One version string.** Nothing else in the repository spells `0.1.0`; the User-Agent of every provider that sends `TradeCraft/<version>` takes `version.UserAgent()`.
- **The notices file is generated, never edited by hand,** and CI fails when it differs from what the generator writes.
- The About dialog's sentences are ours; its layout follows TradingView Desktop's About window where it has one.

## Review Focus

- **A dependency added later** (stage 4's go-keyring and its Windows and Linux backends, `gioui.org/x`) whose licence isn't in the notices. Expected: CI fails with the module's name. Task R6 `TestNoticesAreCurrent`.
- **A copyleft or unknown licence** pulled in by an indirect dependency. Expected: CI fails naming it. Task R6 `TestEveryLicenceIsAllowed`.
- **A build without `-ldflags`** (`go run`, the start scripts). Expected: `0.1.0-dev` and the commit from `debug.ReadBuildInfo`'s `vcs.revision` when there is one; never an empty version. Task R5 `TestDevBuildsSayDev`.

---

### Task R5: `internal/version`

**Files:**
- Create: `internal/version/version.go`, `version_test.go`
- Modify: `internal/server/server.go` (`Version` removed; uses `version.Version`), `internal/cli/commands.go` (the same), every file that reads either constant, `internal/providers` (the `TradeCraft/<version>` User-Agent from `version.UserAgent()`), `cmd/tradecraft/main.go`, `cmd/tradecraft-cli/main.go`, `cmd/tradecraft-desktop/main.go` (`-version` prints `TradeCraft <Short()>` and exits before any window or server)

**Interfaces:**
- Produces:

```go
package version
var Version = "0.1.0-dev" // set by -ldflags "-X tradecraft/internal/version.Version=0.1.0"
var Commit = ""            // set by -X …Commit=<sha>; else vcs.revision from debug.ReadBuildInfo, first 12
func Short() string        // "0.1.0 (a1b2c3d4e5f6)", or "0.1.0-dev" with no commit known
func UserAgent() string    // "TradeCraft/0.1.0"
```

- [ ] **Step 1: Write the failing tests:** `TestDevBuildsSayDev`; `TestLdflagsSetTheVersion` (builds `cmd/tradecraft-cli` with `-ldflags -X …Version=9.9.9 -X …Commit=abc`, runs `-version`: `TradeCraft 9.9.9 (abc)`); `TestUserAgent`; `TestNoOtherVersionLiteral` (a scan of non-test Go files for `"0.1.0"`: none outside `internal/version`); in `cmd/tradecraft-desktop`, `TestVersionFlagOpensNoWindow` (the parsed options say exit before `app.Main`).
- [ ] **Step 2: Run** `go test ./internal/version/ ./cmd/... -run 'DevBuilds|LdflagsSet|UserAgent|NoOtherVersion|VersionFlag'`. Expected: FAIL.
- [ ] **Step 3: Implement.** `/api/health`'s `version` and the startup line read `version.Short()`.
- [ ] **Step 4: Run** `go test ./internal/... ./cmd/...`. Expected: PASS.
- [ ] **Step 5: Commit** `git commit -m "One version for every binary, set by the release build"`

---

### Task R6: Generated third-party notices

**Files:**
- Create: `build/notices/main.go`, `main_test.go`, `build/notices/extra/` (the non-Go texts' headers: which file, which binary), `internal/notices/notices.go`, `notices_test.go`, `internal/notices/THIRD_PARTY_NOTICES.txt` (generated)
- Modify: `.github/workflows/desktop.yml` (the `core` job runs `go run ./build/notices -check`), `NOTICE` (one line: "Third-party licences: internal/notices/THIRD_PARTY_NOTICES.txt, also in every release package and at /licenses")

**Interfaces:**
- Produces:

```go
// package notices
type Module struct{ Path, Version, License string } // License: an SPDX id
func Text() string       // the embedded file
func Modules() []Module  // parsed from its index at the top
```

`build/notices [-check] [-out path]` covers the union of `./cmd/tradecraft`, `./cmd/tradecraft-desktop` (for GOOS darwin, windows, linux, so platform-only modules such as `danieljoos/wincred` and `godbus` are in), `./cmd/tradecraft-cli` and `./cmd/tradecraft-web` (GOOS js). The file starts with an index (`module version SPDX`), then each module's licence text and any NOTICE file in full, then the extras: Go (BSD-3-Clause, for the standard library and `wasm_exec.js`), Inter 4.1 (`internal/desktop/fonts/OFL.txt`), Lightweight Charts (`web/vendor/lightweight-charts.LICENSE`), Quant Terminal (`quant-terminal/LICENSE`). The licence is identified by matching the text against the allowed list's canonical texts (whitespace-insensitive, copyright lines ignored); a module whose text matches none is "unknown".

- [ ] **Step 1: Write the failing tests:** `TestNoticesAreCurrent` (runs the generator into a temp file and compares with the embedded one; the message says to run `go run ./build/notices`); `TestEveryLicenceIsAllowed` (MIT, BSD-2-Clause, BSD-3-Clause, ISC, Apache-2.0, Unlicense, MPL-2.0, OFL-1.1, and `Unlicense OR MIT` for Gio); `TestPlatformModulesAreIncluded` (`github.com/godbus/dbus/v5` and, once stage 4's key store is in, `github.com/danieljoos/wincred`); `TestTheExtrasAreIncluded` (Inter's OFL, Lightweight Charts', Go's, Quant Terminal's); `TestNoticesIndexParses` (`Modules()` lists each with an SPDX id).
- [ ] **Step 2: Run** `go test ./build/notices/ ./internal/notices/`. Expected: FAIL.
- [ ] **Step 3: Implement,** and run `go run ./build/notices` to write the file.
- [ ] **Step 4: Run** `go test ./build/notices/ ./internal/notices/` and `go run ./build/notices -check`. Expected: PASS.
- [ ] **Step 5: Commit** `git commit -m "Third-party notices, generated from what each binary links and checked in CI"`

---

### Task R7: The About dialog and `/licenses`

**Files:**
- Create: `internal/desktop/shell/about.go`, `about_test.go`, `internal/server/routes_licenses.go`, `routes_licenses_test.go`, golden cases in `internal/desktop/shell/golden_about_test.go`
- Modify: the main menu's registry (stage 4's `addMenuRow(MenuMain, …)`), `internal/desktop/macmenu` (About TradeCraft opens it), `docs/superpowers/specs/tradingview-ui-measurements.md` (a row for TradingView Desktop's About window)

**Interfaces:**
- Consumes: `version.Short()`, `notices.Text()`, the kit's dialog, stage 4's FRED notice text (PR 12's constant), the shell's `Config.OpenURL`.
- Produces: `func (s *Shell) openAbout()`; `GET /licenses` (text/plain, the notices file; served to paired pages too, since it is public).

The dialog, top to bottom: the logo (64 dp) and "TradeCraft"; "Version 0.1.0 (a1b2c3d4e5f6)"; "Free and open source, under the MIT or Apache 2.0 licence."; buttons "Open-source licences" (a scrolling dialog of `notices.Text()`) and "Source code" (opens the repository); the data notices (FRED's sentence verbatim from the data design; "Data from CoinGecko" with its link; "Market data comes from each provider under its own terms. Nothing in TradeCraft is financial advice."); the last line, NOTICE's sentence: "TradeCraft is an independent project. It is not affiliated with, endorsed by, or connected to TradingView, Inc." Sizes and position follow TradingView Desktop's About window as measured in Step 1; if it has none worth matching, the kit's standard dialog at 400 dp wide.

- [ ] **Step 1: Measure** TradingView Desktop's About window (Computer Use, that app only): size, placement, what it lists, the button labels' style. Write the row in the measurements file. No wording is copied.
- [ ] **Step 2: Write the failing tests:** `TestAboutShowsTheVersion`; `TestAboutLinksTheLicences` (the button opens the notices, scrolled to the top, closed by Esc); `TestAboutHasTheDataNotices` (FRED's sentence verbatim, CoinGecko's link); `TestAboutSaysNotAffiliated`; `TestTheMacMenuOpensAbout`; `TestAboutInThePage` (the main menu's row on the web surface); `TestLicensesRoute` (200, text/plain, starts with the index; a paired page gets it, an unpaired one is sent to pairing like every other route); goldens of the dialog in both themes at 1× and 2×.
- [ ] **Step 3: Run** `go test ./internal/desktop/shell/ ./internal/desktop/macmenu/ ./internal/server/ -run 'About|MacMenuOpensAbout|LicensesRoute'`. Expected: FAIL.
- [ ] **Step 4: Implement,** and draw the goldens with `golden-update`; look at them.
- [ ] **Step 5: Run** the packages and the `golden` job. Expected: PASS.
- [ ] **Step 6: Commit** `git commit -m "About TradeCraft: version, licences, data notices, on both surfaces"`

---

### Task R8: The README

**Files:**
- Modify: `README.md` ("Licence and credits", "Commands")

- [ ] **Step 1: Write** `-version` on each binary; where the third-party licences are (the About dialog, `/licenses`, the file in every package); that `go run ./build/notices` regenerates them after a dependency change and CI checks it.
- [ ] **Step 2: Check** `go run ./cmd/tradecraft -version` and `curl localhost:<port>/licenses | head`.
- [ ] **Step 3: Commit** `git commit -m "README: versions and third-party licences"`

## Self-review notes

- **Checked in the code:** `server.Version` (`internal/server/server.go:33`) and `cli.Version` (`internal/cli/commands.go:25`) are the only version literals on `main` at `ddcf4df`; `cmd/tradecraft/main.go` prints `server.Version` at start.
- The classic page keeps Lightweight Charts' attribution logo on its chart; nothing here changes `web/`.
