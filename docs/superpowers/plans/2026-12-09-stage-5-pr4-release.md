# Stage 5, PR 4: The Release Workflow, Server and CLI Archives, Checksums Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Pushing a `vX.Y.Z` tag builds the WebAssembly page once, then `tradecraft-server` and `tradecraft-cli` archives for seven platforms with the page inside, the multi-platform Docker image, `build-info.json`, `SHA256SUMS.txt` and build provenance, and creates a draft GitHub release holding exactly the expected files; a pull request that touches the release files runs the same build as a dry run.

**Architecture:** `build/release` is a small Go program that owns every rule a script could get wrong: asset names, the expected list per release, the launcher's parsing rules, the checksum file, `build-info.json`, and a `check` that compares a folder with the expected list. `.github/workflows/release.yml` calls it; per-OS packaging comes in PRs 5 to 7 as jobs of the same workflow. `publish.yml` runs when a release is published.

**Tech Stack:** Go 1.27.1, GitHub Actions (`actions/checkout`, `setup-go`, `upload-artifact`, `download-artifact`, `attest-build-provenance`, `docker/setup-buildx-action`, `docker/login-action`, `docker/build-push-action`, all pinned by SHA), `gh` on the runner with `GITHUB_TOKEN`, actionlint (pinned binary) in CI.

**Spec:** desktop design ("Packaging": asset names, checksums, tags built by GitHub Actions); parity design ("Delivery: … the release workflow build[s] it first"); stage 1c W11; overview Global Constraints, decisions 6, 11, 12, 20, "The launcher's rules, checked".

## Global Constraints

The overview's apply. For this PR:

- Branch `app/stage-5-4-release`, cut from `main` once PR 3 has merged.
- **Every name comes from `build/release`.** Scripts ask it (`go run ./build/release name …`) instead of spelling a name.
- **A dry run never publishes:** on `pull_request` the workflow uploads artifacts and runs `check`, and creates no release, pushes no image and writes no attestation.
- **Tags:** only `^v[0-9]+\.[0-9]+\.[0-9]+(-rc\.[0-9]+)?$` builds; anything else fails the first step. A tag with `-rc.` makes a pre-release.
- Permissions per job, least first: `contents: read` by default; `packages: write` only for the image push; `id-token: write` and `attestations: write` only for the attestation; `contents: write` only for creating the draft.

## Review Focus

- **The launcher reading our files** (overview Review Focus 4). Task R17 `TestAssetNamesParseAsTheLauncherDoes`, `TestServerAndCLIAreNotTheApp`, `TestNamesUseOnlyTheLaunchersCharacters`, `TestEveryAssetHasAChecksum`.
- **A stale or missing page** in a server: the `page` job failing, or a job building before it. Expected: every server job downloads the page artifact and fails without it; `build-info.json`'s page hash equals `dist/build.json`'s in every archive's server (checked by running it with `-version` … and `GET /app/build.json`). Task R18 Step 4.
- **A partial release** after a job fails. Expected: no release is created at all (the `release` job needs every other job). Task R18's job graph.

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
- Modify: `.github/workflows/desktop.yml` (an `actionlint` job over `.github/workflows/`), `build/release/docker/smoke.sh` (takes an image name, so the release job can run it on its own image)

Jobs of `release.yml`:

| Job | Runs on | Needs | Does |
|---|---|---|---|
| `version` | ubuntu-24.04 | | checks the tag's form; outputs `version` (`0.0.0-pr.<run>` on `pull_request`), `prerelease`, `commit` |
| `page` | ubuntu-24.04 | version | `go generate ./internal/webapp`; uploads `internal/webapp/dist` as `page` |
| `server` | ubuntu-24.04, matrix of the seven platforms | page | downloads `page` into `internal/webapp/dist`; `CGO_ENABLED=0` builds `./cmd/tradecraft` as `tradecraft-server` and `./cmd/tradecraft-cli` as `tradecraft-cli` with the Global Constraints' flags; `package.sh` makes each archive (a top folder named after the asset; the binary, `LICENSE-MIT`, `LICENSE-APACHE`, `NOTICE`, `THIRD_PARTY_NOTICES.txt`; for the server `README.txt` and, on Linux, `tradecraft-server.service`); uploads `assets-server-<token>` and the bare Linux binaries as `docker-bin` |
| `docker` | ubuntu-24.04 | server | Buildx for `linux/amd64,linux/arm64,linux/arm/v7` from `docker-bin`; loads the amd64 image and runs `smoke.sh` on it. Never pushes: the image is pushed when the release is published |
| `release` | ubuntu-24.04 | every job | downloads `assets-*` into `out/`; `build/release info`; `check`; `sums`; on a tag: attests `out/*`, then `gh release create v<version> --draft --verify-tag --generate-notes [--prerelease] --title "TradeCraft <version>" out/*` |

