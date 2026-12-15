# Stage 5, PR 5: Icons, and the macOS App, Disk Image, Signing and Notarisation Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** The logo becomes every icon the packages need; the release workflow builds `TradeCraft.app` as one universal binary (arm64 and x86_64) in `tradecraft-<version>-macos-universal.dmg`, signed with a Developer ID, with the hardened runtime, notarised and stapled when the owner's Apple secrets are in the `release` environment, and ad-hoc signed otherwise; the macOS server and CLI zips are signed and notarised the same way.

**Architecture:** `build/icons` draws docs/BRAND.md's mark with `golang.org/x/image/vector` at every size and writes PNGs, an `.iconset`, an `.ico` and the SVG into `build/release/icons/`, committed and checked for staleness. `build/release/macos/` holds a plist template and the scripts `bundle.sh` (lipo, plist, icon, licences), `sign.sh` (a temporary keychain, `codesign`), `notarize.sh` (`notarytool` with an App Store Connect API key, `stapler`), `dmg.sh` (`hdiutil`), plus `verify.sh`, which the workflow runs on what it made. A `macos` job in `release.yml` runs them on a macOS runner.

**Tech Stack:** Go 1.27.1 with cgo and Apple clang (cross-compiling x86_64 on the arm64 runner with `-arch x86_64`), `lipo`, `iconutil`, `codesign`, `security`, `xcrun notarytool`, `xcrun stapler`, `hdiutil`, `spctl`; `golang.org/x/image/vector` (already in `go.mod`).

**Spec:** desktop design ("Packaging": "macOS needs a Developer ID … signed with a Developer ID, hardened runtime, notarised with `notarytool` and stapled"; "one macOS runner builds arm64 and x86_64 and joins them into a universal binary with `lipo`"; "Decisions to confirm" 5); docs/BRAND.md (the mark's geometry and colour); overview decisions 2, 14, owner's list 1 and 3.

> **Refreshed 2026-12-15** against `main` at `eb48466e`. What changed:
>
> - The desktop app has more AppKit code than when this was written: several windows, tabs in the title bar, the Dock's reopen. The hardened-runtime check names it.
> - The bundle id is also in `internal/desktop/autostart`, so it isn't one line in the workflow.
> - `golang.org/x/image` is in `go.mod`; `-version` exists and opens no window. The rest holds.

## Global Constraints

The overview's apply. For this PR:

- Branch `app/stage-5-5-macos`, cut from `main` once PR 4 has merged.
- **The icon is BRAND.md's mark and nothing else:** the rounded tile and the white T-candlestick, geometry from the SVG there, scaled; the tile's colour is one constant, `#2962ff` until the owner decides the logo's colour (overview owner's list 8), which the page and the launcher request read too. On macOS the tile sits on Apple's icon grid (824 px of a 1,024 px canvas, centred), elsewhere it fills the canvas.
- **Approving the `release` environment is the owner's click only;** an agent stops at "waiting for review".
- **Secrets are read only by `sign.sh` and `notarize.sh`,** written to files under `$RUNNER_TEMP` with mode 0600 and removed in an `always()` step, with the temporary keychain.
- **Without secrets the build still passes,** ad-hoc signs, and `build-info.json` says `MacSigned: false`.

## Review Focus

- **An unsigned download on Apple silicon** (overview Review Focus 3). Task R21 `verify.sh`.
- **The x86_64 slice** that nobody runs on the arm64 runner. Expected: `arch -x86_64 TradeCraft.app/Contents/MacOS/tradecraft -version` prints the version under Rosetta on the runner. Task R21 `verify.sh`.
- **Hardened runtime refusing something the app does** (cgo, the Metal layer, the notification centre, `SMAppService`). Expected: a notarised build opens its windows with the tab strip in the title bar (`internal/desktop/nativewin`, `macmenu`, `quit`, `pinch` and `visible` reach into AppKit through cgo), opens the last window again from the Dock, fires a notification and registers its login item on the reference Mac; an entitlement is added only for a refusal seen, with its reason. Task R22 Step 5.

---

### Task R20: Icons from the logo

**Files:**
- Create: `build/icons/main.go`, `main_test.go`, `build/release/icons/` (generated: `tradecraft-{16,24,32,48,64,128,256,512,1024}.png`, `macos-1024.png` and the `TradeCraft.iconset/` sizes, `tradecraft.ico`, `tradecraft.svg`)

