# Stage 5, PR 4: The Release Workflow, Server and CLI Archives, Checksums Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Pushing a `vX.Y.Z` tag builds the WebAssembly page once, then `tradecraft-server` and `tradecraft-cli` archives for seven platforms with the page inside, `build-info.json`, `SHA256SUMS.txt` and build provenance, and creates a draft GitHub release holding exactly the expected files; a pull request that touches the release files runs the same build as a dry run.

**Architecture:** `build/release` is a small Go program that owns every rule a script could get wrong: asset names, the expected list per release, the launcher's parsing rules, the checksum file, `build-info.json`, and a `check` that compares a folder with the expected list. `.github/workflows/release.yml` calls it; per-OS packaging comes in PRs 5 to 7 as jobs of the same workflow. `publish.yml` runs when a release is published.

**Tech Stack:** Go 1.27.1, GitHub Actions (`actions/checkout`, `setup-go`, `upload-artifact`, `download-artifact`, `attest-build-provenance`, all pinned by SHA), `gh` on the runner with `GITHUB_TOKEN`, actionlint (pinned binary) in CI.

**Spec:** desktop design ("Packaging": asset names, checksums, tags built by GitHub Actions); parity design ("Delivery: … the release workflow build[s] it first"); stage 1c W11; overview Global Constraints, decisions 6, 11, 12, 20, "The launcher's rules, checked".

> **Refreshed 2026-12-15** against `main` at `eb48466e`. What changed:
>
> - Nothing blocks this pull request any more.
> - `dist/` has two committed files (`boot.js`, `index.html`); `app.wasm.gz`, `wasm_exec.js` and `build.json` are made by `go generate` and ignored by git, so a server built without the page artifact still compiles and answers `/app` with a page that says how to build it. The job has to check for the page itself.
> - CI lists packages by name, so `build/release` is added to the `core` job's list.
> - `THIRD_PARTY_NOTICES.txt` in the archives is a copy of `internal/notices/THIRD_PARTY_NOTICES.txt`.

## Global Constraints

The overview's apply. For this PR:

