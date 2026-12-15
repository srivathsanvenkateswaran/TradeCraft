# Stage 5: Installers, the Release Workflow, Self-Hosting, the Landing Page and the ArtCraft Launcher Request Implementation Plan (overview)

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking. The tasks are in the ten files listed under "Pull requests"; this file holds what they share.

**Goal:** Anyone can download TradeCraft and run it without Go: a signed (or, until the owner has an Apple account, ad-hoc signed) universal macOS app in a `.dmg`, a per-user Windows MSI and a portable zip for x64 and arm64, a Linux AppImage, `.deb`, `.rpm`, Arch package and tarball for x86_64 and aarch64, and server-only archives and a Docker image that carry the browser version for self-hosting; every file listed in `SHA256SUMS.txt` on a GitHub release made from a `vX.Y.Z` tag; a landing page on GitHub Pages that offers the right download for the visitor's system and explains the local web version and self-hosting; and a request to list TradeCraft in the ArtCraft launcher as a community app. Before the first release, the Binance-fetched fixtures get generated contents under their own file names.

**Architecture:** One workflow, `.github/workflows/release.yml`, runs on a tag: a first job builds the WebAssembly page once (`go generate ./internal/webapp`), and every later job downloads it before building a server or desktop binary. Pure-Go jobs cross-compile `tradecraft-server` and `tradecraft-cli` for every platform; native runners build the desktop app (macOS joins arm64 and x86_64 with `lipo`; Linux builds on Ubuntu 22.04 runners of both architectures for an older glibc; Windows builds without cgo). Per-OS scripts under `build/release/<os>/` turn binaries into packages; a small Go tool, `build/release`, names assets, writes `SHA256SUMS.txt` and `build-info.json`, and checks names against the launcher's rules. The workflow creates a draft release; publishing it (the owner's click for the first one) triggers `publish.yml`, which pushes the Docker image from the release's own server archives and deploys the landing page. App-side work (version stamping and licence notices first; then the About dialog, the CLI on `internal/paths`, the first-run import, native notifications, launch at login in a bundle, an update notice) lands before the packaging that ships it.

**Tech Stack:** Go 1.27.1, `gioui.org v0.10.3`, `golang.org/x/image` (already in `go.mod`) for the icon renderer, GitHub Actions (macOS, Windows, `ubuntu-22.04`, `ubuntu-22.04-arm` runners), Apple's `codesign`, `notarytool`, `stapler`, `hdiutil`, `iconutil`, `lipo`; WiX Toolset 5 (`dotnet tool`); `github.com/tc-hib/go-winres` as a `tool` line in `go.mod` (build-time only, never linked); nFPM and appimagetool (pinned release binaries, downloaded with their checksums); Docker Buildx; GitHub Pages; `actions/attest-build-provenance`; node 22 for the landing page's one script's test. No new runtime dependency.

**Spec:** `docs/superpowers/specs/2026-12-07-parity-design.md` ("Stages", row 5: "Installers and the ArtCraft launcher request … Includes the web version in the server packages"; "How it is built": "Delivery: the page is built into the server program, compressed. The start scripts and the release workflow build it first"; anti-goals: nothing that looks licensed but isn't). `docs/superpowers/specs/2026-12-06-native-desktop-design.md` ("Packaging", all of it; "Data folder"; "Desktop and headless binaries"; "UI building blocks": notifications, the macOS menu's About; "Rendering and text": the OFL text in every package and in `NOTICE`; "Decisions to confirm" 1, 4, 5). `docs/superpowers/specs/2026-12-09-data-sources-design.md` ("Keys … where keys are stored": go-keyring "until binaries are signed (stage 5); then reconsider"; "Terms and attribution, in the app"; "A server on another machine": pairing; Risks and decision 15: the fixture). The ArtCraft launcher's rules as they stand on 2026-12-09 (see "The launcher's rules, checked"). Stage 1b's decisions 3 and 4 (the CLI's paths and the first-run import wait for stage 5), stage 3's PR 2 (launch at login: `SMAppService` once bundled), stage 4's decision 9 (Windows toasts and native macOS notifications wait for stage 5), stage 1c's W11 (the release workflow runs `go generate ./internal/webapp` first).

> **Refreshed 2026-12-15** against `main` at `eb48466e` (stage 3's PRs 1 to 8, 10 and 11, stage 1c and this stage's PRs 0 and 1 are in). What changed:
>
> - PR 0 and PR 1 are built. The order above "Files stage 5 shares" starts at PR 4, which waits for nothing.
> - Stage 3's login package is `internal/desktop/autostart`, and its `ID` is already the bundle id of decision 14. Changing the id means changing it there too, and a LaunchAgent registered under the old one stays behind.
> - Stage 3 put Launch at login and Proxy… in the main menu and not in a section of the Settings dialog. PR 2's rows follow them there.
> - The desktop now has windows, each with tabs and a shell per tab (`cmd/tradecraft-desktop/windows.go`). What PR 2 adds once per app (the update check, native notifications, the first-run screen) belongs to `desktop`, not to a shell.
>
> **Ruled by the orchestrator, 2026-12-15:** the two-track limit is replaced by the owner's rule of 2026-12-15 ("Order"); PRs 4, 5, 6, 7 and 3 stay in order because of `release.yml`. The import is offered on the first run only (PR 2). Decision 5's switch is in the main menu.

Claims about code were checked against `main` at `ddcf4df` and `origin/web/stage-1c` at `84713eb` on 2026-12-09, and again against `main` at `eb48466e` on 2026-12-15. Each task's first reading step checks them again against what has merged by then; stage 4 changes several of the files named here.

## In and out