**Interfaces:**
- Produces: the files above, which R21, R24, R27 and R30 read. `go run ./build/icons [-check]`.

- [ ] **Step 1: Write the failing tests:** `TestIconsAreCurrent` (generate into a temp folder; byte-equal to the committed files); `TestTheTileColour` (the centre-left pixel of the 256 icon is the tile constant); `TestTheMarkIsWhite` (pixels on the crossbar, stem and body are white at 256); `TestMacIconSitsOnTheGrid` (in `macos-1024.png`, rows 0 to 99 are transparent and the tile starts at 100); `TestTheIcoHoldsSixSizes` (16, 24, 32, 48, 64, 256, PNG-encoded entries); `TestTheSVGIsBrandsMark` (the SVG's shapes equal BRAND.md's code block).
- [ ] **Step 2: Run** `go test ./build/icons/`. Expected: FAIL.
- [ ] **Step 3: Implement,** and run `go run ./build/icons`. Look at the 16, 32 and 1024 images.
- [ ] **Step 4: Run** `go test ./build/icons/`. Expected: PASS.
- [ ] **Step 5: Commit** `git commit -m "Icons for every package, drawn from the logo"`

---

### Task R21: The universal app and the disk image

**Files:**
- Create: `build/release/macos/Info.plist.in`, `entitlements.plist`, `bundle.sh`, `dmg.sh`, `verify.sh`
- Modify: `.github/workflows/release.yml` (a `macos` job on `macos-latest`, needs `page`; the macOS server and CLI zips move here from the `server` job), `build/release/assets.go` only if a name changes (it shouldn't)

`Info.plist.in`: `CFBundleIdentifier` the bundle id, `CFBundleName` and `CFBundleDisplayName` TradeCraft, `CFBundleExecutable` tradecraft, `CFBundleIconFile` TradeCraft, `CFBundlePackageType` APPL, `CFBundleShortVersionString` the version without any pre-release part, `CFBundleVersion` the full version, `LSMinimumSystemVersion` the oldest macOS that Go 1.27.1 supports (from Go's release notes; the same value as `MACOSX_DEPLOYMENT_TARGET`), `LSApplicationCategoryType` `public.app-category.finance`, `NSHighResolutionCapable` true, `NSHumanReadableCopyright` "© 2026 TradeCraft contributors. MIT or Apache-2.0.". `entitlements.plist`: an empty dictionary until R22 Step 5 shows a need.

`bundle.sh <version> <arm64 binary> <x86_64 binary> <out>`: `lipo -create`, the plist, `iconutil -c icns` from the iconset, `Contents/Resources/` with `LICENSE-MIT`, `LICENSE-APACHE`, `NOTICE`, `THIRD_PARTY_NOTICES.txt`; then `codesign --force --deep --sign -` (ad-hoc), which `sign.sh` replaces when an identity exists. `dmg.sh <app> <out.dmg>`: a staging folder with the app and an `/Applications` link, `hdiutil create -volname TradeCraft -fs HFS+ -format UDZO -imagekey zlib-level=9`. `verify.sh <app> <dmg> [--signed]`: `lipo -archs` is `x86_64 arm64`; both slices run `-version` (`arch -x86_64` and `arch -arm64`); `codesign --verify --strict --deep`; ad-hoc: `codesign -dv` says `Signature=adhoc`; signed: the team id, `flags=0x10000(runtime)`, `spctl -a -t exec -vv` says `Notarized Developer ID`, `xcrun stapler validate` on app and dmg; `hdiutil verify` on the dmg.

The build: `CGO_ENABLED=1 GOARCH=arm64` and `CGO_ENABLED=1 GOARCH=amd64 CC="clang -arch x86_64" CGO_CFLAGS=-mmacosx-version-min=<min> CGO_LDFLAGS=-mmacosx-version-min=<min>` of `./cmd/tradecraft-desktop` with the page from the `page` artifact, `-o tradecraft`, and `-X gioui.org/app.ID=<bundle id>`.

- [ ] **Step 1: Write the failing check:** the `macos` job running `verify.sh` on a missing app, in the pull request's dry run. Expected: FAIL.
- [ ] **Step 2: Implement** the scripts and the job.
- [ ] **Step 3: Run** the dry run. Expected: `verify.sh` passes ad-hoc; the `collect` job's `check -families macos,server,cli` passes.
- [ ] **Step 4: Check by hand** on the reference Mac: download the dry run's `.dmg` with Safari (so it is quarantined), open it, drag the app to Applications, double-click: macOS blocks it; System Settings › Privacy & Security › Open Anyway, then it starts, on the installed home, with the first-run screen (after PR 2). Write the exact steps and macOS's exact wording as seen into the PR, for the README.
- [ ] **Step 5: Commit** `git commit -m "macOS: a universal TradeCraft.app in a disk image, ad-hoc signed without an Apple account"`

---

### Task R22: Signing and notarisation

**Files:**
- Create: `build/release/macos/sign.sh`, `notarize.sh`
- Modify: `.github/workflows/release.yml` (the `macos` job's `environment: release` on tags only; the steps run when `MACOS_CERTIFICATE_P12` is set), `build/release/info.go`'s caller (`-mac-signed`)

`sign.sh`: a keychain in `$RUNNER_TEMP` with a random password; `security import` of the `.p12` with `-T /usr/bin/codesign`; `security set-key-partition-list -S apple-tool:,apple:`; the identity found with `security find-identity -v -p codesigning` matching "Developer ID Application" and `APPLE_TEAM_ID`; `codesign --force --options runtime --timestamp --entitlements entitlements.plist --sign <identity>` on the app (inner binary first, then the bundle, no `--deep`) and on the server and CLI binaries before they are zipped; the dmg is signed with `codesign --timestamp --sign <identity>` only, since `--options runtime` and entitlements apply to code, not disk images. `notarize.sh <file>`: the `.p8` to a 0600 file, `xcrun notarytool submit <file> --key … --key-id … --issuer … --wait --timeout 30m --output-format json`; on "Invalid", `notarytool log` printed and exit 1; then `xcrun stapler staple` for an app or dmg (zips of bare binaries can't be stapled; Gatekeeper checks them online). Order: sign the app, zip it, notarise, staple the app, make the dmg, sign it, notarise it, staple it.

- [ ] **Step 1: Without secrets:** the dry run skips both scripts and says so in the job summary. Expected: PASS (as after R21).
- [ ] **Step 2: Implement** both scripts with `set -euo pipefail` and no `set -x`.
- [ ] **Step 3: Run** `shellcheck` on every script under `build/release/` (added to the `actionlint` job). Expected: PASS.
- [ ] **Step 4: With secrets** (when the owner has provided them; until then this step and the next wait, and the PR says so): push a tag `v0.0.1-rc.1` (the environment accepts only `v*` tags), and stop at "waiting for review": **the owner approves the `release` environment; an agent never does,** though `gh` would let it. After the owner's approval, check `verify.sh --signed` passes in the job.
- [ ] **Step 5: Check by hand** on the reference Mac with the signed dmg downloaded through Safari: it opens with no warning but "downloaded from the Internet"; an alert's notification comes from TradeCraft; launch at login registers. Add an entitlement only for something hardened runtime refused, with the refusal quoted in the commit. Delete the test release and tag afterwards.
- [ ] **Step 6: Commit** `git commit -m "macOS: Developer ID signing, hardened runtime, notarisation and stapling when the secrets are there"`

---

### Task R23: The README

**Files:**
- Modify: `README.md` (the download section's macOS row; "Install on a Mac")

- [ ] **Step 1: Write** for a signed release: open the dmg, drag TradeCraft to Applications. For an unsigned one, as `build-info.json` says: the steps from R21 Step 4 with macOS's wording; and for the server and CLI zips from a terminal, `xattr -d com.apple.quarantine tradecraft-server` once. Where the app keeps its data (the overview's table), how to remove it (drag to the Bin; the data folder stays, its path given).
- [ ] **Step 2: Check** the steps against the dry run's dmg.
- [ ] **Step 3: Commit** `git commit -m "README: installing on a Mac, signed and unsigned"`

## Self-review notes

- The bundle id and team come from the owner (overview owner's list 1 and 3); every script reads them from the workflow's environment, so a change is one line in `release.yml`, and one in `internal/desktop/autostart/autostart.go`, whose `ID` is the LaunchAgent's label.
- `macos-latest` is arm64; the x86_64 slice is built with Apple clang's `-arch` and checked under Rosetta, which the runner has.
