# Stage 5, PR 1: The Version and Third-Party Notices Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Every binary carries one version and commit, stamped by the release build and printed by `-version`; every binary carries the licences and notices of everything it links or embeds, generated from the module cache with SPDX expressions, checked in CI, and served at `/licenses`. (The About dialog that shows both is R7, in PR 2, because it needs stage 4's menu registry.)

**Architecture:** `internal/version` holds two variables set by `-ldflags -X`, replacing `server.Version` and `cli.Version`. `build/notices` lists the packages each released binary links (`go list -deps -f '{{.ImportPath}} {{.Dir}} {{with .Module}}{{.Path}} {{.Version}} {{.Dir}}{{end}}'`), and for each package walks from its directory up to its module's root collecting `LICENSE*`, `LICENCE*`, `COPYING*`, `NOTICE*` and `UNLICENSE*` files, so nested licences (a vendored hash, a ported algorithm) come with the package that uses them. Each file's licence is an SPDX expression: from an `SPDX-License-Identifier:` line when the file has one, else from matching the text against canonical texts (one file may match several, as `Unlicense OR BSD-3-Clause`), else from a reviewed override table. It writes `internal/notices/THIRD_PARTY_NOTICES.txt`, which `internal/notices` embeds.

**Tech Stack:** Go 1.27.1, the module cache, `go list`.