**In.** The release workflow and its assets; the macOS app bundle, disk image, signing and notarisation (and the ad-hoc path without an Apple account); the Windows MSI and portable zip, their resources and an optional signing step; the Linux AppImage, `.deb`, `.rpm`, `.pkg.tar.zst` and tarball; server and CLI archives for every platform, a systemd unit, and a Docker image whose host's own browser becomes the host by a one-time host pairing code; checksums, build provenance, `build-info.json`; version stamping; the About dialog and third-party notices on both surfaces; what installed copies need (the CLI's paths, the first-run import, the cache folder, native notifications, launch at login from a bundle, an update notice); the generated fixture; the landing page and its deployment; the first release; the launcher request.

**Out, with where it goes.**

| Left out | Goes to |
|---|---|
| Self-replacing auto-update | Not planned (decision 5); the update notice and the launcher cover updates |
| Flatpak bundle, Snap, Windows x86, FreeBSD, Linux riscv64 | Not planned; the launcher's tarball fallback covers its own Flatpak sandbox (decision 3) |
| A WinGet package | After the launcher's WinGet route ships and says what community apps need (its ADR 0003 is a target state) |
| `cmd/tradecraft` becoming the desktop app, `start.sh` opening it | Stage 6 (the switch-over). Stage 5 only names the release binaries as they will be named then |
| A Mac App Store or Microsoft Store listing | Not planned |
| Security.framework for keys on macOS | Not planned (decision 9) |

## Global Constraints

