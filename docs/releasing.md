# Releasing

A release is a git tag. Pushing `vX.Y.Z` (or `vX.Y.Z-rc.N` for a release candidate) makes GitHub Actions build every file, check them against a list, attest them and put them in a draft release. Publishing the draft is a separate click by the owner.

## What the workflow makes

[`.github/workflows/release.yml`](../.github/workflows/release.yml) has these jobs, in this order:

| Job | What it does | Permissions |
|---|---|---|
| `version` | Refuses a tag that is not `vX.Y.Z` or `vX.Y.Z-rc.N`, and a tag whose commit is not main's head or one of its ancestors. Works out the version (the tag without its `v`; `0.0.0-pr.<run number>` outside a tag), the commit and whether this is a pre-release | `contents: read` |
| `page` | `go generate ./internal/webapp`: builds the web page once and uploads `internal/webapp/dist` | `contents: read` |
| `server` | For five platforms (not the Mac's, which `macos` builds), with no cgo: downloads the page, builds `tradecraft-server` and `tradecraft-cli` with `-trimpath -buildvcs=true` and the version and commit in `-ldflags`, checks with `go version -m` that both binaries say `vcs.modified=false` and the built commit, and packs each into an archive. On `linux-x86_64` it also starts the server and checks `-version`, `/app/build.json` and `/` | `contents: read` |
| `docker` | Lays the three Linux server archives out as the image's build context (`build/release/docker/stage.sh`), builds the image for `linux/amd64`, `linux/arm64` and `linux/arm/v7` with Buildx and checks each platform's binary and licence files (`build.sh`), loads the `linux/amd64` image and runs it as `compose.yaml` does (`smoke.sh`, below). Pushes nothing | `contents: read` |
| `macos` | On a macOS runner: builds the desktop app for arm64 and x86_64 (cgo, `-mmacosx-version-min=13.0`, `-X gioui.org/app.ID=<bundle id>`) and the server and the command line for both, checks every binary's build stamp, joins the app's slices with `lipo` into `TradeCraft.app` (`build/release/macos/bundle.sh`), makes `tradecraft-<version>-macos-universal.dmg` (`dmg.sh`), packs the four Mac zips, and runs `verify.sh` on the app and the image. Signs and notarises when the Apple secrets are set (see "Signing on a Mac"). Uploads `assets-macos`. On a tag it runs in the `release` environment | `contents: read` |
| `windows` | On a Windows runner, once each for x64 and arm64, with no cgo: writes the exe's icon, version resource and manifest (`go tool go-winres make`, from `cmd/tradecraft-desktop/winres`), builds `tradecraft.exe`, checks its stamp and its resources, and packs the portable zip and the per-user MSI (`build/release/windows/package.ps1`). Also builds three MSIs for the install tests, in an artifact of their own that never reaches a release. Calls `sign.ps1` before and after the packing (see "Signing on Windows") | `contents: read` |
| `msi-test` | Runs `build/release/windows/install-test.ps1` on an x64 and on an arm64 Windows runner, with TradeCraft closed (see "The MSI") | `contents: read` |
| `msi-open-test`, `msi-open-result` | The upgrades and the uninstall with TradeCraft open, and a summary that tells a failed check from a runner that died. Nothing needs them, and they can't fail the run (see "The MSI") | `contents: read` |
| `linux` | On an Ubuntu 22.04 runner of each architecture (`ubuntu-22.04` for x86_64, `ubuntu-22.04-arm` for aarch64), with cgo: builds the desktop app with `-X gioui.org/app.ID=<bundle id>`, checks its stamp and `-version`, compares the packages' declared dependencies with what it links (`build/release/linux/check-deps.sh`), downloads nFPM, appimagetool and the AppImage runtime and checks each against a SHA-256 in the workflow, and packs the tarball, the AppImage, the `.deb`, the `.rpm` and the Arch package (`package.sh`). Validates the desktop file and the AppStream data as packed. Also builds the `.deb`, `.rpm` and Arch package stamped `0.1.0-rc.1` and `0.1.0` for the install tests, in an artifact of their own that never reaches a release. Uploads `assets-linux-<arch>` | `contents: read` |
| `linux-test` | Runs `build/release/linux/install-test.sh` on an Ubuntu 24.04 runner of each architecture (see "The Linux packages") | `contents: read` |
| `collect` | Writes `build-info.json` and `SHA256SUMS.txt` and runs `build/release check`, which wants exactly the expected files. Uploads the folder as `release` | `contents: read` |
| `attest` | Tags only. `actions/attest-build-provenance` on every file | `contents: read`, `id-token: write`, `attestations: write` |
| `draft` | Tags only. Checks the files again against the expected list, then runs `build/release/draft.sh` (see "If the draft job fails"). Adds `--prerelease` for a `-rc.N` tag | `contents: write` |

`attest` needs `collect` and `draft` needs `attest`, and `collect` needs every build job (`docker`, `macos`, `windows` and `linux` included), `msi-test` and `linux-test`, so a failed build means no release at all, not a partial one. Every file name, and the list a release must hold, comes from `build/release` (`go run ./build/release expected -version 0.1.0`), which also reads each name the way the ArtCraft launcher does. A change to the list is a change to `Expected` in `build/release/assets.go` and its test. The icons the packages use are drawn from the logo by `go run ./build/icons` into `build/release/icons`; a test fails when the committed files are not what it makes.

Each archive holds one folder, named like the archive, with the program, `LICENSE-MIT`, `LICENSE-APACHE`, `NOTICE` and `THIRD_PARTY_NOTICES.txt`. A server archive also has `README.txt` (`build/release/server/README.txt`), and a Linux one the systemd unit `tradecraft-server.service`. `build-info.json` records the version, the commit, the Go version, the SHA-256 of the page (`dist/build.json`'s, which every server serves at `/app/build.json`) and the signing state.

`publish.yml` runs when a release is published. It writes a summary and builds the project's page (`site/`, filled by `go run ./build/site` from the latest stable release and its `build-info.json`), and deploys the page to GitHub Pages when Pages is on with "GitHub Actions" as its source; otherwise its `pages` job says that nothing is deployed. It also runs on a push to `main` that changes `site/` or `build/site/`, and by hand. A pre-release leaves the page on the latest stable release.

Its `image` job, on a published release only, downloads the release's three Linux server archives with `SHA256SUMS.txt`, checks each against the checksums and with `gh attestation verify`, which must find it signed by `release.yml` on the release's own tag, stages them with `stage.sh`, and pushes `ghcr.io/srivathsanvenkateswaran/tradecraft-server:<version>` for the three platforms. It adds `latest` only when `build/release/docker/latest.sh` says the version is the highest published stable release, so publishing an older release, a patch of an old line, or a candidate without the pre-release mark leaves `latest` alone. One image job runs at a time across all releases. `actions/attest-build-provenance` then attests the image's digest and pushes the attestation to the registry. Only that job has `packages: write`, `id-token: write` and `attestations: write`. Check an image with `gh attestation verify oci://ghcr.io/srivathsanvenkateswaran/tradecraft-server:<version> --repo srivathsanvenkateswaran/TradeCraft`.

## The Docker image

`build/release/docker/Dockerfile` compiles nothing: it copies each platform's `tradecraft-server` from the context `stage.sh` laid out (`dist/server/linux-amd64`, `linux-arm64`, `linux-armv7`, picked by Buildx's `TARGETARCH` and `TARGETVARIANT`) onto `gcr.io/distroless/static-debian12:nonroot`, pinned by the digest of its index. The Dockerfile names no `# syntax=` frontend, so nothing else is pulled for it, and every Buildx builder comes from `builder.sh`, which pins `moby/buildkit` by digest too; the publish job runs both while it holds the registry's login. It runs as 65532, with `TRADECRAFT_ROOT=/tradecraft` as a volume, `HOST=0.0.0.0`, `PORT=3777` and `TC_HOST_PAIRING=1`, and its health check is `tradecraft-server health`. To move the base, take the new digest of the `nonroot` tag's index (`docker buildx imagetools inspect gcr.io/distroless/static-debian12:nonroot`) and check that it still has `linux/arm/v7`. BuildKit moves the same way, in `builder.sh`.

`smoke.sh <image> [port]` starts the image with `compose.yaml` under a project name of its own and checks: the image's user, its default `-host-pairing` and its health check; that the container becomes healthy; the ordinary code and the host code in its log; that the runner, which reaches the container through Docker's network, and a second container on the compose network (with a forged `Host: localhost` and `X-Forwarded-For: 127.0.0.1`) get the pairing refusal; that the browser posting the host code is the host and may enter keys; that a second browser with the same host code gets nothing; that one paired with the ordinary code is refused the pairing API and a host code; that `docker compose exec … tradecraft-server pairing host-code` makes a new host code; and that the volume belongs to 65532, with the data folder at 0700 and `pairing.json` at 0600. It removes the containers and the volume at the end. The second container is `curlimages/curl`, pinned by digest.

The `docker` workflow runs the same build and smoke test on every pull request, and push to `main`, that changes the server, the command line, the server archives or the image's files, from three archives it builds itself without the page. GitHub's `ubuntu-24.04` runners have Docker Engine and Buildx; no emulator is needed, since nothing runs during the build. On a Mac with Docker Desktop: `build/release/docker/smoke.sh <image> 3790` runs the smoke test on another port, against an image loaded from a dry run or built with `build.sh`.

Before the first release, for the page:

- Draw the pictures again in the golden image, `build/golden/run.sh -shots site/img`, look at each and commit them with `site/img/MANIFEST`. The committed ones say in MANIFEST which system drew them, and those from a Mac's renderer are stand-ins.
- Switch Pages on: Settings › Pages › Source "GitHub Actions". That is the owner's to do. GitHub then makes the `github-pages` environment with a rule that lets only the default branch deploy, and a published release runs `publish.yml` on its tag (`refs/tags/v0.1.0`), which that rule refuses: the `deploy` job fails with "Tag v0.1.0 is not allowed to deploy to github-pages due to environment protection rules". So also add the tag rule: Settings › Environments › github-pages › Deployment branches and tags › Add deployment branch or tag rule › Ref type: Tag, name pattern `v*`. Then run `publish` by hand on `main` once (Actions › publish › Run workflow) and open the page. That manual run on `main` is also the fallback after any release whose deploy was refused or failed: it builds the page for the latest stable release again, whatever started it.
- Read the page's copy against the README's "Limits" again. Three cards under "What's in it" (alerts; the strategy tester, screener and heatmap; paper trading) each end with a line of the class `where` in `site/index.html.tmpl`, which says the feature is in the browser version the app serves and not yet in the desktop window. Take a card's line out when the window has the feature, and put the feature back into the `<title>`, the headline and the descriptions if it belongs there; `TestTheCopyClaimsWhatTheDownloadDoes` in `build/site` holds the three lines and the headline in place until then and changes with them. The data section sends the reader to the README for which source is delayed by how much, because no chart shows a delay yet; say it on the page once stage 4's badge is in.
- Once the page answers, put its address, https://srivathsanvenkateswaran.github.io/TradeCraft/, into `README.md` in two places: at the end of the first paragraph ("The project's page, with the download for your system, is …"), and as the first lines under "## Download", above the table of files. Make the mention under "The project's page" a link and take out its sentence about the 404. The README leaves the address out until then, because a link that answers 404 is worse than none.

## A dry run

A pull request that changes the release's files (the two workflows, `build/release`, `build/icons`, the desktop, server and command-line programs, the page, the version and notices packages, `go.mod` and `go.sum`) runs the same jobs without `attest` and `draft`. So does `workflow_dispatch` on a branch. Nothing is published, attested or pushed; every artifact (`page`, `assets-*`, `linux-test-*`, `release`) stays 14 days.

To look at one, download the `release` artifact of the run into a scratch folder, and from the repository's root:

```bash
dl=/path/to/the/downloaded/release   # the folder with SHA256SUMS.txt in it
(cd "$dl" && sha256sum -c SHA256SUMS.txt)   # on a Mac: shasum -a 256 -c
go run ./build/release check -version <the run's version> -families server,cli,macos,windows,linux "$dl"
unzip -q "$dl"/tradecraft-server-<version>-macos-arm64.zip -d "$dl/x"   # a .tar.gz on Linux
"$dl"/x/tradecraft-server-<version>-macos-arm64/tradecraft-server -version
build/release/server/verify-stamp.sh <the run's commit> "$dl"/x/*/tradecraft-server
```

The same build runs on a Mac with `go generate ./internal/webapp`, then `go build` with the flags in `release.yml`, `build/release/server/package.sh` and `build/release/server/smoke.sh`.

## Cutting a release

Nothing in the repository sets the version: it comes from the tag. A tag does not have to be signed.

```bash
git switch main && git pull
git tag v0.1.0
git push origin v0.1.0
```

For a release candidate use `v0.1.0-rc.1`. A candidate becomes a draft pre-release that members of the repository download with `gh release download`; delete it once the final release is out.

Before tagging, check that the `desktop` workflow is green on the commit you tag: no tests run on a tag, and a release is built from whatever the tag names. Then look over the draft on GitHub:

- the files are exactly the list (the `collect` job's `check` already said so), plus `SHA256SUMS.txt` and `build-info.json`;
- `build-info.json` has the commit you tagged, and `MacSigned` and `WindowsSigning` say what the packages are;
- the install checks in `docs/superpowers/checks/stage-5.md` (added by stage 5's last pull request) pass on a Mac, a Windows PC and a Linux machine;
- the MSI with TradeCraft open, by hand on a Windows 11 PC (below);
- `gh attestation verify <file> --repo srivathsanvenkateswaran/TradeCraft` accepts a file;
- the `docker` job's log says the image's size, user and health check, and every `ok:` line of the smoke test.

**The MSI with TradeCraft open, by hand.** The runners test this too, but that job can die for a reason of GitHub's own and then proves nothing. On a Windows 11 PC with an older MSI of TradeCraft installed:

1. Open TradeCraft with two windows, and change a layout in one of them without saving it (autosave off).
2. Double-click the newer `.msi` in File Explorer, as the README tells users to, and go through its dialog. TradeCraft closes without asking about the layout.
3. Start TradeCraft. Both windows come back, the layout's unsaved changes are there, and it is the new version.
4. Change a layout again without saving it, and sign out of Windows (Start › your account › Sign out). TradeCraft asks nothing; note it if Windows shows it in its list of apps that are stopping the sign-out. Sign in and start TradeCraft: both windows and the unsaved changes are there. The runners send the app a session's end only through the Restart Manager, never through a real sign-out.
5. With it open, uninstall it under Settings › Apps › Installed apps, which offers Uninstall and no Modify. It closes without asking, and its Start menu entry and `%LocalAppData%\Programs\TradeCraft` are gone. `%AppData%\TradeCraft` is still there.

The owner publishes the draft with the Publish release button. An agent that pushed the tag stops at "draft ready" and says so.

## The `release` environment

The jobs that read signing secrets (the `macos` job now, and the `windows` job once a signing service is chosen) run in the repository's `release` environment. It is set up by the owner under Settings, Environments:

- the owner as the required reviewer, and "Prevent self-review" off, since agents push tags under the owner's account;
- a deployment rule that admits only tags matching `v*`;
- the secrets, which only that environment holds. The names the later pull requests read: `MACOS_CERTIFICATE_P12`, `MACOS_CERTIFICATE_PASSWORD`, `APPLE_TEAM_ID`, `APPLE_API_KEY_P8`, `APPLE_API_KEY_ID`, `APPLE_API_ISSUER_ID`, and a Windows signing service's secrets once one is chosen.

Beside it, a tag ruleset on `v*` that restricts creating, **updating and deleting** tags to the owner and admins (the owner bypassing, so that `--cleanup-tag` still works). The `version` job's check that the commit is on main catches an accident, not a person who means it, because a tag runs the workflow file of its own commit; and `draft.sh` notices a tag that moved during a run, but only the ruleset stops it being moved later. Also, for the image, the `tradecraft-server` package made public after its first push. Create the environment, with its reviewer and its tag rule, before the first tag: a workflow that names an environment that doesn't exist creates it with no protection, and the `macos` job names `release` on every tag. Approving a deployment to `release`, and publishing a release, are the owner's own clicks; no agent does either, although `gh` would let it.

A build without the secrets still succeeds and says so in `build-info.json`.

## Signing on a Mac

The `macos` job reads six secrets from the `release` environment: `MACOS_CERTIFICATE_P12` (the Developer ID Application certificate and its key as a `.p12`, base64 encoded: `base64 -i cert.p12 | pbcopy`), `MACOS_CERTIFICATE_PASSWORD`, `APPLE_TEAM_ID`, `APPLE_API_KEY_P8` (the text of an App Store Connect API key's `.p8` file), `APPLE_API_KEY_ID` and `APPLE_API_ISSUER_ID`. `build/release/macos/secrets.sh` is told only whether each is set, and decides:

| Secrets set | Result |
|---|---|
| All six | `sign.sh` makes a keychain of its own under `$RUNNER_TEMP`, signs the app (inner binary, then the bundle), the server and the command line with the hardened runtime and a timestamp; `notarize.sh` sends the app, then the disk image (signed with a timestamp only), then one zip of the four server and command-line programs (the release zips hold the same signed files), and staples the app and the image under a umask of 022 so that every account can read the ticket, trying again when a staple fails. The job's limit is 150 minutes: each of the three submissions may wait 30. `verify.sh --signed` checks the team, the runtime flag, Gatekeeper's "Notarized Developer ID", both tickets and the four programs' signatures. It also checks, signed or not, that every file in the app and the image's top folder is readable by all accounts. `build-info.json` says `"MacSigned": true` |
| None | The app is signed ad hoc (`bundle.sh`), the Go linker's own ad-hoc signatures stay on the arm64 programs, no step that reads a secret runs, and `build-info.json` says `"MacSigned": false` |
| Some | The job fails at once and names what is missing. A release that is neither signed nor plainly unsigned would hide a mistake |

The scripts run only on a GitHub Actions runner (they refuse without `GITHUB_ACTIONS=true` and `RUNNER_TEMP`) and never on a person's Mac. `codesign` finds an identity only in a keychain on the user's search list, so `sign.sh setup` puts the run's keychain first on that list, keeping the entries that were there, and `cleanup` puts the list back (also when setup failed halfway); the secrets are written to 0600 files in a 0700 folder, and an `always()` step deletes the keychain and the folder. Only a tag's release signs: `secrets.sh` is told whether the run is one and answers `signed=false` otherwise, whatever secrets exist. A pull request's dry run names no environment (`environment:` is the empty string unless the run is for a tag), so it asks for no approval and sees none of the secrets; the tag run waits for the owner to approve `release` and shows "waiting for review" until then.

The app's `CFBundleVersion` and `CFBundleShortVersionString` are the version without its pre-release part (Apple wants integers there); the full version, `0.1.0-rc.1` for a candidate, is in the plist's `TradeCraftVersion` and in what `-version` prints. Nothing reads the plist for it: the launcher reads file names, and the app's version comes from its build stamp.

`build/release/macos/entitlements.plist` is empty. Add an entitlement only when a notarised build is seen to be refused something, and quote the refusal in the commit.

Until the owner has an Apple Developer account the ad-hoc path is the one that runs. To check a dry run's image by hand, download the `assets-macos` artifact and run `build/release/macos/verify.sh <the run's version> <TradeCraft.app> <the .dmg>` from the repository's root; the script mounts the image read-only in a scratch folder and unmounts it before it ends. The `.app` is not in the artifact, so copy it out of a mounted image first, or build it as below. To build the app on your own Mac: `go generate ./internal/webapp`, build the two slices as `release.yml` does into `bin/arm64/tradecraft` and `bin/x86_64/tradecraft`, then `BUNDLE_ID=io.github.srivathsanvenkateswaran.tradecraft MIN_MACOS=13.0 build/release/macos/bundle.sh <version> bin/arm64/tradecraft bin/x86_64/tradecraft <scratch folder>` and `dmg.sh`. Do not run `sign.sh` or `notarize.sh` there.

## The MSI

`build/release/windows/tradecraft.wxs` is built with WiX 5.0.2, which `get-wix.ps1` downloads and checks against a SHA-256. WiX 5 is the last version without the maintenance fee of WiX 6 and later; its licence is the MS-RL. No WiX extension is used, so nothing of WiX is inside the MSI. `go-winres` (0BSD) is a `tool` line in `go.mod`; it writes the exe's resources and isn't linked into anything.

- **The `UpgradeCode` never changes**, and neither do the components' GUIDs. Windows Installer knows TradeCraft by them.
- **The version is `x.y.z`.** Windows Installer has no place for `-rc.1`, so a candidate and its final release are the same version to it, and the MSI allows an upgrade between them.
- **A running TradeCraft is closed by Windows Installer's Restart Manager**, which sends the app's windows the messages of a session's end. `internal/desktop/quit` answers them: the app stops as for a quit but asks nothing, and Windows gets its answer once the state is saved, or after 4.5 seconds. A logout and a shutdown take the same way.
- **The MSI never restarts the PC.** It sets `REBOOT=ReallySuppress`, so a silent install that finds a file in use doesn't end in a restart.
- **The uninstall entry is under `HKLM`**, though the files and the shortcut are the user's own. Windows Installer puts it there for an administrator and for a standard user alike.

`install-test.ps1` runs twice, in jobs of their own. It refuses to run outside GitHub Actions, since it installs into the profile of whoever runs it.

- **`msi-test`, with TradeCraft closed**, which a release needs: installs a candidate, upgrades to the final release with `/passive` (as the ArtCraft launcher does), refuses an older version and uninstalls, and looks at the version, the shortcut, the uninstall entry and the data folder on the way. Then it installs and removes the release's own MSI, on the arm64 runner also as a standard user. The x64 runner is a Windows Server, whose default policy lets only administrators install an MSI, so that part is skipped there.
- **`msi-open-test`, with TradeCraft open** (`-AppOpen`), which nothing waits for: an upgrade with `/qn`, one with `/passive` and an uninstall, each with two windows and an unsaved layout open. TradeCraft has to stop by itself with the draft kept.

The second one is apart because it can kill GitHub's runner. The runner has a monitor, `provjobd.exe`, that now and then reads a started program for a second or two. The Restart Manager closes every program that uses the files, most likely the monitor too, and the job then hangs until its time limit with no log. Before each `msiexec` both tests wait until nothing but TradeCraft has used the installed files for 20 seconds, which makes this rare and can't rule it out. The summary of `msi-open-result` says which it was: that job fails for a failed check of the installer and for a test that hung on a runner that was alive, and passes with "no result" for a dead runner. A run from `workflow_dispatch` has both tests too.

The logs are the `msi-logs-*` and `msi-open-logs-*` artifacts. The messages of a session's end have a test of their own in the `desktop` workflow.

## Signing on Windows

The repository variable `WINDOWS_SIGNING` names the backend, and `build-info.json` records it. Only `none`, the default, is written: it signs nothing. Any other value makes `sign.ps1` fail, so a release can't claim a signature it doesn't have. The `windows` job therefore reads no secret and names no environment.

Once the owner has chosen a service, its backend goes into `sign.ps1` and ends with `signtool verify /pa /v`. The `windows` job then names the `release` environment on a tag, as `macos` does, and `TestWorkflowWindowsJobs` and the macOS job's secrets test change with it.

## The Linux packages

The app is built on Ubuntu 22.04, so its glibc floor is 2.35; the `.deb` (`libc6 (>= 2.35)`), the `.rpm` (`glibc >= 2.35`) and the Arch package (`glibc>=2.35`) declare it, and `check-deps.sh` fails when a symbol of the binary needs a newer glibc. The desktop file, the icon and the AppStream id are the bundle id, and so is the window's WM class (`StartupWMClass`), which `TestTheDesktopFileIds` checks. The maintainer field is "TradeCraft contributors" with the issues page, and no person's address. Debian's policy wants `Name <email>` there; dpkg and apt accept the field as it is, and only lintian objects. No address fits: the project has no mailbox of its own, GitHub's `noreply` addresses each belong to one account, and `noreply@github.com` is GitHub's.

`build/release/linux/nfpm.yaml` declares the dependencies. `check-deps.sh` reads the libraries the binary links directly (readelf's `NEEDED`), finds each with `ldd` and its package with `dpkg -S`, and wants that package in the `.deb`'s list. GLES is opened with `dlopen`, so no tool finds it, and the list must hold `libgles2` anyway; the Vulkan loader (also `dlopen`, and unused on X11) and `xdg-desktop-portal` are recommended. A table in the script gives each Debian package's Fedora and Arch counterpart, and the other two lists must hold them. A new library in the binary fails the job until it is added to the lists and, when it is new to the table, to the table. The `.rpm` names Fedora's packages, which openSUSE calls otherwise (`libX11-6`, `Mesa-libEGL1`), so it is for Fedora only and the README sends openSUSE to the AppImage. Requiring sonames instead (`libEGL.so.1()(64bit)`), which both resolve, is the way to serve openSUSE later; it needs the table to give each library's soname per architecture and an openSUSE container in `install-test.sh`.

`install-test.sh` runs in containers on the `linux-test` runners, each started from a minimal image with only Xvfb, xauth and Mesa's drivers. In `debian:12` and `ubuntu:24.04` (`.deb`), `fedora:44` (`.rpm`) and `archlinux` (Arch package, x86_64 only, as Arch has no aarch64 image) it installs the release's package without its recommended ones, checks `-version` and that each recommended package exists, and starts the app's whole window on the fixture under Xvfb, which must draw its first chart and print its idle line; that proves GLES and EGL's drivers load. It removes the package, installs the `0.1.0-rc.1` build, writes a file into `~/.config/TradeCraft/data`, upgrades to `0.1.0`, removes it, and wants the file still there. In `ubuntu:22.04` the `.deb` is installed and removed, leaving its dependencies, and the AppImage (with `--appimage-extract-and-run`, as without FUSE) and the tarball's `bin/tradecraft` each start the window. In `rockylinux:9` (glibc 2.34) `dnf` must refuse the `.rpm` for `glibc >= 2.35`. Last, on the runner itself, where `libfuse2` is removed if it was there, the AppImage runs `-version` as a person runs it, which proves its static runtime needs only FUSE 3. A start takes about 30 seconds, as `-idle` waits 20 seconds after the first frame. The script refuses to run outside GitHub Actions, and its container part outside its own container.

The tools are pinned: nFPM 2.49.2, appimagetool 1.9.1 from `AppImage/appimagetool` and type2-runtime 20251108's static runtime, passed with `--runtime-file` so that appimagetool downloads nothing. Never AppImageKit's old `appimagetool` (release 13), whose runtime needs `libfuse2`. To move one, change the version and the SHA-256s in `release.yml` together. Arch Linux's `pkgver` can't hold a hyphen and nFPM drops a pre-release there, so `package.sh` gives pacman `0.1.0rc.1`, which it sorts before `0.1.0`, and dpkg and rpm `0.1.0~rc.1`. It takes only a tag's version (`X.Y.Z`, `X.Y.Z-rc.N`) or a dry run's (`0.0.0-pr.N`), the forms whose ordering the install test checks: it fails when pacman reports a downgrade, or when dpkg, rpm or pacman's `vercmp` puts `0.1.0` before `0.1.0-rc.1`.

## If the draft job fails

`gh release create --draft` neither refuses a tag that already has a release nor cleans up after a failed upload, so `build/release/draft.sh` does both. It refuses when any release for the tag exists (a draft or a published one), and refuses when the tag does not name the commit that was built, before the create and again after it. When the create fails, the tag moved, or the draft's files are not exactly the release's, it deletes the draft it made, by id: only a draft whose author is `github-actions[bot]`, and never a release that was there before. Listings and deletes that fail are tried again a few times (`RETRIES`, `RETRY_SLEEP`). If they keep failing, the job says it could not confirm that the draft is gone, and then you must delete that draft on the releases page before rerunning. A draft that does not show in the listing within the tries is reported as unchecked, with the same advice.

The script cannot catch a job that is cancelled or times out: that can leave a draft with some or all files. After any cancelled, timed-out or failed `draft` job, open the releases page first.

If the job says a release already exists for the tag, decide whether it is a leftover (then delete it by hand on the GitHub page) or the release itself. If it says the tag moved, do not rerun: delete the tag and any draft of this run, and tag again. Otherwise, once the page shows no draft for the tag, "Re-run failed jobs" is safe.

## Withdrawing a bad release

Mark the release a pre-release, or delete it (`gh release delete vX.Y.Z --cleanup-tag` also removes the tag). Once the image exists, move `latest` back with `docker buildx imagetools create` from the last good tag's image. Fix the problem and cut the next version: a published version's files are never replaced.