**Spec:** desktop design ("Rendering and text": the OFL text in every package and in `NOTICE`); data design (User-Agent `TradeCraft/<version>`); parity design (anti-goals: nothing that looks licensed but isn't); Apache-2.0 §4(d) (a NOTICE file of an Apache-licensed work travels with it); overview decision 17.

> **Refreshed 2026-12-15** against `main` at `eb48466e`. This pull request is merged (#40) and the plan below is its record. What the later plans need to know:
>
> - `internal/version` has the names planned here. A build from an edited checkout adds `+dirty` to its commit; a release build sets `Commit` with `-ldflags` and never shows it.
> - `build/notices/overrides.txt` names a file and the hash of its text, not a module alone, and can add a file the walk misses (`<module> +<file>`). Any pull request that adds or updates a dependency runs `go run ./build/notices` and commits `internal/notices/THIRD_PARTY_NOTICES.txt`, since the `core` job checks it.
> - `/licenses` is answered in `Server.ServeHTTP` before the pairing gate and after the host-name check.

## Global Constraints

The overview's apply. For this PR:

- Branch `app/stage-5-1-about`, cut from `main`; it needs nothing unmerged.
- **One version string.** Nothing else in the repository spells `0.1.0`. `version.UserAgent()` is what any provider that sends `TradeCraft/<version>` uses; stage 4's PR 1 declares those headers, and whichever of the two merges second wires them to it.
- **The notices file is generated, never edited by hand,** and CI fails when it differs from what the generator writes. The override table is edited by hand, one line per module with its reason, and reviewed like code.
- Files this PR shares with stage 4: `internal/server/server.go` (the `Version` line), `internal/cli/commands.go` (the `version` command, beside stage 4 PR 2's `keys`); a few lines each.

## Review Focus

- **A licence file the matcher can't name,** such as `github.com/modelcontextprotocol/go-sdk`'s, which states an MIT-to-Apache-2.0 transition and holds both texts. Expected: CI fails naming the module until the override table says `MIT AND Apache-2.0` with the reason; nothing ships as "unknown". Task R6 `TestEveryLicenceIsNamed`.
- **Nested licences:** `github.com/go-text/typesetting/harfbuzz/LICENSE` (HarfBuzz's Old MIT), `github.com/dop251/goja/ftoa/LICENSE_LUCENE` (Apache-2.0) and `ftoa/internal/fast/LICENSE_V8` (BSD-3-Clause), `github.com/evanw/esbuild/internal/xxhash/LICENSE.txt`. Expected: each is in the file when its package is linked, and not when it isn't. Task R6 `TestNestedLicencesAreIncluded`.
- **A dual-licence file** (`github.com/go-text/typesetting/LICENSE`, `Unlicense OR BSD-3-Clause`; Gio's `Unlicense OR MIT`). Expected: the expression, not one of its parts. Task R6 `TestDualLicencesKeepTheirExpression`.
- **A dependency added later** (stage 4's go-keyring and its Windows and Linux backends, `gioui.org/x`) or a copyleft licence pulled in indirectly. Expected: CI fails naming it. Task R6 `TestNoticesAreCurrent`, `TestEveryLicenceIsAllowed`.
- **A build without `-ldflags`** (`go run`, the start scripts). Expected: `0.1.0-dev` and the commit from `debug.ReadBuildInfo`'s `vcs.revision` when there is one; never an empty version. Task R5 `TestDevBuildsSayDev`.

---

### Task R5: `internal/version` and `-version`

**Files:**
- Create: `internal/version/version.go`, `version_test.go`
- Modify: `internal/server/server.go` (`Version` removed; uses `version.Short()`), `internal/cli/commands.go` (the same; the `version` command), every file that reads either constant, `cmd/tradecraft/main.go` (`-version`, which the release's `tradecraft-server` and the install checks use), `cmd/tradecraft-cli/main.go` (`-version` beside `version`), `cmd/tradecraft-desktop/main.go` (`-version`, exiting before any window or server)

**Interfaces:**
- Produces:

```go
package version
var Version = "0.1.0-dev" // set by -ldflags "-X tradecraft/internal/version.Version=0.1.0"
var Commit = ""            // set by -X …Commit=<sha>; else vcs.revision from debug.ReadBuildInfo, first 12
func Short() string        // "0.1.0 (a1b2c3d4e5f6)", or "0.1.0-dev" with no commit known
func UserAgent() string    // "TradeCraft/0.1.0"
func Line(binary string) string // "<binary> <Short()>": what -version prints
```

Each binary prints its release name: `tradecraft 0.1.0 (…)` for the desktop app, `tradecraft-server 0.1.0 (…)` for `cmd/tradecraft`, `tradecraft-cli 0.1.0 (…)` for the CLI (today it prints `tradecraft-cli 0.1.0`, `commands.go:99`).

- [ ] **Step 1: Write the failing tests:** `TestDevBuildsSayDev`; `TestLdflagsSetTheVersion` (builds `cmd/tradecraft` with `-ldflags "-X …Version=9.9.9 -X …Commit=abc"`, runs `-version`: `tradecraft-server 9.9.9 (abc)`; the same for `cmd/tradecraft-cli`: `tradecraft-cli 9.9.9 (abc)`); `TestUserAgent`; `TestNoOtherVersionLiteral` (a scan of non-test Go files for `"0.1.0"`: none outside `internal/version`); in `cmd/tradecraft-desktop`, `TestVersionFlagOpensNoWindow` (the parsed options say exit before `app.Main`).
- [ ] **Step 2: Run** `go test ./internal/version/ ./cmd/... -run 'DevBuilds|LdflagsSet|UserAgent|NoOtherVersion|VersionFlag'`. Expected: FAIL.
- [ ] **Step 3: Implement.** `/api/health`'s `version` and the startup line read `version.Short()`.
- [ ] **Step 4: Run** `go test ./internal/... ./cmd/...`. Expected: PASS.
- [ ] **Step 5: Commit** `git commit -m "One version for every binary, set by the release build; -version on all three"`

---

### Task R6: Generated third-party notices, and `/licenses`

**Files:**
- Create: `build/notices/main.go`, `main_test.go`, `build/notices/overrides.txt`, `build/notices/extra/` (the non-Go parts: which file, which binary), `web/vendor/lightweight-charts.NOTICE` (the upstream NOTICE of Lightweight Charts v5.2.1, fetched once from its repository's tag and committed), `internal/notices/notices.go`, `notices_test.go`, `internal/notices/THIRD_PARTY_NOTICES.txt` (generated), `internal/server/routes_licenses.go`, `routes_licenses_test.go`
- Modify: `.github/workflows/desktop.yml` (the `core` job runs `go run ./build/notices -check`), `NOTICE` (one line: "Third-party licences: internal/notices/THIRD_PARTY_NOTICES.txt, also in every release package and at /licenses"), `internal/server/server.go` (`/licenses` registered outside the pairing gate)

**Interfaces:**
- Produces:

```go
// package notices
type Module struct{ Path, Version, License string } // License: an SPDX expression
func Text() string       // the embedded file
func Modules() []Module  // parsed from its index at the top
// GET /licenses: text/plain, the file. Public: it is answered without pairing (the host-name check still applies).
```

`build/notices [-check] [-out path]` covers the union of `./cmd/tradecraft`, `./cmd/tradecraft-desktop` (for GOOS darwin, windows, linux, so platform-only modules such as `danieljoos/wincred` and `godbus` are in), `./cmd/tradecraft-cli` and `./cmd/tradecraft-web` (GOOS js). The file starts with an index (`module version SPDX-expression`), then per module each licence and NOTICE file in full under its path in the module, then the extras: Go (BSD-3-Clause, for the standard library, the runtime and `wasm_exec.js`), Inter 4.1 (`internal/desktop/fonts/OFL.txt`), Lightweight Charts (`web/vendor/lightweight-charts.LICENSE` and `.NOTICE`, for the classic page and the ported chart algorithms), Quant Terminal (`quant-terminal/LICENSE` and `quant-terminal/NOTICE`). `overrides.txt`: `<module path> <SPDX expression> # reason`, starting with `github.com/modelcontextprotocol/go-sdk MIT AND Apache-2.0 # LICENSE states a transition: earlier contributions MIT, new ones Apache-2.0; both texts included`. The allowed identifiers are MIT, the SPDX identifier for HarfBuzz's "Old MIT" text (looked up on the SPDX list in Step 3 and written into the overrides with its reason if the matcher can't name it), BSD-2-Clause, BSD-3-Clause, ISC, Apache-2.0, Unlicense, MPL-2.0, OFL-1.1, CC0-1.0, joined by `OR` or `AND`.

- [ ] **Step 1: Write the failing tests:** `TestNoticesAreCurrent` (generates into a temp file and compares with the embedded one; the message says to run `go run ./build/notices`); `TestEveryLicenceIsNamed` (no "unknown" in the index); `TestEveryLicenceIsAllowed`; `TestDualLicencesKeepTheirExpression` (`gioui.org Unlicense OR MIT`, `github.com/go-text/typesetting Unlicense OR BSD-3-Clause`); `TestNestedLicencesAreIncluded` (the four nested files named in Review Focus, each under its path); `TestAnSPDXLineWins` (a fixture module whose LICENSE has an `SPDX-License-Identifier:` line); `TestOverridesNeedAReason` (a line without `#` fails); `TestPlatformModulesAreIncluded` (`github.com/godbus/dbus/v5`; once stage 4's key store is in, `github.com/danieljoos/wincred`); `TestTheExtrasAreIncluded` (Inter's OFL; Lightweight Charts' licence and NOTICE; Go's; Quant Terminal's licence and NOTICE); `TestNoticesIndexParses`; `TestLicensesRoute` (200, text/plain, starts with the index, answered to an unpaired browser on an allowed host name, refused for a host name the server doesn't answer to).
- [ ] **Step 2: Run** `go test ./build/notices/ ./internal/notices/ ./internal/server/ -run 'Notices|Licence|Licenses|SPDX|Overrides|PlatformModules|Extras'`. Expected: FAIL.
- [ ] **Step 3: Implement,** fetch the upstream Lightweight Charts NOTICE (if v5.2.1's repository has no NOTICE file, say so in `extra/` and the commit, and include only the licence), and run `go run ./build/notices` to write the file. Read the index once by eye against the module cache.
- [ ] **Step 4: Run** the same tests and `go run ./build/notices -check`. Expected: PASS.
- [ ] **Step 5: Commit** `git commit -m "Third-party notices with SPDX expressions and nested licences, generated and checked in CI; /licenses"`

---

### Task R8: The README

**Files:**
- Modify: `README.md` ("Licence and credits", "Commands")

- [ ] **Step 1: Write** `-version` on each binary; where the third-party licences are (`/licenses`, the file in every package, and from PR 2 the About dialog); that `go run ./build/notices` regenerates them after a dependency change, that CI checks it, and that `build/notices/overrides.txt` is where a licence the generator can't name gets its expression and reason.
- [ ] **Step 2: Check** `go run ./cmd/tradecraft -version` and `curl localhost:<port>/licenses | head`.
- [ ] **Step 3: Commit** `git commit -m "README: versions and third-party licences"`

## Self-review notes

- **Checked in the code and the module cache:** `server.Version` (`internal/server/server.go:33`) and `cli.Version` (`internal/cli/commands.go:25`) are the only version literals on `main` at `ddcf4df`; the CLI's `version` command prints `tradecraft-cli %s`; the nested and dual licence files named above exist at the versions in `go.mod`; `quant-terminal/NOTICE` exists.
- The classic page keeps Lightweight Charts' attribution logo on its chart; nothing here changes `web/` except adding the upstream NOTICE beside its licence.