The macOS server and CLI zips are made here unsigned; PR 5 moves them into its macOS job so they are signed with the app. `publish.yml`, on `release: published`: downloads the release's three Linux server archives with `gh release download`, verifies them against `SHA256SUMS.txt`, unpacks them into the Dockerfile's `dist/server/linux-<arch>/` layout, and pushes `ghcr.io/srivathsanvenkateswaran/tradecraft-server:<version>` for the three platforms, plus `latest` when the release isn't a pre-release (`packages: write` in that job only); PR 8 adds the page's deployment. `concurrency: release-${{ github.ref }}`; `timeout-minutes` on every job.

- [ ] **Step 1: Write the failing check:** push the branch with `release.yml`'s `pull_request` trigger and only the `version` job and a `release` job that runs `check -families server,cli` on an empty `out/`. Expected: FAIL, naming the 14 missing archives.
- [ ] **Step 2: Implement** the jobs and `package.sh`.
- [ ] **Step 3: Run** the dry run on the pull request. Expected: every job green; the `release` job's `check` passes; the artifacts hold 14 archives, `SHA256SUMS.txt` and `build-info.json`; `actionlint` passes.
- [ ] **Step 4: Check** a downloaded archive on the Mac: `tradecraft-server -version` prints the dry-run version and commit; run it with `-port 0`, then `curl` its `/app/build.json`: the `sha256` equals `build-info.json`'s `PageSHA256`; `/` serves the classic page; `sha256sum -c SHA256SUMS.txt` passes in the artifact folder.
- [ ] **Step 5: Commit** `git commit -m "Release workflow: the page first, server and CLI archives for seven platforms, the image, checksums, a draft release"`

---

### Task R19: `docs/releasing.md` and the README

**Files:**
- Create: `docs/releasing.md`
- Modify: `README.md` (a "Download" section at the top of "Run it", with the server and CLI archives for now; "Verify a download")

- [ ] **Step 1: Write** `docs/releasing.md`: how to cut a release (a pull request that sets nothing, since the version comes from the tag; `git tag -s` is not required; `git tag v0.1.0 && git push origin v0.1.0`), what the workflow makes, how to look over the draft (`check`'s output, the install checks in `docs/superpowers/checks/stage-5.md`), who publishes it, what `publish.yml` does, the `release` environment and the secrets PRs 5 and 6 read (names only), how to cut a release candidate, and how to withdraw a bad release (mark it a pre-release or delete it; the image's `latest` moved back with `imagetools create`). The README: the download table so far, `sha256sum -c SHA256SUMS.txt --ignore-missing`, `gh attestation verify <file> --repo srivathsanvenkateswaran/TradeCraft`.
- [ ] **Step 2: Check** both commands on the dry run's artifacts (the attestation command after the first tag; until then, say so in the PR).
- [ ] **Step 3: Commit** `git commit -m "Releasing: how to cut, check and publish a release; README: download and verify"`

## Self-review notes

- **Checked on `origin/web/stage-1c`:** `internal/webapp/gen` writes `dist/build.json` with `sha256` of `app.wasm.gz`, and the server serves `build.json` under `/app/`.
- The expected list's count, 29, is one `.dmg`, 4 Windows files, 10 Linux files, 7 server and 7 CLI archives; `check` holds it, so a later change to the list is a change to `Expected` and its test.