- Branch `app/stage-5-4-release`, cut from `main`: stage 1c (#19, `internal/webapp`) and this stage's PR 1 (#40, `internal/version`, the notices) have merged, so it can start now. The Docker image and the server archive's `README.txt` and systemd unit come later, in PR 3.
- **Every name comes from `build/release`.** Scripts ask it (`go run ./build/release name …`) instead of spelling a name.
- **A dry run never publishes:** on `pull_request` the workflow uploads artifacts and runs `check`, and creates no release, pushes no image and writes no attestation.
- **No credentials or caches carried between jobs:** every `actions/checkout` has `persist-credentials: false` and every `actions/setup-go` has `cache: false`, so a tag build never restores a cache written by a branch.
- **Approvals and publishing are the owner's click.** An agent may push a tag and watch the run; when a job waits for the `release` environment, or a draft waits to be published, the agent stops and says so. It never approves a deployment or publishes a release, though `gh` would let it.
- **Tags:** only `^v[0-9]+\.[0-9]+\.[0-9]+(-rc\.[0-9]+)?$` builds; anything else fails the first step. A tag with `-rc.` makes a pre-release.
- Permissions per job, least first: `contents: read` at the top of the workflow; `id-token: write` and `attestations: write` only in the `attest` job; `contents: write` only in the `draft` job; `packages: write` only in PR 3's `image` job of `publish.yml`.

## Review Focus

- **The launcher reading our files** (overview Review Focus 4). Task R17 `TestAssetNamesParseAsTheLauncherDoes`, `TestServerAndCLIAreNotTheApp`, `TestNamesUseOnlyTheLaunchersCharacters`, `TestEveryAssetHasAChecksum`.
- **A stale or missing page** in a server: the `page` job failing, or a job building before it. Expected: every server job downloads the page artifact and fails without it; `build-info.json`'s page hash equals `dist/build.json`'s in every archive's server (checked by running it with `-version` … and `GET /app/build.json`). Task R18 Step 4.
- **A partial release** after a job fails. Expected: no release is created at all (the `draft` job needs every other job). Task R18's job graph.

---

### Task R17: `build/release`: names, the expected list, checksums, `build-info.json`

**Files:**
- Create: `build/release/main.go`, `assets.go`, `assets_test.go`, `launcher.go`, `launcher_test.go`, `sums.go`, `sums_test.go`, `info.go`, `info_test.go`

**Interfaces:**
- Produces:

```go
type Asset struct{ App, Version, OS, Arch, Kind string } // App: "tradecraft", "tradecraft-server", "tradecraft-cli"
func (a Asset) Name() string // tradecraft-0.1.0-windows-x64-portable.zip, tradecraft-server-0.1.0-linux-armv7.tar.gz
// Families: "macos", "windows", "linux" (the desktop app), "server", "cli".
func Expected(version string, families []string) []Asset
// ParseLikeLauncher is the launcher's parse_asset_name for one stem, as read on 2026-12-09.
func ParseLikeLauncher(name, stem string) (Asset, bool)
func WriteSums(dir string) error // SHA256SUMS.txt: "<hex>  <name>\n", sorted by name, every file but itself
type BuildInfo struct {
	Version, Commit, Go, PageSHA256 string
	MacSigned      bool   // Developer ID and notarised
	WindowsSigning string // "none", "signpath", "azure", "certificate"
}
```

Kinds: `dmg`; `msi`, `portable.zip`; `AppImage`, `deb`, `rpm`, `pkg.tar.zst`, `tar.gz`; server and CLI `tar.gz` (Linux), `zip` (macOS, Windows). `Expected` for all families at 0.1.0 is the overview's list: one `.dmg`, four Windows files, ten Linux files, seven server and seven CLI archives. Commands: `name -app -os -arch -kind -version`, `expected -version -families`, `sums <dir>`, `info -out <file> -version -commit -page <dist/build.json> -mac-signed -windows-signing`, `check -version -families <dir>` (exactly the expected files plus `SHA256SUMS.txt` and `build-info.json`; every line of the sums matches; every name valid).

The launcher's rules in `launcher.go`, with the source and date in a comment: `<stem>-<version>-<os>-<arch>[-portable].<ext>`, version starting with a digit, the stem matched case-insensitively, the extensions `.msi`, `-portable.zip`, `.dmg`, `.AppImage`, `.deb`, `.rpm`, `.pkg.tar.zst`, `.flatpak`, `.tar.gz`, the arch tokens `x64`, `x86_64`, `arm64`, `aarch64`, `universal`, the name characters `[A-Za-z0-9._+-]`.

- [ ] **Step 1: Write the failing tests:** `TestExpectedForTheFirstRelease` (the full list of 29 names at 0.1.0); `TestAssetNamesParseAsTheLauncherDoes` (each desktop asset parses with `stem "tradecraft"` to its OS and arch); `TestServerAndCLIAreNotTheApp` (no server or CLI name parses as `tradecraft`; the launcher's own test case `figcraft-server-0.5.1-linux-x86_64.tar.gz` with stem `figcraft` doesn't either); `TestAPreReleaseVersionStillParses` (`0.1.0-rc.1`); `TestNamesUseOnlyTheLaunchersCharacters`; `TestSumsFormat` (`sha256sum -c` reads it: run it when present, else parse); `TestEveryAssetHasAChecksum`; `TestCheckFindsAMissingAsset`; `TestCheckFindsAnExtraFile`; `TestBuildInfoRoundTrip`.
- [ ] **Step 2: Run** `go test ./build/release/`. Expected: FAIL.
- [ ] **Step 3: Implement.**
- [ ] **Step 4: Run** `go test ./build/release/` and `go vet ./build/release/`. Expected: PASS.
- [ ] **Step 5: Commit** `git commit -m "build/release: asset names, the expected list, checksums and build info"`

---

### Task R18: `release.yml` and `publish.yml`

**Files:**
- Create: `.github/workflows/release.yml`, `.github/workflows/publish.yml`, `build/release/server/package.sh`
- Modify: `.github/workflows/desktop.yml` (`./build/release/...` joins the `core` job's `PACKAGES`, where `build/notices` and `build/webbench` are; an `actionlint` and `shellcheck` job over `.github/workflows/` and `build/release/`)

Jobs of `release.yml`:

| Job | Runs on | Needs | Does |
|---|---|---|---|
| `version` | ubuntu-24.04 | | checks the tag's form; outputs `version` (`0.0.0-pr.<run>` on `pull_request`), `prerelease`, `commit` |
| `page` | ubuntu-24.04 | version | `go generate ./internal/webapp`, then `TRADECRAFT_REQUIRE_PAGE=1 go test ./internal/webapp/...` (its 8 MB limit), as `desktop.yml`'s `wasm` job does; uploads `internal/webapp/dist` as `page` |
| `server` | ubuntu-24.04, matrix of the seven platforms | page | downloads `page` into `internal/webapp/dist`; `CGO_ENABLED=0` (and `GOARM=7` for `linux-armv7`) builds `./cmd/tradecraft` as `tradecraft-server` and `./cmd/tradecraft-cli` as `tradecraft-cli` with the Global Constraints' flags; `package.sh` makes each archive (a top folder named after the asset; the binary, `LICENSE-MIT`, `LICENSE-APACHE`, `NOTICE`, `THIRD_PARTY_NOTICES.txt`); uploads `assets-server-<token>` and the bare Linux binaries as `docker-bin` for PR 3 |
| `collect` | ubuntu-24.04 | every build job | downloads `assets-*` into `out/`; `build/release info`; `check`; `sums`; uploads `out/` as `release` |
| `attest` | ubuntu-24.04 | collect | on a tag only: `actions/attest-build-provenance` on every file in `release`; permissions `id-token: write`, `attestations: write`, `contents: read` |
| `draft` | ubuntu-24.04 | attest | on a tag only: `gh release create v<version> --draft --verify-tag --generate-notes [--prerelease] --title "TradeCraft <version>" out/*`; permissions `contents: write` only |

The macOS server and CLI zips are made here unsigned; PR 5 moves them into its macOS job so they are signed with the app. `publish.yml` starts here with its trigger (`release: published`) and no job but a summary; PR 3 adds the image and PR 8 the page. `concurrency: release-${{ github.ref }}`; `timeout-minutes` on every job.

- [ ] **Step 1: Write the failing check:** push the branch with `release.yml`'s `pull_request` trigger and only the `version` job and a `collect` job that runs `check -families server,cli` on an empty `out/`. Expected: FAIL, naming the 14 missing archives.
- [ ] **Step 2: Implement** the jobs and `package.sh`.
- [ ] **Step 3: Run** the dry run on the pull request. Expected: every job green; the `collect` job's `check` passes; the artifacts hold 14 archives, `SHA256SUMS.txt` and `build-info.json`; `actionlint` passes.
- [ ] **Step 4: Check** a downloaded archive on the Mac: `tradecraft-server -version` (R5) prints the dry-run version and commit; run it with `-port 0`, then `curl` its `/app/build.json`: the `sha256` equals `build-info.json`'s `PageSHA256`; `/` serves the classic page; `sha256sum -c SHA256SUMS.txt` passes in the artifact folder.
- [ ] **Step 5: Commit** `git commit -m "Release workflow: the page first, server and CLI archives for seven platforms, checksums, provenance, a draft release"`

---

### Task R19: `docs/releasing.md` and the README

**Files:**
- Create: `docs/releasing.md`
- Modify: `README.md` (a "Download" section at the top of "Run it", with the server and CLI archives for now; "Verify a download")

- [ ] **Step 1: Write** `docs/releasing.md`: how to cut a release (a pull request that sets nothing, since the version comes from the tag; `git tag -s` is not required; `git tag v0.1.0 && git push origin v0.1.0`), what the workflow makes, how to look over the draft (`check`'s output, the install checks in `docs/superpowers/checks/stage-5.md`), who publishes it, what `publish.yml` does, the `release` environment (its deployment rule limited to `v*` tags, the owner as required reviewer, the tag ruleset; overview owner's list 4) and the secrets PRs 5 and 6 read (names only), that approving the environment and publishing are the owner's own clicks, how to cut a release candidate, and how to withdraw a bad release (mark it a pre-release or delete it; the image's `latest` moved back with `imagetools create`). The README: the download table so far, `sha256sum -c SHA256SUMS.txt --ignore-missing`, `gh attestation verify <file> --repo srivathsanvenkateswaran/TradeCraft`.
- [ ] **Step 2: Check** both commands on the dry run's artifacts (the attestation command after the first tag; until then, say so in the PR).
- [ ] **Step 3: Commit** `git commit -m "Releasing: how to cut, check and publish a release; README: download and verify"`

## Self-review notes

- **Checked on `main`** (2026-12-15): `internal/webapp/gen` writes `dist/build.json` with `sha256` of `app.wasm.gz`, and the server serves `build.json` under `/app/`.
- The expected list's count, 29, is one `.dmg`, 4 Windows files, 10 Linux files, 7 server and 7 CLI archives; `check` holds it, so a later change to the list is a change to `Expected` and its test.