- Stage 1b's to 4's Global Constraints still bind where a task touches their code: the wasm import rule, one writer per data folder, keys never leave the host, unknown keys kept, the README current at every merge.
- **Release names are the switch-over's names already.** The desktop app ships as `tradecraft` (built from `cmd/tradecraft-desktop`), the headless server as `tradecraft-server` (built from `cmd/tradecraft`), the command line as `tradecraft-cli`. No `cmd/` directory is renamed in stage 5.
- **Asset names** are `tradecraft-<version>-<os>-<arch>[-portable].<ext>`, `tradecraft-server-<version>-<os>-<arch>.<ext>`, `tradecraft-cli-<version>-<os>-<arch>.<ext>`, with `<version>` the tag without its `v`. Tokens: `macos-universal`; `windows-x64`, `windows-arm64`; `linux-x86_64`, `linux-aarch64`; server and CLI also `macos-arm64`, `macos-x86_64`, `linux-armv7`. Plus `SHA256SUMS.txt` and `build-info.json`. Nothing else is attached to a release.
- **The page is built first,** once, in the `page` job; every binary that serves `/app` is built from that job's `internal/webapp/dist`, and `build-info.json` records the page's SHA-256 from `dist/build.json`.
- **Builds are reproducible from the tag:** `-trimpath`, `-buildvcs=true`, `-ldflags "-s -w -X tradecraft/internal/version.Version=<version> -X tradecraft/internal/version.Commit=<sha>"`, plus `-X gioui.org/app.ID=<bundle id>` for the desktop app. `CGO_ENABLED=0` everywhere except the macOS and Linux desktop builds.
- **Secrets only in the `release` environment,** which the owner protects with themselves as required reviewer and a deployment rule that admits only `v*` tags. **Approving that environment and publishing a release are the owner's clicks, never an agent's,** although agents run `gh` under the owner's account and could; an agent stops at "waiting for review" or "draft ready" and says so. Every release job checks out with `persist-credentials: false` and sets up Go with `cache: false`. A build without the secrets still succeeds and produces unsigned (macOS: ad-hoc signed) packages, and `build-info.json` says so. No secret is ever echoed; signing scripts run with `set +x`.
- **Every GitHub Action pinned by commit SHA** with its version in a comment, as `desktop.yml` does. Downloaded tools (nFPM, appimagetool, WiX) are pinned by version and checked against a SHA-256 written in the workflow.
- **TradeCraft's own name and logo only.** No TradingView name, logo, screenshot, colour scheme presented as theirs, or wording copied from their site on the landing page, in installers or in store-like metadata. The one mention of TradingView outside the app is NOTICE's sentences, quoted whole in the About dialog and the landing page's footer: "TradeCraft is an independent project. It is not affiliated with, endorsed by, or connected to TradingView, Inc. or Part-Time Quant. "TradingView" is a trademark of TradingView, Inc." The logo's colour is the owner's decision (owner's list 8). The Lightweight Charts attribution stays inside the classic browser UI, as its licence asks.
- **Data in marketing:** the landing page and installer texts name no exchange or data provider in headlines or claims; providers appear only in a plain "where the data comes from" list that links to the README (data design, "Terms": Binance's §8.3).
- **The data folder is never touched by an installer or uninstaller.** Upgrades and removals change only the program's own files.
- No network in tests (recorded answers, `httptest`); no port 3777, 3778 or 3790 in tests; no data folder but `t.TempDir()`; no real keychain. Window tests under `caffeinate -di`, ended with the test.
- Branches and pull requests only. Commit messages are plain, with no AI attribution. The git identity is read (`git config user.email`), never set or overridden; release tags are created by the same identity.

## Decisions this plan makes where the specs are open

Each is the plan's call, stated so that the owner can overrule it. "Cost" is what a reversal takes.

1. **Tasks are R1 to R35**, so that they can't be taken for stage 4's T or stage 3's L.
2. **One universal macOS `.dmg`,** no per-architecture disk images. The launcher looks for `macos-universal` first on both Mac architectures, and a visitor's browser can't reliably tell Apple silicon from Intel, so one file serves both. The server and CLI zips are per architecture, since they are bare binaries. Cost: two more `.dmg` jobs.
3. **Linux packages:** AppImage, `.deb`, `.rpm`, `.pkg.tar.zst` (nFPM makes the last three from one file) and the tarball, for x86_64 and aarch64. The launcher picks the distribution's own format, then the AppImage; inside its own Flatpak it unpacks the tarball. No `.flatpak` bundle or Snap: each needs its own build system and runtime, and the tarball covers the launcher's sandbox. Cost: a Flatpak manifest and a job.
4. **Windows arm64 and Linux aarch64 ship from the first release** (the desktop design's decision 4 left this open). Windows arm64 is a cross-compile without cgo; Linux aarch64 uses the free `ubuntu-22.04-arm` runner. Cost: two matrix rows.
5. **No self-replacing auto-update.** The desktop app checks GitHub's latest release at most once a day and shows "TradeCraft X.Y.Z is available" with a link to the landing page; a "Check for updates" switch in the main menu, with the desktop's other settings, turns it off (ruled by the orchestrator, 2026-12-15); the server never checks. Replacing a running signed app safely needs an update framework per OS (Sparkle, MSI repair, AppImageUpdate) and signing keys the project doesn't have; the launcher, package managers and the notice cover updates. TradingView Desktop updates itself; this is a stated difference. Cost: a per-OS updater.
6. **First version `v0.1.0`,** the number `server.Version` and `cli.Version` already carry. Release candidates are `v0.1.0-rc.N`, kept as draft pre-releases that the repository's members download with `gh`, and deleted once `v0.1.0` is out; nothing is public before the owner publishes `v0.1.0`. Cost: none.
7. **Linux builds on Ubuntu 22.04** (glibc 2.35), so the binaries run on Debian 12, Ubuntu 22.04 and later, Fedora 36 and later. That rules out RHEL, Rocky and AlmaLinux 9 (glibc 2.34), Debian 11 and Ubuntu 20.04 (2.31) and older systems; the `.rpm` declares `glibc >= 2.35` so they are refused at install, and the README and page send them to `tradecraft-server` (static, no glibc) and the browser. Cost: none until 22.04 runners retire.
8. **Installed copies keep their bar cache in the OS's cache folder** (`os.UserCacheDir()/TradeCraft`: `~/Library/Caches/TradeCraft`, `%LocalAppData%\TradeCraft`, `~/.cache/TradeCraft`), not in the data folder: the default cap is 2 GB, and `%AppData%` roams with Windows profiles while `~/Library/Caches` stays out of Time Machine. Checkouts, portable copies and `TRADECRAFT_ROOT` keep `data/cache`. Cost: one field in `paths.Home`.
9. **Keys stay in go-keyring after signing.** The data design asked to reconsider once binaries are signed. Security.framework would tie items to the signed app's identity, and `tradecraft-cli`, `tradecraft-server` and start-script builds, which read the same keys, would each get an "allow access" prompt. The README's statement of the trade-off stays. Cost: a key-store backend.
10. **Docker: a one-time host pairing code** (the owner's ruling). Under Docker's bridge network the host's own browser arrives from the bridge's gateway, so it is asked to pair and can never enter keys. No address is trusted to fix this: on Docker Desktop other containers, and other machines when the port is published on every interface, also arrive from the gateway. Instead a server started with `-host-pairing` (`TC_HOST_PAIRING=1`, the image's default) prints a host code at start; the browser that types it on `/pair` is paired as the host (keys, custom indicators, pairing others). The shipped `compose.yaml` publishes on `127.0.0.1:3777`; `compose.network.yaml` publishes on every interface and sets `TC_HOST_NAME` (a new environment twin of `-host-name`), so other machines reach the pairing page instead of a 403. Cost: one flag and a second code.
11. **The Docker image** is `ghcr.io/srivathsanvenkateswaran/tradecraft-server`, `linux/amd64`, `linux/arm64` and `linux/arm/v7`, on `gcr.io/distroless/static-debian12:nonroot` pinned by digest, copying the release's own binaries (no compile in the Dockerfile), with `TRADECRAFT_ROOT=/tradecraft` as a volume, `HOST=0.0.0.0`, `PORT=3777`, `TC_HOST_PAIRING=1`. It is built and smoke-tested by every release build and pushed only when a release is published, from that release's own Linux server archives: tag `<version>`, and `latest` for a stable release. Cost: none.
12. **Server archives carry no `portable.txt`,** so an unpacked `tradecraft-server` uses the installed home and an upgrade into a new folder keeps its data. They carry `tradecraft-server.service`, a systemd unit for a Raspberry Pi or a Linux server, and a short `README.txt` whose unit instructions start by creating the `tradecraft` system user.
13. **The Windows MSI** is per-user (`%LocalAppData%\Programs\TradeCraft`, no UAC), Manufacturer "TradeCraft contributors" (the copyright holder in `LICENSE-MIT`), one fixed `UpgradeCode` written once in the `.wxs`, a Start-menu shortcut with `System.AppUserModel.ID` set to the bundle id, the install directory's id `INSTALLFOLDER` and `ARPINSTALLLOCATION` set (what the launcher passes and reads), major upgrades that keep the data folder, and `util:CloseApplication` asking a running TradeCraft to close. The portable zip ships `portable.txt` and registers nothing, so it has no OS toasts (in-app toasts and sounds still work).
14. **Package ids** use the desktop design's example, `io.github.srivathsanvenkateswaran.tradecraft`, as the macOS bundle id, the AppUserModelID, the Linux desktop-file and AppStream id, and Gio's `app.ID` (Wayland app id, X11 `WM_CLASS`). The launcher pins it for good once listed, so the owner confirms it before the first release (owner's list, 3).
15. **Notifications:** macOS uses `UNUserNotificationCenter` when the app runs from a bundle and authorisation is granted, else stage 4's `osascript`; Windows sends toasts through WinRT under the AUMID when the Start-menu shortcut exists (MSI installs), else sound and the in-app toast; Linux is unchanged.
16. **Launch at login** uses `SMAppService.mainApp` on macOS 13 and later when the app runs from a bundle, removing stage 3's LaunchAgent when it registers and falling back to it when `register()` fails; a translocated Mac app (run from Downloads) refuses with a sentence; on Linux an AppImage registers `$APPIMAGE`, not the binary inside its mount; Windows is unchanged.
17. **Licence notices are generated:** `build/notices` reads the packages each binary links (`go list -deps`), walks from each package's directory to its module's root for licence and NOTICE files (so nested licences come along), names each with an SPDX expression (from an `SPDX-License-Identifier` line, else by matching texts, else from the reviewed `build/notices/overrides.txt`), adds the non-Go parts (Go, Inter's OFL, Lightweight Charts' licence and upstream NOTICE, Quant Terminal's licence and `quant-terminal/NOTICE`), and writes `internal/notices/THIRD_PARTY_NOTICES.txt`, embedded in every binary, shown in the About dialog, served publicly at `/licenses`, and copied into every package with `LICENSE-MIT`, `LICENSE-APACHE` and `NOTICE`. CI fails when it is stale, when a licence can't be named, or when an identifier is outside the allowed list.
18. **The landing page** is static HTML and CSS in `site/`, filled at deploy time by `build/site` from the latest published release (its version, asset names and sizes, `build-info.json`'s signing state), deployed to GitHub Pages at `https://srivathsanvenkateswaran.github.io/TradeCraft/` by `publish.yml` and on pushes to `site/`. One small script picks the visitor's download; without it every download is listed. Screenshots come from the app itself on the generated bars, in both themes, made by a script. Cost: none.
19. **The generated fixture** (data design decision 15): `internal/desktop/chart/fixture/btcusdt-1h-50k.csv.gz` (50,000 hourly bars) and `quant-terminal/test/fixtures/btc-1d.json` (daily bars) keep their names and formats and get generated contents from a seeded generator whose arithmetic gives identical bytes on amd64 and arm64, so no reader changes, upstream `quant-terminal` code included; NOTICE says the daily file's contents were replaced. PR 0 runs after the open pull requests that carry golden images or measurements on the fixture have merged (#19, #20, #26, #29, #31, #33, #28) and redraws or re-measures all of them at once (its R3 lists each). The two screener fixtures are made-up rows and stay.
20. **Build provenance** through `actions/attest-build-provenance` on every asset; the README says how to check one with `gh attestation verify`. Cost: none.
21. **The launcher request** is an issue on `storytold/craft-launcher` with the entry's fields, opened after `v0.1.0` is published and the page is live, by the owner or with the owner's approval (owner's list, 5).

## Decisions for the owner

Only what this plan can't settle. Each has a default that the build follows until the owner says otherwise.

1. **Apple Developer Program** (99 USD a year). With it, the owner adds to the `release` environment: `MACOS_CERTIFICATE_P12` (the Developer ID Application certificate and key, base64), `MACOS_CERTIFICATE_PASSWORD`, `APPLE_TEAM_ID`, `APPLE_API_KEY_P8` (an App Store Connect API key, base64), `APPLE_API_KEY_ID`, `APPLE_API_ISSUER_ID`; the app is then signed, notarised and stapled, and the launcher installs it. Without it (the default): an ad-hoc signed app that macOS blocks on first open until the user clicks Open Anyway in System Settings › Privacy & Security; the launcher only opens a copy that is already there, as it does for MailCraft and NoteCraft.
2. **Windows signing.** Default none: SmartScreen shows "Windows protected your PC" until the user clicks More info › Run anyway. Options: SignPath Foundation (free for open-source projects after an application; the certificate names SignPath Foundation as publisher; needs a published code-signing policy and MFA on GitHub), Azure Artifact Signing (9.99 USD a month; individuals only in the USA and Canada; warnings fade as downloads build reputation), or an OV certificate from a CA. The owner applies or subscribes and adds that service's secrets.
3. **The bundle id,** `io.github.srivathsanvenkateswaran.tradecraft` unless the owner has a domain to use instead. It can't change after the launcher lists the app.
4. **Repository settings only an admin can change:** Pages' source set to "GitHub Actions"; the `release` environment with the owner as required reviewer and its deployment rule limited to `v*` tags; a tag ruleset so only the owner (and admins) can create `v*` tags; "Prevent self-review" left off, since agents push tags under the owner's account and the owner must still be able to approve; the `tradecraft-server` package on GHCR made public after its first push; optionally a custom domain for the page.
5. **Publishing:** the click that publishes `v0.1.0` from its draft, and the launcher request, which goes out under the owner's GitHub account (its text is in `docs/launcher-request.md` for review first), including the byline the launcher shows as publisher (default "TradeCraft contributors").
6. **Test machines:** a Windows 11 PC (the stage 1a laptop) and a Linux desktop or VM for the install checks in R33; an Intel Mac if one is at hand (else Rosetta on the reference Mac, marked).
7. **The name on signatures.** An individual Apple Developer ID shows "Developer ID Application: <your legal name> (TEAMID)" in Gatekeeper's dialogs and to the launcher's maintainers, and an OV certificate shows the legal name on Windows. SignPath Foundation (publisher "SignPath Foundation") and an Apple organisation account (which needs a D-U-N-S number) avoid showing it. Choose items 1 and 2 knowing this.
8. **The logo's colour.** The icon in every installer, the launcher's `color` and the landing page's buttons and links use the logo tile's `#2962ff`, which `docs/BRAND.md` calls "TradingView blue". Your rule is that only the logo and name differ from TradingView, so the logo has to be clearly TradeCraft's own: keep `#2962ff` in the logo, or pick a colour of TradeCraft's own for the logo (and so the icon, the launcher entry and the page). The app's TradingView-style interface colours are not affected either way. Until you decide, the build uses `#2962ff` from one constant that `build/icons`, the page and the launcher request read.

## The launcher's rules, checked

Read on 2026-12-09 from `storytold/craft-launcher` (`docs/install-sources.md`, `docs/hosted-catalog.md`, `docs/releasing.md`, `docs/adr/0003-winget-is-the-windows-install-channel.md`, `crates/core/src/platform.rs`, `catalog.rs`, `distro.rs`, `release.rs`, the README) and from a listed community app's latest release. What changed since the desktop design and what the plan does:

| Rule now | Plan |
|---|---|
| `parse_asset_name` reads `<stem>-<version>-<os>-<arch>[-portable].<ext>`; the version must start with a digit, so `tradecraft-server-…` and `tradecraft-cli-…` aren't the app | Global Constraints' names; R17 `TestAssetNamesParseAsTheLauncherDoes` |
| Mac tokens: arm64 looks for `macos-universal`, `macos-aarch64`, `macos-arm64`, `macos-x86_64`; x64 for `macos-universal`, `macos-x86_64` | Decision 2 |
| Windows x64: `windows-x64`, `windows-x86`; arm64: `windows-arm64`, `windows-x64`, `windows-x86`. Kinds: `.msi`, then `-portable.zip` | Decision 13 |
| Linux: the distribution's own package (`.deb`, `.rpm`, `.pkg.tar.zst`), else AppImage, else (inside its Flatpak) host Flatpak or the tarball with `bin/<app>` and `share/…` | Decision 3 |
| Every download checked against `SHA256SUMS.txt`; asset URLs must be `https://github.com/<repo>/releases/download/<tag>/<name>`; names only `[A-Za-z0-9._+-]` | R17 |
| `mac_team`: with none, the launcher installs nothing on macOS and only opens a copy | Owner's list, 1 |
| A community app has its own repo, bundle id, site and publisher; it is added by maintainer review and a launcher release, never by the signed catalog | R35 |
| Windows target state: WinGet, falling back to the MSI through `msiexec` | "In and out": later |
| Requests carry `ArtCraft-Launcher/<version>` and no personal details | Nothing for TradeCraft to do |

## Data folder per OS

Unchanged from the desktop design's rules (`internal/paths`), stated here because installers make rule 5 the common case:

| Copy | Home (`data/`, `custom/`) | Bar cache (decision 8) |
|---|---|---|
| macOS app | `~/Library/Application Support/TradeCraft` | `~/Library/Caches/TradeCraft` |
| Windows MSI | `%AppData%\TradeCraft` | `%LocalAppData%\TradeCraft` |
| Windows portable zip | the zip's folder (`portable.txt`) | `data\cache` there |
| Linux packages and AppImage | `$XDG_CONFIG_HOME/TradeCraft` (`~/.config/TradeCraft`) | `$XDG_CACHE_HOME/TradeCraft` (`~/.cache/TradeCraft`) |
| Launcher's Flatpak, tarball | the same rule under the `HOME` the launcher sets | the same |
| `tradecraft-server` archive | as the OS's row above (installed rule) | as above |
| Docker | `/tradecraft` (`TRADECRAFT_ROOT`, a volume) | `/tradecraft/data/cache` |
| systemd unit from the server archive | `/var/lib/tradecraft` (`TRADECRAFT_ROOT`) | `/var/lib/tradecraft/data/cache` |
| Source checkout | the checkout | `data/cache` |

`QT_DATA_DIR` and `TRADECRAFT_ROOT` still win. The desktop app, a server archive and the CLI on one machine share the installed home and its lock.

## Differences from TradingView that stay

| Difference | Reason |
|---|---|
| No self-updating; a notice and a link | Decision 5 |
| Unsigned (macOS: ad-hoc) downloads until the owner provides signing | Owner's list, 1 and 2 |
| The About dialog lists open-source licences and data notices | Licences and the data design's terms |
| A server-only download and a Docker image | TradeCraft serves its web version itself (parity design) |
| An earlier folder can be imported on the first run only, not into an app that has data | The state, the server and the lock are open on the folder while the app runs (ruled by the orchestrator, 2026-12-15) |

## Review Focus

The inputs and conditions the specs don't spell out that are most likely to bite somebody, most likely first. Each has its test in the task that owns the code.

1. **An upgrade over an installed copy while it runs, and an uninstall.** Expected: the MSI asks to close TradeCraft and then replaces it; a `.deb` or `.rpm` upgrade replaces `/usr/bin/tradecraft` and the running copy keeps working until it quits; dragging a new `.app` over the old one works; no upgrade or removal touches the data folder. Task R25 `install-test.ps1` (install, write a file into the data folder, upgrade, uninstall: the file is still there), R28 `install-test.sh` (the same with `apt`, `dnf`, `pacman`).
2. **Docker: another container or machine reaching the port** (published on every interface, `host.docker.internal`, a forged `Host: localhost`). Expected: it gets the pairing page; only a browser holding the host code's cookie is the host. Task R14 `TestNoAddressIsTheHost`, `TestTheOrdinaryCodeIsNotTheHost`, R15 `smoke.sh` (a second container).
3. **An unsigned Mac download on Apple silicon.** Expected: the app is ad-hoc signed so it isn't "damaged"; after Open Anyway it starts; the README and the page say the steps. Task R21 `verify.sh` (`codesign -dv` shows `adhoc` without secrets, Developer ID with them; both slices start with `-version`).
4. **The launcher reading the release:** a name it parses as the app that isn't, a missing checksum line, a file name with a character it refuses. Task R17 `TestAssetNamesParseAsTheLauncherDoes`, `TestEveryAssetHasAChecksum`, `TestNamesUseOnlyTheLaunchersCharacters`.
5. **A Linux machine without a GUI library,** including GLES and the Vulkan loader, which Gio opens with `dlopen` and `ldd` never lists. Expected: the `.deb`, `.rpm` and Arch package declare GLES as a hard dependency and Vulkan and the desktop portal as recommended, beside everything `ldd` lists; the install tests start a real window under Xvfb; the README and the page name the libraries for the AppImage and tarball and point servers to `tradecraft-server`. Task R28 `check-deps.sh`, `install-test.sh`.

## What stage 5 needs from stages 1c to 4

- **PRs 0 and 1 are merged** (#52 and #40), and so is stage 1c (#19). PR 4 needs nothing else and can start. The lines on PR 0 and PR 1 below are what they waited for.
- **PR 0** waits for the open pull requests that carry golden images or measurements on the fixture: #19 (stage 1c), #20, #26, #29, #31, #33 (stage 2) and #28 (stage 3 PR 1 in the page). Later stage 2, 3 and 4 pull requests are cut after it and draw on the generated bars. From stage 2's code: stage 2's joined branch (`origin/app/stage-2-join`) holds 220 chart and 240 shell golden images (`internal/desktop/chart/testdata/golden`, `internal/desktop/shell/testdata/golden`); PR 0 redraws every one.
- **PR 1** needs nothing unmerged and can start now.
- **PRs 4, 5, 6 and 7** wait for stage 1c (#19): the release's `page` job and the server's `/app` need `internal/webapp`.
- **PR 3** waits for #19 and stage 4's PR 2 (`tradecraft keys`, the `secrets.json` fallback, `TC_KEY_*`, the subcommand dispatch in `cmd/tradecraft`), and comes after PR 7 because it adds the Docker job to `release.yml`.
- **PR 2** opens with the About dialog (R7), which waits for stage 4's PR 7 (the main menu and dialog registries) and PR 12 (FRED's notice).
- **PR 2** as a whole waits for all of stage 4: native notifications replace stage 4's `internal/desktop/notify` backends (T29), the first-run import uses `gioui.org/x/explorer` (stage 4 PR 7) and `internal/keys` (stage 4 PR 2), the cache folder moves `internal/barstore`'s root (stage 4 PR 4), launch at login extends stage 3's PR 2 (`internal/desktop/autostart`).
- **PR 8** needs PR 0 (merged; screenshots on generated bars), PR 2, PR 3 (the self-hosting section) and PR 7 (the full asset list). It is tested against a recorded release; the deployed page shows the no-release variant until `v0.1.0` is published.
- **PR 9** needs every other stage 5 pull request and stage 4 merged: the first release is the app with stage 4 in it. Stage 3's PR 9 (templates) and PR 12 (the page and the checks) aren't merged yet either, and come before it.

## Pull requests

Each has its own branch, cut from `main` when what it needs has merged.

| PR | Branch | Plan file | Tasks | Count | Usable result |
|---|---|---|---|---|---|
| 0 | `app/stage-5-0-fixtures` | `2026-12-09-stage-5-pr0-fixtures.md` | R1 to R4 | 4 | No market data in the repository: generated contents under the old file names; every golden image, test, benchmark and perf document that used them redrawn or re-measured |
| 1 | `app/stage-5-1-about` | `2026-12-09-stage-5-pr1-about.md` | R5, R6, R8 | 3 | One version stamped into every binary with `-version`; generated third-party notices with SPDX expressions; `/licenses` |
| 2 | `app/stage-5-2-installed` | `2026-12-09-stage-5-pr2-installed.md` | R7, R9 to R13 | 6 | The About dialog on both surfaces; installed copies work as the desktop design says: the CLI finds them, the first run imports (keys too), the cache sits in the OS's cache folder, native notifications, launch at login, the update notice |
| 3 | `app/stage-5-3-docker` | `2026-12-09-stage-5-pr3-docker.md` | R14 to R16 | 3 | The host pairing code; the Dockerfile, both compose files, the systemd unit and server README; the image built by the release and pushed on publishing; self-hosting in the README |
| 4 | `app/stage-5-4-release` | `2026-12-09-stage-5-pr4-release.md` | R17 to R19 | 3 | A tag builds the page, server and CLI archives for seven platforms, checksums, provenance and a draft release, with split permissions |
| 5 | `app/stage-5-5-macos` | `2026-12-09-stage-5-pr5-macos.md` | R20 to R23 | 4 | Icons from the logo; the universal `.app` in a `.dmg`, signed and notarised when the secrets exist, ad-hoc otherwise |
| 6 | `app/stage-5-6-windows` | `2026-12-09-stage-5-pr6-windows.md` | R24 to R26 | 3 | The MSI and portable zip for x64 and arm64, with icon, version resource, AUMID shortcut, install tests and the signing hook |
| 7 | `app/stage-5-7-linux` | `2026-12-09-stage-5-pr7-linux.md` | R27 to R29 | 3 | AppImage, `.deb`, `.rpm`, `.pkg.tar.zst` and tarball for x86_64 and aarch64, with desktop file, AppStream data and install tests |
| 8 | `app/stage-5-8-site` | `2026-12-09-stage-5-pr8-site.md` | R30 to R32 | 3 | The landing page on GitHub Pages with the visitor's download, the web version and self-hosting |
| 9 | `app/stage-5-9-first-release` | `2026-12-09-stage-5-pr9-first-release.md` | R33 to R35 | 3 | `v0.1.0-rc.1` checked on each OS, `v0.1.0` published, the launcher request |

35 tasks.

### Order, and what can run side by side

```
merged:                                PR 0 (#52), PR 1 (#40)
now:                                   track A: PR 4 ── PR 5 ── PR 6 ── PR 7
after stage 4's PR 2 and PR 7:         track A: PR 3
after stage 4:                         track B: PR 2 ── PR 8 (needs PR 0, PR 3 and PR 7)
after both tracks:                     PR 9
```

- **The owner's rule of 2026-12-15: as many tracks at once as quality allows, across all stages, as long as they share no files beyond `README.md`, the generated icons (`icons_gen.go`) and the golden images;** each agent in its own worktree, one agent at a time on the owner's Chrome or TradingView Desktop (ruled by the orchestrator, 2026-12-15). PRs 4, 5, 6, 7 and 3 stay in this order because each edits `release.yml`. A file that the lines below name as shared with stage 4 means the second of the two waits. One is close: PR 4 and stage 4's PR 2 both add a package to the `core` job's list in `.github/workflows/desktop.yml`.
- **Files stage 5 shares with stage 4 and stage 1c,** a few lines each at a named place, for the controller to merge when the second lands: `internal/server/server.go` (PR 1's version line, PR 3's `HostPairing` and context mark; stage 4's PRs 3 and 4 add start-up lines, stage 1c changes it too); `internal/server/pairing.go` (PR 3; stage 4's PR 12 adds pairing rows through routes); `cmd/tradecraft/main.go` (PR 1's `-version`, PR 3's flags; stage 4's PR 2 adds `keys`, stage 1c changes start-up); `internal/cli/commands.go` (PR 1's `version`; stage 4's PR 2 adds `keys`); the providers' `TradeCraft/<version>` User-Agent (PR 1's `version.UserAgent()`; stage 4's PR 1 declares the headers); `internal/desktop/shell/golden_test.go` and the golden images (PR 0; stage 2's later PRs and stage 3 and 4 add cases). PR 0 no longer touches `internal/providers`: the file names stay.
- **Track A is one PR after another** because PRs 4 to 7 and then 3 each add jobs to `release.yml`. PR 0 is in track B because it waits for the open stage 1c, 2 and 3 pull requests, not for stage 5's.
- **Files both tracks change,** a few lines each: `README.md`; `NOTICE` (PR 0's fixture sentence, PR 1's notices line); `.github/workflows/desktop.yml` (PR 0's fixture check in the macOS job, PR 1's notices check, PR 3's `docker` job, PR 4's `actionlint`).
- **Comparing with TradingView** happens only in R7 (the About window, on TradingView Desktop through Computer Use). Nothing else in stage 5 has a TradingView counterpart.

## File map

| Path | Responsibility | PR |
|---|---|---|
| `internal/desktop/chart/fixture/` (`fixture.go`, `synth.go`, `gen/main.go`, `btcusdt-1h-50k.csv.gz` with generated contents), `cmd/tradecraft-desktop/` tests and usage text | Generated hourly bars | 0 |
| `quant-terminal/test/fixtures/btc-1d.json` (generated contents), `NOTICE` | Generated daily bars | 0 |
| `internal/version/` | `Version`, `Commit`, `UserAgent` | 1 |
| `build/notices/`, `internal/notices/` | Third-party notices, generated and embedded | 1 |
| `internal/server/routes_licenses.go`, `build/notices/overrides.txt`, `web/vendor/lightweight-charts.NOTICE` | `/licenses`, the licence overrides, the upstream NOTICE | 1 |
| `internal/desktop/shell/about.go` | The About dialog | 2 |
| `internal/paths/paths.go`, `internal/cli/backend.go` | The cache folder; the CLI on `internal/paths` | 2 |
| `internal/desktop/shell/firstrun.go`, `internal/importhome/` | The first-run import | 2 |
| `internal/desktop/notify/native_darwin.m`, `native_windows.go`, `internal/desktop/autostart/smapp_darwin.m` | Native notifications, launch at login | 2 |
| `internal/update/`, `internal/desktop/shell/updatenotice.go` | The update notice | 2 |
| `internal/server/pairing.go`, `pairing_page.go`, `server.go`, `cmd/tradecraft/main.go` | The host pairing code, `TC_HOST_NAME` | 3 |
| `build/release/docker/` (`Dockerfile`, `compose.yaml`, `compose.network.yaml`, `smoke.sh`), `build/release/server/` | Docker and the server archive's extras | 3 |
| `build/release/*.go` | Asset names, checksums, `build-info.json`, the launcher check | 4 |
| `.github/workflows/release.yml`, `publish.yml`, `docs/releasing.md` | The release | 3 to 8 |
| `build/icons/`, `build/release/icons/` | Icons from the logo | 5 |
| `build/release/macos/` | `Info.plist.in`, `entitlements.plist`, `bundle.sh`, `sign.sh`, `notarize.sh`, `dmg.sh`, `verify.sh` | 5 |
| `build/release/windows/`, `cmd/tradecraft-desktop/winres/` | `tradecraft.wxs`, `package.ps1`, `sign.ps1`, `install-test.ps1`, `portable.txt`; the exe's resources | 6 |
| `build/release/linux/` | `nfpm.yaml`, `<bundle id>.desktop`, `<bundle id>.metainfo.xml`, `AppRun`, `package.sh`, `check-deps.sh`, `install-test.sh` | 7 |
| `site/`, `build/site/` | The landing page and its generator | 8 |
| `docs/superpowers/checks/stage-5.md`, `docs/launcher-request.md` | The checks and the request | 9 |
| `README.md` | Current at every merge | every PR |

## Names used across files

Defined in the task named; later tasks use them as written.

- `version` (R5): `Version string` (default `"0.1.0-dev"`), `Commit string`, `UserAgent() string` (`"TradeCraft/" + Version`), `Short() string`, `Line(binary string) string`.
- `notices` (R6): `Text() string`, `Modules() []Module`, `Module{Path, Version, License string}` (`License` an SPDX expression); route `GET /licenses` (R6).
- `paths` (R9): `Home.CacheDir string`, filled by `Resolve` from `Home.Kind` (`Installed`: `Env.UserCacheDir()/TradeCraft`; else `DataDir/cache`), `Env.UserCacheDir func() (string, error)`.
- `importhome` (R10): `Source(picked string) (string, error)`, `Import(root string, to paths.Home, now time.Time, open func(paths.Home) (*keys.Keys, error)) (Report, error)`, `Report{From string; Files, Keys, KeysToEnter []string}`, `ErrNotTradeCraft`, `ErrHasState`.
- `notify` (R11): `Desktop.Native() bool`; stage 3's `internal/desktop/autostart` keeps its names (`Enabled(exe)`, `Set(on, exe)`, `ID`) and gains the `SMAppService` path, `$APPIMAGE` and the translocation check.
- `update` (R12): `Checker`, `New(Options) *Checker`, `Options{Repo, Current string; Client *http.Client; Every time.Duration; Now func() time.Time; State string}`, `Checker.Check(ctx) (Release, bool, error)`, `Release{Version, URL string}`.
- `server` (R14): `Config.HostPairing bool`, `Pairing.HostCode() (string, time.Time)`, `Browser.Host bool`; `POST /api/pairing/host-code`; flags `-host-pairing` (`TC_HOST_PAIRING`), `-host-name` (now also `TC_HOST_NAME`).
- `build/release` (R17): `Asset{App, Version, OS, Arch, Kind string}`, `(Asset).Name() string`, `ParseLikeLauncher(name, stem string) (Asset, bool)`, `WriteSums(dir string) error`, `BuildInfo{Version, Commit, Go, PageSHA256 string; MacSigned bool; WindowsSigning string}`.
- `build/site` (R31): `Release{Version string; Assets []SiteAsset; Info BuildInfo}`, `SiteAsset{Name string; Size int64; OS, Arch, Kind string}`, `Render(r *Release, w io.Writer) error` (`r == nil`: no release yet); `site/pick.js` `pick({ua, platform, arch}) → {os, arch}`.

## The specs' stage 5, item by item

| The specs say | Tasks |
|---|---|
| Installers; release workflow; tags `vX.Y.Z` built by GitHub Actions | R17 to R29, R33, R34 |
| The page built first by the release workflow | R18 (`page` job) |
| Server packages include the web version | R18 (server archives), R15 (Docker image) |
| Asset names, launcher tokens, `SHA256SUMS.txt` | R17 |
| macOS: Developer ID, hardened runtime, `notarytool`, stapled; universal with `lipo` | R21, R22 |
| Windows: per-user MSI with WiX, AUMID shortcut, portable zip with `portable.txt` | R24, R25 |
| Linux: tarball with `bin/` and `share/`, AppImage, `.deb`, `.rpm` | R27, R28 |
| Ids: binary and stem `tradecraft`, own bundle, Flatpak and desktop-file ids, own MSI publisher | R21, R25, R27; owner's list 3 |
| The ArtCraft launcher request after maintainer review | R35 |
| Data folder per OS; first run of an installed copy | R9, R10 |
| The OFL text in every package and in `NOTICE` | R6, R21, R25, R27 |
| Keys: reconsider after signing | Decision 9, R13 |
| Terms and attribution in the app (about box) | R7 |
| Binance fixture replaced by generated bars | R1 to R3 |
| Stage 1b decisions 3 and 4, stage 3's `SMAppService`, stage 4's Windows toasts | R9, R10, R11 |
| The landing page (owner, with stage 5) | R30 to R32 |

## Exit checks

The stage is done when, on the published `v0.1.0`:

- every asset in the Global Constraints' list is attached, `sha256sum -c SHA256SUMS.txt` passes, `gh attestation verify` passes for each, and `build-info.json` states the signing that was done;
- the `.dmg` installs and starts on the reference Mac (and an Intel Mac or Rosetta), signed and stapled when the owner has provided the Apple secrets, through Open Anyway when not;
- the MSI installs, upgrades from the release candidate and uninstalls on Windows 11 x64 without a UAC prompt, the portable zip runs from a USB stick's folder, and a toast appears from an alert;
- the AppImage, `.deb`, `.rpm` and Arch package install and start on Ubuntu 24.04, Debian 12, Fedora and Arch (containers for installation, one desktop for the window);
- `tradecraft-server` serves `/app` and `/` from the archive on macOS, Linux and a Raspberry Pi (arm64), and from `docker compose up` on macOS and Linux, where the host's browser becomes the host with the host code from `docker compose logs` and a second machine (with `compose.network.yaml`) is asked to pair with the ordinary code;
- the landing page offers the right download on macOS, Windows, Linux and a phone (which gets the list), and passes its checks;
- the owner's checklist in `docs/superpowers/checks/stage-5.md` is ticked and the launcher request is open.

## Self-review notes

- **The launcher was read again** on 2026-12-09, not taken from the desktop design: Linux now prefers the distribution's package over the AppImage, Windows is moving to WinGet, and macOS tokens accept per-architecture names. The table above records what changed; decisions 2 to 4 follow from it.
- **Claims about existing code** checked on `main` at `ddcf4df`: `server.Version` and `cli.Version` are both `"0.1.0"`; `fromHost` requires a loopback peer, a loopback `Host`, HTTP/1.1 or later and no proxy header; `hostAllowed` accepts loopback names, `HostNames` and the machine's own addresses only; `cmd/tradecraft` reads `HOST` and `PORT`; `paths.Resolve` applies `QT_DATA_DIR`, `TRADECRAFT_ROOT`, `portable.txt`, checkout, then `os.UserConfigDir()/TradeCraft`; `httpx.Offline` (`QT_OFFLINE=1`) serves `quant-terminal/test/fixtures/btc-1d.json` through `providers.FixtureDir`; five Go test files (`ta`, `backtest`, `quant`, `customjs`, `providers`), `quant-terminal/lib/providers.js` and six of its JS tests read that file; `fixture.Symbol` is the desktop's `-symbol` default; `-shell -fixture` opens the whole window on a fixture with no server; `desktop.yml` pins actions by SHA. On `origin/web/stage-1c`: `internal/webapp/gen` writes `dist/app.wasm.gz`, `wasm_exec.js` and `build.json` with the gzip's SHA-256, and the start scripts run `go generate ./internal/webapp` first.
- **The review of 2026-12-09** (`.superpowers/plan-review.md`, not in the repository) was checked point by point in the code, the module cache and the launcher's sources, and taken in with the owner's rulings: the order against #19 and stage 4 (I1); the fixture keeping its file names, with every dependent listed (I2); GLES and Vulkan opened by `dlopen` (I3); nested and dual licences, overrides, the upstream NOTICE files (I4); the host pairing code in place of the gateway's address, `TC_HOST_NAME`, the systemd user (I5); keys in the import (I6); launch at login for AppImage and translocated apps (I7); approvals and publishing as the owner's clicks, the tag-limited environment, split permissions (I8); the owner's list (I9); and every Minor point. None was rejected.
- **Proportion.** Stage 5 is mostly scripts and workflow, which tests reach poorly; where a unit test can pin a rule (names, checksums, the host code, notices, the update check, the page's pick) the task names it, and the rest end in a check that runs the package on its OS.
